package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"homolog/internal/audit"
	"homolog/internal/domain"
)

// ParseGS1 décode un scan GS1 DataMatrix / GS1-128 et l'enrichit avec l'article stock_items s'il existe.
func (h *StockHandler) ParseGS1(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	parsed, err := domain.ParseGS1DataMatrix(req.Code)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp := map[string]any{"parsed": parsed}
	if parsed.GTIN != "" {
		var itemID uuid.UUID
		var itemCode, nameFR, cat string
		var isPsy bool
		if err := h.pool.QueryRow(r.Context(), `
			SELECT id, item_code, name_fr, category, is_psychotropic
			FROM stock_items
			WHERE organization_id = $1 AND gtin = $2 AND is_active = TRUE
			LIMIT 1
		`, user.OrganizationID, parsed.GTIN).Scan(&itemID, &itemCode, &nameFR, &cat, &isPsy); err == nil {
			resp["matched_item"] = map[string]any{
				"id":              itemID,
				"item_code":       itemCode,
				"name_fr":         nameFR,
				"category":        cat,
				"is_psychotropic": isPsy,
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// ReceiveStock enregistre une réception fournisseur/import en QUARANTAINE obligatoire :
//   - Contenants SSCC obligatoires si requires_sscc = true (MP, AC, Psychotropes).
//   - Recalcul CUMP en centimes exacts.
//   - Si article psychotrope (Décret 19-379) : mouvement créé EN_ATTENTE_VISA_PSYCHOTROPE (crédit effectif au visa PDT 21 CFR Part 11).
func (h *StockHandler) ReceiveStock(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	type containerIn struct {
		SSCC          string  `json:"sscc"`
		ContainerType string  `json:"container_type"`
		GrossWeightKg float64 `json:"gross_weight_kg"`
		TareWeightKg  float64 `json:"tare_weight_kg"`
		NetQuantity   float64 `json:"net_quantity"`
	}
	var req struct {
		ItemID            string        `json:"item_id"`
		LocationID        string        `json:"location_id"`
		LotNumber         string        `json:"lot_number"`
		SupplierLotNumber string        `json:"supplier_lot_number"`
		Quantity          float64       `json:"quantity"`
		UnitCostDZD       float64       `json:"unit_cost_dzd"`
		Currency          string        `json:"currency"`
		ManufactureDate   string        `json:"manufacture_date"`
		ExpiryDate        string        `json:"expiry_date"`
		RetestDate        string        `json:"retest_date"`
		PotencyPct        float64       `json:"potency_pct"`
		MoisturePct       float64       `json:"moisture_pct"`
		ReferenceDoc      string        `json:"reference_doc"`
		Containers        []containerIn `json:"containers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	itemID, err := uuid.Parse(strings.TrimSpace(req.ItemID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "item_id invalide")
		return
	}
	req.LotNumber = strings.TrimSpace(req.LotNumber)
	if req.LotNumber == "" || req.Quantity <= 0 {
		writeJSONError(w, http.StatusBadRequest, "lot_number et quantity (> 0) sont obligatoires")
		return
	}
	if req.Currency == "" {
		req.Currency = "DZD"
	}
	if req.PotencyPct <= 0 {
		req.PotencyPct = 100.0
	}

	var (
		itemCode     string
		isPsy        bool
		requiresSSCC bool
		currentCUMP  float64
	)
	if err := h.pool.QueryRow(r.Context(), `
		SELECT item_code, is_psychotropic, requires_sscc, cump_dzd
		FROM stock_items
		WHERE id = $1 AND organization_id = $2
	`, itemID, user.OrganizationID).Scan(&itemCode, &isPsy, &requiresSSCC, &currentCUMP); err != nil {
		writeJSONError(w, http.StatusNotFound, "Article introuvable dans cette organisation")
		return
	}

	if req.UnitCostDZD < 0 {
		writeJSONError(w, http.StatusBadRequest, "Le coût unitaire (unit_cost_dzd) ne peut pas être négatif")
		return
	}
	if requiresSSCC && len(req.Containers) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Contenants SSCC obligatoires pour les Matières Premières, Articles de Conditionnement et Psychotropes")
		return
	}

	var locID *uuid.UUID
	if s := strings.TrimSpace(req.LocationID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Identifiant d'emplacement (location_id) invalide")
			return
		}
		var existsInOrg bool
		if err := h.pool.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM stock_locations WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)
		`, id, user.OrganizationID).Scan(&existsInOrg); err != nil || !existsInOrg {
			writeJSONError(w, http.StatusForbidden, "Emplacement cible introuvable ou hors de votre organisation")
			return
		}
		locID = &id
	} else {
		// Par défaut : zone psychotropic_vault pour psychotropes, sinon quarantine
		targetZone := domain.StockZoneQuarantine
		if isPsy {
			targetZone = domain.StockZonePsychotropicSafe
		}
		var defaultLoc uuid.UUID
		if err := h.pool.QueryRow(r.Context(), `
			SELECT id FROM stock_locations
			WHERE organization_id = $1 AND zone_type = $2 AND is_active = TRUE
			LIMIT 1
		`, user.OrganizationID, targetZone).Scan(&defaultLoc); err == nil {
			locID = &defaultLoc
		}
	}

	parseOptDate := func(s string) *time.Time {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return &t
		}
		return nil
	}
	mfgDate := parseOptDate(req.ManufactureDate)
	expDate := parseOptDate(req.ExpiryDate)
	retestDate := parseOptDate(req.RetestDate)
	unitCostExact := domain.StockCentsToDZD(domain.StockDZDToCents(req.UnitCostDZD))
	qtyExact := domain.MicrosToQty(domain.QtyToMicros(req.Quantity))

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction base de données")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// Quantité existante totale de l'article (pour recalcul CUMP exact)
	var existingItemQty float64
	_ = tx.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(quantity_on_hand), 0) FROM stock_lots
		WHERE organization_id = $1 AND item_id = $2
	`, user.OrganizationID, itemID).Scan(&existingItemQty)

	// Si psychotrope : on crée le lot à quantité 0 tant que le PDT n'a pas signé le visa Décret 19-379
	initialLotQty := qtyExact
	movStatus := "VALIDE"
	if isPsy {
		initialLotQty = 0
		movStatus = "EN_ATTENTE_VISA_PSYCHOTROPE"
	}

	// LOG-05 : interdire la réouverture en QUARANTAINE d'un lot déjà REJETE / EXPIRE / BLOQUE_EXCURSION / BLOQUE_RAPPEL
	var existingLotStatus string
	if err := tx.QueryRow(r.Context(), `
		SELECT status FROM stock_lots
		WHERE organization_id = $1 AND item_id = $2 AND lot_number = $3
		FOR UPDATE
	`, user.OrganizationID, itemID, req.LotNumber).Scan(&existingLotStatus); err == nil {
		switch existingLotStatus {
		case "REJETE", "EXPIRE", "BLOQUE_EXCURSION", "BLOQUE_RAPPEL":
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("Conformité BPF (LOG-05) : impossible de réceptionner sur le lot %s au statut bloqué (%s)", req.LotNumber, existingLotStatus))
			return
		}
	}

	var lotID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_lots (
			organization_id, item_id, location_id, lot_number, supplier_lot_number,
			status, quantity_on_hand, unit_cost_dzd, currency,
			manufacture_date, expiry_date, retest_date, potency_pct, moisture_pct, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (organization_id, item_id, lot_number) DO UPDATE
		SET quantity_on_hand = stock_lots.quantity_on_hand + EXCLUDED.quantity_on_hand,
		    unit_cost_dzd = EXCLUDED.unit_cost_dzd,
		    status = EXCLUDED.status,
		    released_by = NULL,
		    released_at = NULL,
		    updated_at = NOW()
		RETURNING id
	`, user.OrganizationID, itemID, locID, req.LotNumber, strings.TrimSpace(req.SupplierLotNumber),
		domain.StockLotStatusQuarantine, initialLotQty, unitCostExact, req.Currency,
		mfgDate, expDate, retestDate, req.PotencyPct, req.MoisturePct, user.UserID,
	).Scan(&lotID)
	if err != nil {
		log.Printf("[Stock] Erreur création lot réception : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement du lot")
		return
	}

	// Enregistrer les contenants SSCC
	for _, c := range req.Containers {
		sscc := strings.TrimSpace(c.SSCC)
		if sscc == "" {
			continue
		}
		ctype := strings.TrimSpace(c.ContainerType)
		if ctype == "" {
			ctype = "colis"
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO stock_containers (organization_id, lot_id, location_id, sscc, container_type, gross_weight_kg, tare_weight_kg, net_quantity)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, user.OrganizationID, lotID, locID, sscc, ctype, c.GrossWeightKg, c.TareWeightKg, c.NetQuantity); err != nil {
			log.Printf("[Stock] Erreur insertion contenant SSCC %s : %v", sscc, err)
			writeJSONError(w, http.StatusConflict, "Contenant SSCC déjà enregistré dans cette organisation")
			return
		}
	}

	var movementID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_movements (
			organization_id, lot_id, item_id, movement_type, status,
			to_location_id, qty_delta, unit_cost_dzd, reference_doc, reason, performed_by
		) VALUES ($1,$2,$3,'RECEPTION',$4,$5,$6,$7,$8,$9,$10)
		RETURNING id
	`, user.OrganizationID, lotID, itemID, movStatus, locID, qtyExact, unitCostExact, strings.TrimSpace(req.ReferenceDoc), "Réception en quarantaine", user.UserID).Scan(&movementID)
	if err != nil {
		log.Printf("[Stock] Erreur mouvement réception : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation mouvement de stock")
		return
	}

	// Recalcul CUMP exact (si mouvement immédiatement validé et coût > 0)
	newCUMP := currentCUMP
	if !isPsy && unitCostExact > 0 {
		newCUMP = domain.ComputeNewCUMP(existingItemQty, currentCUMP, qtyExact, unitCostExact)
		_, _ = tx.Exec(r.Context(), `UPDATE stock_items SET cump_dzd = $1, updated_at = NOW() WHERE id = $2`, newCUMP, itemID)
	}

	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_RECEIPT_QUARANTINE",
			EntityType:     "stock_lot",
			EntityID:       lotID.String(),
			Details: map[string]any{
				"item_code":       itemCode,
				"lot_number":      req.LotNumber,
				"quantity":        qtyExact,
				"movement_status": movStatus,
				"is_psychotropic": isPsy,
				"containers":      len(req.Containers),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		}); err != nil {
			log.Printf("[Stock] Erreur Audit Trail réception : %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Erreur Audit Trail immuable")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation transactionnelle")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"lot_id":          lotID,
		"movement_id":     movementID,
		"lot_status":      domain.StockLotStatusQuarantine,
		"movement_status": movStatus,
		"cump_dzd":        newCUMP,
	})
}

// PutawayLot déplace un lot vers un emplacement compatible (vérification chaîne du froid & coffre psychotropes).
func (h *StockHandler) PutawayLot(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	var req struct {
		LotID        string `json:"lot_id"`
		ToLocationID string `json:"to_location_id"`
		Reason       string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	lotID, err1 := uuid.Parse(strings.TrimSpace(req.LotID))
	toLocID, err2 := uuid.Parse(strings.TrimSpace(req.ToLocationID))
	if err1 != nil || err2 != nil {
		writeJSONError(w, http.StatusBadRequest, "lot_id et to_location_id valides requis")
		return
	}

	var itemID uuid.UUID
	var fromLocID *uuid.UUID
	var isPsy bool
	var itemMaxTemp *float64
	if err := h.pool.QueryRow(r.Context(), `
		SELECT l.item_id, l.location_id, i.is_psychotropic, i.max_temp_c
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		WHERE l.id = $1 AND l.organization_id = $2
	`, lotID, user.OrganizationID).Scan(&itemID, &fromLocID, &isPsy, &itemMaxTemp); err != nil {
		writeJSONError(w, http.StatusNotFound, "Lot introuvable")
		return
	}

	var zoneType string
	var locMaxTemp *float64
	if err := h.pool.QueryRow(r.Context(), `
		SELECT zone_type, max_temp_c FROM stock_locations
		WHERE id = $1 AND organization_id = $2 AND is_active = TRUE
	`, toLocID, user.OrganizationID).Scan(&zoneType, &locMaxTemp); err != nil {
		writeJSONError(w, http.StatusNotFound, "Emplacement cible introuvable")
		return
	}

	if isPsy && zoneType != domain.StockZonePsychotropicSafe && zoneType != domain.StockZoneRejected {
		writeJSONError(w, http.StatusUnprocessableEntity, "Décret 19-379 : un lot psychotrope ne peut être rangé que dans le Coffre Psychotropes (ou Zone Rejets)")
		return
	}
	if itemMaxTemp != nil && *itemMaxTemp <= 8.0 && zoneType != domain.StockZoneCold2_8 && zoneType != domain.StockZoneRejected {
		writeJSONError(w, http.StatusUnprocessableEntity, "Chaîne du froid : un produit 2–8 °C doit être rangé en Chambre Froide")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET location_id = $1, updated_at = NOW() WHERE id = $2`, toLocID, lotID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour emplacement lot")
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE stock_containers SET location_id = $1 WHERE lot_id = $2`, toLocID, lotID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour contenants")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO stock_movements (organization_id, lot_id, item_id, movement_type, status, from_location_id, to_location_id, qty_delta, reason, performed_by)
		VALUES ($1,$2,$3,'PUTAWAY','VALIDE',$4,$5,0,$6,$7)
	`, user.OrganizationID, lotID, itemID, fromLocID, toLocID, strings.TrimSpace(req.Reason), user.UserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement mouvement put-away")
		return
	}
	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_LOT_PUTAWAY",
			EntityType:     "stock_lot",
			EntityID:       lotID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"to_location_id": toLocID.String(),
				"zone_type":      zoneType,
				"reason":         strings.TrimSpace(req.Reason),
			},
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation Audit Trail put-away")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation put-away")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lot_id": lotID, "location_id": toLocID, "zone_type": zoneType})
}

// AllocateFEFO alloue et expédie un article selon la règle FEFO (First Expired, First Out) + Shelf-life résiduel client.
// Pour les psychotropes (Décret 19-379), crée une demande EN_ATTENTE_VISA_PSYCHOTROPE (Maker-Checker 21 CFR Part 11).
func (h *StockHandler) AllocateFEFO(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		ItemID           string  `json:"item_id"`
		Quantity         float64 `json:"quantity"`
		MinShelfLifeDays int     `json:"min_shelf_life_days"`
		WilayaCode       string  `json:"wilaya_code"`
		ReferenceDoc     string  `json:"reference_doc"`
		Reason           string  `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	itemID, err := uuid.Parse(strings.TrimSpace(req.ItemID))
	if err != nil || req.Quantity <= 0 {
		writeJSONError(w, http.StatusBadRequest, "item_id valide et quantity (> 0) requis")
		return
	}

	var isPsy bool
	var defaultMinShelf int
	var itemCUMP float64
	if err := h.pool.QueryRow(r.Context(), `
		SELECT is_psychotropic, min_client_shelf_life_days, cump_dzd
		FROM stock_items WHERE id = $1 AND organization_id = $2
	`, itemID, user.OrganizationID).Scan(&isPsy, &defaultMinShelf, &itemCUMP); err != nil {
		writeJSONError(w, http.StatusNotFound, "Article introuvable")
		return
	}
	minShelf := req.MinShelfLifeDays
	if minShelf <= 0 {
		minShelf = defaultMinShelf
	}
	minExpiry := time.Now().UTC().AddDate(0, 0, minShelf)

	var wilayaPtr *string
	if wc := strings.TrimSpace(req.WilayaCode); wc != "" {
		wilayaPtr = &wc
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	rows, err := tx.Query(r.Context(), `
		SELECT id, lot_number, location_id, quantity_on_hand, quantity_reserved, expiry_date
		FROM stock_lots
		WHERE organization_id = $1
		  AND item_id = $2
		  AND status = 'LIBERE'
		  AND (quantity_on_hand - quantity_reserved) > 0
		  AND (expiry_date IS NULL OR expiry_date >= $3::date)
		ORDER BY expiry_date ASC NULLS LAST, created_at ASC
		FOR UPDATE
	`, user.OrganizationID, itemID, minExpiry.Format("2006-01-02"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur recherche lots FEFO")
		return
	}

	type candidate struct {
		id       uuid.UUID
		lotNum   string
		locID    *uuid.UUID
		availMic int64
	}
	var cands []candidate
	for rows.Next() {
		var c candidate
		var onHand, reserved float64
		var exp *time.Time
		if rows.Scan(&c.id, &c.lotNum, &c.locID, &onHand, &reserved, &exp) == nil {
			c.availMic = domain.QtyToMicros(onHand) - domain.QtyToMicros(reserved)
			if c.availMic > 0 {
				cands = append(cands, c)
			}
		}
	}
	rows.Close()

	remainingMic := domain.QtyToMicros(req.Quantity)
	type allocResult struct {
		LotID          uuid.UUID `json:"lot_id"`
		LotNumber      string    `json:"lot_number"`
		MovementID     uuid.UUID `json:"movement_id"`
		Quantity       float64   `json:"quantity"`
		MovementStatus string    `json:"movement_status"`
	}
	allocs := make([]allocResult, 0)

	for _, c := range cands {
		if remainingMic <= 0 {
			break
		}
		takeMic := remainingMic
		if c.availMic < takeMic {
			takeMic = c.availMic
		}
		takeQty := domain.MicrosToQty(takeMic)
		movStatus := "VALIDE"
		if isPsy {
			movStatus = "EN_ATTENTE_VISA_PSYCHOTROPE"
			_, _ = tx.Exec(r.Context(), `UPDATE stock_lots SET quantity_reserved = quantity_reserved + $1, updated_at = NOW() WHERE id = $2`, takeQty, c.id)
		} else {
			_, _ = tx.Exec(r.Context(), `UPDATE stock_lots SET quantity_on_hand = quantity_on_hand - $1, updated_at = NOW() WHERE id = $2`, takeQty, c.id)
		}

		var movID uuid.UUID
		err = tx.QueryRow(r.Context(), `
			INSERT INTO stock_movements (
				organization_id, lot_id, item_id, movement_type, status,
				from_location_id, qty_delta, unit_cost_dzd, wilaya_code, reference_doc, reason, performed_by
			) VALUES ($1,$2,$3,'EXPEDITION',$4,$5,$6,$7,$8,$9,$10,$11)
			RETURNING id
		`, user.OrganizationID, c.id, itemID, movStatus, c.locID, -takeQty, itemCUMP, wilayaPtr, strings.TrimSpace(req.ReferenceDoc), strings.TrimSpace(req.Reason), user.UserID).Scan(&movID)
		if err != nil {
			log.Printf("[Stock] Erreur allocation FEFO : %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement allocation FEFO")
			return
		}
		allocs = append(allocs, allocResult{
			LotID:          c.id,
			LotNumber:      c.lotNum,
			MovementID:     movID,
			Quantity:       takeQty,
			MovementStatus: movStatus,
		})
		remainingMic -= takeMic
	}

	if remainingMic > 0 {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Stock LIBÉRÉ insuffisant respectant la règle Shelf-Life (%d jours) : manque %.4f", minShelf, domain.MicrosToQty(remainingMic)))
		return
	}

	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_FEFO_ALLOCATED",
			EntityType:     "stock_item",
			EntityID:       itemID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"lots_allocated":  len(allocs),
				"is_psychotropic": isPsy,
				"min_shelf_days":  minShelf,
			},
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation Audit Trail FEFO")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"allocated":       allocs,
		"is_psychotropic": isPsy,
		"min_shelf_days":  minShelf,
	})
}

// ReturnStock enregistre un retour client obligatoirement en QUARANTAINE_RETOUR (et EN_ATTENTE_VISA_PSYCHOTROPE si psychotrope).
func (h *StockHandler) ReturnStock(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	var req struct {
		LotID        string  `json:"lot_id"`
		Quantity     float64 `json:"quantity"`
		WilayaCode   string  `json:"wilaya_code"`
		ReferenceDoc string  `json:"reference_doc"`
		Reason       string  `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	lotID, err := uuid.Parse(strings.TrimSpace(req.LotID))
	if err != nil || req.Quantity <= 0 {
		writeJSONError(w, http.StatusBadRequest, "lot_id et quantity (> 0) requis")
		return
	}
	var itemID uuid.UUID
	var isPsy bool
	var unitCost float64
	if err := h.pool.QueryRow(r.Context(), `
		SELECT l.item_id, i.is_psychotropic, l.unit_cost_dzd
		FROM stock_lots l JOIN stock_items i ON i.id = l.item_id
		WHERE l.id = $1 AND l.organization_id = $2
	`, lotID, user.OrganizationID).Scan(&itemID, &isPsy, &unitCost); err != nil {
		writeJSONError(w, http.StatusNotFound, "Lot introuvable")
		return
	}

	qtyExact := domain.MicrosToQty(domain.QtyToMicros(req.Quantity))
	movStatus := "VALIDE"
	if isPsy {
		movStatus = "EN_ATTENTE_VISA_PSYCHOTROPE"
	}
	var wilayaPtr *string
	if wc := strings.TrimSpace(req.WilayaCode); wc != "" {
		wilayaPtr = &wc
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if !isPsy {
		_, _ = tx.Exec(r.Context(), `
			UPDATE stock_lots SET status = $1, quantity_on_hand = quantity_on_hand + $2, updated_at = NOW()
			WHERE id = $3
		`, domain.StockLotStatusReturnQuarantine, qtyExact, lotID)
	}
	var movID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_movements (organization_id, lot_id, item_id, movement_type, status, qty_delta, unit_cost_dzd, wilaya_code, reference_doc, reason, performed_by)
		VALUES ($1,$2,$3,'RETOUR',$4,$5,$6,$7,$8,$9,$10)
		RETURNING id
	`, user.OrganizationID, lotID, itemID, movStatus, qtyExact, unitCost, wilayaPtr, strings.TrimSpace(req.ReferenceDoc), strings.TrimSpace(req.Reason), user.UserID).Scan(&movID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement retour")
		return
	}
	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_RETURN_QUARANTINE",
			EntityType:     "stock_movement",
			EntityID:       movID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"lot_id":          lotID.String(),
				"qty":             qtyExact,
				"movement_status": movStatus,
				"reference_doc":   strings.TrimSpace(req.ReferenceDoc),
			},
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation Audit Trail retour")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur commit retour")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"movement_id":     movID,
		"lot_status":      domain.StockLotStatusReturnQuarantine,
		"movement_status": movStatus,
	})
}

// CheckExpiryAndRetest bascule automatiquement en EXPIRE tous les lots dépassant expiry_date ou retest_date.
func (h *StockHandler) CheckExpiryAndRetest(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE stock_lots
		SET status = 'EXPIRE',
		    block_reason = CASE
		        WHEN expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE THEN 'Date de péremption dépassée'
		        ELSE 'Date de retest analytique dépassée'
		    END,
		    updated_at = NOW()
		WHERE organization_id = $1
		  AND status NOT IN ('EXPIRE', 'REJETE')
		  AND ((expiry_date IS NOT NULL AND expiry_date < CURRENT_DATE)
		       OR (retest_date IS NOT NULL AND retest_date < CURRENT_DATE))
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur contrôle des dates de péremption")
		return
	}
	if h.auditService != nil && tag.RowsAffected() > 0 {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_EXPIRY_RETEST_CHECK",
			EntityType:     "stock_lots",
			EntityID:       user.OrganizationID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"expired_lots_updated": tag.RowsAffected(),
			},
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"expired_lots_updated": tag.RowsAffected(),
	})
}

// ApprovePsychotropicMovement applique le visa 21 CFR Part 11 du PDT sur un mouvement psychotrope (Décret 19-379) :
//   - SoD strict : l'approbateur (PDT) doit être distinct de l'opérateur (performed_by).
//   - Ré-authentification obligatoire Argon2id + TOTP anti-rejeu.
//   - Tolérance zéro sur la quantité confirmée.
func (h *StockHandler) ApprovePsychotropicMovement(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	movID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant mouvement invalide")
		return
	}
	var req struct {
		Password     string  `json:"password"`
		TOTPCode     string  `json:"totp_code"`
		ConfirmedQty float64 `json:"confirmed_qty"`
		Decision     string  `json:"decision"` // APPROVE | REJECT
		Reason       string  `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.Decision = strings.ToUpper(strings.TrimSpace(req.Decision))
	if req.Decision == "" {
		req.Decision = "APPROVE"
	}
	if req.Decision != "APPROVE" && req.Decision != "REJECT" {
		writeJSONError(w, http.StatusBadRequest, "decision doit être APPROVE ou REJECT")
		return
	}

	// Ré-authentification obligatoire 21 CFR Part 11 §11.200
	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, "stock_movement", movID.String()) {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var (
		lotID, itemID uuid.UUID
		movType       string
		status        string
		qtyDelta      float64
		unitCost      float64
		performedBy   *uuid.UUID
	)
	err = tx.QueryRow(r.Context(), `
		SELECT lot_id, item_id, movement_type, status, qty_delta, unit_cost_dzd, performed_by
		FROM stock_movements
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, movID, user.OrganizationID).Scan(&lotID, &itemID, &movType, &status, &qtyDelta, &unitCost, &performedBy)
	if err != nil {
		if err == pgx.ErrNoRows {
			writeJSONError(w, http.StatusNotFound, "Mouvement psychotrope introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture mouvement psychotrope")
		return
	}
	if status != "EN_ATTENTE_VISA_PSYCHOTROPE" {
		writeJSONError(w, http.StatusConflict, "Ce mouvement psychotrope a déjà été traité")
		return
	}
	if performedBy != nil && *performedBy == user.UserID {
		writeJSONError(w, http.StatusForbidden, "Séparation des fonctions (SoD Décret 19-379) : le PDT approbateur doit être distinct de l'opérateur ayant saisi le mouvement")
		return
	}

	expectedAbsMic := domain.QtyToMicros(math.Abs(qtyDelta))
	confirmedMic := domain.QtyToMicros(math.Abs(req.ConfirmedQty))
	if strings.EqualFold(req.Decision, "APPROVE") && confirmedMic != expectedAbsMic {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Tolérance zéro Psychotropes (Décret 19-379) : quantité confirmée (%.4f) différente de la quantité déclarée (%.4f)", req.ConfirmedQty, math.Abs(qtyDelta)))
		return
	}

	if strings.EqualFold(req.Decision, "REJECT") {
		if movType == "EXPEDITION" {
			if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET quantity_reserved = GREATEST(0, quantity_reserved - $1), updated_at = NOW() WHERE id = $2`, math.Abs(qtyDelta), lotID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur libération réservation lot psychotrope")
				return
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE stock_movements SET status = 'REJETE', approved_by = $1, approved_at = NOW(), reason = $2 WHERE id = $3`, user.UserID, strings.TrimSpace(req.Reason), movID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur rejet mouvement psychotrope")
			return
		}
	} else {
		switch movType {
		case "RECEPTION":
			var existingQty, existingCUMP float64
			_ = tx.QueryRow(r.Context(), `SELECT COALESCE(SUM(quantity_on_hand),0) FROM stock_lots WHERE organization_id = $1 AND item_id = $2`, user.OrganizationID, itemID).Scan(&existingQty)
			_ = tx.QueryRow(r.Context(), `SELECT cump_dzd FROM stock_items WHERE id = $1`, itemID).Scan(&existingCUMP)
			if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET quantity_on_hand = quantity_on_hand + $1, updated_at = NOW() WHERE id = $2`, qtyDelta, lotID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur crédit stock psychotrope")
				return
			}
			if unitCost > 0 {
				newCUMP := domain.ComputeNewCUMP(existingQty, existingCUMP, qtyDelta, unitCost)
				if _, err := tx.Exec(r.Context(), `UPDATE stock_items SET cump_dzd = $1, updated_at = NOW() WHERE id = $2`, newCUMP, itemID); err != nil {
					writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour CUMP psychotrope")
					return
				}
			}
		case "EXPEDITION":
			// LOG-05 : revérifier que le lot est toujours LIBERE avant déduction finale
			var curLotStatus string
			if err := tx.QueryRow(r.Context(), `SELECT status FROM stock_lots WHERE id = $1 FOR UPDATE`, lotID).Scan(&curLotStatus); err != nil || curLotStatus != "LIBERE" {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("Conformité BPF (LOG-05) : le lot psychotrope n'est plus LIBERE (statut actuel : %s)", curLotStatus))
				return
			}
			absQty := math.Abs(qtyDelta)
			if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET quantity_on_hand = quantity_on_hand - $1, quantity_reserved = GREATEST(0, quantity_reserved - $1), updated_at = NOW() WHERE id = $2`, absQty, lotID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur déduction expédition psychotrope")
				return
			}
		case "RETOUR":
			if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET status = 'QUARANTAINE_RETOUR', quantity_on_hand = quantity_on_hand + $1, updated_at = NOW() WHERE id = $2`, qtyDelta, lotID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur retour stock psychotrope")
				return
			}
		case "DESTRUCTION":
			if _, err := tx.Exec(r.Context(), `UPDATE stock_lots SET status = 'REJETE', quantity_on_hand = GREATEST(0, quantity_on_hand - $1), updated_at = NOW() WHERE id = $2`, math.Abs(qtyDelta), lotID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Erreur destruction stock psychotrope")
				return
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE stock_movements SET status = 'VALIDE', approved_by = $1, approved_at = NOW() WHERE id = $2`, user.UserID, movID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur validation mouvement psychotrope")
			return
		}
	}

	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_PSYCHOTROPIC_PDT_VISA",
			EntityType:     "stock_movement",
			EntityID:       movID.String(),
			Details: map[string]any{
				"decision":      req.Decision,
				"movement_type": movType,
				"qty_delta":     qtyDelta,
				"lot_id":        lotID.String(),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur Audit Trail psychotrope")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation visa psychotrope")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"movement_id": movID,
		"decision":    req.Decision,
		"status":      map[bool]string{true: "REJETE", false: "VALIDE"}[strings.EqualFold(req.Decision, "REJECT")],
	})
}

// GetPsychotropicRegister retourne le registre officiel entrées/sorties/solde des psychotropes (Décret 19-379).
func (h *StockHandler) GetPsychotropicRegister(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT m.id, i.item_code, i.name_fr, l.lot_number, m.movement_type, m.status,
		       m.qty_delta, COALESCE(m.wilaya_code,''), COALESCE(m.reference_doc,''), COALESCE(m.reason,''),
		       COALESCE(u1.email,''), COALESCE(u2.email,''), m.created_at, m.approved_at
		FROM stock_movements m
		JOIN stock_items i ON i.id = m.item_id
		JOIN stock_lots l ON l.id = m.lot_id
		LEFT JOIN users u1 ON u1.id = m.performed_by
		LEFT JOIN users u2 ON u2.id = m.approved_by
		WHERE m.organization_id = $1 AND i.is_psychotropic = TRUE
		ORDER BY m.created_at ASC
		LIMIT 1000
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement registre psychotropes")
		return
	}
	defer rows.Close()

	type entry struct {
		ID             uuid.UUID  `json:"id"`
		ItemCode       string     `json:"item_code"`
		ItemNameFR     string     `json:"item_name_fr"`
		LotNumber      string     `json:"lot_number"`
		MovementType   string     `json:"movement_type"`
		Status         string     `json:"status"`
		QtyDelta       float64    `json:"qty_delta"`
		RunningBalance float64    `json:"running_balance"`
		WilayaCode     string     `json:"wilaya_code,omitempty"`
		ReferenceDoc   string     `json:"reference_doc,omitempty"`
		Reason         string     `json:"reason,omitempty"`
		PerformedBy    string     `json:"performed_by"`
		ApprovedBy     string     `json:"approved_by,omitempty"`
		CreatedAt      time.Time  `json:"created_at"`
		ApprovedAt     *time.Time `json:"approved_at,omitempty"`
	}
	entries := make([]entry, 0)
	balances := make(map[string]int64)
	for rows.Next() {
		var e entry
		if rows.Scan(&e.ID, &e.ItemCode, &e.ItemNameFR, &e.LotNumber, &e.MovementType, &e.Status,
			&e.QtyDelta, &e.WilayaCode, &e.ReferenceDoc, &e.Reason,
			&e.PerformedBy, &e.ApprovedBy, &e.CreatedAt, &e.ApprovedAt) == nil {
			if e.Status == "VALIDE" {
				balances[e.ItemCode] += domain.QtyToMicros(e.QtyDelta)
			}
			e.RunningBalance = domain.MicrosToQty(balances[e.ItemCode])
			entries = append(entries, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "count": len(entries)})
}

// ImportTemperatureReadings ingère des relevés T°C (manuel, JSON readings[] ou CSV csv_data, compatible webhook IoT).
// Si une excursion hors [min_temp_c, max_temp_c] est détectée :
//   - Tous les lots de la zone passent en BLOQUE_EXCURSION.
//   - Création d'une alerte stock_temp_excursions.
//   - Si eqms_enabled = true : ouverture automatique d'une Déviation critique (chaine_froid) dans eqms_deviations.
func (h *StockHandler) ImportTemperatureReadings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	type readingIn struct {
		SensorID     string   `json:"sensor_id"`
		TemperatureC float64  `json:"temperature_c"`
		HumidityPct  *float64 `json:"humidity_pct"`
		RecordedAt   string   `json:"recorded_at"`
	}
	var req struct {
		LocationID   string      `json:"location_id"`
		Source       string      `json:"source"` // manual | json | csv | webhook
		TemperatureC *float64    `json:"temperature_c"`
		SensorID     string      `json:"sensor_id"`
		Readings     []readingIn `json:"readings"`
		CSVData      string      `json:"csv_data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	locID, err := uuid.Parse(strings.TrimSpace(req.LocationID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "location_id invalide")
		return
	}
	if req.Source == "" {
		req.Source = "manual"
	}

	// Normaliser les 3 formats d'entrée (relevé unique, tableau JSON, CSV)
	readings := append([]readingIn{}, req.Readings...)
	if req.TemperatureC != nil {
		sid := strings.TrimSpace(req.SensorID)
		if sid == "" {
			sid = "MANUEL"
		}
		readings = append(readings, readingIn{SensorID: sid, TemperatureC: *req.TemperatureC})
	}
	if strings.TrimSpace(req.CSVData) != "" {
		cr := csv.NewReader(strings.NewReader(req.CSVData))
		cr.FieldsPerRecord = -1
		if records, err := cr.ReadAll(); err == nil {
			for idx, rec := range records {
				if len(rec) < 2 {
					continue
				}
				// Ignorer l'en-tête éventuel
				if idx == 0 && strings.Contains(strings.ToLower(rec[0]), "sensor") {
					continue
				}
				if tempVal, err := strconv.ParseFloat(strings.TrimSpace(rec[1]), 64); err == nil {
					ri := readingIn{SensorID: strings.TrimSpace(rec[0]), TemperatureC: tempVal}
					if len(rec) >= 3 {
						ri.RecordedAt = strings.TrimSpace(rec[2])
					}
					readings = append(readings, ri)
				}
			}
		}
	}
	if len(readings) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Aucun relevé de température valide fourni")
		return
	}

	var locCode string
	var minAllowed, maxAllowed *float64
	if err := h.pool.QueryRow(r.Context(), `
		SELECT code, min_temp_c, max_temp_c FROM stock_locations
		WHERE id = $1 AND organization_id = $2
	`, locID, user.OrganizationID).Scan(&locCode, &minAllowed, &maxAllowed); err != nil {
		writeJSONError(w, http.StatusNotFound, "Zone de stockage introuvable")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	excursionDetected := false
	minObs := readings[0].TemperatureC
	maxObs := readings[0].TemperatureC

	for _, rd := range readings {
		recTime := time.Now().UTC()
		if rd.RecordedAt != "" {
			if parsed, err := time.Parse(time.RFC3339, rd.RecordedAt); err == nil {
				recTime = parsed
			}
		}
		sid := rd.SensorID
		if sid == "" {
			sid = "SONDE"
		}
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO stock_temperature_logs (organization_id, location_id, sensor_id, temperature_c, humidity_pct, source, recorded_at, recorded_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, user.OrganizationID, locID, sid, rd.TemperatureC, rd.HumidityPct, req.Source, recTime, user.UserID)

		if rd.TemperatureC < minObs {
			minObs = rd.TemperatureC
		}
		if rd.TemperatureC > maxObs {
			maxObs = rd.TemperatureC
		}
		if (minAllowed != nil && rd.TemperatureC < *minAllowed) || (maxAllowed != nil && rd.TemperatureC > *maxAllowed) {
			excursionDetected = true
		}
	}

	var excursionID *uuid.UUID
	var eqmsDeviationID *uuid.UUID
	var affectedLots int64

	if excursionDetected {
		reason := fmt.Sprintf("Excursion T°C détectée en zone %s (observé %.2f°C..%.2f°C)", locCode, minObs, maxObs)
		tag, _ := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = 'BLOQUE_EXCURSION', block_reason = $1, updated_at = NOW()
			WHERE organization_id = $2 AND location_id = $3 AND status IN ('QUARANTAINE', 'LIBERE')
		`, reason, user.OrganizationID, locID)
		affectedLots = tag.RowsAffected()

		// Couplage automatique SANAD eQMS si eqms_enabled = true
		eqmsEnabled := false
		if h.saasRepo != nil {
			if _, feats, _, err := h.saasRepo.GetTenantStatusAndFeatures(r.Context(), user.OrganizationID); err == nil {
				eqmsEnabled = feats.EQMSEnabled
			}
		}
		if eqmsEnabled {
			devCode := fmt.Sprintf("DEV-TEMP-%s", time.Now().UTC().Format("20060102-150405"))
			var devID uuid.UUID
			if err := tx.QueryRow(r.Context(), `
				INSERT INTO eqms_deviations (
					organization_id, deviation_code, title, category, severity, status,
					description, containment_action, quarantine_applied, reported_by
				) VALUES ($1,$2,$3,'chaine_froid','critique','ouverte',$4,$5,TRUE,$6)
				RETURNING id
			`, user.OrganizationID, devCode,
				fmt.Sprintf("Excursion Chaîne du Froid — Zone %s", locCode),
				reason,
				fmt.Sprintf("Blocage automatique BLOQUE_EXCURSION appliqué sur %d lot(s)", affectedLots),
				user.UserID,
			).Scan(&devID); err == nil {
				eqmsDeviationID = &devID
			}
		}

		var excID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO stock_temp_excursions (
				organization_id, location_id, min_observed_c, max_observed_c,
				allowed_min_c, allowed_max_c, affected_lots_count, eqms_deviation_id, status
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'OUVERTE')
			RETURNING id
		`, user.OrganizationID, locID, minObs, maxObs, minAllowed, maxAllowed, affectedLots, eqmsDeviationID).Scan(&excID); err == nil {
			excursionID = &excID
		}
	}

	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_TEMPERATURE_IMPORTED",
			EntityType:     "stock_location",
			EntityID:       locID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"readings_recorded":  len(readings),
				"excursion_detected": excursionDetected,
				"affected_lots":      affectedLots,
			},
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation Audit Trail T°C")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement relevés T°C")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"readings_recorded":  len(readings),
		"excursion_detected": excursionDetected,
		"excursion_id":       excursionID,
		"affected_lots":      affectedLots,
		"eqms_deviation_id":  eqmsDeviationID,
	})
}

// ResolveTempExcursion permet au PDT (STOCK_RELEASE_PDT + 21 CFR Part 11) de lever un blocage BLOQUE_EXCURSION.
// Si une Déviation eQMS est liée, vérifie qu'elle a au moins été évaluée (impact_assessment ou statut != ouverte).
func (h *StockHandler) ResolveTempExcursion(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	excID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant excursion invalide")
		return
	}
	var req struct {
		Password        string `json:"password"`
		TOTPCode        string `json:"totp_code"`
		TargetLotStatus string `json:"target_lot_status"` // LIBERE | REJETE
		ResolutionNotes string `json:"resolution_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.TargetLotStatus = strings.ToUpper(strings.TrimSpace(req.TargetLotStatus))
	if req.TargetLotStatus != domain.StockLotStatusReleased && req.TargetLotStatus != domain.StockLotStatusRejected {
		writeJSONError(w, http.StatusBadRequest, "target_lot_status doit être LIBERE ou REJETE")
		return
	}
	if strings.TrimSpace(req.ResolutionNotes) == "" {
		writeJSONError(w, http.StatusBadRequest, "Un motif réglementaire d'évaluation scientifique est obligatoire")
		return
	}

	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, "stock_temp_excursion", excID.String()) {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var locID uuid.UUID
	var excStatus string
	var eqmsDevID *uuid.UUID
	if err := tx.QueryRow(r.Context(), `
		SELECT location_id, status, eqms_deviation_id
		FROM stock_temp_excursions
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, excID, user.OrganizationID).Scan(&locID, &excStatus, &eqmsDevID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Excursion T°C introuvable")
		return
	}
	if excStatus != "OUVERTE" {
		writeJSONError(w, http.StatusConflict, "Cette excursion a déjà été résolue")
		return
	}

	if eqmsDevID != nil {
		var devStatus, impact string
		if err := tx.QueryRow(r.Context(), `
			SELECT status, COALESCE(impact_assessment,'') FROM eqms_deviations
			WHERE id = $1 AND organization_id = $2
		`, *eqmsDevID, user.OrganizationID).Scan(&devStatus, &impact); err == nil {
			if devStatus == "ouverte" && strings.TrimSpace(impact) == "" {
				writeJSONError(w, http.StatusPreconditionFailed, "La Déviation critique eQMS associée doit être investiguée/évaluée ou clôturée avant levée du blocage PDT")
				return
			}
		}
	}

	var rowsUpdated int64
	if req.TargetLotStatus == domain.StockLotStatusReleased {
		// Un lot déjà libéré avant l'excursion (released_at IS NOT NULL) revient en LIBERE ;
		// un lot qui était en QUARANTAINE avant l'excursion retourne en QUARANTAINE (jamais promu sans CQ).
		tag, _ := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = CASE WHEN released_at IS NOT NULL THEN 'LIBERE' ELSE 'QUARANTAINE' END,
			    block_reason = '',
			    updated_at = NOW()
			WHERE organization_id = $1 AND location_id = $2 AND status = 'BLOQUE_EXCURSION'
		`, user.OrganizationID, locID)
		rowsUpdated = tag.RowsAffected()
	} else {
		// Rejet définitif suite à excursion : ne jamais tamponner released_by/released_at
		tag, _ := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = 'REJETE',
			    block_reason = $1,
			    updated_at = NOW()
			WHERE organization_id = $2 AND location_id = $3 AND status = 'BLOQUE_EXCURSION'
		`, strings.TrimSpace(req.ResolutionNotes), user.OrganizationID, locID)
		rowsUpdated = tag.RowsAffected()
	}

	_, _ = tx.Exec(r.Context(), `
		UPDATE stock_temp_excursions
		SET status = 'RESOLUE_PDT', resolution_notes = $1, resolved_by = $2, resolved_at = NOW()
		WHERE id = $3
	`, strings.TrimSpace(req.ResolutionNotes), user.UserID, excID)

	if h.auditService != nil {
		if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STOCK_EXCURSION_RESOLVED_PDT",
			EntityType:     "stock_temp_excursion",
			EntityID:       excID.String(),
			Details: map[string]any{
				"target_lot_status": req.TargetLotStatus,
				"lots_updated":      rowsUpdated,
				"resolution_notes":  req.ResolutionNotes,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur Audit Trail excursion")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation résolution excursion")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"excursion_id":      excID,
		"status":            "RESOLUE_PDT",
		"target_lot_status": req.TargetLotStatus,
		"lots_updated":      rowsUpdated,
	})
}

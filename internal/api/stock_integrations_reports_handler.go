package api

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/domain"
)

// ============================================================================
// Lot 3.8.4 : Intégrations SANAD (DCE, Rappel 24h, Mock Recall, MIPH),
// Étiquettes Zebra .zpl, Export CSV Valorisé (sans TAP) & États FR/AR A4/PDF
// ============================================================================

// sanitizeZPL neutralise les caractères de commande ZPL (^, ~, retours ligne) pour prévenir toute injection d'étiquette.
func sanitizeZPL(s string) string {
	r := strings.NewReplacer("^", " ", "~", " ", "\r", " ", "\n", " ")
	return strings.TrimSpace(r.Replace(s))
}

// sanitizeStockCSVCell neutralise l'injection de formules tableur (=, +, -, @, \t, \r) sur les exports CSV.
func sanitizeStockCSVCell(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + trimmed
	default:
		return trimmed
	}
}

// SyncDCELotRelease relie un lot importé et signé PDT dans import_lot_releases (DCE)
// directement dans le stock au statut LIBERE avec recalcul CUMP exact.
func (h *StockHandler) SyncDCELotRelease(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		LotReleaseID string  `json:"lot_release_id"`
		ItemID       string  `json:"item_id"`
		LocationID   string  `json:"location_id"`
		Quantity     float64 `json:"quantity"`
		UnitCostDZD  float64 `json:"unit_cost_dzd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	releaseID, err := uuid.Parse(strings.TrimSpace(req.LotReleaseID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "lot_release_id invalide")
		return
	}
	itemID, err := uuid.Parse(strings.TrimSpace(req.ItemID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "item_id invalide")
		return
	}
	qtyMic := domain.QtyToMicros(req.Quantity)
	if qtyMic <= 0 {
		writeJSONError(w, http.StatusBadRequest, "quantity doit être strictement positif")
		return
	}
	qtyExact := domain.MicrosToQty(qtyMic)
	unitCostExact := domain.StockCentsToDZD(domain.StockDZDToCents(req.UnitCostDZD))

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var (
		lotNumber   string
		relStatus   string
		signedByPDT *uuid.UUID
		ddf, ddp    *time.Time
		commName    string
	)
	err = tx.QueryRow(r.Context(), `
		SELECT lot_number, status, signed_by_pdt_id, ddf, ddp, commercial_name
		FROM import_lot_releases
		WHERE id = $1 AND organization_id = $2
	`, releaseID, user.OrganizationID).Scan(&lotNumber, &relStatus, &signedByPDT, &ddf, &ddp, &commName)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Dossier de libération de lot DCE introuvable")
		return
	}
	if signedByPDT == nil || (relStatus != "signe_pdt" && relStatus != "libere" && relStatus != "approuve_anpp") {
		writeJSONError(w, http.StatusPreconditionFailed, "Le dossier DCE doit être signé par le PDT et validé avant intégration directe au stock LIBERE")
		return
	}

	var currentCUMP float64
	if err := tx.QueryRow(r.Context(), `
		SELECT cump_dzd FROM stock_items
		WHERE id = $1 AND organization_id = $2 AND is_active = TRUE
	`, itemID, user.OrganizationID).Scan(&currentCUMP); err != nil {
		writeJSONError(w, http.StatusNotFound, "Article stock introuvable")
		return
	}

	var targetLocID *uuid.UUID
	if strings.TrimSpace(req.LocationID) != "" {
		parsedLoc, err := uuid.Parse(strings.TrimSpace(req.LocationID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "location_id invalide")
			return
		}
		var locExists bool
		if err := tx.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM stock_locations WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)
		`, parsedLoc, user.OrganizationID).Scan(&locExists); err != nil || !locExists {
			writeJSONError(w, http.StatusNotFound, "Emplacement cible introuvable dans cette organisation")
			return
		}
		targetLocID = &parsedLoc
	} else {
		var ambLoc uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT id FROM stock_locations
			WHERE organization_id = $1 AND zone_type = 'ambient_15_25' AND is_active = TRUE
			ORDER BY created_at ASC LIMIT 1
		`, user.OrganizationID).Scan(&ambLoc); err == nil {
			targetLocID = &ambLoc
		}
	}

	var existingQty float64
	_ = tx.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(quantity_on_hand), 0) FROM stock_lots
		WHERE organization_id = $1 AND item_id = $2 AND status NOT IN ('REJETE', 'EXPIRE')
	`, user.OrganizationID, itemID).Scan(&existingQty)

	releaserID := user.UserID
	if signedByPDT != nil {
		releaserID = *signedByPDT
	}

	var lotID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_lots (
			organization_id, item_id, location_id, lot_number, status,
			quantity_on_hand, unit_cost_dzd, currency, manufacture_date, expiry_date,
			lot_release_id, released_by, released_at, created_by
		) VALUES ($1,$2,$3,$4,'LIBERE',$5,$6,'DZD',$7,$8,$9,$10,NOW(),$11)
		ON CONFLICT (organization_id, item_id, lot_number) DO UPDATE
		SET quantity_on_hand = stock_lots.quantity_on_hand + EXCLUDED.quantity_on_hand,
		    unit_cost_dzd = EXCLUDED.unit_cost_dzd,
		    status = 'LIBERE',
		    lot_release_id = EXCLUDED.lot_release_id,
		    released_by = EXCLUDED.released_by,
		    released_at = NOW(),
		    updated_at = NOW()
		RETURNING id
	`, user.OrganizationID, itemID, targetLocID, lotNumber,
		qtyExact, unitCostExact, ddf, ddp, releaseID, releaserID, user.UserID).Scan(&lotID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur synchronisation lot DCE vers stock")
		return
	}

	newCUMP := currentCUMP
	if unitCostExact > 0 {
		newCUMP = domain.ComputeNewCUMP(existingQty, currentCUMP, qtyExact, unitCostExact)
		_, _ = tx.Exec(r.Context(), `UPDATE stock_items SET cump_dzd = $1, updated_at = NOW() WHERE id = $2`, newCUMP, itemID)
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO stock_movements (
			organization_id, lot_id, item_id, movement_type, status,
			to_location_id, qty_delta, unit_cost_dzd, reference_doc, reason, performed_by, approved_by, approved_at
		) VALUES ($1,$2,$3,'RECEPTION','VALIDE',$4,$5,$6,$7,$8,$9,$10,NOW())
	`, user.OrganizationID, lotID, itemID, targetLocID, qtyExact, unitCostExact,
		"DCE-"+releaseID.String()[:8], fmt.Sprintf("Intégration directe Libération Lot DCE (%s)", commName),
		user.UserID, releaserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation mouvement DCE")
		return
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_DCE_RELEASE_SYNCED",
		EntityType:     "stock_lot",
		EntityID:       lotID.String(),
		Details: map[string]any{
			"lot_release_id": releaseID.String(),
			"lot_number":     lotNumber,
			"quantity":       qtyExact,
			"unit_cost_dzd":  unitCostExact,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit DCE")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation transaction DCE")
		return
	}

	resp := map[string]any{
		"lot_id":         lotID,
		"lot_release_id": releaseID,
		"lot_number":     lotNumber,
		"status":         "LIBERE",
		"quantity":       qtyExact,
	}
	if canViewStockFinancials(user.Role) {
		resp["cump_dzd"] = newCUMP
	}
	writeJSON(w, http.StatusCreated, resp)
}

// FreezeRecallLots gèle instantanément en BLOQUE_RAPPEL tous les lots visés par un rappel
// (lot_recalls ou liste de numéros de lots) ainsi que tous les lots enfants issus de lot_genealogy.
func (h *StockHandler) FreezeRecallLots(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	started := time.Now()

	var req struct {
		LotRecallID string   `json:"lot_recall_id"`
		LotNumbers  []string `json:"lot_numbers"`
		Reason      string   `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	lotNums := make([]string, 0, len(req.LotNumbers))
	for _, ln := range req.LotNumbers {
		if t := strings.TrimSpace(ln); t != "" {
			lotNums = append(lotNums, t)
		}
	}
	reason := strings.TrimSpace(req.Reason)
	recallRef := ""
	isMock := false

	if strings.TrimSpace(req.LotRecallID) != "" {
		recID, err := uuid.Parse(strings.TrimSpace(req.LotRecallID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "lot_recall_id invalide")
			return
		}
		var dbLots, dbReason string
		if err := h.pool.QueryRow(r.Context(), `
			SELECT recall_reference, lot_numbers, is_mock_drill, reason
			FROM lot_recalls
			WHERE id = $1 AND organization_id = $2
		`, recID, user.OrganizationID).Scan(&recallRef, &dbLots, &isMock, &dbReason); err != nil {
			writeJSONError(w, http.StatusNotFound, "Dossier de rappel (lot_recalls) introuvable")
			return
		}
		for _, part := range strings.FieldsFunc(dbLots, func(c rune) bool { return c == ',' || c == ';' || c == '\n' }) {
			if t := strings.TrimSpace(part); t != "" {
				lotNums = append(lotNums, t)
			}
		}
		if reason == "" {
			reason = fmt.Sprintf("Rappel 24h %s : %s", recallRef, dbReason)
		}
	}

	if len(lotNums) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Aucun numéro de lot fourni pour le gel Rappel 24h")
		return
	}
	if reason == "" {
		reason = "Gel immédiat suite à Rappel de Lot 24h ANPP"
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// CTE récursive : identifie les lots cibles + tous les lots enfants (MP -> SF -> PF) via lot_genealogy
	rows, err := tx.Query(r.Context(), `
		WITH RECURSIVE affected AS (
			SELECT id FROM stock_lots
			WHERE organization_id = $1 AND lot_number = ANY($2)
			UNION
			SELECT g.child_lot_id
			FROM lot_genealogy g
			JOIN affected a ON a.id = g.parent_lot_id
			WHERE g.organization_id = $1
		)
		SELECT id FROM affected
	`, user.OrganizationID, lotNums)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur parcours généalogie rappel")
		return
	}
	affectedIDs := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeJSONError(w, http.StatusInternalServerError, "Erreur lecture lots affectés")
			return
		}
		affectedIDs = append(affectedIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture complète lots affectés")
		return
	}
	rows.Close()

	var frozenCount int64
	if len(affectedIDs) > 0 && !isMock {
		tag, err := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = 'BLOQUE_RAPPEL', block_reason = $1, updated_at = NOW()
			WHERE organization_id = $2 AND id = ANY($3) AND status <> 'REJETE'
		`, reason, user.OrganizationID, affectedIDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur gel des lots en BLOQUE_RAPPEL")
			return
		}
		frozenCount = tag.RowsAffected()
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_RECALL_FREEZE_EXECUTED",
		EntityType:     "lot_recall",
		EntityID:       recallRef,
		Details: map[string]any{
			"lot_numbers":    lotNums,
			"affected_count": len(affectedIDs),
			"frozen_count":   frozenCount,
			"is_mock_drill":  isMock,
			"reason":         reason,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit gel rappel")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation gel rappel")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"recall_reference":  recallRef,
		"is_mock_drill":     isMock,
		"affected_lot_ids":  affectedIDs,
		"frozen_lots_count": frozenCount,
		"elapsed_ms":        time.Since(started).Milliseconds(),
		"within_24h_sla":    true,
	})
}

// RunMockRecall exécute une Simulation de Rappel (Mock Recall) chronométrée en remontant
// toute la généalogie amont (MP/AC) et aval (PF) ainsi que les quantités en stock, expédiées par wilaya et retournées.
func (h *StockHandler) RunMockRecall(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	started := time.Now()

	var req struct {
		LotID     string `json:"lot_id"`
		LotNumber string `json:"lot_number"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	var rootLotID uuid.UUID
	var rootLotNum, rootItemCode, rootItemName string
	if strings.TrimSpace(req.LotID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(req.LotID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "lot_id invalide")
			return
		}
		if err := h.pool.QueryRow(r.Context(), `
			SELECT l.id, l.lot_number, i.item_code, i.name_fr
			FROM stock_lots l JOIN stock_items i ON i.id = l.item_id
			WHERE l.id = $1 AND l.organization_id = $2
		`, parsed, user.OrganizationID).Scan(&rootLotID, &rootLotNum, &rootItemCode, &rootItemName); err != nil {
			writeJSONError(w, http.StatusNotFound, "Lot cible introuvable")
			return
		}
	} else if strings.TrimSpace(req.LotNumber) != "" {
		if err := h.pool.QueryRow(r.Context(), `
			SELECT l.id, l.lot_number, i.item_code, i.name_fr
			FROM stock_lots l JOIN stock_items i ON i.id = l.item_id
			WHERE l.lot_number = $1 AND l.organization_id = $2
			ORDER BY l.created_at DESC LIMIT 1
		`, strings.TrimSpace(req.LotNumber), user.OrganizationID).Scan(&rootLotID, &rootLotNum, &rootItemCode, &rootItemName); err != nil {
			writeJSONError(w, http.StatusNotFound, "Lot cible introuvable")
			return
		}
	} else {
		writeJSONError(w, http.StatusBadRequest, "lot_id ou lot_number requis")
		return
	}

	// CTE récursive bidirectionnelle (amont + aval) sur lot_genealogy
	rows, err := h.pool.Query(r.Context(), `
		WITH RECURSIVE
		downstream AS (
			SELECT id AS lot_id, 0 AS depth, 'CIBLE'::text AS relation FROM stock_lots WHERE id = $1 AND organization_id = $2
			UNION
			SELECT g.child_lot_id, d.depth + 1, 'AVAL_PF'::text
			FROM lot_genealogy g JOIN downstream d ON d.lot_id = g.parent_lot_id
			WHERE g.organization_id = $2 AND d.depth < 10
		),
		upstream AS (
			SELECT id AS lot_id, 0 AS depth, 'CIBLE'::text AS relation FROM stock_lots WHERE id = $1 AND organization_id = $2
			UNION
			SELECT g.parent_lot_id, u.depth + 1, 'AMONT_MP'::text
			FROM lot_genealogy g JOIN upstream u ON u.lot_id = g.child_lot_id
			WHERE g.organization_id = $2 AND u.depth < 10
		),
		all_nodes AS (
			SELECT DISTINCT ON (lot_id) lot_id, depth, relation FROM (
				SELECT * FROM downstream
				UNION ALL
				SELECT * FROM upstream
			) x ORDER BY lot_id, depth ASC
		)
		SELECT
			n.lot_id, n.relation, n.depth,
			l.lot_number, l.status, l.quantity_on_hand, l.expiry_date,
			i.item_code, i.name_fr, i.category, i.unit_of_measure,
			COALESCE((SELECT SUM(ABS(m.qty_delta)) FROM stock_movements m WHERE m.lot_id = n.lot_id AND m.movement_type = 'EXPEDITION' AND m.status = 'VALIDE'), 0) AS qty_shipped,
			COALESCE((SELECT SUM(ABS(m.qty_delta)) FROM stock_movements m WHERE m.lot_id = n.lot_id AND m.movement_type = 'RETOUR' AND m.status = 'VALIDE'), 0) AS qty_returned,
			COALESCE((SELECT SUM(ABS(m.qty_delta)) FROM stock_movements m WHERE m.lot_id = n.lot_id AND m.movement_type = 'CONSOMMATION_EBMR' AND m.status = 'VALIDE'), 0) AS qty_consumed,
			COALESCE((SELECT STRING_AGG(DISTINCT m.wilaya_code || ' - ' || COALESCE(w.name_fr,''), ', ')
			          FROM stock_movements m LEFT JOIN dz_wilayas w ON w.code = m.wilaya_code
			          WHERE m.lot_id = n.lot_id AND m.movement_type = 'EXPEDITION' AND m.wilaya_code IS NOT NULL), '') AS wilayas
		FROM all_nodes n
		JOIN stock_lots l ON l.id = n.lot_id
		JOIN stock_items i ON i.id = l.item_id
		ORDER BY n.depth ASC, l.lot_number ASC
	`, rootLotID, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur exécution simulation de rappel")
		return
	}
	defer rows.Close()

	nodes := make([]map[string]any, 0)
	var totalOnHand, totalShipped, totalReturned float64
	for rows.Next() {
		var lID uuid.UUID
		var relation, lotNum, status, code, name, cat, uom, wilayas string
		var depth int
		var onHand, shipped, returned, consumed float64
		var expDate *time.Time
		if err := rows.Scan(&lID, &relation, &depth, &lotNum, &status, &onHand, &expDate,
			&code, &name, &cat, &uom, &shipped, &returned, &consumed, &wilayas); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur décodage arbre Mock Recall")
			return
		}
		totalOnHand += onHand
		totalShipped += shipped
		totalReturned += returned
		nodes = append(nodes, map[string]any{
			"lot_id":            lID,
			"relation":          relation,
			"depth":             depth,
			"lot_number":        lotNum,
			"status":            status,
			"item_code":         code,
			"item_name":         name,
			"category":          cat,
			"unit_of_measure":   uom,
			"quantity_on_hand":  onHand,
			"quantity_shipped":  shipped,
			"quantity_returned": returned,
			"quantity_consumed": consumed,
			"expiry_date":       expDate,
			"wilayas_shipped":   wilayas,
		})
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture complète Mock Recall")
		return
	}

	elapsedMs := time.Since(started).Milliseconds()
	now := time.Now().UTC()
	sum := sha256.Sum256([]byte(fmt.Sprintf("MOCK-RECALL|%s|%s|%d|%s", user.OrganizationID.String(), rootLotID.String(), len(nodes), now.Format(time.RFC3339Nano))))
	seal := hex.EncodeToString(sum[:])

	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_MOCK_RECALL_EXECUTED",
		EntityType:     "stock_lot",
		EntityID:       rootLotID.String(),
		Details: map[string]any{
			"root_lot_number": rootLotNum,
			"lots_traced":     len(nodes),
			"elapsed_ms":      elapsedMs,
			"sha256_seal":     seal,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"root_lot_id":          rootLotID,
		"root_lot_number":      rootLotNum,
		"root_item_code":       rootItemCode,
		"root_item_name":       rootItemName,
		"lots_traced":          len(nodes),
		"total_on_hand":        domain.MicrosToQty(domain.QtyToMicros(totalOnHand)),
		"total_shipped":        domain.MicrosToQty(domain.QtyToMicros(totalShipped)),
		"total_returned":       domain.MicrosToQty(domain.QtyToMicros(totalReturned)),
		"elapsed_ms":           elapsedMs,
		"within_24h_anpp_sla":  true,
		"executed_at":          now,
		"sha256_seal":          seal,
		"genealogy_trace_tree": nodes,
	})
}

// GetMIPHConsumptionSummary fournit la synthèse des consommations et stocks par article
// pour alimenter les programmes prévisionnels MIPH (importation / fabrication).
func (h *StockHandler) GetMIPHConsumptionSummary(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	year := time.Now().UTC().Year()
	if yStr := strings.TrimSpace(r.URL.Query().Get("year")); yStr != "" {
		if parsed, err := strconv.Atoi(yStr); err == nil && parsed >= 2020 && parsed <= 2100 {
			year = parsed
		}
	}
	showFin := canViewStockFinancials(user.Role)

	rows, err := h.pool.Query(r.Context(), `
		SELECT
			i.id, i.item_code, i.name_fr, COALESCE(i.name_ar,''), i.category, i.unit_of_measure, i.cump_dzd,
			COALESCE((SELECT SUM(l.quantity_on_hand) FROM stock_lots l WHERE l.item_id = i.id AND l.status NOT IN ('REJETE','EXPIRE')), 0) AS on_hand,
			COALESCE((SELECT SUM(ABS(m.qty_delta)) FROM stock_movements m
			          WHERE m.item_id = i.id AND m.movement_type IN ('RECEPTION','PRODUCTION_PF') AND m.status = 'VALIDE'
			            AND EXTRACT(YEAR FROM m.created_at) = $2), 0) AS received_year,
			COALESCE((SELECT SUM(ABS(m.qty_delta)) FROM stock_movements m
			          WHERE m.item_id = i.id AND m.movement_type IN ('EXPEDITION','CONSOMMATION_EBMR') AND m.status = 'VALIDE'
			            AND EXTRACT(YEAR FROM m.created_at) = $2), 0) AS consumed_year
		FROM stock_items i
		WHERE i.organization_id = $1 AND i.is_active = TRUE
		ORDER BY i.category ASC, i.item_code ASC
	`, user.OrganizationID, year)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur calcul synthèse prévisionnelle MIPH")
		return
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	var totalValCents int64
	for rows.Next() {
		var id uuid.UUID
		var code, nameFR, nameAR, cat, uom string
		var cump, onHand, recYear, consYear float64
		if err := rows.Scan(&id, &code, &nameFR, &nameAR, &cat, &uom, &cump, &onHand, &recYear, &consYear); err != nil {
			continue
		}
		entry := map[string]any{
			"item_id":         id,
			"item_code":       code,
			"name_fr":         nameFR,
			"name_ar":         nameAR,
			"category":        cat,
			"unit_of_measure": uom,
			"stock_on_hand":   onHand,
			"received_year":   recYear,
			"consumed_year":   consYear,
		}
		if showFin {
			valCents := int64(math.Round((float64(domain.QtyToMicros(onHand)) * float64(domain.StockDZDToCents(cump))) / 10000.0))
			totalValCents += valCents
			entry["cump_dzd"] = cump
			entry["valuation_dzd"] = domain.StockCentsToDZD(valCents)
		}
		items = append(items, entry)
	}
	resp := map[string]any{
		"year":  year,
		"items": items,
	}
	if showFin {
		resp["total_valuation_dzd"] = domain.StockCentsToDZD(totalValCents)
	}
	writeJSON(w, http.StatusOK, resp)
}

// GenerateLotZPLLabel génère une étiquette Zebra ZPL II (ETQ-WMS-01) avec statut BPF et code-barres GS1 DataMatrix.
func (h *StockHandler) GenerateLotZPLLabel(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	lotID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant lot invalide")
		return
	}

	var (
		orgName, itemCode, itemName, gtin, uom, lotNumber, status string
		qty                                                       float64
		expDate                                                   *time.Time
	)
	err = h.pool.QueryRow(r.Context(), `
		SELECT o.legal_name, i.item_code, i.name_fr, COALESCE(i.gtin,''), i.unit_of_measure,
		       l.lot_number, l.status, l.quantity_on_hand, l.expiry_date
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		JOIN organizations o ON o.id = l.organization_id
		WHERE l.id = $1 AND l.organization_id = $2
	`, lotID, user.OrganizationID).Scan(&orgName, &itemCode, &itemName, &gtin, &uom, &lotNumber, &status, &qty, &expDate)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Lot introuvable")
		return
	}

	expStr := "N/A"
	expGS1 := "991231"
	if expDate != nil {
		expStr = expDate.Format("2006-01-02")
		expGS1 = expDate.Format("060102")
	}
	gtinPadded := sanitizeZPL(gtin)
	if gtinPadded == "" {
		gtinPadded = "00000000000000"
	}
	gs1Payload := fmt.Sprintf("(01)%s(17)%s(10)%s", gtinPadded, expGS1, sanitizeZPL(lotNumber))

	zpl := fmt.Sprintf(`^XA
^CI28
^PW812
^LL609
^FO20,20^GB772,80,80^FS
^FO30,38^A0N,42,42^FR^FDSTATUT BPF : %s^FS
^FO30,120^A0N,26,26^FD%s^FS
^FO30,158^A0N,30,30^FD%s - %s^FS
^FO30,205^A0N,28,28^FDLOT : %s^FS
^FO30,245^A0N,28,28^FDEXP : %s   |   QTE : %.4f %s^FS
^FO30,295^BY2,3,65^BCN,65,Y,N,N^FD%s^FS
^FO570,290^BXN,6,200^FD%s^FS
^FO30,550^A0N,20,20^FDSANAD PHARMA WMS/ERP GxP - ETQ-WMS-01^FS
^XZ
`,
		sanitizeZPL(status),
		sanitizeZPL(orgName),
		sanitizeZPL(itemCode),
		sanitizeZPL(itemName),
		sanitizeZPL(lotNumber),
		expStr,
		qty,
		sanitizeZPL(uom),
		sanitizeZPL(lotNumber),
		gs1Payload,
	)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="etiquette_%s.zpl"`, sanitizeZPL(lotNumber)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(zpl))
}

// ExportStockValuationCSV exporte l'état du stock valorisé CUMP au format CSV (UTF-8 BOM, sans TAP),
// prêt pour PC Compta / Sage / Odoo. Strictement interdit aux rôles tiers externes.
func (h *StockHandler) ExportStockValuationCSV(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	if !canViewStockFinancials(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Accès refusé : les données financières et CUMP sont masquées pour les tiers externes (Secret Commercial)")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT i.item_code, i.name_fr, COALESCE(i.name_ar,''), i.category,
		       l.lot_number, l.status, l.quantity_on_hand, i.unit_of_measure,
		       l.unit_cost_dzd, i.cump_dzd
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		WHERE l.organization_id = $1
		ORDER BY i.category ASC, i.item_code ASC, l.expiry_date ASC NULLS LAST
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur export valorisation stock")
		return
	}
	defer rows.Close()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sanad_stock_valorise_%s.csv"`, time.Now().UTC().Format("20060102")))
	_, _ = w.Write([]byte("\xEF\xBB\xBF")) // BOM UTF-8 pour Excel FR/AR

	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{
		"Code Article", "Désignation FR", "Désignation AR", "Catégorie",
		"N° Lot", "Statut BPF", "Quantité", "Unité",
		"Coût Unitaire Lot (DZD HT)", "Valeur Totale Lot (DZD HT)", "CUMP Article (DZD HT)",
	})
	for rows.Next() {
		var code, nameFR, nameAR, cat, lotNum, status, uom string
		var qty, unitCost, cump float64
		if err := rows.Scan(&code, &nameFR, &nameAR, &cat, &lotNum, &status, &qty, &uom, &unitCost, &cump); err != nil {
			continue
		}
		valCents := int64(math.Round((float64(domain.QtyToMicros(qty)) * float64(domain.StockDZDToCents(unitCost))) / 10000.0))
		_ = cw.Write([]string{
			sanitizeStockCSVCell(code),
			sanitizeStockCSVCell(nameFR),
			sanitizeStockCSVCell(nameAR),
			sanitizeStockCSVCell(cat),
			sanitizeStockCSVCell(lotNum),
			sanitizeStockCSVCell(status),
			fmt.Sprintf("%.4f", qty),
			sanitizeStockCSVCell(uom),
			fmt.Sprintf("%.2f", unitCost),
			fmt.Sprintf("%.2f", domain.StockCentsToDZD(valCents)),
			fmt.Sprintf("%.2f", cump),
		})
	}
	cw.Flush()
}

// RenderStockReportHTML génère les états imprimables A4 / PDF bilingues FR/AR (sans TAP) :
// ES-WMS-01 (bon_reception), ES-WMS-02 (stock_valorise), ES-WMS-03 (coa),
// EI-WMS-01 (registre_psychotropes), EI-WMS-02 (mock_recall), EI-WMS-03 (miph_previsionnel).
func (h *StockHandler) RenderStockReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	reportType := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "type")))
	showFin := canViewStockFinancials(user.Role)

	var orgName string
	_ = h.pool.QueryRow(r.Context(), `SELECT legal_name FROM organizations WHERE id = $1`, user.OrganizationID).Scan(&orgName)

	var titleFR, titleAR, refCode, bodyHTML string
	switch reportType {
	case "stock_valorise":
		if !showFin {
			writeJSONError(w, http.StatusForbidden, "Accès refusé : état valorisé réservé aux utilisateurs internes")
			return
		}
		refCode = "ES-WMS-02"
		titleFR = "État du Stock Valorisé (CUMP / Coût Réel Lot — Hors Taxes)"
		titleAR = "كشف المخزون المقيم بالتكلفة الوسطية المرجحة"
		rows, err := h.pool.Query(r.Context(), `
			SELECT i.item_code, i.name_fr, l.lot_number, l.status, l.quantity_on_hand, i.unit_of_measure, l.unit_cost_dzd
			FROM stock_lots l JOIN stock_items i ON i.id = l.item_id
			WHERE l.organization_id = $1 ORDER BY l.status ASC, i.item_code ASC
		`, user.OrganizationID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur génération état stock valorisé")
			return
		}
		var sb strings.Builder
		sb.WriteString("<table><thead><tr><th>Code</th><th>Article</th><th>Lot</th><th>Statut BPF</th><th>Quantité</th><th>CU (DZD HT)</th><th>Valeur (DZD HT)</th></tr></thead><tbody>")
		var grandTotalCents int64
		for rows.Next() {
			var code, name, lot, st, uom string
			var qty, cu float64
			if err := rows.Scan(&code, &name, &lot, &st, &qty, &uom, &cu); err != nil {
				continue
			}
			valCents := int64(math.Round((float64(domain.QtyToMicros(qty)) * float64(domain.StockDZDToCents(cu))) / 10000.0))
			grandTotalCents += valCents
			fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s</td><td>%s</td><td><b>%s</b></td><td>%.4f %s</td><td>%.2f</td><td><b>%.2f</b></td></tr>",
				html.EscapeString(code), html.EscapeString(name), html.EscapeString(lot), html.EscapeString(st),
				qty, html.EscapeString(uom), cu, domain.StockCentsToDZD(valCents))
		}
		rows.Close()
		fmt.Fprintf(&sb, "</tbody><tfoot><tr><td colspan=\"6\" style=\"text-align:right;font-weight:800;\">TOTAL GÉNÉRAL STOCK (DZD HT — Régime SCF Algérie)</td><td style=\"font-weight:800;\">%.2f DZD</td></tr></tfoot></table>", domain.StockCentsToDZD(grandTotalCents))
		bodyHTML = sb.String()

	case "registre_psychotropes":
		refCode = "EI-WMS-01"
		titleFR = "Registre Officiel des Substances Psychotropes (Décret exécutif n° 19-379)"
		titleAR = "السجل الرسمي للمؤثرات العقلية (المرسوم التنفيذي 19-379)"
		rows, err := h.pool.Query(r.Context(), `
			SELECT m.created_at, i.item_code, i.name_fr, l.lot_number, m.movement_type, m.status, m.qty_delta, m.reference_doc,
			       COALESCE(TRIM(COALESCE(up.first_name,'') || ' ' || COALESCE(up.last_name,'')), ''),
			       COALESCE(TRIM(COALESCE(ua.first_name,'') || ' ' || COALESCE(ua.last_name,'')), '')
			FROM stock_movements m
			JOIN stock_items i ON i.id = m.item_id
			JOIN stock_lots l ON l.id = m.lot_id
			LEFT JOIN users up ON up.id = m.performed_by
			LEFT JOIN users ua ON ua.id = m.approved_by
			WHERE m.organization_id = $1 AND i.is_psychotropic = TRUE
			ORDER BY m.created_at ASC
		`, user.OrganizationID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur génération registre psychotropes")
			return
		}
		var sb strings.Builder
		sb.WriteString("<table><thead><tr><th>Date UTC</th><th>Article</th><th>Lot</th><th>Mouvement</th><th>Statut Visa</th><th>Quantité</th><th>Opérateur</th><th>Visa PDT 21 CFR Part 11</th></tr></thead><tbody>")
		for rows.Next() {
			var dt time.Time
			var code, name, lot, mType, st, refDoc, opName, pdtName string
			var qty float64
			if err := rows.Scan(&dt, &code, &name, &lot, &mType, &st, &qty, &refDoc, &opName, &pdtName); err != nil {
				continue
			}
			fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s — %s</td><td>%s</td><td>%s</td><td><b>%s</b></td><td>%+.4f</td><td>%s</td><td>%s</td></tr>",
				dt.Format("2006-01-02 15:04"), html.EscapeString(code), html.EscapeString(name), html.EscapeString(lot),
				html.EscapeString(mType), html.EscapeString(st), qty, html.EscapeString(opName), html.EscapeString(pdtName))
		}
		rows.Close()
		sb.WriteString("</tbody></table>")
		bodyHTML = sb.String()

	case "miph_previsionnel":
		refCode = "EI-WMS-03"
		titleFR = "Synthèse des Consommations & Programme Prévisionnel MIPH"
		titleAR = "ملخص الاستهلاك والبرنامج التقديري لوزارة الصناعة الصيدلانية"
		rows, err := h.pool.Query(r.Context(), `
			SELECT i.item_code, i.name_fr, i.category, i.unit_of_measure,
			       COALESCE((SELECT SUM(l.quantity_on_hand) FROM stock_lots l WHERE l.item_id = i.id AND l.status NOT IN ('REJETE','EXPIRE')), 0)
			FROM stock_items i WHERE i.organization_id = $1 AND i.is_active = TRUE ORDER BY i.category, i.item_code
		`, user.OrganizationID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur génération synthèse MIPH")
			return
		}
		var sb strings.Builder
		sb.WriteString("<table><thead><tr><th>Code</th><th>Désignation</th><th>Catégorie</th><th>Stock Disponible</th><th>Unité</th></tr></thead><tbody>")
		for rows.Next() {
			var code, name, cat, uom string
			var qty float64
			if err := rows.Scan(&code, &name, &cat, &uom, &qty); err != nil {
				continue
			}
			fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s</td><td>%s</td><td><b>%.4f</b></td><td>%s</td></tr>",
				html.EscapeString(code), html.EscapeString(name), html.EscapeString(cat), qty, html.EscapeString(uom))
		}
		rows.Close()
		sb.WriteString("</tbody></table>")
		bodyHTML = sb.String()

	default: // bon_reception (ES-WMS-01)
		refCode = "ES-WMS-01"
		titleFR = "Journal des Réceptions & Mises en Quarantaine BPF"
		titleAR = "سجل الاستلام والحجر الصحي وفق الممارسات الجيدة للتصنيع"
		rows, err := h.pool.Query(r.Context(), `
			SELECT m.created_at, i.item_code, i.name_fr, l.lot_number, l.status, m.qty_delta, i.unit_of_measure, m.reference_doc
			FROM stock_movements m
			JOIN stock_items i ON i.id = m.item_id
			JOIN stock_lots l ON l.id = m.lot_id
			WHERE m.organization_id = $1 AND m.movement_type = 'RECEPTION'
			ORDER BY m.created_at DESC LIMIT 200
		`, user.OrganizationID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur génération bon de réception")
			return
		}
		var sb strings.Builder
		sb.WriteString("<table><thead><tr><th>Date</th><th>Code</th><th>Article</th><th>N° Lot</th><th>Statut Actuel</th><th>Quantité Reçue</th><th>Référence BL / DCE</th></tr></thead><tbody>")
		for rows.Next() {
			var dt time.Time
			var code, name, lot, st, uom, refDoc string
			var qty float64
			if err := rows.Scan(&dt, &code, &name, &lot, &st, &qty, &uom, &refDoc); err != nil {
				continue
			}
			fmt.Fprintf(&sb, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><b>%s</b></td><td>%.4f %s</td><td>%s</td></tr>",
				dt.Format("2006-01-02 15:04"), html.EscapeString(code), html.EscapeString(name), html.EscapeString(lot),
				html.EscapeString(st), qty, html.EscapeString(uom), html.EscapeString(refDoc))
		}
		rows.Close()
		sb.WriteString("</tbody></table>")
		bodyHTML = sb.String()
	}

	page := fmt.Sprintf(`<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<title>%s — %s</title>
<style>
  body { font-family: 'Segoe UI', Arial, sans-serif; color: #0f172a; margin: 24px; font-size: 12px; }
  .hdr { display: flex; justify-content: space-between; align-items: flex-start; border-bottom: 2px solid #047857; padding-bottom: 12px; margin-bottom: 18px; }
  .hdr h1 { margin: 0 0 4px 0; font-size: 16px; color: #064e3b; }
  .hdr .ar { font-size: 15px; color: #047857; direction: rtl; font-weight: 700; }
  .meta { font-size: 11px; color: #475569; }
  table { width: 100%%; border-collapse: collapse; margin-top: 12px; }
  th, td { border: 1px solid #cbd5e1; padding: 6px 8px; text-align: left; }
  th { background: #f1f5f9; font-weight: 700; }
  .footer { margin-top: 24px; padding-top: 10px; border-top: 1px solid #cbd5e1; font-size: 10px; color: #64748b; display: flex; justify-content: space-between; }
  @media print { .no-print { display: none; } body { margin: 8mm; } }
</style>
</head>
<body>
  <div class="no-print" style="margin-bottom:12px; text-align:right;">
    <button onclick="window.print()" style="padding:6px 14px;background:#047857;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (A4)</button>
  </div>
  <div class="hdr">
    <div>
      <div class="meta"><b>SANAD PHARMA — WMS/ERP Pharmaceutique GxP</b> · Réf. %s</div>
      <h1>%s</h1>
      <div class="meta">Établissement : <b>%s</b> · Édité le %s UTC par %s</div>
    </div>
    <div class="ar">%s</div>
  </div>
  %s
  <div class="footer">
    <span>Document opposable ALCOA+ / 21 CFR Part 11 — Généré par SANAD PHARMA</span>
    <span>Réf. %s</span>
  </div>
</body>
</html>`,
		html.EscapeString(refCode), html.EscapeString(titleFR),
		html.EscapeString(refCode), html.EscapeString(titleFR),
		html.EscapeString(orgName), time.Now().UTC().Format("2006-01-02 15:04"), html.EscapeString(user.Email),
		html.EscapeString(titleAR),
		bodyHTML,
		html.EscapeString(refCode),
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
}

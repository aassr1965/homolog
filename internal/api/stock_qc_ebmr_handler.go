package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/domain"
)

// ============================================================================
// Lot 3.8.3 : Contrôle Qualité (√n+1, CoA) & Atelier Fabrication eBMR
// ============================================================================

// CreateQCSample enregistre un prélèvement CQ (plan √n+1) et déduit la quantité
// prélevée du lot vers la zone Échantillothèque CQ (PRELEVEMENT_CQ).
func (h *StockHandler) CreateQCSample(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}

	var req struct {
		LotID           string  `json:"lot_id"`
		SampleQty       float64 `json:"sample_qty"`
		TotalContainers int     `json:"total_containers"`
		Notes           string  `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	lotID, err := uuid.Parse(strings.TrimSpace(req.LotID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "lot_id invalide")
		return
	}
	sampleMic := domain.QtyToMicros(req.SampleQty)
	if sampleMic <= 0 {
		writeJSONError(w, http.StatusBadRequest, "sample_qty doit être strictement positif")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var (
		itemID      uuid.UUID
		lotNumber   string
		lotStatus   string
		qtyOnHand   float64
		qtyReserved float64
		unitCost    float64
		fromLocID   *uuid.UUID
		uom         string
	)
	err = tx.QueryRow(r.Context(), `
		SELECT l.item_id, l.lot_number, l.status, l.quantity_on_hand, l.quantity_reserved,
		       l.unit_cost_dzd, l.location_id, i.unit_of_measure
		FROM stock_lots l
		JOIN stock_items i ON i.id = l.item_id
		WHERE l.id = $1 AND l.organization_id = $2
		FOR UPDATE OF l
	`, lotID, user.OrganizationID).Scan(
		&itemID, &lotNumber, &lotStatus, &qtyOnHand, &qtyReserved, &unitCost, &fromLocID, &uom,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Lot introuvable")
		return
	}
	if lotStatus != "QUARANTAINE" && lotStatus != "QUARANTAINE_RETOUR" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Prélèvement CQ autorisé uniquement sur lot en quarantaine (statut actuel : %s)", lotStatus))
		return
	}
	availMic := domain.QtyToMicros(qtyOnHand) - domain.QtyToMicros(qtyReserved)
	if sampleMic > availMic {
		writeJSONError(w, http.StatusConflict, "Quantité disponible insuffisante pour le prélèvement CQ")
		return
	}

	// Comptage des contenants SSCC enregistrés sur le lot (règle BPF √n + 1)
	var ssccCount int
	_ = tx.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM stock_containers
		WHERE organization_id = $1 AND lot_id = $2 AND status = 'ACTIF'
	`, user.OrganizationID, lotID).Scan(&ssccCount)

	totalContainers := ssccCount
	if totalContainers <= 0 {
		if req.TotalContainers > 0 {
			totalContainers = req.TotalContainers
		} else {
			totalContainers = 1
		}
	}
	containersToSample := domain.ComputeQCSampleContainers(totalContainers)

	// Recherche de la zone Échantillothèque CQ si initialisée
	var qcLocID *uuid.UUID
	var foundLoc uuid.UUID
	if err := tx.QueryRow(r.Context(), `
		SELECT id FROM stock_locations
		WHERE organization_id = $1 AND zone_type = 'qc_sample' AND is_active = TRUE
		ORDER BY created_at ASC LIMIT 1
	`, user.OrganizationID).Scan(&foundLoc); err == nil {
		qcLocID = &foundLoc
	}

	sampleQty := domain.MicrosToQty(sampleMic)
	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_lots
		SET quantity_on_hand = quantity_on_hand - $1, updated_at = NOW()
		WHERE id = $2
	`, sampleQty, lotID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur déduction prélèvement CQ")
		return
	}

	sampleCode := fmt.Sprintf("ECH-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))
	var sampleID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_qc_samples (
			organization_id, lot_id, item_id, sample_code,
			total_containers, containers_to_sample, sample_qty, unit_of_measure,
			status, cq_notes, sampled_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'PRELEVE',$9,$10)
		RETURNING id
	`, user.OrganizationID, lotID, itemID, sampleCode,
		totalContainers, containersToSample, sampleQty, uom,
		strings.TrimSpace(req.Notes), user.UserID).Scan(&sampleID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement prélèvement CQ")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO stock_movements (
			organization_id, lot_id, item_id, movement_type, status,
			from_location_id, to_location_id, qty_delta, unit_cost_dzd,
			reference_doc, reason, performed_by
		) VALUES ($1,$2,$3,'PRELEVEMENT_CQ','VALIDE',$4,$5,$6,$7,$8,$9,$10)
	`, user.OrganizationID, lotID, itemID, fromLocID, qcLocID,
		-sampleQty, unitCost, sampleCode,
		fmt.Sprintf("Prélèvement CQ √n+1 (%d/%d contenants)", containersToSample, totalContainers),
		user.UserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation mouvement prélèvement CQ")
		return
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_QC_SAMPLE_CREATED",
		EntityType:     "stock_qc_sample",
		EntityID:       sampleID.String(),
		Details: map[string]any{
			"sample_code":          sampleCode,
			"lot_number":           lotNumber,
			"total_containers":     totalContainers,
			"containers_to_sample": containersToSample,
			"sample_qty":           sampleQty,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit CQ")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation transaction CQ")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                   sampleID,
		"sample_code":          sampleCode,
		"lot_id":               lotID,
		"total_containers":     totalContainers,
		"containers_to_sample": containersToSample,
		"sample_qty":           sampleQty,
		"unit_of_measure":      uom,
		"status":               "PRELEVE",
	})
}

// SubmitQCResults permet à l'Analyste CQ (STOCK_CQ) de saisir les résultats analytiques
// et sa conclusion technique (CONFORME | NON_CONFORME) sans pouvoir libérer le lot (SoD strict).
func (h *StockHandler) SubmitQCResults(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	sampleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant prélèvement invalide")
		return
	}

	var req struct {
		AnalyticalResults json.RawMessage `json:"analytical_results"`
		CQConclusion      string          `json:"cq_conclusion"`
		CQNotes           string          `json:"cq_notes"`
		PotencyPct        *float64        `json:"potency_pct"`
		MoisturePct       *float64        `json:"moisture_pct"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	conclusion := strings.ToUpper(strings.TrimSpace(req.CQConclusion))
	if conclusion != "CONFORME" && conclusion != "NON_CONFORME" {
		writeJSONError(w, http.StatusBadRequest, "cq_conclusion doit être CONFORME ou NON_CONFORME")
		return
	}
	if len(req.AnalyticalResults) == 0 {
		req.AnalyticalResults = json.RawMessage("[]")
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var (
		lotID      uuid.UUID
		sampleCode string
		curStatus  string
	)
	err = tx.QueryRow(r.Context(), `
		SELECT lot_id, sample_code, status
		FROM stock_qc_samples
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, sampleID, user.OrganizationID).Scan(&lotID, &sampleCode, &curStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Prélèvement CQ introuvable")
		return
	}
	if curStatus == "LIBERE_PDT" || curStatus == "REJETE_PDT" {
		writeJSONError(w, http.StatusConflict, "Ce prélèvement CQ est déjà clôturé par visa PDT")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_qc_samples
		SET analytical_results = $1, cq_conclusion = $2, cq_notes = $3,
		    status = 'ANALYSE_CQ', analyzed_by = $4, analyzed_at = NOW()
		WHERE id = $5
	`, []byte(req.AnalyticalResults), conclusion, strings.TrimSpace(req.CQNotes), user.UserID, sampleID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement résultats analytiques")
		return
	}

	// Si le CQ fournit le titre analytique (potency_pct) ou l'humidité (moisture_pct),
	// on met à jour le lot pour que la centrale de pesée eBMR applique la correction de charge exacte.
	if req.PotencyPct != nil && *req.PotencyPct > 0 && *req.PotencyPct <= 150 {
		_, _ = tx.Exec(r.Context(), `UPDATE stock_lots SET potency_pct = $1, updated_at = NOW() WHERE id = $2`, *req.PotencyPct, lotID)
	}
	if req.MoisturePct != nil && *req.MoisturePct >= 0 && *req.MoisturePct < 100 {
		_, _ = tx.Exec(r.Context(), `UPDATE stock_lots SET moisture_pct = $1, updated_at = NOW() WHERE id = $2`, *req.MoisturePct, lotID)
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_QC_RESULTS_SUBMITTED",
		EntityType:     "stock_qc_sample",
		EntityID:       sampleID.String(),
		Details: map[string]any{
			"sample_code":   sampleCode,
			"cq_conclusion": conclusion,
			"potency_pct":   req.PotencyPct,
			"moisture_pct":  req.MoisturePct,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit CQ")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation résultats CQ")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":            sampleID,
		"sample_code":   sampleCode,
		"status":        "ANALYSE_CQ",
		"cq_conclusion": conclusion,
	})
}

// ReleaseQCLotPDT applique le visa légal 21 CFR Part 11 du Pharmacien Directeur Technique (STOCK_RELEASE_PDT)
// pour libérer (QUARANTAINE -> LIBERE) ou rejeter (REJETE) le lot et sceller le CoA en SHA-256.
// Séparation des tâches (SoD) : l'analyste ayant saisi les résultats ne peut pas libérer le lot.
func (h *StockHandler) ReleaseQCLotPDT(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	sampleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant prélèvement invalide")
		return
	}

	var req struct {
		Decision string `json:"decision"` // LIBERE | REJETE
		Reason   string `json:"reason"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	decision := strings.ToUpper(strings.TrimSpace(req.Decision))
	if decision != "LIBERE" && decision != "REJETE" {
		writeJSONError(w, http.StatusBadRequest, "decision doit être LIBERE ou REJETE")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeJSONError(w, http.StatusBadRequest, "Le motif réglementaire de décision PDT est obligatoire")
		return
	}

	// Re-authentification 21 CFR Part 11 obligatoire
	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, "stock_qc_sample", sampleID.String()) {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var (
		lotID        uuid.UUID
		sampleCode   string
		curStatus    string
		cqConclusion string
		resultsRaw   []byte
		analyzedBy   *uuid.UUID
	)
	err = tx.QueryRow(r.Context(), `
		SELECT lot_id, sample_code, status, cq_conclusion, analytical_results, analyzed_by
		FROM stock_qc_samples
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, sampleID, user.OrganizationID).Scan(&lotID, &sampleCode, &curStatus, &cqConclusion, &resultsRaw, &analyzedBy)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Prélèvement CQ introuvable")
		return
	}
	if curStatus != "ANALYSE_CQ" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Le prélèvement doit être au statut ANALYSE_CQ avant décision PDT (actuel : %s)", curStatus))
		return
	}
	// Contrôle SoD strict : l'analyste CQ ne peut pas auto-libérer le lot
	if analyzedBy != nil && *analyzedBy == user.UserID {
		writeJSONError(w, http.StatusForbidden, "Séparation des tâches (SoD) : l'analyste ayant saisi les résultats CQ ne peut pas signer la libération PDT du même lot")
		return
	}
	// Contrôle BPF / OOS (GXP-07) : interdiction de libérer un lot dont la conclusion CQ n'est pas CONFORME
	if decision == "LIBERE" && strings.ToUpper(strings.TrimSpace(cqConclusion)) != "CONFORME" {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Conformité BPF / OOS : impossible de libérer un lot dont la conclusion analytique CQ est %q (CONFORME exigé)", cqConclusion))
		return
	}

	now := time.Now().UTC()
	coaNumber := fmt.Sprintf("COA-%d-%s", now.Year(), strings.ToUpper(uuid.New().String()[:6]))
	canonical := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s",
		user.OrganizationID.String(), sampleID.String(), lotID.String(),
		decision, cqConclusion, string(resultsRaw), user.UserID.String(), now.Format(time.RFC3339Nano),
	)
	sum := sha256.Sum256([]byte(canonical))
	coaSHA256 := hex.EncodeToString(sum[:])

	sampleFinalStatus := "LIBERE_PDT"
	auditAction := "STOCK_QC_LOT_RELEASED"
	if decision == "LIBERE" {
		if _, err := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = 'LIBERE', block_reason = '', released_by = $1, released_at = NOW(), updated_at = NOW()
			WHERE id = $2 AND organization_id = $3
		`, user.UserID, lotID, user.OrganizationID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur libération du lot")
			return
		}
	} else {
		sampleFinalStatus = "REJETE_PDT"
		auditAction = "STOCK_QC_LOT_REJECTED"
		if _, err := tx.Exec(r.Context(), `
			UPDATE stock_lots
			SET status = 'REJETE', block_reason = $1, updated_at = NOW()
			WHERE id = $2 AND organization_id = $3
		`, strings.TrimSpace(req.Reason), lotID, user.OrganizationID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur rejet du lot")
			return
		}
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_qc_samples
		SET status = $1, coa_number = $2, coa_sha256 = $3, released_by = $4, released_at = NOW()
		WHERE id = $5
	`, sampleFinalStatus, coaNumber, coaSHA256, user.UserID, sampleID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur scellement CoA")
		return
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         auditAction,
		EntityType:     "stock_qc_sample",
		EntityID:       sampleID.String(),
		Details: map[string]any{
			"lot_id":      lotID.String(),
			"sample_code": sampleCode,
			"decision":    decision,
			"coa_number":  coaNumber,
			"coa_sha256":  coaSHA256,
			"reason":      strings.TrimSpace(req.Reason),
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit libération PDT")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation libération PDT")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sample_id":  sampleID,
		"lot_id":     lotID,
		"decision":   decision,
		"status":     sampleFinalStatus,
		"coa_number": coaNumber,
		"coa_sha256": coaSHA256,
	})
}

// GetCoA retourne le Certificat d'Analyse (CoA) structuré et scellé SHA-256 pour un prélèvement CQ.
func (h *StockHandler) GetCoA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	sampleID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant prélèvement invalide")
		return
	}

	var (
		sampleCode, status, cqConclusion, cqNotes, coaNumber, coaSHA256, uom string
		totalContainers, containersToSample                                  int
		sampleQty, potencyPct, moisturePct                                   float64
		resultsRaw                                                           []byte
		lotNumber, itemCode, itemNameFR, itemNameAR                          string
		analystName, pdtName                                                 string
		sampledAt                                                            time.Time
		analyzedAt, releasedAt                                               *time.Time
	)
	err = h.pool.QueryRow(r.Context(), `
		SELECT s.sample_code, s.status, s.cq_conclusion, s.cq_notes, s.coa_number, s.coa_sha256,
		       s.total_containers, s.containers_to_sample, s.sample_qty, s.unit_of_measure,
		       s.analytical_results, s.sampled_at, s.analyzed_at, s.released_at,
		       l.lot_number, COALESCE(l.potency_pct, 100.0), COALESCE(l.moisture_pct, 0.0),
		       i.item_code, i.name_fr, COALESCE(i.name_ar,''),
		       COALESCE(TRIM(COALESCE(ua.first_name,'') || ' ' || COALESCE(ua.last_name,'')), ''),
		       COALESCE(TRIM(COALESCE(ur.first_name,'') || ' ' || COALESCE(ur.last_name,'')), '')
		FROM stock_qc_samples s
		JOIN stock_lots l ON l.id = s.lot_id
		JOIN stock_items i ON i.id = s.item_id
		LEFT JOIN users ua ON ua.id = s.analyzed_by
		LEFT JOIN users ur ON ur.id = s.released_by
		WHERE s.id = $1 AND s.organization_id = $2
	`, sampleID, user.OrganizationID).Scan(
		&sampleCode, &status, &cqConclusion, &cqNotes, &coaNumber, &coaSHA256,
		&totalContainers, &containersToSample, &sampleQty, &uom,
		&resultsRaw, &sampledAt, &analyzedAt, &releasedAt,
		&lotNumber, &potencyPct, &moisturePct,
		&itemCode, &itemNameFR, &itemNameAR,
		&analystName, &pdtName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Certificat d'analyse introuvable")
		return
	}

	var results any
	_ = json.Unmarshal(resultsRaw, &results)

	writeJSON(w, http.StatusOK, map[string]any{
		"sample_id":            sampleID,
		"sample_code":          sampleCode,
		"coa_number":           coaNumber,
		"coa_sha256":           coaSHA256,
		"status":               status,
		"item_code":            itemCode,
		"item_name_fr":         itemNameFR,
		"item_name_ar":         itemNameAR,
		"lot_number":           lotNumber,
		"potency_pct":          potencyPct,
		"moisture_pct":         moisturePct,
		"total_containers":     totalContainers,
		"containers_to_sample": containersToSample,
		"sample_qty":           sampleQty,
		"unit_of_measure":      uom,
		"analytical_results":   results,
		"cq_conclusion":        cqConclusion,
		"cq_notes":             cqNotes,
		"analyst_name":         analystName,
		"pdt_signer_name":      pdtName,
		"sampled_at":           sampledAt,
		"analyzed_at":          analyzedAt,
		"released_at":          releasedAt,
	})
}

// ============================================================================
// Atelier Fabrication : BOM versionnées, Ordres de Fabrication, Vide de Ligne,
// Centrale de Pesée Logicielle & Clôture eBMR (Généalogie & Coût de revient)
// ============================================================================

// CreateBOM crée une nomenclature pharmaceutique versionnée (BOM) avec ses lignes composants.
func (h *StockHandler) CreateBOM(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	type bomLineIn struct {
		ComponentItemID        string  `json:"component_item_id"`
		TheoreticalQty         float64 `json:"theoretical_qty"`
		UnitOfMeasure          string  `json:"unit_of_measure"`
		TolerancePct           float64 `json:"tolerance_pct"`
		ApplyPotencyCorrection bool    `json:"apply_potency_correction"`
	}
	var req struct {
		BOMCode       string      `json:"bom_code"`
		TargetItemID  string      `json:"target_item_id"`
		Version       string      `json:"version"`
		BatchSize     float64     `json:"batch_size"`
		UnitOfMeasure string      `json:"unit_of_measure"`
		Lines         []bomLineIn `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.BOMCode = strings.TrimSpace(req.BOMCode)
	if req.BOMCode == "" || req.BatchSize <= 0 || len(req.Lines) == 0 {
		writeJSONError(w, http.StatusBadRequest, "bom_code, batch_size (> 0) et au moins une ligne composant sont obligatoires")
		return
	}
	targetItemID, err := uuid.Parse(strings.TrimSpace(req.TargetItemID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "target_item_id invalide")
		return
	}
	if req.Version == "" {
		req.Version = "1.0"
	}
	if req.UnitOfMeasure == "" {
		req.UnitOfMeasure = "boite"
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM stock_items WHERE id = $1 AND organization_id = $2)`, targetItemID, user.OrganizationID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusNotFound, "Article produit fini (target_item_id) introuvable")
		return
	}

	var bomID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_bom_headers (
			organization_id, bom_code, target_item_id, version, batch_size, unit_of_measure, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,'APPROUVEE',$7)
		RETURNING id
	`, user.OrganizationID, req.BOMCode, targetItemID, req.Version,
		domain.MicrosToQty(domain.QtyToMicros(req.BatchSize)), req.UnitOfMeasure, user.UserID).Scan(&bomID)
	if err != nil {
		writeJSONError(w, http.StatusConflict, "Erreur création BOM (code + version déjà existants ?)")
		return
	}

	createdLines := make([]map[string]any, 0, len(req.Lines))
	for _, ln := range req.Lines {
		compID, err := uuid.Parse(strings.TrimSpace(ln.ComponentItemID))
		if err != nil || ln.TheoreticalQty <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Ligne BOM invalide : component_item_id et theoretical_qty (> 0) requis")
			return
		}
		var compExists bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM stock_items WHERE id = $1 AND organization_id = $2)`, compID, user.OrganizationID).Scan(&compExists); err != nil || !compExists {
			writeJSONError(w, http.StatusNotFound, "Composant BOM introuvable dans ce tenant")
			return
		}
		uom := strings.TrimSpace(ln.UnitOfMeasure)
		if uom == "" {
			uom = "kg"
		}
		tol := ln.TolerancePct
		if tol <= 0 {
			tol = 2.0
		}
		var lineID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO stock_bom_lines (
				organization_id, bom_id, component_item_id, theoretical_qty, unit_of_measure, tolerance_pct, apply_potency_correction
			) VALUES ($1,$2,$3,$4,$5,$6,$7)
			RETURNING id
		`, user.OrganizationID, bomID, compID,
			domain.MicrosToQty(domain.QtyToMicros(ln.TheoreticalQty)),
			uom, tol, ln.ApplyPotencyCorrection).Scan(&lineID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur création ligne BOM")
			return
		}
		createdLines = append(createdLines, map[string]any{
			"id":                       lineID,
			"component_item_id":        compID,
			"theoretical_qty":          domain.MicrosToQty(domain.QtyToMicros(ln.TheoreticalQty)),
			"unit_of_measure":          uom,
			"tolerance_pct":            tol,
			"apply_potency_correction": ln.ApplyPotencyCorrection,
		})
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_BOM_CREATED",
		EntityType:     "stock_bom",
		EntityID:       bomID.String(),
		Details: map[string]any{
			"bom_code":    req.BOMCode,
			"version":     req.Version,
			"batch_size":  req.BatchSize,
			"lines_count": len(createdLines),
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit BOM")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation BOM")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":              bomID,
		"bom_code":        req.BOMCode,
		"target_item_id":  targetItemID,
		"version":         req.Version,
		"batch_size":      domain.MicrosToQty(domain.QtyToMicros(req.BatchSize)),
		"unit_of_measure": req.UnitOfMeasure,
		"lines":           createdLines,
	})
}

// ListBOMs retourne les nomenclatures (BOM) du tenant avec leurs lignes.
func (h *StockHandler) ListBOMs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT b.id, b.bom_code, b.target_item_id, i.item_code, i.name_fr,
		       b.version, b.batch_size, b.unit_of_measure, b.status, b.created_at
		FROM stock_bom_headers b
		JOIN stock_items i ON i.id = b.target_item_id
		WHERE b.organization_id = $1
		ORDER BY b.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement nomenclatures")
		return
	}
	defer rows.Close()

	boms := make([]map[string]any, 0)
	for rows.Next() {
		var id, targetID uuid.UUID
		var code, itemCode, itemName, version, uom, status string
		var batchSize float64
		var createdAt time.Time
		if err := rows.Scan(&id, &code, &targetID, &itemCode, &itemName, &version, &batchSize, &uom, &status, &createdAt); err != nil {
			continue
		}
		boms = append(boms, map[string]any{
			"id":               id,
			"bom_code":         code,
			"target_item_id":   targetID,
			"target_item_code": itemCode,
			"target_item_name": itemName,
			"version":          version,
			"batch_size":       batchSize,
			"unit_of_measure":  uom,
			"status":           status,
			"created_at":       createdAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"boms": boms})
}

// CreateProductionOrder crée un Ordre de Fabrication (eBMR) au statut PLANIFIE.
func (h *StockHandler) CreateProductionOrder(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	var req struct {
		OrderCode       string  `json:"order_code"`
		BOMID           string  `json:"bom_id"`
		TargetLotNumber string  `json:"target_lot_number"`
		PlannedQty      float64 `json:"planned_qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	bomID, err := uuid.Parse(strings.TrimSpace(req.BOMID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bom_id invalide")
		return
	}
	req.OrderCode = strings.TrimSpace(req.OrderCode)
	req.TargetLotNumber = strings.TrimSpace(req.TargetLotNumber)
	if req.OrderCode == "" {
		req.OrderCode = fmt.Sprintf("OF-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.New().String()[:5]))
	}
	if req.TargetLotNumber == "" || req.PlannedQty <= 0 {
		writeJSONError(w, http.StatusBadRequest, "target_lot_number et planned_qty (> 0) sont obligatoires")
		return
	}

	var targetItemID uuid.UUID
	if err := h.pool.QueryRow(r.Context(), `
		SELECT target_item_id FROM stock_bom_headers
		WHERE id = $1 AND organization_id = $2
	`, bomID, user.OrganizationID).Scan(&targetItemID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Nomenclature (BOM) introuvable")
		return
	}

	var orderID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO stock_production_orders (
			organization_id, order_code, bom_id, target_item_id, target_lot_number, planned_qty, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,'PLANIFIE',$7)
		RETURNING id
	`, user.OrganizationID, req.OrderCode, bomID, targetItemID, req.TargetLotNumber,
		domain.MicrosToQty(domain.QtyToMicros(req.PlannedQty)), user.UserID).Scan(&orderID)
	if err != nil {
		writeJSONError(w, http.StatusConflict, "Erreur création ordre de fabrication (order_code déjà utilisé ?)")
		return
	}

	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_PRODUCTION_ORDER_CREATED",
		EntityType:     "stock_production_order",
		EntityID:       orderID.String(),
		Details: map[string]any{
			"order_code":        req.OrderCode,
			"target_lot_number": req.TargetLotNumber,
			"planned_qty":       req.PlannedQty,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                orderID,
		"order_code":        req.OrderCode,
		"bom_id":            bomID,
		"target_item_id":    targetItemID,
		"target_lot_number": req.TargetLotNumber,
		"planned_qty":       domain.MicrosToQty(domain.QtyToMicros(req.PlannedQty)),
		"status":            "PLANIFIE",
	})
}

// ListProductionOrders liste les ordres de fabrication eBMR du tenant (masque le coût aux tiers externes).
func (h *StockHandler) ListProductionOrders(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	showFinancials := canViewStockFinancials(user.Role)
	rows, err := h.pool.Query(r.Context(), `
		SELECT po.id, po.order_code, po.bom_id, po.target_item_id, i.item_code, i.name_fr,
		       po.target_lot_number, po.produced_lot_id, po.planned_qty, po.actual_yield_qty,
		       po.yield_pct, po.total_cost_dzd, po.status, po.created_at, po.completed_at
		FROM stock_production_orders po
		JOIN stock_items i ON i.id = po.target_item_id
		WHERE po.organization_id = $1
		ORDER BY po.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur chargement ordres de fabrication")
		return
	}
	defer rows.Close()

	orders := make([]map[string]any, 0)
	for rows.Next() {
		var id, bomID, targetItemID uuid.UUID
		var producedLotID *uuid.UUID
		var orderCode, itemCode, itemName, targetLot, status string
		var plannedQty, actualYield, yieldPct, totalCost float64
		var createdAt time.Time
		var completedAt *time.Time
		if err := rows.Scan(&id, &orderCode, &bomID, &targetItemID, &itemCode, &itemName,
			&targetLot, &producedLotID, &plannedQty, &actualYield, &yieldPct, &totalCost,
			&status, &createdAt, &completedAt); err != nil {
			continue
		}
		entry := map[string]any{
			"id":                id,
			"order_code":        orderCode,
			"bom_id":            bomID,
			"target_item_id":    targetItemID,
			"target_item_code":  itemCode,
			"target_item_name":  itemName,
			"target_lot_number": targetLot,
			"produced_lot_id":   producedLotID,
			"planned_qty":       plannedQty,
			"actual_yield_qty":  actualYield,
			"yield_pct":         yieldPct,
			"status":            status,
			"created_at":        createdAt,
			"completed_at":      completedAt,
		}
		if showFinancials {
			entry["total_cost_dzd"] = totalCost
		}
		orders = append(orders, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{"production_orders": orders})
}

// SignLineClearance enregistre et scelle (21 CFR Part 11 + SHA-256) la checklist de Vide de Ligne
// (Line Clearance) obligatoire avant d'autoriser la pesée sur un Ordre de Fabrication.
func (h *StockHandler) SignLineClearance(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ordre de fabrication invalide")
		return
	}

	type checkItem struct {
		Label  string `json:"label"`
		Passed bool   `json:"passed"`
	}
	var req struct {
		LineName       string      `json:"line_name"`
		ChecklistItems []checkItem `json:"checklist_items"`
		AllPassed      bool        `json:"all_passed"`
		Password       string      `json:"password"`
		TOTPCode       string      `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.LineName = strings.TrimSpace(req.LineName)
	if req.LineName == "" || len(req.ChecklistItems) == 0 {
		writeJSONError(w, http.StatusBadRequest, "line_name et checklist_items non vide sont obligatoires")
		return
	}
	allChecksOK := req.AllPassed
	for _, it := range req.ChecklistItems {
		if !it.Passed {
			allChecksOK = false
			break
		}
	}
	if !allChecksOK {
		writeJSONError(w, http.StatusUnprocessableEntity, "Vide de ligne refusé : tous les points de contrôle BPF doivent être conformes (passed = true)")
		return
	}

	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, "stock_production_order", orderID.String()) {
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var curStatus, orderCode string
	if err := tx.QueryRow(r.Context(), `
		SELECT status, order_code FROM stock_production_orders
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, orderID, user.OrganizationID).Scan(&curStatus, &orderCode); err != nil {
		writeJSONError(w, http.StatusNotFound, "Ordre de fabrication introuvable")
		return
	}
	if curStatus != "PLANIFIE" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Vide de ligne déjà validé ou ordre clôturé (statut : %s)", curStatus))
		return
	}

	itemsJSON, _ := json.Marshal(req.ChecklistItems)
	now := time.Now().UTC()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%s",
		user.OrganizationID.String(), orderID.String(), req.LineName, string(itemsJSON), user.UserID.String(), now.Format(time.RFC3339Nano),
	)))
	seal := hex.EncodeToString(sum[:])

	var clearanceID uuid.UUID
	if err := tx.QueryRow(r.Context(), `
		INSERT INTO stock_line_clearances (
			organization_id, production_order_id, line_name, checklist_items, all_passed, verified_by, signed_at, sha256_seal
		) VALUES ($1,$2,$3,$4,TRUE,$5,$6,$7)
		RETURNING id
	`, user.OrganizationID, orderID, req.LineName, itemsJSON, user.UserID, now, seal).Scan(&clearanceID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement vide de ligne")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_production_orders SET status = 'VIDE_LIGNE_OK' WHERE id = $1
	`, orderID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour statut ordre de fabrication")
		return
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_LINE_CLEARANCE_SIGNED",
		EntityType:     "stock_production_order",
		EntityID:       orderID.String(),
		Details: map[string]any{
			"order_code":   orderCode,
			"line_name":    req.LineName,
			"clearance_id": clearanceID.String(),
			"sha256_seal":  seal,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit vide de ligne")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation vide de ligne")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"clearance_id":        clearanceID,
		"production_order_id": orderID,
		"status":              "VIDE_LIGNE_OK",
		"sha256_seal":         seal,
	})
}

// RecordWeighing exécute une pesée en Centrale de Pesée Logicielle (eBMR) :
//   - Bloque HTTP 412 si le Vide de Ligne (Line Clearance) n'est pas signé.
//   - Vérifie que le lot source est LIBERE et dispose d'un stock suffisant.
//   - Calcule la correction de charge (titre analytique / humidité) si activée sur la ligne BOM.
//   - Rejette HTTP 422 toute pesée hors tolérance +/- tolerance_pct %.
//   - Déduit le lot source et journalise un mouvement CONSOMMATION_EBMR.
func (h *StockHandler) RecordWeighing(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ordre de fabrication invalide")
		return
	}

	var req struct {
		BOMLineID     string  `json:"bom_line_id"`
		SourceLotID   string  `json:"source_lot_id"`
		ContainerSSCC string  `json:"container_sscc"`
		GrossWeight   float64 `json:"gross_weight"`
		TareWeight    float64 `json:"tare_weight"`
		NetWeight     float64 `json:"net_weight"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	bomLineID, err := uuid.Parse(strings.TrimSpace(req.BOMLineID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bom_line_id invalide")
		return
	}
	sourceLotID, err := uuid.Parse(strings.TrimSpace(req.SourceLotID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "source_lot_id invalide")
		return
	}
	netWeight := req.NetWeight
	if netWeight <= 0 && req.GrossWeight > req.TareWeight {
		netWeight = req.GrossWeight - req.TareWeight
	}
	netMic := domain.QtyToMicros(netWeight)
	if netMic <= 0 {
		writeJSONError(w, http.StatusBadRequest, "net_weight doit être strictement positif")
		return
	}
	netWeight = domain.MicrosToQty(netMic)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var (
		orderCode  string
		bomID      uuid.UUID
		plannedQty float64
		batchSize  float64
		poStatus   string
	)
	err = tx.QueryRow(r.Context(), `
		SELECT po.order_code, po.bom_id, po.planned_qty, b.batch_size, po.status
		FROM stock_production_orders po
		JOIN stock_bom_headers b ON b.id = po.bom_id
		WHERE po.id = $1 AND po.organization_id = $2
		FOR UPDATE OF po
	`, orderID, user.OrganizationID).Scan(&orderCode, &bomID, &plannedQty, &batchSize, &poStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Ordre de fabrication introuvable")
		return
	}
	if poStatus == "PLANIFIE" {
		writeJSONError(w, http.StatusPreconditionFailed, "Vide de ligne (Line Clearance) obligatoire avant toute pesée eBMR")
		return
	}
	if poStatus != "VIDE_LIGNE_OK" && poStatus != "EN_PESEE" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Pesée impossible sur un ordre au statut %s", poStatus))
		return
	}

	var (
		compItemID             uuid.UUID
		lineTheoreticalQty     float64
		tolerancePct           float64
		applyPotencyCorrection bool
	)
	err = tx.QueryRow(r.Context(), `
		SELECT component_item_id, theoretical_qty, tolerance_pct, apply_potency_correction
		FROM stock_bom_lines
		WHERE id = $1 AND bom_id = $2 AND organization_id = $3
	`, bomLineID, bomID, user.OrganizationID).Scan(&compItemID, &lineTheoreticalQty, &tolerancePct, &applyPotencyCorrection)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Ligne BOM introuvable pour cet ordre de fabrication")
		return
	}

	var (
		lotItemID      uuid.UUID
		lotNumber      string
		lotStatus      string
		qtyOnHand      float64
		qtyReserved    float64
		unitCost       float64
		potencyPct     float64
		moisturePct    float64
		fromLocID      *uuid.UUID
		expiryDate     *time.Time
		retestDate     *time.Time
		isPsychotropic bool
	)
	err = tx.QueryRow(r.Context(), `
		SELECT sl.item_id, sl.lot_number, sl.status, sl.quantity_on_hand, sl.quantity_reserved,
		       sl.unit_cost_dzd, COALESCE(sl.potency_pct, 100.0), COALESCE(sl.moisture_pct, 0.0), sl.location_id,
		       sl.expiry_date, sl.retest_date, COALESCE(si.is_psychotropic, FALSE)
		FROM stock_lots sl
		JOIN stock_items si ON si.id = sl.item_id
		WHERE sl.id = $1 AND sl.organization_id = $2
		FOR UPDATE OF sl
	`, sourceLotID, user.OrganizationID).Scan(
		&lotItemID, &lotNumber, &lotStatus, &qtyOnHand, &qtyReserved,
		&unitCost, &potencyPct, &moisturePct, &fromLocID,
		&expiryDate, &retestDate, &isPsychotropic,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Lot source introuvable")
		return
	}
	if lotItemID != compItemID {
		writeJSONError(w, http.StatusUnprocessableEntity, "Le lot scanné ne correspond pas à l'article attendu par la ligne BOM")
		return
	}
	if lotStatus != "LIBERE" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Le lot source %s n'est pas LIBERE (statut : %s)", lotNumber, lotStatus))
		return
	}
	// Contrôle BPF péremption / retest (LOG-02) : impossible de consommer un lot expiré ou en dépassement de Retest Date
	todayUTC := time.Now().UTC().Truncate(24 * time.Hour)
	if expiryDate != nil && expiryDate.UTC().Truncate(24*time.Hour).Before(todayUTC) {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Conformité BPF : le lot source %s est périmé depuis le %s — consommation eBMR interdite", lotNumber, expiryDate.Format("2006-01-02")))
		return
	}
	if retestDate != nil && retestDate.UTC().Truncate(24*time.Hour).Before(todayUTC) {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Conformité BPF : le lot source %s a dépassé sa date de recontrôle (%s) — réanalyse CQ obligatoire avant pesée", lotNumber, retestDate.Format("2006-01-02")))
		return
	}
	// Contrôle Décret 19-379 (LOG-02) : pesée d'une matière psychotrope soumise à habilitation PDT / STOCK_RELEASE_PDT
	if isPsychotropic && !user.HasPermission(string(domain.PermStockReleasePDT)) && user.Role != string(domain.RoleDirecteurTechnique) {
		writeJSONError(w, http.StatusForbidden, "Conformité Décret 19-379 (Psychotropes) : la pesée eBMR d'une matière psychotrope requiert le visa/habilitation du Pharmacien Directeur Technique (STOCK_RELEASE_PDT)")
		return
	}

	// Mise à l'échelle de la quantité théorique selon la taille du lot planifié
	scale := 1.0
	if batchSize > 0 {
		scale = plannedQty / batchSize
	}
	scaledTheoretical := domain.MicrosToQty(domain.QtyToMicros(lineTheoreticalQty * scale))
	correctedTarget := scaledTheoretical
	if applyPotencyCorrection {
		correctedTarget = domain.ComputeCorrectedCharge(scaledTheoretical, potencyPct, moisturePct)
	}

	if !domain.IsWithinWeighingTolerance(correctedTarget, netWeight, tolerancePct) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":                fmt.Sprintf("Poids net hors tolérance (+/- %.2f%%) : pesé %.4f vs cible corrigée %.4f", tolerancePct, netWeight, correctedTarget),
			"theoretical_qty":      scaledTheoretical,
			"corrected_target_qty": correctedTarget,
			"net_weight":           netWeight,
			"tolerance_pct":        tolerancePct,
			"within_tolerance":     false,
		})
		return
	}

	availMic := domain.QtyToMicros(qtyOnHand) - domain.QtyToMicros(qtyReserved)
	if netMic > availMic {
		writeJSONError(w, http.StatusConflict, "Stock disponible insuffisant sur le lot source pour cette pesée")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_lots
		SET quantity_on_hand = quantity_on_hand - $1, updated_at = NOW()
		WHERE id = $2
	`, netWeight, sourceLotID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur déduction lot source")
		return
	}

	var weighingID uuid.UUID
	if err := tx.QueryRow(r.Context(), `
		INSERT INTO stock_weighing_records (
			organization_id, production_order_id, bom_line_id, source_lot_id, container_sscc,
			theoretical_qty, corrected_target_qty, gross_weight, tare_weight, net_weight,
			within_tolerance, unit_cost_dzd, weighed_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,TRUE,$11,$12)
		RETURNING id
	`, user.OrganizationID, orderID, bomLineID, sourceLotID, strings.TrimSpace(req.ContainerSSCC),
		scaledTheoretical, correctedTarget, req.GrossWeight, req.TareWeight, netWeight,
		unitCost, user.UserID).Scan(&weighingID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement pesée eBMR")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO stock_movements (
			organization_id, lot_id, item_id, movement_type, status,
			from_location_id, qty_delta, unit_cost_dzd, reference_doc, reason, performed_by
		) VALUES ($1,$2,$3,'CONSOMMATION_EBMR','VALIDE',$4,$5,$6,$7,$8,$9)
	`, user.OrganizationID, sourceLotID, compItemID, fromLocID, -netWeight, unitCost,
		orderCode, fmt.Sprintf("Pesée eBMR (cible corrigée %.4f, titre %.2f%%, humidité %.2f%%)", correctedTarget, potencyPct, moisturePct),
		user.UserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation consommation eBMR")
		return
	}

	if poStatus == "VIDE_LIGNE_OK" {
		_, _ = tx.Exec(r.Context(), `UPDATE stock_production_orders SET status = 'EN_PESEE' WHERE id = $1`, orderID)
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_EBMR_WEIGHING_RECORDED",
		EntityType:     "stock_production_order",
		EntityID:       orderID.String(),
		Details: map[string]any{
			"weighing_id":          weighingID.String(),
			"source_lot_number":    lotNumber,
			"theoretical_qty":      scaledTheoretical,
			"corrected_target_qty": correctedTarget,
			"net_weight":           netWeight,
			"potency_pct":          potencyPct,
			"moisture_pct":         moisturePct,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit pesée eBMR")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation pesée eBMR")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"weighing_id":          weighingID,
		"production_order_id":  orderID,
		"source_lot_id":        sourceLotID,
		"theoretical_qty":      scaledTheoretical,
		"corrected_target_qty": correctedTarget,
		"net_weight":           netWeight,
		"within_tolerance":     true,
		"status":               "EN_PESEE",
	})
}

// CompleteProductionOrder clôture l'Ordre de Fabrication (eBMR) :
//   - Réconcilie le rendement réel vs planifié (yield_pct).
//   - Calcule le coût de revient exact du lot produit (centimes DZD) à partir des coûts réels des lots pesés.
//   - Crée le lot Produit Fini (PF) en QUARANTAINE obligatoire (en attente de libération CQ/PDT).
//   - Alimente la table lot_genealogy (parents MP/AC -> enfant PF) pour les rappels simulés < 24h.
func (h *StockHandler) CompleteProductionOrder(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ordre de fabrication invalide")
		return
	}

	var req struct {
		ActualYieldQty  float64 `json:"actual_yield_qty"`
		LocationID      string  `json:"location_id"`
		ManufactureDate string  `json:"manufacture_date"`
		ExpiryDate      string  `json:"expiry_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	yieldMic := domain.QtyToMicros(req.ActualYieldQty)
	if yieldMic <= 0 {
		writeJSONError(w, http.StatusBadRequest, "actual_yield_qty doit être strictement positif")
		return
	}
	actualYield := domain.MicrosToQty(yieldMic)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur transactionnelle")
		return
	}
	defer tx.Rollback(r.Context())

	var (
		orderCode       string
		targetItemID    uuid.UUID
		targetLotNumber string
		plannedQty      float64
		poStatus        string
	)
	err = tx.QueryRow(r.Context(), `
		SELECT order_code, target_item_id, target_lot_number, planned_qty, status
		FROM stock_production_orders
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, orderID, user.OrganizationID).Scan(&orderCode, &targetItemID, &targetLotNumber, &plannedQty, &poStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Ordre de fabrication introuvable")
		return
	}
	if poStatus != "EN_PESEE" {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("L'ordre doit être au statut EN_PESEE avec au moins une pesée enregistrée (statut actuel : %s)", poStatus))
		return
	}

	// Agrégation des pesées (coût exact en centimes DZD + généalogie par lot parent)
	rows, err := tx.Query(r.Context(), `
		SELECT w.source_lot_id, w.net_weight, w.unit_cost_dzd, bl.unit_of_measure
		FROM stock_weighing_records w
		JOIN stock_bom_lines bl ON bl.id = w.bom_line_id
		WHERE w.production_order_id = $1 AND w.organization_id = $2
	`, orderID, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture des pesées eBMR")
		return
	}
	type parentConsumption struct {
		LotID  uuid.UUID
		QtyMic int64
		UOM    string
	}
	parentMap := make(map[uuid.UUID]*parentConsumption)
	var totalCostCents int64
	weighingCount := 0
	for rows.Next() {
		var srcLotID uuid.UUID
		var nw, uc float64
		var uom string
		if err := rows.Scan(&srcLotID, &nw, &uc, &uom); err != nil {
			continue
		}
		weighingCount++
		nwMic := domain.QtyToMicros(nw)
		ucCents := domain.StockDZDToCents(uc)
		// (nwMic / 10000) * ucCents arrondi au centime le plus proche
		lineCostCents := int64(math.Round((float64(nwMic) * float64(ucCents)) / 10000.0))
		totalCostCents += lineCostCents

		if entry, ok := parentMap[srcLotID]; ok {
			entry.QtyMic += nwMic
		} else {
			parentMap[srcLotID] = &parentConsumption{LotID: srcLotID, QtyMic: nwMic, UOM: uom}
		}
	}
	rows.Close()
	if weighingCount == 0 {
		writeJSONError(w, http.StatusPreconditionFailed, "Aucune pesée enregistrée sur cet ordre de fabrication")
		return
	}

	totalCostDZD := domain.StockCentsToDZD(totalCostCents)
	unitCostCents := int64(math.Round(float64(totalCostCents) / actualYield))
	unitCostDZD := domain.StockCentsToDZD(unitCostCents)
	yieldPct := 0.0
	if plannedQty > 0 {
		yieldPct = math.Round((actualYield/plannedQty)*10000.0) / 100.0
	}

	// Emplacement Quarantaine par défaut si non précisé
	var targetLocID *uuid.UUID
	if strings.TrimSpace(req.LocationID) != "" {
		parsedLoc, err := uuid.Parse(strings.TrimSpace(req.LocationID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "location_id invalide")
			return
		}
		var locExists bool
		if err := tx.QueryRow(r.Context(), `
			SELECT EXISTS(
				SELECT 1 FROM stock_locations
				WHERE id = $1 AND organization_id = $2 AND is_active = TRUE
			)
		`, parsedLoc, user.OrganizationID).Scan(&locExists); err != nil || !locExists {
			writeJSONError(w, http.StatusNotFound, "Emplacement cible introuvable dans cette organisation")
			return
		}
		targetLocID = &parsedLoc
	} else {
		var qLoc uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT id FROM stock_locations
			WHERE organization_id = $1 AND zone_type = 'quarantine' AND is_active = TRUE
			ORDER BY created_at ASC LIMIT 1
		`, user.OrganizationID).Scan(&qLoc); err == nil {
			targetLocID = &qLoc
		}
	}

	var mfgDate, expDate *time.Time
	if strings.TrimSpace(req.ManufactureDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.ManufactureDate)); err == nil {
			mfgDate = &t
		}
	} else {
		nowDate := time.Now().UTC()
		mfgDate = &nowDate
	}
	if strings.TrimSpace(req.ExpiryDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.ExpiryDate)); err == nil {
			expDate = &t
		}
	}

	// Recalcul CUMP de l'article produit fini
	var existingQty, currentCUMP float64
	_ = tx.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(quantity_on_hand),0) FROM stock_lots
		WHERE organization_id = $1 AND item_id = $2 AND status NOT IN ('REJETE','EXPIRE')
	`, user.OrganizationID, targetItemID).Scan(&existingQty)
	_ = tx.QueryRow(r.Context(), `SELECT cump_dzd FROM stock_items WHERE id = $1`, targetItemID).Scan(&currentCUMP)
	newCUMP := domain.ComputeNewCUMP(existingQty, currentCUMP, actualYield, unitCostDZD)

	// Création du lot Produit Fini en QUARANTAINE obligatoire (jamais libéré directement)
	var producedLotID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO stock_lots (
			organization_id, item_id, location_id, lot_number, status,
			quantity_on_hand, unit_cost_dzd, currency, manufacture_date, expiry_date, created_by
		) VALUES ($1,$2,$3,$4,'QUARANTAINE',$5,$6,'DZD',$7,$8,$9)
		ON CONFLICT (organization_id, item_id, lot_number) DO UPDATE
		SET quantity_on_hand = stock_lots.quantity_on_hand + EXCLUDED.quantity_on_hand,
		    unit_cost_dzd = EXCLUDED.unit_cost_dzd,
		    status = 'QUARANTAINE',
		    released_by = NULL,
		    released_at = NULL,
		    updated_at = NOW()
		RETURNING id
	`, user.OrganizationID, targetItemID, targetLocID, targetLotNumber,
		actualYield, unitCostDZD, mfgDate, expDate, user.UserID).Scan(&producedLotID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création lot produit fini en quarantaine")
		return
	}

	_, _ = tx.Exec(r.Context(), `UPDATE stock_items SET cump_dzd = $1, updated_at = NOW() WHERE id = $2`, newCUMP, targetItemID)

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO stock_movements (
			organization_id, lot_id, item_id, movement_type, status,
			to_location_id, qty_delta, unit_cost_dzd, reference_doc, reason, performed_by
		) VALUES ($1,$2,$3,'PRODUCTION_PF','VALIDE',$4,$5,$6,$7,$8,$9)
	`, user.OrganizationID, producedLotID, targetItemID, targetLocID,
		actualYield, unitCostDZD, orderCode,
		fmt.Sprintf("Clôture eBMR %s — Rendement %.2f%%", orderCode, yieldPct),
		user.UserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur journalisation mouvement PRODUCTION_PF")
		return
	}

	// Alimentation de la généalogie (lot_genealogy) pour traçabilité ascendante/descendante
	genealogyLinks := 0
	for _, pc := range parentMap {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO lot_genealogy (
				organization_id, parent_lot_id, child_lot_id, quantity_consumed,
				unit_of_measure, production_order_ref, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7)
		`, user.OrganizationID, pc.LotID, producedLotID,
			domain.MicrosToQty(pc.QtyMic), pc.UOM, orderCode, user.UserID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement généalogie lot_genealogy")
			return
		}
		genealogyLinks++
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE stock_production_orders
		SET produced_lot_id = $1, actual_yield_qty = $2, yield_pct = $3,
		    total_cost_dzd = $4, status = 'CLOTURE', completed_by = $5, completed_at = NOW()
		WHERE id = $6
	`, producedLotID, actualYield, yieldPct, totalCostDZD, user.UserID, orderID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture ordre de fabrication")
		return
	}

	if _, err := h.auditService.LogTx(r.Context(), tx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         "STOCK_PRODUCTION_ORDER_COMPLETED",
		EntityType:     "stock_production_order",
		EntityID:       orderID.String(),
		Details: map[string]any{
			"order_code":        orderCode,
			"produced_lot_id":   producedLotID.String(),
			"target_lot_number": targetLotNumber,
			"actual_yield_qty":  actualYield,
			"yield_pct":         yieldPct,
			"total_cost_dzd":    totalCostDZD,
			"unit_cost_dzd":     unitCostDZD,
			"genealogy_links":   genealogyLinks,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur piste d'audit clôture eBMR")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation clôture eBMR")
		return
	}

	resp := map[string]any{
		"production_order_id": orderID,
		"order_code":          orderCode,
		"produced_lot_id":     producedLotID,
		"target_lot_number":   targetLotNumber,
		"produced_lot_status": "QUARANTAINE",
		"actual_yield_qty":    actualYield,
		"yield_pct":           yieldPct,
		"genealogy_links":     genealogyLinks,
		"status":              "CLOTURE",
	}
	if canViewStockFinancials(user.Role) {
		resp["total_cost_dzd"] = totalCostDZD
		resp["unit_cost_dzd"] = unitCostDZD
		resp["new_item_cump_dzd"] = newCUMP
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetLotGenealogy retourne l'arbre de généalogie direct (lots parents consommés & lots enfants produits)
// pour un lot donné.
func (h *StockHandler) GetLotGenealogy(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if !h.requireStockEnabled(w, r, user) {
		return
	}
	lotID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant lot invalide")
		return
	}

	parents := make([]map[string]any, 0)
	parentRows, err := h.pool.Query(r.Context(), `
		SELECT g.parent_lot_id, l.lot_number, i.item_code, i.name_fr, g.quantity_consumed, g.unit_of_measure, g.production_order_ref
		FROM lot_genealogy g
		JOIN stock_lots l ON l.id = g.parent_lot_id
		JOIN stock_items i ON i.id = l.item_id
		WHERE g.organization_id = $1 AND g.child_lot_id = $2
		ORDER BY g.created_at ASC
	`, user.OrganizationID, lotID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture généalogie ascendante (lots parents)")
		return
	}
	defer parentRows.Close()
	for parentRows.Next() {
		var pID uuid.UUID
		var lotNum, code, name, uom, poRef string
		var qty float64
		if err := parentRows.Scan(&pID, &lotNum, &code, &name, &qty, &uom, &poRef); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur décodage généalogie ascendante")
			return
		}
		parents = append(parents, map[string]any{
			"lot_id":               pID,
			"lot_number":           lotNum,
			"item_code":            code,
			"item_name":            name,
			"quantity_consumed":    qty,
			"unit_of_measure":      uom,
			"production_order_ref": poRef,
		})
	}
	if err := parentRows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture complète généalogie ascendante")
		return
	}

	children := make([]map[string]any, 0)
	childRows, err := h.pool.Query(r.Context(), `
		SELECT g.child_lot_id, l.lot_number, i.item_code, i.name_fr, g.quantity_consumed, g.unit_of_measure, g.production_order_ref
		FROM lot_genealogy g
		JOIN stock_lots l ON l.id = g.child_lot_id
		JOIN stock_items i ON i.id = l.item_id
		WHERE g.organization_id = $1 AND g.parent_lot_id = $2
		ORDER BY g.created_at ASC
	`, user.OrganizationID, lotID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture généalogie descendante (lots enfants)")
		return
	}
	defer childRows.Close()
	for childRows.Next() {
		var cID uuid.UUID
		var lotNum, code, name, uom, poRef string
		var qty float64
		if err := childRows.Scan(&cID, &lotNum, &code, &name, &qty, &uom, &poRef); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Erreur décodage généalogie descendante")
			return
		}
		children = append(children, map[string]any{
			"lot_id":               cID,
			"lot_number":           lotNum,
			"item_code":            code,
			"item_name":            name,
			"quantity_consumed":    qty,
			"unit_of_measure":      uom,
			"production_order_ref": poRef,
		})
	}
	if err := childRows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture complète généalogie descendante")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"lot_id":   lotID,
		"parents":  parents,
		"children": children,
	})
}

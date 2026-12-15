package api

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
)

// DCESamplingRequest paramètres d'entrée pour la table officielle ANPP Fr-DCE02-F/V01 (version 01/06/2025).
type DCESamplingRequest struct {
	GalenicRoute   string  `json:"galenic_route"`    // ophtalmique, locale, rectale, nasale, parenterale, orale_liquide, orale_solide, inhalation
	LotSize        int     `json:"lot_size"`         // Nombre d'unités du lot
	IsSingleDose   bool    `json:"is_single_dose"`   // Unidose vs récipient multidose/doseur
	IsSterile      bool    `json:"is_sterile"`       // Déclarée stérile (voie locale/nasale)
	VolumeML       float64 `json:"volume_ml"`        // Volume unitaire mL (parentérale : <25 mL vs >=25 mL)
	UnitMassG      float64 `json:"unit_mass_g"`      // Masse unitaire g (orale solide : <=0.650 g)
	ActiveBelow2Pc bool    `json:"active_below_2pc"` // SA < 2% de la masse (rectale)
}

type DCESamplingControl struct {
	TestName    string `json:"test_name"`
	MinQuantity string `json:"min_quantity"`
	NormRef     string `json:"norm_ref"`
}

type DCESamplingResult struct {
	StandardRef       string               `json:"standard_ref"`
	GalenicRoute      string               `json:"galenic_route"`
	GalenicLabel      string               `json:"galenic_label"`
	LotSize           int                  `json:"lot_size"`
	Controls          []DCESamplingControl `json:"controls"`
	RecommendedTotal  string               `json:"recommended_total"`
	SummaryForESREG05 string               `json:"summary_for_es_reg_05"`
}

// CalculateFrDCE02Sampling applique la table officielle ANPP Fr-DCE02-F/V01 par voie galénique.
func CalculateFrDCE02Sampling(req DCESamplingRequest) (DCESamplingResult, error) {
	route := strings.ToLower(strings.TrimSpace(req.GalenicRoute))
	res := DCESamplingResult{
		StandardRef:  "Fr-DCE02-F/V01 (ANPP/LNCPP — 01/06/2025)",
		GalenicRoute: route,
		LotSize:      req.LotSize,
	}

	switch route {
	case "ophtalmique":
		res.GalenicLabel = "Voie Ophtalmique"
		sterilQty := "≥ 10 récipients doseurs"
		if req.IsSingleDose {
			if req.LotSize >= 500 {
				sterilQty = "≥ 20 unidoses (lot ≥ 500)"
			} else {
				sterilQty = "≥ 10 unidoses (lot < 500)"
			}
		} else if req.LotSize > 200 {
			sterilQty = "≥ 10 récipients doseurs (lot > 200)"
		}
		res.Controls = []DCESamplingControl{
			{TestName: "Essai de stérilité", MinQuantity: sterilQty, NormRef: "Ph. Eur. 2.6.1"},
			{TestName: "Physico-chimie, pH, osmolarité, particules & uniformité", MinQuantity: "≥ 30 doses / unités", NormRef: "Fr-DCE02-F/V01"},
		}
		res.RecommendedTotal = sterilQty + " (stérilité) + ≥ 30 doses (physico-chimie)"

	case "locale":
		res.GalenicLabel = "Voie Locale (Pommades, crèmes, gels, emplâtres)"
		unifQty := "≥ 10 doseurs"
		if req.IsSingleDose {
			unifQty = "≥ 30 unidoses"
		}
		res.Controls = []DCESamplingControl{
			{TestName: "Propreté microbienne", MinQuantity: "≥ 10 g", NormRef: "Ph. Eur. 2.6.12 / 2.6.13"},
			{TestName: "Uniformité de teneur / masse", MinQuantity: unifQty, NormRef: "Fr-DCE02-F/V01"},
		}
		if req.IsSterile {
			res.Controls = append(res.Controls, DCESamplingControl{TestName: "Essai de stérilité (déclarée stérile)", MinQuantity: "≥ 10 récipients", NormRef: "Ph. Eur. 2.6.1"})
		}
		res.RecommendedTotal = fmt.Sprintf("≥ 10 g (microbio) + %s", unifQty)

	case "rectale":
		res.GalenicLabel = "Voie Rectale (Suppositoires, comprimés rectaux)"
		res.Controls = []DCESamplingControl{
			{TestName: "Propreté microbienne", MinQuantity: "≥ 10 g", NormRef: "Ph. Eur. 2.6.12"},
			{TestName: "Temps de ramollissement & désagrégation", MinQuantity: "≥ 3 suppositoires", NormRef: "Ph. Eur. 2.9.22"},
			{TestName: "Dureté & friabilité (si comprimés)", MinQuantity: "≥ 10 unités", NormRef: "Ph. Eur. 2.9.8 / 2.9.7"},
		}
		if req.ActiveBelow2Pc {
			res.Controls = append(res.Controls, DCESamplingControl{TestName: "Uniformité de teneur (SA < 2%)", MinQuantity: "≥ 30 unités", NormRef: "Ph. Eur. 2.9.40"})
		}
		res.RecommendedTotal = "≥ 10 g + ≥ 13 à 30 unités selon teneur SA"

	case "nasale":
		res.GalenicLabel = "Voie Nasale"
		sterilQty := "≥ 10 bâtons / flacons"
		if req.IsSingleDose {
			sterilQty = "≥ 30 unidoses / bâtons"
		}
		res.Controls = []DCESamplingControl{
			{TestName: "Propreté microbienne", MinQuantity: "≥ 10 g / mL", NormRef: "Ph. Eur. 2.6.12"},
			{TestName: "Uniformité de masse, dose & granulométrie", MinQuantity: "≥ 10 à 30 doses", NormRef: "Fr-DCE02-F/V01"},
			{TestName: "Stérilité (si préparations stériles)", MinQuantity: sterilQty, NormRef: "Ph. Eur. 2.6.1"},
		}
		res.RecommendedTotal = sterilQty + " + essais physico-chimiques"

	case "parenterale":
		res.GalenicLabel = "Voie Parentérale & Irrigation"
		sterilQty := "≥ 10 doseurs / flacons"
		if req.IsSingleDose {
			sterilQty = "≥ 20 unidoses / ampoules"
		}
		partQty := "10 récipients (volume ≥ 25 mL)"
		if req.VolumeML > 0 && req.VolumeML < 25 {
			partQty = "100 récipients (volume < 25 mL)"
		}
		res.Controls = []DCESamplingControl{
			{TestName: "Essai de stérilité", MinQuantity: sterilQty, NormRef: "Ph. Eur. 2.6.1"},
			{TestName: "Contamination particulaire subvisible & volume extractible", MinQuantity: partQty, NormRef: "Ph. Eur. 2.9.19 / 2.9.17"},
			{TestName: "Endotoxines bactériennes / pyrogènes", MinQuantity: "03 échantillons", NormRef: "Ph. Eur. 2.6.14"},
			{TestName: "Toxicité anormale", MinQuantity: "05 récipients", NormRef: "Fr-DCE02-F/V01"},
		}
		res.RecommendedTotal = fmt.Sprintf("%s + %s + 08 récipients (endotoxines/toxicité)", sterilQty, partQty)

	case "orale_liquide":
		res.GalenicLabel = "Voie Orale Liquide (Sirops, suspensions, solutions)"
		res.Controls = []DCESamplingControl{
			{TestName: "Propreté microbienne", MinQuantity: "≥ 10 g / mL", NormRef: "Ph. Eur. 2.6.12"},
			{TestName: "Uniformité des unidoses / volume délivré", MinQuantity: "≥ 30 doses", NormRef: "Fr-DCE02-F/V01"},
		}
		res.RecommendedTotal = "≥ 10 g (microbio) + ≥ 30 doses"

	case "orale_solide":
		res.GalenicLabel = "Voie Orale Solide (Comprimés, gélules, lyophilisats)"
		res.Controls = []DCESamplingControl{
			{TestName: "Propreté microbienne", MinQuantity: "≥ 10 g", NormRef: "Ph. Eur. 2.6.12"},
			{TestName: "Uniformité de masse / teneur", MinQuantity: "≥ 30 doses", NormRef: "Ph. Eur. 2.9.40"},
			{TestName: "Essai de dissolution", MinQuantity: "≥ 24 doses", NormRef: "Ph. Eur. 2.9.3"},
			{TestName: "Désagrégation", MinQuantity: "≥ 18 doses", NormRef: "Ph. Eur. 2.9.1"},
			{TestName: "Dureté, friabilité & teneur en eau", MinQuantity: "≥ 10 doses (+ prélèvement ≥ 0,650 g si unité ≤ 0,650 g)", NormRef: "Ph. Eur. 2.9.8 / 2.9.7"},
		}
		massNote := ""
		if req.UnitMassG > 0 && req.UnitMassG <= 0.650 {
			massNote = " — Masse unitaire ≤ 0,650 g : assurer ≥ 0,650 g total"
		}
		res.RecommendedTotal = "≥ 82 unités (30 unif. + 24 dissol. + 18 désag. + 10 dureté) + ≥ 10 g microbio" + massNote

	case "inhalation":
		res.GalenicLabel = "Voie Inhalation (Aérosols, poudres inhalées)"
		res.Controls = []DCESamplingControl{
			{TestName: "Aérodynamique des particules fines & dose délivrée", MinQuantity: "≥ 20 doses / dispositifs", NormRef: "Ph. Eur. 2.9.18"},
			{TestName: "Efficacité des conservateurs antimicrobiens", MinQuantity: "≥ 30 g", NormRef: "Ph. Eur. 5.1.3"},
		}
		res.RecommendedTotal = "≥ 20 doses + ≥ 30 g (conservateurs)"

	default:
		return res, fmt.Errorf("voie galénique non reconnue : %q (valeurs: ophtalmique, locale, rectale, nasale, parenterale, orale_liquide, orale_solide, inhalation)", req.GalenicRoute)
	}

	res.SummaryForESREG05 = fmt.Sprintf("[%s] %s — %s", res.StandardRef, res.GalenicLabel, res.RecommendedTotal)
	return res, nil
}

// CalculateDCESampling expose le calculateur officiel Fr-DCE02-F/V01.
func (h *LotReleaseHandler) CalculateDCESampling(w http.ResponseWriter, r *http.Request) {
	var req DCESamplingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	res, err := CalculateFrDCE02Sampling(req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GetLCQSettings retourne les références de validation LCQ mémorisées sur l'établissement.
func (h *LotReleaseHandler) GetLCQSettings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var num string
	var dt *time.Time
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COALESCE(lcq_validation_number, ''), lcq_validation_date
		FROM organizations WHERE id = $1
	`, user.OrganizationID).Scan(&num, &dt)

	dateStr := ""
	if dt != nil {
		dateStr = dt.Format("2006-01-02")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lcq_validation_number": num,
		"lcq_validation_date":   dateStr,
	})
}

// UpdateLCQSettings mémorise le N° et la date de décision de validation LCQ ANPP pour pré-remplir ES-DCE-01.
func (h *LotReleaseHandler) UpdateLCQSettings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		LCQValidationNumber string `json:"lcq_validation_number"`
		LCQValidationDate   string `json:"lcq_validation_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	var dt *time.Time
	if strings.TrimSpace(req.LCQValidationDate) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.LCQValidationDate))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Format de date invalide (YYYY-MM-DD attendu)")
			return
		}
		dt = &parsed
	}
	num := strings.TrimSpace(req.LCQValidationNumber)
	if _, err := h.pool.Exec(r.Context(), `
		UPDATE organizations
		SET lcq_validation_number = NULLIF($2, ''), lcq_validation_date = $3
		WHERE id = $1
	`, user.OrganizationID, num, dt); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "LCQ_VALIDATION_UPDATED",
			EntityType:     "organization",
			EntityID:       user.OrganizationID.String(),
			Details: map[string]any{
				"lcq_validation_number": num,
				"lcq_validation_date":   strings.TrimSpace(req.LCQValidationDate),
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":                "updated",
		"lcq_validation_number": num,
		"lcq_validation_date":   strings.TrimSpace(req.LCQValidationDate),
	})
}

// GetLotChecklistPreview calcule la checklist intelligente (1er lot commercialisé vs lots de routine).
func (h *LotReleaseHandler) GetLotChecklistPreview(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	deRef := strings.TrimSpace(r.URL.Query().Get("homologation_or_de_ref"))
	forceFirst := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("is_first_lot")), "true")

	var priorLotsCount int
	if deRef != "" {
		_ = h.pool.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM import_lot_releases
			WHERE organization_id = $1 AND LOWER(COALESCE(homologation_or_de_ref, '')) = LOWER($2)
		`, user.OrganizationID, deRef).Scan(&priorLotsCount)
	}
	isFirstLot := forceFirst || priorLotsCount == 0

	var lcqNum string
	var lcqDate *time.Time
	_ = h.pool.QueryRow(r.Context(), `SELECT COALESCE(lcq_validation_number, ''), lcq_validation_date FROM organizations WHERE id = $1`, user.OrganizationID).Scan(&lcqNum, &lcqDate)
	lcqDateStr := ""
	if lcqDate != nil {
		lcqDateStr = lcqDate.Format("2006-01-02")
	}

	items := []map[string]any{
		{"code": "DCE-01", "label": "Certificat officiel de libération de lot visé par le PDT (ES-DCE-01)", "category": "lot", "required": true},
		{"code": "DCE-02", "label": "Bulletin d'analyse (CoA) du produit fini libéré", "category": "lot", "required": true},
		{"code": "DCE-03", "label": "Bulletins d'analyse du fabricant de la substance active (SA) + recontrôle interne", "category": "lot", "required": true},
		{"code": "DCE-04", "label": "Bulletins d'analyse du semi-fini (le cas échéant)", "category": "lot", "required": false},
		{"code": "DCE-05", "label": "Tableau de correspondance stricte des lots (PF ↔ SA ↔ Semi-fini)", "category": "lot", "required": true},
		{"code": "DCE-06", "label": "Copie de la Décision d'Enregistrement (DE) ou d'Homologation (DH) en vigueur", "category": "permanent", "required": isFirstLot, "note": "Exigible au 1er lot commercialisé ou après renouvellement/variation/transfert"},
		{"code": "DCE-07", "label": "Agrément d'ouverture de l'établissement délivré par le MIPH", "category": "permanent", "required": isFirstLot, "note": "Exigible au 1er lot commercialisé ou en cas de mise à jour"},
		{"code": "DCE-08", "label": "Décision de validation du LCQ délivrée par l'ANPP (analyses pré-enregistrement)", "category": "permanent", "required": isFirstLot, "note": "Exigible au 1er lot commercialisé ou en cas de changement de site LCQ"},
		{"code": "DCE-09", "label": "Protocole et Rapport de transfert analytique effectif sur site LCQ (Note ANPP n° 60-2026)", "category": "permanent", "required": isFirstLot, "note": "Obligatoire pour les lots fabriqués localement (Note ANPP n° 60-2026 du 27/10/2026)"},
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"homologation_or_de_ref": deRef,
		"prior_lots_count":       priorLotsCount,
		"is_first_marketed_lot":  isFirstLot,
		"mode":                   map[bool]string{true: "PREMIER_LOT", false: "ROUTINE"}[isFirstLot],
		"lcq_validation_number":  lcqNum,
		"lcq_validation_date":    lcqDateStr,
		"items":                  items,
	})
}

// RenderESREG05HTML génère le Bordereau Officiel ES-REG-05 (Échantillons Fr-DCE02-F/V01, Scellé Inviolable & Chaîne du Froid LNCPP).
func (h *LotReleaseHandler) RenderESREG05HTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de lot invalide")
		return
	}

	var (
		commercialName, lotNumber, deRef, qcSite, route, samplesSummary, sealNum, loggerRef, lncppRef, lcqNum string
		isFirst, coldChain, tempExcursion                                                                     bool
		lotSize                                                                                               int
		tempMin, tempMax                                                                                      *float64
		lcqDate                                                                                               *time.Time
		orgName                                                                                               string
	)
	err = h.pool.QueryRow(r.Context(), `
		SELECT r.commercial_name, r.lot_number, COALESCE(r.homologation_or_de_ref,''), COALESCE(r.qc_site,''),
		       COALESCE(r.galenic_route,''), COALESCE(r.calculated_samples_summary,''),
		       r.is_first_marketed_lot, r.lot_size, r.cold_chain_required,
		       COALESCE(r.seal_number,''), COALESCE(r.datalogger_ref,''), r.temp_min_c, r.temp_max_c, r.temp_excursion,
		       COALESCE(r.lncpp_receipt_ref,''), COALESCE(r.lcq_validation_number, o.lcq_validation_number, ''),
		       COALESCE(r.lcq_validation_date, o.lcq_validation_date), o.legal_name
		FROM import_lot_releases r
		JOIN organizations o ON o.id = r.organization_id
		WHERE r.id = $1 AND r.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&commercialName, &lotNumber, &deRef, &qcSite,
		&route, &samplesSummary,
		&isFirst, &lotSize, &coldChain,
		&sealNum, &loggerRef, &tempMin, &tempMax, &tempExcursion,
		&lncppRef, &lcqNum, &lcqDate, &orgName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Dossier de lot introuvable")
		return
	}

	tempRange := "Température ambiante dirigée (15°C – 25°C)"
	if coldChain {
		tempRange = "Chaîne du froid (+2°C / +8°C)"
	}
	measuredTemp := "Non renseigné"
	if tempMin != nil && tempMax != nil {
		measuredTemp = fmt.Sprintf("%.1f °C à %.1f °C", *tempMin, *tempMax)
	}
	excursionBadge := `<span style="color:#059669;font-weight:700;">✅ Aucune excursion thermique</span>`
	if tempExcursion {
		excursionBadge = `<span style="color:#dc2626;font-weight:700;">⚠️ EXCURSION THERMIQUE SIGNALÉE</span>`
	}
	lcqDateStr := "—"
	if lcqDate != nil {
		lcqDateStr = lcqDate.Format("02/01/2006")
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<title>ES-REG-05 — Bordereau d'Envoi Échantillons LNCPP / DCE — %s</title>
<style>
body{font-family:Segoe UI,Arial,sans-serif;color:#0f172a;margin:24px;line-height:1.45;}
.hdr{border-bottom:2px solid #0284c7;padding-bottom:10px;margin-bottom:16px;display:flex;justify-content:space-between;align-items:center;}
table{width:100%%;border-collapse:collapse;margin:12px 0;font-size:13px;}
th,td{border:1px solid #cbd5e1;padding:8px 10px;text-align:left;}
th{background:#f1f5f9;width:34%%;}
.sig{display:grid;grid-template-columns:1fr 1fr;gap:16px;margin-top:24px;}
.sig-box{border:1px solid #94a3b8;border-radius:6px;padding:12px;min-height:90px;font-size:12px;}
@media print{.no-print{display:none;}}
</style>
</head>
<body>
<div class="no-print" style="margin-bottom:14px;"><button onclick="window.print()" style="padding:8px 14px;background:#0284c7;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (ES-REG-05)</button></div>
<div class="hdr">
  <div><strong>RÉPUBLIQUE ALGÉRIENNE DÉMOCRATIQUE ET POPULAIRE</strong><br>ANPP — Direction du Contrôle et de l'Expertise (DCE / LNCPP)</div>
  <div style="text-align:right;"><strong>ES-REG-05</strong><br><small>Norme Fr-DCE02-F/V01</small></div>
</div>
<h2 style="margin:0 0 12px 0;font-size:17px;">Bordereau d'Envoi des Échantillons, Scellés &amp; Chaîne du Froid</h2>
<table>
  <tr><th>Établissement Titulaire / Exploitant</th><td>%s</td></tr>
  <tr><th>Spécialité / Dispositif Médical</th><td><strong>%s</strong> — Lot n° <strong>%s</strong> (%s)</td></tr>
  <tr><th>Décision DE / DH</th><td>%s</td></tr>
  <tr><th>Validation LCQ ANPP (Référentiel)</th><td>N° %s (Date : %s) — Site CQ : %s</td></tr>
  <tr><th>Échantillonnage Fr-DCE02-F/V01</th><td>Voie : %s | Taille lot : %d<br>%s</td></tr>
  <tr><th>Conditions de Transport</th><td>%s</td></tr>
  <tr><th>N° Scellé Inviolable &amp; Datalogger</th><td>Scellé : <strong>%s</strong> | Datalogger : <strong>%s</strong></td></tr>
  <tr><th>Relevé Thermique Transport</th><td>%s — %s</td></tr>
  <tr><th>Récépissé Bureau d'Ordre LNCPP</th><td>%s</td></tr>
</table>
<div class="sig">
  <div class="sig-box"><strong>Visa Pharmacien Directeur Technique / CQ</strong><br><small>Conformité échantillonnage &amp; intégrité scellé au départ</small></div>
  <div class="sig-box"><strong>Émargement Bureau d'Ordre LNCPP / DCE</strong><br><small>Date, cachet et constat d'intégrité des scellés à l'arrivée</small></div>
</div>
</body>
</html>`,
		html.EscapeString(lotNumber),
		html.EscapeString(orgName),
		html.EscapeString(commercialName),
		html.EscapeString(lotNumber),
		map[bool]string{true: "1er Lot Commercialisé", false: "Lot de Routine"}[isFirst],
		html.EscapeString(deRef),
		html.EscapeString(lcqNum),
		html.EscapeString(lcqDateStr),
		html.EscapeString(qcSite),
		html.EscapeString(route),
		lotSize,
		html.EscapeString(samplesSummary),
		tempRange,
		html.EscapeString(sealNum),
		html.EscapeString(loggerRef),
		measuredTemp,
		excursionBadge,
		html.EscapeString(lncppRef),
	)
}

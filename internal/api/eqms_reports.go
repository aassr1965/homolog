package api

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func renderEQMSReportShell(title, docRef, orgName, miphLicense, watermark, sealHash, bodyHTML string) string {
	sealBanner := `<div class="seal-box draft">DOCUMENT DE TRAVAIL / EN COURS — NON SCELLÉ 21 CFR PART 11</div>`
	if sealHash != "" {
		sealBanner = fmt.Sprintf(`<div class="seal-box official">✅ DOCUMENT OFFICIEL SCELLÉ 21 CFR PART 11 · Empreinte SHA-256 : <code>%s</code></div>`, html.EscapeString(sealHash))
	}
	wmClass := "wm-draft"
	if strings.Contains(watermark, "OFFICIEL") {
		wmClass = "wm-official"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<title>%s — %s</title>
<style>
  @page { size: A4; margin: 14mm; }
  body { font-family: 'Segoe UI', Arial, sans-serif; color: #0f172a; margin: 0; padding: 20px; background: #fff; font-size: 12.5px; line-height: 1.5; }
  .no-print { display: flex; justify-content: flex-end; gap: 8px; margin-bottom: 14px; }
  .no-print button { padding: 7px 14px; border-radius: 6px; border: 1px solid #1d4ed8; background: #1d4ed8; color: #fff; font-weight: 600; cursor: pointer; }
  @media print { .no-print { display: none !important; } body { padding: 0; } }
  .watermark { position: fixed; top: 42%%; left: 50%%; transform: translate(-50%%, -50%%) rotate(-32deg); font-size: 56px; font-weight: 900; pointer-events: none; z-index: 0; white-space: nowrap; }
  .wm-draft { color: rgba(234, 88, 12, 0.08); }
  .wm-official { color: rgba(5, 150, 105, 0.07); }
  .page { position: relative; z-index: 1; max-width: 820px; margin: 0 auto; }
  .hdr { display: flex; justify-content: space-between; align-items: flex-start; border: 2px solid #0f172a; padding: 12px 14px; margin-bottom: 14px; }
  .hdr-left h1 { margin: 0 0 4px 0; font-size: 16px; color: #0f172a; text-transform: uppercase; }
  .hdr-left .sub { font-size: 11px; color: #475569; }
  .hdr-right { text-align: right; font-size: 11px; }
  .seal-box { padding: 8px 12px; border-radius: 6px; font-size: 11px; font-weight: 700; margin-bottom: 14px; word-break: break-all; }
  .seal-box.official { background: #ecfdf5; border: 1px solid #10b981; color: #065f46; }
  .seal-box.draft { background: #fff7ed; border: 1px solid #f97316; color: #9a3412; }
  h2 { font-size: 13px; text-transform: uppercase; background: #f1f5f9; border-left: 4px solid #1d4ed8; padding: 6px 10px; margin: 16px 0 8px 0; }
  table { width: 100%%; border-collapse: collapse; margin-bottom: 10px; }
  th, td { border: 1px solid #cbd5e1; padding: 7px 9px; text-align: left; vertical-align: top; }
  th { background: #f8fafc; font-weight: 700; font-size: 11.5px; }
  .footer { margin-top: 22px; padding-top: 10px; border-top: 1px solid #cbd5e1; font-size: 10.5px; color: #64748b; display: flex; justify-content: space-between; }
</style>
</head>
<body>
<div class="watermark %s">%s</div>
<div class="page">
  <div class="no-print"><button onclick="window.print()">🖨️ Imprimer / Enregistrer en PDF (A4)</button></div>
  <div class="hdr">
    <div class="hdr-left">
      <h1>%s</h1>
      <div class="sub">SANAD PHARMA — Module Sanad eQMS · Conformité BPF (Décret 22-247) &amp; 21 CFR Part 11</div>
    </div>
    <div class="hdr-right">
      <div><strong>Établissement :</strong> %s</div>
      <div><strong>Agrément MIPH :</strong> %s</div>
      <div><strong>Réf. :</strong> %s</div>
      <div><strong>Édité le :</strong> %s UTC</div>
    </div>
  </div>
  %s
  %s
  <div class="footer">
    <span>SANAD PHARMA eQMS — Piste d'audit ALCOA+ immuable</span>
    <span>Référence : %s</span>
  </div>
</div>
</body>
</html>`,
		html.EscapeString(docRef), html.EscapeString(title),
		wmClass, html.EscapeString(watermark),
		html.EscapeString(title),
		html.EscapeString(orgName),
		html.EscapeString(miphLicense),
		html.EscapeString(docRef),
		time.Now().UTC().Format("02/01/2006 15:04"),
		sealBanner,
		bodyHTML,
		html.EscapeString(docRef),
	)
}

func (h *EQMSHandler) orgMeta(r *http.Request, orgID uuid.UUID) (string, string) {
	var orgName, miph string
	_ = h.pool.QueryRow(r.Context(), `SELECT COALESCE(legal_name, ''), COALESCE(miph_license_number, '—') FROM organizations WHERE id = $1`, orgID).Scan(&orgName, &miph)
	if orgName == "" {
		orgName = "Laboratoire Pharmaceutique"
	}
	return orgName, miph
}

// RenderDeviationReportHTML génère la Fiche Officielle de Déviation BPF (avec 5 Pourquoi / Ishikawa 6M).
func (h *EQMSHandler) RenderDeviationReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var code, title, cat, sev, status, medName, dmName, batch, desc, contain, rcMethod, impact, seal, gedCode string
	var quar bool
	var rcRaw []byte
	var createdAt time.Time
	var closedAt *time.Time
	err = h.pool.QueryRow(r.Context(), `
		SELECT d.deviation_code, d.title, d.category, d.severity, d.status,
		       COALESCE(m.brand_name_fr, ''), COALESCE(dm.commercial_name_fr, ''),
		       d.batch_number, d.description, d.containment_action, d.quarantine_applied,
		       d.root_cause_method, d.root_cause_data, d.impact_assessment, d.seal_hash,
		       COALESCE(gd.document_code, ''), d.created_at, d.closed_at
		FROM eqms_deviations d
		LEFT JOIN medicines m ON m.id = d.medicine_id
		LEFT JOIN medical_devices dm ON dm.id = d.medical_device_id
		LEFT JOIN ged_documents gd ON gd.id = d.ged_document_id
		WHERE d.id = $1 AND d.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&code, &title, &cat, &sev, &status, &medName, &dmName,
		&batch, &desc, &contain, &quar, &rcMethod, &rcRaw, &impact, &seal, &gedCode, &createdAt, &closedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable")
		return
	}

	rcMap := make(map[string]any)
	_ = json.Unmarshal(rcRaw, &rcMap)
	var rcRows strings.Builder
	for k, v := range rcMap {
		if str := strings.TrimSpace(fmt.Sprintf("%v", v)); str != "" {
			rcRows.WriteString(fmt.Sprintf("<tr><th style=\"width:28%%;\">%s</th><td>%s</td></tr>", html.EscapeString(k), html.EscapeString(str)))
		}
	}
	if rcRows.Len() == 0 {
		rcRows.WriteString("<tr><td colspan=\"2\">Investigation en cours / non renseignée</td></tr>")
	}
	prodLabel := medName
	if prodLabel == "" {
		prodLabel = dmName
	}
	if prodLabel == "" {
		prodLabel = "Transverse"
	}
	quarTxt := "Non"
	if quar {
		quarTxt = "OUI — Quarantaine appliquée"
	}
	closedTxt := "En cours"
	if closedAt != nil {
		closedTxt = closedAt.UTC().Format("02/01/2006 15:04 UTC")
	}

	body := fmt.Sprintf(`
		<h2>1. Identification de la Déviation</h2>
		<table>
			<tr><th style="width:25%%;">Code</th><td><strong>%s</strong></td><th style="width:20%%;">Criticité</th><td><strong>%s</strong></td></tr>
			<tr><th>Intitulé</th><td colspan="3">%s</td></tr>
			<tr><th>Catégorie BPF</th><td>%s</td><th>Statut</th><td>%s</td></tr>
			<tr><th>Produit / DM</th><td>%s</td><th>N° de Lot</th><td>%s</td></tr>
			<tr><th>Quarantaine</th><td>%s</td><th>Preuve GED</th><td>%s</td></tr>
			<tr><th>Déclarée le</th><td>%s</td><th>Clôturée le</th><td>%s</td></tr>
		</table>
		<h2>2. Description &amp; Confinement Immédiat</h2>
		<table>
			<tr><th style="width:25%%;">Description</th><td>%s</td></tr>
			<tr><th>Confinement</th><td>%s</td></tr>
		</table>
		<h2>3. Analyse des Causes Racines (%s)</h2>
		<table>%s</table>
		<h2>4. Évaluation d'Impact Qualité / Réglementaire</h2>
		<table><tr><td>%s</td></tr></table>
	`,
		html.EscapeString(code), html.EscapeString(strings.ToUpper(sev)),
		html.EscapeString(title), html.EscapeString(cat), html.EscapeString(status),
		html.EscapeString(prodLabel), html.EscapeString(batch), quarTxt, html.EscapeString(gedCode),
		createdAt.UTC().Format("02/01/2006 15:04 UTC"), closedTxt,
		html.EscapeString(desc), html.EscapeString(contain),
		html.EscapeString(rcMethod), rcRows.String(),
		html.EscapeString(impact),
	)

	wm := "BROUILLON / EN COURS"
	if status == "cloturee" {
		wm = "OFFICIEL — CLÔTURÉ"
	}
	orgName, miph := h.orgMeta(r, user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderEQMSReportShell("Fiche de Déviation & Non-Conformité BPF", code, orgName, miph, wm, seal, body)))
}

// RenderCAPAReportHTML génère la Fiche Officielle CAPA + Plan d'Actions + Preuve VOE.
func (h *EQMSHandler) RenderCAPAReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var code, title, cType, srcType, status, desc, rcSum, voePlan, voeRes, voeEvid, seal string
	var voeDays int
	var voeVerified bool
	err = h.pool.QueryRow(r.Context(), `
		SELECT capa_code, title, capa_type, source_type, status, description, root_cause_summary,
		       voe_plan, voe_period_days, voe_verified, voe_result, voe_evidence, seal_hash
		FROM eqms_capas WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&code, &title, &cType, &srcType, &status, &desc, &rcSum, &voePlan, &voeDays, &voeVerified, &voeRes, &voeEvid, &seal)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "CAPA introuvable")
		return
	}

	var actHTML strings.Builder
	rows, err := h.pool.Query(r.Context(), `SELECT action_title, department, assignee_name, status, evidence_note FROM eqms_capa_actions WHERE capa_id = $1 ORDER BY created_at ASC`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var at, dept, assign, st, ev string
			if rows.Scan(&at, &dept, &assign, &st, &ev) == nil {
				actHTML.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
					html.EscapeString(dept), html.EscapeString(at), html.EscapeString(assign), html.EscapeString(st), html.EscapeString(ev)))
			}
		}
	}
	if actHTML.Len() == 0 {
		actHTML.WriteString("<tr><td colspan=\"5\">Aucune sous-action enregistrée</td></tr>")
	}

	voeBadge := "🔒 EN ATTENTE DE VALIDATION VOE"
	if voeVerified {
		voeBadge = "✅ VOE VALIDÉE — EFFICACITÉ DÉMONTRÉE"
	}
	body := fmt.Sprintf(`
		<h2>1. Fiche CAPA</h2>
		<table>
			<tr><th style="width:22%%;">Code CAPA</th><td><strong>%s</strong></td><th style="width:20%%;">Type / Origine</th><td>%s · %s</td></tr>
			<tr><th>Intitulé</th><td colspan="3">%s</td></tr>
			<tr><th>Statut</th><td>%s</td><th>Période VOE</th><td>%d jours</td></tr>
			<tr><th>Description</th><td colspan="3">%s</td></tr>
			<tr><th>Causes racines</th><td colspan="3">%s</td></tr>
		</table>
		<h2>2. Plan d'Actions par Département</h2>
		<table>
			<thead><tr><th>Département</th><th>Action</th><th>Responsable</th><th>Statut</th><th>Preuve</th></tr></thead>
			<tbody>%s</tbody>
		</table>
		<h2>3. Vérification d'Efficacité (VOE — Étape Bloquante 21 CFR Part 11)</h2>
		<table>
			<tr><th style="width:25%%;">Statut VOE</th><td><strong>%s</strong></td></tr>
			<tr><th>Plan VOE</th><td>%s</td></tr>
			<tr><th>Résultat VOE</th><td>%s</td></tr>
			<tr><th>Preuve documentée</th><td>%s</td></tr>
		</table>
	`,
		html.EscapeString(code), html.EscapeString(cType), html.EscapeString(srcType),
		html.EscapeString(title), html.EscapeString(status), voeDays,
		html.EscapeString(desc), html.EscapeString(rcSum), actHTML.String(),
		voeBadge, html.EscapeString(voePlan), html.EscapeString(voeRes), html.EscapeString(voeEvid),
	)

	wm := "BROUILLON / EN COURS"
	if status == "cloturee" {
		wm = "OFFICIEL — CLÔTURÉ"
	}
	orgName, miph := h.orgMeta(r, user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderEQMSReportShell("Fiche CAPA & Vérification d'Efficacité (VOE)", code, orgName, miph, wm, seal, body)))
}

// RenderChangeControlReportHTML génère la Fiche d'Évaluation d'Impact Change Control (EI-CHG-01).
func (h *EQMSHandler) RenderChangeControlReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant Change Control invalide")
		return
	}
	var code, title, domainName, prio, status, curState, propState, justif, risk, riskAssess, classif, anppRef, seal, medName, dmName string
	var regImpact, anppApproved bool
	var reviewsRaw []byte
	err = h.pool.QueryRow(r.Context(), `
		SELECT cc.cc_code, cc.title, cc.change_domain, cc.priority, cc.status,
		       cc.current_state, cc.proposed_state, cc.justification,
		       cc.ich_q9_risk_score, cc.ich_q9_assessment, cc.reviews,
		       cc.regulatory_impact, cc.variation_classification, cc.anpp_approved, cc.anpp_approval_ref, cc.seal_hash,
		       COALESCE(m.brand_name_fr, ''), COALESCE(dm.commercial_name_fr, '')
		FROM eqms_change_controls cc
		LEFT JOIN medicines m ON m.id = cc.target_medicine_id
		LEFT JOIN medical_devices dm ON dm.id = cc.target_dm_id
		WHERE cc.id = $1 AND cc.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&code, &title, &domainName, &prio, &status, &curState, &propState, &justif,
		&risk, &riskAssess, &reviewsRaw, &regImpact, &classif, &anppApproved, &anppRef, &seal, &medName, &dmName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Change Control introuvable")
		return
	}

	reviews := make(map[string]map[string]any)
	_ = json.Unmarshal(reviewsRaw, &reviews)
	var revRows strings.Builder
	for dept, rObj := range reviews {
		revRows.WriteString(fmt.Sprintf("<tr><td><strong>%s</strong></td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(dept),
			html.EscapeString(fmt.Sprintf("%v", rObj["decision"])),
			html.EscapeString(fmt.Sprintf("%v", rObj["comment"])),
			html.EscapeString(fmt.Sprintf("%v", rObj["reviewer"])),
		))
	}
	if revRows.Len() == 0 {
		revRows.WriteString("<tr><td colspan=\"4\">Aucun avis multi-pôles enregistré</td></tr>")
	}
	prod := medName
	if prod == "" {
		prod = dmName
	}
	if prod == "" {
		prod = "Transverse"
	}
	regTxt := "Interne seul (aucun impact réglementaire)"
	if regImpact {
		regTxt = fmt.Sprintf("Impact Réglementaire ANPP (LD-DEPP07/V01 — %s) · Approbation ANPP : %v (%s)", classif, anppApproved, anppRef)
	}

	body := fmt.Sprintf(`
		<h2>1. Identification du Changement (EI-CHG-01 — Comité CCB)</h2>
		<table>
			<tr><th style="width:22%%;">Code CC</th><td><strong>%s</strong></td><th style="width:20%%;">Domaine / Priorité</th><td>%s · %s</td></tr>
			<tr><th>Intitulé</th><td colspan="3">%s</td></tr>
			<tr><th>Produit / DM</th><td>%s</td><th>Risque ICH Q9</th><td><strong>%s</strong></td></tr>
			<tr><th>Statut</th><td>%s</td><th>Impact Réglementaire</th><td>%s</td></tr>
		</table>
		<h2>2. Analyse Comparative &amp; Justification</h2>
		<table>
			<tr><th style="width:25%%;">Situation Actuelle</th><td>%s</td></tr>
			<tr><th>Situation Proposée</th><td>%s</td></tr>
			<tr><th>Justification &amp; ICH Q9</th><td>%s %s</td></tr>
		</table>
		<h2>3. Revue Multi-Pôles (AQ / CQ / Production / Affaires Réglementaires)</h2>
		<table>
			<thead><tr><th>Pôle</th><th>Décision</th><th>Commentaire Technique</th><th>Évaluateur</th></tr></thead>
			<tbody>%s</tbody>
		</table>
	`,
		html.EscapeString(code), html.EscapeString(domainName), html.EscapeString(prio),
		html.EscapeString(title), html.EscapeString(prod), html.EscapeString(strings.ToUpper(risk)),
		html.EscapeString(status), html.EscapeString(regTxt),
		html.EscapeString(curState), html.EscapeString(propState),
		html.EscapeString(justif), html.EscapeString(riskAssess), revRows.String(),
	)

	wm := "BROUILLON / EN COURS"
	if status == "cloture" {
		wm = "OFFICIEL — CLÔTURÉ"
	}
	orgName, miph := h.orgMeta(r, user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderEQMSReportShell("Fiche d'Évaluation d'Impact Change Control (EI-CHG-01)", code, orgName, miph, wm, seal, body)))
}

// RenderAuditReportHTML génère le Rapport Officiel d'Audit BPF / Fournisseur et ses constats.
func (h *EQMSHandler) RenderAuditReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant audit invalide")
		return
	}
	var code, title, aType, lead, status, concl, scope, gedCode string
	err = h.pool.QueryRow(r.Context(), `
		SELECT a.audit_code, a.title, a.audit_type, a.lead_auditor, a.status, a.overall_conclusion, a.scope_description, COALESCE(gd.document_code, '')
		FROM eqms_audits a
		LEFT JOIN ged_documents gd ON gd.id = a.ged_report_doc_id
		WHERE a.id = $1 AND a.organization_id = $2
	`, id, user.OrganizationID).Scan(&code, &title, &aType, &lead, &status, &concl, &scope, &gedCode)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Audit introuvable")
		return
	}
	var findHTML strings.Builder
	fRows, err := h.pool.Query(r.Context(), `SELECT finding_code, severity, reference_clause, description, status FROM eqms_audit_findings WHERE audit_id = $1 ORDER BY created_at ASC`, id)
	if err == nil {
		defer fRows.Close()
		for fRows.Next() {
			var fc, sev, cl, desc, st string
			if fRows.Scan(&fc, &sev, &cl, &desc, &st) == nil {
				findHTML.WriteString(fmt.Sprintf("<tr><td><strong>%s</strong></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
					html.EscapeString(fc), html.EscapeString(sev), html.EscapeString(cl), html.EscapeString(desc), html.EscapeString(st)))
			}
		}
	}
	if findHTML.Len() == 0 {
		findHTML.WriteString("<tr><td colspan=\"5\">Aucun constat d'écart enregistré</td></tr>")
	}

	body := fmt.Sprintf(`
		<h2>1. Fiche d'Audit BPF / Fournisseur</h2>
		<table>
			<tr><th style="width:22%%;">Code Audit</th><td><strong>%s</strong></td><th style="width:20%%;">Type</th><td>%s</td></tr>
			<tr><th>Intitulé</th><td colspan="3">%s</td></tr>
			<tr><th>Auditeur Lead</th><td>%s</td><th>Statut / Conclusion</th><td>%s · <strong>%s</strong></td></tr>
			<tr><th>Rapport GED</th><td>%s</td><th>Périmètre</th><td>%s</td></tr>
		</table>
		<h2>2. Constats &amp; Écarts Observés (Findings)</h2>
		<table>
			<thead><tr><th>Code</th><th>Criticité</th><th>Clause Réf.</th><th>Description</th><th>Statut</th></tr></thead>
			<tbody>%s</tbody>
		</table>
	`,
		html.EscapeString(code), html.EscapeString(aType), html.EscapeString(title),
		html.EscapeString(lead), html.EscapeString(status), html.EscapeString(concl),
		html.EscapeString(gedCode), html.EscapeString(scope), findHTML.String(),
	)

	wm := "BROUILLON / EN COURS"
	if status == "cloture" {
		wm = "OFFICIEL — CLÔTURÉ"
	}
	orgName, miph := h.orgMeta(r, user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderEQMSReportShell("Rapport d'Audit BPF / Qualification Fournisseur", code, orgName, miph, wm, "", body)))
}

// RenderTrainingMatrixReportHTML génère la Matrice d'Habilitation & Formations SOP (Audit-Ready).
func (h *EQMSHandler) RenderTrainingMatrixReportHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT document_code, document_title, document_version, user_name, department, status, COALESCE(attestation_hash, ''), completed_at
		FROM eqms_training_records
		WHERE organization_id = $1
		ORDER BY document_code ASC, user_name ASC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur génération matrice formations: "+err.Error())
		return
	}
	defer rows.Close()

	var trHTML strings.Builder
	total, done := 0, 0
	for rows.Next() {
		var dCode, dTitle, dVer, uName, dept, st, hash string
		var compAt *time.Time
		if rows.Scan(&dCode, &dTitle, &dVer, &uName, &dept, &st, &hash, &compAt) == nil {
			total++
			if st == "lu_atteste" {
				done++
			}
			compStr := "—"
			if compAt != nil {
				compStr = compAt.UTC().Format("02/01/2006 15:04")
			}
			hashShort := "—"
			if len(hash) > 16 {
				hashShort = hash[:16] + "…"
			}
			trHTML.WriteString(fmt.Sprintf("<tr><td><strong>%s</strong> (%s)<br><small>%s</small></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><code>%s</code></td></tr>",
				html.EscapeString(dCode), html.EscapeString(dVer), html.EscapeString(dTitle),
				html.EscapeString(uName), html.EscapeString(dept), html.EscapeString(st), compStr, html.EscapeString(hashShort)))
		}
	}
	if trHTML.Len() == 0 {
		trHTML.WriteString("<tr><td colspan=\"6\">Aucune tâche de formation SOP enregistrée</td></tr>")
	}
	rate := 100.0
	if total > 0 {
		rate = float64(done*100) / float64(total)
	}
	body := fmt.Sprintf(`
		<h2>Synthèse de Conformité Formation SOP (BPF Décret 22-247)</h2>
		<table>
			<tr><th>Total Tâches Assignées</th><td><strong>%d</strong></td><th>Attestées (21 CFR Part 11)</th><td><strong>%d</strong></td><th>Taux de Conformité</th><td><strong>%.1f %%</strong></td></tr>
		</table>
		<h2>Registre Nominatif d'Habilitation SOP</h2>
		<table>
			<thead><tr><th>SOP &amp; Version</th><th>Collaborateur</th><th>Département</th><th>Statut</th><th>Date Attestation</th><th>Sceau SHA-256</th></tr></thead>
			<tbody>%s</tbody>
		</table>
	`, total, done, rate, trHTML.String())

	orgName, miph := h.orgMeta(r, user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(renderEQMSReportShell("Matrice d'Habilitation & Formations SOP", "MATRICE-SOP-BPF", orgName, miph, "OFFICIEL — AUDIT-READY", "", body)))
}

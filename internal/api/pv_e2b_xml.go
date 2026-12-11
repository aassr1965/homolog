package api

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"strings"
	"time"

	"homolog/internal/domain"
)

// PVSLAResult décrit les échéances légales calculées selon le Guide Algérien BPPV v2.0 (Arrêté du 10/09/2025).
type PVSLAResult struct {
	SLADueAt     time.Time
	MIPHDueAt    *time.Time
	SLARuleLabel string
}

// ComputePVSLA calcule les délais légaux de soumission CNPM / CIOMS / MIPh selon BPPV v2.0.
func ComputePVSLA(channel string, dayZero time.Time, isSerious, isFatalOrLifeThreatening bool) PVSLAResult {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	switch ch {
	case "EUL_URGENCE":
		if isSerious {
			return PVSLAResult{
				SLADueAt:     dayZero.Add(24 * time.Hour),
				SLARuleLabel: "Urgence / EUL — Grave ≤ 24h (Rapport final ≤ 15j)",
			}
		}
		return PVSLAResult{
			SLADueAt:     dayZero.AddDate(0, 0, 7),
			SLARuleLabel: "Urgence / EUL — Non grave ≤ 7j (Rapport final ≤ 15j)",
		}

	case "ESSAI_CLINIQUE_SUSAR":
		miphDue := dayZero.AddDate(0, 0, 7) // MIPh Art. 395-396 <= 7j
		if isFatalOrLifeThreatening {
			return PVSLAResult{
				SLADueAt:     dayZero.AddDate(0, 0, 7),
				MIPHDueAt:    &miphDue,
				SLARuleLabel: "SUSAR Essai Clinique (CIOMS) — Mortel / Pronostic vital ≤ 7j (+8j suivi) & MIPh ≤ 7j",
			}
		}
		return PVSLAResult{
			SLADueAt:     dayZero.AddDate(0, 0, 15),
			MIPHDueAt:    &miphDue,
			SLARuleLabel: "SUSAR Essai Clinique (CIOMS) — Autre grave ≤ 15j & MIPh Art. 395-396 ≤ 7j",
		}

	default: // POST_AMM
		if isSerious {
			return PVSLAResult{
				SLADueAt:     dayZero.AddDate(0, 0, 15),
				SLARuleLabel: "Post-AMM Standard (CNPM e-Reporting) — Grave ≤ 15j calendaires",
			}
		}
		return PVSLAResult{
			SLADueAt:     dayZero.AddDate(0, 0, 90),
			SLARuleLabel: "Post-AMM Standard (CNPM e-Reporting) — Non grave ≤ 90j calendaires",
		}
	}
}

// ComputePVSLAStatus évalue l'état temps réel du SLA d'un ICSR.
func ComputePVSLAStatus(c *domain.PVICSRCase, now time.Time) string {
	if c.Status == "soumis_cnpm" || c.SubmittedAt != nil {
		return "SUBMITTED"
	}
	if c.Status == "annule" {
		return "NULLIFIED"
	}
	if now.After(c.SLADueAt) {
		return "OVERDUE"
	}
	if c.SLADueAt.Sub(now) <= 48*time.Hour {
		return "WARNING"
	}
	return "ON_TIME"
}

func xmlEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	res := strings.ReplaceAll(buf.String(), `"`, "&quot;")
	return strings.ReplaceAll(res, `'`, "&apos;")
}

// GenerateICHE2BR3XML produit un document XML conforme ICH E2B(R3) / ISO 27953-2
// prêt pour import dans le portail e-Reporting du CNPM Algérie (www.cnpm.org.dz).
func GenerateICHE2BR3XML(c *domain.PVICSRCase, orgName string) string {
	nowStr := time.Now().UTC().Format("20060102150405+0000")
	j0Str := c.DayZero.UTC().Format("20060102")

	patientCode := strings.TrimSpace(c.PatientCodeAnon)
	patientTag := fmt.Sprintf(`<name>%s</name>`, xmlEsc(patientCode))
	if patientCode == "" || strings.EqualFold(patientCode, "MSK") {
		patientTag = `<name nullFlavor="MSK"/>`
	}

	sexCode := "0"
	switch strings.ToUpper(strings.TrimSpace(c.PatientSex)) {
	case "M":
		sexCode = "1"
	case "F":
		sexCode = "2"
	}

	ageXML := `<value xsi:type="PQ" nullFlavor="UNK"/>`
	if c.PatientAgeValue != nil {
		unit := strings.TrimSpace(c.PatientAgeUnit)
		if unit == "" {
			unit = "a"
		}
		ageXML = fmt.Sprintf(`<value xsi:type="PQ" value="%.1f" unit="%s"/>`, *c.PatientAgeValue, xmlEsc(unit))
	}

	meddraPT := strings.TrimSpace(c.MedDRAPTCode)
	if meddraPT == "" {
		meddraPT = "UNK"
	}
	meddraVer := strings.TrimSpace(c.MedDRAVersion)
	if meddraVer == "" {
		meddraVer = "27.1"
	}

	batchXML := `<lotNumberText nullFlavor="UNK"/>`
	if strings.TrimSpace(c.SuspectBatchNumber) != "" {
		batchXML = fmt.Sprintf(`<lotNumberText>%s</lotNumberText>`, xmlEsc(c.SuspectBatchNumber))
	}

	litXML := ""
	if strings.TrimSpace(c.LiteratureVancouverRef) != "" {
		litXML = fmt.Sprintf("\n        <!-- C.4.r.2 Référence Littérature (Style Vancouver) -->\n        <reference typeCode=\"REFR\"><document><bibliographicDesignationText>%s</bibliographicDesignationText></document></reference>", xmlEsc(c.LiteratureVancouverRef))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- ES-PV-01 : Export ICH E2B(R3) / ISO 27953-2 — CNPM Algérie (www.cnpm.org.dz) — BPPV v2.0 (Arrêté 10/09/2025) -->
<MCCI_IN200100UV01 xmlns="urn:hl7-org:v3" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ITSVersion="XML_1.0">
  <id root="2.16.840.1.113883.3.989.2.1.3.22" extension="%s"/>
  <creationTime value="%s"/>
  <responseModeCode code="D"/>
  <interactionId root="2.16.840.1.113883.1.6" extension="MCCI_IN200100UV01"/>
  <PORR_IN049016UV>
    <id root="2.16.840.1.113883.3.989.2.1.3.1" extension="%s"/>
    <creationTime value="%s"/>
    <interactionId root="2.16.840.1.113883.1.6" extension="PORR_IN049016UV"/>
    <controlActProcess classCode="CACT" moodCode="EVN">
      <effectiveTime value="%s"/>
      <subject typeCode="SUBJ">
        <investigationEvent classCode="INVSTG" moodCode="EVN">
          <!-- C.1.1 / C.1.8.1 Identifiant mondial unique du cas -->
          <id root="2.16.840.1.113883.3.989.2.1.3.2" extension="%s"/>
          <code code="PAT_ADV_EVNT" codeSystem="2.16.840.1.113883.5.4"/>
          <!-- H.1 Narratif chronologique & Imputabilité (OMS-UMC / Méthode française / OMS-AEFI) -->
          <text>%s | Imputabilité: OMS-UMC=%s ; Méthode FR=%s ; OMS-AEFI=%s</text>
          <statusCode code="active"/>
          <effectiveTime><low value="%s"/></effectiveTime>%s
          <!-- C.3 Expéditeur (Détenteur DE Algérie) -->
          <author typeCode="AUT">
            <assignedEntity classCode="ASSIGNED">
              <representedOrganization classCode="ORG" determinerCode="INSTANCE">
                <name>%s</name>
              </representedOrganization>
            </assignedEntity>
          </author>
          <!-- D. Patient anonymisé (Loi n° 18-07 / Loi n° 25-11) -->
          <component typeCode="COMP">
            <adverseEventAssessment classCode="INVSTG" moodCode="EVN">
              <subject1 typeCode="SBJ">
                <primaryRole classCode="INVSBJ">
                  <player1 classCode="PSN" determinerCode="INSTANCE">
                    %s
                    <administrativeGenderCode code="%s" codeSystem="1.0.5218"/>
                  </player1>
                  <subjectOf2 typeCode="SBJ">
                    <observation classCode="OBS" moodCode="EVN">
                      <code code="3" codeSystem="2.16.840.1.113883.3.989.2.1.1.19" displayName="age"/>
                      %s
                    </observation>
                  </subjectOf2>
                </primaryRole>
              </subject1>
              <!-- G.k Médicament suspect (ISO IDMP / Biologique nom + lot) -->
              <component typeCode="COMP">
                <causalityAssessment classCode="OBS" moodCode="EVN">
                  <code code="39" codeSystem="2.16.840.1.113883.3.989.2.1.1.19" displayName="causality"/>
                  <value xsi:type="ST">%s</value>
                  <subject2 typeCode="SUBJ">
                    <productUseReference classCode="SBADM" moodCode="EVN">
                      <consumable typeCode="CSM">
                        <instanceOfKind classCode="INST">
                          <kindOfProduct classCode="MMAT" determinerCode="KIND">
                            <code code="%s" codeSystem="2.16.840.1.113883.3.989.2.1.1.20" displayName="%s"/>
                            <name>%s</name>
                            %s
                          </kindOfProduct>
                        </instanceOfKind>
                      </consumable>
                    </productUseReference>
                  </subject2>
                </causalityAssessment>
              </component>
              <!-- E.i Effet indésirable (MedDRA %s) -->
              <component typeCode="COMP">
                <observation classCode="OBS" moodCode="EVN">
                  <code code="29" codeSystem="2.16.840.1.113883.3.989.2.1.1.19" displayName="reaction"/>
                  <value xsi:type="CD" code="%s" codeSystem="2.16.840.1.113883.6.163" codeSystemVersion="%s" displayName="%s"/>
                  <outboundRelationship2 typeCode="PERT">
                    <observation classCode="OBS" moodCode="EVN">
                      <code code="34" codeSystem="2.16.840.1.113883.3.989.2.1.1.19" displayName="seriousness"/>
                      <value xsi:type="BL" value="%t"/>
                    </observation>
                  </outboundRelationship2>
                </observation>
              </component>
            </adverseEventAssessment>
          </component>
        </investigationEvent>
      </subject>
    </controlActProcess>
  </PORR_IN049016UV>
</MCCI_IN200100UV01>
`,
		xmlEsc(c.WorldwideCaseID), nowStr,
		xmlEsc(c.WorldwideCaseID), nowStr, nowStr,
		xmlEsc(c.WorldwideCaseID),
		xmlEsc(c.NarrativeChronological), xmlEsc(c.OMSUMCScore), xmlEsc(c.FrenchMethodScore), xmlEsc(c.OMSAEFIScore),
		j0Str, litXML,
		xmlEsc(orgName),
		patientTag, sexCode, ageXML,
		xmlEsc(c.OMSUMCScore),
		xmlEsc(c.SuspectIDMPCode), xmlEsc(c.SuspectINNDCI), xmlEsc(c.SuspectBrandName), batchXML,
		xmlEsc(meddraVer),
		xmlEsc(meddraPT), xmlEsc(meddraVer), xmlEsc(c.ReactionTerm),
		c.IsSerious,
	)
}

// RenderPSMFSummaryHTML génère l'état imprimable ES-PV-03 (Résumé officiel PSMF ANPP — 7 sections, 9 Annexes & Logbook).
func RenderPSMFSummaryHTML(orgName string, qppv *domain.PVQPPVProfile, psmf *domain.PVPSMFRecord) string {
	var secRows strings.Builder
	sectionLabels := [][2]string{
		{"S1", "Section 1 — Personne Qualifiée Responsable de la Pharmacovigilance (QPPV / RLPV Algérie)"},
		{"S2", "Section 2 — Structure organisationnelle du détenteur / exploitant DE"},
		{"S3", "Section 3 — Sources des données de sécurité & points de collecte"},
		{"S4", "Section 4 — Systèmes informatisés, bases de données PV & validation CSV"},
		{"S5", "Section 5 — Processus de pharmacovigilance, SOP & gestion des signaux/PGR/PSUR"},
		{"S6", "Section 6 — Performance du système PV (objectif ≥ 90 %) & KPIs"},
		{"S7", "Section 7 — Système Qualité PV, audits basés sur les risques & rétention (+5/+10/permanent)"},
	}
	for _, s := range sectionLabels {
		val := strings.TrimSpace(psmf.Sections[s[0]])
		if val == "" {
			val = "Non renseigné"
		}
		secRows.WriteString(fmt.Sprintf("<tr><th>%s</th><td>%s</td></tr>", html.EscapeString(s[1]), html.EscapeString(val)))
	}

	var annRows strings.Builder
	annexLabels := [][2]string{
		{"A", "Annexe A — Liste et coordonnées QPPV / Backup & CV"},
		{"B", "Annexe B — Liste des contrats de délégation / sous-traitance PV"},
		{"C", "Annexe C — Liste des sources de données de sécurité & partenaires"},
		{"D", "Annexe D — Inventaire des bases de données informatisées & validation"},
		{"E", "Annexe E — Liste des Procédures Opératoires Normalisées (SOP PV)"},
		{"F", "Annexe F — Indicateurs de performance & suivi conformité SLA"},
		{"G", "Annexe G — Calendrier et historique des audits PV (5 ans)"},
		{"H", "Annexe H — Liste exhaustive des produits couverts (DE/DH, Biologiques, ▼)"},
		{"I", "Annexe I — Journal des modifications (Logbook 5 ans)"},
	}
	for _, a := range annexLabels {
		val := strings.TrimSpace(psmf.Annexes[a[0]])
		if val == "" {
			val = "—"
		}
		annRows.WriteString(fmt.Sprintf("<tr><th>%s</th><td>%s</td></tr>", html.EscapeString(a[1]), html.EscapeString(val)))
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="fr"><head><meta charset="UTF-8"><title>ES-PV-03 — Résumé Officiel PSMF (%s)</title>
<style>body{font-family:Segoe UI,Arial,sans-serif;color:#0f172a;margin:24px;line-height:1.45;}
.hdr{border-bottom:2px solid #0284c7;padding-bottom:10px;margin-bottom:16px;display:flex;justify-content:space-between;}
table{width:100%%;border-collapse:collapse;margin:12px 0;font-size:12.5px;}
th,td{border:1px solid #cbd5e1;padding:7px 10px;text-align:left;vertical-align:top;}
th{background:#f1f5f9;width:36%%;}
@media print{.no-print{display:none;}}</style></head><body>
<div class="no-print" style="margin-bottom:12px;"><button onclick="window.print()" style="padding:8px 14px;background:#0284c7;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (ES-PV-03)</button></div>
<div class="hdr">
  <div><strong>RÉPUBLIQUE ALGÉRIENNE DÉMOCRATIQUE ET POPULAIRE</strong><br>ANPP / CNPM — Guide Algérien BPPV v2.0 (Arrêté du 10/09/2025)</div>
  <div style="text-align:right;"><strong>ES-PV-03</strong><br><small>PSMF v%s (%s)</small></div>
</div>
<h2 style="margin:0 0 10px 0;">Résumé du Dossier Maître du Système de Pharmacovigilance (PSMF)</h2>
<table>
  <tr><th>Établissement Titulaire / Exploitant</th><td><strong>%s</strong> — Code PSMF : %s</td></tr>
  <tr><th>QPPV / RLPV Algérie</th><td><strong>%s</strong> (%s) — Tél. Astreinte 24/24 : %s — Résidence Algérie : %s</td></tr>
  <tr><th>Utilisateurs e-Reporting CNPM (max 3)</th><td>%s</td></tr>
  <tr><th>Résumé Officiel ANPP</th><td>%s</td></tr>
  <tr><th>Rétention Légale BPPV v2.0</th><td>PSMF : +%d ans post-arrêt système | Docs PV : +10 ans post-DE | ICSRs : Permanent</td></tr>
</table>
<h3>7 Sections Structurées du PSMF</h3>
<table>%s</table>
<h3>9 Annexes (A à I)</h3>
<table>%s</table>
</body></html>`,
		html.EscapeString(psmf.PSMFCode),
		html.EscapeString(psmf.VersionLabel), html.EscapeString(psmf.ScopeMode),
		html.EscapeString(orgName), html.EscapeString(psmf.PSMFCode),
		html.EscapeString(qppv.FullName), html.EscapeString(qppv.Qualification), html.EscapeString(qppv.OnCallPhone247),
		map[bool]string{true: "Oui ✅", false: "Non ⚠️"}[qppv.ResidesInAlgeria],
		html.EscapeString(strings.Join(qppv.CNPMEReportingUsers, ", ")),
		html.EscapeString(psmf.ANPPSummaryText),
		psmf.RetentionYearsPost,
		secRows.String(),
		annRows.String(),
	)
}

// RenderZeroReportHTML génère l'état imprimable ES-PV-02 (Déclaration Trimestrielle « Évènements Zéro » CNPM).
func RenderZeroReportHTML(orgName, qppvName string, zr *domain.PVZeroReport) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="fr"><head><meta charset="UTF-8"><title>ES-PV-02 — Déclaration Trimestrielle Évènements Zéro T%d/%d</title>
<style>body{font-family:Segoe UI,Arial,sans-serif;color:#0f172a;margin:24px;line-height:1.5;}
.hdr{border-bottom:2px solid #0284c7;padding-bottom:10px;margin-bottom:16px;display:flex;justify-content:space-between;}
table{width:100%%;border-collapse:collapse;margin:14px 0;font-size:13px;}
th,td{border:1px solid #cbd5e1;padding:8px 10px;text-align:left;}
th{background:#f1f5f9;width:36%%;}
@media print{.no-print{display:none;}}</style></head><body>
<div class="no-print" style="margin-bottom:12px;"><button onclick="window.print()" style="padding:8px 14px;background:#0284c7;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (ES-PV-02)</button></div>
<div class="hdr">
  <div><strong>CENTRE NATIONAL DE PHARMACOVIGILANCE ET DE MATÉRIOVIGILANCE (CNPM)</strong><br>Guide Algérien BPPV v2.0 — Arrêté du 10 septembre 2025</div>
  <div style="text-align:right;"><strong>ES-PV-02</strong><br><small>Trimestre T%d / %d</small></div>
</div>
<h2>Attestation Trimestrielle de Réconciliation PV / « Évènements Zéro »</h2>
<table>
  <tr><th>Établissement Titulaire / Exploitant DE</th><td><strong>%s</strong></td></tr>
  <tr><th>Période Déclarée</th><td><strong>Trimestre T%d — Année %d</strong></td></tr>
  <tr><th>Nombre d'ICSRs enregistrés sur la période</th><td><strong>%d cas</strong></td></tr>
  <tr><th>Notes de Réconciliation PV</th><td>%s</td></tr>
  <tr><th>Responsable QPPV / RLPV Algérie</th><td>%s</td></tr>
  <tr><th>Déclaré par / Date</th><td>%s — %s</td></tr>
</table>
<p style="margin-top:24px;font-size:12.5px;">Le Pharmacien Responsable de la Pharmacovigilance (QPPV / RLPV Algérie) atteste sur l'honneur l'exactitude de la réconciliation trimestrielle des cas d'effets indésirables conformément au Guide Algérien des BPPV v2.0.</p>
</body></html>`,
		zr.ReportQuarter, zr.ReportYear,
		zr.ReportQuarter, zr.ReportYear,
		html.EscapeString(orgName),
		zr.ReportQuarter, zr.ReportYear,
		zr.ICSRCountInPeriod,
		html.EscapeString(zr.ReconciliationNotes),
		html.EscapeString(qppvName),
		html.EscapeString(zr.SubmittedByName),
		zr.SubmittedAt.Format("02/01/2006 15:04"),
	)
}

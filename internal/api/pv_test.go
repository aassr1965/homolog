package api

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
)

func TestGenerateICHE2BR3XMLQuotesEscaping(t *testing.T) {
	c := &domain.PVICSRCase{
		WorldwideCaseID:        `DZ-SANAD-2026-"TEST"`,
		DayZero:                time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC),
		PatientCodeAnon:        `DZ-PAT-'01'`,
		PatientSex:             "F",
		SuspectBrandName:       `SANAD-MAB "Bio"`,
		SuspectINNDCI:          `Rituximab <100mg>`,
		SuspectBatchNumber:     `LOT-01`,
		ReactionTerm:           `Sensation de "brûlure" & d'œdème`,
		MedDRAVersion:          "27.1",
		MedDRAPTCode:           "10002198",
		IsSerious:              true,
		NarrativeChronological: `Patient décrit une "brûlure" après perfusion.`,
		OMSUMCScore:            "Probable",
	}
	xmlStr := GenerateICHE2BR3XML(c, `Labo "Alger" & Cie`)
	var parsed any
	if err := xml.Unmarshal([]byte(xmlStr), &parsed); err != nil {
		t.Fatalf("E2B(R3) XML with quotes must remain well-formed: %v", err)
	}
}

func TestComputePVSLABPPVv2(t *testing.T) {
	j0 := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

	r1 := ComputePVSLA("POST_AMM", j0, true, false)
	if r1.SLADueAt != j0.AddDate(0, 0, 15) {
		t.Fatalf("POST_AMM serious = %v, want +15d", r1.SLADueAt)
	}
	r2 := ComputePVSLA("POST_AMM", j0, false, false)
	if r2.SLADueAt != j0.AddDate(0, 0, 90) {
		t.Fatalf("POST_AMM non-serious = %v, want +90d", r2.SLADueAt)
	}
	r3 := ComputePVSLA("EUL_URGENCE", j0, true, false)
	if r3.SLADueAt != j0.Add(24*time.Hour) {
		t.Fatalf("EUL_URGENCE serious = %v, want +24h", r3.SLADueAt)
	}
	r4 := ComputePVSLA("EUL_URGENCE", j0, false, false)
	if r4.SLADueAt != j0.AddDate(0, 0, 7) {
		t.Fatalf("EUL_URGENCE non-serious = %v, want +7d", r4.SLADueAt)
	}
	r5 := ComputePVSLA("ESSAI_CLINIQUE_SUSAR", j0, true, true)
	if r5.SLADueAt != j0.AddDate(0, 0, 7) || r5.MIPHDueAt == nil || *r5.MIPHDueAt != j0.AddDate(0, 0, 7) {
		t.Fatalf("SUSAR fatal = %+v, want +7d & MIPh +7d", r5)
	}
	r6 := ComputePVSLA("ESSAI_CLINIQUE_SUSAR", j0, true, false)
	if r6.SLADueAt != j0.AddDate(0, 0, 15) || r6.MIPHDueAt == nil || *r6.MIPHDueAt != j0.AddDate(0, 0, 7) {
		t.Fatalf("SUSAR other = %+v, want +15d & MIPh +7d", r6)
	}
}

func TestPharmacovigilanceBPPVv2Endpoints(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non accessible (%v)", err)
	}
	defer db.Close()

	var orgID, userID uuid.UUID
	var userEmail string
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatalf("organisation introuvable: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT id, email FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&userID, &userEmail); err != nil {
		t.Fatalf("utilisateur introuvable: %v", err)
	}

	h := NewPVHandler(db.Pool, audit.NewService(db.Pool))
	sessUser := &auth.SessionUser{
		UserID:         userID,
		OrganizationID: orgID,
		Email:          userEmail,
		Role:           "directeur_technique",
	}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, sessUser)))
		})
	})
	r.Get("/api/v1/pv/dashboard", h.GetPVDashboard)
	r.Get("/api/v1/pv/qppv", h.GetQPPVProfile)
	r.Put("/api/v1/pv/qppv", h.UpsertQPPVProfile)
	r.Get("/api/v1/pv/psmf", h.GetPSMF)
	r.Put("/api/v1/pv/psmf", h.UpsertPSMF)
	r.Get("/api/v1/pv/psmf/summary", h.RenderPSMFSummary)
	r.Get("/api/v1/pv/icsr", h.ListICSRs)
	r.Post("/api/v1/pv/icsr", h.CreateICSR)
	r.Post("/api/v1/pv/icsr/{id}/submit", h.SubmitICSR)
	r.Post("/api/v1/pv/icsr/{id}/nullify", h.NullifyICSR)
	r.Get("/api/v1/pv/icsr/{id}/e2b-xml", h.ExportICSRE2BXML)
	r.Get("/api/v1/pv/zero-reports", h.ListZeroReports)
	r.Post("/api/v1/pv/zero-reports", h.CreateZeroReport)
	r.Get("/api/v1/pv/zero-reports/{id}/print", h.RenderZeroReport)

	// 1. QPPV : rejet > 3 utilisateurs CNPM (règle BPPV v2.0)
	badQPPV := `{"full_name":"Dr. Nadia K.","cnpm_ereporting_users":["u1@lab.dz","u2@lab.dz","u3@lab.dz","u4@lab.dz"]}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/pv/qppv", bytes.NewBufferString(badQPPV)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >3 CNPM users, got %d", w.Code)
	}

	// QPPV valide
	okQPPV := `{"full_name":"Dr. Nadia Khelifi","qualification":"Docteur en Pharmacie","resides_in_algeria":true,"is_full_time":true,"experience_years":5,"on_call_phone_24_7":"+213 550 11 22 33","cnpm_ereporting_users":["qppv@lab.dz","backup@lab.dz"]}`
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/pv/qppv", bytes.NewBufferString(okQPPV)))
	if w.Code != http.StatusOK {
		t.Fatalf("PUT qppv = %d (%s)", w.Code, w.Body.String())
	}

	// 2. PSMF + Logbook + Résumé ES-PV-03
	psmfBody := `{"psmf_code":"PSMF-DZ-2026","version_label":"2.0","scope_mode":"NATIONAL_ALGERIE","status":"en_vigueur","anpp_summary_text":"Système PV conforme BPPV v2.0","sections":{"S1":"Dr. Nadia Khelifi (QPPV Algérie)","S5":"SOP-PV-001 à SOP-PV-012"},"annexes":{"A":"CV QPPV","I":"Logbook 5 ans"},"change_section":"S1/S5","change_summary":"Alignement Arrêté 10/09/2025"}`
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/pv/psmf", bytes.NewBufferString(psmfBody)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "PSMF-DZ-2026") {
		t.Fatalf("PUT psmf = %d (%s)", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/psmf/summary", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ES-PV-03") {
		t.Fatalf("GET psmf/summary = %d", w.Code)
	}

	// 3. ICSR : blocage anonymisation Loi 25-11 (nom complet en clair)
	badAnon := `{"patient_code_anon":"Karim Benali","reporter_qualification":"Medecin","suspect_brand_name":"SANAD-MAB","reaction_term":"Urticaire"}`
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/icsr", bytes.NewBufferString(badAnon)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-anonymized patient name, got %d", w.Code)
	}

	// ICSR : blocage biologique sans n° de lot
	badBio := `{"patient_code_anon":"DZ-PAT-009","reporter_qualification":"Medecin","suspect_brand_name":"SANAD-MAB","is_biological":true,"reaction_term":"Choc anaphylactique"}`
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/icsr", bytes.NewBufferString(badBio)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for biological without batch, got %d", w.Code)
	}

	// ICSR : création valide (biologique grave + lot + MedDRA)
	okICSR := `{"reporting_channel":"POST_AMM","patient_code_anon":"DZ-PAT-009","patient_sex":"F","patient_age_value":42,"reporter_qualification":"Medecin","reporter_wilaya":"16 - Alger","suspect_brand_name":"SANAD-MAB 100mg","suspect_inn_dci":"Rituximab","is_biological":true,"suspect_batch_number":"LOT-BIO-2026-01","reaction_term":"Choc anaphylactique","meddra_version":"27.1","meddra_pt_code":"10002198","is_serious":true,"serious_hospitalization":true,"oms_umc_score":"Probable","french_method_score":"I4/C2S2","narrative_chronological":"Apparition 20 min après perfusion."}`
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/icsr", bytes.NewBufferString(okICSR)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST icsr = %d (%s)", w.Code, w.Body.String())
	}
	var createdICSR struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdICSR)
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM pv_icsr_cases WHERE id = $1`, createdICSR.ID)
	}()

	// 4. Export XML ICH E2B(R3) valide
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/icsr/"+createdICSR.ID+"/e2b-xml", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET e2b-xml = %d (%s)", w.Code, w.Body.String())
	}
	xmlStr := w.Body.String()
	var parsedXML any
	if err := xml.Unmarshal([]byte(xmlStr), &parsedXML); err != nil {
		t.Fatalf("generated ICH E2B(R3) XML is invalid: %v", err)
	}
	for _, needle := range []string{"MCCI_IN200100UV01", "LOT-BIO-2026-01", "10002198", "DZ-PAT-009"} {
		if !strings.Contains(xmlStr, needle) {
			t.Errorf("E2B(R3) XML missing %q", needle)
		}
	}

	// 5. Soumission CNPM puis annulation motivée
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/icsr/"+createdICSR.ID+"/submit", bytes.NewBufferString(`{"cnpm_ack_ref":"CNPM-2026-991"}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("POST submit = %d (%s)", w.Code, w.Body.String())
	}

	// 6. Déclaration trimestrielle « Évènements Zéro » (ES-PV-02)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/zero-reports", bytes.NewBufferString(`{"report_year":2026,"report_quarter":4,"reconciliation_notes":"Réconciliation T4 2026 complète"}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST zero-reports = %d (%s)", w.Code, w.Body.String())
	}
	var zr struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &zr)
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM pv_zero_reports WHERE id = $1`, zr.ID)
	}()

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/zero-reports/"+zr.ID+"/print", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ES-PV-02") {
		t.Fatalf("GET zero-reports/print = %d", w.Code)
	}

	// 7. Dashboard PV
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/dashboard", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "BPPV v2.0") {
		t.Fatalf("GET pv/dashboard = %d (%s)", w.Code, w.Body.String())
	}
}

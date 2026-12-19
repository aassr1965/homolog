package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestEQMSAPI_FullWorkflow_SoD_VOE_VariationsBridge(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}

	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non disponible, test ignoré : %v", err)
		return
	}
	defer db.Close()

	// Applique la migration 074 si les tables eQMS n'existent pas encore
	var eqmsExists bool
	_ = db.Pool.QueryRow(ctx, `SELECT to_regclass('public.eqms_deviations') IS NOT NULL`).Scan(&eqmsExists)
	if !eqmsExists {
		if err := db.RunMigrations(ctx); err != nil {
			t.Fatalf("échec RunMigrations: %v", err)
		}
	}

	testOrgID := uuid.New()
	aqUserID := uuid.New()
	dtUserID := uuid.New()
	medID := uuid.New()
	orgSlug := "lab-eqms-" + testOrgID.String()[:8]

	defer func() {
		_, _ = db.Pool.Exec(ctx, `
			DELETE FROM pv_icsr_cases WHERE organization_id = $1;
			DELETE FROM eqms_training_records WHERE organization_id = $1;
			DELETE FROM eqms_complaints WHERE organization_id = $1;
			DELETE FROM eqms_audit_findings WHERE organization_id = $1;
			DELETE FROM eqms_audits WHERE organization_id = $1;
			DELETE FROM eqms_change_controls WHERE organization_id = $1;
			DELETE FROM eqms_capa_actions WHERE organization_id = $1;
			DELETE FROM eqms_capas WHERE organization_id = $1;
			DELETE FROM eqms_deviations WHERE organization_id = $1;
			DELETE FROM anpp_variation_requests WHERE organization_id = $1;
			DELETE FROM medicines WHERE organization_id = $1;
			DELETE FROM users WHERE organization_id = $1;
			DELETE FROM organizations WHERE id = $1;
		`, testOrgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name)
		VALUES ($1, $2, 'Labo Test eQMS BPF', 'MIPH-EQMS-2026', 'Dr. Karim Benali')
	`, testOrgID, orgSlug)
	if err != nil {
		t.Fatalf("échec org: %v", err)
	}

	dtPassHash, err := auth.HashPassword("Sanad2026!Eqms", nil)
	if err != nil {
		t.Fatalf("échec HashPassword: %v", err)
	}
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
		  ($1, $2, $3, 'hash', 'Sonia', 'AQ', $4, TRUE),
		  ($5, $2, $6, $7, 'Karim', 'DT', $8, TRUE)
	`, aqUserID, testOrgID, "aq."+orgSlug+"@pharma.dz", string(domain.RoleContributeurQualiteBPF),
		dtUserID, "dt."+orgSlug+"@pharma.dz", dtPassHash, string(domain.RoleDirecteurTechnique))
	if err != nil {
		t.Fatalf("échec users: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO medicines (id, organization_id, brand_name_fr, dci_fr, dosage_fr, pharmaceutical_form_fr, administration_route_fr, origin_type)
		VALUES ($1, $2, 'AMOXICILLINE SANAD 500mg', 'Amoxicilline', '500 mg', 'Gélule', 'Orale', 'generique_local')
	`, medID, testOrgID)
	if err != nil {
		t.Fatalf("échec medicine: %v", err)
	}

	auditSvc := audit.NewService(db.Pool)
	varRepo := repository.NewVariationRepository(db.Pool)
	handler := NewEQMSHandler(db.Pool, auditSvc, varRepo)

	// Helper pour construire un routeur avec l'utilisateur souhaité
	buildRouter := func(user *auth.SessionUser) http.Handler {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				ctxWithUser := context.WithValue(req.Context(), UserContextKey, user)
				next.ServeHTTP(w, req.WithContext(ctxWithUser))
			})
		})
		r.Get("/api/v1/eqms/overview", handler.GetOverview)
		r.Get("/api/v1/eqms/deviations", handler.ListDeviations)
		r.Post("/api/v1/eqms/deviations", handler.CreateDeviation)
		r.Put("/api/v1/eqms/deviations/{id}/investigation", handler.UpdateDeviationInvestigation)
		r.Put("/api/v1/eqms/deviations/{id}/ged-document", handler.AttachGEDToDeviation)
		r.Post("/api/v1/eqms/deviations/{id}/open-capa", handler.OpenCAPAFromDeviation)
		r.Post("/api/v1/eqms/deviations/{id}/open-change-control", handler.OpenChangeControlFromDeviation)
		r.Post("/api/v1/eqms/deviations/{id}/close", handler.CloseDeviation)
		r.Get("/api/v1/eqms/deviations/{id}/report", handler.RenderDeviationReportHTML)
		r.Post("/api/v1/eqms/capas", handler.CreateCAPA)
		r.Post("/api/v1/eqms/capas/{id}/actions", handler.AddCAPAAction)
		r.Put("/api/v1/eqms/capas/{id}/verify-voe", handler.VerifyCAPAVOE)
		r.Post("/api/v1/eqms/capas/{id}/close", handler.CloseCAPA)
		r.Get("/api/v1/eqms/capas/{id}/report", handler.RenderCAPAReportHTML)
		r.Post("/api/v1/eqms/change-controls", handler.CreateChangeControl)
		r.Put("/api/v1/eqms/change-controls/{id}/review", handler.ReviewChangeControl)
		r.Post("/api/v1/eqms/change-controls/{id}/spawn-variation", handler.SpawnVariationFromChangeControl)
		r.Put("/api/v1/eqms/change-controls/{id}/anpp-approval", handler.RecordANPPApproval)
		r.Post("/api/v1/eqms/change-controls/{id}/close", handler.CloseChangeControl)
		r.Get("/api/v1/eqms/change-controls/{id}/report", handler.RenderChangeControlReportHTML)
		r.Post("/api/v1/eqms/audits", handler.CreateAudit)
		r.Post("/api/v1/eqms/audits/{id}/findings", handler.AddAuditFinding)
		r.Post("/api/v1/eqms/audits/{id}/findings/{findingId}/open-capa", handler.OpenCAPAFromFinding)
		r.Post("/api/v1/eqms/audits/{id}/close", handler.CloseAudit)
		r.Get("/api/v1/eqms/audits/{id}/report", handler.RenderAuditReportHTML)
		r.Post("/api/v1/eqms/complaints", handler.CreateComplaint)
		r.Post("/api/v1/eqms/complaints/{id}/escalate", handler.EscalateComplaint)
		r.Get("/api/v1/eqms/trainings", handler.ListTrainings)
		r.Get("/api/v1/eqms/trainings/matrix-report", handler.RenderTrainingMatrixReportHTML)
		r.Post("/api/v1/eqms/trainings/assign-sop", handler.AssignSOPTraining)
		r.Post("/api/v1/eqms/trainings/{id}/attest", handler.AttestTraining)
		return r
	}

	aqUser := &auth.SessionUser{UserID: aqUserID, OrganizationID: testOrgID, Email: "aq@pharma.dz", Role: string(domain.RoleContributeurQualiteBPF)}
	dtUser := &auth.SessionUser{UserID: dtUserID, OrganizationID: testOrgID, Email: "dt@pharma.dz", Role: string(domain.RoleDirecteurTechnique)}
	rAQ := buildRouter(aqUser)
	rDT := buildRouter(dtUser)

	// 1. Déviation : création AQ -> auto-clôture AQ bloquée (403 SoD) -> clôture DT (200 + SHA-256)
	devPayload := []byte(`{"title":"Excursion +10°C Zone Froid","category":"chaine_froid","severity":"critique","batch_number":"LOT-26-01","quarantine_applied":true}`)
	rec := httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations", bytes.NewReader(devPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateDeviation attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var dev domain.EQMSDeviation
	_ = json.Unmarshal(rec.Body.Bytes(), &dev)

	// SoD check : AQ ne peut pas s'auto-clôturer
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations/"+dev.ID.String()+"/close", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("SoD auto-clôture déviation attendu 403, obtenu %d", rec.Code)
	}

	// Passerelles 1-clic Déviation -> CAPA & Change Control
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations/"+dev.ID.String()+"/open-capa", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("OpenCAPAFromDeviation attendu 201, obtenu %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations/"+dev.ID.String()+"/open-change-control", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("OpenChangeControlFromDeviation attendu 201, obtenu %d", rec.Code)
	}

	// 21 CFR Part 11 : clôture DT sans mot de passe bloquée (401)
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations/"+dev.ID.String()+"/close", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Clôture DT sans mot de passe attendu 401 (21 CFR Part 11), obtenu %d", rec.Code)
	}

	// Clôture indépendante par DT avec re-authentification 21 CFR Part 11
	dtSignBody := `{"password":"Sanad2026!Eqms","declaration":"Conforme BPF 21 CFR Part 11"}`
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/deviations/"+dev.ID.String()+"/close", bytes.NewReader([]byte(dtSignBody))))
	if rec.Code != http.StatusOK {
		t.Fatalf("Clôture DT déviation attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 2. CAPA : création AQ -> clôture sans VOE bloquée (422) -> VOE validée -> clôture DT (200)
	capaPayload := []byte(`{"title":"Sécurisation sonde HVAC","capa_type":"corrective","source_type":"deviation","voe_period_days":90}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/capas", bytes.NewReader(capaPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateCAPA attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var capa domain.EQMSCAPA
	_ = json.Unmarshal(rec.Body.Bytes(), &capa)

	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/capas/"+capa.ID.String()+"/close", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Clôture CAPA sans VOE attendu 422, obtenu %d", rec.Code)
	}

	voePayload := []byte(`{"voe_result":"Zéro récurrence sur 3 lots","voe_evidence":"Rapport CQ #44","passed":true}`)
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/eqms/capas/"+capa.ID.String()+"/verify-voe", bytes.NewReader(voePayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("VerifyCAPAVOE attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/capas/"+capa.ID.String()+"/close", bytes.NewReader([]byte(dtSignBody))))
	if rec.Code != http.StatusOK {
		t.Fatalf("CloseCAPA après VOE attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Change Control + Passerelle 1-Clic vers Sanad Variations (Mmod) + Verrou approbation ANPP
	ccPayload := map[string]any{
		"title":                    "Changement site synthèse API Amoxicilline",
		"change_domain":            "fournisseur",
		"ich_q9_risk_score":        "eleve",
		"regulatory_impact":        true,
		"target_medicine_id":       medID.String(),
		"variation_classification": "Mmod",
		"current_state":            "Site API A (Espagne)",
		"proposed_state":           "Site API B (Italie, CEP EDQM)",
		"justification":            "Sécurisation approvisionnement API",
	}
	ccBytes, _ := json.Marshal(ccPayload)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/change-controls", bytes.NewReader(ccBytes)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateChangeControl attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var cc domain.EQMSChangeControl
	_ = json.Unmarshal(rec.Body.Bytes(), &cc)

	// Génération Variation ANPP en 1 clic
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/change-controls/"+cc.ID.String()+"/spawn-variation", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("SpawnVariationFromChangeControl attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// Clôture bloquée avant approbation ANPP (422)
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/change-controls/"+cc.ID.String()+"/close", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Clôture CC Mmod sans approbation ANPP attendu 422, obtenu %d", rec.Code)
	}

	// Enregistrement approbation ANPP puis clôture DT (200)
	anppPayload := []byte(`{"anpp_approved":true,"anpp_approval_ref":"AVENANT-ANPP-2026-889"}`)
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/eqms/change-controls/"+cc.ID.String()+"/anpp-approval", bytes.NewReader(anppPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("RecordANPPApproval attendu 200, obtenu %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/change-controls/"+cc.ID.String()+"/close", bytes.NewReader([]byte(dtSignBody))))
	if rec.Code != http.StatusOK {
		t.Fatalf("CloseChangeControl après approbation ANPP attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// Vérification des 5 Rapports BPF imprimables (dont EI-CHG-01)
	for _, repURL := range []string{
		"/api/v1/eqms/deviations/" + dev.ID.String() + "/report",
		"/api/v1/eqms/capas/" + capa.ID.String() + "/report",
		"/api/v1/eqms/change-controls/" + cc.ID.String() + "/report",
		"/api/v1/eqms/trainings/matrix-report",
	} {
		rec = httptest.NewRecorder()
		rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, repURL, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SANAD PHARMA") {
			t.Fatalf("Rapport %s attendu 200 HTML, obtenu %d", repURL, rec.Code)
		}
	}

	// 4. Audit -> Constat -> CAPA 1-Clic
	audPayload := []byte(`{"title":"Audit Interne BPF Production","audit_type":"interne_bpf","lead_auditor":"Dr. Sonia AQ"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/audits", bytes.NewReader(audPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateAudit attendu 201, obtenu %d", rec.Code)
	}
	var aud domain.EQMSAudit
	_ = json.Unmarshal(rec.Body.Bytes(), &aud)

	findPayload := []byte(`{"severity":"majeure","reference_clause":"BPF 3.41","description":"Étalonnage balance expiré"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/audits/"+aud.ID.String()+"/findings", bytes.NewReader(findPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("AddAuditFinding attendu 201, obtenu %d", rec.Code)
	}
	var finding domain.EQMSAuditFinding
	_ = json.Unmarshal(rec.Body.Bytes(), &finding)

	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/audits/"+aud.ID.String()+"/findings/"+finding.ID.String()+"/open-capa", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("OpenCAPAFromFinding attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	rDT.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/audits/"+aud.ID.String()+"/close", bytes.NewReader([]byte(`{"overall_conclusion":"conforme_avec_reserves"}`))))
	if rec.Code != http.StatusOK {
		t.Fatalf("CloseAudit attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Réclamation -> Escalade Déviation
	compPayload := []byte(`{"source_channel":"officine","reporter_name":"Pharmacie El Amal","batch_number":"LOT-26-01","severity":"majeure","description":"Blister percé"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/complaints", bytes.NewReader(compPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateComplaint attendu 201, obtenu %d", rec.Code)
	}
	var comp domain.EQMSComplaint
	_ = json.Unmarshal(rec.Body.Bytes(), &comp)

	escPayload := []byte(`{"escalation_type":"deviation"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/complaints/"+comp.ID.String()+"/escalate", bytes.NewReader(escPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("EscalateComplaint attendu 200, obtenu %d", rec.Code)
	}

	// 5bis. Réclamation -> Escalade Pharmacovigilance crée bien un cas ICSR dans pv_icsr_cases
	compPVPayload, _ := json.Marshal(map[string]any{
		"source_channel": "officine",
		"reporter_name":  "Pharmacie Centrale",
		"medicine_id":    medID.String(),
		"batch_number":   "LOT-26-PV",
		"severity":       "critique",
		"description":    "Réaction allergique cutanée sévère",
	})
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/complaints", bytes.NewReader(compPVPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateComplaint PV attendu 201, obtenu %d", rec.Code)
	}
	var compPV domain.EQMSComplaint
	_ = json.Unmarshal(rec.Body.Bytes(), &compPV)

	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/complaints/"+compPV.ID.String()+"/escalate", bytes.NewReader([]byte(`{"escalation_type":"pharmacovigilance"}`))))
	if rec.Code != http.StatusOK {
		t.Fatalf("EscalateComplaint PV attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var pvCount int
	_ = db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM pv_icsr_cases WHERE organization_id = $1 AND worldwide_case_id = $2`, testOrgID, "DZ-EQMS-"+compPV.ComplaintCode).Scan(&pvCount)
	if pvCount != 1 {
		t.Fatalf("attendu 1 cas ICSR créé dans pv_icsr_cases, obtenu %d", pvCount)
	}

	// 6. Formations SOP : assignation + attestation personnelle 21 CFR Part 11
	trPayload := []byte(`{"document_code":"SOP-AQ-001","document_title":"Maîtrise des Déviations BPF","document_version":"v2.0","department":"AQ"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/trainings/assign-sop", bytes.NewReader(trPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("AssignSOPTraining attendu 201, obtenu %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/eqms/trainings", nil))
	var trList struct {
		Trainings []domain.EQMSTrainingRecord `json:"trainings"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &trList)
	if len(trList.Trainings) < 2 {
		t.Fatalf("attendu au moins 2 tâches formation SOP, obtenu %d", len(trList.Trainings))
	}

	var aqTaskID, dtTaskID uuid.UUID
	for _, tr := range trList.Trainings {
		if tr.UserID == aqUserID {
			aqTaskID = tr.ID
		} else if tr.UserID == dtUserID {
			dtTaskID = tr.ID
		}
	}
	// AQ ne peut pas attester la tâche du DT (403)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/trainings/"+dtTaskID.String()+"/attest", bytes.NewReader([]byte(`{"quiz_score":100}`))))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Attestation pour autrui attendu 403, obtenu %d", rec.Code)
	}
	// AQ atteste sa propre tâche (200)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/trainings/"+aqTaskID.String()+"/attest", bytes.NewReader([]byte(`{"quiz_score":100}`))))
	if rec.Code != http.StatusOK {
		t.Fatalf("Attestation personnelle SOP attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Overview KPIs
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/eqms/overview", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GetOverview attendu 200, obtenu %d", rec.Code)
	}
	var ov domain.EQMSOverview
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.CCLinkedToVariations != 1 {
		t.Fatalf("attendu cc_linked_to_variations=1, obtenu %d", ov.CCLinkedToVariations)
	}

	// 8. Salle d'Inspection Virtuelle + Pack 1-Clic ZIP avec Sanad eQMS & Anonymisation Loi 25-11
	inspUserID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Inspecteur', 'ANPP', $4, TRUE)
	`, inspUserID, testOrgID, "insp."+orgSlug+"@anpp.dz", string(domain.RoleAuditeurInspecteur))
	if err != nil {
		t.Fatalf("échec création inspecteur: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM inspection_room_sessions WHERE organization_id = $1`, testOrgID)
	}()

	// Réclamation patient contenant un nom nominatif qui DOIT être anonymisé dans la Salle d'Inspection
	patCompPayload := []byte(`{"source_channel":"patient","reporter_name":"Ahmed Benali","severity":"mineure","description":"Boîte abîmée"}`)
	rec = httptest.NewRecorder()
	rAQ.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/eqms/complaints", bytes.NewReader(patCompPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateComplaint patient attendu 201, obtenu %d", rec.Code)
	}

	inspRepo := repository.NewInspectionRoomRepository(db.Pool)
	inspHandler := NewInspectionRoomHandler(inspRepo, auditSvc)
	irRouter := chi.NewRouter()
	irRouter.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, dtUser)))
		})
	})
	irRouter.Post("/api/v1/inspection-room/sessions", inspHandler.CreateSession)
	irRouter.Get("/api/v1/inspection-room/sessions/{id}/workspace", inspHandler.GetWorkspace)
	irRouter.Get("/api/v1/inspection-room/sessions/{id}/export-pack", inspHandler.ExportInspectionPack)

	sessPayload, _ := json.Marshal(map[string]any{
		"title":             "Inspection ANPP + eQMS",
		"inspector_user_id": inspUserID.String(),
		"include_eqms":      true,
		"duration_hours":    48,
	})
	rec = httptest.NewRecorder()
	irRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/inspection-room/sessions", bytes.NewReader(sessPayload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateSession inspection attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var sess domain.InspectionRoomSession
	_ = json.Unmarshal(rec.Body.Bytes(), &sess)
	if !sess.IncludeEQMS {
		t.Fatalf("attendu session.include_eqms=true, body=%s", rec.Body.String())
	}

	// Workspace : vérifie la présence d'eQMS et l'anonymisation Loi 25-11 du patient
	rec = httptest.NewRecorder()
	irRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/workspace", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GetWorkspace attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Ahmed Benali") {
		t.Fatalf("FUITE LOI 25-11 : le nom du patient 'Ahmed Benali' ne doit jamais apparaître dans la Salle d'Inspection")
	}
	if !strings.Contains(rec.Body.String(), "[ANONYMISÉ — LOI 25-11]") {
		t.Fatalf("attendu le marqueur d'anonymisation '[ANONYMISÉ — LOI 25-11]' dans le workspace inspection")
	}

	// Export Pack 1-Clic ZIP : vérifie l'inclusion de 08_SANAD_EQMS_QUALITE.json
	rec = httptest.NewRecorder()
	irRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/export-pack", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("ExportInspectionPack attendu 200, obtenu %d", rec.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("ZIP invalide: %v", err)
	}
	foundEQMSJSON := false
	for _, f := range zr.File {
		if f.Name == "08_SANAD_EQMS_QUALITE.json" {
			foundEQMSJSON = true
			break
		}
	}
	if !foundEQMSJSON {
		t.Fatalf("fichier 08_SANAD_EQMS_QUALITE.json manquant dans le Pack d'Inspection 1-Clic ZIP")
	}
}

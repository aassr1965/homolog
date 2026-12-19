package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestDMQMSAPI_ISO13485Workflow(t *testing.T) {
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

	testOrgID := uuid.New()
	dtUserID := uuid.New()
	deviceID := uuid.New()
	orgSlug := "lab-iso13485-" + testOrgID.String()[:8]

	defer func() {
		_, _ = db.Pool.Exec(ctx, `
			DELETE FROM dm_nc_capas WHERE organization_id = $1;
			DELETE FROM dm_complaints WHERE organization_id = $1;
			DELETE FROM dm_materiovigilance_incidents WHERE organization_id = $1;
			DELETE FROM dm_medical_device_files WHERE organization_id = $1;
			DELETE FROM medical_devices WHERE organization_id = $1;
			DELETE FROM products WHERE organization_id = $1;
			DELETE FROM users WHERE organization_id = $1;
			DELETE FROM organizations WHERE id = $1;
		`, testOrgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name)
		VALUES ($1, $2, 'Labo Test ISO 13485', 'MIPH-ISO-2026', 'Dr. Amel Ziani')
	`, testOrgID, orgSlug)
	if err != nil {
		t.Fatalf("échec org: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Amel', 'Ziani', $4, TRUE)
	`, dtUserID, testOrgID, "dt."+orgSlug+"@pharma.dz", string(domain.RoleDirecteurTechnique))
	if err != nil {
		t.Fatalf("échec user: %v", err)
	}

	prodID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO products (id, organization_id, product_type, brand_name_fr, manufacturer_name, dm_class, is_sterile, created_at, updated_at)
		VALUES ($1, $2, 'dispositif_medical', 'Cathéter Stérile ISO Test', 'B. Braun Melsungen AG', 'IIa', TRUE, NOW(), NOW())
	`, prodID, testOrgID)
	if err != nil {
		t.Fatalf("échec product: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO medical_devices (id, organization_id, product_id, commercial_name_fr, manufacturer_reference, dm_class, origin_type)
		VALUES ($1, $2, $3, 'Cathéter Stérile ISO Test', 'REF-CAT-18G', 'IIa', 'importe')
	`, deviceID, testOrgID, prodID)
	if err != nil {
		t.Fatalf("échec device: %v", err)
	}

	auditSvc := audit.NewService(db.Pool)
	repo := repository.NewDMQMSRepository(db.Pool)
	handler := NewDMQMSHandler(repo, auditSvc)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			u := &auth.SessionUser{
				UserID:         dtUserID,
				OrganizationID: testOrgID,
				Email:          "dt." + orgSlug + "@pharma.dz",
				Role:           string(domain.RoleDirecteurTechnique),
			}
			ctxWithUser := context.WithValue(req.Context(), UserContextKey, u)
			next.ServeHTTP(w, req.WithContext(ctxWithUser))
		})
	})

	r.Get("/api/v1/dm/qms/overview", handler.GetOverview)
	r.Post("/api/v1/dm/qms/mdf", handler.CreateMDF)
	r.Post("/api/v1/dm/qms/mdf/{id}/seal", handler.SealMDF)
	r.Post("/api/v1/dm/qms/materiovigilance", handler.CreateMVIncident)
	r.Get("/api/v1/dm/qms/materiovigilance/{id}/report", handler.RenderMVNotificationHTML)
	r.Post("/api/v1/dm/qms/materiovigilance/{id}/notify", handler.NotifyMVIncident)
	r.Post("/api/v1/dm/qms/complaints", handler.CreateComplaint)
	r.Post("/api/v1/dm/qms/complaints/{id}/escalate-vigilance", handler.EscalateComplaintToMV)
	r.Post("/api/v1/dm/qms/capas", handler.CreateNCCAPA)
	r.Put("/api/v1/dm/qms/capas/{id}/verify-voe", handler.VerifyCAPAVOE)
	r.Post("/api/v1/dm/qms/capas/{id}/close", handler.CloseNCCAPA)

	// 1. Créer et sceller un MDF (Clause 4.2.3)
	mdfBody, _ := json.Marshal(map[string]any{
		"medical_device_id": deviceID,
		"mdf_code":          "MDF-TEST-001",
		"version":           "v1.0",
		"intended_use":      "Perfusions IV courte durée",
		"dhf_reference":     "DHF-TEST-01",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/mdf", bytes.NewReader(mdfBody))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateMDF attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var mdf domain.DMMedicalDeviceFile
	_ = json.Unmarshal(rec.Body.Bytes(), &mdf)

	sigPwd := ensureTestSignaturePassword(t, db.Pool, dtUserID)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/mdf/"+mdf.ID.String()+"/seal", nil)
	req.Header.Set("X-Signature-Password", sigPwd)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("SealMDF attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Créer une réclamation DM et l'escalader en Matériovigilance 48h (Clauses 8.2.2 -> 8.2.3)
	compBody, _ := json.Marshal(map[string]any{
		"medical_device_id": deviceID,
		"lot_number":        "LOT-2611-X",
		"complainant_type":  "hopital_pch",
		"complainant_name":  "CHU Ben Badis Constantine",
		"description":       "Fuite sur raccord Luer-Lock lors de la pose",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/complaints", bytes.NewReader(compBody))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateComplaint attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var comp domain.DMComplaint
	_ = json.Unmarshal(rec.Body.Bytes(), &comp)

	escBody, _ := json.Marshal(map[string]any{
		"severity":        domain.MVSeverityMenaceGrave48h,
		"patient_outcome": "Aucun dommage patient",
		"fsca_required":   true,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/complaints/"+comp.ID.String()+"/escalate-vigilance", bytes.NewReader(escBody))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("EscalateComplaintToMV attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var inc domain.DMMateriovigilanceIncident
	_ = json.Unmarshal(rec.Body.Bytes(), &inc)
	if inc.SLAUrgency != "CRITIQUE_48H" {
		t.Fatalf("attendu SLAUrgency CRITIQUE_48H, obtenu %s", inc.SLAUrgency)
	}

	// Vérifier le formulaire HTML officiel ANPP / CNPM
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dm/qms/materiovigilance/"+inc.ID.String()+"/report", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Notification d'Incident de Matériovigilance") {
		t.Fatalf("RenderMVNotificationHTML échec (%d)", rec.Code)
	}

	// 3. Créer une CAPA DM, vérifier le blocage VOE (422), puis valider VOE et clôturer (Clause 8.5.2)
	capaBody, _ := json.Marshal(map[string]any{
		"medical_device_id":   deviceID,
		"source_type":         "materiovigilance",
		"source_reference":    inc.IncidentCode,
		"lot_number":          "LOT-2611-X",
		"nc_description":      "Défaut étanchéité embase",
		"quarantine_decision": "quarantaine",
		"action_plan":         "Recalibrage moule + contrôle 100%",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/capas", bytes.NewReader(capaBody))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateNCCAPA attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var capa domain.DMNonConformityCAPA
	_ = json.Unmarshal(rec.Body.Bytes(), &capa)

	// Tentative de clôture sans VOE -> doit retourner 422 Unprocessable Entity
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/capas/"+capa.ID.String()+"/close", nil)
	req.Header.Set("X-Signature-Password", sigPwd)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Clôture CAPA sans VOE devait être bloquée (422), obtenu %d", rec.Code)
	}

	// Validation VOE comme efficace
	voeBody, _ := json.Marshal(map[string]any{
		"voe_result": domain.VOEResultEfficace,
		"voe_notes":  "0 fuite détectée sur les 3 lots suivants.",
	})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/dm/qms/capas/"+capa.ID.String()+"/verify-voe", bytes.NewReader(voeBody))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("VerifyCAPAVOE attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// Clôture définitive -> 200 OK
	req = httptest.NewRequest(http.MethodPost, "/api/v1/dm/qms/capas/"+capa.ID.String()+"/close", nil)
	req.Header.Set("X-Signature-Password", sigPwd)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("CloseNCCAPA après VOE attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
}

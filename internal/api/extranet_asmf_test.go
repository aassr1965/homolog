package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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
	"homolog/internal/repository"
	"homolog/internal/storage"
)

func TestComputeQTAAlertAndASMFSectionValidation(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		expiresAt time.Time
		status    string
		wantAlert domain.QTAAlertLevel
	}{
		{"ok_180d", now.AddDate(0, 0, 180), "actif", domain.QTAAlertOK},
		{"warning_j90", now.AddDate(0, 0, 60), "actif", domain.QTAAlertWarning90D},
		{"critical_j30", now.AddDate(0, 0, 15), "actif", domain.QTAAlertCritical30D},
		{"expired", now.AddDate(0, 0, -5), "actif", domain.QTAAlertExpired},
		{"terminated_future", now.AddDate(0, 0, 10), "resilie", domain.QTAAlertOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, got := domain.ComputeQTAAlert(tc.expiresAt, tc.status, now)
			if got != tc.wantAlert {
				t.Fatalf("ComputeQTAAlert(%s) = %s, want %s", tc.name, got, tc.wantAlert)
			}
		})
	}

	if !domain.IsValidASMFSectionCode("3.2.S") || !domain.IsValidASMFSectionCode("3.2.S.2.2") {
		t.Fatalf("expected valid 3.2.S section codes")
	}
	if domain.IsValidASMFSectionCode("3.2.P.3") || domain.IsValidASMFSectionCode("1.A.1") {
		t.Fatalf("expected non-3.2.S section codes to be rejected")
	}
}

func TestExtranetASMFAndQTAIntegration(t *testing.T) {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL test non disponible (%v)", err)
	}
	defer db.Close()

	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations échoué: %v", err)
	}

	// Organisation et utilisateurs isolés pour le test
	orgID := uuid.New()
	otherOrgID := uuid.New()
	slug := "test-extranet-" + orgID.String()[:8]
	otherSlug := "test-extranet-other-" + otherOrgID.String()[:8]

	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, slug, legal_name) VALUES ($1, $2, 'Labo Test Extranet'), ($3, $4, 'Autre Labo')`,
		orgID, slug, otherOrgID, otherSlug)
	if err != nil {
		t.Fatalf("création organisations test échouée: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM organizations WHERE id IN ($1, $2)`, orgID, otherOrgID)
	}()

	pdtID := uuid.New()
	apiPartnerID := uuid.New()
	inspectorID := uuid.New()
	consultantID := uuid.New()

	insertUser := func(id uuid.UUID, email, fn, ln, role string) {
		_, uErr := db.Pool.Exec(ctx, `
			INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
			VALUES ($1, $2, $3, 'hash_test', $4, $5, $6, true)
		`, id, orgID, email, fn, ln, role)
		if uErr != nil {
			t.Fatalf("insertion user %s échouée: %v", email, uErr)
		}
	}
	insertUser(pdtID, "pdt-"+slug+"@test.dz", "Yacine", "PDT", string(domain.RoleDirecteurTechnique))
	insertUser(apiPartnerID, "api-"+slug+"@supplier.dz", "Aurobindo", "API", string(domain.RolePartenaireFournisseurAPI))
	insertUser(inspectorID, "anpp-"+slug+"@anpp.dz", "Inspecteur", "ANPP", string(domain.RoleAuditeurInspecteur))
	insertUser(consultantID, "cro-"+slug+"@cro.dz", "Consultant", "CRO", string(domain.RoleConsultantExterne))

	dossierID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO dossiers (id, organization_id, product_type, dossier_code, procedure_code, procedure_type, internal_reference, status)
		VALUES ($1, $2, 'medicament', $3, 'NI', 'enregistrement_initial', $3, 'en_preparation')
	`, dossierID, orgID, "DOS-EXT-"+dossierID.String()[:6])
	if err != nil {
		t.Fatalf("insertion dossier test échouée: %v", err)
	}

	tmpDir := t.TempDir()
	casStore, err := storage.NewLocalCASStorage(tmpDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage échoué: %v", err)
	}

	extRepo := repository.NewExtranetRepository(db.Pool)
	auditSvc := audit.NewService(db.Pool)
	handler := NewExtranetHandler(extRepo, casStore, auditSvc)

	withUser := func(req *http.Request, uid uuid.UUID, oID uuid.UUID, role string) *http.Request {
		su := &auth.SessionUser{
			UserID:           uid,
			OrganizationID:   oID,
			Email:            role + "@test.dz",
			FirstName:        "Test",
			LastName:         role,
			Role:             role,
			OrganizationName: "Labo Test Extranet",
		}
		return req.WithContext(context.WithValue(req.Context(), UserContextKey, su))
	}

	router := chi.NewRouter()
	router.Get("/api/v1/extranet/external-users", handler.ListExternalUsers)
	router.Get("/api/v1/dossiers/{id}/external-access", handler.ListDossierExternalAccess)
	router.Post("/api/v1/dossiers/{id}/external-access", handler.GrantDossierExternalAccess)
	router.Delete("/api/v1/dossiers/{id}/external-access/{assignmentId}", handler.RevokeDossierExternalAccess)
	router.Get("/api/v1/extranet/asmf/deposits", handler.ListASMFDeposits)
	router.Post("/api/v1/extranet/asmf/deposits", handler.UploadASMFDeposit)
	router.Get("/api/v1/extranet/asmf/deposits/{id}/download", handler.DownloadASMFDeposit)
	router.Get("/api/v1/extranet/asmf/deposits/{id}/receipt", handler.GetASMFReceipt)
	router.Get("/api/v1/qta", handler.ListQTAs)
	router.Post("/api/v1/qta", handler.CreateQTA)
	router.Put("/api/v1/qta/{id}", handler.UpdateQTA)
	router.Delete("/api/v1/qta/{id}", handler.DeleteQTA)

	// 1. Affectation fournisseur API sur le dossier par le PDT
	expFuture := time.Now().UTC().AddDate(0, 3, 0).Format("2006-01-02")
	grantBody := `{"user_id":"` + apiPartnerID.String() + `","access_scope":"api_holder_asmf","expires_at":"` + expFuture + `","notes":"NDA ASMF 2026"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/dossiers/"+dossierID.String()+"/external-access", strings.NewReader(grantBody))
	req = withUser(req, pdtID, orgID, string(domain.RoleDirecteurTechnique))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("GrantDossierExternalAccess HTTP %d, body=%s", rec.Code, rec.Body.String())
	}
	var granted domain.ExternalAccessAssignment
	if err := json.Unmarshal(rec.Body.Bytes(), &granted); err != nil {
		t.Fatalf("décodage granted échoué: %v", err)
	}

	// 2. Dépôt Boîte Noire ASMF 3.2.S par le partenaire API
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("dossier_id", dossierID.String())
	_ = mw.WriteField("substance_name", "Amoxicilline Trihydratée")
	_ = mw.WriteField("asmf_reference", "ASMF-EU-2026-0099")
	_ = mw.WriteField("section_code", "3.2.S.2.2")
	_ = mw.WriteField("version_label", "v1.0")
	_ = mw.WriteField("supplier_name", "Aurobindo Pharma")
	fw, _ := mw.CreateFormFile("file", "ASMF_3_2_S_Restricted.pdf")
	_, _ = fw.Write(pdfBytes)
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/extranet/asmf/deposits", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq = withUser(upReq, apiPartnerID, orgID, string(domain.RolePartenaireFournisseurAPI))
	upRec := httptest.NewRecorder()
	router.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("UploadASMFDeposit HTTP %d, body=%s", upRec.Code, upRec.Body.String())
	}
	var deposit domain.ASMFRestrictedDeposit
	if err := json.Unmarshal(upRec.Body.Bytes(), &deposit); err != nil {
		t.Fatalf("décodage deposit échoué: %v", err)
	}
	if deposit.FileSHA256 == "" || deposit.SealHash == "" {
		t.Fatalf("file_sha256 ou seal_hash manquant")
	}

	// 3. Confidentialité Boîte Noire : le PDT du laboratoire est BLOQUÉ en téléchargement (HTTP 403)
	dlLabReq := httptest.NewRequest(http.MethodGet, "/api/v1/extranet/asmf/deposits/"+deposit.ID.String()+"/download", nil)
	dlLabReq = withUser(dlLabReq, pdtID, orgID, string(domain.RoleDirecteurTechnique))
	dlLabRec := httptest.NewRecorder()
	router.ServeHTTP(dlLabRec, dlLabReq)
	if dlLabRec.Code != http.StatusForbidden {
		t.Fatalf("Boîte Noire violée : le PDT a reçu HTTP %d au lieu de 403", dlLabRec.Code)
	}

	// 4. Le PDT peut toutefois consulter le Certificat d'intégrité SHA-256 (HTTP 200)
	rcptReq := httptest.NewRequest(http.MethodGet, "/api/v1/extranet/asmf/deposits/"+deposit.ID.String()+"/receipt?format=json", nil)
	rcptReq = withUser(rcptReq, pdtID, orgID, string(domain.RoleDirecteurTechnique))
	rcptRec := httptest.NewRecorder()
	router.ServeHTTP(rcptRec, rcptReq)
	if rcptRec.Code != http.StatusOK || !strings.Contains(rcptRec.Body.String(), deposit.FileSHA256) {
		t.Fatalf("Certificat ASMF inattendu: HTTP %d, body=%s", rcptRec.Code, rcptRec.Body.String())
	}

	// 5. L'évaluateur/inspecteur ANPP et le fournisseur déposant peuvent télécharger le fichier brut (HTTP 200)
	for _, tc := range []struct {
		uid  uuid.UUID
		role string
	}{
		{apiPartnerID, string(domain.RolePartenaireFournisseurAPI)},
		{inspectorID, string(domain.RoleAuditeurInspecteur)},
	} {
		dlReq := httptest.NewRequest(http.MethodGet, "/api/v1/extranet/asmf/deposits/"+deposit.ID.String()+"/download", nil)
		dlReq = withUser(dlReq, tc.uid, orgID, tc.role)
		dlRec := httptest.NewRecorder()
		router.ServeHTTP(dlRec, dlReq)
		if dlRec.Code != http.StatusOK || !bytes.Equal(dlRec.Body.Bytes(), pdfBytes) {
			t.Fatalf("DownloadASMFDeposit (%s) HTTP %d, len=%d", tc.role, dlRec.Code, dlRec.Body.Len())
		}
	}

	// 6. Révocation de l'accès externe -> le fournisseur API ne peut plus déposer (HTTP 403)
	revReq := httptest.NewRequest(http.MethodDelete, "/api/v1/dossiers/"+dossierID.String()+"/external-access/"+granted.ID.String(), nil)
	revReq = withUser(revReq, pdtID, orgID, string(domain.RoleDirecteurTechnique))
	revRec := httptest.NewRecorder()
	router.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("RevokeDossierExternalAccess HTTP %d", revRec.Code)
	}

	var mpBuf2 bytes.Buffer
	mw2 := multipart.NewWriter(&mpBuf2)
	_ = mw2.WriteField("dossier_id", dossierID.String())
	_ = mw2.WriteField("substance_name", "Amoxicilline")
	_ = mw2.WriteField("asmf_reference", "ASMF-REVOKED")
	fw2, _ := mw2.CreateFormFile("file", "revoked.pdf")
	_, _ = fw2.Write(pdfBytes)
	_ = mw2.Close()
	upRevReq := httptest.NewRequest(http.MethodPost, "/api/v1/extranet/asmf/deposits", &mpBuf2)
	upRevReq.Header.Set("Content-Type", mw2.FormDataContentType())
	upRevReq = withUser(upRevReq, apiPartnerID, orgID, string(domain.RolePartenaireFournisseurAPI))
	upRevRec := httptest.NewRecorder()
	router.ServeHTTP(upRevRec, upRevReq)
	if upRevRec.Code != http.StatusForbidden {
		t.Fatalf("Un fournisseur révoqué devait être bloqué en 403, reçu HTTP %d", upRevRec.Code)
	}

	// 7. CRUD Accords Techniques Qualité (QTA) + Alertes J-90/J-30/Expiré + Isolation Multi-Tenant
	expJ30 := time.Now().UTC().AddDate(0, 0, 20).Format("2006-01-02")
	qtaPayload := `{"qta_reference":"QTA-TEST-01","partner_name":"Aurobindo Pharma","partner_type":"api_supplier","partner_country":"Inde","substance_or_scope":"Amoxicilline","expires_at":"` + expJ30 + `"}`
	qtaReq := httptest.NewRequest(http.MethodPost, "/api/v1/qta", strings.NewReader(qtaPayload))
	qtaReq = withUser(qtaReq, pdtID, orgID, string(domain.RoleDirecteurTechnique))
	qtaRec := httptest.NewRecorder()
	router.ServeHTTP(qtaRec, qtaReq)
	if qtaRec.Code != http.StatusCreated {
		t.Fatalf("CreateQTA HTTP %d, body=%s", qtaRec.Code, qtaRec.Body.String())
	}
	var createdQTA domain.QualityTechnicalAgreement
	if err := json.Unmarshal(qtaRec.Body.Bytes(), &createdQTA); err != nil {
		t.Fatalf("décodage QTA échoué: %v", err)
	}
	if createdQTA.AlertLevel != domain.QTAAlertCritical30D {
		t.Fatalf("attendu alerte critical_30d, reçu %s", createdQTA.AlertLevel)
	}

	// Vérification isolation multi-tenant sur QTA
	delOtherReq := httptest.NewRequest(http.MethodDelete, "/api/v1/qta/"+createdQTA.ID.String(), nil)
	delOtherReq = withUser(delOtherReq, pdtID, otherOrgID, string(domain.RoleDirecteurTechnique))
	delOtherRec := httptest.NewRecorder()
	router.ServeHTTP(delOtherRec, delOtherReq)
	if delOtherRec.Code != http.StatusNotFound {
		t.Fatalf("Isolation multi-tenant QTA violée: HTTP %d au lieu de 404", delOtherRec.Code)
	}

	// Vérification blocage QTA pour consultant externe
	listExtReq := httptest.NewRequest(http.MethodGet, "/api/v1/qta", nil)
	listExtReq = withUser(listExtReq, consultantID, orgID, string(domain.RoleConsultantExterne))
	listExtRec := httptest.NewRecorder()
	router.ServeHTTP(listExtRec, listExtReq)
	if listExtRec.Code != http.StatusForbidden {
		t.Fatalf("Un consultant externe devait être bloqué sur QTA (403), reçu %d", listExtRec.Code)
	}
}

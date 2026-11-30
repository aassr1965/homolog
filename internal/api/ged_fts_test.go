package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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
	"homolog/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func buildTestDOCXForFTS(frenchText, arabicText string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>` + frenchText + `</w:t></w:r></w:p>
    <w:p><w:r><w:t>` + arabicText + `</w:t></w:r></w:p>
  </w:body>
</w:document>`))
	_ = zw.Close()
	return buf.Bytes()
}

func TestGEDFullTextSearch_BilingualAndRBAC(t *testing.T) {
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
	raUserID := uuid.New()
	orgSlug := "lab-fts-" + testOrgID.String()[:8]

	defer func() {
		_, _ = db.Pool.Exec(ctx, `
			DELETE FROM ged_versions WHERE document_id IN (SELECT id FROM ged_documents WHERE organization_id = $1);
			DELETE FROM ged_documents WHERE organization_id = $1;
			DELETE FROM users WHERE organization_id = $1;
			DELETE FROM organizations WHERE id = $1;
		`, testOrgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name)
		VALUES ($1, $2, 'Labo FTS Test', 'MIPH-FTS-2026', 'Dr. Karima T.')
	`, testOrgID, orgSlug)
	if err != nil {
		t.Fatalf("échec org: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Sarah', 'Benali', $4, TRUE)
	`, raUserID, testOrgID, "ra."+orgSlug+"@pharma.dz", string(domain.RoleResponsableAffairesReg))
	if err != nil {
		t.Fatalf("échec user: %v", err)
	}

	tempDir := t.TempDir()
	store, err := storage.NewLocalCASStorage(tempDir)
	if err != nil {
		t.Fatalf("échec CAS temp: %v", err)
	}

	gedRepo := repository.NewGEDRepository(db.Pool)
	auditSvc := audit.NewService(db.Pool)
	gedHandler := NewGEDHandler(gedRepo, store, auditSvc, db.Pool)

	r := chi.NewRouter()
	r.Group(func(protected chi.Router) {
		protected.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				role := req.Header.Get("X-Test-Role")
				perms := []string{string(domain.PermDocRead), string(domain.PermDocDraftMaker), string(domain.PermDossierCreate)}
				if role == "" {
					role = string(domain.RoleResponsableAffairesReg)
				} else if role == string(domain.RoleConsultantExterne) {
					perms = []string{string(domain.PermDossierView)}
				}
				u := &auth.SessionUser{
					UserID:         raUserID,
					OrganizationID: testOrgID,
					Email:          "ra." + orgSlug + "@pharma.dz",
					Role:           role,
					Permissions:    perms,
				}
				next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, u)))
			})
		})
		protected.With(RequireAnyPermission(auditSvc, domain.PermDocDraftMaker, domain.PermDossierCreate)).Post("/api/v1/ged/documents", gedHandler.CreateDocument)
		protected.With(RequirePermission(auditSvc, domain.PermDocRead)).Get("/api/v1/ged/search", gedHandler.SearchFullText)
	})

	// 1. Téléverser un document DOCX bilingue FR/AR
	docxBytes := buildTestDOCXForFTS(
		"Procédure de stérilisation par oxyde d'éthylène ISO 11135 pour cathéter.",
		"نشرة المريض: دواء أموكسيسيلين 500 ملغ — موانع الاستعمال",
	)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("taxonomy_path", "01_Affaires_Reglementaires/01_05_Notices_Articles_Conditionnement")
	_ = mw.WriteField("title_fr", "Notice Bilingue Cathéter & Amoxicilline")
	_ = mw.WriteField("title_ar", "نشرة مزدوجة اللغة")
	_ = mw.WriteField("document_code", "DOC-FTS-001")
	fw, _ := mw.CreateFormFile("file", "notice_bilingue.docx")
	_, _ = fw.Write(docxBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/ged/documents", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateDocument attendu 201, obtenu %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Recherche en Français avec lemmatisation ("stériliser" -> trouve "stérilisation")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/ged/search?q=stériliser", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("SearchFullText FR attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var respFR struct {
		Total   int                             `json:"total"`
		Results []repository.GEDFTSSearchResult `json:"results"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &respFR)
	if respFR.Total == 0 || !strings.Contains(respFR.Results[0].Snippet, "<mark") {
		t.Fatalf("attendu >= 1 résultat FR avec <mark>, obtenu total=%d results=%+v", respFR.Total, respFR.Results)
	}

	// 3. Recherche en Arabe ("أموكسيسيلين")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/ged/search?q=%D8%A3%D9%85%D9%88%D9%83%D8%B3%D9%8A%D8%B3%D9%8A%D9%84%D9%8A%D9%86", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("SearchFullText AR attendu 200, obtenu %d: %s", rec.Code, rec.Body.String())
	}
	var respAR struct {
		Total   int                             `json:"total"`
		Results []repository.GEDFTSSearchResult `json:"results"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &respAR)
	if respAR.Total == 0 || !strings.Contains(respAR.Results[0].Snippet, "<mark") {
		t.Fatalf("attendu >= 1 résultat AR avec <mark>, obtenu total=%d results=%+v", respAR.Total, respAR.Results)
	}

	// 4. Vérification RBAC Zero-Trust : consultant_externe bloqué (403)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/ged/search?q=ISO", nil)
	req.Header.Set("X-Test-Role", string(domain.RoleConsultantExterne))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("consultant_externe devait recevoir 403 Forbidden sur FTS GED, obtenu %d", rec.Code)
	}
}

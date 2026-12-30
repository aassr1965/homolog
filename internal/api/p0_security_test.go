package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
	"homolog/internal/storage"
)

const testP0SignaturePassword = "TestSign21CFR11!"

// ensureTestSignaturePassword enregistre le pool de vérification 21 CFR Part 11 et fixe un mot de passe Argon2id connu sur l'utilisateur de test.
func ensureTestSignaturePassword(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	SetSignatureVerificationPool(pool)
	hash, err := auth.HashPassword(testP0SignaturePassword, nil)
	if err != nil {
		t.Fatalf("hash test signature password: %v", err)
	}
	_, _ = pool.Exec(context.Background(), `
		UPDATE users SET password_hash = $1, failed_login_attempts = 0, locked_until = NULL, is_active = TRUE
		WHERE id = $2
	`, hash, userID)
	return testP0SignaturePassword
}

func buildTestTarGz(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, content := range files {
		hdr := &tar.Header{
			Name:    name,
			Mode:    0644,
			Size:    int64(len(content)),
			ModTime: time.Now().UTC(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar header %s: %v", name, err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatalf("tar write %s: %v", name, err)
		}
	}
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}

func TestP0SecurityRegressions(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://homolog:homolog_secret_2026@localhost:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dsn)
	if err != nil {
		t.Skipf("PostgreSQL indisponible: %v", err)
	}
	defer db.Close()
	SetSignatureVerificationPool(db.Pool)

	orgID := uuid.New()
	pdtID := uuid.New()
	inspectorID := uuid.New()
	slug := "p0-sec-" + orgID.String()[:8]
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name)
		VALUES ($1, $2, 'Labo Audit P0', 'MIPH-P0-2026', 'Dr. Audit P0')
	`, orgID, slug); err != nil {
		t.Fatalf("create org: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	passHash, _ := auth.HashPassword(testP0SignaturePassword, nil)
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
			($1, $3, $4, $6, 'Dr', 'PDT', 'directeur_technique', true),
			($2, $3, $5, $6, 'Insp', 'ANPP', 'auditeur_inspecteur', true)
	`, pdtID, inspectorID, orgID, "pdt-"+slug+"@test.dz", "insp-"+slug+"@test.dz", passHash); err != nil {
		t.Fatalf("create users: %v", err)
	}

	auditSvc := audit.NewService(db.Pool)
	gedRepo := repository.NewGEDRepository(db.Pool)
	casStore, _ := storage.NewLocalCASStorage(t.TempDir())

	// 1. SEC-01 : auditeur_inspecteur bloqué (403) sur GetDocument & PreviewDocumentText
	t.Run("SEC-01_GED_IDOR_Inspector_Blocked", func(t *testing.T) {
		docID := uuid.New()
		sha, sz, path, _ := casStore.SaveForTenant(ctx, orgID.String(), bytes.NewReader([]byte("secret industriel")))
		_, err := gedRepo.CreateDocument(ctx, &domain.GEDDocumentDetailed{
			ID:             docID,
			OrganizationID: orgID,
			TaxonomyPath:   "02_Assurance_Qualite_BPF/02_01_Manuel_Qualite_Procedures",
			TitleFR:        "SOP Confidentielle P0",
			DocumentCode:   "SOP-P0-" + docID.String()[:6],
			DocumentType:   "SOP",
			Department:     "assurance_qualite",
			Status:         domain.GEDStatusBrouillon,
			CurrentVersion: "v0.1",
			CreatedBy:      &pdtID,
		}, &domain.GEDVersionDetail{
			ID:               uuid.New(),
			VersionLabel:     "v0.1",
			RevisionSummary:  "Init",
			FileSHA256:       sha,
			FileSizeBytes:    sz,
			MimeType:         "text/plain",
			OriginalFilename: "sop.txt",
			StoragePath:      path,
			AuthorID:         &pdtID,
		})
		if err != nil {
			t.Fatalf("create GED doc: %v", err)
		}

		gedHandler := NewGEDHandler(gedRepo, casStore, auditSvc, db.Pool)
		r := chi.NewRouter()
		r.Get("/api/v1/ged/documents/{id}", gedHandler.GetDocument)
		r.Get("/api/v1/ged/documents/{id}/preview-text", gedHandler.PreviewDocumentText)

		inspUser := &auth.SessionUser{UserID: inspectorID, OrganizationID: orgID, Role: string(domain.RoleAuditeurInspecteur)}
		for _, ep := range []string{"/api/v1/ged/documents/" + docID.String(), "/api/v1/ged/documents/" + docID.String() + "/preview-text"} {
			req := httptest.NewRequest(http.MethodGet, ep, nil)
			req = req.WithContext(context.WithValue(req.Context(), UserContextKey, inspUser))
			rr := httptest.NewRecorder()
			r.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Errorf("SEC-01 échec sur %s : attendu 403, reçu %d (%s)", ep, rr.Code, rr.Body.String())
			}
		}
	})

	// 2. SEC-10 & LOG-01 : RestoreBackup rejette SaaS non-SYS_MAINT (403) et ArchiveSeal vide (422)
	t.Run("SEC-10_LOG-01_RestoreBackup_Hardening", func(t *testing.T) {
		manifestBytes, _ := json.Marshal(HomologManifest{
			Version:        "1.0",
			OrganizationID: orgID.String(),
			ArchiveSeal:    "", // vide -> doit être rejeté 422
		})
		archiveData := buildTestTarGz(t, map[string][]byte{"manifest.json": manifestBytes})

		makeMultipart := func(data []byte) (*bytes.Buffer, string) {
			var b bytes.Buffer
			mw := multipart.NewWriter(&b)
			fw, _ := mw.CreateFormFile("archive", "test.sanad")
			_, _ = fw.Write(data)
			_ = mw.Close()
			return &b, mw.FormDataContentType()
		}

		// En SaaS, un PDT tenant sans SYS_MAINT doit recevoir 403
		sysSaaS := NewSystemHandler(db.Pool, nil, auditSvc, &config.Config{DeploymentMode: config.ModeSaaS}).WithStorage(casStore)
		pdtUser := &auth.SessionUser{UserID: pdtID, OrganizationID: orgID, Role: string(domain.RoleDirecteurTechnique)}
		body1, ct1 := makeMultipart(archiveData)
		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/system/backup/restore", body1)
		req1.Header.Set("Content-Type", ct1)
		req1 = req1.WithContext(context.WithValue(req1.Context(), UserContextKey, pdtUser))
		rr1 := httptest.NewRecorder()
		sysSaaS.RestoreHomologArchive(rr1, req1)
		if rr1.Code != http.StatusForbidden {
			t.Errorf("SEC-10 SaaS : attendu 403 pour PDT sans SYS_MAINT, reçu %d (%s)", rr1.Code, rr1.Body.String())
		}

		// En On-Premise, un ArchiveSeal vide doit être rejeté 422
		sysOnPrem := NewSystemHandler(db.Pool, nil, auditSvc, &config.Config{DeploymentMode: config.ModeOnPremise}).WithStorage(casStore)
		body2, ct2 := makeMultipart(archiveData)
		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/system/backup/restore", body2)
		req2.Header.Set("Content-Type", ct2)
		req2 = req2.WithContext(context.WithValue(req2.Context(), UserContextKey, pdtUser))
		rr2 := httptest.NewRecorder()
		sysOnPrem.RestoreHomologArchive(rr2, req2)
		if rr2.Code != http.StatusUnprocessableEntity {
			t.Errorf("LOG-01 ArchiveSeal vide : attendu 422, reçu %d (%s)", rr2.Code, rr2.Body.String())
		}

		// Injection de compte privilégié directeur_technique via restoreTablesData bloquée
		malUsers, _ := json.Marshal([]map[string]any{{
			"id":              uuid.New().String(),
			"organization_id": orgID.String(),
			"email":           "backdoor@evil.dz",
			"role":            "directeur_technique",
			"password_hash":   "$argon2id$fake",
		}})
		if _, err := sysOnPrem.restoreTablesData(ctx, map[string][]byte{"users": malUsers}, orgID.String(), false, orgID.String(), "./data/storage"); err == nil {
			t.Errorf("SEC-10 : injection d'un compte directeur_technique via restoreTablesData aurait dû être bloquée")
		}
	})

	// 3. GXP-02 : Verrouillage anti-bruteforce après 5 échecs consécutifs sur signature électronique
	t.Run("GXP-02_Signature_Bruteforce_Lockout", func(t *testing.T) {
		pdtUser := &auth.SessionUser{UserID: pdtID, OrganizationID: orgID, Role: string(domain.RoleDirecteurTechnique)}
		for i := 1; i <= 5; i++ {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/test/sign", nil)
			rr := httptest.NewRecorder()
			ok := verifyElectronicSignatureCredentials(rr, req, db.Pool, auditSvc, pdtUser, "WrongPassword!", "", "test_entity", "1")
			if ok {
				t.Fatalf("tentative %d avec mauvais mot de passe acceptée !", i)
			}
			if i < 5 && rr.Code != http.StatusUnauthorized {
				t.Errorf("tentative %d : attendu 401, reçu %d", i, rr.Code)
			}
			if i == 5 && rr.Code != http.StatusLocked {
				t.Errorf("tentative 5 : attendu 423 Locked, reçu %d (%s)", rr.Code, rr.Body.String())
			}
		}
		// Même avec le bon mot de passe, le compte reste verrouillé (423)
		reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/test/sign", nil)
		rrGood := httptest.NewRecorder()
		if verifyElectronicSignatureCredentials(rrGood, reqGood, db.Pool, auditSvc, pdtUser, testP0SignaturePassword, "", "test_entity", "1") {
			t.Errorf("compte verrouillé a pu signer !")
		}
		if rrGood.Code != http.StatusLocked {
			t.Errorf("compte verrouillé : attendu 423, reçu %d", rrGood.Code)
		}
	})
}

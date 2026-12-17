package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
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

func TestRegPackageSignAndVerifyEd25519(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	payload := domain.RegulatoryPackagePayload{
		PackageID:      "PKG-TEST-UNIT-01",
		PackageVersion: "1.0.0",
		Title:          "Test Ed25519",
		IssuedBy:       "SANAD",
		IssuedAt:       time.Now().UTC().Truncate(time.Second),
		ChecklistTemplates: []domain.ChecklistTemplateUpdate{
			{ProcedureCode: "NF", ModuleNumber: 1, SubModule: "1.A", ItemCode: "1.A.99", TitleFR: "Nouvelle pièce ANPP", RequirementLevel: "E"},
		},
	}

	signed, err := domain.SignRegulatoryPackage(payload, priv)
	if err != nil {
		t.Fatalf("SignRegulatoryPackage: %v", err)
	}
	if ok, msg := domain.VerifyRegulatoryPackage(signed, pub); !ok {
		t.Fatalf("expected valid signature, got false: %s", msg)
	}

	// Altération d'un seul champ -> doit échouer
	tampered := *signed
	tampered.Payload.Title = "Titre Altéré"
	if ok, _ := domain.VerifyRegulatoryPackage(&tampered, pub); ok {
		t.Fatalf("expected tampered package to fail verification")
	}

	// Mauvaise clé publique -> doit échouer
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	if ok, _ := domain.VerifyRegulatoryPackage(signed, otherPub); ok {
		t.Fatalf("expected wrong public key to fail verification")
	}
}

func TestRegPackagePreviewAndHotApplyIntegration(t *testing.T) {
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

	orgID := uuid.New()
	slug := "test-pkg-" + orgID.String()[:8]
	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, slug, legal_name) VALUES ($1, $2, 'Labo Test PKG')`, orgID, slug)
	if err != nil {
		t.Fatalf("création org test échouée: %v", err)
	}
	pdtID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash_test', 'Yacine', 'PDT', 'directeur_technique', true)
	`, pdtID, orgID, "pdt-"+slug+"@test.dz")
	if err != nil {
		t.Fatalf("insertion user test échouée: %v", err)
	}

	pkgID := "TEST-PKG-" + orgID.String()[:8]
	watchRef := "NOTE-TEST-PKG-" + orgID.String()[:8]
	watchFile := "note_test_pkg_" + orgID.String()[:8] + ".pdf"
	defer func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM regulatory_watch_items WHERE legal_reference = $1 AND organization_id IS NULL`, watchRef)
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM regulatory_watch_documents WHERE document_filename = $1`, watchFile)
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM regulatory_model_overrides WHERE source_package_id = $1`, pkgID)
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM regulatory_update_packages WHERE package_id = $1`, pkgID)
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	auditSvc := audit.NewService(db.Pool)
	handler := NewRegPackageHandler(db.Pool, auditSvc, "test_secret_pkg_2026")

	withUser := func(req *http.Request, role string) *http.Request {
		su := &auth.SessionUser{
			UserID:           pdtID,
			OrganizationID:   orgID,
			Email:            "pdt-" + slug + "@test.dz",
			Role:             role,
			OrganizationName: "Labo Test PKG",
		}
		return req.WithContext(context.WithValue(req.Context(), UserContextKey, su))
	}

	router := chi.NewRouter()
	router.Get("/api/v1/system/reg-packages", handler.ListPackages)
	router.Post("/api/v1/system/reg-packages/preview", handler.PreviewPackage)
	router.Post("/api/v1/system/reg-packages/apply", handler.ApplyPackage)

	// Construction d'un paquet signé valide (1 ajout + 1 modification de 1.A.1)
	payload := domain.RegulatoryPackagePayload{
		PackageID:      pkgID,
		PackageVersion: "2026.9",
		Title:          "Paquet Test ANPP",
		IssuedBy:       "SANAD Test",
		IssuedAt:       time.Now().UTC().Truncate(time.Second),
		ReleaseNotes:   "Test hot-reload",
		ChecklistTemplates: []domain.ChecklistTemplateUpdate{
			{ProcedureCode: "NF", ModuleNumber: 1, SubModule: "1.A", ItemCode: "1.A.999", TitleFR: "Exigence test ajoutée", RequirementLevel: "E"},
			{ProcedureCode: "NF", ModuleNumber: 1, SubModule: "1.A", ItemCode: "1.A.1", TitleFR: "Lettre de demande mise à jour 2026", RequirementLevel: "E"},
		},
		RegulatoryWatchItems: []domain.RegulatoryWatchUpdate{
			{
				LegalReference:   watchRef,
				TitleFR:          "Note ANPP Test .pkg",
				Category:         "enregistrement",
				ImpactLevel:      "majeur",
				SummaryFR:        "Texte réglementaire déployé par .pkg signé",
				DocumentFilename: watchFile,
				PDFBase64:        base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%%EOF\n")),
			},
		},
	}
	signed, err := domain.SignRegulatoryPackage(payload, handler.signingPriv)
	if err != nil {
		t.Fatalf("SignRegulatoryPackage: %v", err)
	}
	rawValid, _ := json.Marshal(signed)

	// 1. Preview Diff
	prevReq := httptest.NewRequest(http.MethodPost, "/api/v1/system/reg-packages/preview", bytes.NewReader(rawValid))
	prevReq = withUser(prevReq, string(domain.RoleDirecteurTechnique))
	prevRec := httptest.NewRecorder()
	router.ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("PreviewPackage HTTP %d, body=%s", prevRec.Code, prevRec.Body.String())
	}
	var diff domain.RegPackageDiffReport
	if err := json.Unmarshal(prevRec.Body.Bytes(), &diff); err != nil {
		t.Fatalf("décodage diff échoué: %v", err)
	}
	if !diff.SignatureValid || diff.AddedCount != 2 || diff.ModifiedCount != 1 {
		t.Fatalf("diff inattendu: sig=%v added=%d mod=%d", diff.SignatureValid, diff.AddedCount, diff.ModifiedCount)
	}

	// 2. Rejet d'un paquet altéré sur Apply (HTTP 400)
	tampered := *signed
	tampered.Payload.ReleaseNotes = "Altéré"
	rawTampered, _ := json.Marshal(&tampered)
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/system/reg-packages/apply", bytes.NewReader(rawTampered))
	badReq = withUser(badReq, string(domain.RoleDirecteurTechnique))
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("Un paquet altéré devait être rejeté en 400, reçu %d", badRec.Code)
	}

	// 3. Blocage d'un rôle non-admin (HTTP 403)
	forbReq := httptest.NewRequest(http.MethodPost, "/api/v1/system/reg-packages/apply", bytes.NewReader(rawValid))
	forbReq = withUser(forbReq, string(domain.RoleAuditeurInspecteur))
	forbRec := httptest.NewRecorder()
	router.ServeHTTP(forbRec, forbReq)
	if forbRec.Code != http.StatusForbidden {
		t.Fatalf("auditeur_inspecteur devait recevoir 403, reçu %d", forbRec.Code)
	}

	// 4. Application à chaud (HTTP 200) puis vérification dans l'historique
	appReq := httptest.NewRequest(http.MethodPost, "/api/v1/system/reg-packages/apply", bytes.NewReader(rawValid))
	appReq = withUser(appReq, string(domain.RoleDirecteurTechnique))
	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, appReq)
	if appRec.Code != http.StatusOK {
		t.Fatalf("ApplyPackage HTTP %d, body=%s", appRec.Code, appRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/reg-packages", nil)
	listReq = withUser(listReq, string(domain.RoleDirecteurTechnique))
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), pkgID) {
		t.Fatalf("ListPackages ne contient pas %s: HTTP %d", pkgID, listRec.Code)
	}

	// Vérification persistance du texte réglementaire + PDF officiel dans regulatory_watch_items & regulatory_watch_documents
	var watchExists, pdfExists bool
	_ = db.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM regulatory_watch_items WHERE legal_reference = $1 AND organization_id IS NULL)`, watchRef).Scan(&watchExists)
	_ = db.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM regulatory_watch_documents WHERE document_filename = $1)`, watchFile).Scan(&pdfExists)
	if !watchExists || !pdfExists {
		t.Fatalf("texte réglementaire (%v) ou PDF (%v) non déployé par ApplyPackage", watchExists, pdfExists)
	}
}

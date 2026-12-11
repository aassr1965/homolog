package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/storage"
)

func TestGEDEncryptionGovernanceEndpoints(t *testing.T) {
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

	var orgID uuid.UUID
	var userID uuid.UUID
	var userEmail string
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatalf("organisation introuvable: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT id, email FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&userID, &userEmail); err != nil {
		t.Fatalf("utilisateur introuvable: %v", err)
	}

	tempDir := t.TempDir()
	localCAS, err := storage.NewLocalCASStorage(tempDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage: %v", err)
	}
	masterKey, _ := storage.GenerateMasterKey()
	resolver, err := storage.NewDBEnvelopeKeyResolver(db.Pool, masterKey)
	if err != nil {
		t.Fatalf("NewDBEnvelopeKeyResolver: %v", err)
	}
	encCAS := storage.NewEncryptedCASStorage(localCAS, resolver)
	handler := NewEncryptionHandler(db.Pool, encCAS, resolver, audit.NewService(db.Pool), "on-premise")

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
	r.Get("/api/v1/admin/security/encryption-status", handler.GetEncryptionStatus)
	r.Post("/api/v1/admin/security/rotate-key", handler.RotateKey)
	r.Post("/api/v1/admin/security/encrypt-existing", handler.EncryptExistingFiles)
	r.Post("/api/v1/admin/security/shamir/generate", handler.GenerateShamirShares)
	r.Post("/api/v1/admin/security/shamir/verify", handler.VerifyShamirShares)

	// Nettoyer les clés créées par ce test pour ne pas polluer la DB locale
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM tenant_encryption_keys WHERE organization_id = $1`, orgID)
	}()
	_, _ = db.Pool.Exec(ctx, `DELETE FROM tenant_encryption_keys WHERE organization_id = $1`, orgID)

	// 1. Dépôt d'un fichier chiffré v1 + un ancien fichier en clair
	docV1 := []byte("Document CTD confidentiel v1")
	_, _, pathV1, err := encCAS.SaveForTenant(ctx, orgID.String(), bytes.NewReader(docV1))
	if err != nil {
		t.Fatalf("SaveForTenant v1: %v", err)
	}
	legacyDoc := []byte("Ancien document en clair")
	_, _, pathLegacy, err := localCAS.SaveForTenant(ctx, orgID.String(), bytes.NewReader(legacyDoc))
	if err != nil {
		t.Fatalf("localCAS.SaveForTenant: %v", err)
	}

	// 2. Statut : 1 chiffré, 1 en clair
	recSt := httptest.NewRecorder()
	r.ServeHTTP(recSt, httptest.NewRequest(http.MethodGet, "/api/v1/admin/security/encryption-status", nil))
	if recSt.Code != http.StatusOK || !bytes.Contains(recSt.Body.Bytes(), []byte(`"AES-256-GCM"`)) {
		t.Fatalf("GetEncryptionStatus attendu 200 AES-256-GCM, obtenu %d: %s", recSt.Code, recSt.Body.String())
	}

	// 3. Rotation de clé : 400 sans motif, puis 200 avec motif -> v2
	recRotBad := httptest.NewRecorder()
	r.ServeHTTP(recRotBad, httptest.NewRequest(http.MethodPost, "/api/v1/admin/security/rotate-key", bytes.NewReader([]byte(`{}`))))
	if recRotBad.Code != http.StatusBadRequest {
		t.Fatalf("RotateKey sans motif attendu 400, obtenu %d", recRotBad.Code)
	}

	recRot := httptest.NewRecorder()
	r.ServeHTTP(recRot, httptest.NewRequest(http.MethodPost, "/api/v1/admin/security/rotate-key", bytes.NewReader([]byte(`{"reason":"Rotation annuelle PSSI"}`))))
	if recRot.Code != http.StatusOK || !bytes.Contains(recRot.Body.Bytes(), []byte(`"new_key_version":2`)) {
		t.Fatalf("RotateKey attendu 200 v2, obtenu %d: %s", recRot.Code, recRot.Body.String())
	}

	// Le document v1 doit rester lisible après rotation vers v2
	rcV1, err := encCAS.Open(ctx, pathV1)
	if err != nil {
		t.Fatalf("Open v1 après rotation v2: %v", err)
	}
	gotV1, _ := io.ReadAll(rcV1)
	_ = rcV1.Close()
	if !bytes.Equal(gotV1, docV1) {
		t.Fatalf("contenu v1 altéré après rotation")
	}

	// 4. Migration rétroactive à chaud du fichier en clair
	recMig := httptest.NewRecorder()
	r.ServeHTTP(recMig, httptest.NewRequest(http.MethodPost, "/api/v1/admin/security/encrypt-existing", nil))
	if recMig.Code != http.StatusOK || !bytes.Contains(recMig.Body.Bytes(), []byte(`"newly_encrypted":1`)) {
		t.Fatalf("EncryptExistingFiles attendu newly_encrypted=1, obtenu %d: %s", recMig.Code, recMig.Body.String())
	}
	rcLeg, err := encCAS.Open(ctx, pathLegacy)
	if err != nil {
		t.Fatalf("Open legacy après migration: %v", err)
	}
	gotLeg, _ := io.ReadAll(rcLeg)
	_ = rcLeg.Close()
	if !bytes.Equal(gotLeg, legacyDoc) {
		t.Fatalf("contenu legacy altéré après migration")
	}

	// 5. Cérémonie Shamir 2-sur-3 + vérification de 2 parts (Part 1 + Part 3)
	recShamir := httptest.NewRecorder()
	r.ServeHTTP(recShamir, httptest.NewRequest(http.MethodPost, "/api/v1/admin/security/shamir/generate", nil))
	if recShamir.Code != http.StatusOK {
		t.Fatalf("GenerateShamirShares attendu 200, obtenu %d: %s", recShamir.Code, recShamir.Body.String())
	}
	var shamirResp struct {
		Holders []struct {
			Share string `json:"share"`
		} `json:"holders"`
	}
	_ = json.Unmarshal(recShamir.Body.Bytes(), &shamirResp)
	if len(shamirResp.Holders) != 3 {
		t.Fatalf("attendu 3 détenteurs Shamir, obtenu %d", len(shamirResp.Holders))
	}

	verBody, _ := json.Marshal(map[string]string{
		"share_a": shamirResp.Holders[0].Share,
		"share_b": shamirResp.Holders[2].Share,
	})
	recVer := httptest.NewRecorder()
	r.ServeHTTP(recVer, httptest.NewRequest(http.MethodPost, "/api/v1/admin/security/shamir/verify", bytes.NewReader(verBody)))
	if recVer.Code != http.StatusOK || !bytes.Contains(recVer.Body.Bytes(), []byte(`"valid":true`)) {
		t.Fatalf("VerifyShamirShares attendu valid=true, obtenu %d: %s", recVer.Code, recVer.Body.String())
	}
}

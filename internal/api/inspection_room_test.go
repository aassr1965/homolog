package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"homolog/internal/repository"
)

func TestIsFinancialSecretItem(t *testing.T) {
	if !domain.IsFinancialSecretItem("1.A.4", "STANDARD") {
		t.Fatalf("1.A.4 doit être masqué")
	}
	if !domain.IsFinancialSecretItem("1.H.4", "STANDARD") || !domain.IsFinancialSecretItem("1.H.5", "STANDARD") {
		t.Fatalf("1.H.4 et 1.H.5 doivent être masqués")
	}
	if !domain.IsFinancialSecretItem("DM.E.1", string(domain.ClassificationSecretCommercial)) {
		t.Fatalf("SECRET_COMMERCIAL doit être masqué")
	}
	if domain.IsFinancialSecretItem("3.2.P.1", "STANDARD") {
		t.Fatalf("3.2.P.1 ne doit pas être masqué")
	}
}

func TestDenyRolesMiddleware(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	guarded := DenyRoles(domain.RoleAuditeurInspecteur)(okHandler)

	// Inspecteur ANPP -> 403
	reqInsp := httptest.NewRequest(http.MethodGet, "/api/v1/fees/analytics/dashboard", nil)
	reqInsp = reqInsp.WithContext(context.WithValue(reqInsp.Context(), UserContextKey, &auth.SessionUser{
		UserID: uuid.New(), Role: string(domain.RoleAuditeurInspecteur),
	}))
	recInsp := httptest.NewRecorder()
	guarded.ServeHTTP(recInsp, reqInsp)
	if recInsp.Code != http.StatusForbidden {
		t.Fatalf("DenyRoles devait bloquer auditeur_inspecteur en 403, reçu %d", recInsp.Code)
	}

	// PDT -> 200
	reqPDT := httptest.NewRequest(http.MethodGet, "/api/v1/fees/analytics/dashboard", nil)
	reqPDT = reqPDT.WithContext(context.WithValue(reqPDT.Context(), UserContextKey, &auth.SessionUser{
		UserID: uuid.New(), Role: string(domain.RoleDirecteurTechnique),
	}))
	recPDT := httptest.NewRecorder()
	guarded.ServeHTTP(recPDT, reqPDT)
	if recPDT.Code != http.StatusOK {
		t.Fatalf("DenyRoles devait laisser passer directeur_technique en 200, reçu %d", recPDT.Code)
	}
}

func TestInspectionRoomIntegration(t *testing.T) {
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
	slug := "test-insp-" + orgID.String()[:8]
	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, slug, legal_name) VALUES ($1, $2, 'Labo Test Inspection')`, orgID, slug)
	if err != nil {
		t.Fatalf("création org test échouée: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	pdtID := uuid.New()
	insp1ID := uuid.New()
	insp2ID := uuid.New()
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
	insertUser(insp1ID, "insp1-"+slug+"@anpp.dz", "Nadia", "ANPP", string(domain.RoleAuditeurInspecteur))
	insertUser(insp2ID, "insp2-"+slug+"@anpp.dz", "Karim", "ANPP", string(domain.RoleAuditeurInspecteur))

	// 2 dossiers : seul dossierInScope sera inclus dans la Salle d'Inspection
	dossierInScope := uuid.New()
	dossierOutScope := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO dossiers (id, organization_id, product_type, dossier_code, procedure_code, procedure_type, internal_reference, status)
		VALUES
			($1, $3, 'medicament', 'DOS-IN-SCOPE', 'NI', 'enregistrement_initial', 'DOS-IN-SCOPE', 'en_preparation'),
			($2, $3, 'medicament', 'DOS-OUT-SCOPE', 'NI', 'enregistrement_initial', 'DOS-OUT-SCOPE', 'en_preparation')
	`, dossierInScope, dossierOutScope, orgID)
	if err != nil {
		t.Fatalf("insertion dossiers test échouée: %v", err)
	}

	// 2 items sur dossierInScope : 1.A.4 (secret commercial) et 3.2.P.1 (technique)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO dossier_checklist_items (id, dossier_id, module_number, sub_module, item_code, title_fr, requirement_level, is_mandatory, status, sort_order, security_classification)
		VALUES
			($1, $3, 1, '1.A', '1.A.4', 'Structure Prix FOB 12.50 EUR', 'E', true, 'conforme', 1, 'SECRET_COMMERCIAL'),
			($2, $3, 3, '3.2.P', '3.2.P.1', 'Description et composition produit fini', 'E', true, 'conforme', 2, 'STANDARD')
	`, uuid.New(), uuid.New(), dossierInScope)
	if err != nil {
		t.Fatalf("insertion items test échouée: %v", err)
	}

	repo := repository.NewInspectionRoomRepository(db.Pool)
	dossierRepo := repository.NewDossierRepository(db.Pool)
	auditSvc := audit.NewService(db.Pool)
	handler := NewInspectionRoomHandler(repo, auditSvc)
	dossierHandler := NewDossierHandler(dossierRepo, nil, nil, auditSvc, db.Pool)

	withUser := func(req *http.Request, uid uuid.UUID, role string) *http.Request {
		su := &auth.SessionUser{
			UserID:           uid,
			OrganizationID:   orgID,
			Email:            role + "@test.dz",
			FirstName:        "Test",
			LastName:         role,
			Role:             role,
			OrganizationName: "Labo Test Inspection",
		}
		return req.WithContext(context.WithValue(req.Context(), UserContextKey, su))
	}

	router := chi.NewRouter()
	router.Get("/api/v1/inspection-room/sessions", handler.ListSessions)
	router.Post("/api/v1/inspection-room/sessions", handler.CreateSession)
	router.Post("/api/v1/inspection-room/sessions/{id}/extend", handler.ExtendSession)
	router.Delete("/api/v1/inspection-room/sessions/{id}", handler.RevokeSession)
	router.Get("/api/v1/inspection-room/sessions/{id}/workspace", handler.GetWorkspace)
	router.Get("/api/v1/inspection-room/sessions/{id}/export-pack", handler.ExportInspectionPack)
	router.Get("/api/v1/dossiers", dossierHandler.ListDossiers)
	router.Get("/api/v1/dossiers/{id}", dossierHandler.GetDossier)

	// 1. Ouverture session 48h par le PDT
	createBody := `{"title":"Inspection BPF 48h","inspector_user_id":"` + insp1ID.String() + `","duration_hours":48,"allowed_dossier_ids":["` + dossierInScope.String() + `"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inspection-room/sessions", strings.NewReader(createBody))
	req = withUser(req, pdtID, string(domain.RoleDirecteurTechnique))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("CreateSession HTTP %d, body=%s", rec.Code, rec.Body.String())
	}
	var sess domain.InspectionRoomSession
	if err := json.Unmarshal(rec.Body.Bytes(), &sess); err != nil {
		t.Fatalf("décodage session échoué: %v", err)
	}

	// 2. Accès workspace par insp1 : uniquement dossierInScope visible + 1.A.4 masqué
	wsReq := httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/workspace", nil)
	wsReq = withUser(wsReq, insp1ID, string(domain.RoleAuditeurInspecteur))
	wsRec := httptest.NewRecorder()
	router.ServeHTTP(wsRec, wsReq)
	if wsRec.Code != http.StatusOK {
		t.Fatalf("GetWorkspace (insp1) HTTP %d, body=%s", wsRec.Code, wsRec.Body.String())
	}
	var ws domain.InspectionRoomWorkspace
	if err := json.Unmarshal(wsRec.Body.Bytes(), &ws); err != nil {
		t.Fatalf("décodage workspace échoué: %v", err)
	}
	if len(ws.Dossiers) != 1 || ws.Dossiers[0].ID != dossierInScope {
		t.Fatalf("cloisonnement violé: attendu 1 dossier (%s), reçu %d", dossierInScope, len(ws.Dossiers))
	}
	if strings.Contains(wsRec.Body.String(), "12.50 EUR") || strings.Contains(wsRec.Body.String(), "DOS-OUT-SCOPE") {
		t.Fatalf("fuite de secret commercial ou dossier hors périmètre détectée dans le workspace")
	}

	// 2bis. Cloisonnement global sur /api/v1/dossiers : insp1 ne voit QUE dossierInScope et est bloqué (403) sur dossierOutScope
	listDReq := httptest.NewRequest(http.MethodGet, "/api/v1/dossiers", nil)
	listDReq = withUser(listDReq, insp1ID, string(domain.RoleAuditeurInspecteur))
	listDRec := httptest.NewRecorder()
	router.ServeHTTP(listDRec, listDReq)
	if listDRec.Code != http.StatusOK || !strings.Contains(listDRec.Body.String(), "DOS-IN-SCOPE") || strings.Contains(listDRec.Body.String(), "DOS-OUT-SCOPE") {
		t.Fatalf("Cloisonnement global ListDossiers violé pour inspecteur: HTTP %d, body=%s", listDRec.Code, listDRec.Body.String())
	}

	getOutReq := httptest.NewRequest(http.MethodGet, "/api/v1/dossiers/"+dossierOutScope.String(), nil)
	getOutReq = withUser(getOutReq, insp1ID, string(domain.RoleAuditeurInspecteur))
	getOutRec := httptest.NewRecorder()
	router.ServeHTTP(getOutRec, getOutReq)
	if getOutRec.Code != http.StatusForbidden {
		t.Fatalf("GetDossier hors périmètre pour inspecteur devait renvoyer 403, reçu %d", getOutRec.Code)
	}

	getInReq := httptest.NewRequest(http.MethodGet, "/api/v1/dossiers/"+dossierInScope.String(), nil)
	getInReq = withUser(getInReq, insp1ID, string(domain.RoleAuditeurInspecteur))
	getInRec := httptest.NewRecorder()
	router.ServeHTTP(getInRec, getInReq)
	if getInRec.Code != http.StatusOK || strings.Contains(getInRec.Body.String(), "12.50 EUR") {
		t.Fatalf("GetDossier in-scope inattendu ou fuite commerciale: HTTP %d", getInRec.Code)
	}

	// 3. Un autre inspecteur non assigné (insp2) reçoit HTTP 403
	ws2Req := httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/workspace", nil)
	ws2Req = withUser(ws2Req, insp2ID, string(domain.RoleAuditeurInspecteur))
	ws2Rec := httptest.NewRecorder()
	router.ServeHTTP(ws2Rec, ws2Req)
	if ws2Rec.Code != http.StatusForbidden {
		t.Fatalf("insp2 non assigné devait recevoir 403, reçu %d", ws2Rec.Code)
	}

	// 4. Export Pack d'Inspection 1-Clic (ZIP scellé SHA-256)
	packReq := httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/export-pack", nil)
	packReq = withUser(packReq, insp1ID, string(domain.RoleAuditeurInspecteur))
	packRec := httptest.NewRecorder()
	router.ServeHTTP(packRec, packReq)
	if packRec.Code != http.StatusOK {
		t.Fatalf("ExportInspectionPack HTTP %d", packRec.Code)
	}
	zipBytes := packRec.Body.Bytes()
	sum := sha256.Sum256(zipBytes)
	expectedSHA := hex.EncodeToString(sum[:])
	if gotSHA := packRec.Header().Get("X-Content-SHA256"); gotSHA != expectedSHA {
		t.Fatalf("X-Content-SHA256 mismatch: got %s want %s", gotSHA, expectedSHA)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("ZIP invalide: %v", err)
	}
	foundManifest := false
	for _, f := range zr.File {
		if f.Name == "00_MANIFEST_SHA256.json" {
			foundManifest = true
		}
	}
	if !foundManifest {
		t.Fatalf("00_MANIFEST_SHA256.json absent du Pack d'Inspection")
	}

	// 5. Prolongation +24h puis révocation immédiate -> insp1 bloqué en 403
	extReq := httptest.NewRequest(http.MethodPost, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/extend", strings.NewReader(`{"add_hours":24}`))
	extReq = withUser(extReq, pdtID, string(domain.RoleDirecteurTechnique))
	extRec := httptest.NewRecorder()
	router.ServeHTTP(extRec, extReq)
	if extRec.Code != http.StatusOK {
		t.Fatalf("ExtendSession HTTP %d", extRec.Code)
	}

	revReq := httptest.NewRequest(http.MethodDelete, "/api/v1/inspection-room/sessions/"+sess.ID.String(), nil)
	revReq = withUser(revReq, pdtID, string(domain.RoleDirecteurTechnique))
	revRec := httptest.NewRecorder()
	router.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("RevokeSession HTTP %d", revRec.Code)
	}

	wsAfterRev := httptest.NewRequest(http.MethodGet, "/api/v1/inspection-room/sessions/"+sess.ID.String()+"/workspace", nil)
	wsAfterRev = withUser(wsAfterRev, insp1ID, string(domain.RoleAuditeurInspecteur))
	wsAfterRevRec := httptest.NewRecorder()
	router.ServeHTTP(wsAfterRevRec, wsAfterRev)
	if wsAfterRevRec.Code != http.StatusForbidden {
		t.Fatalf("Après révocation, insp1 devait être bloqué en 403, reçu %d", wsAfterRevRec.Code)
	}
}

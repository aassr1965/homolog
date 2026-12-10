package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/storage"
)

func TestSubscriptionLifecycleAndCycles(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	trialExp := domain.ComputeCycleExpiry(now, domain.CycleTrial, 0)
	if trialExp.Sub(now) != 14*24*time.Hour {
		t.Fatalf("CycleTrial attendu 14j, obtenu %v", trialExp.Sub(now))
	}

	if st := domain.ComputeEffectiveStatus(domain.SubStatusActive, now.Add(24*time.Hour), 15, now); st != domain.SubStatusActive {
		t.Fatalf("attendu active, obtenu %s", st)
	}
	if st := domain.ComputeEffectiveStatus(domain.SubStatusActive, now.Add(-5*24*time.Hour), 15, now); st != domain.SubStatusGracePeriod {
		t.Fatalf("attendu grace_period, obtenu %s", st)
	}
	if st := domain.ComputeEffectiveStatus(domain.SubStatusActive, now.Add(-20*24*time.Hour), 15, now); st != domain.SubStatusReadOnlyExpired {
		t.Fatalf("attendu read_only_expired, obtenu %s", st)
	}
	if st := domain.ComputeEffectiveStatus(domain.SubStatusSuspended, now.Add(30*24*time.Hour), 15, now); st != domain.SubStatusSuspended {
		t.Fatalf("attendu suspended, obtenu %s", st)
	}
}

func TestSuperAdminSaaS_RBAC_Billing_FeatureFlags_DTGroupe(t *testing.T) {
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
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	tmpDir := t.TempDir()
	store, err := storage.NewLocalCASStorage(tmpDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage: %v", err)
	}
	auditSvc := audit.NewService(db.Pool)
	handler := NewSuperAdminHandler(db.Pool, store, auditSvc)

	// Créer un utilisateur super_admin_editeur temporaire sur l'org par défaut
	var defaultOrgID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&defaultOrgID); err != nil {
		t.Fatalf("org par défaut introuvable: %v", err)
	}
	saUserID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Super', 'Admin', 'super_admin_editeur', TRUE)
	`, saUserID, defaultOrgID, fmt.Sprintf("sa-%s@sanad.dz", saUserID.String()[:8]))
	if err != nil {
		t.Fatalf("insert super_admin user: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, saUserID)
	}()

	var currentUser *auth.SessionUser
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctxWithUser := context.WithValue(req.Context(), UserContextKey, currentUser)
			next.ServeHTTP(w, req.WithContext(ctxWithUser))
		})
	})
	r.Route("/api/v1/super-admin", func(sr chi.Router) {
		sr.Use(RequireSuperAdmin)
		sr.Get("/dashboard", handler.GetDashboard)
		sr.Post("/accounts", handler.CreateAccount)
		sr.Post("/accounts/{id}/units", handler.ProvisionUnit)
		sr.Get("/invoices", handler.ListInvoices)
		sr.Post("/invoices/{id}/review", handler.ReviewInvoiceProof)
	})
	r.Post("/api/v1/tenant/invoices/{id}/proof", handler.UploadPaymentProof)
	r.Get("/api/v1/tenant/invoices/{id}/proof", handler.ViewInvoiceProof)
	r.With(RequireFeatureFlag(db.Pool, "eqms")).Get("/api/v1/dm/qms/overview", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. RBAC : un admin_laboratoire ne peut pas accéder au dashboard Super-Admin
	currentUser = &auth.SessionUser{
		UserID:         uuid.New(),
		OrganizationID: defaultOrgID,
		Role:           string(domain.RoleAdminLaboratoire),
	}
	req403 := httptest.NewRequest(http.MethodGet, "/api/v1/super-admin/dashboard", nil)
	rec403 := httptest.NewRecorder()
	r.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("attendu 403 pour admin_laboratoire, obtenu %d", rec403.Code)
	}

	// 2. Super-Admin crée un Compte Groupe core_rim (eqms_enabled=false) avec facture DZD
	currentUser = &auth.SessionUser{
		UserID:         saUserID,
		OrganizationID: defaultOrgID,
		Role:           string(domain.RoleSuperAdminEditeur),
	}
	bodyAcc, _ := json.Marshal(map[string]any{
		"group_name":     "GROUPE TEST 2.9",
		"contract_ref":   "CTR-29-TEST",
		"billing_email":  "billing@test29.dz",
		"plan_code":      "core_rim",
		"billing_cycle":  "annual",
		"amount_dzd":     650000,
		"create_invoice": true,
	})
	reqAcc := httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/accounts", bytes.NewReader(bodyAcc))
	recAcc := httptest.NewRecorder()
	r.ServeHTTP(recAcc, reqAcc)
	if recAcc.Code != http.StatusCreated {
		t.Fatalf("CreateAccount attendu 201, obtenu %d: %s", recAcc.Code, recAcc.Body.String())
	}
	var createdAcc domain.SaaSAccount
	_ = json.Unmarshal(recAcc.Body.Bytes(), &createdAcc)
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM saas_accounts WHERE id = $1`, createdAcc.ID)
	}()

	// 3. Provisioning 1-clic d'une unité sous ce compte
	slug := "unit-" + uuid.New().String()[:6]
	bodyUnit, _ := json.Marshal(map[string]any{
		"slug":             slug,
		"legal_name":       "Unité Test 2.9",
		"custom_domain":    slug + ".monlabo.dz",
		"admin_email":      "admin@" + slug + ".dz",
		"admin_first_name": "Karim",
		"admin_last_name":  "Test",
		"admin_password":   "SecurePass2026!",
	})
	reqUnit := httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/accounts/"+createdAcc.ID.String()+"/units", bytes.NewReader(bodyUnit))
	recUnit := httptest.NewRecorder()
	r.ServeHTTP(recUnit, reqUnit)
	if recUnit.Code != http.StatusCreated {
		t.Fatalf("ProvisionUnit attendu 201, obtenu %d: %s", recUnit.Code, recUnit.Body.String())
	}
	var createdUnit domain.SaaSUnit
	_ = json.Unmarshal(recUnit.Body.Bytes(), &createdUnit)
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, createdUnit.ID)
	}()

	// 4. Feature Flag : eqms_enabled=false sur core_rim -> 403 sur /api/v1/dm/qms/overview
	var unitAdminID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM users WHERE organization_id = $1 LIMIT 1`, createdUnit.ID).Scan(&unitAdminID); err != nil {
		t.Fatalf("admin unité introuvable: %v", err)
	}
	currentUser = &auth.SessionUser{
		UserID:         unitAdminID,
		OrganizationID: createdUnit.ID,
		Role:           string(domain.RoleAdminLaboratoire),
	}
	reqQMS := httptest.NewRequest(http.MethodGet, "/api/v1/dm/qms/overview", nil)
	recQMS := httptest.NewRecorder()
	r.ServeHTTP(recQMS, reqQMS)
	if recQMS.Code != http.StatusForbidden {
		t.Fatalf("attendu 403 quand eqms_enabled=false, obtenu %d", recQMS.Code)
	}

	// 5. Récupérer la facture émise, téléverser preuve côté client, puis valider côté Super-Admin
	var invID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM subscription_invoices WHERE saas_account_id = $1 LIMIT 1`, createdAcc.ID).Scan(&invID); err != nil {
		t.Fatalf("facture introuvable: %v", err)
	}
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("payment_reference", "VIR-CPA-999")
	fw, _ := mw.CreateFormFile("proof_file", "virement.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4 fake proof"))
	_ = mw.Close()

	reqProof := httptest.NewRequest(http.MethodPost, "/api/v1/tenant/invoices/"+invID.String()+"/proof", &mpBuf)
	reqProof.Header.Set("Content-Type", mw.FormDataContentType())
	recProof := httptest.NewRecorder()
	r.ServeHTTP(recProof, reqProof)
	if recProof.Code != http.StatusOK {
		t.Fatalf("UploadPaymentProof attendu 200, obtenu %d: %s", recProof.Code, recProof.Body.String())
	}

	// Vérifier que la preuve est bien lisible via ViewInvoiceProof
	reqViewProof := httptest.NewRequest(http.MethodGet, "/api/v1/tenant/invoices/"+invID.String()+"/proof", nil)
	recViewProof := httptest.NewRecorder()
	r.ServeHTTP(recViewProof, reqViewProof)
	if recViewProof.Code != http.StatusOK || !bytes.Contains(recViewProof.Body.Bytes(), []byte("%PDF-1.4 fake proof")) {
		t.Fatalf("ViewInvoiceProof attendu 200 + contenu PDF, obtenu %d: %s", recViewProof.Code, recViewProof.Body.String())
	}

	// Super-Admin valide la preuve
	currentUser = &auth.SessionUser{
		UserID:         saUserID,
		OrganizationID: defaultOrgID,
		Role:           string(domain.RoleSuperAdminEditeur),
	}
	revBody, _ := json.Marshal(map[string]any{"accept": true})
	reqRev := httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/invoices/"+invID.String()+"/review", bytes.NewReader(revBody))
	recRev := httptest.NewRecorder()
	r.ServeHTTP(recRev, reqRev)
	if recRev.Code != http.StatusOK {
		t.Fatalf("ReviewInvoiceProof attendu 200, obtenu %d: %s", recRev.Code, recRev.Body.String())
	}

	var invStatus string
	_ = db.Pool.QueryRow(ctx, `SELECT status FROM subscription_invoices WHERE id = $1`, invID).Scan(&invStatus)
	if invStatus != "paid" {
		t.Fatalf("statut facture attendu 'paid', obtenu %q", invStatus)
	}
}

func TestSiloControlPlaneAndConnector(t *testing.T) {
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
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	tmpDir := t.TempDir()
	store, err := storage.NewLocalCASStorage(tmpDir)
	if err != nil {
		t.Fatalf("NewLocalCASStorage: %v", err)
	}
	auditSvc := audit.NewService(db.Pool)
	handler := NewSuperAdminHandler(db.Pool, store, auditSvc)

	// 1. Démarrer un faux Silo distant (httptest.Server) qui expose /health + /api/v1/internal/silo/*
	t.Setenv("SILO_CONTROL_TOKEN", "test_silo_secret_token_1234567890")
	siloRouter := chi.NewRouter()
	siloRouter.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","version":"0.7.0"}`))
	})
	siloRouter.Route("/api/v1/internal/silo", func(ir chi.Router) {
		ir.Use(RequireSiloControlToken)
		ir.Get("/metrics", handler.SiloGetMetrics)
		ir.Post("/sync-policy", handler.SiloSyncPolicy)
	})
	siloSrv := httptest.NewServer(siloRouter)
	defer siloSrv.Close()

	// 2. Vérifier le rejet 401 sans token sur le connecteur Silo
	respNoTok, err := http.Get(siloSrv.URL + "/api/v1/internal/silo/metrics")
	if err != nil {
		t.Fatalf("http get metrics sans token: %v", err)
	}
	_ = respNoTok.Body.Close()
	if respNoTok.StatusCode != http.StatusUnauthorized {
		t.Fatalf("attendu 401 sans Bearer token, obtenu %d", respNoTok.StatusCode)
	}

	// 3. Créer un Compte Groupe + Unité en mode dedicated_silo pointant vers siloSrv.URL
	var defaultOrgID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&defaultOrgID); err != nil {
		t.Fatalf("org par défaut introuvable: %v", err)
	}
	saUserID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Super', 'Admin', 'super_admin_editeur', TRUE)
	`, saUserID, defaultOrgID, fmt.Sprintf("sa-silo-%s@sanad.dz", saUserID.String()[:8]))
	if err != nil {
		t.Fatalf("insert super_admin user: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, saUserID)
	}()

	saUser := &auth.SessionUser{UserID: saUserID, OrganizationID: defaultOrgID, Role: string(domain.RoleSuperAdminEditeur)}
	cpRouter := chi.NewRouter()
	cpRouter.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, saUser)))
		})
	})
	cpRouter.Post("/api/v1/super-admin/accounts", handler.CreateAccount)
	cpRouter.Post("/api/v1/super-admin/accounts/{id}/units", handler.ProvisionUnit)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/silo-kit", handler.GenerateSiloKit)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/silo-deploy", handler.DeploySiloViaProvisioner)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/silo-lifecycle", handler.SiloLifecycleAction)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/silo-ping", handler.PingSiloHealth)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/silo-sync", handler.SyncSilo)
	cpRouter.Post("/api/v1/super-admin/units/{unitId}/reset-admin-password", handler.ResetUnitAdminPassword)

	accBody, _ := json.Marshal(map[string]any{
		"group_name": "SILO TEST CORP", "plan_code": "suite_eqms", "billing_cycle": "annual", "amount_dzd": 1200000,
	})
	recAcc := httptest.NewRecorder()
	cpRouter.ServeHTTP(recAcc, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/accounts", bytes.NewReader(accBody)))
	if recAcc.Code != http.StatusCreated {
		t.Fatalf("CreateAccount: %d %s", recAcc.Code, recAcc.Body.String())
	}
	var acc domain.SaaSAccount
	_ = json.Unmarshal(recAcc.Body.Bytes(), &acc)
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM saas_accounts WHERE id = $1`, acc.ID) }()

	slug := "silo-" + uuid.New().String()[:6]
	uBody, _ := json.Marshal(map[string]any{
		"slug": slug, "legal_name": "Silo Labo", "isolation_mode": "dedicated_silo", "silo_base_url": siloSrv.URL,
		"admin_email": "adm@" + slug + ".dz", "admin_first_name": "Ali", "admin_last_name": "Silo", "admin_password": "Password2026!",
	})
	recUnit := httptest.NewRecorder()
	cpRouter.ServeHTTP(recUnit, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/accounts/"+acc.ID.String()+"/units", bytes.NewReader(uBody)))
	if recUnit.Code != http.StatusCreated {
		t.Fatalf("ProvisionUnit silo: %d %s", recUnit.Code, recUnit.Body.String())
	}
	var unit domain.SaaSUnit
	_ = json.Unmarshal(recUnit.Body.Bytes(), &unit)
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, unit.ID) }()

	// 4. Générer Kit Silo -> vérifier SILO_CONTROL_TOKEN + docker command
	recKit := httptest.NewRecorder()
	cpRouter.ServeHTTP(recKit, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-kit", nil))
	if recKit.Code != http.StatusOK {
		t.Fatalf("GenerateSiloKit: %d %s", recKit.Code, recKit.Body.String())
	}
	var kit domain.SiloKitResponse
	_ = json.Unmarshal(recKit.Body.Bytes(), &kit)
	if kit.SiloToken == "" || !bytes.Contains([]byte(kit.EnvContent), []byte("SILO_CONTROL_TOKEN=")) {
		t.Fatalf("Kit Silo incomplet: %+v", kit)
	}

	// 5. Ping /health -> UP + version 0.7.0
	recPing := httptest.NewRecorder()
	cpRouter.ServeHTTP(recPing, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-ping", nil))
	if recPing.Code != http.StatusOK || !bytes.Contains(recPing.Body.Bytes(), []byte(`"UP"`)) {
		t.Fatalf("PingSiloHealth attendu UP, obtenu %d: %s", recPing.Code, recPing.Body.String())
	}

	// 6. SyncSilo sans ressaisie de token (déchiffrement automatique de silo_control_token_enc)
	t.Setenv("SILO_CONTROL_TOKEN", kit.SiloToken)
	recSyncAuto := httptest.NewRecorder()
	cpRouter.ServeHTTP(recSyncAuto, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-sync", bytes.NewReader([]byte(`{}`))))
	if recSyncAuto.Code != http.StatusOK || !bytes.Contains(recSyncAuto.Body.Bytes(), []byte(`"synced"`)) {
		t.Fatalf("SyncSilo auto (sans token) attendu 200 synced, obtenu %d: %s", recSyncAuto.Code, recSyncAuto.Body.String())
	}

	// 7. DeploySiloViaProvisioner : 412 si non configuré, puis 200 avec mock Provisioner VPS + wait_health + SiloLifecycleAction
	recDep412 := httptest.NewRecorder()
	cpRouter.ServeHTTP(recDep412, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-deploy", nil))
	if recDep412.Code != http.StatusPreconditionFailed {
		t.Fatalf("attendu 412 sans SILO_PROVISIONER_URL, obtenu %d", recDep412.Code)
	}

	provSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer prov-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/silo-action" {
			_, _ = w.Write([]byte(`{"status":"ok","action":"status","project":"sanad_test","output":"Up 2 minutes"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"deployed","project":"sanad_test"}`))
	}))
	defer provSrv.Close()
	t.Setenv("SILO_PROVISIONER_URL", provSrv.URL)
	t.Setenv("SILO_PROVISIONER_TOKEN", "prov-secret")

	recDep := httptest.NewRecorder()
	cpRouter.ServeHTTP(recDep, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-deploy", bytes.NewReader([]byte(`{"wait_health":true,"health_timeout_sec":5}`))))
	if recDep.Code != http.StatusOK || !bytes.Contains(recDep.Body.Bytes(), []byte(`"deployed"`)) || !bytes.Contains(recDep.Body.Bytes(), []byte(`"UP"`)) {
		t.Fatalf("DeploySiloViaProvisioner attendu 200 deployed+UP, obtenu %d: %s", recDep.Code, recDep.Body.String())
	}

	// 8. SiloLifecycleAction (status OK, action invalide -> 400)
	recLife := httptest.NewRecorder()
	cpRouter.ServeHTTP(recLife, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-lifecycle", bytes.NewReader([]byte(`{"action":"status"}`))))
	if recLife.Code != http.StatusOK || !bytes.Contains(recLife.Body.Bytes(), []byte(`"Up 2 minutes"`)) {
		t.Fatalf("SiloLifecycleAction status attendu 200, obtenu %d: %s", recLife.Code, recLife.Body.String())
	}
	recLifeBad := httptest.NewRecorder()
	cpRouter.ServeHTTP(recLifeBad, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/silo-lifecycle", bytes.NewReader([]byte(`{"action":"drop-db"}`))))
	if recLifeBad.Code != http.StatusBadRequest {
		t.Fatalf("SiloLifecycleAction invalide attendu 400, obtenu %d", recLifeBad.Code)
	}

	// 9. ResetUnitAdminPassword : rejet 400 sans motif, puis 200 avec Argon2id + révocation sessions + sync Silo
	recResetBad := httptest.NewRecorder()
	cpRouter.ServeHTTP(recResetBad, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/reset-admin-password", bytes.NewReader([]byte(`{"new_password":"NewPass2026!"}`))))
	if recResetBad.Code != http.StatusBadRequest {
		t.Fatalf("ResetUnitAdminPassword sans motif attendu 400, obtenu %d", recResetBad.Code)
	}

	var adminHash string
	var targetAdminID uuid.UUID
	_ = db.Pool.QueryRow(ctx, `SELECT id FROM users WHERE organization_id = $1 AND email = $2`, unit.ID, "adm@"+slug+".dz").Scan(&targetAdminID)
	_, _ = db.Pool.Exec(ctx, `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, NOW() + interval '1 hour')`, targetAdminID, "sesshash-"+uuid.New().String()[:8])

	// Mettre à jour SILO_CONTROL_TOKEN pour que siloSrv accepte le token fraîchement généré par DeploySiloViaProvisioner
	var deployResp map[string]any
	_ = json.Unmarshal(recDep.Body.Bytes(), &deployResp)
	if tok, ok := deployResp["silo_control_token"].(string); ok && tok != "" {
		t.Setenv("SILO_CONTROL_TOKEN", tok)
	}

	resetBody, _ := json.Marshal(map[string]string{
		"new_password": "NewArgon2Pass2026!",
		"reason":       "Support client perte accès admin",
	})
	recReset := httptest.NewRecorder()
	cpRouter.ServeHTTP(recReset, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/units/"+unit.ID.String()+"/reset-admin-password", bytes.NewReader(resetBody)))
	if recReset.Code != http.StatusOK || !bytes.Contains(recReset.Body.Bytes(), []byte(`"reset"`)) || !bytes.Contains(recReset.Body.Bytes(), []byte(`"silo_synced":true`)) {
		t.Fatalf("ResetUnitAdminPassword attendu 200 reset+silo_synced, obtenu %d: %s", recReset.Code, recReset.Body.String())
	}

	if err := db.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, targetAdminID).Scan(&adminHash); err != nil {
		t.Fatalf("lecture hash mis à jour: %v", err)
	}
	if ok, vErr := auth.VerifyPassword("NewArgon2Pass2026!", adminHash); vErr != nil || !ok {
		t.Fatalf("VerifyPassword Argon2id échoué après reset: ok=%v err=%v", ok, vErr)
	}
	var sessCount int
	_ = db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id = $1`, targetAdminID).Scan(&sessCount)
	if sessCount != 0 {
		t.Fatalf("sessions actives attendues à 0 après reset, obtenu %d", sessCount)
	}
}

func TestOnboardingLeadPlanOptionsAndStatus(t *testing.T) {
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
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	leadHandler := NewPublicLeadHandler(db.Pool)
	saHandler := NewSuperAdminHandler(db.Pool, nil, audit.NewService(db.Pool))

	// 1. Soumission lead d'enregistrement avec plan + cycle + options à la carte
	email := "onb-" + uuid.New().String()[:8] + "@labo.dz"
	leadPayload, _ := json.Marshal(map[string]any{
		"lead_type":               "onboarding",
		"full_name":               "Dr. Nadia Khelifi",
		"email":                   email,
		"organization_name":       "Labo Avenir Pharma",
		"deployment_interest":     "dedicated_silo",
		"requested_plan":          "core_rim",
		"requested_billing_cycle": "annual",
		"requested_options": map[string]any{
			"eqms_enabled":          true,
			"fts_enabled":           true,
			"ai_assistant_enabled":  false,
			"multi_unit_dt_enabled": false,
		},
	})
	recLead := httptest.NewRecorder()
	leadHandler.SubmitLead(recLead, httptest.NewRequest(http.MethodPost, "/api/v1/public/lead", bytes.NewReader(leadPayload)))
	if recLead.Code != http.StatusCreated {
		t.Fatalf("SubmitLead onboarding attendu 201, obtenu %d: %s", recLead.Code, recLead.Body.String())
	}
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM public_leads WHERE email = $1`, email) }()

	recLeads := httptest.NewRecorder()
	saHandler.ListLeads(recLeads, httptest.NewRequest(http.MethodGet, "/api/v1/super-admin/leads", nil))
	if recLeads.Code != http.StatusOK {
		t.Fatalf("ListLeads attendu 200, obtenu %d: %s", recLeads.Code, recLeads.Body.String())
	}
	var leads []map[string]any
	if err := json.Unmarshal(recLeads.Body.Bytes(), &leads); err != nil {
		t.Fatalf("JSON invalide ListLeads: %v", err)
	}
	var foundID string
	for _, l := range leads {
		if l["email"] == email {
			foundID, _ = l["id"].(string)
			if l["requested_plan"] != "core_rim" || l["requested_billing_cycle"] != "annual" {
				t.Fatalf("Plan/cycle inattendus sur le lead: %+v", l)
			}
			opts, _ := l["requested_options"].(map[string]any)
			if opts["eqms_enabled"] != true || opts["fts_enabled"] != true {
				t.Fatalf("Options inattendues sur le lead: %+v", opts)
			}
		}
	}
	if foundID == "" {
		t.Fatalf("Lead onboarding non retrouvé dans ListLeads")
	}

	// 1b. Émission d'un devis DZD + rendu HTML imprimable + passage à quote_accepted
	qRouter := chi.NewRouter()
	qRouter.Post("/api/v1/super-admin/leads/{id}/quote", saHandler.IssueLeadQuote)
	qRouter.Get("/api/v1/super-admin/leads/{id}/quote/render", saHandler.RenderLeadQuoteHTML)
	qRouter.Put("/api/v1/super-admin/leads/{id}/status", saHandler.UpdateLeadStatus)

	qBody, _ := json.Marshal(map[string]any{"amount_dzd": 950000, "valid_days": 30, "notes": "Offre de lancement"})
	recQ := httptest.NewRecorder()
	qRouter.ServeHTTP(recQ, httptest.NewRequest(http.MethodPost, "/api/v1/super-admin/leads/"+foundID+"/quote", bytes.NewReader(qBody)))
	if recQ.Code != http.StatusOK || !bytes.Contains(recQ.Body.Bytes(), []byte(`"quote_sent"`)) {
		t.Fatalf("IssueLeadQuote attendu 200 quote_sent, obtenu %d: %s", recQ.Code, recQ.Body.String())
	}
	recRender := httptest.NewRecorder()
	qRouter.ServeHTTP(recRender, httptest.NewRequest(http.MethodGet, "/api/v1/super-admin/leads/"+foundID+"/quote/render", nil))
	if recRender.Code != http.StatusOK || !bytes.HasPrefix(recRender.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("RenderLeadQuoteHTML attendu 200 PDF, obtenu %d (ct=%s)", recRender.Code, recRender.Header().Get("Content-Type"))
	}
	accBody, _ := json.Marshal(map[string]string{"status": "quote_accepted"})
	recAcc := httptest.NewRecorder()
	qRouter.ServeHTTP(recAcc, httptest.NewRequest(http.MethodPut, "/api/v1/super-admin/leads/"+foundID+"/status", bytes.NewReader(accBody)))
	if recAcc.Code != http.StatusOK {
		t.Fatalf("UpdateLeadStatus quote_accepted attendu 200, obtenu %d", recAcc.Code)
	}

	// 2. Endpoint GET /api/v1/tenant/onboarding-status pour un Admin Laboratoire
	var orgID, userID uuid.UUID
	err = db.Pool.QueryRow(ctx, `SELECT id, organization_id FROM users WHERE role = 'admin_laboratoire' AND is_active = TRUE LIMIT 1`).Scan(&userID, &orgID)
	if err != nil {
		t.Skip("Aucun utilisateur admin_laboratoire disponible dans la base de test")
	}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			su := &auth.SessionUser{UserID: userID, OrganizationID: orgID, Role: string(domain.RoleAdminLaboratoire)}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, su)))
		})
	})
	r.Get("/api/v1/tenant/onboarding-status", saHandler.GetTenantOnboardingStatus)

	recSt := httptest.NewRecorder()
	r.ServeHTTP(recSt, httptest.NewRequest(http.MethodGet, "/api/v1/tenant/onboarding-status", nil))
	if recSt.Code != http.StatusOK {
		t.Fatalf("GetTenantOnboardingStatus attendu 200, obtenu %d: %s", recSt.Code, recSt.Body.String())
	}
	var st struct {
		CompletedCount int              `json:"completed_count"`
		TotalCount     int              `json:"total_count"`
		AllDone        bool             `json:"all_done"`
		Steps          []map[string]any `json:"steps"`
	}
	if err := json.Unmarshal(recSt.Body.Bytes(), &st); err != nil {
		t.Fatalf("JSON invalide onboarding-status: %v", err)
	}
	if st.TotalCount != 5 || len(st.Steps) != 5 {
		t.Fatalf("Attendu 5 étapes d'onboarding, obtenu %d", st.TotalCount)
	}
}

func TestAdminLabBootstrapFirstDT_SoD(t *testing.T) {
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

	// Créer une unité isolée sans aucun DT
	orgID := uuid.New()
	adminID := uuid.New()
	slug := "sod-dt-" + orgID.String()[:8]
	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, slug, legal_name, is_active) VALUES ($1, $2, 'Labo Test SoD DT', TRUE)`, orgID, slug)
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Admin', 'Labo', 'admin_laboratoire', TRUE)
	`, adminID, orgID, "admin-"+slug+"@labo.dz")
	if err != nil {
		t.Fatalf("insert admin: %v", err)
	}

	ah := NewAdminHandler(db.Pool, nil, audit.NewService(db.Pool))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			su := &auth.SessionUser{UserID: adminID, OrganizationID: orgID, Role: string(domain.RoleAdminLaboratoire)}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, su)))
		})
	})
	r.Post("/api/v1/admin/users", ah.CreateUser)

	// 1. Premier DT autorisé (bootstrap)
	dt1Body, _ := json.Marshal(map[string]any{
		"email":      "dt1-" + slug + "@labo.dz",
		"first_name": "Dr. Yacine",
		"last_name":  "DT",
		"role":       "directeur_technique",
		"password":   "Sanad#Secure2026!Key",
	})
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", bytes.NewReader(dt1Body)))
	if rec1.Code != http.StatusCreated {
		t.Fatalf("1er DT bootstrap attendu 201, obtenu %d: %s", rec1.Code, rec1.Body.String())
	}

	// 2. Deuxième DT bloqué par SoD (403)
	dt2Body, _ := json.Marshal(map[string]any{
		"email":      "dt2-" + slug + "@labo.dz",
		"first_name": "Dr. Samira",
		"last_name":  "DT2",
		"role":       "directeur_technique",
		"password":   "Sanad#Secure2026!Key",
	})
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", bytes.NewReader(dt2Body)))
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("2e DT attendu 403 SoD, obtenu %d: %s", rec2.Code, rec2.Body.String())
	}
}

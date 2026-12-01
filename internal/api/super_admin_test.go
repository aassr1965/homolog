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

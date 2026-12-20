package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestJalon381_StockCUMPAndMicrosExactArithmetic(t *testing.T) {
	// 100 unités à 1000.00 DZD + 100 unités à 1500.00 DZD => CUMP exact = 1250.00 DZD
	if got := domain.ComputeNewCUMP(100, 1000.00, 100, 1500.00); got != 1250.00 {
		t.Fatalf("expected CUMP 1250.00, got %.2f", got)
	}
	// 0.1 + 0.2 en micro-unités (10^4) sans dérive IEEE-754
	m := domain.QtyToMicros(0.1) + domain.QtyToMicros(0.2)
	if got := domain.MicrosToQty(m); got != 0.3 {
		t.Fatalf("expected 0.3, got %.10f", got)
	}
}

func TestJalon381_StockCoreGatingWilayasAndCRUD(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non accessible (%v)", err)
	}
	defer db.Close()

	// Créer une organisation dédiée isolée pour tester le feature flag stock_enabled (false -> 403, true -> 200)
	orgID := uuid.New()
	userID := uuid.New()
	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, legal_name, slug, stock_override) VALUES ($1, 'Labo Test WMS 3.8.1', $2, FALSE)`, orgID, "wms-test-"+orgID.String()[:8])
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, 'hash', 'Magasinier', 'Test', 'magasinier_gmp', TRUE)
	`, userID, orgID, "magasinier-"+userID.String()[:8]+"@test.dz")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	saasRepo := repository.NewSaaSRepository(db.Pool)
	handler := NewStockHandler(db.Pool, saasRepo, audit.NewService(db.Pool), &config.Config{})

	sessUser := &auth.SessionUser{
		UserID:         userID,
		OrganizationID: orgID,
		Email:          "magasinier@test.dz",
		Role:           string(domain.RoleMagasinierGMP),
		Permissions:    []string{string(domain.PermStockView), string(domain.PermStockOperate)},
	}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, sessUser)))
		})
	})
	r.Get("/api/v1/stock/overview", handler.GetOverview)
	r.Get("/api/v1/stock/wilayas", handler.ListWilayas)
	r.Post("/api/v1/stock/init-default-zones", handler.InitDefaultZones)
	r.Get("/api/v1/stock/locations", handler.ListLocations)
	r.Post("/api/v1/stock/items", handler.CreateItem)
	r.Get("/api/v1/stock/items", handler.ListItems)

	// 1. Gating commercial strict : stock_override = FALSE -> HTTP 403
	rec403 := httptest.NewRecorder()
	r.ServeHTTP(rec403, httptest.NewRequest(http.MethodGet, "/api/v1/stock/overview", nil))
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when stock_enabled=false, got %d: %s", rec403.Code, rec403.Body.String())
	}

	// 2. Activer l'option commerciale pour le tenant -> HTTP 200
	_, err = db.Pool.Exec(ctx, `UPDATE organizations SET stock_override = TRUE WHERE id = $1`, orgID)
	if err != nil {
		t.Fatalf("enable stock_override: %v", err)
	}

	// 3. Vérifier les 69 wilayas d'Algérie
	recW := httptest.NewRecorder()
	r.ServeHTTP(recW, httptest.NewRequest(http.MethodGet, "/api/v1/stock/wilayas", nil))
	if recW.Code != http.StatusOK {
		t.Fatalf("ListWilayas expected 200, got %d: %s", recW.Code, recW.Body.String())
	}
	var wResp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(recW.Body.Bytes(), &wResp)
	if wResp.Count != 69 {
		t.Fatalf("expected 69 wilayas, got %d", wResp.Count)
	}

	// 4. Initialiser les 6 zones types BPF
	recZ := httptest.NewRecorder()
	r.ServeHTTP(recZ, httptest.NewRequest(http.MethodPost, "/api/v1/stock/init-default-zones", nil))
	if recZ.Code != http.StatusOK {
		t.Fatalf("InitDefaultZones expected 200, got %d: %s", recZ.Code, recZ.Body.String())
	}
	recLocs := httptest.NewRecorder()
	r.ServeHTTP(recLocs, httptest.NewRequest(http.MethodGet, "/api/v1/stock/locations", nil))
	var locsResp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(recLocs.Body.Bytes(), &locsResp)
	if locsResp.Count != 6 {
		t.Fatalf("expected 6 default BPF zones, got %d", locsResp.Count)
	}

	// 5. Créer un article MP_API psychotrope -> requires_sscc forcé à true + CUMP visible pour interne
	itemBody, _ := json.Marshal(map[string]any{
		"item_code":       "MP-API-PSY-001",
		"name_fr":         "Prégabaline Substance Active",
		"category":        "MP_API",
		"unit_of_measure": "kg",
		"cump_dzd":        45000.50,
		"is_psychotropic": true,
	})
	recItem := httptest.NewRecorder()
	r.ServeHTTP(recItem, httptest.NewRequest(http.MethodPost, "/api/v1/stock/items", bytes.NewReader(itemBody)))
	if recItem.Code != http.StatusCreated {
		t.Fatalf("CreateItem expected 201, got %d: %s", recItem.Code, recItem.Body.String())
	}
	var created domain.StockItem
	_ = json.Unmarshal(recItem.Body.Bytes(), &created)
	if !created.RequiresSSCC || created.CUMPDZD == nil || *created.CUMPDZD != 45000.50 {
		t.Fatalf("unexpected created item: %+v", created)
	}

	// 6. Masquage commercial strict pour un consultant externe (cump_dzd doit être omis)
	sessUser.Role = string(domain.RoleConsultantExterne)
	recExt := httptest.NewRecorder()
	r.ServeHTTP(recExt, httptest.NewRequest(http.MethodGet, "/api/v1/stock/items", nil))
	if bytes.Contains(recExt.Body.Bytes(), []byte(`"cump_dzd"`)) {
		t.Fatalf("cump_dzd must be hidden from external consultant, got: %s", recExt.Body.String())
	}
}

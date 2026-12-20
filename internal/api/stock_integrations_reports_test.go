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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestJalon384_IntegrationsMockRecallZPLAndReports(t *testing.T) {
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

	orgID := uuid.New()
	pdtID := uuid.New()
	extID := uuid.New()
	passHash, _ := auth.HashPassword("PharmaSign2026!", nil)

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, legal_name, slug, eqms_override, stock_override)
		VALUES ($1, 'Labo Test WMS 3.8.4', $2, TRUE, TRUE)
	`, orgID, "wms384-"+orgID.String()[:8])
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
			($1, $3, $4, $6, 'Dr. Nabil', 'PDT', 'directeur_technique', TRUE),
			($2, $3, $5, $6, 'Expert', 'CRO', 'consultant_externe', TRUE)
	`, pdtID, extID, orgID, "pdt-"+pdtID.String()[:8]+"@test.dz", "ext-"+extID.String()[:8]+"@test.dz", passHash)
	if err != nil {
		t.Fatalf("insert users: %v", err)
	}

	saasRepo := repository.NewSaaSRepository(db.Pool)
	handler := NewStockHandler(db.Pool, saasRepo, audit.NewService(db.Pool), &config.Config{})

	pdtUser := &auth.SessionUser{
		UserID:         pdtID,
		OrganizationID: orgID,
		Email:          "pdt@test.dz",
		Role:           string(domain.RoleDirecteurTechnique),
		Permissions: []string{
			string(domain.PermStockView),
			string(domain.PermStockOperate),
			string(domain.PermStockCQ),
			string(domain.PermStockReleasePDT),
		},
	}
	extUser := &auth.SessionUser{
		UserID:         extID,
		OrganizationID: orgID,
		Email:          "ext@test.dz",
		Role:           string(domain.RoleConsultantExterne),
		Permissions:    []string{string(domain.PermStockView)},
	}

	currentUser := pdtUser
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, currentUser)))
		})
	})
	r.Post("/api/v1/stock/init-default-zones", handler.InitDefaultZones)
	r.Post("/api/v1/stock/items", handler.CreateItem)
	r.Post("/api/v1/stock/integrations/dce-release", handler.SyncDCELotRelease)
	r.Post("/api/v1/stock/integrations/recall-freeze", handler.FreezeRecallLots)
	r.Post("/api/v1/stock/mock-recall", handler.RunMockRecall)
	r.Get("/api/v1/stock/reports/miph-summary", handler.GetMIPHConsumptionSummary)
	r.Get("/api/v1/stock/lots/{id}/label.zpl", handler.GenerateLotZPLLabel)
	r.Get("/api/v1/stock/reports/valuation.csv", handler.ExportStockValuationCSV)
	r.Get("/api/v1/stock/reports/html/{type}", handler.RenderStockReportHTML)

	call := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		return rr
	}

	// 1. Init zones & article PF
	if rr := call(http.MethodPost, "/api/v1/stock/init-default-zones", nil); rr.Code != http.StatusOK {
		t.Fatalf("init zones status=%d body=%s", rr.Code, rr.Body.String())
	}
	rr := call(http.MethodPost, "/api/v1/stock/items", map[string]any{
		"item_code":       "PF-AMOX-1G",
		"name_fr":         "Amoxicilline 1g Boîte/14",
		"name_ar":         "أموكسيسيلين 1غ",
		"category":        "PF",
		"gtin":            "03613000000099",
		"unit_of_measure": "boite",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create item status=%d body=%s", rr.Code, rr.Body.String())
	}
	var itemResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &itemResp)
	itemID := itemResp["id"].(string)

	// 2. Insertion d'une libération DCE signée PDT dans import_lot_releases et synchronisation stock LIBERE
	dceID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO import_lot_releases (id, organization_id, product_kind, commercial_name, lot_number, status, signed_by_pdt_id, signed_at)
		VALUES ($1, $2, 'pp', 'Amoxicilline 1g', 'LOT-DCE-2026-09', 'signe_pdt', $3, NOW())
	`, dceID, orgID, pdtID)
	if err != nil {
		t.Fatalf("insert import_lot_releases: %v", err)
	}

	rr = call(http.MethodPost, "/api/v1/stock/integrations/dce-release", map[string]any{
		"lot_release_id": dceID.String(),
		"item_id":        itemID,
		"quantity":       500.0,
		"unit_cost_dzd":  340.50,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("sync DCE status=%d body=%s", rr.Code, rr.Body.String())
	}
	var dceResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &dceResp)
	lotID := dceResp["lot_id"].(string)
	if dceResp["status"] != "LIBERE" {
		t.Fatalf("lot DCE attendu LIBERE, reçu %v", dceResp["status"])
	}

	// 3. Génération étiquette Zebra .zpl (ETQ-WMS-01)
	rr = call(http.MethodGet, "/api/v1/stock/lots/"+lotID+"/label.zpl", nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "^XA") || !strings.Contains(rr.Body.String(), "LOT-DCE-2026-09") {
		t.Fatalf("ZPL invalide status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 4. Simulation de Rappel (Mock Recall) chronométrée < 24h
	rr = call(http.MethodPost, "/api/v1/stock/mock-recall", map[string]any{"lot_id": lotID})
	if rr.Code != http.StatusOK {
		t.Fatalf("mock recall status=%d body=%s", rr.Code, rr.Body.String())
	}
	var mrResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &mrResp)
	if mrResp["within_24h_anpp_sla"] != true || int(mrResp["lots_traced"].(float64)) < 1 {
		t.Fatalf("mock recall invalide : %v", mrResp)
	}

	// 5. Gel instantané Rappel 24h depuis lot_recalls -> statut BLOQUE_RAPPEL
	recallID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO lot_recalls (id, organization_id, recall_reference, product_kind, product_name, lot_numbers, severity_class, is_mock_drill, reason, status)
		VALUES ($1, $2, 'RAP-2026-001', 'pp', 'Amoxicilline 1g', 'LOT-DCE-2026-09', 'CLASSE_I', FALSE, 'Défaut étiquetage', 'ouvert')
	`, recallID, orgID)
	if err != nil {
		t.Fatalf("insert lot_recalls: %v", err)
	}
	rr = call(http.MethodPost, "/api/v1/stock/integrations/recall-freeze", map[string]any{
		"lot_recall_id": recallID.String(),
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("recall freeze status=%d body=%s", rr.Code, rr.Body.String())
	}
	var lotStatus string
	_ = db.Pool.QueryRow(ctx, `SELECT status FROM stock_lots WHERE id = $1`, lotID).Scan(&lotStatus)
	if lotStatus != "BLOQUE_RAPPEL" {
		t.Fatalf("lot attendu BLOQUE_RAPPEL après gel rappel, reçu %s", lotStatus)
	}

	// 6. Synthèse MIPH & Export CSV Valorisé (sans TAP) + États FR/AR
	rr = call(http.MethodGet, "/api/v1/stock/reports/miph-summary", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("miph summary status=%d", rr.Code)
	}
	rr = call(http.MethodGet, "/api/v1/stock/reports/valuation.csv", nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "PF-AMOX-1G") || strings.Contains(strings.ToUpper(rr.Body.String()), "TAP") {
		t.Fatalf("CSV valorisé invalide status=%d body=%s", rr.Code, rr.Body.String())
	}
	rr = call(http.MethodGet, "/api/v1/stock/reports/html/stock_valorise", nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "ES-WMS-02") || !strings.Contains(rr.Body.String(), "كشف المخزون") {
		t.Fatalf("Rapport HTML FR/AR invalide status=%d", rr.Code)
	}

	// 7. Secret commercial : un tiers externe (consultant_externe) reçoit HTTP 403 sur le CSV et l'état valorisé
	currentUser = extUser
	if rr := call(http.MethodGet, "/api/v1/stock/reports/valuation.csv", nil); rr.Code != http.StatusForbidden {
		t.Fatalf("consultant_externe devrait recevoir 403 sur valuation.csv, reçu %d", rr.Code)
	}
	if rr := call(http.MethodGet, "/api/v1/stock/reports/html/stock_valorise", nil); rr.Code != http.StatusForbidden {
		t.Fatalf("consultant_externe devrait recevoir 403 sur stock_valorise, reçu %d", rr.Code)
	}
}

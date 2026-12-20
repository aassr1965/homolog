package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestJalon382_WMSEngineFEFOPsychotropesGS1AndTempExcursion(t *testing.T) {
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
	opID := uuid.New()
	pdtID := uuid.New()
	pdtPass := "PdtPharma2026!"
	pdtHash, err := auth.HashPassword(pdtPass, nil)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, legal_name, slug, eqms_override, stock_override)
		VALUES ($1, 'Labo Test WMS 3.8.2', $2, TRUE, TRUE)
	`, orgID, "wms382-"+orgID.String()[:8])
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
			($1, $3, $4, $6, 'Opérateur', 'WMS', 'magasinier_gmp', TRUE),
			($2, $3, $5, $6, 'Dr. PDT', 'Signataire', 'directeur_technique', TRUE)
	`, opID, pdtID, orgID, "op-"+opID.String()[:8]+"@test.dz", "pdt-"+pdtID.String()[:8]+"@test.dz", pdtHash)
	if err != nil {
		t.Fatalf("insert users: %v", err)
	}

	saasRepo := repository.NewSaaSRepository(db.Pool)
	handler := NewStockHandler(db.Pool, saasRepo, audit.NewService(db.Pool), &config.Config{})

	activeUser := &auth.SessionUser{
		UserID:         opID,
		OrganizationID: orgID,
		Email:          "op@test.dz",
		Role:           string(domain.RoleMagasinierGMP),
		Permissions:    []string{string(domain.PermStockView), string(domain.PermStockOperate)},
	}
	pdtUser := &auth.SessionUser{
		UserID:         pdtID,
		OrganizationID: orgID,
		Email:          "pdt@test.dz",
		Role:           string(domain.RoleDirecteurTechnique),
		Permissions:    []string{string(domain.PermStockView), string(domain.PermStockReleasePDT)},
	}

	currentUser := activeUser
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, currentUser)))
		})
	})
	r.Post("/api/v1/stock/init-default-zones", handler.InitDefaultZones)
	r.Get("/api/v1/stock/locations", handler.ListLocations)
	r.Post("/api/v1/stock/items", handler.CreateItem)
	r.Post("/api/v1/stock/gs1/parse", handler.ParseGS1)
	r.Post("/api/v1/stock/receipts", handler.ReceiveStock)
	r.Post("/api/v1/stock/allocate", handler.AllocateFEFO)
	r.Post("/api/v1/stock/psychotropics/approve/{id}", handler.ApprovePsychotropicMovement)
	r.Get("/api/v1/stock/psychotropics/register", handler.GetPsychotropicRegister)
	r.Post("/api/v1/stock/temperature/import", handler.ImportTemperatureReadings)
	r.Post("/api/v1/stock/excursions/{id}/resolve", handler.ResolveTempExcursion)

	// 1. Initialiser les 6 zones BPF et récupérer la chambre froide
	recZ := httptest.NewRecorder()
	r.ServeHTTP(recZ, httptest.NewRequest(http.MethodPost, "/api/v1/stock/init-default-zones", nil))
	if recZ.Code != http.StatusOK {
		t.Fatalf("init-default-zones: %d %s", recZ.Code, recZ.Body.String())
	}
	var coldLocID uuid.UUID
	_ = db.Pool.QueryRow(ctx, `SELECT id FROM stock_locations WHERE organization_id = $1 AND zone_type = 'cold_2_8' LIMIT 1`, orgID).Scan(&coldLocID)

	// 2. Créer un PF réfrigéré avec GTIN + un MP psychotrope
	pfBody, _ := json.Marshal(map[string]any{
		"item_code": "PF-INSUL-01", "name_fr": "Insuline Humaine", "category": "PF",
		"gtin": "06131234567890", "unit_of_measure": "boite", "max_temp_c": 8.0, "min_temp_c": 2.0,
	})
	recPF := httptest.NewRecorder()
	r.ServeHTTP(recPF, httptest.NewRequest(http.MethodPost, "/api/v1/stock/items", bytes.NewReader(pfBody)))
	var pfItem domain.StockItem
	_ = json.Unmarshal(recPF.Body.Bytes(), &pfItem)

	psyBody, _ := json.Marshal(map[string]any{
		"item_code": "MP-PSY-01", "name_fr": "Clonazépam API", "category": "MP_API",
		"unit_of_measure": "kg", "is_psychotropic": true, "cump_dzd": 80000.00,
	})
	recPsy := httptest.NewRecorder()
	r.ServeHTTP(recPsy, httptest.NewRequest(http.MethodPost, "/api/v1/stock/items", bytes.NewReader(psyBody)))
	var psyItem domain.StockItem
	_ = json.Unmarshal(recPsy.Body.Bytes(), &psyItem)

	// 3. GS1 Parse avec matching automatique
	gs1Body, _ := json.Marshal(map[string]string{"code": "(01)06131234567890(17)281231(10)INS-2026A(21)SN001"})
	recGS1 := httptest.NewRecorder()
	r.ServeHTTP(recGS1, httptest.NewRequest(http.MethodPost, "/api/v1/stock/gs1/parse", bytes.NewReader(gs1Body)))
	if recGS1.Code != http.StatusOK || !bytes.Contains(recGS1.Body.Bytes(), []byte(`"PF-INSUL-01"`)) {
		t.Fatalf("GS1 parse/match failed: %d %s", recGS1.Code, recGS1.Body.String())
	}

	// 4. Réception psychotrope sans SSCC -> 400 ; avec SSCC -> EN_ATTENTE_VISA_PSYCHOTROPE
	recBadPsy := httptest.NewRecorder()
	badPsyReq, _ := json.Marshal(map[string]any{"item_id": psyItem.ID, "lot_number": "PSY-LOT-1", "quantity": 5.0, "unit_cost_dzd": 80000.0})
	r.ServeHTTP(recBadPsy, httptest.NewRequest(http.MethodPost, "/api/v1/stock/receipts", bytes.NewReader(badPsyReq)))
	if recBadPsy.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 missing SSCC for psychotropic, got %d", recBadPsy.Code)
	}

	goodPsyReq, _ := json.Marshal(map[string]any{
		"item_id": psyItem.ID, "lot_number": "PSY-LOT-1", "quantity": 5.0, "unit_cost_dzd": 80000.0,
		"containers": []map[string]any{{"sscc": "361300000000000001", "container_type": "fut", "net_quantity": 5.0}},
	})
	recGoodPsy := httptest.NewRecorder()
	r.ServeHTTP(recGoodPsy, httptest.NewRequest(http.MethodPost, "/api/v1/stock/receipts", bytes.NewReader(goodPsyReq)))
	if recGoodPsy.Code != http.StatusCreated {
		t.Fatalf("psychotropic receipt failed: %d %s", recGoodPsy.Code, recGoodPsy.Body.String())
	}
	var psyRecResp struct {
		MovementID     string `json:"movement_id"`
		MovementStatus string `json:"movement_status"`
	}
	_ = json.Unmarshal(recGoodPsy.Body.Bytes(), &psyRecResp)
	if psyRecResp.MovementStatus != "EN_ATTENTE_VISA_PSYCHOTROPE" {
		t.Fatalf("expected EN_ATTENTE_VISA_PSYCHOTROPE, got %s", psyRecResp.MovementStatus)
	}

	// 4b. Visa PDT 21 CFR Part 11 : rejet tolérance zéro (4.99 vs 5.00), puis approbation exacte (5.00)
	currentUser = pdtUser
	badQtyApp, _ := json.Marshal(map[string]any{"password": pdtPass, "confirmed_qty": 4.99, "decision": "APPROVE"})
	recZeroTol := httptest.NewRecorder()
	r.ServeHTTP(recZeroTol, httptest.NewRequest(http.MethodPost, "/api/v1/stock/psychotropics/approve/"+psyRecResp.MovementID, bytes.NewReader(badQtyApp)))
	if recZeroTol.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 zero-tolerance mismatch, got %d: %s", recZeroTol.Code, recZeroTol.Body.String())
	}

	okQtyApp, _ := json.Marshal(map[string]any{"password": pdtPass, "confirmed_qty": 5.0, "decision": "APPROVE"})
	recOkApp := httptest.NewRecorder()
	r.ServeHTTP(recOkApp, httptest.NewRequest(http.MethodPost, "/api/v1/stock/psychotropics/approve/"+psyRecResp.MovementID, bytes.NewReader(okQtyApp)))
	if recOkApp.Code != http.StatusOK {
		t.Fatalf("expected 200 on PDT psychotropic approval, got %d: %s", recOkApp.Code, recOkApp.Body.String())
	}

	// Vérifier le registre officiel des psychotropes (solde = 5)
	recReg := httptest.NewRecorder()
	r.ServeHTTP(recReg, httptest.NewRequest(http.MethodGet, "/api/v1/stock/psychotropics/register", nil))
	if recReg.Code != http.StatusOK || !bytes.Contains(recReg.Body.Bytes(), []byte(`"running_balance":5`)) {
		t.Fatalf("expected running_balance:5 in psychotropic register, got %d: %s", recReg.Code, recReg.Body.String())
	}

	// 5. Réception de 2 lots PF en chambre froide + libération + allocation FEFO
	currentUser = activeUser
	expSoon := time.Now().UTC().AddDate(0, 8, 0).Format("2006-01-02")  // +8 mois (respecte 180j, doit sortir 1er en FEFO)
	expLater := time.Now().UTC().AddDate(1, 6, 0).Format("2006-01-02") // +18 mois

	for _, lot := range []struct {
		num, exp string
		qty      float64
	}{{"LOT-LATER", expLater, 100}, {"LOT-SOON", expSoon, 50}} {
		b, _ := json.Marshal(map[string]any{
			"item_id": pfItem.ID, "location_id": coldLocID, "lot_number": lot.num,
			"quantity": lot.qty, "unit_cost_dzd": 1200.0, "expiry_date": lot.exp,
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/stock/receipts", bytes.NewReader(b)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("receipt %s failed: %d %s", lot.num, rec.Code, rec.Body.String())
		}
	}
	// Libérer les 2 lots (avec released_at) pour tester l'allocation FEFO
	_, _ = db.Pool.Exec(ctx, `UPDATE stock_lots SET status = 'LIBERE', released_by = $3, released_at = NOW() WHERE organization_id = $1 AND item_id = $2`, orgID, pfItem.ID, pdtID)

	allocBody, _ := json.Marshal(map[string]any{"item_id": pfItem.ID, "quantity": 30, "min_shelf_life_days": 180, "wilaya_code": "31"})
	recAlloc := httptest.NewRecorder()
	r.ServeHTTP(recAlloc, httptest.NewRequest(http.MethodPost, "/api/v1/stock/allocate", bytes.NewReader(allocBody)))
	if recAlloc.Code != http.StatusOK || !bytes.Contains(recAlloc.Body.Bytes(), []byte(`"LOT-SOON"`)) {
		t.Fatalf("FEFO should allocate LOT-SOON first, got %d: %s", recAlloc.Code, recAlloc.Body.String())
	}

	// 6. Excursion T°C en chambre froide (12.4°C > 8°C) -> BLOQUE_EXCURSION + Déviation eQMS auto
	tempBody, _ := json.Marshal(map[string]any{
		"location_id": coldLocID, "source": "csv",
		"csv_data": "sensor_id,temperature_c\nSONDE-CF1,5.2\nSONDE-CF1,12.4\n",
	})
	recTemp := httptest.NewRecorder()
	r.ServeHTTP(recTemp, httptest.NewRequest(http.MethodPost, "/api/v1/stock/temperature/import", bytes.NewReader(tempBody)))
	if recTemp.Code != http.StatusOK {
		t.Fatalf("temperature import failed: %d %s", recTemp.Code, recTemp.Body.String())
	}
	var tempResp struct {
		ExcursionDetected bool    `json:"excursion_detected"`
		ExcursionID       string  `json:"excursion_id"`
		AffectedLots      int64   `json:"affected_lots"`
		EQMSDeviationID   *string `json:"eqms_deviation_id"`
	}
	_ = json.Unmarshal(recTemp.Body.Bytes(), &tempResp)
	if !tempResp.ExcursionDetected || tempResp.AffectedLots < 2 || tempResp.EQMSDeviationID == nil {
		t.Fatalf("expected excursion + >=2 blocked lots + auto eQMS deviation, got %+v", tempResp)
	}

	// 6b. Résolution PDT bloquée (412) tant que la déviation eQMS n'est pas investiguée, puis 200 après évaluation
	currentUser = pdtUser
	resBody, _ := json.Marshal(map[string]any{
		"password": pdtPass, "target_lot_status": "LIBERE", "resolution_notes": "Stabilité confirmée < 2h à 12.4°C",
	})
	recResBlocked := httptest.NewRecorder()
	r.ServeHTTP(recResBlocked, httptest.NewRequest(http.MethodPost, "/api/v1/stock/excursions/"+tempResp.ExcursionID+"/resolve", bytes.NewReader(resBody)))
	if recResBlocked.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 before eQMS deviation investigation, got %d: %s", recResBlocked.Code, recResBlocked.Body.String())
	}

	_, _ = db.Pool.Exec(ctx, `UPDATE eqms_deviations SET status = 'investigation', impact_assessment = 'Impact nul confirmé' WHERE id = $1`, *tempResp.EQMSDeviationID)
	recResOk := httptest.NewRecorder()
	r.ServeHTTP(recResOk, httptest.NewRequest(http.MethodPost, "/api/v1/stock/excursions/"+tempResp.ExcursionID+"/resolve", bytes.NewReader(resBody)))
	if recResOk.Code != http.StatusOK {
		t.Fatalf("expected 200 after eQMS investigation, got %d: %s", recResOk.Code, recResOk.Body.String())
	}
}

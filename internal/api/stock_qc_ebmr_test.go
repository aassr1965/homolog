package api

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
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

func TestJalon383_QCSamplingCoAAndEBMRWorkflow(t *testing.T) {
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
	analystID := uuid.New()
	pdtID := uuid.New()
	sharedPass := "PharmaSign2026!"
	passHash, err := auth.HashPassword(sharedPass, nil)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, legal_name, slug, eqms_override, stock_override)
		VALUES ($1, 'Labo Test eBMR 3.8.3', $2, TRUE, TRUE)
	`, orgID, "wms383-"+orgID.String()[:8])
	if err != nil {
		t.Fatalf("insert org: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	}()

	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
			($1, $3, $4, $6, 'Samia', 'Analyste CQ', 'analyste_cq', TRUE),
			($2, $3, $5, $6, 'Dr. Karim', 'PDT', 'directeur_technique', TRUE)
	`, analystID, pdtID, orgID, "cq-"+analystID.String()[:8]+"@test.dz", "pdt-"+pdtID.String()[:8]+"@test.dz", passHash)
	if err != nil {
		t.Fatalf("insert users: %v", err)
	}

	saasRepo := repository.NewSaaSRepository(db.Pool)
	handler := NewStockHandler(db.Pool, saasRepo, audit.NewService(db.Pool), &config.Config{})

	analystUser := &auth.SessionUser{
		UserID:         analystID,
		OrganizationID: orgID,
		Email:          "cq@test.dz",
		Role:           string(domain.RoleAnalysteCQ),
		Permissions: []string{
			string(domain.PermStockView),
			string(domain.PermStockCQ),
			string(domain.PermStockOperate),
			string(domain.PermStockDispense),
		},
	}
	pdtUser := &auth.SessionUser{
		UserID:         pdtID,
		OrganizationID: orgID,
		Email:          "pdt@test.dz",
		Role:           string(domain.RoleDirecteurTechnique),
		Permissions: []string{
			string(domain.PermStockView),
			string(domain.PermStockReleasePDT),
			string(domain.PermStockDispense),
			string(domain.PermStockOperate),
		},
	}

	currentUser := analystUser
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, currentUser)))
		})
	})
	r.Post("/api/v1/stock/init-default-zones", handler.InitDefaultZones)
	r.Post("/api/v1/stock/items", handler.CreateItem)
	r.Post("/api/v1/stock/receipts", handler.ReceiveStock)
	r.Post("/api/v1/stock/qc/samples", handler.CreateQCSample)
	r.Put("/api/v1/stock/qc/samples/{id}/results", handler.SubmitQCResults)
	r.Post("/api/v1/stock/qc/samples/{id}/release", handler.ReleaseQCLotPDT)
	r.Get("/api/v1/stock/qc/samples/{id}/coa", handler.GetCoA)
	r.Post("/api/v1/stock/boms", handler.CreateBOM)
	r.Get("/api/v1/stock/boms", handler.ListBOMs)
	r.Post("/api/v1/stock/production-orders", handler.CreateProductionOrder)
	r.Get("/api/v1/stock/production-orders", handler.ListProductionOrders)
	r.Post("/api/v1/stock/production-orders/{id}/line-clearance", handler.SignLineClearance)
	r.Post("/api/v1/stock/production-orders/{id}/weigh", handler.RecordWeighing)
	r.Post("/api/v1/stock/production-orders/{id}/complete", handler.CompleteProductionOrder)
	r.Get("/api/v1/stock/lots/{id}/genealogy", handler.GetLotGenealogy)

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

	// 1. Initialisation des 6 zones BPF par défaut
	if rr := call(http.MethodPost, "/api/v1/stock/init-default-zones", nil); rr.Code != http.StatusOK {
		t.Fatalf("init zones status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 2. Création des articles : 1 MP_API (Paracétamol) et 1 PF (Comprimés 500mg)
	rr := call(http.MethodPost, "/api/v1/stock/items", map[string]any{
		"item_code":       "MP-PARA-01",
		"name_fr":         "Paracétamol Poudre API",
		"category":        "MP_API",
		"unit_of_measure": "kg",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create MP item status=%d body=%s", rr.Code, rr.Body.String())
	}
	var mpItemResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &mpItemResp)
	mpItemID := mpItemResp["id"].(string)

	rr = call(http.MethodPost, "/api/v1/stock/items", map[string]any{
		"item_code":       "PF-PARA-500",
		"name_fr":         "Paracétamol 500 mg Boîte/16",
		"category":        "PF",
		"unit_of_measure": "boite",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create PF item status=%d body=%s", rr.Code, rr.Body.String())
	}
	var pfItemResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &pfItemResp)
	pfItemID := pfItemResp["id"].(string)

	// 3. Réception MP_API en quarantaine avec 9 fûts SSCC (100 kg à 1200 DZD/kg)
	containers := make([]map[string]any, 0, 9)
	for i := 1; i <= 9; i++ {
		containers = append(containers, map[string]any{
			"sscc":            "36130000000000000" + string(rune('0'+i)),
			"container_type":  "fut",
			"gross_weight_kg": 12.0,
			"tare_weight_kg":  0.8889,
			"net_quantity":    11.1111,
		})
	}
	rr = call(http.MethodPost, "/api/v1/stock/receipts", map[string]any{
		"item_id":       mpItemID,
		"lot_number":    "LOT-MP-2026-01",
		"quantity":      100.0,
		"unit_cost_dzd": 1200.0,
		"expiry_date":   "2028-12-31",
		"containers":    containers,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("receive MP status=%d body=%s", rr.Code, rr.Body.String())
	}
	var recResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &recResp)
	mpLotID := recResp["lot_id"].(string)

	// 4. Prélèvement CQ sur les 9 fûts : ceil(sqrt(9)) + 1 = 4 fûts à prélever, déduction de 0.5 kg
	rr = call(http.MethodPost, "/api/v1/stock/qc/samples", map[string]any{
		"lot_id":     mpLotID,
		"sample_qty": 0.5,
		"notes":      "Prélèvement BPF 9 fûts",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create QC sample status=%d body=%s", rr.Code, rr.Body.String())
	}
	var sampleResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &sampleResp)
	sampleID := sampleResp["id"].(string)
	if int(sampleResp["containers_to_sample"].(float64)) != 4 {
		t.Fatalf("attendu containers_to_sample=4 pour 9 fûts, reçu %v", sampleResp["containers_to_sample"])
	}

	// 5. Saisie résultats analytiques par Analyste CQ : Titre 95%, Humidité 5%
	potency := 95.0
	moisture := 5.0
	rr = call(http.MethodPut, "/api/v1/stock/qc/samples/"+sampleID+"/results", map[string]any{
		"analytical_results": []map[string]any{
			{"parameter": "Dosage HPLC", "spec": "94.0-101.0%", "result": "95.0%", "status": "CONFORME"},
			{"parameter": "Perte à la dessiccation", "spec": "<= 6.0%", "result": "5.0%", "status": "CONFORME"},
		},
		"cq_conclusion": "CONFORME",
		"cq_notes":      "Conforme Ph. Eur.",
		"potency_pct":   potency,
		"moisture_pct":  moisture,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("submit QC results status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 6. Contrôle SoD : l'Analyste CQ ne peut PAS libérer le même échantillon (HTTP 403)
	rr = call(http.MethodPost, "/api/v1/stock/qc/samples/"+sampleID+"/release", map[string]any{
		"decision": "LIBERE",
		"reason":   "Auto-libération interdite",
		"password": sharedPass,
	})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("SoD analyst release devrait être 403, reçu %d body=%s", rr.Code, rr.Body.String())
	}

	// 7. Libération PDT (21 CFR Part 11) + CoA scellé SHA-256
	currentUser = pdtUser
	rr = call(http.MethodPost, "/api/v1/stock/qc/samples/"+sampleID+"/release", map[string]any{
		"decision": "LIBERE",
		"reason":   "Libération conforme Pharmacopée",
		"password": sharedPass,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("PDT release status=%d body=%s", rr.Code, rr.Body.String())
	}
	var relResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &relResp)
	if relResp["coa_sha256"] == "" || relResp["coa_number"] == "" {
		t.Fatalf("CoA SHA-256 ou numéro manquant : %v", relResp)
	}

	// Vérification GET CoA
	rr = call(http.MethodGet, "/api/v1/stock/qc/samples/"+sampleID+"/coa", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get CoA status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 8. Création BOM versionnée (1000 boîtes nécessitent 10 kg MP avec correction titre/humidité +/- 2%)
	rr = call(http.MethodPost, "/api/v1/stock/boms", map[string]any{
		"bom_code":        "BOM-PARA-500",
		"target_item_id":  pfItemID,
		"version":         "1.0",
		"batch_size":      1000.0,
		"unit_of_measure": "boite",
		"lines": []map[string]any{
			{
				"component_item_id":        mpItemID,
				"theoretical_qty":          10.0,
				"unit_of_measure":          "kg",
				"tolerance_pct":            2.0,
				"apply_potency_correction": true,
			},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create BOM status=%d body=%s", rr.Code, rr.Body.String())
	}
	var bomResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &bomResp)
	bomID := bomResp["id"].(string)
	bomLines := bomResp["lines"].([]any)
	bomLineID := bomLines[0].(map[string]any)["id"].(string)

	// 9. Création Ordre de Fabrication pour 1000 boîtes
	rr = call(http.MethodPost, "/api/v1/stock/production-orders", map[string]any{
		"order_code":        "OF-2026-001",
		"bom_id":            bomID,
		"target_lot_number": "LOT-PF-2026-001",
		"planned_qty":       1000.0,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create PO status=%d body=%s", rr.Code, rr.Body.String())
	}
	var poResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &poResp)
	poID := poResp["id"].(string)

	// 10. Blocage Pesée avant Vide de Ligne (HTTP 412 Precondition Failed)
	rr = call(http.MethodPost, "/api/v1/stock/production-orders/"+poID+"/weigh", map[string]any{
		"bom_line_id":   bomLineID,
		"source_lot_id": mpLotID,
		"net_weight":    11.0803,
	})
	if rr.Code != http.StatusPreconditionFailed {
		t.Fatalf("pesée avant vide de ligne doit retourner 412, reçu %d body=%s", rr.Code, rr.Body.String())
	}

	// 11. Signature Vide de Ligne (Line Clearance 21 CFR Part 11)
	rr = call(http.MethodPost, "/api/v1/stock/production-orders/"+poID+"/line-clearance", map[string]any{
		"line_name": "Ligne Compression L1",
		"checklist_items": []map[string]any{
			{"label": "Absence de reliquats lot précédent", "passed": true},
			{"label": "Nettoyage validé & étiquette PROPRE", "passed": true},
		},
		"all_passed": true,
		"password":   sharedPass,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("line clearance status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 12. Pesée hors tolérance rejetée (HTTP 422) : cible corrigée = 10 / (0.95 * 0.95) = 11.0803 kg
	rr = call(http.MethodPost, "/api/v1/stock/production-orders/"+poID+"/weigh", map[string]any{
		"bom_line_id":   bomLineID,
		"source_lot_id": mpLotID,
		"net_weight":    10.0, // écart ~9.7% > 2%
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("pesée hors tolérance doit retourner 422, reçu %d body=%s", rr.Code, rr.Body.String())
	}

	// 13. Pesée conforme (11.0803 kg dans la tolérance +/- 2%)
	rr = call(http.MethodPost, "/api/v1/stock/production-orders/"+poID+"/weigh", map[string]any{
		"bom_line_id":   bomLineID,
		"source_lot_id": mpLotID,
		"gross_weight":  11.5803,
		"tare_weight":   0.5,
		"net_weight":    11.0803,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("pesée conforme status=%d body=%s", rr.Code, rr.Body.String())
	}
	var weighResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &weighResp)
	if math.Abs(weighResp["corrected_target_qty"].(float64)-11.0803) > 0.001 {
		t.Fatalf("cible corrigée attendue 11.0803, reçue %v", weighResp["corrected_target_qty"])
	}

	// 14. Clôture OF (980 boîtes produites) -> Lot PF créé en QUARANTAINE + Généalogie + Coût exact
	rr = call(http.MethodPost, "/api/v1/stock/production-orders/"+poID+"/complete", map[string]any{
		"actual_yield_qty": 980.0,
		"expiry_date":      "2029-12-31",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("complete PO status=%d body=%s", rr.Code, rr.Body.String())
	}
	var compResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &compResp)
	if compResp["produced_lot_status"] != "QUARANTAINE" {
		t.Fatalf("lot PF doit être en QUARANTAINE, reçu %v", compResp["produced_lot_status"])
	}
	if int(compResp["genealogy_links"].(float64)) != 1 {
		t.Fatalf("attendu 1 lien de généalogie, reçu %v", compResp["genealogy_links"])
	}
	if math.Abs(compResp["yield_pct"].(float64)-98.0) > 0.01 {
		t.Fatalf("rendement attendu 98.0%%, reçu %v", compResp["yield_pct"])
	}
	// Coût total = 11.0803 kg * 1200 DZD = 13296.36 DZD
	if math.Abs(compResp["total_cost_dzd"].(float64)-13296.36) > 0.02 {
		t.Fatalf("coût total attendu ~13296.36 DZD, reçu %v", compResp["total_cost_dzd"])
	}
	pfLotID := compResp["produced_lot_id"].(string)

	// 15. Vérification de l'arbre de généalogie du lot PF
	rr = call(http.MethodGet, "/api/v1/stock/lots/"+pfLotID+"/genealogy", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get genealogy status=%d body=%s", rr.Code, rr.Body.String())
	}
	var genResp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &genResp)
	parents := genResp["parents"].([]any)
	if len(parents) != 1 {
		t.Fatalf("attendu 1 parent dans la généalogie du lot PF, reçu %d", len(parents))
	}
}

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
	"homolog/internal/database"
	"homolog/internal/domain"
)

func TestCalculateFrDCE02SamplingAllRoutes(t *testing.T) {
	cases := []struct {
		name           string
		req            DCESamplingRequest
		wantLabelPart  string
		wantResultPart string
		minControls    int
	}{
		{
			name:           "ophtalmique_unidose_grand_lot",
			req:            DCESamplingRequest{GalenicRoute: "ophtalmique", LotSize: 1000, IsSingleDose: true},
			wantLabelPart:  "Ophtalmique",
			wantResultPart: "20 unidoses",
			minControls:    2,
		},
		{
			name:           "locale_sterile",
			req:            DCESamplingRequest{GalenicRoute: "locale", LotSize: 500, IsSingleDose: true, IsSterile: true},
			wantLabelPart:  "Locale",
			wantResultPart: "30 unidoses",
			minControls:    3,
		},
		{
			name:           "rectale_sa_below_2pc",
			req:            DCESamplingRequest{GalenicRoute: "rectale", LotSize: 500, ActiveBelow2Pc: true},
			wantLabelPart:  "Rectale",
			wantResultPart: "13 à 30 unités",
			minControls:    4,
		},
		{
			name:           "nasale_unidose",
			req:            DCESamplingRequest{GalenicRoute: "nasale", LotSize: 300, IsSingleDose: true},
			wantLabelPart:  "Nasale",
			wantResultPart: "30 unidoses",
			minControls:    3,
		},
		{
			name:           "parenterale_lt_25ml",
			req:            DCESamplingRequest{GalenicRoute: "parenterale", LotSize: 2000, IsSingleDose: true, VolumeML: 5},
			wantLabelPart:  "Parentérale",
			wantResultPart: "100 récipients",
			minControls:    4,
		},
		{
			name:           "parenterale_ge_25ml",
			req:            DCESamplingRequest{GalenicRoute: "parenterale", LotSize: 2000, IsSingleDose: false, VolumeML: 50},
			wantLabelPart:  "Parentérale",
			wantResultPart: "10 récipients",
			minControls:    4,
		},
		{
			name:           "orale_liquide",
			req:            DCESamplingRequest{GalenicRoute: "orale_liquide", LotSize: 1000},
			wantLabelPart:  "Orale Liquide",
			wantResultPart: "30 doses",
			minControls:    2,
		},
		{
			name:           "orale_solide_small_mass",
			req:            DCESamplingRequest{GalenicRoute: "orale_solide", LotSize: 10000, UnitMassG: 0.500},
			wantLabelPart:  "Orale Solide",
			wantResultPart: "0,650 g",
			minControls:    5,
		},
		{
			name:           "inhalation",
			req:            DCESamplingRequest{GalenicRoute: "inhalation", LotSize: 500},
			wantLabelPart:  "Inhalation",
			wantResultPart: "20 doses",
			minControls:    2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CalculateFrDCE02Sampling(tc.req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(res.GalenicLabel, tc.wantLabelPart) {
				t.Errorf("GalenicLabel = %q, want substring %q", res.GalenicLabel, tc.wantLabelPart)
			}
			if !strings.Contains(res.RecommendedTotal, tc.wantResultPart) {
				t.Errorf("RecommendedTotal = %q, want substring %q", res.RecommendedTotal, tc.wantResultPart)
			}
			if len(res.Controls) < tc.minControls {
				t.Errorf("len(Controls) = %d, want >= %d", len(res.Controls), tc.minControls)
			}
			if !strings.Contains(res.SummaryForESREG05, "Fr-DCE02-F/V01") {
				t.Errorf("SummaryForESREG05 missing standard ref: %q", res.SummaryForESREG05)
			}
		})
	}

	if _, err := CalculateFrDCE02Sampling(DCESamplingRequest{GalenicRoute: "voie_inconnue"}); err == nil {
		t.Fatalf("expected error for invalid galenic route")
	}
}

func TestJalon211DCECompletionEndpoints(t *testing.T) {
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

	var orgID, userID uuid.UUID
	var userEmail string
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatalf("organisation introuvable: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT id, email FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&userID, &userEmail); err != nil {
		t.Fatalf("utilisateur introuvable: %v", err)
	}

	// Sauvegarder et restaurer les champs LCQ initiaux de l'organisation
	var prevLCQNum *string
	var prevLCQDate any
	_ = db.Pool.QueryRow(ctx, `SELECT lcq_validation_number, lcq_validation_date FROM organizations WHERE id = $1`, orgID).Scan(&prevLCQNum, &prevLCQDate)
	defer func() {
		_, _ = db.Pool.Exec(ctx, `UPDATE organizations SET lcq_validation_number = $2, lcq_validation_date = $3 WHERE id = $1`, orgID, prevLCQNum, prevLCQDate)
	}()

	handler := NewLotReleaseHandler(db.Pool, audit.NewService(db.Pool), nil, nil, nil)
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
	r.Get("/api/v1/lot-releases/lcq-settings", handler.GetLCQSettings)
	r.Put("/api/v1/lot-releases/lcq-settings", handler.UpdateLCQSettings)
	r.Get("/api/v1/lot-releases/checklist-preview", handler.GetLotChecklistPreview)
	r.Post("/api/v1/lot-releases/sampling-calc", handler.CalculateDCESampling)
	r.Get("/api/v1/lot-releases", handler.ListLotReleases)
	r.Post("/api/v1/lot-releases", handler.CreateLotRelease)
	r.Get("/api/v1/lot-releases/{id}/es-reg-05", handler.RenderESREG05HTML)

	// 1. Mémorisation du référentiel LCQ
	putBody := bytes.NewBufferString(`{"lcq_validation_number":"DEC-ANPP-LCQ-2026-088","lcq_validation_date":"2026-04-15"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/lot-releases/lcq-settings", putBody)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT lcq-settings = %d (%s)", w.Code, w.Body.String())
	}

	// Vérifier GET lcq-settings
	req = httptest.NewRequest(http.MethodGet, "/api/v1/lot-releases/lcq-settings", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "DEC-ANPP-LCQ-2026-088") {
		t.Fatalf("GET lcq-settings = %d (%s)", w.Code, w.Body.String())
	}

	// 2. Checklist intelligente avant tout lot pour cette DE -> PREMIER_LOT (DCE-06/07/08 requis)
	testDERef := "DE-TEST-" + uuid.New().String()[:8]
	req = httptest.NewRequest(http.MethodGet, "/api/v1/lot-releases/checklist-preview?homologation_or_de_ref="+testDERef, nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET checklist-preview (1st) = %d (%s)", w.Code, w.Body.String())
	}
	var chk1 struct {
		Mode                string           `json:"mode"`
		IsFirstMarketedLot  bool             `json:"is_first_marketed_lot"`
		LCQValidationNumber string           `json:"lcq_validation_number"`
		Items               []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &chk1); err != nil {
		t.Fatalf("decode chk1: %v", err)
	}
	if chk1.Mode != "PREMIER_LOT" || !chk1.IsFirstMarketedLot || chk1.LCQValidationNumber != "DEC-ANPP-LCQ-2026-088" {
		t.Fatalf("unexpected chk1: %+v", chk1)
	}

	// 3. Création d'un lot avec chaîne du froid en excursion (+9.5°C > +8°C), sans LCQ explicite ni flag 1er lot (auto-détectés)
	tMin, tMax := 1.8, 9.5
	lotReq := domain.CreateImportLotReleaseRequest{
		ProductKind:              "pp",
		CommercialName:           "SANAD-INSULINE 100 UI/mL",
		LotNumber:                "LOT-2026-COLD-01",
		HomologationOrDERef:      testDERef,
		QCSite:                   "LCQ Alger Centre",
		IsFirstMarketedLot:       false,
		GalenicRoute:             "parenterale",
		LotSize:                  5000,
		CalculatedSamplesSummary: "[Fr-DCE02-F/V01] Voie Parentérale — >= 20 unidoses + 100 récipients",
		ColdChainRequired:        true,
		SealNumber:               "SC-LNCPP-9901",
		DataloggerRef:            "DL-TEMP-4421",
		TempMinC:                 &tMin,
		TempMaxC:                 &tMax,
		LNCPPReceiptRef:          "BO-LNCPP-2026-771",
	}
	rawLot, _ := json.Marshal(lotReq)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/lot-releases", bytes.NewReader(rawLot))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST lot-releases = %d (%s)", w.Code, w.Body.String())
	}
	var created domain.ImportLotRelease
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created lot: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM import_lot_releases WHERE id = $1`, created.ID)
	}()

	if !created.IsFirstMarketedLot {
		t.Fatalf("expected auto-detected IsFirstMarketedLot=true for first lot of DE ref")
	}
	if !created.TempExcursion {
		t.Fatalf("expected TempExcursion=true for +1.8..+9.5°C on cold chain")
	}
	if created.LCQValidationNumber != "DEC-ANPP-LCQ-2026-088" {
		t.Fatalf("expected auto-filled LCQValidationNumber, got %q", created.LCQValidationNumber)
	}

	// 4. Checklist intelligente après création du 1er lot -> ROUTINE (DCE-06/07/08 non requis)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/lot-releases/checklist-preview?homologation_or_de_ref="+testDERef, nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET checklist-preview (routine) = %d (%s)", w.Code, w.Body.String())
	}
	var chk2 struct {
		Mode               string `json:"mode"`
		IsFirstMarketedLot bool   `json:"is_first_marketed_lot"`
		PriorLotsCount     int    `json:"prior_lots_count"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &chk2)
	if chk2.Mode != "ROUTINE" || chk2.IsFirstMarketedLot || chk2.PriorLotsCount < 1 {
		t.Fatalf("expected ROUTINE mode with prior_lots_count>=1, got %+v", chk2)
	}

	// 5. Rendu HTML du Bordereau ES-REG-05
	req = httptest.NewRequest(http.MethodGet, "/api/v1/lot-releases/"+created.ID.String()+"/es-reg-05", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET es-reg-05 = %d (%s)", w.Code, w.Body.String())
	}
	htmlBody := w.Body.String()
	for _, needle := range []string{"ES-REG-05", "1er Lot Commercialisé", "SC-LNCPP-9901", "DL-TEMP-4421", "DEC-ANPP-LCQ-2026-088", "EXCURSION THERMIQUE SIGNALÉE"} {
		if !strings.Contains(htmlBody, needle) {
			t.Errorf("ES-REG-05 HTML missing %q", needle)
		}
	}
}

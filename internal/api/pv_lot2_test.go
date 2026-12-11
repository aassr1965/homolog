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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
)

func TestPVLot2DeadlinesBPPVv2(t *testing.T) {
	dlp := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if got := ComputePSURDueDate("PBRER_PSUR", dlp, 6); got != dlp.AddDate(0, 0, 70) {
		t.Fatalf("PSUR 6m due = %v, want +70d", got)
	}
	if got := ComputePSURDueDate("PBRER_PSUR", dlp, 36); got != dlp.AddDate(0, 0, 90) {
		t.Fatalf("PSUR 36m due = %v, want +90d", got)
	}
	if got := ComputePSURDueDate("DSUR_MIPH", dlp, 12); got != dlp.AddDate(0, 0, 60) {
		t.Fatalf("DSUR due = %v, want +60d", got)
	}

	// Mercredi 2026-06-03 + 5 jours ouvrables algériens (Jeu 4, Dim 7, Lun 8, Mar 9, Mer 10) => 2026-06-10
	wed := time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC)
	pseDue := ComputeSignalOrEventDueDate("PSE_ESI", wed)
	if pseDue == nil || pseDue.Format("2006-01-02") != "2026-06-10" {
		t.Fatalf("PSE +5 Algerian business days = %v, want 2026-06-10", pseDue)
	}
	sigDue := ComputeSignalOrEventDueDate("SIGNAL", wed)
	if sigDue == nil || *sigDue != wed.AddDate(0, 0, 45) {
		t.Fatalf("SIGNAL due = %v, want +45d", sigDue)
	}
	passDue := ComputeSignalOrEventDueDate("PASS_STUDY", wed)
	if passDue == nil || *passDue != wed.AddDate(1, 0, 0) {
		t.Fatalf("PASS due = %v, want +12m", passDue)
	}
}

func TestPVLot2Endpoints(t *testing.T) {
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

	h := NewPVHandler(db.Pool, audit.NewService(db.Pool))
	sessUser := &auth.SessionUser{UserID: userID, OrganizationID: orgID, Email: userEmail, Role: "directeur_technique"}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, sessUser)))
		})
	})
	r.Get("/api/v1/pv/rmp", h.ListRMPs)
	r.Post("/api/v1/pv/rmp", h.CreateRMP)
	r.Get("/api/v1/pv/psur", h.ListPSURs)
	r.Post("/api/v1/pv/psur", h.CreatePSUR)
	r.Get("/api/v1/pv/psur/{id}/print", h.RenderPSURHTML)
	r.Get("/api/v1/pv/signals", h.ListSignalsAndEvents)
	r.Post("/api/v1/pv/signals", h.CreateSignalOrEvent)
	r.Get("/api/v1/pv/signals/{id}/dhpc-print", h.RenderDHPCHTML)

	// 1. PGR : rejet MMR < 60j avant diffusion
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/rmp", bytes.NewBufferString(`{"product_name":"P1","has_mmrs":true,"mmr_bilingual_ar_fr":true,"mmr_cnpm_deposit_date":"2026-06-01","mmr_planned_diff_date":"2026-06-20"}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for MMR <60d, got %d", w.Code)
	}

	// PGR : rejet PPG prescription > 30j
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/rmp", bytes.NewBufferString(`{"product_name":"P1","has_ppg":true,"ppg_max_prescription_days":45,"ppg_pregnancy_followup_months":3}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for PPG >30d, got %d", w.Code)
	}

	// PGR valide + PPG + Triangle Noir ▼ (5 ans)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/rmp", bytes.NewBufferString(`{"product_name":"SANAD-ISO 20mg","cnpm_model_type":"PRESENTATION_ALGERIENNE","has_mmrs":true,"mmr_bilingual_ar_fr":true,"mmr_cnpm_deposit_date":"2026-06-01","mmr_planned_diff_date":"2026-08-15","has_ppg":true,"ppg_max_prescription_days":30,"ppg_pregnancy_followup_months":3,"is_black_triangle":true,"black_triangle_start_date":"2026-01-01"}`)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "2031-01-01") {
		t.Fatalf("POST rmp = %d (%s)", w.Code, w.Body.String())
	}
	var rmpResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &rmpResp)
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM pv_rmp_records WHERE id = $1`, rmpResp.ID) }()

	// 2. PBRER/PSUR 36 mois (DLP + 90j) & ES-PV-04
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/psur", bytes.NewBufferString(`{"report_kind":"PBRER_PSUR","product_name":"SANAD-CARDIO 50mg","interval_months":36,"dlp_date":"2026-06-01","algeria_annex_completed":true,"sections_completed_count":20}`)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "2026-08-30") {
		t.Fatalf("POST psur = %d (%s)", w.Code, w.Body.String())
	}
	var psurResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &psurResp)
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM pv_psur_records WHERE id = $1`, psurResp.ID) }()

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/psur/"+psurResp.ID+"/print", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ES-PV-04") {
		t.Fatalf("GET psur/print = %d", w.Code)
	}

	// 3. DHPC : rejet si version arabe manquante
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/signals", bytes.NewBufferString(`{"record_type":"DHPC","product_name":"SANAD-MAB","title":"Alerte","dhpc_text_fr":"Texte FR seul"}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for DHPC without Arabic text, got %d", w.Code)
	}

	// DHPC bilingue AR+FR valide & ES-PV-05
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/pv/signals", bytes.NewBufferString(`{"record_type":"DHPC","product_name":"SANAD-MAB","title":"Risque hépatique","dhpc_text_fr":"Information importante de sécurité","dhpc_text_ar":"معلومة هامة حول اليقظة الصيدلانية","cnpm_validated":true}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST dhpc = %d (%s)", w.Code, w.Body.String())
	}
	var dhpcResp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &dhpcResp)
	defer func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM pv_signals_pse_dhpc WHERE id = $1`, dhpcResp.ID) }()

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/pv/signals/"+dhpcResp.ID+"/dhpc-print", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ES-PV-05") || !strings.Contains(w.Body.String(), "النسخة العربية") {
		t.Fatalf("GET dhpc-print = %d", w.Code)
	}
}

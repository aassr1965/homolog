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
	"homolog/internal/repository"
	"homolog/internal/storage"
)

func TestCopilotJalon31EndToEnd(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://homolog:homolog_secret_2026@localhost:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dsn)
	if err != nil {
		t.Skipf("PostgreSQL indisponible pour test Copilote IA : %v", err)
	}
	defer db.Close()

	// Créer un compte SaaS, un abonnement (ai_assistant_enabled=false) et une organisation dédiée
	acctID := uuid.New()
	orgID := uuid.New()
	pdtID := uuid.New()
	makerID := uuid.New()
	slug := "labo-copilot-" + orgID.String()[:8]
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO saas_accounts (id, group_name, contract_ref, billing_email, plan_code, status)
		VALUES ($1, 'Groupe Copilote Test', $2, $3, 'core_rim', 'active')
	`, acctID, "CTR-AI-"+orgID.String()[:6], "billing-"+orgID.String()[:6]+"@test.dz"); err != nil {
		t.Fatalf("création saas_account: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
		_, _ = db.Pool.Exec(ctx, `DELETE FROM saas_accounts WHERE id = $1`, acctID)
	}()

	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO subscriptions (saas_account_id, plan_code, status, eqms_enabled, ai_assistant_enabled, fts_enabled, expires_at)
		VALUES ($1, 'core_rim', 'active', true, false, true, NOW() + INTERVAL '1 year')
	`, acctID); err != nil {
		t.Fatalf("création subscription: %v", err)
	}

	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name, saas_account_id)
		VALUES ($1, $2, 'Labo Copilote IA Test', 'MIPH-AI-2026', 'Dr. PDT Copilote', $3)
	`, orgID, slug, acctID); err != nil {
		t.Fatalf("création org: %v", err)
	}

	passHash, _ := auth.HashPassword("TestCopilot2026!", nil)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES
			($1, $3, $4, $6, 'Dr', 'PDT', 'directeur_technique', true),
			($2, $3, $5, $6, 'Karim', 'Maker', 'responsable_affaires_reglementaires', true)
	`, pdtID, makerID, orgID, "pdt-"+orgID.String()[:6]+"@test.dz", "maker-"+orgID.String()[:6]+"@test.dz", passHash)
	if err != nil {
		t.Fatalf("création users: %v", err)
	}

	tmpDir := t.TempDir()
	casStore, err := storage.NewLocalCASStorage(tmpDir)
	if err != nil {
		t.Fatalf("CAS storage: %v", err)
	}
	gedRepo := repository.NewGEDRepository(db.Pool)
	auditSvc := audit.NewService(db.Pool)
	handler := NewCopilotHandler(db.Pool, auditSvc, gedRepo, casStore, []byte("test-secret-key-32-bytes-minimum"))

	r := chi.NewRouter()
	aiFlag := RequireFeatureFlag(db.Pool, "ai_assistant")
	r.With(aiFlag).Get("/api/v1/copilot/settings", handler.GetSettings)
	r.With(aiFlag).Put("/api/v1/copilot/settings", handler.UpdateSettings)
	r.With(aiFlag).Get("/api/v1/copilot/generations", handler.ListGenerations)
	r.With(aiFlag).Get("/api/v1/copilot/glossary", handler.GetGlossary)
	r.With(aiFlag).Post("/api/v1/copilot/draft", handler.GenerateDraft)
	r.With(aiFlag).Post("/api/v1/copilot/sop", handler.GenerateSOP)
	r.With(aiFlag).Post("/api/v1/copilot/generations/{id}/save-ged", handler.SaveGenerationToGED)
	r.With(aiFlag).Post("/api/v1/copilot/coherence-audit", handler.RunCoherenceAudit)
	r.With(aiFlag).Post("/api/v1/copilot/translate", handler.TranslateMedical)

	pdtUser := &auth.SessionUser{UserID: pdtID, OrganizationID: orgID, Role: string(domain.RoleDirecteurTechnique)}
	makerUser := &auth.SessionUser{UserID: makerID, OrganizationID: orgID, Role: string(domain.RoleResponsableAffairesReg)}

	doReq := func(method, path string, body any, u *auth.SessionUser) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req = req.WithContext(context.WithValue(req.Context(), UserContextKey, u))
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, req)
		return rr
	}

	// 1. Gating commercial : lorsque ai_assistant_enabled = false, HTTP 403 obligatoire
	rrBlocked := doReq(http.MethodGet, "/api/v1/copilot/settings", nil, pdtUser)
	if rrBlocked.Code != http.StatusForbidden {
		t.Fatalf("attendu HTTP 403 quand ai_assistant_enabled=false, obtenu %d (%s)", rrBlocked.Code, rrBlocked.Body.String())
	}

	// Activer l'option commerciale Copilote IA
	if _, err := db.Pool.Exec(ctx, `UPDATE subscriptions SET ai_assistant_enabled = true WHERE saas_account_id = $1`, acctID); err != nil {
		t.Fatalf("activation ai_assistant_enabled: %v", err)
	}

	// 2. Gouvernance Souveraineté : Maker interdit (403), PDT autorisé (200)
	if rr := doReq(http.MethodPut, "/api/v1/copilot/settings", map[string]any{"sovereign_only": true}, makerUser); rr.Code != http.StatusForbidden {
		t.Fatalf("Maker ne doit pas pouvoir modifier la gouvernance IA : attendu 403, obtenu %d", rr.Code)
	}
	if rr := doReq(http.MethodPut, "/api/v1/copilot/settings", map[string]any{"sovereign_only": true, "cloud_consent_granted": false}, pdtUser); rr.Code != http.StatusOK {
		t.Fatalf("PDT gouvernance IA échouée : %d (%s)", rr.Code, rr.Body.String())
	}

	// 3. Génération Draft CTD + vérification marqueur obligatoire Draft v0.1 - Suggestion IA + prompt_hash
	rrDraft := doReq(http.MethodPost, "/api/v1/copilot/draft", map[string]any{
		"target_type":  "ctd_draft",
		"section_code": "3.2.P.2",
		"action":       "generate",
		"instructions": "Formule comprimé pelliculé Zone IVa",
	}, makerUser)
	if rrDraft.Code != http.StatusOK {
		t.Fatalf("GenerateDraft échoué: %d (%s)", rrDraft.Code, rrDraft.Body.String())
	}
	var draftGen CopilotGeneration
	if err := json.Unmarshal(rrDraft.Body.Bytes(), &draftGen); err != nil {
		t.Fatalf("decode draftGen: %v", err)
	}
	if !strings.Contains(draftGen.ContentMarkdown, copilotWatermarkLabel) {
		t.Errorf("marqueur obligatoire '%s' absent du draft généré", copilotWatermarkLabel)
	}
	if len(draftGen.PromptHash) != 64 {
		t.Errorf("prompt_hash SHA-256 invalide (len=%d)", len(draftGen.PromptHash))
	}

	// 4. Génération SOP BPF (7 sections) + sauvegarde en GED strictement en BROUILLON
	rrSOP := doReq(http.MethodPost, "/api/v1/copilot/sop", map[string]any{
		"template_key": "deviation_capa",
		"department":   "Assurance Qualité",
	}, makerUser)
	if rrSOP.Code != http.StatusOK {
		t.Fatalf("GenerateSOP échoué: %d (%s)", rrSOP.Code, rrSOP.Body.String())
	}
	var sopGen CopilotGeneration
	_ = json.Unmarshal(rrSOP.Body.Bytes(), &sopGen)
	for _, sec := range []string{"1. Objet", "2. Domaine d'application", "4. Responsabilités", "7. Enregistrements"} {
		if !strings.Contains(sopGen.ContentMarkdown, sec) {
			t.Errorf("section SOP obligatoire '%s' manquante", sec)
		}
	}

	rrSave := doReq(http.MethodPost, "/api/v1/copilot/generations/"+sopGen.ID.String()+"/save-ged", nil, makerUser)
	if rrSave.Code != http.StatusOK {
		t.Fatalf("SaveGenerationToGED échoué: %d (%s)", rrSave.Code, rrSave.Body.String())
	}
	var saveResp struct {
		GEDDocumentID uuid.UUID `json:"ged_document_id"`
		Status        string    `json:"status"`
	}
	_ = json.Unmarshal(rrSave.Body.Bytes(), &saveResp)
	if saveResp.Status != string(domain.GEDStatusBrouillon) {
		t.Errorf("Human-in-the-Loop violé : attendu statut 'brouillon', obtenu '%s'", saveResp.Status)
	}

	// 5. Audit de cohérence réglementaire
	rrAudit := doReq(http.MethodPost, "/api/v1/copilot/coherence-audit", map[string]any{}, makerUser)
	if rrAudit.Code != http.StatusOK {
		t.Fatalf("RunCoherenceAudit échoué: %d (%s)", rrAudit.Code, rrAudit.Body.String())
	}

	// 6. Traduction médicale FR -> AR + Glossaire officiel
	rrGloss := doReq(http.MethodGet, "/api/v1/copilot/glossary?q=Comprim", nil, makerUser)
	if rrGloss.Code != http.StatusOK || !strings.Contains(rrGloss.Body.String(), "قرص مغلف") {
		t.Fatalf("GetGlossary échoué: %d (%s)", rrGloss.Code, rrGloss.Body.String())
	}
	rrTr := doReq(http.MethodPost, "/api/v1/copilot/translate", map[string]any{
		"source_lang": "fr",
		"target_lang": "ar",
		"doc_context": "notice_1p2",
		"source_text": "Comprimé pelliculé — Voie orale — Tenir hors de la vue et de la portée des enfants",
	}, makerUser)
	if rrTr.Code != http.StatusOK || !strings.Contains(rrTr.Body.String(), "عن طريق الفم") {
		t.Fatalf("TranslateMedical échoué: %d (%s)", rrTr.Code, rrTr.Body.String())
	}

	// 7. Historique des générations
	rrHist := doReq(http.MethodGet, "/api/v1/copilot/generations", nil, makerUser)
	if rrHist.Code != http.StatusOK {
		t.Fatalf("ListGenerations échoué: %d", rrHist.Code)
	}
}

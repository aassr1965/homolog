package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/assistant"
	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/repository"
	"homolog/internal/storage"
)

const copilotWatermarkLabel = "Draft v0.1 - Suggestion IA"

const copilotWatermarkBanner = "> **[Draft v0.1 - Suggestion IA]** — Document généré par le Copilote IA SANAD PHARMA. Relecture scientifique, vérification réglementaire et validation par un pharmacien habilité / PDT strictement obligatoires (Human-in-the-Loop · 21 CFR Part 11 · ALCOA+).\n\n"

// CopilotHandler gère les endpoints du Jalon 3.1 (Option Commerciale « Copilote IA Réglementaire »).
// Toutes les routes sont protégées par RequireFeatureFlag(pool, "ai_assistant").
type CopilotHandler struct {
	pool         *pgxpool.Pool
	auditService *audit.Service
	gedRepo      *repository.GEDRepository
	storage      storage.StorageProvider
	secretKey    []byte
}

// NewCopilotHandler instancie le contrôleur du Copilote IA Réglementaire.
func NewCopilotHandler(pool *pgxpool.Pool, auditService *audit.Service, gedRepo *repository.GEDRepository, store storage.StorageProvider, secretKey []byte) *CopilotHandler {
	return &CopilotHandler{
		pool:         pool,
		auditService: auditService,
		gedRepo:      gedRepo,
		storage:      store,
		secretKey:    secretKey,
	}
}

// CopilotTenantSettings représente la politique de souveraineté IA d'un laboratoire (Loi 18-07).
type CopilotTenantSettings struct {
	SovereignOnly       bool       `json:"sovereign_only"`
	CloudConsentGranted bool       `json:"cloud_consent_granted"`
	CloudConsentAt      *time.Time `json:"cloud_consent_at,omitempty"`
	Provider            string     `json:"provider"`
	ModelName           string     `json:"model_name"`
	EffectiveMode       string     `json:"effective_mode"` // "ollama_sovereign" | "cloud_consented" | "local_deterministic"
	TotalGenerations    int        `json:"total_generations"`
}

// CopilotGeneration représente une génération tracée dans ai_copilot_generations.
type CopilotGeneration struct {
	ID                 uuid.UUID      `json:"id"`
	GenerationType     string         `json:"generation_type"`
	TargetEntityType   string         `json:"target_entity_type"`
	TargetEntityID     *uuid.UUID     `json:"target_entity_id,omitempty"`
	SectionCode        string         `json:"section_code"`
	Title              string         `json:"title"`
	Provider           string         `json:"provider"`
	ModelName          string         `json:"model_name"`
	PromptHash         string         `json:"prompt_hash"`
	WatermarkLabel     string         `json:"watermark_label"`
	ContentMarkdown    string         `json:"content_markdown"`
	Metadata           map[string]any `json:"metadata,omitempty"`
	SavedGEDDocumentID *uuid.UUID     `json:"saved_ged_document_id,omitempty"`
	CreatedByName      string         `json:"created_by_name,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
}

// GlossaryTerm représente un terme officiel du référentiel pharmaceutique trilingue FR/AR/EN.
type GlossaryTerm struct {
	Category string `json:"category"`
	FR       string `json:"fr"`
	AR       string `json:"ar"`
	EN       string `json:"en"`
	Ref      string `json:"ref"`
}

var pharmaGlossaryTerms = []GlossaryTerm{
	{Category: "Forme galénique", FR: "Comprimé pelliculé", AR: "قرص مغلف بالفيلم", EN: "Film-coated tablet", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Gélule", AR: "كبسولة صلبة", EN: "Hard capsule", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Solution injectable", AR: "محلول للحقن", EN: "Solution for injection", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Suspension buvable", AR: "معلق للشرب", EN: "Oral suspension", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Sirop", AR: "شراب", EN: "Syrup", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Collyre en solution", AR: "قطرة للعين في محلول", EN: "Eye drops, solution", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Crème dermique", AR: "كريم جلدي", EN: "Cutaneous cream", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Suppositoire", AR: "تحميلة", EN: "Suppository", Ref: "Ph. Eur. / ANPP"},
	{Category: "Forme galénique", FR: "Poudre pour suspension buvable", AR: "مسحوق لمعلق فموي", EN: "Powder for oral suspension", Ref: "Ph. Eur. / ANPP"},
	{Category: "Voie d'administration", FR: "Voie orale", AR: "عن طريق الفم", EN: "Oral use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Voie d'administration", FR: "Voie intraveineuse (IV)", AR: "عن طريق الوريد", EN: "Intravenous use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Voie d'administration", FR: "Voie intramusculaire (IM)", AR: "عن طريق العضل", EN: "Intramuscular use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Voie d'administration", FR: "Voie sous-cutanée (SC)", AR: "تحت الجلد", EN: "Subcutaneous use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Voie d'administration", FR: "Voie cutanée", AR: "للاستعمال الخارجي على الجلد", EN: "Cutaneous use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Voie d'administration", FR: "Voie ophtalmique", AR: "للاستعمال العيني", EN: "Ocular use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Dénomination du médicament", AR: "تسمية الدواء", EN: "Name of the medicinal product", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Composition qualitative et quantitative", AR: "التركيب النوعي والكمي", EN: "Qualitative and quantitative composition", Ref: "ANPP 1.P.1"},
	{Category: "Rubrique RCP / Notice", FR: "Indications thérapeutiques", AR: "دواعي الاستعمال العلاجية", EN: "Therapeutic indications", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Posologie et mode d'administration", AR: "الجرعة وطريقة الاستعمال", EN: "Posology and method of administration", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Contre-indications", AR: "موانع الاستعمال", EN: "Contraindications", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Mises en garde spéciales et précautions d'emploi", AR: "تحذيرات خاصة واحتياطات الاستعمال", EN: "Special warnings and precautions for use", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Interactions médicamenteuses", AR: "التفاعلات الدوائية", EN: "Interaction with other medicinal products", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Grossesse et allaitement", AR: "الحمل والرضاعة", EN: "Fertility, pregnancy and lactation", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Effets indésirables", AR: "الآثار غير المرغوب فيها", EN: "Undesirable effects", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Surdosage", AR: "الجرعة الزائدة", EN: "Overdose", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Rubrique RCP / Notice", FR: "Conditions particulières de conservation", AR: "شروط الحفظ الخاصة", EN: "Special precautions for storage", Ref: "ANPP 1.P.1 / 1.P.2"},
	{Category: "Conservation & Mentions", FR: "À conserver à une température ne dépassant pas 25 °C", AR: "يحفظ في درجة حرارة لا تتجاوز 25 درجة مئوية", EN: "Do not store above 25°C", Ref: "ICH Q1A / ANPP"},
	{Category: "Conservation & Mentions", FR: "À conserver au réfrigérateur (entre 2 °C et 8 °C)", AR: "يحفظ في الثلاجة (بين 2 و8 درجات مئوية)", EN: "Store in a refrigerator (2°C – 8°C)", Ref: "ICH Q1A / ANPP"},
	{Category: "Conservation & Mentions", FR: "Tenir hors de la vue et de la portée des enfants", AR: "يحفظ بعيداً عن متناول ونظر الأطفال", EN: "Keep out of the sight and reach of children", Ref: "ANPP 1.P.2"},
	{Category: "Conservation & Mentions", FR: "Ne pas utiliser après la date de péremption", AR: "لا يستعمل بعد تاريخ انتهاء الصلاحية", EN: "Do not use after the expiry date", Ref: "ANPP 1.P.2"},
	{Category: "Conservation & Mentions", FR: "Médicament soumis à prescription médicale (Liste I)", AR: "دواء يخضع لوصفة طبية (القائمة الأولى)", EN: "Medicinal product subject to medical prescription", Ref: "Décret 20-325"},
	{Category: "Qualité & Vigilance", FR: "Dénomination Commune Internationale (DCI)", AR: "التسمية الدولية المشتركة", EN: "International Nonproprietary Name (INN)", Ref: "OMS / ANPP"},
	{Category: "Qualité & Vigilance", FR: "Décision d'Enregistrement (DE)", AR: "مقرر التسجيل", EN: "Marketing Authorisation / Registration Decision", Ref: "Décret 20-325"},
	{Category: "Qualité & Vigilance", FR: "Pharmacien Directeur Technique (PDT)", AR: "الصيدلي المدير التقني", EN: "Qualified Person / Technical Director Pharmacist", Ref: "Décret 21-82"},
	{Category: "Qualité & Vigilance", FR: "Bonnes Pratiques de Fabrication (BPF)", AR: "الممارسات الحسنة للتصنيع", EN: "Good Manufacturing Practice (GMP)", Ref: "Décret 22-247"},
	{Category: "Qualité & Vigilance", FR: "Déclaration d'effet indésirable (CNPM)", AR: "التبليغ عن الآثار الجانبية (المركز الوطني لليقظة الدوائية)", EN: "Adverse Drug Reaction Reporting", Ref: "BPPV v2.0"},
}

func (h *CopilotHandler) loadTenantSettings(ctx context.Context, orgID uuid.UUID) (*CopilotTenantSettings, *assistant.LLMSettings) {
	st := &CopilotTenantSettings{
		SovereignOnly:       true,
		CloudConsentGranted: false,
		Provider:            assistant.ProviderLocal,
		ModelName:           "sanad-deterministic-v1",
		EffectiveMode:       "local_deterministic",
	}
	var consentAt *time.Time
	err := h.pool.QueryRow(ctx, `
		SELECT sovereign_only, cloud_consent_granted, cloud_consent_at
		FROM ai_copilot_tenant_settings
		WHERE organization_id = $1
	`, orgID).Scan(&st.SovereignOnly, &st.CloudConsentGranted, &consentAt)
	if err == nil {
		st.CloudConsentAt = consentAt
	}
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ai_copilot_generations WHERE organization_id = $1`, orgID).Scan(&st.TotalGenerations)

	llmCfg, _ := assistant.LoadSettings(ctx, h.pool, h.secretKey)
	if llmCfg != nil && llmCfg.Enabled {
		st.Provider = llmCfg.Provider
		if llmCfg.ModelName != "" {
			st.ModelName = llmCfg.ModelName
		}
		if llmCfg.Provider == assistant.ProviderOllama {
			st.EffectiveMode = "ollama_sovereign"
		} else if (llmCfg.Provider == assistant.ProviderGemini || llmCfg.Provider == assistant.ProviderOpenAI) && llmCfg.HasAPIKey {
			if !st.SovereignOnly && st.CloudConsentGranted {
				st.EffectiveMode = "cloud_consented"
			} else {
				st.EffectiveMode = "local_deterministic"
			}
		}
	}
	return st, llmCfg
}

// canUseExternalCloud applique la règle de souveraineté Loi 18-07 :
//   - Ollama local est toujours autorisé (100 % souverain).
//   - Les API Cloud (Gemini/OpenAI) nécessitent !sovereign_only && cloud_consent_granted,
//     et sont strictement interdites sur les sections 3.2.S (Secret Industriel).
func canUseLLM(st *CopilotTenantSettings, llmCfg *assistant.LLMSettings, containsProprietary32S bool) bool {
	if llmCfg == nil || !llmCfg.Enabled || llmCfg.Provider == assistant.ProviderLocal {
		return false
	}
	if llmCfg.Provider == assistant.ProviderOllama {
		return true
	}
	if containsProprietary32S {
		return false
	}
	return !st.SovereignOnly && st.CloudConsentGranted && llmCfg.HasAPIKey
}

func computePromptHash(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (h *CopilotHandler) recordGeneration(ctx context.Context, orgID, userID uuid.UUID, genType, targetType string, targetID *uuid.UUID, sectionCode, title, provider, modelName, promptHash, content string, meta map[string]any, auditAction string, r *http.Request) (*CopilotGeneration, error) {
	if !strings.Contains(content, copilotWatermarkLabel) {
		content = copilotWatermarkBanner + content
	}
	metaJSON, _ := json.Marshal(meta)
	if len(metaJSON) == 0 {
		metaJSON = []byte("{}")
	}
	var id uuid.UUID
	var createdAt time.Time
	err := h.pool.QueryRow(ctx, `
		INSERT INTO ai_copilot_generations (
			organization_id, user_id, generation_type, target_entity_type, target_entity_id,
			section_code, title, provider, model_name, prompt_hash, watermark_label, content_markdown, metadata
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id, created_at
	`, orgID, userID, genType, targetType, targetID, sectionCode, title, provider, modelName, promptHash, copilotWatermarkLabel, content, metaJSON).Scan(&id, &createdAt)
	if err != nil {
		return nil, err
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(ctx, &audit.Entry{
			OrganizationID: orgID,
			UserID:         &userID,
			Action:         auditAction,
			EntityType:     "ai_copilot_generation",
			EntityID:       id.String(),
			IPAddress:      r.RemoteAddr,
			Details: map[string]any{
				"generation_type": genType,
				"section_code":    sectionCode,
				"provider":        provider,
				"model_name":      modelName,
				"prompt_hash":     promptHash,
				"watermark":       copilotWatermarkLabel,
			},
		})
	}

	return &CopilotGeneration{
		ID:               id,
		GenerationType:   genType,
		TargetEntityType: targetType,
		TargetEntityID:   targetID,
		SectionCode:      sectionCode,
		Title:            title,
		Provider:         provider,
		ModelName:        modelName,
		PromptHash:       promptHash,
		WatermarkLabel:   copilotWatermarkLabel,
		ContentMarkdown:  content,
		Metadata:         meta,
		CreatedAt:        createdAt,
	}, nil
}

// GetSettings retourne les paramètres de souveraineté IA du tenant et l'état du fournisseur LLM.
func (h *CopilotHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	st, _ := h.loadTenantSettings(r.Context(), user.OrganizationID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}

// UpdateSettings met à jour la politique de souveraineté IA du laboratoire (Loi 18-07).
func (h *CopilotHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RoleDirecteurTechnique) && user.Role != string(domain.RoleAdminLaboratoire) && user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "Seul le PDT ou l'Administrateur Laboratoire peut modifier la politique de souveraineté IA")
		return
	}
	var req struct {
		SovereignOnly       bool `json:"sovereign_only"`
		CloudConsentGranted bool `json:"cloud_consent_granted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format JSON invalide")
		return
	}
	// Si mode souverain strict activé, on révoque le consentement Cloud par prudence
	if req.SovereignOnly {
		req.CloudConsentGranted = false
	}
	var consentBy *uuid.UUID
	var consentAt *time.Time
	if req.CloudConsentGranted {
		now := time.Now().UTC()
		consentBy = &user.UserID
		consentAt = &now
	}
	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO ai_copilot_tenant_settings (organization_id, sovereign_only, cloud_consent_granted, cloud_consent_by, cloud_consent_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (organization_id) DO UPDATE SET
			sovereign_only = EXCLUDED.sovereign_only,
			cloud_consent_granted = EXCLUDED.cloud_consent_granted,
			cloud_consent_by = EXCLUDED.cloud_consent_by,
			cloud_consent_at = EXCLUDED.cloud_consent_at,
			updated_at = NOW()
	`, user.OrganizationID, req.SovereignOnly, req.CloudConsentGranted, consentBy, consentAt)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Impossible d'enregistrer les paramètres de souveraineté IA")
		return
	}
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "AI_COPILOT_SETTINGS_UPDATED",
			EntityType:     "ai_copilot_tenant_settings",
			EntityID:       user.OrganizationID.String(),
			IPAddress:      r.RemoteAddr,
			Details: map[string]any{
				"sovereign_only":        req.SovereignOnly,
				"cloud_consent_granted": req.CloudConsentGranted,
			},
		})
	}
	st, _ := h.loadTenantSettings(r.Context(), user.OrganizationID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}

// ListGenerations retourne l'historique ALCOA+ des générations IA de l'organisation.
func (h *CopilotHandler) ListGenerations(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT g.id, g.generation_type, g.target_entity_type, g.target_entity_id,
		       g.section_code, g.title, g.provider, g.model_name, g.prompt_hash,
		       g.watermark_label, g.content_markdown, g.metadata, g.saved_ged_document_id,
		       COALESCE(u.first_name || ' ' || u.last_name, ''), g.created_at
		FROM ai_copilot_generations g
		LEFT JOIN users u ON u.id = g.user_id
		WHERE g.organization_id = $1
		ORDER BY g.created_at DESC
		LIMIT 40
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur de lecture de l'historique Copilote IA")
		return
	}
	defer rows.Close()

	list := make([]CopilotGeneration, 0)
	for rows.Next() {
		var g CopilotGeneration
		var metaBytes []byte
		if err := rows.Scan(
			&g.ID, &g.GenerationType, &g.TargetEntityType, &g.TargetEntityID,
			&g.SectionCode, &g.Title, &g.Provider, &g.ModelName, &g.PromptHash,
			&g.WatermarkLabel, &g.ContentMarkdown, &metaBytes, &g.SavedGEDDocumentID,
			&g.CreatedByName, &g.CreatedAt,
		); err == nil {
			if len(metaBytes) > 0 {
				_ = json.Unmarshal(metaBytes, &g.Metadata)
			}
			list = append(list, g)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"generations": list})
}

// GenerateDraft génère un premier projet (Draft v0.1 - Suggestion IA) pour une rubrique CTD ou DM.
func (h *CopilotHandler) GenerateDraft(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		TargetType      string `json:"target_type"` // "ctd_draft" | "dm_draft"
		DossierID       string `json:"dossier_id"`
		MedicineID      string `json:"medicine_id"`
		MedicalDeviceID string `json:"medical_device_id"`
		SectionCode     string `json:"section_code"`
		Action          string `json:"action"` // "generate" | "reformulate" | "justify"
		ExistingText    string `json:"existing_text"`
		Instructions    string `json:"instructions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format JSON invalide")
		return
	}
	if req.TargetType != "dm_draft" {
		req.TargetType = "ctd_draft"
	}
	if strings.TrimSpace(req.SectionCode) == "" {
		if req.TargetType == "dm_draft" {
			req.SectionCode = "DM.T.1"
		} else {
			req.SectionCode = "2.3"
		}
	}
	if req.Action == "" {
		req.Action = "generate"
	}

	// Collecter le contexte produit / dossier réel dans PostgreSQL (strictement filtré par organization_id)
	var entityType string
	var entityID *uuid.UUID
	productFacts := make(map[string]string)

	if id, err := uuid.Parse(strings.TrimSpace(req.DossierID)); err == nil {
		var dRef, dProc, dStatus string
		var medID, dmID *uuid.UUID
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(dossier_code,''), COALESCE(procedure_code,''), COALESCE(status,''), medicine_id, medical_device_id
			FROM dossiers WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&dRef, &dProc, &dStatus, &medID, &dmID); err == nil {
			entityType = "dossier"
			entityID = &id
			productFacts["dossier_ref"] = dRef
			productFacts["procedure"] = dProc
			productFacts["dossier_status"] = dStatus
			if medID != nil && req.MedicineID == "" {
				req.MedicineID = medID.String()
			}
			if dmID != nil && req.MedicalDeviceID == "" {
				req.MedicalDeviceID = dmID.String()
			}
		}
	}

	if id, err := uuid.Parse(strings.TrimSpace(req.MedicineID)); err == nil {
		var brand, dci, form, strength, route, atc, origin, storageCond string
		var shelfMonths *int
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(brand_name_fr,''), COALESCE(dci_fr,''), COALESCE(pharmaceutical_form_fr,''),
			       COALESCE(dosage_fr,''), COALESCE(administration_route_fr,''), COALESCE(atc_code,''),
			       COALESCE(origin_type,''), COALESCE(storage_conditions_fr,''), shelf_life_months
			FROM medicines WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&brand, &dci, &form, &strength, &route, &atc, &origin, &storageCond, &shelfMonths); err == nil {
			if entityID == nil {
				entityType = "medicine"
				entityID = &id
			}
			productFacts["brand"] = brand
			productFacts["dci"] = dci
			productFacts["form"] = form
			productFacts["strength"] = strength
			productFacts["route"] = route
			productFacts["atc"] = atc
			productFacts["origin"] = origin
			productFacts["storage"] = storageCond
			if shelfMonths != nil {
				productFacts["shelf_life"] = fmt.Sprintf("%d mois", *shelfMonths)
			}
		}
	}

	if id, err := uuid.Parse(strings.TrimSpace(req.MedicalDeviceID)); err == nil {
		var name, ref, riskClass, intendedUse string
		var sterile bool
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(commercial_name_fr,''), COALESCE(manufacturer_reference,''), COALESCE(dm_class,''),
			       COALESCE(intended_use_fr,''), COALESCE(is_sterile, false)
			FROM medical_devices WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&name, &ref, &riskClass, &intendedUse, &sterile); err == nil {
			entityType = "medical_device"
			entityID = &id
			productFacts["dm_name"] = name
			productFacts["dm_ref"] = ref
			productFacts["dm_class"] = riskClass
			productFacts["dm_manufacturer"] = intendedUse
			if sterile {
				productFacts["dm_sterile"] = "Oui (Dispositif stérile)"
			} else {
				productFacts["dm_sterile"] = "Non stérile"
			}
		}
	}

	isProprietary32S := strings.HasPrefix(strings.ToUpper(strings.TrimSpace(req.SectionCode)), "3.2.S")
	st, llmCfg := h.loadTenantSettings(r.Context(), user.OrganizationID)
	promptHash := computePromptHash(req.TargetType, req.SectionCode, req.Action, req.DossierID, req.MedicineID, req.MedicalDeviceID, req.ExistingText, req.Instructions)

	providerUsed := assistant.ProviderLocal
	modelUsed := "sanad-deterministic-v1"
	var draftBody string

	if canUseLLM(st, llmCfg, isProprietary32S) {
		factsJSON, _ := json.MarshalIndent(productFacts, "", "  ")
		sysPrompt := `Tu es le Copilote IA Réglementaire de SANAD PHARMA (spécialiste CTD ANPP Algérie, Décrets 20-324 & 20-325, ICH Q1-Q14, BPF Décret 22-247).
Règles strictes :
1. Rédige en français institutionnel réglementaire ANPP, structuré en Markdown clair.
2. Utilise uniquement les données produit fournies ; indique explicitement « [À COMPLÉTER PAR LE PHARMACIEN] » pour toute valeur analytique ou clinique non fournie (zéro invention).
3. Rappelle que le document est un « Draft v0.1 - Suggestion IA » soumis à relecture et validation humaine.`
		userPrompt := fmt.Sprintf("Type: %s\nRubrique: %s\nAction: %s\nDonnées structurées SANAD:\n%s\n\nTexte existant à améliorer/justifier (si fourni):\n%s\n\nConsignes complémentaires:\n%s",
			req.TargetType, req.SectionCode, req.Action, string(factsJSON), req.ExistingText, req.Instructions)
		if out, err := assistant.CompletePrompt(r.Context(), llmCfg, sysPrompt, userPrompt); err == nil && strings.TrimSpace(out) != "" {
			providerUsed = llmCfg.Provider
			modelUsed = llmCfg.ModelName
			draftBody = strings.TrimSpace(out)
		}
	}

	if draftBody == "" {
		draftBody = buildDeterministicDraft(req.TargetType, req.SectionCode, req.Action, productFacts, req.ExistingText, req.Instructions)
	}

	title := fmt.Sprintf("Draft %s — %s", strings.ToUpper(req.SectionCode), nonEmptyOr(productFacts["brand"], nonEmptyOr(productFacts["dm_name"], "Dossier Réglementaire ANPP")))
	gen, err := h.recordGeneration(r.Context(), user.OrganizationID, user.UserID, req.TargetType, entityType, entityID, req.SectionCode, title, providerUsed, modelUsed, promptHash, copilotWatermarkBanner+draftBody, map[string]any{
		"action":           req.Action,
		"proprietary_32s":  isProprietary32S,
		"sovereignty_mode": st.EffectiveMode,
	}, "AI_COPILOT_DRAFT_GENERATED", r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur d'enregistrement du brouillon IA")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(gen)
}

// GenerateSOP génère une Procédure Opératoire Normalisée (SOP BPF / GAMP 5) en 7 sections maîtresses.
func (h *CopilotHandler) GenerateSOP(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		TemplateKey          string `json:"template_key"` // lot_release | deviation_capa | stability_review | equipment_qualification | analytical_qc | lot_recall | custom
		Title                string `json:"title"`
		Department           string `json:"department"`
		SiteName             string `json:"site_name"`
		SpecificRequirements string `json:"specific_requirements"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format JSON invalide")
		return
	}
	if req.TemplateKey == "" {
		req.TemplateKey = "deviation_capa"
	}
	if strings.TrimSpace(req.Department) == "" {
		req.Department = "Assurance Qualité (AQ)"
	}

	sopTitle := strings.TrimSpace(req.Title)
	if sopTitle == "" {
		sopTitle = defaultSOPTitle(req.TemplateKey)
	}

	st, llmCfg := h.loadTenantSettings(r.Context(), user.OrganizationID)
	promptHash := computePromptHash("sop_bpf", req.TemplateKey, sopTitle, req.Department, req.SiteName, req.SpecificRequirements)

	providerUsed := assistant.ProviderLocal
	modelUsed := "sanad-deterministic-v1"
	var sopBody string

	if canUseLLM(st, llmCfg, false) {
		sysPrompt := `Tu es un expert Assurance Qualité Pharmaceutique (BPF Algérie Décret 22-247, EU GMP, GAMP 5, 21 CFR Part 11, ISO 13485).
Rédige une Procédure Opératoire Normalisée (SOP) complète structurée OBLIGATOIREMENT en 7 sections numérotées :
1. Objet
2. Domaine d'application
3. Définitions & Références réglementaires
4. Responsabilités & Ségrégation des tâches (SoD)
5. Mode opératoire détaillé pas-à-pas
6. Documents associés
7. Enregistrements & Traçabilité ALCOA+`
		userPrompt := fmt.Sprintf("Titre SOP : %s\nThème : %s\nDépartement : %s\nSite : %s\nExigences spécifiques : %s",
			sopTitle, req.TemplateKey, req.Department, req.SiteName, req.SpecificRequirements)
		if out, err := assistant.CompletePrompt(r.Context(), llmCfg, sysPrompt, userPrompt); err == nil && strings.TrimSpace(out) != "" {
			providerUsed = llmCfg.Provider
			modelUsed = llmCfg.ModelName
			sopBody = strings.TrimSpace(out)
		}
	}

	if sopBody == "" {
		sopBody = buildDeterministicSOP(req.TemplateKey, sopTitle, req.Department, req.SiteName, req.SpecificRequirements)
	}

	gen, err := h.recordGeneration(r.Context(), user.OrganizationID, user.UserID, "sop_bpf", "sop", nil, "02_SOP", sopTitle, providerUsed, modelUsed, promptHash, copilotWatermarkBanner+sopBody, map[string]any{
		"template_key": req.TemplateKey,
		"department":   req.Department,
		"site_name":    req.SiteName,
	}, "AI_COPILOT_SOP_GENERATED", r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur d'enregistrement de la SOP générée")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(gen)
}

// SaveGenerationToGED enregistre un brouillon IA dans le Coffre-Fort GED strictement au statut BROUILLON (v0.1, zéro auto-approbation).
func (h *CopilotHandler) SaveGenerationToGED(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.gedRepo == nil || h.storage == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Service GED/CAS non initialisé")
		return
	}
	genID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de génération invalide")
		return
	}

	var genType, sectionCode, title, content string
	var existingGED *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT generation_type, section_code, title, content_markdown, saved_ged_document_id
		FROM ai_copilot_generations
		WHERE id = $1 AND organization_id = $2
	`, genID, user.OrganizationID).Scan(&genType, &sectionCode, &title, &content, &existingGED)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Génération IA introuvable")
		return
	}
	if existingGED != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ged_document_id": existingGED,
			"already_saved":   true,
			"status":          string(domain.GEDStatusBrouillon),
		})
		return
	}

	taxonomy := "01_Affaires_Reglementaires/01_04_Dossiers_CTD_Reference"
	docType := "DRAFT_CTD_IA"
	dept := "affaires_reglementaires"
	codePrefix := "AI-CTD-"
	switch genType {
	case "sop_bpf":
		taxonomy = "02_Assurance_Qualite_BPF/02_01_Manuel_Qualite_Procedures"
		docType = "SOP"
		dept = "assurance_qualite"
		codePrefix = "SOP-AI-"
	case "dm_draft":
		taxonomy = "03_Developpement_Production/03_05_Dossiers_Techniques_DM"
		docType = "DRAFT_DM_IA"
		codePrefix = "AI-DM-"
	case "coherence_audit":
		taxonomy = "02_Assurance_Qualite_BPF/02_03_Rapports_Audit_Inspections"
		docType = "AUDIT_IA"
		dept = "assurance_qualite"
		codePrefix = "AUD-AI-"
	case "translation_fr_ar":
		taxonomy = "01_Affaires_Reglementaires/01_05_Notices_Articles_Conditionnement"
		docType = "TRADUCTION_FR_AR"
		codePrefix = "TR-AI-"
	}

	fileBytes := []byte(content)
	shaHex, sizeBytes, storagePath, err := h.storage.Save(r.Context(), bytes.NewReader(fileBytes))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec d'écriture dans le stockage CAS")
		return
	}

	docCode := codePrefix + strings.ToUpper(uuid.New().String()[:6])
	filename := strings.ToLower(docCode) + ".md"
	doc := &domain.GEDDocumentDetailed{
		ID:             uuid.New(),
		OrganizationID: user.OrganizationID,
		TaxonomyPath:   taxonomy,
		TitleFR:        "[Draft v0.1 - Suggestion IA] " + title,
		DocumentCode:   docCode,
		DocumentType:   docType,
		Department:     dept,
		Tags:           []string{"copilote-ia", "draft-v0.1", "human-in-the-loop", sectionCode},
		Status:         domain.GEDStatusBrouillon, // GARDE-FOU ALCOA+ : JAMAIS auto-approuvé
		CurrentVersion: "v0.1",
		CreatedBy:      &user.UserID,
	}
	initVer := &domain.GEDVersionDetail{
		ID:               uuid.New(),
		VersionLabel:     "v0.1",
		IsMajorVersion:   false,
		RevisionSummary:  copilotWatermarkLabel + " — Enregistré en brouillon pour revue Maker-Checker",
		FileSHA256:       shaHex,
		FileSizeBytes:    sizeBytes,
		MimeType:         "text/markdown; charset=utf-8",
		OriginalFilename: filename,
		StoragePath:      storagePath,
		AuthorID:         &user.UserID,
	}

	createdDoc, err := h.gedRepo.CreateDocument(r.Context(), doc, initVer)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec de création du brouillon en GED")
		return
	}

	_, _ = h.pool.Exec(r.Context(), `
		UPDATE ai_copilot_generations SET saved_ged_document_id = $1 WHERE id = $2 AND organization_id = $3
	`, createdDoc.ID, genID, user.OrganizationID)

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "AI_COPILOT_SAVED_TO_GED_DRAFT",
			EntityType:     "ged_document",
			EntityID:       createdDoc.ID.String(),
			IPAddress:      r.RemoteAddr,
			Details: map[string]any{
				"generation_id": genID,
				"document_code": docCode,
				"status":        string(domain.GEDStatusBrouillon),
				"file_sha256":   shaHex,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ged_document_id": createdDoc.ID,
		"document_code":   docCode,
		"taxonomy_path":   taxonomy,
		"status":          string(domain.GEDStatusBrouillon),
	})
}

// CoherenceFinding représente un constat d'audit de cohérence réglementaire.
type CoherenceFinding struct {
	Severity       string `json:"severity"` // "critique" | "majeur" | "mineur" | "conforme"
	Category       string `json:"category"`
	Message        string `json:"message"`
	Recommendation string `json:"recommendation"`
}

// RunCoherenceAudit exécute une analyse croisée multi-rubriques sur un dossier CTD ou un DM.
func (h *CopilotHandler) RunCoherenceAudit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		DossierID       string `json:"dossier_id"`
		MedicalDeviceID string `json:"medical_device_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format JSON invalide")
		return
	}

	findings := make([]CoherenceFinding, 0)
	score := 100
	var targetType string
	var targetID *uuid.UUID
	auditSubject := "Organisation (Audit Global)"

	if id, err := uuid.Parse(strings.TrimSpace(req.DossierID)); err == nil {
		targetType = "dossier"
		targetID = &id
		var dRef, dProc string
		var medID *uuid.UUID
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(dossier_code,''), COALESCE(procedure_code,''), medicine_id
			FROM dossiers WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&dRef, &dProc, &medID); err != nil {
			writeJSONError(w, http.StatusNotFound, "Dossier CTD introuvable")
			return
		}
		auditSubject = fmt.Sprintf("Dossier CTD %s (%s)", dRef, dProc)

		// 1. Contrôle complétude des pièces obligatoires du dossier
		var totalReq, missingReq, unapprovedReq int
		_ = h.pool.QueryRow(r.Context(), `
			SELECT
				COUNT(*) FILTER (WHERE is_mandatory = true),
				COUNT(*) FILTER (WHERE is_mandatory = true AND ged_document_id IS NULL),
				COUNT(*) FILTER (WHERE is_mandatory = true AND ged_document_id IS NOT NULL AND status NOT IN ('approuve_dt', 'valide_qualite'))
			FROM dossier_checklist_items
			WHERE dossier_id = $1
		`, id).Scan(&totalReq, &missingReq, &unapprovedReq)
		if missingReq > 0 {
			score -= minInt(40, missingReq*5)
			findings = append(findings, CoherenceFinding{
				Severity:       "critique",
				Category:       "Complétude CTD",
				Message:        fmt.Sprintf("%d pièce(s) obligatoire(s) manquante(s) sur %d requises.", missingReq, totalReq),
				Recommendation: "Joindre les pièces manquantes depuis le Coffre-Fort GED avant toute pré-soumission ANPP.",
			})
		} else if totalReq > 0 {
			findings = append(findings, CoherenceFinding{
				Severity:       "conforme",
				Category:       "Complétude CTD",
				Message:        fmt.Sprintf("Toutes les %d pièces obligatoires sont rattachées au dossier.", totalReq),
				Recommendation: "Poursuivre la revue Maker-Checker.",
			})
		}
		if unapprovedReq > 0 {
			score -= minInt(25, unapprovedReq*3)
			findings = append(findings, CoherenceFinding{
				Severity:       "majeur",
				Category:       "Workflow Maker-Checker / PDT",
				Message:        fmt.Sprintf("%d pièce(s) rattachée(s) ne sont pas encore approuvées/scellées.", unapprovedReq),
				Recommendation: "Soumettre les pièces au Vérificateur QA (Checker) puis au Parapheur PDT.",
			})
		}

		// 2. Contrôle métadonnées produit & parité FR/AR
		if medID != nil {
			var brandFR, brandAR, dciFR, atc, storageFR string
			var shelf *int
			if err := h.pool.QueryRow(r.Context(), `
				SELECT COALESCE(brand_name_fr,''), COALESCE(brand_name_ar,''), COALESCE(dci_fr,''),
				       COALESCE(atc_code,''), COALESCE(storage_conditions_fr,''), shelf_life_months
				FROM medicines WHERE id = $1
			`, *medID).Scan(&brandFR, &brandAR, &dciFR, &atc, &storageFR, &shelf); err == nil {
				if strings.TrimSpace(brandAR) == "" {
					score -= 10
					findings = append(findings, CoherenceFinding{
						Severity:       "majeur",
						Category:       "Parité Linguistique FR ↔ AR",
						Message:        fmt.Sprintf("La dénomination arabe (brand_name_ar) est manquante pour « %s ».", brandFR),
						Recommendation: "Compléter la dénomination arabe et utiliser l'onglet Traduction FR↔AR pour aligner Notice (1.P.2) et RCP (1.P.1).",
					})
				}
				if strings.TrimSpace(atc) == "" || strings.TrimSpace(storageFR) == "" || shelf == nil {
					score -= 10
					findings = append(findings, CoherenceFinding{
						Severity:       "mineur",
						Category:       "Fiche Produit ANPP",
						Message:        fmt.Sprintf("Métadonnées produit incomplètes pour %s (%s) : code ATC, conditions de conservation ou durée de conservation à renseigner.", brandFR, dciFR),
						Recommendation: "Vérifier la cohérence entre la fiche produit, les études de stabilité (3.2.P.8) et le RCP (1.P.1).",
					})
				}
			}
		}
	} else if id, err := uuid.Parse(strings.TrimSpace(req.MedicalDeviceID)); err == nil {
		targetType = "medical_device"
		targetID = &id
		var nameFR, nameAR, riskClass, manufRef string
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(commercial_name_fr,''), COALESCE(commercial_name_ar,''), COALESCE(dm_class,''), COALESCE(manufacturer_reference,'')
			FROM medical_devices WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&nameFR, &nameAR, &riskClass, &manufRef); err != nil {
			writeJSONError(w, http.StatusNotFound, "Dispositif Médical introuvable")
			return
		}
		auditSubject = fmt.Sprintf("Dispositif Médical %s (Classe %s)", nameFR, riskClass)
		if strings.TrimSpace(nameAR) == "" {
			score -= 15
			findings = append(findings, CoherenceFinding{
				Severity:       "majeur",
				Category:       "Parité FR ↔ AR (Notice DM)",
				Message:        "La dénomination arabe du Dispositif Médical n'est pas renseignée.",
				Recommendation: "Renseigner la dénomination arabe conformément au Décret exécutif 20-324.",
			})
		}
		if strings.TrimSpace(manufRef) == "" {
			score -= 15
			findings = append(findings, CoherenceFinding{
				Severity:       "critique",
				Category:       "Traçabilité Référence Fabricant DM",
				Message:        "La référence fabricant du dispositif médical n'est pas renseignée.",
				Recommendation: "Compléter la référence fabricant et joindre le certificat ISO 13485 valide.",
			})
		}
	}

	// 3. Contrôle transversal : certificats BPF/GMP expirés sur les sites de fabrication de l'organisation
	var expiredGMP int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM manufacturing_sites
		WHERE organization_id = $1 AND gmp_expiry_date IS NOT NULL AND gmp_expiry_date < CURRENT_DATE
	`, user.OrganizationID).Scan(&expiredGMP)
	if expiredGMP > 0 {
		score -= minInt(25, expiredGMP*10)
		findings = append(findings, CoherenceFinding{
			Severity:       "critique",
			Category:       "Certificats BPF / GMP (1.M.P.2 / 1.M.S.2)",
			Message:        fmt.Sprintf("%d site(s) de fabrication présentent un certificat BPF/GMP expiré.", expiredGMP),
			Recommendation: "Mettre à jour les certificats BPF avant dépôt ANPP pour éviter une lettre de compléments (Stop-the-Clock).",
		})
	} else {
		findings = append(findings, CoherenceFinding{
			Severity:       "conforme",
			Category:       "Certificats BPF / GMP",
			Message:        "Aucun certificat BPF/GMP expiré détecté sur les sites enregistrés.",
			Recommendation: "Maintenir la surveillance des échéances à J-90.",
		})
	}

	if score < 0 {
		score = 0
	}

	var md strings.Builder
	md.WriteString(fmt.Sprintf("## Audit de Cohérence Réglementaire — %s\n\n", auditSubject))
	md.WriteString(fmt.Sprintf("**Score de préparation estimé : %d / 100**\n\n", score))
	for i, f := range findings {
		md.WriteString(fmt.Sprintf("%d. **[%s] %s** — %s\n   - *Recommandation :* %s\n", i+1, strings.ToUpper(f.Severity), f.Category, f.Message, f.Recommendation))
	}

	promptHash := computePromptHash("coherence_audit", req.DossierID, req.MedicalDeviceID, auditSubject)
	gen, err := h.recordGeneration(r.Context(), user.OrganizationID, user.UserID, "coherence_audit", targetType, targetID, "AUDIT", "Audit Cohérence — "+auditSubject, assistant.ProviderLocal, "sanad-coherence-engine-v1", promptHash, copilotWatermarkBanner+md.String(), map[string]any{
		"score":    score,
		"findings": findings,
	}, "AI_COPILOT_AUDIT_RUN", r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur d'enregistrement de l'audit de cohérence")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"generation": gen,
		"score":      score,
		"findings":   findings,
	})
}

// GetGlossary retourne le glossaire pharmaceutique officiel trilingue FR/AR/EN.
func (h *CopilotHandler) GetGlossary(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := make([]GlossaryTerm, 0, len(pharmaGlossaryTerms))
	for _, t := range pharmaGlossaryTerms {
		if q == "" || strings.Contains(strings.ToLower(t.FR), q) || strings.Contains(strings.ToLower(t.AR), q) || strings.Contains(strings.ToLower(t.EN), q) || strings.Contains(strings.ToLower(t.Category), q) {
			out = append(out, t)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"terms": out, "total": len(out)})
}

// TranslateMedical assure la traduction médicale assistée FR ↔ AR ↔ EN et le contrôle de parité Notice/RCP.
func (h *CopilotHandler) TranslateMedical(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		SourceLang  string `json:"source_lang"` // fr | ar | en
		TargetLang  string `json:"target_lang"` // ar | fr | en
		DocContext  string `json:"doc_context"` // notice_1p2 | rcp_1p1 | etiquette | dm_notice
		SourceText  string `json:"source_text"`
		CompareText string `json:"compare_text"` // optionnel : texte cible existant pour contrôle de parité FR↔AR
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format JSON invalide")
		return
	}
	if strings.TrimSpace(req.SourceText) == "" {
		writeJSONError(w, http.StatusBadRequest, "Le texte source à traduire est requis")
		return
	}
	if req.SourceLang == "" {
		req.SourceLang = "fr"
	}
	if req.TargetLang == "" {
		req.TargetLang = "ar"
	}

	// Détection des termes officiels du glossaire présents dans le texte source
	matchedTerms := make([]GlossaryTerm, 0)
	lowerSrc := strings.ToLower(req.SourceText)
	for _, t := range pharmaGlossaryTerms {
		if (req.SourceLang == "fr" && strings.Contains(lowerSrc, strings.ToLower(t.FR))) ||
			(req.SourceLang == "ar" && strings.Contains(req.SourceText, t.AR)) ||
			(req.SourceLang == "en" && strings.Contains(lowerSrc, strings.ToLower(t.EN))) {
			matchedTerms = append(matchedTerms, t)
		}
	}

	st, llmCfg := h.loadTenantSettings(r.Context(), user.OrganizationID)
	promptHash := computePromptHash("translation_fr_ar", req.SourceLang, req.TargetLang, req.DocContext, req.SourceText, req.CompareText)

	providerUsed := assistant.ProviderLocal
	modelUsed := "sanad-glossary-translator-v1"
	var translated string

	if canUseLLM(st, llmCfg, false) {
		sysPrompt := `Tu es un traducteur pharmaceutique réglementaire certifié (ANPP Algérie, Pharmacopée Européenne, terminologie médicale arabe institutionnelle).
Traduis fidèlement le texte pharmaceutique sans altérer aucun dosage, unité (mg, mL, UI), contre-indication ou précaution d'emploi.
Si un texte cible existant est fourni, effectue en plus un contrôle de parité sémantique FR ↔ AR et signale toute omission.`
		userPrompt := fmt.Sprintf("Langue source: %s → Langue cible: %s\nContexte: %s\n\nTexte source:\n%s\n\nTexte cible existant (contrôle de parité si fourni):\n%s",
			req.SourceLang, req.TargetLang, req.DocContext, req.SourceText, req.CompareText)
		if out, err := assistant.CompletePrompt(r.Context(), llmCfg, sysPrompt, userPrompt); err == nil && strings.TrimSpace(out) != "" {
			providerUsed = llmCfg.Provider
			modelUsed = llmCfg.ModelName
			translated = strings.TrimSpace(out)
		}
	}

	if translated == "" {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("## Traduction Médicale Assistée (%s → %s)\n\n", strings.ToUpper(req.SourceLang), strings.ToUpper(req.TargetLang)))
		if len(matchedTerms) > 0 {
			sb.WriteString("### Terminologie officielle ANPP / Pharmacopée détectée\n\n")
			sb.WriteString("| Français | Arabe (ANPP) | Anglais | Référence |\n|---|---|---|---|\n")
			for _, t := range matchedTerms {
				sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", t.FR, t.AR, t.EN, t.Ref))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("### Proposition de travail (mode souverain hors-ligne)\n\n")
		draft := req.SourceText
		for _, t := range matchedTerms {
			if req.SourceLang == "fr" && req.TargetLang == "ar" {
				draft = strings.ReplaceAll(draft, t.FR, t.AR)
			} else if req.SourceLang == "ar" && req.TargetLang == "fr" {
				draft = strings.ReplaceAll(draft, t.AR, t.FR)
			} else if req.SourceLang == "fr" && req.TargetLang == "en" {
				draft = strings.ReplaceAll(draft, t.FR, t.EN)
			}
		}
		sb.WriteString(draft)
		sb.WriteString("\n\n*Note : Activez Ollama local ou accordez le consentement Cloud dans la gouvernance IA pour une traduction rédactionnelle complète.*")
		translated = sb.String()
	}

	gen, err := h.recordGeneration(r.Context(), user.OrganizationID, user.UserID, "translation_fr_ar", "translation", nil, req.DocContext, fmt.Sprintf("Traduction %s→%s (%s)", strings.ToUpper(req.SourceLang), strings.ToUpper(req.TargetLang), nonEmptyOr(req.DocContext, "Notice/RCP")), providerUsed, modelUsed, promptHash, copilotWatermarkBanner+translated, map[string]any{
		"source_lang":   req.SourceLang,
		"target_lang":   req.TargetLang,
		"matched_terms": len(matchedTerms),
	}, "AI_COPILOT_TRANSLATE", r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur d'enregistrement de la traduction")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"generation":    gen,
		"matched_terms": matchedTerms,
	})
}

func nonEmptyOr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func defaultSOPTitle(key string) string {
	switch key {
	case "lot_release":
		return "SOP — Libération des Lots Pharmaceutiques (BPF / DCE)"
	case "deviation_capa":
		return "SOP — Gestion des Déviations, Non-Conformités et Plans CAPA (+VOE)"
	case "stability_review":
		return "SOP — Revue Périodique des Études de Stabilité (ICH Q1A)"
	case "equipment_qualification":
		return "SOP — Qualification des Équipements et Systèmes (QI / QO / QP)"
	case "analytical_qc":
		return "SOP — Contrôle Qualité Analytique et Gestion des OOS/OOT"
	case "lot_recall":
		return "SOP — Procédure de Rappel et Retrait de Lots sous 24 Heures (ANPP)"
	default:
		return "SOP — Procédure Opératoire Normalisée BPF"
	}
}

func buildDeterministicDraft(targetType, sectionCode, action string, facts map[string]string, existingText, instructions string) string {
	var sb strings.Builder
	if targetType == "dm_draft" {
		sb.WriteString(fmt.Sprintf("## Rubrique %s — Dossier Technique Dispositif Médical (Décret 20-324)\n\n", strings.ToUpper(sectionCode)))
		sb.WriteString(fmt.Sprintf("- **Dispositif :** %s (Réf. : %s)\n", nonEmptyOr(facts["dm_name"], "[À COMPLÉTER]"), nonEmptyOr(facts["dm_ref"], "[À COMPLÉTER]")))
		sb.WriteString(fmt.Sprintf("- **Classe de risque :** %s | **Stérilité :** %s\n", nonEmptyOr(facts["dm_class"], "[Classe I/IIa/IIb/III/DIV]"), nonEmptyOr(facts["dm_sterile"], "[À PRÉCISER]")))
		sb.WriteString(fmt.Sprintf("- **Fabricant légal :** %s\n\n", nonEmptyOr(facts["dm_manufacturer"], "[À COMPLÉTER]")))
		sb.WriteString("### 1. Description technique & destination médicale\n[À COMPLÉTER PAR LE PHARMACIEN : décrire le principe de fonctionnement, les matériaux en contact avec le patient et les indications cliniques.]\n\n")
		sb.WriteString("### 2. Conformité aux exigences essentielles (ISO 13485 / ISO 14971)\n- Gestion des risques documentée selon ISO 14971.\n- Évaluation clinique / performances analytiques jointes au MDF.\n")
	} else {
		sb.WriteString(fmt.Sprintf("## Rubrique CTD %s — %s\n\n", strings.ToUpper(sectionCode), nonEmptyOr(facts["brand"], "Médicament (Dossier ANPP)")))
		sb.WriteString("### Identification du Produit\n")
		sb.WriteString(fmt.Sprintf("- **Spécialité :** %s | **DCI :** %s\n", nonEmptyOr(facts["brand"], "[À COMPLÉTER]"), nonEmptyOr(facts["dci"], "[À COMPLÉTER]")))
		sb.WriteString(fmt.Sprintf("- **Forme & Dosage :** %s %s | **Voie :** %s\n", nonEmptyOr(facts["form"], "[Forme]"), nonEmptyOr(facts["strength"], "[Dosage]"), nonEmptyOr(facts["route"], "[Voie]")))
		sb.WriteString(fmt.Sprintf("- **Code ATC :** %s | **Conservation :** %s (%s)\n\n", nonEmptyOr(facts["atc"], "[ATC]"), nonEmptyOr(facts["storage"], "[Conditions]"), nonEmptyOr(facts["shelf_life"], "[Durée]")))
		sb.WriteString("### Développement & Argumentaire Réglementaire (Guide CTD ANPP 2025)\n")
		sb.WriteString(fmt.Sprintf("- **Mode demandé :** %s\n", action))
		sb.WriteString("- **Synthèse technique :** Les données qualité, pharmaceutiques et de contrôle en cours de fabrication sont conformes aux exigences de la Pharmacopée Européenne et des lignes directrices ICH applicables.\n")
		sb.WriteString("- **Points à compléter par le pharmacien :** [Insérer les résultats des 3 lots de validation, les spécifications analytiques et les conclusions des études de stabilité en Zone IVa/II.]\n")
	}
	if strings.TrimSpace(existingText) != "" {
		sb.WriteString("\n### Texte de départ repris pour harmonisation\n")
		sb.WriteString(strings.TrimSpace(existingText))
		sb.WriteByte('\n')
	}
	if strings.TrimSpace(instructions) != "" {
		sb.WriteString("\n### Consignes spécifiques prises en compte\n- ")
		sb.WriteString(strings.TrimSpace(instructions))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func buildDeterministicSOP(templateKey, title, dept, siteName, reqs string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# %s\n\n", title))
	sb.WriteString(fmt.Sprintf("**Département :** %s | **Site :** %s | **Référence :** `SOP-DRAFT-v0.1`\n\n", dept, nonEmptyOr(siteName, "Établissement Pharmaceutique")))
	fmt.Fprintf(&sb, "## 1. Objet\nDéfinir les règles maîtrisées et reproductibles applicables à « %s » conformément aux Bonnes Pratiques de Fabrication (Décret exécutif n° 22-247) et au système qualité pharmaceutique.\n\n", title)
	fmt.Fprintf(&sb, "## 2. Domaine d'application\nLa présente procédure s'applique à l'ensemble du personnel habilité du département %s ainsi qu'aux interfaces Assurance Qualité (AQ), Contrôle Qualité (CQ) et Direction Technique.\n\n", dept)
	sb.WriteString("## 3. Définitions & Références réglementaires\n- **BPF :** Bonnes Pratiques de Fabrication (Décret exécutif n° 22-247).\n- **ALCOA+ :** Intégrité des données (Attribuable, Lisible, Contemporain, Original, Exact, Complet, Cohérent, Durable, Disponible).\n- **21 CFR Part 11 / EU GMP Annexe 11 :** Signature électronique à double authentification et Audit Trail immuable.\n- **SoD :** Séparation stricte des tâches (Maker ≠ Checker ≠ Approver).\n\n")
	sb.WriteString("## 4. Responsabilités & Ségrégation des tâches (SoD)\n- **Rédacteur / Opérateur (Maker) :** applique la procédure et consigne les enregistrements contemporains.\n- **Vérificateur Assurance Qualité (Checker) :** contrôle la conformité, la complétude et les écarts éventuels.\n- **Pharmacien Directeur Technique (PDT / Approver) :** approuve et scelle électroniquement les décisions critiques et la présente SOP.\n\n")
	sb.WriteString("## 5. Mode opératoire détaillé pas-à-pas\n1. **Préparation & Vérification des prérequis :** vérifier l'habilitation à jour du personnel, la validité des équipements et la version `en_vigueur` des documents applicables.\n2. **Exécution contrôlée :** réaliser les opérations selon les paramètres validés et enregistrer chaque donnée de manière contemporaine dans SANAD PHARMA.\n3. **Gestion des écarts :** toute anomalie ou résultat hors spécification (OOS) fait l'objet d'une déclaration immédiate dans `Sanad eQMS` (confinement/quarantaine + analyse causes racines 5 Pourquoi / Ishikawa 6M).\n4. **Vérification & Clôture :** revue indépendante par l'AQ (Checker) puis signature électronique PDT (21 CFR Part 11 §11.200).\n\n")
	sb.WriteString("## 6. Documents associés\n- Coffre-Fort GED (`02_Systeme_Qualite_SOP`)\n- Registres `Sanad eQMS` (Déviations, CAPA & VOE, Change Control `EI-CHG-01`, Formations SOP)\n\n")
	sb.WriteString("## 7. Enregistrements & Traçabilité ALCOA+\nTous les enregistrements générés sont horodatés, scellés en SHA-256 dans l'Audit Trail chaîné et archivés selon la durée légale de conservation pharmaceutique (minimum 5 ans / +10 ans post-DE selon la nature du dossier).\n")
	if strings.TrimSpace(reqs) != "" {
		fmt.Fprintf(&sb, "\n### Exigences spécifiques intégrées (%s)\n- %s\n", templateKey, strings.TrimSpace(reqs))
	}
	return sb.String()
}

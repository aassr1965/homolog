package assistant

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ProviderLocal  = "local"
	ProviderGemini = "gemini"
	ProviderOpenAI = "openai"
	ProviderOllama = "ollama"
)

// LLMSettings représente la configuration Super-Admin de l'Assistant IA (sans jamais exposer la clé en clair en JSON).
type LLMSettings struct {
	Provider         string    `json:"provider"`
	ModelName        string    `json:"model_name"`
	APIBaseURL       string    `json:"api_base_url"`
	HasAPIKey        bool      `json:"has_api_key"`
	APIKeyHint       string    `json:"api_key_hint"`
	APIKeySource     string    `json:"api_key_source"` // "database" | "env" | "none"
	Enabled          bool      `json:"enabled"`
	MaxContextChunks int       `json:"max_context_chunks"`
	Temperature      float32   `json:"temperature"`
	UpdatedBy        string    `json:"updated_by"`
	UpdatedAt        time.Time `json:"updated_at"`

	// Champ interne non sérialisé contenant la clé déchiffrée en mémoire uniquement
	decryptedKey string
}

// UpdateSettingsInput est le payload reçu depuis la console Super-Admin.
type UpdateSettingsInput struct {
	Provider         string  `json:"provider"`
	ModelName        string  `json:"model_name"`
	APIBaseURL       string  `json:"api_base_url"`
	APIKey           string  `json:"api_key"`       // vide = conserver la clé existante
	ClearAPIKey      bool    `json:"clear_api_key"` // true = effacer la clé enregistrée
	Enabled          bool    `json:"enabled"`
	MaxContextChunks int     `json:"max_context_chunks"`
	Temperature      float32 `json:"temperature"`
}

// NormalizeProvider valide et normalise le fournisseur LLM.
func NormalizeProvider(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case ProviderGemini:
		return ProviderGemini
	case ProviderOpenAI:
		return ProviderOpenAI
	case ProviderOllama:
		return ProviderOllama
	default:
		return ProviderLocal
	}
}

// DefaultModelForProvider retourne un modèle par défaut pertinent.
func DefaultModelForProvider(provider string) string {
	switch NormalizeProvider(provider) {
	case ProviderGemini:
		return "gemini-2.5-flash"
	case ProviderOpenAI:
		return "gpt-4o-mini"
	case ProviderOllama:
		return "llama3.1"
	default:
		return ""
	}
}

// LoadSettings lit la configuration depuis PostgreSQL (prioritaire) avec repli optionnel .env.
func LoadSettings(ctx context.Context, pool *pgxpool.Pool, secretKey []byte) (*LLMSettings, error) {
	cfg := &LLMSettings{
		Provider:         ProviderLocal,
		ModelName:        "gemini-2.5-flash",
		Enabled:          true,
		MaxContextChunks: 6,
		Temperature:      0.15,
		APIKeySource:     "none",
	}

	if pool != nil {
		var keyEnc []byte
		err := pool.QueryRow(ctx, `
			SELECT provider, model_name, api_base_url, api_key_enc, api_key_hint, enabled, max_context_chunks, temperature, updated_by, updated_at
			FROM assistant_llm_settings
			WHERE id = 1
		`).Scan(
			&cfg.Provider,
			&cfg.ModelName,
			&cfg.APIBaseURL,
			&keyEnc,
			&cfg.APIKeyHint,
			&cfg.Enabled,
			&cfg.MaxContextChunks,
			&cfg.Temperature,
			&cfg.UpdatedBy,
			&cfg.UpdatedAt,
		)
		if err == nil {
			cfg.Provider = NormalizeProvider(cfg.Provider)
			if len(keyEnc) > 0 {
				if dec, decErr := DecryptAPIKey(keyEnc, secretKey); decErr == nil && dec != "" {
					cfg.decryptedKey = dec
					cfg.HasAPIKey = true
					cfg.APIKeySource = "database"
					if cfg.APIKeyHint == "" {
						cfg.APIKeyHint = MaskAPIKey(dec)
					}
				}
			}
		}
	}

	// Repli optionnel sur variables d'environnement si aucune clé n'est enregistrée en base
	if !cfg.HasAPIKey {
		if envKey := strings.TrimSpace(os.Getenv("ASSISTANT_LLM_API_KEY")); envKey != "" {
			cfg.decryptedKey = envKey
			cfg.HasAPIKey = true
			cfg.APIKeyHint = MaskAPIKey(envKey)
			cfg.APIKeySource = "env"
			if cfg.Provider == ProviderLocal {
				if envProv := strings.TrimSpace(os.Getenv("ASSISTANT_LLM_PROVIDER")); envProv != "" {
					cfg.Provider = NormalizeProvider(envProv)
				}
			}
			if envModel := strings.TrimSpace(os.Getenv("ASSISTANT_LLM_MODEL")); envModel != "" {
				cfg.ModelName = envModel
			}
		}
	}

	if cfg.MaxContextChunks < 2 || cfg.MaxContextChunks > 12 {
		cfg.MaxContextChunks = 6
	}
	if cfg.Temperature < 0 || cfg.Temperature > 1 {
		cfg.Temperature = 0.15
	}
	return cfg, nil
}

// SaveSettings enregistre la configuration Super-Admin et chiffre la clé API en AES-256-GCM.
func SaveSettings(ctx context.Context, pool *pgxpool.Pool, secretKey []byte, in UpdateSettingsInput, updatedBy string) (*LLMSettings, error) {
	if pool == nil {
		return nil, errors.New("pool PostgreSQL non initialisé")
	}
	prov := NormalizeProvider(in.Provider)
	model := strings.TrimSpace(in.ModelName)
	if model == "" && prov != ProviderLocal {
		model = DefaultModelForProvider(prov)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(in.APIBaseURL), "/")
	if err := ValidateAPIBaseURL(prov, baseURL); err != nil {
		return nil, err
	}
	maxChunks := in.MaxContextChunks
	if maxChunks < 2 {
		maxChunks = 6
	}
	if maxChunks > 12 {
		maxChunks = 12
	}
	temp := in.Temperature
	if temp < 0 {
		temp = 0.15
	}
	if temp > 1 {
		temp = 1.0
	}

	if in.ClearAPIKey {
		_, err := pool.Exec(ctx, `
			UPDATE assistant_llm_settings
			SET provider = $1, model_name = $2, api_base_url = $3,
				api_key_enc = NULL, api_key_hint = '',
				enabled = $4, max_context_chunks = $5, temperature = $6,
				updated_by = $7, updated_at = NOW()
			WHERE id = 1
		`, prov, model, baseURL, in.Enabled, maxChunks, temp, updatedBy)
		if err != nil {
			return nil, err
		}
	} else if trimmedKey := strings.TrimSpace(in.APIKey); trimmedKey != "" {
		enc, err := EncryptAPIKey(trimmedKey, secretKey)
		if err != nil {
			return nil, fmt.Errorf("chiffrement clé API échoué: %w", err)
		}
		hint := MaskAPIKey(trimmedKey)
		_, err = pool.Exec(ctx, `
			UPDATE assistant_llm_settings
			SET provider = $1, model_name = $2, api_base_url = $3,
				api_key_enc = $4, api_key_hint = $5,
				enabled = $6, max_context_chunks = $7, temperature = $8,
				updated_by = $9, updated_at = NOW()
			WHERE id = 1
		`, prov, model, baseURL, enc, hint, in.Enabled, maxChunks, temp, updatedBy)
		if err != nil {
			return nil, err
		}
	} else {
		// Conserver la clé déjà chiffrée en base
		_, err := pool.Exec(ctx, `
			UPDATE assistant_llm_settings
			SET provider = $1, model_name = $2, api_base_url = $3,
				enabled = $4, max_context_chunks = $5, temperature = $6,
				updated_by = $7, updated_at = NOW()
			WHERE id = 1
		`, prov, model, baseURL, in.Enabled, maxChunks, temp, updatedBy)
		if err != nil {
			return nil, err
		}
	}

	return LoadSettings(ctx, pool, secretKey)
}

const antiHallucinationSystemPrompt = `Tu es « Sanad Assistant », l'assistant réglementaire et opératoire officiel du logiciel SANAD PHARMA (homologation pharmaceutique, Dispositifs Médicaux, Pharmacovigilance BPPV v2.0 et GED GxP en Algérie — ANPP / MIPH).

RÈGLES ABSOLUES (CONFORMITÉ GxP / ZÉRO HALLUCINATION) :
1. Réponds UNIQUEMENT à partir des EXTRAITS OFFICIELS fournis dans le contexte ci-dessous.
2. N'invente JAMAIS de numéro de décret, d'arrêté, de délai, de montant en DZD ou de bouton logiciel absent du contexte.
3. Cite explicitement les références officielles présentes dans le contexte (ex. Décret exécutif n° ..., Arrêté du ..., Ligne Directrice LD-DEPP07, Guide SANAD).
4. Si le contexte ne contient pas l'information précise demandée, dis-le honnêtement et invite l'utilisateur à consulter directement le texte PDF correspondant ou le Pharmacien Directeur Technique (PDT).
5. Réponds en français clair, structuré (listes à puces courtes, étapes numérotées si c'est une procédure SANAD), concis et professionnel.
6. Pour une question d'utilisation du logiciel (menus, boutons, blocages, rôles), appuie-toi sur les fiches « Écran », « Verrou » et « Procédure pas-à-pas » ; si une ligne « ÉCRAN ACTUEL DE L'UTILISATEUR » est fournie, adapte la réponse à cet écran. Ne cite jamais de route technique, d'adresse, de mot de passe ou de code source.`

// GenerateSynthesizedAnswer appelle le fournisseur LLM configuré (Gemini, OpenAI ou Ollama) avec mémoire courte.
func GenerateSynthesizedAnswer(ctx context.Context, cfg *LLMSettings, question string, contextBlock string, history []ChatTurn) (string, error) {
	if cfg == nil || cfg.Provider == ProviderLocal {
		return "", errors.New("mode local uniquement")
	}

	var histBuf strings.Builder
	if len(history) > 0 {
		startIdx := 0
		if len(history) > 8 {
			startIdx = len(history) - 8
		}
		histBuf.WriteString("HISTORIQUE RÉCENT DE LA CONVERSATION :\n")
		for _, turn := range history[startIdx:] {
			txt := truncateString(turn.Text, 320)
			if txt == "" {
				continue
			}
			if turn.Role == "user" {
				histBuf.WriteString("- Utilisateur : ")
				histBuf.WriteString(txt)
				histBuf.WriteByte('\n')
			} else {
				histBuf.WriteString("- Assistant : ")
				histBuf.WriteString(txt)
				histBuf.WriteByte('\n')
			}
		}
		histBuf.WriteString("\n")
	}

	userPrompt := fmt.Sprintf("%sQUESTION UTILISATEUR :\n%s\n\nEXTRAITS OFFICIELS DE RÉFÉRENCE :\n%s\n\nRédige une réponse claire, naturelle, exacte et sourcée uniquement à partir des extraits ci-dessus.", histBuf.String(), question, contextBlock)

	timeout := 25 * time.Second
	if cfg.Provider == ProviderOllama {
		timeout = 55 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	switch cfg.Provider {
	case ProviderGemini:
		return callGemini(callCtx, cfg, antiHallucinationSystemPrompt, userPrompt)
	case ProviderOpenAI:
		return callOpenAI(callCtx, cfg, antiHallucinationSystemPrompt, userPrompt)
	case ProviderOllama:
		return callOllama(callCtx, cfg, antiHallucinationSystemPrompt, userPrompt)
	default:
		return "", fmt.Errorf("fournisseur LLM non supporté: %s", cfg.Provider)
	}
}

// CompletePrompt exécute un prompt structuré (Copilote IA Jalon 3.1) sur le fournisseur configuré (Gemini, OpenAI ou Ollama local).
func CompletePrompt(ctx context.Context, cfg *LLMSettings, systemPrompt, userPrompt string) (string, error) {
	if cfg == nil || !cfg.Enabled || cfg.Provider == ProviderLocal {
		return "", errors.New("mode local déterministe actif")
	}
	if (cfg.Provider == ProviderGemini || cfg.Provider == ProviderOpenAI) && strings.TrimSpace(cfg.decryptedKey) == "" {
		return "", errors.New("aucune clé API configurée")
	}
	timeout := 45 * time.Second
	if cfg.Provider == ProviderOllama {
		timeout = 90 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch cfg.Provider {
	case ProviderGemini:
		return callGemini(callCtx, cfg, systemPrompt, userPrompt)
	case ProviderOpenAI:
		return callOpenAI(callCtx, cfg, systemPrompt, userPrompt)
	case ProviderOllama:
		return callOllama(callCtx, cfg, systemPrompt, userPrompt)
	default:
		return "", fmt.Errorf("fournisseur LLM non supporté: %s", cfg.Provider)
	}
}

// TestConnection vérifie que le fournisseur LLM + clé API répondent correctement.
func TestConnection(ctx context.Context, cfg *LLMSettings) (string, int64, error) {
	start := time.Now()
	if cfg == nil || cfg.Provider == ProviderLocal {
		return "Mode Local actif (100 % hors-ligne, aucune API externe requise).", time.Since(start).Milliseconds(), nil
	}
	if (cfg.Provider == ProviderGemini || cfg.Provider == ProviderOpenAI) && strings.TrimSpace(cfg.decryptedKey) == "" {
		return "", 0, errors.New("aucune clé API configurée pour ce fournisseur")
	}

	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	pingPrompt := "Réponds uniquement par : OK SANAD."
	var resp string
	var err error
	switch cfg.Provider {
	case ProviderGemini:
		resp, err = callGemini(callCtx, cfg, "Tu es un test de connectivité.", pingPrompt)
	case ProviderOpenAI:
		resp, err = callOpenAI(callCtx, cfg, "Tu es un test de connectivité.", pingPrompt)
	case ProviderOllama:
		resp, err = callOllama(callCtx, cfg, "Tu es un test de connectivité.", pingPrompt)
	default:
		return "", 0, fmt.Errorf("fournisseur inconnu: %s", cfg.Provider)
	}
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return "", ms, err
	}
	return strings.TrimSpace(resp), ms, nil
}

func newSafeLLMHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 25 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func callGemini(ctx context.Context, cfg *LLMSettings, systemPrompt, userPrompt string) (string, error) {
	if strings.TrimSpace(cfg.decryptedKey) == "" {
		return "", errors.New("clé API Gemini manquante")
	}
	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		model = "gemini-2.5-flash"
	}
	base := strings.TrimRight(cfg.APIBaseURL, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", base, model)

	payload := map[string]any{
		"system_instruction": map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
		"generationConfig": map[string]any{
			"temperature":     cfg.Temperature,
			"maxOutputTokens": 900,
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", cfg.decryptedKey)

	client := newSafeLLMHTTPClient()
	client.Timeout = 95 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("appel Gemini impossible: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, truncateString(string(respBytes), 240))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("réponse Gemini illisible: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("réponse Gemini vide")
	}
	var sb strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		sb.WriteString(p.Text)
	}
	return strings.TrimSpace(sb.String()), nil
}

const maxGeminiOCRPDFBytes = 10 << 20 // 10 Mo max pour l'OCR multimodal inline_data

// ExtractTextFromPDFWithGeminiVision transcrit un PDF officiel public scanné (image) via Gemini multimodal.
// Réservé strictement aux textes réglementaires publics (ANPP / JORADP / MIPH) : ne jamais appeler sur des documents clients confidentiels.
func ExtractTextFromPDFWithGeminiVision(ctx context.Context, cfg *LLMSettings, pdfBytes []byte, title string) (string, error) {
	if cfg == nil || cfg.Provider != ProviderGemini || strings.TrimSpace(cfg.decryptedKey) == "" {
		return "", errors.New("OCR Gemini Vision non configuré")
	}
	if len(pdfBytes) == 0 {
		return "", errors.New("PDF vide")
	}
	if len(pdfBytes) > maxGeminiOCRPDFBytes {
		return "", fmt.Errorf("PDF trop volumineux pour OCR Gemini Vision (%d Mo > 10 Mo)", len(pdfBytes)/(1<<20))
	}

	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		model = "gemini-2.5-flash"
	}
	base := strings.TrimRight(cfg.APIBaseURL, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", base, model)

	prompt := "Effectue une transcription OCR fidèle, complète et mot à mot de ce document réglementaire officiel algérien (ANPP / JORADP / MIPH). " +
		"Conserve intégralement les numéros de notes, d'articles, dates, délais, montants, références légales et textes en français et/ou en arabe. " +
		"Restitue les tableaux sous forme de lignes lisibles. Ne résume pas, ne commente pas, n'ajoute aucune phrase d'introduction ou de conclusion."
	if strings.TrimSpace(title) != "" {
		prompt += "\nDocument : " + strings.TrimSpace(title)
	}

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]any{
					{
						"inline_data": map[string]string{
							"mime_type": "application/pdf",
							"data":      base64.StdEncoding.EncodeToString(pdfBytes),
						},
					},
					{
						"text": prompt,
					},
				},
			},
		},
		"generationConfig": map[string]any{
			"temperature":     0.0,
			"maxOutputTokens": 4096,
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	ocrCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ocrCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", cfg.decryptedKey)

	client := newSafeLLMHTTPClient()
	client.Timeout = 45 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("appel Gemini Vision OCR impossible: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Gemini Vision OCR HTTP %d: %s", resp.StatusCode, truncateString(string(respBytes), 240))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("réponse Gemini Vision OCR illisible: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("réponse Gemini Vision OCR vide")
	}
	var sb strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		sb.WriteString(p.Text)
	}
	return strings.TrimSpace(sb.String()), nil
}

func callOpenAI(ctx context.Context, cfg *LLMSettings, systemPrompt, userPrompt string) (string, error) {
	if strings.TrimSpace(cfg.decryptedKey) == "" {
		return "", errors.New("clé API OpenAI manquante")
	}
	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		model = "gpt-4o-mini"
	}
	base := strings.TrimRight(cfg.APIBaseURL, "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	endpoint := base + "/chat/completions"

	payload := map[string]any{
		"model":       model,
		"temperature": cfg.Temperature,
		"max_tokens":  900,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.decryptedKey)

	client := newSafeLLMHTTPClient()
	client.Timeout = 95 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("appel OpenAI impossible: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OpenAI HTTP %d: %s", resp.StatusCode, truncateString(string(respBytes), 240))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("réponse OpenAI illisible: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("réponse OpenAI vide")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func callOllama(ctx context.Context, cfg *LLMSettings, systemPrompt, userPrompt string) (string, error) {
	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		model = "llama3.1"
	}
	base := strings.TrimRight(cfg.APIBaseURL, "/")
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	endpoint := base + "/api/chat"

	payload := map[string]any{
		"model":  model,
		"stream": false,
		"options": map[string]any{
			"temperature": cfg.Temperature,
			"num_ctx":     4096,
			"num_predict": 512,
		},
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	client := newSafeLLMHTTPClient()
	client.Timeout = 95 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("appel Ollama (%s) impossible: %w", base, err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Ollama HTTP %d: %s", resp.StatusCode, truncateString(string(respBytes), 240))
	}

	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("réponse Ollama illisible: %w", err)
	}
	return strings.TrimSpace(parsed.Message.Content), nil
}

func truncateString(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// ValidateAPIBaseURL protège contre le SSRF sur les fournisseurs LLM cloud (Gemini / OpenAI)
// en exigeant HTTPS et en bloquant les adresses loopback, privées et link-local / cloud metadata.
func ValidateAPIBaseURL(provider, rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return errors.New("URL de base API LLM invalide")
	}
	scheme := strings.ToLower(u.Scheme)
	prov := NormalizeProvider(provider)
	if prov == ProviderOllama {
		if scheme != "http" && scheme != "https" {
			return errors.New("schéma Ollama invalide (http ou https requis)")
		}
		return nil
	}
	if scheme != "https" {
		return errors.New("seul le protocole HTTPS est autorisé pour une URL API LLM personnalisée")
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return errors.New("hôte local interdit pour une URL API LLM cloud")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedSSRFIP(ip) {
			return errors.New("adresse IP interne ou metadata interdite pour une URL API LLM cloud")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isBlockedSSRFIP(ip) {
				return errors.New("l'hôte API LLM résout vers une adresse interne interdite")
			}
		}
	}
	return nil
}

func isBlockedSSRFIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

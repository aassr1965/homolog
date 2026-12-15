package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SourceCitation représente un extrait documentaire sourcé renvoyé au frontend.
type SourceCitation struct {
	Title          string     `json:"title"`
	LegalReference string     `json:"legal_reference"`
	SourceType     string     `json:"source_type"`
	SectionLabel   string     `json:"section_label"`
	WatchItemID    *uuid.UUID `json:"watch_item_id,omitempty"`
	Excerpt        string     `json:"excerpt"`
	Score          float64    `json:"score"`
}

// AskRequest représente une question utilisateur à Sanad Assistant.
type AskRequest struct {
	Question string `json:"question"`
	Scope    string `json:"scope"` // "all" | "regulatory" | "guide" | "fees_sla"
}

// AskResponse est la réponse structurée (Niveau 1 local ou Niveau 2 IA RAG).
type AskResponse struct {
	Mode           string           `json:"mode"`    // "local" | "gemini" | "openai" | "ollama"
	Model          string           `json:"model"`   // nom du modèle si LLM actif
	Answer         string           `json:"answer"`  // réponse rédigée
	Sources        []SourceCitation `json:"sources"` // extraits cliquables (avec lien PDF si watch_item_id présent)
	IndexedChunks  int              `json:"indexed_chunks"`
	LatencyMs      int64            `json:"latency_ms"`
	FallbackReason string           `json:"fallback_reason,omitempty"`
}

// PublicStatus expose l'état de l'assistant aux utilisateurs connectés (sans aucune donnée sensible).
type PublicStatus struct {
	Enabled        bool   `json:"enabled"`
	Mode           string `json:"mode"` // "local" | "gemini" | "openai" | "ollama"
	ModelName      string `json:"model_name"`
	IndexedChunks  int    `json:"indexed_chunks"`
	RegulatoryDocs int    `json:"regulatory_docs"`
	GuideDocs      int    `json:"guide_docs"`
}

// Service orchestre la recherche documentaire et la synthèse optionnelle LLM.
type Service struct {
	pool      *pgxpool.Pool
	secretKey []byte
}

func NewService(pool *pgxpool.Pool, masterSecret string) *Service {
	return &Service{
		pool:      pool,
		secretKey: DeriveSecretKey(masterSecret),
	}
}

// GetPublicStatus retourne l'état courant pour l'interface utilisateur.
func (s *Service) GetPublicStatus(ctx context.Context) (*PublicStatus, error) {
	cfg, _ := LoadSettings(ctx, s.pool, s.secretKey)
	st := &PublicStatus{
		Enabled: cfg.Enabled,
		Mode:    ProviderLocal,
	}
	if cfg.Provider != ProviderLocal && (cfg.HasAPIKey || cfg.Provider == ProviderOllama) {
		st.Mode = cfg.Provider
		st.ModelName = cfg.ModelName
	}
	if s.pool != nil {
		_ = s.pool.QueryRow(ctx, `
			SELECT
				COUNT(*),
				COUNT(DISTINCT CASE WHEN source_type = 'regulatory_pdf' THEN source_key END),
				COUNT(DISTINCT CASE WHEN source_type <> 'regulatory_pdf' THEN source_key END)
			FROM assistant_knowledge_chunks
		`).Scan(&st.IndexedChunks, &st.RegulatoryDocs, &st.GuideDocs)
	}
	return st, nil
}

// GetSuperAdminSettings retourne la configuration complète (clé masquée) + statistiques d'index.
func (s *Service) GetSuperAdminSettings(ctx context.Context) (*LLMSettings, *PublicStatus, error) {
	cfg, err := LoadSettings(ctx, s.pool, s.secretKey)
	if err != nil {
		return nil, nil, err
	}
	st, _ := s.GetPublicStatus(ctx)
	return cfg, st, nil
}

// UpdateSuperAdminSettings enregistre la configuration LLM.
func (s *Service) UpdateSuperAdminSettings(ctx context.Context, in UpdateSettingsInput, updatedBy string) (*LLMSettings, error) {
	return SaveSettings(ctx, s.pool, s.secretKey, in, updatedBy)
}

// TestSuperAdminConnection teste la connexion avec les paramètres enregistrés ou ceux fournis dans la requête.
func (s *Service) TestSuperAdminConnection(ctx context.Context, override *UpdateSettingsInput) (string, int64, error) {
	cfg, err := LoadSettings(ctx, s.pool, s.secretKey)
	if err != nil {
		return "", 0, err
	}
	if override != nil {
		if strings.TrimSpace(override.Provider) != "" {
			cfg.Provider = NormalizeProvider(override.Provider)
		}
		if strings.TrimSpace(override.ModelName) != "" {
			cfg.ModelName = strings.TrimSpace(override.ModelName)
		}
		if strings.TrimSpace(override.APIBaseURL) != "" {
			cfg.APIBaseURL = strings.TrimRight(strings.TrimSpace(override.APIBaseURL), "/")
		}
		if strings.TrimSpace(override.APIKey) != "" {
			cfg.decryptedKey = strings.TrimSpace(override.APIKey)
			cfg.HasAPIKey = true
		}
	}
	return TestConnection(ctx, cfg)
}

// Reindex relance l'indexation de tous les PDF officiels et fiches guides.
func (s *Service) Reindex(ctx context.Context) (*IndexStats, error) {
	return ReindexAll(ctx, s.pool)
}

// Ask exécute la recherche hybride (PostgreSQL FTS FR + Simple + fallback ILIKE) puis, si un LLM est actif,
// génère une synthèse sourcée avec bascule automatique en Niveau 1 en cas d'erreur ou d'absence de clé.
func (s *Service) Ask(ctx context.Context, req AskRequest) (*AskResponse, error) {
	start := time.Now()
	question := strings.TrimSpace(req.Question)
	if len(question) < 2 {
		return nil, fmt.Errorf("veuillez saisir une question d'au moins 2 caractères")
	}
	if len(question) > 1000 {
		question = question[:1000]
	}

	cfg, _ := LoadSettings(ctx, s.pool, s.secretKey)
	if !cfg.Enabled {
		return nil, fmt.Errorf("Sanad Assistant est temporairement désactivé par l'administrateur")
	}

	limit := cfg.MaxContextChunks
	if limit < 4 {
		limit = 6
	}

	sources, totalChunks, err := s.searchChunks(ctx, question, req.Scope, limit)
	if err != nil {
		return nil, err
	}

	resp := &AskResponse{
		Mode:          ProviderLocal,
		Sources:       sources,
		IndexedChunks: totalChunks,
	}

	if len(sources) == 0 {
		resp.Answer = "Je n'ai trouvé aucun passage correspondant directement dans la base réglementaire ANPP/JORADP ni dans le guide SANAD PHARMA.\n\nConseils :\n• Essayez des mots-clés plus courts (ex. « agrément », « BPPV », « LD-DEPP07 », « redevances », « CTD », « Décret 21-82 »).\n• Vérifiez le filtre de périmètre sélectionné (« Tout », « Textes ANPP », « Guide SANAD »)."
		resp.LatencyMs = time.Since(start).Milliseconds()
		return resp, nil
	}

	// Si un fournisseur LLM (Gemini / OpenAI / Ollama) est configuré et actif -> Niveau 2 (RAG)
	if cfg.Provider != ProviderLocal && (cfg.HasAPIKey || cfg.Provider == ProviderOllama) {
		var ctxBuf strings.Builder
		for i, src := range sources {
			ctxBuf.WriteString(fmt.Sprintf("--- SOURCE [%d] ---\nTitre : %s\nRéférence : %s\nCatégorie : %s\nExtrait :\n%s\n\n",
				i+1, src.Title, src.LegalReference, src.SectionLabel, src.Excerpt))
		}
		aiAnswer, aiErr := GenerateSynthesizedAnswer(ctx, cfg, question, ctxBuf.String())
		if aiErr == nil && strings.TrimSpace(aiAnswer) != "" {
			resp.Mode = cfg.Provider
			resp.Model = cfg.ModelName
			resp.Answer = aiAnswer
			resp.LatencyMs = time.Since(start).Milliseconds()
			return resp, nil
		}
		if aiErr != nil {
			resp.FallbackReason = "Bascule automatique en mode local (IA externe indisponible : " + truncateString(aiErr.Error(), 120) + ")"
		}
	}

	// Niveau 1 : réponse locale structurée et sourcée (100 % déterministe, zéro hallucination)
	resp.Answer = buildLocalAnswer(question, sources)
	resp.LatencyMs = time.Since(start).Milliseconds()
	return resp, nil
}

func (s *Service) searchChunks(ctx context.Context, question, scope string, limit int) ([]SourceCitation, int, error) {
	if s.pool == nil {
		return nil, 0, fmt.Errorf("base de données non disponible")
	}

	var totalChunks int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM assistant_knowledge_chunks`).Scan(&totalChunks)

	scopeClause := ""
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "regulatory":
		scopeClause = " AND source_type = 'regulatory_pdf' "
	case "guide":
		scopeClause = " AND source_type = 'guide_sanad' "
	case "fees_sla":
		scopeClause = " AND source_type IN ('fee_schedule', 'sla', 'regulatory_pdf') "
	}

	foldedQuestion := FoldAccents(question)
	keywords := extractSignificantKeywords(foldedQuestion)
	relaxedQuery := buildRelaxedORQuery(keywords)

	// 1. Recherche hybride PostgreSQL FTS insensible aux accents (tsv_folded + tsv_fr + tsv_simple + trigramme titre)
	querySQL := `
		WITH q AS (
			SELECT
				websearch_to_tsquery('french', $1) AS tq_folded,
				websearch_to_tsquery('simple', $1) AS tq_simple,
				plainto_tsquery('french', $1) AS pq_folded,
				CASE WHEN $2 <> '' THEN to_tsquery('french', $2) ELSE NULL END AS tq_relaxed
		)
		SELECT
			title,
			legal_reference,
			source_type,
			section_label,
			watch_item_id,
			content,
			(
				ts_rank_cd(tsv_folded, q.tq_folded) * 2.4 +
				ts_rank_cd(tsv_simple, q.tq_simple) * 1.6 +
				ts_rank_cd(tsv_folded, q.pq_folded) * 1.0 +
				CASE WHEN q.tq_relaxed IS NOT NULL THEN ts_rank_cd(tsv_folded, q.tq_relaxed) * 0.7 ELSE 0.0 END +
				word_similarity($1, search_text_folded) * 1.2 +
				CASE WHEN source_type IN ('guide_sanad', 'sla', 'fee_schedule') THEN 0.08 ELSE 0.0 END
			)::float8 AS score
		FROM assistant_knowledge_chunks, q
		WHERE (
			tsv_folded @@ q.tq_folded
			OR tsv_simple @@ q.tq_simple
			OR tsv_folded @@ q.pq_folded
			OR (q.tq_relaxed IS NOT NULL AND tsv_folded @@ q.tq_relaxed)
			OR word_similarity($1, search_text_folded) >= 0.42
		) ` + scopeClause + `
		ORDER BY score DESC, chunk_index ASC
		LIMIT $3
	`

	rows, err := s.pool.Query(ctx, querySQL, foldedQuestion, relaxedQuery, limit*3)
	if err != nil {
		return nil, totalChunks, err
	}
	defer rows.Close()

	var results []SourceCitation
	seenSource := make(map[string]int)
	for rows.Next() {
		var c SourceCitation
		if err := rows.Scan(&c.Title, &c.LegalReference, &c.SourceType, &c.SectionLabel, &c.WatchItemID, &c.Excerpt, &c.Score); err != nil {
			continue
		}
		// Maximum 2 chunks par même document pour diversifier les sources
		dedupKey := c.Title + "|" + c.LegalReference
		if seenSource[dedupKey] >= 2 {
			continue
		}
		seenSource[dedupKey]++
		results = append(results, c)
		if len(results) >= limit {
			break
		}
	}
	rows.Close()

	// 2. Fallback tolérant aux fautes d'orthographe (pg_trgm word_similarity + ILIKE sans accents)
	if len(results) == 0 && len(keywords) > 0 {
		fuzzyTerm := keywords[0]
		for _, kw := range keywords {
			if len(kw) > len(fuzzyTerm) {
				fuzzyTerm = kw
			}
		}
		likePattern := "%" + fuzzyTerm + "%"
		fallbackSQL := `
			SELECT
				title,
				legal_reference,
				source_type,
				section_label,
				watch_item_id,
				content,
				GREATEST(
					word_similarity($1, search_text_folded),
					word_similarity($1, sanad_fold_text(left(content, 1000)))
				)::float8 AS score
			FROM assistant_knowledge_chunks
			WHERE (
				search_text_folded LIKE $2
				OR sanad_fold_text(content) LIKE $2
				OR word_similarity($1, search_text_folded) >= 0.35
				OR word_similarity($1, sanad_fold_text(left(content, 1000))) >= 0.38
			) ` + scopeClause + `
			ORDER BY score DESC, chunk_index ASC
			LIMIT $3
		`
		fRows, fErr := s.pool.Query(ctx, fallbackSQL, fuzzyTerm, likePattern, limit*2)
		if fErr == nil {
			defer fRows.Close()
			for fRows.Next() {
				var c SourceCitation
				if err := fRows.Scan(&c.Title, &c.LegalReference, &c.SourceType, &c.SectionLabel, &c.WatchItemID, &c.Excerpt, &c.Score); err == nil {
					dedupKey := c.Title + "|" + c.LegalReference
					if seenSource[dedupKey] >= 2 {
						continue
					}
					seenSource[dedupKey]++
					results = append(results, c)
					if len(results) >= limit {
						break
					}
				}
			}
		}
	}

	return results, totalChunks, nil
}

// FoldAccents supprime les accents latins et met en minuscules (aligné sur la fonction SQL sanad_fold_text).
func FoldAccents(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
		"ç", "c",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ñ", "n",
		"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ý", "y", "ÿ", "y",
		"œ", "oe", "æ", "ae",
		"’", "'",
	)
	return replacer.Replace(s)
}

// buildRelaxedORQuery génère une expression tsquery OR sécurisée (ex. "agrement:* | fabrication:*") pour tolérer un mot manquant ou une faute partielle.
func buildRelaxedORQuery(keywords []string) string {
	var parts []string
	for _, kw := range keywords {
		clean := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 0x0600 && r <= 0x06FF) {
				return r
			}
			return -1
		}, kw)
		if len(clean) >= 3 {
			parts = append(parts, clean+":*")
		}
		if len(parts) >= 8 {
			break
		}
	}
	return strings.Join(parts, " | ")
}

func extractSignificantKeywords(q string) []string {
	stop := map[string]bool{
		"le": true, "la": true, "les": true, "de": true, "du": true, "des": true, "un": true, "une": true,
		"et": true, "ou": true, "en": true, "au": true, "aux": true, "pour": true, "par": true, "sur": true,
		"dans": true, "avec": true, "sans": true, "quel": true, "quels": true, "quelle": true, "quelles": true,
		"comment": true, "est": true, "sont": true, "que": true, "qui": true, "quoi": true, "faire": true,
	}
	replacer := strings.NewReplacer("?", " ", "!", " ", ",", " ", ";", " ", ":", " ", "(", " ", ")", " ", "'", " ", "’", " ", "\"", " ")
	tokens := strings.Fields(strings.ToLower(replacer.Replace(q)))
	var out []string
	for _, t := range tokens {
		if len(t) >= 3 && !stop[t] {
			out = append(out, t)
		}
	}
	return out
}

func buildLocalAnswer(question string, sources []SourceCitation) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Voici les passages les plus pertinents trouvés dans la base officielle SANAD PHARMA pour « %s » :\n\n", question))

	top := sources
	if len(top) > 3 {
		top = top[:3]
	}
	for i, src := range top {
		label := src.Title
		if src.LegalReference != "" && !strings.Contains(label, src.LegalReference) {
			label += " (" + src.LegalReference + ")"
		}
		excerpt := strings.TrimSpace(src.Excerpt)
		if len([]rune(excerpt)) > 520 {
			excerpt = string([]rune(excerpt)[:520]) + "…"
		}
		sb.WriteString(fmt.Sprintf("%d. **%s**\n%s\n\n", i+1, label, excerpt))
	}

	sb.WriteString("Cliquez sur les cartes sources ci-dessous pour ouvrir directement le PDF officiel correspondant.")
	return sb.String()
}

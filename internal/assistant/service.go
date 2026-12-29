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

// ChatTurn représente un échange précédent dans la conversation courante (mémoire courte).
type ChatTurn struct {
	Role string `json:"role"` // "user" | "bot"
	Text string `json:"text"`
}

// AskRequest représente une question utilisateur à Sanad Assistant.
type AskRequest struct {
	Question    string     `json:"question"`
	Scope       string     `json:"scope"`        // "all" | "regulatory" | "guide" | "usage" | "fees_sla"
	History     []ChatTurn `json:"history"`      // jusqu'aux 8 derniers messages pour les questions de suivi
	CurrentView string     `json:"current_view"` // module UI actif (liste blanche) pour prioriser l'aide contextuelle

	// Caller est renseigné exclusivement côté serveur depuis la session (jamais désérialisé).
	// Absent = niveau de visibilité le plus restrictif.
	Caller *CallerContext `json:"-"`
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
	AppDocs        int    `json:"app_docs"`
}

// Service orchestre la recherche documentaire et la synthèse optionnelle LLM.
type Service struct {
	pool      *pgxpool.Pool
	secretKey []byte
}

func NewService(pool *pgxpool.Pool, masterSecret string) *Service {
	key := DeriveSecretKey(masterSecret)
	SetDefaultSecretKey(key)
	return &Service{
		pool:      pool,
		secretKey: key,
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
				COUNT(DISTINCT CASE WHEN source_type <> 'regulatory_pdf' AND source_type NOT LIKE 'app\_%' THEN source_key END),
				COUNT(DISTINCT CASE WHEN source_type LIKE 'app\_%' THEN source_key END)
			FROM assistant_knowledge_chunks
		`).Scan(&st.IndexedChunks, &st.RegulatoryDocs, &st.GuideDocs, &st.AppDocs)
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
		origBaseURL := cfg.APIBaseURL
		if strings.TrimSpace(override.Provider) != "" {
			cfg.Provider = NormalizeProvider(override.Provider)
		}
		if strings.TrimSpace(override.ModelName) != "" {
			cfg.ModelName = strings.TrimSpace(override.ModelName)
		}
		if strings.TrimSpace(override.APIBaseURL) != "" {
			newBase := strings.TrimRight(strings.TrimSpace(override.APIBaseURL), "/")
			if err := ValidateAPIBaseURL(cfg.Provider, newBase); err != nil {
				return "", 0, err
			}
			// Ne jamais envoyer une clé API déjà enregistrée en base vers une URL surchargée non enregistrée
			// (non applicable à Ollama / Local qui n'envoient aucune clé API).
			if cfg.Provider != ProviderOllama && cfg.Provider != ProviderLocal && newBase != origBaseURL && strings.TrimSpace(override.APIKey) == "" {
				return "", 0, fmt.Errorf("veuillez resaisir la clé API pour tester une nouvelle URL de base")
			}
			cfg.APIBaseURL = newBase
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
	return ReindexAllWithKey(ctx, s.pool, s.secretKey)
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

	view := NormalizeView(req.CurrentView)
	searchQuestion := enrichSearchQueryWithHistory(question, req.History)
	sources, totalChunks, err := s.searchChunks(ctx, searchQuestion, req.Scope, view, req.Caller, limit)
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

	// Si un fournisseur LLM (Gemini / OpenAI / Ollama) est configuré et actif -> Niveau 2 (RAG avec mémoire courte)
	if cfg.Provider != ProviderLocal && (cfg.HasAPIKey || cfg.Provider == ProviderOllama) {
		var ctxBuf strings.Builder
		if label := ViewLabel(view); label != "" {
			ctxBuf.WriteString("ÉCRAN ACTUEL DE L'UTILISATEUR : ")
			ctxBuf.WriteString(label)
			ctxBuf.WriteString("\n\n")
		}
		for i, src := range sources {
			ctxBuf.WriteString(fmt.Sprintf("--- SOURCE [%d] ---\nTitre : %s\nRéférence : %s\nCatégorie : %s\nExtrait :\n%s\n\n",
				i+1, src.Title, src.LegalReference, src.SectionLabel, src.Excerpt))
		}
		aiAnswer, aiErr := GenerateSynthesizedAnswer(ctx, cfg, question, ctxBuf.String(), req.History)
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

func (s *Service) searchChunks(ctx context.Context, question, scope, view string, caller *CallerContext, limit int) ([]SourceCitation, int, error) {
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
		scopeClause = " AND source_type IN ('guide_sanad', 'sla', 'fee_schedule', 'app_ui_catalog', 'app_rules_workflow', 'app_procedure_oq') "
	case "usage":
		scopeClause = " AND source_type IN ('guide_sanad', 'app_ui_catalog', 'app_rules_workflow', 'app_procedure_oq') "
	case "fees_sla":
		scopeClause = " AND source_type IN ('fee_schedule', 'sla', 'regulatory_pdf') "
	}

	foldedQuestion := FoldAccents(question)
	expandedKeywords := ExpandNaturalLanguageKeywords(foldedQuestion)
	keywords := extractSignificantKeywords(foldedQuestion)
	allKeywords := mergeUniqueStrings(keywords, expandedKeywords)
	coreORQuery := buildRelaxedORQuery(keywords)
	relaxedQuery := buildRelaxedORQuery(allKeywords)
	coreSearchText := strings.TrimSpace(strings.Join(keywords, " "))
	if coreSearchText == "" {
		coreSearchText = foldedQuestion
	}

	// 1. Recherche hybride PostgreSQL FTS insensible aux accents (tsv_folded + tsv_simple + trigramme titre)
	// Priorité forte aux mots-clés exacts de l'utilisateur ($1 / $8), l'expansion sémantique ($2) servant au rappel secondaire.
	querySQL := `
		WITH q AS (
			SELECT
				websearch_to_tsquery('french', $1) AS tq_folded,
				websearch_to_tsquery('simple', $1) AS tq_simple,
				plainto_tsquery('french', $1) AS pq_folded,
				CASE WHEN $8 <> '' THEN to_tsquery('french', $8) ELSE NULL END AS tq_core_fr,
				CASE WHEN $8 <> '' THEN to_tsquery('simple', $8) ELSE NULL END AS tq_core_simple,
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
				ts_rank_cd(tsv_folded, q.tq_folded) * 2.8 +
				ts_rank_cd(tsv_simple, q.tq_simple) * 2.2 +
				ts_rank_cd(tsv_folded, q.pq_folded) * 1.2 +
				CASE WHEN q.tq_core_fr IS NOT NULL THEN ts_rank_cd(tsv_folded, q.tq_core_fr) * 2.4 ELSE 0.0 END +
				CASE WHEN q.tq_core_simple IS NOT NULL THEN ts_rank_cd(tsv_simple, q.tq_core_simple) * 2.0 ELSE 0.0 END +
				CASE WHEN q.tq_relaxed IS NOT NULL THEN ts_rank_cd(tsv_folded, q.tq_relaxed) * 0.45 ELSE 0.0 END +
				word_similarity($1, search_text_folded) * 1.6 +
				CASE WHEN source_type IN ('guide_sanad', 'sla', 'fee_schedule', 'app_ui_catalog', 'app_rules_workflow', 'app_procedure_oq') THEN 0.12 ELSE 0.0 END +
				CASE WHEN $4::text <> '' AND domain_module = $4::text THEN 0.35 ELSE 0.0 END
			)::float8 AS score
		FROM assistant_knowledge_chunks, q
		WHERE (
			tsv_folded @@ q.tq_folded
			OR tsv_simple @@ q.tq_simple
			OR tsv_folded @@ q.pq_folded
			OR (q.tq_core_fr IS NOT NULL AND tsv_folded @@ q.tq_core_fr)
			OR (q.tq_core_simple IS NOT NULL AND tsv_simple @@ q.tq_core_simple)
			OR (q.tq_relaxed IS NOT NULL AND tsv_folded @@ q.tq_relaxed)
			OR word_similarity($1, search_text_folded) >= 0.42
		) ` + scopeClause + rbacClause(5, 6, 7) + `
		ORDER BY score DESC, chunk_index ASC
		LIMIT $3
	`

	scopes := caller.VisibleScopes()
	perms := caller.PermissionList()
	isSuper := caller.IsSuperAdmin()
	rows, err := s.pool.Query(ctx, querySQL, coreSearchText, relaxedQuery, limit*3, view, scopes, perms, isSuper, coreORQuery)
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
	if len(results) == 0 && len(allKeywords) > 0 {
		fuzzyTerm := allKeywords[0]
		for _, kw := range allKeywords {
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
			) ` + scopeClause + rbacClause(4, 5, 6) + `
			ORDER BY score DESC, chunk_index ASC
			LIMIT $3
		`
		fRows, fErr := s.pool.Query(ctx, fallbackSQL, fuzzyTerm, likePattern, limit*2, scopes, perms, isSuper)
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

// rbacClause génère le filtre de cloisonnement (niveau de visibilité + permissions requises).
// Les numéros de paramètres sont fournis par l'appelant : visibilités ($scopes text[]),
// permissions de la session ($perms text[]) et indicateur Super-Admin ($super bool).
func rbacClause(scopes, perms, super int) string {
	return fmt.Sprintf(` AND visibility_scope = ANY($%d::text[])
		AND (cardinality(required_permissions) = 0 OR $%d::bool OR required_permissions && $%d::text[]) `, scopes, super, perms)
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
		if len(parts) >= 12 {
			break
		}
	}
	return strings.Join(parts, " | ")
}

type semanticRule struct {
	triggers []string
	add      []string
}

var pharmaSemanticRules = []semanticRule{
	{
		triggers: []string{"bouton", "grise", "bloque", "impossible", "menu", "onglet", "ecran", "droit", "acces", "permission", "verrou", "visible", "apparait"},
		add:      []string{"permission", "verrou", "module", "habilitation"},
	},
	{
		triggers: []string{"coute", "cout", "tarif", "prix", "payer", "paiement", "frais", "montant", "dinar", "dzd", "tresor", "virement"},
		add:      []string{"redevances", "bareme", "bordereau", "versement"},
	},
	{
		triggers: []string{"allergie", "allergique", "choc", "anaphylactique", "reaction", "deces", "mort", "hospitalisation", "secondaire", "indesirable", "patient", "accident", "toxicite"},
		add:      []string{"pharmacovigilance", "bppv", "eig", "icsr", "cnpm", "delai"},
	},
	{
		triggers: []string{"usine", "labo", "laboratoire", "locaux", "ouvrir", "creer", "societe", "entreprise", "site", "fabriquer", "produire"},
		add:      []string{"etablissement", "agrement", "fabrication", "decret", "21-82"},
	},
	{
		triggers: []string{"changer", "changement", "modifier", "modification", "fournisseur", "matiere", "excipient", "dosage", "notice", "etiquette", "conditionnement"},
		add:      []string{"variation", "ld-depp07", "type"},
	},
	{
		triggers: []string{"importer", "importation", "etranger", "douane", "devise", "liberer", "echantillon"},
		add:      []string{"importation", "liberation", "lot", "dce"},
	},
	{
		triggers: []string{"dispositif", "materiel", "consommable", "reactif", "implant", "seringue", "appareil", "iso"},
		add:      []string{"dispositifs", "medicaux", "homologation", "13485"},
	},
	{
		triggers: []string{"signature", "signer", "valider", "verifier", "parapheur", "double", "approbation"},
		add:      []string{"maker", "checker", "signature", "electronique", "pdt"},
	},
	{
		triggers: []string{"scanner", "numeriser", "photo", "camera", "imprimante", "ocr"},
		add:      []string{"scanner", "ocr", "numerisation", "ged"},
	},
	{
		triggers: []string{"complement", "reserve", "question", "bloquer", "horloge", "reponse"},
		add:      []string{"complements", "anpp", "deficiency", "delai"},
	},
	{
		triggers: []string{"rappel", "retrait", "defectueux", "alerte"},
		add:      []string{"rappel", "lot", "retrait"},
	},
	{
		triggers: []string{"inspection", "audit", "ecart", "conformite"},
		add:      []string{"inspection", "bpf"},
	},
	{
		triggers: []string{"capa", "voe", "deviation", "ishikawa", "eqms", "change control", "reclamation"},
		add:      []string{"capa", "voe", "eqms", "deviation"},
	},
	{
		triggers: []string{"renouvellement", "renouveler", "quinquennal", "expiration", "expirer"},
		add:      []string{"renouvellement", "enregistrement", "decision"},
	},
	{
		triggers: []string{"bioequivalence", "generique", "biowaiver", "clinique"},
		add:      []string{"bioequivalence", "generique", "module"},
	},
	{
		triggers: []string{"stabilite", "peremption", "conservation", "climatique"},
		add:      []string{"stabilite", "module", "zone"},
	},
}

// ExpandNaturalLanguageKeywords enrichit une question familière ou sans jargon avec les termes réglementaires ANPP/SANAD équivalents.
func ExpandNaturalLanguageKeywords(foldedQuestion string) []string {
	var extra []string
	seen := make(map[string]bool)
	for _, rule := range pharmaSemanticRules {
		matched := false
		for _, trig := range rule.triggers {
			if strings.Contains(foldedQuestion, trig) {
				matched = true
				break
			}
		}
		if matched {
			for _, term := range rule.add {
				if !seen[term] {
					seen[term] = true
					extra = append(extra, term)
				}
			}
		}
	}
	return extra
}

func mergeUniqueStrings(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// enrichSearchQueryWithHistory associe la question précédente si la question courante est une relance courte (ex. "Et pour l'importation ?").
func enrichSearchQueryWithHistory(question string, history []ChatTurn) string {
	if len(history) == 0 {
		return question
	}
	kws := extractSignificantKeywords(FoldAccents(question))
	if len(kws) >= 4 {
		return question
	}
	// Retrouver la dernière question utilisateur
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			prev := strings.TrimSpace(history[i].Text)
			if prev != "" && prev != question {
				return prev + " " + question
			}
			break
		}
	}
	return question
}

func extractSignificantKeywords(q string) []string {
	stop := map[string]bool{
		"le": true, "la": true, "les": true, "de": true, "du": true, "des": true, "un": true, "une": true,
		"et": true, "ou": true, "en": true, "au": true, "aux": true, "pour": true, "par": true, "sur": true,
		"dans": true, "avec": true, "sans": true, "quel": true, "quels": true, "quelle": true, "quelles": true,
		"comment": true, "est": true, "sont": true, "que": true, "qui": true, "quoi": true, "faire": true,
		"veut": true, "dire": true, "signifie": true, "signification": true, "definition": true, "definit": true,
		"cest": true, "pourquoi": true, "quand": true, "peut": true, "peux": true, "faut": true, "avoir": true,
		"etre": true, "fait": true, "plus": true, "tres": true, "bien": true, "tout": true, "tous": true,
		"toute": true, "toutes": true, "mon": true, "ton": true, "son": true, "mes": true, "tes": true,
		"ses": true, "notre": true, "votre": true, "leur": true, "chez": true, "vers": true, "entre": true,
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

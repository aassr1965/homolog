package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/ged"
)

const (
	chunkTargetChars  = 1200
	chunkOverlapChars = 160
	maxChunksPerDoc   = 140
)

// IndexStats résume l'état de l'index de connaissances Sanad Assistant.
type IndexStats struct {
	TotalChunks      int `json:"total_chunks"`
	RegulatoryPDFs   int `json:"regulatory_pdfs"`
	GuideEntries     int `json:"guide_entries"`
	IndexedWatchPDF  int `json:"indexed_watch_pdfs"`
	AppKnowledge     int `json:"app_knowledge"`
	OCRUsedGemini    int `json:"ocr_used_gemini"`
	OCRUsedTesseract int `json:"ocr_used_tesseract"`
	Errors           int `json:"errors"`
}

var (
	defaultSecretKeyMu sync.RWMutex
	defaultSecretKey   []byte
)

// SetDefaultSecretKey mémorise la clé dérivée (AES-256) afin que ReindexAll et TriggerAsyncReindex
// puissent utiliser la clé API Gemini Super-Admin pour l'OCR des PDF réglementaires publics scannés.
func SetDefaultSecretKey(key []byte) {
	defaultSecretKeyMu.Lock()
	defer defaultSecretKeyMu.Unlock()
	if len(key) == 0 {
		defaultSecretKey = nil
		return
	}
	cp := make([]byte, len(key))
	copy(cp, key)
	defaultSecretKey = cp
}

func getDefaultSecretKey() []byte {
	defaultSecretKeyMu.RLock()
	defer defaultSecretKeyMu.RUnlock()
	if len(defaultSecretKey) == 0 {
		return nil
	}
	cp := make([]byte, len(defaultSecretKey))
	copy(cp, defaultSecretKey)
	return cp
}

// ReindexAll indexe (de manière idempotente) les fiches du guide SANAD, les barèmes actifs
// et tous les PDF officiels présents dans regulatory_watch_documents.
func ReindexAll(ctx context.Context, pool *pgxpool.Pool) (*IndexStats, error) {
	return ReindexAllWithKey(ctx, pool, getDefaultSecretKey())
}

// ReindexAllWithKey exécute l'indexation complète en activant l'OCR Gemini Vision (si configuré)
// pour les PDF officiels publics scannés en image, avec repli automatique sur Tesseract local.
func ReindexAllWithKey(ctx context.Context, pool *pgxpool.Pool, secretKey []byte) (*IndexStats, error) {
	if pool == nil {
		return &IndexStats{}, fmt.Errorf("pool PostgreSQL non initialisé")
	}
	stats := &IndexStats{}

	var llmCfg *LLMSettings
	if len(secretKey) > 0 {
		if cfg, err := LoadSettings(ctx, pool, secretKey); err == nil {
			llmCfg = cfg
		}
	}
	canUseGeminiVision := llmCfg != nil && llmCfg.Enabled && llmCfg.Provider == ProviderGemini && llmCfg.HasAPIKey && strings.TrimSpace(llmCfg.decryptedKey) != ""

	// 1. Indexation des fiches opératoires et synthèses SLA/Redevances embarquées
	for _, entry := range BuiltinGuideEntries {
		if err := upsertChunksForSource(ctx, pool, entry.SourceType, entry.Key, nil, entry.Title, entry.LegalReference, entry.SectionLabel, entry.Content, chunkMeta{}); err != nil {
			log.Printf("[SanadAssistant] Erreur indexation guide %s: %v", entry.Key, err)
			stats.Errors++
		} else {
			stats.GuideEntries++
		}
	}

	// 1bis. Base fonctionnelle dérivée du code (catalogue UI, règles métier/RBAC, procédures OQ/PQ)
	indexAppKnowledge(ctx, pool, stats)

	// 2. Indexation dynamique des PDF officiels de la Base Juridique Globale (regulatory_watch_items + regulatory_watch_documents)
	rows, err := pool.Query(ctx, `
		SELECT
			w.id,
			COALESCE(w.title_fr, ''),
			COALESCE(w.legal_reference, ''),
			COALESCE(w.category, ''),
			COALESCE(w.summary_fr, '') || CASE WHEN COALESCE(w.impact_analysis, '') <> '' THEN E'\n' || w.impact_analysis ELSE '' END,
			COALESCE(w.document_filename, ''),
			COALESCE(w.document_pdf, d.document_pdf),
			COALESCE(w.updated_at, w.created_at, NOW())
		FROM regulatory_watch_items w
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = w.document_filename
		WHERE w.organization_id IS NULL
		ORDER BY w.id
	`)
	if err != nil {
		return stats, fmt.Errorf("lecture regulatory_watch_items: %w", err)
	}
	defer rows.Close()

	type watchDoc struct {
		ID        uuid.UUID
		Title     string
		LegalRef  string
		Category  string
		Summary   string
		FileName  string
		PDFBytes  []byte
		UpdatedAt time.Time
	}
	var docs []watchDoc
	for rows.Next() {
		var wd watchDoc
		if err := rows.Scan(&wd.ID, &wd.Title, &wd.LegalRef, &wd.Category, &wd.Summary, &wd.FileName, &wd.PDFBytes, &wd.UpdatedAt); err != nil {
			continue
		}
		docs = append(docs, wd)
	}
	rows.Close()

	for _, wd := range docs {
		var sb strings.Builder
		if wd.Title != "" {
			sb.WriteString(wd.Title)
			sb.WriteString("\n")
		}
		if wd.LegalRef != "" {
			sb.WriteString("Référence officielle : ")
			sb.WriteString(wd.LegalRef)
			sb.WriteString("\n")
		}
		if wd.Summary != "" {
			sb.WriteString("Synthèse : ")
			sb.WriteString(wd.Summary)
			sb.WriteString("\n\n")
		}
		headerLen := sb.Len()
		sourceKey := "watch:" + wd.ID.String()

		if len(wd.PDFBytes) > 0 {
			extracted := SanitizeAndFilterPDFText(ged.ExtractText(wd.FileName, wd.PDFBytes))
			if extracted == "" {
				// Éviter de relancer l'OCR (notamment Gemini Vision) au redémarrage si le texte OCR est déjà indexé et à jour
				var existingLen int
				var existingUpdatedAt time.Time
				qErr := pool.QueryRow(ctx, `
					SELECT COALESCE(SUM(LENGTH(content)), 0), COALESCE(MAX(updated_at), to_timestamp(0))
					FROM assistant_knowledge_chunks
					WHERE source_key = $1
				`, sourceKey).Scan(&existingLen, &existingUpdatedAt)
				if qErr == nil && existingLen > headerLen+150 && !wd.UpdatedAt.After(existingUpdatedAt) {
					stats.IndexedWatchPDF++
					stats.RegulatoryPDFs++
					continue
				}

				// Priorité 1 : OCR multimodal Gemini Vision (strictement réservé aux PDF officiels publics)
				if canUseGeminiVision {
					ocrTxt, ocrErr := ExtractTextFromPDFWithGeminiVision(ctx, llmCfg, wd.PDFBytes, wd.Title)
					if ocrErr != nil {
						log.Printf("[SanadAssistant] OCR Gemini Vision indisponible pour %s (%v) — repli Tesseract", wd.LegalRef, ocrErr)
					} else if cleaned := SanitizeAndFilterPDFText(ocrTxt); cleaned != "" {
						extracted = cleaned
						stats.OCRUsedGemini++
						log.Printf("[SanadAssistant] OCR Gemini Vision réussi pour %s (%d car.)", wd.LegalRef, len([]rune(cleaned)))
					}
				}

				// Priorité 2 : Repli OCR local Tesseract + pdftoppm (FR/AR/EN)
				if extracted == "" {
					if cleaned := SanitizeAndFilterPDFText(ocrScannedPDF(ctx, wd.PDFBytes)); cleaned != "" {
						extracted = cleaned
						stats.OCRUsedTesseract++
					}
				}
			}
			if extracted != "" {
				sb.WriteString(extracted)
				stats.IndexedWatchPDF++
			}
		}
		fullText := strings.TrimSpace(sb.String())
		if fullText == "" {
			continue
		}
		watchID := wd.ID
		if err := upsertChunksForSource(ctx, pool, "regulatory_pdf", sourceKey, &watchID, wd.Title, wd.LegalRef, wd.Category, fullText, chunkMeta{}); err != nil {
			log.Printf("[SanadAssistant] Erreur indexation PDF %s (%s): %v", wd.LegalRef, wd.FileName, err)
			stats.Errors++
		} else {
			stats.RegulatoryPDFs++
		}
	}

	// Nettoyer les éventuels chunks orphelins suite à une suppression de texte en veille globale
	_, _ = pool.Exec(ctx, `
		DELETE FROM assistant_knowledge_chunks
		WHERE source_type = 'regulatory_pdf'
		  AND watch_item_id IS NOT NULL
		  AND watch_item_id NOT IN (SELECT id FROM regulatory_watch_items WHERE organization_id IS NULL)
	`)

	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM assistant_knowledge_chunks`).Scan(&stats.TotalChunks)
	log.Printf("[SanadAssistant] Indexation terminée : %d chunks (%d textes officiels dont %d PDF extraits [OCR Gemini=%d, Tesseract=%d], %d fiches guide, %d erreurs).",
		stats.TotalChunks, stats.RegulatoryPDFs, stats.IndexedWatchPDF, stats.OCRUsedGemini, stats.OCRUsedTesseract, stats.GuideEntries, stats.Errors)
	return stats, nil
}

var asyncReindexRunning atomic.Bool

// TriggerAsyncReindex lance une réindexation asynchrone dédoublonnée (appelée après publication/édition en Base Juridique Super-Admin).
func TriggerAsyncReindex(pool *pgxpool.Pool) {
	if pool == nil {
		return
	}
	if !asyncReindexRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer asyncReindexRunning.Store(false)
		bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if _, err := ReindexAll(bgCtx, pool); err != nil {
			log.Printf("[SanadAssistant] Avertissement réindexation auto : %v", err)
		}
	}()
}

// ocrScannedPDF tente une reconnaissance optique (Tesseract FR/AR/EN via pdftoppm) sur un PDF scanné en image (max 8 pages).
// Retourne "" silencieusement si pdftoppm ou tesseract n'est pas installé dans l'environnement courant.
func ocrScannedPDF(parentCtx context.Context, pdfBytes []byte) string {
	if len(pdfBytes) == 0 {
		return ""
	}
	pdftoppmPath, err1 := exec.LookPath("pdftoppm")
	tesseractPath, err2 := exec.LookPath("tesseract")
	if err1 != nil || err2 != nil || pdftoppmPath == "" || tesseractPath == "" {
		return ""
	}

	tmpDir, err := os.MkdirTemp("", "sanad-ocr-pdf-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "input.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes, 0600); err != nil {
		return ""
	}

	ocrCtx, cancel := context.WithTimeout(parentCtx, 25*time.Second)
	defer cancel()

	// Convertir jusqu'à 8 pages max en PNG 200 DPI
	outPrefix := filepath.Join(tmpDir, "page")
	if err := exec.CommandContext(ocrCtx, pdftoppmPath, "-png", "-r", "200", "-f", "1", "-l", "8", pdfPath, outPrefix).Run(); err != nil {
		return ""
	}

	pages, err := filepath.Glob(filepath.Join(tmpDir, "page-*.png"))
	if err != nil || len(pages) == 0 {
		return ""
	}
	sort.Strings(pages)

	var sb strings.Builder
	for _, img := range pages {
		out, err := exec.CommandContext(ocrCtx, tesseractPath, img, "stdout", "-l", "fra+ara+eng", "--psm", "6").Output()
		if err != nil {
			continue
		}
		if txt := strings.TrimSpace(string(out)); txt != "" {
			sb.WriteString(txt)
			sb.WriteString("\n\n")
		}
	}
	return strings.TrimSpace(sb.String())
}

// chunkMeta porte le cloisonnement d'une source (module UI, visibilité, permissions requises).
// La valeur zéro correspond au comportement historique : visible par tous, sans module.
type chunkMeta struct {
	DomainModule        string
	VisibilityScope     string
	RequiredPermissions []string
}

func (m chunkMeta) scope() string {
	if m.VisibilityScope == "" {
		return "all"
	}
	return m.VisibilityScope
}

func (m chunkMeta) perms() []string {
	if m.RequiredPermissions == nil {
		return []string{}
	}
	return m.RequiredPermissions
}

// hashSuffix est vide pour la valeur zéro afin de ne pas ré-indexer les sources existantes.
func (m chunkMeta) hashSuffix() string {
	if m.DomainModule == "" && m.scope() == "all" && len(m.RequiredPermissions) == 0 {
		return ""
	}
	return "|meta:" + m.DomainModule + "|" + m.scope() + "|" + strings.Join(m.RequiredPermissions, ",")
}

// indexAppKnowledge indexe la base fonctionnelle embarquée et purge les fiches obsolètes.
func indexAppKnowledge(ctx context.Context, pool *pgxpool.Pool, stats *IndexStats) {
	entries, err := AppKnowledgeEntries()
	if err != nil {
		log.Printf("[SanadAssistant] %v", err)
		stats.Errors++
		return
	}
	keys := make([]string, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, e.Key)
		meta := chunkMeta{DomainModule: e.DomainModule, VisibilityScope: e.VisibilityScope, RequiredPermissions: e.RequiredPermissions}
		if err := upsertChunksForSource(ctx, pool, e.SourceType, e.Key, nil, e.Title, e.LegalReference, e.SectionLabel, e.Content, meta); err != nil {
			log.Printf("[SanadAssistant] Erreur indexation fiche applicative %s: %v", e.Key, err)
			stats.Errors++
		} else {
			stats.AppKnowledge++
		}
	}
	// Purge idempotente des fiches applicatives qui n'existent plus dans le catalogue embarqué.
	if _, err := pool.Exec(ctx, `
		DELETE FROM assistant_knowledge_chunks
		WHERE source_type = ANY($1) AND NOT (source_key = ANY($2))
	`, appSourceTypes, keys); err != nil {
		log.Printf("[SanadAssistant] Erreur purge des fiches applicatives obsolètes: %v", err)
		stats.Errors++
	}
}

func upsertChunksForSource(ctx context.Context, pool *pgxpool.Pool, sourceType, sourceKey string, watchItemID *uuid.UUID, title, legalRef, sectionLabel, fullText string, meta chunkMeta) error {
	chunks := SplitIntoChunks(fullText, chunkTargetChars, chunkOverlapChars, maxChunksPerDoc)
	if len(chunks) == 0 {
		return nil
	}

	// Vérifier si le hash global du document a changé (via chunk 0 + count) pour éviter des écritures inutiles au démarrage
	docHash := sha256Hex(title + "|" + legalRef + "|" + fullText + meta.hashSuffix())
	var existingCount int
	var existingHash string
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(MAX(CASE WHEN chunk_index = 0 THEN content_hash ELSE '' END), '')
		FROM assistant_knowledge_chunks
		WHERE source_key = $1
	`, sourceKey).Scan(&existingCount, &existingHash)
	if err == nil && existingCount == len(chunks) && existingHash == docHash {
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM assistant_knowledge_chunks WHERE source_key = $1`, sourceKey); err != nil {
		return err
	}

	for idx, chunkText := range chunks {
		h := docHash
		if idx > 0 {
			h = sha256Hex(chunkText)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO assistant_knowledge_chunks
				(source_type, source_key, watch_item_id, title, legal_reference, section_label, chunk_index, content, content_hash, updated_at,
				 domain_module, visibility_scope, required_permissions)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), $10, $11, $12)
		`, sourceType, sourceKey, watchItemID, title, legalRef, sectionLabel, idx, chunkText, h,
			meta.DomainModule, meta.scope(), meta.perms())
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// SplitIntoChunks découpe un texte long en segments propres (~targetChars) avec chevauchement UTF-8 sûr.
func SplitIntoChunks(text string, targetChars, overlapChars, maxChunks int) []string {
	clean := strings.TrimSpace(text)
	if clean == "" {
		return nil
	}
	if targetChars <= 200 {
		targetChars = 1000
	}
	if overlapChars < 0 || overlapChars >= targetChars/2 {
		overlapChars = 150
	}
	if maxChunks <= 0 {
		maxChunks = 100
	}

	runes := []rune(clean)
	n := len(runes)
	if n <= targetChars {
		return []string{clean}
	}

	var out []string
	start := 0
	for start < n && len(out) < maxChunks {
		end := start + targetChars
		if end >= n {
			end = n
		} else {
			// Reculer jusqu'à une frontière de paragraphe, phrase ou espace si raisonnable
			best := end
			minBreak := start + (targetChars * 65 / 100)
			for i := end; i > minBreak; i-- {
				if runes[i] == '\n' || runes[i] == '.' || runes[i] == '!' || runes[i] == '?' {
					best = i + 1
					break
				}
			}
			if best == end {
				for i := end; i > minBreak; i-- {
					if runes[i] == ' ' {
						best = i
						break
					}
				}
			}
			end = best
		}

		seg := strings.TrimSpace(string(runes[start:end]))
		if seg != "" && utf8.ValidString(seg) {
			out = append(out, seg)
		}
		if end >= n {
			break
		}
		nextStart := end - overlapChars
		if nextStart <= start {
			nextStart = end
		}
		start = nextStart
	}
	return out
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// SanitizeAndFilterPDFText filtre les lignes illisibles issues de polices PDF CIDFont sans table ToUnicode
// (ex. "& H Q W U H 1 D W L R Q D O" ou fragments cassés "e s a nomalies c ongé nit a les").
func SanitizeAndFilterPDFText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")
	var kept []string
	for _, line := range lines {
		cleaned := stripControlAndBoxes(line)
		if cleaned == "" {
			continue
		}
		if isReadableLine(cleaned) {
			kept = append(kept, cleaned)
		}
	}
	result := strings.TrimSpace(strings.Join(kept, "\n"))
	// Si moins de 80 caractères lisibles ont survécu, le PDF est probablement un scan ou CID pur : ne rien injecter
	if len([]rune(result)) < 80 {
		return ""
	}
	return result
}

func stripControlAndBoxes(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r == '\uFFFD' || r == '\u25A1' || r == '\u25A0' || (r >= 0xE000 && r <= 0xF8FF) {
			sb.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) && r != '\t' {
			sb.WriteRune(' ')
			continue
		}
		sb.WriteRune(r)
	}
	return strings.TrimSpace(strings.Join(strings.Fields(sb.String()), " "))
}

var validFrenchShortWords = map[string]bool{
	"a": true, "à": true, "y": true, "d": true, "l": true, "n": true, "s": true, "c": true, "m": true, "t": true, "j": true, "u": true,
	"de": true, "du": true, "le": true, "la": true, "un": true, "en": true, "au": true, "et": true, "ou": true, "où": true,
	"si": true, "se": true, "ce": true, "ne": true, "il": true, "on": true, "vu": true, "sa": true, "ma": true, "ta": true,
	"me": true, "te": true, "ni": true, "or": true, "je": true, "tu": true, "es": true, "va": true, "an": true, "n°": true,
	"dm": true, "pv": true, "aq": true, "cq": true, "dt": true, "bv": true, "ce.": true, "be": true, "de.": true,
}

func isLatinVowel(r rune) bool {
	switch unicode.ToLower(r) {
	case 'a', 'e', 'i', 'o', 'u', 'y', 'à', 'â', 'ä', 'é', 'è', 'ê', 'ë', 'î', 'ï', 'ô', 'ö', 'ù', 'û', 'ü', 'ÿ', 'œ', 'æ':
		return true
	}
	return false
}

func isReadableLine(line string) bool {
	tokens := strings.Fields(line)
	if len(tokens) == 0 {
		return false
	}

	singleCharTokens := 0
	invalidShortFragments := 0
	realWords := 0
	latinLetters := 0
	latinVowels := 0
	latinUpper := 0
	arabicLetters := 0
	weirdSymbols := 0
	mixedWeirdWords := 0

	for _, tok := range tokens {
		cleanTok := strings.Trim(tok, ".,;:!?()[]'\"’-/«»–—")
		rCount := utf8.RuneCountInString(cleanTok)
		if rCount == 1 {
			singleCharTokens++
		}
		if rCount >= 1 && rCount <= 2 {
			low := strings.ToLower(cleanTok)
			isNum := true
			for _, r := range cleanTok {
				if !unicode.IsDigit(r) {
					isNum = false
					break
				}
			}
			if !isNum && !validFrenchShortWords[low] {
				invalidShortFragments++
			}
		}

		hasLetter := false
		hasStrange := false
		hasUpper := false
		hasLower := false
		letterCount := 0
		upperThenLowerThenUpper := false
		prevLower := false

		for i, r := range tok {
			if unicode.Is(unicode.Arabic, r) {
				arabicLetters++
				letterCount++
				hasLetter = true
			} else if unicode.IsLetter(r) {
				latinLetters++
				letterCount++
				hasLetter = true
				if isLatinVowel(r) {
					latinVowels++
				}
				if unicode.IsUpper(r) {
					latinUpper++
					if i > 0 && prevLower {
						upperThenLowerThenUpper = true
					}
					hasUpper = true
					prevLower = false
				} else {
					hasLower = true
					prevLower = true
				}
			} else if !unicode.IsDigit(r) && !strings.ContainsRune(".,;:!?()'\"’-/°%€«»–—", r) {
				weirdSymbols++
				hasStrange = true
			}
		}
		if hasLetter && (hasStrange || upperThenLowerThenUpper || (hasUpper && hasLower && latinUpper > 2 && rCount >= 4)) {
			mixedWeirdWords++
		}
		if letterCount >= 3 && !hasStrange && !upperThenLowerThenUpper {
			realWords++
		}
	}

	totalLetters := latinLetters + arabicLetters
	if totalLetters < 4 {
		return false
	}

	// 1. Rejeter les lignes composées majoritairement de lettres isolées espacées ("& H Q W U H 1 D W L R Q D O")
	if len(tokens) >= 4 && float64(singleCharTokens)/float64(len(tokens)) >= 0.35 {
		return false
	}

	// 2. Rejeter le texte cassé par kerning PDF ("sé c urité iss ue s de donn é e s non c li niques")
	if len(tokens) >= 5 && float64(invalidShortFragments)/float64(len(tokens)) >= 0.28 {
		return false
	}

	// 3. Rejeter les symboles bizarres (¶, [, \, $, etc.) ou la casse aberrante ("3UpIDFH", "GRQQp")
	if weirdSymbols > 0 && float64(weirdSymbols)/float64(totalLetters+weirdSymbols+1) > 0.08 {
		return false
	}
	if mixedWeirdWords >= 2 {
		return false
	}

	// 4. Rejeter les lignes PDF corrompues par encodage CID / décalage César (+1) typiques de certains PDF JORADP
	// (ex: "UPVU BVUSF EPDVNFOU QSPVWBOU MF NBJOUJFO..." : quasi-tout majuscules, déficit de voyelles et suites de >=4 consonnes).
	if latinLetters >= 20 && arabicLetters == 0 {
		vowelRatio := float64(latinVowels) / float64(latinLetters)
		upperRatio := float64(latinUpper) / float64(latinLetters)
		if upperRatio >= 0.80 && vowelRatio < 0.34 {
			return false
		}
		consonantClusterWords := 0
		for _, tok := range tokens {
			if hasLongConsonantCluster(tok, 4) {
				consonantClusterWords++
			}
		}
		if consonantClusterWords >= 2 {
			return false
		}
	}

	// 4. Pour les lignes latines (FR/EN), rejeter le charabia CID décalé (très peu de voyelles : < 22% vs ~44% en français)
	if latinLetters >= 10 && arabicLetters == 0 {
		vowelRatio := float64(latinVowels) / float64(latinLetters)
		if vowelRatio < 0.22 {
			return false
		}
		// Ratio de majuscules élevé + peu de voyelles (< 30%) = CID décalé
		if float64(latinUpper)/float64(latinLetters) > 0.65 && vowelRatio < 0.30 {
			return false
		}
	}

	// 5. Exiger au moins quelques vrais mots lisibles sur les lignes longues
	if len(tokens) >= 5 && realWords < 2 {
		return false
	}
	return true
}

// hasLongConsonantCluster détecte les mots longs (>= 6 lettres) contenant une suite anormale de >= minRun consonnes latines
// (signature typique des polices PDF JORADP à encodage décalé +1, sans pénaliser les acronymes courts ANPP/BPPV/CNPM/PSMF).
func hasLongConsonantCluster(tok string, minRun int) bool {
	letters := 0
	run := 0
	maxRun := 0
	for _, r := range tok {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Arabic, r) {
			letters++
			if isLatinVowel(r) {
				run = 0
			} else {
				run++
				if run > maxRun {
					maxRun = run
				}
			}
		} else {
			run = 0
		}
	}
	return letters >= 6 && maxRun >= minRun
}

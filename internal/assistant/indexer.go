package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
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
	TotalChunks     int `json:"total_chunks"`
	RegulatoryPDFs  int `json:"regulatory_pdfs"`
	GuideEntries    int `json:"guide_entries"`
	IndexedWatchPDF int `json:"indexed_watch_pdfs"`
	Errors          int `json:"errors"`
}

// ReindexAll indexe (de manière idempotente) les fiches du guide SANAD, les barèmes actifs
// et tous les PDF officiels présents dans regulatory_watch_documents.
func ReindexAll(ctx context.Context, pool *pgxpool.Pool) (*IndexStats, error) {
	if pool == nil {
		return &IndexStats{}, fmt.Errorf("pool PostgreSQL non initialisé")
	}
	stats := &IndexStats{}

	// 1. Indexation des fiches opératoires et synthèses SLA/Redevances embarquées
	for _, entry := range BuiltinGuideEntries {
		if err := upsertChunksForSource(ctx, pool, entry.SourceType, entry.Key, nil, entry.Title, entry.LegalReference, entry.SectionLabel, entry.Content); err != nil {
			log.Printf("[SanadAssistant] Erreur indexation guide %s: %v", entry.Key, err)
			stats.Errors++
		} else {
			stats.GuideEntries++
		}
	}

	// 2. Indexation dynamique des PDF officiels de la Base Juridique Globale (regulatory_watch_items + regulatory_watch_documents)
	rows, err := pool.Query(ctx, `
		SELECT
			w.id,
			COALESCE(w.title_fr, ''),
			COALESCE(w.legal_reference, ''),
			COALESCE(w.category, ''),
			COALESCE(w.summary_fr, '') || CASE WHEN COALESCE(w.impact_analysis, '') <> '' THEN E'\n' || w.impact_analysis ELSE '' END,
			COALESCE(w.document_filename, ''),
			COALESCE(w.document_pdf, d.document_pdf)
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
		ID       uuid.UUID
		Title    string
		LegalRef string
		Category string
		Summary  string
		FileName string
		PDFBytes []byte
	}
	var docs []watchDoc
	for rows.Next() {
		var wd watchDoc
		if err := rows.Scan(&wd.ID, &wd.Title, &wd.LegalRef, &wd.Category, &wd.Summary, &wd.FileName, &wd.PDFBytes); err != nil {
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
		if len(wd.PDFBytes) > 0 {
			extracted := ged.ExtractText(wd.FileName, wd.PDFBytes)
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
		sourceKey := "watch:" + wd.ID.String()
		if err := upsertChunksForSource(ctx, pool, "regulatory_pdf", sourceKey, &watchID, wd.Title, wd.LegalRef, wd.Category, fullText); err != nil {
			log.Printf("[SanadAssistant] Erreur indexation PDF %s (%s): %v", wd.LegalRef, wd.FileName, err)
			stats.Errors++
		} else {
			stats.RegulatoryPDFs++
		}
	}

	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM assistant_knowledge_chunks`).Scan(&stats.TotalChunks)
	log.Printf("[SanadAssistant] Indexation terminée : %d chunks (%d textes officiels dont %d PDF extraits, %d fiches guide, %d erreurs).",
		stats.TotalChunks, stats.RegulatoryPDFs, stats.IndexedWatchPDF, stats.GuideEntries, stats.Errors)
	return stats, nil
}

func upsertChunksForSource(ctx context.Context, pool *pgxpool.Pool, sourceType, sourceKey string, watchItemID *uuid.UUID, title, legalRef, sectionLabel, fullText string) error {
	chunks := SplitIntoChunks(fullText, chunkTargetChars, chunkOverlapChars, maxChunksPerDoc)
	if len(chunks) == 0 {
		return nil
	}

	// Vérifier si le hash global du document a changé (via chunk 0 + count) pour éviter des écritures inutiles au démarrage
	docHash := sha256Hex(title + "|" + legalRef + "|" + fullText)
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
				(source_type, source_key, watch_item_id, title, legal_reference, section_label, chunk_index, content, content_hash, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		`, sourceType, sourceKey, watchItemID, title, legalRef, sectionLabel, idx, chunkText, h)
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

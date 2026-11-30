package repository

import (
	"context"
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"homolog/internal/ged"
	"homolog/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GEDFTSSearchResult représente un résultat de recherche plein texte bilingue FR/AR avec extrait surligné
type GEDFTSSearchResult struct {
	ID               uuid.UUID `json:"id"`
	TitleFR          string    `json:"title_fr"`
	TitleAR          string    `json:"title_ar"`
	DocumentCode     string    `json:"document_code"`
	TaxonomyPath     string    `json:"taxonomy_path"`
	Status           string    `json:"status"`
	CurrentVersion   string    `json:"current_version"`
	OriginalFilename string    `json:"original_filename"`
	MimeType         string    `json:"mime_type"`
	Rank             float64   `json:"rank"`
	Snippet          string    `json:"snippet"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// UpdateExtractedText met à jour le texte extrait d'un document GED (déclenche le trigger GIN tsvector)
func (r *GEDRepository) UpdateExtractedText(ctx context.Context, orgID, docID uuid.UUID, extractedText string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE ged_documents
		SET extracted_text = $1, fts_indexed_at = NOW()
		WHERE id = $2 AND organization_id = $3
	`, extractedText, docID, orgID)
	return err
}

// SearchFullText exécute une recherche plein texte bilingue (Français + Arabe/Simple) via PostgreSQL FTS (tsvector/tsquery)
func (r *GEDRepository) SearchFullText(ctx context.Context, orgID uuid.UUID, query, taxonomyPath string, limit int) ([]GEDFTSSearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []GEDFTSSearchResult{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}

	rows, err := r.pool.Query(ctx, `
		WITH q AS (
			SELECT (
				websearch_to_tsquery('french', $2) ||
				websearch_to_tsquery('simple', $2)
			) AS tsq
		)
		SELECT
			d.id,
			COALESCE(d.title_fr, ''),
			COALESCE(d.title_ar, ''),
			COALESCE(d.document_code, ''),
			COALESCE(d.taxonomy_path, ''),
			d.status,
			d.current_version,
			COALESCE(lv.original_filename, ''),
			COALESCE(lv.mime_type, ''),
			COALESCE(ts_rank(d.fts_vector, q.tsq), 0.01)::float8 AS rank,
			ts_headline(
				'french',
				COALESCE(NULLIF(d.extracted_text, ''), COALESCE(d.title_fr, '') || ' ' || COALESCE(d.title_ar, '')),
				q.tsq,
				'StartSel=__MARK_START__, StopSel=__MARK_END__, MaxWords=26, MinWords=8, ShortWord=2, HighlightAll=FALSE'
			) AS snippet,
			d.updated_at
		FROM ged_documents d
		CROSS JOIN q
		LEFT JOIN LATERAL (
			SELECT original_filename, mime_type
			FROM ged_versions
			WHERE document_id = d.id
			ORDER BY created_at DESC
			LIMIT 1
		) lv ON TRUE
		WHERE d.organization_id = $1
		  AND ($3 = '' OR d.taxonomy_path LIKE $3 || '%')
		  AND (
			d.fts_vector @@ q.tsq
			OR d.title_fr ILIKE '%' || $2 || '%'
			OR COALESCE(d.title_ar, '') ILIKE '%' || $2 || '%'
			OR COALESCE(d.document_code, '') ILIKE '%' || $2 || '%'
			OR d.extracted_text ILIKE '%' || $2 || '%'
		  )
		ORDER BY rank DESC, d.updated_at DESC
		LIMIT $4
	`, orgID, q, taxonomyPath, limit)
	if err != nil {
		return nil, fmt.Errorf("erreur recherche plein texte FTS: %w", err)
	}
	defer rows.Close()

	var results []GEDFTSSearchResult
	for rows.Next() {
		var item GEDFTSSearchResult
		var rawSnippet string
		if err := rows.Scan(
			&item.ID, &item.TitleFR, &item.TitleAR, &item.DocumentCode,
			&item.TaxonomyPath, &item.Status, &item.CurrentVersion,
			&item.OriginalFilename, &item.MimeType, &item.Rank,
			&rawSnippet, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Snippet = sanitizeAndHighlightSnippet(rawSnippet, q)
		results = append(results, item)
	}
	if results == nil {
		results = []GEDFTSSearchResult{}
	}
	return results, rows.Err()
}

// sanitizeAndHighlightSnippet protège contre XSS tout en restaurant les balises <mark> de surlignage
func sanitizeAndHighlightSnippet(raw, query string) string {
	escaped := html.EscapeString(raw)
	escaped = strings.ReplaceAll(escaped, "__MARK_START__", `<mark class="fts-highlight">`)
	escaped = strings.ReplaceAll(escaped, "__MARK_END__", `</mark>`)
	// Fallback surlignage si le match provenait du ILIKE sans token exact ts_headline
	if !strings.Contains(escaped, "<mark") && len([]rune(query)) >= 2 {
		safeQ := html.EscapeString(query)
		idx := strings.Index(strings.ToLower(escaped), strings.ToLower(safeQ))
		if idx >= 0 {
			end := idx + len(safeQ)
			escaped = escaped[:idx] + `<mark class="fts-highlight">` + escaped[idx:end] + `</mark>` + escaped[end:]
		}
	}
	return escaped
}

// BackfillMissingFTSIndex indexe le contenu CAS des documents GED non encore indexés
func BackfillMissingFTSIndex(ctx context.Context, pool *pgxpool.Pool, store storage.StorageProvider) (int, error) {
	if pool == nil || store == nil {
		return 0, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.organization_id, lv.storage_path, lv.original_filename
		FROM ged_documents d
		JOIN LATERAL (
			SELECT storage_path, original_filename
			FROM ged_versions
			WHERE document_id = d.id
			ORDER BY created_at DESC
			LIMIT 1
		) lv ON TRUE
		WHERE d.fts_indexed_at IS NULL
		LIMIT 200
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type pendingDoc struct {
		docID       uuid.UUID
		orgID       uuid.UUID
		storagePath string
		filename    string
	}
	var pending []pendingDoc
	for rows.Next() {
		var p pendingDoc
		if err := rows.Scan(&p.docID, &p.orgID, &p.storagePath, &p.filename); err == nil {
			pending = append(pending, p)
		}
	}
	rows.Close()

	indexed := 0
	for _, p := range pending {
		rc, err := store.Open(ctx, p.storagePath)
		var txt string
		if err == nil {
			data, readErr := io.ReadAll(io.LimitReader(rc, 12*1024*1024))
			_ = rc.Close()
			if readErr == nil {
				txt = ged.ExtractText(p.filename, data)
			}
		}
		_, err = pool.Exec(ctx, `
			UPDATE ged_documents
			SET extracted_text = $1, fts_indexed_at = NOW()
			WHERE id = $2 AND organization_id = $3
		`, txt, p.docID, p.orgID)
		if err == nil {
			indexed++
		}
	}
	return indexed, nil
}

package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/domain"
)

// ErrForbiddenGlobalWatch indique qu'un tenant tente de modifier ou supprimer un texte officiel du socle global.
var ErrForbiddenGlobalWatch = errors.New("modification interdite sur un texte officiel du socle global")

// GlobalWatchSyncItem représente un texte officiel du socle global (avec PDF optionnel) pour la synchronisation Silo ou paquet .pkg.
type GlobalWatchSyncItem struct {
	TitleFR           string                            `json:"title_fr"`
	TitleAR           string                            `json:"title_ar,omitempty"`
	LegalReference    string                            `json:"legal_reference"`
	JORADPNumber      string                            `json:"joradp_number,omitempty"`
	PublishedDate     time.Time                         `json:"published_date"`
	EffectiveDate     time.Time                         `json:"effective_date"`
	Category          domain.RegulatoryCategory         `json:"category"`
	ImpactLevel       domain.ImpactLevel                `json:"impact_level"`
	SummaryFR         string                            `json:"summary_fr"`
	ImpactAnalysis    string                            `json:"impact_analysis,omitempty"`
	ComplianceStatus  domain.RegulatoryComplianceStatus `json:"compliance_status"`
	SourceURL         string                            `json:"source_url,omitempty"`
	DocumentFilename  string                            `json:"document_filename,omitempty"`
	DocumentSHA256    string                            `json:"document_sha256,omitempty"`
	DocumentSizeBytes int64                             `json:"document_size_bytes,omitempty"`
	DocumentPDFBase64 string                            `json:"document_pdf_base64,omitempty"`
}

// RegulatoryWatchRepository gère la persistance de la veille juridique (socle global + textes privés par tenant).
type RegulatoryWatchRepository struct {
	pool *pgxpool.Pool
}

// NewRegulatoryWatchRepository instancie le repository de veille réglementaire.
func NewRegulatoryWatchRepository(pool *pgxpool.Pool) *RegulatoryWatchRepository {
	return &RegulatoryWatchRepository{pool: pool}
}

func scanWatchItem(scanner interface {
	Scan(dest ...any) error
}) (domain.RegulatoryWatchItem, error) {
	var item domain.RegulatoryWatchItem
	var catStr, impactStr, statusStr string
	err := scanner.Scan(
		&item.ID, &item.OrganizationID, &item.IsGlobal,
		&item.TitleFR, &item.TitleAR, &item.LegalReference, &item.JORADPNumber,
		&item.PublishedDate, &item.EffectiveDate, &catStr, &impactStr, &item.SummaryFR,
		&item.ImpactAnalysis, &statusStr, &item.SourceURL,
		&item.DocumentFilename, &item.DocumentSHA256, &item.DocumentSizeBytes, &item.HasEmbeddedPDF,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return item, err
	}
	item.Category = domain.RegulatoryCategory(catStr)
	item.ImpactLevel = domain.ImpactLevel(impactStr)
	item.ComplianceStatus = domain.RegulatoryComplianceStatus(statusStr)
	return item, nil
}

// CreateRegulatoryWatchItem enregistre un nouveau texte de loi, décret ou arrêté (privé au tenant ou global si OrganizationID == nil).
func (r *RegulatoryWatchRepository) CreateRegulatoryWatchItem(ctx context.Context, item *domain.RegulatoryWatchItem) (*domain.RegulatoryWatchItem, error) {
	if item.ID == uuid.Nil {
		item.ID = uuid.New()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now

	query := `
		INSERT INTO regulatory_watch_items (
			id, organization_id, title_fr, title_ar, legal_reference, joradp_number,
			published_date, effective_date, category, impact_level, summary_fr,
			impact_analysis, compliance_status, source_url, created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15, $16, $17
		)
	`
	_, err := r.pool.Exec(ctx, query,
		item.ID, item.OrganizationID, item.TitleFR, item.TitleAR, item.LegalReference, item.JORADPNumber,
		item.PublishedDate, item.EffectiveDate, string(item.Category), string(item.ImpactLevel), item.SummaryFR,
		item.ImpactAnalysis, string(item.ComplianceStatus), item.SourceURL, item.CreatedBy, item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("échec création texte de veille réglementaire: %w", err)
	}

	if item.OrganizationID != nil {
		return r.GetRegulatoryWatchItem(ctx, *item.OrganizationID, item.ID)
	}
	return r.GetGlobalWatchItem(ctx, item.ID)
}

// GetRegulatoryWatchItem retourne un texte (global ou privé du tenant) par son ID avec l'évaluation propre au tenant.
func (r *RegulatoryWatchRepository) GetRegulatoryWatchItem(ctx context.Context, orgID, itemID uuid.UUID) (*domain.RegulatoryWatchItem, error) {
	query := `
		SELECT
			r.id, r.organization_id, (r.organization_id IS NULL) AS is_global,
			r.title_fr, COALESCE(r.title_ar, ''), r.legal_reference, COALESCE(r.joradp_number, ''),
			r.published_date, r.effective_date, r.category, r.impact_level, r.summary_fr,
			COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.impact_analysis ELSE r.impact_analysis END, ''),
			COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.compliance_status ELSE r.compliance_status END, r.compliance_status),
			COALESCE(r.source_url, ''),
			COALESCE(r.document_filename, ''),
			COALESCE(NULLIF(r.document_sha256, ''), d.document_sha256, ''),
			CASE WHEN r.document_size_bytes > 0 THEN r.document_size_bytes ELSE COALESCE(d.document_size_bytes, 0) END,
			(r.document_pdf IS NOT NULL OR d.document_pdf IS NOT NULL),
			r.created_by, r.created_at, COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.updated_at ELSE r.updated_at END, r.updated_at)
		FROM regulatory_watch_items r
		LEFT JOIN tenant_watch_assessments twa ON twa.watch_item_id = r.id AND twa.organization_id = $1
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE (r.organization_id IS NULL OR r.organization_id = $1) AND r.id = $2
	`

	item, err := scanWatchItem(r.pool.QueryRow(ctx, query, orgID, itemID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("échec lecture texte de veille réglementaire: %w", err)
	}
	return &item, nil
}

// ListRegulatoryWatchItems liste les textes réglementaires visibles par le tenant (socle global + textes privés du tenant).
func (r *RegulatoryWatchRepository) ListRegulatoryWatchItems(ctx context.Context, orgID uuid.UUID, category, impact, status string) ([]domain.RegulatoryWatchItem, error) {
	query := `
		SELECT
			r.id, r.organization_id, (r.organization_id IS NULL) AS is_global,
			r.title_fr, COALESCE(r.title_ar, ''), r.legal_reference, COALESCE(r.joradp_number, ''),
			r.published_date, r.effective_date, r.category, r.impact_level, r.summary_fr,
			COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.impact_analysis ELSE r.impact_analysis END, ''),
			COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.compliance_status ELSE r.compliance_status END, r.compliance_status),
			COALESCE(r.source_url, ''),
			COALESCE(r.document_filename, ''),
			COALESCE(NULLIF(r.document_sha256, ''), d.document_sha256, ''),
			CASE WHEN r.document_size_bytes > 0 THEN r.document_size_bytes ELSE COALESCE(d.document_size_bytes, 0) END,
			(r.document_pdf IS NOT NULL OR d.document_pdf IS NOT NULL),
			r.created_by, r.created_at, COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.updated_at ELSE r.updated_at END, r.updated_at)
		FROM regulatory_watch_items r
		LEFT JOIN tenant_watch_assessments twa ON twa.watch_item_id = r.id AND twa.organization_id = $1
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE (r.organization_id IS NULL OR r.organization_id = $1)
	`
	args := []any{orgID}
	argIdx := 2

	if category != "" {
		query += fmt.Sprintf(" AND r.category = $%d", argIdx)
		args = append(args, category)
		argIdx++
	}
	if impact != "" {
		query += fmt.Sprintf(" AND r.impact_level = $%d", argIdx)
		args = append(args, impact)
		argIdx++
	}
	if status != "" {
		query += fmt.Sprintf(" AND COALESCE(CASE WHEN r.organization_id IS NULL THEN twa.compliance_status ELSE r.compliance_status END, r.compliance_status) = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}

	query += " ORDER BY r.published_date DESC, r.created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("échec liste veille réglementaire: %w", err)
	}
	defer rows.Close()

	var list []domain.RegulatoryWatchItem
	for rows.Next() {
		item, err := scanWatchItem(rows)
		if err != nil {
			return nil, fmt.Errorf("échec scan texte de veille: %w", err)
		}
		list = append(list, item)
	}

	if list == nil {
		list = []domain.RegulatoryWatchItem{}
	}
	return list, nil
}

// UpdateRegulatoryWatchAnalysis met à jour l'analyse d'impact et le statut de conformité pour le tenant.
// Pour un texte global (organization_id IS NULL), l'évaluation est isolée dans tenant_watch_assessments.
func (r *RegulatoryWatchRepository) UpdateRegulatoryWatchAnalysis(ctx context.Context, orgID, itemID uuid.UUID, analysis string, status domain.RegulatoryComplianceStatus) (*domain.RegulatoryWatchItem, error) {
	var itemOrgID *uuid.UUID
	err := r.pool.QueryRow(ctx, `
		SELECT organization_id
		FROM regulatory_watch_items
		WHERE id = $1 AND (organization_id IS NULL OR organization_id = $2)
	`, itemID, orgID).Scan(&itemOrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("échec vérification texte veille: %w", err)
	}

	now := time.Now().UTC()
	if itemOrgID == nil {
		_, err = r.pool.Exec(ctx, `
			INSERT INTO tenant_watch_assessments (organization_id, watch_item_id, compliance_status, impact_analysis, updated_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (organization_id, watch_item_id) DO UPDATE SET
				compliance_status = EXCLUDED.compliance_status,
				impact_analysis = EXCLUDED.impact_analysis,
				updated_at = EXCLUDED.updated_at
		`, orgID, itemID, string(status), analysis, now)
		if err != nil {
			return nil, fmt.Errorf("échec mise à jour évaluation tenant: %w", err)
		}
	} else {
		cmd, err := r.pool.Exec(ctx, `
			UPDATE regulatory_watch_items
			SET impact_analysis = $1,
			    compliance_status = $2,
			    updated_at = $3
			WHERE organization_id = $4 AND id = $5
		`, analysis, string(status), now, orgID, itemID)
		if err != nil {
			return nil, fmt.Errorf("échec mise à jour analyse veille: %w", err)
		}
		if cmd.RowsAffected() == 0 {
			return nil, ErrNotFound
		}
	}

	return r.GetRegulatoryWatchItem(ctx, orgID, itemID)
}

// UpdatePrivateWatchItem met à jour les métadonnées d'un texte privé appartenant au tenant.
// Rejette toute tentative de modification d'un texte global (ErrForbiddenGlobalWatch).
func (r *RegulatoryWatchRepository) UpdatePrivateWatchItem(ctx context.Context, orgID, itemID uuid.UUID, item *domain.RegulatoryWatchItem) (*domain.RegulatoryWatchItem, error) {
	var existingOrgID *uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT organization_id FROM regulatory_watch_items WHERE id = $1`, itemID).Scan(&existingOrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("échec vérification texte veille: %w", err)
	}
	if existingOrgID == nil {
		return nil, ErrForbiddenGlobalWatch
	}
	if *existingOrgID != orgID {
		return nil, ErrNotFound
	}

	now := time.Now().UTC()
	cmd, err := r.pool.Exec(ctx, `
		UPDATE regulatory_watch_items
		SET title_fr = $1,
		    title_ar = $2,
		    legal_reference = $3,
		    joradp_number = $4,
		    published_date = $5,
		    effective_date = $6,
		    category = $7,
		    impact_level = $8,
		    summary_fr = $9,
		    impact_analysis = $10,
		    compliance_status = $11,
		    source_url = $12,
		    updated_at = $13
		WHERE id = $14 AND organization_id = $15
	`, item.TitleFR, item.TitleAR, item.LegalReference, item.JORADPNumber,
		item.PublishedDate, item.EffectiveDate, string(item.Category), string(item.ImpactLevel),
		item.SummaryFR, item.ImpactAnalysis, string(item.ComplianceStatus), item.SourceURL,
		now, itemID, orgID)
	if err != nil {
		return nil, fmt.Errorf("échec mise à jour texte privé: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.GetRegulatoryWatchItem(ctx, orgID, itemID)
}

// DeletePrivateWatchItem supprime un texte privé appartenant au tenant.
// Rejette toute tentative de suppression d'un texte global (ErrForbiddenGlobalWatch).
func (r *RegulatoryWatchRepository) DeletePrivateWatchItem(ctx context.Context, orgID, itemID uuid.UUID) error {
	var existingOrgID *uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT organization_id FROM regulatory_watch_items WHERE id = $1`, itemID).Scan(&existingOrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("échec vérification texte veille: %w", err)
	}
	if existingOrgID == nil {
		return ErrForbiddenGlobalWatch
	}
	if *existingOrgID != orgID {
		return ErrNotFound
	}

	cmd, err := r.pool.Exec(ctx, `DELETE FROM regulatory_watch_items WHERE id = $1 AND organization_id = $2`, itemID, orgID)
	if err != nil {
		return fmt.Errorf("échec suppression texte privé: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetRegulatoryWatchItemPDF retourne le fichier PDF complet (BYTEA) d'un texte global ou privé du tenant.
func (r *RegulatoryWatchRepository) GetRegulatoryWatchItemPDF(ctx context.Context, orgID, itemID uuid.UUID) ([]byte, string, error) {
	var pdfBytes []byte
	var filename string
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(r.document_pdf, d.document_pdf), COALESCE(NULLIF(r.document_filename, ''), 'guideline-anpp.pdf')
		FROM regulatory_watch_items r
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE (r.organization_id IS NULL OR r.organization_id = $1) AND r.id = $2
	`, orgID, itemID).Scan(&pdfBytes, &filename)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", ErrNotFound
		}
		return nil, "", fmt.Errorf("échec lecture PDF veille réglementaire: %w", err)
	}
	if len(pdfBytes) == 0 {
		return nil, "", ErrNotFound
	}
	return pdfBytes, filename, nil
}

// ============================================================================
// Socle Global SaaS (Super-Admin) & Synchronisation Silos / Paquet .pkg
// ============================================================================

// ListGlobalWatchItems liste tous les textes officiels du socle global (organization_id IS NULL).
func (r *RegulatoryWatchRepository) ListGlobalWatchItems(ctx context.Context, category, impact string) ([]domain.RegulatoryWatchItem, error) {
	query := `
		SELECT
			r.id, r.organization_id, true AS is_global,
			r.title_fr, COALESCE(r.title_ar, ''), r.legal_reference, COALESCE(r.joradp_number, ''),
			r.published_date, r.effective_date, r.category, r.impact_level, r.summary_fr,
			COALESCE(r.impact_analysis, ''), r.compliance_status, COALESCE(r.source_url, ''),
			COALESCE(r.document_filename, ''),
			COALESCE(NULLIF(r.document_sha256, ''), d.document_sha256, ''),
			CASE WHEN r.document_size_bytes > 0 THEN r.document_size_bytes ELSE COALESCE(d.document_size_bytes, 0) END,
			(r.document_pdf IS NOT NULL OR d.document_pdf IS NOT NULL),
			r.created_by, r.created_at, r.updated_at
		FROM regulatory_watch_items r
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE r.organization_id IS NULL
	`
	args := []any{}
	argIdx := 1
	if category != "" {
		query += fmt.Sprintf(" AND r.category = $%d", argIdx)
		args = append(args, category)
		argIdx++
	}
	if impact != "" {
		query += fmt.Sprintf(" AND r.impact_level = $%d", argIdx)
		args = append(args, impact)
		argIdx++
	}
	query += " ORDER BY r.published_date DESC, r.created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("échec liste socle global veille: %w", err)
	}
	defer rows.Close()

	var list []domain.RegulatoryWatchItem
	for rows.Next() {
		item, err := scanWatchItem(rows)
		if err != nil {
			return nil, fmt.Errorf("échec scan socle global: %w", err)
		}
		list = append(list, item)
	}
	if list == nil {
		list = []domain.RegulatoryWatchItem{}
	}
	return list, nil
}

// GetGlobalWatchItem retourne un texte officiel du socle global par son ID.
func (r *RegulatoryWatchRepository) GetGlobalWatchItem(ctx context.Context, itemID uuid.UUID) (*domain.RegulatoryWatchItem, error) {
	query := `
		SELECT
			r.id, r.organization_id, true AS is_global,
			r.title_fr, COALESCE(r.title_ar, ''), r.legal_reference, COALESCE(r.joradp_number, ''),
			r.published_date, r.effective_date, r.category, r.impact_level, r.summary_fr,
			COALESCE(r.impact_analysis, ''), r.compliance_status, COALESCE(r.source_url, ''),
			COALESCE(r.document_filename, ''),
			COALESCE(NULLIF(r.document_sha256, ''), d.document_sha256, ''),
			CASE WHEN r.document_size_bytes > 0 THEN r.document_size_bytes ELSE COALESCE(d.document_size_bytes, 0) END,
			(r.document_pdf IS NOT NULL OR d.document_pdf IS NOT NULL),
			r.created_by, r.created_at, r.updated_at
		FROM regulatory_watch_items r
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE r.organization_id IS NULL AND r.id = $1
	`
	item, err := scanWatchItem(r.pool.QueryRow(ctx, query, itemID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("échec lecture texte global: %w", err)
	}
	return &item, nil
}

// GetGlobalWatchItemPDF retourne le PDF complet d'un texte global.
func (r *RegulatoryWatchRepository) GetGlobalWatchItemPDF(ctx context.Context, itemID uuid.UUID) ([]byte, string, error) {
	var pdfBytes []byte
	var filename string
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(r.document_pdf, d.document_pdf), COALESCE(NULLIF(r.document_filename, ''), 'guideline-anpp.pdf')
		FROM regulatory_watch_items r
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE r.organization_id IS NULL AND r.id = $1
	`, itemID).Scan(&pdfBytes, &filename)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", ErrNotFound
		}
		return nil, "", fmt.Errorf("échec lecture PDF global: %w", err)
	}
	if len(pdfBytes) == 0 {
		return nil, "", ErrNotFound
	}
	return pdfBytes, filename, nil
}

// CreateGlobalWatchItem crée un nouveau texte officiel dans le socle global (avec PDF optionnel).
func (r *RegulatoryWatchRepository) CreateGlobalWatchItem(ctx context.Context, item *domain.RegulatoryWatchItem, pdfBytes []byte, filename string) (*domain.RegulatoryWatchItem, error) {
	if item.ID == uuid.Nil {
		item.ID = uuid.New()
	}
	item.OrganizationID = nil
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now

	var shaStr string
	var sizeBytes int64
	if len(pdfBytes) > 0 {
		sum := sha256.Sum256(pdfBytes)
		shaStr = hex.EncodeToString(sum[:])
		sizeBytes = int64(len(pdfBytes))
		if filename == "" {
			filename = "texte-reglementaire.pdf"
		}
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO regulatory_watch_items (
			id, organization_id, title_fr, title_ar, legal_reference, joradp_number,
			published_date, effective_date, category, impact_level, summary_fr,
			impact_analysis, compliance_status, source_url,
			document_pdf, document_filename, document_sha256, document_size_bytes,
			created_by, created_at, updated_at
		) VALUES (
			$1, NULL, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13,
			$14, $15, $16, $17,
			$18, $19, $20
		)
	`, item.ID, item.TitleFR, item.TitleAR, item.LegalReference, item.JORADPNumber,
		item.PublishedDate, item.EffectiveDate, string(item.Category), string(item.ImpactLevel), item.SummaryFR,
		item.ImpactAnalysis, string(item.ComplianceStatus), item.SourceURL,
		pdfBytes, filename, shaStr, sizeBytes,
		item.CreatedBy, item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("échec création texte global: %w", err)
	}
	return r.GetGlobalWatchItem(ctx, item.ID)
}

// UpdateGlobalWatchItem met à jour un texte officiel du socle global (et remplace le PDF si fourni).
func (r *RegulatoryWatchRepository) UpdateGlobalWatchItem(ctx context.Context, itemID uuid.UUID, item *domain.RegulatoryWatchItem, pdfBytes []byte, filename string) (*domain.RegulatoryWatchItem, error) {
	now := time.Now().UTC()
	var cmdRows int64
	if len(pdfBytes) > 0 {
		sum := sha256.Sum256(pdfBytes)
		shaStr := hex.EncodeToString(sum[:])
		sizeBytes := int64(len(pdfBytes))
		if filename == "" {
			filename = "texte-reglementaire.pdf"
		}
		cmd, err := r.pool.Exec(ctx, `
			UPDATE regulatory_watch_items
			SET title_fr = $1, title_ar = $2, legal_reference = $3, joradp_number = $4,
			    published_date = $5, effective_date = $6, category = $7, impact_level = $8,
			    summary_fr = $9, impact_analysis = $10, compliance_status = $11, source_url = $12,
			    document_pdf = $13, document_filename = $14, document_sha256 = $15, document_size_bytes = $16,
			    updated_at = $17
			WHERE id = $18 AND organization_id IS NULL
		`, item.TitleFR, item.TitleAR, item.LegalReference, item.JORADPNumber,
			item.PublishedDate, item.EffectiveDate, string(item.Category), string(item.ImpactLevel),
			item.SummaryFR, item.ImpactAnalysis, string(item.ComplianceStatus), item.SourceURL,
			pdfBytes, filename, shaStr, sizeBytes,
			now, itemID)
		if err != nil {
			return nil, fmt.Errorf("échec mise à jour texte global avec PDF: %w", err)
		}
		cmdRows = cmd.RowsAffected()
	} else {
		cmd, err := r.pool.Exec(ctx, `
			UPDATE regulatory_watch_items
			SET title_fr = $1, title_ar = $2, legal_reference = $3, joradp_number = $4,
			    published_date = $5, effective_date = $6, category = $7, impact_level = $8,
			    summary_fr = $9, impact_analysis = $10, compliance_status = $11, source_url = $12,
			    updated_at = $13
			WHERE id = $14 AND organization_id IS NULL
		`, item.TitleFR, item.TitleAR, item.LegalReference, item.JORADPNumber,
			item.PublishedDate, item.EffectiveDate, string(item.Category), string(item.ImpactLevel),
			item.SummaryFR, item.ImpactAnalysis, string(item.ComplianceStatus), item.SourceURL,
			now, itemID)
		if err != nil {
			return nil, fmt.Errorf("échec mise à jour texte global: %w", err)
		}
		cmdRows = cmd.RowsAffected()
	}
	if cmdRows == 0 {
		return nil, ErrNotFound
	}
	return r.GetGlobalWatchItem(ctx, itemID)
}

// DeleteGlobalWatchItem supprime un texte officiel du socle global.
func (r *RegulatoryWatchRepository) DeleteGlobalWatchItem(ctx context.Context, itemID uuid.UUID) error {
	cmd, err := r.pool.Exec(ctx, `DELETE FROM regulatory_watch_items WHERE id = $1 AND organization_id IS NULL`, itemID)
	if err != nil {
		return fmt.Errorf("échec suppression texte global: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ExportGlobalWatchSyncItems retourne tous les textes globaux avec leurs PDFs encodés en base64 pour Silo ou paquet .pkg.
func (r *RegulatoryWatchRepository) ExportGlobalWatchSyncItems(ctx context.Context, encodeBase64 func([]byte) string) ([]GlobalWatchSyncItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			r.title_fr, COALESCE(r.title_ar, ''), r.legal_reference, COALESCE(r.joradp_number, ''),
			r.published_date, r.effective_date, r.category, r.impact_level, r.summary_fr,
			COALESCE(r.impact_analysis, ''), r.compliance_status, COALESCE(r.source_url, ''),
			COALESCE(r.document_filename, ''),
			COALESCE(NULLIF(r.document_sha256, ''), d.document_sha256, ''),
			CASE WHEN r.document_size_bytes > 0 THEN r.document_size_bytes ELSE COALESCE(d.document_size_bytes, 0) END,
			COALESCE(r.document_pdf, d.document_pdf)
		FROM regulatory_watch_items r
		LEFT JOIN regulatory_watch_documents d ON d.document_filename = r.document_filename
		WHERE r.organization_id IS NULL
		ORDER BY r.published_date DESC, r.legal_reference ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("échec export socle global veille: %w", err)
	}
	defer rows.Close()

	var out []GlobalWatchSyncItem
	for rows.Next() {
		var it GlobalWatchSyncItem
		var catStr, impStr, stStr string
		var pdfBytes []byte
		if err := rows.Scan(
			&it.TitleFR, &it.TitleAR, &it.LegalReference, &it.JORADPNumber,
			&it.PublishedDate, &it.EffectiveDate, &catStr, &impStr, &it.SummaryFR,
			&it.ImpactAnalysis, &stStr, &it.SourceURL,
			&it.DocumentFilename, &it.DocumentSHA256, &it.DocumentSizeBytes, &pdfBytes,
		); err != nil {
			return nil, fmt.Errorf("échec scan export veille: %w", err)
		}
		it.Category = domain.RegulatoryCategory(catStr)
		it.ImpactLevel = domain.ImpactLevel(impStr)
		it.ComplianceStatus = domain.RegulatoryComplianceStatus(stStr)
		if len(pdfBytes) > 0 && encodeBase64 != nil {
			it.DocumentPDFBase64 = encodeBase64(pdfBytes)
			if it.DocumentSHA256 == "" {
				sum := sha256.Sum256(pdfBytes)
				it.DocumentSHA256 = hex.EncodeToString(sum[:])
			}
			if it.DocumentSizeBytes == 0 {
				it.DocumentSizeBytes = int64(len(pdfBytes))
			}
		}
		out = append(out, it)
	}
	if out == nil {
		out = []GlobalWatchSyncItem{}
	}
	return out, nil
}

// UpsertGlobalWatchSyncItems applique un lot différentiel de textes officiels dans le socle global (côté Silo ou import .pkg).
func (r *RegulatoryWatchRepository) UpsertGlobalWatchSyncItems(ctx context.Context, items []GlobalWatchSyncItem, decodeBase64 func(string) ([]byte, error)) (inserted, updated, unchanged int, err error) {
	now := time.Now().UTC()
	for _, it := range items {
		if it.LegalReference == "" || it.TitleFR == "" {
			continue
		}
		var pdfBytes []byte
		if it.DocumentPDFBase64 != "" && decodeBase64 != nil {
			pdfBytes, err = decodeBase64(it.DocumentPDFBase64)
			if err != nil {
				return inserted, updated, unchanged, fmt.Errorf("PDF base64 invalide pour %s: %w", it.LegalReference, err)
			}
			if it.DocumentSHA256 == "" && len(pdfBytes) > 0 {
				sum := sha256.Sum256(pdfBytes)
				it.DocumentSHA256 = hex.EncodeToString(sum[:])
			}
			if it.DocumentSizeBytes == 0 && len(pdfBytes) > 0 {
				it.DocumentSizeBytes = int64(len(pdfBytes))
			}
		}

		var existingID uuid.UUID
		var existingTitle, existingTitleAR, existingJORADP, existingCat, existingImp, existingSummary, existingAnalysis, existingStatus, existingURL, existingSHA string
		var existingPub, existingEff time.Time
		err := r.pool.QueryRow(ctx, `
			SELECT id, title_fr, COALESCE(title_ar, ''), COALESCE(joradp_number, ''),
			       published_date, effective_date, category, impact_level,
			       summary_fr, COALESCE(impact_analysis, ''), compliance_status, COALESCE(source_url, ''),
			       COALESCE(document_sha256, '')
			FROM regulatory_watch_items
			WHERE organization_id IS NULL AND legal_reference = $1
		`, it.LegalReference).Scan(
			&existingID, &existingTitle, &existingTitleAR, &existingJORADP,
			&existingPub, &existingEff, &existingCat, &existingImp,
			&existingSummary, &existingAnalysis, &existingStatus, &existingURL,
			&existingSHA,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			_, insErr := r.pool.Exec(ctx, `
				INSERT INTO regulatory_watch_items (
					id, organization_id, title_fr, title_ar, legal_reference, joradp_number,
					published_date, effective_date, category, impact_level, summary_fr,
					impact_analysis, compliance_status, source_url,
					document_pdf, document_filename, document_sha256, document_size_bytes,
					created_at, updated_at
				) VALUES (
					$1, NULL, $2, $3, $4, $5,
					$6, $7, $8, $9, $10,
					$11, $12, $13,
					$14, $15, $16, $17,
					$18, $19
				)
			`, uuid.New(), it.TitleFR, it.TitleAR, it.LegalReference, it.JORADPNumber,
				it.PublishedDate, it.EffectiveDate, string(it.Category), string(it.ImpactLevel), it.SummaryFR,
				it.ImpactAnalysis, string(it.ComplianceStatus), it.SourceURL,
				pdfBytes, it.DocumentFilename, it.DocumentSHA256, it.DocumentSizeBytes,
				now, now)
			if insErr != nil {
				return inserted, updated, unchanged, fmt.Errorf("échec insertion sync %s: %w", it.LegalReference, insErr)
			}
			inserted++
			continue
		} else if err != nil {
			return inserted, updated, unchanged, fmt.Errorf("échec lecture sync %s: %w", it.LegalReference, err)
		}

		isUnchanged := existingTitle == it.TitleFR &&
			existingTitleAR == it.TitleAR &&
			existingJORADP == it.JORADPNumber &&
			existingPub.Format("2006-01-02") == it.PublishedDate.Format("2006-01-02") &&
			existingEff.Format("2006-01-02") == it.EffectiveDate.Format("2006-01-02") &&
			existingCat == string(it.Category) &&
			existingImp == string(it.ImpactLevel) &&
			existingSummary == it.SummaryFR &&
			existingAnalysis == it.ImpactAnalysis &&
			existingStatus == string(it.ComplianceStatus) &&
			existingURL == it.SourceURL &&
			(it.DocumentSHA256 == "" || existingSHA == it.DocumentSHA256)

		if isUnchanged {
			unchanged++
			continue
		}

		var pdfParam []byte
		if len(pdfBytes) > 0 {
			pdfParam = pdfBytes
		}
		_, updErr := r.pool.Exec(ctx, `
			UPDATE regulatory_watch_items
			SET title_fr = $1, title_ar = $2, joradp_number = $3,
			    published_date = $4, effective_date = $5, category = $6, impact_level = $7,
			    summary_fr = $8, impact_analysis = $9, compliance_status = $10, source_url = $11,
			    document_pdf = COALESCE($12, document_pdf),
			    document_filename = CASE WHEN $12 IS NOT NULL THEN $13 ELSE document_filename END,
			    document_sha256 = CASE WHEN $12 IS NOT NULL THEN $14 ELSE document_sha256 END,
			    document_size_bytes = CASE WHEN $12 IS NOT NULL THEN $15 ELSE document_size_bytes END,
			    updated_at = $16
			WHERE id = $17
		`, it.TitleFR, it.TitleAR, it.JORADPNumber,
			it.PublishedDate, it.EffectiveDate, string(it.Category), string(it.ImpactLevel),
			it.SummaryFR, it.ImpactAnalysis, string(it.ComplianceStatus), it.SourceURL,
			pdfParam, it.DocumentFilename, it.DocumentSHA256, it.DocumentSizeBytes,
			now, existingID)
		if updErr != nil {
			return inserted, updated, unchanged, fmt.Errorf("échec maj sync %s: %w", it.LegalReference, updErr)
		}
		updated++
	}
	return inserted, updated, unchanged, nil
}

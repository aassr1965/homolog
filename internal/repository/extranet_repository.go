package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/domain"
)

// ExtranetRepository gère les affectations externes (dossier_consultants), les dépôts Boîte Noire ASMF 3.2.S et les QTA
type ExtranetRepository struct {
	pool *pgxpool.Pool
}

// NewExtranetRepository instancie le repository Extranet / ASMF / QTA
func NewExtranetRepository(pool *pgxpool.Pool) *ExtranetRepository {
	return &ExtranetRepository{pool: pool}
}

// ListExternalUsers retourne les utilisateurs externes (consultant_externe, partenaire_fournisseur_api) de l'organisation
func (r *ExtranetRepository) ListExternalUsers(ctx context.Context, orgID uuid.UUID) ([]domain.ExternalUserOption, error) {
	query := `
		SELECT id, email, first_name, last_name, role, is_active, contract_expires_at
		FROM users
		WHERE organization_id = $1
		  AND role IN ('consultant_externe', 'partenaire_fournisseur_api')
		ORDER BY is_active DESC, last_name ASC, first_name ASC
	`
	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, fmt.Errorf("erreur listage comptes externes: %w", err)
	}
	defer rows.Close()

	users := make([]domain.ExternalUserOption, 0)
	for rows.Next() {
		var u domain.ExternalUserOption
		if err := rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &u.Role, &u.IsActive, &u.ContractExpiresAt); err != nil {
			return nil, fmt.Errorf("erreur scan compte externe: %w", err)
		}
		users = append(users, u)
	}
	return users, nil
}

// ListExternalAccessByDossier liste toutes les affectations externes d'un dossier (actives, expirées et révoquées)
func (r *ExtranetRepository) ListExternalAccessByDossier(ctx context.Context, orgID, dossierID uuid.UUID) ([]domain.ExternalAccessAssignment, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dossiers WHERE id = $1 AND organization_id = $2)`, dossierID, orgID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("erreur vérification dossier: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	query := `
		SELECT
			c.id, c.dossier_id, COALESCE(d.dossier_code, ''), c.user_id,
			u.email, u.first_name, u.last_name, u.role,
			COALESCE(c.access_scope, 'consultant_cro'), COALESCE(c.allowed_modules, '{}'),
			c.assigned_at, c.expires_at, c.revoked_at, c.revoked_by, c.created_by,
			COALESCE(c.notes, ''), c.created_at
		FROM dossier_consultants c
		JOIN dossiers d ON c.dossier_id = d.id
		JOIN users u ON c.user_id = u.id
		WHERE c.dossier_id = $1 AND d.organization_id = $2
		ORDER BY c.revoked_at NULLS FIRST, c.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, dossierID, orgID)
	if err != nil {
		return nil, fmt.Errorf("erreur listage accès externes: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	out := make([]domain.ExternalAccessAssignment, 0)
	for rows.Next() {
		var a domain.ExternalAccessAssignment
		var scopeStr string
		if err := rows.Scan(
			&a.ID, &a.DossierID, &a.DossierCode, &a.UserID,
			&a.UserEmail, &a.UserFirstName, &a.UserLastName, &a.UserRole,
			&scopeStr, &a.AllowedModules,
			&a.AssignedAt, &a.ExpiresAt, &a.RevokedAt, &a.RevokedBy, &a.CreatedBy,
			&a.Notes, &a.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erreur scan accès externe: %w", err)
		}
		a.AccessScope = domain.ExternalAccessScope(scopeStr)
		if a.AllowedModules == nil {
			a.AllowedModules = []string{}
		}
		a.IsActiveNow = a.RevokedAt == nil && (a.ExpiresAt == nil || a.ExpiresAt.After(now))
		out = append(out, a)
	}
	return out, nil
}

// GrantExternalAccess accorde ou réactive l'accès temporaire d'un consultant ou fournisseur API sur un dossier
func (r *ExtranetRepository) GrantExternalAccess(ctx context.Context, orgID uuid.UUID, a *domain.ExternalAccessAssignment) (*domain.ExternalAccessAssignment, error) {
	var dossierExists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dossiers WHERE id = $1 AND organization_id = $2)`, a.DossierID, orgID).Scan(&dossierExists); err != nil {
		return nil, fmt.Errorf("erreur vérification dossier: %w", err)
	}
	if !dossierExists {
		return nil, ErrNotFound
	}

	var userRole string
	err := r.pool.QueryRow(ctx, `SELECT role FROM users WHERE id = $1 AND organization_id = $2`, a.UserID, orgID).Scan(&userRole)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("utilisateur externe introuvable dans cette organisation")
		}
		return nil, fmt.Errorf("erreur vérification utilisateur: %w", err)
	}
	if userRole != string(domain.RoleConsultantExterne) && userRole != string(domain.RolePartenaireFournisseurAPI) {
		return nil, fmt.Errorf("seuls les rôles consultant_externe et partenaire_fournisseur_api peuvent recevoir un accès Extranet")
	}

	if a.AccessScope == "" {
		if userRole == string(domain.RolePartenaireFournisseurAPI) {
			a.AccessScope = domain.ExternalScopeAPIHolderASMF
		} else {
			a.AccessScope = domain.ExternalScopeConsultantCRO
		}
	}
	if a.AllowedModules == nil {
		if a.AccessScope == domain.ExternalScopeAPIHolderASMF {
			a.AllowedModules = []string{"3.2.S"}
		} else {
			a.AllowedModules = []string{}
		}
	}

	query := `
		INSERT INTO dossier_consultants (
			dossier_id, user_id, access_scope, allowed_modules, expires_at, notes, created_by, revoked_at, revoked_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, NULL, NULL)
		ON CONFLICT (dossier_id, user_id) DO UPDATE SET
			access_scope = EXCLUDED.access_scope,
			allowed_modules = EXCLUDED.allowed_modules,
			expires_at = EXCLUDED.expires_at,
			notes = EXCLUDED.notes,
			revoked_at = NULL,
			revoked_by = NULL,
			assigned_at = NOW()
		RETURNING id, assigned_at, created_at
	`
	err = r.pool.QueryRow(ctx, query,
		a.DossierID, a.UserID, string(a.AccessScope), a.AllowedModules, a.ExpiresAt, a.Notes, a.CreatedBy,
	).Scan(&a.ID, &a.AssignedAt, &a.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("erreur enregistrement accès externe: %w", err)
	}
	a.UserRole = userRole
	a.IsActiveNow = a.ExpiresAt == nil || a.ExpiresAt.After(time.Now().UTC())
	return a, nil
}

// UpdateExternalAccess prolonge ou modifie le périmètre d'une affectation externe existante
func (r *ExtranetRepository) UpdateExternalAccess(ctx context.Context, orgID, dossierID, assignmentID uuid.UUID, expiresAt *time.Time, allowedModules []string, notes string) error {
	if allowedModules == nil {
		allowedModules = []string{}
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE dossier_consultants c
		SET expires_at = $1, allowed_modules = $2, notes = $3
		FROM dossiers d
		WHERE c.id = $4 AND c.dossier_id = $5 AND c.dossier_id = d.id AND d.organization_id = $6 AND c.revoked_at IS NULL
	`, expiresAt, allowedModules, notes, assignmentID, dossierID, orgID)
	if err != nil {
		return fmt.Errorf("erreur mise à jour accès externe: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeExternalAccess révoque immédiatement une affectation externe de manière traçable
func (r *ExtranetRepository) RevokeExternalAccess(ctx context.Context, orgID, dossierID, assignmentID, revokedBy uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE dossier_consultants c
		SET revoked_at = NOW(), revoked_by = $1
		FROM dossiers d
		WHERE c.id = $2 AND c.dossier_id = $3 AND c.dossier_id = d.id AND d.organization_id = $4 AND c.revoked_at IS NULL
	`, revokedBy, assignmentID, dossierID, orgID)
	if err != nil {
		return fmt.Errorf("erreur révocation accès externe: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// HasActiveExternalAccess vérifie si un utilisateur externe dispose d'un accès actif non expiré et non révoqué sur un dossier
func (r *ExtranetRepository) HasActiveExternalAccess(ctx context.Context, orgID, dossierID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM dossier_consultants c
			JOIN dossiers d ON c.dossier_id = d.id
			WHERE c.dossier_id = $1 AND c.user_id = $2 AND d.organization_id = $3
			  AND c.revoked_at IS NULL
			  AND (c.expires_at IS NULL OR c.expires_at > NOW())
		)
	`, dossierID, userID, orgID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("erreur vérification accès externe actif: %w", err)
	}
	return ok, nil
}

// CreateASMFDeposit enregistre un dépôt Partie Fermée ASMF 3.2.S scellé et met à jour l'item 3.2.S si présent
func (r *ExtranetRepository) CreateASMFDeposit(ctx context.Context, dep *domain.ASMFRestrictedDeposit) (*domain.ASMFRestrictedDeposit, error) {
	if dep.ID == uuid.Nil {
		dep.ID = uuid.New()
	}
	now := time.Now().UTC()
	dep.CreatedAt = now
	dep.UpdatedAt = now
	if dep.Status == "" {
		dep.Status = domain.ASMFStatusDeposeScelle
	}
	if dep.EncryptionStatus == "" {
		dep.EncryptionStatus = "AES-256-GCM"
	}

	// Calcul du sceau d'intégrité cryptographique SHA-256 (attestation de complétude ANPP)
	sealPayload := fmt.Sprintf("ASMF-SEAL|%s|%s|%s|%s|%s|%s|%s",
		dep.OrganizationID.String(),
		dep.DossierID.String(),
		dep.DepositedBy.String(),
		dep.ASMFReference,
		dep.SectionCode,
		dep.FileSHA256,
		now.Format(time.RFC3339Nano),
	)
	sum := sha256.Sum256([]byte(sealPayload))
	dep.SealHash = hex.EncodeToString(sum[:])

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("échec début transaction dépôt ASMF: %w", err)
	}
	defer tx.Rollback(ctx)

	// Si aucun checklist_item_id fourni, on tente de rattacher automatiquement à l'item 3.2.S correspondant
	if dep.ChecklistItemID == nil {
		var itemID uuid.UUID
		errFind := tx.QueryRow(ctx, `
			SELECT id FROM dossier_checklist_items
			WHERE dossier_id = $1 AND (UPPER(item_code) = UPPER($2) OR UPPER(item_code) LIKE '3.2.S%')
			ORDER BY CASE WHEN UPPER(item_code) = UPPER($2) THEN 0 ELSE 1 END, sort_order ASC
			LIMIT 1
		`, dep.DossierID, dep.SectionCode).Scan(&itemID)
		if errFind == nil {
			dep.ChecklistItemID = &itemID
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO asmf_restricted_deposits (
			id, organization_id, dossier_id, checklist_item_id, deposited_by,
			supplier_name, substance_name, asmf_reference, section_code, version_label,
			original_filename, mime_type, file_size_bytes, file_sha256, storage_path,
			encryption_status, seal_hash, status, notes, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15,
			$16, $17, $18, $19, $20, $21
		)
	`,
		dep.ID, dep.OrganizationID, dep.DossierID, dep.ChecklistItemID, dep.DepositedBy,
		dep.SupplierName, dep.SubstanceName, dep.ASMFReference, dep.SectionCode, dep.VersionLabel,
		dep.OriginalFilename, dep.MimeType, dep.FileSizeBytes, dep.FileSHA256, dep.StoragePath,
		dep.EncryptionStatus, dep.SealHash, string(dep.Status), dep.Notes, dep.CreatedAt, dep.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur insertion dépôt ASMF: %w", err)
	}

	// Mise à jour de complétude de l'item checklist 3.2.S (sans jamais exposer le fichier binaire au labo)
	if dep.ChecklistItemID != nil {
		note := fmt.Sprintf("Partie Fermée ASMF %s (%s) déposée et scellée SHA-256 par le fournisseur API (%s)", dep.ASMFReference, dep.VersionLabel, dep.SupplierName)
		_, _ = tx.Exec(ctx, `
			UPDATE dossier_checklist_items
			SET status = 'conforme',
			    validation_notes = $1,
			    updated_at = NOW()
			WHERE id = $2 AND dossier_id = $3
		`, note, *dep.ChecklistItemID, dep.DossierID)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("échec commit dépôt ASMF: %w", err)
	}
	return dep, nil
}

// ListASMFDeposits liste les dépôts ASMF d'une organisation (filtrés par dossier et/ou déposant si fournisseur API)
func (r *ExtranetRepository) ListASMFDeposits(ctx context.Context, orgID uuid.UUID, dossierID *uuid.UUID, onlyDepositorID *uuid.UUID) ([]domain.ASMFRestrictedDeposit, error) {
	query := `
		SELECT
			a.id, a.organization_id, a.dossier_id, COALESCE(d.dossier_code, ''),
			a.checklist_item_id, a.deposited_by,
			COALESCE(u.first_name || ' ' || u.last_name, ''), COALESCE(u.email, ''),
			a.supplier_name, a.substance_name, a.asmf_reference, a.section_code, a.version_label,
			a.original_filename, a.mime_type, a.file_size_bytes, a.file_sha256, a.storage_path,
			a.encryption_status, a.seal_hash, a.status, COALESCE(a.notes, ''),
			a.created_at, a.updated_at
		FROM asmf_restricted_deposits a
		JOIN dossiers d ON a.dossier_id = d.id
		LEFT JOIN users u ON a.deposited_by = u.id
		WHERE a.organization_id = $1
	`
	args := []any{orgID}
	argIdx := 2
	if dossierID != nil {
		query += fmt.Sprintf(" AND a.dossier_id = $%d", argIdx)
		args = append(args, *dossierID)
		argIdx++
	}
	if onlyDepositorID != nil {
		query += fmt.Sprintf(" AND a.deposited_by = $%d", argIdx)
		args = append(args, *onlyDepositorID)
		argIdx++
	}
	query += " ORDER BY a.created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("erreur listage dépôts ASMF: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ASMFRestrictedDeposit, 0)
	for rows.Next() {
		var dep domain.ASMFRestrictedDeposit
		var statusStr string
		if err := rows.Scan(
			&dep.ID, &dep.OrganizationID, &dep.DossierID, &dep.DossierCode,
			&dep.ChecklistItemID, &dep.DepositedBy,
			&dep.DepositorName, &dep.DepositorEmail,
			&dep.SupplierName, &dep.SubstanceName, &dep.ASMFReference, &dep.SectionCode, &dep.VersionLabel,
			&dep.OriginalFilename, &dep.MimeType, &dep.FileSizeBytes, &dep.FileSHA256, &dep.StoragePath,
			&dep.EncryptionStatus, &dep.SealHash, &statusStr, &dep.Notes,
			&dep.CreatedAt, &dep.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erreur scan dépôt ASMF: %w", err)
		}
		dep.Status = domain.ASMFDepositStatus(statusStr)
		out = append(out, dep)
	}
	return out, nil
}

// GetASMFDepositByID récupère un dépôt ASMF par son ID avec isolation multi-tenant
func (r *ExtranetRepository) GetASMFDepositByID(ctx context.Context, orgID, depositID uuid.UUID) (*domain.ASMFRestrictedDeposit, error) {
	query := `
		SELECT
			a.id, a.organization_id, a.dossier_id, COALESCE(d.dossier_code, ''),
			a.checklist_item_id, a.deposited_by,
			COALESCE(u.first_name || ' ' || u.last_name, ''), COALESCE(u.email, ''),
			a.supplier_name, a.substance_name, a.asmf_reference, a.section_code, a.version_label,
			a.original_filename, a.mime_type, a.file_size_bytes, a.file_sha256, a.storage_path,
			a.encryption_status, a.seal_hash, a.status, COALESCE(a.notes, ''),
			a.created_at, a.updated_at
		FROM asmf_restricted_deposits a
		JOIN dossiers d ON a.dossier_id = d.id
		LEFT JOIN users u ON a.deposited_by = u.id
		WHERE a.id = $1 AND a.organization_id = $2
	`
	var dep domain.ASMFRestrictedDeposit
	var statusStr string
	err := r.pool.QueryRow(ctx, query, depositID, orgID).Scan(
		&dep.ID, &dep.OrganizationID, &dep.DossierID, &dep.DossierCode,
		&dep.ChecklistItemID, &dep.DepositedBy,
		&dep.DepositorName, &dep.DepositorEmail,
		&dep.SupplierName, &dep.SubstanceName, &dep.ASMFReference, &dep.SectionCode, &dep.VersionLabel,
		&dep.OriginalFilename, &dep.MimeType, &dep.FileSizeBytes, &dep.FileSHA256, &dep.StoragePath,
		&dep.EncryptionStatus, &dep.SealHash, &statusStr, &dep.Notes,
		&dep.CreatedAt, &dep.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("erreur lecture dépôt ASMF: %w", err)
	}
	dep.Status = domain.ASMFDepositStatus(statusStr)
	return &dep, nil
}

// ListQTAs retourne tous les Accords Techniques Qualité (QTA) d'une organisation avec calcul KPI J-90/J-30/Expiré
func (r *ExtranetRepository) ListQTAs(ctx context.Context, orgID uuid.UUID, statusFilter string) ([]domain.QualityTechnicalAgreement, domain.QTADashboardSummary, error) {
	query := `
		SELECT
			q.id, q.organization_id, q.qta_reference, q.partner_name, q.partner_type,
			COALESCE(q.partner_country, ''), COALESCE(q.substance_or_scope, ''),
			q.linked_dossier_id, COALESCE(d.dossier_code, ''),
			q.linked_user_id, q.signed_at, q.expires_at, q.status,
			q.ged_document_id, COALESCE(q.owner_name, ''), COALESCE(q.notes, ''),
			q.created_by, q.created_at, q.updated_at
		FROM quality_technical_agreements q
		LEFT JOIN dossiers d ON q.linked_dossier_id = d.id
		WHERE q.organization_id = $1
		ORDER BY q.expires_at ASC, q.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, domain.QTADashboardSummary{}, fmt.Errorf("erreur listage QTA: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	var summary domain.QTADashboardSummary
	all := make([]domain.QualityTechnicalAgreement, 0)
	filtered := make([]domain.QualityTechnicalAgreement, 0)

	for rows.Next() {
		var q domain.QualityTechnicalAgreement
		var ptStr string
		var signedAt *time.Time
		var expiresAt time.Time

		if err := rows.Scan(
			&q.ID, &q.OrganizationID, &q.QTAReference, &q.PartnerName, &ptStr,
			&q.PartnerCountry, &q.SubstanceOrScope,
			&q.LinkedDossierID, &q.LinkedDossierRef,
			&q.LinkedUserID, &signedAt, &expiresAt, &q.Status,
			&q.GEDDocumentID, &q.OwnerName, &q.Notes,
			&q.CreatedBy, &q.CreatedAt, &q.UpdatedAt,
		); err != nil {
			return nil, domain.QTADashboardSummary{}, fmt.Errorf("erreur scan QTA: %w", err)
		}

		q.PartnerType = domain.QTAPartnerType(ptStr)
		if signedAt != nil {
			s := signedAt.Format("2006-01-02")
			q.SignedAt = &s
		}
		q.ExpiresAt = expiresAt.Format("2006-01-02")
		q.DaysRemaining, q.AlertLevel = domain.ComputeQTAAlert(expiresAt, q.Status, now)

		summary.Total++
		switch q.Status {
		case "suspendu":
			summary.Suspended++
		case "resilie":
			summary.Terminated++
		default:
			if q.AlertLevel == domain.QTAAlertExpired {
				summary.Expired++
			} else {
				summary.Active++
				if q.AlertLevel == domain.QTAAlertCritical30D {
					summary.AlertJ30++
				} else if q.AlertLevel == domain.QTAAlertWarning90D {
					summary.AlertJ90++
				}
			}
		}

		all = append(all, q)
	}

	sf := strings.TrimSpace(strings.ToLower(statusFilter))
	if sf == "" || sf == "all" {
		return all, summary, nil
	}
	for _, q := range all {
		switch sf {
		case "alert_j90":
			if q.AlertLevel == domain.QTAAlertWarning90D || q.AlertLevel == domain.QTAAlertCritical30D {
				filtered = append(filtered, q)
			}
		case "alert_j30":
			if q.AlertLevel == domain.QTAAlertCritical30D {
				filtered = append(filtered, q)
			}
		case "expired":
			if q.AlertLevel == domain.QTAAlertExpired {
				filtered = append(filtered, q)
			}
		default:
			if strings.ToLower(q.Status) == sf {
				filtered = append(filtered, q)
			}
		}
	}
	return filtered, summary, nil
}

// CreateQTA insère un nouvel Accord Technique Qualité (QTA)
func (r *ExtranetRepository) CreateQTA(ctx context.Context, q *domain.QualityTechnicalAgreement, signedAt *time.Time, expiresAt time.Time) (*domain.QualityTechnicalAgreement, error) {
	if q.ID == uuid.Nil {
		q.ID = uuid.New()
	}
	now := time.Now().UTC()
	q.CreatedAt = now
	q.UpdatedAt = now
	if q.Status == "" {
		q.Status = "actif"
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO quality_technical_agreements (
			id, organization_id, qta_reference, partner_name, partner_type,
			partner_country, substance_or_scope, linked_dossier_id, linked_user_id,
			signed_at, expires_at, status, ged_document_id, owner_name, notes,
			created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9,
			$10, $11, $12, $13, $14, $15,
			$16, $17, $18
		)
	`,
		q.ID, q.OrganizationID, q.QTAReference, q.PartnerName, string(q.PartnerType),
		q.PartnerCountry, q.SubstanceOrScope, q.LinkedDossierID, q.LinkedUserID,
		signedAt, expiresAt, q.Status, q.GEDDocumentID, q.OwnerName, q.Notes,
		q.CreatedBy, q.CreatedAt, q.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur création QTA: %w", err)
	}
	q.ExpiresAt = expiresAt.Format("2006-01-02")
	if signedAt != nil {
		s := signedAt.Format("2006-01-02")
		q.SignedAt = &s
	}
	q.DaysRemaining, q.AlertLevel = domain.ComputeQTAAlert(expiresAt, q.Status, now)
	return q, nil
}

// UpdateQTA met à jour un Accord Technique Qualité existant avec isolation multi-tenant
func (r *ExtranetRepository) UpdateQTA(ctx context.Context, orgID, qtaID uuid.UUID, q *domain.QualityTechnicalAgreement, signedAt *time.Time, expiresAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE quality_technical_agreements
		SET partner_name = $1,
		    partner_type = $2,
		    partner_country = $3,
		    substance_or_scope = $4,
		    linked_dossier_id = $5,
		    linked_user_id = $6,
		    signed_at = $7,
		    expires_at = $8,
		    status = $9,
		    owner_name = $10,
		    notes = $11,
		    updated_at = NOW()
		WHERE id = $12 AND organization_id = $13
	`,
		q.PartnerName, string(q.PartnerType), q.PartnerCountry, q.SubstanceOrScope,
		q.LinkedDossierID, q.LinkedUserID, signedAt, expiresAt, q.Status, q.OwnerName, q.Notes,
		qtaID, orgID,
	)
	if err != nil {
		return fmt.Errorf("erreur mise à jour QTA: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteQTA supprime un QTA (avec isolation multi-tenant)
func (r *ExtranetRepository) DeleteQTA(ctx context.Context, orgID, qtaID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM quality_technical_agreements WHERE id = $1 AND organization_id = $2`, qtaID, orgID)
	if err != nil {
		return fmt.Errorf("erreur suppression QTA: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

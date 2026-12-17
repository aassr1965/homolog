package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/domain"
)

// InspectionRoomRepository gère les sessions de Salle d'Inspection Virtuelle ANPP (Jalon 2.14)
type InspectionRoomRepository struct {
	pool *pgxpool.Pool
}

// NewInspectionRoomRepository instancie le repository Salle d'Inspection Virtuelle
func NewInspectionRoomRepository(pool *pgxpool.Pool) *InspectionRoomRepository {
	return &InspectionRoomRepository{pool: pool}
}

// ListInspectorUsers retourne les comptes auditeur_inspecteur de l'organisation
func (r *InspectionRoomRepository) ListInspectorUsers(ctx context.Context, orgID uuid.UUID) ([]domain.InspectionInspectorOption, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, first_name, last_name, is_active
		FROM users
		WHERE organization_id = $1 AND role = 'auditeur_inspecteur'
		ORDER BY is_active DESC, last_name ASC, first_name ASC
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("erreur listage inspecteurs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.InspectionInspectorOption, 0)
	for rows.Next() {
		var u domain.InspectionInspectorOption
		if err := rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &u.IsActive); err != nil {
			return nil, fmt.Errorf("erreur scan inspecteur: %w", err)
		}
		out = append(out, u)
	}
	return out, nil
}

func hydrateSessionTiming(s *domain.InspectionRoomSession, now time.Time) {
	if s.AllowedDossierIDs == nil {
		s.AllowedDossierIDs = []uuid.UUID{}
	}
	if s.AllowedLotReleaseIDs == nil {
		s.AllowedLotReleaseIDs = []uuid.UUID{}
	}
	if s.RevokedAt != nil || s.Status == "revoked" {
		s.Status = "revoked"
		s.IsActiveNow = false
		s.RemainingMinutes = 0
		return
	}
	if now.After(s.ExpiresAt) {
		s.Status = "expired"
		s.IsActiveNow = false
		s.RemainingMinutes = 0
		return
	}
	s.Status = "active"
	s.IsActiveNow = true
	s.RemainingMinutes = int(math.Ceil(s.ExpiresAt.Sub(now).Minutes()))
}

// ListSessions liste les sessions d'inspection de l'organisation (filtrées sur l'inspecteur si non-admin)
func (r *InspectionRoomRepository) ListSessions(ctx context.Context, orgID uuid.UUID, onlyInspectorID *uuid.UUID) ([]domain.InspectionRoomSession, error) {
	query := `
		SELECT
			s.id, s.organization_id, s.session_code, s.title, s.authority_name,
			s.inspector_user_id, COALESCE(NULLIF(s.inspector_name, ''), u.first_name || ' ' || u.last_name), COALESCE(u.email, ''),
			s.allowed_dossier_ids, s.allowed_lot_release_ids,
			s.include_corporate_agrements, s.include_sops, s.include_asmf_restricted, s.mask_financials,
			s.duration_hours, s.starts_at, s.expires_at, s.status,
			s.created_by, s.revoked_by, s.revoked_at, COALESCE(s.notes, ''),
			COALESCE(s.last_pack_sha256, ''), s.last_pack_exported_at,
			s.created_at, s.updated_at
		FROM inspection_room_sessions s
		LEFT JOIN users u ON s.inspector_user_id = u.id
		WHERE s.organization_id = $1
	`
	args := []any{orgID}
	if onlyInspectorID != nil {
		query += " AND s.inspector_user_id = $2"
		args = append(args, *onlyInspectorID)
	}
	query += " ORDER BY s.created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("erreur listage sessions inspection: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	out := make([]domain.InspectionRoomSession, 0)
	for rows.Next() {
		var s domain.InspectionRoomSession
		if err := rows.Scan(
			&s.ID, &s.OrganizationID, &s.SessionCode, &s.Title, &s.AuthorityName,
			&s.InspectorUserID, &s.InspectorName, &s.InspectorEmail,
			&s.AllowedDossierIDs, &s.AllowedLotReleaseIDs,
			&s.IncludeCorporateAgrements, &s.IncludeSOPs, &s.IncludeASMFRestricted, &s.MaskFinancials,
			&s.DurationHours, &s.StartsAt, &s.ExpiresAt, &s.Status,
			&s.CreatedBy, &s.RevokedBy, &s.RevokedAt, &s.Notes,
			&s.LastPackSHA256, &s.LastPackExportedAt,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erreur scan session inspection: %w", err)
		}
		hydrateSessionTiming(&s, now)
		out = append(out, s)
	}
	return out, nil
}

// GetSessionByID charge une session d'inspection avec isolation multi-tenant
func (r *InspectionRoomRepository) GetSessionByID(ctx context.Context, orgID, sessionID uuid.UUID) (*domain.InspectionRoomSession, error) {
	query := `
		SELECT
			s.id, s.organization_id, s.session_code, s.title, s.authority_name,
			s.inspector_user_id, COALESCE(NULLIF(s.inspector_name, ''), u.first_name || ' ' || u.last_name), COALESCE(u.email, ''),
			s.allowed_dossier_ids, s.allowed_lot_release_ids,
			s.include_corporate_agrements, s.include_sops, s.include_asmf_restricted, s.mask_financials,
			s.duration_hours, s.starts_at, s.expires_at, s.status,
			s.created_by, s.revoked_by, s.revoked_at, COALESCE(s.notes, ''),
			COALESCE(s.last_pack_sha256, ''), s.last_pack_exported_at,
			s.created_at, s.updated_at
		FROM inspection_room_sessions s
		LEFT JOIN users u ON s.inspector_user_id = u.id
		WHERE s.id = $1 AND s.organization_id = $2
	`
	var s domain.InspectionRoomSession
	err := r.pool.QueryRow(ctx, query, sessionID, orgID).Scan(
		&s.ID, &s.OrganizationID, &s.SessionCode, &s.Title, &s.AuthorityName,
		&s.InspectorUserID, &s.InspectorName, &s.InspectorEmail,
		&s.AllowedDossierIDs, &s.AllowedLotReleaseIDs,
		&s.IncludeCorporateAgrements, &s.IncludeSOPs, &s.IncludeASMFRestricted, &s.MaskFinancials,
		&s.DurationHours, &s.StartsAt, &s.ExpiresAt, &s.Status,
		&s.CreatedBy, &s.RevokedBy, &s.RevokedAt, &s.Notes,
		&s.LastPackSHA256, &s.LastPackExportedAt,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("erreur lecture session inspection: %w", err)
	}
	hydrateSessionTiming(&s, time.Now().UTC())
	return &s, nil
}

// CreateSession ouvre une nouvelle session temporaire de Salle d'Inspection Virtuelle (48h par défaut)
func (r *InspectionRoomRepository) CreateSession(ctx context.Context, s *domain.InspectionRoomSession) (*domain.InspectionRoomSession, error) {
	var role, fullName, email string
	err := r.pool.QueryRow(ctx, `
		SELECT role, first_name || ' ' || last_name, email
		FROM users
		WHERE id = $1 AND organization_id = $2
	`, s.InspectorUserID, s.OrganizationID).Scan(&role, &fullName, &email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("compte inspecteur introuvable dans cette organisation")
		}
		return nil, fmt.Errorf("erreur vérification inspecteur: %w", err)
	}
	if role != string(domain.RoleAuditeurInspecteur) {
		return nil, fmt.Errorf("seul un compte au rôle auditeur_inspecteur peut être assigné à une Salle d'Inspection Virtuelle")
	}

	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	now := time.Now().UTC()
	if s.DurationHours <= 0 {
		s.DurationHours = 48
	}
	if s.DurationHours > 168 {
		s.DurationHours = 168
	}
	s.StartsAt = now
	s.ExpiresAt = now.Add(time.Duration(s.DurationHours) * time.Hour)
	s.Status = "active"
	s.MaskFinancials = true // Masquage PCSU/FOB toujours garanti
	if s.InspectorName == "" {
		s.InspectorName = fullName
	}
	s.InspectorEmail = email
	if s.AllowedDossierIDs == nil {
		s.AllowedDossierIDs = []uuid.UUID{}
	}
	if s.AllowedLotReleaseIDs == nil {
		s.AllowedLotReleaseIDs = []uuid.UUID{}
	}
	s.CreatedAt = now
	s.UpdatedAt = now

	_, err = r.pool.Exec(ctx, `
		INSERT INTO inspection_room_sessions (
			id, organization_id, session_code, title, authority_name,
			inspector_user_id, inspector_name, allowed_dossier_ids, allowed_lot_release_ids,
			include_corporate_agrements, include_sops, include_asmf_restricted, mask_financials,
			duration_hours, starts_at, expires_at, status, created_by, notes, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9,
			$10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19, $20, $21
		)
	`,
		s.ID, s.OrganizationID, s.SessionCode, s.Title, s.AuthorityName,
		s.InspectorUserID, s.InspectorName, s.AllowedDossierIDs, s.AllowedLotReleaseIDs,
		s.IncludeCorporateAgrements, s.IncludeSOPs, s.IncludeASMFRestricted, s.MaskFinancials,
		s.DurationHours, s.StartsAt, s.ExpiresAt, s.Status, s.CreatedBy, s.Notes, s.CreatedAt, s.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur création session inspection: %w", err)
	}
	hydrateSessionTiming(s, now)
	return s, nil
}

// ExtendSession prolonge la durée d'une session active (ex: +24h)
func (r *InspectionRoomRepository) ExtendSession(ctx context.Context, orgID, sessionID uuid.UUID, addHours int) (*domain.InspectionRoomSession, error) {
	if addHours <= 0 || addHours > 168 {
		addHours = 24
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE inspection_room_sessions
		SET expires_at = GREATEST(expires_at, NOW()) + ($1 * INTERVAL '1 hour'),
		    duration_hours = duration_hours + $1,
		    status = 'active',
		    updated_at = NOW()
		WHERE id = $2 AND organization_id = $3 AND revoked_at IS NULL
	`, addHours, sessionID, orgID)
	if err != nil {
		return nil, fmt.Errorf("erreur prolongation session inspection: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.GetSessionByID(ctx, orgID, sessionID)
}

// RevokeSession coupe immédiatement l'accès à la Salle d'Inspection Virtuelle
func (r *InspectionRoomRepository) RevokeSession(ctx context.Context, orgID, sessionID, revokedBy uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE inspection_room_sessions
		SET status = 'revoked', revoked_at = NOW(), revoked_by = $1, updated_at = NOW()
		WHERE id = $2 AND organization_id = $3 AND revoked_at IS NULL
	`, revokedBy, sessionID, orgID)
	if err != nil {
		return fmt.Errorf("erreur révocation session inspection: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordPackExport consigne l'empreinte SHA-256 du dernier Pack d'Inspection exporté
func (r *InspectionRoomRepository) RecordPackExport(ctx context.Context, orgID, sessionID uuid.UUID, sha256Hex string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE inspection_room_sessions
		SET last_pack_sha256 = $1, last_pack_exported_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND organization_id = $3
	`, sha256Hex, sessionID, orgID)
	return err
}

// BuildWorkspace construit la vue cloisonnée en lecture seule de la Salle d'Inspection Virtuelle
func (r *InspectionRoomRepository) BuildWorkspace(ctx context.Context, orgID uuid.UUID, orgName string, sess *domain.InspectionRoomSession) (*domain.InspectionRoomWorkspace, error) {
	ws := &domain.InspectionRoomWorkspace{
		Session:       *sess,
		Organization:  orgName,
		GeneratedAt:   time.Now().UTC(),
		Dossiers:      make([]domain.InspectionRoomDossierView, 0),
		Lots:          make([]domain.InspectionRoomLotView, 0),
		AgrementsMIPH: make([]domain.InspectionRoomCorporateView, 0),
		SOPs:          make([]domain.InspectionRoomSOPView, 0),
		ASMFDeposits:  make([]domain.ASMFRestrictedDeposit, 0),
		AuditTrail:    make([]domain.InspectionRoomAuditEntry, 0),
	}

	entityIDsForAudit := []string{sess.ID.String()}

	// 1. Dossiers CTD / DM autorisés uniquement (avec masquage commercial PCSU/FOB/1.A.4/1.H.4)
	if len(sess.AllowedDossierIDs) > 0 {
		dRows, err := r.pool.Query(ctx, `
			SELECT
				d.id, COALESCE(d.dossier_code, ''), d.product_type, COALESCE(d.procedure_code, ''),
				COALESCE(m.brand_name_fr, dm.commercial_name_fr, d.internal_reference, ''),
				d.status, COALESCE(d.anpp_official_reference, ''), COALESCE(d.completeness_percent, 0),
				d.pdt_signed_at, COALESCE(d.pdt_signature_seal, '')
			FROM dossiers d
			LEFT JOIN medicines m ON d.medicine_id = m.id
			LEFT JOIN medical_devices dm ON d.medical_device_id = dm.id
			WHERE d.organization_id = $1 AND d.id = ANY($2)
			ORDER BY d.created_at DESC
		`, orgID, sess.AllowedDossierIDs)
		if err != nil {
			return nil, fmt.Errorf("erreur chargement dossiers inspection: %w", err)
		}
		for dRows.Next() {
			var dv domain.InspectionRoomDossierView
			if err := dRows.Scan(
				&dv.ID, &dv.DossierCode, &dv.ProductType, &dv.ProcedureCode,
				&dv.ProductName, &dv.Status, &dv.ANPPOfficialRef, &dv.CompletenessPercent,
				&dv.PDTSignedAt, &dv.PDTSignatureSeal,
			); err != nil {
				dRows.Close()
				return nil, fmt.Errorf("erreur scan dossier inspection: %w", err)
			}
			dv.Items = make([]domain.InspectionRoomChecklistItem, 0)
			ws.Dossiers = append(ws.Dossiers, dv)
			entityIDsForAudit = append(entityIDsForAudit, dv.ID.String())
		}
		dRows.Close()

		for i := range ws.Dossiers {
			iRows, err := r.pool.Query(ctx, `
				SELECT
					ci.id, ci.module_number, ci.item_code, ci.title_fr, ci.status,
					COALESCE(ci.workflow_status, 'draft_pending'),
					COALESCE(ci.security_classification, 'STANDARD'),
					ci.approver_signed_at, COALESCE(ci.approver_signature_seal, ''),
					COALESCE(g.document_code, ''), COALESCE(g.current_version, '')
				FROM dossier_checklist_items ci
				LEFT JOIN ged_documents g ON ci.ged_document_id = g.id
				WHERE ci.dossier_id = $1
				ORDER BY ci.module_number ASC, ci.sort_order ASC, ci.item_code ASC
			`, ws.Dossiers[i].ID)
			if err != nil {
				return nil, fmt.Errorf("erreur chargement checklist inspection: %w", err)
			}
			for iRows.Next() {
				var it domain.InspectionRoomChecklistItem
				var secClass string
				if err := iRows.Scan(
					&it.ID, &it.ModuleNumber, &it.ItemCode, &it.TitleFR, &it.Status,
					&it.WorkflowStatus, &secClass,
					&it.ApproverSignedAt, &it.ApproverSignatureSeal,
					&it.GEDDocumentCode, &it.GEDVersion,
				); err != nil {
					iRows.Close()
					return nil, fmt.Errorf("erreur scan item inspection: %w", err)
				}
				if sess.MaskFinancials && domain.IsFinancialSecretItem(it.ItemCode, secClass) {
					it.TitleFR = "[MASQUÉ — SECRET COMMERCIAL / PRIX PCSU-FOB]"
					it.GEDDocumentCode = ""
					it.GEDVersion = ""
					it.IsFinancialMasked = true
				}
				ws.Dossiers[i].Items = append(ws.Dossiers[i].Items, it)
			}
			iRows.Close()
		}

		// Dépôts ASMF Partie Fermée 3.2.S rattachés aux dossiers audités (l'inspecteur ANPP peut les télécharger)
		if sess.IncludeASMFRestricted {
			aRows, err := r.pool.Query(ctx, `
				SELECT
					a.id, a.organization_id, a.dossier_id, COALESCE(d.dossier_code, ''),
					a.deposited_by, a.supplier_name, a.substance_name, a.asmf_reference,
					a.section_code, a.version_label, a.original_filename, a.mime_type,
					a.file_size_bytes, a.file_sha256, a.encryption_status, a.seal_hash,
					a.status, a.created_at, a.updated_at
				FROM asmf_restricted_deposits a
				JOIN dossiers d ON a.dossier_id = d.id
				WHERE a.organization_id = $1 AND a.dossier_id = ANY($2)
				ORDER BY a.created_at DESC
			`, orgID, sess.AllowedDossierIDs)
			if err == nil {
				for aRows.Next() {
					var dep domain.ASMFRestrictedDeposit
					var statusStr string
					if err := aRows.Scan(
						&dep.ID, &dep.OrganizationID, &dep.DossierID, &dep.DossierCode,
						&dep.DepositedBy, &dep.SupplierName, &dep.SubstanceName, &dep.ASMFReference,
						&dep.SectionCode, &dep.VersionLabel, &dep.OriginalFilename, &dep.MimeType,
						&dep.FileSizeBytes, &dep.FileSHA256, &dep.EncryptionStatus, &dep.SealHash,
						&statusStr, &dep.CreatedAt, &dep.UpdatedAt,
					); err == nil {
						dep.Status = domain.ASMFDepositStatus(statusStr)
						dep.CanDownloadRaw = true
						ws.ASMFDeposits = append(ws.ASMFDeposits, dep)
					}
				}
				aRows.Close()
			}
		}
	}

	// 2. Lots DCE sélectionnés uniquement
	if len(sess.AllowedLotReleaseIDs) > 0 {
		lRows, err := r.pool.Query(ctx, `
			SELECT id, product_kind, commercial_name, lot_number,
			       COALESCE(homologation_or_de_ref, ''), COALESCE(production_site, ''),
			       COALESCE(qc_site, ''), status, signed_at
			FROM import_lot_releases
			WHERE organization_id = $1 AND id = ANY($2)
			ORDER BY created_at DESC
		`, orgID, sess.AllowedLotReleaseIDs)
		if err != nil {
			return nil, fmt.Errorf("erreur chargement lots inspection: %w", err)
		}
		for lRows.Next() {
			var lv domain.InspectionRoomLotView
			if err := lRows.Scan(
				&lv.ID, &lv.ProductKind, &lv.CommercialName, &lv.LotNumber,
				&lv.HomologationOrDERef, &lv.ProductionSite, &lv.QCSite, &lv.Status, &lv.SignedAt,
			); err != nil {
				lRows.Close()
				return nil, fmt.Errorf("erreur scan lot inspection: %w", err)
			}
			ws.Lots = append(ws.Lots, lv)
			entityIDsForAudit = append(entityIDsForAudit, lv.ID.String())
		}
		lRows.Close()
	}

	// 3. Agréments MIPH (si activés)
	if sess.IncludeCorporateAgrements {
		cRows, err := r.pool.Query(ctx, `
			SELECT id, application_number, category, nature, title, status,
			       COALESCE(decision_ref, ''), COALESCE(pdt_signature_seal, '')
			FROM corporate_applications
			WHERE organization_id = $1
			ORDER BY created_at DESC
			LIMIT 50
		`, orgID)
		if err == nil {
			for cRows.Next() {
				var cv domain.InspectionRoomCorporateView
				if err := cRows.Scan(
					&cv.ID, &cv.ApplicationNumber, &cv.Category, &cv.Nature,
					&cv.Title, &cv.Status, &cv.DecisionRef, &cv.PDTSignatureSeal,
				); err == nil {
					ws.AgrementsMIPH = append(ws.AgrementsMIPH, cv)
				}
			}
			cRows.Close()
		}
	}

	// 4. SOP en vigueur (GED Qualité 02_ uniquement, jamais 01_ finance/commercial)
	if sess.IncludeSOPs {
		sRows, err := r.pool.Query(ctx, `
			SELECT id, document_code, title_fr, current_version, taxonomy_path, status
			FROM ged_documents
			WHERE organization_id = $1
			  AND status = 'en_vigueur'
			  AND taxonomy_path LIKE '02_%'
			ORDER BY updated_at DESC
			LIMIT 100
		`, orgID)
		if err == nil {
			for sRows.Next() {
				var sv domain.InspectionRoomSOPView
				if err := sRows.Scan(
					&sv.ID, &sv.DocumentCode, &sv.TitleFR, &sv.CurrentVersion, &sv.TaxonomyPath, &sv.Status,
				); err == nil {
					ws.SOPs = append(ws.SOPs, sv)
				}
			}
			sRows.Close()
		}
	}

	// 5. Audit Trail strictement circonscrit aux entités auditées
	auRows, err := r.pool.Query(ctx, `
		SELECT id, action, entity_type, COALESCE(entity_id, ''), user_email, user_role, COALESCE(sha256_hash, ''), created_at
		FROM audit_logs
		WHERE organization_id = $1 AND entity_id = ANY($2)
		ORDER BY created_at DESC
		LIMIT 200
	`, orgID, entityIDsForAudit)
	if err == nil {
		for auRows.Next() {
			var ae domain.InspectionRoomAuditEntry
			if err := auRows.Scan(
				&ae.ID, &ae.Action, &ae.EntityType, &ae.EntityID,
				&ae.UserEmail, &ae.UserRole, &ae.SHA256Hash, &ae.CreatedAt,
			); err == nil {
				ws.AuditTrail = append(ws.AuditTrail, ae)
			}
		}
		auRows.Close()
	}

	return ws, nil
}

package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"homolog/internal/domain"
)

// Actions standardisées pour l'Audit Trail BPF / 21 CFR Part 11
const (
	ActionAuthLogin                 = "AUTH_LOGIN"
	ActionAuthLoginFailed           = "AUTH_LOGIN_FAILED"
	ActionAuthLogout                = "AUTH_LOGOUT"
	Action2FASetup                  = "2FA_SETUP"
	Action2FAVerify                 = "2FA_VERIFY"
	ActionDocView                   = "DOC_VIEW"
	ActionDocUpload                 = "DOC_UPLOAD"
	ActionDocSignDT                 = "DOC_SIGN_DT"
	ActionDocStatusChange           = "DOC_STATUS_CHANGE"
	ActionDossierCreate             = "DOSSIER_CREATE"
	ActionDossierLockDT             = "DOSSIER_LOCK_DT"
	ActionDossierExport             = "DOSSIER_EXPORT"
	ActionDossierItemAttach         = "DOSSIER_ITEM_ATTACH"
	ActionDossierItemDetach         = "DOSSIER_ITEM_DETACH"
	ActionDossierItemStatus         = "DOSSIER_ITEM_STATUS"
	ActionDossierPDTSign            = "DOSSIER_PDT_SIGN"
	ActionDossierStatus             = "DOSSIER_STATUS_CHANGE"
	ActionSysBackup                 = "SYS_BACKUP"
	ActionRoleChange                = "ROLE_CHANGE"
	ActionUserCreated               = "USER_CREATED"
	ActionDeficiencyLetterCreate    = "DEFICIENCY_LETTER_CREATE"
	ActionDeficiencyLetterAttachDoc = "DEFICIENCY_LETTER_ATTACH_DOCUMENT"
	ActionDeficiencyTaskUpdate      = "DEFICIENCY_TASK_UPDATE"
	ActionDeficiencyTaskSignDT      = "DEFICIENCY_TASK_SIGN_DT"
	ActionFeeSlipGenerated          = "FEE_SLIP_GENERATED"
	ActionFeeSlipStatusUpdate       = "FEE_SLIP_STATUS_UPDATE"
	ActionFeeScheduleUpdate         = "FEE_SCHEDULE_UPDATE"
	ActionPreSubmissionAudit        = "PRE_SUBMISSION_AUDIT"
	ActionPreSubmissionLock         = "PRE_SUBMISSION_LOCK"
	ActionManifestExport            = "ESERVICES_MANIFEST_EXPORT"
	ActionAppointmentCreate         = "APPOINTMENT_CREATE"
	ActionAppointmentStatus         = "APPOINTMENT_STATUS_UPDATE"
	ActionRegulatoryWatchCreate     = "REGULATORY_WATCH_CREATE"
	ActionRegulatoryWatchUpdate     = "REGULATORY_WATCH_UPDATE"
	ActionDMMDFCreate               = "DM_MDF_CREATE"
	ActionDMMDFSeal                 = "DM_MDF_SEAL"
	ActionLegacyPortfolioImported   = "LEGACY_PORTFOLIO_IMPORTED"
	ActionOnboardingPackDocAttached = "ONBOARDING_PACK_DOC_ATTACHED"
	ActionOnboardingGoLivePV        = "ONBOARDING_GOLIVE_PV_GENERATED"
	ActionDMMVIncidentCreate        = "DM_MV_INCIDENT_CREATE"
	ActionDMMVIncidentNotify        = "DM_MV_INCIDENT_NOTIFY"
	ActionDMComplaintCreate         = "DM_COMPLAINT_CREATE"
	ActionDMComplaintEscalate       = "DM_COMPLAINT_ESCALATE_MV"
	ActionDMCAPACreate              = "DM_CAPA_CREATE"
	ActionDMCAPAVerifyVOE           = "DM_CAPA_VERIFY_VOE"
	ActionDMCAPAClose               = "DM_CAPA_CLOSE"
	ActionExternalAccessGranted     = "EXTERNAL_ACCESS_GRANTED"
	ActionExternalAccessUpdated     = "EXTERNAL_ACCESS_UPDATED"
	ActionExternalAccessRevoked     = "EXTERNAL_ACCESS_REVOKED"
	ActionASMFRestrictedDeposited   = "ASMF_RESTRICTED_DEPOSITED"
	ActionASMFRestrictedDownloaded  = "ASMF_RESTRICTED_DOWNLOADED"
	ActionASMFBlackBoxBlocked       = "ASMF_BLACKBOX_ACCESS_BLOCKED"
	ActionASMFReceiptViewed         = "ASMF_RECEIPT_VIEWED"
	ActionQTACreated                = "QTA_CREATED"
	ActionQTAUpdated                = "QTA_UPDATED"
	ActionQTADeleted                = "QTA_DELETED"
	ActionContractExpiredBlocked    = "CONTRACT_EXPIRED_BLOCKED"
	ActionInspectionRoomOpened      = "INSPECTION_ROOM_OPENED"
	ActionInspectionRoomExtended    = "INSPECTION_ROOM_EXTENDED"
	ActionInspectionRoomRevoked     = "INSPECTION_ROOM_REVOKED"
	ActionInspectionRoomAccessed    = "INSPECTION_ROOM_ACCESSED"
	ActionInspectionPackExported    = "INSPECTION_PACK_EXPORTED"
	ActionRegPackagePreviewed       = "REG_PACKAGE_PREVIEWED"
	ActionRegPackageApplied         = "REG_PACKAGE_APPLIED"
	ActionRegPackageRejected        = "REG_PACKAGE_REJECTED"
)

// Entry représente les données à consigner dans l'Audit Trail
type Entry struct {
	OrganizationID uuid.UUID
	UserID         *uuid.UUID
	UserEmail      string
	UserRole       string
	Action         string
	EntityType     string
	EntityID       string
	Details        map[string]any
	IPAddress      string
	UserAgent      string
	Location       string
}

// Service gère l'enregistrement et la restitution de la piste d'audit ALCOA+
type Service struct {
	pool *pgxpool.Pool
}

// NewService instancie le service d'Audit Trail
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Log consigne une action de manière immuable avec chaînage cryptographique SHA-256 séquentiel (prev_hash)
func (s *Service) Log(ctx context.Context, entry *Entry) (*domain.AuditLog, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("impossible de démarrer la transaction Audit Trail: %w", err)
	}
	defer tx.Rollback(ctx)

	res, err := s.LogTx(ctx, tx, entry)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("impossible de valider la transaction Audit Trail: %w", err)
	}
	return res, nil
}

// LogTx écrit une entrée Audit Trail chaînée SHA-256 dans une transaction PostgreSQL existante (atomicité métier + audit GXP-03).
func (s *Service) LogTx(ctx context.Context, tx pgx.Tx, entry *Entry) (*domain.AuditLog, error) {
	now := time.Now().UTC()

	detailsJSON, err := json.Marshal(entry.Details)
	if err != nil {
		detailsJSON = []byte("{}")
	}

	if entry.Location == "" {
		entry.Location = ResolveLocation(entry.IPAddress, entry.UserAgent, entry.Details)
	}

	// Verrou consultatif transactionnel par organisation : garantit une chaîne SHA-256 linéaire sans bifurcation sous concurrence
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('audit_chain:' || $1))`, entry.OrganizationID.String()); err != nil {
		return nil, fmt.Errorf("impossible de verrouiller la chaîne Audit Trail: %w", err)
	}

	var prevHash string
	if err := tx.QueryRow(ctx, `
		SELECT sha256_hash FROM audit_logs
		WHERE organization_id = $1
		ORDER BY id DESC
		LIMIT 1
	`, entry.OrganizationID).Scan(&prevHash); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("impossible de lire le dernier hash Audit Trail: %w", err)
	}

	// Calcul de l'empreinte cryptographique SHA-256 chaînée (avec séparateurs explicites)
	userIDStr := ""
	if entry.UserID != nil {
		userIDStr = entry.UserID.String()
	}
	hasher := sha256.New()
	hasher.Write([]byte(prevHash))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(now.Format(time.RFC3339Nano)))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.OrganizationID.String()))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(userIDStr))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.UserEmail))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.UserRole))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.Action))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.EntityType))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.EntityID))
	hasher.Write([]byte("|"))
	hasher.Write(detailsJSON)
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.IPAddress))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entry.Location))
	sha256Hash := hex.EncodeToString(hasher.Sum(nil))

	query := `
		INSERT INTO audit_logs (
			organization_id, user_id, user_email, user_role, action, 
			entity_type, entity_id, details, ip_address, user_agent, 
			location, prev_hash, sha256_hash, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id
	`

	var id int64
	err = tx.QueryRow(ctx, query,
		entry.OrganizationID,
		entry.UserID,
		entry.UserEmail,
		entry.UserRole,
		entry.Action,
		entry.EntityType,
		entry.EntityID,
		detailsJSON,
		entry.IPAddress,
		entry.UserAgent,
		entry.Location,
		prevHash,
		sha256Hash,
		now,
	).Scan(&id)

	if err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans l'Audit Trail immuable: %w", err)
	}

	return &domain.AuditLog{
		ID:             id,
		OrganizationID: entry.OrganizationID,
		UserID:         entry.UserID,
		UserEmail:      entry.UserEmail,
		UserRole:       entry.UserRole,
		Action:         entry.Action,
		EntityType:     entry.EntityType,
		EntityID:       entry.EntityID,
		Details:        string(detailsJSON),
		IPAddress:      entry.IPAddress,
		UserAgent:      entry.UserAgent,
		Location:       entry.Location,
		SHA256Hash:     sha256Hash,
		CreatedAt:      now,
	}, nil
}

// ChainVerificationResult résume la vérification cryptographique de la chaîne SHA-256 de l'Audit Trail (21 CFR Part 11).
type ChainVerificationResult struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	Valid          bool      `json:"valid"`
	TotalEntries   int       `json:"total_entries"`
	VerifiedLinks  int       `json:"verified_links"`
	BrokenLinks    int       `json:"broken_links"`
	FirstBrokenID  int64     `json:"first_broken_id,omitempty"`
	LastHash       string    `json:"last_hash,omitempty"`
	VerifiedAt     time.Time `json:"verified_at"`
}

// VerifyChain contrôle l'intégrité du chaînage prev_hash -> sha256_hash sur toute la piste d'audit d'une organisation.
func (s *Service) VerifyChain(ctx context.Context, orgID uuid.UUID) (*ChainVerificationResult, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(prev_hash, ''), COALESCE(sha256_hash, '')
		FROM audit_logs
		WHERE organization_id = $1
		ORDER BY id ASC
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("lecture chaîne Audit Trail impossible: %w", err)
	}
	defer rows.Close()

	res := &ChainVerificationResult{
		OrganizationID: orgID,
		Valid:          true,
		VerifiedAt:     time.Now().UTC(),
	}
	var expectedPrev string
	for rows.Next() {
		var id int64
		var prevHash, curHash string
		if err := rows.Scan(&id, &prevHash, &curHash); err != nil {
			return nil, err
		}
		res.TotalEntries++
		if curHash == "" {
			res.Valid = false
			res.BrokenLinks++
			if res.FirstBrokenID == 0 {
				res.FirstBrokenID = id
			}
		} else if res.TotalEntries > 1 {
			if prevHash != expectedPrev {
				res.Valid = false
				res.BrokenLinks++
				if res.FirstBrokenID == 0 {
					res.FirstBrokenID = id
				}
			} else {
				res.VerifiedLinks++
			}
		}
		expectedPrev = curHash
		res.LastHash = curHash
	}
	return res, rows.Err()
}

// List récupère une page de l'Audit Trail avec tri chronologique inverse (pour inspections)
func (s *Service) List(ctx context.Context, orgID uuid.UUID, limit, offset int) ([]*domain.AuditLog, int64, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1", orgID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT 
			id, organization_id, user_id, user_email, user_role, action,
			entity_type, entity_id, details, ip_address, user_agent,
			COALESCE(location, ''), sha256_hash, created_at
		FROM audit_logs
		WHERE organization_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.pool.Query(ctx, query, orgID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var logs []*domain.AuditLog
	for rows.Next() {
		var l domain.AuditLog
		var rawDetails []byte

		if err := rows.Scan(
			&l.ID, &l.OrganizationID, &l.UserID, &l.UserEmail, &l.UserRole, &l.Action,
			&l.EntityType, &l.EntityID, &rawDetails, &l.IPAddress, &l.UserAgent,
			&l.Location, &l.SHA256Hash, &l.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		if l.Location == "" || l.Location == "🌍 Connexion Distante Sécurisée" {
			l.Location = ResolveLocation(l.IPAddress, l.UserAgent, nil)
		}
		l.Details = string(rawDetails)
		logs = append(logs, &l)
	}

	return logs, total, nil
}

// ListByEntityIDs récupère les entrées d'Audit Trail strictement circonscrites à une liste d'entités (ex: Salle d'Inspection ANPP)
func (s *Service) ListByEntityIDs(ctx context.Context, orgID uuid.UUID, entityIDs []string, limit, offset int) ([]*domain.AuditLog, int64, error) {
	if len(entityIDs) == 0 {
		return []*domain.AuditLog{}, 0, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1 AND entity_id = ANY($2)", orgID, entityIDs).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			id, organization_id, user_id, user_email, user_role, action,
			entity_type, entity_id, details, ip_address, user_agent,
			COALESCE(location, ''), sha256_hash, created_at
		FROM audit_logs
		WHERE organization_id = $1 AND entity_id = ANY($2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, orgID, entityIDs, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	logs := make([]*domain.AuditLog, 0)
	for rows.Next() {
		var l domain.AuditLog
		var rawDetails []byte
		if err := rows.Scan(
			&l.ID, &l.OrganizationID, &l.UserID, &l.UserEmail, &l.UserRole, &l.Action,
			&l.EntityType, &l.EntityID, &rawDetails, &l.IPAddress, &l.UserAgent,
			&l.Location, &l.SHA256Hash, &l.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		if l.Location == "" || l.Location == "🌍 Connexion Distante Sécurisée" {
			l.Location = ResolveLocation(l.IPAddress, l.UserAgent, nil)
		}
		l.Details = string(rawDetails)
		logs = append(logs, &l)
	}
	return logs, total, nil
}

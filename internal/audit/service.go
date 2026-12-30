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
	// DB-02 : résoudre la géolocalisation AVANT d'ouvrir la transaction SQL pour ne jamais bloquer le pool sur un appel HTTP externe
	if entry.Location == "" {
		entry.Location = ResolveLocation(entry.IPAddress, entry.UserAgent, entry.Details)
	}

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

// computeAuditEntryHash calcule l'empreinte SHA-256 canonique d'une entrée Audit Trail (21 CFR Part 11 / GXP-03).
func computeAuditEntryHash(prevHash string, createdAt time.Time, orgID uuid.UUID, userID *uuid.UUID, email, role, action, entityType, entityID string, detailsJSON []byte, ipAddress, location string) string {
	userIDStr := ""
	if userID != nil {
		userIDStr = userID.String()
	}
	hasher := sha256.New()
	hasher.Write([]byte(prevHash))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(createdAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(orgID.String()))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(userIDStr))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(email))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(role))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(action))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entityType))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(entityID))
	hasher.Write([]byte("|"))
	hasher.Write(detailsJSON)
	hasher.Write([]byte("|"))
	hasher.Write([]byte(ipAddress))
	hasher.Write([]byte("|"))
	hasher.Write([]byte(location))
	return hex.EncodeToString(hasher.Sum(nil))
}

// LogTx écrit une entrée Audit Trail chaînée SHA-256 dans une transaction PostgreSQL existante (atomicité métier + audit GXP-03).
func (s *Service) LogTx(ctx context.Context, tx pgx.Tx, entry *Entry) (*domain.AuditLog, error) {
	// Troncature à la microseconde pour alignement exact avec TIMESTAMPTZ PostgreSQL (recalcul SHA-256 déterministe dans VerifyChain)
	now := time.Now().UTC().Truncate(time.Microsecond)

	detailsJSON, err := json.Marshal(entry.Details)
	if err != nil || string(detailsJSON) == "null" {
		detailsJSON = []byte("{}")
	}

	// DB-02 : dans une transaction ouverte, ne pas bloquer sur un appel HTTP GeoIP externe non caché
	if entry.Location == "" {
		if cached, ok := geoIPCache.Load(entry.IPAddress); ok {
			entry.Location = cached.(string)
		} else {
			entry.Location = resolveLocationNonBlocking(entry.IPAddress, entry.UserAgent, entry.Details)
		}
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
	sha256Hash := computeAuditEntryHash(
		prevHash, now, entry.OrganizationID, entry.UserID,
		entry.UserEmail, entry.UserRole, entry.Action, entry.EntityType, entry.EntityID,
		detailsJSON, entry.IPAddress, entry.Location,
	)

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

// VerifyChain contrôle l'intégrité du chaînage prev_hash -> sha256_hash ET recalcule l'empreinte SHA-256 du contenu (21 CFR Part 11 / GXP-03).
func (s *Service) VerifyChain(ctx context.Context, orgID uuid.UUID) (*ChainVerificationResult, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(prev_hash, ''), COALESCE(sha256_hash, ''),
		       user_id, COALESCE(user_email, ''), COALESCE(user_role, ''),
		       COALESCE(action, ''), COALESCE(entity_type, ''), COALESCE(entity_id, ''),
		       COALESCE(details, '{}'::jsonb), COALESCE(ip_address, ''), COALESCE(location, ''), created_at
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
		var (
			id         int64
			prevHash   string
			curHash    string
			userID     *uuid.UUID
			email      string
			role       string
			action     string
			entityType string
			entityID   string
			rawDetails []byte
			ipAddress  string
			location   string
			createdAt  time.Time
		)
		if err := rows.Scan(
			&id, &prevHash, &curHash,
			&userID, &email, &role,
			&action, &entityType, &entityID,
			&rawDetails, &ipAddress, &location, &createdAt,
		); err != nil {
			return nil, err
		}
		res.TotalEntries++
		broken := false
		if curHash == "" {
			broken = true
		} else {
			if res.TotalEntries > 1 && prevHash != expectedPrev {
				broken = true
			}
			// Recalcul cryptographique SHA-256 du contenu (normalisation JSONB -> JSON canonique Go)
			canonicalDetails := rawDetails
			var parsedDetails any
			if json.Unmarshal(rawDetails, &parsedDetails) == nil {
				if canon, mErr := json.Marshal(parsedDetails); mErr == nil {
					canonicalDetails = canon
				}
			}
			recomputed := computeAuditEntryHash(
				prevHash, createdAt, orgID, userID,
				email, role, action, entityType, entityID,
				canonicalDetails, ipAddress, location,
			)
			if recomputed != curHash {
				// Tolérance pour les entrées legacy antérieures à la troncature microseconde (uniquement si rawDetails brut ne matche pas non plus)
				recomputedRaw := computeAuditEntryHash(
					prevHash, createdAt, orgID, userID,
					email, role, action, entityType, entityID,
					rawDetails, ipAddress, location,
				)
				if recomputedRaw != curHash {
					broken = true
				}
			}
		}
		if broken {
			res.Valid = false
			res.BrokenLinks++
			if res.FirstBrokenID == 0 {
				res.FirstBrokenID = id
			}
		} else if res.TotalEntries > 1 {
			res.VerifiedLinks++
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
		l.Details = string(rawDetails)
		logs = append(logs, &l)
	}
	rows.Close()

	// DB-02 : résolution GeoIP après fermeture du curseur SQL (jamais pendant rows.Next)
	for _, l := range logs {
		if l.Location == "" || l.Location == "🌍 Connexion Distante Sécurisée" {
			l.Location = ResolveLocation(l.IPAddress, l.UserAgent, nil)
		}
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
		l.Details = string(rawDetails)
		logs = append(logs, &l)
	}
	rows.Close()

	// DB-02 : résolution GeoIP après fermeture du curseur SQL
	for _, l := range logs {
		if l.Location == "" || l.Location == "🌍 Connexion Distante Sécurisée" {
			l.Location = ResolveLocation(l.IPAddress, l.UserAgent, nil)
		}
	}
	return logs, total, nil
}

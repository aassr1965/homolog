package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/domain"
)

// AdminHandler gère l'administration du laboratoire, des utilisateurs et du RBAC
type AdminHandler struct {
	pool           *pgxpool.Pool
	sessionManager *auth.SessionManager
	auditService   *audit.Service
	cfg            *config.Config
}

// NewAdminHandler instancie le handler d'administration
func NewAdminHandler(pool *pgxpool.Pool, sm *auth.SessionManager, auditService *audit.Service, cfg ...*config.Config) *AdminHandler {
	var c *config.Config
	if len(cfg) > 0 {
		c = cfg[0]
	}
	return &AdminHandler{
		pool:           pool,
		sessionManager: sm,
		auditService:   auditService,
		cfg:            c,
	}
}

// UserPermOverride représente une dérogation de droit unitaire sur un profil
type UserPermOverride struct {
	PermissionID string `json:"permission_id"`
	Granted      bool   `json:"granted"`
}

// UserListItem représente un utilisateur dans la console d'administration
type UserListItem struct {
	ID                 uuid.UUID           `json:"id"`
	Email              string              `json:"email"`
	FirstName          string              `json:"first_name"`
	LastName           string              `json:"last_name"`
	Role               string              `json:"role"`
	RoleNameFR         string              `json:"role_name_fr"`
	Permissions        []domain.Permission `json:"permissions"`
	PermissionsVersion int                 `json:"permissions_version"`
	TOTPEnabled        bool                `json:"totp_enabled"`
	IsActive           bool                `json:"is_active"`
	LastLoginAt        *time.Time          `json:"last_login_at,omitempty"`
	ContractExpiresAt  *time.Time          `json:"contract_expires_at,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
	Overrides          []UserPermOverride  `json:"overrides"`
}

// ListUsers liste les collaborateurs du laboratoire avec leurs rôles et permissions effectives
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	query := `
		SELECT 
			u.id, u.email, u.first_name, u.last_name, u.role,
			COALESCE(r.name_fr, u.role) as role_name_fr,
			COALESCE(u.permissions_version, 1),
			u.totp_enabled, u.is_active, u.last_login_at, u.contract_expires_at, u.created_at
		FROM users u
		LEFT JOIN roles r ON u.role = r.id
		WHERE u.organization_id = $1
		  AND ($2 = 'super_admin_editeur' OR u.role <> 'super_admin_editeur')
		ORDER BY u.created_at ASC
		LIMIT 500
	`

	rows, err := h.pool.Query(r.Context(), query, user.OrganizationID, user.Role)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors du chargement des utilisateurs")
		return
	}

	var users []UserListItem
	userIDs := make([]uuid.UUID, 0, 16)
	roleSet := make(map[string]struct{})
	for rows.Next() {
		var item UserListItem
		if err := rows.Scan(
			&item.ID, &item.Email, &item.FirstName, &item.LastName, &item.Role,
			&item.RoleNameFR, &item.PermissionsVersion, &item.TOTPEnabled,
			&item.IsActive, &item.LastLoginAt, &item.ContractExpiresAt, &item.CreatedAt,
		); err == nil {
			users = append(users, item)
			userIDs = append(userIDs, item.ID)
			roleSet[item.Role] = struct{}{}
		}
	}
	rows.Close()

	// Chargement par lots (élimination du N+1 — CONC-02)
	if len(users) > 0 {
		roleIDs := make([]string, 0, len(roleSet))
		for rid := range roleSet {
			roleIDs = append(roleIDs, rid)
		}
		rolePermsMap := make(map[string][]domain.Permission, len(roleIDs))
		if rpRows, err := h.pool.Query(r.Context(), `
			SELECT role_id, permission_id FROM role_permissions
			WHERE role_id = ANY($1)
			ORDER BY permission_id ASC
		`, roleIDs); err == nil {
			for rpRows.Next() {
				var rid string
				var p domain.Permission
				if rpRows.Scan(&rid, &p) == nil {
					rolePermsMap[rid] = append(rolePermsMap[rid], p)
				}
			}
			rpRows.Close()
		}

		overridesMap := make(map[uuid.UUID][]UserPermOverride, len(userIDs))
		if upRows, err := h.pool.Query(r.Context(), `
			SELECT user_id, permission_id, granted FROM user_permissions
			WHERE user_id = ANY($1)
			ORDER BY permission_id ASC
		`, userIDs); err == nil {
			for upRows.Next() {
				var uid uuid.UUID
				var o UserPermOverride
				if upRows.Scan(&uid, &o.PermissionID, &o.Granted) == nil {
					overridesMap[uid] = append(overridesMap[uid], o)
				}
			}
			upRows.Close()
		}

		activeInterimSet := make(map[uuid.UUID]bool)
		if intRows, err := h.pool.Query(r.Context(), `
			SELECT DISTINCT delegate_id FROM dt_delegations
			WHERE delegate_id = ANY($1)
			  AND is_active = TRUE
			  AND revoked_at IS NULL
			  AND NOW() BETWEEN start_date AND end_date
		`, userIDs); err == nil {
			for intRows.Next() {
				var did uuid.UUID
				if intRows.Scan(&did) == nil {
					activeInterimSet[did] = true
				}
			}
			intRows.Close()
		}

		for i := range users {
			u := &users[i]
			overrides := overridesMap[u.ID]
			if overrides == nil {
				overrides = []UserPermOverride{}
			}
			u.Overrides = overrides

			effSet := make(map[domain.Permission]bool)
			for _, p := range rolePermsMap[u.Role] {
				effSet[p] = true
			}
			for _, o := range overrides {
				if o.Granted {
					effSet[domain.Permission(o.PermissionID)] = true
				} else {
					delete(effSet, domain.Permission(o.PermissionID))
				}
			}
			if u.Role == "pharmacien_assistant" && activeInterimSet[u.ID] {
				effSet[domain.PermAuditView] = true
			}
			perms := make([]domain.Permission, 0, len(effSet))
			for p := range effSet {
				perms = append(perms, p)
			}
			u.Permissions = perms
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"users": users,
		"count": len(users),
	})
}

// ListRoles retourne la liste des rôles avec leur matrice de permissions par défaut
func (h *AdminHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	rolesQuery := `
		SELECT id, name_fr, COALESCE(name_ar, ''), COALESCE(description, ''), is_system, created_at
		FROM roles
		WHERE id <> 'super_admin_editeur'
		  AND ($1 <> 'admin_laboratoire' OR id <> 'admin_systeme_local')
		ORDER BY is_system DESC, id ASC
	`
	callerRole := ""
	if user != nil {
		callerRole = user.Role
	}
	rows, err := h.pool.Query(r.Context(), rolesQuery, callerRole)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur base de données rôles")
		return
	}

	var roles []domain.RoleInfo
	roleIDs := make([]string, 0, 12)
	for rows.Next() {
		var role domain.RoleInfo
		if err := rows.Scan(&role.ID, &role.NameFR, &role.NameAR, &role.Description, &role.IsSystem, &role.CreatedAt); err == nil {
			roles = append(roles, role)
			roleIDs = append(roleIDs, role.ID)
		}
	}
	rows.Close()

	if len(roles) > 0 {
		rolePermsMap := make(map[string][]domain.Permission, len(roleIDs))
		if rpRows, err := h.pool.Query(r.Context(), `
			SELECT role_id, permission_id FROM role_permissions
			WHERE role_id = ANY($1)
			ORDER BY permission_id ASC
		`, roleIDs); err == nil {
			for rpRows.Next() {
				var rid string
				var p domain.Permission
				if rpRows.Scan(&rid, &p) == nil {
					rolePermsMap[rid] = append(rolePermsMap[rid], p)
				}
			}
			rpRows.Close()
		}
		for i := range roles {
			perms := rolePermsMap[roles[i].ID]
			if perms == nil {
				perms = []domain.Permission{}
			}
			roles[i].Permissions = perms
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"roles": roles,
		"count": len(roles),
	})
}

// ListPermissions retourne le catalogue des 14 permissions unitaires
func (h *AdminHandler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	query := `SELECT id, name_fr, COALESCE(description, ''), category, created_at FROM permissions ORDER BY category ASC, id ASC`
	rows, err := h.pool.Query(r.Context(), query)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur base de données permissions")
		return
	}
	defer rows.Close()

	var perms []domain.PermissionInfo
	for rows.Next() {
		var p domain.PermissionInfo
		if err := rows.Scan(&p.ID, &p.NameFR, &p.Description, &p.Category, &p.CreatedAt); err == nil {
			perms = append(perms, p)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"permissions": perms,
		"count":       len(perms),
	})
}

// UpdateUserRole modifie le rôle d'un collaborateur et incrémente le versioning de permissions
func (h *AdminHandler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	targetUserIDStr := chi.URLParam(r, "id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Role = strings.TrimSpace(req.Role)
	if req.Role == "" {
		writeJSONError(w, http.StatusBadRequest, "Le rôle est obligatoire")
		return
	}

	// Vérifier l'existence du rôle
	var roleExists bool
	_ = h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM roles WHERE id = $1)`, req.Role).Scan(&roleExists)
	if !roleExists {
		writeJSONError(w, http.StatusBadRequest, "Rôle non reconnu dans le système")
		return
	}

	// Garde-fou 1 : Anti-Auto-Promotion (Self-Role Modification)
	if user.UserID == targetUserID {
		writeJSONError(w, http.StatusForbidden, "Garde-fou BPF / 21 CFR Part 11 : L'auto-modification de son propre rôle est strictement interdite.")
		return
	}

	// Garde-fou 2 : Ségrégation des Tâches (SoD) — exception bootstrap si aucun DT actif dans l'unité
	if ok, msg := h.canAdminLabAssignRole(r.Context(), user.Role, req.Role, user.OrganizationID); !ok {
		writeJSONError(w, http.StatusForbidden, msg)
		return
	}

	// Garde-fou 3 (SEC-04) : vérifier que l'acteur est habilité à modifier le rôle actuel de la cible
	var currentTargetRole string
	if err := h.pool.QueryRow(r.Context(), `SELECT role FROM users WHERE id = $1 AND organization_id = $2`, targetUserID, user.OrganizationID).Scan(&currentTargetRole); err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}
	if ok, msg := canManageTargetUserRole(user.Role, currentTargetRole); !ok {
		writeJSONError(w, http.StatusForbidden, msg)
		return
	}

	// Mise à jour et incrémentation de permissions_version pour invalidation immédiate du cache
	updateQuery := `
		UPDATE users 
		SET role = $1, permissions_version = permissions_version + 1, updated_at = NOW() 
		WHERE id = $2 AND organization_id = $3
		RETURNING email
	`
	var targetEmail string
	err = h.pool.QueryRow(r.Context(), updateQuery, req.Role, targetUserID, user.OrganizationID).Scan(&targetEmail)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Impossible de modifier le rôle")
		return
	}

	// Audit trail
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "USER_ROLE_UPDATED",
			EntityType:     "USER",
			EntityID:       targetUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"target_email": targetEmail,
				"new_role":     req.Role,
				"updated_by":   user.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"message": "Rôle utilisateur mis à jour avec succès",
		"user_id": targetUserID,
		"role":    req.Role,
	})
}

// DevSwitchRole permet de basculer instantanément de profil en mode développement ou preview protégée sans mot de passe.
// Strictement verrouillé et interdit en environnement de production sans sas confidentiel (CodeRabbit PR #5 review).
func (h *AdminHandler) DevSwitchRole(w http.ResponseWriter, r *http.Request) {
	// Guard défense en profondeur : vérification de l'activation du Dev Switcher
	devEnabled := false
	if h.cfg != nil {
		devEnabled = h.cfg.DevSwitcherEnabled()
	} else {
		devEnabled = config.Load().DevSwitcherEnabled()
	}
	if !devEnabled {
		writeJSONError(w, http.StatusNotFound, "Endpoint désactivé en environnement de production")
		return
	}

	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	targetEmail := strings.ToLower(strings.TrimSpace(req.Email))
	if targetEmail == "" {
		writeJSONError(w, http.StatusBadRequest, "L'adresse email est obligatoire")
		return
	}

	// Trouver l'utilisateur
	var (
		userID      uuid.UUID
		orgID       uuid.UUID
		firstName   string
		lastName    string
		role        string
		totpEnabled bool
		orgSlug     string
		orgName     string
	)

	query := `
		SELECT u.id, u.organization_id, u.first_name, u.last_name, u.role, u.totp_enabled, o.slug, o.legal_name
		FROM users u
		JOIN organizations o ON u.organization_id = o.id
		WHERE u.email = $1 AND u.is_active = TRUE
	`
	err := h.pool.QueryRow(r.Context(), query, targetEmail).Scan(
		&userID, &orgID, &firstName, &lastName, &role, &totpEnabled, &orgSlug, &orgName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable pour la bascule de test")
		return
	}

	// Créer une nouvelle session active
	token, err := h.sessionManager.CreateSession(r.Context(), userID, getClientIP(r), r.UserAgent())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Impossible de créer la session de test")
		return
	}

	now := time.Now().UTC()
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  now.Add(8 * time.Hour),
		MaxAge:   8 * 3600,
		HttpOnly: true,
		Secure:   DetermineCookieSecure(r, h.cfg),
		SameSite: http.SameSiteStrictMode,
	})

	sessionUser, _ := h.sessionManager.ValidateSession(r.Context(), token)
	var perms []string
	var permVersion int = 1
	if sessionUser != nil {
		perms = sessionUser.Permissions
		permVersion = sessionUser.PermissionsVersion
	}

	// Audit trail
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: orgID,
			UserID:         &userID,
			UserEmail:      targetEmail,
			UserRole:       role,
			Action:         "DEV_ROLE_SWITCH",
			EntityType:     "SESSION",
			EntityID:       userID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"switched_to_email": targetEmail,
				"switched_to_role":  role,
				"mode":              "development_role_switcher",
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"message": "Bascule de profil effectuée avec succès (Environnement Dev)",
		"user": map[string]any{
			"id":                    userID,
			"email":                 targetEmail,
			"first_name":            firstName,
			"last_name":             lastName,
			"role":                  role,
			"permissions":           perms,
			"permissions_version":   permVersion,
			"is_technical_director": role == string(domain.RoleDirecteurTechnique),
			"has_2fa":               totpEnabled,
		},
		"organization": map[string]any{
			"id":   orgID,
			"slug": orgSlug,
			"name": orgName,
		},
	})
}

// getUserPermissions charge les permissions d'un utilisateur
func (h *AdminHandler) getUserPermissions(ctx context.Context, userID uuid.UUID, role string) []domain.Permission {
	query := `
		SELECT permission_id FROM role_permissions WHERE role_id = $1
		UNION
		SELECT permission_id FROM user_permissions WHERE user_id = $2 AND granted = TRUE
		EXCEPT
		SELECT permission_id FROM user_permissions WHERE user_id = $2 AND granted = FALSE
	`
	rows, err := h.pool.Query(ctx, query, role, userID)
	if err != nil {
		return []domain.Permission{}
	}
	defer rows.Close()

	var perms []domain.Permission
	for rows.Next() {
		var p domain.Permission
		if err := rows.Scan(&p); err == nil {
			perms = append(perms, p)
		}
	}
	if perms == nil {
		perms = []domain.Permission{}
	}
	if role == "pharmacien_assistant" {
		var hasActiveInterim bool
		if err := h.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM dt_delegations
				WHERE delegate_id = $1
				  AND is_active = TRUE
				  AND revoked_at IS NULL
				  AND NOW() BETWEEN start_date AND end_date
			)
		`, userID).Scan(&hasActiveInterim); err == nil && hasActiveInterim {
			alreadyHas := false
			for _, p := range perms {
				if p == domain.PermAuditView {
					alreadyHas = true
					break
				}
			}
			if !alreadyHas {
				perms = append(perms, domain.PermAuditView)
			}
		}
	}
	return perms
}

// getUserOverrides charge les dérogations accordées ou révoquées pour un collaborateur
func (h *AdminHandler) getUserOverrides(ctx context.Context, userID uuid.UUID) []UserPermOverride {
	query := `SELECT permission_id, granted FROM user_permissions WHERE user_id = $1 ORDER BY permission_id ASC`
	rows, err := h.pool.Query(ctx, query, userID)
	if err != nil {
		return []UserPermOverride{}
	}
	defer rows.Close()

	var overrides []UserPermOverride
	for rows.Next() {
		var o UserPermOverride
		if err := rows.Scan(&o.PermissionID, &o.Granted); err == nil {
			overrides = append(overrides, o)
		}
	}
	if overrides == nil {
		overrides = []UserPermOverride{}
	}
	return overrides
}

// CreateUserRequest représente la charge utile pour créer un collaborateur
type CreateUserRequest struct {
	Email             string     `json:"email"`
	FirstName         string     `json:"first_name"`
	LastName          string     `json:"last_name"`
	Role              string     `json:"role"`
	Password          string     `json:"password"`
	ContractExpiresAt *time.Time `json:"contract_expires_at,omitempty"`
}

// canAdminLabAssignRole vérifie les garde-fous anti-escalade et SoD.
func (h *AdminHandler) canAdminLabAssignRole(ctx context.Context, actorRole, targetRole string, orgID uuid.UUID) (bool, string) {
	// Personne d'autre que le Super-Admin Éditeur ne peut jamais attribuer le rôle super_admin_editeur.
	if targetRole == string(domain.RoleSuperAdminEditeur) && actorRole != string(domain.RoleSuperAdminEditeur) {
		return false, "Garde-fou Sécurité : Seul le Super-Admin Éditeur peut attribuer le rôle super_admin_editeur."
	}
	if actorRole != string(domain.RoleAdminLaboratoire) {
		return true, ""
	}
	if targetRole == "super_admin_editeur" || targetRole == "admin_systeme_local" {
		return false, "Garde-fou SoD (BPF) : L'Administrateur Laboratoire ne peut pas nommer de compte d'Administration Système ou Éditeur."
	}
	if targetRole == string(domain.RoleDirecteurTechnique) {
		var dtCount int
		err := h.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM users
			WHERE organization_id = $1 AND role = 'directeur_technique' AND is_active = TRUE
		`, orgID).Scan(&dtCount)
		if err != nil || dtCount > 0 {
			return false, "Garde-fou SoD (BPF) : Un Pharmacien Directeur Technique (1.A.7) actif existe déjà dans cette unité ; l'Administrateur Laboratoire ne peut plus en nommer un autre."
		}
	}
	return true, ""
}

// canManageTargetUserRole protège les comptes privilégiés (super_admin_editeur, admin_systeme_local, PDT 1.A.7) contre toute prise de contrôle ou rétrogradation (SEC-04 / SoD).
func canManageTargetUserRole(actorRole, targetRole string) (bool, string) {
	if targetRole == string(domain.RoleSuperAdminEditeur) && actorRole != string(domain.RoleSuperAdminEditeur) {
		return false, "Garde-fou Sécurité (SEC-04) : seul le Super-Admin Éditeur peut administrer un compte super_admin_editeur."
	}
	if targetRole == string(domain.RoleAdminSystemeLocal) && actorRole != string(domain.RoleSuperAdminEditeur) && actorRole != string(domain.RoleAdminSystemeLocal) {
		return false, "Garde-fou Sécurité / Zero-Trust (SEC-04) : seul un Administrateur Système ou Super-Admin peut administrer un compte admin_systeme_local."
	}
	if targetRole == string(domain.RoleDirecteurTechnique) && actorRole == string(domain.RoleAdminLaboratoire) {
		return false, "Garde-fou SoD / 21 CFR Part 11 (SEC-04) : l'Administrateur Laboratoire ne peut pas modifier le rôle ni réinitialiser les identifiants/2FA du Pharmacien Directeur Technique (1.A.7)."
	}
	return true, ""
}

// CreateUser crée un nouveau collaborateur au sein de l'organisation
func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.Role = strings.TrimSpace(req.Role)

	if req.Email == "" || !strings.Contains(req.Email, "@") || !strings.Contains(req.Email, ".") {
		writeJSONError(w, http.StatusBadRequest, "Adresse email invalide")
		return
	}
	if req.FirstName == "" || req.LastName == "" {
		writeJSONError(w, http.StatusBadRequest, "Le prénom et le nom sont obligatoires")
		return
	}
	if req.Role == "" {
		writeJSONError(w, http.StatusBadRequest, "Le rôle BPF est obligatoire")
		return
	}

	// Vérification de l'existence du rôle
	var roleExists bool
	_ = h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM roles WHERE id = $1)`, req.Role).Scan(&roleExists)
	if !roleExists {
		writeJSONError(w, http.StatusBadRequest, "Rôle non reconnu dans le système")
		return
	}

	// Garde-fou SoD : L'Administrateur Laboratoire peut nommer le 1er DT si aucun DT actif n'existe encore dans l'unité
	if ok, msg := h.canAdminLabAssignRole(r.Context(), admin.Role, req.Role, admin.OrganizationID); !ok {
		writeJSONError(w, http.StatusForbidden, msg)
		return
	}

	// Consultant externe : date de fin de contrat obligatoire et dans le futur (PSSI / Annexe 11 BPF)
	if req.Role == string(domain.RoleConsultantExterne) {
		if req.ContractExpiresAt == nil || req.ContractExpiresAt.Before(time.Now()) {
			writeJSONError(w, http.StatusBadRequest, "Pour un consultant externe, une date d'expiration de contrat future est obligatoire (PSSI / Annexe 11 BPF)")
			return
		}
	}

	// Validation de la politique de mot de passe BPF / 21 CFR Part 11
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Mot de passe non conforme : %v", err))
		return
	}

	// Unicité de l'email au sein de l'organisation
	var emailTaken bool
	_ = h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE organization_id = $1 AND email = $2)`, admin.OrganizationID, req.Email).Scan(&emailTaken)
	if emailTaken {
		writeJSONError(w, http.StatusConflict, "Un collaborateur avec cette adresse email existe déjà dans le laboratoire")
		return
	}

	// Hachage Argon2id
	hashedPassword, err := auth.HashPassword(req.Password, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors du hachage de sécurité du mot de passe")
		return
	}

	var newUserID uuid.UUID
	var createdAt time.Time
	insertQuery := `
		INSERT INTO users (
			organization_id, email, password_hash, first_name, last_name, role,
			contract_expires_at, is_active, permissions_version, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, 1, NOW(), NOW())
		RETURNING id, created_at
	`
	err = h.pool.QueryRow(r.Context(), insertQuery,
		admin.OrganizationID, req.Email, hashedPassword, req.FirstName, req.LastName, req.Role, req.ContractExpiresAt,
	).Scan(&newUserID, &createdAt)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur base de données lors de la création de l'utilisateur")
		return
	}

	// Audit trail ALCOA+
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         "USER_CREATED",
			EntityType:     "USER",
			EntityID:       newUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"created_email": req.Email,
				"created_name":  req.FirstName + " " + req.LastName,
				"role":          req.Role,
				"has_contract":  req.ContractExpiresAt != nil,
				"created_by":    admin.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":     "ok",
		"message":    "Collaborateur créé avec succès",
		"user_id":    newUserID,
		"email":      req.Email,
		"first_name": req.FirstName,
		"last_name":  req.LastName,
		"role":       req.Role,
		"is_active":  true,
		"created_at": createdAt,
	})
}

// UpdateUserStatusRequest représente la charge utile pour modifier le statut d'un collaborateur
type UpdateUserStatusRequest struct {
	IsActive bool   `json:"is_active"`
	Reason   string `json:"reason"`
}

// UpdateUserStatus active ou suspend un compte utilisateur sans suppression physique
func (h *AdminHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	targetUserIDStr := chi.URLParam(r, "id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	var req UpdateUserStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) < 3 {
		writeJSONError(w, http.StatusBadRequest, "Un motif de modification de statut est requis (BPF / 21 CFR Part 11, min 3 caractères)")
		return
	}

	// Auto-désactivation interdite
	if targetUserID == admin.UserID && !req.IsActive {
		writeJSONError(w, http.StatusBadRequest, "Auto-désactivation interdite : vous ne pouvez pas suspendre votre propre compte d'administrateur")
		return
	}

	updateQuery := `
		UPDATE users 
		SET is_active = $1, permissions_version = permissions_version + 1, updated_at = NOW() 
		WHERE id = $2 AND organization_id = $3
		RETURNING email, role
	`
	var targetEmail, targetRole string
	err = h.pool.QueryRow(r.Context(), updateQuery, req.IsActive, targetUserID, admin.OrganizationID).Scan(&targetEmail, &targetRole)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable dans votre laboratoire")
		return
	}

	// Si désactivation : révocation immédiate de toutes les sessions actives (21 CFR Part 11)
	if !req.IsActive && h.sessionManager != nil {
		_ = h.sessionManager.RevokeAllUserSessions(r.Context(), targetUserID)
	}

	// Audit trail ALCOA+
	if h.auditService != nil {
		action := "USER_ACTIVATED"
		if !req.IsActive {
			action = "USER_DEACTIVATED"
		}
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         action,
			EntityType:     "USER",
			EntityID:       targetUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"target_email": targetEmail,
				"target_role":  targetRole,
				"is_active":    req.IsActive,
				"reason":       req.Reason,
				"updated_by":   admin.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"message":   fmt.Sprintf("Statut utilisateur mis à jour : is_active=%v", req.IsActive),
		"user_id":   targetUserID,
		"is_active": req.IsActive,
	})
}

// ResetPasswordRequest représente la charge utile pour réinitialiser un mot de passe
type ResetPasswordRequest struct {
	NewPassword string `json:"new_password"`
	Reason      string `json:"reason"`
}

// ResetUserPassword réinitialise le mot de passe d'un utilisateur par l'administrateur
func (h *AdminHandler) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	targetUserIDStr := chi.URLParam(r, "id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) < 3 {
		writeJSONError(w, http.StatusBadRequest, "Un motif de réinitialisation est requis (BPF / 21 CFR Part 11)")
		return
	}

	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Nouveau mot de passe non conforme : %v", err))
		return
	}

	// Garde-fou SEC-04 : interdire à admin_laboratoire de réinitialiser le mot de passe du PDT, admin_systeme_local ou super_admin_editeur
	var currentTargetRole string
	if err := h.pool.QueryRow(r.Context(), `SELECT role FROM users WHERE id = $1 AND organization_id = $2`, targetUserID, admin.OrganizationID).Scan(&currentTargetRole); err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}
	if ok, msg := canManageTargetUserRole(admin.Role, currentTargetRole); !ok {
		writeJSONError(w, http.StatusForbidden, msg)
		return
	}

	hashedPassword, err := auth.HashPassword(req.NewPassword, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors du hachage du mot de passe")
		return
	}

	updateQuery := `
		UPDATE users 
		SET password_hash = $1, failed_login_attempts = 0, locked_until = NULL, permissions_version = permissions_version + 1, updated_at = NOW() 
		WHERE id = $2 AND organization_id = $3
		RETURNING email
	`
	var targetEmail string
	err = h.pool.QueryRow(r.Context(), updateQuery, hashedPassword, targetUserID, admin.OrganizationID).Scan(&targetEmail)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}

	// Révocation de toutes les sessions actives pour forcer la reconnexion avec le nouveau mot de passe
	if h.sessionManager != nil {
		_ = h.sessionManager.RevokeAllUserSessions(r.Context(), targetUserID)
	}

	// Audit trail ALCOA+
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         "USER_PASSWORD_RESET",
			EntityType:     "USER",
			EntityID:       targetUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"target_email": targetEmail,
				"reason":       req.Reason,
				"reset_by":     admin.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"message": "Mot de passe réinitialisé avec succès",
		"user_id": targetUserID,
	})
}

// ResetTOTPRequest représente la charge utile pour réinitialiser le 2FA
type ResetTOTPRequest struct {
	Reason string `json:"reason"`
}

// ResetUserTOTP réinitialise l'authentification à deux facteurs en cas de perte de terminal
func (h *AdminHandler) ResetUserTOTP(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	targetUserIDStr := chi.URLParam(r, "id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	var req ResetTOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) < 3 {
		writeJSONError(w, http.StatusBadRequest, "Un motif de réinitialisation 2FA est requis")
		return
	}

	// Garde-fou SEC-04 : interdire à admin_laboratoire de réinitialiser le 2FA du PDT, admin_systeme_local ou super_admin_editeur
	var currentTargetRole string
	if err := h.pool.QueryRow(r.Context(), `SELECT role FROM users WHERE id = $1 AND organization_id = $2`, targetUserID, admin.OrganizationID).Scan(&currentTargetRole); err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}
	if ok, msg := canManageTargetUserRole(admin.Role, currentTargetRole); !ok {
		writeJSONError(w, http.StatusForbidden, msg)
		return
	}

	updateQuery := `
		UPDATE users 
		SET totp_enabled = FALSE, totp_secret = NULL, recovery_codes = NULL, permissions_version = permissions_version + 1, updated_at = NOW() 
		WHERE id = $1 AND organization_id = $2
		RETURNING email
	`
	var targetEmail string
	err = h.pool.QueryRow(r.Context(), updateQuery, targetUserID, admin.OrganizationID).Scan(&targetEmail)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}

	// Audit trail ALCOA+
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         "USER_TOTP_RESET",
			EntityType:     "USER",
			EntityID:       targetUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"target_email": targetEmail,
				"reason":       req.Reason,
				"reset_by":     admin.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"message": "Double facteur (2FA / TOTP) réinitialisé avec succès",
		"user_id": targetUserID,
	})
}

// OverridePermissionItem représente une dérogation de droit unitaire
type OverridePermissionItem struct {
	PermissionID string `json:"permission_id"`
	Granted      *bool  `json:"granted"` // true: accordé, false: révoqué, nil: suppression dérogation
}

// UpdateUserPermissionsRequest représente la charge utile pour modifier les surcharges de permissions
type UpdateUserPermissionsRequest struct {
	Overrides []OverridePermissionItem `json:"overrides"`
	Reason    string                   `json:"reason"`
}

// UpdateUserPermissions configure les surcharges de permissions unitaires pour un collaborateur
func (h *AdminHandler) UpdateUserPermissions(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Non authentifié")
		return
	}

	targetUserIDStr := chi.URLParam(r, "id")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	var req UpdateUserPermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) < 3 {
		writeJSONError(w, http.StatusBadRequest, "Un motif de dérogation de droits est requis (BPF / 21 CFR Part 11)")
		return
	}

	// Vérifier l'existence de l'utilisateur dans l'organisation
	var targetEmail, targetRole string
	err = h.pool.QueryRow(r.Context(), `SELECT email, role FROM users WHERE id = $1 AND organization_id = $2`, targetUserID, admin.OrganizationID).Scan(&targetEmail, &targetRole)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Utilisateur introuvable dans votre laboratoire")
		return
	}

	// Garde-fou 1 : Anti-Auto-Élévation de Privilèges (Self-Privilege Escalation / 21 CFR Part 11)
	if admin.UserID == targetUserID {
		writeJSONError(w, http.StatusForbidden, "Garde-fou BPF / 21 CFR Part 11 : L'auto-attribution ou modification de ses propres dérogations de droits est strictement interdite.")
		return
	}

	// Garde-fou 2 : Incompatibilité absolue de fonctions (SoD) pour le rôle admin_laboratoire
	prohibitedForAdminLab := map[string]string{
		"DOSSIER_VIEW":     "L'accès au contenu des dossiers techniques CTD et DM relève du secret industriel et pharmaceutique",
		"DOSSIER_CREATE":   "La création de dossiers d'enregistrement relève exclusivement des Affaires Réglementaires",
		"DOC_READ":         "La consultation des pièces confidentielles de la GED relève des BPF et du secret de fabrication",
		"DOC_DRAFT_MAKER":  "L'élaboration de documents opposables relève des rédacteurs techniques habilités",
		"DOC_CHECK_REVIEW": "La revue critique relève du Contrôle/Assurance Qualité",
		"DOC_APPROVE_PDT":  "Le visa légal relève du monopole exclusif du Pharmacien Directeur Technique titulaire (1.A.7)",
		"SYS_MAINT":        "La maintenance serveur relève exclusivement de l'administrateur infrastructure IT",
	}

	// Garde-fou 2bis : Un acteur non Super-Admin ne peut jamais modifier les permissions d'un Super-Admin,
	// et un Admin Laboratoire ne peut accorder SYS_MAINT ou DOC_APPROVE_PDT à aucun compte tiers (anti-escalade SoD).
	if targetRole == string(domain.RoleSuperAdminEditeur) && admin.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "Accès refusé : impossible de modifier les permissions d'un compte Super-Admin Éditeur.")
		return
	}
	if admin.Role == string(domain.RoleAdminLaboratoire) {
		for _, item := range req.Overrides {
			if item.Granted != nil && *item.Granted && (item.PermissionID == "SYS_MAINT" || item.PermissionID == "DOC_APPROVE_PDT") {
				writeJSONError(w, http.StatusForbidden, fmt.Sprintf("Garde-fou SoD (BPF) : L'Administrateur Laboratoire ne peut pas accorder la permission privilégiée '%s' à un tiers.", item.PermissionID))
				return
			}
		}
	}

	if targetRole == "admin_laboratoire" {
		for _, item := range req.Overrides {
			if item.Granted != nil && *item.Granted {
				if motive, prohibited := prohibitedForAdminLab[item.PermissionID]; prohibited {
					writeJSONError(w, http.StatusForbidden, fmt.Sprintf("Garde-fou SoD (BPF) : Le rôle Administrateur Laboratoire ne peut en aucun cas se voir attribuer la permission '%s'. %s.", item.PermissionID, motive))
					return
				}
			}
		}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur début de transaction")
		return
	}
	defer tx.Rollback(r.Context())

	for _, item := range req.Overrides {
		item.PermissionID = strings.TrimSpace(item.PermissionID)
		if item.PermissionID == "" {
			continue
		}

		if item.Granted == nil {
			// Suppression de la surcharge (retour au droit par défaut du rôle)
			_, err = tx.Exec(r.Context(), `DELETE FROM user_permissions WHERE user_id = $1 AND permission_id = $2`, targetUserID, item.PermissionID)
		} else {
			// Insertion ou mise à jour de la dérogation
			upsertQuery := `
				INSERT INTO user_permissions (user_id, permission_id, granted, assigned_by, created_at)
				VALUES ($1, $2, $3, $4, NOW())
				ON CONFLICT (user_id, permission_id) 
				DO UPDATE SET granted = EXCLUDED.granted, assigned_by = EXCLUDED.assigned_by, created_at = NOW()
			`
			_, err = tx.Exec(r.Context(), upsertQuery, targetUserID, item.PermissionID, *item.Granted, admin.UserID)
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur lors de l'enregistrement de la permission %s", item.PermissionID))
			return
		}
	}

	// Bump version pour invalidation immédiate
	_, err = tx.Exec(r.Context(), `UPDATE users SET permissions_version = permissions_version + 1, updated_at = NOW() WHERE id = $1`, targetUserID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour version permissions")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation de la transaction")
		return
	}

	// Audit trail ALCOA+
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         "USER_PERMISSIONS_OVERRIDDEN",
			EntityType:     "USER",
			EntityID:       targetUserID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"target_email": targetEmail,
				"reason":       req.Reason,
				"overrides":    req.Overrides,
				"updated_by":   admin.Email,
			},
		})
	}

	effectivePerms := h.getUserPermissions(r.Context(), targetUserID, targetRole)
	overrides := h.getUserOverrides(r.Context(), targetUserID)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"message":     "Permissions personnalisées enregistrées avec succès",
		"user_id":     targetUserID,
		"permissions": effectivePerms,
		"overrides":   overrides,
	})
}

// DisallowDeleteUser rejette formellement toute tentative de suppression physique (Hard Delete)
func (h *AdminHandler) DisallowDeleteUser(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusMethodNotAllowed, "Suppression physique interdite par la réglementation 21 CFR Part 11 et les BPF algériennes. Veuillez utiliser la désactivation / suspension de compte.")
}

// OrganizationSettingsResponse représente les paramètres globaux de l'organisation
type OrganizationSettingsResponse struct {
	ID                 uuid.UUID `json:"id"`
	Slug               string    `json:"slug"`
	LegalName          string    `json:"legal_name"`
	MIPHLicenseNumber  string    `json:"miph_license_number"`
	WorkingDaysPerWeek int       `json:"working_days_per_week"`
}

// UpdateOrganizationSettingsRequest payload de mise à jour des paramètres de l'organisation
type UpdateOrganizationSettingsRequest struct {
	WorkingDaysPerWeek int `json:"working_days_per_week"`
}

// GetOrganizationSettings retourne les paramètres généraux et réglementaires de l'organisation
func (h *AdminHandler) GetOrganizationSettings(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	query := `
		SELECT id, slug, legal_name, miph_license_number, COALESCE(working_days_per_week, 5)
		FROM organizations
		WHERE id = $1
	`
	var resp OrganizationSettingsResponse
	err := h.pool.QueryRow(r.Context(), query, admin.OrganizationID).Scan(
		&resp.ID, &resp.Slug, &resp.LegalName, &resp.MIPHLicenseNumber, &resp.WorkingDaysPerWeek,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec chargement des paramètres de l'organisation")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// UpdateOrganizationSettings met à jour les paramètres de l'organisation (ex: base de calcul des jours ouvrables)
func (h *AdminHandler) UpdateOrganizationSettings(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	if admin == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	var req UpdateOrganizationSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}

	if req.WorkingDaysPerWeek != 5 && req.WorkingDaysPerWeek != 6 {
		req.WorkingDaysPerWeek = 5
	}

	query := `
		UPDATE organizations
		SET working_days_per_week = $2, updated_at = NOW()
		WHERE id = $1
	`
	_, err := h.pool.Exec(r.Context(), query, admin.OrganizationID, req.WorkingDaysPerWeek)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec enregistrement des paramètres de l'organisation")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: admin.OrganizationID,
			UserID:         &admin.UserID,
			UserEmail:      admin.Email,
			UserRole:       admin.Role,
			Action:         "ORGANIZATION_SETTINGS_UPDATED",
			EntityType:     "ORGANIZATION",
			EntityID:       admin.OrganizationID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"working_days_per_week": req.WorkingDaysPerWeek,
				"updated_by":            admin.Email,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":                "ok",
		"message":               "Paramètres de l'organisation mis à jour avec succès",
		"working_days_per_week": req.WorkingDaysPerWeek,
	})
}

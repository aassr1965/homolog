package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/config"
)

// DemoPass représente un Pass Démo nominatif pour un laboratoire prospect (Jalon 2.15).
type DemoPass struct {
	ID                    uuid.UUID  `json:"id"`
	ProspectName          string     `json:"prospect_name"`
	ContactEmail          string     `json:"contact_email"`
	PasscodeHint          string     `json:"passcode_hint"`
	ExpiresAt             time.Time  `json:"expires_at"`
	Status                string     `json:"status"` // active | revoked | expired
	AllowWrites           bool       `json:"allow_writes"`
	VisitCount            int        `json:"visit_count"`
	LastIP                string     `json:"last_ip"`
	LastSeenAt            *time.Time `json:"last_seen_at,omitempty"`
	BlockedExportAttempts int        `json:"blocked_export_attempts"`
	Notes                 string     `json:"notes"`
	CreatedAt             time.Time  `json:"created_at"`
	RevokedAt             *time.Time `json:"revoked_at,omitempty"`
}

// DemoContext résume l'état de protection démo pour une requête HTTP entrante.
type DemoContext struct {
	Active       bool       `json:"demo_mode"`
	PassID       *uuid.UUID `json:"pass_id,omitempty"`
	ProspectName string     `json:"prospect_name"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	AllowWrites  bool       `json:"allow_writes"`
	Expired      bool       `json:"expired"`
	Revoked      bool       `json:"revoked"`
	ClientIP     string     `json:"client_ip"`
	ServerTime   string     `json:"server_time_utc1"`
}

// DemoHandler gère le Mode Démo Prospect Sécurisée (Jalon 2.15) et les Pass Démo Multi-Prospects.
type DemoHandler struct {
	pool *pgxpool.Pool
	cfg  *config.Config
	gate *GateHandler
}

// NewDemoHandler instancie le gestionnaire Mode Démo Prospect Sécurisée.
func NewDemoHandler(pool *pgxpool.Pool, cfg *config.Config, gate *GateHandler) *DemoHandler {
	return &DemoHandler{pool: pool, cfg: cfg, gate: gate}
}

func demoSecret(cfg *config.Config) string {
	if cfg != nil && strings.TrimSpace(cfg.JWTSecret) != "" {
		return cfg.JWTSecret
	}
	return "homolog-gate-private-key-2026"
}

// HashDemoPasscode calcule l'empreinte HMAC-SHA256 d'un code d'accès démo prospect.
func HashDemoPasscode(cfg *config.Config, passcode string) string {
	mac := hmac.New(sha256.New, []byte(demoSecret(cfg)))
	mac.Write([]byte("sanad_demo_pass_v1:" + strings.TrimSpace(passcode)))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignDemoCookie construit le cookie signé multi-prospects "demo:<uuid>:<hmac>".
func SignDemoCookie(cfg *config.Config, passID uuid.UUID) string {
	mac := hmac.New(sha256.New, []byte(demoSecret(cfg)))
	mac.Write([]byte("sanad_demo_cookie_v1:" + passID.String()))
	return "demo:" + passID.String() + ":" + hex.EncodeToString(mac.Sum(nil))
}

// ParseDemoCookie vérifie et extrait l'UUID d'un cookie démo signé.
func ParseDemoCookie(cfg *config.Config, val string) (uuid.UUID, bool) {
	if !strings.HasPrefix(val, "demo:") {
		return uuid.Nil, false
	}
	parts := strings.Split(val, ":")
	if len(parts) != 3 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, false
	}
	expected := SignDemoCookie(cfg, id)
	if subtle.ConstantTimeCompare([]byte(val), []byte(expected)) != 1 {
		return uuid.Nil, false
	}
	return id, true
}

func formatPasscodeHint(code string) string {
	c := strings.TrimSpace(code)
	if len(c) <= 6 {
		return "****"
	}
	return c[:6] + "••••" + c[len(c)-2:]
}

func generateRandomDemoCode(prospectName string) string {
	prefix := "DEMO"
	clean := strings.ToUpper(strings.TrimSpace(prospectName))
	var letters []rune
	for _, r := range clean {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			letters = append(letters, r)
			if len(letters) == 4 {
				break
			}
		}
	}
	if len(letters) >= 2 {
		prefix = "DEMO-" + string(letters)
	}
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s-%s", prefix, strings.ToUpper(hex.EncodeToString(buf)))
}

// ResolveDemoContext détermine si la requête est soumise au Mode Démo Prospect Sécurisée.
func (h *DemoHandler) ResolveDemoContext(r *http.Request) DemoContext {
	utc1 := time.FixedZone("UTC+1", 3600)
	now := time.Now().In(utc1)
	ctx := DemoContext{
		ClientIP:   getClientIP(r),
		ServerTime: now.Format("02/01/2006 15:04 UTC+1"),
	}

	// 1. Vérifier un éventuel cookie Pass Démo Multi-Prospects ("demo:<uuid>:<hmac>")
	if cookie, err := r.Cookie(GateCookieName); err == nil && strings.HasPrefix(cookie.Value, "demo:") {
		if passID, ok := ParseDemoCookie(h.cfg, cookie.Value); ok && h.pool != nil {
			var name, status string
			var expiresAt time.Time
			var allowWrites bool
			err := h.pool.QueryRow(r.Context(), `
				SELECT prospect_name, status, expires_at, allow_writes
				FROM demo_prospect_passes
				WHERE id = $1
			`, passID).Scan(&name, &status, &expiresAt, &allowWrites)
			if err != nil {
				// Pass supprimé entre-temps -> traité comme révoqué
				ctx.Active = true
				ctx.Revoked = true
				ctx.ProspectName = "Accès supprimé"
				return ctx
			}
			ctx.Active = true
			ctx.PassID = &passID
			ctx.ProspectName = name
			ctx.ExpiresAt = &expiresAt
			ctx.AllowWrites = allowWrites
			if status == "revoked" {
				ctx.Revoked = true
			} else if status == "expired" || time.Now().After(expiresAt) {
				ctx.Expired = true
				if status == "active" {
					_, _ = h.pool.Exec(context.Background(), `UPDATE demo_prospect_passes SET status = 'expired' WHERE id = $1`, passID)
				}
			}
			return ctx
		}
	}

	// 2. Sinon, vérifier le mode global DEMO_PROTECTED_MODE=true (.env)
	if h.cfg != nil && h.cfg.DemoProtectedMode {
		ctx.Active = true
		ctx.ProspectName = h.cfg.DemoProspectName
		if ctx.ProspectName == "" {
			ctx.ProspectName = "Prospect SANAD PHARMA"
		}
		if strings.TrimSpace(h.cfg.DemoExpiresAt) != "" {
			for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
				if t, err := time.Parse(layout, strings.TrimSpace(h.cfg.DemoExpiresAt)); err == nil {
					if layout == "2006-01-02" {
						t = t.Add(24*time.Hour - time.Second)
					}
					ctx.ExpiresAt = &t
					break
				}
			}
		}
		ctx.Expired = h.cfg.IsDemoExpired(time.Now())
	}

	return ctx
}

// isBlockedDemoPath identifie les routes sensibles ou d'extraction massive interdites en Mode Démo.
func isBlockedDemoPath(method, path string, allowWrites bool) (bool, string) {
	p := strings.ToLower(path)

	// Toujours autoriser l'authentification de base, le gate, le healthcheck et demo-status
	if strings.HasPrefix(p, "/api/v1/gate/") ||
		p == "/api/v1/auth/login" ||
		p == "/api/v1/auth/logout" ||
		p == "/api/v1/auth/me" ||
		p == "/api/v1/auth/demo-status" ||
		p == "/health" ||
		p == "/api/v1/system/info" {
		return false, ""
	}

	// 1. Interdiction stricte du dev-switcher, Admin Lab Sécurité, Super-Admin et Système IT
	if p == "/api/v1/auth/dev-switch" {
		return true, "Changement rapide de rôle désactivé en Mode Démo Protégée."
	}
	if strings.HasPrefix(p, "/api/v1/super-admin/") {
		return true, "Console Super-Administrateur inaccessible en Mode Démo Protégée."
	}
	if strings.HasPrefix(p, "/api/v1/system/") {
		return true, "Console d'exploitation système inaccessible en Mode Démo Protégée."
	}
	if strings.HasPrefix(p, "/api/v1/admin/security/") || strings.HasPrefix(p, "/api/v1/admin/users") || strings.HasPrefix(p, "/api/v1/admin/roles") || strings.HasPrefix(p, "/api/v1/admin/permissions") {
		return true, "Administration Laboratoire restreinte en Mode Démo Protégée."
	}

	// 2. Interdiction des extractions massives (ZIP CTD, Archive .sanad, Tabadol, CSV, XLSX, Templates bruts, PDF Guidelines bruts)
	exportPatterns := []string{
		"/export-zip",
		"/export",
		"/sanad-export",
		"/tabadol-package",
		"/tabadol/package",
		"/audit-logs/export",
		"/official-form",
		"/canevas",
		"/download",
		"/xml-e2b",
		"/e2b-xml",
		"/api/v1/templates/",
		"/api/v1/master-templates",
		"/api/v1/anpp-templates/",
	}
	for _, pat := range exportPatterns {
		if strings.Contains(p, pat) {
			return true, "Exportation de fichiers et extractions massives désactivées en Mode Démo Protégée (protection de la propriété intellectuelle SANAD PHARMA)."
		}
	}
	if strings.Contains(p, "/regulatory-watch/") && strings.HasSuffix(p, "/pdf") {
		return true, "Téléchargement brut des Guidelines PDF désactivé en Mode Démo Protégée."
	}

	// 3. Protection du jeu de données vitrine contre les écritures / suppressions lorsque allow_writes=false
	if !allowWrites {
		isAllowedDemoPost := p == "/api/v1/auth/login" || p == "/api/v1/auth/logout" || p == "/api/v1/assistant/ask"
		if (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete) && !isAllowedDemoPost {
			return true, "Modifications et suppressions désactivées sur la sandbox vitrine en lecture seule."
		}
		if strings.Contains(p, "/withdraw") || strings.Contains(p, "/revoke") {
			return true, "Suppressions et révocations désactivées sur la sandbox vitrine partagée."
		}
	}

	return false, ""
}

// Middleware applique les restrictions du Mode Démo Prospect Sécurisée sur toutes les routes API.
func (h *DemoHandler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		// Toujours laisser passer le sas et les endpoints internes silo
		if strings.HasPrefix(path, "/api/v1/gate/") || strings.HasPrefix(path, "/api/v1/internal/silo/") || path == "/api/v1/auth/demo-status" {
			next.ServeHTTP(w, r)
			return
		}

		dctx := h.ResolveDemoContext(r)
		if !dctx.Active {
			next.ServeHTTP(w, r)
			return
		}

		// Si le pass démo est révoqué ou expiré -> coupure immédiate + effacement du cookie
		if dctx.Revoked || dctx.Expired {
			http.SetCookie(w, &http.Cookie{
				Name:     GateCookieName,
				Value:    "",
				Path:     "/",
				Expires:  time.Unix(0, 0),
				MaxAge:   -1,
				HttpOnly: true,
				Secure:   DetermineCookieSecure(r, h.cfg),
				SameSite: http.SameSiteStrictMode,
			})
			code := "DEMO_EXPIRED"
			msg := "Votre période de démonstration SANAD PHARMA est arrivée à échéance. Contactez notre équipe pour prolonger ou passer en production."
			if dctx.Revoked {
				code = "DEMO_REVOKED"
				msg = "Votre accès de démonstration a été révoqué par l'équipe SANAD PHARMA."
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": msg,
				"code":  code,
			})
			return
		}

		// Bloquer les exports massifs et écrans sensibles
		if blocked, reason := isBlockedDemoPath(r.Method, path, dctx.AllowWrites); blocked {
			if dctx.PassID != nil && h.pool != nil {
				_, _ = h.pool.Exec(context.Background(), `
					UPDATE demo_prospect_passes
					SET blocked_export_attempts = blocked_export_attempts + 1, last_seen_at = NOW(), last_ip = $2
					WHERE id = $1
				`, *dctx.PassID, dctx.ClientIP)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": reason,
				"code":  "DEMO_EXPORT_BLOCKED",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// GetDemoStatus retourne le statut du Mode Démo pour le filigrane dynamique et le bandeau UI.
func (h *DemoHandler) GetDemoStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	dctx := h.ResolveDemoContext(r)
	_ = json.NewEncoder(w).Encode(dctx)
}

// ============================================================================
// CRUD Super-Admin : Gestion des Pass Démo Multi-Prospects
// ============================================================================

// ListDemoPasses retourne tous les Pass Démo prospects (Super-Admin uniquement).
func (h *DemoHandler) ListDemoPasses(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	// Marquer automatiquement comme expirés les pass dépassés
	_, _ = h.pool.Exec(r.Context(), `UPDATE demo_prospect_passes SET status = 'expired' WHERE status = 'active' AND expires_at < NOW()`)

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, prospect_name, contact_email, passcode_hint, expires_at, status,
		       allow_writes, visit_count, last_ip, last_seen_at, blocked_export_attempts,
		       notes, created_at, revoked_at
		FROM demo_prospect_passes
		ORDER BY created_at DESC
	`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture des Pass Démo")
		return
	}
	defer rows.Close()

	list := make([]DemoPass, 0)
	for rows.Next() {
		var dp DemoPass
		if err := rows.Scan(
			&dp.ID, &dp.ProspectName, &dp.ContactEmail, &dp.PasscodeHint, &dp.ExpiresAt, &dp.Status,
			&dp.AllowWrites, &dp.VisitCount, &dp.LastIP, &dp.LastSeenAt, &dp.BlockedExportAttempts,
			&dp.Notes, &dp.CreatedAt, &dp.RevokedAt,
		); err == nil {
			list = append(list, dp)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"demo_passes":         list,
		"demo_protected_mode": h.cfg != nil && h.cfg.DemoProtectedMode,
	})
}

type createDemoPassRequest struct {
	ProspectName string `json:"prospect_name"`
	ContactEmail string `json:"contact_email"`
	Passcode     string `json:"passcode"`
	DurationDays int    `json:"duration_days"`
	AllowWrites  bool   `json:"allow_writes"`
	Notes        string `json:"notes"`
}

// CreateDemoPass crée un nouveau Pass Démo nominatif et retourne son code en clair une seule fois.
func (h *DemoHandler) CreateDemoPass(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	var req createDemoPassRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	req.ProspectName = strings.TrimSpace(req.ProspectName)
	if req.ProspectName == "" {
		writeJSONError(w, http.StatusBadRequest, "Le nom du laboratoire prospect est obligatoire")
		return
	}
	if req.DurationDays <= 0 || req.DurationDays > 90 {
		req.DurationDays = 7
	}
	code := strings.TrimSpace(req.Passcode)
	if code == "" {
		code = generateRandomDemoCode(req.ProspectName)
	}
	if len(code) < 6 {
		writeJSONError(w, http.StatusBadRequest, "Le code d'accès démo doit contenir au moins 6 caractères")
		return
	}

	hash := HashDemoPasscode(h.cfg, code)
	hint := formatPasscodeHint(code)
	expiresAt := time.Now().Add(time.Duration(req.DurationDays) * 24 * time.Hour)

	var createdBy *uuid.UUID
	if u := GetSessionUser(r.Context()); u != nil {
		createdBy = &u.UserID
	}

	var dp DemoPass
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO demo_prospect_passes
			(prospect_name, contact_email, passcode_hash, passcode_hint, expires_at, allow_writes, notes, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, prospect_name, contact_email, passcode_hint, expires_at, status,
		          allow_writes, visit_count, last_ip, last_seen_at, blocked_export_attempts,
		          notes, created_at, revoked_at
	`, req.ProspectName, strings.TrimSpace(req.ContactEmail), hash, hint, expiresAt, req.AllowWrites, strings.TrimSpace(req.Notes), createdBy).Scan(
		&dp.ID, &dp.ProspectName, &dp.ContactEmail, &dp.PasscodeHint, &dp.ExpiresAt, &dp.Status,
		&dp.AllowWrites, &dp.VisitCount, &dp.LastIP, &dp.LastSeenAt, &dp.BlockedExportAttempts,
		&dp.Notes, &dp.CreatedAt, &dp.RevokedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusConflict, "Impossible de créer le Pass Démo (code déjà utilisé ?)")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"demo_pass":      dp,
		"plain_passcode": code,
		"message":        "Pass Démo créé avec succès. Copiez le code ci-dessous pour le transmettre au prospect.",
	})
}

type extendDemoPassRequest struct {
	AddDays int `json:"add_days"`
}

// ExtendDemoPass prolonge la durée de validité d'un Pass Démo et le réactive si expiré.
func (h *DemoHandler) ExtendDemoPass(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de Pass Démo invalide")
		return
	}
	var req extendDemoPassRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.AddDays <= 0 || req.AddDays > 90 {
		req.AddDays = 7
	}

	var expiresAt time.Time
	err = h.pool.QueryRow(r.Context(), `
		UPDATE demo_prospect_passes
		SET expires_at = GREATEST(expires_at, NOW()) + ($2 || ' days')::interval,
		    status = 'active',
		    revoked_at = NULL
		WHERE id = $1
		RETURNING expires_at
	`, id, fmt.Sprintf("%d", req.AddDays)).Scan(&expiresAt)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Pass Démo introuvable")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":    true,
		"expires_at": expiresAt,
		"message":    fmt.Sprintf("Pass Démo prolongé de +%d jours", req.AddDays),
	})
}

// RevokeDemoPass révoque immédiatement l'accès d'un prospect (coupure instantanée).
func (h *DemoHandler) RevokeDemoPass(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de Pass Démo invalide")
		return
	}
	res, err := h.pool.Exec(r.Context(), `
		UPDATE demo_prospect_passes
		SET status = 'revoked', revoked_at = NOW()
		WHERE id = $1
	`, id)
	if err != nil || res.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Pass Démo introuvable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Accès démo révoqué immédiatement",
	})
}

// DeleteDemoPass supprime définitivement un Pass Démo et son historique de visites démo.
func (h *DemoHandler) DeleteDemoPass(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de Pass Démo invalide")
		return
	}
	res, err := h.pool.Exec(r.Context(), `DELETE FROM demo_prospect_passes WHERE id = $1`, id)
	if err != nil || res.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Pass Démo introuvable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Pass Démo et accès supprimés définitivement",
	})
}

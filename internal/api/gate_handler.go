package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/config"
)

// GateCookieName est le nom du cookie HttpOnly mémorisant l'autorisation du sas confidentiel
const GateCookieName = "homolog_gate_access"

type gateAttempt struct {
	count     int
	firstFail time.Time
}

// GateHandler gère le sas d'accès confidentiel (Private Preview Gate & Pass Démo Multi-Prospects)
type GateHandler struct {
	cfg         *config.Config
	pool        *pgxpool.Pool
	mu          sync.Mutex
	attempts    map[string]*gateAttempt
	lastCleanup time.Time
}

// SetPool injecte le pool PostgreSQL pour activer la validation des Pass Démo Multi-Prospects (Jalon 2.15).
func (h *GateHandler) SetPool(pool *pgxpool.Pool) {
	h.pool = pool
}

// NewGateHandler instancie le gestionnaire du sas confidentiel
func NewGateHandler(cfg *config.Config) *GateHandler {
	return &GateHandler{
		cfg:      cfg,
		attempts: make(map[string]*gateAttempt),
	}
}

// computeGateToken génère un jeton cryptographique HMAC-SHA256 scellé par le secret d'instance
func (h *GateHandler) computeGateToken() string {
	if h.cfg == nil || !h.cfg.GateEnabled() {
		return ""
	}
	secret := h.cfg.JWTSecret
	if secret == "" {
		secret = "homolog-gate-private-key-2026"
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("homolog_gate_v1:" + strings.TrimSpace(h.cfg.GatePasscode)))
	return hex.EncodeToString(mac.Sum(nil))
}

// IsUnlocked vérifie si la requête entrante possède le cookie d'autorisation valide
func (h *GateHandler) IsUnlocked(r *http.Request) bool {
	if h.cfg == nil || !h.cfg.GateEnabled() {
		// Même sans GATE_PASSCODE global, si un cookie multi-prospects est présent et révoqué/expiré, on le vérifie dans DemoHandler.
		return true
	}
	cookie, err := r.Cookie(GateCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	// 1. Vérifier un Pass Démo Multi-Prospects signé ("demo:<uuid>:<hmac>")
	if strings.HasPrefix(cookie.Value, "demo:") {
		passID, ok := ParseDemoCookie(h.cfg, cookie.Value)
		if !ok || h.pool == nil {
			return false
		}
		var status string
		var expiresAt time.Time
		if err := h.pool.QueryRow(r.Context(), `SELECT status, expires_at FROM demo_prospect_passes WHERE id = $1`, passID).Scan(&status, &expiresAt); err != nil {
			return false
		}
		return status == "active" && time.Now().Before(expiresAt)
	}
	// 2. Vérifier le code statique d'environnement (GATE_PASSCODE)
	if h.cfg.DemoProtectedMode && h.cfg.IsDemoExpired(time.Now()) {
		return false
	}
	expected := h.computeGateToken()
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(expected)) == 1
}

// GateStatusResponse décrit l'état d'activation et de déverrouillage du sas
type GateStatusResponse struct {
	GateRequired bool   `json:"gate_required"`
	Unlocked     bool   `json:"unlocked"`
	AppName      string `json:"app_name"`
	OrgName      string `json:"org_name"`
	Environment  string `json:"environment"`
}

// GetStatus retourne l'état actuel du sas pour l'interface client
func (h *GateHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")

	resp := GateStatusResponse{
		GateRequired: h.cfg.GateEnabled(),
		Unlocked:     h.IsUnlocked(r),
		AppName:      "Homolog",
		OrgName:      "Sanad Pharma",
		Environment:  "development",
	}
	if h.cfg != nil {
		if h.cfg.OnPremOrgName != "" {
			resp.OrgName = h.cfg.OnPremOrgName
		}
		if h.cfg.Environment != "" {
			resp.Environment = h.cfg.Environment
		}
	}

	_ = json.NewEncoder(w).Encode(resp)
}

// GateUnlockRequest porte le mot de passe unique saisi par le client
type GateUnlockRequest struct {
	Passcode string `json:"passcode"`
}

// Unlock valide le mot de passe partenaire ou un Pass Démo Multi-Prospects et pose le cookie sécurisé
func (h *GateHandler) Unlock(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if (h.cfg == nil || !h.cfg.GateEnabled()) && h.pool == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"message": "Le sas d'accès confidentiel n'est pas activé",
		})
		return
	}

	ip := getClientIP(r)

	// Vérification de la limitation de tentatives (Max 5 échecs par 15 minutes) + purge périodique (CONC-03)
	h.mu.Lock()
	if time.Since(h.lastCleanup) > 15*time.Minute {
		for k, a := range h.attempts {
			if time.Since(a.firstFail) >= 15*time.Minute {
				delete(h.attempts, k)
			}
		}
		h.lastCleanup = time.Now()
	}
	if attempt, exists := h.attempts[ip]; exists {
		if time.Since(attempt.firstFail) < 15*time.Minute {
			if attempt.count >= 5 {
				h.mu.Unlock()
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "Trop de tentatives infructueuses. Veuillez patienter 15 minutes avant de réessayer.",
					"code":  "GATE_RATE_LIMIT",
				})
				return
			}
		} else {
			// Réinitialisation de la fenêtre de 15 min après expiration
			delete(h.attempts, ip)
		}
	}
	h.mu.Unlock()

	var req GateUnlockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	inputPasscode := strings.TrimSpace(req.Passcode)
	expectedPasscode := strings.TrimSpace(h.cfg.GatePasscode)

	// 1. Vérifier d'abord un Pass Démo Multi-Prospects en base (Jalon 2.15)
	if h.pool != nil && inputPasscode != "" {
		hash := HashDemoPasscode(h.cfg, inputPasscode)
		var passID uuid.UUID
		var prospectName, status string
		var expiresAt time.Time
		err := h.pool.QueryRow(r.Context(), `
			SELECT id, prospect_name, status, expires_at
			FROM demo_prospect_passes
			WHERE passcode_hash = $1
		`, hash).Scan(&passID, &prospectName, &status, &expiresAt)
		if err == nil {
			if status == "revoked" {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "Cet accès de démonstration a été révoqué par l'équipe SANAD PHARMA.",
					"code":  "DEMO_REVOKED",
				})
				return
			}
			if status == "expired" || time.Now().After(expiresAt) {
				_, _ = h.pool.Exec(r.Context(), `UPDATE demo_prospect_passes SET status = 'expired' WHERE id = $1`, passID)
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "Votre période de démonstration SANAD PHARMA est arrivée à échéance. Contactez notre équipe pour prolonger ou passer en production.",
					"code":  "DEMO_EXPIRED",
				})
				return
			}

			// Pass valide : réinitialiser le rate-limit, tracer la visite et poser le cookie signé multi-prospects
			h.mu.Lock()
			delete(h.attempts, ip)
			h.mu.Unlock()

			_, _ = h.pool.Exec(r.Context(), `
				UPDATE demo_prospect_passes
				SET visit_count = visit_count + 1, last_ip = $2, last_seen_at = NOW()
				WHERE id = $1
			`, passID, ip)

			token := SignDemoCookie(h.cfg, passID)
			maxAge := int(time.Until(expiresAt).Seconds())
			if maxAge < 60 {
				maxAge = 60
			}
			http.SetCookie(w, &http.Cookie{
				Name:     GateCookieName,
				Value:    token,
				Path:     "/",
				Expires:  expiresAt,
				MaxAge:   maxAge,
				HttpOnly: true,
				Secure:   DetermineCookieSecure(r, h.cfg),
				SameSite: http.SameSiteStrictMode,
			})

			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":       true,
				"demo_mode":     true,
				"prospect_name": prospectName,
				"expires_at":    expiresAt,
				"message":       "Accès démonstration déverrouillé pour " + prospectName,
			})
			return
		}
	}

	// 2. Si aucun Pass Démo n'a correspondu et que GATE_PASSCODE n'est pas défini -> refuser le code invalide
	if h.cfg == nil || !h.cfg.GateEnabled() {
		h.mu.Lock()
		if attempt, exists := h.attempts[ip]; exists && time.Since(attempt.firstFail) < 15*time.Minute {
			attempt.count++
		} else {
			h.attempts[ip] = &gateAttempt{count: 1, firstFail: time.Now()}
		}
		h.mu.Unlock()

		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": "Code d'accès démonstration invalide. Veuillez vérifier le code reçu de SANAD PHARMA.",
		})
		return
	}

	// 3. Comparaison sécurisée en temps constant sur le GATE_PASSCODE d'environnement
	if subtle.ConstantTimeCompare([]byte(inputPasscode), []byte(expectedPasscode)) != 1 {
		h.mu.Lock()
		if attempt, exists := h.attempts[ip]; exists && time.Since(attempt.firstFail) < 15*time.Minute {
			attempt.count++
		} else {
			h.attempts[ip] = &gateAttempt{count: 1, firstFail: time.Now()}
		}
		h.mu.Unlock()

		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": "Code d'accès partenaire invalide. Veuillez vérifier le code auprès de votre correspondant.",
		})
		return
	}

	if h.cfg.DemoProtectedMode && h.cfg.IsDemoExpired(time.Now()) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": "Votre période de démonstration SANAD PHARMA est arrivée à échéance. Contactez notre équipe pour prolonger.",
			"code":  "DEMO_EXPIRED",
		})
		return
	}

	// Code valide -> Réinitialisation des tentatives pour cette IP
	h.mu.Lock()
	delete(h.attempts, ip)
	h.mu.Unlock()

	// Pose du Cookie HttpOnly (30 jours)
	token := h.computeGateToken()
	http.SetCookie(w, &http.Cookie{
		Name:     GateCookieName,
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(30 * 24 * time.Hour),
		MaxAge:   30 * 24 * 3600,
		HttpOnly: true,
		Secure:   DetermineCookieSecure(r, h.cfg),
		SameSite: http.SameSiteStrictMode,
	})

	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Accès partenaire déverrouillé avec succès",
	})
}

// Lock révoque l'autorisation du sas en supprimant le cookie
func (h *GateHandler) Lock(w http.ResponseWriter, r *http.Request) {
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

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Sas confidentiel reverrouillé avec succès",
	})
}

// Middleware bloque l'accès aux API métier si le sas est activé et verrouillé
func (h *GateHandler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.cfg != nil && h.cfg.GateEnabled() && !h.IsUnlocked(r) {
			path := r.URL.Path

			// Autoriser les endpoints du sas lui-même et le connecteur interne Silo (protégé par SILO_CONTROL_TOKEN)
			if strings.HasPrefix(path, "/api/v1/gate/") || strings.HasPrefix(path, "/api/v1/internal/silo/") {
				next.ServeHTTP(w, r)
				return
			}

			// Pour toute autre requête sous /api/v1/*, bloquer immédiatement en 403 Forbidden
			if strings.HasPrefix(path, "/api/v1/") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "Accès restreint : Le sas d'accès confidentiel est actif. Veuillez entrer votre code d'accès partenaire.",
					"code":  "GATE_LOCKED",
				})
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

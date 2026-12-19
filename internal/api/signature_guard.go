package api

import (
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/auth"
)

var globalSignaturePool atomic.Pointer[pgxpool.Pool]

// SetSignatureVerificationPool enregistre le pool PostgreSQL global utilisé par verifyElectronicSignatureCredentials
// lorsque le handler appelant ne conserve qu'un repository typé.
func SetSignatureVerificationPool(p *pgxpool.Pool) {
	globalSignaturePool.Store(p)
}

// verifyElectronicSignatureCredentials centralise la ré-authentification 21 CFR Part 11 (§11.200) :
//  1. Vérifie que le compte est actif et non verrouillé (HTTP 423 Locked).
//  2. Exige systématiquement le mot de passe Argon2id (jamais TOTP seul).
//  3. Si TOTP 2FA est activé sur le compte, exige et valide le code TOTP avec anti-rejeu.
//  4. Incrémente atomiquement failed_login_attempts en base sur chaque échec (verrouillage 15 min à 5 essais)
//     et journalise SIGNATURE_REAUTH_FAILED dans l'Audit Trail.
func verifyElectronicSignatureCredentials(
	w http.ResponseWriter,
	r *http.Request,
	pool *pgxpool.Pool,
	auditSvc *audit.Service,
	user *auth.SessionUser,
	password, totpCode, entityType, entityID string,
) bool {
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return false
	}
	if pool == nil {
		pool = globalSignaturePool.Load()
	}
	if pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Service de vérification cryptographique indisponible")
		return false
	}
	if strings.TrimSpace(password) == "" {
		password = r.Header.Get("X-Signature-Password")
	}
	if strings.TrimSpace(totpCode) == "" {
		totpCode = r.Header.Get("X-Signature-TOTP")
	}

	var passwordHash, totpSecret string
	var isActive, totpEnabled bool
	var lockedUntil *time.Time
	var recoveryCodes []string
	err := pool.QueryRow(r.Context(), `
		SELECT password_hash, is_active, COALESCE(totp_enabled, FALSE), COALESCE(totp_secret, ''), locked_until, COALESCE(recovery_codes, '{}')
		FROM users
		WHERE id = $1 AND organization_id = $2
	`, user.UserID, user.OrganizationID).Scan(&passwordHash, &isActive, &totpEnabled, &totpSecret, &lockedUntil, &recoveryCodes)
	if err != nil || !isActive {
		writeJSONError(w, http.StatusUnauthorized, "Compte signataire inactif ou introuvable")
		return false
	}
	if lockedUntil != nil && time.Now().Before(*lockedUntil) {
		writeJSONError(w, http.StatusLocked, "Compte temporairement verrouillé suite à trop d'échecs de signature (15 min BPF)")
		return false
	}

	recordFailure := func(reason string) {
		var attempts int
		_ = pool.QueryRow(r.Context(), `
			UPDATE users
			SET failed_login_attempts = COALESCE(failed_login_attempts, 0) + 1,
			    locked_until = CASE
			        WHEN COALESCE(failed_login_attempts, 0) + 1 >= 5 THEN NOW() + INTERVAL '15 minutes'
			        ELSE locked_until
			    END
			WHERE id = $1
			RETURNING failed_login_attempts
		`, user.UserID).Scan(&attempts)

		if auditSvc != nil {
			_, _ = auditSvc.Log(r.Context(), &audit.Entry{
				OrganizationID: user.OrganizationID,
				UserID:         &user.UserID,
				UserEmail:      user.Email,
				UserRole:       user.Role,
				Action:         "SIGNATURE_REAUTH_FAILED",
				EntityType:     entityType,
				EntityID:       entityID,
				IPAddress:      getClientIP(r),
				UserAgent:      r.UserAgent(),
				Details: map[string]any{
					"reason":   reason,
					"attempts": attempts,
				},
			})
		}
		if attempts >= 5 {
			writeJSONError(w, http.StatusLocked, "Compte verrouillé 15 minutes après 5 échecs de ré-authentification (21 CFR Part 11)")
			return
		}
		writeJSONError(w, http.StatusUnauthorized, reason)
	}

	if strings.TrimSpace(password) == "" {
		recordFailure("Re-saisie du mot de passe obligatoire pour la signature électronique (21 CFR Part 11 §11.200)")
		return false
	}
	validPwd, verifyErr := auth.VerifyPassword(password, passwordHash)
	if verifyErr != nil || !validPwd {
		recordFailure("Mot de passe incorrect : signature électronique 21 CFR Part 11 rejetée")
		return false
	}

	if totpEnabled && strings.TrimSpace(totpSecret) != "" {
		if strings.TrimSpace(totpCode) == "" {
			recordFailure("Code 2FA TOTP obligatoire pour signer avec un compte protégé par 2FA")
			return false
		}
		if !auth.ValidateTOTPCodeWithReplayGuard(user.UserID.String(), strings.TrimSpace(totpCode), totpSecret) {
			validBackup, remainingBackup := auth.ValidateAndConsumeBackupCode(strings.TrimSpace(totpCode), recoveryCodes)
			if !validBackup {
				recordFailure("Code 2FA TOTP invalide ou déjà utilisé (protection anti-rejeu)")
				return false
			}
			_, _ = pool.Exec(r.Context(), `UPDATE users SET recovery_codes = $1 WHERE id = $2`, remainingBackup, user.UserID)
		}
	}

	_, _ = pool.Exec(r.Context(), `UPDATE users SET failed_login_attempts = 0, locked_until = NULL WHERE id = $1`, user.UserID)
	return true
}

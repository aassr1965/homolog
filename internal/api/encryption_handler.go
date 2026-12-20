package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/storage"
)

// EncryptionHandler gère la gouvernance du chiffrement GED AES-256-GCM au repos (Jalon 2.12) :
// statut, rotation de clé DEK par tenant, chiffrement rétroactif à chaud et cérémonie Shamir 2-sur-3.
type EncryptionHandler struct {
	pool           *pgxpool.Pool
	encStorage     *storage.EncryptedCASStorage
	resolver       *storage.DBEnvelopeKeyResolver
	auditSvc       *audit.Service
	deploymentMode string
}

func NewEncryptionHandler(pool *pgxpool.Pool, encStorage *storage.EncryptedCASStorage, resolver *storage.DBEnvelopeKeyResolver, auditSvc *audit.Service, deploymentMode string) *EncryptionHandler {
	return &EncryptionHandler{
		pool:           pool,
		encStorage:     encStorage,
		resolver:       resolver,
		auditSvc:       auditSvc,
		deploymentMode: deploymentMode,
	}
}

// GetEncryptionStatus retourne l'état du chiffrement GED de l'organisation active.
func (h *EncryptionHandler) GetEncryptionStatus(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	enabled := h.encStorage != nil && h.resolver != nil
	var activeVer int
	var keysCount int
	var shamirAt *time.Time
	var vssRaw []byte

	if h.pool != nil {
		_ = h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(MAX(CASE WHEN is_active THEN key_version END), 0), COUNT(*)
			FROM tenant_encryption_keys
			WHERE organization_id = $1
		`, user.OrganizationID).Scan(&activeVer, &keysCount)

		_ = h.pool.QueryRow(r.Context(), `
			SELECT shamir_initialized_at, vss_commitments FROM organizations WHERE id = $1
		`, user.OrganizationID).Scan(&shamirAt, &vssRaw)
	}

	var vssCommitments *storage.VSSCommitments
	if len(vssRaw) > 0 {
		var c storage.VSSCommitments
		if err := json.Unmarshal(vssRaw, &c); err == nil && c.C0 != "" && c.C1 != "" {
			vssCommitments = &c
		}
	}

	var diskStats storage.DiskEncryptionStats
	if h.encStorage != nil {
		if st, err := h.encStorage.InspectDiskStats(user.OrganizationID.String()); err == nil {
			diskStats = st
		}
	}

	fingerprint := ""
	if h.resolver != nil {
		fingerprint = h.resolver.MasterKeyFingerprint()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":               enabled,
		"algorithm":             "AES-256-GCM",
		"envelope_mode":         "KEK/DEK par organisation",
		"deployment_mode":       h.deploymentMode,
		"master_key_fp":         fingerprint,
		"active_key_version":    activeVer,
		"keys_count":            keysCount,
		"shamir_initialized_at": shamirAt,
		"split_key_init_at":     shamirAt,
		"vss_commitments":       vssCommitments,
		"disk_stats":            diskStats,
	})
}

// RotateKey effectue une rotation de la clé de données (DEK) de l'organisation (nouvelle version N+1).
func (h *EncryptionHandler) RotateKey(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.resolver == nil {
		writeJSONError(w, http.StatusPreconditionFailed, "Chiffrement GED non actif sur cette instance")
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeJSONError(w, http.StatusBadRequest, "Un motif réglementaire/sécurité est obligatoire pour la rotation de clé")
		return
	}

	newVer, err := h.resolver.RotateTenantKey(r.Context(), user.OrganizationID, &user.UserID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STORAGE_KEY_ROTATED",
			EntityType:     "organization",
			EntityID:       user.OrganizationID.String(),
			Details: map[string]any{
				"new_key_version": newVer,
				"reason":          reason,
				"algorithm":       "AES-256-GCM",
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "rotated",
		"new_key_version": newVer,
	})
}

// EncryptExistingFiles chiffre rétroactivement à chaud les anciens fichiers en clair du tenant.
func (h *EncryptionHandler) EncryptExistingFiles(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.encStorage == nil {
		writeJSONError(w, http.StatusPreconditionFailed, "Chiffrement GED non actif sur cette instance")
		return
	}

	stats, err := h.encStorage.EncryptExistingPlaintextFiles(r.Context(), user.OrganizationID.String())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STORAGE_RETROACTIVE_ENCRYPTION",
			EntityType:     "organization",
			EntityID:       user.OrganizationID.String(),
			Details: map[string]any{
				"total_files":     stats.TotalFiles,
				"newly_encrypted": stats.NewlyEncrypted,
				"failed_files":    stats.FailedFiles,
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "completed",
		"disk_stats": stats,
	})
}

// GenerateShamirShares génère 3 parts Shamir (seuil 2-sur-3) pour la cérémonie de séquestre (PDT / DG / Tiers).
func (h *EncryptionHandler) GenerateShamirShares(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.resolver == nil {
		writeJSONError(w, http.StatusPreconditionFailed, "Chiffrement GED non actif sur cette instance")
		return
	}
	// En mode SaaS mutualisé, la Master Key (KEK) protège tous les tenants : seul le Super-Admin Éditeur peut générer des parts Shamir.
	isSaaS := strings.EqualFold(strings.TrimSpace(h.deploymentMode), "saas") || strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas")
	if isSaaS && user.Role != "super_admin_editeur" {
		writeJSONError(w, http.StatusForbidden, "Opération réservée au Super-Admin Éditeur en mode SaaS multi-tenant (isolation KEK)")
		return
	}
	if !isSaaS && user.Role != "super_admin_editeur" && user.Role != "admin_systeme_local" && user.Role != "directeur_technique" {
		writeJSONError(w, http.StatusForbidden, "Seul le Pharmacien Directeur Technique, l'Administrateur Système ou le Super-Admin peut initialiser la Clé Fragmentée Vérifiable 2-sur-3")
		return
	}

	bundle, err := h.resolver.SplitCurrentMasterKeyVSS2Of3()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec de génération de la Clé Fragmentée Vérifiable")
		return
	}

	if h.pool != nil {
		commitJSON, _ := json.Marshal(bundle.Commitments)
		_, _ = h.pool.Exec(r.Context(), `UPDATE organizations SET shamir_initialized_at = NOW(), vss_commitments = $2 WHERE id = $1`, user.OrganizationID, commitJSON)
	}

	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "STORAGE_SHAMIR_INITIALIZED",
			EntityType:     "organization",
			EntityID:       user.OrganizationID.String(),
			Details: map[string]any{
				"scheme":        "Clé Fragmentée Vérifiable 2-sur-3 (Feldman VSS P-384)",
				"master_key_fp": h.resolver.MasterKeyFingerprint(),
				"commitment_c0": bundle.Commitments.C0,
				"commitment_c1": bundle.Commitments.C1,
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"scheme":        "Clé Fragmentée Vérifiable 2-sur-3 (Feldman VSS P-384)",
		"master_key_fp": h.resolver.MasterKeyFingerprint(),
		"commitments":   bundle.Commitments,
		"holders": []map[string]string{
			{"index": "1", "role": "Pharmacien Directeur Technique (PDT)", "share": bundle.Shares[0]},
			{"index": "2", "role": "Direction Générale (DG)", "share": bundle.Shares[1]},
			{"index": "3", "role": "Séquestre Physique / RSSI / Tiers de Confiance", "share": bundle.Shares[2]},
		},
	})
}

// VerifySingleShare permet à un détenteur unique de vérifier cryptographiquement sa propre part (V2)
// vis-à-vis des engagements publics (C0, C1) et de la clé maîtresse active, sans réunir le quorum 2-sur-3.
func (h *EncryptionHandler) VerifySingleShare(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.resolver == nil {
		writeJSONError(w, http.StatusPreconditionFailed, "Chiffrement GED non actif sur cette instance")
		return
	}

	var req struct {
		Share string `json:"share"`
		C0    string `json:"c0"`
		C1    string `json:"c1"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.Share) == "" {
		writeJSONError(w, http.StatusBadRequest, "Veuillez saisir votre part individuelle (SANAD-KEY-V2-...)")
		return
	}

	commitments := storage.VSSCommitments{
		Curve: "P-384",
		C0:    strings.TrimSpace(req.C0),
		C1:    strings.TrimSpace(req.C1),
	}
	if (commitments.C0 == "" || commitments.C1 == "") && h.pool != nil {
		var raw []byte
		_ = h.pool.QueryRow(r.Context(), `SELECT vss_commitments FROM organizations WHERE id = $1`, user.OrganizationID).Scan(&raw)
		if len(raw) > 0 {
			var stored storage.VSSCommitments
			if err := json.Unmarshal(raw, &stored); err == nil {
				if commitments.C0 == "" {
					commitments.C0 = stored.C0
				}
				if commitments.C1 == "" {
					commitments.C1 = stored.C1
				}
			}
		}
	}
	if commitments.C0 == "" || commitments.C1 == "" {
		writeJSONError(w, http.StatusPreconditionFailed, "Aucun engagement public VSS enregistré. Lancez d'abord la cérémonie de Clé Fragmentée Vérifiable 2-sur-3 ou renseignez C0/C1.")
		return
	}

	valid, err := h.resolver.VerifySingleVSSShare2Of3(req.Share, commitments)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"valid":         valid,
		"curve":         "P-384",
		"master_key_fp": h.resolver.MasterKeyFingerprint(),
		"commitment_c0": commitments.C0,
	})
}

// VerifyShamirShares vérifie que 2 parts Shamir saisies reconstruisent exactement la Master Key active (sans la révéler).
func (h *EncryptionHandler) VerifyShamirShares(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if h.resolver == nil {
		writeJSONError(w, http.StatusPreconditionFailed, "Chiffrement GED non actif sur cette instance")
		return
	}

	var req struct {
		ShareA string `json:"share_a"`
		ShareB string `json:"share_b"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	valid, err := h.resolver.VerifyShamirShares2Of3(req.ShareA, req.ShareB)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"valid":         valid,
		"master_key_fp": h.resolver.MasterKeyFingerprint(),
	})
}

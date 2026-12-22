package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
)

// GlobalRegulatoryFlag représente une mesure réglementaire transitoire activable/désactivable par le Super-Admin SaaS.
type GlobalRegulatoryFlag struct {
	FlagKey        string     `json:"flag_key"`
	LabelFR        string     `json:"label_fr"`
	LegalReference string     `json:"legal_reference"`
	DescriptionFR  string     `json:"description_fr"`
	Enabled        bool       `json:"enabled"`
	ExpiresHint    *time.Time `json:"expires_hint,omitempty"`
	UpdatedBy      string     `json:"updated_by"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// RegulatoryFlagsHandler expose les drapeaux réglementaires globaux (lecture utilisateurs + pilotage Super-Admin SaaS).
type RegulatoryFlagsHandler struct {
	pool     *pgxpool.Pool
	auditSvc *audit.Service
}

func NewRegulatoryFlagsHandler(pool *pgxpool.Pool, auditSvc *audit.Service) *RegulatoryFlagsHandler {
	return &RegulatoryFlagsHandler{pool: pool, auditSvc: auditSvc}
}

func (h *RegulatoryFlagsHandler) listFlags(r *http.Request) ([]GlobalRegulatoryFlag, map[string]bool, error) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT flag_key, label_fr, legal_reference, description_fr, enabled, expires_hint, updated_by, updated_at
		FROM global_regulatory_flags
		ORDER BY flag_key ASC
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	items := make([]GlobalRegulatoryFlag, 0)
	flagsMap := make(map[string]bool)
	for rows.Next() {
		var it GlobalRegulatoryFlag
		if err := rows.Scan(
			&it.FlagKey, &it.LabelFR, &it.LegalReference, &it.DescriptionFR,
			&it.Enabled, &it.ExpiresHint, &it.UpdatedBy, &it.UpdatedAt,
		); err == nil {
			items = append(items, it)
			flagsMap[it.FlagKey] = it.Enabled
		}
	}
	return items, flagsMap, nil
}

// GetPublicFlags retourne la carte des mesures transitoires actives pour l'interface utilisateur.
func (h *RegulatoryFlagsHandler) GetPublicFlags(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSON(w, http.StatusOK, map[string]any{"flags": map[string]bool{}, "items": []any{}})
		return
	}
	items, flagsMap, err := h.listFlags(r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture mesures transitoires: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"flags": flagsMap,
		"items": items,
	})
}

// ListSuperAdminFlags liste toutes les mesures transitoires pour la console Super-Admin SaaS.
func (h *RegulatoryFlagsHandler) ListSuperAdminFlags(w http.ResponseWriter, r *http.Request) {
	h.GetPublicFlags(w, r)
}

// ToggleSuperAdminFlag active ou désactive instantanément une mesure réglementaire transitoire globale.
func (h *RegulatoryFlagsHandler) ToggleSuperAdminFlag(w http.ResponseWriter, r *http.Request) {
	if h.pool == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Base de données indisponible")
		return
	}
	flagKey := strings.TrimSpace(chi.URLParam(r, "flagKey"))
	if flagKey == "" {
		writeJSONError(w, http.StatusBadRequest, "Clé de mesure transitoire requise")
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}

	user := GetSessionUser(r.Context())
	actor := "super_admin"
	if user != nil {
		fullName := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if fullName != "" {
			actor = fullName
		} else if user.Email != "" {
			actor = user.Email
		}
	}

	var legalRef string
	err := h.pool.QueryRow(r.Context(), `
		UPDATE global_regulatory_flags
		SET enabled = $1, updated_by = $2, updated_at = NOW()
		WHERE flag_key = $3
		RETURNING legal_reference
	`, req.Enabled, actor, flagKey).Scan(&legalRef)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Mesure transitoire introuvable")
		return
	}

	// Synchroniser le statut de la note associée dans la veille juridique globale (en_vigueur <-> obsolete)
	if strings.TrimSpace(legalRef) != "" {
		watchStatus := "obsolete"
		if req.Enabled {
			watchStatus = "en_vigueur"
		}
		_, _ = h.pool.Exec(r.Context(), `
			UPDATE regulatory_watch_items
			SET compliance_status = $1
			WHERE organization_id IS NULL AND legal_reference = $2
		`, watchStatus, legalRef)
	}

	if h.auditSvc != nil && user != nil {
		uid := user.UserID
		_, _ = h.auditSvc.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &uid,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "GLOBAL_REGULATORY_FLAG_UPDATED",
			EntityType:     "global_regulatory_flags",
			EntityID:       flagKey,
			Details: map[string]any{
				"flag_key":        flagKey,
				"legal_reference": legalRef,
				"enabled":         req.Enabled,
			},
			IPAddress: r.RemoteAddr,
			UserAgent: r.UserAgent(),
		})
	}

	items, flagsMap, _ := h.listFlags(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"flag_key": flagKey,
		"enabled":  req.Enabled,
		"flags":    flagsMap,
		"items":    items,
	})
}

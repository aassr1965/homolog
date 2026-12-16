package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"homolog/internal/assistant"
	"homolog/internal/audit"
	"homolog/internal/auth"
)

// AssistantHandler expose les endpoints du Jalon 3.10 (« Sanad Assistant »).
type AssistantHandler struct {
	service *assistant.Service
	audit   *audit.Service
}

func NewAssistantHandler(svc *assistant.Service, auditSvc *audit.Service) *AssistantHandler {
	return &AssistantHandler{
		service: svc,
		audit:   auditSvc,
	}
}

// GetStatus retourne le statut public (mode local/IA, nombre de textes indexés) pour tous les utilisateurs authentifiés.
func (h *AssistantHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	st, err := h.service.GetPublicStatus(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// Ask répond à une question réglementaire ou opératoire SANAD (lecture seule GxP, zéro modification de données).
func (h *AssistantHandler) Ask(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	var req assistant.AskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Requête JSON invalide"})
		return
	}
	req.Caller = callerFromSession(GetSessionUser(r.Context()))
	resp, err := h.service.Ask(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// callerFromSession construit le contexte de cloisonnement exclusivement depuis la session serveur.
func callerFromSession(user *auth.SessionUser) *assistant.CallerContext {
	if user == nil {
		return nil
	}
	return &assistant.CallerContext{Role: user.Role, Permissions: user.Permissions}
}

// GetSuperAdminSettings retourne la configuration LLM (clé masquée) et les statistiques d'indexation.
func (h *AssistantHandler) GetSuperAdminSettings(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	cfg, st, err := h.service.GetSuperAdminSettings(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": cfg,
		"stats":    st,
	})
}

// UpdateSuperAdminSettings enregistre le fournisseur LLM et chiffre la clé API en AES-256-GCM.
func (h *AssistantHandler) UpdateSuperAdminSettings(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	var in assistant.UpdateSettingsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload JSON invalide"})
		return
	}

	actor := "super_admin"
	user := GetSessionUser(r.Context())
	if user != nil {
		fullName := strings.TrimSpace(user.FirstName + " " + user.LastName)
		if fullName != "" {
			actor = fullName
		} else if strings.TrimSpace(user.Email) != "" {
			actor = user.Email
		}
	}

	updated, err := h.service.UpdateSuperAdminSettings(r.Context(), in, actor)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if h.audit != nil && user != nil {
		uid := user.UserID
		_, _ = h.audit.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &uid,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "ASSISTANT_LLM_SETTINGS_UPDATED",
			EntityType:     "assistant_llm_settings",
			EntityID:       "singleton",
			Details: map[string]any{
				"provider":    updated.Provider,
				"model_name":  updated.ModelName,
				"has_api_key": updated.HasAPIKey,
				"enabled":     updated.Enabled,
			},
			IPAddress: r.RemoteAddr,
			UserAgent: r.UserAgent(),
		})
	}

	st, _ := h.service.GetPublicStatus(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"settings": updated,
		"stats":    st,
	})
}

// TestSuperAdminConnection teste la connexion au fournisseur LLM (Gemini, OpenAI, Ollama ou Local).
func (h *AssistantHandler) TestSuperAdminConnection(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	var override assistant.UpdateSettingsInput
	_ = json.NewDecoder(r.Body).Decode(&override)

	reply, latencyMs, err := h.service.TestSuperAdminConnection(r.Context(), &override)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":         false,
			"error":      err.Error(),
			"latency_ms": latencyMs,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"reply":      reply,
		"latency_ms": latencyMs,
	})
}

// ReindexKnowledgeBase relance l'indexation des 43+ PDF officiels et des fiches guides SANAD.
func (h *AssistantHandler) ReindexKnowledgeBase(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Assistant non initialisé"})
		return
	}
	stats, err := h.service.Reindex(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"stats":  stats,
	})
}

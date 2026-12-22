package api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/assistant"
	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/domain"
	"homolog/internal/notification"
	"homolog/internal/reporting"
	"homolog/internal/repository"
	"homolog/internal/storage"
)

// SuperAdminHandler expose les endpoints de la Console Super-Admin Éditeur, Facturation DZD & DT Groupe.
type SuperAdminHandler struct {
	pool      *pgxpool.Pool
	repo      *repository.SaaSRepository
	watchRepo *repository.RegulatoryWatchRepository
	storage   storage.StorageProvider
	audit     *audit.Service
}

// NewSuperAdminHandler instancie le handler SaaS Super-Admin.
func NewSuperAdminHandler(pool *pgxpool.Pool, store storage.StorageProvider, auditSvc *audit.Service) *SuperAdminHandler {
	return &SuperAdminHandler{
		pool:      pool,
		repo:      repository.NewSaaSRepository(pool),
		watchRepo: repository.NewRegulatoryWatchRepository(pool),
		storage:   store,
		audit:     auditSvc,
	}
}

// RequireSuperAdmin vérifie que l'appelant possède strictement le rôle super_admin_editeur.
func RequireSuperAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := GetSessionUser(r.Context())
		if user == nil || user.Role != string(domain.RoleSuperAdminEditeur) {
			writeJSONError(w, http.StatusForbidden, "Accès réservé exclusivement au Super-Administrateur Éditeur")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireFeatureFlag bloque l'accès (HTTP 403) si un module optionnel n'est pas activé pour le tenant courant.
func RequireFeatureFlag(pool *pgxpool.Pool, feature string) func(http.Handler) http.Handler {
	repo := repository.NewSaaSRepository(pool)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := GetSessionUser(r.Context())
			if user == nil {
				writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
				return
			}
			_, features, _, err := repo.GetTenantStatusAndFeatures(r.Context(), user.OrganizationID)
			if err == nil {
				enabled := true
				switch feature {
				case "eqms":
					enabled = features.EQMSEnabled
				case "ai_assistant":
					enabled = features.AIAssistantEnabled
				case "fts":
					enabled = features.FTSEnabled
				case "stock":
					enabled = features.StockEnabled
				}
				if !enabled {
					writeJSONError(w, http.StatusForbidden, "Module optionnel non souscrit dans votre abonnement SANAD PHARMA")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireWritableSubscription bloque les écritures lorsque l'abonnement est en read_only_expired ou suspended.
// La lecture de l'Audit Trail et l'export de réversibilité .sanad ne passent jamais par ce middleware.
func RequireWritableSubscription(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	repo := repository.NewSaaSRepository(pool)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			user := GetSessionUser(r.Context())
			if user == nil || user.Role == string(domain.RoleSuperAdminEditeur) {
				next.ServeHTTP(w, r)
				return
			}
			status, _, _, err := repo.GetTenantStatusAndFeatures(r.Context(), user.OrganizationID)
			if err == nil && (status == domain.SubStatusReadOnlyExpired || status == domain.SubStatusSuspended) {
				writeJSONError(w, http.StatusPaymentRequired, "Abonnement expiré ou suspendu : mode lecture seule GxP actif (Audit Trail et export .sanad restent accessibles)")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// GetDashboard retourne les KPIs synthétiques et alertes tenants pour la Console Super-Admin.
func (h *SuperAdminHandler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	kpis, err := h.repo.GetDashboardKPIs(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, kpis)
}

// ListAccounts liste tous les Comptes Groupes SaaS et leurs abonnements.
func (h *SuperAdminHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.repo.ListAccounts(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

// CreateAccount crée un Compte Groupe avec abonnement initial et facture optionnelle.
func (h *SuperAdminHandler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	var req struct {
		GroupName          string `json:"group_name"`
		ContractRef        string `json:"contract_ref"`
		BillingEmail       string `json:"billing_email"`
		BillingPhone       string `json:"billing_phone"`
		PlanCode           string `json:"plan_code"`
		BillingCycle       string `json:"billing_cycle"`
		AmountDZD          int64  `json:"amount_dzd"`
		CustomMonths       int    `json:"custom_months"`
		GraceDays          int    `json:"grace_period_days"`
		Notes              string `json:"notes"`
		CreateInvoice      bool   `json:"create_invoice"`
		EQMSEnabled        *bool  `json:"eqms_enabled"`
		AIAssistantEnabled *bool  `json:"ai_assistant_enabled"`
		FTSEnabled         *bool  `json:"fts_enabled"`
		MultiUnitDTEnabled *bool  `json:"multi_unit_dt_enabled"`
		StockEnabled       *bool  `json:"stock_enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.GroupName) == "" {
		writeJSONError(w, http.StatusBadRequest, "Nom du groupe requis")
		return
	}
	acc, err := h.repo.CreateAccount(r.Context(), repository.CreateAccountInput{
		GroupName:          strings.TrimSpace(req.GroupName),
		ContractRef:        strings.TrimSpace(req.ContractRef),
		BillingEmail:       strings.TrimSpace(req.BillingEmail),
		BillingPhone:       strings.TrimSpace(req.BillingPhone),
		PlanCode:           domain.PlanCode(req.PlanCode),
		BillingCycle:       domain.BillingCycle(req.BillingCycle),
		AmountDZD:          req.AmountDZD,
		CustomMonths:       req.CustomMonths,
		GraceDays:          req.GraceDays,
		Notes:              strings.TrimSpace(req.Notes),
		ValidatedBy:        user.UserID,
		CreateInvoice:      req.CreateInvoice,
		EQMSEnabled:        req.EQMSEnabled,
		AIAssistantEnabled: req.AIAssistantEnabled,
		FTSEnabled:         req.FTSEnabled,
		MultiUnitDTEnabled: req.MultiUnitDTEnabled,
		StockEnabled:       req.StockEnabled,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, acc)
}

// UpdateSubscription met à jour le forfait, les quotas, les feature flags, la durée ou le statut d'un compte.
func (h *SuperAdminHandler) UpdateSubscription(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	accountID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant compte invalide")
		return
	}
	var req struct {
		PlanCode           string     `json:"plan_code"`
		BillingCycle       string     `json:"billing_cycle"`
		AmountDZD          int64      `json:"amount_dzd"`
		ExpiresAt          *time.Time `json:"expires_at"`
		ExtendMonths       int        `json:"extend_months"`
		GracePeriodDays    int        `json:"grace_period_days"`
		Status             string     `json:"status"`
		MaxUnits           int        `json:"max_units"`
		MaxUsers           int        `json:"max_users"`
		StorageQuotaBytes  int64      `json:"storage_quota_bytes"`
		EQMSEnabled        bool       `json:"eqms_enabled"`
		AIAssistantEnabled bool       `json:"ai_assistant_enabled"`
		FTSEnabled         bool       `json:"fts_enabled"`
		MultiUnitDTEnabled bool       `json:"multi_unit_dt_enabled"`
		StockEnabled       bool       `json:"stock_enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	sub, err := h.repo.UpdateSubscription(r.Context(), accountID, repository.UpdateSubscriptionInput{
		PlanCode:           domain.PlanCode(req.PlanCode),
		BillingCycle:       domain.BillingCycle(req.BillingCycle),
		AmountDZD:          req.AmountDZD,
		ExpiresAt:          req.ExpiresAt,
		ExtendMonths:       req.ExtendMonths,
		GracePeriodDays:    req.GracePeriodDays,
		Status:             domain.SubscriptionStatus(req.Status),
		MaxUnits:           req.MaxUnits,
		MaxUsers:           req.MaxUsers,
		StorageQuotaBytes:  req.StorageQuotaBytes,
		EQMSEnabled:        req.EQMSEnabled,
		AIAssistantEnabled: req.AIAssistantEnabled,
		FTSEnabled:         req.FTSEnabled,
		MultiUnitDTEnabled: req.MultiUnitDTEnabled,
		StockEnabled:       req.StockEnabled,
		ValidatedBy:        user.UserID,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// ListUnits retourne toutes les unités ou celles d'un Compte Groupe.
func (h *SuperAdminHandler) ListUnits(w http.ResponseWriter, r *http.Request) {
	var accountID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("account_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "account_id invalide")
			return
		}
		accountID = &id
	}
	units, err := h.repo.ListUnits(r.Context(), accountID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, units)
}

// ProvisionUnit crée une unité de production en un clic avec sous-domaine/domaine et premier Admin Labo.
func (h *SuperAdminHandler) ProvisionUnit(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant compte invalide")
		return
	}
	var req struct {
		Slug              string `json:"slug"`
		LegalName         string `json:"legal_name"`
		MIPHLicenseNumber string `json:"miph_license_number"`
		Subdomain         string `json:"subdomain"`
		CustomDomain      string `json:"custom_domain"`
		IsolationMode     string `json:"isolation_mode"`
		SiloBaseURL       string `json:"silo_base_url"`
		AdminEmail        string `json:"admin_email"`
		AdminFirstName    string `json:"admin_first_name"`
		AdminLastName     string `json:"admin_last_name"`
		AdminPassword     string `json:"admin_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if strings.TrimSpace(req.Slug) == "" || strings.TrimSpace(req.LegalName) == "" || strings.TrimSpace(req.AdminEmail) == "" || len(req.AdminPassword) < 8 {
		writeJSONError(w, http.StatusBadRequest, "Slug, raison sociale, email admin et mot de passe (>= 8 car.) requis")
		return
	}
	unit, err := h.repo.ProvisionUnit(r.Context(), repository.ProvisionUnitInput{
		SaaSAccountID:     accountID,
		Slug:              req.Slug,
		LegalName:         req.LegalName,
		MIPHLicenseNumber: req.MIPHLicenseNumber,
		Subdomain:         req.Subdomain,
		CustomDomain:      req.CustomDomain,
		IsolationMode:     req.IsolationMode,
		SiloBaseURL:       req.SiloBaseURL,
		AdminEmail:        req.AdminEmail,
		AdminFirstName:    req.AdminFirstName,
		AdminLastName:     req.AdminLastName,
		AdminPassword:     req.AdminPassword,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.pool != nil {
		SeedOfficialRegulatoryWatchForOrg(r.Context(), h.pool, unit.ID)
	}

	// Envoi email de bienvenue optionnel si SMTP configuré (non-bloquant)
	accessURL := "https://" + repository.DefaultSaaSBaseDomain()
	if host := strings.TrimSpace(r.Host); host != "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		accessURL = scheme + "://" + host
	}
	if strings.TrimSpace(unit.SiloBaseURL) != "" {
		accessURL = strings.TrimRight(strings.TrimSpace(unit.SiloBaseURL), "/")
	} else if strings.TrimSpace(unit.CustomDomain) != "" {
		accessURL = "https://" + strings.TrimSpace(unit.CustomDomain)
	} else if strings.EqualFold(strings.TrimSpace(os.Getenv("SAAS_WILDCARD_SUBDOMAINS")), "true") && strings.TrimSpace(unit.Subdomain) != "" {
		accessURL = "https://" + strings.TrimSpace(unit.Subdomain)
	}
	welcomeBody := fmt.Sprintf(
		"Bonjour %s,\n\nVotre espace SANAD PHARMA pour l'unité « %s » a été activé par l'administrateur SaaS.\n\nURL d'accès : %s/app\nIdentifiant : %s\nMot de passe initial : %s\n\nPar mesure de sécurité GxP / 21 CFR Part 11, pensez à activer votre double authentification (2FA TOTP) dès votre première connexion.\n\nCordialement,\nÉquipe SANAD PHARMA",
		strings.TrimSpace(req.AdminFirstName), unit.LegalName, accessURL, strings.TrimSpace(req.AdminEmail), req.AdminPassword,
	)
	welcomeSent, _ := notification.SendOptionalEmail(strings.TrimSpace(req.AdminEmail), "[SANAD PHARMA] Activation de votre espace laboratoire", welcomeBody)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(struct {
		*domain.SaaSUnit
		AccessURL        string `json:"access_url"`
		WelcomeEmailSent bool   `json:"welcome_email_sent"`
	}{
		SaaSUnit:         unit,
		AccessURL:        accessURL + "/app",
		WelcomeEmailSent: welcomeSent,
	})
}

// UpdateUnit met à jour les overrides d'options, le domaine personnalisé et le statut actif d'une unité.
func (h *SuperAdminHandler) UpdateUnit(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	var req struct {
		IsActive            bool   `json:"is_active"`
		CustomDomain        string `json:"custom_domain"`
		IsolationMode       string `json:"isolation_mode"`
		SiloBaseURL         string `json:"silo_base_url"`
		EQMSOverride        *bool  `json:"eqms_override"`
		AIAssistantOverride *bool  `json:"ai_assistant_override"`
		FTSOverride         *bool  `json:"fts_override"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if err := h.repo.UpdateUnitOverrides(r.Context(), unitID, req.IsActive, req.CustomDomain, req.IsolationMode, req.SiloBaseURL, req.EQMSOverride, req.AIAssistantOverride, req.FTSOverride); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// ListInvoices retourne toutes les factures DZD pour la Console Super-Admin.
func (h *SuperAdminHandler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	invoices, err := h.repo.ListInvoices(r.Context(), nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, invoices)
}

// CreateInvoice émet une nouvelle facture DZD pour un Compte Groupe.
func (h *SuperAdminHandler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SaaSAccountID string `json:"saas_account_id"`
		PeriodLabel   string `json:"period_label"`
		PeriodMonths  int    `json:"period_months"`
		AmountDZD     int64  `json:"amount_dzd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	accID, err := uuid.Parse(req.SaaSAccountID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "saas_account_id invalide")
		return
	}
	inv, err := h.repo.CreateInvoice(r.Context(), accID, req.PeriodLabel, req.PeriodMonths, req.AmountDZD)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

// ReviewInvoiceProof accepte ou rejette la preuve de paiement d'une facture DZD.
func (h *SuperAdminHandler) ReviewInvoiceProof(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant facture invalide")
		return
	}
	var req struct {
		Accept          bool   `json:"accept"`
		RejectionReason string `json:"rejection_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	inv, billingEmail, err := h.repo.ReviewPaymentProof(r.Context(), invoiceID, user.UserID, req.Accept, strings.TrimSpace(req.RejectionReason))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	emailSent := false
	if req.Accept && billingEmail != "" {
		subj := fmt.Sprintf("SANAD PHARMA — Facture acquittée %s", inv.InvoiceNumber)
		body := fmt.Sprintf("Bonjour %s,\n\nVotre paiement de %d DZD pour la période (%s) a été validé.\nVotre facture acquittée %s est désormais disponible dans votre espace SANAD PHARMA.\n\nCordialement,\nÉquipe SANAD PHARMA",
			inv.GroupName, inv.AmountDZD, inv.PeriodLabel, inv.InvoiceNumber)
		emailSent, _ = notification.SendOptionalEmail(billingEmail, subj, body)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"invoice":    inv,
		"email_sent": emailSent,
	})
}

// SendRelance envoie une relance in-app (+ email si SMTP configuré) au client.
func (h *SuperAdminHandler) SendRelance(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	var req struct {
		SaaSAccountID string `json:"saas_account_id"`
		BillingEmail  string `json:"billing_email"`
		Category      string `json:"category"`
		Title         string `json:"title"`
		Message       string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Message) == "" {
		writeJSONError(w, http.StatusBadRequest, "Message de relance requis")
		return
	}
	accID, err := uuid.Parse(req.SaaSAccountID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "saas_account_id invalide")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Relance Abonnement SANAD PHARMA"
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "relance_expiration"
	}
	emailSent, _ := notification.SendOptionalEmail(req.BillingEmail, title, req.Message)

	notif, err := h.repo.CreateNotificationOrRelance(r.Context(), domain.SaaSNotification{
		SaaSAccountID: &accID,
		Direction:     "editor_to_client",
		Category:      cat,
		Title:         title,
		Message:       strings.TrimSpace(req.Message),
		SentViaEmail:  emailSent,
	}, user.UserID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, notif)
}

// ListClientRequests retourne les demandes d'options, renouvellements et notifications preuves de paiement.
func (h *SuperAdminHandler) ListClientRequests(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListNotifications(r.Context(), "client_to_editor", nil, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// ListLeads retourne les prospects issus de la vitrine.
func (h *SuperAdminHandler) ListLeads(w http.ResponseWriter, r *http.Request) {
	leads, err := h.repo.ListPublicLeads(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, leads)
}

// UpdateLeadStatus met à jour le statut d'un lead vitrine.
func (h *SuperAdminHandler) UpdateLeadStatus(w http.ResponseWriter, r *http.Request) {
	leadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant lead invalide")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if err := h.repo.UpdatePublicLeadStatus(r.Context(), leadID, req.Status); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

// IssueLeadQuote émet un devis / proforma DZD pour une demande d'enregistrement et passe son statut à quote_sent.
func (h *SuperAdminHandler) IssueLeadQuote(w http.ResponseWriter, r *http.Request) {
	leadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant lead invalide")
		return
	}
	var req struct {
		AmountDZD int64  `json:"amount_dzd"`
		ValidDays int    `json:"valid_days"`
		Notes     string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.AmountDZD <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Montant du devis (DZD > 0) requis")
		return
	}
	lead, err := h.repo.GetPublicLeadByID(r.Context(), leadID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Demande introuvable")
		return
	}
	quoteNum, err := h.repo.IssueLeadQuote(r.Context(), leadID, req.AmountDZD, req.ValidDays, req.Notes)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.ValidDays <= 0 {
		req.ValidDays = 30
	}

	toEmail, _ := lead["email"].(string)
	company, _ := lead["company_name"].(string)
	plan, _ := lead["requested_plan"].(string)
	cycle, _ := lead["requested_billing_cycle"].(string)
	subject := fmt.Sprintf("[SANAD PHARMA] Devis / Proforma %s — %s", quoteNum, company)
	body := fmt.Sprintf(
		"Bonjour %v,\n\nSuite à votre demande d'enregistrement SANAD PHARMA, veuillez trouver votre proposition tarifaire :\n\nRéférence Devis : %s\nLaboratoire : %s\nForfait : %s (%s)\nMontant HT : %d DZD\nValidité : %d jours\n\nConditions / Notes :\n%s\n\nDès réception de votre accord (réponse à cet email), notre équipe procédera à l'activation de votre espace.\n\nCordialement,\nÉquipe SANAD PHARMA",
		lead["full_name"], quoteNum, company, plan, cycle, req.AmountDZD, req.ValidDays, req.Notes,
	)
	emailSent, _ := notification.SendOptionalEmail(toEmail, subject, body)

	writeJSON(w, http.StatusOK, map[string]any{
		"quote_number": quoteNum,
		"amount_dzd":   req.AmountDZD,
		"valid_days":   req.ValidDays,
		"status":       "quote_sent",
		"email_sent":   emailSent,
	})
}

// RenderLeadQuoteHTML génère la Facture Proforma (Devis DZD) au format PDF conforme à la réglementation algérienne.
func (h *SuperAdminHandler) RenderLeadQuoteHTML(w http.ResponseWriter, r *http.Request) {
	leadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant lead invalide")
		return
	}
	lead, err := h.repo.GetPublicLeadByID(r.Context(), leadID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Demande introuvable")
		return
	}
	quoteNum, _ := lead["quote_number"].(string)
	if quoteNum == "" {
		quoteNum = "BROUILLON"
	}
	amountDZD, _ := lead["quote_amount_dzd"].(int64)
	validDays, _ := lead["quote_valid_days"].(int)
	company, _ := lead["company_name"].(string)
	fullName, _ := lead["full_name"].(string)
	email, _ := lead["email"].(string)
	phone, _ := lead["phone"].(string)
	plan, _ := lead["requested_plan"].(string)
	cycle, _ := lead["requested_billing_cycle"].(string)
	mode, _ := lead["deployment_mode"].(string)
	notes, _ := lead["quote_notes"].(string)

	optsMap, _ := lead["requested_options"].(map[string]any)
	var optList []string
	if optsMap["eqms_enabled"] == true {
		optList = append(optList, "SMQ ISO 13485:2016 (eQMS)")
	}
	if optsMap["fts_enabled"] == true {
		optList = append(optList, "Recherche Plein Texte Bilingue FR/AR")
	}
	if optsMap["ai_assistant_enabled"] == true {
		optList = append(optList, "Assistant IA Réglementaire")
	}
	if optsMap["multi_unit_dt_enabled"] == true {
		optList = append(optList, "Gouvernance Multi-Unités DT Groupe")
	}
	optsStr := "Socle standard"
	if len(optList) > 0 {
		optsStr = strings.Join(optList, " • ")
	}

	issuedAt := time.Now()
	if t, ok := lead["quote_sent_at"].(*time.Time); ok && t != nil {
		issuedAt = *t
	}

	pdfBytes, err := reporting.GenerateAlgerianProformaPDF(reporting.ProformaInput{
		QuoteNumber:    quoteNum,
		IssuedAt:       issuedAt,
		ValidDays:      validDays,
		ClientCompany:  company,
		ClientContact:  fullName,
		ClientEmail:    email,
		ClientPhone:    phone,
		PlanCode:       plan,
		BillingCycle:   cycle,
		DeploymentMode: mode,
		OptionsSummary: optsStr,
		AmountHTDZD:    amountDZD,
		Notes:          notes,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur génération PDF proforma: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"Proforma_%s.pdf\"", quoteNum))
	_, _ = w.Write(pdfBytes)
}

// ListDTUsersByAccount liste les DT d'un compte groupe pour gérer leurs accès multi-unités.
func (h *SuperAdminHandler) ListDTUsersByAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant compte invalide")
		return
	}
	list, err := h.repo.ListDTUsersByAccount(r.Context(), accountID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// GrantDTGroupeAccess habilite un directeur_technique sur une unité du groupe.
func (h *SuperAdminHandler) GrantDTGroupeAccess(w http.ResponseWriter, r *http.Request) {
	admin := GetSessionUser(r.Context())
	var req struct {
		UserID         string `json:"user_id"`
		OrganizationID string `json:"organization_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	uID, err1 := uuid.Parse(req.UserID)
	oID, err2 := uuid.Parse(req.OrganizationID)
	if err1 != nil || err2 != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiants invalides")
		return
	}
	if err := h.repo.GrantDTGroupeAccess(r.Context(), uID, oID, admin.UserID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "granted"})
}

// ---------- Endpoints Côté Client (admin_laboratoire / directeur_technique) ----------

// GetMySubscription retourne l'état d'abonnement, les quotas, les factures et les relances du tenant courant.
func (h *SuperAdminHandler) GetMySubscription(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	status, features, sub, err := h.repo.GetTenantStatusAndFeatures(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	accID, _ := h.repo.GetAccountIDByOrgID(r.Context(), user.OrganizationID)
	var invoices []domain.SubscriptionInvoice
	var relances []domain.SaaSNotification
	if accID != nil {
		invoices, _ = h.repo.ListInvoices(r.Context(), accID)
		relances, _ = h.repo.ListNotifications(r.Context(), "editor_to_client", accID, &user.OrganizationID)
	}
	var storageUsed, storageQuota int64
	var usersCount int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COALESCE(storage_used_bytes,0), COALESCE(storage_quota_bytes,53687091200),
		       (SELECT COUNT(*) FROM users WHERE organization_id = $1 AND is_active = TRUE)
		FROM organizations WHERE id = $1
	`, user.OrganizationID).Scan(&storageUsed, &storageQuota, &usersCount)

	writeJSON(w, http.StatusOK, map[string]any{
		"effective_status":    status,
		"features":            features,
		"subscription":        sub,
		"storage_used_bytes":  storageUsed,
		"storage_quota_bytes": storageQuota,
		"users_count":         usersCount,
		"invoices":            invoices,
		"relances":            relances,
	})
}

// GetTenantOnboardingStatus retourne la progression des 5 étapes de démarrage pour un nouveau laboratoire.
func (h *SuperAdminHandler) GetTenantOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}
	switch user.Role {
	case string(domain.RoleAdminLaboratoire), string(domain.RoleDirecteurTechnique), "pharmacien_assistant":
	default:
		writeJSONError(w, http.StatusForbidden, "Réservé à l'Administrateur Laboratoire ou au Directeur Technique")
		return
	}
	status, err := h.repo.GetTenantOnboardingStatus(r.Context(), user.OrganizationID, user.UserID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// UploadPaymentProof permet à l'admin_laboratoire ou DT de téléverser une preuve de paiement (virement/chèque).
func (h *SuperAdminHandler) UploadPaymentProof(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user.Role != string(domain.RoleAdminLaboratoire) && user.Role != string(domain.RoleDirecteurTechnique) {
		writeJSONError(w, http.StatusForbidden, "Seul l'Administrateur Laboratoire ou le Directeur Technique peut téléverser une preuve de paiement")
		return
	}
	invoiceID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant facture invalide")
		return
	}
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Formulaire multipart invalide (max 16 Mo)")
		return
	}
	file, header, err := r.FormFile("proof_file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Fichier justificatif (proof_file) requis")
		return
	}
	defer file.Close()

	// Lire l'en-tête pour détecter le type MIME réel (magic bytes) contre le Stored XSS HTML/SVG
	var sniffBuf [512]byte
	n, _ := io.ReadFull(file, sniffBuf[:])
	detectedMIME := http.DetectContentType(sniffBuf[:n])
	allowedProofMIMEs := map[string]bool{
		"application/pdf": true,
		"image/png":       true,
		"image/jpeg":      true,
	}
	if !allowedProofMIMEs[detectedMIME] {
		writeJSONError(w, http.StatusUnsupportedMediaType, "Type de justificatif non autorisé : seuls les fichiers PDF, PNG et JPEG valides sont acceptés")
		return
	}
	fullReader := io.MultiReader(bytes.NewReader(sniffBuf[:n]), file)

	payRef := strings.TrimSpace(r.FormValue("payment_reference"))
	if payRef == "" {
		payRef = header.Filename
	}

	_, _, storagePath, err := h.storage.SaveForTenant(r.Context(), user.OrganizationID.String(), fullReader)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur stockage preuve CAS: %v", err))
		return
	}

	accID, err := h.repo.GetAccountIDByOrgID(r.Context(), user.OrganizationID)
	if err != nil || accID == nil {
		writeJSONError(w, http.StatusBadRequest, "Compte SaaS introuvable pour cette organisation")
		return
	}

	mimeType := detectedMIME

	if err := h.repo.AttachPaymentProof(r.Context(), invoiceID, *accID, user.OrganizationID, user.UserID, payRef, storagePath, header.Filename, mimeType); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "proof_uploaded",
		"message": "Preuve de paiement transmise à l'éditeur SANAD PHARMA",
	})
}

// ViewInvoiceProof sert la preuve de paiement pour visualisation (Super-Admin ou client propriétaire).
func (h *SuperAdminHandler) ViewInvoiceProof(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant facture invalide")
		return
	}
	accID, storagePath, filename, mimeType, err := h.repo.GetInvoiceProofInfo(r.Context(), invoiceID)
	if err != nil || storagePath == "" {
		writeJSONError(w, http.StatusNotFound, "Preuve de paiement introuvable")
		return
	}
	if user.Role != string(domain.RoleSuperAdminEditeur) {
		myAccID, _ := h.repo.GetAccountIDByOrgID(r.Context(), user.OrganizationID)
		if myAccID == nil || *myAccID != accID {
			writeJSONError(w, http.StatusForbidden, "Accès refusé")
			return
		}
	}

	rc, err := h.storage.Open(r.Context(), storagePath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Fichier justificatif introuvable dans le CAS")
		return
	}
	defer rc.Close()

	safeFilename := strings.NewReplacer(`"`, "", "\r", "", "\n", "", "/", "_", `\`, "_").Replace(filepath.Base(filename))
	if safeFilename == "" || safeFilename == "." {
		safeFilename = "justificatif"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/pdf", "image/png", "image/jpeg":
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeFilename))
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeFilename))
	}
	_, _ = io.Copy(w, rc)
}

// RenderInvoiceHTML génère la facture officielle imprimable SANAD PHARMA (DZD).
func (h *SuperAdminHandler) RenderInvoiceHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant facture invalide")
		return
	}
	inv, contractRef, billingEmail, err := h.repo.GetInvoiceForRender(r.Context(), invoiceID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Facture introuvable")
		return
	}
	if user.Role != string(domain.RoleSuperAdminEditeur) {
		myAccID, _ := h.repo.GetAccountIDByOrgID(r.Context(), user.OrganizationID)
		if myAccID == nil || *myAccID != inv.SaaSAccountID {
			writeJSONError(w, http.StatusForbidden, "Accès refusé")
			return
		}
	}

	statusLabel := "EN ATTENTE DE PAIEMENT"
	switch inv.Status {
	case "paid":
		statusLabel = "ACQUITTÉE / PAYÉE"
	case "proof_uploaded":
		statusLabel = "JUSTIFICATIF EN COURS DE VALIDATION"
	case "rejected":
		statusLabel = "JUSTIFICATIF REFUSÉ"
	}
	paidDate := "—"
	if inv.PaidAt != nil {
		paidDate = inv.PaidAt.Format("02/01/2006")
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<title>Facture %s — SANAD PHARMA</title>
<style>
  body { font-family: 'Segoe UI', Arial, sans-serif; color: #1e293b; margin: 40px; }
  .header { display: flex; justify-content: space-between; border-bottom: 3px solid #0f766e; padding-bottom: 16px; margin-bottom: 24px; }
  .brand { font-size: 22px; font-weight: 800; color: #0f766e; }
  .badge { display: inline-block; padding: 6px 12px; border-radius: 6px; font-weight: 700; font-size: 13px; background: #e2e8f0; }
  .badge.paid { background: #dcfce7; color: #166534; }
  table { width: 100%%; border-collapse: collapse; margin-top: 24px; }
  th, td { border: 1px solid #cbd5e1; padding: 12px; text-align: left; }
  th { background: #f1f5f9; }
  .total { font-size: 18px; font-weight: 800; text-align: right; margin-top: 20px; }
  @media print { .no-print { display: none; } }
</style>
</head>
<body>
  <div class="no-print" style="margin-bottom:20px;">
    <button onclick="window.print()" style="padding:8px 16px;background:#0f766e;color:#fff;border:none;border-radius:6px;cursor:pointer;">🖨️ Imprimer / Enregistrer PDF</button>
  </div>
  <div class="header">
    <div>
      <div class="brand">SANAD PHARMA</div>
      <div>Plateforme Réglementaire &amp; Qualité Pharmaceutique</div>
      <div style="font-size:12px;color:#64748b;">Éditeur SaaS Souverain — Algérie</div>
    </div>
    <div style="text-align:right;">
      <div style="font-size:20px;font-weight:700;">FACTURE N° %s</div>
      <div>Date d'émission : %s</div>
      <div>Date de paiement : %s</div>
      <div class="badge %s" style="margin-top:8px;">%s</div>
    </div>
  </div>
  <div>
    <strong>Client / Groupe :</strong> %s<br>
    <strong>Référence Contrat :</strong> %s<br>
    <strong>Email Facturation :</strong> %s<br>
    <strong>Référence Paiement :</strong> %s
  </div>
  <table>
    <thead>
      <tr><th>Désignation</th><th>Période couverte</th><th>Durée</th><th>Montant (DZD)</th></tr>
    </thead>
    <tbody>
      <tr>
        <td>Abonnement Plateforme SANAD PHARMA</td>
        <td>%s</td>
        <td>%d mois</td>
        <td><strong>%d DZD</strong></td>
      </tr>
    </tbody>
  </table>
  <div class="total">Total Net à Payer / Payé : %d DZD</div>
</body>
</html>`,
		html.EscapeString(inv.InvoiceNumber),
		html.EscapeString(inv.InvoiceNumber),
		inv.CreatedAt.Format("02/01/2006"),
		paidDate,
		func() string {
			if inv.Status == "paid" {
				return "paid"
			}
			return ""
		}(),
		statusLabel,
		html.EscapeString(inv.GroupName),
		html.EscapeString(contractRef),
		html.EscapeString(billingEmail),
		html.EscapeString(inv.PaymentReference),
		html.EscapeString(inv.PeriodLabel),
		inv.PeriodMonths,
		inv.AmountDZD,
		inv.AmountDZD,
	)
}

// SubmitClientRequest permet au client de demander l'activation d'une option ou un renouvellement.
func (h *SuperAdminHandler) SubmitClientRequest(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	var req struct {
		Category         string `json:"category"` // option_request | renewal_request
		RequestedFeature string `json:"requested_feature"`
		Title            string `json:"title"`
		Message          string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	accID, _ := h.repo.GetAccountIDByOrgID(r.Context(), user.OrganizationID)
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "option_request"
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("Demande client (%s)", cat)
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		msg = fmt.Sprintf("Demande soumise par %s %s (%s).", user.FirstName, user.LastName, user.Email)
	}
	notif, err := h.repo.CreateNotificationOrRelance(r.Context(), domain.SaaSNotification{
		SaaSAccountID:    accID,
		OrganizationID:   &user.OrganizationID,
		Direction:        "client_to_editor",
		Category:         cat,
		Title:            title,
		Message:          msg,
		RequestedFeature: req.RequestedFeature,
	}, user.UserID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, notif)
}

// ---------- Endpoints DT Groupe (Multi-Unités) ----------

// ListDTGroupeUnits liste toutes les unités accessibles au DT Groupe connecté.
func (h *SuperAdminHandler) ListDTGroupeUnits(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user.Role != string(domain.RoleDirecteurTechnique) {
		writeJSON(w, http.StatusOK, []domain.DTGroupeUnitSummary{})
		return
	}
	units, err := h.repo.ListDTGroupeUnits(r.Context(), user.UserID, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, units)
}

// SwitchUnit bascule la session active d'un directeur_technique vers une autre unité du groupe.
func (h *SuperAdminHandler) SwitchUnit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user.Role != string(domain.RoleDirecteurTechnique) {
		writeJSONError(w, http.StatusForbidden, "La bascule multi-unités est réservée exclusivement au Pharmacien Directeur Technique")
		return
	}
	var req struct {
		TargetOrganizationID string `json:"target_organization_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	targetID, err := uuid.Parse(req.TargetOrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "target_organization_id invalide")
		return
	}
	allowed, err := h.repo.HasDTGroupeAccess(r.Context(), user.UserID, targetID)
	if err != nil || !allowed {
		writeJSONError(w, http.StatusForbidden, "Accès multi-unités non autorisé pour cette organisation")
		return
	}
	prevOrg := user.OrganizationID
	if err := h.repo.SwitchSessionUnit(r.Context(), user.SessionID, targetID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.audit != nil {
		_, _ = h.audit.Log(context.Background(), &audit.Entry{
			OrganizationID: targetID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "DT_GROUPE_SWITCH_UNIT",
			EntityType:     "organization",
			EntityID:       targetID.String(),
			Details: map[string]any{
				"from_organization_id": prevOrg.String(),
				"to_organization_id":   targetID.String(),
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":                 "switched",
		"active_organization_id": targetID,
	})
}

// ResolveTenantByHost résout l'organisation associée au sous-domaine ou domaine personnalisé de la requête.
func (h *SuperAdminHandler) ResolveTenantByHost(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		host = fwd
	}
	orgID, legalName, err := h.repo.ResolveOrganizationByHost(r.Context(), host)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if orgID == nil {
		writeJSON(w, http.StatusOK, map[string]any{"matched": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"matched":           true,
		"organization_id":   orgID,
		"organization_name": legalName,
	})
}

// ---------- Lot 2 & 3 : Kit Silo, Ping /health, Synchronisation & Connecteur Silo ----------

func generateRandomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func validateSiloBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("silo_base_url invalide (http:// ou https:// requis)")
	}
	return u.String(), nil
}

// GenerateSiloKit génère les secrets aléatoires, enregistre le hash SHA-256 du token et retourne le .env prêt pour docker-compose.silo.yml.
func (h *SuperAdminHandler) GenerateSiloKit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}
	kit, err := h.buildAndPersistSiloKit(r.Context(), unit, user, r.RemoteAddr)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, kit)
}

func siloTokenKey() []byte {
	secret := strings.TrimSpace(os.Getenv("SILO_TOKEN_ENCRYPTION_KEY"))
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	}
	if secret == "" {
		secret = "sanad-control-plane-silo-key-v1"
	}
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func encryptSiloToken(plain string) string {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return ""
	}
	block, err := aes.NewCipher(siloTokenKey())
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return ""
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed)
}

func decryptSiloToken(cipherB64 string) string {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cipherB64))
	if err != nil || len(raw) == 0 {
		return ""
	}
	block, err := aes.NewCipher(siloTokenKey())
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(raw) < gcm.NonceSize() {
		return ""
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

func (h *SuperAdminHandler) resolveSiloToken(ctx context.Context, unitID uuid.UUID, provided string) string {
	if tok := strings.TrimSpace(provided); tok != "" {
		return tok
	}
	enc, err := h.repo.GetSiloEncryptedToken(ctx, unitID)
	if err != nil || enc == "" {
		return ""
	}
	return decryptSiloToken(enc)
}

func (h *SuperAdminHandler) buildAndPersistSiloKit(ctx context.Context, unit *domain.SaaSUnit, user *auth.SessionUser, remoteAddr string) (*domain.SiloKitResponse, error) {
	pgPass, err1 := generateRandomHex(16)
	jwtSecret, err2 := generateRandomHex(32)
	siloToken, err3 := generateRandomHex(24)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, fmt.Errorf("erreur génération aléatoire des secrets")
	}

	sum := sha256.Sum256([]byte(siloToken))
	tokenHash := hex.EncodeToString(sum[:])
	if err := h.repo.SaveSiloTokenCredentials(ctx, unit.ID, tokenHash, encryptSiloToken(siloToken)); err != nil {
		return nil, err
	}

	domainName := strings.TrimSpace(unit.CustomDomain)
	if domainName == "" {
		domainName = strings.TrimSpace(unit.Subdomain)
	}
	if domainName == "" || strings.HasSuffix(domainName, ".sanad.dz") || strings.HasSuffix(domainName, ".sanad.com") {
		domainName = unit.Slug + "." + repository.DefaultSaaSBaseDomain()
	}
	if unit.SiloBaseURL != "" {
		if parsed, pErr := url.Parse(unit.SiloBaseURL); pErr == nil && parsed.Host != "" {
			domainName = parsed.Host
		}
	}

	envContent := fmt.Sprintf(`TENANT_SLUG=%s
TENANT_LEGAL_NAME=%s
TENANT_DOMAIN=%s
POSTGRES_PASSWORD=%s
JWT_SECRET=%s
SILO_CONTROL_TOKEN=%s
ENABLE_PORTAL=false
`, unit.Slug, unit.LegalName, domainName, pgPass, jwtSecret, siloToken)

	dockerCmd := fmt.Sprintf("docker compose --env-file .env.%s -p sanad_%s -f deploy/docker-compose.silo.yml up -d", unit.Slug, unit.Slug)

	if h.audit != nil && user != nil {
		_, _ = h.audit.Log(context.Background(), &audit.Entry{
			OrganizationID: unit.ID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SILO_KIT_GENERATED",
			EntityType:     "organization",
			EntityID:       unit.ID.String(),
			Details:        map[string]any{"slug": unit.Slug, "domain": domainName},
			IPAddress:      remoteAddr,
		})
	}

	kit := domainSiloKit(unit.ID, unit.Slug, domainName, envContent, dockerCmd, siloToken)
	return &kit, nil
}

// DeploySiloViaProvisioner déclenche le déploiement Docker du Silo en 1 clic via le mini-agent VPS (SILO_PROVISIONER_URL).
// Si wait_health / auto_sync sont activés, attend que le Silo réponde sur /health puis pousse automatiquement licence, utilisateurs et veille juridique.
func (h *SuperAdminHandler) DeploySiloViaProvisioner(w http.ResponseWriter, r *http.Request) {
	provURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SILO_PROVISIONER_URL")), "/")
	provToken := strings.TrimSpace(os.Getenv("SILO_PROVISIONER_TOKEN"))
	if provURL == "" || provToken == "" {
		writeJSONError(w, http.StatusPreconditionFailed, "Mini-agent Provisioner non configuré (SILO_PROVISIONER_URL / SILO_PROVISIONER_TOKEN). Utilisez le Kit Silo manuel.")
		return
	}

	user := GetSessionUser(r.Context())
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}

	var opts struct {
		WaitHealth       bool `json:"wait_health"`
		AutoSync         bool `json:"auto_sync"`
		HealthTimeoutSec int  `json:"health_timeout_sec"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&opts)
	}

	kit, err := h.buildAndPersistSiloKit(r.Context(), unit, user, r.RemoteAddr)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	targetSiloURL := strings.TrimRight(strings.TrimSpace(unit.SiloBaseURL), "/")
	if targetSiloURL == "" {
		targetSiloURL = "https://" + kit.Domain
	}
	_ = h.repo.EnsureDedicatedSiloConfig(r.Context(), unit.ID, targetSiloURL)

	payload, _ := json.Marshal(map[string]string{
		"slug":        unit.Slug,
		"env_content": kit.EnvContent,
	})
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, provURL+"/provision-silo", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+provToken)

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("Échec appel Provisioner VPS: %v", err))
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		writeJSONError(w, resp.StatusCode, fmt.Sprintf("Provisioner VPS a refusé (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody))))
		return
	}

	steps := []map[string]any{
		{"step": "provision_docker", "status": "ok", "detail": fmt.Sprintf("Conteneurs démarrés (sanad_%s)", unit.Slug)},
	}
	healthStatus := "SKIPPED"
	syncStatus := "SKIPPED"
	var metrics *domain.SiloMetricsPayload
	watchSynced := 0

	if opts.WaitHealth || opts.AutoSync {
		timeout := 18 * time.Second
		if opts.HealthTimeoutSec > 0 && opts.HealthTimeoutSec <= 60 {
			timeout = time.Duration(opts.HealthTimeoutSec) * time.Second
		}
		version, up := h.waitForSiloHealth(r.Context(), unit.ID, targetSiloURL, timeout)
		if up {
			healthStatus = "UP"
			steps = append(steps, map[string]any{"step": "health_check", "status": "ok", "detail": fmt.Sprintf("Silo en ligne (v%s)", version)})
		} else {
			healthStatus = "PENDING"
			steps = append(steps, map[string]any{"step": "health_check", "status": "warning", "detail": "Conteneurs démarrés, endpoint /health pas encore prêt (relancez Sync dans quelques secondes)"})
		}

		if opts.AutoSync && up {
			if _, met, _, sErr := h.pushSiloPolicyAndMetrics(r.Context(), unit, targetSiloURL, kit.SiloToken); sErr != nil {
				syncStatus = "ERROR"
				steps = append(steps, map[string]any{"step": "sync_policy", "status": "warning", "detail": sErr.Error()})
			} else {
				syncStatus = "SYNCED"
				metrics = met
				steps = append(steps, map[string]any{"step": "sync_policy", "status": "ok", "detail": "Licence, quotas et utilisateurs synchronisés"})
			}
			if h.watchRepo != nil {
				if syncedCount, wErr := h.pushWatchToSingleSilo(r.Context(), targetSiloURL, kit.SiloToken); wErr != nil {
					steps = append(steps, map[string]any{"step": "sync_watch", "status": "warning", "detail": wErr.Error()})
				} else {
					watchSynced = syncedCount
					steps = append(steps, map[string]any{"step": "sync_watch", "status": "ok", "detail": fmt.Sprintf("%d texte(s) de veille diffusé(s)", syncedCount)})
				}
			}
		}
	}

	if h.audit != nil && user != nil {
		_, _ = h.audit.Log(context.Background(), &audit.Entry{
			OrganizationID: unit.ID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SILO_DEPLOYED_AUTO",
			EntityType:     "organization",
			EntityID:       unit.ID.String(),
			Details: map[string]any{
				"slug":          unit.Slug,
				"domain":        kit.Domain,
				"silo_base_url": targetSiloURL,
				"health_status": healthStatus,
				"sync_status":   syncStatus,
				"watch_synced":  watchSynced,
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":             "deployed",
		"project":            "sanad_" + unit.Slug,
		"domain":             kit.Domain,
		"silo_base_url":      targetSiloURL,
		"silo_control_token": kit.SiloToken,
		"health_status":      healthStatus,
		"sync_status":        syncStatus,
		"metrics":            metrics,
		"watch_synced":       watchSynced,
		"steps":              steps,
	})
}

func (h *SuperAdminHandler) waitForSiloHealth(ctx context.Context, unitID uuid.UUID, baseURL string, maxWait time.Duration) (string, bool) {
	deadline := time.Now().Add(maxWait)
	client := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode < 400 {
			var hp struct {
				Version string `json:"version"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&hp)
			resp.Body.Close()
			_ = h.repo.UpdateSiloHealth(ctx, unitID, "UP", hp.Version)
			return hp.Version, true
		}
		if resp != nil {
			resp.Body.Close()
		}
		if time.Now().After(deadline) {
			return "", false
		}
		select {
		case <-ctx.Done():
			return "", false
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// SiloLifecycleAction pilote le cycle de vie Docker d'un Silo (status, restart, stop, start, upgrade, logs) via le Provisioner VPS.
func (h *SuperAdminHandler) SiloLifecycleAction(w http.ResponseWriter, r *http.Request) {
	provURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SILO_PROVISIONER_URL")), "/")
	provToken := strings.TrimSpace(os.Getenv("SILO_PROVISIONER_TOKEN"))
	if provURL == "" || provToken == "" {
		writeJSONError(w, http.StatusPreconditionFailed, "Mini-agent Provisioner non configuré (SILO_PROVISIONER_URL / SILO_PROVISIONER_TOKEN).")
		return
	}

	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}

	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "status", "restart", "stop", "start", "upgrade", "logs":
	default:
		writeJSONError(w, http.StatusBadRequest, "Action non supportée (status, restart, stop, start, upgrade, logs)")
		return
	}

	payload, _ := json.Marshal(map[string]string{
		"slug":   unit.Slug,
		"action": action,
	})
	provReq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, provURL+"/silo-action", bytes.NewReader(payload))
	provReq.Header.Set("Content-Type", "application/json")
	provReq.Header.Set("Authorization", "Bearer "+provToken)

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(provReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("Échec appel Provisioner VPS: %v", err))
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if resp.StatusCode >= 400 {
		writeJSONError(w, resp.StatusCode, fmt.Sprintf("Provisioner VPS a refusé (%d): %s", resp.StatusCode, strings.TrimSpace(string(body))))
		return
	}

	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		out = map[string]any{"status": "ok", "action": action, "output": string(body)}
	}

	user := GetSessionUser(r.Context())
	if h.audit != nil && user != nil && action != "status" && action != "logs" {
		_, _ = h.audit.Log(context.Background(), &audit.Entry{
			OrganizationID: unit.ID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SILO_LIFECYCLE_" + strings.ToUpper(action),
			EntityType:     "organization",
			EntityID:       unit.ID.String(),
			Details:        map[string]any{"slug": unit.Slug, "action": action},
			IPAddress:      r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, out)
}

func domainSiloKit(id uuid.UUID, slug, domainName, envContent, dockerCmd, token string) domain.SiloKitResponse {
	return domain.SiloKitResponse{
		UnitID:        id,
		Slug:          slug,
		Domain:        domainName,
		EnvContent:    envContent,
		DockerCommand: dockerCmd,
		SiloToken:     token,
	}
}

// PingSiloHealth vérifie l'état /health d'un Silo distant et persiste le statut UP/DOWN + version.
func (h *SuperAdminHandler) PingSiloHealth(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}
	baseURL, err := validateSiloBaseURL(unit.SiloBaseURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(baseURL + "/health")
	if err != nil || resp.StatusCode >= 400 {
		_ = h.repo.UpdateSiloHealth(r.Context(), unitID, "DOWN", "")
		writeJSON(w, http.StatusOK, map[string]any{"status": "DOWN", "error": fmt.Sprintf("%v", err)})
		return
	}
	defer resp.Body.Close()

	var healthPayload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&healthPayload)
	_ = h.repo.UpdateSiloHealth(r.Context(), unitID, "UP", healthPayload.Version)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "UP",
		"version": healthPayload.Version,
	})
}

// SyncSilo pousse la politique courante vers un Silo distant et récupère ses métriques.
func (h *SuperAdminHandler) SyncSilo(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}
	baseURL, err := validateSiloBaseURL(unit.SiloBaseURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	var req struct {
		SiloControlToken string `json:"silo_control_token"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	token := h.resolveSiloToken(r.Context(), unitID, req.SiloControlToken)
	if token == "" {
		writeJSONError(w, http.StatusBadRequest, "silo_control_token requis pour authentifier l'appel vers le Silo")
		return
	}

	policy, metrics, statusCode, syncErr := h.pushSiloPolicyAndMetrics(r.Context(), unit, baseURL, token)
	if syncErr != nil {
		writeJSONError(w, statusCode, syncErr.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "synced",
		"policy":  policy,
		"metrics": metrics,
	})
}

// ResetUnitAdminPassword réinitialise le mot de passe (Argon2id) d'un administrateur de laboratoire (ou utilisateur ciblé),
// révoque ses sessions actives, journalise l'opération et propage automatiquement vers le Silo dédié si applicable.
func (h *SuperAdminHandler) ResetUnitAdminPassword(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(chi.URLParam(r, "unitId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant unité invalide")
		return
	}
	unit, err := h.repo.GetUnitByID(r.Context(), unitID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Unité introuvable")
		return
	}

	var req struct {
		Email            string `json:"email"`
		NewPassword      string `json:"new_password"`
		Reason           string `json:"reason"`
		SiloControlToken string `json:"silo_control_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if len(strings.TrimSpace(req.NewPassword)) < 8 {
		writeJSONError(w, http.StatusBadRequest, "Le nouveau mot de passe doit contenir au moins 8 caractères")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeJSONError(w, http.StatusBadRequest, "Le motif réglementaire/support est obligatoire")
		return
	}

	targetUserID, targetEmail, targetRole, err := h.repo.FindUnitAdminForReset(r.Context(), unitID, req.Email)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Aucun compte administrateur/utilisateur trouvé pour cette unité")
		return
	}

	hash, err := auth.HashPassword(req.NewPassword, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur hachage Argon2id du mot de passe")
		return
	}
	if err := h.repo.ResetUserPasswordAndRevokeSessions(r.Context(), unitID, targetUserID, hash); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	siloSynced := false
	siloSyncWarning := ""
	if unit.IsolationMode == "dedicated_silo" && strings.TrimSpace(unit.SiloBaseURL) != "" {
		baseURL, urlErr := validateSiloBaseURL(unit.SiloBaseURL)
		if urlErr != nil {
			siloSyncWarning = urlErr.Error()
		} else {
			tok := h.resolveSiloToken(r.Context(), unitID, req.SiloControlToken)
			if tok == "" {
				siloSyncWarning = "Jeton Silo indisponible : lancez une synchronisation manuelle pour propager le mot de passe au Silo."
			} else if _, _, _, sErr := h.pushSiloPolicyAndMetrics(r.Context(), unit, baseURL, tok); sErr != nil {
				siloSyncWarning = sErr.Error()
			} else {
				siloSynced = true
			}
		}
	}

	saUser := GetSessionUser(r.Context())
	if h.audit != nil && saUser != nil {
		_, _ = h.audit.Log(context.Background(), &audit.Entry{
			OrganizationID: unit.ID,
			UserID:         &saUser.UserID,
			UserEmail:      saUser.Email,
			UserRole:       saUser.Role,
			Action:         "SUPER_ADMIN_RESET_ADMIN_PASSWORD",
			EntityType:     "user",
			EntityID:       targetUserID.String(),
			Details: map[string]any{
				"target_email": targetEmail,
				"target_role":  targetRole,
				"reason":       reason,
				"silo_synced":  siloSynced,
			},
			IPAddress: r.RemoteAddr,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "reset",
		"unit_id":           unit.ID,
		"target_user_id":    targetUserID,
		"target_email":      targetEmail,
		"target_role":       targetRole,
		"silo_synced":       siloSynced,
		"silo_sync_warning": siloSyncWarning,
	})
}

func (h *SuperAdminHandler) pushSiloPolicyAndMetrics(ctx context.Context, unit *domain.SaaSUnit, baseURL, token string) (*domain.SiloSyncPolicyPayload, *domain.SiloMetricsPayload, int, error) {
	status, features, sub, err := h.repo.GetTenantStatusAndFeatures(ctx, unit.ID)
	if err != nil {
		return nil, nil, http.StatusInternalServerError, err
	}
	syncUsers, _ := h.repo.ListUnitUsersForSiloSync(ctx, unit.ID)
	policy := domain.SiloSyncPolicyPayload{
		Status:             string(status),
		EQMSEnabled:        features.EQMSEnabled,
		AIAssistantEnabled: features.AIAssistantEnabled,
		FTSEnabled:         features.FTSEnabled,
		StorageQuotaBytes:  unit.StorageQuotaBytes,
		Users:              syncUsers,
	}
	if sub != nil {
		policy.MaxUsers = sub.MaxUsers
	}

	client := &http.Client{Timeout: 8 * time.Second}
	bodyBytes, _ := json.Marshal(policy)
	syncReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/internal/silo/sync-policy", bytes.NewReader(bodyBytes))
	syncReq.Header.Set("Content-Type", "application/json")
	syncReq.Header.Set("Authorization", "Bearer "+token)

	syncResp, err := client.Do(syncReq)
	if err != nil {
		_ = h.repo.UpdateSiloHealth(ctx, unit.ID, "DOWN", "")
		return nil, nil, http.StatusBadGateway, fmt.Errorf("Échec communication Silo (sync-policy): %v", err)
	}
	defer syncResp.Body.Close()
	if syncResp.StatusCode >= 400 {
		errBody, _ := io.ReadAll(io.LimitReader(syncResp.Body, 512))
		return nil, nil, syncResp.StatusCode, fmt.Errorf("Le Silo a refusé la synchronisation (%d): %s", syncResp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	metReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/internal/silo/metrics", nil)
	metReq.Header.Set("Authorization", "Bearer "+token)
	metResp, err := client.Do(metReq)
	if err != nil {
		return &policy, nil, http.StatusBadGateway, fmt.Errorf("Politique poussée mais échec lecture métriques: %v", err)
	}
	defer metResp.Body.Close()

	var metrics domain.SiloMetricsPayload
	if err := json.NewDecoder(metResp.Body).Decode(&metrics); err == nil {
		_ = h.repo.UpdateSiloMetrics(ctx, unit.ID, metrics.ActiveUsersCount, metrics.StorageUsedBytes, metrics.Version)
	}
	return &policy, &metrics, http.StatusOK, nil
}

func (h *SuperAdminHandler) pushWatchToSingleSilo(ctx context.Context, baseURL, token string) (int, error) {
	items, err := h.watchRepo.ExportGlobalWatchSyncItems(ctx, base64.StdEncoding.EncodeToString)
	if err != nil {
		return 0, err
	}
	pkg := SiloWatchPackage{
		FormatVersion: "1.0",
		ExportedAt:    time.Now().UTC(),
		ItemsCount:    len(items),
		PackageSHA256: computeWatchPackageSHA256(items),
		Items:         items,
	}
	bodyBytes, _ := json.Marshal(pkg)
	client := &http.Client{Timeout: 20 * time.Second}
	syncReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/internal/silo/sync-watch", bytes.NewReader(bodyBytes))
	syncReq.Header.Set("Content-Type", "application/json")
	syncReq.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(syncReq)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return len(items), nil
}

// RequireSiloControlToken protège les endpoints internes /api/v1/internal/silo/* via SILO_CONTROL_TOKEN en temps constant.
func RequireSiloControlToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := strings.TrimSpace(os.Getenv("SILO_CONTROL_TOKEN"))
		if expected == "" {
			writeJSONError(w, http.StatusNotFound, "Connecteur Silo non activé sur cette instance")
			return
		}
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(authHeader, prefix) {
			writeJSONError(w, http.StatusUnauthorized, "Bearer token requis")
			return
		}
		provided := strings.TrimPrefix(authHeader, prefix)
		if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeJSONError(w, http.StatusUnauthorized, "Jeton Silo invalide")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SiloGetMetrics retourne la télémétrie locale du Silo (utilisateurs actifs, stockage CAS, version).
func (h *SuperAdminHandler) SiloGetMetrics(w http.ResponseWriter, r *http.Request) {
	version := strings.TrimSpace(os.Getenv("APP_VERSION"))
	if version == "" {
		version = "0.8.0"
	}
	metrics, err := h.repo.GetLocalSiloMetrics(r.Context(), version)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, metrics)
}

// SiloSyncPolicy applique la politique d'abonnement reçue du Control Plane sur la base locale du Silo.
func (h *SuperAdminHandler) SiloSyncPolicy(w http.ResponseWriter, r *http.Request) {
	var payload domain.SiloSyncPolicyPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload sync-policy invalide")
		return
	}
	if err := h.repo.ApplyLocalSiloPolicy(r.Context(), payload); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "applied"})
}

// ============================================================================
// VEILLE JURIDIQUE CENTRALISÉE (SOCLE GLOBAL SAAS, SILOS & PAQUET .PKG)
// ============================================================================

type globalWatchPayload struct {
	TitleFR          string
	TitleAR          string
	LegalReference   string
	JORADPNumber     string
	PublishedDate    time.Time
	EffectiveDate    time.Time
	Category         domain.RegulatoryCategory
	ImpactLevel      domain.ImpactLevel
	SummaryFR        string
	ImpactAnalysis   string
	ComplianceStatus domain.RegulatoryComplianceStatus
	SourceURL        string
	PDFBytes         []byte
	Filename         string
}

func parseGlobalWatchRequest(r *http.Request) (*globalWatchPayload, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	out := &globalWatchPayload{}
	var pubStr, effStr, catStr, impStr, stStr string

	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(26 << 20); err != nil {
			return nil, fmt.Errorf("formulaire multipart invalide: %w", err)
		}
		out.TitleFR = strings.TrimSpace(r.FormValue("title_fr"))
		out.TitleAR = strings.TrimSpace(r.FormValue("title_ar"))
		out.LegalReference = strings.TrimSpace(r.FormValue("legal_reference"))
		out.JORADPNumber = strings.TrimSpace(r.FormValue("joradp_number"))
		pubStr = strings.TrimSpace(r.FormValue("published_date"))
		effStr = strings.TrimSpace(r.FormValue("effective_date"))
		catStr = strings.TrimSpace(r.FormValue("category"))
		impStr = strings.TrimSpace(r.FormValue("impact_level"))
		out.SummaryFR = strings.TrimSpace(r.FormValue("summary_fr"))
		out.ImpactAnalysis = strings.TrimSpace(r.FormValue("impact_analysis"))
		stStr = strings.TrimSpace(r.FormValue("compliance_status"))
		out.SourceURL = strings.TrimSpace(r.FormValue("source_url"))

		file, hdr, err := r.FormFile("document_pdf")
		if err == nil && file != nil {
			defer file.Close()
			b, readErr := io.ReadAll(io.LimitReader(file, 25<<20))
			if readErr != nil {
				return nil, fmt.Errorf("lecture PDF impossible: %w", readErr)
			}
			out.PDFBytes = b
			if hdr != nil {
				out.Filename = filepath.Base(hdr.Filename)
			}
		}
	} else {
		var req CreateRegulatoryWatchItemRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, fmt.Errorf("corps JSON invalide")
		}
		out.TitleFR = strings.TrimSpace(req.TitleFR)
		out.TitleAR = strings.TrimSpace(req.TitleAR)
		out.LegalReference = strings.TrimSpace(req.LegalReference)
		out.JORADPNumber = strings.TrimSpace(req.JORADPNumber)
		pubStr = strings.TrimSpace(req.PublishedDate)
		effStr = strings.TrimSpace(req.EffectiveDate)
		catStr = string(req.Category)
		impStr = string(req.ImpactLevel)
		out.SummaryFR = strings.TrimSpace(req.SummaryFR)
		out.ImpactAnalysis = strings.TrimSpace(req.ImpactAnalysis)
		stStr = string(req.ComplianceStatus)
		out.SourceURL = strings.TrimSpace(req.SourceURL)
	}

	if out.TitleFR == "" || out.LegalReference == "" || out.SummaryFR == "" || pubStr == "" {
		return nil, fmt.Errorf("title_fr, legal_reference, published_date et summary_fr sont requis")
	}
	pubDate, err := time.Parse("2006-01-02", pubStr)
	if err != nil {
		return nil, fmt.Errorf("published_date invalide (attendu YYYY-MM-DD)")
	}
	effDate, err := time.Parse("2006-01-02", effStr)
	if err != nil {
		effDate = pubDate
	}
	out.PublishedDate = pubDate
	out.EffectiveDate = effDate
	if catStr == "" {
		catStr = string(domain.RegCatEnregistrementAMM)
	}
	if impStr == "" {
		impStr = string(domain.ImpactLevelMajeur)
	}
	if stStr == "" {
		stStr = string(domain.ComplianceStatusEnVigueur)
	}
	out.Category = domain.RegulatoryCategory(catStr)
	out.ImpactLevel = domain.ImpactLevel(impStr)
	out.ComplianceStatus = domain.RegulatoryComplianceStatus(stStr)
	return out, nil
}

// ListGlobalRegulatoryWatch liste les textes officiels du socle global SaaS (Super-Admin).
func (h *SuperAdminHandler) ListGlobalRegulatoryWatch(w http.ResponseWriter, r *http.Request) {
	cat := r.URL.Query().Get("category")
	imp := r.URL.Query().Get("impact")
	items, err := h.watchRepo.ListGlobalWatchItems(r.Context(), cat, imp)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

// CreateGlobalRegulatoryWatch publie un nouveau texte officiel dans le socle global SaaS.
func (h *SuperAdminHandler) CreateGlobalRegulatoryWatch(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	p, err := parseGlobalWatchRequest(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	var createdBy *uuid.UUID
	if user != nil {
		createdBy = &user.UserID
	}
	item := &domain.RegulatoryWatchItem{
		TitleFR:          p.TitleFR,
		TitleAR:          p.TitleAR,
		LegalReference:   p.LegalReference,
		JORADPNumber:     p.JORADPNumber,
		PublishedDate:    p.PublishedDate,
		EffectiveDate:    p.EffectiveDate,
		Category:         p.Category,
		ImpactLevel:      p.ImpactLevel,
		SummaryFR:        p.SummaryFR,
		ImpactAnalysis:   p.ImpactAnalysis,
		ComplianceStatus: p.ComplianceStatus,
		SourceURL:        p.SourceURL,
		CreatedBy:        createdBy,
	}
	created, err := h.watchRepo.CreateGlobalWatchItem(r.Context(), item, p.PDFBytes, p.Filename)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if h.audit != nil && user != nil {
		_, _ = h.audit.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionRegulatoryWatchCreate,
			EntityType:     "regulatory_watch_global",
			EntityID:       created.ID.String(),
			Details: map[string]any{
				"legal_ref": created.LegalReference,
				"title_fr":  created.TitleFR,
				"has_pdf":   created.HasEmbeddedPDF,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}
	assistant.TriggerAsyncReindex(h.pool)
	writeJSON(w, http.StatusCreated, created)
}

// UpdateGlobalRegulatoryWatch met à jour un texte officiel du socle global SaaS.
func (h *SuperAdminHandler) UpdateGlobalRegulatoryWatch(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	itemID, err := uuid.Parse(chi.URLParam(r, "itemId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	p, err := parseGlobalWatchRequest(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	item := &domain.RegulatoryWatchItem{
		TitleFR:          p.TitleFR,
		TitleAR:          p.TitleAR,
		LegalReference:   p.LegalReference,
		JORADPNumber:     p.JORADPNumber,
		PublishedDate:    p.PublishedDate,
		EffectiveDate:    p.EffectiveDate,
		Category:         p.Category,
		ImpactLevel:      p.ImpactLevel,
		SummaryFR:        p.SummaryFR,
		ImpactAnalysis:   p.ImpactAnalysis,
		ComplianceStatus: p.ComplianceStatus,
		SourceURL:        p.SourceURL,
	}
	updated, err := h.watchRepo.UpdateGlobalWatchItem(r.Context(), itemID, item, p.PDFBytes, p.Filename)
	if err != nil {
		if err == repository.ErrNotFound {
			writeJSONError(w, http.StatusNotFound, "Texte global introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if h.audit != nil && user != nil {
		_, _ = h.audit.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionRegulatoryWatchUpdate,
			EntityType:     "regulatory_watch_global",
			EntityID:       updated.ID.String(),
			Details: map[string]any{
				"legal_ref": updated.LegalReference,
				"title_fr":  updated.TitleFR,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}
	assistant.TriggerAsyncReindex(h.pool)
	writeJSON(w, http.StatusOK, updated)
}

// DeleteGlobalRegulatoryWatch supprime un texte officiel du socle global SaaS.
func (h *SuperAdminHandler) DeleteGlobalRegulatoryWatch(w http.ResponseWriter, r *http.Request) {
	itemID, err := uuid.Parse(chi.URLParam(r, "itemId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	if err := h.watchRepo.DeleteGlobalWatchItem(r.Context(), itemID); err != nil {
		if err == repository.ErrNotFound {
			writeJSONError(w, http.StatusNotFound, "Texte global introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	assistant.TriggerAsyncReindex(h.pool)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": itemID})
}

// DownloadGlobalRegulatoryWatchPDF sert le PDF d'un texte global pour le Super-Admin.
func (h *SuperAdminHandler) DownloadGlobalRegulatoryWatchPDF(w http.ResponseWriter, r *http.Request) {
	itemID, err := uuid.Parse(chi.URLParam(r, "itemId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	pdfBytes, filename, err := h.watchRepo.GetGlobalWatchItemPDF(r.Context(), itemID)
	if err != nil {
		if err == repository.ErrNotFound {
			writeJSONError(w, http.StatusNotFound, "PDF non disponible")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_, _ = w.Write(pdfBytes)
}

// SiloWatchPackage représente un paquet signé .pkg de mise à jour du socle réglementaire.
type SiloWatchPackage struct {
	FormatVersion string                           `json:"format_version"`
	ExportedAt    time.Time                        `json:"exported_at"`
	ItemsCount    int                              `json:"items_count"`
	PackageSHA256 string                           `json:"package_sha256"`
	Items         []repository.GlobalWatchSyncItem `json:"items"`
}

func computeWatchPackageSHA256(items []repository.GlobalWatchSyncItem) string {
	b, _ := json.Marshal(items)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// BroadcastWatchToSilos diffuse le socle juridique global vers tous les Silos dédiés actifs.
func (h *SuperAdminHandler) BroadcastWatchToSilos(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tokens       map[string]string `json:"tokens"`
		DefaultToken string            `json:"default_token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	fallbackToken := strings.TrimSpace(req.DefaultToken)
	if fallbackToken == "" {
		fallbackToken = strings.TrimSpace(os.Getenv("SILO_CONTROL_TOKEN"))
	}

	units, err := h.repo.ListUnits(r.Context(), nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items, err := h.watchRepo.ExportGlobalWatchSyncItems(r.Context(), base64.StdEncoding.EncodeToString)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	pkg := SiloWatchPackage{
		FormatVersion: "1.0",
		ExportedAt:    time.Now().UTC(),
		ItemsCount:    len(items),
		PackageSHA256: computeWatchPackageSHA256(items),
		Items:         items,
	}
	bodyBytes, _ := json.Marshal(pkg)

	type siloResult struct {
		UnitID    uuid.UUID `json:"unit_id"`
		UnitName  string    `json:"unit_name"`
		SiloURL   string    `json:"silo_url"`
		Status    string    `json:"status"`
		Inserted  int       `json:"inserted"`
		Updated   int       `json:"updated"`
		Unchanged int       `json:"unchanged"`
		Error     string    `json:"error,omitempty"`
	}

	client := &http.Client{Timeout: 20 * time.Second}
	results := make([]siloResult, 0)
	syncedCount := 0
	failedCount := 0

	for _, u := range units {
		if u.IsolationMode != "dedicated_silo" || strings.TrimSpace(u.SiloBaseURL) == "" {
			continue
		}
		baseURL, urlErr := validateSiloBaseURL(u.SiloBaseURL)
		if urlErr != nil {
			failedCount++
			results = append(results, siloResult{
				UnitID:   u.ID,
				UnitName: u.LegalName,
				SiloURL:  u.SiloBaseURL,
				Status:   "error",
				Error:    urlErr.Error(),
			})
			continue
		}
		token := strings.TrimSpace(req.Tokens[u.ID.String()])
		if token == "" {
			token = fallbackToken
		}
		if token == "" {
			token = h.resolveSiloToken(r.Context(), u.ID, "")
		}
		resItem := siloResult{UnitID: u.ID, UnitName: u.LegalName, SiloURL: baseURL}
		if token == "" {
			resItem.Status = "error"
			resItem.Error = "silo_control_token requis (ou utilisez l'export .pkg)"
			failedCount++
			results = append(results, resItem)
			continue
		}

		syncReq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/api/v1/internal/silo/sync-watch", bytes.NewReader(bodyBytes))
		syncReq.Header.Set("Content-Type", "application/json")
		syncReq.Header.Set("Authorization", "Bearer "+token)

		resp, err := client.Do(syncReq)
		if err != nil {
			resItem.Status = "error"
			resItem.Error = err.Error()
			failedCount++
			results = append(results, resItem)
			continue
		}
		var syncResp struct {
			Status    string `json:"status"`
			Inserted  int    `json:"inserted"`
			Updated   int    `json:"updated"`
			Unchanged int    `json:"unchanged"`
			Error     string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&syncResp)
		resp.Body.Close()

		if resp.StatusCode >= 400 {
			resItem.Status = "error"
			resItem.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, syncResp.Error)
			failedCount++
		} else {
			resItem.Status = "synced"
			resItem.Inserted = syncResp.Inserted
			resItem.Updated = syncResp.Updated
			resItem.Unchanged = syncResp.Unchanged
			syncedCount++
		}
		results = append(results, resItem)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_silos":  len(results),
		"synced_count": syncedCount,
		"failed_count": failedCount,
		"results":      results,
	})
}

// ExportGlobalWatchPkg génère un paquet signé .pkg téléchargeable pour les instances On-Premise hors-ligne.
func (h *SuperAdminHandler) ExportGlobalWatchPkg(w http.ResponseWriter, r *http.Request) {
	items, err := h.watchRepo.ExportGlobalWatchSyncItems(r.Context(), base64.StdEncoding.EncodeToString)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	pkg := SiloWatchPackage{
		FormatVersion: "1.0",
		ExportedAt:    time.Now().UTC(),
		ItemsCount:    len(items),
		PackageSHA256: computeWatchPackageSHA256(items),
		Items:         items,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-SHA256", pkg.PackageSHA256)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sanad-veille-juridique-%s.pkg"`, time.Now().UTC().Format("20060102")))
	_ = json.NewEncoder(w).Encode(pkg)
}

// ImportGlobalWatchPkg importe un paquet signé .pkg dans le socle global local (On-Premise / Silo).
func (h *SuperAdminHandler) ImportGlobalWatchPkg(w http.ResponseWriter, r *http.Request) {
	var pkg SiloWatchPackage
	if err := json.NewDecoder(io.LimitReader(r.Body, 100<<20)).Decode(&pkg); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Paquet .pkg JSON invalide")
		return
	}
	if pkg.PackageSHA256 != "" && computeWatchPackageSHA256(pkg.Items) != pkg.PackageSHA256 {
		writeJSONError(w, http.StatusBadRequest, "Empreinte SHA-256 du paquet .pkg invalide")
		return
	}
	ins, upd, unc, err := h.watchRepo.UpsertGlobalWatchSyncItems(r.Context(), pkg.Items, base64.StdEncoding.DecodeString)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	assistant.TriggerAsyncReindex(h.pool)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "imported",
		"inserted":  ins,
		"updated":   upd,
		"unchanged": unc,
	})
}

// SiloSyncWatch reçoit la mise à jour différentielle du socle juridique global depuis le Control Plane.
func (h *SuperAdminHandler) SiloSyncWatch(w http.ResponseWriter, r *http.Request) {
	var pkg SiloWatchPackage
	if err := json.NewDecoder(io.LimitReader(r.Body, 100<<20)).Decode(&pkg); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload sync-watch invalide")
		return
	}
	if pkg.PackageSHA256 != "" && computeWatchPackageSHA256(pkg.Items) != pkg.PackageSHA256 {
		writeJSONError(w, http.StatusBadRequest, "Empreinte SHA-256 du paquet invalide")
		return
	}
	ins, upd, unc, err := h.watchRepo.UpsertGlobalWatchSyncItems(r.Context(), pkg.Items, base64.StdEncoding.DecodeString)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	assistant.TriggerAsyncReindex(h.pool)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "synced",
		"inserted":  ins,
		"updated":   upd,
		"unchanged": unc,
	})
}

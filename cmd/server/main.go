package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"homolog/internal/api"
	"homolog/internal/assistant"
	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
	"homolog/internal/storage"
	"homolog/web"
)

func main() {
	log.Println("==================================================================")
	log.Println("  SANAD PHARMA - Plateforme Réglementaire ANPP & GED Pharmaceutique")
	log.Println("  Version 0.7 - Hébergement Hybride (On-Premise & Cloud SaaS)     ")
	log.Println("==================================================================")

	cfg := config.Load()
	log.Printf("[Config] Mode de déploiement : %s", cfg.DeploymentMode)
	log.Printf("[Config] Port d'écoute : %d", cfg.Port)

	// 1. Initialisation du stockage de fichiers (CAS dédupliqué SHA-256)
	localStorage, err := storage.NewLocalCASStorage(cfg.StoragePath)
	if err != nil {
		log.Fatalf("[FATAL] Échec d'initialisation du stockage : %v", err)
	}
	var storageProvider storage.StorageProvider = localStorage
	var encStorage *storage.EncryptedCASStorage
	var encKeyResolver *storage.DBEnvelopeKeyResolver
	log.Printf("[Stockage] Répertoire CAS local actif : %s", cfg.StoragePath)

	// 2. Connexion à PostgreSQL
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var db *database.DB
	var sessionManager *auth.SessionManager
	var auditService *audit.Service
	var authHandler *api.AuthHandler
	var adminHandler *api.AdminHandler
	var systemHandler *api.SystemHandler
	var pharmaHandler *api.PharmaHandler
	var settingsHandler *api.SettingsHandler
	var gedHandler *api.GEDHandler
	var dossierHandler *api.DossierHandler
	var deficiencyHandler *api.DeficiencyHandler
	var feeHandler *api.FeeHandler
	var submissionHandler *api.SubmissionHandler
	var appointmentHandler *api.AppointmentHandler
	var regulatoryWatchHandler *api.RegulatoryWatchHandler
	var setupHandler *api.SetupHandler
	var workflowHandler *api.WorkflowHandler
	var reportHandler *api.ReportHandler
	var variationHandler *api.VariationHandler
	var dmHandler *api.DMHandler
	var dmQMSHandler *api.DMQMSHandler
	var lotReleaseHandler *api.LotReleaseHandler
	var dmModHandler *api.DMModificationHandler
	var corpHandler *api.CorporateHandler
	var recallHandler *api.RecallHandler
	var pvHandler *api.PVHandler
	var scannerHandler *api.ScannerHandler
	var superAdminHandler *api.SuperAdminHandler
	var inspectionHandler *api.InspectionHandler
	var anppDraftHandler *api.ANPPDraftHandler
	var anppTemplateHandler *api.ANPPTemplateHandler
	var encryptionHandler *api.EncryptionHandler
	var assistantHandler *api.AssistantHandler
	var regulatoryFlagsHandler *api.RegulatoryFlagsHandler
	var extranetHandler *api.ExtranetHandler
	var inspectionRoomHandler *api.InspectionRoomHandler
	var regPackageHandler *api.RegPackageHandler
	var eqmsHandler *api.EQMSHandler
	var copilotHandler *api.CopilotHandler
	var stockHandler *api.StockHandler
	var onboardingImportHandler *api.OnboardingImportHandler

	db, err = database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Printf("[AVERTISSEMENT] Connexion PostgreSQL non disponible au démarrage : %v", err)
		log.Println("[INFO] Le serveur démarre en attente de la base de données (Setup / Diagnostics).")
	} else {
		defer db.Close()
		api.SetSignatureVerificationPool(db.Pool)

		// Jalon 2.12 : Chiffrement applicatif AES-256-GCM au repos (Enveloppe KEK/DEK par tenant)
		if cfg.IsProduction() {
			jwtSec := strings.TrimSpace(cfg.JWTSecret)
			if len(jwtSec) < 32 || strings.Contains(strings.ToLower(jwtSec), "dev-secret") || strings.Contains(strings.ToLower(jwtSec), "change-in-production") {
				log.Fatalf("[FATAL PSSI] JWT_SECRET faible ou par défaut interdit en production (APP_ENV=production)")
			}
		}
		if !strings.EqualFold(strings.TrimSpace(os.Getenv("STORAGE_ENCRYPTION_ENABLED")), "false") {
			rawMasterKey := strings.TrimSpace(os.Getenv("STORAGE_MASTER_KEY"))
			if rawMasterKey == "" {
				rawMasterKey = strings.TrimSpace(os.Getenv("JWT_SECRET"))
			}
			if rawMasterKey == "" {
				if cfg.IsProduction() {
					log.Fatalf("[FATAL PSSI] STORAGE_MASTER_KEY obligatoire en production lorsque le chiffrement au repos est actif")
				}
				rawMasterKey = "sanad-default-dev-storage-master-key-2026"
			}
			if masterKeyBytes, mkErr := storage.ParseMasterKey(rawMasterKey); mkErr == nil {
				if resolver, rErr := storage.NewDBEnvelopeKeyResolver(db.Pool, masterKeyBytes); rErr == nil {
					encKeyResolver = resolver
					encStorage = storage.NewEncryptedCASStorage(localStorage, resolver)
					storageProvider = encStorage
					log.Printf("[Stockage] Chiffrement AES-256-GCM au repos ACTIF (Enveloppe KEK/DEK, fp=%s)", resolver.MasterKeyFingerprint())
				}
			}
		}

		// Synchronisation inconditionnelle des 43 PDF officiels embarqués (19 Guidelines ANPP + 24 JORADP A4)
		database.SyncGuidelinePDFsToDB(ctx, db.Pool)

		skipDemoSeed := strings.TrimSpace(os.Getenv("SILO_CONTROL_TOKEN")) != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("SEED_DEMO_DATA")), "false")
		if skipDemoSeed {
			if err := api.EnsureCleanSiloOrganization(ctx, db.Pool, cfg.OnPremOrgSlug, cfg.OnPremOrgName); err != nil {
				log.Printf("[AVERTISSEMENT] Erreur initialisation organisation Silo vierge : %v", err)
			}
			api.SeedOfficialRegulatoryWatchForSlug(ctx, db.Pool, cfg.OnPremOrgSlug)
		} else {
			// Initialisation des données de démarrage (Labo principal + comptes DT/Admin)
			if err := api.SeedInitialData(ctx, db.Pool, cfg.OnPremOrgSlug, cfg.OnPremOrgName); err != nil {
				log.Printf("[AVERTISSEMENT] Erreur lors de l'initialisation des comptes : %v", err)
			}

			// Initialisation des documents modèles du Coffre-Fort GED (Jalon 1.4)
			api.SeedInitialGEDDocuments(ctx, db.Pool, storageProvider, cfg.OnPremOrgSlug)

			// Initialisation des dossiers réglementaires ANPP de démonstration (Jalon 1.5)
			api.SeedInitialDossiers(ctx, db.Pool, cfg.OnPremOrgSlug)
			api.SeedWorkflowPendingApprovals(ctx, db.Pool, cfg.OnPremOrgSlug)
			api.SeedWorkflowDTDelegations(ctx, db.Pool, cfg.OnPremOrgSlug)

			// Initialisation du Studio de Compléments ANPP & Traçabilité Délais (Jalon 1.7)
			api.SeedInitialDeficiencies(ctx, db.Pool, cfg.OnPremOrgSlug)

			// Initialisation des Bordereaux de Redevances BV1/BV2 (Jalon 1.7 Phase 2)
			api.SeedInitialPaymentSlips(ctx, db.Pool, cfg.OnPremOrgSlug)

			// Initialisation des Variations Post-AMM & Grouping (Jalon 2.4 - LD-DEPP07/V01)
			api.SeedInitialVariations(ctx, db.Pool, cfg.OnPremOrgSlug)

			// Initialisation de l'Homologation & Régularisation des Dispositifs Médicaux (Jalon 2.6 - Décret 20-324)
			api.SeedInitialDMData(ctx, db.Pool, storageProvider, cfg.OnPremOrgSlug)

			// Initialisation de la Veille Réglementaire & Séances ANPP (Jalon 1.7 Phase 4)
			api.SeedInitialRegulatoryWatchAndAppointments(ctx, db.Pool, cfg.OnPremOrgSlug)
		}

		sessionManager = auth.NewSessionManager(db.Pool, cfg.SessionExpiryMinutes, cfg.IdleTimeoutMinutes)
		auditService = audit.NewService(db.Pool)
		authHandler = api.NewAuthHandler(db.Pool, sessionManager, auditService, cfg)
		adminHandler = api.NewAdminHandler(db.Pool, sessionManager, auditService, cfg)
		systemHandler = api.NewSystemHandler(db.Pool, sessionManager, auditService, cfg).WithStorage(storageProvider)

		pharmaRepo := repository.NewPharmaRepository(db.Pool)
		pharmaHandler = api.NewPharmaHandler(pharmaRepo, auditService)

		gedRepo := repository.NewGEDRepository(db.Pool)
		gedHandler = api.NewGEDHandler(gedRepo, storageProvider, auditService, db.Pool)

		dossierRepo := repository.NewDossierRepository(db.Pool)
		dossierHandler = api.NewDossierHandler(dossierRepo, pharmaRepo, gedRepo, auditService, db.Pool).WithStorage(storageProvider)

		deficiencyRepo := repository.NewDeficiencyRepository(db.Pool)
		deficiencyHandler = api.NewDeficiencyHandler(deficiencyRepo, dossierRepo, auditService, db.Pool)

		feeRepo := repository.NewFeeRepository(db.Pool)
		feeHandler = api.NewFeeHandler(feeRepo, dossierRepo, auditService, db.Pool)

		submissionHandler = api.NewSubmissionHandler(dossierRepo, feeRepo, pharmaRepo, auditService)

		appointmentRepo := repository.NewAppointmentRepository(db.Pool)
		appointmentHandler = api.NewAppointmentHandler(appointmentRepo, dossierRepo, auditService)

		regulatoryWatchRepo := repository.NewRegulatoryWatchRepository(db.Pool)
		regulatoryWatchHandler = api.NewRegulatoryWatchHandler(regulatoryWatchRepo, auditService)

		setupHandler = api.NewSetupHandler(db.Pool, sessionManager, auditService, cfg)

		workflowRepo := repository.NewWorkflowRepository(db.Pool)
		workflowHandler = api.NewWorkflowHandler(workflowRepo, dossierRepo, auditService, db.Pool)
		reportHandler = api.NewReportHandler(dossierRepo, workflowRepo, pharmaRepo, auditService, db.Pool)

		settingsRepo := repository.NewSettingsRepository(db.Pool)
		settingsHandler = api.NewSettingsHandler(settingsRepo, auditService)

		varRepo := repository.NewVariationRepository(db.Pool)
		variationHandler = api.NewVariationHandler(varRepo, dossierRepo, auditService)

		corpRepo := repository.NewCorporateRepository(db.Pool)
		corpHandler = api.NewCorporateHandler(corpRepo, auditService)
		recallHandler = api.NewRecallHandler(db.Pool, auditService, gedRepo, storageProvider)
		pvHandler = api.NewPVHandler(db.Pool, auditService)
		scannerHandler = api.NewScannerHandler(db.Pool, auditService)
		inspectionHandler = api.NewInspectionHandler(db.Pool, auditService, gedRepo, storageProvider)
		anppDraftHandler = api.NewANPPDraftHandler(db.Pool, auditService)
		anppTemplateHandler = api.NewANPPTemplateHandler(db.Pool, auditService)

		dmRepo := repository.NewDMRepository(db.Pool)
		dmHandler = api.NewDMHandler(dmRepo, dossierRepo, auditService).WithGED(gedRepo, storageProvider)
		lotReleaseHandler = api.NewLotReleaseHandler(db.Pool, auditService, gedRepo, corpRepo, storageProvider)

		dmModRepo := repository.NewDMModificationRepository(db.Pool)
		dmModHandler = api.NewDMModificationHandler(dmModRepo, dmRepo, auditService)

		dmQMSRepo := repository.NewDMQMSRepository(db.Pool)
		dmQMSHandler = api.NewDMQMSHandler(dmQMSRepo, auditService)
		eqmsHandler = api.NewEQMSHandler(db.Pool, auditService, varRepo)
		if !skipDemoSeed {
			api.SeedDMQMSData(ctx, db.Pool)
		}

		superAdminHandler = api.NewSuperAdminHandler(db.Pool, storageProvider, auditService)
		encryptionHandler = api.NewEncryptionHandler(db.Pool, encStorage, encKeyResolver, auditService, string(cfg.DeploymentMode))
		assistantService := assistant.NewService(db.Pool, cfg.JWTSecret)
		assistantHandler = api.NewAssistantHandler(assistantService, auditService)
		regulatoryFlagsHandler = api.NewRegulatoryFlagsHandler(db.Pool, auditService)
		copilotHandler = api.NewCopilotHandler(db.Pool, auditService, gedRepo, storageProvider, []byte(cfg.JWTSecret))
		stockHandler = api.NewStockHandler(db.Pool, repository.NewSaaSRepository(db.Pool), auditService, cfg)
		onboardingImportHandler = api.NewOnboardingImportHandler(db.Pool, storageProvider, auditService)

		extranetRepo := repository.NewExtranetRepository(db.Pool)
		extranetHandler = api.NewExtranetHandler(extranetRepo, storageProvider, auditService)

		inspectionRoomRepo := repository.NewInspectionRoomRepository(db.Pool)
		inspectionRoomHandler = api.NewInspectionRoomHandler(inspectionRoomRepo, auditService)

		regPackageHandler = api.NewRegPackageHandler(db.Pool, auditService, cfg.JWTSecret).WithOnAppliedHook(func(bgCtx context.Context) {
			if _, err := assistantService.Reindex(bgCtx); err != nil {
				log.Printf("[SanadAssistant] Réindexation post-.pkg : %v", err)
			}
		})

		// Indexation asynchrone de la base documentaire Sanad Assistant (Jalon 3.10 — 43 PDF officiels + Guides SANAD)
		go func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer bgCancel()
			if _, err := assistantService.Reindex(bgCtx); err != nil {
				log.Printf("[SanadAssistant] Avertissement indexation démarrage : %v", err)
			}
		}()

		// Indexation rétroactive FTS (Jalon 2.8) des documents GED existants
		go func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer bgCancel()
			if count, err := repository.BackfillMissingFTSIndex(bgCtx, db.Pool, storageProvider); err == nil && count > 0 {
				log.Printf("[FTS Jalon 2.8] %d documents GED indexés avec succès (FR/AR).", count)
			}
		}()

		// Job de fond BPF : auto-libération des verrous de Check-out expirés (ALCOA+ "Timely")
		// Toutes les 5 minutes, les sections verrouillées depuis plus de 30 min sont libérées
		// avec entrée immuable dans l'audit trail de revue.
		go func() {
			const bailMinutes = 30
			const tickInterval = 5 * time.Minute
			ticker := time.NewTicker(tickInterval)
			defer ticker.Stop()
			log.Printf("[BailWatcher] Job d'auto-libération des verrous BPF démarré (bail=%dmin, intervalle=%v)", bailMinutes, tickInterval)
			for range ticker.C {
				jobCtx, jobCancel := context.WithTimeout(context.Background(), 30*time.Second)
				released, err := workflowRepo.ReleaseExpiredLocks(jobCtx, bailMinutes)
				jobCancel()
				if err != nil {
					log.Printf("[BailWatcher] Erreur lors de la libération des verrous expirés : %v", err)
				} else if len(released) > 0 {
					for _, item := range released {
						log.Printf("[BailWatcher] Verrou expiré libéré automatiquement — Section %s (bail dépassé depuis %s)",
							item.ItemCode, time.Since(item.LockedAt).Round(time.Second))
					}
				}
			}
		}()
	}

	// 3. Configuration du Routeur HTTP
	r := chi.NewRouter()

	// Initialisation du Sas d'Accès Confidentiel (Private Preview Gate & Multi-Prospects Jalon 2.15)
	gateHandler := api.NewGateHandler(cfg)
	var demoHandler *api.DemoHandler
	if db != nil {
		gateHandler.SetPool(db.Pool)
		demoHandler = api.NewDemoHandler(db.Pool, cfg, gateHandler)
	} else {
		demoHandler = api.NewDemoHandler(nil, cfg, gateHandler)
	}

	// Middlewares standards (SEC-03 : ne pas monter middleware.RealIP globalement afin d'empêcher l'usurpation d'IP / contournement rate-limiting ; getClientIP gère les proxys locaux de confiance)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	// DB-04 : timeout adaptatif par route (180s pour uploads/restore/LLM/silo, 60s pour API standard)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			d := 60 * time.Second
			p := r.URL.Path
			if strings.Contains(p, "/upload") || strings.Contains(p, "/backup/") ||
				strings.Contains(p, "/copilot/") || strings.Contains(p, "/assistant/") ||
				strings.Contains(p, "/silo-") || strings.Contains(p, "/import/") ||
				strings.Contains(p, "/reg-packages") {
				d = 180 * time.Second
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.Use(gateHandler.Middleware)
	r.Use(demoHandler.Middleware)

	// En-têtes de sécurité HTTP (Défense en profondeur / OWASP ASVS)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("X-XSS-Protection", "0")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=(self), payment=()")
			if api.IsRequestHTTPS(r) || (cfg != nil && cfg.IsProduction()) {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			if (cfg != nil && cfg.GateEnabled()) || !api.PortalEnabled(cfg) || strings.HasPrefix(r.URL.Path, "/app") || strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/verify/") {
				w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
			} else {
				w.Header().Set("X-Robots-Tag", "index, follow")
			}
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' https://api.bigdatacloud.net https://api.ipify.org; frame-src 'self'; frame-ancestors 'self'; object-src 'none'; base-uri 'self';")
			next.ServeHTTP(w, r)
		})
	})

	// CORS sécurisé (pas de wildcard *.homolog.dz ni localhost en production — SEC-11)
	corsOrigins := []string{"https://homolog.dz", "https://pharma.dzairdev.com"}
	if cfg == nil || !cfg.IsProduction() {
		corsOrigins = append([]string{"http://localhost:*", "http://127.0.0.1:*"}, corsOrigins...)
	}
	if allowed := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); allowed != "" {
		parts := strings.Split(allowed, ",")
		corsOrigins = make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				corsOrigins = append(corsOrigins, trimmed)
			}
		}
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   corsOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Client-Location", "X-Client-Public-IP", "X-Signature-Password", "X-Signature-TOTP"},
		ExposedHeaders:   []string{"Link", "X-Sanad-Seal", "X-Content-SHA256"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(api.NewCSRFOriginGuard(corsOrigins))

	// Portail SPA SANAD Pharma à la racine "/", Application GxP sous "/app" et Sas Démo dédié sous "/demo"
	r.Get("/", api.ServePortalOrRedirect(cfg, gateHandler))
	r.Get("/app", api.ServeApp(cfg, gateHandler))
	r.Get("/app/", api.ServeApp(cfg, gateHandler))
	r.Get("/demo", api.ServeDemoGate())
	r.Get("/demo/", api.ServeDemoGate())
	r.Get("/robots.txt", api.ServeRobotsTxt(cfg))
	r.Get("/sitemap.xml", api.ServeSitemapXML(cfg))

	// Présentation Commerciale Haute Fidélité (conditionnée à ENABLE_PITCH_DECK — SEC-08)
	r.Get("/presentation", func(w http.ResponseWriter, r *http.Request) {
		if cfg != nil && !cfg.PitchDeckEnabled() {
			http.NotFound(w, r)
			return
		}
		content, err := web.Files.ReadFile("presentation.html")
		if err != nil {
			http.Error(w, "Support de présentation introuvable", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(content)
	})
	r.Get("/pitch", func(w http.ResponseWriter, r *http.Request) {
		if cfg != nil && !cfg.PitchDeckEnabled() {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/presentation", http.StatusMovedPermanently)
	})

	// Favicon Caducée officiel Sanad Pharma
	r.Get("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		ico, err := web.Files.ReadFile("favicon.ico")
		if err == nil {
			w.Header().Set("Content-Type", "image/x-icon")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Write(ico)
			return
		}
		svgIco, err := web.Files.ReadFile("img/favicon-caducee.svg")
		if err == nil {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Write(svgIco)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Servir les assets statiques embarqués (css, js, img)
	staticFS := http.FileServer(http.FS(web.Files))
	noCacheWrapper := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			h.ServeHTTP(w, r)
		})
	}
	// Garde-fou Sas Partenaire : interdiction de télécharger le code source JS ou les rapports sans déverrouillage préalable
	gateAssetGuard := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg != nil && cfg.GateEnabled() && !gateHandler.IsUnlocked(r) {
				http.Error(w, "Accès refusé : Sas d'accès partenaire non déverrouillé", http.StatusForbidden)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	r.Handle("/css/*", noCacheWrapper(staticFS))
	r.Handle("/js/*", gateAssetGuard(noCacheWrapper(staticFS)))
	r.Handle("/portal/*", gateAssetGuard(noCacheWrapper(staticFS)))
	r.Handle("/img/*", staticFS)
	r.Handle("/reports/*", gateAssetGuard(noCacheWrapper(staticFS)))

	// Routes de diagnostic et d'état de santé (ARCH-01 : Ping DB réel + HTTP 503 si DB indisponible)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		dbStatus := "connected"
		httpCode := http.StatusOK
		appStatus := "ok"
		if db == nil || db.Pool == nil {
			dbStatus = "disconnected"
			appStatus = "degraded"
			httpCode = http.StatusServiceUnavailable
		} else {
			pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := db.Pool.Ping(pingCtx); err != nil {
				dbStatus = "disconnected"
				appStatus = "degraded"
				httpCode = http.StatusServiceUnavailable
			}
		}
		w.WriteHeader(httpCode)
		jsonResp := fmt.Sprintf(`{"status":"%s","mode":"%s","environment":"%s","dev_switcher_enabled":%t,"pitch_deck_enabled":%t,"database":"%s","time_utc":"%s","version":"0.7.0"}`,
			appStatus, cfg.DeploymentMode, cfg.Environment, cfg.DevSwitcherEnabled(), cfg.PitchDeckEnabled(), dbStatus, time.Now().UTC().Format(time.RFC3339))
		w.Write([]byte(jsonResp))
	})

	r.Get("/api/v1/system/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := fmt.Sprintf(`{
			"app": "Sanad Pharma",
			"version": "0.7.0",
			"deployment_mode": "%s",
			"environment": "%s",
			"dev_switcher_enabled": %t,
			"pitch_deck_enabled": %t,
			"org_slug": "%s",
			"org_name": "%s",
			"idle_timeout_min": %d,
			"max_upload_bytes": %d,
			"timestamp_utc": "%s"
		}`, cfg.DeploymentMode, cfg.Environment, cfg.DevSwitcherEnabled(), cfg.PitchDeckEnabled(), cfg.OnPremOrgSlug, cfg.OnPremOrgName, cfg.IdleTimeoutMinutes, cfg.MaxUploadSizeBytes, time.Now().UTC().Format(time.RFC3339))
		w.Write([]byte(resp))
	})

	// Routes du Sas d'Accès Confidentiel Partenaire (Private Preview Gate) & Statut Démo Protégée (Jalon 2.15)
	r.Get("/api/v1/gate/status", gateHandler.GetStatus)
	r.Post("/api/v1/gate/unlock", gateHandler.Unlock)
	r.Post("/api/v1/gate/lock", gateHandler.Lock)
	r.Get("/api/v1/auth/demo-status", demoHandler.GetDemoStatus)

	// Endpoint public de capture Démo / Contact / Pré-Onboarding (protégé par GateHandler si actif)
	var publicLeadHandler *api.PublicLeadHandler
	if db != nil {
		publicLeadHandler = api.NewPublicLeadHandler(db.Pool)
	} else {
		publicLeadHandler = api.NewPublicLeadHandler(nil)
	}
	leadRateLimiter := api.NewIPRateLimiter(10)
	r.With(leadRateLimiter).Post("/api/v1/public/lead", publicLeadHandler.SubmitLead)
	if superAdminHandler != nil {
		r.Get("/api/v1/public/tenant-by-host", superAdminHandler.ResolveTenantByHost)
		r.Route("/api/v1/internal/silo", func(ir chi.Router) {
			ir.Use(api.RequireSiloControlToken)
			ir.Get("/metrics", superAdminHandler.SiloGetMetrics)
			ir.Post("/sync-policy", superAdminHandler.SiloSyncPolicy)
			ir.Post("/sync-watch", superAdminHandler.SiloSyncWatch)
		})
	}

	// Routes API Authentification, 2FA, Signature DT et Audit Trail
	if setupHandler != nil {
		r.Get("/api/v1/setup/status", setupHandler.GetSetupStatus)
		r.Post("/api/v1/setup/initialize", setupHandler.InitializeInstance)
	}

	if authHandler != nil {
		loginRateLimiter := api.NewIPRateLimiter(20)
		r.With(loginRateLimiter).Post("/api/v1/auth/login", authHandler.Login)
		r.Post("/api/v1/auth/logout", authHandler.Logout)

		// Role Switcher de développement (Environnement non-production / Dev rapide)
		// Strictement gardé : ne s'enregistre que si cfg.DevSwitcherEnabled() est vrai (désactivé d'office en production)
		if adminHandler != nil && cfg.DevSwitcherEnabled() {
			r.Post("/api/v1/auth/dev-switch", adminHandler.DevSwitchRole)
		}

		// Routes protégées par session HttpOnly et RBAC (CDC Section 7.2 / Jalon 1.2)
		r.Group(func(protected chi.Router) {
			protected.Use(api.AuthMiddleware(sessionManager))
			protected.Get("/api/v1/auth/me", authHandler.Me)
			protected.Post("/api/v1/auth/reauth-sign", authHandler.ReauthSign)

			// Piste d'audit immuable (AUDIT_VIEW) & Vérification de chaîne SHA-256 (GXP-03)
			protected.With(api.RequirePermission(auditService, domain.PermAuditView)).Get("/api/v1/audit/logs", authHandler.GetAuditLogs)
			protected.With(api.RequirePermission(auditService, domain.PermAuditView)).Get("/api/v1/audit/verify-chain", authHandler.VerifyAuditChain)

			// Console Dédiée d'Administration Laboratoire & Matrice RBAC (USER_MANAGE)
			if adminHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Get("/api/v1/admin/users", adminHandler.ListUsers)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Post("/api/v1/admin/users", adminHandler.CreateUser)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Put("/api/v1/admin/users/{id}/role", adminHandler.UpdateUserRole)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Put("/api/v1/admin/users/{id}/status", adminHandler.UpdateUserStatus)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Post("/api/v1/admin/users/{id}/reset-password", adminHandler.ResetUserPassword)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Post("/api/v1/admin/users/{id}/reset-totp", adminHandler.ResetUserTOTP)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Put("/api/v1/admin/users/{id}/permissions", adminHandler.UpdateUserPermissions)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Delete("/api/v1/admin/users/{id}", adminHandler.DisallowDeleteUser)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Get("/api/v1/admin/roles", adminHandler.ListRoles)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Get("/api/v1/admin/permissions", adminHandler.ListPermissions)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Get("/api/v1/admin/organization", adminHandler.GetOrganizationSettings)
				protected.With(api.RequirePermission(auditService, domain.PermUserManage)).Put("/api/v1/admin/organization/settings", adminHandler.UpdateOrganizationSettings)
			}

			// Jalon 2.12 : Chiffrement GED AES-256-GCM, Rotation DEK & Clé Fragmentée Vérifiable 2-sur-3 (Feldman VSS)
			if encryptionHandler != nil {
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Get("/api/v1/admin/security/encryption-status", encryptionHandler.GetEncryptionStatus)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/rotate-key", encryptionHandler.RotateKey)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/encrypt-existing", encryptionHandler.EncryptExistingFiles)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/split-key/generate", encryptionHandler.GenerateShamirShares)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/split-key/verify", encryptionHandler.VerifyShamirShares)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/split-key/verify-single", encryptionHandler.VerifySingleShare)
				// Alias rétrocompatibles
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/shamir/generate", encryptionHandler.GenerateShamirShares)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Post("/api/v1/admin/security/shamir/verify", encryptionHandler.VerifyShamirShares)
			}

			// Settings Réglementaires, Institutionnels & Barèmes Découplés par Tenant (Jalon 2.3)
			if settingsHandler != nil {
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT, domain.PermRefEdit)).Get("/api/v1/admin/settings/regulatory", settingsHandler.ListTenantRegulatorySettings)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT, domain.PermRefEdit)).Get("/api/v1/admin/settings/regulatory/{key}/history", settingsHandler.GetTenantSettingHistory)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT, domain.PermRefEdit)).Put("/api/v1/admin/settings/regulatory/{key}", settingsHandler.UpdateTenantRegulatorySetting)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/admin/settings/regulatory/{key}/approve", settingsHandler.ApproveTenantRegulatorySetting)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/settings/regulatory", settingsHandler.ListTenantRegulatorySettings)
			}

			// Console Dédiée Administrateur Système & Maintenance IT (SYS_MAINT / PSSI)
			if systemHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Get("/api/v1/system/metrics", systemHandler.GetSystemMetrics)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Get("/api/v1/system/sessions", systemHandler.ListActiveSessions)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Delete("/api/v1/system/sessions/{id}", systemHandler.RevokeSession)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Post("/api/v1/system/sessions/emergency-lockdown", systemHandler.EmergencyLockdown)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Post("/api/v1/system/backup", systemHandler.TriggerBackup)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Post("/api/v1/system/verify-integrity", systemHandler.VerifyCASIntegrity)

				// Archive Universelle .homolog & Réversibilité BPF (Jalon 1.8)
				protected.With(api.RequireAnyPermission(auditService, domain.PermSysMaint, domain.PermDocApprovePDT)).Get("/api/v1/system/backup/export", systemHandler.ExportHomologArchive)
				protected.With(api.RequireAnyPermission(auditService, domain.PermSysMaint, domain.PermDocApprovePDT)).Post("/api/v1/system/backup/restore", systemHandler.RestoreHomologArchive)
			}

			// Référentiel Établissements, Sites & Produits (Jalon 1.3 - Guide ANPP 2025) — Bloqué en global pour auditeur_inspecteur
			if pharmaHandler != nil {
				protected.Group(func(refRouter chi.Router) {
					refRouter.Use(api.DenyRoles(domain.RoleAuditeurInspecteur))
					// Établissements
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/establishments", pharmaHandler.ListEstablishments)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/establishments", pharmaHandler.CreateEstablishment)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/establishments/{id}", pharmaHandler.GetEstablishment)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/establishments/{id}", pharmaHandler.UpdateEstablishment)

					// Sites intervenants (1.H.8)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/manufacturing-sites", pharmaHandler.ListManufacturingSites)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/manufacturing-sites", pharmaHandler.CreateManufacturingSite)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/manufacturing-sites/{id}", pharmaHandler.GetManufacturingSite)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/manufacturing-sites/{id}", pharmaHandler.UpdateManufacturingSite)

					// Médicaments (Princeps, Générique importé, Générique local)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medicines", pharmaHandler.ListMedicines)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/medicines", pharmaHandler.CreateMedicine)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medicines/{id}", pharmaHandler.GetMedicine)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/medicines/{id}", pharmaHandler.UpdateMedicine)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/medicines/{id}/archive", pharmaHandler.ArchiveMedicine)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Delete("/api/v1/medicines/{id}", pharmaHandler.ArchiveMedicine)

					// Dispositifs Médicaux (Décret 20-324 & Arrêté 10/05/2021)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medical-devices", pharmaHandler.ListMedicalDevices)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/medical-devices", pharmaHandler.CreateMedicalDevice)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medical-devices/{id}", pharmaHandler.GetMedicalDevice)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/medical-devices/{id}", pharmaHandler.UpdateMedicalDevice)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/medical-devices/{id}/archive", pharmaHandler.ArchiveMedicalDevice)
					refRouter.With(api.RequirePermission(auditService, domain.PermRefEdit)).Delete("/api/v1/medical-devices/{id}", pharmaHandler.ArchiveMedicalDevice)
				})
			}

			// Coffre-Fort GED Pharmaceutique (Jalon 1.4 - BPF & ALCOA+)
			if gedHandler != nil {
				// Taxonomie en 5 branches maîtresses
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/taxonomy", gedHandler.GetTaxonomy)

				// Documents & Versions
				protected.With(api.RequireFeatureFlag(db.Pool, "fts"), api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/search", gedHandler.SearchFullText)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/documents", gedHandler.ListDocuments)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocApprovePDT, domain.PermDossierCreate)).Post("/api/v1/ged/documents", gedHandler.CreateDocument)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/documents/{id}", gedHandler.GetDocument)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/documents/{id}/versions", gedHandler.GetDocumentVersions)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocApprovePDT, domain.PermDossierCreate)).Post("/api/v1/ged/documents/{id}/versions", gedHandler.UploadNewVersion)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/documents/{id}/download", gedHandler.DownloadVersion)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/ged/documents/{id}/preview-text", gedHandler.PreviewDocumentText)

				// Cycle de vie & Verrouillage
				protected.With(api.RequirePermission(auditService, domain.PermDocLockCheckout)).Post("/api/v1/ged/documents/{id}/checkout", gedHandler.CheckOut)
				protected.With(api.RequirePermission(auditService, domain.PermDocLockCheckout)).Post("/api/v1/ged/documents/{id}/cancel-checkout", gedHandler.CancelCheckOut)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocArchive)).Post("/api/v1/ged/documents/{id}/status", gedHandler.UpdateStatus)

				// Signature électronique officielle du Pharmacien Directeur Technique (PDT - 1.A.7) ou DT Intérimaire (Qualité & Production)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDocCheckReview)).Post("/api/v1/ged/documents/{id}/sign-dt", gedHandler.SignDocumentDT)
			}

			// Moteur de Dossiers ANPP & Checklists Dynamiques (Jalon 1.5 - Guide CTD Juillet 2025)
			if dossierHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers", dossierHandler.ListDossiers)
				protected.With(api.RequirePermission(auditService, domain.PermDossierCreate)).Post("/api/v1/dossiers", dossierHandler.CreateDossier)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}", dossierHandler.GetDossier)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/official-form", dossierHandler.DownloadOfficialDEPPForm)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker, domain.PermDocApprovePDT)).Put("/api/v1/dossiers/{id}/reliance", dossierHandler.UpdateDossierReliance)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocApprovePDT, domain.PermDossierCreate)).Post("/api/v1/dossiers/{id}/items/{itemId}/attach", dossierHandler.AttachDocument)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocApprovePDT, domain.PermDossierCreate)).Post("/api/v1/dossiers/{id}/items/{itemId}/detach", dossierHandler.DetachDocument)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/status", dossierHandler.UpdateItemStatus)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/sign-pdt", dossierHandler.SignPDT)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/status", dossierHandler.UpdateDossierStatus)

				// Équipe & Habilitations de Sécurité du Dossier (Need-to-Know & Secret Défense Industrielle)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/members", dossierHandler.ListMembers)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermUserManage)).Post("/api/v1/dossiers/{id}/members", dossierHandler.AssignMember)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermUserManage)).Delete("/api/v1/dossiers/{id}/members/{userId}", dossierHandler.RemoveMember)
			}

			// Studio de Compléments ANPP & Traçabilité des Réponses (Jalon 1.7)
			if deficiencyHandler != nil {
				// Liste et création de demandes de compléments au sein d'un dossier
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/deficiencies", deficiencyHandler.ListDossierDeficiencies)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/dossiers/{id}/deficiencies", deficiencyHandler.CreateDossierDeficiency)

				// Pilotage unitaire, alertes de délai légal et visa PDT
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/deficiencies/letters/{letterId}", deficiencyHandler.GetDeficiencyLetter)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/deficiencies/letters/{letterId}/attach-document", deficiencyHandler.AttachDocumentToLetter)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate)).Post("/api/v1/deficiencies/letters/{letterId}/submit-response", deficiencyHandler.SubmitDeficiencyResponse)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/deficiencies/dashboard", deficiencyHandler.GetDeficiencyDashboard)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Put("/api/v1/deficiencies/tasks/{taskId}", deficiencyHandler.UpdateDeficiencyTask)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/deficiencies/tasks/{taskId}/validate-dt", deficiencyHandler.ValidateDeficiencyTaskDT)
			}

			// Calculateur des Redevances ANPP & Bordereaux BV1/BV2 (Jalon 1.7 Phase 2) — Secret commercial/financier interdit à auditeur_inspecteur
			if feeHandler != nil {
				protected.Group(func(feeRouter chi.Router) {
					feeRouter.Use(api.DenyRoles(domain.RoleAuditeurInspecteur))
					// Consultation et mise à jour des barèmes légaux
					feeRouter.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/fees/schedules", feeHandler.ListFeeSchedules)
					feeRouter.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermRefEdit)).Post("/api/v1/fees/schedules", feeHandler.CreateOrUpdateFeeSchedule)

					// Bordereaux au sein du dossier
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/fees", feeHandler.ListDossierPaymentSlips)
					feeRouter.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/dossiers/{id}/fees/generate-slip", feeHandler.GenerateDossierPaymentSlip)

					// Consultation, impression officielle et encaissement
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/fees/slips/{slipId}", feeHandler.GetPaymentSlip)
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/fees/slips/{slipId}/print-html", feeHandler.GetPaymentSlipPrintHTML)
					feeRouter.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermUserManage)).Put("/api/v1/fees/slips/{slipId}/status", feeHandler.UpdatePaymentSlipStatus)

					// Volet 1.A.4 : Contrôle de concordance financière & attestation Banque d'Algérie
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/fees/1a4-summary", feeHandler.GetSection1A4Summary)
					feeRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDocCheckReview, domain.PermDossierCreate)).Post("/api/v1/dossiers/{id}/fees/slips/{slipId}/verify-1a4", feeHandler.VerifyPaymentSlip1A4)

					// Volet 1.A.5 : Suivi des frais de pré-soumission ANPP & Dashboard consolidé des coûts
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/fees/1a5-summary", feeHandler.GetSection1A5Summary)
					feeRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDocCheckReview, domain.PermDossierCreate)).Post("/api/v1/dossiers/{id}/fees/verify-1a5", feeHandler.VerifyPreSubmission1A5)
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/fees/analytics/dashboard", feeHandler.GetCostConsolidationDashboard)
					feeRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/fees/analytics/export", feeHandler.ExportCostConsolidationCSV)
				})
			}

			// Assistant de Soumission E-Services ANPP & Validation Pré-Dépôt (Jalon 1.7 Phase 3)
			if submissionHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/pre-submission-audit", submissionHandler.GetPreSubmissionAudit)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/eservices-manifest", submissionHandler.GetEservicesManifest)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/lock-pre-submission", submissionHandler.LockPreSubmission)
			}

			// Gestion des Rendez-vous & Séances ANPP (Jalon 1.7 Phase 4) — Bloqué pour auditeur_inspecteur
			if appointmentHandler != nil {
				protected.Group(func(appRouter chi.Router) {
					appRouter.Use(api.DenyRoles(domain.RoleAuditeurInspecteur))
					appRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/appointments", appointmentHandler.ListAppointments)
					appRouter.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/appointments", appointmentHandler.CreateAppointment)
					appRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/appointments/{appId}", appointmentHandler.GetAppointment)
					appRouter.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Put("/api/v1/appointments/{appId}/status", appointmentHandler.UpdateAppointmentStatus)
				})
			}

			// Veille Réglementaire & Corpus Juridique Pharmaceutique (Jalon 1.7 Phase 4)
			if regulatoryWatchHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/regulatory-watch", regulatoryWatchHandler.ListRegulatoryWatch)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermUserManage)).Post("/api/v1/regulatory-watch", regulatoryWatchHandler.CreateRegulatoryWatchItem)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/regulatory-watch/{itemId}", regulatoryWatchHandler.GetRegulatoryWatchItem)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermUserManage)).Put("/api/v1/regulatory-watch/{itemId}", regulatoryWatchHandler.UpdatePrivateWatchItem)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermUserManage)).Delete("/api/v1/regulatory-watch/{itemId}", regulatoryWatchHandler.DeletePrivateWatchItem)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/regulatory-watch/{itemId}/pdf", regulatoryWatchHandler.DownloadRegulatoryWatchPDF)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview)).Put("/api/v1/regulatory-watch/{itemId}/analysis", regulatoryWatchHandler.UpdateRegulatoryWatchAnalysis)
			}

			// Atelier d'Élaboration Documentaire, Workflow Maker-Checker & Templates (Jalon 2.1)
			if workflowHandler != nil {
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/checkout", workflowHandler.CheckoutSection)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/checkin", workflowHandler.CheckinSection)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/assign", workflowHandler.AssignSection)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/submit-review", workflowHandler.SubmitReview)
				protected.With(api.RequirePermission(auditService, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/review", workflowHandler.ReviewDecision)
				protected.With(api.RequirePermission(auditService, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/items/{itemId}/review-decision", workflowHandler.ReviewDecision)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/items/{itemId}/approve", workflowHandler.ApproveSection)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/items/{itemId}/approve-pdt", workflowHandler.ApproveSection)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/items/{itemId}/reviews", workflowHandler.GetItemReviews)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/items/{itemId}/gating", workflowHandler.GetItemGating)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/gating-summary", workflowHandler.GetDossierGatingSummary)

				// Smart Planning & Rétroplanning Inversé ANPP (CDC Section 7.4.3.6)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/smart-planning", workflowHandler.GetDossierSmartPlanning)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/smart-planning/set-target", workflowHandler.SetDossierTargetDates)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermDocCheckReview)).Post("/api/v1/dossiers/{id}/smart-planning/sync-due-dates", workflowHandler.SyncSmartPlanningDueDates)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/system/holidays", workflowHandler.GetAlgerianHolidays)

				// Modèles Maîtres ANPP / ICH
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/templates", workflowHandler.GetMasterTemplates)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/templates/{code}", workflowHandler.GetMasterTemplateByCode)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/master-templates", workflowHandler.GetMasterTemplates)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/master-templates/{code}", workflowHandler.GetMasterTemplateByCode)

				// Cockpit de Supervision & Parapheur Électronique Pharmacien DT (CDC Section 7.4.6 & Décret 21-82) — Bloqué pour auditeur_inspecteur
				protected.Group(func(parRouter chi.Router) {
					parRouter.Use(api.DenyRoles(domain.RoleAuditeurInspecteur))
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierView)).Get("/api/v1/parapheur/pending", workflowHandler.GetParapheurPendingItems)
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDocCheckReview)).Post("/api/v1/parapheur/batch-approve", workflowHandler.BatchApproveSections)
					parRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/parapheur/delegations", workflowHandler.ListDTDelegations)
					parRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/parapheur/delegation/active", workflowHandler.GetActiveDTDelegation)
					parRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/parapheur/assistants", workflowHandler.GetAvailableAssistants)
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/parapheur/delegations", workflowHandler.CreateDTDelegation)
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/parapheur/delegations/{id}/revoke", workflowHandler.RevokeDTDelegation)
					parRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/parapheur/permanent-delegations", workflowHandler.ListDTPermanentDelegations)
					parRouter.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/parapheur/permanent-delegation/active", workflowHandler.GetActiveDTPermanentDelegation)
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/parapheur/permanent-delegations", workflowHandler.CreateDTPermanentDelegation)
					parRouter.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/parapheur/permanent-delegations/{id}/revoke", workflowHandler.RevokeDTPermanentDelegation)
				})
			}

			// Moteur de Reporting Réglementaire BPF & Référentiel des 28 États Documentaires (Jalon 2.2)
			if reportHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/reports/registry", reportHandler.GetReportRegistry)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/reports/{code}", reportHandler.GenerateDossierReport)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/reports/{code}/seal", reportHandler.SealDossierReport)
			}

			// Moteur de Variations ANPP & Reclassement Automatique (Jalon 2.4 - Ligne Directrice LD-DEPP07/V01)
			if variationHandler != nil {
				// Consultation du catalogue officiel des 34 rubriques algériennes
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/variations/rubriques", variationHandler.ListRubriques)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/variations/rubriques/{code}", variationHandler.GetRubrique)

				// Demandes de modifications
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/variations", variationHandler.ListVariations)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/variations", variationHandler.CreateVariation)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/variations/{id}", variationHandler.GetVariation)

				// Rubriques sélectionnées & évaluation de l'escalade
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/variations/{id}/items", variationHandler.AddVariationItem)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Put("/api/v1/variations/{id}/items/{itemId}", variationHandler.UpdateVariationItem)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Delete("/api/v1/variations/{id}/items/{itemId}", variationHandler.DeleteVariationItem)

				// Rattachement des 12 pièces obligatoires de la LD-DEPP07
				protected.With(api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker)).Post("/api/v1/variations/{id}/documents/{docId}/attach", variationHandler.AttachDocument)

				// Scellement électronique légal du Pharmacien Directeur Technique (21 CFR Part 11)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/variations/{id}/seal", variationHandler.SealVariationDT)

				// Tableau comparatif standardisé ES-REG-04 (haute fidélité A4)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/variations/{id}/comparative-table", variationHandler.GetComparativeTableHTML)
			}

			// Espace Sécurisé Consultants Externes, Extranet Fournisseur API (ASMF 3.2.S Black-Box) & Accords QTA (Jalon 2.5)
			if extranetHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/extranet/external-users", extranetHandler.ListExternalUsers)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/external-access", extranetHandler.ListDossierExternalAccess)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit)).Post("/api/v1/dossiers/{id}/external-access", extranetHandler.GrantDossierExternalAccess)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit)).Put("/api/v1/dossiers/{id}/external-access/{assignmentId}", extranetHandler.UpdateDossierExternalAccess)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit)).Delete("/api/v1/dossiers/{id}/external-access/{assignmentId}", extranetHandler.RevokeDossierExternalAccess)

				// Coffre Boîte Noire ASMF 3.2.S (Restricted Part)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/extranet/asmf/deposits", extranetHandler.ListASMFDeposits)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Post("/api/v1/extranet/asmf/deposits", extranetHandler.UploadASMFDeposit)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/extranet/asmf/deposits/{id}/download", extranetHandler.DownloadASMFDeposit)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/extranet/asmf/deposits/{id}/receipt", extranetHandler.GetASMFReceipt)

				// Tableau de bord des Accords Techniques Qualité (QTA - Alertes J-90 / J-30)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/qta", extranetHandler.ListQTAs)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit, domain.PermDocDraftMaker)).Post("/api/v1/qta", extranetHandler.CreateQTA)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit, domain.PermDocDraftMaker)).Put("/api/v1/qta/{id}", extranetHandler.UpdateQTA)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermDossierCreate, domain.PermRefEdit)).Delete("/api/v1/qta/{id}", extranetHandler.DeleteQTA)
			}

			// Salle d'Inspection Virtuelle & Mode "Inspection ANPP" (Jalon 2.14 - Inspection Readiness)
			if inspectionRoomHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/inspection-room/inspectors", inspectionRoomHandler.ListInspectors)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/inspection-room/sessions", inspectionRoomHandler.ListSessions)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/inspection-room/sessions", inspectionRoomHandler.CreateSession)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/inspection-room/sessions/{id}/extend", inspectionRoomHandler.ExtendSession)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermRefEdit)).Delete("/api/v1/inspection-room/sessions/{id}", inspectionRoomHandler.RevokeSession)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/inspection-room/sessions/{id}/workspace", inspectionRoomHandler.GetWorkspace)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/inspection-room/sessions/{id}/export-pack", inspectionRoomHandler.ExportInspectionPack)
			}

			// Mises à Jour Réglementaires Hors-Ligne (.pkg Signés Ed25519 - Jalon 2.10, durci SEC-06)
			if regPackageHandler != nil {
				pkgPerm := api.RequireAnyPermission(auditService, domain.PermSysMaint, domain.PermDocApprovePDT)
				protected.With(pkgPerm).Get("/api/v1/system/reg-packages", regPackageHandler.ListPackages)
				protected.With(pkgPerm).Post("/api/v1/system/reg-packages/preview", regPackageHandler.PreviewPackage)
				protected.With(pkgPerm).Post("/api/v1/system/reg-packages/apply", regPackageHandler.ApplyPackage)
				protected.With(api.RequirePermission(auditService, domain.PermSysMaint)).Post("/api/v1/system/reg-packages/generate-sample", regPackageHandler.GenerateSampleSignedPackage)
			}

			// Dispositifs Médicaux : Homologation 6 sections, Recevabilité 13 points & Régularisation (Jalon 2.6 - Décret 20-324 / Arrêté 10 mai 2021)
			if dmHandler != nil {
				// 6 Sections techniques d'homologation
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medical-devices/{id}/homologation", dmHandler.GetMedicalDeviceHomologation)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/medical-devices/{id}/homologation", dmHandler.UpdateMedicalDeviceHomologation)

				// Grille de recevabilité en 13 points (ES-REG-03-DM)
				protected.With(api.RequirePermission(auditService, domain.PermDossierView)).Get("/api/v1/dossiers/{id}/dm-recevabilite", dmHandler.GetRecevabiliteEvaluation)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Put("/api/v1/dossiers/{id}/dm-recevabilite", dmHandler.UpdateRecevabiliteEvaluation)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dossiers/{id}/dm-recevabilite/seal", dmHandler.SealRecevabiliteEvaluation)

				// Mesures transitoires & Régularisation des DM non homologués
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-regularizations", dmHandler.ListDMRegularizations)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-regularizations/stats", dmHandler.GetDMRegularizationStats)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/dm-regularizations", dmHandler.CreateDMRegularization)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/dm-regularizations/{id}", dmHandler.UpdateDMRegularization)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-regularizations/export/canevas", dmHandler.ExportDMCanevas)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/medical-devices/{id}/official-form", dmHandler.DownloadOfficialDMForm)
			}

			// SMQ Dispositifs Médicaux ISO 13485:2016 (Jalon 2.6bis : MDF, Matériovigilance, Réclamations, CAPA VOE)
			if dmQMSHandler != nil {
				qmsFlag := api.RequireFeatureFlag(db.Pool, "eqms")
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/overview", dmQMSHandler.GetOverview)
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/mdf", dmQMSHandler.ListMDFs)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker)).Post("/api/v1/dm/qms/mdf", dmQMSHandler.CreateMDF)
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dm/qms/mdf/{id}/seal", dmQMSHandler.SealMDF)

				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/materiovigilance", dmQMSHandler.ListMVIncidents)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/dm/qms/materiovigilance", dmQMSHandler.CreateMVIncident)
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dm/qms/materiovigilance/{id}/notify", dmQMSHandler.NotifyMVIncident)
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/materiovigilance/{id}/report", dmQMSHandler.RenderMVNotificationHTML)

				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/complaints", dmQMSHandler.ListComplaints)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker)).Post("/api/v1/dm/qms/complaints", dmQMSHandler.CreateComplaint)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/dm/qms/complaints/{id}/escalate-vigilance", dmQMSHandler.EscalateComplaintToMV)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview)).Put("/api/v1/dm/qms/complaints/{id}/conclude", dmQMSHandler.ConcludeComplaint)

				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm/qms/capas", dmQMSHandler.ListNCCAPAs)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker)).Post("/api/v1/dm/qms/capas", dmQMSHandler.CreateNCCAPA)
				protected.With(qmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Put("/api/v1/dm/qms/capas/{id}/verify-voe", dmQMSHandler.VerifyCAPAVOE)
				protected.With(qmsFlag, api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dm/qms/capas/{id}/close", dmQMSHandler.CloseNCCAPA)
			}

			// Module Optionnel « Sanad eQMS » (Jalon 3.7 - Décret exécutif 22-247 BPF)
			if eqmsHandler != nil {
				eqmsFlag := api.RequireFeatureFlag(db.Pool, "eqms")
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/overview", eqmsHandler.GetOverview)

				// Déviations & Non-Conformités BPF
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/deviations", eqmsHandler.ListDeviations)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/deviations", eqmsHandler.CreateDeviation)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Put("/api/v1/eqms/deviations/{id}/investigation", eqmsHandler.UpdateDeviationInvestigation)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Put("/api/v1/eqms/deviations/{id}/ged-document", eqmsHandler.AttachGEDToDeviation)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/deviations/{id}/open-capa", eqmsHandler.OpenCAPAFromDeviation)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/deviations/{id}/open-change-control", eqmsHandler.OpenChangeControlFromDeviation)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/deviations/{id}/close", eqmsHandler.CloseDeviation)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/deviations/{id}/report", eqmsHandler.RenderDeviationReportHTML)

				// CAPA & Vérification d'Efficacité (VOE)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/capas", eqmsHandler.ListCAPAs)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/capas", eqmsHandler.CreateCAPA)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/capas/{id}/actions", eqmsHandler.AddCAPAAction)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Put("/api/v1/eqms/capas/{id}/actions/{actionId}", eqmsHandler.UpdateCAPAAction)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Put("/api/v1/eqms/capas/{id}/verify-voe", eqmsHandler.VerifyCAPAVOE)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/capas/{id}/close", eqmsHandler.CloseCAPA)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/capas/{id}/report", eqmsHandler.RenderCAPAReportHTML)

				// Change Control Interne BPF & Passerelle 1-Clic Sanad Variations
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/change-controls", eqmsHandler.ListChangeControls)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/change-controls", eqmsHandler.CreateChangeControl)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Put("/api/v1/eqms/change-controls/{id}/review", eqmsHandler.ReviewChangeControl)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocDraftMaker, domain.PermDocApprovePDT)).Post("/api/v1/eqms/change-controls/{id}/spawn-variation", eqmsHandler.SpawnVariationFromChangeControl)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDossierCreate, domain.PermDocApprovePDT)).Put("/api/v1/eqms/change-controls/{id}/anpp-approval", eqmsHandler.RecordANPPApproval)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/change-controls/{id}/close", eqmsHandler.CloseChangeControl)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/change-controls/{id}/report", eqmsHandler.RenderChangeControlReportHTML)

				// Audits Internes & Fournisseurs (BPF / BPDG / ISO 13485)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/audits", eqmsHandler.ListAudits)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/audits", eqmsHandler.CreateAudit)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/audits/{id}/findings", eqmsHandler.AddAuditFinding)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/audits/{id}/findings/{findingId}/open-capa", eqmsHandler.OpenCAPAFromFinding)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Put("/api/v1/eqms/audits/{id}/ged-report", eqmsHandler.AttachGEDReportToAudit)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/audits/{id}/close", eqmsHandler.CloseAudit)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/audits/{id}/report", eqmsHandler.RenderAuditReportHTML)

				// Réclamations Qualité BPF
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/complaints", eqmsHandler.ListComplaints)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview)).Post("/api/v1/eqms/complaints", eqmsHandler.CreateComplaint)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/complaints/{id}/escalate", eqmsHandler.EscalateComplaint)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/eqms/complaints/{id}/close", eqmsHandler.CloseComplaint)

				// Habilitations & Formations SOP (Training Management)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/trainings", eqmsHandler.ListTrainings)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/eqms/trainings/matrix-report", eqmsHandler.RenderTrainingMatrixReportHTML)
				protected.With(eqmsFlag, api.RequireAnyPermission(auditService, domain.PermDocCheckReview, domain.PermDocApprovePDT, domain.PermRefEdit)).Post("/api/v1/eqms/trainings/assign-sop", eqmsHandler.AssignSOPTraining)
				protected.With(eqmsFlag, api.RequirePermission(auditService, domain.PermRefView)).Post("/api/v1/eqms/trainings/{id}/attest", eqmsHandler.AttestTraining)
			}

			// Module Optionnel « Copilote IA Réglementaire » (Jalon 3.1 — gated par ai_assistant_enabled)
			if copilotHandler != nil {
				aiFlag := api.RequireFeatureFlag(db.Pool, "ai_assistant")
				protected.With(aiFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/copilot/settings", copilotHandler.GetSettings)
				protected.With(aiFlag, api.RequireAnyPermission(auditService, domain.PermDocApprovePDT, domain.PermUserManage)).Put("/api/v1/copilot/settings", copilotHandler.UpdateSettings)
				protected.With(aiFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/copilot/generations", copilotHandler.ListGenerations)
				protected.With(aiFlag, api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/copilot/glossary", copilotHandler.GetGlossary)
				protected.With(aiFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/copilot/draft", copilotHandler.GenerateDraft)
				protected.With(aiFlag, api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/copilot/sop", copilotHandler.GenerateSOP)
				protected.With(aiFlag, api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermDocApprovePDT)).Post("/api/v1/copilot/generations/{id}/save-ged", copilotHandler.SaveGenerationToGED)
				protected.With(aiFlag, api.RequirePermission(auditService, domain.PermRefView)).Post("/api/v1/copilot/coherence-audit", copilotHandler.RunCoherenceAudit)
				protected.With(aiFlag, api.RequirePermission(auditService, domain.PermRefView)).Post("/api/v1/copilot/translate", copilotHandler.TranslateMedical)
			}

			// Module Optionnel « Sanad WMS/ERP Pharmaceutique GxP » (Jalon 3.8 — gated par stock_enabled / ENABLE_STOCK_MODULE)
			if stockHandler != nil {
				stockFlag := api.RequireFeatureFlag(db.Pool, "stock")
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/overview", stockHandler.GetOverview)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/wilayas", stockHandler.ListWilayas)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage, domain.PermStockReleasePDT)).Post("/api/v1/stock/init-default-zones", stockHandler.InitDefaultZones)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/warehouses", stockHandler.ListWarehouses)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/warehouses", stockHandler.CreateWarehouse)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/locations", stockHandler.ListLocations)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/locations", stockHandler.CreateLocation)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/items", stockHandler.ListItems)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermRefEdit, domain.PermUserManage)).Post("/api/v1/stock/items", stockHandler.CreateItem)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/lots", stockHandler.ListLots)
				// Lot 3.8.2 : Moteur WMS, FEFO, Retours, Expiry, GS1, Psychotropes 21 CFR Part 11 & Sondes T°C
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Post("/api/v1/stock/gs1/parse", stockHandler.ParseGS1)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/receipts", stockHandler.ReceiveStock)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/putaway", stockHandler.PutawayLot)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermStockDispense)).Post("/api/v1/stock/allocate", stockHandler.AllocateFEFO)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/returns", stockHandler.ReturnStock)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermStockCQ, domain.PermStockReleasePDT)).Post("/api/v1/stock/check-expiry", stockHandler.CheckExpiryAndRetest)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockReleasePDT)).Post("/api/v1/stock/psychotropics/approve/{id}", stockHandler.ApprovePsychotropicMovement)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/psychotropics/register", stockHandler.GetPsychotropicRegister)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockOperate, domain.PermStockCQ, domain.PermUserManage)).Post("/api/v1/stock/temperature/import", stockHandler.ImportTemperatureReadings)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockReleasePDT)).Post("/api/v1/stock/excursions/{id}/resolve", stockHandler.ResolveTempExcursion)
				// Lot 3.8.3 : Contrôle Qualité (√n+1, CoA 21 CFR Part 11) & Atelier eBMR (BOM, Vide de Ligne, Centrale de Pesée, Généalogie)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockCQ, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/qc/samples", stockHandler.CreateQCSample)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockCQ)).Put("/api/v1/stock/qc/samples/{id}/results", stockHandler.SubmitQCResults)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockReleasePDT)).Post("/api/v1/stock/qc/samples/{id}/release", stockHandler.ReleaseQCLotPDT)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/qc/samples/{id}/coa", stockHandler.GetCoA)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/boms", stockHandler.ListBOMs)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockDispense, domain.PermStockReleasePDT, domain.PermUserManage)).Post("/api/v1/stock/boms", stockHandler.CreateBOM)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/production-orders", stockHandler.ListProductionOrders)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockDispense, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/production-orders", stockHandler.CreateProductionOrder)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockDispense, domain.PermStockCQ, domain.PermStockReleasePDT)).Post("/api/v1/stock/production-orders/{id}/line-clearance", stockHandler.SignLineClearance)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockDispense)).Post("/api/v1/stock/production-orders/{id}/weigh", stockHandler.RecordWeighing)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockDispense, domain.PermStockReleasePDT)).Post("/api/v1/stock/production-orders/{id}/complete", stockHandler.CompleteProductionOrder)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/lots/{id}/genealogy", stockHandler.GetLotGenealogy)
				// Lot 3.8.4 : Intégrations DCE / Rappel 24h / Mock Recall / MIPH, Étiquettes Zebra .zpl & États FR/AR
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockReleasePDT, domain.PermStockOperate, domain.PermUserManage)).Post("/api/v1/stock/integrations/dce-release", stockHandler.SyncDCELotRelease)
				protected.With(stockFlag, api.RequireAnyPermission(auditService, domain.PermStockReleasePDT, domain.PermStockCQ, domain.PermUserManage)).Post("/api/v1/stock/integrations/recall-freeze", stockHandler.FreezeRecallLots)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Post("/api/v1/stock/mock-recall", stockHandler.RunMockRecall)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/reports/miph-summary", stockHandler.GetMIPHConsumptionSummary)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/lots/{id}/label.zpl", stockHandler.GenerateLotZPLLabel)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/reports/valuation.csv", stockHandler.ExportStockValuationCSV)
				protected.With(stockFlag, api.RequirePermission(auditService, domain.PermStockView)).Get("/api/v1/stock/reports/html/{type}", stockHandler.RenderStockReportHTML)
			}

			// Console Super-Admin Éditeur, Facturation DZD & DT Groupe (Jalon 2.9)
			if superAdminHandler != nil {
				protected.Route("/api/v1/super-admin", func(sr chi.Router) {
					sr.Use(api.RequireSuperAdmin)
					sr.Get("/dashboard", superAdminHandler.GetDashboard)
					sr.Get("/accounts", superAdminHandler.ListAccounts)
					sr.Post("/accounts", superAdminHandler.CreateAccount)
					sr.Put("/accounts/{id}/subscription", superAdminHandler.UpdateSubscription)
					sr.Get("/accounts/{id}/dt-users", superAdminHandler.ListDTUsersByAccount)
					sr.Post("/accounts/{id}/units", superAdminHandler.ProvisionUnit)
					sr.Get("/units", superAdminHandler.ListUnits)
					sr.Put("/units/{unitId}", superAdminHandler.UpdateUnit)
					sr.Post("/units/{unitId}/silo-kit", superAdminHandler.GenerateSiloKit)
					sr.Post("/units/{unitId}/silo-deploy", superAdminHandler.DeploySiloViaProvisioner)
					sr.Post("/units/{unitId}/silo-lifecycle", superAdminHandler.SiloLifecycleAction)
					sr.Post("/units/{unitId}/silo-ping", superAdminHandler.PingSiloHealth)
					sr.Post("/units/{unitId}/silo-sync", superAdminHandler.SyncSilo)
					sr.Post("/units/{unitId}/reset-admin-password", superAdminHandler.ResetUnitAdminPassword)
					sr.Get("/invoices", superAdminHandler.ListInvoices)
					sr.Post("/invoices", superAdminHandler.CreateInvoice)
					sr.Post("/invoices/{id}/review", superAdminHandler.ReviewInvoiceProof)
					sr.Post("/relances", superAdminHandler.SendRelance)
					sr.Get("/requests", superAdminHandler.ListClientRequests)
					sr.Get("/leads", superAdminHandler.ListLeads)
					sr.Put("/leads/{id}/status", superAdminHandler.UpdateLeadStatus)
					sr.Post("/leads/{id}/quote", superAdminHandler.IssueLeadQuote)
					sr.Get("/leads/{id}/quote/render", superAdminHandler.RenderLeadQuoteHTML)
					sr.Post("/dt-groupe/grant", superAdminHandler.GrantDTGroupeAccess)
					sr.Get("/regulatory-watch", superAdminHandler.ListGlobalRegulatoryWatch)
					sr.Post("/regulatory-watch", superAdminHandler.CreateGlobalRegulatoryWatch)
					sr.Put("/regulatory-watch/{itemId}", superAdminHandler.UpdateGlobalRegulatoryWatch)
					sr.Delete("/regulatory-watch/{itemId}", superAdminHandler.DeleteGlobalRegulatoryWatch)
					sr.Get("/regulatory-watch/{itemId}/pdf", superAdminHandler.DownloadGlobalRegulatoryWatchPDF)
					sr.Post("/regulatory-watch/broadcast-silos", superAdminHandler.BroadcastWatchToSilos)
					sr.Get("/regulatory-watch/export-pkg", superAdminHandler.ExportGlobalWatchPkg)
					sr.Post("/regulatory-watch/import-pkg", superAdminHandler.ImportGlobalWatchPkg)

					// Jalon 2.15 : Pass Démo Multi-Prospects (création, prolongation, révocation, suppression)
					sr.Get("/demo-passes", demoHandler.ListDemoPasses)
					sr.Post("/demo-passes", demoHandler.CreateDemoPass)
					sr.Post("/demo-passes/{id}/extend", demoHandler.ExtendDemoPass)
					sr.Post("/demo-passes/{id}/revoke", demoHandler.RevokeDemoPass)
					sr.Delete("/demo-passes/{id}", demoHandler.DeleteDemoPass)

					// Jalon 3.10 : Configuration Super-Admin Sanad Assistant (Clé API chiffrée AES-256-GCM, Test, Réindexation)
					if assistantHandler != nil {
						sr.Get("/assistant/settings", assistantHandler.GetSuperAdminSettings)
						sr.Put("/assistant/settings", assistantHandler.UpdateSuperAdminSettings)
						sr.Post("/assistant/test", assistantHandler.TestSuperAdminConnection)
						sr.Post("/assistant/reindex", assistantHandler.ReindexKnowledgeBase)
					}
					if regulatoryFlagsHandler != nil {
						sr.Get("/regulatory-flags", regulatoryFlagsHandler.ListSuperAdminFlags)
						sr.Put("/regulatory-flags/{flagKey}", regulatoryFlagsHandler.ToggleSuperAdminFlag)
					}
				})

				// Jalon 3.10 : Endpoints Sanad Assistant (Lecture seule GxP pour tous les utilisateurs authentifiés)
				if assistantHandler != nil {
					protected.Get("/api/v1/assistant/status", assistantHandler.GetStatus)
					protected.Post("/api/v1/assistant/ask", assistantHandler.Ask)
				}
				if regulatoryFlagsHandler != nil {
					protected.Get("/api/v1/regulatory-flags", regulatoryFlagsHandler.GetPublicFlags)
				}

				tenantBillingGuard := api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)
				protected.With(tenantBillingGuard).Get("/api/v1/tenant/subscription", superAdminHandler.GetMySubscription)
				protected.Get("/api/v1/tenant/onboarding-status", superAdminHandler.GetTenantOnboardingStatus)
				protected.With(tenantBillingGuard).Post("/api/v1/tenant/invoices/{id}/proof", superAdminHandler.UploadPaymentProof)
				protected.With(tenantBillingGuard).Get("/api/v1/tenant/invoices/{id}/proof", superAdminHandler.ViewInvoiceProof)
				protected.With(tenantBillingGuard).Get("/api/v1/tenant/invoices/{id}/render", superAdminHandler.RenderInvoiceHTML)
				protected.With(tenantBillingGuard).Post("/api/v1/tenant/requests", superAdminHandler.SubmitClientRequest)

				protected.Get("/api/v1/dt-groupe/units", superAdminHandler.ListDTGroupeUnits)
				protected.Post("/api/v1/auth/switch-unit", superAdminHandler.SwitchUnit)
			}

			// Jalon 3.11 : Assistant & Import Massif de Reprise d'Existant (Pack Vivant DE/DH & PV Go-Live GxP)
			if onboardingImportHandler != nil {
				protected.Group(func(onbRouter chi.Router) {
					onbRouter.Use(api.DenyRoles(domain.RoleAuditeurInspecteur))
					onbGuard := api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDossierCreate, domain.PermUserManage, domain.PermDocApprovePDT)
					onbRouter.With(onbGuard).Get("/api/v1/onboarding/import/template", onboardingImportHandler.DownloadTemplate)
					onbRouter.With(onbGuard).Post("/api/v1/onboarding/import/preview", onboardingImportHandler.PreviewImport)
					onbRouter.With(onbGuard).Post("/api/v1/onboarding/import/commit", onboardingImportHandler.CommitImport)
					onbRouter.With(onbGuard).Get("/api/v1/onboarding/pack-vivant", onboardingImportHandler.ListPackVivant)
					onbRouter.With(onbGuard).Post("/api/v1/onboarding/pack-vivant/upload", onboardingImportHandler.UploadPackVivantDoc)
					onbRouter.With(onbGuard).Get("/api/v1/onboarding/golive-pv/pdf", onboardingImportHandler.GenerateGoLivePV)
				})
			}

			// Libération de Lots Importés (DCE) & Base PDT/QPPV (DVTIV)
			if lotReleaseHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases", lotReleaseHandler.ListLotReleases)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/lot-releases", lotReleaseHandler.CreateLotRelease)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases/lcq-settings", lotReleaseHandler.GetLCQSettings)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT, domain.PermUserManage)).Put("/api/v1/lot-releases/lcq-settings", lotReleaseHandler.UpdateLCQSettings)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases/checklist-preview", lotReleaseHandler.GetLotChecklistPreview)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Post("/api/v1/lot-releases/sampling-calc", lotReleaseHandler.CalculateDCESampling)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases/{id}/official-form", lotReleaseHandler.DownloadOfficialLotReleaseDOCX)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases/{id}/es-reg-05", lotReleaseHandler.RenderESREG05HTML)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/lot-releases/dce-forms/{formType}", lotReleaseHandler.DownloadDCEForm)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dvtiv/pdt-qppv-form", lotReleaseHandler.DownloadDVTIVPDTQPPVForm)
			}

			// Rappels de Lots & Retraits PP/DM Non Conformes (24h ANPP)
			if recallHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/recalls", recallHandler.ListRecalls)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/recalls", recallHandler.CreateRecall)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/recalls/{id}/notify-anpp", recallHandler.NotifyANPP)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/recalls/{id}/close", recallHandler.CloseRecall)
			}

			// Module Pharmacovigilance Complète (BPPV v2.0 — Arrêté du 10/09/2025 — Jalon 3.2)
			if pvHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/dashboard", pvHandler.GetPVDashboard)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/qppv", pvHandler.GetQPPVProfile)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Put("/api/v1/pv/qppv", pvHandler.UpsertQPPVProfile)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/psmf", pvHandler.GetPSMF)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Put("/api/v1/pv/psmf", pvHandler.UpsertPSMF)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/psmf/summary", pvHandler.RenderPSMFSummary)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/icsr", pvHandler.ListICSRs)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/pv/icsr", pvHandler.CreateICSR)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/icsr/{id}/submit", pvHandler.SubmitICSR)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/icsr/{id}/nullify", pvHandler.NullifyICSR)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/icsr/{id}/e2b-xml", pvHandler.ExportICSRE2BXML)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/zero-reports", pvHandler.ListZeroReports)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/zero-reports", pvHandler.CreateZeroReport)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/zero-reports/{id}/print", pvHandler.RenderZeroReport)
				// Lot 2 : PGR/MMR/PPG/Triangle Noir, PBRER/PSUR/DSUR (ES-PV-04), Signaux/PSE/DHPC (ES-PV-05)/PASS/Audits
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/rmp", pvHandler.ListRMPs)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/rmp", pvHandler.CreateRMP)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/psur", pvHandler.ListPSURs)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/psur", pvHandler.CreatePSUR)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/psur/{id}/print", pvHandler.RenderPSURHTML)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/signals", pvHandler.ListSignalsAndEvents)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/pv/signals", pvHandler.CreateSignalOrEvent)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/pv/signals/{id}/dhpc-print", pvHandler.RenderDHPCHTML)
			}

			// Module Numérisation Directe, Capture Caméra, eSCL, Hot Folder & OCR BPF (Jalon 3.6)
			if scannerHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/scanner/config", scannerHandler.GetScannerConfig)
				protected.With(api.RequireAnyPermission(auditService, domain.PermUserManage, domain.PermDocApprovePDT)).Put("/api/v1/scanner/config", scannerHandler.UpdateScannerConfig)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Post("/api/v1/scanner/assemble-pdf", scannerHandler.AssembleScanPDF)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Post("/api/v1/scanner/escl/probe", scannerHandler.ProbeESCLScanner)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/scanner/hot-folder", scannerHandler.ListHotFolderFiles)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/scanner/hot-folder/fetch", scannerHandler.FetchHotFolderFile)
				protected.With(api.RequirePermission(auditService, domain.PermDocRead)).Get("/api/v1/scanner/logs", scannerHandler.ListScanLogs)
			}

			// Inspections Réglementaires (LD-DVIV04/V01), CAPA & Statuts DE/DH
			if inspectionHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/inspections/findings", inspectionHandler.ListFindings)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/inspections/findings", inspectionHandler.CreateFinding)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocCheckReview)).Post("/api/v1/inspections/findings/{id}/capa", inspectionHandler.SubmitCAPA)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Post("/api/v1/inspections/findings/{id}/close", inspectionHandler.CloseFinding)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT)).Put("/api/v1/regulatory-status/{kind}/{id}", inspectionHandler.UpdateProductRegulatoryStatus)
			}

			// Brouillons éditables des formulaires complémentaires ANPP
			if anppDraftHandler != nil {
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/anpp-drafts/{kind}", anppDraftHandler.GetDraft)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDossierCreate, domain.PermDocDraftMaker, domain.PermDocApprovePDT)).Put("/api/v1/anpp-drafts/{kind}", anppDraftHandler.SaveDraft)
			}

			// Gestion dynamique & surcharge des gabarits officiels ANPP (.docx / .xlsx) sans recompilation
			if anppTemplateHandler != nil {
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefView, domain.PermSysMaint)).Get("/api/v1/anpp-templates", anppTemplateHandler.ListTemplates)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefView, domain.PermSysMaint)).Get("/api/v1/anpp-templates/{name}/download", anppTemplateHandler.DownloadTemplate)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefView, domain.PermSysMaint)).Get("/api/v1/anpp-templates/{name}/preview", anppTemplateHandler.PreviewTemplate)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT, domain.PermSysMaint)).Post("/api/v1/anpp-templates/{name}", anppTemplateHandler.UploadTemplate)
				protected.With(api.RequireAnyPermission(auditService, domain.PermRefEdit, domain.PermDocApprovePDT, domain.PermSysMaint)).Delete("/api/v1/anpp-templates/{name}", anppTemplateHandler.DeleteOverride)
			}

			if dmModHandler != nil {
				// Modifications Post-Homologation des DM (Décret 20-324 Articles 22 à 25)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-modifications", dmModHandler.ListModifications)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-modifications/stats", dmModHandler.GetStats)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-modifications/categories", dmModHandler.GetCategories)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/dm-modifications/{id}", dmModHandler.GetModification)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/dm-modifications", dmModHandler.CreateModification)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/dm-modifications/{id}", dmModHandler.UpdateModification)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dm-modifications/{id}/seal", dmModHandler.SealModification)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/dm-modifications/{id}/avenant", dmModHandler.IssueAvenant)
			}

			if corpHandler != nil {
				// Module Sanad Corporate : Agréments des Établissements Pharmaceutiques & Tabadol (Jalon 2.7 - Décret 21-82)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications", corpHandler.ListApplications)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/corporate/applications", corpHandler.CreateApplication)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications/{id}", corpHandler.GetApplication)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Put("/api/v1/corporate/applications/{id}", corpHandler.UpdateApplication)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermRefEdit)).Post("/api/v1/corporate/applications/{id}/items/{itemId}/attach", corpHandler.AttachDocument)
				protected.With(api.RequireAnyPermission(auditService, domain.PermDocDraftMaker, domain.PermDocCheckReview, domain.PermRefEdit)).Post("/api/v1/corporate/applications/{id}/items/{itemId}/detach", corpHandler.DetachDocument)
				protected.With(api.RequirePermission(auditService, domain.PermDocApprovePDT)).Post("/api/v1/corporate/applications/{id}/sign-pdt", corpHandler.SignPDT)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/corporate/applications/{id}/tabadol/submit", corpHandler.SubmitTabadol)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/corporate/applications/{id}/miph-receipt", corpHandler.RecordMIPHReceipt)
				protected.With(api.RequirePermission(auditService, domain.PermRefEdit)).Post("/api/v1/corporate/applications/{id}/grant", corpHandler.GrantLicense)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications/{id}/tabadol/audit", corpHandler.AuditTabadol)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications/{id}/tabadol/export-package", corpHandler.ExportTabadolPackage)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications/{id}/tabadol/package", corpHandler.ExportTabadolPackage)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/applications/{id}/bordereau-miph", corpHandler.GetMIPHBordereau)
				protected.With(api.RequirePermission(auditService, domain.PermRefView)).Get("/api/v1/corporate/licenses", corpHandler.ListLicenses)
			}
		})
	}

	// Portail Public de Vérification QR-Code ANPP (accès sans authentification préalable)
	if reportHandler != nil {
		r.Get("/verify/{sha256}", reportHandler.VerifyReportPublic)
		r.Get("/api/v1/public/verify/{sha256}", reportHandler.VerifyReportPublic)
	}

	// 4. Lancement du serveur HTTP avec arrêt gracieux
	serverAddr := fmt.Sprintf(":%d", cfg.Port)
	srv := &http.Server{
		Addr:              serverAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // DB-04 : autoriser uploads CTD volumineux & restore .sanad sans coupure à 30s
		WriteTimeout:      5 * time.Minute, // DB-04 : autoriser exports .sanad, appels LLM (95s) & provisioning Silo (120s)
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 Mo max pour les en-têtes HTTP (CONC-02)
	}

	go func() {
		log.Printf("[Serveur] Démarré avec succès sur http://localhost%s", serverAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[FATAL] Erreur d'écoute HTTP : %v", err)
		}
	}()

	// Capture des signaux d'arrêt (SIGINT, SIGTERM)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("[Serveur] Arrêt gracieux en cours...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[ERREUR] Échec de l'arrêt gracieux : %v", err)
	}
	log.Println("[Serveur] Arrêté proprement.")
}

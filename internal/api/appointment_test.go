package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

func TestAppointmentAndRegulatoryWatchAPI(t *testing.T) {
	db := getTestDB(t)
	if db == nil {
		return
	}
	defer db.Close()

	ctx := context.Background()
	testOrgID := uuid.New()
	orgSlug := "org-test-appreg-" + testOrgID.String()[:8]

	defer func() {
		_, _ = db.Pool.Exec(context.Background(), `
			DELETE FROM anpp_deposit_appointments WHERE organization_id = $1;
			DELETE FROM regulatory_watch_items WHERE organization_id = $1;
			DELETE FROM users WHERE organization_id = $1;
			DELETE FROM organizations WHERE id = $1;
		`, testOrgID)
	}()

	// 1. Organisation de test
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, miph_license_number, technical_director_name)
		VALUES ($1, $2, 'Laboratoires Veille & Séances ANPP', 'MIPH-2026-APPREG', 'Dr. Yacine Benkhalid')
	`, testOrgID, orgSlug)
	if err != nil {
		t.Fatalf("échec création organisation: %v", err)
	}

	// 2. Utilisateur test
	dtUserID := uuid.New()
	pwdHash, _ := auth.HashPassword("TestPass123!#", nil)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, 'dt-appreg@test.dz', $3, 'Yacine', 'B.', 'directeur_technique', TRUE)
	`, dtUserID, testOrgID, pwdHash)
	if err != nil {
		t.Fatalf("échec création utilisateur: %v", err)
	}

	auditService := audit.NewService(db.Pool)
	dossierRepo := repository.NewDossierRepository(db.Pool)
	appRepo := repository.NewAppointmentRepository(db.Pool)
	regRepo := repository.NewRegulatoryWatchRepository(db.Pool)

	appHandler := NewAppointmentHandler(appRepo, dossierRepo, auditService)
	regHandler := NewRegulatoryWatchHandler(regRepo, auditService)

	dtUser := &auth.SessionUser{
		UserID:         dtUserID,
		OrganizationID: testOrgID,
		Email:          "dt-appreg@test.dz",
		FirstName:      "Yacine",
		LastName:       "B.",
		Role:           "directeur_technique",
		Permissions:    []string{string(domain.PermDossierView), string(domain.PermDossierCreate), string(domain.PermRefView), string(domain.PermRefEdit)},
	}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := context.WithValue(req.Context(), UserContextKey, dtUser)
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})

	r.Get("/api/v1/appointments", appHandler.ListAppointments)
	r.Post("/api/v1/appointments", appHandler.CreateAppointment)
	r.Get("/api/v1/appointments/{appId}", appHandler.GetAppointment)
	r.Put("/api/v1/appointments/{appId}/status", appHandler.UpdateAppointmentStatus)

	r.Get("/api/v1/regulatory-watch", regHandler.ListRegulatoryWatch)
	r.Post("/api/v1/regulatory-watch", regHandler.CreateRegulatoryWatchItem)
	r.Get("/api/v1/regulatory-watch/{itemId}", regHandler.GetRegulatoryWatchItem)
	r.Put("/api/v1/regulatory-watch/{itemId}/analysis", regHandler.UpdateRegulatoryWatchAnalysis)

	// =========================================================================
	// Test 1 : Création d'un rendez-vous de séance ANPP
	// =========================================================================
	schedDate := time.Now().UTC().Add(4 * 24 * time.Hour).Format(time.RFC3339)
	createAppPayload := map[string]any{
		"appointment_type": "seance_commission",
		"scheduled_at":     schedDate,
		"location":         "ANPP - Salle des Commissions N°1, Dely Ibrahim",
		"slot_reference":   "RDV-ANPP-2026-N°0892",
		"contact_officer":  "Dr. Ziani (Président de Commission)",
		"notes":            "Audition contradictoire sur les données de bioéquivalence.",
	}
	bodyBytes, _ := json.Marshal(createAppPayload)

	req := httptest.NewRequest("POST", "/api/v1/appointments", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Test 1: statut attendu 201, reçu %d: %s", rr.Code, rr.Body.String())
	}

	var createdApp domain.ANPPAppointment
	json.Unmarshal(rr.Body.Bytes(), &createdApp)
	if createdApp.SlotReference != "RDV-ANPP-2026-N°0892" {
		t.Errorf("Test 1: slot reference mismatch: %s", createdApp.SlotReference)
	}
	t.Logf("Test 1 PASS: Rendez-vous ANPP créé avec succès (ID: %s)", createdApp.ID)

	// =========================================================================
	// Test 2 : Liste des rendez-vous et calcul d'urgence J <= 7
	// =========================================================================
	req = httptest.NewRequest("GET", "/api/v1/appointments?upcoming=true", nil)
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Test 2: statut attendu 200, reçu %d: %s", rr.Code, rr.Body.String())
	}

	var listAppResp struct {
		Appointments []domain.ANPPAppointment `json:"appointments"`
		Total        int                      `json:"total"`
		UrgentCount  int                      `json:"urgent_count"`
	}
	json.Unmarshal(rr.Body.Bytes(), &listAppResp)

	if listAppResp.Total == 0 || listAppResp.UrgentCount == 0 {
		t.Errorf("Test 2: attendu au moins 1 rendez-vous urgent (dans 4 jours), reçu %d (total: %d)", listAppResp.UrgentCount, listAppResp.Total)
	}
	t.Logf("Test 2 PASS: Liste des rendez-vous ANPP (Total: %d, Urgents J<=7: %d)", listAppResp.Total, listAppResp.UrgentCount)

	// =========================================================================
	// Test 3 : Changement de statut du rendez-vous vers 'confirme_anpp'
	// =========================================================================
	statusPayload := `{"status": "confirme_anpp", "notes": "Convocation officielle reçue par courriel le 14/11"}`
	req = httptest.NewRequest("PUT", "/api/v1/appointments/"+createdApp.ID.String()+"/status", bytes.NewBufferString(statusPayload))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Test 3: statut attendu 200, reçu %d: %s", rr.Code, rr.Body.String())
	}
	var updatedApp domain.ANPPAppointment
	json.Unmarshal(rr.Body.Bytes(), &updatedApp)
	if updatedApp.Status != domain.AppointmentStatusConfirmeANPP {
		t.Errorf("Test 3: statut attendu confirme_anpp, reçu %s", updatedApp.Status)
	}
	t.Logf("Test 3 PASS: Statut du rendez-vous mis à jour vers confirme_anpp")

	// =========================================================================
	// Test 4 : Création d'un texte de Veille Réglementaire JORADP
	// =========================================================================
	regPayload := map[string]any{
		"title_fr":          "Nouvelles Normes d'Essais de Dissolution In Vitro",
		"title_ar":          "معايير جديدة لاختبارات الانحلال المخبري",
		"legal_reference":   "Circulaire ANPP N° 04/2026",
		"joradp_number":     "Bulletin Officiel ANPP N° 12",
		"published_date":    "2026-06-01",
		"effective_date":    "2026-07-01",
		"category":          "enregistrement_amm",
		"impact_level":      "critique",
		"summary_fr":        "Harmonisation des profils de dissolution comparative à pH 1.2, 4.5 et 6.8 selon ICH Q4B.",
		"compliance_status": "plan_action_requis",
	}
	bodyBytes, _ = json.Marshal(regPayload)

	req = httptest.NewRequest("POST", "/api/v1/regulatory-watch", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Test 4: statut attendu 201, reçu %d: %s", rr.Code, rr.Body.String())
	}
	var createdReg domain.RegulatoryWatchItem
	json.Unmarshal(rr.Body.Bytes(), &createdReg)
	if createdReg.LegalReference != "Circulaire ANPP N° 04/2026" {
		t.Errorf("Test 4: legal reference mismatch")
	}
	t.Logf("Test 4 PASS: Texte de veille réglementaire enregistré (ID: %s)", createdReg.ID)

	// =========================================================================
	// Test 5 : Mise à jour de l'analyse d'impact et conformité
	// =========================================================================
	analysisPayload := `{"impact_analysis": "Études de dissolution complémentaires réalisées au laboratoire de contrôle; conformité atteinte.", "compliance_status": "conforme"}`
	req = httptest.NewRequest("PUT", "/api/v1/regulatory-watch/"+createdReg.ID.String()+"/analysis", bytes.NewBufferString(analysisPayload))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Test 5: statut attendu 200, reçu %d: %s", rr.Code, rr.Body.String())
	}
	var updatedReg domain.RegulatoryWatchItem
	json.Unmarshal(rr.Body.Bytes(), &updatedReg)
	if updatedReg.ComplianceStatus != domain.ComplianceStatusConforme {
		t.Errorf("Test 5: statut attendu conforme, reçu %s", updatedReg.ComplianceStatus)
	}
	t.Logf("Test 5 PASS: Analyse d'impact mise à jour et statut passé à conforme")
}

func TestRegulatoryWatchEmbeddedPDFsSyncAndServe(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}

	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non disponible, test ignoré : %v", err)
		return
	}
	defer db.Close()

	testOrgID := uuid.New()
	orgSlug := "lab-pdf-" + testOrgID.String()[:8]
	defer func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM organizations WHERE id = $1", testOrgID)
	}()

	_, err = db.Pool.Exec(ctx, `INSERT INTO organizations (id, slug, legal_name, is_active) VALUES ($1, $2, 'Labo PDF Veille', true)`, testOrgID, orgSlug)
	if err != nil {
		t.Fatalf("création org: %v", err)
	}

	// Simuler une ligne insérée par la migration 038 puis synchroniser le PDF binaire en base
	var itemID uuid.UUID
	err = db.Pool.QueryRow(ctx, `
		INSERT INTO regulatory_watch_items (
			organization_id, title_fr, legal_reference, published_date, effective_date,
			category, impact_level, summary_fr, compliance_status, document_filename
		) VALUES (
			$1, 'Ligne Directrice Inspections (LD-DVIV04/V01)', 'LD-DVIV04/V01', '2024-09-01', '2024-09-01',
			'bpf_inspection', 'critique', 'Test PDF embarqué en base', 'en_vigueur', 'ld_dviv04_inspections.pdf'
		) RETURNING id
	`, testOrgID).Scan(&itemID)
	if err != nil {
		t.Fatalf("insertion item veille: %v", err)
	}

	database.SyncGuidelinePDFsToDB(ctx, db.Pool)

	regRepo := repository.NewRegulatoryWatchRepository(db.Pool)
	regHandler := NewRegulatoryWatchHandler(regRepo, audit.NewService(db.Pool))

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			su := &auth.SessionUser{
				UserID:         uuid.New(),
				OrganizationID: testOrgID,
				Email:          "pdt@test.dz",
				Role:           "directeur_technique",
			}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, su)))
		})
	})
	r.Get("/api/v1/regulatory-watch", regHandler.ListRegulatoryWatch)
	r.Get("/api/v1/regulatory-watch/{itemId}/pdf", regHandler.DownloadRegulatoryWatchPDF)

	req := httptest.NewRequest("GET", "/api/v1/regulatory-watch/"+itemID.String()+"/pdf", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("statut attendu 200, reçu %d: %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type attendu application/pdf, reçu %q", ct)
	}
	if !bytes.HasPrefix(rr.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("signature PDF manquante dans la réponse (%d octets)", rr.Body.Len())
	}
}

func TestCentralizedAndHybridRegulatoryWatch(t *testing.T) {
	db := getTestDB(t)
	if db == nil {
		return
	}
	defer db.Close()

	ctx := context.Background()
	orgA := uuid.New()
	orgB := uuid.New()
	userA := uuid.New()
	globalRef := "TEST-GLOBAL-" + orgA.String()[:8]

	defer func() {
		_, _ = db.Pool.Exec(context.Background(), `
			DELETE FROM regulatory_watch_items WHERE legal_reference = $1;
			DELETE FROM regulatory_watch_items WHERE organization_id IN ($2, $3);
			DELETE FROM users WHERE id = $4;
			DELETE FROM organizations WHERE id IN ($2, $3);
		`, globalRef, orgA, orgB, userA)
	}()

	_, err := db.Pool.Exec(ctx, `
		INSERT INTO organizations (id, slug, legal_name, is_active)
		VALUES ($1, $2, 'Labo Alpha Watch', true), ($3, $4, 'Labo Beta Watch', true)
	`, orgA, "alpha-w-"+orgA.String()[:8], orgB, "beta-w-"+orgB.String()[:8])
	if err != nil {
		t.Fatalf("création orgs: %v", err)
	}
	pwdHash, _ := auth.HashPassword("TestPass123!#", nil)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, $4, 'DT', 'Alpha', 'directeur_technique', true)
	`, userA, orgA, "dt-w-"+orgA.String()[:8]+"@alpha.dz", pwdHash)
	if err != nil {
		t.Fatalf("création userA: %v", err)
	}

	regRepo := repository.NewRegulatoryWatchRepository(db.Pool)
	auditSvc := audit.NewService(db.Pool)
	regHandler := NewRegulatoryWatchHandler(regRepo, auditSvc)
	saHandler := NewSuperAdminHandler(db.Pool, nil, auditSvc)

	// 1. Super-Admin publie un texte officiel global (sans duplication)
	globalItem, err := regRepo.CreateGlobalWatchItem(ctx, &domain.RegulatoryWatchItem{
		TitleFR:          "Note Officielle ANPP Centralisée",
		LegalReference:   globalRef,
		JORADPNumber:     "JORADP Test 2026",
		PublishedDate:    time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		EffectiveDate:    time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Category:         domain.RegCatBPFInspection,
		ImpactLevel:      domain.ImpactLevelCritique,
		SummaryFR:        "Texte global partagé sans duplication.",
		ComplianceStatus: domain.ComplianceStatusEnVigueur,
	}, []byte("%PDF-1.4\n%test\n"), "note-anpp.pdf")
	if err != nil {
		t.Fatalf("CreateGlobalWatchItem: %v", err)
	}
	if !globalItem.IsGlobal || globalItem.OrganizationID != nil {
		t.Fatalf("attendu IsGlobal=true et OrganizationID=nil")
	}

	// Vérifier qu'une seule ligne existe en base pour cette référence
	var rowCount int
	_ = db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM regulatory_watch_items WHERE legal_reference = $1", globalRef).Scan(&rowCount)
	if rowCount != 1 {
		t.Fatalf("attendu 1 seule ligne globale en base, reçu %d", rowCount)
	}

	// 2. OrgA et OrgB voient toutes deux le texte global et l'évaluent indépendamment
	if _, err := regRepo.UpdateRegulatoryWatchAnalysis(ctx, orgA, globalItem.ID, "Conforme chez Alpha", domain.ComplianceStatusConforme); err != nil {
		t.Fatalf("UpdateRegulatoryWatchAnalysis orgA: %v", err)
	}
	if _, err := regRepo.UpdateRegulatoryWatchAnalysis(ctx, orgB, globalItem.ID, "CAPA ouverte chez Beta", domain.ComplianceStatusPlanActionRequis); err != nil {
		t.Fatalf("UpdateRegulatoryWatchAnalysis orgB: %v", err)
	}

	gotA, err := regRepo.GetRegulatoryWatchItem(ctx, orgA, globalItem.ID)
	if err != nil || gotA.ComplianceStatus != domain.ComplianceStatusConforme || gotA.ImpactAnalysis != "Conforme chez Alpha" {
		t.Fatalf("évaluation orgA incorrecte: %+v err=%v", gotA, err)
	}
	gotB, err := regRepo.GetRegulatoryWatchItem(ctx, orgB, globalItem.ID)
	if err != nil || gotB.ComplianceStatus != domain.ComplianceStatusPlanActionRequis || gotB.ImpactAnalysis != "CAPA ouverte chez Beta" {
		t.Fatalf("évaluation orgB incorrecte: %+v err=%v", gotB, err)
	}

	// 3. OrgA crée un texte privé : OrgB ne doit pas le voir ; OrgA ne peut pas modifier/supprimer le texte global (403)
	rA := chi.NewRouter()
	rA.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			su := &auth.SessionUser{UserID: userA, OrganizationID: orgA, Email: "dt@alpha.dz", Role: "directeur_technique"}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, su)))
		})
	})
	rA.Post("/api/v1/regulatory-watch", regHandler.CreateRegulatoryWatchItem)
	rA.Put("/api/v1/regulatory-watch/{itemId}", regHandler.UpdatePrivateWatchItem)
	rA.Delete("/api/v1/regulatory-watch/{itemId}", regHandler.DeletePrivateWatchItem)

	privPayload := `{"title_fr":"SOP Interne Alpha","legal_reference":"SOP-ALPHA-01","published_date":"2026-12-01","summary_fr":"Procédure interne privée"}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/regulatory-watch", bytes.NewBufferString(privPayload))
	rrCreate := httptest.NewRecorder()
	rA.ServeHTTP(rrCreate, reqCreate)
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("création texte privé attendu 201, reçu %d: %s", rrCreate.Code, rrCreate.Body.String())
	}
	var privCreated domain.RegulatoryWatchItem
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &privCreated)
	if privCreated.IsGlobal {
		t.Fatalf("le texte privé ne doit pas être marqué is_global")
	}

	// OrgB ne doit pas voir le texte privé d'OrgA
	if _, err := regRepo.GetRegulatoryWatchItem(ctx, orgB, privCreated.ID); err != repository.ErrNotFound {
		t.Fatalf("OrgB ne devrait pas voir le texte privé d'OrgA, err=%v", err)
	}

	// OrgA tente de supprimer le texte global -> 403 Forbidden
	reqDelGlobal := httptest.NewRequest("DELETE", "/api/v1/regulatory-watch/"+globalItem.ID.String(), nil)
	rrDelGlobal := httptest.NewRecorder()
	rA.ServeHTTP(rrDelGlobal, reqDelGlobal)
	if rrDelGlobal.Code != http.StatusForbidden {
		t.Fatalf("suppression texte global par tenant attendue 403, reçu %d", rrDelGlobal.Code)
	}

	// OrgA peut modifier et supprimer son propre texte privé
	reqUpdPriv := httptest.NewRequest("PUT", "/api/v1/regulatory-watch/"+privCreated.ID.String(), bytes.NewBufferString(`{"title_fr":"SOP Interne Alpha v2","legal_reference":"SOP-ALPHA-01","published_date":"2026-12-01","summary_fr":"Procédure interne privée mise à jour"}`))
	rrUpdPriv := httptest.NewRecorder()
	rA.ServeHTTP(rrUpdPriv, reqUpdPriv)
	if rrUpdPriv.Code != http.StatusOK {
		t.Fatalf("maj texte privé attendue 200, reçu %d: %s", rrUpdPriv.Code, rrUpdPriv.Body.String())
	}

	reqDelPriv := httptest.NewRequest("DELETE", "/api/v1/regulatory-watch/"+privCreated.ID.String(), nil)
	rrDelPriv := httptest.NewRecorder()
	rA.ServeHTTP(rrDelPriv, reqDelPriv)
	if rrDelPriv.Code != http.StatusOK {
		t.Fatalf("suppression texte privé attendue 200, reçu %d", rrDelPriv.Code)
	}

	// 4. Export .pkg et SiloSyncWatch (idempotent)
	reqPkg := httptest.NewRequest("GET", "/api/v1/super-admin/regulatory-watch/export-pkg", nil)
	rrPkg := httptest.NewRecorder()
	saHandler.ExportGlobalWatchPkg(rrPkg, reqPkg)
	if rrPkg.Code != http.StatusOK {
		t.Fatalf("ExportGlobalWatchPkg attendu 200, reçu %d", rrPkg.Code)
	}

	reqSync := httptest.NewRequest("POST", "/api/v1/internal/silo/sync-watch", bytes.NewReader(rrPkg.Body.Bytes()))
	rrSync := httptest.NewRecorder()
	saHandler.SiloSyncWatch(rrSync, reqSync)
	if rrSync.Code != http.StatusOK {
		t.Fatalf("SiloSyncWatch attendu 200, reçu %d: %s", rrSync.Code, rrSync.Body.String())
	}
	var syncRes map[string]any
	_ = json.Unmarshal(rrSync.Body.Bytes(), &syncRes)
	if syncRes["status"] != "synced" {
		t.Fatalf("résultat SiloSyncWatch inattendu: %+v", syncRes)
	}

	// Vérifier que la mise à jour de compliance_status est bien détectée et appliquée lors d'un sync
	_, updCount, _, err := regRepo.UpsertGlobalWatchSyncItems(ctx, []repository.GlobalWatchSyncItem{{
		TitleFR:          globalItem.TitleFR,
		LegalReference:   globalRef,
		JORADPNumber:     globalItem.JORADPNumber,
		PublishedDate:    globalItem.PublishedDate,
		EffectiveDate:    globalItem.EffectiveDate,
		Category:         globalItem.Category,
		ImpactLevel:      globalItem.ImpactLevel,
		SummaryFR:        globalItem.SummaryFR,
		ComplianceStatus: domain.ComplianceStatusPlanActionRequis,
	}}, nil)
	if err != nil {
		t.Fatalf("UpsertGlobalWatchSyncItems status change: %v", err)
	}
	if updCount != 1 {
		t.Fatalf("attendu updated=1 lors du changement de compliance_status, reçu %d", updCount)
	}
	refreshedGlobal, err := regRepo.GetGlobalWatchItem(ctx, globalItem.ID)
	if err != nil || refreshedGlobal.ComplianceStatus != domain.ComplianceStatusPlanActionRequis {
		t.Fatalf("compliance_status global non synchronisé: %+v err=%v", refreshedGlobal, err)
	}
}

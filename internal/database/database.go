package database

import (
	"context"
	"embed"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	migrationsMu sync.Mutex
	migratedDSNs = make(map[string]bool)
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DB wraps the pgxpool.Pool
type DB struct {
	Pool *pgxpool.Pool
	dsn  string
}

// Connect initializes the PostgreSQL connection pool and runs pending migrations
func Connect(ctx context.Context, databaseURL string) (*DB, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("erreur de configuration PostgreSQL: %w", err)
	}

	// Performance et stabilité BPF
	config.MaxConns = 25
	config.MinConns = 5
	config.MaxConnLifetime = 1 * time.Hour
	config.MaxConnIdleTime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("impossible de créer le pool de connexions PostgreSQL: %w", err)
	}

	// Test ping
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return nil, fmt.Errorf("impossible de joindre le serveur PostgreSQL: %w", err)
	}

	db := &DB{Pool: pool, dsn: databaseURL}

	// Exécution des migrations SQL (une seule fois par processus et par DSN)
	if err := db.RunMigrations(ctx); err != nil {
		return nil, fmt.Errorf("échec de l'application des migrations: %w", err)
	}

	log.Println("[PostgreSQL] Connexion établie et schéma vérifié avec succès.")
	return db, nil
}

const migrationAdvisoryLockID int64 = 748291035619 // Clé fixe PostgreSQL pour sérialiser RunMigrations inter-processus

// RunMigrations applies embedded migration files
func (db *DB) RunMigrations(ctx context.Context) error {
	migrationsMu.Lock()
	defer migrationsMu.Unlock()
	if db.dsn != "" && migratedDSNs[db.dsn] {
		return nil
	}

	// Verrou consultatif PostgreSQL sur une connexion dédiée pour empêcher deux processus
	// (ex. packages de tests CI en parallèle sur une base vierge) d'exécuter les DDL simultanément.
	lockConn, err := db.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquisition de connexion pour verrou de migration impossible: %w", err)
	}
	defer lockConn.Release()
	if _, err := lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return fmt.Errorf("acquisition du verrou de migration PostgreSQL impossible: %w", err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()
	migrationFiles := []string{
		"migrations/001_initial_schema.sql",
		"migrations/002_establishments_and_products.sql",
		"migrations/003_ged_vault_alcoa.sql",
		"migrations/004_anpp_ctd_dossiers.sql",
		"migrations/005_rbac_and_dynamic_permissions.sql",
		"migrations/006_consultant_guest_cloisonnement.sql",
		"migrations/007_industrial_and_commercial_secrecy.sql",
		"migrations/008_foreign_manufacturer_and_cpp.sql",
		"migrations/009_medical_devices_traceability_and_crud.sql",
		"migrations/010_anpp_deficiency_letters_and_tracking.sql",
		"migrations/011_anpp_fee_schedules_and_payment_slips.sql",
		"migrations/012_anpp_appointments_and_regulatory_watch.sql",
		"migrations/013_maker_checker_workflow_and_reporting.sql",
		"migrations/014_api_holder_role_and_branding.sql",
		"migrations/015_realign_checklist_departments.sql",
		"migrations/016_smart_planning_working_days.sql",
		"migrations/017_algerian_holidays.sql",
		"migrations/018_algerian_holidays_aid_3_days.sql",
		"migrations/019_anpp_ich_master_templates.sql",
		"migrations/020_pharmacien_assistant_and_dt_delegations.sql",
		"migrations/021_tenant_regulatory_settings_and_fees.sql",
		"migrations/022_harden_admin_lab_need_to_know.sql",
		"migrations/023_sod_prevent_self_granting_and_admin_lab_escalation.sql",
		"migrations/024_volet_1a4_payment_slip_verification_and_fx_attestation.sql",
		"migrations/025_volet_1a5_presubmission_and_cost_consolidation.sql",
		"migrations/026_anpp_variations_engine.sql",
		"migrations/027_dm_homologation_and_regularization.sql",
		"migrations/028_dm_post_homologation_modifications.sql",
		"migrations/029_optimize_query_and_foreign_key_indexes.sql",
		"migrations/030_miph_corporate_agrements_and_tabadol.sql",
		"migrations/031_granular_corporate_checklist_items.sql",
		"migrations/032_audit_logs_location.sql",
		"migrations/033_jalon_2_7bis_decret_21_82_and_regulatory_watch.sql",
		"migrations/034_granular_all_corporate_checklists.sql",
		"migrations/035_restrict_assistant_audit_view_to_interim.sql",
		"migrations/036_dt_permanent_delegations.sql",
		"migrations/037_import_lot_releases.sql",
		"migrations/038_regulatory_watch_embedded_pdfs.sql",
		"migrations/039_reliance_pathway.sql",
		"migrations/040_lot_recalls.sql",
		"migrations/041_inspections_capa_and_de_status.sql",
		"migrations/042_anpp_form_drafts.sql",
		"migrations/043_anpp_template_overrides.sql",
		"migrations/044_public_leads.sql",
		"migrations/045_iso13485_qms_md.sql",
		"migrations/046_ged_full_text_search.sql",
		"migrations/047_saas_accounts_subscriptions.sql",
		"migrations/048_saas_tenant_isolation_mode.sql",
		"migrations/049_public_leads_status.sql",
		"migrations/050_public_leads_plan_options.sql",
		"migrations/051_public_leads_quotes.sql",
		"migrations/052_global_regulatory_watch.sql",
		"migrations/053_silo_auto_provisioning.sql",
		"migrations/054_ged_encryption_keys.sql",
		"migrations/055_jalon_2_11_dce_completion.sql",
		"migrations/056_pharmacovigilance_bppv_v2.sql",
		"migrations/057_pharmacovigilance_bppv_lot2.sql",
		"migrations/058_scanner_ocr_config.sql",
		"migrations/059_demo_prospect_passes.sql",
		"migrations/060_joradp_embedded_a4_pdfs.sql",
		"migrations/061_joradp_prio5_2025_2026_pdfs.sql",
		"migrations/062_joradp_importation_2025.sql",
		"migrations/063_promote_joradp_to_global_watch.sql",
		"migrations/064_complete_100pct_watch_pdfs.sql",
		"migrations/065_sanad_assistant_kb.sql",
		"migrations/066_assistant_fuzzy_unaccent_search.sql",
		"migrations/067_joradp_arretes_2020_2021_and_notes_anpp_2026.sql",
		"migrations/068_conformite_notes_anpp_2026.sql",
		"migrations/069_assistant_code_derived_context.sql",
		"migrations/070_audit_logs_hash_chain.sql",
		"migrations/071_jalon_2_5_extranet_asmf_qta.sql",
		"migrations/072_jalon_2_14_virtual_inspection_room.sql",
		"migrations/073_jalon_2_10_signed_reg_packages.sql",
		"migrations/074_jalon_3_7_sanad_eqms.sql",
		"migrations/075_inspection_room_eqms_scope.sql",
		"migrations/076_jalon_3_1_ai_copilot.sql",
		"migrations/077_vss_commitments.sql",
		"migrations/078_jalon_3_8_sanad_wms_core.sql",
		"migrations/079_jalon_3_8_qc_ebmr.sql",
		"migrations/080_note_66_2026_acp_toggle.sql",
	}

	for _, file := range migrationFiles {
		sqlContent, err := migrationFS.ReadFile(file)
		if err != nil {
			return fmt.Errorf("lecture du fichier de migration %s impossible: %w", file, err)
		}

		_, err = db.Pool.Exec(ctx, string(sqlContent))
		if err != nil {
			return fmt.Errorf("exécution de la migration %s échouée: %w", file, err)
		}
		log.Printf("[Migration] %s appliquée avec succès.", file)
	}

	if db.dsn != "" {
		migratedDSNs[db.dsn] = true
	}
	return nil
}

// Close closes the connection pool
func (db *DB) Close() {
	if db.Pool != nil {
		db.Pool.Close()
	}
}

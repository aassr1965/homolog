package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/config"
)

var validIdentifierRegex = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// SanadManifest (alias HomologManifest) décrit l'inventaire cryptographique et les métadonnées de l'archive .sanad
type HomologManifest struct {
	Version          string            `json:"version"`
	Format           string            `json:"format"`
	CreatedAt        time.Time         `json:"created_at"`
	CreatedByEmail   string            `json:"created_by_email"`
	CreatedByRole    string            `json:"created_by_role"`
	OrganizationID   string            `json:"organization_id"`
	OrganizationSlug string            `json:"organization_slug"`
	OrganizationName string            `json:"organization_name"`
	TableCounts      map[string]int    `json:"table_counts"`
	TablesChecksums  map[string]string `json:"tables_checksums,omitempty"` // table_name -> sha256(database/<table>.json)
	FilesCount       int               `json:"files_count"`
	TotalSizeBytes   int64             `json:"total_size_bytes"`
	BlobsChecksums   map[string]string `json:"blobs_checksums"` // sha256_hash -> sha256_hash
	ArchiveSeal      string            `json:"archive_seal"`
}

// SanadManifest est l'alias officiel du manifeste d'archive universelle Sanad Pharma
type SanadManifest = HomologManifest

// ExportHomologArchive génère une archive universelle complète et auto-suffisante .sanad (tar.gz)
func (h *SystemHandler) ExportHomologArchive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := GetSessionUser(ctx)
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	// Contrôle d'habilitation : Seuls les rôles administrateurs techniques ou le Pharmacien DT peuvent exporter l'archive souveraine
	if !user.HasPermission("SYS_MAINT") && user.Role != "directeur_technique" && user.Role != "admin_laboratoire" {
		writeJSONError(w, http.StatusForbidden, "Accès refusé : L'export de l'archive universelle requiert l'habilitation SYS_MAINT ou Pharmacien DT (1.A.7)")
		return
	}

	// Détermination de l'organisation cible (cloisonnement multi-tenant strict — SEC-01 : seul super_admin_editeur peut cibler un autre org_id)
	isSuperAdmin := user.Role == "super_admin_editeur"
	targetOrgID := user.OrganizationID
	if reqOrg := strings.TrimSpace(r.URL.Query().Get("org_id")); reqOrg != "" {
		parsed, err := uuid.Parse(reqOrg)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Identifiant org_id invalide")
			return
		}
		if parsed != user.OrganizationID {
			if !isSuperAdmin {
				writeJSONError(w, http.StatusForbidden, "Accès refusé : l'export inter-tenants est réservé exclusivement au Super-Admin Éditeur")
				return
			}
			targetOrgID = parsed
		}
	}

	var orgSlug, orgName string
	err := h.pool.QueryRow(ctx, "SELECT slug, legal_name FROM organizations WHERE id = $1", targetOrgID).Scan(&orgSlug, &orgName)
	if err != nil {
		orgSlug = user.OrganizationSlug
		orgName = user.OrganizationName
	}

	now := time.Now().UTC()
	archiveFilename := fmt.Sprintf("sanad-archive-%s-%s.sanad", orgSlug, now.Format("20060102-150405"))

	// 1. Collecte structurée des données de la base (filtrée strictement par organisation)
	tablesData, tableCounts, err := h.dumpTablesData(ctx, targetOrgID)
	if err != nil {
		log.Printf("[ERREUR BACKUP] Échec dump tables : %v", err)
		log.Printf("[Backup] Erreur capture données de base : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la capture des données de base")
		return
	}

	// 2. Collecte des métadonnées des fichiers du coffre-fort CAS (filtrée strictement par organisation)
	storagePath := "./data/storage"
	if h.cfg != nil && h.cfg.StoragePath != "" {
		storagePath = h.cfg.StoragePath
	}

	blobsChecksums, casFiles, totalBlobsSize, err := h.collectCASFiles(ctx, targetOrgID, storagePath)
	if err != nil {
		log.Printf("[ERREUR BACKUP] Échec scan CAS : %v", err)
		log.Printf("[Backup] Erreur inventaire stockage CAS : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de l'inventaire du stockage CAS")
		return
	}

	// Calcul des empreintes SHA-256 de chaque fichier SQL JSON (GXP-05)
	tablesChecksums := make(map[string]string, len(tablesData))
	for tblName, dataBytes := range tablesData {
		sum := sha256.Sum256(dataBytes)
		tablesChecksums[tblName] = hex.EncodeToString(sum[:])
	}

	// 3. Préparation du manifeste officiel de conformité ALCOA+
	manifest := HomologManifest{
		Version:          "1.1.0",
		Format:           "SANAD_PORTABLE_ARCHIVE_V1",
		CreatedAt:        now,
		CreatedByEmail:   user.Email,
		CreatedByRole:    user.Role,
		OrganizationID:   targetOrgID.String(),
		OrganizationSlug: orgSlug,
		OrganizationName: orgName,
		TableCounts:      tableCounts,
		TablesChecksums:  tablesChecksums,
		FilesCount:       len(casFiles),
		TotalSizeBytes:   totalBlobsSize,
		BlobsChecksums:   blobsChecksums,
	}

	// Calcul de l'empreinte de scellement
	manifestJSONRaw, _ := json.MarshalIndent(manifest, "", "  ")
	sealHash := sha256.Sum256(manifestJSONRaw)
	manifest.ArchiveSeal = hex.EncodeToString(sealHash[:])
	manifestJSONFinal, _ := json.MarshalIndent(manifest, "", "  ")

	// 4. Flux de sortie HTTP avec compression Gzip et Tar
	w.Header().Set("Content-Type", "application/x-gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", archiveFilename))
	w.Header().Set("X-Sanad-Seal", manifest.ArchiveSeal)
	w.Header().Set("X-Homolog-Seal", manifest.ArchiveSeal)

	gw := gzip.NewWriter(w)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	// 5. Ajout du manifest.json dans l'archive
	if err := addBytesToTar(tw, "manifest.json", manifestJSONFinal, now); err != nil {
		log.Printf("[ERREUR TAR] manifest.json: %v", err)
		return
	}

	// 6. Ajout des données de base de données au format JSON
	for tblName, dataBytes := range tablesData {
		tarPath := fmt.Sprintf("database/%s.json", tblName)
		if err := addBytesToTar(tw, tarPath, dataBytes, now); err != nil {
			log.Printf("[ERREUR TAR] %s: %v", tarPath, err)
			return
		}
	}

	// 7. Ajout des fichiers physiques du coffre-fort CAS
	for sha, fPath := range casFiles {
		tarPath := fmt.Sprintf("blobs/%s", sha)
		if err := addFileToTar(tw, tarPath, fPath, now); err != nil {
			log.Printf("[AVERTISSEMENT TAR] Fichier CAS manquant %s: %v", fPath, err)
		}
	}

	// 8. Enregistrement dans la piste d'audit immuable BPF
	if h.auditService != nil {
		_, _ = h.auditService.Log(ctx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SYSTEM_ARCHIVE_EXPORTED_SANAD",
			EntityType:     "ARCHIVE",
			EntityID:       archiveFilename,
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"filename":         archiveFilename,
				"sha256_seal":      manifest.ArchiveSeal,
				"tables_exported":  len(tablesData),
				"blobs_exported":   len(casFiles),
				"total_blobs_size": totalBlobsSize,
			},
		})
	}
}

// RestoreHomologArchive réceptionne une archive .sanad ou .homolog, valide son intégrité cryptographique et restaure l'instance
func (h *SystemHandler) RestoreHomologArchive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := GetSessionUser(ctx)
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	if !user.HasPermission("SYS_MAINT") && user.Role != "directeur_technique" && user.Role != "super_admin_editeur" {
		writeJSONError(w, http.StatusForbidden, "Accès refusé : La restauration d'une archive universelle requiert l'habilitation SYS_MAINT ou Pharmacien DT (1.A.7)")
		return
	}

	// Limite HTTP stricte 512 Mo contre les uploads abusifs (DoS)
	const maxArchiveUploadBytes = 512 << 20
	const maxEntryReadBytes = 100 << 20
	const maxTotalDecompressedBytes = 600 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxArchiveUploadBytes)

	// Limite d'upload 500 Mo pour les archives
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Fichier d'archive invalide ou taille supérieure à 500 Mo")
		return
	}

	file, header, err := r.FormFile("archive")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Le fichier d'archive (.sanad ou .homolog) est obligatoire")
		return
	}
	defer file.Close()

	lowerFilename := strings.ToLower(header.Filename)
	if !strings.HasSuffix(lowerFilename, ".sanad") && !strings.HasSuffix(lowerFilename, ".homolog") && !strings.HasSuffix(lowerFilename, ".tar.gz") {
		writeJSONError(w, http.StatusBadRequest, "Format non supporté : le fichier doit porter l'extension .sanad ou .homolog")
		return
	}

	// 1. Décompression Gzip
	gzr, err := gzip.NewReader(file)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "L'archive est corrompue ou n'est pas un fichier Gzip valide")
		return
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	// Variables de collecte (avec plafond anti Gzip/Tar Bomb)
	var manifestContent []byte
	var totalDecompressed int64
	databaseFiles := make(map[string][]byte)
	extractedBlobs := make(map[string][]byte)

	readBoundedEntry := func(rd io.Reader) ([]byte, error) {
		data, rerr := io.ReadAll(io.LimitReader(rd, maxEntryReadBytes+1))
		if rerr != nil {
			return nil, rerr
		}
		if int64(len(data)) > maxEntryReadBytes {
			return nil, fmt.Errorf("entrée d'archive dépassant la limite de sécurité (%d Mo)", maxEntryReadBytes>>20)
		}
		totalDecompressed += int64(len(data))
		if totalDecompressed > maxTotalDecompressedBytes {
			return nil, fmt.Errorf("taille totale décompressée dépassant le plafond de sécurité (anti Gzip Bomb)")
		}
		return data, nil
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Erreur de lecture du conteneur Tar : %v", err))
			return
		}

		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		cleanedName := filepath.Clean(hdr.Name)
		if cleanedName == "manifest.json" {
			data, rerr := readBoundedEntry(tr)
			if rerr != nil {
				writeJSONError(w, http.StatusRequestEntityTooLarge, rerr.Error())
				return
			}
			manifestContent = data
		} else if strings.HasPrefix(cleanedName, "database"+string(filepath.Separator)) || strings.HasPrefix(cleanedName, "database/") {
			data, rerr := readBoundedEntry(tr)
			if rerr != nil {
				writeJSONError(w, http.StatusRequestEntityTooLarge, rerr.Error())
				return
			}
			tblName := strings.TrimSuffix(filepath.Base(cleanedName), ".json")
			databaseFiles[tblName] = data
		} else if strings.HasPrefix(cleanedName, "blobs"+string(filepath.Separator)) || strings.HasPrefix(cleanedName, "blobs/") {
			sha := filepath.Base(cleanedName)
			blobData, rerr := readBoundedEntry(tr)
			if rerr != nil {
				writeJSONError(w, http.StatusRequestEntityTooLarge, rerr.Error())
				return
			}
			extractedBlobs[sha] = blobData
		}
	}

	// 2. Contrôle d'intégrité du manifeste
	if len(manifestContent) == 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, "Archive invalide : fichier manifest.json manquant")
		return
	}

	var manifest HomologManifest
	if err := json.Unmarshal(manifestContent, &manifest); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "Archive invalide : manifest.json non analysable")
		return
	}

	// Contrôle de cloisonnement strict multi-tenant EN PREMIER (SEC-01 / SEC-10)
	// Seul super_admin_editeur dispose des privilèges globaux inter-tenants et de restauration SaaS.
	// admin_systeme_local (SYS_MAINT) reste strictement cloisonné à son propre tenant.
	isSuperAdmin := user.Role == "super_admin_editeur"
	if !isSuperAdmin {
		if h.cfg != nil && h.cfg.DeploymentMode == config.ModeSaaS {
			writeJSONError(w, http.StatusForbidden, "Accès refusé : En mode Cloud SaaS, la restauration d'archive .sanad est réservée exclusivement au Super-Admin Éditeur")
			return
		}
		if strings.TrimSpace(manifest.OrganizationID) == "" || manifest.OrganizationID != user.OrganizationID.String() {
			writeJSONError(w, http.StatusForbidden, "Accès refusé : Tentative de restauration trans-tenant ou sans identifiant d'organisation non autorisée")
			return
		}
	}

	// Vérification OBLIGATOIRE de l'empreinte de scellement ArchiveSeal (LOG-01 / GXP-05)
	if strings.TrimSpace(manifest.ArchiveSeal) == "" {
		writeJSONError(w, http.StatusUnprocessableEntity, "Échec d'intégrité BPF : le sceau ArchiveSeal du manifeste est obligatoire")
		return
	}
	{
		sealCopy := manifest
		sealCopy.ArchiveSeal = ""
		rawForSeal, _ := json.MarshalIndent(sealCopy, "", "  ")
		calcSeal := sha256.Sum256(rawForSeal)
		if !strings.EqualFold(manifest.ArchiveSeal, hex.EncodeToString(calcSeal[:])) {
			writeJSONError(w, http.StatusUnprocessableEntity, "Échec d'intégrité BPF : le sceau ArchiveSeal du manifeste est invalide ou altéré")
			return
		}
	}

	// Vérification cryptographique SHA-256 de chaque fichier SQL JSON (GXP-05)
	if len(manifest.TablesChecksums) > 0 {
		for tblName, dataBytes := range databaseFiles {
			expectedHex, ok := manifest.TablesChecksums[tblName]
			if !ok {
				writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Échec d'intégrité BPF : table non référencée dans le manifeste (%s)", tblName))
				return
			}
			calcSum := sha256.Sum256(dataBytes)
			if !strings.EqualFold(expectedHex, hex.EncodeToString(calcSum[:])) {
				writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Échec d'intégrité BPF : le fichier database/%s.json a une empreinte SHA-256 altérée", tblName))
				return
			}
		}
	}

	// 3. Contrôle cryptographique SHA-256 de chaque blob extrait
	var verifiedBlobsCount int
	for sha, blobData := range extractedBlobs {
		calcSHA := sha256.Sum256(blobData)
		calcSHAHex := hex.EncodeToString(calcSHA[:])
		if !strings.EqualFold(sha, calcSHAHex) {
			writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Échec d'intégrité BPF : le blob %s a une empreinte altérée (%s)", sha, calcSHAHex))
			return
		}
		verifiedBlobsCount++
	}

	// 4. Restauration des données de base de données AVANT écriture disque (atomicité GXP-05 + garde-fous SEC-01/SEC-02)
	targetOrgID := user.OrganizationID
	if parsedOrg, parseErr := uuid.Parse(strings.TrimSpace(manifest.OrganizationID)); parseErr == nil && isSuperAdmin {
		targetOrgID = parsedOrg
	}
	var enforceOrgID string
	if !isSuperAdmin {
		enforceOrgID = user.OrganizationID.String()
	}
	storagePath := "./data/storage"
	if h.cfg != nil && h.cfg.StoragePath != "" {
		storagePath = h.cfg.StoragePath
	}
	restoredTables, err := h.restoreTablesData(ctx, databaseFiles, enforceOrgID, isSuperAdmin, targetOrgID.String(), storagePath)
	if err != nil {
		log.Printf("[ERREUR RESTORE] Tables: %v", err)
		writeJSONError(w, http.StatusForbidden, "Restauration refusée : violation d'intégrité ou d'isolation multi-tenant")
		return
	}

	// 5. Écriture des blobs dans le stockage physique CAS (chiffré AES-256-GCM + sharding tenant conforme)
	if h.storageProvider != nil {
		for sha, blobData := range extractedBlobs {
			if _, _, _, saveErr := h.storageProvider.SaveForTenant(ctx, targetOrgID.String(), bytes.NewReader(blobData)); saveErr != nil {
				log.Printf("[AVERTISSEMENT RESTORE] Impossible de restaurer le blob %s via StorageProvider: %v", sha, saveErr)
			}
		}
	} else {
		for sha, blobData := range extractedBlobs {
			shardDir := filepath.Join(storagePath, "tenants", targetOrgID.String(), sha[:2], sha[2:4])
			_ = os.MkdirAll(shardDir, 0750)
			targetPath := filepath.Join(shardDir, sha)
			if err := os.WriteFile(targetPath, blobData, 0440); err != nil {
				log.Printf("[AVERTISSEMENT RESTORE] Impossible d'écrire le blob %s: %v", targetPath, err)
			}
		}
	}

	// 6. Audit Trail BPF du succès de restauration
	if h.auditService != nil {
		_, _ = h.auditService.Log(ctx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SYSTEM_ARCHIVE_RESTORED_SANAD",
			EntityType:     "ARCHIVE",
			EntityID:       header.Filename,
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"filename":         header.Filename,
				"manifest_version": manifest.Version,
				"created_at_orig":  manifest.CreatedAt.Format(time.RFC3339),
				"orig_author":      manifest.CreatedByEmail,
				"tables_restored":  restoredTables,
				"blobs_verified":   verifiedBlobsCount,
				"seal":             manifest.ArchiveSeal,
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":          "ok",
		"message":         "Archive universelle Sanad Pharma (.sanad) restaurée avec succès et intégrité 100% vérifiée",
		"tables_restored": len(restoredTables),
		"blobs_verified":  verifiedBlobsCount,
		"manifest": map[string]any{
			"version":            manifest.Version,
			"source_org":         manifest.OrganizationName,
			"creation_date":      manifest.CreatedAt.Format(time.RFC3339),
			"original_author":    manifest.CreatedByEmail,
			"cryptographic_seal": manifest.ArchiveSeal,
		},
	})
}

// dumpTablesData sérialise les données métier en JSON avec cloisonnement strict par organisation (tenant isolation)
// et masquage cryptographique des données hautement sensibles (ex: password_hash, secrets TOTP).
func (h *SystemHandler) dumpTablesData(ctx context.Context, orgID uuid.UUID) (map[string][]byte, map[string]int, error) {
	// Définition ordonnée des tables et des requêtes cloisonnées par tenant ($1 = orgID)
	tableQueries := []struct {
		table       string
		query       string
		hasOrgParam bool
	}{
		{
			table:       "organizations",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT id, slug, legal_name, miph_license_number, technical_director_name, address, phone, email, storage_quota_bytes, storage_used_bytes, is_active, permissions_version, created_at, updated_at FROM organizations WHERE id = $1) t",
			hasOrgParam: true,
		},
		{
			table: "users",
			// PROTECTION CRITIQUE : Masquage systématique des empreintes de mot de passe et clés 2FA
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT id, organization_id, email, '[REDACTED]' AS password_hash, first_name, last_name, role, false AS totp_enabled, NULL::varchar AS totp_secret, '{}'::text[] AS recovery_codes, failed_login_attempts, locked_until, contract_expires_at, is_active, last_login_at, created_at, updated_at FROM users WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "establishments",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM establishments WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "manufacturing_sites",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM manufacturing_sites WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "products",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM products WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "medicines",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM medicines WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "medical_devices",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM medical_devices WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "medicine_manufacturing_sites",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT mms.* FROM medicine_manufacturing_sites mms JOIN medicines m ON mms.medicine_id = m.id WHERE m.organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "ged_documents",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM ged_documents WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "ged_versions",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT gv.* FROM ged_versions gv JOIN ged_documents gd ON gv.document_id = gd.id WHERE gd.organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "dossiers",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM dossiers WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "dossier_checklist_items",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT dci.* FROM dossier_checklist_items dci JOIN dossiers d ON dci.dossier_id = d.id WHERE d.organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "anpp_deficiency_letters",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_deficiency_letters WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "anpp_deficiency_tasks",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_deficiency_tasks WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table: "anpp_fee_schedules",
			// Barèmes officiels interministériels publics de l'ANPP (JORADP)
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_fee_schedules) t",
			hasOrgParam: false,
		},
		{
			table:       "anpp_payment_slips",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_payment_slips WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "regulatory_watch_items",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM regulatory_watch_items WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "anpp_deposit_appointments",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_deposit_appointments WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_deviations",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_deviations WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_capas",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_capas WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_capa_actions",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_capa_actions WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_change_controls",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_change_controls WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_audits",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_audits WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_audit_findings",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_audit_findings WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_complaints",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_complaints WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "eqms_training_records",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM eqms_training_records WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "corporate_applications",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM corporate_applications WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "anpp_variation_requests",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM anpp_variation_requests WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "import_lot_releases",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM import_lot_releases WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "lot_recalls",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM lot_recalls WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "inspection_findings",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM inspection_findings WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "pv_icsr_cases",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM pv_icsr_cases WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "stock_warehouses",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM stock_warehouses WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "stock_items",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM stock_items WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "stock_lots",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM stock_lots WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "stock_movements",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM stock_movements WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
		{
			table:       "audit_logs",
			query:       "SELECT COALESCE(json_agg(t), '[]'::json) FROM (SELECT * FROM audit_logs WHERE organization_id = $1) t",
			hasOrgParam: true,
		},
	}

	result := make(map[string][]byte)
	counts := make(map[string]int)

	// Snapshot cohérent REPEATABLE READ en lecture seule (GXP-05)
	tx, txErr := h.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if txErr != nil {
		return nil, nil, fmt.Errorf("impossible de démarrer le snapshot REPEATABLE READ : %w", txErr)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	for _, item := range tableQueries {
		var jsonBytes []byte
		var err error
		if item.hasOrgParam {
			err = tx.QueryRow(ctx, item.query, orgID).Scan(&jsonBytes)
		} else {
			err = tx.QueryRow(ctx, item.query).Scan(&jsonBytes)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("échec snapshot table %s: %w", item.table, err)
		}

		var countSlice []any
		if err := json.Unmarshal(jsonBytes, &countSlice); err == nil {
			counts[item.table] = len(countSlice)
		} else {
			counts[item.table] = 0
		}

		result[item.table] = jsonBytes
	}

	return result, counts, nil
}

// collectCASFiles scanne les versions GED de l'organisation et retourne les chemins physiques des blobs
func (h *SystemHandler) collectCASFiles(ctx context.Context, orgID uuid.UUID, storageBasePath string) (map[string]string, map[string]string, int64, error) {
	query := `
		SELECT DISTINCT gv.file_sha256, gv.storage_path, gv.file_size_bytes 
		FROM ged_versions gv
		JOIN ged_documents gd ON gv.document_id = gd.id
		WHERE gd.organization_id = $1 AND gv.file_sha256 IS NOT NULL AND gv.file_sha256 != ''
	`
	rows, err := h.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()

	checksums := make(map[string]string)
	files := make(map[string]string)
	var totalSize int64

	for rows.Next() {
		var sha, path string
		var size int64
		if err := rows.Scan(&sha, &path, &size); err == nil {
			checksums[sha] = sha
			// Vérifier si le chemin existe
			if _, err := os.Stat(path); err == nil {
				files[sha] = path
				totalSize += size
			} else {
				// Tenter avec le shard par défaut
				candidate := filepath.Join(storageBasePath, sha[:2], sha)
				if _, err := os.Stat(candidate); err == nil {
					files[sha] = candidate
					totalSize += size
				}
			}
		}
	}

	return checksums, files, totalSize, nil
}

type parentOwnershipRule struct {
	fkCol       string
	parentTable string
}

// childTableParentOwnership définit la table parente à vérifier pour les tables enfants sans colonne organization_id.
var childTableParentOwnership = map[string]parentOwnershipRule{
	"ged_versions":                 {fkCol: "document_id", parentTable: "ged_documents"},
	"dossier_checklist_items":      {fkCol: "dossier_id", parentTable: "dossiers"},
	"anpp_deficiency_tasks":        {fkCol: "deficiency_letter_id", parentTable: "anpp_deficiency_letters"},
	"eqms_capa_actions":            {fkCol: "capa_id", parentTable: "eqms_capas"},
	"eqms_audit_findings":          {fkCol: "audit_id", parentTable: "eqms_audits"},
	"medicine_manufacturing_sites": {fkCol: "medicine_id", parentTable: "medicines"},
}

// restoreTablesData réinjecte réellement les données de l'archive dans la base PostgreSQL dans l'ordre des contraintes d'intégrité
func (h *SystemHandler) restoreTablesData(ctx context.Context, dataFiles map[string][]byte, enforceOrgID string, allowPrivileged bool, targetOrgID string, storageBasePath string) ([]string, error) {
	// Ordre strict des dépendances de clés étrangères
	orderedTables := []string{
		"organizations",
		"users",
		"establishments",
		"manufacturing_sites",
		"products",
		"medicines",
		"medical_devices",
		"medicine_manufacturing_sites",
		"ged_documents",
		"ged_versions",
		"dossiers",
		"dossier_checklist_items",
		"anpp_deficiency_letters",
		"anpp_deficiency_tasks",
		"anpp_fee_schedules",
		"anpp_payment_slips",
		"regulatory_watch_items",
		"anpp_deposit_appointments",
		"eqms_deviations",
		"eqms_capas",
		"eqms_capa_actions",
		"eqms_change_controls",
		"eqms_audits",
		"eqms_audit_findings",
		"eqms_complaints",
		"eqms_training_records",
		"corporate_applications",
		"anpp_variation_requests",
		"import_lot_releases",
		"lot_recalls",
		"inspection_findings",
		"pv_icsr_cases",
		"stock_warehouses",
		"stock_items",
		"stock_lots",
		"stock_movements",
		"audit_logs",
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("impossible de démarrer la transaction de restauration : %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var restored []string

	for _, tblName := range orderedTables {
		jsonBytes, ok := dataFiles[tblName]
		if !ok || len(jsonBytes) == 0 || string(jsonBytes) == "[]" {
			continue
		}

		var rows []map[string]any
		if err := json.Unmarshal(jsonBytes, &rows); err != nil {
			log.Printf("[RESTORE TABLE %s] Avertissement format JSON invalide: %v", tblName, err)
			continue
		}

		if len(rows) == 0 {
			continue
		}

		insertedCount := 0
		for _, row := range rows {
			if len(row) == 0 {
				continue
			}

			// Contrôle de cloisonnement ligne-par-ligne strict pour les restaurations non Super-Admin/SYS_MAINT (SEC-10)
			if enforceOrgID != "" {
				// Tables globales / immuables strictement interdites à une restauration tenant
				if tblName == "audit_logs" || tblName == "anpp_fee_schedules" || tblName == "regulatory_watch_items" {
					continue
				}
				if tblName == "organizations" {
					rowID, ok := row["id"].(string)
					if !ok || strings.TrimSpace(rowID) != enforceOrgID {
						return nil, fmt.Errorf("violation d'isolation multi-tenant détectée dans organizations")
					}
				} else if parentCheck, isChild := childTableParentOwnership[tblName]; isChild {
					parentID, ok := row[parentCheck.fkCol].(string)
					if !ok || strings.TrimSpace(parentID) == "" {
						return nil, fmt.Errorf("violation d'isolation multi-tenant : clé parente %s manquante dans %s", parentCheck.fkCol, tblName)
					}
					var owned bool
					checkSQL := fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE id = $1 AND organization_id = $2)", pgx.Identifier{parentCheck.parentTable}.Sanitize())
					if err := tx.QueryRow(ctx, checkSQL, parentID, enforceOrgID).Scan(&owned); err != nil || !owned {
						return nil, fmt.Errorf("violation d'isolation multi-tenant : parent étranger %s dans %s", parentID, tblName)
					}
				} else {
					// Table tenantisée : organization_id obligatoire et strictement égal à enforceOrgID (bloque null / omis)
					rowOrg, ok := row["organization_id"].(string)
					if !ok || strings.TrimSpace(rowOrg) != enforceOrgID {
						return nil, fmt.Errorf("violation d'isolation multi-tenant détectée dans %s (organization_id manquant, nul ou étranger)", tblName)
					}
				}
			}

			// Défense en profondeur Path Traversal sur ged_versions.storage_path (SEC-02)
			if tblName == "ged_versions" {
				if shaVal, ok := row["file_sha256"].(string); ok && len(shaVal) >= 4 && validIdentifierRegex.MatchString(shaVal) && targetOrgID != "" {
					row["storage_path"] = filepath.Join(storageBasePath, "tenants", targetOrgID, shaVal[:2], shaVal[2:4], shaVal)
				} else if sp, ok := row["storage_path"].(string); ok && (strings.Contains(sp, "..") || filepath.IsAbs(sp)) {
					return nil, fmt.Errorf("chemin storage_path suspect détecté dans ged_versions : %q", sp)
				}
			}

			// Traitement de sécurité pour la table users (anti-backdoor PDT / Admin — SEC-01 / SEC-10)
			if tblName == "users" {
				if !allowPrivileged {
					if roleVal, ok := row["role"].(string); ok {
						switch roleVal {
						case "super_admin_editeur", "admin_systeme_local":
							return nil, fmt.Errorf("escalade de privilèges bloquée : impossible de restaurer un compte %s sans droit Super-Admin Éditeur", roleVal)
						case "directeur_technique", "admin_laboratoire":
							// Autoriser uniquement d'ignorer un compte privilégié déjà existant dans l'organisation cible lors d'une reprise On-Premise ;
							// toute tentative d'injection d'un nouveau compte privilégié est strictement bloquée.
							rowUserID, _ := row["id"].(string)
							var existingRole string
							if rowUserID != "" && enforceOrgID != "" && tx.QueryRow(ctx, `SELECT role FROM users WHERE id = $1 AND organization_id = $2`, rowUserID, enforceOrgID).Scan(&existingRole) == nil && existingRole == roleVal {
								continue
							}
							return nil, fmt.Errorf("escalade de privilèges bloquée : impossible d'injecter un nouveau compte privilégié (%s) sans droit Super-Admin Éditeur", roleVal)
						}
					}
					// Ne jamais accepter un password_hash arbitraire depuis une archive non privilégiée
					rnd := make([]byte, 24)
					_, _ = rand.Read(rnd)
					tempHash, _ := auth.HashPassword("Rst!"+hex.EncodeToString(rnd), nil)
					row["password_hash"] = tempHash
				} else if pwd, ok := row["password_hash"].(string); ok && pwd == "[REDACTED]" {
					rnd := make([]byte, 24)
					_, _ = rand.Read(rnd)
					tempHash, _ := auth.HashPassword("Rst!"+hex.EncodeToString(rnd), nil)
					row["password_hash"] = tempHash
				}
			}

			cols := make([]string, 0, len(row))
			placeholders := make([]string, 0, len(row))
			args := make([]any, 0, len(row))
			idx := 1

			for k, v := range row {
				cols = append(cols, k)
				placeholders = append(placeholders, fmt.Sprintf("$%d", idx))

				// Convertir les types complexes pour pgx
				if k == "tags" || k == "recovery_codes" {
					if slice, ok := v.([]any); ok {
						strArr := make([]string, len(slice))
						for i, item := range slice {
							strArr[i] = fmt.Sprintf("%v", item)
						}
						args = append(args, strArr)
					} else {
						args = append(args, []string{})
					}
				} else if m, ok := v.(map[string]any); ok {
					b, _ := json.Marshal(m)
					args = append(args, string(b))
				} else if s, ok := v.([]any); ok {
					b, _ := json.Marshal(s)
					args = append(args, string(b))
				} else {
					args = append(args, v)
				}
				idx++
			}

			var safeCols []string
			for _, col := range cols {
				if !validIdentifierRegex.MatchString(col) {
					return nil, fmt.Errorf("identifiant de colonne suspect détecté dans la sauvegarde (%s : %q)", tblName, col)
				}
				safeCols = append(safeCols, pgx.Identifier{col}.Sanitize())
			}

			conflictClause := "ON CONFLICT DO NOTHING"
			query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) %s",
				pgx.Identifier{tblName}.Sanitize(),
				strings.Join(safeCols, ", "),
				strings.Join(placeholders, ", "),
				conflictClause,
			)

			// Sous-transaction SAVEPOINT par ligne afin qu'une erreur SQL isolée n'avorte jamais toute la transaction (LOG-01)
			sp, spErr := tx.Begin(ctx)
			if spErr != nil {
				return nil, fmt.Errorf("impossible de créer SAVEPOINT pour %s : %w", tblName, spErr)
			}
			tag, err := sp.Exec(ctx, query, args...)
			if err != nil {
				_ = sp.Rollback(ctx)
				log.Printf("[RESTORE INSERT ERROR] Table %s: %v", tblName, err)
			} else {
				if commitErr := sp.Commit(ctx); commitErr != nil {
					log.Printf("[RESTORE SAVEPOINT COMMIT ERROR] Table %s: %v", tblName, commitErr)
				} else {
					insertedCount += int(tag.RowsAffected())
				}
			}
		}

		// Réalignement de la séquence pour audit_logs si nécessaire
		if tblName == "audit_logs" {
			_, _ = tx.Exec(ctx, "SELECT setval(pg_get_serial_sequence('audit_logs', 'id'), COALESCE(MAX(id), 1)) FROM audit_logs")
		}

		restored = append(restored, fmt.Sprintf("%s (%d entrées lues, %d réinjectées)", tblName, len(rows), insertedCount))
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("échec de validation de la transaction de restauration : %w", err)
	}

	return restored, nil
}

// Helpers Tar
func addBytesToTar(tw *tar.Writer, name string, data []byte, t time.Time) error {
	hdr := &tar.Header{
		Name:    name,
		Mode:    0640,
		Size:    int64(len(data)),
		ModTime: t,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func addFileToTar(tw *tar.Writer, name string, filePath string, t time.Time) error {
	fi, err := os.Stat(filePath)
	if err != nil {
		return err
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	hdr := &tar.Header{
		Name:    name,
		Mode:    0640,
		Size:    fi.Size(),
		ModTime: t,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

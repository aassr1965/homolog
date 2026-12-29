package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/storage"
)

const (
	maxOnboardingSpreadsheetBytes          = 5 << 20   // 5 Mo max pour .xlsx / .csv
	maxOnboardingPackZipBytes              = 80 << 20  // 80 Mo max pour .zip Pack Vivant (compressé)
	maxOnboardingSinglePDFBytes            = 25 << 20  // 25 Mo max pour un PDF individuel
	maxOnboardingZipTotalUncompressedBytes = 150 << 20 // 150 Mo max cumulés décompressés en RAM (anti Zip-Bomb / OOM)
	maxOnboardingZipEntries                = 500       // 500 PDFs max par archive Pack Vivant
	maxOnboardingRows                      = 1000      // Plafond anti-DoS par import
)

// OnboardingImportHandler gère le Jalon 3.11 : Reprise d'existant DE/DH, Pack Vivant GED et PV Go-Live GxP.
type OnboardingImportHandler struct {
	pool    *pgxpool.Pool
	storage storage.StorageProvider
	audit   *audit.Service
}

func NewOnboardingImportHandler(pool *pgxpool.Pool, storageProvider storage.StorageProvider, auditService *audit.Service) *OnboardingImportHandler {
	return &OnboardingImportHandler{
		pool:    pool,
		storage: storageProvider,
		audit:   auditService,
	}
}

// LegacyImportRowResult décrit le résultat de validation / import d'une ligne.
type LegacyImportRowResult struct {
	Sheet            string            `json:"sheet"`
	RowNumber        int               `json:"row_number"`
	Kind             string            `json:"kind"`   // "medicament" | "dispositif_medical"
	Status           string            `json:"status"` // "ok" | "warning" | "error"
	Name             string            `json:"name"`
	DecisionNumber   string            `json:"decision_number"`
	Origin           string            `json:"origin"`
	ExpiryDate       string            `json:"expiry_date,omitempty"`
	DaysToExpiry     *int              `json:"days_to_expiry,omitempty"`
	AlertJ180        bool              `json:"alert_j180"`
	MatchedFiles     map[string]string `json:"matched_files,omitempty"` // slot -> nom fichier ZIP
	Errors           []string          `json:"errors,omitempty"`
	Warnings         []string          `json:"warnings,omitempty"`
	CreatedDossierID string            `json:"created_dossier_id,omitempty"`
	CreatedProductID string            `json:"created_product_id,omitempty"`
}

// LegacyImportPreviewResponse résumé retourné par /preview et /commit.
type LegacyImportPreviewResponse struct {
	Filename        string                  `json:"filename"`
	FileSHA256      string                  `json:"file_sha256"`
	HasPackZip      bool                    `json:"has_pack_zip"`
	ZipPDFCount     int                     `json:"zip_pdf_count"`
	OrgDocsInZip    []string                `json:"org_docs_in_zip,omitempty"`
	TotalRows       int                     `json:"total_rows"`
	ValidRows       int                     `json:"valid_rows"`
	WarningRows     int                     `json:"warning_rows"`
	ErrorRows       int                     `json:"error_rows"`
	MedicineRows    int                     `json:"medicine_rows"`
	DMRows          int                     `json:"dm_rows"`
	AlertJ180Count  int                     `json:"alert_j180_count"`
	CanCommitStrict bool                    `json:"can_commit_strict"`
	Rows            []LegacyImportRowResult `json:"rows"`
	// Champs remplis lors du commit
	Committed        bool `json:"committed,omitempty"`
	ImportedCount    int  `json:"imported_count,omitempty"`
	ImportedMedCount int  `json:"imported_med_count,omitempty"`
	ImportedDMCount  int  `json:"imported_dm_count,omitempty"`
	ImportedGEDCount int  `json:"imported_ged_count,omitempty"`
	SkippedCount     int  `json:"skipped_count,omitempty"`
}

type parsedLegacyItem struct {
	result LegacyImportRowResult

	// Champs normalisés Médicament
	brandFR    string
	brandAR    string
	dciFR      string
	dosageFR   string
	formFR     string
	routeFR    string
	medOrigin  domain.MedicineOriginType
	atcCode    string
	mfgSite    string
	mfgCountry string
	qcSite     string
	shelfLife  int

	// Champs normalisés DM
	dmNameFR   string
	dmNameAR   string
	dmRef      string
	dmClass    string
	dmSterile  bool
	dmOrigin   string
	dmLegalMfg string
	dmCountry  string

	// Commun
	decisionNumber string
	grantDate      *time.Time
	expiryDate     *time.Time
	regStatus      string
	fileRefs       map[string]string // slot ("de_dh","rcp","notice","spec","coa") -> requested filename
}

type zipPDFEntry struct {
	Name string
	Data []byte
}

// DownloadTemplate génère le gabarit officiel .xlsx (multi-onglets) ou .csv UTF-8 BOM.
func (h *OnboardingImportHandler) DownloadTemplate(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "xlsx"
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))

	switch format {
	case "csv":
		data, err := GenerateLegacyCSVTemplate(kind)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur génération modèle CSV: %v", err))
			return
		}
		fname := "SANAD_Pack_Vivant_Medicaments_DE.csv"
		if kind == "dm" || kind == "medical_device" {
			fname = "SANAD_Pack_Vivant_Dispositifs_DM.csv"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	default:
		data, err := GenerateLegacyXLSXTemplate()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur génération modèle XLSX: %v", err))
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="SANAD_Pack_Vivant_Reprise_DE_DH.xlsx"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

// PreviewImport analyse un fichier .xlsx/.csv (+ optionnel .zip Pack Vivant) sans écrire en base.
func (h *OnboardingImportHandler) PreviewImport(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}

	resp, _, _, _, err := h.parseAndValidateMultipart(r.Context(), r, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// CommitImport exécute l'import transactionnel des produits, dossiers approuve_anpp et PDF Pack Vivant.
func (h *OnboardingImportHandler) CommitImport(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}

	resp, items, zipEntries, orgZipDocs, err := h.parseAndValidateMultipart(r.Context(), r, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	skipErrors := strings.EqualFold(strings.TrimSpace(r.FormValue("skip_errors")), "true") || strings.TrimSpace(r.FormValue("skip_errors")) == "1"
	if resp.ErrorRows > 0 && !skipErrors {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":   fmt.Sprintf("Import bloqué : %d ligne(s) en erreur détectée(s). Corrigez le fichier ou activez l'option d'ignorance des lignes en erreur.", resp.ErrorRows),
			"preview": resp,
		})
		return
	}

	if resp.ValidRows+resp.WarningRows == 0 && len(orgZipDocs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Aucune ligne valide à importer")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Impossible de démarrer la transaction: %v", err))
		return
	}
	defer tx.Rollback(r.Context())

	now := time.Now().UTC()
	importedMeds := 0
	importedDMs := 0
	importedGED := 0
	skipped := 0
	siteCache := make(map[string]uuid.UUID)

	// Charger les sites existants du tenant pour réutilisation sans doublon
	if rows, qErr := tx.Query(r.Context(), `SELECT id, LOWER(TRIM(site_name_fr)), site_role FROM manufacturing_sites WHERE organization_id = $1`, user.OrganizationID); qErr == nil {
		for rows.Next() {
			var sid uuid.UUID
			var sname, srole string
			if rows.Scan(&sid, &sname, &srole) == nil {
				siteCache[sname+"|"+srole] = sid
			}
		}
		rows.Close()
	}

	ensureSite := func(siteName, country string, role domain.SiteRole) (*uuid.UUID, error) {
		clean := strings.TrimSpace(siteName)
		if clean == "" {
			return nil, nil
		}
		cc := strings.ToUpper(strings.TrimSpace(country))
		if len(cc) != 2 {
			cc = "DZ"
		}
		key := strings.ToLower(clean) + "|" + string(role)
		if existing, ok := siteCache[key]; ok {
			return &existing, nil
		}
		sid := uuid.New()
		_, err := tx.Exec(r.Context(), `
			INSERT INTO manufacturing_sites (
				id, organization_id, site_name_fr, country_code, site_role, is_active, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, TRUE, $6, $6)
		`, sid, user.OrganizationID, clean, cc, string(role), now)
		if err != nil {
			return nil, err
		}
		siteCache[key] = sid
		return &sid, nil
	}

	// Stockage des PDFs importés dans le ZIP (effectué via StorageProvider avant/pendant commit)
	var savedStoragePaths []string
	cleanupStorageOnErr := func() {
		if h.storage == nil {
			return
		}
		for _, sp := range savedStoragePaths {
			_ = h.storage.Delete(context.Background(), sp)
		}
	}

	ingestPDF := func(entry zipPDFEntry, taxonomyPath, titleFR, docType, department string, medID, dmID *uuid.UUID, expiry *time.Time) (uuid.UUID, string, error) {
		if h.storage == nil {
			return uuid.Nil, "", errors.New("storage provider non initialisé")
		}
		shaHex, sizeBytes, storagePath, sErr := h.storage.SaveForTenant(r.Context(), user.OrganizationID.String(), bytes.NewReader(entry.Data))
		if sErr != nil {
			return uuid.Nil, "", fmt.Errorf("stockage PDF %s échoué: %w", entry.Name, sErr)
		}
		savedStoragePaths = append(savedStoragePaths, storagePath)

		docID := uuid.New()
		verID := uuid.New()
		docCode := fmt.Sprintf("LEG-%s-%s", now.Format("20060102"), strings.ToUpper(docID.String()[:6]))
		tags := []string{"reprise_existant", "pack_vivant", docType}

		_, err := tx.Exec(r.Context(), `
			INSERT INTO ged_documents (
				id, organization_id, taxonomy_path, title_fr, title_ar,
				document_code, document_type, department, tags, status,
				current_version, expiry_date, is_locked, locked_by,
				medicine_id, medical_device_id, created_by, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, '',
				$5, $6, $7, $8, $9,
				'v1.0', $10, FALSE, NULL,
				$11, $12, $13, $14, $14
			)
		`, docID, user.OrganizationID, taxonomyPath, titleFR,
			docCode, docType, department, tags, string(domain.GEDStatusEnVigueur),
			expiry, medID, dmID, user.UserID, now)
		if err != nil {
			return uuid.Nil, "", err
		}

		_, err = tx.Exec(r.Context(), `
			INSERT INTO ged_versions (
				id, document_id, version_label, is_major_version, revision_summary,
				file_sha256, file_size_bytes, mime_type, original_filename,
				storage_path, is_signed_dt, author_id, created_at
			) VALUES (
				$1, $2, 'v1.0', TRUE, 'Reprise d''existant — Pack Vivant Onboarding (Jalon 3.11)',
				$3, $4, 'application/pdf', $5,
				$6, FALSE, $7, $8
			)
		`, verID, docID, shaHex, sizeBytes, filepath.Base(entry.Name), storagePath, user.UserID, now)
		if err != nil {
			return uuid.Nil, "", err
		}
		return docID, shaHex, nil
	}

	var docHashes []string

	for idx := range items {
		it := &items[idx]
		if it.result.Status == "error" {
			skipped++
			continue
		}

		if it.result.Kind == "medicament" {
			mfgSiteID, err := ensureSite(it.mfgSite, it.mfgCountry, domain.SiteRoleFormulateurPF)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur création site fabricant ligne %d: %v", it.result.RowNumber, err))
				return
			}
			qcSiteID, err := ensureSite(it.qcSite, it.mfgCountry, domain.SiteRoleControleAnalytique)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur création site CQ ligne %d: %v", it.result.RowNumber, err))
				return
			}

			prodID := uuid.New()
			medID := uuid.New()
			econType := domain.EconomicFileFOBBenchmark
			procCode := domain.ProcedureNI
			if it.medOrigin == domain.OriginGeneriqueLocal {
				econType = domain.EconomicFilePCSU
				procCode = domain.ProcedureNF
			}

			_, err = tx.Exec(r.Context(), `
				INSERT INTO products (
					id, organization_id, product_type, brand_name_fr, brand_name_ar,
					dci, dosage, pharmaceutical_form, administration_route,
					manufacturer_name, marketing_status, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
			`, prodID, user.OrganizationID, string(domain.ProductTypeMedicament), it.brandFR, it.brandAR,
				it.dciFR, it.dosageFR, it.formFR, it.routeFR,
				coalesceNonEmpty(it.mfgSite, it.brandFR), it.regStatus, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur insertion produit ligne %d: %v", it.result.RowNumber, err))
				return
			}

			_, err = tx.Exec(r.Context(), `
				INSERT INTO medicines (
					id, organization_id, product_id, origin_type,
					brand_name_fr, brand_name_ar, dci_fr, dci_ar,
					dosage_fr, dosage_ar, pharmaceutical_form_fr, pharmaceutical_form_ar,
					administration_route_fr, administration_route_ar, atc_code,
					shelf_life_months, economic_file_type, manufacturer_site_id,
					registration_decision_number, registration_date, expiry_date, status,
					created_at, updated_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $7, '',
					$8, '', $9, '',
					$10, '', $11,
					$12, $13, $14,
					$15, $16, $17, $18,
					$19, $19
				)
			`, medID, user.OrganizationID, prodID, string(it.medOrigin),
				it.brandFR, it.brandAR, it.dciFR,
				it.dosageFR, it.formFR, it.routeFR, it.atcCode,
				it.shelfLife, string(econType), mfgSiteID,
				it.decisionNumber, it.grantDate, it.expiryDate, it.regStatus, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur insertion médicament ligne %d: %v", it.result.RowNumber, err))
				return
			}

			if mfgSiteID != nil {
				if _, err := tx.Exec(r.Context(), `INSERT INTO medicine_manufacturing_sites (medicine_id, site_id, role_in_product) VALUES ($1, $2, 'fabricant_pf') ON CONFLICT (medicine_id, site_id, role_in_product) DO NOTHING`, medID, *mfgSiteID); err != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur liaison site fabricant ligne %d: %v", it.result.RowNumber, err))
					return
				}
			}
			if qcSiteID != nil {
				if _, err := tx.Exec(r.Context(), `INSERT INTO medicine_manufacturing_sites (medicine_id, site_id, role_in_product) VALUES ($1, $2, 'controle_liberation') ON CONFLICT (medicine_id, site_id, role_in_product) DO NOTHING`, medID, *qcSiteID); err != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur liaison site CQ ligne %d: %v", it.result.RowNumber, err))
					return
				}
			}

			// Création du dossier CTD en statut approuve_anpp (active alertes J-180, Variations LD-DEPP07 & DCE)
			dossierID := uuid.New()
			dossierCode := fmt.Sprintf("DE-%s-%s", procCode, strings.ToUpper(dossierID.String()[:6]))
			internalRef := fmt.Sprintf("REPRISE-%s", coalesceNonEmpty(it.decisionNumber, dossierCode))
			decRef := it.decisionNumber
			notes := "Import massif reprise d'existant — Pack Vivant (Jalon 3.11)"

			_, err = tx.Exec(r.Context(), `
				INSERT INTO dossiers (
					id, organization_id, medicine_id, product_type,
					dossier_code, procedure_code, procedure_type, internal_reference,
					anpp_official_reference, anpp_decision_date, anpp_validity_end_date,
					submission_notes, status, responsible_id, completeness_percent,
					is_locked_for_deposit, working_days_per_week, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $6, $7,
					$8, $9, $10,
					$11, $12, $13, 100,
					TRUE, COALESCE((SELECT working_days_per_week FROM organizations WHERE id = $2), 5), $14, $14
				)
			`, dossierID, user.OrganizationID, medID, string(domain.ProductTypeMedicament),
				dossierCode, string(procCode), internalRef,
				decRef, it.grantDate, it.expiryDate,
				notes, string(domain.DossierStatusApprovedANPP), user.UserID, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur création dossier CTD ligne %d: %v", it.result.RowNumber, err))
				return
			}

			checklist := domain.GenerateCTDChecklist(procCode, it.medOrigin, it.medOrigin == domain.OriginPrinceps)
			itemIDByCode := make(map[string]uuid.UUID, len(checklist))
			for i := range checklist {
				ci := checklist[i]
				ciID := uuid.New()
				itemIDByCode[strings.ToUpper(ci.ItemCode)] = ciID
				_, err = tx.Exec(r.Context(), `
					INSERT INTO dossier_checklist_items (
						id, dossier_id, module_number, sub_module, item_code,
						title_fr, title_ar, description_fr, requirement_level,
						is_mandatory, status, sort_order, security_classification, assigned_department,
						workflow_status, created_at, updated_at
					) VALUES (
						$1, $2, $3, $4, $5,
						$6, $7, $8, $9,
						$10, 'manquant', $11, $12, $13,
						'brouillon', $14, $14
					)
				`, ciID, dossierID, ci.ModuleNumber, ci.SubModule, ci.ItemCode,
					ci.TitleFR, ci.TitleAR, ci.DescriptionFR, string(ci.RequirementLevel),
					ci.IsMandatory, ci.SortOrder, coalesceNonEmpty(string(ci.SecurityClassification), "CONFIDENTIEL"),
					coalesceNonEmpty(ci.AssignedDepartment, "affaires_reglementaires"), now)
				if err != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur checklist CTD ligne %d: %v", it.result.RowNumber, err))
					return
				}
			}

			// Ingestion des PDFs Pack Vivant trouvés dans le ZIP pour ce médicament
			for slot, zipKey := range it.result.MatchedFiles {
				zEntry, ok := zipEntries[zipKey]
				if !ok {
					continue
				}
				taxPath, docType, dept, titlePrefix, targetCodes := packVivantSlotMeta(slot, false)
				docID, shaHex, iErr := ingestPDF(zEntry, taxPath, fmt.Sprintf("%s — %s (%s)", titlePrefix, it.brandFR, it.decisionNumber), docType, dept, &medID, nil, it.expiryDate)
				if iErr != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, iErr.Error())
					return
				}
				docHashes = append(docHashes, shaHex)
				importedGED++
				for _, code := range targetCodes {
					if ciID, exists := itemIDByCode[strings.ToUpper(code)]; exists {
						_, _ = tx.Exec(r.Context(), `
							UPDATE dossier_checklist_items
							SET ged_document_id = $1, status = 'approuve_dt', workflow_status = 'approuve', validation_notes = 'Pack Vivant (Reprise ex-ANPP)', updated_at = $2
							WHERE id = $3
						`, docID, now, ciID)
						break
					}
				}
			}

			it.result.CreatedProductID = medID.String()
			it.result.CreatedDossierID = dossierID.String()
			importedMeds++
		} else {
			// Dispositif Médical (DH)
			mfgSiteID, err := ensureSite(it.dmLegalMfg, it.dmCountry, domain.SiteRoleFormulateurPF)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur création site fabricant DM ligne %d: %v", it.result.RowNumber, err))
				return
			}
			prodID := uuid.New()
			dmID := uuid.New()
			econType := "cif_benchmark"
			if it.dmOrigin == domain.DMOriginLocal {
				econType = "pcsu"
			}

			_, err = tx.Exec(r.Context(), `
				INSERT INTO products (
					id, organization_id, product_type, brand_name_fr, brand_name_ar,
					manufacturer_name, marketing_status, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
			`, prodID, user.OrganizationID, string(domain.ProductTypeDispositifMedical), it.dmNameFR, it.dmNameAR,
				coalesceNonEmpty(it.dmLegalMfg, it.dmNameFR), it.regStatus, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur insertion produit DM ligne %d: %v", it.result.RowNumber, err))
				return
			}

			_, err = tx.Exec(r.Context(), `
				INSERT INTO medical_devices (
					id, organization_id, product_id, origin_type,
					commercial_name_fr, commercial_name_ar, manufacturer_reference,
					dm_class, is_sterile, is_single_use,
					legal_manufacturer_name, legal_manufacturer_country, manufacturer_site_id,
					economic_file_type,
					homologation_decision_number, homologation_date, homologation_expiry_date,
					status, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $7,
					$8, $9, FALSE,
					$10, $11, $12,
					$13,
					$14, $15, $16,
					$17, $18, $18
				)
			`, dmID, user.OrganizationID, prodID, it.dmOrigin,
				it.dmNameFR, it.dmNameAR, it.dmRef,
				it.dmClass, it.dmSterile,
				it.dmLegalMfg, it.dmCountry, mfgSiteID,
				econType,
				it.decisionNumber, it.grantDate, it.expiryDate,
				it.regStatus, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur insertion DM ligne %d: %v", it.result.RowNumber, err))
				return
			}

			dossierID := uuid.New()
			dossierCode := fmt.Sprintf("DH-DM-%s", strings.ToUpper(dossierID.String()[:6]))
			internalRef := fmt.Sprintf("REPRISE-%s", coalesceNonEmpty(it.decisionNumber, dossierCode))
			decRef := it.decisionNumber
			notes := "Import massif reprise d'existant DM — Pack Vivant (Jalon 3.11)"

			_, err = tx.Exec(r.Context(), `
				INSERT INTO dossiers (
					id, organization_id, medical_device_id, product_type,
					dossier_code, procedure_code, procedure_type, internal_reference,
					anpp_official_reference, anpp_decision_date, anpp_validity_end_date,
					submission_notes, status, responsible_id, completeness_percent,
					is_locked_for_deposit, working_days_per_week, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $6, $7,
					$8, $9, $10,
					$11, $12, $13, 100,
					TRUE, COALESCE((SELECT working_days_per_week FROM organizations WHERE id = $2), 5), $14, $14
				)
			`, dossierID, user.OrganizationID, dmID, string(domain.ProductTypeDispositifMedical),
				dossierCode, string(domain.ProcedureDM), internalRef,
				decRef, it.grantDate, it.expiryDate,
				notes, string(domain.DossierStatusApprovedANPP), user.UserID, now)
			if err != nil {
				cleanupStorageOnErr()
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur création dossier DM ligne %d: %v", it.result.RowNumber, err))
				return
			}

			checklist := domain.GenerateDMChecklist(it.dmClass, it.dmSterile, it.dmOrigin)
			itemIDByCode := make(map[string]uuid.UUID, len(checklist))
			for i := range checklist {
				ci := checklist[i]
				ciID := uuid.New()
				itemIDByCode[strings.ToUpper(ci.ItemCode)] = ciID
				_, err = tx.Exec(r.Context(), `
					INSERT INTO dossier_checklist_items (
						id, dossier_id, module_number, sub_module, item_code,
						title_fr, title_ar, description_fr, requirement_level,
						is_mandatory, status, sort_order, security_classification, assigned_department,
						workflow_status, created_at, updated_at
					) VALUES (
						$1, $2, $3, $4, $5,
						$6, $7, $8, $9,
						$10, 'manquant', $11, $12, $13,
						'brouillon', $14, $14
					)
				`, ciID, dossierID, ci.ModuleNumber, ci.SubModule, ci.ItemCode,
					ci.TitleFR, ci.TitleAR, ci.DescriptionFR, string(ci.RequirementLevel),
					ci.IsMandatory, ci.SortOrder, coalesceNonEmpty(string(ci.SecurityClassification), "CONFIDENTIEL"),
					coalesceNonEmpty(ci.AssignedDepartment, "affaires_reglementaires"), now)
				if err != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur checklist DM ligne %d: %v", it.result.RowNumber, err))
					return
				}
			}

			for slot, zipKey := range it.result.MatchedFiles {
				zEntry, ok := zipEntries[zipKey]
				if !ok {
					continue
				}
				taxPath, docType, dept, titlePrefix, targetCodes := packVivantSlotMeta(slot, true)
				docID, shaHex, iErr := ingestPDF(zEntry, taxPath, fmt.Sprintf("%s — %s (%s)", titlePrefix, it.dmNameFR, it.decisionNumber), docType, dept, nil, &dmID, it.expiryDate)
				if iErr != nil {
					cleanupStorageOnErr()
					writeJSONError(w, http.StatusInternalServerError, iErr.Error())
					return
				}
				docHashes = append(docHashes, shaHex)
				importedGED++
				for _, code := range targetCodes {
					if ciID, exists := itemIDByCode[strings.ToUpper(code)]; exists {
						_, _ = tx.Exec(r.Context(), `
							UPDATE dossier_checklist_items
							SET ged_document_id = $1, status = 'approuve_dt', workflow_status = 'approuve', validation_notes = 'Pack Vivant DM (Reprise ex-ANPP)', updated_at = $2
							WHERE id = $3
						`, docID, now, ciID)
						break
					}
				}
			}

			it.result.CreatedProductID = dmID.String()
			it.result.CreatedDossierID = dossierID.String()
			importedDMs++
		}
	}

	// Ingestion des documents transverses _ETABLISSEMENT/ du ZIP (Agrément MIPH, SOP, QTA)
	for _, zEntry := range orgZipDocs {
		taxPath, docType, dept := classifyOrgZipDoc(zEntry.Name)
		title := strings.TrimSuffix(filepath.Base(zEntry.Name), filepath.Ext(zEntry.Name))
		_, shaHex, iErr := ingestPDF(zEntry, taxPath, title, docType, dept, nil, nil, nil)
		if iErr != nil {
			cleanupStorageOnErr()
			writeJSONError(w, http.StatusInternalServerError, iErr.Error())
			return
		}
		docHashes = append(docHashes, shaHex)
		importedGED++
	}

	// Trace immuable ALCOA+ atomique dans la même transaction (GXP-03)
	if h.audit != nil {
		uid := user.UserID
		_, err = h.audit.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &uid,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionLegacyPortfolioImported,
			EntityType:     "onboarding_portfolio",
			EntityID:       user.OrganizationID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"filename":           resp.Filename,
				"file_sha256":        resp.FileSHA256,
				"imported_medicines": importedMeds,
				"imported_dm":        importedDMs,
				"imported_ged_docs":  importedGED,
				"skipped_rows":       skipped,
				"alert_j180_count":   resp.AlertJ180Count,
				"ged_sha256_count":   len(docHashes),
			},
		})
		if err != nil {
			cleanupStorageOnErr()
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur écriture Audit Trail: %v", err))
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		cleanupStorageOnErr()
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur validation transactionnelle import: %v", err))
		return
	}

	// Mise à jour de la réponse
	resp.Rows = make([]LegacyImportRowResult, len(items))
	for i := range items {
		resp.Rows[i] = items[i].result
	}
	resp.Committed = true
	resp.ImportedCount = importedMeds + importedDMs
	resp.ImportedMedCount = importedMeds
	resp.ImportedDMCount = importedDMs
	resp.ImportedGEDCount = importedGED
	resp.SkippedCount = skipped

	writeJSON(w, http.StatusOK, resp)
}

// parseAndValidateMultipart lit le formulaire multipart, parse .xlsx/.csv + .zip et valide chaque ligne.
func (h *OnboardingImportHandler) parseAndValidateMultipart(ctx context.Context, r *http.Request, orgID uuid.UUID) (*LegacyImportPreviewResponse, []parsedLegacyItem, map[string]zipPDFEntry, []zipPDFEntry, error) {
	if err := r.ParseMultipartForm(maxOnboardingPackZipBytes + maxOnboardingSpreadsheetBytes); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("formulaire multipart invalide: %w", err)
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, nil, nil, nil, errors.New("fichier tableur (.xlsx ou .csv) requis dans le champ 'file'")
	}
	defer file.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(file, maxOnboardingSpreadsheetBytes+1))
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("lecture fichier échouée: %w", err)
	}
	if len(rawBytes) == 0 {
		return nil, nil, nil, nil, errors.New("le fichier tableur est vide")
	}
	if len(rawBytes) > maxOnboardingSpreadsheetBytes {
		return nil, nil, nil, nil, errors.New("le fichier tableur dépasse la limite maximale de 5 Mo")
	}

	sum := sha256.Sum256(rawBytes)
	fileSHA := hex.EncodeToString(sum[:])

	sheets, err := ParseSpreadsheetFile(header.Filename, rawBytes)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	// Lecture optionnelle du Pack Vivant ZIP
	zipEntries := make(map[string]zipPDFEntry)
	zipByBaseLower := make(map[string]string)
	var orgZipDocs []zipPDFEntry
	hasZip := false

	if zf, _, zErr := r.FormFile("pack_zip"); zErr == nil {
		defer zf.Close()
		hasZip = true
		zBytes, rErr := io.ReadAll(io.LimitReader(zf, maxOnboardingPackZipBytes+1))
		if rErr != nil {
			return nil, nil, nil, nil, fmt.Errorf("lecture archive ZIP échouée: %w", rErr)
		}
		if len(zBytes) > maxOnboardingPackZipBytes {
			return nil, nil, nil, nil, errors.New("l'archive Pack Vivant ZIP dépasse la limite de 80 Mo")
		}
		zr, zrErr := zip.NewReader(bytes.NewReader(zBytes), int64(len(zBytes)))
		if zrErr != nil {
			return nil, nil, nil, nil, fmt.Errorf("archive Pack Vivant ZIP invalide: %w", zrErr)
		}
		var totalUncompressed int64
		for _, entry := range zr.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			cleanName := strings.ReplaceAll(entry.Name, "\\", "/")
			if strings.Contains(cleanName, "..") || strings.HasPrefix(path.Base(cleanName), "._") || strings.HasPrefix(cleanName, "__MACOSX/") {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(cleanName), ".pdf") {
				continue
			}
			if len(zipEntries) >= maxOnboardingZipEntries {
				return nil, nil, nil, nil, fmt.Errorf("l'archive Pack Vivant ZIP dépasse la limite maximale de %d fichiers PDF", maxOnboardingZipEntries)
			}
			remainingBudget := int64(maxOnboardingZipTotalUncompressedBytes) - totalUncompressed
			if remainingBudget <= 0 {
				return nil, nil, nil, nil, fmt.Errorf("l'archive Pack Vivant ZIP dépasse la limite cumulée de %d Mo décompressés", maxOnboardingZipTotalUncompressedBytes>>20)
			}
			readLimit := int64(maxOnboardingSinglePDFBytes)
			if remainingBudget < readLimit {
				readLimit = remainingBudget
			}
			rc, oErr := entry.Open()
			if oErr != nil {
				continue
			}
			pdfData, rdErr := io.ReadAll(io.LimitReader(rc, readLimit+1))
			_ = rc.Close()
			if rdErr != nil || len(pdfData) == 0 {
				continue
			}
			if int64(len(pdfData)) > remainingBudget {
				return nil, nil, nil, nil, fmt.Errorf("l'archive Pack Vivant ZIP dépasse la limite cumulée de %d Mo décompressés", maxOnboardingZipTotalUncompressedBytes>>20)
			}
			if len(pdfData) > maxOnboardingSinglePDFBytes {
				continue
			}
			if !bytes.HasPrefix(pdfData, []byte("%PDF-")) {
				continue
			}
			totalUncompressed += int64(len(pdfData))
			normKey := strings.ToLower(strings.TrimPrefix(cleanName, "/"))
			item := zipPDFEntry{Name: cleanName, Data: pdfData}
			zipEntries[normKey] = item
			baseLow := strings.ToLower(path.Base(cleanName))
			if _, exists := zipByBaseLower[baseLow]; !exists {
				zipByBaseLower[baseLow] = normKey
			}
			if strings.HasPrefix(normKey, "_etablissement/") || strings.HasPrefix(normKey, "etablissement/") {
				orgZipDocs = append(orgZipDocs, item)
			}
		}
	}

	// Charger les N° DE/DH déjà existants pour ce tenant afin de détecter les doublons
	existingDecisions := make(map[string]bool)
	if h.pool != nil {
		if rows, qErr := h.pool.Query(ctx, `
			SELECT UPPER(TRIM(registration_decision_number)) FROM medicines WHERE organization_id = $1 AND COALESCE(registration_decision_number, '') <> ''
			UNION
			SELECT UPPER(TRIM(homologation_decision_number)) FROM medical_devices WHERE organization_id = $1 AND COALESCE(homologation_decision_number, '') <> ''
		`, orgID); qErr == nil {
			for rows.Next() {
				var dec string
				if rows.Scan(&dec) == nil && dec != "" {
					existingDecisions[dec] = true
				}
			}
			rows.Close()
		}
	}

	seenInFile := make(map[string]bool)
	now := time.Now().UTC()
	var items []parsedLegacyItem

	for _, sh := range sheets {
		sheetKind := detectSheetKind(sh)
		if sheetKind == "" {
			continue
		}
		for i, row := range sh.Rows {
			if len(items) >= maxOnboardingRows {
				return nil, nil, nil, nil, fmt.Errorf("le fichier dépasse la limite maximale de %d lignes par import", maxOnboardingRows)
			}
			rowNum := sh.RowNums[i]
			it := validateLegacyRow(sh.Name, rowNum, sheetKind, row, existingDecisions, seenInFile, now)
			if hasZip {
				matchZipFilesForItem(&it, zipEntries, zipByBaseLower)
			}
			items = append(items, it)
		}
	}

	resp := &LegacyImportPreviewResponse{
		Filename:    header.Filename,
		FileSHA256:  fileSHA,
		HasPackZip:  hasZip,
		ZipPDFCount: len(zipEntries),
		TotalRows:   len(items),
		Rows:        make([]LegacyImportRowResult, len(items)),
	}
	for _, od := range orgZipDocs {
		resp.OrgDocsInZip = append(resp.OrgDocsInZip, filepath.Base(od.Name))
	}
	for i, it := range items {
		resp.Rows[i] = it.result
		if it.result.Kind == "medicament" {
			resp.MedicineRows++
		} else {
			resp.DMRows++
		}
		switch it.result.Status {
		case "ok":
			resp.ValidRows++
		case "warning":
			resp.WarningRows++
		default:
			resp.ErrorRows++
		}
		if it.result.AlertJ180 {
			resp.AlertJ180Count++
		}
	}
	resp.CanCommitStrict = resp.ErrorRows == 0 && (resp.ValidRows+resp.WarningRows > 0 || len(orgZipDocs) > 0)
	return resp, items, zipEntries, orgZipDocs, nil
}

func detectSheetKind(sh ParsedSheet) string {
	lowName := strings.ToLower(sh.Name)
	if strings.Contains(lowName, "notice") || strings.Contains(lowName, "aide") || strings.Contains(lowName, "legende") {
		return ""
	}
	headerSet := make(map[string]bool, len(sh.Headers))
	for _, h := range sh.Headers {
		headerSet[h] = true
	}
	if headerSet["dci_fr"] || headerSet["dci"] || headerSet["numero_de_anpp"] || headerSet["nom_marque_fr"] {
		return "medicament"
	}
	if headerSet["classe_dm"] || headerSet["numero_dh_anpp"] || headerSet["nom_commercial_fr"] || headerSet["reference_fabricant"] {
		return "dispositif_medical"
	}
	if strings.Contains(lowName, "dm") || strings.Contains(lowName, "dispositif") {
		return "dispositif_medical"
	}
	if strings.Contains(lowName, "med") || strings.Contains(lowName, "de") {
		return "medicament"
	}
	return ""
}

func pickField(row map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(row[k]); v != "" {
			return v
		}
	}
	return ""
}

func validateLegacyRow(sheetName string, rowNum int, kind string, row map[string]string, existingDecisions, seenInFile map[string]bool, now time.Time) parsedLegacyItem {
	it := parsedLegacyItem{
		result: LegacyImportRowResult{
			Sheet:        sheetName,
			RowNumber:    rowNum,
			Kind:         kind,
			Status:       "ok",
			MatchedFiles: make(map[string]string),
		},
		fileRefs: make(map[string]string),
	}

	addErr := func(msg string) {
		it.result.Errors = append(it.result.Errors, msg)
		it.result.Status = "error"
	}
	addWarn := func(msg string) {
		it.result.Warnings = append(it.result.Warnings, msg)
		if it.result.Status == "ok" {
			it.result.Status = "warning"
		}
	}

	if kind == "medicament" {
		it.brandFR = pickField(row, "nom_marque_fr", "marque_fr", "nom_marque")
		it.brandAR = pickField(row, "nom_marque_ar", "marque_ar")
		it.dciFR = pickField(row, "dci_fr", "dci")
		it.dosageFR = pickField(row, "dosage_fr", "dosage")
		it.formFR = pickField(row, "forme_fr", "forme_pharmaceutique", "forme")
		it.routeFR = pickField(row, "voie_fr", "voie_administration", "voie")
		it.atcCode = strings.ToUpper(pickField(row, "code_atc", "atc"))
		it.mfgSite = pickField(row, "site_fabricant", "fabricant")
		it.mfgCountry = strings.ToUpper(pickField(row, "pays_fabricant", "pays"))
		it.qcSite = pickField(row, "site_cq", "laboratoire_cq")
		it.decisionNumber = pickField(row, "numero_de_anpp", "numero_de", "de_anpp")
		it.regStatus = normalizeRegStatus(pickField(row, "statut_reglementaire", "statut"))

		it.result.Name = coalesceNonEmpty(it.brandFR, it.dciFR)
		it.result.DecisionNumber = it.decisionNumber

		if it.brandFR == "" {
			addErr("nom_marque_fr obligatoire")
		}
		if it.dciFR == "" {
			addErr("dci_fr obligatoire")
		}
		if it.dosageFR == "" {
			addErr("dosage_fr obligatoire")
		}
		if it.formFR == "" {
			addErr("forme_fr obligatoire")
		}
		if it.routeFR == "" {
			it.routeFR = "Voie orale"
			addWarn("voie_fr non renseignée (valeur par défaut : Voie orale)")
		}

		origRaw := strings.ToLower(pickField(row, "origine", "type_origine"))
		switch origRaw {
		case "", "generique_local", "local", "fabrication_locale":
			it.medOrigin = domain.OriginGeneriqueLocal
		case "generique_importe", "importe", "generique":
			it.medOrigin = domain.OriginGeneriqueImporte
		case "princeps", "innovateur":
			it.medOrigin = domain.OriginPrinceps
		default:
			addErr(fmt.Sprintf("origine invalide %q (attendu: generique_local, generique_importe ou princeps)", origRaw))
		}
		it.result.Origin = string(it.medOrigin)

		if slRaw := pickField(row, "duree_conservation_mois", "shelf_life_months"); slRaw != "" {
			if v, err := strconv.Atoi(slRaw); err == nil && v > 0 {
				it.shelfLife = v
			} else {
				addWarn("duree_conservation_mois invalide (défaut 36 mois appliqué)")
				it.shelfLife = 36
			}
		} else {
			it.shelfLife = 36
		}

		if gd, err := parseFlexibleDate(pickField(row, "date_octroi_de", "date_octroi")); err != nil {
			addErr("date_octroi_de: " + err.Error())
		} else {
			it.grantDate = gd
		}
		if ed, err := parseFlexibleDate(pickField(row, "date_expiration_de", "date_expiration")); err != nil {
			addErr("date_expiration_de: " + err.Error())
		} else {
			it.expiryDate = ed
		}

		it.fileRefs["de_dh"] = pickField(row, "fichier_de", "fichier_de_dh")
		it.fileRefs["rcp"] = pickField(row, "fichier_rcp")
		it.fileRefs["notice"] = pickField(row, "fichier_notice")
		it.fileRefs["spec"] = pickField(row, "fichier_spec", "fichier_specifications")
		it.fileRefs["coa"] = pickField(row, "fichier_coa")
	} else {
		it.dmNameFR = pickField(row, "nom_commercial_fr", "nom_dm", "nom_marque_fr")
		it.dmNameAR = pickField(row, "nom_commercial_ar", "nom_marque_ar")
		it.dmRef = pickField(row, "reference_fabricant", "ref_fabricant", "reference")
		it.dmClass = strings.ToUpper(pickField(row, "classe_dm", "classe"))
		if it.dmClass == "IIA" {
			it.dmClass = "IIa"
		} else if it.dmClass == "IIB" {
			it.dmClass = "IIb"
		}
		sterRaw := strings.ToLower(pickField(row, "sterile", "est_sterile"))
		it.dmSterile = sterRaw == "oui" || sterRaw == "true" || sterRaw == "1" || sterRaw == "yes"
		it.dmLegalMfg = pickField(row, "fabricant_legal", "site_fabricant", "fabricant")
		it.dmCountry = strings.ToUpper(pickField(row, "pays_fabricant", "pays"))
		it.decisionNumber = pickField(row, "numero_dh_anpp", "numero_dh", "dh_anpp")
		it.regStatus = normalizeRegStatus(pickField(row, "statut_reglementaire", "statut"))

		it.result.Name = it.dmNameFR
		it.result.DecisionNumber = it.decisionNumber

		if it.dmNameFR == "" {
			addErr("nom_commercial_fr obligatoire")
		}
		if it.dmRef == "" {
			it.dmRef = coalesceNonEmpty(it.decisionNumber, fmt.Sprintf("REF-DM-%d", rowNum))
			addWarn("reference_fabricant générée automatiquement")
		}
		switch it.dmClass {
		case "I", "IIa", "IIb", "III", "DMDIV":
		default:
			addErr(fmt.Sprintf("classe_dm invalide %q (attendu: I, IIa, IIb, III ou DMDIV)", it.dmClass))
		}

		origRaw := strings.ToLower(pickField(row, "origine", "type_origine"))
		switch origRaw {
		case "", "fabrication_locale", "local":
			it.dmOrigin = domain.DMOriginLocal
		case "importe", "importation":
			it.dmOrigin = domain.DMOriginImporte
		default:
			addErr(fmt.Sprintf("origine DM invalide %q (attendu: fabrication_locale ou importe)", origRaw))
		}
		it.result.Origin = it.dmOrigin

		if gd, err := parseFlexibleDate(pickField(row, "date_octroi_dh", "date_octroi")); err != nil {
			addErr("date_octroi_dh: " + err.Error())
		} else {
			it.grantDate = gd
		}
		if ed, err := parseFlexibleDate(pickField(row, "date_expiration_dh", "date_expiration")); err != nil {
			addErr("date_expiration_dh: " + err.Error())
		} else {
			it.expiryDate = ed
		}

		it.fileRefs["de_dh"] = pickField(row, "fichier_dh", "fichier_de_dh")
		it.fileRefs["notice"] = pickField(row, "fichier_notice")
		it.fileRefs["spec"] = pickField(row, "fichier_spec", "fichier_specifications")
		it.fileRefs["coa"] = pickField(row, "fichier_coa")
	}

	// Contrôles transverses DE/DH & dates
	if it.decisionNumber == "" {
		addErr("numéro officiel DE/DH ANPP obligatoire")
	} else {
		decUpper := strings.ToUpper(strings.TrimSpace(it.decisionNumber))
		if seenInFile[decUpper] {
			addErr(fmt.Sprintf("doublon dans le fichier : %s déjà présent", it.decisionNumber))
		}
		seenInFile[decUpper] = true
		if existingDecisions[decUpper] {
			addErr(fmt.Sprintf("décision %s déjà existante dans ce laboratoire", it.decisionNumber))
		}
	}

	if it.grantDate != nil && it.expiryDate != nil && it.expiryDate.Before(*it.grantDate) {
		addErr("la date d'expiration est antérieure à la date d'octroi")
	}
	if it.expiryDate != nil {
		it.result.ExpiryDate = it.expiryDate.Format("2006-01-02")
		days := int(it.expiryDate.Sub(now).Hours() / 24)
		it.result.DaysToExpiry = &days
		if days <= 180 {
			it.result.AlertJ180 = true
			if days < 0 {
				addWarn(fmt.Sprintf("décision expirée depuis %d jour(s) — renouvellement urgent requis", -days))
			} else {
				addWarn(fmt.Sprintf("alerte J-180 active : renouvellement dans %d jour(s) (Décret 20-325 Art. 12)", days))
			}
		}
	} else {
		addWarn("date d'expiration non renseignée (alerte J-180 inactive tant que non saisie)")
	}

	return it
}

func normalizeRegStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "en_vigueur", "actif", "active", "approuve", "valide":
		return "en_vigueur"
	case "en_renouvellement", "renouvellement":
		return "en_renouvellement"
	case "suspendu":
		return "suspendu"
	default:
		return "en_vigueur"
	}
}

func matchZipFilesForItem(it *parsedLegacyItem, zipEntries map[string]zipPDFEntry, zipByBaseLower map[string]string) {
	decPrefix := strings.ToLower(strings.TrimSpace(it.decisionNumber)) + "/"

	// 1. Correspondance par nom de fichier explicite dans le tableur
	for slot, reqName := range it.fileRefs {
		if reqName == "" {
			continue
		}
		cleanReq := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(reqName), "\\", "/"))
		if _, ok := zipEntries[cleanReq]; ok {
			it.result.MatchedFiles[slot] = cleanReq
			continue
		}
		if decPrefix != "/" {
			if _, ok := zipEntries[decPrefix+cleanReq]; ok {
				it.result.MatchedFiles[slot] = decPrefix + cleanReq
				continue
			}
		}
		if fullKey, ok := zipByBaseLower[strings.ToLower(path.Base(cleanReq))]; ok {
			it.result.MatchedFiles[slot] = fullKey
			continue
		}
		it.result.Warnings = append(it.result.Warnings, fmt.Sprintf("PDF %q (slot %s) introuvable dans le ZIP", reqName, slot))
		if it.result.Status == "ok" {
			it.result.Status = "warning"
		}
	}

	// 2. Correspondance automatique par sous-dossier <numero_de_anpp>/ dans le ZIP
	if decPrefix == "/" {
		return
	}
	for normKey := range zipEntries {
		if !strings.HasPrefix(normKey, decPrefix) {
			continue
		}
		base := strings.ToLower(path.Base(normKey))
		slot := inferPackSlotFromFilename(base)
		if slot != "" {
			if _, already := it.result.MatchedFiles[slot]; !already {
				it.result.MatchedFiles[slot] = normKey
			}
		}
	}
}

func inferPackSlotFromFilename(baseLower string) string {
	switch {
	case strings.Contains(baseLower, "rcp") || strings.Contains(baseLower, "1.p.1") || strings.Contains(baseLower, "1_p_1"):
		return "rcp"
	case strings.Contains(baseLower, "notice") || strings.Contains(baseLower, "1.p.2") || strings.Contains(baseLower, "1_p_2"):
		return "notice"
	case strings.Contains(baseLower, "coa") || strings.Contains(baseLower, "analyse") || strings.Contains(baseLower, "certificat_analyse"):
		return "coa"
	case strings.Contains(baseLower, "spec"):
		return "spec"
	case strings.Contains(baseLower, "de_") || strings.Contains(baseLower, "dh_") || strings.Contains(baseLower, "decision") || baseLower == "de.pdf" || baseLower == "dh.pdf":
		return "de_dh"
	default:
		return ""
	}
}

func packVivantSlotMeta(slot string, isDM bool) (taxonomyPath, docType, department, titlePrefix string, targetChecklistCodes []string) {
	switch slot {
	case "de_dh":
		if isDM {
			return "01_Affaires_Reglementaires/01_03_Decisions_Homologation", "decision_homologation", "affaires_reglementaires", "Décision d'Homologation (DH)", []string{"DM.1.1", "DM.A.1"}
		}
		return "01_Affaires_Reglementaires/01_02_Decisions_Enregistrement", "decision_enregistrement", "affaires_reglementaires", "Décision d'Enregistrement (DE)", []string{"1.A.1", "1.A.2"}
	case "rcp":
		return "01_Affaires_Reglementaires/01_05_Notices_Articles_Conditionnement", "rcp", "affaires_reglementaires", "RCP Officiel (1.P.1)", []string{"1.P.1", "1.3.1"}
	case "notice":
		if isDM {
			return "01_Affaires_Reglementaires/01_05_Notices_Articles_Conditionnement", "notice_dm", "affaires_reglementaires", "Notice d'utilisation DM (IFU)", []string{"DM.2.2", "DM.T.2"}
		}
		return "01_Affaires_Reglementaires/01_05_Notices_Articles_Conditionnement", "notice", "affaires_reglementaires", "Notice Bilingue FR/AR (1.P.2)", []string{"1.P.2", "1.3.2"}
	case "spec":
		if isDM {
			return "03_Developpement_Production/03_05_Dossiers_Techniques_DM", "specifications_dm", "assurance_qualite", "Spécifications Techniques DM", []string{"DM.3.1", "DM.T.1"}
		}
		return "03_Developpement_Production/03_04_Specifications_Matieres_PF", "specifications_pf", "controle_qualite", "Spécifications Produit Fini", []string{"3.2.P.5.1", "3.2.P.5"}
	case "coa":
		return "03_Developpement_Production/03_02_Methodes_Controle_Validation", "coa", "controle_qualite", "Certificat d'Analyse (CoA)", []string{"3.2.P.5.4", "3.2.P.5.3", "DM.L.2"}
	default:
		return "01_Affaires_Reglementaires/01_04_Dossiers_CTD_Reference", "piece_pack_vivant", "affaires_reglementaires", "Pièce Pack Vivant", nil
	}
}

func classifyOrgZipDoc(name string) (taxonomyPath, docType, department string) {
	low := strings.ToLower(path.Base(name))
	switch {
	case strings.Contains(low, "agrement") || strings.Contains(low, "miph"):
		return "01_Affaires_Reglementaires/01_01_Agrements_Etablissement", "agrement_miph", "affaires_reglementaires"
	case strings.Contains(low, "qta") || strings.Contains(low, "accord"):
		return "05_Contrats_Tiers/05_01_Accords_Qualite_QTA", "qta", "assurance_qualite"
	case strings.Contains(low, "bpf") || strings.Contains(low, "gmp") || strings.Contains(low, "iso"):
		return "02_Assurance_Qualite_BPF/02_02_Certificats_BPF_ISO", "certificat_bpf", "assurance_qualite"
	default:
		return "02_Assurance_Qualite_BPF/02_01_Manuel_Qualite_Procedures", "sop_qualite", "assurance_qualite"
	}
}

// PackVivantDossierStatus représente l'état des 5 pièces du Pack Vivant pour un dossier approuve_anpp.
type PackVivantDossierStatus struct {
	DossierID      string            `json:"dossier_id"`
	DossierCode    string            `json:"dossier_code"`
	ProductType    string            `json:"product_type"`
	ProductName    string            `json:"product_name"`
	DecisionNumber string            `json:"decision_number"`
	ExpiryDate     string            `json:"expiry_date,omitempty"`
	DaysToExpiry   *int              `json:"days_to_expiry,omitempty"`
	AlertJ180      bool              `json:"alert_j180"`
	Slots          map[string]string `json:"slots"` // slot -> ged_document_id (vide si manquant)
	AttachedCount  int               `json:"attached_count"`
	TotalSlots     int               `json:"total_slots"`
}

// ListPackVivant retourne l'état du Pack Vivant pour tous les dossiers approuve_anpp du tenant.
func (h *OnboardingImportHandler) ListPackVivant(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT
			d.id, d.dossier_code, d.product_type,
			COALESCE(m.brand_name_fr, dm.commercial_name_fr, d.dossier_code) AS prod_name,
			COALESCE(d.anpp_official_reference, m.registration_decision_number, dm.homologation_decision_number, '') AS dec_num,
			COALESCE(d.anpp_validity_end_date, m.expiry_date, dm.homologation_expiry_date) AS exp_date,
			d.medicine_id, d.medical_device_id
		FROM dossiers d
		LEFT JOIN medicines m ON m.id = d.medicine_id
		LEFT JOIN medical_devices dm ON dm.id = d.medical_device_id
		WHERE d.organization_id = $1
		  AND d.status = 'approuve_anpp'
		ORDER BY exp_date ASC NULLS LAST, d.created_at DESC
		LIMIT 250
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	now := time.Now().UTC()
	var list []PackVivantDossierStatus
	medMap := make(map[uuid.UUID]int)
	dmMap := make(map[uuid.UUID]int)

	for rows.Next() {
		var did uuid.UUID
		var code, ptype, pname, decNum string
		var expDate *time.Time
		var medID, dmID *uuid.UUID
		if err := rows.Scan(&did, &code, &ptype, &pname, &decNum, &expDate, &medID, &dmID); err != nil {
			continue
		}
		slots := map[string]string{"de_dh": "", "rcp": "", "notice": "", "spec": "", "coa": ""}
		totalSlots := 5
		if ptype == string(domain.ProductTypeDispositifMedical) {
			delete(slots, "rcp")
			totalSlots = 4
		}
		item := PackVivantDossierStatus{
			DossierID:      did.String(),
			DossierCode:    code,
			ProductType:    ptype,
			ProductName:    pname,
			DecisionNumber: decNum,
			Slots:          slots,
			TotalSlots:     totalSlots,
		}
		if expDate != nil {
			item.ExpiryDate = expDate.Format("2006-01-02")
			days := int(expDate.Sub(now).Hours() / 24)
			item.DaysToExpiry = &days
			item.AlertJ180 = days <= 180
		}
		idx := len(list)
		list = append(list, item)
		if medID != nil {
			medMap[*medID] = idx
		}
		if dmID != nil {
			dmMap[*dmID] = idx
		}
	}

	// Remplir les slots depuis ged_documents en vigueur du tenant (ordre déterministe : plus récent d'abord)
	if len(list) > 0 {
		gRows, gErr := h.pool.Query(r.Context(), `
			SELECT id, document_type, medicine_id, medical_device_id
			FROM ged_documents
			WHERE organization_id = $1
			  AND status = 'en_vigueur'
			  AND (medicine_id IS NOT NULL OR medical_device_id IS NOT NULL)
			ORDER BY updated_at DESC, created_at DESC
		`, user.OrganizationID)
		if gErr == nil {
			defer gRows.Close()
			for gRows.Next() {
				var docID uuid.UUID
				var docType string
				var medID, dmID *uuid.UUID
				if gRows.Scan(&docID, &docType, &medID, &dmID) != nil {
					continue
				}
				slot := mapDocTypeToPackSlot(docType)
				if slot == "" {
					continue
				}
				if medID != nil {
					if idx, ok := medMap[*medID]; ok {
						if _, exists := list[idx].Slots[slot]; exists && list[idx].Slots[slot] == "" {
							list[idx].Slots[slot] = docID.String()
							list[idx].AttachedCount++
						}
					}
				}
				if dmID != nil {
					if idx, ok := dmMap[*dmID]; ok {
						if _, exists := list[idx].Slots[slot]; exists && list[idx].Slots[slot] == "" {
							list[idx].Slots[slot] = docID.String()
							list[idx].AttachedCount++
						}
					}
				}
			}
		}
	}

	if list == nil {
		list = []PackVivantDossierStatus{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": list,
		"total": len(list),
	})
}

func mapDocTypeToPackSlot(docType string) string {
	switch strings.ToLower(strings.TrimSpace(docType)) {
	case "decision_enregistrement", "decision_homologation":
		return "de_dh"
	case "rcp":
		return "rcp"
	case "notice", "notice_dm":
		return "notice"
	case "specifications_pf", "specifications_dm":
		return "spec"
	case "coa":
		return "coa"
	default:
		return ""
	}
}

// UploadPackVivantDoc permet de glisser-déposer rapidement un PDF sur une des 5 pastilles Pack Vivant.
func (h *OnboardingImportHandler) UploadPackVivantDoc(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}
	if err := r.ParseMultipartForm(maxOnboardingSinglePDFBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Formulaire multipart invalide (max 25 Mo)")
		return
	}

	dossierID, err := uuid.Parse(strings.TrimSpace(r.FormValue("dossier_id")))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "dossier_id invalide")
		return
	}
	slot := strings.ToLower(strings.TrimSpace(r.FormValue("slot")))
	switch slot {
	case "de_dh", "rcp", "notice", "spec", "coa":
	default:
		writeJSONError(w, http.StatusBadRequest, "slot invalide (attendu: de_dh, rcp, notice, spec ou coa)")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Fichier PDF requis (champ 'file')")
		return
	}
	defer file.Close()

	pdfData, err := io.ReadAll(io.LimitReader(file, maxOnboardingSinglePDFBytes+1))
	if err != nil || len(pdfData) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Impossible de lire le fichier PDF")
		return
	}
	if len(pdfData) > maxOnboardingSinglePDFBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "Le fichier PDF dépasse 25 Mo")
		return
	}
	if !bytes.HasPrefix(pdfData, []byte("%PDF-")) {
		writeJSONError(w, http.StatusUnsupportedMediaType, "Seuls les fichiers PDF valides (%PDF-) sont acceptés pour le Pack Vivant")
		return
	}

	// Vérifier l'appartenance du dossier au tenant
	var productType, prodName, decNum string
	var medID, dmID *uuid.UUID
	var expDate *time.Time
	err = h.pool.QueryRow(r.Context(), `
		SELECT d.product_type, d.medicine_id, d.medical_device_id,
		       COALESCE(m.brand_name_fr, dm.commercial_name_fr, d.dossier_code),
		       COALESCE(d.anpp_official_reference, ''),
		       COALESCE(d.anpp_validity_end_date, m.expiry_date, dm.homologation_expiry_date)
		FROM dossiers d
		LEFT JOIN medicines m ON m.id = d.medicine_id
		LEFT JOIN medical_devices dm ON dm.id = d.medical_device_id
		WHERE d.id = $1 AND d.organization_id = $2
	`, dossierID, user.OrganizationID).Scan(&productType, &medID, &dmID, &prodName, &decNum, &expDate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable dans cette organisation")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	isDM := productType == string(domain.ProductTypeDispositifMedical)
	taxPath, docType, dept, titlePrefix, targetCodes := packVivantSlotMeta(slot, isDM)

	shaHex, sizeBytes, storagePath, err := h.storage.SaveForTenant(r.Context(), user.OrganizationID.String(), bytes.NewReader(pdfData))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur stockage chiffré CAS: %v", err))
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		_ = h.storage.Delete(context.Background(), storagePath)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	now := time.Now().UTC()
	docID := uuid.New()
	verID := uuid.New()
	docCode := fmt.Sprintf("PVV-%s-%s", now.Format("20060102"), strings.ToUpper(docID.String()[:6]))
	titleFR := fmt.Sprintf("%s — %s", titlePrefix, prodName)
	if decNum != "" {
		titleFR = fmt.Sprintf("%s — %s (%s)", titlePrefix, prodName, decNum)
	}

	_, err = tx.Exec(r.Context(), `
		INSERT INTO ged_documents (
			id, organization_id, taxonomy_path, title_fr, title_ar,
			document_code, document_type, department, tags, status,
			current_version, expiry_date, is_locked, locked_by,
			medicine_id, medical_device_id, created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, '',
			$5, $6, $7, $8, $9,
			'v1.0', $10, FALSE, NULL,
			$11, $12, $13, $14, $14
		)
	`, docID, user.OrganizationID, taxPath, titleFR,
		docCode, docType, dept, []string{"reprise_existant", "pack_vivant", slot}, string(domain.GEDStatusEnVigueur),
		expDate, medID, dmID, user.UserID, now)
	if err != nil {
		_ = h.storage.Delete(context.Background(), storagePath)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_, err = tx.Exec(r.Context(), `
		INSERT INTO ged_versions (
			id, document_id, version_label, is_major_version, revision_summary,
			file_sha256, file_size_bytes, mime_type, original_filename,
			storage_path, is_signed_dt, author_id, created_at
		) VALUES (
			$1, $2, 'v1.0', TRUE, 'Rattachement rapide Pack Vivant (Jalon 3.11)',
			$3, $4, 'application/pdf', $5,
			$6, FALSE, $7, $8
		)
	`, verID, docID, shaHex, sizeBytes, filepath.Base(header.Filename), storagePath, user.UserID, now)
	if err != nil {
		_ = h.storage.Delete(context.Background(), storagePath)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if len(targetCodes) > 0 {
		_, _ = tx.Exec(r.Context(), `
			UPDATE dossier_checklist_items
			SET ged_document_id = $1, status = 'approuve_dt', workflow_status = 'approuve',
			    validation_notes = 'Pack Vivant (Reprise ex-ANPP)', updated_at = $2
			WHERE dossier_id = $3 AND UPPER(item_code) = ANY($4)
		`, docID, now, dossierID, targetCodes)
	}

	if h.audit != nil {
		uid := user.UserID
		_, err = h.audit.LogTx(r.Context(), tx, &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &uid,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionOnboardingPackDocAttached,
			EntityType:     "ged_document",
			EntityID:       docID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"dossier_id": dossierID.String(),
				"slot":       slot,
				"filename":   filepath.Base(header.Filename),
				"sha256":     shaHex,
			},
		})
		if err != nil {
			_ = h.storage.Delete(context.Background(), storagePath)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		_ = h.storage.Delete(context.Background(), storagePath)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"document_id": docID.String(),
		"slot":        slot,
		"sha256":      shaHex,
		"title_fr":    titleFR,
	})
}

// GenerateGoLivePV génère le Procès-Verbal PDF de Reprise d'Existant & Mise en Production GxP (Étape 5).
func (h *OnboardingImportHandler) GenerateGoLivePV(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil || user.OrganizationID == uuid.Nil {
		writeJSONError(w, http.StatusUnauthorized, "Session tenant requise")
		return
	}

	var orgName, estName, pdtName string
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COALESCE(o.name, 'Organisation'),
		       COALESCE((SELECT name_fr FROM establishments WHERE organization_id = o.id LIMIT 1), o.name),
		       COALESCE((SELECT technical_director_name FROM establishments WHERE organization_id = o.id LIMIT 1), 'Pharmacien Directeur Technique')
		FROM organizations o WHERE o.id = $1
	`, user.OrganizationID).Scan(&orgName, &estName, &pdtName)

	var medCount, dmCount, approvedDossierCount, gedCount int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			(SELECT COUNT(*) FROM medicines WHERE organization_id = $1),
			(SELECT COUNT(*) FROM medical_devices WHERE organization_id = $1),
			(SELECT COUNT(*) FROM dossiers WHERE organization_id = $1 AND status = 'approuve_anpp'),
			(SELECT COUNT(*) FROM ged_documents WHERE organization_id = $1)
	`, user.OrganizationID).Scan(&medCount, &dmCount, &approvedDossierCount, &gedCount)

	// Récupérer les 20 derniers documents Pack Vivant avec SHA-256 pour scellement global dans le PV
	type pvDoc struct {
		Code   string
		Title  string
		SHA256 string
	}
	var pvDocs []pvDoc
	if rows, err := h.pool.Query(r.Context(), `
		SELECT d.document_code, d.title_fr, COALESCE(v.file_sha256, '')
		FROM ged_documents d
		LEFT JOIN ged_versions v ON v.document_id = d.id AND v.version_label = d.current_version
		WHERE d.organization_id = $1
		ORDER BY d.created_at DESC
		LIMIT 20
	`, user.OrganizationID); err == nil {
		for rows.Next() {
			var pd pvDoc
			if rows.Scan(&pd.Code, &pd.Title, &pd.SHA256) == nil {
				pvDocs = append(pvDocs, pd)
			}
		}
		rows.Close()
	}

	now := time.Now().UTC()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	// En-tête
	pdf.SetFillColor(11, 25, 44)
	pdf.Rect(0, 0, 210, 28, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 14)
	pdf.SetXY(15, 7)
	pdf.Cell(180, 7, tr("SANAD PHARMA - PROCES-VERBAL DE MISE EN PRODUCTION GxP"))
	pdf.SetFont("Arial", "", 9)
	pdf.SetXY(15, 16)
	pdf.Cell(180, 5, tr(fmt.Sprintf("Reprise d'Existant (Pack Vivant) & Qualification Operationnelle - 21 CFR Part 11 / ALCOA+ | %s UTC", now.Format("2006-01-02 15:04"))))

	pdf.SetTextColor(15, 23, 42)
	pdf.SetY(35)
	pdf.SetFont("Arial", "B", 11)
	pdf.Cell(0, 7, tr("1. Identification de l'Etablissement & Perimetre de Reprise"))
	pdf.Ln(8)

	pdf.SetFont("Arial", "", 9.5)
	pdf.Cell(0, 6, tr(fmt.Sprintf("Organisation / Etablissement : %s (%s)", estName, orgName)))
	pdf.Ln(5.5)
	pdf.Cell(0, 6, tr(fmt.Sprintf("Pharmacien Directeur Technique (PDT) : %s", pdtName)))
	pdf.Ln(5.5)
	pdf.Cell(0, 6, tr(fmt.Sprintf("Portefeuille repris : %d Medicament(s) | %d Dispositif(s) Medical(aux) | %d Dossier(s) DE/DH actifs | %d Document(s) GED", medCount, dmCount, approvedDossierCount, gedCount)))
	pdf.Ln(9)

	pdf.SetFont("Arial", "B", 11)
	pdf.Cell(0, 7, tr("2. Inventaire Cryptographique SHA-256 des Pieces GED Reprises (Extrait)"))
	pdf.Ln(8)

	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Arial", "B", 8.5)
	pdf.CellFormat(32, 6.5, "Code GED", "1", 0, "L", true, 0, "")
	pdf.CellFormat(88, 6.5, tr("Intitule du Document"), "1", 0, "L", true, 0, "")
	pdf.CellFormat(60, 6.5, "Empreinte SHA-256 (Tronquee)", "1", 1, "L", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	if len(pvDocs) == 0 {
		pdf.CellFormat(180, 6.5, tr("Aucun document GED enregistre a ce stade."), "1", 1, "C", false, 0, "")
	} else {
		for _, pd := range pvDocs {
			title := pd.Title
			if len(title) > 52 {
				title = title[:49] + "..."
			}
			hashShort := pd.SHA256
			if len(hashShort) > 28 {
				hashShort = hashShort[:28] + "..."
			}
			pdf.CellFormat(32, 6, tr(pd.Code), "1", 0, "L", false, 0, "")
			pdf.CellFormat(88, 6, tr(title), "1", 0, "L", false, 0, "")
			pdf.CellFormat(60, 6, hashShort, "1", 1, "L", false, 0, "")
		}
	}

	pdf.Ln(8)
	pdf.SetFont("Arial", "B", 11)
	pdf.Cell(0, 7, tr("3. Visa de Validation & Autorisation de Mise en Production (GxP)"))
	pdf.Ln(8)
	pdf.SetFont("Arial", "", 9)
	pdf.MultiCell(180, 5, tr("Les soussignes attestent que la reprise du portefeuille reglementaire existant (DE/DH et Pack Vivant GED) a ete verifiee conformement au protocole OQ-ONB-01 et autorisent l'exploitation en routine de SANAD PHARMA."), "", "L", false)
	pdf.Ln(8)

	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(90, 22, tr("Pharmacien Directeur Technique (PDT)\nDate & Signature :"), "1", 0, "TL", false, 0, "")
	pdf.CellFormat(90, 22, tr("Responsable Assurance Qualite (AQ)\nDate & Signature :"), "1", 1, "TL", false, 0, "")

	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Erreur génération PV PDF: %v", err))
		return
	}

	if h.audit != nil {
		uid := user.UserID
		_, _ = h.audit.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &uid,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionOnboardingGoLivePV,
			EntityType:     "onboarding_pv",
			EntityID:       user.OrganizationID.String(),
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Details: map[string]any{
				"medicines_count": medCount,
				"dm_count":        dmCount,
				"ged_count":       gedCount,
			},
		})
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="PV_Mise_En_Production_GxP_%s.pdf"`, now.Format("20060102")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBuf.Bytes())
}

func coalesceNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Helper utilisé dans les tests ou appels internes pour sérialiser proprement une réponse JSON.
func mustJSONString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

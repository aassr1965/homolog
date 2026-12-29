package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
	"homolog/internal/domain"
	"homolog/internal/storage"
)

func TestOnboardingTemplates_RoundTripXLSXAndCSV(t *testing.T) {
	// 1. XLSX multi-onglets
	xlsxBytes, err := GenerateLegacyXLSXTemplate()
	if err != nil {
		t.Fatalf("GenerateLegacyXLSXTemplate: %v", err)
	}
	sheets, err := ParseSpreadsheetFile("template.xlsx", xlsxBytes)
	if err != nil {
		t.Fatalf("ParseSpreadsheetFile(xlsx): %v", err)
	}
	if len(sheets) < 2 {
		t.Fatalf("attendu >= 2 onglets XLSX, obtenu %d", len(sheets))
	}
	if len(sheets[0].Rows) != 1 || sheets[0].Rows[0]["numero_de_anpp"] != "DE-2023-0145" {
		t.Fatalf("ligne exemple Medicaments_DE inattendue: %+v", sheets[0].Rows)
	}
	if len(sheets[1].Rows) != 1 || sheets[1].Rows[0]["numero_dh_anpp"] != "DH-2024-0082" {
		t.Fatalf("ligne exemple Dispositifs_DM inattendue: %+v", sheets[1].Rows)
	}

	// 2. CSV UTF-8 BOM (médicaments + DM)
	csvMed, err := GenerateLegacyCSVTemplate("medicines")
	if err != nil {
		t.Fatalf("GenerateLegacyCSVTemplate(medicines): %v", err)
	}
	medSheets, err := ParseSpreadsheetFile("med.csv", csvMed)
	if err != nil || len(medSheets) != 1 || len(medSheets[0].Rows) != 1 {
		t.Fatalf("ParseSpreadsheetFile(csv med) échoué: err=%v sheets=%+v", err, medSheets)
	}

	csvDM, err := GenerateLegacyCSVTemplate("dm")
	if err != nil {
		t.Fatalf("GenerateLegacyCSVTemplate(dm): %v", err)
	}
	dmSheets, err := ParseSpreadsheetFile("dm.csv", csvDM)
	if err != nil || len(dmSheets) != 1 || len(dmSheets[0].Rows) != 1 {
		t.Fatalf("ParseSpreadsheetFile(csv dm) échoué: err=%v sheets=%+v", err, dmSheets)
	}

	// 3. Parsing date flexible (ISO, FR, serial Excel)
	if d, err := parseFlexibleDate("15/06/2028"); err != nil || d == nil || d.Format("2006-01-02") != "2028-06-15" {
		t.Fatalf("parseFlexibleDate FR échoué: d=%v err=%v", d, err)
	}
	if d, err := parseFlexibleDate("45658"); err != nil || d == nil || d.Year() != 2025 {
		t.Fatalf("parseFlexibleDate Excel serial échoué: d=%v err=%v", d, err)
	}
}

func TestOnboardingValidation_ErrorsDuplicatesAndJ180(t *testing.T) {
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	existing := map[string]bool{"DE-EXIST-001": true}
	seen := map[string]bool{}

	// Ligne valide avec alerte J-180 (expiration dans 90 jours)
	r1 := validateLegacyRow("Medicaments_DE", 2, "medicament", map[string]string{
		"nom_marque_fr":      "CARDIOSAN 10 mg",
		"dci_fr":             "Amlodipine",
		"dosage_fr":          "10 mg",
		"forme_fr":           "Comprimé",
		"voie_fr":            "Voie orale",
		"origine":            "generique_local",
		"numero_de_anpp":     "DE-2022-0900",
		"date_octroi_de":     "2022-03-29",
		"date_expiration_de": "2027-03-29",
	}, existing, seen, now)
	if r1.result.Status != "warning" || !r1.result.AlertJ180 {
		t.Fatalf("attendu warning + AlertJ180=true, obtenu status=%s alert=%v errs=%v", r1.result.Status, r1.result.AlertJ180, r1.result.Errors)
	}

	// Doublon dans le fichier
	rDup := validateLegacyRow("Medicaments_DE", 3, "medicament", map[string]string{
		"nom_marque_fr":  "CARDIOSAN BIS",
		"dci_fr":         "Amlodipine",
		"dosage_fr":      "10 mg",
		"forme_fr":       "Comprimé",
		"numero_de_anpp": "DE-2022-0900",
	}, existing, seen, now)
	if rDup.result.Status != "error" {
		t.Fatalf("attendu erreur doublon fichier, obtenu %s", rDup.result.Status)
	}

	// Doublon déjà en base
	rExist := validateLegacyRow("Medicaments_DE", 4, "medicament", map[string]string{
		"nom_marque_fr":  "EXISTANT",
		"dci_fr":         "Paracétamol",
		"dosage_fr":      "500 mg",
		"forme_fr":       "Comprimé",
		"numero_de_anpp": "DE-EXIST-001",
	}, existing, seen, now)
	if rExist.result.Status != "error" {
		t.Fatalf("attendu erreur doublon base, obtenu %s", rExist.result.Status)
	}

	// Classe DM invalide
	rDM := validateLegacyRow("Dispositifs_DM", 2, "dispositif_medical", map[string]string{
		"nom_commercial_fr": "CATHETER X",
		"classe_dm":         "IV",
		"numero_dh_anpp":    "DH-2025-999",
	}, existing, seen, now)
	if rDM.result.Status != "error" {
		t.Fatalf("attendu erreur classe DM invalide, obtenu %s", rDM.result.Status)
	}
}

func buildTestPackZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func makeMultipartReq(t *testing.T, url, fileName string, fileData []byte, zipName string, zipData []byte, fields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = io.Copy(fw, bytes.NewReader(fileData))

	if len(zipData) > 0 {
		zw, err := mw.CreateFormFile("pack_zip", zipName)
		if err != nil {
			t.Fatalf("CreateFormFile zip: %v", err)
		}
		_, _ = io.Copy(zw, bytes.NewReader(zipData))
	}
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestOnboardingImport_EndToEnd_PreviewCommitPackVivantAndPV(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL local indisponible: %v", err)
	}
	defer db.Close()

	var orgID, userID uuid.UUID
	var userEmail string
	err = db.Pool.QueryRow(ctx, `
		SELECT id, organization_id, email FROM users
		WHERE role IN ('admin_laboratoire', 'directeur_technique') AND is_active = TRUE
		LIMIT 1
	`).Scan(&userID, &orgID, &userEmail)
	if err != nil {
		t.Skip("Aucun utilisateur admin_laboratoire/directeur_technique disponible")
	}

	tmpDir := t.TempDir()
	store, err := storage.NewLocalCASStorage(tmpDir)
	if err != nil {
		t.Fatalf("NewLocalCASProvider: %v", err)
	}
	auditSvc := audit.NewService(db.Pool)
	h := NewOnboardingImportHandler(db.Pool, store, auditSvc)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			su := &auth.SessionUser{
				UserID:         userID,
				OrganizationID: orgID,
				Email:          userEmail,
				Role:           string(domain.RoleAdminLaboratoire),
			}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, su)))
		})
	})
	r.Get("/api/v1/onboarding/import/template", h.DownloadTemplate)
	r.Post("/api/v1/onboarding/import/preview", h.PreviewImport)
	r.Post("/api/v1/onboarding/import/commit", h.CommitImport)
	r.Get("/api/v1/onboarding/pack-vivant", h.ListPackVivant)
	r.Post("/api/v1/onboarding/pack-vivant/upload", h.UploadPackVivantDoc)
	r.Get("/api/v1/onboarding/golive-pv/pdf", h.GenerateGoLivePV)

	// 1. Téléchargement gabarit XLSX
	recTpl := httptest.NewRecorder()
	r.ServeHTTP(recTpl, httptest.NewRequest(http.MethodGet, "/api/v1/onboarding/import/template?format=xlsx", nil))
	if recTpl.Code != http.StatusOK || recTpl.Body.Len() < 500 {
		t.Fatalf("DownloadTemplate échoué: code=%d len=%d", recTpl.Code, recTpl.Body.Len())
	}

	// 2. Construire un CSV unique + un ZIP Pack Vivant (PDF valide)
	suffix := strings.ToUpper(uuid.New().String()[:6])
	decNum := "DE-TEST-" + suffix
	expDate := time.Now().UTC().AddDate(0, 3, 0).Format("2006-01-02") // < 180 jours => alerte J-180
	csvData := fmt.Sprintf("\xEF\xBB\xBFnom_marque_fr;dci_fr;dosage_fr;forme_fr;voie_fr;origine;site_fabricant;pays_fabricant;numero_de_anpp;date_octroi_de;date_expiration_de;fichier_de;fichier_rcp\n"+
		"TESTSAN %s;Ibuprofène;400 mg;Comprimé;Voie orale;generique_local;Unité Test %s;DZ;%s;2022-01-10;%s;DE_%s.pdf;RCP_%s.pdf\n",
		suffix, suffix, decNum, expDate, suffix, suffix)

	minimalPDF := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	zipBytes := buildTestPackZip(t, map[string][]byte{
		fmt.Sprintf("%s/DE_%s.pdf", decNum, suffix):  minimalPDF,
		fmt.Sprintf("%s/RCP_%s.pdf", decNum, suffix): minimalPDF,
		"_ETABLISSEMENT/Agrement_MIPH_Test.pdf":      minimalPDF,
	})

	// Nettoyage en fin de test
	var createdDossierID, createdMedID string
	defer func() {
		if createdDossierID != "" {
			_, _ = db.Pool.Exec(ctx, `DELETE FROM dossier_checklist_items WHERE dossier_id = $1`, createdDossierID)
			_, _ = db.Pool.Exec(ctx, `DELETE FROM dossiers WHERE id = $1`, createdDossierID)
		}
		if createdMedID != "" {
			_, _ = db.Pool.Exec(ctx, `DELETE FROM ged_versions WHERE document_id IN (SELECT id FROM ged_documents WHERE medicine_id = $1)`, createdMedID)
			_, _ = db.Pool.Exec(ctx, `DELETE FROM ged_documents WHERE medicine_id = $1`, createdMedID)
			var prodID uuid.UUID
			if db.Pool.QueryRow(ctx, `SELECT product_id FROM medicines WHERE id = $1`, createdMedID).Scan(&prodID) == nil {
				_, _ = db.Pool.Exec(ctx, `DELETE FROM medicine_manufacturing_sites WHERE medicine_id = $1`, createdMedID)
				_, _ = db.Pool.Exec(ctx, `DELETE FROM medicines WHERE id = $1`, createdMedID)
				_, _ = db.Pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, prodID)
			}
		}
		_, _ = db.Pool.Exec(ctx, `DELETE FROM ged_versions WHERE document_id IN (SELECT id FROM ged_documents WHERE organization_id = $1 AND title_fr = 'Agrement_MIPH_Test')`, orgID)
		_, _ = db.Pool.Exec(ctx, `DELETE FROM ged_documents WHERE organization_id = $1 AND title_fr = 'Agrement_MIPH_Test'`, orgID)
		_, _ = db.Pool.Exec(ctx, `DELETE FROM manufacturing_sites WHERE organization_id = $1 AND site_name_fr = $2`, orgID, "Unité Test "+suffix)
	}()

	// 3. Preview (Dry-Run)
	reqPrev := makeMultipartReq(t, "/api/v1/onboarding/import/preview", "reprise.csv", []byte(csvData), "pack.zip", zipBytes, nil)
	recPrev := httptest.NewRecorder()
	r.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK {
		t.Fatalf("PreviewImport attendu 200, obtenu %d: %s", recPrev.Code, recPrev.Body.String())
	}
	var prevResp LegacyImportPreviewResponse
	if err := json.Unmarshal(recPrev.Body.Bytes(), &prevResp); err != nil {
		t.Fatalf("Unmarshal preview: %v", err)
	}
	if prevResp.TotalRows != 1 || prevResp.ErrorRows != 0 || prevResp.AlertJ180Count != 1 || prevResp.ZipPDFCount != 3 {
		t.Fatalf("Preview inattendu: %+v", prevResp)
	}

	// 4. Commit transactionnel
	reqCom := makeMultipartReq(t, "/api/v1/onboarding/import/commit", "reprise.csv", []byte(csvData), "pack.zip", zipBytes, nil)
	recCom := httptest.NewRecorder()
	r.ServeHTTP(recCom, reqCom)
	if recCom.Code != http.StatusOK {
		t.Fatalf("CommitImport attendu 200, obtenu %d: %s", recCom.Code, recCom.Body.String())
	}
	var comResp LegacyImportPreviewResponse
	if err := json.Unmarshal(recCom.Body.Bytes(), &comResp); err != nil {
		t.Fatalf("Unmarshal commit: %v", err)
	}
	if !comResp.Committed || comResp.ImportedMedCount != 1 || comResp.ImportedGEDCount != 3 {
		t.Fatalf("Commit inattendu: %+v", comResp)
	}
	createdMedID = comResp.Rows[0].CreatedProductID
	createdDossierID = comResp.Rows[0].CreatedDossierID

	// Vérifier l'entrée Audit Trail LEGACY_PORTFOLIO_IMPORTED
	var auditCount int
	if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1 AND action = $2`, orgID, audit.ActionLegacyPortfolioImported).Scan(&auditCount); err != nil || auditCount == 0 {
		t.Fatalf("Audit Trail LEGACY_PORTFOLIO_IMPORTED absent: err=%v count=%d", err, auditCount)
	}

	// 5. ListPackVivant & UploadPackVivantDoc (slot 'coa')
	recList := httptest.NewRecorder()
	r.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/v1/onboarding/pack-vivant", nil))
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), decNum) {
		t.Fatalf("ListPackVivant inattendu: code=%d body=%s", recList.Code, recList.Body.String())
	}

	reqUp := makeMultipartReq(t, "/api/v1/onboarding/pack-vivant/upload", "CoA_Test.pdf", minimalPDF, "", nil, map[string]string{
		"dossier_id": createdDossierID,
		"slot":       "coa",
	})
	recUp := httptest.NewRecorder()
	r.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusCreated {
		t.Fatalf("UploadPackVivantDoc attendu 201, obtenu %d: %s", recUp.Code, recUp.Body.String())
	}

	// 6. Génération PV Go-Live PDF
	recPV := httptest.NewRecorder()
	r.ServeHTTP(recPV, httptest.NewRequest(http.MethodGet, "/api/v1/onboarding/golive-pv/pdf", nil))
	if recPV.Code != http.StatusOK || !bytes.HasPrefix(recPV.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("GenerateGoLivePV échoué: code=%d len=%d", recPV.Code, recPV.Body.Len())
	}
}

func TestOnboardingImport_ZipLimitsGuard(t *testing.T) {
	h := NewOnboardingImportHandler(nil, nil, nil)
	minimalPDF := []byte("%PDF-1.4\n%%EOF\n")
	entries := make(map[string][]byte, maxOnboardingZipEntries+2)
	for i := 0; i <= maxOnboardingZipEntries; i++ {
		entries[fmt.Sprintf("DE-001/doc_%04d.pdf", i)] = minimalPDF
	}
	zipBytes := buildTestPackZip(t, entries)
	csvData := []byte("nom_marque_fr;dci_fr;dosage_fr;forme_fr;numero_de_anpp\nPROD;DCI;500mg;Comp;DE-001\n")

	req := makeMultipartReq(t, "/api/v1/onboarding/import/preview", "reprise.csv", csvData, "too_many.zip", zipBytes, nil)
	_, _, _, _, err := h.parseAndValidateMultipart(context.Background(), req, uuid.New())
	if err == nil || !strings.Contains(err.Error(), "limite maximale") {
		t.Fatalf("attendu rejet dépassement nombre de PDFs ZIP, obtenu err=%v", err)
	}
}

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
)

// ScannerHandler gère la numérisation directe, la capture caméra, eSCL/AirScan, Hot Folder et l'OCR BPF (Jalon 3.6).
type ScannerHandler struct {
	pool     *pgxpool.Pool
	auditSvc *audit.Service
}

// NewScannerHandler initialise le handler du module Scanner & OCR.
func NewScannerHandler(pool *pgxpool.Pool, auditSvc *audit.Service) *ScannerHandler {
	return &ScannerHandler{pool: pool, auditSvc: auditSvc}
}

// ScannerConfig représente la configuration multi-sources par établissement.
type ScannerConfig struct {
	OrganizationID       uuid.UUID `json:"organization_id"`
	DefaultSource        string    `json:"default_source"`
	ESCLHost             string    `json:"escl_host"`
	ESCLUsername         string    `json:"escl_username"`
	ESCLSkipTLSVerify    bool      `json:"escl_skip_tls_verify"`
	HotFolderPath        string    `json:"hot_folder_path"`
	HotFolderArchiveMode string    `json:"hot_folder_archive_mode"`
	LocalAgentURL        string    `json:"local_agent_url"`
	DefaultProfile       string    `json:"default_profile"`
	OCREnabled           bool      `json:"ocr_enabled"`
	OCRLanguages         string    `json:"ocr_languages"`
	OCRAvailable         bool      `json:"ocr_available"`
	OCREngineVersion     string    `json:"ocr_engine_version"`
}

func detectTesseract() (bool, string) {
	path, err := exec.LookPath("tesseract")
	if err != nil || path == "" {
		return false, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return true, "tesseract"
	}
	firstLine := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	return true, firstLine
}

// DetectDocumentRouting suggère un classement réglementaire automatique à partir du texte OCR / QR-code.
func DetectDocumentRouting(text string) string {
	up := strings.ToUpper(text)
	switch {
	case strings.Contains(up, "BV1") || strings.Contains(up, "BV2") || strings.Contains(up, "QUITTANCE") || strings.Contains(up, "REDEVANCE"):
		return "1.A.4 — Quittance & Redevance ANPP"
	case strings.Contains(up, "PRE-SOUMISSION") || strings.Contains(up, "PRÉ-SOUMISSION") || strings.Contains(up, "RENDEZ-VOUS ANPP"):
		return "1.A.5 — Pré-soumission / Rendez-vous ANPP"
	case strings.Contains(up, "ES-REG-05") || strings.Contains(up, "LNCPP") || strings.Contains(up, "LIBERATION DE LOT") || strings.Contains(up, "LIBÉRATION DE LOT"):
		return "02_02_Certificats_BPF_ISO — Libération de Lot DCE"
	case strings.Contains(up, "HOMOLOGATION") || strings.Contains(up, "DISPOSITIF MEDICAL") || strings.Contains(up, "DISPOSITIF MÉDICAL") || strings.Contains(up, "ISO 13485"):
		return "DM.A — Homologation Dispositifs Médicaux"
	case strings.Contains(up, "PHARMACOVIGILANCE") || strings.Contains(up, "CNPM") || strings.Contains(up, "PSMF"):
		return "04_01_Pharmacovigilance — CNPM / BPPV v2.0"
	case strings.Contains(up, "AGREMENT") || strings.Contains(up, "AGRÉMENT") || strings.Contains(up, "MIPH"):
		return "01_01_Agrements_MIPH — Corporate"
	default:
		return ""
	}
}

func runTesseractOnImage(imgBytes []byte, ext, langs string) (string, bool) {
	ok, _ := detectTesseract()
	if !ok {
		return "", false
	}
	if strings.TrimSpace(langs) == "" {
		langs = "fra+ara+eng"
	}
	tmpFile, err := os.CreateTemp("", "sanad_ocr_*"+ext)
	if err != nil {
		return "", false
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	_, _ = tmpFile.Write(imgBytes)
	_ = tmpFile.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tesseract", tmpPath, "stdout", "-l", langs).Output()
	if err != nil {
		// Repli en langue par défaut si un pack langue manque
		out, err = exec.CommandContext(ctx, "tesseract", tmpPath, "stdout").Output()
		if err != nil {
			return "", false
		}
	}
	return strings.TrimSpace(string(out)), true
}

// AssembleScannedPagesPDF construit un PDF A4 multi-pages à partir d'images JPEG/PNG en mémoire.
func AssembleScannedPagesPDF(pages [][]byte, exts []string, title string) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("aucune page à assembler")
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetCreator("SANAD PHARMA — Studio Numérisation BPF / ALCOA+", true)
	pdf.SetTitle(title, true)
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)

	for i, imgData := range pages {
		ext := "JPG"
		if i < len(exts) && strings.EqualFold(exts[i], "png") {
			ext = "PNG"
		}
		imgName := fmt.Sprintf("scan_page_%d.%s", i+1, strings.ToLower(ext))
		opt := fpdf.ImageOptions{ImageType: ext, ReadDpi: true}
		info := pdf.RegisterImageOptionsReader(imgName, opt, bytes.NewReader(imgData))
		if info == nil || pdf.Err() {
			return nil, fmt.Errorf("image page %d invalide ou corrompue", i+1)
		}
		pdf.AddPage()
		// Ajustement proportionnel plein cadre A4 (210 x 297 mm) avec marge de 6 mm
		maxW, maxH := 198.0, 285.0
		w, h := info.Extent()
		if w <= 0 || h <= 0 {
			w, h = maxW, maxH
		}
		ratio := maxW / w
		if h*ratio > maxH {
			ratio = maxH / h
		}
		drawW := w * ratio
		drawH := h * ratio
		x := (210.0 - drawW) / 2.0
		y := (297.0 - drawH) / 2.0
		pdf.ImageOptions(imgName, x, y, drawW, drawH, false, opt, 0, "")
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (h *ScannerHandler) fetchConfig(ctx context.Context, orgID uuid.UUID) ScannerConfig {
	ocrOK, ocrVer := detectTesseract()
	cfg := ScannerConfig{
		OrganizationID:       orgID,
		DefaultSource:        "camera",
		ESCLSkipTLSVerify:    true,
		HotFolderArchiveMode: "move_processed",
		LocalAgentURL:        "http://127.0.0.1:9191",
		DefaultProfile:       "ctd_300dpi",
		OCREnabled:           true,
		OCRLanguages:         "fra+ara+eng",
		OCRAvailable:         ocrOK,
		OCREngineVersion:     ocrVer,
	}
	_ = h.pool.QueryRow(ctx, `
		SELECT default_source, escl_host, escl_username, escl_skip_tls_verify,
		       hot_folder_path, hot_folder_archive_mode, local_agent_url,
		       default_profile, ocr_enabled, ocr_languages
		FROM scanner_configs WHERE organization_id = $1
	`, orgID).Scan(
		&cfg.DefaultSource, &cfg.ESCLHost, &cfg.ESCLUsername, &cfg.ESCLSkipTLSVerify,
		&cfg.HotFolderPath, &cfg.HotFolderArchiveMode, &cfg.LocalAgentURL,
		&cfg.DefaultProfile, &cfg.OCREnabled, &cfg.OCRLanguages,
	)
	return cfg
}

// GetScannerConfig retourne la configuration scanner/OCR de l'établissement.
func (h *ScannerHandler) GetScannerConfig(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	writeJSON(w, http.StatusOK, h.fetchConfig(r.Context(), user.OrganizationID))
}

// UpdateScannerConfig enregistre la configuration multi-sources (Caméra, eSCL, Hot Folder, Agent USB, OCR).
func (h *ScannerHandler) UpdateScannerConfig(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req ScannerConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	switch req.DefaultSource {
	case "camera", "escl", "hot_folder", "local_agent":
	default:
		req.DefaultSource = "camera"
	}
	if req.DefaultProfile == "" {
		req.DefaultProfile = "ctd_300dpi"
	}
	if req.LocalAgentURL == "" {
		req.LocalAgentURL = "http://127.0.0.1:9191"
	}
	if req.OCRLanguages == "" {
		req.OCRLanguages = "fra+ara+eng"
	}
	if req.HotFolderArchiveMode != "keep" && req.HotFolderArchiveMode != "delete" {
		req.HotFolderArchiveMode = "move_processed"
	}

	cleanHotFolder := strings.TrimSpace(req.HotFolderPath)
	if cleanHotFolder != "" {
		if strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas") {
			writeJSONError(w, http.StatusForbidden, "Le Hot Folder serveur est désactivé en mode SaaS mutualisé")
			return
		}
		if err := validateHotFolderPath(cleanHotFolder); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO scanner_configs (
			organization_id, default_source, escl_host, escl_username, escl_skip_tls_verify,
			hot_folder_path, hot_folder_archive_mode, local_agent_url, default_profile,
			ocr_enabled, ocr_languages, updated_by, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW())
		ON CONFLICT (organization_id) DO UPDATE SET
			default_source = EXCLUDED.default_source,
			escl_host = EXCLUDED.escl_host,
			escl_username = EXCLUDED.escl_username,
			escl_skip_tls_verify = EXCLUDED.escl_skip_tls_verify,
			hot_folder_path = EXCLUDED.hot_folder_path,
			hot_folder_archive_mode = EXCLUDED.hot_folder_archive_mode,
			local_agent_url = EXCLUDED.local_agent_url,
			default_profile = EXCLUDED.default_profile,
			ocr_enabled = EXCLUDED.ocr_enabled,
			ocr_languages = EXCLUDED.ocr_languages,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
	`, user.OrganizationID, req.DefaultSource, strings.TrimSpace(req.ESCLHost), strings.TrimSpace(req.ESCLUsername),
		req.ESCLSkipTLSVerify, strings.TrimSpace(req.HotFolderPath), req.HotFolderArchiveMode,
		strings.TrimSpace(req.LocalAgentURL), req.DefaultProfile, req.OCREnabled, strings.TrimSpace(req.OCRLanguages), user.UserID,
	)
	if err != nil {
		log.Printf("[Scanner] Erreur interne : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur interne du service de numérisation")
		return
	}
	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "SCANNER_CONFIG_UPDATED",
			EntityType:     "scanner_config",
			EntityID:       user.OrganizationID.String(),
			Details:        map[string]any{"default_source": req.DefaultSource, "ocr_enabled": req.OCREnabled},
			IPAddress:      getClientIP(r),
		})
	}
	writeJSON(w, http.StatusOK, h.fetchConfig(r.Context(), user.OrganizationID))
}

// AssembleScanPDF assemble des pages scannées (DataURL JPEG/PNG) en PDF A4 scellé SHA-256 + OCR serveur optionnel.
func (h *ScannerHandler) AssembleScanPDF(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		FileName    string   `json:"file_name"`
		SourceType  string   `json:"source_type"`
		ProfileCode string   `json:"profile_code"`
		PagesBase64 []string `json:"pages_base64"`
		RunOCR      bool     `json:"run_ocr"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 45<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload de numérisation invalide")
		return
	}
	if len(req.PagesBase64) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Aucune page capturée à convertir en PDF")
		return
	}

	rawPages := make([][]byte, 0, len(req.PagesBase64))
	exts := make([]string, 0, len(req.PagesBase64))
	for i, raw := range req.PagesBase64 {
		ext := "jpg"
		b64 := strings.TrimSpace(raw)
		if idx := strings.Index(b64, ","); idx != -1 {
			header := strings.ToLower(b64[:idx])
			if strings.Contains(header, "image/png") {
				ext = "png"
			}
			b64 = b64[idx+1:]
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(decoded) == 0 {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Page %d illisible (base64 invalide)", i+1))
			return
		}
		rawPages = append(rawPages, decoded)
		exts = append(exts, ext)
	}

	fileName := strings.TrimSpace(req.FileName)
	if fileName == "" {
		fileName = fmt.Sprintf("SCAN_SANAD_%s.pdf", time.Now().Format("20060102_150405"))
	}
	if !strings.HasSuffix(strings.ToLower(fileName), ".pdf") {
		fileName += ".pdf"
	}
	sourceType := strings.TrimSpace(req.SourceType)
	if sourceType == "" {
		sourceType = "camera"
	}
	profileCode := strings.TrimSpace(req.ProfileCode)
	if profileCode == "" {
		profileCode = "ctd_300dpi"
	}

	pdfBytes, err := AssembleScannedPagesPDF(rawPages, exts, fileName)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Erreur assemblage PDF : "+err.Error())
		return
	}

	sum := sha256.Sum256(pdfBytes)
	shaHex := hex.EncodeToString(sum[:])

	cfg := h.fetchConfig(r.Context(), user.OrganizationID)
	ocrApplied := false
	ocrEngine := ""
	var ocrTextBuilder strings.Builder
	if req.RunOCR && cfg.OCREnabled && cfg.OCRAvailable {
		ocrEngine = cfg.OCREngineVersion
		for i, page := range rawPages {
			txt, ok := runTesseractOnImage(page, "."+exts[i], cfg.OCRLanguages)
			if ok {
				ocrApplied = true
				if txt != "" {
					ocrTextBuilder.WriteString(txt)
					ocrTextBuilder.WriteString("\n")
				}
			}
		}
	}
	ocrText := strings.TrimSpace(ocrTextBuilder.String())
	routing := DetectDocumentRouting(ocrText + " " + fileName)
	previewText := ocrText
	if len(previewText) > 600 {
		previewText = previewText[:600]
	}

	_, _ = h.pool.Exec(r.Context(), `
		INSERT INTO scan_ingestion_logs (
			organization_id, user_id, source_type, profile_code, file_name,
			page_count, sha256_hash, size_bytes, ocr_applied, ocr_engine,
			ocr_char_count, ocr_text_preview, detected_routing
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`, user.OrganizationID, user.UserID, sourceType, profileCode, fileName,
		len(rawPages), shaHex, int64(len(pdfBytes)), ocrApplied, ocrEngine,
		len(ocrText), previewText, routing,
	)

	if h.auditSvc != nil {
		_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "DOCUMENT_SCANNED_ALCOA",
			EntityType:     "scan_ingestion",
			EntityID:       shaHex,
			Details: map[string]any{
				"file_name":        fileName,
				"source_type":      sourceType,
				"page_count":       len(rawPages),
				"sha256":           shaHex,
				"ocr_applied":      ocrApplied,
				"detected_routing": routing,
			},
			IPAddress: getClientIP(r),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"file_name":        fileName,
		"mime_type":        "application/pdf",
		"page_count":       len(rawPages),
		"size_bytes":       len(pdfBytes),
		"sha256":           shaHex,
		"ocr_applied":      ocrApplied,
		"ocr_engine":       ocrEngine,
		"ocr_text_preview": previewText,
		"detected_routing": routing,
		"pdf_base64":       base64.StdEncoding.EncodeToString(pdfBytes),
	})
}

// ProbeESCLScanner vérifie la joignabilité d'un scanner réseau eSCL / AirScan.
func (h *ScannerHandler) ProbeESCLScanner(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		ESCLHost string `json:"escl_host"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cfg := h.fetchConfig(r.Context(), user.OrganizationID)
	host := strings.TrimRight(strings.TrimSpace(req.ESCLHost), "/")
	if host == "" {
		host = strings.TrimRight(strings.TrimSpace(cfg.ESCLHost), "/")
	}
	if host == "" || (!strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://")) {
		writeJSONError(w, http.StatusBadRequest, "Adresse scanner eSCL invalide (ex: http://192.168.1.50/eSCL)")
		return
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas") {
		writeJSONError(w, http.StatusForbidden, "La sonde scanner eSCL réseau est désactivée en mode SaaS")
		return
	}
	if err := validateESCLHostURL(host); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	client := &http.Client{
		Timeout: 4 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.ESCLSkipTLSVerify}, // #nosec G402 - scanner LAN self-signed cert
		},
	}
	resp, err := client.Get(host + "/ScannerCapabilities")
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "Scanner réseau eSCL injoignable : "+err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	writeJSON(w, http.StatusOK, map[string]any{
		"reachable":   resp.StatusCode >= 200 && resp.StatusCode < 300,
		"http_status": resp.StatusCode,
		"escl_host":   host,
		"preview_len": len(body),
	})
}

// ListHotFolderFiles liste les documents en attente dans le dossier surveillé (Hot Folder).
func (h *ScannerHandler) ListHotFolderFiles(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas") {
		writeJSONError(w, http.StatusForbidden, "Le Hot Folder serveur est désactivé en mode SaaS mutualisé")
		return
	}
	cfg := h.fetchConfig(r.Context(), user.OrganizationID)
	dir := strings.TrimSpace(cfg.HotFolderPath)
	if dir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "files": []any{}})
		return
	}
	if err := validateHotFolderPath(dir); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Dossier surveillé inaccessible : "+err.Error())
		return
	}
	type hotFile struct {
		Name    string    `json:"name"`
		Size    int64     `json:"size_bytes"`
		ModTime time.Time `json:"modified_at"`
	}
	files := make([]hotFile, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".pdf" && ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, hotFile{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime()})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "path": dir, "files": files})
}

// FetchHotFolderFile ingère un document depuis le Hot Folder, calcule son SHA-256 et applique la politique d'archivage.
func (h *ScannerHandler) FetchHotFolderFile(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DEPLOYMENT_MODE")), "saas") {
		writeJSONError(w, http.StatusForbidden, "Le Hot Folder serveur est désactivé en mode SaaS mutualisé")
		return
	}
	cfg := h.fetchConfig(r.Context(), user.OrganizationID)
	dir := strings.TrimSpace(cfg.HotFolderPath)
	name := filepath.Base(strings.TrimSpace(r.URL.Query().Get("name")))
	if dir == "" || name == "" || name == "." || name == "/" || name == ".." {
		writeJSONError(w, http.StatusBadRequest, "Nom de fichier Hot Folder invalide")
		return
	}
	if err := validateHotFolderPath(dir); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".pdf" && ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		writeJSONError(w, http.StatusForbidden, "Type de fichier interdit dans le Hot Folder (uniquement PDF, JPG, PNG)")
		return
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Répertoire Hot Folder invalide")
		return
	}
	fullPath := filepath.Join(absDir, name)
	rel, err := filepath.Rel(absDir, fullPath)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		writeJSONError(w, http.StatusForbidden, "Chemin Hot Folder interdit")
		return
	}
	fi, lerr := os.Lstat(fullPath)
	if lerr != nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		writeJSONError(w, http.StatusNotFound, "Fichier introuvable ou lien symbolique interdit dans le Hot Folder")
		return
	}
	const maxHotFolderFileBytes = 50 * 1024 * 1024 // 50 Mo max anti-OOM (SEC-05)
	if fi.Size() > maxHotFolderFileBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "Fichier Hot Folder trop volumineux (limite 50 Mo)")
		return
	}
	fHandle, err := os.Open(fullPath)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Fichier introuvable dans le Hot Folder")
		return
	}
	data, err := io.ReadAll(io.LimitReader(fHandle, maxHotFolderFileBytes+1))
	_ = fHandle.Close()
	if err != nil || int64(len(data)) > maxHotFolderFileBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "Lecture fichier Hot Folder impossible ou taille dépassée")
		return
	}
	mime := "application/pdf"
	if ext == ".jpg" || ext == ".jpeg" {
		mime = "image/jpeg"
	} else if ext == ".png" {
		mime = "image/png"
	}

	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])

	// Politique d'archivage post-ingestion
	if cfg.HotFolderArchiveMode == "move_processed" {
		procDir := filepath.Join(dir, "processed")
		_ = os.MkdirAll(procDir, 0750)
		_ = os.Rename(fullPath, filepath.Join(procDir, name))
	} else if cfg.HotFolderArchiveMode == "delete" {
		_ = os.Remove(fullPath)
	}

	_, _ = h.pool.Exec(r.Context(), `
		INSERT INTO scan_ingestion_logs (organization_id, user_id, source_type, profile_code, file_name, page_count, sha256_hash, size_bytes, detected_routing)
		VALUES ($1,$2,'hot_folder',$3,$4,1,$5,$6,$7)
	`, user.OrganizationID, user.UserID, cfg.DefaultProfile, name, shaHex, int64(len(data)), DetectDocumentRouting(name))

	writeJSON(w, http.StatusOK, map[string]any{
		"file_name":        name,
		"mime_type":        mime,
		"sha256":           shaHex,
		"size_bytes":       len(data),
		"detected_routing": DetectDocumentRouting(name),
		"file_base64":      base64.StdEncoding.EncodeToString(data),
	})
}

// ListScanLogs retourne l'historique ALCOA+ des numérisations de l'établissement.
func (h *ScannerHandler) ListScanLogs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, source_type, profile_code, file_name, page_count, sha256_hash,
		       size_bytes, ocr_applied, ocr_engine, ocr_char_count, detected_routing, created_at
		FROM scan_ingestion_logs WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 50
	`, user.OrganizationID)
	if err != nil {
		log.Printf("[Scanner] Erreur interne : %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur interne du service de numérisation")
		return
	}
	defer rows.Close()
	logs := make([]map[string]any, 0)
	for rows.Next() {
		var id uuid.UUID
		var src, prof, fname, sha, eng, rout string
		var pages, ocrChars int
		var sz int64
		var ocrApp bool
		var dt time.Time
		if err := rows.Scan(&id, &src, &prof, &fname, &pages, &sha, &sz, &ocrApp, &eng, &ocrChars, &rout, &dt); err == nil {
			logs = append(logs, map[string]any{
				"id": id, "source_type": src, "profile_code": prof, "file_name": fname,
				"page_count": pages, "sha256_hash": sha, "size_bytes": sz,
				"ocr_applied": ocrApp, "ocr_engine": eng, "ocr_char_count": ocrChars,
				"detected_routing": rout, "created_at": dt,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

// validateHotFolderPath interdit la configuration d'un répertoire système, racine ou applicatif comme Hot Folder.
func validateHotFolderPath(rawDir string) error {
	clean := filepath.Clean(strings.TrimSpace(rawDir))
	if clean == "" || clean == "." || clean == ".." || clean == "/" || clean == `\` {
		return fmt.Errorf("chemin Hot Folder interdit (répertoire racine ou relatif non autorisé)")
	}
	absDir, err := filepath.Abs(clean)
	if err != nil {
		return fmt.Errorf("chemin Hot Folder invalide")
	}
	if wd, werr := os.Getwd(); werr == nil {
		absWD, _ := filepath.Abs(wd)
		if strings.EqualFold(absDir, absWD) {
			return fmt.Errorf("le répertoire applicatif serveur ne peut pas être utilisé comme Hot Folder")
		}
	}
	// Refuser tout répertoire contenant .env ou go.mod
	if _, err := os.Stat(filepath.Join(absDir, ".env")); err == nil {
		return fmt.Errorf("répertoire protégé interdit comme Hot Folder")
	}
	if _, err := os.Stat(filepath.Join(absDir, "go.mod")); err == nil {
		return fmt.Errorf("répertoire applicatif interdit comme Hot Folder")
	}
	lower := strings.ToLower(filepath.ToSlash(absDir))
	for _, forbidden := range []string{"/etc", "/proc", "/sys", "/root", "c:/windows"} {
		if lower == forbidden || strings.HasPrefix(lower, forbidden+"/") {
			return fmt.Errorf("répertoire système interdit comme Hot Folder")
		}
	}
	return nil
}

// validateESCLHostURL bloque les cibles SSRF critiques (loopback, link-local / cloud metadata).
func validateESCLHostURL(rawHost string) error {
	u, err := url.Parse(rawHost)
	if err != nil || u.Host == "" {
		return fmt.Errorf("adresse scanner eSCL invalide")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("seuls http et https sont autorisés pour eSCL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" {
		return fmt.Errorf("adresse loopback interdite pour une sonde eSCL")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("adresse loopback ou metadata interdite pour une sonde eSCL")
		}
		return nil
	}
	if ips, lerr := net.LookupIP(host); lerr == nil {
		for _, ip := range ips {
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
				return fmt.Errorf("l'hôte eSCL résout vers une adresse loopback ou metadata interdite")
			}
		}
	}
	return nil
}

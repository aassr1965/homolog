package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/database"
)

func makeTestPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{R: 245, G: 245, B: 245, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestDetectDocumentRouting(t *testing.T) {
	cases := map[string]string{
		"Quittance BV1 ANPP 2026":         "1.A.4",
		"Rendez-vous ANPP pre-soumission": "1.A.5",
		"Bordereau ES-REG-05 LNCPP":       "02_02",
		"Certificat ISO 13485 DM":         "DM.A",
		"PSMF Pharmacovigilance CNPM":     "04_01",
		"Agrement MIPH ouverture":         "01_01",
	}
	for input, wantPrefix := range cases {
		if got := DetectDocumentRouting(input); !strings.HasPrefix(got, wantPrefix) {
			t.Errorf("DetectDocumentRouting(%q) = %q, want prefix %q", input, got, wantPrefix)
		}
	}
}

func TestAssembleScannedPagesPDF(t *testing.T) {
	pngBytes := makeTestPNGBytes(t)
	pdfBytes, err := AssembleScannedPagesPDF([][]byte{pngBytes, pngBytes}, []string{"png", "png"}, "Test_Scan.pdf")
	if err != nil {
		t.Fatalf("AssembleScannedPagesPDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF header, got %q", string(pdfBytes[:min(10, len(pdfBytes))]))
	}
}

func TestScannerEndpointsAndHotFolder(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non accessible (%v)", err)
	}
	defer db.Close()

	var orgID, userID uuid.UUID
	var userEmail string
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatalf("organisation introuvable: %v", err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT id, email FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&userID, &userEmail); err != nil {
		t.Fatalf("utilisateur introuvable: %v", err)
	}

	h := NewScannerHandler(db.Pool, audit.NewService(db.Pool))
	sessUser := &auth.SessionUser{UserID: userID, OrganizationID: orgID, Email: userEmail, Role: "directeur_technique"}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), UserContextKey, sessUser)))
		})
	})
	r.Get("/api/v1/scanner/config", h.GetScannerConfig)
	r.Put("/api/v1/scanner/config", h.UpdateScannerConfig)
	r.Post("/api/v1/scanner/assemble-pdf", h.AssembleScanPDF)
	r.Get("/api/v1/scanner/hot-folder", h.ListHotFolderFiles)
	r.Get("/api/v1/scanner/hot-folder/fetch", h.FetchHotFolderFile)
	r.Get("/api/v1/scanner/logs", h.ListScanLogs)

	// 1. Configurer un Hot Folder temporaire
	hotDir := t.TempDir()
	sampleScan := filepath.Join(hotDir, "Quittance_BV1_Test.pdf")
	_ = os.WriteFile(sampleScan, []byte("%PDF-1.4\n%Test Hot Folder Scan\n"), 0640)

	cfgPayload, _ := json.Marshal(map[string]any{
		"default_source":          "hot_folder",
		"hot_folder_path":         hotDir,
		"hot_folder_archive_mode": "move_processed",
		"ocr_enabled":             true,
		"ocr_languages":           "fra+ara+eng",
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/scanner/config", bytes.NewReader(cfgPayload)))
	if w.Code != http.StatusOK {
		t.Fatalf("PUT scanner/config = %d (%s)", w.Code, w.Body.String())
	}

	// 2. Assembler un PDF scellé SHA-256 à partir d'une page PNG base64
	pngB64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeTestPNGBytes(t))
	asmPayload, _ := json.Marshal(map[string]any{
		"file_name":    "Quittance_BV1_ANPP.pdf",
		"source_type":  "camera",
		"profile_code": "quittance_nb_200dpi",
		"pages_base64": []string{pngB64},
		"run_ocr":      true,
	})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/scanner/assemble-pdf", bytes.NewReader(asmPayload)))
	if w.Code != http.StatusOK {
		t.Fatalf("POST assemble-pdf = %d (%s)", w.Code, w.Body.String())
	}
	var asmResp struct {
		SHA256          string `json:"sha256"`
		DetectedRouting string `json:"detected_routing"`
		PDFBase64       string `json:"pdf_base64"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &asmResp)
	if len(asmResp.SHA256) != 64 || !strings.HasPrefix(asmResp.DetectedRouting, "1.A.4") || asmResp.PDFBase64 == "" {
		t.Fatalf("unexpected assemble-pdf response: sha=%q routing=%q", asmResp.SHA256, asmResp.DetectedRouting)
	}

	// 3. Lister puis ingérer le fichier du Hot Folder (et vérifier archivage dans processed/)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/scanner/hot-folder", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Quittance_BV1_Test.pdf") {
		t.Fatalf("GET hot-folder = %d (%s)", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/scanner/hot-folder/fetch?name=Quittance_BV1_Test.pdf", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "1.A.4") {
		t.Fatalf("GET hot-folder/fetch = %d (%s)", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(hotDir, "processed", "Quittance_BV1_Test.pdf")); err != nil {
		t.Fatalf("expected archived file in processed/: %v", err)
	}

	// 4. Vérifier les logs ALCOA+
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/scanner/logs", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), asmResp.SHA256) {
		t.Fatalf("GET scanner/logs = %d (%s)", w.Code, w.Body.String())
	}

	// Nettoyage des logs de test
	_, _ = db.Pool.Exec(ctx, `DELETE FROM scan_ingestion_logs WHERE organization_id = $1 AND sha256_hash = $2`, orgID, asmResp.SHA256)
}

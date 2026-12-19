package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const agentVersion = "1.0.0"

// ScanDevice représente un scanner USB/WIA détecté localement sur Windows.
type ScanDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ScanRequest paramètres de numérisation envoyés par le navigateur SANAD PHARMA.
type ScanRequest struct {
	DeviceID  string `json:"device_id"`
	DPI       int    `json:"dpi"`
	ColorMode string `json:"color_mode"` // color | gray | bw
}

func isAllowedScanAgentOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	low := strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if low == "https://pharma.dzairdev.com" ||
		strings.HasPrefix(low, "http://localhost:") || low == "http://localhost" ||
		strings.HasPrefix(low, "https://localhost:") || low == "https://localhost" ||
		strings.HasPrefix(low, "http://127.0.0.1:") || low == "http://127.0.0.1" {
		return true
	}
	if extra := strings.TrimSpace(os.Getenv("SANAD_SCAN_AGENT_ORIGINS")); extra != "" {
		for _, allowed := range strings.Split(extra, ",") {
			if low == strings.ToLower(strings.TrimRight(strings.TrimSpace(allowed), "/")) {
				return true
			}
		}
	}
	return false
}

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !isAllowedScanAgentOrigin(origin) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "Origine CORS non autorisée pour sanad-scan-agent"})
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Scan-Agent-Token")
		// Indispensable pour autoriser les origines HTTPS de confiance (ex: https://pharma.dzairdev.com) à appeler 127.0.0.1 sur Chrome/Edge
		w.Header().Set("Access-Control-Allow-Private-Network", "true")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if expectedToken := strings.TrimSpace(os.Getenv("SANAD_SCAN_AGENT_TOKEN")); expectedToken != "" && r.URL.Path != "/health" {
			if strings.TrimSpace(r.Header.Get("X-Scan-Agent-Token")) != expectedToken {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Jeton X-Scan-Agent-Token manquant ou invalide"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func listWIADevices(ctx context.Context) ([]ScanDevice, error) {
	if runtime.GOOS != "windows" {
		return []ScanDevice{}, nil
	}
	psScript := `
$ErrorActionPreference = 'Stop'
$dm = New-Object -ComObject WIA.DeviceManager
$out = @()
foreach ($d in $dm.DeviceInfos) {
    if ($d.Type -eq 1) {
        $name = ""
        try { $name = $d.Properties("Name").Value } catch { $name = $d.DeviceID }
        $out += [PSCustomObject]@{ id = [string]$d.DeviceID; name = [string]$name }
    }
}
if ($out.Count -eq 0) { "[]" } else { ConvertTo-Json -InputObject $out -Compress }
`
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("échec détection WIA: %v (%s)", err, strings.TrimSpace(string(raw)))
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "[]" {
		return []ScanDevice{}, nil
	}
	var devices []ScanDevice
	if strings.HasPrefix(trimmed, "{") {
		var single ScanDevice
		if err := json.Unmarshal([]byte(trimmed), &single); err == nil {
			devices = append(devices, single)
			return devices, nil
		}
	}
	if err := json.Unmarshal([]byte(trimmed), &devices); err != nil {
		return nil, fmt.Errorf("réponse WIA illisible: %w", err)
	}
	return devices, nil
}

func runWIAScan(ctx context.Context, req ScanRequest) ([]byte, error) {
	if runtime.GOOS != "windows" {
		return nil, fmt.Errorf("sanad-scan-agent WIA nécessite Windows")
	}
	if req.DPI <= 0 {
		req.DPI = 300
	} else if req.DPI < 75 {
		req.DPI = 75
	} else if req.DPI > 1200 {
		req.DPI = 1200
	}
	intent := 1 // 1=Color, 2=Grayscale, 4=Text/BW
	switch strings.ToLower(strings.TrimSpace(req.ColorMode)) {
	case "gray", "grayscale":
		intent = 2
	case "bw", "text":
		intent = 4
	}

	tmpDir, err := os.MkdirTemp("", "sanad_wia_*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	rawOut := filepath.Join(tmpDir, "scan.bmp")
	jpgOut := filepath.Join(tmpDir, "scan.jpg")

	// Passer DeviceID et chemins par variables d'environnement (zéro interpolation dans le script PowerShell)
	psScript := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$reqDevId = [string]$env:SANAD_WIA_DEVICE_ID
$rawOut = [string]$env:SANAD_WIA_RAW_OUT
$jpgOut = [string]$env:SANAD_WIA_JPG_OUT
$dm = New-Object -ComObject WIA.DeviceManager
$targetInfo = $null
foreach ($d in $dm.DeviceInfos) {
    if ($d.Type -eq 1) {
        if ($reqDevId -eq '' -or [string]$d.DeviceID -eq $reqDevId) {
            $targetInfo = $d
            break
        }
    }
}
if ($null -eq $targetInfo) {
    throw "Aucun scanner USB (WIA) détecté sur ce PC. Vérifiez que le scanner est allumé et branché."
}
$device = $targetInfo.Connect()
$item = $device.Items.Item(1)
try { $item.Properties("6146").Value = %d } catch {}
try { $item.Properties("6147").Value = %d } catch {}
try { $item.Properties("6148").Value = %d } catch {}
$img = $item.Transfer("{B96B3CAB-0728-11D3-9D7B-0000F81EF32E}")
$img.SaveFile($rawOut)
$bmp = [System.Drawing.Image]::FromFile($rawOut)
try {
    $bmp.Save($jpgOut, [System.Drawing.Imaging.ImageFormat]::Jpeg)
} finally {
    $bmp.Dispose()
}
`, intent, req.DPI, req.DPI)

	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	cmd.Env = append(os.Environ(),
		"SANAD_WIA_DEVICE_ID="+req.DeviceID,
		"SANAD_WIA_RAW_OUT="+rawOut,
		"SANAD_WIA_JPG_OUT="+jpgOut,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("numérisation WIA échouée : %s", strings.TrimSpace(string(out)))
	}
	return os.ReadFile(jpgOut)
}

func buildRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"agent":   "sanad-scan-agent",
			"version": agentVersion,
			"os":      runtime.GOOS,
		})
	})

	mux.HandleFunc("/devices", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		devices, err := listWIADevices(ctx)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
	})

	mux.HandleFunc("/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST requis"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		var req ScanRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Charge utile JSON invalide ou trop volumineuse"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		jpgBytes, err := runWIAScan(ctx, req)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"mime_type":   "image/jpeg",
			"size_bytes":  len(jpgBytes),
			"data_url":    "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpgBytes),
			"scanned_at":  time.Now().UTC().Format(time.RFC3339),
			"source_type": "local_agent",
		})
	})

	return withLocalCORS(mux)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9191", "Adresse d'écoute locale (strictement loopback)")
	flag.Parse()

	log.Printf("================================================================")
	log.Printf("  SANAD PHARMA — Mini-Agent Scanner USB Local (Windows WIA) v%s", agentVersion)
	log.Printf("  Écoute sécurisée sur http://%s (loopback uniquement)", *addr)
	log.Printf("  Laissez cette fenêtre ouverte pour scanner en 1 clic depuis SANAD.")
	log.Printf("================================================================")

	srv := &http.Server{
		Addr:              *addr,
		Handler:           buildRouter(),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Erreur démarrage agent scanner USB : %v", err)
	}
}

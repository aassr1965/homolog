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

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		// Indispensable pour autoriser un site HTTPS (ex: https://pharma.dzairdev.com) à appeler 127.0.0.1 sur Chrome/Edge
		w.Header().Set("Access-Control-Allow-Private-Network", "true")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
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

	devID := strings.ReplaceAll(req.DeviceID, "'", "''")
	psScript := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$dm = New-Object -ComObject WIA.DeviceManager
$targetInfo = $null
foreach ($d in $dm.DeviceInfos) {
    if ($d.Type -eq 1) {
        if ('%s' -eq '' -or [string]$d.DeviceID -eq '%s') {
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
$img.SaveFile('%s')
$bmp = [System.Drawing.Image]::FromFile('%s')
try {
    $bmp.Save('%s', [System.Drawing.Imaging.ImageFormat]::Jpeg)
} finally {
    $bmp.Dispose()
}
`, devID, devID, intent, req.DPI, req.DPI, rawOut, rawOut, jpgOut)

	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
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
		var req ScanRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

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
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Erreur démarrage agent scanner USB : %v", err)
	}
}

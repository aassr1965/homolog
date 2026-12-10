package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)

func isValidSlug(slug string) bool {
	return slugPattern.MatchString(slug)
}

func main() {
	listenAddr := strings.TrimSpace(os.Getenv("PROVISIONER_LISTEN"))
	if listenAddr == "" {
		listenAddr = "127.0.0.1:9099"
	}
	token := strings.TrimSpace(os.Getenv("PROVISIONER_TOKEN"))
	if token == "" {
		log.Fatal("[Provisioner] PROVISIONER_TOKEN obligatoire")
	}
	composeFile := strings.TrimSpace(os.Getenv("SILO_COMPOSE_FILE"))
	if composeFile == "" {
		composeFile = "/opt/homolog/deploy/docker-compose.silo.yml"
	}
	envDir := strings.TrimSpace(os.Getenv("SILO_ENV_DIR"))
	if envDir == "" {
		envDir = "/opt/homolog/silos"
	}

	mux := newProvisionerMux(token, composeFile, envDir)
	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("[Provisioner] Mini-agent Silo SANAD PHARMA actif sur %s", listenAddr)
	log.Fatal(srv.ListenAndServe())
}

type composeRunnerFunc func(args ...string) ([]byte, error)

var lifecycleComposeArgs = map[string][]string{
	"status":  {"ps"},
	"restart": {"restart"},
	"stop":    {"stop"},
	"start":   {"start"},
	"upgrade": {"up", "-d"},
	"logs":    {"logs", "--tail", "80", "--no-color"},
}

func defaultComposeRunner(args ...string) ([]byte, error) {
	return exec.Command("docker", args...).CombinedOutput()
}

func newProvisionerMux(expectedToken, composeFile, envDir string) http.Handler {
	return newProvisionerMuxWithRunner(expectedToken, composeFile, envDir, defaultComposeRunner)
}

func newProvisionerMuxWithRunner(expectedToken, composeFile, envDir string, runner composeRunnerFunc) http.Handler {
	if runner == nil {
		runner = defaultComposeRunner
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"silo-provisioner"}`))
	})

	runForSlug := func(envPath, slug string, extraArgs ...string) (string, []byte, error) {
		project := "sanad_" + slug
		args := []string{"compose", "--env-file", envPath, "-p", project, "-f", composeFile}
		args = append(args, extraArgs...)
		out, err := runner(args...)
		return project, out, err
	}

	mux.HandleFunc("/provision-silo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		if !checkBearer(r.Header.Get("Authorization"), expectedToken) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		var req struct {
			Slug       string `json:"slug"`
			EnvContent string `json:"env_content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.TrimSpace(req.Slug)
		if !isValidSlug(slug) || strings.TrimSpace(req.EnvContent) == "" {
			http.Error(w, `{"error":"invalid slug or empty env_content"}`, http.StatusBadRequest)
			return
		}

		if err := os.MkdirAll(envDir, 0750); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"mkdir envDir: %v"}`, err), http.StatusInternalServerError)
			return
		}
		envPath := filepath.Join(envDir, ".env."+slug)
		finalEnv := req.EnvContent
		if existingBytes, readErr := os.ReadFile(envPath); readErr == nil {
			finalEnv = preserveExistingEnvKeys(string(existingBytes), req.EnvContent, "POSTGRES_PASSWORD", "JWT_SECRET")
		}
		if err := os.WriteFile(envPath, []byte(finalEnv), 0600); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"write env: %v"}`, err), http.StatusInternalServerError)
			return
		}

		project, out, err := runForSlug(envPath, slug, "up", "-d")
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":  err.Error(),
				"output": string(out),
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "deployed",
			"project": project,
			"output":  string(out),
		})
	})

	mux.HandleFunc("/silo-action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		if !checkBearer(r.Header.Get("Authorization"), expectedToken) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		var req struct {
			Slug   string `json:"slug"`
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.TrimSpace(req.Slug)
		action := strings.ToLower(strings.TrimSpace(req.Action))
		composeArgs, ok := lifecycleComposeArgs[action]
		if !isValidSlug(slug) || !ok {
			http.Error(w, `{"error":"invalid slug or unsupported action"}`, http.StatusBadRequest)
			return
		}

		envPath := filepath.Join(envDir, ".env."+slug)
		if _, err := os.Stat(envPath); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"silo env not found for %s"}`, slug), http.StatusNotFound)
			return
		}

		project, out, err := runForSlug(envPath, slug, composeArgs...)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":  err.Error(),
				"output": string(out),
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "ok",
			"action":  action,
			"project": project,
			"output":  string(out),
		})
	})

	return mux
}

func preserveExistingEnvKeys(existingContent, newContent string, keys ...string) string {
	existingVals := make(map[string]string, len(keys))
	keySet := make(map[string]bool, len(keys))
	for _, k := range keys {
		keySet[k] = true
	}
	for _, line := range strings.Split(existingContent, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if k, v, ok := strings.Cut(trimmed, "="); ok && keySet[k] && strings.TrimSpace(v) != "" {
			existingVals[k] = v
		}
	}
	if len(existingVals) == 0 {
		return newContent
	}
	lines := strings.Split(newContent, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if k, _, ok := strings.Cut(trimmed, "="); ok {
			if prev, found := existingVals[k]; found {
				lines[i] = k + "=" + prev
			}
		}
	}
	return strings.Join(lines, "\n")
}

func checkBearer(authHeader, expected string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		return false
	}
	provided := strings.TrimPrefix(authHeader, prefix)
	return len(provided) == len(expected) && subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

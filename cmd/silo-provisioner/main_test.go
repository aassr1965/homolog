package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsValidSlug(t *testing.T) {
	if !isValidSlug("saidal-alger-01") {
		t.Fatal("attendu slug valide")
	}
	for _, bad := range []string{"", "a", "../etc", "UPPER", "bad slug", "semi;colon"} {
		if isValidSlug(bad) {
			t.Fatalf("slug invalide accepté: %q", bad)
		}
	}
}

func TestProvisionerAuthAndValidation(t *testing.T) {
	h := newProvisionerMux("secret-tok-123", "/tmp/compose.yml", t.TempDir())

	reqUnauth := httptest.NewRequest(http.MethodPost, "/provision-silo", bytes.NewReader([]byte(`{"slug":"saidal","env_content":"A=1"}`)))
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("attendu 401 sans token, obtenu %d", recUnauth.Code)
	}

	reqBad := httptest.NewRequest(http.MethodPost, "/provision-silo", bytes.NewReader([]byte(`{"slug":"../bad","env_content":"A=1"}`)))
	reqBad.Header.Set("Authorization", "Bearer secret-tok-123")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("attendu 400 slug invalide, obtenu %d", recBad.Code)
	}
}

func TestProvisionerLifecycleActions(t *testing.T) {
	envDir := t.TempDir()
	var captured []string
	runner := func(args ...string) ([]byte, error) {
		captured = append(captured, strings.Join(args, " "))
		return []byte("ok-mock"), nil
	}
	h := newProvisionerMuxWithRunner("secret-tok-123", "/tmp/compose.yml", envDir, runner)

	// 404 tant que le .env.<slug> n'existe pas
	reqMissing := httptest.NewRequest(http.MethodPost, "/silo-action", bytes.NewReader([]byte(`{"slug":"saidal","action":"status"}`)))
	reqMissing.Header.Set("Authorization", "Bearer secret-tok-123")
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("attendu 404 sans .env, obtenu %d", recMissing.Code)
	}

	// Provisionnement crée le .env et lance up -d
	reqProv := httptest.NewRequest(http.MethodPost, "/provision-silo", bytes.NewReader([]byte(`{"slug":"saidal","env_content":"TENANT_SLUG=saidal\n"}`)))
	reqProv.Header.Set("Authorization", "Bearer secret-tok-123")
	recProv := httptest.NewRecorder()
	h.ServeHTTP(recProv, reqProv)
	if recProv.Code != http.StatusOK {
		t.Fatalf("attendu 200 provision-silo, obtenu %d: %s", recProv.Code, recProv.Body.String())
	}
	if _, err := os.Stat(filepath.Join(envDir, ".env.saidal")); err != nil {
		t.Fatalf(".env.saidal non créé: %v", err)
	}

	// Re-provisionnement : POSTGRES_PASSWORD et JWT_SECRET existants sont préservés, SILO_CONTROL_TOKEN est mis à jour
	firstEnv := "TENANT_SLUG=saidal\nPOSTGRES_PASSWORD=orig_pg_pass\nJWT_SECRET=orig_jwt\nSILO_CONTROL_TOKEN=tok1\n"
	_ = os.WriteFile(filepath.Join(envDir, ".env.saidal"), []byte(firstEnv), 0600)
	reProvBody := `{"slug":"saidal","env_content":"TENANT_SLUG=saidal\nPOSTGRES_PASSWORD=new_pg_pass\nJWT_SECRET=new_jwt\nSILO_CONTROL_TOKEN=tok2\n"}`
	reqReProv := httptest.NewRequest(http.MethodPost, "/provision-silo", bytes.NewReader([]byte(reProvBody)))
	reqReProv.Header.Set("Authorization", "Bearer secret-tok-123")
	recReProv := httptest.NewRecorder()
	h.ServeHTTP(recReProv, reqReProv)
	if recReProv.Code != http.StatusOK {
		t.Fatalf("re-provision attendu 200, obtenu %d", recReProv.Code)
	}
	updatedBytes, _ := os.ReadFile(filepath.Join(envDir, ".env.saidal"))
	updatedStr := string(updatedBytes)
	if !strings.Contains(updatedStr, "POSTGRES_PASSWORD=orig_pg_pass") || !strings.Contains(updatedStr, "JWT_SECRET=orig_jwt") || !strings.Contains(updatedStr, "SILO_CONTROL_TOKEN=tok2") {
		t.Fatalf("clés existantes non préservées lors du redéploiement: %s", updatedStr)
	}

	// Actions de cycle de vie valides
	for _, action := range []string{"status", "restart", "stop", "start", "upgrade", "logs"} {
		req := httptest.NewRequest(http.MethodPost, "/silo-action", bytes.NewReader([]byte(`{"slug":"saidal","action":"`+action+`"}`)))
		req.Header.Set("Authorization", "Bearer secret-tok-123")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("action %s attendu 200, obtenu %d: %s", action, rec.Code, rec.Body.String())
		}
		var res map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if res["action"] != action || res["project"] != "sanad_saidal" {
			t.Fatalf("réponse inattendue pour %s: %v", action, res)
		}
	}

	// Action invalide -> 400
	reqBadAct := httptest.NewRequest(http.MethodPost, "/silo-action", bytes.NewReader([]byte(`{"slug":"saidal","action":"rm -rf"}`)))
	reqBadAct.Header.Set("Authorization", "Bearer secret-tok-123")
	recBadAct := httptest.NewRecorder()
	h.ServeHTTP(recBadAct, reqBadAct)
	if recBadAct.Code != http.StatusBadRequest {
		t.Fatalf("action invalide attendu 400, obtenu %d", recBadAct.Code)
	}

	if len(captured) != 8 {
		t.Fatalf("attendu 8 appels runner (1 provision + 1 re-provision + 6 actions), obtenu %d", len(captured))
	}
}

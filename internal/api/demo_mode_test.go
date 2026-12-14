package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"homolog/internal/config"
)

func TestDemoConfig_DevSwitcherDisabledAndExpiry(t *testing.T) {
	cfg := &config.Config{
		Environment:       "development",
		EnableDevSwitcher: true,
		GatePasscode:      "DEMO-2026",
		DemoProtectedMode: true,
		DemoProspectName:  "Laboratoire Test",
		DemoExpiresAt:     time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339),
	}

	if cfg.DevSwitcherEnabled() {
		t.Fatalf("DevSwitcherEnabled() doit toujours être false en DEMO_PROTECTED_MODE")
	}
	if !cfg.IsDemoExpired(time.Now()) {
		t.Fatalf("IsDemoExpired() doit retourner true pour une date passée")
	}

	cfg.DemoExpiresAt = time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if cfg.IsDemoExpired(time.Now()) {
		t.Fatalf("IsDemoExpired() doit retourner false pour une date future")
	}
}

func TestDemoCookie_SignAndParseAndTamperRejection(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-secret-demo-2026"}
	id := uuid.New()

	signed := SignDemoCookie(cfg, id)
	parsed, ok := ParseDemoCookie(cfg, signed)
	if !ok || parsed != id {
		t.Fatalf("ParseDemoCookie a échoué sur un cookie valide: ok=%v parsed=%v", ok, parsed)
	}

	// Altération d'un caractère -> rejet obligatoire
	tampered := signed[:len(signed)-1] + "0"
	if tampered == signed {
		tampered = signed[:len(signed)-1] + "1"
	}
	if _, ok := ParseDemoCookie(cfg, tampered); ok {
		t.Fatalf("ParseDemoCookie doit rejeter un cookie altéré")
	}
}

func TestDemoMiddleware_BlocksExportsAndAdminAndAllowsRead(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:         "test-secret-demo-2026",
		DemoProtectedMode: true,
		DemoProspectName:  "Laboratoire Prospect Alpha",
		DemoExpiresAt:     time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339),
	}
	gate := NewGateHandler(cfg)
	demo := NewDemoHandler(nil, cfg, gate)

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	wrapped := demo.Middleware(okHandler)

	blockedCases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/dossiers/123/export-zip"},
		{http.MethodGet, "/api/v1/audit-logs/export"},
		{http.MethodGet, "/api/v1/regulatory-watch/1/pdf"},
		{http.MethodGet, "/api/v1/super-admin/accounts"},
		{http.MethodGet, "/api/v1/admin/security/keys"},
		{http.MethodPost, "/api/v1/auth/dev-switch"},
		{http.MethodDelete, "/api/v1/dossiers/123"},
	}

	for _, tc := range blockedCases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s attendu 403, obtenu %d", tc.method, tc.path, rec.Code)
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["code"] != "DEMO_EXPORT_BLOCKED" {
			t.Errorf("%s %s code attendu DEMO_EXPORT_BLOCKED, obtenu %v", tc.method, tc.path, body["code"])
		}
	}

	allowedCases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/dossiers"},
		{http.MethodGet, "/api/v1/auth/demo-status"},
		{http.MethodPost, "/api/v1/auth/login"},
	}
	for _, tc := range allowedCases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s attendu 200, obtenu %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestDemoMiddleware_BlocksExpiredDemo(t *testing.T) {
	cfg := &config.Config{
		JWTSecret:         "test-secret-demo-2026",
		DemoProtectedMode: true,
		DemoProspectName:  "Laboratoire Expiré",
		DemoExpiresAt:     time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339),
	}
	gate := NewGateHandler(cfg)
	demo := NewDemoHandler(nil, cfg, gate)

	wrapped := demo.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dossiers", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("attendu 403 sur démo expirée, obtenu %d", rec.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["code"] != "DEMO_EXPIRED" {
		t.Fatalf("code attendu DEMO_EXPIRED, obtenu %v", body["code"])
	}
}

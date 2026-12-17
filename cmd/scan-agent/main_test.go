package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestScanAgentHealthAndPrivateNetworkCORS(t *testing.T) {
	handler := buildRouter()

	// Pré-vol OPTIONS depuis https://pharma.dzairdev.com
	req := httptest.NewRequest(http.MethodOptions, "/health", nil)
	req.Header.Set("Origin", "https://pharma.dzairdev.com")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS /health = %d, want 204", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Private-Network"); got != "true" {
		t.Fatalf("Access-Control-Allow-Private-Network = %q, want true", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://pharma.dzairdev.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want https://pharma.dzairdev.com", got)
	}

	// GET /health
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", w.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["status"] != "ok" || resp["agent"] != "sanad-scan-agent" {
		t.Fatalf("unexpected /health payload: %+v", resp)
	}
}

func TestScanAgentRejectsGETOnScan(t *testing.T) {
	handler := buildRouter()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/scan", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /scan = %d, want 405", w.Code)
	}
}

func TestScanAgentRejectsUntrustedOriginAndEnforcesToken(t *testing.T) {
	handler := buildRouter()

	reqEvil := httptest.NewRequest(http.MethodPost, "/scan", nil)
	reqEvil.Header.Set("Origin", "https://evil.example")
	wEvil := httptest.NewRecorder()
	handler.ServeHTTP(wEvil, reqEvil)
	if wEvil.Code != http.StatusForbidden {
		t.Fatalf("Origin non autorisée = %d, want 403", wEvil.Code)
	}

	t.Setenv("SANAD_SCAN_AGENT_TOKEN", "secret-pairing-token-123")
	reqNoTok := httptest.NewRequest(http.MethodGet, "/devices", nil)
	wNoTok := httptest.NewRecorder()
	handler.ServeHTTP(wNoTok, reqNoTok)
	if wNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("Requête sans jeton X-Scan-Agent-Token = %d, want 401", wNoTok.Code)
	}
}

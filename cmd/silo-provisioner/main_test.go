package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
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

package api

import (
	"net/http/httptest"
	"testing"
)

func TestP0_GetClientIP_IgnoresClientPublicIPAndUntrustedXFF(t *testing.T) {
	// 1. Connexion directe non-locale : X-Forwarded-For et X-Client-Public-IP doivent être ignorés (SEC-03)
	reqDirect := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	reqDirect.RemoteAddr = "198.51.100.42:54321"
	reqDirect.Header.Set("X-Forwarded-For", "10.0.0.99")
	reqDirect.Header.Set("X-Real-IP", "10.0.0.88")
	reqDirect.Header.Set("X-Client-Public-IP", "10.0.0.77")
	if got := getClientIP(reqDirect); got != "198.51.100.42" {
		t.Fatalf("SEC-03 : getClientIP sur connexion directe attendu 198.51.100.42, reçu %q", got)
	}

	// 2. Derrière proxy local : X-Client-Public-IP doit être ignoré au profit de X-Real-IP (SEC-03)
	reqProxy := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	reqProxy.RemoteAddr = "127.0.0.1:44321"
	reqProxy.Header.Set("X-Client-Public-IP", "1.2.3.4")
	reqProxy.Header.Set("X-Real-IP", "203.0.113.10")
	if got := getClientIP(reqProxy); got != "203.0.113.10" {
		t.Fatalf("SEC-03 : getClientIP derrière proxy local attendu 203.0.113.10 (X-Client-Public-IP ignoré), reçu %q", got)
	}
}

func TestP0_CanManageTargetUserRole_ProtectsPrivilegedAccounts(t *testing.T) {
	cases := []struct {
		actor   string
		target  string
		allowed bool
	}{
		{"admin_laboratoire", "directeur_technique", false},
		{"admin_laboratoire", "admin_systeme_local", false},
		{"admin_laboratoire", "super_admin_editeur", false},
		{"admin_laboratoire", "charge_ar", true},
		{"admin_systeme_local", "super_admin_editeur", false},
		{"admin_systeme_local", "admin_systeme_local", true},
		{"super_admin_editeur", "directeur_technique", true},
		{"super_admin_editeur", "super_admin_editeur", true},
	}
	for _, tc := range cases {
		ok, msg := canManageTargetUserRole(tc.actor, tc.target)
		if ok != tc.allowed {
			t.Errorf("SEC-04 canManageTargetUserRole(%q, %q) = %v (%q), attendu %v", tc.actor, tc.target, ok, msg, tc.allowed)
		}
	}
}

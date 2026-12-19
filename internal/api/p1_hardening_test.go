package api

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"homolog/internal/domain"
)

func TestP1_CSRFOriginGuard(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := CSRFOriginGuard(next)

	t.Run("GET is always allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "https://pharma.dz/api/v1/health", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on GET, got %d", rr.Code)
		}
	})

	t.Run("POST with Sec-Fetch-Site cross-site is blocked", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://pharma.dz/api/v1/dossiers", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on cross-site POST, got %d", rr.Code)
		}
	})

	t.Run("POST with mismatched Origin is blocked", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://pharma.dz/api/v1/dossiers", nil)
		req.Host = "pharma.dz"
		req.Header.Set("Origin", "https://evil.example.com")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on mismatched Origin, got %d", rr.Code)
		}
	})

	t.Run("POST with matching Origin is allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://pharma.dz/api/v1/dossiers", nil)
		req.Host = "pharma.dz"
		req.Header.Set("Origin", "https://pharma.dz")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on same-origin POST, got %d", rr.Code)
		}
	})

	t.Run("POST without Origin header (API/CLI client) is allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://pharma.dz/api/v1/dossiers", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on POST without Origin, got %d", rr.Code)
		}
	})

	t.Run("POST from configured CORS origin is allowed even cross-site", func(t *testing.T) {
		corsGuard := NewCSRFOriginGuard([]string{"https://pharma.dzairdev.com", "http://localhost:*"})(next)

		req := httptest.NewRequest(http.MethodPost, "https://homolog.dz/api/v1/dossiers", nil)
		req.Host = "homolog.dz"
		req.Header.Set("Origin", "https://pharma.dzairdev.com")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rr := httptest.NewRecorder()
		corsGuard.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for allowlisted CORS origin, got %d", rr.Code)
		}

		reqLocal := httptest.NewRequest(http.MethodPost, "https://homolog.dz/api/v1/dossiers", nil)
		reqLocal.Host = "homolog.dz"
		reqLocal.Header.Set("Origin", "http://localhost:8080")
		reqLocal.Header.Set("Sec-Fetch-Site", "cross-site")
		rrLocal := httptest.NewRecorder()
		corsGuard.ServeHTTP(rrLocal, reqLocal)
		if rrLocal.Code != http.StatusOK {
			t.Fatalf("expected 200 for allowlisted localhost:* origin, got %d", rrLocal.Code)
		}

		reqEvil := httptest.NewRequest(http.MethodPost, "https://homolog.dz/api/v1/dossiers", nil)
		reqEvil.Host = "homolog.dz"
		reqEvil.Header.Set("Origin", "https://evil.example.com")
		reqEvil.Header.Set("Sec-Fetch-Site", "cross-site")
		rrEvil := httptest.NewRecorder()
		corsGuard.ServeHTTP(rrEvil, reqEvil)
		if rrEvil.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for untrusted cross-site origin, got %d", rrEvil.Code)
		}
	})
}

func TestP1_IPRateLimiter(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := NewIPRateLimiter(3)(next)

	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "192.0.2.42:12345"
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.42:12346"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("request 4: expected 429, got %d", rr.Code)
	}
	if rr.Header().Get("Retry-After") != "60" {
		t.Fatalf("expected Retry-After=60, got %q", rr.Header().Get("Retry-After"))
	}

	// Une autre IP reste autorisée
	reqOther := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqOther.RemoteAddr = "198.51.100.7:54321"
	rrOther := httptest.NewRecorder()
	handler.ServeHTTP(rrOther, reqOther)
	if rrOther.Code != http.StatusOK {
		t.Fatalf("other IP: expected 200, got %d", rrOther.Code)
	}
}

func TestP1_RegPackageAdmin_SaaSAndProdGuard(t *testing.T) {
	t.Run("SaaS mode restricts reg-package admin to platform roles", func(t *testing.T) {
		t.Setenv("DEPLOYMENT_MODE", "saas")
		if isRegPackageAdmin(string(domain.RoleDirecteurTechnique)) {
			t.Fatal("directeur_technique must not be reg-package admin in SaaS mode")
		}
		if isRegPackageAdmin(string(domain.RoleAdminLaboratoire)) {
			t.Fatal("admin_laboratoire must not be reg-package admin in SaaS mode")
		}
		if !isRegPackageAdmin(string(domain.RoleSuperAdminEditeur)) {
			t.Fatal("super_admin_editeur must be allowed in SaaS mode")
		}
		if !isRegPackageAdmin(string(domain.RoleAdminSystemeLocal)) {
			t.Fatal("admin_systeme_local must be allowed in SaaS mode")
		}
	})

	t.Run("Production mode refuses JWT_SECRET fallback Ed25519 key", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("SANAD_PKG_SIGNING_SEED_HEX", "")
		t.Setenv("SANAD_PKG_PUBLIC_KEY_HEX", "")
		h := NewRegPackageHandler(nil, nil, "some-jwt-secret")
		if len(h.trustedPub) != 0 || len(h.signingPriv) != 0 {
			t.Fatal("expected no fallback Ed25519 keys in production when explicit env vars are unset")
		}
	})
}

func TestP1_CSVFormulaSanitizationFormat(t *testing.T) {
	// Vérifie que encoding/csv avec séparateur ';' et neutralisation des préfixes dangereux produit un CSV sûr
	sanitizeCSV := func(val string) string {
		s := strings.TrimSpace(val)
		if s == "" {
			return s
		}
		switch s[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + s
		default:
			return s
		}
	}

	var sb strings.Builder
	cw := csv.NewWriter(&sb)
	cw.Comma = ';'
	_ = cw.Write([]string{sanitizeCSV("=CMD|' /C calc'!A0"), sanitizeCSV("+SUM(A1:A2)"), sanitizeCSV("Normal;Name")})
	cw.Flush()

	out := sb.String()
	if !strings.Contains(out, "'=CMD") {
		t.Fatalf("expected neutralized formula '=CMD, got %q", out)
	}
	if !strings.Contains(out, "'+SUM") {
		t.Fatalf("expected neutralized formula '+SUM, got %q", out)
	}
	if !strings.Contains(out, `"Normal;Name"`) {
		t.Fatalf("expected quoted semicolon field, got %q", out)
	}
}

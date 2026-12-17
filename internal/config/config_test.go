package config

import (
	"os"
	"testing"
)

func TestConfig_ProductionGuards(t *testing.T) {
	// Test case 1: Default in development
	os.Clearenv()
	cfg := Load()
	if cfg.IsProduction() {
		t.Errorf("Expected IsProduction() to be false by default, got true")
	}
	if !cfg.DevSwitcherEnabled() {
		t.Errorf("Expected DevSwitcherEnabled() to be true in dev by default, got false")
	}
	if cfg.CookieSecure {
		t.Errorf("Expected CookieSecure to be false in dev by default, got true")
	}

	// Test case 2: Production environment explicitly sets guards
	os.Setenv("APP_ENV", "production")
	os.Setenv("ENABLE_DEV_SWITCHER", "true") // Attempt to bypass in prod
	cfgProd := Load()
	if !cfgProd.IsProduction() {
		t.Errorf("Expected IsProduction() to be true")
	}
	if cfgProd.DevSwitcherEnabled() {
		t.Errorf("Expected DevSwitcherEnabled() to be strictly false in production even if ENABLE_DEV_SWITCHER=true")
	}
	if !cfgProd.CookieSecure {
		t.Errorf("Expected CookieSecure to be true in production by default")
	}

	// Test case 3: Development with COOKIE_SECURE override
	os.Setenv("APP_ENV", "development")
	os.Setenv("COOKIE_SECURE", "true")
	cfgDevSecure := Load()
	if !cfgDevSecure.CookieSecure {
		t.Errorf("Expected CookieSecure to be true when forced by env")
	}

	// Test case 4: Explicitly disabled in staging/dev
	os.Setenv("APP_ENV", "staging")
	os.Setenv("ENABLE_DEV_SWITCHER", "false")
	cfgStaging := Load()
	if cfgStaging.DevSwitcherEnabled() {
		t.Errorf("Expected DevSwitcherEnabled() to be false when set to false")
	}

	// Test case 5 (SEC-08): Production with GATE_PASSCODE must NEVER enable DevSwitcher
	os.Clearenv()
	os.Setenv("APP_ENV", "production")
	os.Setenv("GATE_PASSCODE", "PreviewSecret2026!")
	os.Setenv("ENABLE_DEV_SWITCHER", "true")
	cfgProdGate := Load()
	if cfgProdGate.DevSwitcherEnabled() {
		t.Errorf("Expected DevSwitcherEnabled() to be strictly false in production even when GATE_PASSCODE is set")
	}

	// Cleanup
	os.Clearenv()
}

func TestConfig_PortalEnabled(t *testing.T) {
	defer os.Clearenv()

	// 1. Development + on-premise => portal enabled by default
	os.Clearenv()
	os.Setenv("APP_ENV", "development")
	os.Setenv("DEPLOYMENT_MODE", "on-premise")
	if cfg := Load(); !cfg.PortalEnabled() {
		t.Errorf("Expected PortalEnabled() to be true in development on-premise")
	}

	// 2. Production + on-premise => portal disabled by default (redirects "/" to "/app")
	os.Clearenv()
	os.Setenv("APP_ENV", "production")
	os.Setenv("DEPLOYMENT_MODE", "on-premise")
	if cfg := Load(); cfg.PortalEnabled() {
		t.Errorf("Expected PortalEnabled() to be false in production on-premise")
	}

	// 3. Production + saas => portal enabled by default
	os.Clearenv()
	os.Setenv("APP_ENV", "production")
	os.Setenv("DEPLOYMENT_MODE", "saas")
	if cfg := Load(); !cfg.PortalEnabled() {
		t.Errorf("Expected PortalEnabled() to be true in production saas")
	}

	// 4. Production + on-premise + ENABLE_PORTAL=true => explicitly enabled
	os.Clearenv()
	os.Setenv("APP_ENV", "production")
	os.Setenv("DEPLOYMENT_MODE", "on-premise")
	os.Setenv("ENABLE_PORTAL", "true")
	if cfg := Load(); !cfg.PortalEnabled() {
		t.Errorf("Expected PortalEnabled() to be true when ENABLE_PORTAL=true")
	}

	// 5. Production + saas + ENABLE_PORTAL=false => explicitly disabled
	os.Clearenv()
	os.Setenv("APP_ENV", "production")
	os.Setenv("DEPLOYMENT_MODE", "saas")
	os.Setenv("ENABLE_PORTAL", "false")
	if cfg := Load(); cfg.PortalEnabled() {
		t.Errorf("Expected PortalEnabled() to be false when ENABLE_PORTAL=false")
	}
}

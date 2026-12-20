package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// DeploymentMode represents whether the platform runs On-Premise or in Cloud SaaS mode
type DeploymentMode string

const (
	ModeOnPremise DeploymentMode = "on-premise"
	ModeSaaS      DeploymentMode = "saas"
)

// Config holds all configuration values for the Homolog platform
type Config struct {
	Environment          string // "development", "staging", "production"
	EnableDevSwitcher    bool   // Guard for development role switcher (disabled in production)
	EnablePitchDeck      bool   // Guard for commercial pitch deck presentation (disabled in production)
	EnableStockModule    bool   // Option commerciale Sanad WMS/ERP Pharmaceutique GxP (ENABLE_STOCK_MODULE=true)
	EnablePortal         *bool  // Optional explicit override for public showcase portal at "/" (ENABLE_PORTAL=true|false)
	CookieSecure         bool   // Enforce Secure attribute on session cookies
	DeploymentMode       DeploymentMode
	Port                 int
	DatabaseURL          string
	StoragePath          string
	StorageType          string // "local" or "s3"
	JWTSecret            string
	SessionExpiryMinutes int
	IdleTimeoutMinutes   int
	MaxUploadSizeBytes   int64

	// SMTP configuration for regulatory alert emails
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// Tenant specific for on-premise
	OnPremOrgSlug string
	OnPremOrgName string

	// GatePasscode defines an optional confidential passkey protecting entry to the app
	GatePasscode string

	// Jalon 2.15 : Mode Démo Prospect Sécurisée (DEMO_PROTECTED_MODE)
	DemoProtectedMode bool
	DemoProspectName  string
	DemoExpiresAt     string
}

// Load reads configuration from environment variables with safe enterprise defaults
func Load() *Config {
	loadDotEnv(".env")

	env := getEnv("APP_ENV", getEnv("ENVIRONMENT", "development"))
	isProd := strings.ToLower(env) == "production" || strings.ToLower(env) == "prod"

	// Dev Switcher is strictly forbidden in production; in non-prod it is true by default unless ENABLE_DEV_SWITCHER=false
	devSwitcherDefault := "true"
	if isProd {
		devSwitcherDefault = "false"
	}
	enableDevSwitch := getEnv("ENABLE_DEV_SWITCHER", devSwitcherDefault) == "true" && !isProd

	// Pitch Deck commercial strictement interdit en production; en non-prod activé par défaut sauf si ENABLE_PITCH_DECK=false
	pitchDefault := "true"
	if isProd {
		pitchDefault = "false"
	}
	enablePitch := getEnv("ENABLE_PITCH_DECK", pitchDefault) == "true" && !isProd

	var enablePortal *bool
	if rawPortal := strings.ToLower(strings.TrimSpace(os.Getenv("ENABLE_PORTAL"))); rawPortal == "true" || rawPortal == "false" {
		v := rawPortal == "true"
		enablePortal = &v
	}

	// Cookie Secure is true by default in production; can also be forced via COOKIE_SECURE=true
	cookieSecureDefault := "false"
	if isProd {
		cookieSecureDefault = "true"
	}
	cookieSecure := getEnv("COOKIE_SECURE", cookieSecureDefault) == "true"

	mode := DeploymentMode(getEnv("DEPLOYMENT_MODE", string(ModeOnPremise)))
	if mode != ModeSaaS {
		mode = ModeOnPremise
	}

	port, _ := strconv.Atoi(getEnv("PORT", "8090"))
	sessionExpiry, _ := strconv.Atoi(getEnv("SESSION_EXPIRY_MINUTES", "480"))   // 8 hours
	idleTimeout, _ := strconv.Atoi(getEnv("IDLE_TIMEOUT_MINUTES", "15"))        // 15 min BPF compliance
	maxUploadMB, _ := strconv.ParseInt(getEnv("MAX_UPLOAD_MB", "1024"), 10, 64) // 1 GB max per file

	smtpPort, _ := strconv.Atoi(getEnv("SMTP_PORT", "587"))

	return &Config{
		Environment:          env,
		EnableDevSwitcher:    enableDevSwitch,
		EnablePitchDeck:      enablePitch,
		EnableStockModule:    strings.EqualFold(getEnv("ENABLE_STOCK_MODULE", "false"), "true"),
		EnablePortal:         enablePortal,
		CookieSecure:         cookieSecure,
		DeploymentMode:       mode,
		Port:                 port,
		DatabaseURL:          getEnv("DATABASE_URL", "postgres://homolog:homolog_secret_2026@localhost:5434/homolog?sslmode=disable"),
		StoragePath:          getEnv("STORAGE_PATH", "./data/storage"),
		StorageType:          getEnv("STORAGE_TYPE", "local"),
		JWTSecret:            getEnv("JWT_SECRET", "homolog-default-secret-change-in-production-dz-pharma-2026"),
		SessionExpiryMinutes: sessionExpiry,
		IdleTimeoutMinutes:   idleTimeout,
		MaxUploadSizeBytes:   maxUploadMB * 1024 * 1024,

		SMTPHost:     getEnv("SMTP_HOST", "localhost"),
		SMTPPort:     smtpPort,
		SMTPUsername: getEnv("SMTP_USERNAME", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", "notifications@homolog.dz"),

		OnPremOrgSlug: getEnv("ONPREM_ORG_SLUG", "laboratoire-principal"),
		OnPremOrgName: getEnv("ONPREM_ORG_NAME", "Laboratoire Pharmaceutique National"),

		GatePasscode: getEnv("GATE_PASSCODE", ""),

		DemoProtectedMode: strings.EqualFold(strings.TrimSpace(getEnv("DEMO_PROTECTED_MODE", "false")), "true"),
		DemoProspectName:  strings.TrimSpace(getEnv("DEMO_PROSPECT_NAME", "Prospect SANAD PHARMA")),
		DemoExpiresAt:     strings.TrimSpace(getEnv("DEMO_EXPIRES_AT", "")),
	}
}

// IsDemoExpired retourne true si DEMO_EXPIRES_AT est renseigné et dépassé.
func (c *Config) IsDemoExpired(now time.Time) bool {
	if c == nil || strings.TrimSpace(c.DemoExpiresAt) == "" {
		return false
	}
	raw := strings.TrimSpace(c.DemoExpiresAt)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			if layout == "2006-01-02" {
				t = t.Add(24*time.Hour - time.Second)
			}
			return now.After(t)
		}
	}
	return false
}

// GateEnabled returns true if a confidential gate passcode is configured
func (c *Config) GateEnabled() bool {
	if c == nil {
		return false
	}
	return strings.TrimSpace(c.GatePasscode) != ""
}

// IsProduction returns true if the environment is configured as production
func (c *Config) IsProduction() bool {
	if c == nil {
		return false
	}
	env := strings.ToLower(strings.TrimSpace(c.Environment))
	return env == "production" || env == "prod"
}

// PortalEnabled returns true if the public showcase portal at "/" should be served.
// Explicit ENABLE_PORTAL=true|false overrides the default rule; otherwise it is disabled only in production + on-premise.
func (c *Config) PortalEnabled() bool {
	if c == nil {
		return true
	}
	if c.EnablePortal != nil {
		return *c.EnablePortal
	}
	if c.IsProduction() && c.DeploymentMode == ModeOnPremise {
		return false
	}
	return true
}

// DevSwitcherEnabled returns true only in non-production environments when explicitly enabled.
// In production, in DEMO_PROTECTED_MODE, or when ENABLE_DEV_SWITCHER=false, it is ALWAYS disabled.
func (c *Config) DevSwitcherEnabled() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("DEMO_PROTECTED_MODE")), "true") {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_DEV_SWITCHER")), "false") {
		return false
	}
	if c == nil {
		appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
		if appEnv == "production" || appEnv == "prod" {
			return false
		}
		return true
	}
	if c.DemoProtectedMode || c.IsProduction() {
		return false
	}
	return c.EnableDevSwitcher
}

// PitchDeckEnabled returns true only in non-production environments when pitch deck is enabled, or in protected preview mode (GateEnabled)
func (c *Config) PitchDeckEnabled() bool {
	if c == nil {
		if os.Getenv("GATE_PASSCODE") != "" && os.Getenv("ENABLE_PITCH_DECK") != "false" {
			return true
		}
		appEnv := strings.ToLower(os.Getenv("APP_ENV"))
		if appEnv == "production" || appEnv == "prod" {
			return false
		}
		if os.Getenv("ENABLE_PITCH_DECK") == "false" {
			return false
		}
		return true
	}
	if os.Getenv("ENABLE_PITCH_DECK") == "false" {
		return false
	}
	if c.GateEnabled() {
		return true
	}
	return !c.IsProduction() && c.EnablePitchDeck
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func loadDotEnv(filepath string) {
	file, err := os.Open(filepath)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			v = strings.Trim(v, `"'`)
			if os.Getenv(k) == "" {
				os.Setenv(k, v)
			}
		}
	}
}

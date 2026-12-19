package notification

import "testing"

func TestSanitizeSMTPHeader(t *testing.T) {
	got := sanitizeSMTPHeader("  Test\r\nBcc: evil@attacker.com  ")
	if got != "TestBcc: evil@attacker.com" {
		t.Errorf("sanitizeSMTPHeader inattendu: %q", got)
	}
}

func TestResolveSMTPAuthEnv(t *testing.T) {
	t.Setenv("SMTP_USERNAME", "u_canonical")
	t.Setenv("SMTP_PASSWORD", "p_canonical")
	t.Setenv("SMTP_USER", "u_legacy")
	t.Setenv("SMTP_PASS", "p_legacy")
	u, p := resolveSMTPAuthEnv()
	if u != "u_canonical" || p != "p_canonical" {
		t.Errorf("priorité SMTP_USERNAME/SMTP_PASSWORD attendue, reçu %q / %q", u, p)
	}

	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	u, p = resolveSMTPAuthEnv()
	if u != "u_legacy" || p != "p_legacy" {
		t.Errorf("repli SMTP_USER/SMTP_PASS attendu, reçu %q / %q", u, p)
	}
}

func TestSendOptionalEmailUnconfiguredAndValidation(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_FROM", "")
	sent, err := SendOptionalEmail("dest@labo.dz", "Objet", "Corps")
	if sent || err != nil {
		t.Fatalf("attendu (false, nil) si SMTP non configuré, reçu (%v, %v)", sent, err)
	}

	t.Setenv("SMTP_HOST", "smtp.example.invalid")
	t.Setenv("SMTP_FROM", "not-an-email")
	if _, err := SendOptionalEmail("dest@labo.dz", "Objet", "Corps"); err == nil {
		t.Errorf("attendu erreur pour SMTP_FROM invalide")
	}
}

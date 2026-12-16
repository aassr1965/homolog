package kbgen

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"homolog/internal/domain"
)

const (
	testRoot      = "../../.."
	generatedPath = "../generated/app_knowledge.json"
)

func mustGenerate(t *testing.T) []Entry {
	t.Helper()
	entries, err := Generate(testRoot)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return entries
}

func entryByKey(entries []Entry, key string) *Entry {
	for i := range entries {
		if entries[i].Key == key {
			return &entries[i]
		}
	}
	return nil
}

func TestGenerateIsDeterministic(t *testing.T) {
	a, err := Marshal(mustGenerate(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(mustGenerate(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("la génération doit être strictement déterministe")
	}
}

// Garde-fou : la base embarquée doit refléter web/index.html, internal/domain et le protocole OQ/PQ.
func TestEmbeddedKnowledgeIsUpToDate(t *testing.T) {
	want, err := Marshal(mustGenerate(t))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(generatedPath)
	if err != nil {
		t.Fatalf("lecture %s : %v", generatedPath, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("app_knowledge.json est obsolète : exécuter « go generate ./internal/assistant/... »")
	}
}

func TestGatingRulesAllExtracted(t *testing.T) {
	entries := mustGenerate(t)
	for _, r := range domain.StandardCTDGatingRules {
		e := entryByKey(entries, "app:rule:gating:"+strings.ToLower(r.RuleID))
		if e == nil {
			t.Fatalf("règle %s absente de la base", r.RuleID)
		}
		if !strings.Contains(e.Content, r.DescriptionFR) || !strings.Contains(e.LegalReference, r.LegalRef) {
			t.Fatalf("règle %s : description ou référence légale altérée", r.RuleID)
		}
		if e.VisibilityScope != ScopeAll || e.DomainModule != "ctd" {
			t.Fatalf("règle %s : visibilité/module inattendus (%s/%s)", r.RuleID, e.VisibilityScope, e.DomainModule)
		}
	}
}

func TestUIModulesAndPermissionsAreConsistent(t *testing.T) {
	raw, err := os.ReadFile(testRoot + "/web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	mods := ParseUIModules(string(raw))
	got := map[string]UIModule{}
	for _, m := range mods {
		got[m.Domain] = m
		for _, p := range m.Perms {
			if _, ok := PermissionLabels[domain.Permission(p)]; !ok {
				t.Errorf("module %s : permission %q inconnue du domaine (libellé manquant)", m.Domain, p)
			}
		}
	}
	for _, d := range []string{"ref", "corporate", "ctd", "deficiencies", "variations", "dm", "pv", "ged", "admin", "sys", "super-admin"} {
		if _, ok := got[d]; !ok {
			t.Errorf("module UI %q non détecté dans web/index.html", d)
		}
	}
	if m := got["ctd"]; len(m.Perms) != 1 || m.Perms[0] != string(domain.PermDossierView) {
		t.Errorf("module ctd : permissions inattendues %v", m.Perms)
	}
	if m := got["admin"]; !m.AnyPerms || len(m.Perms) != 2 {
		t.Errorf("module admin : doit exiger l'une de 2 permissions, obtenu %v (any=%v)", m.Perms, m.AnyPerms)
	}
}

func TestPrivilegedContentIsRestricted(t *testing.T) {
	entries := mustGenerate(t)
	cases := map[string]string{
		"app:ui:sys":           ScopeSysAdmin,
		"app:ui:super-admin":   ScopeSuperAdmin,
		"app:rule:roles_sys":   ScopeSysAdmin,
		"app:oq:oq-saas-01":    ScopeSuperAdmin,
		"app:oq:oq-silo-01":    ScopeSuperAdmin,
		"app:oq:oq-sec-enc-01": ScopeSysAdmin,
	}
	for key, want := range cases {
		e := entryByKey(entries, key)
		if e == nil {
			t.Fatalf("fiche %s absente", key)
		}
		if e.VisibilityScope != want {
			t.Errorf("%s : visibilité %q, attendu %q", key, e.VisibilityScope, want)
		}
	}
	// Aucune fiche restreinte ne doit fuiter dans le glossaire public des rôles.
	pub := entryByKey(entries, "app:rule:roles")
	if pub == nil || strings.Contains(pub.Content, string(domain.RoleSuperAdminEditeur)) || strings.Contains(pub.Content, string(domain.RoleAdminSystemeLocal)) {
		t.Fatal("le glossaire public des rôles ne doit pas décrire les rôles Super-Admin / Admin Système")
	}
}

func TestProceduresAreSanitized(t *testing.T) {
	entries := mustGenerate(t)
	n := 0
	for _, e := range entries {
		if e.SourceType != SourceProcedureOQ {
			continue
		}
		n++
		for _, bad := range []string{"Admin123", "Homolog2006", "@pharma.dz", "localhost", "/api/", "SCR-", "[ ] PASS", "[ ] FAIL"} {
			if strings.Contains(e.Content, bad) {
				t.Errorf("%s contient %q", e.Key, bad)
			}
		}
	}
	if n < 20 {
		t.Fatalf("trop peu de procédures extraites : %d", n)
	}
}

func TestCleanProcTextRedactions(t *testing.T) {
	in := "Se connecter avec `pdt@pharma.dz` / Admin123! sur http://localhost:8090 puis `POST /api/v1/x` depuis 192.168.1.45<br>fin"
	out := cleanProcText(in)
	for _, bad := range []string{"@pharma.dz", "Admin123", "localhost", "/api/", "192.168"} {
		if strings.Contains(out, bad) {
			t.Fatalf("redaction incomplète (%q) : %s", bad, out)
		}
	}
}

func TestCheckLeaksDetectsSensitiveContent(t *testing.T) {
	for _, bad := range []string{
		"mot de passe Admin123!",
		"écrire à admin@exemple.dz",
		"voir http://localhost:8090",
		"GET /api/v1/super-admin/orgs",
		"SELECT id FROM users",
		"func main() {",
		"<script>alert(1)</script>",
	} {
		if err := CheckLeaks([]Entry{{Key: "x", Content: bad}}); err == nil {
			t.Errorf("fuite non détectée : %q", bad)
		}
	}
	if err := CheckLeaks([]Entry{{Key: "ok", Content: "Cliquer sur « Dossiers CTD » puis sur le bouton Soumettre."}}); err != nil {
		t.Errorf("faux positif : %v", err)
	}
}

package assistant

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"homolog/internal/assistant/kbgen"
	"homolog/internal/database"
)

func TestAppKnowledgeEmbeddedLoads(t *testing.T) {
	entries, err := AppKnowledgeEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 40 {
		t.Fatalf("base fonctionnelle trop petite : %d fiches", len(entries))
	}
	for _, e := range entries {
		if e.Key == "" || e.Title == "" || strings.TrimSpace(e.Content) == "" {
			t.Fatalf("fiche invalide : %+v", e.Key)
		}
		if e.RequiredPermissions == nil {
			t.Fatalf("%s : required_permissions ne doit jamais être nil", e.Key)
		}
	}
}

func TestCallerVisibleScopes(t *testing.T) {
	cases := []struct {
		role string
		want []string
	}{
		{"consultant_externe", []string{"all"}},
		{"directeur_technique", []string{"all"}},
		{"admin_laboratoire", []string{"all", "lab_admin"}},
		{"admin_systeme_local", []string{"all", "lab_admin", "sys_admin"}},
		{"super_admin_editeur", []string{"all", "lab_admin", "sys_admin", "super_admin"}},
	}
	for _, c := range cases {
		got := (&CallerContext{Role: c.role}).VisibleScopes()
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s : %v, attendu %v", c.role, got, c.want)
		}
	}
	// Sans contexte (session absente) : niveau le plus restrictif.
	var nilCaller *CallerContext
	if got := nilCaller.VisibleScopes(); len(got) != 1 || got[0] != "all" {
		t.Errorf("appelant nil : %v", got)
	}
	if nilCaller.IsSuperAdmin() || len(nilCaller.PermissionList()) != 0 {
		t.Error("un appelant nil ne doit disposer d'aucun privilège")
	}
}

// Un rôle non privilégié ne doit jamais accéder à une fiche restreinte, quelle que soit la requête.
func TestRowAllowedRBACOnEmbeddedKnowledge(t *testing.T) {
	entries, err := AppKnowledgeEntries()
	if err != nil {
		t.Fatal(err)
	}
	consultant := &CallerContext{Role: "consultant_externe", Permissions: []string{"DOC_READ"}}
	super := &CallerContext{Role: "super_admin_editeur"}
	restricted := 0
	for _, e := range entries {
		if e.VisibilityScope != kbgen.ScopeAll {
			restricted++
			if RowAllowed(e.VisibilityScope, e.RequiredPermissions, consultant) {
				t.Errorf("%s (%s) accessible à un consultant externe", e.Key, e.VisibilityScope)
			}
		}
		if !RowAllowed(e.VisibilityScope, e.RequiredPermissions, super) {
			t.Errorf("%s inaccessible au Super-Admin", e.Key)
		}
	}
	if restricted == 0 {
		t.Fatal("aucune fiche restreinte : cloisonnement non testé")
	}
	// Permissions requises : DOSSIER_VIEW absent -> module CTD masqué.
	if RowAllowed("all", []string{"DOSSIER_VIEW"}, consultant) {
		t.Error("module CTD visible sans DOSSIER_VIEW")
	}
	if !RowAllowed("all", []string{"USER_MANAGE", "DOC_APPROVE_PDT"}, &CallerContext{Role: "directeur_technique", Permissions: []string{"DOC_APPROVE_PDT"}}) {
		t.Error("module admin doit être visible avec l'une des permissions requises")
	}
	if RowAllowed("all", []string{"DOSSIER_VIEW"}, nil) {
		t.Error("appelant nil : fiche avec permission requise visible")
	}
}

func TestNormalizeViewWhitelist(t *testing.T) {
	for _, ok := range []string{"ctd", " DM ", "super-admin", "pv"} {
		if NormalizeView(ok) == "" {
			t.Errorf("vue valide rejetée : %q", ok)
		}
	}
	for _, bad := range []string{"", "../etc/passwd", "ctd'; DROP TABLE x;--", "unknown", "ctd ctd"} {
		if NormalizeView(bad) != "" {
			t.Errorf("vue invalide acceptée : %q", bad)
		}
	}
	if ViewLabel("ctd") == "" || ViewLabel("nope") != "" {
		t.Error("ViewLabel incohérent")
	}
}

func TestRbacClauseUsesBoundParameters(t *testing.T) {
	c := rbacClause(5, 6, 7)
	for _, want := range []string{"$5::text[]", "$6::text[]", "$7::bool", "visibility_scope", "required_permissions"} {
		if !strings.Contains(c, want) {
			t.Errorf("clause RBAC sans %q : %s", want, c)
		}
	}
}

func TestUsageSemanticExpansion(t *testing.T) {
	got := strings.Join(ExpandNaturalLanguageKeywords(FoldAccents("Pourquoi le bouton est grisé ?")), " ")
	if !strings.Contains(got, "permission") || !strings.Contains(got, "verrou") {
		t.Errorf("expansion « usage » absente : %s", got)
	}
}

func openIntegrationDB(t *testing.T) *database.DB {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://homolog:homolog_secret_2026@127.0.0.1:5434/homolog?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Skipf("PostgreSQL non disponible (%v), test d'intégration ignoré", err)
	}
	return db
}

// Intégration : indexation idempotente + cloisonnement RBAC réel côté SQL + boost par écran actif.
func TestAssistantRBACAndContextIntegration(t *testing.T) {
	db := openIntegrationDB(t)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	svc := NewService(db.Pool, "test-secret-assistant-2026")
	stats, err := svc.Reindex(ctx)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	entries, _ := AppKnowledgeEntries()
	if stats.AppKnowledge != len(entries) {
		t.Fatalf("fiches applicatives indexées : %d, attendu %d (erreurs=%d)", stats.AppKnowledge, len(entries), stats.Errors)
	}
	if _, err := svc.Reindex(ctx); err != nil { // idempotence
		t.Fatalf("Reindex (2e passage): %v", err)
	}

	restricted := map[string]string{}
	domainOf := map[string]string{}
	for _, e := range entries {
		domainOf[e.Title] = e.DomainModule
		if e.VisibilityScope != kbgen.ScopeAll {
			restricted[e.Title] = e.VisibilityScope
		}
	}

	consultant := &CallerContext{Role: "consultant_externe", Permissions: []string{"DOC_READ", "DOSSIER_VIEW"}}
	super := &CallerContext{Role: "super_admin_editeur"}
	queries := []string{
		"console super-admin silos conteneurisés abonnements facturation",
		"cockpit infrastructure sauvegardes chiffrement clés Shamir",
		"créer un silo dédié et activer une organisation cliente",
	}
	superSaw := false
	for _, q := range queries {
		res, _, err := svc.searchChunks(ctx, q, "usage", "", consultant, 12)
		if err != nil {
			t.Fatalf("searchChunks consultant: %v", err)
		}
		for _, r := range res {
			if sc, bad := restricted[r.Title]; bad {
				t.Errorf("FUITE RBAC : « %s » (%s) renvoyé à un consultant externe", r.Title, sc)
			}
		}
		resSuper, _, err := svc.searchChunks(ctx, q, "usage", "", super, 12)
		if err != nil {
			t.Fatalf("searchChunks super-admin: %v", err)
		}
		for _, r := range resSuper {
			if _, ok := restricted[r.Title]; ok {
				superSaw = true
			}
		}
	}
	if !superSaw {
		t.Error("le Super-Admin devrait accéder à au moins une fiche restreinte")
	}

	// Boost contextuel : l'écran actif ne dégrade jamais le rang des fiches du module.
	rank := func(view, wantDomain string) int {
		res, _, err := svc.searchChunks(ctx, "comment valider ou soumettre une pièce du dossier", "usage", view, consultant, 12)
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range res {
			if domainOf[r.Title] == wantDomain {
				return i
			}
		}
		return 1000
	}
	for _, d := range []string{"ctd", "dm"} {
		if with, without := rank(d, d), rank("", d); with > without {
			t.Errorf("boost %s : rang %d avec écran actif > %d sans", d, with, without)
		}
	}

	// Un utilisateur sans permission DOSSIER_VIEW ne reçoit pas la fiche d'écran CTD.
	noPerm := &CallerContext{Role: "consultant_externe", Permissions: []string{}}
	res, _, err := svc.searchChunks(ctx, "module Dossiers CTD où le trouver et qui y a accès", "usage", "ctd", noPerm, 12)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if strings.HasPrefix(r.Title, "Écran « Dossiers CTD »") {
			t.Error("fiche d'écran CTD renvoyée sans permission DOSSIER_VIEW")
		}
	}

	// Non-régression : une question courte avec faute de frappe (« qe veut dire CAPA ») doit remonter la définition CAPA en top 4.
	capaRes, _, err := svc.searchChunks(ctx, "qe veut dire CAPA", "all", "", consultant, 4)
	if err != nil {
		t.Fatalf("searchChunks CAPA: %v", err)
	}
	foundCAPADef := false
	for _, r := range capaRes {
		if strings.Contains(r.Excerpt, "Corrective and Preventive Action") {
			foundCAPADef = true
			break
		}
	}
	if !foundCAPADef {
		titles := make([]string, 0, len(capaRes))
		for _, r := range capaRes {
			titles = append(titles, r.Title+" ["+r.SourceType+"]")
		}
		t.Errorf("définition CAPA absente du top 4 pour 'qe veut dire CAPA' ; obtenu : %v", titles)
	}
}

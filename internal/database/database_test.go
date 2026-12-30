package database

import (
	"path"
	"sort"
	"strings"
	"testing"
)

func TestEmbeddedMigrationsInclude081AndAreOrdered(t *testing.T) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		t.Fatalf("lecture migrationFS impossible: %v", err)
	}
	var files []string
	found081 := false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		p := path.Join("migrations", e.Name())
		raw, err := migrationFS.ReadFile(p)
		if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
			t.Fatalf("migration %s illisible ou vide: %v", p, err)
		}
		if e.Name() == "081_note_41_2026_classification_and_dm_local.sql" {
			found081 = true
		}
		files = append(files, p)
	}
	if !found081 {
		t.Fatalf("DB-01 régression : 081_note_41_2026_classification_and_dm_local.sql absent des migrations embarquées")
	}
	if !sort.StringsAreSorted(files) {
		t.Fatalf("les migrations embarquées doivent être triables par ordre lexicographique")
	}
	if len(files) < 81 {
		t.Fatalf("attendu au moins 81 migrations embarquées, trouvé %d", len(files))
	}
}

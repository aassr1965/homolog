package kbgen

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Procédures utilisateur dérivées du protocole OQ/PQ (section 4 uniquement).
// La section 3 (comptes de test, mots de passe, URL) n'est jamais lue.

var (
	procTestRefRe   = regexp.MustCompile("^#### Test Ref : `([A-Z0-9-]+)`")
	procHeadingBRe  = regexp.MustCompile(`^### ((?:OQ|PQ)-[A-Z0-9-]+) — (.+)$`)
	procHeadingCRe  = regexp.MustCompile(`^### (4\.\d+)\.\s+(.+)$`)
	procNumberedRe  = regexp.MustCompile(`^\s*\d+\.\s+(.*)$`)
	procIDRowRe     = regexp.MustCompile(`^\|\s*\*\*([A-Z0-9-]+)\*\*\s*\|`)
	procStepNumRe   = regexp.MustCompile(`^\d+\.\s*`)
	procTableRowRe  = regexp.MustCompile(`^\|\s*\d+\s*\|`)
	emailParenRe    = regexp.MustCompile("\\s*\\(`?[^)\\s]*@[^)]*\\)")
	emailRe         = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	secretTokenRe   = regexp.MustCompile(`\b[A-Za-z]+\d{2,}[A-Za-z0-9]*![A-Za-z0-9]*`)
	apiSpanRe       = regexp.MustCompile("`[^`]*/api/[^`]*`")
	apiBareRe       = regexp.MustCompile(`(?:GET|POST|PUT|PATCH|DELETE)\s+\S*/api/\S*|\S*/api/\S*`)
	sqlSpanRe       = regexp.MustCompile("(?i)`[^`]*(select\\s.+\\sfrom|insert\\s+into|delete\\s+from|update\\s+\\w+\\s+set)[^`]*`")
	localhostRe     = regexp.MustCompile(`(?i)https?://\S*(localhost|127\.0\.0\.1)\S*|localhost(:\d+)?`)
	ipv4Re          = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	screenshotRe    = regexp.MustCompile("`?SCR-[A-Z0-9][A-Za-z0-9_.-]*`?")
	auditCheckRe    = regexp.MustCompile(`(?i)\[\s*[xX ]?\s*\]\s*(PASS|FAIL|D[ÉE]VIATION|OK|KO)\b`)
	brRe            = regexp.MustCompile(`(?i)<br\s*/?>`)
	spacesRe        = regexp.MustCompile(`[ \t]+`)
	emptyParensRe   = regexp.MustCompile(`\(\s*\)`)
	scopeSuperRe    = regexp.MustCompile(`(?i)super[- ]?admin|super_admin_editeur|\bsilos?\b|saas`)
	scopeSysRe      = regexp.MustCompile(`(?i)admin_systeme_local|admin(istrateur)? syst[èe]me|SYS_MAINT|cockpit it|chiffrement|shamir`)
	scopeLabRe      = regexp.MustCompile(`(?i)admin_laboratoire|admin(istrateur)? lab`)
	skippedBulletRe = regexp.MustCompile(`^\*\s+\*\*(Données d'entrée|Résultat|Preuve|Exigence R|Référence CDC|Rôle Requis|Prérequis|Titre|Objectif)`)
)

// domaines UI par préfixe d'identifiant de test (les plus spécifiques d'abord).
var procDomainPrefixes = []struct{ Prefix, Domain string }{
	{"PQ-CTD", "ctd"}, {"PQ-MC", "ctd"}, {"PQ-FEE", "ctd"},
	{"PQ-DEF", "deficiencies"}, {"PQ-DM", "dm"}, {"PQ-GED", "ged"},
	{"PQ-CORP", "corporate"}, {"OQ-CORP", "corporate"},
	{"OQ-PV", "pv"}, {"OQ-SAAS", "super-admin"}, {"OQ-SILO", "super-admin"},
	{"OQ-ONBOARD", "super-admin"}, {"OQ-DT-GROUPE", "admin"},
}

// restrictions explicites par identifiant (prioritaires sur la détection par mots-clés).
var procScopeOverrides = map[string]string{
	"OQ-SAAS-01":       ScopeSuperAdmin,
	"OQ-SAAS-RESET-01": ScopeSuperAdmin,
	"OQ-SILO-01":       ScopeSuperAdmin,
	"OQ-ONBOARD-01":    ScopeSuperAdmin,
	"OQ-SEC-ENC-01":    ScopeSysAdmin,
	"OQ-DT-GROUPE-01":  ScopeSysAdmin,
}

type procBlock struct {
	id, title string
	lines     []string
}

// ProcedureEntries convertit la section 4 du protocole OQ/PQ en procédures sanitisées.
func ProcedureEntries(path string) ([]Entry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lecture %s : %w", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")

	start, end := -1, len(lines)
	for i, l := range lines {
		if start < 0 && strings.HasPrefix(l, "## 4.") {
			start = i + 1
			continue
		}
		if start >= 0 && strings.HasPrefix(l, "## 5.") {
			end = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("section 4 introuvable dans %s", path)
	}

	var blocks []*procBlock
	var rowEntries []Entry
	var cur *procBlock
	for _, l := range lines[start:end] {
		if m := procIDRowRe.FindStringSubmatch(l); m != nil {
			if e, ok := buildRowEntry(m[1], l); ok {
				rowEntries = append(rowEntries, e)
			}
			continue
		}
		if m := procTestRefRe.FindStringSubmatch(l); m != nil {
			cur = &procBlock{id: m[1]}
			blocks = append(blocks, cur)
			continue
		}
		if m := procHeadingBRe.FindStringSubmatch(l); m != nil {
			cur = &procBlock{id: m[1], title: strings.TrimSpace(m[2])}
			blocks = append(blocks, cur)
			continue
		}
		if m := procHeadingCRe.FindStringSubmatch(l); m != nil {
			cur = &procBlock{id: m[1], title: strings.TrimSpace(m[2])}
			blocks = append(blocks, cur)
			continue
		}
		if strings.HasPrefix(l, "### ") || strings.HasPrefix(l, "## ") {
			cur = nil // en-tête de module : clôt le bloc courant
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, l)
		}
	}

	out := rowEntries
	for _, b := range blocks {
		if e, ok := buildProcedureEntry(b); ok {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("aucune procédure extraite de %s", path)
	}
	// Un même identifiant peut figurer sous deux formats (bloc détaillé et tableau 4.13) :
	// on conserve les deux fiches avec des clés distinctes et stables.
	seen := make(map[string]int, len(out))
	for i := range out {
		seen[out[i].Key]++
		if n := seen[out[i].Key]; n > 1 {
			out[i].Key = fmt.Sprintf("%s~%d", out[i].Key, n)
		}
	}
	return out, nil
}

// buildRowEntry convertit une ligne de tableau « | **ID** | scénario | données | critère | »
// (la colonne des données d'entrée et des preuves n'est jamais reprise).
func buildRowEntry(id, row string) (Entry, bool) {
	cells := strings.Split(row, "|")
	if len(cells) < 5 {
		return Entry{}, false
	}
	scenario := cells[2]
	expected := cleanProcText(cells[len(cells)-2])
	parts := brRe.Split(scenario, -1)
	title := cleanProcText(strings.TrimRight(strings.TrimSpace(strings.ReplaceAll(parts[0], "**", "")), ": "))
	var steps []string
	for _, p := range parts[1:] {
		if t := cleanProcText(procStepNumRe.ReplaceAllString(strings.TrimSpace(p), "")); t != "" {
			steps = append(steps, t)
		}
	}
	if title == "" || len(steps) == 0 {
		return Entry{}, false
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Procédure pas-à-pas « %s » (%s).\nÉtapes :\n", title, id))
	for i, s := range steps {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, s))
	}
	if expected != "" {
		sb.WriteString("Critère de validation : " + expected + "\n")
	}
	return Entry{
		Key:             "app:oq:" + strings.ToLower(id),
		SourceType:      SourceProcedureOQ,
		Title:           fmt.Sprintf("Procédure pas-à-pas : %s (%s)", title, id),
		SectionLabel:    "Procédures pas-à-pas",
		DomainModule:    procDomain(id),
		VisibilityScope: procScope(id, title+" "+scenario),
		Content:         strings.TrimSpace(sb.String()),
	}, true
}

func procDomain(id string) string {
	for _, p := range procDomainPrefixes {
		if strings.HasPrefix(id, p.Prefix) {
			return p.Domain
		}
	}
	return ""
}

func buildProcedureEntry(b *procBlock) (Entry, bool) {
	title := b.title
	if v := bulletValue(b.lines, "Titre"); v != "" {
		title = v
	}
	legal := bulletValue(b.lines, "Exigence Réglementaire")
	if legal == "" {
		legal = bulletValue(b.lines, "Référence CDC")
	}
	role := bulletValue(b.lines, "Rôle Requis")
	objective := bulletValue(b.lines, "Objectif")

	var steps []string
	for _, l := range b.lines {
		switch {
		case procTableRowRe.MatchString(l):
			cells := strings.Split(l, "|")
			if len(cells) < 6 {
				continue
			}
			action := cleanProcText(cells[2])
			expected := cleanProcText(cells[len(cells)-2])
			if action == "" {
				continue
			}
			step := action
			if expected != "" {
				step += "\n   → Résultat attendu : " + expected
			}
			steps = append(steps, step)
		case procNumberedRe.MatchString(l) && strings.HasPrefix(l, " "):
			if m := procNumberedRe.FindStringSubmatch(l); m != nil {
				if t := cleanProcText(m[1]); t != "" {
					steps = append(steps, t)
				}
			}
		}
	}
	if len(steps) == 0 {
		// Format libre (ex. 4.13) : conserver les puces descriptives.
		for _, l := range b.lines {
			t := strings.TrimSpace(l)
			if !(strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "- ")) || skippedBulletRe.MatchString(t) {
				continue
			}
			if c := cleanProcText(strings.TrimLeft(t, "*- ")); c != "" {
				steps = append(steps, c)
			}
		}
	}
	title = cleanProcText(title)
	if title == "" || len(steps) == 0 {
		return Entry{}, false
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Procédure pas-à-pas « %s » (%s).\n", title, b.id))
	if o := cleanProcText(objective); o != "" {
		sb.WriteString("Objectif : " + o + "\n")
	}
	if r := cleanProcText(role); r != "" {
		sb.WriteString("Profil requis : " + r + "\n")
	}
	sb.WriteString("Étapes :\n")
	for i, s := range steps {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, s))
	}

	domainMod := procDomain(b.id)
	return Entry{
		Key:             "app:oq:" + strings.ToLower(b.id),
		SourceType:      SourceProcedureOQ,
		Title:           fmt.Sprintf("Procédure pas-à-pas : %s (%s)", title, b.id),
		LegalReference:  cleanProcText(legal),
		SectionLabel:    "Procédures pas-à-pas",
		DomainModule:    domainMod,
		VisibilityScope: procScope(b.id, title+" "+role+" "+objective),
		Content:         strings.TrimSpace(sb.String()),
	}, true
}

func procScope(id, meta string) string {
	if s, ok := procScopeOverrides[id]; ok {
		return s
	}
	switch {
	case scopeSuperRe.MatchString(meta):
		return ScopeSuperAdmin
	case scopeSysRe.MatchString(meta):
		return ScopeSysAdmin
	case scopeLabRe.MatchString(meta):
		return ScopeLabAdmin
	}
	return ScopeAll
}

// bulletValue retourne la valeur d'une puce « * **Label :** valeur ».
func bulletValue(lines []string, label string) string {
	prefix := "* **" + label
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, prefix) {
			continue
		}
		if idx := strings.Index(t, ":**"); idx >= 0 {
			return strings.TrimSpace(t[idx+3:])
		}
	}
	return ""
}

// cleanProcText sanitise un fragment : retire e-mails, secrets, routes API, SQL, URL locales, captures.
func cleanProcText(s string) string {
	s = brRe.ReplaceAllString(s, " ; ")
	s = emailParenRe.ReplaceAllString(s, "")
	s = apiSpanRe.ReplaceAllString(s, "[appel API interne]")
	s = sqlSpanRe.ReplaceAllString(s, "[requête interne]")
	s = apiBareRe.ReplaceAllString(s, "[appel API interne]")
	s = localhostRe.ReplaceAllString(s, "[adresse locale]")
	s = ipv4Re.ReplaceAllString(s, "[adresse IP]")
	s = screenshotRe.ReplaceAllString(s, "")
	s = auditCheckRe.ReplaceAllString(s, "")
	s = emailRe.ReplaceAllString(s, "[adresse e-mail]")
	s = secretTokenRe.ReplaceAllString(s, "[mot de passe masqué]")
	s = strings.ReplaceAll(s, "•", "")
	s = emptyParensRe.ReplaceAllString(s, "")
	s = spacesRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, " ;  ;", " ;")
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), ";"))
	return strings.TrimSpace(s)
}

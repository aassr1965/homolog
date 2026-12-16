package assistant

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"homolog/internal/assistant/kbgen"
)

//go:embed generated/app_knowledge.json
var appKnowledgeJSON []byte

var (
	appKBOnce    sync.Once
	appKBEntries []kbgen.Entry
	appKBErr     error
)

// AppKnowledgeEntries retourne la base fonctionnelle embarquée (générée au build, sanitisée).
func AppKnowledgeEntries() ([]kbgen.Entry, error) {
	appKBOnce.Do(func() {
		var f kbgen.File
		if err := json.Unmarshal(appKnowledgeJSON, &f); err != nil {
			appKBErr = fmt.Errorf("base de connaissances embarquée illisible : %w", err)
			return
		}
		appKBEntries = f.Entries
	})
	return appKBEntries, appKBErr
}

// appSourceTypes liste les source_type issus de la base fonctionnelle générée.
var appSourceTypes = []string{kbgen.SourceUICatalog, kbgen.SourceRulesWorkflow, kbgen.SourceProcedureOQ}

// CallerContext décrit l'utilisateur authentifié, construit exclusivement côté serveur
// depuis la session (jamais depuis le corps de la requête).
type CallerContext struct {
	Role        string
	Permissions []string
}

const (
	roleSuperAdmin = "super_admin_editeur"
	roleSysAdmin   = "admin_systeme_local"
	roleLabAdmin   = "admin_laboratoire"
)

// IsSuperAdmin indique si l'appelant est l'administrateur éditeur de la plateforme.
func (c *CallerContext) IsSuperAdmin() bool {
	return c != nil && c.Role == roleSuperAdmin
}

// VisibleScopes retourne les niveaux de visibilité accessibles à l'appelant.
// Sans contexte (nil) : niveau le plus restrictif.
func (c *CallerContext) VisibleScopes() []string {
	scopes := []string{kbgen.ScopeAll}
	if c == nil {
		return scopes
	}
	switch c.Role {
	case roleSuperAdmin:
		scopes = append(scopes, kbgen.ScopeLabAdmin, kbgen.ScopeSysAdmin, kbgen.ScopeSuperAdmin)
	case roleSysAdmin:
		scopes = append(scopes, kbgen.ScopeLabAdmin, kbgen.ScopeSysAdmin)
	case roleLabAdmin:
		scopes = append(scopes, kbgen.ScopeLabAdmin)
	}
	return scopes
}

// PermissionList retourne les permissions (jamais nil, pour le paramètre SQL).
func (c *CallerContext) PermissionList() []string {
	if c == nil || c.Permissions == nil {
		return []string{}
	}
	return c.Permissions
}

// RowAllowed reproduit côté Go le filtre SQL de visibilité (utilisé pour les tests
// et le contrôle de défense en profondeur sur les résultats).
func RowAllowed(visibility string, required []string, c *CallerContext) bool {
	okScope := false
	for _, s := range c.VisibleScopes() {
		if s == visibility {
			okScope = true
			break
		}
	}
	if !okScope {
		return false
	}
	if len(required) == 0 || c.IsSuperAdmin() {
		return true
	}
	have := make(map[string]bool, len(c.PermissionList()))
	for _, p := range c.PermissionList() {
		have[p] = true
	}
	for _, r := range required {
		if have[r] {
			return true
		}
	}
	return false
}

// viewLabels associe les modules UI (liste blanche) à un libellé lisible.
var viewLabels = map[string]string{
	"ref":          "Référentiel Pharmaceutique",
	"corporate":    "Sanad Corporate (Agréments MIPH & Tabadol)",
	"ctd":          "Dossiers d'Enregistrement CTD",
	"deficiencies": "Compléments ANPP",
	"variations":   "Variations Post-AMM",
	"dm":           "Dispositifs Médicaux",
	"pv":           "Pharmacovigilance",
	"ged":          "GED & Assurance Qualité",
	"admin":        "Administration Laboratoire",
	"sys":          "Infrastructure & Sécurité",
	"super-admin":  "Console Super-Admin",
}

// NormalizeView valide l'écran actif transmis par le client contre la liste blanche.
func NormalizeView(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if _, ok := viewLabels[v]; ok {
		return v
	}
	return ""
}

// ViewLabel retourne le libellé lisible d'un écran (vide si inconnu).
func ViewLabel(v string) string { return viewLabels[NormalizeView(v)] }

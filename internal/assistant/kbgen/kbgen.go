// Package kbgen génère la base de connaissances fonctionnelle de Sanad Assistant
// à partir du code (catalogue UI, règles métier/RBAC de internal/domain) et du
// protocole de qualification OQ/PQ, sans jamais exposer de code source brut.
//
// Le résultat est un JSON déterministe, sanitisé et vérifié contre toute fuite
// (mots de passe de test, e-mails, URL locales, routes API, SQL, code Go).
package kbgen

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"

	"homolog/internal/domain"
)

// Types de sources produites (colonne assistant_knowledge_chunks.source_type).
const (
	SourceUICatalog     = "app_ui_catalog"
	SourceRulesWorkflow = "app_rules_workflow"
	SourceProcedureOQ   = "app_procedure_oq"
)

// Niveaux de visibilité (colonne visibility_scope).
const (
	ScopeAll        = "all"
	ScopeLabAdmin   = "lab_admin"
	ScopeSysAdmin   = "sys_admin"
	ScopeSuperAdmin = "super_admin"
)

// Entry est une fiche de connaissance fonctionnelle prête à être indexée.
type Entry struct {
	Key                 string   `json:"key"`
	SourceType          string   `json:"source_type"`
	Title               string   `json:"title"`
	LegalReference      string   `json:"legal_reference"`
	SectionLabel        string   `json:"section_label"`
	DomainModule        string   `json:"domain_module"`
	VisibilityScope     string   `json:"visibility_scope"`
	RequiredPermissions []string `json:"required_permissions"`
	Content             string   `json:"content"`
}

// File est le document JSON embarqué dans le binaire.
type File struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Generate produit toutes les fiches à partir de la racine du dépôt.
func Generate(root string) ([]Entry, error) {
	var all []Entry

	ui, err := UIEntries(filepath.Join(root, "web", "index.html"))
	if err != nil {
		return nil, err
	}
	all = append(all, ui...)
	all = append(all, RulesEntries()...)

	proc, err := ProcedureEntries(filepath.Join(root, "docs", "validation", "PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md"))
	if err != nil {
		return nil, err
	}
	all = append(all, proc...)

	for i := range all {
		if all[i].RequiredPermissions == nil {
			all[i].RequiredPermissions = []string{}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Key < all[j].Key })

	seen := make(map[string]bool, len(all))
	for _, e := range all {
		if seen[e.Key] {
			return nil, fmt.Errorf("clé de fiche dupliquée : %s", e.Key)
		}
		seen[e.Key] = true
	}
	if err := CheckLeaks(all); err != nil {
		return nil, err
	}
	return all, nil
}

// Marshal sérialise de manière déterministe.
func Marshal(entries []Entry) ([]byte, error) {
	b, err := json.MarshalIndent(File{Version: 1, Entries: entries}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ---------------------------------------------------------------------------
// Garde-fou anti-fuite
// ---------------------------------------------------------------------------

var leakPatterns = []*regexp.Regexp{
	regexp.MustCompile(`Admin123`),
	regexp.MustCompile(`Homolog2006`),
	regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`),
	regexp.MustCompile(`(?i)localhost`),
	regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`),
	regexp.MustCompile(`/api/`),
	regexp.MustCompile(`SCR-[A-Z0-9]`),
	regexp.MustCompile(`(?i)<script`),
	regexp.MustCompile(`(?i)\bselect\s.+\sfrom\b|\binsert\s+into\b|\bdelete\s+from\b|\bupdate\s+\w+\s+set\b`),
	regexp.MustCompile(`\bfunc\s+\w+\(|\bpackage\s+\w+\b`),
	regexp.MustCompile(`(?i)password\s*[:=]`),
	regexp.MustCompile(`\[ \]\s*PASS`),
}

// CheckLeaks refuse toute fiche contenant des motifs sensibles.
func CheckLeaks(entries []Entry) error {
	for _, e := range entries {
		blob := e.Title + "\n" + e.LegalReference + "\n" + e.SectionLabel + "\n" + e.Content
		for _, re := range leakPatterns {
			if loc := re.FindStringIndex(blob); loc != nil {
				start := loc[0] - 20
				if start < 0 {
					start = 0
				}
				end := loc[1] + 20
				if end > len(blob) {
					end = len(blob)
				}
				return fmt.Errorf("fuite potentielle dans %s (motif %q) : …%s…", e.Key, re.String(), strings.ReplaceAll(blob[start:end], "\n", " "))
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// 1. Catalogue UI (web/index.html)
// ---------------------------------------------------------------------------

// PermissionLabels documente chaque permission (clé = constante du domaine).
var PermissionLabels = map[domain.Permission]string{
	domain.PermSysMaint:        "Maintenance système (cockpit infrastructure, sauvegardes, sécurité serveur)",
	domain.PermUserManage:      "Gestion des utilisateurs et des rôles du laboratoire",
	domain.PermRefView:         "Consultation du référentiel pharmaceutique (établissements, sites, produits, pharmacovigilance)",
	domain.PermRefEdit:         "Modification du référentiel pharmaceutique",
	domain.PermDossierView:     "Consultation des dossiers réglementaires",
	domain.PermDossierCreate:   "Création de dossiers réglementaires",
	domain.PermDocRead:         "Lecture des documents de la GED",
	domain.PermDocDraftMaker:   "Rédaction et dépôt de pièces (rôle Maker)",
	domain.PermDocCheckReview:  "Revue et vérification qualité (rôle Checker)",
	domain.PermDocLockCheckout: "Verrouillage en édition (Check-out / Check-in)",
	domain.PermDocApprovePDT:   "Approbation et signature électronique du Pharmacien Directeur Technique (PDT)",
	domain.PermDocArchive:      "Archivage des documents",
	domain.PermExportPackage:   "Export des paquets (ZIP CTD, archives)",
	domain.PermAuditView:       "Consultation de l'Audit Trail",
	domain.PermStockView:       "Consultation des stocks pharmaceutiques, lots, entrepôts, chaîne du froid et eBMR (Sanad WMS/ERP)",
	domain.PermStockOperate:    "Opérations de stock BPF : réceptions en quarantaine, rangement, allocations FEFO et retours",
	domain.PermStockCQ:         "Contrôle Qualité stock : prélèvements √n+1, saisie analytique et préparation des CoA",
	domain.PermStockDispense:   "Atelier Fabrication eBMR : nomenclatures BOM, vide de ligne, pesée corrigée et clôture OF",
	domain.PermStockReleasePDT: "Visa légal 21 CFR Part 11 PDT : libération CQ/CoA, levée d'excursion T°C et mouvements psychotropes (Décret 19-379)",
}

var (
	uiButtonRe = regexp.MustCompile(`(?s)<button([^>]*?)id="act-([a-z-]+)"([^>]*)>(.*?)</button>`)
	uiPermRe   = regexp.MustCompile(`\sdata-perm="([^"]*)"`)
	uiAnyRe    = regexp.MustCompile(`\sdata-perm-any="([^"]*)"`)
	uiTitleRe  = regexp.MustCompile(`\stitle="([^"]*)"`)
	uiDomainRe = regexp.MustCompile(`switchDomainModule\('([a-z-]+)'\)`)
	uiLabelRe  = regexp.MustCompile(`class="act-label"[^>]*>([^<]*)<`)
	uiIconRe   = regexp.MustCompile(`class="act-icon"[^>]*>([^<]*)<`)
)

// UIModule décrit un module de la barre latérale.
type UIModule struct {
	Domain   string
	Label    string
	Icon     string
	Title    string
	Perms    []string
	AnyPerms bool
}

// ParseUIModules extrait les modules de la barre latérale gauche.
func ParseUIModules(indexHTML string) []UIModule {
	var out []UIModule
	seen := map[string]bool{}
	for _, m := range uiButtonRe.FindAllStringSubmatch(indexHTML, -1) {
		attrs := m[1] + " " + m[3]
		inner := m[4]
		dom := m[2]
		if d := uiDomainRe.FindStringSubmatch(attrs); d != nil {
			dom = d[1]
		}
		if seen[dom] {
			continue
		}
		seen[dom] = true
		mod := UIModule{Domain: dom}
		if t := uiTitleRe.FindStringSubmatch(attrs); t != nil {
			mod.Title = strings.TrimSpace(html.UnescapeString(t[1]))
		}
		if l := uiLabelRe.FindStringSubmatch(inner); l != nil {
			mod.Label = strings.TrimSpace(html.UnescapeString(l[1]))
		}
		if i := uiIconRe.FindStringSubmatch(inner); i != nil {
			mod.Icon = strings.TrimSpace(html.UnescapeString(i[1]))
		}
		if mod.Label == "" {
			mod.Label = mod.Title
		}
		if a := uiAnyRe.FindStringSubmatch(attrs); a != nil {
			mod.Perms = splitPerms(a[1])
			mod.AnyPerms = true
		} else if p := uiPermRe.FindStringSubmatch(attrs); p != nil {
			mod.Perms = splitPerms(p[1])
		}
		out = append(out, mod)
	}
	return out
}

func splitPerms(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// UIEntries produit une fiche par module + une fiche de navigation globale.
func UIEntries(indexPath string) ([]Entry, error) {
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return nil, fmt.Errorf("lecture %s : %w", indexPath, err)
	}
	mods := ParseUIModules(string(raw))
	if len(mods) == 0 {
		return nil, fmt.Errorf("aucun module de navigation détecté dans %s", indexPath)
	}

	var entries []Entry
	var nav strings.Builder
	nav.WriteString("Navigation SANAD PHARMA — la barre latérale gauche (ou la barre de navigation basse sur mobile) regroupe les modules suivants. Un module n'apparaît que si votre profil possède l'habilitation correspondante :\n")

	for _, m := range mods {
		scope := ScopeAll
		access := accessSentence(m)
		switch m.Domain {
		case "super-admin":
			scope = ScopeSuperAdmin
		case "sys":
			scope = ScopeSysAdmin
		}
		if scope == ScopeAll {
			nav.WriteString(fmt.Sprintf("- %s %s : %s.\n", m.Icon, m.Label, m.Title))
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Module « %s » %s du menu latéral.\n", m.Label, m.Icon))
		if m.Title != "" {
			sb.WriteString("Rôle de l'écran : " + m.Title + ".\n")
		}
		sb.WriteString("Accès : " + access + "\n")
		sb.WriteString("Si ce module n'apparaît pas dans votre menu, votre rôle ne possède pas cette habilitation : demandez à l'Administrateur Laboratoire de contrôler votre rôle ou vos délégations (Admin Lab).")

		entries = append(entries, Entry{
			Key:                 "app:ui:" + m.Domain,
			SourceType:          SourceUICatalog,
			Title:               fmt.Sprintf("Écran « %s » — où le trouver et qui y a accès", m.Label),
			LegalReference:      "Guide SANAD — Catalogue des écrans",
			SectionLabel:        "Navigation & Écrans",
			DomainModule:        m.Domain,
			VisibilityScope:     scope,
			RequiredPermissions: append([]string(nil), m.Perms...),
			Content:             sb.String(),
		})
	}

	entries = append(entries, Entry{
		Key:             "app:ui:navigation",
		SourceType:      SourceUICatalog,
		Title:           "Navigation générale de SANAD PHARMA — liste des modules et menu",
		LegalReference:  "Guide SANAD — Catalogue des écrans",
		SectionLabel:    "Navigation & Écrans",
		VisibilityScope: ScopeAll,
		Content:         strings.TrimSpace(nav.String()),
	})
	return entries, nil
}

func accessSentence(m UIModule) string {
	if len(m.Perms) == 0 {
		switch m.Domain {
		case "super-admin":
			return "console réservée à l'éditeur de la plateforme (Super-Admin)."
		default:
			return "accessible à tout utilisateur authentifié."
		}
	}
	var parts []string
	for _, p := range m.Perms {
		label := PermissionLabels[domain.Permission(p)]
		if label == "" {
			parts = append(parts, p)
		} else {
			parts = append(parts, fmt.Sprintf("%s (%s)", p, label))
		}
	}
	if len(parts) == 1 {
		return "visible uniquement si votre profil possède la permission " + parts[0] + "."
	}
	if m.AnyPerms {
		return "visible si votre profil possède au moins l'une des permissions : " + strings.Join(parts, " ; ") + "."
	}
	return "visible si votre profil possède les permissions : " + strings.Join(parts, " ; ") + "."
}

// ---------------------------------------------------------------------------
// 2. Règles métier, workflow, gating, RBAC (internal/domain)
// ---------------------------------------------------------------------------

var gatingActionLabels = map[domain.GatingAction]string{
	domain.GatingActionSubmitReview: "soumission à la revue du Checker (Assurance Qualité)",
	domain.GatingActionApprovePDT:   "visa et scellement par le Pharmacien Directeur Technique (PDT)",
	domain.GatingActionInspection:   "consultation de l'état des verrous",
}

var gatingConditionLabels = map[domain.PrerequisiteCondition]string{
	domain.ConditionApprovedSealed:        "approuvée et scellée (v1.0) par le PDT",
	domain.ConditionAtLeastUnderReview:    "au moins en cours de revue par le Checker",
	domain.ConditionAtLeastPendingApprove: "au moins validée par le Checker (prête pour le visa du PDT)",
	domain.ConditionRevisionMatch:         "synchronisée (mêmes révisions)",
	domain.ConditionAllModule3Approved:    "scellée pour 100 % des rubriques obligatoires [E] du Module 3",
}

var workflowStatusLabels = []struct {
	Status domain.WorkflowStatus
	Label  string
	Who    string
}{
	{domain.WorkflowStatusDraftPending, "À rédiger", "aucune rédaction démarrée"},
	{domain.WorkflowStatusDrafting, "En cours de rédaction", "Maker (rédacteur)"},
	{domain.WorkflowStatusUnderReview, "En revue Qualité / Pair", "Checker (Assurance Qualité)"},
	{domain.WorkflowStatusPendingApproval, "Prêt pour le visa du Directeur Technique", "PDT (approbateur)"},
	{domain.WorkflowStatusApprovedSealed, "Approuvé et scellé v1.0", "PDT — signature électronique et scellement SHA-256"},
}

var gedStatusLabels = []struct {
	Status domain.GEDDocumentStatus
	Label  string
}{
	{domain.GEDStatusBrouillon, "Brouillon"},
	{domain.GEDStatusEnRevue, "En revue"},
	{domain.GEDStatusEnApprobationDT, "En approbation du Directeur Technique"},
	{domain.GEDStatusEnVigueur, "En vigueur"},
	{domain.GEDStatusObsolete, "Obsolète"},
	{domain.GEDStatusArchive, "Archivé"},
}

var procedureTypeLabels = []struct {
	Type  domain.ProcedureType
	Label string
}{
	{domain.ProcPreSoumission, "Pré-soumission"},
	{domain.ProcEnregistrementInitial, "Enregistrement initial"},
	{domain.ProcRenouvellement, "Renouvellement quinquennal"},
	{domain.ProcModification, "Modification / variation post-enregistrement"},
	{domain.ProcATU, "Autorisation Temporaire d'Utilisation (ATU)"},
	{domain.ProcHomologationDM, "Homologation d'un dispositif médical"},
	{domain.ProcRegularisationDM, "Régularisation d'un dispositif médical"},
	{domain.ProcHomologationExportDM, "Homologation export d'un dispositif médical"},
}

var roleLabels = []struct {
	Role  domain.UserRole
	Label string
	Desc  string
	Scope string
}{
	{domain.RoleDirecteurTechnique, "Pharmacien Directeur Technique (PDT)", "signataire légal, approbateur ultime des dossiers (parapheur PDT) et des levées d'observations ANPP", ScopeAll},
	{domain.RolePharmacienAssistant, "Pharmacien Assistant", "suppléant qualifié ; ne signe qu'avec une délégation d'intérim tracée dans l'Audit Trail", ScopeAll},
	{domain.RoleAdminLaboratoire, "Administrateur Laboratoire", "gère les utilisateurs, les rôles et les paramètres du laboratoire ; ne peut pas s'auto-attribuer la signature PDT", ScopeAll},
	{domain.RoleResponsableAffairesReg, "Responsable Affaires Réglementaires", "supervise les dossiers d'enregistrement, la validation préliminaire et les échéances", ScopeAll},
	{domain.RoleContributeurQualiteBPF, "Contributeur Qualité BPF", "contrôle documentaire et conformité BPF (Checker)", ScopeAll},
	{domain.RoleContributeurRDProd, "Contributeur R&D / Production", "dépôt des pièces techniques (procédés, galénique, validation) du Module 3", ScopeAll},
	{domain.RoleConsultantExterne, "Consultant externe", "accès restreint « besoin d'en connaître » : formules secrètes et prix occultés", ScopeAll},
	{domain.RoleAuditeurInspecteur, "Auditeur / Inspecteur", "consultation en lecture seule à des fins d'audit", ScopeAll},
	{domain.RolePartenaireFournisseurAPI, "Partenaire fournisseur API", "dépôt exclusif de la partie fermée du dossier matière active (3.2.S)", ScopeAll},
	{domain.RoleAdminSystemeLocal, "Administrateur Système local", "supervise l'infrastructure, les sauvegardes, les clés de chiffrement et la sécurité serveur (Cockpit IT)", ScopeSysAdmin},
	{domain.RoleSuperAdminEditeur, "Super-Admin Éditeur", "administre la plateforme SaaS (organisations, abonnements, silos, paramètres de l'assistant)", ScopeSuperAdmin},
}

// RulesEntries génère les fiches « pourquoi ce blocage », workflow, GED, RBAC.
func RulesEntries() []Entry {
	var out []Entry

	for _, r := range domain.StandardCTDGatingRules {
		sev := "AVERTISSEMENT BPF : alerte informative, la transition n'est pas refusée."
		if r.Severity == domain.GatingSeverityBlocking {
			sev = "BLOQUANT : la transition est refusée tant que le prérequis n'est pas satisfait."
		}
		var sb strings.Builder
		sb.WriteString("Pourquoi cette action peut être bloquée : " + r.DescriptionFR + "\n")
		sb.WriteString(fmt.Sprintf("- Action contrôlée : %s.\n", gatingActionLabels[r.TargetAction]))
		sb.WriteString(fmt.Sprintf("- Rubrique CTD concernée : %s.\n", r.TargetPrefix))
		sb.WriteString(fmt.Sprintf("- Prérequis : la rubrique %s doit être %s.\n", r.RequiredItemPrefix, gatingConditionLabels[r.RequiredCondition]))
		sb.WriteString("- Gravité : " + sev + "\n")
		sb.WriteString(fmt.Sprintf("- Phase du plan de dépendances : %d.\n", r.TargetPhase))
		sb.WriteString("Que faire : finalisez d'abord la rubrique prérequise (Maker → Checker → PDT), puis relancez l'action depuis le dossier CTD ; l'état des verrous reste consultable dans le dossier.")
		out = append(out, Entry{
			Key:             "app:rule:gating:" + strings.ToLower(r.RuleID),
			SourceType:      SourceRulesWorkflow,
			Title:           fmt.Sprintf("Verrou réglementaire %s — rubrique %s : pourquoi l'action est bloquée", r.RuleID, r.TargetPrefix),
			LegalReference:  r.LegalRef,
			SectionLabel:    "Verrous de conformité CTD",
			DomainModule:    "ctd",
			VisibilityScope: ScopeAll,
			Content:         sb.String(),
		})
	}

	// Cycle de vie rédactionnel Maker-Checker-PDT
	var wf strings.Builder
	wf.WriteString("Cycle de vie d'une rubrique de dossier (Maker → Checker → PDT) :\n")
	for i, s := range workflowStatusLabels {
		wf.WriteString(fmt.Sprintf("%d. %s (statut technique « %s ») — acteur : %s.\n", i+1, s.Label, s.Status, s.Who))
	}
	wf.WriteString("Règles : un utilisateur ne peut jamais valider son propre travail (séparation Maker ≠ Checker) ; un rejet motivé renvoie la rubrique en rédaction ; l'approbation du PDT exige une double authentification et un motif réglementaire.\n")
	me, other := uuid.MustParse("00000000-0000-0000-0000-000000000001"), uuid.MustParse("00000000-0000-0000-0000-000000000002")
	if err := domain.ValidateCheckout(true, &other, me); err != nil {
		wf.WriteString("Check-out : si la section est déjà verrouillée par un autre utilisateur, le message affiché est : « " + err.Error() + " ».\n")
	}
	if err := domain.ValidateCheckin(false, nil, me); err != nil {
		wf.WriteString("Check-in : sans verrou préalable, le message affiché est : « " + err.Error() + " ».\n")
	}
	if err := domain.ValidateCheckin(true, &other, me); err != nil {
		wf.WriteString("Check-in par un autre utilisateur : « " + err.Error() + " ».")
	}
	out = append(out, Entry{
		Key:             "app:rule:workflow",
		SourceType:      SourceRulesWorkflow,
		Title:           "Cycle de vie rédactionnel Maker-Checker-PDT et verrouillage Check-out / Check-in",
		LegalReference:  "Guide SANAD — Conformité 21 CFR Part 11 / EU GMP Annexe 11",
		SectionLabel:    "Workflow & Signature",
		DomainModule:    "ctd",
		VisibilityScope: ScopeAll,
		Content:         strings.TrimSpace(wf.String()),
	})

	// Statuts GED
	var ged strings.Builder
	ged.WriteString("Statuts du cycle de vie d'un document de la GED :\n")
	for _, s := range gedStatusLabels {
		ged.WriteString(fmt.Sprintf("- %s (statut technique « %s »)\n", s.Label, s.Status))
	}
	ged.WriteString("Chaque changement de statut est tracé dans l'Audit Trail chaîné (utilisateur, horodatage UTC, motif).")
	out = append(out, Entry{
		Key:             "app:rule:ged_status",
		SourceType:      SourceRulesWorkflow,
		Title:           "Statuts d'un document de la GED (brouillon, revue, approbation DT, en vigueur, archivé)",
		LegalReference:  "Guide SANAD — GED BPF & Assurance Qualité",
		SectionLabel:    "GED & Statuts",
		DomainModule:    "ged",
		VisibilityScope: ScopeAll,
		Content:         ged.String(),
	})

	// Types de procédures
	var pt strings.Builder
	pt.WriteString("Types de procédures réglementaires gérés dans SANAD PHARMA :\n")
	for _, p := range procedureTypeLabels {
		pt.WriteString(fmt.Sprintf("- %s (code « %s »)\n", p.Label, p.Type))
	}
	out = append(out, Entry{
		Key:             "app:rule:procedure_types",
		SourceType:      SourceRulesWorkflow,
		Title:           "Types de procédures réglementaires (enregistrement, renouvellement, variation, ATU, dispositifs médicaux)",
		LegalReference:  "Guide SANAD — Dossiers CTD",
		SectionLabel:    "Procédures",
		DomainModule:    "ctd",
		VisibilityScope: ScopeAll,
		Content:         strings.TrimSpace(pt.String()),
	})

	// Glossaire des permissions
	perms := make([]string, 0, len(PermissionLabels))
	for p := range PermissionLabels {
		perms = append(perms, string(p))
	}
	sort.Strings(perms)
	var pg strings.Builder
	pg.WriteString("Permissions (habilitations) qui conditionnent l'affichage des modules et des boutons :\n")
	for _, p := range perms {
		pg.WriteString(fmt.Sprintf("- %s : %s.\n", p, PermissionLabels[domain.Permission(p)]))
	}
	pg.WriteString("Un bouton absent ou grisé signifie en général que votre rôle ne possède pas la permission correspondante, ou que le workflow impose une étape préalable.")
	out = append(out, Entry{
		Key:             "app:rule:permissions",
		SourceType:      SourceRulesWorkflow,
		Title:           "Glossaire des permissions : pourquoi un module ou un bouton n'est pas visible",
		LegalReference:  "Guide SANAD — Administration & Sécurité RBAC",
		SectionLabel:    "Rôles & Habilitations",
		VisibilityScope: ScopeAll,
		Content:         pg.String(),
	})

	// Glossaire des rôles par niveau de visibilité
	for _, scope := range []string{ScopeAll, ScopeSysAdmin, ScopeSuperAdmin} {
		var sb strings.Builder
		sb.WriteString("Rôles réglementaires de la plateforme :\n")
		n := 0
		for _, r := range roleLabels {
			if r.Scope != scope {
				continue
			}
			n++
			sb.WriteString(fmt.Sprintf("- %s (rôle système « %s ») : %s.\n", r.Label, r.Role, r.Desc))
		}
		if n == 0 {
			continue
		}
		title := "Rôles BPF du laboratoire et séparation des tâches (SoD)"
		key := "app:rule:roles"
		switch scope {
		case ScopeSysAdmin:
			title, key = "Rôle Administrateur Système local", "app:rule:roles_sys"
		case ScopeSuperAdmin:
			title, key = "Rôle Super-Admin Éditeur", "app:rule:roles_super"
		}
		out = append(out, Entry{
			Key:             key,
			SourceType:      SourceRulesWorkflow,
			Title:           title,
			LegalReference:  "Guide SANAD — Administration & Sécurité RBAC",
			SectionLabel:    "Rôles & Habilitations",
			VisibilityScope: scope,
			Content:         strings.TrimSpace(sb.String()),
		})
	}
	return out
}

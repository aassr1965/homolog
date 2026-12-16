---
name: deep-code-review
description: >-
  Conducts a deep, evidence-based multi-axis code review of the SANAD PHARMA
  codebase (Go backend, PostgreSQL/pgx, embedded Vanilla HTML/CSS/JS frontend,
  and deployment scripts) covering OWASP security, GxP / 21 CFR Part 11 / ALCOA+
  compliance, business logic, concurrency and transactions, UI/UX Mobile-First
  and AGENTS.md rules, and test/architecture quality. Use when the user asks for
  a deep code review, security audit, UI/logic review, or pre-release audit
  (full-repo or scoped to specific modules).
---

# Deep Code Review — SANAD PHARMA

Skill d'audit approfondi multi-axes pour le dépôt `homolog` (SANAD PHARMA).
Il combine une **procédure d'exécution structurée** pour l'agent et un **template de prompt réutilisable** dans [resources/review_prompt_template.md](./resources/review_prompt_template.md).

## Règles Impératives

1. **Mode lecture seule par défaut** : ne modifier aucun fichier source tant que l'utilisateur n'a pas validé le rapport et demandé explicitement la remédiation.
2. **Preuves obligatoires** : chaque constat doit provenir de code réellement lu, avec localisation exacte (`fichier:ligne`) et scénario concret d'exploitation ou d'échec. Zéro hypothèse non vérifiée, zéro bruit générique.
3. **Statut de preuve explicite** : distinguer systématiquement `Prouvé dans le code` vs `À confirmer en runtime`.
4. **Vérification côté serveur prioritaire** : un garde-fou présent uniquement en JavaScript (RBAC, Maker-Checker, mode démo, validation de formulaire) ne compte pas comme protection valide s'il n'est pas imposé côté Go / PostgreSQL.

## Procédure d'Exécution

### Phase 0 — Cadrage du Périmètre
- Identifier si la revue porte sur **tout le dépôt** (`cmd/*`, `internal/*`, `database/*`, `web/*`, `scripts/*`, `deploy/*`) ou sur un **périmètre ciblé** précisé par l'utilisateur.
- Pour un audit complet du dépôt, découper l'analyse en lots cohérents (ou paralléliser par axe/domaine) afin de ne survoler aucun fichier critique.

### Phase 1 — Reconnaissance & Balayage Statique Non Destructif
Exécuter les contrôles non destructifs sans modifier le dépôt (ne pas lancer `gofmt -w`):
1. `go vet ./...`
2. Vérification syntaxique JS : `Get-ChildItem web/js/*.js | ForEach-Object { node --check $_.FullName }`
3. Optionnel si installés : `govulncheck ./...` et `golangci-lint run`
4. Balayage ciblé des motifs à risque (voir les commandes de recherche dans [references/audit_checklist.md](./references/audit_checklist.md)) :
   - Frontend : `alert(`, `confirm(`, `prompt(`, `innerHTML`, `insertAdjacentHTML`, `grid-template-columns`, `100vh`, `window.innerWidth` hors `SanadUI`.
   - Backend : concaténations SQL dans `internal/repository/`, erreurs ignorées (`_ =`), opérations fichiers (`os.Open`, `filepath.Join`, `zip.NewReader`), commandes externes (`exec.Command`).

### Phase 2 — Audit Approfondi sur les 6 Axes
Lire et suivre la grille détaillée dans [references/audit_checklist.md](./references/audit_checklist.md) couvrant :
1. **Sécurité Applicative & Offensive (OWASP ASVS)** : auth/sessions/TOTP, RBAC & isolation multi-tenant, injections (SQL/XSS/XXE/Zip Slip/Command/SMTP/CSV), crypto/Shamir/secrets, sécurité assistant IA.
2. **Conformité GxP / 21 CFR Part 11 / EU GMP Annexe 11 / ALCOA+** : audit trail chaîné SHA-256 sous concurrence, signature électronique double auth, Maker-Checker, workflow gating, sauvegardes/restaurations.
3. **Logique Métier & Cas Limites** : machines à états, calculs financiers/délais, validations croisées DB/Go/JS, gestion d'erreurs et panics.
4. **Concurrence, Transactions & Performances SQL** : transactions `pgx/v5`, race conditions / TOCTOU, fuites de ressources, timeouts, requêtes N+1, pagination, index et migrations.
5. **UI / UX, Ergonomie & Conformité `AGENTS.md`** : interdiction des boîtes natives, modales déplaçables/redimensionnables, Mobile-First strict (`360px`/`390px` -> desktop), robustesse JS (`fetch`, fuites d'écouteurs), accessibilité.
6. **Architecture, Maintenabilité, Tests & Déploiement** : contrats API, trous de couverture de tests critiques, durcissement config/déploiement, alignement avec `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`.

### Phase 3 — Restitution Structurée
Rédiger le rapport en suivant strictement le format défini dans [resources/review_prompt_template.md](./resources/review_prompt_template.md) :
1. **Synthèse Exécutive** (notes par axe, Top 10 des risques, matrice de conformité `AGENTS.md` / OWASP / 21 CFR Part 11).
2. **Catalogue Détaillé des Anomalies** triées par sévérité (`[CRITIQUE]`, `[HAUTE]`, `[MOYENNE]`, `[FAIBLE]`, `[INFO]`) avec fiche standardisée complète.
3. **Points Forts & Contrôles Validés** (pour éviter toute régression).
4. **Plan de Remédiation Priorisé** (`P0`, `P1`, `P2`) avec impact sur `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`.

### Vérification Finale avant Livraison du Rapport
- Vérifier que chaque anomalie cite un fichier et des lignes vérifiés.
- Vérifier que `git status` confirme qu'aucun fichier n'a été modifié durant l'audit.
- Pour un rapport volumineux, l'enregistrer dans un artefact Markdown dédié et résumer uniquement les décisions clés à l'utilisateur.

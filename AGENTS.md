# Directives Projet & Règles Permanentes pour les Agents — SANAD PHARMA

## 1. Règle Permanente : Maintien et Mise à Jour du Protocole de Qualification (OQ / PQ)
> [!IMPORTANT]
> **Règle absolue de maintien documentaire GxP / CSV :**
> Le document de référence `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md` constitue le **Cahier de Recette Utilisateur et Protocole de Qualification Opérationnelle & de Performance (OQ/PQ)** officiel de l'application, destiné aux prestataires externes de validation et aux auditeurs réglementaires (ANPP / BPF / 21 CFR Part 11).
>
> **Consigne obligatoire pour tout développement futur :**
> À chaque nouveau développement, évolution d'interface graphique (UI), ajout de rôle, modification de formulaire, nouveau connecteur réglementaire ou mise à jour de workflow (Maker-Checker, signature électronique, gestion documentaire, etc.) :
> 1. Vous devez **systématiquement mettre à jour** le fichier `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`.
> 2. Toute nouvelle fonctionnalité doit comporter sa fiche de test pas-à-pas détaillée (« click-by-click ») avec ses données d'entrée, ses captures d'écran attendues et ses critères de validation ALCOA+.
> 3. Ne jamais livrer une fonctionnalité sans avoir mis à jour ce document de validation.

## 2. Architecture & Environnement Technique
- **Backend** : Go 1.24+ avec `pgx/v5` sur PostgreSQL (port 5434 en local).
- **Frontend** : Vanilla HTML5, CSS3 modulaire et JavaScript ES6+, embarqué au binaire via `//go:embed` dans `web/embed.go`.
- **Règles de compilation** : Toute modification de fichiers sous `web/` nécessite une recompilation de `server.exe` (`go build -o server.exe ./cmd/server`) avant redémarrage du service.
- **Conformité Réglementaire** : 21 CFR Part 11, EU GMP Annexe 11, GAMP 5, exigences ANPP (Algérie). Traçabilité immuable, signature électronique à double authentification, Audit Trail chaîné en SHA-256 avec géolocalisation haute précision (commune/daïra).

## 3. Règle Permanente : Qualité (`verify.ps1` / `gofmt`) & Commit Git Systématique en Fin de Phase
> [!IMPORTANT]
> **Traçabilité et gestion de configuration (GAMP 5) :**
> À chaque fois qu'une phase de travail, un jalon ou un lot de modifications fonctionnelles/UI est terminé et vérifié :
> 1. Exécuter systématiquement le script de pré-validation **`powershell -ExecutionPolicy Bypass -File scripts/verify.ps1`** (qui enchaîne `gofmt -w .`, `go vet ./...`, `node --check web/js/*.js`, `go test ./...` et un `go build` de contrôle).
> 2. Vous devez **systématiquement exécuter un `git commit`** propre et descriptif incluant l'ensemble des fichiers modifiés (code source, documentation `cahier_des_charges.md`, `roadmap.md`, et protocole `PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`).
> 3. Vérifier l'état du dépôt avec `git status` avant et après le commit afin de ne laisser aucun changement non commité en fin de phase.

## 4. Règle Permanente : Ergonomie UI — Interdiction des Boîtes Natives (`alert`, `confirm`, `prompt`)
> [!IMPORTANT]
> **Règle d'interface utilisateur (UX / GxP) :**
> L'utilisation des boîtes de dialogue natives du navigateur (`window.alert()`, `window.confirm()`, `window.prompt()`) est **strictement proscrite** dans l'ensemble du code frontend (`web/js/*.js` et `web/*.html`).
>
> **Composants obligatoires à utiliser :**
> - **Notifications rapides / erreurs / succès** : `showToast(message, type)` (`'info'`, `'success'`, `'warning'`, `'error'`).
> - **Messages d'information riches ou alertes réglementaires bloquantes** : `showNotifyModal(title, contentHtml, icon, btnText)`.
> - **Demandes de confirmation (Oui/Non)** : `await showConfirmModal(title, message, options)`.
> - **Saisies courtes de motif ou commentaire** : `await showPromptModal(title, message, defaultValue, options)`.

## 5. Règle Permanente : Ergonomie des Modales — Déplacement & Redimensionnement Obligatoires
> [!IMPORTANT]
> **Règle d'interface utilisateur (UX) :**
> Toutes les boîtes de dialogue modales (`.modal-overlay > .modal`) doivent être **déplaçables** (glisser-déposer par leur en-tête `.modal-header`) et **redimensionnables** (poignées sur les bords et angles `.modal-resize-edge` initialisées par `initModalWindowResizer` dans `web/js/app.js`).
>
> **Consigne obligatoire pour toute nouvelle modale :**
> 1. Utiliser systématiquement la structure standard `.modal-overlay > .modal > .modal-header` afin que l'initialiseur global (`initAllMovableResizableModals` + `openModal`) rende automatiquement la fenêtre déplaçable et redimensionnable.
> 2. Ne jamais verrouiller `position` ou `overflow` d'une manière qui empêche le déplacement ou le redimensionnement sur ordinateur.

## 6. Règle Permanente : Ergonomie UI — Conception Mobile-First Obligatoire
> [!IMPORTANT]
> **Règle d'interface utilisateur (Responsive / Mobile-First) :**
> Tout nouveau composant, écran, formulaire, tableau ou modale doit être conçu **Mobile-First** (priorité aux écrans `360px` / `390px`, puis enrichissement progressif `min-width: 768px` / `1024px` / `1280px`) avec **zéro débordement horizontal**.
>
> **Consignes obligatoires pour tout développement frontend (`web/css/`, `web/js/`, `web/*.html`) :**
> 1. **Grilles responsives :** interdiction d'utiliser `style="display:grid; grid-template-columns:1fr 1fr;"` en dur ; utiliser les classes Mobile-First `.mf-grid-2`, `.mf-grid-3`, `.mf-kpi-grid` (1 colonne par défaut sur mobile, multi-colonnes à `>= 768px`).
> 2. **Unités & zones sûres :** privilégier `100dvh` / `88dvh` et `env(safe-area-inset-bottom)` plutôt que `100vh` ; éviter les `min-width` rigides sur les conteneurs et modales.
> 3. **Tableaux & listes :** tout tableau injecté dans `#doc-tbody` bénéficie automatiquement des cartes mobiles libellées (`SanadUI.syncTableLabels()` + `data-card-mode="labeled"`) ; tout tableau large dédié doit être encapsulé dans `.table-scroll-x`.
> 4. **Accessibilité tactile & anti-zoom iOS :** champs de saisie à `16px` sur mobile (`<= 768px`), cibles tactiles confortables (`>= 38px`), en-têtes/barres d'actions avec `flex-wrap: wrap` ou défilement horizontal fluide.
> 5. **Détection viewport JS :** utiliser le helper centralisé `window.SanadUI` (`isMobile()`, `isTabletOrBelow()`, `isCompactLaptop()`, `isWideDesktop()`) plutôt que des tests `window.innerWidth` dispersés.



# Grille d'Audit Approfondie — SANAD PHARMA

Référence détaillée pour la Phase 1 et la Phase 2 du skill `deep-code-review`.

---

## Commandes de Balayage Statique (Phase 1 — PowerShell Windows)

Ces commandes sont strictement en lecture seule :

```powershell
# 1. Analyse statique Go & syntaxe JS
go vet ./...
Get-ChildItem web/js/*.js | ForEach-Object { node --check $_.FullName }

# 2. Détection boîtes natives interdites (AGENTS.md §4)
Select-String -Path web\js\*.js, web\*.html, web\portal\*.js -Pattern '\b(alert|confirm|prompt)\s*\('

# 3. Détection vecteurs XSS DOM potentiels
Select-String -Path web\js\*.js, web\portal\*.js -Pattern 'innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\s*\('

# 4. Détection violations Mobile-First (AGENTS.md §6)
Select-String -Path web\js\*.js, web\*.html, web\css\*.css -Pattern 'grid-template-columns|100vh|window\.innerWidth'

# 5. Détection surfaces sensibles backend Go (exec, SQL dynamique, archives, erreurs ignorées)
Select-String -Path internal\**\*.go, cmd\**\*.go -Pattern 'exec\.Command|fmt\.Sprintf.*(SELECT|INSERT|UPDATE|DELETE|ORDER BY)|zip\.NewReader|_\s*=\s*'
```

---

## Axe 1 — Sécurité Applicative & Offensive (OWASP ASVS)

### 1.1 Authentification, Sessions & Surface Publique
- Fichiers clés : `internal/auth/*`, `internal/api/auth_handler.go`, `internal/api/middleware.go`, `internal/api/gate_handler.go`, `internal/api/setup_handler.go`, `internal/api/public_lead_handler.go`, `internal/api/portal_handler.go`, `internal/api/demo_handler.go`.
- Vérifier :
  - Algorithme et paramètres de hachage mot de passe (`auth/password.go`), comparaison en temps constant (`subtle.ConstantTimeCompare`).
  - Rate limiting / protection brute-force sur login, TOTP, setup initial, formulaire lead public et signature électronique.
  - Cycle de vie des sessions (`auth/session.go`) : entropie cryptographique (`crypto/rand`), expiration idle & absolue, invalidation serveur au logout / changement mot de passe / désactivation compte, rotation d'ID après login.
  - Cookies : `HttpOnly`, `Secure` (en prod/HTTPS), `SameSite=Lax|Strict`.
  - TOTP (`auth/totp.go`) : protection contre la réutilisation d'un code dans la même fenêtre (replay protection), protection contre le contournement de l'étape MFA.
  - Routes de setup/initialisation (`setup_handler.go`) : strictement verrouillées une fois l'instance initialisée (pas de ré-ouverture possible via race condition ou paramètre).

### 1.2 Autorisation, RBAC & Isolation Multi-Tenant
- Fichiers clés : `internal/api/rbac_middleware.go`, `internal/domain/rbac.go`, `internal/api/super_admin_handler.go`, `internal/api/system_handler.go`, `internal/repository/*`, `cmd/silo-provisioner/*`.
- Vérifier :
  - Chaque route dans le routeur `chi` applique-t-elle explicitement le bon middleware d'auth + RBAC ?
  - **IDOR / BOLA** : chaque `GET`/`PUT`/`PATCH`/`DELETE` prenant un ID en path/query/body filtre-t-il par `tenant_id` (ou `organization_id`) issu de la session et jamais d'un champ fourni par le client ?
  - **Isolation transversale** : vérifier la recherche FTS (`ged_fts_repository.go`), les téléchargements GED (`ged_handler.go`), les rapports (`report_handler*.go`), les backups (`backup_archive.go`), l'assistant IA (`assistant/*`) et `silo-provisioner`.
  - **Mode Démo** : les restrictions de `demo_guard.js` sont-elles également imposées côté backend (`demo_handler.go` / middlewares) ?

### 1.3 Injections, Fichiers, Archives & Parsing
- **SQL Injection** : requêtes paramétrées `$1, $2...` partout dans `internal/repository/*` ; validation par liste blanche stricte pour tout `ORDER BY`, nom de colonne/table ou opérateur FTS dynamique.
- **XSS** : échappement systématique (`escapeHtml` / `textContent`) avant toute insertion DOM ; attention aux attributs HTML (`onclick="fn('${val}')"`, `href="javascript:..."`, `title="..."`) et aux templates HTML de rapports (`web/reports/*`).
- **CSRF & CORS** : politique `go-chi/cors` (jamais `AllowedOrigins: ["*"]` avec `AllowCredentials: true`), protection CSRF sur toutes les mutations authentifiées par cookie, en-têtes HTTP (`CSP`, `HSTS`, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`).
- **Fichiers & Archives** (`storage/local.go`, `ged_handler.go`, `backup_archive.go`, `reporting/docx_filler.go`, `reporting/xlsx_filler.go`) :
  - Path Traversal (`filepath.Clean` + vérification stricte que le chemin résolu reste sous le répertoire racine).
  - Zip Slip (validation de chaque entrée d'archive) et Zip Bomb (plafond de taille décompressée et nombre de fichiers).
  - Limite de taille HTTP (`http.MaxBytesReader`), validation MIME réelle (`http.DetectContentType` / magic bytes) vs extension, neutralisation des formules Excel/CSV (`=`, `+`, `-`, `@`, `\t`, `\r`).
- **XML / Commandes / Mail / SSRF** :
  - `pv_e2b_xml.go` : sécurisation encodage/décodage XML.
  - `ged/extractor.go`, `cmd/scan-agent` : absence d'injection shell/arguments dans les appels système.
  - `notification/mailer.go` : injection CRLF d'en-têtes SMTP, gestion TLS, absence de fuite de mot de passe SMTP.
  - Appels HTTP sortants (`assistant/llm.go`, webhooks, géolocalisation) : protection SSRF (blocage IP privées/loopback/metadata) et timeouts stricts.

### 1.4 Cryptographie, Secrets & Assistant IA
- Fichiers clés : `internal/storage/encryption.go`, `internal/storage/db_key_resolver.go`, `internal/storage/shamir.go`, `internal/assistant/*`, `internal/config/config.go`.
- Vérifier : génération aléatoire (`crypto/rand`), nonces AES-GCM uniques, KDF adaptée, séparation des clés, correction mathématique et validation des bornes dans Shamir (`threshold`, `shares`), absence de fuite de secrets dans logs/erreurs.
- Assistant IA : résistance à la prompt injection indirecte (documents GED/guidelines), filtrage strict par tenant/rôle avant indexation et lors de la récupération RAG, plafonds de tokens et timeouts.

---

## Axe 2 — Conformité GxP, 21 CFR Part 11, EU GMP Annexe 11 & ALCOA+

- **Audit Trail (`internal/audit/*`)** :
  - Intégrité de la chaîne SHA-256 sous concurrence : deux requêtes simultanées lisant le même `prev_hash` peuvent-elles créer une fourche ou invalider la vérification de chaîne ? (Vérifier verrou DB / sérialisation transactionnelle.)
  - Couverture complète des événements critiques : authentification (succès + échecs), CRUD sur entités réglementaires, changements de rôles/droits/paramètres, signatures, exports, actions super-admin, changements de clés/chiffrement.
  - Enregistrement des valeurs **avant/après**, identité utilisateur, horodatage UTC serveur, motif de modification, géolocalisation.
  - Immutabilité réelle (pas d'endpoint ni de requête `UPDATE`/`DELETE` sur la table d'audit).
- **Signature Électronique & Maker-Checker** :
  - Re-authentification forte côté serveur à chaque signature (mot de passe et/ou TOTP + signification réglementaire explicite).
  - Liaison signature ↔ empreinte/version exacte du contenu signé (impossibilité d'altérer les données après signature sans invalider/nouvelle révision).
  - Contrôle **Maker ≠ Checker** imposé côté serveur Go (et non uniquement bouton masqué côté UI).
  - Impossibilité de contourner les portes de validation (`domain/gating.go`) par appel API direct.
- **Sauvegarde & Restauration (`backup_archive.go`)** : cohérence transactionnelle, intégrité vérifiée (checksum/manifest), traçabilité audit de la restauration.

---

## Axe 3 — Logique Métier, Machines à États & Cas Limites

- Vérifier les transitions et invariants de tous les domaines :
  - `workflow`, `dossiers`, `dm`, `dm_modification`, `dm_qms`, `variations`, `deficiencies`, `appointments`, `submissions`, `fees`, `pv`, `recalls`, `lot_release`, `inspections`, `regulatory_watch`, `smart_planning`.
- Chercher :
  - Transitions d'état illégales ou sauts d'étapes autorisés par l'API.
  - Calculs financiers/frais (`fee_*`) : risques d'erreurs flottantes (`float64` sur montants/TVA/arrondis), montants négatifs ou nuls non rejetés.
  - Calculs de délais/échéances réglementaires : fuseaux horaires (`time.UTC` vs local), jours ouvrés/calendaires, dates limites nulles.
  - Erreurs silencieuses (`_ =`), panics (`nil` pointer, slice out of bounds, assertions de type sans `, ok`), messages d'erreurs internes (SQL/paths) renvoyés dans les réponses HTTP.

---

## Axe 4 — Concurrence, Transactions & Performances Backend / DB

- **Transactions ACID (`pgx/v5`)** : toute opération touchant plusieurs tables ou couplant mutation métier + audit trail doit être atomique avec `defer tx.Rollback(ctx)`.
- **Concurrence / TOCTOU** :
  - Double soumission / double validation / double paiement concurrent.
  - Génération de références/numéros séquentiels sans verrou ou séquence PostgreSQL.
  - Maps/slices globaux partagés entre requêtes HTTP sans `sync.Mutex`/`sync.RWMutex`.
- **Fuites & Timeouts** : `rows.Close()`, `io.Closer`, corps HTTP, goroutines orphelines, propagation `r.Context()`, configuration `http.Server` (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes`).
- **SQL & Migrations (`database/migrations/`, `internal/repository/*`)** :
  - Requêtes N+1 dans les boucles handlers/repositories.
  - Requêtes de liste sans `LIMIT` maximal imposé côté serveur.
  - Index manquants sur `(tenant_id, ...)`, clés étrangères, colonnes de tri/filtre fréquentes et FTS.
  - Migrations non idempotentes ou verrouillant longuement de grosses tables.

---

## Axe 5 — Interface Utilisateur (UI / UX) & Règles Frontend (`web/`)

- **Conformité `AGENTS.md`** :
  - §4 : Zéro `alert()`, `confirm()`, `prompt()` dans `web/js/*.js`, `web/*.html`, `web/portal/*`. Usage exclusif de `showToast`, `showNotifyModal`, `showConfirmModal`, `showPromptModal`.
  - §5 : Toutes les modales suivent `.modal-overlay > .modal > .modal-header` (compatibles `initAllMovableResizableModals` / `initModalWindowResizer`), sans `overflow`/`position` bloquant le drag & resize desktop.
  - §6 Mobile-First : zéro débordement horizontal à `360px`/`390px`, absence de `style="display:grid; grid-template-columns:..."` inline (remplacé par `.mf-grid-2`, `.mf-grid-3`, `.mf-kpi-grid`), `100dvh`/`88dvh` + `env(safe-area-inset-bottom)` au lieu de `100vh`, inputs `>= 16px` sur mobile, cibles tactiles `>= 38px`, tableaux dans `.table-scroll-x` ou cartes libellées (`SanadUI.syncTableLabels()`), usage centralisé de `window.SanadUI` au lieu de `window.innerWidth`.
- **Robustesse JS & UX** :
  - Protection anti double-clic / race conditions sur les `fetch` (désactivation des boutons de soumission, annulation ou garde d'état sur chargements concurrents).
  - Fuites d'écouteurs d'événements ajoutés à répétition lors de l'ouverture de modales ou re-renders.
  - Gestion propre des erreurs réseau, `401` (expiration session), `403`, `409`, `422`, `500` avec retour utilisateur clair.
  - Accessibilité : labels liés (`for`/`id`), navigation clavier, fermeture `Escape` et gestion du focus dans les modales, contrastes.

---

## Axe 6 — Architecture, Maintenabilité, Tests & Déploiement

- Cohérence des contrats API (codes HTTP, structures JSON, formats de dates ISO-8601) entre `internal/api/` et `web/js/`.
- Duplication de logique métier critique ou code mort.
- Couverture de tests : repérer les zones critiques sans tests ou avec tests uniquement "happy path" (auth, RBAC, multi-tenant, concurrence, chiffrement, audit trail, backup/restore, parsing XML/DOCX/XLSX).
- Configuration & déploiement (`config/`, `deploy/`, `cmd/scan-agent`, `cmd/silo-provisioner`, `go.mod`, `web/embed.go`).
- Synchronisation avec `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md` si des fonctionnalités/écrans/rôles ne sont pas couverts.

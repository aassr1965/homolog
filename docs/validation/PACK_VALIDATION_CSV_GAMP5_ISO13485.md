# PACK DE QUALIFICATION LOGICIELLE & DOSSIER DE VALIDATION CSV — SANAD PHARMA
**Référentiels :** GAMP 5 (2e Édition — Catégorie 4/5) · 21 CFR Part 11 · EU GMP Annexe 11 · BPF Algérie (Décret 22-247) · ISO 13485:2016 Clause 4.1.6 & ISO/TR 80002-2  
**Périmètre :** GED Pharmaceutique BPF · Studio CTD ANPP (DEPP) · Homologation & SMQ Dispositifs Médicaux (DDM) · Contrôle Libératoire (DCE) · Agréments MIPH · Pharmacovigilance BPPV v2.0 · Extranet ASMF & Salle d'Inspection ANPP  
**Version du Dossier :** v2.0 — Phase 2 Complète (Opposable Audits ANPP / MIPH / Organismes Notifiés)

---

## 1. Spécifications des Besoins Utilisateur (URS — *User Requirements Specifications*)

| ID URS | Domaine | Exigence Utilisateur | Base Réglementaire | Criticité GxP |
| :--- | :--- | :--- | :--- | :---: |
| **URS-AUTH-01** | Identité & Accès | Authentification nominative unique (Argon2id), 2FA TOTP avec garde anti-rejeu, verrouillage après 5 échecs, expiration sur inactivité 15 min BPF et expiration automatique de contrat externe (`contract_expires_at`). | 21 CFR Part 11 §11.10(d)(g), §11.300 · Annexe 11 §12 | **Critique** |
| **URS-RBAC-01** | Ségrégation (SoD) | Matrice de 10 rôles pharmaceutiques cloisonnés (PDT, Assistant DT, Admin Labo, RAR, CQ/AQ, R&D/Prod, Consultant CRO, Fournisseur API, Inspecteur ANPP, Admin Système IT Zero-Trust) avec interdiction d'auto-approbation Maker = Checker. | Décret 21-82 · Annexe 11 §12.4 | **Critique** |
| **URS-AUD-01** | Audit Trail ALCOA+ | Piste d'audit immuable en base PostgreSQL (triggers `BEFORE UPDATE/DELETE` bloquants), horodatage UTC, géolocalisation, chaînage cryptographique séquentiel `SHA-256` (`prev_hash`) incluant `AUTH_LOGIN`, `AUTH_LOGOUT` et toute action métier. | 21 CFR Part 11 §11.10(e) · Annexe 11 §9 | **Critique** |
| **URS-SIG-01** | Signature Électronique | Double ré-authentification (mot de passe + TOTP) à chaque signature légale PDT (`1.A.7`, GED, Parapheur, Variations, Lots DCE, DM), liaison cryptographique `SHA-256` au contenu signé (`§11.70`) et manifestation lisible (`§11.50`). | 21 CFR Part 11 §11.50, §11.70, §11.200 | **Critique** |
| **URS-GED-01** | Coffre-Fort GED BPF | Stockage CAS partitionné par tenant, chiffrement symétrique `AES-256-GCM` au repos (KEK/DEK par tenant + Shamir 2/3), versionnage majeur/mineur, verrou Check-out/Check-in, FTS bilingue FR/AR et export réversible `.sanad`. | Annexe 11 §7 · Décret 22-247 | **Critique** |
| **URS-CTD-01** | Studio CTD ANPP | Checklists dynamiques NI/NF/RI/RF/MI/MF/ATU/Reliance (Guide CTD 2025 + Notes ANPP 2026), moteur de gating 5 phases (`GAT-STAB-TO-RCP`, parité FR↔AR), Smart Planning inversé et compléments ANPP (`1.A.7`). | Décret 20-325 · Guide CTD 2025 · LD-DEPP07 | **Critique** |
| **URS-DM-01** | DM & SMQ ISO 13485 | Formulaire 6 sections, grille recevabilité 13 points, régularisation transitoire, MDF, Matériovigilance, Réclamations et CAPA avec Vérification d'Efficacité (VOE) obligatoire. | Décret 20-324 · Arrêté 10/05/2021 · ISO 13485:2016 | **Critique** |
| **URS-PV-01** | Pharmacovigilance | Gouvernance QPPV/RLPV, PSMF, ICSR export `ICH E2B(R3)` XML, PGR/MMR/PPG, PBRER/PSUR, Signaux, DHPC bilingue, Triangle Noir `▼` et rappels de lots 24h. | Arrêté BPPV 10/09/2025 · ICH E2B(R3) | **Critique** |
| **URS-EXT-01** | Extranet & ASMF 3.2.S | Cloisonnement Need-to-Know des consultants CRO et fournisseurs API ; dépôt Boîte Noire Partie Fermée `3.2.S` (HTTP 403 au labo, certificat SHA-256 visible, binaire réservé au déposant et à l'inspecteur ANPP) + suivi QTA J-90/J-30. | Guide CTD 3.2.S · BPF Sous-traitance | **Critique** |
| **URS-INSP-01** | Salle d'Inspection ANPP | Sessions temporaires 48h, vue lecture seule cloisonnée aux seuls dossiers/lots sélectionnés, masquage commercial PCSU/FOB (`1.A.4`, `1.H.4`), Audit Trail circonscrit et Pack d'Inspection ZIP scellé `SHA-256` en 1 clic. | LD-DVIV04/V01 · Inspection Readiness | **Majeure** |
| **URS-PKG-01** | Mises à Jour `.pkg` | Paquets réglementaires hors-ligne signés `Ed25519`, vue comparative (*Diff*) avant application et déploiement à chaud sans redémarrage. | GAMP 5 Change Control · Air-Gapped | **Majeure** |

---

## 2. Spécifications Fonctionnelles (FS) & de Conception Technique (DS)

### 2.1 Architecture Logicielle Souveraine (DS)
- **Serveur Applicatif** : Binaire unique compilé en Go 1.24+ (`cmd/server/main.go`), zéro dépendance runtime externe, interface SPA Vanilla HTML5/CSS3/ES6+ embarquée via `//go:embed` (`web/embed.go`).
- **Base de Données** : PostgreSQL 16 (`pgx/v5`), 73 migrations SQL séquentielles et idempotentes (`internal/database/migrations/001..073`).
- **Sécurité & Isolation Multi-Tenant** : Chaque table métier porte `organization_id` (vérifié côté serveur depuis le jeton de session `HttpOnly; SameSite=Lax; Secure`), complété par un mode **Silo Dédié** (Docker + PostgreSQL isolé par laboratoire).
- **Cryptographie Validée** :
  - Mots de passe : `Argon2id`.
  - Stockage GED / ASMF au repos : `AES-256-GCM` avec enveloppe KEK/DEK par organisation et séquestre Shamir `GF(256)` 2-sur-3.
  - Intégrité Audit Trail & Archives : `SHA-256` chaîné (`prev_hash` + `sha256_hash`).
  - Mises à jour hors-ligne `.pkg` : signature asymétrique `Ed25519`.

### 2.2 Déclaration de Validation Logicielle ISO 13485:2016 — Clause 4.1.6 (ISO/TR 80002-2)
Conformément à la **Clause 4.1.6 d'ISO 13485:2016**, toute application logicielle utilisée dans le Système de Management de la Qualité (SMQ) des Dispositifs Médicaux doit être validée avant mise en service et re-validée après tout changement :
- **Approche proportionnée au risque (ISO/TR 80002-2)** : Les modules critiques (MDF, Matériovigilance, Réclamations, CAPA avec VOE, GED, Audit Trail, Signature 21 CFR Part 11) font l'objet de tests d'intégration automatisés contre PostgreSQL réel et de fiches OQ/PQ pas-à-pas signées.
- **Preuve d'exécution reproductible** : Le script `scripts/verify.ps1` enchaîne `gofmt`, `go vet`, `node --check`, `go test ./...` et `go build` à chaque livraison.

---

## 3. Plan Directeur IQ / OQ / PQ
1. **Qualification d'Installation (IQ)** :
   - Vérification de l'environnement hôte (Go / binaire `server.exe` ou image Docker scellée SHA-256, PostgreSQL 16, variables `STORAGE_MASTER_KEY`, `JWT_SECRET`, `COOKIE_SECURE`, `ENV=production`, TLS/HSTS).
   - Exécution automatique des 73 migrations SQL et vérification de l'état `GET /health`.
2. **Qualification Opérationnelle (OQ)** :
   - Exécution intégrale des fiches pas-à-pas du document de référence [PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md](file:///c:/dev/homolog/docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md) (couvrant Authentification, SoD, GED, CTD, Variations, DM, ISO 13485, DCE, BPPV v2.0, Scanner/OCR, Démo, Sanad Assistant, Durcissement P0/P1/P2, Extranet ASMF/QTA, Salle d'Inspection ANPP et `.pkg` signés).
3. **Qualification de Performance (PQ)** :
   - Exécution sur cas réels du laboratoire (1 dossier CTD complet de la création au scellement PDT + export, 1 lot DCE 1er lot, 1 cas PV ICSR E2B(R3), 1 session Salle d'Inspection 48h avec export Pack SHA-256).

---

## 4. Matrice de Traçabilité des Exigences (RTM — *Requirements Traceability Matrix*)

| ID URS | Module / Code Source | Tests Automatisés Go | Fiches OQ / PQ | Statut |
| :--- | :--- | :--- | :--- | :---: |
| **URS-AUTH-01** | `internal/auth/session.go`, `internal/api/auth_handler.go`, `middleware.go` | `internal/api/security_p0_test.go`, `internal/auth/*_test.go` | `OQ-AUTH-01..03`, `OQ-SEC-P0-01`, `OQ-EXT-01` | ✅ Validé |
| **URS-RBAC-01** | `internal/api/middleware.go`, `dossier_handler.go`, `ged_handler.go` | `extranet_asmf_test.go`, `inspection_room_test.go`, `security_p0_test.go` | `OQ-RBAC-01`, `OQ-EXT-01`, `OQ-INSP-ROOM-01` | ✅ Validé |
| **URS-AUD-01** | `internal/audit/service.go`, Migration `070_audit_logs_hash_chain.sql` | `internal/api/audit_chain_test.go`, `internal/audit/*_test.go` | `OQ-AUD-01`, `OQ-SEC-P1-01` | ✅ Validé |
| **URS-SIG-01** | `workflow_handler.go`, `dossier_handler.go`, `ged_handler.go`, `recall_handler.go` | `internal/api/workflow_test.go`, `internal/api/security_p0_test.go` | `OQ-SIG-01`, `OQ-SEC-P0-01` | ✅ Validé |
| **URS-GED-01** | `internal/storage/encryption.go`, `shamir.go`, `ged_handler.go` | `internal/storage/encryption_test.go`, `internal/api/encryption_test.go` | `OQ-GED-01..03`, `OQ-SEC-P2-01` | ✅ Validé |
| **URS-CTD-01** | `dossier_handler.go`, `deficiency_handler.go`, `variation_handler.go` | `variation_test.go`, `internal/domain/notes_2026_test.go` | `OQ-CTD-01`, `OQ-2026-01..05` | ✅ Validé |
| **URS-DM-01** | `dm_handler.go`, `dm_qms_handler.go`, `lot_release_handler.go` | `internal/api/dce_sampling_test.go`, `dm_qms_test.go` | `OQ-DM-01`, `OQ-2026-02..03` | ✅ Validé |
| **URS-PV-01** | `pv_handler.go`, `pv_lot2_handler.go`, `pv_e2b_xml.go` | `internal/api/pv_test.go`, `internal/api/pv_lot2_test.go` | `OQ-PV-01..04` | ✅ Validé |
| **URS-EXT-01** | `extranet_handler.go`, `extranet_repository.go`, Migration `071` | `internal/api/extranet_asmf_test.go` | `OQ-EXT-01`, `OQ-ASMF-01`, `OQ-QTA-01` | ✅ Validé |
| **URS-INSP-01** | `inspection_room_handler.go`, `inspection_room_repository.go`, Migration `072` | `internal/api/inspection_room_test.go` | `OQ-INSP-ROOM-01`, `OQ-INSP-ROOM-02` | ✅ Validé |
| **URS-PKG-01** | `reg_package_handler.go`, `reg_package_models.go`, Migration `073` | `internal/api/reg_package_test.go` | `OQ-PKG-01`, `OQ-PKG-02` | ✅ Validé |

---

## 5. Analyse des Risques Système — Méthodologie GAMP 5 (FMEA)

*Échelle : Gravité (G: 1–5) · Probabilité (P: 1–5) · Détectabilité (D: 1–5, 1 = détection automatique certaine) · RPN = G × P × D.*

| ID Risque | Scénario de Défaillance | G | P | D | RPN Initial | Mesures de Maîtrise Techniques & Procédurales | RPN Résiduel |
| :--- | :--- | :---: | :---: | :---: | :---: | :--- | :---: |
| **FMEA-01** | Fuite de données entre deux laboratoires (Multi-Tenant IDOR) | 5 | 2 | 2 | 20 | Filtre `organization_id` obligatoire dans toutes les requêtes SQL + stockage CAS partitionné par tenant + chiffrement DEK par tenant + tests d'isolation croisée. | **5** (Maîtrisé) |
| **FMEA-02** | Altération ou suppression de la piste d'audit BPF | 5 | 2 | 2 | 20 | Triggers PostgreSQL immuables + chaînage cryptographique séquentiel `SHA-256` (`prev_hash`) + export vérifiable. | **5** (Maîtrisé) |
| **FMEA-03** | Divulgation de la Partie Fermée ASMF `3.2.S` au laboratoire demandeur | 5 | 2 | 1 | 10 | Contrôle serveur Boîte Noire (`HTTP 403` + `ASMF_BLACKBOX_ACCESS_BLOCKED`), chiffrement `AES-256-GCM`, seul certificat `SHA-256` visible au labo. | **5** (Maîtrisé) |
| **FMEA-04** | Accès d'un inspecteur ANPP hors périmètre ou aux prix PCSU/FOB | 4 | 2 | 1 | 8 | Middleware `DenyRoles`, cloisonnement global `DossierHandler` + `AuditLogs` circonscrits, masquage `IsFinancialSecretItem`, lecture seule stricte UI & API. | **4** (Maîtrisé) |
| **FMEA-05** | Injection d'une mise à jour réglementaire `.pkg` altérée ou falsifiée | 5 | 2 | 1 | 10 | Vérification signature asymétrique `Ed25519` + `SHA-256` canonique obligatoire avant tout déploiement + revue Diff humaine + journalisation `REG_PACKAGE_REJECTED`. | **5** (Maîtrisé) |
| **FMEA-06** | Signature électronique sans ré-authentification ou rejeu TOTP | 5 | 2 | 1 | 10 | Ré-authentification obligatoire 21 CFR Part 11 §11.200 + garde anti-rejeu TOTP (`ValidateTOTPCodeWithReplayGuard`) + liaison SHA-256 §11.70. | **5** (Maîtrisé) |

---

## 6. Politique Formelle de Gestion des Changements (*Change Control* GAMP 5)

Tout changement sur SANAD PHARMA (correctif, évolution réglementaire ANPP, nouveau module) suit impérativement le cycle contrôlé suivant :
1. **Demande & Analyse d'Impact** : Création d'une branche Git dédiée (`feat/...` ou `fix/...`), évaluation de l'impact GxP et des exigences réglementaires touchées.
2. **Développement & Tests Automatisés** : Implémentation conforme aux règles permanentes `AGENTS.md` (zéro boîte native, Mobile-First, modales déplaçables/redimensionnables, tests unitaires & d'intégration PostgreSQL).
3. **Maintien Documentaire Obligatoire** : Mise à jour systématique du protocole [PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md](file:///c:/dev/homolog/docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md) et régénération de la base de connaissances (`go generate ./internal/assistant/...`).
4. **Porte de Pré-Validation Automatisée** : Exécution obligatoire de `scripts/verify.ps1` (formatage, analyse statique `go vet`, syntaxe JS, suite complète `go test ./...`, compilation `go build`) + contrôles du hook `pre-commit`.
5. **Revue, Approbation & Déploiement** : Commit traçable, merge contrôlé sur `main` et archivage de l'empreinte du binaire livré.

---

### Visa d'Approbation du Dossier de Validation CSV (GAMP 5 / ISO 13485 Clause 4.1.6)

| Fonction | Nom & Prénom | Décision | Date & Signature |
| :--- | :--- | :---: | :--- |
| **Responsable Validation CSV / QA** | .............................. | [ ] Approuvé | .............................. |
| **Pharmacien Directeur Technique (PDT)** | .............................. | [ ] Bon pour Mise en Service GxP | .............................. |
| **Direction Générale / Éditeur** | .............................. | [ ] Validé | .............................. |

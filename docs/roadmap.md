# Feuille de route du projet (Roadmap)
## Plateforme SANAD PHARMA — Gestion de l'Enregistrement des Médicaments, de l'Homologation des DM et GED Pharmaceutique en Algérie

**Dernière mise à jour :** 24 novembre 2026  
**Document de référence :** [`docs/cahier_des_charges.md`](file:///c:/dev/homolog/docs/cahier_des_charges.md) (v1.0 - Harmonisation Réglementaire ANPP/MIPH, Section 1.3 Main Courante 9 Piliers, Chapitre 10 - Sanad Corporate & Chapitre 11 - Spécifications Exhaustives des États de Sortie)  
**Textes réglementaires officiels algériens intégrés :**
- **Loi n° 18-11 du 2 juillet 2018** relative à la santé (modifiée par l'Ordonnance n° 20-02) & **Décret exécutif n° 19-190** (ANPP).
- **Décret exécutif n° 21-82 du 23 février 2021** relatif aux établissements pharmaceutiques et aux conditions de leur agrément (5 catégories, PDT exclusif, intérim 3 mois Art. 24, caducité 2 ans Art. 16).
- **Arrêtés sectoriels d'application (2021-2022) :** Arrêté du 22 juin 2021 (PDT Fabrication), Arrêté du 5 octobre 2021 (Distribution BPDG), Arrêtés des 14 & 30 novembre 2021 (Exploitation & PDT), Arrêtés du 20 décembre 2021 & 17 septembre 2022 (Importation & superficies 300/90/390 m²).
- **Refonte réglementaire MIPH (2025-2026) :** Arrêté du 22 septembre 2025 (Fabrication en 2 étapes), Arrêté du 30 septembre 2025 (Distribution), Arrêtés du 1er octobre 2025 (Exploitation & Importation), Ligne directrice MIPH (Février 2026) et Télé-procédures Tabadol (*Tabadol-J* & *Tabadol Intaj*).
- **Enregistrement Médicaments :** **Décret exécutif n° 20-325** (22/11/2020), **Arrêté du 27 décembre 2020** (format CTD), **Arrêté du 3 octobre 2021**, **Arrêté du 7 novembre 2021** (Grouping Art. 09), **Guide CTD ANPP** (31/07/2025) et **Ligne Directrice `LD-DEPP07/V01`** (22/04/2026).
- **Homologation DM :** **Décret exécutif n° 20-324** (22/11/2020), **Arrêté du 10 mai 2021** (Dossier technique Classes I, IIa, IIb, III, DMDIV) et **Arrêté du 23 juin 2021** (Modifications DM).
- **Bonnes Pratiques, Prix, Vigilance & Redevances :** **Décret exécutif n° 22-247 du 26 juin 2022** (BPF Algérie), **Décrets n° 20-326 / 23-105** (CEIM) & **n° 98-44** (Marges), **Décret n° 98-43** (CNPM), **Loi n° 04-18 / Décret n° 24-112** (Psychotropes) et **Décret n° 21-551** (Redevances ANPP).
- **Intégrité des Données & Signature Électronique :** **Loi n° 15-04** (signature électronique), **Loi n° 18-07** (ANPDP), **FDA 21 CFR Part 11**, **EU GMP Annexe 11**, **GAMP 5** & **ALCOA+**.
**Architecture cible :** Go 1.26+ | PostgreSQL 16+ (`pgx/v5`) | Frontend embarqué TypeScript/Tailwind (RTL FR/AR) | Mode Hybride (On-Premise & SaaS)

---

## Vue d'ensemble des jalons

```mermaid
gantt
    title Planning de déploiement et d'implémentation Sanad Pharma
    dateFormat  YYYY-MM-DD
    section Phase 1 : Socle & GED
    Infra, Base PostgreSQL & CAS Dédupliqué (1.1)    :done, p1_1, 2026-11-10, 1d
    Auth 2FA, PSSI, RBAC 14 Perms & SoD (1.2)        :done, p1_2, 2026-11-10, 4d
    Référentiel Produits & Établissements ANPP (1.3) :done, p1_3, 2026-11-11, 1d
    Coffre-Fort GED Pharmaceutique BPF/ALCOA+ (1.4)  :done, p1_4, after p1_3, 4d
    Moteur Dossiers ANPP (CTD 2025 & DM 2021) (1.5)  :done, p1_5, after p1_4, 4d
    UI Haute Densité 'Pharma Explorer' 3 Volets (1.6):done, p1_6, after p1_5, 4d
    Studio Compléments & Assistant Soumission ANPP (1.7) :done, p1_7, after p1_6, 3d
    Packaging Docker & Archive .sanad (1.8)          :done, p1_8, after p1_7, 2d
    section Phase 2 : Complétude & Variations
    Atelier Élaboration, Smart Planning & Workflow BPF (2.1):done, p2_1, after p1_8, 4d
    Moteur Gating DAG & Dépendances CTD (2.1b)       :done, p2_1b, after p2_1, 2d
    Smart Planning ANPP & Rétroplanning Inversé (2.1c):done, p2_1c, after p2_1b, 2d
    Moteur Édition & 28 États de Sortie BPF (2.2)    :done, p2_2, after p2_1c, 4d
    Redevances, Devises & Settings du Tenant (2.3)   :done, p2_3, after p2_2, 3d
    Moteur Variations ANPP & Impact Tree (2.4)       :done, p2_4, after p2_3, 4d
    Sanad Corporate & Agréments MIPH Tabadol (2.7)   :done, p2_7, after p2_4, 4d
    Espace Consultants & Extranet Fournisseur API (2.5):active, p2_5, after p2_7, 2d
    Régularisation DM Décret 20-324 (2.6)            :done, p2_6, after p2_5, 3d
    SMQ Dispositifs Médicaux ISO 13485:2016 (2.6bis) :done, p2_6bis, after p2_6, 3d
    Recherche Plein Texte FTS Bilingue FR/AR (2.8)   :done, p2_8, after p2_6bis, 3d
    Console Super-Admin Éditeur Cloud SaaS (2.9)     :done, p2_9, after p2_8, 3d
    Mises à Jour Réglementaires Hors-Ligne .pkg (2.10):p2_10, after p2_9, 3d
    Contrôle Analytique & Libération Lot DCE (2.11)  :p2_11, after p2_10, 4d
    Chiffrement Applicatif GED AES-256-GCM (2.12)   :p2_12, after p2_11, 3d
    Dossier de Validation CSV GAMP 5 (2.13)          :p2_13, after p2_12, 3d
    Salle d'Inspection Virtuelle ANPP (2.14)         :p2_14, after p2_13, 2d
    Mode Démo Prospect Sécurisée & Protection PI (2.15):p2_15, after p2_14, 2d
    section Phase 3 : Extensions
    Vigilance (Matériovigilance & Pharmacovigilance) :p3_1, after p2_15, 5d
    Intégrations d'Entreprise SSO / LDAP / iCal      :p3_2, after p3_1, 4d
    Passerelle Officielle API ANPP                   :p3_3, after p3_2, 4d
    Packaging On-Premise & Setup Windows Server (3.5):p3_5, after p3_3, 3d
    Numérisation Directe & OCR BPF / ALCOA+ (3.6)    :p3_6, after p3_5, 3d
```

---

## Phase 1 : Socle Fondateur, GED Pharmaceutique & Parcours 360° (Priorité M)
> **Objectif stratégique :** Disposer d'une plateforme opérationnelle de bout en bout permettant de créer un produit (Princeps, Générique importé, Générique fabriqué localement), monter un dossier d'enregistrement CTD conforme au guide ANPP 2025 (procédures NI, RI, MI, NF, RF, MF) ou d'homologation DM, déposer et signer électroniquement des pièces en GED, et exporter l'archive de réversibilité.

### Jalon 1.1 : Infrastructure, Base de données & Configuration Hybride
- [x] Initialiser l'arborescence Go (`cmd/server`, `internal/{api,domain,ged,regulatory,storage,database,audit}`)
- [x] Configurer la connexion PostgreSQL via `jackc/pgx/v5` avec pool de connexions asynchrone
- [x] Écrire les migrations initiales SQL (Schémas, tables de base, contraintes d'intégrité)
- [x] Gérer la configuration hybride par variables d'environnement (`DEPLOYMENT_MODE=on-premise` ou `saas`)
- [x] Mettre en place le `StorageProvider` (Driver CAS local sur disque chiffré avec hachage SHA-256 et déduplication physique)
- [x] Valider la suite de tests unitaires du stockage CAS (`storage_test.go`)

### Jalon 1.2 : Authentification Forte, 2FA Hors-Ligne, Rôles & Audit Trail (21 CFR Part 11) — *[Terminé : RBAC 14 Perms, SoD & Console Admin]*
- [x] **Socle d'authentification et gestion des sessions BPF :**
  - [x] Implémenter le hachage sécurisé des mots de passe avec **Argon2id** (mémoire 64 Mo, 3 itérations) et politique de complexité (min. 12 car., minuscules, majuscules, chiffres, caractères spéciaux).
  - [x] Développer la gestion des sessions par **Cookies HttpOnly sécurisés** (SameSite=Strict, HTTPS) avec table de sessions PostgreSQL pour révocation instantanée.
  - [x] Développer le second facteur **TOTP (RFC 6238)** 100% hors-ligne (QR code local, Google/Microsoft Authenticator, 10 codes de secours chiffrés).
  - [x] Mettre en place le verrouillage automatique de session sur inactivité (**Idle timeout 15 min BPF**) et protection anti-brute force (5 essais = 15 min de blocage).
  - [x] Valider les suites de tests unitaires d'authentification (`password_test.go`, `totp_test.go`, `auth_handler_test.go`).
- [x] **Intégrité ALCOA+, Piste d'audit & Signature légale PDT :**
  - [x] Créer la table `audit_logs` strictement *append-only* (triggers SQL PostgreSQL interdisant `UPDATE` et `DELETE`).
  - [x] Logger automatiquement toutes les actions sensibles (connexion, consultation, téléchargement, approbation, signature, modification de rôle).
  - [x] Créer le flux de **re-authentification pour signature électronique légale du PDT** :
    - Re-saisie du mot de passe ou validation TOTP avec la déclaration solennelle obligatoire :  
      *« En qualité de Pharmacien Directeur Technique, j'atteste sur l'honneur l'exactitude, la véracité et la complétude des données du présent dossier soumis à l'ANPP conformément aux lois et réglementations en vigueur. »*
    - Scellement cryptographique par empreinte SHA-256 liant le binaire du document, l'identité du signataire, son rôle officiel, l'horodatage UTC et l'adresse IP.
- [x] **Mise en conformité PSSI, RBAC Dynamique & Console Dédiée (Sections 6.3, 7.1 & 7.2 du CDC) :**
  - [x] Définir les 10 profils utilisateurs stricts dans le domaine métier (`internal/domain/rbac.go`), incluant le profil partenaire fournisseur API pour le dépôt ASMF chiffré.
  - [x] **Modèle de Données PostgreSQL Dynamique (Migration `005_rbac_and_dynamic_permissions.sql`) :**
    - Tables `roles`, `permissions`, `role_permissions`, `user_permissions`.
    - Pré-remplissage des 14 permissions unitaires et de la matrice par défaut des 10 rôles sans perturber les données existantes.
  - [x] **Moteur RBAC Backend Go & Garde-fous BPF Inviolables :**
    - Service `RBACService` et middleware `RequirePermission(perm)` / `RequireAnyPermission(perms...)`.
    - Garde-fous réglementaires inviolables en code Go : exercice du visa PDT réservé exclusivement au DT titulaire de la décision ministérielle (1.A.7), filtre Zero-Trust bloquant le téléchargement de documents pour les admins techniques (`admin_systeme_local`, `super_admin_editeur`), et non-auto-approbation SoD par pièce (*Maker* ≠ *Checker* ≠ *Approver*).
    - Système d'invalidation instantanée par versioning de permissions (`permissions_version`) pour répercussion immédiate sur sessions actives.
    - Interception stricte de chaque endpoint API (`HTTP 403 Forbidden`) avec journalisation d'alerte automatique dans `audit_logs` (`AUDIT_SECURITY_403_BLOCKED`).
  - [x] **Console Dédiée d'Administration du Laboratoire (Section 6.3 CDC) :**
    - Interface autonome dédiée pour l'Administrateur de Laboratoire (`web/js/admin.js`, gestion collaborateurs, modification interactive de rôle, matrice dynamique des 14 permissions unitaires, 4 politiques visuelles de garde-fous BPF/PSSI, export CSV certifié).
    - Commutateur de test instantané **Dev Role Switcher** dans la barre supérieure (`POST /api/v1/auth/dev-switch`, verrouillé strictement et désactivé en production `APP_ENV=production`, cookies avec attribut `Secure` dynamique TLS/proxy).
  - [x] **Gardes de Navigation Frontend & Masquage Dynamique de l'UI (Pharma Explorer) :**
    - Route Guards frontend interceptant les accès directs non autorisés par domaine avec popups sécurisées d'interdiction.
    - Moteur de rendu conditionnel masquant les composants non autorisés (`data-perm`, `data-perm-any`, bouton signature PDT, console admin, boutons téléchargement Zero-Trust).
    - Provisionnement de 10 collaborateurs réalistes (avec profil Partenaire Fournisseur API) avec mot de passe universel `Homolog2026!Dev` pour les tests complets.
  - [x] Développer et valider la suite de tests unitaires RBAC / Zero-Trust / Session (`internal/api/rbac_test.go`).

### Jalon 1.3 : Référentiel Établissements & Produits (Conforme Guide ANPP 2025)
- [x] **Modèle et tables PostgreSQL pour les Établissements :**
  - Table `establishments` : Raison sociale, statut juridique, agrément ministériel MIPH (numéro, date d'octroi, échéance), coordonnées du Pharmacien Directeur Technique (PDT - 1.A.7) avec décision ministérielle nominative.
  - Table `manufacturing_sites` (1.H.8) : Liste exhaustive des sites intervenants, rôle (Synthèse SA, Intermédiaire, Formulateur PF, Conditionneur primaire, Conditionneur secondaire, Laboratoire de contrôle analytique), licences de fabrication (ML 1.M.S.1, 1.M.P.1) et certificats BPF/GMP (1.M.S.2, 1.M.P.2) avec dates d'échéance.
- [x] **Modèle et tables pour les Médicaments (Typologie ANPP Juillet 2025) :**
  - Table `medicines` : Dénomination commerciale, DCI, forme galénique, dosage, voie d'administration, classe pharmacothérapeutique ATC (Code OMS).
  - Classification d'origine : `princeps` (innovateur), `generique_importe`, `generique_local`.
  - Données SA / API : Présence de monographie pharmacopée (Ph. Eur.), détention d'un CEP EDQM (1.M.S.3 / 3.2.S.3) avec lettre d'accès nominative, numéro APIMF/DMF (DPSA), forme polymorphique et criticité granulométrique (1.P.4 / 3.2.S.1.3 / 3.2.S.4).
  - Données Produit Fini : Conditions de stockage (°C, humidité), durée de conservation initiale et après reconstitution/ouverture. Dossiers de lots de validation industrielle (3.2.P.3.5 / 1.P.8) pour la fabrication locale.
  - Données économiques réglementaires : Structure de prix PCSU pour fabrication locale (1.H.4) ou Attestation prix FOB visée Chambre de Commerce et dossier de Benchmark international pour l'importation (1.H.4 / 1.H.5).
  - Références administratives : N° de Décision d'Enregistrement (DE), date d'enregistrement initial, date d'échéance quinquennale.
- [x] **Modèle et tables pour les Dispositifs Médicaux :**
  - Table `medical_devices` : Dénomination, référence fabricant, classe (I, IIa, IIb, III, DMDIV), stérilité, usage unique, décision d'homologation selon le décret exécutif n° 20-324 et l'arrêté du 10 mai 2021.
- [x] Support complet des champs bilingues FR/AR (`name_fr`, `name_ar`, `inn_fr`, `inn_ar`, `presentation_fr`, `presentation_ar`).
- [x] API RESTful : CRUD établissements, sites, médicaments et DM avec filtrage et pagination.

### Jalon 1.4 : Coffre-Fort GED Pharmaceutique (Standard BPF / ALCOA+)
- [x] **Arborescence standardisée préconfigurée en 5 branches maîtresses normalisées (Section 8 du CDC) :**
  - `01_Affaires_Reglementaires` :
    - `01_01_Agrements_Etablissement` (Agréments MIPH demandeur, façonniers et sous-traitants)
    - `01_02_Decisions_Enregistrement` (DE initiales, renouvellements et avenants ministériels)
    - `01_03_Decisions_Homologation` (Décisions d'homologation DM/DMDIV)
    - `01_04_Dossiers_CTD_Reference` (Dossiers maîtres archivés et dossiers de variations)
    - `01_05_Notices_Articles_Conditionnement` (Notices bilingues FR/AR, étiquettes, maquettes à l'échelle)
    - `01_06_Correspondances_ANPP` (Courriers de compléments, notifications, accusés de réception)
  - `02_Assurance_Qualite_BPF` :
    - `02_01_Manuel_Qualite_Procedures` (Manuel qualité, procédures opératoires normalisées - POS / SOP)
    - `02_02_Certificats_BPF_ISO` (Certificats GMP fabricants SA et PF, certificats ISO 13485)
    - `02_03_Rapports_Audit_Inspections` (Rapports d'inspection ANPP, audits fournisseurs)
    - `02_04_CAPA_Deviations` (Déviations qualité et actions correctives/préventives CAPA)
  - `03_Developpement_Production` :
    - `03_01_Formules_Fabrication_DMF` (Dossiers de lot maîtres, Drug Master Files / DPSA)
    - `03_02_Methodes_Controle_Validation` (Méthodes d'analyse, transferts et validations analytiques)
    - `03_03_Etudes_Stabilite` (Protocoles et rapports de stabilité Zone IVa/IVb, temps réel et accéléré)
    - `03_04_Specifications_Matieres_PF` (Spécifications SA, excipients, articles de conditionnement, PF)
    - `03_05_Dossiers_Techniques_DM` (Fichiers techniques DM selon l'arrêté du 10 mai 2021)
  - `04_Vigilance_Post_Market` :
    - `04_01_Pharmacovigilance` (Rapports périodiques de sécurité - PSUR, fiches de notification d'effets indésirables)
    - `04_02_Materiovigilance` (Signalements d'incidents DM, fiches d'alerte)
    - `04_03_Rappels_Lots` (Procédures de retrait et dossiers d'investigation de lot)
  - `05_Contrats_Tiers` :
    - `05_01_Accords_Qualite_QTA` (Quality Technical Agreements avec façonniers et fournisseurs)
    - `05_02_Contrats_Faconnage_SousTraitance` (Contrats de fabrication, conditionnement, analyse)
    - `05_03_Certificats_Fournisseurs_APIs` (CEP EDQM, lettres d'accès APIMF, déclarations EST/OGM)
- [x] Gestion du cycle de vie documentaire (*Brouillon* → *En revue* → *En approbation* → *En vigueur* → *Obsolète*).
- [x] Gestion des versions mineures/majeures (`v0.1`, `v1.0`, `v2.0`) avec saisie obligatoire du motif de révision et traçabilité.
- [x] Mécanisme de verrouillage de document (Check-out / Check-in) pour prévenir les éditions concurrentes.
- [x] Circuit d'approbation et **Signature électronique légale du Directeur Technique** (avec re-authentification 2FA, horodatage UTC et scellement SHA-256).
- [x] Téléversement résilient par morceaux (Chunked Upload 5 Mo) et déduplication physique par hash SHA-256 via le driver CAS.
- [x] Interface utilisateur Haute Densité 'Pharma Explorer' connectée en temps réel aux APIs GED du backend.

### Jalon 1.5 : Moteur de Dossiers ANPP & Checklists Dynamiques (Guide CTD Juillet 2025)
- [x] **Générateur dynamique de dossier CTD selon les 6 procédures officielles :**
  - **`NI`** : Enregistrement Initial d’un produit Importé.
  - **`RI`** : Renouvellement de la DE d'un produit Importé.
  - **`MI`** : Modification relative à un produit Importé.
  - **`NF`** : Enregistrement Initial d’un produit Fabriqué localement.
  - **`RF`** : Renouvellement de la DE d'un produit Fabriqué localement.
  - **`MF`** : Modification relative à un produit Fabriqué localement.
- [x] **Implémentation intégrale de la nomenclature officielle du Module 1 Algérie :**
  - **Sous-module 1.A (Applicant) :** Récépissé de dépôt (1.A.1), Courrier de demande (1.A.2), Formulaire officiel paraphé/signé/cacheté PDT (1.A.3), Bordereau de versement + document bancaire / quittance + attestation de change Banque d'Algérie (1.A.4), Réponse pré-soumission + BV (1.A.5), Agrément MIPH (1.A.6), Décision d'exercice du PDT (1.A.7), Contrats exploitation/façonnage (1.A.8), Historique DE et anciens dépôts (1.A.9).
  - **Sous-module 1.H (Holder) :** Courrier (1.H.1), AMM pays d'origine (1.H.2), Certificat CPP modèle OMS (1.H.3), Structure PCSU ou attestation FOB visée Chambre de Commerce (1.H.4), Benchmark prix international (1.H.5 - obligatoire import NI/RI/MI), Approbation pays d'origine (1.H.6), Descriptif mise à jour (1.H.7), Liste des sites intervenants visée (1.H.8), Déclaration de similarité (1.H.9), Déclaration de non-modification (1.H.10 - renouvellements RI/RF), Accord transfert DE (1.H.11), Date d'implémentation pays d'origine (1.H.12).
  - **Sous-module 1.M (Manufacturers) :** Agréments et BPF API (1.M.S.1/2), Lettre d'accès / CEP API (1.M.S.3), Agrément et BPF Produit Fini (1.M.P.1/2), Étude de bioéquivalence ou justification d'exonération Biowaiver (1.M.P.3).
  - **Sous-module 1.P (Product Information) :** Textes pays d'origine RCP/Notice/Étiquette (1.P.1.1 à 1.P.1.3), Modèle Algérie visé PDT avec notice bilingue FR/AR et maquettes couleurs échelle 100% (1.P.2.1 à 1.P.2.4), Échantillons (1.P.3), Bulletins SA avec granulométrie/polymorphisme et recontrôle (1.P.4), Bulletins PF et prémix (1.P.5), Attestation correspondance lots (1.P.6), Certificat libération lot (1.P.7), **Lettre d'engagement de non-commercialisation des lots de validation** (1.P.8 - obligatoire fabrication locale NF/MF), **Lettre d'engagement suivi stabilité PF en temps réel Zone IVa/IVb** (1.P.9 - obligatoire fabrication locale NF/MF).
- [x] **Règles de complétude et Spécificités Régionales des Modules 2 à 5 :**
  - Contrôle strict de présence des Modules 2 à 5 pour les Princeps (`E` sur l'ensemble des modules).
  - Dérogation automatisée pour les Génériques : Module 1 exigé (`E`), Module 2 incorporé, Module 3 exigé (`E`), Module 4 facultatif (`F`), Module 5 centré sur la Bioéquivalence (`P`).
  - **Exigences Module 3.2.S (Substance Active) :** Intégration du CEP EDQM avec lettre d'accès nominative, contrôle obligatoire du polymorphisme cristallin (3.2.S.1.3) et de la granulométrie (3.2.S.4).
  - **Exigences Module 3.2.P (Produit Fini) :** Dépôt obligatoire des dossiers de lots industriels de validation en 3.2.P.3.5 pour la fabrication locale (NF/MF), spécifications à libération et à péremption (3.2.P.5.1).
  - **Exigences Module 3.2.R (Documentation Régionale Algérienne) :**
    - `3.2.R.1.1` : Exécution des documents de production (Master Batch Records exécutés).
    - `3.2.R.1.2` : Documents de production principaux (Formules cadres de fabrication et conditionnement).
    - `3.2.R.2` : Procédures analytiques et informations de validation sur site.
  - **Exigences Module 5 (Données Cliniques et Bioéquivalence Génériques) :**
    - Étude comparative de Biodisponibilité (BA) et Bioéquivalence (BE) in vivo en 5.3.1.2 (intervalle de confiance 90 % compris entre 80,00 % et 125,00 % sur Cmax et AUC).
    - Validation complète des méthodes bioanalytiques humaines en 5.3.1.4 (BPL/GCP).
    - Rattachement obligatoire du dossier de justification d'exonération *Biowaiver* en cas d'absence d'étude in vivo (profils de dissolution comparatifs multipoints à pH 1.2, 4.5, 6.8 et classification biopharmaceutique BCS classe I/III en 1.M.P.3 et 5.3.1.2).
- [x] Questionnaire de qualification dynamique **Dispositifs Médicaux** (génération automatique de checklist selon le décret exécutif n° 20-324 et l'arrêté du 10 mai 2021).
- [x] Liaison dynamique GED ↔ Checklist CTD/DM avec calcul du pourcentage de complétude en temps réel.
- [x] **Verrouillage légal strict :** Interdiction de passage au statut *« Validé interne / Prêt pour dépôt ANPP »* si complétude < 100% ou absence de signature électronique légale du Pharmacien Directeur Technique.

### Jalon 1.6 : Interface Web Haute Densité 'Pharma Explorer' (3 Volets, Responsive & Thème Clair)
- [x] Architecture frontend embarquée via `//go:embed` (zéro serveur Node.js ni CDN externe en production).
- [x] Layout 'Pharma Explorer' à 3 volets façon Windows Explorer Pro avec splitters redimensionnables à la souris et mémorisation :
  - **Volet gauche (Tree Explorer) :** Navigation hiérarchique dépliable (les 5 modules CTD, rubriques 1.A/1.H/1.M/1.P, chapitres DM ou branches GED) avec chevrons `▶ / ▼`, badges de procédure et compteurs de complétude dynamiques (ex: `(9/9)`, `(0/28)`).
  - **Zone centrale (Vue détaillée haute densité) :** Tableau compact (lignes de 32px), groupement par sous-module sous forme d'accordéons pliables/dépliables avec ratios de complétude, champ de recherche instantanée en temps réel et barre de pills de filtrage rapide (`Tous`, `🔴 Manquants`, `🟢 Rattachés`, `⚠️ Obligatoires [E]`).
  - **Volet droit (Volet d'aperçu contextuel - Alt+P) à double onglet intelligent :**
    - Onglet `📄 Aperçu Pièce GED` : cartouche cryptographique d'intégrité CAS SHA-256, statut de validation, horodatage UTC, métadonnées BPF et bouton de téléchargement du fichier original.
    - Onglet `📋 Fiche ANPP` : fiche légale officielle issue du Guide CTD ANPP Juillet 2025, texte bilingue, niveau d'exigence (`[E]`, `[F]`, `[P]`) et traçabilité 21 CFR Part 11.
- [x] Mode Plein Écran « 🎯 Focus » permettant d'escamoter instantanément les volets latéraux pour maximiser l'espace du tableau de checklist.
- [x] Thème Clair Pharmaceutique activé par défaut (fond blanc pur/gris perle, bleu marine réglementaire) avec bascule instantanée Mode Sombre.
- [x] Architecture Responsive à 3 paliers opérationnelle :
  - Desktop (≥ 1200px) : 3 volets avec splitters ajustables.
  - Laptop / Tablette (768px - 1199px) : 2 volets fixes et volet droit d'aperçu en tiroir latéral coulissant (*slide-over* avec backdrop).
  - Mobile (< 768px) : Menu hamburger ☰, volet gauche en *drawer* coulissant, tableau adapté et volet d'aperçu escamotable.
- [x] Interface 100% en Français institutionnel avec préservation des textes juridiques bilingues FR/AR dans les fiches réglementaires ANPP.
- [x] Barre d'adresse fil d'Ariane navigable (`📁 DOSSIERS_ANPP > NI > DOS-2026-AMOX-NI > Amoxicilline 500mg`).
- [x] Barre d'état inférieure et indicateurs KPI de complétude avec jauges colorimétriques ALCOA+.

### Jalon 1.7 : Studio de Compléments ANPP, Assistant de Soumission E-Services & Veille RDV
- [x] **Gestion des Compléments et Notifications ANPP (Migration `010_anpp_deficiency_letters_and_tracking.sql`) :**
  - [x] Enregistrement des courriers officiels ANPP (date émission, date réception décharge bureau d'ordre, analyse du délai de latence postale, numéro de référence officiel, motif).
  - [x] Découpage des questions du courrier en sous-tâches unitaires par module CTD (Module 1, 2, 3, 4, 5, DM) avec assignation et priorité.
  - [x] Moteur de compte à rebours légal multi-niveaux (Décret exécutif 20-325, 90j par défaut, 60j ou date butoir personnalisée) :
    - [x] Bandeau d'urgence visuel et badges dynamiques dans l'application (J ≤ 15 Critique, J ≤ 30 Urgent, J ≤ 60 Alerte, Dans les délais).
    - [x] Modale de supervision des échéances critiques accessible depuis le bandeau supérieur de l'application.
    - [x] Visa légal régalien du Pharmacien Directeur Technique (1.A.7 / 21 CFR Part 11) avec scellement de chaque réponse dans l'audit trail BPF.
  - [x] **Numérisation, Versement & Visualisation In-App des Scans Officiels (GED ALCOA+) :**
    - [x] Archivage cryptographique au coffre-fort numérique GED (CAS SHA-256) sous l'arborescence `01_Affaires_Reglementaires/01_06_Correspondances_ANPP`.
    - [x] Colonne dédiée « Pièce Officielle GED » dans la table des compléments avec boutons d'accès rapide `👁️ Aperçu Scan ANPP` et `📎 Joindre Scan`.
    - [x] Visualiseur universel de documents in-app (`#modal-doc-preview`) avec affichage PDF intégré, bascule plein écran `⛶ Agrandir` et téléchargement `📥`.
    - [x] Habilitations RBAC étendues garantissant le téléversement et le remplacement sans friction des pièces officielles par le Pharmacien DT.
- [x] **Assistant de Soumission E-Services ANPP (E-TASJIL & RDV PP/DM) :**
  - [x] **Calculateur des redevances & Bordereaux officiels BV1 / BV2 (Migration `011_anpp_fee_schedules_and_payment_slips.sql`) :**
    - [x] Barèmes légaux configurables selon les procédures officielles ANPP (NI, RI, MI, NF, RF, MF, DM).
    - [x] Production automatique des bordereaux de versement **BV1** (Enregistrement initial / Homologation) et **BV2** (Modifications / Renouvellements) au format HTML imprimable conforme avec calcul automatique des montants en DZD et devises étrangères.
  - [x] **Veille calendaire et Assistant Prise de Rendez-vous (Migration `012_anpp_appointments_and_regulatory_watch.sql`) :**
    - [x] Alertes proactives avant ouverture des guichets : mardi à 09h50 pour les DM (`rdvdm.anpp.dz`), mercredi à 09h50 pour les Produits Pharmaceutiques (`rdvpp.anpp.dz`).
    - [x] Fast-Fill sécurisé préparant les données du dossier (raison sociale, agrément MIPH, PDT, produit, annexe Alger/Oran/Constantine) pour réservation immédiate du créneau.
    - [x] Corpus juridique et registre de veille réglementaire avec analyse d'impact et plan de mise en conformité par le Pharmacien DT.
  - [x] **Submission Package pour E-TASJIL (`etasjil.anpp.dz`) :**
    - [x] Audit de conformité pré-dépôt bloquant : interdiction de verrouillage si pièces obligatoires manquantes, certificats expirés ou absence de signature électronique du PDT (21 CFR Part 11).
    - [x] Génération des manifestes d'intégrité SHA-256 (JSON et XML) et scellement formel du dossier de soumission.
    - [x] Fiche récapitulative de télé-saisie E-TASJIL pour saisie rapide alignée champ par champ avec les masques du portail officiel.

### Jalon 1.8 : Packaging, Déploiement & Réversibilité (Socle Phase 1 100% Validé)
- [x] **Environnement Docker & Docker-Compose de Production :**
  - [x] `Dockerfile` multi-stage durci avec binaire statique Go CGO_ENABLED=0 (`v0.8.0`), image Alpine minimale, utilisateur non-root `homolog:homolog`, santé `/health`.
  - [x] `docker-compose.yml` orchestrant l'application et la base PostgreSQL 16 Alpine avec healthcheck `pg_isready` et volumes persistants.
  - [x] Fichier `.env.production` avec durcissement PSSI (désactivation stricte du commutateur dev et du support commercial Pitch Deck `/presentation`, Cookie Secure forcé, clé JWT 64+ car., timeout 15 min BPF).
- [x] **Assistant de Premier Démarrage (Setup Wizard BPF 1.A.7) :**
  - [x] Détection automatique du statut vierge de l'instance (`GET /api/v1/setup/status`).
  - [x] Provisionnement initial de l'établissement MIPH et du compte Pharmacien DT titulaire (`POST /api/v1/setup/initialize`).
  - [x] Écran guidé d'initialisation in-app (`#screen-setup`) avec hachage Argon2id et journalisation dans la piste d'audit immuable.
  - [x] Garde-fou strict interdisant toute réinitialisation sur une instance déjà active (HTTP 409 Conflict).
- [x] **Archive Universelle Portative .sanad (Sanad Pharma) & Réversibilité ALCOA+ :**
  - [x] Spécification du conteneur d'archive universelle `SANAD_PORTABLE_ARCHIVE_V1` (flux tar.gz autonome sans vendor lock-in).
  - [x] Moteur d'export (`GET /api/v1/system/backup/export`) : sérialisation JSON des 17 tables métier (`database/`), collecte des pièces GED physiques dédupliquées (`blobs/<sha256>`), manifeste signé (`manifest.json`) et sceau d'archive global SHA-256 (`X-Sanad-Seal`).
  - [x] Moteur de restauration certifié (`POST /api/v1/system/backup/restore`) : validation d'intégrité du manifeste, contrôle systématique du hash SHA-256 de chaque document CAS avec rejet immédiat en cas d'altération (HTTP 422), réinjection transactionnelle des 17 tables et scellement dans l'audit log.
  - [x] Interface cockpit IT (`web/js/system_admin.js`) : section « Souveraineté & Réversibilité », téléchargement direct et modale de restauration (`#modal-restore-sanad`) avec barre de progression.
- [x] **Validation de la réversibilité complète :**
  - [x] Suite de tests unitaires et d'intégration validée à 100% (`backup_archive_test.go` : 5 tests réussis).
  - [x] Phase 1 du socle fondateur achevée à 100% (8/8 jalons complétés).

---

## Phase 2 : Complétude, Moteur de Variations ANPP & Efficacité (Priorité S)
> **Objectif stratégique :** Intégrer l'atelier d'élaboration documentaire collaborative BPF (Maker-Checker-Approver), les modèles maîtres ANPP/ICH, le moteur expert de modifications post-enregistrement selon la ligne directrice ANPP LD-DEPP07/V01 (Avril 2026), la gestion des redevances, la régularisation des DM, le module Sanad Corporate de gestion des agréments d'établissements MIPH (Fabrication, Importation, Distribution, Exploitation) avec passerelle Tabadol, la recherche plein texte et le multi-tenant SaaS.

### Jalon 2.1 : Atelier d'Élaboration Documentaire, Templates Maîtres & Workflow Multi-Rôles BPF (Maker-Checker-Approver) — *[Terminé : Workflow Maker-Checker, Baux ALCOA+, Signature PDT 2FA & Moteur Gating DAG 5 Phases]*
- [x] **Cartographie & Attribution Décentralisée des Responsabilités Rédactionnelles :**
  - Matrice d'affectation métier selon l'expertise (Section 7.4 du Cahier des Charges) :
    - *Affaires Réglementaires (RA)* : Module 1 complet, notices patient bilingues FR/AR (1.P.2), résumés des caractéristiques (RCP 1.P.1), maquettes, bordereaux BV1/BV2, lettres d'engagements (1.P.8, 1.P.9, 1.H.10) et dossiers de variations (LD-DEPP07/V01).
    - *Contrôle Qualité (CQ) & Stabilités* : Spécifications analytiques SA/PF (3.2.S.4, 3.2.P.5.1), protocoles et rapports de validation des méthodes d'analyse selon ICH Q2(R1) (3.2.P.5.3), bulletins d'analyse libératoires CoA (1.P.4, 1.P.5), et protocoles/rapports d'études de stabilité sous conditions climatiques Zone IVb (3.2.P.8).
    - *Recherche & Développement (R&D) / Galénique* : Justification de la formulation et développement pharmaceutique (3.2.P.2), profils de dissolution comparatifs (*f*<sub>1</sub>, *f*<sub>2</sub>) pour *Biowaiver* (1.M.P.3), et Résumé Global de la Qualité (QOS Module 2.3).
    - *Production Industrielle & Ingénierie* : Formules de fabrication unitaire et par lot (3.2.P.3.2), procédés et contrôles en cours IPC (3.2.P.3.3), protocoles et rapports de validation de procédé sur 3 lots industriels (3.2.P.3.5 / 1.P.8).
    - *Assurance Qualité (AQ)* : Rôle de relecture indépendante (*Checker*), procédures opératoires (SOP/POS), revue annuelle de la qualité (PQR), audits BPF et gestion des CAPA.
    - *Partenaires Externes (Tiers)* : Dépôt sécurisé des ASMF/DMF Substance Active (3.2.S) par les fabricants d'API et rapports d'essais cliniques/bioéquivalence (Module 5) par les CROs.
  - Assignation des sections CTD/DM à des contributeurs désignés avec dates butoirs et notifications automatiques de suivi.
- [x] **Moteur de Workflow Rédactionnel à 5 États (Maker-Checker-Approver BPF) :**
  - Cycle de vie : `À Rédiger` ➔ `En Cours` ➔ `En Revue Qualité/Checker` ➔ `Prêt pour Visa DT` ➔ `Approuvé & Scellé`.
  - Mécanisme de verrouillage collaboratif (**Check-out / Check-in**) avec bail d'expiration automatique (*TTL Lease Lock* 30 min) et verrouillage transactionnel pessimiste PostgreSQL (`SELECT ... FOR UPDATE`), interdisant l'écrasement concurrent entre Maker et Checker avec bandeau d'avertissement en lecture seule.
  - Gestion granulaire du versionnage : révisions de travail mineures incrémentales (`v0.1`, `v0.2`, `v0.3`...) jusqu'à la révision majeure officielle scellée (`v1.0`) par le PDT.
  - Circuit de revue par les pairs / AQ (*Checker*) avec annotations, demandes d'ajustements motivées et journal d'audit complet.
- [x] **Moteur de Dépendances Chronologiques, Chemin Critique & Déverrouillage Conditionnel (*Gating*) — [Jalon 2.1b Validé] :**
  - Modélisation du graphe orienté acyclique (DAG) des dépendances techniques et réglementaires CTD/DM en 5 phases successives (Matières & Méthodes ➔ Lots pilotes & CoA ➔ Stabilités Zone IVb & Bioéquivalence ➔ QOS & Notice/RCP ➔ Engagements & Visa PDT).
  - Système de verrous bloquants prévenant les erreurs de rédaction prématurée (verrouillage de la notice 1.P.2 et du RCP 1.P.1 tant que les stabilités 3.2.P.8 ne sont pas conclues ; verrouillage du QOS 2.3 tant que le Module 3 n'est pas validé) avec interception HTTP 422 `GATING_BLOCKED`.
  - **Verrou de parité linguistique synchrone FR ↔ AR (Règle bloquante GxP) :** Mécanisme de blocage technique interdisant formellement le passage du dossier au statut *« Prêt pour Visa DT »* si la notice patient en langue arabe (1.P.2.2) n'est pas au même indice de révision validé manuellement que la notice française (1.P.2.1), garantissant la stricte symétrie médico-légale exigée par l'ANPP avant toute soumission. *(Décret exécutif n° 20-324 / 20-325 Art. 12)*.
  - Horloge de suivi des épreuves temporelles incompressibles : suivi des jalons de stabilité Zone IVb (M0, M3, M6, M9, M12, M24) et alerte automatique à l'atteinte du seuil minimal légal de soumission (M6).
  - Mécanisme de propagation descendante des métadonnées critiques : injection automatique de la formule validée, de la durée de conservation et des conditions de stockage dans les modèles maîtres de Notice bilingue, RCP, étuis et formulaire 1.A.3.
  - Interface utilisateur intégrée : bandeau de progression DAG 5 phases, badges dynamiques `🔒 Verrou GxP` dans la table de checklist, cartouche d'alerte dans l'Atelier BPF et modale explicative complète avec références juridiques ANPP.
  - Qualification complète : 100% de tests unitaires et d'intégration validés (`gating_test.go`, `workflow_gating_test.go`) et validation visuelle par robot navigateur (`docs/recette_gating_jalon_2_1b.md`).
- [x] **Moteur de Rétroplanning Dynamique Inversé (*Smart Planning* ANPP) — [Jalon 2.1c Validé] :**
  - **Chemin critique inversé à 6 jalons incompressibles :** Calcul dynamique à rebours depuis la date butoir de dépôt ou l'échéance légale de renouvellement quinquennal à **J-180** (Décret exécutif 20-325 Art. 12) : Stabilités M6 Zone IVb (J-240), Revue Checker AQ & QOS 2.3 (J-150), Réservation créneau RDV E-TASJIL (J-60), Notice bilingue FR/AR & bordereaux BV1/BV2 (J-30), Visa légal 2FA du Pharmacien DT & scellement E-TASJIL (J-15), Dépôt légal officiel ANPP (J-0).
  - **Calcul fin en Jours Ouvrables Réels (Semaine Administrative et Industrielle Algérienne) :**
    - Moteur algorithmique `AddWorkingDays` adapté au droit du travail et aux spécificités administratives algériennes (Décret exécutif n° 09-244).
    - Base hebdomadaire configurable par dossier : **5 jours ouvrables par semaine** (Dimanche à Jeudi, exclusion du week-end Vendredi-Samedi conforme à l'administration ANPP/MIPH) ou **6 jours ouvrables par semaine** (Samedi à Jeudi avec astreinte qualité).
    - **Héritage automatique au niveau Établissement :** Paramètre par défaut défini au niveau de l'organisation (`organizations.working_days_per_week`, migration SQL `016`), hérité automatiquement par tout nouveau dossier avec console de mise à jour dédiée (`/api/v1/admin/organization/settings`).
  - **Intégration du Calendrier Officiel des Jours Fériés Algériens (Loi n° 63-278 modifiée par la Loi n° 23-07 du 3 mai 2023) :**
    - Tables et migrations SQL dédiées `algerian_holidays` (migrations `017` et `018`) recensant les fêtes nationales fixes (*1er Janvier, Yennayer 12 Janvier, 1er Mai, 5 Juillet fête de l'Indépendance, 1er Novembre fête de la Révolution*) et les fêtes religieuses chômées payées, incluant strictement l'extension à **trois (03) jours chômés payés pour l'Aïd El-Fitr et l'Aïd El-Adha** (Loi n° 23-07), ainsi que le 1er Moharram, Achoura et El Mawlid Ennabawi.
    - Déduction automatique des jours fériés dans l'estimation des délais incompressibles avec transparence du nombre de jours exclus et modale interactive de consultation par millésime (2026, 2027, 2028).
  - **Recommandation Réglementaire Prescriptive & Alignement en 1 Clic :**
    - Formulation contextualisée de la recommandation officielle indiquant en clair la **date butoir minimale recommandée**, le volume de jours ouvrés requis (ex: 172 jours ouvrés pour stabilités Zone IVb) et les jours fériés déduits.
    - Bouton d'action directe **`🎯 Aligner sur la Date Recommandée (JJ/MM/AAAA)`** dans le ruban de synthèse et dans le chronogramme pour recaler instantanément le calendrier critique.
  - **Intégration dans l'Assistant de Pré-Dépôt et le Reporting Officiel (Audit-Ready) :**
    - Contrôle normatif `PLAN_CRITICAL_PATH` (catégorie `CHEMIN_CRITIQUE`) dans l'Assistant de Validation Pré-Dépôt (`PreSubmissionValidationReport` / `submissions.js`).
    - Insertion du bloc de suivi du chemin critique et de la base ouvrable dans la Fiche Navette Hebdomadaire BPF (`EI-AVT-01`).
  - **Qualification & Recette Complète :** 100% de tests unitaires réussis (`smart_planning_test.go` incluant le test `TestAddWorkingDays_AlgerianHolidays`), tests d'intégration API (`smart_planning_api_test.go`), tests reporting (`templates_ei_test.go`) et recette navigateur robotisée documentée (`docs/recette_smart_planning_jalon_2_1c.md`).
- [x] **Bibliothèque de Modèles Maîtres (*Master Templates*) conformes ANPP & ICH :**
  - Bibliothèque native de canevas paramétrables : Notice patient bilingue FR/AR (1.P.2), RCP (1.P.1), Spécifications et méthodes de contrôle produit fini (ICH Q6A / 3.2.P.5), Protocoles et rapports de stabilité Zone IVb (ICH Q1A(R2) / 3.2.P.8), Résumé global de la qualité (QOS Module 2.3), Rapport de validation de procédé (3.2.P.3.5), Dossier technique DM (Arrêté du 10 mai 2021).
  - Pré-remplissage dynamique des variables documentaires depuis la base de données (nom commercial, DCI, forme galénique, dosage, titulaire, fabricant, etc.).
- [x] **Générateur Automatisé de Formulaires & Lettres d'Engagement en 1 Clic :**
  - Moteur de génération automatique instantanée de documents officiels au format PDF/A prêt pour visa PDT :
    - Lettre d'engagement de validation sur 3 premiers lots industriels de fabrication locale (1.P.8).
    - Lettre d'engagement de suivi de stabilité continue post-commercialisation en Zone IVb (1.P.9).
    - Attestation d'évaluation et de conformité par le Pharmacien Directeur Technique (1.H.10).
    - Attestation de non-modification des autres sections pour dossiers de variations (LD-DEPP07/V01).
- [x] **Cockpit de Supervision & Parapheur Électronique pour le Pharmacien Directeur Technique :**
  - **Bouton d'accès rapide & Badge temps réel :** Bouton dédié dans la barre latérale d'actions (`#act-parapheur`) avec badge violet dynamique notifiant en temps réel le nombre de sections en attente de visa réglementaire DT (`#badge-parapheur-count`).
  - **Console de pilotage & Cockpit DT (`#modal-parapheur-dt`) :** 4 cartouches KPIs temps réel consolidés (Pièces prêtes pour visa DT, Dossiers ANPP concernés, Verrous Gating actifs, Échéances imminentes &le; 30j du Smart Planning).
  - **Filtres matriciels consolidés multi-dossiers :** Sélecteurs dynamiques par dossier, par module CTD (Module 1 à 5 et DM), par pôle rédacteur (Affaires Réglementaires, Assurance Qualité, Contrôle Qualité, R&D/Production, DT), par statut de Gating GxP (déverrouillé / verrouillé), et moteur de recherche instantané.
  - **Table consolidée haute densité du Parapheur :** Vue unifiée avec statut d'exigence [E], révision courante, identité du Rédacteur (*Maker*), avis et notes d'audit du Réviseur Qualité (*Checker*), cible de dépôt Smart Planning avec compte à rebours, et statut de déverrouillage GxP.
  - **Signature électronique par lot (*Batch Signing*) 21 CFR Part 11 :**
    - Transaction atomique multi-dossiers (`POST /api/v1/parapheur/batch-approve`) avec sélection multiple par case à cocher.
    - Contrôle de ré-authentification 2FA TOTP (ou mot de passe) et engagement solennel obligatoire du Pharmacien DT (Mandat 1.A.7).
    - Garde-fou strict de Ségrégation des Fonctions (SoD BPF) empêchant l'auto-approbation même en lot.
    - Scellement cryptographique individuel SHA-256 avec passage immédiat en version `v1.0` et inscription immuable dans l'Audit Trail médico-légal (`dossier_item_reviews` et `audit_logs`).
  - **Qualification & Recette :** 100% de tests unitaires et d'intégration validés (`parapheur_test.go`), couvrant la consultation multi-dossiers, l'isolation tenant, le rejet sans engagement solennel et l'exécution batch avec SoD.

### Jalon 2.2 : Moteur Universel d'Édition Haute Fidélité & Référentiel des 28 États Documentaires BPF (Chapitre 11 du CDC) — *[Terminé : Référentiel 28 États (20 ES + 8 EI), Moteur Vectoriel 300 DPI & Scellement 2FA]*
- [x] **Architecture du Moteur d'Édition Backend Go & Formats Opposables :**
  - Architecture du moteur backend Go (`ReportingService` dans `internal/reporting`) et génération haute fidélité au format **PDF/A-1b et PDF/A-2b** (ISO 19005).
  - Système de **Filigranes Dynamiques BPF** selon l'état de cycle de vie : `BROUILLON (DRAFT)` ou `DOCUMENT DE TRAVAIL / EN COURS` (translucide), `OFFICIEL / APPROUVÉ` (vert BPF avec visa PDT), `ARCHIVÉ / PÉRIMÉ` (rouge).
  - Dispositif anti-falsification par **QR-Code cryptographique** en pied de page renvoyant vers l'URL de vérification instantanée (`https://sanad.labo.dz/verify/{sha256}`) pour contrôle mobile immédiat par l'ANPP ou auditeurs.
  - Paginage légal indélébile **`Page X sur Y`** et cartouche d'identification normalisé (raison sociale, agrément MIPH, DCI, version, horodatage UTC+1 certifié).
- [x] **Volet A : Les 20 États Réglementaires & Finaux Opposables (ES) :**
  - *Famille 1 (Dépôt & Procédures CTD / DM) :* ES-REG-01 (Bordereau de transmission 5 modules), ES-REG-02 (Formulaire 1.A.3 Médicament & Formulaire d'Homologation DM en 6 sections Décret 20-324), ES-REG-03 (Index et table des matières CTD avec SHA-256), ES-REG-03-DM (Récépissé de dépôt DM en 13 points), ES-REG-04 (Fiche de variation LD-DEPP07/V01), ES-REG-05 (Bordereau d'envoi échantillons LNCPP/ANPP calculé selon la table Fr-DCE02-F/V01).
  - *Famille 2 (Redevances & Financier Décret 21-82 & Ordonnance 21-07) :* ES-FIN-01 (Bordereau BV1 initial Médicament Trésor Public CAS 302.145 ou BV DM BNA Chéraga RIB `00100622030000064395` - 300 000 DA), ES-FIN-02 (Bordereau BV2 variations/renouvellements avec décompte Grouping PP et BV DM BNA Modification 150k DA / Renouvellement 300k DA / Transfert 100k DA), ES-FIN-03 (Fiche d'imputation et rapprochement quittance bancaire).
  - *Famille 3 (Vigilance & Compléments) :* ES-VIG-01 (Bordereau de réponse aux compléments avec compte à rebours 60j/90j), ES-VIG-02 (Fiche de préparation RDV ANPP PP/DM), ES-VIG-03 (Rapport périodique de veille et échéancier AMM J-180/90/30).
  - *Famille 4 (Qualité & Audit Trail BPF) :* ES-QUA-01 (Registre d'Audit Trail scellé ALCOA+), ES-QUA-02 (Manifeste de signature électronique Maker-Checker), ES-QUA-03 (Fiche de contrôle documentaire pré-dépôt).
  - *Famille 5 (Pilotage & Réversibilité) :* ES-DIR-01 (Dashboard exécutif du portefeuille AMM/DM), ES-EXP-01 (Procès-verbal de réversibilité archive universelle `.sanad`).
  - *Famille 6 (Contrôle de Conformité, Métrologie & Libération DCE) :* ES-DCE-01 (Certificat Officiel de Libération de Lot du Pharmacien DT avec traçabilité PF/SA/Semi-fini et validation LCQ), ES-DCE-02 (Formulaires de réception à l'importation PP Arrêté 14/02/2021 et DM Arrêté 20/02/2025), ES-DCE-03 (Exportateur automatisé des canevas journaliers Excel ANPP unifiés), ES-DCE-04 (Bordereau de composition du dossier de libération en 8 pièces PDF), MT-LCQ-01 (Template Maître Standard de Référence Secondaire ISO 17034).
- [x] **Volet B : Les 8 États Intermédiaires de Suivi d'Avancement & Pilotage Opérationnel (EI) :**
  - *Suivi de montage CTD & Gating :* EI-AVT-01 (Fiche Navette d'avancement 360° et verrous bloquants), EI-AVT-02 (Relevé des écarts et pièces manquantes Gap Analysis par département), EI-AVT-03 (Fiche d'annotation et d'arbitrage Checker / AQ lors d'un rejet).
  - *Épreuves temporelles incompressibles :* EI-CHR-01 (Fiche de suivi des stabilités Zone IVb M0 à M24 avec alerte seuil légal M6), EI-CHR-02 (Rapport d'étape bioéquivalence CRO avec suivi IC 90%).
  - *Compléments, Changes & Pipeline :* EI-VIG-01 (Fiche d'instruction des compléments et plan d'action avec jalons internes J-15/J-5), EI-CHG-01 (Fiche d'évaluation d'impact réglementaire Change Control 1-34), EI-PIP-01 (Point hebdomadaire du pipeline de soumissions pour CoDir).
- [x] **Exports Tabulaires & API Sécurisée :**
  - Exports tabulaires certifiés **Excel (XLSX) et CSV UTF-8** avec métadonnées d'audit trail (pour comptabilité, finance et analyses de portefeuille).
  - Routes REST API sécurisées (`GET /api/v1/dossiers/{id}/reports/{code}`, `POST .../seal`, `GET /api/v1/public/verify/{sha256}`).

### Jalon 2.3 : Suivi des Redevances Réglementaires, Devises & Settings Réglementaires du Tenant — *[Terminé : Architecture Découplée Tenant, Versioning Temporel ALCOA+ & Barèmes Dynamiques]*
- [x] **Settings Réglementaires & Institutionnels Découplés par Tenant (`organization_id`) :**
  - Interface dédiée au sein de la Console d'Administration (*Sanad Admin Console*) permettant la mise à jour dynamique et sécurisée des paramètres institutionnels par laboratoire, sans aucun codage en dur :
    - *Circuit Médicaments :* Mode de paiement (`FIN_PAYMENT_MODE_MEDICINE`), compte Trésor Public CAS n° 302.145 (`FIN_TREASURY_ACCOUNT_MEDICINE`), ordre des chèques certifiés (`FIN_BENEFICIARY_ORDER_MEDICINE` : *Régisseur des recettes de l'ANPP*).
    - *Circuit Dispositifs Médicaux :* Banque domiciliataire BNA Agence Al Qods Chéraga (`FIN_BANK_NAME_DM`), RIB officiel ANPP `00100622030000064395` (`FIN_BANK_RIB_DM`).
    - *Délais légaux de carence ANPP :* Délai standard 90 jours avec compte à rebours J-90 / J-60 / J-30 (`REG_DEFICIENCY_DEADLINE_STANDARD_DAYS`) et délai urgent sur mise en demeure 45 jours (`REG_DEFICIENCY_DEADLINE_URGENT_DAYS`).
  - Gestion des barèmes tarifaires configurables avec versioning temporel (`valid_from` / `valid_to`) pour garantir la reproductibilité et l'immuabilité ALCOA+ des états de sortie historiques (ES-FIN-01, ES-FIN-02) :
    - *Barèmes Médicaments Décret 21-82 :* `FEE_MEDICINE_NI_DZD` (355 000 DA), `FEE_MEDICINE_RI_DZD` (205 000 DA), `FEE_MEDICINE_MI_DZD` (115 000 DA - Mmaj).
    - *Barèmes Dispositifs Médicaux Ordonnance 21-07 Art. 31 :* `FEE_DM_HOMOLOGATION_DZD` (300 000 DA), `FEE_DM_RENEWAL_DZD` (300 000 DA), `FEE_DM_MODIFICATION_DZD` (150 000 DA), `FEE_DM_TRANSFER_DZD` (100 000 DA).
  - Paramétrage des guichets, adresses des directions spécialisées de l'ANPP (DEPP, DDM, DCE/LNCPP, DAF).
  - Workflow de validation des modifications critiques (proposition Maker par l'Admin Labo / Dir. Fin., approbation obligatoire par le Pharmacien DT avec signature électronique 2FA 21 CFR Part 11 et audit trail scellé).
  - Validation par protocole de tests d'intégration complet (`settings_test.go` : 6 tests réussis, isolation multi-tenant stricte, versioning GAMP 5 et impact dynamique sur les bordereaux BV1/BV2).
- [x] **Enregistrement et contrôle des bordereaux de versement (1.A.4), quittances bancaires et attestations de taux de change Banque d'Algérie :**
  - **Migration 024 & Traçabilité complète :** Enrichissement de `anpp_payment_slips` avec le mode de paiement, la banque domiciliataire, la date et référence de quittance, ainsi que les justificatifs GED.
  - **Attestation de taux de change Banque d'Algérie (dossiers en devises) :** Gestion des devises étrangères (EUR, USD, CHF, GBP), cours officiel Banque d'Algérie à date, référence officielle de l'attestation BA et liaison au document scanné.
  - **Moteur de concordance financière & SoD :** Rapprochement automatique entre le montant payé et le barème légal ANPP en vigueur ; visa obligatoire par le Pharmacien DT / Responsable Réglementaire (interdit aux rôles non habilités).
  - **Scellement automatique de la section 1.A.4 :** Dès validation conforme, la section `1.A.4` de la checklist CTD passe à `valide_qualite` avec rattachement de la quittance et audit trail ALCOA+.
  - **Qualification par tests automatisés :** 100% de réussite sur la suite `TestFeeAPI_Volet1A4_VerificationAndFX` (5 tests réussis couvrant le rapprochement, le rejet SoD, l'obligation du change BA sur l'importé et la conformité finale).
- [x] **Suivi des frais de pré-soumission (1.A.5) et tableau de bord consolidé des coûts d'enregistrement par produit et par an :**
  - **Migration 025 & Table Dédiée `anpp_pre_submissions` :** Persistance réglementaire de la référence d'accord ANPP, de la date de notification, du type de décision (favorable / réserves / défavorable), de la redevance (50 000 DZD), de la référence quittance Trésor, et double liaison GED (copie décision + quittance de versement).
  - **Moteur d'éligibilité réglementaire (Décret 20-325 & Guide CTD 2025) :** Exigence obligatoire pour toute nouvelle soumission (`NI`, `NF`, `MI`, `MF`) ; non applicable (`NA`) pour les renouvellements quinquennaux (`RI`, `RF`).
  - **Contrôle & Scellement de la section 1.A.5 :** Rapprochement documentaire avec visa électronique du Pharmacien Directeur Technique et passage automatique de l'item de checklist `1.A.5` en statut `valide_qualite`.
  - **Tableau de Bord Consolidé Multi-Produits & Multi-Années :**
    - 4 KPIs globaux de pilotage : Total Redevances Engagées, Total Acquitté & Justifié, Reste à Régulariser, Taux de Dossiers Soldés.
    - Vue analytique 1 : Synthèse détaillée par produit et par dossier (Pré-soumission 1.A.5, Dépôt Initial BV1, Expertises Complémentaires BV2, Variations Post-AMM).
    - Vue analytique 2 : Consolidation financière par exercice annuel.
    - Vue analytique 3 : Répartition catégorielle avec barres de progression et pourcentages.
    - Export CSV officiel conforme pour les départements Comptabilité & DAF (`/api/v1/fees/analytics/export`).
  - **Qualification complète :** 100% de succès sur la suite automatisée `TestFeeAPI_Volet1A5_PreSubmissionAndCostConsolidation` (5 tests réussis) et validation visuelle live sur le Cockpit CTD.

### Jalon 2.4 : Moteur de Variations ANPP & Reclassement Automatique (Ligne Directrice LD-DEPP07/V01) — *[Terminé : Référentiel des 34 Rubriques, Escalade Dynamique, Grouping Art. 09, Change Impact Tree & ES-REG-04]*
- [x] **Modélisation Préalable de l'Arbre de Décision (Conditions C1..Cn & Justificatifs J1..Jn) :**
  - Spécification exhaustive par rubrique de l'ensemble des conditions préalables et des justificatifs opposables avant implémentation du code.
  - Vérification contradictoire des sous-cas et de l'ordonnancement officiel de la nomenclature ANPP (ex: 7.c, 12.a-f).
- [x] **Implémentation du référentiel officiel algérien des variations :**
  - **Mmin (Modification Mineure) :** Impact minime ou nul.
  - **Mmod (Modification Modérée) :** Impact potentiel sur qualité, sécurité, efficacité.
  - **Mmaj (Modification Majeure) :** Répercussions significatives.
  *(Remplacement définitif de la nomenclature européenne Type IA/IB/II).*
- [x] **Catalogue interactif des 34 rubriques officielles de modifications :**
  - **Rubriques administratives (1 à 5) :** Dénomination commerciale PF (1), Dénomination SA/excipient/conditionnement (2), Code ATC OMS (3), Nom/adresse titulaire AMM/DPSA/fabricant/conditionneur/contrôleur (4), Suppression de sites (5).
  - **Rubriques CEP et préqualification API (6.a et 6.b) :** Fabricant approuvé ou nouveau fabricant (Mmin ou Mmod).
  - **Rubriques qualitatives Substance Active 3.2.S (7 à 16) :** Nouveau site/fabricant API (7 - Mmin/Mmod/Mmaj), Nouveau bloc/unité (8.a - Mmin), Procédé API (9 - mineur Mmod, important Mmaj), Taille de lot API (10 - Mmin/Mmod), Contrôles en cours API (11), Spécifications API (12.a-f), Procédures d'essai API (13.a-e), Conditionnement primaire SA (14), Durée de vie/recontrôle API (15), Conditions de stockage API (16).
  - **Rubriques qualitatives Produit Fini 3.2.P (17 à 34) :** Système d'aromatisation/coloration (17), Masse enrobage/capsules (18.a), Composition formes solides (19 - Mmod/Mmaj), Site de fabrication PF (20.a conditionnement secondaire Mmin, 20.b conditionnement primaire Mmin, 20.c fabrication conventionnelle Mmod), Site de contrôle PF (21.a - Mmin), Taille de lot PF (22 - x10 Mmin, >x10 Mmod), Procédé de fabrication PF (23 - Mmod), Contrôles en cours PF (24), Remplacement excipient risque EST par végétal/synthétique (25 - Mmin), Spécifications/méthodes excipient (26), Monographie pharmacopée PF (27 - Mmin), Spécifications PF (28), Procédures analytiques PF (29), Type de contenant primaire (30 - non stérile Mmod, stérile Mmaj), Composition emballage primaire (31), Durée de conservation PF (32 - Mmod), Durée après première ouverture/reconstitution (33 - Mmod), Conditions de stockage PF (34 - Mmod).
- [x] **Moteur d'évaluation des "Conditions à remplir" et Reclassement Automatique (Escalade) :**
  - Questionnaire guidé pour chaque modification sélectionnée vérifiant les critères techniques.
  - **Algorithme d'escalade :** Dès qu'une condition n'est pas satisfaite, le système reclasse immédiatement la modification (Mmin → Mmod ou Mmaj, et Mmod → Mmaj) et recalcule dynamiquement la liste des pièces justificatives obligatoires.
- [x] **Générateur du Dossier de Modification ANPP (Section 5.3 LD-DEPP07/V01) :**
  - Production automatique du **Tableau comparatif standardisé** (*État actuel approuvé vs Situation proposée*).
  - Production automatique du modèle officiel d'**Attestation formelle de non-modification des autres sections**.
  - Contrôle et agrégation des **12 pièces obligatoires exigées pour toute variation (Section 5.3 du CDC)** :
    1. Lettre de demande officielle visée par le PDT.
    2. Tableau comparatif standardisé approuvé vs proposé.
    3. Justificatif technico-réglementaire motivant le changement.
    4. Bordereau de versement de la redevance ANPP (+ quittance bancaire).
    5. Sections modifiées du dossier CTD (remplacement page à page).
    6. Liste actualisée et visée de tous les intervenants (SA, PF, conditionnement, contrôle).
    7. Attestation formelle de non-modification des autres sections.
    8. Copie de la décision d’enregistrement (DE) en vigueur.
    9. Accusés de dépôt des modifications et renouvellements en cours d'instruction.
    10. Approbation de la modification dans le pays d'origine (produits importés).
    11. Autorisations des sites et certificats BPF/BPL en vigueur.
    12. Informations "produit" révisées (RCP, notice bilingue FR/AR, étiquetage et maquettes couleurs visées PDT).
- [x] **Module de Regroupement de Modifications (*Grouping* - Article 09 de l'arrêté du 07/11/2021) :**
  - Création d'une soumission groupée pour un même produit combinant plusieurs modifications interdépendantes.
  - Calcul du niveau de criticité global du groupe (alignement sur la modification la plus sévère du groupe).
- [x] **Assistant Visuel d'Arborescence d'Impact Réglementaire (Change Impact Tree) :**
  - Graphe interactif projetant instantanément toutes les sections CTD corollaires impactées par le choix d'une des 34 rubriques (ex. changement de site API → 3.2.S, 3.2.P, 1.H.8, RCP/notice).
  - Code visuel tri-couleur : Rouge (Impact direct), Orange (Impact indirect *ripple effect*), Vert (Sections préservées candidates à l'attestation de non-modification).
  - Alimentation automatique de la fiche d'impact technique et financier pour le Comité de Contrôle des Changements (EI-CHG-01).
- [x] **Qualification & Recette :** 100% de tests unitaires et d'intégration validés (`variation_test.go`), recette visuelle sur navigateur en direct (`var01_impact_tree.png`, `var_escalation_alert.png`, `var_12_docs_modal.png`, `es04_a4_comparative_table.png`).

### Jalon 2.5 : Espace Sécurisé pour Consultants Externes & Extranet Fournisseur API (Partie Fermée ASMF)
- [ ] **Cloisonnement Étanche des Consultants Externes :**
  - Accès restreint exclusivement aux seuls dossiers CTD/DM explicitement assignés par le Responsable Réglementaire.
  - Zéro accès à la GED transverse, aux formules confidentielles ou aux autres produits du portefeuille.
  - Date d'expiration de contrat automatique révoquant les accès à l'échéance et marquage d'audit renforcé.
- [ ] **Portail Extranet Fournisseur de Substance Active (Dépôt Sécurisé ASMF / DMF) :**
  - Profil tiers `partenaire_fournisseur_api` permettant au fabricant d'API de téléverser directement la partie fermée (*Restricted Part*) du Module 3.2.S.
  - Chiffrement étanche : le contenu reste confidentiel vis-à-vis des collaborateurs du laboratoire tout en étant certifié complet et scellé par empreinte SHA-256 pour les évaluateurs de l'ANPP.
  - Tableau de bord de suivi des Accords Techniques Qualité (*Quality Technical Agreements - QTA*) avec alertes d'échéance à J-90.

### Jalon 2.6 : Procédure de Régularisation & Homologation Complète des Dispositifs Médicaux (DDM) — *[Terminé : Formulaire 6 Sections, Recevabilité 13 Points, Régularisation Transitoire & Modifications Post-Homologation]*
- [x] **Formulaire Officiel de Demande d'Homologation DM (Décret exécutif 20-324 & Arrêté du 10 mai 2021) :**
  - Intégration des 6 sections normées : Renseignements administratifs, certifications/engagements PDT, nature de la demande (Fabrication locale vs Importation avec CLV/CPP/CE/ISO 13485), caractéristiques et stérilisation, cartographie complète des fabricants/sous-traitants, partie technique et sécurité (composition %, dépistage latex/phtalates/CMR/médicament/biologique, stabilité T0-T36, gestion des risques **ISO 14971**, évaluation biologique **ISO 10993** et clinique **ISO 14155**).
  - Génération et visualisation in-app du formulaire officiel `ES-REG-02-DM`.
- [x] **Récépissé Officiel de Dépôt des Dossiers soumis à Homologation :**
  - Grille d'évaluation de la recevabilité administrative et technique en **13 points de contrôle**, attestant du dépôt physique auprès de la Direction DM de l'ANPP (gestion des 04 exemplaires électroniques obligatoires).
  - Moteur de calcul du score de conformité (13/13 complet et recevable) et scellement formel 21 CFR Part 11 par le Pharmacien Directeur Technique avec certificat SHA-256.
- [x] **Module de Régularisation des DM sans Homologation (Mesures Transitoires) :**
  - Inventaire des DM déjà commercialisés sous mesures transitoires, suivi des accusés de réception de dépôt et formalisation des déclarations quotidiennes dérogatoires (`CANEVAS-DECLARATION-DM-NON-HOMOLOGUES.xlsx`).
  - Tableau de bord de suivi des quotas trimestriels importés/distribués (répartition PCH Hôpitaux vs Réseau Officinal) et compte à rebours dynamique des échéances légales.
  - Export instantané du canevas officiel de déclaration au format Excel (.xlsx / CSV normalisé).
- [x] **Moteur de Modifications Post-Homologation (Articles 22 à 25 du Décret 20-324) :**
  - Gestion des modifications substantielles (instruction DDM et délivrance d'Avenant) vs non-substantielles (déclaration annuelle).
  - Matrice d'impact normatif ISO (ISO 13485, ISO 14971, ISO 10993, ISO 11135, ISO 11607, ISO 14155) et calcul des redevances d'avenant BNA (150 000 DA).
- [x] **Qualification & Recette Complète :** 100% de tests unitaires et d'intégration validés (`dm_test.go`, `dm_modification_test.go`), recette en direct sur navigateur vérifiée (`final_step_40.png`) et documentation de recette dédiée (`docs/recette_jalon_2_6.md`).

### Jalon 2.6bis : Système de Management de la Qualité Dispositifs Médicaux ISO 13485:2016 (MDF, Matériovigilance Décret 20-324 & Réclamations DM) — *[Terminé : MDF/DHF, Matériovigilance SLA 48h/10j/30j, Réclamations DM & CAPA VOE]*
- [x] **Dossier du Dispositif Médical (*Medical Device File - MDF / DMR / DHF*, Clauses 4.2.3 & 7.3.8) :**
  - Assemblage automatisé et versionné du dossier technique maître pour chaque famille de DM : description produit, classification, étiquetage, spécifications de fabrication, validation de procédés et stérilisation (ISO 11135 / ISO 11137), stockage, manipulation et critères de libération qualité.
  - Gestion de l'historique de conception (*DHF*) et traçabilité des vérifications/validations (V&V) avec scellement SHA-256.
- [x] **Module Matériovigilance & Signalements Réglementaires d'Urgence ANPP / CNPM (Clause 8.2.3 & Décret 20-324) :**
  - Registre standardisé des incidents et quasi-incidents de matériovigilance survenus sur le territoire national ou à l'export.
  - Horloge de surveillance légale avec alertes automatiques selon le SLA réglementaire :
    - **48 heures :** Menace grave pour la santé publique.
    - **10 jours calendaires :** Décès ou détérioration grave imprévue de l'état de santé.
    - **30 jours calendaires :** Tout autre incident technique ou dérive de performance.
  - Générateur automatique du Formulaire Officiel de Notification d'Incident DM pour la Direction DM de l'ANPP et le CNPM avec visa 2FA du Pharmacien DT.
  - Registre des Mesures Correctives de Sécurité sur le Terrain (*FSCA / FSN*) avec suivi de diffusion hospitalière et retours de lots.
- [x] **Traitement des Réclamations Spécifiques DM (*Complaint Handling*, Clause 8.2.2) :**
  - Guichet de saisie et de qualification des réclamations clients (officines, grossistes, PCH / hôpitaux) avec traçabilité du numéro de lot et du code UDI.
  - Arbre de décision réglementaire obligatoire : qualification formelle de l'impact matériovigilance avec bascule automatique vers le circuit d'urgence ANPP ou vers l'instruction technique de non-conformité.
  - Rapport d'investigation de cause racine et visa qualité.
- [x] **Maîtrise des Non-Conformités & CAPA avec Vérification d'Efficacité (*VOE*, Clauses 8.3 & 8.5) :**
  - Traitement des non-conformités de production et stérilisation (mise en quarantaine, rebut, reprise validée ou dérogation tracée).
  - Workflow CAPA intégrant l'étape normative bloquante de **Vérification d'Efficacité (VOE)** sur une période minimale d'observation (3 mois / 3 lots) avant clôture formelle 21 CFR Part 11.

### Jalon 2.7 : Module Sanad Corporate — Agréments des Établissements Pharmaceutiques (MIPH & Passerelle Tabadol)
- [x] **Espaces Dédiés & Checklists pour les 4 Catégories d'Établissements (Décret exécutif 21-82) :**
  - **Établissements de Fabrication (Arrêté du 22/09/2025) :**
    - Demande d'agrément préalable de réalisation : formulaire `eForm-MIPH-FAB-PREALABLE`, descriptif technique (plans de masse/flux, zonage ISO 5 à 8), notice d'impact environnemental, calendrier prévisionnel d'investissement.
    - Demande d'agrément d'ouverture : formulaire `eForm-MIPH-FAB-OUVERTURE`, conformité des locaux CVC/HVAC, qualification des boucles d'eau purifiée et PPI, rapports de qualification QI/QO des équipements, organigramme et SOP BPF.
    - Demande d'agrément d'ouverture en sous-traitance : formulaire `eForm-MIPH-FAB-SOUS-TRAITANCE`, contrat de façon BPF opposable, partage des responsabilités de contrôle et libération, audit qualité du façonnier.
    - Demande de décision d'exercice du Pharmacien Directeur Technique (PDT) : formulaire `eForm-MIPH-PDT`, diplôme d'État, inscription Ordre Section B < 3 mois, attestations d'expérience 3 ou 5 ans (Décret 21-82), contrat de travail CDI exclusif temps plein, casier judiciaire, engagement déontologique.
    - Demande de décision d'exercice du Pharmacien Assistant : formulaire `eForm-MIPH-ASSISTANT`, diplôme, inscription Ordre, contrat de travail sous l'autorité du PDT.
    - Moteur de qualification des modifications : *Modifications substantielles* (liste limitative légale : nouvelles formes, nouvelles lignes, réaménagement HVAC/eau PPI, transfert de site → arrêté modificatif ministériel après visite d'inspection) vs *Modifications non substantielles* (déclarations annuelles d'information).
  - **Établissements d'Importation (Arrêté du 01/10/2025) :**
    - Première demande, renouvellement quinquennal, modification du dossier.
    - Intégration du Cahier des conditions techniques à l'importation : locaux sécurisés, séparation stricte quarantaine/rejet sous clé, chambres froides (+2°C/+8°C) et zones climatisées (+15°C/+25°C) thermo-surveillées 24/7 avec alarmes et secours, procédure de libération par le PDT.
  - **Établissements de Distribution en Gros (Arrêté du 30/09/2025) :**
    - Première demande, renouvellement, modification du dossier.
    - Intégration du Cahier des charges relatif à la distribution en gros (BPDG) : aires étanches de réception/expédition, flotte de véhicules isothermes/frigorifiques équipés d'enregistreurs de température étalonnés, système informatique de traçabilité des lots et plan de rappel d'urgence.
  - **Établissements d'Exploitation (Arrêté du 01/10/2025) :**
    - Première demande, renouvellement, modification du dossier.
    - Intégration du Cahier des conditions techniques à l'exploitation : désignation du responsable de pharmacovigilance (QPPV) et système de recueil des effets indésirables, traçabilité des lots sur le marché national, contrôle préalable de la publicité et de l'information médicale par le PDT.
- [x] **Numérisation Intégrale des Formulaires Officiels en « Smart e-Forms » :**
  - Masques de saisie réactifs avec validation en temps réel des champs réglementaires (NIF, NIS, numéros d'agrément, matricules ordinaux, coordonnées GPS des sites).
  - Génération automatique en 1 clic des formulaires PDF officiels dûment renseignés conformes à la charte graphique du MIPH avec cartouches et signatures.
- [x] **Moteur de Checklists Dynamiques à 4 Niveaux d'Exigibilité :**
  - Qualification stricte des pièces justificatives : Obligatoires `[E]` (bloquantes), Conditionnelles `[C]` (activées par arbre de décision selon situation juridique ou technique), Facultatives `[F]`, Spécifiques `[S]`.
  - Tableau de bord temps réel de Gap Analysis Établissement (% de complétude globale, pièces manquantes et pièces expirées).
  - Découpage granulaire des exigences Décret 21-82 en sous-rubriques (Administratives, Techniques, DT) et volets thématiques dépliables.
  - Modale unifiée de téléversement direct et de sélection GED avec prévisualisation in-app agrandissable des pièces justificatives.
- [x] **Suivi des Validités Réglementaires & Rétroplanning des Échéances Corporate :**
  - Registre centralisé des arrêtés d'agrément et décisions d'exercice des pharmaciens.
  - Compte à rebours juridique automatique avec alertes proactives à J-180 (lancement renouvellement), J-90 (audit des pièces) et J-30 (seuil critique) avant péremption de l'agrément quinquennal.
- [x] **Assistant de Télé-Procédure pour la Plateforme Tabadol (`gate.miph.gov.dz`) :**
  - Audit de pré-soumission bloquant (vérification des quotas de fichiers, formats PDF/A 300 DPI, nomenclature de nommage ministérielle).
  - Export du **Submission Package Tabadol** (archive structurée .zip avec manifeste d'intégrité SHA-256).
  - Production du bordereau récapitulatif officiel d'accompagnement pour émargement avec décharge au bureau d'ordre central du MIPH.
- [x] **Sécurité BPF, Matrice RBAC & Déconnexion Réglementaire :**
  - Contrôle strict des permissions `MANAGE_CORPORATE_AGREMENTS` / `VIEW_CORPORATE_AGREMENTS` et intégration dans la matrice des privilèges de la console d'administration.
  - Déconnexion automatique par inactivité réglementaire BPF (15 minutes) avec modale d'avertissement et redirection sécurisée vers l'écran d'authentification.
  - 100% de conformité aux tests d'intégration API (`TestCorporateAPI_FullWorkflow`).

- [x] **Évolution Réglementaire Complémentaire Jalon 2.7bis (Harmonisation Décret 21-82 & Arrêtés 2021-2026) :**
  - Ajout de la **5ᵉ catégorie réglementaire : Établissement Pharmaceutique d'Exportation** (codes CNRC 702103 / 702106, `eForm-MIPH-EXPORTATION`, checklist et filtrage UI dédié).
  - Généralisation systématique du **Titre de propriété notarié ou contrat de bail notarié enregistré (`[E]`)** dans les checklists d'Importation (`IMP.ADM.04`), Distribution en gros (`DIS.ADM.04`), Exploitation (`EXP.ADM.04`) et Exportation (`EXT.ADM.04`).
  - Dissociation explicite dans le modal de création des deux étapes d'agrément Fabrication (*Agrément Préalable de Réalisation* vs *Agrément d'Ouverture*).
  - Alimentation complète de la base de **Veille Juridique** (`regulatory_watch_items`) avec les 9 piliers réglementaires et déduplication SQL (`Migration 032`).

### Jalon 2.8 : Moteur de Recherche Plein Texte Bilingue (PostgreSQL FTS) — *[Terminé : Extracteur pur Go PDF/DOCX/XLSX, Index GIN FR/AR & Surlignage]*
- [x] Indexation textuelle automatique des documents PDF, Word (.docx) et Excel (.xlsx) déposés en GED (`internal/ged/extractor.go` + Migration `046`).
- [x] Moteur de recherche plein texte PostgreSQL (`tsvector`/`tsquery` + index GIN) supportant les requêtes en français (lemmatisation) et en arabe, avec cloisonnement RBAC.
- [x] Surlignage dynamique des termes trouvés (`ts_headline` / `<mark class="fts-highlight">`) directement dans la vue tableau GED de *Pharma Explorer*.

### Jalon 2.9 : Console Super-Admin Éditeur & Abonnements Multi-Unités (Mode Cloud SaaS)
- [x] Interface d'administration multi-laboratoires et suivi du parc d'instances (`super_admin_editeur`).
- [x] **Modèle Compte Groupe & Abonnements (`saas_accounts` / `subscriptions`) :**
  - Création d'un Compte Groupe unique portant le contrat, le plan tarifaire (`core_rim`, `suite_eqms`, `groupe_multi`), les cycles (`trial` 14j, `monthly`, `annual`, `multi_year`), l'automate à 4 états (`active` → `grace_period` → `read_only_expired` → `suspended`), la facturation DZD avec téléversement de preuve de paiement et les quotas souples consolidés.
  - Rattachement de N **unités de production (`organizations`)** par groupe, chacune conservant son Agrément MIPH, son DT d'unité, son équipe, sa GED et son Audit Trail cloisonnés par `organization_id`.
- [x] **Accès Transverse « DT Groupe » sur toutes les bases des unités :**
  - Habilitation multi-unités (`dt_groupe_unit_access`) permettant au **DT Groupe** (`directeur_technique`) de basculer entre toutes les unités de son Groupe et de consulter/piloter de manière consolidée l'ensemble des bases, avec scellement nominatif 21 CFR Part 11 sur l'unité cible.
- [x] Provisioning d'une unité/laboratoire en un clic avec sous-domaine isolé (`<labo>.sanad.dz`) ou domaine personnalisé (`custom_domain`), relances éditeur et respect des quotas sans jamais bloquer la lecture de l'Audit Trail ni l'export `.sanad`.
- [x] Gestion des quotas de stockage par groupe/unité, suivi de consommation et verrouillage des options (`eqms_enabled`, `ai_assistant_enabled`, `fts_enabled`) avec modale de demande d'activation.

### Jalon 2.10 : Mises à Jour Réglementaires Hors-Ligne (.pkg Signés)
- [ ] Format de paquets de mise à jour réglementaire signés cryptographiquement (`.pkg`).
- [ ] Déploiement sans redémarrage des nouveaux modèles de checklists CTD ou fiches de variations émises par l'ANPP.
- [ ] Vue comparative (Diff) entre le modèle de dossier actuel et le nouveau modèle avant application validée par l'administrateur.

### Jalon 2.11 : Module de Contrôle Analytique & Libération de Lot DCE (Direction du Contrôle et de l'Expertise) — *[Terminé : Migration 055, Calculateur Fr-DCE02-F/V01, ES-REG-05 & Checklist 1er lot / LCQ]*
- [x] **Calculateur d'Échantillonnage Statistique Homologué (Norme Fr-DCE02-F/V01) :**
  - Moteur de calcul automatisé des quantités de prélèvements requises selon l'édition officielle du 01/06/2025 (10 pages) pour les 8 voies galéniques : Ophtalmique, Locale, Rectale, Nasale, Parentérale & Irrigation, Orale liquide, Orale solide (dissolution Ph. Eur. 2.9.3, désagrégation, dureté, friabilité), et Inhalation (`POST /api/v1/lot-releases/sampling-calc`).
- [x] **Traçabilité Logistique & Chaîne du Froid des Échantillons LNCPP (Bordereau ES-REG-05) :**
  - Gestion et scellement des numéros uniques de scellés inviolables apposés sur chaque colis d'échantillons.
  - Intégration et scellement des relevés de température issus des dataloggers de transport pour produits thermosensibles (+2°C à +8°C et température dirigée +15°C à +25°C) avec détection automatique d'excursion thermique.
  - Enregistrement et rapprochement de l'émargement physique du bureau d'ordre du Laboratoire National de Contrôle (LNCPP / DCE) et génération du bordereau imprimable `GET /api/v1/lot-releases/{id}/es-reg-05`.
- [x] **Générateur du Certificat Officiel de Libération de Lot du Pharmacien Directeur Technique :**
  - Attestation légale conforme BPF et à l'Arrêté du 10 mai 2021 avec traçabilité et filiation stricte : **N° lot Produit Fini (PF) ↔ N° lot Substance Active (SA) ↔ N° lot Semi-fini** (`dce_certificat_liberation_pp.docx`, `dce_canevas_certificat_liberation.docx`).
  - Intégration obligatoire du N° d'agrément d'ouverture MIPH et de la **Décision de validation du Laboratoire de Contrôle Qualité (LCQ) octroyée par l'ANPP**.
- [x] **Dossier Électronique de Libération de Lot (`dce_composition_dossier_liberation.docx`) :**
  - Gabarit officiel ANPP embarqué listant les 8 pièces PDF indispensables avec mention du premier lot commercialisé.
- [x] **Checklist intelligente 1er lot vs Routine & Référentiel LCQ :**
  - Distinction automatique dans `import_lot_releases`, `GET /api/v1/lot-releases/checklist-preview` et l'Atelier DCE (`web/js/dm.js`) entre le **1er lot commercialisé** après octroi/mise à jour de la DE/DH (exigeant les pièces permanentes : copie DE/DH, agrément d'ouverture MIPH, décision de validation LCQ) et les **lots de routine** (limités aux pièces propres au lot : certificat PDT, CoA PF/SA/semi-fini, filiation des lots).
  - Mémorisation du **N° et de la date de décision de validation LCQ** (exigée en amont lors des analyses sur site pré-enregistrement) sur `organizations` (`GET/PUT /api/v1/lot-releases/lcq-settings`) pour pré-remplissage automatique des certificats `ES-DCE-01` et bordereaux `ES-REG-05`.
- [x] **Module de Réception des Produits Importés sous Contrôle Libératoire :**
  - Fiches d'importation conformes aux arrêtés du 14/02/2021 (PP) et 20/02/2025 (DM) (`dce_reception_pp_importes.docx`, `dce_reception_dm_importes.docx`), archivées automatiquement en GED (`02_02_Certificats_BPF_ISO`).
- [x] **Générateur Natif des Canevas Officiels de Déclaration Journalière (.xlsx & .docx) :**
  - Production en un clic des classeurs Excel et Word institutionnels de l'ANPP pré-remplis et archivés en GED (`01_06_Correspondances_ANPP`) :
    - `dce_decl_journaliere_pp_dm.xlsx` (Double onglet PP et DM, ventilation Hôpital / Officine).
    - `dce_decl_journaliere_pp.xlsx` & `ddm_decl_journaliere_dm.xlsx`.
    - `dce_decl_quotidienne_pp.docx` & `dce_decl_quotidienne_dm.docx`.
    - `ddm_canevas_non_homologues.xlsx` (Régularisation DM).
- [x] **Template Maître BPF pour Standard de Référence Secondaire (`dce_template_ca_sr_secondaire.docx`) :**
  - Trame normalisée pour les LCQ embarquée et pré-remplie avec le nom du fabricant/fournisseur.

### Jalon 2.12 : Chiffrement Applicatif AES-256-GCM du Coffre-Fort GED au Repos (Modes Cloud & On-Premise) — *[Terminé : Migration 054, KEK/DEK par Tenant, Shamir 2/3 & Migration à Chaud]*
- [x] **Moteur de Chiffrement Symétrique AES-256-GCM dans le Pilote CAS (`internal/storage/`) :**
  - Chiffrement symétrique à la volée des flux entrants (`Save` / `SaveForTenant`) avec en-tête `SNDC01`, vecteur d'initialisation aléatoire (IV 96 bits) et tag d'authentification GCM (128 bits + AAD).
  - Déchiffrement à la volée des flux sortants (`Open`) réservé exclusivement aux requêtes dûment habilitées par le moteur RBAC, avec rétrocompatibilité transparente pour les anciens fichiers en clair et migration rétroactive à chaud.
  - Préservation du scellement d'intégrité ALCOA+ et de la déduplication CAS strictement partitionnée par tenant (`tenant_id`) en mode SaaS, interdisant toute fuite par confirmation d'existence de hash inter-laboratoires.
  - Opacité binaire absolue sur le disque physique (`data/storage/`) en cas de vol de support, snapshot de VM ou accès non autorisé à la machine hôte.
- [x] **Gestion des Clés en Mode Cloud SaaS Souverain (Multi-Tenant Enveloppé) :**
  - Hiérarchie d'enveloppe cryptographique (`DBEnvelopeKeyResolver` + `tenant_encryption_keys`) : Master Key d'infrastructure (`STORAGE_MASTER_KEY`) chiffrant les clés de données (`DEK`) spécifiques à chaque laboratoire (`organization_id`).
  - Étanchement mathématique complet entre laboratoires concurrents sur la même instance mutualisée.
- [x] **Gestion des Clés en Mode On-Premise (Zero-Trust Local) :**
  - Génération de la clé maîtresse et gouvernance depuis l'interface Admin/PDT (`GET/POST /api/v1/admin/security/*`).
  - Cloisonnement hermétique empêchant toute lecture par les administrateurs système IT internes ou par l'éditeur en télémaintenance.
  - Procédure de rotation de clé (*Key Rotation* `N+1` sans coupure) et séquestre à double contrôle (*Four-Eyes Principle* : **Split-Key Shamir 2 sur 3 `GF(256)`** entre PDT, DG et tiers de confiance / séquestre physique) avec vérification de reconstruction PRA.

### Jalon 2.13 : Pack de Qualification Logicielle & Dossier de Validation CSV (GAMP 5 / 21 CFR Part 11 / ISO 13485 Clause 4.1.6)
- [ ] **Dossier Documentaire Opposable de Qualification pour Audits et Inspections ANPP/MIPH & Organismes Notifiés :**
  - Rédaction des Spécifications des Besoins Utilisateur (*User Requirements Specifications - URS*) pour la GED BPF, le CTD et le SMQ Dispositifs Médicaux.
  - Spécifications Fonctionnelles (*FS*) et Spécifications de Conception (*Design Specifications - DS*).
  - Protocoles et rapports de Qualification d'Installation (*IQ*), Qualification Opérationnelle (*OQ*) et Qualification de Performance (*PQ*).
  - Matrice de Traçabilité des Exigences Réglementaires (*Requirements Traceability Matrix - RTM*) reliant chaque article réglementaire ANPP et clause ISO 13485 à son test automatisé.
  - Dossier de validation logicielle opposable au titre de la **Clause 4.1.6 d'ISO 13485:2016** (Validation des logiciels du SMQ / ISO/TR 80002-2).
  - Analyse des risques système selon la méthodologie GAMP 5 (FMEA) et politique formelle de gestion des changements (*Change Control*).

### Jalon 2.14 : Salle d'Inspection Virtuelle & Mode "Inspection ANPP" (Inspection Readiness)
- [ ] **Environnement d'Inspection Cloisonné pour Inspecteurs ANPP / Auditeurs BPF :**
  - Activation par le Pharmacien DT d'une session d'inspection temporaire (48h) avec sélection stricte des produits et lots audités.
  - Vue inspecteur épurée en lecture seule : accès direct aux pièces CTD scellées, formules de fabrication, contrôles LCQ et audit trail circonscrit.
  - Masquage étanche de tous les autres dossiers, coûts de revient/prix (PCSU, FOB) et données transverses.
  - Générateur du Pack d'Inspection en 1 Clic : export instantané d'une archive officielle chiffrée scellée SHA-256 (agréments MIPH, décisions DE/DH, SOP et certificats de libération).

### Jalon 2.15 : Mode « Démo Prospect Sécurisée » & Protection de la Propriété Intellectuelle (Avant-Vente)
- [ ] **Cloisonnement Commercial & Anti-Clonage (`DEMO_PROTECTED_MODE`) :**
  - Activation par variables d'environnement (`DEMO_PROTECTED_MODE=true`, `DEMO_PROSPECT_NAME`), désactivation forcée de `ENABLE_DEV_SWITCHER` et rotation du code d'accès `GATE_PASSCODE` par prospect.
  - Hébergement exclusif sur serveur éditeur (aucune livraison On-Premise ou binaire avant contrat signé et paiement) avec expiration automatique des accès Sandbox (7 à 14 jours).
- [ ] **Filigrane Dynamique Anti-Fuite (Watermark de Session) :**
  - Incrustation discrète mais permanente en arrière-plan du nom du prospect, de l'adresse IP et de l'horodatage UTC+1 sur tous les écrans et visionneuses PDF.
- [ ] **Mode « Démo Bridée » (Protection du Savoir-Faire Réglementaire) :**
  - Restriction à un jeu de données fictif unique (1 dossier CTD exemple, 1 demande Corporate, 1 DM), masquage de la console `Admin Lab` et des paramètres internes.
  - Désactivation des exports complets (ZIP CTD, classeurs XLSX, archive `.sanad`) et limitation de l'affichage exhaustif des matrices granulaires (checklists Décret 21-82 / 34 rubriques `LD-DEPP07/V01`).
- [ ] **Protection Technique du Frontend & Antériorité Légale :**
  - Pipeline de minification et obfuscation des scripts `web/js/*.js` sur l'instance de démonstration commerciale pour empêcher l'extraction du code et des dictionnaires réglementaires via DevTools (`F12`).
  - Dépôt d'antériorité **ONDA** (code source, checklists, UI), protection de marque **INAPI** et validation préalable d'un **NDA** (avec clause de non-rétro-ingénierie) avant tout accès Sandbox.

---

## Phase 3 : Intelligence Artificielle Réglementaire, Extensions & Écosystème (Priorité C / Fin de Développement)
> **Objectif :** Déployer le copilote d'intelligence artificielle pharmaceutique (rédaction assistée, génération de SOP et audit de cohérence), la surveillance post-marché, les interconnexions d'entreprise et l'interopérabilité directe avec l'ANPP.

### Jalon 3.1 : Copilote IA Réglementaire & Assistant Pharmaceutique Intégré
- [ ] **Infrastructure Vectorielle & Connecteur LLM Modulaire (AI-Ready Core) :**
  - Activation de l'extension `pgvector` dans PostgreSQL pour la recherche sémantique documentaire.
  - Abstraction Go `LLMProvider` supportant l'alternance transparente entre :
    - Mode Cloud Haute Performance (Gemini Pro / Claude Enterprise chiffré, sans rétention de données).
    - Mode Souverain 100% On-Premise (Ollama / vLLM local sur CPU/GPU standard de laboratoire sans fuite de données).
  - Indexation vectorielle du corpus réglementaire actualisé : Guide CTD ANPP 2025, Décrets 20-324 / 20-325, Ligne Directrice Variations LD-DEPP07/V01, Pharmacopée Européenne, BPF algériennes, Directives ICH Q1 à Q14.
- [ ] **Assistant Intelligent de Rédaction Scientifique & Réglementaire par Rubrique :**
  - Actions contextuelles intégrées à chaque rubrique CTD et fiche technique DM :
    - *Générer un premier projet (Draft v0.1)* à partir des données structurées du produit (DCI, formule, dosage, stabilité, spécifications, sites).
    - *Rédiger les sections critiques* : introductions, présentations produits, justifications scientifiques et galéniques (3.2.P.2), procédés de fabrication et contrôles en cours (3.2.P.3), protocoles et méthodes analytiques (3.2.P.5), revues de stabilités et synthèses globales QOS (Module 2.3).
    - *Reformuler et améliorer* : harmonisation en style réglementaire institutionnel ANPP.
    - *Développer une argumentation scientifique* : réponse argumentée face aux exigences techniques.
- [ ] **Générateur Automatique de Procédures Opératoires Normalisées (SOP BPF) :**
  - Canevas normé qualité BPF / GAMP 5 comprenant 7 sections maîtresses : *Objet, Domaine d'application, Définitions, Responsabilités (Ségrégation des tâches), Description détaillée du mode opératoire pas-à-pas, Documents associés et Enregistrements / Traçabilité ALCOA+*.
  - Bibliothèque de modèles pour les procédures courantes : libération de lots, gestion des déviations et CAPA, revue de stabilités, maintenance/qualification d'équipements, contrôle analytique.
- [ ] **Assistant de Vérification Réglementaire & Détection Précoce des Incohérences :**
  - Analyse croisée multi-rubriques : identification des contradictions entre la formule déclarée, les certificats d'analyse (CoA), les tailles de lot industrielles et les maquettes de notices.
  - Détection préventive des pièces obligatoires manquantes ou expirées avant soumission.
  - Proposition de corrections et suggestions d'enrichissement motivées.
- [ ] **Assistant de Traduction Médicale & Glossaire Terminologique Bilingue (FR/AR/EN) :**
  - Moteur d'aide à la traduction pharmaceutique et d'alignement terminologique alimentant et facilitant le *Verrou de parité linguistique synchrone FR ↔ AR* (règle bloquante GxP introduite en Jalon 2.1).
  - Référentiel unifié des termes pharmaceutiques en langue arabe institutionnelle (formes galéniques, voies d'administration, contre-indications, effets indésirables) conforme aux normes ANPP et aux Pharmacopées de référence.
  - Contrôle et audit de conformité sémantique synchrone entre le texte français et le volet arabe de la Notice patient (1.P.2) et du RCP (1.P.1).
- [ ] **Garde-fous ALCOA+, Souveraineté & Gouvernance « Human-in-the-Loop » :**
  - **Souveraineté & Secret Industriel (Loi 18-07) :** Module IA désactivé par défaut à l'installation. Mode Local Souverain (Ollama) prioritaire pour toute donnée propriétaire (formules galéniques, procédés de synthèse, brevets). Le mode Cloud est strictement conditionné à l'accord formel du laboratoire et cantonné aux corpus publics (Guide CTD, Pharmacopée, décrets).
  - Marqueur d'origine obligatoire sur tout texte généré (`Draft v0.1 - Suggestion IA`).
  - Interdiction absolue d'auto-approbation : le pharmacien modifie, retouche et valide obligatoirement chaque texte.
  - Traçabilité complète dans l'Audit Trail BPF (`audit_logs`) : modèle utilisé, prompt hash, utilisateur ayant déclenché et modifications apportées avant visa légal du Pharmacien Directeur Technique.

### Jalon 3.2 : Module Pharmacovigilance Complète (BPPV v2.0 — Arrêté du 10/09/2025) & Bilan de Sécurité (PSUR/PBRER) — *[Lot 1 livré : Migration 056, QPPV/RLPV, PSMF, ICSR ICH E2B(R3), SLA & ES-PV-02]*
- [x] **Gouvernance QPPV / RLPV Algérie & PSMF :** Dossier nominatif QPPV/RLPV (résidence Algérie, temps plein multinationales, formation biennale, astreinte 24/24, notif changement ≤15j, perf ≥90%, max 3 utilisateurs CNPM), PSMF structuré (7 sections, 9 Annexes A–I, Logbook 5 ans, Résumé ANPP `ES-PV-03`, dualité global/national) et rétention légale (`PSMF +5 ans`, `docs PV +10 ans post-DE`, `ICSRs permanent`).
- [x] **Registre ICSR & Interopérabilité e-Reporting CNPM (`www.cnpm.org.dz`) :** Export `ICH E2B(R3)` XML (`ISO 27953-2`, `ISO IDMP`, `UCUM`, `MedDRA`, `Null Flavors`, max 3 utilisateurs CNPM), 4 critères `ICH-E2D`, traçabilité biologiques (nom + lot obligatoires), littérature Vancouver + `C.4.r.2`, imputabilité (`OMS-UMC`, `Méthode française`, `OMS-AEFI`), anonymisation (`Loi 18-07` / `Loi 25-11`), moteur SLA (`15j/90j`, EUL `24h/7j/15j`, SUSAR `CIOMS` `7j+8j/15j` + MIPh Art. 395-396 ≤7j) et déclaration trimestrielle « Évènements zéro » (`ES-PV-02`).
- [ ] **PGR, MMR / PPG, PBRER/PSUR & DSUR :** PGR en 7 Parties selon les 3 modèles CNPM (double circuit ANPP/CNPM), MMRr/MMRs bilingues AR+FR (≥60j avant diffusion, Carte patient, Accès contrôlé, PPG prescription ≤30j & registre grossesse +3 mois), PBRER/PSUR (`ICH-E2C(R2)`, 20 sections + 7 annexes dont Annexe Algérie, périodicité 6m×2 / 12m×2 / 3 ans, DLP +70j/90j) et DSUR annuel (`ICH-E2F` MIPh).
- [ ] **Signaux, PSE, DHPC, Triangle Noir (`▼`), PASS, Biologiques & Audits PV :** Détection signaux (`IC, ROR, PRR, ADS/SDR`, notif/suivi ≤45j, SER), PSE/ESI (`≤5j ouvrables`), DHPC (AR+FR, validation CNPM), surveillance supplémentaire `▼` (seuil 01/07/2025, 5 ans, RCP/Notice), études PASS (13 points, rapport ≤12 mois), traçabilité biologiques/biosimilaires (nom + n° lot, immunogénicité), audits PV (Stratégique/Tactique/Opérationnel), inspections PV ANPP et Annexes officielles 1–5 (Fiche jaune CNPM, Fiche blanche MPVI `FI-V-24-01-CNPM`, Dossier Malade, Formulaire MIPh).
- [x] Suivi des enquêtes de lot et gestion des rappels/retraits 24h ordonnés par l'ANPP ou initiés par le laboratoire (`lot_recalls`, Migration `040`).

### Jalon 3.3 : Intégrations d'Entreprise
- [ ] Authentification unique SSO d'entreprise (SAML 2.0 / OpenID Connect) et synchronisation d'annuaire LDAP / Active Directory.
- [ ] Flux de calendrier réglementaire iCal (synchronisation Outlook/Google Calendar des dates d'échéance ANPP et des renouvellements).

### Jalon 3.4 : Passerelle Officielle API ANPP (Télétransmission Directe M2M)
- [ ] Connecteur d'interopérabilité API (`internal/anpp`) dès publication des spécifications techniques de télé-procédure ou webhook par l'ANPP.
- [ ] Télétransmission automatisée sécurisée des paquets de soumission CTD scellés (Submission Packages) avec accusé de réception cryptographique.
- [ ] Synchronisation bidirectionnelle du statut d'instruction en temps réel entre E-TASJIL et Sanad Pharma.

### Jalon 3.5 : Packaging Déploiement On-Premise « Clé en Main » (Installeur Windows Server / Setup .exe Style Office)
- [ ] **Installeur Graphique Monolithique Autonome (`Setup_SanadPharma_Server.exe`) :**
  - Package tout-en-un (Inno Setup / NSIS) compressant le binaire Go, l'interface Web statique, les polices arabes/françaises et les scripts d'amorçage.
  - Assistant d'installation graphique pas-à-pas (Wizard) ergonomique inspiré de la suite Microsoft Office (acceptation des licences GAMP 5 / BPF, choix du répertoire cible `C:\Program Files\Sanad Pharma`).
- [ ] **Déploiement Automatisé en tant que Service Windows (24h/24, 7j/7) :**
  - Enregistrement automatique comme Service Windows natif d'arrière-plan (`sc.exe` / API SCM) avec redémarrage automatique en cas de panne ou de reboot du serveur hôte.
  - Exécution permanente en arrière-plan sans session utilisateur ouverte requise (sous compte de service dédié ou `NT AUTHORITY\SYSTEM`).
- [ ] **Configuration Réseau, Pare-feu & Certificats SSL Locaux :**
  - Déclaration automatique des règles de flux dans le Pare-feu Windows Server (`netsh advfirewall` / PowerShell) pour ouvrir les ports 8090 / 443 sur le réseau local d'entreprise.
  - Assistant de génération ou d'importation de certificats TLS d'entreprise pour accès HTTPS sécurisé sur le réseau local / VPN du laboratoire (`https://sanad.monlabo.dz`).
- [ ] **Raccordement Base de Données & Mode Déploiement Silencieux DSI :**
  - Assistant de raccordement guidé à l'instance PostgreSQL d'entreprise (ou initialisation locale automatisée).
  - Support des paramètres d'installation silencieuse sans interface (`/SILENT`, `/VERYSILENT`) pour télédistribution par la DSI (GPO / SCCM / Intune).

### Jalon 3.6 : Numérisation Directe des Documents, Capture Caméra & OCR BPF / ALCOA+
- [ ] **Module de Configuration Multi-Sources Adaptable (Cockpit Paramètres GED & Scanners) :**
  - Interface dédiée d'administration permettant de configurer et basculer entre les différentes sources matérielles du laboratoire :
    - *Mode Scanner USB Individuel* : Détection automatique des pilotes TWAIN / WIA locaux via agent léger d'arrière-plan ou API WebUSB/WebHID.
    - *Mode Scanner Réseau & Copieur Centralisé* : Configuration des adresses IP / Hostname, protocoles eSCL / AirScan / WSD / TWAIN Direct, ports et authentification LDAP/locale.
    - *Mode Répertoire Surveillé (« Hot Folder »)* : Paramétrage du chemin réseau UNC (ex: `\\serveur-labo\scans_anpp\`), fréquence de scrutation et politique d'archivage post-ingestion.
    - *Mode Capture Caméra / Mobile* : Sélection de la caméra (webcam de bureau, caméra haute définition, smartphone).
  - Profils de numérisation prédéfinis par type de document :
    - *Profil Pièces CTD / Rapports d'expertise* : 300 DPI, niveaux de gris ou couleur, compression PDF/A-1b avec OCR textuel complet.
    - *Profil Quittances & Récépissés ANPP* : 200/300 DPI, fort contraste noir & blanc, optimisation de lisibilité des tampons humides et timbres fiscaux.
- [ ] **Connecteur de Numérisation Réseau Directe & Matérielle (eSCL / AirScan / TWAIN Direct) :**
  - Communication native avec les scanners réseau et photocopieurs multifonctions d'entreprise (HP, Canon, Epson, Xerox, Fujitsu ADF) sans pilote client lourd.
  - Support de l'ingestion par dossier surveillé (« Hot Folder ») avec détection et aspiration automatique des nouveaux scans déposés par les équipes réglementaires.
- [ ] **Module de Capture Haute Résolution par Caméra / Mobile (WebRTC) :**
  - Détection automatique des contours du document, correction de perspective (deskewing) et optimisation du contraste (noir & blanc / nuances de gris).
  - Idéal pour la numérisation d'urgence des quittances de redevance, bordereaux bancaires et récépissés ANPP.
- [ ] **Traitement Qualité BPF, Scellement SHA-256 & OCR Intégré :**
  - Reconnaissance optique de caractères (OCR) automatique pour générer des fichiers **PDF/A-1b / PDF/A-2b avec couche texte interrogeable** (exigé pour la télé-soumission e-Services ANPP).
  - Lecture automatique des QR codes et codes-barres (numéros de quittances BV1/BV2, références de rendez-vous ANPP) pour classement automatique dans les pièces `1.A.4`, `1.A.5` ou `DM.A`.
  - Calcul de l'empreinte cryptographique SHA-256 à la volée dès la numérisation avec horodatage certifié et enregistrement direct dans le coffre-fort CAS conforme ALCOA+.
- [ ] **Interface Utilisateur Intégrée au Cockpit :**
  - Boutons « 📠 Numériser » et « 📷 Capturer » intégrés directement dans la modale de rattachement de documents aux exigences CTD/DM et dans le coffre-fort GED.
  - Visionneuse de validation pré-dépôt avec rotation, découpage, réordonnancement des pages et prévisualisation avant versement officiel.

### Jalon 3.7 : Option Commerciale & Modulaire « Sanad eQMS » (Déviations, CAPA, Change Control BPF, Audits & Formations)
- [ ] **Architecture Multi-Tenant & Feature Flag Optionnel (`eqms_enabled`) :**
  - Migration SQL dédiée créant les tables `eqms_deviations`, `eqms_capas`, `eqms_capa_actions`, `eqms_change_controls`, `eqms_audits`, `eqms_audit_findings`, `eqms_complaints` et `eqms_training_records`.
  - Paramètre d'activation par établissement dans `organizations` / `tenant_regulatory_settings` et middleware de gating `/api/v1/eqms/*` + affichage conditionnel dans le cockpit.
- [ ] **Gestion des Déviations & CAPA (avec VOE) :**
  - Déclaration d'écart (Mineur / Majeur / Critique), confinement produit/lot, ateliers d'analyse causes racines (5 Pourquoi / Ishikawa) et clôture signée AQ/DT (ou assistant habilité `02_`).
  - Plans CAPA multi-départements liés aux déviations, audits ou lettres d'observation ANPP, avec étape bloquante de **Vérification d'Efficacité (VOE)**.
- [ ] **Change Control Interne BPF & Passerelle Native vers `Sanad Variations` (`LD-DEPP07/V01`) :**
  - Workflow d'évaluation d'impact multi-pôles (AQ, CQ, Production, AR) avec analyse de risque ICH Q9.
  - Génération automatique en 1 clic d'une variation ANPP (`Mmin` / `Mmod` / `Mmaj`) ou d'une modification DM (`Décret 20-324`) dès qu'un impact réglementaire est qualifié.
- [ ] **Audits BPF / Fournisseurs, Réclamations & Formations SOP :**
  - Programme annuel d'audits internes et fournisseurs (`1.H.8`), gestion des constats et ouverture directe de CAPA.
  - Registre des réclamations qualité et déclenchement automatique des formations/lectures lors de la mise en vigueur d'une SOP dans le coffre-fort GED.
- [ ] **Qualification OQ/PQ & Tests Automatisés :**
  - Suite de tests Go d'intégration (`eqms_test.go`) couvrant le gating multi-tenant, la SoD, la passerelle Change Control → Variations et la piste d'audit ALCOA+.
  - Ajout du module eQMS dans `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`.

### Jalon 3.8 : Option Commerciale & Modulaire « Sanad WMS/ERP Pharmaceutique GxP » (Gestion des Stocks, Chaîne du Froid, Psychotropes & Fabrication eBMR)
- [ ] **Jalon 3.8.1 — Socle SQL, Feature Flag Optionnel (`ENABLE_STOCK_MODULE` / `stock_enabled`) & RBAC :**
  - Migration SQL dédiée créant les tables `stock_warehouses`, `stock_locations`, `stock_items`, `stock_lots`, `stock_containers` (`SSCC` / Fût / Colis), `stock_serial_units` (GS1 AI `21`), `lot_genealogy`, `stock_movements`, `stock_temperature_logs`, `stock_temp_excursions` et le référentiel des **69 wilayas**.
  - Rôles dédiés (`magasinier_gmp`, `analyste_cq`) et permissions unitaires (`STOCK_VIEW`, `STOCK_OPERATE`, `STOCK_CQ`, `STOCK_DISPENSE`, `STOCK_RELEASE_PDT`) avec gating `/api/v1/stock/*` (HTTP `403` si désactivé) et seed minimal des zones types uniquement (`15–25°C`, `2–8°C`, `Quarantaine`, `Rejets`, `Échantillothèque CQ`, `Coffre Psychotropes`).
- [ ] **Jalon 3.8.2 — Moteur WMS, FEFO, Psychotropes (Décret 19-379), Sondes T°C & GS1 DataMatrix :**
  - Réception en `QUARANTAINE` (contenants SSCC obligatoires pour MP/AC/Psychotropes, optionnels pour PF/DM non sérialisés), Put-away dirigé, allocation **FEFO** + règle *Shelf-life* résiduel client, retours en `QUARANTAINE_RETOUR`, job automatique `Retest Date` / `EXPIRÉ`.
  - Workflow **Maker-Checker 21 CFR Part 11** en 2 étapes sur les psychotropes/stupéfiants (`EN_ATTENTE_VISA_PSYCHOTROPE`), tolérance zéro sur les écarts et registre officiel entries/sorties.
  - Parseur natif **GS1 DataMatrix** `(01)/(10)/(17)/(21)` + agrégation SSCC ; import CSV/JSON/manuel des relevés T°C avec blocage automatique `BLOQUÉ_EXCURSION`.
- [ ] **Jalon 3.8.3 — Contrôle Qualité ($\sqrt{n}+1$, CoA) & Atelier Fabrication (BOM, Pesée & Vide de Ligne eBMR) :**
  - Plans d'échantillonnage dynamiques ($\sqrt{n}+1$), déduction vers `ECHANTILLOTHEQUE_CQ` et génération du CoA produit fini.
  - Nomenclatures (BOM) versionnées, **correction de charge** titre/humidité, centrale de pesée logicielle (scan contenant + tolérances min/max + réconciliation des rendements) et checklist signée de **Vide de Ligne (*Line Clearance*)**.
- [ ] **Jalon 3.8.4 — Intégrations SANAD (`lot_releases` / `lot_recalls`), ZPL/PDF Bilingue, UI 3 Volets & Qualification OQ/PQ :**
  - Connexion à `lot_releases` (DCE), API/programmes prévisionnels MIPH et `lot_recalls` (gel 24h `BLOQUÉ_RAPPEL` + **Simulation de Rappel *Mock Recall*** sur généalogie complète).
  - Impressions PDF navigateur + export `.zpl` d'étiquettes de statut, documents bilingues FR/AR (sans TAP), interface 3 volets `web/js/stock.js` conforme `AGENTS.md` (zéro boîte native, modales déplaçables/redimensionnables), tests Go et fiches OQ/PQ dans `docs/validation/PROTOCOLE_QUALIFICATION_OQ_PQ_SANAD.md`.

### Jalon 2.14 : Couverture Complète des 19 Guidelines ANPP & Gabarits Officiels (Phases 1 à 5) ✅
- [x] **25 Gabarits Officiels ANPP (`.docx` & `.xlsx`) Embarqués & Pré-remplis :**
  - Couverture 100 % des téléchargements DEPP (9 `.docx` incluant `Pré-soumission`, `Structure Prix`, `Récépissé PP`), DDM (8 fichiers incluant `BV Homologation 300 000 DA` et `Décl. Journalière DM`), DCE (10 fichiers) et DVTIV (`Base PDT/QPPV` avec barré `<w:strike/>`, PSMF depuis GED, anti-orphelins `<w:keepNext/>` et pré-rattachement automatique `EXP.PV.01`).
- [x] **Phase 1 — Stockage Complet des 19 PDF Guidelines ANPP en Base (`Migration 038`) :**
  - Table normalisée `regulatory_watch_documents` (`BYTEA` + SHA-256), consultation hors-ligne `GET /api/v1/regulatory-watch/{itemId}/pdf` et bouton `📄 PDF` dans la Veille Juridique.
- [x] **Phase 2 — Parcours Confiance Réglementaire *Reliance* (`Migration 039`) :**
  - Support *Reliance* sur Dossiers CTD (`PUT /api/v1/dossiers/{id}/reliance`) et Lots DCE (`is_reliance_lab`, `EDQM`/`EMA`/`FDA`/`OMS`).
- [x] **Phase 3 — Module Rappel de Lots & Retraits 24h (`Migration 040`) :**
  - Registre `lot_recalls`, contrôle SLA 24h (`notify-anpp`), exercice à blanc annuel et clôture avec PV archivé automatiquement en GED (`04_03_Rappels_Lots`).
- [x] **Phase 4 — Inspections Réglementaires `LD-DVIV04/V01` & Écarts BPF / CAPA (`Migration 041`) :**
  - Registre `inspection_findings` (`CRITIQUE`, `MAJEUR`, `AUTRE`), plan CAPA et clôture archivée en GED (`02_04_CAPA_Deviations`).
- [x] **Phase 5 — Statuts DE/DH (`suspendu`/`retire_*`/`refuse`) & Blocage Contournable PDT (`Migration 041`) :**
  - Blocage `HTTP 409` sur libération de lot DCE pour produit non `actif`, contournable exclusivement par le PDT avec motif tracé (`pdt_override_reason`).

---

## Guide d'avancement et métriques de suivi

| Indicateur clé | Objectif Phase 1 | État actuel | Conformité réglementaire |
|---|---|---|---|
| **Spécifications fonctionnelles validées** | 100 % | 100 % ([`cahier_des_charges.md`](file:///c:/dev/homolog/docs/cahier_des_charges.md) v1.0 - 13 Domaines) | Aligné Guide CTD ANPP 2025, LD Modifications 2026, Agréments MIPH 2025, États de Sortie & Copilote IA ✅ |
| **Jalons Phase 1 complétés** | 8 / 8 jalons | 8 / 8 jalons complétés (100 %) (Jalons 1.1, 1.2, 1.3, 1.4, 1.5, 1.6, 1.7 & 1.8 ✅) | Phase 1 validée à 100% : socle souverain, GED BPF, compléments ANPP, BV1/BV2 et réversibilité .sanad ✅ |
| **Jalons Phase 2 complétés** | 15 jalons | 7 / 15 jalons complétés (Jalons 2.1, 2.2, 2.3, 2.4, 2.7, 2.11 & 2.14 ✅) | Atelier BPF, Moteur Édition, Paramétrage Tenant, Variations, Corporate, DCE/DDM/DEPP & 19 Guidelines ANPP ✅ |
| **Couverture des tests automatisés** | > 80 % sur le domaine métier & audit | Tests unitaires stockage CAS, Auth, Produits, Variations & Corporate validés (100%) | Argon2id, TOTP, Sessions, CAS, RBAC, Variations & Agréments conformes BPF ✅ |
| **Conformité BPF / ALCOA+** | Validée sur audit trail, GED et signatures | Implémentée (Triggers immuabilité + CAS SHA-256 + Sceau d'archive + Timeout 15 min) | Scellement cryptographique, rôles et déconnexion réglementaire validés ✅ |
| **Agréments Établissements MIPH** | Conforme Décret 21-82 & Arrêtés sept/oct 2025 | Implémenté & Validé (Jalon 2.7) : 4 catégories, Smart e-Forms, Checklists [E]/[C]/[F]/[S], Volets granulaires, Upload direct, Package Tabadol, Bordereau MIPH & RBAC Dédié | Terminé & Validé (Jalon 2.7) ✅ |
| **Nomenclature des Variations** | Conforme LD-DEPP07/V01 | Modélisée (34 rubriques Mmin/Mmod/Mmaj) | Reclassement dynamique & Grouping intégrés ✅ |
| **États de Sortie & Reporting BPF** | Conforme Chapitre 11 CDC, Décret 21-82 & Ordonnance 21-07 | 28 états spécifiés (20 états réglementaires finaux couvrant CTD DEPP, Dispositifs Médicaux DDM et Contrôle Libératoire DCE + 8 états intermédiaires) | QR-code d'intégrité, PDF/A, XLSX/CSV, filigranes dynamiques & ALCOA+ ✅ |
| **Qualification & Validation CSV** | Conforme GAMP 5 & 21 CFR Part 11 | Intégré à la roadmap (Jalon 2.13 - Pack URS, FS, IQ/OQ/PQ, RTM) | Livrable opposable pour inspections ANPP / BPF ⏳ |
| **Copilote IA Réglementaire (Phase 3)** | Spécifié (RAG pgvector, SOP, Rédaction & Audit) | Consigné au CDC (Chapitre 12) & Architecture AI-Ready | 100% Souverain / Cloud sécurisé, Human-in-the-Loop & Traçabilité ALCOA+ ⏳ |

---

## Main Courante Réglementaire (Matrice de Suivi Législatif & Technique)

*(Survolez chaque référence dans les tableaux compacts pour afficher son intitulé officiel complet).*

| Pilier | Textes de Référence (Intitulé complet au survol) | Statut Applicatif | Jalon / Module Associé |
|---|---|---|---|
| **1. Gouvernance** | <abbr title="Loi n° 18-11 du 2 juillet 2018 relative à la santé (JORADP n° 46)">Loi n° 18-11</abbr>, <abbr title="Ordonnance n° 20-02 du 30 août 2020 modifiant et complétant la loi n° 18-11 relative à la santé">Ord. 20-02</abbr>, <abbr title="Décret exécutif n° 19-190 du 3 juillet 2019 fixant les missions, l'organisation et le fonctionnement de l'Agence nationale des produits pharmaceutiques">Décret 19-190</abbr>, <abbr title="Décret exécutif n° 20-271 du 29 septembre 2020 fixant les attributions du ministre de l'industrie pharmaceutique">Décret 20-271</abbr> | Intégré ✅ | Socle & Référentiel (`Jalon 1.3`) |
| **2. Établissements** | <abbr title="Décret exécutif n° 21-82 du 23 février 2021 relatif aux établissements pharmaceutiques et aux conditions de leur agrément">Décret exécutif n° 21-82</abbr> + <abbr title="Arrêtés des 22/06/2021 (PDT Fabrication), 05/10/2021 (Distribution BPDG), 14 & 30/11/2021 (Exploitation & PDT), 20/12/2021 & 17/09/2022 (Importation)">Arrêtés 2021-2022</abbr> + <abbr title="Arrêté du 22/09/2025 (Fabrication en 2 étapes), Arrêté du 30/09/2025 (Distribution), Arrêtés du 01/10/2025 (Exploitation & Importation)">Refonte 2025/2026</abbr> | Intégré (5 catégories dont Exportation & Fiche DVTIV PDT/QPPV liée à `EXP.PV.01`) ✅ | Sanad Corporate & DVTIV (`Jalon 2.7 / 2.7bis / 2.14`) |
| **3. Médicaments** | <abbr title="Décret exécutif n° 20-325 du 22 novembre 2020 relatif aux modalités d'enregistrement des produits pharmaceutiques">Décret n° 20-325</abbr>, <abbr title="Arrêté du 27 décembre 2020 fixant la composition du dossier d'enregistrement des médicaments à usage de la médecine humaine (format CTD)">Arrêté CTD 27/12/2020</abbr>, <abbr title="Guide pour la soumission du Dossier Technique Commun (CTD) DEPP/ANPP (juillet 2025)">Guide CTD 2025</abbr>, <abbr title="Ligne directrice relative aux modifications des décisions d'enregistrement des produits pharmaceutiques (LD-DEPP07/V01 - avril 2026)">LD-DEPP07/V01</abbr> | Intégré (9 formulaires DEPP `.docx`, Parcours *Reliance* & Statuts DE) ✅ | CTD Studio, Variations & Reliance (`Jalon 1.5 / 2.4 / 2.14`) |
| **4. Dispositifs Médicaux** | <abbr title="Décret exécutif n° 20-324 du 22 novembre 2020 relatif aux modalités d'homologation des dispositifs médicaux à usage de la médecine humaine">Décret n° 20-324</abbr>, <abbr title="Arrêté du 10 mai 2021 fixant la composition du dossier technique d'homologation des dispositifs médicaux à usage de la médecine humaine">Arrêté 10/05/2021</abbr>, <abbr title="Arrêté du 23 juin 2021 fixant les modalités de modification de la décision d'homologation des dispositifs médicaux">Arrêté 23/06/2021</abbr> | Intégré (8 gabarits DDM `.docx`/`.xlsx`, Lots DCE & Gating DH suspendue) ✅ | Régularisation, Homologation DM & DCE (`Jalon 2.6 / 2.11 / 2.14`) |
| **5. Bonnes Pratiques** | <abbr title="Décret exécutif n° 22-247 du 26 juin 2022 fixant les règles de bonnes pratiques de fabrication des produits pharmaceutiques à usage de la médecine humaine">Décret n° 22-247 (BPF)</abbr>, <abbr title="Cahier des charges des Bonnes Pratiques de Distribution en Gros annexé à l'arrêté du 5 octobre 2021">BPDG (05/10/2021)</abbr>, <abbr title="Ligne Directrice ANPP LD-DVIV04/V01 relative aux inspections réglementaires et classification des écarts BPF">LD-DVIV04/V01</abbr>, BPL, BPC | Intégré (GED, Inspections & CAPA `Critique/Majeur/Autre` archivés `02_04`) ✅ | GED Coffre-Fort & Inspections CAPA (`Jalon 1.4 / 2.1 / 2.14`) |
| **6. Prix & Économie** | <abbr title="Décret exécutif n° 20-326 du 22 novembre 2020 et Décret exécutif n° 23-105 du 7 mars 2023 relatifs au Comité économique intersectoriel des médicaments">Décrets 20-326 / 23-105</abbr>, <abbr title="Décret exécutif n° 98-44 du 1er février 1998 fixant les marges plafonds applicables à la production, au conditionnement et à la distribution des médicaments">Décret n° 98-44</abbr> | Intégré (Module Finance, Redevances & Structure de prix DEPP) ✅ | Redevances & Pricing (`Jalon 2.3 / 2.14`) |
| **7. Vigilance & Stocks** | <abbr title="Décret exécutif n° 98-43 du 1er février 1998 portant création du centre national de pharmacovigilance et de matériovigilance">Décret n° 98-43</abbr>, <abbr title="Arrêté interministériel du 10 septembre 2025 portant Guide Algérien des Bonnes Pratiques de Pharmacovigilance v2.0 (Décembre 2025) & Loi n° 18-11 art. 177, 207, 395, 396">BPPV v2.0 (10/09/2025)</abbr>, <abbr title="Loi n° 04-18 du 25 décembre 2004, Décret exécutif n° 19-379 du 31 décembre 2019 et Décret exécutif n° 24-112 du 13 mars 2024 relatifs aux stupéfiants et psychotropes">Loi 04-18 / Décret 24-112</abbr>, <abbr title="Guides ANPP Rappel de lots & Retrait PP/DM non conformes (délai 24h)">Rappel 24h</abbr> | Socle intégré (DVTIV PDT/QPPV + PSMF, Rappels 24h & Veille BPPV v2) ✅ · Module PV complet spécifié (`Jalon 3.2`) | Veille, DVTIV, Rappels 24h & `Jalon 3.2` (`14.3`) |
| **8. Redevances ANPP** | <abbr title="Décret exécutif n° 21-551 du 30 décembre 2021 fixant les modalités de recouvrement et d'affectation du produit de la redevance des produits pharmaceutiques et des dispositifs médicaux">Décret n° 21-551</abbr> & <abbr title="Arrêté interministériel Finances / MIPH fixant le barème des redevances d'expertise, d'enregistrement, d'homologation et d'agrément">Barème Finances/MIPH</abbr> | Intégré (BV1/BV2 + BV Homologation/Modif/Renouv/Transfert DM en GED) ✅ | Redevances & Bordereaux (`Jalon 1.7 / 2.3 / 2.14`) |
| **9. Data Integrity & CSV** | <abbr title="Loi n° 15-04 du 1er février 2015 fixant les règles générales relatives à la signature et à la certification électroniques">Loi 15-04</abbr>, <abbr title="Loi n° 18-07 du 10 juin 2018 modifiée et complétée par la Loi n° 25-11 relative à la protection des données à caractère personnel">Loi 18-07 / Loi 25-11</abbr>, 21 CFR Part 11, EU Annexe 11, GAMP 5, ALCOA+ | Intégré ✅ | Audit Trail SHA-256, 2FA & OQ/PQ (`Jalon 1.2 / 2.13`) |
| **10. Guidelines ANPP (19/19)** | <abbr title="Ensemble des 19 Lignes Directrices publiées sur anpp.dz/fr/guidelines/ : BPPV v2, BPDG, LD-DVIV04/V01, Écarts BPF, Rappel 24h, Reliance (Enreg/Labo/BPF/PV), Bioéquivalence, RCP/Notice, Refus/Retrait DE">19 Guidelines ANPP (`anpp.dz`)</abbr> | Intégré (19 PDF stockés en base `BYTEA` + SHA-256 & 5 phases workflows) ✅ | Veille PDF Hors-ligne & Jalon `2.14` (`Migrations 038-041`) |

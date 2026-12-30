# PROTOCOLE DE QUALIFICATION OPÉRATIONNELLE ET DE PERFORMANCE (OQ / PQ)
## CAHIER DE TESTS DE RECETTE UTILISATEUR & DE CONFORMITÉ 21 CFR PART 11 / GAMP 5
### SYSTÈME INFORMATISÉ PHARMACEUTIQUE : SANAD PHARMA (v2.5)

---

| **Document ID** | **VAL-SANAD-OQ-PQ-2026-001** |
| :--- | :--- |
| **Statut** | **Approuvé pour Exécution (Ready for UAT Execution)** |
| **Version** | **2.5.0** |
| **Date d'Émission** | **24 Novembre 2026** |
| **Destinataire** | **Prestataire Externe de Validation Logicielle / Auditeur Tiers** |
| **Référentiels Réglementaires** | **FDA 21 CFR Part 11, EU GMP Annexe 11, GAMP 5 Catégorie 4/5, Décrets ANPP / MIPH (Algérie)** |
| **Principe d'Intégrité des Données**| **ALCOA+ (Attributable, Legible, Contemporaneous, Original, Accurate + Complete, Consistent, Enduring, Available)** |

> [!IMPORTANT]
> **Directive de maintenance documentaire permanente :**
> Conformément au plan d'assurance qualité logicielle (GxP / CSV), ce protocole de validation doit être **obligatoirement et systématiquement mis à jour** lors de chaque ajout fonctionnel, refonte d'écran (UI), modification de workflow ou évolution réglementaire. Aucune version logicielle ne peut être déclarée « Qualifiée pour Usage en Production » sans alignement préalable de ce cahier de recette.

---

## SOMMAIRE EXÉCUTIF

1. [Objet & Périmètre de la Qualification](#1-objet--périmètre-de-la-qualification)
2. [Guide d'Utilisation à l'Attention du Prestataire Externe](#2-guide-dutilisation-à-lattention-du-prestataire-externe)
3. [Environnement de Test, Matrice des Comptes & Rôles BPF](#3-environnement-de-test-matrice-des-comptes--rôles-bpf)
4. [Procédures Détaillées de Tests Opérationnels (Step-by-Step Scripts)](#4-procédures-détaillées-de-tests-opérationnels)
   - **Module 01 :** [Sas de Sécurité (Gate) & Authentification Multi-Rôles](#module-01--sas-de-sécurité-gate--authentification-multi-rôles)
   - **Module 02 :** [Gestion des Sessions & Timeout d'Inactivité](#module-02--gestion-des-sessions--timeout-dinactivité)
   - **Module 03 :** [Dossiers Pharmaceutiques CTD / eCTD (Modules 1 à 5)](#module-03--dossiers-pharmaceutiques-ctd--ectd-modules-1-à-5)
   - **Module 04 :** [Workflow de Double Contrôle Maker-Checker & Non-Auto-Approbation](#module-04--workflow-de-double-contrôle-maker-checker--non-auto-approbation)
   - **Module 05 :** [Lettres d'Observation ANPP (Deficiency Letters) & Alertes Délais](#module-05--lettres-dobservation-anpp-deficiency-letters--alertes-délais)
   - **Module 06 :** [Barème des Redevances & Bordereaux de Paiement ANPP](#module-06--barème-des-redevances--bordereaux-de-paiement-anpp)
   - **Module 07 :** [Homologation & Régularisation des Dispositifs Médicaux (DM)](#module-07--homologation--régularisation-des-dispositifs-médicaux-dm)
   - **Module 08 :** [Fabricants Étrangers, CPP OMS & Secret Industriel (Guest / Black-Box)](#module-08--fabricants-étrangers-cpp-oms--secret-industriel-guest--black-box)
   - **Module 09 :** [Agréments MIPH / ANPP & Télésoumission Tabadol](#module-09--agréments-miph--anpp--télésoumission-tabadol)
   - **Module 10 :** [Audit Trail ALCOA+, Flux Live (3s), Pause/Reprendre, Géolocalisation Haute Précision & Chaînage SHA-256](#module-10--audit-trail-alcoa-flux-live-3s-pausereprendre-géolocalisation-haute-précision--chaînage-sha-256)
   - **Module 11 :** [Signature Électronique 21 CFR Part 11 & Cartouche Visuelle](#module-11--signature-électronique-21-cfr-part-11--cartouche-visuelle)
5. [Gestion des Anomalies, Déviations & Fiches d'Incident](#5-gestion-des-anomalies-déviations--fiches-dincident)
6. [Rapport de Clôture & Procès-Verbal de Qualification GxP](#6-rapport-de-clôture--procès-verbal-de-qualification-gxp)

---

## 1. OBJET & PÉRIMÈTRE DE LA QUALIFICATION

Le présent document formalise le protocole d'essais exhaustif permettant à un auditeur ou prestataire externe indépendant de vérifier et d'attester la conformité de l'application **SANAD PHARMA** aux spécifications fonctionnelles, aux exigences réglementaires de l'ANPP, aux règles d'intégrité des données (**21 CFR Part 11 / GAMP 5**) et aux exigences de validation des logiciels utilisés dans le cadre du Système de Management de la Qualité (**ISO 13485:2016 Clause 4.1.6**).

Le périmètre couvre l'intégralité du cycle de vie des enregistrements électroniques :
* La protection des accès et la séparation stricte des fonctions pharmaceutiques (SoD / RBAC).
* L'immuabilité et la traçabilité intégrale des opérations (Audit Trail horodaté avec géolocalisation haute précision et chaînage cryptographique).
* La signature électronique ayant valeur juridique probante.
* L'absence d'altération, de falsification ou d'écrasement silencieux des données sensibles de santé.
* La conformité du cycle de vie des Dispositifs Médicaux (homologation, réclamations, matériovigilance et SMQ ISO 13485).

---

## 2. GUIDE D'UTILISATION À L'ATTENTION DU PRESTATAIRE EXTERNE

Puisque vous découvrez l'interface de **SANAD PHARMA**, chaque fiche de test est rédigée selon une méthodologie rigoureusement univoque :
1. **Identifiant Unique** : Chaque cas possède une référence (ex. `OQ-AUTH-01`).
2. **Localisation Visuelle dans l'UI** : Les éléments graphiques sont décrits avec leur nom exact, leur icône et leur positionnement (ex. *« Barre de navigation latérale gauche > Onglet 'Dossiers' > Bouton bleu '+ Nouveau Dossier' en haut à droite »*).
3. **Données de Test Clé en Main** : Vous ne devez rien inventer. Des valeurs pré-établies sont fournies dans les fiches.
4. **Critère d'Acceptation** : Spécification exacte du résultat attendu à l'écran, du comportement du système et de l'enregistrement dans l'Audit Trail.
5. **Preuve Documentaire Exigée** : Chaque test réussi ou échoué doit être consigné avec une capture d'écran horodatée nommée selon le standard `SCR-[ID_TEST]-[STATUT].png` (ex. `SCR-OQ-AUTH-01-PASS.png`).

---

## 3. ENVIRONNEMENT DE TEST, MATRICE DES COMPTES & RÔLES BPF

### 3.1. Accès Technique à l'Environnement de Qualification
* **URL d'accès UAT :** `http://localhost:8090` (ou URL dédiée fournie par l'administrateur système).
* **Navigateurs supportés :** Google Chrome (v115+), Microsoft Edge (v115+), Mozilla Firefox (v118+).
* **Résolution d'écran recommandée :** 1920 × 1080 (Full HD).

### 3.2. Matrice des 10 Comptes & Rôles BPF Pré-configurés
Tous les comptes de démonstration et de qualification partagent le mot de passe initial : **`Admin123!`**.
Sur la mire de connexion, une boîte interactive intitulée **« ⚡ Comptes de test & Matrice des 10 Rôles BPF »** permet de pré-remplir instantanément les identifiants d'un simple clic.

| Rôle BPF / Fonction | Nom du Profil | Identifiant (Email) | Mot de passe | Rôle Système & Habilitations |
| :--- | :--- | :--- | :--- | :--- |
| **Directeur Technique (DT)** | Dr. Yacine Benkhalid | `pdt@pharma.dz` | `Admin123!` | Signataire légal habilité Art. 1.A.7, approbateur ultime des dossiers et levées d'observations ANPP. |
| **Pharmacien Assistant (Intérim DT)** | Dr. Lynda A. | `assistant.dt@pharma.dz` | `Admin123!` | Suppléant qualifié avec délégation temporaire traçable. |
| **Admin Laboratoire** | Karim M. | `admin.lab@pharma.dz` | `Admin123!` | Gestionnaire des utilisateurs internes et des paramétrages organisationnels. |
| **Manager Affaires Réglementaires** | Sarah B. | `ra.lead@pharma.dz` | `Admin123!` | Supervision des dossiers d'enregistrement, validation préliminaire et suivi des échéances. |
| **Chargé Réglementaire (Maker)** | Sofiane H. | `ra.assoc@pharma.dz` | `Admin123!` | Création, saisie des dossiers et téléversement des pièces justificatives (Maker). |
| **Manager Assurance Qualité (AQ)** | Nadir T. | `qa.lead@pharma.dz` | `Admin123!` | Contrôle de conformité documentaire et respect des BPF / Annexe 11. |
| **Contrôle Qualité & Stabilité** | Leila M. | `qc.lead@pharma.dz` | `Admin123!` | Dépôt et validation des rapports d'analyses physico-chimiques et études de stabilité (Module 3). |
| **Production & Validation Procédé** | Omar B. | `prod.lead@pharma.dz` | `Admin123!` | Validation des protocoles de fabrication et validation de procédé industriel (Module 3). |
| **Consultant Externe (CRO / Auditeur)** | David M. | `consultant.ext@cro.com` | `Admin123!` | Accès restreint « besoin d'en connaître » : occultation des formules secrètes et prix. |
| **Titulaire d'API (Active Substance)** | Dr. Wei Zhang | `api.holder@zhejiang-chem.com`| `Admin123!` | Dépôt exclusif de la partie fermée du dossier matière active (ASMF 3.2.S). |
| **SuperAdmin Éditeur SaaS** | Administrateur Système | `super.admin@homolog.dz` | `Admin123!` | Gestion de l'infrastructure, journaux systèmes et clés de chiffrement. |

---

## 4. PROCÉDURES DÉTAILLÉES DE TESTS OPÉRATIONNELS

```
                                      ARCHITECTURE DES PROCÉDURES DE TEST
                                                       │
         ┌─────────────────────────┬───────────────────┴───────────────────┬─────────────────────────┐
         ▼                         ▼                                       ▼                         ▼
   SÉCURITÉ & ACCÈS        MÉTIER RÉGLEMENTAIRE                   WORKFLOWS & CONTRÔLE       ALCOA+ & PART 11
   • OQ-AUTH (Multi-Rôles) • PQ-CTD (Dossiers eCTD)               • PQ-MC (Maker-Checker)    • OQ-AUD (Audit Live/Geo)
   • OQ-SES (Timeouts)     • PQ-DEF (Observations ANPP)           • PQ-CONF (Secret/CRO)     • OQ-SIG (Signature Élec)
   • OQ-GATE (Sas d'Accès) • PQ-FEE (Redevances & Bordereaux)     • PQ-CORP (Tabadol/MIPH)   • OQ-EXP (Archivage PDF/A)
                           • PQ-DM (Dispositifs Médicaux)                                    • OQ-UI (Ergonomie Responsive)
```

---

### MODULE 01 : SAS DE SÉCURITÉ (GATE) & AUTHENTIFICATION MULTI-RÔLES

#### Test Ref : `OQ-AUTH-01`
* **Titre :** Vérification de l'authentification nominative nominale et affichage du cockpit personnalisé.
* **Exigence Réglementaire :** 21 CFR §11.10(d), §11.200 (Identification unique par opérateur).
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).
* **Prérequis :** Navigateur ouvert sur l'URL d'accueil.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se rendre sur `http://localhost:8090`. | URL d'accueil | La page de connexion s'affiche avec le logo SANAD PHARMA, les champs Email, Mot de passe et le sélecteur rapide de comptes. |
| 2 | Cliquer sur le bouton démo **`💊 Dr. Yacine`** ou saisir manuellement les identifiants. | Email: `pdt@pharma.dz`<br>MDP: `Admin123!` | Les champs Email et Mot de passe sont complétés automatiquement. Le champ mot de passe masque les caractères par des puces. |
| 3 | Cliquer sur le bouton bleu **`Se connecter au cockpit ➔`**. | Clic bouton | 1. Le bouton affiche brièvement « Vérification en cours... ».<br>2. L'écran de connexion disparaît au profit du Cockpit Réglementaire.<br>3. En haut à droite, le bandeau utilisateur affiche : *« Dr. Yacine Benkhalid — Directeur Technique »* avec le badge de rôle vert. |
| 4 | Cliquer sur le bouton de l'Audit Trail (icône de bouclier 🛡️ dans la barre supérieure). | Clic icône 🛡️ | La modale d'Audit Trail s'ouvre. La première ligne du tableau enregistre l'événement :<br>- **Action :** `AUTH_LOGIN`<br>- **Utilisateur :** `pdt@pharma.dz`<br>- **Rôle :** `DIRECTEUR_TECHNIQUE`<br>- **Lieu :** Badge avec drapeau et localisation résolue. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUTH-01.png`

---

#### Test Ref : `OQ-AUTH-02`
* **Titre :** Rejet des tentatives de connexion avec mot de passe erroné et protection anti-intrusion.
* **Exigence Réglementaire :** 21 CFR §11.300 (Détection des accès non autorisés).
* **Rôle Requis :** Tout compte.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Sur l'écran de connexion, saisir une adresse valide mais un mot de passe erroné. | Email: `pdt@pharma.dz`<br>MDP: `FauxMotDePasse2026!` | Données saisies. |
| 2 | Cliquer sur **`Se connecter au cockpit ➔`**. | Clic bouton | 1. L'accès au cockpit est formellement bloqué.<br>2. Un message d'alerte rouge apparaît : *« Identifiants incorrects ou compte verrouillé »*.<br>3. Aucun jeton de session n'est émis. |
| 3 | Se connecter avec un compte administrateur et ouvrir l'Audit Trail. | Compte Admin | Un événement de sécurité est enregistré :<br>- **Action :** `AUTH_LOGIN_FAILED`<br>- **Détails :** tentative infructueuse tracée avec horodatage et adresse IP source. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUTH-02.png`

---

#### Test Ref : `OQ-AUTH-03`
* **Titre :** Vérification du cloisonnement strict des privilèges selon le rôle (RBAC).
* **Exigence Réglementaire :** 21 CFR §11.10(g) (Contrôle d'autorité et des autorisations opérationnelles).

| Étape | Action de l'Auditeur (Navigation UI) | Compte Utilisé | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se connecter avec le profil **Chargé Réglementaire (Maker)**. | `ra.assoc@pharma.dz` | Le profil accède à la création des dossiers. Le bouton de signature légale finale « Approuver & Signer DT » est grisé ou absent. |
| 2 | Se déconnecter, puis se connecter avec le profil **Directeur Technique (DT)**. | `pdt@pharma.dz` | Le bouton de signature « Approuver & Signer DT » est actif et accessible. |
| 3 | Tenter d'accéder directement par l'API à une route interdite au Maker (ex. validation DT). | Appel API avec token Maker | Le serveur répond systématiquement par un code HTTP `403 Forbidden` avec log d'alerte dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUTH-03.png`

---

### MODULE 02 : GESTION DES SESSIONS & TIMEOUT D'INACTIVITÉ

#### Test Ref : `OQ-SES-01`
* **Titre :** Déclenchement automatique de la modale de pré-avertissement après inactivité.
* **Exigence Réglementaire :** 21 CFR §11.10(d), Annexe 11 §12 (Verrouillage automatique de session sans surveillance).
* **Rôle Requis :** Tout profil connecté.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se connecter au cockpit et rester totalement inactif (sans mouvement de souris ni frappe clavier). | Délai configuré (ou forcé à 1 min en test) | À l'approche de la fin de session, une modale d'alerte modale critique surgit au premier plan : **« Session bientôt expirée »**. |
| 2 | Observer les informations présentées dans la modale. | Observation visuelle | 1. Un compte à rebours dynamique s'égrène en secondes (ex. *« Déconnexion dans 60 secondes... »*).<br>2. Deux options sont offertes : bouton bleu **« Prolonger ma session »** et bouton gris **« Se déconnecter »**. |
| 3 | Cliquer sur le bouton bleu **« Prolonger ma session »**. | Clic bouton | 1. La modale se referme instantanément.<br>2. Le jeton d'activité est réinitialisé avec succès.<br>3. L'utilisateur demeure dans son contexte de travail sans perte de saisie. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-SES-01.png`

---

#### Test Ref : `OQ-SES-02`
* **Titre :** Déconnexion forcée automatique à l'issue du compte à rebours sans réponse.
* **Exigence Réglementaire :** 21 CFR §11.10(d).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Laisser le compte à rebours de la modale d'inactivité arriver à zéro (0s). | Inaction complète | 1. Dès que le décompte atteint 0s, la session est révoquée côté client et serveur.<br>2. L'application bascule automatiquement sur l'écran de verrouillage / login.<br>3. Le message rouge d'information indique : *« Votre session a expiré pour cause d'inactivité (protection 21 CFR Part 11) »*.<br>4. L'utilisation du bouton « Précédent » du navigateur ne permet en aucun cas de recharger le cockpit sans ré-authentification. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-SES-02.png`

---

### MODULE 03 : DOSSIERS PHARMACEUTIQUES CTD / eCTD (MODULLES 1 À 5)

#### Test Ref : `PQ-CTD-01`
* **Titre :** Création d'un nouveau dossier d'enregistrement de médicament avec structure CTD complète.
* **Exigence Réglementaire :** Directives ICH CTD M4, Réglementation ANPP Dépôt d'Enregistrement.
* **Rôle Requis :** Chargé Réglementaire (`ra.assoc@pharma.dz`) ou Manager Réglementaire (`ra.lead@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données de Test à Saisir | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le menu de navigation gauche, cliquer sur l'onglet **« Dossiers d'Enregistrement »** (icône 📁). | Clic onglet | La vue des dossiers s'affiche avec la liste des produits en cours d'homologation. |
| 2 | Cliquer sur le bouton vert **`+ Nouveau Dossier d'Enregistrement`** en haut à droite. | Clic bouton | La modale de création de dossier s'ouvre. |
| 3 | Compléter les champs du formulaire :<br>- **Nom de Spécialité :**<br>- **DCI (Molécule) :**<br>- **Dosage :**<br>- **Forme Pharmaceutique :**<br>- **Classe Thérapeutique :**<br>- **Type de Procédure :** | `AMOXIPHARM`<br>`Amoxicilline trihydratée`<br>`500 mg`<br>`Gélule`<br>`Antibiotique (Bêta-lactamine)`<br>`Enregistrement Initial (National)` | Tous les champs sont renseignés conformément. La validation du formulaire s'active. |
| 4 | Cliquer sur le bouton **`Créer et Initialiser la Structure CTD`**. | Clic bouton | 1. Le dossier est créé avec succès avec un numéro de référence unique (ex. `DOS-2026-AMX-001`).<br>2. L'arborescence CTD s'initialise automatiquement avec les 5 modules ICH :<br>   - Module 1 : Informations Administratives & Régionales ANPP<br>   - Module 2 : Résumés et Synthèses du CTD<br>   - Module 3 : Qualité Pharmaceutique (CMC / Substance & Produit)<br>   - Module 4 : Rapports Précliniques<br>   - Module 5 : Rapports d'Études Cliniques & Bioéquivalence |
| 5 | Vérifier dans l'Audit Trail. | Consultation 🛡️ | Événement enregistré : `DOSSIER_CREATE` avec identifiant du dossier, nom de spécialité et horodatage ALCOA+. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-CTD-01.png`

---

#### Test Ref : `PQ-CTD-02`
* **Titre :** Téléversement, contrôle d'intégrité et visualisation sécurisée d'une pièce jointe CTD.
* **Exigence Réglementaire :** 21 CFR §11.10(b), §11.10(c) (Gestion de documents électroniques inaltérables).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le dossier créé, déplier le **Module 1 (Administratif)** > Volet **1.2 Demande d'Enregistrement**. | Navigation arborescence | Le volet documentaire s'ouvre, affichant l'exigence de la lettre officielle de demande. |
| 2 | Cliquer sur le bouton **`Téléverser un document`** et sélectionner un fichier PDF valide (ex. `Lettre_Demande_ANPP.pdf`). | Fichier PDF de test | 1. Le système vérifie l'extension et le type MIME (`application/pdf`).<br>2. Une barre de progression s'affiche lors de l'envoi.<br>3. Le fichier est chiffré et consigné dans le coffre-fort numérique avec son hash SHA-256 calculé instantanément. |
| 3 | Tenter de téléverser un fichier non autorisé (ex. `script.exe` ou `test.bat`). | Fichier exécutable | Le système rejette immédiatement le fichier avec un message d'erreur : *« Format non conforme aux spécifications eCTD (PDF uniquement) »*. |
| 4 | Cliquer sur l'icône de l'œil (Visionneuse de document 👁️) en face du PDF téléversé. | Clic icône œil | 1. La visionneuse sécurisée intégrée (`#modal-doc-viewer`) s'ouvre en superposition.<br>2. Le document est parfaitement lisible.<br>3. Un filigrane de sécurité dynamique affiche la mention : *« COPIE CONTRÔLÉE SANAD PHARMA — CONSULTÉ PAR [Nom Utilisateur] LE [Date/Heure] »* (empêchant la fuite d'informations). |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-CTD-02.png`

---

### MODULE 04 : WORKFLOW DE DOUBLE CONTRÔLE MAKER-CHECKER & NON-AUTO-APPROBATION

#### Test Ref : `PQ-MC-01`
* **Titre :** Soumission d'un jalon documentaire par le rédacteur (Maker) pour revue qualité.
* **Exigence Réglementaire :** 21 CFR §11.10(f) (Séquençage opérationnel obligatoire des étapes de validation).
* **Rôle Requis :** Chargé Réglementaire Maker (`ra.assoc@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Connecté en tant que **Maker** (`ra.assoc@pharma.dz`), ouvrir le dossier `AMOXIPHARM`. | Dossier en statut `Brouillon` | L'état du dossier indique le badge gris `BROUILLON (EN COURS DE RÉDACTION)`. |
| 2 | Cliquer sur le bouton orange **`Soumettre pour Revue Qualité & Approbation DT`**. | Clic bouton | Une boîte de confirmation s'affiche demandant la confirmation du dépôt et un commentaire facultatif. |
| 3 | Saisir le commentaire : `Dossier complet, pièces Module 1 à 3 vérifiées` et valider. | Clic **Confirmer la soumission** | 1. L'état du dossier bascule immédiatement à `EN ATTENTE D'APPROBATION DT` (badge jaune ambré).<br>2. Les champs de saisie du dossier sont désormais verrouillés en écriture pour le Maker.<br>3. Un événement `DOSSIER_SUBMIT_FOR_APPROVAL` est consigné dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-MC-01.png`

---

#### Test Ref : `PQ-MC-02`
* **Titre :** Règle de non-auto-approbation stricte (Ségrégation des tâches - SoD).
* **Exigence Réglementaire :** GAMP 5, 21 CFR §11.10(f) (Interdiction d'approuver ses propres soumissions).
* **Rôle Requis :** Même utilisateur que l'étape précédente (`ra.assoc@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Toujours connecté avec le profil du **Maker** (`ra.assoc@pharma.dz`), visualiser le dossier soumis. | Vue dossier | Le bouton vert **« Approuver et Signer (DT) »** est totalement inactif, grisé ou masqué. |
| 2 | Tenter de forcer l'appel HTTP de signature avec le jeton du Maker. | Requête POST `/api/v1/dossiers/{id}/approve` | Le serveur rejette la requête avec l'erreur `403 Forbidden` : *« Ségrégation des tâches BPF : Le rédacteur du dossier ne peut pas être son approbateur »*. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-MC-02.png`

---

#### Test Ref : `PQ-MC-03`
* **Titre :** Approbation formelle et scellement du dossier par le Directeur Technique (Checker).
* **Exigence Réglementaire :** 21 CFR §11.50, §11.70.
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se déconnecter et se connecter avec le profil **Directeur Technique** (`pdt@pharma.dz`). | `pdt@pharma.dz` | Le cockpit affiche le dossier `AMOXIPHARM` dans la section « Actions Requises / Approbations en Attente ». |
| 2 | Ouvrir le dossier et cliquer sur le bouton vert **`Approuver et Apposer la Signature DT`**. | Clic bouton | Le modal de signature électronique 21 CFR Part 11 surgit (voir Module 11 pour le déroulé de signature). |
| 3 | Après signature valide, observer le statut du dossier. | Vue dossier | 1. Le statut passe à `APPROUVÉ PAR LE DIRECTEUR TECHNIQUE - PRÊT POUR TÉLÉSOUMISSION ANPP` (badge vert vif).<br>2. L'empreinte cryptographique globale du dossier (Master Manifest Hash) est générée et scellée. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-MC-03.png`

---

### MODULE 05 : LETTRES D'OBSERVATION ANPP (DEFICIENCY LETTERS) & ALERTES DÉLAIS

#### Test Ref : `PQ-DEF-01`
* **Titre :** Enregistrement d'une lettre d'observation ANPP avec calcul automatique du compte à rebours légal.
* **Exigence Réglementaire :** Réglementation ANPP sur le traitement des compléments d'information (Délai légal de réponse).
* **Rôle Requis :** Manager Réglementaire (`ra.lead@pharma.dz`) ou Pharmacien DT.

| Étape | Action de l'Auditeur (Navigation UI) | Données de Test à Saisir | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le menu de gauche, cliquer sur l'onglet **« Lettres d'Observation ANPP »** (icône 📑). | Clic onglet | La table de suivi des fiches d'observations et demandes de compléments s'ouvre. |
| 2 | Cliquer sur le bouton **`+ Enregistrer une Notification ANPP`**. | Clic bouton | La modale de création d'observation s'affiche. |
| 3 | Renseigner les champs obligatoires :<br>- **Dossier Concerné :**<br>- **Réf. Courrier ANPP :**<br>- **Date Réception :**<br>- **Délai accordé par l'ANPP :**<br>- **Objet de la demande :** | Sélectionner `AMOXIPHARM`<br>`ANPP/DEDP/N°2026-489`<br>Date du jour (`2026-11-24`)<br>`90 jours`<br>`Complément d'études de stabilité sous climat de Zone IVb (30°C/75% RH)` | Formulaire complété. |
| 4 | Cliquer sur **`Enregistrer et Déclencher le Rétroplanning`**. | Clic bouton | 1. La lettre est enregistrée dans le système.<br>2. La date butoir légale est calculée automatiquement : `Date Réception + 90 jours ouvrés/calendaires`.<br>3. Un badge d'alerte temporel dynamique apparaît : affiche le nombre de jours restants avec un code couleur :<br>   - Vert (> 30 jours)<br>   - Orange (entre 15 et 30 jours)<br>   - Rouge clignotant (< 15 jours). |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DEF-01.png`

---

### MODULE 06 : BARÈME DES REDEVANCES & BORDEREAUX DE PAIEMENT ANPP

#### Test Ref : `PQ-FEE-01`
* **Titre :** Calcul automatique des droits d'enregistrement et génération du bordereau de versement.
* **Exigence Réglementaire :** Décret interministériel fixant le tarif des redevances dues à l'ANPP.
* **Rôle Requis :** Manager Réglementaire (`ra.lead@pharma.dz`) ou Admin Labo.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le menu de gauche, cliquer sur **« Redevances & Bordereaux ANPP »** (icône 💳). | Clic onglet | Le tableau de bord financier réglementaire s'affiche. |
| 2 | Cliquer sur le bouton **`Générer un Bordereau de Paiement`**. | Clic bouton | La calculatrice réglementaire de redevance s'ouvre. |
| 3 | Sélectionner le type d'acte :<br>- **Nature de la demande :** `Enregistrement Initial Produit Fabriqué Localement`<br>- **Nombre de dosages :** `1`<br>- **Formes associées :** `Forme sèche classique` | Sélection des options | Le système applique automatiquement le barème légal officiel ANPP (montant en Dinars Algériens DZD). Le montant total hors taxes et TTC est calculé sans possibilité de modification manuelle arbitraire. |
| 4 | Cliquer sur **`Éditer le Bordereau Officiel de Versement`**. | Clic bouton | 1. Un bordereau normalisé est généré au format PDF/A comportant le RIB officiel de l'ANPP, le numéro de référence unique de transaction et le code-barres d'identification.<br>2. L'événement `FEE_SLIP_GENERATED` est archivé dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-FEE-01.png`

---

### MODULE 07 : HOMOLOGATION & RÉGULARISATION DES DISPOSITIFS MÉDICAUX (DM)

#### Test Ref : `PQ-DM-01`
* **Titre :** Renseignement et validation du Formulaire Officiel d'Homologation DM en 6 sections normées (`ES-REG-02-DM`).
* **Exigence Réglementaire :** Décret exécutif n° 20-324 & Arrêté du 10 mai 2021 (Composition du dossier d'homologation).
* **Rôle Requis :** Responsable Affaires Réglementaires DM (`ra.lead@pharma.dz`) ou Pharmacien DT.

| Étape | Action de l'Auditeur (Navigation UI) | Données de Test à Saisir | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans la barre d'activités gauche, cliquer sur l'icône Dispositifs Médicaux (icône 💉 ou seringue, `#act-dm`). | Clic icône `#act-dm` | Le cockpit DM s'ouvre avec les 3 onglets thématiques : *Portefeuille & 6 Sections*, *Mesures Transitoires & Régularisation*, *Modifications Post-Homologation*. |
| 2 | Dans l'onglet **« 🩺 Portefeuille & 6 Sections »**, repérer le dispositif *« Cathéter intraveineux stérile »* et cliquer sur le bouton **`Fiche 6 Sections`**. | Clic bouton | La modale `#modal-dm-homologation` surgit, affichant le formulaire officiel `ES-REG-02-DM` structuré en 6 sections normées. |
| 3 | Parcourir les 6 sections techniques :<br>- **Sec. 1 (Administratif) :** Nomenclature GMDN, Classe de risque.<br>- **Sec. 2 (Technique) :** Mode d'action, dimensions, stérilisation ETO.<br>- **Sec. 3 (Fabricant & Sites) :** Sites de fabrication et d'assemblage.<br>- **Sec. 4 (Toxicologie & Sécurité) :** Déclarations Latex Free, sans CMR, sans phtalates DEHP.<br>- **Sec. 5 (Normes ISO) :** ISO 14971, ISO 10993, ISO 14155, ISO 11607.<br>- **Sec. 6 (Échantillons) :** Lots pilotes LNCM. | Modifier une référence (ex. Référence ISO 14971 : `PGR-ISO14971-2026-REV02`) | Les champs sont éditables avec contrôle de validité en temps réel. |
| 4 | Cliquer sur le bouton bleu **`💾 Enregistrer la Fiche 6 Sections`**. | Clic bouton | 1. La fiche est mise à jour avec succès.<br>2. La modale se referme et affiche la notification verte : *« Données d'homologation 6 sections mises à jour »*.<br>3. L'événement est consigné dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DM-01.png`

---

#### Test Ref : `PQ-DM-02`
* **Titre :** Audit de recevabilité en 13 points (`ES-REG-03-DM`), scoring et scellement du Récépissé Officiel par visa 2FA du Pharmacien DT.
* **Exigence Réglementaire :** Arrêté du 10 mai 2021 (Annexe II), 21 CFR §11.50 & §11.70.
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans l'onglet **« 🩺 Portefeuille & 6 Sections »**, cliquer sur le bouton **`Évaluer Recevabilité`** en face du dossier de DM. | Clic bouton | La modale `#modal-dm-recevabilite` s'affiche, présentant la grille d'évaluation de la recevabilité en 13 points de contrôle éliminatoires de l'ANPP. |
| 2 | Examiner le barème de recevabilité affiché : | Observation visuelle | 1. Les 13 points de contrôle sont listés (lettre de demande, formulaire 6 sections, agrément MIPH, redevance BNA, CLV/FSC, marquage CE, ISO 13485, matières premières, matériovigilance, stérilisation, ISO 14971/10993, clinique ISO 14155, 04 exemplaires électroniques).<br>2. Le badge de score indique **`Score : 13/13 (100%) — COMPLET ET RECEVABLE`** (fond vert). |
| 3 | Cliquer sur le bouton vert **`Sceller et Délivrer le Récépissé Officiel (Visa DT)`**. | Clic bouton scellement | 1. Le système exige la confirmation de signature légale du Pharmacien DT.<br>2. Le Récépissé Officiel `ES-REG-03-DM` est scellé avec génération d'un numéro d'enregistrement DDM (ex. `ANPP/DDM/REC/2026/0148`).<br>3. Le hash cryptographique SHA-256 du récépissé est gravé et un événement `DM_RECEVABILITE_SEAL` est enregistré dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DM-02.png`

---

#### Test Ref : `PQ-DM-03`
* **Titre :** Suivi des Mesures Transitoires, quotas de distribution hospitalière vs officine et export du canevas dérogatoire ministériel.
* **Exigence Réglementaire :** Dispositions transitoires du Décret 20-324, Canevas ministériel ANPP.
* **Rôle Requis :** Responsable Affaires Réglementaires DM (`ra.lead@pharma.dz`) ou Pharmacien DT.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le cockpit DM, cliquer sur le deuxième onglet : **`⏱️ Mesures Transitoires & Régularisation`**. | Clic onglet | Le tableau de bord de régularisation s'ouvre, affichant les indicateurs clés (Total DM en régularisation, volume trimestriel, alertes forclusion). |
| 2 | Vérifier les données du tableau : | Observation visuelle | 1. La liste affiche les DM en circulation sous dérogation (codes `REG-DM-...`).<br>2. Les colonnes détaillent : Statut dérogatoire, Accusé DDM, Échéance légale avec badge dynamique (ex. `J-22` ou `J-90`), Quotas Hôpitaux PCH (%) vs Officines (%). |
| 3 | Cliquer sur le bouton bleu **`📊 Exporter Canevas Dérogatoire (.xlsx)`** dans la barre d'outils. | Clic bouton export | Le fichier officiel de déclaration trimestrielle `CANEVAS_REGULARISATION_DM_ANPP.csv` / `.xlsx` est téléchargé instantanément, prêt pour télétransmission à la DDM de l'ANPP. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DM-03.png`

---

#### Test Ref : `PQ-DM-04`
* **Titre :** Gestion des Modifications Post-Homologation (Articles 22 à 25 du Décret 20-324) et matrice d'impact normatif ISO.
* **Exigence Réglementaire :** Décret 20-324 (Articles 22 à 25), Ord. 21-07 Art. 31 (Redevance d'avenant).
* **Rôle Requis :** Responsable Affaires Réglementaires DM (`ra.lead@pharma.dz`) ou Pharmacien DT.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le cockpit DM, cliquer sur le troisième onglet : **`🔄 Modifications Post-Homologation`**. | Clic onglet | Le registre des demandes de modification s'affiche avec la répartition : Modifications Substantielles (avec demande d'avenant) vs Non-Substantielles (déclarations annuelles). |
| 2 | Cliquer sur **`➕ Nouvelle Modification DM`**. | Clic bouton | La modale de saisie de modification post-homologation `#modal-dm-modification-new` s'ouvre. |
| 3 | Renseigner les champs :<br>- **Dispositif Médical :**<br>- **Nature de la modification :**<br>- **Catégorie :**<br>- **Description :**<br>- **Impact Normatif ISO :** | Sélectionner `Cathéter intraveineux`<br>`SUBSTANTIELLE (Avenant Décision DDM)`<br>`DM_SUB_03 - Changement de site de stérilisation`<br>`Transfert du procédé ETO vers nouveau site qualifié ISO 11135`<br>Cocher `ISO 11135 (Stérilisation)` et `ISO 14971 (Risques)` | Les champs sont renseignés et le montant de la redevance légale d'avenant est calculé automatiquement (150 000 DA). |
| 4 | Cliquer sur **`Enregistrer la Déclaration de Modification`**. | Clic bouton | 1. La modification est enregistrée dans le système avec son code unique.<br>2. La matrice d'impact normatif ISO est gravée et l'événement est consigné dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DM-04.png`

---

#### Test Ref : `PQ-DM-05`
* **Titre :** Conformité SMQ ISO 13485:2016 — Circuit de Matériovigilance, Alertes Délais (48h/10j/30j) & Maîtrise des Réclamations DM.
* **Exigence Réglementaire :** ISO 13485:2016 (Clauses 4.1.6, 4.2.3, 8.2.2, 8.2.3, 8.3, 8.5), Décret 20-324, Décret 98-43 (CNPM).
* **Rôle Requis :** Responsable Qualité DM (`qa.manager@pharma.dz`) ou Pharmacien DT (`pharmacien.dt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le module **Dispositifs Médicaux**, cliquer sur le 4ᵉ onglet **`🛡️ SMQ ISO 13485:2016`**. | Clic onglet | Le cockpit SMQ ISO 13485 s'affiche avec les 4 tuiles KPIs (MDF en vigueur, Incidents Matériovigilance, Réclamations DM, CAPA avec VOE) et les 4 sections de gestion. |
| 2 | Cliquer sur **`🚨 Déclarer Incident MV`** (dans le bandeau supérieur ou la section Matériovigilance). | Clic bouton | La modale `#modal-dm-qms-mv` s'ouvre, présentant les champs d'identification du produit (Dispositif Médical, n° lot, code UDI), du déclarant et le sélecteur de criticité SLA. |
| 3 | Sélectionner la criticité : **`🚨 Menace grave pour la santé publique (SLA 48 heures)`**, renseigner le n° lot et la description de l'incident, puis valider. | Saisie des données | L'horloge de surveillance réglementaire calcule l'échéance légale maximale à H+48 et affiche le badge d'urgence rouge **`48h restantes (URGENT)`**. |
| 4 | Cliquer sur **`📄 Fiche ANPP`** en face de l'incident créé. | Clic bouton | Le système ouvre la fiche officielle de notification d'incident DM (`/api/v1/dm/qms/materiovigilance/{id}/report`) prête pour impression PDF et transmission à l'ANPP / CNPM. |
| 5 | Cliquer sur **`✍️ Notifier ANPP`**, saisir la référence officielle et valider (avec rôle Pharmacien DT). | Saisie référence ANPP | 1. Le signalement passe en statut `notifie_anpp_cnpm` avec sceau SHA-256 21 CFR Part 11.<br>2. L'événement `DM_MV_INCIDENT_NOTIFY` est gravé dans l'Audit Trail.<br>3. Dans la section CAPA, vérifier qu'une clôture sans Vérification d'Efficacité (`VOE`) est bloquée en HTTP 422 (`Valider VOE` requis avant `🔒 Clôturer CAPA`). |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-DM-05.png`

---

#### Test Ref : `PQ-GED-FTS-01`
* **Titre :** Moteur de Recherche Plein Texte Bilingue FR/AR (PostgreSQL FTS) dans le Coffre-Fort GED.
* **Exigence Réglementaire :** Jalon 2.8, ALCOA+ (Facilité d'accès & Retrouvabilité), Protection RBAC / Zero-Trust.
* **Rôle Requis :** Responsable Affaires Réglementaires (`ra.lead@pharma.dz`) ou Pharmacien DT (`pharmacien.dt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Ouvrir le module **`🗄️ GED BPF`** dans la barre latérale gauche. | Clic module | La barre d'outils affiche le champ de recherche plein texte **`🔍 Plein texte FR/AR (PDF, DOCX, XLSX)...`** et le bouton **`Chercher`**. |
| 2 | Saisir un terme technique français présent dans un document PDF/DOCX (ex. `stériliser`) et cliquer sur **`Chercher`**. | `stériliser` | Le moteur PostgreSQL FTS retourne les documents correspondants (y compris les variantes lemmatisées comme `stérilisation`) avec l'extrait contextuel et le mot **surligné en jaune**. |
| 3 | Saisir un terme arabe présent dans une notice bilingue (ex. `أموكسيسيلين`) et appuyer sur `Entrée`. | `أموكسيسيلين` | Le système retourne les documents contenant ce terme arabe avec affichage RTL de l'extrait surligné. |
| 4 | Cliquer sur **`👁️ Ouvrir`** sur une ligne de résultat. | Clic bouton | La pièce s'ouvre directement dans la visionneuse sécurisée in-app. |
| 5 | Vérifier avec un compte `consultant_externe` ou `admin_systeme_local`. | Requête `/api/v1/ged/search` | Le système bloque l'accès avec `HTTP 403 Forbidden` et journalise la tentative dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-GED-FTS-01.png`

---

### MODULE 08 : FABRICANTS ÉTRANGERS, CPP OMS & SECRET INDUSTRIEL (GUEST / BLACK-BOX)

#### Test Ref : `PQ-CONF-01`
* **Titre :** Vérification de l'occultation des données confidentielles pour le profil Consultant Externe (Black-Box).
* **Exigence Réglementaire :** 21 CFR §11.10(d), Protection du Secret Industriel et Commercial.
* **Rôle Requis :** Consultant Externe CRO (`consultant.ext@cro.com`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se connecter avec le compte invité **Consultant Externe** (`consultant.ext@cro.com`). | `consultant.ext@cro.com` | L'interface s'adapte en mode restreint « Invité / Auditeur ». |
| 2 | Ouvrir la fiche détaillée du médicament `AMOXIPHARM` et naviguer vers le Module 3 (Composition & Formule unitaire). | Navigation écran | 1. Les quantités exactes des principes actifs, les procédés de synthèse confidentiels et les coûts de revient sont remplacés par des bandeaux noirs hachurés marqués : **`[CONFIDENTIEL - SECRET INDUSTRIEL MASQUÉ]`**.<br>2. Les boutons de téléchargement brut des sources ou d'export de masse sont totalement inaccessibles.<br>3. Chaque consultation d'écran est consignée avec le tag `DOC_VIEW_RESTRICTED` dans l'Audit Trail. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-CONF-01.png`

---

### MODULE 09 : AGRÉMENTS MIPH / ANPP & TÉLÉSOUMISSION TABADOL

#### Test Ref : `PQ-CORP-01`
* **Titre :** Contrôle de validité des agréments corporate et préparation de la télésoumission Tabadol.
* **Exigence Réglementaire :** Décrets Ministère de l'Industrie Pharmaceutique (MIPH) / Plateforme Tabadol.
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Cliquer sur l'onglet **« Agréments Corporate & Tabadol »** (icône 🏛️). | Clic onglet | L'espace des agréments institutionnels s'ouvre. |
| 2 | Vérifier l'état de l'Agrément d'Établissement Pharmaceutique de Fabrication. | Consultation visuelle | La fiche affiche le numéro d'agrément ministériel, la date de délivrance et le statut de validité. |
| 3 | Cliquer sur le bouton **`Préparer le Paquet Télésoumission Tabadol (gate.miph.gov.dz)`**. | Clic bouton | Le système compile les métadonnées et pièces requises au format structuré attendu par le guichet national Tabadol, avec bordereau d'export scellé cryptographiquement. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-PQ-CORP-01.png`

---

### MODULE 10 : AUDIT TRAIL ALCOA+, FLUX LIVE (3S), PAUSE/REPRENDRE, GÉOLOCALISATION HAUTE PRÉCISION & CHAÎNAGE SHA-256

#### Test Ref : `OQ-AUD-01`
* **Titre :** Vérification du flux temps réel de l'Audit Trail, contrôle de cadencement (3s), boutons Pause et Reprendre.
* **Exigence Réglementaire :** 21 CFR §11.10(e) (Horodatage contemporain, continu et indépendant des enregistrements).
* **Rôle Requis :** Tout utilisateur connecté (ou Administrateur / DT).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans la barre d'outils supérieure, cliquer sur le bouton de l'Audit Trail (icône de bouclier 🛡️). | Clic icône 🛡️ | La modale de l'Audit Trail (`#modal-audit`) s'ouvre au centre de l'écran. |
| 2 | Observer l'en-tête de la modale d'Audit Trail. | Observation visuelle | 1. Le badge d'état `#audit-live-badge` affiche **`🟢 EN DIRECT (3s)`** avec une pastille verte animée d'une pulsation rythmée (`auditPulseLive`).<br>2. Le bouton `#audit-live-toggle-btn` affiche **`⏸️ Pause`**.<br>3. Le bouton `#audit-refresh-btn` affiche **`🔄 Actualiser`**.<br>4. Le pied de page affiche : *« Synchro : [HH:MM:SS] »* mis à jour toutes les 3 secondes. |
| 3 | Cliquer sur le bouton **`⏸️ Pause`**. | Clic bouton | 1. Le badge bascule instantanément sur **`⏸️ EN PAUSE`** (fond ambré fixe, arrêt de la pulsation).<br>2. Le bouton se transforme en **`▶️ Reprendre`**.<br>3. Le flux automatique en arrière-plan est mis en attente, permettant à l'auditeur d'inspecter une ligne sans défilement intempestif. |
| 4 | Cliquer sur le bouton **`▶️ Reprendre`**. | Clic bouton | Le badge repasse immédiatement à **`🟢 EN DIRECT (3s)`** et le bouton redevient **`⏸️ Pause`**. Le flux en direct redémarre. |
| 5 | Cliquer sur le bouton **`🔄 Actualiser`**. | Clic bouton | L'icône de flèche tourne sur elle-même (`spin-anim`) et la liste des événements s'actualise immédiatement. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUD-01.png`

---

#### Test Ref : `OQ-AUD-02`
* **Titre :** Vérification de la géolocalisation de haute précision (échelle de la commune / daïra) et traçabilité IP.
* **Exigence Réglementaire :** 21 CFR §11.10(e), Principe ALCOA+ (Attributable & Accurate).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le tableau de l'Audit Trail, observer la colonne intitulée **« Adresse IP & Lieu »**. | Observation tableau | Chaque ligne présente l'adresse IP de connexion accompagnée d'un badge géographique avec le drapeau national et la localité résolue (ex. `🇩🇿 El Achour, Alger, Algérie` ou `🇩🇿 Douera, Alger, Algérie`). |
| 2 | Cliquer sur une ligne d'événement `AUTH_LOGIN` pour ouvrir le volet d'inspection latéral ALCOA+. | Clic sur la ligne | 1. Le volet d'inspection s'ouvre à droite.<br>2. La section « Empreinte Réseau & Géolocalisation » détaille :<br>   - **Adresse IP :** IP publique de l'opérateur (ex. `105.101.66.109`).<br>   - **Localisation Scellée :** Commune, Wilaya et Pays avec précision fine.<br>   - **Payload JSON Immuable :** Le champ `"client_location"` est scellé dans les données brutes. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUD-02.png`

---

#### Test Ref : `OQ-AUD-03`
* **Titre :** Preuve d'intégrité cryptographique et chaînage SHA-256 (Anti-altération).
* **Exigence Réglementaire :** 21 CFR §11.10(e) (Registres infalsifiables, interdiction de suppression/écrasement).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Dans le volet d'inspection de l'événement d'Audit Trail, observer le champ **« Empreinte Cryptographique (SHA-256) »**. | Consultation visuelle | Le système affiche le hash SHA-256 de l'événement courant ainsi que le `previous_hash` liant l'événement au bloc précédent. |
| 2 | Tenter une requête directe SQL de modification (`UPDATE audit_logs SET action = 'HACK'`). | Injection manuelle de test | La contrainte de base de données / trigger immuable rejette formellement l'instruction avec l'erreur : *« Rejet ALCOA+ : Les enregistrements d'audit trail sont immuables et ne peuvent être ni altérés ni supprimés »*. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUD-03.png`

---

#### Test Ref : `OQ-AUD-04`
* **Titre :** Modale d'Audit Trail Redimensionnable (Bords & Coins OS), Agrandissement Centré Plein Écran (⛶ / 🗗) et Split-View avec Inspecteur ALCOA+.
* **Exigence Réglementaire :** ALCOA+ (*Available & Legible* / 21 CFR §11.10(b) — Capacité de revue lisible et exhaustive des enregistrements d'audit sans contrainte d'espace ni débordement d'affichage).
* **Rôle Requis :** Pharmacien Directeur Technique ou tout rôle habilité `AUDIT_VIEW`.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Cliquer sur le bouton **Audit Trail** dans la barre supérieure ou la barre de statut. | Clic bouton | La modale `#modal-audit-dialog` s'ouvre au centre de l'écran avec une disposition Split-View : grille des logs à gauche, panneau d'inspection ALCOA+ à droite. |
| 2 | Positionner le curseur sur les bords et les 4 coins de la boîte de dialogue d'Audit Trail. | Survol des bords | Le curseur adopte dynamiquement les curseurs de redimensionnement de type système d'exploitation (`ns-resize`, `ew-resize`, `nwse-resize`, `nesw-resize`). |
| 3 | Cliquer et glisser sur un bord latéral ou un coin pour étirer la fenêtre. | Glisser-déposer | La modale s'ajuste fluidement en temps réel aux dimensions souhaitées (avec limites minimales de sécurité `min-width: 540px; min-height: 420px`). |
| 4 | Cliquer sur le bouton d'agrandissement plein écran **`⛶`** dans l'en-tête de la modale. | Clic sur `.btn-modal-expand` | 1. La modale passe en classe `.modal-fullscreen`.<br>2. La fenêtre est **strictement centrée** sur la surface disponible avec un espacement symétrique de 2vw (gauche/droite) et 2vh (haut/bas), sans décalage hors de l'écran.<br>3. L'icône se transforme en bouton de restauration **`🗗`**.<br>4. Les poignées de redimensionnement sont masquées pour éviter toute interférence. |
| 5 | Cliquer sur le bouton de restauration **`🗗`**. | Clic bouton | La modale quitte le mode plein écran et reprend exactement sa position et ses dimensions précédentes. |
| 6 | Cliquer sur une ligne d'événement dans le tableau de gauche. | Sélection ligne | 1. La ligne sélectionnée est mise en évidence visuelle.<br>2. L'inspecteur ALCOA+ à droite affiche la fiche d'audit détaillée : Identifiant d'événement, Horodatage strict UTC et local, Opérateur et rôle, Empreinte réseau (Adresse IP client & User-Agent), Hash SHA-256 complet avec bouton de copie en un clic, et Charge utile JSON formatée. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUD-04-RESIZE-FULLSCREEN.png`

---

#### Test Ref : `OQ-AUD-05`
* **Titre :** Navigation par Onglets Métier Catégorisés (7 Catégories BPF), Filtrage Multi-Critères (dont Adresse IP) et Export CSV RFC 4180 avec UTF-8 BOM.
* **Exigence Réglementaire :** 21 CFR §11.10(b), §11.10(e) (Filtrage opérationnel des flux et génération de copies exportables conformes pour inspection).
* **Rôle Requis :** Pharmacien Directeur Technique ou tout rôle habilité `AUDIT_VIEW`.

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Observer la barre d'onglets supérieure `#audit-tabs-bar` de la modale. | Observation visuelle | 7 onglets thématiques sont affichés avec leurs badges de comptage dynamique :<br>• `🌐 Tous`<br>• `🔐 Sécurité & Accès`<br>• `✍️ Visas & Signatures DT`<br>• `📋 Dossiers CTD & Gating`<br>• `🏛️ Agréments MIPH & Tabadol`<br>• `🔄 Variations & Compléments`<br>• `🛡️ Coffre-fort CAS & Système` |
| 2 | Cliquer successivement sur chaque onglet thématique (ex. `✍️ Visas & Signatures DT`). | Clic onglet | Le tableau filtre instantanément les événements de la catégorie correspondante et met à jour l'indicateur de volume scellé (`X événement(s) scellé(s)`). |
| 3 | Saisir une adresse IP (ex. `192.168.1.45` ou `127.0.0.1`) dans le champ de recherche textuelle `#audit-filter-input`. | Saisie adresse IP | Le tableau filtre en temps réel et n'affiche que les actions initiées depuis cette adresse IP. La colonne dédiée **« Adresse IP »** met en évidence l'adresse en typographie monospace bleue. |
| 4 | Cliquer sur le bouton **`📥 Exporter la vue (CSV)`**. | Clic bouton export | Un fichier CSV certifié RFC 4180 est téléchargé, encodé en UTF-8 avec BOM (`\uFEFF`) pour compatibilité Excel, contenant les colonnes : `Horodatage_ISO, Horodatage_Local, Code_Action, Intitule_Action, Categorie, Operateur, Email_Operateur, Role, Type_Entite, Cible_Entite, Empreinte_SHA256, Statut_Immuable, Adresse_IP`. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-AUD-05-TABS-IP-CSV.png`

---

### MODULE 11 : SIGNATURE ÉLECTRONIQUE 21 CFR PART 11 & CARTOUCHE VISUELLE

#### Test Ref : `OQ-SIG-01`
* **Titre :** Exécution d'une signature électronique légale avec double authentification et sélection obligatoire du motif.
* **Exigence Réglementaire :** 21 CFR §11.50 (Manifestation de signature), §11.200 (Composants d'identification distincts).
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données de Test à Saisir | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Sur un dossier en attente d'approbation (ex. `AMOXIPHARM`), cliquer sur **`Approuver et Apposer la Signature DT`**. | Clic bouton | La boîte de dialogue formelle de signature électronique 21 CFR Part 11 s'ouvre. |
| 2 | Observer les champs obligatoires du formulaire de signature : | Observation | La modale exige obligatoirement :<br>1. La ré-authentification par mot de passe du signataire.<br>2. La sélection impérative du motif légal dans une liste normalisée.<br>3. Le code 2FA TOTP (pour les actes critiques de libération). |
| 3 | Tenter de signer en laissant le champ du motif vide ou sans saisir le mot de passe. | Clic **Signer** avec champs vides | Le système refuse l'action et met les champs manquants en évidence rouge : *« Le mot de passe et le motif légal sont obligatoires »*. |
| 4 | Renseigner les éléments :<br>- **Mot de passe :**<br>- **Motif légal (Meaning) :** | `Admin123!`<br>Sélectionner : *« J'approuve et engage la responsabilité pharmaceutique en tant que Directeur Technique »* | Champs validés. |
| 5 | Cliquer sur le bouton **`Sceller et Apposer la Signature Électronique`**. | Clic bouton | 1. Le système vérifie les identifiants avec l'algorithme Argon2id.<br>2. La signature est calculée et scellée avec le hash du document.<br>3. La modale se referme et affiche la notification de succès verte : *« Signature 21 CFR Part 11 scellée avec succès »*. |
| 6 | Vérifier dans l'Audit Trail. | Consultation 🛡️ | Événement enregistré : `DOSSIER_PDT_SIGN` avec :<br>- **Signataire :** `pdt@pharma.dz`<br>- **Motif légal :** Libellé exact choisi<br>- **Horodatage UTC/Local :** Timestamp de signature. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-SIG-01.png`

---

#### Test Ref : `OQ-SIG-02`
* **Titre :** Vérification de la cartouche de signature visuelle sur les documents PDF exportés.
* **Exigence Réglementaire :** 21 CFR §11.50(a), §11.50(b) (Visibilité de la signature sur tout format lisible par l'homme).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Cliquer sur le bouton **`Exporter le Dossier Officiel & Attestation (PDF/A)`**. | Clic bouton export | Le fichier PDF certifié est téléchargé. |
| 2 | Ouvrir le document PDF téléchargé et se positionner sur la page finale d'approbation. | Ouverture PDF | Une cartouche officielle de signature électronique conforme 21 CFR Part 11 est visible et inamovible :<br>┌─────────────────────────────────────────────────────────────┐<br>│ **SIGNATURE ÉLECTRONIQUE CONFORME 21 CFR PART 11 / ALCOA+** │<br>│ **Signataire :** Dr. Yacine Benkhalid (Directeur Technique) │<br>│ **Date & Heure :** 2026-11-24 07:42:00 UTC+01:00           │<br>│ **Motif :** Approbation & Responsabilité Pharmaceutique     │<br>│ **Empreinte Doc (SHA-256) :** `a4f8e91c...b29d83`          │<br>│ **Certificat d'Intégrité :** SANAD-CA-2026-TRUSTED          │<br>└─────────────────────────────────────────────────────────────┘ |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-SIG-02.png`

---

### MODULE 12 : QUALIFICATION ERGONOMIQUE MULTI-BREAKPOINTS & INTÉGRITÉ VISUELLE ALCOA+

#### Test Ref : `OQ-UI-01`
* **Titre :** Vérification de l'intégrité visuelle ALCOA+ (Lisibilité / Non-scission des boutons et badges) et adaptabilité multi-résolutions.
* **Exigence Réglementaire :** ALCOA+ (*Legible / Lisible* — Les données réglementaires, statuts et contrôles doivent rester non tronqués, sans scission anarchique de texte, quelle que soit la résolution du poste de travail).
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).
* **Résolutions de Test :** 1920×1080 (Desktop), 1366×768 (Laptop Standard), 1200×800 (Laptop Compact / iPad Pro), 992×768 (Tablette).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Se connecter en Directeur Technique à la résolution 1920×1080 et naviguer sur le module **Dossiers d'Enregistrement (CTD)**. | Viewport 1920×1080 | • Carte de dossier : Le code dossier (`DOS-2026-PARAC-NF`), le délai (`J-48`) et le statut (`EN PRÉPARATION`) sont affichés sur une seule ligne sans scission de texte.<br>• Barre d'outils centrale : Alignée sur une seule ligne fluide.<br>• Frise Smart Planning : Les 6 jalons (`J-240` à `J-0`) forment un ruban chronologique continu.<br>• Volet d'Aperçu : Les onglets (`📄 Pièce`, `📋 Fiche ANPP`, `🛠️ Atelier & Visa`) et le bouton `✕ Alt+P` sont nets et alignés sans chevauchement ni débordement.<br>• Cartes de paramétrage Admin Lab & aperçus GED (`.pdf-sim-page`) : Les textes longs et empreintes SHA-256 restent strictement confinés à l'intérieur de leur card sans déborder sur les cards adjacentes. |
| 2 | Redimensionner le navigateur à la résolution Laptop Standard (**1366×768**). | Viewport 1366×768 | • Les boutons de barres d'outils restent strictement sur 1 rangée horizontale défilante (aucun empilement vertical parasite sur 3 ou 7 lignes).<br>• Aucun badge ou bouton ne subit de retour à la ligne au milieu d'un mot ou d'un chiffre. |
| 3 | Naviguer vers le module **Dispositifs Médicaux (DDM)** et tester la résolution **1200×800**. | Viewport 1200×800 | • Les boutons de filtre de classe (`Classe I`, `Classe IIa`, `Classe IIb`, `Classe III`) sont affichés d'un seul bloc, sans coupure en syllabes (`CLAS` / `SE I`).<br>• Les badges du tableau (`Classe IIa`, `🏭 Fabrication Locale`, `En Enregistrement`) conservent leur intégrité visuelle sans retour à la ligne.<br>• Le volet d'aperçu latéral se convertit en **slide-over drawer** rétractable (`Alt+P`), préservant 100% de la largeur utile du tableau central. |
| 4 | Tester la résolution **992×768** sur le module **Agréments Corporate (Décret 21-82)**. | Viewport 992×768 | • Le sélecteur de rôle démo se masque automatiquement pour éviter l'écrasement de la barre supérieure.<br>• Le pied de page masque les métriques secondaires pour ne conserver que l'heure UTC+1 d'Alger.<br>• Les badges `[S] Standard`, `[E] Éliminatoire Tabadol` et `J-180 / J-90` ne sont jamais coupés. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-UI-01-DESKTOP.png`, `SCR-OQ-UI-01-LAPTOP.png`, `SCR-OQ-UI-01-COMPACT.png`, `SCR-OQ-UI-01-TABLET.png`

---

#### Test Ref : `OQ-UI-02`
* **Titre :** Vérification de l'affichage des intitulés réglementaires officiels complets au survol (Infobulles GxP).
* **Exigence Réglementaire :** ALCOA+ (*Accurate / Exact* & *Legible / Lisible*) & GAMP 5 — Tout texte législatif ou réglementaire cité de façon compacte dans l'interface (badge, bouton, tableau, barre d'outils ou Veille Juridique) doit permettre à l'utilisateur de consulter son intitulé officiel intégral (numéro, dates hégirienne et grégorienne, référence JORADP) au survol sans encombrer l'espace de travail.
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Sur le module **Dossiers d'Enregistrement (CTD)**, survoler avec la souris un badge réglementaire dans l'arborescence ou le tableau (ex. `Décret 20-325`, `Arrêté 10 Mai`, `Décret 20-324`). | Curseur sur badge | • Le curseur prend l'aspect d'aide (`cursor: help`) et un soulignement pointillé discret apparaît.<br>• Une infobulle native (`title`) affiche l'intitulé officiel complet du texte ainsi que sa référence JORADP. |
| 2 | Ouvrir la modale **📜 Veille Juridique**, survoler une référence légale et cliquer sur le bouton **« 📄 PDF (… Ko) »** d'une ligne directrice ANPP (`LD-DVIV04/V01`, `ANPP-BPPV-V2`, etc.). | Clic sur `📜 Veille Juridique` & bouton `📄 PDF` | • Chaque ligne du corpus affiche la référence et son titre ; le survol révèle l'intitulé complet enrichi.<br>• Les **19 Guidelines officielles ANPP** sont indexées avec leur fichier PDF complet stocké en base (`regulatory_watch_items.document_pdf` + SHA-256), ouvrable hors-ligne via `GET /api/v1/regulatory-watch/{itemId}/pdf` (**HTTP 200**, `application/pdf`). |
| 3 | Naviguer vers **Agréments Corporate (Décret 21-82)** et **Variations (LD-DEPP07/V01)** et survoler les mentions réglementaires. | Navigation onglets | • Les mentions dynamiques (`Décret 21-82`, `LD-DEPP07/V01`, `Arrêté 22/09/2025`, `21 CFR Part 11`) reçoivent automatiquement leur intitulé officiel complet au survol via le `MutationObserver`. |
| 4 | Ouvrir la modale **🛡️ Audit Trail**, saisir la poignée droite d'un en-tête de colonne (`Horodatage UTC` ou `Cible / Entité`) et la faire glisser horizontalement, puis double-cliquer sur une poignée. | Clic-glisser sur `.audit-col-resizer` | • Le curseur passe en `col-resize` et la colonne s'élargit ou se rétrécit en temps réel (minimum 60px) avec persistance dans `localStorage`.<br>• Le double-clic sur une poignée réinitialise toutes les largeurs par défaut. |
| 5 | Consulter les checklists dans **Dossiers CTD**, **Agréments Corporate (Décret 21-82)** et la **Grille de Recevabilité DM (13 points)**. | Inspection des exigences | • Chaque pièce éliminatoire (`requirement_level = 'E'` / obligatoire) affiche un badge discret `.badge-eliminatoire-discret` (`Éliminatoire` ou `[E] Éliminatoire`) avec infobulle explicative au survol, sans encombrer la ligne. |
| 6 | Sur les écrans **Dossiers CTD** et **Agréments Corporate (Décret 21-82)** à `1366×768`, vérifier la barre d'outils centrale (`#main-toolbar`), les menus déroulants (`▾`) et les sous-onglets du volet d'aperçu Corporate. | Clic sur menus déroulants | • Tous les boutons de `#main-toolbar` (CTD : `✍️ Visa PDT`, `🚀 E-Services ▾`, `💰 Redevances ▾`, `⚙️ Dossier ▾` ; Corporate : `📁 Vues ▾`, `📤 Pièces ▾`, `🏛️ Tabadol ▾`, `🔄`, `🔐`, `👁️`) tiennent intégralement dans la largeur visible sans débordement.<br>• Les 4 sous-onglets du volet Corporate (`📋 Checklist`, `📝 e-Form`, `🌐 Tabadol`, `🏛️ MIPH`) restent visibles sans troncature.<br>• Chaque menu déroulant s'ouvre proprement au-dessus du contenu et se ferme au clic extérieur ou sur `Échap`. |
| 7 | Tester l'accès à l'**Audit Trail** (`AUDIT_VIEW`) avec un compte **Pharmacien Assistant** (`pharmacien_assistant`) hors période d'intérim, puis durant un mandat d'intérim DT actif (`dt_delegations`). | Compte `pharmacien_assistant` | • **Hors intérim :** L'accès à `GET /api/v1/audit/logs` est bloqué (**HTTP 403**) et le bouton Audit Trail n'est pas actif.<br>• **Durant un intérim DT actif :** La permission `AUDIT_VIEW` est dynamiquement octroyée pour la durée du mandat (`start_date` à `end_date`) et révoquée automatiquement dès la clôture/révocation du mandat. |
| 8 | Tester la signature GED (`/api/v1/ged/documents/{id}/sign-dt`) par le **DT intérimaire** (`pharmacien_assistant` avec mandat actif) sur un document *Qualité / Production* (`02_Assurance_Qualite`, `03_Developpement_Production`, `04_Controle_Qualite`) vs un document *Affaires Réglementaires* (`01_Affaires_Reglementaires`). | Mandat intérim actif | • **Qualité & Production (`02_`, `03_`, `04_`) :** Signature acceptée (**HTTP 200**) avec mention `[Intérim DT — Mandat ...]` dans la déclaration scellée.<br>• **Hors périmètre (`01_Affaires_Reglementaires`) ou hors intérim :** Bloqué (**HTTP 403**). |
| 9 | Hors période d'intérim : dans la modale **Registre des Mandats & Habilitations** du Parapheur DT, créer une **Délégation Permanente Ciblée** (`NOTE-HAB-DT-2026-01`) au profit d'un `pharmacien_assistant` sur `02_Assurance_Qualite` et `03_Developpement_Production`, puis tester la signature GED depuis l'interface GED. | Habilitation permanente active (hors intérim) | • **Création avec `01_Affaires_Reglementaires` :** Refusée (**HTTP 400**).<br>• **Signature GED sur `02_` / `03_` :** Bouton & modale de signature accessibles en GED, scellement réussi (**HTTP 200**) avec mention `[Par délégation permanente DT — Réf. NOTE-HAB-DT-2026-01]`.<br>• **Après révocation ou sur `01_` :** Bloqué (**HTTP 403**). |
| 10 | Déclencher une confirmation, une saisie de motif et une notification de succès/erreur dans les modules (ex. création/révocation de délégation, changement de rôle Admin, soumission/scellement workflow, veille réglementaire, frais ANPP). | Actions UI diverses | • **Zéro boîte native :** Aucune fenêtre native du navigateur (`alert`, `confirm`, `prompt`) n'apparaît.<br>• Toutes les confirmations et saisies passent par la modale unifiée `#modal-universal-dialog` (`showConfirmModal` / `showPromptModal`) ou `#modal-revoke-delegation`, et les retours utilisent `showToast(...)` ou `showNotifyModal(...)`. |
| 11 | Dans les modules **Dispositifs Médicaux (DDM)** et **Dossiers CTD (DEPP)**, cliquer sur **« 📥 ANPP (.docx) »**, **« 💶 BV (.docx) »**, **« 📊 Canevas Officiel (.xlsx) »**, **« 📥 DEPP02 (.docx) »**, **« 📥 Pré-soumission (.docx) »**, **« 🧾 Structure Prix (.docx) »** et **« 📋 Récépissé PP (.docx) »**. | Fiche DM & Dossier CTD | • Téléchargement effectif de fichiers `.docx` et `.xlsx` basés sur les gabarits officiels téléchargés depuis `anpp.dz` (dont le bordereau de versement homologation DM `300 000 DA`, la déclaration journalière DM `.xlsx` et les 9 formulaires DEPP incluant `Pré-soumission`, `Structure de prix` et `Récépissé PP`, embarqués et pré-remplis côté serveur avec les données de l'établissement, du produit et des cases cochées `☑`).<br>• Archivage automatique en GED (`01_06_Correspondances_ANPP`, statut `BROUILLON`) des bordereaux de versement (`bv-*`) et des formulaires DEPP officiels (hors modèle `Structure Prix`) avec notification toast du code GED. |
| 12 | Dans **Dispositifs Médicaux (DDM)**, cliquer sur **« 📦 Lot DCE »**, saisir un lot importé (`LOT-2026-881`), cocher **« 🤝 Reliance Tests Labo (ANPP) »** (`EDQM` / `OMCL-2026-77`), soumettre et tester les boutons **Autres Formulaires & Canevas Officiels DCE (ANPP)** ; puis dans la barre du **Parapheur DT**, cliquer sur **« 📥 Fiche DVTIV PDT/QPPV (.docx) »** et vérifier la GED (`04.01 Pharmacovigilance`) ainsi que la checklist Exploitation (`EXP.PV.01`). | Lot DM importé, Reliance Labo & PDT/QPPV | • Enregistrement `POST /api/v1/lot-releases` (**HTTP 201**) avec persistance `is_reliance_lab` / `reliance_lab_authority` et téléchargement du bordereau officiel DCE (`ANPP-DCE-Reception-DM-Importes_*.docx`) pré-rempli + archivage GED (`02_02_Certificats_BPF_ISO`, `BROUILLON`), ainsi que des certificats/déclarations DCE (`01_06_Correspondances_ANPP`, `BROUILLON`), tandis que `Composition Dossier` et `CA SR Secondaire` restent des modèles en téléchargement direct.<br>• Téléchargement direct de la fiche officielle DVTIV (`ANPP-DVTIV-Base-PDT-QPPV_*.docx`) pré-remplie (nom, adresse/wilaya, mentions de statut inutiles et options PSMF/PSMF national `Présence`/`Absence` barrées via `<w:strike/>`, titres protégés contre les orphelins via `<w:keepNext/>`), **archivage automatique en GED** au statut `BROUILLON` (*À signer*), **pré-rattachement** automatique à l'item `EXP.PV.01` au statut `rattache` (sans validation automatique avant signature/revue qualité), et notification toast de confirmation. |
| 13 | Dans un **Dossier CTD**, cliquer sur **« 🤝 Reliance »**, activer le parcours Confiance Réglementaire (`EMA`, `enregistrement`, `EMEA/H/C/005432`) et enregistrer. | Dossier CTD (`NI` / `NF`) | • Enregistrement `PUT /api/v1/dossiers/{id}/reliance` (**HTTP 200**), journalisation `DOSSIER_RELIANCE_UPDATED` dans l'Audit Trail et affichage du badge **`🤝 Reliance (EMA)`** dans l'en-tête du dossier. |
| 14 | Ouvrir le menu utilisateur puis **« 🚨 Rappels de Lots 24h (ANPP) »**, déclarer un rappel ou exercice à blanc (`CLASSE_I`), cliquer sur **« 📢 Notifier ANPP (24h) »** puis **« 🔒 Clôturer & PV GED »**. | Rappel `Biomox 1g` / `LOT-RCL-01` | • Création (`POST /api/v1/recalls`, **HTTP 201**), horodatage ANPP (`within_24h_sla: true`) et clôture avec **archivage automatique du PV de retrait/destruction dans la GED (`04_03_Rappels_Lots`)** et traçabilité Audit Trail. |
| 15 | Ouvrir le menu utilisateur puis **« 🔍 Inspections & CAPA (LD-DVIV04) »**, enregistrer un écart `CRITIQUE`, soumettre le **Plan CAPA** puis cliquer sur **« 🔒 Clôturer & GED »**. | Observation `INSP-2026-01` (`CRITIQUE`) | • Création (`POST /api/v1/inspections/findings`, **HTTP 201**), soumission CAPA (`capa_soumis`) et clôture avec **archivage automatique de la fiche CAPA dans la GED (`02_04_CAPA_Deviations`)** et traçabilité Audit Trail. |
| 16 | Passer un produit au statut **`suspendu`** (`PUT /api/v1/regulatory-status/dm/{id}`), tenter une libération de lot DCE sans motif, puis contourner en tant que **PDT** avec un motif justifié. | DM `suspendu` + Lot DCE | • Sans motif ou hors rôle PDT : blocage **HTTP 409 Conflict** (`pdt_override_only: true`).<br>• Avec rôle **PDT** et `pdt_override_reason` saisi via `showPromptModal` : création autorisée (**HTTP 201**) avec persistance du motif de dérogation et trace Audit Trail. |
| 17 | Cliquer sur **`✏️ Saisir Structure Prix`** (dans un dossier PP), **`✏️ Compléter QPPV/PSMF`** (dans le Parapheur DT), **`✏️ Compléter SA / Lots`** ou **`✏️ Saisir CA SR Secondaire`** (dans la modale DCE) -> Renseigner les champs, cliquer sur **Enregistrer brouillon**, fermer puis réouvrir le formulaire, modifier une valeur et cliquer sur **Enregistrer & Générer document**. | 4 formulaires brouillons ANPP | • Les données restent en statut **`brouillon`** (toujours modifiables sans verrouillage), persistent entre deux ouvertures (`GET`/`PUT /api/v1/anpp-drafts/{kind}`) et sont injectées automatiquement dans le `.docx`/`.xlsx` officiel téléchargé. |
| 18 | Dans la modale **Veille Réglementaire**, dans le menu utilisateur ou dans le **Cockpit IT** (`super_admin_editeur` / `admin_systeme_local`), cliquer sur **`📄 Gabarits ANPP (.docx/.xlsx)`**, cliquer sur **`👁️ Visualiser`** pour prévisualiser un modèle `.docx`/`.xlsx`, remplacer un gabarit (portée `Établissement` pour RA/PDT ou `🌐 Global` pour SuperAdmin SaaS) avec motif puis cliquer sur **`↩️ Défaut`**. | 28 gabarits ANPP (`anpp_template_overrides`) | • L'aperçu structuré (paragraphes, tableaux Word ou feuilles Excel) s'affiche en modale (`GET /api/v1/anpp-templates/{name}/preview`) ; le nouveau modèle est stocké en base (`SHA-256` + version + auteur) et utilisé immédiatement **sans recompilation ni redémarrage**, avec journalisation Audit Trail et restauration possible vers `go:embed`. |
| 19 | Ouvrir n'importe quelle modale de l'application (ex. *Veille Réglementaire*, *Gabarits ANPP*, *Brouillon ANPP*, *Parapheur DT*, *Rappels de Lots*, *Confirmation*), puis la déplacer par sa barre d'en-tête et la redimensionner par ses bords/angles. | Toutes les modales (`.modal-overlay > .modal`) | • Chaque modale se déplace librement dans la fenêtre via glisser-déposer sur `.modal-header` et se redimensionne sur les 8 directions (`.modal-resize-edge`) sans sortir du viewport. |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-UI-02-TOOLTIPS.png`

---

#### Test Ref : `OQ-CORP-02`
* **Titre :** Vérification de l'alignement réglementaire Décret exécutif n° 21-82 (5ᵉ catégorie Exportation, parcours Fabrication en 2 étapes, baux notariés généralisés et Veille Juridique 9 Piliers).
* **Exigence Réglementaire :** Décret exécutif n° 21-82 (Art. 2, 12, 14, 16, 24), Arrêtés d'application 2021–2025/2026 (Importation 300 m²/90 m²/390 m², Distribution BPDG, Exploitation, Fabrication 2 étapes) & ALCOA+.
* **Rôle Requis :** Pharmacien Directeur Technique (`pdt@pharma.dz`).

| Étape | Action de l'Auditeur (Navigation UI) | Données d'Entrée | Résultat Attendu (Acceptance Criteria) |
| :---: | :--- | :--- | :--- |
| 1 | Ouvrir le module **Agréments Corporate (Décret 21-82)** et vérifier l'arborescence de gauche. | Clic sur `🏛️ Agréments MIPH` | • Les 5 catégories officielles sont présentes : `Fabrication`, `Importation`, `Distribution`, `Exploitation`, et `🌍 Exportation Pharmaceutique (Art. 12)`. |
| 2 | Cliquer sur `➕ Nouvelle Demande` et inspecter les sélecteurs **Catégorie** et **Nature de la Demande**. | Modale Création | • La catégorie `EXPORTATION` (`CNRC 702103/702106`) est sélectionnable.<br>• Les démarches Fabrication en 2 étapes (`Agrément Préalable de Réalisation` vs `Agrément d'Ouverture Définitive`) ainsi que `Décision d'Exercice PDT` et `Assistant` sont présentes. |
| 3 | Créer une demande `EXPORTATION` (`AGREMENT_INITIAL`) et ouvrir sa checklist. | Création dossier Export | • Le formulaire est `eForm-MIPH-EXPORTATION`.<br>• La checklist génère **12 exigences unitaires bloquantes `[E]`** (1 pièce = 1 document : `EXT.ADM.01` Statuts, `EXT.ADM.02` CNRC 702103/702106, `EXT.ADM.03` Extrait de rôle, `EXT.ADM.04` CNAS/CASNOS, `EXT.ADM.06` Titre de propriété/bail notarié, `EXT.PDT.01` à `03` PDT, etc.). |
| 4 | Ouvrir ou créer un dossier `IMPORTATION`, `DISTRIBUTION`, `EXPLOITATION` ou `FABRICATION (PREALABLE_REALISATION)` et vérifier la granularité des pièces. | Dossiers Corporate | • Chaque document (Statuts, CNRC, Extrait de rôle, CNAS/CASNOS, Bail notarié/Propriété, Diplôme PDT, CNOP, Contrat PDT) dispose de sa propre ligne unitaire (`15` pts Import, `13` pts Distribution, `11` pts Exploitation, `10` pts Préalable Fabrication). |
| 5 | Ouvrir la modale **📜 Veille Juridique**. | Clic `📜 Veille Juridique` | • Le corpus affiche sans doublons les textes officiels des **9 Piliers** (Loi 18-11, Décret 21-82, Arrêtés 2021–2026, Décret 22-247 BPF, Décret 21-551, `LD-DEPP07/V01`, etc.). |

* **Résultat de l'Auditeur :** [ ] PASS  |  [ ] FAIL  |  [ ] DÉVIATION
* **Preuve Documentaire :** `SCR-OQ-CORP-02-EXPORT.png`, `SCR-OQ-CORP-02-VEILLE.png`

---

### OQ-PORTAL-01 — Portail d'Accès SPA Mobile-First, Sas Confidentiel & Redirection `/app`
* **Référence CDC :** Sections 6.1, 7.1 §6, Charte Graphique SANAD PHARMA & Support Trilingue FR/AR/EN.
* **Objectif :** Vérifier que le portail vitrine SPA servi à la racine `/` est protégé par le sas confidentiel (`GATE_PASSCODE`), fonctionne en mode Mobile-First responsive (FR/AR RTL/EN + Mode Nuit), redirige l'utilisateur vers `/app` via le bouton « Connexion », neutralise l'accès commercial à `/` en `APP_ENV=production` + `DEPLOYMENT_MODE=on-premise` (redirection 302 vers `/app`), et enregistre les demandes Démo/Contact via `POST /api/v1/public/lead`.
* **Données d'entrée :** Code sas `Homolog2006!VIP`, bascule `FR` / `عربي` (`dir="rtl"`) / `EN`, viewport mobile `375px` et desktop `1280px`, soumission d'une demande Démo (`full_name`, `email`, `lead_type=demo`).
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Accéder à `GET /` et `GET /app` sans cookie de sas lorsque `GATE_PASSCODE` est configuré ➔ Vérifier l'affichage exclusif de `gate.html` (aucun HTML métier ni `/portal/*` exposé).
  2. Saisir le code sas `Homolog2006!VIP` et valider ➔ Vérifier le déverrouillage et le chargement de la SPA portail sur `/` (ou de l'application sur `/app`).
  3. Tester la barre de navigation SPA sur mobile (`375px`, menu hamburger) et desktop (`1280px`) à travers les 6 vues (`#/accueil`, `#/plateforme`, `#/conformite`, `#/offres`, `#/demo`, `#/contact`), la bascule `FR` / `عربي` (`dir="rtl"`) / `EN` et le `Mode Nuit` ; vérifier sur `#/plateforme` la mention explicite du mode clair/sombre (`plat.p4Desc`), du caractère optionnel du module 08 (`Assistant Rédactionnel IA (Option)` / `مساعد التحرير الذكي (اختياري)` / `AI Drafting Assistant (Optional)`), des encarts nouveautés **Recherche Plein Texte bilingue FR/AR** (`plat.ftsTitle`) et **SMQ ISO 13485:2016** (`plat.isoTitle`), ainsi que la mise à jour de `mod.m5d`, `mod.m7d`, `conf.c3d` (`#/conformite`) et `off.o2d` (`#/offres`) dans les 3 langues.
  4. Cliquer sur **« Connexion »** ➔ Vérifier la redirection vers `/app` (écran d'authentification `#screen-login`).
  5. Remplir et soumettre le formulaire **Démo / Onboarding** (`#/demo`) ➔ Vérifier la réponse HTTP `201 Created` de `POST /api/v1/public/lead`, la persistance dans `public_leads` et le toast de confirmation in-app.
  6. Vérifier le comportement en `APP_ENV=production` + `DEPLOYMENT_MODE=on-premise` ➔ `GET /` retourne une redirection `302 Found` vers `/app`, sauf si `ENABLE_PORTAL=true` est explicitement défini (et inversement `ENABLE_PORTAL=false` force la redirection même en `saas`).
* **Critères d'acceptation ALCOA+ :** Aucune fuite de code applicatif avant déverrouillage du sas ; zéro alerte native navigateur ; accessibilité tactile mobile (≥ 44px) et parité trilingue FR/AR/EN vérifiées.

---

### OQ-SAAS-01 — Console Super-Admin Éditeur, Abonnements, Facturation DZD & Relances
* **Référence CDC :** Jalon 2.9 (`saas_accounts`, `subscriptions`, `subscription_invoices`, `saas_notifications_relances`).
* **Objectif :** Vérifier que le rôle `super_admin_editeur` accède à un espace exclusif sans accès aux données métier, gère les Comptes Groupes, provisionne des unités en un clic, envoie des relances clients, et valide les preuves de paiement DZD téléversées par les clients.
* **Données d'entrée :** Compte `super_admin_editeur`, compte `admin_laboratoire`, justificatif PDF/PNG de virement (`VIR-CPA-2026-8841`).
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Se connecter en tant que `super_admin_editeur` ➔ Vérifier le masquage de tous les onglets métier (CTD, GED, SMQ, Admin Lab, Cockpit IT) et l'ouverture directe de la vue **« 🌐 SaaS Éditeur »** (`#/super-admin`).
  2. Dans **« 📊 Tableau de Bord & Alertes »**, vérifier l'affichage des KPIs synthétiques et cliquer sur **« 📣 Relancer »** sur une alerte tenant ➔ Vérifier l'enregistrement de la relance in-app (et email si `SMTP_HOST` configuré).
  3. Dans **« 🏢 Comptes Groupes & Abonnements »**, créer un Compte Groupe (`suite_eqms`, cycle `annual`, `1 200 000 DZD`, facture initiale cochée) puis cliquer sur **« 🏭 + Provisionner Unité »** (slug, raison sociale, sous-domaine `<slug>.sanad.dz` / domaine personnalisé, admin initial) ➔ Vérifier la création de l'organisation et de son `admin_laboratoire`.
  4. Se connecter en `admin_laboratoire`, ouvrir **« 💳 Mon Abonnement & Factures DZD »**, cliquer sur **« 📤 Téléverser Preuve »** et joindre le justificatif PDF ➔ Vérifier le passage au statut `Preuve à valider` et la notification immédiate côté Super-Admin.
  5. Revenir en `super_admin_editeur` → **« 💳 Facturation DZD & Preuves »**, cliquer sur **« 👁️ Justificatif »** puis **« ✅ Valider »** ➔ Vérifier le passage au statut `Payée / Acquittée`, la prolongation automatique de l'abonnement et la disponibilité de la facture officielle imprimable (**« 🖨️ Facture »**).
  6. Dans **« 🏭 Unités, Domaines & Quotas »**, sélectionner l'unité et cliquer sur **« 🔑 Réinit. MDP Admin »** ➔ Saisir un nouveau mot de passe (≥ 8 car.) et un motif obligatoire ➔ Valider. Vérifier le hachage **Argon2id**, la révocation immédiate des sessions actives de cet administrateur, la propagation automatique sur le Silo dédié (si applicable) et la trace `SUPER_ADMIN_RESET_ADMIN_PASSWORD` dans l'Audit Trail.
* **Critères d'acceptation ALCOA+ :** Cloisonnement strict (HTTP `403` pour tout non-`super_admin_editeur` sur `/api/v1/super-admin/*`) ; cloisonnement physique des fichiers CAS par tenant (`baseDir/tenants/<organization_id>/ab/cd/<sha256>`) ; résolution de sous-domaine/domaine personnalisé (`/api/v1/public/tenant-by-host`) et prise en charge du déploiement Silo Docker dédié (`deploy/docker-compose.silo.yml`) ; zéro suppression de données ou blocage d'Audit Trail / export `.sanad` à l'expiration.

---

### OQ-SAAS-RESET-01 — Réinitialisation du Mot de Passe Admin Labo par le Super-Admin (Argon2id & Propagation Silo)
* **Référence CDC :** Console Super-Admin Éditeur & Gestion des Accès (`/api/v1/super-admin/units/{unitId}/reset-admin-password`, `web/js/super_admin.js`, `internal/auth/password.go` Argon2id).
* **Objectif :** Vérifier que le `super_admin_editeur` peut réinitialiser le mot de passe d'un administrateur de laboratoire (ou utilisateur ciblé) avec motif obligatoire, hachage **Argon2id**, révocation immédiate des sessions actives, propagation automatique vers un Silo Docker dédié (`dedicated_silo`) et journalisation immuable dans l'Audit Trail.
* **Données d'entrée :** Compte `super_admin_editeur`, unité mutualisée (`shared_db`) et unité Silo dédié (`dedicated_silo`), compte cible `admin_lab`, nouveau mot de passe ≥ 8 caractères (ex. `NewArgon2Pass2026!`), motif `"Support client — perte d'accès Admin Labo"`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Ouvrir une session active avec le compte `admin_lab` du laboratoire cible.
  2. Se connecter en tant que `super_admin_editeur` ➔ Onglet **« 🏭 Unités, Domaines & Quotas »** ➔ Sélectionner l'unité cible.
  3. Cliquer sur **`🔑 Réinit. MDP Admin`** ➔ Vérifier l'ouverture de la modale déplaçable/redimensionnable `modal-sa-reset-pwd` pré-remplie avec un mot de passe généré (`🎲 Générer`).
  4. Tester les contrôles bloquants : saisir un mot de passe `< 8` caractères ou laisser le motif vide et cliquer sur **`✅ Réinitialiser`** ➔ Vérifier le blocage avec toast d'avertissement (HTTP `400`).
  5. Renseigner un mot de passe valide (`NewArgon2Pass2026!`) et le motif obligatoire, puis cliquer sur **`✅ Réinitialiser`** ➔ Vérifier l'ouverture de la modale récapitulative **`🔑 Mot de Passe Réinitialisé`** avec le bouton **`📋 Copier les accès`** et, pour un Silo dédié, la mention `✅ Nouveau mot de passe propagé automatiquement vers le Silo dédié`.
  6. Vérifier que la session `admin_lab` ouverte à l'étape 1 est immédiatement révoquée (`DELETE FROM sessions`), que la connexion avec l'ancien mot de passe échoue, et que la connexion avec le nouveau mot de passe réussit (y compris sur l'URL du Silo dédié).
  7. Vérifier la présence de l'entrée **`SUPER_ADMIN_RESET_ADMIN_PASSWORD`** dans `audit_logs` (contenant `target_email`, `target_role`, `reason`, `silo_synced`, sans jamais exposer le mot de passe en clair) et le rejet HTTP `403` si un utilisateur non-`super_admin_editeur` appelle l'endpoint.
* **Preuve Documentaire :** `SCR-OQ-SAAS-RESET-01-MODAL.png`, `SCR-OQ-SAAS-RESET-01-RESULT.png`.
* **Critères d'acceptation ALCOA+ :** Hachage exclusif **Argon2id** (`$argon2id$v=19$...`) ; révocation atomique des sessions actives ; motif obligatoire tracé en Audit Trail sans fuite du secret ; propagation sécurisée vers le Silo dédié ; aucune boîte native (`alert`/`confirm`/`prompt`).

---

### OQ-DT-GROUPE-01 — Feature Flags Optionnels & Bascule Multi-Unités DT Groupe
* **Référence CDC :** Jalon 2.9 (`dt_groupe_unit_access`, `sessions.active_organization_id`, `RequireFeatureFlag`).
* **Objectif :** Vérifier le verrouillage des modules optionnels non souscrits (`eqms_enabled`, `ai_assistant_enabled`, `fts_enabled`) et la bascule de session du `directeur_technique` entre plusieurs unités de son Groupe.
* **Données d'entrée :** Unité avec `eqms_enabled = false`, utilisateur `directeur_technique` habilité sur 2 unités via `dt_groupe_unit_access`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Sur une unité `core_rim` (`eqms_enabled = false`), tenter un appel `GET /api/v1/dm/qms/overview` ➔ Vérifier le rejet HTTP `403 Forbidden`.
  2. Depuis la Console Super-Admin, accorder l'accès multi-unités à un `directeur_technique` via **« ⚖️ Habilitations DT Groupe »**.
  3. Se connecter avec ce `directeur_technique`, cliquer sur **« ⚖️ Unités Groupe »** dans la barre supérieure ➔ Vérifier l'affichage des KPIs consolidés (dossiers ouverts, alertes MV, signatures GED) et cliquer sur **« Basculer »** sur la seconde unité.
  4. Vérifier le rechargement du contexte sur l'unité cible et la présence de l'événement `DT_GROUPE_SWITCH_UNIT` dans l'Audit Trail SHA-256.
* **Critères d'acceptation ALCOA+ :** Habilitation strictement réservée au rôle `directeur_technique` ; traçabilité immuable de chaque bascule d'unité.

---

### OQ-SILO-01 — Gestion des Silos Conteneurisés Dédiés (Control Plane ↔ Silo, 1-Clic & Cycle de Vie)
* **Référence CDC :** Jalon 2.9bis (`048_saas_tenant_isolation_mode.sql`, `053_silo_auto_provisioning.sql`, `deploy/docker-compose.silo.yml`, `cmd/silo-provisioner`, `/api/v1/internal/silo/*`, `/api/v1/super-admin/units/{unitId}/silo-lifecycle`).
* **Objectif :** Vérifier la création d'une unité en mode `dedicated_silo`, la génération du Kit `.env` (avec stockage chiffré AES-256-GCM du jeton côté Control Plane), le déploiement & synchronisation 1-clic sans SSH (`provision-silo` ➔ `/health` ➔ `sync-policy` + `sync-watch`), le pilotage du cycle de vie Docker (`status`, `logs`, `restart`, `start`, `stop`, `upgrade`) et le rejet `401` sans jeton `SILO_CONTROL_TOKEN`.
* **Données d'entrée :** Unité `dedicated_silo` (`silo_base_url`), `SILO_PROVISIONER_URL` + `SILO_PROVISIONER_TOKEN`, `SILO_CONTROL_TOKEN`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Depuis la Console Super-Admin (`#/super-admin`), provisionner une unité en choisissant **« 🛡️ Silo Docker Dédié (DB séparée) »** et son `silo_base_url`.
  2. Dans **« 🏭 Unités, Domaines & Quotas »**, sélectionner l'unité et cliquer sur **« 🚀 Déployer & Sync (1-clic) »** ➔ Vérifier le démarrage du projet `sanad_<slug>` via `cmd/silo-provisioner`, l'attente automatique de `/health` (`UP`), la synchronisation automatique de la licence/utilisateurs et de la veille juridique, ainsi que la trace `SILO_DEPLOYED_AUTO`.
  3. Cliquer sur **« 📡 Ping /health »** et **« 🔄 Sync Licence & Métriques »** ➔ Vérifier la synchronisation directe **sans ressaisie manuelle du jeton** (déchiffrement `silo_control_token_enc`), la mise à jour des compteurs distants et le rejet `401` si le jeton est absent ou invalide côté Silo.
  4. Tester les boutons **Cycle de vie Docker** : **« 📊 État »** (`status`), **« 📜 Logs »** (`logs`), **« 🔄 Redémarrer »** (`restart`), **« ⏹️ Stopper »** (`stop`), **« ▶️ Démarrer »** (`start`) et **« ⬆️ Mettre à jour »** (`upgrade`) ➔ Vérifier l'affichage de la sortie dans la modale déplaçable/redimensionnable et l'audit trail `SILO_LIFECYCLE_*`.
  5. *(Mode manuel de secours)* Cliquer sur **« 🔑 Kit Silo (.env + Docker) »** ➔ Vérifier la génération du `.env.<slug>` et de la commande `docker compose`.
* **Critères d'acceptation ALCOA+ :** Hash SHA-256 + copie chiffrée AES-256-GCM du jeton Silo côté Control Plane ; comparaison en temps constant (`ConstantTimeCompare`) sur le Silo ; validation stricte des slugs et actions sur `silo-provisioner` ; journalisation `SILO_KIT_GENERATED`, `SILO_DEPLOYED_AUTO` et `SILO_LIFECYCLE_*` dans l'Audit Trail.

### OQ-ONBOARD-01 — Demande d'Enregistrement Client (Plan & Options), Activation Super-Admin & Assistant 5 Étapes
* **Référence CDC :** Jalon 2.9ter (`050_public_leads_plan_options.sql`, `web/portal.html`, `web/js/super_admin.js`, `web/js/onboarding.js`, `/api/v1/tenant/onboarding-status`).
* **Objectif :** Vérifier qu'un prospect peut soumettre une demande d'enregistrement avec choix du forfait, cycle, mode et options sans auto-activation, que le Super-Admin l'active en 1 clic avec récapitulatif copiable (et email SMTP optionnel), et que l'Admin Labo dispose de l'assistant guidé non-bloquant en 5 étapes à sa connexion.
* **Données d'entrée :** Formulaire vitrine `#/demo?type=onboarding&plan=core_rim` (avec options `eQMS` + `FTS FR/AR` cochées), compte `super.admin@homolog.dz`, compte `admin_laboratoire` activé.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Ouvrir la vitrine (`/`) puis cliquer sur **« Demander un enregistrement »** dans le Hero (ou **« Choisir ce plan & s'enregistrer »** sur une offre, ou **« 📝 Nouveau laboratoire ? Demander un enregistrement »** sur la page de login `/app`).
  2. Vérifier que le formulaire affiche le type `onboarding`, les sélecteurs **Forfait / Cycle / Mode** et les **4 options à la carte**, sans aucun prix public affiché (mention *« Sur devis »*) et sans champ d'agrément MIPH obligatoire. Soumettre la demande ➔ Vérifier le toast de confirmation précisant l'activation par le Super-Admin.
  3. Se connecter en tant que `super.admin@homolog.dz` (`/app`) ➔ Vérifier le badge rouge sur **« 📣 Leads Vitrine & Demandes »** et la ligne d'alerte **`🔴 NOUVEAU`** sur le Tableau de Bord. Ouvrir **« 📣 Leads Vitrine & Demandes »**, vérifier l'affichage du badge `📝 Enregistrement`, du plan et des options demandées. Cliquer sur **« 📄 Devis DZD »**, saisir le montant HT et valider ➔ Vérifier la génération du devis **PDF A4** `DEV-YYYY-...` conforme à la réglementation algérienne (RC, NIF, NIS, AI, RIB, HT, TVA 19 %, TTC, arrêté en toutes lettres, art. 258 timbre) via `/quote/render`, le passage au statut `quote_sent`, puis `quote_accepted` après accord client. Cliquer enfin sur **« ✅ Activer »** ➔ Vérifier le pré-remplissage de la modale Compte Groupe + Options + montant du devis, puis l'enchaînement sur **« Provisionner une Unité »** et l'affichage final du récapitulatif **copiable** des accès (URL, Email, Mot de passe) et du statut SMTP.
  4. Se connecter avec le compte `admin_laboratoire` nouvellement activé ➔ Vérifier l'apparition de la modale déplaçable/redimensionnable **« 🚀 Assistant de Démarrage Laboratoire »** (5 étapes : Établissement/Projet MIPH, 2FA TOTP, Équipe RBAC/PDT, 1er Produit/DM, 1er Document GED) et du bouton `🚀 Démarrage (X/5)` dans l'en-tête.
* **Critères d'acceptation ALCOA+ :** Aucune auto-création de compte ni d'organisation sans validation explicite du `super_admin_editeur` ; traçabilité `TENANT_PROVISIONED` dans l'Audit Trail ; modale d'onboarding conforme (déplaçable/redimensionnable, sans boîte native `alert`/`confirm`/`prompt`).

### OQ-WATCH-02 — Veille Juridique Centralisée (Socle Global Sans Duplication), Textes Privés & Diffusion Silos / `.pkg`
* **Référence CDC :** Veille Juridique Centralisée & Hybride (`052_global_regulatory_watch.sql`, `tenant_watch_assessments`, `/api/v1/super-admin/regulatory-watch`, `/api/v1/internal/silo/sync-watch`, `web/js/super_admin.js`, `web/js/regulatory_watch.js`).
* **Objectif :** Vérifier que le Super-Admin SaaS publie et met à jour les textes officiels (JORADP / Guidelines ANPP + PDF) depuis un point unique (`organization_id IS NULL`) sans duplication entre tenants mutualisés (`shared_db`), que chaque laboratoire conserve sa propre évaluation de conformité et peut gérer ses textes privés en toute isolation, et que la diffusion vers les Silos dédiés (`sync-watch`) et l'export `.pkg` sont opérationnels.
* **Données d'entrée :** Compte `super.admin@homolog.dz`, deux comptes tenants mutualisés distincts (`Labo Alpha` et `Labo Beta`), un Silo dédié actif (ou test d'export `.pkg`).
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Se connecter en tant que `super.admin@homolog.dz` ➔ Ouvrir l'onglet **« 📚 Base Juridique & Veille »**.
  2. Cliquer sur **« ➕ Publier un Texte Officiel »** ➔ Saisir une référence (ex. `Note-ANPP-2026-01`), un intitulé, une date, un résumé et joindre un fichier PDF ➔ Valider. Vérifier l'apparition de la ligne et du bouton **`📄 PDF`** qui ouvre le document dans la modale visionneuse in-app (`modal-doc-preview`, déplaçable, redimensionnable et dotée du bouton plein écran **`⛶ Agrandir`**).
  3. Se connecter sur le tenant **Labo Alpha** ➔ Ouvrir **« Veille Juridique »**. Vérifier que `Note-ANPP-2026-01` apparaît avec le badge **`🌐 Officiel ANPP/JORADP`**, sans bouton `✏️` ni `🗑️` de suppression de texte, et avec le bouton **`📝 Évaluer`**. Cliquer sur **`📝 Évaluer`**, passer le statut à `Conforme` avec l'analyse `"SOP mise à jour chez Alpha"` et enregistrer.
  4. Toujours sur **Labo Alpha**, créer un texte privé via le formulaire (`SOP-INTERNE-ALPHA`) ➔ Vérifier le badge **`🏢 Texte Privé Labo`** et la présence des boutons **`✏️`** et **`🗑️`**. Tester la modification (`✏️`) puis la suppression (`🗑️` via modale `showConfirmModal`). Vérifier également qu'un appel `DELETE` sur un texte global retourne `HTTP 403`.
  5. Se connecter sur le tenant **Labo Beta** ➔ Ouvrir **« Veille Juridique »**. Vérifier que `Note-ANPP-2026-01` est bien visible avec le statut `En vigueur` (non écrasé par l'évaluation d'Alpha) et que le texte privé `SOP-INTERNE-ALPHA` n'est **pas** visible.
  6. Revenir sur `super.admin@homolog.dz` ➔ Onglet **« 📚 Base Juridique & Veille »** : cliquer sur **« 📡 Diffuser vers les Silos »** (vérifier le rapport de synchronisation par Silo) puis sur **« 📦 Exporter Paquet .pkg »** (vérifier le téléchargement du fichier `.pkg` contenant l'empreinte `package_sha256`).
* **Preuve Documentaire :** `SCR-OQ-WATCH-02-SA.png`, `SCR-OQ-WATCH-02-TENANT.png`.
* **Critères d'acceptation ALCOA+ :** Zéro duplication des PDFs officiels entre tenants `shared_db` ; isolation stricte des évaluations (`tenant_watch_assessments`) et des textes privés ; rejet `403` sur toute tentative de modification/suppression d'un texte global par un tenant ; modales déplaçables/redimensionnables sans boîte native.

---

### OQ-PV-BPPV-01 — Module Pharmacovigilance Complète (BPPV v2.0 — Arrêté du 10/09/2025) & Recette Cible Jalon 3.2
* **Référence CDC :** `cahier_des_charges.md` §14.3, Famille 7 (`ES-PV-01` à `ES-PV-05`), `roadmap.md` Jalon 3.2 (socle déjà actif : DVTIV PDT/QPPV, détection PSMF, Veille `ANPP-BPPV-V2`, `lot_recalls` 24h).
* **Objectif :** Valider la conformité opérationnelle du module Pharmacovigilance Médicaments vis-à-vis du **Guide Algérien des BPPV v2.0 (Décembre 2025)** : gouvernance QPPV/RLPV, PSMF (7 sections + 9 Annexes + Logbook 5 ans), e-Reporting CNPM (`ICH E2B(R3)` XML, `MedDRA`, `IDMP`, `UCUM`, max 3 utilisateurs), moteur SLA (`15j/90j`, EUL `24h/7j/15j`, SUSAR `CIOMS` `7j+8j/15j`), Évènements zéro trimestriels, PGR (3 modèles CNPM), MMR/PPG, PBRER/PSUR (`20 sections + 7 annexes`), DSUR, Signaux (`≤45j`), PSE (`≤5j ouvrables`), DHPC (AR+FR), Triangle noir (`▼`), PASS, traçabilité biologiques/biosimilaires et Annexes officielles 1–5.
* **Données d'entrée :** Compte `qppv@<tenant>` (Pharmacien / Dr en pharmacie résidant en Algérie, formation biennale à jour), compte `dt@<tenant>` (PDT), spécialité Princeps/Biologique avec marqueur `▼` (post-01/07/2025, n° de lot actif), cas ICSR grave (littérature Vancouver + `C.4.r.2` et cas grossesse parent-enfant), signal validé et dossier PGR.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. **Socle actif (DVTIV & Veille) :** Depuis le Parapheur DT, générer `dvtiv_base_pdt_qppv.docx` et vérifier la détection automatique `PSMF / PSMF national` en GED `04_01_Pharmacovigilance`, le pré-rattachement à `EXP.PV.01` et la consultation hors-ligne du PDF `Guide Algérien BPPV v2` dans la Veille Juridique.
  2. **Gouvernance QPPV / RLPV & PSMF *(Lot 1 livré — Migration `056`, `/api/v1/pv/{qppv,psmf,psmf/summary}`, `web/js/pv.js`)* :** Ouvrir l'onglet **🩺 Vigilance PV ➔ 👤 QPPV & PSMF**. Renseigner le QPPV/RLPV Algérie (résidence Algérie, astreinte 24/24) et tenter d'enregistrer **4 utilisateurs CNPM** ➔ vérifier le blocage `HTTP 400` (plafond légal max 3 utilisateurs e-Reporting CNPM). Enregistrer avec ≤ 3 utilisateurs, compléter le PSMF (7 sections + 9 Annexes A–I) avec un motif de mise à jour ➔ vérifier l'inscription automatique au **Logbook sur 5 ans** et cliquer sur **« 🖨️ Imprimer Résumé ANPP (ES-PV-03) »**.
  3. **ICSR, Anonymisation Loi 25-11, SLA & Export `ICH E2B(R3)` *(Lot 1 livré — `/api/v1/pv/{icsr,zero-reports}`)* :** Cliquer sur **« ➕ Déclarer un ICSR »**. Vérifier le rejet `HTTP 400` si un nom complet de patient est saisi en clair (`Loi 18-07 / Loi 25-11`) ou si un produit biologique est saisi sans numéro de lot. Saisir un ICSR grave valide (`DZ-PAT-009`, produit biologique + n° lot, MedDRA PT `10002198`, imputabilité `OMS-UMC` / `Méthode FR`) ➔ vérifier les 4 critères `ICH-E2D`, le calcul automatique du SLA (`15j` Post-AMM, `24h` EUL, `7j+8j` SUSAR CIOMS + MIPh ≤ 7j), exporter le XML **`ICH E2B(R3)` (`📄 E2B(R3)` / `ES-PV-01`)**, marquer soumis CNPM (`📤 CNPM`), vérifier l'annulation motivée sans suppression physique (conservation permanente), puis générer la déclaration trimestrielle **« 📋 Évènements Zéro » (`ES-PV-02`)**.
  4. **PGR, MMR/PPG, PBRER/PSUR & Signaux/PSE/DHPC *(Lot 2 livré — Migration `057`, `/api/v1/pv/{rmp,psur,signals}`, `web/js/pv.js`)* :** Dans **🩺 Vigilance PV**, ouvrir **🛡️ PGR / MMR / ▼** : vérifier le rejet `HTTP 400` pour un MMR avec diffusion `< 60 j` ou un PPG `> 30 j`, puis créer un PGR (modèle CNPM) avec PPG (`≤ 30 j` + `+3 mois`) et Triangle Noir `▼` (calcul auto `+5 ans`). Ouvrir **📅 PBRER / PSUR** : créer un PSUR `36 mois` et vérifier l'échéance `DLP + 90 j` et l'état imprimable **`ES-PV-04`**. Ouvrir **📡 Signaux / PSE / DHPC** : vérifier l'échéance Signal (`+45 j`), PSE (`+5 j ouvrables` algériens), le rejet d'une DHPC sans version arabe, puis imprimer la **DHPC bilingue AR+FR (`ES-PV-05`)**.
* **Preuve Documentaire :** `SCR-OQ-PV-BPPV-01-PSMF.png`, `SCR-OQ-PV-BPPV-01-ICSR-E2BR3.png`, `SCR-OQ-PV-BPPV-01-PSUR-PSE.png`.
* **Critères d'acceptation ALCOA+ :** Traçabilité complète dans l'Audit Trail SHA-256 ; respect strict des SLA légaux BPPV v2.0 et anonymisation Loi 25-11 ; rétention différenciée inviolable (`+5 ans`, `+10 ans`, `permanent`) ; double visa 21 CFR Part 11 pour toute soumission officielle CNPM/ANPP/MIPh.

---

### OQ-UI-MOBILE-01 — Ergonomie Mobile-First, Grilles Responsives & Accessibilité Tactile
* **Référence CDC :** Interface Responsive Mobile-First (`web/css/style.css` : `100dvh`, `env(safe-area-inset-bottom)`, `.mf-grid-2`, `.mf-grid-3`, `.mf-kpi-grid`, `.table-scroll-x`, `data-card-mode="labeled"`, `web/js/app.js` `SanadUI`, et modules `super_admin.js`, `corporate.js`, `deficiencies.js`, `regulatory_watch.js`, `variations.js`).
* **Objectif :** Vérifier que l'interface applicative s'adapte proprement aux écrans smartphones (`360×800`, `390×844`) et tablettes (`768×1024`) sans débordement horizontal, avec passage automatique des grilles en 1 colonne, cartes automatiques libellées (`data-label`) sur les tableaux secondaires, zones tactiles ≥ 38 px, champs `16px` anti-zoom iOS et modales *Bottom Sheet* respectant la barre gestuelle (`safe-area`).
* **Données d'entrée :** Navigateur en mode mobile (`360×800` et `390×844`) et tablette (`768×1024`), comptes `super_admin_editeur` et `directeur_technique`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Ouvrir l'application en viewport `360×800` ➔ Vérifier l'affichage de `.mobile-bottom-nav` en bas sans masquer le contenu (`.workspace` en `100dvh`) et l'absence de défilement horizontal (`scrollWidth <= innerWidth`).
  2. Ouvrir une modale contenant une grille `.mf-grid-2` (ex. **« + Nouveau Compte Groupe »**, **« 🏭 Provisionner une Unité »**, **« ✏️ Modifier Texte Privé »**, **« Nouvelle Réserve ANPP »**, **« Corporate MIPH »**) ➔ Vérifier que les champs s'empilent proprement en **1 colonne** sur `360×800`, puis passent en **2 colonnes** à `768×1024`.
  3. Ouvrir un tableau secondaire dans `#doc-table` (ex. **Super-Admin Unités/Factures**, **Veille Juridique**, **Audit Trail**) sur `360×800` ➔ Vérifier que `SanadUI.syncTableLabels()` génère automatiquement les attributs `data-label` et `data-card-mode="labeled"` et que chaque ligne s'affiche en carte avec `LIBELLÉ : valeur` + barre d'actions en pied de carte.
  4. Toucher un champ `<input>` ou `<select>` dans une modale ou le volet de prévisualisation ➔ Vérifier que la taille calculée est `16px` (pas de zoom automatique iOS) et que les boutons `.btn-pill` offrent une hauteur tactile ≥ `38px`.
  5. Vérifier l'ouverture du tiroir d'arborescence (`toggleMobileTree`), du volet `.pane-preview.slide-open` et des modales *Bottom Sheet* (`max-height: 88dvh`).
* **Preuve Documentaire :** `SCR-OQ-UI-MOBILE-01-360.png`, `SCR-OQ-UI-MOBILE-01-768.png`.
* **Critères d'acceptation ALCOA+ :** Zéro débordement horizontal sur `360px` / `390px` ; aucune perte d'information ou champ tronqué dans les formulaires réglementaires et Super-Admin ; modales déplaçables/redimensionnables préservées sur desktop (`> 768px`) et adaptées en *Bottom Sheet* sur mobile.

---

### OQ-SEC-ENC-01 — Chiffrement Applicatif GED AES-256-GCM au Repos, Rotation DEK & Séquestre Shamir 2-sur-3
* **Référence CDC :** Jalon 2.12 (`054_ged_encryption_keys.sql`, `internal/storage/encryption.go`, `internal/storage/shamir.go`, `internal/storage/db_key_resolver.go`, `/api/v1/admin/security/*`, `web/js/admin.js`).
* **Objectif :** Vérifier le chiffrement transparent AES-256-GCM (IV 96 bits + tag GCM 128 bits + en-tête `SNDC01`) de tous les nouveaux documents GED sur disque, la rétrocompatibilité et la migration à chaud des anciens fichiers en clair, la rotation de clé DEK par tenant sans coupure, et la cérémonie de séquestre Shamir 2-sur-3 (PDT / DG / Séquestre).
* **Données d'entrée :** Compte `directeur_technique` ou `admin_lab`, document PDF déposé en GED, ancien fichier CAS en clair (pour test rétroactif), motif de rotation `"Rotation annuelle PSSI"`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Déposer un document PDF en GED puis inspecter le fichier physique correspondant sous `data/storage/tenants/<org_id>/...` ➔ Vérifier que le fichier débute par `SNDC01` et ne contient aucun texte en clair, tandis que l'aperçu/téléchargement applicatif restitue le PDF intact et que le SHA-256 ALCOA+ correspond au fichier d'origine.
  2. Ouvrir **Administration Laboratoire ➔ Politiques BPF & PSSI ➔ Carte 5 (« 🔐 Gérer Chiffrement & Clés »)** ➔ Vérifier l'ouverture de la modale Mobile-First déplaçable/redimensionnable affichant `🟢 ACTIF — AES-256-GCM`, l'empreinte KEK, la version DEK active et les compteurs disque (`Total`, `Chiffrés SNDC01`, `Anciens en clair`).
  3. Cliquer sur **« 🔄 Rotation Clé DEK (N+1) »** ➔ Saisir le motif obligatoire (`showPromptModal`) ➔ Vérifier le passage à la version `v2`, la trace `STORAGE_KEY_ROTATED` en Audit Trail et la lisibilité intacte des documents chiffrés en `v1`.
  4. Cliquer sur **« 🔒 Chiffrer les fichiers en clair »** ➔ Confirmer (`showConfirmModal`) ➔ Vérifier le passage du compteur `Anciens en clair` à `0` et la trace `STORAGE_RETROACTIVE_ENCRYPTION`.
  5. Cliquer sur **« 🗝️ Cérémonie Shamir 2-sur-3 »** ➔ Confirmer ➔ Vérifier l'affichage des 3 parts indépendantes (`PDT`, `DG`, `Séquestre`) et le téléchargement `.key.txt`. Copier **Part #1** et **Part #3** dans la zone **« ✅ Tester / Vérifier 2 Parts Shamir »** puis cliquer sur **« 🔍 Vérifier la reconstruction 2-sur-3 »** ➔ Vérifier le toast vert de validation (`valid: true`).
* **Preuve Documentaire :** `SCR-OQ-SEC-ENC-01-STATUS.png`, `SCR-OQ-SEC-ENC-01-SHAMIR.png`.
* **Critères d'acceptation ALCOA+ :** Opacité binaire absolue sur disque (`SNDC01`) ; détection immédiate d'altération d'un seul octet par AES-GCM ; aucune part Shamir ni clé en clair enregistrée en base ou dans les logs ; journalisation `STORAGE_KEY_ROTATED`, `STORAGE_RETROACTIVE_ENCRYPTION` et `STORAGE_SHAMIR_INITIALIZED` ; modale conforme Mobile-First (`.mf-grid-2` / `.mf-grid-3`, zéro boîte native).

---

### OQ-DCE-02 — Atelier DCE : Calculateur Fr-DCE02-F/V01, Référentiel LCQ, Checklist 1er Lot vs Routine & Bordereau ES-REG-05
* **Référence CDC :** Jalon 2.11 (`055_jalon_2_11_dce_completion.sql`, `internal/api/dce_sampling.go`, `internal/api/lot_release_handler.go`, `/api/v1/lot-releases/{lcq-settings,checklist-preview,sampling-calc,{id}/es-reg-05}`, `web/js/dm.js` `#modal-dce-workbench`).
* **Objectif :** Vérifier la mémorisation du référentiel de validation LCQ sur l'établissement, le calcul d'échantillonnage officiel ANPP `Fr-DCE02-F/V01` pour les 8 voies galéniques, la bascule automatique **1er lot commercialisé** vs **lot de routine** (pièces permanentes DE/DH, agrément MIPH, décision LCQ requises uniquement au 1er lot ou après modification), la détection automatique d'excursion thermique chaîne du froid (`+2°C/+8°C`), et l'édition du bordereau officiel imprimable **ES-REG-05**.
* **Données d'entrée :** Compte `directeur_technique` ou `admin_lab`, N° Décision LCQ `"DEC-ANPP-LCQ-2026-088"` (`2026-04-15`), référence DE `"DE-2026-INS-01"`, spécialité thermosensible voie `parenterale` (`volume_ml = 5`, `lot_size = 5000`), scellé `"SC-LNCPP-9901"`, datalogger `"DL-TEMP-4421"`, relevé `1.8 °C` à `9.5 °C`, récépissé bureau d'ordre `"BO-LNCPP-2026-771"`.
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Ouvrir la section **Dossiers CTD (Médicaments PP)** ou **Dispositifs Médicaux (DM)** puis cliquer sur le bouton **« 🧪 Atelier DCE »** dans la barre d'en-tête ➔ Vérifier l'ouverture de la modale `#modal-dce-workbench` déplaçable, redimensionnable et conforme Mobile-First (`.mf-grid-2` / `.mf-grid-3`).
  2. **Bloc 1 (Référentiel LCQ ANPP) :** Saisir `"DEC-ANPP-LCQ-2026-088"` et `"2026-04-15"`, cliquer sur **« 💾 Enregistrer LCQ »** ➔ Vérifier le toast vert de confirmation et la trace `LCQ_VALIDATION_UPDATED` en Audit Trail.
  3. **Bloc 2 (Checklist 1er Lot vs Routine) :** Saisir `"DE-2026-INS-01"` puis cliquer sur **« 🔍 Analyser Checklist »** ➔ Vérifier le badge **« 1er Lot Commercialisé »** et l'exigence obligatoire des pièces permanentes `DCE-06` (copie DE/DH), `DCE-07` (agrément MIPH) et `DCE-08` (décision LCQ).
  4. **Bloc 3 (Calculateur Fr-DCE02-F/V01) :** Sélectionner **Voie Parentérale & Irrigation**, cocher **Unidose**, saisir `5000` (taille lot) et `5` mL, puis cliquer sur **« 🧮 Calculer Fr-DCE02-F/V01 »** ➔ Vérifier l'affichage des 4 essais normatifs (`Ph. Eur. 2.6.1` ≥ 20 unidoses, `Ph. Eur. 2.9.19` 100 récipients pour `< 25 mL`, `Ph. Eur. 2.6.14` 03 échantillons, toxicité anormale 05 récipients).
  5. **Bloc 4 (Enregistrement Lot & ES-REG-05) :** Renseigner le nom commercial, le n° de lot, cocher **Chaîne du froid (+2°C/+8°C)**, saisir le scellé, le datalogger, `T° min = 1.8`, `T° max = 9.5`, le récépissé LNCPP, puis cliquer sur **« ✅ Enregistrer Lot & Ouvrir ES-REG-05 »** ➔ Vérifier l'ouverture du bordereau imprimable **ES-REG-05** mentionnant le N° LCQ pré-rempli, le scellé, le datalogger et l'alerte rouge **`⚠️ EXCURSION THERMIQUE SIGNALÉE`**.
  6. Revenir dans le **Bloc 2** et relancer **« 🔍 Analyser Checklist »** pour la même référence `"DE-2026-INS-01"` ➔ Vérifier le basculement automatique en mode **« Lot de Routine »** (pièces permanentes `DCE-06/07/08` marquées non requises).
* **Preuve Documentaire :** `SCR-OQ-DCE-02-WORKBENCH.png`, `SCR-OQ-DCE-02-ESREG05.png`.
* **Critères d'acceptation ALCOA+ :** Exactitude des quantités normatives `Fr-DCE02-F/V01` sur les 8 voies galéniques ; pré-remplissage automatique du référentiel LCQ ; détection déterministe de toute excursion thermique hors `[+2°C ; +8°C]` ; traçabilité complète en Audit Trail ; zéro boîte de dialogue native (`alert`/`confirm`/`prompt`).

---

### OQ-SCAN-01 — Studio Universel de Numérisation, Capture Caméra WebRTC, Hot Folder, eSCL & OCR BPF / ALCOA+
* **Référence CDC :** Jalon 3.6 (`058_scanner_ocr_config.sql`, `internal/api/scanner_handler.go`, `/api/v1/scanner/*`, `web/js/scanner.js`, `Dockerfile` Tesseract FR/AR/EN).
* **Objectif :** Vérifier la présence universelle des boutons **`📷 Capturer`** et **`📠 Numériser`** à côté de chaque champ d'upload (`<input type="file">`) dans l'IHM (GED, CTD, Redevances BV1/BV2, Corporate MIPH, DM, DCE, Pharmacovigilance), l'assemblage multi-pages en PDF A4 scellé SHA-256, l'ingestion depuis un dossier surveillé (*Hot Folder*) avec archivage post-ingestion (`processed/`), la sonde scanner réseau `eSCL/AirScan` et la détection automatique du classement réglementaire (`1.A.4`, `1.A.5`, `DM.A`, `04_01`, `01_01`).
* **Données d'entrée :** Compte `directeur_technique` ou `admin_lab`, une image de quittance `BV1` (caméra ou photo), un fichier PDF de test dans le dossier surveillé (*Hot Folder*).
* **Étapes de test pas-à-pas (« Click-by-Click ») :**
  1. Ouvrir une modale de dépôt de document (ex. **GED BPF ➔ ➕ Déposer Document**, ou une pièce **CTD / Corporate / DM**) ➔ Vérifier l'affichage automatique des boutons **`📷 Capturer`** et **`📠 Numériser`** juste sous le champ fichier.
  2. Cliquer sur **`📷 Capturer`** ➔ Vérifier l'ouverture de la modale Mobile-First déplaçable/redimensionnable `#modal-sanad-scanner` avec ses 4 onglets (*Caméra*, *Hot Folder*, *eSCL / USB*, *Paramètres & OCR*) et le badge d'état OCR serveur.
  3. Capturer ou ajouter 2 pages (profil *Quittances & Tampons ANPP N&B*), tester la rotation `↻`, nommer `Quittance_BV1_ANPP.pdf`, puis cliquer sur **« ✅ Assembler PDF Scellé SHA-256 & Injecter »** ➔ Vérifier le toast vert indiquant le scellement SHA-256 + suggestion de classement `1.A.4`, l'injection automatique du PDF dans le champ fichier parent, et la trace `DOCUMENT_SCANNED_ALCOA` en Audit Trail.
  4. Ouvrir l'onglet **⚙️ Paramètres & OCR**, renseigner un chemin *Hot Folder* (`move_processed`) et enregistrer (`SCANNER_CONFIG_UPDATED`). Basculer sur **📁 Hot Folder / Copieur**, cliquer sur **« 📥 Importer & Injecter »** sur un scan présent ➔ Vérifier l'injection du fichier dans le formulaire et son déplacement automatique dans `processed/`.
  5. **Scanner USB Local (`cmd/scan-agent` / `sanad-scan-agent.exe`) :** Lancer `sanad-scan-agent.exe` sur le poste Windows (`127.0.0.1:9191`), ouvrir l'onglet **📠 Scanner Réseau eSCL / USB** ➔ Vérifier la détection automatique `🟢 Agent Scanner USB détecté`, sélectionner le scanner WIA, cliquer sur **« 🖨️ Lancer le scan USB maintenant »** et vérifier l'ajout direct de la page numérisée dans la file multi-pages du studio avant assemblage PDF + OCR.
* **Preuve Documentaire :** `SCR-OQ-SCAN-01-STUDIO.png`, `SCR-OQ-SCAN-01-HOTFOLDER.png`.
* **Critères d'acceptation ALCOA+ :** Calcul déterministe de l'empreinte SHA-256 dès l'ingestion ; journalisation dans `scan_ingestion_logs` et `audit_logs` ; protection anti-path-traversal sur le Hot Folder ; modale conforme Mobile-First (`.mf-grid-2` / `.mf-grid-3`, `88dvh`, zéro boîte native).

---

### 4.13. Mode « Démo Prospect Sécurisée » & Pass Démo Multi-Prospects (Jalon 2.15)

| ID Test | Scénario Opérationnel Pas-à-Pas (« Click-by-Click ») | Données d'Entrée & Preuves Attendues | Critère ALCOA+ / Résultat |
| :--- | :--- | :--- | :---: |
| **OQ-DEMO-01** | **Création d'un Pass Démo Multi-Prospects (Super-Admin)** :<br>1. Se connecter en `Super-Administrateur` → cliquer sur `🌐 SaaS` → dans l'arborescence gauche, cliquer sur `🎟️ Pass Démo Prospects`.<br>2. Cliquer sur `🎟️ + Nouveau Pass Démo`.<br>3. Saisir **Nom du Laboratoire Prospect** = `Laboratoire Prospect Test`, **Durée** = `7 jours`, laisser **Autoriser suppressions** décoché.<br>4. Cliquer sur `🎟️ Générer le Pass Démo`, puis copier le code affiché en clair (`📋 Copier les accès Démo`). | • Code généré retourné une seule fois en clair, stocké haché HMAC-SHA256 (`passcode_hash`) dans `demo_prospect_passes`.<br>• Ligne visible dans le tableau avec indice masqué, statut `Actif`, 0 visite.<br>• Capture attendue : modale de création + tableau `Pass Démo Prospects`. | [ ] PASS<br>[ ] FAIL |
| **OQ-DEMO-02** | **Filigrane Dynamique Anti-Suppression & Bandeau d'Expiration** :<br>1. Ouvrir le Sas (`gate.html`), saisir le code généré à `OQ-DEMO-01` et valider.<br>2. Se connecter au cockpit et inspecter l'écran.<br>3. Ouvrir DevTools (`F12`), supprimer ou masquer (`display:none`) l'élément `#sanad-demo-watermark`. | • Cookie `HttpOnly` signé `demo:<uuid>:<hmac>` posé, compteur `visit_count` incrémenté + `last_ip` enregistrée.<br>• Filigrane diagonal `DÉMO CONFIDENTIELLE · Laboratoire Prospect Test · IP · Heure UTC+1` visible sur tout l'écran et immédiatement réinjecté par `MutationObserver` en cas de suppression.<br>• Onglets `Admin Lab`, `Super-Admin`, `IT` et sélecteur de rôle masqués. | [ ] PASS<br>[ ] FAIL |
| **OQ-DEMO-03** | **Blocage Serveur des Exports Massifs & Écrans Sensibles (`HTTP 403`)** :<br>1. En session démo active, tenter d'appeler `/api/v1/dossiers/{id}/export-zip`, `/api/v1/audit-logs/export`, `/api/v1/regulatory-watch/{id}/pdf`, `/api/v1/super-admin/accounts`, `/api/v1/admin/security/keys`, `/api/v1/auth/dev-switch` et une requête `DELETE`. | • Chaque route renvoie `HTTP 403 Forbidden` avec `"code": "DEMO_EXPORT_BLOCKED"`.<br>• Toast d'avertissement affiché côté interface (zéro `alert()` natif).<br>• Compteur `blocked_export_attempts` incrémenté dans `demo_prospect_passes`. | [ ] PASS<br>[ ] FAIL |
| **OQ-DEMO-04** | **Expiration Automatique, Prolongation, Révocation & Suppression Définitive** :<br>1. En Super-Admin, cliquer sur `⏱️ +7j` sur le pass → vérifier le prolongement.<br>2. Cliquer sur `🚫 Révoquer` et confirmer (`showConfirmModal`).<br>3. Dans la session prospect déjà ouverte, déclencher un appel API → vérifier la coupure immédiate (`HTTP 403 DEMO_REVOKED`) et la suppression du cookie.<br>4. Cliquer sur `🗑️ Supprimer` pour effacer définitivement le pass. | • Prolongation met à jour `expires_at` et réactive le pass.<br>• Révocation coupe immédiatement toute session active sans redémarrage serveur.<br>• Suppression retire définitivement l'entrée de `demo_prospect_passes` sans altérer l'Audit Trail BPF des organisations clientes. | [ ] PASS<br>[ ] FAIL |
| **OQ-WATCH-03** | **Consultation Hors-Ligne des Textes Officiels JORADP (A4 Mono-Colonne) & Notes ANPP 2026** :<br>1. Ouvrir `📋 Dossiers CTD` → `⚙️ Dossier ▾` → `📜 Veille Juridique (JORADP)` (ou `🌐 SaaS Éditeur` → `📚 Base Juridique & Veille`).<br>2. Repérer les textes JORADP majeurs (**Décrets 24-112, 24-196, 20-325, 21-82**, **Loi 25-11**, **Arrêtés 26/12/2020 Pré-soumission & CEIM**, **14/02/2021 Importation**, **10/05/2021 Renouvellement DE & DM**, **3 & 4/10/2021 Variations & Bioéquivalence**, **4 Arrêtés Agréments 2025/2026**) ainsi que les **Notes ANPP 2026** (`28, 29, 30, 31, 36, 37, 39, 42, 43, 44, 60, 62, 63-2026` et `13/MIPP/2026`).<br>3. Cliquer sur le bouton `📄 PDF` sur chacune de ces fiches et interroger **`🤖 Sanad Assistant`** sur la *Note 44-2026 (situation fiscale)* ou *Note 60-2026 (transferts analytiques)*. | • Tous les **65 PDF officiels embarqués** (19 Guidelines ANPP + 33 textes JORADP A4 mono-colonne + 13 Notes circulaires ANPP 2026) sont synchronisés automatiquement dans `regulatory_watch_documents` avec empreinte `SHA-256` et indexés dans `Sanad Assistant`.<br>• Chaque texte s'ouvre instantanément hors-ligne et apparaît dans les sources cliquables du chatbot. | [ ] PASS<br>[ ] FAIL |
| **OQ-AST-01** | **Ouverture & Interrogation de Sanad Assistant en Mode Local Hors-Ligne (Jalon 3.10)** :<br>1. Se connecter en tant que Pharmacien Directeur Technique (PDT) ou Chargé Affaires Réglementaires.<br>2. Cliquer sur le bouton flottant `🤖 Sanad Assistant` en bas à droite.<br>3. Vérifier que la modale est déplaçable (glisser-déposer par l'en-tête) et redimensionnable, sans débordement horizontal sur mobile `390px`.<br>4. Cliquer sur la suggestion `⏱️ Délais BPPV v2.0` ou saisir `Quelles pièces pour un agrément de fabrication ?` puis cliquer `Envoyer ➤`. | • Badge d'en-tête affiche `⚡ Mode Local Hors-Ligne` et le nombre de textes ANPP indexés.<br>• L'assistant retourne une réponse structurée avec des cartes sources cliquables comportant le bouton `📄 Ouvrir le PDF` (qui ouvre le PDF officiel ANPP/JORADP correspondant).<br>• Aucune donnée dossier client ni patient n'est modifiée (lecture seule GxP). | [ ] PASS<br>[ ] FAIL |
| **OQ-AST-02** | **Filtrage par Périmètre, Langage Naturel / Accents / Fautes (`pg_trgm`), Auto-Réindexation & OCR Hybride PDF Scannés (Gemini Vision + Repli Tesseract)** :<br>1. Dans la modale `🤖 Sanad Assistant`, basculer successivement entre les filtres `🌐 Tout`, `⚖️ Textes ANPP & Lois`, `📘 Guide SANAD` et `💰 Redevances & Délais`.<br>2. Saisir des requêtes **sans accents**, avec faute légère (`agrement etablissement`, `decret 21-82`, `pharmacovigilence`) et en **langage naturel spontané sans jargon** (*« Combien ça coûte de déposer un générique ? »*, *« Un patient a fait une allergie grave, j'ai combien de temps ? »*), puis poser une question de suivi courte (*« Et pour un produit importé ? »*).<br>3. En Super-Admin, publier ou modifier un texte dans `🌐 SaaS Éditeur` → `📚 Base Juridique & Veille` (y compris un PDF scanné en image, ex. Note ANPP 66-2026) et interroger **`🤖 Sanad Assistant`** sans réindexation manuelle.<br>4. Répéter l'indexation avec une clé **Google Gemini** active dans `🤖 Assistant IA (Clé API)` puis en mode hors-ligne sans clé Gemini. | • Les filtres restreignent strictement les résultats aux types de sources sélectionnés (`regulatory_pdf`, `guide_sanad`, `fee_schedule`/`sla`).<br>• La recherche insensible aux accents (`tsv_folded`), tolérante aux fautes (`pg_trgm`) et enrichie par expansion sémantique métier retrouve les bons textes officiels même sans jargon.<br>• La mémoire courte de session (jusqu'à 8 derniers échanges) préserve le contexte sur les relances courtes.<br>• Toute publication, édition, suppression ou sync Silo en Base Juridique déclenche automatiquement `TriggerAsyncReindex` en arrière-plan.<br>• Pour tout **PDF officiel public scanné en image** (`organization_id IS NULL`, ≤ 10 Mo) : si Gemini est configuré et actif, l'OCR multimodal **Gemini Vision** (`temperature=0.0`, sans altération) transcrit le texte FR/AR nativement (sans consommer de quota lors des redémarrages ultérieurs tant que le texte n'est pas modifié) ; en cas d'indisponibilité ou en mode hors-ligne, bascule automatique transparente vers **Tesseract local** (`pdftoppm` + `tesseract` FR/AR/EN). Aucun document confidentiel client n'est jamais transmis à l'IA externe. | [ ] PASS<br>[ ] FAIL |
| **OQ-AST-03** | **Configuration Super-Admin de la Clé API Gemini (Chiffrement AES-256-GCM) & Test de Connexion** :<br>1. Connecté en Super-Admin Éditeur, ouvrir `🌐 SaaS Éditeur` → `🤖 Assistant IA (Clé API)`.<br>2. Sélectionner le fournisseur `✨ Google Gemini`, vérifier le modèle par défaut `gemini-2.5-flash`, coller une clé API dans le champ masqué (`type="password"`) et cliquer `💾 Enregistrer`.<br>3. Rafraîchir la page et vérifier l'affichage de la clé.<br>4. Cliquer sur `🧪 Tester la connexion IA`.<br>5. Vérifier l'Audit Trail (`ASSISTANT_LLM_SETTINGS_UPDATED`). | • La clé API est chiffrée en base de données (`AES-256-GCM`) dans `assistant_llm_settings.api_key_enc`.<br>• Après rechargement, la clé n'est **jamais** renvoyée en clair au navigateur (seul l'indice masqué `••••••XXXX` s'affiche).<br>• Le bouton `🧪 Tester la connexion IA` renvoie la latence en ms et la confirmation du fournisseur.<br>• Un utilisateur non Super-Admin reçoit `HTTP 403` sur `/api/v1/super-admin/assistant/*`. | [ ] PASS<br>[ ] FAIL |
| **OQ-AST-04** | **Bascule Automatique (Fallback) vers le Mode Local en Cas d'Indisponibilité IA** :<br>1. En Super-Admin, configurer un fournisseur externe avec une clé invalide ou désactivée.<br>2. Ouvrir `🤖 Sanad Assistant` et poser une question réglementaire (`Décret 21-82`). | • L'assistant ne génère aucune erreur bloquante ni boîte native (`alert`/`confirm`).<br>• Il bascule automatiquement sur le **Mode Local** en affichant un bandeau discret d'information (`Bascule automatique en mode local`) tout en délivrant les extraits sourcés et les liens PDF officiels. | [ ] PASS<br>[ ] FAIL |
| **OQ-AST-05** | **Aide Contextuelle par Écran Actif, Fenêtre Pleine Largeur (Marges 10 px) & Filtre « 💻 Utilisation SANAD » (Base Fonctionnelle Dérivée du Code)** :<br>1. Se connecter en tant que Pharmacien Directeur Technique (PDT), ouvrir le module `📋 Dossiers CTD` dans la barre latérale gauche puis cliquer sur le bouton flottant `🤖 Sanad Assistant`.<br>2. Vérifier que la modale `#modal-sanad-assistant` s'ouvre en occupant l'espace disponible avec une marge de `10 px` de chaque côté (`calc(100vw - 20px)` × `calc(100dvh - 20px)`), reste déplaçable/redimensionnable sur ordinateur, et affiche le bandeau `📍 Écran actif : Dossiers CTD — réponses priorisées pour ce module` ainsi que les suggestions contextuelles en gras (ex. *« Pourquoi le scellement du RCP (1.P.1) est-il bloqué ? »*).<br>3. Cliquer sur le filtre `💻 Utilisation SANAD`, puis sur la suggestion *« Pourquoi le scellement du RCP (1.P.1) est-il bloqué ? »*.<br>4. Vérifier que la réponse explique le verrou `GAT-STAB-TO-RCP` (stabilités Zone IVb 3.2.P.8 à sceller au préalable), cite la référence légale du Guide CTD ANPP et propose les cartes sources correspondantes.<br>5. Fermer la modale, basculer sur `🩺 Dispositifs Médicaux`, rouvrir l'assistant et vérifier que le bandeau et les suggestions sont mis à jour.<br>6. Désactiver tout fournisseur IA (Mode Local Hors-Ligne) et rejouer l'étape 3 : la réponse reste lisible et sourcée. | Compte PDT ; modules `Dossiers CTD` puis `Dispositifs Médicaux` ; capture `SCR-OQ-AST-05-CONTEXTE.png`. | **Fenêtre dimensionnée avec marges 10 px (Desktop & Mobile-First sans débordement horizontal), déplaçable et redimensionnable ; contexte transmis & validé (liste blanche) ; fiches issues du code sanitisées ; aucune route technique, adresse, mot de passe ni code source affiché ; mode lecture seule (ALCOA+ : Accurate / Legible).** |
| **OQ-AST-06** | **Cloisonnement RBAC Serveur de la Base Fonctionnelle (Écrans, Procédures Administrateur & Super-Admin)** :<br>1. Se connecter en tant que Consultant Externe, ouvrir `🤖 Sanad Assistant` et sélectionner le filtre `💻 Utilisation SANAD`.<br>2. Poser successivement : *« Comment créer un silo dédié et activer une organisation cliente ? »* puis *« Comment fonctionne la console Super-Admin ? »*.<br>3. Vérifier qu'aucune fiche d'administration éditeur (Silos, Console Super-Admin, Cockpit Infrastructure) n'est citée dans les sources.<br>4. Poser *« Où trouver le module Dossiers CTD et qui y a accès ? »* avec un profil dépourvu de la permission `DOSSIER_VIEW` : la fiche d'écran CTD ne doit pas être renvoyée.<br>5. Se déconnecter, se connecter en Super-Admin Éditeur et rejouer l'étape 2 : les fiches d'administration éditeur apparaissent désormais dans les sources.<br>6. Exécuter la suite automatisée `go test ./internal/assistant/...` (tests `TestRowAllowedRBACOnEmbeddedKnowledge` et `TestAssistantRBACAndContextIntegration`) et archiver le résultat. | Profils : Consultant Externe, profil sans `DOSSIER_VIEW`, Super-Admin Éditeur ; capture `SCR-OQ-AST-06-RBAC.png` ; journal des tests. | **Le filtrage est imposé côté serveur (niveau de visibilité + permissions requises issus de la session, jamais du navigateur) ; aucune fiche restreinte renvoyée à un rôle non habilité, même avec un écran actif forgé (ALCOA+ : Attributable / Consistent).** |
| **OQ-AST-07** | **Intégrité, Fraîcheur & Non-Divulgation de la Base Fonctionnelle Générée au Build** :<br>1. Exécuter `go generate ./internal/assistant/...` : le générateur indique le nombre de fiches écrites et ne signale aucune fuite.<br>2. Exécuter `go test ./internal/assistant/...` : le test `TestEmbeddedKnowledgeIsUpToDate` doit réussir (base embarquée strictement alignée sur `web/index.html`, `internal/domain` et le présent protocole).<br>3. Après un changement volontaire de libellé de menu ou de règle de verrouillage, constater que ce même test échoue tant que la base n'est pas régénérée.<br>4. Poser 5 questions d'utilisation dans `🤖 Sanad Assistant` et vérifier qu'aucune réponse ne contient de mot de passe de test, d'adresse e-mail de démonstration, d'adresse locale, de route technique, de requête de base de données ou d'extrait de code source.<br>5. Dans `Super-Admin ➔ 🤖 Assistant IA`, lancer `Réindexer` et vérifier le compteur des fiches applicatives et l'absence d'erreur d'indexation. | Journal du générateur et des tests ; 5 questions libres ; capture `SCR-OQ-AST-07-INTEGRITE.png`. | **Base reproductible (déterministe), sanitisée et contrôlée par un garde-fou anti-fuite bloquant ; réindexation idempotente avec purge des fiches obsolètes (ALCOA+ : Original / Complete / Enduring).** |
| **OQ-SEC-P0-01** | **Durcissement Sécurité P0 — Auth, Multi-Tenant, Signature 21 CFR Part 11 & Anti-XSS** :<br>1. **Auth & 2FA** : Modifier le mot de passe d'un compte et vérifier le rejet (`401`) de tout mot de passe de démonstration ; vérifier le rejet du rejeu immédiat d'un code TOTP (`ValidateTOTPCodeWithReplayGuard`) et l'exigence du code 2FA dans la fenêtre de ré-authentification.<br>2. **Signature Workflow & Rappels** : Tenter de sceller une section CTD ou un lot du Parapheur sans saisir le mot de passe ➔ Vérifier le blocage `401` ; vérifier qu'un profil sans droit PDT est bloqué (`403`) lors de la clôture d'un rappel de lot.<br>3. **Cloisonnement Multi-Tenant & Shamir** : Vérifier le refus (`403`/`404`) d'accès inter-organisation sur les variations post-AMM, l'historique des versions GED et les sessions système ; en mode SaaS, vérifier que seul le Super-Admin Éditeur peut générer des parts Shamir.<br>4. **Confinement Fichiers, Archives & Anti-XSS** : Vérifier le rejet d'un justificatif de paiement HTML/SVG (`415`), le confinement du Hot Folder aux seuls fichiers PDF/JPG/PNG hors répertoires système, la vérification du sceau `ArchiveSeal` lors d'une restauration `.sanad`, et l'affichage inoffensif de noms contenant des caractères spéciaux dans le Référentiel et Admin Lab. | Comptes PDT, Admin Labo, Consultant et Super-Admin ; suite automatisée `scripts/verify.ps1` ; capture `SCR-OQ-SEC-P0-01.png`. | **Zéro backdoor d'authentification ; ré-authentification 21 CFR Part 11 §11.200 et liaison SHA-256 §11.70 appliquées ; isolation multi-tenant vérifiée ; zéro exécution XSS DOM ; anti-SSRF et anti-LFI actifs (ALCOA+ : Attributable / Original / Consistent).** |
| **OQ-SEC-P1-01** | **Intégrité Métier P1 — Chaînage Audit SHA-256 (`prev_hash`), Gating Complet, Mode Démo & Conformité UI `AGENTS.md`** :<br>1. **Audit Trail Chaîné (`Migration 070`)** : Effectuer 2 actions consécutives et une déconnexion (`Logout`) ➔ Vérifier que `AUTH_LOGOUT` est enregistré dans `audit_logs` et que chaque nouvelle entrée porte `prev_hash` égal au `sha256_hash` de l'entrée précédente de la même organisation.<br>2. **Machines à États & Gating** : Tenter un `Check-out` sur une section `approved_sealed` (`v1.0`) ou passer une tâche de complément en `valide_dt` hors validation PDT ➔ Vérifier le rejet ; vérifier qu'une rubrique `3.2.P.8.2` en brouillon maintient le verrou sur le RCP `1.P.1` même si `3.2.P.8.1` est scellé.<br>3. **Mode Démo Protégée** : En session démo `allow_writes=false`, vérifier le blocage (`403`) des routes `/tabadol/package`, `/e2b-xml`, `/api/v1/master-templates` et des mutations `POST`/`PUT`.<br>4. **Ergonomie `AGENTS.md` (§4, §5, §6)** : Vérifier que les 9 modales Variations/DM/Paramètres (`.modal.modal-card`) sont déplaçables et redimensionnables sur desktop, que les modales Gabarits ANPP et tableaux CAPA DM ne débordent pas à `360px`, et qu'aucun `alert()` natif ne subsiste dans les modèles de rapports. | Comptes PDT, Maker, Démo ; viewport `360px` & desktop ; capture `SCR-OQ-SEC-P1-01.png`. | **Chaînage `prev_hash` séquentiel sans bifurcation ; `AUTH_LOGOUT` tracé ; zéro contournement d'état/gating ; zéro boîte native navigateur dans `web/` ; toutes les modales déplaçables et redimensionnables (ALCOA+ : Complete / Consistent / Enduring).** |
| **OQ-SEC-P2-01** | **Durcissement Structurel P2 — En-têtes HSTS/CSP/CORS, Confinement CAS, Anti-CRLF SMTP, Pagination Bornée & ARIA** :<br>1. **En-têtes HTTP & RBAC Facturation** : Vérifier la présence de `Strict-Transport-Security` sous HTTPS/prod, `frame-ancestors 'self'` dans la CSP, et le refus (`403`) d'un consultant externe sur `/api/v1/tenant/subscription` et `/api/v1/tenant/requests`.<br>2. **Confinement Stockage & Uploads** : Vérifier le rejet d'un chemin hors `baseDir` dans `LocalCASStorage.Open`/`Delete` et l'application de `MaxBytesReader` (55 Mo) + plafond de pagination (`limit <= 200`) sur la GED.<br>3. **SMTP & Précision Financière** : Vérifier le rejet d'en-têtes CRLF dans `SendOptionalEmail`, l'exactitude de `ConvertAmountDZDToWords(100.29)` (*vingt-neuf centimes*) et l'exclusion des bordereaux `annule` de la consolidation.<br>4. **UI & Accessibilité** : Vérifier `100dvh` sur le cockpit et `/gate`, la police `16px` anti-zoom iOS sur `#gate-passcode`, et la présence automatique de `role="dialog"` + `aria-modal="true"` à l'ouverture des modales. | Compte Consultant, Admin Labo, PDT ; `scripts/verify.ps1` ; capture `SCR-OQ-SEC-P2-01.png`. | **Durcissement prod complet ; confinement CAS vérifié ; zéro troncature financière centimes ; modales conformes ARIA et Mobile-First (ALCOA+ : Accurate / Consistent / Enduring).** |
| **OQ-2026-01** | **Attestation Fiscale Apurée Obligatoire (Note ANPP n° 44-2026)** :<br>1. Créer ou ouvrir un dossier CTD (`NI`/`NF`/`RI`/`MI`) et vérifier la présence de la pièce `1.A.10` (*Attestation de situation fiscale apurée des taxes*).<br>2. Créer ou ouvrir un dossier DM et vérifier la présence de `DM.A.6`. | • Les items `1.A.10` (CTD) et `DM.A.6` (DM) sont exigés `[E]` par défaut et rétro-appliqués par la migration `068` sur les dossiers existants. | [ ] PASS<br>[ ] FAIL |
| **OQ-2026-02** | **Levée Globale Obligatoire des Réserves DM (Note ANPP n° 39-2026)** :<br>1. Ouvrir une lettre de compléments rattachée à un dossier Dispositif Médical contenant au moins 2 réserves dont une non visée PDT.<br>2. Cliquer sur `📤 Contrôler & Soumettre ANPP`. | • Le backend bloque la soumission partielle (`HTTP 409 DM_PARTIAL_DEFICIENCY_FORBIDDEN`) et l'UI affiche la modale réglementaire `Note ANPP n° 39-2026` exigeant 100 % des réserves visées PDT. | [ ] PASS<br>[ ] FAIL |
| **OQ-2026-03** | **Règle des 2/3 de Validité Résiduelle à l'Importation (Arrêté du 14/02/2021)** :<br>1. Dans `🩺 Dispositifs Médicaux` → `🧪 Atelier DCE`, créer un lot importé avec `DDF = 2024-01-01` et `DDP = 2027-01-01` (ratio restant `< 66,7 %`).<br>2. Répéter avec un lot récent (`≥ 66,7 %`). | • Le lot `< 2/3` est bloqué en `HTTP 409 ARR_14_02_2021_TWO_THIRDS_VIOLATION` (contournable uniquement par le PDT avec motif tracé).<br>• Le lot `≥ 2/3` est accepté avec son badge vert `✅ Validité XX % (Arr. 14/02/2021)`. | [ ] PASS<br>[ ] FAIL |
| **OQ-2026-04** | **Établissement Classé ICPE — Échéance 11 juin 2027 (Décret 24-196 & Note 13/MIPP/2026)** :<br>1. Ouvrir `🏛️ Établissements & Agréments` sur une demande de catégorie **Fabrication**.<br>2. Vérifier le bandeau d'échéance `11 juin 2027` et la présence de l'item `[E]` `FAB.ENV.01`. | • Le compte à rebours `J-XXX` avant le 11 juin 2027 s'affiche et bascule au vert dès validation de `FAB.ENV.01`. | [ ] PASS<br>[ ] FAIL |
| **OQ-2026-05** | **Transferts Analytiques Locaux (Note 60-2026) & Stabilité DM/DMDIV (Note 62-2026)** :<br>1. Vérifier `3.2.R.2.TA` `[E]` sur un dossier CTD Fabrication Locale (`NF`/`MF`) et `DCE-09` dans la checklist 1er lot DCE.<br>2. Vérifier `DM.T.4` `[E]` (*Études de stabilité DM/DMDIV temps réel, accélérée, après ouverture & transport*) sur un dossier DM. | • Les deux exigences sont générées automatiquement pour les nouveaux dossiers et rétro-appliquées par la migration `068`. | [ ] PASS<br>[ ] FAIL |
| **OQ-DM-ACP-01** | **Note ANPP n° 66-2026 (Parcours Transitoire ACP DM) & Interrupteur Super-Admin SaaS** :<br>1. En Super-Admin, ouvrir `🌐 SaaS Éditeur` → `📚 Base Juridique & Veille` et vérifier la présence du PDF officiel `ANPP Note N° 66-2026` ainsi que l'interrupteur `🎛️ Mesures Réglementaires Transitoires → Parcours ACP DM (✅ Active)`.<br>2. En PDT, ouvrir `🩺 Dispositifs Médicaux` → `Régularisation DM` → `+ Nouveau suivi` : vérifier l'option `🏛️ ACP Octroyée (Note 66-2026)` et le champ `N° Décision ACP`.<br>3. En Super-Admin, cliquer `⏸️ Désactiver cette mesure` et confirmer (`showConfirmModal`).<br>4. Retourner en PDT : vérifier que l'option ACP disparaît du formulaire de création, qu'un `POST` direct avec `status="acp_octroyee"` retourne `HTTP 403 ACP_MEASURE_DISABLED`, et que les anciens dossiers ACP restent consultables en historique. | • Le PDF `anpp_note_66_2026_acp_dm.pdf` est consultable hors-ligne et indexé dans Sanad Assistant.<br>• La désactivation Super-Admin prend effet immédiatement sans redémarrage, met à jour le statut de la note en veille (`obsolete`), journalise `GLOBAL_REGULATORY_FLAG_UPDATED` en Audit Trail, bloque tout nouveau dossier ACP (`HTTP 403`) et préserve 100 % de l'historique ALCOA+. | [ ] PASS<br>[ ] FAIL |
| **OQ-EXT-01** | **Cloisonnement Étanche des Consultants Externes & Expiration Automatique (Jalon 2.5)** :<br>1. Connecté en PDT ou RA, ouvrir `🔐 Extranet / ASMF / QTA` → onglet `👤 Consultants & Accès`, sélectionner un dossier CTD et affecter un compte `consultant_externe` ou `partenaire_fournisseur_api` avec une date d'expiration contractuelle obligatoire.<br>2. Connecté sous le compte externe affecté, vérifier qu'il ne voit que le dossier assigné (zéro accès à la GED transverse, à la recherche plein texte et aux dossiers non assignés) et que le fournisseur API ne visualise que les items `3.2.S`.<br>3. En PDT, cliquer sur `Révoquer` (via `showConfirmModal`) ou définir `contract_expires_at` dans le passé : vérifier la coupure immédiate d'accès (`HTTP 403`) et l'enregistrement dans l'Audit Trail (`EXTERNAL_ACCESS_GRANTED`, `EXTERNAL_ACCESS_REVOKED`, `CONTRACT_EXPIRED_BLOCKED`). | • Zéro fuite de données hors périmètre assigné (*Need-to-Know*) et zéro accès GED transverse.<br>• Toute affectation, révocation ou tentative après expiration est tracée de façon immuable (ALCOA+ : Attributable / Complete / Consistent).<br>• Modale déplaçable, redimensionnable et Mobile-First sans débordement à `360px` (`SCR-OQ-EXT-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-ASMF-01** | **Portail Extranet Fournisseur API — Dépôt Boîte Noire Partie Fermée ASMF 3.2.S (Jalon 2.5)** :<br>1. Connecté en `partenaire_fournisseur_api` affecté à un dossier CTD, ouvrir `🔐 Extranet / ASMF / QTA` → `🔐 Coffre ASMF 3.2.S (Boîte Noire)` et téléverser un fichier PDF Partie Fermée `3.2.S.2.2` avec référence ASMF et substance active.<br>2. Vérifier la génération immédiate de l'empreinte `SHA-256`, du chiffrement au repos `AES-256-GCM` et du sceau cryptographique SANAD.<br>3. Connecté en PDT (ou RA / Admin Labo), ouvrir le même dépôt : vérifier que le bouton `📜 Certificat` ouvre l'attestation d'intégrité SHA-256 (`HTTP 200`) tandis que toute tentative de téléchargement du fichier brut retourne `HTTP 403` et journalise `ASMF_BLACKBOX_ACCESS_BLOCKED`.<br>4. Connecté en `auditeur_inspecteur` (évaluateur ANPP) ou fournisseur déposant : vérifier que le téléchargement du binaire réussit (`HTTP 200`) et journalise `ASMF_RESTRICTED_DOWNLOADED`. | • Confidentialité bidirectionnelle Boîte Noire garantie : le laboratoire voit la complétude et le certificat SHA-256 mais ne peut jamais télécharger la Partie Fermée.<br>• Intégrité prouvée par empreinte SHA-256 + sceau cryptographique (ALCOA+ : Original / Accurate / Enduring ; `SCR-OQ-ASMF-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-QTA-01** | **Tableau de Bord des Accords Techniques Qualité (QTA) & Alertes J-90 / J-30 (Jalon 2.5)** :<br>1. Connecté en PDT, RA ou QA, ouvrir `🔐 Extranet / ASMF / QTA` → `📋 Accords Qualité QTA (J-90)`.<br>2. Enregistrer un QTA expirant dans 20 jours (alerte `J-30`), un QTA expirant dans 70 jours (`J-90`) et un QTA expiré.<br>3. Vérifier les compteurs KPI (`QTA Actifs`, `Alerte J-90`, `Critique J-30`, `Expirés`), le filtrage par statut et l'isolation multi-tenant (refus d'accès par un consultant externe ou une autre organisation).<br>4. Supprimer un QTA via `showConfirmModal` et vérifier la traçabilité (`QTA_CREATED`, `QTA_DELETED`) dans l'Audit Trail. | • Calcul dynamique exact des alertes J-90, J-30 et Expiré.<br>• Zéro boîte native (`alert`/`confirm`/`prompt`), tableau encapsulé `.table-scroll-x` sans débordement mobile (`SCR-OQ-QTA-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-INSP-ROOM-01** | **Salle d'Inspection Virtuelle — Ouverture 48h, Cloisonnement & Masquage Secret Commercial (Jalon 2.14)** :<br>1. Connecté en Pharmacien Directeur Technique (PDT), cliquer sur `🏛️ Salle d'Inspection`, sélectionner un compte `auditeur_inspecteur`, cocher uniquement 1 dossier CTD et 1 lot DCE, laisser la durée `48 heures` et activer la session.<br>2. Connecté sous le compte `auditeur_inspecteur` assigné, ouvrir la session : vérifier que seuls le dossier et le lot sélectionnés sont visibles, que les pièces financières (`1.A.4`, `1.H.4`, `1.H.5`, PCSU/FOB) affichent `[MASQUÉ — SECRET COMMERCIAL / PRIX PCSU-FOB]` et que les Parties Fermées ASMF `3.2.S` du dossier audité sont accessibles.<br>3. Vérifier qu'un autre inspecteur non assigné reçoit `HTTP 403`.<br>4. En PDT, tester `⏱️ +24h` puis `🚫 Clôturer` (via `showConfirmModal`) : vérifier la coupure immédiate d'accès (`HTTP 403 INSPECTION_SESSION_CLOSED`). | • Cloisonnement strict aux entités sélectionnées + masquage systématique du secret commercial.<br>• Traçabilité complète (`INSPECTION_ROOM_OPENED`, `INSPECTION_ROOM_ACCESSED`, `INSPECTION_ROOM_EXTENDED`, `INSPECTION_ROOM_REVOKED`) ; modale déplaçable, redimensionnable et Mobile-First (`SCR-OQ-INSP-ROOM-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-INSP-ROOM-02** | **Générateur de Pack d'Inspection en 1 Clic — Archive ZIP Scellée SHA-256 & Inclusion eQMS (Jalon 2.14 / 3.7)** :<br>1. Dans la Salle d'Inspection Virtuelle (en PDT ou inspecteur assigné, avec `Inclure Sanad eQMS` coché), cliquer sur `📦 Pack 1-Clic` (ou `📦 Pack d'Inspection (1 Clic — ZIP SHA-256)`).<br>2. Vérifier le téléchargement immédiat de `Pack_Inspection_<CODE>.zip`, l'en-tête `X-Content-SHA256` et le contenu de l'archive (`00_MANIFEST_SHA256.json`, `01_RESUME_INSPECTION.html`, dossiers CTD/DM, lots DCE, agréments MIPH, SOP en vigueur, métadonnées ASMF, `07_AUDIT_TRAIL_CIRCONSCRIT.json` et `08_SANAD_EQMS_QUALITE.json` avec anonymisation `[ANONYMISÉ — LOI 25-11]` sur les réclamations patients).<br>3. Vérifier que le hash SHA-256 calculé localement sur le ZIP correspond à `X-Content-SHA256` et à l'entrée `INSPECTION_PACK_EXPORTED` dans l'Audit Trail, et que l'export réversible `.sanad` inclut également les 8 tables `eqms_*`. | • Intégrité cryptographique prouvée par manifeste SHA-256 interne + empreinte globale du ZIP + anonymisation Loi 25-11 (ALCOA+ : Complete / Original / Enduring ; `SCR-OQ-INSP-ROOM-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-PKG-01** | **Vérification Signature Ed25519 & Vue Comparative (Diff) d'un Paquet `.pkg` Hors-Ligne (Jalon 2.10)** :<br>1. Connecté en PDT ou Administrateur, ouvrir `📦 Mises à jour .pkg` et télécharger un paquet signé de test (`⬇️ Télécharger un .pkg de test signé Ed25519`).<br>2. Importer le fichier `.pkg` puis cliquer sur `🔍 Vérifier Signature & Voir le Diff` : vérifier le bandeau vert `✅ Signature Ed25519 Authentifiée`, l'empreinte SHA-256 et le tableau Diff (`+ AJOUTÉ`, `~ MODIFIÉ`, `INCHANGÉ`).<br>3. Altérer un caractère dans le fichier `.pkg` et relancer l'analyse : vérifier le bandeau rouge `❌ Signature Invalide — Déploiement Bloqué` et l'absence du bouton de déploiement. | • Signature asymétrique Ed25519 et SHA-256 vérifiés avant toute écriture ; tout paquet altéré est rejeté (`HTTP 400 INVALID_PACKAGE_SIGNATURE`) et journalisé (`REG_PACKAGE_REJECTED` ; `SCR-OQ-PKG-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-PKG-02** | **Déploiement à Chaud sans Redémarrage d'un Paquet `.pkg` Signé (Jalon 2.10)** :<br>1. Sur un paquet `.pkg` authentifié en vue Diff, cliquer sur `🚀 Appliquer sans redémarrage` et confirmer via `showConfirmModal`.<br>2. Vérifier l'apparition immédiate du paquet dans `📜 Historique des Paquets .pkg Déployés`, l'incrément de `Modèles actifs à chaud` sans redémarrage serveur et l'entrée `REG_PACKAGE_APPLIED` dans l'Audit Trail SHA-256.<br>3. Vérifier qu'un compte non-administrateur (`auditeur_inspecteur`, `consultant_externe`) est bloqué (`HTTP 403`). | • Déploiement transactionnel sans coupure de service ; modale déplaçable, redimensionnable et Mobile-First (`SCR-OQ-PKG-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-CSV-01** | **Revue & Approbation du Pack de Validation Logicielle CSV GAMP 5 / ISO 13485 Clause 4.1.6 (Jalon 2.13)** :<br>1. Ouvrir `docs/validation/PACK_VALIDATION_CSV_GAMP5_ISO13485.md` et vérifier la présence des 6 chapitres opposables : URS, FS/DS + déclaration ISO 13485 Clause 4.1.6, Plan IQ/OQ/PQ, Matrice de Traçabilité RTM, Analyse FMEA GAMP 5 et Politique Change Control.<br>2. Exécuter `scripts/verify.ps1` et vérifier que les 5 contrôles (`gofmt`, `go vet`, JS syntax, `go test ./...`, `go build`) réussissent à 100 %. | • Dossier de validation complet, traçable et opposable en inspection ANPP / MIPH / Organisme Notifié (ALCOA+ : Complete / Enduring). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-01** | **Sanad eQMS — Déviations BPF, CAPA avec VOE Bloquante & SoD (Jalon 3.7)** :<br>1. Connecté en Assurance Qualité (`contributeur_qualite_bpf`), ouvrir l'onglet `✅ Sanad eQMS`, déclarer une déviation critique de chaîne du froid avec mise en quarantaine, puis tenter de la clôturer avec le même compte : vérifier le rejet `HTTP 403` (SoD BPF).<br>2. Connecté en Pharmacien DT (`directeur_technique`), clôturer la déviation : vérifier le scellement `SHA-256` et l'entrée `EQMS_DEVIATION_CLOSED` dans l'Audit Trail.<br>3. Créer une CAPA et tenter de la clôturer avant vérification d'efficacité : vérifier le blocage `HTTP 422 VOE_REQUIRED`. Valider la VOE (`✅ Valider VOE`) puis clôturer en DT : vérifier le passage à `cloturee` avec sceau `SHA-256`. | • Ségrégation des tâches (SoD) et verrou bloquant VOE appliqués côté serveur.<br> • Zéro boîte native (`alert`/`confirm`/`prompt`), modale `#modal-eqms-form` déplaçable/redimensionnable et Mobile-First (`SCR-OQ-EQMS-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-02** | **Sanad eQMS — Change Control BPF & Passerelle 1-Clic vers `Sanad Variations` LD-DEPP07 (Jalon 3.7)** :<br>1. Dans `✅ Sanad eQMS` → `🔀 Change Control`, créer un Change Control avec risque `ICH Q9` élevé, médicament cible sélectionné, `Impact Réglementaire ANPP` coché et classification `Mmod`.<br>2. Cliquer sur `🔄 Générer Variation ANPP` et confirmer via `showConfirmModal` : vérifier la création automatique du dossier de variation (avec ses 12 pièces LD-DEPP07) et l'affichage du badge `🔗 Variation ANPP liée`.<br>3. Tenter la clôture du Change Control avant approbation ANPP : vérifier le blocage `HTTP 422 ANPP_APPROVAL_REQUIRED`. Enregistrer la référence d'avenant ANPP (`🏛️ Approbation ANPP`) puis clôturer en DT : vérifier le scellement `SHA-256`. | • Passerelle 1-clic Change Control → Variations opérationnelle et traçabilité complète (`EQMS_CC_SPAWNED_VARIATION`, `EQMS_CC_ANPP_APPROVAL_RECORDED`, `EQMS_CC_CLOSED` ; `SCR-OQ-EQMS-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-03** | **Sanad eQMS — Audits → CAPA, Réclamations, Formations SOP 21 CFR Part 11 & Gating `eqms_enabled` (Jalon 3.7)** :<br>1. Planifier un audit BPF, enregistrer un constat (`➕ Constat`) et cliquer sur `⚡ Ouvrir CAPA` : vérifier la création et liaison automatique de la CAPA.<br>2. Enregistrer plusieurs réclamations sur un même médicament ou DM et vérifier le bandeau **« 📊 Synthèse & Tendances par Produit / DM »** (badge `⚠️ Récurrence`, compteurs critiques/ouvertes/escaladées/lots, filtre + fiche de synthèse dans le volet droit au clic), puis tester l'escalade (`⚠️ Déviation`) et la clôture (`✍️ Clôturer`).<br>3. Diffuser une SOP en formation (`🎓 Diffuser SOP` ou signature `en_vigueur` d'une SOP `02_` en GED) : vérifier qu'un collaborateur ne peut pas attester la tâche d'un tiers (`HTTP 403`), puis attester sa propre lecture (`✍️ Attester lecture SOP`) et vérifier l'empreinte `SHA-256`.<br>4. Sur un tenant avec `eqms_enabled = false`, vérifier le masquage de l'onglet `Sanad eQMS` et le retour `HTTP 403` sur `/api/v1/eqms/*`. | • Cloisonnement multi-tenant `eqms_enabled` garanti API + UI ; attestation personnelle SOP conforme 21 CFR Part 11 (`SCR-OQ-EQMS-03.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-04** | **Sanad eQMS — Atelier Causes Racines (5 Pourquoi / Ishikawa 6M), Passerelles Déviation → CAPA/CC & Filtres SLA (Jalon 3.7bis)** :<br>1. Sur une déviation ouverte, cliquer sur `🔍 5 Pourquoi / 6M`, basculer entre **5 Pourquoi** et **Ishikawa 6M**, renseigner les causes racines et l'impact puis sauvegarder.<br>2. Cliquer sur `🛠️ CAPA` et `🔀 CC` depuis la déviation : vérifier la création automatique de la CAPA et du Change Control pré-remplis.<br>3. Utiliser la barre de recherche et les filtres (`Ouverts`, `🔴 Critiques`, `⏱️ En retard`, `✅ Clôturés`) sur Déviations, CAPA et Formations SOP. | • Analyse structurée JSON sauvegardée, passerelles tracées (`EQMS_DEVIATION_OPENED_CAPA`, `EQMS_DEVIATION_OPENED_CC`) et alertes retard `🔴 Retard +Nj` visibles (`SCR-OQ-EQMS-04.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-05** | **Sanad eQMS — Liaison Coffre-Fort GED (`Sanad Vault`) & Re-Authentification 21 CFR Part 11 sur Clôtures (Jalon 3.7bis)** :<br>1. Sur une déviation ou un audit, cliquer sur `📎 GED`, sélectionner un document `02_` et vérifier l'affichage du lien `📎 <CODE>` + l'entrée Audit Trail.<br>2. Sur une déviation, CAPA (après VOE) ou Change Control (après approbation ANPP), cliquer sur `✍️ Clôturer` : vérifier l'ouverture de la modale de signature 21 CFR Part 11, le rejet `HTTP 401` en cas de mot de passe vide ou erroné (`EQMS_SIGNATURE_AUTH_FAILED`) et le scellement `SHA-256` avec mot de passe valide. | • Conformité stricte FDA 21 CFR Part 11 §11.200 sur les 3 clôtures critiques + preuves GED liées (`SCR-OQ-EQMS-05.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-EQMS-06** | **Sanad eQMS — 5 Rapports BPF Imprimables A4 / PDF Opposables dont `EI-CHG-01` (Jalon 3.7bis)** :<br>1. Cliquer sur `🖨️ PDF` sur une Déviation, une CAPA, un Audit, `🖨️ EI-CHG-01` sur un Change Control et `🖨️ Imprimer Matrice Habilitations SOP (PDF)` dans Formations SOP.<br>2. Vérifier l'affichage de l'en-tête MIPH, du filigrane (`BROUILLON` vs `OFFICIEL — CLÔTURÉ`), de l'empreinte `SHA-256` et du bouton `🖨️ Imprimer / Enregistrer en PDF (A4)`. | • Les 5 états BPF s'affichent sans erreur (`HTTP 200`), avec filigrane dynamique et traçabilité complète (`SCR-OQ-EQMS-06.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-AI-01** | **Copilote IA Réglementaire — Gating Commercial `ai_assistant_enabled` & Souveraineté Loi 18-07 (Jalon 3.1)** :<br>1. Sur un tenant avec `ai_assistant_enabled = false`, vérifier le masquage du bouton `✨ Copilote IA` dans la barre d'outils et le retour `HTTP 403` sur `/api/v1/copilot/*`.<br>2. Activer l'option `Assistant IA` dans la Console Super-Admin, ouvrir `✨ Copilote IA` → onglet `🛡️ Souveraineté` : vérifier que seul le PDT ou l'Admin Labo peut modifier la politique (`HTTP 403` pour un rédacteur), que le mode `Souverain Strict` est actif par défaut et que toute modification est tracée (`AI_COPILOT_SETTINGS_UPDATED`). | • Option commerciale strictement isolée par tenant ; modale `#modal-ai-copilot` déplaçable/redimensionnable et Mobile-First ; zéro fuite Cloud sans consentement explicite (`SCR-OQ-AI-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-AI-02** | **Copilote IA Réglementaire — Rédaction CTD/DM, Générateur SOP BPF (7 sections) & Sauvegarde GED « Human-in-the-Loop » (Jalon 3.1)** :<br>1. Dans `✨ Copilote IA` → `✍️ Rédaction CTD / DM`, sélectionner un dossier/médicament et la rubrique `3.2.P.2`, cliquer sur `✨ Générer Draft v0.1` : vérifier la présence obligatoire du bandeau **`Draft v0.1 - Suggestion IA`**, de l'empreinte `prompt_hash` SHA-256 et de l'entrée Audit Trail `AI_COPILOT_DRAFT_GENERATED`.<br>2. Dans `📋 Générateur SOP BPF`, générer une SOP `Déviations & CAPA`, vérifier la présence des 7 sections BPF/GAMP 5 puis cliquer sur `💾 Enregistrer en GED (Brouillon v0.1)` : vérifier que le document créé en GED (`02_Assurance_Qualite_BPF/02_01_Manuel_Qualite_Procedures`) est **strictement au statut `brouillon`** (aucune auto-approbation). | • Marqueur d'origine IA systématique, zéro auto-approbation, traçabilité `AI_COPILOT_SOP_GENERATED` et `AI_COPILOT_SAVED_TO_GED_DRAFT` (`SCR-OQ-AI-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-AI-03** | **Copilote IA Réglementaire — Audit de Cohérence Multi-Rubriques & Traduction Médicale FR ↔ AR (Jalon 3.1)** :<br>1. Dans `🔍 Audit Cohérence`, sélectionner un dossier CTD et lancer l'analyse : vérifier le calcul du score de préparation (0–100), la détection des pièces obligatoires manquantes, des certificats BPF expirés et des écarts de parité FR↔AR.<br>2. Dans `🌐 Traduction FR↔AR`, filtrer le glossaire pharmaceutique officiel et traduire un extrait de Notice `1.P.2` (`FR → AR`) : vérifier l'alignement terminologique ANPP et l'enregistrement dans `📜 Historique ALCOA+`. | • Audit croisé déterministe opérationnel, glossaire officiel trilingue FR/AR/EN disponible hors-ligne et historisation complète (`AI_COPILOT_AUDIT_RUN`, `AI_COPILOT_TRANSLATE` ; `SCR-OQ-AI-03.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-SEC-P0-01** | **Durcissement Sécurité P0 — Isolation GED (`SEC-01`), Anti-XSS (`SEC-02`) & Restauration `.sanad` (`SEC-10`/`LOG-01`)** :<br>1. Connecté en `auditeur_inspecteur` ou `consultant_externe` non affecté, tenter `GET /api/v1/ged/documents/{id}` et `GET /api/v1/ged/documents/{id}/preview-text` : vérifier le rejet `HTTP 403`.<br>2. Créer un document GED contenant `<img src=x onerror=alert(1)>` dans le titre et ouvrir le volet aperçu : vérifier l'affichage échappé sans exécution JS (`CSP` sans `unsafe-eval`).<br>3. Tenter `POST /api/v1/system/backup/restore` avec `archive_seal` vide (`HTTP 422`), ou en mode SaaS sans droit `SYS_MAINT` (`HTTP 403`), ou avec une ligne `organization_id: null` / compte `directeur_technique` : vérifier le rejet strict et la restauration des blobs via `SaveForTenant` avec `SAVEPOINT`. | • Zéro IDOR GED, zéro XSS stocké, isolation multi-tenant `.sanad` et intégrité `ArchiveSeal` vérifiées côté serveur (`SCR-OQ-SEC-P0-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-SEC-P0-02** | **Durcissement 21 CFR Part 11 P0 — Ré-Authentification Unifiée, Anti-Rejeu TOTP & Verrouillage Anti-Bruteforce (`GXP-01`/`GXP-02`)** :<br>1. Sur l'ensemble des 18 endpoints de signature/scellement/clôture (GED, Dossier, Workflow, Corporate, Variations, Rapports, DM, DM QMS, DM Modif, Pré-soumission, Compléments, Rappels, Paramètres, Inspections, eQMS, ReauthSign), tenter un appel sans mot de passe ou avec TOTP seul : vérifier le rejet `HTTP 401` et l'entrée Audit Trail `SIGNATURE_REAUTH_FAILED`.<br>2. Répéter 5 échecs consécutifs de mot de passe sur un endpoint de signature : vérifier le verrouillage automatique du compte (`HTTP 423 Locked`, 15 min BPF).<br>3. Sur un compte 2FA TOTP actif, vérifier le rejet d'un code TOTP réutilisé dans la même fenêtre de 30 s. | • Conformité stricte FDA 21 CFR Part 11 §11.200 sur 100 % des actes opposables ; rôles `"admin"` hérités supprimés (`SCR-OQ-SEC-P0-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-SEC-P1-01** | **Durcissement Sécurité, Concurrence & Intégrité Audit Trail P1 (`GXP-03`, `SEC-05..11`, `CONC-01`, `LOG-02`)** :<br>1. Appeler `GET /api/v1/audit/verify-chain` avec un compte disposant de `audit:view` : vérifier la réponse JSON `{ valid: true, broken_links: 0, total_entries > 0 }`.<br>2. Envoyer une requête `POST` avec `Sec-Fetch-Site: cross-site` ou un en-tête `Origin` tiers : vérifier le blocage `HTTP 403` (`CSRFOriginGuard`).<br>3. Dépasser 20 requêtes/min sur `POST /api/v1/auth/login` ou 10 requêtes/min sur `POST /api/v1/public/lead` depuis la même IP : vérifier le retour `HTTP 429 Too Many Requests` avec `Retry-After: 60`.<br>4. Exporter les coûts ANPP en CSV avec un libellé commençant par `=CMD` : vérifier la neutralisation par préfixe apostrophe (`'=CMD`) via `encoding/csv`.<br>5. Vérifier en mode `DEPLOYMENT_MODE=saas` que `/api/v1/system/reg-packages/*` refuse un rôle tenant (`directeur_technique`) et que `APP_ENV=production` interdit la dérivation de clé Ed25519 depuis `JWT_SECRET`.<br>6. Vérifier le blocage des redirections 30x anti-SSRF sur les sondes eSCL et les appels LLM, la garde `is_locked = TRUE AND locked_by = $6` sur le check-in documentaire, et le support SMTP `SMTP_USERNAME`/`SMTP_PASSWORD` + TLS implicite port `465`. | • Chaîne Audit Trail SHA-256 vérifiable par API (`LogTx` atomique), protection CSRF/SSRF/CSV/RateLimit active, absence de TOCTOU et conformité ALCOA+ (`SCR-OQ-SEC-P1-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-UI-MF-01** | **Ergonomie Mobile-First P1 — Viewports `360px` / `390px`, Modales `dvh` & Détection `SanadUI` (`UI-01`)** :<br>1. Ouvrir SANAD PHARMA en émulation mobile (`360×800` et `390×844`) et vérifier l'absence totale de débordement horizontal (`scrollWidth <= innerWidth`) sur la vue principale, l'Audit Trail, la prévisualisation documentaire et le Parapheur PDT.<br>2. Ouvrir les modales `#modal-audit-dialog`, `#modal-doc-preview-dialog` et `#modal-parapheur-dialog` sur mobile : vérifier qu'aucun `min-width` rigide ne déborde et que la hauteur respecte `dvh` (`<= 92dvh`).<br>3. Vérifier sur desktop que toutes les modales restent déplaçables et redimensionnables et que la détection de breakpoint passe exclusivement par `window.SanadUI`. | • Zéro débordement horizontal sur `360px`/`390px`, conformité Mobile-First et règles ergonomiques `AGENTS.md` (`SCR-OQ-UI-MF-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-PERF-P2-01** | **Robustesse, Performance SQL & Précision Financière P2 (`CONC-02`, `CONC-03`, `SEC-09`, `LOG-03`, `DOC-01`)** :<br>1. Charger `GET /api/v1/admin/users` et `GET /api/v1/admin/roles` : vérifier le chargement par lots sans N+1 SQL et la borne `LIMIT 500`.<br>2. Vérifier le budget cumulatif anti zip-bomb (`16 Mo`) dans `internal/ged/extractor.go`, `ReadHeaderTimeout` / `MaxHeaderBytes` sur les serveurs HTTP (`cmd/server`, `cmd/scan-agent`) et le plafonnement `MaxBytesReader(64 Ko)` sur `scan-agent /scan`.<br>3. Provoquer une erreur interne simulée sur les endpoints redevances/libérations/scanner/backup/setup : vérifier que la réponse HTTP `500` ne divulgue aucune erreur SQL brute (`SEC-09`) tandis que le détail est journalisé côté serveur.<br>4. Vérifier la consolidation financière DAF (`GetCostConsolidationSummary`) sur des montants fractionnaires : vérifier l'absence de dérive IEEE-754 grâce au calcul en centimes entiers `int64` (`LOG-03`), ainsi que la purge mémoire automatique de `GateHandler.attempts` et `totpLastStepMap` (`CONC-03`). | • Zéro N+1 sur l'administration RBAC, zéro fuite SQL en HTTP 500, arithmétique DAF exacte au centime et identifiants OQ uniques (`SCR-OQ-PERF-P2-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-PORTAL-02** | **Vitrine Publique (`portal.html`) & Pitch Exécutif (`presentation.html`) Alignés Produit 2026** :<br>1. Ouvrir `/` (`portal.html`) et basculer entre **FR**, **AR (RTL)** et **EN** : vérifier l'affichage des modules **SANAD eQMS BPF & ISO 13485**, **Pharmacovigilance BPPV v2**, **Salle d'Inspection Virtuelle & ASMF/QTA**, **65 PDF officiels hors-ligne / `.pkg` Ed25519** et **Copilote IA Souverain (Loi 18-07)**.<br>2. Ouvrir `#/demo?type=onboarding` en viewport `360px` : vérifier la disposition responsive Mobile-First (`.sp-grid-2`, zéro débordement horizontal) et la soumission des 4 options (`eqms_enabled`, `fts_enabled`, `ai_assistant_enabled`, `multi_unit_dt_enabled`).<br>3. Ouvrir `/presentation` (si `ENABLE_PITCH_DECK=true`) : vérifier le deck de **11 slides**, la slide dédiée eQMS/PV/Inspection/Copilote IA et l'exactitude réglementaire de la Slide 6 (ré-authentification Argon2id obligatoire + TOTP anti-rejeu sur 18 actes). | • Vitrine trilingue FR/AR/EN et pitch deck 100 % alignés avec l'état réel qualifié de SANAD PHARMA (`SCR-OQ-PORTAL-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-VSS-01** | **Clé Fragmentée Vérifiable 2-sur-3 (Feldman VSS sur P-384) & Contrôle Individuel Autonome** :<br>1. Ouvrir `⚙️ Administration` → `🔐 Gérer Chiffrement & Clés` et lancer `🗝️ Générer Clé Fragmentée Vérifiable 2-sur-3` : vérifier la génération de 3 parts `SANAD-KEY-V2-...` (PDT, DG, Séquestre) et l'affichage/enregistrement des engagements publics `(C0, C1)` sur courbe `P-384`.<br>2. Saisir **une seule part** dans la section *« Vérifier ma part individuellement »* et cliquer sur `🔍 Vérifier ma part` (`POST /api/v1/admin/security/split-key/verify-single`) : vérifier le retour `valid: true` sans réunir le quorum ni exposer la clé maîtresse.<br>3. Altérer 1 caractère de la part et relancer la vérification : vérifier le rejet immédiat (`valid: false`).<br>4. Tester la reconstruction 2-sur-3 (`Part 1 + Part 3`) via `POST /api/v1/admin/security/split-key/verify` : vérifier la validité `valid: true` ainsi que la rétrocompatibilité des anciennes parts `V1`. | • Preuve mathématique `y_i·G == C0 + i·C1` validée individuellement, zéro exposition du secret et terminologie unifiée **« Clé Fragmentée Vérifiable 2-sur-3 »** dans toute l'UI et la vitrine (`SCR-OQ-VSS-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-WMS-01** | **Option Commerciale « Sanad WMS/ERP » — Socle SQL, Gating `stock_enabled`, 69 Wilayas & 6 Zones Types BPF (Jalon 3.8.1)** :<br>1. Sur un tenant avec `stock_enabled = false` (`ENABLE_STOCK_MODULE` désactivé), appeler `GET /api/v1/stock/overview` : vérifier le rejet strict **`HTTP 403 Forbidden`**.<br>2. Activer l'option `stock_enabled = true` (Super-Admin ou `ENABLE_STOCK_MODULE=true`), vérifier `GET /api/v1/stock/wilayas` (**69 wilayas** `01` à `69` FR/AR) et exécuter `POST /api/v1/stock/init-default-zones` : vérifier la création idempotente de l'entrepôt principal et des **6 zones types BPF** (`15–25°C`, `2–8°C`, `Quarantaine`, `Rejets`, `Échantillothèque CQ`, `Coffre Psychotropes`).<br>3. Créer un article `MP_API` psychotrope (`POST /api/v1/stock/items`) : vérifier l'activation automatique de `requires_sscc = true`, le stockage exact du CUMP et le masquage strict de `cump_dzd` pour les rôles tiers externes (`consultant_externe`, `auditeur_inspecteur`). | • Option commerciale 100 % isolée par tenant, RBAC 2 rôles (`magasinier_gmp`, `analyste_cq`) / 5 permissions (`STOCK_*`), 69 wilayas et secret commercial protégé (`SCR-OQ-WMS-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-WMS-02** | **Moteur WMS — Réception Quarantaine, FEFO, Psychotropes (Décret 19-379 / 21 CFR Part 11), GS1 DataMatrix & Sondes T°C ↔ eQMS (Jalon 3.8.2)** :<br>1. Scanner un code GS1 DataMatrix `(01)...(17)...(10)...(21)...` via `POST /api/v1/stock/gs1/parse` : vérifier l'extraction exacte GTIN/Lot/Péremption/Série et l'association automatique à l'article `stock_items`.<br>2. Réceptionner un lot psychotrope via `POST /api/v1/stock/receipts` : vérifier l'exigence des contenants SSCC (`HTTP 400` si absents), la création du mouvement `EN_ATTENTE_VISA_PSYCHOTROPE`, le rejet SoD si le même utilisateur tente d'approuver, le rejet `HTTP 422` en cas d'écart de quantité (tolérance zéro), puis la validation 21 CFR Part 11 du PDT (`POST /api/v1/stock/psychotropics/approve/{id}`) et la présence du solde exact dans `GET /api/v1/stock/psychotropics/register`.<br>3. Allouer un produit libéré via `POST /api/v1/stock/allocate` avec `min_shelf_life_days = 180` et `wilaya_code` : vérifier l'ordre strict **FEFO** (`expiry_date ASC`) et le recalcul exact du CUMP.<br>4. Importer des relevés CSV T°C hors plage `2–8 °C` via `POST /api/v1/stock/temperature/import` : vérifier le blocage automatique en `BLOQUE_EXCURSION`, l'ouverture automatique d'une Déviation critique `chaine_froid` dans `eqms_deviations` (si `eqms_enabled`), le blocage `HTTP 412` avant évaluation de la déviation puis la levée signée 21 CFR Part 11 par le PDT (`POST /api/v1/stock/excursions/{id}/resolve`). | • Conformité Décret 19-379 (tolérance zéro & SoD 21 CFR Part 11), allocation FEFO, parseur GS1 natif et couplage automatique chaîne du froid ↔ SANAD eQMS (`SCR-OQ-WMS-02.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-WMS-03** | **Contrôle Qualité ($\sqrt{n}+1$, CoA 21 CFR Part 11) & Atelier eBMR (BOM, Vide de Ligne, Centrale de Pesée & Généalogie) (Jalon 3.8.3)** :<br>1. Sur un lot MP en quarantaine composé de `9` fûts SSCC, créer un prélèvement CQ (`POST /api/v1/stock/qc/samples`) : vérifier le calcul automatique **`ceil(sqrt(9)) + 1 = 4`** fûts à prélever et la déduction immédiate vers la zone Échantillothèque CQ (`PRELEVEMENT_CQ`).<br>2. En `analyste_cq`, enregistrer les résultats analytiques (`PUT /api/v1/stock/qc/samples/{id}/results`) avec titre `95%` et humidité `5%`, puis tenter la libération avec le même compte : vérifier le rejet strict **`HTTP 403`** (SoD).<br>3. En Pharmacien DT (`STOCK_RELEASE_PDT`), libérer le lot avec signature 21 CFR Part 11 (`POST /api/v1/stock/qc/samples/{id}/release`) : vérifier la génération du CoA numéroté et scellé `SHA-256` (`GET /api/v1/stock/qc/samples/{id}/coa`) et le passage du lot à `LIBERE`.<br>4. Créer une BOM versionnée avec correction de charge active (`POST /api/v1/stock/boms`) et un Ordre de Fabrication (`POST /api/v1/stock/production-orders`), puis tenter une pesée avant Vide de Ligne : vérifier le blocage **`HTTP 412`**.<br>5. Signer la checklist de Vide de Ligne (`POST /api/v1/stock/production-orders/{id}/line-clearance`), tenter une pesée hors tolérance (`HTTP 422`), puis enregistrer la pesée corrigée (`11.0803 kg` pour `10 kg` théorique) et clôturer l'OF (`POST /api/v1/stock/production-orders/{id}/complete`) : vérifier la création du lot Produit Fini en **`QUARANTAINE`**, le calcul exact du rendement/coût de revient et l'arbre de généalogie (`GET /api/v1/stock/lots/{id}/genealogy`). | • Ségrégation CQ/PDT (SoD), scellement CoA SHA-256, verrou Vide de Ligne, correction de charge titre/humidité exacte et généalogie `lot_genealogy` opposable (`SCR-OQ-WMS-03.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-WMS-04** | **Intégrations SANAD (DCE, Rappel 24h & Mock Recall, MIPH), Étiquettes Zebra `.zpl`, États FR/AR & UI 3 Volets Mobile-First (Jalon 3.8.4)** :<br>1. Dans la Console Super-Admin, cocher `Sanad WMS/ERP (Stocks & eBMR)` (`stock_enabled = true`) et vérifier l'apparition du bouton `🏭 Stocks & eBMR` dans la barre d'outils desktop et mobile (masqué si `stock_enabled = false`).<br>2. Synchroniser un dossier `import_lot_releases` signé PDT via `POST /api/v1/stock/integrations/dce-release` : vérifier l'entrée directe du lot au statut `LIBERE` avec recalcul CUMP.<br>3. Générer l'étiquette Zebra ZPL II (`GET /api/v1/stock/lots/{id}/label.zpl`) : vérifier la présence des commandes `^XA`/`^XZ`, du statut BPF et du DataMatrix GS1.<br>4. Lancer une Simulation de Rappel (`POST /api/v1/stock/mock-recall`) puis un gel réel depuis `lot_recalls` (`POST /api/v1/stock/integrations/recall-freeze`) : vérifier le chronométrage `< 24h`, la traversée complète de `lot_genealogy` et le passage immédiat des lots en **`BLOQUE_RAPPEL`**.<br>5. Ouvrir les états FR/AR `ES-WMS-01`, `ES-WMS-02`, `EI-WMS-01`, `EI-WMS-03` dans la modale d'aperçu imprimable et exporter `GET /api/v1/stock/reports/valuation.csv` : vérifier l'absence totale de mention TAP, la protection anti-injection CSV et le rejet **`HTTP 403`** pour les rôles tiers externes (`consultant_externe`).<br>6. Vérifier l'interface 3 volets `web/js/stock.js` en viewport `360px` / `390px` : zéro débordement horizontal, zéro boîte native (`alert`/`confirm`/`prompt`), modale `#modal-stock-form` déplaçable et redimensionnable.<br>7. Se connecter avec un compte `magasinier_gmp` ou `analyste_cq` : vérifier la redirection automatique post-login sur l'univers `🏭 Stocks & eBMR` (sans erreur `Zero-Trust DOC_READ`) lorsque `stock_enabled = true`, l'affichage du libellé FR/AR dans le badge utilisateur, le masquage strict de la barre d'actions CTD (`#main-toolbar`), du bouton `✨ Copilote IA`, de la recherche CTD (`#search-box`, `Aller à...`) et du bouton `Init. 6 Zones BPF` (réservé PDT / Admin Labo), et un message explicite d'activation si `stock_enabled = false`. | • Intégrations natives DCE/Rappel 24h/MIPH opérationnelles, étiquettes ZPL, rapports FR/AR sans TAP, routage post-login et cloisonnement Need-to-Know `magasinier_gmp`/`analyste_cq` conformes RBAC/21 CFR Part 11 et UI 3 volets Mobile-First conforme `AGENTS.md` (`SCR-OQ-WMS-04.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-DM-LOC-01** | **Fabrication Locale des Dispositifs Médicaux — Fiche DM, Checklist ANPP, Rétroplanning ISO 11607 / Note 62-2026, Recevabilité 13 pts & Formulaire `ES-REG-02-DM` (Décret 20-324 & Arrêté 10/05/2021)** :<br>1. Dans `📚 Référentiels` → `Dispositifs Médicaux`, cliquer sur `➕ Nouveau DM`, choisir `Fabrication Locale (Volet Éco : PCSU DZD)` : vérifier que le bloc `🏭 Site de Fabrication, Établissement MIPH & Certification ISO 13485` reste visible (permettant d'associer le site local DZ, l'établissement MIPH et le N° ISO 13485) tandis que le bloc importation (`🌍 Fabricant Légal Étranger, CE & CLV`) est masqué.<br>2. Créer un dossier `HOMOLOG_DM` pour ce DM local (ex. Classe IIa Stérile) : vérifier dans la checklist générée que `DM.Q.3` (CLV/FSC) est **`NA`**, `DM.Q.2` (Déclaration de conformité nationale/ISO) est **`E`**, que les 5 pièces locales `DM.L.1` (DMR/MDF), `DM.L.2` (Validation 3 lots pilotes/industriels + CoA PF), `DM.L.3` (Structure PCSU DZD), `DM.L.4` (SMF / Salle propre / Rapport BPF local) et `DM.L.5` (Spécifications & CoA Matières Premières Critiques) sont **`E`**, ainsi que `DM.S.3` (Biocompatibilité ISO 10993) et `DM.C.1` (Évaluation clinique / équivalence).<br>3. Vérifier dans la barre de rétroplanning critique qu'aucune mention médicament (`Zone IVb`) n'apparaît pour le DM (le jalon affiche `Stabilité DM (Note 62-2026), Vieillissement & Barrière stérile (ISO 11607)`).<br>4. Ouvrir la grille `📑 Recevabilité (13 pts)` (`#modal-dm-recevabilite`), passer 2 points en `Non Applicable (NA)` et laisser les 11 autres en `Conforme (C)` : vérifier que le score affiche `11 / 11 Points Conformes (2 NA)` avec la décision `✓ COMPLET ET RECEVABLE` (et non `IRRECEVABLE`), puis enregistrer (`PUT /api/v1/dossiers/{id}/dm-recevabilite`).<br>5. Ouvrir le formulaire officiel `ES-REG-02-DM` : vérifier qu'aucune donnée de repli importation (`DE`, `TÜV SÜD`, `BfArM`) n'apparaît pour le DM de fabrication locale. | • Distinction complète Fabrication Locale vs Importation DM conforme Décret 20-324, rétroplanning DM dédié ISO 11607/Note 62-2026 et modale `#modal-new-dm` Mobile-First (`.mf-grid-2`/`.mf-grid-3`) sans débordement horizontal (`SCR-OQ-DM-LOC-01.png`).<br> • Traçabilité ALCOA+ complète sur la création DM, checklist et sauvegarde recevabilité. | [ ] PASS<br>[ ] FAIL |
| **OQ-CLF-41-01** | **Note ANPP N° 41-2026 (10/05/2026) — Veille Réglementaire PDF & Parcours `CLASSIF_PRODUIT` dans le Cockpit Dossiers** :<br>1. Ouvrir `📜 Veille & Base Réglementaire` et filtrer sur `41-2026` : vérifier la présence de la fiche `ANPP Note N° 41-2026` (10/05/2026) et l'ouverture du PDF officiel embarqué `anpp_note_41_2026_classification_produits.pdf`.<br>2. Dans `📁 Dossiers CTD / DM`, cliquer sur `➕ Nouveau Dossier ANPP`, sélectionner `CLASSIF_PRODUIT — Demande de Classification Produit (Note ANPP 41-2026)` : vérifier l'affichage du panneau `#nd-classif-options` (`Régime d'Origine` + `Qualité du Demandeur`) et le caractère optionnel du produit référentiel.<br>3. Créer un dossier en mode **Produit Importé + Établissement Pharmaceutique** : vérifier la génération des 7 exigences `CLF.1` à `CLF.7` avec `CLF.4` (`E`), `CLF.5` (`NA`) et `CLF.7` (`E`).<br>4. Créer un second dossier en mode **Production Locale + Opérateur Économique** (sans produit lié) : vérifier `CLF.4` (`NA`), `CLF.5` (`F`), `CLF.6` (`E`) et `CLF.7` (`NA`), puis vérifier le filtre `Classif. 41-2026` dans la barre d'outils du Cockpit Dossiers. | • PDF officiel Note 41-2026 consultable et checklist conditionnelle 7 points conforme Note N° 41/MIP/ANPP/DG/NOTE/26 (`SCR-OQ-CLF-41-01.png`).<br> • Zéro boîte native (`alert`/`confirm`/`prompt`), modale `#modal-new-dossier` déplaçable/redimensionnable et Mobile-First (`.mf-grid-2`). | [ ] PASS<br>[ ] FAIL |
| **OQ-GED-EXP-01** | **Contrôle de Validité des Pièces GED Rattachées — Badges Checklist, Audit Pré-Dépôt & Verrou Visa PDT (21 CFR Part 11)** :<br>1. Rattacher à une exigence `[E]` (ex. `DM.A.6` attestation fiscale < 3 mois ou `DM.Q.1` ISO 13485) une pièce GED dont `expiry_date` est **dépassée** : vérifier l'affichage du badge `🔴 EXPIRÉ (JJ/MM/AAAA)` sur la ligne de checklist et du compteur `🔴 1 pièce(s) [E] expirée(s)` dans l'en-tête du dossier.<br>2. Rattacher une pièce dont `expiry_date` est dans **≤ 60 jours** (ou antérieure à la date cible de dépôt) : vérifier le badge `🟠 Expire dans X j` / `🟠 Expire avant dépôt`. Vérifier qu'une pièce sans `expiry_date` (ex. `DM.A.3` Décision PDT) n'affiche aucune fausse alerte.<br>3. Lancer `🔍 Audit Pré-Dépôt` (`GET /api/v1/dossiers/{id}/pre-submission-audit`) : vérifier que le contrôle **`GED_DOCUMENTS_VALIDITY`** ressort `BLOQUANT` (rouge) si une pièce `[E]` est expirée, `AVERTISSEMENT` (orange) si proche de l'échéance, et `CONFORME` sinon.<br>4. En tant que Pharmacien DT, tenter d'apposer le visa final (`POST /api/v1/dossiers/{id}/sign-pdt`) sur un dossier à 100 % contenant une pièce `[E]` expirée : vérifier le refus serveur strict mentionnant le code de la pièce expirée à renouveler. | • Garde-fou serveur strict sur `SignDossierPDT` / `CanValidateInternal` et contrôle `GED_DOCUMENTS_VALIDITY` conformes BPF / 21 CFR Part 11 (`SCR-OQ-GED-EXP-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-CTD-NF-01** | **Matrice CTD Fabrication Locale (`NF` / `RF` / `MF`) — Neutralisation des Pièces « Pays d'Origine » & Variations** :<br>1. Créer un nouveau dossier CTD Médicament en procédure **`NF`** (Fabrication Locale) : vérifier que les pièces spécifiques importation (`1.H.2` AMM pays d'origine, `1.H.3` CPP OMS, `1.H.5` Benchmark international, `1.P.1.1`–`1.P.1.3` RCP/Notice/Étiquetage pays d'origine) et les pièces variation (`1.H.6`, `1.H.7`, `1.H.11`, `1.H.12`) sont générées en **`[NA]`** (exclues du dénominateur de complétude), et que `1.H.1` (Courrier détenteur) est en **`[F]`**.<br>2. Créer un dossier **`NI`** (Importé) : vérifier que `1.H.1`–`1.H.3`, `1.H.5` et `1.P.1.1`–`1.P.1.3` restent bien **`[E]`** (Exigé). | • Séparation stricte des exigences CTD Fabrication Locale vs Importation conforme au Guide CTD ANPP Juillet 2025 (`SCR-OQ-CTD-NF-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-ONB-01** | **Assistant 5 Étapes GxP, Import Massif DE/DH (« Pack Vivant J+7 »), Rattachement GED & PV Go-Live PDF (Jalon 3.11)** :<br>1. Connecté en `admin_laboratoire` ou `directeur_technique`, ouvrir `🚀 Démarrage GxP` (`GET /api/v1/tenant/onboarding-status`) : vérifier l'affichage des **5 étapes GxP** (Sécurité 2FA/AES-256, Agrément MIPH/SOP/QTA, Import DE/DH & Pack Vivant GED, Activation PV/DCE, Qualification Pilote & PV Go-Live) dans une modale déplaçable, redimensionnable et Mobile-First.<br>2. Cliquer sur `📥 Import Massif DE/DH & Pack Vivant`, télécharger le modèle multi-onglets `📊 Modèle Excel (.xlsx)` (`GET /api/v1/onboarding/import/template?format=xlsx`) puis déposer un tableur `.xlsx`/`.csv` (contenant 1 médicament DE dont la date d'expiration est `< 180 jours`, 1 doublon ou classe DM invalide) + une archive `.zip` Pack Vivant (PDFs `DE`, `RCP`, `_ETABLISSEMENT/Agrement_MIPH.pdf`) et cliquer sur `🔍 Prévisualiser & Contrôler` (`POST /api/v1/onboarding/import/preview`) : vérifier le comptage exact des lignes `OK`/`ALERTE (J-180)`/`ERREUR` et des PDFs détectés **sans aucune écriture en base**.<br>3. Corriger ou activer *« Ignorer les lignes en erreur »* puis cliquer sur `✅ Exécuter l'Import Transactionnel` (`POST /api/v1/onboarding/import/commit`, confirmation via `showConfirmModal`) : vérifier la création atomique du produit + dossier en statut **`approuve_anpp`** (alertes J-180 actives), l'archivage chiffré AES-256-GCM des PDFs GED en `v1.0` `en_vigueur` liés à la checklist et la trace immuable **`LEGACY_PORTFOLIO_IMPORTED`** dans l'Audit Trail SHA-256.<br>4. Dans l'onglet `2. Pack Vivant GED (Glisser-Déposer)` (`GET /api/v1/onboarding/pack-vivant`), glisser-déposer un PDF `CoA` sur la pastille `CoA` (`POST /api/v1/onboarding/pack-vivant/upload`) : vérifier le passage au vert de la pastille et la trace **`ONBOARDING_PACK_DOC_ATTACHED`**.<br>5. Cliquer sur `📄 Télécharger le PV Go-Live GxP (PDF)` (`GET /api/v1/onboarding/golive-pv/pdf`) : vérifier la génération du PDF contenant l'inventaire cryptographique SHA-256 des pièces GED reprises, les blocs de signature PDT/AQ et la trace **`ONBOARDING_GOLIVE_PV_GENERATED`**. | • Import transactionnel 100 % atomique (`pgx.Tx` + `auditService.LogTx`), détection pré-import des erreurs/doublons/J-180, chiffrement `SNDC01` des pièces Pack Vivant et PV Go-Live opposable ALCOA+ (`SCR-OQ-ONB-01.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-SEC-P0-03** | **Durcissement Audit P0 (Décembre 2026) — Migrations `schema_migrations` (`DB-01`), Cloisonnement `.sanad` (`SEC-01`/`GXP-05`/`SEC-02`), Machines à États CTD & eBMR (`GXP-01`/`LOG-01`/`LOG-02`/`GXP-07`), IP Audit (`SEC-03`), SoD Comptes Privilégiés (`SEC-04`) & Anti-XSS `data-*` (`XSS-01`)** :<br>1. Démarrer le serveur sur base vierge/existante : vérifier la table `schema_migrations` et l'application automatique de la migration `081_note_41_2026_classification_and_dm_local.sql` (`procedure_code VARCHAR(32)` + Note 41-2026).<br>2. Connecté en `admin_systeme_local` (Tenant A), tenter `GET /api/v1/system/backup/export?org_id=<Tenant_B>` et `POST /api/v1/system/backup/restore` en mode SaaS ou avec `database/dossiers.json` altéré : vérifier le rejet strict (`HTTP 403` / `HTTP 422` via `tables_checksums`) et le rejet `EncryptedCASStorage.Open("../../.env")`.<br>3. Tenter `POST /api/v1/dossiers/{id}/items/{itemId}/status` avec `{"status":"approuve_dt"}`, tenter de soumettre en revue une section `approved_sealed` v1.0, ou de passer un dossier `brouillon` directement à `approuve_anpp` : vérifier le rejet strict serveur.<br>4. En WMS/eBMR, tenter `ReleaseQCLotPDT` (`LIBERE`) sur un lot `NON_CONFORME` (`HTTP 422`), ou `RecordWeighing` sur un lot MP périmé (`HTTP 409`) ou psychotrope sans `STOCK_RELEASE_PDT` (`HTTP 403`).<br>5. Envoyer `X-Forwarded-For` / `X-Client-Public-IP` forgés sur `/api/v1/auth/login` : vérifier que `getClientIP` les ignore ; connecté en `admin_laboratoire`, tenter `reset-password`/`reset-totp` sur le compte PDT (`1.A.7`) : vérifier `HTTP 403`.<br>6. Créer une entité (tenant/utilisateur/document/lot) contenant une apostrophe et du HTML (`Labo d'Alger <b>`) et cliquer sur les boutons d'action (`super_admin.js`, `admin.js`, `corporate.js`, `eqms.js`, `stock.js`) : vérifier l'absence de `SyntaxError` et zéro exécution XSS. | • 11/11 bloqueurs P0 vérifiés par tests automatisés (`database_test.go`, `encryption_test.go`, `audit_p0_regression_test.go`) et conformité stricte OWASP ASVS / 21 CFR Part 11 / Décret 19-379 (`SCR-OQ-SEC-P0-03.png`). | [ ] PASS<br>[ ] FAIL |
| **OQ-SEC-P1-02** | **Durcissement Audit P1 (Décembre 2026) — Sceaux §11.70 (`GXP-02`), Recalcul SHA-256 & `TRUNCATE` Audit (`GXP-03`), Audit WMS (`GXP-04`), SoD 1.A.4/PV (`GXP-06`), Transactions ACID (`DB-02`/`DB-03`/`DB-04`), eQMS/Fees/WMS (`LOG-03`/`LOG-04`/`LOG-05`), FTS/2FA (`SEC-05`/`SEC-06`), `/health` (`ARCH-01`) & Mobile-First (`XSS-02`/`UI-01..03`)** :<br>1. Appeler `GET /api/v1/audit/verify-chain` après une série d'opérations métier et WMS (`PutawayLot`, `AllocateFEFO`, `ReturnStock`, `ImportTemperatureReadings`) : vérifier le recalcul intégral SHA-256 du contenu et la présence du trigger `trg_audit_logs_no_truncate` (Migration `082`).<br>2. Tenter l'auto-vérification `1.A.4` par l'émetteur du bordereau (`VerifyPaymentSlip1A4`) ou l'annulation d'un ICSR (`NullifyICSR`) sans ré-authentification 21 CFR Part 11 : vérifier le rejet strict.<br>3. Vérifier que le sceau PDT (`SignDossierPDT`, `BatchApproveSections`, `SealVariationDT`) change dès que le contenu/document GED lié change (§11.70).<br>4. En eQMS, tenter de modifier un Change Control `cloture`, de promouvoir en `approuve_interne` par un seul évaluateur ou avec une `reserve`, ou de clôturer une CAPA avec actions non `terminee` : vérifier le rejet.<br>5. Vérifier en `contributeur_rd_prod` que `GET /api/v1/ged/search` et `GET /api/v1/ged/documents/{id}/versions` filtrent `SECRET_COMMERCIAL` (`1.A.4`/`1.H.4`/`1.H.5`).<br>6. Vérifier `/health` (`HTTP 503` si DB arrêtée), les timeouts adaptatifs (180 s uploads/LLM/Silo), `docker-compose.prod.yml` (`pg_isready` paramétré), `window.escapeHtml(0) === "0"`, `withSubmitLock` anti double-clic et le rendu Mobile-First `360px` des modales. | • 17/17 anomalies P1 remédiées, tests automatisés (`audit_p1_regression_test.go`) et conformité GxP / OWASP / `AGENTS.md` validés (`SCR-OQ-SEC-P1-02.png`). | [ ] PASS<br>[ ] FAIL |

---

## 5. GESTION DES ANOMALIES, DÉVIATIONS & FICHES D'INCIDENT

Tout écart constaté lors de l'exécution d'un test doit être consigné dans la fiche de déviation ci-dessous :

### Fiche de Déviation UAT (Modèle à reproduire)
* **ID Déviation :** `DEV-[ID_TEST]-[N° ORDRE]` (ex. `DEV-OQ-AUD-01-01`)
* **Criticité GxP :** 
  - [ ] **Critique** (Blocage d'une exigence réglementaire légale 21 CFR Part 11 / ANPP, altération de données, faille d'authentification).
  - [ ] **Majeure** (Dysfonctionnement d'un workflow métier ou filtre, contournable sans risque pour la santé publique).
  - [ ] **Mineure** (Défaut cosmétique d'alignement UI ou coquille textuelle).
* **Description de l'anomalie :** Décrire précisément le comportement observé vs attendu.
* **Étapes de reproduction :** Liste numérotée exacte.
* **Preuve jointe :** Nom du screenshot ou extrait du journal système.
* **Impact sur la libération :** Bloquant / Non bloquant sous condition.

---

## 6. RAPPORT DE CLÔTURE & PROCÈS-VERBAL DE QUALIFICATION GXP

À l'issue de l'exécution complète du présent cahier de tests :

| Statistique de Qualification | Valeur Observée | Seuil d'Acceptabilité GxP |
| :--- | :---: | :---: |
| **Nombre total de tests exécutés :** | `...` | 100% des cas prévus |
| **Nombre de tests CONFORMES (PASS) :** | `...` | ≥ 98 % |
| **Nombre de déviations mineures acceptées :** | `...` | ≤ 2 (avec plan d'action CAPA) |
| **Nombre de déviations critiques :** | `...` | **0 Tolérance Zéro** |

### Visa et Approbation Formelle de la Recette

| Rôle | Nom & Prénom | Organisme / Société | Décision (Favorable / Réserves) | Signature & Date |
| :--- | :--- | :--- | :---: | :--- |
| **Auditeur Externe (Prestataire UAT)** | .............................. | .............................. | [ ] Qualifié  [ ] Non Qualifié | .............................. |
| **Responsable Assurance Qualité** | Nadir Toumi | Laboratoire Titulaire | [ ] Approuvé GxP | .............................. |
| **Pharmacien Directeur Technique** | Dr. Yacine Benkhalid | Laboratoire Titulaire | [ ] Bon pour Production | .............................. |

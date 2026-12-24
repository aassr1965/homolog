package assistant

// GuideEntry représente une fiche de connaissance intégrée (Manuel d'exploitation SANAD, délais réglementaires, dépannage).
type GuideEntry struct {
	Key            string
	SourceType     string // "guide_sanad" | "sla" | "fee_schedule"
	Title          string
	LegalReference string
	SectionLabel   string
	Content        string
}

// BuiltinGuideEntries contient les fiches opératoires SANAD PHARMA et les synthèses réglementaires clés
// (embarquées dans le binaire pour fonctionner en SaaS, Docker VPS et On-Premise sans fichier externe).
var BuiltinGuideEntries = []GuideEntry{
	{
		Key:            "guide:agrement_entite",
		SourceType:     "guide_sanad",
		Title:          "Création d'un Établissement Pharmaceutique & Dossier d'Agrément MIPH",
		LegalReference: "Guide SANAD — Module Établissements & Agréments (Arrêté 22 sept. 2025 / Décret 21-82)",
		SectionLabel:   "Établissements & Agréments",
		Content: `Pour créer une société / établissement pharmaceutique et suivre son dossier d'agrément ministériel (Fabrication, Importation, Exploitation ou Distribution en Gros) :
1. Ouvrez le domaine « 🏛️ Établissements & Agréments » dans la barre latérale gauche.
2. Cliquez sur « + Nouvel Établissement » et renseignez la raison sociale, la nature juridique (Fabricant, Importateur, Exploitant, Distributeur), le numéro RC, le NIF, l'adresse du site et le Pharmacien Directeur Technique (PDT).
3. Dans l'onglet « Agrément & Pièces Réglementaires », SANAD PHARMA génère automatiquement la checklist granulaire conforme au Décret exécutif n° 21-82 et à l'Arrêté du 22 septembre 2025 (statuts, bail/acte de propriété, plans des locaux, décision d'exercice du PDT, organigramme, liste des équipements).
4. Déposez chaque pièce via le bouton « 📎 Joindre » ou « 📷 Scanner » (avec OCR FR/AR), puis validez par le circuit Maker-Checker et la signature électronique du PDT.`,
	},
	{
		Key:            "guide:dossier_ctd_creation",
		SourceType:     "guide_sanad",
		Title:          "Création et Complétude d'un Dossier d'Enregistrement CTD (Modules 1 à 5)",
		LegalReference: "Guide SANAD — Module Dossiers CTD (Décision ANPP n° 01/2021 & Arrêté 22/03/2022)",
		SectionLabel:   "Dossiers CTD / AMM",
		Content: `Pour constituer un dossier d'enregistrement de médicament au format Common Technical Document (CTD) :
1. Accédez à « 📂 Dossiers CTD » dans la barre de navigation gauche.
2. Cliquez sur « + Nouveau Dossier CTD », sélectionnez le Produit Pharmaceutique, le Type de Dépôt (Enregistrement Initial, Renouvellement Quinquennal, Variation) et le mode (Fabrication Locale, Importation ou Voie Reliance).
3. SANAD génère automatiquement l'arborescence officielle ANPP : Module 1 (Administratif Algérie : 1.0 à 1.8), Module 2 (Résumés Qualité, Non-Clinique, Clinique), Module 3 (Qualité 3.2.S Substance Active cloisonné Secret Industriel & 3.2.P Produit Fini), Module 4 (Non-Clinique), Module 5 (Clinique / Bioéquivalence).
4. Pour chaque section : déposez le document depuis la GED ou via upload/scanner, passez le statut de « Brouillon » → « Soumis à Vérification (Checker) » → « Approuvé & Scellé (PDT) ».
5. Suivez le taux de complétude en temps réel et générez l'archive officielle ZIP structurée ANPP via le bouton « 📦 Exporter ZIP CTD ».`,
	},
	{
		Key:            "guide:maker_checker_signature",
		SourceType:     "guide_sanad",
		Title:          "Circuit Maker-Checker (Double Vérification) & Signature Électronique 21 CFR Part 11",
		LegalReference: "Guide SANAD — Conformité 21 CFR Part 11 / EU GMP Annexe 11 / ALCOA+",
		SectionLabel:   "Workflow & Signature",
		Content: `SANAD PHARMA applique une séparation stricte des tâches (Segregation of Duties — SoD) :
- Maker (Rédacteur / Chargé Affaires Réglementaires) : crée, importe et soumet le document pour revue.
- Checker (Vérificateur QA / Pharmacien Assistant) : contrôle la conformité scientifique et réglementaire. Un utilisateur ne peut jamais s'auto-valider.
- Approbateur (Pharmacien Directeur Technique — PDT) : signe électroniquement depuis le « 🖋️ Parapheur PDT » avec double authentification (mot de passe + motif réglementaire obligatoire).
Chaque signature calcule un scellement cryptographique SHA-256 immuable, horodaté et enregistré dans l'Audit Trail chaîné avec géolocalisation.`,
	},
	{
		Key:            "guide:complements_anpp",
		SourceType:     "guide_sanad",
		Title:          "Gestion des Lettres de Compléments ANPP & Suivi des Délais (Stop-the-Clock)",
		LegalReference: "Guide SANAD — Compléments & Questions ANPP (LD-DEPP07 / Décret 20-325)",
		SectionLabel:   "Compléments ANPP",
		Content: `Lorsqu'une lettre de réserves / compléments (Deficiency Letter) est reçue de l'ANPP :
1. Ouvrez le dossier CTD concerné et accédez à l'onglet « 📩 Compléments ANPP ».
2. Cliquez sur « + Nouveau Complément », saisissez la date de réception officielle et la liste des questions (Module 1, 3, 4 ou 5).
3. SANAD calcule automatiquement la date limite réglementaire en jours ouvrés algériens (calendrier des jours fériés algériens inclus) et déclenche des alertes d'échéance.
4. Assignez chaque question à un responsable (AQ, CQ, Affaires Réglementaires, Fabricant API), joignez les justificatifs et générez la lettre de réponse structurée ANPP.`,
	},
	{
		Key:            "guide:dispositifs_medicaux",
		SourceType:     "guide_sanad",
		Title:          "Homologation des Dispositifs Médicaux (DM) — Importation, Fabrication Locale & SMQ ISO 13485:2016",
		LegalReference: "Guide SANAD — Dispositifs Médicaux (Décret 20-324 & Arrêté du 10/05/2021)",
		SectionLabel:   "Dispositifs Médicaux",
		Content: `Le module « 🩺 Dispositifs Médicaux » couvre l'ensemble du cycle d'homologation ANPP (importation et fabrication locale) :
- Classification réglementaire : Classe I, IIa, IIb, III et Dispositifs de Diagnostic In Vitro (DMDIV).
- Fabrication locale DM : checklist adaptée (CLV pays d'origine non applicable, marquage CE facultatif, pièces locales exigées : Agrément de fabrication MIPH, Dossier Industriel/DMR, validation des 3 lots pilotes/industriels, structure de prix PCSU en DZD), rattachement du site de fabrication algérien et du certificat ISO 13485 local, grille de recevabilité 13 points avec statut Non Applicable.
- Importation DM : certificat CE, organisme notifié, CLV/FSC pays d'origine, contrat de distribution et prix CIF.
- Régularisation des DM (dont parcours transitoire ACP Note 66-2026) et modifications post-homologation.
- SMQ ISO 13485 intégré : Dossier Dispositif Médical (MDF / Clause 4.2.3), Matériovigilance avec notifications d'incidents, Réclamations Clients et Non-Conformités / CAPA avec Vérification d'Efficacité (VOE).`,
	},
	{
		Key:            "guide:note_41_2026_classification",
		SourceType:     "guide_sanad",
		Title:          "Demande de Classification des Produits (Note ANPP n° 41-2026 du 10/05/2026)",
		LegalReference: "Note N° 41/MIP/ANPP/DG/NOTE/26 (10 mai 2026) — Demandes de classification des produits",
		SectionLabel:   "Classification Produits (Note 41-2026)",
		Content: `La Note ANPP n° 41-2026 encadre la constitution obligatoire de tout dossier de demande de classification d'un produit (pour statuer sur son statut légal : DM, Produit Pharmaceutique ou Autres) auprès de l'ANPP :
1. Courrier officiel de demande de classification : motif, cadre de la demande, liste nominative des produits concernés et coordonnées fonctionnelles (téléphone, e-mail).
2. Fiche technique identifiée et détaillée (6 rubriques) : informations générales (nom commercial, forme, présentation, fabricant, statut revendiqué, pays d'origine), composition qualitative et quantitative complète, population cible, cadre d'utilisation, mode d'action/d'emploi détaillé et finalité du produit.
3. Documents supports : étiquetage, notice / IFU (Instructions for Use), brochures.
4. Statut réglementaire dans le pays d'origine (cas d'un produit importé) : déclaration de conformité, certificat CE, statut FDA ou autres autorités, AMM.
5. Renseignements sur le produit pris comme référence (cas d'une production locale, le cas échéant).
6. Copie du Registre de Commerce (RC) du demandeur et de l'Agrément MIPH (pour les établissements pharmaceutiques).
Dans SANAD PHARMA : créez un dossier avec la procédure « CLASSIF_PRODUIT » depuis le Cockpit Dossiers ; la checklist conditionnelle (importation vs production locale, établissement pharmaceutique vs opérateur économique) est générée automatiquement.`,
	},
	{
		Key:            "guide:pharmacovigilance_bppv",
		SourceType:     "sla",
		Title:          "Pharmacovigilance (BPPV v2.0 — Arrêté 2024) : Délais Réglementaires CNPM / ANPP",
		LegalReference: "Guide SANAD — Pharmacovigilance BPPV v2.0 (CNPM / ANPP Algérie)",
		SectionLabel:   "Pharmacovigilance & Délais",
		Content: `Délais impératifs de déclaration des Effets Indésirables (ICSR / EIM) selon les Bonnes Pratiques de Pharmacovigilance (BPPV v2.0) en Algérie :
- Effet Indésirable Grave (EIG) / Décès / Mise en jeu du pronostic vital : déclaration au CNPM sous 15 jours calendaires maximum à compter de la date de connaissance (J0), avec alerte immédiate 24h-48h pour les cas mortels ou mettant en jeu le pronostic vital.
- Effet Indésirable Non Grave (EING) : déclaration sous 90 jours calendaires.
- PSUR / PBRER (Rapport Périodique Actualisé de Sécurité) : calendrier périodique (6 mois les 2 premières années, puis annuel jusqu'à 5 ans, puis tous les 3 ou 5 ans selon la DE).
- PSMF (Dossier Permanent du Système de Pharmacovigilance) : maintenu à jour en continu par le QPPV / RPV et mis à disposition sous 7 jours en cas d'inspection.
- Dans SANAD : ouvrez « 🛡️ Pharmacovigilance » pour saisir un ICSR, évaluer l'imputabilité (méthode française / OMS), exporter en format ICH E2B(R3) XML et suivre le PSMF, les PSUR, les Signaux et les PGR/RMP.`,
	},
	{
		Key:            "guide:redevances_anpp",
		SourceType:     "fee_schedule",
		Title:          "Barème des Redevances ANPP, Bordereaux de Versement (BV) & Pré-soumission",
		LegalReference: "Guide SANAD — Redevances ANPP (Décret exécutif n° 20-325 & Arrêté Interministériel Finances/MIPH)",
		SectionLabel:   "Redevances & Finances",
		Content: `Dans le module « 💰 Redevances & Bordereaux » :
1. SANAD intègre le barème officiel des redevances ANPP (enregistrement médicament fabriqué localement, médicament importé, générique, renouvellement, variation majeure Type II, variation mineure Type IA/IB, homologation DM, libération de lot).
2. Générez le bordereau de calcul, suivez la preuve de virement bancaire / Trésor Public et l'attestation de change (pour les dossiers importés en devises).
3. Le module consolidé permet d'exporter le récapitulatif financier par dossier et par établissement.
4. Consultez également le PDF officiel « Barème des Redevances de Dépôt, d'Expertise et d'Homologation ANPP » directement dans la Base Juridique.`,
	},
	{
		Key:            "guide:scanner_ocr_ged",
		SourceType:     "guide_sanad",
		Title:          "Numérisation de Documents, Capture Mobile/Webcam & OCR (Français / Arabe)",
		LegalReference: "Guide SANAD — Jalon 3.6 Scanner Universel & OCR Tesseract",
		SectionLabel:   "Scanner & OCR",
		Content: `SANAD PHARMA permet de numériser vos pièces papier directement dans la GED ou un dossier CTD :
1. Cliquez sur le bouton « 📷 Scanner » depuis la GED ou une section CTD.
2. Trois sources disponibles : Caméra Smartphone/Webcam (avec redressement et recadrage), Import de fichier PDF/Image, ou Scanner USB local via le mini-agent SANAD.
3. Activez l'option OCR (Tesseract embarqué sur le serveur avec langues Français, Arabe et Anglais) pour rendre le PDF automatiquement recherchable en plein texte dans toute la GED.`,
	},
	{
		Key:            "guide:admin_lab_roles",
		SourceType:     "guide_sanad",
		Title:          "Administration Laboratoire (Admin Lab), Rôles RBAC & Délégations PDT",
		LegalReference: "Guide SANAD — Administration & Sécurité RBAC",
		SectionLabel:   "Admin Lab & Rôles",
		Content: `L'Administrateur Laboratoire (« ⚙️ Admin Lab ») gère :
- Les utilisateurs de son organisation et leurs rôles réglementaires : Pharmacien Directeur Technique (PDT), Pharmacien Assistant, Responsable Affaires Réglementaires (Maker), Vérificateur Assurance Qualité (Checker), QPPV/RPV, Consultant externe cloisonné, Détenteur API (Secret Industriel 3.2.S).
- Les délégations d'intérim du PDT (temporaires ou permanentes) tracées dans l'Audit Trail.
- Par mesure de séparation des tâches (SoD GxP), l'Admin Lab gère les comptes et permissions mais ne peut pas s'auto-attribuer le droit de signature PDT ni contourner le cloisonnement 3.2.S.`,
	},
	{
		Key:            "guide:variations_ld_depp07",
		SourceType:     "sla",
		Title:          "Modifications Post-Enregistrement (Variations Type IA, IB, II) — LD-DEPP07",
		LegalReference: "Guide SANAD — Ligne Directrice ANPP LD-DEPP07 (Variations Post-AMM)",
		SectionLabel:   "Variations Post-AMM",
		Content: `Les modifications apportées à une Décision d'Enregistrement (DE) sont classées selon la Ligne Directrice ANPP LD-DEPP07 :
- Variation Mineure Type IA (Do and Tell) : impact nul ou minimal sur la qualité/sécurité/efficacité ; notification immédiate (IA_IN) ou sous 12 mois.
- Variation Mineure Type IB (Tell, Wait and Do) : notification préalable avec délai d'évaluation ANPP (généralement 30 jours) avant mise en œuvre.
- Variation Majeure Type II : impact significatif sur la qualité, la sécurité ou l'efficacité (ex. changement majeur de procédé, nouvelle indication, modification majeure de spécifications) ; approbation préalable obligatoire de l'ANPP avant implémentation.
- Extension de gamme : nécessite un dossier spécifique (nouveau dosage, nouvelle forme pharmaceutique).
Dans SANAD, ouvrez « 🔄 Variations » sur le produit concerné pour sélectionner le code exact LD-DEPP07 et générer la checklist documentaire correspondante.`,
	},
	{
		Key:            "guide:liberation_lots_dce",
		SourceType:     "guide_sanad",
		Title:          "Libération de Lots Importés (DCE) & Contrôle Qualité ANPP",
		LegalReference: "Guide SANAD — Module Libération de Lots (DCE / Décret 20-325)",
		SectionLabel:   "Libération de Lots",
		Content: `Pour suivre la libération des lots importés auprès de l'ANPP :
1. Ouvrez « 📦 Libération Lots » dans la barre latérale.
2. Créez un dossier de lot en indiquant le produit enregistré (DE valide), le numéro de lot, la date de fabrication, la date de péremption, la quantité importée et le certificat d'analyse (CoA) du fabricant.
3. SANAD génère la checklist de complétude du dossier de contrôle qualité (échantillons, substances de référence, protocole d'analyse, facture, certificat de libération du pays d'origine) et suit la décision finale de libération.`,
	},
	{
		Key:            "guide:sanad_eqms_capa_bpf",
		SourceType:     "guide_sanad",
		Title:          "Sanad eQMS — Déviations, CAPA (+VOE), Change Control BPF (EI-CHG-01), Audits, Réclamations & Formations SOP",
		LegalReference: "Guide SANAD — Module Sanad eQMS (Décret exécutif n° 22-247 BPF · ISO 13485 · FDA 21 CFR Part 11)",
		SectionLabel:   "Sanad eQMS · Qualité BPF & Glossaire CAPA / VOE",
		Content: `Définitions officielles & fonctionnement du module « ✅ Sanad eQMS » (Décret exécutif n° 22-247 BPF & ISO 13485:2016) :

• Qu'est-ce qu'un CAPA ? CAPA signifie « Corrective and Preventive Action » (Action Corrective et Action Préventive).
  - Une Action Corrective (CA) vise à éliminer la cause racine d'une déviation, d'une non-conformité, d'un constat d'audit ou d'une réclamation déjà survenue afin d'empêcher toute récurrence.
  - Une Action Préventive (PA) vise à éliminer la cause d'un risque potentiel avant qu'un écart qualité ne survienne.
• Qu'est-ce que la VOE (Verification of Effectiveness / Vérification d'Efficacité) ? C'est l'étape bloquante obligatoire en fin de CAPA qui démontre objectivement (ex. sur 90 jours ou 3 lots consécutifs) que le problème ne s'est pas reproduit. Dans SANAD, la clôture d'une CAPA est techniquement bloquée (HTTP 422 VOE_REQUIRED) tant que la VOE n'est pas validée.
• Déviations & Analyse Causes Racines : déclaration par criticité (Mineure, Majeure, Critique), mise en quarantaine produit/lot, atelier structuré 5 Pourquoi (5 niveaux) ou Diagramme d'Ishikawa 6M (Matière, Méthode, Matériel, Milieu, Main-d'œuvre, Mesure), rattachement de preuves GED (02_04_CAPA_Deviations) et passerelles 1-clic vers CAPA ou Change Control.
• Change Control Interne BPF & Fiche EI-CHG-01 : maîtrise de tout changement planifié (SOP, équipement, procédé, méthode analytique, fournisseur API) avec évaluation de risque ICH Q9, revue multi-pôles (AQ, CQ, Production, Affaires Réglementaires) et passerelle 1-clic vers « 🔄 Sanad Variations » (LD-DEPP07/V01). Pour les variations Mmod/Mmaj, la clôture est conditionnée à l'approbation ANPP.
• Audits BPF / Fournisseurs, Réclamations & Tendances : constats d'audit ouvrant une CAPA en 1 clic, clôture d'audit avec conclusion globale, réclamations qualité avec synthèse & tendances par produit/DM (détection des récurrences) et escalade atomique vers Déviation, CAPA, Pharmacovigilance (création automatique d'un cas ICSR brouillon DZ-EQMS-*) ou Matériovigilance DM (MV-EQMS-*).
• Formations SOP & Signature 21 CFR Part 11 : toute SOP (02_) signée en vigueur en GED génère automatiquement les tâches de lecture nominatives attestées en SHA-256. La clôture définitive d'une Déviation, CAPA ou Change Control impose la ségrégation des tâches (SoD : le déclarant ne peut pas s'auto-clôturer) et la re-saisie obligatoire du mot de passe (21 CFR Part 11 §11.200). Chaque fiche est imprimable en PDF A4 dans une modale dédiée.`,
	},
	{
		Key:            "guide:salle_inspection_anpp",
		SourceType:     "guide_sanad",
		Title:          "Salle d'Inspection Virtuelle ANPP & Pack d'Inspection ZIP SHA-256 1-Clic",
		LegalReference: "Guide SANAD — Jalon 2.14 Inspection Readiness (ANPP / Loi n° 25-11 Données Personnelles)",
		SectionLabel:   "Salle d'Inspection Virtuelle",
		Content: `La « 🏛️ Salle d'Inspection Virtuelle » permet de préparer et conduire une inspection réglementaire ANPP ou un audit BPF en toute sérénité :
1. Ouvrez « 🏛️ Salle d'Inspection » depuis la barre supérieure et créez une session dédiée (durée limitée, ex. 48 heures, révocable à tout moment par le PDT).
2. Définissez le périmètre exact visible par l'inspecteur : Dossiers CTD / DE, Coffre-Fort GED, Pharmacovigilance (BPPV), Dispositifs Médicaux / ISO 13485, Libération de Lots (DCE), et Sanad eQMS (Déviations, CAPA, Change Control, Audits, Réclamations, Formations SOP).
3. Garde-fous automatiques :
   - Accès strictement en lecture seule pour le compte auditeur/inspecteur (aucune modification possible).
   - Masquage automatique des données commerciales confidentielles (prix, factures, marges).
   - Anonymisation automatique des noms de patients dans les réclamations et dossiers vigilance (mention « [ANONYMISÉ — LOI 25-11] »).
4. Export 1-Clic : générez à tout moment le **Pack d'Inspection ZIP scellé en SHA-256**, incluant le manifeste cryptographique, les synthèses réglementaires et le registre Qualité (08_SANAD_EQMS_QUALITE.json).`,
	},
	{
		Key:            "guide:extranet_asmf_qta",
		SourceType:     "guide_sanad",
		Title:          "Extranet Fournisseur API (Boîte Noire ASMF 3.2.S) & Contrats Qualité QTA",
		LegalReference: "Guide SANAD — Jalon 2.5 Secret Industriel 3.2.S / ASMF & QTA",
		SectionLabel:   "Extranet API · ASMF & QTA",
		Content: `Le module « 🔐 Extranet / ASMF / QTA » sécurise les échanges avec les fabricants étrangers de substances actives (API) et les consultants externes :
• Qu'est-ce qu'un ASMF (Active Substance Master File) ? C'est le dossier technique de la substance active (Module 3.2.S du CTD), divisé en deux parties :
  - Partie Ouverte (Applicant's Part) : accessible au laboratoire demandeur d'AMM.
  - Partie Fermée / Confidentielle (Restricted Part) : contient le savoir-faire confidentiel du fabricant API (procédé de synthèse détaillé, impuretés critiques) et ne doit être consultée que par l'autorité réglementaire (ANPP).
• Coffre Boîte Noire ASMF 3.2.S : le fournisseur API (rôle partenaire_fournisseur_api) dépose sa Partie Fermée directement dans SANAD. Le fichier est chiffré en AES-256-GCM avec empreinte SHA-256 : le laboratoire et le PDT reçoivent uniquement le **Certificat d'Intégrité SHA-256** (toute tentative de téléchargement brut est bloquée en HTTP 403 et tracée), tandis que l'évaluateur ANPP peut télécharger le fichier authentique.
• Tableau de bord QTA (Quality Technical Agreement) : suivi des contrats qualité avec les fabricants/sous-traitants et alertes automatiques J-90 avant expiration.`,
	},
	{
		Key:            "guide:ged_vault_fts_chiffrement",
		SourceType:     "guide_sanad",
		Title:          "Coffre-Fort GED Pharmaceutique, Chiffrement AES-256-GCM & Recherche Plein Texte (FTS)",
		LegalReference: "Guide SANAD — Jalons 1.4, 2.8 & 2.12 (GED ALCOA+ / AES-256-GCM / FTS FR-AR)",
		SectionLabel:   "Coffre-Fort GED & Sécurité",
		Content: `Le « 🗄️ Coffre-Fort GED » (Sanad Vault) centralise tous les documents qualité et réglementaires selon les principes ALCOA+ :
• Plan de classement BPF normalisé : 01_Gouvernance_Agrements, 02_Systeme_Qualite_SOP (avec 02_04_CAPA_Deviations), 03_Dossiers_CTD_AMM, 04_Fabrication_CQ_Lots, 05_Vigilance_BPPV_MV, 06_Dispositifs_Medicaux, 07_Fournisseurs_QTA_ASMF, 08_Inspections_Audits.
• Versioning immuable & Intégrité : chaque version reçoit une empreinte SHA-256 unique, un cycle de vie contrôlé (Brouillon → En revue → En vigueur → Obsolète) et ne peut jamais être écrasée silencieusement.
• Chiffrement au repos AES-256-GCM : architecture par enveloppe cryptographique (KEK/DEK dédiée par tenant, partage de secret Shamir 2/3 pour les environnements critiques) garantissant la confidentialité des binaires sur disque.
• Recherche Plein Texte Bilingue (FTS) : SANAD indexe automatiquement le contenu texte des fichiers PDF, DOCX et XLSX (y compris les documents numérisés via OCR Tesseract) en Français et en Arabe avec surlignage instantané des résultats.`,
	},
	{
		Key:            "guide:materiovigilance_sla",
		SourceType:     "sla",
		Title:          "Matériovigilance Dispositifs Médicaux (Décret 20-324) : Délais Réglementaires 48h / 10j / 30j",
		LegalReference: "Guide SANAD — Jalon 2.6bis Matériovigilance DM (Décret exécutif n° 20-324 & ISO 13485)",
		SectionLabel:   "Matériovigilance & Délais DM",
		Content: `Délais impératifs de déclaration des incidents de Matériovigilance (Dispositifs Médicaux) auprès de l'ANPP :
- Menace grave pour la santé publique (risque imminent de décès, blessure grave ou maladie touchant plusieurs patients) : notification immédiate sous **48 heures** (2 jours calendaires) maximum.
- Décès ou dégradation grave de l'état de santé d'un patient ou utilisateur : déclaration sous **10 jours calendaires** maximum à compter de la prise de connaissance.
- Autre incident ou quasi-incident susceptible d'entraîner un risque en cas de récurrence : déclaration sous **30 jours calendaires** maximum.
- Mesures Correctives de Sécurité sur le Terrain (FSCA — Field Safety Corrective Action) et Avis de Sécurité (FSN — Field Safety Notice) : notification préalable à l'ANPP et diffusion traçable aux établissements de santé.
- Dans SANAD : ouvrez « 🩺 Dispositifs Médicaux » → « 🚨 Matériovigilance » (ou escaladez directement une réclamation DM depuis « ✅ Sanad eQMS » pour créer automatiquement un incident brouillon MV-EQMS-*).`,
	},
	{
		Key:            "guide:reliance_rappels_lots",
		SourceType:     "guide_sanad",
		Title:          "Voie Reliance (Reconnaissance Réglementaire), Rappels de Lots & Suivi des DE",
		LegalReference: "Guide SANAD — Reliance ANPP, Rappels de Lots (Classes I/II/III) & Inspections BPF",
		SectionLabel:   "Reliance & Rappels de Lots",
		Content: `SANAD PHARMA couvre les procédures accélérées et la gestion de crise post-AMM :
• Voie Reliance (Confiance Réglementaire) : procédure d'évaluation abrégée ou allégée basée sur les rapports d'évaluation complets d'une autorité réglementaire stricte de référence (OMS préqualification, EMA, FDA, Swissmedic, etc.) conformément à la Ligne Directrice ANPP Reliance. Dans SANAD, sélectionnez le mode « Voie Reliance » lors de la création d'un dossier CTD pour adapter la checklist et suivre les pièces de reconnaissance.
• Rappels de Lots (Lot Recalls) : gestion structurée des retraits du marché selon leur criticité :
  - Classe I : défaut potentiellement mortel ou risque grave pour la santé (alerte urgente immédiate ANPP / distributeurs / pharmacies).
  - Classe II : défaut pouvant causer une maladie ou un traitement inapproprié sans menace vitale immédiate.
  - Classe III : défaut mineur sans risque majeur pour la santé (ex. étiquetage mineur).
  SANAD suit la réconciliation des quantités distribuées vs récupérées, le rapport de clôture de rappel et les CAPA associées.
• Statuts de Décision d'Enregistrement (DE) : suivi de la validité quinquennale, alertes de renouvellement (J-180 / J-90), suspensions ou retraits.`,
	},
	{
		Key:            "guide:audit_trail_backup_sanad",
		SourceType:     "guide_sanad",
		Title:          "Audit Trail Chaîné SHA-256, Géolocalisation & Sauvegarde Souveraine (.sanad)",
		LegalReference: "Guide SANAD — Jalons 1.2 & 1.8 (21 CFR Part 11 / EU GMP Annexe 11 / Réversibilité)",
		SectionLabel:   "Audit Trail & Réversibilité",
		Content: `Traçabilité cryptographique et souveraineté totale des données dans SANAD PHARMA :
• Audit Trail Chaîné SHA-256 : chaque action critique (connexion, création, modification, approbation, signature PDT, clôture eQMS, accès refusé) enregistre l'utilisateur, son rôle, l'horodatage UTC+1, l'adresse IP, la géolocalisation précise (commune / daïra), les valeurs avant/après et un hash SHA-256 chaîné au hash de l'événement précédent. Toute altération manuelle en base brise la chaîne et est détectée immédiatement.
• Consultation Temps Réel : ouvrez l'icône bouclier « 🛡️ Audit Trail » pour suivre le flux en direct (rafraîchissement 3 secondes avec boutons Pause/Reprendre) et inspecter le détail ALCOA+ de chaque ligne.
• Sauvegarde & Réversibilité (.sanad) : l'administrateur peut exporter à tout moment une archive complète chiffrée au format .sanad contenant l'intégralité des tables métier (CTD, GED, DM, PV, Corporate, Variations, **Sanad eQMS**, Audit Trail) et les binaires du coffre-fort, restaurable sur un autre serveur sans dépendance éditeur.`,
	},
	{
		Key:            "guide:rdv_soumission_smart_planning",
		SourceType:     "guide_sanad",
		Title:          "Rendez-vous ANPP, Soumission E-Services, Smart Planning & Veille Réglementaire",
		LegalReference: "Guide SANAD — Jalon 1.7 (E-Services ANPP, Jours Ouvrés Algériens & Base Juridique)",
		SectionLabel:   "RDV ANPP · Planning & Veille",
		Content: `Outils de pilotage opérationnel des dépôts ANPP :
• Assistant de Soumission E-Services : vérifie la complétude des pièces obligatoires avant le dépôt sur le portail ANPP, suit le numéro de récépissé et l'état d'avancement de l'instruction.
• Rendez-vous ANPP : planification et suivi des rendez-vous de dépôt physique, de retrait de décisions ou d'auditions techniques.
• Smart Planning (Jours Ouvrés Algériens) : moteur de calcul automatique des échéances réglementaires tenant compte du week-end algérien (vendredi-samedi) et du calendrier officiel des jours fériés algériens (y compris les 3 jours de l'Aïd).
• Veille Réglementaire Officielle : bibliothèque intégrée de 89 textes officiels algériens (Lois, Décrets exécutifs, Arrêtés MIPH/Santé, Lignes Directrices et Notes ANPP, JORADP) consultables en PDF directement dans l'application et indexés par Sanad Assistant.`,
	},
	{
		Key:            "guide:packages_reglementaires_pkg",
		SourceType:     "guide_sanad",
		Title:          "Mises à Jour Réglementaires Hors-Ligne (.pkg Signés Ed25519)",
		LegalReference: "Guide SANAD — Jalon 2.10 Déploiement Hors-Ligne On-Premise",
		SectionLabel:   "Mises à Jour .pkg Hors-Ligne",
		Content: `Pour les laboratoires déployés en mode On-Premise sans accès Internet permanent :
1. L'éditeur fournit un fichier de mise à jour réglementaire au format .pkg (nouveaux barèmes de redevances ANPP, nouvelles grilles de variations LD-DEPP07, nouveaux arrêtés JORADP ou modèles de checklists).
2. Dans la console d'administration système, importez le fichier .pkg : SANAD vérifie automatiquement la **signature cryptographique Ed25519** (rejet immédiat en cas de fichier altéré ou non officiel).
3. Consultez l'aperçu comparatif (**Vue Diff**) des ajouts/modifications avant de cliquer sur « Appliquer à chaud » (aucun redémarrage du serveur requis, traçabilité complète dans l'Audit Trail).`,
	},
	{
		Key:            "guide:glossaire_gxp_anpp",
		SourceType:     "guide_sanad",
		Title:          "Glossaire Officiel des Sigles Réglementaires & GxP (ANPP, ALCOA+, 21 CFR Part 11, SoD, CTD, PSMF, ICH Q9)",
		LegalReference: "Guide SANAD — Glossaire Pharmaceutique & Qualité BPF Algérie",
		SectionLabel:   "Glossaire Réglementaire & GxP",
		Content: `Définitions synthétiques des principaux sigles utilisés dans SANAD PHARMA et la réglementation pharmaceutique algérienne :
• ANPP : Agence Nationale des Produits Pharmaceutiques (autorité réglementaire algérienne).
• MIPH : Ministère de l'Industrie Pharmaceutique.
• CNPM : Centre National de Pharmacovigilance et de Matériovigilance.
• PDT / DT : Pharmacien Directeur Technique (responsable légal et signataire réglementaire de l'établissement).
• ALCOA+ : principes d'intégrité des données GxP — Attributable (Attribuable), Legible (Lisible), Contemporaneous (Contemporain), Original, Accurate (Exact), + Complet, Cohérent, Durable et Disponible.
• 21 CFR Part 11 & EU GMP Annexe 11 : référentiels internationaux encadrant les systèmes informatisés pharmaceutiques, les signatures électroniques (double authentification §11.200) et l'Audit Trail immuable.
• SoD (Segregation of Duties) : séparation stricte des tâches empêchant un utilisateur de s'auto-valider ou de clôturer sa propre déviation/CAPA.
• DE : Décision d'Enregistrement (équivalent algérien de l'AMM — Autorisation de Mise sur le Marché), valable 5 ans.
• CTD : Common Technical Document (format international en 5 modules pour le dossier d'enregistrement des médicaments).
• DCE : Direction du Contrôle et de l'Expertise (ANPP — libération des lots et contrôle analytique).
• BPPV : Bonnes Pratiques de Pharmacovigilance (Arrêté BPPV v2.0).
• QPPV / RPV : Personne Qualifiée Responsable de la Pharmacovigilance.
• ICSR : Individual Case Safety Report (fiche individuelle de déclaration d'effet indésirable, exportable en XML ICH E2B(R3)).
• PSMF : Pharmacovigilance System Master File (Dossier Permanent du Système de Pharmacovigilance).
• PSUR / PBRER : Rapport Périodique Actualisé de Sécurité (évaluation continue du rapport bénéfice/risque).
• PGR / RMP : Plan de Gestion des Risques.
• MDF / DHF : Medical Device File / Design History File (dossier technique d'un Dispositif Médical selon ISO 13485 Clause 4.2.3).
• ICH Q9 : ligne directrice internationale sur la Gestion du Risque Qualité (Quality Risk Management).
• GAMP 5 : guide ISPE de bonnes pratiques pour la validation des systèmes informatisés (CSV — Computer System Validation, qualifications IQ / OQ / PQ).
• BPF / BPDG : Bonnes Pratiques de Fabrication (Décret exécutif n° 22-247) / Bonnes Pratiques de Distribution en Gros.`,
	},
	{
		Key:            "guide:copilote_ia_redaction",
		SourceType:     "guide_sanad",
		Title:          "Copilote IA Réglementaire (Option Commerciale Jalon 3.1) : Rédaction CTD/DM, SOP BPF, Audit Cohérence & Traduction FR↔AR",
		LegalReference: "Guide SANAD — Jalon 3.1 Copilote IA (Option ai_assistant_enabled · Loi 18-07 · Human-in-the-Loop)",
		SectionLabel:   "Copilote IA Réglementaire",
		Content: `Le module optionnel « ✨ Copilote IA Réglementaire » (activable par abonnement via ai_assistant_enabled) assiste les pharmaciens dans 4 tâches clés tout en respectant strictement la conformité ALCOA+ et la Loi 18-07 :
1. Rédaction CTD / DM (Draft v0.1 - Suggestion IA) : génère un premier projet ou reformule une rubrique CTD (2.3 QOS, 3.2.P.2, 3.2.P.3, 3.2.P.5, 3.2.P.8, 1.P.1 RCP, 1.P.2 Notice) ou DM à partir des données produit réelles de SANAD.
2. Générateur de SOP BPF (7 sections) : crée des procédures normées BPF/GAMP 5 (Déviations/CAPA, Libération de lots, Stabilité, Qualification QI/QO/QP, Contrôle Qualité, Rappel 24h) enregistrables en 1 clic dans le Coffre-Fort GED uniquement au statut BROUILLON v0.1 (zéro auto-approbation).
3. Audit de Cohérence Multi-Rubriques : calcule un score de préparation réglementaire (0–100) en détectant les pièces CTD manquantes ou non scellées, les certificats BPF/GMP expirés et les écarts de parité FR↔AR.
4. Traduction Médicale & Glossaire Officiel FR/AR/EN : référentiel terminologique ANPP/Pharmacopée pour aligner Notice (1.P.2) et RCP (1.P.1).
• Souveraineté & Traçabilité : mode Souverain Strict activé par défaut (local / Ollama On-Premise), interdiction d'envoyer les sections 3.2.S vers un Cloud externe, bandeau obligatoire « Draft v0.1 - Suggestion IA » et empreinte SHA-256 (prompt_hash) consignée dans l'Audit Trail.`,
	},
}

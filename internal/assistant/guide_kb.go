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
		Title:          "Homologation des Dispositifs Médicaux (DM) & SMQ ISO 13485:2016",
		LegalReference: "Guide SANAD — Dispositifs Médicaux (Décret 20-324 & Arrêtés Homologation DM)",
		SectionLabel:   "Dispositifs Médicaux",
		Content: `Le module « 🩺 Dispositifs Médicaux » couvre l'ensemble du cycle d'homologation ANPP :
- Classification réglementaire : Classe I, IIa, IIb, III et Dispositifs de Diagnostic In Vitro (DIV).
- Constitution du dossier technique (Déclaration de conformité, certificat CE / ISO 13485, analyse de risques ISO 14971, notice FR/AR, étiquetage).
- Régularisation des DM et modifications post-homologation.
- SMQ ISO 13485 intégré : Dossier Dispositif Médical (MDF / Clause 4.2.3), Matériovigilance avec notifications d'incidents, Réclamations Clients et Non-Conformités / CAPA avec Vérification d'Efficacité (VOE).`,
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
}

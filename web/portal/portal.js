(() => {
    'use strict';

    const ROUTES = ['accueil', 'plateforme', 'conformite', 'offres', 'demo', 'contact'];

    const I18N = {
        fr: {
            'nav.home': 'Accueil',
            'nav.platform': 'Plateforme',
            'nav.compliance': 'Conformité',
            'nav.offers': 'Offres',
            'nav.demo': 'Démo / Onboarding',
            'nav.contact': 'Contact',
            'nav.login': 'Connexion',
            'nav.theme': 'Mode jour / nuit',
            'home.badge': 'ANPP • MIPH • eQMS BPF • 21 CFR Part 11 • Loi 18-07',
            'home.title': "Une suite réglementaire & qualité souveraine, du dossier CTD au Copilote IA.",
            'home.subtitle': "Pilotez l'enregistrement CTD des médicaments, l'homologation des dispositifs médicaux, les agréments MIPH Tabadol, SANAD eQMS (Décret 22-247), la Pharmacovigilance BPPV v2, la Salle d'Inspection et le Copilote IA hors-ligne (Loi 18-07).",
            'home.ctaLogin': 'Accéder à SANAD Pharma',
            'home.ctaRegister': 'Demander un enregistrement',
            'home.ctaPlatform': 'Découvrir la plateforme',
            'home.kpi1': 'Textes officiels ANPP & JORADP embarqués hors-ligne',
            'home.kpi2': 'Catégories de modifications LD-DEPP07/V01 gérées',
            'home.kpi3': 'Modèles de documents officiels prêts pour les autorités',
            'home.rolesTitle': 'Conçu pour chaque métier de votre laboratoire',
            'home.rolesSub': 'Chacun travaille dans son périmètre : rédaction, vérification qualité et signature finale sont strictement séparées.',
            'home.role1Title': 'Pharmacien Directeur Technique',
            'home.role1Desc': 'Espace centralisé de signature électronique sécurisée, libération des lots et contrôle de cohérence des notices français/arabe.',
            'home.role2Title': 'Affaires Réglementaires',
            'home.role2Desc': 'Montage pas-à-pas des dossiers, rétroplanning tenant compte des jours fériés, suivi des compléments et préparation des dépôts.',
            'home.role3Title': 'Assurance & Contrôle Qualité',
            'home.role3Desc': 'Relecture indépendante des pièces, coffre-fort documentaire structuré, suivi des écarts, actions correctives et audits.',
            'home.role4Title': 'Direction Générale & Informatique',
            'home.role4Desc': 'Installation locale sans internet ou Cloud souverain multi-sites, récupération complète des données à tout moment et traçabilité totale.',
            'home.photoBadge': 'Traçabilité & Signature Électronique',
            'home.galleryBadge': 'En Pratique',
            'home.galleryTitle': 'Un environnement pensé pour vos équipes',
            'home.gallerySub': "De la paillasse de contrôle qualité jusqu'au visa final du Pharmacien Directeur Technique et à l'hébergement sécurisé.",
            'home.gal1t': 'Contrôle Qualité & Lots',
            'home.gal1d': 'Suivi des analyses, des stabilités et libération documentée des lots fabriqués ou importés.',
            'home.gal2t': 'Direction Technique & Réglementaire',
            'home.gal2d': 'Revue collaborative des dossiers, vérification bilingue et signature électronique sécurisée.',
            'home.gal3t': 'Souveraineté & Sécurité',
            'home.gal3d': 'Déploiement sur votre réseau interne ou en Cloud souverain avec coffre-fort chiffré.',
            'plat.badge': 'Architecture Unifiée',
            'plat.title': 'Les principes partagés',
            'plat.intro': "Activez uniquement les modules dont vous avez besoin aujourd'hui. Tous reposent sur le même socle de fiabilité et de sécurité.",
            'plat.p1Title': 'Tout est tracé',
            'plat.p1Desc': 'Chaque consultation, téléchargement, refus ou signature est enregistré avec la date, l’heure et l’auteur.',
            'plat.p2Title': "Rien ne s'efface",
            'plat.p2Desc': 'Historique inviolable, suivi des versions avec motif obligatoire et conservation sécurisée des anciennes pièces.',
            'plat.p3Title': 'Chaque signature engage',
            'plat.p3Desc': 'Confirmation par double authentification et engagement formel du Pharmacien Directeur Technique.',
            'plat.p4Title': 'Une interface commune',
            'plat.p4Desc': 'Un espace de travail structuré en 3 volets, en mode clair comme en mode sombre.',
            'plat.ringTitle': 'Ce qui circule entre les modules',
            'plat.ringDesc': "Aucune ressaisie entre l'agrément de votre établissement, le montage de vos dossiers produits, les modifications et la libération des lots.",
            'plat.flow1': "Agréments ➔ Dossiers produits : Vos autorisations d'établissement et décisions du Directeur Technique sont reprises sans ressaisie.",
            'plat.flow2': "Documents ➔ Dossiers d'enregistrement : Certificats de bonnes pratiques, analyses et notices bilingues sont reliés automatiquement.",
            'plat.flow3': "Qualité ➔ Modifications : Tout changement usine qualifié génère le dossier de modification réglementaire adapté.",
            'plat.flow4': "Signature ➔ Dépôt officiel : Une fois visé par le Pharmacien Directeur Technique, le dossier prêt au dépôt est généré en un clic.",
            'plat.depTitle': 'Sur vos serveurs ou en Cloud souverain',
            'plat.depSub': 'Un logiciel autonome sans dépendance externe, conçu pour fonctionner en réseau interne isolé comme en Cloud multi-sites.',
            'plat.dep1Title': 'Installation sur site (hors-ligne)',
            'plat.dep1Desc': 'Fonctionnement 100 % autonome dans votre laboratoire. Vos données et clés de sécurité restent exclusivement chez vous.',
            'plat.dep2Title': 'Cloud Souverain multi-sites',
            'plat.dep2Desc': 'Cloisonnement strict entre établissements, supervision Groupe multi-usines et export complet de réversibilité à tout moment.',
            'plat.suiteTitle': 'Chaque module, en détail',
            'plat.suiteSub': 'Une suite modulaire complète couvrant tout le cycle réglementaire et qualité.',
            'plat.pvBadge': 'Nouveauté • Vigilances CNPM & ANPP',
            'plat.pvTitle': 'Pharmacovigilance BPPV v2 & Matériovigilance DM',
            'plat.pvDesc': 'Déclarations ICSR / E2B(R3) avec délais légaux 15j/90j, suivi PSUR, détection de signaux, plans de gestion des risques (RMP), cockpit QPPV et Matériovigilance 48h/10j/30j avec Mise en Demeure de Fabricant (MDF).',
            'plat.inspBadge': 'Nouveauté • Inspections & Fournisseurs',
            'plat.inspTitle': "Salle d'Inspection Virtuelle & Extranet ASMF / QTA",
            'plat.inspDesc': "Ouvrez un accès inspecteur ANPP/MIPH temporaire, horodaté et strictement cloisonné (CTD + eQMS). Gérez vos dépôts fournisseurs ASMF en partie restreinte et vos Accords Qualité (QTA) sans exposer votre secret industriel.",
            'plat.watchBadge': 'Nouveauté • Veille & Assistant RAG',
            'plat.watchTitle': '65 Textes Officiels Hors-Ligne, Sanad Assistant & Paquets .pkg',
            'plat.watchDesc': '19 Guidelines ANPP, 33 textes JORADP et 13 Notes circulaires ANPP 2026 embarqués hors-ligne, interrogés par Sanad Assistant (zéro hallucination, sources PDF cliquables) et mis à jour via paquets signés Ed25519 (.pkg).',
            'plat.ftsBadge': 'Sécurité • 21 CFR Part 11 & Recherche FTS',
            'plat.ftsTitle': 'Recherche FR/AR, Clé Fragmentée Vérifiable & Chaîne SHA-256',
            'plat.ftsDesc': "Recherche plein texte bilingue (PDF, DOCX, XLSX), ré-authentification obligatoire sur 18 actes opposables, vérification cryptographique de l'Audit Trail (/verify-chain), chiffrement AES-256-GCM + Clé Fragmentée Vérifiable 2-sur-3 et ergonomie Mobile-First.",
            'mod.m1t': 'Référentiel Central',
            'mod.m1d': 'Annuaire unique de vos établissements, sites de fabrication, laboratoires de contrôle et catalogue de produits.',
            'mod.m2t': 'Agréments & Entreprise',
            'mod.m2d': 'Gestion des dossiers d’agrément ministériel (fabrication, importation, distribution, exploitation, exportation) et formulaires intelligents.',
            'mod.m3t': 'Dossiers Produits',
            'mod.m3d': 'Listes de contrôle automatiques pour les médicaments et dispositifs médicaux, alertes de complétude et calendrier intelligent.',
            'mod.m4t': 'Modifications Post-AMM',
            'mod.m4d': 'Qualification guidée des changements après autorisation, détection automatique de l’impact et dossier comparatif avant/après.',
            'mod.m5t': 'Coffre-Fort Documentaire & Recherche',
            'mod.m5d': 'Classement pharmaceutique en 5 branches, contrôle des versions, verrouillage d’édition et libération des lots. Moteur de recherche plein texte bilingue français/arabe (PDF, DOCX, XLSX) avec surlignage des extraits.',
            'mod.m6t': 'Portail de Soumission',
            'mod.m6d': 'Calcul des redevances réglementaires, génération des bordereaux de paiement et préparation des dépôts électroniques et rendez-vous.',
            'mod.m7t': 'SANAD eQMS BPF & ISO 13485',
            'mod.m7d': 'Décret 22-247 & ISO 13485:2016 : Déviations (5 Pourquoi), CAPA & VOE bloquante, Change Control relié 1-clic aux Variations LD-DEPP07, Audits, Réclamations qualité (+ escalade PV), Habilitations SOP et MDF DM.',
            'mod.m8t': 'Copilote IA Réglementaire (Option)',
            'mod.m8d': 'Souveraineté Loi 18-07 (100 % hors-ligne Ollama ou Hybride avec consentement PDT) : rédaction Draft v0.1 CTD/DM, générateur SOP BPF 7 sections Human-in-the-Loop, audit de cohérence et glossaire FR/AR/EN.',
            'conf.badge': 'Référentiels & Cadre Légal',
            'conf.title': 'La conformité, texte par texte',
            'conf.sub': 'Chaque contrôle bloquant et chaque document généré par SANAD Pharma s’appuie sur la réglementation algérienne et les standards internationaux.',
            'conf.c1t': 'Enregistrement des médicaments',
            'conf.c1d': 'Conforme au Décret exécutif n° 20-325 et au Guide de soumission de l’Agence Nationale des Produits Pharmaceutiques (ANPP).',
            'conf.c2t': 'Modifications après autorisation',
            'conf.c2d': 'Intègre la classification algérienne (mineure, modérée, majeure) sur 34 cas types et le regroupement des modifications.',
            'conf.c3t': 'Dispositifs médicaux',
            'conf.c3d': 'Conforme au Décret exécutif n° 20-324 et norme ISO 13485:2016 : dossier en 6 sections, grille de recevabilité en 13 points, Matériovigilance et suivi des régularisations.',
            'conf.c4t': 'Agréments d’établissements',
            'conf.c4d': 'Conforme au Décret exécutif n° 21-82 du Ministère de l’Industrie Pharmaceutique : suivi des échéances et préparation des dépôts.',
            'conf.c5t': '21 CFR Part 11, Loi 18-07 & Cryptographie',
            'conf.c5d': 'Ré-authentification obligatoire (mot de passe Argon2id + TOTP anti-rejeu) sur 18 actes opposables, Audit Trail SHA-256 vérifiable par API, chiffrement AES-256-GCM + Clé Fragmentée Vérifiable 2-sur-3 et souveraineté IA Loi 18-07.',
            'conf.c6t': 'BPF Décret 22-247, BPPV v2 & GAMP 5',
            'conf.c6d': "eQMS BPF complet, Pharmacovigilance BPPV v2 (CNPM), Salle d'Inspection Virtuelle et protocole de qualification OQ/PQ (111 fiches) maintenu à jour pour vos audits.",
            'off.badge': 'Offres Modulaires',
            'off.title': 'Des formules adaptées à la taille de votre laboratoire',
            'off.sub': 'Démarrez avec le cœur réglementaire et ajoutez la gestion qualité ou la supervision multi-sites selon votre croissance.',
            'off.o1t': 'Socle Réglementaire',
            'off.o1tag': 'Enregistrement & Documents',
            'off.o1d': 'Dossiers médicaments et dispositifs médicaux, modifications, coffre-fort documentaire, signature électronique et préparation des dépôts.',
            'off.o2t': 'Suite Complète + eQMS & Vigilance',
            'off.o2tag': 'Réglementaire, Qualité BPF & PV',
            'off.o2d': "Tout le socle réglementaire + SANAD eQMS BPF (Déviations, CAPA VOE, Change Control ↔ Variations, Audits, Réclamations, SOP) + ISO 13485 + Pharmacovigilance BPPV v2 + Salle d'Inspection + Recherche FTS FR/AR.",
            'off.o3t': 'Groupe Multi-Sites',
            'off.o3tag': 'Holdings & Plusieurs Usines',
            'off.o3d': 'Pilotage centralisé pour les groupes exploitant plusieurs unités de production cloisonnées, avec export de sauvegarde complet.',
            'off.cta': "Choisir ce plan & s'enregistrer",
            'demo.badge': 'Démonstration & Onboarding',
            'demo.title': 'Planifier une démonstration ou préparer votre onboarding',
            'demo.sub': "Nos spécialistes vous présentent l'application en direct et préparent l'ouverture de votre espace de travail.",
            'demo.alreadyTitle': 'Déjà client ou partenaire autorisé ?',
            'demo.alreadyDesc': "Accédez directement à l'écran de connexion sécurisé de l'application.",
            'demo.submit': 'Envoyer la demande',
            'demo.notice': 'Sur devis — votre compte et vos options seront vérifiés puis activés par le Super-Admin SaaS.',
            'form.leadType': 'Objet de la demande *',
            'form.leadOnboarding': "Demander un enregistrement (activé par le Super-Admin SaaS)",
            'form.leadDemo': 'Planifier une démonstration',
            'form.plan': 'Forfait souhaité',
            'form.cycle': 'Cycle de facturation',
            'form.options': 'Options à la carte (personnalisables)',
            'contact.badge': 'Contact Direct',
            'contact.title': "Échanger avec l'équipe SANAD Pharma",
            'contact.sub': "Une question sur la validation, l'installation locale ou l'hébergement Cloud ? Écrivez-nous directement.",
            'contact.supportLabel': 'Accompagnement :',
            'contact.submit': 'Envoyer le message',
            'form.name': 'Nom et prénom *',
            'form.email': 'Email professionnel *',
            'form.org': 'Laboratoire / Entreprise',
            'form.role': 'Fonction',
            'form.phone': 'Téléphone',
            'form.mode': 'Mode souhaité',
            'form.msg': 'Vos besoins (enregistrement, agréments, qualité...)',
            'form.message': 'Message *',
            'footer.desc': "Plateforme souveraine pour l'enregistrement des médicaments, l'homologation des dispositifs médicaux, les agréments d'établissement et la gestion documentaire pharmaceutique.",
            'footer.col1': 'Plateforme',
            'footer.col2': 'Accès & Contact',
            'footer.disclaimer': "Un logiciel ne rend pas, à lui seul, une organisation conforme : la validation du système, vos procédures internes et votre infrastructure y concourent. SANAD Pharma fournit les mécanismes techniques et la documentation de qualification pour l'étayer.",
            'toast.sent': 'Votre demande a bien été enregistrée. Notre équipe vous contactera rapidement.',
            'toast.onboardingSent': 'Demande d’enregistrement envoyée ! Votre compte sera vérifié puis activé par le Super-Admin SaaS.',
            'toast.invalid': 'Veuillez renseigner votre nom et une adresse email valide.'
        },
        ar: {
            'nav.home': 'الرئيسية',
            'nav.platform': 'المنصة',
            'nav.compliance': 'المطابقة',
            'nav.offers': 'العروض',
            'nav.demo': 'عرض تجريبي / تسجيل',
            'nav.contact': 'اتصل بنا',
            'nav.login': 'تسجيل الدخول',
            'nav.theme': 'الوضع النهاري / الليلي',
            'home.badge': 'ANPP • MIPH • eQMS BPF • 21 CFR Part 11 • القانون 18-07',
            'home.title': 'منظومة تنظيمية وجودة سيادية شاملة، من ملف CTD إلى المساعد الذكي.',
            'home.subtitle': 'أديروا تسجيل الأدوية، اعتماد المستلزمات الطبية، تراخيص المؤسسات، نظام الجودة SANAD eQMS (المرسوم 22-247)، اليقظة الدوائية BPPV v2، قاعة التفتيش الافتراضية والمساعد الذكي دون إنترنت (القانون 18-07).',
            'home.ctaLogin': 'الدخول إلى SANAD Pharma',
            'home.ctaRegister': 'طلب تسجيل مخبر',
            'home.ctaPlatform': 'استكشف المنصة',
            'home.kpi1': 'نصاً رسمياً (ANPP وJORADP) مدمجاً دون إنترنت',
            'home.kpi2': 'فئة للتعديلات بعد التسجيل LD-DEPP07/V01',
            'home.kpi3': 'نموذج وثائق رسمية جاهزة للهيئات',
            'home.rolesTitle': 'مصممة لكل مسؤولية داخل مؤسستكم',
            'home.rolesSub': 'يعمل كل طرف في مجاله: التحرير، المراجعة الجودة، والتوقيع النهائي مفصولة تماماً.',
            'home.role1Title': 'الصيدلي المدير التقني',
            'home.role1Desc': 'فضاء مركزي للتوقيع الإلكتروني المؤمّن، تحرير الدفعات ومطابقة النشرات بالعربية والفرنسية.',
            'home.role2Title': 'الشؤون التنظيمية',
            'home.role2Desc': 'تجهيز الملفات خطوة بخطوة، التخطيط الذكي بأيام العمل والعطل الرسمية، ومتابعة التحفظات.',
            'home.role3Title': 'تأكيد ومراقبة الجودة',
            'home.role3Desc': 'مراجعة مستقلة للوثائق، خزينة منظمة، متابعة الانحرافات والإجراءات التصحيحية والتدقيق.',
            'home.role4Title': 'الإدارة العامة وتقنية المعلومات',
            'home.role4Desc': 'تثبيت محلي بدون إنترنت أو سحابة سيادية متعددة المواقع مع إمكانية استرجاع كامل البيانات.',
            'home.photoBadge': 'التتبع والتوقيع الإلكتروني',
            'home.galleryBadge': 'في الميدان',
            'home.galleryTitle': 'بيئة عمل مصممة لفرقكم',
            'home.gallerySub': 'من مخبر مراقبة الجودة إلى التأشيرة النهائية للصيدلي المدير التقني والاستضافة الآمنة.',
            'home.gal1t': 'مراقبة الجودة والدفعات',
            'home.gal1d': 'متابعة التحاليل ودراسات الثبات وتحرير الدفعات المصنعة أو المستوردة.',
            'home.gal2t': 'المديرية التقنية والشؤون التنظيمية',
            'home.gal2d': 'مراجعة تعاونية للملفات، مطابقة ثنائية اللغة وتوقيع إلكتروني مؤمّن.',
            'home.gal3t': 'السيادة والأمان',
            'home.gal3d': 'نشر داخل شبكتكم المحلية أو في سحابة سيادية مع خزينة وثائق مشفرة.',
            'plat.badge': 'بنية موحدة',
            'plat.title': 'المبادئ المشتركة',
            'plat.intro': 'فعّلوا الوحدات التي تحتاجونها اليوم فقط. جميعها تعمل على نفس قاعدة الأمان وسلامة البيانات.',
            'plat.p1Title': 'كل إجراء مسجل',
            'plat.p1Desc': 'كل اطلاع أو تحميل أو رفض أو توقيع يُحفظ بالتاريخ والساعة واسم المسؤول.',
            'plat.p2Title': 'لا شيء يُمحى',
            'plat.p2Desc': 'سجل غير قابل للتعديل، متابعة الإصدارات مع سبب التغيير وحفظ دائم للنسخ السابقة.',
            'plat.p3Title': 'كل توقيع مُلزم',
            'plat.p3Desc': 'تأكيد بالتحقق الثنائي والتزام رسمي من الصيدلي المدير التقني.',
            'plat.p4Title': 'واجهة موحدة',
            'plat.p4Desc': 'مساحة عمل منظمة بثلاثة أجزاء، متناسقة في الوضع النهاري والوضع الليلي.',
            'plat.ringTitle': 'ما يتدفق بين الوحدات',
            'plat.ringDesc': 'ترابط تلقائي بين تراخيص المؤسسة، ملفات المنتجات، التعديلات وتحرير الدفعات دون إعادة إدخال.',
            'plat.flow1': 'التراخيص ➔ ملفات المنتجات: تُسترجع تراخيص المؤسسة وقرارات المدير التقني تلقائياً.',
            'plat.flow2': 'الوثائق ➔ ملفات التسجيل: تُربط الشهادات والتحاليل والنشرات المترجمة آلياً.',
            'plat.flow3': 'الجودة ➔ التعديلات: كل تغيير تقني معتمد يولّد ملف التعديل التنظيمي المناسب.',
            'plat.flow4': 'التوقيع ➔ الإيداع الرسمي: بعد تأشيرة المدير التقني يُجهز ملف الإيداع بنقرة واحدة.',
            'plat.depTitle': 'على خوادمكم أو في سحابة سيادية',
            'plat.depSub': 'برنامج مستقل دون أي اعتماد خارجي، يعمل في الشبكات المعزولة أو السحابة متعددة المواقع.',
            'plat.dep1Title': 'تثبيت محلي (بدون إنترنت)',
            'plat.dep1Desc': 'تشغيل مستقل 100% داخل مخبركم مع بقاء بياناتكم ومفاتيحكم حصراً لديكم.',
            'plat.dep2Title': 'سحابة سيادية متعددة المواقع',
            'plat.dep2Desc': 'عزل تام بين المؤسسات، إشراف مركزي للمجمعات وتصدير كامل للبيانات في أي وقت.',
            'plat.suiteTitle': 'كل وحدة بالتفصيل',
            'plat.suiteSub': 'منظومة متكاملة تغطي كامل الدورة التنظيمية والجودة.',
            'plat.pvBadge': 'جديد • اليقظة الدوائية والمستلزمات',
            'plat.pvTitle': 'اليقظة الدوائية BPPV v2 ويقظة المستلزمات الطبية',
            'plat.pvDesc': 'تصريحات ICSR / E2B(R3) بآجال 15/90 يوماً، تقارير PSUR، رصد الإشارات، خطط RMP ولوحة QPPV، إضافة إلى يقظة المستلزمات 48 ساعة/10 أيام/30 يوماً وإنذارات المصنعين (MDF).',
            'plat.inspBadge': 'جديد • التفتيش والموردون',
            'plat.inspTitle': 'قاعة التفتيش الافتراضية وبوابة ASMF / QTA',
            'plat.inspDesc': 'امنحوا مفتشي ANPP/MIPH دخولاً مؤقتاً ومؤمناً ومعزولاً (CTD + eQMS). أديروا ملفات الموردين ASMF واتفاقيات الجودة QTA مع حماية كاملة للسر الصناعي.',
            'plat.watchBadge': 'جديد • اليقظة القانونية والمساعد RAG',
            'plat.watchTitle': '65 نصاً رسمياً دون إنترنت، Sanad Assistant وحزم .pkg',
            'plat.watchDesc': '19 دليلاً رسمياً لـ ANPP و33 نصاً من الجريدة الرسمية و13 مذكرة ANPP 2026 مدمجة دون إنترنت، مع Sanad Assistant بدون هلوسة وتحديثات موقّعة بـ Ed25519 (.pkg).',
            'plat.ftsBadge': 'الأمان • 21 CFR Part 11 والبحث النصي',
            'plat.ftsTitle': 'بحث فرنسي/عربي، مفتاح مجزأ قابل للتحقق وسلسلة SHA-256',
            'plat.ftsDesc': 'بحث نصي كامل في PDF وWord وExcel، إعادة مصادقة إلزامية على 18 إجراءً رسمياً، التحقق التشفيري من سجل التدقيق (/verify-chain)، تشفير AES-256-GCM + مفتاح مجزأ قابل للتحقق 2 من 3 وتصميم Mobile-First.',
            'mod.m1t': 'المرجع المركزي',
            'mod.m1d': 'دليل موحد لمؤسساتكم، مواقع التصنيع، مخابر المراقبة وفهرس المنتجات.',
            'mod.m2t': 'التراخيص والمؤسسة',
            'mod.m2d': 'إدارة ملفات الاعتماد الوزاري (التصنيع، الاستيراد، التوزيع، الاستغلال، التصدير) والنماذج الذكية.',
            'mod.m3t': 'ملفات المنتجات',
            'mod.m3d': 'قوائم تحقق آلية للأدوية والمستلزمات الطبية مع متابعة الاكتمال والآجال.',
            'mod.m4t': 'التعديلات بعد التسجيل',
            'mod.m4d': 'تقييم موجه للتغييرات، كشف الأثر تلقائياً وإعداد ملف المقارنة قبل/بعد.',
            'mod.m5t': 'خزينة الوثائق & البحث',
            'mod.m5d': 'تصنيف صيدلاني في 5 فروع، إدارة الإصدارات، بحث نصي كامل ثنائي اللغة (PDF, DOCX, XLSX) بالفرنسية والعربية.',
            'mod.m6t': 'بوابة الإيداع',
            'mod.m6d': 'حساب الرسوم، توليد جداول الدفع وتحضير الإيداعات الإلكترونية والمواعيد.',
            'mod.m7t': 'نظام الجودة SANAD eQMS وISO 13485',
            'mod.m7d': 'المرسوم 22-247 وISO 13485: الانحرافات (5 لماذا)، خطط CAPA والتحقق من الفعالية VOE، إدارة التغييرات المرتبطة بالتعديلات LD-DEPP07، التدقيق، الشكاوى وتأهيلات SOP.',
            'mod.m8t': 'المساعد التنظيمي الذكي (اختياري)',
            'mod.m8d': 'سيادة القانون 18-07 (محلي 100% عبر Ollama أو هجين بموافقة المدير التقني): صياغة مسودات CTD/DM وSOP من 7 أقسام، تدقيق التناسق ومعجم طبي FR/AR/EN.',
            'conf.badge': 'المرجعيات والإطار القانوني',
            'conf.title': 'المطابقة وفق كل نص تنظيمي',
            'conf.sub': 'كل قاعدة تحقق ومخرج رسمي في SANAD Pharma يستند إلى التنظيم الجزائري والمعايير الدولية.',
            'conf.c1t': 'تسجيل الأدوية',
            'conf.c1d': 'مطابق للمرسوم التنفيذي 20-325 ودليل الإيداع الصادر عن الوكالة الوطنية للمواد الصيدلانية.',
            'conf.c2t': 'التعديلات بعد التسجيل',
            'conf.c2d': 'يدمج التصنيف الجزائري (طفيفة، متوسطة، كبرى) عبر 34 حالة وتجميع التعديلات.',
            'conf.c3t': 'المستلزمات الطبية',
            'conf.c3d': 'مطابق للمرسوم التنفيذي 20-324 ومعيار ISO 13485:2016: ملف من 6 أقسام، يقظة التداعيات ومتابعة التسوية.',
            'conf.c4t': 'تراخيص المؤسسات الصيدلانية',
            'conf.c4d': 'مطابق للمرسوم التنفيذي 21-82 لوزارة الصناعة الصيدلانية ومتابعة الآجال.',
            'conf.c5t': '21 CFR Part 11، القانون 18-07 والتشفير',
            'conf.c5d': 'إعادة مصادقة إلزامية (Argon2id + TOTP) على 18 إجراءً، سجل تدقيق SHA-256 قابل للتحقق، تشفير AES-256-GCM + مفتاح مجزأ قابل للتحقق 2 من 3 وسيادة الذكاء الاصطناعي.',
            'conf.c6t': 'المرسوم 22-247، BPPV v2 وGAMP 5',
            'conf.c6d': 'نظام eQMS BPF شامل، اليقظة الدوائية BPPV v2، قاعة التفتيش الافتراضية وبروتوكول تأهيل OQ/PQ محيّن (111 بطاقة اختبار).',
            'off.badge': 'عروض مرنة',
            'off.title': 'باقات تتكيف مع حجم مؤسستكم',
            'off.sub': 'ابدؤوا بالأساس التنظيمي وأضيفوا نظام الجودة أو إدارة المواقع المتعددة حسب نموكم.',
            'off.o1t': 'الأساس التنظيمي',
            'off.o1tag': 'التسجيل والوثائق',
            'off.o1d': 'ملفات الأدوية والمستلزمات الطبية، التعديلات، خزينة الوثائق، التوقيع الإلكتروني وتحضير الإيداعات.',
            'off.o2t': 'المنظومة الكاملة + eQMS واليقظة',
            'off.o2tag': 'التنظيم، الجودة BPF واليقظة الدوائية',
            'off.o2d': 'الأساس التنظيمي الكامل + SANAD eQMS BPF + معيار ISO 13485 + اليقظة الدوائية BPPV v2 + قاعة التفتيش الافتراضية + البحث النصي FR/AR.',
            'off.o3t': 'مجمع متعدد المواقع',
            'off.o3tag': 'المجمعات والمصانع المتعددة',
            'off.o3d': 'إشراف مركزي للمجمعات ذات الوحدات المعزولة مع تصدير كامل للنسخ الاحتياطي.',
            'off.cta': 'اختر هذه الباقة وسجّل',
            'demo.badge': 'عرض تجريبي وإعداد الحساب',
            'demo.title': 'احجز عرضاً توضيحياً أو حضّر لإطلاق حسابك',
            'demo.sub': 'يعرض لكم خبراؤنا المنصة مباشرة ويجهزون فضاء العمل الخاص بمؤسستكم.',
            'demo.alreadyTitle': 'هل لديكم حساب أو دعوة مسبقة؟',
            'demo.alreadyDesc': 'انتقلوا مباشرة إلى شاشة تسجيل الدخول الآمنة للتطبيق.',
            'demo.submit': 'إرسال الطلب',
            'demo.notice': 'حسب عرض السعر — سيتم التحقق من حسابكم وخياراتكم ثم تفعيلها من طرف المشرف العام للخدمة (Super-Admin SaaS).',
            'form.leadType': 'موضوع الطلب *',
            'form.leadOnboarding': 'طلب تسجيل حساب (يُفعّل من طرف المشرف العام)',
            'form.leadDemo': 'حجز عرض توضيحي',
            'form.plan': 'الباقة المطلوبة',
            'form.cycle': 'دورة الفوترة',
            'form.options': 'خيارات إضافية (قابلة للتخصيص)',
            'contact.badge': 'اتصال مباشر',
            'contact.title': 'تواصل مع فريق SANAD Pharma',
            'contact.sub': 'هل لديكم استفسار حول التأهيل أو التثبيت المحلي أو السحابة؟ راسلونا مباشرة.',
            'contact.supportLabel': 'المرافقة :',
            'contact.submit': 'إرسال الرسالة',
            'form.name': 'الاسم الكامل *',
            'form.email': 'البريد الإلكتروني المهني *',
            'form.org': 'المخبر / المؤسسة',
            'form.role': 'المنصب',
            'form.phone': 'الهاتف',
            'form.mode': 'نمط النشر المفضل',
            'form.msg': 'احتياجاتكم (التسجيل، التراخيص، الجودة...)',
            'form.message': 'الرسالة *',
            'footer.desc': 'منصة سيادية لتسجيل الأدوية، اعتماد المستلزمات الطبية، تراخيص المؤسسات وإدارة الوثائق الصيدلانية.',
            'footer.col1': 'المنصة',
            'footer.col2': 'الدخول والاتصال',
            'footer.disclaimer': 'البرمجية وحدها لا تجعل المؤسسة مطابقة: بل يشترك في ذلك تأهيل النظام وإجراءاتكم الداخلية وبنيتكم التحتية. توفر SANAD Pharma الآليات التقنية ووثائق التأهيل اللازمة لدعم ذلك.',
            'toast.sent': 'تم تسجيل طلبكم بنجاح. سيتواصل معكم فريقنا قريباً.',
            'toast.onboardingSent': 'تم إرسال طلب التسجيل! سيتم التحقق من حسابكم وتفعيله من طرف المشرف العام للخدمة.',
            'toast.invalid': 'يرجى إدخال الاسم وبريد إلكتروني صحيح.'
        },
        en: {
            'nav.home': 'Home',
            'nav.platform': 'Platform',
            'nav.compliance': 'Compliance',
            'nav.offers': 'Plans',
            'nav.demo': 'Demo / Onboarding',
            'nav.contact': 'Contact',
            'nav.login': 'Sign In',
            'nav.theme': 'Day / Night mode',
            'home.badge': 'ANPP • MIPH • GMP eQMS • 21 CFR Part 11 • Law 18-07',
            'home.title': 'One sovereign regulatory & quality suite, from CTD dossiers to AI Copilot.',
            'home.subtitle': 'Manage CTD medicine registrations, medical device approvals, MIPH Tabadol licensing, SANAD eQMS (Decree 22-247), Pharmacovigilance BPPV v2, Virtual Inspection Room, and offline AI Copilot (Law 18-07).',
            'home.ctaLogin': 'Launch SANAD Pharma',
            'home.ctaRegister': 'Request registration',
            'home.ctaPlatform': 'Explore the platform',
            'home.kpi1': 'Official ANPP & JORADP texts embedded offline',
            'home.kpi2': 'Post-approval variation categories (LD-DEPP07/V01)',
            'home.kpi3': 'Official authority-ready report templates',
            'home.rolesTitle': 'Built for every team in your pharmaceutical organization',
            'home.rolesSub': 'Strict separation of responsibilities: drafting, quality review, and legal sign-off never overlap.',
            'home.role1Title': 'Qualified Person / Technical Director',
            'home.role1Desc': 'Centralized e-signature desk with two-factor authentication, batch release, and French/Arabic leaflet parity checks.',
            'home.role2Title': 'Regulatory Affairs',
            'home.role2Desc': 'Step-by-step dossier assembly, holiday-aware planning, authority query tracking, and submission packaging.',
            'home.role3Title': 'Quality Assurance & Control',
            'home.role3Desc': 'Independent document review, structured 5-branch document vault, deviations, corrective actions, and audits.',
            'home.role4Title': 'Executive & IT Governance',
            'home.role4Desc': 'Offline on-premises installation or multi-site sovereign cloud, full data portability anytime, and immutable audit logs.',
            'home.photoBadge': 'Traceability & E-Signature',
            'home.galleryBadge': 'In Practice',
            'home.galleryTitle': 'Built for your day-to-day teams',
            'home.gallerySub': 'From quality control laboratories to final Technical Director sign-off and sovereign hosting.',
            'home.gal1t': 'Quality Control & Batches',
            'home.gal1d': 'Track lab analyses, stability studies, and documented batch release for local or imported products.',
            'home.gal2t': 'Technical & Regulatory Affairs',
            'home.gal2d': 'Collaborative dossier review, bilingual verification, and secure electronic sign-off.',
            'home.gal3t': 'Sovereignty & Security',
            'home.gal3d': 'Deploy on your internal network or in a sovereign cloud with an encrypted document vault.',
            'plat.badge': 'Unified Architecture',
            'plat.title': 'Shared principles',
            'plat.intro': 'Activate only the modules you need today. Every module runs on the same reliability and security foundation.',
            'plat.p1Title': 'Everything is traced',
            'plat.p1Desc': 'Every view, download, rejection, or approval is recorded with timestamp, user identity, and location.',
            'plat.p2Title': 'Nothing is erased',
            'plat.p2Desc': 'Tamper-proof audit history, version control with mandatory reason for change, and permanent archiving.',
            'plat.p3Title': 'Every signature binds',
            'plat.p3Desc': 'Two-factor re-authentication and formal legal attestation by the Technical Director.',
            'plat.p4Title': 'One unified interface',
            'plat.p4Desc': 'Clean 3-pane workspace, seamless in both light and dark modes.',
            'plat.ringTitle': 'What flows between modules',
            'plat.ringDesc': 'Zero re-entry between facility licensing, product registration dossiers, post-approval changes, and batch release.',
            'plat.flow1': 'Licensing ➔ Product Dossiers: Facility permits and Technical Director credentials are reused automatically.',
            'plat.flow2': 'Documents ➔ Registration: GMP certificates, lab analyses, and bilingual leaflets link directly.',
            'plat.flow3': 'Quality ➔ Variations: Approved factory changes automatically generate the matching regulatory variation file.',
            'plat.flow4': 'Signature ➔ Official Filing: Once signed off by the Technical Director, the submission package is built in one click.',
            'plat.depTitle': 'On your servers or in a sovereign Cloud',
            'plat.depSub': 'Self-contained software with zero external dependencies, built for offline intranets or multi-site cloud.',
            'plat.dep1Title': 'On-Premise (Offline)',
            'plat.dep1Desc': '100% offline operation inside your laboratory network. Your data and encryption keys stay strictly with you.',
            'plat.dep2Title': 'Sovereign Multi-Site Cloud',
            'plat.dep2Desc': 'Strict isolation between facilities, group-level oversight across plants, and full archive export anytime.',
            'plat.suiteTitle': 'Each module, in detail',
            'plat.suiteSub': 'A complete modular suite covering the full regulatory and quality lifecycle.',
            'plat.pvBadge': 'New • CNPM & ANPP Vigilance',
            'plat.pvTitle': 'Pharmacovigilance BPPV v2 & Medical Device Vigilance',
            'plat.pvDesc': 'ICSR / E2B(R3) reporting with 15d/90d legal deadlines, PSUR tracking, signal detection, Risk Management Plans (RMP), QPPV cockpit, and 48h/10d/30d MD Vigilance with Manufacturer Formal Notices (MDF).',
            'plat.inspBadge': 'New • Inspections & Suppliers',
            'plat.inspTitle': 'Virtual Inspection Room & ASMF / QTA Extranet',
            'plat.inspDesc': 'Grant ANPP/MIPH inspectors temporary, time-stamped, strictly scoped access (CTD + eQMS). Manage restricted-part ASMF supplier filings and Quality Technical Agreements (QTA) while protecting trade secrets.',
            'plat.watchBadge': 'New • Regulatory Watch & RAG Assistant',
            'plat.watchTitle': '65 Offline Official Texts, Sanad Assistant & Signed .pkg Updates',
            'plat.watchDesc': '19 ANPP Guidelines, 33 JORADP texts, and 13 ANPP 2026 Circular Notes embedded offline, queried by Sanad Assistant (zero-hallucination with clickable PDF citations) and updated via Ed25519-signed .pkg bundles.',
            'plat.ftsBadge': 'Security • 21 CFR Part 11 & Full-Text Search',
            'plat.ftsTitle': 'FR/AR Search, Verifiable 2-of-3 Split Key & SHA-256 Chain',
            'plat.ftsDesc': 'Bilingual full-text search (PDF, DOCX, XLSX), mandatory re-authentication across 18 legal actions, API-verifiable SHA-256 Audit Trail (/verify-chain), AES-256-GCM + Verifiable 2-of-3 Split Key, and Mobile-First UX.',
            'mod.m1t': 'Central Directory',
            'mod.m1d': 'Single registry for your facilities, manufacturing and testing sites, and unified product catalog.',
            'mod.m2t': 'Facility Licensing',
            'mod.m2d': 'Ministry licensing workflows (manufacturing, import, distribution, exploitation, export) with smart forms.',
            'mod.m3t': 'Product Dossiers',
            'mod.m3d': 'Automated checklists for medicines and medical devices, completeness scoring, and smart deadlines.',
            'mod.m4t': 'Post-Approval Changes',
            'mod.m4d': 'Guided change classification, automatic impact detection, and before/after comparison dossiers.',
            'mod.m5t': 'Document Vault & Full-Text Search',
            'mod.m5d': '5-branch pharmaceutical filing, version control, edit locking, and batch release. Bilingual full-text search FR/Arabic across PDF, DOCX, and XLSX with highlighted excerpts.',
            'mod.m6t': 'Submission Gateway',
            'mod.m6d': 'Regulatory fee calculation, payment slip generation, and electronic filing & appointment preparation.',
            'mod.m7t': 'SANAD GMP eQMS & ISO 13485',
            'mod.m7d': 'Decree 22-247 & ISO 13485:2016: Deviations (5 Whys), blocking CAPA VOE, 1-click Change Control ↔ LD-DEPP07 Variations, Audits, Quality Complaints (+ PV escalation), SOP training, and MD MDF.',
            'mod.m8t': 'Regulatory AI Copilot (Optional)',
            'mod.m8d': 'Law 18-07 sovereignty (100% offline Ollama or Hybrid with QP consent): CTD/MD Draft v0.1, 7-section GMP SOP generator (Human-in-the-Loop), coherence audit, and FR/AR/EN glossary.',
            'conf.badge': 'Regulatory Frameworks',
            'conf.title': 'Compliance, regulation by regulation',
            'conf.sub': 'Every blocking rule and official report in SANAD Pharma maps to Algerian regulations and international quality standards.',
            'conf.c1t': 'Medicine Registration',
            'conf.c1d': 'Aligned with Executive Decree 20-325 and the National Pharmaceutical Products Agency (ANPP) submission guide.',
            'conf.c2t': 'Post-Approval Variations',
            'conf.c2d': 'Implements Algerian minor, moderate, and major classifications across 34 cases plus variation grouping.',
            'conf.c3t': 'Medical Devices',
            'conf.c3d': 'Aligned with Executive Decree 20-324 and ISO 13485:2016: 6-section technical file, 13-point admissibility grid, Medical Device Vigilance module, and transition tracking.',
            'conf.c4t': 'Facility Licensing',
            'conf.c4d': 'Aligned with Executive Decree 21-82 of the Ministry of Pharmaceutical Industry: deadline alerts and filing packages.',
            'conf.c5t': '21 CFR Part 11, Law 18-07 & Cryptography',
            'conf.c5d': 'Mandatory re-authentication (Argon2id + replay-safe TOTP) across 18 legal actions, API-verifiable SHA-256 Audit Trail, AES-256-GCM + Verifiable 2-of-3 Split Key, and Law 18-07 AI sovereignty.',
            'conf.c6t': 'GMP Decree 22-247, BPPV v2 & GAMP 5',
            'conf.c6d': 'Full GMP eQMS, Pharmacovigilance BPPV v2 (CNPM), Virtual Inspection Room, and up-to-date OQ/PQ validation protocol (111 test cards) ready for authority audits.',
            'off.badge': 'Modular Plans',
            'off.title': 'Plans tailored to your laboratory scale',
            'off.sub': 'Start with the regulatory core and add quality management or multi-site oversight as you grow.',
            'off.o1t': 'Regulatory Core',
            'off.o1tag': 'Registration & Documents',
            'off.o1d': 'Medicine and medical device dossiers, variations, document vault, e-signatures, and filing preparation.',
            'off.o2t': 'Full Suite + eQMS & Vigilance',
            'off.o2tag': 'Regulatory, GMP Quality & PV',
            'off.o2d': 'Everything in Regulatory Core + SANAD GMP eQMS (Deviations, CAPA VOE, Change Control ↔ Variations, Audits, Complaints, SOPs) + ISO 13485 + Pharmacovigilance BPPV v2 + Inspection Room + FR/AR FTS.',
            'off.o3t': 'Multi-Site Group',
            'off.o3tag': 'Holdings & Multiple Plants',
            'off.o3d': 'Centralized oversight across isolated production sites with full backup portability.',
            'off.cta': 'Select plan & register',
            'demo.badge': 'Demo & Onboarding',
            'demo.title': 'Schedule a demo or prepare your onboarding',
            'demo.sub': 'Our specialists walk you through the live application and prepare your workspace setup.',
            'demo.alreadyTitle': 'Already a customer or authorized partner?',
            'demo.alreadyDesc': 'Go directly to the secure application sign-in screen.',
            'demo.submit': 'Submit request',
            'demo.notice': 'Custom quote — your account and options will be verified and activated by our SaaS Super-Admin.',
            'form.leadType': 'Request type *',
            'form.leadOnboarding': 'Request account registration (activated by SaaS Super-Admin)',
            'form.leadDemo': 'Schedule a live demo',
            'form.plan': 'Selected plan',
            'form.cycle': 'Billing cycle',
            'form.options': 'Add-on options (customizable)',
            'contact.badge': 'Direct Contact',
            'contact.title': 'Talk with the SANAD Pharma team',
            'contact.sub': 'Questions about validation, offline installation, or cloud hosting? Reach out directly.',
            'contact.supportLabel': 'Support:',
            'contact.submit': 'Send message',
            'form.name': 'Full name *',
            'form.email': 'Work email *',
            'form.org': 'Laboratory / Company',
            'form.role': 'Role',
            'form.phone': 'Phone',
            'form.mode': 'Preferred deployment',
            'form.msg': 'Your needs (registration, licensing, quality...)',
            'form.message': 'Message *',
            'footer.desc': 'Sovereign platform for medicine registration, medical device approval, facility licensing, and pharmaceutical document control.',
            'footer.col1': 'Platform',
            'footer.col2': 'Access & Contact',
            'footer.disclaimer': 'Software alone does not make an organization compliant: system validation, your internal procedures, and your infrastructure all contribute. SANAD Pharma provides the technical controls and qualification documentation to support it.',
            'toast.sent': 'Your request has been recorded. Our team will reach out shortly.',
            'toast.onboardingSent': 'Registration request submitted! Your account will be reviewed and activated by our SaaS Super-Admin.',
            'toast.invalid': 'Please enter your name and a valid email address.'
        }
    };

    let currentLang = localStorage.getItem('sp_portal_lang') || 'fr';
    if (!I18N[currentLang]) currentLang = 'fr';
    let currentRoute = 'accueil';

    const SEO = {
        fr: {
            accueil: ['SANAD PHARMA — Plateforme Réglementaire Pharmaceutique', 'Enregistrement des médicaments, dispositifs médicaux, agréments d’établissement et gestion documentaire pharmaceutique conforme.'],
            plateforme: ['Plateforme & Modules — SANAD PHARMA', 'Découvrez les 8 modules interconnectés de SANAD PHARMA : traçabilité totale, signature électronique et déploiement sur site ou Cloud.'],
            conformite: ['Conformité Réglementaire — SANAD PHARMA', 'Conformité native ANPP, MIPH, 21 CFR Part 11, Bonnes Pratiques de Fabrication et validation GAMP 5.'],
            offres: ['Offres & Déploiement — SANAD PHARMA', 'Formules modulaires pour laboratoires pharmaceutiques : Socle Réglementaire, Suite Qualité et Groupe Multi-Sites.'],
            demo: ['Demander une Démonstration — SANAD PHARMA', 'Planifiez une démonstration personnalisée ou préparez l’ouverture de votre espace SANAD PHARMA.'],
            contact: ['Contact — SANAD PHARMA', 'Échangez avec l’équipe SANAD PHARMA sur la validation, l’installation locale ou l’hébergement souverain.']
        },
        ar: {
            accueil: ['SANAD PHARMA — المنصة السيادية للصناعة الصيدلانية', 'تسجيل الأدوية، اعتماد المستلزمات الطبية، تراخيص المؤسسات وإدارة الوثائق الصيدلانية.'],
            plateforme: ['المنصة والوحدات — SANAD PHARMA', 'اكتشفوا الوحدات الثماني المترابطة في SANAD PHARMA: تتبع كامل، توقيع إلكتروني ونشر محلي أو سحابي.'],
            conformite: ['المطابقة التنظيمية — SANAD PHARMA', 'مطابقة أصلية للوائح الوطنية والمعايير الدولية 21 CFR Part 11 وتأهيل GAMP 5.'],
            offres: ['العروض والنشر — SANAD PHARMA', 'باقات مرنة للمخابر الصيدلانية: الأساس التنظيمي، منظومة الجودة وإدارة المجمعات.'],
            demo: ['طلب عرض تجريبي — SANAD PHARMA', 'احجزوا عرضاً توضيحياً أو حضّروا لإطلاق حسابكم في SANAD PHARMA.'],
            contact: ['اتصل بنا — SANAD PHARMA', 'تواصلوا مع فريق SANAD PHARMA حول التأهيل أو التثبيت المحلي أو السحابة السيادية.']
        },
        en: {
            accueil: ['SANAD PHARMA — Sovereign Pharmaceutical Regulatory Platform', 'Medicine registration, medical device approval, facility licensing, and pharmaceutical document control.'],
            plateforme: ['Platform & Modules — SANAD PHARMA', 'Explore the 8 interconnected modules of SANAD PHARMA: full traceability, e-signatures, and on-prem or cloud deployment.'],
            conformite: ['Regulatory Compliance — SANAD PHARMA', 'Native compliance with Algerian ANPP/MIPH regulations, 21 CFR Part 11, GMP, and GAMP 5 validation.'],
            offres: ['Plans & Deployment — SANAD PHARMA', 'Modular plans for pharmaceutical companies: Regulatory Core, Full Quality Suite, and Multi-Site Group.'],
            demo: ['Request a Demo — SANAD PHARMA', 'Schedule a live walkthrough or prepare your SANAD PHARMA workspace onboarding.'],
            contact: ['Contact — SANAD PHARMA', 'Talk with the SANAD PHARMA team about validation, offline installation, or sovereign hosting.']
        }
    };

    function updateSEO(route, lang) {
        const entry = (SEO[lang] && SEO[lang][route]) || SEO.fr.accueil;
        document.title = entry[0];
        const setMeta = (sel, val) => {
            const el = document.querySelector(sel);
            if (el) el.setAttribute('content', val);
        };
        setMeta('meta[name="description"]', entry[1]);
        setMeta('meta[property="og:title"]', entry[0]);
        setMeta('meta[property="og:description"]', entry[1]);
        setMeta('meta[name="twitter:title"]', entry[0]);
        setMeta('meta[name="twitter:description"]', entry[1]);
    }

    function showToast(message, isError = false) {
        const el = document.getElementById('sp-toast');
        if (!el) return;
        el.textContent = message;
        el.className = 'sp-toast' + (isError ? ' error' : '');
        el.hidden = false;
        clearTimeout(showToast._t);
        showToast._t = setTimeout(() => { el.hidden = true; }, 4500);
    }

    function applyLanguage(lang) {
        if (!I18N[lang]) return;
        currentLang = lang;
        localStorage.setItem('sp_portal_lang', lang);
        document.documentElement.lang = lang;
        document.documentElement.dir = lang === 'ar' ? 'rtl' : 'ltr';

        document.querySelectorAll('[data-i18n]').forEach((node) => {
            const key = node.getAttribute('data-i18n');
            if (I18N[lang][key]) {
                node.textContent = I18N[lang][key];
            }
        });

        document.querySelectorAll('.sp-lang-btn').forEach((btn) => {
            btn.classList.toggle('active', btn.getAttribute('data-lang') === lang);
        });
        updateSEO(currentRoute, currentLang);
    }

    function applyTheme(theme) {
        document.documentElement.setAttribute('data-theme', theme);
        localStorage.setItem('sp_portal_theme', theme);
        const icon = document.getElementById('sp-theme-icon');
        if (icon) icon.textContent = theme === 'dark' ? '☀️' : '🌙';
    }

    function navigateTo(route) {
        const target = ROUTES.includes(route) ? route : 'accueil';
        currentRoute = target;
        document.querySelectorAll('.sp-view').forEach((sec) => {
            sec.hidden = sec.getAttribute('data-view') !== target;
        });
        document.querySelectorAll('[data-route]').forEach((link) => {
            link.classList.toggle('active', link.getAttribute('data-route') === target);
        });
        updateSEO(currentRoute, currentLang);
        triggerReveal();
        animateCounters();
        closeDrawer();
        window.scrollTo({ top: 0, behavior: 'smooth' });
    }

    function triggerReveal() {
        const els = document.querySelectorAll('.sp-view:not([hidden]) .sp-reveal');
        if (!('IntersectionObserver' in window)) {
            els.forEach((el) => el.classList.add('is-visible'));
            return;
        }
        const obs = new IntersectionObserver((entries) => {
            entries.forEach((entry) => {
                if (entry.isIntersecting) {
                    entry.target.classList.add('is-visible');
                    obs.unobserve(entry.target);
                }
            });
        }, { threshold: 0.12 });
        els.forEach((el) => {
            el.classList.remove('is-visible');
            obs.observe(el);
        });
    }

    function animateCounters() {
        if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
        document.querySelectorAll('.sp-view:not([hidden]) [data-count]').forEach((el) => {
            const target = parseInt(el.getAttribute('data-count'), 10);
            if (!target || el.dataset.animated === '1') return;
            el.dataset.animated = '1';
            let current = 0;
            const step = Math.max(1, Math.ceil(target / 18));
            const timer = setInterval(() => {
                current = Math.min(target, current + step);
                el.textContent = String(current);
                if (current >= target) clearInterval(timer);
            }, 28);
        });
    }

    function syncDemoPlanDefaults(planCode) {
        const eqms = document.getElementById('opt-eqms');
        const fts = document.getElementById('opt-fts');
        const ai = document.getElementById('opt-ai');
        const dt = document.getElementById('opt-dt');
        if (!eqms || !fts || !ai || !dt) return;
        if (planCode === 'core_rim') {
            eqms.checked = false; fts.checked = false; ai.checked = false; dt.checked = false;
        } else if (planCode === 'suite_eqms') {
            eqms.checked = true; fts.checked = true; ai.checked = false; dt.checked = false;
        } else if (planCode === 'groupe_multi') {
            eqms.checked = true; fts.checked = true; ai.checked = false; dt.checked = true;
        }
    }

    function toggleDemoPlanBlock() {
        const typeEl = document.getElementById('demo-lead-type');
        const block = document.getElementById('demo-plan-block');
        if (!typeEl || !block) return;
        block.style.display = typeEl.value === 'onboarding' ? 'flex' : 'none';
    }

    function applyDemoQueryParams(queryStr) {
        if (!queryStr) return;
        const params = new URLSearchParams(queryStr);
        const typeParam = params.get('type');
        const planParam = params.get('plan');
        const typeEl = document.getElementById('demo-lead-type');
        const planEl = document.getElementById('demo-plan');
        if (typeEl && (typeParam === 'onboarding' || typeParam === 'demo')) {
            typeEl.value = typeParam;
        }
        if (planEl && ['core_rim', 'suite_eqms', 'groupe_multi'].includes(planParam)) {
            planEl.value = planParam;
            syncDemoPlanDefaults(planParam);
        }
        toggleDemoPlanBlock();
    }

    function routeFromHash() {
        const clean = (window.location.hash || '#/accueil').replace(/^#\/?/, '');
        const [rawPath, queryStr] = clean.split('?');
        const raw = (rawPath || '').toLowerCase();
        navigateTo(ROUTES.includes(raw) ? raw : 'accueil');
        if (raw === 'demo') {
            applyDemoQueryParams(queryStr || '');
        }
    }

    function openDrawer() {
        const drawer = document.getElementById('sp-mobile-drawer');
        const backdrop = document.getElementById('sp-drawer-backdrop');
        const burger = document.getElementById('sp-burger-btn');
        if (drawer) {
            drawer.classList.add('open');
            drawer.setAttribute('aria-hidden', 'false');
        }
        if (backdrop) backdrop.hidden = false;
        if (burger) burger.setAttribute('aria-expanded', 'true');
    }

    function closeDrawer() {
        const drawer = document.getElementById('sp-mobile-drawer');
        const backdrop = document.getElementById('sp-drawer-backdrop');
        const burger = document.getElementById('sp-burger-btn');
        if (drawer) {
            drawer.classList.remove('open');
            drawer.setAttribute('aria-hidden', 'true');
        }
        if (backdrop) backdrop.hidden = true;
        if (burger) burger.setAttribute('aria-expanded', 'false');
    }

    async function handleLeadSubmit(e) {
        e.preventDefault();
        const form = e.currentTarget;
        const data = Object.fromEntries(new FormData(form).entries());
        data.language = currentLang;

        if (form.id === 'sp-form-demo') {
            if (data.lead_type === 'onboarding') {
                data.requested_options = {
                    eqms_enabled: !!document.getElementById('opt-eqms')?.checked,
                    fts_enabled: !!document.getElementById('opt-fts')?.checked,
                    ai_assistant_enabled: !!document.getElementById('opt-ai')?.checked,
                    multi_unit_dt_enabled: !!document.getElementById('opt-dt')?.checked
                };
            } else {
                data.requested_plan = '';
                data.requested_billing_cycle = '';
                data.requested_options = {};
            }
        }

        if (!data.full_name || !data.email || !data.email.includes('@')) {
            showToast(I18N[currentLang]['toast.invalid'], true);
            return;
        }

        const btn = form.querySelector('button[type="submit"]');
        if (btn) btn.disabled = true;

        try {
            const resp = await fetch('/api/v1/public/lead', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(data)
            });
            const payload = await resp.json().catch(() => ({}));
            if (!resp.ok) {
                showToast(payload.error || I18N[currentLang]['toast.invalid'], true);
                return;
            }
            const isOnboarding = data.lead_type === 'onboarding';
            form.reset();
            toggleDemoPlanBlock();
            showToast(I18N[currentLang][isOnboarding ? 'toast.onboardingSent' : 'toast.sent']);
        } catch (_) {
            showToast(I18N[currentLang]['toast.invalid'], true);
        } finally {
            if (btn) btn.disabled = false;
        }
    }

    document.addEventListener('DOMContentLoaded', () => {
        applyTheme(localStorage.getItem('sp_portal_theme') || 'light');
        applyLanguage(currentLang);
        routeFromHash();

        window.addEventListener('hashchange', routeFromHash);

        document.querySelectorAll('.sp-lang-btn').forEach((btn) => {
            btn.addEventListener('click', () => applyLanguage(btn.getAttribute('data-lang')));
        });

        const toggleTheme = () => {
            const current = document.documentElement.getAttribute('data-theme') || 'light';
            applyTheme(current === 'dark' ? 'light' : 'dark');
        };
        document.getElementById('sp-theme-toggle')?.addEventListener('click', toggleTheme);
        document.getElementById('sp-theme-toggle-mobile')?.addEventListener('click', toggleTheme);

        document.getElementById('sp-burger-btn')?.addEventListener('click', openDrawer);
        document.getElementById('sp-drawer-close')?.addEventListener('click', closeDrawer);
        document.getElementById('sp-drawer-backdrop')?.addEventListener('click', closeDrawer);

        document.getElementById('sp-form-demo')?.addEventListener('submit', handleLeadSubmit);
        document.getElementById('sp-form-contact')?.addEventListener('submit', handleLeadSubmit);
        document.getElementById('demo-lead-type')?.addEventListener('change', toggleDemoPlanBlock);
        document.getElementById('demo-plan')?.addEventListener('change', (e) => syncDemoPlanDefaults(e.target.value));
        toggleDemoPlanBlock();
    });
})();

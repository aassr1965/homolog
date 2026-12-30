// =========================================================================
// MOTEUR DE DOSSIERS ANPP & CHECKLISTS DYNAMIQUES CTD
// =========================================================================

// =========================================================================
        // MOTEUR DE DOSSIERS ANPP & CHECKLISTS DYNAMIQUES CTD
        // =========================================================================

        function escapeHTML(str) {
            if (str === null || str === undefined) return '';
            return String(str)
                .replace(/&/g, '&amp;')
                .replace(/</g, '&lt;')
                .replace(/>/g, '&gt;')
                .replace(/"/g, '&quot;')
                .replace(/'/g, '&#39;');
        }

        let currentDossiers = [];
        let selectedDossierId = null;
        let currentDossierDetail = null;
        let currentDossierGatingSummary = null;
        let currentDossierSmartPlanning = null;
        let currentDossierFilterProc = '';
        let currentDossierModuleFilter = 'all'; // 'all', 1, 2, 3, 4, 5, 0
        let currentDossierSubModuleFilter = 'all'; // 'all', '1.A', '1.H', '1.M', '1.P', 'DM.A', 'DM.Q', 'DM.T', 'DM.S', 'DM.I'
        let currentDossierStatusFilter = 'all'; // 'all', 'missing', 'attached', 'mandatory'
        let currentDossierSearchQuery = '';
        let selectedDossierItemId = null;
        let expandedDossierTreeIds = new Set();
        let collapsedSections = new Set();
        let currentPreviewSubTab = 'doc'; // 'doc' ou 'anpp'
        let currentDossierViewMode = 'my_actions'; // 'my_actions', 'my_dept', 'all'
        let currentDossierViewModeManual = false;

        function getUserRoleAndDept() {
            const user = (typeof window.getCurrentUser === 'function') ? window.getCurrentUser() : (window.currentUser || null);
            if (!user) return { role: '', depts: [], isDT: false, userId: null, user: null };
            const role = user.role || '';
            const userId = user.id || null;
            let depts = [];
            if (role === 'contributeur_qualite_bpf') depts = ['QC', 'QA', 'QUALITE', 'ASSURANCE_QUALITE', 'CONTROLE_QUALITE'];
            else if (role === 'responsable_affaires_reglementaires') depts = ['RA', 'REG', 'AFFAIRES_REGLEMENTAIRES', 'DIRECTION_TECHNIQUE', 'DT'];
            else if (role === 'contributeur_rd_production') depts = ['RD', 'PROD', 'PRODUCTION', 'PRODUCTION_RD'];
            else if (role === 'directeur_technique') depts = ['DT', 'DIRECTION_TECHNIQUE', 'RA', 'AFFAIRES_REGLEMENTAIRES', 'QA', 'QC'];
            return { role, depts, isDT: role === 'directeur_technique', userId, user };
        }

        function isItemUserAction(it, userCtx) {
            if (!userCtx || !userCtx.user) return false;
            const uid = userCtx.userId;
            const uLastName = (userCtx.user.last_name || '').toLowerCase();
            // 1. Verrouillé par l'utilisateur connecté (Check-out actif)
            if (it.is_locked) {
                if (it.locked_by && uid && it.locked_by === uid) return true;
                if (it.locked_by_name && uLastName && it.locked_by_name.toLowerCase().includes(uLastName)) return true;
            }
            // 2. Assigné spécifiquement et NOMINATIVEMENT à cet utilisateur
            if (it.workflow_status !== 'approved_sealed') {
                if (it.assigned_user_id && uid && it.assigned_user_id === uid) return true;
                // 3. Tâche de pôle expressément confiée par la hiérarchie (mission active avec échéance planifiée)
                if (!it.assigned_user_id && isItemUserDept(it, userCtx) && (it.due_date || it.assigned_at) && !it.is_locked) {
                    return true;
                }
            }
            // 3. Directeur Technique : visas/signatures à apposer
            if (userCtx.isDT) {
                if (it.workflow_status === 'pending_approval') return true;
                if (it.requirement_level === 'E' && ['1.A.7', '1.A.8'].includes(it.item_code) && it.workflow_status !== 'approved_sealed') return true;
            }
            // 4. Checker : en attente de revue Qualité (under_review) si l'utilisateur est habilité et n'est pas le maker (SoD)
            if (it.workflow_status === 'under_review') {
                const isMaker = (it.maker_user_id && uid && it.maker_user_id === uid) || 
                                (it.maker_user_name && uLastName && it.maker_user_name.toLowerCase().includes(uLastName));
                if (!isMaker && (userCtx.isDT || isItemUserDept(it, userCtx))) return true;
            }
            return false;
        }

        function isItemUserDept(it, userCtx) {
            if (!userCtx || !userCtx.user) return true;
            if (userCtx.isDT) return true;
            const d = (it.assigned_department || '').toUpperCase().trim();
            if (d && userCtx.depts) {
                if (userCtx.depts.includes(d)) return true;
                if (d === 'RA' && userCtx.depts.some(x => x.includes('REG') || x === 'RA')) return true;
                if ((d === 'QC' || d === 'QA') && userCtx.depts.some(x => x.includes('QUAL') || x === 'QC' || x === 'QA')) return true;
                if ((d === 'RD' || d === 'PROD') && userCtx.depts.some(x => x === 'RD' || x === 'PROD')) return true;
            }
            if (userCtx.role === 'contributeur_qualite_bpf' && (it.module_number === 3 || d === 'QC' || d === 'QA')) return true;
            if (userCtx.role === 'responsable_affaires_reglementaires' && (it.module_number === 1 || it.module_number === 2 || d === 'RA')) return true;
            if (userCtx.role === 'contributeur_rd_production' && (it.module_number === 3 || d === 'PROD' || d === 'RD')) return true;
            return false;
        }

        function setDossierViewMode(mode) {
            currentDossierViewMode = mode;
            currentDossierViewModeManual = true;
            if (currentDossierDetail) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                renderDossierTableRows(items);
                document.querySelectorAll('.btn-focus-mode').forEach(btn => {
                    if (btn.getAttribute('data-mode') === mode) {
                        btn.classList.add('active');
                    } else {
                        btn.classList.remove('active');
                    }
                });
            }
        }
        window.setDossierViewMode = setDossierViewMode;


        function formatFileSize(bytes) {
            if (!bytes || bytes === 0) return '0 B';
            const k = 1024;
            const sizes = ['B', 'Ko', 'Mo', 'Go'];
            const i = Math.floor(Math.log(bytes) / Math.log(k));
            return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
        }

        function getItemSectionInfo(item) {
            const code = (item && item.item_code) ? item.item_code.trim() : '';
            if (code.startsWith('1.A')) return { key: '1.A', title: '1.A Renseignements Administratifs & Demandeur', order: 10 };
            if (code.startsWith('1.H')) return { key: '1.H', title: '1.H Données Fabricants & Certificats BPF', order: 20 };
            if (code.startsWith('1.M')) return { key: '1.M', title: '1.M Informations sur le Produit & Échantillons', order: 30 };
            if (code.startsWith('1.P')) return { key: '1.P', title: '1.P Documents Spécifiques & Prix Réglementé', order: 40 };
            if (code.startsWith('2.')) return { key: '2.S', title: 'Module 2 : Résumés CTD & Overviews Réglementaires', order: 50 };
            if (code.startsWith('3.2.S')) return { key: '3.2.S', title: '3.2.S Substance Active (API / Principe Actif)', order: 60 };
            if (code.startsWith('3.2.P')) return { key: '3.2.P', title: '3.2.P Produit Fini (Drug Product)', order: 70 };
            if (code.startsWith('3.2.A')) return { key: '3.2.A', title: '3.2.A Installations & Équipements', order: 80 };
            if (code.startsWith('3.2.R')) return { key: '3.2.R', title: '3.2.R Documents Régionaux Qualité', order: 90 };
            if (code.startsWith('3.')) return { key: '3.X', title: 'Module 3 : Qualité CMC', order: 95 };
            if (code.startsWith('4.')) return { key: '4.X', title: 'Module 4 : Rapports d\'Études Non-Cliniques', order: 100 };
            if (code.startsWith('5.')) return { key: '5.X', title: 'Module 5 : Rapports d\'Études Cliniques & BE', order: 110 };
            if (code.startsWith('DM.A')) return { key: 'DM.A', title: 'DM.A Dossier Administratif & Statutaire', order: 200 };
            if (code.startsWith('DM.Q')) return { key: 'DM.Q', title: 'DM.Q Système Qualité (SMQ) ISO 13485', order: 210 };
            if (code.startsWith('DM.T')) return { key: 'DM.T', title: 'DM.T Dossier Technique & Stabilité DM', order: 220 };
            if (code.startsWith('DM.S')) return { key: 'DM.S', title: 'DM.S Stérilisation & Biocompatibilité (ISO 10993)', order: 230 };
            if (code.startsWith('DM.I')) return { key: 'DM.I', title: 'DM.I Étiquetage, Notice & Informations Fabricant', order: 240 };
            if (code.startsWith('DM.C')) return { key: 'DM.C', title: 'DM.C Évaluation Clinique & Performances', order: 245 };
            if (code.startsWith('DM.L')) return { key: 'DM.L', title: 'DM.L Fabrication Locale & Dossier Industriel', order: 248 };
            if (code.startsWith('CLF.')) return { key: 'CLF', title: 'CLF Demande de Classification Produit (Note ANPP 41-2026)', order: 250 };
            return { key: 'AUTRE', title: 'Autres exigences réglementaires', order: 999 };
        }

        let allDossiersCache = [];

        function getDossierCriticalityScore(d) {
            const sp = d.smart_planning_summary;
            if (!sp) return 0;
            const isOverdue = sp.days_to_target_deposit !== undefined && sp.days_to_target_deposit < 0;
            const isFatal = sp.overall_health === 'FATAL_BLOCK';
            const isCriticalDelay = sp.overall_health === 'CRITICAL_DELAY';
            if (isOverdue || isFatal) return 3;
            if (isCriticalDelay) return 2;
            return 0; // Dossier sans date critique ou dépassée (contour simple)
        }

        async function loadDossiers(procFilter = '') {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            currentDossierFilterProc = procFilter;
            const treeRoot = document.getElementById("tree-root");
            if (treeRoot && currentDomain === 'ctd') {
                treeRoot.innerHTML = `<div style="padding:20px; text-align:center; color:var(--text-muted); font-size:12px;">Chargement des dossiers ANPP...</div>`;
            }

            let url = '/api/v1/dossiers';
            if (procFilter && procFilter !== 'CRITICAL') url += `?procedure_code=${encodeURIComponent(procFilter)}`;

            try {
                const res = await fetch(url);
                if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
                if (res.status === 401) {
                    handleAuthExpired();
                    return;
                }
                if (!res.ok) throw new Error("HTTP " + res.status);
                const data = await res.json();
                if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
                let fetchedDossiers = data.dossiers || [];

                if (procFilter === '' || allDossiersCache.length === 0) {
                    if (procFilter === '') allDossiersCache = fetchedDossiers;
                }

                if (procFilter === 'CRITICAL') {
                    fetchedDossiers = (allDossiersCache.length > 0 ? allDossiersCache : fetchedDossiers).filter(d => {
                        const sp = d.smart_planning_summary;
                        if (!sp) return false;
                        const isOverdue = sp.days_to_target_deposit !== undefined && sp.days_to_target_deposit < 0;
                        const isFatal = sp.overall_health === 'FATAL_BLOCK';
                        const isCriticalDelay = sp.overall_health === 'CRITICAL_DELAY';
                        return isOverdue || isFatal || isCriticalDelay;
                    });
                }

                // Ordonnancement automatique : placer les dossiers en alerte/rupture calendaire en tête de liste
                fetchedDossiers.sort((a, b) => {
                    const scoreA = getDossierCriticalityScore(a);
                    const scoreB = getDossierCriticalityScore(b);
                    if (scoreA !== scoreB) return scoreB - scoreA;
                    return (b.created_at || '').localeCompare(a.created_at || '');
                });

                currentDossiers = fetchedDossiers;

                if (currentDossiers.length > 0) {
                    const exists = currentDossiers.some(d => d.id === selectedDossierId);
                    if (!exists) {
                        selectedDossierId = currentDossiers[0].id;
                    }
                    expandedDossierTreeIds.add(selectedDossierId);
                    if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
                    renderDossiersTree();
                    await selectDossier(selectedDossierId);
                } else {
                    selectedDossierId = null;
                    currentDossierDetail = null;
                    if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
                    renderDossiersTree();
                    renderEmptyDossierView();
                }
            } catch (err) {
                if (treeRoot && currentDomain === 'ctd') {
                    treeRoot.innerHTML = `<div style="padding:20px; text-align:center; color:var(--accent-red); font-size:12px;">Erreur de chargement : ${err.message}</div>`;
                }
            }
        }

        function toggleDossierTreeItem(event, dossierId) {
            if (event) event.stopPropagation();
            if (expandedDossierTreeIds.has(dossierId)) {
                expandedDossierTreeIds.delete(dossierId);
            } else {
                expandedDossierTreeIds.add(dossierId);
            }
            renderDossiersTree();
        }

        function renderDossiersTree() {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const container = document.getElementById("tree-root");
            if (!container) return;

            const isConsultant = typeof hasRole === 'function' && hasRole('consultant_externe', 'consultant_cro_externe');

            const dossiersPool = (allDossiersCache && allDossiersCache.length > 0) ? allDossiersCache : currentDossiers;
            const criticalCount = dossiersPool.filter(d => {
                const sp = d.smart_planning_summary;
                if (!sp) return false;
                const isOverdue = sp.days_to_target_deposit !== undefined && sp.days_to_target_deposit < 0;
                const isFatal = sp.overall_health === 'FATAL_BLOCK';
                const isCriticalDelay = sp.overall_health === 'CRITICAL_DELAY';
                return isOverdue || isFatal || isCriticalDelay;
            }).length;

            const isInspectorRole = typeof hasRole === 'function' && hasRole('auditeur_inspecteur');
            const canCreateDossier = !isConsultant && !isInspectorRole && (typeof hasPermission !== 'function' || hasPermission('DOSSIER_CREATE'));
            let html = `
                <div style="padding:10px; border-bottom:1px solid var(--border-color); display:flex; flex-direction:column; gap:8px;">
                    ${isConsultant ? `
                        <div style="background:rgba(2,132,199,0.08); border:1px solid #0284c7; border-radius:4px; padding:6px 8px; font-size:10px; color:#0369a1; line-height:1.4;">
                            <strong>🤝 Accès Invité Cloisonné (CRO) :</strong><br>
                            Seul le dossier d'expertise contractuellement assigné est affiché ci-dessous (Cloisonnement Réglementaire).
                        </div>
                    ` : isInspectorRole ? `
                        <div style="background:rgba(124,58,237,0.08); border:1px solid #7c3aed; border-radius:4px; padding:6px 8px; font-size:10px; color:#5b21b6; line-height:1.4;">
                            <strong>🏛️ Mode Inspecteur ANPP (Lecture Seule) :</strong><br>
                            Seuls les dossiers CTD activés dans votre Salle d'Inspection active sont affichés.
                        </div>
                    ` : canCreateDossier ? `
                        <button class="btn-pill" data-perm="DOSSIER_CREATE" style="width:100%; background:var(--accent-blue); color:white; border:none; justify-content:center; font-weight:600;" onclick="openNewDossierModal()">
                            ➕ Nouveau Dossier ANPP
                        </button>
                    ` : ``}
                    <div style="display:flex; gap:6px; overflow-x:auto; padding-bottom:4px; -webkit-overflow-scrolling:touch;">
                        <button class="btn-pill ${currentDossierFilterProc === '' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('')">Tous (${dossiersPool.length})</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'CRITICAL' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0; ${criticalCount > 0 ? (currentDossierFilterProc === 'CRITICAL' ? 'background:#dc2626; color:white;' : 'background:rgba(239,68,68,0.12); color:#dc2626; border:1px solid rgba(239,68,68,0.3);') : ''}" onclick="loadDossiers('CRITICAL')" title="Filtrer les dossiers en rupture calendaire ou étape critique">🚨 Alertes (${criticalCount})</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'NI' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('NI')">NI</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'NF' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('NF')">NF</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'RI' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('RI')">RI/RF</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'HOMOLOG_DM' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('HOMOLOG_DM')">DM</button>
                        <button class="btn-pill ${currentDossierFilterProc === 'CLASSIF_PRODUIT' ? 'active' : ''}" style="height:26px; font-size:11px; font-weight:700; padding:2px 8px; flex-shrink:0;" onclick="loadDossiers('CLASSIF_PRODUIT')" title="Demandes de classification produit (Note ANPP n° 41-2026)">Classif. 41-2026</button>
                    </div>
                </div>
                <div style="padding:8px; overflow-y:auto; flex:1;">
            `;

            if (currentDossiers.length === 0) {
                html += `<div style="padding:20px; text-align:center; color:var(--text-muted); font-size:11px;">Aucun dossier trouvé dans cette sélection.</div>`;
            } else {
                currentDossiers.forEach(d => {
                    const isSel = d.id === selectedDossierId;
                    const isExp = expandedDossierTreeIds.has(d.id);
                    const pCode = (d.procedure_code || 'NI').toLowerCase();
                    const pBadgeClass = `badge-proc badge-proc-${pCode}`;
                    
                    let prodName = "Produit non lié";
                    if (d.medicine && d.medicine.brand_name_fr) {
                        prodName = escapeHTML(d.medicine.brand_name_fr);
                    } else if (d.medical_device && d.medical_device.commercial_name_fr) {
                        prodName = escapeHTML(d.medical_device.commercial_name_fr);
                    }

                    const pct = d.completeness_percent || 0;
                    let gaugeClass = "low";
                    if (pct >= 100) gaugeClass = "high";
                    else if (pct >= 50) gaugeClass = "mid";

                    let statusLabel = formatDossierStatusBadge(d.status);

                    const sp = d.smart_planning_summary;
                    const isOverdue = sp && (sp.days_to_target_deposit !== undefined && sp.days_to_target_deposit < 0);
                    const isFatal = sp && sp.overall_health === 'FATAL_BLOCK';
                    const isCriticalDelay = sp && sp.overall_health === 'CRITICAL_DELAY';
                    const hasCriticalOrOverdueDate = isOverdue || isFatal || isCriticalDelay;

                    let cardBorderClass = 'tree-dossier-simple';
                    let cardCustomStyle = 'border: 1px solid var(--border-color) !important; border-left: 1px solid var(--border-color) !important; background: var(--bg-surface) !important;';
                    let healthBadgeHTML = '';
                    let jalonAlertHTML = '';

                    if (hasCriticalOrOverdueDate) {
                        if (isFatal || isOverdue) {
                            cardBorderClass = 'critical-fatal';
                            cardCustomStyle = 'border-left: 4.5px solid #dc2626 !important; background: rgba(239,68,68,0.03);';
                            healthBadgeHTML = `<span style="font-size:9px; font-weight:800; background:#fef2f2; color:#b91c1c; border:1px solid #fecaca; padding:1px 5px; border-radius:3px; display:inline-flex; align-items:center; gap:3px;" title="Rupture calendaire sur jalon incompressible ANPP">🚨 ${isOverdue ? 'Dépassé' : 'Rupture'}</span>`;
                        } else if (isCriticalDelay) {
                            cardBorderClass = 'critical-delay';
                            cardCustomStyle = 'border-left: 4.5px solid #ea580c !important; background: rgba(234,88,12,0.03);';
                            healthBadgeHTML = `<span style="font-size:9px; font-weight:800; background:#fff7ed; color:#c2410c; border:1px solid #fed7aa; padding:1px 5px; border-radius:3px; display:inline-flex; align-items:center; gap:3px;" title="Retard critique sur le chemin critique">⚠️ Retard</span>`;
                        }

                        if (sp && sp.active_critical_milestone_name) {
                            jalonAlertHTML = `
                                <div style="font-size:9.5px; color:#b91c1c; background:rgba(239,68,68,0.08); border:1px solid rgba(239,68,68,0.2); padding:2px 6px; border-radius:3px; font-weight:600; margin-top:3px; display:flex; align-items:center; gap:4px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;" title="Étape critique bloquante : ${escapeHTML(sp.active_critical_milestone_name)}">
                                    <span style="flex-shrink:0;">⏳</span>
                                    <span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">Étape critique : <strong>${escapeHTML(sp.active_critical_milestone_name)}</strong></span>
                                </div>
                            `;
                        }
                    } else {
                        // Pour les dossiers sans date critique ou dépassée : contour simple, sobre et épuré
                        cardBorderClass = 'tree-dossier-simple';
                        cardCustomStyle = 'border: 1px solid var(--border-color) !important; border-left: 1px solid var(--border-color) !important; background: var(--bg-surface) !important;';
                        healthBadgeHTML = '';
                        jalonAlertHTML = '';
                    }

                    html += `
                        <div class="tree-dossier-root ${isSel ? 'selected' : ''} ${isExp ? 'expanded' : ''} ${cardBorderClass}" id="tree-dossier-${d.id}" style="${cardCustomStyle}">
                            <div class="tree-dossier-header" onclick="selectDossier('${d.id}')">
                                <div class="tree-dossier-toprow" style="display:flex; justify-content:space-between; align-items:center; gap:6px;">
                                    <div class="tree-dossier-code" style="display:flex; align-items:center; gap:5px; flex-wrap:nowrap; overflow:hidden; white-space:nowrap;">
                                        <span onclick="toggleDossierTreeItem(event, '${d.id}')" style="cursor:pointer; display:inline-block; width:14px; text-align:center; color:var(--text-dim); flex-shrink:0;" title="${isExp ? 'Replier l\'arbre' : 'Déplier l\'arbre'}">${isExp ? '▼' : '▶'}</span>
                                        <span class="${pBadgeClass}" style="flex-shrink:0;">${escapeHTML(d.procedure_code)}</span>
                                        <span style="font-weight:700; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">${escapeHTML(d.dossier_code)}</span>
                                        ${healthBadgeHTML}
                                    </div>
                                    <div style="display:flex; align-items:center; gap:5px; flex-shrink:0; white-space:nowrap;">
                                        ${sp && sp.days_to_target_deposit !== undefined ? `
                                            <span style="font-size:9.5px; font-weight:700; color:${hasCriticalOrOverdueDate ? '#dc2626' : 'var(--text-dim)'};" title="Délai par rapport à la date butoir">
                                                ${sp.days_to_target_deposit >= 0 ? `J-${sp.days_to_target_deposit}` : `+${Math.abs(sp.days_to_target_deposit)}j`}
                                            </span>
                                        ` : ''}
                                        ${statusLabel}
                                    </div>
                                </div>
                                <div class="tree-dossier-product" title="${prodName}">
                                    ${prodName}
                                </div>
                                ${jalonAlertHTML}
                                <div style="display:flex; justify-content:space-between; font-size:10px; color:var(--text-dim); margin-top:2px;">
                                    <span>Complétude</span>
                                    <strong style="color:var(--text-main);">${pct}%</strong>
                                </div>
                                <div class="kpi-gauge-bar" style="margin-top:2px; height:4px;">
                                    <div class="kpi-gauge-fill ${gaugeClass}" style="width:${pct}%;"></div>
                                </div>
                            </div>
                            <div class="tree-dossier-branches">
                                ${renderTreeBranchesForDossier(d)}
                            </div>
                        </div>
                    `;
                });
            }

            html += `</div>`;
            container.innerHTML = html;
        }

        function renderTreeBranchesForDossier(d) {
            const isMedicine = d.product_type === 'medicament';
            const isSelDossier = d.id === selectedDossierId;
            const items = (isSelDossier && currentDossierDetail && currentDossierDetail.items) ? currentDossierDetail.items : (d.items || []);

            // Calcul des ratios avec pastille haute visibilité
            function getCounts(modNum, subCode) {
                if (!items || items.length === 0) return '';
                let subset = items;
                if (modNum !== null) subset = subset.filter(it => it.module_number === modNum);
                if (subCode) subset = subset.filter(it => (it.item_code || '').startsWith(subCode));
                const total = subset.length;
                if (total === 0) return '';
                const linked = subset.filter(it => it.ged_document_id).length;
                const isComplete = linked === total && total > 0;
                return ` <span class="tree-count-pill ${isComplete ? 'complete' : ''}">${linked}/${total}</span>`;
            }

            let branchesHTML = '';

            if (isMedicine) {
                const isMod1Active = isSelDossier && (currentDossierModuleFilter === 1 || currentDossierModuleFilter === '1');
                const isMod2Active = isSelDossier && (currentDossierModuleFilter === 2 || currentDossierModuleFilter === '2');
                const isMod3Active = isSelDossier && (currentDossierModuleFilter === 3 || currentDossierModuleFilter === '3');
                const isMod4Active = isSelDossier && (currentDossierModuleFilter === 4 || currentDossierModuleFilter === '4');
                const isMod5Active = isSelDossier && (currentDossierModuleFilter === 5 || currentDossierModuleFilter === '5');

                branchesHTML += `
                    <div class="tree-module-item ${isMod1Active && currentDossierSubModuleFilter === 'all' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 1, 'all')">
                        <span>📁 M1 : Spécificités Algérie</span>
                        ${getCounts(1, '')}
                    </div>
                    <div class="tree-submodule-item ${isMod1Active && currentDossierSubModuleFilter === '1.A' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 1, '1.A')">
                        <span>└ 1.A Demandeur &amp; Admin</span>
                        ${getCounts(1, '1.A')}
                    </div>
                    <div class="tree-submodule-item ${isMod1Active && currentDossierSubModuleFilter === '1.H' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 1, '1.H')">
                        <span>└ 1.H Fabricant &amp; BPF</span>
                        ${getCounts(1, '1.H')}
                    </div>
                    <div class="tree-submodule-item ${isMod1Active && currentDossierSubModuleFilter === '1.M' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 1, '1.M')">
                        <span>└ 1.M Info Produit &amp; Éch.</span>
                        ${getCounts(1, '1.M')}
                    </div>
                    <div class="tree-submodule-item ${isMod1Active && currentDossierSubModuleFilter === '1.P' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 1, '1.P')">
                        <span>└ 1.P Docs Spécifiques Algérie</span>
                        ${getCounts(1, '1.P')}
                    </div>

                    <div class="tree-module-item ${isMod2Active ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 2, 'all')">
                        <span>📁 M2 : Résumés CTD</span>
                        ${getCounts(2, '')}
                    </div>

                    <div class="tree-module-item ${isMod3Active && currentDossierSubModuleFilter === 'all' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 3, 'all')">
                        <span>📁 M3 : Qualité CMC</span>
                        ${getCounts(3, '')}
                    </div>
                    <div class="tree-submodule-item ${isMod3Active && currentDossierSubModuleFilter === '3.2.S' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 3, '3.2.S')">
                        <span>└ 3.2.S Substance Active (API)</span>
                        ${getCounts(3, '3.2.S')}
                    </div>
                    <div class="tree-submodule-item ${isMod3Active && currentDossierSubModuleFilter === '3.2.P' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 3, '3.2.P')">
                        <span>└ 3.2.P Produit Fini</span>
                        ${getCounts(3, '3.2.P')}
                    </div>

                    <div class="tree-module-item ${isMod4Active ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 4, 'all')">
                        <span>📁 M4 : Non-Clinique</span>
                        ${getCounts(4, '')}
                    </div>

                    <div class="tree-module-item ${isMod5Active ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 5, 'all')">
                        <span>📁 M5 : Clinique &amp; BE</span>
                        ${getCounts(5, '')}
                    </div>
                `;
            } else if (d.procedure_code === 'CLASSIF_PRODUIT') {
                const isClfActive = isSelDossier && (currentDossierModuleFilter === 0 || currentDossierModuleFilter === '0' || currentDossierModuleFilter === 'all');
                branchesHTML += `
                    <div class="tree-module-item ${isClfActive && currentDossierSubModuleFilter === 'all' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'all')">
                        <span>📁 Classification Note 41-2026</span>
                        ${getCounts(0, '')}
                    </div>
                    <div class="tree-submodule-item ${isClfActive && currentDossierSubModuleFilter === 'CLF.' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'CLF.')">
                        <span>└ CLF Pièces Note 41-2026</span>
                        ${getCounts(0, 'CLF.')}
                    </div>
                `;
            } else {
                const isDMActive = isSelDossier && (currentDossierModuleFilter === 0 || currentDossierModuleFilter === '0' || currentDossierModuleFilter === 'all');
                const hasDML = items.some(it => (it.item_code || '').startsWith('DM.L'));
                const hasDMC = items.some(it => (it.item_code || '').startsWith('DM.C'));
                branchesHTML += `
                    <div class="tree-module-item ${isDMActive && currentDossierSubModuleFilter === 'all' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'all')">
                        <span>📁 Homologation DM</span>
                        ${getCounts(0, '')}
                    </div>
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.A' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.A')">
                        <span>└ DM.A Administratif</span>
                        ${getCounts(0, 'DM.A')}
                    </div>
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.Q' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.Q')">
                        <span>└ DM.Q SMQ ISO 13485</span>
                        ${getCounts(0, 'DM.Q')}
                    </div>
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.T' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.T')">
                        <span>└ DM.T Dossier Technique</span>
                        ${getCounts(0, 'DM.T')}
                    </div>
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.S' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.S')">
                        <span>└ DM.S Stérilisation &amp; Bio</span>
                        ${getCounts(0, 'DM.S')}
                    </div>
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.I' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.I')">
                        <span>└ DM.I Étiquetage &amp; IFU</span>
                        ${getCounts(0, 'DM.I')}
                    </div>
                    ${hasDMC ? `
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.C' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.C')">
                        <span>└ DM.C Éval. Clinique</span>
                        ${getCounts(0, 'DM.C')}
                    </div>` : ''}
                    ${hasDML ? `
                    <div class="tree-submodule-item ${isDMActive && currentDossierSubModuleFilter === 'DM.L' ? 'active' : ''}" onclick="selectDossierModuleTree('${d.id}', 0, 'DM.L')">
                        <span>└ DM.L Fabrication Locale</span>
                        ${getCounts(0, 'DM.L')}
                    </div>` : ''}
                `;
            }

            return branchesHTML;
        }

        async function selectDossierModuleTree(dossierId, modNumber, subModCode = 'all') {
            currentDossierModuleFilter = modNumber;
            currentDossierSubModuleFilter = subModCode;

            if (selectedDossierId !== dossierId) {
                await selectDossier(dossierId);
            } else {
                renderDossiersTree();
                if (currentDossierDetail) {
                    renderDossierCenterView(currentDossierDetail);
                }
            }
        }

        // Navigation universelle vers un dossier et un module CTD spécifique
        async function openDossierModule(dossierHint, modNumber = 1) {
            if (typeof closeAllModals === 'function') closeAllModals();
            if (typeof closeModal === 'function') closeModal('modal-alerts');

            // 1. Définir le module cible avant tout
            currentDossierModuleFilter = modNumber;
            currentDossierSubModuleFilter = 'all';

            // 2. Basculer vers le domaine CTD
            if (typeof switchDomainModule === 'function') {
                switchDomainModule('ctd');
            }

            // 3. Charger ou trouver le dossier
            try {
                let dossiersList = currentDossiers;
                if (!dossiersList || dossiersList.length === 0) {
                    const res = await fetch('/api/v1/dossiers');
                    if (res.ok) {
                        const data = await res.json();
                        dossiersList = data.dossiers || [];
                        currentDossiers = dossiersList;
                    }
                }

                let target = null;
                if (dossierHint && dossiersList && dossiersList.length > 0) {
                    const hintLower = String(dossierHint).toLowerCase();
                    target = dossiersList.find(d => 
                        (d.dossier_code && d.dossier_code.toLowerCase().includes(hintLower)) ||
                        (d.internal_reference && d.internal_reference.toLowerCase().includes(hintLower)) ||
                        (d.medicine && d.medicine.brand_name_fr && d.medicine.brand_name_fr.toLowerCase().includes(hintLower)) ||
                        (d.medicine && d.medicine.dci_fr && d.medicine.dci_fr.toLowerCase().includes(hintLower)) ||
                        (d.medical_device && d.medical_device.commercial_name_fr && d.medical_device.commercial_name_fr.toLowerCase().includes(hintLower))
                    );
                }

                if (!target && dossiersList && dossiersList.length > 0) {
                    target = dossiersList[0];
                }

                if (target) {
                    selectedDossierId = target.id;
                    expandedDossierTreeIds.add(target.id);
                    await selectDossier(target.id);
                    currentDossierModuleFilter = modNumber;
                    currentDossierSubModuleFilter = 'all';
                    if (currentDossierDetail) {
                        renderDossierCenterView(currentDossierDetail);
                    }
                }
            } catch(err) {
                console.error("Erreur openDossierModule:", err);
            }
        }
        window.openDossierModule = openDossierModule;

        function formatDossierStatusBadge(st) {
            switch(st) {
                case 'brouillon':
                    return '<span class="status-tag" style="background:rgba(148,163,184,0.15); color:#94a3b8;">BROUILLON</span>';
                case 'en_preparation':
                    return '<span class="status-tag status-rev">EN PRÉPARATION</span>';
                case 'en_revue':
                    return '<span class="status-tag" style="background:rgba(245,158,11,0.15); color:#f59e0b;">EN REVUE</span>';
                case 'valide_interne':
                    return '<span class="status-tag" style="background:rgba(16,185,129,0.15); color:#10b981; border:1px solid rgba(16,185,129,0.3);">✅ VALIDÉ PDT</span>';
                case 'depose_anpp':
                    return '<span class="status-tag status-ok">🏛️ DÉPOSÉ ANPP</span>';
                case 'approuve_anpp':
                    return '<span class="status-tag" style="background:rgba(2,132,199,0.15); color:#0284c7; border:1px solid rgba(2,132,199,0.3);">DECISION ENREGISTRÉ</span>';
                case 'rejete_anpp':
                    return '<span class="status-tag status-rej">REFUSÉ ANPP</span>';
                default:
                    return `<span class="status-tag">${st || 'INCONNU'}</span>`;
            }
        }

        // Cache mémoire session pour bascule instantanée (0ms) entre dossiers
        const dossierDetailCache = new Map();

        function invalidateDossierCache(id) {
            if (id) {
                dossierDetailCache.delete(id);
            } else {
                dossierDetailCache.clear();
            }
        }
        window.invalidateDossierCache = invalidateDossierCache;

        function updateTreeSelection(selectedId) {
            document.querySelectorAll('.tree-dossier-root').forEach(el => {
                const isCurrent = el.id === `tree-dossier-${selectedId}`;
                el.classList.toggle('selected', isCurrent);
                if (isCurrent) {
                    el.classList.add('expanded');
                    const arrow = el.querySelector('.tree-dossier-code span[onclick*="toggleDossierTreeItem"]');
                    if (arrow && arrow.innerText.includes('▶')) arrow.innerText = '▼';
                }
            });
        }

        function updateTreeBranchCounts(dossier) {
            if (!dossier) return;
            const root = document.getElementById(`tree-dossier-${dossier.id}`);
            if (!root) return;
            const branches = root.querySelector('.tree-dossier-branches');
            if (branches) {
                branches.innerHTML = renderTreeBranchesForDossier(dossier);
            }
        }

        function updateDossierBreadcrumbs(dossier) {
            if (!dossier || (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd')) return;
            const bcRoot = document.getElementById("bc-root");
            if (bcRoot) bcRoot.innerText = "DOSSIERS_ANPP";
            const bcSec = document.getElementById("bc-sec");
            if (bcSec) bcSec.innerText = dossier.procedure_code || "PROC";
            const bcProd = document.getElementById("bc-prod");
            if (bcProd) bcProd.innerText = dossier.dossier_code;
            
            let prodTitle = "Produit";
            if (dossier.medicine) {
                prodTitle = dossier.medicine.brand_name_fr;
            } else if (dossier.medical_device) {
                prodTitle = dossier.medical_device.commercial_name_fr;
            }
            const bcMod = document.getElementById("bc-mod");
            if (bcMod) bcMod.innerText = prodTitle;
        }

        function updateToolbarKPIs(dossier) {
            if (!dossier || (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd')) return;
            const kpiEl = document.getElementById("kpi-dossier-completeness");
            if (kpiEl) {
                kpiEl.innerText = `${dossier.completeness_percent}%`;
                kpiEl.style.color = dossier.completeness_percent === 100 ? 'var(--accent-emerald)' : 'var(--accent-blue)';
            }

            const btnSignPDT = document.getElementById("tb-btn-sign-pdt");
            if (btnSignPDT) {
                if (dossier.pdt_signed_at) {
                    btnSignPDT.innerHTML = "✅ Visa PDT Apposé";
                    btnSignPDT.style.background = "rgba(16,185,129,0.15)";
                    btnSignPDT.style.color = "var(--accent-emerald)";
                    btnSignPDT.style.borderColor = "rgba(16,185,129,0.4)";
                    btnSignPDT.disabled = true;
                } else if (dossier.completeness_percent === 100) {
                    btnSignPDT.innerHTML = "✍️ Visa PDT (100%)";
                    btnSignPDT.style.background = "var(--accent-emerald)";
                    btnSignPDT.style.color = "white";
                    btnSignPDT.style.border = "none";
                    btnSignPDT.disabled = false;
                } else {
                    btnSignPDT.innerHTML = "✍️ Visa PDT (Incomplet)";
                    btnSignPDT.style.background = "transparent";
                    btnSignPDT.style.color = "var(--text-muted)";
                    btnSignPDT.disabled = false;
                }
            }
        }

        function renderGatingSummaryHTML(summary) {
            if (!summary) return '';
            return `
                <div style="margin-top:8px; background:linear-gradient(135deg, rgba(37,99,235,0.08), rgba(126,34,206,0.08)); border:1px solid rgba(37,99,235,0.25); border-radius:6px; padding:8px 12px; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
                    <div style="display:flex; align-items:center; gap:8px; flex-wrap:wrap;">
                        <span style="font-size:14px;">🧭</span>
                        <span style="font-size:11px; font-weight:800; color:var(--text-main); text-transform:uppercase; letter-spacing:0.5px;">Chemin Critique CTD :</span>
                        <span style="background:var(--accent-blue); color:white; font-size:10.5px; font-weight:800; padding:2px 8px; border-radius:12px;">Phase ${summary.active_phase} / 5</span>
                        <span style="font-size:12px; font-weight:700; color:var(--text-main);">${escapeHTML(summary.active_phase_name)}</span>
                    </div>
                    <div>
                        ${summary.blocked_count === 0 ? `
                            <span class="status-tag status-ok" style="font-size:10px; padding:2px 8px;">✅ Aucun verrou bloquant</span>
                        ` : `
                            <button class="btn-pill" style="font-size:10.5px; padding:2px 8px; background:rgba(239,68,68,0.15); color:#dc2626; border:1px solid #f87171; font-weight:700; cursor:pointer;" onclick="showDossierGatingSummaryModal()">
                                🔒 ${summary.blocked_count} Section(s) Verrouillée(s) (Consulter)
                            </button>
                        `}
                    </div>
                </div>
            `;
        }

        function renderPaymentSlipsSectionHTML(dossierId) {
            if (typeof currentDossierPaymentSlips === 'undefined' || !currentDossierPaymentSlips || currentDossierPaymentSlips.length === 0) {
                return '';
            }
            const dId = dossierId || selectedDossierId || '';
            return `
                <div style="margin-top:8px; background:var(--bg-sub); border:1px solid var(--border-color); border-radius:4px; padding:8px 10px;">
                    <div style="font-size:10.5px; text-transform:uppercase; font-weight:700; color:var(--text-dim); margin-bottom:6px; display:flex; justify-content:space-between; align-items:center;">
                        <span>💰 Bordereaux de Redevances Légales ANPP (${currentDossierPaymentSlips.length})</span>
                        <div style="display:flex; gap:6px;">
                            <button class="btn-pill" style="font-size:10px; padding:2px 8px;" onclick="openGenerateFeeSlipModal('${dId}')">➕ Émettre Bordereau</button>
                            <button class="btn-pill" style="font-size:10px; padding:2px 8px; background:rgba(37,99,235,0.1); color:var(--accent-blue); border:1px solid rgba(37,99,235,0.3); font-weight:700;" onclick="openCostAnalyticsDashboardModal()">📊 Coûts Consolidés</button>
                        </div>
                    </div>
                    <div style="display:flex; flex-direction:column; gap:6px;">
                        ${currentDossierPaymentSlips.map(s => `
                            <div style="display:flex; justify-content:space-between; align-items:center; background:var(--bg-panel); border:1px solid var(--border-color); border-radius:4px; padding:6px 10px; font-size:11px;">
                                <div>
                                    <span class="badge" style="background:var(--accent-blue); color:white; font-weight:700; margin-right:6px;">${s.slip_type}</span>
                                    <strong style="color:var(--text-main); font-family:monospace;">${escapeHTML(s.slip_number)}</strong>
                                    <span style="color:var(--text-dim); margin:0 6px;">|</span>
                                    <strong style="color:var(--accent-emerald);">${typeof formatDZD === 'function' ? formatDZD(s.amount_dzd) : s.amount_dzd + ' DZD'}</strong>
                                    ${s.payment_reference ? `<span style="margin-left:8px; font-size:10px; color:#10b981;">(Quittance : ${escapeHTML(s.payment_reference)})</span>` : ''}
                                </div>
                                <div style="display:flex; gap:6px; align-items:center;">
                                    <span class="badge" style="background:${s.verification_status === 'conforme' ? 'rgba(16,185,129,0.15)' : (s.status === 'paye' || s.status === 'quittance_recue' ? 'rgba(59,130,246,0.15)' : 'rgba(234,179,8,0.15)')}; color:${s.verification_status === 'conforme' ? '#10b981' : (s.status === 'paye' || s.status === 'quittance_recue' ? '#2563eb' : '#b45309')}; font-size:10px;">
                                        ${s.verification_status === 'conforme' ? '✅ 1.A.4 Conforme (Visé DT)' : (s.status === 'paye' || s.status === 'quittance_recue' ? '🏛️ Quittance Enregistrée' : '⏳ Émis (En attente)')}
                                    </span>
                                    <button class="btn-pill" style="font-size:10px; padding:2px 6px;" onclick="openPrintSlipWindow('${s.id}')">🖨️ Imprimer</button>
                                    <button class="btn-pill" style="font-size:10px; padding:2px 6px; background:${s.verification_status === 'conforme' ? 'var(--accent-purple)' : '#10b981'}; color:white; border:none;" onclick="openRecordSlipPaymentModal('${s.id}', '${s.slip_number}', ${s.amount_dzd}, '${dId}')">${s.verification_status === 'conforme' ? '🔍 Consulter 1.A.4' : '🏛️ Contrôle 1.A.4'}</button>
                                </div>
                            </div>
                        `).join('')}
                    </div>
                </div>
            `;
        }

        function updateDossierGatingWidget() {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const el = document.getElementById("dossier-gating-container");
            if (el) {
                el.innerHTML = currentDossierGatingSummary ? renderGatingSummaryHTML(currentDossierGatingSummary) : '';
            }
            applyGatingAnnotationsToTable();
        }

        function updateDossierSmartPlanningWidget() {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const el = document.getElementById("dossier-smart-planning-container");
            if (el) {
                el.innerHTML = currentDossierSmartPlanning ? renderSmartPlanningBanner(currentDossierSmartPlanning) : '';
            }
        }

        function isReadOnlyInspector() {
            return typeof hasRole === 'function' && hasRole('auditeur_inspecteur');
        }

        function updateDossierPaymentsWidget(dossierId) {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const el = document.getElementById("dossier-payments-container");
            if (el) {
                el.innerHTML = isReadOnlyInspector() ? '' : renderPaymentSlipsSectionHTML(dossierId);
            }
        }

        function applyGatingAnnotationsToTable() {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            if (!currentDossierGatingSummary) return;
            const blockedMap = new Set((currentDossierGatingSummary.blocked_items || []).map(b => b.target_item_code));
            const blockingMap = new Map((currentDossierGatingSummary.blocking_prereqs || []).map(p => [p.item_code, p]));

            document.querySelectorAll('#doc-tbody tr[data-item-code]').forEach(tr => {
                const code = tr.getAttribute('data-item-code');
                if (blockedMap.has(code)) {
                    tr.classList.add('row-gating-blocked');
                } else {
                    tr.classList.remove('row-gating-blocked');
                }
                if (blockingMap.has(code)) {
                    tr.classList.add('row-gating-blocking');
                } else {
                    tr.classList.remove('row-gating-blocking');
                }
            });
        }

        async function selectDossier(id, forceReload = false) {
            if (!id || (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd')) return;
            selectedDossierId = id;
            currentDossierViewModeManual = false;
            expandedDossierTreeIds.add(id);

            // Mise à jour visuelle instantanée de la sélection dans la barre latérale sans repeindre tout le DOM
            updateTreeSelection(id);

            if (window.SanadUI ? window.SanadUI.isMobile() : window.innerWidth < 768) {
                toggleMobileTree(false);
            }

            // 1. VÉRIFICATION DU CACHE SESSION POUR RENDU INSTANTANÉ (0 ms)
            const cached = !forceReload ? dossierDetailCache.get(id) : null;
            if (cached) {
                if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
                currentDossierDetail = cached.detail;
                currentDossierGatingSummary = cached.gating;
                currentDossierSmartPlanning = cached.smartPlanning;
                currentDossierPaymentSlips = cached.paymentSlips || [];

                updateDossierBreadcrumbs(currentDossierDetail);
                updateToolbarKPIs(currentDossierDetail);
                renderDossierCenterView(currentDossierDetail);
                updateTreeBranchCounts(currentDossierDetail);

                // Si le cache a moins de 60 secondes, inutile de refaire des requêtes
                if (Date.now() - cached.timestamp < 60000) {
                    return;
                }
            }

            // 2. RETOUR VISUEL IMMÉDIAT SUR LE PANNEAU CENTRAL
            const tableContainer = document.querySelector('.table-container');
            if (!cached && tableContainer) {
                tableContainer.style.opacity = '0.65';
                tableContainer.style.transition = 'opacity 0.12s ease';
            }

            try {
                // 3. APPEL PRINCIPAL UNIQUE POUR LE DOSSIER ET SES ITEMS
                const res = await fetch(`/api/v1/dossiers/${id}`);
                if (!res.ok) throw new Error("HTTP " + res.status);
                currentDossierDetail = await res.json();

                if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;

                // RENDU IMMÉDIAT DU PANNEAU CENTRAL DÈS CET UNIQUE APPEL REÇU !
                if (tableContainer) {
                    tableContainer.style.opacity = '1';
                }
                updateDossierBreadcrumbs(currentDossierDetail);
                updateToolbarKPIs(currentDossierDetail);
                renderDossierCenterView(currentDossierDetail);
                updateTreeBranchCounts(currentDossierDetail);

                // 4. CHARGEMENT EN PARALLÈLE STRICT DES WIDGETS COMPLÉMENTAIRES (Non bloquant pour le tableau)
                const [gatingResult, spResult, slipsResult] = await Promise.allSettled([
                    fetch(`/api/v1/dossiers/${id}/gating-summary`).then(r => r.ok ? r.json() : null),
                    fetch(`/api/v1/dossiers/${id}/smart-planning`).then(r => r.ok ? r.json() : null),
                    (typeof loadDossierPaymentSlips === 'function' ? loadDossierPaymentSlips(id) : Promise.resolve([]))
                ]);

                if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;

                if (gatingResult.status === 'fulfilled' && gatingResult.value) {
                    currentDossierGatingSummary = gatingResult.value.summary || null;
                    updateDossierGatingWidget();
                }
                if (spResult.status === 'fulfilled' && spResult.value) {
                    currentDossierSmartPlanning = spResult.value.planning || null;
                    updateDossierSmartPlanningWidget();
                }
                if (slipsResult.status === 'fulfilled') {
                    updateDossierPaymentsWidget(id);
                }

                // Enregistrement dans le cache session
                dossierDetailCache.set(id, {
                    detail: currentDossierDetail,
                    gating: currentDossierGatingSummary,
                    smartPlanning: currentDossierSmartPlanning,
                    paymentSlips: currentDossierPaymentSlips,
                    timestamp: Date.now()
                });

            } catch(e) {
                console.error("selectDossier error:", e);
                if (tableContainer) tableContainer.style.opacity = '1';
            }
        }

        function handleChecklistSearch(query) {
            currentDossierSearchQuery = (query || '').trim().toLowerCase();
            if (currentDossierDetail) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                renderDossierTableRows(items);
            }
        }

        function setQuickStatusFilter(status) {
            currentDossierStatusFilter = status;
            document.querySelectorAll('.pill-filter').forEach(p => p.classList.remove('active'));
            const activePill = document.getElementById(`pill-filter-${status}`);
            if (activePill) activePill.classList.add('active');

            if (currentDossierDetail) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                renderDossierTableRows(items);
            }
        }

        function toggleSectionCollapse(sectionKey) {
            if (collapsedSections.has(sectionKey)) {
                collapsedSections.delete(sectionKey);
            } else {
                collapsedSections.add(sectionKey);
            }
            if (currentDossierDetail) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                renderDossierTableRows(items);
            }
        }

        function filterDossierModule(mod) {
            currentDossierModuleFilter = mod;
            currentDossierSubModuleFilter = 'all';
            
            document.querySelectorAll('.module-tab-btn').forEach(btn => btn.classList.remove('active'));
            if (event && event.currentTarget) {
                event.currentTarget.classList.add('active');
            }

            renderDossiersTree();
            if (currentDossierDetail) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                renderDossierTableRows(items);
            }
        }

        function renderDossierCenterView(dossier) {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const tableContainer = document.querySelector('.table-container');
            if (!tableContainer) return;

            let prodName = "N/A";
            let prodSub = "";
            let isMedicine = dossier.product_type === 'medicament';

            if (dossier.medicine) {
                prodName = escapeHTML(dossier.medicine.brand_name_fr);
                prodSub = `DCI: <strong>${escapeHTML(dossier.medicine.dci_fr || 'N/A')}</strong> | Dosage: <strong>${escapeHTML(dossier.medicine.dosage_fr || '')}</strong> | Forme: <strong>${escapeHTML(dossier.medicine.pharmaceutical_form_fr || '')}</strong>`;
            } else if (dossier.medical_device) {
                prodName = escapeHTML(dossier.medical_device.commercial_name_fr);
                prodSub = `Classe: <strong>Classe ${escapeHTML(dossier.medical_device.dm_class)}</strong> | Stérile: <strong>${dossier.medical_device.is_sterile ? 'Oui (ISO 11135)' : 'Non'}</strong> | Réf: <strong>${escapeHTML(dossier.medical_device.manufacturer_reference || '')}</strong>`;
            }

            const pCode = (dossier.procedure_code || 'NI').toLowerCase();
            const pBadgeClass = `badge-proc badge-proc-${pCode}`;
            const pct = dossier.completeness_percent || 0;

            const items = dossier.items || dossier.checklist_data || [];
            let totalMandatory = 0;
            let fulfilledMandatory = 0;
            let naItemsCount = 0;
            let expiredMandatoryCount = 0;
            const todayMidnight = new Date();
            todayMidnight.setHours(0, 0, 0, 0);
            items.forEach(it => {
                if (it.requirement_level === 'NA') {
                    naItemsCount++;
                }
                if (it.is_mandatory && it.requirement_level === 'E') {
                    totalMandatory++;
                    if (it.status === 'rattache' || it.status === 'valide_qualite' || it.status === 'approuve_dt') {
                        fulfilledMandatory++;
                    }
                    if (it.ged_document && it.ged_document.expiry_date) {
                        const exp = new Date(it.ged_document.expiry_date);
                        exp.setHours(0, 0, 0, 0);
                        if (!isNaN(exp.getTime()) && exp < todayMidnight) {
                            expiredMandatoryCount++;
                        }
                    }
                }
            });

            // Décompte par module
            const countByModule = {};
            items.forEach(it => {
                const k = it.module_number;
                countByModule[k] = (countByModule[k] || 0) + 1;
            });

            const userCtx = getUserRoleAndDept();
            const myActions = items.filter(it => isItemUserAction(it, userCtx));
            const myDeptItems = items.filter(it => isItemUserDept(it, userCtx));

            if (!currentDossierViewModeManual) {
                if (myActions.length > 0) {
                    currentDossierViewMode = 'my_actions';
                } else if (myDeptItems.length > 0 && !userCtx.isDT) {
                    currentDossierViewMode = 'my_dept';
                } else {
                    currentDossierViewMode = 'all';
                }
            }

            let focusBarHTML = `
                <div class="dossier-focus-bar">
                    <div style="display:flex; align-items:center; gap:8px; flex-wrap:wrap;">
                        <span style="font-size:11px; font-weight:800; color:var(--text-dim); text-transform:uppercase; letter-spacing:0.5px;">🎯 Mode d'Affichage :</span>
                        <div style="display:inline-flex; background:var(--bg-panel); border:1px solid var(--border-color); border-radius:6px; padding:2px; gap:2px;">
                            <button class="btn-focus-mode ${currentDossierViewMode === 'my_actions' ? 'active' : ''}" data-mode="my_actions" onclick="setDossierViewMode('my_actions')">
                                <span>⚡ Mes Actions</span>
                                <span class="btn-focus-badge" style="${myActions.length > 0 ? 'background:var(--accent-red); color:white;' : ''}">${myActions.length}</span>
                            </button>
                            <button class="btn-focus-mode ${currentDossierViewMode === 'my_dept' ? 'active' : ''}" data-mode="my_dept" onclick="setDossierViewMode('my_dept')">
                                <span>🏢 Mon Pôle Métier</span>
                                <span class="btn-focus-badge">${myDeptItems.length}</span>
                            </button>
                            <button class="btn-focus-mode ${currentDossierViewMode === 'all' ? 'active' : ''}" data-mode="all" onclick="setDossierViewMode('all')">
                                <span>🗂️ Dossier Complet</span>
                                <span class="btn-focus-badge">${items.length}</span>
                            </button>
                        </div>
                    </div>
                    ${currentDossierViewMode === 'my_actions' && myActions.length === 0 ? `
                        <div style="font-size:11px; color:var(--accent-emerald); font-weight:600; display:flex; align-items:center; gap:4px;">
                            <span>✨</span> Aucune tâche urgente en attente.
                            <button class="btn-pill" style="height:20px; padding:1px 6px; font-size:10px; margin-left:6px;" onclick="setDossierViewMode('my_dept')">Consulter mon pôle</button>
                        </div>
                    ` : ''}
                </div>
            `;

            let tabsHTML = `
                <div class="module-tab-bar">
                    <button class="module-tab-btn ${currentDossierModuleFilter === 'all' ? 'active' : ''}" onclick="filterDossierModule('all')">
                        Toutes les exigences (${items.length})
                    </button>
            `;

            if (isMedicine) {
                tabsHTML += `
                    <button class="module-tab-btn ${currentDossierModuleFilter === 1 || currentDossierModuleFilter === '1' ? 'active' : ''}" onclick="filterDossierModule(1)">
                        Module 1 : Spécificités Algérie (${countByModule[1] || 0})
                    </button>
                    <button class="module-tab-btn ${currentDossierModuleFilter === 2 || currentDossierModuleFilter === '2' ? 'active' : ''}" onclick="filterDossierModule(2)">
                        Module 2 : Résumés CTD (${countByModule[2] || 0})
                    </button>
                    <button class="module-tab-btn ${currentDossierModuleFilter === 3 || currentDossierModuleFilter === '3' ? 'active' : ''}" onclick="filterDossierModule(3)">
                        Module 3 : Qualité CMC (${countByModule[3] || 0})
                    </button>
                    <button class="module-tab-btn ${currentDossierModuleFilter === 4 || currentDossierModuleFilter === '4' ? 'active' : ''}" onclick="filterDossierModule(4)">
                        Module 4 : Non-Clinique (${countByModule[4] || 0})
                    </button>
                    <button class="module-tab-btn ${currentDossierModuleFilter === 5 || currentDossierModuleFilter === '5' ? 'active' : ''}" onclick="filterDossierModule(5)">
                        Module 5 : Clinique &amp; BE (${countByModule[5] || 0})
                    </button>
                `;
            } else {
                tabsHTML += `
                    <button class="module-tab-btn ${currentDossierModuleFilter === 0 || currentDossierModuleFilter === '0' ? 'active' : ''}" onclick="filterDossierModule(0)">
                        Exigences Homologation DM (${countByModule[0] || 0})
                    </button>
                `;
            }
            tabsHTML += `</div>`;

            // Barre d'actions & filtres rapides
            let quickFilterBarHTML = `
                <div class="table-quick-filter-bar">
                    <div class="search-box-checklist">
                        <span>🔍</span>
                        <input type="text" id="checklist-search-input" placeholder="Filtrer par code (ex: 1.A.1), titre, mot-clé..." value="${escapeHTML(currentDossierSearchQuery)}" oninput="handleChecklistSearch(this.value)">
                    </div>
                    <div class="quick-status-pills">
                        <span style="font-size:10px; color:var(--text-dim); text-transform:uppercase; font-weight:700; margin-right:2px;">Filtre Statut :</span>
                        <div class="pill-filter ${currentDossierStatusFilter === 'all' ? 'active' : ''}" id="pill-filter-all" onclick="setQuickStatusFilter('all')">Tous</div>
                        <div class="pill-filter pill-missing ${currentDossierStatusFilter === 'missing' ? 'active' : ''}" id="pill-filter-missing" onclick="setQuickStatusFilter('missing')">🔴 Manquants</div>
                        <div class="pill-filter pill-attached ${currentDossierStatusFilter === 'attached' ? 'active' : ''}" id="pill-filter-attached" onclick="setQuickStatusFilter('attached')">🟢 Rattachés</div>
                        <div class="pill-filter pill-mandatory ${currentDossierStatusFilter === 'mandatory' ? 'active' : ''}" id="pill-filter-mandatory" onclick="setQuickStatusFilter('mandatory')">⚠️ Obligatoires [E]</div>
                    </div>
                </div>
            `;

            // En-tête KPI Dossier
            let headerKPI = `
                <div style="background:var(--bg-panel); border-bottom:1px solid var(--border-color); padding:12px 16px;">
                    <div style="display:flex; justify-content:space-between; align-items:flex-start; margin-bottom:8px; flex-wrap:wrap; gap:12px;">
                        <div>
                            <div style="display:flex; align-items:center; gap:8px; margin-bottom:4px; flex-wrap:wrap;">
                                <span class="${pBadgeClass}" style="font-size:11px; padding:3px 8px;">${escapeHTML(dossier.procedure_code)}</span>
                                <span style="font-family:monospace; font-size:15px; font-weight:700; color:var(--text-main);">${escapeHTML(dossier.dossier_code)}</span>
                                <span style="font-size:12px; color:var(--text-dim);">(Réf : ${escapeHTML(dossier.internal_reference || 'N/A')})</span>
                                ${formatDossierStatusBadge(dossier.status)}
                            </div>
                            <div style="font-size:13px; font-weight:600; color:var(--accent-blue); margin-bottom:2px;">
                                ${prodName}
                            </div>
                            <div style="font-size:11px; color:var(--text-muted);">
                                ${prodSub}
                            </div>
                        </div>
                        <div style="text-align:right;">
                            <div style="font-size:11px; color:var(--text-muted); margin-bottom:2px;">Complétude Réglementaire BPF</div>
                            <div style="display:flex; align-items:baseline; justify-content:flex-end; gap:6px;">
                                <span style="font-size:20px; font-weight:800; color:${pct === 100 ? 'var(--accent-emerald)' : (pct >= 50 ? 'var(--accent-amber)' : 'var(--accent-red)')};">${pct}%</span>
                                <span style="font-size:11px; color:var(--text-dim);">(${fulfilledMandatory} / ${totalMandatory} exigées${naItemsCount > 0 ? ` • ${naItemsCount} NA` : ''})</span>
                            </div>
                            <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">
                                Cible Dépôt : <strong>${dossier.target_deposit_date ? dossier.target_deposit_date.substring(0, 10) : 'Non fixée'}</strong>
                                ${expiredMandatoryCount > 0 ? `<span style="margin-left:6px; background:#fee2e2; color:#991b1b; border:1px solid #fca5a5; padding:1px 6px; border-radius:4px; font-weight:700;">🔴 ${expiredMandatoryCount} pièce(s) [E] expirée(s)</span>` : ''}
                            </div>
                        </div>
                    </div>

                    <!-- Barre de progression -->
                    <div class="kpi-gauge-bar" style="height:6px;">
                        <div class="kpi-gauge-fill ${pct === 100 ? 'high' : (pct >= 50 ? 'mid' : 'low')}" style="width:${pct}%;"></div>
                    </div>

                    <!-- Chemin Critique & Déverrouillage Conditionnel (Gating DAG 5 Phases - Jalon 2.1b) -->
                    <div id="dossier-gating-container">
                        ${currentDossierGatingSummary ? renderGatingSummaryHTML(currentDossierGatingSummary) : ''}
                    </div>

                    <!-- Rétroplanning Dynamique Inversé & Smart Planning ANPP (CDC Section 7.4.3.6) -->
                    <div id="dossier-smart-planning-container">
                        ${currentDossierSmartPlanning ? renderSmartPlanningBanner(currentDossierSmartPlanning) : ''}
                    </div>

                    ${dossier.pdt_signed_at ? `
                        <div style="margin-top:8px; background:rgba(16,185,129,0.08); border:1px solid rgba(16,185,129,0.3); border-radius:4px; padding:6px 10px; display:flex; justify-content:space-between; align-items:center; font-size:11px;">
                            <div style="display:flex; align-items:center; gap:6px; color:var(--accent-emerald); font-weight:600;">
                                <span>✍️ Visa Officiel Pharmacien Directeur Technique apposé</span>
                                <span style="font-size:10px; color:var(--text-dim); font-weight:normal;">le ${new Date(dossier.pdt_signed_at).toLocaleString()}</span>
                            </div>
                            <div style="font-family:monospace; font-size:10px; color:var(--text-dim);" title="${dossier.pdt_signature_seal}">
                                Sceau SHA-256 : ${dossier.pdt_signature_seal ? dossier.pdt_signature_seal.substring(0, 16) + '...' : ''}
                            </div>
                        </div>
                    ` : ''}

                    ${dossier.deposit_receipt_ref ? `
                        <div style="margin-top:6px; background:rgba(2,132,199,0.08); border:1px solid rgba(2,132,199,0.3); border-radius:4px; padding:6px 10px; display:flex; justify-content:space-between; align-items:center; font-size:11px;">
                            <div style="color:var(--accent-blue); font-weight:600;">
                                🏛️ Récépissé Dépôt ANPP : <code style="color:var(--text-main);">${escapeHTML(dossier.deposit_receipt_ref)}</code> (${dossier.deposit_receipt_date ? escapeHTML(dossier.deposit_receipt_date.substring(0, 10)) : ''})
                            </div>
                            ${dossier.anpp_official_reference ? `<div style="font-size:10px; color:var(--text-dim);">N° Dossier ANPP : <strong>${escapeHTML(dossier.anpp_official_reference)}</strong></div>` : ''}
                        </div>
                    ` : ''}

                    <!-- Assistant Télé-Soumission E-Services ANPP -->
                    <div style="margin-top:8px; background:linear-gradient(135deg, rgba(37,99,235,0.06), rgba(16,185,129,0.06)); border:1px solid rgba(37,99,235,0.25); border-radius:6px; padding:10px 12px; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:10px;">
                        <div>
                            <div style="font-size:12px; font-weight:800; color:var(--text-main); display:flex; align-items:center; gap:6px;">
                                <span>🚀</span>
                                <span>Assistant de Télé-Soumission E-Services ANPP</span>
                                <span style="font-size:10px; background:rgba(37,99,235,0.15); color:var(--accent-blue); padding:1px 6px; border-radius:8px; font-weight:700;">E-Services</span>
                            </div>
                            <div style="font-size:11px; color:var(--text-dim); margin-top:2px;">
                                Audit automatique de conformité pré-dépôt, validation des pièces [E], quittance BV1 et export du manifeste certifié.
                            </div>
                        </div>
                        <div style="display:flex; gap:8px; flex-wrap:wrap;">
                            <button class="btn-pill" style="background:#7e22ce; color:white; font-weight:700; border:none; font-size:11px; padding:4px 12px;" onclick="openDossierReportsModal('${dossier.id}')">
                                📄 États Réglementaires Officiels
                            </button>
                            <button class="btn-pill" style="background:#0284c7; color:white; font-weight:700; border:none; font-size:11px; padding:4px 12px;" onclick="downloadOfficialDEPPForm('${dossier.id}')" title="Télécharger le formulaire officiel DEPP02 (.docx) pré-rempli ANPP">
                                📥 DEPP02 (.docx)
                            </button>
                            <button class="btn-pill" style="background:#0369a1; color:white; font-weight:700; border:none; font-size:11px; padding:4px 10px;" onclick="downloadOfficialDEPPForm('${dossier.id}', 'pre-soumission')" title="Formulaire officiel de pré-soumission PP (.docx)">
                                📥 Pré-soumission (.docx)
                            </button>
                            <button class="btn-pill" style="font-size:11px; padding:4px 10px;" onclick="downloadOfficialDEPPForm('${dossier.id}', 'structure-prix')" title="Modèle structure de prix fabrication locale (.docx)">
                                🧾 Structure Prix (.docx)
                            </button>
                            <button class="btn-pill" style="font-size:11px; padding:4px 10px; border:1px dashed #0284c7; color:#0284c7; font-weight:600;" onclick="openANPPDraftModal('structure_prix', '${dossier.id}')" title="Saisir ou modifier les 14 lignes économiques du brouillon Structure de Prix">
                                ✏️ Saisir Structure Prix
                            </button>
                            <button class="btn-pill" style="font-size:11px; padding:4px 10px;" onclick="downloadOfficialDEPPForm('${dossier.id}', 'recepisse-pp')" title="Récépissé de dépôt dossier produit pharmaceutique (.docx)">
                                📋 Récépissé PP (.docx)
                            </button>
                            <button class="btn-pill" style="background:var(--accent-emerald); color:white; font-weight:700; border:none; font-size:11px; padding:4px 12px;" onclick="openMasterTemplatesModal()">
                                📚 Templates Maîtres BPF
                            </button>
                            <button class="btn-pill" style="background:${dossier.is_reliance ? '#059669' : 'var(--bg-sub)'}; color:${dossier.is_reliance ? 'white' : 'var(--text-main)'}; font-weight:700; border:1px solid var(--border-color); font-size:11px; padding:4px 10px;" onclick="openDossierRelianceModal('${dossier.id}', ${!!dossier.is_reliance}, '${escapeHTML(dossier.reliance_authority || '')}', '${escapeHTML(dossier.reliance_type || 'enregistrement')}', '${escapeHTML(dossier.reliance_reference || '')}')" title="Configurer le parcours Confiance Réglementaire (Reliance ANPP)">
                                🤝 ${dossier.is_reliance ? `Reliance (${escapeHTML(dossier.reliance_authority || 'SRA')})` : 'Reliance'}
                            </button>
                            <button class="btn-pill" style="background:var(--accent-blue); color:white; font-weight:700; border:none; font-size:11px; padding:4px 12px;" onclick="openPreSubmissionAuditModal('${dossier.id}')">
                                🔍 Audit Pré-Dépôt
                            </button>
                        </div>
                    </div>

                    <!-- Bordereaux de Versement des Redevances ANPP -->
                    <div id="dossier-payments-container">
                        ${renderPaymentSlipsSectionHTML(dossier.id)}
                    </div>
                </div>
            `;

            tableContainer.innerHTML = `
                ${headerKPI}
                ${focusBarHTML}
                ${tabsHTML}
                ${quickFilterBarHTML}
                <div style="overflow-y:auto; flex:1;">
                    <table id="doc-table">
                        <thead id="table-head">
                            <tr>
                                <th class="col-hide-xs" style="width: 65px;">Module</th>
                                <th class="col-hide-sm" style="width: 75px;">Exigence</th>
                                <th style="width: 125px;">Statut BPF &amp; Workflow</th>
                                <th>Code &amp; Intitulé Réglementaire (Guide ANPP)</th>
                                <th>Document GED / Trame BPF</th>
                                <th style="width: 160px; text-align:center;">Atelier &amp; Actions</th>
                            </tr>
                        </thead>
                        <tbody id="doc-tbody">
                            <!-- Lignes remplies par renderDossierTableRows -->
                        </tbody>
                    </table>
                </div>
            `;

            renderDossierTableRows(items);
        }

        function renderDossierTableRows(items) {
            const tbody = document.getElementById("doc-tbody");
            if (!tbody) return;

            let filtered = items;

            // 0. Filtrage par mode de focalisation (Progressive Disclosure)
            const userCtx = getUserRoleAndDept();
            if (currentDossierViewMode === 'my_actions') {
                filtered = filtered.filter(it => isItemUserAction(it, userCtx));
            } else if (currentDossierViewMode === 'my_dept') {
                filtered = filtered.filter(it => isItemUserDept(it, userCtx));
            }

            // 1. Filtrage par module
            if (currentDossierModuleFilter !== 'all') {
                const targetMod = Number(currentDossierModuleFilter);
                filtered = filtered.filter(it => it.module_number === targetMod);
            }

            // 2. Filtrage par sous-module (si spécifié dans l'arbre)
            if (currentDossierSubModuleFilter !== 'all') {
                filtered = filtered.filter(it => (it.item_code || '').startsWith(currentDossierSubModuleFilter));
            }

            // 3. Filtrage par statut rapide
            if (currentDossierStatusFilter === 'missing') {
                filtered = filtered.filter(it => !it.ged_document_id);
            } else if (currentDossierStatusFilter === 'attached') {
                filtered = filtered.filter(it => !!it.ged_document_id);
            } else if (currentDossierStatusFilter === 'mandatory') {
                filtered = filtered.filter(it => it.is_mandatory && it.requirement_level === 'E');
            }

            // 4. Filtrage par recherche textuelle
            if (currentDossierSearchQuery) {
                const q = currentDossierSearchQuery;
                filtered = filtered.filter(it => {
                    const c = (it.item_code || '').toLowerCase();
                    const tf = (it.title_fr || '').toLowerCase();
                    const df = (it.description_fr || '').toLowerCase();
                    const ta = (it.title_ar || '').toLowerCase();
                    return c.includes(q) || tf.includes(q) || df.includes(q) || ta.includes(q);
                });
            }

            if (filtered.length === 0) {
                let emptyIcon = '🔍';
                let emptyTitle = 'Aucun élément ne correspond aux filtres appliqués.';
                let emptySub = '';
                let emptyBtns = `<button class="btn-pill" style="font-size:11px;" onclick="setQuickStatusFilter('all'); handleChecklistSearch('');">Réinitialiser les filtres</button>`;

                if (currentDossierViewMode === 'my_actions') {
                    emptyIcon = '🎉';
                    emptyTitle = 'Toutes vos tâches sont à jour !';
                    emptySub = 'Aucune section n\'attend votre intervention immédiate sur ce dossier.';
                    emptyBtns = `
                        <div style="display:flex; justify-content:center; gap:8px; margin-top:10px;">
                            <button class="btn-pill" style="font-size:11px; font-weight:700; background:var(--accent-blue); color:white; border:none; padding:4px 12px;" onclick="setDossierViewMode('my_dept')">🏢 Consulter mon pôle métier</button>
                            <button class="btn-pill" style="font-size:11px; font-weight:700; padding:4px 12px;" onclick="setDossierViewMode('all')">🗂️ Voir tout le dossier</button>
                        </div>
                    `;
                } else if (currentDossierViewMode === 'my_dept') {
                    emptyIcon = '🏢';
                    emptyTitle = 'Aucune exigence spécifique assignée à votre pôle sur ce filtre.';
                    emptyBtns = `<button class="btn-pill" style="font-size:11px; font-weight:700; padding:4px 12px;" onclick="setDossierViewMode('all')">🗂️ Voir le dossier complet</button>`;
                }

                tbody.innerHTML = `<tr><td colspan="6" style="text-align:center; padding:35px 20px; color:var(--text-muted);">
                    <div style="font-size:26px; margin-bottom:8px;">${emptyIcon}</div>
                    <div style="font-size:13px; font-weight:700; color:var(--text-main);">${emptyTitle}</div>
                    ${emptySub ? `<div style="font-size:11.5px; color:var(--text-dim); margin-top:4px;">${emptySub}</div>` : ''}
                    <div style="margin-top:10px;">${emptyBtns}</div>
                </td></tr>`;
                return;
            }

            // Regroupement par section pour les accordéons
            const sectionsMap = new Map();
            filtered.forEach(it => {
                const sec = getItemSectionInfo(it);
                if (!sectionsMap.has(sec.key)) {
                    sectionsMap.set(sec.key, {
                        key: sec.key,
                        title: sec.title,
                        order: sec.order,
                        items: []
                    });
                }
                sectionsMap.get(sec.key).items.push(it);
            });

            // Tri des sections
            const sortedSections = Array.from(sectionsMap.values()).sort((a, b) => a.order - b.order);

            tbody.innerHTML = "";

            sortedSections.forEach(section => {
                const isCollapsed = collapsedSections.has(section.key);
                const totalInSec = section.items.length;
                const linkedInSec = section.items.filter(it => it.ged_document_id).length;
                const mandatoryInSec = section.items.filter(it => it.is_mandatory && it.requirement_level === 'E').length;

                // Ligne d'en-tête de section (accordéon)
                const trHeader = document.createElement("tr");
                trHeader.className = "section-accordion-header";
                trHeader.onclick = () => toggleSectionCollapse(section.key);
                trHeader.title = isCollapsed ? "Cliquer pour déplier cette section" : "Cliquer pour replier cette section";

                trHeader.innerHTML = `
                    <td colspan="6">
                        <div class="sec-banner">
                            <span style="font-size:11px; color:var(--text-dim);">${isCollapsed ? '▶' : '▼'}</span>
                            <span style="color:var(--text-main); font-weight:700;">${section.title}</span>
                            <div class="sec-counts">
                                <span style="color:${linkedInSec === totalInSec ? 'var(--accent-emerald)' : 'var(--text-muted)'};">
                                    ${linkedInSec} / ${totalInSec} pièce(s) liée(s)
                                </span>
                                ${mandatoryInSec > 0 ? `<span style="margin-left:8px; color:var(--accent-amber);">[${mandatoryInSec} E]</span>` : ''}
                            </div>
                        </div>
                    </td>
                `;
                tbody.appendChild(trHeader);

                // Si la section n'est pas repliée, afficher ses items
                if (!isCollapsed) {
                    section.items.forEach(it => {
                        // Diagnostic Gating & Rôles dans le Chemin Critique
                        let isGatedBlocked = false;
                        let blockedEval = null;
                        if (currentDossierGatingSummary && Array.isArray(currentDossierGatingSummary.blocked_items)) {
                            blockedEval = currentDossierGatingSummary.blocked_items.find(b => b.target_item_code === it.item_code);
                            if (blockedEval) isGatedBlocked = true;
                        }

                        let isBlockingPrereq = false;
                        let blockingPrereqInfo = null;
                        if (currentDossierGatingSummary && Array.isArray(currentDossierGatingSummary.blocking_prereqs)) {
                            blockingPrereqInfo = currentDossierGatingSummary.blocking_prereqs.find(p => p.item_code === it.item_code || it.item_code.startsWith(p.item_code));
                            if (blockingPrereqInfo && it.workflow_status !== 'approved_sealed') {
                                isBlockingPrereq = true;
                            }
                        }

                        const tr = document.createElement("tr");
                        const safeItemCode = (it.item_code || '').replace(/[^a-zA-Z0-9_-]/g, '_');
                        tr.id = `checklist-row-${safeItemCode}`;
                        tr.setAttribute("data-item-code", it.item_code || '');
                        tr.setAttribute("data-item-id", it.id);
                        if (it.id === selectedDossierItemId) tr.classList.add("selected");
                        if (isGatedBlocked) tr.classList.add("row-gating-blocked");
                        if (isBlockingPrereq) tr.classList.add("row-gating-blocking");
                        tr.onclick = () => selectDossierItem(it.id);

                        const rawTitle = it.title_fr || '';
                        const isMaskedCommercial = rawTitle.startsWith('[SECRET COMMERCIAL]') || rawTitle.startsWith('[CONFIDENTIEL]');
                        const isMaskedIndustrial = rawTitle.startsWith('[SECRET INDUSTRIEL]');
                        const isMasked = isMaskedCommercial || isMaskedIndustrial;

                        const isCommercialClassified = it.security_classification === 'SECRET_COMMERCIAL' || ['1.A.4', '1.H.4', '1.H.5'].includes(it.item_code);
                        const isIndustrialClassified = it.security_classification === 'SECRET_INDUSTRIEL' || ['3.2.S', '3.2.P'].includes(it.sub_module);

                        let reqBadge = `<span class="badge-req-e">[E] Exigé</span>` + (it.is_mandatory ? ` <span class="badge-eliminatoire-discret" title="Pièce éliminatoire : son absence bloque la recevabilité du dossier à l'ANPP">Éliminatoire</span>` : '');
                        if (it.requirement_level === 'F') reqBadge = `<span class="badge-req-f">[F] Facultatif</span>`;
                        else if (it.requirement_level === 'P') reqBadge = `<span class="badge-req-p">[P] Partiel</span>`;
                        else if (it.requirement_level === 'NA') reqBadge = `<span class="badge-req-na">[NA] Non Appl.</span>`;

                        let statusBadge = '<span class="status-tag status-rej">MANQUANT</span>';
                        if (isMaskedCommercial) {
                            statusBadge = '<span class="status-tag" style="background:rgba(239,68,68,0.12); color:#dc2626; border:1px solid #f87171; font-weight:700;">🔒 SECRET COMMERCIAL</span>';
                        } else if (isMaskedIndustrial) {
                            statusBadge = '<span class="status-tag" style="background:rgba(147,51,234,0.12); color:#7e22ce; border:1px solid #c084fc; font-weight:700;">🛡️ SECRET INDUSTRIEL</span>';
                        } else {
                            const wfBadge = typeof formatWorkflowBadge === 'function' ? formatWorkflowBadge(it.workflow_status || 'draft_pending') : '';
                            const revBadge = typeof formatRevisionBadge === 'function' ? formatRevisionBadge(it.current_revision, it.workflow_status === 'approved_sealed') : '';
                            let gatingPill = '';
                            if (isGatedBlocked) {
                                gatingPill += `<span class="badge badge-gating-blocked" onclick="event.stopPropagation(); showGatingInfoModal('${it.id}', '${escapeHTML(it.item_code)}')" title="Tâche en attente : bloquée par prérequis amont non scellé. Cliquez pour inspecter.">🔒 En attente</span>`;
                            }
                            if (isBlockingPrereq) {
                                const bCodes = blockingPrereqInfo.blocked_codes ? blockingPrereqInfo.blocked_codes.join(', ') : '';
                                gatingPill += `<span class="badge badge-gating-blocking" onclick="event.stopPropagation(); showBlockingPrereqModal('${it.id}', '${escapeHTML(it.item_code)}', ${blockingPrereqInfo.blocks_count}, '${escapeHTML(bCodes)}')" title="⚡ Prérequis Majeur : cette pièce conditionne ${blockingPrereqInfo.blocks_count} autre(s) section(s) du CTD">⚡ Prérequis (${blockingPrereqInfo.blocks_count})</span>`;
                            }
                            let lockIndicator = '';
                            if (it.is_locked) {
                                const lockerName = (it.locked_by_name && it.locked_by_name.trim()) || it.assigned_user_name || 'Rédacteur';
                                lockIndicator = `<div style="margin-top:2px;"><span class="lock-pill" title="Verrouillé par ${escapeHTML(lockerName)} : ${escapeHTML(it.lock_reason || '')}">🔒 ${escapeHTML(lockerName)}</span></div>`;
                            }
                            statusBadge = `
                                <div style="display:flex; flex-direction:column; gap:2px;">
                                    <div style="display:flex; align-items:center; gap:4px; flex-wrap:wrap;">
                                        ${wfBadge}
                                        ${revBadge}
                                        ${gatingPill}
                                    </div>
                                    ${lockIndicator}
                                </div>
                            `;
                        }

                        let modLabel = `M${it.module_number}`;
                        if (it.module_number === 0) modLabel = `DM`;

                        let gedInfo = `<span style="color:var(--text-dim); font-size:11px; font-weight:600; font-style:italic;">— Non rattaché —</span>`;
                        if (isMasked) {
                            gedInfo = `<span style="color:var(--text-dim); font-size:11px; font-style:italic;">Donnée masquée (Secret protégé)</span>`;
                        } else if (it.ged_document) {
                            let expiryBadge = '';
                            if (it.ged_document.expiry_date) {
                                const expDate = new Date(it.ged_document.expiry_date);
                                if (!isNaN(expDate.getTime())) {
                                    const expDay = new Date(expDate.getFullYear(), expDate.getMonth(), expDate.getDate());
                                    const nowDay = new Date();
                                    nowDay.setHours(0, 0, 0, 0);
                                    const daysLeft = Math.round((expDay.getTime() - nowDay.getTime()) / 86400000);
                                    const expFmt = expDay.toLocaleDateString('fr-FR');
                                    const targetDepStr = currentDossierDetail && currentDossierDetail.target_deposit_date ? currentDossierDetail.target_deposit_date.substring(0, 10) : null;
                                    const targetDepDate = targetDepStr ? new Date(targetDepStr + 'T00:00:00') : null;
                                    if (daysLeft < 0) {
                                        expiryBadge = `<div style="margin-top:3px;"><span style="display:inline-block; background:#fee2e2; color:#991b1b; border:1px solid #fca5a5; border-radius:4px; padding:1px 5px; font-size:9.5px; font-weight:700;">🔴 EXPIRÉ (${expFmt})</span></div>`;
                                    } else if (targetDepDate && !isNaN(targetDepDate.getTime()) && expDay < targetDepDate) {
                                        expiryBadge = `<div style="margin-top:3px;"><span style="display:inline-block; background:#fef3c7; color:#92400e; border:1px solid #fcd34d; border-radius:4px; padding:1px 5px; font-size:9.5px; font-weight:700;">🟠 Expire avant dépôt (${expFmt})</span></div>`;
                                    } else if (daysLeft <= 60) {
                                        expiryBadge = `<div style="margin-top:3px;"><span style="display:inline-block; background:#fef3c7; color:#92400e; border:1px solid #fcd34d; border-radius:4px; padding:1px 5px; font-size:9.5px; font-weight:700;">🟠 Expire dans ${daysLeft} j (${expFmt})</span></div>`;
                                    } else {
                                        expiryBadge = `<div style="margin-top:3px;"><span style="display:inline-block; background:#dcfce7; color:#166534; border:1px solid #bbf7d0; border-radius:4px; padding:1px 5px; font-size:9.5px; font-weight:600;">🟢 Valide jusqu'au ${expFmt}</span></div>`;
                                    }
                                }
                            }
                            gedInfo = `
                                <div style="display:flex; align-items:flex-start; gap:6px;">
                                    <span style="font-size:13px;">📄</span>
                                    <div>
                                        <div style="font-weight:700; color:var(--accent-blue); font-size:11.5px;">${escapeHTML(it.ged_document.title_fr)}</div>
                                        <div style="font-family:monospace; font-size:10.5px; font-weight:600; color:var(--text-dim);">${escapeHTML(it.ged_document.document_code || '')} (${escapeHTML(it.ged_document.current_version)})</div>
                                        ${expiryBadge}
                                    </div>
                                </div>
                            `;
                        }

                        let actionsHTML = '';
                        const isLockedDossier = currentDossierDetail && currentDossierDetail.is_locked_for_deposit;

                        if (isMasked) {
                            actionsHTML = `<span style="color:var(--text-dim); font-size:10px; font-style:italic;">🔒 Accès réservé</span>`;
                        } else if (isReadOnlyInspector()) {
                            actionsHTML = it.ged_document_id
                                ? `<button class="btn-pill" style="height:22px; padding:1px 6px; font-size:10px; font-weight:700;" title="Aperçu document (Lecture seule)" onclick="event.stopPropagation(); previewGEDItemDoc('${it.ged_document_id}')">👁️ Consulter</button>`
                                : `<span style="color:var(--text-dim); font-size:10px;">—</span>`;
                        } else {
                            let gedBtn = '';
                            if (!it.ged_document_id) {
                                gedBtn = `
                                    <button class="btn-pill" style="height:22px; padding:1px 6px; font-size:10px; font-weight:700; background:var(--accent-blue); color:white; border:none;" 
                                            data-item-id="${escapeHTML(it.id)}" data-item-code="${escapeHTML(it.item_code)}" data-item-title="${escapeHTML(it.title_fr)}" data-req-level="${escapeHTML(it.requirement_level)}"
                                            onclick="event.stopPropagation(); openAttachGEDModal(this.dataset.itemId, this.dataset.itemCode, this.dataset.itemTitle, this.dataset.reqLevel)"
                                            ${isLockedDossier ? 'disabled title="Dossier verrouillé"' : ''} title="Rattacher GED">
                                        📎 GED
                                    </button>
                                `;
                            } else {
                                gedBtn = `
                                    <button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; font-weight:700;" title="Aperçu document" onclick="event.stopPropagation(); previewGEDItemDoc('${it.ged_document_id}')">👁️</button>
                                    <button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; font-weight:700; color:var(--accent-red); background:#fff5f5; border-color:#fca5a5;" title="Détacher" 
                                            onclick="event.stopPropagation(); executeDetachGED('${it.id}', '${it.item_code}')" ${isLockedDossier ? 'disabled title="Dossier verrouillé"' : ''}>✕</button>
                                `;
                            }

                            // Boutons d'action atelier Maker-Checker
                            let wfBtns = '';
                            if (it.workflow_status !== 'approved_sealed' && !isLockedDossier) {
                                if (!it.is_locked) {
                                    wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px;" title="Verrouiller en édition (Check-out)" onclick="event.stopPropagation(); openCheckoutModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}', '${escapeHTML(it.title_fr)}')">🔒</button>`;
                                } else {
                                    wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; background:var(--accent-emerald); color:white; border:none;" title="Restituer version (Check-in)" onclick="event.stopPropagation(); openCheckinModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}', '${it.current_revision}')">🔓</button>`;
                                }
                            }

                            // Bouton d'assignation décentralisée (Pôle métier & Rédacteur - Jalon 2.1)
                            if (!isLockedDossier) {
                                wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px;" title="Assigner Pôle Métier & Rédacteur" onclick="event.stopPropagation(); openAssignModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}', '${it.assigned_department}', '${it.due_date || ''}', '${it.assigned_user_id || ''}')">👥</button>`;
                            }

                            if (it.workflow_status === 'drafting') {
                                wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; background:var(--accent-blue); color:white; border:none;" title="Soumettre à revue Qualité" onclick="event.stopPropagation(); submitItemForReview('${currentDossierDetail.id}', '${it.id}', '${it.item_code}')">📤</button>`;
                            } else if (it.workflow_status === 'under_review') {
                                wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; background:var(--accent-amber); color:white; border:none;" title="Revue Qualité &amp; Double Regard (Checker)" onclick="event.stopPropagation(); openReviewDecisionModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}')">🔍</button>`;
                            } else if (it.workflow_status === 'pending_approval') {
                                wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px; background:#7e22ce; color:white; border:none;" title="Visa Pharmacien DT" onclick="event.stopPropagation(); openPdtSealModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}')">✍️</button>`;
                            }

                            wfBtns += `<button class="btn-pill" style="height:22px; padding:1px 5px; font-size:10px;" title="Historique des revues" onclick="event.stopPropagation(); openItemReviewsModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}')">📜</button>`;

                            actionsHTML = `
                                <div style="display:flex; gap:3px; justify-content:center; align-items:center;">
                                    ${gedBtn}
                                    ${wfBtns}
                                </div>
                            `;
                        }

                        let securityPill = '';
                        if (!isMasked) {
                            if (isCommercialClassified) {
                                securityPill = `<span style="font-size:9.5px; background:rgba(239,68,68,0.08); color:#dc2626; border:1px solid rgba(239,68,68,0.3); padding:1px 5px; border-radius:3px; font-weight:700;">🔴 Secret Commercial</span>`;
                            } else if (isIndustrialClassified) {
                                securityPill = `<span style="font-size:9.5px; background:rgba(147,51,234,0.08); color:#7e22ce; border:1px solid rgba(147,51,234,0.3); padding:1px 5px; border-radius:3px; font-weight:700;">🟣 Secret Industriel</span>`;
                            }
                        }

                        const deptPill = (!isMasked && typeof formatDepartmentBadge === 'function') 
                            ? `<span onclick="event.stopPropagation(); openAssignModal('${currentDossierDetail.id}', '${it.id}', '${it.item_code}', '${it.assigned_department}', '${it.due_date || ''}', '${it.assigned_user_id || ''}')" style="cursor:pointer;" title="Cliquer pour réassigner le pôle ou le rédacteur">${formatDepartmentBadge(it.assigned_department)}</span>` 
                            : '';

                        const displayTitleFR = escapeHTML(it.title_fr);
                        const displayDescFR = escapeHTML(it.description_fr || '');

                        tr.innerHTML = `
                            <td class="col-hide-xs" style="font-weight:800; color:var(--text-dim); font-size:11.5px; font-family:monospace; white-space:nowrap;">${modLabel}</td>
                            <td class="col-hide-sm" style="white-space:nowrap;">${reqBadge}</td>
                            <td style="white-space:nowrap;">${statusBadge}</td>
                            <td style="min-width:240px;">
                                <div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
                                    <span style="font-family:monospace; font-weight:800; color:var(--accent-blue); font-size:12px;">${escapeHTML(it.item_code)}</span>
                                    <span style="font-weight:700; color:var(--text-main); font-size:12px;">${displayTitleFR}</span>
                                    ${securityPill}
                                    ${deptPill}
                                    ${it.assigned_user_name ? `<span style="font-size:10px; color:var(--text-main); background:var(--bg-sub); padding:1px 6px; border-radius:3px; border:1px solid var(--border-color); font-weight:600;" title="Rédacteur assigné">👤 ${escapeHTML(it.assigned_user_name)}</span>` : ''}
                                    ${it.due_date ? `<span style="font-size:9.5px; color:var(--text-dim); font-family:monospace;" title="Date d'échéance">📅 ${it.due_date.substring(0, 10)}</span>` : ''}
                                </div>
                                ${(!isMasked && it.title_ar) ? `<div style="font-size:11px; font-weight:600; color:var(--text-main); font-family:tahoma,sans-serif; margin-top:2px;" dir="rtl">${escapeHTML(it.title_ar)}</div>` : ''}
                                ${displayDescFR ? `<div style="font-size:11px; font-weight:500; color:var(--text-muted); margin-top:3px; line-height:1.4;">${displayDescFR}</div>` : ''}
                            </td>
                            <td style="min-width:180px;">${gedInfo}</td>
                            <td style="text-align:center; white-space:nowrap;">${actionsHTML}</td>
                        `;
                        tbody.appendChild(tr);
                    });
                }
            });

            // Si aucun item sélectionné dans la liste visible, sélectionner le premier
            if (filtered.length > 0) {
                const currentStillExists = filtered.some(it => it.id === selectedDossierItemId);
                if (!currentStillExists) {
                    selectDossierItem(filtered[0].id);
                }
            }
        }

        function selectDossierItem(itemId) {
            selectedDossierItemId = itemId;
            document.querySelectorAll('#doc-tbody tr').forEach(tr => tr.classList.remove('selected'));
            if (typeof event !== 'undefined' && event && event.currentTarget) {
                event.currentTarget.classList.add('selected');
                if (window.SanadUI ? !window.SanadUI.isWideDesktop() : window.innerWidth < 1400) togglePreviewPane(true);
            } else {
                const tr = document.querySelector(`#doc-tbody tr[data-item-id="${itemId}"]`);
                if (tr) tr.classList.add('selected');
                if (window.SanadUI ? !window.SanadUI.isWideDesktop() : window.innerWidth < 1400) togglePreviewPane(true);
            }

            if (!currentDossierDetail) return;
            const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
            const item = items.find(it => it.id === itemId);
            if (item) {
                renderDossierItemPreview(item);
            }
        }

        function switchPreviewSubTab(tab) {
            currentPreviewSubTab = tab;
            const btnDoc = document.getElementById("pvt-btn-doc");
            const btnAnpp = document.getElementById("pvt-btn-anpp");
            const btnWf = document.getElementById("pvt-btn-wf");
            if (btnDoc) btnDoc.classList.toggle("active", tab === 'doc');
            if (btnAnpp) btnAnpp.classList.toggle("active", tab === 'anpp');
            if (btnWf) btnWf.classList.toggle("active", tab === 'wf');

            if (currentDossierDetail && selectedDossierItemId) {
                const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
                const item = items.find(it => it.id === selectedDossierItemId);
                if (item) {
                    renderDossierItemPreview(item);
                }
            }
        }

        function renderDossierItemPreview(item) {
            const preview = document.getElementById("preview-body");
            if (!preview) return;

            const rawTitle = item.title_fr || '';
            const isMaskedCommercial = rawTitle.startsWith('[SECRET COMMERCIAL]') || rawTitle.startsWith('[CONFIDENTIEL]');
            const isMaskedIndustrial = rawTitle.startsWith('[SECRET INDUSTRIEL]');

            if (isMaskedCommercial) {
                preview.innerHTML = `
                    <div class="pdf-sim-page">
                        <div style="text-align:center; padding:35px 20px;">
                            <div style="font-size:36px; margin-bottom:12px;">🔒</div>
                            <div style="font-size:13px; font-weight:800; color:var(--accent-red); margin-bottom:8px;">
                                DONNÉES FINANCIÈRES &amp; PRIX CONFIDENTIELLES
                            </div>
                            <div style="font-size:11px; color:var(--text-main); line-height:1.6; max-width:400px; margin:0 auto;">
                                Conformément aux règles de protection du secret d'affaires et de la politique de sécurité BPF, cette section financière et commerciale (PCSU, FOB, Benchmark, Redevances bancaires) est confidentielle et masquée pour votre profil.
                            </div>
                            <div style="margin-top:16px; font-size:10px; color:var(--text-dim); background:rgba(239,68,68,0.08); padding:6px 12px; border-radius:4px; display:inline-block; border:1px solid rgba(239,68,68,0.2);">
                                Règle PSSI : Accès réservé aux Affaires Réglementaires et au Pharmacien Directeur Technique
                            </div>
                        </div>
                    </div>
                `;
                return;
            }

            if (isMaskedIndustrial) {
                preview.innerHTML = `
                    <div class="pdf-sim-page">
                        <div style="text-align:center; padding:35px 20px;">
                            <div style="font-size:36px; margin-bottom:12px;">🛡️</div>
                            <div style="font-size:13px; font-weight:800; color:#7e22ce; margin-bottom:8px;">
                                SECRET INDUSTRIEL &amp; PROCÉDÉ BREVETÉ DU FABRICANT
                            </div>
                            <div style="font-size:11px; color:var(--text-main); line-height:1.6; max-width:400px; margin:0 auto;">
                                Conformément aux règles de protection de la propriété industrielle et des secrets de fabrication BPF, les données chimiques et procédés de fabrication brevetés (ASMF / DMF) sont strictement réservés aux équipes autorisées du laboratoire.
                            </div>
                            <div style="margin-top:16px; font-size:10px; color:var(--text-dim); background:rgba(147,51,234,0.08); padding:6px 12px; border-radius:4px; display:inline-block; border:1px solid rgba(147,51,234,0.2);">
                                Règle PSSI : Accès restreint aux prestataires externes non habilités
                            </div>
                        </div>
                    </div>
                `;
                return;
            }

            let reqDesc = "Exigence obligatoire pour le dépôt ANPP.";
            if (item.requirement_level === 'E') reqDesc = "Exigé [E] : La pièce doit être obligatoirement présente dans le dossier sous peine de rejet d'irrecevabilité.";
            else if (item.requirement_level === 'F') reqDesc = "Facultatif [F] : L'Agence Nationale des Produits Pharmaceutiques peut exiger cette pièce à tout moment en cours d'évaluation.";
            else if (item.requirement_level === 'P') reqDesc = "Partiel [P] : Requis selon les caractéristiques du produit (ex: étude bioéquivalence ou justification biowaiver).";

            const lockPillHTML = item.is_locked ? `
                <span class="status-tag status-rej" style="font-size:10px; padding:2px 6px;" title="Verrouillé par ${escapeHTML(item.locked_by_name || 'Rédacteur')} : ${escapeHTML(item.lock_reason || '')}">
                    🔒 ${escapeHTML(item.locked_by_name || 'Verrouillé en cours')}
                </span>
            ` : '';

            const assignmentHeaderHTML = `
                <div style="background:var(--bg-surface); border:1px solid var(--border-color); border-radius:6px; padding:10px 12px; margin-bottom:12px;">
                    <div style="display:flex; justify-content:space-between; align-items:flex-start; margin-bottom:6px; gap:8px;">
                        <div>
                            <span style="font-family:monospace; font-weight:800; color:var(--accent-blue); font-size:12px;">[${escapeHTML(item.item_code)}]</span>
                            <strong style="color:var(--text-main); font-size:12.5px; margin-left:4px;">${escapeHTML(item.title_fr)}</strong>
                        </div>
                        <div style="display:flex; gap:6px; align-items:center;">
                            ${typeof formatWorkflowBadge === 'function' ? formatWorkflowBadge(item.workflow_status) : ''}
                            ${typeof formatDepartmentBadge === 'function' ? formatDepartmentBadge(item.assigned_department) : ''}
                            ${lockPillHTML}
                        </div>
                    </div>
                    <div style="display:flex; justify-content:space-between; align-items:center; font-size:11px; padding-top:6px; border-top:1px dashed var(--border-color); flex-wrap:wrap; gap:6px;">
                        <div>
                            ${item.assigned_user_name ? `<span style="font-weight:700; color:var(--text-main); background:var(--bg-sub); padding:2px 8px; border-radius:3px; border:1px solid var(--border-color);">👤 Rédacteur : ${escapeHTML(item.assigned_user_name)}</span>` : `<span style="color:var(--text-dim); font-style:italic;">👤 Aucun rédacteur désigné</span>`}
                            ${item.due_date ? `<span style="margin-left:8px; color:var(--text-muted);">📅 Échéance : <strong>${item.due_date.substring(0, 10)}</strong></span>` : ''}
                        </div>
                        <button class="btn-pill" style="font-size:10.5px; padding:2px 8px;" onclick="openAssignModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}', '${item.assigned_department}', '${item.due_date || ''}', '${item.assigned_user_id || ''}')">
                            👥 Modifier l'Assignation
                        </button>
                    </div>
                </div>
            `;

            const isLocked = currentDossierDetail && currentDossierDetail.is_locked_for_deposit;

            if (currentPreviewSubTab === 'wf') {
                // ONGLET 3 : Atelier d'Élaboration Documentaire BPF (Maker-Checker)
                const isApprovedSealed = item.workflow_status === 'approved_sealed';
                const wfSteps = [
                    { id: 'draft_pending', label: '1. À Rédiger', icon: '📝' },
                    { id: 'drafting', label: '2. En Rédaction', icon: '✏️' },
                    { id: 'under_review', label: '3. Revue AQ', icon: '🔍' },
                    { id: 'pending_approval', label: '4. Visa PDT', icon: '⚖️' },
                    { id: 'approved_sealed', label: '5. Scellé v1.0', icon: '🛡️' }
                ];
                const curIdx = wfSteps.findIndex(s => s.id === item.workflow_status);
                const lockerName = (item.locked_by_name && item.locked_by_name.trim()) || item.assigned_user_name || (item.is_locked ? 'Rédacteur en cours' : 'Non verrouillé');

                preview.innerHTML = `
                    <div class="pdf-sim-page">
                        <div class="pdf-sim-header" style="display:flex; justify-content:space-between; align-items:center;">
                            <span>🛠️ Atelier Rédactionnel &amp; Visa Qualité — [${escapeHTML(item.item_code)}]</span>
                            ${typeof formatRevisionBadge === 'function' ? formatRevisionBadge(item.current_revision, isApprovedSealed) : ''}
                        </div>

                        <div style="margin-top:10px; margin-bottom:12px;">
                            <div style="font-size:14px; font-weight:800; color:var(--text-main); margin-bottom:4px;">
                                ${escapeHTML(item.title_fr)}
                            </div>
                            <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
                                ${typeof formatWorkflowBadge === 'function' ? formatWorkflowBadge(item.workflow_status) : ''}
                                ${typeof formatDepartmentBadge === 'function' ? formatDepartmentBadge(item.assigned_department) : ''}
                                ${item.assigned_user_name ? `<span style="font-size:10.5px; color:var(--text-main); background:var(--bg-sub); padding:1px 6px; border-radius:3px; border:1px solid var(--border-color);" title="Rédacteur assigné">👤 ${escapeHTML(item.assigned_user_name)}</span>` : ''}
                                ${item.due_date ? `<span style="font-size:10.5px; color:var(--text-dim);">Échéance : <strong>${item.due_date.substring(0, 10)}</strong></span>` : ''}
                            </div>
                        </div>

                        <!-- Stepper Cycle de Vie BPF -->
                        <div style="background:var(--bg-surface); border:1px solid var(--border-color); border-radius:6px; padding:10px; margin-bottom:14px;">
                            <div style="font-size:10px; font-weight:700; text-transform:uppercase; color:var(--text-dim); margin-bottom:8px;">Cycle de Validation BPF / 21 CFR Part 11 :</div>
                            <div style="display:flex; justify-content:space-between; align-items:center; gap:4px; font-size:10.5px; overflow-x:auto;">
                                ${wfSteps.map((st, i) => {
                                    const isActive = st.id === item.workflow_status;
                                    const isDone = i < curIdx;
                                    return `
                                        <div style="display:flex; align-items:center; gap:4px; ${isActive ? 'font-weight:800; color:var(--accent-blue);' : (isDone ? 'color:var(--accent-emerald); font-weight:600;' : 'color:var(--text-dim);')}">
                                            <span>${isDone ? '✅' : st.icon}</span>
                                            <span>${st.label}</span>
                                            ${i < wfSteps.length - 1 ? '<span style="color:var(--border-color); margin-left:4px;">➔</span>' : ''}
                                        </div>
                                    `;
                                }).join('')}
                            </div>
                        </div>

                        <!-- État du Verrouillage Check-out -->
                        <div style="background:var(--bg-app); border:1px solid var(--border-color); border-radius:6px; padding:10px; margin-bottom:14px;">
                            <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:6px;">
                                <span style="font-size:11px; font-weight:700; color:var(--text-main);">Statut d'Édition Exclusive (Check-out) :</span>
                                <span class="status-tag ${item.is_locked ? 'status-rej' : 'status-ok'}">
                                    ${item.is_locked ? '🔒 VERROUILLÉ EN COURS' : '🔓 LIBRE POUR RÉDACTION'}
                                </span>
                            </div>
                            ${item.is_locked ? `
                                <div style="font-size:11px; color:var(--text-muted); line-height:1.4;">
                                    Détenu par : <strong>${escapeHTML(lockerName)}</strong><br>
                                    Verrouillé le : <span style="font-family:monospace;">${item.locked_at ? new Date(item.locked_at).toLocaleString() : ''}</span><br>
                                    Motif : <em>${escapeHTML(item.lock_reason || 'Élaboration de la section')}</em>
                                </div>
                            ` : `
                                <div style="font-size:11px; color:var(--text-dim);">
                                    Aucun contributeur ne modifie actuellement cette section.
                                </div>
                            `}
                        </div>

                        <!-- Cartouche Gating Réglementaire CTD (Jalon 2.1b) -->
                        ${(() => {
                            let itemBlocked = null;
                            if (currentDossierGatingSummary && Array.isArray(currentDossierGatingSummary.blocked_items)) {
                                itemBlocked = currentDossierGatingSummary.blocked_items.find(b => b.target_item_code === item.item_code);
                            }
                            let itemBlockingPrereq = null;
                            if (currentDossierGatingSummary && Array.isArray(currentDossierGatingSummary.blocking_prereqs)) {
                                itemBlockingPrereq = currentDossierGatingSummary.blocking_prereqs.find(p => p.item_code === item.item_code || item.item_code.startsWith(p.item_code));
                                if (item.workflow_status === 'approved_sealed') itemBlockingPrereq = null;
                            }

                            if (itemBlocked) {
                                return `
                                    <div style="background:rgba(239,68,68,0.08); border:1.5px solid #f87171; border-radius:6px; padding:10px 12px; margin-bottom:14px;">
                                        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:6px;">
                                            <span style="font-size:11.5px; font-weight:800; color:#b91c1c; display:flex; align-items:center; gap:6px;">
                                                <span>🔒</span>
                                                <span>SECTION EN ATTENTE DE DÉVERROUILLAGE (PRÉREQUIS AMONT EXIGÉS)</span>
                                            </span>
                                            <span style="background:rgba(239,68,68,0.2); color:#991b1b; font-size:10px; font-weight:700; padding:1px 6px; border-radius:4px;">Bloquée</span>
                                        </div>
                                        <div style="font-size:11px; color:var(--text-main); margin-bottom:8px; line-height:1.4;">
                                            ${escapeHTML(itemBlocked.summary_message)}
                                        </div>
                                        <div style="font-size:10.5px; color:var(--text-muted); background:var(--bg-panel); border:1px solid rgba(239,68,68,0.2); border-radius:4px; padding:6px 8px;">
                                            ${itemBlocked.unmet_prerequisites.map(u => `
                                                <div style="margin-bottom:4px;">
                                                    • <strong>Prérequis [${escapeHTML(u.required_item_code)}] :</strong> ${escapeHTML(u.blocking_reason)}<br>
                                                    <span style="color:#b91c1c; font-size:9.5px;">⚖️ Référence légale : ${escapeHTML(u.legal_ref)} (Statut actuel : ${escapeHTML(u.current_status)})</span>
                                                </div>
                                            `).join('')}
                                        </div>
                                    </div>
                                `;
                            } else if (itemBlockingPrereq) {
                                return `
                                    <div style="background:linear-gradient(135deg, rgba(245,158,11,0.12), rgba(245,158,11,0.03)); border:1.5px solid #f59e0b; border-radius:6px; padding:10px 12px; margin-bottom:14px;">
                                        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:6px;">
                                            <span style="font-size:11.5px; font-weight:800; color:#b45309; display:flex; align-items:center; gap:6px;">
                                                <span>⚡</span>
                                                <span>PIÈCE CLÉ DE VOÛTE (PRÉREQUIS BLOQUANT DU DOSSIER)</span>
                                            </span>
                                            <span style="background:#fef3c7; color:#92400e; font-size:10px; font-weight:800; padding:1px 6px; border-radius:4px; border:1px solid #f59e0b;">Prioritaire</span>
                                        </div>
                                        <div style="font-size:11.5px; color:var(--text-main); margin-bottom:6px; line-height:1.4;">
                                            Cette section est un <strong>prérequis majeur</strong> du chemin critique. Tant qu'elle n'est pas scellée en v1.0 par le Pharmacien DT, elle bloque <strong>${itemBlockingPrereq.blocks_count} autre(s) section(s)</strong>.
                                        </div>
                                        <div style="font-size:10.5px; color:var(--text-dim); background:var(--bg-panel); border:1px solid rgba(245,158,11,0.25); border-radius:4px; padding:6px 8px;">
                                            📌 <strong>Sections en attente :</strong> <code>${escapeHTML(itemBlockingPrereq.blocked_codes.join(', '))}</code>
                                        </div>
                                    </div>
                                `;
                            } else {
                                return `
                                    <div style="background:rgba(16,185,129,0.06); border:1px solid rgba(16,185,129,0.3); border-radius:6px; padding:8px 10px; margin-bottom:14px; display:flex; align-items:center; gap:6px; font-size:11px; color:var(--accent-emerald); font-weight:600;">
                                        <span>🔓</span>
                                        <span>Chemin critique : Aucun verrou BPF actif sur cette pièce. Éligible aux transitions de workflow.</span>
                                    </div>
                                `;
                            }
                        })()}

                        <!-- Actions Opérationnelles Atelier -->
                        <div style="display:flex; flex-direction:column; gap:8px; margin-bottom:14px;">
                            <div style="font-size:10.5px; font-weight:700; text-transform:uppercase; color:var(--text-dim);">Actions de Rédaction &amp; Relecture :</div>
                            <div style="display:flex; gap:6px; flex-wrap:wrap;">
                                ${!item.is_locked && !isApprovedSealed ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px;" onclick="openCheckoutModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}', '${escapeHTML(item.title_fr)}')">
                                        🔒 Verrouiller (Check-out)
                                    </button>
                                ` : ''}
                                ${item.is_locked ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px; background:var(--accent-emerald); color:white; border:none;" onclick="openCheckinModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}', '${item.current_revision}')">
                                        🔓 Restituer (Check-in)
                                    </button>
                                ` : ''}
                                <button class="btn-pill" style="font-size:11px; padding:4px 10px;" onclick="openAssignModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}', '${item.assigned_department}', '${item.due_date}', '${item.assigned_user_id || ''}')">
                                    👥 Assigner Responsabilité
                                </button>
                                ${item.workflow_status === 'drafting' ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px; background:var(--accent-blue); color:white; border:none;" onclick="submitItemForReview('${currentDossierDetail.id}', '${item.id}', '${item.item_code}')">
                                        📤 Soumettre à Revue AQ
                                    </button>
                                ` : ''}
                                ${item.workflow_status === 'under_review' ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px; background:var(--accent-amber); color:white; border:none;" onclick="openReviewDecisionModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}')">
                                        🔍 Relecture Checker (Double Regard)
                                    </button>
                                ` : ''}
                                ${item.workflow_status === 'pending_approval' ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px; background:#7e22ce; color:white; border:none;" onclick="openPdtSealModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}')">
                                        ✍️ Apposer Visa Pharmacien DT (2FA)
                                    </button>
                                ` : ''}
                            </div>
                        </div>

                        <!-- Trame Maître BPF & Piste d'Audit -->
                        <div style="display:flex; justify-content:space-between; align-items:center; padding-top:10px; border-top:1px solid var(--border-color); margin-top:auto;">
                            <button class="btn-pill" style="font-size:11px; padding:3px 8px;" onclick="openMasterTemplatesModal()">
                                📚 Trame Maître BPF
                            </button>
                            <button class="btn-pill" style="font-size:11px; padding:3px 8px;" onclick="openItemReviewsModal('${currentDossierDetail.id}', '${item.id}', '${item.item_code}')">
                                📜 Piste d'Audit des Revues
                            </button>
                        </div>
                    </div>
                `;
                return;
            }

            if (currentPreviewSubTab === 'doc') {
                // ONGLET 1 : Aperçu Pièce GED (Visualiseur BPF / Coffre-fort certifié)
                if (item.ged_document) {
                    const doc = item.ged_document;
                    preview.innerHTML = `
                        <div class="pdf-sim-page">
                            ${assignmentHeaderHTML}
                            <div class="pdf-sim-header" style="display:flex; justify-content:space-between; align-items:center;">
                                <span>📄 Pièce GED Certifiée — [${escapeHTML(item.item_code)}]</span>
                                <span class="status-tag status-ok">COFFRE-FORT SÉCURISÉ</span>
                            </div>

                            <div style="margin-top:10px; margin-bottom:12px;">
                                <div style="font-size:14px; font-weight:800; color:var(--text-main); margin-bottom:4px;">
                                    ${escapeHTML(doc.title_fr)}
                                </div>
                                <div style="display:flex; gap:8px; align-items:center; font-family:monospace; font-size:11px; font-weight:700; color:var(--accent-blue);">
                                    <span>Code : ${escapeHTML(doc.document_code || 'N/A')}</span>
                                    <span>•</span>
                                    <span>Version : ${escapeHTML(doc.current_version || 'v1.0')}</span>
                                    <span>•</span>
                                    <span>Statut : ${escapeHTML(doc.status || 'validé')}</span>
                                </div>
                            </div>

                            <!-- Volet Spécifique 1.A.4 : Contrôle des Redevances, Quittance & Change BA -->
                            ${item.item_code === '1.A.4' ? `
                                <div style="background:rgba(126,34,206,0.06); border:1.5px solid rgba(126,34,206,0.25); border-radius:6px; padding:10px 12px; margin-bottom:12px; display:flex; justify-content:space-between; align-items:center;">
                                    <div>
                                        <div style="font-size:11.5px; font-weight:800; color:#7e22ce;">🏛️ Volet 1.A.4 : Quittance Bancaire, Barème ANPP &amp; Change BA</div>
                                        <div style="font-size:10.5px; color:var(--text-muted); margin-top:2px;">${escapeHTML(item.validation_notes || 'Concordance des redevances et cours officiel Banque d\'Algérie')}</div>
                                    </div>
                                    <button class="btn-pill" style="background:#7e22ce; color:white; border:none; font-size:11px; font-weight:700; padding:4px 10px;" onclick="openRecordSlipPaymentModal('', '', 0, '${currentDossierDetail.id}')">
                                        🔍 Rapprocher / Modifier 1.A.4
                                    </button>
                                </div>
                            ` : ''}

                            <!-- Volet Spécifique 1.A.5 : Accord de Pré-soumission & Redevance ANPP -->
                            ${item.item_code === '1.A.5' ? `
                                <div style="background:rgba(37,99,235,0.06); border:1.5px solid rgba(37,99,235,0.25); border-radius:6px; padding:10px 12px; margin-bottom:12px; display:flex; justify-content:space-between; align-items:center;">
                                    <div>
                                        <div style="font-size:11.5px; font-weight:800; color:#2563eb;">📑 Volet 1.A.5 : Accord de Pré-soumission &amp; Redevances ANPP</div>
                                        <div style="font-size:10.5px; color:var(--text-muted); margin-top:2px;">${escapeHTML(item.validation_notes || 'Décision préalable ANPP et quittance des frais de pré-soumission')}</div>
                                    </div>
                                    <button class="btn-pill" style="background:#2563eb; color:white; border:none; font-size:11px; font-weight:700; padding:4px 10px;" onclick="openRecordPreSubmissionModal('${currentDossierDetail.id}')">
                                        🔍 Rapprocher / Enregistrer 1.A.5
                                    </button>
                                </div>
                            ` : ''}

                            <!-- Cartouche Intégrité CAS & Horodatage BPF -->
                            <div style="background:var(--bg-surface); border:1.5px solid var(--border-color); border-radius:6px; padding:10px; margin-bottom:14px;">
                                <div style="font-size:10.5px; font-weight:800; text-transform:uppercase; color:var(--text-muted); margin-bottom:6px;">
                                    Empreinte Cryptographique d'Origine (CAS SHA-256) :
                                </div>
                                <div style="font-family:monospace; font-size:10.5px; font-weight:700; color:#064e3b; background:#ecfdf5; padding:6px 8px; border-radius:4px; word-break:break-all; border:1.5px solid #6ee7b7;">
                                    ${escapeHTML(doc.content_hash || 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')}
                                </div>
                                <div style="display:flex; justify-content:space-between; margin-top:8px; font-size:11px; color:var(--text-main); font-weight:600;">
                                    <span>Emplacement : <code style="background:#e2e8f0; padding:1px 4px; border-radius:3px;">${escapeHTML(doc.taxonomy_path || 'GED/CTD')}</code></span>
                                    <span>Taille : <strong>${formatFileSize(doc.file_size_bytes || 245000)}</strong></span>
                                </div>
                            </div>

                            <!-- Visualiseur du document (Simulateur BPF Haute Fidélité) -->
                            <div style="flex:1; background:var(--bg-app); border:1.5px solid var(--border-color); border-radius:6px; padding:12px; margin-bottom:14px; display:flex; flex-direction:column; gap:8px;">
                                <div style="display:flex; justify-content:space-between; align-items:center; border-bottom:1.5px solid var(--border-color); padding-bottom:6px; font-size:11.5px;">
                                    <span style="font-weight:700; color:var(--text-main);">Certificat de Contrôle Qualité &amp; Conformité</span>
                                    <span style="color:var(--text-dim); font-size:10.5px; font-weight:600;">Page 1 sur 1</span>
                                </div>
                                <div style="font-size:11.5px; color:var(--text-muted); font-weight:500; line-height:1.5; padding:6px 0;">
                                    Document numérisé conforme aux spécifications du Guide CTD ANPP 2025. L'intégrité du contenu a été scellée lors de la signature électronique qualifiée.
                                </div>
                                <div style="margin-top:auto; display:flex; gap:8px;">
                                    <button class="btn-pill" style="flex:1; justify-content:center; background:var(--accent-blue); color:white; border:none; height:30px; font-weight:700;" onclick="downloadGEDVersion('${item.ged_document_id}')">
                                        📥 Télécharger le Fichier Original
                                    </button>
                                    ${!isReadOnlyInspector() ? `
                                    <button class="btn-pill" style="color:var(--accent-red); background:#fff5f5; border-color:#fca5a5; height:30px; font-weight:700;" title="Détacher la pièce du dossier" onclick="executeDetachGED('${item.id}', '${item.item_code}')" ${isLocked ? 'disabled' : ''}>
                                        ✕ Détacher
                                    </button>` : ''}
                                </div>
                            </div>

                            <div style="font-size:10.5px; color:var(--text-muted); font-weight:500; line-height:1.4; border-top:1.5px dashed var(--border-color); padding-top:8px;">
                                🔒 <strong>Validation 21 CFR Part 11 :</strong> Toute modification apportée à cette association est irrévocablement consignée dans la piste d'audit BPF avec horodatage UTC.
                            </div>
                        </div>
                    `;
                } else {
                    // Aucune pièce rattachée
                    preview.innerHTML = `
                        <div class="pdf-sim-page">
                            ${assignmentHeaderHTML}
                            <div style="text-align:center; display:flex; flex-direction:column; justify-content:center; padding:20px 20px;">
                                <div style="font-size:36px; margin-bottom:12px;">📁</div>
                                <div style="font-size:14px; font-weight:800; color:var(--text-main); margin-bottom:6px;">
                                    Aucune Pièce GED Rattachée
                                </div>
                                <div style="font-size:11.5px; color:var(--text-muted); font-weight:500; line-height:1.5; margin-bottom:16px;">
                                    L'exigence réglementaire <strong>${item.item_code}</strong> est actuellement vacante dans le coffre-fort CTD.
                                </div>
                                <div style="display:flex; gap:8px; justify-content:center; flex-wrap:wrap; margin-bottom:16px;">
                                    ${isReadOnlyInspector() ? `
                                        <div style="background:rgba(124,58,237,0.08); border:1px solid rgba(124,58,237,0.3); color:#5b21b6; border-radius:6px; padding:8px 12px; font-size:11.5px; font-weight:600;">
                                            🏛️ Mode Inspecteur ANPP (Lecture Seule) — Aucune pièce déposée pour cette rubrique.
                                        </div>
                                    ` : `
                                    ${item.item_code === '1.A.4' ? `
                                        <button class="btn-pill" style="background:#7e22ce; color:white; border:none; padding:8px 16px; font-size:11.5px; font-weight:800;" 
                                                onclick="openRecordSlipPaymentModal('', '', 0, '${currentDossierDetail.id}')"
                                                ${isLocked ? 'disabled title="Dossier verrouillé"' : ''}>
                                            🏛️ Contrôle Quittance &amp; Change BA (1.A.4)
                                        </button>
                                    ` : ''}
                                    ${item.item_code === '1.A.5' ? `
                                        <button class="btn-pill" style="background:#2563eb; color:white; border:none; padding:8px 16px; font-size:11.5px; font-weight:800;" 
                                                onclick="openRecordPreSubmissionModal('${currentDossierDetail.id}')"
                                                ${isLocked ? 'disabled title="Dossier verrouillé"' : ''}>
                                            📑 Enregistrer Accord Pré-soumission (1.A.5)
                                        </button>
                                    ` : ''}
                                    <button class="btn-pill" style="background:var(--accent-emerald); color:white; border:none; padding:8px 14px; font-size:11.5px; font-weight:700;" 
                                            onclick="openNewGEDDocModal({ dossierId: '${currentDossierDetail.id}', dossierCode: '${escapeHTML(currentDossierDetail.dossier_code)}', itemId: '${item.id}', itemCode: '${item.item_code}', itemTitle: '${escapeHTML(item.title_fr)}', itemTitleAr: '${escapeHTML(item.title_ar || '')}' })"
                                            ${isLocked ? 'disabled title="Dossier verrouillé"' : ''}>
                                        ➕ Déposer &amp; Rattacher un Fichier
                                    </button>
                                    <button class="btn-pill" style="background:var(--accent-blue); color:white; border:none; padding:8px 16px; font-size:11.5px; font-weight:700;" 
                                            onclick="openAttachGEDModal('${item.id}', '${item.item_code}', '${escapeHTML(item.title_fr)}', '${item.requirement_level}')"
                                            ${isLocked ? 'disabled title="Dossier verrouillé"' : ''}>
                                        📎 Choisir une Pièce Déjà en GED
                                    </button>
                                    <button class="btn-pill" style="background:var(--bg-sub); border:1px solid var(--border-color); padding:8px 14px; font-size:11.5px; font-weight:700;" 
                                            onclick="switchPreviewSubTab('wf')">
                                        🛠️ Ouvrir l'Atelier BPF &amp; Assigner (👥)
                                    </button>
                                    `}
                                </div>
                                <div style="font-size:11px; color:var(--text-dim); font-weight:600;">
                                    Consultez l'onglet <strong>🛠️ Atelier BPF</strong> pour l'assignation et le workflow de rédaction, ou <strong>📋 Fiche ANPP</strong> pour les textes applicables.
                                </div>
                            </div>
                        </div>
                    `;
                }
            } else {
                // ONGLET 2 : Fiche Réglementaire ANPP
                preview.innerHTML = `
                    <div class="pdf-sim-page">
                        ${assignmentHeaderHTML}
                        <div class="pdf-sim-header" style="display:flex; justify-content:space-between; align-items:center;">
                            <span>Exigence ANPP — [${escapeHTML(item.item_code)}]</span>
                            <span class="badge-req-e">${reqDesc.startsWith('Exigé') ? '[E] OBLIGATOIRE' : (reqDesc.startsWith('Facultatif') ? '[F] FACULTATIF' : '[P] PARTIEL')}</span>
                        </div>
                        <div style="font-size:14px; font-weight:800; color:var(--text-main); margin-top:10px; margin-bottom:4px;">
                            ${escapeHTML(item.title_fr)}
                        </div>
                        ${item.title_ar ? `<div style="font-size:12px; font-weight:600; color:var(--text-main); font-family:tahoma,sans-serif; margin-bottom:8px;" dir="rtl">${escapeHTML(item.title_ar)}</div>` : ''}
                        
                        <div style="font-size:11.5px; color:var(--text-main); font-weight:500; line-height:1.5; margin-bottom:12px; background:var(--bg-surface); padding:10px; border-radius:4px; border:1.5px solid var(--border-color); border-left:4px solid var(--accent-blue);">
                            ${escapeHTML(item.description_fr || 'Exigence documentaire selon le Guide CTD ANPP Juillet 2025.')}
                        </div>

                        <div style="margin-bottom:12px;">
                            <div style="font-size:10.5px; font-weight:800; text-transform:uppercase; color:var(--text-muted); margin-bottom:4px;">Niveau d'Exigence Réglementaire :</div>
                            <div style="font-size:11.5px; color:var(--text-main); font-weight:600; line-height:1.4;">${reqDesc}</div>
                        </div>

                        <div style="margin-bottom:12px;">
                            <div style="font-size:10.5px; font-weight:800; text-transform:uppercase; color:var(--text-muted); margin-bottom:4px;">Module &amp; Section CTD :</div>
                            <div style="font-size:11.5px; color:var(--text-main); font-family:monospace; font-weight:700;">Module ${item.module_number === 0 ? 'DM' : item.module_number} — ${getItemSectionInfo(item).title}</div>
                        </div>

                        <div style="margin-bottom:14px;">
                            <div style="font-size:10.5px; font-weight:800; text-transform:uppercase; color:var(--text-muted); margin-bottom:6px;">État de rattachement dans le dossier :</div>
                            ${item.ged_document ? `
                                <div style="background:#dcfce7; border:1.5px solid #4ade80; border-radius:4px; padding:8px 10px; font-size:11.5px; color:#14532d; font-weight:700;">
                                    ✓ Pièce liée : <strong>${escapeHTML(item.ged_document.title_fr)}</strong> (${escapeHTML(item.ged_document.current_version)})
                                </div>
                            ` : `
                                <div style="background:#fee2e2; border:1.5px solid #f87171; border-radius:4px; padding:8px 10px; font-size:11.5px; color:#7f1d1d; font-weight:700; display:flex; justify-content:space-between; align-items:center;">
                                    <span>⚠️ Document manquant</span>
                                    ${!isReadOnlyInspector() ? `
                                    <button class="btn-pill" style="height:22px; padding:1px 8px; font-size:10px; font-weight:700; background:var(--accent-blue); color:white; border:none;" 
                                            onclick="openAttachGEDModal('${item.id}', '${item.item_code}', '${escapeHTML(item.title_fr)}', '${item.requirement_level}')"
                                            ${isLocked ? 'disabled' : ''}>
                                        Rattacher
                                    </button>` : ''}
                                </div>
                            `}
                        </div>

                        ${item.validation_notes ? `
                            <div style="background:rgba(3,105,161,0.08); border:1.5px solid rgba(3,105,161,0.3); border-radius:4px; padding:8px; font-size:11.5px; color:var(--text-main); margin-bottom:12px; font-weight:500;">
                                <strong>Notes de conformité réglementaire :</strong> ${escapeHTML(item.validation_notes)}
                            </div>
                        ` : ''}

                        <div style="margin-top:auto; padding-top:10px; border-top:1.5px dashed var(--border-color); font-size:10.5px; color:var(--text-muted); font-weight:500;">
                            🏛️ <strong>Référence Officielle :</strong> Agence Nationale des Produits Pharmaceutiques (ANPP) — Décision d'homologation et Guide CTD Édition Juillet 2025.
                        </div>
                    </div>
                `;
            }
        }

        function previewGEDItemDoc(docID) {
            switchDomainModule('ged');
            setTimeout(() => {
                selectGEDDocument(docID);
            }, 300);
        }

        // --- Modals & Actions Dossiers ---

        async function openNewDossierModal() {
            if ((typeof hasRole === 'function' && hasRole('auditeur_inspecteur')) || (typeof hasPermission === 'function' && !hasPermission('DOSSIER_CREATE'))) {
                if (typeof showToast === 'function') showToast('Mode lecture seule : création de dossier non autorisée pour votre profil.', 'warning');
                return;
            }
            const selectEl = document.getElementById("nd-product-select");
            selectEl.innerHTML = '<option value="">Chargement des produits...</option>';

            try {
                const resMed = await fetch('/api/v1/medicines');
                const dataMed = await resMed.json();
                const meds = dataMed.medicines || [];

                const resDM = await fetch('/api/v1/medical-devices');
                const dataDM = await resDM.json();
                const dms = dataDM.devices || dataDM.medical_devices || [];

                window._cachedMeds = meds;
                window._cachedDMs = dms;

                updateProductSelectOptions();

                const year = new Date().getFullYear();
                const rand = Math.floor(100 + Math.random() * 900);
                document.getElementById("nd-dossier-code").value = `DOS-${year}-ANPP-${rand}`;
                document.getElementById("nd-internal-ref").value = `REF-SANAD-${year}-${rand}`;

                document.getElementById("modal-new-dossier").classList.add("open");
            } catch(e) {
                showNotifyModal("Erreur", "Impossible de charger le référentiel des produits : " + e.message, "⚠️");
            }
        }

        function onNewDossierProcChange() {
            const proc = document.getElementById("nd-procedure-code").value;
            const pTypeEl = document.getElementById("nd-product-type");
            const classifBox = document.getElementById("nd-classif-options");
            if (classifBox) {
                classifBox.style.display = (proc === 'CLASSIF_PRODUIT') ? 'block' : 'none';
            }
            if (proc === 'HOMOLOG_DM' || proc === 'CLASSIF_PRODUIT') {
                pTypeEl.value = 'dispositif_medical';
            } else {
                pTypeEl.value = 'medicament';
            }
            updateProductSelectOptions();
        }

        function onNewDossierProductTypeChange() {
            const pType = document.getElementById("nd-product-type").value;
            const procEl = document.getElementById("nd-procedure-code");
            if (procEl && procEl.value !== 'CLASSIF_PRODUIT') {
                if (pType === 'dispositif_medical' && procEl.value !== 'HOMOLOG_DM') {
                    procEl.value = 'HOMOLOG_DM';
                } else if (pType === 'medicament' && procEl.value === 'HOMOLOG_DM') {
                    procEl.value = 'NI';
                }
            }
            updateProductSelectOptions();
        }

        function updateProductSelectOptions() {
            const pType = document.getElementById("nd-product-type").value;
            const proc = document.getElementById("nd-procedure-code") ? document.getElementById("nd-procedure-code").value : '';
            const selectEl = document.getElementById("nd-product-select");
            selectEl.innerHTML = '';

            if (proc === 'CLASSIF_PRODUIT') {
                const optNone = document.createElement("option");
                optNone.value = "";
                optNone.textContent = "-- Produit frontière / Non encore référencé (Optionnel Note 41-2026) --";
                selectEl.appendChild(optNone);
            }

            if (pType === 'medicament') {
                const meds = window._cachedMeds || [];
                if (meds.length === 0 && proc !== 'CLASSIF_PRODUIT') {
                    selectEl.innerHTML = '<option value="">Aucun médicament disponible dans le référentiel</option>';
                    return;
                }
                meds.forEach(m => {
                    const opt = document.createElement("option");
                    opt.value = m.id;
                    opt.textContent = `${m.brand_name_fr} (${m.dci_fr || 'DCI'} - ${m.dosage_fr || ''} - ${m.origin_type || 'local'})`;
                    selectEl.appendChild(opt);
                });
            } else {
                const dms = window._cachedDMs || [];
                if (dms.length === 0 && proc !== 'CLASSIF_PRODUIT') {
                    selectEl.innerHTML = '<option value="">Aucun dispositif médical disponible</option>';
                    return;
                }
                dms.forEach(dm => {
                    const opt = document.createElement("option");
                    opt.value = dm.id;
                    const originLbl = (dm.origin_type === 'fabrication_locale') ? 'Fabrication Locale' : 'Importé';
                    opt.textContent = `${dm.commercial_name_fr} (Classe ${dm.dm_class} - ${dm.is_sterile ? 'Stérile' : 'Non stérile'} - ${originLbl})`;
                    selectEl.appendChild(opt);
                });
            }
        }

        async function executeCreateDossier() {
            const code = document.getElementById("nd-dossier-code").value.trim();
            const proc = document.getElementById("nd-procedure-code").value;
            const pType = document.getElementById("nd-product-type").value;
            const productID = document.getElementById("nd-product-select").value;
            const internalRef = document.getElementById("nd-internal-ref").value.trim();
            const targetDate = document.getElementById("nd-target-date").value;
            const notes = document.getElementById("nd-notes").value.trim();

            if (!code) {
                showNotifyModal("Champ Requis", "Le code unique du dossier est obligatoire.", "⚠️");
                return;
            }
            if (!productID && proc !== 'CLASSIF_PRODUIT') {
                showNotifyModal("Champ Requis", "Veuillez sélectionner un produit du référentiel.", "⚠️");
                return;
            }

            const payload = {
                dossier_code: code,
                procedure_code: proc,
                product_type: pType,
                internal_reference: internalRef || code,
                submission_notes: notes || null
            };

            if (proc === 'CLASSIF_PRODUIT') {
                const classifOriginEl = document.getElementById("nd-classif-origin");
                const classifPharmaEl = document.getElementById("nd-classif-pharma-est");
                payload.origin_type = classifOriginEl ? classifOriginEl.value : 'fabrication_locale';
                payload.is_pharma_establishment = classifPharmaEl ? (classifPharmaEl.value === 'true') : true;
            }

            if (productID) {
                if (pType === 'medicament') {
                    payload.medicine_id = productID;
                } else {
                    payload.medical_device_id = productID;
                }
            }

            if (targetDate) {
                payload.target_deposit_date = targetDate;
            }

            try {
                const res = await fetch('/api/v1/dossiers', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload)
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Échec de création");
                }

                const created = await res.json();
                closeModal('modal-new-dossier');
                showNotifyModal(
                    "Dossier ANPP Généré avec Succès",
                    `Le dossier <strong>${created.dossier_code}</strong> a été créé avec sa checklist CTD complète.<br>
                    Nombre d'exigences générées : <strong>${created.items ? created.items.length : '40+'}</strong> pièces.`,
                    "📋"
                );

                selectedDossierId = created.id;
                await loadDossiers();
            } catch(e) {
                showNotifyModal("Erreur de Création", e.message, "⚠️");
            }
        }

        async function openAttachGEDModal(itemId, itemCode, itemTitle, reqLvl) {
            if (isReadOnlyInspector()) {
                if (typeof showToast === 'function') showToast('Mode Inspecteur ANPP (Lecture Seule) : rattachement GED interdit.', 'warning');
                return;
            }
            selectedDossierItemId = itemId;
            document.getElementById("attach-item-id").value = itemId;
            document.getElementById("attach-item-code").innerText = itemCode;
            document.getElementById("attach-item-title").innerText = itemTitle;
            
            const badgeEl = document.getElementById("attach-item-badge");
            badgeEl.className = reqLvl === 'E' ? 'badge-req-e' : (reqLvl === 'F' ? 'badge-req-f' : 'badge-req-p');
            badgeEl.innerText = `[${reqLvl}] ${reqLvl === 'E' ? 'Exigé' : 'Facultatif'}`;

            const selectEl = document.getElementById("attach-ged-doc-select");
            selectEl.innerHTML = '<option value="">Chargement des pièces de la GED...</option>';

            document.getElementById("modal-attach-ged").classList.add("open");

            try {
                const res = await fetch('/api/v1/ged/documents?limit=100');
                const data = await res.json();
                const docs = data.documents || data.items || [];
                
                selectEl.innerHTML = '<option value="">-- Sélectionner un document validé --</option>';
                docs.forEach(d => {
                    const opt = document.createElement("option");
                    opt.value = d.id;
                    opt.textContent = `[${d.document_code || 'SANS-CODE'}] ${d.title_fr} (${d.current_version} - ${d.status})`;
                    selectEl.appendChild(opt);
                });
            } catch(e) {
                selectEl.innerHTML = '<option value="">Erreur de chargement des documents</option>';
            }
        }

        function openNewGEDDocModalFromAttachModal() {
            const itemId = document.getElementById("attach-item-id").value;
            const itemCode = document.getElementById("attach-item-code").innerText;
            const itemTitle = document.getElementById("attach-item-title").innerText;
            closeModal('modal-attach-ged');
            if (typeof openNewGEDDocModal === 'function') {
                openNewGEDDocModal({
                    dossierId: currentDossierDetail ? currentDossierDetail.id : '',
                    dossierCode: currentDossierDetail ? currentDossierDetail.dossier_code : '',
                    itemId: itemId,
                    itemCode: itemCode,
                    itemTitle: itemTitle
                });
            }
        }

        async function executeAttachGED() {
            const itemId = document.getElementById("attach-item-id").value;
            const gedDocId = document.getElementById("attach-ged-doc-select").value;
            const notes = document.getElementById("attach-notes").value.trim();

            if (!gedDocId) {
                showNotifyModal("Document Requis", "Veuillez sélectionner un document de la GED à rattacher.", "⚠️");
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/items/${itemId}/attach`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        ged_document_id: gedDocId,
                        notes: notes || null
                    })
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Rattachement impossible");
                }

                closeModal('modal-attach-ged');
                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
                renderDossiersTree();
            } catch(e) {
                showNotifyModal("Échec de Rattachement", e.message, "⚠️");
            }
        }

        async function executeDetachGED(itemId, itemCode) {
            if (isReadOnlyInspector()) {
                if (typeof showToast === 'function') showToast('Mode Inspecteur ANPP (Lecture Seule) : détachement GED interdit.', 'warning');
                return;
            }
            if (!(await showConfirmModal("Détacher Pièce GED", `Détacher la pièce associée à l'exigence [${itemCode}] ?`, { icon: "🔗", danger: true, confirmText: "Détacher" }))) {
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/items/${itemId}/detach`, {
                    method: 'POST'
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Détachement impossible");
                }

                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
                renderDossiersTree();
            } catch(e) {
                showNotifyModal("Échec de Détachement", e.message, "⚠️");
            }
        }

        function openSignPDTModal() {
            if (typeof hasPermission === 'function' && !hasPermission('DOC_APPROVE_PDT')) {
                showNotifyModal(
                    "Accès Refusé (Exclusivité 1.A.7)",
                    `<div style="display:flex; flex-direction:column; gap:8px;">
                        <div style="color:var(--accent-red); font-weight:700;">
                            🚫 Visa réservé exclusivement au Pharmacien Directeur Technique
                        </div>
                        <div style="font-size:11px; color:var(--text-main);">
                            Conformément à l'Arrêté ministériel du 10 décembre 2020 et au Décret 21-82, seul le Pharmacien DT titulaire de la décision nominative MIPH (1.A.7) peut apposer la signature d'approbation d'AMM.
                        </div>
                    </div>`,
                    "💊",
                    "Fermer"
                );
                return;
            }
            if (!currentDossierDetail) return;
            if (currentDossierDetail.pdt_signed_at) {
                showNotifyModal("Dossier Déjà Signé", "Ce dossier a déjà reçu le visa officiel du Pharmacien Directeur Technique.", "ℹ️");
                return;
            }
            if (currentDossierDetail.completeness_percent < 100) {
                showNotifyModal(
                    "Verrouillage de Conformité BPF",
                    `Le visa du Pharmacien Directeur Technique exige une complétude stricte de <strong>100%</strong>.<br>
                    Complétude actuelle : <strong>${currentDossierDetail.completeness_percent}%</strong>.<br>
                    Toutes les pièces obligatoires [E] doivent être rattachées avant signature.`,
                    "⚠️"
                );
                return;
            }

            document.getElementById("sign-pdt-dossier-code").innerText = currentDossierDetail.dossier_code;
            document.getElementById("sign-pdt-completeness").innerText = `${currentDossierDetail.completeness_percent}% (Conforme BPF)`;
            document.getElementById("sign-pdt-password").value = '';
            document.getElementById("modal-sign-dossier-pdt").classList.add("open");
        }

        async function executeSignDossierPDT() {
            const password = document.getElementById("sign-pdt-password").value;
            const totp = document.getElementById("sign-pdt-totp").value.trim();

            if (!password) {
                showNotifyModal("Re-authentification Obligatoire", "Veuillez saisir votre mot de passe pour apposer le visa légal 21 CFR Part 11.", "⚠️");
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/sign-pdt`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        password: password,
                        totp_code: totp || null
                    })
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Signature rejetée");
                }

                const signed = await res.json();
                closeModal('modal-sign-dossier-pdt');

                showNotifyModal(
                    "Visa PDT Apposé — Dossier Verrouillé pour Dépôt ANPP",
                    `Le dossier <strong>${signed.dossier_code}</strong> a reçu le visa officiel de conformité du Pharmacien Directeur Technique.<br>
                    Empreinte cryptographique inaltérable (21 CFR Part 11) :<br>
                    <code style="word-break:break-all; font-size:10px;">${signed.pdt_signature_seal}</code>`,
                    "✅"
                );

                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
                await loadDossiers();
            } catch(e) {
                showNotifyModal("Échec du Visa PDT", e.message, "⚠️");
            }
        }

        function openRecordDepositModal() {
            if (!currentDossierDetail) return;
            if (!currentDossierDetail.pdt_signed_at) {
                showNotifyModal("Visa PDT Préalable Requis", "Le dossier doit obligatoirement avoir reçu le visa officiel du Pharmacien Directeur Technique avant d'enregistrer le dépôt auprès de l'ANPP.", "⚠️");
                return;
            }

            document.getElementById("dep-receipt-ref").value = '';
            document.getElementById("dep-receipt-date").value = new Date().toISOString().substring(0, 10);
            document.getElementById("dep-official-ref").value = '';
            document.getElementById("dep-notes").value = '';

            document.getElementById("modal-record-deposit").classList.add("open");
        }

        async function executeRecordDeposit() {
            const receiptRef = document.getElementById("dep-receipt-ref").value.trim();
            const receiptDate = document.getElementById("dep-receipt-date").value;
            const officialRef = document.getElementById("dep-official-ref").value.trim();
            const notes = document.getElementById("dep-notes").value.trim();

            if (!receiptRef) {
                showNotifyModal("Champ Requis", "Le numéro de récépissé ou quittance de dépôt ANPP est obligatoire.", "⚠️");
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/status`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        status: 'depose_anpp',
                        deposit_receipt_ref: receiptRef,
                        deposit_receipt_date: receiptDate || null,
                        anpp_official_reference: officialRef || null,
                        submission_notes: notes || null
                    })
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Mise à jour impossible");
                }

                closeModal('modal-record-deposit');
                showNotifyModal(
                    "Dépôt ANPP Enregistré",
                    `Le dossier est officiellement marqué comme <strong>DÉPOSÉ AUPRÈS DE L'ANPP</strong>.<br>
                    Récépissé : <code>${receiptRef}</code>`,
                    "🏛️"
                );

                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
                await loadDossiers();
            } catch(e) {
                showNotifyModal("Erreur Enregistrement Dépôt", e.message, "⚠️");
            }
        }

        function renderEmptyDossierView() {
            if (typeof currentDomain !== 'undefined' && currentDomain !== 'ctd') return;
            const tableContainer = document.querySelector('.table-container');
            const isInsp = typeof hasRole === 'function' && hasRole('auditeur_inspecteur');
            const canCreate = !isInsp && (typeof hasPermission !== 'function' || hasPermission('DOSSIER_CREATE'));
            if (tableContainer) {
                tableContainer.innerHTML = `
                    <div style="padding:40px; text-align:center; color:var(--text-muted);">
                        <div style="font-size:36px; margin-bottom:12px;">${isInsp ? '🏛️' : '📋'}</div>
                        <div style="font-size:14px; font-weight:600; color:var(--text-main); margin-bottom:6px;">${isInsp ? 'Aucun dossier CTD activé dans votre Salle d\'Inspection' : 'Aucun dossier réglementaire trouvé'}</div>
                        <div style="font-size:12px; margin-bottom:16px;">${isInsp ? 'Contactez le Pharmacien Directeur Technique pour ouvrir ou prolonger une session dans la Salle d\'Inspection Virtuelle.' : 'Créez un nouveau dossier pour générer la checklist officielle ANPP (Guide CTD Juillet 2025).'}</div>
                        ${canCreate ? `
                        <button class="btn-pill" style="background:var(--accent-blue); color:white; border:none; padding:8px 16px; font-size:12px;" onclick="openNewDossierModal()">
                            ➕ Créer un Dossier ANPP
                        </button>` : ''}
                    </div>
                `;
            }
        }

        // ========================================================================
        // GESTION DE L'ÉQUIPE & HABILITATIONS SECRET DU DOSSIER (Need-to-Know)
        // ========================================================================

        async function openDossierMembersModal() {
            if (!selectedDossierId) {
                showNotifyModal("Aucun dossier sélectionné", "Veuillez d'abord sélectionner un dossier CTD dans l'arborescence.", "ℹ️");
                return;
            }

            const modal = document.getElementById("modal-dossier-members");
            if (!modal) return;
            modal.classList.add("open");

            const subtitle = document.getElementById("dossier-members-subtitle");
            if (subtitle && currentDossierDetail) {
                subtitle.innerHTML = `Dossier : <strong style="color:var(--accent-blue); font-family:monospace;">${escapeHTML(currentDossierDetail.dossier_code)}</strong> (${escapeHTML(currentDossierDetail.internal_reference)}) — Need-to-Know BPF`;
            }

            // Vérifier si l'utilisateur courant peut affecter (Directeur Technique, RA ou Admin Labo)
            const canManage = typeof hasRole === 'function' && (
                hasRole('directeur_technique') || 
                hasRole('responsable_affaires_reglementaires') || 
                hasRole('admin_laboratoire')
            );

            const formContainer = document.getElementById("form-assign-member-container");
            if (formContainer) {
                formContainer.style.display = canManage ? 'block' : 'none';
            }

            await loadDossierMembers();
            if (canManage) {
                await loadAssignableUsers();
            }
        }

        async function loadDossierMembers() {
            const tbody = document.getElementById("dossier-members-tbody");
            const countBadge = document.getElementById("dossier-members-count");
            if (!tbody) return;

            tbody.innerHTML = `<tr><td colspan="6" style="text-align:center; padding:15px; color:var(--text-muted);">Chargement de l'équipe...</td></tr>`;

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/members`);
                if (!res.ok) {
                    throw new Error("Impossible de charger les membres");
                }
                const data = await res.json();
                const members = data.members || [];

                if (countBadge) {
                    countBadge.textContent = `${members.length} habilité(s)`;
                }

                if (members.length === 0) {
                    tbody.innerHTML = `<tr><td colspan="6" style="text-align:center; padding:15px; color:var(--text-muted); font-style:italic;">Aucun collaborateur opérationnel affecté à ce dossier. Seule la direction (PDT, RA Lead) a accès par défaut.</td></tr>`;
                    return;
                }

                const canManage = typeof hasRole === 'function' && (
                    hasRole('directeur_technique') || 
                    hasRole('responsable_affaires_reglementaires') || 
                    hasRole('admin_laboratoire')
                );

                tbody.innerHTML = members.map(m => {
                    const roleLabel = formatRoleInDossier(m.role_in_dossier);
                    const finBadge = m.can_view_financials 
                        ? `<span class="status-tag" style="background:#fee2e2; color:#b91c1c; border:1px solid #f87171; font-weight:700;">LEVÉ (Visible)</span>`
                        : `<span class="status-tag status-rej">MASQUÉ 🔒</span>`;

                    const indBadge = m.can_view_industrial_secret 
                        ? `<span class="status-tag" style="background:#f3e8ff; color:#7e22ce; border:1px solid #c084fc; font-weight:700;">AUTORISÉ 🛡️</span>`
                        : `<span class="status-tag status-rej">MASQUÉ 🔒</span>`;

                    let expiryText = `<span style="color:var(--text-dim); font-size:11px;">Permanent</span>`;
                    if (m.expires_at) {
                        const d = new Date(m.expires_at);
                        expiryText = `<span style="font-family:monospace; font-size:11px; color:var(--accent-amber); font-weight:600;">${d.toISOString().split('T')[0]}</span>`;
                    }

                    const actionBtn = canManage ? `
                        <button class="btn-pill" style="height:22px; padding:1px 6px; font-size:10px; color:var(--accent-red); background:#fff5f5; border-color:#fca5a5;" 
                                onclick="executeRemoveMember('${m.user_id}')" title="Révoquer l'accès">
                            Révoquer ✕
                        </button>
                    ` : `—`;

                    return `
                        <tr style="border-bottom:1px solid var(--border-color);">
                            <td style="padding:6px 10px;">
                                <div style="font-weight:700; color:var(--text-main);">${escapeHTML(m.user_first_name || '')} ${escapeHTML(m.user_last_name || '')}</div>
                                <div style="font-family:monospace; font-size:10.5px; color:var(--accent-blue);">${escapeHTML(m.user_email || '')}</div>
                            </td>
                            <td style="padding:6px 10px; font-weight:600; color:var(--text-main); font-size:11px;">${roleLabel}</td>
                            <td style="padding:6px 10px; text-align:center;">${finBadge}</td>
                            <td style="padding:6px 10px; text-align:center;">${indBadge}</td>
                            <td style="padding:6px 10px;">${expiryText}</td>
                            <td style="padding:6px 10px; text-align:center;">${actionBtn}</td>
                        </tr>
                    `;
                }).join('');

            } catch (e) {
                tbody.innerHTML = `<tr><td colspan="6" style="text-align:center; padding:15px; color:var(--accent-red);">Erreur: ${escapeHTML(e.message)}</td></tr>`;
            }
        }

        function formatRoleInDossier(roleCode) {
            const map = {
                'contributeur_qa': '🛡️ Qualité BPF (M1/M3)',
                'contributeur_rd': '🔬 R&D / Galénique (M3)',
                'consultant_cro': '🤝 Expert CRO Tiers',
                'lead_ra': '📋 Chef Projet RA Adjoint',
                'auditeur': '🔍 Auditeur Qualité'
            };
            return map[roleCode] || escapeHTML(roleCode || 'Contributeur');
        }

        async function loadAssignableUsers() {
            const select = document.getElementById("assign-user-select");
            if (!select) return;

            try {
                const res = await fetch('/api/v1/admin/users');
                if (!res.ok) return;
                const data = await res.json();
                const users = data.users || [];

                select.innerHTML = '<option value="">-- Choisir un collaborateur --</option>' + users.map(u => {
                    return `<option value="${u.id}">${escapeHTML(u.first_name)} ${escapeHTML(u.last_name)} (${escapeHTML(u.email)} - ${escapeHTML(u.role)})</option>`;
                }).join('');
            } catch(e) {
                console.error("loadAssignableUsers", e);
            }
        }

        async function executeAssignMember() {
            if (!selectedDossierId) return;

            const userSelect = document.getElementById("assign-user-select");
            const roleSelect = document.getElementById("assign-role-in-dossier");
            const expInput = document.getElementById("assign-expires-at");
            const notesInput = document.getElementById("assign-notes");
            const canFinCheck = document.getElementById("assign-can-financials");
            const canIndCheck = document.getElementById("assign-can-industrial");

            if (!userSelect || !userSelect.value) {
                showNotifyModal("Validation", "Veuillez sélectionner un utilisateur à affecter.", "⚠️");
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/members`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        user_id: userSelect.value,
                        role_in_dossier: roleSelect.value,
                        can_view_financials: canFinCheck ? canFinCheck.checked : false,
                        can_view_industrial_secret: canIndCheck ? canIndCheck.checked : true,
                        expires_at: expInput && expInput.value ? expInput.value : null,
                        notes: notesInput && notesInput.value ? notesInput.value : null
                    })
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Échec de l'affectation");
                }

                showNotifyModal("Habilitation Enregistrée", "Le collaborateur a été affecté au dossier avec ses prérogatives de secret.", "🛡️");
                // Reset form
                userSelect.value = '';
                if (expInput) expInput.value = '';
                if (notesInput) notesInput.value = '';

                await loadDossierMembers();
            } catch(e) {
                showNotifyModal("Erreur Affectation", e.message, "⚠️");
            }
        }

        async function executeRemoveMember(userId) {
            if (!selectedDossierId || !userId) return;

            if (!(await showConfirmModal("Révocation d'Accès", "Confirmez-vous la révocation immédiate des accès de ce collaborateur sur ce dossier ?", { icon: "🔒", danger: true, confirmText: "Révoquer" }))) {
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/members/${userId}`, {
                    method: 'DELETE'
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Révocation impossible");
                }

                showNotifyModal("Accès Révoqué", "L'affectation et les habilitations ont été supprimées avec succès.", "✅");
                await loadDossierMembers();
            } catch(e) {
                showNotifyModal("Erreur Révocation", e.message, "⚠️");
            }
        }

        // =========================================================================
        // MOTEUR DE RÉTROPLANNING DYNAMIQUE INVERSÉ (SMART PLANNING ANPP - CDC 7.4.3.6)
        // =========================================================================

        function getSmartPlanningHealthStyles(health) {
            const healthMap = {
                'COMPLETED': { bg: 'rgba(16,185,129,0.12)', border: '#10b981', text: '#059669', badgeBg: '#10b981', icon: '✅' },
                'ON_TRACK': { bg: 'rgba(16,185,129,0.08)', border: 'rgba(16,185,129,0.35)', text: '#059669', badgeBg: '#10b981', icon: '🟢' },
                'WARNING_TIGHT': { bg: 'rgba(245,158,11,0.08)', border: 'rgba(245,158,11,0.45)', text: '#d97706', badgeBg: '#f59e0b', icon: '🟡' },
                'CRITICAL_DELAY': { bg: 'rgba(249,115,22,0.10)', border: '#f97316', text: '#ea580c', badgeBg: '#f97316', icon: '🟠' },
                'FATAL_BLOCK': { bg: 'rgba(239,68,68,0.12)', border: '#ef4444', text: '#dc2626', badgeBg: '#ef4444', icon: '🔴' }
            };
            return healthMap[health] || healthMap['ON_TRACK'];
        }

        function findChecklistItem(targetCode, milestoneCode, items) {
            if (!items || items.length === 0) return null;
            const isDM = items.some(it => (it.item_code || '').startsWith('DM.'));

            // Normalisation robuste du code de jalon
            const normM = (milestoneCode || '').toUpperCase().replace(/-/g, '_');

            // 1. Dossier Dispositif Médical
            if (isDM) {
                if (targetCode && items.some(it => it.item_code === targetCode || (it.item_code || '').startsWith(targetCode))) {
                    return items.find(it => it.item_code === targetCode || (it.item_code || '').startsWith(targetCode));
                }
                const dmMap = {
                    'J_240_STABILITIES_ZONE_IVB': ['DM.S.2', 'DM.S.1', 'DM.T.1', 'DM.T.3'],
                    'J-240_ZONE_IVB': ['DM.S.2', 'DM.S.1', 'DM.T.1', 'DM.T.3'],
                    '3.2.P.8': ['DM.S.2', 'DM.S.1', 'DM.T.1', 'DM.T.3'],
                    '3.2.S.7': ['DM.S.2', 'DM.S.1', 'DM.T.1'],
                    '3.2.P': ['DM.S.2', 'DM.S.1', 'DM.T.1', 'DM.T.3'],
                    '3.2.S': ['DM.S.2', 'DM.S.1', 'DM.T.1'],
                    '1.P.9': ['DM.S.2', 'DM.S.1', 'DM.T.1'],
                    'DM.S.2': ['DM.S.2', 'DM.S.1', 'DM.T.1'],
                    'DM.S.1': ['DM.S.1', 'DM.S.2', 'DM.T.1'],
                    'DM.T.1': ['DM.T.1', 'DM.T.2', 'DM.T.3'],
                    'DM.T.2': ['DM.T.2', 'DM.T.1'],
                    'DM.T.3': ['DM.T.3', 'DM.T.1', 'DM.Q.1'],
                    'DM.T.4': ['DM.T.3', 'DM.T.1', 'DM.S.2'],
                    'J_150_QOS_CHECKER_REVIEW': ['DM.Q.1', 'DM.Q.2', 'DM.Q.3', 'DM.T.3', 'DM.T.2'],
                    'J-150_QOS_CHECKER': ['DM.Q.1', 'DM.Q.2', 'DM.Q.3', 'DM.T.3', 'DM.T.2'],
                    '2.3': ['DM.Q.1', 'DM.Q.2'],
                    '2.Overview': ['DM.Q.1', 'DM.Q.2', 'DM.T.3'],
                    '3.2.P.3.5': ['DM.T.3', 'DM.Q.1'],
                    '3.2.P.5': ['DM.T.3', 'DM.Q.1'],
                    'DM.Q.1': ['DM.Q.1', 'DM.Q.2', 'DM.Q.3'],
                    'DM.Q.2': ['DM.Q.2', 'DM.Q.1', 'DM.Q.3'],
                    'DM.Q.3': ['DM.Q.3', 'DM.Q.1', 'DM.Q.2'],
                    'J_60_ETASJIL_APPOINTMENT': ['DM.A.1', 'DM.A.2', 'DM.A.5'],
                    'J-60_ETASJIL_RDV': ['DM.A.1', 'DM.A.2', 'DM.A.5'],
                    '1.A.1': ['DM.A.1', 'DM.A.2'],
                    '1.A.2': ['DM.A.2', 'DM.A.1'],
                    'DM.A.1': ['DM.A.1', 'DM.A.2'],
                    'DM.A.2': ['DM.A.2', 'DM.A.1'],
                    'J_30_LEAFLET_AND_FEES': ['DM.I.1', 'DM.A.5', 'DM.I.2'],
                    'J-30_LEAFLET_FEES': ['DM.I.1', 'DM.A.5', 'DM.I.2'],
                    '1.P.1': ['DM.I.1'],
                    '1.P.2.1': ['DM.I.1', 'DM.I.2'],
                    '1.P.2.2': ['DM.I.1', 'DM.I.2'],
                    '1.A.4': ['DM.A.5'],
                    '1.P.4': ['DM.T.3'],
                    'DM.I.1': ['DM.I.1', 'DM.I.2'],
                    'DM.I.2': ['DM.I.2', 'DM.I.1'],
                    'DM.A.5': ['DM.A.5', 'DM.A.1'],
                    'J_15_PDT_VISA_PACKAGE_SEAL': ['DM.A.3', 'DM.A.1', 'DM.A.4'],
                    'J-15_PDT_VISA_SEAL': ['DM.A.3', 'DM.A.1', 'DM.A.4'],
                    '1.A.7': ['DM.A.3', 'DM.A.1'],
                    '1.P.3': ['DM.T.3'],
                    '1.P.8': ['DM.A.3'],
                    'DM.A.3': ['DM.A.3', 'DM.A.1'],
                    'DM.A.4': ['DM.A.4', 'DM.A.1'],
                    'J_0_ANPP_DEPOSIT_DEADLINE': ['DM.A.1', 'DM.A.5', 'DM.A.3'],
                    'J-0_ANPP_DEPOSIT': ['DM.A.1', 'DM.A.5', 'DM.A.3'],
                    '1.A.3': ['DM.A.1']
                };

                let candidates = (targetCode && dmMap[targetCode]) || (milestoneCode && dmMap[milestoneCode]) || (normM && dmMap[normM]) || [];
                if (candidates.length === 0 && normM) {
                    if (normM.includes('240')) candidates = dmMap['J_240_STABILITIES_ZONE_IVB'];
                    else if (normM.includes('150')) candidates = dmMap['J_150_QOS_CHECKER_REVIEW'];
                    else if (normM.includes('60')) candidates = dmMap['J_60_ETASJIL_APPOINTMENT'];
                    else if (normM.includes('30')) candidates = dmMap['J_30_LEAFLET_AND_FEES'];
                    else if (normM.includes('15')) candidates = dmMap['J_15_PDT_VISA_PACKAGE_SEAL'];
                    else if (normM.includes('_0') || normM.includes('-0')) candidates = dmMap['J_0_ANPP_DEPOSIT_DEADLINE'];
                }

                for (const c of candidates) {
                    const found = items.find(it => it.item_code === c || (it.item_code || '').startsWith(c));
                    if (found) return found;
                }
                // Si aucune correspondance DM n'a été trouvée dans le dictionnaire, chercher par affinité
                if (normM.includes('240') || targetCode === '3.2.P' || targetCode === '1.P.9' || targetCode === '3.2.P.8') {
                    const stabItem = items.find(it => it.item_code === 'DM.S.2' || it.item_code === 'DM.S.1' || it.item_code === 'DM.T.1' || (it.item_code || '').startsWith('DM.S'));
                    if (stabItem) return stabItem;
                }
                return null;
            }

            // 2. Dossier Médicament (Pharma CTD)
            // Étape 2.1 : Correspondance exacte
            if (targetCode) {
                let item = items.find(it => it.item_code === targetCode);
                if (item) return item;

                // Étape 2.2 : L'item commence par targetCode (ex: "1.P.1.1" pour targetCode "1.P.1")
                item = items.find(it => (it.item_code || '').startsWith(targetCode));
                if (item) return item;

                // Étape 2.3 : targetCode commence par l'item (ex: "3.2.P.8" commence par "3.2.P", "3.2.S.7" commence par "3.2.S")
                item = items.find(it => it.item_code && targetCode.startsWith(it.item_code));
                if (item) return item;
            }

            // Étape 2.4 : Dictionnaire des équivalences CTD Algérie
            const pharmaAliases = {
                '3.2.P.8': ['3.2.P', '1.P.9', '3.2.S', '3.2.R'],
                '3.2.S.7': ['3.2.S', '3.2.P'],
                '3.2.P.5': ['3.2.P', '1.P.5', '1.P.4'],
                '3.2.P.3.5': ['3.2.P.3.5', '3.2.P', '1.P.8'],
                '2.3': ['2.Overview', '3.2.P', '3.2.S'],
                '1.P.1': ['1.P.2.2', '1.P.2.1', '1.P.1.1', '1.P.1.2'],
                '1.P.2': ['1.P.2.2', '1.P.2.1', '1.P.2.3'],
                '1.P.2.1': ['1.P.2.1', '1.P.2.2', '1.P.1.1'],
                '1.P.2.2': ['1.P.2.2', '1.P.2.1', '1.P.1.2'],
                '1.P.8': ['1.P.8', '1.A.7', '3.2.P'],
                '1.P.9': ['1.P.9', '3.2.P', '1.A.7'],
                '1.A.1': ['1.A.1', '1.A.2', '1.A.3'],
                '1.A.2': ['1.A.2', '1.A.1', '1.A.3'],
                '1.A.3': ['1.A.3', '1.A.1', '1.A.2'],
                '1.A.7': ['1.A.7', '1.A.3', '1.P.3'],
                '1.P.3': ['1.P.3', '1.A.7']
            };

            if (targetCode && pharmaAliases[targetCode]) {
                for (const alias of pharmaAliases[targetCode]) {
                    const found = items.find(it => it.item_code === alias || (it.item_code || '').startsWith(alias) || alias.startsWith(it.item_code || ''));
                    if (found) return found;
                }
            }

            // Étape 2.5 : Résolution par code de jalon officiel
            if (milestoneCode || normM) {
                const milestonePharmaMap = {
                    'J_240_STABILITIES_ZONE_IVB': ['3.2.P', '1.P.9', '3.2.S', '3.2.R'],
                    'J-240_ZONE_IVB': ['3.2.P', '1.P.9', '3.2.S', '3.2.R'],
                    'J_150_QOS_CHECKER_REVIEW': ['2.Overview', '3.2.P.3.5', '3.2.P', '3.2.R'],
                    'J-150_QOS_CHECKER': ['2.Overview', '3.2.P.3.5', '3.2.P', '3.2.R'],
                    'J_60_ETASJIL_APPOINTMENT': ['1.A.1', '1.A.2', '1.A.3'],
                    'J-60_ETASJIL_RDV': ['1.A.1', '1.A.2', '1.A.3'],
                    'J_30_LEAFLET_AND_FEES': ['1.P.2.2', '1.P.2.1', '1.A.4', '1.P.1.1', '1.P.4'],
                    'J-30_LEAFLET_FEES': ['1.P.2.2', '1.P.2.1', '1.A.4', '1.P.1.1', '1.P.4'],
                    'J_15_PDT_VISA_PACKAGE_SEAL': ['1.A.7', '1.A.3', '1.P.3', '1.P.8', '1.P.9'],
                    'J-15_PDT_VISA_SEAL': ['1.A.7', '1.A.3', '1.P.3', '1.P.8', '1.P.9'],
                    'J_0_ANPP_DEPOSIT_DEADLINE': ['1.A.3', '1.A.1', '1.A.2'],
                    'J-0_ANPP_DEPOSIT': ['1.A.3', '1.A.1', '1.A.2']
                };
                let mCandidates = (milestoneCode && milestonePharmaMap[milestoneCode]) || (normM && milestonePharmaMap[normM]) || [];
                if (mCandidates.length === 0 && normM) {
                    if (normM.includes('240')) mCandidates = milestonePharmaMap['J_240_STABILITIES_ZONE_IVB'];
                    else if (normM.includes('150')) mCandidates = milestonePharmaMap['J_150_QOS_CHECKER_REVIEW'];
                    else if (normM.includes('60')) mCandidates = milestonePharmaMap['J_60_ETASJIL_APPOINTMENT'];
                    else if (normM.includes('30')) mCandidates = milestonePharmaMap['J_30_LEAFLET_AND_FEES'];
                    else if (normM.includes('15')) mCandidates = milestonePharmaMap['J_15_PDT_VISA_PACKAGE_SEAL'];
                    else if (normM.includes('_0') || normM.includes('-0')) mCandidates = milestonePharmaMap['J_0_ANPP_DEPOSIT_DEADLINE'];
                }
                for (const mc of mCandidates) {
                    const found = items.find(it => it.item_code === mc || (it.item_code || '').startsWith(mc) || mc.startsWith(it.item_code || ''));
                    if (found) return found;
                }
            }

            // Étape 2.6 : Repli par module
            if (targetCode && targetCode.startsWith('3.')) {
                const m3Item = items.find(it => it.module_number === 3);
                if (m3Item) return m3Item;
            }
            if (targetCode && targetCode.startsWith('2.')) {
                const m2Item = items.find(it => it.module_number === 2);
                if (m2Item) return m2Item;
            }
            if (targetCode && targetCode.startsWith('1.')) {
                const m1Item = items.find(it => it.module_number === 1);
                if (m1Item) return m1Item;
            }

            return null;
        }

        function navigateToSmartPlanningMilestone(milestoneCodeOrId) {
            if (!currentDossierSmartPlanning || !currentDossierSmartPlanning.milestones) return;
            const m = currentDossierSmartPlanning.milestones.find(ms =>
                ms.code === milestoneCodeOrId ||
                ms.name_fr === milestoneCodeOrId ||
                (ms.code && milestoneCodeOrId && milestoneCodeOrId.includes(ms.code))
            );
            if (!m) return;

            // Approche Opérationnelle pour J-60 : Réservation Créneau RDV (E-TASJIL / rdvpp / rdvdm)
            const isJ60 = m.code === 'J_60_ETASJIL_APPOINTMENT' ||
                          m.code === 'J-60_ETASJIL_RDV' ||
                          m.code === 'J-60_RDV_SLOT' ||
                          m.day_offset === -60 ||
                          (m.name_fr && m.name_fr.toLowerCase().includes('créneau'));

            if (isJ60) {
                closeModal('modal-smart-planning-timeline');
                if (typeof openAppointmentsModal === 'function') {
                    openAppointmentsModal(selectedDossierId, { fromSmartPlanning: true, prefill: true });
                    showToast("📅 Jalon J-60 : Gestion du créneau officiel ANPP (rdvpp/rdvdm)", "info");
                }
                return;
            }

            const items = (currentDossierDetail && (currentDossierDetail.items || currentDossierDetail.checklist_data)) || [];
            const targetItem = findChecklistItem(null, m.code, items);

            if (targetItem) {
                navigateToSmartPlanningItem(targetItem.item_code, m.name_fr, m.code);
            } else {
                const fallbackCode = (m.associated_item_codes && m.associated_item_codes[0]) || '';
                navigateToSmartPlanningItem(fallbackCode, m.name_fr, m.code);
            }
        }

        function navigateToSmartPlanningItem(targetCode, milestoneName, milestoneCode) {
            if (!currentDossierDetail) return;
            const items = currentDossierDetail.items || currentDossierDetail.checklist_data || [];
            if (!items || items.length === 0) return;

            // 1. Chercher l'item avec l'algorithme robuste de correspondance
            let targetItem = findChecklistItem(targetCode, milestoneCode, items);

            if (!targetItem) {
                showToast(`Pièce "${targetCode || milestoneName || 'associée'}" non applicable à ce dossier.`, "warning");
                return;
            }

            // 2. Si le modal Chronogramme Inversé est ouvert, le fermer
            closeModal('modal-smart-planning-timeline');

            // 3. Ajuster les filtres s'ils masquent l'item recherché
            let needReRender = false;

            // Vue Focus (Mon pôle, Mes actions...)
            if (currentDossierViewMode !== 'all') {
                currentDossierViewMode = 'all';
                currentDossierViewModeManual = true;
                document.querySelectorAll('.btn-focus-mode').forEach(btn => {
                    btn.classList.toggle('active', btn.getAttribute('data-mode') === 'all');
                });
                needReRender = true;
            }

            // Filtre statut rapide (missing, attached...)
            if (currentDossierStatusFilter !== 'all') {
                currentDossierStatusFilter = 'all';
                document.querySelectorAll('.pill-filter').forEach(p => p.classList.remove('active'));
                const allPill = document.getElementById('pill-filter-all');
                if (allPill) allPill.classList.add('active');
                needReRender = true;
            }

            // Filtre de recherche textuelle
            if (currentDossierSearchQuery) {
                currentDossierSearchQuery = '';
                const searchInput = document.getElementById('dossier-search-input');
                if (searchInput) searchInput.value = '';
                needReRender = true;
            }

            // Filtre par sous-module de l'arborescence
            if (currentDossierSubModuleFilter !== 'all' && !(targetItem.item_code || '').startsWith(currentDossierSubModuleFilter)) {
                currentDossierSubModuleFilter = 'all';
                needReRender = true;
            }

            // Filtre par module CTD (1, 2, 3, 4, 5, 0)
            if (currentDossierModuleFilter !== 'all' && Number(currentDossierModuleFilter) !== Number(targetItem.module_number)) {
                currentDossierModuleFilter = targetItem.module_number;
                document.querySelectorAll('.module-tab-btn').forEach(btn => {
                    const oc = btn.getAttribute('onclick') || '';
                    if (oc.includes(`filterDossierModule(${targetItem.module_number})`)) {
                        btn.classList.add('active');
                    } else {
                        btn.classList.remove('active');
                    }
                });
                renderDossiersTree();
                needReRender = true;
            }

            // Déplier la section si elle est repliée
            const sec = getItemSectionInfo(targetItem);
            if (sec && collapsedSections.has(sec.key)) {
                collapsedSections.delete(sec.key);
                needReRender = true;
            }

            // Recalculer le tableau si un filtre a été réinitialisé ou section dépliée
            if (needReRender) {
                renderDossierTableRows(items);
            }

            // 4. Localiser la ligne du tableau
            const safeCode = (targetItem.item_code || '').replace(/[^a-zA-Z0-9_-]/g, '_');
            let row = document.getElementById(`checklist-row-${safeCode}`) || document.querySelector(`#doc-tbody tr[data-item-id="${targetItem.id}"]`);

            if (row) {
                // Défilement fluide pour centrer la ligne dans la vue
                row.scrollIntoView({ behavior: 'smooth', block: 'center' });

                // Sélectionner l'exigence et ouvrir son volet de détails/aperçu
                selectDossierItem(targetItem.id);

                // Effet visuel d'impulsion lumineuse (pulse)
                row.classList.remove('row-highlight-pulse');
                void row.offsetWidth; // Force reflow
                row.classList.add('row-highlight-pulse');
                setTimeout(() => {
                    row.classList.remove('row-highlight-pulse');
                }, 3200);

                showToast(`🎯 Jalon ${milestoneName ? `"${milestoneName}" : ` : ''}sélection de ${targetItem.item_code}`, "info");
            } else {
                selectDossierItem(targetItem.id);
                showToast(`Pièce ${targetItem.item_code} sélectionnée`, "info");
            }
        }

        function renderSmartPlanningBanner(sp) {
            if (!sp) return '';

            const hc = getSmartPlanningHealthStyles(sp.overall_health);
            const targetFormatted = sp.target_deposit_date ? new Date(sp.target_deposit_date).toLocaleDateString('fr-FR') : 'Non définie';
            const originLabel = sp.target_date_origin === 'anpp_validity_j180' ? '⚖️ Décret 20-325 Renouvellement J-180' : 
                                (sp.target_date_origin === 'dossier_target_date' ? '🎯 Date Cible Fixée' : '⏳ Date Estimée (+9 mois)');
            const recDateISO = sp.recommended_deposit_date ? sp.recommended_deposit_date.substring(0, 10) : '';
            const recDateFormatted = sp.recommended_deposit_date ? new Date(sp.recommended_deposit_date).toLocaleDateString('fr-FR') : '';
            const workingDays = sp.working_days_per_week || 5;

            return `
            <div style="margin-top:8px; background:${hc.bg}; border:1px solid ${hc.border}; border-radius:6px; padding:10px 12px; display:flex; flex-direction:column; gap:8px;">
                <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
                    <div style="display:flex; align-items:center; gap:8px; flex-wrap:wrap;">
                        <span style="font-size:15px;">⏱️</span>
                        <span style="font-size:11px; font-weight:800; color:var(--text-main); text-transform:uppercase; letter-spacing:0.5px;">Smart Planning ANPP :</span>
                        <span style="background:${hc.badgeBg}; color:white; font-size:10.5px; font-weight:800; padding:2px 8px; border-radius:12px;">${hc.icon} ${escapeHTML(sp.overall_health_label)}</span>
                        <span style="font-size:11.5px; font-weight:700; color:var(--text-main);">Cible : <strong>${targetFormatted}</strong></span>
                        <span style="font-size:10px; background:rgba(0,0,0,0.06); padding:2px 6px; border-radius:3px; color:var(--text-muted);">${originLabel}</span>
                        <span style="font-size:11px; font-weight:700; color:${sp.days_to_target_deposit >= 0 ? 'var(--text-main)' : '#dc2626'};">
                            (${sp.days_to_target_deposit >= 0 ? `J-${sp.days_to_target_deposit} jours` : `Dépassé de ${Math.abs(sp.days_to_target_deposit)}j`})
                        </span>
                        <span style="font-size:10px; background:rgba(37,99,235,0.08); color:var(--accent-blue); padding:2px 6px; border-radius:3px; font-weight:700; cursor:pointer;" onclick="showAlgerianHolidaysModal()" title="Cliquer pour afficher le calendrier officiel des jours fériés légaux en Algérie (Loi 63-278 modifiée par la Loi 23-07)">
                            📅 ${workingDays}j ouvrés/sem. ${sp.holidays_excluded_count > 0 ? `• ${sp.holidays_excluded_count} fériés déduits ↗` : ''}
                        </span>
                    </div>
                    <div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
                        ${recDateISO && !sp.is_target_date_sufficient ? `
                            <button class="btn-pill" style="font-size:10px; padding:3px 9px; background:var(--accent-emerald); color:white; border:none; font-weight:700; cursor:pointer;" onclick="applyRecommendedDate('${recDateISO}')" title="Recaler la date cible de dépôt sur la recommandation réglementaire (${recDateFormatted})">
                                🎯 Aligner sur ${recDateFormatted}
                            </button>
                        ` : ''}
                        <button class="btn-pill" style="font-size:10px; padding:3px 8px; cursor:pointer;" onclick="showSmartPlanningConfigModal()" title="Modifier la date cible de dépôt, date de validité AMM ou base de jours ouvrables">
                            ⚙️ Date &amp; Settings
                        </button>
                        <button class="btn-pill" style="font-size:10px; padding:3px 8px; background:rgba(37,99,235,0.12); color:var(--accent-blue); border-color:rgba(37,99,235,0.4); cursor:pointer;" onclick="syncSmartPlanningDueDates()" title="Propager les dates critiques aux échéances de chaque section CTD">
                            ⚡ Synchroniser Échéances
                        </button>
                        <button class="btn-pill" style="font-size:10px; padding:3px 8px; background:rgba(126,34,206,0.12); color:#9333ea; border-color:rgba(126,34,206,0.4); cursor:pointer;" onclick="showSmartPlanningTimelineModal()" title="Ouvrir le chronogramme détaillé inversé avec textes de loi">
                            📊 Chronogramme Inversé
                        </button>
                    </div>
                </div>

                <!-- 6 Jalons incompressibles en ruban interactif avec défilement horizontal fluide -->
                <div class="sp-milestones-ribbon" style="display:flex; gap:6px; margin-top:2px; overflow-x:auto; white-space:nowrap; scrollbar-width:thin; padding-bottom:4px;">
                    ${(sp.milestones || []).map(m => {
                        const mColors = getSmartPlanningHealthStyles(m.health);
                        const mDate = m.target_date ? new Date(m.target_date).toLocaleDateString('fr-FR', { day:'2-digit', month:'2-digit' }) : '';
                        const items = (currentDossierDetail && (currentDossierDetail.items || currentDossierDetail.checklist_data)) || [];
                        const resolvedItem = findChecklistItem(null, m.code, items);
                        const isJ60 = m.code === 'J_60_ETASJIL_APPOINTMENT' ||
                                      m.code === 'J-60_ETASJIL_RDV' ||
                                      m.code === 'J-60_RDV_SLOT' ||
                                      m.day_offset === -60 ||
                                      (m.name_fr && m.name_fr.toLowerCase().includes('créneau'));
                        const displayActionCode = isJ60 ? 'RDV ANPP 📅' : (resolvedItem ? resolvedItem.item_code : ((m.associated_item_codes && m.associated_item_codes[0]) || ''));
                        const cardTooltip = isJ60 
                            ? `Cliquer pour gérer le créneau officiel ANPP (rdvpp/rdvdm) ou voir la pièce ${resolvedItem ? resolvedItem.item_code : '1.A.1'} : ${escapeHTML(m.name_fr)}`
                            : `Cliquer pour défiler et sélectionner l'exigence (${displayActionCode}) : ${escapeHTML(m.name_fr)}`;
                        return `
                            <div class="sp-milestone-card" style="background:var(--bg-surface); border:1px solid ${m.health === 'FATAL_BLOCK' || m.health === 'CRITICAL_DELAY' ? mColors.border : 'var(--border-color)'}; border-radius:4px; padding:5px 7px; font-size:10px; display:flex; flex-direction:column; gap:2px; cursor:pointer; min-width:145px; flex:1 0 145px;" 
                                 onclick="navigateToSmartPlanningMilestone('${escapeHTML(m.code || m.name_fr)}')" 
                                 title="${cardTooltip}">
                                <div style="display:flex; justify-content:space-between; align-items:center;">
                                    <span style="font-weight:800; color:${mColors.text};">${m.day_offset === 0 ? 'J-0 Dépôt' : `J${m.day_offset}`}</span>
                                    <span style="font-size:9px; font-weight:700; color:${mColors.text};">${m.is_completed ? '✅ Fait' : (m.days_remaining >= 0 ? `${m.days_remaining}j` : `+${Math.abs(m.days_remaining)}j`)}</span>
                                </div>
                                <div style="font-weight:600; color:var(--text-main); white-space:nowrap; overflow:hidden; text-overflow:ellipsis;" title="${escapeHTML(m.name_fr)}">
                                    ${escapeHTML(m.name_fr)}
                                </div>
                                <div style="font-size:9px; color:var(--text-dim); display:flex; justify-content:space-between; align-items:center;">
                                    <span>📅 ${mDate}</span>
                                    <span style="font-weight:700; color:var(--accent-blue);" title="Action correspondante dans la checklist">${displayActionCode ? `${displayActionCode} ➔` : escapeHTML(m.department_owner)}</span>
                                </div>
                            </div>
                        `;
                    }).join('')}
                </div>
                ${sp.recommended_action_fr ? `
                    <div style="font-size:11px; background:var(--bg-surface); padding:7px 10px; border-radius:4px; border-left:3px solid ${hc.badgeBg}; color:var(--text-main); display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:6px;">
                        <div>
                            <strong>💡 Recommandation Réglementaire :</strong> ${escapeHTML(sp.recommended_action_fr)}
                        </div>
                    </div>
                ` : ''}
                ${sp.critical_warnings && sp.critical_warnings.length > 0 ? `
                    <div style="font-size:10.5px; color:#b91c1c; font-weight:600; display:flex; align-items:center; gap:4px; padding-top:2px;">
                        <span>⚠️</span> <span>${escapeHTML(sp.critical_warnings[0])}</span>
                    </div>
                ` : ''}
            </div>
            `;
        }

        async function showSmartPlanningTimelineModal() {
            if (!selectedDossierId) return;

            const contentEl = document.getElementById('sp-timeline-content');
            if (!contentEl) return;

            contentEl.innerHTML = `<div style="text-align:center; padding:20px; color:var(--text-dim);">Calcul du chronogramme inversé...</div>`;
            openModal('modal-smart-planning-timeline');

            try {
                const resp = await fetch(`/api/v1/dossiers/${selectedDossierId}/smart-planning`);
                if (!resp.ok) throw new Error("HTTP " + resp.status);
                const data = await resp.json();
                const sp = data.planning;
                currentDossierSmartPlanning = sp;

                const hc = getSmartPlanningHealthStyles(sp.overall_health);
                const targetFormatted = sp.target_deposit_date ? new Date(sp.target_deposit_date).toLocaleDateString('fr-FR', { weekday:'long', year:'numeric', month:'long', day:'numeric' }) : 'Non fixée';
                const recDateISO = sp.recommended_deposit_date ? sp.recommended_deposit_date.substring(0, 10) : '';
                const recDateFormatted = sp.recommended_deposit_date ? new Date(sp.recommended_deposit_date).toLocaleDateString('fr-FR', { weekday:'long', year:'numeric', month:'long', day:'numeric' }) : '';
                const workingDays = sp.working_days_per_week || 5;

                contentEl.innerHTML = `
                    <!-- En-tête Statut Global -->
                    <div style="background:${hc.bg}; border:1px solid ${hc.border}; border-radius:6px; padding:12px; margin-bottom:14px;">
                        <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
                            <div>
                                <div style="font-size:13px; font-weight:800; color:var(--text-main); display:flex; align-items:center; gap:6px;">
                                    <span>${hc.icon}</span>
                                    <span>Diagnostic du Chemin Critique :</span>
                                    <span style="color:${hc.text};">${escapeHTML(sp.overall_health_label)}</span>
                                </div>
                                <div style="font-size:11px; color:var(--text-dim); margin-top:3px; display:flex; align-items:center; gap:8px; flex-wrap:wrap;">
                                    <span>🎯 Date Butoir de Dépôt Visée : <strong>${targetFormatted}</strong> (${sp.days_to_target_deposit >= 0 ? `J-${sp.days_to_target_deposit} jours` : `Dépassée de ${Math.abs(sp.days_to_target_deposit)} jours`})</span>
                                    <span style="background:rgba(37,99,235,0.08); color:var(--accent-blue); padding:1px 6px; border-radius:3px; font-weight:700;">📅 Base : ${workingDays} jours ouvrables/sem.</span>
                                </div>
                            </div>
                            <div style="display:flex; gap:6px; align-items:center; flex-wrap:wrap;">
                                ${recDateISO && !sp.is_target_date_sufficient ? `
                                    <button class="btn-pill" style="font-size:11px; padding:4px 10px; background:var(--accent-emerald); color:white; border:none; font-weight:700;" onclick="closeModal('modal-smart-planning-timeline'); applyRecommendedDate('${recDateISO}');">
                                        🎯 Aligner sur la Date Recommandée
                                    </button>
                                ` : ''}
                                <button class="btn-pill" style="font-size:11px; padding:4px 10px;" onclick="closeModal('modal-smart-planning-timeline'); showSmartPlanningConfigModal();">
                                    ⚙️ Modifier Date / Settings
                                </button>
                            </div>
                        </div>
                        ${sp.recommended_action_fr ? `
                            <div style="margin-top:8px; font-size:11.5px; background:var(--bg-surface); padding:8px 10px; border-radius:4px; border-left:3px solid ${hc.badgeBg}; color:var(--text-main);">
                                <strong>💡 Recommandation Réglementaire :</strong> ${escapeHTML(sp.recommended_action_fr)}
                            </div>
                        ` : ''}
                        ${sp.recommended_deposit_date ? `
                            <div style="margin-top:6px; font-size:11px; color:var(--text-muted); display:flex; align-items:center; gap:6px;">
                                <span>📌</span>
                                <span>Date calculée sur les délais incompressibles réels : <strong>${recDateFormatted}</strong> (${sp.required_working_days || 0} jours ouvrés requis, hors week-ends et <a href="javascript:void(0)" onclick="closeModal('modal-smart-planning-timeline'); showAlgerianHolidaysModal();" style="color:var(--accent-blue); text-decoration:underline; font-weight:700;" title="Consulter la liste officielle des jours fériés algériens">${sp.holidays_excluded_count || 0} jours fériés officiels déduits ↗</a>).</span>
                            </div>
                        ` : ''}
                    </div>

                    <!-- Frise Chronologique Inversée Détaillée -->
                    <div style="font-size:12px; font-weight:800; text-transform:uppercase; color:var(--text-dim); margin-bottom:10px;">
                        Les 6 Étapes Incompressibles du Chemin Critique Réglementaire :
                    </div>
                    <div style="display:flex; flex-direction:column; gap:10px;">
                        ${(sp.milestones || []).map(m => {
                            const mColors = getSmartPlanningHealthStyles(m.health);
                            const mDateFormatted = m.target_date ? new Date(m.target_date).toLocaleDateString('fr-FR', { weekday:'short', day:'2-digit', month:'short', year:'numeric' }) : '';
                            return `
                                <div style="border:1px solid ${m.health === 'FATAL_BLOCK' || m.health === 'CRITICAL_DELAY' ? mColors.border : 'var(--border-color)'}; background:var(--bg-app); border-radius:6px; padding:10px 12px; display:flex; flex-direction:column; gap:6px;">
                                    <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:6px;">
                                        <div style="display:flex; align-items:center; gap:8px;">
                                            <span style="font-size:12px; font-weight:800; background:${mColors.badgeBg}; color:white; padding:2px 8px; border-radius:10px;">
                                                ${m.day_offset === 0 ? 'J-0 (Dépôt)' : `J${m.day_offset}`}
                                            </span>
                                            <span style="font-size:13px; font-weight:700; color:var(--text-main);">${escapeHTML(m.name_fr)}</span>
                                        </div>
                                        <div style="display:flex; align-items:center; gap:6px;">
                                            <span style="font-size:10px; background:var(--badge-bg); padding:2px 6px; border-radius:3px; font-weight:700; color:var(--text-main);">
                                                Pôle : ${escapeHTML(m.department_owner)}
                                            </span>
                                            <span style="font-size:11px; font-weight:800; color:${mColors.text};">
                                                ${m.is_completed ? '✅ Validé' : (m.days_remaining >= 0 ? `${m.days_remaining} jours restants` : `Dépassé de ${Math.abs(m.days_remaining)}j`)}
                                            </span>
                                        </div>
                                    </div>

                                    <div style="font-size:11px; color:var(--text-muted); line-height:1.4;">
                                        ${escapeHTML(m.explanation_fr)}
                                    </div>

                                    <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:6px; font-size:10px; padding-top:4px; border-top:1px dashed var(--border-color);">
                                        <div style="color:var(--text-dim); display:flex; align-items:center; gap:5px; flex-wrap:wrap;">
                                            <span>📅 Date limite : <strong>${mDateFormatted}</strong></span>
                                            <span>• Pièces CTD associées :</span>
                                            ${(m.associated_item_codes || []).map(code => `
                                                <button class="btn-pill" style="font-size:10px; padding:1.5px 7px; cursor:pointer; background:rgba(37,99,235,0.08); color:var(--accent-blue); border-color:rgba(37,99,235,0.3); font-weight:700;" onclick="navigateToSmartPlanningItem('${code}', '${escapeHTML(m.name_fr)}', '${escapeHTML(m.code || '')}')" title="Localiser et sélectionner la pièce ${code} dans la checklist">
                                                    📍 ${code} ➔
                                                </button>
                                            `).join('')}
                                        </div>
                                        <div style="display:flex; align-items:center; gap:8px;">
                                            <button class="btn-pill" style="font-size:10px; padding:2px 8px; cursor:pointer; background:var(--accent-blue); color:white; border:none; font-weight:700;" onclick="navigateToSmartPlanningMilestone('${escapeHTML(m.code || m.name_fr)}')" title="Localiser l'action ou gérer le créneau officiel">
                                                ${(m.day_offset === -60 || (m.code && m.code.includes('60')) || (m.name_fr && m.name_fr.toLowerCase().includes('créneau'))) ? '📅 Gérer Créneau RDV ➔' : '🎯 Aller à l\'action ➔'}
                                            </button>
                                            <span style="color:var(--accent-blue); font-style:italic;">
                                                ⚖️ ${escapeHTML(m.legal_reference)}
                                            </span>
                                        </div>
                                    </div>

                                    ${m.alert_message ? `
                                        <div style="font-size:10.5px; color:#b91c1c; font-weight:700; background:rgba(239,68,68,0.08); padding:5px 8px; border-radius:4px;">
                                            ⚠️ ${escapeHTML(m.alert_message)}
                                        </div>
                                    ` : ''}

                                    ${m.completion_note ? `
                                        <div style="font-size:10.5px; color:#059669; font-weight:600; background:rgba(16,185,129,0.08); padding:4px 8px; border-radius:4px;">
                                            ✓ ${escapeHTML(m.completion_note)}
                                        </div>
                                    ` : ''}
                                </div>
                            `;
                        }).join('')}
                    </div>
                `;
            } catch(e) {
                contentEl.innerHTML = `<div style="color:#ef4444; padding:15px; text-align:center;">Erreur chargement chronogramme : ${escapeHTML(e.message)}</div>`;
            }
        }

        function showSmartPlanningConfigModal() {
            if (!currentDossierDetail) return;

            const inputTarget = document.getElementById('sp-input-target-date');
            const inputVal = document.getElementById('sp-input-validity-date');
            const inputWorkingDays = document.getElementById('sp-input-working-days');

            if (inputTarget) {
                inputTarget.value = currentDossierDetail.target_deposit_date ? currentDossierDetail.target_deposit_date.substring(0, 10) : '';
            }
            if (inputVal) {
                inputVal.value = currentDossierDetail.anpp_validity_end_date ? currentDossierDetail.anpp_validity_end_date.substring(0, 10) : '';
            }
            if (inputWorkingDays) {
                const days = (currentDossierSmartPlanning && currentDossierSmartPlanning.working_days_per_week)
                    || (currentDossierDetail && currentDossierDetail.working_days_per_week)
                    || 5;
                inputWorkingDays.value = String(days);
            }

            openModal('modal-smart-planning-config');
        }

        async function saveSmartPlanningConfig(event) {
            if (event) event.preventDefault();
            if (!selectedDossierId) return;

            const inputTarget = document.getElementById('sp-input-target-date');
            const inputVal = document.getElementById('sp-input-validity-date');
            const inputWorkingDays = document.getElementById('sp-input-working-days');

            const payload = {
                target_deposit_date: inputTarget && inputTarget.value ? inputTarget.value : null,
                anpp_validity_end_date: inputVal && inputVal.value ? inputVal.value : null,
                working_days_per_week: inputWorkingDays ? (parseInt(inputWorkingDays.value, 10) || 5) : 5
            };

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/smart-planning/set-target`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload)
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Échec de l'enregistrement");
                }

                closeModal('modal-smart-planning-config');
                showNotifyModal("Rétroplanning Mis à Jour", "La date cible et la base de jours ouvrables ont été enregistrées avec succès.", "✅");
                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
            } catch(e) {
                showNotifyModal("Erreur Configuration", e.message, "⚠️");
            }
        }

        async function applyRecommendedDate(dateStr) {
            if (!selectedDossierId || !dateStr) return;
            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/smart-planning/set-target`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ target_deposit_date: dateStr })
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Échec de l'application de la date recommandée");
                }

                const formatted = new Date(dateStr).toLocaleDateString('fr-FR');
                showNotifyModal("Date Cible Recalée", `La date butoir de dépôt a été recalée avec succès au ${formatted} sur la base des jours ouvrables incompressibles.`, "🎯");
                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
            } catch(e) {
                showNotifyModal("Erreur", e.message, "⚠️");
            }
        }

function downloadOfficialDEPPForm(dossierId, type) {
    if (!dossierId) return;
    const qs = type ? `?type=${encodeURIComponent(type)}` : '';
    const url = `/api/v1/dossiers/${encodeURIComponent(dossierId)}/official-form${qs}`;
    if (typeof downloadFormWithGEDFeedback === 'function') {
        downloadFormWithGEDFeedback(url, `ANPP-DEPP-${type || 'DEPP02'}.docx`);
    } else {
        window.location.href = url;
    }
}
window.downloadOfficialDEPPForm = downloadOfficialDEPPForm;

function openDossierRelianceModal(dossierId, isReliance, authority, relType, relRef) {
    document.getElementById('rel-dossier-id').value = dossierId || '';
    document.getElementById('rel-is-reliance').checked = !!isReliance;
    document.getElementById('rel-authority').value = authority || '';
    document.getElementById('rel-type').value = relType || 'enregistrement';
    document.getElementById('rel-reference').value = relRef || '';
    document.getElementById('modal-dossier-reliance').classList.add('open');
}
window.openDossierRelianceModal = openDossierRelianceModal;

async function saveDossierReliance(e) {
    e.preventDefault();
    const dossierId = document.getElementById('rel-dossier-id').value;
    if (!dossierId) return;
    const payload = {
        is_reliance: document.getElementById('rel-is-reliance').checked,
        reliance_authority: document.getElementById('rel-authority').value,
        reliance_type: document.getElementById('rel-type').value,
        reliance_reference: document.getElementById('rel-reference').value.trim()
    };
    try {
        const res = await fetch(`/api/v1/dossiers/${encodeURIComponent(dossierId)}/reliance`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || data.message || 'Erreur mise à jour Reliance', 'error');
            return;
        }
        closeModal('modal-dossier-reliance');
        showToast(payload.is_reliance ? `🤝 Parcours Reliance (${payload.reliance_authority || 'SRA'}) activé.` : 'Parcours Reliance désactivé.', 'success');
        if (typeof selectDossier === 'function') selectDossier(dossierId);
    } catch (err) {
        showToast('Erreur réseau : ' + err.message, 'error');
    }
}
window.saveDossierReliance = saveDossierReliance;

        async function syncSmartPlanningDueDates() {
            if (!selectedDossierId) return;

            if (!(await showConfirmModal("Synchronisation Smart Planning", "Voulez-vous synchroniser automatiquement les dates d'échéances de toutes les sections CTD du dossier en fonction du rétroplanning inversé ?", { icon: "📅", confirmText: "Synchroniser" }))) {
                return;
            }

            try {
                const res = await fetch(`/api/v1/dossiers/${selectedDossierId}/smart-planning/sync-due-dates`, {
                    method: 'POST'
                });

                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || "Échec de la synchronisation");
                }

                const data = await res.json();
                showNotifyModal("Échéances Synchronisées", data.message || "Toutes les sections ont été alignées sur le chemin critique.", "⚡");
                invalidateDossierCache(selectedDossierId);
                await selectDossier(selectedDossierId, true);
            } catch(e) {
                showNotifyModal("Erreur Synchronisation", e.message, "⚠️");
            }
        }

        // =========================================================================
        // CALENDRIER OFFICIEL DES JOURS FÉRIÉS ALGÉRIENS (Loi n° 63-278 modifiée)
        // =========================================================================

        let allAlgerianHolidays = [];
        let currentHolidayYearFilter = 'ALL';

        async function showAlgerianHolidaysModal() {
            openModal('modal-algerian-holidays');
            const tbody = document.getElementById('holidays-table-tbody');
            const badge = document.getElementById('holidays-count-badge');
            if (!tbody) return;

            if (allAlgerianHolidays.length === 0) {
                tbody.innerHTML = `<tr><td colspan="5" style="text-align:center; padding:20px; color:var(--text-dim);">Chargement du calendrier officiel...</td></tr>`;
                try {
                    const resp = await fetch('/api/v1/system/holidays');
                    if (!resp.ok) throw new Error("HTTP " + resp.status);
                    const data = await resp.json();
                    allAlgerianHolidays = data.holidays || [];
                } catch(e) {
                    tbody.innerHTML = `<tr><td colspan="5" style="text-align:center; padding:20px; color:#ef4444;">Erreur de chargement : ${escapeHTML(e.message)}</td></tr>`;
                    return;
                }
            }

            renderHolidaysTable();
        }

        function filterHolidaysByYear(year) {
            currentHolidayYearFilter = year;
            ['all', '2026', '2027', '2028'].forEach(y => {
                const btn = document.getElementById(`btn-holiday-year-${y}`);
                if (btn) {
                    if ((y === 'all' && year === 'ALL') || (String(y) === String(year))) {
                        btn.classList.add('active');
                    } else {
                        btn.classList.remove('active');
                    }
                }
            });
            renderHolidaysTable();
        }

        function renderHolidaysTable() {
            const tbody = document.getElementById('holidays-table-tbody');
            const badge = document.getElementById('holidays-count-badge');
            if (!tbody) return;

            let filtered = allAlgerianHolidays;
            if (currentHolidayYearFilter !== 'ALL') {
                filtered = allAlgerianHolidays.filter(h => h.year === parseInt(currentHolidayYearFilter, 10));
            }

            if (badge) {
                badge.innerText = `${filtered.length} jour(s) férié(s)`;
            }

            if (filtered.length === 0) {
                tbody.innerHTML = `<tr><td colspan="5" style="text-align:center; padding:20px; color:var(--text-dim);">Aucun jour férié trouvé pour cette année.</td></tr>`;
                return;
            }

            tbody.innerHTML = filtered.map(h => {
                const dateParts = (h.holiday_date || '').split('-');
                let dateFormatted = h.holiday_date;
                if (dateParts.length === 3) {
                    dateFormatted = `${dateParts[2]}/${dateParts[1]}/${dateParts[0]}`;
                }
                const typeBadge = h.holiday_type === 'NATIONAL' ? 
                    `<span style="background:rgba(37,99,235,0.12); color:#2563eb; padding:2px 8px; border-radius:10px; font-weight:700; font-size:10px;">🇩🇿 Fête Nationale</span>` :
                    `<span style="background:rgba(16,185,129,0.12); color:#059669; padding:2px 8px; border-radius:10px; font-weight:700; font-size:10px;">🌙 Fête Religieuse</span>`;

                return `
                    <tr style="border-bottom:1px solid var(--border-color);">
                        <td style="padding:7px 10px; font-weight:700; font-family:monospace; color:var(--text-main);">${escapeHTML(dateFormatted)}</td>
                        <td style="padding:7px 10px; color:var(--text-dim);">${escapeHTML(h.day_of_week)}</td>
                        <td style="padding:7px 10px; font-weight:600; color:var(--text-main);">${escapeHTML(h.name_fr)}</td>
                        <td style="padding:7px 10px;">${typeBadge}</td>
                        <td style="padding:7px 10px; text-align:center;">
                            <span style="font-size:10px; font-weight:700; color:#10b981; background:rgba(16,185,129,0.08); padding:2px 6px; border-radius:4px;">✓ Chômé &amp; Payé</span>
                        </td>
                    </tr>
                `;
            }).join('');
        }

        // Alias de compatibilité
        const loadDossierDetails = selectDossier;

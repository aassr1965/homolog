// ============================================================================
// JALON 2.5 — EXTRANET CONSULTANTS, COFFRE ASMF 3.2.S (BOÎTE NOIRE) & QTA
// Conformité AGENTS.md : Zéro alert/confirm/prompt, Mobile-First, Modale déplaçable
// ============================================================================

(function () {
    'use strict';

    const state = {
        activeTab: 'access', // 'access' | 'asmf' | 'qta'
        dossiers: [],
        externalUsers: [],
        selectedDossierId: '',
        assignments: [],
        deposits: [],
        qtas: [],
        qtaSummary: { total: 0, active: 0, alert_j90: 0, alert_j30: 0, expired: 0 },
        qtaFilter: 'all'
    };

    function esc(v) {
        if (typeof window.escapeHtml === 'function') {
            return window.escapeHtml(String(v == null ? '' : v));
        }
        return String(v == null ? '' : v)
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;')
            .replace(/"/g, '&quot;')
            .replace(/'/g, '&#39;');
    }

    function currentRole() {
        return (window.currentUser && window.currentUser.role) ? window.currentUser.role : '';
    }

    function isLabAdmin() {
        const r = currentRole();
        return r === 'directeur_technique' || r === 'responsable_affaires_reglementaires' ||
            r === 'admin_laboratoire' || r === 'pharmacien_assistant';
    }

    function isAPIHolder() {
        return currentRole() === 'partenaire_fournisseur_api';
    }

    function isInspectorOnly() {
        return currentRole() === 'auditeur_inspecteur';
    }

    function formatBytes(bytes) {
        const b = Number(bytes || 0);
        if (b < 1024) return b + ' o';
        if (b < 1024 * 1024) return (b / 1024).toFixed(1) + ' Ko';
        return (b / (1024 * 1024)).toFixed(2) + ' Mo';
    }

    function formatDateShort(iso) {
        if (!iso) return '—';
        try {
            const d = new Date(iso);
            if (isNaN(d.getTime())) return esc(iso);
            return d.toLocaleDateString('fr-DZ', { year: 'numeric', month: '2-digit', day: '2-digit' });
        } catch (_) {
            return esc(iso);
        }
    }

    async function apiJson(url, options) {
        const opts = Object.assign({ credentials: 'include' }, options || {});
        const res = await fetch(url, opts);
        let data = null;
        try { data = await res.json(); } catch (_) { data = null; }
        if (!res.ok) {
            const msg = (data && (data.error || data.message)) || ('Erreur HTTP ' + res.status);
            throw new Error(msg);
        }
        return data;
    }

    window.openExtranetASMFModal = async function (initialTab) {
        const modal = document.getElementById('modal-extranet-asmf');
        if (!modal) return;

        if (isAPIHolder() || isInspectorOnly()) {
            state.activeTab = 'asmf';
        } else if (initialTab && ['access', 'asmf', 'qta'].includes(initialTab)) {
            state.activeTab = initialTab;
        } else {
            state.activeTab = 'access';
        }

        if (typeof window.openModal === 'function') {
            window.openModal('modal-extranet-asmf');
        } else {
            modal.style.display = 'flex';
        }

        updateTabsVisibility();
        await bootstrapExtranetData();
        renderActiveTab();
    };

    function updateTabsVisibility() {
        const asmfOnly = isAPIHolder() || isInspectorOnly();
        const btnAccess = document.getElementById('ext-tab-btn-access');
        const btnASMF = document.getElementById('ext-tab-btn-asmf');
        const btnQTA = document.getElementById('ext-tab-btn-qta');

        if (btnAccess) btnAccess.style.display = asmfOnly ? 'none' : '';
        if (btnQTA) btnQTA.style.display = asmfOnly ? 'none' : '';
        if (btnASMF) btnASMF.style.display = '';

        [btnAccess, btnASMF, btnQTA].forEach(function (btn) {
            if (!btn) return;
            const tabKey = btn.getAttribute('data-ext-tab');
            const active = tabKey === state.activeTab;
            btn.style.background = active ? 'var(--accent-blue)' : 'var(--bg-app)';
            btn.style.color = active ? '#ffffff' : 'var(--text-main)';
            btn.style.borderColor = active ? 'var(--accent-blue)' : 'var(--border-color)';
        });
    }

    window.switchExtranetTab = async function (tab) {
        if ((isAPIHolder() || isInspectorOnly()) && tab !== 'asmf') return;
        state.activeTab = tab;
        updateTabsVisibility();
        if (tab === 'access') {
            await loadAssignments();
        } else if (tab === 'asmf') {
            await loadDeposits();
        } else if (tab === 'qta') {
            await loadQTAs();
        }
        renderActiveTab();
    };

    async function bootstrapExtranetData() {
        const body = document.getElementById('extranet-asmf-body');
        if (body) {
            body.innerHTML = '<div style="padding:24px; text-align:center; color:var(--text-muted);">Chargement de l\'espace Extranet &amp; ASMF...</div>';
        }
        try {
            const dResp = await apiJson('/api/v1/dossiers');
            state.dossiers = (dResp && dResp.dossiers) ? dResp.dossiers : [];
            if (!state.selectedDossierId && state.dossiers.length > 0) {
                state.selectedDossierId = state.dossiers[0].id;
            }
            if (isLabAdmin()) {
                try {
                    const uResp = await apiJson('/api/v1/extranet/external-users');
                    state.externalUsers = (uResp && uResp.users) ? uResp.users : [];
                } catch (_) {
                    state.externalUsers = [];
                }
            }
            if (state.activeTab === 'access') {
                await loadAssignments();
            } else if (state.activeTab === 'asmf') {
                await loadDeposits();
            } else {
                await loadQTAs();
            }
        } catch (err) {
            if (typeof window.showToast === 'function') {
                window.showToast('Erreur chargement Extranet : ' + err.message, 'error');
            }
        }
    }

    async function loadAssignments() {
        if (!state.selectedDossierId) {
            state.assignments = [];
            return;
        }
        try {
            const resp = await apiJson('/api/v1/dossiers/' + encodeURIComponent(state.selectedDossierId) + '/external-access');
            state.assignments = (resp && resp.assignments) ? resp.assignments : [];
        } catch (err) {
            state.assignments = [];
            if (typeof window.showToast === 'function') {
                window.showToast(err.message, 'warning');
            }
        }
    }

    async function loadDeposits() {
        try {
            const q = state.selectedDossierId ? ('?dossier_id=' + encodeURIComponent(state.selectedDossierId)) : '';
            const resp = await apiJson('/api/v1/extranet/asmf/deposits' + q);
            state.deposits = (resp && resp.deposits) ? resp.deposits : [];
        } catch (err) {
            state.deposits = [];
            if (typeof window.showToast === 'function') {
                window.showToast(err.message, 'warning');
            }
        }
    }

    async function loadQTAs() {
        try {
            const q = state.qtaFilter && state.qtaFilter !== 'all' ? ('?status_filter=' + encodeURIComponent(state.qtaFilter)) : '';
            const resp = await apiJson('/api/v1/qta' + q);
            state.qtas = (resp && resp.qtas) ? resp.qtas : [];
            state.qtaSummary = (resp && resp.summary) ? resp.summary : { total: 0, active: 0, alert_j90: 0, alert_j30: 0, expired: 0 };
        } catch (err) {
            state.qtas = [];
            if (typeof window.showToast === 'function') {
                window.showToast(err.message, 'warning');
            }
        }
    }

    function renderDossierSelector(includeAllOption) {
        let html = '<select id="ext-dossier-select" class="mf-input" style="min-height:38px; padding:6px 10px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-app); color:var(--text-main); width:100%;">';
        if (includeAllOption) {
            html += '<option value="">— Tous les dossiers —</option>';
        }
        state.dossiers.forEach(function (d) {
            const selected = d.id === state.selectedDossierId ? ' selected' : '';
            const label = (d.dossier_code || d.internal_reference || d.id) + (d.medicine && d.medicine.brand_name_fr ? (' — ' + d.medicine.brand_name_fr) : '');
            html += '<option value="' + esc(d.id) + '"' + selected + '>' + esc(label) + '</option>';
        });
        html += '</select>';
        return html;
    }

    function renderActiveTab() {
        const body = document.getElementById('extranet-asmf-body');
        if (!body) return;

        if (state.activeTab === 'access') {
            body.innerHTML = renderAccessTab();
        } else if (state.activeTab === 'asmf') {
            body.innerHTML = renderASMFTab();
        } else {
            body.innerHTML = renderQTATab();
        }
        bindDynamicEvents(body);
    }

    function renderAccessTab() {
        const activeCount = state.assignments.filter(function (a) { return a.is_active_now; }).length;
        const revokedCount = state.assignments.filter(function (a) { return !!a.revoked_at; }).length;

        let html = '';
        html += '<div class="mf-kpi-grid" style="margin-bottom:14px;">';
        html += '<div class="kpi-card" style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Accès actifs sur ce dossier</div><div style="font-size:20px; font-weight:800; color:#10b981;">' + activeCount + '</div></div>';
        html += '<div class="kpi-card" style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Comptes externes (Org)</div><div style="font-size:20px; font-weight:800; color:var(--accent-blue);">' + state.externalUsers.length + '</div></div>';
        html += '<div class="kpi-card" style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Accès révoqués</div><div style="font-size:20px; font-weight:800; color:#64748b;">' + revokedCount + '</div></div>';
        html += '</div>';

        html += '<div style="margin-bottom:14px;">';
        html += '<label style="font-size:12px; font-weight:700; display:block; margin-bottom:4px;">📁 Dossier CTD / DM cloisonné :</label>';
        html += renderDossierSelector(false);
        html += '</div>';

        if (isLabAdmin()) {
            const defaultExp = new Date(Date.now() + 90 * 86400000).toISOString().slice(0, 10);
            html += '<form id="ext-grant-form" style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:rgba(2,132,199,0.04); margin-bottom:16px;">';
            html += '<div style="font-size:12.5px; font-weight:700; margin-bottom:10px; color:var(--accent-blue);">➕ Affecter un Consultant Externe ou Fournisseur API (Need-to-Know)</div>';
            html += '<div class="mf-grid-2" style="gap:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Compte externe *</label>';
            html += '<select id="ext-user-select" required style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);">';
            html += '<option value="">— Sélectionner un tiers externe —</option>';
            state.externalUsers.forEach(function (u) {
                const roleLbl = u.role === 'partenaire_fournisseur_api' ? 'Fournisseur API (ASMF)' : 'Consultant CRO';
                html += '<option value="' + esc(u.id) + '">' + esc(u.first_name + ' ' + u.last_name) + ' (' + esc(u.email) + ' — ' + roleLbl + ')</option>';
            });
            html += '</select></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Expiration contractuelle obligatoire *</label>';
            html += '<input type="date" id="ext-expires-input" required value="' + esc(defaultExp) + '" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '</div>';
            html += '<div class="mf-grid-2" style="gap:10px; margin-top:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Périmètre d\'accès</label>';
            html += '<select id="ext-scope-select" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);">';
            html += '<option value="consultant_cro">Consultant Externe / CRO (hors secrets commercial &amp; industriel)</option>';
            html += '<option value="api_holder_asmf">Fournisseur API — Dépôt Boîte Noire 3.2.S uniquement</option>';
            html += '</select></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Motif / Référence contrat</label>';
            html += '<input type="text" id="ext-notes-input" placeholder="Ex: Contrat NDA #2026-04 — Bioéquivalence" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '</div>';
            html += '<div style="margin-top:10px; display:flex; justify-content:flex-end;">';
            html += '<button type="submit" class="btn-pill" style="background:var(--accent-blue); color:#fff; border:none; font-weight:700; min-height:38px;">🔒 Accorder l\'accès cloisonné</button>';
            html += '</div></form>';
        }

        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12.5px;">';
        html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;">';
        html += '<th style="padding:8px;">Tiers Externe</th><th style="padding:8px;">Périmètre</th><th style="padding:8px;">Expiration</th><th style="padding:8px;">Statut</th><th style="padding:8px;">Action</th>';
        html += '</tr></thead><tbody>';

        if (state.assignments.length === 0) {
            html += '<tr><td colspan="5" style="padding:16px; text-align:center; color:var(--text-muted);">Aucun consultant externe ou fournisseur API affecté à ce dossier.</td></tr>';
        } else {
            state.assignments.forEach(function (a) {
                let badge = '<span style="background:rgba(16,185,129,0.14); color:#059669; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">ACTIF</span>';
                if (a.revoked_at) {
                    badge = '<span style="background:rgba(100,116,139,0.16); color:#475569; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">RÉVOQUÉ</span>';
                } else if (!a.is_active_now) {
                    badge = '<span style="background:rgba(239,68,68,0.14); color:#dc2626; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">EXPIRÉ</span>';
                }
                const scopeLbl = a.access_scope === 'api_holder_asmf' ? '🔐 API Holder (3.2.S)' : '👤 Consultant CRO';
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:8px;"><strong>' + esc(a.user_first_name + ' ' + a.user_last_name) + '</strong><div style="font-size:11px; color:var(--text-muted);">' + esc(a.user_email) + '</div></td>';
                html += '<td style="padding:8px;">' + scopeLbl + (a.notes ? ('<div style="font-size:11px; color:var(--text-muted);">' + esc(a.notes) + '</div>') : '') + '</td>';
                html += '<td style="padding:8px;">' + formatDateShort(a.expires_at) + '</td>';
                html += '<td style="padding:8px;">' + badge + '</td>';
                html += '<td style="padding:8px;">';
                if (isLabAdmin() && !a.revoked_at) {
                    html += '<button type="button" class="btn-pill ext-btn-revoke" data-assignment-id="' + esc(a.id) + '" style="background:rgba(239,68,68,0.1); color:#dc2626; border-color:rgba(239,68,68,0.35); font-size:11px; min-height:34px;">Révoquer</button>';
                } else {
                    html += '<span style="color:var(--text-muted); font-size:11px;">—</span>';
                }
                html += '</td></tr>';
            });
        }
        html += '</tbody></table></div>';
        return html;
    }

    function renderASMFTab() {
        let html = '';
        html += '<div style="padding:10px 12px; border-radius:8px; background:rgba(15,118,110,0.08); border-left:4px solid #0f766e; margin-bottom:14px; font-size:12px;">';
        html += '<strong>🔐 Confidentialité Boîte Noire ASMF / DMF (Partie Fermée 3.2.S) :</strong> ';
        if (isAPIHolder()) {
            html += 'Vous pouvez déposer vos dossiers Restricted Part 3.2.S chiffrés AES-256-GCM. Le laboratoire demandeur ne pourra jamais télécharger le fichier binaire ; seuls vous et l\'évaluateur ANPP y avez accès.';
        } else {
            html += 'Le laboratoire visualise uniquement la complétude, l\'horodatage UTC, l\'empreinte SHA-256 et le certificat d\'intégrité ANPP. Le téléchargement du fichier binaire est bloqué (HTTP 403) afin de protéger le secret industriel du fournisseur API.';
        }
        html += '</div>';

        html += '<div style="margin-bottom:14px;">';
        html += '<label style="font-size:12px; font-weight:700; display:block; margin-bottom:4px;">📁 Filtrer par dossier CTD :</label>';
        html += renderDossierSelector(!isAPIHolder());
        html += '</div>';

        if (isAPIHolder()) {
            html += '<form id="ext-asmf-upload-form" style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app); margin-bottom:16px;">';
            html += '<div style="font-size:12.5px; font-weight:700; margin-bottom:10px; color:#0f766e;">📤 Déposer une Partie Fermée ASMF / DMF 3.2.S (Chiffrement AES-256-GCM)</div>';
            html += '<div class="mf-grid-2" style="gap:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Substance Active (DCI) *</label><input type="text" id="asmf-substance" required placeholder="Ex: Amoxicilline Trihydratée" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Référence ASMF / DMF *</label><input type="text" id="asmf-reference" required placeholder="Ex: ASMF-EU-2026-0412" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '</div>';
            html += '<div class="mf-grid-3" style="gap:10px; margin-top:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Section 3.2.S *</label><select id="asmf-section" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"><option value="3.2.S">3.2.S — Complet (Restricted Part)</option><option value="3.2.S.2.2">3.2.S.2.2 — Procédé de fabrication</option><option value="3.2.S.2.3">3.2.S.2.3 — Contrôle des matières</option><option value="3.2.S.2.4">3.2.S.2.4 — Contrôles étapes critiques</option><option value="3.2.S.2.6">3.2.S.2.6 — Développement procédé</option></select></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Version</label><input type="text" id="asmf-version" value="v1.0" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Fabricant API</label><input type="text" id="asmf-supplier" placeholder="Raison sociale" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '</div>';
            html += '<div style="margin-top:10px;"><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Fichier Partie Fermée (PDF ou ZIP, max 55 Mo) *</label><input type="file" id="asmf-file" accept=".pdf,.zip,application/pdf,application/zip" required style="width:100%; min-height:38px; padding:6px; border-radius:6px; border:1px dashed var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div style="margin-top:10px; display:flex; justify-content:flex-end;"><button type="submit" class="btn-pill" style="background:#0f766e; color:#fff; border:none; font-weight:700; min-height:38px;">🔐 Sceller &amp; Déposer en Boîte Noire</button></div>';
            html += '</form>';
        }

        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12.5px;">';
        html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;">';
        html += '<th style="padding:8px;">Référence ASMF / DCI</th><th style="padding:8px;">Section</th><th style="padding:8px;">Fournisseur</th><th style="padding:8px;">Empreinte SHA-256</th><th style="padding:8px;">Actions</th>';
        html += '</tr></thead><tbody>';

        if (state.deposits.length === 0) {
            html += '<tr><td colspan="5" style="padding:16px; text-align:center; color:var(--text-muted);">Aucun dépôt Partie Fermée ASMF 3.2.S enregistré pour cette sélection.</td></tr>';
        } else {
            state.deposits.forEach(function (dep) {
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:8px;"><strong>' + esc(dep.asmf_reference) + '</strong> <span style="font-size:11px; color:var(--text-muted);">(' + esc(dep.version_label) + ')</span><div style="font-size:11px; color:var(--text-muted);">' + esc(dep.substance_name) + ' · ' + esc(dep.dossier_code) + '</div></td>';
                html += '<td style="padding:8px;"><strong>' + esc(dep.section_code) + '</strong><div style="font-size:11px; color:var(--text-muted);">' + formatBytes(dep.file_size_bytes) + '</div></td>';
                html += '<td style="padding:8px;">' + esc(dep.supplier_name) + '<div style="font-size:11px; color:var(--text-muted);">' + formatDateShort(dep.created_at) + '</div></td>';
                html += '<td style="padding:8px;"><code style="font-size:11px;">' + esc((dep.file_sha256 || '').slice(0, 16)) + '…</code><div style="font-size:10.5px; color:#0f766e;">' + esc(dep.encryption_status) + '</div></td>';
                html += '<td style="padding:8px; display:flex; gap:6px; flex-wrap:wrap;">';
                html += '<button type="button" class="btn-pill ext-btn-receipt" data-deposit-id="' + esc(dep.id) + '" style="font-size:11px; min-height:34px;">📜 Certificat</button>';
                if (dep.can_download_raw) {
                    html += '<button type="button" class="btn-pill ext-btn-download" data-deposit-id="' + esc(dep.id) + '" style="background:rgba(15,118,110,0.12); color:#0f766e; border-color:rgba(15,118,110,0.35); font-size:11px; min-height:34px;">⬇️ Télécharger</button>';
                } else {
                    html += '<span style="font-size:11px; color:#64748b; align-self:center;">🔒 Boîte Noire</span>';
                }
                html += '</td></tr>';
            });
        }
        html += '</tbody></table></div>';
        return html;
    }

    function renderQTATab() {
        const s = state.qtaSummary || {};
        let html = '';
        html += '<div class="mf-kpi-grid" style="margin-bottom:14px;">';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">QTA Actifs</div><div style="font-size:20px; font-weight:800; color:#10b981;">' + (s.active || 0) + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Alerte J-90</div><div style="font-size:20px; font-weight:800; color:#f59e0b;">' + (s.alert_j90 || 0) + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Critique J-30</div><div style="font-size:20px; font-weight:800; color:#ea580c;">' + (s.alert_j30 || 0) + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Expirés</div><div style="font-size:20px; font-weight:800; color:#dc2626;">' + (s.expired || 0) + '</div></div>';
        html += '</div>';

        html += '<div style="display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-bottom:14px;">';
        html += '<span style="font-size:12px; font-weight:700;">Filtre :</span>';
        const filters = [
            { k: 'all', lbl: 'Tous (' + (s.total || 0) + ')' },
            { k: 'alert_j90', lbl: '⚠️ J-90 / J-30' },
            { k: 'expired', lbl: '🔴 Expirés' },
            { k: 'actif', lbl: '✅ Actifs' }
        ];
        filters.forEach(function (f) {
            const active = state.qtaFilter === f.k;
            html += '<button type="button" class="btn-pill ext-qta-filter" data-qta-filter="' + f.k + '" style="min-height:34px; font-size:11.5px; ' + (active ? 'background:var(--accent-blue); color:#fff; border-color:var(--accent-blue);' : '') + '">' + f.lbl + '</button>';
        });
        html += '</div>';

        if (isLabAdmin() || currentRole() === 'contributeur_qualite_bpf') {
            const defExp = new Date(Date.now() + 365 * 86400000).toISOString().slice(0, 10);
            html += '<form id="ext-qta-form" style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:rgba(16,185,129,0.04); margin-bottom:16px;">';
            html += '<div style="font-size:12.5px; font-weight:700; margin-bottom:10px; color:#059669;">➕ Nouvel Accord Technique Qualité (QTA)</div>';
            html += '<div class="mf-grid-3" style="gap:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Référence QTA *</label><input type="text" id="qta-ref" required placeholder="QTA-2026-API-01" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Partenaire / Fournisseur *</label><input type="text" id="qta-partner" required placeholder="Ex: Aurobindo Pharma" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Type *</label><select id="qta-type" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"><option value="api_supplier">Fournisseur API</option><option value="cmo">Sous-traitant CMO</option><option value="cro">CRO (Bioéquivalence / Clinique)</option><option value="lab_qc">Laboratoire CQ externe</option></select></div>';
            html += '</div>';
            html += '<div class="mf-grid-3" style="gap:10px; margin-top:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Substance / Périmètre</label><input type="text" id="qta-scope" placeholder="DCI ou prestation" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Pays</label><input type="text" id="qta-country" placeholder="Ex: Inde / Espagne / DZ" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Date d\'expiration QTA *</label><input type="date" id="qta-expires" required value="' + esc(defExp) + '" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '</div>';
            html += '<div style="margin-top:10px; display:flex; justify-content:flex-end;"><button type="submit" class="btn-pill" style="background:#059669; color:#fff; border:none; font-weight:700; min-height:38px;">💾 Enregistrer le QTA</button></div>';
            html += '</form>';
        }

        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12.5px;">';
        html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;">';
        html += '<th style="padding:8px;">Référence &amp; Partenaire</th><th style="padding:8px;">Périmètre</th><th style="padding:8px;">Échéance</th><th style="padding:8px;">Alerte</th><th style="padding:8px;">Action</th>';
        html += '</tr></thead><tbody>';

        if (state.qtas.length === 0) {
            html += '<tr><td colspan="5" style="padding:16px; text-align:center; color:var(--text-muted);">Aucun Accord Technique Qualité (QTA) enregistré pour ce filtre.</td></tr>';
        } else {
            state.qtas.forEach(function (q) {
                let badge = '<span style="background:rgba(16,185,129,0.14); color:#059669; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">OK (' + q.days_remaining + ' j)</span>';
                if (q.alert_level === 'expired') {
                    badge = '<span style="background:rgba(239,68,68,0.15); color:#dc2626; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">EXPIRÉ (' + q.days_remaining + ' j)</span>';
                } else if (q.alert_level === 'critical_30d') {
                    badge = '<span style="background:rgba(234,88,12,0.16); color:#c2410c; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">J-30 (' + q.days_remaining + ' j)</span>';
                } else if (q.alert_level === 'warning_90d') {
                    badge = '<span style="background:rgba(245,158,11,0.16); color:#b45309; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">J-90 (' + q.days_remaining + ' j)</span>';
                }
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:8px;"><strong>' + esc(q.qta_reference) + '</strong> — ' + esc(q.partner_name) + '<div style="font-size:11px; color:var(--text-muted);">' + esc(q.partner_type) + (q.partner_country ? (' · ' + esc(q.partner_country)) : '') + '</div></td>';
                html += '<td style="padding:8px;">' + esc(q.substance_or_scope || '—') + '</td>';
                html += '<td style="padding:8px;">' + esc(q.expires_at) + '</td>';
                html += '<td style="padding:8px;">' + badge + '</td>';
                html += '<td style="padding:8px;">';
                if (isLabAdmin()) {
                    html += '<button type="button" class="btn-pill ext-qta-delete" data-qta-id="' + esc(q.id) + '" data-qta-ref="' + esc(q.qta_reference) + '" style="background:rgba(239,68,68,0.1); color:#dc2626; border-color:rgba(239,68,68,0.35); font-size:11px; min-height:34px;">Supprimer</button>';
                } else {
                    html += '<span style="color:var(--text-muted); font-size:11px;">—</span>';
                }
                html += '</td></tr>';
            });
        }
        html += '</tbody></table></div>';
        return html;
    }

    function bindDynamicEvents(container) {
        const sel = container.querySelector('#ext-dossier-select');
        if (sel) {
            sel.addEventListener('change', async function () {
                state.selectedDossierId = sel.value;
                if (state.activeTab === 'access') {
                    await loadAssignments();
                } else if (state.activeTab === 'asmf') {
                    await loadDeposits();
                }
                renderActiveTab();
            });
        }

        const grantForm = container.querySelector('#ext-grant-form');
        if (grantForm) {
            grantForm.addEventListener('submit', async function (e) {
                e.preventDefault();
                if (!state.selectedDossierId) {
                    if (typeof window.showToast === 'function') window.showToast('Veuillez sélectionner un dossier.', 'warning');
                    return;
                }
                const payload = {
                    user_id: document.getElementById('ext-user-select').value,
                    expires_at: document.getElementById('ext-expires-input').value,
                    access_scope: document.getElementById('ext-scope-select').value,
                    notes: document.getElementById('ext-notes-input').value
                };
                try {
                    await apiJson('/api/v1/dossiers/' + encodeURIComponent(state.selectedDossierId) + '/external-access', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(payload)
                    });
                    if (typeof window.showToast === 'function') window.showToast('Accès externe accordé et journalisé (Audit Trail).', 'success');
                    await loadAssignments();
                    renderActiveTab();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }

        const asmfForm = container.querySelector('#ext-asmf-upload-form');
        if (asmfForm) {
            asmfForm.addEventListener('submit', async function (e) {
                e.preventDefault();
                const fileInput = document.getElementById('asmf-file');
                if (!fileInput || !fileInput.files || !fileInput.files[0]) return;
                const fd = new FormData();
                fd.append('dossier_id', state.selectedDossierId);
                fd.append('substance_name', document.getElementById('asmf-substance').value);
                fd.append('asmf_reference', document.getElementById('asmf-reference').value);
                fd.append('section_code', document.getElementById('asmf-section').value);
                fd.append('version_label', document.getElementById('asmf-version').value);
                fd.append('supplier_name', document.getElementById('asmf-supplier').value);
                fd.append('file', fileInput.files[0]);

                try {
                    await apiJson('/api/v1/extranet/asmf/deposits', { method: 'POST', body: fd });
                    if (typeof window.showToast === 'function') window.showToast('Partie Fermée ASMF 3.2.S déposée, chiffrée AES-256-GCM et scellée SHA-256.', 'success');
                    await loadDeposits();
                    renderActiveTab();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }

        const qtaForm = container.querySelector('#ext-qta-form');
        if (qtaForm) {
            qtaForm.addEventListener('submit', async function (e) {
                e.preventDefault();
                const payload = {
                    qta_reference: document.getElementById('qta-ref').value,
                    partner_name: document.getElementById('qta-partner').value,
                    partner_type: document.getElementById('qta-type').value,
                    substance_or_scope: document.getElementById('qta-scope').value,
                    partner_country: document.getElementById('qta-country').value,
                    expires_at: document.getElementById('qta-expires').value
                };
                try {
                    await apiJson('/api/v1/qta', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(payload)
                    });
                    if (typeof window.showToast === 'function') window.showToast('Accord Technique Qualité (QTA) enregistré.', 'success');
                    await loadQTAs();
                    renderActiveTab();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }

        container.querySelectorAll('.ext-btn-revoke').forEach(function (btn) {
            btn.addEventListener('click', async function () {
                const asgnId = btn.getAttribute('data-assignment-id');
                let confirmed = false;
                if (typeof window.showConfirmModal === 'function') {
                    confirmed = await window.showConfirmModal(
                        'Révoquer l\'accès externe ?',
                        'Le tiers externe perdra immédiatement tout accès à ce dossier (action tracée dans l\'Audit Trail).',
                        { confirmText: 'Révoquer', danger: true }
                    );
                }
                if (!confirmed) return;
                try {
                    await apiJson('/api/v1/dossiers/' + encodeURIComponent(state.selectedDossierId) + '/external-access/' + encodeURIComponent(asgnId), {
                        method: 'DELETE'
                    });
                    if (typeof window.showToast === 'function') window.showToast('Accès externe révoqué immédiatement.', 'success');
                    await loadAssignments();
                    renderActiveTab();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        });

        container.querySelectorAll('.ext-btn-receipt').forEach(function (btn) {
            btn.addEventListener('click', function () {
                const depId = btn.getAttribute('data-deposit-id');
                window.open('/api/v1/extranet/asmf/deposits/' + encodeURIComponent(depId) + '/receipt', '_blank', 'noopener');
            });
        });

        container.querySelectorAll('.ext-btn-download').forEach(function (btn) {
            btn.addEventListener('click', function () {
                const depId = btn.getAttribute('data-deposit-id');
                window.open('/api/v1/extranet/asmf/deposits/' + encodeURIComponent(depId) + '/download', '_blank', 'noopener');
            });
        });

        container.querySelectorAll('.ext-qta-filter').forEach(function (btn) {
            btn.addEventListener('click', async function () {
                state.qtaFilter = btn.getAttribute('data-qta-filter') || 'all';
                await loadQTAs();
                renderActiveTab();
            });
        });

        container.querySelectorAll('.ext-qta-delete').forEach(function (btn) {
            btn.addEventListener('click', async function () {
                const qtaId = btn.getAttribute('data-qta-id');
                const qtaRef = btn.getAttribute('data-qta-ref') || '';
                let confirmed = false;
                if (typeof window.showConfirmModal === 'function') {
                    confirmed = await window.showConfirmModal(
                        'Supprimer le QTA ' + qtaRef + ' ?',
                        'Cette action supprime définitivement cet accord du registre QTA (journalisé dans l\'Audit Trail).',
                        { confirmText: 'Supprimer', danger: true }
                    );
                }
                if (!confirmed) return;
                try {
                    await apiJson('/api/v1/qta/' + encodeURIComponent(qtaId), { method: 'DELETE' });
                    if (typeof window.showToast === 'function') window.showToast('QTA supprimé.', 'success');
                    await loadQTAs();
                    renderActiveTab();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        });
    }
})();

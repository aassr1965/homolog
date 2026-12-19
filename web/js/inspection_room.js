// ============================================================================
// JALON 2.14 — SALLE D'INSPECTION VIRTUELLE & MODE "INSPECTION ANPP"
// Conformité AGENTS.md : Zéro alert/confirm/prompt, Mobile-First, Modale déplaçable
// ============================================================================

(function () {
    'use strict';

    const state = {
        view: 'sessions', // 'sessions' | 'workspace'
        sessions: [],
        inspectors: [],
        dossiers: [],
        lots: [],
        activeWorkspace: null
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

    function isManager() {
        const r = currentRole();
        return r === 'directeur_technique' || r === 'pharmacien_assistant' ||
            r === 'admin_laboratoire' || r === 'responsable_affaires_reglementaires';
    }

    function canCreateSession() {
        const r = currentRole();
        return r === 'directeur_technique' || r === 'pharmacien_assistant' || r === 'admin_laboratoire';
    }

    function formatRemaining(mins) {
        const m = Number(mins || 0);
        if (m <= 0) return 'Expirée';
        const h = Math.floor(m / 60);
        const rem = m % 60;
        return h + 'h ' + rem + 'min';
    }

    function formatDateTime(iso) {
        if (!iso) return '—';
        try {
            const d = new Date(iso);
            if (isNaN(d.getTime())) return esc(iso);
            return d.toLocaleString('fr-DZ', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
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

    window.openInspectionRoomModal = async function () {
        const modal = document.getElementById('modal-inspection-room');
        if (!modal) return;
        state.view = 'sessions';
        state.activeWorkspace = null;

        if (typeof window.openModal === 'function') {
            window.openModal('modal-inspection-room');
        } else {
            modal.style.display = 'flex';
        }

        await refreshInspectionRoomData();
        render();
    };

    async function refreshInspectionRoomData() {
        const body = document.getElementById('inspection-room-body');
        if (body) {
            body.innerHTML = '<div style="padding:24px; text-align:center; color:var(--text-muted);">Chargement de la Salle d\'Inspection Virtuelle ANPP...</div>';
        }
        try {
            const sResp = await apiJson('/api/v1/inspection-room/sessions');
            state.sessions = (sResp && sResp.sessions) ? sResp.sessions : [];

            if (isManager()) {
                const results = await Promise.allSettled([
                    apiJson('/api/v1/inspection-room/inspectors'),
                    apiJson('/api/v1/dossiers'),
                    apiJson('/api/v1/lot-releases')
                ]);
                state.inspectors = (results[0].status === 'fulfilled' && results[0].value.inspectors) ? results[0].value.inspectors : [];
                state.dossiers = (results[1].status === 'fulfilled' && results[1].value.dossiers) ? results[1].value.dossiers : [];
                state.lots = (results[2].status === 'fulfilled' && (results[2].value.lots || results[2].value.releases)) ? (results[2].value.lots || results[2].value.releases) : [];
            }
        } catch (err) {
            if (typeof window.showToast === 'function') {
                window.showToast('Salle d\'Inspection : ' + err.message, 'error');
            }
        }
    }

    async function openWorkspace(sessionId) {
        const body = document.getElementById('inspection-room-body');
        if (body) {
            body.innerHTML = '<div style="padding:24px; text-align:center; color:var(--text-muted);">Ouverture de la vue cloisonnée inspecteur...</div>';
        }
        try {
            const ws = await apiJson('/api/v1/inspection-room/sessions/' + encodeURIComponent(sessionId) + '/workspace');
            state.activeWorkspace = ws;
            state.view = 'workspace';
            render();
        } catch (err) {
            if (typeof window.showToast === 'function') {
                window.showToast(err.message, 'error');
            }
            state.view = 'sessions';
            render();
        }
    }

    function render() {
        const body = document.getElementById('inspection-room-body');
        if (!body) return;
        if (state.view === 'workspace' && state.activeWorkspace) {
            body.innerHTML = renderWorkspaceView(state.activeWorkspace);
        } else {
            body.innerHTML = renderSessionsView();
        }
        bindEvents(body);
    }

    function renderSessionsView() {
        const activeCount = state.sessions.filter(function (s) { return s.is_active_now; }).length;
        const totalPacks = state.sessions.filter(function (s) { return !!s.last_pack_sha256; }).length;

        let html = '';
        html += '<div class="mf-kpi-grid" style="margin-bottom:14px;">';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Sessions actives</div><div style="font-size:20px; font-weight:800; color:#10b981;">' + activeCount + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Total sessions ANPP</div><div style="font-size:20px; font-weight:800; color:var(--accent-blue);">' + state.sessions.length + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Packs SHA-256 exportés</div><div style="font-size:20px; font-weight:800; color:#7c3aed;">' + totalPacks + '</div></div>';
        html += '</div>';

        if (canCreateSession()) {
            html += '<form id="insp-room-create-form" style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:rgba(124,58,237,0.04); margin-bottom:16px;">';
            html += '<div style="font-size:12.5px; font-weight:700; margin-bottom:10px; color:#6d28d9;">🏛️ Ouvrir une Session de Salle d\'Inspection Virtuelle (48h — Secret Commercial Masqué)</div>';
            html += '<div class="mf-grid-3" style="gap:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Compte Inspecteur / Auditeur *</label><select id="ir-inspector" required style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"><option value="">— Sélectionner un inspecteur —</option>';
            state.inspectors.forEach(function (u) {
                html += '<option value="' + esc(u.id) + '">' + esc(u.first_name + ' ' + u.last_name) + ' (' + esc(u.email) + ')</option>';
            });
            html += '</select></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Intitulé de l\'inspection *</label><input type="text" id="ir-title" required value="Inspection ANPP — Contrôle BPF &amp; Dossiers CTD" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"></div>';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Durée d\'ouverture (heures)</label><select id="ir-duration" style="width:100%; min-height:38px; padding:6px 8px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-panel); color:var(--text-main);"><option value="24">24 heures</option><option value="48" selected>48 heures (Standard ANPP)</option><option value="72">72 heures</option><option value="120">5 jours (120h)</option></select></div>';
            html += '</div>';

            html += '<div class="mf-grid-2" style="gap:10px; margin-top:10px;">';
            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Dossiers CTD / DM circonscrits à l\'audit :</label><div style="max-height:110px; overflow-y:auto; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); font-size:12px;">';
            if (state.dossiers.length === 0) {
                html += '<span style="color:var(--text-muted);">Aucun dossier disponible</span>';
            } else {
                state.dossiers.forEach(function (d) {
                    const lbl = (d.dossier_code || d.internal_reference || d.id) + (d.medicine && d.medicine.brand_name_fr ? (' — ' + d.medicine.brand_name_fr) : '');
                    html += '<label style="display:flex; align-items:center; gap:6px; padding:3px 0; cursor:pointer;"><input type="checkbox" class="ir-dossier-chk" value="' + esc(d.id) + '"> <span>' + esc(lbl) + '</span></label>';
                });
            }
            html += '</div></div>';

            html += '<div><label style="font-size:11.5px; font-weight:600; display:block; margin-bottom:4px;">Lots DCE circonscrits &amp; Options :</label><div style="max-height:110px; overflow-y:auto; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); font-size:12px;">';
            html += '<label style="display:flex; align-items:center; gap:6px; padding:2px 0; cursor:pointer;"><input type="checkbox" id="ir-inc-corp" checked> <span>Inclure Agréments MIPH</span></label>';
            html += '<label style="display:flex; align-items:center; gap:6px; padding:2px 0; cursor:pointer;"><input type="checkbox" id="ir-inc-sops" checked> <span>Inclure SOP Qualité en vigueur</span></label>';
            html += '<label style="display:flex; align-items:center; gap:6px; padding:2px 0; cursor:pointer;"><input type="checkbox" id="ir-inc-asmf" checked> <span>Inclure Parties Fermées ASMF 3.2.S</span></label>';
            const eqmsCheckedAttr = (window.tenantFeatures && window.tenantFeatures.eqms_enabled === false) ? '' : ' checked';
            html += '<label style="display:flex; align-items:center; gap:6px; padding:2px 0; cursor:pointer;"><input type="checkbox" id="ir-inc-eqms"' + eqmsCheckedAttr + '> <span>Inclure Sanad eQMS Qualité BPF (circonscrit · Loi 25-11)</span></label>';
            state.lots.slice(0, 15).forEach(function (l) {
                html += '<label style="display:flex; align-items:center; gap:6px; padding:2px 0; cursor:pointer;"><input type="checkbox" class="ir-lot-chk" value="' + esc(l.id) + '"> <span>Lot ' + esc(l.lot_number) + ' — ' + esc(l.commercial_name) + '</span></label>';
            });
            html += '</div></div>';
            html += '</div>';

            html += '<div style="margin-top:10px; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">';
            html += '<span style="font-size:11px; color:#0f766e; font-weight:600;">🔒 Secret commercial (PCSU, FOB, 1.A.4, 1.H.4) masqué automatiquement</span>';
            html += '<button type="submit" class="btn-pill" style="background:#6d28d9; color:#fff; border:none; font-weight:700; min-height:38px;">🚀 Activer la Salle d\'Inspection</button>';
            html += '</div></form>';
        }

        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12.5px;">';
        html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;">';
        html += '<th style="padding:8px;">Session &amp; Autorité</th><th style="padding:8px;">Inspecteur</th><th style="padding:8px;">Périmètre</th><th style="padding:8px;">Statut / Temps</th><th style="padding:8px;">Actions</th>';
        html += '</tr></thead><tbody>';

        if (state.sessions.length === 0) {
            html += '<tr><td colspan="5" style="padding:18px; text-align:center; color:var(--text-muted);">Aucune session de Salle d\'Inspection Virtuelle configurée.</td></tr>';
        } else {
            state.sessions.forEach(function (s) {
                let badge = '<span style="background:rgba(16,185,129,0.14); color:#059669; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">ACTIVE (' + formatRemaining(s.remaining_minutes) + ')</span>';
                if (s.status === 'revoked') {
                    badge = '<span style="background:rgba(100,116,139,0.16); color:#475569; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">RÉVOQUÉE</span>';
                } else if (!s.is_active_now) {
                    badge = '<span style="background:rgba(239,68,68,0.14); color:#dc2626; padding:2px 8px; border-radius:999px; font-weight:700; font-size:11px;">EXPIRÉE</span>';
                }
                const dCnt = (s.allowed_dossier_ids || []).length;
                const lCnt = (s.allowed_lot_release_ids || []).length;
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:8px;"><strong>' + esc(s.session_code) + '</strong><div style="font-size:11px; color:var(--text-muted);">' + esc(s.title) + ' · ' + esc(s.authority_name) + '</div></td>';
                html += '<td style="padding:8px;">' + esc(s.inspector_name) + '<div style="font-size:11px; color:var(--text-muted);">' + esc(s.inspector_email || '') + '</div></td>';
                html += '<td style="padding:8px;">' + dCnt + ' dossier(s) · ' + lCnt + ' lot(s)' + (s.last_pack_sha256 ? ('<div style="font-size:10.5px; color:#6d28d9;">ZIP SHA-256: ' + esc(s.last_pack_sha256.slice(0, 12)) + '…</div>') : '') + '</td>';
                html += '<td style="padding:8px;">' + badge + '<div style="font-size:10.5px; color:var(--text-muted);">Fin : ' + formatDateTime(s.expires_at) + '</div></td>';
                html += '<td style="padding:8px; display:flex; gap:6px; flex-wrap:wrap;">';
                html += '<button type="button" class="btn-pill ir-btn-open" data-session-id="' + esc(s.id) + '" style="font-size:11px; min-height:34px; background:rgba(37,99,235,0.1); color:var(--accent-blue); border-color:rgba(37,99,235,0.35);">👁️ Ouvrir</button>';
                html += '<button type="button" class="btn-pill ir-btn-pack" data-session-id="' + esc(s.id) + '" style="font-size:11px; min-height:34px; background:rgba(124,58,237,0.12); color:#6d28d9; border-color:rgba(124,58,237,0.35);">📦 Pack 1-Clic</button>';
                if (isManager() && s.status !== 'revoked') {
                    html += '<button type="button" class="btn-pill ir-btn-extend" data-session-id="' + esc(s.id) + '" style="font-size:11px; min-height:34px;">⏱️ +24h</button>';
                    html += '<button type="button" class="btn-pill ir-btn-revoke" data-session-id="' + esc(s.id) + '" style="font-size:11px; min-height:34px; background:rgba(239,68,68,0.1); color:#dc2626; border-color:rgba(239,68,68,0.35);">🚫 Clôturer</button>';
                }
                html += '</td></tr>';
            });
        }
        html += '</tbody></table></div>';
        return html;
    }

    function renderWorkspaceView(ws) {
        const s = ws.session || {};
        let html = '';
        html += '<div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px; margin-bottom:14px; padding:10px 12px; border-radius:8px; background:rgba(15,118,110,0.08); border-left:4px solid #0f766e;">';
        html += '<div><strong>🏛️ ' + esc(s.session_code) + ' — ' + esc(s.title) + '</strong><div style="font-size:11.5px; color:var(--text-muted);">Mode Lecture Seule · Secret Commercial (PCSU/FOB) Masqué · Temps restant : <strong>' + formatRemaining(s.remaining_minutes) + '</strong></div></div>';
        html += '<div style="display:flex; gap:8px; flex-wrap:wrap;">';
        html += '<button type="button" class="btn-pill ir-btn-pack" data-session-id="' + esc(s.id) + '" style="background:#6d28d9; color:#fff; border:none; font-weight:700; min-height:36px;">📦 Pack d\'Inspection (1 Clic — ZIP SHA-256)</button>';
        html += '<button type="button" class="btn-pill" id="ir-btn-back" style="min-height:36px;">← Retour aux sessions</button>';
        html += '</div></div>';

        html += '<div class="mf-kpi-grid" style="margin-bottom:14px;">';
        html += '<div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Dossiers CTD/DM</div><div style="font-size:18px; font-weight:800;">' + (ws.dossiers || []).length + '</div></div>';
        html += '<div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Lots DCE</div><div style="font-size:18px; font-weight:800;">' + (ws.lots || []).length + '</div></div>';
        html += '<div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">ASMF 3.2.S</div><div style="font-size:18px; font-weight:800;">' + (ws.asmf_deposits || []).length + '</div></div>';
        html += '<div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">SOP &amp; Agréments</div><div style="font-size:18px; font-weight:800;">' + ((ws.sops || []).length + (ws.agrements_miph || []).length) + '</div></div>';
        html += '</div>';

        // Dossiers CTD/DM
        html += '<h4 style="margin:12px 0 6px; font-size:13px;">📁 Dossiers CTD / DM circonscrits</h4>';
        if (!ws.dossiers || ws.dossiers.length === 0) {
            html += '<p style="font-size:12px; color:var(--text-muted);">Aucun dossier sélectionné dans le périmètre de cette inspection.</p>';
        } else {
            ws.dossiers.forEach(function (d) {
                html += '<div style="border:1px solid var(--border-color); border-radius:8px; padding:10px; margin-bottom:10px; background:var(--bg-app);">';
                html += '<div style="display:flex; justify-content:space-between; flex-wrap:wrap; gap:6px; margin-bottom:6px;"><strong>' + esc(d.dossier_code) + ' — ' + esc(d.product_name) + '</strong><span style="font-size:11.5px; color:#0f766e; font-weight:700;">Complétude : ' + (d.completeness_percent || 0) + '% · ' + esc(d.status) + '</span></div>';
                html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12px;"><thead><tr style="border-bottom:1px solid var(--border-color); text-align:left;"><th style="padding:5px;">Code</th><th style="padding:5px;">Pièce</th><th style="padding:5px;">Statut</th><th style="padding:5px;">GED / Sceau</th></tr></thead><tbody>';
                (d.items || []).slice(0, 40).forEach(function (it) {
                    const rowStyle = it.is_financial_masked ? 'background:rgba(245,158,11,0.08); color:#92400e;' : '';
                    html += '<tr style="border-bottom:1px solid var(--border-color); ' + rowStyle + '"><td style="padding:5px;"><strong>' + esc(it.item_code) + '</strong></td><td style="padding:5px;">' + esc(it.title_fr) + '</td><td style="padding:5px;">' + esc(it.status) + '</td><td style="padding:5px;">' + (it.is_financial_masked ? '🔒 Masqué' : esc(it.ged_document_code || '—')) + '</td></tr>';
                });
                html += '</tbody></table></div></div>';
            });
        }

        // ASMF 3.2.S
        if (ws.asmf_deposits && ws.asmf_deposits.length > 0) {
            html += '<h4 style="margin:12px 0 6px; font-size:13px;">🔐 Parties Fermées ASMF 3.2.S (Accès Évaluateur ANPP)</h4>';
            html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12px;"><thead><tr style="border-bottom:1px solid var(--border-color); text-align:left;"><th style="padding:6px;">Référence ASMF</th><th style="padding:6px;">Substance</th><th style="padding:6px;">SHA-256</th><th style="padding:6px;">Action</th></tr></thead><tbody>';
            ws.asmf_deposits.forEach(function (dep) {
                html += '<tr style="border-bottom:1px solid var(--border-color);"><td style="padding:6px;"><strong>' + esc(dep.asmf_reference) + '</strong> (' + esc(dep.section_code) + ')</td><td style="padding:6px;">' + esc(dep.substance_name) + '</td><td style="padding:6px;"><code>' + esc((dep.file_sha256 || '').slice(0, 16)) + '…</code></td><td style="padding:6px;"><button type="button" class="btn-pill ir-asmf-dl" data-deposit-id="' + esc(dep.id) + '" style="font-size:11px; min-height:32px;">⬇️ Télécharger</button></td></tr>';
            });
            html += '</tbody></table></div>';
        }

        // Dossier Qualité Sanad eQMS circonscrit (Jalon 3.7 · Lecture seule + Anonymisation Loi 25-11)
        if (ws.eqms) {
            var eq = ws.eqms;
            html += '<h4 style="margin:12px 0 6px; font-size:13px;">✅ Dossier Qualité Sanad eQMS (Lecture Seule · Déclarants Patients Anonymisés Loi 25-11)</h4>';
            html += '<div class="mf-kpi-grid" style="gap:8px; margin-bottom:10px;">';
            html += '<div style="padding:8px 10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Déviations BPF</div><div style="font-size:16px; font-weight:800;">' + (eq.deviations || []).length + '</div></div>';
            html += '<div style="padding:8px 10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Plans CAPA &amp; VOE</div><div style="font-size:16px; font-weight:800;">' + (eq.capas || []).length + '</div></div>';
            html += '<div style="padding:8px 10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Change Controls / Audits</div><div style="font-size:16px; font-weight:800;">' + (eq.change_controls || []).length + ' / ' + (eq.audits || []).length + '</div></div>';
            html += '<div style="padding:8px 10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Formations SOP / Réclamations</div><div style="font-size:16px; font-weight:800;">' + Math.round(eq.training_compliance_rate || 0) + '% · ' + (eq.complaints || []).length + ' récl.</div></div>';
            html += '</div>';
            if ((eq.deviations || []).length > 0 || (eq.capas || []).length > 0 || (eq.complaints || []).length > 0) {
                html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:11.5px; margin-bottom:10px;"><thead><tr style="border-bottom:1px solid var(--border-color); text-align:left;"><th style="padding:5px;">Type</th><th style="padding:5px;">Code</th><th style="padding:5px;">Intitulé / Objet</th><th style="padding:5px;">Statut / Sceau</th></tr></thead><tbody>';
                (eq.deviations || []).slice(0, 10).forEach(function (d) {
                    html += '<tr style="border-bottom:1px solid var(--border-color);"><td style="padding:5px;">⚠️ Déviation</td><td style="padding:5px;"><strong>' + esc(d.deviation_code) + '</strong></td><td style="padding:5px;">' + esc(d.title) + '</td><td style="padding:5px;">' + esc(d.status) + (d.seal_hash ? ' · 🔒 SHA-256' : '') + '</td></tr>';
                });
                (eq.capas || []).slice(0, 10).forEach(function (c) {
                    html += '<tr style="border-bottom:1px solid var(--border-color);"><td style="padding:5px;">🛠️ CAPA</td><td style="padding:5px;"><strong>' + esc(c.capa_code) + '</strong></td><td style="padding:5px;">' + esc(c.title) + '</td><td style="padding:5px;">' + esc(c.status) + (c.voe_verified ? ' · ✅ VOE' : '') + '</td></tr>';
                });
                (eq.complaints || []).slice(0, 10).forEach(function (r) {
                    html += '<tr style="border-bottom:1px solid var(--border-color);"><td style="padding:5px;">📢 Réclamation</td><td style="padding:5px;"><strong>' + esc(r.complaint_code) + '</strong></td><td style="padding:5px;">' + esc(r.description) + ' (' + esc(r.reporter_name || r.source_channel) + ')</td><td style="padding:5px;">' + esc(r.status) + '</td></tr>';
                });
                html += '</tbody></table></div>';
            }
        }

        // Audit Trail circonscrit
        html += '<h4 style="margin:12px 0 6px; font-size:13px;">🛡️ Audit Trail SHA-256 circonscrit (' + (ws.audit_trail || []).length + ' entrées)</h4>';
        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:11.5px;"><thead><tr style="border-bottom:1px solid var(--border-color); text-align:left;"><th style="padding:5px;">Date UTC</th><th style="padding:5px;">Action</th><th style="padding:5px;">Acteur</th><th style="padding:5px;">Hash SHA-256</th></tr></thead><tbody>';
        (ws.audit_trail || []).slice(0, 30).forEach(function (ae) {
            html += '<tr style="border-bottom:1px solid var(--border-color);"><td style="padding:5px;">' + formatDateTime(ae.created_at) + '</td><td style="padding:5px;"><strong>' + esc(ae.action) + '</strong></td><td style="padding:5px;">' + esc(ae.user_email) + '</td><td style="padding:5px;"><code>' + esc((ae.sha256_hash || '').slice(0, 16)) + '…</code></td></tr>';
        });
        html += '</tbody></table></div>';

        return html;
    }

    function bindEvents(container) {
        const form = container.querySelector('#insp-room-create-form');
        if (form) {
            form.addEventListener('submit', async function (e) {
                e.preventDefault();
                const dossierIDs = [];
                container.querySelectorAll('.ir-dossier-chk:checked').forEach(function (cb) { dossierIDs.push(cb.value); });
                const lotIDs = [];
                container.querySelectorAll('.ir-lot-chk:checked').forEach(function (cb) { lotIDs.push(cb.value); });

                const payload = {
                    inspector_user_id: document.getElementById('ir-inspector').value,
                    title: document.getElementById('ir-title').value,
                    duration_hours: parseInt(document.getElementById('ir-duration').value, 10) || 48,
                    allowed_dossier_ids: dossierIDs,
                    allowed_lot_release_ids: lotIDs,
                    include_corporate_agrements: !!document.getElementById('ir-inc-corp').checked,
                    include_sops: !!document.getElementById('ir-inc-sops').checked,
                    include_asmf_restricted: !!document.getElementById('ir-inc-asmf').checked,
                    include_eqms: !!(document.getElementById('ir-inc-eqms') && document.getElementById('ir-inc-eqms').checked)
                };
                try {
                    await apiJson('/api/v1/inspection-room/sessions', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(payload)
                    });
                    if (typeof window.showToast === 'function') window.showToast('Salle d\'Inspection Virtuelle activée et tracée dans l\'Audit Trail.', 'success');
                    await refreshInspectionRoomData();
                    render();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }

        container.querySelectorAll('.ir-btn-open').forEach(function (btn) {
            btn.addEventListener('click', function () {
                openWorkspace(btn.getAttribute('data-session-id'));
            });
        });

        container.querySelectorAll('.ir-btn-pack').forEach(function (btn) {
            btn.addEventListener('click', function () {
                const sid = btn.getAttribute('data-session-id');
                window.open('/api/v1/inspection-room/sessions/' + encodeURIComponent(sid) + '/export-pack', '_blank', 'noopener');
            });
        });

        container.querySelectorAll('.ir-btn-extend').forEach(function (btn) {
            btn.addEventListener('click', async function () {
                const sid = btn.getAttribute('data-session-id');
                try {
                    await apiJson('/api/v1/inspection-room/sessions/' + encodeURIComponent(sid) + '/extend', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ add_hours: 24 })
                    });
                    if (typeof window.showToast === 'function') window.showToast('Session prolongée de +24h.', 'success');
                    await refreshInspectionRoomData();
                    render();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        });

        container.querySelectorAll('.ir-btn-revoke').forEach(function (btn) {
            btn.addEventListener('click', async function () {
                const sid = btn.getAttribute('data-session-id');
                let ok = false;
                if (typeof window.showConfirmModal === 'function') {
                    ok = await window.showConfirmModal(
                        'Clôturer la Salle d\'Inspection ?',
                        'L\'inspecteur ANPP perdra immédiatement l\'accès à cette session temporaire (action journalisée).',
                        { confirmText: 'Clôturer', danger: true }
                    );
                }
                if (!ok) return;
                try {
                    await apiJson('/api/v1/inspection-room/sessions/' + encodeURIComponent(sid), { method: 'DELETE' });
                    if (typeof window.showToast === 'function') window.showToast('Session d\'inspection clôturée immédiatement.', 'success');
                    await refreshInspectionRoomData();
                    render();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        });

        const backBtn = container.querySelector('#ir-btn-back');
        if (backBtn) {
            backBtn.addEventListener('click', function () {
                state.view = 'sessions';
                state.activeWorkspace = null;
                render();
            });
        }

        container.querySelectorAll('.ir-asmf-dl').forEach(function (btn) {
            btn.addEventListener('click', function () {
                const depId = btn.getAttribute('data-deposit-id');
                window.open('/api/v1/extranet/asmf/deposits/' + encodeURIComponent(depId) + '/download', '_blank', 'noopener');
            });
        });
    }
})();

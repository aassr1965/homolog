// ============================================================================
// JALON 2.10 — MISES À JOUR RÉGLEMENTAIRES HORS-LIGNE (.PKG SIGNÉS Ed25519)
// Conformité AGENTS.md : Zéro alert/confirm/prompt, Mobile-First, Modale déplaçable
// ============================================================================

(function () {
    'use strict';

    const state = {
        packages: [],
        activeOverridesCount: 0,
        trustedPubKeyFP: '',
        selectedFile: null,
        diffReport: null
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

    window.openRegPackagesModal = async function () {
        const modal = document.getElementById('modal-reg-packages');
        if (!modal) return;
        state.selectedFile = null;
        state.diffReport = null;

        if (typeof window.openModal === 'function') {
            window.openModal('modal-reg-packages');
        } else {
            modal.style.display = 'flex';
        }
        await loadPackagesHistory();
        render();
    };

    async function loadPackagesHistory() {
        const body = document.getElementById('reg-packages-body');
        if (body) {
            body.innerHTML = '<div style="padding:24px; text-align:center; color:var(--text-muted);">Chargement du gestionnaire de paquets .pkg signés...</div>';
        }
        try {
            const resp = await apiJson('/api/v1/system/reg-packages');
            state.packages = (resp && resp.packages) ? resp.packages : [];
            state.activeOverridesCount = (resp && resp.active_overrides_count) || 0;
            state.trustedPubKeyFP = (resp && resp.trusted_pubkey_fp) || '';
        } catch (err) {
            if (typeof window.showToast === 'function') {
                window.showToast('Mises à jour .pkg : ' + err.message, 'error');
            }
        }
    }

    function render() {
        const body = document.getElementById('reg-packages-body');
        if (!body) return;

        let html = '';
        html += '<div class="mf-kpi-grid" style="margin-bottom:14px;">';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Paquets .pkg déployés</div><div style="font-size:20px; font-weight:800; color:#10b981;">' + state.packages.length + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Modèles actifs à chaud</div><div style="font-size:20px; font-weight:800; color:var(--accent-blue);">' + state.activeOverridesCount + '</div></div>';
        html += '<div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-app);"><div style="font-size:11px; color:var(--text-muted);">Empreinte Clé Ed25519</div><div style="font-size:13px; font-weight:800; font-family:monospace; color:#0f766e; margin-top:4px;">' + esc(state.trustedPubKeyFP || '—') + '</div></div>';
        html += '</div>';

        // Zone d'importation .pkg + bouton échantillon signé
        html += '<div style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:rgba(15,118,110,0.04); margin-bottom:16px;">';
        html += '<div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px; margin-bottom:10px;">';
        html += '<strong style="font-size:12.5px; color:#0f766e;">📦 Analyser un Paquet Réglementaire Signé (.pkg — Hors-Ligne)</strong>';
        html += '<button type="button" class="btn-pill" id="pkg-btn-sample" style="font-size:11px; min-height:34px;">⬇️ Télécharger un .pkg de test signé Ed25519</button>';
        html += '</div>';
        html += '<div class="mf-grid-2" style="gap:10px; align-items:center;">';
        html += '<input type="file" id="pkg-file-input" accept=".pkg,.json" style="width:100%; min-height:38px; padding:6px; border-radius:6px; border:1px dashed var(--border-color); background:var(--bg-panel); color:var(--text-main);">';
        html += '<div style="display:flex; gap:8px; flex-wrap:wrap; justify-content:flex-end;">';
        html += '<button type="button" class="btn-pill" id="pkg-btn-preview" style="background:var(--accent-blue); color:#fff; border:none; font-weight:700; min-height:38px;">🔍 Vérifier Signature &amp; Voir le Diff</button>';
        html += '</div></div></div>';

        // Zone Diff si un paquet a été analysé
        if (state.diffReport) {
            const r = state.diffReport;
            const sigBg = r.signature_valid ? 'rgba(16,185,129,0.1)' : 'rgba(239,68,68,0.12)';
            const sigBorder = r.signature_valid ? '#10b981' : '#dc2626';
            const sigColor = r.signature_valid ? '#065f46' : '#991b1b';

            html += '<div style="padding:12px; border:1.5px solid ' + sigBorder + '; border-radius:8px; background:' + sigBg + '; margin-bottom:16px;">';
            html += '<div style="display:flex; justify-content:space-between; align-items:flex-start; flex-wrap:wrap; gap:8px; margin-bottom:10px;">';
            html += '<div><div style="font-weight:800; font-size:13px; color:' + sigColor + ';">' + (r.signature_valid ? '✅ Signature Ed25519 Authentifiée' : '❌ Signature Invalide — Déploiement Bloqué') + '</div>';
            html += '<div style="font-size:11.5px; color:var(--text-main); margin-top:2px;">' + esc(r.signature_message) + '</div>';
            html += '<div style="font-size:11.5px; color:var(--text-muted); margin-top:4px;"><strong>' + esc(r.package_id) + '</strong> v' + esc(r.package_version) + ' — ' + esc(r.title) + ' (SHA-256 : <code>' + esc((r.payload_sha256 || '').slice(0, 16)) + '…</code>)</div></div>';
            if (r.signature_valid) {
                html += '<button type="button" class="btn-pill" id="pkg-btn-apply" style="background:#059669; color:#fff; border:none; font-weight:700; min-height:38px;">🚀 Appliquer sans redémarrage (' + (r.added_count || 0) + ' ajout(s), ' + (r.modified_count || 0) + ' modif.)</button>';
            }
            html += '</div>';

            if (r.release_notes) {
                html += '<div style="font-size:12px; background:var(--bg-panel); padding:8px 10px; border-radius:6px; margin-bottom:10px; border:1px solid var(--border-color);"><strong>Notes de version :</strong> ' + esc(r.release_notes) + '</div>';
            }

            html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12px; background:var(--bg-panel);">';
            html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;"><th style="padding:7px;">Changement</th><th style="padding:7px;">Type &amp; Code</th><th style="padding:7px;">Modèle Actuel</th><th style="padding:7px;">Nouveau Modèle (.pkg)</th></tr></thead><tbody>';
            (r.items || []).forEach(function (it) {
                let badge = '<span style="background:rgba(100,116,139,0.15); color:#475569; padding:2px 7px; border-radius:999px; font-weight:700; font-size:10.5px;">INCHANGÉ</span>';
                if (it.change_type === 'added') {
                    badge = '<span style="background:rgba(16,185,129,0.16); color:#059669; padding:2px 7px; border-radius:999px; font-weight:700; font-size:10.5px;">+ AJOUTÉ</span>';
                } else if (it.change_type === 'modified') {
                    badge = '<span style="background:rgba(245,158,11,0.18); color:#b45309; padding:2px 7px; border-radius:999px; font-weight:700; font-size:10.5px;">~ MODIFIÉ</span>';
                }
                const kindLbl = it.model_kind === 'variation_rubrique' ? 'Variation' : (it.model_kind === 'regulatory_watch' ? '📜 Veille & PDF' : 'CTD');
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:7px;">' + badge + '</td>';
                html += '<td style="padding:7px;"><strong>' + esc(it.item_code) + '</strong><div style="font-size:10.5px; color:var(--text-muted);">' + kindLbl + ' · ' + esc(it.procedure_or_category) + '</div></td>';
                html += '<td style="padding:7px; color:var(--text-muted);">' + (it.old_title_fr ? (esc(it.old_title_fr) + ' [' + esc(it.old_requirement) + ']') : '<em>Absent</em>') + '</td>';
                html += '<td style="padding:7px;"><strong>' + esc(it.new_title_fr) + '</strong> [' + esc(it.new_requirement) + ']</td>';
                html += '</tr>';
            });
            html += '</tbody></table></div></div>';
        }

        // Historique des paquets déployés
        html += '<h4 style="margin:8px 0 8px; font-size:13px;">📜 Historique des Paquets .pkg Déployés</h4>';
        html += '<div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; font-size:12px;">';
        html += '<thead><tr style="border-bottom:2px solid var(--border-color); text-align:left;"><th style="padding:8px;">Paquet &amp; Version</th><th style="padding:8px;">Émetteur</th><th style="padding:8px;">Diff appliqué</th><th style="padding:8px;">SHA-256</th><th style="padding:8px;">Déployé par</th></tr></thead><tbody>';
        if (state.packages.length === 0) {
            html += '<tr><td colspan="5" style="padding:16px; text-align:center; color:var(--text-muted);">Aucun paquet réglementaire .pkg déployé sur cette instance.</td></tr>';
        } else {
            state.packages.forEach(function (p) {
                html += '<tr style="border-bottom:1px solid var(--border-color);">';
                html += '<td style="padding:8px;"><strong>' + esc(p.package_id) + '</strong> (v' + esc(p.package_version) + ')<div style="font-size:11px; color:var(--text-muted);">' + esc(p.title) + '</div></td>';
                html += '<td style="padding:8px;">' + esc(p.issued_by) + '</td>';
                html += '<td style="padding:8px;">+' + (p.added_count || 0) + ' / ~' + (p.modified_count || 0) + '</td>';
                html += '<td style="padding:8px;"><code>' + esc((p.payload_sha256 || '').slice(0, 14)) + '…</code></td>';
                html += '<td style="padding:8px;">' + esc(p.applied_by_email) + '<div style="font-size:10.5px; color:var(--text-muted);">' + formatDateTime(p.applied_at) + '</div></td>';
                html += '</tr>';
            });
        }
        html += '</tbody></table></div>';

        body.innerHTML = html;
        bindEvents(body);
    }

    function bindEvents(container) {
        const fileInput = container.querySelector('#pkg-file-input');
        if (fileInput) {
            fileInput.addEventListener('change', function () {
                state.selectedFile = (fileInput.files && fileInput.files[0]) ? fileInput.files[0] : null;
            });
        }

        const btnSample = container.querySelector('#pkg-btn-sample');
        if (btnSample) {
            btnSample.addEventListener('click', async function () {
                try {
                    const res = await fetch('/api/v1/system/reg-packages/generate-sample', { method: 'POST', credentials: 'include' });
                    if (!res.ok) throw new Error('HTTP ' + res.status);
                    const blob = await res.blob();
                    const url = URL.createObjectURL(blob);
                    const a = document.createElement('a');
                    a.href = url;
                    a.download = 'SANAD_ANPP_UPDATE_2026.pkg';
                    document.body.appendChild(a);
                    a.click();
                    a.remove();
                    URL.revokeObjectURL(url);
                    if (typeof window.showToast === 'function') window.showToast('Paquet .pkg signé Ed25519 téléchargé.', 'success');
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast('Erreur génération .pkg : ' + err.message, 'error');
                }
            });
        }

        const btnPreview = container.querySelector('#pkg-btn-preview');
        if (btnPreview) {
            btnPreview.addEventListener('click', async function () {
                if (!state.selectedFile) {
                    if (typeof window.showToast === 'function') window.showToast('Veuillez sélectionner un fichier .pkg.', 'warning');
                    return;
                }
                const fd = new FormData();
                fd.append('file', state.selectedFile);
                try {
                    state.diffReport = await apiJson('/api/v1/system/reg-packages/preview', { method: 'POST', body: fd });
                    render();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }

        const btnApply = container.querySelector('#pkg-btn-apply');
        if (btnApply) {
            btnApply.addEventListener('click', async function () {
                if (!state.selectedFile) return;
                let ok = false;
                if (typeof window.showConfirmModal === 'function') {
                    ok = await window.showConfirmModal(
                        'Déployer le paquet réglementaire sans redémarrage ?',
                        'Les nouveaux modèles CTD et rubriques de variations seront immédiatement actifs et tracés dans l\'Audit Trail SHA-256.',
                        { confirmText: 'Déployer à chaud' }
                    );
                }
                if (!ok) return;
                const fd = new FormData();
                fd.append('file', state.selectedFile);
                try {
                    const res = await apiJson('/api/v1/system/reg-packages/apply', { method: 'POST', body: fd });
                    if (typeof window.showToast === 'function') {
                        window.showToast('Paquet ' + res.package_id + ' appliqué à chaud sans redémarrage.', 'success');
                    }
                    state.selectedFile = null;
                    state.diffReport = null;
                    await loadPackagesHistory();
                    render();
                } catch (err) {
                    if (typeof window.showToast === 'function') window.showToast(err.message, 'error');
                }
            });
        }
    }
})();

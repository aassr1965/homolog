// ============================================================================
// Jalon 3.7 : Module Optionnel « Sanad eQMS » (Décret exécutif 22-247 BPF)
// Déviations, CAPA (+VOE), Change Control (+Passerelle 1-clic Variations),
// Audits internes/fournisseurs, Réclamations qualité & Formations SOP
// ============================================================================

let currentEQMSTab = 'deviations';
let eqmsOverviewCache = null;
let eqmsMedicinesCache = [];
let eqmsDevicesCache = [];
let eqmsComplaintsCache = [];
let eqmsComplaintProductFilter = '';
let eqmsSearchQuery = '';
let eqmsStatusFilter = 'all'; // all | open | critical | overdue | closed
let eqmsCurrentReportURL = '';

function openEQMSReportModal(url, title) {
    eqmsCurrentReportURL = url;
    const titleEl = document.getElementById('eqms-report-title');
    const iframe = document.getElementById('eqms-report-iframe');
    if (titleEl) titleEl.textContent = title || '🖨️ Aperçu Document BPF';
    if (iframe) iframe.src = url;
    openModal('modal-eqms-report');
}

function printEQMSReportIframe() {
    const iframe = document.getElementById('eqms-report-iframe');
    if (iframe && iframe.contentWindow) {
        iframe.contentWindow.focus();
        iframe.contentWindow.print();
    }
}

function openEQMSReportNewTab() {
    if (eqmsCurrentReportURL) {
        window.open(eqmsCurrentReportURL, '_blank');
    }
}

function eqmsIsOverdue(dateStr, isClosed) {
    if (!dateStr || isClosed) return 0;
    const d = new Date(dateStr);
    if (isNaN(d.getTime())) return 0;
    const diff = Math.floor((Date.now() - d.getTime()) / 86400000);
    return diff > 0 ? diff : 0;
}

function eqmsRenderFilterBar() {
    return `
        <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center; margin-bottom:10px; padding:8px 10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
            <input type="search" value="${eqmsEscapeHtml(eqmsSearchQuery)}" oninput="setEQMSSearch(this.value)" placeholder="🔍 Rechercher code, titre, lot, produit..." style="flex:1; min-width:180px; padding:6px 10px; border-radius:6px; border:1px solid var(--border-color); background:var(--bg-main); color:var(--text-main); font-size:12px;">
            <button class="btn-pill ${eqmsStatusFilter === 'all' ? 'btn-primary' : ''}" onclick="setEQMSStatusFilter('all')">Tous</button>
            <button class="btn-pill ${eqmsStatusFilter === 'open' ? 'btn-primary' : ''}" onclick="setEQMSStatusFilter('open')">Ouverts</button>
            <button class="btn-pill ${eqmsStatusFilter === 'critical' ? 'btn-primary' : ''}" onclick="setEQMSStatusFilter('critical')">🔴 Critiques</button>
            <button class="btn-pill ${eqmsStatusFilter === 'overdue' ? 'btn-primary' : ''}" onclick="setEQMSStatusFilter('overdue')">⏱️ En retard</button>
            <button class="btn-pill ${eqmsStatusFilter === 'closed' ? 'btn-primary' : ''}" onclick="setEQMSStatusFilter('closed')">✅ Clôturés</button>
        </div>
    `;
}

function setEQMSSearch(val) {
    eqmsSearchQuery = (val || '').trim();
    switchEQMSTab(currentEQMSTab);
}

function setEQMSStatusFilter(val) {
    eqmsStatusFilter = val || 'all';
    switchEQMSTab(currentEQMSTab);
}

function eqmsMatchesFilters(textFields, isClosed, isCritical, overdueDays) {
    if (eqmsStatusFilter === 'open' && isClosed) return false;
    if (eqmsStatusFilter === 'closed' && !isClosed) return false;
    if (eqmsStatusFilter === 'critical' && !isCritical) return false;
    if (eqmsStatusFilter === 'overdue' && overdueDays <= 0) return false;
    if (eqmsSearchQuery) {
        const q = eqmsSearchQuery.toLowerCase();
        const hay = textFields.filter(Boolean).join(' ').toLowerCase();
        if (!hay.includes(q)) return false;
    }
    return true;
}

// Modale Signature Électronique 21 CFR Part 11 (§11.200) pour clôtures Déviation / CAPA / Change Control
function openEQMS21CFR11CloseModal(kind, id, code) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    const labelMap = { deviation: 'Déviation BPF', capa: 'CAPA (+VOE)', cc: 'Change Control BPF' };
    titleEl.textContent = `✍️ Signature Électronique 21 CFR Part 11 — ${labelMap[kind] || kind} (${code})`;
    bodyEl.innerHTML = `
        <div style="padding:10px; border-radius:8px; background:rgba(29,78,216,0.08); border:1px solid rgba(29,78,216,0.25); font-size:12px; margin-bottom:12px; line-height:1.5;">
            <strong>Déclaration solennelle (21 CFR Part 11 / Décret 22-247) :</strong><br>
            Je certifie l'exactitude des investigations, la conformité aux Bonnes Pratiques de Fabrication et j'appose ma signature électronique scellée SHA-256 pour la clôture définitive de <strong>${eqmsEscapeHtml(code)}</strong>.
        </div>
        <div style="margin-bottom:10px;">
            <label>Mot de passe de votre compte (Re-authentification obligatoire) *</label>
            <input id="eqms-sign-pwd" type="password" autocomplete="current-password" placeholder="Saisissez votre mot de passe..." style="width:100%;">
        </div>
        <div>
            <label>Commentaire / Déclaration complémentaire (optionnel)</label>
            <input id="eqms-sign-decl" type="text" placeholder="Ex: Dossier vérifié et conforme BPF" style="width:100%;">
        </div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMS21CFR11Close('${kind}', '${id}', '${eqmsEscapeHtml(code)}')">✍️ Signer &amp; Sceller SHA-256</button>
        </div>
    `;
    openModal('modal-eqms-form');
}

async function submitEQMS21CFR11Close(kind, id, code) {
    const password = document.getElementById('eqms-sign-pwd')?.value || '';
    const declaration = document.getElementById('eqms-sign-decl')?.value || '';
    if (!password.trim()) {
        showToast('La re-saisie de votre mot de passe est obligatoire (21 CFR Part 11)', 'warning');
        return;
    }
    const urlMap = {
        deviation: `/api/v1/eqms/deviations/${id}/close`,
        capa: `/api/v1/eqms/capas/${id}/close`,
        cc: `/api/v1/eqms/change-controls/${id}/close`
    };
    const res = await fetch(urlMap[kind], {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ password, declaration })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast(`${code} clôturé(e) et scellé(e) 21 CFR Part 11 (SHA-256)`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Signature / clôture refusée', 'error');
    }
}

// Sélecteur Coffre-Fort GED (Sanad Vault — Branche 02_ Assurance Qualité)
async function openEQMSGEDPicker(targetKind, targetId, targetCode) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    titleEl.textContent = `📎 Rattacher une Preuve GED (Sanad Vault) — ${targetCode}`;
    bodyEl.innerHTML = `<div style="padding:16px; text-align:center; color:var(--text-muted);">Chargement du coffre-fort GED...</div>`;
    openModal('modal-eqms-form');

    let docs = [];
    try {
        const res = await fetch('/api/v1/ged/documents', { credentials: 'include' });
        if (res.ok) {
            const d = await res.json();
            docs = d.documents || d.items || (Array.isArray(d) ? d : []);
        }
    } catch (_) {}
    const sorted = docs.sort((a, b) => ((b.taxonomy_path || '').startsWith('02_') ? 1 : 0) - ((a.taxonomy_path || '').startsWith('02_') ? 1 : 0));
    if (sorted.length === 0) {
        bodyEl.innerHTML = `<p style="color:var(--text-muted);">Aucun document disponible en GED. Déposez d'abord votre preuve dans <strong>📁 GED BPF</strong>.</p>`;
        return;
    }
    bodyEl.innerHTML = `
        <div style="margin-bottom:10px;">
            <label>Sélectionner un document du coffre-fort GED (priorité branche 02_ Qualité) :</label>
            <select id="eqms-ged-select" style="width:100%;">
                ${sorted.map(doc => `<option value="${doc.id}">[${eqmsEscapeHtml(doc.document_code || 'GED')}] ${eqmsEscapeHtml(doc.title_fr || doc.title || '')} (${eqmsEscapeHtml(doc.taxonomy_path || '')})</option>`).join('')}
            </select>
        </div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMSGEDLink('${targetKind}', '${targetId}')">📎 Rattacher Preuve GED</button>
        </div>
    `;
}

async function submitEQMSGEDLink(targetKind, targetId) {
    const gedID = document.getElementById('eqms-ged-select')?.value;
    if (!gedID) return;
    const url = targetKind === 'deviation'
        ? `/api/v1/eqms/deviations/${targetId}/ged-document`
        : `/api/v1/eqms/audits/${targetId}/ged-report`;
    const res = await fetch(url, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ged_document_id: gedID })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast(`Document GED (${data.ged_document_code || 'OK'}) rattaché`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Échec rattachement GED', 'error');
    }
}

function eqmsEscapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#039;');
}

function updateEQMSToolbar() {
    const tb = document.getElementById('main-toolbar');
    if (!tb) return;
    tb.innerHTML = `
        <button class="btn-pill btn-primary" onclick="openEQMSCreateModal('deviation')">➕ Déviation</button>
        <button class="btn-pill" onclick="openEQMSCreateModal('capa')">🛠️ CAPA</button>
        <button class="btn-pill" onclick="openEQMSCreateModal('cc')">🔀 Change Control</button>
        <button class="btn-pill" onclick="openEQMSCreateModal('audit')">🔎 Audit</button>
        <button class="btn-pill" onclick="openEQMSCreateModal('complaint')">📢 Réclamation</button>
        <button class="btn-pill" onclick="openEQMSCreateModal('training')">🎓 Diffuser SOP</button>
        <button class="btn-pill" onclick="initEQMSDashboard()">🔄 Actualiser</button>
        <div style="margin-left:auto; font-size:11px; color:var(--text-muted);">
            Référentiel : <strong style="color:var(--accent-blue);">Sanad eQMS · Décret 22-247 BPF &amp; 21 CFR Part 11</strong>
        </div>
    `;
}

function renderEQMSTree() {
    const container = document.getElementById('tree-root');
    if (!container) return;
    const ov = eqmsOverviewCache || {};
    container.innerHTML = `
        <div class="tree-node ${currentEQMSTab === 'deviations' ? 'selected' : ''}" onclick="switchEQMSTab('deviations')">
            <span class="chevron">⚠️</span>
            <span>Déviations &amp; Non-Conformités</span>
            <span class="count-badge ${ov.critical_deviations > 0 ? 'req' : 'warn'}">${ov.open_deviations || 0}</span>
        </div>
        <div class="tree-node ${currentEQMSTab === 'capas' ? 'selected' : ''}" onclick="switchEQMSTab('capas')">
            <span class="chevron">🛠️</span>
            <span>Plans CAPA &amp; VOE</span>
            <span class="count-badge ${ov.capas_pending_voe > 0 ? 'warn' : 'ok'}">${ov.open_capas || 0}</span>
        </div>
        <div class="tree-node ${currentEQMSTab === 'change_controls' ? 'selected' : ''}" onclick="switchEQMSTab('change_controls')">
            <span class="chevron">🔀</span>
            <span>Change Control &amp; Variations</span>
            <span class="count-badge ok">${ov.open_change_controls || 0}</span>
        </div>
        <div class="tree-node ${currentEQMSTab === 'audits' ? 'selected' : ''}" onclick="switchEQMSTab('audits')">
            <span class="chevron">🔎</span>
            <span>Audits Internes &amp; Fournisseurs</span>
            <span class="count-badge ok">${ov.planned_or_active_audits || 0}</span>
        </div>
        <div class="tree-node ${currentEQMSTab === 'complaints' ? 'selected' : ''}" onclick="switchEQMSTab('complaints')">
            <span class="chevron">📢</span>
            <span>Réclamations Qualité</span>
            <span class="count-badge warn">${ov.open_complaints || 0}</span>
        </div>
        <div class="tree-node ${currentEQMSTab === 'trainings' ? 'selected' : ''}" onclick="switchEQMSTab('trainings')">
            <span class="chevron">🎓</span>
            <span>Habilitations &amp; Formations SOP</span>
            <span class="count-badge ok">${Math.round(ov.training_compliance_rate ?? 100)}%</span>
        </div>
        <div style="margin:12px 8px; padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color); font-size:11px; color:var(--text-dim); line-height:1.45;">
            <strong style="color:var(--text-main);">Garde-fous BPF / ALCOA+</strong><br>
            • SoD : clôture indépendante obligatoire<br>
            • CAPA : <strong>VOE</strong> bloquante avant clôture<br>
            • Change Control : passerelle 1-clic <strong>LD-DEPP07</strong>
        </div>
    `;
}

async function initEQMSDashboard() {
    updateEQMSToolbar();
    try {
        const res = await fetch('/api/v1/eqms/overview', { credentials: 'include' });
        if (res.status === 403) {
            renderEQMSDisabledNotice();
            return;
        }
        if (res.ok) {
            eqmsOverviewCache = await res.json();
        }
    } catch (e) {
        console.error('Erreur chargement overview eQMS:', e);
    }
    try {
        const medRes = await fetch('/api/v1/medicines', { credentials: 'include' });
        if (medRes.ok) {
            const mData = await medRes.json();
            eqmsMedicinesCache = mData.medicines || mData.items || (Array.isArray(mData) ? mData : []);
        }
    } catch (_) {}
    try {
        const dmRes = await fetch('/api/v1/medical-devices', { credentials: 'include' });
        if (dmRes.ok) {
            const dData = await dmRes.json();
            eqmsDevicesCache = dData.medical_devices || dData.devices || dData.items || (Array.isArray(dData) ? dData : []);
        }
    } catch (_) {}

    renderEQMSTree();
    renderEQMSPreviewSummary();
    await switchEQMSTab(currentEQMSTab || 'deviations');
}

function renderEQMSPreviewSummary() {
    const preview = document.getElementById('preview-body');
    if (!preview) return;
    const ov = eqmsOverviewCache || {};
    preview.innerHTML = `
        <div style="padding:14px; text-align:left;">
            <h4 style="margin:0 0 10px 0; color:var(--text-main);">✅ Cockpit Sanad eQMS (BPF)</h4>
            <p style="font-size:12px; color:var(--text-muted); line-height:1.5; margin:0 0 12px 0;">
                Système de Management de la Qualité Électronique conforme au <strong>Décret exécutif n° 22-247 (BPF)</strong> et <strong>21 CFR Part 11</strong>.
            </p>
            <div style="display:flex; flex-direction:column; gap:8px; font-size:12px;">
                <div style="padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <strong>⚠️ Déviations &amp; CAPA :</strong> ${ov.open_deviations || 0} déviation(s) ouverte(s), ${ov.open_capas || 0} CAPA active(s) (${ov.capas_pending_voe || 0} en attente VOE).
                </div>
                <div style="padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <strong>🔀 Change Control &amp; Variations :</strong> ${ov.open_change_controls || 0} en cours · ${ov.cc_linked_to_variations || 0} lié(s) à <em>Sanad Variations</em> (LD-DEPP07).
                </div>
                <div style="padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <strong>🔎 Audits &amp; Réclamations :</strong> ${ov.planned_or_active_audits || 0} audit(s) actif(s), ${ov.open_audit_findings || 0} constat(s), ${ov.open_complaints || 0} réclamation(s).
                </div>
                <div style="padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <strong>🎓 Formations SOP :</strong> Taux de conformité <strong>${Math.round(ov.training_compliance_rate ?? 100)} %</strong> (${ov.pending_trainings || 0} lecture(s) en attente).
                </div>
            </div>
        </div>
    `;
}

function renderEQMSDisabledNotice() {
    const body = document.getElementById('table-container');
    if (!body) return;
    body.innerHTML = `
        <div style="max-width:560px; margin:40px auto; padding:24px; border-radius:12px; background:var(--bg-surface); border:1px solid var(--border-color); text-align:center;">
            <div style="font-size:36px; margin-bottom:10px;">🔒</div>
            <h3 style="margin:0 0 8px 0; color:var(--text-main);">Option « Sanad eQMS » non activée</h3>
            <p style="font-size:13px; color:var(--text-muted); line-height:1.5; margin-bottom:16px;">
                Le module <strong>Sanad eQMS</strong> (Déviations, CAPA avec VOE, Change Control BPF connecté aux Variations ANPP, Audits, Réclamations &amp; Formations SOP) est une option commerciale activable par établissement (<code>eqms_enabled</code>).
            </p>
            <p style="font-size:12px; color:var(--text-dim);">
                Contactez votre Administrateur SaaS / Éditeur pour activer l'offre <strong>Suite RIM + eQMS</strong>.
            </p>
        </div>
    `;
}

function renderEQMSHeaderKPIs() {
    const ov = eqmsOverviewCache || {};
    return `
        <div class="mf-kpi-grid" style="margin-bottom:14px;">
            <div class="kpi-card" style="padding:12px; border-radius:10px; background:var(--bg-surface); border:1px solid var(--border-color); cursor:pointer;" onclick="switchEQMSTab('deviations')">
                <div style="font-size:11px; color:var(--text-muted);">⚠️ Déviations Ouvertes</div>
                <div style="font-size:20px; font-weight:800; color:${ov.critical_deviations > 0 ? '#dc2626' : 'var(--text-main)'};">${ov.open_deviations || 0}</div>
                <div style="font-size:10.5px; color:var(--text-dim);">dont ${ov.critical_deviations || 0} critique(s)</div>
            </div>
            <div class="kpi-card" style="padding:12px; border-radius:10px; background:var(--bg-surface); border:1px solid var(--border-color); cursor:pointer;" onclick="switchEQMSTab('capas')">
                <div style="font-size:11px; color:var(--text-muted);">🛠️ CAPA Actives</div>
                <div style="font-size:20px; font-weight:800; color:var(--accent-blue);">${ov.open_capas || 0}</div>
                <div style="font-size:10.5px; color:var(--text-dim);">${ov.capas_pending_voe || 0} en attente de VOE</div>
            </div>
            <div class="kpi-card" style="padding:12px; border-radius:10px; background:var(--bg-surface); border:1px solid var(--border-color); cursor:pointer;" onclick="switchEQMSTab('change_controls')">
                <div style="font-size:11px; color:var(--text-muted);">🔀 Change Controls</div>
                <div style="font-size:20px; font-weight:800; color:#7c3aed;">${ov.open_change_controls || 0}</div>
                <div style="font-size:10.5px; color:var(--text-dim);">${ov.cc_linked_to_variations || 0} lié(s) à Variations ANPP</div>
            </div>
            <div class="kpi-card" style="padding:12px; border-radius:10px; background:var(--bg-surface); border:1px solid var(--border-color); cursor:pointer;" onclick="switchEQMSTab('trainings')">
                <div style="font-size:11px; color:var(--text-muted);">🎓 Conformité SOP</div>
                <div style="font-size:20px; font-weight:800; color:#059669;">${Math.round(ov.training_compliance_rate ?? 100)} %</div>
                <div style="font-size:10.5px; color:var(--text-dim);">${ov.pending_trainings || 0} lecture(s) en attente</div>
            </div>
        </div>
    `;
}

async function switchEQMSTab(tab) {
    currentEQMSTab = tab || 'deviations';
    renderEQMSTree();
    updateEQMSToolbar();

    const container = document.getElementById('table-container');
    if (!container) return;

    const tabsNav = `
        <div style="display:flex; gap:6px; flex-wrap:wrap; margin-bottom:12px;">
            <button class="btn-pill ${currentEQMSTab === 'deviations' ? 'btn-primary' : ''}" onclick="switchEQMSTab('deviations')">⚠️ Déviations</button>
            <button class="btn-pill ${currentEQMSTab === 'capas' ? 'btn-primary' : ''}" onclick="switchEQMSTab('capas')">🛠️ CAPA &amp; VOE</button>
            <button class="btn-pill ${currentEQMSTab === 'change_controls' ? 'btn-primary' : ''}" onclick="switchEQMSTab('change_controls')">🔀 Change Control</button>
            <button class="btn-pill ${currentEQMSTab === 'audits' ? 'btn-primary' : ''}" onclick="switchEQMSTab('audits')">🔎 Audits</button>
            <button class="btn-pill ${currentEQMSTab === 'complaints' ? 'btn-primary' : ''}" onclick="switchEQMSTab('complaints')">📢 Réclamations</button>
            <button class="btn-pill ${currentEQMSTab === 'trainings' ? 'btn-primary' : ''}" onclick="switchEQMSTab('trainings')">🎓 Formations SOP</button>
        </div>
    `;

    container.innerHTML = `<div style="padding:14px; text-align:left;">${renderEQMSHeaderKPIs()}${tabsNav}<div id="eqms-tab-content" style="text-align:left; color:var(--text-main);"><div style="padding:24px; text-align:center; color:var(--text-muted);">Chargement...</div></div></div>`;

    if (currentEQMSTab === 'deviations') await loadEQMSDeviations();
    else if (currentEQMSTab === 'capas') await loadEQMSCAPAs();
    else if (currentEQMSTab === 'change_controls') await loadEQMSChangeControls();
    else if (currentEQMSTab === 'audits') await loadEQMSAudits();
    else if (currentEQMSTab === 'complaints') await loadEQMSComplaints();
    else if (currentEQMSTab === 'trainings') await loadEQMSTrainings();
}

function eqmsSeverityBadge(sev) {
    if (sev === 'critique') return `<span class="badge-status req">🔴 Critique</span>`;
    if (sev === 'majeure' || sev === 'majeur') return `<span class="badge-status warn">🟠 Majeure</span>`;
    return `<span class="badge-status ok">🟢 Mineure / Autre</span>`;
}

// ----------------------------------------------------------------------------
// 1. DÉVIATIONS
// ----------------------------------------------------------------------------
async function loadEQMSDeviations() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/deviations', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement déviations.</p>`; return; }
    const data = await res.json();
    const rawList = data.deviations || [];
    const list = rawList.filter(d => eqmsMatchesFilters([d.deviation_code, d.title, d.batch_number, d.medicine_name, d.medical_device_name, d.category], d.status === 'cloturee', d.severity === 'critique', 0));
    if (rawList.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucune déviation enregistrée. Cliquez sur <strong>➕ Déviation</strong> pour déclarer un écart BPF.</div>`;
        return;
    }
    el.innerHTML = eqmsRenderFilterBar() + `
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">Code</th>
                        <th style="text-align:left; padding:8px 10px;">Intitulé &amp; Lot</th>
                        <th style="text-align:left; padding:8px 10px;">Catégorie</th>
                        <th style="text-align:left; padding:8px 10px;">Criticité</th>
                        <th style="text-align:left; padding:8px 10px;">Statut &amp; GED</th>
                        <th style="text-align:left; padding:8px 10px;">Quarantaine</th>
                        <th style="text-align:left; padding:8px 10px;">Actions BPF</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.length === 0 ? `<tr><td colspan="7" style="padding:18px; text-align:center; color:var(--text-muted);">Aucune déviation ne correspond à vos filtres.</td></tr>` : list.map(d => `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><strong>${eqmsEscapeHtml(d.deviation_code)}</strong></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="font-weight:600;">${eqmsEscapeHtml(d.title)}</div>
                                <div style="font-size:11px; color:var(--text-dim);">${d.medicine_name ? '💊 ' + eqmsEscapeHtml(d.medicine_name) : d.medical_device_name ? '💉 ' + eqmsEscapeHtml(d.medical_device_name) : 'Transverse'} ${d.batch_number ? '· Lot ' + eqmsEscapeHtml(d.batch_number) : ''}</div>
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(d.category)}</td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">${eqmsSeverityBadge(d.severity)}</td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <span class="badge-status ${d.status === 'cloturee' ? 'ok' : 'warn'}">${eqmsEscapeHtml(d.status)}</span>
                                ${d.ged_document_id ? `<div style="font-size:10.5px; margin-top:3px;"><button type="button" class="btn-pill" style="font-size:10px; padding:1px 6px;" onclick="openEQMSReportModal('/api/v1/ged/documents/${d.ged_document_id}/download', '📎 Preuve GED — ${eqmsEscapeHtml(d.ged_document_code || d.deviation_code)}')">📎 ${eqmsEscapeHtml(d.ged_document_code || 'Preuve GED')}</button></div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">${d.quarantine_applied ? '🔒 Oui' : 'Non'}</td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
                                <button class="btn-pill" onclick="openEQMSReportModal('/api/v1/eqms/deviations/${d.id}/report', '🖨️ Fiche Déviation BPF — ${eqmsEscapeHtml(d.deviation_code)}')" title="Aperçu &amp; Impression Fiche Déviation BPF (A4 PDF)">🖨️ PDF</button>
                                ${d.status !== 'cloturee' ? `
                                    <button class="btn-pill" onclick="investigateEQMSDeviation('${d.id}', '${eqmsEscapeHtml(d.deviation_code)}')">🔍 5 Pourquoi / 6M</button>
                                    <button class="btn-pill" onclick="openEQMSGEDPicker('deviation', '${d.id}', '${eqmsEscapeHtml(d.deviation_code)}')">📎 GED</button>
                                    <button class="btn-pill" onclick="openCAPAFromEQMSDeviation('${d.id}', '${eqmsEscapeHtml(d.deviation_code)}')">🛠️ CAPA</button>
                                    <button class="btn-pill" onclick="openCCFromEQMSDeviation('${d.id}', '${eqmsEscapeHtml(d.deviation_code)}')">🔀 CC</button>
                                    <button class="btn-pill btn-primary" onclick="closeEQMSDeviation('${d.id}', '${eqmsEscapeHtml(d.deviation_code)}')">✍️ Clôturer</button>
                                ` : `<span style="font-size:11px; color:#059669;" title="${eqmsEscapeHtml(d.seal_hash)}">✅ Scellée SHA-256</span>`}
                                </div>
                            </td>
                        </tr>
                    `).join('')}
                </tbody>
            </table>
        </div>
    `;
}

// Atelier Structuré 5 Pourquoi & Ishikawa 6M
function investigateEQMSDeviation(id, code) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    titleEl.textContent = `🔍 Atelier Causes Racines (5 Pourquoi / Ishikawa 6M) — ${code || ''}`;
    bodyEl.innerHTML = `
        <div style="margin-bottom:10px;">
            <label>Méthode d'analyse</label>
            <select id="eqms-rc-method" onchange="toggleEQMSRCMethodFields(this.value)" style="width:100%;">
                <option value="5_whys">5 Pourquoi (5 Whys)</option>
                <option value="ishikawa_6m">Diagramme d'Ishikawa (6M)</option>
            </select>
        </div>
        <div id="eqms-rc-5whys" style="display:flex; flex-direction:column; gap:6px;">
            <input id="eqms-w1" type="text" placeholder="Pourquoi 1 (symptôme initial)..." style="width:100%;">
            <input id="eqms-w2" type="text" placeholder="Pourquoi 2..." style="width:100%;">
            <input id="eqms-w3" type="text" placeholder="Pourquoi 3..." style="width:100%;">
            <input id="eqms-w4" type="text" placeholder="Pourquoi 4..." style="width:100%;">
            <input id="eqms-w5" type="text" placeholder="Pourquoi 5 (cause racine fondamentale)..." style="width:100%;">
        </div>
        <div id="eqms-rc-6m" class="mf-grid-2" style="display:none; gap:8px;">
            <div><label>Matière</label><input id="eqms-6m-matiere" type="text" style="width:100%;"></div>
            <div><label>Méthode / SOP</label><input id="eqms-6m-methode" type="text" style="width:100%;"></div>
            <div><label>Matériel / Équipement</label><input id="eqms-6m-materiel" type="text" style="width:100%;"></div>
            <div><label>Milieu / HVAC</label><input id="eqms-6m-milieu" type="text" style="width:100%;"></div>
            <div><label>Main-d'œuvre / Formation</label><input id="eqms-6m-mo" type="text" style="width:100%;"></div>
            <div><label>Mesure / Contrôle</label><input id="eqms-6m-mesure" type="text" style="width:100%;"></div>
        </div>
        <div style="margin-top:10px;">
            <label>Évaluation d'impact Qualité / Lots / Réglementaire *</label>
            <textarea id="eqms-rc-impact" rows="2" style="width:100%;" placeholder="Synthèse d'impact sur les lots, la stabilité et la sécurité patient..."></textarea>
        </div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMSInvestigation('${id}')">Enregistrer Investigation</button>
        </div>
    `;
    openModal('modal-eqms-form');
}

function toggleEQMSRCMethodFields(method) {
    const wEl = document.getElementById('eqms-rc-5whys');
    const mEl = document.getElementById('eqms-rc-6m');
    if (wEl) wEl.style.display = method === '5_whys' ? 'flex' : 'none';
    if (mEl) mEl.style.display = method === 'ishikawa_6m' ? 'grid' : 'none';
}

async function submitEQMSInvestigation(id) {
    const method = document.getElementById('eqms-rc-method')?.value || '5_whys';
    const impact = document.getElementById('eqms-rc-impact')?.value?.trim() || '';
    let rcData = {};
    if (method === 'ishikawa_6m') {
        rcData = {
            Matiere: document.getElementById('eqms-6m-matiere')?.value?.trim() || '',
            Methode: document.getElementById('eqms-6m-methode')?.value?.trim() || '',
            Materiel: document.getElementById('eqms-6m-materiel')?.value?.trim() || '',
            Milieu: document.getElementById('eqms-6m-milieu')?.value?.trim() || '',
            Main_Oeuvre: document.getElementById('eqms-6m-mo')?.value?.trim() || '',
            Mesure: document.getElementById('eqms-6m-mesure')?.value?.trim() || ''
        };
    } else {
        rcData = {
            Pourquoi_1: document.getElementById('eqms-w1')?.value?.trim() || '',
            Pourquoi_2: document.getElementById('eqms-w2')?.value?.trim() || '',
            Pourquoi_3: document.getElementById('eqms-w3')?.value?.trim() || '',
            Pourquoi_4: document.getElementById('eqms-w4')?.value?.trim() || '',
            Pourquoi_5: document.getElementById('eqms-w5')?.value?.trim() || ''
        };
    }
    const res = await fetch(`/api/v1/eqms/deviations/${id}/investigation`, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: 'investigation', root_cause_method: method, root_cause_data: rcData, impact_assessment: impact })
    });
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast('Analyse causes racines enregistrée dans l\'Audit Trail ALCOA+', 'success');
        initEQMSDashboard();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Échec mise à jour', 'error');
    }
}

async function openCAPAFromEQMSDeviation(id, code) {
    const ok = await showConfirmModal('Ouvrir une CAPA depuis la Déviation', `Créer un plan CAPA lié directement à la déviation ${code} ?`);
    if (!ok) return;
    const res = await fetch(`/api/v1/eqms/deviations/${id}/open-capa`, { method: 'POST', credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(`CAPA ${data.capa_code} ouverte depuis ${code}`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Erreur ouverture CAPA', 'error');
    }
}

async function openCCFromEQMSDeviation(id, code) {
    const ok = await showConfirmModal('Initier un Change Control BPF', `Créer un Change Control pré-rempli depuis la déviation ${code} ?`);
    if (!ok) return;
    const res = await fetch(`/api/v1/eqms/deviations/${id}/open-change-control`, { method: 'POST', credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(`Change Control ${data.cc_code} initié depuis ${code}`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Erreur ouverture Change Control', 'error');
    }
}

function closeEQMSDeviation(id, code) {
    openEQMS21CFR11CloseModal('deviation', id, code);
}

// ----------------------------------------------------------------------------
// 2. CAPA & VOE
// ----------------------------------------------------------------------------
async function loadEQMSCAPAs() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/capas', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement CAPA.</p>`; return; }
    const data = await res.json();
    const rawList = data.capas || [];
    const list = rawList.filter(c => eqmsMatchesFilters([c.capa_code, c.title, c.source_type, c.capa_type], c.status === 'cloturee', false, eqmsIsOverdue(c.target_due_date, c.status === 'cloturee')));
    if (rawList.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucune CAPA enregistrée. Cliquez sur <strong>🛠️ CAPA</strong> pour initier un plan d'action.</div>`;
        return;
    }
    el.innerHTML = eqmsRenderFilterBar() + `
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">Code</th>
                        <th style="text-align:left; padding:8px 10px;">Intitulé &amp; Source</th>
                        <th style="text-align:left; padding:8px 10px;">Statut &amp; SLA</th>
                        <th style="text-align:left; padding:8px 10px;">Actions Dépt.</th>
                        <th style="text-align:left; padding:8px 10px;">VOE (Bloquante)</th>
                        <th style="text-align:left; padding:8px 10px;">Actions BPF</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.length === 0 ? `<tr><td colspan="6" style="padding:18px; text-align:center; color:var(--text-muted);">Aucune CAPA ne correspond à vos filtres.</td></tr>` : list.map(c => {
                        const ovDays = eqmsIsOverdue(c.target_due_date, c.status === 'cloturee');
                        return `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><strong>${eqmsEscapeHtml(c.capa_code)}</strong></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="font-weight:600;">${eqmsEscapeHtml(c.title)}</div>
                                <div style="font-size:11px; color:var(--text-dim);">Type : ${eqmsEscapeHtml(c.capa_type)} · Origine : ${eqmsEscapeHtml(c.source_type)}</div>
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">
                                <span class="badge-status ${c.status === 'cloturee' ? 'ok' : 'warn'}">${eqmsEscapeHtml(c.status)}</span>
                                ${ovDays > 0 ? `<div style="margin-top:3px;"><span class="badge-status req">🔴 Retard +${ovDays}j</span></div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                ${(c.actions || []).length} action(s)
                                ${(c.actions || []).map(a => {
                                    const aOv = eqmsIsOverdue(a.due_date, a.status === 'terminee');
                                    return `
                                    <div style="font-size:11px; margin-top:3px; display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
                                        <span>• [${eqmsEscapeHtml(a.department)}] ${eqmsEscapeHtml(a.action_title)} (${a.status === 'terminee' ? '✅ terminée' : eqmsEscapeHtml(a.status)})${aOv > 0 ? ' <strong style="color:#dc2626;">🔴 +' + aOv + 'j</strong>' : ''}</span>
                                        ${a.status !== 'terminee' && c.status !== 'cloturee' ? `<button class="btn-pill" style="font-size:10px; padding:1px 6px;" onclick="completeEQMSCAPAAction('${c.id}', '${a.id}')">✅ Terminer</button>` : ''}
                                    </div>
                                `;
                                }).join('')}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">${c.voe_verified ? `<span class="badge-status ok">✅ VOE Validée</span>` : `<span class="badge-status req">🔒 VOE Requise</span>`}</td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
                                <button class="btn-pill" onclick="openEQMSReportModal('/api/v1/eqms/capas/${c.id}/report', '🖨️ Fiche CAPA + VOE — ${eqmsEscapeHtml(c.capa_code)}')" title="Aperçu &amp; Impression Fiche CAPA + VOE (A4 PDF)">🖨️ PDF</button>
                                ${c.status !== 'cloturee' ? `
                                    <button class="btn-pill" onclick="addEQMSCAPAAction('${c.id}')">➕ Action</button>
                                    <button class="btn-pill" onclick="verifyEQMSCAPAVOE('${c.id}', '${eqmsEscapeHtml(c.capa_code)}')">✅ Valider VOE</button>
                                    <button class="btn-pill btn-primary" onclick="closeEQMSCAPA('${c.id}', '${eqmsEscapeHtml(c.capa_code)}')">✍️ Clôturer</button>
                                ` : `<span style="font-size:11px; color:#059669;" title="${eqmsEscapeHtml(c.seal_hash)}">✅ Scellée SHA-256</span>`}
                                </div>
                            </td>
                        </tr>
                    `;
                    }).join('')}
                </tbody>
            </table>
        </div>
    `;
}

function addEQMSCAPAAction(capaId) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    titleEl.textContent = '➕ Nouvelle Action CAPA';
    bodyEl.innerHTML = `
        <div class="mf-grid-2">
            <div><label>Intitulé de l'action *</label><input id="eqms-act-title" type="text" placeholder="Ex: Requalifier la sonde et former l'équipe" style="width:100%;"></div>
            <div><label>Département responsable</label><select id="eqms-act-dept" style="width:100%;"><option value="AQ">AQ (Assurance Qualité)</option><option value="CQ">CQ (Contrôle Qualité)</option><option value="Production">Production</option><option value="Maintenance">Maintenance</option><option value="Affaires_Reglementaires">Affaires Réglementaires</option></select></div>
            <div><label>Responsable / Assigné</label><input id="eqms-act-assignee" type="text" placeholder="Nom du responsable" style="width:100%;"></div>
            <div><label>Échéance</label><input id="eqms-act-due" type="date" style="width:100%;"></div>
        </div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMSCAPAAction('${capaId}')">Ajouter Action</button>
        </div>
    `;
    openModal('modal-eqms-form');
}

async function submitEQMSCAPAAction(capaId) {
    const title = document.getElementById('eqms-act-title')?.value?.trim();
    if (!title) { showToast('Veuillez saisir l\'intitulé de l\'action', 'warning'); return; }
    const res = await fetch(`/api/v1/eqms/capas/${capaId}/actions`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            action_title: title,
            department: document.getElementById('eqms-act-dept')?.value || 'AQ',
            assignee_name: document.getElementById('eqms-act-assignee')?.value || '',
            due_date: document.getElementById('eqms-act-due')?.value || ''
        })
    });
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast('Action ajoutée au plan CAPA', 'success');
        initEQMSDashboard();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur ajout action CAPA', 'error');
    }
}

async function completeEQMSCAPAAction(capaId, actionId) {
    const note = await showPromptModal('Clôturer Action CAPA', 'Preuve / commentaire de réalisation de l\'action :', '', { placeholder: 'Ex: Certificat d\'étalonnage archivé en GED' });
    if (note === null) return;
    const res = await fetch(`/api/v1/eqms/capas/${capaId}/actions/${actionId}`, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: 'terminee', evidence_note: note })
    });
    if (res.ok) {
        showToast('Action CAPA marquée terminée', 'success');
        initEQMSDashboard();
    } else {
        showToast('Erreur mise à jour action CAPA', 'error');
    }
}

async function verifyEQMSCAPAVOE(capaId, code) {
    const result = await showPromptModal(`Vérification d'Efficacité (VOE) — ${code}`, 'Résultat documenté de la VOE (absence de récurrence constatée sur la période d\'observation) :', '', { placeholder: 'Ex: Zéro récurrence constatée sur 3 lots consécutifs (90 jours)' });
    if (!result) return;
    const res = await fetch(`/api/v1/eqms/capas/${capaId}/verify-voe`, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ voe_result: result, voe_evidence: result, passed: true })
    });
    if (res.ok) {
        showToast(`VOE validée pour ${code}`, 'success');
        initEQMSDashboard();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Échec validation VOE', 'error');
    }
}

function closeEQMSCAPA(capaId, code) {
    openEQMS21CFR11CloseModal('capa', capaId, code);
}

// ----------------------------------------------------------------------------
// 3. CHANGE CONTROL BPF & PASSERELLE 1-CLIC VARIATIONS ANPP
// ----------------------------------------------------------------------------
async function loadEQMSChangeControls() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/change-controls', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement Change Controls.</p>`; return; }
    const data = await res.json();
    const list = data.change_controls || [];
    if (list.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucun Change Control enregistré. Cliquez sur <strong>🔀 Change Control</strong> pour initier une maîtrise de changement BPF.</div>`;
        return;
    }
    el.innerHTML = `
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">Code</th>
                        <th style="text-align:left; padding:8px 10px;">Changement &amp; Produit</th>
                        <th style="text-align:left; padding:8px 10px;">Risque ICH Q9</th>
                        <th style="text-align:left; padding:8px 10px;">Impact Réglem.</th>
                        <th style="text-align:left; padding:8px 10px;">Statut</th>
                        <th style="text-align:left; padding:8px 10px;">Passerelle Variations &amp; Clôture</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.map(cc => {
                        const revObj = (cc.reviews && typeof cc.reviews === 'object') ? cc.reviews : {};
                        const revBadges = Object.keys(revObj).map(dept => {
                            const dec = revObj[dept]?.decision || 'approuve';
                            const ic = dec === 'rejete' ? '❌' : dec === 'reserve' ? '⚠️' : '✅';
                            return `<span style="font-size:10px; padding:1px 5px; border-radius:4px; background:var(--bg-surface); border:1px solid var(--border-color);">${eqmsEscapeHtml(dept)} ${ic}</span>`;
                        }).join(' ');
                        const targetProd = cc.target_medicine_name
                            ? '· 💊 ' + eqmsEscapeHtml(cc.target_medicine_name)
                            : cc.target_dm_name
                                ? '· 💉 ' + eqmsEscapeHtml(cc.target_dm_name)
                                : '';
                        return `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><strong>${eqmsEscapeHtml(cc.cc_code)}</strong></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="font-weight:600;">${eqmsEscapeHtml(cc.title)}</div>
                                <div style="font-size:11px; color:var(--text-dim);">Domaine : ${eqmsEscapeHtml(cc.change_domain)} ${targetProd}</div>
                                ${revBadges ? `<div style="margin-top:4px; display:flex; gap:4px; flex-wrap:wrap;">${revBadges}</div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><span class="badge-status ${cc.ich_q9_risk_score === 'eleve' ? 'req' : cc.ich_q9_risk_score === 'modere' ? 'warn' : 'ok'}">${eqmsEscapeHtml(cc.ich_q9_risk_score)}</span></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                ${cc.regulatory_impact
                                    ? `<span class="badge-status warn">⚖️ ${eqmsEscapeHtml(cc.variation_classification || 'Variation ANPP')}</span>`
                                    : `<span class="badge-status ok">Interne seul</span>`}
                                ${cc.linked_variation_id ? `<div style="margin-top:4px;"><button class="btn-pill" style="font-size:10px; padding:2px 6px; color:#059669;" onclick="switchDomainModule('variations')">🔗 Ouvrir Variation ANPP</button></div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><span class="badge-status ${cc.status === 'cloture' ? 'ok' : 'warn'}">${eqmsEscapeHtml(cc.status)}</span></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
                                <button class="btn-pill" onclick="openEQMSReportModal('/api/v1/eqms/change-controls/${cc.id}/report', '🖨️ Fiche EI-CHG-01 — ${eqmsEscapeHtml(cc.cc_code)}')" title="Aperçu &amp; Impression Fiche EI-CHG-01 (A4 PDF)">🖨️ EI-CHG-01</button>
                                ${cc.status !== 'cloture' ? `
                                    <button class="btn-pill" onclick="reviewEQMSCC('${cc.id}', '${eqmsEscapeHtml(cc.cc_code)}')">📋 Avis Pôle</button>
                                    ${cc.regulatory_impact && !cc.linked_variation_id ? `<button class="btn-pill" style="background:#7c3aed; color:#fff; border:none;" onclick="spawnVariationFromCC('${cc.id}', '${eqmsEscapeHtml(cc.cc_code)}')">🔄 Générer Variation ANPP</button>` : ''}
                                    ${cc.block_closure_until_anpp && !cc.anpp_approved ? `<button class="btn-pill" onclick="recordCCANPPApproval('${cc.id}', '${eqmsEscapeHtml(cc.cc_code)}')">🏛️ Approbation ANPP</button>` : ''}
                                    <button class="btn-pill btn-primary" onclick="closeEQMSCC('${cc.id}', '${eqmsEscapeHtml(cc.cc_code)}')">✍️ Clôturer</button>
                                ` : `<span style="font-size:11px; color:#059669;" title="${eqmsEscapeHtml(cc.seal_hash)}">✅ Scellé SHA-256</span>`}
                                </div>
                            </td>
                        </tr>
                    `;
                    }).join('')}
                </tbody>
            </table>
        </div>
    `;
}

function reviewEQMSCC(id, code) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    titleEl.textContent = `📋 Revue Multi-Pôles — ${code}`;
    bodyEl.innerHTML = `
        <div class="mf-grid-2">
            <div><label>Pôle évaluateur</label><select id="eqms-rev-dept" style="width:100%;"><option value="AQ">AQ (Assurance Qualité)</option><option value="CQ">CQ (Contrôle Qualité)</option><option value="Production">Production</option><option value="AR">AR (Affaires Réglementaires)</option></select></div>
            <div><label>Décision du pôle</label><select id="eqms-rev-dec" style="width:100%;"><option value="approuve">✅ Favorable / Approuvé</option><option value="reserve">⚠️ Favorable avec réserve</option><option value="rejete">❌ Rejeté</option></select></div>
        </div>
        <div style="margin-top:10px;"><label>Commentaire technique *</label><textarea id="eqms-rev-comment" rows="3" style="width:100%;" placeholder="Ex: Favorable sous réserve de qualification QI/QO et variation Mmod..."></textarea></div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMSCCReview('${id}', '${eqmsEscapeHtml(code)}')">Enregistrer Avis</button>
        </div>
    `;
    openModal('modal-eqms-form');
}

async function submitEQMSCCReview(id, code) {
    const comment = document.getElementById('eqms-rev-comment')?.value?.trim();
    if (!comment) { showToast('Veuillez saisir un commentaire technique', 'warning'); return; }
    const res = await fetch(`/api/v1/eqms/change-controls/${id}/review`, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            department: document.getElementById('eqms-rev-dept')?.value || 'AQ',
            decision: document.getElementById('eqms-rev-dec')?.value || 'approuve',
            comment
        })
    });
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast(`Avis enregistré sur ${code}`, 'success');
        initEQMSDashboard();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Échec enregistrement avis', 'error');
    }
}

async function spawnVariationFromCC(id, code) {
    const ok = await showConfirmModal('Passerelle Sanad Variations (LD-DEPP07/V01)', `Générer automatiquement un dossier de Variation ANPP (avec les 12 pièces obligatoires LD-DEPP07) directement depuis le Change Control ${code} ?`);
    if (!ok) return;
    const res = await fetch(`/api/v1/eqms/change-controls/${id}/spawn-variation`, { method: 'POST', credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(data.message || 'Variation ANPP générée avec succès', 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Impossible de générer la variation', 'error');
    }
}

async function recordCCANPPApproval(id, code) {
    const ref = await showPromptModal(`Approbation ANPP — ${code}`, 'Référence de la décision / avenant ANPP autorisant la mise en œuvre :', '', { placeholder: 'Ex: AVENANT-ANPP-2026-0412' });
    if (!ref) return;
    const res = await fetch(`/api/v1/eqms/change-controls/${id}/anpp-approval`, {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ anpp_approved: true, anpp_approval_ref: ref })
    });
    if (res.ok) {
        showToast(`Approbation ANPP (${ref}) enregistrée`, 'success');
        initEQMSDashboard();
    } else {
        showToast('Erreur enregistrement approbation ANPP', 'error');
    }
}

function closeEQMSCC(id, code) {
    openEQMS21CFR11CloseModal('cc', id, code);
}

// ----------------------------------------------------------------------------
// 4. AUDITS INTERNES & FOURNISSEURS
// ----------------------------------------------------------------------------
async function loadEQMSAudits() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/audits', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement audits.</p>`; return; }
    const data = await res.json();
    const list = data.audits || [];
    if (list.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucun audit planifié. Cliquez sur <strong>🔎 Audit</strong> pour programmer un audit interne BPF ou fournisseur.</div>`;
        return;
    }
    el.innerHTML = `
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">Code</th>
                        <th style="text-align:left; padding:8px 10px;">Audit &amp; Type</th>
                        <th style="text-align:left; padding:8px 10px;">Auditeur Lead</th>
                        <th style="text-align:left; padding:8px 10px;">Constats (Findings)</th>
                        <th style="text-align:left; padding:8px 10px;">Actions</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.map(a => `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><strong>${eqmsEscapeHtml(a.audit_code)}</strong></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="font-weight:600;">${eqmsEscapeHtml(a.title)}</div>
                                <div style="font-size:11px; color:var(--text-dim);">${eqmsEscapeHtml(a.audit_type)} · Statut : ${eqmsEscapeHtml(a.status)}</div>
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(a.lead_auditor || '—')}</td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                ${(a.findings || []).length === 0 ? '<span style="color:var(--text-dim); font-size:11px;">Aucun constat</span>' : (a.findings || []).map(f => `
                                    <div style="font-size:11px; margin-bottom:4px; display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
                                        <span>${eqmsSeverityBadge(f.severity)} <strong>${eqmsEscapeHtml(f.finding_code)}</strong> : ${eqmsEscapeHtml(f.description)}</span>
                                        ${!f.linked_capa_id ? `<button class="btn-pill" style="font-size:10px; padding:2px 6px;" onclick="openCAPAFromAuditFinding('${a.id}', '${f.id}')">⚡ Ouvrir CAPA</button>` : `<span style="color:#059669;">🔗 CAPA liée</span>`}
                                    </div>
                                `).join('')}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
                                <button class="btn-pill" data-report-url="/api/v1/eqms/audits/${eqmsEscapeHtml(a.id)}/report" data-report-title="🖨️ Rapport d'Audit BPF — ${eqmsEscapeHtml(a.audit_code)}" onclick="openEQMSReportModal(this.dataset.reportUrl, this.dataset.reportTitle)" title="Aperçu &amp; Impression Rapport d'Audit BPF (A4 PDF)">🖨️ PDF</button>
                                ${a.ged_report_doc_id ? `<button type="button" class="btn-pill" data-report-url="/api/v1/ged/documents/${eqmsEscapeHtml(a.ged_report_doc_id)}/download" data-report-title="📎 Rapport GED — ${eqmsEscapeHtml(a.ged_report_doc_code || a.audit_code)}" onclick="openEQMSReportModal(this.dataset.reportUrl, this.dataset.reportTitle)">📎 ${eqmsEscapeHtml(a.ged_report_doc_code || 'GED')}</button>` : `<button class="btn-pill" data-audit-id="${eqmsEscapeHtml(a.id)}" data-audit-code="${eqmsEscapeHtml(a.audit_code)}" onclick="openEQMSGEDPicker('audit', this.dataset.auditId, this.dataset.auditCode)">📎 GED</button>`}
                                ${a.status !== 'cloture' ? `
                                    <button class="btn-pill" data-audit-id="${eqmsEscapeHtml(a.id)}" data-audit-code="${eqmsEscapeHtml(a.audit_code)}" onclick="addEQMSAuditFinding(this.dataset.auditId, this.dataset.auditCode)">➕ Constat</button>
                                    <button class="btn-pill btn-primary" data-audit-id="${eqmsEscapeHtml(a.id)}" data-audit-code="${eqmsEscapeHtml(a.audit_code)}" onclick="closeEQMSAudit(this.dataset.auditId, this.dataset.auditCode)">✍️ Clôturer</button>
                                ` : `<span class="badge-status ${a.overall_conclusion === 'non_conforme' ? 'req' : a.overall_conclusion === 'conforme_avec_reserves' ? 'warn' : 'ok'}">✅ ${eqmsEscapeHtml(a.overall_conclusion || 'conforme')}</span>`}
                                </div>
                            </td>
                        </tr>
                    `).join('')}
                </tbody>
            </table>
        </div>
    `;
}

async function addEQMSAuditFinding(auditId, code) {
    const desc = await showPromptModal(`Nouveau Constat d'Audit — ${code}`, 'Décrivez l\'écart BPF / ISO 13485 observé :', '', { placeholder: 'Ex: Étalonnage balance salle pesée dépassé de 12 jours (BPF Chap. 3)' });
    if (!desc) return;
    const res = await fetch(`/api/v1/eqms/audits/${auditId}/findings`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ severity: 'majeure', reference_clause: 'Décret 22-247 BPF', description: desc })
    });
    if (res.ok) {
        showToast('Constat d\'audit enregistré', 'success');
        initEQMSDashboard();
    } else {
        showToast('Erreur ajout constat', 'error');
    }
}

async function openCAPAFromAuditFinding(auditId, findingId) {
    const res = await fetch(`/api/v1/eqms/audits/${auditId}/findings/${findingId}/open-capa`, { method: 'POST', credentials: 'include' });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(`CAPA ${data.capa_code} ouverte depuis le constat d'audit`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Échec ouverture CAPA', 'error');
    }
}

function closeEQMSAudit(auditId, code) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;
    titleEl.textContent = `✍️ Clôture Audit BPF — ${code}`;
    bodyEl.innerHTML = `
        <div>
            <label>Conclusion globale de l'audit</label>
            <select id="eqms-aud-concl" style="width:100%;">
                <option value="conforme">✅ Conforme</option>
                <option value="conforme_avec_reserves">⚠️ Conforme avec réserves (CAPA requises)</option>
                <option value="non_conforme">🔴 Non conforme</option>
            </select>
        </div>
        <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
            <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
            <button class="btn-pill btn-primary" onclick="submitEQMSAuditClose('${auditId}', '${eqmsEscapeHtml(code)}')">Clôturer Audit</button>
        </div>
    `;
    openModal('modal-eqms-form');
}

async function submitEQMSAuditClose(auditId, code) {
    const res = await fetch(`/api/v1/eqms/audits/${auditId}/close`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ overall_conclusion: document.getElementById('eqms-aud-concl')?.value || 'conforme' })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast(`Audit ${code} clôturé (${data.overall_conclusion})`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Erreur clôture audit', 'error');
    }
}

// ----------------------------------------------------------------------------
// 5. RÉCLAMATIONS QUALITÉ & SYNTHÈSE / TENDANCES PAR PRODUIT / DM (ISO 13485 8.4)
// ----------------------------------------------------------------------------
function buildEQMSComplaintProductSummaries(list) {
    const groups = new Map();
    for (const c of (list || [])) {
        let key = 'unlinked';
        let kind = 'unlinked';
        let label = 'Non rattaché (Transverse)';
        if (c.medicine_id && c.medicine_name) {
            key = 'med:' + c.medicine_id;
            kind = 'med';
            label = c.medicine_name;
        } else if (c.medical_device_id && c.medical_device_name) {
            key = 'dm:' + c.medical_device_id;
            kind = 'dm';
            label = c.medical_device_name;
        } else if (c.medicine_name) {
            key = 'med:' + c.medicine_name;
            kind = 'med';
            label = c.medicine_name;
        } else if (c.medical_device_name) {
            key = 'dm:' + c.medical_device_name;
            kind = 'dm';
            label = c.medical_device_name;
        }
        if (!groups.has(key)) {
            groups.set(key, {
                key,
                kind,
                label,
                total: 0,
                open: 0,
                critical: 0,
                major: 0,
                minor: 0,
                escalated: 0,
                closed: 0,
                batches: new Set(),
                items: []
            });
        }
        const g = groups.get(key);
        g.total++;
        if (c.status === 'cloturee') g.closed++;
        else g.open++;
        if (c.status === 'escaladee') g.escalated++;
        if (c.severity === 'critique') g.critical++;
        else if (c.severity === 'majeure') g.major++;
        else g.minor++;
        if (c.batch_number && c.batch_number.trim()) g.batches.add(c.batch_number.trim());
        g.items.push(c);
    }
    return Array.from(groups.values()).sort((a, b) => (b.total - a.total) || (b.critical - a.critical) || a.label.localeCompare(b.label));
}

function selectEQMSComplaintProductSummary(key) {
    eqmsComplaintProductFilter = (eqmsComplaintProductFilter === key) ? '' : key;
    renderEQMSComplaintsView();
    const summaries = buildEQMSComplaintProductSummaries(eqmsComplaintsCache);
    const chosen = summaries.find(s => s.key === eqmsComplaintProductFilter);
    if (chosen) {
        renderEQMSComplaintProductPreview(chosen);
    } else {
        renderEQMSPreviewSummary();
    }
}

function renderEQMSComplaintProductPreview(summary) {
    const preview = document.getElementById('preview-body');
    if (!preview || !summary) return;
    const icon = summary.kind === 'med' ? '💊' : summary.kind === 'dm' ? '💉' : '📦';
    const batchesArr = Array.from(summary.batches);
    preview.innerHTML = `
        <div style="padding:14px; text-align:left;">
            <div style="display:flex; justify-content:space-between; align-items:flex-start; gap:8px; margin-bottom:10px;">
                <div>
                    <div style="font-size:11px; color:var(--text-muted); text-transform:uppercase;">Synthèse Réclamations · Tendance BPF</div>
                    <h4 style="margin:2px 0 0 0; color:var(--text-main);">${icon} ${eqmsEscapeHtml(summary.label)}</h4>
                </div>
                ${summary.total >= 2 ? `<span class="badge-status ${summary.critical > 0 ? 'req' : 'warn'}">⚠️ Récurrence (${summary.total})</span>` : `<span class="badge-status ok">1 cas</span>`}
            </div>
            <div class="mf-grid-2" style="gap:8px; margin-bottom:12px;">
                <div style="padding:8px 10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <div style="font-size:10.5px; color:var(--text-muted);">Total / Ouvertes</div>
                    <div style="font-size:16px; font-weight:800;">${summary.total} <span style="font-size:11px; font-weight:500; color:var(--text-dim);">(${summary.open} ouverte${summary.open > 1 ? 's' : ''})</span></div>
                </div>
                <div style="padding:8px 10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                    <div style="font-size:10.5px; color:var(--text-muted);">Critiques / Escaladées</div>
                    <div style="font-size:16px; font-weight:800; color:${summary.critical > 0 ? '#dc2626' : 'var(--text-main)'};">${summary.critical} <span style="font-size:11px; font-weight:500; color:var(--text-dim);">/ ${summary.escalated} escaladée(s)</span></div>
                </div>
            </div>
            <div style="font-size:12px; margin-bottom:10px; padding:8px 10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color);">
                <strong>Répartition :</strong> 🔴 ${summary.critical} critique(s) · 🟠 ${summary.major} majeure(s) · 🟢 ${summary.minor} mineure(s)<br>
                <strong>Lots impactés (${batchesArr.length}) :</strong> ${batchesArr.length > 0 ? batchesArr.map(b => `<code>${eqmsEscapeHtml(b)}</code>`).join(', ') : 'Aucun lot précisé'}
            </div>
            <div style="font-size:11.5px; font-weight:700; color:var(--text-main); margin-bottom:6px;">Chronologie des réclamations (${summary.items.length}) :</div>
            <div style="display:flex; flex-direction:column; gap:6px; max-height:260px; overflow-y:auto;">
                ${summary.items.map(c => `
                    <div style="padding:8px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color); font-size:11.5px;">
                        <div style="display:flex; justify-content:space-between; gap:6px; flex-wrap:wrap;">
                            <strong>${eqmsEscapeHtml(c.complaint_code)}</strong>
                            <span>${eqmsSeverityBadge(c.severity)}</span>
                        </div>
                        <div style="color:var(--text-dim); margin:2px 0;">${eqmsEscapeHtml(c.source_channel)}${c.batch_number ? ' · Lot ' + eqmsEscapeHtml(c.batch_number) : ''} · ${eqmsEscapeHtml(c.status)}</div>
                        <div style="color:var(--text-main);">${eqmsEscapeHtml(c.description)}</div>
                    </div>
                `).join('')}
            </div>
            <div style="margin-top:12px; display:flex; gap:6px; flex-wrap:wrap;">
                <button class="btn-pill" data-summary-key="${eqmsEscapeHtml(summary.key)}" onclick="selectEQMSComplaintProductSummary(this.dataset.summaryKey)">✕ Afficher tous les produits</button>
                <button class="btn-pill btn-primary" onclick="openEQMSCreateModal('capa')">🛠️ Ouvrir CAPA Tendance</button>
            </div>
        </div>
    `;
}

async function loadEQMSComplaints() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/complaints', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement réclamations.</p>`; return; }
    const data = await res.json();
    eqmsComplaintsCache = data.complaints || [];
    renderEQMSComplaintsView();
}

function renderEQMSComplaintsView() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const allList = eqmsComplaintsCache || [];
    if (allList.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucune réclamation qualité enregistrée.</div>`;
        return;
    }

    const summaries = buildEQMSComplaintProductSummaries(allList);
    const activeSummary = summaries.find(s => s.key === eqmsComplaintProductFilter);
    const list = activeSummary ? activeSummary.items : allList;

    const summaryCardsHtml = `
        <div style="margin-bottom:14px; padding:12px; border-radius:10px; background:var(--bg-surface); border:1px solid var(--border-color);">
            <div style="display:flex; justify-content:space-between; align-items:center; gap:8px; flex-wrap:wrap; margin-bottom:10px;">
                <strong style="font-size:12.5px; color:var(--text-main);">📊 Synthèse &amp; Tendances par Produit / DM (${summaries.length})</strong>
                ${activeSummary ? `<button class="btn-pill" data-summary-key="${eqmsEscapeHtml(activeSummary.key)}" onclick="selectEQMSComplaintProductSummary(this.dataset.summaryKey)">✕ Filtre : ${eqmsEscapeHtml(activeSummary.label)} (Tout afficher)</button>` : `<span style="font-size:11px; color:var(--text-dim);">Cliquez sur un produit/DM pour filtrer et voir son résumé détaillé</span>`}
            </div>
            <div class="mf-kpi-grid" style="gap:8px;">
                ${summaries.map(s => {
                    const icon = s.kind === 'med' ? '💊' : s.kind === 'dm' ? '💉' : '📦';
                    const isSelected = eqmsComplaintProductFilter === s.key;
                    const borderStyle = isSelected
                        ? '2px solid var(--accent-blue)'
                        : (s.total >= 2 ? '1px solid #f59e0b' : '1px solid var(--border-color)');
                    return `
                        <div data-summary-key="${eqmsEscapeHtml(s.key)}" onclick="selectEQMSComplaintProductSummary(this.dataset.summaryKey)" style="padding:10px; border-radius:8px; background:var(--bg-main); border:${borderStyle}; cursor:pointer;">
                            <div style="display:flex; justify-content:space-between; align-items:flex-start; gap:6px; margin-bottom:4px;">
                                <div style="font-weight:700; font-size:12px; color:var(--text-main);">${icon} ${eqmsEscapeHtml(s.label)}</div>
                                <span class="badge-status ${s.critical > 0 ? 'req' : s.total >= 2 ? 'warn' : 'ok'}" style="white-space:nowrap;">${s.total >= 2 ? '⚠️ ' : ''}${s.total} récl.</span>
                            </div>
                            <div style="font-size:11px; color:var(--text-dim); line-height:1.4;">
                                Ouvertes : <strong>${s.open}</strong> · Critiques : <strong style="color:${s.critical > 0 ? '#dc2626' : 'inherit'};">${s.critical}</strong> · Escaladées : <strong>${s.escalated}</strong><br>
                                Lots : <strong>${s.batches.size}</strong>
                            </div>
                        </div>
                    `;
                }).join('')}
            </div>
        </div>
    `;

    el.innerHTML = summaryCardsHtml + `
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">Code</th>
                        <th style="text-align:left; padding:8px 10px;">Produit / DM &amp; Lot</th>
                        <th style="text-align:left; padding:8px 10px;">Origine</th>
                        <th style="text-align:left; padding:8px 10px;">Description</th>
                        <th style="text-align:left; padding:8px 10px;">Criticité</th>
                        <th style="text-align:left; padding:8px 10px;">Statut / Escalade</th>
                        <th style="text-align:left; padding:8px 10px;">Actions</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.map(c => {
                        const prodParts = [];
                        if (c.medicine_name) prodParts.push('💊 ' + eqmsEscapeHtml(c.medicine_name));
                        if (c.medical_device_name) prodParts.push('💉 ' + eqmsEscapeHtml(c.medical_device_name));
                        const prodLabel = prodParts.length > 0 ? prodParts.join('<br>') : '<span style="color:var(--text-dim);">Non rattaché</span>';
                        const escShortcut = c.escalation_type === 'deviation'
                            ? `<button class="btn-pill" onclick="switchEQMSTab('deviations')">↗️ Voir Déviation</button>`
                            : c.escalation_type === 'capa'
                                ? `<button class="btn-pill" onclick="switchEQMSTab('capas')">↗️ Voir CAPA</button>`
                                : c.escalation_type === 'pharmacovigilance'
                                    ? `<button class="btn-pill" onclick="switchDomainModule('pv')">↗️ Voir PV</button>`
                                    : c.escalation_type === 'materiovigilance'
                                        ? `<button class="btn-pill" onclick="switchDomainModule('dm')">↗️ Voir DM / MV</button>`
                                        : '';
                        return `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><strong>${eqmsEscapeHtml(c.complaint_code)}</strong></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="font-weight:600;">${prodLabel}</div>
                                ${c.batch_number ? `<div style="font-size:11px; color:var(--text-dim);">Lot ${eqmsEscapeHtml(c.batch_number)}</div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(c.source_channel)}<div style="font-size:11px; color:var(--text-dim);">${eqmsEscapeHtml(c.reporter_name || '—')}</div></td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(c.description)}</td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">${eqmsSeverityBadge(c.severity)}</td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;"><span class="badge-status ${c.status === 'cloturee' ? 'ok' : c.status === 'escaladee' ? 'warn' : 'ok'}">${eqmsEscapeHtml(c.status)} ${c.escalation_type !== 'aucune' ? '→ ' + eqmsEscapeHtml(c.escalation_type) : ''}</span></td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
                                ${c.status === 'cloturee' ? `
                                    <span style="font-size:11px; color:#059669;">✅ Clôturée</span>
                                ` : c.status === 'escaladee' ? `
                                    ${escShortcut}
                                    <button class="btn-pill btn-primary" data-complaint-id="${eqmsEscapeHtml(c.id)}" data-complaint-code="${eqmsEscapeHtml(c.complaint_code)}" onclick="closeEQMSComplaint(this.dataset.complaintId, this.dataset.complaintCode)">✍️ Clôturer</button>
                                ` : `
                                    <button class="btn-pill" onclick="escalateEQMSComplaint('${c.id}', 'deviation')">⚠️ Déviation</button>
                                    <button class="btn-pill" onclick="escalateEQMSComplaint('${c.id}', 'capa')">🛠️ CAPA</button>
                                    <button class="btn-pill" onclick="escalateEQMSComplaint('${c.id}', 'pharmacovigilance')">🩺 Vigilance PV</button>
                                    ${c.medical_device_id ? `<button class="btn-pill" onclick="escalateEQMSComplaint('${c.id}', 'materiovigilance')">💉 Matériovigilance</button>` : ''}
                                    <button class="btn-pill btn-primary" data-complaint-id="${eqmsEscapeHtml(c.id)}" data-complaint-code="${eqmsEscapeHtml(c.complaint_code)}" onclick="closeEQMSComplaint(this.dataset.complaintId, this.dataset.complaintCode)">✍️ Clôturer</button>
                                `}
                                </div>
                            </td>
                        </tr>
                    `;
                    }).join('')}
                </tbody>
            </table>
        </div>
    `;
}

async function escalateEQMSComplaint(id, type) {
    const res = await fetch(`/api/v1/eqms/complaints/${id}/escalate`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ escalation_type: type })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(`Réclamation escaladée vers ${type}`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Échec escalade', 'error');
    }
}

async function closeEQMSComplaint(id, code) {
    const summary = await showPromptModal(`Clôture Réclamation — ${code}`, 'Saisissez la conclusion d\'investigation / réponse qualité avant clôture :', '', { placeholder: 'Ex: Échantillon de rétention conforme, déviation traitée et réponse transmise au déclarant.' });
    if (summary === null) return;
    const res = await fetch(`/api/v1/eqms/complaints/${id}/close`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ investigation_summary: summary })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast(`Réclamation ${code} clôturée`, 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Échec clôture réclamation', 'error');
    }
}

// ----------------------------------------------------------------------------
// 6. HABILITATIONS & FORMATIONS SOP
// ----------------------------------------------------------------------------
async function loadEQMSTrainings() {
    const el = document.getElementById('eqms-tab-content');
    if (!el) return;
    const res = await fetch('/api/v1/eqms/trainings', { credentials: 'include' });
    if (!res.ok) { el.innerHTML = `<p style="color:#dc2626;">Erreur chargement formations SOP.</p>`; return; }
    const data = await res.json();
    const list = data.trainings || [];
    const curUserID = (window.currentUser && (window.currentUser.id || window.currentUser.user_id)) || '';
    if (list.length === 0) {
        el.innerHTML = `<div style="padding:24px; text-align:center; color:var(--text-muted);">Aucune tâche de formation SOP active. Les tâches sont créées automatiquement lorsqu'une SOP (<code>02_</code>) est signée en vigueur en GED, ou manuellement via <strong>🎓 Diffuser SOP</strong>.</div>`;
        return;
    }
    el.innerHTML = eqmsRenderFilterBar() + `
        <div style="display:flex; justify-content:flex-end; margin-bottom:8px;">
            <button class="btn-pill" onclick="openEQMSReportModal('/api/v1/eqms/trainings/matrix-report', '🖨️ Matrice d\\'Habilitation &amp; Formations SOP (BPF)')">🖨️ Imprimer Matrice Habilitations SOP (PDF)</button>
        </div>
        <div class="table-scroll-x">
            <table class="explorer-table" style="width:100%; border-collapse:collapse; text-align:left;">
                <thead>
                    <tr>
                        <th style="text-align:left; padding:8px 10px;">SOP &amp; Version</th>
                        <th style="text-align:left; padding:8px 10px;">Collaborateur</th>
                        <th style="text-align:left; padding:8px 10px;">Département</th>
                        <th style="text-align:left; padding:8px 10px;">Statut &amp; SLA</th>
                        <th style="text-align:left; padding:8px 10px;">Attestation 21 CFR Part 11</th>
                    </tr>
                </thead>
                <tbody>
                    ${list.filter(t => eqmsMatchesFilters([t.document_code, t.document_title, t.user_name, t.department], t.status === 'lu_atteste', false, eqmsIsOverdue(t.due_date, t.status === 'lu_atteste'))).map(t => {
                        const ovDays = eqmsIsOverdue(t.due_date, t.status === 'lu_atteste');
                        return `
                        <tr>
                            <td style="padding:8px 10px; vertical-align:middle;"><strong>${eqmsEscapeHtml(t.document_code || 'SOP')}</strong> — ${eqmsEscapeHtml(t.document_title)} <span style="font-size:11px; color:var(--text-dim);">(${eqmsEscapeHtml(t.document_version)})</span></td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(t.user_name)}</td>
                            <td style="padding:8px 10px; vertical-align:middle;">${eqmsEscapeHtml(t.department)}</td>
                            <td style="padding:8px 10px; vertical-align:middle; white-space:nowrap;">
                                <span class="badge-status ${t.status === 'lu_atteste' ? 'ok' : 'warn'}">${t.status === 'lu_atteste' ? '✅ Lu & Attesté' : '📖 À lire'}</span>
                                ${ovDays > 0 ? `<div style="margin-top:3px;"><span class="badge-status req">🔴 Retard +${ovDays}j</span></div>` : ''}
                            </td>
                            <td style="padding:8px 10px; vertical-align:middle;">
                                ${t.status !== 'lu_atteste' && (!curUserID || curUserID === t.user_id)
                                    ? `<button class="btn-pill btn-primary" data-training-id="${eqmsEscapeHtml(t.id)}" data-doc-title="${eqmsEscapeHtml(t.document_title)}" onclick="attestEQMSTraining(this.dataset.trainingId, this.dataset.docTitle)">✍️ Attester lecture SOP</button>`
                                    : (t.attestation_hash ? `<span style="font-size:11px; color:#059669;" title="${eqmsEscapeHtml(t.attestation_hash)}">✅ SHA-256 scellé</span>` : '—')}
                            </td>
                        </tr>
                    `;
                    }).join('')}
                </tbody>
            </table>
        </div>
    `;
}

async function attestEQMSTraining(id, title) {
    const ok = await showConfirmModal('Attestation de Lecture SOP (21 CFR Part 11)', `J'atteste avoir pris connaissance de la procédure « ${title} » et m'engage à l'appliquer conformément aux BPF algériennes.`);
    if (!ok) return;
    const res = await fetch(`/api/v1/eqms/trainings/${id}/attest`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ quiz_score: 100 })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        showToast('Attestation de formation SOP scellée SHA-256', 'success');
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Attestation refusée', 'error');
    }
}

// ----------------------------------------------------------------------------
// MODALE UNIFIÉE DE CRÉATION (Déplaçable & Redimensionnable, Mobile-First)
// ----------------------------------------------------------------------------
function openEQMSCreateModal(kind) {
    const modal = document.getElementById('modal-eqms-form');
    const titleEl = document.getElementById('eqms-form-title');
    const bodyEl = document.getElementById('eqms-form-body');
    if (!modal || !titleEl || !bodyEl) return;

    const medOptions = `<option value="">— Aucun / Transverse —</option>` + eqmsMedicinesCache.map(m => `<option value="${m.id}">${eqmsEscapeHtml(m.brand_name_fr || m.commercial_name || m.name_fr || m.dci_fr)}</option>`).join('');
    const dmOptions = `<option value="">— Aucun DM —</option>` + eqmsDevicesCache.map(d => `<option value="${d.id}">${eqmsEscapeHtml(d.commercial_name_fr || d.name_fr || d.manufacturer_reference)}</option>`).join('');

    if (kind === 'deviation') {
        titleEl.textContent = '⚠️ Nouvelle Déviation / Non-Conformité BPF';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Intitulé *</label><input id="eqms-f-title" type="text" placeholder="Ex: Excursion +11°C Chambre Froide #2" style="width:100%;"></div>
                <div><label>Catégorie</label><select id="eqms-f-cat" style="width:100%;"><option value="production">Production</option><option value="controle_qualite">Contrôle Qualité</option><option value="chaine_froid">Chaîne du Froid</option><option value="distribution_bpdg">Distribution BPDG</option><option value="utilites_cvc">Utilités / CVC / Eau PPI</option></select></div>
                <div><label>Criticité</label><select id="eqms-f-sev" style="width:100%;"><option value="mineure">Mineure</option><option value="majeure" selected>Majeure</option><option value="critique">Critique</option></select></div>
                <div><label>Médicament concerné</label><select id="eqms-f-med" style="width:100%;">${medOptions}</select></div>
                <div><label>Dispositif Médical (DM)</label><select id="eqms-f-dm" style="width:100%;">${dmOptions}</select></div>
                <div><label>N° de Lot</label><input id="eqms-f-batch" type="text" placeholder="Ex: LOT-2026-084" style="width:100%;"></div>
                <div style="display:flex; align-items:center; gap:8px; padding-top:18px;"><input id="eqms-f-quar" type="checkbox"><label for="eqms-f-quar">Mise en quarantaine appliquée</label></div>
            </div>
            <div style="margin-top:10px;"><label>Description &amp; Action de confinement immédiat</label><textarea id="eqms-f-desc" rows="3" style="width:100%;" placeholder="Décrivez l'écart constaté et le confinement immédiat..."></textarea></div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('deviation')">Enregistrer Déviation</button>
            </div>
        `;
    } else if (kind === 'capa') {
        titleEl.textContent = '🛠️ Nouveau Plan CAPA (avec VOE)';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Intitulé CAPA *</label><input id="eqms-f-title" type="text" placeholder="Ex: Sécurisation alarme SMS chaîne du froid" style="width:100%;"></div>
                <div><label>Type</label><select id="eqms-f-type" style="width:100%;"><option value="corrective">Corrective</option><option value="preventive">Préventive</option><option value="mixte">Mixte</option></select></div>
                <div><label>Origine</label><select id="eqms-f-src" style="width:100%;"><option value="deviation">Déviation</option><option value="audit_finding">Constat d'Audit</option><option value="complaint">Réclamation</option><option value="anpp_deficiency">Observation ANPP</option></select></div>
                <div><label>Période VOE (jours)</label><input id="eqms-f-voedays" type="number" value="90" style="width:100%;"></div>
            </div>
            <div style="margin-top:10px;"><label>Plan de Vérification d'Efficacité (VOE)</label><textarea id="eqms-f-voeplan" rows="2" style="width:100%;" placeholder="Critères mesurables démontrant la non-récurrence..."></textarea></div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('capa')">Créer CAPA</button>
            </div>
        `;
    } else if (kind === 'cc') {
        titleEl.textContent = '🔀 Nouveau Change Control BPF (ICH Q9 & Variations)';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Intitulé du Changement *</label><input id="eqms-f-title" type="text" placeholder="Ex: Changement site synthèse API Amoxicilline" style="width:100%;"></div>
                <div><label>Domaine</label><select id="eqms-f-domain" style="width:100%;"><option value="procede">Procédé de fabrication</option><option value="fournisseur">Fournisseur / API</option><option value="methode_analytique">Méthode analytique</option><option value="equipement">Équipement</option><option value="SOP">SOP</option><option value="locaux_utilites">Locaux / Utilités</option></select></div>
                <div><label>Risque ICH Q9</label><select id="eqms-f-risk" style="width:100%;"><option value="faible">Faible</option><option value="modere" selected>Modéré</option><option value="eleve">Élevé</option></select></div>
                <div><label>Médicament cible</label><select id="eqms-f-med" style="width:100%;">${medOptions}</select></div>
                <div><label>Dispositif Médical cible</label><select id="eqms-f-dm" style="width:100%;">${dmOptions}</select></div>
                <div style="display:flex; align-items:center; gap:8px; padding-top:16px;"><input id="eqms-f-regimpact" type="checkbox"><label for="eqms-f-regimpact">Impact Réglementaire ANPP (LD-DEPP07)</label></div>
                <div><label>Classification Variation</label><select id="eqms-f-classif" style="width:100%;"><option value="Mmin">Mmin (Mineure)</option><option value="Mmod" selected>Mmod (Modérée)</option><option value="Mmaj">Mmaj (Majeure)</option></select></div>
                <div><label>Situation actuelle</label><input id="eqms-f-cur" type="text" placeholder="Situation approuvée actuelle..." style="width:100%;"></div>
                <div><label>Situation proposée</label><input id="eqms-f-prop" type="text" placeholder="Nouvelle situation proposée..." style="width:100%;"></div>
            </div>
            <div style="margin-top:10px;"><label>Justification technique &amp; évaluation ICH Q9</label><textarea id="eqms-f-justif" rows="2" style="width:100%;"></textarea></div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('cc')">Créer Change Control</button>
            </div>
        `;
    } else if (kind === 'audit') {
        titleEl.textContent = '🔎 Planifier un Audit BPF / Fournisseur';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Intitulé Audit *</label><input id="eqms-f-title" type="text" placeholder="Ex: Audit qualification fournisseur API" style="width:100%;"></div>
                <div><label>Type d'Audit</label><select id="eqms-f-type" style="width:100%;"><option value="interne_bpf">Interne BPF (Décret 22-247)</option><option value="interne_bpdg">Interne BPDG</option><option value="fournisseur_api">Fournisseur API (1.H.8)</option><option value="faconnier">Façonnier / Sous-traitant</option><option value="labo_controle">Labo Contrôle Sous-traitant</option></select></div>
                <div><label>Auditeur Lead</label><input id="eqms-f-lead" type="text" placeholder="Ex: Dr. Samira Mansouri (AQ)" style="width:100%;"></div>
                <div><label>Date prévue</label><input id="eqms-f-date" type="date" style="width:100%;"></div>
            </div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('audit')">Planifier Audit</button>
            </div>
        `;
    } else if (kind === 'complaint') {
        titleEl.textContent = '📢 Enregistrer une Réclamation Qualité';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Canal source</label><select id="eqms-f-chan" style="width:100%;"><option value="officine">Officine</option><option value="hopital_pch">Hôpital / PCH</option><option value="distributeur">Distributeur</option><option value="patient">Patient</option><option value="anpp">ANPP</option></select></div>
                <div><label>Déclarant</label><input id="eqms-f-rep" type="text" placeholder="Nom officine / établissement" style="width:100%;"></div>
                <div><label>Médicament</label><select id="eqms-f-med" style="width:100%;">${medOptions}</select></div>
                <div><label>Dispositif Médical (DM)</label><select id="eqms-f-dm" style="width:100%;">${dmOptions}</select></div>
                <div><label>N° Lot</label><input id="eqms-f-batch" type="text" placeholder="Ex: LOT-2026-019" style="width:100%;"></div>
                <div><label>Criticité</label><select id="eqms-f-sev" style="width:100%;"><option value="mineure">Mineure</option><option value="majeure" selected>Majeure</option><option value="critique">Critique</option></select></div>
            </div>
            <div style="margin-top:10px;"><label>Description de la réclamation *</label><textarea id="eqms-f-desc" rows="3" style="width:100%;"></textarea></div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('complaint')">Enregistrer Réclamation</button>
            </div>
        `;
    } else if (kind === 'training') {
        titleEl.textContent = '🎓 Diffuser une SOP en Formation / Habilitation';
        bodyEl.innerHTML = `
            <div class="mf-grid-2">
                <div><label>Code SOP</label><input id="eqms-f-code" type="text" placeholder="Ex: SOP-AQ-014" style="width:100%;"></div>
                <div><label>Version</label><input id="eqms-f-ver" type="text" value="v1.0" style="width:100%;"></div>
                <div><label>Intitulé de la SOP *</label><input id="eqms-f-title" type="text" placeholder="Ex: Gestion des déviations et CAPA BPF" style="width:100%;"></div>
                <div><label>Département cible</label><input id="eqms-f-dept" type="text" value="Assurance Qualité / Production" style="width:100%;"></div>
            </div>
            <div style="margin-top:14px; display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-eqms-form')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitEQMSCreate('training')">Assigner à l'équipe</button>
            </div>
        `;
    }
    openModal('modal-eqms-form');
}

async function submitEQMSCreate(kind) {
    let url = '';
    let payload = {};
    if (kind === 'deviation') {
        url = '/api/v1/eqms/deviations';
        payload = {
            title: document.getElementById('eqms-f-title')?.value,
            category: document.getElementById('eqms-f-cat')?.value,
            severity: document.getElementById('eqms-f-sev')?.value,
            medicine_id: document.getElementById('eqms-f-med')?.value,
            medical_device_id: document.getElementById('eqms-f-dm')?.value,
            batch_number: document.getElementById('eqms-f-batch')?.value,
            quarantine_applied: !!document.getElementById('eqms-f-quar')?.checked,
            description: document.getElementById('eqms-f-desc')?.value,
            containment_action: document.getElementById('eqms-f-desc')?.value
        };
    } else if (kind === 'capa') {
        url = '/api/v1/eqms/capas';
        payload = {
            title: document.getElementById('eqms-f-title')?.value,
            capa_type: document.getElementById('eqms-f-type')?.value,
            source_type: document.getElementById('eqms-f-src')?.value,
            voe_period_days: parseInt(document.getElementById('eqms-f-voedays')?.value || '90', 10),
            voe_plan: document.getElementById('eqms-f-voeplan')?.value
        };
    } else if (kind === 'cc') {
        url = '/api/v1/eqms/change-controls';
        payload = {
            title: document.getElementById('eqms-f-title')?.value,
            change_domain: document.getElementById('eqms-f-domain')?.value,
            ich_q9_risk_score: document.getElementById('eqms-f-risk')?.value,
            target_medicine_id: document.getElementById('eqms-f-med')?.value,
            target_dm_id: document.getElementById('eqms-f-dm')?.value,
            regulatory_impact: !!document.getElementById('eqms-f-regimpact')?.checked,
            variation_classification: document.getElementById('eqms-f-classif')?.value,
            current_state: document.getElementById('eqms-f-cur')?.value,
            proposed_state: document.getElementById('eqms-f-prop')?.value,
            justification: document.getElementById('eqms-f-justif')?.value
        };
    } else if (kind === 'audit') {
        url = '/api/v1/eqms/audits';
        payload = {
            title: document.getElementById('eqms-f-title')?.value,
            audit_type: document.getElementById('eqms-f-type')?.value,
            lead_auditor: document.getElementById('eqms-f-lead')?.value,
            planned_date: document.getElementById('eqms-f-date')?.value
        };
    } else if (kind === 'complaint') {
        url = '/api/v1/eqms/complaints';
        payload = {
            source_channel: document.getElementById('eqms-f-chan')?.value,
            reporter_name: document.getElementById('eqms-f-rep')?.value,
            medicine_id: document.getElementById('eqms-f-med')?.value,
            medical_device_id: document.getElementById('eqms-f-dm')?.value,
            batch_number: document.getElementById('eqms-f-batch')?.value,
            severity: document.getElementById('eqms-f-sev')?.value,
            description: document.getElementById('eqms-f-desc')?.value
        };
    } else if (kind === 'training') {
        url = '/api/v1/eqms/trainings/assign-sop';
        payload = {
            document_code: document.getElementById('eqms-f-code')?.value,
            document_version: document.getElementById('eqms-f-ver')?.value,
            document_title: document.getElementById('eqms-f-title')?.value,
            department: document.getElementById('eqms-f-dept')?.value
        };
    }

    const res = await fetch(url, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        closeModal('modal-eqms-form');
        showToast('Enregistrement eQMS créé avec succès', 'success');
        if (kind === 'cc') currentEQMSTab = 'change_controls';
        else if (kind === 'deviation') currentEQMSTab = 'deviations';
        else if (kind === 'capa') currentEQMSTab = 'capas';
        else if (kind === 'audit') currentEQMSTab = 'audits';
        else if (kind === 'complaint') currentEQMSTab = 'complaints';
        else if (kind === 'training') currentEQMSTab = 'trainings';
        initEQMSDashboard();
    } else {
        showToast(data.error || 'Échec de l\'enregistrement', 'error');
    }
}

window.initEQMSDashboard = initEQMSDashboard;
window.switchEQMSTab = switchEQMSTab;
window.openEQMSCreateModal = openEQMSCreateModal;
window.submitEQMSCreate = submitEQMSCreate;
window.investigateEQMSDeviation = investigateEQMSDeviation;
window.toggleEQMSRCMethodFields = toggleEQMSRCMethodFields;
window.submitEQMSInvestigation = submitEQMSInvestigation;
window.openCAPAFromEQMSDeviation = openCAPAFromEQMSDeviation;
window.openCCFromEQMSDeviation = openCCFromEQMSDeviation;
window.closeEQMSDeviation = closeEQMSDeviation;
window.openEQMS21CFR11CloseModal = openEQMS21CFR11CloseModal;
window.submitEQMS21CFR11Close = submitEQMS21CFR11Close;
window.openEQMSGEDPicker = openEQMSGEDPicker;
window.submitEQMSGEDLink = submitEQMSGEDLink;
window.setEQMSSearch = setEQMSSearch;
window.setEQMSStatusFilter = setEQMSStatusFilter;
window.openEQMSReportModal = openEQMSReportModal;
window.printEQMSReportIframe = printEQMSReportIframe;
window.openEQMSReportNewTab = openEQMSReportNewTab;
window.addEQMSCAPAAction = addEQMSCAPAAction;
window.submitEQMSCAPAAction = submitEQMSCAPAAction;
window.completeEQMSCAPAAction = completeEQMSCAPAAction;
window.verifyEQMSCAPAVOE = verifyEQMSCAPAVOE;
window.closeEQMSCAPA = closeEQMSCAPA;
window.reviewEQMSCC = reviewEQMSCC;
window.submitEQMSCCReview = submitEQMSCCReview;
window.spawnVariationFromCC = spawnVariationFromCC;
window.recordCCANPPApproval = recordCCANPPApproval;
window.closeEQMSCC = closeEQMSCC;
window.addEQMSAuditFinding = addEQMSAuditFinding;
window.openCAPAFromAuditFinding = openCAPAFromAuditFinding;
window.closeEQMSAudit = closeEQMSAudit;
window.submitEQMSAuditClose = submitEQMSAuditClose;
window.escalateEQMSComplaint = escalateEQMSComplaint;
window.closeEQMSComplaint = closeEQMSComplaint;
window.selectEQMSComplaintProductSummary = selectEQMSComplaintProductSummary;
window.attestEQMSTraining = attestEQMSTraining;

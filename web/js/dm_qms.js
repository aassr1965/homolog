// ============================================================================
// MODULE SMQ DISPOSITIFS MÉDICAUX ISO 13485:2016 — JALON 2.6bis
// Clauses 4.2.3 (MDF), 7.3.8 (DHF), 8.2.2 (Réclamations),
// 8.2.3 (Matériovigilance 48h/10j/30j), 8.3 & 8.5 (NC & CAPA avec VOE)
// ============================================================================

let currentDMQMSView = 'materiovigilance'; // 'materiovigilance', 'complaints', 'mdf', 'capas'
let dmQMSOverview = null;
let dmQMSMDFs = [];
let dmQMSIncidents = [];
let dmQMSComplaints = [];
let dmQMSCAPAs = [];

async function loadDMISO13485Dashboard() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    container.innerHTML = `
        <div style="padding:40px; text-align:center; color:var(--text-muted);">
            Chargement du Système de Management de la Qualité ISO 13485:2016...
        </div>
    `;

    try {
        if (dmDevicesList.length === 0) {
            const devRes = await fetch('/api/v1/medical-devices', { credentials: 'include' });
            if (devRes.ok) {
                const devData = await devRes.json();
                dmDevicesList = Array.isArray(devData) ? devData : (devData.items || []);
            }
        }

        const [ovRes, mvRes, compRes, mdfRes, capaRes] = await Promise.all([
            fetch('/api/v1/dm/qms/overview', { credentials: 'include' }),
            fetch('/api/v1/dm/qms/materiovigilance', { credentials: 'include' }),
            fetch('/api/v1/dm/qms/complaints', { credentials: 'include' }),
            fetch('/api/v1/dm/qms/mdf', { credentials: 'include' }),
            fetch('/api/v1/dm/qms/capas', { credentials: 'include' })
        ]);

        dmQMSOverview = ovRes.ok ? await ovRes.json() : {};
        dmQMSIncidents = mvRes.ok ? await mvRes.json() : [];
        dmQMSComplaints = compRes.ok ? await compRes.json() : [];
        dmQMSMDFs = mdfRes.ok ? await mdfRes.json() : [];
        dmQMSCAPAs = capaRes.ok ? await capaRes.json() : [];

        renderDMISO13485Cockpit(container);
    } catch (err) {
        container.innerHTML = `<div style="padding:24px; color:#dc2626;">Erreur de chargement ISO 13485 : ${escapeHtml(err.message)}</div>`;
    }
}

function switchDMQMSView(view) {
    currentDMQMSView = view;
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (container) renderDMISO13485Cockpit(container);
}

function renderDMISO13485Cockpit(container) {
    const ov = dmQMSOverview || {};
    const critBadge = (ov.critical_48h_incidents || 0) > 0
        ? `<span style="background:#dc2626; color:white; padding:2px 6px; border-radius:10px; font-size:10px; font-weight:700; margin-left:4px;">${ov.critical_48h_incidents} URGENCE 48H</span>`
        : '';

    let bodyHtml = '';
    if (currentDMQMSView === 'materiovigilance') {
        bodyHtml = renderDMQMSMateriovigilanceTable();
    } else if (currentDMQMSView === 'complaints') {
        bodyHtml = renderDMQMSComplaintsTable();
    } else if (currentDMQMSView === 'mdf') {
        bodyHtml = renderDMQMSMDFTable();
    } else {
        bodyHtml = renderDMQMSCAPAsTable();
    }

    container.innerHTML = `
        <div style="padding:14px;">
            <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:12px; flex-wrap:wrap; gap:8px;">
                <div>
                    <div style="font-size:14px; font-weight:800; color:var(--text-main);">
                        🛡️ Système de Management de la Qualité Dispositifs Médicaux — ISO 13485:2016
                    </div>
                    <div style="font-size:11px; color:var(--text-muted);">
                        Clauses 4.2.3 (MDF), 7.3.8 (DHF), 8.2.2 (Réclamations), 8.2.3 (Matériovigilance Décret 20-324), 8.3 &amp; 8.5 (NC &amp; CAPA VOE)
                    </div>
                </div>
            </div>

            <!-- 4 KPIs ISO 13485 -->
            <div style="display:grid; grid-template-columns:repeat(4, 1fr); gap:10px; margin-bottom:14px;">
                <div style="background:var(--bg-panel); border:1px solid var(--border-color); border-left:4px solid #dc2626; border-radius:6px; padding:10px;">
                    <div style="font-size:10px; color:var(--text-muted); text-transform:uppercase; font-weight:700;">Matériovigilance Ouverte</div>
                    <div style="font-size:20px; font-weight:800; color:#dc2626; margin-top:2px;">${ov.open_incidents || 0} ${critBadge}</div>
                </div>
                <div style="background:var(--bg-panel); border:1px solid var(--border-color); border-left:4px solid #f59e0b; border-radius:6px; padding:10px;">
                    <div style="font-size:10px; color:var(--text-muted); text-transform:uppercase; font-weight:700;">Réclamations DM Actives</div>
                    <div style="font-size:20px; font-weight:800; color:#d97706; margin-top:2px;">${ov.open_complaints || 0} <span style="font-size:11px; font-weight:500; color:var(--text-muted);">(${ov.escalated_complaints || 0} escaladées MV)</span></div>
                </div>
                <div style="background:var(--bg-panel); border:1px solid var(--border-color); border-left:4px solid #2563eb; border-radius:6px; padding:10px;">
                    <div style="font-size:10px; color:var(--text-muted); text-transform:uppercase; font-weight:700;">Medical Device Files (MDF)</div>
                    <div style="font-size:20px; font-weight:800; color:#2563eb; margin-top:2px;">${ov.active_mdfs || 0} / ${ov.total_mdfs || 0} <span style="font-size:11px; font-weight:500; color:var(--text-muted);">en vigueur</span></div>
                </div>
                <div style="background:var(--bg-panel); border:1px solid var(--border-color); border-left:4px solid #7c3aed; border-radius:6px; padding:10px;">
                    <div style="font-size:10px; color:var(--text-muted); text-transform:uppercase; font-weight:700;">CAPA DM &amp; Attente VOE</div>
                    <div style="font-size:20px; font-weight:800; color:#7c3aed; margin-top:2px;">${ov.open_capas || 0} <span style="font-size:11px; font-weight:500; color:var(--text-muted);">(${ov.pending_voe_capas || 0} attente VOE)</span></div>
                </div>
            </div>

            <!-- Sous-onglets ISO 13485 -->
            <div style="display:flex; gap:6px; border-bottom:1px solid var(--border-color); padding-bottom:8px; margin-bottom:12px; flex-wrap:wrap;">
                <button class="btn-pill ${currentDMQMSView === 'materiovigilance' ? 'active' : ''}" onclick="switchDMQMSView('materiovigilance')">
                    🚨 Matériovigilance (Clause 8.2.3)
                </button>
                <button class="btn-pill ${currentDMQMSView === 'complaints' ? 'active' : ''}" onclick="switchDMQMSView('complaints')">
                    📋 Réclamations DM (Clause 8.2.2)
                </button>
                <button class="btn-pill ${currentDMQMSView === 'mdf' ? 'active' : ''}" onclick="switchDMQMSView('mdf')">
                    📁 Medical Device File MDF (Clause 4.2.3)
                </button>
                <button class="btn-pill ${currentDMQMSView === 'capas' ? 'active' : ''}" onclick="switchDMQMSView('capas')">
                    ⚙️ Non-Conformités &amp; CAPA VOE (Clauses 8.3 &amp; 8.5)
                </button>
            </div>

            ${bodyHtml}
        </div>
    `;
}

// --- 1. Matériovigilance ---

function renderDMQMSMateriovigilanceTable() {
    const rows = dmQMSIncidents.map(inc => {
        let slaBg = '#dcfce7', slaCol = '#166534';
        if (inc.sla_urgency === 'CRITIQUE_48H' || inc.sla_urgency === 'DEPASSE') {
            slaBg = '#fee2e2'; slaCol = '#991b1b';
        } else if (inc.sla_urgency === 'URGENT') {
            slaBg = '#fef3c7'; slaCol = '#92400e';
        } else if (inc.sla_urgency === 'NOTIFIE') {
            slaBg = '#dbeafe'; slaCol = '#1e40af';
        }

        const fscaBadge = inc.fsca_required
            ? `<span style="background:#fef3c7; color:#92400e; font-size:10px; padding:2px 5px; border-radius:4px; font-weight:700;">FSCA: ${escapeHtml(inc.fsca_reference || 'OUI')}</span>`
            : `<span style="color:var(--text-muted); font-size:10px;">Non</span>`;

        const notifyBtn = inc.status !== 'notifie_anpp_cnpm' && inc.status !== 'cloture'
            ? `<button class="btn-pill" style="font-size:10px; background:#dc2626; color:white; border:none;" data-inc-id="${escapeHtml(inc.id)}" data-inc-code="${escapeHtml(inc.incident_code)}" onclick="openNotifyMVModal(this.dataset.incId, this.dataset.incCode)">✍️ Notifier ANPP (PDT)</button>`
            : `<span style="font-size:10px; color:#059669; font-weight:700;">✓ ${escapeHtml(inc.anpp_cnpm_ref)}</span>`;

        return `
            <tr style="border-bottom:1px solid var(--border-color);">
                <td style="padding:8px 10px; font-weight:700;">${escapeHtml(inc.incident_code)}</td>
                <td style="padding:8px 10px;">
                    <div style="font-weight:600;">${escapeHtml(inc.device_name || '-')}</div>
                    <div style="font-size:10px; color:var(--text-muted);">Lot: ${escapeHtml(inc.lot_number || '-')} | ${escapeHtml(inc.reporter_facility || '-')}</div>
                </td>
                <td style="padding:8px 10px;">
                    <span style="background:${slaBg}; color:${slaCol}; padding:2px 7px; border-radius:4px; font-size:10px; font-weight:700;">
                        ${escapeHtml(inc.sla_label)}
                    </span>
                </td>
                <td style="padding:8px 10px;">${fscaBadge}</td>
                <td style="padding:8px 10px; text-align:right; white-space:nowrap;">
                    <button class="btn-pill" style="font-size:10px;" onclick="window.open('/api/v1/dm/qms/materiovigilance/${inc.id}/report', '_blank')">📄 Fiche ANPP/CNPM</button>
                    ${notifyBtn}
                </td>
            </tr>
        `;
    }).join('');

    return `
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:8px;">
            <div style="font-size:12px; font-weight:700;">Registre des Incidents de Matériovigilance (SLA 48h / 10j / 30j)</div>
            <button class="btn-pill" style="background:#dc2626; color:white; border:none;" onclick="openNewMVIncidentModal()">➕ Déclarer un Incident Matériovigilance</button>
        </div>
        <div class="table-scroll-x" style="background:var(--bg-panel); border:1px solid var(--border-color); border-radius:6px;">
            <table style="width:100%; border-collapse:collapse; font-size:11px;">
                <thead>
                    <tr style="background:var(--bg-sub); border-bottom:1px solid var(--border-color); text-align:left; font-size:10px; color:var(--text-muted); text-transform:uppercase;">
                        <th style="padding:8px 10px;">Code</th>
                        <th style="padding:8px 10px;">Dispositif Médical / Lot / Établissement</th>
                        <th style="padding:8px 10px;">SLA Légal ANPP</th>
                        <th style="padding:8px 10px;">FSCA / FSN</th>
                        <th style="padding:8px 10px; text-align:right;">Actions Réglementaires</th>
                    </tr>
                </thead>
                <tbody>
                    ${rows || '<tr><td colspan="5" style="padding:20px; text-align:center; color:var(--text-muted);">Aucun incident de matériovigilance enregistré.</td></tr>'}
                </tbody>
            </table>
        </div>
    `;
}

// --- 2. Réclamations DM ---

function renderDMQMSComplaintsTable() {
    const rows = dmQMSComplaints.map(c => {
        const statusBadge = c.requires_materiovigilance
            ? `<span style="background:#fee2e2; color:#991b1b; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:700;">🚨 Escaladée Matériovigilance</span>`
            : `<span style="background:#f1f5f9; color:#334155; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:600;">${escapeHtml(c.status)}</span>`;

        const actionBtns = c.status !== 'bascule_materiovigilance' && c.status !== 'cloturee'
            ? `<button class="btn-pill" style="font-size:10px; background:#dc2626; color:white; border:none;" data-comp-id="${escapeHtml(c.id)}" data-comp-code="${escapeHtml(c.complaint_code)}" onclick="escalateDMComplaint(this.dataset.compId, this.dataset.compCode)">🚨 Escalader en Matériovigilance</button>
               <button class="btn-pill" style="font-size:10px;" onclick="concludeDMComplaint('${c.id}')">✅ Clôturer</button>`
            : `<span style="font-size:10px; color:var(--text-muted);">${escapeHtml(c.investigation_conclusion || 'Traité')}</span>`;

        return `
            <tr style="border-bottom:1px solid var(--border-color);">
                <td style="padding:8px 10px; font-weight:700;">${escapeHtml(c.complaint_code)}</td>
                <td style="padding:8px 10px;">
                    <div style="font-weight:600;">${escapeHtml(c.device_name || '-')}</div>
                    <div style="font-size:10px; color:var(--text-muted);">Lot: ${escapeHtml(c.lot_number || '-')} | ${escapeHtml(c.complainant_name)}</div>
                </td>
                <td style="padding:8px 10px; max-width:260px;">${escapeHtml(c.description)}</td>
                <td style="padding:8px 10px;">${statusBadge}</td>
                <td style="padding:8px 10px; text-align:right; white-space:nowrap;">${actionBtns}</td>
            </tr>
        `;
    }).join('');

    return `
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:8px;">
            <div style="font-size:12px; font-weight:700;">Registre des Réclamations Clients DM (Arbre de décision ISO 13485 Clause 8.2.2)</div>
            <button class="btn-pill" style="background:var(--accent-blue); color:white; border:none;" onclick="openNewDMComplaintModal()">➕ Enregistrer une Réclamation DM</button>
        </div>
        <div class="table-scroll-x" style="background:var(--bg-panel); border:1px solid var(--border-color); border-radius:6px;">
            <table style="width:100%; border-collapse:collapse; font-size:11px;">
                <thead>
                    <tr style="background:var(--bg-sub); border-bottom:1px solid var(--border-color); text-align:left; font-size:10px; color:var(--text-muted); text-transform:uppercase;">
                        <th style="padding:8px 10px;">Code</th>
                        <th style="padding:8px 10px;">DM / Lot / Origine</th>
                        <th style="padding:8px 10px;">Description</th>
                        <th style="padding:8px 10px;">Qualification</th>
                        <th style="padding:8px 10px; text-align:right;">Décision &amp; Actions</th>
                    </tr>
                </thead>
                <tbody>
                    ${rows || '<tr><td colspan="5" style="padding:20px; text-align:center; color:var(--text-muted);">Aucune réclamation DM enregistrée.</td></tr>'}
                </tbody>
            </table>
        </div>
    `;
}

// --- 3. Medical Device File (MDF) ---

function renderDMQMSMDFTable() {
    const rows = dmQMSMDFs.map(m => {
        const badge = m.status === 'en_vigueur'
            ? `<span style="background:#dcfce7; color:#166534; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:700;">✓ EN VIGUEUR (${escapeHtml(m.version)})</span>`
            : `<span style="background:#fef3c7; color:#92400e; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:700;">${escapeHtml(m.status)} (${escapeHtml(m.version)})</span>`;

        const sealBtn = m.status !== 'en_vigueur'
            ? `<button class="btn-pill" style="font-size:10px; background:#059669; color:white; border:none;" data-mdf-id="${escapeHtml(m.id)}" data-mdf-code="${escapeHtml(m.mdf_code)}" onclick="sealDMMDF(this.dataset.mdfId, this.dataset.mdfCode)">🔏 Sceller MDF (PDT)</button>`
            : `<span style="font-size:10px; font-family:monospace; color:#059669;">SHA256: ${escapeHtml((m.seal_hash || '').slice(0, 12))}...</span>`;

        return `
            <tr style="border-bottom:1px solid var(--border-color);">
                <td style="padding:8px 10px; font-weight:700;">${escapeHtml(m.mdf_code)}</td>
                <td style="padding:8px 10px;">
                    <div style="font-weight:600;">${escapeHtml(m.device_name || '-')}</div>
                    <div style="font-size:10px; color:var(--text-muted);">DHF: ${escapeHtml(m.dhf_reference || '-')} | Risques: ${escapeHtml(m.iso_14971_risk_file_ref || '-')}</div>
                </td>
                <td style="padding:8px 10px; max-width:260px; font-size:10px;">${escapeHtml(m.manufacturing_sterilization_specs || '-')}</td>
                <td style="padding:8px 10px;">${badge}</td>
                <td style="padding:8px 10px; text-align:right; white-space:nowrap;">${sealBtn}</td>
            </tr>
        `;
    }).join('');

    return `
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:8px;">
            <div style="font-size:12px; font-weight:700;">Dossiers du Dispositif Médical — MDF / DMR / DHF (Clauses 4.2.3 &amp; 7.3.8)</div>
            <button class="btn-pill" style="background:var(--accent-blue); color:white; border:none;" onclick="openNewDMMDFModal()">➕ Nouveau Dossier MDF</button>
        </div>
        <div class="table-scroll-x" style="background:var(--bg-panel); border:1px solid var(--border-color); border-radius:6px;">
            <table style="width:100%; border-collapse:collapse; font-size:11px;">
                <thead>
                    <tr style="background:var(--bg-sub); border-bottom:1px solid var(--border-color); text-align:left; font-size:10px; color:var(--text-muted); text-transform:uppercase;">
                        <th style="padding:8px 10px;">Code MDF</th>
                        <th style="padding:8px 10px;">DM / DHF / ISO 14971</th>
                        <th style="padding:8px 10px;">Fabrication &amp; Stérilisation</th>
                        <th style="padding:8px 10px;">Statut</th>
                        <th style="padding:8px 10px; text-align:right;">Scellement 21 CFR Part 11</th>
                    </tr>
                </thead>
                <tbody>
                    ${rows || '<tr><td colspan="5" style="padding:20px; text-align:center; color:var(--text-muted);">Aucun dossier MDF enregistré.</td></tr>'}
                </tbody>
            </table>
        </div>
    `;
}

// --- 4. Non-Conformités & CAPA VOE ---

function renderDMQMSCAPAsTable() {
    const rows = dmQMSCAPAs.map(k => {
        const voeBadge = k.voe_result === 'efficace'
            ? `<span style="background:#dcfce7; color:#166534; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:700;">✓ VOE Efficace</span>`
            : `<span style="background:#fef3c7; color:#92400e; padding:2px 6px; border-radius:4px; font-size:10px; font-weight:700;">⏳ VOE: ${escapeHtml(k.voe_result)}</span>`;

        const actions = k.status !== 'cloture_validee'
            ? `<button class="btn-pill" style="font-size:10px;" data-capa-id="${escapeHtml(k.id)}" data-capa-code="${escapeHtml(k.capa_code)}" onclick="verifyDMCAPAVOE(this.dataset.capaId, this.dataset.capaCode)">🔍 Vérifier Efficacité (VOE)</button>
               <button class="btn-pill" style="font-size:10px; background:#7c3aed; color:white; border:none;" data-capa-id="${escapeHtml(k.id)}" data-capa-code="${escapeHtml(k.capa_code)}" onclick="closeDMCAPA(this.dataset.capaId, this.dataset.capaCode)">🔒 Clôturer CAPA (PDT)</button>`
            : `<span style="font-size:10px; color:#059669; font-weight:700;">✓ Clôturée &amp; Scellée</span>`;

        return `
            <tr style="border-bottom:1px solid var(--border-color);">
                <td style="padding:8px 10px; font-weight:700;">${escapeHtml(k.capa_code)}</td>
                <td style="padding:8px 10px;">
                    <div style="font-weight:600;">${escapeHtml(k.device_name || '-')}</div>
                    <div style="font-size:10px; color:var(--text-muted);">Source: ${escapeHtml(k.source_type)} (${escapeHtml(k.source_reference || '-')}) | Décision: ${escapeHtml(k.quarantine_decision)}</div>
                </td>
                <td style="padding:8px 10px; max-width:250px;">${escapeHtml(k.action_plan || k.nc_description)}</td>
                <td style="padding:8px 10px;">${voeBadge}</td>
                <td style="padding:8px 10px; text-align:right; white-space:nowrap;">${actions}</td>
            </tr>
        `;
    }).join('');

    return `
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:8px;">
            <div style="font-size:12px; font-weight:700;">Non-Conformités &amp; CAPA DM avec Vérification d'Efficacité Obligatoire (Clauses 8.3 &amp; 8.5)</div>
            <button class="btn-pill" style="background:#7c3aed; color:white; border:none;" onclick="openNewDMCAPAModal()">➕ Ouvrir une NC / CAPA DM</button>
        </div>
        <div class="table-scroll-x" style="background:var(--bg-panel); border:1px solid var(--border-color); border-radius:6px;">
            <table style="width:100%; border-collapse:collapse; font-size:11px;">
                <thead>
                    <tr style="background:var(--bg-sub); border-bottom:1px solid var(--border-color); text-align:left; font-size:10px; color:var(--text-muted); text-transform:uppercase;">
                        <th style="padding:8px 10px;">Code CAPA</th>
                        <th style="padding:8px 10px;">DM / Source / Quarantaine</th>
                        <th style="padding:8px 10px;">Plan d'Actions</th>
                        <th style="padding:8px 10px;">Vérification VOE (8.5.2)</th>
                        <th style="padding:8px 10px; text-align:right;">Actions</th>
                    </tr>
                </thead>
                <tbody>
                    ${rows || '<tr><td colspan="5" style="padding:20px; text-align:center; color:var(--text-muted);">Aucune NC / CAPA DM enregistrée.</td></tr>'}
                </tbody>
            </table>
        </div>
    `;
}

// ============================================================================
// ACTIONS & MODALES ISO 13485 (Zero native alert/confirm/prompt)
// ============================================================================

function populateDMSelect(selectId) {
    const sel = document.getElementById(selectId);
    if (!sel) return;
    sel.innerHTML = dmDevicesList.map(d => `<option value="${d.id}">${escapeHtml(d.commercial_name_fr || d.name_fr || d.id)}</option>`).join('');
}

function openNewMVIncidentModal() {
    populateDMSelect('mv-device-select');
    openModal('modal-dm-qms-mv');
}

async function submitNewMVIncident(e) {
    e.preventDefault();
    const form = e.target;
    const submitBtn = form ? form.querySelector('button[type="submit"]') : null;
    if (submitBtn && submitBtn.disabled) return;
    if (submitBtn) submitBtn.disabled = true;
    const payload = {
        medical_device_id: document.getElementById('mv-device-select').value,
        lot_number: document.getElementById('mv-lot').value.trim(),
        udi_code: document.getElementById('mv-udi').value.trim(),
        reporter_name: document.getElementById('mv-reporter').value.trim(),
        reporter_facility: document.getElementById('mv-facility').value.trim(),
        severity: document.getElementById('mv-severity').value,
        description: document.getElementById('mv-desc').value.trim(),
        patient_outcome: document.getElementById('mv-outcome').value.trim(),
        fsca_required: document.getElementById('mv-fsca').checked
    };
    try {
        const res = await fetch('/api/v1/dm/qms/materiovigilance', {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!res.ok) {
            const errData = await res.json().catch(() => ({}));
            throw new Error(errData.error || 'Erreur création incident');
        }
        closeModal('modal-dm-qms-mv');
        showToast('Incident de matériovigilance enregistré avec compte à rebours SLA ANPP.', 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    } finally {
        if (submitBtn) submitBtn.disabled = false;
    }
}

async function openNotifyMVModal(id, code) {
    const anppRef = await showPromptModal(
        `Notification Officielle ANPP / CNPM (${code})`,
        `Saisissez le numéro de récépissé / référence de transmission officielle auprès de l'ANPP / CNPM (Visa légal Pharmacien DT 21 CFR Part 11) :`,
        `ANPP/DDM/MV/${new Date().getFullYear()}/`
    );
    if (!anppRef) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/materiovigilance/${id}/notify`, {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ anpp_cnpm_ref: anppRef.trim() })
        });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || 'Échec notification');
        showToast(`Incident ${code} notifié et scellé (SHA-256).`, 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

function openNewDMComplaintModal() {
    populateDMSelect('comp-device-select');
    openModal('modal-dm-qms-complaint');
}

async function submitNewDMComplaint(e) {
    e.preventDefault();
    const payload = {
        medical_device_id: document.getElementById('comp-device-select').value,
        lot_number: document.getElementById('comp-lot').value.trim(),
        udi_code: document.getElementById('comp-udi').value.trim(),
        complainant_type: document.getElementById('comp-type').value,
        complainant_name: document.getElementById('comp-name').value.trim(),
        description: document.getElementById('comp-desc').value.trim()
    };
    try {
        const res = await fetch('/api/v1/dm/qms/complaints', {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Erreur enregistrement réclamation');
        closeModal('modal-dm-qms-complaint');
        showToast('Réclamation DM enregistrée (Clause 8.2.2).', 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function escalateDMComplaint(id, code) {
    const confirmed = await showConfirmModal(
        `Escalade Matériovigilance (${code})`,
        `Confirmez-vous que cette réclamation implique un incident ou risque d'incident de matériovigilance ?\n\nElle sera immédiatement basculée dans le circuit d'urgence ANPP (SLA 48h / 10j).`,
        { confirmText: '🚨 Escalader en Matériovigilance', confirmClass: 'btn-danger' }
    );
    if (!confirmed) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/complaints/${id}/escalate-vigilance`, {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ severity: 'menace_grave_48h', fsca_required: false })
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Échec escalade');
        showToast('Réclamation basculée en Matériovigilance (SLA 48h activé).', 'warning');
        currentDMQMSView = 'materiovigilance';
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function concludeDMComplaint(id) {
    const conclusion = await showPromptModal('Clôture Investigation Réclamation DM', 'Saisissez la conclusion technique et l\'analyse de cause racine :', 'Défaut mineur isolé sans impact clinique ni barrière stérile.');
    if (!conclusion) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/complaints/${id}/conclude`, {
            method: 'PUT', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ root_cause_analysis: conclusion, investigation_conclusion: conclusion, status: 'cloturee' })
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Échec clôture');
        showToast('Réclamation DM clôturée.', 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

function openNewDMMDFModal() {
    populateDMSelect('mdf-device-select');
    openModal('modal-dm-qms-mdf');
}

async function submitNewDMMDF(e) {
    e.preventDefault();
    const payload = {
        medical_device_id: document.getElementById('mdf-device-select').value,
        mdf_code: document.getElementById('mdf-code').value.trim(),
        version: document.getElementById('mdf-version').value.trim(),
        dhf_reference: document.getElementById('mdf-dhf').value.trim(),
        iso_14971_risk_file_ref: document.getElementById('mdf-iso14971').value.trim(),
        intended_use: document.getElementById('mdf-intended').value.trim(),
        manufacturing_sterilization_specs: document.getElementById('mdf-steril').value.trim(),
        qc_release_criteria: document.getElementById('mdf-qc').value.trim()
    };
    try {
        const res = await fetch('/api/v1/dm/qms/mdf', {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Erreur création MDF');
        closeModal('modal-dm-qms-mdf');
        showToast('Dossier du Dispositif Médical (MDF) créé.', 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function sealDMMDF(id, code) {
    const ok = await showConfirmModal(
        `Scellement Légal MDF (${code})`,
        `En qualité de Pharmacien Directeur Technique, confirmez-vous la mise en vigueur et le scellement cryptographique SHA-256 du Medical Device File ${code} (ISO 13485 Clause 4.2.3) ?`
    );
    if (!ok) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/mdf/${id}/seal`, { method: 'POST', credentials: 'include' });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || 'Échec scellement');
        showToast(`MDF ${code} mis en vigueur et scellé.`, 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

function openNewDMCAPAModal() {
    populateDMSelect('capa-device-select');
    openModal('modal-dm-qms-capa');
}

async function submitNewDMCAPA(e) {
    e.preventDefault();
    const payload = {
        medical_device_id: document.getElementById('capa-device-select').value,
        source_type: document.getElementById('capa-source').value,
        source_reference: document.getElementById('capa-source-ref').value.trim(),
        lot_number: document.getElementById('capa-lot').value.trim(),
        quarantine_decision: document.getElementById('capa-quarantine').value,
        nc_description: document.getElementById('capa-desc').value.trim(),
        action_plan: document.getElementById('capa-plan').value.trim(),
        responsible_name: document.getElementById('capa-resp').value.trim()
    };
    try {
        const res = await fetch('/api/v1/dm/qms/capas', {
            method: 'POST', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Erreur ouverture CAPA');
        closeModal('modal-dm-qms-capa');
        showToast('CAPA DM ouverte avec exigence VOE obligatoire (Clause 8.5.2).', 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function verifyDMCAPAVOE(id, code) {
    const notes = await showPromptModal(
        `Vérification d'Efficacité VOE (${code})`,
        `Saisissez les preuves tangibles démontrant l'absence de récurrence sur les 3 derniers lots / 3 mois (Clause 8.5.2 ISO 13485) :`,
        `Zéro non-conformité relevée sur les 3 lots consécutifs contrôlés.`
    );
    if (!notes) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/capas/${id}/verify-voe`, {
            method: 'PUT', credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ voe_result: 'efficace', voe_notes: notes })
        });
        if (!res.ok) throw new Error((await res.json()).error || 'Échec VOE');
        showToast(`VOE validée comme efficace pour ${code}.`, 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function closeDMCAPA(id, code) {
    const ok = await showConfirmModal(
        `Clôture Définitive CAPA (${code})`,
        `Confirmez-vous la clôture et le scellement 21 CFR Part 11 de la CAPA ${code} ?`
    );
    if (!ok) return;
    try {
        const res = await fetch(`/api/v1/dm/qms/capas/${id}/close`, { method: 'POST', credentials: 'include' });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || 'Clôture bloquée');
        showToast(`CAPA ${code} clôturée et scellée SHA-256.`, 'success');
        await loadDMISO13485Dashboard();
    } catch (err) {
        showToast(err.message, 'error');
    }
}

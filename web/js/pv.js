// ============================================================================
// Jalon 3.2 : Module Pharmacovigilance Complète (BPPV v2.0 — Arrêté 10/09/2025)
// QPPV/RLPV Algérie, PSMF (7 sections + 9 Annexes + Logbook 5 ans),
// Registre ICSR (4 critères ICH-E2D, Anonymisation Loi 25-11, SLA, ICH E2B(R3)),
// et Déclarations Trimestrielles « Évènements Zéro » (ES-PV-02).
// ============================================================================

let currentPVTab = 'icsr';
let pvCasesCache = [];

function updatePVToolbar() {
    const tb = document.getElementById('explorer-toolbar');
    if (!tb) return;
    tb.innerHTML = `
        <button class="btn-pill btn-primary" onclick="openNewPVICSRModal()">➕ Déclarer un ICSR</button>
        <button class="btn-pill" onclick="switchPVTab('rmp')">🛡️ PGR / MMR / ▼</button>
        <button class="btn-pill" onclick="switchPVTab('psur')">📅 PBRER / PSUR</button>
        <button class="btn-pill" onclick="switchPVTab('signals')">📡 Signaux / PSE / DHPC</button>
        <button class="btn-pill" onclick="switchPVTab('qppv')">👤 QPPV &amp; PSMF</button>
        <button class="btn-pill" onclick="switchPVTab('zero')">📋 Évènements Zéro</button>
        <button class="btn-pill" onclick="initPVDashboard()">🔄 Actualiser</button>
        <div style="margin-left:auto; font-size:11px; color:var(--text-muted);" id="pv-toolbar-meta">
            Référentiel : <strong style="color:var(--accent-blue);">BPPV v2.0 (Arrêté 10/09/2025) · CNPM</strong>
        </div>
    `;
}

function renderPVTree() {
    const container = document.getElementById('tree-container');
    if (!container) return;
    container.innerHTML = `
        <div class="tree-node ${currentPVTab === 'icsr' ? 'selected' : ''}" onclick="switchPVTab('icsr')">
            <span class="chevron">🚨</span>
            <span>Registre ICSR &amp; E2B(R3)</span>
            <span class="count-badge req" id="pv-tree-icsr-count">CNPM</span>
        </div>
        <div class="tree-node ${currentPVTab === 'rmp' ? 'selected' : ''}" onclick="switchPVTab('rmp')">
            <span class="chevron">🛡️</span>
            <span>PGR, MMR/PPG &amp; Triangle Noir ▼</span>
            <span class="count-badge ok">3 Modèles</span>
        </div>
        <div class="tree-node ${currentPVTab === 'psur' ? 'selected' : ''}" onclick="switchPVTab('psur')">
            <span class="chevron">📅</span>
            <span>PBRER / PSUR &amp; DSUR</span>
            <span class="count-badge ok">ES-PV-04</span>
        </div>
        <div class="tree-node ${currentPVTab === 'signals' ? 'selected' : ''}" onclick="switchPVTab('signals')">
            <span class="chevron">📡</span>
            <span>Signaux, PSE, DHPC &amp; PASS</span>
            <span class="count-badge warn">ES-PV-05</span>
        </div>
        <div class="tree-node ${currentPVTab === 'qppv' ? 'selected' : ''}" onclick="switchPVTab('qppv')">
            <span class="chevron">👤</span>
            <span>QPPV Algérie &amp; PSMF</span>
            <span class="count-badge ok">7 Sec / 9 Ann</span>
        </div>
        <div class="tree-node ${currentPVTab === 'zero' ? 'selected' : ''}" onclick="switchPVTab('zero')">
            <span class="chevron">📋</span>
            <span>Déclarations « Évènements Zéro »</span>
            <span class="count-badge ok">ES-PV-02</span>
        </div>
        <div style="margin:12px 8px; padding:10px; border-radius:8px; background:var(--bg-surface); border:1px solid var(--border-color); font-size:11px; color:var(--text-dim); line-height:1.45;">
            <strong style="color:var(--text-main);">Rétention Légale BPPV v2.0</strong><br>
            • PSMF : <strong>+5 ans</strong> post-arrêt<br>
            • Docs PV : <strong>+10 ans</strong> post-DE<br>
            • ICSRs : <strong>Permanent</strong> (annulation tracée)
        </div>
    `;
}

async function switchPVTab(tab) {
    currentPVTab = tab || 'icsr';
    renderPVTree();
    updatePVToolbar();
    if (currentPVTab === 'qppv') {
        await loadPVQPPVAndPSMFView();
    } else if (currentPVTab === 'zero') {
        await loadPVZeroReportsView();
    } else if (currentPVTab === 'rmp') {
        await loadPVRMPView();
    } else if (currentPVTab === 'psur') {
        await loadPVPSURView();
    } else if (currentPVTab === 'signals') {
        await loadPVSignalsView();
    } else {
        await loadPVICSRView();
    }
}

async function initPVDashboard() {
    updatePVToolbar();
    renderPVTree();
    await switchPVTab(currentPVTab || 'icsr');
}

function pvSLABadge(c) {
    const due = c.sla_due_at ? new Date(c.sla_due_at).toLocaleString('fr-FR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }) : '—';
    if (c.sla_status === 'SUBMITTED') return `<span class="badge-status ok">✅ Soumis CNPM</span>`;
    if (c.sla_status === 'NULLIFIED') return `<span class="badge-status" style="background:#64748b;color:#fff;">🚫 Annulé</span>`;
    if (c.sla_status === 'OVERDUE') return `<span class="badge-status req">🔴 SLA DÉPASSÉ (${due})</span>`;
    if (c.sla_status === 'WARNING') return `<span class="badge-status warn">🟠 Urgent (${due})</span>`;
    return `<span class="badge-status ok">🟢 Échéance ${due}</span>`;
}

async function loadPVICSRView() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.querySelector('#doc-table thead tr');
    const preview = document.getElementById('preview-body');
    if (typeof resetStandardTableContainer === 'function') resetStandardTableContainer();

    const [dashRes, icsrRes] = await Promise.all([
        fetch('/api/v1/pv/dashboard'),
        fetch('/api/v1/pv/icsr')
    ]);
    const dash = dashRes.ok ? await dashRes.json() : {};
    const icsrData = icsrRes.ok ? await icsrRes.json() : { cases: [] };
    pvCasesCache = icsrData.cases || [];

    const cntBadge = document.getElementById('pv-tree-icsr-count');
    if (cntBadge) cntBadge.textContent = String(pvCasesCache.length);

    if (thead) {
        thead.innerHTML = `
            <th>Cas ID / Circuit</th>
            <th>Patient (Loi 25-11)</th>
            <th>Médicament Suspect</th>
            <th>Effet Indésirable &amp; Gravité</th>
            <th>Échéance SLA BPPV v2.0</th>
            <th>Actions CNPM / E2B(R3)</th>
        `;
    }
    if (tbody) {
        if (pvCasesCache.length === 0) {
            tbody.innerHTML = `<tr><td colspan="6" style="text-align:center; padding:28px; color:var(--text-dim);">
                Aucun cas ICSR enregistré. Cliquez sur <strong>➕ Déclarer un ICSR</strong> pour saisir un cas conforme ICH-E2D / BPPV v2.0.
            </td></tr>`;
        } else {
            tbody.innerHTML = pvCasesCache.map(c => `
                <tr onclick="inspectPVICSR('${c.id}')" style="cursor:pointer;">
                    <td>
                        <strong>${escapeHTML(c.worldwide_case_id)}</strong><br>
                        <small style="color:var(--text-dim);">${escapeHTML(c.reporting_channel)}</small>
                    </td>
                    <td>
                        <code>${escapeHTML(c.patient_code_anon)}</code> (${escapeHTML(c.patient_sex)})<br>
                        <small style="color:var(--text-dim);">${escapeHTML(c.reporter_qualification)} ${c.reporter_wilaya ? '· ' + escapeHTML(c.reporter_wilaya) : ''}</small>
                    </td>
                    <td>
                        <strong>${escapeHTML(c.suspect_brand_name)}</strong>${c.is_biological ? ' <span class="badge-status warn">Biologique</span>' : ''}<br>
                        <small style="color:var(--text-dim);">Lot : ${escapeHTML(c.suspect_batch_number || '—')} · ${escapeHTML(c.oms_umc_score)}</small>
                    </td>
                    <td>
                        ${c.is_serious ? '<strong style="color:#dc2626;">⚠️ GRAVE</strong> — ' : ''}${escapeHTML(c.reaction_term)}<br>
                        <small style="color:var(--text-dim);">MedDRA v${escapeHTML(c.meddra_version)} ${c.meddra_pt_code ? '(' + escapeHTML(c.meddra_pt_code) + ')' : ''}</small>
                    </td>
                    <td>${pvSLABadge(c)}</td>
                    <td onclick="event.stopPropagation()" style="white-space:nowrap;">
                        <button class="btn-pill" onclick="window.open('/api/v1/pv/icsr/${c.id}/e2b-xml','_blank')" title="Exporter XML ICH E2B(R3) pour e-Reporting CNPM">📄 E2B(R3)</button>
                        ${c.status === 'brouillon' ? `<button class="btn-pill btn-primary" onclick="submitPVICSR('${c.id}')">📤 CNPM</button>` : ''}
                        ${c.status !== 'annule' ? `<button class="btn-pill" onclick="nullifyPVICSR('${c.id}')" title="Annulation motivée (conservation permanente)">🚫</button>` : ''}
                    </td>
                </tr>
            `).join('');
        }
        if (window.SanadUI && typeof window.SanadUI.syncTableLabels === 'function') {
            window.SanadUI.syncTableLabels();
        }
    }

    if (preview) {
        const alertsHtml = (dash.qppv_alerts || []).length > 0
            ? `<div style="margin-top:10px; padding:10px; border-radius:8px; background:#fef2f2; border:1px solid #fecaca; color:#991b1b; font-size:12px;">
                <strong>⚠️ Alertes Gouvernance QPPV :</strong>
                <ul style="margin:4px 0 0 16px; padding:0;">${(dash.qppv_alerts || []).map(a => `<li>${escapeHTML(a)}</li>`).join('')}</ul>
               </div>`
            : `<div style="margin-top:10px; padding:8px; border-radius:8px; background:#ecfdf5; border:1px solid #a7f3d0; color:#065f46; font-size:12px;">✅ Gouvernance QPPV conforme BPPV v2.0</div>`;
        preview.innerHTML = `
            <div style="padding:14px;">
                <h4 style="margin:0 0 10px 0;">🩺 Cockpit Pharmacovigilance (BPPV v2.0)</h4>
                <div class="mf-kpi-grid" style="margin-bottom:10px;">
                    <div class="kpi-card"><div class="kpi-val">${dash.total_icsr || 0}</div><div class="kpi-lbl">ICSRs Actifs</div></div>
                    <div class="kpi-card"><div class="kpi-val" style="color:#dc2626;">${dash.serious_icsr || 0}</div><div class="kpi-lbl">Cas Graves</div></div>
                    <div class="kpi-card"><div class="kpi-val" style="color:${(dash.overdue_sla || 0) > 0 ? '#dc2626' : '#059669'};">${dash.overdue_sla || 0}</div><div class="kpi-lbl">SLA Dépassés</div></div>
                    <div class="kpi-card"><div class="kpi-val" style="color:#0284c7;">${dash.submitted_cnpm || 0}</div><div class="kpi-lbl">Soumis CNPM</div></div>
                </div>
                <div style="font-size:12px; color:var(--text-dim); line-height:1.5;">
                    <strong>QPPV / RLPV :</strong> ${escapeHTML(dash.qppv_name || 'Non renseigné')}<br>
                    <strong>PSMF :</strong> v${escapeHTML(dash.psmf_version || '1.0')} (${escapeHTML(dash.psmf_status || 'brouillon')})<br>
                    <strong>Rétention :</strong> ${escapeHTML(dash.retention_rules || '')}
                </div>
                ${alertsHtml}
            </div>
        `;
    }
}

function inspectPVICSR(id) {
    const c = pvCasesCache.find(x => x.id === id);
    const preview = document.getElementById('preview-body');
    if (!c || !preview) return;
    preview.innerHTML = `
        <div style="padding:14px; font-size:12.5px; line-height:1.5;">
            <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:6px; margin-bottom:8px;">
                <strong>${escapeHTML(c.worldwide_case_id)}</strong>
                ${pvSLABadge(c)}
            </div>
            <div style="padding:8px; border-radius:6px; background:var(--bg-surface); border:1px solid var(--border-color); margin-bottom:10px;">
                <strong>Règle SLA :</strong> ${escapeHTML(c.sla_rule_label || '')}<br>
                <strong>Conservation :</strong> ${escapeHTML(c.retention_policy)} (BPPV v2.0)
                ${c.cnpm_ack_ref ? `<br><strong>Accusé CNPM :</strong> <code>${escapeHTML(c.cnpm_ack_ref)}</code>` : ''}
            </div>
            <p><strong>Patient (Anonymisé Loi 25-11) :</strong> <code>${escapeHTML(c.patient_code_anon)}</code> · Sexe: ${escapeHTML(c.patient_sex)} ${c.patient_age_value ? '· Âge: ' + c.patient_age_value + ' ' + escapeHTML(c.patient_age_unit) : ''}</p>
            <p><strong>Médicament :</strong> ${escapeHTML(c.suspect_brand_name)} (${escapeHTML(c.suspect_inn_dci || 'DCI N/A')}) · Lot: <strong>${escapeHTML(c.suspect_batch_number || '—')}</strong></p>
            <p><strong>Effet indésirable :</strong> ${escapeHTML(c.reaction_term)} (MedDRA v${escapeHTML(c.meddra_version)} ${escapeHTML(c.meddra_pt_code)})</p>
            <p><strong>Imputabilité :</strong> OMS-UMC = <strong>${escapeHTML(c.oms_umc_score)}</strong> ${c.french_method_score ? '· Méthode FR = ' + escapeHTML(c.french_method_score) : ''} ${c.oms_aefi_score ? '· OMS-AEFI = ' + escapeHTML(c.oms_aefi_score) : ''}</p>
            <p><strong>Narratif chronologique :</strong><br>${escapeHTML(c.narrative_chronological || '—')}</p>
            ${c.nullification_reason ? `<p style="color:#dc2626;"><strong>Motif d'annulation :</strong> ${escapeHTML(c.nullification_reason)}</p>` : ''}
            <div style="display:flex; gap:8px; flex-wrap:wrap; margin-top:10px;">
                <button class="btn-pill btn-primary" onclick="window.open('/api/v1/pv/icsr/${c.id}/e2b-xml','_blank')">📄 Télécharger XML ICH E2B(R3)</button>
            </div>
        </div>
    `;
}

async function submitPVICSR(id) {
    const ack = await showPromptModal(
        'Soumission e-Reporting CNPM / CIOMS',
        'Saisissez la référence d\'accusé de réception CNPM (ou laissez vide pour auto-génération) :',
        '',
        { icon: '📤', confirmText: 'Confirmer la soumission' }
    );
    if (ack === null) return;
    const res = await fetch(`/api/v1/pv/icsr/${id}/submit`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ cnpm_ack_ref: ack })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur soumission ICSR', 'error');
        return;
    }
    showToast(`✅ ICSR marqué transmis au CNPM (${data.cnpm_ack_ref})`, 'success');
    await loadPVICSRView();
}

async function nullifyPVICSR(id) {
    const reason = await showPromptModal(
        'Annulation d\'ICSR (Rétention Permanente BPPV v2.0)',
        'Les ICSRs ne peuvent jamais être supprimés physiquement. Saisissez le motif réglementaire d\'annulation (doublon, erreur de saisie, etc.) :',
        '',
        { icon: '🚫', confirmText: 'Annuler le cas (Nullification)' }
    );
    if (reason === null) return;
    const res = await fetch(`/api/v1/pv/icsr/${id}/nullify`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ reason })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur annulation ICSR', 'error');
        return;
    }
    showToast('🚫 ICSR annulé avec trace permanente', 'info');
    await loadPVICSRView();
}

function openNewPVICSRModal() {
    let modal = document.getElementById('modal-pv-icsr-new');
    if (modal) modal.remove();

    modal = document.createElement('div');
    modal.id = 'modal-pv-icsr-new';
    modal.className = 'modal-overlay open';
    modal.innerHTML = `
        <div class="modal" style="width:min(820px, 95vw); max-height:88dvh;">
            <div class="modal-header">
                <h3>🚨 Nouveau Cas ICSR — ICH-E2D / BPPV v2.0 (CNPM)</h3>
                <button class="btn-icon" onclick="closeModal('modal-pv-icsr-new')">✕</button>
            </div>
            <div class="modal-body" style="overflow-y:auto; display:flex; flex-direction:column; gap:12px;">
                <div style="padding:8px 10px; border-radius:6px; background:var(--bg-surface); border:1px solid var(--border-color); font-size:12px;">
                    <strong>🔒 Anonymisation Loi 18-07 / Loi 25-11 :</strong> Ne jamais saisir le nom complet du patient. Utilisez un code anonymisé (ex. <code>DZ-PAT-001</code>) ou <code>MSK</code>.
                </div>
                <div class="mf-grid-3">
                    <div>
                        <label>Circuit &amp; SLA Légal *</label>
                        <select id="pv-channel" style="width:100%; padding:8px;">
                            <option value="POST_AMM">Post-AMM Standard (15j / 90j CNPM)</option>
                            <option value="EUL_URGENCE">Urgence / EUL (24h / 7j / 15j)</option>
                            <option value="ESSAI_CLINIQUE_SUSAR">Essai Clinique SUSAR (CIOMS 7j+8j / 15j + MIPh ≤7j)</option>
                        </select>
                    </div>
                    <div>
                        <label>1. Code Patient Anonymisé *</label>
                        <input id="pv-pat-code" type="text" placeholder="DZ-PAT-001 ou MSK" value="MSK" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>Sexe / Âge (années)</label>
                        <div style="display:flex; gap:6px;">
                            <select id="pv-pat-sex" style="flex:1; padding:8px;"><option value="UNK">Inconnu</option><option value="M">M</option><option value="F">F</option></select>
                            <input id="pv-pat-age" type="number" step="0.5" placeholder="Âge" style="flex:1; padding:8px;">
                        </div>
                    </div>
                </div>
                <div class="mf-grid-3">
                    <div>
                        <label>2. Qualification Notificateur *</label>
                        <select id="pv-rep-qual" style="width:100%; padding:8px;">
                            <option value="Medecin">Médecin</option>
                            <option value="Pharmacien">Pharmacien</option>
                            <option value="Point_Focal_PV">Point Focal PV / CTR</option>
                            <option value="Patient">Patient</option>
                            <option value="Litterature">Littérature (Vancouver)</option>
                        </select>
                    </div>
                    <div>
                        <label>Wilaya</label>
                        <input id="pv-rep-wilaya" type="text" placeholder="ex: 16 - Alger" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>Réf. Littérature (Style Vancouver C.4.r.2)</label>
                        <input id="pv-lit-ref" type="text" placeholder="Optionnel" style="width:100%; padding:8px;">
                    </div>
                </div>
                <div class="mf-grid-3">
                    <div>
                        <label>3. Médicament Suspect (Nom Commercial) *</label>
                        <input id="pv-drug-brand" type="text" placeholder="ex: SANAD-MAB 100 mg" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>DCI / N° DE</label>
                        <input id="pv-drug-dci" type="text" placeholder="ex: Rituximab" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>N° de Lot (Obligatoire si Biologique)</label>
                        <input id="pv-drug-batch" type="text" placeholder="ex: LOT-BIO-2026-01" style="width:100%; padding:8px;">
                    </div>
                </div>
                <div style="display:flex; gap:14px; flex-wrap:wrap; font-size:12.5px;">
                    <label><input type="checkbox" id="pv-is-bio"> 🧬 Produit Biologique / Biosimilaire (Nom + Lot obligatoires)</label>
                    <label><input type="checkbox" id="pv-is-serious"> ⚠️ Cas GRAVE (ICH-E2D)</label>
                    <label><input type="checkbox" id="pv-ser-life"> 🔴 Décès / Pronostic vital</label>
                    <label><input type="checkbox" id="pv-ser-hosp"> 🏥 Hospitalisation</label>
                </div>
                <div class="mf-grid-3">
                    <div>
                        <label>4. Effet Indésirable (Terme) *</label>
                        <input id="pv-react-term" type="text" placeholder="ex: Choc anaphylactique" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>Code MedDRA PT (v27.1)</label>
                        <input id="pv-meddra-pt" type="text" placeholder="ex: 10002198" style="width:100%; padding:8px;">
                    </div>
                    <div>
                        <label>Imputabilité OMS-UMC / Méthode FR</label>
                        <div style="display:flex; gap:6px;">
                            <select id="pv-umc" style="flex:1; padding:8px;">
                                <option value="Probable">Probable</option>
                                <option value="Certain">Certain</option>
                                <option value="Possible">Possible</option>
                                <option value="Improbable">Improbable</option>
                                <option value="Inclassable">Inclassable</option>
                            </select>
                            <input id="pv-fr-score" type="text" placeholder="ex: I4 / C2S2" style="flex:1; padding:8px;">
                        </div>
                    </div>
                </div>
                <div>
                    <label>Narratif Chronologique (H.1) *</label>
                    <textarea id="pv-narrative" rows="3" placeholder="Chronologie détaillée : administration, délai d'apparition, évolution, déchallenge/réchallenge..." style="width:100%; padding:8px;"></textarea>
                </div>
            </div>
            <div class="modal-footer" style="padding:12px 16px; border-top:1px solid var(--border-color); display:flex; justify-content:flex-end; gap:8px;">
                <button class="btn-pill" onclick="closeModal('modal-pv-icsr-new')">Annuler</button>
                <button class="btn-pill btn-primary" onclick="submitNewPVICSR()">💾 Enregistrer ICSR &amp; Calculer SLA</button>
            </div>
        </div>
    `;
    document.body.appendChild(modal);
    if (typeof initModalWindowResizer === 'function') initModalWindowResizer(modal);
}

async function submitNewPVICSR() {
    const ageVal = parseFloat(document.getElementById('pv-pat-age')?.value);
    const payload = {
        reporting_channel: document.getElementById('pv-channel')?.value || 'POST_AMM',
        patient_code_anon: (document.getElementById('pv-pat-code')?.value || '').trim(),
        patient_sex: document.getElementById('pv-pat-sex')?.value || 'UNK',
        patient_age_value: Number.isFinite(ageVal) ? ageVal : null,
        patient_age_unit: 'a',
        reporter_qualification: document.getElementById('pv-rep-qual')?.value || 'Medecin',
        reporter_wilaya: (document.getElementById('pv-rep-wilaya')?.value || '').trim(),
        literature_vancouver_ref: (document.getElementById('pv-lit-ref')?.value || '').trim(),
        suspect_brand_name: (document.getElementById('pv-drug-brand')?.value || '').trim(),
        suspect_inn_dci: (document.getElementById('pv-drug-dci')?.value || '').trim(),
        suspect_batch_number: (document.getElementById('pv-drug-batch')?.value || '').trim(),
        is_biological: !!document.getElementById('pv-is-bio')?.checked,
        is_serious: !!document.getElementById('pv-is-serious')?.checked,
        serious_life_threatening: !!document.getElementById('pv-ser-life')?.checked,
        serious_hospitalization: !!document.getElementById('pv-ser-hosp')?.checked,
        reaction_term: (document.getElementById('pv-react-term')?.value || '').trim(),
        meddra_version: '27.1',
        meddra_pt_code: (document.getElementById('pv-meddra-pt')?.value || '').trim(),
        oms_umc_score: document.getElementById('pv-umc')?.value || 'Inclassable',
        french_method_score: (document.getElementById('pv-fr-score')?.value || '').trim(),
        narrative_chronological: (document.getElementById('pv-narrative')?.value || '').trim()
    };

    const res = await fetch('/api/v1/pv/icsr', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur enregistrement ICSR', 'error');
        return;
    }
    closeModal('modal-pv-icsr-new');
    showToast(`✅ Cas ${data.worldwide_case_id} enregistré — ${data.sla_rule_label}`, 'success');
    await loadPVICSRView();
}

async function loadPVQPPVAndPSMFView() {
    const container = document.getElementById('doc-tbody')?.closest('.table-container') || document.getElementById('explorer-main');
    const [qRes, pRes] = await Promise.all([fetch('/api/v1/pv/qppv'), fetch('/api/v1/pv/psmf')]);
    const q = qRes.ok ? await qRes.json() : {};
    const p = pRes.ok ? await pRes.json() : { sections: {}, annexes: {}, logbook: [] };
    const sec = p.sections || {};

    if (!container) return;
    container.innerHTML = `
        <div style="padding:14px; display:flex; flex-direction:column; gap:14px;">
            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <h4 style="margin:0 0 10px 0;">👤 Gouvernance QPPV / RLPV Algérie (BPPV v2.0)</h4>
                <div class="mf-grid-3">
                    <div><label>Nom &amp; Prénom QPPV</label><input id="pv-qppv-name" value="${escapeHTML(q.full_name || '')}" style="width:100%;padding:8px;"></div>
                    <div><label>Qualification</label><input id="pv-qppv-qual" value="${escapeHTML(q.qualification || 'Docteur en Pharmacie')}" style="width:100%;padding:8px;"></div>
                    <div><label>Tél. Astreinte 24h/24 *</label><input id="pv-qppv-phone" value="${escapeHTML(q.on_call_phone_24_7 || '')}" style="width:100%;padding:8px;"></div>
                </div>
                <div class="mf-grid-3" style="margin-top:8px;">
                    <div><label>Email QPPV</label><input id="pv-qppv-email" value="${escapeHTML(q.email || '')}" style="width:100%;padding:8px;"></div>
                    <div><label>Backup QPPV</label><input id="pv-qppv-backup" value="${escapeHTML(q.backup_qppv_name || '')}" style="width:100%;padding:8px;"></div>
                    <div><label>Utilisateurs e-Reporting CNPM (max 3, séparés par virgule)</label><input id="pv-qppv-users" value="${escapeHTML((q.cnpm_ereporting_users || []).join(', '))}" style="width:100%;padding:8px;"></div>
                </div>
                <div style="display:flex; gap:14px; flex-wrap:wrap; margin-top:10px; font-size:12.5px;">
                    <label><input type="checkbox" id="pv-qppv-dz" ${q.resides_in_algeria !== false ? 'checked' : ''}> Résidence en Algérie (obligatoire)</label>
                    <label><input type="checkbox" id="pv-qppv-multi" ${q.is_multinational ? 'checked' : ''}> Multinationale (temps plein obligatoire)</label>
                    <label><input type="checkbox" id="pv-qppv-ft" ${q.is_full_time !== false ? 'checked' : ''}> Temps plein</label>
                </div>
                <div style="margin-top:10px;"><button class="btn-pill btn-primary" onclick="savePVQPPVProfile()">💾 Enregistrer QPPV / RLPV</button></div>
            </div>

            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px; margin-bottom:10px;">
                    <h4 style="margin:0;">📘 Dossier Maître PSMF (7 Sections · 9 Annexes A–I · Logbook 5 ans)</h4>
                    <button class="btn-pill" onclick="window.open('/api/v1/pv/psmf/summary','_blank')">🖨️ Imprimer Résumé ANPP (ES-PV-03)</button>
                </div>
                <div class="mf-grid-3">
                    <div><label>Code PSMF</label><input id="pv-psmf-code" value="${escapeHTML(p.psmf_code || 'PSMF-DZ-001')}" style="width:100%;padding:8px;"></div>
                    <div><label>Version</label><input id="pv-psmf-ver" value="${escapeHTML(p.version_label || '1.0')}" style="width:100%;padding:8px;"></div>
                    <div>
                        <label>Périmètre (Dualité Multinationale)</label>
                        <select id="pv-psmf-scope" style="width:100%;padding:8px;">
                            <option value="NATIONAL_ALGERIE" ${p.scope_mode !== 'DUAL_GLOBAL_ALGERIE' ? 'selected' : ''}>PSMF National Algérie</option>
                            <option value="DUAL_GLOBAL_ALGERIE" ${p.scope_mode === 'DUAL_GLOBAL_ALGERIE' ? 'selected' : ''}>Dual (PSMF Global + National Algérie)</option>
                        </select>
                    </div>
                </div>
                <div style="margin-top:8px;">
                    <label>Résumé Officiel PSMF (Base Nationale ANPP)</label>
                    <textarea id="pv-psmf-summary" rows="2" style="width:100%;padding:8px;">${escapeHTML(p.anpp_summary_text || '')}</textarea>
                </div>
                <div class="mf-grid-2" style="margin-top:8px;">
                    <div><label>Section 1 — QPPV / RLPV</label><textarea id="pv-psmf-s1" rows="2" style="width:100%;padding:8px;">${escapeHTML(sec.S1 || '')}</textarea></div>
                    <div><label>Section 5 — Processus PV &amp; SOP</label><textarea id="pv-psmf-s5" rows="2" style="width:100%;padding:8px;">${escapeHTML(sec.S5 || '')}</textarea></div>
                </div>
                <div class="mf-grid-2" style="margin-top:8px;">
                    <div><label>Motif de mise à jour (inscrit au Logbook 5 ans)</label><input id="pv-psmf-reason" placeholder="ex: Revue annuelle BPPV v2.0" style="width:100%;padding:8px;"></div>
                    <div style="display:flex; align-items:flex-end;"><button class="btn-pill btn-primary" onclick="savePVPSMF()">💾 Enregistrer PSMF &amp; Journaliser Logbook</button></div>
                </div>
                ${(p.logbook || []).length > 0 ? `
                    <div style="margin-top:12px; font-size:12px;">
                        <strong>📜 Logbook PSMF (5 ans) :</strong>
                        ${(p.logbook || []).slice(0, 5).map(l => `<div style="padding:4px 0; border-bottom:1px dashed var(--border-color);"><strong>v${escapeHTML(l.version_label)}</strong> — ${escapeHTML(l.change_summary)} <small style="color:var(--text-dim);">(${escapeHTML(l.changed_by_name)})</small></div>`).join('')}
                    </div>
                ` : ''}
            </div>
        </div>
    `;
}

async function savePVQPPVProfile() {
    const users = (document.getElementById('pv-qppv-users')?.value || '').split(',').map(s => s.trim()).filter(Boolean);
    const res = await fetch('/api/v1/pv/qppv', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            full_name: (document.getElementById('pv-qppv-name')?.value || '').trim(),
            qualification: (document.getElementById('pv-qppv-qual')?.value || '').trim(),
            on_call_phone_24_7: (document.getElementById('pv-qppv-phone')?.value || '').trim(),
            email: (document.getElementById('pv-qppv-email')?.value || '').trim(),
            backup_qppv_name: (document.getElementById('pv-qppv-backup')?.value || '').trim(),
            cnpm_ereporting_users: users,
            resides_in_algeria: !!document.getElementById('pv-qppv-dz')?.checked,
            is_multinational: !!document.getElementById('pv-qppv-multi')?.checked,
            is_full_time: !!document.getElementById('pv-qppv-ft')?.checked,
            experience_years: 2.0,
            performance_target_pct: 90.0
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur enregistrement QPPV', 'error');
        return;
    }
    showToast('✅ Fiche QPPV / RLPV Algérie enregistrée', 'success');
    await loadPVQPPVAndPSMFView();
}

async function savePVPSMF() {
    const res = await fetch('/api/v1/pv/psmf', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            psmf_code: (document.getElementById('pv-psmf-code')?.value || '').trim(),
            version_label: (document.getElementById('pv-psmf-ver')?.value || '').trim(),
            scope_mode: document.getElementById('pv-psmf-scope')?.value || 'NATIONAL_ALGERIE',
            status: 'en_vigueur',
            anpp_summary_text: (document.getElementById('pv-psmf-summary')?.value || '').trim(),
            sections: {
                S1: (document.getElementById('pv-psmf-s1')?.value || '').trim(),
                S5: (document.getElementById('pv-psmf-s5')?.value || '').trim()
            },
            annexes: { A: 'QPPV Algérie & Backup', I: 'Logbook 5 ans actif' },
            change_section: 'PSMF Complet',
            change_summary: (document.getElementById('pv-psmf-reason')?.value || '').trim() || 'Mise à jour PSMF',
            change_reason: (document.getElementById('pv-psmf-reason')?.value || '').trim()
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur enregistrement PSMF', 'error');
        return;
    }
    showToast('✅ PSMF enregistré et journalisé dans le Logbook 5 ans', 'success');
    await loadPVQPPVAndPSMFView();
}

async function loadPVZeroReportsView() {
    const container = document.getElementById('doc-tbody')?.closest('.table-container') || document.getElementById('explorer-main');
    const res = await fetch('/api/v1/pv/zero-reports');
    const data = res.ok ? await res.json() : { reports: [] };
    const now = new Date();
    const curQ = Math.floor(now.getMonth() / 3) + 1;
    if (!container) return;
    container.innerHTML = `
        <div style="padding:14px; display:flex; flex-direction:column; gap:14px;">
            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <h4 style="margin:0 0 10px 0;">📋 Nouvelle Déclaration Trimestrielle « Évènements Zéro » / Réconciliation CNPM (ES-PV-02)</h4>
                <div class="mf-grid-3">
                    <div><label>Année</label><input id="pv-zr-year" type="number" value="${now.getFullYear()}" style="width:100%;padding:8px;"></div>
                    <div>
                        <label>Trimestre</label>
                        <select id="pv-zr-quarter" style="width:100%;padding:8px;">
                            <option value="1" ${curQ === 1 ? 'selected' : ''}>T1 (Jan – Mar)</option>
                            <option value="2" ${curQ === 2 ? 'selected' : ''}>T2 (Avr – Juin)</option>
                            <option value="3" ${curQ === 3 ? 'selected' : ''}>T3 (Juil – Sep)</option>
                            <option value="4" ${curQ === 4 ? 'selected' : ''}>T4 (Oct – Déc)</option>
                        </select>
                    </div>
                    <div><label>Notes de Réconciliation PV</label><input id="pv-zr-notes" placeholder="ex: Aucun cas grave ni non grave reçu sur la période" style="width:100%;padding:8px;"></div>
                </div>
                <div style="margin-top:10px;"><button class="btn-pill btn-primary" onclick="submitPVZeroReport()">✅ Générer &amp; Soumettre ES-PV-02</button></div>
            </div>
            <div class="table-scroll-x">
                <table class="data-table">
                    <thead><tr><th>Période</th><th>ICSRs Comptabilisés</th><th>Notes de Réconciliation</th><th>Soumis par</th><th>État ES-PV-02</th></tr></thead>
                    <tbody>
                        ${(data.reports || []).length === 0
                            ? '<tr><td colspan="5" style="text-align:center;color:var(--text-dim);">Aucune déclaration trimestrielle enregistrée.</td></tr>'
                            : (data.reports || []).map(z => `
                                <tr>
                                    <td><strong>T${z.report_quarter} / ${z.report_year}</strong></td>
                                    <td>${z.icsr_count_in_period} cas</td>
                                    <td>${escapeHTML(z.reconciliation_notes || '—')}</td>
                                    <td>${escapeHTML(z.submitted_by_name)}</td>
                                    <td><button class="btn-pill" onclick="window.open('/api/v1/pv/zero-reports/${z.id}/print','_blank')">🖨️ ES-PV-02</button></td>
                                </tr>
                            `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function submitPVZeroReport() {
    const res = await fetch('/api/v1/pv/zero-reports', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            report_year: parseInt(document.getElementById('pv-zr-year')?.value || '2026', 10),
            report_quarter: parseInt(document.getElementById('pv-zr-quarter')?.value || '1', 10),
            reconciliation_notes: (document.getElementById('pv-zr-notes')?.value || '').trim()
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur déclaration trimestrielle', 'error');
        return;
    }
    showToast(`✅ Déclaration T${data.report_quarter}/${data.report_year} enregistrée (${data.icsr_count_in_period} cas)`, 'success');
    window.open(`/api/v1/pv/zero-reports/${data.id}/print`, '_blank');
    await loadPVZeroReportsView();
}

// --- LOT 2 : PGR / MMR / PPG / Triangle Noir ▼ ---
async function loadPVRMPView() {
    const container = document.getElementById('doc-tbody')?.closest('.table-container') || document.getElementById('explorer-main');
    const res = await fetch('/api/v1/pv/rmp');
    const data = res.ok ? await res.json() : { rmps: [] };
    if (!container) return;
    container.innerHTML = `
        <div style="padding:14px; display:flex; flex-direction:column; gap:14px;">
            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <h4 style="margin:0 0 10px 0;">🛡️ Nouveau PGR (7 Parties / 3 Modèles CNPM), MMR / PPG &amp; Triangle Noir (▼)</h4>
                <div class="mf-grid-3">
                    <div><label>Spécialité *</label><input id="pv-rmp-prod" placeholder="ex: SANAD-TERATOGENE 10mg" style="width:100%;padding:8px;"></div>
                    <div><label>DCI / N° DE</label><input id="pv-rmp-dci" placeholder="ex: Isotrétinoïne" style="width:100%;padding:8px;"></div>
                    <div>
                        <label>Modèle CNPM (BPPV v2.0)</label>
                        <select id="pv-rmp-model" style="width:100%;padding:8px;">
                            <option value="PRESENTATION_ALGERIENNE">Présentation Algérienne d'un PGR UE/Mondial</option>
                            <option value="FORMAT_INTEGRE">PGR Format Intégré (7 Parties)</option>
                            <option value="GENERIQUE_ABREGE">PGR Générique Format Abrégé</option>
                            <option value="JUSTIFICATION_ABSENCE">Justification d'absence de PGR</option>
                        </select>
                    </div>
                </div>
                <div style="display:flex; gap:14px; flex-wrap:wrap; margin-top:10px; font-size:12.5px;">
                    <label><input type="checkbox" id="pv-rmp-mmr"> 📚 MMRs (Matériel éducatif AR+FR ≥ 60j CNPM)</label>
                    <label><input type="checkbox" id="pv-rmp-ppg"> 🤰 PPG (Prescription ≤ 30j &amp; Registre +3 mois)</label>
                    <label><input type="checkbox" id="pv-rmp-bt"> ▼ Triangle Noir Inversé (Surveillance 5 ans post-01/07/2025)</label>
                </div>
                <div class="mf-grid-3" style="margin-top:8px;">
                    <div><label>Date Dépôt MMR CNPM</label><input id="pv-rmp-dep" type="date" style="width:100%;padding:8px;"></div>
                    <div><label>Date Diffusion Prévue MMR (≥ +60j)</label><input id="pv-rmp-diff" type="date" style="width:100%;padding:8px;"></div>
                    <div style="display:flex; align-items:flex-end;"><button class="btn-pill btn-primary" onclick="submitPVRMP()">💾 Enregistrer PGR</button></div>
                </div>
            </div>
            <div class="table-scroll-x">
                <table class="data-table">
                    <thead><tr><th>Code PGR</th><th>Produit</th><th>Modèle CNPM</th><th>MMRs / PPG</th><th>Triangle Noir ▼</th><th>Statut</th></tr></thead>
                    <tbody>
                        ${(data.rmps || []).length === 0 ? '<tr><td colspan="6" style="text-align:center;color:var(--text-dim);">Aucun PGR enregistré.</td></tr>' :
                        (data.rmps || []).map(x => `<tr>
                            <td><strong>${escapeHTML(x.rmp_code)}</strong></td>
                            <td>${escapeHTML(x.product_name)}<br><small style="color:var(--text-dim);">${escapeHTML(x.inn_dci || '')}</small></td>
                            <td>${escapeHTML(x.cnpm_model_type)}</td>
                            <td>${x.has_mmrs ? '📚 MMRs AR+FR ' : ''}${x.has_ppg ? `🤰 PPG (≤${x.ppg_max_prescription_days}j/+${x.ppg_pregnancy_followup_months}m)` : '—'}</td>
                            <td>${x.is_black_triangle ? `<strong>▼ Actif</strong> (jusqu'au ${escapeHTML(x.black_triangle_end_date || '—')})` : '—'}</td>
                            <td><span class="badge-status ok">${escapeHTML(x.status)}</span></td>
                        </tr>`).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function submitPVRMP() {
    const res = await fetch('/api/v1/pv/rmp', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            product_name: (document.getElementById('pv-rmp-prod')?.value || '').trim(),
            inn_dci: (document.getElementById('pv-rmp-dci')?.value || '').trim(),
            cnpm_model_type: document.getElementById('pv-rmp-model')?.value || 'PRESENTATION_ALGERIENNE',
            has_mmrs: !!document.getElementById('pv-rmp-mmr')?.checked,
            mmr_bilingual_ar_fr: true,
            mmr_cnpm_deposit_date: document.getElementById('pv-rmp-dep')?.value || null,
            mmr_planned_diff_date: document.getElementById('pv-rmp-diff')?.value || null,
            has_ppg: !!document.getElementById('pv-rmp-ppg')?.checked,
            ppg_max_prescription_days: 30,
            ppg_pregnancy_followup_months: 3,
            is_black_triangle: !!document.getElementById('pv-rmp-bt')?.checked
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) { showToast(data.error || 'Erreur PGR', 'error'); return; }
    showToast(`✅ PGR ${data.rmp_code} enregistré`, 'success');
    await loadPVRMPView();
}

// --- LOT 2 : PBRER / PSUR & DSUR (ES-PV-04) ---
async function loadPVPSURView() {
    const container = document.getElementById('doc-tbody')?.closest('.table-container') || document.getElementById('explorer-main');
    const res = await fetch('/api/v1/pv/psur');
    const data = res.ok ? await res.json() : { psurs: [] };
    if (!container) return;
    container.innerHTML = `
        <div style="padding:14px; display:flex; flex-direction:column; gap:14px;">
            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <h4 style="margin:0 0 10px 0;">📅 Planifier PBRER / PSUR (ICH-E2C(R2) — 20 sections + Annexe Algérie) ou DSUR (MIPh)</h4>
                <div class="mf-grid-3">
                    <div>
                        <label>Type de Rapport</label>
                        <select id="pv-psur-kind" style="width:100%;padding:8px;">
                            <option value="PBRER_PSUR">PBRER / PSUR (ANPP / CNPM)</option>
                            <option value="DSUR_MIPH">DSUR Annuel Essais Cliniques (MIPh)</option>
                        </select>
                    </div>
                    <div><label>Spécialité *</label><input id="pv-psur-prod" placeholder="ex: SANAD-CARDIO 50mg" style="width:100%;padding:8px;"></div>
                    <div><label>Date DLP (Data Lock Point) *</label><input id="pv-psur-dlp" type="date" style="width:100%;padding:8px;"></div>
                </div>
                <div class="mf-grid-3" style="margin-top:8px;">
                    <div>
                        <label>Intervalle (Calcul Auto +70j / +90j)</label>
                        <select id="pv-psur-int" style="width:100%;padding:8px;">
                            <option value="6">6 mois (Semestriel 2 ans → DLP + 70j)</option>
                            <option value="12">12 mois (Annuel 2 ans → DLP + 70j)</option>
                            <option value="36">36 mois (Triennal → DLP + 90j)</option>
                        </select>
                    </div>
                    <div style="display:flex; align-items:center;"><label><input type="checkbox" id="pv-psur-dz" checked> Annexe Nationale Algérie incluse</label></div>
                    <div style="display:flex; align-items:flex-end;"><button class="btn-pill btn-primary" onclick="submitPVPSUR()">💾 Créer &amp; Calculer Échéance</button></div>
                </div>
            </div>
            <div class="table-scroll-x">
                <table class="data-table">
                    <thead><tr><th>Type</th><th>Produit</th><th>DLP</th><th>Échéance Dépôt</th><th>Annexe Algérie</th><th>ES-PV-04</th></tr></thead>
                    <tbody>
                        ${(data.psurs || []).length === 0 ? '<tr><td colspan="6" style="text-align:center;color:var(--text-dim);">Aucun PBRER/PSUR planifié.</td></tr>' :
                        (data.psurs || []).map(x => `<tr>
                            <td><strong>${escapeHTML(x.report_kind)}</strong></td>
                            <td>${escapeHTML(x.product_name)} (${x.interval_months}m)</td>
                            <td>${escapeHTML(x.dlp_date)}</td>
                            <td><strong>${escapeHTML(x.submission_due_date)}</strong></td>
                            <td>${x.algeria_annex_completed ? '✅ Complète' : '⏳ En cours'}</td>
                            <td><button class="btn-pill" onclick="window.open('/api/v1/pv/psur/${x.id}/print','_blank')">🖨️ ES-PV-04</button></td>
                        </tr>`).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function submitPVPSUR() {
    const res = await fetch('/api/v1/pv/psur', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            report_kind: document.getElementById('pv-psur-kind')?.value || 'PBRER_PSUR',
            product_name: (document.getElementById('pv-psur-prod')?.value || '').trim(),
            dlp_date: document.getElementById('pv-psur-dlp')?.value || '',
            interval_months: parseInt(document.getElementById('pv-psur-int')?.value || '6', 10),
            algeria_annex_completed: !!document.getElementById('pv-psur-dz')?.checked,
            sections_completed_count: 20
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) { showToast(data.error || 'Erreur PSUR', 'error'); return; }
    showToast(`✅ Rapport planifié — Échéance légale : ${data.submission_due_date}`, 'success');
    await loadPVPSURView();
}

// --- LOT 2 : Signaux (<=45j), PSE (<=5j ouvrables), DHPC AR+FR (ES-PV-05), PASS & Audits ---
async function loadPVSignalsView() {
    const container = document.getElementById('doc-tbody')?.closest('.table-container') || document.getElementById('explorer-main');
    const res = await fetch('/api/v1/pv/signals');
    const data = res.ok ? await res.json() : { items: [] };
    if (!container) return;
    container.innerHTML = `
        <div style="padding:14px; display:flex; flex-direction:column; gap:14px;">
            <div style="padding:14px; border-radius:10px; border:1px solid var(--border-color); background:var(--bg-surface);">
                <h4 style="margin:0 0 10px 0;">📡 Signaux (≤45j), PSE/ESI (≤5j ouvrables), DHPC Bilingue AR+FR (ES-PV-05), PASS &amp; Audits PV</h4>
                <div class="mf-grid-3">
                    <div>
                        <label>Catégorie BPPV v2.0</label>
                        <select id="pv-sig-type" style="width:100%;padding:8px;">
                            <option value="SIGNAL">Signal de Sécurité (≤ 45j calendaires)</option>
                            <option value="PSE_ESI">Problème de Sécurité Émergent — PSE/ESI (≤ 5j ouvrables)</option>
                            <option value="DHPC">DHPC — Communication Bilingue AR+FR (ES-PV-05)</option>
                            <option value="PASS_STUDY">Étude PASS (Protocole 13 pts, rapport ≤ 12 mois)</option>
                            <option value="PV_AUDIT">Audit PV (Stratégique / Tactique / Opérationnel)</option>
                        </select>
                    </div>
                    <div><label>Produit *</label><input id="pv-sig-prod" placeholder="ex: SANAD-MAB 100mg" style="width:100%;padding:8px;"></div>
                    <div><label>Intitulé *</label><input id="pv-sig-title" placeholder="ex: Risque d'hépatotoxicité sévère" style="width:100%;padding:8px;"></div>
                </div>
                <div class="mf-grid-2" style="margin-top:8px;">
                    <div><label>Texte DHPC Français (obligatoire si DHPC)</label><textarea id="pv-sig-fr" rows="2" style="width:100%;padding:8px;"></textarea></div>
                    <div><label>النص العربي للـ DHPC (إجباري)</label><textarea id="pv-sig-ar" rows="2" dir="rtl" style="width:100%;padding:8px;"></textarea></div>
                </div>
                <div style="margin-top:10px;"><button class="btn-pill btn-primary" onclick="submitPVSignal()">💾 Enregistrer &amp; Calculer Délai Légal</button></div>
            </div>
            <div class="table-scroll-x">
                <table class="data-table">
                    <thead><tr><th>Réf / Type</th><th>Produit &amp; Intitulé</th><th>Date</th><th>Échéance Légale</th><th>Action</th></tr></thead>
                    <tbody>
                        ${(data.items || []).length === 0 ? '<tr><td colspan="5" style="text-align:center;color:var(--text-dim);">Aucun signal, PSE, DHPC ou étude PASS enregistré.</td></tr>' :
                        (data.items || []).map(x => `<tr>
                            <td><strong>${escapeHTML(x.ref_code)}</strong><br><small>${escapeHTML(x.record_type)}</small></td>
                            <td><strong>${escapeHTML(x.product_name)}</strong> — ${escapeHTML(x.title)}</td>
                            <td>${escapeHTML(x.event_date)}</td>
                            <td><strong>${escapeHTML(x.due_date || '—')}</strong></td>
                            <td>${x.record_type === 'DHPC' ? `<button class="btn-pill" onclick="window.open('/api/v1/pv/signals/${x.id}/dhpc-print','_blank')">🖨️ ES-PV-05 AR+FR</button>` : `<span class="badge-status ok">${escapeHTML(x.status)}</span>`}</td>
                        </tr>`).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function submitPVSignal() {
    const res = await fetch('/api/v1/pv/signals', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            record_type: document.getElementById('pv-sig-type')?.value || 'SIGNAL',
            product_name: (document.getElementById('pv-sig-prod')?.value || '').trim(),
            title: (document.getElementById('pv-sig-title')?.value || '').trim(),
            detection_method: 'ROR',
            dhpc_text_fr: (document.getElementById('pv-sig-fr')?.value || '').trim(),
            dhpc_text_ar: (document.getElementById('pv-sig-ar')?.value || '').trim()
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) { showToast(data.error || 'Erreur enregistrement', 'error'); return; }
    showToast(`✅ ${data.ref_code} enregistré${data.due_date ? ' — Échéance : ' + data.due_date : ''}`, 'success');
    await loadPVSignalsView();
}

window.submitPVRMP = submitPVRMP;
window.submitPVPSUR = submitPVPSUR;
window.submitPVSignal = submitPVSignal;

window.initPVDashboard = initPVDashboard;
window.switchPVTab = switchPVTab;
window.updatePVToolbar = updatePVToolbar;
window.renderPVTree = renderPVTree;
window.openNewPVICSRModal = openNewPVICSRModal;
window.submitNewPVICSR = submitNewPVICSR;
window.inspectPVICSR = inspectPVICSR;
window.submitPVICSR = submitPVICSR;
window.nullifyPVICSR = nullifyPVICSR;
window.savePVQPPVProfile = savePVQPPVProfile;
window.savePVPSMF = savePVPSMF;
window.submitPVZeroReport = submitPVZeroReport;

// ============================================================================
// MODULE DISPOSITIFS MÉDICAUX (DDM) — JALON 2.6
// Homologation Approfondie 6 Sections, Recevabilité 13 Points & Régularisation
// Modifications Post-Homologation & Avenants (Décret 20-324 Art. 22-25)
// Conforme au Décret exécutif n° 20-324 du 22/11/2020 et Arrêté du 10/05/2021
// ============================================================================

let currentDMTab = 'homologation'; // 'homologation', 'regularization' ou 'modifications'
let dmDevicesList = [];
let dmRegularizationsList = [];
let dmRegularizationStats = null;
let dmModificationsList = [];
let dmModificationStats = null;
let dmModFilterType = 'all';
let dmCategoriesList = [];
let dmFilterClass = 'all';
let dmRegFilterStatus = 'all';
let activeDMForEdit = null;
let activeDMEval = null;

// Initialisation du tableau de bord DM
async function initDMDashboard() {
    updateDMToolbar();
    if (currentDMTab === 'homologation') {
        await loadDMDevices();
    } else if (currentDMTab === 'regularization') {
        await loadDMRegularizations();
    } else if (currentDMTab === 'iso13485') {
        await loadDMISO13485Dashboard();
    } else {
        await loadDMModifications();
    }
}

// Mise à jour de la barre d'outils contextuelle
function updateDMToolbar() {
    const tb = document.getElementById("main-toolbar") || document.getElementById("toolbar-actions");
    if (!tb) return;

    const tabsHtml = `
        <div style="display:flex; align-items:center; gap:8px; flex-shrink:0;">
            <button class="btn-pill ${currentDMTab === 'homologation' ? 'active' : ''}" onclick="switchDMTab('homologation')">🩺 Portefeuille (6 Sections)</button>
            <button class="btn-pill ${currentDMTab === 'regularization' ? 'active' : ''}" onclick="switchDMTab('regularization')">⏱️ Mesures Transitoires</button>
            <button class="btn-pill ${currentDMTab === 'modifications' ? 'active' : ''}" onclick="switchDMTab('modifications')">🔄 Modifications Post-Homol.</button>
            <button class="btn-pill ${currentDMTab === 'iso13485' ? 'active' : ''}" onclick="switchDMTab('iso13485')">🛡️ SMQ ISO 13485:2016</button>
        </div>
    `;

    if (currentDMTab === 'homologation') {
        tb.innerHTML = `
            ${tabsHtml}
            <div style="margin-left:auto; display:flex; gap:8px; align-items:center; flex-shrink:0;">
                <button class="btn-pill" data-perm="REF_EDIT" style="background:var(--accent-blue); color:white; border:none;" onclick="openNewDMModal()">➕ Nouveau DM</button>
                <button class="btn-pill" onclick="loadDMDevices()">🔄 Actualiser</button>
                <button class="btn-pill" onclick="togglePreviewPane()">👁️ Volet Aperçu (Alt+P)</button>
            </div>
        `;
    } else if (currentDMTab === 'regularization') {
        tb.innerHTML = `
            ${tabsHtml}
            <div style="margin-left:auto; display:flex; gap:8px; align-items:center; flex-shrink:0;">
                <button class="btn-pill" data-perm="REF_EDIT" style="background:#059669; color:white; border:none;" onclick="openNewDMRegularizationModal()">➕ Nouveau Suivi Régularisation</button>
                <button class="btn-pill" style="background:#0284c7; color:white; border:none;" onclick="exportDMCanevasXLSX()">📊 Exporter Canevas Dérogatoire (.xlsx)</button>
                <button class="btn-pill" onclick="loadDMRegularizations()">🔄 Actualiser</button>
            </div>
        `;
    } else if (currentDMTab === 'iso13485') {
        tb.innerHTML = `
            ${tabsHtml}
            <div style="margin-left:auto; display:flex; gap:8px; align-items:center; flex-shrink:0;">
                <button class="btn-pill" onclick="loadDMISO13485Dashboard()">🔄 Actualiser SMQ</button>
            </div>
        `;
    } else {
        tb.innerHTML = `
            ${tabsHtml}
            <div style="margin-left:auto; display:flex; gap:8px; align-items:center; flex-shrink:0;">
                <button class="btn-pill" data-perm="REF_EDIT" style="background:var(--accent-blue); color:white; border:none;" onclick="openNewDMModificationModal()">➕ Nouvelle Modification DM</button>
                <button class="btn-pill" onclick="loadDMModifications()">🔄 Actualiser</button>
            </div>
        `;
    }
}

function switchDMTab(tab) {
    currentDMTab = tab;
    updateDMToolbar();
    if (tab === 'homologation') {
        loadDMDevices();
    } else if (tab === 'regularization') {
        loadDMRegularizations();
    } else if (tab === 'iso13485') {
        loadDMISO13485Dashboard();
    } else {
        loadDMModifications();
    }
}

// ============================================================================
// 1. VOLET A : PORTEFEUILLE DM & HOMOLOGATION 6 SECTIONS
// ============================================================================

async function loadDMDevices() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    container.innerHTML = `
        <div style="padding:40px; text-align:center; color:var(--text-muted);">
            <div class="spinner" style="margin-bottom:12px;"></div>
            Chargement des dispositifs médicaux et dossiers d'homologation DDM...
        </div>
    `;

    try {
        const resp = await fetch('/api/v1/medical-devices');
        if (!resp.ok) throw new Error("Erreur HTTP " + resp.status);
        const data = await resp.json();
        dmDevicesList = data.medical_devices || data.devices || [];
        renderDMDevicesTable();
    } catch (err) {
        container.innerHTML = `
            <div style="padding:20px; color:var(--accent-red); background:rgba(239,68,68,0.1); border-radius:6px; margin:16px;">
                ⚠️ Impossible de charger les dispositifs médicaux : ${err.message}
            </div>
        `;
    }
}

function renderDMDevicesTable() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    let filtered = dmDevicesList;
    if (dmFilterClass !== 'all') {
        filtered = dmDevicesList.filter(d => (d.dm_class || '').toLowerCase() === dmFilterClass.toLowerCase());
    }

    let html = `
        <div style="padding:16px 20px; border-bottom:1px solid var(--border-color); background:var(--bg-surface); display:flex; justify-content:space-between; align-items:center;">
            <div>
                <h2 style="font-size:14px; font-weight:800; color:var(--text-main); margin:0; display:flex; align-items:center; gap:8px;">
                    <span>🩺</span> Direction des Dispositifs Médicaux (DDM) — Homologation Approfondie
                    <span class="status-tag" style="background:#059669; color:white; font-size:10px;">Décret exécutif 20-324 & Arrêté 10 mai 2021</span>
                </h2>
                <div style="font-size:11px; color:var(--text-muted); margin-top:3px;">
                    Formulaire 6 sections (ES-REG-02-DM) & Grille de recevabilité en 13 points (ES-REG-03-DM)
                </div>
            </div>
            <div style="display:flex; gap:6px; flex-shrink:0; overflow-x:auto;">
                <button class="btn-pill ${dmFilterClass === 'all' ? 'active' : ''}" onclick="filterDMClass('all')">Tous (${dmDevicesList.length})</button>
                <button class="btn-pill ${dmFilterClass === 'I' ? 'active' : ''}" onclick="filterDMClass('I')">Classe I</button>
                <button class="btn-pill ${dmFilterClass === 'IIa' ? 'active' : ''}" onclick="filterDMClass('IIa')">Classe IIa</button>
                <button class="btn-pill ${dmFilterClass === 'IIb' ? 'active' : ''}" onclick="filterDMClass('IIb')">Classe IIb</button>
                <button class="btn-pill ${dmFilterClass === 'III' ? 'active' : ''}" onclick="filterDMClass('III')">Classe III</button>
                <button class="btn-pill btn-primary" onclick="openDCEWorkbenchModal()" title="Calculateur Fr-DCE02-F/V01, Référentiel LCQ, Checklist 1er Lot vs Routine & Bordereau ES-REG-05">🧪 Atelier DCE</button>
            </div>
        </div>

        <div style="overflow-x:auto; padding:12px 16px;">
            <table class="dense-table" style="width:100%; min-width:850px; font-size:11.5px;">
                <thead>
                    <tr>
                        <th style="width:25%;">Dispositif Médical</th>
                        <th class="col-hide-lg" style="width:12%;">Réf. Fabricant</th>
                        <th style="width:11%;">Classe</th>
                        <th style="width:13%;">Régime &amp; Origine</th>
                        <th class="col-hide-xl" style="width:11%;">Stérilité</th>
                        <th style="width:11%;">Statut</th>
                        <th style="width:17%; text-align:right;">Actions Réglementaires</th>
                    </tr>
                </thead>
                <tbody>
    `;

    if (filtered.length === 0) {
        html += `
            <tr>
                <td colspan="7" style="text-align:center; padding:30px; color:var(--text-muted);">
                    Aucun dispositif médical trouvé pour ce filtre.
                </td>
            </tr>
        `;
    } else {
        filtered.forEach(d => {
            const isSterile = d.is_sterile ? `<span style="color:#059669; font-weight:700;">✓ Stérile</span> (${escapeHTML(d.sterilization_method || 'ETO')})` : `<span style="color:var(--text-muted);">Non stérile</span>`;
            const isLocal = (d.origin_type || '').includes('local');
            const originTag = isLocal ? 
                `<span class="status-tag" style="background:#0284c7; color:white;">🏭 Fabrication Locale</span>` : 
                `<span class="status-tag" style="background:#64748b; color:white;">🚢 Importé (${escapeHTML(d.legal_manufacturer_country || 'DE')})</span>`;

            html += `
                <tr>
                    <td>
                        <strong style="color:var(--text-main); font-size:12px;">${escapeHTML(d.commercial_name_fr || 'Sans nom')}</strong>
                        <div style="font-size:10px; color:var(--text-muted); font-family:'Traditional Arabic', Tahoma;">${escapeHTML(d.commercial_name_ar || '')}</div>
                        <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">GMDN: <code>${escapeHTML(d.gmdn_code || '34978')}</code></div>
                    </td>
                    <td class="col-hide-lg"><code>${escapeHTML(d.manufacturer_reference || 'N/A')}</code></td>
                    <td><span class="status-tag" style="background:#0f3b60; color:white; font-weight:bold;">Classe ${escapeHTML(d.dm_class || 'IIa')}</span></td>
                    <td>${originTag}</td>
                    <td class="col-hide-xl">${isSterile}</td>
                    <td><span class="status-tag status-ok">En Enregistrement</span></td>
                    <td style="text-align:right; white-space:nowrap;">
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px; margin-right:4px;" onclick="openDMHomologationModal('${d.id}')" title="Éditer et vérifier les 6 sections techniques">📋 6 Sections</button>
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px; margin-right:4px;" onclick="openDMRecevabiliteModal('${d.id}')" title="Grille des 13 points de recevabilité et signature PDT">📑 Recevabilité (13 pts)</button>
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px;" onclick="previewDMReport('ES-REG-02-DM', '${d.id}')" title="Générer et prévisualiser ES-REG-02-DM">👁️ ES-02</button>
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px; margin-left:4px; background:#0ea5e9; color:white; border:none;" onclick="downloadOfficialDMForm('${d.id}', 'homologation')" title="Télécharger le formulaire officiel ANPP (.docx)">📥 ANPP (.docx)</button>
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px; margin-left:4px;" onclick="downloadOfficialDMForm('${d.id}', 'bv-homologation')" title="Bordereau de versement homologation DM (300 000 DA .docx)">💶 BV (.docx)</button>
                        <button class="btn-pill" style="font-size:11px; padding:4px 8px; margin-left:4px; background:#0f766e; color:white; border:none;" onclick="openDMLotReleaseModal('${d.id}')" title="Bordereau officiel DCE de libération de lot importé (.docx)">📦 Lot DCE</button>
                    </td>
                </tr>
            `;
        });
    }

    html += `
                </tbody>
            </table>
        </div>
    `;

    container.innerHTML = html;
}

function filterDMClass(cl) {
    dmFilterClass = cl;
    renderDMDevicesTable();
}

// ============================================================================
// 2. MODALE DES 6 SECTIONS TECHNIQUES (ES-REG-02-DM)
// ============================================================================

async function openDMHomologationModal(deviceID) {
    try {
        const resp = await fetch(`/api/v1/medical-devices/${deviceID}/homologation`);
        if (!resp.ok) throw new Error("Erreur lecture DM: " + resp.status);
        const data = await resp.json();
        activeDMForEdit = data.medical_device;
        populateDMHomologationModal(activeDMForEdit);
        document.getElementById("modal-dm-homologation").classList.add("open");
    } catch (e) {
        showToast("Impossible de charger la fiche technique DM: " + e.message, "error");
    }
}

function populateDMHomologationModal(dm) {
    document.getElementById("dm-edit-id").value = dm.id;
    document.getElementById("dm-edit-name-fr").value = dm.commercial_name_fr || '';
    document.getElementById("dm-edit-name-ar").value = dm.commercial_name_ar || '';
    document.getElementById("dm-edit-ref").value = dm.manufacturer_reference || '';
    document.getElementById("dm-edit-gmdn").value = dm.gmdn_code || '';
    document.getElementById("dm-edit-class").value = dm.dm_class || 'IIa';
    document.getElementById("dm-edit-rule").value = dm.classification_rule || '';
    document.getElementById("dm-edit-intended-use").value = dm.intended_use_fr || '';
    
    // Stérilité & Stérilisation
    document.getElementById("dm-edit-is-sterile").checked = !!dm.is_sterile;
    document.getElementById("dm-edit-steril-method").value = dm.sterilization_method || "Oxyde d'éthylène (ETO)";
    document.getElementById("dm-edit-is-single-use").checked = dm.is_single_use !== false;
    document.getElementById("dm-edit-steril-val").value = dm.sterilization_validation_ref || 'VAL-STERIL-ISO11135-2024';
    document.getElementById("dm-edit-pack-stab").value = dm.packaging_stability_iso11607_ref || 'STAB-ISO11607-36M-2025';

    // Composition & Dépistage
    document.getElementById("dm-edit-composition").value = dm.composition_details || 'Corps en Polyuréthane thermoplastique (PUR) biocompatible 85%, Canule acier 304L 10%, Raccord Luer-Lock Polypropylène 5%';
    document.getElementById("dm-edit-has-latex").checked = !!dm.has_latex;
    document.getElementById("dm-edit-has-phthalates").checked = !!dm.has_phthalates;
    document.getElementById("dm-edit-has-active-pharma").checked = !!dm.has_active_pharma;
    document.getElementById("dm-edit-has-biological").checked = !!dm.has_biological_origin;
    document.getElementById("dm-edit-has-cmr").checked = !!dm.has_cmr_substances;

    // Normes ISO & Sécurité
    document.getElementById("dm-edit-iso14971").value = dm.risk_management_iso14971_ref || 'PGR-ISO14971-2025-V01';
    document.getElementById("dm-edit-iso10993").value = dm.biocompatibility_iso10993_ref || 'BIO-ISO10993-GLP-2025-08';
    document.getElementById("dm-edit-iso14155").value = dm.clinical_eval_iso14155_ref || 'CER-ISO14155-2025-CLIN';

    // Échantillonnage
    document.getElementById("dm-edit-batch-pf").value = dm.sample_batch_pf || 'LOT-PF-2026-DM01';
    document.getElementById("dm-edit-batch-mp").value = dm.sample_batch_mp || 'LOT-MP-PUR-098';
    document.getElementById("dm-edit-sample-count").value = dm.sample_units_count || 3;
}

async function saveDMHomologationForm(event) {
    if (event) event.preventDefault();
    const id = document.getElementById("dm-edit-id").value;
    if (!id) return;

    const payload = {
        ...activeDMForEdit,
        commercial_name_fr: document.getElementById("dm-edit-name-fr").value,
        commercial_name_ar: document.getElementById("dm-edit-name-ar").value,
        manufacturer_reference: document.getElementById("dm-edit-ref").value,
        gmdn_code: document.getElementById("dm-edit-gmdn").value,
        dm_class: document.getElementById("dm-edit-class").value,
        classification_rule: document.getElementById("dm-edit-rule").value,
        intended_use_fr: document.getElementById("dm-edit-intended-use").value,
        is_sterile: document.getElementById("dm-edit-is-sterile").checked,
        sterilization_method: document.getElementById("dm-edit-steril-method").value,
        is_single_use: document.getElementById("dm-edit-is-single-use").checked,
        sterilization_validation_ref: document.getElementById("dm-edit-steril-val").value,
        packaging_stability_iso11607_ref: document.getElementById("dm-edit-pack-stab").value,
        composition_details: document.getElementById("dm-edit-composition").value,
        has_latex: document.getElementById("dm-edit-has-latex").checked,
        has_phthalates: document.getElementById("dm-edit-has-phthalates").checked,
        has_active_pharma: document.getElementById("dm-edit-has-active-pharma").checked,
        has_biological_origin: document.getElementById("dm-edit-has-biological").checked,
        has_cmr_substances: document.getElementById("dm-edit-has-cmr").checked,
        risk_management_iso14971_ref: document.getElementById("dm-edit-iso14971").value,
        biocompatibility_iso10993_ref: document.getElementById("dm-edit-iso10993").value,
        clinical_eval_iso14155_ref: document.getElementById("dm-edit-iso14155").value,
        sample_batch_pf: document.getElementById("dm-edit-batch-pf").value,
        sample_batch_mp: document.getElementById("dm-edit-batch-mp").value,
        sample_units_count: parseInt(document.getElementById("dm-edit-sample-count").value, 10) || 3,
    };

    try {
        const resp = await fetch(`/api/v1/medical-devices/${id}/homologation`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur sauvegarde");
        }
        closeModal('modal-dm-homologation');
        showNotifyModal("Fiche Technique DM Sauvegardée", "Les 6 sections d'homologation ont été enregistrées avec succès conformément à l'Arrêté du 10 mai 2021.", "✅", "OK");
        loadDMDevices();
    } catch (e) {
        showToast("Erreur lors de la sauvegarde : " + e.message, "error");
    }
}

// ============================================================================
// 3. MODALE D'ÉVALUATION DE RECEVABILITÉ (13 POINTS — ES-REG-03-DM)
// ============================================================================

// Helper pour récupérer ou initialiser un dossier d'homologation pour un DM
async function getOrCreateDMDossierID(deviceID) {
    try {
        const dResp = await fetch('/api/v1/dossiers');
        if (dResp.ok) {
            const dData = await dResp.json();
            const dList = dData.dossiers || [];
            const found = dList.find(d => d.medical_device_id === deviceID);
            if (found) return found.id;
        }
        // Auto-création si non existant
        const dm = (dmDevicesList || []).find(d => d.id === deviceID);
        const refSuffix = (dm && dm.manufacturer_reference ? dm.manufacturer_reference : 'DM').replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 12);
        const createResp = await fetch('/api/v1/dossiers', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                procedure_code: 'HOMOLOG_DM',
                product_type: 'dispositif_medical',
                internal_reference: `HOM-DM-${refSuffix}-${Date.now().toString().slice(-4)}`,
                medical_device_id: deviceID,
                status: 'brouillon'
            })
        });
        if (createResp.ok) {
            const cData = await createResp.json();
            return cData.dossier ? cData.dossier.id : (cData.id || null);
        }
    } catch (e) {
        console.error("Erreur getOrCreateDMDossierID:", e);
    }
    return null;
}

async function openDMRecevabiliteModal(deviceID) {
    try {
        const dossierID = await getOrCreateDMDossierID(deviceID);
        if (!dossierID) {
            showToast("Impossible de localiser ou d'initialiser le dossier d'homologation pour ce DM.", "error");
            return;
        }

        const resp = await fetch(`/api/v1/dossiers/${dossierID}/dm-recevabilite`);
        if (!resp.ok) throw new Error("Erreur lecture recevabilité: " + resp.status);
        const data = await resp.json();
        activeDMEval = data.evaluation;
        populateDMRecevabiliteModal(activeDMEval, dossierID);
        document.getElementById("modal-dm-recevabilite").classList.add("open");
    } catch (e) {
        showToast("Impossible d'ouvrir la recevabilité: " + e.message, "error");
    }
}

function populateDMRecevabiliteModal(evalData, dossierID) {
    document.getElementById("dm-rec-dossier-id").value = dossierID;
    document.getElementById("dm-rec-order-number").value = evalData.deposit_order_number || 'ANPP/DDM/REC/2026/0148';
    document.getElementById("dm-rec-agent").value = evalData.anpp_agent_name || "Dr. Amel Bouzid (Sous-Direction de l'Homologation DDM)";
    document.getElementById("dm-rec-copies").value = evalData.electronic_copies_count || 4;
    document.getElementById("dm-rec-reserves").value = evalData.reserves_notes || '';

    // Assignation des 13 points
    for (let i = 1; i <= 13; i++) {
        const sel = document.getElementById(`dm-rec-item-${i}`);
        if (sel) {
            sel.value = evalData[`item_${i}_status`] || 'conforme';
        }
    }

    updateRecevabiliteScoreUI();

    // Sceau PDT
    const sealZone = document.getElementById("dm-rec-seal-zone");
    if (evalData.pdt_signature_seal) {
        sealZone.innerHTML = `
            <div style="background:#f0fdf4; border:1px solid #059669; padding:8px 12px; border-radius:4px; font-size:11px; color:#065f46;">
                <strong>✔ Sceau 21 CFR Part 11 apposé :</strong> <code>${evalData.pdt_signature_seal}</code><br/>
                <span style="font-size:10px;">Signé par le Pharmacien DT le ${evalData.pdt_signed_at ? new Date(evalData.pdt_signed_at).toLocaleString() : ''}</span>
            </div>
        `;
        document.getElementById("btn-seal-dm-rec").style.display = "none";
    } else {
        sealZone.innerHTML = `
            <div style="background:#f8fafc; border:1px dashed #cbd5e1; padding:8px 12px; border-radius:4px; font-size:11px; color:#64748b;">
                En attente du visa solennel du Pharmacien Directeur Technique (Mandat 1.A.7).
            </div>
        `;
        document.getElementById("btn-seal-dm-rec").style.display = "inline-flex";
    }
}

function updateRecevabiliteScoreUI() {
    let score = 0;
    let applicable = 0;
    let naCount = 0;
    let hasReserve = false;
    let hasNonConforme = false;

    for (let i = 1; i <= 13; i++) {
        const sel = document.getElementById(`dm-rec-item-${i}`);
        if (sel) {
            if (sel.value === 'non_applicable') {
                naCount++;
            } else if (sel.value === 'conforme') {
                applicable++;
                score++;
            } else if (sel.value === 'avec_reserve') {
                applicable++;
                hasReserve = true;
            } else {
                applicable++;
                hasNonConforme = true;
            }
        }
    }

    const scoreEl = document.getElementById("dm-rec-score-badge");
    const decisionEl = document.getElementById("dm-rec-decision-text");

    if (scoreEl) {
        const naSuffix = naCount > 0 ? ` (${naCount} NA)` : '';
        scoreEl.textContent = `${score} / ${applicable} Points Conformes${naSuffix}`;
        scoreEl.style.background = (!hasNonConforme && !hasReserve && applicable > 0 && score === applicable)
            ? '#059669'
            : (hasNonConforme || applicable === 0 ? '#dc2626' : '#d97706');
    }

    if (decisionEl) {
        if (hasNonConforme || applicable === 0) {
            decisionEl.innerHTML = `<span style="color:#dc2626; font-weight:800;">⛔ IRRECEVABLE</span> — Manquements majeurs constatés`;
        } else if (hasReserve || score < applicable) {
            decisionEl.innerHTML = `<span style="color:#d97706; font-weight:800;">⚠️ RECEVABLE AVEC RÉSERVES</span> — Compléments requis sous 30 jours`;
        } else {
            decisionEl.innerHTML = `<span style="color:#059669; font-weight:800;">✓ COMPLET ET RECEVABLE</span> — Conforme pour instruction DDM`;
        }
    }
}

async function saveDMRecevabiliteForm() {
    const dossierID = document.getElementById("dm-rec-dossier-id").value;
    if (!dossierID) return;

    const payload = {
        deposit_order_number: document.getElementById("dm-rec-order-number").value,
        anpp_agent_name: document.getElementById("dm-rec-agent").value,
        electronic_copies_count: parseInt(document.getElementById("dm-rec-copies").value, 10) || 4,
        reserves_notes: document.getElementById("dm-rec-reserves").value,
    };

    for (let i = 1; i <= 13; i++) {
        const sel = document.getElementById(`dm-rec-item-${i}`);
        if (sel) payload[`item_${i}_status`] = sel.value;
    }

    try {
        const resp = await fetch(`/api/v1/dossiers/${dossierID}/dm-recevabilite`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur sauvegarde recevabilité");
        }
        showNotifyModal("Recevabilité Enregistrée", "La grille en 13 points a été mise à jour avec succès.", "✅", "OK");
    } catch (e) {
        showToast("Erreur: " + e.message, "error");
    }
}

async function sealDMRecevabiliteDT() {
    const dossierID = document.getElementById("dm-rec-dossier-id").value;
    if (!dossierID) return;

    const confirmed = await showConfirmModal(
        "Scellement Solennel DT — Recevabilité DDM",
        "En qualité de Pharmacien Directeur Technique, confirmez-vous solennellement la complétude et l'exactitude des pièces soumises sous le N° d'ordre DDM ?",
        { icon: "✍️", confirmText: "Confirmer & Sceller" }
    );
    if (!confirmed) return;

    try {
        const resp = await fetch(`/api/v1/dossiers/${dossierID}/dm-recevabilite/seal`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                solemn_declaration: true,
                decision_miph: "DEC-MIPH-PDT-2022-7714"
            })
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur scellement");
        }
        const data = await resp.json();
        closeModal('modal-dm-recevabilite');
        showNotifyModal("Récépissé Scellé (21 CFR Part 11)", `L'acte officiel ES-REG-03-DM a été scellé par le Pharmacien DT avec l'empreinte :<br><code>${data.seal}</code>`, "🔏", "OK");
        loadDMDevices();
    } catch (e) {
        showToast("Erreur scellement: " + e.message, "error");
    }
}

// ============================================================================
// 4. VOLET B : MESURES TRANSITOIRES & RÉGULARISATION DES DM NON HOMOLOGUÉS
// ============================================================================

async function loadDMRegularizations() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    container.innerHTML = `
        <div style="padding:40px; text-align:center; color:var(--text-muted);">
            <div class="spinner" style="margin-bottom:12px;"></div>
            Chargement des dossiers sous mesures transitoires et déclarations dérogatoires...
        </div>
    `;

    try {
        const [statsResp, listResp] = await Promise.all([
            fetch('/api/v1/dm-regularizations/stats'),
            fetch(`/api/v1/dm-regularizations?status=${dmRegFilterStatus}`)
        ]);

        if (statsResp.ok) {
            const sData = await statsResp.json();
            dmRegularizationStats = sData.stats;
        }

        if (listResp.ok) {
            const lData = await listResp.json();
            dmRegularizationsList = lData.regularizations || [];
        }

        renderDMRegularizationsDashboard();
    } catch (e) {
        container.innerHTML = `
            <div style="padding:20px; color:var(--accent-red); background:rgba(239,68,68,0.1); border-radius:6px; margin:16px;">
                ⚠️ Impossible de charger les mesures transitoires DM: ${e.message}
            </div>
        `;
    }
}

function renderDMRegularizationsDashboard() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    const stats = dmRegularizationStats || {
        total_devices_count: 0,
        derogatoire_count: 0,
        depose_ddm_count: 0,
        en_instruction_count: 0,
        regularise_count: 0,
        critical_deadline_count: 0,
        urgent_deadline_count: 0,
        alert_deadline_count: 0,
        total_volume_distributed: 0,
    };

    let html = `
        <!-- EN-TÊTE DU COCKPIT RÉGULARISATION -->
        <div style="padding:16px 20px; border-bottom:1px solid var(--border-color); background:var(--bg-surface);">
            <div style="display:flex; justify-content:space-between; align-items:center;">
                <div>
                    <h2 style="font-size:14px; font-weight:800; color:var(--text-main); margin:0; display:flex; align-items:center; gap:8px;">
                        <span>⏱️</span> Suivi des Mesures Transitoires & Régularisation des DM non homologués
                        <span class="status-tag" style="background:#b45309; color:white; font-size:10px;">Décret exécutif 20-324</span>
                    </h2>
                    <div style="font-size:11px; color:var(--text-muted); margin-top:3px;">
                        Contrôle des autorisations dérogatoires, compte à rebours légal DDM et canevas officiel de déclaration journalière
                    </div>
                </div>
                <div style="display:flex; gap:8px;">
                    <button class="btn-pill" style="background:#0284c7; color:white; border:none; font-size:11px;" onclick="exportDMCanevasXLSX()">📊 Télécharger Canevas Officiel (.xlsx)</button>
                </div>
            </div>

            <!-- 4 CARTES KPIS -->
            <div style="display:grid; grid-template-columns:repeat(4, 1fr); gap:12px; margin-top:14px;">
                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:6px; padding:10px 14px;">
                    <div style="font-size:10.5px; text-transform:uppercase; font-weight:700; color:var(--text-muted);">DM sous Dérogation</div>
                    <div style="font-size:22px; font-weight:900; color:var(--text-main); margin-top:2px;">${stats.total_devices_count}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">${stats.derogatoire_count} dérogations actives</div>
                </div>
                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:6px; padding:10px 14px;">
                    <div style="font-size:10.5px; text-transform:uppercase; font-weight:700; color:#d97706;">Dossiers Déposés DDM</div>
                    <div style="font-size:22px; font-weight:900; color:#d97706; margin-top:2px;">${stats.depose_ddm_count + stats.en_instruction_count}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">${stats.en_instruction_count} en instruction technique</div>
                </div>
                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:6px; padding:10px 14px;">
                    <div style="font-size:10.5px; text-transform:uppercase; font-weight:700; color:#dc2626;">Échéances Critiques ≤ 30j</div>
                    <div style="font-size:22px; font-weight:900; color:#dc2626; margin-top:2px;">${stats.critical_deadline_count}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">+ ${stats.urgent_deadline_count} à J≤60 (Urgent)</div>
                </div>
                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:6px; padding:10px 14px;">
                    <div style="font-size:10.5px; text-transform:uppercase; font-weight:700; color:#059669;">Volume Distribué Cumulé</div>
                    <div style="font-size:22px; font-weight:900; color:#059669; margin-top:2px;">${stats.total_volume_distributed.toLocaleString()}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Unités déclarées à l'ANPP</div>
                </div>
            </div>

            <!-- FILTRES STATUT -->
            <div style="display:flex; gap:6px; margin-top:14px; flex-wrap:wrap;">
                <button class="btn-pill ${dmRegFilterStatus === 'all' ? 'active' : ''}" onclick="filterDMRegStatus('all')">Tous</button>
                <button class="btn-pill ${dmRegFilterStatus === 'commercialise_derogatoire' ? 'active' : ''}" onclick="filterDMRegStatus('commercialise_derogatoire')">Commercialisé Dérogatoire</button>
                <button class="btn-pill ${dmRegFilterStatus === 'dossier_depose_ddm' ? 'active' : ''}" onclick="filterDMRegStatus('dossier_depose_ddm')">Dossier Déposé DDM</button>
                <button class="btn-pill ${dmRegFilterStatus === 'en_instruction' ? 'active' : ''}" onclick="filterDMRegStatus('en_instruction')">En Instruction</button>
                ${(window._sanadRegFlags && window._sanadRegFlags.dm_acp_note_66_2026 !== false) || dmRegularizationsList.some(x => x.status === 'acp_octroyee') ? `<button class="btn-pill ${dmRegFilterStatus === 'acp_octroyee' ? 'active' : ''}" onclick="filterDMRegStatus('acp_octroyee')">🏛️ ACP Octroyée (Note 66-2026)</button>` : ''}
                <button class="btn-pill ${dmRegFilterStatus === 'homologue_regularise' ? 'active' : ''}" onclick="filterDMRegStatus('homologue_regularise')">Homologué & Régularisé</button>
            </div>
        </div>

        <!-- TABLEAU DES DOSSIERS TRANSITOIRES -->
        <div style="overflow-x:auto; padding:12px 16px;">
            <table class="dense-table" style="width:100%; min-width:850px; font-size:11px;">
                <thead>
                    <tr>
                        <th style="width:12%;">Code Dossier</th>
                        <th style="width:22%;">Dispositif Médical</th>
                        <th style="width:14%;">Dérogation Ministérielle</th>
                        <th style="width:14%;">Statut Régularisation</th>
                        <th style="width:14%;">Compte à Rebours Légal</th>
                        <th style="width:12%;">Distribution</th>
                        <th style="width:12%; text-align:right;">Actions</th>
                    </tr>
                </thead>
                <tbody>
    `;

    if (dmRegularizationsList.length === 0) {
        html += `
            <tr>
                <td colspan="7" style="text-align:center; padding:30px; color:var(--text-muted);">
                    Aucun dossier de régularisation sous ce filtre.
                </td>
            </tr>
        `;
    } else {
        dmRegularizationsList.forEach(r => {
            const dm = r.medical_device || {};
            let statusTag = '';
            switch (r.status) {
                case 'commercialise_derogatoire':
                    statusTag = `<span class="status-tag" style="background:#b45309; color:white;">Commercialisé (Dérogation)</span>`;
                    break;
                case 'dossier_depose_ddm':
                    statusTag = `<span class="status-tag" style="background:#0284c7; color:white;">Déposé au Guichet DDM</span>`;
                    break;
                case 'en_instruction':
                    statusTag = `<span class="status-tag" style="background:#6366f1; color:white;">En Instruction Technique</span>`;
                    break;
                case 'acp_octroyee':
                    statusTag = `<span class="status-tag" style="background:#7c3aed; color:white;">🏛️ ACP Octroyée${r.acp_number ? ' (' + escapeHTML(r.acp_number) + ')' : ''}</span>`;
                    break;
                case 'homologue_regularise':
                    statusTag = `<span class="status-tag" style="background:#059669; color:white;">✔ Homologué & Régularisé</span>`;
                    break;
                default:
                    statusTag = `<span class="status-tag">${escapeHTML(r.status)}</span>`;
            }

            let urgencyBadge = '';
            if (r.status === 'homologue_regularise') {
                urgencyBadge = `<span class="status-tag status-ok">Dossier Clos</span>`;
            } else if (r.days_remaining <= 0) {
                urgencyBadge = `<span class="status-tag" style="background:#dc2626; color:white; font-weight:bold;">⛔ EXPIRÉ (${Math.abs(r.days_remaining)}j)</span>`;
            } else if (r.days_remaining <= 30) {
                urgencyBadge = `<span class="status-tag" style="background:#dc2626; color:white; font-weight:bold;">🔴 J-${r.days_remaining} (Critique)</span>`;
            } else if (r.days_remaining <= 60) {
                urgencyBadge = `<span class="status-tag" style="background:#ea580c; color:white; font-weight:bold;">🟠 J-${r.days_remaining} (Urgent)</span>`;
            } else if (r.days_remaining <= 90) {
                urgencyBadge = `<span class="status-tag" style="background:#d97706; color:white; font-weight:bold;">🟡 J-${r.days_remaining} (Alerte)</span>`;
            } else {
                urgencyBadge = `<span class="status-tag" style="background:#059669; color:white;">🟢 J-${r.days_remaining} (Dans les délais)</span>`;
            }

            html += `
                <tr>
                    <td>
                        <strong style="color:var(--text-main);">${escapeHTML(r.regularization_code)}</strong>
                        <div style="font-size:9.5px; color:var(--text-dim); margin-top:2px;">Créé le ${new Date(r.created_at).toLocaleDateString()}</div>
                    </td>
                    <td>
                        <strong style="color:var(--text-main);">${escapeHTML(dm.commercial_name_fr || 'DM')}</strong>
                        <div style="font-size:10px; color:var(--text-muted);">Classe ${dm.dm_class || 'IIa'} • Réf: <code>${escapeHTML(dm.manufacturer_reference || '')}</code></div>
                    </td>
                    <td>
                        <code>${escapeHTML(r.derogation_number || 'N/A')}</code>
                        <div style="font-size:9.5px; color:var(--text-dim); margin-top:2px;">Sur marché: ${new Date(r.initial_market_date).toLocaleDateString()}</div>
                    </td>
                    <td>
                        ${statusTag}
                        ${r.ddm_acknowledgement_number ? `<div style="font-size:9.5px; color:var(--text-muted); margin-top:2px;">N° Rec: <code>${escapeHTML(r.ddm_acknowledgement_number)}</code></div>` : ''}
                    </td>
                    <td>
                        ${urgencyBadge}
                        <div style="font-size:9.5px; color:var(--text-muted); margin-top:2px;">Butoir: <strong>${new Date(r.legal_deadline).toLocaleDateString()}</strong></div>
                    </td>
                    <td>
                        <div><strong>${(r.quarterly_volume_distributed || 0).toLocaleString()}</strong> unités</div>
                        <div style="font-size:9.5px; color:var(--text-dim);">${r.hospital_distribution_share}% Hôpital / ${r.retail_distribution_share}% Officine</div>
                    </td>
                    <td style="text-align:right;">
                        <button class="btn-pill" style="font-size:10.5px; padding:3px 8px;" onclick="openEditDMRegModal('${r.id}')">✏️ Modifier</button>
                    </td>
                </tr>
            `;
        });
    }

    html += `
                </tbody>
            </table>
        </div>
    `;

    container.innerHTML = html;
}

function filterDMRegStatus(st) {
    dmRegFilterStatus = st;
    loadDMRegularizations();
}

// ============================================================================
// 5. EXPORT DU CANEVAS DÉROGATOIRE (.XLSX / CSV FORMATTE)
// ============================================================================

function exportDMCanevasXLSX() {
    window.location.href = '/api/v1/dm-regularizations/export/canevas';
}

async function downloadFormWithGEDFeedback(url, fallbackFilename) {
    try {
        const res = await fetch(url);
        if (!res.ok) {
            showToast("Erreur lors de la génération du document officiel.", "error");
            return;
        }
        const gedCode = res.headers.get('X-GED-Document-Code') || '';
        const disp = res.headers.get('Content-Disposition') || '';
        const match = disp.match(/filename="?([^"]+)"?/i);
        const filename = match ? match[1] : fallbackFilename;

        const blob = await res.blob();
        const blobUrl = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = blobUrl;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(blobUrl);

        if (gedCode) {
            showToast(`✅ Document téléchargé et archivé en GED (${gedCode}, statut Brouillon).`, "success");
        } else {
            showToast("✅ Document officiel téléchargé.", "success");
        }
    } catch (err) {
        showToast("Erreur réseau lors du téléchargement : " + err.message, "error");
    }
}

function downloadOfficialDMForm(deviceId, type) {
    if (!deviceId) return;
    const t = type || 'homologation';
    downloadFormWithGEDFeedback(
        `/api/v1/medical-devices/${encodeURIComponent(deviceId)}/official-form?type=${encodeURIComponent(t)}`,
        `ANPP-DDM-${t}.docx`
    );
}

function downloadDCEOfficialForm(formType) {
    if (!formType) return;
    const ext = formType.startsWith('declaration-journaliere') ? 'xlsx' : 'docx';
    downloadFormWithGEDFeedback(
        `/api/v1/lot-releases/dce-forms/${encodeURIComponent(formType)}`,
        `ANPP-DCE-${formType}.${ext}`
    );
}

// ============================================================================
// Jalon 2.11 : Atelier DCE — Calculateur Fr-DCE02-F/V01, LCQ, 1er Lot & ES-REG-05
// ============================================================================
function ensureDCEWorkbenchModalShell(bodyHtml, footerHtml) {
    let overlay = document.getElementById('modal-dce-workbench');
    if (!overlay) {
        overlay = document.createElement('div');
        overlay.id = 'modal-dce-workbench';
        overlay.className = 'modal-overlay';
        overlay.innerHTML = `
            <div class="modal modal-lg" id="modal-dce-workbench-dialog" style="max-width:780px; width:96%;">
                <div class="modal-header" id="modal-dce-workbench-header">
                    <span style="font-weight:700; font-size:14px;">🧪 Atelier DCE — Fr-DCE02-F/V01, LCQ, 1er Lot &amp; ES-REG-05</span>
                    <button type="button" class="btn-pill" onclick="closeModal('modal-dce-workbench')" aria-label="Fermer">✕</button>
                </div>
                <div class="modal-body" id="modal-dce-workbench-body" style="max-height:74dvh; overflow-y:auto;"></div>
                <div class="modal-footer" id="modal-dce-workbench-footer"></div>
            </div>
        `;
        document.body.appendChild(overlay);
    }
    const bEl = document.getElementById('modal-dce-workbench-body');
    const fEl = document.getElementById('modal-dce-workbench-footer');
    if (bEl) bEl.innerHTML = bodyHtml;
    if (fEl) fEl.innerHTML = footerHtml;
    if (typeof openModal === 'function') {
        openModal('modal-dce-workbench');
    } else {
        overlay.classList.add('open');
    }
    if (typeof initModalWindowResizer === 'function') {
        initModalWindowResizer('modal-dce-workbench-dialog', 'modal-dce-workbench-header');
    }
}

async function openDCEWorkbenchModal() {
    let lcq = { lcq_validation_number: '', lcq_validation_date: '' };
    let lots = [];
    try {
        const [lcqRes, lotsRes] = await Promise.all([
            fetch('/api/v1/lot-releases/lcq-settings'),
            fetch('/api/v1/lot-releases')
        ]);
        if (lcqRes.ok) lcq = await lcqRes.json();
        if (lotsRes.ok) {
            const ld = await lotsRes.json();
            lots = ld.lot_releases || [];
        }
    } catch (_) {}

    const defaultDCEKind = (typeof currentDomain !== 'undefined' && currentDomain === 'dm') ? 'dm' : 'all';
    window._dceAllLots = lots;
    window._dceLotKindFilter = defaultDCEKind;

    function buildDCELotsRowsHtml(filterKind) {
        const filtered = (window._dceAllLots || []).filter(l => filterKind === 'all' || String(l.product_kind || '').toLowerCase() === filterKind);
        if (filtered.length === 0) {
            return `<div style="font-size:11px; color:var(--text-dim);">Aucun lot enregistré pour ce filtre.</div>`;
        }
        return filtered.slice(0, 12).map(l => {
            const isDM = String(l.product_kind || '').toLowerCase() === 'dm';
            const kindBadge = isDM
                ? `<span class="status-tag" style="font-size:10px; background:#7c3aed; color:#fff;">🩺 DM</span>`
                : `<span class="status-tag" style="font-size:10px; background:#0d9488; color:#fff;">💊 Médicament</span>`;
            return `
                <div style="padding:8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-app); display:flex; flex-direction:column; gap:4px;">
                    <div style="display:flex; justify-content:space-between; gap:6px; flex-wrap:wrap; align-items:center;">
                        <div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">
                            ${kindBadge}
                            <strong>${escapeHTML(l.commercial_name)} — Lot ${escapeHTML(l.lot_number)}</strong>
                        </div>
                        <span class="status-tag" style="font-size:10px; background:${l.is_first_marketed_lot ? '#0284c7' : '#64748b'}; color:#fff;">${l.is_first_marketed_lot ? '1er Lot Commercialisé' : 'Routine'}</span>
                    </div>
                    <div style="font-size:11px; color:var(--text-dim);">
                        DE/DH : <code>${escapeHTML(l.homologation_or_de_ref || '—')}</code> · Scellé : <code>${escapeHTML(l.seal_number || '—')}</code> · ${l.cold_chain_required ? (l.temp_excursion ? '⚠️ Excursion +2/+8°C' : '❄️ Chaîne froid OK') : '🌡️ Ambiant'}${l.shelf_life_ratio_pct !== undefined && l.shelf_life_ratio_pct !== null ? ` · <span style="font-weight:700; color:${l.meets_two_thirds_rule ? '#15803d' : '#dc2626'};">${l.meets_two_thirds_rule ? '✅' : '⛔'} Validité ${Number(l.shelf_life_ratio_pct).toFixed(1)}% (Arr. 14/02/2021)</span>` : ''}
                    </div>
                    <div style="display:flex; gap:6px; flex-wrap:wrap; margin-top:2px;">
                        <a class="btn-pill" href="/api/v1/lot-releases/${encodeURIComponent(l.id)}/es-reg-05" target="_blank" style="text-decoration:none;">🖨️ ES-REG-05</a>
                        <a class="btn-pill" href="/api/v1/lot-releases/${encodeURIComponent(l.id)}/official-form" style="text-decoration:none;">📥 .docx DCE</a>
                    </div>
                </div>
            `;
        }).join('');
    }
    window.filterDCELotsList = function (filterKind) {
        window._dceLotKindFilter = filterKind;
        const container = document.getElementById('dce-lots-list-container');
        if (container) container.innerHTML = buildDCELotsRowsHtml(filterKind);
        document.querySelectorAll('.dce-kind-filter-btn').forEach(btn => {
            const active = btn.dataset.kind === filterKind;
            btn.classList.toggle('btn-primary', active);
        });
    };

    const lotsRows = buildDCELotsRowsHtml(defaultDCEKind);

    const bodyHtml = `
        <div style="display:flex; flex-direction:column; gap:14px; font-size:12px;">
            <!-- 1. Référentiel LCQ -->
            <div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                <div style="font-weight:700; margin-bottom:6px;">🔬 1. Référentiel Validation LCQ ANPP (Pré-remplissage ES-DCE-01)</div>
                <div class="mf-grid-2">
                    <label>N° Décision Validation LCQ :
                        <input id="dce-lcq-num" type="text" value="${escapeHTML(lcq.lcq_validation_number || '')}" placeholder="Ex: DEC-LCQ-ANPP-2025-114" style="width:100%; padding:6px; margin-top:4px;">
                    </label>
                    <label>Date Décision LCQ :
                        <input id="dce-lcq-date" type="date" value="${escapeHTML(lcq.lcq_validation_date || '')}" style="width:100%; padding:6px; margin-top:4px;">
                    </label>
                </div>
                <div style="margin-top:8px;">
                    <button type="button" class="btn-pill btn-primary" onclick="saveDCELCQSettings()">💾 Enregistrer Référentiel LCQ</button>
                </div>
            </div>

            <!-- 2. Checklist intelligente 1er lot vs Routine -->
            <div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                <div style="font-weight:700; margin-bottom:6px;">📋 2. Checklist Intelligente (1er Lot Commercialisé vs Routine)</div>
                <div class="mf-grid-2">
                    <label>Référence DE / DH :
                        <input id="dce-chk-deref" type="text" placeholder="Ex: DE-2025-1102" style="width:100%; padding:6px; margin-top:4px;">
                    </label>
                    <label style="display:flex; align-items:center; gap:6px; padding-top:18px;">
                        <input id="dce-chk-force-first" type="checkbox"> Forcer 1er lot / renouvellement / variation
                    </label>
                </div>
                <div style="margin-top:8px;">
                    <button type="button" class="btn-pill" onclick="runDCEChecklistPreview()">🔍 Vérifier les pièces exigibles</button>
                </div>
                <div id="dce-chk-result" style="margin-top:8px;"></div>
            </div>

            <!-- 3. Calculateur Fr-DCE02-F/V01 -->
            <div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                <div style="font-weight:700; margin-bottom:6px;">🧪 3. Calculateur d'Échantillonnage Officiel ANPP (Fr-DCE02-F/V01)</div>
                <div class="mf-grid-3">
                    <label>Voie galénique :
                        <select id="dce-calc-route" style="width:100%; padding:6px; margin-top:4px;">
                            <option value="orale_solide">Voie Orale Solide (Comprimés, gélules)</option>
                            <option value="orale_liquide">Voie Orale Liquide (Sirops, suspensions)</option>
                            <option value="parenterale">Voie Parentérale &amp; Irrigation</option>
                            <option value="ophtalmique">Voie Ophtalmique</option>
                            <option value="locale">Voie Locale (Crèmes, pommades, gels)</option>
                            <option value="rectale">Voie Rectale (Suppositoires)</option>
                            <option value="nasale">Voie Nasale</option>
                            <option value="inhalation">Voie Inhalation</option>
                        </select>
                    </label>
                    <label>Taille du lot (unités) :
                        <input id="dce-calc-size" type="number" value="1000" min="1" style="width:100%; padding:6px; margin-top:4px;">
                    </label>
                    <label>Volume unitaire (mL, si parentérale) :
                        <input id="dce-calc-vol" type="number" step="0.1" value="10" style="width:100%; padding:6px; margin-top:4px;">
                    </label>
                </div>
                <div style="display:flex; gap:12px; flex-wrap:wrap; margin-top:8px;">
                    <label style="display:flex; align-items:center; gap:4px;"><input id="dce-calc-single" type="checkbox"> Unidose</label>
                    <label style="display:flex; align-items:center; gap:4px;"><input id="dce-calc-sterile" type="checkbox"> Déclarée stérile</label>
                    <label style="display:flex; align-items:center; gap:4px;"><input id="dce-calc-sa2" type="checkbox"> SA &lt; 2% (rectale)</label>
                </div>
                <div style="margin-top:8px;">
                    <button type="button" class="btn-pill btn-primary" onclick="runDCESamplingCalc()">📐 Calculer prélèvements Fr-DCE02</button>
                </div>
                <div id="dce-calc-result" style="margin-top:8px;"></div>
            </div>

            <!-- 4. Enregistrement rapide Lot + Chaîne du Froid LNCPP (ES-REG-05) -->
            <div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                <div style="font-weight:700; margin-bottom:6px;">❄️ 4. Bordereau Échantillons, Scellés &amp; Chaîne du Froid LNCPP (ES-REG-05)</div>
                <div class="mf-grid-3">
                    <label>Type de produit :
                        <select id="dce-es-kind" style="width:100%; padding:6px; margin-top:4px;">
                            <option value="dm" ${defaultDCEKind === 'dm' ? 'selected' : ''}>🩺 Dispositif Médical (DM)</option>
                            <option value="pp" ${defaultDCEKind !== 'dm' ? 'selected' : ''}>💊 Médicament (PP)</option>
                        </select>
                    </label>
                    <label>Spécialité / DM * : <input id="dce-es-name" type="text" placeholder="Ex: Seringue stérile 5 mL / Insuline" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label>N° de Lot * : <input id="dce-es-lot" type="text" placeholder="Ex: LOT-2026-042" style="width:100%; padding:6px; margin-top:4px;"></label>
                </div>
                <div class="mf-grid-2" style="margin-top:6px;">
                    <label>Date de Fabrication (DDF — Arr. 14/02/2021) : <input id="dce-es-ddf" type="date" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label>Date de Péremption (DDP — règle ≥ 2/3) : <input id="dce-es-ddp" type="date" style="width:100%; padding:6px; margin-top:4px;"></label>
                </div>
                <div class="mf-grid-3" style="margin-top:6px;">
                    <label>N° Scellé Inviolable : <input id="dce-es-seal" type="text" placeholder="SCL-DZ-88412" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label>Réf. Datalogger : <input id="dce-es-logger" type="text" placeholder="DL-TEST0-09" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label>Récépissé LNCPP : <input id="dce-es-lncpp" type="text" placeholder="BO-LNCPP-2026-..." style="width:100%; padding:6px; margin-top:4px;"></label>
                </div>
                <div class="mf-grid-3" style="margin-top:6px;">
                    <label>T° Min (°C) : <input id="dce-es-tmin" type="number" step="0.1" value="3.2" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label>T° Max (°C) : <input id="dce-es-tmax" type="number" step="0.1" value="6.8" style="width:100%; padding:6px; margin-top:4px;"></label>
                    <label style="display:flex; align-items:center; gap:6px; padding-top:18px;"><input id="dce-es-cold" type="checkbox" checked> Chaîne du froid (+2°C/+8°C)</label>
                </div>
                <div style="margin-top:8px;">
                    <button type="button" class="btn-pill btn-primary" onclick="submitQuickESREG05Lot()">📦 Enregistrer &amp; Ouvrir ES-REG-05</button>
                </div>
            </div>

            <!-- 5. Lots récents -->
            <div style="padding:10px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px; margin-bottom:8px;">
                    <div style="font-weight:700;">📑 Lots récents (${lots.length})</div>
                    <div style="display:flex; gap:6px; flex-wrap:wrap;">
                        <button type="button" class="btn-pill dce-kind-filter-btn ${defaultDCEKind === 'dm' ? 'btn-primary' : ''}" data-kind="dm" onclick="filterDCELotsList('dm')">🩺 Dispositifs Médicaux</button>
                        <button type="button" class="btn-pill dce-kind-filter-btn ${defaultDCEKind === 'pp' ? 'btn-primary' : ''}" data-kind="pp" onclick="filterDCELotsList('pp')">💊 Médicaments</button>
                        <button type="button" class="btn-pill dce-kind-filter-btn ${defaultDCEKind === 'all' ? 'btn-primary' : ''}" data-kind="all" onclick="filterDCELotsList('all')">🌐 Tous</button>
                    </div>
                </div>
                <div id="dce-lots-list-container" style="display:flex; flex-direction:column; gap:6px;">${lotsRows}</div>
            </div>
        </div>
    `;

    ensureDCEWorkbenchModalShell(
        bodyHtml,
        `<button class="btn-pill btn-primary" onclick="closeModal('modal-dce-workbench')">Fermer</button>`
    );
}
window.openDCEWorkbenchModal = openDCEWorkbenchModal;

async function saveDCELCQSettings() {
    const num = (document.getElementById('dce-lcq-num')?.value || '').trim();
    const dt = (document.getElementById('dce-lcq-date')?.value || '').trim();
    const res = await fetch('/api/v1/lot-releases/lcq-settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ lcq_validation_number: num, lcq_validation_date: dt })
    });
    if (res.ok) {
        showToast('✅ Référentiel LCQ enregistré (pré-remplissage automatique activé)', 'success');
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur enregistrement LCQ', 'error');
    }
}

let lastDCEDetectedFirstLot = null;
async function runDCEChecklistPreview() {
    const deRef = (document.getElementById('dce-chk-deref')?.value || '').trim();
    const forceFirst = !!document.getElementById('dce-chk-force-first')?.checked;
    const res = await fetch(`/api/v1/lot-releases/checklist-preview?homologation_or_de_ref=${encodeURIComponent(deRef)}&is_first_lot=${forceFirst}`);
    const data = await res.json().catch(() => ({}));
    const target = document.getElementById('dce-chk-result');
    if (!res.ok || !target) {
        showToast(data.error || 'Erreur calcul checklist', 'error');
        return;
    }
    lastDCEDetectedFirstLot = !!data.is_first_marketed_lot;
    const rows = (data.items || []).map(it => {
        const badge = it.required
            ? '<span style="color:#059669;font-weight:700;">✅ Exigible</span>'
            : '<span style="color:#64748b;">➖ Non requis en routine</span>';
        return `<div style="padding:4px 0; border-bottom:1px dashed var(--border-color); display:flex; justify-content:space-between; gap:8px; flex-wrap:wrap;">
            <span><strong>${escapeHTML(it.code)}</strong> — ${escapeHTML(it.label)}</span>
            <span>${badge}</span>
        </div>`;
    }).join('');
    target.innerHTML = `
        <div style="padding:8px; border-radius:6px; background:var(--bg-app); border:1px solid var(--border-color);">
            <div style="font-weight:700; margin-bottom:4px;">Mode détecté : ${data.is_first_marketed_lot ? '🔵 1er Lot Commercialisé (8 pièces)' : '🟢 Lot de Routine (pièces permanentes dispensées)'} (${data.prior_lots_count} lot(s) antérieur(s))</div>
            ${rows}
        </div>
    `;
}

let lastDCESamplingSummary = '';
async function runDCESamplingCalc() {
    const payload = {
        galenic_route: document.getElementById('dce-calc-route')?.value || 'orale_solide',
        lot_size: parseInt(document.getElementById('dce-calc-size')?.value || '1000', 10) || 1000,
        volume_ml: parseFloat(document.getElementById('dce-calc-vol')?.value || '0') || 0,
        is_single_dose: !!document.getElementById('dce-calc-single')?.checked,
        is_sterile: !!document.getElementById('dce-calc-sterile')?.checked,
        active_below_2pc: !!document.getElementById('dce-calc-sa2')?.checked
    };
    const res = await fetch('/api/v1/lot-releases/sampling-calc', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => ({}));
    const target = document.getElementById('dce-calc-result');
    if (!res.ok || !target) {
        showToast(data.error || 'Erreur calcul Fr-DCE02', 'error');
        return;
    }
    lastDCESamplingSummary = data.summary_for_es_reg_05 || '';
    const rows = (data.controls || []).map(c => `<li><strong>${escapeHTML(c.test_name)}</strong> : ${escapeHTML(c.min_quantity)} <small style="color:var(--text-dim);">(${escapeHTML(c.norm_ref)})</small></li>`).join('');
    target.innerHTML = `
        <div style="padding:8px; border-radius:6px; background:var(--bg-app); border:1px solid var(--border-color);">
            <div style="font-weight:700; color:var(--accent-blue);">${escapeHTML(data.galenic_label)} — ${escapeHTML(data.standard_ref)}</div>
            <ul style="margin:6px 0 6px 18px; padding:0;">${rows}</ul>
            <div style="font-weight:700; font-size:11.5px;">Total recommandé : ${escapeHTML(data.recommended_total)}</div>
        </div>
    `;
}

async function submitQuickESREG05Lot() {
    const name = (document.getElementById('dce-es-name')?.value || '').trim();
    const lot = (document.getElementById('dce-es-lot')?.value || '').trim();
    if (!name || !lot) {
        showToast('Spécialité/DM et N° de Lot obligatoires', 'warning');
        return;
    }
    const tMinVal = parseFloat(document.getElementById('dce-es-tmin')?.value);
    const tMaxVal = parseFloat(document.getElementById('dce-es-tmax')?.value);
    const payload = {
        product_kind: document.getElementById('dce-es-kind')?.value || 'dm',
        commercial_name: name,
        lot_number: lot,
        ddf: (document.getElementById('dce-es-ddf')?.value || '').trim(),
        ddp: (document.getElementById('dce-es-ddp')?.value || '').trim(),
        homologation_or_de_ref: (document.getElementById('dce-chk-deref')?.value || '').trim(),
        is_first_marketed_lot: Boolean(document.getElementById('dce-chk-force-first')?.checked || lastDCEDetectedFirstLot),
        galenic_route: document.getElementById('dce-calc-route')?.value || 'orale_solide',
        lot_size: parseInt(document.getElementById('dce-calc-size')?.value || '1000', 10) || 1000,
        calculated_samples_summary: lastDCESamplingSummary,
        cold_chain_required: !!document.getElementById('dce-es-cold')?.checked,
        seal_number: (document.getElementById('dce-es-seal')?.value || '').trim(),
        datalogger_ref: (document.getElementById('dce-es-logger')?.value || '').trim(),
        temp_min_c: Number.isFinite(tMinVal) ? tMinVal : null,
        temp_max_c: Number.isFinite(tMaxVal) ? tMaxVal : null,
        lncpp_receipt_ref: (document.getElementById('dce-es-lncpp')?.value || '').trim()
    };
    const res = await fetch('/api/v1/lot-releases', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur enregistrement lot ES-REG-05', 'error');
        return;
    }
    showToast('✅ Lot enregistré avec traçabilité ES-REG-05', 'success');
    window.open(`/api/v1/lot-releases/${encodeURIComponent(data.id)}/es-reg-05`, '_blank');
    await openDCEWorkbenchModal();
}

function openDMLotReleaseModal(deviceId) {
    const dm = (typeof dmDevicesList !== 'undefined' && Array.isArray(dmDevicesList))
        ? dmDevicesList.find(x => x.id === deviceId)
        : null;
    document.getElementById('lot-rel-dm-id').value = deviceId || '';
    document.getElementById('lot-rel-name').value = dm ? (dm.commercial_name_fr || '') : '';
    document.getElementById('lot-rel-class').value = dm ? (dm.dm_class || '') : '';
    document.getElementById('lot-rel-designation').value = dm ? (dm.intended_use_fr || '') : '';
    document.getElementById('lot-rel-prod-site').value = dm ? (dm.legal_manufacturer_name || '') : '';
    document.getElementById('lot-rel-number').value = '';
    document.getElementById('modal-dm-lot-release').classList.add('open');
}

async function submitDMLotRelease(e) {
    e.preventDefault();
    const dmId = document.getElementById('lot-rel-dm-id').value || null;
    const payload = {
        product_kind: 'dm',
        medical_device_id: dmId,
        commercial_name: document.getElementById('lot-rel-name').value.trim(),
        dm_class: document.getElementById('lot-rel-class').value.trim(),
        designation: document.getElementById('lot-rel-designation').value.trim(),
        form_aspect: document.getElementById('lot-rel-aspect').value.trim(),
        lot_number: document.getElementById('lot-rel-number').value.trim(),
        ddf: document.getElementById('lot-rel-ddf').value,
        ddp: document.getElementById('lot-rel-ddp').value,
        sales_units: document.getElementById('lot-rel-units').value.trim(),
        homologation_or_de_ref: document.getElementById('lot-rel-homolog-ref').value.trim(),
        production_site: document.getElementById('lot-rel-prod-site').value.trim(),
        qc_site: document.getElementById('lot-rel-qc-site').value.trim(),
        release_site: document.getElementById('lot-rel-release-site').value.trim(),
        customs_decl_number: document.getElementById('lot-rel-customs').value.trim(),
        import_program_attached: document.getElementById('lot-rel-prog').checked,
        origin_cert_attached: document.getElementById('lot-rel-cert').checked,
        tech_form_attached: document.getElementById('lot-rel-tech').checked,
        sampling_plan_attached: document.getElementById('lot-rel-samp').checked,
        is_reliance_lab: !!document.getElementById('lot-rel-reliance')?.checked,
        reliance_lab_authority: document.getElementById('lot-rel-reliance-auth')?.value || '',
        reliance_lab_reference: (document.getElementById('lot-rel-reliance-ref')?.value || '').trim()
    };
    try {
        let res = await fetch('/api/v1/lot-releases', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        let data = await res.json();
        if (res.status === 409 && data.pdt_override_only && typeof showPromptModal === 'function') {
            const reason = await showPromptModal(
                'Contournement PDT — Produit Suspendu / Retiré',
                data.error + ' Saisissez le motif réglementaire de dérogation :',
                'Lot importé antérieurement à la décision de suspension.'
            );
            if (!reason) return;
            payload.pdt_override_reason = reason;
            res = await fetch('/api/v1/lot-releases', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload)
            });
            data = await res.json();
        }
        if (!res.ok) {
            showToast(data.error || data.message || 'Erreur enregistrement lot', 'error');
            return;
        }
        closeModal('modal-dm-lot-release');
        showToast('✅ Bordereau de libération de lot enregistré — téléchargement .docx en cours...', 'success');
        window.location.href = `/api/v1/lot-releases/${encodeURIComponent(data.id)}/official-form`;
    } catch (err) {
        showToast('Erreur réseau : ' + err.message, 'error');
    }
}

// ============================================================================
// 6. PRÉVISUALISATION IN-APP DES ÉTATS OFFICIELS (ES-REG-02-DM, ES-REG-03-DM & ES-REG-05-DM)
// ============================================================================

async function previewDMReport(reportCode, deviceID, modID) {
    try {
        const dossierID = await getOrCreateDMDossierID(deviceID);
        if (!dossierID) {
            showToast("Impossible d'ouvrir l'état officiel : aucun dossier d'homologation disponible.", "warning");
            return;
        }

        let reportURL = `/api/v1/dossiers/${dossierID}/reports/${reportCode}?format=html`;
        if (modID) {
            reportURL += `&modification_id=${encodeURIComponent(modID)}`;
        }
        
        // Utiliser la modale in-app universelle
        const modal = document.getElementById("modal-variation-report-viewer");
        const iframe = document.getElementById("variation-report-iframe") || document.getElementById("variation-report-frame");
        const titleEl = document.getElementById("variation-report-title") || (modal ? modal.querySelector(".modal-title") : null);
        const subTitleEl = document.getElementById("variation-report-subtitle");

        if (modal && iframe) {
            if (titleEl) {
                if (reportCode === 'ES-REG-02-DM') {
                    titleEl.textContent = "ES-REG-02-DM • Formulaire Officiel d'Homologation des Dispositifs Médicaux (6 Sections)";
                } else if (reportCode === 'ES-REG-03-DM') {
                    titleEl.textContent = "ES-REG-03-DM • Récépissé Officiel de Dépôt & Recevabilité DM (13 Points Arrêté 10 Mai 2021)";
                } else if (reportCode === 'ES-REG-05-DM') {
                    titleEl.textContent = "ES-REG-05-DM • Avenant Officiel à la Décision d'Homologation DM (Décret 20-324)";
                }
            }
            if (subTitleEl) {
                if (reportCode === 'ES-REG-02-DM') {
                    subTitleEl.textContent = "Arrêté du 10 mai 2021 & Décret 20-324 • Dossier Technique DDM Opposable A4";
                } else if (reportCode === 'ES-REG-03-DM') {
                    subTitleEl.textContent = "Arrêté du 10 mai 2021 (Art. 05 & 06) • Évaluation de Recevabilité & Scellement PDT (21 CFR Part 11)";
                } else if (reportCode === 'ES-REG-05-DM') {
                    subTitleEl.textContent = "Décret exécutif n° 20-324 (Art. 22 à 25) • Acte Administratif & Technique Opposable A4";
                }
            }
            iframe.src = reportURL;
            window.activeVariationReportURL = reportURL;
            modal.classList.add("open");
        } else {
            window.open(reportURL, '_blank');
        }
    } catch (e) {
        showToast("Erreur ouverture état officiel : " + e.message, "error");
    }
}

// ============================================================================
// 7. CRÉATION D'UN NOUVEAU SUIVI DE RÉGULARISATION
// ============================================================================

async function openNewDMRegularizationModal() {
    // Charger les mesures transitoires actives (pilotées par Super-Admin SaaS)
    let acpEnabled = true;
    try {
        const fRes = await fetch('/api/v1/regulatory-flags');
        if (fRes.ok) {
            const fData = await fRes.json();
            window._sanadRegFlags = fData.flags || {};
            if (window._sanadRegFlags.dm_acp_note_66_2026 === false) acpEnabled = false;
        }
    } catch (_) {}

    const acpOpt = document.getElementById("opt-dm-reg-acp");
    if (acpOpt) acpOpt.style.display = acpEnabled ? '' : 'none';
    const acpWrap = document.getElementById("new-dm-reg-acp-wrap");
    if (acpWrap) acpWrap.style.display = acpEnabled ? '' : 'none';

    // Remplir le sélecteur de DM disponibles
    const sel = document.getElementById("new-dm-reg-device-id");
    if (sel) {
        sel.innerHTML = dmDevicesList.map(d => `
            <option value="${d.id}">${escapeHTML(d.commercial_name_fr)} (Classe ${d.dm_class})</option>
        `).join('');
    }
    const codeInput = document.getElementById("new-dm-reg-code");
    if (codeInput) {
        codeInput.value = `REG-DM-2026-${String(dmRegularizationsList.length + 1).padStart(3, '0')}`;
    }
    document.getElementById("modal-dm-regularization-new").classList.add("open");
}

async function submitNewDMRegularization(event) {
    if (event) event.preventDefault();

    const payload = {
        medical_device_id: document.getElementById("new-dm-reg-device-id").value,
        regularization_code: document.getElementById("new-dm-reg-code").value,
        derogation_number: document.getElementById("new-dm-reg-derogation").value,
        acp_number: (document.getElementById("new-dm-reg-acp-num")?.value || '').trim(),
        status: document.getElementById("new-dm-reg-status").value,
        quarterly_volume_imported: parseFloat(document.getElementById("new-dm-reg-vol-imp").value) || 0,
        quarterly_volume_distributed: parseFloat(document.getElementById("new-dm-reg-vol-dist").value) || 0,
        hospital_distribution_share: parseInt(document.getElementById("new-dm-reg-hosp-share").value, 10) || 70,
        retail_distribution_share: parseInt(document.getElementById("new-dm-reg-ret-share").value, 10) || 30,
        observations: document.getElementById("new-dm-reg-obs").value,
    };

    try {
        const resp = await fetch('/api/v1/dm-regularizations', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur création régularisation");
        }
        closeModal('modal-dm-regularization-new');
        showNotifyModal("Régularisation Enregistrée", "Le dispositif médical a été inscrit au registre des mesures transitoires DDM.", "✅", "OK");
        loadDMRegularizations();
    } catch (e) {
        showToast("Erreur: " + e.message, "error");
    }
}

// ============================================================================
// 8. VOLET C : MODIFICATIONS POST-HOMOLOGATION DM & AVENANTS (DÉCRET 20-324)
// ============================================================================

async function loadDMModifications() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    container.innerHTML = `
        <div style="padding:40px; text-align:center; color:var(--text-muted);">
            <div class="spinner" style="margin-bottom:12px;"></div>
            Chargement des modifications post-homologation et avenants DDM...
        </div>
    `;

    try {
        const [statsResp, listResp] = await Promise.all([
            fetch('/api/v1/dm-modifications/stats'),
            fetch(`/api/v1/dm-modifications?type=${dmModFilterType}`)
        ]);

        if (statsResp.ok) {
            const sData = await statsResp.json();
            dmModificationStats = sData.stats;
        }

        if (listResp.ok) {
            const lData = await listResp.json();
            dmModificationsList = lData.modifications || [];
        }

        renderDMModificationsDashboard();
    } catch (e) {
        container.innerHTML = `
            <div style="padding:20px; color:var(--accent-red); background:rgba(239,68,68,0.1); border-radius:6px; margin:16px;">
                ⚠️ Impossible de charger les modifications DM: ${e.message}
            </div>
        `;
    }
}

function filterDMModifications(type) {
    dmModFilterType = type;
    loadDMModifications();
}

function renderDMModificationsDashboard() {
    const container = document.getElementById("table-container") || document.querySelector(".table-container");
    if (!container) return;

    const stats = dmModificationStats || {};
    const totalCount = stats.total_count ?? stats.total_modifications ?? 0;
    const subCount = stats.substantielle_count ?? 0;
    const inInstCount = stats.in_instruction_count ?? stats.en_instruction_count ?? 0;
    const appCount = stats.approuve_avenant_count ?? stats.approuve_count ?? 0;
    const totalFees = stats.total_fees_dzd ?? stats.total_fees_collected ?? 0;

    let html = `
        <!-- EN-TÊTE DU COCKPIT MODIFICATIONS DM -->
        <div style="padding:16px 20px; border-bottom:1px solid var(--border-color); background:var(--bg-surface);">
            <div style="display:flex; justify-content:space-between; align-items:center;">
                <div>
                    <h2 style="font-size:14px; font-weight:800; color:var(--text-main); margin:0; display:flex; align-items:center; gap:8px;">
                        <span>🔄</span> Modifications Post-Homologation &amp; Avenants aux Dispositifs Médicaux
                    </h2>
                    <p style="font-size:11px; color:var(--text-muted); margin:4px 0 0 0;">
                        Décret exécutif n° 20-324 (Articles 22 à 25) • Maîtrise des Changements ISO 13485 • Barème des Redevances Ordonnance 21-07
                    </p>
                </div>
                <div style="display:flex; gap:8px;">
                    <button class="btn-pill" style="background:var(--accent-blue); color:white; border:none;" onclick="openNewDMModificationModal()">➕ Nouvelle Modification</button>
                    <button class="btn-pill" onclick="loadDMModifications()">🔄 Actualiser</button>
                </div>
            </div>

            <!-- 4 CARTES KPI DU COCKPIT MODIFICATIONS -->
            <div style="display:grid; grid-template-columns:repeat(4, 1fr); gap:12px; margin-top:14px;">
                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:8px; padding:12px; border-left:4px solid var(--accent-blue);">
                    <div style="font-size:11px; font-weight:700; color:var(--text-muted);">TOTAL MODIFICATIONS</div>
                    <div style="font-size:22px; font-weight:900; color:var(--text-main); margin-top:4px;">${totalCount}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Enregistrées au registre DDM</div>
                </div>

                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:8px; padding:12px; border-left:4px solid #b45309;">
                    <div style="font-size:11px; font-weight:700; color:#b45309;">SUBSTANTIELLES (AVENANTS)</div>
                    <div style="font-size:22px; font-weight:900; color:#b45309; margin-top:4px;">${subCount}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Art. 23 • Redevance 45 000 DZD</div>
                </div>

                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:8px; padding:12px; border-left:4px solid #6366f1;">
                    <div style="font-size:11px; font-weight:700; color:#6366f1;">EN INSTRUCTION DDM</div>
                    <div style="font-size:22px; font-weight:900; color:#6366f1; margin-top:4px;">${inInstCount}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Commission &amp; évaluation technique</div>
                </div>

                <div style="background:var(--bg-card); border:1px solid var(--border-color); border-radius:8px; padding:12px; border-left:4px solid #059669;">
                    <div style="font-size:11px; font-weight:700; color:#059669;">AVENANTS DÉLIVRÉS</div>
                    <div style="font-size:22px; font-weight:900; color:#059669; margin-top:4px;">${appCount}</div>
                    <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Actes ES-REG-05-DM exécutoires</div>
                </div>
            </div>

            <!-- BARRE DE FILTRES -->
            <div style="display:flex; justify-content:space-between; align-items:center; margin-top:14px; padding-top:10px; border-top:1px dashed var(--border-color);">
                <div style="display:flex; align-items:center; gap:8px;">
                    <span style="font-size:11px; font-weight:700; color:var(--text-muted);">Filtrer par Type :</span>
                    <button class="btn-pill ${dmModFilterType === 'all' ? 'active' : ''}" style="font-size:11px; padding:3px 10px;" onclick="filterDMModifications('all')">Tous</button>
                    <button class="btn-pill ${dmModFilterType === 'SUBSTANTIELLE' ? 'active' : ''}" style="font-size:11px; padding:3px 10px;" onclick="filterDMModifications('SUBSTANTIELLE')">Substantielles (Avenants - 45k)</button>
                    <button class="btn-pill ${dmModFilterType === 'NON_SUBSTANTIELLE' ? 'active' : ''}" style="font-size:11px; padding:3px 10px;" onclick="filterDMModifications('NON_SUBSTANTIELLE')">Non-Substantielles (Déclarations - 15k)</button>
                </div>
                <div style="font-size:11px; color:var(--text-dim);">
                    Redevances cumulées : <strong style="color:var(--text-main);">${totalFees.toLocaleString('fr-FR', {minimumFractionDigits: 2})} DZD</strong>
                </div>
            </div>
        </div>

        <!-- TABLEAU DES MODIFICATIONS POST-HOMOLOGATION -->
        <div style="overflow-x:auto; padding:16px 20px;">
            <table class="data-table" style="width:100%; min-width:850px; border-collapse:collapse; font-size:12px;">
                <thead>
                    <tr>
                        <th style="width:12%;">Code</th>
                        <th style="width:18%;">Dispositif Médical Rattaché</th>
                        <th style="width:13%;">Type Réglementaire</th>
                        <th style="width:23%;">Objet &amp; Normes Piliers ISO</th>
                        <th style="width:10%;">Redevance BNA</th>
                        <th style="width:12%;">Statut / Avenant</th>
                        <th style="width:12%; text-align:right;">Actions</th>
                    </tr>
                </thead>
                <tbody>
    `;

    if (dmModificationsList.length === 0) {
        html += `
            <tr>
                <td colspan="7" style="text-align:center; padding:30px; color:var(--text-muted);">
                    Aucune modification post-homologation sous ce filtre.
                </td>
            </tr>
        `;
    } else {
        dmModificationsList.forEach(m => {
            const dm = m.medical_device || {};
            
            // Badge Type
            let typeBadge = '';
            if (m.modification_type === 'SUBSTANTIELLE') {
                typeBadge = `<span class="status-tag" style="background:#0f3b60; color:white; font-weight:bold;">Substantielle (Avenant)</span>`;
            } else {
                typeBadge = `<span class="status-tag" style="background:#059669; color:white; font-weight:bold;">Non-Substantielle (Décl.)</span>`;
            }

            // Statut & Avenant
            let statusBadge = '';
            switch (m.status) {
                case 'approuve_avenant':
                    statusBadge = `<span class="status-tag status-ok">✔ Avenant Délivré</span><div style="font-size:9.5px; color:#059669; font-weight:bold; margin-top:2px;">${escapeHTML(m.avenant_number || '')}</div>`;
                    break;
                case 'en_instruction':
                    statusBadge = `<span class="status-tag" style="background:#6366f1; color:white;">En Instruction DDM</span>`;
                    break;
                case 'depose':
                    statusBadge = `<span class="status-tag" style="background:#0284c7; color:white;">Déposé au Guichet</span>`;
                    break;
                case 'refuse':
                    statusBadge = `<span class="status-tag" style="background:#dc2626; color:white;">Rejeté</span>`;
                    break;
                default:
                    statusBadge = `<span class="status-tag">${escapeHTML(m.status)}</span>`;
            }

            // Normes ISO impactées
            const isoPills = [];
            if (m.impact_risk_iso14971) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 14971</span>');
            if (m.impact_biocompatibility_iso10993) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 10993</span>');
            if (m.impact_sterilization_iso11135) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 11135/11137</span>');
            if (m.impact_packaging_iso11607) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 11607</span>');
            if (m.impact_clinical_iso14155) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 14155</span>');
            if (m.impact_quality_iso13485) isoPills.push('<span class="status-tag" style="font-size:9px; background:#fee2e2; color:#991b1b; padding:1px 4px;">ISO 13485</span>');
            const isoDisplay = isoPills.length > 0 ? `<div style="display:flex; flex-wrap:wrap; gap:3px; margin-top:3px;">${isoPills.join('')}</div>` : `<div style="font-size:9.5px; color:var(--text-dim); margin-top:2px;">Aucun impact normatif majeur</div>`;

            // Bouton Scellement DT
            let sealAction = '';
            if (m.pdt_signature_seal) {
                sealAction = `<span class="status-tag status-ok" title="Sceau cryptographique SHA-256 : ${escapeHTML(m.pdt_signature_seal)}" style="font-size:10px; cursor:default;">🔏 Scellé DT</span>`;
            } else {
                sealAction = `<button class="btn-pill" style="font-size:11px; padding:3px 7px; background:#f59e0b; color:black; font-weight:bold; margin-right:4px;" data-mod-id="${escapeHTML(m.id)}" data-mod-code="${escapeHTML(m.modification_code)}" onclick="sealDMModification(this.dataset.modId, this.dataset.modCode)" title="Apposer le visa solennel du Pharmacien Directeur Technique">✍️ Sceller DT</button>`;
            }

            html += `
                <tr>
                    <td>
                        <strong style="color:var(--text-main); font-family:monospace;">${escapeHTML(m.modification_code)}</strong>
                        <div style="font-size:10px; color:var(--text-dim); margin-top:2px;">Code: <code>${escapeHTML(m.category_code || '')}</code></div>
                    </td>
                    <td>
                        <strong style="color:var(--text-main);">${escapeHTML(dm.commercial_name_fr || 'Dispositif Médical')}</strong>
                        <div style="font-size:10.5px; color:var(--text-dim); margin-top:2px;">
                            Réf: <code>${escapeHTML(dm.manufacturer_reference || 'N/A')}</code> • Classe <span class="status-tag" style="background:#0f3b60; color:white; font-size:9px;">${dm.dm_class || 'IIa'}</span>
                        </div>
                    </td>
                    <td>
                        ${typeBadge}
                    </td>
                    <td>
                        <div style="font-weight:600; color:var(--text-main);">${escapeHTML(m.title)}</div>
                        <div style="font-size:10.5px; color:var(--text-muted); margin-top:2px;">${escapeHTML(m.category_label || m.description || '')}</div>
                        ${isoDisplay}
                    </td>
                    <td>
                        <strong style="color:#0f3b60; font-size:11px;">${(m.fee_amount || 0).toLocaleString('fr-FR')} DZD</strong>
                        <div style="font-size:9.5px; color:var(--text-dim); margin-top:2px;">Réf: <code>${escapeHTML(m.fee_receipt_ref || 'N/A')}</code></div>
                    </td>
                    <td>
                        ${statusBadge}
                    </td>
                    <td style="text-align:right; white-space:nowrap;">
                        ${sealAction}
                        <button class="btn-pill" style="font-size:11px; padding:3px 8px; background:var(--accent-blue); color:white; border:none;" onclick="previewDMReport('ES-REG-05-DM', '${m.medical_device_id}', '${m.id}')" title="Générer et prévisualiser l'Avenant A4 ES-REG-05-DM">👁️ ES-05</button>
                    </td>
                </tr>
            `;
        });
    }

    html += `
                </tbody>
            </table>
        </div>
    `;

    container.innerHTML = html;
}

// ----------------------------------------------------------------------------
// GESTION DU FORMULAIRE NOUVELLE MODIFICATION DM
// ----------------------------------------------------------------------------

async function openNewDMModificationModal() {
    // 1. Charger la liste des DM si besoin
    if (!dmDevicesList || dmDevicesList.length === 0) {
        try {
            const resp = await fetch('/api/v1/medical-devices');
            if (resp.ok) {
                const data = await resp.json();
                dmDevicesList = data.medical_devices || data.devices || [];
            }
        } catch (e) {
            console.error(e);
        }
    }

    const selDM = document.getElementById("new-dm-mod-device-id");
    if (selDM) {
        selDM.innerHTML = dmDevicesList.map(d => `
            <option value="${d.id}">${escapeHTML(d.commercial_name_fr)} (${d.manufacturer_reference || 'Réf N/A'} - Classe ${d.dm_class})</option>
        `).join('');
    }

    // 2. Charger les catégories si pas encore fait
    if (!dmCategoriesList || dmCategoriesList.length === 0) {
        try {
            const catResp = await fetch('/api/v1/dm-modifications/categories');
            if (catResp.ok) {
                const catData = await catResp.json();
                dmCategoriesList = catData.categories || [];
            }
        } catch (e) {
            console.error(e);
        }
    }
    populateDMModCategories();

    // 3. Code par défaut
    const codeInput = document.getElementById("new-dm-mod-code");
    if (codeInput) {
        codeInput.value = `MOD-DM-2026-${String(dmModificationsList.length + 1).padStart(3, '0')}`;
    }

    onDMModTypeChange();
    document.getElementById("modal-dm-modification-new").classList.add("open");
}

function populateDMModCategories() {
    const catSel = document.getElementById("new-dm-mod-category");
    const modType = document.getElementById("new-dm-mod-type").value;
    if (!catSel) return;

    const filtered = dmCategoriesList.filter(c => c.type === modType);
    catSel.innerHTML = filtered.map(c => `
        <option value="${c.code}" data-sub="${c.is_substantielle}">${c.code} — ${escapeHTML(c.title)}</option>
    `).join('');
}

function onDMModTypeChange() {
    const modType = document.getElementById("new-dm-mod-type").value;
    const feeInput = document.getElementById("new-dm-mod-fee");
    if (feeInput) {
        feeInput.value = modType === 'SUBSTANTIELLE' ? '45 000.00 DZD' : '15 000.00 DZD';
    }
    populateDMModCategories();
}

function onDMModCategoryChange() {
    const catSel = document.getElementById("new-dm-mod-category");
    const selectedCode = catSel.value;
    const found = dmCategoriesList.find(c => c.code === selectedCode);
    if (found) {
        const titleInput = document.getElementById("new-dm-mod-title");
        if (titleInput && !titleInput.value) {
            titleInput.value = found.title;
        }
        // Pré-cocher les normes ISO correspondantes
        if (selectedCode === 'DM_SUB_02') {
            document.getElementById("new-dm-mod-iso10993").checked = true;
            document.getElementById("new-dm-mod-iso14971").checked = true;
        } else if (selectedCode === 'DM_SUB_03') {
            document.getElementById("new-dm-mod-iso11135").checked = true;
            document.getElementById("new-dm-mod-iso14971").checked = true;
        } else if (selectedCode === 'DM_SUB_04') {
            document.getElementById("new-dm-mod-iso11607").checked = true;
        } else if (selectedCode === 'DM_SUB_05') {
            document.getElementById("new-dm-mod-iso13485").checked = true;
        } else if (selectedCode === 'DM_SUB_06') {
            document.getElementById("new-dm-mod-iso14155").checked = true;
        }
    }
}

async function submitNewDMModification(event) {
    if (event) event.preventDefault();

    const catSel = document.getElementById("new-dm-mod-category");
    const catCode = catSel.value;
    const foundCat = dmCategoriesList.find(c => c.code === catCode);
    const catLabel = foundCat ? foundCat.title : catCode;

    const payload = {
        medical_device_id: document.getElementById("new-dm-mod-device-id").value,
        modification_code: document.getElementById("new-dm-mod-code").value,
        modification_type: document.getElementById("new-dm-mod-type").value,
        category_code: catCode,
        category_label: catLabel,
        title: document.getElementById("new-dm-mod-title").value,
        description: document.getElementById("new-dm-mod-desc").value,
        justification: document.getElementById("new-dm-mod-justif").value,
        current_state: document.getElementById("new-dm-mod-curr").value,
        proposed_state: document.getElementById("new-dm-mod-prop").value,
        impact_risk_iso14971: document.getElementById("new-dm-mod-iso14971").checked,
        impact_biocompatibility_iso10993: document.getElementById("new-dm-mod-iso10993").checked,
        impact_sterilization_iso11135: document.getElementById("new-dm-mod-iso11135").checked,
        impact_packaging_iso11607: document.getElementById("new-dm-mod-iso11607").checked,
        impact_clinical_iso14155: document.getElementById("new-dm-mod-iso14155").checked,
        impact_quality_iso13485: document.getElementById("new-dm-mod-iso13485").checked,
        fee_receipt_ref: document.getElementById("new-dm-mod-receipt").value,
    };

    try {
        const resp = await fetch('/api/v1/dm-modifications', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur création modification");
        }
        closeModal('modal-dm-modification-new');
        showNotifyModal("Modification Enregistrée", "La demande de modification a été inscrite au registre post-homologation DDM.", "✅", "OK");
        loadDMModifications();
    } catch (e) {
        showToast("Erreur: " + e.message, "error");
    }
}

async function sealDMModification(modID, modCode) {
    const ok = await showConfirmModal(
        "Engagement Solennel (21 CFR Part 11 / Décret 20-324)",
        `En tant que Pharmacien Directeur Technique, certifiez-vous que la modification ${modCode} a fait l'objet d'une maîtrise des changements rigoureuse (ISO 13485) et que les rapports techniques associés sont conformes aux exigences de l'ANPP ?\n\nCette action génèrera une empreinte cryptographique SHA-256 infalsifiable.`,
        { icon: "🔏", confirmText: "Certifier & Sceller" }
    );
    if (!ok) return;

    try {
        const resp = await fetch(`/api/v1/dm-modifications/${modID}/seal`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                solemn_declaration: true,
                decision_miph: "DEC-MIPH-PDT-2022-7714",
                notes: "Visa de conformité technique et réglementaire apposé par le Pharmacien DT."
            })
        });
        if (!resp.ok) {
            const err = await resp.json();
            throw new Error(err.message || "Erreur scellement");
        }
        const data = await resp.json();
        showNotifyModal("Modification Scellée (21 CFR Part 11)", `La modification ${modCode} a été scellée avec succès par le Pharmacien DT.<br><br>Sceau cryptographique :<br><code>${data.seal}</code>`, "🔏", "OK");
        loadDMModifications();
    } catch (e) {
        showToast("Erreur lors du scellement : " + e.message, "error");
    }
}

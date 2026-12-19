// =============================================================================
// Jalon 3.1 : Copilote IA Réglementaire & Assistant Pharmaceutique Intégré
// Option Commerciale & Modulaire (gated par ai_assistant_enabled)
// Human-in-the-Loop · Souveraineté Loi 18-07 · Traçabilité ALCOA+
// =============================================================================

window._copilotState = {
    tab: 'draft', // draft | sop | audit | translate | history | governance
    settings: null,
    lastGeneration: null,
    dossiers: [],
    medicines: [],
    dms: [],
    generations: [],
    glossary: []
};

function escCopilot(s) {
    return String(s == null ? '' : s)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

async function openCopilotModal(initialTab) {
    if (window.tenantFeatures && window.tenantFeatures.ai_assistant_enabled === false) {
        showNotifyModal(
            'Option Commerciale — Copilote IA Réglementaire',
            '<p style="margin-bottom:8px;">Le module <strong>✨ Copilote IA Réglementaire (Jalon 3.1)</strong> est une option commerciale non activée sur votre abonnement actuel.</p><p style="font-size:12px; color:var(--text-dim);">Contactez votre Administrateur ou l\'Éditeur SANAD PHARMA pour l\'activer.</p>',
            '🔒',
            'Fermer'
        );
        return;
    }
    if (initialTab) window._copilotState.tab = initialTab;
    openModal('modal-ai-copilot');
    await loadCopilotBootstrap();
    renderCopilotTab();
}

async function loadCopilotBootstrap() {
    try {
        const [stRes, dosRes, medRes, dmRes] = await Promise.all([
            fetch('/api/v1/copilot/settings', { credentials: 'include' }),
            fetch('/api/v1/dossiers', { credentials: 'include' }).catch(() => null),
            fetch('/api/v1/medicines', { credentials: 'include' }).catch(() => null),
            fetch('/api/v1/medical-devices', { credentials: 'include' }).catch(() => null)
        ]);
        if (stRes && stRes.ok) {
            window._copilotState.settings = await stRes.json();
        }
        if (dosRes && dosRes.ok) {
            const d = await dosRes.json();
            window._copilotState.dossiers = Array.isArray(d) ? d : (d.dossiers || []);
        }
        if (medRes && medRes.ok) {
            const m = await medRes.json();
            window._copilotState.medicines = Array.isArray(m) ? m : (m.medicines || []);
        }
        if (dmRes && dmRes.ok) {
            const dm = await dmRes.json();
            window._copilotState.dms = Array.isArray(dm) ? dm : (dm.medical_devices || dm.devices || []);
        }
        updateCopilotModeBadge();
    } catch (e) {
        console.warn('[Copilote IA] Bootstrap warning:', e);
    }
}

function updateCopilotModeBadge() {
    const badge = document.getElementById('copilot-mode-badge');
    const st = window._copilotState.settings;
    if (!badge || !st) return;
    if (st.effective_mode === 'ollama_sovereign') {
        badge.textContent = '🛡️ Souverain Ollama (' + (st.model_name || 'local') + ')';
        badge.style.background = '#dcfce7';
        badge.style.color = '#166534';
    } else if (st.effective_mode === 'cloud_consented') {
        badge.textContent = '☁️ Cloud Consenti (' + (st.model_name || st.provider) + ')';
        badge.style.background = '#e0f2fe';
        badge.style.color = '#075985';
    } else {
        badge.textContent = '🔒 Souverain Local (Hors-Ligne · Loi 18-07)';
        badge.style.background = '#fef3c7';
        badge.style.color = '#92400e';
    }
}

function switchCopilotTab(tab) {
    window._copilotState.tab = tab;
    document.querySelectorAll('#copilot-tabs .btn-pill').forEach(btn => {
        btn.classList.toggle('btn-primary', btn.dataset.tab === tab);
    });
    renderCopilotTab();
}

function renderCopilotTab() {
    const body = document.getElementById('copilot-body');
    if (!body) return;
    const tab = window._copilotState.tab;
    document.querySelectorAll('#copilot-tabs .btn-pill').forEach(btn => {
        btn.classList.toggle('btn-primary', btn.dataset.tab === tab);
    });

    if (tab === 'draft') {
        renderCopilotDraftUI(body);
    } else if (tab === 'sop') {
        renderCopilotSOPUI(body);
    } else if (tab === 'audit') {
        renderCopilotAuditUI(body);
    } else if (tab === 'translate') {
        renderCopilotTranslateUI(body);
    } else if (tab === 'history') {
        renderCopilotHistoryUI(body);
    } else if (tab === 'governance') {
        renderCopilotGovernanceUI(body);
    }
}

function formatCopilotDossierLabel(d) {
    const st = window._copilotState;
    const code = d.dossier_code || d.internal_reference || d.reference_code || (d.id ? d.id.slice(0, 8) : 'Dossier');
    const proc = d.procedure_code || d.procedure_type || d.product_type || 'CTD';
    let prod = d.product_name || '';
    if (!prod && d.medicine_id) {
        const m = (st.medicines || []).find(x => x.id === d.medicine_id);
        if (m) prod = m.brand_name_fr || m.dci_fr || '';
    }
    if (!prod && d.medical_device_id) {
        const dm = (st.dms || []).find(x => x.id === d.medical_device_id);
        if (dm) prod = dm.commercial_name_fr || '';
    }
    return code + ' — ' + proc + (prod ? ' · ' + prod : '');
}

function formatCopilotMedicineLabel(m) {
    const name = m.brand_name_fr || m.dci_fr || m.id;
    const extra = [m.dosage_fr || m.strength, m.pharmaceutical_form_fr].filter(Boolean).join(' · ');
    return extra ? `${name} (${extra})` : name;
}

function formatCopilotDMLabel(d) {
    const name = d.commercial_name_fr || d.id;
    const cls = d.dm_class || d.risk_class || '';
    return cls ? `${name} (Classe ${cls})` : name;
}

function renderCopilotDraftUI(body) {
    const st = window._copilotState;
    const dosOpts = st.dossiers.map(d => `<option value="${escCopilot(d.id)}">${escCopilot(formatCopilotDossierLabel(d))}</option>`).join('');
    const medOpts = st.medicines.map(m => `<option value="${escCopilot(m.id)}">${escCopilot(formatCopilotMedicineLabel(m))}</option>`).join('');
    const dmOpts = st.dms.map(d => `<option value="${escCopilot(d.id)}">${escCopilot(formatCopilotDMLabel(d))}</option>`).join('');

    body.innerHTML = `
        <div class="mf-grid-2" style="gap:12px;">
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Type de document</label>
                <select id="cp-draft-type" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="ctd_draft">Dossier CTD Médicament (Modules 1 à 5)</option>
                    <option value="dm_draft">Dossier Technique Dispositif Médical (DM)</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Rubrique cible</label>
                <select id="cp-draft-section" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="2.3">2.3 — Synthèse Globale Qualité (QOS)</option>
                    <option value="3.2.P.2">3.2.P.2 — Développement Pharmaceutique &amp; Galénique</option>
                    <option value="3.2.P.3">3.2.P.3 — Procédé de Fabrication &amp; IPC</option>
                    <option value="3.2.P.5">3.2.P.5 — Contrôle du Produit Fini &amp; Méthodes</option>
                    <option value="3.2.P.8">3.2.P.8 — Revue des Études de Stabilité</option>
                    <option value="1.P.1">1.P.1 — Résumé des Caractéristiques du Produit (RCP)</option>
                    <option value="1.P.2">1.P.2 — Notice Patient</option>
                    <option value="DM.T.1">DM.T.1 — Description Technique &amp; Exigences Essentielles</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Dossier CTD (contexte auto)</label>
                <select id="cp-draft-dossier" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="">— Aucun / Sélection manuelle —</option>${dosOpts}
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Médicament ou DM</label>
                <select id="cp-draft-med" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="">— Sélectionner un produit —</option>${medOpts}
                </select>
                <select id="cp-draft-dm" style="width:100%; min-height:38px; padding:6px 8px; margin-top:6px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="">— Ou un Dispositif Médical —</option>${dmOpts}
                </select>
            </div>
        </div>
        <div class="mf-grid-2" style="gap:12px; margin-top:10px;">
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Action rédactionnelle</label>
                <select id="cp-draft-action" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="generate">✨ Générer un premier projet (Draft v0.1)</option>
                    <option value="reformulate">🖊️ Reformuler en style institutionnel ANPP</option>
                    <option value="justify">🧪 Développer un argumentaire scientifique</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Consignes spécifiques (optionnel)</label>
                <input type="text" id="cp-draft-instr" placeholder="Ex. Zone climatique IVa, bioéquivalence..." style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
            </div>
        </div>
        <div style="margin-top:10px;">
            <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Texte existant à reformuler / enrichir (optionnel)</label>
            <textarea id="cp-draft-existing" rows="3" placeholder="Collez ici un paragraphe existant..." style="width:100%; padding:8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);"></textarea>
        </div>
        <div style="margin-top:12px; display:flex; gap:8px; flex-wrap:wrap; align-items:center;">
            <button type="button" class="btn-pill btn-primary" onclick="submitCopilotDraft()">✨ Générer Draft v0.1 (Suggestion IA)</button>
            <span style="font-size:11px; color:var(--text-dim);">Garde-fou ALCOA+ : marqueur obligatoire « Draft v0.1 - Suggestion IA », aucune auto-approbation.</span>
        </div>
        <div id="cp-draft-result" style="margin-top:12px;"></div>
    `;
}

async function submitCopilotDraft() {
    const resBox = document.getElementById('cp-draft-result');
    if (resBox) resBox.innerHTML = '<div style="padding:12px; color:var(--text-dim);">⏳ Génération du brouillon réglementaire en cours...</div>';
    try {
        const resp = await fetch('/api/v1/copilot/draft', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                target_type: document.getElementById('cp-draft-type').value,
                section_code: document.getElementById('cp-draft-section').value,
                dossier_id: document.getElementById('cp-draft-dossier').value,
                medicine_id: document.getElementById('cp-draft-med').value,
                medical_device_id: document.getElementById('cp-draft-dm').value,
                action: document.getElementById('cp-draft-action').value,
                existing_text: document.getElementById('cp-draft-existing').value,
                instructions: document.getElementById('cp-draft-instr').value
            })
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Erreur de génération', 'error');
            if (resBox) resBox.innerHTML = '';
            return;
        }
        window._copilotState.lastGeneration = data;
        renderGenerationCard(resBox, data);
        showToast('Draft v0.1 généré et tracé en Audit Trail', 'success');
    } catch (e) {
        showToast('Erreur réseau Copilote IA', 'error');
    }
}

function renderCopilotSOPUI(body) {
    body.innerHTML = `
        <div class="mf-grid-2" style="gap:12px;">
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Modèle SOP BPF / GAMP 5 (7 sections)</label>
                <select id="cp-sop-tpl" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="deviation_capa">Gestion des Déviations &amp; CAPA (+VOE)</option>
                    <option value="lot_release">Libération des Lots Pharmaceutiques (BPF / DCE)</option>
                    <option value="stability_review">Revue Périodique des Études de Stabilité (ICH Q1A)</option>
                    <option value="equipment_qualification">Qualification d'Équipements (QI / QO / QP)</option>
                    <option value="analytical_qc">Contrôle Qualité Analytique &amp; Gestion OOS/OOT</option>
                    <option value="lot_recall">Procédure de Rappel de Lots sous 24h (ANPP)</option>
                    <option value="custom">Procédure personnalisée</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Intitulé de la SOP (optionnel)</label>
                <input type="text" id="cp-sop-title" placeholder="Ex. SOP-AQ-014 — Gestion des excursions chaîne du froid" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Département propriétaire</label>
                <input type="text" id="cp-sop-dept" value="Assurance Qualité (AQ)" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Site / Unité</label>
                <input type="text" id="cp-sop-site" placeholder="Ex. Unité de Fabrication Solides — Alger" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
            </div>
        </div>
        <div style="margin-top:10px;">
            <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Exigences spécifiques à intégrer</label>
            <textarea id="cp-sop-reqs" rows="2" placeholder="Ex. Double signature PDT 21 CFR Part 11, délai de notification 24h..." style="width:100%; padding:8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);"></textarea>
        </div>
        <div style="margin-top:12px;">
            <button type="button" class="btn-pill btn-primary" onclick="submitCopilotSOP()">📋 Générer la SOP BPF (7 sections)</button>
        </div>
        <div id="cp-sop-result" style="margin-top:12px;"></div>
    `;
}

async function submitCopilotSOP() {
    const resBox = document.getElementById('cp-sop-result');
    if (resBox) resBox.innerHTML = '<div style="padding:12px; color:var(--text-dim);">⏳ Rédaction de la SOP BPF en cours...</div>';
    try {
        const resp = await fetch('/api/v1/copilot/sop', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                template_key: document.getElementById('cp-sop-tpl').value,
                title: document.getElementById('cp-sop-title').value,
                department: document.getElementById('cp-sop-dept').value,
                site_name: document.getElementById('cp-sop-site').value,
                specific_requirements: document.getElementById('cp-sop-reqs').value
            })
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Erreur de génération SOP', 'error');
            return;
        }
        renderGenerationCard(resBox, data);
        showToast('SOP BPF générée (Draft v0.1)', 'success');
    } catch (e) {
        showToast('Erreur réseau génération SOP', 'error');
    }
}

function renderCopilotAuditUI(body) {
    const st = window._copilotState;
    const dosOpts = st.dossiers.map(d => `<option value="${escCopilot(d.id)}">${escCopilot(formatCopilotDossierLabel(d))}</option>`).join('');
    const dmOpts = st.dms.map(d => `<option value="${escCopilot(d.id)}">${escCopilot(formatCopilotDMLabel(d))}</option>`).join('');
    body.innerHTML = `
        <div class="mf-grid-2" style="gap:12px;">
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Dossier CTD à auditer</label>
                <select id="cp-audit-dossier" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="">— Audit transversal certificats BPF —</option>${dosOpts}
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Ou Dispositif Médical (DM)</label>
                <select id="cp-audit-dm" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="">— Aucun DM sélectionné —</option>${dmOpts}
                </select>
            </div>
        </div>
        <div style="margin-top:12px;">
            <button type="button" class="btn-pill btn-primary" onclick="submitCopilotAudit()">🔍 Lancer l'Audit de Cohérence Multi-Rubriques</button>
        </div>
        <div id="cp-audit-result" style="margin-top:12px;"></div>
    `;
}

async function submitCopilotAudit() {
    const resBox = document.getElementById('cp-audit-result');
    if (resBox) resBox.innerHTML = '<div style="padding:12px; color:var(--text-dim);">⏳ Analyse croisée des rubriques, certificats BPF et parité FR↔AR...</div>';
    try {
        const resp = await fetch('/api/v1/copilot/coherence-audit', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                dossier_id: document.getElementById('cp-audit-dossier').value,
                medical_device_id: document.getElementById('cp-audit-dm').value
            })
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Erreur audit cohérence', 'error');
            return;
        }
        const scoreColor = data.score >= 80 ? '#16a34a' : (data.score >= 50 ? '#d97706' : '#dc2626');
        const rowsHtml = (data.findings || []).map(f => {
            const sevColor = f.severity === 'critique' ? '#dc2626' : (f.severity === 'majeur' ? '#d97706' : (f.severity === 'conforme' ? '#16a34a' : '#2563eb'));
            return `<div style="padding:8px 10px; border-left:4px solid ${sevColor}; background:var(--bg-surface); border-radius:6px; margin-bottom:8px;">
                <div style="font-size:12px; font-weight:700; color:${sevColor};">[${escCopilot(f.severity).toUpperCase()}] ${escCopilot(f.category)}</div>
                <div style="font-size:12px; margin-top:2px;">${escCopilot(f.message)}</div>
                <div style="font-size:11px; color:var(--text-dim); margin-top:2px;">💡 ${escCopilot(f.recommendation)}</div>
            </div>`;
        }).join('');
        resBox.innerHTML = `
            <div style="padding:10px 12px; border:1px solid var(--border-color); border-radius:8px; margin-bottom:10px; display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px;">
                <span style="font-weight:800; font-size:13px;">Score de préparation réglementaire : <span style="color:${scoreColor};">${data.score} / 100</span></span>
                <button type="button" class="btn-pill" onclick="saveCopilotGenerationToGED('${escCopilot(data.generation.id)}')">💾 Archiver en GED (Brouillon v0.1)</button>
            </div>
            ${rowsHtml}
        `;
        showToast('Audit de cohérence terminé (' + data.score + '/100)', 'success');
    } catch (e) {
        showToast('Erreur réseau audit cohérence', 'error');
    }
}

async function renderCopilotTranslateUI(body) {
    body.innerHTML = `
        <div class="mf-grid-3" style="gap:10px;">
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Langue source</label>
                <select id="cp-tr-src-lang" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="fr">🇫🇷 Français</option>
                    <option value="ar">🇩🇿 Arabe</option>
                    <option value="en">🇬🇧 Anglais</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Langue cible</label>
                <select id="cp-tr-dst-lang" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="ar">🇩🇿 Arabe (Notice / RCP ANPP)</option>
                    <option value="fr">🇫🇷 Français</option>
                    <option value="en">🇬🇧 Anglais</option>
                </select>
            </div>
            <div>
                <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Contexte documentaire</label>
                <select id="cp-tr-ctx" style="width:100%; min-height:38px; padding:6px 8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
                    <option value="notice_1p2">Notice Patient (1.P.2)</option>
                    <option value="rcp_1p1">RCP (1.P.1)</option>
                    <option value="etiquette">Étiquetage (1.P.3)</option>
                    <option value="dm_notice">Notice Dispositif Médical</option>
                </select>
            </div>
        </div>
        <div style="margin-top:10px;">
            <label style="display:block; font-size:11.5px; font-weight:700; margin-bottom:4px;">Texte pharmaceutique à traduire</label>
            <textarea id="cp-tr-text" rows="3" placeholder="Ex. Comprimé pelliculé — Voie orale — À conserver à une température ne dépassant pas 25 °C..." style="width:100%; padding:8px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);"></textarea>
        </div>
        <div style="margin-top:10px; display:flex; gap:8px; flex-wrap:wrap;">
            <button type="button" class="btn-pill btn-primary" onclick="submitCopilotTranslate()">🌐 Traduire &amp; Aligner Terminologie ANPP</button>
            <input type="text" id="cp-glossary-search" placeholder="🔎 Filtrer le glossaire FR/AR/EN..." oninput="loadCopilotGlossary(this.value)" style="flex:1; min-width:180px; min-height:36px; padding:4px 10px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-panel); color:var(--text-main);">
        </div>
        <div id="cp-tr-result" style="margin-top:12px;"></div>
        <div id="cp-glossary-box" style="margin-top:12px;"></div>
    `;
    await loadCopilotGlossary('');
}

async function loadCopilotGlossary(q) {
    const box = document.getElementById('cp-glossary-box');
    if (!box) return;
    try {
        const resp = await fetch('/api/v1/copilot/glossary?q=' + encodeURIComponent(q || ''), { credentials: 'include' });
        if (!resp.ok) return;
        const data = await resp.json();
        const rows = (data.terms || []).slice(0, 15).map(t => `
            <tr>
                <td style="padding:5px 8px; font-size:11px; color:var(--text-dim);">${escCopilot(t.category)}</td>
                <td style="padding:5px 8px; font-size:12px; font-weight:600;">${escCopilot(t.fr)}</td>
                <td style="padding:5px 8px; font-size:12.5px; direction:rtl; text-align:right;">${escCopilot(t.ar)}</td>
                <td style="padding:5px 8px; font-size:11.5px;">${escCopilot(t.en)}</td>
            </tr>
        `).join('');
        box.innerHTML = `
            <div style="font-size:11.5px; font-weight:700; margin-bottom:6px;">📖 Glossaire Pharmaceutique Officiel (${data.total || 0} termes)</div>
            <div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; border:1px solid var(--border-color);">
                <thead><tr style="background:var(--bg-surface);"><th style="padding:6px 8px; text-align:left;">Catégorie</th><th style="padding:6px 8px; text-align:left;">Français</th><th style="padding:6px 8px; text-align:right;">العربية</th><th style="padding:6px 8px; text-align:left;">English</th></tr></thead>
                <tbody>${rows}</tbody>
            </table></div>
        `;
    } catch (e) {}
}

async function submitCopilotTranslate() {
    const resBox = document.getElementById('cp-tr-result');
    const txt = document.getElementById('cp-tr-text').value.trim();
    if (!txt) {
        showToast('Veuillez saisir un texte à traduire', 'warning');
        return;
    }
    if (resBox) resBox.innerHTML = '<div style="padding:10px; color:var(--text-dim);">⏳ Traduction médicale en cours...</div>';
    try {
        const resp = await fetch('/api/v1/copilot/translate', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                source_lang: document.getElementById('cp-tr-src-lang').value,
                target_lang: document.getElementById('cp-tr-dst-lang').value,
                doc_context: document.getElementById('cp-tr-ctx').value,
                source_text: txt
            })
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Erreur traduction', 'error');
            return;
        }
        renderGenerationCard(resBox, data.generation);
        showToast('Traduction médicale générée', 'success');
    } catch (e) {
        showToast('Erreur réseau traduction', 'error');
    }
}

async function renderCopilotHistoryUI(body) {
    body.innerHTML = '<div style="padding:12px; color:var(--text-dim);">⏳ Chargement de l\'historique ALCOA+...</div>';
    try {
        const resp = await fetch('/api/v1/copilot/generations', { credentials: 'include' });
        const data = await resp.json();
        const list = data.generations || [];
        if (list.length === 0) {
            body.innerHTML = '<div style="padding:16px; text-align:center; color:var(--text-dim);">Aucune génération IA enregistrée pour cette organisation.</div>';
            return;
        }
        const rows = list.map(g => `
            <tr>
                <td style="padding:6px 8px; font-size:11px;">${escCopilot(new Date(g.created_at).toLocaleString('fr-FR'))}</td>
                <td style="padding:6px 8px; font-size:11.5px; font-weight:700;">${escCopilot(g.title)}</td>
                <td style="padding:6px 8px; font-size:11px;">${escCopilot(g.provider)} / ${escCopilot(g.model_name)}</td>
                <td style="padding:6px 8px; font-size:10.5px; font-family:monospace;">${escCopilot((g.prompt_hash || '').slice(0, 12))}…</td>
                <td style="padding:6px 8px;">
                    ${g.saved_ged_document_id
                        ? '<span style="color:#16a34a; font-size:11px; font-weight:700;">✅ Brouillon GED</span>'
                        : `<button type="button" class="btn-pill" style="font-size:11px;" onclick="saveCopilotGenerationToGED('${escCopilot(g.id)}')">💾 Vers GED</button>`}
                </td>
            </tr>
        `).join('');
        body.innerHTML = `
            <div class="table-scroll-x"><table style="width:100%; border-collapse:collapse; border:1px solid var(--border-color);">
                <thead><tr style="background:var(--bg-surface);"><th style="padding:6px 8px; text-align:left;">Date</th><th style="padding:6px 8px; text-align:left;">Document</th><th style="padding:6px 8px; text-align:left;">Moteur IA</th><th style="padding:6px 8px; text-align:left;">Prompt SHA-256</th><th style="padding:6px 8px; text-align:left;">GED</th></tr></thead>
                <tbody>${rows}</tbody>
            </table></div>
        `;
    } catch (e) {
        body.innerHTML = '<div style="color:#dc2626;">Erreur de chargement de l\'historique.</div>';
    }
}

function renderCopilotGovernanceUI(body) {
    const st = window._copilotState.settings || { sovereign_only: true, cloud_consent_granted: false };
    body.innerHTML = `
        <div style="background:var(--bg-surface); border:1px solid var(--border-color); border-left:4px solid #2563eb; border-radius:8px; padding:14px;">
            <div style="font-weight:800; font-size:13px; margin-bottom:6px;">🛡️ Gouvernance Souveraine &amp; Loi 18-07 (Human-in-the-Loop)</div>
            <p style="font-size:12px; color:var(--text-dim); margin-bottom:12px;">
                Par défaut, le Copilote IA fonctionne en <strong>mode 100 % Souverain</strong> (moteur local déterministe ou Ollama On-Premise).
                Les données confidentielles <strong>3.2.S (Secret Industriel API)</strong> ne sont <strong>jamais</strong> transmises vers un fournisseur Cloud externe.
            </p>
            <label style="display:flex; align-items:center; gap:8px; font-size:12.5px; margin-bottom:10px; cursor:pointer;">
                <input type="checkbox" id="cp-gov-sovereign" ${st.sovereign_only ? 'checked' : ''} onchange="if(this.checked) document.getElementById('cp-gov-cloud').checked=false;">
                <span><strong>Mode Souverain Strict (recommandé)</strong> — Bloquer tout appel API Cloud externe</span>
            </label>
            <label style="display:flex; align-items:center; gap:8px; font-size:12.5px; margin-bottom:14px; cursor:pointer;">
                <input type="checkbox" id="cp-gov-cloud" ${st.cloud_consent_granted ? 'checked' : ''} onchange="if(this.checked) document.getElementById('cp-gov-sovereign').checked=false;">
                <span><strong>Consentement Cloud explicite</strong> — Autoriser Gemini/OpenAI (hors sections 3.2.S)</span>
            </label>
            <button type="button" class="btn-pill btn-primary" onclick="saveCopilotGovernance()">💾 Enregistrer la politique IA</button>
        </div>
    `;
}

async function saveCopilotGovernance() {
    try {
        const resp = await fetch('/api/v1/copilot/settings', {
            method: 'PUT',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                sovereign_only: !!document.getElementById('cp-gov-sovereign').checked,
                cloud_consent_granted: !!document.getElementById('cp-gov-cloud').checked
            })
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Accès réservé au PDT ou Admin Labo', 'error');
            return;
        }
        window._copilotState.settings = data;
        updateCopilotModeBadge();
        showToast('Politique de souveraineté IA enregistrée (Audit Trail)', 'success');
    } catch (e) {
        showToast('Erreur réseau gouvernance IA', 'error');
    }
}

function renderGenerationCard(container, gen) {
    if (!container || !gen) return;
    container.innerHTML = `
        <div style="border:1px solid var(--border-color); border-radius:8px; overflow:hidden;">
            <div style="background:var(--bg-surface); padding:8px 12px; display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px; border-bottom:1px solid var(--border-color);">
                <div style="font-size:11.5px;">
                    <span style="background:#fef3c7; color:#92400e; padding:2px 7px; border-radius:10px; font-weight:700;">${escCopilot(gen.watermark_label || 'Draft v0.1 - Suggestion IA')}</span>
                    <span style="margin-left:6px; color:var(--text-dim);">Moteur : ${escCopilot(gen.provider)} (${escCopilot(gen.model_name)}) · SHA-256 : <code>${escCopilot((gen.prompt_hash || '').slice(0, 10))}…</code></span>
                </div>
                <div style="display:flex; gap:6px; flex-wrap:wrap;">
                    <button type="button" class="btn-pill" style="font-size:11px;" onclick="copyCopilotText()">📋 Copier</button>
                    <button type="button" class="btn-pill btn-primary" style="font-size:11px;" onclick="saveCopilotGenerationToGED('${escCopilot(gen.id)}')">💾 Enregistrer en GED (Brouillon v0.1)</button>
                </div>
            </div>
            <pre id="cp-last-output" style="margin:0; padding:12px; white-space:pre-wrap; font-family:inherit; font-size:12.5px; line-height:1.5; max-height:360px; overflow-y:auto; background:var(--bg-panel);">${escCopilot(gen.content_markdown || '')}</pre>
        </div>
    `;
}

async function copyCopilotText() {
    const el = document.getElementById('cp-last-output');
    if (!el) return;
    try {
        await navigator.clipboard.writeText(el.textContent || '');
        showToast('Brouillon copié dans le presse-papiers', 'success');
    } catch (e) {
        showToast('Sélectionnez le texte pour le copier', 'info');
    }
}

async function saveCopilotGenerationToGED(genId) {
    try {
        const resp = await fetch('/api/v1/copilot/generations/' + encodeURIComponent(genId) + '/save-ged', {
            method: 'POST',
            credentials: 'include'
        });
        const data = await resp.json();
        if (!resp.ok) {
            showToast(data.error || 'Échec de sauvegarde en GED', 'error');
            return;
        }
        showToast('Enregistré en GED comme BROUILLON v0.1 (' + (data.document_code || 'GED') + ') — Validation pharmacien requise', 'success');
    } catch (e) {
        showToast('Erreur réseau sauvegarde GED', 'error');
    }
}

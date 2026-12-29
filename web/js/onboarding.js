// ============================================================================
// Jalon 3.11 : Assistant de Démarrage GxP (5 Étapes) & Import Massif DE/DH
// + Pack Vivant GED (ZIP & Glisser-Déposer) + PV de Mise en Production PDF
// ============================================================================

let latestOnboardingStatus = null;
let legacyImportPreviewData = null;

function escapeOnbHtml(str) {
    return String(str == null ? '' : str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

async function refreshTenantOnboardingBadge() {
    const btn = document.getElementById('btn-tenant-onboarding');
    if (!btn) return;
    if (typeof hasRole !== 'function' || !hasRole('admin_laboratoire', 'directeur_technique', 'pharmacien_assistant', 'responsable_ar')) {
        btn.style.display = 'none';
        return;
    }
    try {
        const res = await fetch('/api/v1/tenant/onboarding-status');
        if (!res.ok) {
            btn.style.display = 'none';
            return;
        }
        const st = await res.json();
        latestOnboardingStatus = st;
        btn.style.display = '';
        if (st.all_done) {
            btn.innerHTML = '🚀 <span class="hdr-btn-label">Onboarding GxP (5/5)</span>';
        } else {
            btn.innerHTML = `🚀 <span class="hdr-btn-label">Démarrage GxP (${st.completed_count}/${st.total_count})</span>`;
            if (!sessionStorage.getItem('sanad_onb_shown')) {
                sessionStorage.setItem('sanad_onb_shown', '1');
                openTenantOnboardingModal(st);
            }
        }
    } catch (_) {
        btn.style.display = 'none';
    }
}

function triggerOnboardingStepAction(key) {
    closeModal('modal-tenant-onboarding');
    switch (key) {
        case 'security':
        case '2fa':
            if (typeof open2FAModal === 'function') {
                open2FAModal();
            } else if (typeof openProfileModal === 'function') {
                openProfileModal();
            }
            break;
        case 'establishment':
        case 'team':
            if (typeof switchDomainModule === 'function') switchDomainModule('ref');
            if (typeof loadRefSection === 'function') loadRefSection('establishments');
            break;
        case 'portfolio_import':
        case 'product':
        case 'ged':
            openLegacyPortfolioImportModal('import');
            break;
        case 'pv_dce':
            if (typeof switchDomainModule === 'function') switchDomainModule('pv');
            break;
        case 'golive_pq':
            downloadOnboardingGoLivePV();
            break;
    }
}

function downloadOnboardingGoLivePV() {
    window.open('/api/v1/onboarding/golive-pv/pdf', '_blank', 'noopener');
    if (typeof showToast === 'function') {
        showToast('Génération du Procès-Verbal de Mise en Production GxP (PDF)...', 'info');
    }
    setTimeout(() => { refreshTenantOnboardingBadge(); }, 1500);
}

async function openTenantOnboardingModal(preloaded) {
    let st = preloaded || latestOnboardingStatus;
    try {
        const res = await fetch('/api/v1/tenant/onboarding-status');
        if (res.ok) {
            st = await res.json();
            latestOnboardingStatus = st;
        }
    } catch (_) {}
    if (!st) return;

    const pct = st.total_count > 0 ? Math.round((st.completed_count * 100) / st.total_count) : 0;
    const stepsHtml = (st.steps || []).map((s, idx) => {
        let actionLabel = 'Configurer ➔';
        if (s.key === 'portfolio_import') actionLabel = 'Importer DE/DH ➔';
        else if (s.key === 'golive_pq') actionLabel = 'Générer PV PDF ➔';
        const badge = s.completed
            ? `<span style="background:#dcfce7;color:#166534;padding:3px 9px;border-radius:10px;font-size:11px;font-weight:700;white-space:nowrap;">✅ Validé</span>`
            : `<button type="button" class="btn-pill btn-primary" style="font-size:11px;padding:4px 11px;min-height:36px;" onclick="triggerOnboardingStepAction('${escapeOnbHtml(s.key)}')">${actionLabel}</button>`;
        return `<div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;padding:11px;border:1px solid var(--border-color);border-radius:8px;background:${s.completed ? 'rgba(16,185,129,0.06)' : 'var(--bg-surface)'};">
            <div style="flex:1;min-width:200px;">
                <div style="font-weight:700;font-size:12.5px;">${idx + 1}. ${escapeOnbHtml(s.title)}</div>
                <div style="font-size:11.5px;color:var(--text-muted);margin-top:2px;line-height:1.4;">${escapeOnbHtml(s.description)}</div>
            </div>
            <div style="flex-shrink:0;">${badge}</div>
        </div>`;
    }).join('');

    let overlay = document.getElementById('modal-tenant-onboarding');
    if (overlay) overlay.remove();
    overlay = document.createElement('div');
    overlay.className = 'modal-overlay';
    overlay.id = 'modal-tenant-onboarding';
    overlay.onclick = (e) => { if (e.target === overlay) closeModal('modal-tenant-onboarding'); };
    overlay.innerHTML = `
        <div class="modal" style="max-width:680px;width:95vw;">
            <div class="modal-header">
                <h3>🚀 Assistant de Mise en Service GxP (5 Étapes)</h3>
                <button type="button" class="close-btn" onclick="closeModal('modal-tenant-onboarding')">✕</button>
            </div>
            <div class="modal-body" style="max-height:74dvh;overflow-y:auto;display:flex;flex-direction:column;gap:12px;">
                <div style="font-size:12px;color:var(--text-muted);line-height:1.45;">
                    Parcours guidé de reprise d'existant (« Pack Vivant J+7 ») et qualification opérationnelle (OQ-ONB-01) pour démarrer vos dossiers ANPP / MIPH en conformité 21 CFR Part 11.
                </div>
                <div>
                    <div style="display:flex;justify-content:space-between;font-size:11.5px;font-weight:700;margin-bottom:4px;">
                        <span>Progression GxP</span>
                        <span>${st.completed_count} / ${st.total_count} (${pct}%)</span>
                    </div>
                    <div style="height:8px;background:var(--border-color);border-radius:6px;overflow:hidden;">
                        <div style="height:100%;width:${pct}%;background:var(--accent-emerald);transition:width 0.3s;"></div>
                    </div>
                </div>
                <div style="display:flex;flex-direction:column;gap:8px;">${stepsHtml}</div>
            </div>
            <div class="modal-footer" style="display:flex;flex-wrap:wrap;gap:8px;justify-content:space-between;">
                <div style="display:flex;flex-wrap:wrap;gap:8px;">
                    <button type="button" class="btn-pill btn-primary" onclick="closeModal('modal-tenant-onboarding');openLegacyPortfolioImportModal('import')">📥 Import Massif DE/DH &amp; Pack Vivant</button>
                    <button type="button" class="btn-pill" onclick="downloadOnboardingGoLivePV()">📄 PV Go-Live GxP (PDF)</button>
                </div>
                <div style="display:flex;flex-wrap:wrap;gap:8px;">
                    <button type="button" class="btn-pill" onclick="refreshTenantOnboardingBadge()">🔄 Actualiser</button>
                    <button type="button" class="btn-pill" onclick="closeModal('modal-tenant-onboarding')">Fermer</button>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    if (typeof initAllMovableResizableModals === 'function') initAllMovableResizableModals();
    openModal('modal-tenant-onboarding');
}

// ============================================================================
// Modale Import Massif DE/DH (.xlsx/.csv + .zip) & Pack Vivant GED
// ============================================================================

function openLegacyPortfolioImportModal(initialTab) {
    legacyImportPreviewData = null;
    let overlay = document.getElementById('modal-legacy-import');
    if (overlay) overlay.remove();

    overlay = document.createElement('div');
    overlay.className = 'modal-overlay';
    overlay.id = 'modal-legacy-import';
    overlay.onclick = (e) => { if (e.target === overlay) closeModal('modal-legacy-import'); };

    overlay.innerHTML = `
        <div class="modal" style="max-width:960px;width:96vw;">
            <div class="modal-header">
                <h3>📥 Reprise d'Existant — Import Massif DE/DH &amp; Pack Vivant GED</h3>
                <button type="button" class="close-btn" onclick="closeModal('modal-legacy-import')">✕</button>
            </div>
            <div class="modal-body" style="max-height:78dvh;overflow-y:auto;display:flex;flex-direction:column;gap:14px;">
                <div style="display:flex;flex-wrap:wrap;gap:8px;border-bottom:1px solid var(--border-color);padding-bottom:10px;">
                    <button type="button" id="tab-btn-legacy-import" class="btn-pill btn-primary" onclick="switchLegacyImportTab('import')">1. Import Massif (.xlsx / .csv + .zip)</button>
                    <button type="button" id="tab-btn-legacy-pack" class="btn-pill" onclick="switchLegacyImportTab('pack')">2. Pack Vivant GED (Glisser-Déposer)</button>
                </div>

                <!-- ONGLET 1 : IMPORT MASSIF -->
                <div id="panel-legacy-import" style="display:flex;flex-direction:column;gap:12px;">
                    <div style="padding:12px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);">
                        <div style="font-weight:700;font-size:12.5px;margin-bottom:6px;">Étape 1 — Télécharger le gabarit officiel « Pack Vivant J+7 »</div>
                        <div style="font-size:11.5px;color:var(--text-muted);margin-bottom:10px;">
                            Renseignez vos médicaments titulaires d'une DE et/ou vos dispositifs médicaux titulaires d'une DH. L'import crée automatiquement les produits, sites et dossiers en statut <code>approuve_anpp</code> et active les alertes de renouvellement à J-180.
                        </div>
                        <div style="display:flex;flex-wrap:wrap;gap:8px;">
                            <a class="btn-pill btn-primary" href="/api/v1/onboarding/import/template?format=xlsx" download>📊 Modèle Excel multi-onglets (.xlsx)</a>
                            <a class="btn-pill" href="/api/v1/onboarding/import/template?format=csv&type=medicines" download>📄 Modèle CSV Médicaments (DE)</a>
                            <a class="btn-pill" href="/api/v1/onboarding/import/template?format=csv&type=dm" download>🩺 Modèle CSV Dispositifs Médicaux (DH)</a>
                        </div>
                    </div>

                    <div class="mf-grid-2" style="gap:12px;">
                        <div style="padding:12px;border:1px dashed var(--accent-blue, #0284c7);border-radius:8px;background:var(--bg-surface);">
                            <label for="legacy-import-file" style="display:block;font-weight:700;font-size:12px;margin-bottom:6px;">
                                Fichier Tableur (.xlsx ou .csv) *
                            </label>
                            <input type="file" id="legacy-import-file" accept=".xlsx,.csv" style="width:100%;font-size:13px;" />
                            <div style="font-size:11px;color:var(--text-muted);margin-top:4px;">Max 5 Mo • Jusqu'à 1 000 produits par import.</div>
                        </div>

                        <div style="padding:12px;border:1px dashed var(--border-color);border-radius:8px;background:var(--bg-surface);">
                            <label for="legacy-import-zip" style="display:block;font-weight:700;font-size:12px;margin-bottom:6px;">
                                Archive Pack Vivant GED (.zip PDF) — Optionnel
                            </label>
                            <input type="file" id="legacy-import-zip" accept=".zip" style="width:100%;font-size:13px;" />
                            <div style="font-size:11px;color:var(--text-muted);margin-top:4px;">Max 80 Mo • PDFs classés par <code>&lt;N° DE/DH&gt;/</code> ou <code>_ETABLISSEMENT/</code>.</div>
                        </div>
                    </div>

                    <div style="display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;">
                        <label style="display:inline-flex;align-items:center;gap:6px;font-size:12px;cursor:pointer;">
                            <input type="checkbox" id="legacy-import-skip-errors" />
                            <span>Ignorer les lignes en erreur et importer uniquement les lignes valides</span>
                        </label>
                        <div style="display:flex;flex-wrap:wrap;gap:8px;">
                            <button type="button" class="btn-pill btn-primary" id="btn-legacy-preview" onclick="runLegacyImportPreview()">🔍 Prévisualiser &amp; Contrôler</button>
                            <button type="button" class="btn-pill" id="btn-legacy-commit" style="display:none;background:var(--accent-emerald,#10b981);color:#fff;border-color:transparent;" onclick="runLegacyImportCommit()">✅ Exécuter l'Import Transactionnel</button>
                        </div>
                    </div>

                    <div id="legacy-import-result"></div>
                </div>

                <!-- ONGLET 2 : PACK VIVANT GED -->
                <div id="panel-legacy-pack" style="display:none;flex-direction:column;gap:12px;">
                    <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                        <div style="font-size:12px;color:var(--text-muted);">
                            Cliquez ou glissez-déposez un fichier <strong>PDF</strong> directement sur une pastille (<code>DE/DH</code>, <code>RCP</code>, <code>Notice</code>, <code>Spéc.</code>, <code>CoA</code>) pour le chiffrer en GED (<code>v1.0</code> <em>en vigueur</em>) et le lier au dossier.
                        </div>
                        <button type="button" class="btn-pill" onclick="loadPackVivantList()">🔄 Actualiser</button>
                    </div>
                    <div id="pack-vivant-container" style="font-size:12px;color:var(--text-muted);">Chargement du Pack Vivant...</div>
                </div>
            </div>
            <div class="modal-footer" style="display:flex;flex-wrap:wrap;justify-content:space-between;gap:8px;">
                <button type="button" class="btn-pill" onclick="downloadOnboardingGoLivePV()">📄 Télécharger le PV Go-Live GxP (PDF)</button>
                <button type="button" class="btn-pill" onclick="closeModal('modal-legacy-import')">Fermer</button>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    if (typeof initAllMovableResizableModals === 'function') initAllMovableResizableModals();
    openModal('modal-legacy-import');

    if (initialTab === 'pack') {
        switchLegacyImportTab('pack');
    }
}

function switchLegacyImportTab(tab) {
    const pImp = document.getElementById('panel-legacy-import');
    const pPack = document.getElementById('panel-legacy-pack');
    const bImp = document.getElementById('tab-btn-legacy-import');
    const bPack = document.getElementById('tab-btn-legacy-pack');
    if (!pImp || !pPack) return;

    if (tab === 'pack') {
        pImp.style.display = 'none';
        pPack.style.display = 'flex';
        bImp.classList.remove('btn-primary');
        bPack.classList.add('btn-primary');
        loadPackVivantList();
    } else {
        pImp.style.display = 'flex';
        pPack.style.display = 'none';
        bImp.classList.add('btn-primary');
        bPack.classList.remove('btn-primary');
    }
}

async function runLegacyImportPreview() {
    const fileInput = document.getElementById('legacy-import-file');
    const zipInput = document.getElementById('legacy-import-zip');
    const resDiv = document.getElementById('legacy-import-result');
    const commitBtn = document.getElementById('btn-legacy-commit');
    if (!fileInput || !fileInput.files || fileInput.files.length === 0) {
        if (typeof showToast === 'function') showToast('Veuillez sélectionner un fichier .xlsx ou .csv.', 'warning');
        return;
    }

    const fd = new FormData();
    fd.append('file', fileInput.files[0]);
    if (zipInput && zipInput.files && zipInput.files.length > 0) {
        fd.append('pack_zip', zipInput.files[0]);
    }

    resDiv.innerHTML = '<div style="padding:12px;font-size:12px;color:var(--text-muted);">⏳ Analyse et contrôle qualité en cours...</div>';
    commitBtn.style.display = 'none';

    try {
        const res = await fetch('/api/v1/onboarding/import/preview', { method: 'POST', body: fd });
        const data = await res.json();
        if (!res.ok) {
            resDiv.innerHTML = `<div style="padding:10px;border-radius:6px;background:rgba(239,68,68,0.1);color:#b91c1c;font-size:12px;">❌ ${escapeOnbHtml(data.error || 'Erreur de prévisualisation')}</div>`;
            return;
        }
        legacyImportPreviewData = data;
        renderLegacyImportReport(data, false);
        const canRun = (data.valid_rows + data.warning_rows) > 0 || (data.org_docs_in_zip && data.org_docs_in_zip.length > 0);
        if (canRun) {
            commitBtn.style.display = '';
        }
    } catch (err) {
        resDiv.innerHTML = `<div style="padding:10px;border-radius:6px;background:rgba(239,68,68,0.1);color:#b91c1c;font-size:12px;">❌ Erreur réseau : ${escapeOnbHtml(err.message)}</div>`;
    }
}

async function runLegacyImportCommit() {
    const fileInput = document.getElementById('legacy-import-file');
    const zipInput = document.getElementById('legacy-import-zip');
    const skipEl = document.getElementById('legacy-import-skip-errors');
    if (!fileInput || !fileInput.files || fileInput.files.length === 0) {
        if (typeof showToast === 'function') showToast('Fichier tableur manquant.', 'warning');
        return;
    }

    const skipErrors = !!(skipEl && skipEl.checked);
    if (legacyImportPreviewData && legacyImportPreviewData.error_rows > 0 && !skipErrors) {
        if (typeof showToast === 'function') {
            showToast(`Impossible d'importer : ${legacyImportPreviewData.error_rows} ligne(s) en erreur. Corrigez le fichier ou cochez "Ignorer les lignes en erreur".`, 'error');
        }
        return;
    }

    if (typeof showConfirmModal === 'function') {
        const count = legacyImportPreviewData ? (legacyImportPreviewData.valid_rows + legacyImportPreviewData.warning_rows) : 0;
        const ok = await showConfirmModal(
            'Confirmer l\'import transactionnel GxP',
            `Vous allez créer ${count} fiche(s) Produit + Dossier en statut "Décision Enregistrée (approuve_anpp)" et archiver les PDF correspondants en GED. Cette action est tracée dans l'Audit Trail SHA-256.`,
            { confirmText: 'Importer maintenant', cancelText: 'Annuler' }
        );
        if (!ok) return;
    }

    const fd = new FormData();
    fd.append('file', fileInput.files[0]);
    if (zipInput && zipInput.files && zipInput.files.length > 0) {
        fd.append('pack_zip', zipInput.files[0]);
    }
    if (skipErrors) fd.append('skip_errors', 'true');

    const commitBtn = document.getElementById('btn-legacy-commit');
    commitBtn.disabled = true;
    commitBtn.textContent = '⏳ Import en cours...';

    try {
        const res = await fetch('/api/v1/onboarding/import/commit', { method: 'POST', body: fd });
        const data = await res.json();
        if (!res.ok) {
            if (typeof showToast === 'function') showToast(data.error || 'Échec de l\'import', 'error');
            if (data.preview) renderLegacyImportReport(data.preview, false);
            return;
        }
        renderLegacyImportReport(data, true);
        if (typeof showToast === 'function') {
            showToast(`Import réussi : ${data.imported_count} produit(s)/dossier(s) et ${data.imported_ged_count} document(s) GED chiffrés.`, 'success');
        }
        refreshTenantOnboardingBadge();
        if (typeof loadDossiers === 'function') loadDossiers();
    } catch (err) {
        if (typeof showToast === 'function') showToast('Erreur réseau : ' + err.message, 'error');
    } finally {
        commitBtn.disabled = false;
        commitBtn.textContent = '✅ Exécuter l\'Import Transactionnel';
    }
}

function renderLegacyImportReport(data, isCommitted) {
    const resDiv = document.getElementById('legacy-import-result');
    if (!resDiv) return;

    const banner = isCommitted
        ? `<div style="padding:10px 12px;border-radius:8px;background:rgba(16,185,129,0.12);border:1px solid rgba(16,185,129,0.4);color:#065f46;font-size:12px;font-weight:700;margin-bottom:10px;">
            ✅ Import transactionnel validé et scellé en Audit Trail (SHA-256 : <code>${escapeOnbHtml((data.file_sha256 || '').slice(0, 16))}…</code>) —
            ${data.imported_med_count || 0} Médicament(s), ${data.imported_dm_count || 0} DM, ${data.imported_ged_count || 0} PDF GED importé(s).
            <button type="button" class="btn-pill btn-primary" style="margin-left:8px;font-size:11px;padding:3px 10px;" onclick="switchLegacyImportTab('pack')">Compléter le Pack Vivant GED ➔</button>
           </div>`
        : '';

    const kpis = `
        <div class="mf-kpi-grid" style="gap:8px;margin-bottom:10px;">
            <div style="padding:8px 10px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);">
                <div style="font-size:10px;color:var(--text-muted);text-transform:uppercase;">Lignes analysées</div>
                <div style="font-size:16px;font-weight:800;">${data.total_rows || 0}</div>
            </div>
            <div style="padding:8px 10px;border:1px solid rgba(16,185,129,0.35);border-radius:8px;background:rgba(16,185,129,0.06);">
                <div style="font-size:10px;color:#065f46;text-transform:uppercase;">Valides / Prêtes</div>
                <div style="font-size:16px;font-weight:800;color:#065f46;">${(data.valid_rows || 0) + (data.warning_rows || 0)}</div>
            </div>
            <div style="padding:8px 10px;border:1px solid rgba(239,68,68,0.35);border-radius:8px;background:rgba(239,68,68,0.06);">
                <div style="font-size:10px;color:#991b1b;text-transform:uppercase;">Erreurs bloquantes</div>
                <div style="font-size:16px;font-weight:800;color:#991b1b;">${data.error_rows || 0}</div>
            </div>
            <div style="padding:8px 10px;border:1px solid rgba(245,158,11,0.35);border-radius:8px;background:rgba(245,158,11,0.08);">
                <div style="font-size:10px;color:#92400e;text-transform:uppercase;">Alertes J-180 / ZIP PDF</div>
                <div style="font-size:16px;font-weight:800;color:#92400e;">${data.alert_j180_count || 0} / ${data.zip_pdf_count || 0}</div>
            </div>
        </div>`;

    const rowsHtml = (data.rows || []).map((row) => {
        let stBadge = '<span style="background:#dcfce7;color:#166534;padding:2px 7px;border-radius:8px;font-size:10px;font-weight:700;">OK</span>';
        if (row.status === 'warning') {
            stBadge = '<span style="background:#fef3c7;color:#92400e;padding:2px 7px;border-radius:8px;font-size:10px;font-weight:700;">ALERTE</span>';
        } else if (row.status === 'error') {
            stBadge = '<span style="background:#fee2e2;color:#991b1b;padding:2px 7px;border-radius:8px;font-size:10px;font-weight:700;">ERREUR</span>';
        }
        const kindLbl = row.kind === 'medicament' ? '💊 Méd.' : '🩺 DM';
        const matchedKeys = row.matched_files ? Object.keys(row.matched_files) : [];
        const zipInfo = matchedKeys.length > 0 ? `<span style="color:#0e7490;font-weight:700;">${matchedKeys.length} PDF (${escapeOnbHtml(matchedKeys.join(', '))})</span>` : '—';
        const msgs = []
            .concat((row.errors || []).map((e) => `<div style="color:#b91c1c;">• ${escapeOnbHtml(e)}</div>`))
            .concat((row.warnings || []).map((w) => `<div style="color:#b45309;">• ${escapeOnbHtml(w)}</div>`))
            .join('');

        return `<tr>
            <td>${escapeOnbHtml(row.sheet)} #${row.row_number}</td>
            <td>${stBadge}</td>
            <td>${kindLbl}</td>
            <td><strong>${escapeOnbHtml(row.name || '—')}</strong></td>
            <td><code>${escapeOnbHtml(row.decision_number || '—')}</code></td>
            <td>${escapeOnbHtml(row.expiry_date || '—')}${row.alert_j180 ? ' <span style="color:#b45309;font-weight:700;">(J-180)</span>' : ''}</td>
            <td>${zipInfo}</td>
            <td style="font-size:11px;">${msgs || '<span style="color:#15803d;">Conforme</span>'}</td>
        </tr>`;
    }).join('');

    resDiv.innerHTML = `${banner}${kpis}
        <div class="table-scroll-x" style="border:1px solid var(--border-color);border-radius:8px;">
            <table style="width:100%;border-collapse:collapse;font-size:11.5px;">
                <thead>
                    <tr style="background:var(--bg-surface);text-align:left;border-bottom:1px solid var(--border-color);">
                        <th style="padding:7px 8px;">Ligne</th>
                        <th style="padding:7px 8px;">Statut</th>
                        <th style="padding:7px 8px;">Type</th>
                        <th style="padding:7px 8px;">Produit</th>
                        <th style="padding:7px 8px;">N° DE/DH</th>
                        <th style="padding:7px 8px;">Expiration</th>
                        <th style="padding:7px 8px;">ZIP GED</th>
                        <th style="padding:7px 8px;">Contrôles Qualité</th>
                    </tr>
                </thead>
                <tbody>${rowsHtml || '<tr><td colspan="8" style="padding:12px;text-align:center;color:var(--text-muted);">Aucune ligne détectée.</td></tr>'}</tbody>
            </table>
        </div>`;
}

// ============================================================================
// Onglet 2 : Pack Vivant GED (Glisser-Déposer par Pastille)
// ============================================================================

async function loadPackVivantList() {
    const container = document.getElementById('pack-vivant-container');
    if (!container) return;
    container.innerHTML = '<div style="padding:12px;color:var(--text-muted);">⏳ Chargement des dossiers approuvés ANPP...</div>';
    try {
        const res = await fetch('/api/v1/onboarding/pack-vivant');
        const data = await res.json();
        if (!res.ok) {
            container.innerHTML = `<div style="color:#b91c1c;">❌ ${escapeOnbHtml(data.error || 'Erreur chargement Pack Vivant')}</div>`;
            return;
        }
        const items = data.items || [];
        if (items.length === 0) {
            container.innerHTML = '<div style="padding:16px;text-align:center;border:1px dashed var(--border-color);border-radius:8px;color:var(--text-muted);">Aucun dossier en statut <code>approuve_anpp</code> pour le moment. Utilisez l\'onglet 1 pour importer votre portefeuille DE/DH.</div>';
            return;
        }

        const slotLabels = {
            de_dh: 'DE / DH',
            rcp: 'RCP (1.P.1)',
            notice: 'Notice (1.P.2)',
            spec: 'Spécifications',
            coa: 'CoA'
        };

        container.innerHTML = items.map((it) => {
            const slotOrder = it.product_type === 'dispositif_medical'
                ? ['de_dh', 'notice', 'spec', 'coa']
                : ['de_dh', 'rcp', 'notice', 'spec', 'coa'];

            const pillsHtml = slotOrder.map((slot) => {
                const attached = !!(it.slots && it.slots[slot]);
                const bg = attached ? 'rgba(16,185,129,0.14)' : 'var(--bg-surface)';
                const border = attached ? '#10b981' : 'var(--border-color)';
                const color = attached ? '#065f46' : 'var(--text-main)';
                const icon = attached ? '✅' : '📎';
                return `<button type="button"
                    class="pack-slot-pill"
                    data-dossier-id="${escapeOnbHtml(it.dossier_id)}"
                    data-slot="${slot}"
                    onclick="triggerPackVivantFilePicker('${escapeOnbHtml(it.dossier_id)}','${slot}')"
                    ondragover="event.preventDefault();this.style.borderColor='#0284c7';"
                    ondragleave="this.style.borderColor='${border}';"
                    ondrop="handlePackVivantDrop(event,'${escapeOnbHtml(it.dossier_id)}','${slot}')"
                    style="display:inline-flex;align-items:center;gap:5px;padding:6px 10px;min-height:36px;border-radius:18px;border:1.5px dashed ${border};background:${bg};color:${color};font-size:11.5px;font-weight:700;cursor:pointer;">
                    ${icon} ${slotLabels[slot]}
                </button>`;
            }).join('');

            const expBadge = it.expiry_date
                ? (it.alert_j180
                    ? `<span style="background:#fef3c7;color:#92400e;padding:2px 8px;border-radius:8px;font-size:10.5px;font-weight:700;">⚠️ Exp. ${escapeOnbHtml(it.expiry_date)} (J-180)</span>`
                    : `<span style="background:#f1f5f9;color:#475569;padding:2px 8px;border-radius:8px;font-size:10.5px;font-weight:600;">Exp. ${escapeOnbHtml(it.expiry_date)}</span>`)
                : '';

            return `<div style="padding:11px 12px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);margin-bottom:8px;">
                <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;margin-bottom:8px;">
                    <div>
                        <strong>${it.product_type === 'dispositif_medical' ? '🩺' : '💊'} ${escapeOnbHtml(it.product_name)}</strong>
                        <code style="margin-left:6px;font-size:11px;">${escapeOnbHtml(it.decision_number || it.dossier_code)}</code>
                    </div>
                    <div style="display:flex;flex-wrap:wrap;align-items:center;gap:6px;">
                        ${expBadge}
                        <span style="font-size:11px;font-weight:700;color:var(--text-muted);">${it.attached_count}/${it.total_slots} pièces</span>
                    </div>
                </div>
                <div style="display:flex;flex-wrap:wrap;gap:7px;">${pillsHtml}</div>
            </div>`;
        }).join('');
    } catch (err) {
        container.innerHTML = `<div style="color:#b91c1c;">❌ Erreur réseau : ${escapeOnbHtml(err.message)}</div>`;
    }
}

function triggerPackVivantFilePicker(dossierId, slot) {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = '.pdf,application/pdf';
    input.onchange = () => {
        if (input.files && input.files.length > 0) {
            uploadPackVivantPDF(dossierId, slot, input.files[0]);
        }
    };
    input.click();
}

function handlePackVivantDrop(event, dossierId, slot) {
    event.preventDefault();
    const files = event.dataTransfer && event.dataTransfer.files;
    if (files && files.length > 0) {
        uploadPackVivantPDF(dossierId, slot, files[0]);
    }
}

async function uploadPackVivantPDF(dossierId, slot, file) {
    if (!file || !file.name.toLowerCase().endsWith('.pdf')) {
        if (typeof showToast === 'function') showToast('Seuls les fichiers PDF sont acceptés pour le Pack Vivant.', 'warning');
        return;
    }
    const fd = new FormData();
    fd.append('dossier_id', dossierId);
    fd.append('slot', slot);
    fd.append('file', file);

    try {
        const res = await fetch('/api/v1/onboarding/pack-vivant/upload', { method: 'POST', body: fd });
        const data = await res.json();
        if (!res.ok) {
            if (typeof showToast === 'function') showToast(data.error || 'Échec du dépôt PDF', 'error');
            return;
        }
        if (typeof showToast === 'function') {
            showToast(`Pièce rattachée et chiffrée en GED (SHA-256 : ${(data.sha256 || '').slice(0, 12)}…)`, 'success');
        }
        loadPackVivantList();
        refreshTenantOnboardingBadge();
    } catch (err) {
        if (typeof showToast === 'function') showToast('Erreur réseau : ' + err.message, 'error');
    }
}

window.openLegacyPortfolioImportModal = openLegacyPortfolioImportModal;
window.downloadOnboardingGoLivePV = downloadOnboardingGoLivePV;

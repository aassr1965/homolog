// ============================================================================
// Assistant de Démarrage Client In-App (5 étapes non-bloquantes)
// ============================================================================

let latestOnboardingStatus = null;

async function refreshTenantOnboardingBadge() {
    const btn = document.getElementById('btn-tenant-onboarding');
    if (!btn) return;
    if (typeof hasRole !== 'function' || !hasRole('admin_laboratoire', 'directeur_technique', 'pharmacien_assistant')) {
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
        if (st.all_done) {
            btn.style.display = 'none';
            return;
        }
        btn.style.display = '';
        btn.innerHTML = `🚀 Démarrage (${st.completed_count}/${st.total_count})`;
        if (!sessionStorage.getItem('sanad_onb_shown')) {
            sessionStorage.setItem('sanad_onb_shown', '1');
            openTenantOnboardingModal(st);
        }
    } catch (_) {
        btn.style.display = 'none';
    }
}

function triggerOnboardingStepAction(key) {
    closeModal('modal-tenant-onboarding');
    switch (key) {
        case 'establishment':
            if (typeof switchDomainModule === 'function') switchDomainModule('ref');
            if (typeof loadRefSection === 'function') loadRefSection('establishments');
            break;
        case '2fa':
            if (typeof open2FAModal === 'function') {
                open2FAModal();
            } else if (typeof openProfileModal === 'function') {
                openProfileModal();
            }
            break;
        case 'team':
            if (typeof switchDomainModule === 'function') switchDomainModule('admin');
            break;
        case 'product':
            if (typeof switchDomainModule === 'function') switchDomainModule('ref');
            break;
        case 'ged':
            if (typeof switchDomainModule === 'function') switchDomainModule('ged');
            break;
    }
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
        const badge = s.completed
            ? `<span style="background:#dcfce7;color:#166534;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">✅ Terminé</span>`
            : `<button class="btn-pill btn-primary" style="font-size:11px;padding:3px 10px;" onclick="triggerOnboardingStepAction('${s.key}')">Configurer ➔</button>`;
        return `<div style="display:flex;justify-content:space-between;align-items:center;gap:12px;padding:10px;border:1px solid var(--border-color);border-radius:8px;background:${s.completed ? 'rgba(16,185,129,0.05)' : 'var(--bg-surface)'};">
            <div>
                <div style="font-weight:700;font-size:12px;">${idx + 1}. ${s.title}</div>
                <div style="font-size:11px;color:var(--text-muted);margin-top:2px;">${s.description}</div>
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
        <div class="modal" style="max-width:600px;width:94vw;">
            <div class="modal-header">
                <h3>🚀 Assistant de Démarrage Laboratoire</h3>
                <button class="close-btn" onclick="closeModal('modal-tenant-onboarding')">✕</button>
            </div>
            <div class="modal-body" style="max-height:72vh;overflow-y:auto;display:flex;flex-direction:column;gap:12px;">
                <div style="font-size:12px;color:var(--text-muted);">
                    Votre espace a été activé. Complétez ces 5 étapes pour démarrer vos dossiers réglementaires ANPP / MIPH en conformité BPF.
                </div>
                <div>
                    <div style="display:flex;justify-content:space-between;font-size:11px;font-weight:700;margin-bottom:4px;">
                        <span>Progression</span>
                        <span>${st.completed_count} / ${st.total_count} (${pct}%)</span>
                    </div>
                    <div style="height:8px;background:var(--border-color);border-radius:6px;overflow:hidden;">
                        <div style="height:100%;width:${pct}%;background:var(--accent-emerald);transition:width 0.3s;"></div>
                    </div>
                </div>
                <div style="display:flex;flex-direction:column;gap:8px;">${stepsHtml}</div>
            </div>
            <div class="modal-footer">
                <button class="btn-pill" onclick="refreshTenantOnboardingBadge()">🔄 Actualiser</button>
                <button class="btn-pill btn-primary" onclick="closeModal('modal-tenant-onboarding')">Continuer dans le cockpit</button>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    if (typeof initAllMovableResizableModals === 'function') initAllMovableResizableModals();
    openModal('modal-tenant-onboarding');
}

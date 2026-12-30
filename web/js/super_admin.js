// ============================================================================
// Jalon 2.9 : Console Super-Admin Éditeur SaaS, Facturation DZD, Options & DT Groupe
// ============================================================================

let currentSuperAdminSection = 'dashboard';
let superAdminCache = { accounts: [], units: [], invoices: [], requests: [], leads: [], watch: [], dashboard: null };

function escapeSA(str) {
    if (str === null || str === undefined) return '';
    return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

function formatBytesSA(bytes) {
    const b = Number(bytes || 0);
    if (b >= 1024 * 1024 * 1024) return (b / (1024 * 1024 * 1024)).toFixed(2) + ' Go';
    if (b >= 1024 * 1024) return (b / (1024 * 1024)).toFixed(1) + ' Mo';
    if (b >= 1024) return (b / 1024).toFixed(0) + ' Ko';
    return b + ' o';
}

function getSaaSBaseDomainSA() {
    const h = (window.location.hostname || '').trim();
    if (!h || h === 'localhost' || h === '127.0.0.1') return 'pharma.dzairdev.com';
    return h;
}

function formatDZD(amount) {
    return Number(amount || 0).toLocaleString('fr-DZ') + ' DZD';
}

function statusBadgeSA(status) {
    const map = {
        active: { label: 'Actif', bg: '#dcfce7', fg: '#166534' },
        grace_period: { label: 'Période de grâce', bg: '#fef3c7', fg: '#92400e' },
        read_only_expired: { label: 'Expiré (Lecture GxP)', bg: '#fee2e2', fg: '#991b1b' },
        suspended: { label: 'Suspendu', bg: '#e2e8f0', fg: '#334155' },
        pending_payment: { label: 'En attente paiement', bg: '#fef3c7', fg: '#92400e' },
        proof_uploaded: { label: 'Preuve à valider', bg: '#dbeafe', fg: '#1e40af' },
        paid: { label: 'Payée / Acquittée', bg: '#dcfce7', fg: '#166534' },
        rejected: { label: 'Preuve refusée', bg: '#fee2e2', fg: '#991b1b' }
    };
    const cfg = map[status] || { label: status || '-', bg: '#e2e8f0', fg: '#334155' };
    return `<span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;background:${cfg.bg};color:${cfg.fg};">${escapeSA(cfg.label)}</span>`;
}

// ============================================================================
// 1. CONSOLE SUPER-ADMIN ÉDITEUR (3 VOLETS)
// ============================================================================

async function loadSuperAdminSection(section) {
    currentSuperAdminSection = section || 'dashboard';
    if (typeof resetStandardTableContainer === 'function') resetStandardTableContainer();
    renderSuperAdminTree();
    switch (currentSuperAdminSection) {
        case 'accounts':
            await renderSuperAdminAccounts();
            break;
        case 'units':
            await renderSuperAdminUnits();
            break;
        case 'invoices':
            await renderSuperAdminInvoices();
            break;
        case 'leads':
            await renderSuperAdminLeadsAndRequests();
            break;
        case 'watch':
            await renderSuperAdminWatch();
            break;
        case 'demo_passes':
            await renderSuperAdminDemoPasses();
            break;
        case 'assistant_ia':
            await renderSuperAdminAssistantConfig();
            break;
        default:
            await renderSuperAdminDashboard();
            break;
    }
}

function renderSuperAdminTree() {
    const titleEl = document.getElementById('tree-section-title');
    if (titleEl) titleEl.innerHTML = '<span>🌐</span> <span>Console Super-Admin SaaS</span>';
    const root = document.getElementById('tree-root');
    if (!root) return;

    const k = superAdminCache.dashboard || {};
    const leadsAlertCount = (k.new_leads_count || 0) + (k.unread_requests_count || 0);
    const proofsAlertCount = k.pending_proofs_count || 0;

    const items = [
        { id: 'dashboard', icon: '📊', label: 'Tableau de Bord & Alertes', badge: 0 },
        { id: 'accounts', icon: '🏢', label: 'Comptes Groupes & Abonnements', badge: 0 },
        { id: 'units', icon: '🏭', label: 'Unités, Domaines & Quotas', badge: 0 },
        { id: 'invoices', icon: '💳', label: 'Facturation DZD & Preuves', badge: proofsAlertCount },
        { id: 'leads', icon: '📣', label: 'Leads Vitrine & Demandes', badge: leadsAlertCount },
        { id: 'watch', icon: '📚', label: 'Base Juridique & Veille', badge: 0 },
        { id: 'demo_passes', icon: '🎟️', label: 'Pass Démo Prospects', badge: 0 },
        { id: 'assistant_ia', icon: '🤖', label: 'Assistant IA (Clé API)', badge: 0 }
    ];

    root.innerHTML = items.map(it => {
        const selected = it.id === currentSuperAdminSection ? 'selected' : '';
        const badgeHtml = it.badge > 0
            ? `<span style="margin-left:auto;background:#dc2626;color:#ffffff;padding:1px 7px;border-radius:10px;font-size:10px;font-weight:800;box-shadow:0 0 0 2px rgba(220,38,38,0.18);">${it.badge}</span>`
            : '';
        return `<div class="tree-node ${selected}" onclick="loadSuperAdminSection('${it.id}')" style="display:flex;align-items:center;gap:6px;">
            <span class="chevron">${it.icon}</span>
            <span>${escapeSA(it.label)}</span>
            ${badgeHtml}
        </div>`;
    }).join('');
}

async function renderSuperAdminDashboard() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const preview = document.getElementById('preview-body');
    if (!tbody || !thead) return;

    try {
        const res = await fetch('/api/v1/super-admin/dashboard');
        if (!res.ok) throw new Error('Accès refusé ou erreur serveur');
        const k = await res.json();
        superAdminCache.dashboard = k;
        renderSuperAdminTree();

        thead.innerHTML = `<tr>
            <th>Sévérité</th>
            <th>Compte Groupe</th>
            <th>Type d'alerte</th>
            <th>Détail</th>
            <th>Action Éditeur</th>
        </tr>`;

        const leadRows = [];
        if ((k.new_leads_count || 0) > 0 || (k.unread_requests_count || 0) > 0) {
            leadRows.push(`<tr style="background:rgba(220,38,38,0.06);">
                <td><span style="background:#dc2626;color:#fff;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:800;">🔴 NOUVEAU</span></td>
                <td><strong>Vitrine & Demandes Clients</strong><div style="font-size:10px;color:var(--text-dim);">Activation Super-Admin requise</div></td>
                <td><code>onboarding_lead</code></td>
                <td><strong>${k.new_leads_count || 0}</strong> demande(s) d'enregistrement/lead nouvelle(s) • <strong>${k.unread_requests_count || 0}</strong> demande(s) client non lue(s)</td>
                <td><button class="btn-pill btn-primary" onclick="loadSuperAdminSection('leads')">📝 Traiter & Activer</button></td>
            </tr>`);
        }

        const alerts = k.alerts || [];
        const alertRows = alerts.map(a => {
            const badge = a.severity === 'critical'
                ? '<span style="background:#fee2e2;color:#991b1b;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">CRITIQUE</span>'
                : '<span style="background:#fef3c7;color:#92400e;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">ATTENTION</span>';
            return `<tr>
                <td>${badge}</td>
                <td><strong>${escapeSA(a.group_name)}</strong><div style="font-size:10px;color:var(--text-dim);">${escapeSA(a.billing_email || '')}</div></td>
                <td><code>${escapeSA(a.alert_type)}</code></td>
                <td>${escapeSA(a.message)}</td>
                <td><button class="btn-pill" data-acc-id="${escapeSA(a.saas_account_id)}" data-group-name="${escapeSA(a.group_name)}" data-billing-email="${escapeSA(a.billing_email || '')}" data-alert-type="${escapeSA(a.alert_type)}" data-message="${escapeSA(a.message)}" onclick="openRelanceModal(this.dataset.accId, this.dataset.groupName, this.dataset.billingEmail, this.dataset.alertType, this.dataset.message)">📣 Relancer</button></td>
            </tr>`;
        });

        const allRows = [...leadRows, ...alertRows];
        if (allRows.length === 0) {
            tbody.innerHTML = `<tr><td colspan="5" style="text-align:center;padding:24px;color:var(--text-muted);">✅ Aucune alerte active sur le parc SaaS. Tous les tenants sont conformes.</td></tr>`;
        } else {
            tbody.innerHTML = allRows.join('');
        }

        if (preview) {
            preview.innerHTML = `
                <div style="display:flex;flex-direction:column;gap:12px;">
                    <h3 style="margin:0;font-size:14px;">📊 Synthèse Parc Cloud SaaS</h3>
                    <div class="mf-grid-2">
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Comptes Groupes</div>
                            <div style="font-size:18px;font-weight:800;">${k.total_accounts}</div>
                        </div>
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Unités Provisionnées</div>
                            <div style="font-size:18px;font-weight:800;">${k.total_units}</div>
                        </div>
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Contrats Actifs (DZD)</div>
                            <div style="font-size:15px;font-weight:800;color:var(--accent-emerald);">${formatDZD(k.annual_contract_dzd)}</div>
                        </div>
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Échéances ≤ 30j / Grâce</div>
                            <div style="font-size:18px;font-weight:800;color:var(--accent-amber);">${k.expiring_soon_count} / ${k.grace_period_count}</div>
                        </div>
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Preuves Paiement à valider</div>
                            <div style="font-size:18px;font-weight:800;color:var(--accent-blue);">${k.pending_proofs_count}</div>
                        </div>
                        <div class="kpi-mini" style="padding:10px;border:1px solid var(--border-color);border-radius:6px;">
                            <div style="font-size:10px;color:var(--text-dim);">Leads Vitrine & Demandes</div>
                            <div style="font-size:18px;font-weight:800;">${k.new_leads_count} / ${k.unread_requests_count}</div>
                        </div>
                    </div>
                    <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:6px;">
                        <button class="btn-pill btn-primary" onclick="openCreateAccountModal()">+ Nouveau Compte Groupe</button>
                        <button class="btn-pill" onclick="loadSuperAdminSection('invoices')">💳 Valider Preuves (${k.pending_proofs_count})</button>
                    </div>
                </div>
            `;
        }
    } catch (e) {
        showToast(e.message || 'Erreur chargement tableau de bord SaaS', 'error');
    }
}

async function renderSuperAdminAccounts() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const preview = document.getElementById('preview-body');
    if (!tbody || !thead) return;

    const res = await fetch('/api/v1/super-admin/accounts');
    const accounts = res.ok ? await res.json() : [];
    superAdminCache.accounts = accounts || [];

    thead.innerHTML = `<tr>
        <th>Compte Groupe</th>
        <th>Forfait & Cycle</th>
        <th>Unités / Utilisateurs</th>
        <th>Stockage CAS</th>
        <th>Statut & Échéance</th>
        <th>Actions</th>
    </tr>`;

    if (superAdminCache.accounts.length === 0) {
        tbody.innerHTML = `<tr><td colspan="6" style="text-align:center;padding:24px;">Aucun compte SaaS enregistré.</td></tr>`;
    } else {
        tbody.innerHTML = superAdminCache.accounts.map((a, idx) => {
            const sub = a.subscription || {};
            const exp = sub.expires_at ? new Date(sub.expires_at).toLocaleDateString('fr-FR') : '—';
            const quota = sub.storage_quota_bytes || 1;
            const pct = Math.min(100, Math.round((a.storage_used_bytes || 0) * 100 / quota));
            return `<tr onclick="inspectSuperAdminAccount(${idx})" style="cursor:pointer;">
                <td><strong>${escapeSA(a.group_name)}</strong><div style="font-size:10px;color:var(--text-dim);">${escapeSA(a.contract_ref || '')}</div></td>
                <td><code>${escapeSA(a.plan_code)}</code><div style="font-size:10px;">${escapeSA(sub.billing_cycle || '')} • ${formatDZD(sub.amount_dzd || 0)}</div></td>
                <td>${a.units_count} / ${sub.max_units || 1} unités<div style="font-size:10px;">${a.users_count} / ${sub.max_users || 15} util.</div></td>
                <td>${formatBytesSA(a.storage_used_bytes)} (${pct}%)</td>
                <td>${statusBadgeSA(sub.effective_status || a.status)}<div style="font-size:10px;">Exp: ${exp} (${sub.days_remaining ?? '—'}j)</div></td>
                <td><button class="btn-pill" onclick="event.stopPropagation();inspectSuperAdminAccount(${idx})">Gérer</button></td>
            </tr>`;
        }).join('');
    }

    if (preview) {
        preview.innerHTML = `
            <div style="padding:12px;">
                <h3 style="margin-top:0;">🏢 Gestion des Comptes Groupes</h3>
                <p style="font-size:12px;color:var(--text-muted);">Sélectionnez un compte dans le tableau pour modifier ses options, prolonger l'abonnement, provisionner une unité ou habiliter un DT Groupe.</p>
                <button class="btn-pill btn-primary" onclick="openCreateAccountModal()">+ Nouveau Compte Groupe</button>
            </div>
        `;
    }
}

function inspectSuperAdminAccount(idx) {
    const a = superAdminCache.accounts[idx];
    if (!a) return;
    if (typeof togglePreviewPane === 'function') togglePreviewPane(true);
    const sub = a.subscription || {};
    const preview = document.getElementById('preview-body');
    if (!preview) return;

    preview.innerHTML = `
        <div style="display:flex;flex-direction:column;gap:10px;">
            <div style="display:flex;justify-content:space-between;align-items:center;">
                <h3 style="margin:0;font-size:14px;">🏢 ${escapeSA(a.group_name)}</h3>
                ${statusBadgeSA(sub.effective_status || a.status)}
            </div>
            <div style="font-size:11px;color:var(--text-muted);">
                Contrat : <strong>${escapeSA(a.contract_ref || '—')}</strong> • Email : <strong>${escapeSA(a.billing_email || '—')}</strong>
            </div>
            <div style="display:flex;gap:6px;flex-wrap:wrap;">
                <span class="btn-pill" style="font-size:10px;">eQMS: ${sub.eqms_enabled ? '✅' : '🔒'}</span>
                <span class="btn-pill" style="font-size:10px;">WMS/ERP: ${sub.stock_enabled ? '✅' : '🔒'}</span>
                <span class="btn-pill" style="font-size:10px;">IA: ${sub.ai_assistant_enabled ? '✅' : '🔒'}</span>
                <span class="btn-pill" style="font-size:10px;">FTS FR/AR: ${sub.fts_enabled ? '✅' : '🔒'}</span>
                <span class="btn-pill" style="font-size:10px;">DT Groupe: ${sub.multi_unit_dt_enabled ? '✅' : '🔒'}</span>
            </div>
            <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:6px;">
                <button class="btn-pill btn-primary" onclick="openEditSubscriptionModal(${idx})">⚙️ Abonnement & Options</button>
                <button class="btn-pill" data-acc-id="${escapeSA(a.id)}" data-group-name="${escapeSA(a.group_name)}" onclick="openProvisionUnitModal(this.dataset.accId, this.dataset.groupName)">🏭 + Provisionner Unité</button>
                <button class="btn-pill" data-acc-id="${escapeSA(a.id)}" data-group-name="${escapeSA(a.group_name)}" data-amount="${Number(sub.amount_dzd || 0)}" onclick="openCreateInvoiceModal(this.dataset.accId, this.dataset.groupName, Number(this.dataset.amount))">💳 + Émettre Facture DZD</button>
                <button class="btn-pill" data-acc-id="${escapeSA(a.id)}" data-group-name="${escapeSA(a.group_name)}" onclick="openDTGroupeGrantModal(this.dataset.accId, this.dataset.groupName)">⚖️ Habilitations DT Groupe</button>
                <button class="btn-pill" data-acc-id="${escapeSA(a.id)}" data-group-name="${escapeSA(a.group_name)}" data-billing-email="${escapeSA(a.billing_email || '')}" onclick="openRelanceModal(this.dataset.accId, this.dataset.groupName, this.dataset.billingEmail, 'relance_expiration', '')">📣 Relancer</button>
            </div>
        </div>
    `;
}

async function renderSuperAdminUnits() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    if (!tbody || !thead) return;

    const res = await fetch('/api/v1/super-admin/units');
    const units = res.ok ? await res.json() : [];
    superAdminCache.units = units || [];

    thead.innerHTML = `<tr>
        <th>Unité / Laboratoire</th>
        <th>Hébergement</th>
        <th>Sous-domaine & Domaine Perso</th>
        <th>Utilisateurs</th>
        <th>Stockage CAS</th>
        <th>Statut</th>
    </tr>`;

    tbody.innerHTML = superAdminCache.units.map((u, idx) => {
        const isSilo = u.isolation_mode === 'dedicated_silo';
        const modeBadge = isSilo
            ? `<span style="background:#dbeafe;color:#1e40af;padding:2px 7px;border-radius:10px;font-size:10px;font-weight:700;">🛡️ Silo Dédié</span>`
            : `<span style="background:#f1f5f9;color:#334155;padding:2px 7px;border-radius:10px;font-size:10px;font-weight:700;">🗄️ Mutualisé</span>`;
        let healthHtml = '';
        if (isSilo) {
            const st = u.silo_last_status || 'N/A';
            const dot = st === 'UP' ? '🟢' : (st === 'DOWN' ? '🔴' : '⚪');
            healthHtml = `<div style="font-size:10px;margin-top:2px;">${dot} ${escapeSA(st)} ${escapeSA(u.silo_last_version || '')}</div>`;
        }
        const usersVal = isSilo && u.silo_remote_users_count ? `${u.silo_remote_users_count} (dist.)` : `${u.users_count}`;
        const storageVal = isSilo && u.silo_remote_storage_bytes ? formatBytesSA(u.silo_remote_storage_bytes) : formatBytesSA(u.storage_used_bytes);
        return `
        <tr onclick="inspectSuperAdminUnit(${idx})" style="cursor:pointer;">
            <td><strong>${escapeSA(u.legal_name)}</strong><div style="font-size:10px;color:var(--text-dim);">slug: ${escapeSA(u.slug)}</div></td>
            <td>${modeBadge}${healthHtml}</td>
            <td><code>${escapeSA(u.subdomain)}</code>${u.custom_domain ? `<div style="font-size:10px;color:var(--accent-blue);">🌐 ${escapeSA(u.custom_domain)}</div>` : ''}</td>
            <td>${usersVal}</td>
            <td>${storageVal} / ${formatBytesSA(u.storage_quota_bytes)}</td>
            <td>${u.is_active ? statusBadgeSA('active') : statusBadgeSA('suspended')}</td>
        </tr>`;
    }).join('') || `<tr><td colspan="6" style="text-align:center;padding:24px;">Aucune unité trouvée.</td></tr>`;
}

function inspectSuperAdminUnit(idx) {
    const u = superAdminCache.units[idx];
    const preview = document.getElementById('preview-body');
    if (!u || !preview) return;
    if (typeof togglePreviewPane === 'function') togglePreviewPane(true);
    const isSilo = u.isolation_mode === 'dedicated_silo';
    const suggestedSiloUrl = `https://${u.slug}.${getSaaSBaseDomainSA()}`;
    const displaySubdomain = (u.subdomain && !u.subdomain.endsWith('.sanad.dz') && !u.subdomain.endsWith('.sanad.com'))
        ? u.subdomain
        : `${u.slug}.${getSaaSBaseDomainSA()}`;

    preview.innerHTML = `
        <div style="display:flex;flex-direction:column;gap:10px;">
            <div style="display:flex;justify-content:space-between;align-items:center;">
                <h3 style="margin:0;">🏭 ${escapeSA(u.legal_name)}</h3>
                ${isSilo ? '<span style="background:#dbeafe;color:#1e40af;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">🛡️ Silo Dédié</span>' : '<span style="background:#f1f5f9;color:#334155;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">🗄️ Mutualisé</span>'}
            </div>
            <div style="font-size:11px;">Sous-domaine : <code>${escapeSA(displaySubdomain)}</code></div>
            <label style="font-size:11px;">Mode d'hébergement :
                <select id="sa-unit-iso-mode" data-suggested-url="${escapeSA(suggestedSiloUrl)}" onchange="if(this.value==='dedicated_silo'){ const inp=document.getElementById('sa-unit-silo-url'); if(inp && !inp.value.trim()) inp.value=this.dataset.suggestedUrl; }" style="width:100%;padding:6px;margin-top:4px;background:var(--bg-surface);border:1px solid var(--border-color);color:var(--text-main);border-radius:4px;">
                    <option value="shared_db" ${!isSilo ? 'selected' : ''}>🗄️ Mutualisé (Base partagée + CAS isolé)</option>
                    <option value="dedicated_silo" ${isSilo ? 'selected' : ''}>🛡️ Silo Docker Dédié (Base PostgreSQL séparée)</option>
                </select>
            </label>
            <label style="font-size:11px;">URL du Silo (si Silo Dédié) :
                <input id="sa-unit-silo-url" type="text" value="${escapeSA(u.silo_base_url || (isSilo ? suggestedSiloUrl : ''))}" placeholder="${escapeSA(suggestedSiloUrl)}" style="width:100%;padding:6px;margin-top:4px;background:var(--bg-surface);border:1px solid var(--border-color);color:var(--text-main);border-radius:4px;">
            </label>
            <label style="font-size:11px;">Domaine personnalisé (CNAME) :
                <input id="sa-unit-custom-domain" type="text" value="${escapeSA(u.custom_domain || '')}" placeholder="ex: reglementaire.monlabo.dz" style="width:100%;padding:6px;margin-top:4px;background:var(--bg-surface);border:1px solid var(--border-color);color:var(--text-main);border-radius:4px;">
            </label>
            <label style="font-size:11px;display:flex;align-items:center;gap:6px;">
                <input id="sa-unit-active" type="checkbox" ${u.is_active ? 'checked' : ''}> Unité active
            </label>
            <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:6px;">
                <button class="btn-pill btn-primary" onclick="saveSuperAdminUnit('${escapeSA(u.id)}')">💾 Enregistrer</button>
                <button class="btn-pill" data-unit-id="${escapeSA(u.id)}" data-legal-name="${escapeSA(u.legal_name)}" data-iso-mode="${escapeSA(u.isolation_mode || 'shared_db')}" onclick="openResetAdminPasswordModalSA(this.dataset.unitId, this.dataset.legalName, this.dataset.isoMode)">🔑 Réinit. MDP Admin</button>
                <button class="btn-pill" onclick="generateSiloKitSA('${escapeSA(u.id)}')">🔑 Kit Silo (.env + Docker)</button>
                <button class="btn-pill btn-primary" onclick="deploySiloAutoSA('${escapeSA(u.id)}')">🚀 Déployer &amp; Sync (1-clic)</button>
                ${isSilo ? `<button class="btn-pill" onclick="pingSiloHealthSA('${escapeSA(u.id)}')">📡 Ping /health</button>` : ''}
                ${isSilo ? `<button class="btn-pill" onclick="syncSiloPolicySA('${escapeSA(u.id)}')">🔄 Sync Licence &amp; Métriques</button>` : ''}
            </div>
            ${isSilo ? `<div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:6px;padding-top:6px;border-top:1px dashed var(--border-color);align-items:center;">
                <span style="font-size:10px;color:var(--text-dim);font-weight:700;">Cycle de vie Docker :</span>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','status')">📊 État</button>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','logs')">📜 Logs</button>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','restart')">🔄 Redémarrer</button>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','start')">▶️ Démarrer</button>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','stop')">⏹️ Stopper</button>
                <button class="btn-pill" style="font-size:11px;padding:3px 8px;" onclick="siloLifecycleSA('${escapeSA(u.id)}','upgrade')">⬆️ Mettre à jour</button>
            </div>` : ''}
        </div>
    `;
}

async function saveSuperAdminUnit(unitId) {
    const customDomain = document.getElementById('sa-unit-custom-domain')?.value || '';
    const isolationMode = document.getElementById('sa-unit-iso-mode')?.value || 'shared_db';
    const siloBaseURL = document.getElementById('sa-unit-silo-url')?.value || '';
    const isActive = !!document.getElementById('sa-unit-active')?.checked;
    const res = await fetch(`/api/v1/super-admin/units/${unitId}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            is_active: isActive,
            custom_domain: customDomain,
            isolation_mode: isolationMode,
            silo_base_url: siloBaseURL
        })
    });
    if (res.ok) {
        showToast('Unité mise à jour', 'success');
        await renderSuperAdminUnits();
    } else {
        showToast('Erreur mise à jour unité', 'error');
    }
}

async function generateSiloKitSA(unitId) {
    const res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-kit`, { method: 'POST' });
    if (!res.ok) {
        showToast('Erreur génération du Kit Silo', 'error');
        return;
    }
    const kit = await res.json();
    ensureDynamicSAModal(
        'modal-sa-silo-kit',
        `🔑 Kit Silo Docker — ${escapeSA(kit.slug)}`,
        `<div style="display:flex;flex-direction:column;gap:10px;font-size:12px;">
            <div style="background:#fef3c7;border:1px solid #f59e0b;border-radius:6px;padding:8px;color:#78350f;font-size:11px;">
                ⚠️ <strong>Attention :</strong> Le jeton <code>SILO_CONTROL_TOKEN</code> n'est affiché qu'une seule fois (seul son hash SHA-256 est conservé). Conservez ce fichier <code>.env.${escapeSA(kit.slug)}</code> en lieu sûr.
            </div>
            <label>Fichier <code>.env.${escapeSA(kit.slug)}</code> :
                <textarea id="sa-kit-env-text" rows="8" readonly style="width:100%;font-family:monospace;font-size:11px;padding:8px;margin-top:4px;background:var(--bg-surface);color:var(--text-main);border:1px solid var(--border-color);border-radius:4px;">${escapeSA(kit.env_content)}</textarea>
            </label>
            <label>Commande à exécuter sur le VPS :
                <input type="text" readonly value="${escapeSA(kit.docker_command)}" style="width:100%;font-family:monospace;font-size:11px;padding:6px;margin-top:4px;background:var(--bg-surface);color:var(--text-main);border:1px solid var(--border-color);border-radius:4px;">
            </label>
        </div>`,
        `<button class="btn-pill" onclick="downloadSiloEnvSA('${escapeSA(kit.slug)}')">⬇️ Télécharger .env.${escapeSA(kit.slug)}</button>
         <button class="btn-pill btn-primary" onclick="closeModal('modal-sa-silo-kit')">Fermer</button>`
    );
}

function downloadSiloEnvSA(slug) {
    const txt = document.getElementById('sa-kit-env-text')?.value || '';
    const blob = new Blob([txt], { type: 'text/plain;charset=utf-8' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = `.env.${slug}`;
    a.click();
    URL.revokeObjectURL(a.href);
}

async function deploySiloAutoSA(unitId) {
    const ok = await showConfirmModal(
        'Déployer & synchroniser le Silo (1-clic) ?',
        'Cette action génère les secrets du silo, démarre les conteneurs Docker via le Provisioner VPS, vérifie /health puis synchronise automatiquement la licence, les utilisateurs et la veille juridique.'
    );
    if (!ok) return;
    showToast('Provisionnement du Silo en cours (Docker + /health + Sync)...', 'info');
    const res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-deploy`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ wait_health: true, auto_sync: true, health_timeout_sec: 20 })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok) {
        const stepsHtml = (data.steps || []).map(s => {
            const icon = s.status === 'ok' ? '✅' : (s.status === 'warning' ? '⚠️' : 'ℹ️');
            return `<div>${icon} <strong>${escapeSA(s.step)}</strong> : ${escapeSA(s.detail || s.status)}</div>`;
        }).join('');
        showNotifyModal(
            '🚀 Silo Déployé & Configuré',
            `<div style="font-size:12px;line-height:1.5;">
                Projet Docker : <code>${escapeSA(data.project)}</code><br>
                URL Silo : <code>${escapeSA(data.silo_base_url || ('https://' + data.domain))}</code><br>
                Santé : <strong>${escapeSA(data.health_status || 'OK')}</strong> · Sync : <strong>${escapeSA(data.sync_status || 'OK')}</strong><br>
                ${stepsHtml ? `<div style="margin:8px 0;padding:8px;border:1px solid var(--border-color);border-radius:6px;background:var(--bg-surface);">${stepsHtml}</div>` : ''}
                <strong>SILO_CONTROL_TOKEN (sauvegardé chiffré côté Control Plane) :</strong><br>
                <code style="word-break:break-all;">${escapeSA(data.silo_control_token)}</code>
            </div>`,
            '🚀',
            'Fermer'
        );
        await renderSuperAdminUnits();
    } else {
        showToast(data.error || 'Échec déploiement automatique (utilisez le Kit Silo manuel)', 'warning');
    }
}

async function siloLifecycleSA(unitId, action) {
    const destructive = ['restart', 'stop', 'upgrade'];
    if (destructive.includes(action)) {
        const labels = { restart: 'redémarrer', stop: 'stopper', upgrade: 'mettre à jour (redéployer l’image)' };
        const ok = await showConfirmModal(
            `Confirmer l’action « ${action} » ?`,
            `Voulez-vous vraiment ${labels[action] || action} les conteneurs Docker de ce Silo ?`
        );
        if (!ok) return;
    }
    showToast(`Exécution "${action}" sur le Silo...`, 'info');
    const res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-lifecycle`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || `Échec action "${action}"`, 'error');
        return;
    }
    if (action === 'status' || action === 'logs') {
        ensureDynamicSAModal(
            'modal-sa-silo-lifecycle',
            `🐳 Silo ${escapeSA(data.project || '')} — ${escapeSA(action.toUpperCase())}`,
            `<pre style="max-height:380px;overflow:auto;background:#0f172a;color:#e2e8f0;padding:10px;border-radius:6px;font-size:11px;line-height:1.4;white-space:pre-wrap;">${escapeSA(data.output || '(aucune sortie)')}</pre>`,
            `<button class="btn-pill btn-primary" onclick="closeModal('modal-sa-silo-lifecycle')">Fermer</button>`
        );
    } else {
        showToast(`Action "${action}" exécutée sur ${data.project || 'le Silo'}`, 'success');
        if (action === 'start' || action === 'restart' || action === 'upgrade') {
            await pingSiloHealthSA(unitId);
        }
    }
}

async function pingSiloHealthSA(unitId) {
    const res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-ping`, { method: 'POST' });
    const data = await res.json().catch(() => ({}));
    if (res.ok && data.status === 'UP') {
        showToast(`Silo UP (version ${data.version || '0.7.0'})`, 'success');
    } else {
        showToast(`Silo injoignable (${data.status || 'DOWN'})`, 'warning');
    }
    await renderSuperAdminUnits();
}

function openResetAdminPasswordModalSA(unitId, legalName, isolationMode) {
    const tempPwd = generateTempPasswordSA();
    const isSilo = isolationMode === 'dedicated_silo';
    ensureDynamicSAModal(
        'modal-sa-reset-pwd',
        `🔑 Réinitialiser Mot de Passe Admin — ${escapeSA(legalName)}`,
        `<div style="display:flex;flex-direction:column;gap:10px;font-size:12px;">
            <div style="font-size:11px;color:var(--text-dim);">
                Hachage <strong>Argon2id</strong> + révocation immédiate des sessions actives${isSilo ? ' + propagation automatique vers le Silo dédié' : ''}.
            </div>
            <label>Email utilisateur cible <span style="color:var(--text-dim);font-weight:400;">(optionnel — laisser vide pour l'Admin Labo principal)</span> :
                <input id="sa-reset-email" type="email" placeholder="admin@labo.dz (optionnel)" style="width:100%;padding:6px;margin-top:4px;">
            </label>
            <label>Nouveau mot de passe * (≥ 8 caractères) :
                <div style="display:flex;gap:6px;margin-top:4px;">
                    <input id="sa-reset-pwd" type="text" value="${escapeSA(tempPwd)}" style="flex:1;padding:6px;font-family:monospace;">
                    <button type="button" class="btn-pill" onclick="document.getElementById('sa-reset-pwd').value=generateTempPasswordSA()">🎲 Générer</button>
                </div>
            </label>
            <label>Motif réglementaire / support * :
                <input id="sa-reset-reason" type="text" placeholder="Ex: Demande client — perte d'accès Admin Labo" style="width:100%;padding:6px;margin-top:4px;">
            </label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-reset-pwd')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitResetAdminPasswordSA('${escapeSA(unitId)}')">✅ Réinitialiser</button>`
    );
}

async function submitResetAdminPasswordSA(unitId) {
    const email = (document.getElementById('sa-reset-email')?.value || '').trim();
    const newPassword = (document.getElementById('sa-reset-pwd')?.value || '').trim();
    const reason = (document.getElementById('sa-reset-reason')?.value || '').trim();
    if (newPassword.length < 8) {
        showToast('Le mot de passe doit contenir au moins 8 caractères', 'warning');
        return;
    }
    if (!reason) {
        showToast('Le motif réglementaire/support est obligatoire', 'warning');
        return;
    }

    const res = await fetch(`/api/v1/super-admin/units/${unitId}/reset-admin-password`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, new_password: newPassword, reason })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Échec réinitialisation mot de passe', 'error');
        return;
    }
    closeModal('modal-sa-reset-pwd');
    const summaryText = `Email : ${data.target_email}\nNouveau mot de passe : ${newPassword}\nRôle : ${data.target_role}`;
    showNotifyModal(
        '🔑 Mot de Passe Réinitialisé',
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <div>Compte mis à jour (<strong>Argon2id</strong>) et sessions révoquées : <code>${escapeSA(data.target_email)}</code> (${escapeSA(data.target_role)})</div>
            ${data.silo_synced ? '<div style="color:#10b981;">✅ Nouveau mot de passe propagé automatiquement vers le Silo dédié.</div>' : ''}
            ${data.silo_sync_warning ? `<div style="color:#f59e0b;">⚠️ Propagation Silo : ${escapeSA(data.silo_sync_warning)}</div>` : ''}
            <textarea id="sa-creds-summary" rows="3" readonly style="width:100%;font-family:monospace;font-size:11px;padding:8px;background:var(--bg-surface);color:var(--text-main);border:1px solid var(--border-color);border-radius:4px;">${escapeSA(summaryText)}</textarea>
            <div><button class="btn-pill" onclick="copySACredentialsText()">📋 Copier les accès</button></div>
        </div>`,
        '🔑',
        'Fermer'
    );
}

async function syncSiloPolicySA(unitId) {
    let res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-sync`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({})
    });
    if (res.status === 400) {
        const errBody = await res.json().catch(() => ({}));
        if ((errBody.error || '').includes('silo_control_token')) {
            const token = await showPromptModal('Synchroniser le Silo', 'Saisissez le SILO_CONTROL_TOKEN du fichier .env du silo :', '', { placeholder: 'Jeton hexadécimal 48 caractères' });
            if (!token) return;
            res = await fetch(`/api/v1/super-admin/units/${unitId}/silo-sync`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ silo_control_token: token })
            });
        }
    }
    if (res.ok) {
        const data = await res.json();
        showToast(`Silo synchronisé (${data.metrics?.active_users_count ?? 0} utilisateurs)`, 'success');
        await renderSuperAdminUnits();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Échec synchronisation Silo', 'error');
    }
}

async function renderSuperAdminInvoices() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    if (!tbody || !thead) return;

    const res = await fetch('/api/v1/super-admin/invoices');
    const invoices = res.ok ? await res.json() : [];
    superAdminCache.invoices = invoices || [];

    thead.innerHTML = `<tr>
        <th>N° Facture</th>
        <th>Compte Groupe</th>
        <th>Période</th>
        <th>Montant DZD</th>
        <th>Statut</th>
        <th>Actions</th>
    </tr>`;

    tbody.innerHTML = superAdminCache.invoices.map((inv, idx) => `
        <tr>
            <td><strong>${escapeSA(inv.invoice_number)}</strong></td>
            <td>${escapeSA(inv.group_name || '')}</td>
            <td>${escapeSA(inv.period_label)} (${inv.period_months}m)</td>
            <td><strong>${formatDZD(inv.amount_dzd)}</strong></td>
            <td>${statusBadgeSA(inv.status)}</td>
            <td>
                <div style="display:flex;gap:4px;flex-wrap:wrap;align-items:center;">
                    ${inv.proof_filename ? `<button class="btn-pill" onclick="previewPaymentProofModal('${escapeSA(inv.id)}','${escapeSA(inv.invoice_number)}')">👁️ Justificatif</button>` : ''}
                    ${inv.status === 'proof_uploaded' ? `<button class="btn-pill btn-primary" onclick="reviewInvoiceProofPrompt('${escapeSA(inv.id)}', true)">✅ Valider</button><button class="btn-pill" onclick="reviewInvoiceProofPrompt('${escapeSA(inv.id)}', false)">❌ Rejeter</button>` : ''}
                    <button class="btn-pill" onclick="window.open('/api/v1/tenant/invoices/${escapeSA(inv.id)}/render','_blank')">🖨️ Facture</button>
                </div>
            </td>
        </tr>
    `).join('') || `<tr><td colspan="6" style="text-align:center;padding:24px;">Aucune facture DZD émise.</td></tr>`;
}

async function reviewInvoiceProofPrompt(invoiceId, accept) {
    let reason = '';
    if (!accept) {
        reason = await showPromptModal('Rejeter le justificatif', 'Motif du refus transmis au client :', '', { placeholder: 'Justificatif illisible ou montant incomplet' });
        if (!reason) return;
    } else {
        const ok = await showConfirmModal('Valider le paiement ?', 'Cette action marquera la facture comme payée, prolongera l’abonnement et notifiera le client.');
        if (!ok) return;
    }
    const res = await fetch(`/api/v1/super-admin/invoices/${invoiceId}/review`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ accept, rejection_reason: reason })
    });
    if (res.ok) {
        showToast(accept ? 'Paiement validé & abonnement prolongé' : 'Justificatif rejeté', 'success');
        await renderSuperAdminInvoices();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur validation paiement', 'error');
    }
}

async function renderSuperAdminLeadsAndRequests() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const preview = document.getElementById('preview-body');
    if (!tbody || !thead) return;

    const [reqRes, leadRes] = await Promise.all([
        fetch('/api/v1/super-admin/requests'),
        fetch('/api/v1/super-admin/leads')
    ]);
    const requests = reqRes.ok ? await reqRes.json() : [];
    const leads = leadRes.ok ? await leadRes.json() : [];
    superAdminCache.requests = requests || [];
    superAdminCache.leads = leads || [];

    thead.innerHTML = `<tr>
        <th>Source</th>
        <th>Origine / Groupe</th>
        <th>Plan, Options & Besoin</th>
        <th>Contact</th>
        <th>Statut & Action</th>
    </tr>`;

    const rows = [
        ...(requests || []).map(r => `<tr>
            <td><span class="btn-pill" style="font-size:10px;">Demande Client</span></td>
            <td><strong>${escapeSA(r.group_name || 'Client')}</strong></td>
            <td><strong>${escapeSA(r.title)}</strong><div style="font-size:11px;color:var(--text-dim);">${escapeSA(r.message)}</div></td>
            <td>${escapeSA(r.requested_feature || r.category)}</td>
            <td>${new Date(r.created_at).toLocaleDateString('fr-FR')}</td>
        </tr>`),
        ...(leads || []).map((l, idx) => {
            const isOnb = l.lead_type === 'onboarding';
            const sourceBadge = isOnb
                ? `<span style="background:#dbeafe;color:#1e40af;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;">📝 Enregistrement</span>`
                : `<span class="btn-pill" style="font-size:10px;">Lead (${escapeSA(l.lead_type)})</span>`;
            const opts = l.requested_options || {};
            const optTags = [
                opts.eqms_enabled ? 'eQMS' : '',
                opts.fts_enabled ? 'FTS FR/AR' : '',
                opts.ai_assistant_enabled ? 'IA' : '',
                opts.multi_unit_dt_enabled ? 'DT Groupe' : ''
            ].filter(Boolean).join(' • ');
            const planInfo = l.requested_plan
                ? `<div style="font-size:10px;margin-bottom:2px;"><code>${escapeSA(l.requested_plan)}</code> ${l.requested_billing_cycle ? `(${escapeSA(l.requested_billing_cycle)})` : ''} ${optTags ? `<span style="color:var(--accent-blue);">• ${escapeSA(optTags)}</span>` : ''}</div>`
                : '';
            const quoteInfo = l.quote_number
                ? `<div style="font-size:10px;margin-top:2px;color:var(--accent-emerald);font-weight:700;">📄 ${escapeSA(l.quote_number)} • ${formatDZD(l.quote_amount_dzd || 0)}</div>`
                : '';
            const statusOptions = [
                { v: 'new', l: 'Nouveau' },
                { v: 'contacted', l: 'Contacté' },
                { v: 'quote_sent', l: 'Devis envoyé' },
                { v: 'quote_accepted', l: 'Devis accepté' },
                { v: 'converted', l: 'Activé / Converti' },
                { v: 'archived', l: 'Archivé' }
            ];
            const quoteBtn = l.status !== 'converted'
                ? `<button class="btn-pill" style="font-size:10px;padding:2px 8px;" onclick="openIssueLeadQuoteModal(${idx})">📄 Devis DZD</button>`
                : '';
            const printQuoteBtn = l.quote_number
                ? `<button class="btn-pill" style="font-size:10px;padding:2px 8px;" onclick="window.open('/api/v1/super-admin/leads/${escapeSA(l.id)}/quote/render','_blank')">🖨️ Devis</button>`
                : '';
            const convertBtn = l.status !== 'converted'
                ? `<button class="btn-pill btn-primary" style="font-size:10px;padding:2px 8px;" onclick="convertLeadToAccountSA(${idx})">✅ Activer</button>`
                : `<span style="font-size:10px;color:var(--accent-emerald);font-weight:700;">✓ Activé</span>`;
            return `<tr>
                <td>${sourceBadge}</td>
                <td><strong>${escapeSA(l.company_name || l.full_name)}</strong><div style="font-size:10px;color:var(--text-dim);">${escapeSA(l.deployment_mode || '')}</div></td>
                <td>${planInfo}<div>${escapeSA(l.message || '—')}</div>${quoteInfo}</td>
                <td>${escapeSA(l.full_name)}<div style="font-size:10px;">${escapeSA(l.email)} ${escapeSA(l.phone || '')}</div></td>
                <td>
                    <div style="display:flex;gap:4px;align-items:center;flex-wrap:wrap;">
                        <select onchange="updateLeadStatusSA('${escapeSA(l.id)}', this.value)" style="font-size:11px;padding:3px;">
                            ${statusOptions.map(s => `<option value="${s.v}" ${l.status === s.v ? 'selected' : ''}>${s.l}</option>`).join('')}
                        </select>
                        ${quoteBtn}
                        ${printQuoteBtn}
                        ${convertBtn}
                    </div>
                </td>
            </tr>`;
        })
    ];
    tbody.innerHTML = rows.join('') || `<tr><td colspan="5" style="text-align:center;padding:24px;">Aucune demande ni lead.</td></tr>`;

    if (preview) {
        preview.innerHTML = `<div style="padding:12px;"><h3>📣 Leads & Demandes</h3><p style="font-size:12px;color:var(--text-muted);">Retrouvez ici les demandes d'activation d'options, de renouvellement et les prospects issus de la vitrine.</p></div>`;
    }
}

async function updateLeadStatusSA(id, status) {
    const res = await fetch(`/api/v1/super-admin/leads/${id}/status`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status })
    });
    if (res.ok) {
        showToast('Statut lead mis à jour', 'success');
        const dashRes = await fetch('/api/v1/super-admin/dashboard');
        if (dashRes.ok) {
            superAdminCache.dashboard = await dashRes.json();
            renderSuperAdminTree();
        }
    }
}

// ============================================================================
// 2. MODALES SUPER-ADMIN (DÉPLAÇABLES & REDIMENSIONNABLES)
// ============================================================================

function ensureDynamicSAModal(id, title, bodyHtml, footerHtml) {
    let overlay = document.getElementById(id);
    if (overlay) overlay.remove();
    overlay = document.createElement('div');
    overlay.className = 'modal-overlay';
    overlay.id = id;
    overlay.onclick = (e) => { if (e.target === overlay) closeModal(id); };
    overlay.innerHTML = `
        <div class="modal" style="max-width:560px;width:94vw;">
            <div class="modal-header">
                <h3>${title}</h3>
                <button class="close-btn" onclick="closeModal('${id}')">✕</button>
            </div>
            <div class="modal-body" style="max-height:70vh;overflow-y:auto;">${bodyHtml}</div>
            <div class="modal-footer">${footerHtml}</div>
        </div>
    `;
    document.body.appendChild(overlay);
    if (typeof initAllMovableResizableModals === 'function') initAllMovableResizableModals();
    openModal(id);
}

let pendingLeadConversionSA = null;

function openIssueLeadQuoteModal(idx) {
    const l = (superAdminCache.leads || [])[idx];
    if (!l) return;
    const defaultDZD = l.quote_amount_dzd > 0 ? l.quote_amount_dzd : (l.requested_plan === 'groupe_multi' ? 2400000 : (l.requested_plan === 'core_rim' ? 800000 : 1200000));
    ensureDynamicSAModal(
        'modal-sa-lead-quote',
        `📄 Émettre un Devis DZD — ${escapeSA(l.company_name || l.full_name)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <div style="padding:8px;border-radius:6px;background:var(--bg-surface);border:1px solid var(--border-color);font-size:11px;">
                Forfait demandé : <code>${escapeSA(l.requested_plan || 'suite_eqms')}</code> (${escapeSA(l.requested_billing_cycle || 'annual')}) • Mode : <code>${escapeSA(l.deployment_mode || 'saas')}</code>
            </div>
            <div class="mf-grid-2">
                <label>Montant HT (DZD) * <input id="sa-q-dzd" type="number" min="1" value="${defaultDZD}" style="width:100%;padding:6px;"></label>
                <label>Validité (jours) <input id="sa-q-days" type="number" min="1" value="${l.quote_valid_days || 30}" style="width:100%;padding:6px;"></label>
            </div>
            <label>Conditions commerciales / Notes <textarea id="sa-q-notes" rows="3" style="width:100%;padding:6px;" placeholder="Paiement par virement bancaire ou chèque certifié à réception d'accord.">${escapeSA(l.quote_notes || '')}</textarea></label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-lead-quote')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitIssueLeadQuoteSA('${escapeSA(l.id)}')">📄 Générer & Envoyer le Devis</button>`
    );
}

async function submitIssueLeadQuoteSA(leadId) {
    const amount_dzd = parseInt(document.getElementById('sa-q-dzd')?.value || '0', 10);
    const valid_days = parseInt(document.getElementById('sa-q-days')?.value || '30', 10);
    const notes = document.getElementById('sa-q-notes')?.value || '';
    if (amount_dzd <= 0) { showToast('Montant DZD invalide', 'warning'); return; }
    const res = await fetch(`/api/v1/super-admin/leads/${leadId}/quote`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ amount_dzd, valid_days, notes })
    });
    if (res.ok) {
        const data = await res.json();
        closeModal('modal-sa-lead-quote');
        showToast(`Devis ${data.quote_number} émis (${data.email_sent ? 'email envoyé' : 'prêt à imprimer'})`, 'success');
        window.open(`/api/v1/super-admin/leads/${leadId}/quote/render`, '_blank');
        const dashRes = await fetch('/api/v1/super-admin/dashboard');
        if (dashRes.ok) {
            superAdminCache.dashboard = await dashRes.json();
            renderSuperAdminTree();
        }
        await renderSuperAdminLeadsAndRequests();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur émission devis', 'error');
    }
}

function convertLeadToAccountSA(idx) {
    const l = (superAdminCache.leads || [])[idx];
    if (!l) return;
    pendingLeadConversionSA = {
        lead_id: l.id,
        group_name: l.company_name || l.full_name,
        billing_email: l.email || '',
        billing_phone: l.phone || '',
        full_name: l.full_name || '',
        plan_code: ['core_rim', 'suite_eqms', 'groupe_multi'].includes(l.requested_plan) ? l.requested_plan : 'suite_eqms',
        billing_cycle: ['trial', 'monthly', 'annual', 'multi_year'].includes(l.requested_billing_cycle) ? l.requested_billing_cycle : 'annual',
        deployment_mode: l.deployment_mode || 'saas',
        quote_amount_dzd: l.quote_amount_dzd || 0,
        options: l.requested_options || {}
    };
    openCreateAccountModal(pendingLeadConversionSA);
}

function syncCreateAccountPlanOptionsSA(plan) {
    const eqms = document.getElementById('sa-new-eqms');
    const fts = document.getElementById('sa-new-fts');
    const ai = document.getElementById('sa-new-ai');
    const dt = document.getElementById('sa-new-dt');
    if (!eqms || !fts || !ai || !dt) return;
    if (plan === 'core_rim') {
        eqms.checked = false; fts.checked = false; ai.checked = false; dt.checked = false;
    } else if (plan === 'suite_eqms') {
        eqms.checked = true; fts.checked = true; ai.checked = false; dt.checked = false;
    } else if (plan === 'groupe_multi') {
        eqms.checked = true; fts.checked = true; ai.checked = false; dt.checked = true;
    }
}

function openCreateAccountModal(prefill) {
    if (!prefill) pendingLeadConversionSA = null;
    const p = prefill || {};
    const plan = p.plan_code || 'suite_eqms';
    const cycle = p.billing_cycle || 'annual';
    const opts = p.options || {};
    const hasOpts = Object.keys(opts).length > 0;
    const eqmsChecked = hasOpts ? !!opts.eqms_enabled : (plan !== 'core_rim');
    const ftsChecked = hasOpts ? !!opts.fts_enabled : (plan !== 'core_rim');
    const aiChecked = hasOpts ? !!opts.ai_assistant_enabled : false;
    const dtChecked = hasOpts ? !!opts.multi_unit_dt_enabled : (plan === 'groupe_multi');

    ensureDynamicSAModal(
        'modal-sa-create-account',
        p.lead_id ? '✅ Activer Demande d’Enregistrement' : '🏢 Nouveau Compte Groupe SaaS',
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Nom du Groupe / Laboratoire * <input id="sa-new-name" type="text" value="${escapeSA(p.group_name || '')}" class="form-control" style="width:100%;padding:6px;"></label>
            <label>Référence Contrat <input id="sa-new-ref" type="text" placeholder="CTR-2026-001" style="width:100%;padding:6px;"></label>
            <div class="mf-grid-2">
                <label>Email Facturation <input id="sa-new-email" type="email" value="${escapeSA(p.billing_email || '')}" style="width:100%;padding:6px;"></label>
                <label>Téléphone <input id="sa-new-phone" type="text" value="${escapeSA(p.billing_phone || '')}" style="width:100%;padding:6px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Forfait
                    <select id="sa-new-plan" onchange="syncCreateAccountPlanOptionsSA(this.value)" style="width:100%;padding:6px;">
                        <option value="core_rim" ${plan === 'core_rim' ? 'selected' : ''}>Socle Réglementaire (core_rim)</option>
                        <option value="suite_eqms" ${plan === 'suite_eqms' ? 'selected' : ''}>Suite + ISO 13485 (suite_eqms)</option>
                        <option value="groupe_multi" ${plan === 'groupe_multi' ? 'selected' : ''}>Groupe Multi-Sites (groupe_multi)</option>
                    </select>
                </label>
                <label>Cycle
                    <select id="sa-new-cycle" style="width:100%;padding:6px;">
                        <option value="trial" ${cycle === 'trial' ? 'selected' : ''}>Essai 14 jours</option>
                        <option value="monthly" ${cycle === 'monthly' ? 'selected' : ''}>Mensuel</option>
                        <option value="annual" ${cycle === 'annual' ? 'selected' : ''}>Annuel (12 mois)</option>
                        <option value="multi_year" ${cycle === 'multi_year' ? 'selected' : ''}>Pluriannuel (24 mois)</option>
                    </select>
                </label>
            </div>
            <div class="mf-grid-2 gap-6" style="padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                <label><input id="sa-new-eqms" type="checkbox" ${eqmsChecked ? 'checked' : ''}> SMQ ISO 13485 (eQMS)</label>
                <label><input id="sa-new-fts" type="checkbox" ${ftsChecked ? 'checked' : ''}> Recherche FTS FR/AR</label>
                <label><input id="sa-new-ai" type="checkbox" ${aiChecked ? 'checked' : ''}> Assistant IA</label>
                <label><input id="sa-new-dt" type="checkbox" ${dtChecked ? 'checked' : ''}> Accès DT Groupe</label>
            </div>
            <label>Montant (DZD) <input id="sa-new-dzd" type="number" value="${p.quote_amount_dzd > 0 ? p.quote_amount_dzd : 1200000}" style="width:100%;padding:6px;"></label>
            <label style="display:flex;align-items:center;gap:6px;"><input id="sa-new-inv" type="checkbox" checked> Émettre la facture DZD initiale</label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-create-account')">Annuler</button>
         <button id="btn-sa-create-account-submit" class="btn-pill btn-primary" onclick="submitCreateAccountSA(this)">${p.lead_id ? 'Créer Compte & Provisionner Unité ➔' : 'Créer le Compte'}</button>`
    );
}

async function submitCreateAccountSA(btn) {
    const group_name = document.getElementById('sa-new-name')?.value?.trim();
    if (!group_name) { showToast('Nom du groupe requis', 'warning'); return; }
    return window.withSubmitLock('submitCreateAccountSA', btn || document.getElementById('btn-sa-create-account-submit'), async () => {
    const res = await fetch('/api/v1/super-admin/accounts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            group_name,
            contract_ref: document.getElementById('sa-new-ref')?.value || '',
            billing_email: document.getElementById('sa-new-email')?.value || '',
            billing_phone: document.getElementById('sa-new-phone')?.value || '',
            plan_code: document.getElementById('sa-new-plan')?.value || 'suite_eqms',
            billing_cycle: document.getElementById('sa-new-cycle')?.value || 'annual',
            amount_dzd: parseInt(document.getElementById('sa-new-dzd')?.value || '0', 10),
            create_invoice: !!document.getElementById('sa-new-inv')?.checked,
            eqms_enabled: !!document.getElementById('sa-new-eqms')?.checked,
            fts_enabled: !!document.getElementById('sa-new-fts')?.checked,
            ai_assistant_enabled: !!document.getElementById('sa-new-ai')?.checked,
            multi_unit_dt_enabled: !!document.getElementById('sa-new-dt')?.checked
        })
    });
    if (res.ok) {
        const acc = await res.json();
        closeModal('modal-sa-create-account');
        showToast('Compte Groupe créé avec succès', 'success');
        const conv = pendingLeadConversionSA;
        pendingLeadConversionSA = null;
        if (conv && conv.lead_id) {
            await fetch(`/api/v1/super-admin/leads/${conv.lead_id}/status`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ status: 'converted' })
            });
            openProvisionUnitModal(acc.id, acc.group_name, conv);
        } else {
            await loadSuperAdminSection('accounts');
        }
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur création compte', 'error');
    }
    });
}

function openEditSubscriptionModal(idx) {
    const a = superAdminCache.accounts[idx];
    const sub = a?.subscription;
    if (!a || !sub) return;

    ensureDynamicSAModal(
        'modal-sa-edit-sub',
        `⚙️ Abonnement — ${escapeSA(a.group_name)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <div class="mf-grid-2">
                <label>Forfait
                    <select id="sa-sub-plan" style="width:100%;padding:6px;">
                        ${['core_rim', 'suite_eqms', 'groupe_multi'].map(p => `<option value="${p}" ${sub.plan_code === p ? 'selected' : ''}>${p}</option>`).join('')}
                    </select>
                </label>
                <label>Statut
                    <select id="sa-sub-status" style="width:100%;padding:6px;">
                        ${['active', 'suspended'].map(s => `<option value="${s}" ${sub.status === s ? 'selected' : ''}>${s}</option>`).join('')}
                    </select>
                </label>
            </div>
            <div class="mf-grid-2">
                <label>Prolonger de (mois) <input id="sa-sub-extend" type="number" value="0" min="0" style="width:100%;padding:6px;"></label>
                <label>Montant DZD <input id="sa-sub-dzd" type="number" value="${sub.amount_dzd || 0}" style="width:100%;padding:6px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Unités Max <input id="sa-sub-units" type="number" value="${sub.max_units || 1}" style="width:100%;padding:6px;"></label>
                <label>Utilisateurs Max <input id="sa-sub-users" type="number" value="${sub.max_users || 15}" style="width:100%;padding:6px;"></label>
            </div>
            <div class="mf-grid-2 gap-6" style="margin-top:4px;">
                <label><input id="sa-sub-eqms" type="checkbox" ${sub.eqms_enabled ? 'checked' : ''}> SMQ ISO 13485 (eQMS)</label>
                <label><input id="sa-sub-ai" type="checkbox" ${sub.ai_assistant_enabled ? 'checked' : ''}> Assistant IA</label>
                <label><input id="sa-sub-fts" type="checkbox" ${sub.fts_enabled ? 'checked' : ''}> Recherche FTS FR/AR</label>
                <label><input id="sa-sub-dt" type="checkbox" ${sub.multi_unit_dt_enabled ? 'checked' : ''}> Accès DT Groupe</label>
                <label><input id="sa-sub-stock" type="checkbox" ${sub.stock_enabled ? 'checked' : ''}> Sanad WMS/ERP (Stocks &amp; eBMR)</label>
            </div>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-edit-sub')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitEditSubscriptionSA('${escapeSA(a.id)}','${escapeSA(sub.billing_cycle)}',${sub.storage_quota_bytes})">Enregistrer</button>`
    );
}

async function submitEditSubscriptionSA(accountId, cycle, storageQuota) {
    const res = await fetch(`/api/v1/super-admin/accounts/${accountId}/subscription`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            plan_code: document.getElementById('sa-sub-plan').value,
            billing_cycle: cycle || 'annual',
            status: document.getElementById('sa-sub-status').value,
            extend_months: parseInt(document.getElementById('sa-sub-extend').value || '0', 10),
            amount_dzd: parseInt(document.getElementById('sa-sub-dzd').value || '0', 10),
            max_units: parseInt(document.getElementById('sa-sub-units').value || '1', 10),
            max_users: parseInt(document.getElementById('sa-sub-users').value || '15', 10),
            storage_quota_bytes: storageQuota,
            eqms_enabled: !!document.getElementById('sa-sub-eqms').checked,
            ai_assistant_enabled: !!document.getElementById('sa-sub-ai').checked,
            fts_enabled: !!document.getElementById('sa-sub-fts').checked,
            multi_unit_dt_enabled: !!document.getElementById('sa-sub-dt').checked,
            stock_enabled: !!document.getElementById('sa-sub-stock')?.checked
        })
    });
    if (res.ok) {
        closeModal('modal-sa-edit-sub');
        showToast('Abonnement mis à jour', 'success');
        await renderSuperAdminAccounts();
    } else {
        showToast('Erreur mise à jour abonnement', 'error');
    }
}

function slugifySA(str) {
    return String(str || '').toLowerCase()
        .normalize('NFD').replace(/[\u0300-\u036f]/g, '')
        .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40);
}

function generateTempPasswordSA() {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789';
    let pwd = 'Sanad#2026!';
    for (let i = 0; i < 6; i++) pwd += chars[Math.floor(Math.random() * chars.length)];
    return pwd;
}

function openProvisionUnitModal(accountId, groupName, prefill) {
    const p = prefill || {};
    const slugGuess = slugifySA(p.group_name || groupName);
    const nameParts = String(p.full_name || '').trim().split(/\s+/);
    const fn = nameParts[0] || '';
    const ln = nameParts.slice(1).join(' ') || '';
    const isSilo = p.deployment_mode === 'dedicated_silo';
    const tempPwd = p.lead_id ? generateTempPasswordSA() : '';

    ensureDynamicSAModal(
        'modal-sa-provision-unit',
        `🏭 Provisionner une Unité — ${escapeSA(groupName)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Raison Sociale Unité * <input id="sa-u-legal" type="text" value="${escapeSA(p.group_name || groupName || '')}" placeholder="Ex: BIOGALENIC Usine Alger" style="width:100%;padding:6px;"></label>
            <div class="mf-grid-2">
                <label>Slug * <input id="sa-u-slug" type="text" value="${escapeSA(slugGuess)}" placeholder="biogalenic-alger" style="width:100%;padding:6px;"></label>
                <label>N° Agrément MIPH <input id="sa-u-miph" type="text" placeholder="Optionnel (si en cours)" style="width:100%;padding:6px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Type d'hébergement
                    <select id="sa-u-iso" style="width:100%;padding:6px;">
                        <option value="shared_db" ${!isSilo ? 'selected' : ''}>🗄️ Mutualisé (DB partagée)</option>
                        <option value="dedicated_silo" ${isSilo ? 'selected' : ''}>🛡️ Silo Docker Dédié (DB séparée)</option>
                    </select>
                </label>
                <label>URL Silo (si Silo Dédié) <input id="sa-u-silo-url" type="text" placeholder="https://<slug>.<domaine>" style="width:100%;padding:6px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Sous-domaine <input id="sa-u-sub" type="text" value="${escapeSA(slugGuess ? slugGuess + '.' + getSaaSBaseDomainSA() : '')}" placeholder="<slug>.<domaine>" style="width:100%;padding:6px;"></label>
                <label>Domaine perso (optionnel) <input id="sa-u-custom" type="text" placeholder="reglementaire.labo.dz" style="width:100%;padding:6px;"></label>
            </div>
            <hr style="border:none;border-top:1px solid var(--border-color);margin:4px 0;">
            <div style="font-weight:700;">Premier Administrateur Laboratoire :</div>
            <div class="mf-grid-2">
                <label>Prénom <input id="sa-u-fn" type="text" value="${escapeSA(fn)}" style="width:100%;padding:6px;"></label>
                <label>Nom <input id="sa-u-ln" type="text" value="${escapeSA(ln)}" style="width:100%;padding:6px;"></label>
            </div>
            <label>Email Admin * <input id="sa-u-email" type="email" value="${escapeSA(p.billing_email || '')}" style="width:100%;padding:6px;"></label>
            <label>Mot de passe initial * (≥ 8 car.) <input id="sa-u-pwd" type="text" value="${escapeSA(tempPwd)}" style="width:100%;padding:6px;font-family:monospace;"></label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-provision-unit')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitProvisionUnitSA('${escapeSA(accountId)}')">🚀 Provisionner</button>`
    );
}

function copySACredentialsText() {
    const txt = document.getElementById('sa-creds-summary')?.value || '';
    if (!txt) return;
    navigator.clipboard?.writeText(txt).then(() => showToast('Accès copiés dans le presse-papiers', 'success'));
}

async function submitProvisionUnitSA(accountId) {
    const adminEmail = document.getElementById('sa-u-email').value;
    const adminPwd = document.getElementById('sa-u-pwd').value;
    const res = await fetch(`/api/v1/super-admin/accounts/${accountId}/units`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            legal_name: document.getElementById('sa-u-legal').value,
            slug: document.getElementById('sa-u-slug').value,
            miph_license_number: document.getElementById('sa-u-miph').value,
            subdomain: document.getElementById('sa-u-sub').value,
            custom_domain: document.getElementById('sa-u-custom').value,
            isolation_mode: document.getElementById('sa-u-iso')?.value || 'shared_db',
            silo_base_url: document.getElementById('sa-u-silo-url')?.value || '',
            admin_first_name: document.getElementById('sa-u-fn').value,
            admin_last_name: document.getElementById('sa-u-ln').value,
            admin_email: adminEmail,
            admin_password: adminPwd
        })
    });
    if (res.ok) {
        const data = await res.json();
        closeModal('modal-sa-provision-unit');
        showToast('Unité provisionnée avec succès', 'success');
        const accessUrl = data.access_url || (window.location.origin + '/app');
        const smtpInfo = data.welcome_email_sent
            ? '✅ Email de bienvenue envoyé automatiquement via SMTP.'
            : 'ℹ️ SMTP non configuré : transmettez ces accès manuellement au client.';
        const summary = `Unité : ${data.legal_name}\nURL d'accès : ${accessUrl}\nEmail Admin : ${adminEmail}\nMot de passe initial : ${adminPwd}`;
        ensureDynamicSAModal(
            'modal-sa-unit-credentials',
            '✅ Espace Client Activé — Accès Initiaux',
            `<div style="display:flex;flex-direction:column;gap:10px;font-size:12px;">
                <div style="padding:8px;border-radius:6px;background:rgba(16,185,129,0.1);color:var(--accent-emerald);font-weight:600;">${smtpInfo}</div>
                <textarea id="sa-creds-summary" rows="5" readonly style="width:100%;font-family:monospace;font-size:12px;padding:8px;background:var(--bg-surface);color:var(--text-main);border:1px solid var(--border-color);border-radius:6px;">${escapeSA(summary)}</textarea>
            </div>`,
            `<button class="btn-pill" onclick="copySACredentialsText()">📋 Copier les accès</button>
             <button class="btn-pill btn-primary" onclick="closeModal('modal-sa-unit-credentials')">Fermer</button>`
        );
        await loadSuperAdminSection('accounts');
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur provisioning', 'error');
    }
}

function openCreateInvoiceModal(accountId, groupName, defaultDZD) {
    ensureDynamicSAModal(
        'modal-sa-create-invoice',
        `💳 Émettre Facture DZD — ${escapeSA(groupName)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Période couverte * <input id="sa-inv-period" type="text" value="Année 2026-2027" style="width:100%;padding:6px;"></label>
            <label>Durée (mois) <input id="sa-inv-months" type="number" value="12" style="width:100%;padding:6px;"></label>
            <label>Montant (DZD) * <input id="sa-inv-dzd" type="number" value="${defaultDZD || 1200000}" style="width:100%;padding:6px;"></label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-create-invoice')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitCreateInvoiceSA('${escapeSA(accountId)}')">Émettre Facture</button>`
    );
}

async function submitCreateInvoiceSA(accountId) {
    const res = await fetch('/api/v1/super-admin/invoices', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            saas_account_id: accountId,
            period_label: document.getElementById('sa-inv-period').value,
            period_months: parseInt(document.getElementById('sa-inv-months').value || '12', 10),
            amount_dzd: parseInt(document.getElementById('sa-inv-dzd').value || '0', 10)
        })
    });
    if (res.ok) {
        closeModal('modal-sa-create-invoice');
        showToast('Facture DZD émise', 'success');
        await loadSuperAdminSection('invoices');
    } else {
        showToast('Erreur émission facture', 'error');
    }
}

function previewPaymentProofModal(invoiceId, invoiceNumber) {
    ensureDynamicSAModal(
        'modal-sa-view-proof',
        `🧾 Justificatif de Paiement — ${escapeSA(invoiceNumber)}`,
        `<iframe src="/api/v1/tenant/invoices/${escapeSA(invoiceId)}/proof" style="width:100%;height:60vh;border:1px solid var(--border-color);border-radius:6px;"></iframe>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-view-proof')">Fermer</button>`
    );
}

function openRelanceModal(accountId, groupName, billingEmail, alertType, defaultMsg) {
    const prefill = defaultMsg
        ? `Bonjour ${groupName},\n\nNous vous informons concernant votre abonnement SANAD PHARMA : ${defaultMsg}.\nMerci de procéder au renouvellement ou de téléverser votre preuve de paiement depuis votre espace.\n\nCordialement,\nÉquipe SANAD PHARMA`
        : `Bonjour ${groupName},\n\nRappel concernant le suivi de votre abonnement SANAD PHARMA.\n\nCordialement,\nÉquipe SANAD PHARMA`;

    ensureDynamicSAModal(
        'modal-sa-relance',
        `📣 Relancer — ${escapeSA(groupName)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Titre <input id="sa-rel-title" type="text" value="Relance Abonnement SANAD PHARMA" style="width:100%;padding:6px;"></label>
            <label>Email destinataire (si SMTP configuré) <input id="sa-rel-email" type="email" value="${escapeSA(billingEmail || '')}" style="width:100%;padding:6px;"></label>
            <label>Message (affiché en alerte in-app + email) <textarea id="sa-rel-msg" rows="5" style="width:100%;padding:6px;">${escapeSA(prefill)}</textarea></label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-relance')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitRelanceSA('${escapeSA(accountId)}','${escapeSA(alertType || 'relance_expiration')}')">Envoyer Relance</button>`
    );
}

async function submitRelanceSA(accountId, category) {
    const res = await fetch('/api/v1/super-admin/relances', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            saas_account_id: accountId,
            billing_email: document.getElementById('sa-rel-email').value,
            category,
            title: document.getElementById('sa-rel-title').value,
            message: document.getElementById('sa-rel-msg').value
        })
    });
    if (res.ok) {
        const data = await res.json();
        closeModal('modal-sa-relance');
        showToast(data.sent_via_email ? 'Relance envoyée (In-App + Email)' : 'Relance enregistrée (In-App)', 'success');
    } else {
        showToast('Erreur envoi relance', 'error');
    }
}

async function openDTGroupeGrantModal(accountId, groupName) {
    const [dtRes, unitRes] = await Promise.all([
        fetch(`/api/v1/super-admin/accounts/${accountId}/dt-users`),
        fetch(`/api/v1/super-admin/units?account_id=${accountId}`)
    ]);
    const dtUsers = dtRes.ok ? await dtRes.json() : [];
    const units = unitRes.ok ? await unitRes.json() : [];

    ensureDynamicSAModal(
        'modal-sa-dt-grant',
        `⚖️ Habilitations DT Groupe — ${escapeSA(groupName)}`,
        dtUsers.length === 0
            ? `<p style="font-size:12px;">Aucun utilisateur avec le rôle <code>directeur_technique</code> dans ce groupe.</p>`
            : `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
                <label>Directeur Technique
                    <select id="sa-dt-user" style="width:100%;padding:6px;">
                        ${dtUsers.map(u => `<option value="${escapeSA(u.id)}">${escapeSA(u.first_name)} ${escapeSA(u.last_name)} (${escapeSA(u.organization_name)})</option>`).join('')}
                    </select>
                </label>
                <label>Unité cible à autoriser
                    <select id="sa-dt-unit" style="width:100%;padding:6px;">
                        ${units.map(u => `<option value="${escapeSA(u.id)}">${escapeSA(u.legal_name)} (${escapeSA(u.slug)})</option>`).join('')}
                    </select>
                </label>
            </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-dt-grant')">Fermer</button>
         ${dtUsers.length > 0 ? `<button class="btn-pill btn-primary" onclick="submitDTGroupeGrantSA()">Accorder Accès Multi-Unités</button>` : ''}`
    );
}

async function submitDTGroupeGrantSA() {
    const res = await fetch('/api/v1/super-admin/dt-groupe/grant', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            user_id: document.getElementById('sa-dt-user').value,
            organization_id: document.getElementById('sa-dt-unit').value
        })
    });
    if (res.ok) {
        closeModal('modal-sa-dt-grant');
        showToast('Habilitation DT Groupe accordée', 'success');
    } else {
        showToast('Erreur habilitation DT Groupe', 'error');
    }
}

// ============================================================================
// 3. CÔTÉ CLIENT : ABONNEMENT, PREUVE PAIEMENT DZD, OPTIONS VERROUILLÉES & DT GROUPE
// ============================================================================

async function openTenantSubscriptionModal() {
    const res = await fetch('/api/v1/tenant/subscription');
    if (!res.ok) {
        showToast('Impossible de charger votre abonnement', 'error');
        return;
    }
    const d = await res.json();
    const sub = d.subscription || {};
    const f = d.features || {};
    const invoices = d.invoices || [];
    const relances = d.relances || [];
    const pctStorage = d.storage_quota_bytes ? Math.round((d.storage_used_bytes || 0) * 100 / d.storage_quota_bytes) : 0;

    const relancesHtml = relances.length > 0
        ? `<div style="background:#fef3c7;border:1px solid #f59e0b;border-radius:6px;padding:8px;margin-bottom:10px;font-size:11px;color:#78350f;">
            <strong>📣 Messages de l'éditeur SANAD PHARMA :</strong>
            ${relances.slice(0, 3).map(r => `<div style="margin-top:4px;">• <strong>${escapeSA(r.title)}</strong> : ${escapeSA(r.message)}</div>`).join('')}
        </div>`
        : '';

    const invHtml = invoices.length === 0
        ? `<p style="font-size:11px;color:var(--text-muted);">Aucune facture enregistrée.</p>`
        : `<table style="width:100%;border-collapse:collapse;font-size:11px;">
            <thead><tr style="border-bottom:1px solid var(--border-color);text-align:left;">
                <th style="padding:6px;">Facture</th><th>Période</th><th>Montant</th><th>Statut</th><th>Action</th>
            </tr></thead>
            <tbody>
            ${invoices.map(inv => `<tr style="border-bottom:1px solid var(--border-color);">
                <td style="padding:6px;"><strong>${escapeSA(inv.invoice_number)}</strong></td>
                <td>${escapeSA(inv.period_label)}</td>
                <td>${formatDZD(inv.amount_dzd)}</td>
                <td>${statusBadgeSA(inv.status)}</td>
                <td style="padding:4px 0;">
                    <div style="display:flex;gap:4px;align-items:center;">
                        ${(inv.status === 'pending_payment' || inv.status === 'rejected') ? `<button class="btn-pill btn-primary" onclick="openUploadProofModal('${escapeSA(inv.id)}','${escapeSA(inv.invoice_number)}')">📤 Téléverser Preuve</button>` : ''}
                        <button class="btn-pill" onclick="window.open('/api/v1/tenant/invoices/${escapeSA(inv.id)}/render','_blank')">🖨️ Facture</button>
                    </div>
                </td>
            </tr>`).join('')}
            </tbody>
        </table>`;

    ensureDynamicSAModal(
        'modal-tenant-subscription',
        '💳 Mon Abonnement & Facturation SANAD PHARMA',
        `<div style="display:flex;flex-direction:column;gap:10px;font-size:12px;">
            ${relancesHtml}
            <div style="display:flex;justify-content:space-between;align-items:center;">
                <div>Forfait : <code>${escapeSA(sub.plan_code || 'suite_eqms')}</code> (${escapeSA(sub.billing_cycle || 'annual')})</div>
                ${statusBadgeSA(d.effective_status)}
            </div>
            <div>Échéance : <strong>${sub.expires_at ? new Date(sub.expires_at).toLocaleDateString('fr-FR') : '—'}</strong> (${sub.days_remaining ?? '—'} jours restants)</div>
            <div>Stockage CAS : <strong>${formatBytesSA(d.storage_used_bytes)} / ${formatBytesSA(d.storage_quota_bytes)} (${pctStorage}%)</strong> • Utilisateurs actifs : <strong>${d.users_count} / ${sub.max_users || '—'}</strong></div>
            <div style="display:flex;gap:6px;flex-wrap:wrap;">
                <button class="btn-pill" onclick="submitClientOptionRequest('eqms_enabled','SMQ ISO 13485:2016')">${f.eqms_enabled ? '✅' : '🔒'} SMQ ISO 13485</button>
                <button class="btn-pill" onclick="submitClientOptionRequest('ai_assistant_enabled','Assistant IA')">${f.ai_assistant_enabled ? '✅' : '🔒'} Assistant IA</button>
                <button class="btn-pill" onclick="submitClientOptionRequest('fts_enabled','Recherche FTS FR/AR')">${f.fts_enabled ? '✅' : '🔒'} FTS FR/AR</button>
            </div>
            <h4 style="margin:6px 0 2px;">📄 Factures DZD</h4>
            ${invHtml}
        </div>`,
        `<button class="btn-pill" onclick="submitClientRenewalRequest()">🔄 Demander Renouvellement</button>
         <button class="btn-pill" onclick="closeModal('modal-tenant-subscription')">Fermer</button>`
    );
}

function openUploadProofModal(invoiceId, invoiceNumber) {
    ensureDynamicSAModal(
        'modal-upload-proof',
        `📤 Preuve de Paiement — ${escapeSA(invoiceNumber)}`,
        `<div style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Référence virement / chèque / BC * <input id="proof-ref" type="text" placeholder="VIR-CPA-2026-8841" style="width:100%;padding:6px;"></label>
            <label>Justificatif (PDF, PNG, JPG) * <input id="proof-file" type="file" accept=".pdf,.png,.jpg,.jpeg" style="width:100%;padding:6px;"></label>
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-upload-proof')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitPaymentProof('${escapeSA(invoiceId)}')">Envoyer à l'Éditeur</button>`
    );
}

async function submitPaymentProof(invoiceId) {
    const fileInput = document.getElementById('proof-file');
    const ref = document.getElementById('proof-ref')?.value || '';
    if (!fileInput?.files?.[0]) {
        showToast('Veuillez sélectionner un fichier justificatif', 'warning');
        return;
    }
    const fd = new FormData();
    fd.append('payment_reference', ref);
    fd.append('proof_file', fileInput.files[0]);

    const res = await fetch(`/api/v1/tenant/invoices/${invoiceId}/proof`, { method: 'POST', body: fd });
    if (res.ok) {
        closeModal('modal-upload-proof');
        showToast('Preuve de paiement transmise à SANAD PHARMA', 'success');
        await openTenantSubscriptionModal();
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur envoi preuve', 'error');
    }
}

function showLockedOptionModal(featureKey, featureLabel) {
    ensureDynamicSAModal(
        'modal-locked-option',
        `🔒 Option disponible sur demande`,
        `<div style="font-size:12px;line-height:1.5;">
            Le module <strong>${escapeSA(featureLabel)}</strong> n'est pas inclus dans votre forfait actuel.<br>
            Vous pouvez envoyer une demande d'activation immédiate à l'éditeur SANAD PHARMA.
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-locked-option')">Fermer</button>
         <button class="btn-pill btn-primary" onclick="submitClientOptionRequest('${escapeSA(featureKey)}','${escapeSA(featureLabel)}');closeModal('modal-locked-option');">📣 Demander l'activation</button>`
    );
}

async function submitClientOptionRequest(featureKey, featureLabel) {
    const res = await fetch('/api/v1/tenant/requests', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            category: 'option_request',
            requested_feature: featureKey,
            title: `Demande d'activation : ${featureLabel}`,
            message: `Le laboratoire souhaite activer l'option ${featureLabel} (${featureKey}).`
        })
    });
    if (res.ok) showToast(`Demande envoyée pour ${featureLabel}`, 'success');
}

async function submitClientRenewalRequest() {
    const msg = await showPromptModal('Demande de renouvellement', 'Précisez la durée souhaitée ou votre n° de bon de commande :', 'Renouvellement annuel 12 mois');
    if (!msg) return;
    const res = await fetch('/api/v1/tenant/requests', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            category: 'renewal_request',
            title: 'Demande de renouvellement d\'abonnement',
            message: msg
        })
    });
    if (res.ok) showToast('Demande de renouvellement transmise à l\'éditeur', 'success');
}

async function openDTGroupeModal() {
    const res = await fetch('/api/v1/dt-groupe/units');
    if (!res.ok) {
        showToast('Impossible de charger les unités DT Groupe', 'error');
        return;
    }
    const units = await res.json();
    ensureDynamicSAModal(
        'modal-dt-groupe-units',
        '⚖️ DT Groupe — Vue Consolidée & Bascule d\'Unité',
        `<div style="display:flex;flex-direction:column;gap:8px;">
            ${(units || []).map(u => `
                <div style="display:flex;justify-content:space-between;align-items:center;padding:10px;border:1px solid var(--border-color);border-radius:6px;background:${u.is_current ? 'var(--bg-hover)' : 'transparent'};">
                    <div>
                        <strong>${escapeSA(u.legal_name)}</strong> ${u.is_current ? '<span style="font-size:10px;color:var(--accent-emerald);font-weight:700;">(Active)</span>' : ''}
                        <div style="font-size:11px;color:var(--text-dim);">Dossiers ouverts: ${u.open_dossiers} • Alertes MV: ${u.pending_mv_alerts} • Signatures GED: ${u.pending_ged_signs}</div>
                    </div>
                    ${u.is_current ? '' : `<button class="btn-pill btn-primary" onclick="switchDTGroupeUnit('${escapeSA(u.organization_id)}')">Basculer</button>`}
                </div>
            `).join('')}
        </div>`,
        `<button class="btn-pill" onclick="closeModal('modal-dt-groupe-units')">Fermer</button>`
    );
}

async function switchDTGroupeUnit(targetOrgId) {
    const res = await fetch('/api/v1/auth/switch-unit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ target_organization_id: targetOrgId })
    });
    if (res.ok) {
        showToast('Unité active basculée — rechargement du cockpit...', 'success');
        setTimeout(() => window.location.reload(), 400);
    } else {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur bascule d\'unité', 'error');
    }
}

// ============================================================================
// 5. SOCLE JURIDIQUE GLOBAL & VEILLE RÉGLEMENTAIRE (SUPER-ADMIN SAAS)
// ============================================================================

async function renderSuperAdminWatch() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const preview = document.getElementById('preview-body');
    if (!tbody || !thead) return;

    try {
        const res = await fetch('/api/v1/super-admin/regulatory-watch');
        if (!res.ok) throw new Error('Erreur chargement socle juridique');
        const data = await res.json();
        const items = data.items || [];
        superAdminCache.watch = items;

        thead.innerHTML = `<tr>
            <th>Référence &amp; PDF</th>
            <th>Intitulé (FR / AR)</th>
            <th>JORADP &amp; Dates</th>
            <th>Catégorie / Impact</th>
            <th>Actions Éditeur</th>
        </tr>`;

        tbody.innerHTML = items.map((it, idx) => {
            const pubDate = (it.published_date || '').substring(0, 10);
            const effDate = (it.effective_date || '').substring(0, 10);
            const pdfBtn = it.has_embedded_pdf
                ? `<button type="button" class="btn-pill" style="font-size:10px;padding:2px 7px;background:#0284c7;color:#fff;border:none;" onclick="openGlobalWatchPDFByIndex(${idx})">📄 PDF (${Math.max(1, Math.round((it.document_size_bytes || 0) / 1024))} Ko)</button>`
                : `<span style="font-size:10px;color:var(--text-dim);">Sans PDF</span>`;
            const impBg = it.impact_level === 'critique' ? '#fee2e2;color:#991b1b' : (it.impact_level === 'majeur' ? '#fef3c7;color:#92400e' : '#e2e8f0;color:#334155');
            return `<tr>
                <td>
                    <div><code style="font-weight:700;">${escapeSA(it.legal_reference)}</code></div>
                    <div style="margin-top:4px;">${pdfBtn}</div>
                </td>
                <td>
                    <strong>${escapeSA(it.title_fr)}</strong>
                    ${it.title_ar ? `<div style="font-size:11px;color:var(--text-dim);direction:rtl;">${escapeSA(it.title_ar)}</div>` : ''}
                    <div style="font-size:10.5px;color:var(--text-dim);margin-top:2px;">${escapeSA((it.summary_fr || '').slice(0, 120))}${(it.summary_fr || '').length > 120 ? '…' : ''}</div>
                </td>
                <td style="font-size:11px;">
                    <div><strong>${escapeSA(it.joradp_number || 'Bulletin ANPP')}</strong></div>
                    <div style="font-size:10px;color:var(--text-dim);">Publié : ${escapeSA(pubDate)}</div>
                    <div style="font-size:10px;color:var(--text-dim);">Effet : ${escapeSA(effDate)}</div>
                </td>
                <td>
                    <div><code>${escapeSA(it.category)}</code></div>
                    <div style="margin-top:4px;"><span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;background:${impBg};">${escapeSA((it.impact_level || '').toUpperCase())}</span></div>
                </td>
                <td>
                    <div style="display:flex;gap:5px;flex-wrap:wrap;">
                        <button class="btn-pill" onclick="openGlobalWatchFormModal(${idx})">✏️ Éditer</button>
                        <button class="btn-pill" style="background:#fee2e2;color:#991b1b;border-color:#fecaca;" data-id="${escapeSA(it.id)}" data-ref="${escapeSA(it.legal_reference)}" onclick="deleteGlobalWatchSA(this.dataset.id, this.dataset.ref)">🗑️</button>
                    </div>
                </td>
            </tr>`;
        }).join('') || `<tr><td colspan="5" style="text-align:center;color:var(--text-dim);padding:16px;">Aucun texte dans le socle global.</td></tr>`;

        let flagsItems = [];
        try {
            const fRes = await fetch('/api/v1/super-admin/regulatory-flags');
            if (fRes.ok) {
                const fData = await fRes.json();
                flagsItems = fData.items || [];
            }
        } catch (_) {}

        if (preview) {
            const flagsHtml = flagsItems.length > 0 ? `
                <div style="border-top:1px solid var(--border-color);padding-top:10px;display:flex;flex-direction:column;gap:8px;">
                    <div style="font-weight:800;font-size:12.5px;">🎛️ Mesures Réglementaires Transitoires (Pilotage Global SaaS)</div>
                    ${flagsItems.map(fl => {
                        const expStr = fl.expires_hint ? String(fl.expires_hint).substring(0, 10) : '';
                        const badge = fl.enabled
                            ? `<span style="padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;background:#dcfce7;color:#166534;">✅ Active</span>`
                            : `<span style="padding:2px 8px;border-radius:10px;font-size:10px;font-weight:700;background:#fee2e2;color:#991b1b;">⏸️ Désactivée</span>`;
                        const btnLabel = fl.enabled ? '⏸️ Désactiver cette mesure' : '✅ Réactiver cette mesure';
                        const btnStyle = fl.enabled ? 'background:#fef3c7;color:#92400e;border-color:#fcd34d;' : 'background:#dcfce7;color:#166534;border-color:#86efac;';
                        return `<div style="padding:10px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);display:flex;flex-direction:column;gap:6px;">
                            <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:6px;">
                                <strong>${escapeSA(fl.label_fr)}</strong>
                                ${badge}
                            </div>
                            <div style="font-size:11px;color:#1d4ed8;font-weight:600;">${escapeSA(fl.legal_reference)}${expStr ? ` · Échéance indicative : ${escapeSA(expStr)}` : ''}</div>
                            <div style="font-size:11px;color:var(--text-dim);line-height:1.45;">${escapeSA(fl.description_fr)}</div>
                            <div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:6px;margin-top:2px;">
                                <span style="font-size:10px;color:var(--text-dim);">Modifié par : ${escapeSA(fl.updated_by || 'system')}</span>
                                <button type="button" class="btn-pill" style="${btnStyle}font-weight:700;" data-key="${escapeSA(fl.flag_key)}" data-label="${escapeSA(fl.label_fr)}" data-next="${fl.enabled ? 'false' : 'true'}" onclick="toggleGlobalRegulatoryFlagSA(this.dataset.key, this.dataset.label, this.dataset.next === 'true')">${btnLabel}</button>
                            </div>
                        </div>`;
                    }).join('')}
                </div>
            ` : '';

            preview.innerHTML = `<div style="display:flex;flex-direction:column;gap:10px;">
                <h3 style="margin:0;font-size:14px;">📚 Socle Juridique Centralisé (${items.length} textes)</h3>
                <p style="font-size:12px;color:var(--text-dim);margin:0;">Toute publication ou mise à jour effectuée ici est immédiatement visible sans duplication par l'ensemble des tenants mutualisés (<code>shared_db</code>), et peut être diffusée aux Silos dédiés et instances On-Premise.</p>
                <div style="display:flex;gap:8px;flex-wrap:wrap;">
                    <button class="btn-pill btn-primary" onclick="openGlobalWatchFormModal(-1)">➕ Publier un Texte Officiel</button>
                    <button class="btn-pill" style="background:#0f766e;color:#fff;border-color:#0f766e;" onclick="broadcastWatchToSilosSA()">📡 Diffuser vers les Silos</button>
                    <button class="btn-pill" onclick="exportWatchPkgSA()">📦 Exporter Paquet .pkg</button>
                </div>
                ${flagsHtml}
            </div>`;
        }
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function toggleGlobalRegulatoryFlagSA(flagKey, label, nextEnabled) {
    const actionTxt = nextEnabled ? 'réactiver' : 'désactiver';
    const ok = await showConfirmModal(
        `${nextEnabled ? '✅ Réactiver' : '⏸️ Désactiver'} cette mesure transitoire ?`,
        `Voulez-vous <strong>${actionTxt}</strong> globalement <strong>${escapeSA(label)}</strong> pour tous les laboratoires ?<br><span style="font-size:11.5px;color:var(--text-dim);">Les dossiers historiques déjà enregistrés resteront intacts et consultables (conformité ALCOA+).</span>`,
        { confirmText: nextEnabled ? '✅ Réactiver' : '⏸️ Désactiver', danger: !nextEnabled }
    );
    if (!ok) return;

    try {
        const res = await fetch(`/api/v1/super-admin/regulatory-flags/${encodeURIComponent(flagKey)}`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ enabled: nextEnabled })
        });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur mise à jour mesure transitoire', 'error');
            return;
        }
        showToast(`Mesure transitoire ${nextEnabled ? 'activée' : 'désactivée'} avec succès (tracé en Audit Trail).`, 'success');
        await renderSuperAdminWatch();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

function openGlobalWatchFormModal(idx) {
    const isEdit = idx >= 0 && superAdminCache.watch[idx];
    const it = isEdit ? superAdminCache.watch[idx] : {};
    const pubVal = it.published_date ? String(it.published_date).substring(0, 10) : new Date().toISOString().slice(0, 10);
    const effVal = it.effective_date ? String(it.effective_date).substring(0, 10) : pubVal;

    ensureDynamicSAModal(
        'modal-sa-global-watch',
        isEdit ? `✏️ Modifier Texte Officiel — ${escapeSA(it.legal_reference)}` : '➕ Publier un Texte Officiel Global (SaaS)',
        `<form id="form-sa-global-watch" style="display:flex;flex-direction:column;gap:8px;font-size:12px;">
            <label>Intitulé (Français) * <input id="sa-gw-title" type="text" required value="${escapeSA(it.title_fr || '')}" style="width:100%;padding:6px;margin-top:2px;"></label>
            <label>Intitulé (Arabe) <input id="sa-gw-title-ar" type="text" dir="rtl" value="${escapeSA(it.title_ar || '')}" style="width:100%;padding:6px;margin-top:2px;"></label>
            <div class="mf-grid-2">
                <label>Référence Officielle * <input id="sa-gw-ref" type="text" required value="${escapeSA(it.legal_reference || '')}" style="width:100%;padding:6px;margin-top:2px;"></label>
                <label>N° JORADP / Bulletin <input id="sa-gw-joradp" type="text" value="${escapeSA(it.joradp_number || '')}" style="width:100%;padding:6px;margin-top:2px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Date Publication * <input id="sa-gw-pub" type="date" required value="${escapeSA(pubVal)}" style="width:100%;padding:6px;margin-top:2px;"></label>
                <label>Date Effet <input id="sa-gw-eff" type="date" value="${escapeSA(effVal)}" style="width:100%;padding:6px;margin-top:2px;"></label>
            </div>
            <div class="mf-grid-2">
                <label>Catégorie
                    <select id="sa-gw-cat" style="width:100%;padding:6px;margin-top:2px;">
                        <option value="enregistrement_amm" ${it.category === 'enregistrement_amm' ? 'selected' : ''}>Enregistrement &amp; AMM</option>
                        <option value="dispositifs_medicaux" ${it.category === 'dispositifs_medicaux' ? 'selected' : ''}>Dispositifs Médicaux</option>
                        <option value="bpf_inspection" ${it.category === 'bpf_inspection' ? 'selected' : ''}>BPF &amp; Inspection</option>
                        <option value="redevances_tarifs" ${it.category === 'redevances_tarifs' ? 'selected' : ''}>Redevances &amp; Tarifs</option>
                        <option value="pharmacovigilance" ${it.category === 'pharmacovigilance' ? 'selected' : ''}>Pharmacovigilance</option>
                        <option value="essais_cliniques_be" ${it.category === 'essais_cliniques_be' ? 'selected' : ''}>Essais Cliniques &amp; BE</option>
                    </select>
                </label>
                <label>Niveau d'Impact
                    <select id="sa-gw-impact" style="width:100%;padding:6px;margin-top:2px;">
                        <option value="critique" ${it.impact_level === 'critique' ? 'selected' : ''}>Critique</option>
                        <option value="majeur" ${!it.impact_level || it.impact_level === 'majeur' ? 'selected' : ''}>Majeur</option>
                        <option value="mineur" ${it.impact_level === 'mineur' ? 'selected' : ''}>Mineur</option>
                    </select>
                </label>
            </div>
            <label>Résumé Réglementaire * <textarea id="sa-gw-summary" rows="3" required style="width:100%;padding:6px;margin-top:2px;">${escapeSA(it.summary_fr || '')}</textarea></label>
            <label>Note d'orientation éditeur (optionnel) <textarea id="sa-gw-analysis" rows="2" style="width:100%;padding:6px;margin-top:2px;">${escapeSA(it.impact_analysis || '')}</textarea></label>
            <label>URL Source Officielle <input id="sa-gw-url" type="url" value="${escapeSA(it.source_url || '')}" style="width:100%;padding:6px;margin-top:2px;"></label>
            <label>Document PDF Officiel (optionnel, remplace l'existant si fourni) <input id="sa-gw-pdf" type="file" accept="application/pdf,.pdf" style="width:100%;padding:4px;margin-top:2px;"></label>
        </form>`,
        `<button class="btn-pill" onclick="closeModal('modal-sa-global-watch')">Annuler</button>
         <button class="btn-pill btn-primary" onclick="submitGlobalWatchSA('${isEdit ? escapeSA(it.id) : ''}')">${isEdit ? '💾 Enregistrer' : '🌐 Publier pour tous les tenants'}</button>`
    );
}

async function submitGlobalWatchSA(existingId) {
    const title = document.getElementById('sa-gw-title').value.trim();
    const ref = document.getElementById('sa-gw-ref').value.trim();
    const pub = document.getElementById('sa-gw-pub').value;
    const summary = document.getElementById('sa-gw-summary').value.trim();
    if (!title || !ref || !pub || !summary) {
        showToast('Veuillez renseigner les champs obligatoires (*).', 'warning');
        return;
    }

    const fd = new FormData();
    fd.append('title_fr', title);
    fd.append('title_ar', document.getElementById('sa-gw-title-ar').value.trim());
    fd.append('legal_reference', ref);
    fd.append('joradp_number', document.getElementById('sa-gw-joradp').value.trim());
    fd.append('published_date', pub);
    fd.append('effective_date', document.getElementById('sa-gw-eff').value || pub);
    fd.append('category', document.getElementById('sa-gw-cat').value);
    fd.append('impact_level', document.getElementById('sa-gw-impact').value);
    fd.append('summary_fr', summary);
    fd.append('impact_analysis', document.getElementById('sa-gw-analysis').value.trim());
    fd.append('source_url', document.getElementById('sa-gw-url').value.trim());
    fd.append('compliance_status', 'en_vigueur');

    const pdfInput = document.getElementById('sa-gw-pdf');
    if (pdfInput && pdfInput.files && pdfInput.files[0]) {
        fd.append('document_pdf', pdfInput.files[0]);
    }

    const url = existingId ? `/api/v1/super-admin/regulatory-watch/${encodeURIComponent(existingId)}` : '/api/v1/super-admin/regulatory-watch';
    const method = existingId ? 'PUT' : 'POST';

    const res = await fetch(url, { method, body: fd });
    if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur enregistrement texte global', 'error');
        return;
    }
    closeModal('modal-sa-global-watch');
    showToast(existingId ? 'Texte global mis à jour pour tous les tenants.' : 'Nouveau texte officiel publié dans le socle global.', 'success');
    await renderSuperAdminWatch();
}

async function deleteGlobalWatchSA(itemId, legalRef) {
    const ok = await showConfirmModal(
        'Supprimer un texte officiel global',
        `Voulez-vous vraiment supprimer « ${legalRef} » du socle global ? Il disparaîtra immédiatement pour tous les tenants mutualisés.`
    );
    if (!ok) return;
    const res = await fetch(`/api/v1/super-admin/regulatory-watch/${encodeURIComponent(itemId)}`, { method: 'DELETE' });
    if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        showToast(err.error || 'Erreur suppression texte global', 'error');
        return;
    }
    showToast('Texte officiel supprimé du socle global.', 'success');
    await renderSuperAdminWatch();
}

async function broadcastWatchToSilosSA() {
    const token = await showPromptModal(
        '📡 Diffusion vers les Silos Dédiés',
        'Saisissez le jeton SILO_CONTROL_TOKEN (laissez vide si configuré dans les variables serveur) :',
        '',
        { placeholder: 'SILO_CONTROL_TOKEN (optionnel)' }
    );
    if (token === null) return;
    showToast('Diffusion du socle juridique vers les Silos dédiés en cours...', 'info');
    const res = await fetch('/api/v1/super-admin/regulatory-watch/broadcast-silos', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ default_token: token.trim() })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur diffusion Silos', 'error');
        return;
    }
    const rows = (data.results || []).map(r => `<li><strong>${escapeSA(r.unit_name)}</strong> (${escapeSA(r.silo_url)}) : ${r.status === 'synced' ? `✅ +${r.inserted} / ↻${r.updated} / =${r.unchanged}` : `❌ ${escapeSA(r.error)}`}</li>`).join('');
    showNotifyModal(
        '📡 Rapport de Diffusion vers les Silos',
        `<p>Silos traités : <strong>${data.total_silos || 0}</strong> (Synchronisés : <strong>${data.synced_count || 0}</strong>, Échecs : <strong>${data.failed_count || 0}</strong>)</p>${rows ? `<ul style="padding-left:18px;font-size:12px;">${rows}</ul>` : '<p style="color:var(--text-dim);">Aucun Silo dédié actif configuré.</p>'}`,
        '📡',
        'Fermer'
    );
}

function exportWatchPkgSA() {
    window.open('/api/v1/super-admin/regulatory-watch/export-pkg', '_blank');
}

function openGlobalWatchPDFByIndex(idx) {
    const it = (superAdminCache.watch || [])[idx];
    if (!it) return;
    const url = `/api/v1/super-admin/regulatory-watch/${encodeURIComponent(it.id)}/pdf`;
    if (typeof window.openRegulatoryWatchPDFModal === 'function') {
        window.openRegulatoryWatchPDFModal(url, it.title_fr, it.legal_reference);
    } else {
        window.open(url, '_blank');
    }
}

// ============================================================================
// Jalon 2.15 : Gestion des Pass Démo Multi-Prospects (Super-Admin)
// ============================================================================

async function renderSuperAdminDemoPasses() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const toolbar = document.getElementById('main-toolbar');
    const preview = document.getElementById('preview-body');
    if (!tbody || !thead) return;

    if (toolbar) {
        toolbar.innerHTML = `
            <button class="btn-pill btn-primary" onclick="openCreateDemoPassModal()">🎟️ + Nouveau Pass Démo</button>
            <button class="btn-pill" onclick="renderSuperAdminDemoPasses()">🔄 Actualiser</button>
        `;
    }

    if (preview) {
        preview.innerHTML = `
            <div style="padding:12px;display:flex;flex-direction:column;gap:10px;">
                <h3 style="margin:0;font-size:14px;">🎟️ Pass Démo Multi-Prospects (Jalon 2.15)</h3>
                <p style="font-size:12px;color:var(--text-dim);margin:0;">Délivrez des codes d'accès temporaires nominatifs avec filigrane anti-suppression, blocage serveur des exports massifs et coupure instantanée à expiration ou révocation.</p>
                <div style="display:flex;gap:8px;flex-wrap:wrap;">
                    <button class="btn-pill btn-primary" onclick="openCreateDemoPassModal()">🎟️ + Nouveau Pass Démo</button>
                    <button class="btn-pill" onclick="renderSuperAdminDemoPasses()">🔄 Actualiser</button>
                </div>
            </div>
        `;
    }

    thead.innerHTML = `<tr>
        <th>Laboratoire Prospect</th>
        <th>Code (Indice)</th>
        <th>Statut</th>
        <th>Expiration</th>
        <th>Visites / Exports bloqués</th>
        <th>Dernière IP</th>
        <th style="text-align:right;">Actions</th>
    </tr>`;

    tbody.innerHTML = `<tr><td colspan="7" style="text-align:center;padding:18px;color:var(--text-dim);">Chargement des Pass Démo…</td></tr>`;

    try {
        const res = await fetch('/api/v1/super-admin/demo-passes');
        const data = await res.json();
        if (!res.ok) {
            tbody.innerHTML = `<tr><td colspan="7" style="text-align:center;padding:18px;color:#dc2626;">${escapeSA(data.error || 'Erreur de chargement')}</td></tr>`;
            return;
        }
        const passes = data.demo_passes || [];
        superAdminCache.demoPasses = passes;

        if (passes.length === 0) {
            tbody.innerHTML = `<tr><td colspan="7" style="text-align:center;padding:24px;color:var(--text-dim);">Aucun Pass Démo prospect actif. Cliquez sur <strong>🎟️ + Nouveau Pass Démo</strong> pour générer un accès temporaire filigrané.</td></tr>`;
            if (window.SanadUI && typeof window.SanadUI.syncTableLabels === 'function') window.SanadUI.syncTableLabels();
            return;
        }

        const badgeMap = {
            active: { label: 'Actif', bg: '#dcfce7', fg: '#166534' },
            expired: { label: 'Expiré', bg: '#fef3c7', fg: '#92400e' },
            revoked: { label: 'Révoqué', bg: '#fee2e2', fg: '#991b1b' }
        };

        tbody.innerHTML = passes.map(p => {
            const st = badgeMap[p.status] || { label: p.status, bg: '#e2e8f0', fg: '#334155' };
            const expStr = p.expires_at ? new Date(p.expires_at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' }) : '-';
            const lastStr = p.last_seen_at ? new Date(p.last_seen_at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' }) : 'Jamais';
            return `<tr>
                <td>
                    <strong>${escapeSA(p.prospect_name)}</strong>
                    ${p.contact_email ? `<div style="font-size:11px;color:var(--text-dim);">${escapeSA(p.contact_email)}</div>` : ''}
                    ${p.notes ? `<div style="font-size:10.5px;color:var(--text-dim);font-style:italic;">${escapeSA(p.notes)}</div>` : ''}
                </td>
                <td><code>${escapeSA(p.passcode_hint)}</code></td>
                <td><span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:10.5px;font-weight:700;background:${st.bg};color:${st.fg};">${escapeSA(st.label)}</span></td>
                <td>${escapeSA(expStr)}</td>
                <td><strong>${p.visit_count || 0}</strong> visite(s) · <span style="color:${(p.blocked_export_attempts || 0) > 0 ? '#dc2626' : 'var(--text-dim)'};font-weight:700;">${p.blocked_export_attempts || 0}</span> export(s) bloqué(s)</td>
                <td>${escapeSA(p.last_ip || '-')}<div style="font-size:10px;color:var(--text-dim);">${escapeSA(lastStr)}</div></td>
                <td style="text-align:right;white-space:nowrap;">
                    <button class="btn-pill" onclick="extendDemoPassSA('${p.id}', 7)" title="Prolonger de +7 jours">⏱️ +7j</button>
                    ${p.status === 'active' ? `<button class="btn-pill" onclick="revokeDemoPassSA('${p.id}', this.dataset.name)" data-name="${escapeSA(p.prospect_name)}" title="Révoquer immédiatement">🚫 Révoquer</button>` : ''}
                    <button class="btn-pill" style="color:#dc2626;border-color:#fca5a5;" onclick="deleteDemoPassSA('${p.id}', this.dataset.name)" data-name="${escapeSA(p.prospect_name)}" title="Supprimer définitivement le pass">🗑️ Supprimer</button>
                </td>
            </tr>`;
        }).join('');

        if (window.SanadUI && typeof window.SanadUI.syncTableLabels === 'function') {
            window.SanadUI.syncTableLabels();
        }
    } catch (e) {
        tbody.innerHTML = `<tr><td colspan="7" style="text-align:center;padding:18px;color:#dc2626;">Erreur réseau : ${escapeSA(e.message)}</td></tr>`;
    }
}

function openCreateDemoPassModal() {
    const existing = document.getElementById('modal-create-demo-pass');
    if (existing) existing.remove();

    const wrap = document.createElement('div');
    wrap.id = 'modal-create-demo-pass';
    wrap.className = 'modal-overlay';
    wrap.innerHTML = `
        <div class="modal" style="max-width:560px;width:95%;">
            <div class="modal-header">
                <span style="font-weight:700;">🎟️ Créer un Pass Démo Prospect Sécurisé</span>
                <button type="button" class="close-btn" onclick="closeModal('modal-create-demo-pass')">✕</button>
            </div>
            <div class="modal-body" style="padding:16px;display:flex;flex-direction:column;gap:12px;">
                <div class="mf-grid-2">
                    <div>
                        <label style="display:block;font-size:12px;font-weight:700;margin-bottom:4px;">Nom du Laboratoire Prospect *</label>
                        <input id="dp-prospect-name" type="text" placeholder="Ex. Laboratoire Biopharm — Alger" style="width:100%;padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                    </div>
                    <div>
                        <label style="display:block;font-size:12px;font-weight:700;margin-bottom:4px;">E-mail du Contact</label>
                        <input id="dp-contact-email" type="email" placeholder="contact@laboratoire.dz" style="width:100%;padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                    </div>
                </div>
                <div class="mf-grid-2">
                    <div>
                        <label style="display:block;font-size:12px;font-weight:700;margin-bottom:4px;">Durée de validité (jours)</label>
                        <select id="dp-duration-days" style="width:100%;padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                            <option value="3">3 jours</option>
                            <option value="7" selected>7 jours (Recommandé)</option>
                            <option value="14">14 jours</option>
                            <option value="30">30 jours</option>
                        </select>
                    </div>
                    <div>
                        <label style="display:block;font-size:12px;font-weight:700;margin-bottom:4px;">Code personnalisé (optionnel)</label>
                        <input id="dp-custom-code" type="text" placeholder="Auto-généré si vide" style="width:100%;padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                    </div>
                </div>
                <div>
                    <label style="display:flex;align-items:center;gap:8px;font-size:12px;cursor:pointer;">
                        <input id="dp-allow-writes" type="checkbox">
                        <span>Autoriser les suppressions/modifications de test (décoché par défaut pour préserver le jeu vitrine)</span>
                    </label>
                </div>
                <div>
                    <label style="display:block;font-size:12px;font-weight:700;margin-bottom:4px;">Notes commerciales internes</label>
                    <input id="dp-notes" type="text" placeholder="Ex. Démo prévue suite au salon SIPHAL" style="width:100%;padding:8px;border:1px solid var(--border-color);border-radius:6px;">
                </div>
            </div>
            <div class="modal-footer" style="padding:12px 16px;border-top:1px solid var(--border-color);display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap;">
                <button type="button" class="btn-pill" onclick="closeModal('modal-create-demo-pass')">Annuler</button>
                <button type="button" class="btn-pill btn-primary" onclick="submitCreateDemoPass()">🎟️ Générer le Pass Démo</button>
            </div>
        </div>
    `;
    document.body.appendChild(wrap);
    if (typeof openModal === 'function') openModal('modal-create-demo-pass');
    else wrap.style.display = 'flex';
}

async function submitCreateDemoPass() {
    const prospectName = (document.getElementById('dp-prospect-name')?.value || '').trim();
    const contactEmail = (document.getElementById('dp-contact-email')?.value || '').trim();
    const durationDays = parseInt(document.getElementById('dp-duration-days')?.value || '7', 10);
    const passcode = (document.getElementById('dp-custom-code')?.value || '').trim();
    const allowWrites = !!document.getElementById('dp-allow-writes')?.checked;
    const notes = (document.getElementById('dp-notes')?.value || '').trim();

    if (!prospectName) {
        showToast('Veuillez saisir le nom du laboratoire prospect.', 'warning');
        return;
    }

    try {
        const res = await fetch('/api/v1/super-admin/demo-passes', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                prospect_name: prospectName,
                contact_email: contactEmail,
                duration_days: durationDays,
                passcode: passcode,
                allow_writes: allowWrites,
                notes: notes
            })
        });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur création du Pass Démo', 'error');
            return;
        }
        closeModal('modal-create-demo-pass');
        await renderSuperAdminDemoPasses();

        const demoUrl = window.location.origin + '/demo?code=' + encodeURIComponent(data.plain_passcode);
        const exp = new Date(data.demo_pass.expires_at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' });
        const copyText = `Accès Démonstration SANAD PHARMA (${prospectName})\nURL : ${demoUrl}\nCode d'accès Sas : ${data.plain_passcode}\nValable jusqu'au : ${exp}`;
        window.__lastDemoCopyText = copyText;

        showNotifyModal(
            '🎟️ Pass Démo Généré — À transmettre au prospect',
            `<p style="margin:0 0 8px;">Ce code en clair n'est affiché qu'<strong>une seule fois</strong> (il est stocké haché en base) :</p>
             <div style="background:var(--bg-sub);border:1px solid var(--border-color);border-radius:8px;padding:12px;font-family:Consolas,monospace;font-size:13px;margin-bottom:10px;">
                <div><strong>Prospect :</strong> ${escapeSA(prospectName)}</div>
                <div><strong>URL :</strong> ${escapeSA(demoUrl)}</div>
                <div><strong>Code Sas :</strong> <span style="font-size:16px;font-weight:800;color:#0284c7;">${escapeSA(data.plain_passcode)}</span></div>
                <div><strong>Expiration :</strong> ${escapeSA(exp)}</div>
             </div>
             <button type="button" class="btn-pill btn-primary" onclick="copyDemoPassAccessSA()">📋 Copier les accès Démo</button>`,
            '🎟️',
            'Fermer'
        );
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

function copyDemoPassAccessSA() {
    if (!window.__lastDemoCopyText) return;
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(window.__lastDemoCopyText).then(() => {
            showToast('Accès Démo copiés dans le presse-papiers.', 'success');
        });
    }
}

async function extendDemoPassSA(id, days) {
    try {
        const res = await fetch(`/api/v1/super-admin/demo-passes/${encodeURIComponent(id)}/extend`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ add_days: days || 7 })
        });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur prolongation', 'error');
            return;
        }
        showToast(data.message || 'Pass Démo prolongé.', 'success');
        await renderSuperAdminDemoPasses();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

async function revokeDemoPassSA(id, name) {
    const ok = await showConfirmModal(
        'Révoquer immédiatement ce Pass Démo ?',
        `L'accès de <strong>${escapeSA(name)}</strong> sera coupé immédiatement, même sur les sessions déjà ouvertes.`,
        { confirmText: '🚫 Révoquer maintenant', danger: true }
    );
    if (!ok) return;
    try {
        const res = await fetch(`/api/v1/super-admin/demo-passes/${encodeURIComponent(id)}/revoke`, { method: 'POST' });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur révocation', 'error');
            return;
        }
        showToast('Accès démo révoqué immédiatement.', 'success');
        await renderSuperAdminDemoPasses();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

async function deleteDemoPassSA(id, name) {
    const ok = await showConfirmModal(
        'Supprimer définitivement ce Pass Démo ?',
        `Le Pass Démo de <strong>${escapeSA(name)}</strong>, son code d'accès et son historique de visites démo seront définitivement supprimés.`,
        { confirmText: '🗑️ Supprimer définitivement', danger: true }
    );
    if (!ok) return;
    try {
        const res = await fetch(`/api/v1/super-admin/demo-passes/${encodeURIComponent(id)}`, { method: 'DELETE' });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur suppression', 'error');
            return;
        }
        showToast('Pass Démo supprimé définitivement.', 'success');
        await renderSuperAdminDemoPasses();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

// ============================================================================
// Jalon 3.10 : Configuration Super-Admin Sanad Assistant (Clé API AES-256-GCM)
// ============================================================================

async function renderSuperAdminAssistantConfig() {
    const tbody = document.getElementById('doc-tbody');
    const thead = document.getElementById('table-head');
    const preview = document.getElementById('preview-body');
    const toolbar = document.getElementById('dynamic-toolbar');
    const title = document.getElementById('view-title');

    if (title) title.textContent = '🤖 Sanad Assistant — Configuration IA & Clé API (Jalon 3.10)';
    if (toolbar) {
        toolbar.innerHTML = `
            <button class="btn-pill btn-primary" onclick="saveAssistantSettingsSA()">💾 Enregistrer</button>
            <button class="btn-pill" onclick="testAssistantConnectionSA()">🧪 Tester la connexion</button>
            <button class="btn-pill" onclick="reindexAssistantKBSA()">🔄 Réindexer les 43+ PDF</button>
            <button class="btn-pill" onclick="if(typeof openSanadAssistantModal==='function') openSanadAssistantModal()">🤖 Ouvrir le Chatbot</button>
        `;
    }

    thead.innerHTML = `<tr>
        <th>Paramètre</th>
        <th>Valeur / Configuration</th>
    </tr>`;
    tbody.innerHTML = `<tr><td colspan="2" style="text-align:center;padding:18px;color:var(--text-dim);">Chargement de la configuration Sanad Assistant…</td></tr>`;

    try {
        const res = await fetch('/api/v1/super-admin/assistant/settings');
        const data = await res.json();
        if (!res.ok) {
            tbody.innerHTML = `<tr><td colspan="2" style="color:#dc2626;padding:16px;">${escapeSA(data.error || 'Erreur chargement')}</td></tr>`;
            return;
        }
        const cfg = data.settings || {};
        const st = data.stats || {};

        if (preview) {
            const modeLabel = (cfg.provider && cfg.provider !== 'local' && (cfg.has_api_key || cfg.provider === 'ollama'))
                ? `✨ IA ${cfg.provider.toUpperCase()} (${cfg.model_name || ''})`
                : '⚡ Mode Local Hors-Ligne (100 % autonome)';
            preview.innerHTML = `
                <div style="padding:12px;display:flex;flex-direction:column;gap:12px;">
                    <h3 style="margin:0;font-size:14px;">🤖 État de Sanad Assistant</h3>
                    <div class="mf-kpi-grid">
                        <div style="padding:10px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);">
                            <div style="font-size:11px;color:var(--text-dim);">Mode actif</div>
                            <div style="font-size:13px;font-weight:800;margin-top:4px;">${escapeSA(modeLabel)}</div>
                        </div>
                        <div style="padding:10px;border:1px solid var(--border-color);border-radius:8px;background:var(--bg-surface);">
                            <div style="font-size:11px;color:var(--text-dim);">Base indexée</div>
                            <div style="font-size:13px;font-weight:800;margin-top:4px;">${st.regulatory_docs || 0} textes ANPP · ${st.guide_docs || 0} guides · ${st.indexed_chunks || 0} extraits</div>
                        </div>
                    </div>
                    <div id="ast-sa-test-result" style="font-size:12px;"></div>
                    <div style="font-size:11.5px;color:var(--text-dim);line-height:1.5;border-top:1px solid var(--border-color);padding-top:10px;">
                        <strong>Sécurité &amp; GxP :</strong><br>
                        • La clé API est chiffrée en base de données (<strong>AES-256-GCM</strong>) et n'est jamais renvoyée au navigateur.<br>
                        • Tous les appels IA partent uniquement du backend Go.<br>
                        • Seuls les extraits publics des textes ANPP/JORADP et du guide SANAD sont transmis (zéro donnée dossier CTD ou patient).<br>
                        • Si aucune clé n'est configurée ou en cas de panne API, l'assistant bascule automatiquement sur le <strong>Mode Local</strong>.
                    </div>
                </div>
            `;
        }

        const keyBadge = cfg.has_api_key
            ? `<span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:11px;font-weight:700;background:#dcfce7;color:#166534;">🔑 Clé enregistrée : ${escapeSA(cfg.api_key_hint || '••••')} (${cfg.api_key_source === 'env' ? 'Variable .env' : 'Base chiffrée AES-256'})</span>`
            : `<span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:11px;font-weight:700;background:#f1f5f9;color:#475569;">Aucune clé API enregistrée</span>`;

        tbody.innerHTML = `
            <tr>
                <td style="font-weight:700;width:260px;">Activation globale</td>
                <td>
                    <label style="display:inline-flex;align-items:center;gap:8px;cursor:pointer;font-size:13px;">
                        <input type="checkbox" id="ast-sa-enabled" ${cfg.enabled !== false ? 'checked' : ''}>
                        <span>Activer le bouton <strong>🤖 Sanad Assistant</strong> pour tous les utilisateurs</span>
                    </label>
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">Fournisseur IA (LLM)</td>
                <td>
                    <select id="ast-sa-provider" onchange="onAssistantProviderChangeSA()" style="width:100%;max-width:380px;padding:8px;border:1px solid var(--border-color);border-radius:6px;background:var(--bg-surface);color:var(--text-main);">
                        <option value="local" ${cfg.provider === 'local' ? 'selected' : ''}>⚡ Local seul (100 % hors-ligne, aucune clé API)</option>
                        <option value="gemini" ${cfg.provider === 'gemini' ? 'selected' : ''}>✨ Google Gemini (Recommandé — gemini-2.5-flash)</option>
                        <option value="openai" ${cfg.provider === 'openai' ? 'selected' : ''}>🧠 OpenAI (gpt-4o-mini / gpt-4.1-mini)</option>
                        <option value="ollama" ${cfg.provider === 'ollama' ? 'selected' : ''}>🏠 Ollama Local / On-Premise (serveur interne)</option>
                    </select>
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">Modèle</td>
                <td>
                    <input type="text" id="ast-sa-model" value="${escapeSA(cfg.model_name || 'gemini-2.5-flash')}" placeholder="Ex: gemini-2.5-flash" style="width:100%;max-width:380px;padding:8px;border:1px solid var(--border-color);border-radius:6px;background:var(--bg-surface);color:var(--text-main);">
                    <div style="font-size:11px;color:var(--text-dim);margin-top:4px;">Exemples : <code>gemini-2.5-flash</code>, <code>gemini-2.5-pro</code>, <code>gpt-4o-mini</code>, <code>llama3.1</code></div>
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">Clé API (Gemini / OpenAI)</td>
                <td>
                    <div style="margin-bottom:6px;">${keyBadge}</div>
                    <input type="password" id="ast-sa-apikey" value="" autocomplete="new-password" placeholder="Collez une nouvelle clé API (laisser vide pour conserver l'actuelle)" style="width:100%;max-width:440px;padding:8px;border:1px solid var(--border-color);border-radius:6px;background:var(--bg-surface);color:var(--text-main);">
                    ${cfg.has_api_key && cfg.api_key_source === 'database' ? `<div style="margin-top:6px;"><label style="display:inline-flex;align-items:center;gap:6px;font-size:11.5px;color:#dc2626;cursor:pointer;"><input type="checkbox" id="ast-sa-clear-key"> Effacer la clé API enregistrée lors de la sauvegarde</label></div>` : ''}
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">URL de base (optionnel / Ollama)</td>
                <td>
                    <input type="text" id="ast-sa-baseurl" value="${escapeSA(cfg.api_base_url || '')}" placeholder="Laisser vide par défaut (ou http://127.0.0.1:11434 pour Ollama)" style="width:100%;max-width:440px;padding:8px;border:1px solid var(--border-color);border-radius:6px;background:var(--bg-surface);color:var(--text-main);">
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">Extraits de contexte &amp; Température</td>
                <td>
                    <div class="mf-grid-2" style="max-width:440px;">
                        <div>
                            <label style="font-size:11px;display:block;margin-bottom:2px;">Max extraits (2–12)</label>
                            <input type="number" id="ast-sa-maxchunks" min="2" max="12" value="${cfg.max_context_chunks || 6}" style="width:100%;padding:7px;border:1px solid var(--border-color);border-radius:6px;">
                        </div>
                        <div>
                            <label style="font-size:11px;display:block;margin-bottom:2px;">Température (0.0–1.0)</label>
                            <input type="number" id="ast-sa-temp" min="0" max="1" step="0.05" value="${cfg.temperature !== undefined ? cfg.temperature : 0.15}" style="width:100%;padding:7px;border:1px solid var(--border-color);border-radius:6px;">
                        </div>
                    </div>
                </td>
            </tr>
            <tr>
                <td style="font-weight:700;">Actions rapides</td>
                <td>
                    <div style="display:flex;flex-wrap:wrap;gap:8px;">
                        <button type="button" class="btn-pill btn-primary" onclick="saveAssistantSettingsSA()">💾 Enregistrer la configuration</button>
                        <button type="button" class="btn-pill" onclick="testAssistantConnectionSA()">🧪 Tester la connexion IA</button>
                        <button type="button" class="btn-pill" onclick="reindexAssistantKBSA()">🔄 Réindexer la base documentaire</button>
                    </div>
                </td>
            </tr>
        `;
        if (window.SanadUI && typeof window.SanadUI.syncTableLabels === 'function') window.SanadUI.syncTableLabels();
    } catch (e) {
        tbody.innerHTML = `<tr><td colspan="2" style="color:#dc2626;padding:16px;">Erreur réseau : ${escapeSA(e.message)}</td></tr>`;
    }
}

function onAssistantProviderChangeSA() {
    const prov = document.getElementById('ast-sa-provider')?.value || 'local';
    const modelInput = document.getElementById('ast-sa-model');
    if (!modelInput) return;
    if (prov === 'gemini') modelInput.value = 'gemini-2.5-flash';
    else if (prov === 'openai') modelInput.value = 'gpt-4o-mini';
    else if (prov === 'ollama') modelInput.value = 'llama3.1';
}

function collectAssistantFormSA() {
    return {
        provider: document.getElementById('ast-sa-provider')?.value || 'local',
        model_name: (document.getElementById('ast-sa-model')?.value || '').trim(),
        api_base_url: (document.getElementById('ast-sa-baseurl')?.value || '').trim(),
        api_key: (document.getElementById('ast-sa-apikey')?.value || '').trim(),
        clear_api_key: Boolean(document.getElementById('ast-sa-clear-key')?.checked),
        enabled: Boolean(document.getElementById('ast-sa-enabled')?.checked),
        max_context_chunks: parseInt(document.getElementById('ast-sa-maxchunks')?.value || '6', 10) || 6,
        temperature: parseFloat(document.getElementById('ast-sa-temp')?.value || '0.15')
    };
}

async function saveAssistantSettingsSA() {
    try {
        const payload = collectAssistantFormSA();
        const res = await fetch('/api/v1/super-admin/assistant/settings', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur enregistrement', 'error');
            return;
        }
        showToast('Configuration Sanad Assistant enregistrée (clé chiffrée AES-256-GCM).', 'success');
        await renderSuperAdminAssistantConfig();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

async function testAssistantConnectionSA() {
    const out = document.getElementById('ast-sa-test-result');
    if (out) out.innerHTML = `<div style="padding:8px 10px;border-radius:6px;background:#eff6ff;color:#1e40af;">⏳ Test de connexion en cours…</div>`;
    try {
        const payload = collectAssistantFormSA();
        const res = await fetch('/api/v1/super-admin/assistant/test', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        });
        const data = await res.json();
        if (!res.ok || !data.ok) {
            const msg = data.error || 'Échec du test de connexion';
            if (out) out.innerHTML = `<div style="padding:8px 10px;border-radius:6px;background:#fee2e2;color:#991b1b;">❌ ${escapeSA(msg)}</div>`;
            showToast(msg, 'error');
            return;
        }
        const okMsg = `✅ Connexion réussie (${data.latency_ms} ms) — Réponse : « ${data.reply} »`;
        if (out) out.innerHTML = `<div style="padding:8px 10px;border-radius:6px;background:#dcfce7;color:#166534;font-weight:600;">${escapeSA(okMsg)}</div>`;
        showToast(okMsg, 'success');
    } catch (e) {
        if (out) out.innerHTML = `<div style="padding:8px 10px;border-radius:6px;background:#fee2e2;color:#991b1b;">❌ Erreur réseau : ${escapeSA(e.message)}</div>`;
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

async function reindexAssistantKBSA() {
    showToast('Réindexation des 43+ PDF officiels et guides en cours…', 'info');
    try {
        const res = await fetch('/api/v1/super-admin/assistant/reindex', { method: 'POST' });
        const data = await res.json();
        if (!res.ok) {
            showToast(data.error || 'Erreur réindexation', 'error');
            return;
        }
        const st = data.stats || {};
        showToast(`Indexation terminée : ${st.total_chunks || 0} extraits (${st.regulatory_pdfs || 0} textes ANPP, ${st.guide_entries || 0} guides).`, 'success');
        await renderSuperAdminAssistantConfig();
    } catch (e) {
        showToast('Erreur réseau : ' + e.message, 'error');
    }
}

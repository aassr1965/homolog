// ============================================================================
// Jalon 3.8 : Option Commerciale « Sanad WMS/ERP Pharmaceutique GxP »
// Architecture 3 volets (Pharma Explorer) — Mobile-First & Zéro Boîte Native
// ============================================================================

let currentStockSection = 'overview';
let stockCache = { overview: null, warehouses: [], locations: [], items: [], lots: [], boms: [], orders: [], wilayas: [] };

function escapeStockHTML(str) {
    if (str === null || str === undefined) return '';
    return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

function stockStatusBadge(status) {
    const map = {
        QUARANTAINE: { label: 'QUARANTAINE', bg: '#fef3c7', fg: '#92400e' },
        QUARANTAINE_RETOUR: { label: 'QUAR. RETOUR', bg: '#ffedd5', fg: '#9a3412' },
        LIBERE: { label: 'LIBÉRÉ', bg: '#dcfce7', fg: '#166534' },
        BLOQUE_EXCURSION: { label: 'BLOQUÉ EXCURSION', bg: '#fee2e2', fg: '#991b1b' },
        BLOQUE_RAPPEL: { label: 'BLOQUÉ RAPPEL 24H', bg: '#7f1d1d', fg: '#ffffff' },
        REJETE: { label: 'REJETÉ', bg: '#e2e8f0', fg: '#334155' },
        EXPIRE: { label: 'EXPIRÉ', bg: '#fecaca', fg: '#7f1d1d' },
        PLANIFIE: { label: 'PLANIFIÉ', bg: '#e0f2fe', fg: '#075985' },
        VIDE_LIGNE_OK: { label: 'VIDE DE LIGNE OK', bg: '#fef9c3', fg: '#854d0e' },
        EN_PESEE: { label: 'EN PESÉE', bg: '#ede9fe', fg: '#5b21b6' },
        CLOTURE: { label: 'CLÔTURÉ', bg: '#dcfce7', fg: '#166534' }
    };
    const cfg = map[status] || { label: status || '-', bg: '#e2e8f0', fg: '#334155' };
    return `<span style="display:inline-block;padding:2px 8px;border-radius:10px;font-size:10px;font-weight:800;background:${cfg.bg};color:${cfg.fg};white-space:nowrap;">${escapeStockHTML(cfg.label)}</span>`;
}

async function initStockDashboard() {
    currentStockSection = 'overview';
    renderStockTree();
    await loadStockSection('overview');
}

function renderStockTree() {
    const titleEl = document.getElementById('tree-section-title');
    if (titleEl) titleEl.innerHTML = '<span>🏭</span> <span>Sanad WMS / ERP GxP</span>';
    const root = document.getElementById('tree-root');
    if (!root) return;

    const items = [
        { id: 'overview', icon: '📊', label: 'Synthèse & KPIs BPF' },
        { id: 'lots', icon: '📦', label: 'Lots, Quarantaine & FEFO' },
        { id: 'items', icon: '🏷️', label: 'Catalogue Articles & CUMP' },
        { id: 'warehouses', icon: '🏢', label: 'Entrepôts & 6 Zones BPF' },
        { id: 'psychotropics', icon: '🔒', label: 'Psychotropes (Décret 19-379)' },
        { id: 'ebmr', icon: '⚙️', label: 'Atelier Fabrication (eBMR)' },
        { id: 'recall_miph', icon: '🚨', label: 'Mock Recall <24h & MIPH' },
        { id: 'reports', icon: '🖨️', label: 'États FR/AR & Export CSV' }
    ];

    root.innerHTML = items.map(it => `
        <div class="tree-node ${it.id === currentStockSection ? 'selected' : ''}" onclick="loadStockSection('${it.id}')" style="display:flex;align-items:center;gap:6px;">
            <span class="chevron">${it.icon}</span>
            <span>${escapeStockHTML(it.label)}</span>
        </div>
    `).join('');
}

function getStockMainContainer() {
    const container = document.getElementById('table-container');
    if (container) return container;
    return document.getElementById('pane-center');
}

async function loadStockSection(section) {
    currentStockSection = section || 'overview';
    renderStockTree();
    const host = getStockMainContainer();
    if (!host) return;
    host.innerHTML = '<div style="padding:24px;text-align:center;color:var(--text-muted);">Chargement du module Sanad WMS/ERP…</div>';

    try {
        switch (currentStockSection) {
            case 'lots':
                await renderStockLotsView(host);
                break;
            case 'items':
                await renderStockItemsView(host);
                break;
            case 'warehouses':
                await renderStockWarehousesView(host);
                break;
            case 'psychotropics':
                await renderStockPsychotropicsView(host);
                break;
            case 'ebmr':
                await renderStockEBMRView(host);
                break;
            case 'recall_miph':
                await renderStockRecallMIPHView(host);
                break;
            case 'reports':
                renderStockReportsView(host);
                break;
            default:
                await renderStockOverviewView(host);
                break;
        }
    } catch (err) {
        host.innerHTML = `<div style="padding:20px;color:var(--accent-red);font-weight:700;">Erreur chargement Sanad WMS/ERP : ${escapeStockHTML(err.message || err)}</div>`;
    }
}

async function fetchStockJSON(url, opts) {
    const res = await fetch(url, opts || {});
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
}

async function renderStockOverviewView(host) {
    const ov = await fetchStockJSON('/api/v1/stock/overview');
    stockCache.overview = ov;
    const hasVal = ov.total_valuation_dzd !== undefined && ov.total_valuation_dzd !== null;
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:14px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <div>
                    <h2 style="margin:0;font-size:16px;">🏭 Sanad WMS/ERP Pharmaceutique GxP</h2>
                    <div style="font-size:11.5px;color:var(--text-muted);">Quarantaine BPF · FEFO · Décret 19-379 · Contrôle Qualité √n+1 · Atelier eBMR</div>
                </div>
                <div style="display:flex;flex-wrap:wrap;gap:6px;">
                    <button type="button" class="btn-pill btn-primary" onclick="openStockReceiptModal()">📥 Réception Quarantaine</button>
                    <button type="button" class="btn-pill" onclick="openStockAllocateModal()">📤 Allocation FEFO</button>
                    <button type="button" class="btn-pill" onclick="openStockGS1Modal()">📷 Scanner GS1</button>
                    ${(typeof hasRole === 'function' && hasRole('directeur_technique', 'admin_laboratoire')) ? '<button type="button" class="btn-pill" onclick="initStockDefaultZonesUI()">🏗️ Init. 6 Zones BPF</button>' : ''}
                </div>
            </div>
            <div class="mf-kpi-grid">
                <div class="kpi-card" style="padding:12px;border-radius:10px;border:1px solid var(--border-color);background:var(--bg-surface);">
                    <div style="font-size:11px;color:var(--text-muted);">Articles / Lots</div>
                    <div style="font-size:20px;font-weight:800;">${ov.items_count || 0} / ${ov.lots_count || 0}</div>
                </div>
                <div class="kpi-card" style="padding:12px;border-radius:10px;border:1px solid #fde68a;background:#fffbeb;">
                    <div style="font-size:11px;color:#92400e;">En Quarantaine</div>
                    <div style="font-size:20px;font-weight:800;color:#92400e;">${ov.quarantine_lots_count || 0}</div>
                </div>
                <div class="kpi-card" style="padding:12px;border-radius:10px;border:1px solid #bbf7d0;background:#f0fdf4;">
                    <div style="font-size:11px;color:#166534;">Lots Libérés</div>
                    <div style="font-size:20px;font-weight:800;color:#166534;">${ov.released_lots_count || 0}</div>
                </div>
                <div class="kpi-card" style="padding:12px;border-radius:10px;border:1px solid #fecaca;background:#fef2f2;">
                    <div style="font-size:11px;color:#991b1b;">Bloqués (Excursion / Rappel)</div>
                    <div style="font-size:20px;font-weight:800;color:#991b1b;">${ov.blocked_lots_count || 0}</div>
                </div>
                ${hasVal ? `
                <div class="kpi-card" style="padding:12px;border-radius:10px;border:1px solid var(--border-color);background:var(--bg-surface);">
                    <div style="font-size:11px;color:var(--text-muted);">Valorisation Stock (DZD HT)</div>
                    <div style="font-size:18px;font-weight:800;color:var(--accent-blue);">${Number(ov.total_valuation_dzd || 0).toLocaleString('fr-DZ', { minimumFractionDigits: 2 })} DZD</div>
                </div>` : ''}
            </div>
        </div>
    `;
}

async function initStockDefaultZonesUI() {
    const ok = await showConfirmModal(
        'Initialiser les 6 zones types BPF ?',
        'Crée de manière idempotente l\'entrepôt principal et les 6 zones réglementaires (15–25 °C, 2–8 °C, Quarantaine, Rejets, Échantillothèque CQ, Coffre Psychotropes).'
    );
    if (!ok) return;
    try {
        const res = await fetchStockJSON('/api/v1/stock/init-default-zones', { method: 'POST' });
        showToast(res.message || '6 zones types BPF initialisées', 'success');
        await loadStockSection(currentStockSection);
    } catch (e) {
        showToast(e.message, 'error');
    }
}

async function renderStockLotsView(host) {
    const data = await fetchStockJSON('/api/v1/stock/lots');
    const lots = data.lots || [];
    stockCache.lots = lots;
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">📦 Lots Pharmaceutiques (${lots.length})</h3>
                <div style="display:flex;flex-wrap:wrap;gap:6px;">
                    <button type="button" class="btn-pill btn-primary" onclick="openStockReceiptModal()">📥 Réception</button>
                    <button type="button" class="btn-pill" onclick="openStockAllocateModal()">📤 Allocation FEFO</button>
                    <button type="button" class="btn-pill" onclick="checkStockExpiryUI()">⏱️ Contrôler Péremptions</button>
                </div>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead>
                        <tr>
                            <th>Article</th>
                            <th>N° Lot</th>
                            <th>Statut BPF</th>
                            <th>Qté Dispo</th>
                            <th>Péremption</th>
                            <th>Actions</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${lots.length === 0 ? '<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">Aucun lot en stock.</td></tr>' : lots.map(l => `
                            <tr onclick="inspectStockLot('${escapeStockHTML(l.id)}')" style="cursor:pointer;">
                                <td><b>${escapeStockHTML(l.item_code || '')}</b><br><span style="font-size:11px;color:var(--text-muted);">${escapeStockHTML(l.item_name_fr || '')}</span></td>
                                <td><code>${escapeStockHTML(l.lot_number)}</code></td>
                                <td>${stockStatusBadge(l.status)}</td>
                                <td><b>${Number(l.quantity_on_hand || 0).toFixed(2)}</b> ${escapeStockHTML(l.unit_of_measure || '')}</td>
                                <td>${l.expiry_date ? escapeStockHTML(String(l.expiry_date).slice(0, 10)) : '—'}</td>
                                <td onclick="event.stopPropagation();" style="display:flex;flex-wrap:wrap;gap:4px;">
                                    <button type="button" class="btn-pill" style="font-size:10.5px;" data-lot-id="${escapeStockHTML(l.id)}" data-lot-number="${escapeStockHTML(l.lot_number)}" onclick="viewStockLotZPL(this.dataset.lotId, this.dataset.lotNumber)">🏷️ ZPL</button>
                                    <button type="button" class="btn-pill" style="font-size:10.5px;" onclick="runMockRecallForLot('${escapeStockHTML(l.id)}')">🚨 Mock Recall</button>
                                </td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function inspectStockLot(lotId) {
    const lot = (stockCache.lots || []).find(x => x.id === lotId);
    const preview = document.getElementById('pane-preview');
    if (!lot || !preview) return;
    let genHtml = '<div style="font-size:11px;color:var(--text-muted);">Chargement généalogie…</div>';
    try {
        const g = await fetchStockJSON(`/api/v1/stock/lots/${encodeURIComponent(lotId)}/genealogy`);
        const pList = (g.parents || []).map(p => `<li>⬆️ <b>${escapeStockHTML(p.lot_number)}</b> (${escapeStockHTML(p.item_code)}) : ${p.quantity_consumed} ${escapeStockHTML(p.unit_of_measure)}</li>`).join('');
        const cList = (g.children || []).map(c => `<li>⬇️ <b>${escapeStockHTML(c.lot_number)}</b> (${escapeStockHTML(c.item_code)}) : ${c.quantity_consumed} ${escapeStockHTML(c.unit_of_measure)}</li>`).join('');
        genHtml = (pList || cList) ? `<ul style="margin:6px 0;padding-left:16px;font-size:11.5px;">${pList}${cList}</ul>` : '<div style="font-size:11px;color:var(--text-muted);">Aucun lien de généalogie eBMR.</div>';
    } catch (_) {
        genHtml = '';
    }
    preview.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:10px;">
            <div style="font-weight:800;font-size:14px;">📦 Lot ${escapeStockHTML(lot.lot_number)}</div>
            <div>${stockStatusBadge(lot.status)}</div>
            <div style="font-size:12px;"><b>Article :</b> ${escapeStockHTML(lot.item_code || '')} — ${escapeStockHTML(lot.item_name_fr || '')}</div>
            <div style="font-size:12px;"><b>Stock disponible :</b> ${Number(lot.quantity_on_hand || 0).toFixed(4)} ${escapeStockHTML(lot.unit_of_measure || '')}</div>
            ${lot.unit_cost_dzd !== undefined ? `<div style="font-size:12px;"><b>Coût unitaire lot :</b> ${Number(lot.unit_cost_dzd || 0).toFixed(2)} DZD HT</div>` : ''}
            <div style="border-top:1px solid var(--border-color);padding-top:8px;">
                <div style="font-weight:700;font-size:12px;">🌳 Généalogie eBMR (Amont / Aval)</div>
                ${genHtml}
            </div>
            <div style="display:flex;flex-wrap:wrap;gap:6px;margin-top:6px;">
                <button type="button" class="btn-pill btn-primary" data-lot-id="${escapeStockHTML(lot.id)}" data-lot-number="${escapeStockHTML(lot.lot_number)}" onclick="viewStockLotZPL(this.dataset.lotId, this.dataset.lotNumber)">🏷️ Étiquette Zebra .zpl</button>
                <button type="button" class="btn-pill" onclick="runMockRecallForLot('${escapeStockHTML(lot.id)}')">🚨 Simulation Rappel</button>
            </div>
        </div>
    `;
}

async function renderStockItemsView(host) {
    const data = await fetchStockJSON('/api/v1/stock/items');
    const items = data.items || [];
    stockCache.items = items;
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">🏷️ Catalogue Articles (${items.length})</h3>
                <button type="button" class="btn-pill btn-primary" onclick="openStockItemModal()">➕ Nouvel Article</button>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead>
                        <tr><th>Code</th><th>Désignation</th><th>Catégorie</th><th>Unité</th><th>Psychotrope</th><th>CUMP (DZD HT)</th></tr>
                    </thead>
                    <tbody>
                        ${items.length === 0 ? '<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">Aucun article configuré.</td></tr>' : items.map(it => `
                            <tr>
                                <td><code>${escapeStockHTML(it.item_code)}</code></td>
                                <td><b>${escapeStockHTML(it.name_fr)}</b></td>
                                <td>${escapeStockHTML(it.category)}</td>
                                <td>${escapeStockHTML(it.unit_of_measure)}</td>
                                <td>${it.is_psychotropic ? '🔒 Décret 19-379' : 'Non'}</td>
                                <td>${it.cump_dzd !== undefined && it.cump_dzd !== null ? Number(it.cump_dzd).toFixed(2) + ' DZD' : '🔒 Masqué'}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function renderStockWarehousesView(host) {
    const [whData, locData] = await Promise.all([
        fetchStockJSON('/api/v1/stock/warehouses'),
        fetchStockJSON('/api/v1/stock/locations')
    ]);
    const locations = locData.locations || [];
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">🏢 Entrepôts (${(whData.warehouses || []).length}) & Zones BPF (${locations.length})</h3>
                <button type="button" class="btn-pill btn-primary" onclick="initStockDefaultZonesUI()">🏗️ Initialiser 6 Zones Types BPF</button>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead><tr><th>Code</th><th>Zone / Emplacement</th><th>Type BPF</th><th>Plage T°C</th></tr></thead>
                    <tbody>
                        ${locations.map(l => `
                            <tr>
                                <td><code>${escapeStockHTML(l.location_code)}</code></td>
                                <td><b>${escapeStockHTML(l.name_fr)}</b></td>
                                <td>${escapeStockHTML(l.zone_type)}</td>
                                <td>${l.min_temp_c != null ? `${l.min_temp_c} °C — ${l.max_temp_c} °C` : '—'}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function renderStockPsychotropicsView(host) {
    const data = await fetchStockJSON('/api/v1/stock/psychotropics/register');
    const entries = data.entries || data.register || [];
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">🔒 Registre Psychotropes — Décret 19-379 (${entries.length})</h3>
                <button type="button" class="btn-pill btn-primary" onclick="openStockReportModal('registre_psychotropes', 'Registre Officiel Psychotropes (EI-WMS-01)')">🖨️ Imprimer Registre FR/AR</button>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead><tr><th>Date</th><th>Article</th><th>Lot</th><th>Type</th><th>Statut Visa PDT</th><th>Delta</th></tr></thead>
                    <tbody>
                        ${entries.length === 0 ? '<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">Aucun mouvement psychotrope enregistré.</td></tr>' : entries.map(e => `
                            <tr>
                                <td>${escapeStockHTML(String(e.created_at || '').slice(0, 16))}</td>
                                <td>${escapeStockHTML(e.item_code || '')} — ${escapeStockHTML(e.item_name || '')}</td>
                                <td><code>${escapeStockHTML(e.lot_number || '')}</code></td>
                                <td>${escapeStockHTML(e.movement_type || '')}</td>
                                <td><b>${escapeStockHTML(e.status || '')}</b></td>
                                <td>${Number(e.qty_delta || 0).toFixed(4)}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function renderStockEBMRView(host) {
    const [bomData, poData] = await Promise.all([
        fetchStockJSON('/api/v1/stock/boms'),
        fetchStockJSON('/api/v1/stock/production-orders')
    ]);
    const orders = poData.production_orders || [];
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">⚙️ Atelier Fabrication eBMR — Ordres (${orders.length}) & BOM (${(bomData.boms || []).length})</h3>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead><tr><th>N° OF</th><th>Produit Fini</th><th>Lot Cible</th><th>Planifié</th><th>Rendement</th><th>Statut</th></tr></thead>
                    <tbody>
                        ${orders.length === 0 ? '<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">Aucun ordre de fabrication eBMR.</td></tr>' : orders.map(po => `
                            <tr>
                                <td><code>${escapeStockHTML(po.order_code)}</code></td>
                                <td><b>${escapeStockHTML(po.target_item_code || '')}</b> — ${escapeStockHTML(po.target_item_name || '')}</td>
                                <td><code>${escapeStockHTML(po.target_lot_number)}</code></td>
                                <td>${Number(po.planned_qty || 0).toFixed(2)}</td>
                                <td>${Number(po.yield_pct || 0).toFixed(2)} %</td>
                                <td>${stockStatusBadge(po.status)}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

async function renderStockRecallMIPHView(host) {
    const miph = await fetchStockJSON('/api/v1/stock/reports/miph-summary');
    const items = miph.items || [];
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:14px;">
            <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;">
                <h3 style="margin:0;">🚨 Simulation Rappel &lt; 24h &amp; Synthèse MIPH (${miph.year})</h3>
                <button type="button" class="btn-pill btn-primary" onclick="openStockReportModal('miph_previsionnel', 'Synthèse Prévisionnelle MIPH (EI-WMS-03)')">🖨️ État MIPH FR/AR</button>
            </div>
            <div class="table-scroll-x">
                <table class="data-table" style="width:100%;">
                    <thead><tr><th>Code</th><th>Article</th><th>Catégorie</th><th>Stock Dispo</th><th>Reçu (${miph.year})</th><th>Consommé (${miph.year})</th></tr></thead>
                    <tbody>
                        ${items.length === 0 ? '<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">Aucune donnée de consommation.</td></tr>' : items.map(it => `
                            <tr>
                                <td><code>${escapeStockHTML(it.item_code)}</code></td>
                                <td><b>${escapeStockHTML(it.name_fr)}</b></td>
                                <td>${escapeStockHTML(it.category)}</td>
                                <td><b>${Number(it.stock_on_hand || 0).toFixed(2)}</b> ${escapeStockHTML(it.unit_of_measure)}</td>
                                <td>${Number(it.received_year || 0).toFixed(2)}</td>
                                <td>${Number(it.consumed_year || 0).toFixed(2)}</td>
                            </tr>
                        `).join('')}
                    </tbody>
                </table>
            </div>
        </div>
    `;
}

function renderStockReportsView(host) {
    host.innerHTML = `
        <div style="padding:14px;display:flex;flex-direction:column;gap:12px;">
            <h3 style="margin:0;">🖨️ États Réglementaires Bilingues FR/AR & Export Comptable (Sans TAP)</h3>
            <div class="mf-grid-2">
                <button type="button" class="btn-pill" style="padding:12px;text-align:left;" onclick="openStockReportModal('bon_reception', 'ES-WMS-01 : Journal des Réceptions & Quarantaine')">📄 <b>ES-WMS-01</b> — Journal des Réceptions & Quarantaine (FR/AR)</button>
                <button type="button" class="btn-pill" style="padding:12px;text-align:left;" onclick="openStockReportModal('stock_valorise', 'ES-WMS-02 : État du Stock Valorisé CUMP')">💰 <b>ES-WMS-02</b> — Stock Valorisé CUMP par Statut (FR/AR, Sans TAP)</button>
                <button type="button" class="btn-pill" style="padding:12px;text-align:left;" onclick="openStockReportModal('registre_psychotropes', 'EI-WMS-01 : Registre Psychotropes Décret 19-379')">🔒 <b>EI-WMS-01</b> — Registre Officiel Psychotropes (Décret 19-379)</button>
                <button type="button" class="btn-pill" style="padding:12px;text-align:left;" onclick="openStockReportModal('miph_previsionnel', 'EI-WMS-03 : Synthèse Consommations MIPH')">🏛️ <b>EI-WMS-03</b> — Synthèse Consommations & Programme MIPH</button>
                <a class="btn-pill btn-primary" style="padding:12px;text-align:center;text-decoration:none;" href="/api/v1/stock/reports/valuation.csv" download>📊 Exporter CSV Stock Valorisé (PC Compta / Sage / Odoo — Sans TAP)</a>
            </div>
        </div>
    `;
}

function openStockReportModal(reportType, title) {
    const url = `/api/v1/stock/reports/html/${encodeURIComponent(reportType)}`;
    const iframe = document.getElementById('eqms-report-iframe');
    const titleEl = document.getElementById('eqms-report-title');
    if (iframe && titleEl) {
        titleEl.textContent = '🖨️ ' + (title || 'État WMS/ERP FR/AR');
        iframe.src = url;
        window._lastEQMSReportUrl = url;
        openModal('modal-eqms-report');
    } else {
        window.open(url, '_blank', 'noopener');
    }
}

async function viewStockLotZPL(lotId, lotNum) {
    try {
        const res = await fetch(`/api/v1/stock/lots/${encodeURIComponent(lotId)}/label.zpl`);
        const zpl = await res.text();
        if (!res.ok) throw new Error(zpl);
        showNotifyModal(
            `🏷️ Étiquette Zebra ZPL II — Lot ${escapeStockHTML(lotNum)}`,
            `<pre style="background:#0f172a;color:#e2e8f0;padding:12px;border-radius:8px;overflow:auto;max-height:50dvh;font-size:11px;">${escapeStockHTML(zpl)}</pre>
             <div style="margin-top:8px;"><a class="btn-pill btn-primary" href="/api/v1/stock/lots/${encodeURIComponent(lotId)}/label.zpl" download="etiquette_${encodeURIComponent(lotNum)}.zpl">⬇️ Télécharger .zpl</a></div>`,
            '🏷️',
            'Fermer'
        );
    } catch (e) {
        showToast(e.message || 'Erreur génération ZPL', 'error');
    }
}

async function runMockRecallForLot(lotId) {
    try {
        const res = await fetchStockJSON('/api/v1/stock/mock-recall', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ lot_id: lotId })
        });
        const rows = (res.genealogy_trace_tree || []).map(n => `
            <tr>
                <td><b>${escapeStockHTML(n.relation)}</b></td>
                <td><code>${escapeStockHTML(n.lot_number)}</code></td>
                <td>${escapeStockHTML(n.item_code)}</td>
                <td>${stockStatusBadge(n.status)}</td>
                <td>${Number(n.quantity_on_hand || 0).toFixed(2)}</td>
                <td>${Number(n.quantity_shipped || 0).toFixed(2)}</td>
                <td>${escapeStockHTML(n.wilayas_shipped || '—')}</td>
            </tr>
        `).join('');
        showNotifyModal(
            `🚨 Mock Recall Chronométré — Lot ${escapeStockHTML(res.root_lot_number)} (${res.elapsed_ms} ms ✅ < 24h)`,
            `<div style="font-size:12px;margin-bottom:8px;">Lots tracés : <b>${res.lots_traced}</b> · En stock : <b>${res.total_on_hand}</b> · Expédiés : <b>${res.total_shipped}</b> · Sceau SHA-256 : <code>${escapeStockHTML(String(res.sha256_seal || '').slice(0, 16))}…</code></div>
             <div class="table-scroll-x"><table class="data-table" style="width:100%;font-size:11px;"><thead><tr><th>Lien</th><th>Lot</th><th>Code</th><th>Statut</th><th>Stock</th><th>Expédié</th><th>Wilayas</th></tr></thead><tbody>${rows}</tbody></table></div>`,
            '🚨',
            'Fermer'
        );
    } catch (e) {
        showToast(e.message, 'error');
    }
}

async function checkStockExpiryUI() {
    try {
        const res = await fetchStockJSON('/api/v1/stock/check-expiry', { method: 'POST' });
        showToast(`Contrôle péremptions terminé (${res.expired_count || 0} expiré(s), ${res.retest_count || 0} retest)`, 'info');
        await loadStockSection('lots');
    } catch (e) {
        showToast(e.message, 'error');
    }
}

function openStockFormModal(title, bodyHtml) {
    const t = document.getElementById('stock-form-title');
    const b = document.getElementById('stock-form-body');
    if (t) t.textContent = title;
    if (b) b.innerHTML = bodyHtml;
    openModal('modal-stock-form');
}

function openStockItemModal() {
    openStockFormModal('➕ Nouvel Article Pharmaceutique', `
        <form onsubmit="submitStockItemForm(event)" style="display:flex;flex-direction:column;gap:10px;">
            <div class="mf-grid-2">
                <label>Code Article * <input id="stk-it-code" required class="form-input" placeholder="MP-PARA-01"></label>
                <label>Catégorie * <select id="stk-it-cat" class="form-input">
                    <option value="MP_API">MP Principe Actif (API)</option>
                    <option value="MP_EXCIPIENT">MP Excipient</option>
                    <option value="AC_PRIMAIRE">Article Conditionnement Primaire</option>
                    <option value="PF">Produit Fini (PF)</option>
                    <option value="DM">Dispositif Médical (DM)</option>
                </select></label>
            </div>
            <div class="mf-grid-2">
                <label>Désignation FR * <input id="stk-it-name" required class="form-input"></label>
                <label>Unité * <input id="stk-it-uom" value="kg" required class="form-input"></label>
            </div>
            <label style="display:flex;align-items:center;gap:8px;"><input id="stk-it-psy" type="checkbox"> Substance Psychotrope (Décret 19-379)</label>
            <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button type="button" class="btn-pill" onclick="closeModal('modal-stock-form')">Annuler</button>
                <button type="submit" class="btn-pill btn-primary">Enregistrer</button>
            </div>
        </form>
    `);
}

async function submitStockItemForm(e) {
    e.preventDefault();
    try {
        await fetchStockJSON('/api/v1/stock/items', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                item_code: document.getElementById('stk-it-code').value.trim(),
                name_fr: document.getElementById('stk-it-name').value.trim(),
                category: document.getElementById('stk-it-cat').value,
                unit_of_measure: document.getElementById('stk-it-uom').value.trim(),
                is_psychotropic: !!document.getElementById('stk-it-psy').checked
            })
        });
        closeModal('modal-stock-form');
        showToast('Article créé avec succès', 'success');
        await loadStockSection('items');
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function openStockReceiptModal() {
    if (!stockCache.items.length) {
        const d = await fetchStockJSON('/api/v1/stock/items').catch(() => ({ items: [] }));
        stockCache.items = d.items || [];
    }
    const opts = stockCache.items.map(it => `<option value="${escapeStockHTML(it.id)}">${escapeStockHTML(it.item_code)} — ${escapeStockHTML(it.name_fr)}</option>`).join('');
    openStockFormModal('📥 Réception en Quarantaine BPF', `
        <form onsubmit="submitStockReceiptForm(event)" style="display:flex;flex-direction:column;gap:10px;">
            <label>Article * <select id="stk-rec-item" required class="form-input">${opts}</select></label>
            <div class="mf-grid-2">
                <label>N° Lot * <input id="stk-rec-lot" required class="form-input" placeholder="LOT-2026-001"></label>
                <label>Quantité * <input id="stk-rec-qty" type="number" step="0.0001" required class="form-input"></label>
            </div>
            <div class="mf-grid-2">
                <label>Coût Unitaire (DZD HT) <input id="stk-rec-cost" type="number" step="0.01" value="0" class="form-input"></label>
                <label>Date Péremption <input id="stk-rec-exp" type="date" class="form-input"></label>
            </div>
            <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button type="button" class="btn-pill" onclick="closeModal('modal-stock-form')">Annuler</button>
                <button type="submit" class="btn-pill btn-primary">Valider Réception Quarantaine</button>
            </div>
        </form>
    `);
}

async function submitStockReceiptForm(e) {
    e.preventDefault();
    try {
        await fetchStockJSON('/api/v1/stock/receipts', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                item_id: document.getElementById('stk-rec-item').value,
                lot_number: document.getElementById('stk-rec-lot').value.trim(),
                quantity: parseFloat(document.getElementById('stk-rec-qty').value),
                unit_cost_dzd: parseFloat(document.getElementById('stk-rec-cost').value || '0'),
                expiry_date: document.getElementById('stk-rec-exp').value
            })
        });
        closeModal('modal-stock-form');
        showToast('Réception enregistrée en QUARANTAINE', 'success');
        await loadStockSection('lots');
    } catch (err) {
        showToast(err.message, 'error');
    }
}

async function openStockAllocateModal() {
    if (!stockCache.items.length) {
        const d = await fetchStockJSON('/api/v1/stock/items').catch(() => ({ items: [] }));
        stockCache.items = d.items || [];
    }
    const opts = stockCache.items.map(it => `<option value="${escapeStockHTML(it.id)}">${escapeStockHTML(it.item_code)} — ${escapeStockHTML(it.name_fr)}</option>`).join('');
    openStockFormModal('📤 Allocation FEFO (Expédition / Dispensation)', `
        <form onsubmit="submitStockAllocateForm(event)" style="display:flex;flex-direction:column;gap:10px;">
            <label>Article * <select id="stk-al-item" required class="form-input">${opts}</select></label>
            <div class="mf-grid-2">
                <label>Quantité * <input id="stk-al-qty" type="number" step="0.0001" required class="form-input"></label>
                <label>Code Wilaya (01–69) <input id="stk-al-wilaya" maxlength="2" placeholder="16" class="form-input"></label>
            </div>
            <label>Référence BL / Commande <input id="stk-al-ref" class="form-input"></label>
            <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:6px;">
                <button type="button" class="btn-pill" onclick="closeModal('modal-stock-form')">Annuler</button>
                <button type="submit" class="btn-pill btn-primary">Allouer FEFO</button>
            </div>
        </form>
    `);
}

async function submitStockAllocateForm(e) {
    e.preventDefault();
    try {
        const res = await fetchStockJSON('/api/v1/stock/allocate', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                item_id: document.getElementById('stk-al-item').value,
                quantity: parseFloat(document.getElementById('stk-al-qty').value),
                wilaya_code: document.getElementById('stk-al-wilaya').value.trim(),
                reference_doc: document.getElementById('stk-al-ref').value.trim()
            })
        });
        closeModal('modal-stock-form');
        showToast(`Allocation FEFO validée (${(res.allocations || []).length} lot(s))`, 'success');
        await loadStockSection('lots');
    } catch (err) {
        showToast(err.message, 'error');
    }
}

function openStockGS1Modal() {
    openStockFormModal('📷 Décodeur GS1 DataMatrix / GS1-128', `
        <div style="display:flex;flex-direction:column;gap:10px;">
            <label>Chaîne scannée GS1 <input id="stk-gs1-input" class="form-input" placeholder="(01)03613000000017(17)281231(10)LOT2026(21)SN001"></label>
            <div id="stk-gs1-result" style="font-size:12px;"></div>
            <div style="display:flex;justify-content:flex-end;gap:8px;">
                <button type="button" class="btn-pill" onclick="closeModal('modal-stock-form')">Fermer</button>
                <button type="button" class="btn-pill btn-primary" onclick="parseStockGS1UI()">🔍 Décoder GS1</button>
            </div>
        </div>
    `);
}

async function parseStockGS1UI() {
    const code = (document.getElementById('stk-gs1-input')?.value || '').trim();
    const out = document.getElementById('stk-gs1-result');
    if (!code) return;
    try {
        const res = await fetchStockJSON('/api/v1/stock/gs1/parse', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ code })
        });
        const p = res.parsed || {};
        out.innerHTML = `<div style="padding:10px;border-radius:8px;background:#f0fdf4;border:1px solid #bbf7d0;">
            <b>GTIN (01) :</b> ${escapeStockHTML(p.gtin || '—')} · <b>Lot (10) :</b> ${escapeStockHTML(p.lot_number || '—')} · <b>Exp (17) :</b> ${escapeStockHTML(p.expiry_date || '—')} · <b>Série (21) :</b> ${escapeStockHTML(p.serial_number || '—')}
        </div>`;
    } catch (err) {
        out.innerHTML = `<div style="color:var(--accent-red);font-weight:700;">${escapeStockHTML(err.message)}</div>`;
    }
}

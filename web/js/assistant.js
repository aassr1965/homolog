// ============================================================================
// Jalon 3.10 : Sanad Assistant — Chatbot Réglementaire ANPP & Support Opératoire
// Lecture seule GxP, zéro dépendance externe, Mobile-First, modale déplaçable/redimensionnable.
// ============================================================================

(function () {
    const ASSISTANT_MODAL_ID = 'modal-sanad-assistant';
    const ASSISTANT_FAB_ID = 'sanad-assistant-fab';

    let assistantState = {
        initialized: false,
        status: null,
        scope: 'all',
        busy: false,
        history: []
    };

    const AST_VIEW_LABELS = {
        ref: 'Référentiel Pharmaceutique',
        corporate: 'Sanad Corporate (Agréments & Tabadol)',
        ctd: 'Dossiers CTD',
        deficiencies: 'Compléments ANPP',
        variations: 'Variations Post-AMM',
        dm: 'Dispositifs Médicaux',
        pv: 'Pharmacovigilance',
        ged: 'GED & Assurance Qualité',
        admin: 'Administration Laboratoire',
        sys: 'Infrastructure & Sécurité',
        'super-admin': 'Console Super-Admin'
    };

    const AST_VIEW_CHIPS = {
        ctd: ['🔒 Pourquoi le scellement du RCP (1.P.1) est-il bloqué ?', '✍️ Comment fonctionne le circuit Maker-Checker-PDT ?'],
        deficiencies: ['📩 Comment répondre à une lettre de compléments ANPP ?'],
        variations: ['🔄 Quelle différence entre variation Type IA, IB et II ?'],
        dm: ['🩺 Comment se déroule l\'homologation d\'un dispositif médical ?'],
        pv: ['⏱️ Quels délais BPPV v2.0 pour un effet indésirable grave ?'],
        ged: ['🗂️ Quels sont les statuts d\'un document de la GED ?'],
        corporate: ['🏛️ Quelles pièces pour un agrément d\'établissement ?'],
        admin: ['👤 Pourquoi un module n\'apparaît pas dans mon menu ?']
    };

    // Écran actif = module de la barre latérale (bureau) ou du menu mobile ; jamais une donnée métier.
    function getActiveView() {
        const btn = document.querySelector('.act-btn.active') || document.querySelector('.mob-dom-btn.active');
        if (!btn || !btn.id) return '';
        const view = btn.id.replace(/^mob-act-/, '').replace(/^act-/, '');
        return Object.prototype.hasOwnProperty.call(AST_VIEW_LABELS, view) ? view : '';
    }

    function refreshAssistantContext() {
        const view = getActiveView();
        const badge = document.getElementById('ast-context-badge');
        if (badge) {
            badge.style.display = view ? 'block' : 'none';
            badge.textContent = view ? `📍 Écran actif : ${AST_VIEW_LABELS[view]} — réponses priorisées pour ce module` : '';
        }
        const chips = document.getElementById('ast-chips');
        if (!chips) return;
        chips.querySelectorAll('.ast-chip-ctx').forEach(el => el.remove());
        (AST_VIEW_CHIPS[view] || []).slice().reverse().forEach(label => {
            const b = document.createElement('button');
            b.type = 'button';
            b.className = 'ast-chip ast-chip-ctx';
            b.style.fontWeight = '700';
            b.textContent = label;
            const question = label.replace(/^[^\p{L}\p{N}]+/u, '').trim();
            b.addEventListener('click', () => window.askSanadAssistantQuick(question));
            chips.insertBefore(b, chips.firstChild);
        });
    }

    function escAst(str) {
        if (str === null || str === undefined) return '';
        return String(str)
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;')
            .replace(/"/g, '&quot;')
            .replace(/'/g, '&#39;');
    }

    function formatAnswerHtml(text) {
        const escaped = escAst(text || '');
        // Gras **...** et listes à puces simples
        return escaped
            .replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
            .replace(/\n/g, '<br>');
    }

    function injectAssistantStyles() {
        if (document.getElementById('sanad-assistant-styles')) return;
        const st = document.createElement('style');
        st.id = 'sanad-assistant-styles';
        st.textContent = `
            #${ASSISTANT_FAB_ID} {
                position: fixed;
                right: 18px;
                bottom: calc(18px + env(safe-area-inset-bottom, 0px));
                z-index: 950;
                display: inline-flex;
                align-items: center;
                gap: 8px;
                padding: 10px 16px;
                border-radius: 999px;
                border: 1px solid rgba(255,255,255,0.25);
                background: linear-gradient(135deg, #0f172a 0%, #1d4ed8 100%);
                color: #ffffff;
                font-weight: 700;
                font-size: 13px;
                cursor: pointer;
                box-shadow: 0 10px 26px rgba(15, 23, 42, 0.28);
                transition: transform 0.16s ease, box-shadow 0.16s ease;
                min-height: 42px;
            }
            #${ASSISTANT_FAB_ID}:hover {
                transform: translateY(-2px);
                box-shadow: 0 14px 30px rgba(29, 78, 216, 0.36);
            }
            @media (max-width: 768px) {
                #${ASSISTANT_FAB_ID} {
                    right: 12px;
                    bottom: calc(74px + env(safe-area-inset-bottom, 0px));
                    padding: 10px 14px;
                    font-size: 12.5px;
                }
            }
            #${ASSISTANT_MODAL_ID} > .modal {
                width: calc(100vw - 20px);
                height: calc(100dvh - 20px);
                max-width: calc(100vw - 20px);
                max-height: calc(100dvh - 20px);
                display: flex;
                flex-direction: column;
                box-sizing: border-box;
            }
            @media (max-width: 768px) {
                #${ASSISTANT_MODAL_ID}.modal-overlay {
                    align-items: center !important;
                    justify-content: center !important;
                    padding: 10px !important;
                }
                #${ASSISTANT_MODAL_ID} > .modal {
                    width: calc(100vw - 20px) !important;
                    height: calc(100dvh - 20px - env(safe-area-inset-top, 0px) - env(safe-area-inset-bottom, 0px)) !important;
                    max-width: calc(100vw - 20px) !important;
                    max-height: calc(100dvh - 20px - env(safe-area-inset-top, 0px) - env(safe-area-inset-bottom, 0px)) !important;
                    border-radius: 12px !important;
                    padding-bottom: 0 !important;
                }
            }
            .ast-scope-bar {
                display: flex;
                flex-wrap: wrap;
                gap: 6px;
                padding: 8px 14px;
                border-bottom: 1px solid var(--border-color);
                background: var(--bg-panel, #f8fafc);
            }
            .ast-scope-pill {
                padding: 5px 10px;
                border-radius: 999px;
                border: 1px solid var(--border-color);
                background: var(--bg-surface, #ffffff);
                color: var(--text-main, #0f172a);
                font-size: 11.5px;
                font-weight: 600;
                cursor: pointer;
                min-height: 32px;
            }
            .ast-scope-pill.active {
                background: #1d4ed8;
                border-color: #1d4ed8;
                color: #ffffff;
            }
            .ast-messages {
                flex: 1 1 auto;
                min-height: 0;
                overflow-y: auto;
                padding: 14px;
                display: flex;
                flex-direction: column;
                gap: 12px;
                background: var(--bg-app, #f1f5f9);
            }
            .ast-bubble {
                max-width: 92%;
                padding: 10px 13px;
                border-radius: 12px;
                font-size: 13px;
                line-height: 1.5;
                word-break: break-word;
            }
            .ast-bubble-user {
                align-self: flex-end;
                background: #1d4ed8;
                color: #ffffff;
                border-bottom-right-radius: 3px;
            }
            .ast-bubble-bot {
                align-self: flex-start;
                background: var(--bg-surface, #ffffff);
                color: var(--text-main, #0f172a);
                border: 1px solid var(--border-color);
                border-bottom-left-radius: 3px;
            }
            .ast-sources-list {
                margin-top: 10px;
                display: flex;
                flex-direction: column;
                gap: 6px;
            }
            .ast-source-card {
                border: 1px solid var(--border-color);
                border-left: 3px solid #1d4ed8;
                border-radius: 6px;
                padding: 8px 10px;
                background: var(--bg-panel, #f8fafc);
                font-size: 11.5px;
            }
            .ast-source-head {
                display: flex;
                flex-wrap: wrap;
                align-items: center;
                justify-content: space-between;
                gap: 6px;
                margin-bottom: 4px;
            }
            .ast-chips {
                display: flex;
                flex-wrap: wrap;
                gap: 6px;
                padding: 8px 14px 4px 14px;
            }
            .ast-chip {
                font-size: 11px;
                padding: 5px 10px;
                border-radius: 16px;
                border: 1px solid #bfdbfe;
                background: #eff6ff;
                color: #1e40af;
                cursor: pointer;
                font-weight: 600;
            }
            .ast-chip:hover {
                background: #dbeafe;
            }
            .ast-input-bar {
                display: flex;
                gap: 8px;
                padding: 10px 14px;
                border-top: 1px solid var(--border-color);
                background: var(--bg-surface, #ffffff);
                align-items: center;
            }
            .ast-input-bar input {
                flex: 1 1 auto;
                min-width: 0;
                padding: 10px 12px;
                border-radius: 8px;
                border: 1px solid var(--border-color);
                background: var(--bg-surface, #ffffff);
                color: var(--text-main, #0f172a);
                font-size: 14px;
                min-height: 40px;
            }
            @media (max-width: 768px) {
                .ast-input-bar input {
                    font-size: 16px;
                }
            }
        `;
        document.head.appendChild(st);
    }

    function ensureFabVisible() {
        const screenApp = document.getElementById('screen-app');
        const isLoggedIn = Boolean(screenApp && window.getComputedStyle(screenApp).display !== 'none');

        let fab = document.getElementById(ASSISTANT_FAB_ID);
        if (!isLoggedIn) {
            if (fab) fab.style.display = 'none';
            return;
        }

        if (!fab) {
            injectAssistantStyles();
            fab = document.createElement('button');
            fab.id = ASSISTANT_FAB_ID;
            fab.type = 'button';
            fab.title = 'Ouvrir Sanad Assistant (Base ANPP & Guide SANAD)';
            fab.innerHTML = `<span style="font-size:16px;">🤖</span><span>Sanad Assistant</span>`;
            fab.addEventListener('click', openSanadAssistantModal);
            document.body.appendChild(fab);
        }
        fab.style.display = 'inline-flex';
    }

    async function refreshAssistantStatus() {
        try {
            const res = await fetch('/api/v1/assistant/status');
            if (!res.ok) return null;
            assistantState.status = await res.json();
            updateAssistantHeaderBadge();
            return assistantState.status;
        } catch (_) {
            return null;
        }
    }

    function updateAssistantHeaderBadge() {
        const badge = document.getElementById('ast-mode-badge');
        if (!badge || !assistantState.status) return;
        const st = assistantState.status;
        const docsCount = st.regulatory_docs || 0;
        if (st.mode && st.mode !== 'local') {
            badge.style.background = '#dcfce7';
            badge.style.color = '#166534';
            badge.textContent = `✨ IA ${st.mode.toUpperCase()} (${st.model_name || 'actif'}) · ${docsCount} textes ANPP`;
        } else {
            badge.style.background = '#e0f2fe';
            badge.style.color = '#075985';
            badge.textContent = `⚡ Mode Local Hors-Ligne · ${docsCount} textes ANPP + Guide`;
        }
    }

    function ensureModalDOM() {
        let overlay = document.getElementById(ASSISTANT_MODAL_ID);
        if (overlay) return overlay;

        injectAssistantStyles();
        overlay = document.createElement('div');
        overlay.id = ASSISTANT_MODAL_ID;
        overlay.className = 'modal-overlay';
        overlay.addEventListener('click', function (e) {
            if (e.target === overlay && typeof closeModal === 'function') {
                closeModal(ASSISTANT_MODAL_ID);
            }
        });

        overlay.innerHTML = `
            <div class="modal">
                <div class="modal-header">
                    <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0;">
                        <span style="font-size:18px;">🤖</span>
                        <span style="font-weight:800;">Sanad Assistant</span>
                        <span id="ast-mode-badge" style="font-size:10.5px;font-weight:700;padding:2px 8px;border-radius:10px;background:#e0f2fe;color:#075985;">Chargement…</span>
                    </div>
                    <div style="display:flex;align-items:center;gap:6px;">
                        <button type="button" class="btn-pill" onclick="clearSanadAssistantHistory()" title="Effacer la conversation" style="font-size:11px;padding:3px 8px;">🧹 Effacer</button>
                        <button type="button" class="close-btn" onclick="closeModal('${ASSISTANT_MODAL_ID}')">✕</button>
                    </div>
                </div>
                <div class="ast-scope-bar" id="ast-scope-bar">
                    <button type="button" class="ast-scope-pill active" data-scope="all" onclick="setSanadAssistantScope('all')">🌐 Tout</button>
                    <button type="button" class="ast-scope-pill" data-scope="regulatory" onclick="setSanadAssistantScope('regulatory')">⚖️ Textes ANPP &amp; Lois</button>
                    <button type="button" class="ast-scope-pill" data-scope="guide" onclick="setSanadAssistantScope('guide')">📘 Guide SANAD</button>
                    <button type="button" class="ast-scope-pill" data-scope="usage" onclick="setSanadAssistantScope('usage')">💻 Utilisation SANAD</button>
                    <button type="button" class="ast-scope-pill" data-scope="fees_sla" onclick="setSanadAssistantScope('fees_sla')">💰 Redevances &amp; Délais</button>
                </div>
                <div id="ast-context-badge" style="display:none;padding:5px 14px;font-size:11px;font-weight:700;color:#1e40af;background:#eff6ff;border-bottom:1px solid #bfdbfe;word-break:break-word;"></div>
                <div class="ast-chips" id="ast-chips">
                    <button type="button" class="ast-chip" onclick="askSanadAssistantQuick('Quels sont les délais de déclaration pharmacovigilance BPPV v2.0 ?')">⏱️ Délais BPPV v2.0</button>
                    <button type="button" class="ast-chip" onclick="askSanadAssistantQuick('Quelles pièces pour un agrément d\\'établissement de fabrication ?')">🏭 Agrément fabrication</button>
                    <button type="button" class="ast-chip" onclick="askSanadAssistantQuick('Comment créer un dossier CTD et exporter le ZIP ANPP ?')">📂 Dossier CTD &amp; ZIP</button>
                    <button type="button" class="ast-chip" onclick="askSanadAssistantQuick('Quelle différence entre variation Type IA, IB et Type II LD-DEPP07 ?')">🔄 Variations LD-DEPP07</button>
                </div>
                <div class="ast-messages" id="ast-messages"></div>
                <form class="ast-input-bar" onsubmit="submitSanadAssistantQuestion(event)">
                    <input type="text" id="ast-question-input" placeholder="Posez une question réglementaire ANPP ou sur SANAD PHARMA…" autocomplete="off" required>
                    <button type="submit" id="ast-send-btn" class="btn-pill btn-primary" style="min-height:40px;padding:0 16px;font-weight:700;">Envoyer ➤</button>
                </form>
                <div style="padding:6px 14px;font-size:10.5px;color:var(--text-dim);border-top:1px solid var(--border-color);background:var(--bg-panel, #f8fafc);display:flex;justify-content:space-between;flex-wrap:wrap;gap:6px;">
                    <span>🛡️ Lecture seule GxP : aucune donnée confidentielle client ni modification de dossier.</span>
                    <span>⚠️ Aide à la décision — la validation finale relève du Pharmacien Directeur Technique (PDT).</span>
                </div>
            </div>
        `;
        document.body.appendChild(overlay);
        renderAssistantMessages();
        return overlay;
    }

    function renderAssistantMessages() {
        const box = document.getElementById('ast-messages');
        if (!box) return;

        if (assistantState.history.length === 0) {
            box.innerHTML = `
                <div class="ast-bubble ast-bubble-bot">
                    <strong>Bonjour ! Je suis Sanad Assistant.</strong><br>
                    Je recherche instantanément dans les <strong>textes officiels ANPP / JORADP</strong> embarqués (lois, décrets, arrêtés, lignes directrices) ainsi que dans le <strong>Guide d'Exploitation SANAD PHARMA</strong>.<br><br>
                    Cliquez sur une suggestion ci-dessus ou saisissez votre question ci-dessous.
                </div>
            `;
            return;
        }

        box.innerHTML = assistantState.history.map((msg, msgIdx) => {
            if (msg.role === 'user') {
                return `<div class="ast-bubble ast-bubble-user">${escAst(msg.text)}</div>`;
            }
            const sourcesHtml = (msg.sources && msg.sources.length > 0)
                ? `<div class="ast-sources-list">
                    <div style="font-size:11px;font-weight:700;color:var(--text-dim);">📚 Sources officielles citées (${msg.sources.length}) :</div>
                    ${msg.sources.map((src, srcIdx) => {
                        const pdfBtn = src.watch_item_id
                            ? `<a class="btn-pill" href="/api/v1/regulatory-watch/${encodeURIComponent(src.watch_item_id)}/pdf" target="_blank" rel="noopener" style="font-size:10.5px;padding:2px 8px;text-decoration:none;">📄 Ouvrir le PDF</a>`
                            : `<button type="button" class="btn-pill" onclick="openSanadGuideCard(${msgIdx}, ${srcIdx})" style="font-size:10.5px;padding:2px 8px;background:#eff6ff;color:#1d4ed8;border-color:#bfdbfe;font-weight:700;">📘 Lire la fiche</button>`;
                        const snippet = (src.excerpt || '').length > 220 ? src.excerpt.slice(0, 220) + '…' : (src.excerpt || '');
                        return `<div class="ast-source-card">
                            <div class="ast-source-head">
                                <div>
                                    <strong>${escAst(src.title)}</strong>
                                    ${src.legal_reference ? `<div style="font-size:10.5px;color:#1d4ed8;">${escAst(src.legal_reference)}</div>` : ''}
                                </div>
                                ${pdfBtn}
                            </div>
                            <div style="color:var(--text-dim);font-size:11px;">${escAst(snippet)}</div>
                        </div>`;
                    }).join('')}
                </div>`
                : '';

            const metaParts = [];
            if (msg.mode && msg.mode !== 'local') metaParts.push(`✨ Synthèse ${msg.mode.toUpperCase()} (${msg.model || ''})`);
            else metaParts.push('⚡ Réponse locale sourcée');
            if (msg.latencyMs !== undefined) metaParts.push(`${msg.latencyMs} ms`);
            const fallbackNote = msg.fallbackReason
                ? `<div style="margin-top:6px;font-size:10.5px;color:#b45309;background:#fef3c7;padding:4px 8px;border-radius:6px;">ℹ️ ${escAst(msg.fallbackReason)}</div>`
                : '';

            return `<div class="ast-bubble ast-bubble-bot">
                <div>${formatAnswerHtml(msg.text)}</div>
                ${fallbackNote}
                ${sourcesHtml}
                <div style="margin-top:6px;font-size:10px;color:var(--text-dim);">${escAst(metaParts.join(' · '))}</div>
            </div>`;
        }).join('');

        if (assistantState.busy) {
            box.innerHTML += `<div class="ast-bubble ast-bubble-bot" style="font-style:italic;color:var(--text-dim);">🔎 Recherche dans la base réglementaire ANPP et préparation de la réponse…</div>`;
        }
        box.scrollTop = box.scrollHeight;
    }

    window.openSanadAssistantModal = async function () {
        ensureModalDOM();
        if (typeof openModal === 'function') {
            openModal(ASSISTANT_MODAL_ID);
        } else {
            const ov = document.getElementById(ASSISTANT_MODAL_ID);
            if (ov) ov.style.display = 'flex';
        }
        await refreshAssistantStatus();
        refreshAssistantContext();
        const inp = document.getElementById('ast-question-input');
        if (inp) setTimeout(() => inp.focus(), 100);
    };

    window.setSanadAssistantScope = function (scope) {
        assistantState.scope = scope || 'all';
        document.querySelectorAll('#ast-scope-bar .ast-scope-pill').forEach(btn => {
            btn.classList.toggle('active', btn.dataset.scope === assistantState.scope);
        });
    };

    window.clearSanadAssistantHistory = function () {
        assistantState.history = [];
        renderAssistantMessages();
    };

    window.openSanadGuideCard = function (msgIdx, srcIdx) {
        const msg = assistantState.history[msgIdx];
        if (!msg || !msg.sources || !msg.sources[srcIdx]) return;
        const src = msg.sources[srcIdx];
        const html = `
            <div style="display:flex;flex-direction:column;gap:10px;text-align:left;">
                ${src.legal_reference ? `<div style="font-size:11.5px;color:#1d4ed8;font-weight:700;">${escAst(src.legal_reference)}</div>` : ''}
                <div style="font-size:13px;line-height:1.6;color:var(--text-main);">${formatAnswerHtml(src.excerpt || '')}</div>
            </div>
        `;
        if (typeof showNotifyModal === 'function') {
            showNotifyModal(src.title || 'Fiche Guide SANAD PHARMA', html, '📘', 'Fermer');
        }
    };

    window.askSanadAssistantQuick = function (q) {
        const inp = document.getElementById('ast-question-input');
        if (inp) inp.value = q;
        submitSanadAssistantQuestion(null, q);
    };

    window.submitSanadAssistantQuestion = async function (event, forcedQuestion) {
        if (event && typeof event.preventDefault === 'function') event.preventDefault();
        if (assistantState.busy) return;

        const inp = document.getElementById('ast-question-input');
        const q = (forcedQuestion !== undefined ? forcedQuestion : (inp ? inp.value : '')).trim();
        if (q.length < 2) {
            if (typeof showToast === 'function') showToast('Veuillez saisir au moins 2 caractères.', 'warning');
            return;
        }
        if (inp) inp.value = '';

        const recentHistory = assistantState.history.slice(-8).map(m => ({
            role: m.role === 'user' ? 'user' : 'bot',
            text: (m.text || '').slice(0, 400)
        }));

        assistantState.history.push({ role: 'user', text: q });
        assistantState.busy = true;
        const sendBtn = document.getElementById('ast-send-btn');
        if (sendBtn) sendBtn.disabled = true;
        renderAssistantMessages();

        try {
            const res = await fetch('/api/v1/assistant/ask', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ question: q, scope: assistantState.scope, history: recentHistory, current_view: getActiveView() })
            });
            const data = await res.json();
            if (!res.ok) {
                assistantState.history.push({
                    role: 'bot',
                    text: data.error || 'Erreur lors de la consultation de Sanad Assistant.',
                    mode: 'local',
                    sources: []
                });
            } else {
                assistantState.history.push({
                    role: 'bot',
                    text: data.answer || '',
                    mode: data.mode || 'local',
                    model: data.model || '',
                    sources: data.sources || [],
                    latencyMs: data.latency_ms,
                    fallbackReason: data.fallback_reason || ''
                });
            }
        } catch (err) {
            assistantState.history.push({
                role: 'bot',
                text: 'Erreur réseau lors de la communication avec Sanad Assistant : ' + (err.message || err),
                mode: 'local',
                sources: []
            });
        } finally {
            assistantState.busy = false;
            if (sendBtn) sendBtn.disabled = false;
            renderAssistantMessages();
        }
    };

    // Surveiller l'apparition de l'interface authentifiée
    function bootWatcher() {
        ensureFabVisible();
        const obs = new MutationObserver(() => ensureFabVisible());
        obs.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['style', 'class'] });
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', bootWatcher);
    } else {
        bootWatcher();
    }
})();

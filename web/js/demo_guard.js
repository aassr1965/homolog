// ============================================================================
// Jalon 2.15 : Mode « Démo Prospect Sécurisée » (Filigrane Anti-Suppression,
// Bandeau d'Expiration & Garde-Fous Interface — Mobile-First, Zéro Boîte Native)
// ============================================================================
(function () {
    'use strict';

    let demoState = null;
    let watermarkObserver = null;
    let expiryModalShown = false;

    function buildWatermarkSVG(label) {
        const safe = String(label || 'DÉMO CONFIDENTIELLE SANAD PHARMA')
            .replace(/&/g, '&amp;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;');
        const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="440" height="220">` +
            `<text x="50%" y="50%" dominant-baseline="middle" text-anchor="middle" ` +
            `transform="rotate(-24 220 110)" fill="rgba(15, 76, 129, 0.11)" ` +
            `font-family="Segoe UI, Arial, sans-serif" font-size="13" font-weight="700" letter-spacing="0.6">${safe}</text>` +
            `</svg>`;
        return `url("data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}")`;
    }

    function ensureWatermark() {
        if (!demoState || !demoState.demo_mode) return;
        const text = `DÉMO CONFIDENTIELLE · ${demoState.prospect_name || 'Prospect'} · ${demoState.client_ip || ''} · ${demoState.server_time_utc1 || ''}`;
        let el = document.getElementById('sanad-demo-watermark');
        if (!el) {
            el = document.createElement('div');
            el.id = 'sanad-demo-watermark';
            document.body.appendChild(el);
        }
        el.style.cssText = [
            'position:fixed',
            'inset:0',
            'pointer-events:none',
            'z-index:99990',
            'background-repeat:repeat',
            'background-position:center',
            'opacity:1',
            'display:block',
            'visibility:visible',
            `background-image:${buildWatermarkSVG(text)}`
        ].join(';') + ';';
    }

    function startWatermarkProtection() {
        ensureWatermark();
        if (watermarkObserver) return;
        watermarkObserver = new MutationObserver(() => {
            const el = document.getElementById('sanad-demo-watermark');
            if (!el || el.style.display === 'none' || el.style.visibility === 'hidden' || el.style.opacity === '0') {
                ensureWatermark();
            }
        });
        watermarkObserver.observe(document.body, {
            childList: true,
            subtree: true,
            attributes: true,
            attributeFilter: ['style', 'class', 'hidden']
        });
    }

    function renderDemoBanner() {
        if (!demoState || !demoState.demo_mode) return;
        if (document.getElementById('sanad-demo-banner')) return;
        const expText = demoState.expires_at
            ? ` · Expire le ${new Date(demoState.expires_at).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' })}`
            : '';
        const banner = document.createElement('div');
        banner.id = 'sanad-demo-banner';
        banner.style.cssText = [
            'position:fixed',
            'bottom:10px',
            'left:50%',
            'transform:translateX(-50%)',
            'z-index:99992',
            'background:rgba(15, 23, 42, 0.92)',
            'color:#e0f2fe',
            'border:1px solid #38bdf8',
            'border-radius:999px',
            'padding:5px 14px',
            'font-size:11px',
            'font-weight:700',
            'box-shadow:0 6px 20px rgba(0,0,0,0.28)',
            'max-width:94vw',
            'text-align:center',
            'pointer-events:none'
        ].join(';');
        banner.textContent = `🎟️ Mode Démo Protégée — ${demoState.prospect_name || 'Prospect'}${expText} · Exports restreints`;
        document.body.appendChild(banner);
    }

    function hideRestrictedTabsInDemo() {
        const selectors = [
            '#act-admin',
            '#act-sys',
            '#act-super-admin',
            '#mob-act-admin',
            '#mob-act-sys',
            '#mob-act-super-admin',
            '[data-domain="admin"]',
            '[data-domain="super_admin"]',
            '[data-domain="system"]',
            '#btn-dev-role-switcher',
            '#dev-role-switcher'
        ];
        selectors.forEach(sel => {
            document.querySelectorAll(sel).forEach(el => {
                el.style.display = 'none';
            });
        });
    }

    function showDemoLockout(code, message) {
        if (expiryModalShown) return;
        expiryModalShown = true;
        const title = code === 'DEMO_REVOKED'
            ? 'Accès de démonstration révoqué'
            : 'Période de démonstration terminée';
        const html = `<p style="margin:0 0 10px;">${String(message || 'Votre période de démonstration SANAD PHARMA est terminée.')}</p>` +
            `<p style="margin:0;color:var(--text-dim);font-size:12px;">Pour prolonger votre essai ou déployer votre instance dédiée, contactez l'équipe <strong>SANAD PHARMA</strong>.</p>`;
        if (typeof showNotifyModal === 'function') {
            showNotifyModal(title, html, '🔒', 'Retour à l\'accueil');
        }
        setTimeout(() => {
            window.location.href = '/';
        }, 4500);
    }

    function installDemoFetchInterceptor() {
        const origFetch = window.fetch;
        if (!origFetch || origFetch.__sanadDemoWrapped) return;
        window.fetch = async function (...args) {
            const resp = await origFetch.apply(this, args);
            if (resp && resp.status === 403) {
                try {
                    const clone = resp.clone();
                    const ct = clone.headers.get('content-type') || '';
                    if (ct.includes('application/json')) {
                        const data = await clone.json();
                        if (data && (data.code === 'DEMO_EXPIRED' || data.code === 'DEMO_REVOKED')) {
                            showDemoLockout(data.code, data.error);
                        } else if (data && data.code === 'DEMO_EXPORT_BLOCKED') {
                            if (typeof showToast === 'function') {
                                showToast(data.error || 'Export désactivé en Mode Démo Protégée.', 'warning');
                            }
                        }
                    }
                } catch (_) {
                    // ignore JSON parse issues
                }
            }
            return resp;
        };
        window.fetch.__sanadDemoWrapped = true;
    }

    async function initDemoGuard() {
        try {
            const res = await fetch('/api/v1/auth/demo-status', { credentials: 'same-origin' });
            if (!res.ok) return;
            demoState = await res.json();
            window.SanadDemoState = demoState;
            if (!demoState || !demoState.demo_mode) return;

            if (demoState.expired || demoState.revoked) {
                showDemoLockout(
                    demoState.revoked ? 'DEMO_REVOKED' : 'DEMO_EXPIRED',
                    demoState.revoked
                        ? 'Votre accès de démonstration a été révoqué par l\'équipe SANAD PHARMA.'
                        : 'Votre période de démonstration SANAD PHARMA est arrivée à échéance.'
                );
                return;
            }

            installDemoFetchInterceptor();
            startWatermarkProtection();
            renderDemoBanner();
            hideRestrictedTabsInDemo();
            setInterval(hideRestrictedTabsInDemo, 2000);

            // Rendre visible le lien de sortie du Mode Démo sur l'écran de connexion (même sans GATE_PASSCODE global)
            const relockBox = document.getElementById('gate-relock-container');
            if (relockBox) {
                relockBox.style.display = 'block';
                const link = relockBox.querySelector('a');
                if (link) {
                    link.textContent = '🔓 Quitter le Mode Démo Protégée';
                }
            }
        } catch (_) {
            // Silencieux hors ligne
        }
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', initDemoGuard);
    } else {
        initDemoGuard();
    }
})();

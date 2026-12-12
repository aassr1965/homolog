// ============================================================================
// Jalon 3.6 : Studio Universel de Numérisation, Capture Caméra & OCR BPF / ALCOA+
// S'attache automatiquement à tous les champs <input type="file"> de l'application
// (GED, CTD, Redevances BV1/BV2, Corporate MIPH, DM, DCE, Pharmacovigilance).
// ============================================================================

let sanadScannerTargetInput = null;
let sanadScannerStream = null;
let sanadScannerPages = []; // [{ dataUrl, filter }]
let sanadScannerConfig = null;

function attachSanadScannerButtons(root) {
    const scope = root || document;
    const inputs = scope.querySelectorAll ? scope.querySelectorAll('input[type="file"]:not([data-sanad-scan-bound]):not([data-no-scanner="true"])') : [];
    inputs.forEach(inp => {
        // Ne pas polluer les inputs cachés utilisés par des déclencheurs custom sans parent visible
        if (inp.closest('#modal-sanad-scanner')) return;
        inp.setAttribute('data-sanad-scan-bound', '1');
        if (inp.style.display === 'none' || inp.hidden) return;

        const bar = document.createElement('div');
        bar.className = 'sanad-scan-inline-bar';
        bar.style.cssText = 'display:inline-flex; gap:6px; flex-wrap:wrap; margin-top:6px; align-items:center;';
        bar.innerHTML = `
            <button type="button" class="btn-pill" style="font-size:11.5px; padding:4px 10px;" title="Capturer un document papier avec la caméra (mobile / webcam)">📷 Capturer</button>
            <button type="button" class="btn-pill" style="font-size:11.5px; padding:4px 10px;" title="Numériser depuis scanner réseau eSCL, Hot Folder ou scanner USB">📠 Numériser</button>
        `;
        const [btnCam, btnScan] = bar.querySelectorAll('button');
        btnCam.addEventListener('click', () => openSanadScannerModal(inp, 'camera'));
        btnScan.addEventListener('click', () => openSanadScannerModal(inp, 'hotfolder'));
        inp.insertAdjacentElement('afterend', bar);
    });
}

function stopSanadScannerCamera() {
    if (sanadScannerStream) {
        sanadScannerStream.getTracks().forEach(t => t.stop());
        sanadScannerStream = null;
    }
}

function closeSanadScannerModal() {
    stopSanadScannerCamera();
    const m = document.getElementById('modal-sanad-scanner');
    if (m) m.remove();
}

async function openSanadScannerModal(targetInput, initialTab) {
    sanadScannerTargetInput = targetInput || null;
    sanadScannerPages = [];
    stopSanadScannerCamera();

    const old = document.getElementById('modal-sanad-scanner');
    if (old) old.remove();

    try {
        const res = await fetch('/api/v1/scanner/config');
        if (res.ok) sanadScannerConfig = await res.json();
    } catch (_) {}
    const cfg = sanadScannerConfig || { default_profile: 'ctd_300dpi', ocr_enabled: true, ocr_available: false, local_agent_url: 'http://127.0.0.1:9191' };

    const modal = document.createElement('div');
    modal.id = 'modal-sanad-scanner';
    modal.className = 'modal-overlay open';
    modal.innerHTML = `
        <div class="modal" style="width:min(860px, 96vw); max-height:88dvh;">
            <div class="modal-header">
                <h3>📠 Studio Numérisation, Capture Caméra &amp; OCR BPF (ALCOA+)</h3>
                <button type="button" class="btn-icon" onclick="closeSanadScannerModal()">✕</button>
            </div>
            <div class="modal-body" style="overflow-y:auto; display:flex; flex-direction:column; gap:12px;">
                <div style="display:flex; gap:6px; flex-wrap:wrap; border-bottom:1px solid var(--border-color); padding-bottom:8px;">
                    <button type="button" class="btn-pill" id="scan-tab-btn-camera" onclick="switchSanadScannerTab('camera')">📷 Caméra / Mobile</button>
                    <button type="button" class="btn-pill" id="scan-tab-btn-hotfolder" onclick="switchSanadScannerTab('hotfolder')">📁 Hot Folder / Copieur</button>
                    <button type="button" class="btn-pill" id="scan-tab-btn-network" onclick="switchSanadScannerTab('network')">📠 Scanner Réseau eSCL / USB</button>
                    <button type="button" class="btn-pill" id="scan-tab-btn-config" onclick="switchSanadScannerTab('config')">⚙️ Paramètres &amp; OCR</button>
                    <span style="margin-left:auto; font-size:11.5px; align-self:center; color:var(--text-dim);">
                        OCR Serveur : ${cfg.ocr_available ? '<strong style="color:#059669;">🟢 Actif (' + escapeHTML(cfg.ocr_engine_version || 'Tesseract') + ')</strong>' : '<strong style="color:#d97706;">🟡 Optionnel (non installé localement)</strong>'}
                    </span>
                </div>

                <!-- TAB CAMERA -->
                <div id="scan-pane-camera" style="display:none; flex-direction:column; gap:10px;">
                    <div class="mf-grid-3">
                        <div>
                            <label>Profil Qualité BPF</label>
                            <select id="scan-profile" style="width:100%; padding:8px;">
                                <option value="ctd_300dpi" ${cfg.default_profile === 'ctd_300dpi' ? 'selected' : ''}>Pièces CTD / Rapports (300 DPI)</option>
                                <option value="quittance_nb_200dpi" ${cfg.default_profile === 'quittance_nb_200dpi' ? 'selected' : ''}>Quittances &amp; Tampons ANPP (Haut Contraste N&amp;B)</option>
                                <option value="color_300dpi" ${cfg.default_profile === 'color_300dpi' ? 'selected' : ''}>Couleur Haute Fidélité (300 DPI)</option>
                            </select>
                        </div>
                        <div>
                            <label>Nom du fichier PDF</label>
                            <input id="scan-filename" type="text" placeholder="ex: Quittance_BV1_ANPP.pdf" style="width:100%; padding:8px;">
                        </div>
                        <div style="display:flex; align-items:flex-end; gap:8px;">
                            <label style="font-size:12.5px;"><input type="checkbox" id="scan-run-ocr" ${cfg.ocr_enabled ? 'checked' : ''}> OCR FR/AR auto</label>
                        </div>
                    </div>
                    <div class="mf-grid-2">
                        <div style="border:1px solid var(--border-color); border-radius:8px; padding:10px; background:#0f172a; color:#e2e8f0; text-align:center;">
                            <video id="scan-video" autoplay playsinline muted style="width:100%; max-height:260px; border-radius:6px; background:#000;"></video>
                            <canvas id="scan-canvas" style="display:none;"></canvas>
                            <div style="margin-top:8px; display:flex; gap:8px; justify-content:center; flex-wrap:wrap;">
                                <button type="button" class="btn-pill" onclick="startSanadScannerCamera()">🎥 Démarrer Caméra</button>
                                <button type="button" class="btn-pill btn-primary" onclick="captureSanadScannerFrame()">📸 Capturer Page</button>
                                <label class="btn-pill" style="cursor:pointer; margin:0;">
                                    🖼️ Ajouter Photo
                                    <input type="file" accept="image/*" capture="environment" data-no-scanner="true" style="display:none;" onchange="addSanadScannerImageFile(this)">
                                </label>
                            </div>
                        </div>
                        <div style="border:1px solid var(--border-color); border-radius:8px; padding:10px; background:var(--bg-surface); display:flex; flex-direction:column;">
                            <div style="font-weight:700; font-size:12.5px; margin-bottom:6px;">Pages capturées (<span id="scan-pages-count">0</span>)</div>
                            <div id="scan-pages-list" style="display:flex; flex-direction:column; gap:8px; max-height:240px; overflow-y:auto; font-size:12px; color:var(--text-dim);">
                                Aucune page capturée. Utilisez la caméra ou ajoutez une photo pour assembler un PDF A4 scellé SHA-256.
                            </div>
                        </div>
                    </div>
                    <div style="display:flex; justify-content:flex-end; gap:8px; flex-wrap:wrap;">
                        <button type="button" class="btn-pill btn-primary" onclick="finalizeSanadScanPDF()">✅ Assembler PDF Scellé SHA-256 &amp; Injecter</button>
                    </div>
                </div>

                <!-- TAB HOT FOLDER -->
                <div id="scan-pane-hotfolder" style="display:none; flex-direction:column; gap:10px;">
                    <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
                        <span style="font-size:12.5px; color:var(--text-dim);">Scans reçus automatiquement depuis le photocopieur ou scanner USB (dossier surveillé).</span>
                        <button type="button" class="btn-pill" onclick="refreshSanadHotFolder()">🔄 Actualiser le dossier</button>
                    </div>
                    <div id="scan-hotfolder-list" style="border:1px solid var(--border-color); border-radius:8px; padding:10px; background:var(--bg-surface); font-size:12.5px;">Chargement…</div>
                </div>

                <!-- TAB NETWORK eSCL / LOCAL USB AGENT -->
                <div id="scan-pane-network" style="display:none; flex-direction:column; gap:10px;">
                    <div class="mf-grid-2">
                        <div style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                            <h4 style="margin:0 0 8px 0;">📠 Scanner Réseau eSCL / AirScan</h4>
                            <p style="font-size:12px; color:var(--text-dim); margin:0 0 8px 0;">HP, Canon, Epson, Brother, Xerox, Ricoh, Kyocera sans pilote client.</p>
                            <div style="display:flex; gap:8px; flex-wrap:wrap;">
                                <input id="scan-escl-test-host" value="${escapeHTML(cfg.escl_host || '')}" placeholder="http://192.168.1.50/eSCL" style="flex:1; padding:8px;">
                                <button type="button" class="btn-pill btn-primary" onclick="probeSanadESCL()">🔍 Tester eSCL</button>
                            </div>
                            <div id="scan-escl-status" style="margin-top:8px; font-size:12px;"></div>
                        </div>
                        <div style="padding:12px; border:1px solid var(--border-color); border-radius:8px; background:var(--bg-surface);">
                            <h4 style="margin:0 0 8px 0;">🔌 Scanner USB Local (Agent Windows)</h4>
                            <p style="font-size:12px; color:var(--text-dim); margin:0 0 8px 0;">Détection transparente de l'agent local <code>${escapeHTML(cfg.local_agent_url || 'http://127.0.0.1:9191')}</code>.</p>
                            <div id="scan-usb-agent-status" style="font-size:12px; color:var(--text-dim);">Vérification en cours…</div>
                        </div>
                    </div>
                </div>

                <!-- TAB CONFIG -->
                <div id="scan-pane-config" style="display:none; flex-direction:column; gap:10px;">
                    <div class="mf-grid-2">
                        <div>
                            <label>Source par défaut</label>
                            <select id="scan-cfg-src" style="width:100%; padding:8px;">
                                <option value="camera" ${cfg.default_source === 'camera' ? 'selected' : ''}>Caméra / Mobile (WebRTC)</option>
                                <option value="hot_folder" ${cfg.default_source === 'hot_folder' ? 'selected' : ''}>Dossier Surveillé (Hot Folder)</option>
                                <option value="escl" ${cfg.default_source === 'escl' ? 'selected' : ''}>Scanner Réseau eSCL / AirScan</option>
                                <option value="local_agent" ${cfg.default_source === 'local_agent' ? 'selected' : ''}>Scanner USB (Agent Local)</option>
                            </select>
                        </div>
                        <div><label>URL Scanner Réseau eSCL</label><input id="scan-cfg-escl" value="${escapeHTML(cfg.escl_host || '')}" placeholder="http://192.168.1.50/eSCL" style="width:100%; padding:8px;"></div>
                    </div>
                    <div class="mf-grid-2">
                        <div><label>Chemin Dossier Surveillé (Hot Folder)</label><input id="scan-cfg-hot" value="${escapeHTML(cfg.hot_folder_path || '')}" placeholder="ex: /var/lib/homolog/scans ou C:\\Scans_SANAD" style="width:100%; padding:8px;"></div>
                        <div>
                            <label>Archivage post-ingestion Hot Folder</label>
                            <select id="scan-cfg-arch" style="width:100%; padding:8px;">
                                <option value="move_processed" ${cfg.hot_folder_archive_mode === 'move_processed' ? 'selected' : ''}>Déplacer vers processed/</option>
                                <option value="keep" ${cfg.hot_folder_archive_mode === 'keep' ? 'selected' : ''}>Conserver l'original</option>
                                <option value="delete" ${cfg.hot_folder_archive_mode === 'delete' ? 'selected' : ''}>Supprimer après ingestion</option>
                            </select>
                        </div>
                    </div>
                    <div class="mf-grid-2">
                        <div><label>Langues OCR Serveur (Tesseract)</label><input id="scan-cfg-langs" value="${escapeHTML(cfg.ocr_languages || 'fra+ara+eng')}" style="width:100%; padding:8px;"></div>
                        <div style="display:flex; align-items:flex-end;"><label><input type="checkbox" id="scan-cfg-ocr" ${cfg.ocr_enabled ? 'checked' : ''}> Activer l'OCR automatique FR/AR à la numérisation</label></div>
                    </div>
                    <div style="display:flex; justify-content:flex-end;">
                        <button type="button" class="btn-pill btn-primary" onclick="saveSanadScannerConfig()">💾 Enregistrer la Configuration</button>
                    </div>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(modal);
    if (typeof initModalWindowResizer === 'function') initModalWindowResizer(modal);
    switchSanadScannerTab(initialTab || 'camera');
}

function switchSanadScannerTab(tab) {
    ['camera', 'hotfolder', 'network', 'config'].forEach(t => {
        const p = document.getElementById('scan-pane-' + t);
        const b = document.getElementById('scan-tab-btn-' + t);
        if (p) p.style.display = (t === tab) ? 'flex' : 'none';
        if (b) b.classList.toggle('btn-primary', t === tab);
    });
    if (tab !== 'camera') stopSanadScannerCamera();
    if (tab === 'hotfolder') refreshSanadHotFolder();
    if (tab === 'network') checkSanadLocalUSBAgent();
}

async function startSanadScannerCamera() {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        showToast('Caméra WebRTC indisponible sur ce navigateur (utilisez « Ajouter Photo »)', 'warning');
        return;
    }
    try {
        stopSanadScannerCamera();
        try {
            sanadScannerStream = await navigator.mediaDevices.getUserMedia({
                video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
                audio: false
            });
        } catch (_) {
            sanadScannerStream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
        }
        const video = document.getElementById('scan-video');
        if (video) {
            video.muted = true;
            video.setAttribute('playsinline', '');
            video.srcObject = sanadScannerStream;
            await video.play().catch(() => {});
        }
    } catch (e) {
        showToast('Accès caméra refusé ou indisponible : ' + e.message, 'warning');
    }
}

function captureSanadScannerFrame() {
    const video = document.getElementById('scan-video');
    const canvas = document.getElementById('scan-canvas');
    if (!video || !canvas || !video.videoWidth) {
        showToast('Démarrez d\'abord la caméra ou cliquez sur « Ajouter Photo »', 'warning');
        return;
    }
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;
    const ctx = canvas.getContext('2d');
    const profile = document.getElementById('scan-profile')?.value || 'ctd_300dpi';
    if (profile === 'quittance_nb_200dpi') {
        ctx.filter = 'grayscale(100%) contrast(165%) brightness(108%)';
    } else if (profile === 'ctd_300dpi') {
        ctx.filter = 'contrast(115%)';
    } else {
        ctx.filter = 'none';
    }
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    sanadScannerPages.push({ dataUrl: canvas.toDataURL('image/jpeg', 0.88) });
    renderSanadScannerPages();
}

function addSanadScannerImageFile(inputEl) {
    const file = inputEl?.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
        sanadScannerPages.push({ dataUrl: String(reader.result || '') });
        renderSanadScannerPages();
    };
    reader.readAsDataURL(file);
    inputEl.value = '';
}

function rotateSanadScannerPage(idx) {
    const item = sanadScannerPages[idx];
    if (!item) return;
    const img = new Image();
    img.onload = () => {
        const c = document.createElement('canvas');
        c.width = img.height;
        c.height = img.width;
        const ctx = c.getContext('2d');
        ctx.translate(c.width / 2, c.height / 2);
        ctx.rotate(Math.PI / 2);
        ctx.drawImage(img, -img.width / 2, -img.height / 2);
        sanadScannerPages[idx].dataUrl = c.toDataURL('image/jpeg', 0.88);
        renderSanadScannerPages();
    };
    img.src = item.dataUrl;
}

function removeSanadScannerPage(idx) {
    sanadScannerPages.splice(idx, 1);
    renderSanadScannerPages();
}

function renderSanadScannerPages() {
    const cnt = document.getElementById('scan-pages-count');
    const list = document.getElementById('scan-pages-list');
    if (cnt) cnt.textContent = String(sanadScannerPages.length);
    if (!list) return;
    if (sanadScannerPages.length === 0) {
        list.innerHTML = 'Aucune page capturée.';
        return;
    }
    list.innerHTML = sanadScannerPages.map((p, i) => `
        <div style="display:flex; align-items:center; gap:8px; padding:6px; border:1px solid var(--border-color); border-radius:6px; background:var(--bg-app);">
            <img src="${p.dataUrl}" style="width:42px; height:54px; object-fit:cover; border-radius:4px;">
            <span style="flex:1; font-weight:600; color:var(--text-main);">Page ${i + 1}</span>
            <button type="button" class="btn-pill" style="padding:3px 8px;" onclick="rotateSanadScannerPage(${i})" title="Pivoter 90°">↻</button>
            <button type="button" class="btn-pill" style="padding:3px 8px;" onclick="removeSanadScannerPage(${i})" title="Supprimer">🗑️</button>
        </div>
    `).join('');
}

function injectFileIntoTargetInput(base64Data, fileName, mimeType) {
    const bin = atob(base64Data);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    const blob = new Blob([bytes], { type: mimeType || 'application/pdf' });
    const file = new File([blob], fileName, { type: mimeType || 'application/pdf' });

    if (sanadScannerTargetInput) {
        try {
            const dt = new DataTransfer();
            dt.items.add(file);
            sanadScannerTargetInput.files = dt.files;
            sanadScannerTargetInput.dispatchEvent(new Event('change', { bubbles: true }));
            return true;
        } catch (_) {}
    }
    // Repli : téléchargement direct si aucun input cible
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
    return false;
}

async function finalizeSanadScanPDF() {
    if (sanadScannerPages.length === 0) {
        showToast('Capturez au moins une page avant d\'assembler le PDF', 'warning');
        return;
    }
    const res = await fetch('/api/v1/scanner/assemble-pdf', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            file_name: (document.getElementById('scan-filename')?.value || '').trim(),
            source_type: 'camera',
            profile_code: document.getElementById('scan-profile')?.value || 'ctd_300dpi',
            pages_base64: sanadScannerPages.map(p => p.dataUrl),
            run_ocr: !!document.getElementById('scan-run-ocr')?.checked
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur assemblage PDF', 'error');
        return;
    }
    injectFileIntoTargetInput(data.pdf_base64, data.file_name, 'application/pdf');
    const routeMsg = data.detected_routing ? ` · Classement suggéré : ${data.detected_routing}` : '';
    showToast(`✅ ${data.file_name} (${data.page_count} p.) scellé SHA-256${data.ocr_applied ? ' + OCR' : ''}${routeMsg}`, 'success');
    closeSanadScannerModal();
}

async function refreshSanadHotFolder() {
    const box = document.getElementById('scan-hotfolder-list');
    if (!box) return;
    const res = await fetch('/api/v1/scanner/hot-folder');
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        box.innerHTML = `<span style="color:#dc2626;">${escapeHTML(data.error || 'Erreur lecture Hot Folder')}</span>`;
        return;
    }
    if (!data.configured) {
        box.innerHTML = `Aucun dossier surveillé configuré. Renseignez son chemin dans l'onglet <strong>⚙️ Paramètres &amp; OCR</strong>.`;
        return;
    }
    const files = data.files || [];
    if (files.length === 0) {
        box.innerHTML = `Dossier <code>${escapeHTML(data.path)}</code> vide — lancez un scan depuis votre copieur/scanner pour le voir apparaître ici.`;
        return;
    }
    box.innerHTML = files.map(f => `
        <div style="display:flex; justify-content:space-between; align-items:center; gap:8px; padding:6px 0; border-bottom:1px dashed var(--border-color); flex-wrap:wrap;">
            <span>📄 <strong>${escapeHTML(f.name)}</strong> <small style="color:var(--text-dim);">(${Math.round((f.size_bytes || 0) / 1024)} Ko)</small></span>
            <button type="button" class="btn-pill btn-primary" onclick="fetchSanadHotFolderFile('${encodeURIComponent(f.name)}')">📥 Importer &amp; Injecter</button>
        </div>
    `).join('');
}

async function fetchSanadHotFolderFile(encodedName) {
    const res = await fetch('/api/v1/scanner/hot-folder/fetch?name=' + encodedName);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur importation Hot Folder', 'error');
        return;
    }
    injectFileIntoTargetInput(data.file_base64, data.file_name, data.mime_type);
    showToast(`✅ ${data.file_name} importé & scellé SHA-256`, 'success');
    closeSanadScannerModal();
}

async function probeSanadESCL() {
    const box = document.getElementById('scan-escl-status');
    const host = (document.getElementById('scan-escl-test-host')?.value || '').trim();
    if (box) box.textContent = 'Test en cours…';
    const res = await fetch('/api/v1/scanner/escl/probe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ escl_host: host })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        if (box) box.innerHTML = `<span style="color:#dc2626;">❌ ${escapeHTML(data.error || 'Injoignable')}</span>`;
        return;
    }
    if (box) box.innerHTML = `<span style="color:#059669; font-weight:700;">✅ Scanner réseau eSCL joignable (HTTP ${data.http_status})</span>`;
}

async function checkSanadLocalUSBAgent() {
    const box = document.getElementById('scan-usb-agent-status');
    if (!box) return;
    const url = (sanadScannerConfig?.local_agent_url || 'http://127.0.0.1:9191').replace(/\/$/, '');
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 800);
    try {
        const resp = await fetch(url + '/health', { signal: ctrl.signal });
        clearTimeout(timer);
        if (resp.ok) {
            let devices = [];
            try {
                const devRes = await fetch(url + '/devices');
                if (devRes.ok) {
                    const devData = await devRes.json();
                    devices = devData.devices || [];
                }
            } catch (_) {}
            const optionsHtml = devices.length > 0
                ? devices.map(d => `<option value="${escapeHTML(d.id)}">${escapeHTML(d.name)}</option>`).join('')
                : `<option value="">Scanner WIA par défaut</option>`;
            box.innerHTML = `
                <div style="color:#059669; font-weight:700; margin-bottom:8px;">🟢 Agent Scanner USB détecté (${devices.length} scanner(s) WIA)</div>
                <div style="display:flex; flex-direction:column; gap:8px;">
                    <select id="scan-usb-device" style="width:100%; padding:8px;">${optionsHtml}</select>
                    <button type="button" id="btn-scan-usb-trigger" class="btn-pill btn-primary" onclick="triggerSanadUSBScan()">🖨️ Lancer le scan USB maintenant</button>
                </div>
            `;
            return;
        }
    } catch (_) {
        clearTimeout(timer);
    }
    box.innerHTML = `<span style="color:var(--text-dim);">⚪ Agent USB local (<code>sanad-scan-agent.exe</code>) non détecté sur ce poste.<br>Lancez <code>sanad-scan-agent.exe</code> sur votre PC Windows puis rouvrez cet onglet pour scanner en 1 clic.</span>`;
}

async function triggerSanadUSBScan() {
    const btn = document.getElementById('btn-scan-usb-trigger');
    const url = (sanadScannerConfig?.local_agent_url || 'http://127.0.0.1:9191').replace(/\/$/, '');
    const deviceId = document.getElementById('scan-usb-device')?.value || '';
    const profile = document.getElementById('scan-profile')?.value || 'ctd_300dpi';
    const colorMode = profile === 'quittance_nb_200dpi' ? 'bw' : 'color';
    const dpi = profile === 'quittance_nb_200dpi' ? 200 : 300;

    if (btn) {
        btn.disabled = true;
        btn.textContent = '⏳ Numérisation USB en cours…';
    }
    try {
        const res = await fetch(url + '/scan', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ device_id: deviceId, dpi, color_mode: colorMode })
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.data_url) {
            showToast(data.error || 'Échec numérisation USB WIA', 'error');
            return;
        }
        sanadScannerPages.push({ dataUrl: data.data_url });
        renderSanadScannerPages();
        switchSanadScannerTab('camera');
        showToast('✅ Page numérisée depuis le scanner USB ! Ajoutez d\'autres pages ou cliquez « Assembler PDF ».', 'success');
    } catch (e) {
        showToast('Erreur communication avec sanad-scan-agent.exe : ' + e.message, 'error');
    } finally {
        if (btn) {
            btn.disabled = false;
            btn.textContent = '🖨️ Lancer le scan USB maintenant';
        }
    }
}

async function saveSanadScannerConfig() {
    const res = await fetch('/api/v1/scanner/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            default_source: document.getElementById('scan-cfg-src')?.value || 'camera',
            escl_host: (document.getElementById('scan-cfg-escl')?.value || '').trim(),
            hot_folder_path: (document.getElementById('scan-cfg-hot')?.value || '').trim(),
            hot_folder_archive_mode: document.getElementById('scan-cfg-arch')?.value || 'move_processed',
            ocr_languages: (document.getElementById('scan-cfg-langs')?.value || 'fra+ara+eng').trim(),
            ocr_enabled: !!document.getElementById('scan-cfg-ocr')?.checked
        })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        showToast(data.error || 'Erreur enregistrement configuration scanner', 'error');
        return;
    }
    sanadScannerConfig = data;
    showToast('✅ Configuration Scanner & OCR enregistrée', 'success');
}

// Auto-attachement universel à tous les <input type="file"> existants et dynamiques
document.addEventListener('DOMContentLoaded', () => {
    attachSanadScannerButtons(document);
    const obs = new MutationObserver(muts => {
        for (const m of muts) {
            for (const n of m.addedNodes) {
                if (n.nodeType === 1) attachSanadScannerButtons(n);
            }
        }
    });
    obs.observe(document.body, { childList: true, subtree: true });
});

window.openSanadScannerModal = openSanadScannerModal;
window.closeSanadScannerModal = closeSanadScannerModal;
window.switchSanadScannerTab = switchSanadScannerTab;
window.startSanadScannerCamera = startSanadScannerCamera;
window.captureSanadScannerFrame = captureSanadScannerFrame;
window.addSanadScannerImageFile = addSanadScannerImageFile;
window.rotateSanadScannerPage = rotateSanadScannerPage;
window.removeSanadScannerPage = removeSanadScannerPage;
window.finalizeSanadScanPDF = finalizeSanadScanPDF;
window.refreshSanadHotFolder = refreshSanadHotFolder;
window.fetchSanadHotFolderFile = fetchSanadHotFolderFile;
window.probeSanadESCL = probeSanadESCL;
window.triggerSanadUSBScan = triggerSanadUSBScan;
window.saveSanadScannerConfig = saveSanadScannerConfig;

// Chisel Admin Console Client Application
(function () {
  const elements = {
    modeBadge: document.getElementById('modeBadge'),
    connBadge: document.getElementById('connBadge'),
    connBadgeText: document.getElementById('connBadgeText'),
    uptimeVal: document.getElementById('uptimeVal'),
    verVal: document.getElementById('verVal'),
    clientInfoBanner: document.getElementById('clientInfoBanner'),
    clientServerUrl: document.getElementById('clientServerUrl'),
    clientLatency: document.getElementById('clientLatency'),
    clientFingerprint: document.getElementById('clientFingerprint'),
    clientRetryGroup: document.getElementById('clientRetryGroup'),
    clientRetryInfo: document.getElementById('clientRetryInfo'),
    activeSessionsCount: document.getElementById('activeSessionsCount'),
    activeTunnelsCount: document.getElementById('activeTunnelsCount'),
    rateSentVal: document.getElementById('rateSentVal'),
    rateRecvVal: document.getElementById('rateRecvVal'),
    totalSentVal: document.getElementById('totalSentVal'),
    totalRecvVal: document.getElementById('totalRecvVal'),
    sparkSent: document.getElementById('sparkSent'),
    sparkRecv: document.getElementById('sparkRecv'),
    tabTunnelsCount: document.getElementById('tabTunnelsCount'),
    tabSessionsCount: document.getElementById('tabSessionsCount'),
    tabInspectorCount: document.getElementById('tabInspectorCount'),
    tunnelsBody: document.getElementById('tunnelsBody'),
    sessionsBody: document.getElementById('sessionsBody'),
    tunnelBadgeCount: document.getElementById('tunnelBadgeCount'),
    sessionBadgeCount: document.getElementById('sessionBadgeCount'),
    tunnelFilterInput: document.getElementById('tunnelFilterInput'),
    sessionFilterInput: document.getElementById('sessionFilterInput'),
    sessionsTabBtn: document.getElementById('sessionsTabBtn'),
    reconnectBtn: document.getElementById('reconnectBtn'),
    clearLogsBtn: document.getElementById('clearLogsBtn'),
    resumeScrollBtn: document.getElementById('resumeScrollBtn'),
    logFilterInput: document.getElementById('logFilterInput'),
    logsTerminal: document.getElementById('logsTerminal'),

    // HTTP Inspector elements
    reqSearchInput: document.getElementById('reqSearchInput'),
    reqMethodFilter: document.getElementById('reqMethodFilter'),
    reqUserFilter: document.getElementById('reqUserFilter'),
    reqRouteFilter: document.getElementById('reqRouteFilter'),
    toggleCaptureBtn: document.getElementById('toggleCaptureBtn'),
    captureBtnLabel: document.getElementById('captureBtnLabel'),
    fallbackSummaryBtn: document.getElementById('fallbackSummaryBtn'),
    refreshReqsBtn: document.getElementById('refreshReqsBtn'),
    clearReqsBtn: document.getElementById('clearReqsBtn'),
    requestsList: document.getElementById('requestsList'),
    detailEmptyState: document.getElementById('detailEmptyState'),
    detailContent: document.getElementById('detailContent'),
    detailMethod: document.getElementById('detailMethod'),
    detailPath: document.getElementById('detailPath'),
    detailStatusCode: document.getElementById('detailStatusCode'),
    detailReplayTag: document.getElementById('detailReplayTag'),
    detailUser: document.getElementById('detailUser'),
    detailHost: document.getElementById('detailHost'),
    detailTunnel: document.getElementById('detailTunnel'),
    detailTarget: document.getElementById('detailTarget'),
    detailDuration: document.getElementById('detailDuration'),
    detailTime: document.getElementById('detailTime'),
    detailErrorBanner: document.getElementById('detailErrorBanner'),
    detailErrorTitle: document.getElementById('detailErrorTitle'),
    detailErrorMsg: document.getElementById('detailErrorMsg'),
    replayBtn: document.getElementById('replayBtn'),
    editReplayBtn: document.getElementById('editReplayBtn'),
    addModbusOverrideBtn: document.getElementById('addModbusOverrideBtn'),
    configRouteFallbackBtn: document.getElementById('configRouteFallbackBtn'),
    reqSizeTag: document.getElementById('reqSizeTag'),
    respSizeTag: document.getElementById('respSizeTag'),
    reqHeadersTitle: document.getElementById('reqHeadersTitle'),
    respHeadersTitle: document.getElementById('respHeadersTitle'),
    reqBodyTitle: document.getElementById('reqBodyTitle'),
    respBodyTitle: document.getElementById('respBodyTitle'),
    reqHeadersTable: document.getElementById('reqHeadersTable'),
    respHeadersTable: document.getElementById('respHeadersTable'),
    reqParsedSection: document.getElementById('reqParsedSection'),
    respParsedSection: document.getElementById('respParsedSection'),
    reqParsedPre: document.getElementById('reqParsedPre'),
    respParsedPre: document.getElementById('respParsedPre'),
    copyReqParsedBtn: document.getElementById('copyReqParsedBtn'),
    copyRespParsedBtn: document.getElementById('copyRespParsedBtn'),
    reqBodyPre: document.getElementById('reqBodyPre'),
    respBodyPre: document.getElementById('respBodyPre'),
    reqTruncBadge: document.getElementById('reqTruncBadge'),
    respTruncBadge: document.getElementById('respTruncBadge'),
    reqBinBadge: document.getElementById('reqBinBadge'),
    respBinBadge: document.getElementById('respBinBadge'),
    reqPrettyBtn: document.getElementById('reqPrettyBtn'),
    respPrettyBtn: document.getElementById('respPrettyBtn'),
    copyReqBodyBtn: document.getElementById('copyReqBodyBtn'),
    copyRespBodyBtn: document.getElementById('copyRespBodyBtn'),

    // Dialogs & Toasts
    confirmDialog: document.getElementById('confirmDialog'),
    confirmTitle: document.getElementById('confirmTitle'),
    confirmMessage: document.getElementById('confirmMessage'),
    confirmCancelBtn: document.getElementById('confirmCancelBtn'),
    confirmOkBtn: document.getElementById('confirmOkBtn'),

    replayDialog: document.getElementById('replayDialog'),
    replayForm: document.getElementById('replayForm'),
    replayTargetDisplay: document.getElementById('replayTargetDisplay'),
    replayCloseBtn: document.getElementById('replayCloseBtn'),
    replayCancelBtn: document.getElementById('replayCancelBtn'),
    replaySendBtn: document.getElementById('replaySendBtn'),
    replayMethodInput: document.getElementById('replayMethodInput'),
    replayPathInput: document.getElementById('replayPathInput'),
    replayHeadersInput: document.getElementById('replayHeadersInput'),
    replayBodyInput: document.getElementById('replayBodyInput'),

    fallbackDialog: document.getElementById('fallbackDialog'),
    fallbackForm: document.getElementById('fallbackForm'),
    fbRouteDisplay: document.getElementById('fbRouteDisplay'),
    fbEnabledInput: document.getElementById('fbEnabledInput'),
    fbModeInput: document.getElementById('fbModeInput'),
    fbCustomFields: document.getElementById('fbCustomFields'),
    fbModbusValueInput: document.getElementById('fbModbusValueInput'),
    fbHttpStatusInput: document.getElementById('fbHttpStatusInput'),
    fbHttpContentTypeInput: document.getElementById('fbHttpContentTypeInput'),
    fbHttpBodyInput: document.getElementById('fbHttpBodyInput'),
    fbOverridesList: document.getElementById('fbOverridesList'),
    ovUnitInput: document.getElementById('ovUnitInput'),
    ovFcInput: document.getElementById('ovFcInput'),
    ovAddrInput: document.getElementById('ovAddrInput'),
    ovQtyInput: document.getElementById('ovQtyInput'),
    ovRegIndexInput: document.getElementById('ovRegIndexInput'),
    ovValueInput: document.getElementById('ovValueInput'),
    ovLabelInput: document.getElementById('ovLabelInput'),
    addOverrideRowBtn: document.getElementById('addOverrideRowBtn'),
    fbCloseBtn: document.getElementById('fbCloseBtn'),
    fbCancelBtn: document.getElementById('fbCancelBtn'),
    fbDeleteBtn: document.getElementById('fbDeleteBtn'),
    fbSaveBtn: document.getElementById('fbSaveBtn'),

    fallbackOverviewDialog: document.getElementById('fallbackOverviewDialog'),
    fbOverviewCloseBtn: document.getElementById('fbOverviewCloseBtn'),
    fbOverviewDoneBtn: document.getElementById('fbOverviewDoneBtn'),
    fbOverviewRulesCount: document.getElementById('fbOverviewRulesCount'),
    fbOverviewCacheCount: document.getElementById('fbOverviewCacheCount'),
    fbNewRouteInput: document.getElementById('fbNewRouteInput'),
    fbRouteSuggestions: document.getElementById('fbRouteSuggestions'),
    fbAddNewRuleBtn: document.getElementById('fbAddNewRuleBtn'),
    fbOverviewRulesList: document.getElementById('fbOverviewRulesList'),
    fbClearAllCacheBtn: document.getElementById('fbClearAllCacheBtn'),
    fbOverviewCacheList: document.getElementById('fbOverviewCacheList'),

    toastContainer: document.getElementById('toastContainer')
  };

  let currentMode = null;
  let lastStatusData = null;
  let activePanelId = 'panelTunnels';
  let followLogs = true;

  // Sparkline history (30 samples)
  const sentHistory = new Array(30).fill(0);
  const recvHistory = new Array(30).fill(0);

  // HTTP Inspector state
  let capturedList = [];
  let captureEnabled = true;
  let fallbackRules = {};
  let cachedResponsesCount = 0;
  let cachedEntriesList = [];
  let activeFallbackRoute = '';
  let editingOverrides = [];
  let selectedExchange = null;
  let reqPrettyMode = true;
  let respPrettyMode = true;
  let lastKnownCapturedCount = -1;
  let lastRenderedListKey = null;

  // Toast helper
  function showToast(message, type) {
    const toast = document.createElement('div');
    toast.className = 'toast' + (type ? ` toast-${type}` : '');
    toast.textContent = message;
    elements.toastContainer.appendChild(toast);
    setTimeout(() => {
      toast.remove();
    }, 3400);
  }

  // Native confirmation dialog helper
  function askConfirm(title, message, okLabel) {
    return new Promise((resolve) => {
      elements.confirmTitle.textContent = title;
      elements.confirmMessage.textContent = message;
      elements.confirmOkBtn.textContent = okLabel || 'Confirm';

      const cleanup = () => {
        elements.confirmDialog.removeEventListener('close', onClose);
        elements.confirmCancelBtn.removeEventListener('click', onCancel);
      };
      const onClose = () => {
        cleanup();
        resolve(elements.confirmDialog.returnValue === 'confirm');
      };
      const onCancel = () => {
        elements.confirmDialog.close('cancel');
      };

      elements.confirmDialog.addEventListener('close', onClose);
      elements.confirmCancelBtn.addEventListener('click', onCancel);
      elements.confirmOkBtn.value = 'confirm';
      elements.confirmDialog.showModal();
    });
  }

  // Tab switching
  document.querySelectorAll('.tab-btn').forEach(btn => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('.tab-btn').forEach(b => {
        b.classList.remove('active');
        b.setAttribute('aria-selected', 'false');
      });
      document.querySelectorAll('.tab-panel').forEach(p => p.classList.remove('active'));

      btn.classList.add('active');
      btn.setAttribute('aria-selected', 'true');
      const target = btn.getAttribute('data-target');
      activePanelId = target;
      const panel = document.getElementById(target);
      if (panel) panel.classList.add('active');

      if (target === 'panelInspector') {
        fetchRequests();
      }
    });
  });

  // Inspector Request/Response sub-tabs
  document.querySelectorAll('.subtab-btn').forEach(btn => {
    btn.addEventListener('click', () => {
      const sub = btn.getAttribute('data-subtab');
      setActiveSubtab(sub);
    });
  });

  function setActiveSubtab(sub) {
    document.querySelectorAll('.subtab-btn').forEach(b => {
      const isMatch = b.getAttribute('data-subtab') === sub;
      b.classList.toggle('active', isMatch);
      b.setAttribute('aria-selected', isMatch ? 'true' : 'false');
    });
    document.getElementById('subpaneReq').classList.toggle('active', sub === 'req');
    document.getElementById('subpaneResp').classList.toggle('active', sub === 'resp');
  }

  // Live filter listeners
  elements.tunnelFilterInput.addEventListener('input', () => {
    if (lastStatusData) renderTunnels(lastStatusData);
  });
  elements.sessionFilterInput.addEventListener('input', () => {
    if (lastStatusData) renderSessions(lastStatusData);
  });
  elements.logFilterInput.addEventListener('input', applyLogFilter);
  elements.reqSearchInput.addEventListener('input', renderRequestsList);
  elements.reqMethodFilter.addEventListener('change', renderRequestsList);
  elements.reqUserFilter.addEventListener('change', renderRequestsList);
  elements.reqRouteFilter.addEventListener('change', renderRequestsList);

  // Logs auto-scroll handling
  elements.logsTerminal.addEventListener('scroll', () => {
    const el = elements.logsTerminal;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 28;
    followLogs = atBottom;
    elements.resumeScrollBtn.style.display = atBottom ? 'none' : 'inline-flex';
  });

  elements.resumeScrollBtn.addEventListener('click', () => {
    followLogs = true;
    elements.logsTerminal.scrollTop = elements.logsTerminal.scrollHeight;
    elements.resumeScrollBtn.style.display = 'none';
  });

  elements.clearLogsBtn.addEventListener('click', () => {
    elements.logsTerminal.innerHTML = '';
  });

  // Reconnect trigger button (Client mode)
  elements.reconnectBtn.addEventListener('click', async () => {
    try {
      elements.reconnectBtn.disabled = true;
      const res = await fetch('/api/v1/reconnect', { method: 'POST' });
      if (res.ok) {
        appendLog('Manual reconnect triggered by operator');
        showToast('Reconnect triggered', 'success');
      } else {
        const txt = await res.text();
        appendLog(`Reconnect failed: ${txt || res.statusText}`);
        showToast(`Reconnect failed: ${txt || res.statusText}`, 'error');
      }
    } catch (e) {
      appendLog('Failed to trigger reconnect: ' + e);
      showToast('Failed to trigger reconnect', 'error');
    } finally {
      setTimeout(() => { elements.reconnectBtn.disabled = false; }, 1800);
    }
  });

  // Formatting Helpers
  function formatBytes(bytes) {
    if (!bytes || bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
  }

  function formatDuration(sec) {
    if (!sec || sec < 0) sec = 0;
    if (sec < 60) return sec + 's';
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    if (m < 60) return `${m}m ${s}s`;
    const h = Math.floor(m / 60);
    const remM = m % 60;
    return `${h}h ${remM}m`;
  }

  function escapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function renderUserPill(user, small) {
    if (!user || user === '-') {
      return '<span class="user-empty">-</span>';
    }
    return `<span class="user-pill${small ? ' user-pill-sm' : ''}">${escapeHtml(user)}</span>`;
  }

  function renderSparkline(svgEl, values, strokeColor, fillColor) {
    const max = Math.max(...values, 1);
    const w = 100;
    const h = 32;
    const step = w / (values.length - 1);
    const pts = values.map((v, idx) => {
      const x = (idx * step).toFixed(1);
      const y = (h - 2 - (v / max) * (h - 6)).toFixed(1);
      return `${x},${y}`;
    });
    const linePath = 'M' + pts.join(' L');
    const areaPath = `${linePath} L${w},${h} L0,${h} Z`;
    svgEl.innerHTML =
      `<path d="${areaPath}" fill="${fillColor}" />` +
      `<path d="${linePath}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" />`;
  }

  // Logs rendering
  function appendLog(msg) {
    const entry = document.createElement('div');
    let lineText = msg;
    let tsPart = '';
    let bodyPart = msg;

    const match = /^(\[\d{2}:\d{2}:\d{2}\])\s*(.*)$/.exec(msg);
    if (match) {
      tsPart = match[1];
      bodyPart = match[2];
    } else {
      const time = new Date().toTimeString().split(' ')[0];
      tsPart = `[${time}]`;
      lineText = `${tsPart} ${msg}`;
    }

    const lower = bodyPart.toLowerCase();
    let cls = 'log-entry';
    if (lower.includes('error') || lower.includes('failed') || lower.includes('denied') || lower.includes('panic')) {
      cls += ' log-err';
    } else if (lower.includes('warn') || lower.includes('timeout') || lower.includes('retry') || lower.includes('reconnect')) {
      cls += ' log-warn';
    } else if (lower.includes('connected') || lower.includes('opened') || lower.includes('listening')) {
      cls += ' log-ok';
    }

    entry.className = cls;
    entry.dataset.raw = lineText.toLowerCase();

    const tsSpan = document.createElement('span');
    tsSpan.className = 'log-ts';
    tsSpan.textContent = tsPart;
    entry.appendChild(tsSpan);
    entry.appendChild(document.createTextNode(bodyPart));

    const q = elements.logFilterInput.value.trim().toLowerCase();
    if (q && !entry.dataset.raw.includes(q)) {
      entry.classList.add('hidden-log');
    }

    elements.logsTerminal.appendChild(entry);
    while (elements.logsTerminal.children.length > 300) {
      elements.logsTerminal.removeChild(elements.logsTerminal.firstChild);
    }
    if (followLogs) {
      elements.logsTerminal.scrollTop = elements.logsTerminal.scrollHeight;
    }
  }

  function applyLogFilter() {
    const q = elements.logFilterInput.value.trim().toLowerCase();
    elements.logsTerminal.querySelectorAll('.log-entry').forEach(el => {
      const text = (el.dataset.raw || el.textContent || '').toLowerCase();
      el.classList.toggle('hidden-log', Boolean(q && !text.includes(q)));
    });
  }

  // Fetch full system status
  async function fetchStatus() {
    try {
      const res = await fetch('/api/v1/status');
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      lastStatusData = data;
      renderStatus(data);
    } catch (err) {
      elements.connBadgeText.textContent = 'OFFLINE';
      elements.connBadge.className = 'badge badge-status disconnected';
    }
  }

  function renderStatus(data) {
    if (currentMode !== data.mode) {
      currentMode = data.mode;
      elements.modeBadge.textContent = 'MODE: ' + data.mode.toUpperCase();
      if (data.mode === 'client') {
        elements.sessionsTabBtn.style.display = 'none';
        elements.reconnectBtn.style.display = 'inline-flex';
        elements.clientInfoBanner.style.display = 'grid';
      } else {
        elements.sessionsTabBtn.style.display = 'inline-flex';
        elements.reconnectBtn.style.display = 'none';
        elements.clientInfoBanner.style.display = 'none';
      }
    }

    elements.uptimeVal.textContent = formatDuration(data.uptimeSeconds);
    elements.verVal.textContent = data.version || '-';

    if (data.mode === 'server') {
      elements.connBadgeText.textContent = 'LISTENING';
      elements.connBadge.className = 'badge badge-status';
    } else if (data.client) {
      const state = (data.client.connectionState || 'unknown').toUpperCase();
      elements.connBadgeText.textContent = state;
      if (state === 'CONNECTED') {
        elements.connBadge.className = 'badge badge-status';
      } else if (state === 'CONNECTING') {
        elements.connBadge.className = 'badge badge-status connecting';
      } else {
        elements.connBadge.className = 'badge badge-status disconnected';
      }

      elements.clientServerUrl.textContent = data.client.serverUrl || '-';
      elements.clientLatency.textContent = data.client.latency || '-';
      elements.clientFingerprint.textContent = data.client.fingerprint || 'Disabled';
      if (data.client.retryAttempt > 0 && state !== 'CONNECTED') {
        elements.clientRetryGroup.style.display = 'flex';
        const nextSec = Math.round((data.client.nextRetryIn || 0) / 1e9);
        elements.clientRetryInfo.textContent = `#${data.client.retryAttempt} (next in ${nextSec}s)`;
      } else {
        elements.clientRetryGroup.style.display = 'none';
      }
    }

    // Counters & Sparklines
    elements.activeSessionsCount.textContent = data.activeSessions || 0;
    elements.activeTunnelsCount.textContent = data.activeTunnels || 0;
    elements.rateSentVal.textContent = formatBytes(data.rateSentSec) + '/s';
    elements.rateRecvVal.textContent = formatBytes(data.rateRecvSec) + '/s';
    elements.totalSentVal.textContent = formatBytes(data.totalBytesSent);
    elements.totalRecvVal.textContent = formatBytes(data.totalBytesRecv);

    sentHistory.push(data.rateSentSec || 0);
    if (sentHistory.length > 30) sentHistory.shift();
    recvHistory.push(data.rateRecvSec || 0);
    if (recvHistory.length > 30) recvHistory.shift();

    renderSparkline(elements.sparkSent, sentHistory, '#10b981', 'rgba(16, 185, 129, 0.16)');
    renderSparkline(elements.sparkRecv, recvHistory, '#818cf8', 'rgba(99, 102, 241, 0.16)');

    const reqCount = data.capturedRequests || 0;
    elements.tabInspectorCount.textContent = reqCount;

    if (activePanelId === 'panelInspector' || reqCount !== lastKnownCapturedCount) {
      lastKnownCapturedCount = reqCount;
      if (activePanelId === 'panelInspector') {
        fetchRequests();
      }
    }

    renderTunnels(data);
    renderSessions(data);
  }

  function renderTunnels(data) {
    let tunnels = [];
    if (data.mode === 'server' && data.server) {
      tunnels = data.server.tunnels || [];
    } else if (data.mode === 'client' && data.client) {
      tunnels = data.client.tunnels || [];
    }

    elements.tabTunnelsCount.textContent = tunnels.length;
    elements.tunnelBadgeCount.textContent = `${tunnels.length} Active`;

    const query = elements.tunnelFilterInput.value.trim().toLowerCase();
    const filtered = query
      ? tunnels.filter(t =>
          (t.type || '').toLowerCase().includes(query) ||
          (t.user || '').toLowerCase().includes(query) ||
          (t.local || '').toLowerCase().includes(query) ||
          (t.remote || '').toLowerCase().includes(query) ||
          (t.protocol || '').toLowerCase().includes(query)
        )
      : tunnels;

    if (filtered.length === 0) {
      const msg = tunnels.length === 0 ? 'No active tunnels configured' : 'No matching tunnels found';
      elements.tunnelsBody.innerHTML = `<tr><td colspan="8" class="empty-state">${msg}</td></tr>`;
      return;
    }

    elements.tunnelsBody.innerHTML = filtered.map(t => {
      let typeClass = 'type-forward';
      if (t.type === 'reverse') typeClass = 'type-reverse';
      if (t.type === 'socks') typeClass = 'type-socks';

      const routeKey = t.route || t.id;
      const fb = t.fallback || fallbackRules[routeKey];
      const fbOn = Boolean(fb && fb.enabled);
      let fbLabel = 'OFF';
      if (fbOn) {
        if (fb.mode === 'zero') fbLabel = 'ON · 0';
        else if (fb.mode === 'custom') fbLabel = `ON · ${fb.modbusValue || 'CUSTOM'}`;
        else fbLabel = 'ON · CACHE';
        const ovLen = Array.isArray(fb.modbusOverrides) ? fb.modbusOverrides.length : 0;
        if (ovLen > 0) fbLabel += ` +${ovLen}`;
      }

      return `
        <tr>
          <td><span class="type-pill ${typeClass}">${escapeHtml(t.type)}</span></td>
          <td>${renderUserPill(t.user)}</td>
          <td><span class="mono">${escapeHtml((t.protocol || 'tcp').toUpperCase())}</span></td>
          <td><strong class="mono">${escapeHtml(t.local || '-')}</strong></td>
          <td><span class="mono">${escapeHtml(t.remote || '-')}</span></td>
          <td><span class="mono tabular">${t.activeConns || 0}</span></td>
          <td><span class="mono tabular">${formatBytes(t.bytesSent)} / ${formatBytes(t.bytesRecv)}</span></td>
          <td>
            <button type="button" class="fallback-pill${fbOn ? ' is-on' : ''}" data-fb-route="${escapeHtml(routeKey)}" title="Configure offline fallback for ${escapeHtml(routeKey)}">
              ${escapeHtml(fbLabel)}
            </button>
          </td>
        </tr>
      `;
    }).join('');

    elements.tunnelsBody.querySelectorAll('[data-fb-route]').forEach(btn => {
      btn.addEventListener('click', () => {
        const route = btn.getAttribute('data-fb-route');
        const tunnel = tunnels.find(x => (x.route || x.id) === route);
        openFallbackDialog(route, (tunnel && tunnel.fallback) || fallbackRules[route]);
      });
    });
  }

  function renderSessions(data) {
    if (data.mode !== 'server' || !data.server) return;
    const sessions = (data.server.sessions || []).slice().sort((a, b) => a.id - b.id);
    elements.tabSessionsCount.textContent = sessions.length;
    elements.sessionBadgeCount.textContent = `${sessions.length} Connected`;

    const query = elements.sessionFilterInput.value.trim().toLowerCase();
    const filtered = query
      ? sessions.filter(s =>
          String(s.id).includes(query) ||
          (s.remoteAddr || '').toLowerCase().includes(query) ||
          (s.user || '').toLowerCase().includes(query) ||
          (s.remotes || []).join(' ').toLowerCase().includes(query)
        )
      : sessions;

    if (filtered.length === 0) {
      const msg = sessions.length === 0 ? 'No active client sessions' : 'No matching sessions found';
      elements.sessionsBody.innerHTML = `<tr><td colspan="7" class="empty-state">${msg}</td></tr>`;
      return;
    }

    elements.sessionsBody.innerHTML = filtered.map(s => {
      const dur = formatDuration(Math.floor((Date.now() - new Date(s.connectedAt).getTime()) / 1000));
      const remotesStr = (s.remotes && s.remotes.length) ? s.remotes.join(', ') : '-';
      return `
        <tr>
          <td><span class="mono tabular">#${s.id}</span></td>
          <td><strong class="mono">${escapeHtml(s.remoteAddr)}</strong></td>
          <td>${renderUserPill(s.user)}</td>
          <td><span class="tabular">${dur}</span></td>
          <td><span class="mono">${escapeHtml(remotesStr)}</span></td>
          <td><span class="mono tabular">${formatBytes(s.bytesSent)} / ${formatBytes(s.bytesRecv)}</span></td>
          <td>
            <button class="btn btn-danger btn-sm" type="button" onclick="window.disconnectSession(${s.id})">
              Disconnect
            </button>
          </td>
        </tr>
      `;
    }).join('');
  }

  window.disconnectSession = async function (id) {
    const ok = await askConfirm(
      `Disconnect Session #${id}`,
      `This will immediately close session #${id} and tear down all active tunnels attached to it.`,
      'Disconnect'
    );
    if (!ok) return;

    try {
      const res = await fetch(`/api/v1/sessions/${id}`, { method: 'DELETE' });
      if (res.ok) {
        appendLog(`Disconnected session #${id}`);
        showToast(`Session #${id} disconnected`, 'success');
        fetchStatus();
      } else {
        const txt = await res.text();
        showToast(`Failed to disconnect: ${txt || res.statusText}`, 'error');
      }
    } catch (e) {
      showToast('Failed to disconnect: ' + e, 'error');
    }
  };

  // ---------------- HTTP Inspector & Replay ----------------

  async function fetchRequests() {
    try {
      const res = await fetch('/api/v1/requests');
      if (!res.ok) return;
      const data = await res.json();
      captureEnabled = Boolean(data.capturing);
      fallbackRules = data.fallbackRules || {};
      cachedResponsesCount = data.cachedResponses || 0;
      capturedList = data.requests || [];
      updateCaptureButton();
      updateFallbackSummary();
      syncInspectorFilterOptions();
      elements.tabInspectorCount.textContent = capturedList.length;
      renderRequestsList();
    } catch (_) {
      // ignore transient poll errors
    }
  }

  function syncInspectorFilterOptions() {
    const users = new Set();
    const routes = new Set();
    for (const item of capturedList) {
      if (item.user) users.add(item.user);
      if (item.tunnel) routes.add(item.tunnel);
    }
    const tunnels = (lastStatusData && (
      (lastStatusData.server && lastStatusData.server.tunnels) ||
      (lastStatusData.client && lastStatusData.client.tunnels)
    )) || [];
    for (const t of tunnels) {
      if (t.user) users.add(t.user);
      if (t.route || t.id) routes.add(t.route || t.id);
    }

    const syncSelect = (sel, allLabel, values) => {
      const prev = sel.value;
      const sorted = Array.from(values).sort((a, b) => a.localeCompare(b));
      const desired = ['', ...sorted];
      const current = Array.from(sel.options).map(o => o.value);
      if (current.length === desired.length && current.every((v, i) => v === desired[i])) {
        return;
      }
      sel.innerHTML = `<option value="">${escapeHtml(allLabel)}</option>` +
        sorted.map(v => `<option value="${escapeHtml(v)}">${escapeHtml(v)}</option>`).join('');
      if (prev && sorted.includes(prev)) {
        sel.value = prev;
      } else if (prev !== '') {
        sel.value = '';
      }
    };

    syncSelect(elements.reqUserFilter, 'All Users', users);
    syncSelect(elements.reqRouteFilter, 'All Routes', routes);
  }

  function updateCaptureButton() {
    elements.toggleCaptureBtn.classList.toggle('active', captureEnabled);
    elements.captureBtnLabel.textContent = captureEnabled ? 'Capturing' : 'Paused';
  }

  function updateFallbackSummary() {
    const activeCount = Object.values(fallbackRules).filter(r => r && r.enabled).length;
    elements.fallbackSummaryBtn.textContent = `Fallback Rules: ${activeCount} \u00b7 Cached: ${cachedResponsesCount}`;
    elements.fallbackSummaryBtn.classList.toggle('has-rules', activeCount > 0 || cachedResponsesCount > 0);
  }

  async function refreshFallbackOverviewData() {
    try {
      const res = await fetch('/api/v1/fallback/rules');
      if (!res.ok) return;
      const data = await res.json();
      fallbackRules = data.rules || {};
      cachedResponsesCount = data.cachedResponses || 0;
      cachedEntriesList = data.cachedEntries || [];
      updateFallbackSummary();
      renderFallbackOverview();
    } catch (_) {
      // ignore
    }
  }

  function renderFallbackOverview() {
    const routeSuggestions = new Set(Object.keys(fallbackRules));
    for (const c of cachedEntriesList) {
      if (c.route) routeSuggestions.add(c.route);
    }
    const tunnels = (lastStatusData && (
      (lastStatusData.server && lastStatusData.server.tunnels) ||
      (lastStatusData.client && lastStatusData.client.tunnels)
    )) || [];
    for (const t of tunnels) {
      if (t.route || t.id) routeSuggestions.add(t.route || t.id);
    }
    elements.fbRouteSuggestions.innerHTML = Array.from(routeSuggestions)
      .sort((a, b) => a.localeCompare(b))
      .map(r => `<option value="${escapeHtml(r)}">`)
      .join('');

    const ruleEntries = Object.values(fallbackRules).sort((a, b) => (a.route || '').localeCompare(b.route || ''));
    elements.fbOverviewRulesCount.textContent = ruleEntries.length;
    if (ruleEntries.length === 0) {
      elements.fbOverviewRulesList.innerHTML = '<div class="override-empty">No route fallback rules configured yet. Enter a route above to add one.</div>';
    } else {
      elements.fbOverviewRulesList.innerHTML = ruleEntries.map(r => {
        const ovCount = Array.isArray(r.modbusOverrides) ? r.modbusOverrides.length : 0;
        const ovBadge = ovCount > 0 ? `<span class="cached-tag">${ovCount} Override${ovCount > 1 ? 's' : ''}</span>` : '';
        const modeTxt = r.mode === 'custom' ? `custom: ${r.modbusValue || 'HTTP'}` : (r.mode || 'last_valid');
        return `
          <div class="overview-row">
            <div class="overview-row-main">
              <div class="overview-row-top">
                <span class="fallback-pill ${r.enabled ? 'is-on' : ''}">${r.enabled ? 'ON' : 'OFF'}</span>
                <strong class="mono">${escapeHtml(r.route)}</strong>
                ${ovBadge}
              </div>
              <div class="overview-row-sub">Mode: <span class="mono">${escapeHtml(modeTxt)}</span></div>
            </div>
            <div class="overview-row-actions">
              <button type="button" class="btn btn-xs" data-ov-edit-rule="${escapeHtml(r.route)}">Edit</button>
              <button type="button" class="btn btn-xs btn-danger" data-ov-del-rule="${escapeHtml(r.route)}">Remove</button>
            </div>
          </div>
        `;
      }).join('');

      elements.fbOverviewRulesList.querySelectorAll('[data-ov-edit-rule]').forEach(btn => {
        btn.addEventListener('click', () => {
          const route = btn.getAttribute('data-ov-edit-rule');
          openFallbackDialog(route, fallbackRules[route]);
        });
      });
      elements.fbOverviewRulesList.querySelectorAll('[data-ov-del-rule]').forEach(btn => {
        btn.addEventListener('click', async () => {
          const route = btn.getAttribute('data-ov-del-rule');
          try {
            const res = await fetch(`/api/v1/fallback/rules?route=${encodeURIComponent(route)}`, { method: 'DELETE' });
            if (res.ok) {
              delete fallbackRules[route];
              showToast(`Removed fallback rule for ${route}`, 'success');
              fetchStatus();
              await refreshFallbackOverviewData();
            }
          } catch (_) {
            showToast('Failed to remove rule', 'error');
          }
        });
      });
    }

    elements.fbOverviewCacheCount.textContent = cachedEntriesList.length;
    if (cachedEntriesList.length === 0) {
      elements.fbOverviewCacheList.innerHTML = '<div class="override-empty">No responses cached yet. Live HTTP and Modbus responses are cached automatically.</div>';
    } else {
      elements.fbOverviewCacheList.innerHTML = cachedEntriesList.map(c => {
        const ts = c.updatedAt ? new Date(c.updatedAt).toLocaleTimeString() : '-';
        const protoUpper = (c.protocol || 'tcp').toUpperCase();
        return `
          <div class="overview-row">
            <div class="overview-row-main">
              <div class="overview-row-top">
                <span class="method-pill method-${escapeHtml(protoUpper)}">${escapeHtml(protoUpper)}</span>
                <strong class="mono">${escapeHtml(c.route || '-')}</strong>
                <span class="tabular" style="color: var(--text-muted); font-size: 0.7rem;">${formatBytes(c.size)} &middot; ${ts}</span>
              </div>
              <div class="overview-row-sub mono" title="${escapeHtml(c.summary)}">${escapeHtml(c.summary || c.key)}</div>
            </div>
            <div class="overview-row-actions">
              ${c.route ? `<button type="button" class="btn btn-xs" data-ov-cache-rule="${escapeHtml(c.route)}">Rule</button>` : ''}
              <button type="button" class="btn btn-xs btn-danger" data-ov-del-cache="${escapeHtml(c.key)}">Remove</button>
            </div>
          </div>
        `;
      }).join('');

      elements.fbOverviewCacheList.querySelectorAll('[data-ov-cache-rule]').forEach(btn => {
        btn.addEventListener('click', () => {
          const route = btn.getAttribute('data-ov-cache-rule');
          openFallbackDialog(route, fallbackRules[route]);
        });
      });
      elements.fbOverviewCacheList.querySelectorAll('[data-ov-del-cache]').forEach(btn => {
        btn.addEventListener('click', async () => {
          const key = btn.getAttribute('data-ov-del-cache');
          try {
            const res = await fetch(`/api/v1/requests/fallback?key=${encodeURIComponent(key)}`, { method: 'DELETE' });
            if (res.ok) {
              showToast('Cached entry removed', 'success');
              await refreshFallbackOverviewData();
            }
          } catch (_) {
            showToast('Failed to remove cached entry', 'error');
          }
        });
      });
    }
  }

  elements.fallbackSummaryBtn.addEventListener('click', async () => {
    await refreshFallbackOverviewData();
    elements.fallbackOverviewDialog.showModal();
  });
  elements.fbOverviewCloseBtn.addEventListener('click', () => elements.fallbackOverviewDialog.close());
  elements.fbOverviewDoneBtn.addEventListener('click', () => elements.fallbackOverviewDialog.close());

  elements.fbAddNewRuleBtn.addEventListener('click', () => {
    const route = elements.fbNewRouteInput.value.trim();
    if (!route) {
      showToast('Enter or pick a route first', 'error');
      return;
    }
    elements.fbNewRouteInput.value = '';
    openFallbackDialog(route, fallbackRules[route]);
  });

  elements.fbClearAllCacheBtn.addEventListener('click', async () => {
    try {
      const res = await fetch('/api/v1/requests/fallback', { method: 'DELETE' });
      if (res.ok) {
        showToast('All cached fallback responses cleared', 'success');
        await refreshFallbackOverviewData();
      }
    } catch (_) {
      showToast('Failed to clear fallback cache', 'error');
    }
  });

  function updateFallbackModalVisibility() {
    elements.fbCustomFields.style.display = elements.fbModeInput.value === 'custom' ? 'flex' : 'none';
  }

  function renderEditingOverrides() {
    if (!editingOverrides.length) {
      elements.fbOverridesList.innerHTML = '<div class="override-empty">No register-specific overrides configured.</div>';
      return;
    }
    elements.fbOverridesList.innerHTML = editingOverrides.map((ov, idx) => {
      const unitTxt = ov.unitId < 0 ? 'Unit *' : `Unit ${ov.unitId}`;
      const fcTxt = ov.functionCode > 0 ? `FC${String(ov.functionCode).padStart(2, '0')}` : 'Any FC';
      const qtyTxt = ov.quantity > 0 ? ` (x${ov.quantity})` : '';
      const regIdxTxt = typeof ov.regIndex === 'number' ? `<span class="cached-tag">Reg[${ov.regIndex}]</span>` : '';
      const labelTxt = ov.label ? `<span class="override-row-label">${escapeHtml(ov.label)}</span>` : '';
      return `
        <div class="override-row">
          <div class="override-row-meta">
            <span class="type-pill type-reverse">${escapeHtml(unitTxt)} &middot; ${escapeHtml(fcTxt)}</span>
            <strong class="mono">@${ov.address}${escapeHtml(qtyTxt)}</strong>
            ${regIdxTxt}
            <span>&rarr;</span>
            <code class="mono">${escapeHtml(ov.value)}</code>
            ${labelTxt}
          </div>
          <button type="button" class="btn btn-xs btn-danger" data-rm-ov="${idx}">Remove</button>
        </div>
      `;
    }).join('');

    elements.fbOverridesList.querySelectorAll('[data-rm-ov]').forEach(btn => {
      btn.addEventListener('click', () => {
        const idx = Number(btn.getAttribute('data-rm-ov'));
        editingOverrides.splice(idx, 1);
        renderEditingOverrides();
      });
    });
  }

  function openFallbackDialog(route, existingRule, prefillOverride) {
    activeFallbackRoute = route;
    elements.fbRouteDisplay.textContent = `Route: ${route}`;
    const rule = existingRule || fallbackRules[route];
    elements.fbEnabledInput.checked = rule ? Boolean(rule.enabled) : true;
    elements.fbModeInput.value = (rule && rule.mode) || 'last_valid';
    elements.fbModbusValueInput.value = (rule && rule.modbusValue) || '0';
    elements.fbHttpStatusInput.value = (rule && rule.httpStatusCode) || 200;
    elements.fbHttpContentTypeInput.value = (rule && rule.httpContentType) || 'application/json';
    elements.fbHttpBodyInput.value = (rule && rule.httpBody) || '{"value":0}';
    elements.fbDeleteBtn.style.display = rule ? 'inline-flex' : 'none';

    editingOverrides = (rule && Array.isArray(rule.modbusOverrides))
      ? rule.modbusOverrides.map(o => ({ ...o }))
      : [];
    renderEditingOverrides();

    elements.ovUnitInput.value = prefillOverride ? String(prefillOverride.unitId) : '1';
    elements.ovFcInput.value = prefillOverride ? String(prefillOverride.functionCode) : '3';
    elements.ovAddrInput.value = prefillOverride ? String(prefillOverride.address) : '';
    elements.ovQtyInput.value = prefillOverride ? String(prefillOverride.quantity || 0) : '0';
    elements.ovRegIndexInput.value = (prefillOverride && typeof prefillOverride.regIndex === 'number') ? String(prefillOverride.regIndex) : '';
    elements.ovValueInput.value = (prefillOverride && prefillOverride.value) || '0';
    elements.ovLabelInput.value = (prefillOverride && prefillOverride.label) || '';

    updateFallbackModalVisibility();
    elements.fallbackDialog.showModal();
  }

  elements.addOverrideRowBtn.addEventListener('click', () => {
    const addrRaw = elements.ovAddrInput.value.trim();
    if (addrRaw === '') {
      showToast('Please enter a Start Register address', 'error');
      return;
    }
    const addr = Number(addrRaw);
    if (!Number.isInteger(addr) || addr < 0 || addr > 65535) {
      showToast('Register address must be 0..65535', 'error');
      return;
    }
    const unitId = Number(elements.ovUnitInput.value);
    const functionCode = Number(elements.ovFcInput.value);
    const quantity = Math.max(0, Number(elements.ovQtyInput.value) || 0);
    const regIdxRaw = elements.ovRegIndexInput.value.trim();
    let regIndex;
    if (regIdxRaw !== '') {
      const parsedIdx = Number(regIdxRaw);
      if (!Number.isInteger(parsedIdx) || parsedIdx < 0 || parsedIdx > 124) {
        showToast('Reg Index must be 0..124', 'error');
        return;
      }
      regIndex = parsedIdx;
    }
    const value = elements.ovValueInput.value.trim() || '0';
    const label = elements.ovLabelInput.value.trim();

    const existingIdx = editingOverrides.findIndex(o =>
      o.unitId === unitId &&
      o.functionCode === functionCode &&
      o.address === addr &&
      (o.quantity || 0) === quantity &&
      (typeof o.regIndex === 'number' ? o.regIndex : null) === (typeof regIndex === 'number' ? regIndex : null)
    );
    const entry = { unitId, functionCode, address: addr, quantity, value, label };
    if (typeof regIndex === 'number') {
      entry.regIndex = regIndex;
    }
    if (existingIdx >= 0) {
      editingOverrides[existingIdx] = entry;
    } else {
      editingOverrides.push(entry);
    }
    renderEditingOverrides();
    elements.ovRegIndexInput.value = '';
    elements.ovLabelInput.value = '';
  });

  elements.fbModeInput.addEventListener('change', updateFallbackModalVisibility);
  elements.fbCloseBtn.addEventListener('click', () => elements.fallbackDialog.close());
  elements.fbCancelBtn.addEventListener('click', () => elements.fallbackDialog.close());

  elements.fbDeleteBtn.addEventListener('click', async () => {
    if (!activeFallbackRoute) return;
    try {
      const res = await fetch(`/api/v1/fallback/rules?route=${encodeURIComponent(activeFallbackRoute)}`, {
        method: 'DELETE'
      });
      if (res.ok) {
        delete fallbackRules[activeFallbackRoute];
        elements.fallbackDialog.close();
        updateFallbackSummary();
        fetchStatus();
        if (elements.fallbackOverviewDialog.open) {
          refreshFallbackOverviewData();
        }
        showToast(`Fallback rule removed for ${activeFallbackRoute}`, 'success');
      }
    } catch (_) {
      showToast('Failed to remove fallback rule', 'error');
    }
  });

  elements.fallbackForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!activeFallbackRoute) return;

    const payload = {
      route: activeFallbackRoute,
      enabled: elements.fbEnabledInput.checked,
      mode: elements.fbModeInput.value,
      modbusValue: elements.fbModbusValueInput.value.trim(),
      modbusOverrides: editingOverrides,
      httpStatusCode: Number(elements.fbHttpStatusInput.value) || 200,
      httpContentType: elements.fbHttpContentTypeInput.value.trim() || 'application/json',
      httpBody: elements.fbHttpBodyInput.value
    };

    try {
      elements.fbSaveBtn.disabled = true;
      const res = await fetch('/api/v1/fallback/rules', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      if (!res.ok) {
        const msg = await res.text();
        showToast(msg || 'Failed to save fallback rule', 'error');
        return;
      }
      const saved = await res.json();
      fallbackRules[saved.route] = saved;
      elements.fallbackDialog.close();
      updateFallbackSummary();
      fetchStatus();
      if (elements.fallbackOverviewDialog.open) {
        refreshFallbackOverviewData();
      }
      showToast(`Fallback ${saved.enabled ? 'enabled' : 'disabled'} (${saved.mode}) for ${saved.route}`, 'success');
    } catch (_) {
      showToast('Failed to save fallback rule', 'error');
    } finally {
      elements.fbSaveBtn.disabled = false;
    }
  });

  function extractModbusPrefill(ex) {
    if (!ex || ex.protocol !== 'modbus') return null;
    const hexTokens = (ex.reqBody || '').trim().split(/\s+/).filter(Boolean);
    if (hexTokens.length >= 12) {
      const b = hexTokens.map(h => parseInt(h, 16));
      if (b.every(v => !Number.isNaN(v))) {
        return {
          unitId: b[6],
          functionCode: b[7],
          address: (b[8] << 8) | b[9],
          quantity: (b[10] << 8) | b[11],
          value: '0'
        };
      }
    }
    return null;
  }

  elements.addModbusOverrideBtn.addEventListener('click', () => {
    if (!selectedExchange || !selectedExchange.tunnel) return;
    openFallbackDialog(
      selectedExchange.tunnel,
      fallbackRules[selectedExchange.tunnel],
      extractModbusPrefill(selectedExchange)
    );
  });

  elements.configRouteFallbackBtn.addEventListener('click', () => {
    if (!selectedExchange || !selectedExchange.tunnel) return;
    openFallbackDialog(selectedExchange.tunnel, fallbackRules[selectedExchange.tunnel]);
  });

  elements.toggleCaptureBtn.addEventListener('click', async () => {
    try {
      const next = !captureEnabled;
      const res = await fetch('/api/v1/requests/capture', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: next })
      });
      if (res.ok) {
        captureEnabled = next;
        updateCaptureButton();
        showToast(next ? 'HTTP capture resumed' : 'HTTP capture paused', 'success');
      }
    } catch (e) {
      showToast('Failed to toggle capture', 'error');
    }
  });

  elements.refreshReqsBtn.addEventListener('click', fetchRequests);

  elements.clearReqsBtn.addEventListener('click', async () => {
    try {
      const res = await fetch('/api/v1/requests', { method: 'DELETE' });
      if (res.ok) {
        capturedList = [];
        selectedExchange = null;
        elements.tabInspectorCount.textContent = '0';
        renderRequestsList();
        elements.detailContent.style.display = 'none';
        elements.detailEmptyState.style.display = 'flex';
        showToast('Captured requests cleared', 'success');
      }
    } catch (e) {
      showToast('Failed to clear requests', 'error');
    }
  });

  function statusClass(code) {
    if (code >= 200 && code < 300) return 'status-2xx';
    if (code >= 300 && code < 400) return 'status-3xx';
    if (code >= 400 && code < 500) return 'status-4xx';
    return 'status-5xx';
  }

  function renderRequestsList() {
    const q = elements.reqSearchInput.value.trim().toLowerCase();
    const methodFilter = elements.reqMethodFilter.value;
    const userFilter = elements.reqUserFilter.value;
    const routeFilter = elements.reqRouteFilter.value;

    const filtered = capturedList.filter(item => {
      if (methodFilter && item.method !== methodFilter) return false;
      if (userFilter && (item.user || '') !== userFilter) return false;
      if (routeFilter && (item.tunnel || '') !== routeFilter) return false;
      if (!q) return true;
      return (
        (item.path || '').toLowerCase().includes(q) ||
        (item.host || '').toLowerCase().includes(q) ||
        (item.user || '').toLowerCase().includes(q) ||
        (item.tunnel || '').toLowerCase().includes(q) ||
        (item.error || '').toLowerCase().includes(q) ||
        (item.protocol || '').toLowerCase().includes(q) ||
        String(item.statusCode).includes(q)
      );
    });

    const selectedId = selectedExchange ? selectedExchange.id : null;
    const renderKey = [
      capturedList.length,
      selectedId,
      methodFilter,
      userFilter,
      routeFilter,
      q,
      filtered.map(item => `${item.id}:${item.statusCode}:${item.durationMs}:${item.user || ''}:${item.servedFromCache ? 1 : 0}`).join(',')
    ].join('|');

    if (renderKey === lastRenderedListKey) {
      return;
    }
    lastRenderedListKey = renderKey;

    if (filtered.length === 0) {
      elements.requestsList.innerHTML = `
        <div class="inspector-empty-list">
          <strong>${capturedList.length === 0 ? 'No HTTP requests captured yet' : 'No matching requests'}</strong>
          <p>${capturedList.length === 0
            ? 'Send plaintext HTTP/1.1 traffic through any active TCP tunnel to inspect headers, payloads, and replay requests.'
            : 'Try clearing the search query or method filter.'}</p>
        </div>
      `;
      return;
    }

    const listPane = elements.requestsList.parentElement;
    const prevScrollTop = listPane ? listPane.scrollTop : 0;

    elements.requestsList.innerHTML = filtered.map(item => {
      const ts = new Date(item.timestamp).toLocaleTimeString();
      const replayChip = item.replayedFrom ? `<span class="replay-tag">REPLAY #${item.replayedFrom}</span>` : '';
      const cacheChip = item.servedFromCache ? '<span class="cached-tag">CACHED</span>' : '';
      const errChip = (item.error && !item.servedFromCache) ? '<span class="err-tag">ERR</span>' : '';
      const isSelected = item.id === selectedId ? ' selected' : '';
      const statusLabel = item.statusCode > 0 ? item.statusCode : 'ERR';
      return `
        <button type="button" class="req-item${isSelected}" data-req-id="${item.id}" role="option" aria-selected="${item.id === selectedId}">
          <div class="req-item-top">
            <div class="req-item-left">
              <span class="method-pill method-${escapeHtml(item.method)}">${escapeHtml(item.method)}</span>
              <span class="req-item-path" title="${escapeHtml(item.path)}">${escapeHtml(item.path)}</span>
            </div>
            <span class="status-pill tabular ${statusClass(item.statusCode)}">${statusLabel}</span>
          </div>
          <div class="req-item-meta">
            <span class="req-item-host">${item.user ? `${renderUserPill(item.user, true)} ` : ''}${escapeHtml(item.host || item.tunnel)} &middot; ${escapeHtml(item.direction)}</span>
            <span class="tabular">${cacheChip}${errChip}${replayChip} ${item.durationMs}ms &middot; ${ts}</span>
          </div>
        </button>
      `;
    }).join('');

    elements.requestsList.querySelectorAll('.req-item').forEach(btn => {
      btn.addEventListener('click', () => {
        const id = Number(btn.getAttribute('data-req-id'));
        selectExchangeById(id);
      });
    });

    if (listPane && prevScrollTop > 0) {
      listPane.scrollTop = prevScrollTop;
    }
  }

  async function selectExchangeById(id) {
    try {
      const res = await fetch(`/api/v1/requests/${id}`);
      if (!res.ok) {
        showToast('Request no longer in buffer', 'error');
        return;
      }
      const ex = await res.json();
      displayExchange(ex);
      renderRequestsList();
    } catch (e) {
      showToast('Failed to load request details', 'error');
    }
  }

  function tryPrettyJSON(text) {
    if (!text) return null;
    const trimmed = text.trim();
    if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return null;
    try {
      return JSON.stringify(JSON.parse(trimmed), null, 2);
    } catch (_) {
      return null;
    }
  }

  function renderHeadersTable(container, headers) {
    const entries = Object.entries(headers || {}).sort((a, b) => a[0].localeCompare(b[0]));
    if (entries.length === 0) {
      container.innerHTML = '<div class="kv-empty">No headers</div>';
      return;
    }
    const rows = [];
    for (const [k, vals] of entries) {
      const valStr = Array.isArray(vals) ? vals.join(', ') : String(vals);
      rows.push(`<tr><td class="kv-key">${escapeHtml(k)}</td><td class="kv-val">${escapeHtml(valStr)}</td></tr>`);
    }
    container.innerHTML = `<table class="kv-table"><tbody>${rows.join('')}</tbody></table>`;
  }

  function updateBodyView(preEl, prettyBtn, rawText, isBinary, isPretty) {
    if (!rawText) {
      preEl.textContent = '';
      prettyBtn.style.display = 'none';
      return;
    }
    const formatted = !isBinary ? tryPrettyJSON(rawText) : null;
    if (formatted) {
      prettyBtn.style.display = 'inline-flex';
      prettyBtn.textContent = isPretty ? 'Raw' : 'Pretty JSON';
      preEl.textContent = isPretty ? formatted : rawText;
    } else {
      prettyBtn.style.display = 'none';
      preEl.textContent = rawText;
    }
  }

  function displayExchange(ex) {
    selectedExchange = ex;
    elements.detailEmptyState.style.display = 'none';
    elements.detailContent.style.display = 'flex';

    elements.detailMethod.textContent = ex.method;
    elements.detailMethod.className = `method-pill method-${ex.method}`;
    elements.detailPath.textContent = ex.path || '/';
    elements.detailStatusCode.textContent = ex.statusCode;
    elements.detailStatusCode.className = `status-pill tabular ${statusClass(ex.statusCode)}`;

    if (ex.replayedFrom) {
      elements.detailReplayTag.style.display = 'inline-block';
      elements.detailReplayTag.textContent = `REPLAY #${ex.replayedFrom}`;
    } else {
      elements.detailReplayTag.style.display = 'none';
    }

    if (ex.user && ex.user !== '-') {
      elements.detailUser.textContent = ex.user;
      elements.detailUser.className = 'user-pill user-pill-sm';
    } else {
      elements.detailUser.textContent = '-';
      elements.detailUser.className = 'mono';
    }
    elements.detailHost.textContent = ex.host || '-';
    elements.detailTunnel.textContent = `${ex.tunnel || '-'} (${ex.direction || '-'})`;
    elements.detailTarget.textContent = ex.targetAddr || '-';
    elements.detailDuration.textContent = `${ex.durationMs} ms`;
    elements.detailTime.textContent = new Date(ex.timestamp).toLocaleTimeString();

    if (ex.error) {
      elements.detailErrorBanner.style.display = 'flex';
      elements.detailErrorBanner.classList.toggle('is-fallback', Boolean(ex.servedFromCache));
      elements.detailErrorTitle.textContent = ex.servedFromCache
        ? 'Target Unreachable — Served Last Valid Cached Response'
        : 'Target Unreachable — Upstream Stream Error';
      elements.detailErrorMsg.textContent = ex.error;
    } else {
      elements.detailErrorBanner.style.display = 'none';
    }

    const canReplayHTTP = !ex.protocol || ex.protocol === 'http';
    elements.replayBtn.disabled = !canReplayHTTP;
    elements.editReplayBtn.disabled = !canReplayHTTP;
    elements.replayBtn.title = canReplayHTTP ? '' : 'Replay is only supported for HTTP exchanges';
    elements.editReplayBtn.title = canReplayHTTP ? '' : 'Replay is only supported for HTTP exchanges';

    elements.reqSizeTag.textContent = formatBytes(ex.reqBodySize);
    elements.respSizeTag.textContent = formatBytes(ex.respBodySize);

    const isModbus = ex.protocol === 'modbus';
    elements.addModbusOverrideBtn.style.display = isModbus ? 'inline-flex' : 'none';
    elements.reqHeadersTitle.textContent = isModbus ? 'Modbus Request (MBAP / PDU)' : 'Request Headers';
    elements.respHeadersTitle.textContent = isModbus ? 'Modbus Response (MBAP / PDU)' : 'Response Headers';
    elements.reqBodyTitle.textContent = isModbus ? 'Raw Frame (Hex)' : 'Request Body';
    elements.respBodyTitle.textContent = isModbus ? 'Raw Frame (Hex)' : 'Response Body';

    renderHeadersTable(elements.reqHeadersTable, ex.reqHeaders);
    renderHeadersTable(elements.respHeadersTable, ex.respHeaders);

    if (ex.reqParsed) {
      elements.reqParsedSection.style.display = 'flex';
      elements.reqParsedPre.textContent = ex.reqParsed;
    } else {
      elements.reqParsedSection.style.display = 'none';
      elements.reqParsedPre.textContent = '';
    }
    if (ex.respParsed) {
      elements.respParsedSection.style.display = 'flex';
      elements.respParsedPre.textContent = ex.respParsed;
    } else {
      elements.respParsedSection.style.display = 'none';
      elements.respParsedPre.textContent = '';
    }

    elements.reqTruncBadge.style.display = ex.reqTruncated ? 'inline-block' : 'none';
    elements.respTruncBadge.style.display = ex.respTruncated ? 'inline-block' : 'none';
    elements.reqBinBadge.style.display = ex.reqBinary ? 'inline-block' : 'none';
    elements.respBinBadge.style.display = ex.respBinary ? 'inline-block' : 'none';

    reqPrettyMode = true;
    respPrettyMode = true;
    updateBodyView(elements.reqBodyPre, elements.reqPrettyBtn, ex.reqBody, ex.reqBinary, reqPrettyMode);
    updateBodyView(elements.respBodyPre, elements.respPrettyBtn, ex.respBody, ex.respBinary, respPrettyMode);
  }

  elements.reqPrettyBtn.addEventListener('click', () => {
    if (!selectedExchange) return;
    reqPrettyMode = !reqPrettyMode;
    updateBodyView(elements.reqBodyPre, elements.reqPrettyBtn, selectedExchange.reqBody, selectedExchange.reqBinary, reqPrettyMode);
  });

  elements.respPrettyBtn.addEventListener('click', () => {
    if (!selectedExchange) return;
    respPrettyMode = !respPrettyMode;
    updateBodyView(elements.respBodyPre, elements.respPrettyBtn, selectedExchange.respBody, selectedExchange.respBinary, respPrettyMode);
  });

  async function copyText(text, label) {
    try {
      await navigator.clipboard.writeText(text || '');
      showToast(`${label} copied`, 'success');
    } catch (_) {
      showToast('Clipboard permission denied', 'error');
    }
  }

  elements.copyReqBodyBtn.addEventListener('click', () => {
    copyText(elements.reqBodyPre.textContent, 'Request body');
  });

  elements.copyRespBodyBtn.addEventListener('click', () => {
    copyText(elements.respBodyPre.textContent, 'Response body');
  });

  elements.copyReqParsedBtn.addEventListener('click', () => {
    copyText(elements.reqParsedPre.textContent, 'Parsed Modbus request');
  });

  elements.copyRespParsedBtn.addEventListener('click', () => {
    copyText(elements.respParsedPre.textContent, 'Parsed Modbus response');
  });

  // One-click instant Replay
  elements.replayBtn.addEventListener('click', async () => {
    if (!selectedExchange) return;
    await executeReplay(selectedExchange.id, null);
  });

  // Edit & Replay modal
  elements.editReplayBtn.addEventListener('click', () => {
    if (!selectedExchange) return;
    elements.replayTargetDisplay.textContent = `Target: http://${selectedExchange.targetAddr || '-'}`;
    elements.replayMethodInput.value = selectedExchange.method || 'GET';
    elements.replayPathInput.value = selectedExchange.path || '/';

    const hdrLines = [];
    if (selectedExchange.host) {
      hdrLines.push(`Host: ${selectedExchange.host}`);
    }
    const entries = Object.entries(selectedExchange.reqHeaders || {}).sort((a, b) => a[0].localeCompare(b[0]));
    for (const [k, vals] of entries) {
      if (k.toLowerCase() === 'host' || k.toLowerCase() === 'content-length') continue;
      for (const v of (vals || [])) {
        hdrLines.push(`${k}: ${v}`);
      }
    }
    elements.replayHeadersInput.value = hdrLines.join('\n');
    elements.replayBodyInput.value = selectedExchange.reqBinary ? '' : (selectedExchange.reqBody || '');
    elements.replayDialog.showModal();
  });

  elements.replayCloseBtn.addEventListener('click', () => elements.replayDialog.close());
  elements.replayCancelBtn.addEventListener('click', () => elements.replayDialog.close());

  elements.replayForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!selectedExchange) return;

    const headersObj = {};
    const lines = elements.replayHeadersInput.value.split(/\r?\n/);
    for (const line of lines) {
      const idx = line.indexOf(':');
      if (idx <= 0) continue;
      const key = line.slice(0, idx).trim();
      const val = line.slice(idx + 1).trim();
      if (!key) continue;
      if (!headersObj[key]) headersObj[key] = [];
      headersObj[key].push(val);
    }

    const opts = {
      method: elements.replayMethodInput.value,
      path: elements.replayPathInput.value.trim(),
      headers: headersObj,
      body: elements.replayBodyInput.value
    };

    const ok = await executeReplay(selectedExchange.id, opts);
    if (ok) {
      elements.replayDialog.close();
    }
  });

  async function executeReplay(id, opts) {
    try {
      elements.replayBtn.disabled = true;
      elements.replaySendBtn.disabled = true;
      const res = await fetch(`/api/v1/requests/${id}/replay`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: opts ? JSON.stringify(opts) : '{}'
      });
      if (!res.ok) {
        const msg = await res.text();
        showToast(msg || `Replay failed (${res.status})`, 'error');
        return false;
      }
      const replayed = await res.json();
      showToast(`Replayed ${replayed.method} ${replayed.path} -> ${replayed.statusCode} (${replayed.durationMs}ms)`, 'success');
      displayExchange(replayed);
      setActiveSubtab('resp');
      await fetchRequests();
      return true;
    } catch (err) {
      showToast('Replay error: ' + err, 'error');
      return false;
    } finally {
      elements.replayBtn.disabled = false;
      elements.replaySendBtn.disabled = false;
    }
  }

  // SSE for live logs
  function initEventStream() {
    const ev = new EventSource('/api/v1/events');
    ev.onmessage = (event) => {
      appendLog(event.data);
    };
    ev.onerror = () => {
      // EventSource reconnects automatically
    };
  }

  // Initial load & Polling Loop
  fetchStatus();
  setInterval(fetchStatus, 1500);
  initEventStream();
})();

const getApp = () => window.go?.main?.App;
const getRuntime = () => window.runtime;
const el = (id) => document.getElementById(id);

const DEVICE_TYPES = ['router', 'ap', 'switch', 'pc', 'server', 'mobile', 'camera', 'iot', 'printer', 'nas', 'media', 'vm', 'unknown'];

const COLOR_ORDER = [
  'red', 'orange', 'amber', 'yellow', 'lime', 'green', 'teal', 'cyan',
  'sky', 'blue', 'indigo', 'purple', 'pink', 'brown', 'gray', ''
];
const COLOR_LABELS = {
  '': 'None',
  red: 'Red', orange: 'Orange', amber: 'Amber', yellow: 'Yellow',
  lime: 'Lime', green: 'Green', teal: 'Teal', cyan: 'Cyan',
  sky: 'Sky', blue: 'Blue', indigo: 'Indigo', purple: 'Purple',
  pink: 'Pink', brown: 'Brown', gray: 'Gray'
};

const state = {
  adapters: [],
  profiles: [],
  settings: {
    theme: 'dark',
    density: 'compact',
    defaultProfile: 'standard',
    activeProfileId: 'default',
    persistResults: false,
    persistEvents: false,
    persistAnnotations: true,
    persistOptions: true,
    groupByColor: false,
    groupBySubnet: false,
    hideMobileAndHopping: false,
    monitor: {
      intervalSec: 30, graceCycles: 2, trackPorts: true, trackIpMac: true,
      trackMissing: false, emitDupMac: true, keepOfflineRows: true
    }
  },
  appInfo: null,
  hosts: new Map(),
  events: [],
  monStatus: { active: false, sweeping: false, cycle: 0, baselineSet: false, nextSweepSec: 0, unreadEvents: 0 },
  selectedIP: null,
  ctxIP: null,
  pickerIP: null,
  inspTab: 'overview',
  scanning: false,
  lockedSubnetCol: null,
  scanStartedAt: 0,
  elapsedTimer: null,
  renderQueued: false,
  lastSummary: null,
  reportSource: 'none', // 'none' | 'saved' | 'live'
  reportAt: 0,
  sortKey: 'ip',
  sortAsc: true,
  filters: {
    subnets: new Set(),  // empty = all
    states: new Set(),   // empty = all
    types: new Set(),
    vendors: new Set(),
    names: new Set(),
    colors: new Set()
  },
  diagRunning: false,
  diagSamples: [],
  diagStats: null,
  wifiReport: null,
  wifiRssiHistory: [],
  wifiAutoTimer: null,
  wifiSortKey: 'rssiDbm',
  wifiSortAsc: false,
  topoGraph: null,
  topoSelectedId: null,
  topoView: { x: 0, y: 0, scale: 1 },
  topoFirstFitDone: false,
  topoBounds: { w: 900, h: 520 },
  snmpCache: new Map()
};

const webPorts = new Map([
  [80, 'http'], [81, 'http'], [443, 'https'], [3000, 'http'],
  [5000, 'http'], [5001, 'https'], [8000, 'http'], [8006, 'https'],
  [8080, 'http'], [8081, 'http'], [8123, 'http'], [8443, 'https'], [9443, 'https']
]);

function esc(s) {
  return String(s ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;');
}

function ipNum(ip) {
  const p = (ip || '').split('.').map(Number);
  if (p.length !== 4 || p.some(Number.isNaN)) return 0;
  return (((p[0] << 24) >>> 0) + ((p[1] << 16) >>> 0) + ((p[2] << 8) >>> 0) + p[3]) >>> 0;
}

function toast(msg, ms = 2500) {
  const t = el('toast');
  t.textContent = msg;
  t.classList.remove('hidden');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => t.classList.add('hidden'), ms);
}

async function copyText(val, label = 'Copied') {
  try { await navigator.clipboard.writeText(val); toast(`${label}: ${val}`); }
  catch { toast('Clipboard copy failed', 2000); }
}

function scheduleRender() {
  if (state.renderQueued) return;
  state.renderQueued = true;
  requestAnimationFrame(() => {
    state.renderQueued = false;
    renderTable();
    if (state.selectedIP && state.hosts.has(state.selectedIP)) renderInspector();
  });
}

function setStatus(text, kind = 'idle', pct = null) {
  el('statusText').textContent = text;
  el('statusDot').className = `status-dot ${kind}`;
  const wrap = el('progressBarWrap');
  if (pct === null) wrap.classList.add('hidden');
  else { wrap.classList.remove('hidden'); el('progressFill').style.width = `${Math.max(0, Math.min(100, pct))}%`; }
}

function applyTheme(theme, density) {
  const th = theme === 'light' ? 'light' : 'dark';
  const dn = density === 'normal' ? 'normal' : 'compact';
  document.documentElement.setAttribute('data-theme', th);
  document.documentElement.setAttribute('data-density', dn);
  el('themeToggleBtn').textContent = th === 'dark' ? 'Light' : 'Dark';
  // Swap between crisp dark-mode (blue P + white W) and light-mode (blue P + dark W) logo marks!
  const logoSrc = th === 'light' ? './logo-mark-light.png' : './logo-mark.png';
  el('brandLogoImg').src = logoSrc;
  el('aboutLogoImg').src = logoSrc;
  el('setTheme').value = th;
  el('setDensity').value = dn;
  state.settings.theme = th;
  state.settings.density = dn;
}

function switchTab(name) {
  document.querySelectorAll('.app-header .tab[data-tab]').forEach((b) => b.classList.toggle('active', b.dataset.tab === name));
  document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === `view-${name}`));
  if (name === 'events') refreshEvents();
  if (name === 'topology') refreshTopology(false);
}

function switchPrefsCat(name) {
  document.querySelectorAll('.prefs-cat').forEach((b) => b.classList.toggle('active', b.dataset.pcat === name));
  document.querySelectorAll('.prefs-page').forEach((p) => p.classList.toggle('active', p.id === `pcat-${name}`));
  if (name === 'actions') refreshActionLog();
}

function switchInspTab(name) {
  state.inspTab = name;
  document.querySelectorAll('.insp-tab').forEach((b) => b.classList.toggle('active', b.dataset.insp === name));
  document.querySelectorAll('.insp-pane').forEach((p) => p.classList.toggle('active', p.id === `insp-${name}`));
}

function displayName(h) {
  return h.alias || h.hostname || h.upnpName || h.httpTitle || h.netbiosName || '';
}

const WEB_PORT_PRIORITY = [8006, 8123, 5001, 5000, 8443, 9443, 8080, 8081, 8000, 3000, 81, 80, 443];

function webUrlForHost(h) {
  const open = new Set(h.openPorts || []);
  const p = WEB_PORT_PRIORITY.find((x) => open.has(x) && webPorts.has(x));
  if (!p) return `http://${h.ip}`;
  const proto = webPorts.get(p);
  return (p === 80 || p === 443) ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${p}`;
}

const DEFAULT_ACTION_EVENTS = ['NEW_HOST', 'HOST_OFFLINE', 'MAC_CHANGED', 'DUP_MAC'];

function readActionConfig() {
  const events = Array.from(document.querySelectorAll('.act-ev-chk:checked')).map((c) => c.value);
  const ignoreTypes = Array.from(document.querySelectorAll('.act-ig-type-chk:checked')).map((c) => c.value);
  const ignoreHosts = (el('actIgnoreHosts')?.value || '')
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
  return {
    popupEnabled: !!el('actPopupEnabled')?.checked,
    popupCorner: el('actPopupCorner')?.value || 'bottom-right',
    popupDurationSec: Math.max(2, Math.min(60, Number(el('actPopupSec')?.value) || 6)),
    soundEnabled: !!el('actSoundEnabled')?.checked,
    webhookEnabled: !!el('actWebhookEnabled')?.checked,
    webhookUrl: (el('actWebhookUrl')?.value || '').trim(),
    webhookFormat: el('actWebhookFormat')?.value || 'generic',
    webhookToken: (el('actWebhookToken')?.value || '').trim(),
    scriptEnabled: !!el('actScriptEnabled')?.checked,
    scriptCommand: (el('actScriptCmd')?.value || '').trim(),
    events,
    actionsMuted: !!state.settings?.monitor?.actions?.actionsMuted,
    ignoreRandomizedMac: !!el('actIgnorePriv')?.checked,
    ignoreTypes,
    ignoreHosts,
    hostRules: state.settings?.monitor?.actions?.hostRules || [],
    background: {
      passiveEnabled: !!el('bgPassiveChk')?.checked,
      heartbeatEnabled: !!el('bgHeartbeatChk')?.checked,
      heartbeatSec: Math.max(5, Math.min(120, Number(el('bgHeartbeatSec')?.value) || 10)),
      netChangeEnabled: !!el('bgNetChangeChk')?.checked
    }
  };
}

function applyActionConfigToUI(ac) {
  const cfg = ac || {};
  const evSet = new Set((cfg.events && cfg.events.length ? cfg.events : DEFAULT_ACTION_EVENTS).map((e) => String(e).toUpperCase()));
  document.querySelectorAll('.act-ev-chk').forEach((c) => { c.checked = evSet.has(c.value); });
  const igTypeSet = new Set((cfg.ignoreTypes || []).map((t) => String(t).toLowerCase()));
  document.querySelectorAll('.act-ig-type-chk').forEach((c) => { c.checked = igTypeSet.has(c.value); });
  if (el('actIgnorePriv')) el('actIgnorePriv').checked = !!cfg.ignoreRandomizedMac;
  if (el('actIgnoreHosts')) el('actIgnoreHosts').value = (cfg.ignoreHosts || []).join('\n');
  renderHostRulesList(cfg.hostRules || []);
  if (el('actPopupEnabled')) el('actPopupEnabled').checked = !!cfg.popupEnabled;
  if (el('actPopupCorner')) el('actPopupCorner').value = cfg.popupCorner || 'bottom-right';
  if (el('actPopupSec')) el('actPopupSec').value = String(cfg.popupDurationSec || 6);
  if (el('actSoundEnabled')) el('actSoundEnabled').checked = !!cfg.soundEnabled;
  if (el('actWebhookEnabled')) el('actWebhookEnabled').checked = !!cfg.webhookEnabled;
  if (el('actWebhookUrl')) el('actWebhookUrl').value = cfg.webhookUrl || '';
  if (el('actWebhookFormat')) el('actWebhookFormat').value = cfg.webhookFormat || 'generic';
  if (el('actWebhookToken')) el('actWebhookToken').value = cfg.webhookToken || '';
  if (el('actScriptEnabled')) el('actScriptEnabled').checked = !!cfg.scriptEnabled;
  if (el('actScriptCmd')) el('actScriptCmd').value = cfg.scriptCommand || '';
  const bg = cfg.background || {};
  if (el('bgPassiveChk')) el('bgPassiveChk').checked = !!bg.passiveEnabled;
  if (el('bgHeartbeatChk')) el('bgHeartbeatChk').checked = !!bg.heartbeatEnabled;
  if (el('bgHeartbeatSec')) el('bgHeartbeatSec').value = String(bg.heartbeatSec || 10);
  if (el('bgNetChangeChk')) el('bgNetChangeChk').checked = !!bg.netChangeEnabled;
  updateActionsPill(cfg);
  updateGuardPill(bg);
}

function updateGuardPill(bg) {
  const pill = el('monGuardPill');
  if (!pill) return;
  const active = [];
  if (bg?.passiveEnabled) active.push('Passive');
  if (bg?.heartbeatEnabled) active.push(`HB ${bg.heartbeatSec || 10}s`);
  if (bg?.netChangeEnabled) active.push('Net');
  if (!active.length) {
    pill.classList.add('hidden');
    return;
  }
  pill.textContent = `Guard: ${active.join('+')}`;
  pill.classList.remove('hidden');
}

function updateActionsPill(cfg) {
  const pill = el('monActionsPill');
  if (!pill) return;
  const active = [];
  if (cfg?.popupEnabled) active.push('Popup');
  if (cfg?.soundEnabled) active.push('Sound');
  if (cfg?.webhookEnabled && cfg?.webhookUrl) active.push('Hook');
  if (cfg?.scriptEnabled && cfg?.scriptCommand) active.push('Script');
  if (!active.length) {
    pill.classList.add('hidden');
    return;
  }
  pill.textContent = cfg?.actionsMuted ? `Actions: MUTED` : `Actions: ${active.join('+')}`;
  pill.classList.remove('hidden');
}

async function refreshActionLog() {
  const wrap = el('actLogWrap');
  if (!wrap) return;
  try {
    const items = (await getApp()?.GetActionLog()) || [];
    if (!items.length) {
      wrap.innerHTML = '<div class="tag-muted">No action deliveries recorded yet.</div>';
      return;
    }
    wrap.innerHTML = items.map((x) => {
      const cls = x.ok ? 'c-ok' : 'c-err';
      const ts = new Date(x.timestamp).toLocaleTimeString();
      return `<div class="act-log-item" title="${esc(x.message)}"><span class="tag-muted">${esc(ts)}</span> <strong class="${cls}">[${esc(x.kind.toUpperCase())}:${x.ok ? 'OK' : 'ERR'}]</strong> ${esc(x.event)} — ${esc(x.message)}</div>`;
    }).join('');
  } catch { /* ignore */ }
}

function readMonitorConfig() {
  const interval = Math.max(5, Number(el('monIntervalInput').value) || Number(el('watchIntervalSelect').value) || 30);
  const grace = Math.max(1, Math.min(10, Number(el('monGraceInput').value) || 2));
  const minRel = Math.max(3, Math.min(50, Number(el('monMinRelInput')?.value) || 5));
  el('monIntervalInput').value = String(interval);
  if (el('monMinRelInput')) el('monMinRelInput').value = String(minRel);
  if ([15, 30, 60, 120, 300, 600].includes(interval)) el('watchIntervalSelect').value = String(interval);
  const actions = readActionConfig();
  return {
    enabled: true,
    intervalSec: interval,
    graceCycles: grace,
    minReliableRuns: minRel,
    trackPorts: el('monTrackPorts').checked,
    trackIpMac: el('monTrackIpMac').checked,
    trackMissing: el('monTrackMissing').checked,
    emitDupMac: el('monEmitDupMac').checked,
    notifySound: actions.soundEnabled,
    keepOfflineRows: el('monKeepOffline').checked,
    showParkedRows: !!el('monShowParked')?.checked,
    notifyParkedReturn: el('monNotifyParkedReturn') ? !!el('monNotifyParkedReturn').checked : true,
    trackIpHistory: el('monTrackIpHistory') ? !!el('monTrackIpHistory').checked : true,
    ipHistoryMax: 12,
    actions
  };
}

function applyMonitorConfigToUI(mc) {
  if (!mc) return;
  const iv = mc.intervalSec || 30;
  el('monIntervalInput').value = String(iv);
  if ([15, 30, 60, 120, 300, 600].includes(iv)) el('watchIntervalSelect').value = String(iv);
  el('monGraceInput').value = String(mc.graceCycles || 2);
  if (el('monMinRelInput')) el('monMinRelInput').value = String(mc.minReliableRuns || 5);
  el('monTrackPorts').checked = mc.trackPorts !== false;
  el('monTrackIpMac').checked = mc.trackIpMac !== false;
  el('monTrackMissing').checked = !!mc.trackMissing;
  el('monEmitDupMac').checked = mc.emitDupMac !== false;
  el('monKeepOffline').checked = mc.keepOfflineRows !== false;
  if (el('monShowParked')) el('monShowParked').checked = !!mc.showParkedRows;
  if (el('monNotifyParkedReturn')) el('monNotifyParkedReturn').checked = mc.notifyParkedReturn !== false;
  if (el('monTrackIpHistory')) el('monTrackIpHistory').checked = mc.trackIpHistory !== false;
  const ac = { ...(mc.actions || {}) };
  if (mc.notifySound) ac.soundEnabled = true;
  applyActionConfigToUI(ac);
}

function readSettingsFromOptionsUI() {
  return {
    ...state.settings,
    theme: el('setTheme').value,
    density: el('setDensity').value,
    defaultProfile: el('setDefaultProfile').value,
    groupByColor: el('setGroupByColor').checked,
    inspectorDisabled: el('setInspectorAuto') ? !el('setInspectorAuto').checked : !!state.settings?.inspectorDisabled,
    watchOnStartup: !!el('setWatchOnStartup')?.checked,
    scanOnStartup: !!el('setScanOnStartup')?.checked,
    scanOnStartupKnownOnly: el('setScanStartupKnown') ? !!el('setScanStartupKnown').checked : true,
    hiddenCtxItems: readHiddenCtxPrefs(),
    closeAction: el('setCloseAction')?.value ?? '',
    minimizeToTray: (el('setCloseAction')?.value || '') === 'tray',
    persistResults: el('setPersistResults').checked,
    persistEvents: el('setPersistEvents').checked,
    persistAnnotations: el('setPersistAnnotations').checked,
    persistOptions: el('setPersistOptions').checked,
    monitor: readMonitorConfig()
  };
}

function applySettingsToOptionsUI(s) {
  applyTheme(s.theme, s.density);
  el('setDefaultProfile').value = s.defaultProfile || 'standard';
  el('setGroupByColor').checked = !!s.groupByColor;
  if (el('setInspectorAuto')) el('setInspectorAuto').checked = !s.inspectorDisabled;
  syncInspectorToggleBtn();
  if (el('setWatchOnStartup')) el('setWatchOnStartup').checked = !!s.watchOnStartup;
  if (el('setScanOnStartup')) el('setScanOnStartup').checked = !!s.scanOnStartup;
  if (el('setScanStartupKnown')) el('setScanStartupKnown').checked = s.scanOnStartupKnownOnly !== false;
  syncAutoScanSubOption();
  applyCtxPrefsToUI(s.hiddenCtxItems);
  applyCtxMenuVisibility(s.hiddenCtxItems);
  const closeAct = s.closeAction || (s.minimizeToTray ? 'tray' : '');
  if (el('setCloseAction')) el('setCloseAction').value = closeAct;
  getApp()?.GetAutoStart?.().then((on) => { if (el('setAutoStart')) el('setAutoStart').checked = !!on; });
  el('groupByColorChk').checked = !!s.groupByColor;
  if (el('groupBySubnetChk')) el('groupBySubnetChk').checked = !!s.groupBySubnet;
  el('setPersistResults').checked = !!s.persistResults;
  el('setPersistEvents').checked = !!s.persistEvents;
  el('setPersistAnnotations').checked = s.persistAnnotations !== false;
  el('setPersistOptions').checked = s.persistOptions !== false;
  el('ouiCountText').textContent = `${Number(s.ouiCount || 0).toLocaleString()} entries`;
  el('statusOui').textContent = `OUI: ${Number(s.ouiCount || 0).toLocaleString()}`;
  el('ouiUpdatedText').textContent = s.ouiUpdatedAt || 'Embedded';
  applyMonitorConfigToUI(s.monitor);
}

function displayProfileName(p) {
  if (!p) return 'Default (Temp)';
  if (p.id === 'default' && (!p.name || p.name === 'Default (Ad-hoc)')) return 'Default (Temp)';
  return p.name;
}

function activeProfileObj() {
  const p = state.profiles.find((x) => x.id === state.settings.activeProfileId) || state.profiles[0] || { id: 'default', name: 'Default (Temp)' };
  return { ...p, name: displayProfileName(p) };
}

function renderProfilesUI() {
  const sel = el('netProfileSelect');
  sel.innerHTML = '';
  for (const p of state.profiles) {
    const o = document.createElement('option');
    o.value = p.id;
    o.textContent = displayProfileName(p);
    sel.appendChild(o);
  }
  const sep = document.createElement('option');
  sep.disabled = true;
  sep.textContent = '──────────────';
  sel.appendChild(sep);
  const addOpt = document.createElement('option');
  addOpt.value = '__new_site__';
  addOpt.textContent = '+ Save Current as New Site…';
  sel.appendChild(addOpt);
  sel.value = state.settings.activeProfileId || 'default';
  const active = activeProfileObj();
  el('statusProfile').textContent = `Profile: ${active.name}`;

  const list = el('profilesList');
  list.innerHTML = state.profiles.map((p) => {
    const isAct = p.id === state.settings.activeProfileId;
    const meta = [p.targets || 'auto adapter', p.scanProfile || 'standard', p.hostCount ? `${p.hostCount} hosts` : ''].filter(Boolean).join(' • ');
    return `
      <div class="profile-item ${isAct ? 'active' : ''}">
        <div class="profile-meta">
          <div class="profile-name">${esc(p.name)} ${isAct ? '<span class="tag tag-ok">ACTIVE</span>' : ''} ${p.loadLastOnStartup ? '<span class="tag tag-group" title="Loads previous host list immediately on startup/switch">SHOW LAST</span>' : ''} ${p.autoScanOnStartup ? '<span class="tag tag-self" title="Auto-scans immediately on startup/switch">AUTO-SCAN</span>' : ''}</div>
          <div class="profile-sub mono">${esc(meta)}${p.description ? ` — ${esc(p.description)}` : ''}</div>
          <div class="profile-opts-row">
            <label class="check-inline"><input type="checkbox" data-pload="${esc(p.id)}" ${p.loadLastOnStartup ? 'checked' : ''} /> Load previous list on startup</label>
            <label class="check-inline"><input type="checkbox" data-pauto="${esc(p.id)}" ${p.autoScanOnStartup ? 'checked' : ''} /> Auto-scan on startup</label>
          </div>
        </div>
        <div class="profile-btns">
          ${isAct ? '' : `<button class="btn btn-sm" data-pswitch="${esc(p.id)}">Switch</button>`}
          ${p.id === 'default' ? '' : `<button class="btn btn-sm" data-pdel="${esc(p.id)}">Delete</button>`}
        </div>
      </div>
    `;
  }).join('');

  const updateProfileFlag = async (id, patch) => {
    const cur = state.profiles.find((x) => x.id === id);
    if (!cur) return;
    try {
      const saved = await getApp()?.SaveProfile({ ...cur, ...patch });
      if (saved) {
        state.profiles = await getApp()?.ListProfiles();
        renderProfilesUI();
        toast(`Saved startup preference for ${cur.name}`, 2000);
      }
    } catch (e) { toast(`${e}`, 3500); }
  };
  list.querySelectorAll('[data-pload]').forEach((cb) => cb.addEventListener('change', () => updateProfileFlag(cb.dataset.pload, { loadLastOnStartup: !!cb.checked })));
  list.querySelectorAll('[data-pauto]').forEach((cb) => cb.addEventListener('change', () => updateProfileFlag(cb.dataset.pauto, { autoScanOnStartup: !!cb.checked })));
  list.querySelectorAll('[data-pswitch]').forEach((b) => b.addEventListener('click', () => handleSwitchProfile(b.dataset.pswitch)));
  list.querySelectorAll('[data-pdel]').forEach((b) => b.addEventListener('click', async () => {
    try {
      await getApp()?.DeleteProfile(b.dataset.pdel);
      await loadProfilesAndSession();
      toast('Profile deleted');
    } catch (e) { toast(`${e}`, 3500); }
  }));
}

async function loadProfilesAndSession() {
  const app = getApp();
  if (!app) return;
  state.profiles = (await app.ListProfiles()) || [];
  state.settings = (await app.GetSettings()) || state.settings;
  renderProfilesUI();

  const p = activeProfileObj();
  if (p.targets) {
    el('targetsInput').value = p.targets;
    el('optTargets').value = p.targets;
    el('newProfTargets').value = p.targets;
  }
  if (p.exclude !== undefined) el('optExclude').value = p.exclude || '';
  if (p.scanProfile) {
    el('profileSelect').value = p.scanProfile;
    if (p.scanProfile !== 'custom') await applyProfile(p.scanProfile);
  }
  if (p.portPreset) el('optPortPreset').value = p.portPreset;
  if (p.customPorts !== undefined) el('optCustomPorts').value = p.customPorts || '';
  if (p.timeoutMs) el('optTimeout').value = String(p.timeoutMs);
  if (p.retries !== undefined && p.retries >= 0) el('optRetries').value = String(p.retries);
  if (p.concurrency) el('optConcurrency').value = String(p.concurrency);
  if (p.monitor) applyMonitorConfigToUI(p.monitor);
  if (el('newProfLoadLast')) el('newProfLoadLast').checked = !!p.loadLastOnStartup;
  if (el('newProfAutoScan')) el('newProfAutoScan').checked = !!p.autoScanOnStartup;
  state.savedBannerDismissed = false;

  const session = await app.GetInitialSession();
  state.hosts.clear();
  if (session && (session.hosts || []).length > 0) {
    state.lastSummary = session;
    state.reportSource = 'saved';
    state.reportAt = parseSummaryTimestamp(session);
    for (const h of session.hosts) state.hosts.set(h.ip, h);
  } else {
    state.lastSummary = null;
    state.reportSource = 'none';
    state.reportAt = 0;
  }
  state.selectedIP = null;
  renderTable();
  applyReportModeUI();
  renderInspector();
  renderMonitorBar(await app.GetMonitorStatus());
  await refreshEvents();
}

async function handleSwitchProfile(id) {
  const app = getApp();
  if (!app) return;
  try {
    await app.SwitchProfile(id);
    await loadProfilesAndSession();
    if (!el('targetsInput').value.trim()) {
      const a = activeAdapterObj();
      if (a) applySelectedAdapterTargets(a, true);
    }
    toast(`Switched to profile: ${activeProfileObj().name}`);
  } catch (e) { toast(`Switch failed: ${e}`, 3500); }
}

function readHiddenCtxPrefs() {
  const hidden = [];
  document.querySelectorAll('[data-ctx-pref]').forEach((cb) => {
    if (!cb.checked) hidden.push(cb.dataset.ctxPref);
  });
  return hidden;
}

function applyCtxPrefsToUI(hiddenList) {
  const hidden = new Set(hiddenList || []);
  document.querySelectorAll('[data-ctx-pref]').forEach((cb) => {
    cb.checked = !hidden.has(cb.dataset.ctxPref);
  });
}

function isSnmpApplicable(h) {
  if (!h) return false;
  if (state.snmpCache.has(h.ip)) return true;
  const dt = (h.typeOverride || h.deviceType || '').toLowerCase();
  return ['router', 'switch', 'ap', 'printer', 'nas', 'server', 'vm'].includes(dt);
}

function applyCtxMenuVisibility(hiddenList, hostObj) {
  const menu = el('ctxMenu');
  if (!menu) return;
  const hidden = new Set(hiddenList || []);
  menu.querySelectorAll('button[data-ctx]').forEach((btn) => {
    const id = btn.dataset.ctx;
    let hide = hidden.has(id);
    if (!hide && id === 'snmp' && hostObj && !isSnmpApplicable(hostObj)) hide = true;
    if (!hide && id === 'check-vendor' && hostObj && !(hostObj.mac && hostObj.mac !== '00:00:00:00:00:00')) hide = true;
    btn.classList.toggle('hidden', hide);
  });
  el('ctxColorRow')?.classList.toggle('hidden', hidden.has('colors'));

  // Collapse leading, trailing, and consecutive separators so decluttered menus stay crisp.
  const children = Array.from(menu.children);
  let lastWasVisibleItem = false;
  const seps = [];
  for (const ch of children) {
    if (ch.classList.contains('ctx-sep')) {
      ch.classList.add('hidden');
      seps.push({ el: ch, afterVisible: lastWasVisibleItem });
      lastWasVisibleItem = false;
    } else if (!ch.classList.contains('hidden')) {
      if (seps.length) {
        const lastSep = seps[seps.length - 1];
        if (lastSep.afterVisible) lastSep.el.classList.remove('hidden');
        seps.length = 0;
      }
      lastWasVisibleItem = true;
    }
  }
}

function syncAutoScanSubOption() {
  const on = !!(el('setScanOnStartup')?.checked || el('setWatchOnStartup')?.checked);
  const sub = el('setScanStartupKnown');
  const wrap = el('setScanStartupKnownWrap');
  if (sub) sub.disabled = !on;
  if (wrap) wrap.classList.toggle('is-disabled', !on);
}

function isKnownOrNamedFP(det) {
  return !!(det && (det.known || det.keep || (det.name || '').trim()));
}

function maybeAutoScan(det, reasonLabel) {
  const activeProf = activeProfileObj();
  const knownOK = state.settings?.scanOnStartupKnownOnly === false || isKnownOrNamedFP(det);
  const wantWatch = !!state.settings?.watchOnStartup && knownOK;
  const siteAuto = !!activeProf?.autoScanOnStartup;
  const globalAuto = !!state.settings?.scanOnStartup && knownOK;
  if (!wantWatch && !siteAuto && !globalAuto) return;
  if (!el('targetsInput')?.value.trim()) return;
  setTimeout(() => {
    if (state.scanning || state.monStatus?.active) return;
    const label = det?.name ? `"${det.name}"` : (activeProf?.name || det?.cidr || 'network');
    if (wantWatch && reasonLabel === 'Startup') {
      toast(`${reasonLabel}: auto-starting Watch on ${label}…`, 2800);
      toggleWatch();
      return;
    }
    toast(`${reasonLabel}: auto-scanning ${label}…`, 2500);
    el('scanBtn')?.click();
  }, 350);
}

async function init() {
  const app = getApp();
  if (!app) { setStatus('Preview mode (no Wails backend)'); return; }
  try {
    const ver = await app.GetVersion();
    el('versionLabel').textContent = ver;
    el('statusVer').textContent = `v${ver}`;

    const info = await app.GetAppInfo();
    state.appInfo = info;
    el('aboutCreator').textContent = info.creator;
    el('aboutStudio').textContent = info.studio;
    el('aboutVersion').textContent = info.commit && info.commit !== 'dev' ? `${info.version} (${info.commit})` : info.version;
    el('aboutVersionPill').textContent = `v${info.version}`;
    el('aboutGithubLink').textContent = info.githubUrl;
    el('aboutLicenseLink').textContent = info.license;
    el('aboutOui').textContent = `${Number(info.ouiCount || 0).toLocaleString()} IEEE prefixes`;

    el('dataPathDisplay').value = await app.GetDataPath();
    state.settings = await app.GetSettings();
    applySettingsToOptionsUI(state.settings);
    await applyProfile(state.settings.defaultProfile || 'standard');
    await loadAdapters();
    await loadProfilesAndSession();
    try {
      const det = await app.DetectCurrentFingerprint(el('adapterSelect').value || '');
      state.activeFP = det;
      updateStatusFP(det);
    } catch {}
    if (el('targetsInput').value.trim()) {
      maybeAutoScan(state.activeFP, 'Startup');
    }
  } catch (err) {
    toast(`Init error: ${err}`, 4000);
  }
}

function adapterKey(a) {
  return a ? (a.id || `${a.name}|${a.ip}`) : '';
}

function activeAdapterObj() {
  const val = el('adapterSelect')?.value || '';
  return state.adapters.find((x) => adapterKey(x) === val)
    || state.adapters.find((x) => x.name === val)
    || null;
}

function formatAdapterOptionLabel(a) {
  const tag = a.isWireless ? 'Wi-Fi' : a.type === 'ethernet' ? 'LAN' : a.type.toUpperCase();
  const netLabel = a.cidr || a.ip;
  const gwPart = a.gateway ? ` · GW ${a.gateway}` : '';
  return `[${tag}] ${a.name} — ${a.ip} (${netLabel}${gwPart})`;
}

function updateSubnetsBtnBadge(a) {
  const btn = el('adapterSubnetsBtn');
  if (!btn) return;
  if (!a) { btn.textContent = 'Subnets'; btn.classList.remove('has-multi'); return; }
  const count = a.siblingCount || 1;
  btn.textContent = count > 1 ? `Subnets (${count})` : 'Subnets';
  btn.classList.toggle('has-multi', count > 1);
  const rangeTxt = a.firstIp && a.lastIp ? `${a.firstIp} – ${a.lastIp} (${a.hostCount} hosts)` : a.cidr;
  btn.title = `${a.cidr} · ${rangeTxt}${a.gateway ? ` · GW ${a.gateway}` : ''} — click to include extra ranges`;
}

function applySelectedAdapterTargets(a, preferSaved = true) {
  if (!a) return;
  const key = adapterKey(a);
  const savedTargets = preferSaved ? (state.settings?.adapterTargets?.[key] || '') : '';
  const targets = savedTargets || a.cidr;
  el('targetsInput').value = targets;
  el('optTargets').value = targets;
  el('newProfTargets').value = targets;
  el('toolSubnetCidr').value = a.cidr;
  if (a.gateway) el('toolPingIP').value = a.gateway;
  updateSubnetsBtnBadge(a);
}

async function persistAdapterChoice(a, targets) {
  if (!a) return;
  const key = adapterKey(a);
  const t = (targets ?? el('targetsInput')?.value ?? a.cidr).trim() || a.cidr;
  if (!state.settings.adapterTargets) state.settings.adapterTargets = {};
  state.settings.lastAdapterId = key;
  state.settings.adapterTargets[key] = t;
  try {
    await getApp()?.RememberAdapterSelection?.(key, t);
  } catch {}
}

async function handleAdapterSelectionChange() {
  const a = activeAdapterObj();
  if (!a) return;
  applySelectedAdapterTargets(a, true);
  await persistAdapterChoice(a, el('targetsInput').value);
  try {
    const det = await getApp()?.DetectCurrentFingerprint(adapterKey(a));
    if (det) { state.activeFP = det; updateStatusFP(det); }
  } catch {}
  if (!el('subnetsPanel')?.classList.contains('hidden')) renderSubnetsPanel();
}

function renderSubnetsPanel() {
  const a = activeAdapterObj();
  const listEl = el('subnetsList');
  const infoEl = el('subnetsActiveInfo');
  const titleEl = el('subnetsPanelTitle');
  const extraEl = el('subnetsExtraInput');
  if (!a || !listEl || !infoEl) return;

  titleEl.textContent = `${a.name} — Subnets`;
  infoEl.textContent = `${a.ip} / ${a.mask}  →  ${a.cidr}\nRange: ${a.firstIp || '—'} – ${a.lastIp || '—'} (${a.hostCount} hosts)${a.gateway ? `  ·  GW: ${a.gateway}` : '  ·  No gateway in subnet'}`;

  const curTokens = el('targetsInput').value.split(/[,;\n\r]+/).map((s) => s.trim()).filter(Boolean);
  const curSet = new Set(curTokens);

  const siblings = state.adapters.filter((x) => x.name === a.name);
  const sibCIDRs = new Set(siblings.map((x) => x.cidr));
  const extras = curTokens.filter((t) => !sibCIDRs.has(t));
  if (extraEl && document.activeElement !== extraEl) extraEl.value = extras.join(', ');

  listEl.innerHTML = siblings.map((s) => {
    const checked = curSet.has(s.cidr) ? 'checked' : '';
    const isSel = adapterKey(s) === adapterKey(a);
    const rng = s.firstIp && s.lastIp ? `${s.firstIp}–${s.lastIp}` : '';
    return `<label class="subnet-item">
      <input type="checkbox" data-sub-cidr="${esc(s.cidr)}" ${checked} />
      <span class="mono"><strong>${esc(s.cidr)}</strong>${isSel ? ' <span class="tag-ok" style="font-size:9px">ACTIVE</span>' : ''}</span>
      <span class="subnet-item-meta mono">${esc(rng)} (${s.hostCount})</span>
    </label>`;
  }).join('');

  const syncFromPanel = async () => {
    const picked = [];
    listEl.querySelectorAll('input[data-sub-cidr]:checked').forEach((cb) => {
      if (!picked.includes(cb.dataset.subCidr)) picked.push(cb.dataset.subCidr);
    });
    const extraToks = (extraEl?.value || '').split(/[,;\n\r]+/).map((s) => s.trim()).filter(Boolean);
    for (const et of extraToks) {
      if (!picked.includes(et)) picked.push(et);
    }
    const spec = picked.length ? picked.join(', ') : a.cidr;
    el('targetsInput').value = spec;
    el('optTargets').value = spec;
    el('newProfTargets').value = spec;
    await persistAdapterChoice(a, spec);
  };

  listEl.querySelectorAll('input[data-sub-cidr]').forEach((cb) => cb.addEventListener('change', syncFromPanel));
}

async function loadAdapters() {
  const app = getApp();
  if (!app) return;
  const prevKey = el('adapterSelect')?.value || '';
  state.adapters = (await app.ListAdapters()) || [];
  const sel = el('adapterSelect');
  sel.innerHTML = '';
  if (!state.adapters.length) { sel.innerHTML = '<option value="">No active adapters</option>'; updateSubnetsBtnBadge(null); return; }
  for (const a of state.adapters) {
    const opt = document.createElement('option');
    opt.value = adapterKey(a);
    opt.textContent = formatAdapterOptionLabel(a);
    opt.title = `${a.name} — ${a.ip} / ${a.mask} (${a.firstIp || ''}–${a.lastIp || ''}, ${a.hostCount} hosts)${a.gateway ? `, GW ${a.gateway}` : ''}`;
    sel.appendChild(opt);
  }
  const savedKey = state.settings?.lastAdapterId || '';
  const pref = state.adapters.find((a) => adapterKey(a) === prevKey)
    || state.adapters.find((a) => adapterKey(a) === savedKey)
    || state.adapters.find((a) => a.type === 'ethernet' && a.gateway)
    || state.adapters.find((a) => a.isWireless && a.gateway)
    || state.adapters[0];
  sel.value = adapterKey(pref);
  applySelectedAdapterTargets(pref, true);
}

async function applyProfile(profile) {
  if (profile === 'custom') return;
  const cfg = await getApp()?.GetProfileConfig(profile);
  if (!cfg) return;
  el('optIcmp').checked = !!cfg.useIcmp;
  el('optArp').checked = !!cfg.useArp;
  el('optAliveOnlyArp').checked = !!cfg.aliveOnlyArp;
  el('optMdns').checked = !!cfg.useMdns;
  el('optSsdp').checked = !!cfg.useSsdp;
  el('optDns').checked = !!cfg.resolveDns;
  el('optNetbios').checked = !!cfg.useNetbios;
  el('optTcp').checked = !!cfg.useTcp;
  el('optBanners').checked = !!cfg.grabBanners;
  el('optPortPreset').value = cfg.portPreset || 'quick';
  el('optTimeout').value = cfg.timeoutMs || 500;
  el('optRetries').value = cfg.retries ?? 1;
  el('optConcurrency').value = cfg.concurrency || 96;
}

function readScanConfig() {
  const targets = el('targetsInput').value.trim() || el('optTargets').value.trim();
  el('targetsInput').value = targets;
  el('optTargets').value = targets;
  const preset = el('optPortPreset').value;
  return {
    profile: el('profileSelect').value,
    adapterName: el('adapterSelect').value,
    targets,
    cidr: targets,
    exclude: el('optExclude').value.trim(),
    filterVendor: el('optFilterVendor').value.trim(),
    filterType: el('optFilterType').value,
    useIcmp: el('optIcmp').checked,
    useArp: el('optArp').checked,
    aliveOnlyArp: el('optAliveOnlyArp').checked,
    useMdns: el('optMdns').checked,
    useSsdp: el('optSsdp').checked,
    resolveDns: el('optDns').checked,
    useNetbios: el('optNetbios').checked,
    useTcp: el('optTcp').checked && preset !== 'none',
    grabBanners: el('optBanners').checked,
    portPreset: preset,
    customPorts: el('optCustomPorts').value.trim(),
    timeoutMs: Number(el('optTimeout').value) || 500,
    retries: Number(el('optRetries').value ?? 1),
    concurrency: Number(el('optConcurrency').value) || 96
  };
}

function parseSummaryTimestamp(summary) {
  if (!summary) return 0;
  for (const raw of [summary.finishedAt, summary.startedAt]) {
    if (!raw || String(raw).startsWith('0001-')) continue;
    const t = Date.parse(raw);
    if (!Number.isNaN(t) && t > 0) return t;
  }
  return 0;
}

function formatReportAge(ts) {
  if (!ts) return { short: 'unknown age', full: 'unknown timestamp', ageMs: 0 };
  const ageMs = Math.max(0, Date.now() - ts);
  const d = new Date(ts);
  const pad = (n) => String(n).padStart(2, '0');
  const full = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  const sec = Math.floor(ageMs / 1000);
  if (sec < 45) return { short: 'just now', full, ageMs };
  const min = Math.floor(sec / 60);
  if (min < 60) return { short: `${min}m ago`, full, ageMs };
  const hr = Math.floor(min / 60);
  if (hr < 24) {
    const remM = min % 60;
    return { short: remM > 0 ? `${hr}h ${remM}m ago` : `${hr}h ago`, full, ageMs };
  }
  const days = Math.floor(hr / 24);
  const remH = hr % 24;
  return { short: remH > 0 ? `${days}d ${remH}h ago` : `${days}d ago`, full, ageMs };
}

function applyReportModeUI() {
  const st = state.monStatus || {};
  const isWatching = !!(st.active || st.sweeping);
  const isSaved = state.reportSource === 'saved' && state.hosts.size > 0 && !isWatching && !state.scanning;

  el('opsStrip')?.classList.toggle('is-saved', isSaved);
  el('monitorGridPane')?.classList.toggle('is-saved', isSaved);
  el('topoCanvasWrap')?.classList.toggle('is-saved', isSaved);
  el('topoSavedPill')?.classList.toggle('hidden', !isSaved);
  const srb = el('savedResultsBanner');
  if (srb) {
    srb.classList.toggle('hidden', !isSaved || !!state.savedBannerDismissed);
    if (isSaved && el('savedResultsText')) {
      const age = formatReportAge(state.reportAt);
      const profName = activeProfileObj().name;
      el('savedResultsText').textContent = state.reportAt
        ? `Showing previous discovery results for "${profName}" from ${age.full} (${age.short}) — NOT live yet.`
        : `Showing previous discovery results for "${profName}" — NOT live yet.`;
    }
  }

  if (!isWatching && !state.scanning) {
    const tag = el('monStateTag');
    if (isSaved) {
      const age = formatReportAge(state.reportAt);
      if (tag) { tag.textContent = 'SAVED'; tag.className = 'mon-tag saved'; }
      if (el('monInfoText')) {
        el('monInfoText').textContent = state.reportAt
          ? `Saved snapshot from ${age.full} (${age.short}) — NOT live. Click Scan or Watch to refresh.`
          : 'Saved snapshot (NOT live) — click Scan or Watch to refresh.';
      }
    } else if (tag) {
      tag.textContent = 'READY';
      tag.className = 'mon-tag';
      if (el('monInfoText')) el('monInfoText').textContent = `${activeProfileObj().name} — click Scan or Watch`;
    }
  }

  // Always show report age in the status bar whenever a report is loaded.
  const ageEl = el('statusReportAge');
  const sepEl = el('statusReportSep');
  if (!ageEl || !sepEl) return;
  if (state.reportSource === 'none' || (!state.lastSummary && state.hosts.size === 0)) {
    ageEl.classList.add('hidden');
    sepEl.classList.add('hidden');
    return;
  }
  const age = formatReportAge(state.reportAt);
  ageEl.classList.remove('hidden', 'is-saved', 'is-stale', 'is-fresh');
  sepEl.classList.remove('hidden');
  if (state.reportSource === 'saved' && !isWatching) {
    ageEl.textContent = state.reportAt ? `Saved: ${age.short}` : 'Saved snapshot';
    ageEl.classList.add('is-saved');
    ageEl.title = `Restored saved report (${age.full}) — NOT a current live scan. Click Scan or Watch to refresh.`;
  } else {
    ageEl.textContent = state.reportAt ? `Report: ${age.short}` : 'Report: live';
    if (age.ageMs >= 10 * 60 * 1000) ageEl.classList.add('is-stale');
    else if (age.ageMs < 2 * 60 * 1000) ageEl.classList.add('is-fresh');
    ageEl.title = state.reportAt
      ? `Last scan completed ${age.full} (${age.short})`
      : 'Live scan report';
  }
}

function renderMonitorBar(st) {
  if (!st) return;
  state.monStatus = st;
  const tag = el('monStateTag');
  const liveDot = el('monLiveDot');
  if (st.active) {
    tag.textContent = st.sweeping ? 'WATCH • SWEEPING' : 'WATCHING';
    tag.className = 'mon-tag active';
    liveDot?.classList.remove('hidden');
    el('monInfoText').textContent = `${activeProfileObj().name} • Cycle #${st.cycle} • Every ${st.intervalSec}s • Grace ${st.graceCycles}`;
  } else if (st.baselineSet) {
    tag.textContent = 'BASELINE';
    tag.className = 'mon-tag';
    liveDot?.classList.add('hidden');
    el('monInfoText').textContent = `${activeProfileObj().name} • Cycle #${st.cycle} • Grace ${st.graceCycles}`;
  } else {
    liveDot?.classList.add('hidden');
  }
  applyReportModeUI();
  el('mcOnline').textContent = String(st.onlineCount || 0);
  el('mcNew').textContent = String(st.newCount || 0);
  el('mcChanged').textContent = String(st.changedCount || 0);
  el('mcMissing').textContent = String(st.missingCount || 0);
  el('mcOffline').textContent = String(st.offlineCount || 0);
  el('monCountdown').textContent = st.active && !st.sweeping && st.nextSweepSec > 0
    ? `Next sweep in ${st.nextSweepSec}s`
    : (st.sweeping ? 'Sweep running…' : '');

  const badge = el('tabEventBadge');
  if ((st.unreadEvents || 0) > 0) { badge.textContent = String(st.unreadEvents); badge.classList.remove('hidden'); }
  else badge.classList.add('hidden');

  el('watchBtn').classList.toggle('watching', !!st.active);
  el('watchBtn').textContent = st.active ? 'Watching' : 'Watch';
  el('stopBtn').classList.toggle('hidden', !(st.active || st.sweeping));
  el('scanBtn').classList.toggle('hidden', !!(st.active || st.sweeping));
}

function stateBadge(h) {
  const s = h.monitorState || (h.online ? 'online' : 'offline');
  switch (s) {
    case 'new': return '<span class="state-pill state-new">NEW</span>';
    case 'changed': return '<span class="state-pill state-changed">CHANGED</span>';
    case 'missing': return `<span class="state-pill state-missing">MISS ${h.missedCount || 1}</span>`;
    case 'offline': return '<span class="state-pill state-offline">OFFLINE</span>';
    case 'parked': return '<span class="state-pill state-parked">TEMP</span>';
    case 'hopping': return '<span class="state-pill state-hopping">HOP</span>';
    case 'baseline': return '<span class="state-pill state-baseline">BASE</span>';
    default: return '<span class="state-pill state-online">ONLINE</span>';
  }
}

function colorRank(c) {
  const i = COLOR_ORDER.indexOf(c || '');
  return i >= 0 ? i : COLOR_ORDER.length;
}

async function setHostColor(ip, color) {
  const h = state.hosts.get(ip);
  if (!h) return;
  h.color = color;
  try {
    await getApp()?.SaveAnnotation(h.mac, h.ip, h.alias || '', h.notes || '', h.group || '', color, h.typeOverride || '');
    renderTable();
    if (state.selectedIP === ip) renderInspector();
    toast(color ? `${h.ip} tagged ${COLOR_LABELS[color]}` : `${h.ip} color cleared`, 1800);
  } catch (e) { toast(`Color save failed: ${e}`, 3000); }
}

async function setHostType(ip, typeOverride) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const clean = (typeOverride || '').trim().toLowerCase();
  try {
    const res = await getApp()?.SaveAnnotation(h.mac, h.ip, h.alias || '', h.notes || '', h.group || '', h.color || '', clean);
    h.typeOverride = clean;
    if (res && res.deviceType) {
      h.deviceType = res.deviceType;
      h.typeConfidence = res.typeConfidence || 0;
      h.typeReason = res.typeReason || '';
    } else if (clean) {
      h.deviceType = clean;
      h.typeConfidence = 100;
      h.typeReason = 'Manual override';
    }
    renderTable();
    if (state.selectedIP === ip) renderInspector();
    toast(clean ? `${h.ip} type set to "${clean}"` : `${h.ip} reverted to auto-detect (${h.deviceType})`, 2000);
  } catch (e) { toast(`Type update failed: ${e}`, 3000); }
}

function openTypePicker(ip, anchorEl) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const picker = el('typePicker');
  el('colorPicker').classList.add('hidden');
  picker.innerHTML = `
    <button class="type-opt-btn ${!h.typeOverride ? 'active' : ''}" data-t="">Auto-detect</button>
    <div class="type-picker-grid">
      ${DEVICE_TYPES.map((t) => `<button class="type-opt-btn ${h.typeOverride === t ? 'active' : ''}" data-t="${t}">${t}</button>`).join('')}
    </div>
    <div class="type-custom-row">
      <input id="typeCustomInput" type="text" placeholder="Custom (e.g. ups)" value="${esc(h.typeOverride && !DEVICE_TYPES.includes(h.typeOverride) ? h.typeOverride : '')}" />
      <button id="typeCustomSetBtn" class="btn btn-sm btn-primary">Set</button>
    </div>
  `;
  const rect = anchorEl ? anchorEl.getBoundingClientRect() : { left: window.innerWidth / 2 - 105, bottom: 140 };
  picker.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - 220))}px`;
  picker.style.top = `${Math.max(8, Math.min(rect.bottom + 4, window.innerHeight - 250))}px`;
  picker.classList.remove('hidden');

  picker.querySelectorAll('[data-t]').forEach((b) => {
    b.addEventListener('click', (e) => {
      e.stopPropagation();
      picker.classList.add('hidden');
      setHostType(ip, b.dataset.t);
    });
  });
  const inp = el('typeCustomInput');
  const applyCustom = () => {
    const val = inp.value.trim();
    if (!val) return;
    picker.classList.add('hidden');
    setHostType(ip, val);
  };
  el('typeCustomSetBtn').addEventListener('click', (e) => { e.stopPropagation(); applyCustom(); });
  inp.addEventListener('click', (e) => e.stopPropagation());
  inp.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { e.preventDefault(); applyCustom(); }
    if (e.key === 'Escape') picker.classList.add('hidden');
  });
  inp.focus();
}

function openColorPicker(ip, anchorBtn) {
  const picker = el('colorPicker');
  state.pickerIP = ip;
  picker.innerHTML = COLOR_ORDER.map((c) => {
    const cls = c ? `c-tag-${c}` : 'c-tag-none';
    return `<button class="color-swatch-btn ${cls}" data-c="${c}" title="${COLOR_LABELS[c]}"></button>`;
  }).join('');
  const rect = anchorBtn.getBoundingClientRect();
  picker.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - 216))}px`;
  picker.style.top = `${Math.max(8, Math.min(rect.bottom + 4, window.innerHeight - 68))}px`;
  picker.classList.remove('hidden');
  picker.querySelectorAll('button').forEach((b) => {
    b.addEventListener('click', (e) => {
      e.stopPropagation();
      picker.classList.add('hidden');
      setHostColor(state.pickerIP, b.dataset.c);
    });
  });
}

function hostSubnet(h) {
  if (h?.subnet) return String(h.subnet);
  const ip = String(h?.ip || '').trim();
  const m = /^(\d{1,3}\.\d{1,3}\.\d{1,3})\.\d{1,3}$/.exec(ip);
  return m ? `${m[1]}.0/24` : '';
}

function getDistinctSubnets() {
  const set = new Set();
  for (const h of state.hosts.values()) {
    const s = hostSubnet(h);
    if (s) set.add(s);
  }
  return Array.from(set).sort((a, b) => ipNum(a.split('/')[0]) - ipNum(b.split('/')[0]));
}

function renderSubnetPillBar() {
  const bar = el('subnetPillBar');
  const grpWrap = el('groupBySubnetWrap');
  if (!bar) return;
  const subs = getDistinctSubnets();
  const isMulti = subs.length >= 2;
  if (grpWrap) grpWrap.classList.toggle('hidden', !isMulti);
  if (!isMulti) {
    bar.classList.add('hidden');
    bar.innerHTML = '';
    return;
  }
  const hosts = Array.from(state.hosts.values());
  const isOnline = (h) => h.online !== false && h.monitorState !== 'offline' && h.monitorState !== 'missing';
  const totalOnline = hosts.filter(isOnline).length;
  const sel = state.filters.subnets;
  const allActive = sel.size === 0;
  const allWarn = totalOnline < hosts.length;
  const pills = [
    `<button type="button" class="subnet-pill mono ${allActive ? 'is-active' : (allWarn ? 'is-warn' : 'is-all-ok')}" data-sub-pill=""><span class="subnet-pill-dot"></span>All (${totalOnline}/${hosts.length})</button>`
  ];
  for (const s of subs) {
    const sh = hosts.filter((h) => hostSubnet(h) === s);
    const on = sh.filter(isOnline).length;
    const active = sel.size === 1 && sel.has(s);
    const cls = active ? 'is-active' : (on < sh.length ? 'is-warn' : 'is-all-ok');
    pills.push(`<button type="button" class="subnet-pill mono ${cls}" data-sub-pill="${esc(s)}" title="Filter to ${esc(s)} (${on} online of ${sh.length})"><span class="subnet-pill-dot"></span>${esc(s)} (${on}/${sh.length})</button>`);
  }
  bar.innerHTML = pills.join('');
  bar.classList.remove('hidden');
  bar.querySelectorAll('[data-sub-pill]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const val = btn.dataset.subPill;
      state.filters.subnets.clear();
      if (val) state.filters.subnets.add(val);
      updateFilterBadge();
      renderTable();
      if (!el('filtersPanel')?.classList.contains('hidden')) renderFilterPanel();
    });
  });
}

function countActiveFilters() {
  const f = state.filters;
  let n = 0;
  if (f.subnets.size) n += f.subnets.size;
  if (f.states.size) n += f.states.size;
  if (f.types.size) n += f.types.size;
  if (f.vendors.size) n += f.vendors.size;
  if (f.names.size) n += f.names.size;
  if (f.colors.size) n += f.colors.size;
  if (el('filterPrivateChk')?.checked) n++;
  if (el('filterDupChk')?.checked) n++;
  if (el('filterBaselineChk')?.checked) n++;
  if (el('filterNonBaselineChk')?.checked) n++;
  return n;
}

function updateFilterBadge() {
  const n = countActiveFilters();
  const badge = el('activeFilterCount');
  const resetBtn = el('clearFiltersQuickBtn');
  if (n > 0) {
    badge.textContent = String(n);
    badge.classList.remove('hidden');
    resetBtn.classList.remove('hidden');
  } else {
    badge.classList.add('hidden');
    resetBtn.classList.add('hidden');
  }
}

function clearAllFilters() {
  state.filters.subnets.clear();
  state.filters.states.clear();
  state.filters.types.clear();
  state.filters.vendors.clear();
  state.filters.names.clear();
  state.filters.colors.clear();
  el('filterPrivateChk').checked = false;
  el('filterDupChk').checked = false;
  if (el('filterBaselineChk')) el('filterBaselineChk').checked = false;
  if (el('filterNonBaselineChk')) el('filterNonBaselineChk').checked = false;
  el('fpSearchVendor').value = '';
  el('fpSearchName').value = '';
  renderFilterPanel();
  renderTable();
}

function renderFilterPanel() {
  const hosts = Array.from(state.hosts.values());
  const countBy = (fn) => {
    const m = new Map();
    for (const h of hosts) {
      const k = fn(h);
      m.set(k, (m.get(k) || 0) + 1);
    }
    return m;
  };

  const renderCheckList = (containerId, map, setObj, searchVal = '', labelMap = null) => {
    const c = el(containerId);
    const q = searchVal.trim().toLowerCase();
    const keys = Array.from(map.keys()).sort((a, b) => a.localeCompare(b));
    const filtered = q ? keys.filter((k) => (labelMap?.[k] || k).toLowerCase().includes(q)) : keys;
    if (!filtered.length) {
      c.innerHTML = '<div class="tag-muted" style="padding:4px;font-size:11px">No values</div>';
      return;
    }
    c.innerHTML = filtered.map((k) => {
      const checked = setObj.has(k) ? 'checked' : '';
      const label = labelMap?.[k] || k || '(none)';
      return `<label class="fp-item" title="${esc(label)}"><input type="checkbox" data-fk="${esc(k)}" ${checked} /><span class="fp-item-label">${esc(label)}</span><span class="fp-item-cnt">${map.get(k)}</span></label>`;
    }).join('');
    c.querySelectorAll('input[type="checkbox"]').forEach((chk) => {
      chk.addEventListener('change', (e) => {
        e.stopPropagation();
        const key = chk.dataset.fk;
        if (chk.checked) setObj.add(key); else setObj.delete(key);
        updateFilterBadge();
        renderTable();
      });
    });
  };

  const stateLabels = { baseline: 'BASE', online: 'ONLINE', new: 'NEW', changed: 'CHANGED', missing: 'MISS', offline: 'OFFLINE', parked: 'TEMP', hopping: 'HOP' };
  const subnetMap = countBy((h) => hostSubnet(h) || '(unknown)');
  const hasMultiSub = getDistinctSubnets().length >= 2;
  el('fpColSubnet')?.classList.toggle('hidden', !hasMultiSub);
  el('fpGrid')?.classList.toggle('has-subnets', hasMultiSub);
  if (hasMultiSub) renderCheckList('fpListSubnet', subnetMap, state.filters.subnets);
  const stateMap = countBy((h) => h.monitorState || (h.online ? 'online' : 'offline'));
  const typeMap = countBy((h) => h.deviceType || 'unknown');
  const vendorMap = countBy((h) => h.vendor || 'Unknown');
  const nameMap = countBy((h) => displayName(h) || '(unnamed)');

  renderCheckList('fpListState', stateMap, state.filters.states, '', stateLabels);
  renderCheckList('fpListType', typeMap, state.filters.types);
  renderCheckList('fpListVendor', vendorMap, state.filters.vendors, el('fpSearchVendor').value);
  renderCheckList('fpListName', nameMap, state.filters.names, el('fpSearchName').value);

  const colorWrap = el('fpListColor');
  colorWrap.innerHTML = COLOR_ORDER.map((c) => {
    const key = c || 'none';
    const sel = state.filters.colors.has(key) ? 'selected' : '';
    const cls = c ? `c-tag-${c}` : 'c-tag-none';
    return `<button class="fp-color-chip ${cls} ${sel}" data-fc="${key}" title="${COLOR_LABELS[c]}"></button>`;
  }).join('');
  colorWrap.querySelectorAll('button').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const k = btn.dataset.fc;
      if (state.filters.colors.has(k)) state.filters.colors.delete(k);
      else state.filters.colors.add(k);
      renderFilterPanel();
      updateFilterBadge();
      renderTable();
    });
  });

  updateFilterBadge();
}

function toggleFiltersPanel() {
  const panel = el('filtersPanel');
  if (panel.classList.contains('hidden')) {
    const rect = el('filtersBtn').getBoundingClientRect();
    panel.style.top = `${Math.min(rect.bottom + 4, window.innerHeight - 340)}px`;
    panel.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - 830))}px`;
    renderFilterPanel();
    panel.classList.remove('hidden');
  } else {
    panel.classList.add('hidden');
  }
}

function filteredHosts() {
  const q = el('searchInput').value.trim().toLowerCase();
  const f = state.filters;
  const privOnly = el('filterPrivateChk').checked;
  const dupOnly = el('filterDupChk').checked;
  const baseOnly = !!el('filterBaselineChk')?.checked;
  const nonBaseOnly = !!el('filterNonBaselineChk')?.checked;

  let arr = Array.from(state.hosts.values());
  const showParked = !!state.settings?.monitor?.showParkedRows || f.states.has('parked');
  if (!showParked) {
    arr = arr.filter((h) => !h.parked && h.monitorState !== 'parked');
  }
  const hideTransient = !!state.settings?.hideMobileAndHopping;
  if (hideTransient) {
    const allowHop = f.states.has('hopping');
    const allowMob = f.types.has('mobile');
    arr = arr.filter((h) => {
      if (isHoppingHost(h)) return allowHop;
      if (isMobileHost(h) && !h.inBaseline) return allowMob;
      return true;
    });
  }
  if (f.subnets.size) {
    arr = arr.filter((h) => f.subnets.has(hostSubnet(h) || '(unknown)'));
  }
  if (f.states.size) {
    arr = arr.filter((h) => f.states.has(h.monitorState || (h.online ? 'online' : 'offline')));
  }
  if (f.types.size) {
    arr = arr.filter((h) => f.types.has(h.deviceType || 'unknown'));
  }
  if (f.vendors.size) {
    arr = arr.filter((h) => f.vendors.has(h.vendor || 'Unknown'));
  }
  if (f.names.size) {
    arr = arr.filter((h) => f.names.has(displayName(h) || '(unnamed)'));
  }
  if (f.colors.size) {
    arr = arr.filter((h) => f.colors.has(h.color || 'none'));
  }
  if (privOnly) arr = arr.filter((h) => h.randomizedMac);
  if (dupOnly) arr = arr.filter((h) => h.duplicateMac);
  if (baseOnly && !nonBaseOnly) arr = arr.filter((h) => !!h.inBaseline);
  if (nonBaseOnly && !baseOnly) arr = arr.filter((h) => !h.inBaseline);

  if (q) {
    arr = arr.filter((h) => [
      h.ip, hostSubnet(h), h.mac, h.vendor, h.alias, h.hostname, h.netbiosName, h.mdnsHostname,
      h.upnpName, h.upnpModel, h.httpTitle, h.sshBanner, h.deviceType, h.group,
      h.color, h.notes, h.monitorState, h.lastChange, (h.openPorts || []).join(' ')
    ].join(' ').toLowerCase().includes(q));
  }

  const groupByColor = el('groupByColorChk').checked;
  const groupBySubnet = !!el('groupBySubnetChk')?.checked && getDistinctSubnets().length >= 2;
  const stateRank = { new: 1, changed: 2, offline: 3, missing: 4, online: 5, baseline: 6, hopping: 7, parked: 8 };
  const dir = state.sortAsc ? 1 : -1;
  arr.sort((a, b) => {
    if (groupBySubnet) {
      const sa = hostSubnet(a);
      const sb = hostSubnet(b);
      if (sa !== sb) return ipNum(sa.split('/')[0]) - ipNum(sb.split('/')[0]);
    }
    if (groupByColor) {
      const cr = colorRank(a.color) - colorRank(b.color);
      if (cr !== 0) return cr;
    }
    switch (state.sortKey) {
      case 'inBaseline': return ((a.inBaseline ? 1 : 0) - (b.inBaseline ? 1 : 0)) * dir || (ipNum(a.ip) - ipNum(b.ip));
      case 'subnet': return (ipNum(hostSubnet(a).split('/')[0]) - ipNum(hostSubnet(b).split('/')[0])) * dir || (ipNum(a.ip) - ipNum(b.ip));
      case 'color': return (colorRank(a.color) - colorRank(b.color)) * dir || (ipNum(a.ip) - ipNum(b.ip));
      case 'ip': return (ipNum(a.ip) - ipNum(b.ip)) * dir;
      case 'rttMs': return ((a.rttMs || 0) - (b.rttMs || 0)) * dir;
      case 'reliabilityPct': return ((a.reliabilityPct || -1) - (b.reliabilityPct || -1)) * dir || (ipNum(a.ip) - ipNum(b.ip));
      case 'ports': return ((a.openPorts?.length || 0) - (b.openPorts?.length || 0)) * dir;
      case 'name': return displayName(a).localeCompare(displayName(b)) * dir;
      case 'monitorState': return ((stateRank[a.monitorState || 'online'] || 9) - (stateRank[b.monitorState || 'online'] || 9)) * dir || (ipNum(a.ip) - ipNum(b.ip));
      default: return String(a[state.sortKey] || '').localeCompare(String(b[state.sortKey] || '')) * dir;
    }
  });
  return arr;
}

function rttCls(ms) { return !ms || ms <= 0 ? 'tag-muted' : (ms < 15 ? 'rtt-ok' : (ms < 60 ? 'rtt-warn' : 'rtt-high')); }

function isHoppingHost(h) {
  return !!(h && (h.hopping || h.monitorState === 'hopping'));
}
function isMobileHost(h) {
  return String(h?.deviceType || '').toLowerCase() === 'mobile';
}
function hasMultiTargetSpec() {
  const raw = (state.lastSummary?.targets || el('targetsInput')?.value || '').trim();
  const parts = raw.split(',').map((s) => s.trim()).filter(Boolean);
  return parts.length >= 2;
}

function updateSummary() {
  const arr = Array.from(state.hosts.values());
  const parkedCnt = arr.filter((h) => h.parked || h.monitorState === 'parked').length;
  const parkedBtn = el('showParkedBtn');
  if (parkedBtn) {
    const showing = !!state.settings?.monitor?.showParkedRows;
    parkedBtn.classList.toggle('hidden', parkedCnt === 0);
    parkedBtn.classList.toggle('is-active', showing);
    parkedBtn.textContent = showing ? `TEMP: ${parkedCnt} (shown)` : `TEMP: ${parkedCnt} (hidden)`;
  }
  const transientCnt = arr.filter((h) => !h.parked && h.monitorState !== 'parked' && (isHoppingHost(h) || (isMobileHost(h) && !h.inBaseline))).length;
  const transBtn = el('hideTransientBtn');
  if (transBtn) {
    const hiding = !!state.settings?.hideMobileAndHopping;
    transBtn.classList.toggle('is-active', hiding);
    transBtn.textContent = hiding
      ? `Mobile/HOP hidden (${transientCnt})`
      : (transientCnt > 0 ? `Hide Mobile/HOP (${transientCnt})` : 'Hide Mobile/HOP');
  }
  const baseCnt = arr.filter((h) => !!h.inBaseline).length;
  const online = arr.filter((h) => !h.parked && h.monitorState !== 'parked' && h.online !== false && h.monitorState !== 'offline' && h.monitorState !== 'missing').length;
  el('tabHostCount').textContent = String(online);
  const ports = arr.reduce((s, h) => s + (h.openPorts?.length || 0), 0);
  const dur = state.lastSummary ? (state.lastSummary.durationMs >= 1000 ? `${(state.lastSummary.durationMs / 1000).toFixed(2)}s` : `${state.lastSummary.durationMs}ms`) : '—';
  const basePart = baseCnt > 0 ? ` · ${baseCnt} base` : '';
  el('summaryInline').textContent = `${online} online / ${arr.length} total${basePart} · ${ports} ports · ${dur}`;
  el('exportBtn').disabled = arr.length === 0 || state.scanning;
  if (el('saveSnapBtn')) el('saveSnapBtn').disabled = arr.length === 0 || state.scanning;
  if (el('tabTopoCount')) el('tabTopoCount').textContent = String(arr.length);
}

function selectRowInPlace(ip) {
  state.selectedIP = ip;
  const tbody = el('hostTableBody');
  if (!tbody) return;
  tbody.querySelectorAll('tr').forEach((r) => {
    r.classList.toggle('selected', r.dataset.ip === ip);
  });
}

let noteModalIP = null;
let noteModalColor = '';

function closeHostNoteModal() {
  el('hostNoteModal')?.classList.add('hidden');
  noteModalIP = null;
}

function openHostNoteModal(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  noteModalIP = ip;
  noteModalColor = h.color || '';
  el('nmTitle').textContent = displayName(h) || 'Edit Device';
  el('nmSub').textContent = h.ip;
  const metaParts = [h.mac || 'No MAC', h.vendor || 'Unknown vendor'];
  if (h.hostname) metaParts.push(`PTR: ${h.hostname}`);
  if (h.httpTitle) metaParts.push(`HTTP: ${h.httpTitle}`);
  el('nmMeta').textContent = metaParts.join('  •  ');
  el('nmAlias').value = h.alias || '';
  el('nmGroup').value = h.group || '';
  el('nmType').value = h.typeOverride || '';
  el('nmNotes').value = h.notes || '';
  renderNoteModalColors();
  el('hostNoteModal').classList.remove('hidden');
  setTimeout(() => { el('nmAlias').focus(); el('nmAlias').select(); }, 20);
}

function renderNoteModalColors() {
  const row = el('nmColorRow');
  if (!row) return;
  row.innerHTML = COLOR_ORDER.map((c) => `<button type="button" class="color-swatch-btn ${c ? `c-tag-${c}` : 'c-tag-none'} ${noteModalColor === c ? 'active' : ''}" data-nm-color="${c}" title="${COLOR_LABELS[c]}"></button>`).join('');
  row.querySelectorAll('[data-nm-color]').forEach((btn) => {
    btn.addEventListener('click', () => {
      noteModalColor = btn.dataset.nmColor;
      renderNoteModalColors();
    });
  });
}

async function saveHostNoteModal() {
  if (!noteModalIP) return;
  const h = state.hosts.get(noteModalIP);
  if (!h) return;
  const alias = el('nmAlias').value.trim();
  const group = el('nmGroup').value.trim();
  const typeOverride = el('nmType').value.trim().toLowerCase();
  const notes = el('nmNotes').value.trim();
  const color = noteModalColor;
  try {
    const res = await getApp()?.SaveAnnotation(h.mac, h.ip, alias, notes, group, color, typeOverride);
    Object.assign(h, { alias, group, typeOverride, notes, color });
    if (res && res.deviceType) {
      h.deviceType = res.deviceType;
      h.typeConfidence = res.typeConfidence || 0;
      h.typeReason = res.typeReason || '';
    } else if (typeOverride) {
      h.deviceType = typeOverride;
      h.typeConfidence = 100;
      h.typeReason = 'Manual override';
    }
    closeHostNoteModal();
    renderTable();
    if (state.selectedIP === h.ip) renderInspector();
    toast(`Saved ${h.ip}${alias ? ` (${alias})` : ''}`, 2200);
  } catch (e) {
    toast(`Save failed: ${e}`, 3500);
  }
}

function hostMuteToken(h) {
  const mac = (h?.mac || '').trim().toUpperCase();
  return (mac && mac !== '00:00:00:00:00:00') ? mac : (h?.ip || '').trim();
}

function isHostActionMuted(h) {
  const tok = hostMuteToken(h);
  if (!tok) return false;
  const list = state.settings?.monitor?.actions?.ignoreHosts || [];
  return list.some((r) => r.trim().toUpperCase() === tok.toUpperCase());
}

async function toggleMuteHostActions(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const tok = hostMuteToken(h);
  if (!tok) return;
  if (!state.settings.monitor) state.settings.monitor = {};
  if (!state.settings.monitor.actions) state.settings.monitor.actions = readActionConfig();
  const list = [...(state.settings.monitor.actions.ignoreHosts || [])];
  const idx = list.findIndex((r) => r.trim().toUpperCase() === tok.toUpperCase());
  let muted = false;
  if (idx >= 0) {
    list.splice(idx, 1);
  } else {
    list.push(tok);
    muted = true;
  }
  state.settings.monitor.actions.ignoreHosts = list;
  applyActionConfigToUI(state.settings.monitor.actions);
  try {
    await getApp()?.SaveSettings(state.settings);
    toast(muted ? `Muted actions for ${h.ip} (${tok})` : `Unmuted actions for ${h.ip} (${tok})`, 2600);
  } catch (e) {
    toast(`Save failed: ${e}`, 3500);
  }
}

function getHostRule(h) {
  const list = state.settings?.monitor?.actions?.hostRules || [];
  const mac = (h?.mac || '').trim().toUpperCase();
  if (mac && mac !== '00:00:00:00:00:00') {
    const byMac = list.find((r) => (r.key || '').trim().toUpperCase().replace(/-/g, ':') === mac);
    if (byMac) return byMac;
  }
  const ip = (h?.ip || '').trim();
  return list.find((r) => (r.key || '').trim() === ip) || null;
}

function renderHostRulesList(rules) {
  const wrap = el('actHostRulesList');
  if (!wrap) return;
  if (!rules?.length) {
    wrap.innerHTML = '<div class="tag-muted">No per-host rules configured.</div>';
    return;
  }
  wrap.innerHTML = rules.map((r, i) => {
    const desc = r.mode === 'mute'
      ? '<span class="c-warn">MUTED</span>'
      : `<span class="c-ok">CUSTOM</span> ${esc((r.events || []).join(', ') || 'all events')}${r.overrideChannels ? ` (${[r.popupEnabled && 'popup', r.soundEnabled && 'sound', r.webhookEnabled && 'webhook', r.scriptEnabled && 'script'].filter(Boolean).join('+') || 'none'})` : ''}`;
    return `<div class="hr-list-item"><span><strong>${esc(r.key)}</strong>${r.label ? ` — ${esc(r.label)}` : ''} · ${desc}</span><span><button type="button" class="link-mini" data-hr-edit="${i}">Edit</button> · <button type="button" class="link-mini" data-hr-del="${i}">Remove</button></span></div>`;
  }).join('');
  wrap.querySelectorAll('[data-hr-edit]').forEach((b) => b.addEventListener('click', () => openHostRuleModalByRule(rules[Number(b.dataset.hrEdit)])));
  wrap.querySelectorAll('[data-hr-del]').forEach((b) => b.addEventListener('click', async () => {
    const idx = Number(b.dataset.hrDel);
    const list = [...(state.settings.monitor.actions.hostRules || [])];
    list.splice(idx, 1);
    state.settings.monitor.actions.hostRules = list;
    applyActionConfigToUI(state.settings.monitor.actions);
    await getApp()?.SaveSettings(state.settings);
    renderTable();
    toast('Removed per-host rule', 2000);
  }));
}

let hrTargetKey = '';
let hrTargetLabel = '';

function closeHostRuleModal() {
  el('hostRuleModal')?.classList.add('hidden');
  hrTargetKey = '';
}

function syncHostRuleVisibility() {
  const mode = document.querySelector('input[name="hrMode"]:checked')?.value || 'inherit';
  el('hrCustomWrap')?.classList.toggle('hidden', mode !== 'custom');
  el('hrChWrap')?.classList.toggle('hidden', !el('hrOverrideCh')?.checked);
}

function openHostRuleModalByRule(rule) {
  if (!rule) return;
  hrTargetKey = rule.key;
  hrTargetLabel = rule.label || '';
  el('hrTitle').textContent = rule.label || 'Edit Host Rule';
  el('hrSub').textContent = rule.key;
  el('hrMeta').textContent = `Key: ${rule.key}`;
  populateHostRuleForm(rule);
  el('hostRuleModal').classList.remove('hidden');
}

function openHostRuleModal(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const tok = hostMuteToken(h);
  hrTargetKey = tok;
  hrTargetLabel = displayName(h) || h.vendor || '';
  el('hrTitle').textContent = displayName(h) || 'Action Rule';
  el('hrSub').textContent = h.ip;
  el('hrMeta').textContent = `Key: ${tok}  •  ${h.vendor || 'Unknown'}  •  Type: ${h.deviceType || 'unknown'}`;
  populateHostRuleForm(getHostRule(h));
  el('hostRuleModal').classList.remove('hidden');
}

function populateHostRuleForm(rule) {
  const mode = rule?.mode || 'inherit';
  document.querySelectorAll('input[name="hrMode"]').forEach((r) => { r.checked = r.value === mode; });
  const evSet = new Set((rule?.events || []).map((e) => String(e).toUpperCase()));
  document.querySelectorAll('.hr-ev-chk').forEach((c) => { c.checked = evSet.has(c.value); });
  el('hrOverrideCh').checked = !!rule?.overrideChannels;
  el('hrChPopup').checked = !!rule?.popupEnabled;
  el('hrChSound').checked = !!rule?.soundEnabled;
  el('hrChWebhook').checked = !!rule?.webhookEnabled;
  el('hrChScript').checked = !!rule?.scriptEnabled;
  syncHostRuleVisibility();
}

async function saveHostRuleModal() {
  if (!hrTargetKey) return;
  const mode = document.querySelector('input[name="hrMode"]:checked')?.value || 'inherit';
  if (!state.settings.monitor) state.settings.monitor = {};
  if (!state.settings.monitor.actions) state.settings.monitor.actions = readActionConfig();
  const list = [...(state.settings.monitor.actions.hostRules || [])];
  const normKey = hrTargetKey.trim().toUpperCase().replace(/-/g, ':');
  const idx = list.findIndex((r) => (r.key || '').trim().toUpperCase().replace(/-/g, ':') === normKey);
  if (mode === 'inherit') {
    if (idx >= 0) list.splice(idx, 1);
  } else {
    const newRule = {
      key: hrTargetKey,
      label: hrTargetLabel,
      mode,
      events: Array.from(document.querySelectorAll('.hr-ev-chk:checked')).map((c) => c.value),
      overrideChannels: !!el('hrOverrideCh').checked,
      popupEnabled: !!el('hrChPopup').checked,
      soundEnabled: !!el('hrChSound').checked,
      webhookEnabled: !!el('hrChWebhook').checked,
      scriptEnabled: !!el('hrChScript').checked
    };
    if (idx >= 0) list[idx] = newRule; else list.push(newRule);
  }
  state.settings.monitor.actions.hostRules = list;
  applyActionConfigToUI(state.settings.monitor.actions);
  try {
    await getApp()?.SaveSettings(state.settings);
    closeHostRuleModal();
    renderTable();
    toast(mode === 'inherit' ? `Cleared rule for ${hrTargetKey}` : `Saved ${mode.toUpperCase()} rule for ${hrTargetKey}`, 2400);
  } catch (e) {
    toast(`Save rule failed: ${e}`, 3500);
  }
}

const MONITOR_COLS = [
  { id: 'state', label: 'State', sort: 'monitorState', cls: '' },
  { id: 'base', label: '✓', sort: 'inBaseline', cls: 'col-base', title: 'Verified in Baseline — click checkmark to add/remove just this device without overwriting the whole Baseline' },
  { id: 'color', label: 'Color', sort: 'color', cls: 'col-color', title: 'Click any swatch to assign a color group tag; click header to sort by color' },
  { id: 'ip', label: 'IP Address', sort: 'ip', cls: '', locked: true },
  { id: 'subnet', label: 'Subnet', sort: 'subnet', cls: 'mono', autoSubnet: true, title: 'Shown when target range spans 2+ subnets (locked during active scan so columns do not jump)' },
  { id: 'name', label: 'Name / Title', sort: 'name', cls: '' },
  { id: 'mac', label: 'MAC Address', sort: 'mac', cls: '' },
  { id: 'vendor', label: 'Vendor', sort: 'vendor', cls: '' },
  { id: 'type', label: 'Type', sort: 'deviceType', cls: '' },
  { id: 'rtt', label: 'RTT', sort: 'rttMs', cls: 'col-num' },
  { id: 'rel', label: 'Rel.', sort: 'reliabilityPct', cls: 'col-num', autoRel: true, title: 'Appears automatically once Watch collects enough sweeps' },
  { id: 'ports', label: 'Ports', sort: 'ports', cls: '' },
  { id: 'via', label: 'Discovery / Change', sort: '', cls: '' }
];
const DEFAULT_COL_WIDTHS = {
  state: 76,
  base: 32,
  color: 44,
  ip: 148,
  subnet: 122,
  name: 210,
  mac: 152,
  vendor: 180,
  type: 92,
  rtt: 72,
  rel: 64,
  ports: 128,
  via: 142
};
const MONITOR_COL_MAP = new Map(MONITOR_COLS.map((c) => [c.id, c]));
let dragColId = null;

function getColumnOrder() {
  const saved = Array.isArray(state.settings?.columnOrder) ? state.settings.columnOrder : [];
  const valid = saved.filter((id) => MONITOR_COL_MAP.has(id));
  const seen = new Set(valid);
  for (const c of MONITOR_COLS) {
    if (!seen.has(c.id)) valid.push(c.id);
  }
  return valid;
}

function getHiddenColumnSet() {
  const saved = Array.isArray(state.settings?.hiddenColumns) ? state.settings.hiddenColumns : [];
  return new Set(saved.filter((id) => MONITOR_COL_MAP.has(id) && !MONITOR_COL_MAP.get(id).locked));
}

function getVisibleColumns(showRel, showSubnet) {
  const hidden = getHiddenColumnSet();
  return getColumnOrder()
    .filter((id) => {
      const def = MONITOR_COL_MAP.get(id);
      if (!def || hidden.has(id)) return false;
      if (def.autoRel && !showRel) return false;
      if (def.autoSubnet && !showSubnet) return false;
      return true;
    })
    .map((id) => MONITOR_COL_MAP.get(id));
}

async function saveColumnPrefs(order, hiddenArr) {
  state.settings.columnOrder = order;
  state.settings.hiddenColumns = hiddenArr;
  renderTable();
  renderColumnsPanel();
  try { await getApp()?.SaveSettings(state.settings); } catch {}
}

function openColumnsPanel(anchorBtn) {
  const pop = el('columnsPanel');
  if (!pop) return;
  const wasOpen = !pop.classList.contains('hidden');
  closeHelpPopover();
  if (wasOpen && anchorBtn === el('columnsBtn')) {
    pop.classList.add('hidden');
    return;
  }
  renderColumnsPanel();
  pop.classList.remove('hidden');
  if (anchorBtn) {
    const r = anchorBtn.getBoundingClientRect();
    let left = r.left;
    if (left + pop.offsetWidth > window.innerWidth - 8) left = window.innerWidth - pop.offsetWidth - 8;
    pop.style.left = `${Math.max(8, Math.round(left))}px`;
    pop.style.top = `${Math.round(r.bottom + 5)}px`;
  }
}

function renderColumnsPanel() {
  const wrap = el('colListWrap');
  if (!wrap) return;
  const order = getColumnOrder();
  const hidden = getHiddenColumnSet();
  wrap.innerHTML = order.map((id, i) => {
    const c = MONITOR_COL_MAP.get(id);
    const checked = !hidden.has(id);
    return `<div class="col-item">
      <label class="col-item-label">
        <input type="checkbox" data-col-chk="${id}" ${checked ? 'checked' : ''} ${c.locked ? 'disabled' : ''} />
        <span>${esc(c.label)}${(c.autoRel || c.autoSubnet) ? ' <span class="tag-muted" style="font-size:10px">(auto)</span>' : ''}</span>
      </label>
      <span class="col-item-move">
        <button type="button" data-col-up="${i}" ${i === 0 ? 'disabled' : ''} title="Move left">↑</button>
        <button type="button" data-col-dn="${i}" ${i === order.length - 1 ? 'disabled' : ''} title="Move right">↓</button>
      </span>
    </div>`;
  }).join('');

  wrap.querySelectorAll('[data-col-chk]').forEach((chk) => {
    chk.addEventListener('change', () => {
      const nextHidden = new Set(getHiddenColumnSet());
      const id = chk.dataset.colChk;
      if (chk.checked) nextHidden.delete(id); else nextHidden.add(id);
      saveColumnPrefs(getColumnOrder(), Array.from(nextHidden));
    });
  });
  wrap.querySelectorAll('[data-col-up]').forEach((b) => {
    b.addEventListener('click', () => {
      const i = Number(b.dataset.colUp);
      if (i <= 0) return;
      const o = getColumnOrder();
      [o[i - 1], o[i]] = [o[i], o[i - 1]];
      saveColumnPrefs(o, Array.from(getHiddenColumnSet()));
    });
  });
  wrap.querySelectorAll('[data-col-dn]').forEach((b) => {
    b.addEventListener('click', () => {
      const i = Number(b.dataset.colDn);
      const o = getColumnOrder();
      if (i >= o.length - 1) return;
      [o[i], o[i + 1]] = [o[i + 1], o[i]];
      saveColumnPrefs(o, Array.from(getHiddenColumnSet()));
    });
  });
}

function renderTableHeader(cols) {
  const tr = el('hostTableHeadRow');
  if (!tr) return;
  const widths = state.settings?.columnWidths || {};
  // Always keep table-layout: fixed with stable defaults so columns never jump mid-scan as names/vendors stream in.
  tr.closest('table')?.classList.add('has-col-widths');
  tr.innerHTML = cols.map((c) => {
    const classes = [c.sort ? 'sortable' : '', c.cls || ''];
    if (c.sort && c.sort === state.sortKey) classes.push(state.sortAsc ? 'sort-asc' : 'sort-desc');
    const w = Number(widths[c.id]) || DEFAULT_COL_WIDTHS[c.id] || 0;
    const wStyle = w > 0 ? `style="width:${w}px;min-width:${w}px"` : '';
    return `<th data-col-id="${c.id}" ${c.sort ? `data-sort="${c.sort}"` : ''} ${wStyle} class="${classes.filter(Boolean).join(' ')}" draggable="true" title="${esc(c.title ? `${c.title} — drag edge to resize, drag header to reorder` : 'Click to sort • Drag edge to resize • Drag header to reorder • Right-click for Columns')}">${esc(c.label)}<span class="col-resize-handle" data-resize-col="${c.id}" title="Drag to resize (double-click to reset width)"></span></th>`;
  }).join('');

  let justResized = false;
  tr.querySelectorAll('.col-resize-handle').forEach((handle) => {
    handle.addEventListener('click', (e) => e.stopPropagation());
    handle.addEventListener('dblclick', async (e) => {
      e.stopPropagation();
      const id = handle.dataset.resizeCol;
      if (state.settings?.columnWidths && id in state.settings.columnWidths) {
        delete state.settings.columnWidths[id];
        renderTable();
        try { await getApp()?.SaveSettings(state.settings); } catch {}
      }
    });
    handle.addEventListener('mousedown', (e) => {
      e.stopPropagation();
      e.preventDefault();
      const id = handle.dataset.resizeCol;
      const th = handle.closest('th');
      if (!th) return;
      th.draggable = false;
      const startX = e.clientX;
      const startW = th.getBoundingClientRect().width;
      let curW = Math.round(startW);
      handle.classList.add('is-resizing');
      document.body.classList.add('is-col-resizing');
      // Switch table to fixed layout seamlessly while preserving current rendered column widths.
      const table = th.closest('table');
      if (table && !table.classList.contains('has-col-widths')) {
        if (!state.settings.columnWidths) state.settings.columnWidths = {};
        tr.querySelectorAll('th').forEach((oth) => {
          const oid = oth.dataset.colId;
          const ow = Math.round(oth.getBoundingClientRect().width);
          if (oid && ow > 0) {
            state.settings.columnWidths[oid] = ow;
            oth.style.width = `${ow}px`;
            oth.style.minWidth = `${ow}px`;
          }
        });
        table.classList.add('has-col-widths');
      }
      const onMove = (ev) => {
        const minW = (id === 'base' || id === 'color') ? 30 : 44;
        curW = Math.max(minW, Math.min(640, Math.round(startW + (ev.clientX - startX))));
        th.style.width = `${curW}px`;
        th.style.minWidth = `${curW}px`;
      };
      const onUp = async () => {
        window.removeEventListener('mousemove', onMove);
        window.removeEventListener('mouseup', onUp);
        handle.classList.remove('is-resizing');
        document.body.classList.remove('is-col-resizing');
        th.draggable = true;
        justResized = true;
        setTimeout(() => { justResized = false; }, 120);
        if (!state.settings.columnWidths) state.settings.columnWidths = {};
        state.settings.columnWidths[id] = curW;
        try { await getApp()?.SaveSettings(state.settings); } catch {}
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    });
  });

  tr.querySelectorAll('th').forEach((th) => {
    th.addEventListener('click', () => {
      if (justResized) return;
      const k = th.dataset.sort;
      if (!k) return;
      if (state.sortKey === k) state.sortAsc = !state.sortAsc; else { state.sortKey = k; state.sortAsc = true; }
      renderTable();
    });
    th.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      e.stopPropagation();
      const pop = el('columnsPanel');
      renderColumnsPanel();
      pop.classList.remove('hidden');
      pop.style.left = `${Math.min(e.clientX, window.innerWidth - 256)}px`;
      pop.style.top = `${Math.min(e.clientY, window.innerHeight - 360)}px`;
    });
    th.addEventListener('dragstart', (e) => {
      dragColId = th.dataset.colId;
      if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
    });
    th.addEventListener('dragover', (e) => {
      if (!dragColId || dragColId === th.dataset.colId) return;
      e.preventDefault();
      th.classList.add('col-drag-over');
    });
    th.addEventListener('dragleave', () => th.classList.remove('col-drag-over'));
    th.addEventListener('drop', (e) => {
      e.preventDefault();
      th.classList.remove('col-drag-over');
      const targetId = th.dataset.colId;
      if (!dragColId || !targetId || dragColId === targetId) return;
      const o = getColumnOrder();
      const from = o.indexOf(dragColId);
      const to = o.indexOf(targetId);
      if (from < 0 || to < 0) return;
      o.splice(from, 1);
      o.splice(to, 0, dragColId);
      dragColId = null;
      saveColumnPrefs(o, Array.from(getHiddenColumnSet()));
    });
    th.addEventListener('dragend', () => {
      dragColId = null;
      tr.querySelectorAll('th').forEach((x) => x.classList.remove('col-drag-over'));
    });
  });
}

function applyHostBaselineState(h, inBase) {
  h.inBaseline = inBase;
  if (inBase) {
    h.hopping = false;
    h.monitorState = 'baseline';
    h.missedCount = 0;
    h.lastChange = '';
  } else if (h.monitorState === 'baseline') {
    h.monitorState = h.online === false ? 'offline' : 'online';
  }
}

async function toggleHostBaseline(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const prev = { inBaseline: h.inBaseline, hopping: h.hopping, monitorState: h.monitorState, missedCount: h.missedCount, lastChange: h.lastChange };
  const next = !h.inBaseline;
  applyHostBaselineState(h, next);
  renderTable();
  if (state.selectedIP === h.ip) renderInspector();
  try {
    await getApp()?.SetHostInBaseline(h.mac || '', h.ip, next);
    toast(next ? `${h.ip} added to Baseline` : `${h.ip} removed from Baseline`, 2000);
  } catch (err) {
    Object.assign(h, prev);
    renderTable();
    if (state.selectedIP === h.ip) renderInspector();
    toast(`Baseline update failed: ${err}`, 3000);
  }
}

async function toggleHostHopping(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const prev = { inBaseline: h.inBaseline, hopping: h.hopping, monitorState: h.monitorState, lastChange: h.lastChange };
  const next = !h.hopping;
  h.hopping = next;
  if (next) {
    h.inBaseline = false;
    h.monitorState = 'hopping';
    h.lastChange = h.online === false ? 'Hopping (away)' : 'Hopping (online)';
  } else if (h.monitorState === 'hopping') {
    h.monitorState = h.online === false ? 'offline' : 'online';
    h.lastChange = '';
  }
  renderTable();
  if (state.selectedIP === h.ip) renderInspector();
  try {
    await getApp()?.SetHostHopping(h.mac || '', h.ip, next);
    toast(next ? `${h.ip} marked HOP (transient — quiet & skipped by Set Baseline)` : `${h.ip} unmarked from HOP`, 2400);
  } catch (err) {
    Object.assign(h, prev);
    renderTable();
    if (state.selectedIP === h.ip) renderInspector();
    toast(`Update failed: ${err}`, 3000);
  }
}

async function resetHostRel(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  h.watchSeen = 0;
  h.watchTotal = 0;
  h.reliabilityPct = 0;
  h.reliabilityLabel = '';
  renderTable();
  if (state.selectedIP === h.ip) renderInspector();
  try {
    await getApp()?.ResetHostReliability(h.mac || '', h.ip);
    toast(`Reliability stats reset for ${h.ip}`, 2000);
  } catch (err) {
    toast(`Reset failed: ${err}`, 3000);
  }
}

async function toggleHostIgnoreRel(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  const prevIgnore = h.ignoreReliability;
  const next = !h.ignoreReliability;
  h.ignoreReliability = next;
  if (next) {
    h.watchSeen = 0;
    h.watchTotal = 0;
    h.reliabilityPct = 0;
    h.reliabilityLabel = '';
  }
  renderTable();
  if (state.selectedIP === h.ip) renderInspector();
  try {
    await getApp()?.SetHostIgnoreReliability(h.mac || '', h.ip, next);
    toast(next ? `Stopped reliability tracking for ${h.ip}` : `Resumed reliability tracking for ${h.ip}`, 2200);
  } catch (err) {
    h.ignoreReliability = prevIgnore;
    renderTable();
    if (state.selectedIP === h.ip) renderInspector();
    toast(`Update failed: ${err}`, 3000);
  }
}

function renderTable() {
  const rows = filteredHosts();
  const tbody = el('hostTableBody');
  const empty = el('emptyState');

  // Keep Rel. dynamic once Watch collects enough sweeps; lock Subnet column during active sweeps so columns never jump mid-scan.
  const showRel = Array.from(state.hosts.values()).some((h) => !!h.reliabilityLabel);
  const subs = getDistinctSubnets();
  const showSubnet = state.scanning && state.lockedSubnetCol !== null
    ? state.lockedSubnetCol
    : (hasMultiTargetSpec() || subs.length >= 2);
  const cols = getVisibleColumns(showRel, showSubnet);
  renderTableHeader(cols);
  renderSubnetPillBar();

  if (state.hosts.size === 0) {
    tbody.innerHTML = '';
    empty.classList.remove('hidden');
    empty.innerHTML = state.scanning
      ? 'Probing network targets — alive hosts will appear here as they respond…'
      : 'No hosts loaded. Select an adapter or target range and click <button type="button" class="inline-action-link" data-ui-action="scan">Scan</button> or <button type="button" class="inline-action-link" data-ui-action="watch">Watch</button>.';
    updateSummary();
    return;
  }
  empty.classList.add('hidden');

  const groupBySubnet = !!el('groupBySubnetChk')?.checked && showSubnet;
  const subStats = new Map();
  if (groupBySubnet) {
    for (const h of rows) {
      const s = hostSubnet(h) || '(unknown)';
      const st = subStats.get(s) || { total: 0, online: 0 };
      st.total++;
      if (h.online !== false && h.monitorState !== 'offline' && h.monitorState !== 'missing') st.online++;
      subStats.set(s, st);
    }
  }
  let lastSubGroup = null;

  tbody.innerHTML = rows.map((h) => {
    const sel = state.selectedIP === h.ip ? 'selected' : '';
    const mState = h.monitorState || '';
    const rowCls = h.probing ? 'row-probing' : (mState === 'parked' || h.parked ? 'row-parked' : (mState === 'hopping' || h.hopping ? 'row-hopping' : (mState === 'new' ? 'row-new' : mState === 'changed' ? 'row-changed' : mState === 'missing' ? 'row-missing' : mState === 'offline' ? 'row-offline' : '')));
    const swCls = h.color ? `c-tag-${h.color}` : 'c-tag-none';
    const isDupIP = /(ip conflict|conflict:\s*\d)/i.test(h.lastChange || '');
    const ipTags = [];
    if (h.isSelf) ipTags.push('<span class="tag tag-self" title="This PC">SELF</span>');
    if (h.isGateway) ipTags.push('<span class="tag tag-gw" title="Default Gateway">GW</span>');
    if (isDupIP) ipTags.push('<span class="tag tag-dup-ip" title="IP conflict detected (multiple MACs on this IP)">DUP IP</span>');
    if (h.sharedIp) ipTags.push(`<button type="button" class="tag tag-ip-test" data-ip-hist="${esc(h.ip)}" title="Shared / Test IP — click to view device history">${h.ipHistoryCount > 0 ? `TEST ${h.ipHistoryCount}` : 'TEST'}</button>`);
    else if (h.ipHistoryCount >= 2) ipTags.push(`<button type="button" class="tag tag-ip-hist" data-ip-hist="${esc(h.ip)}" title="${h.ipHistoryCount} different devices observed on this IP — click for history">HIST ${h.ipHistoryCount}</button>`);
    const macTags = [];
    if (h.randomizedMac) macTags.push('<span class="tag tag-priv" title="Randomized / Locally Administered MAC">PRIV</span>');
    if (h.duplicateMac) macTags.push('<span class="tag tag-dup-mac" title="Shared / Duplicate MAC across multiple IPs">DUP MAC</span>');
    const grpTag = h.group ? `<span class="tag tag-group">${esc(h.group.toUpperCase())}</span>` : '';
    const hRule = getHostRule(h);
    const ruleTag = hRule
      ? `<span class="tag ${hRule.mode === 'mute' ? 'tag-mute' : 'tag-rule'}" title="Per-host action rule: ${hRule.mode}">${hRule.mode === 'mute' ? 'MUTE' : 'RULE'}</span>`
      : (isHostActionMuted(h) ? '<span class="tag tag-mute" title="Actions muted in Ignore Hosts">MUTE</span>' : '');
    const rawName = displayName(h);
    const nameCell = rawName ? `${esc(rawName)}${grpTag}${ruleTag}` : (h.probing ? '<span class="probing-tag">probing…</span>' : (ruleTag || '—'));
    const ports = (h.openPorts || []).join(', ') || (h.probing ? '…' : '—');
    const rtt = h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—';
    let relCell = '';
    if (showRel) {
      if (h.ignoreReliability) {
        relCell = `<td class="col-num mono tag-muted" title="Reliability tracking stopped for this device — right-click or use Inspector to resume">OFF</td>`;
      } else if (h.reliabilityLabel) {
        const cls = h.reliabilityLabel === 'stable' ? 'c-ok' : (h.reliabilityLabel === 'fair' ? 'c-warn' : 'c-err');
        relCell = `<td class="col-num mono ${cls}" title="Seen ${h.watchSeen}/${h.watchTotal} sweeps (${h.reliabilityPct.toFixed(1)}%) — ${h.reliabilityLabel}">${h.reliabilityPct.toFixed(0)}%</td>`;
      } else {
        relCell = `<td class="col-num mono tag-muted" title="Collecting samples (${h.watchSeen || 0}/${h.watchTotal || 0})">${h.watchTotal ? `${h.watchSeen}/${h.watchTotal}` : '—'}</td>`;
      }
    }
    const viaOrChange = h.lastChange ? `<span class="${mState === 'offline' ? 'c-err' : 'c-warn'}">${esc(h.lastChange)}</span>` : esc((h.discoveryModes || []).join('+'));
    const webUrl = webUrlForHost(h);

    const cellMap = {
      state: `<td>${stateBadge(h)}</td>`,
      base: `<td class="base-cell"><button type="button" class="base-chk-btn ${h.inBaseline ? 'is-checked' : ''}" data-base-ip="${esc(h.ip)}" title="${h.inBaseline ? 'In Baseline — click to remove just this host' : 'Not in Baseline — click to add just this host without replacing the whole Baseline'}" aria-label="${h.inBaseline ? 'Remove from baseline' : 'Add to baseline'}">${h.inBaseline ? '✓' : ''}</button></td>`,
      color: `<td class="color-cell"><button class="color-swatch-btn ${swCls}" data-color-ip="${esc(h.ip)}" title="Color: ${COLOR_LABELS[h.color || '']} (click to change)"></button></td>`,
      ip: `<td class="mono ip-cell" data-open-ip="${esc(h.ip)}" title="Double-click to open ${esc(webUrl)} in default browser">${esc(h.ip)}${ipTags.join('')}</td>`,
      subnet: `<td class="mono tag-muted">${esc(hostSubnet(h) || '—')}</td>`,
      name: `<td class="name-cell" data-edit-ip="${esc(h.ip)}" title="${rawName ? `${esc(rawName)} — ` : ''}Double-click to edit alias, group, color, type &amp; notes">${nameCell}</td>`,
      mac: `<td class="mono">${esc(h.mac || '—')}${macTags.join('')}</td>`,
      vendor: `<td title="${esc(h.vendor)}${h.vendorOverride ? ' (manual override — right-click to check online or revert)' : ''}">${esc(h.vendor || '—')}${h.vendorOverride ? '<span class="type-manual-mark" title="Saved vendor override">*</span>' : ''}</td>`,
      type: `<td><button class="type-cell-btn" data-type-ip="${esc(h.ip)}" title="${h.typeOverride ? 'Manual override — click to edit type or revert to Auto-detect' : 'Click to manually assign device type'}">${esc(h.deviceType || 'unknown')}${h.typeOverride ? '<span class="type-manual-mark">*</span>' : ''}</button></td>`,
      rtt: `<td class="col-num ${rttCls(h.rttMs)}">${rtt}</td>`,
      rel: relCell,
      ports: `<td class="mono" title="${esc(ports)}">${esc(ports)}</td>`,
      via: `<td class="mono tag-muted">${viaOrChange}</td>`
    };
    let prefix = '';
    if (groupBySubnet) {
      const s = hostSubnet(h) || '(unknown)';
      if (s !== lastSubGroup) {
        lastSubGroup = s;
        const st = subStats.get(s) || { total: 0, online: 0 };
        prefix = `<tr class="subnet-group-row"><td colspan="${cols.length}" class="mono">${esc(s)}<span class="subnet-group-meta">${st.online} / ${st.total} online</span></td></tr>`;
      }
    }
    return `${prefix}<tr data-ip="${esc(h.ip)}" class="${sel} ${rowCls}">${cols.map((c) => cellMap[c.id] || '').join('')}</tr>`;
  }).join('');

  tbody.querySelectorAll('[data-base-ip]').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      toggleHostBaseline(btn.dataset.baseIp);
    });
  });

  tbody.querySelectorAll('[data-color-ip]').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      openColorPicker(btn.dataset.colorIp, btn);
    });
  });

  tbody.querySelectorAll('[data-type-ip]').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      openTypePicker(btn.dataset.typeIp, btn);
    });
  });

  tbody.querySelectorAll('[data-open-ip]').forEach((td) => {
    td.addEventListener('dblclick', (e) => {
      e.stopPropagation();
      const h = state.hosts.get(td.dataset.openIp);
      if (!h) return;
      const url = webUrlForHost(h);
      getApp()?.OpenURL(url);
      toast(`Opened ${url}`, 2200);
    });
  });

  tbody.querySelectorAll('[data-ip-hist]').forEach((btn) => {
    btn.addEventListener('click', async (e) => {
      e.stopPropagation();
      const ip = btn.dataset.ipHist;
      selectRowInPlace(ip);
      await setInspectorEnabled(true, true);
      renderInspector();
      el('inspIpHistBox')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    });
  });

  tbody.querySelectorAll('[data-edit-ip]').forEach((td) => {
    td.addEventListener('dblclick', (e) => {
      e.stopPropagation();
      openHostNoteModal(td.dataset.editIp);
    });
  });

  tbody.querySelectorAll('tr[data-ip]').forEach((tr) => {
    const ip = tr.dataset.ip;
    // Toggle .selected in place so the DOM node survives between clicks — required for dblclick!
    tr.addEventListener('click', () => { selectRowInPlace(ip); renderInspector(); });
    tr.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      state.ctxIP = ip;
      selectRowInPlace(ip);
      renderInspector();
      const menu = el('ctxMenu');
      const hObj = state.hosts.get(ip);
      const muteBtn = el('ctxMuteBtn');
      if (muteBtn && hObj) muteBtn.textContent = isHostActionMuted(hObj) ? 'Unmute Actions for Host' : 'Mute Actions for Host';
      const parkBtn = el('ctxParkBtn');
      if (parkBtn && hObj) parkBtn.textContent = hObj.parked ? 'Restore from TEMP' : 'Mark Temp Removed…';
      const baseBtn = el('ctxBaselineBtn');
      if (baseBtn && hObj) baseBtn.textContent = hObj.inBaseline ? 'Remove from Baseline' : 'Add to Baseline';
      const hopBtn = el('ctxHopBtn');
      if (hopBtn && hObj) hopBtn.textContent = hObj.hopping ? 'Unmark Hopping (Transient)' : 'Mark as Hopping (Transient)';
      const relBtn = el('ctxRelBtn');
      if (relBtn && hObj) relBtn.textContent = hObj.ignoreReliability ? 'Resume Reliability Tracking' : 'Stop Reliability Tracking';
      const shBtn = el('ctxSharedIpBtn');
      if (shBtn && hObj) shBtn.textContent = hObj.sharedIp ? 'Unmark Shared / Test IP' : 'Mark as Shared / Test IP';
      el('ctxColorRow').innerHTML = COLOR_ORDER.map((c) => `<button class="color-swatch-btn ${c ? `c-tag-${c}` : 'c-tag-none'}" data-ctx-color="${c}" title="${COLOR_LABELS[c]}"></button>`).join('');
      el('ctxColorRow').querySelectorAll('button').forEach((cb) => cb.addEventListener('click', (ev) => {
        ev.stopPropagation();
        menu.classList.add('hidden');
        setHostColor(ip, cb.dataset.ctxColor);
      }));
      applyCtxMenuVisibility(state.settings?.hiddenCtxItems, hObj);
      menu.classList.remove('hidden');
      const mh = menu.offsetHeight || 280;
      const mw = menu.offsetWidth || 205;
      menu.style.left = `${Math.max(4, Math.min(e.clientX, window.innerWidth - mw - 6))}px`;
      menu.style.top = `${Math.max(4, Math.min(e.clientY, window.innerHeight - mh - 6))}px`;
    });
  });
  updateSummary();
}

function kvRow(label, val, mono = false) { return `<tr><th>${esc(label)}</th><td class="${mono ? 'mono' : ''}">${val}</td></tr>`; }

function syncInspectorToggleBtn() {
  const btn = el('toggleInspectorBtn');
  if (!btn) return;
  const enabled = !state.settings?.inspectorDisabled;
  btn.classList.toggle('is-on', enabled);
  btn.textContent = enabled ? 'Details: On' : 'Details: Off';
  btn.title = enabled
    ? 'Details pane opens automatically when clicking a row. Click to turn off permanently.'
    : 'Details pane is turned off (stays closed on row click). Click to re-enable.';
}

async function setInspectorEnabled(enabled, openNow = false) {
  state.settings.inspectorDisabled = !enabled;
  if (el('setInspectorAuto')) el('setInspectorAuto').checked = enabled;
  syncInspectorToggleBtn();
  if (!enabled) {
    el('inspector')?.classList.add('hidden');
  } else if (openNow && state.selectedIP && state.hosts.has(state.selectedIP)) {
    renderInspector();
  }
  try {
    await getApp()?.SaveSettings(state.settings);
  } catch {}
}

function renderInspector() {
  const pane = el('inspector');
  const h = state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  if (!h || state.settings?.inspectorDisabled) { pane.classList.add('hidden'); return; }
  pane.classList.remove('hidden');
  el('inspIP').textContent = h.ip;
  el('inspSub').textContent = displayName(h) || h.vendor || 'Discovered host';

  const parkBanner = h.parked
    ? `<div class="park-banner"><span><strong>TEMP REMOVED</strong>${h.parkedNote ? ` — ${esc(h.parkedNote)}` : ''}${h.notifyOnReturn ? ' <span class="tag-muted">(notify on return)</span>' : ''}</span><button id="inspRestoreParkBtn" type="button" class="btn btn-sm">Restore</button></div>`
    : '';
  const conf = h.typeConfidence ? `${h.deviceType} (${h.typeConfidence}%)` : h.deviceType;
  el('insp-overview').innerHTML = `${parkBanner}<table class="kv-table">
    ${kvRow('Monitor State', `${stateBadge(h)}${h.lastChange ? ` <span class="tag-muted">${esc(h.lastChange)}</span>` : ''}`)}
    ${kvRow('Baseline / Mode', `<button id="inspToggleBaseBtn" type="button" class="link-mini">${h.inBaseline ? '✓ In Baseline (Remove)' : '+ Add to Baseline'}</button> · <button id="inspToggleHopBtn" type="button" class="link-mini">${h.hopping ? 'HOP (Unmark)' : 'Mark Hopping'}</button>`)}
    ${kvRow('Color Group', `<span class="color-swatch-btn ${h.color ? `c-tag-${h.color}` : 'c-tag-none'}" style="cursor:default"></span> ${esc(COLOR_LABELS[h.color || ''])}`)}
    ${kvRow('Alias', esc(h.alias || '—'))}
    ${h.hostname ? kvRow('Name / Source', `${esc(h.hostname)}${h.nameSource ? ` <span class="tag tag-muted">${esc(h.nameSource)}</span>` : ''}`, true) : ''}
    ${kvRow('Group', esc(h.group || '—'))}
    ${kvRow('Vendor', esc(h.vendor || 'Unknown') + (h.vendorOverride ? ' <span class="tag tag-muted">CUSTOM</span>' : '') + (h.mac && h.mac !== '00:00:00:00:00:00' ? ' <button id="inspCheckVendorBtn" type="button" class="link-mini" title="On-demand check against online MAC vendor registries">Check Online</button>' : ''))}
    ${kvRow('MAC', esc(h.mac || '—') + (h.randomizedMac ? ' <span class="tag tag-priv">PRIV</span>' : '') + (h.duplicateMac ? ' <span class="tag tag-dup-mac">DUP MAC</span>' : '') + (/(ip conflict|conflict:\s*\d)/i.test(h.lastChange || '') ? ' <span class="tag tag-dup-ip">DUP IP</span>' : ''), true)}
    ${kvRow('Device Type', `${esc(conf)}${h.typeReason ? `<br><span class="tag-muted">${esc(h.typeReason)}</span>` : ''}`)}
    ${kvRow('OS Hint / TTL', esc(h.osHint ? `${h.osHint} (TTL ${h.ttl})` : (h.ttl ? `TTL ${h.ttl}` : '—')))}
    ${kvRow('Latency', h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—', true)}
    ${kvRow('Reliability', (h.ignoreReliability
      ? `<span class="tag-muted">Stopped (OFF)</span>`
      : (h.reliabilityLabel
        ? `<span class="${h.reliabilityLabel === 'stable' ? 'c-ok' : (h.reliabilityLabel === 'fair' ? 'c-warn' : 'c-err')}">${h.reliabilityPct.toFixed(1)}% (${esc(h.reliabilityLabel)})</span> — ${h.watchSeen}/${h.watchTotal} sweeps`
        : (h.watchTotal > 0 ? `<span class="tag-muted">Collecting (${h.watchSeen}/${h.watchTotal} sweeps)</span>` : '—')))
      + ` · <button id="inspResetRelBtn" type="button" class="link-mini">Reset</button> · <button id="inspToggleRelBtn" type="button" class="link-mini">${h.ignoreReliability ? 'Resume' : 'Stop'}</button>`)}
    ${kvRow('Discovery', esc((h.discoveryModes || []).join(', ')), true)}
    ${kvRow('First / Last', `${esc(h.firstSeen ? new Date(h.firstSeen).toLocaleTimeString() : '—')} / ${esc(h.lastSeen ? new Date(h.lastSeen).toLocaleTimeString() : '—')}`, true)}
  </table><div id="inspIpHistBox"></div>`;

  el('inspRestoreParkBtn')?.addEventListener('click', async () => {
    await getApp()?.SetHostParked(h.mac || '', h.ip, false, '', false);
    toast(`${h.ip} restored from TEMP`, 2200);
  });
  el('inspCheckVendorBtn')?.addEventListener('click', () => openMacVendorModal(h.ip));
  el('inspToggleBaseBtn')?.addEventListener('click', () => toggleHostBaseline(h.ip));
  el('inspToggleHopBtn')?.addEventListener('click', () => toggleHostHopping(h.ip));
  el('inspResetRelBtn')?.addEventListener('click', () => resetHostRel(h.ip));
  el('inspToggleRelBtn')?.addEventListener('click', () => toggleHostIgnoreRel(h.ip));
  renderInspectorIPHistory(h);

  el('insp-services').innerHTML = `<table class="kv-table">
    ${kvRow('DNS PTR', esc(h.hostname || '—'), true)}
    ${kvRow('NetBIOS', esc(h.netbiosName ? `${h.netbiosName}${h.workgroup ? ` (${h.workgroup})` : ''}` : '—'), true)}
    ${kvRow('mDNS Host', esc(h.mdnsHostname || '—'), true)}
    ${kvRow('mDNS Svcs', esc((h.mdnsServices || []).join(', ') || '—'), true)}
    ${kvRow('UPnP Name', esc(h.upnpName || '—'))}
    ${kvRow('UPnP Mfg/Model', esc([h.upnpManufacturer, h.upnpModel].filter(Boolean).join(' / ') || '—'))}
    ${kvRow('HTTP Title', esc(h.httpTitle || '—'))}
    ${kvRow('HTTP Server', esc(h.httpServer || '—'), true)}
    ${kvRow('TLS Subject', esc(h.tlsSubject || '—'), true)}
    ${kvRow('SSH Banner', esc(h.sshBanner || '—'), true)}
    ${kvRow('RTSP Server', esc(h.rtspServer || '—'), true)}
  </table>`;

  const svcs = h.services || [];
  el('insp-ports').innerHTML = !svcs.length
    ? '<div class="tag-muted" style="padding:8px 0">No open TCP ports detected.</div>'
    : `<table class="port-mini-table"><thead><tr><th>Port</th><th>Service</th><th>Banner</th></tr></thead><tbody>
        ${svcs.map((s) => {
          const proto = webPorts.get(s.port);
          const url = proto ? ((s.port === 80 || s.port === 443) ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${s.port}`) : '';
          return `<tr><td>${proto ? `<button class="port-link mono" data-url="${esc(url)}">${s.port}</button>` : `<span class="mono">${s.port}</span>`}</td><td>${esc(s.name)}</td><td class="mono tag-muted">${esc(s.banner || '')}</td></tr>`;
        }).join('')}</tbody></table>`;
  el('insp-ports').querySelectorAll('.port-link').forEach((btn) => btn.addEventListener('click', () => getApp()?.OpenURL(btn.dataset.url)));

  el('insp-notes').innerHTML = `
    <div class="form-row"><label for="noteAlias">Custom Alias</label><input id="noteAlias" type="text" value="${esc(h.alias || '')}" /></div>
    <div class="form-cols-2">
      <div class="form-row"><label for="noteColor">Color Tag</label><select id="noteColor">
        ${COLOR_ORDER.map((c) => `<option value="${c}" ${(h.color || '') === c ? 'selected' : ''}>${COLOR_LABELS[c]}</option>`).join('')}
      </select></div>
      <div class="form-row"><label for="noteGroup">Group</label><select id="noteGroup">
        <option value="" ${!h.group ? 'selected' : ''}>None</option>
        <option value="trusted" ${h.group === 'trusted' ? 'selected' : ''}>Trusted</option>
        <option value="guest" ${h.group === 'guest' ? 'selected' : ''}>Guest</option>
        <option value="iot" ${h.group === 'iot' ? 'selected' : ''}>IoT</option>
        <option value="watchlist" ${h.group === 'watchlist' ? 'selected' : ''}>Watchlist</option>
      </select></div>
    </div>
    <div class="form-row"><label for="noteType">Device Type Override</label><select id="noteType">
      <option value="">Auto-detect</option>
      ${[...DEVICE_TYPES, ...(h.typeOverride && !DEVICE_TYPES.includes(h.typeOverride) ? [h.typeOverride] : [])].map((t) => `<option value="${esc(t)}" ${h.typeOverride === t ? 'selected' : ''}>${esc(t)}</option>`).join('')}
    </select></div>
    <div class="form-row"><label for="noteText">Notes</label><textarea id="noteText" rows="4">${esc(h.notes || '')}</textarea></div>
    <div class="form-actions"><button id="saveNoteBtn" class="btn btn-primary">Save</button></div>
  `;
  el('saveNoteBtn').addEventListener('click', async () => {
    const alias = el('noteAlias').value.trim();
    const color = el('noteColor').value;
    const group = el('noteGroup').value;
    const typeOverride = el('noteType').value;
    const notes = el('noteText').value.trim();
    try {
      const res = await getApp()?.SaveAnnotation(h.mac, h.ip, alias, notes, group, color, typeOverride);
      Object.assign(h, { alias, color, group, typeOverride, notes });
      if (res && res.deviceType) {
        h.deviceType = res.deviceType;
        h.typeConfidence = res.typeConfidence || 0;
        h.typeReason = res.typeReason || '';
      }
      renderTable(); renderInspector(); toast('Device notes saved');
    } catch (e) { toast(`Save failed: ${e}`, 3500); }
  });
  el('actWoL').disabled = !h.mac;
  renderInspectorSNMP(h.ip);
}

async function renderInspectorIPHistory(h) {
  const box = el('inspIpHistBox');
  if (!box || !h) return;
  if (!h.sharedIp && (h.ipHistoryCount || 0) < 2) {
    box.innerHTML = '';
    return;
  }
  const rec = await getApp()?.GetIPHistory(h.ip);
  if (!rec || el('inspIpHistBox') !== box) return;
  const hist = rec.history || [];
  box.innerHTML = `<div class="ip-hist-box">
    <div class="ip-hist-head">
      <span>${rec.shared ? 'Shared / Test IP' : 'IP Device History'} (${hist.length})</span>
      <span class="ip-hist-actions">
        <button id="inspToggleSharedBtn" type="button" class="link-mini">${rec.shared ? 'Unmark Test IP' : 'Mark Test IP'}</button>
        ${hist.length ? '<button id="inspClearHistBtn" type="button" class="link-mini">Clear</button>' : ''}
      </span>
    </div>
    ${hist.length ? `<table class="port-mini-table"><thead><tr><th>MAC</th><th>Vendor / Name</th><th class="col-num">Seen</th><th>Last</th></tr></thead><tbody>
      ${hist.map((e) => `<tr><td class="mono">${esc(e.mac)}</td><td>${esc(e.name || e.vendor || 'Unknown')}</td><td class="col-num mono">${e.count || 1}</td><td class="mono tag-muted">${e.lastSeen ? esc(new Date(e.lastSeen).toLocaleDateString()) : '—'}</td></tr>`).join('')}
    </tbody></table>` : '<div class="tag-muted" style="font-size:11px">No device swaps recorded yet.</div>'}
  </div>`;
  el('inspToggleSharedBtn')?.addEventListener('click', async () => {
    await getApp()?.SetIPShared(h.ip, !rec.shared, '');
    toast(!rec.shared ? `${h.ip} marked as Shared / Test IP` : `${h.ip} unmarked`, 2200);
    renderInspectorIPHistory({ ...h, sharedIp: !rec.shared });
  });
  el('inspClearHistBtn')?.addEventListener('click', async () => {
    await getApp()?.ClearIPHistory(h.ip);
    toast(`Cleared device history for ${h.ip}`, 2200);
    box.innerHTML = '';
  });
}

let mvTarget = null;
function closeMacVendorModal() {
  mvTarget = null;
  el('macVendorModal')?.classList.add('hidden');
}

async function openMacVendorModal(ip) {
  const h = state.hosts.get(ip);
  if (!h || !h.mac || h.mac === '00:00:00:00:00:00') {
    toast('No valid MAC address on this host', 2200);
    return;
  }
  mvTarget = h;
  el('mvMeta').textContent = `${h.ip}  ·  ${h.mac}${h.randomizedMac ? '  ·  PRIV / Randomized' : ''}${h.vendorOverride ? '  ·  Override active' : ''}`;
  const statusEl = el('mvStatus');
  const resultsEl = el('mvResults');
  const customWrap = el('mvCustomWrap');
  const saveBtn = el('mvSaveBtn');
  const revertBtn = el('mvRevertBtn');
  statusEl.className = 'mv-status';
  statusEl.textContent = 'Querying online MAC registries (maclookup.app & macvendors.com)…';
  resultsEl.innerHTML = '';
  customWrap.classList.add('hidden');
  el('mvCustomInput').value = '';
  saveBtn.classList.add('hidden');
  revertBtn.classList.toggle('hidden', !h.vendorOverride);
  el('macVendorModal').classList.remove('hidden');

  try {
    const res = await getApp()?.CheckMACVendorOnline(h.mac, h.vendor || '');
    if (!mvTarget || mvTarget.ip !== h.ip || !res) return;
    const matches = res.matches || [];
    const foundOnline = matches.filter((m) => m.found && m.vendor);

    // Build deduplicated selectable choices (local first, then unique online matches).
    const seenKeys = new Set();
    const normKey = (s) => String(s || '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
    const localVal = res.localVendor || h.vendor || 'Unknown';
    seenKeys.add(normKey(localVal));

    let html = `<label class="mv-opt">
      <input type="radio" name="mvChoice" value="__local__" checked />
      <div class="mv-opt-body">
        <div class="mv-opt-title">${esc(localVal)} <span class="tag tag-muted">${h.vendorOverride ? 'CURRENT OVERRIDE' : 'LOCAL IEEE OUI'}</span></div>
        <div class="mv-opt-sub">Keep what is currently shown in ProbeWire</div>
      </div>
    </label>`;

    for (const m of matches) {
      const meta = [m.source, m.blockType, m.country, m.updated ? `updated ${m.updated}` : ''].filter(Boolean).join(' · ');
      if (m.found && m.vendor) {
        const k = normKey(m.vendor);
        const isDup = seenKeys.has(k);
        if (!isDup) seenKeys.add(k);
        if (!isDup) {
          html += `<label class="mv-opt">
            <input type="radio" name="mvChoice" value="${esc(m.vendor)}" ${res.different && m.vendor === res.bestOnline ? 'checked' : ''} />
            <div class="mv-opt-body">
              <div class="mv-opt-title">${esc(m.vendor)} <span class="tag tag-ok">ONLINE</span></div>
              <div class="mv-opt-sub">${esc(meta)}</div>
            </div>
          </label>`;
        } else {
          html += `<div class="mv-opt is-disabled">
            <div class="mv-opt-body">
              <div class="mv-opt-title">${esc(m.vendor)} <span class="tag tag-muted">SAME AS ABOVE</span></div>
              <div class="mv-opt-sub">${esc(meta)}</div>
            </div>
          </div>`;
        }
      } else {
        html += `<div class="mv-opt is-disabled">
          <div class="mv-opt-body">
            <div class="mv-opt-title">${esc(m.source)} <span class="tag tag-muted">${m.error ? 'ERROR' : 'NOT FOUND'}</span></div>
            <div class="mv-opt-sub">${esc(m.error || (res.randomized ? 'Randomized / private MAC — not registered to a vendor' : 'No entry found in this registry'))}</div>
          </div>
        </div>`;
      }
    }
    resultsEl.innerHTML = html;

    if (res.different) {
      statusEl.className = 'mv-status is-diff';
      statusEl.innerHTML = `<strong>Different vendor found online!</strong> Choose which name you want to keep for <span class="mono">${esc(h.mac)}</span>.`;
      customWrap.classList.remove('hidden');
      saveBtn.classList.remove('hidden');
    } else if (foundOnline.length > 0) {
      statusEl.className = 'mv-status is-match';
      statusEl.textContent = 'All responding online references match your local vendor.';
    } else {
      statusEl.className = 'mv-status';
      statusEl.textContent = res.randomized
        ? 'Locally administered / randomized MAC — online registries typically have no vendor entry.'
        : 'No better online vendor entry found (or registries unreachable).';
    }
  } catch (e) {
    if (!mvTarget || mvTarget.ip !== h.ip) return;
    statusEl.className = 'mv-status';
    statusEl.textContent = `Online lookup failed: ${e}`;
  }
}

let parkModalTarget = null;
function openParkModal(ip) {
  const h = state.hosts.get(ip);
  if (!h) return;
  parkModalTarget = h;
  el('parkHostMeta').textContent = `${h.ip}  ·  ${h.mac || 'no MAC'}${displayName(h) ? `  ·  ${displayName(h)}` : ''}`;
  el('parkNoteInput').value = h.parkedNote || '';
  el('parkNotifyChk').checked = state.settings?.monitor?.notifyParkedReturn !== false;
  el('parkModal').classList.remove('hidden');
  el('parkNoteInput').focus();
}
function closeParkModal() {
  parkModalTarget = null;
  el('parkModal')?.classList.add('hidden');
}

function renderInspectorSNMP(ip) {
  const tabBtn = el('inspTabSnmp');
  const pane = el('insp-snmp');
  if (!tabBtn || !pane) return;
  const info = state.snmpCache.get(ip);
  if (!info) {
    tabBtn.classList.add('hidden');
    pane.innerHTML = '';
    if (state.inspTab === 'snmp') {
      state.inspTab = 'overview';
      document.querySelectorAll('.insp-tab').forEach((b) => b.classList.toggle('active', b.dataset.insp === 'overview'));
      document.querySelectorAll('.insp-pane').forEach((p) => p.classList.toggle('active', p.id === 'insp-overview'));
    }
    return;
  }
  tabBtn.classList.remove('hidden');
  const ifRows = (info.interfaces || []).map((it) =>
    `<tr><td class="mono">${it.index}</td><td>${esc(it.name || '—')}</td><td class="${it.operUp ? 'c-ok' : 'c-muted'}">${it.operUp ? 'up' : 'down'}</td><td class="mono">${it.speedBps > 0 ? Math.round(it.speedBps / 1e6) + 'M' : '—'}</td></tr>`
  ).join('');
  pane.innerHTML = `<table class="kv-table">
    ${kvRow('Version', esc(`SNMP ${info.version}`), true)}
    ${info.sysName ? kvRow('sysName', esc(info.sysName), true) : ''}
    ${info.sysDescr ? kvRow('sysDescr', esc(info.sysDescr)) : ''}
    ${info.sysUpTime ? kvRow('Uptime', esc(info.sysUpTime), true) : ''}
    ${info.sysLocation ? kvRow('Location', esc(info.sysLocation)) : ''}
    ${info.sysContact ? kvRow('Contact', esc(info.sysContact)) : ''}
    ${info.pageCount > 0 ? kvRow('Page Count', Number(info.pageCount).toLocaleString(), true) : ''}
  </table>${ifRows ? `<div style="margin-top:8px;font-size:11px;font-weight:600;color:var(--text-muted)">Interfaces (${info.interfaces.length})</div><table class="kv-table" style="margin-top:4px"><tr><th>#</th><th>Name</th><th>State</th><th>Speed</th></tr>${ifRows}</table>` : ''}`;
}

async function runSNMPQuery(targetIP, comm, withIf) {
  const ip = (targetIP ?? el('toolSnmpIP')?.value ?? '').trim();
  if (!ip) { toast('Enter an IPv4 address for SNMP query'); return; }
  if (el('toolSnmpIP')) el('toolSnmpIP').value = ip;
  const community = (comm ?? el('toolSnmpComm')?.value ?? 'public').trim() || 'public';
  const includeIf = withIf ?? !!el('toolSnmpIfChk')?.checked;
  const out = el('toolSnmpOut');
  const btn = el('toolSnmpBtn');
  if (btn) { btn.disabled = true; btn.textContent = 'Querying…'; }
  if (out) out.textContent = `Querying SNMP v2c/v1 on ${ip}:161…`;
  try {
    const app = getApp();
    const res = await app?.QuerySNMP(ip, community, includeIf);
    const info = res?.sysName || res?.sysDescr || res?.sysUpTime ? res : null;
    if (!info) {
      if (out) out.textContent = `No SNMP response from ${ip} (SNMP is off or unsupported on this device — kept clean in Inspector).`;
      toast(`No SNMP response from ${ip}`, 2600);
      return;
    }
    state.snmpCache.set(ip, info);
    const lines = [
      `Host:        ${info.ip} (SNMP ${info.version})`,
      info.sysName ? `sysName:     ${info.sysName}` : '',
      info.sysDescr ? `sysDescr:    ${info.sysDescr}` : '',
      info.sysUpTime ? `sysUpTime:   ${info.sysUpTime}` : '',
      info.sysLocation ? `sysLocation: ${info.sysLocation}` : '',
      info.sysContact ? `sysContact:  ${info.sysContact}` : '',
      info.pageCount > 0 ? `Page Count:  ${Number(info.pageCount).toLocaleString()}` : ''
    ].filter(Boolean);
    if ((info.interfaces || []).length) {
      lines.push('', `Interfaces (${info.interfaces.length}):`);
      for (const it of info.interfaces.slice(0, 24)) {
        const spd = it.speedBps > 0 ? `${Math.round(it.speedBps / 1e6)} Mbps` : '—';
        lines.push(`  #${it.index}  ${(it.name || '').padEnd(20)}  ${it.operUp ? 'UP  ' : 'DOWN'}  ${spd}${it.mac ? '  ' + it.mac : ''}`);
      }
    }
    if (out) out.textContent = lines.join('\n');
    if (el('toolSnmpArpChk')?.checked) {
      try {
        const enriched = await app?.EnrichRemoteMACsFromRouter(ip, community);
        if (out) out.textContent += `\n\nRouter ARP enrichment: updated ${enriched || 0} remote host(s) with MAC/Vendor.`;
        if (enriched > 0) toast(`Enriched ${enriched} remote host(s) from router ARP`, 3000);
      } catch (ae) {
        if (out) out.textContent += `\n\nRouter ARP error: ${ae}`;
      }
    }
    if (state.selectedIP === ip) renderInspectorSNMP(ip);
    toast(`SNMP ${info.version} info loaded for ${ip}`, 2600);
  } catch (e) {
    if (out) out.textContent = `SNMP error: ${e}`;
    toast(`SNMP error: ${e}`, 3500);
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = 'Query SNMP'; }
  }
}

async function refreshEvents() {
  state.events = (await getApp()?.GetEvents()) || [];
  renderEvents();
}

function isUnreadEvent(e) {
  return !!(e && !e.acknowledged && e.type !== 'BASELINE');
}

function renderEvents() {
  const q = el('evSearchInput').value.trim().toLowerCase();
  const tf = el('evTypeFilter').value;
  const unreadOnly = !!el('evUnreadOnly')?.checked;
  const totalUnread = state.events.filter(isUnreadEvent).length;
  let rows = state.events.slice();
  if (tf) rows = rows.filter((e) => e.type === tf);
  if (unreadOnly) rows = rows.filter(isUnreadEvent);
  if (q) rows = rows.filter((e) => [e.ip, e.mac, e.name, e.vendor, e.details, e.type].join(' ').toLowerCase().includes(q));

  el('evSummaryInline').innerHTML = totalUnread > 0
    ? `${rows.length} event(s) · <span class="c-warn">${totalUnread} unread</span>`
    : `${rows.length} event(s)`;
  if (el('evAckBtn')) el('evAckBtn').disabled = totalUnread === 0;

  const tbody = el('eventsTableBody');
  const empty = el('evEmptyState');
  if (!rows.length) { tbody.innerHTML = ''; empty.classList.remove('hidden'); return; }
  empty.classList.add('hidden');
  tbody.innerHTML = rows.map((e) => {
    const unread = isUnreadEvent(e);
    const isBase = e.type === 'BASELINE';
    const rowCls = unread ? 'ev-row-unread' : (isBase ? '' : 'ev-row-read');
    const dotCls = isBase ? 'ev-dot is-baseline' : (unread ? 'ev-dot is-unread' : 'ev-dot');
    const dotTitle = isBase ? 'Baseline (informational)' : (unread ? 'Outstanding (unread) — click to mark read' : 'Read — click to mark unread');
    const badge = unread ? '<span class="ev-unread-badge">UNREAD</span>' : '';
    return `<tr class="${rowCls}" data-ev-id="${e.id}" data-ev-unread="${unread ? '1' : '0'}" title="${isBase ? '' : 'Double-click or click dot to toggle read/unread'}">
      <td class="col-ev-state"><button type="button" class="ev-dot-btn" data-ev-toggle="${e.id}" title="${dotTitle}" aria-label="${dotTitle}" ${isBase ? 'disabled' : ''}><span class="${dotCls}"></span></button></td>
      <td class="mono">${esc(e.timestamp ? new Date(e.timestamp).toLocaleTimeString() : '—')}</td>
      <td class="col-num mono">#${e.cycle}</td>
      <td><span class="sev-pill sev-${esc(e.severity)}">${esc(e.severity)}</span></td>
      <td class="mono">${esc(e.type)}${badge}</td>
      <td class="mono">${esc(e.ip || '—')}</td>
      <td class="mono">${esc(e.mac || '—')}</td>
      <td>${esc(e.name || e.vendor || '—')}</td>
      <td>${esc(e.details)}</td>
    </tr>`;
  }).join('');
}

async function toggleEventRead(id) {
  const ev = state.events.find((x) => Number(x.id) === Number(id));
  if (!ev || ev.type === 'BASELINE') return;
  const nextAck = !ev.acknowledged;
  ev.acknowledged = nextAck;
  renderEvents();
  try {
    await getApp()?.SetEventAcknowledged?.(Number(id), nextAck);
  } catch (err) {
    ev.acknowledged = !nextAck;
    renderEvents();
    toast(`Failed to update event: ${err}`, 3000);
  }
}

function startBanner(label) {
  state.scanning = true;
  state.lockedSubnetCol = hasMultiTargetSpec() || getDistinctSubnets().length >= 2;
  state.scanStartedAt = performance.now();
  clearInterval(state.elapsedTimer);
  state.elapsedTimer = setInterval(() => { el('mElapsed').textContent = `${((performance.now() - state.scanStartedAt) / 1000).toFixed(1)}s`; }, 100);
  el('opsIdleView').classList.add('hidden');
  el('opsScanView').classList.remove('hidden');
  el('opsStrip')?.classList.remove('is-saved');
  el('monitorGridPane')?.classList.remove('is-saved');
  el('scanPhaseTag').textContent = 'PHASE 1/2';
  el('scanPhaseLabel').textContent = label;
  el('mProbed').textContent = '0/0'; el('mPct').textContent = '0%'; el('mAlive').textContent = '0'; el('mEnriched').textContent = '0'; el('mElapsed').textContent = '0.0s'; el('mCurrent').textContent = '—';
  el('scanTrackFill').style.width = '0%';
}

function stopBanner(msg, kind = 'ok') {
  state.scanning = false;
  state.lockedSubnetCol = null;
  clearInterval(state.elapsedTimer);
  state.elapsedTimer = null;
  el('opsScanView').classList.add('hidden');
  el('opsIdleView').classList.remove('hidden');
  el('scanTrackFill').style.width = '0%';
  setStatus(msg, kind, null);
  updateSummary();
}

async function startScan() {
  const app = getApp();
  if (!app || state.scanning || state.monStatus.active) return;
  const cfg = readScanConfig();
  if (!cfg.targets) return toast('Enter a target CIDR or range first', 2500);
  switchTab('monitor');
  const hasBaseline = state.monStatus.baselineSet || Array.from(state.hosts.values()).some((h) => !!h.inBaseline);
  if (!hasBaseline) state.hosts.clear();
  state.lastSummary = null;
  state.reportSource = 'none';
  state.reportAt = 0;
  startBanner(`Sweeping ${cfg.targets}…`);
  setStatus(`Scanning ${cfg.targets}…`, 'busy', 0);
  renderTable();
  try { await app.StartScan(cfg); }
  catch (err) { stopBanner(`Error: ${err}`, 'err'); toast(`Scan failed: ${err}`, 4000); }
}

async function toggleWatch() {
  const app = getApp();
  if (!app) return;
  if (state.monStatus.active) { app.StopMonitor(); setStatus('Stopping Watch…', 'busy'); return; }
  const cfg = readScanConfig();
  if (!cfg.targets) return toast('Enter a target CIDR or range first', 2500);
  const monCfg = readMonitorConfig();
  switchTab('monitor');
  try { await app.StartMonitor(cfg, monCfg); toast(`Watch started (every ${monCfg.intervalSec}s, grace ${monCfg.graceCycles})`); }
  catch (err) { toast(`Watch failed: ${err}`, 4000); }
}

async function loadFingerprintsUI() {
  const app = getApp();
  if (!app?.DetectCurrentFingerprint) return;
  try {
    const adapter = el('adapterSelect').value || '';
    const det = await app.DetectCurrentFingerprint(adapter);
    state.activeFP = det;
    updateStatusFP(det);
    el('fpCurId').textContent = det.id || '—';
    el('fpCurGw').textContent = det.gatewayIp ? `${det.gatewayIp}${det.gatewayMac ? ` (${det.gatewayMac})` : ''}` : '—';
    el('fpCurCidr').textContent = `${det.cidr || '—'}${det.ssid ? `  •  SSID: ${det.ssid}` : ''}`;
    el('fpStorePath').textContent = await app.GetFingerprintPath();
    el('fpAutoMatchChk').checked = await app.GetFingerprintAutoMatch();
    el('fpCurName').value = det.name || '';
    el('fpCurNotes').value = det.notes || '';
    el('fpCurKeep').checked = det.known ? !!det.keep : true;

    const list = (await app.ListFingerprints()) || [];
    const box = el('fpSavedList');
    if (!list.length) {
      box.innerHTML = '<div class="tag-muted" style="padding:6px;font-size:11.5px">No networks saved yet. Name the current network above and click <strong>Save / Remember Network</strong>.</div>';
      return;
    }
    box.innerHTML = list.map((r) => {
      const devCount = r.devices ? Object.keys(r.devices).length : 0;
      const isCur = det && r.id === det.id;
      const meta = [r.id, r.cidr, r.gatewayIp ? `gw ${r.gatewayIp}` : '', r.ssid ? `SSID:${r.ssid}` : '', `${devCount} device(s)`].filter(Boolean).join(' • ');
      return `
        <div class="profile-item ${isCur ? 'active' : ''}">
          <div class="profile-meta">
            <div class="profile-name">${esc(r.name || '(unnamed)')} ${r.keep ? '<span class="tag tag-ok">KEPT</span>' : '<span class="tag tag-muted">TEMP</span>'} ${isCur ? '<span class="tag">CURRENT</span>' : ''}</div>
            <div class="profile-sub mono">${esc(meta)}${r.notes ? ` — ${esc(r.notes)}` : ''}</div>
          </div>
          <div class="profile-btns">
            <button class="btn btn-sm" data-fp-keep="${esc(r.id)}" data-fp-next="${r.keep ? '0' : '1'}">${r.keep ? 'Unkeep' : 'Keep'}</button>
            <button class="btn btn-sm" data-fp-del="${esc(r.id)}">Discard</button>
          </div>
        </div>
      `;
    }).join('');
    box.querySelectorAll('[data-fp-keep]').forEach((b) => b.addEventListener('click', async () => {
      await app.SetFingerprintKeep(b.dataset.fpKeep, b.dataset.fpNext === '1');
      await loadFingerprintsUI();
    }));
    box.querySelectorAll('[data-fp-del]').forEach((b) => b.addEventListener('click', async () => {
      if (!confirm('Discard this saved network fingerprint and its stored remarks?')) return;
      await app.DeleteFingerprint(b.dataset.fpDel);
      await loadFingerprintsUI();
      toast('Network fingerprint discarded');
    }));
  } catch (e) {
    toast(`Fingerprint error: ${e}`, 3500);
  }
}

function updateStatusFP(det) {
  const btn = el('statusFpBtn');
  if (!btn || !det?.id) return;
  btn.textContent = det.known && det.name ? `Net: ${det.name}` : `Net: ${det.id}`;
  btn.title = `Fingerprint ${det.id} (${det.cidr}${det.gatewayMac ? ', gw ' + det.gatewayMac : ''}) — click to manage`;
}

// Options window open/save
async function openOptionsWindow(category = 'general') {
  state.settings = await getApp()?.GetSettings();
  state.profiles = await getApp()?.ListProfiles();
  applySettingsToOptionsUI(state.settings);
  renderProfilesUI();
  el('dataPathDisplay').value = await getApp()?.GetDataPath();
  el('newProfTargets').value = el('targetsInput').value.trim();
  await loadFingerprintsUI();
  switchPrefsCat(category);
  el('optionsWindow').classList.remove('hidden');
}

async function saveOptions(closeAfter = false) {
  const next = readSettingsFromOptionsUI();
  applyTheme(next.theme, next.density);
  el('groupByColorChk').checked = !!next.groupByColor;
  state.settings = next;
  await getApp()?.SaveSettings(next);
  renderTable();
  toast('Options saved');
  if (closeAfter) el('optionsWindow').classList.add('hidden');
}

// Host Diagnostic Window
function applyDiagBounds() {
  const win = el('diagWindow');
  const b = state.settings?.diagWindow;
  if (!win || !b || b.width < 320 || b.height < 240) return;
  const w = Math.min(b.width, Math.max(440, window.innerWidth - 16));
  const h = Math.min(b.height, Math.max(320, window.innerHeight - 16));
  const x = Math.max(4, Math.min(window.innerWidth - w - 4, b.x));
  const y = Math.max(4, Math.min(window.innerHeight - 60, b.y));
  win.style.transform = 'none';
  win.style.left = `${Math.round(x)}px`;
  win.style.top = `${Math.round(y)}px`;
  win.style.width = `${Math.round(w)}px`;
  win.style.height = `${Math.round(h)}px`;
}

let diagSaveTimer = null;
function scheduleSaveDiagBounds() {
  clearTimeout(diagSaveTimer);
  diagSaveTimer = setTimeout(async () => {
    const win = el('diagWindow');
    if (!win || win.classList.contains('hidden')) return;
    const r = win.getBoundingClientRect();
    if (r.width < 320 || r.height < 240) return;
    state.settings.diagWindow = {
      x: Math.round(r.left),
      y: Math.round(r.top),
      width: Math.round(r.width),
      height: Math.round(r.height),
      maximized: false
    };
    try { await getApp()?.SaveSettings(state.settings); } catch {}
  }, 250);
}

function openDiagWindow(targetIP = '', autoStart = false, tcpPort = '') {
  el('diagWindow').classList.remove('hidden');
  applyDiagBounds();
  if (targetIP) el('diagTarget').value = targetIP;
  if (tcpPort !== '') el('diagPort').value = tcpPort;
  if (!el('diagTarget').value.trim()) {
    const a = activeAdapterObj();
    if (a?.gateway) el('diagTarget').value = a.gateway;
  }
  el('diagTarget').focus();
  if (autoStart && el('diagTarget').value.trim()) startDiag();
}

function clearDiag() {
  state.diagSamples = []; state.diagStats = null;
  el('diagLogBody').innerHTML = ''; el('diagSpark').innerHTML = '';
  el('diagVerdictBadge').textContent = state.diagRunning ? 'TESTING' : 'READY'; el('diagVerdictBadge').className = 'tag';
  el('dsRel').textContent = '—'; el('dsCounts').textContent = '0 / 0 / 0'; el('dsLoss').textContent = '—';
  el('dsRtt').textContent = '—'; el('dsJitter').textContent = '—'; el('dsStreaks').textContent = '0 / 0'; el('dsMac').textContent = '—';
  el('diagLastEvent').textContent = '';
}

function renderDiagSpark() {
  const svg = el('diagSpark');
  const samples = state.diagSamples.slice(-80);
  if (!samples.length) { svg.innerHTML = ''; return; }
  const w = 600, h = 76;
  const maxRtt = Math.max(20, ...samples.map((s) => s.icmpOk ? s.rttMs : 0));
  const step = w / Math.max(samples.length, 40);
  const bw = Math.max(2, step - 1.5);
  svg.innerHTML = samples.map((s, i) => {
    const x = i * step;
    if (!s.reachable) return `<rect x="${x.toFixed(1)}" y="4" width="${bw.toFixed(1)}" height="${h - 6}" fill="#d13438" opacity="0.85" />`;
    const bh = Math.max(5, Math.min(h - 6, ((s.icmpOk ? s.rttMs : 2) / maxRtt) * (h - 8)));
    const col = s.icmpOk ? (s.rttMs < 20 ? '#3fb950' : (s.rttMs < 80 ? '#d29922' : '#f0883e')) : '#4fa3e3';
    return `<rect x="${x.toFixed(1)}" y="${(h - 2 - bh).toFixed(1)}" width="${bw.toFixed(1)}" height="${bh.toFixed(1)}" fill="${col}" />`;
  }).join('');
}

function updateDiagUI(sample, st) {
  state.diagStats = st;
  el('diagVerdictBadge').textContent = st.verdict.toUpperCase();
  el('diagVerdictBadge').className = 'tag ' + (
    st.conflictDetected ? 'tag-err'
      : (st.verdict === 'Stable' || st.verdict === 'Good' ? 'tag-ok'
        : (st.verdict.includes('Unstable') || st.verdict.includes('Unreachable') ? 'tag-warn' : ''))
  );
  el('diagStatusDot').className = 'status-dot ' + (st.conflictDetected ? 'err' : (st.online ? 'ok' : (st.running ? 'err' : 'idle')));
  el('dsRel').textContent = `${st.reliabilityPct.toFixed(1)}%`;
  el('dsCounts').textContent = `${st.sent} / ${st.received} / ${st.lost}`;
  el('dsLoss').textContent = `${st.lossPct.toFixed(1)}%`;
  el('dsRtt').textContent = st.icmpReceived > 0 ? `${st.minMs} / ${st.avgMs} / ${st.maxMs} ms` : '—';
  el('dsJitter').textContent = st.icmpReceived > 1 ? `${st.jitterMs} ms` : '—';
  el('dsStreaks').textContent = `${st.maxOutageStreak} / ${st.stateChanges}`;
  if ((st.observedMacs || []).length > 1) {
    el('dsMac').textContent = `CONFLICT: ${st.observedMacs.join(' vs ')}`;
  } else {
    el('dsMac').textContent = st.lastMac ? `${st.lastMac} (${st.lastVendor || 'Unknown'})` : '—';
  }

  if (sample) {
    state.diagSamples.push(sample);
    if (state.diagSamples.length > 500) state.diagSamples.shift();
    if (sample.event === 'ip_conflict') {
      el('diagLastEvent').textContent = `IP CONFLICT DETECTED at ${new Date(sample.timestamp).toLocaleTimeString()}`;
      toast(`IP CONFLICT detected on ${sample.ip}!`, 5000);
    } else if (sample.event === 'came_online') {
      el('diagLastEvent').textContent = `CAME ONLINE ${new Date(sample.timestamp).toLocaleTimeString()}`;
      toast(`Host ${sample.ip} came ONLINE!`);
    } else if (sample.event === 'went_offline') {
      el('diagLastEvent').textContent = `WENT OFFLINE ${new Date(sample.timestamp).toLocaleTimeString()}`;
      toast(`Host ${sample.ip} went OFFLINE!`);
    }

    const tr = document.createElement('tr');
    tr.className = sample.event === 'ip_conflict' ? 'diag-conflict'
      : (sample.event === 'came_online' ? 'diag-came-online'
        : (sample.event === 'went_offline' ? 'diag-went-offline'
          : (!sample.reachable ? 'diag-lost' : '')));
    tr.innerHTML = `<td class="mono">${esc(new Date(sample.timestamp).toLocaleTimeString())}</td><td class="col-num mono">${sample.seq}</td><td class="mono ${sample.reachable ? 'c-ok' : 'c-err'}">${sample.reachable ? 'OK' : 'LOST'}</td><td class="col-num mono">${sample.icmpOk ? `${sample.rttMs.toFixed(1)} ms` : 'timeout'}</td><td class="col-num mono">${sample.ttl || '—'}</td><td class="mono">${esc(sample.arpOk ? sample.mac : '—')}</td><td class="mono">${esc(sample.tcpState ? `${sample.tcpState}${sample.tcpMs ? ` (${sample.tcpMs}ms)` : ''}` : '—')}</td><td class="mono">${esc(sample.event ? sample.event.toUpperCase() : '')}</td>`;
    const body = el('diagLogBody'); body.prepend(tr); while (body.children.length > 200) body.removeChild(body.lastChild);
    renderDiagSpark();
  }
}

async function startDiag() {
  const target = el('diagTarget').value.trim();
  if (!target) return toast('Enter an IPv4 address or hostname', 2500);
  clearDiag(); state.diagRunning = true;
  el('diagStartBtn').classList.add('hidden'); el('diagStopBtn').classList.remove('hidden');
  el('diagStatusDot').className = 'status-dot busy';
  try {
    await getApp()?.StartDiag({ target, count: Number(el('diagCount').value) || 0, intervalMs: Number(el('diagInterval').value) || 1000, timeoutMs: Number(el('diagTimeout').value) || 1000, checkArp: el('diagArp').checked, tcpPort: Number(el('diagPort').value) || 0 });
  } catch (err) {
    state.diagRunning = false; el('diagStartBtn').classList.remove('hidden'); el('diagStopBtn').classList.add('hidden'); toast(`${err}`, 4000);
  }
}

function stopDiag() {
  getApp()?.StopDiag(); state.diagRunning = false;
  el('diagStartBtn').classList.remove('hidden'); el('diagStopBtn').classList.add('hidden'); el('diagStatusDot').className = 'status-dot idle';
}

function makeDraggable(win, handle) {
  let sx = 0, sy = 0, ox = 0, oy = 0, dragging = false;
  handle.addEventListener('mousedown', (e) => {
    if (e.target.closest('button')) return;
    dragging = true;
    const rect = win.getBoundingClientRect();
    win.style.transform = 'none'; win.style.left = `${rect.left}px`; win.style.top = `${rect.top}px`;
    sx = e.clientX; sy = e.clientY; ox = rect.left; oy = rect.top;
  });
  window.addEventListener('mousemove', (e) => {
    if (!dragging) return;
    win.style.left = `${Math.max(0, Math.min(window.innerWidth - 120, ox + (e.clientX - sx)))}px`;
    win.style.top = `${Math.max(0, Math.min(window.innerHeight - 60, oy + (e.clientY - sy)))}px`;
  });
  window.addEventListener('mouseup', () => {
    if (dragging) {
      dragging = false;
      if (win.id === 'diagWindow') scheduleSaveDiagBounds();
    }
  });
  if (win.id === 'diagWindow' && typeof ResizeObserver !== 'undefined') {
    new ResizeObserver(() => {
      if (!win.classList.contains('hidden')) scheduleSaveDiagBounds();
    }).observe(win);
  }
}

// --- Interactive Network Topology View (v0.9.0) ---
const TOPO_COLORS = {
  state: {
    online: '#2ea043', baseline: '#2ea043', new: '#d29922', changed: '#3b82f6',
    missing: '#ea580c', offline: '#d13438', synthetic: '#6b7280'
  },
  tag: {
    red: '#ef4444', orange: '#ea580c', amber: '#f59e0b', yellow: '#eab308',
    lime: '#84cc16', green: '#22c55e', teal: '#0d9488', cyan: '#06b6d4',
    sky: '#0284c7', blue: '#3b82f6', indigo: '#6366f1', purple: '#a855f7',
    pink: '#ec4899', brown: '#9a6539', gray: '#71717a', '': '#52525b'
  },
  type: {
    wan: '#3b82f6', router: '#2563eb', switch: '#0284c7', ap: '#06b6d4',
    server: '#8b5cf6', nas: '#a855f7', vm: '#6366f1', printer: '#64748b',
    pc: '#22c55e', camera: '#f59e0b', iot: '#14b8a6', media: '#ec4899',
    mobile: '#94a3b8', unknown: '#71717a'
  }
};

function topoAccentColor(n, mode) {
  if (n.deviceType === 'wan') return '#3b82f6';
  if (n.synthetic) return '#6b7280';
  if (mode === 'tag') return TOPO_COLORS.tag[n.color || ''] || '#52525b';
  if (mode === 'type') return TOPO_COLORS.type[n.deviceType || 'unknown'] || '#71717a';
  return TOPO_COLORS.state[n.monitorState || (n.online ? 'online' : 'offline')] || '#52525b';
}

function topoGlyph(dt) {
  switch (dt) {
    case 'wan': return '<circle cx="11" cy="11" r="6.5"/><path d="M4.5 11h13M11 4.5c2.2 2 2.2 11 0 13M11 4.5c-2.2 2-2.2 11 0 13"/>';
    case 'segment': return '<path d="M2.5 11h17M6 7.5v7M11 7.5v7M16 7.5v7"/>';
    case 'router': return '<rect x="3" y="9" width="16" height="7" rx="1.4"/><path d="M7 9V5.5M15 9V5.5M6.5 12.5h.01M10 12.5h.01"/>';
    case 'switch': return '<rect x="2.5" y="8" width="17" height="6" rx="1.2"/><path d="M6 11h.01M9.5 11h.01M13 11h.01M16.5 11h.01"/>';
    case 'ap': return '<path d="M5.5 10.5a8 8 0 0 1 11 0M7.8 13a4.6 4.6 0 0 1 6.4 0"/><circle cx="11" cy="16" r="1.2" fill="currentColor" stroke="none"/>';
    case 'server':
    case 'nas':
    case 'vm': return '<rect x="4" y="4" width="14" height="5.5" rx="1"/><rect x="4" y="12" width="14" height="5.5" rx="1"/><path d="M7 6.8h.01M7 14.8h.01"/>';
    case 'printer': return '<path d="M7 8V4h8v4M5 8h12a1.5 1.5 0 0 1 1.5 1.5V14H15v4H7v-4H3.5V9.5A1.5 1.5 0 0 1 5 8z"/>';
    case 'camera': return '<rect x="3" y="7" width="11.5" height="8" rx="1.2"/><path d="M14.5 9.5L19 7v8l-4.5-2.5"/>';
    case 'mobile': return '<rect x="7" y="3.5" width="8" height="15" rx="1.4"/><path d="M10.5 15.8h1"/>';
    case 'pc': return '<rect x="3.5" y="4.5" width="15" height="10" rx="1.2"/><path d="M8 17.5h6M11 14.5v3"/>';
    case 'iot': return '<rect x="6" y="6" width="10" height="10" rx="1.4"/><path d="M9 3v3M13 3v3M9 16v3M13 16v3M3 9h3M3 13h3M16 9h3M16 13h3"/>';
    default: return '<circle cx="11" cy="11" r="6"/><path d="M11 8.5v3M11 13.8h.01"/>';
  }
}

function selectedTopoHost() {
  if (!state.topoSelectedId || !state.topoGraph) return null;
  const n = (state.topoGraph.nodes || []).find((x) => x.id === state.topoSelectedId);
  if (!n || n.synthetic || !n.ip) return null;
  return state.hosts.get(n.ip) || null;
}

async function refreshTopology(forceFit, manual = false) {
  const app = getApp();
  if (!app?.BuildTopology) return;
  const btn = el('topoRefreshBtn');
  const sumEl = el('topoSummaryInline');
  const startedAt = performance.now();
  if (manual && btn) {
    btn.disabled = true;
    btn.classList.add('is-busy');
    btn.textContent = 'Refreshing…';
  }
  if (manual && sumEl) sumEl.textContent = 'Refreshing map…';
  try {
    const g = await app.BuildTopology();
    if (manual) {
      const elapsed = performance.now() - startedAt;
      if (elapsed < 220) await new Promise((r) => setTimeout(r, 220 - elapsed));
    }
    state.topoGraph = g;
    if (el('tabTopoCount')) el('tabTopoCount').textContent = String(g?.totalHosts || 0);
    applyReportModeUI();
    renderTopologySVG();
    if (forceFit || (!state.topoFirstFitDone && (g?.nodes?.length || 0) > 0)) {
      fitTopologyView();
      state.topoFirstFitDone = true;
    }
    if (state.topoSelectedId) renderTopoDetail(state.topoSelectedId);
    if (manual && sumEl) {
      const t = new Date().toLocaleTimeString();
      sumEl.textContent = `${sumEl.textContent} · Updated ${t}`;
      sumEl.classList.remove('topo-flash');
      void sumEl.offsetWidth;
      sumEl.classList.add('topo-flash');
      toast(
        g?.totalHosts
          ? `Topology refreshed — ${g.totalHosts} host(s) (${g.onlineHosts} online)`
          : 'Topology refreshed — no hosts loaded yet (run Scan first)',
        2400
      );
    }
  } catch (e) {
    toast(`Topology error: ${e}`, 3000);
  } finally {
    if (manual && btn) {
      btn.disabled = false;
      btn.classList.remove('is-busy');
      btn.textContent = 'Refresh';
    }
  }
}

function topoTrunc(s, max) {
  const str = String(s || '');
  return str.length > max ? `${str.slice(0, max - 1)}…` : str;
}

function renderTopologySVG() {
  const svg = el('topoSvg');
  const empty = el('topoEmptyState');
  const sumEl = el('topoSummaryInline');
  if (!svg) return;
  const g = state.topoGraph;
  if (!g || !(g.nodes || []).length) {
    svg.innerHTML = '';
    empty?.classList.remove('hidden');
    if (sumEl) sumEl.textContent = 'No hosts loaded';
    return;
  }
  empty?.classList.add('hidden');
  const mode = el('topoColorMode')?.value || 'state';
  const onlineOnly = !!el('topoOnlineOnly')?.checked;
  const q = (el('topoSearchInput')?.value || '').trim().toLowerCase();

  const visibleNodes = g.nodes.filter((n) => {
    if (n.synthetic || n.tier <= 1) return true;
    return onlineOnly ? !!n.online : true;
  });
  const visSet = new Set(visibleNodes.map((n) => n.id));
  const visibleEdges = (g.edges || []).filter((e) => visSet.has(e.from) && visSet.has(e.to));

  const dupTxt = g.dupMacCount > 0 ? ` · ${g.dupMacCount} dup-MAC` : '';
  const linkStats = [
    g.verifiedLinks > 0 ? `${g.verifiedLinks} verified` : '',
    g.pinnedLinks > 0 ? `${g.pinnedLinks} pinned` : '',
    g.logicalLinks > 0 ? `${g.logicalLinks} logical` : ''
  ].filter(Boolean).join(', ');
  if (sumEl) sumEl.textContent = `${g.totalHosts} host(s) · ${g.onlineHosts} online${linkStats ? ` · ${linkStats}` : ''}${dupTxt}`;

  const NODE_W = 172;
  const NODE_H = 54;
  const GAP_X = 24;
  const GAP_Y = 20;
  const TIER_GAP = 54;
  const TIER_NAMES = { 0: 'Uplink', 1: 'Gateway', 2: 'Core Infra', 3: 'Servers & NAS', 4: 'Endpoints & IoT' };

  const byTier = new Map([[0, []], [1, []], [2, []], [3, []], [4, []]]);
  for (const n of visibleNodes) {
    if (!byTier.has(n.tier)) byTier.set(n.tier, []);
    byTier.get(n.tier).push(n);
  }

  const maxPerRow = 6;
  let maxRowW = NODE_W;
  const tierLayout = [];
  let cursorY = 34;

  for (const tier of [0, 1, 2, 3, 4]) {
    const list = byTier.get(tier) || [];
    if (!list.length) continue;
    const cols = Math.min(maxPerRow, Math.max(1, list.length));
    const rows = Math.ceil(list.length / cols);
    const rowW = cols * NODE_W + (cols - 1) * GAP_X;
    if (rowW > maxRowW) maxRowW = rowW;
    tierLayout.push({ tier, list, cols, rows, startY: cursorY });
    cursorY += rows * NODE_H + (rows - 1) * GAP_Y + TIER_GAP;
  }

  const totalW = Math.max(760, maxRowW + 140);
  const totalH = Math.max(360, cursorY + 24);
  state.topoBounds = { w: totalW, h: totalH };

  const pos = new Map();
  const tierLabels = [];
  for (const t of tierLayout) {
    tierLabels.push({ y: t.startY + 14, name: TIER_NAMES[t.tier] || `Tier ${t.tier}` });
    for (let r = 0; r < t.rows; r++) {
      const slice = t.list.slice(r * t.cols, (r + 1) * t.cols);
      const rw = slice.length * NODE_W + (slice.length - 1) * GAP_X;
      const startX = (totalW - rw) / 2;
      const y = t.startY + r * (NODE_H + GAP_Y);
      slice.forEach((n, c) => {
        pos.set(n.id, { x: startX + c * (NODE_W + GAP_X), y, cx: startX + c * (NODE_W + GAP_X) + NODE_W / 2, top: y, bottom: y + NODE_H });
      });
    }
  }

  const edgeParts = visibleEdges.map((e) => {
    const a = pos.get(e.from);
    const b = pos.get(e.to);
    if (!a || !b) return '';
    if (e.kind === 'dup-mac') {
      const midX = (a.cx + b.cx) / 2;
      const midY = Math.min(a.top, b.top) - 18;
      return `<path class="topo-edge topo-edge-dup-mac" d="M ${a.cx} ${a.top} Q ${midX} ${midY} ${b.cx} ${b.top}"><title>Shared / Duplicate MAC</title></path>`;
    }
    const midY = (a.bottom + b.top) / 2;
    let cls = 'topo-edge topo-edge-logical';
    if (e.confidence === 'verified') cls = 'topo-edge topo-edge-verified';
    else if (e.confidence === 'pinned') cls = 'topo-edge topo-edge-pinned';
    else if (e.kind === 'uplink') cls = 'topo-edge topo-edge-uplink';
    let pill = '';
    if (e.label && (e.confidence === 'verified' || e.confidence === 'pinned')) {
      const lx = (a.cx + b.cx) / 2;
      const ly = midY;
      const txt = topoTrunc(e.label, 18);
      const pw = Math.max(36, txt.length * 5.6 + 10);
      const pCls = e.confidence === 'verified' ? 'is-verified' : 'is-pinned';
      pill = `<rect class="topo-edge-pill-bg ${pCls}" x="${(lx - pw / 2).toFixed(1)}" y="${(ly - 8).toFixed(1)}" width="${pw.toFixed(1)}" height="15" rx="3" /><text class="topo-edge-pill-text" x="${lx.toFixed(1)}" y="${(ly + 2.5).toFixed(1)}" text-anchor="middle">${esc(txt)}</text>`;
    }
    return `<path class="${cls}" d="M ${a.cx} ${a.bottom} C ${a.cx} ${midY}, ${b.cx} ${midY}, ${b.cx} ${b.top}"><title>${esc(`${e.confidence || 'logical'}${e.label ? ': ' + e.label : ''}${e.source ? ' (' + e.source + ')' : ''}`)}</title></path>${pill}`;
  });

  const nodeParts = visibleNodes.map((n) => {
    const p = pos.get(n.id);
    if (!p) return '';
    const accent = topoAccentColor(n, mode);
    const hay = [n.label, n.ip, n.subnet, n.mac, n.vendor, n.deviceType, n.hostname, n.monitorState].join(' ').toLowerCase();
    const isMatch = q ? hay.includes(q) : false;
    const isDim = q && !isMatch && n.tier > 1;
    const sel = state.topoSelectedId === n.id;
    const cls = ['topo-node', n.deviceType === 'segment' ? 'topo-node-segment' : '', sel ? 'is-selected' : '', isDim ? 'is-dimmed' : '', isMatch ? 'is-match' : ''].filter(Boolean).join(' ');
    const badge = n.isGateway ? 'GW' : (n.isSelf ? 'SELF' : (n.duplicateMac ? 'DUP' : (n.monitorState === 'new' ? 'NEW' : (!n.synthetic && !n.online ? 'OFF' : ''))));
    const badgeFill = badge === 'GW' ? '#16a34a' : (badge === 'SELF' ? '#0284c7' : (badge === 'DUP' ? '#9333ea' : (badge === 'NEW' ? '#d29922' : (badge === 'OFF' ? '#dc2626' : '#0e639c'))));
    const rttStr = (!n.synthetic && n.rttMs > 0) ? `${n.rttMs.toFixed(n.rttMs < 10 ? 1 : 0)}ms` : '';
    const sub = n.deviceType === 'segment' ? (n.subnet ? 'Subnet segment' : 'Logical L2 bus') : (n.ip && n.ip !== n.label ? n.ip : (n.deviceType === 'wan' ? 'External' : (n.vendor ? topoTrunc(n.vendor, 20) : n.deviceType)));

    return `<g class="${cls}" data-topo-id="${esc(n.id)}" transform="translate(${p.x}, ${p.y})">
      <rect class="topo-node-box" width="${NODE_W}" height="${NODE_H}" rx="4" />
      <rect width="4" height="${NODE_H}" rx="2" fill="${accent}" />
      <g class="topo-glyph" transform="translate(10, 16)">${topoGlyph(n.deviceType)}</g>
      <text class="topo-label" x="36" y="21">${esc(topoTrunc(n.label, badge ? 14 : 18))}</text>
      <text class="topo-sub" x="36" y="37">${esc(topoTrunc(sub, 19))}</text>
      ${rttStr ? `<text class="topo-rtt" x="${NODE_W - 8}" y="48" text-anchor="end">${esc(rttStr)}</text>` : ''}
      ${badge ? `<rect x="${NODE_W - 36}" y="8" width="28" height="13" rx="2" fill="${badgeFill}" /><text class="topo-badge-text" x="${NODE_W - 22}" y="17.5" text-anchor="middle" fill="#ffffff">${badge}</text>` : ''}
      <title>${esc(`${n.label}${n.ip ? ' (' + n.ip + ')' : ''}${n.vendor ? ' — ' + n.vendor : ''} [${n.deviceType}]`)}</title>
    </g>`;
  });

  const labelParts = tierLabels.map((l) => `<text class="topo-tier-label" x="14" y="${l.y}">${esc(l.name)}</text>`);
  const { x, y, scale } = state.topoView;
  svg.setAttribute('viewBox', `0 0 ${totalW} ${totalH}`);
  svg.innerHTML = `<g id="topoViewport" transform="translate(${x.toFixed(1)}, ${y.toFixed(1)}) scale(${scale.toFixed(3)})">
    ${labelParts.join('')}
    <g class="topo-edges">${edgeParts.join('')}</g>
    <g class="topo-nodes">${nodeParts.join('')}</g>
  </g>`;

  if (el('topoZoomLabel')) el('topoZoomLabel').textContent = `${Math.round(scale * 100)}%`;

  svg.querySelectorAll('.topo-node').forEach((nodeEl) => {
    nodeEl.addEventListener('click', (ev) => {
      ev.stopPropagation();
      const id = nodeEl.dataset.topoId;
      state.topoSelectedId = id;
      svg.querySelectorAll('.topo-node').forEach((el2) => el2.classList.toggle('is-selected', el2.dataset.topoId === id));
      renderTopoDetail(id);
    });
    nodeEl.addEventListener('dblclick', (ev) => {
      ev.stopPropagation();
      const id = nodeEl.dataset.topoId;
      const n = (state.topoGraph?.nodes || []).find((x) => x.id === id);
      if (n && !n.synthetic && n.ip) {
        const h = state.hosts.get(n.ip);
        if (h) getApp()?.OpenURL(webUrlForHost(h));
      }
    });
  });
}

function renderTopoDetail(id) {
  const pane = el('topoDetailPane');
  const n = (state.topoGraph?.nodes || []).find((x) => x.id === id);
  if (!pane || !n) { pane?.classList.add('hidden'); return; }
  pane.classList.remove('hidden');
  el('topoDetTitle').textContent = n.label;
  el('topoDetSub').textContent = n.ip || (n.synthetic ? 'Logical anchor' : n.mac || '—');
  const ports = (n.openPorts || []).length ? n.openPorts.join(', ') : '—';
  const rel = n.watchTotal > 0 ? `${n.reliabilityPct}% (${n.watchTotal} runs)` : '—';
  const pinSection = (!n.synthetic && n.ip) ? (() => {
    const parents = (state.topoGraph?.nodes || [])
      .filter((x) => !x.synthetic && x.ip && x.ip !== n.ip)
      .sort((a, b) => {
        const ra = ['router', 'switch', 'ap'].includes(a.deviceType) ? 0 : 1;
        const rb = ['router', 'switch', 'ap'].includes(b.deviceType) ? 0 : 1;
        return ra - rb || String(a.label).localeCompare(String(b.label));
      });
    const opts = ['<option value="">LAN Segment (Auto / Unverified)</option>']
      .concat(parents.map((p) => {
        const sel = (n.uplinkParent && (n.uplinkParent === p.ip || n.uplinkParent === p.mac)) ? 'selected' : '';
        return `<option value="${esc(p.ip)}" ${sel}>[${esc((p.deviceType || '').toUpperCase())}] ${esc(p.label)} (${esc(p.ip)})</option>`;
      })).join('');
    return `<div class="topo-pin-box">
      <label for="topoPinParent">Connected To (Saved per Profile)</label>
      <select id="topoPinParent">${opts}</select>
      <label for="topoPinPort">Port / Link Label (optional)</label>
      <input id="topoPinPort" type="text" class="mono" value="${esc(n.uplinkPort || '')}" placeholder="e.g. Port 7, ether3, Wi-Fi 5G" />
      <div class="topo-pin-actions">
        <button id="topoPinSaveBtn" type="button" class="btn btn-sm btn-primary">Save Link</button>
        <button id="topoPinClearBtn" type="button" class="btn btn-sm">Clear</button>
      </div>
    </div>`;
  })() : '';
  el('topoDetBody').innerHTML = `<table class="kv-table">
    ${kvRow('State', esc((n.monitorState || (n.online ? 'online' : 'offline')).toUpperCase()))}
    ${kvRow('Type', esc(n.deviceType || 'unknown'), true)}
    ${kvRow('IP', esc(n.ip || '—'), true)}
    ${kvRow('MAC', esc(n.mac || '—') + (n.duplicateMac ? ' <span class="tag tag-dup-mac">DUP MAC</span>' : ''), true)}
    ${kvRow('Vendor', esc(n.vendor || '—'))}
    ${kvRow('RTT', n.rttMs > 0 ? n.rttMs.toFixed(1) + ' ms' : '—', true)}
    ${kvRow('Reliability', esc(rel), true)}
    ${kvRow('Open Ports', esc(ports), true)}
  </table>${pinSection}`;
  el('topoPinSaveBtn')?.addEventListener('click', async () => {
    const parent = el('topoPinParent')?.value || '';
    const port = el('topoPinPort')?.value.trim() || '';
    try {
      await getApp()?.SetHostUplink?.(n.mac || '', n.ip, parent, port);
      const h = state.hosts.get(n.ip);
      if (h) { h.uplinkParent = parent; h.uplinkPort = port; }
      await refreshTopology(false, false);
      toast(parent ? `Pinned ${n.label} → ${parent}${port ? ` (${port})` : ''}` : `Cleared pinned link for ${n.label}`, 2600);
    } catch (e) { toast(`Save link failed: ${e}`, 3500); }
  });
  el('topoPinClearBtn')?.addEventListener('click', async () => {
    try {
      await getApp()?.SetHostUplink?.(n.mac || '', n.ip, '', '');
      const h = state.hosts.get(n.ip);
      if (h) { h.uplinkParent = ''; h.uplinkPort = ''; }
      await refreshTopology(false, false);
      toast(`Cleared pinned link for ${n.label}`, 2200);
    } catch (e) { toast(`Clear link failed: ${e}`, 3500); }
  });
  const disabled = !!(n.synthetic || !n.ip);
  ['topoActWeb', 'topoActDiag', 'topoActEdit', 'topoActConflict', 'topoActMonitor'].forEach((bid) => {
    if (el(bid)) el(bid).disabled = disabled;
  });
}

function applyTopoTransform() {
  const vp = document.getElementById('topoViewport');
  if (vp) vp.setAttribute('transform', `translate(${state.topoView.x.toFixed(1)}, ${state.topoView.y.toFixed(1)}) scale(${state.topoView.scale.toFixed(3)})`);
  if (el('topoZoomLabel')) el('topoZoomLabel').textContent = `${Math.round(state.topoView.scale * 100)}%`;
}

function zoomTopologyBy(factor) {
  const next = Math.min(2.6, Math.max(0.35, state.topoView.scale * factor));
  const { w, h } = state.topoBounds;
  const cx = w / 2, cy = h / 2;
  const ratio = next / state.topoView.scale;
  state.topoView.x = cx - (cx - state.topoView.x) * ratio;
  state.topoView.y = cy - (cy - state.topoView.y) * ratio;
  state.topoView.scale = next;
  applyTopoTransform();
}

function fitTopologyView() {
  state.topoView = { x: 0, y: 0, scale: 1 };
  applyTopoTransform();
}

function bindTopologyPanZoom() {
  const wrap = el('topoCanvasWrap');
  const svg = el('topoSvg');
  if (!wrap || !svg) return;
  let dragging = false, startX = 0, startY = 0, origX = 0, origY = 0;

  wrap.addEventListener('pointerdown', (e) => {
    if (e.target.closest('.topo-node') || e.button !== 0) return;
    dragging = true;
    wrap.classList.add('is-panning');
    startX = e.clientX; startY = e.clientY;
    origX = state.topoView.x; origY = state.topoView.y;
    wrap.setPointerCapture(e.pointerId);
  });
  wrap.addEventListener('pointermove', (e) => {
    if (!dragging) return;
    const rect = svg.getBoundingClientRect();
    const kx = rect.width ? (state.topoBounds.w / rect.width) : 1;
    const ky = rect.height ? (state.topoBounds.h / rect.height) : 1;
    state.topoView.x = origX + (e.clientX - startX) * kx;
    state.topoView.y = origY + (e.clientY - startY) * ky;
    applyTopoTransform();
  });
  const endDrag = () => { dragging = false; wrap.classList.remove('is-panning'); };
  wrap.addEventListener('pointerup', endDrag);
  wrap.addEventListener('pointercancel', endDrag);
  wrap.addEventListener('wheel', (e) => {
    e.preventDefault();
    const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;
    zoomTopologyBy(factor);
  }, { passive: false });
}

// ── Context-Sensitive ? Help Popover ─────────────────────────────────────────
const HELP_CONTENT = {
  profile: {
    title: 'Scan Depth (Speed vs. Detail)',
    html: `
      <p>Controls <strong>how thoroughly</strong> ProbeWire scans each host. Pick <strong>Standard</strong> for everyday accuracy.</p>
      <table class="hp-table">
        <thead><tr><th>Depth</th><th>Time (/24)</th><th>What it runs</th></tr></thead>
        <tbody>
          <tr><td><strong>Quick</strong></td><td class="mono">~4s</td><td>ICMP + alive-only ARP, rDNS PTR. 350ms, 0 retries, 128 workers. No TCP/multicast/banners.</td></tr>
          <tr><td><strong>Standard</strong></td><td class="mono">~15s</td><td>ICMP (1 retry) + alive-only ARP + 2× mDNS/SSDP + NetBIOS + <strong>13 quick ports</strong> + HTTP/TLS/SSH/RTSP banners. 500ms, 96 workers.</td></tr>
          <tr><td><strong>Deep</strong></td><td class="mono">~30–45s</td><td>ICMP (2 retries) + <strong>full active SendARP</strong> on every IP + <strong>Top 50 TCP ports</strong> + all discovery &amp; banners. 700ms, 64 workers.</td></tr>
          <tr><td><strong>Custom</strong></td><td class="mono">varies</td><td>Selected automatically when you tweak individual settings in <strong>Options → Scanning</strong>.</td></tr>
        </tbody>
      </table>
      <div class="hp-note">Tip: Standard uses retries + timeout-only TCP retries so consecutive runs stay consistent on Wi-Fi.</div>`
  },
  'scan-watch': {
    title: 'Scan vs. Continuous Watch Mode',
    html: `
      <ul>
        <li><strong>Scan:</strong> Runs one two-phase sweep. Phase 1 streams alive hosts live; Phase 2 fingerprints vendors, names, ports &amp; banners in place.</li>
        <li><strong>Watch:</strong> Repeats non-overlapping sweeps at your chosen interval (<code>15s–10m</code> or custom ≥ <code>5s</code> in Options).</li>
        <li><strong>Baseline &amp; Grace:</strong> Cycle #1 locks the baseline (<code>BASE</code>). Missing hosts show <code>MISS 1/N</code> before turning <code>OFFLINE</code> to avoid Wi-Fi sleep flapping.</li>
        <li><strong>Reliability (<code>Rel.</code>):</strong> Hidden at first — appears automatically once Watch collects enough sweeps (default <code>5</code>, configurable in Options → Monitoring).</li>
      </ul>
      <div class="hp-note">Duplicate MACs (repeaters/bridges) are tracked by IP so they never spam false <code>IP_CHANGED</code> events.</div>`
  },
  network: {
    title: 'Saved Site (Workspace)',
    html: `
      <p>Optional folder for keeping your device labels, colors, and saved baselines separate when you scan different locations (e.g. Home vs. Office).</p>
      <ul>
        <li><strong>Default (Temp):</strong> Plain temporary workspace for quick one-off scans — no setup needed.</li>
        <li><strong>Named Sites:</strong> Create sites like <em>Home LAN</em> or <em>Client Office</em> in <strong>Options → Network Profiles</strong>.</li>
        <li><strong>Auto-Recognized Networks:</strong> ProbeWire also remembers sites automatically by Gateway IP/MAC + CIDR + SSID in <code>probewire-fingerprints.json</code> beside the <code>.exe</code>.</li>
      </ul>`
  },
  targets: {
    title: 'Target Range Syntax',
    html: `
      <p>ProbeWire supports flexible IPv4 target expressions up to <strong>/16</strong> (65,536 IPs):</p>
      <ul>
        <li>Single CIDR: <code>192.168.1.0/24</code></li>
        <li>Short IP range: <code>192.168.1.1-50</code></li>
        <li>Full IP range: <code>192.168.1.10-192.168.1.40</code></li>
        <li>Comma-separated: <code>192.168.1.1-50, 192.168.1.200</code></li>
      </ul>
      <div class="hp-note">Need to skip IPs or pre-filter by vendor/type? Set excludes in <strong>Options → Scanning</strong>.</div>`
  },
  'color-group': {
    title: 'Color Tags & Manual Type Editing',
    html: `
      <ul>
        <li><strong>Color Tag:</strong> Click any swatch in the <strong>Color</strong> column (or right-click a row) to assign one of 8 colors. Enable <strong>Group by Color</strong> to cluster rows by tag.</li>
        <li><strong>Manual Type:</strong> Click any cell in the <strong>Type</strong> column to choose a preset (<code>router</code>, <code>camera</code>, <code>iot</code>, etc.), enter a custom label (e.g. <code>ups</code>, <code>voip</code>), or revert to <strong>Auto-detect</strong>.</li>
      </ul>
      <div class="hp-note">Tags &amp; overrides are saved per MAC address inside your active profile / network fingerprint.</div>`
  },
  'wifi-scan': {
    title: 'Wi-Fi Scanning & Auto Refresh',
    html: `
      <ul>
        <li><strong>Scan Wi-Fi:</strong> Triggers a native Windows <code>wlanapi.dll</code> radio sweep and waits for OS scan completion (~3s on typical dual-band adapters).</li>
        <li><strong>Auto:</strong> Periodically refreshes the survey to track live RSSI on the sparkline and record <strong>BSSID roaming switches</strong>.</li>
      </ul>
      <div class="hp-note"><strong>Privacy:</strong> Windows 11 requires Location services for BSSID scans because router MACs can estimate location. ProbeWire never uses GPS and never sends scan data off your PC.</div>`
  },
  'wifi-channels': {
    title: 'Channel Congestion & Best Channel',
    html: `
      <ul>
        <li><strong>2.4 GHz:</strong> Only channels <strong>1, 6, and 11</strong> don't overlap. Nearby APs on adjacent channels add weighted overlap interference based on signal strength (dBm).</li>
        <li><strong>BSS Load (Util%):</strong> When an AP broadcasts 802.11 tag 11, measured airtime utilization blends 30% into the congestion score.</li>
        <li><strong>Isolated APs:</strong> If your own connected AP is the only one visible on a standard channel, it stays recommended.</li>
      </ul>`
  },
  actions: {
    title: 'Automated Event Actions',
    html: `
      <p>Automatically alert or integrate whenever <strong>Watch Mode</strong> detects a matching change (<code>BASELINE</code> startup events are always skipped).</p>
      <ul>
        <li><strong>Ignore Rules:</strong> Silence noisy sleeping phones via <em>Ignore randomized/private MACs</em>, device type toggles (<code>mobile</code>, <code>media</code>, <code>iot</code>), or per-host rules (MAC, IP, range, CIDR, <code>name:</code>, <code>vendor:</code>, <code>group:</code>). Right-click any host row to mute/unmute quickly.</li>
        <li><strong>Desktop Corner Popup:</strong> Native topmost window matching Dark/Light theme at any screen corner (<code>Bottom-Right</code>, <code>Bottom-Left</code>, <code>Top-Right</code>, <code>Top-Left</code>). Non-focus-stealing, click to dismiss, stacks multiple alerts, and ready for future System Tray mode.</li>
        <li><strong>Sound Alert:</strong> Native Windows system chime — zero external audio files or popups.</li>
        <li><strong>Webhook:</strong> HTTP <code>POST</code> (6s timeout) in <em>Generic JSON</em>, <em>Discord</em>, <em>Slack</em>, or <em>ntfy.sh</em> format with optional bearer token.</li>
        <li><strong>Custom Script:</strong> Runs silently (<code>CREATE_NO_WINDOW</code>) with 15s timeout and safe placeholders: <code>{event}</code>, <code>{severity}</code>, <code>{ip}</code>, <code>{mac}</code>, <code>{name}</code>, <code>{vendor}</code>, <code>{details}</code>, <code>{cycle}</code>.</li>
      </ul>
      <div class="hp-note">Click <strong>Test Sound / Webhook / Script</strong> to verify delivery before starting Watch Mode.</div>`
  },
  topology: {
    title: 'Logical Network Topology',
    html: `
      <p>Visualizes discovered hosts as a clean hierarchy: <strong>WAN → Gateway → Core Infra (Routers / Switches / APs) → Servers &amp; NAS → Endpoints &amp; IoT</strong>.</p>
      <ul>
        <li><strong>Color Mode:</strong> switch between <em>Watch State</em>, your <em>Color Tags</em>, or <em>Device Type</em>.</li>
        <li><strong>Navigate:</strong> drag empty canvas to pan, mouse wheel to zoom, click <strong>Fit</strong> to re-center.</li>
        <li><strong>Inspect:</strong> click any node for details &amp; quick actions; double-click to open its Web UI.</li>
        <li><strong>Export:</strong> save as <code>SVG</code>, <code>Graphviz DOT</code>, or <code>JSON</code>.</li>
      </ul>
      <p class="hp-note">Note: unmanaged L2 switches do not expose LLDP/SNMP cabling, so links are logical. SNMP switch inventory arrives in v1.0.0.</p>
    `
  },
  diff: {
    title: 'Snapshot Diff Compare',
    html: `
      <p>Compare two saved ProbeWire JSON scan files — or your <strong>Current Scan</strong> against an older saved baseline.</p>
      <ul>
        <li><strong>ADDED (green):</strong> new device appeared in Target.</li>
        <li><strong>REMOVED (red):</strong> device from Baseline is missing in Target.</li>
        <li><strong>CHANGED (blue):</strong> IP/MAC shift, opened or closed TCP ports, or name/type change.</li>
      </ul>
      <div class="hp-note">Accepts both full <code>ScanSummary</code> JSON exports and plain host arrays. Duplicate MACs are keyed by IP to prevent false IP-change alerts.</div>`
  },
  conflict: {
    title: 'IP Conflict Detection (Safe Mode)',
    html: `
      <ul>
        <li>Runs repeated active <code>SendARP</code> + ICMP TTL checks to catch two devices answering for the same IPv4 address (zero ARP spoofing).</li>
        <li><strong>Windows Events (4199):</strong> Reads the System Event Log for duplicate-IP warnings recorded by Windows.</li>
        <li><strong>Safe Remediation:</strong> Renew your DHCP lease (<code>ipconfig /renew</code>) or open your router admin to create static DHCP reservations.</li>
      </ul>`
  }
};

let activeHelpKey = null;

function closeHelpPopover() {
  const pop = el('helpPopover');
  if (pop) pop.classList.add('hidden');
  document.querySelectorAll('.help-q.active').forEach((b) => b.classList.remove('active'));
  activeHelpKey = null;
}

function openHelpPopover(key, btn) {
  const pop = el('helpPopover');
  const info = HELP_CONTENT[key];
  if (!pop || !info) return;
  if (activeHelpKey === key && !pop.classList.contains('hidden')) {
    closeHelpPopover();
    return;
  }
  closeHelpPopover();
  activeHelpKey = key;
  btn.classList.add('active');
  el('hpTitle').textContent = info.title;
  el('hpBody').innerHTML = info.html;
  pop.classList.remove('hidden');

  // Position anchored under the ? button, clamped cleanly inside viewport.
  const rect = btn.getBoundingClientRect();
  const pw = pop.offsetWidth || 360;
  const ph = pop.offsetHeight || 220;
  let left = rect.left;
  if (left + pw > window.innerWidth - 8) left = window.innerWidth - pw - 8;
  if (left < 8) left = 8;
  let top = rect.bottom + 6;
  if (top + ph > window.innerHeight - 8) {
    top = Math.max(8, rect.top - ph - 6);
  }
  pop.style.left = `${Math.round(left)}px`;
  pop.style.top = `${Math.round(top)}px`;
}

// ── Native Windows WLAN Analyzer ──────────────────────────────────────────────
function renderWiFiSpark() {
  const svg = el('wifiRssiSpark');
  if (!svg) return;
  const hist = state.wifiRssiHistory.slice(-40);
  if (!hist.length) { svg.innerHTML = ''; return; }
  const w = 120, h = 20;
  const pts = hist.map((rssi, i) => {
    const x = hist.length === 1 ? w : (i / (hist.length - 1)) * w;
    const norm = Math.max(0, Math.min(1, (rssi + 100) / 55));
    const y = h - 2 - norm * (h - 4);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  }).join(' ');
  svg.innerHTML = `<polyline fill="none" stroke="#3fb950" stroke-width="1.5" points="${pts}" />`;
}

function renderWiFiTable() {
  const rep = state.wifiReport;
  const tbody = el('wifiTableBody');
  const empty = el('wifiEmptyState');
  if (!rep || !rep.accessPoints?.length) {
    tbody.innerHTML = '';
    empty.classList.remove('hidden');
    empty.innerHTML = rep?.permissionDenied
      ? 'Wi-Fi scanning is paused while Windows Location access is off. See the explanation above — or continue using <button type="button" class="inline-action-link" data-ui-action="tab-monitor">Monitor</button>, <button type="button" class="inline-action-link" data-ui-action="open-diag">Diag</button>, and <button type="button" class="inline-action-link" data-ui-action="tab-tools">Tools</button> with no permissions needed.'
      : 'Click <button type="button" class="inline-action-link" data-ui-action="wifi-scan">Scan Wi-Fi</button> to inspect nearby access points, channels, widths, and congestion.';
    return;
  }
  empty.classList.add('hidden');
  const bf = el('wifiBandSelect').value;
  const q = el('wifiSearchInput').value.trim().toLowerCase();
  let rows = rep.accessPoints.slice();
  if (bf) rows = rows.filter((a) => a.band === bf);
  if (q) rows = rows.filter((a) => [a.ssid, a.bssid, a.vendor, a.security, a.wifiGen, a.band].join(' ').toLowerCase().includes(q));

  const dir = state.wifiSortAsc ? 1 : -1;
  rows.sort((a, b) => {
    const k = state.wifiSortKey;
    if (['rssiDbm', 'signalPct', 'channel', 'widthMHz'].includes(k)) return ((a[k] || 0) - (b[k] || 0)) * dir;
    return String(a[k] || '').localeCompare(String(b[k] || '')) * dir;
  });

  tbody.innerHTML = rows.map((ap) => {
    const sigCls = ap.rssiDbm >= -60 ? 'c-ok' : (ap.rssiDbm >= -75 ? 'c-warn' : 'c-err');
    return `<tr class="${ap.isConnected ? 'wifi-connected' : ''}">
      <td>${esc(ap.ssid)}${ap.isConnected ? ' <span class="tag tag-ok">LINK</span>' : ''}${ap.hidden ? ' <span class="tag tag-muted">HIDDEN</span>' : ''}</td>
      <td class="mono">${esc(ap.bssid)}</td>
      <td title="${esc(ap.vendor)}">${esc(ap.vendor || '—')}</td>
      <td class="mono">${esc(ap.band)}</td>
      <td class="col-num mono">${ap.channel}</td>
      <td class="col-num mono">${ap.widthMHz} MHz</td>
      <td class="col-num mono ${sigCls}">${ap.rssiDbm} dBm</td>
      <td class="col-num mono">${ap.signalPct}%</td>
      <td class="mono">${esc(ap.wifiGen || ap.phyType)}</td>
      <td>${esc(ap.security)}</td>
      <td class="col-num mono tag-muted">${ap.hasBssLoad ? `${ap.channelUtilPct}%` : '—'}</td>
    </tr>`;
  }).join('');
}

function renderWiFiChannels(bands) {
  const wrap = el('wifiChannelsWrap');
  if (!bands?.length) {
    wrap.innerHTML = '<div class="tag-muted" style="padding:10px">No channel data yet.</div>';
    return;
  }
  wrap.innerHTML = bands.map((b) => {
    const bars = b.channels.map((ch) => {
      const cls = ch.congestionScore < 30 ? 'ch-fill-low' : (ch.congestionScore < 65 ? 'ch-fill-mid' : 'ch-fill-high');
      const note = ch.recommended ? ' ★' : '';
      return `<div class="ch-bar-row mono" title="Ch ${ch.channel} (${ch.centerFreqMHz} MHz): ${ch.apCount} AP(s), ${ch.overlapCount} overlapping, score ${ch.congestionScore}">
        <span class="${ch.recommended ? 'c-ok' : ''}">Ch ${ch.channel}${note}</span>
        <div class="ch-track"><div class="ch-fill ${cls}" style="width:${Math.max(0, Math.min(100, ch.congestionScore))}%"></div></div>
        <span class="tag-muted">${ch.apCount} AP</span>
      </div>`;
    }).join('');
    return `<div class="ch-band-box">
      <div class="ch-band-head">
        <strong>${esc(b.band)} (${b.apCount} APs)</strong>
        <span class="ch-best-pill">BEST: CH ${b.recommendedChannel}</span>
      </div>
      ${bars}
    </div>`;
  }).join('');
}

async function runWiFiScan(active = true) {
  const app = getApp();
  if (!app?.ScanWiFi) return;
  const btn = el('wifiScanBtn');
  btn.disabled = true; btn.textContent = 'Scanning…';
  try {
    const rep = await app.ScanWiFi(active);
    state.wifiReport = rep;
    const perm = el('wifiPermBanner');
    if (rep.permissionDenied) {
      perm.classList.remove('hidden');
      el('wifiConnTag').textContent = 'PAUSED';
      el('wifiConnTag').className = 'mon-tag';
      el('wifiConnText').textContent = 'Location access is off — Wi-Fi BSSID scan paused by Windows 11 privacy policy';
      el('wifiSummaryInline').textContent = 'OS Location off';
      el('tabWifiCount').textContent = '—';
      el('wifiExportBtn').disabled = true;
      renderWiFiTable();
      renderWiFiChannels([]);
      return;
    }
    perm.classList.add('hidden');
    if (rep.errorMessage) {
      toast(`Wi-Fi scan error: ${rep.errorMessage}`, 4000);
      el('wifiConnText').textContent = rep.errorMessage;
      return;
    }
    const apCount = (rep.accessPoints || []).length;
    el('tabWifiCount').textContent = String(apCount);
    el('wifiExportBtn').disabled = apCount === 0;
    el('wifiSummaryInline').textContent = `${apCount} AP(s) • ${rep.durationMs}ms`;
    if (rep.connection) {
      const c = rep.connection;
      el('wifiConnTag').textContent = 'CONNECTED';
      el('wifiConnTag').className = 'mon-tag active';
      el('wifiConnText').textContent = `${c.ssid} • ${c.bssid} (${c.vendor || 'Unknown'}) • ${c.band} Ch ${c.channel} (${c.widthMHz}MHz) • ${c.rssiDbm} dBm (${c.signalPct}%) • Rx ${Math.round(c.rxRateMbps)}/Tx ${Math.round(c.txRateMbps)} Mbps • ${c.security}`;
      if (c.rssiDbm < 0) state.wifiRssiHistory.push(c.rssiDbm);
      renderWiFiSpark();
    } else {
      el('wifiConnTag').textContent = 'DISCONNECTED';
      el('wifiConnTag').className = 'mon-tag';
      el('wifiConnText').textContent = `${rep.activeInterface || 'Wi-Fi'} not associated`;
    }
    const advice = (rep.bands || []).map((b) => `${b.band}: Ch ${b.recommendedChannel}`).join(' • ');
    el('wifiBestCh').textContent = advice ? `Best: ${advice}` : '';
    renderWiFiTable();
    renderWiFiChannels(rep.bands || []);

    const roam = (await app.GetWiFiRoamingLog()) || [];
    el('wifiRoamingWrap').innerHTML = !roam.length
      ? '<div class="tag-muted" style="padding:8px">No roaming switches recorded.</div>'
      : roam.map((r) => `<div class="roam-item">${esc(new Date(r.timestamp).toLocaleTimeString())} • ${esc(r.ssid)}: ${esc(r.fromBssid)} (Ch ${r.fromChannel}) → ${esc(r.toBssid)} (Ch ${r.toChannel})</div>`).join('');
  } catch (e) {
    toast(`Wi-Fi scan failed: ${e}`, 4000);
  } finally {
    btn.disabled = false; btn.textContent = 'Scan Wi-Fi';
  }
}

function setWiFiAutoRefresh(sec) {
  clearInterval(state.wifiAutoTimer);
  state.wifiAutoTimer = null;
  if (sec > 0) {
    runWiFiScan(true);
    state.wifiAutoTimer = setInterval(() => runWiFiScan(true), sec * 1000);
  }
}

async function refreshSingleHost(ip) {
  const app = getApp();
  if (!app?.RefreshHost || !ip) return;
  const cur = state.hosts.get(ip);
  if (cur) {
    cur.probing = true;
    cur.lastChange = 'Probing…';
    renderTable();
  }
  toast(`Refreshing ${ip}…`, 1800);
  try {
    const updated = await app.RefreshHost(ip);
    if (updated && updated.ip) {
      state.hosts.set(updated.ip, updated);
      renderTable();
      if (state.selectedIP === updated.ip) renderInspector();
      if (el('view-topology')?.classList.contains('active')) refreshTopology(false);
      toast(
        updated.online
          ? `${updated.ip} online${updated.rttMs > 0 ? ` (${updated.rttMs.toFixed(1)} ms)` : ''}`
          : `${updated.ip} unreachable`,
        2800
      );
    }
  } catch (e) {
    if (cur) { cur.probing = false; renderTable(); }
    toast(`Refresh failed: ${e}`, 3500);
  }
}

async function runConflictCheck(targetIP) {
  const ip = (targetIP ?? el('toolConflictIP').value).trim();
  if (!ip) return toast('Enter a target IPv4 address', 2500);
  switchTab('tools');
  el('toolConflictIP').value = ip;
  const samples = Number(el('toolConflictSamples').value) || 5;
  el('toolConflictOut').textContent = `Probing ${ip} (${samples} ARP + ICMP TTL samples)…`;
  try {
    const r = await getApp()?.CheckIPConflict(ip, samples);
    if (!r) return;
    const lines = [
      `Target:     ${r.ip} (${r.samples} samples)${r.isSelfIp ? `  [THIS PC — ${r.selfAdapter}]` : ''}`,
      `Conflict:   ${r.conflictDetected ? 'YES — ' + r.confidence.toUpperCase() : 'NO (none detected)'}`,
      r.macs?.length ? `MACs:\n` + r.macs.map((m) => `  - ${m.mac}  (${m.vendor || 'Unknown'})  seen ${m.count}x`).join('\n') : 'MACs:       none observed',
      r.ttls?.length ? `TTLs:       ${r.ttls.join(', ')}` : 'TTLs:       none observed',
      ...(r.reasons || []).map((x) => `Reason:     ${x}`),
      `\nAdvice:     ${r.recommendation}`
    ];
    el('toolConflictOut').textContent = lines.join('\n');
    if (r.gatewayUrl) el('toolConflictGwBtn').dataset.gw = r.gatewayUrl;
    if (r.selfAdapter) el('toolConflictAdapter').value = r.selfAdapter;
  } catch (e) {
    el('toolConflictOut').textContent = `Error: ${e}`;
  }
}

function bindEvents() {
  document.querySelectorAll('.app-header .tab[data-tab]').forEach((b) => b.addEventListener('click', () => switchTab(b.dataset.tab)));
  document.querySelectorAll('.prefs-cat').forEach((b) => b.addEventListener('click', () => switchPrefsCat(b.dataset.pcat)));
  document.querySelectorAll('.insp-tab').forEach((b) => b.addEventListener('click', () => switchInspTab(b.dataset.insp)));

  // Ctrl+, opens Options, Esc closes popups
  window.addEventListener('keydown', (e) => {
    if (e.ctrlKey && e.key === ',') { e.preventDefault(); openOptionsWindow('general'); }
    if (e.key === 'Escape') {
      el('optionsWindow').classList.add('hidden');
      el('colorPicker').classList.add('hidden');
      el('typePicker').classList.add('hidden');
      el('filtersPanel').classList.add('hidden');
      el('ctxMenu').classList.add('hidden');
    el('subnetsPanel')?.classList.add('hidden');
      closeHelpPopover();
      closeHostNoteModal();
      closeHostRuleModal();
      el('closeConfirmModal')?.classList.add('hidden');
      closeParkModal();
      closeMacVendorModal();
      el('snapSaveModal')?.classList.add('hidden');
      el('snapCmpModal')?.classList.add('hidden');
      el('newSiteModal')?.classList.add('hidden');
      el('columnsPanel')?.classList.add('hidden');
    }
  });

  const openNewSiteModal = () => {
    const fp = state.activeFP;
    const suggested = fp?.name || (el('targetsInput')?.value.trim() ? `Site ${el('targetsInput').value.trim().split(',')[0].trim()}` : '');
    el('nsNameInput').value = suggested;
    el('nsTargetsInput').value = el('targetsInput')?.value.trim() || '';
    el('nsDescInput').value = fp?.notes || '';
    el('nsCopyLabelsChk').checked = true;
    el('nsSetBaselineChk').checked = state.hosts.size > 0;
    el('nsLoadLastChk').checked = true;
    el('nsAutoScanChk').checked = false;
    el('newSiteModal').classList.remove('hidden');
    el('nsNameInput').focus();
    el('nsNameInput').select();
  };
  el('nsCloseBtn')?.addEventListener('click', () => el('newSiteModal').classList.add('hidden'));
  el('nsCancelBtn')?.addEventListener('click', () => el('newSiteModal').classList.add('hidden'));
  el('nsSaveBtn')?.addEventListener('click', async () => {
    const name = el('nsNameInput').value.trim();
    if (!name) return toast('Enter a site name', 2400);
    const sc = readScanConfig();
    const mc = readMonitorConfig();
    try {
      const saved = await getApp()?.ConvertCurrentToNewProfile({
        name,
        description: el('nsDescInput').value.trim(),
        adapterName: sc.adapterName,
        targets: el('nsTargetsInput').value.trim() || sc.targets,
        exclude: sc.exclude,
        scanProfile: sc.profile,
        portPreset: sc.portPreset,
        customPorts: sc.customPorts,
        timeoutMs: sc.timeoutMs,
        retries: sc.retries,
        concurrency: sc.concurrency,
        loadLastOnStartup: !!el('nsLoadLastChk').checked,
        autoScanOnStartup: !!el('nsAutoScanChk').checked,
        monitor: mc
      }, !!el('nsCopyLabelsChk').checked, !!el('nsSetBaselineChk').checked);
      el('newSiteModal').classList.add('hidden');
      await loadProfilesAndSession();
      toast(`Created & switched to site "${saved.name}"`, 3000);
    } catch (e) { toast(`Create site failed: ${e}`, 3500); }
  });

  el('netProfileSelect').addEventListener('change', () => {
    const val = el('netProfileSelect').value;
    if (val === '__new_site__') {
      el('netProfileSelect').value = state.settings.activeProfileId || 'default';
      openNewSiteModal();
      return;
    }
    handleSwitchProfile(val);
  });
  el('adapterSelect').addEventListener('change', handleAdapterSelectionChange);
  el('adapterSubnetsBtn')?.addEventListener('click', (e) => {
    e.stopPropagation();
    const panel = el('subnetsPanel');
    if (!panel) return;
    if (!panel.classList.contains('hidden')) { panel.classList.add('hidden'); return; }
    renderSubnetsPanel();
    const r = e.currentTarget.getBoundingClientRect();
    panel.style.left = `${Math.max(8, Math.min(r.left, window.innerWidth - 380))}px`;
    panel.style.top = `${r.bottom + 4}px`;
    panel.classList.remove('hidden');
  });
  el('subnetsPanel')?.addEventListener('click', (e) => e.stopPropagation());
  el('subnetsCloseBtn')?.addEventListener('click', () => el('subnetsPanel')?.classList.add('hidden'));
  el('subnetsAllBtn')?.addEventListener('click', async () => {
    const a = activeAdapterObj();
    if (!a) return;
    const all = a.allSubnets || a.cidr;
    el('targetsInput').value = all;
    el('optTargets').value = all;
    el('newProfTargets').value = all;
    await persistAdapterChoice(a, all);
    renderSubnetsPanel();
    toast(`Selected all subnets on ${a.name}: ${all}`, 2500);
  });
  el('subnetsResetBtn')?.addEventListener('click', async () => {
    const a = activeAdapterObj();
    if (!a) return;
    el('targetsInput').value = a.cidr;
    el('optTargets').value = a.cidr;
    el('newProfTargets').value = a.cidr;
    if (el('subnetsExtraInput')) el('subnetsExtraInput').value = '';
    await persistAdapterChoice(a, a.cidr);
    renderSubnetsPanel();
  });
  el('subnetsExtraInput')?.addEventListener('input', async () => {
    const a = activeAdapterObj();
    if (!a) return;
    const picked = [];
    el('subnetsList')?.querySelectorAll('input[data-sub-cidr]:checked').forEach((cb) => {
      if (!picked.includes(cb.dataset.subCidr)) picked.push(cb.dataset.subCidr);
    });
    const extraToks = el('subnetsExtraInput').value.split(/[,;\n\r]+/).map((s) => s.trim()).filter(Boolean);
    for (const et of extraToks) {
      if (!picked.includes(et)) picked.push(et);
    }
    const spec = picked.length ? picked.join(', ') : a.cidr;
    el('targetsInput').value = spec;
    el('optTargets').value = spec;
    el('newProfTargets').value = spec;
    await persistAdapterChoice(a, spec);
  });
  el('targetsInput').addEventListener('input', () => {
    el('optTargets').value = el('targetsInput').value;
    const a = activeAdapterObj();
    if (a) persistAdapterChoice(a, el('targetsInput').value);
  });
  el('optTargets').addEventListener('input', () => {
    el('targetsInput').value = el('optTargets').value;
    const a = activeAdapterObj();
    if (a) persistAdapterChoice(a, el('optTargets').value);
  });
  el('watchIntervalSelect').addEventListener('change', () => { el('monIntervalInput').value = el('watchIntervalSelect').value; });

  el('refreshAdaptersBtn').addEventListener('click', loadAdapters);
  el('savedBannerScanBtn')?.addEventListener('click', () => el('scanBtn')?.click());
  el('savedBannerDismissBtn')?.addEventListener('click', () => { state.savedBannerDismissed = true; el('savedResultsBanner')?.classList.add('hidden'); });
  el('profileSelect').addEventListener('change', () => applyProfile(el('profileSelect').value));
  el('scanBtn').addEventListener('click', startScan);
  el('watchBtn').addEventListener('click', toggleWatch);
  el('stopBtn').addEventListener('click', () => { getApp()?.StopMonitor(); setStatus('Stopping…', 'busy'); });
  el('openOptionsBtn').addEventListener('click', () => openOptionsWindow('general'));
  el('statusFpBtn')?.addEventListener('click', () => openOptionsWindow('fingerprints'));
  el('fpAutoMatchChk')?.addEventListener('change', async () => {
    await getApp()?.SetFingerprintAutoMatch(el('fpAutoMatchChk').checked);
    toast(el('fpAutoMatchChk').checked ? 'Auto-match enabled' : 'Auto-match disabled');
  });
  el('fpDetectBtn')?.addEventListener('click', loadFingerprintsUI);
  el('fpSaveCurrentBtn')?.addEventListener('click', async () => {
    const name = el('fpCurName').value.trim();
    if (!name) return toast('Enter a name for this network', 2500);
    try {
      await getApp()?.SaveCurrentFingerprint(el('adapterSelect').value || '', name, el('fpCurNotes').value.trim(), el('fpCurKeep').checked, null);
      await loadFingerprintsUI();
      toast(`Network "${name}" saved to program folder`);
    } catch (e) { toast(`Save failed: ${e}`, 3500); }
  });
  el('fpClearUnkeptBtn')?.addEventListener('click', async () => {
    if (!confirm('Discard all unkept / temporary network fingerprints?')) return;
    const n = await getApp()?.ClearUnkeptFingerprints();
    await loadFingerprintsUI();
    toast(`Cleared ${n || 0} unkept network(s)`);
  });
  el('fpDiscardAllBtn')?.addEventListener('click', async () => {
    if (!confirm('Discard ALL saved network fingerprints and their remarks?')) return;
    await getApp()?.ClearAllFingerprints();
    await loadFingerprintsUI();
    toast('All saved network fingerprints discarded');
  });
  el('optsCloseBtn').addEventListener('click', () => el('optionsWindow').classList.add('hidden'));
  el('optsCancelBtn').addEventListener('click', () => el('optionsWindow').classList.add('hidden'));
  el('optsApplyBtn').addEventListener('click', () => saveOptions(false));
  el('optsOkBtn').addEventListener('click', () => saveOptions(true));
  el('optsResetBtn').addEventListener('click', async () => {
    if (!confirm('Reset all settings, profiles, and saved snapshots to factory defaults?')) return;
    await getApp()?.ResetAllSettings();
    await loadProfilesAndSession();
    applySettingsToOptionsUI(state.settings);
    toast('All settings reset to defaults');
  });

  // Network Profile create / update
  el('createProfileBtn').addEventListener('click', async () => {
    const name = el('newProfName').value.trim();
    if (!name) return toast('Enter a profile name', 2500);
    const sc = readScanConfig();
    const mc = readMonitorConfig();
    try {
      const saved = await getApp()?.SaveProfile({
        name,
        description: el('newProfDesc').value.trim(),
        adapterName: sc.adapterName,
        targets: el('newProfTargets').value.trim() || sc.targets,
        exclude: sc.exclude,
        scanProfile: sc.profile,
        portPreset: sc.portPreset,
        customPorts: sc.customPorts,
        timeoutMs: sc.timeoutMs,
        retries: sc.retries,
        concurrency: sc.concurrency,
        loadLastOnStartup: !!el('newProfLoadLast')?.checked,
        autoScanOnStartup: !!el('newProfAutoScan')?.checked,
        monitor: mc
      });
      el('newProfName').value = '';
      el('newProfDesc').value = '';
      await handleSwitchProfile(saved.id);
    } catch (e) { toast(`Create failed: ${e}`, 3500); }
  });
  el('updateActiveProfileBtn').addEventListener('click', async () => {
    const cur = activeProfileObj();
    const sc = readScanConfig();
    const mc = readMonitorConfig();
    try {
      await getApp()?.SaveProfile({
        ...cur,
        adapterName: sc.adapterName, targets: sc.targets, exclude: sc.exclude,
        scanProfile: sc.profile, portPreset: sc.portPreset, customPorts: sc.customPorts,
        timeoutMs: sc.timeoutMs, retries: sc.retries, concurrency: sc.concurrency,
        loadLastOnStartup: !!el('newProfLoadLast')?.checked,
        autoScanOnStartup: !!el('newProfAutoScan')?.checked,
        monitor: mc
      });
      state.profiles = await getApp()?.ListProfiles();
      renderProfilesUI();
      toast(`Updated profile: ${cur.name}`);
    } catch (e) { toast(`Update failed: ${e}`, 3500); }
  });

  // Persistence & Backup actions
  el('openDataDirBtn').addEventListener('click', () => getApp()?.OpenDataFolder());
  el('exportBackupBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportBackup(); if (p) toast(`Backup saved: ${p}`); } catch (e) { toast(`${e}`, 3500); } });
  el('importBackupBtn').addEventListener('click', async () => {
    try {
      const ok = await getApp()?.ImportBackup();
      if (ok) { await loadProfilesAndSession(); applySettingsToOptionsUI(state.settings); toast('Backup restored'); }
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('clearResultsBtn').addEventListener('click', async () => {
    await getApp()?.ClearSavedResults();
    state.hosts.clear(); state.lastSummary = null; state.reportSource = 'none'; state.reportAt = 0; state.selectedIP = null;
    state.topoGraph = null; state.topoSelectedId = null; state.topoFirstFitDone = false;
    renderTable(); renderInspector(); applyReportModeUI(); renderTopologySVG(); await refreshEvents();
    toast('Saved results & events cleared');
  });

  // OUI update
  el('updateOuiBtn').addEventListener('click', async () => {
    const btn = el('updateOuiBtn'); btn.disabled = true; btn.textContent = 'Updating…';
    try {
      await getApp()?.UpdateOUIDB();
      const s = await getApp()?.GetSettings();
      el('ouiCountText').textContent = `${Number(s.ouiCount || 0).toLocaleString()} entries`;
      el('statusOui').textContent = `OUI: ${Number(s.ouiCount || 0).toLocaleString()}`;
      el('ouiUpdatedText').textContent = s.ouiUpdatedAt || 'Just now';
      toast('OUI database updated');
    } catch (e) { toast(`OUI update failed: ${e}`, 4000); }
    finally { btn.disabled = false; btn.textContent = 'Update OUI Database Online'; }
  });

  // Diag window
  el('openDiagBtn').addEventListener('click', () => openDiagWindow('', false));
  el('toolOpenDiagBtn').addEventListener('click', () => openDiagWindow(el('toolPingIP').value.trim(), false));
  el('diagCloseBtn').addEventListener('click', () => { stopDiag(); el('diagWindow').classList.add('hidden'); });
  el('diagStartBtn').addEventListener('click', startDiag);
  el('diagStopBtn').addEventListener('click', stopDiag);
  el('diagClearBtn').addEventListener('click', clearDiag);
  el('diagCopyBtn').addEventListener('click', () => {
    const st = state.diagStats;
    if (!st) return toast('No diagnostic data yet', 2000);
    const lines = [
      `ProbeWire Host Diagnostic — ${st.target} (${st.resolvedIp})`,
      `Verdict: ${st.verdict} | Reliability: ${st.reliabilityPct}% | Loss: ${st.lossPct}% (${st.sent}/${st.received}/${st.lost})`,
      `RTT Min/Avg/Max: ${st.minMs}/${st.avgMs}/${st.maxMs} ms | Jitter: ${st.jitterMs} ms`,
      ...state.diagSamples.slice(-100).map((s) => `${new Date(s.timestamp).toLocaleTimeString()} #${s.seq} ${s.reachable ? 'OK' : 'LOST'} ICMP=${s.icmpOk ? s.rttMs + 'ms' : 'timeout'} ARP=${s.arpOk ? s.mac : '-'} TCP=${s.tcpState || '-'}`)
    ];
    copyText(lines.join('\n'), 'Diagnostic report copied');
  });
  makeDraggable(el('diagWindow'), el('diagDragHandle'));

  // On-demand Snapshots & Snapshot-vs-Baseline Compare Window
  let snapList = [];
  let selectedSnapId = '@current';
  let lastSnapCmpReport = null;

  const openSaveSnapshotModal = () => {
    if (state.hosts.size === 0) return toast('No hosts loaded — run a Scan first', 2400);
    const now = new Date();
    const pad = (n) => String(n).padStart(2, '0');
    el('snapNameInput').value = `Snapshot ${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
    el('snapNoteInput').value = '';
    el('snapSaveModal').classList.remove('hidden');
    el('snapNameInput').focus();
    el('snapNameInput').select();
  };
  const closeSaveSnapshotModal = () => el('snapSaveModal')?.classList.add('hidden');

  const renderSnapCmpTable = () => {
    const tbody = el('snapCmpTableBody');
    if (!tbody) return;
    if (!lastSnapCmpReport) {
      tbody.innerHTML = '<tr><td colspan="6" class="tag-muted" style="padding:12px;text-align:center">No comparison loaded.</td></tr>';
      return;
    }
    const mode = el('snapCmpFilterSel')?.value || 'changes';
    const items = (lastSnapCmpReport.items || []).filter((it) => {
      if (mode === 'all') return true;
      if (mode === 'changes') return it.status !== 'unchanged';
      return it.status === mode;
    });
    if (!items.length) {
      tbody.innerHTML = '<tr><td colspan="6" class="tag-muted" style="padding:12px;text-align:center">No matching differences — snapshot matches Baseline.</td></tr>';
      return;
    }
    tbody.innerHTML = items.map((it) => {
      const badgeCls = it.status === 'added' ? 'state-online' : (it.status === 'removed' ? 'state-offline' : (it.status === 'changed' ? 'state-changed' : 'state-baseline'));
      return `<tr class="diff-row-${it.status}">
        <td><span class="state-pill ${badgeCls}">${esc(it.status.toUpperCase())}</span></td>
        <td class="mono">${esc(it.ip || '—')}</td>
        <td class="mono">${esc(it.mac || '—')}</td>
        <td>${esc(it.name || '—')}</td>
        <td>${esc(it.vendor || '—')}</td>
        <td class="mono">${esc(it.details || '')}</td>
      </tr>`;
    }).join('');
  };

  const runSelectedSnapCompare = async () => {
    const isCur = selectedSnapId === '@current';
    el('snapPromoteBtn').disabled = isCur || !snapList.length;
    el('snapRenameBtn').disabled = isCur;
    el('snapDeleteBtn').disabled = isCur;
    try {
      const rep = await getApp()?.CompareNamedSnapshotWithBaseline(selectedSnapId);
      lastSnapCmpReport = rep;
      el('snapCmpSummary').textContent = `+${rep.addedCount} added · -${rep.removedCount} removed · ~${rep.changedCount} changed · =${rep.unchangedCount} unchanged   (${rep.targetLabel})`;
      el('snapExportCsvBtn').disabled = false;
      el('snapExportJsonBtn').disabled = false;
      renderSnapCmpTable();
    } catch (e) {
      lastSnapCmpReport = null;
      el('snapCmpSummary').textContent = String(e);
      el('snapExportCsvBtn').disabled = true;
      el('snapExportJsonBtn').disabled = true;
      renderSnapCmpTable();
    }
  };

  const renderSnapList = () => {
    const wrap = el('snapListWrap');
    if (!wrap) return;
    const rows = [
      `<button type="button" class="snap-item ${selectedSnapId === '@current' ? 'active' : ''}" data-snap-id="@current">
        <div class="snap-item-name">Current Live Scan</div>
        <div class="snap-item-sub mono">${state.hosts.size} host(s)</div>
      </button>`
    ];
    for (const sn of snapList) {
      const dt = sn.createdAt ? new Date(sn.createdAt).toLocaleString() : '';
      rows.push(`<button type="button" class="snap-item ${selectedSnapId === sn.id ? 'active' : ''}" data-snap-id="${esc(sn.id)}" title="${esc(sn.note || sn.name)}">
        <div class="snap-item-name">${esc(sn.name)}</div>
        <div class="snap-item-sub mono">${sn.hostCount} hosts · ${esc(dt)}</div>
        ${sn.note ? `<div class="snap-item-sub">${esc(sn.note)}</div>` : ''}
      </button>`);
    }
    wrap.innerHTML = rows.join('');
    wrap.querySelectorAll('[data-snap-id]').forEach((b) => b.addEventListener('click', () => {
      selectedSnapId = b.dataset.snapId;
      renderSnapList();
      runSelectedSnapCompare();
    }));
  };

  const openSnapCmpWindow = async () => {
    el('snapCmpModal').classList.remove('hidden');
    const app = getApp();
    if (!app) return;
    const meta = await app.GetBaselineMeta();
    el('snapBaseMeta').textContent = meta?.exists
      ? `Baseline: ${meta.hostCount} hosts · ${meta.finishedAt ? new Date(meta.finishedAt).toLocaleString() : 'saved'}`
      : 'No saved Baseline yet — click Set Baseline';
    snapList = (await app.ListNamedSnapshots()) || [];
    if (selectedSnapId !== '@current' && !snapList.some((x) => x.id === selectedSnapId)) {
      selectedSnapId = snapList.length ? snapList[0].id : '@current';
    }
    renderSnapList();
    await runSelectedSnapCompare();
  };

  el('saveSnapBtn')?.addEventListener('click', openSaveSnapshotModal);
  el('snapNewInlineBtn')?.addEventListener('click', openSaveSnapshotModal);
  el('snapSaveCloseBtn')?.addEventListener('click', closeSaveSnapshotModal);
  el('snapSaveCancelBtn')?.addEventListener('click', closeSaveSnapshotModal);
  el('snapSaveConfirmBtn')?.addEventListener('click', async () => {
    const name = el('snapNameInput').value.trim();
    const note = el('snapNoteInput').value.trim();
    try {
      const saved = await getApp()?.SaveNamedSnapshot(name, note);
      closeSaveSnapshotModal();
      toast(`Saved snapshot "${saved.name}" (${saved.hostCount} hosts)`, 2600);
      if (!el('snapCmpModal').classList.contains('hidden')) {
        selectedSnapId = saved.id;
        await openSnapCmpWindow();
      }
    } catch (e) { toast(`Save failed: ${e}`, 3500); }
  });
  el('openSnapCmpBtn')?.addEventListener('click', openSnapCmpWindow);
  el('snapCmpCloseBtn')?.addEventListener('click', () => el('snapCmpModal').classList.add('hidden'));
  el('snapCmpFilterSel')?.addEventListener('change', renderSnapCmpTable);
  el('snapPromoteBtn')?.addEventListener('click', async () => {
    const sn = snapList.find((x) => x.id === selectedSnapId);
    if (!sn) return;
    if (!confirm(`Overwrite this profile's Baseline with "${sn.name}" (${sn.hostCount} hosts)?\n\nThis Baseline will be restored automatically on next startup.`)) return;
    try {
      await getApp()?.PromoteSnapshotToBaseline(sn.id);
      await loadProfilesAndSession();
      await openSnapCmpWindow();
      toast(`Baseline overwritten with "${sn.name}"`, 3000);
    } catch (e) { toast(`Overwrite failed: ${e}`, 3500); }
  });
  el('snapRenameBtn')?.addEventListener('click', async () => {
    const sn = snapList.find((x) => x.id === selectedSnapId);
    if (!sn) return;
    const nextName = prompt('Rename snapshot:', sn.name);
    if (!nextName || !nextName.trim()) return;
    try {
      await getApp()?.RenameNamedSnapshot(sn.id, nextName.trim(), sn.note || '');
      await openSnapCmpWindow();
      toast('Snapshot renamed', 2000);
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('snapDeleteBtn')?.addEventListener('click', async () => {
    const sn = snapList.find((x) => x.id === selectedSnapId);
    if (!sn || !confirm(`Delete snapshot "${sn.name}"?`)) return;
    try {
      await getApp()?.DeleteNamedSnapshot(sn.id);
      selectedSnapId = '@current';
      await openSnapCmpWindow();
      toast('Snapshot deleted', 2000);
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('snapExportCsvBtn')?.addEventListener('click', async () => {
    if (!lastSnapCmpReport) return;
    try { const p = await getApp()?.ExportDiffCSV(lastSnapCmpReport, el('snapCmpFilterSel')?.value === 'all'); if (p) toast(`Saved CSV: ${p}`); } catch (e) { toast(`${e}`, 3500); }
  });
  el('snapExportJsonBtn')?.addEventListener('click', async () => {
    if (!lastSnapCmpReport) return;
    try { const p = await getApp()?.ExportDiffJSON(lastSnapCmpReport); if (p) toast(`Saved JSON: ${p}`); } catch (e) { toast(`${e}`, 3500); }
  });

  el('baselineBtn').addEventListener('click', async () => {
    await getApp()?.ResetBaseline();
    for (const h of state.hosts.values()) {
      if (!h.parked && !h.hopping && h.monitorState !== 'offline') {
        h.inBaseline = true;
        h.monitorState = 'baseline';
        h.missedCount = 0;
        h.lastChange = '';
      } else {
        h.inBaseline = false;
        if (h.parked) h.monitorState = 'parked';
        else if (h.hopping) h.monitorState = 'hopping';
      }
    }
    renderTable();
    if (state.selectedIP && state.hosts.has(state.selectedIP)) renderInspector();
    toast('Current online hosts locked as baseline (TEMP & HOP skipped)');
  });
  el('stateHelpBtn').addEventListener('click', () => el('stateLegend').classList.toggle('hidden'));
  el('themeToggleBtn').addEventListener('click', async () => {
    applyTheme(state.settings.theme === 'dark' ? 'light' : 'dark', state.settings.density);
    await getApp()?.SaveSettings(state.settings);
  });

  ['searchInput','groupByColorChk','groupBySubnetChk','filterPrivateChk','filterDupChk','filterBaselineChk','filterNonBaselineChk']
    .forEach((id) => {
      const node = el(id);
      if (!node) return;
      node.addEventListener('input', () => { updateFilterBadge(); renderTable(); });
      node.addEventListener('change', () => {
        if (id === 'groupBySubnetChk') {
          state.settings.groupBySubnet = !!node.checked;
          getApp()?.SaveSettings(state.settings).catch(() => {});
        }
        updateFilterBadge();
        renderTable();
      });
    });

  // Multi-select Display Filters popover
  el('filtersBtn').addEventListener('click', (e) => { e.stopPropagation(); toggleFiltersPanel(); });
  el('fpCloseBtn').addEventListener('click', () => el('filtersPanel').classList.add('hidden'));
  el('fpClearAllBtn').addEventListener('click', clearAllFilters);
  el('clearFiltersQuickBtn').addEventListener('click', clearAllFilters);
  el('fpSearchVendor').addEventListener('input', renderFilterPanel);
  el('fpSearchName').addEventListener('input', renderFilterPanel);
  el('filtersPanel').addEventListener('click', (e) => e.stopPropagation());
  document.querySelectorAll('[data-fp-all]').forEach((b) => b.addEventListener('click', () => {
    const k = b.dataset.fpAll;
    const hosts = Array.from(state.hosts.values());
    if (k === 'subnet') state.filters.subnets = new Set(hosts.map((h) => hostSubnet(h) || '(unknown)'));
    if (k === 'state') state.filters.states = new Set(hosts.map((h) => h.monitorState || (h.online ? 'online' : 'offline')));
    if (k === 'type') state.filters.types = new Set(hosts.map((h) => h.deviceType || 'unknown'));
    if (k === 'vendor') state.filters.vendors = new Set(hosts.map((h) => h.vendor || 'Unknown'));
    if (k === 'name') state.filters.names = new Set(hosts.map((h) => displayName(h) || '(unnamed)'));
    renderFilterPanel(); renderTable();
  }));
  document.querySelectorAll('[data-fp-none]').forEach((b) => b.addEventListener('click', () => {
    const k = b.dataset.fpNone;
    if (k === 'subnet') state.filters.subnets.clear();
    if (k === 'state') state.filters.states.clear();
    if (k === 'type') state.filters.types.clear();
    if (k === 'vendor') state.filters.vendors.clear();
    if (k === 'name') state.filters.names.clear();
    renderFilterPanel(); renderTable();
  }));

  document.querySelectorAll('#view-monitor .data-grid thead th.sortable').forEach((th) => {
    th.addEventListener('click', () => {
      const k = th.dataset.sort;
      if (state.sortKey === k) state.sortAsc = !state.sortAsc; else { state.sortKey = k; state.sortAsc = true; }
      renderTable();
    });
  });

  el('toggleInspectorBtn')?.addEventListener('click', async () => {
    const next = !!state.settings?.inspectorDisabled;
    await setInspectorEnabled(next, true);
    toast(next ? 'Details pane enabled' : 'Details pane hidden (stays closed on row click)', 2000);
  });
  el('closeInspectorBtn').addEventListener('click', async () => {
    await setInspectorEnabled(false, false);
    toast('Details pane closed — click "Details: Off" to re-enable', 2400);
  });
  const cur = () => state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  el('actWeb').addEventListener('click', () => { const h = cur(); if (h) getApp()?.OpenURL(webUrlForHost(h)); });
  el('actRDP').addEventListener('click', () => { const h = cur(); if (h) getApp()?.OpenRDP(h.ip); });
  el('actSMB').addEventListener('click', () => { const h = cur(); if (h) getApp()?.OpenSMB(h.ip); });
  el('actSSH').addEventListener('click', () => { const h = cur(); if (h) getApp()?.OpenSSH(h.ip); });
  el('actWoL').addEventListener('click', async () => { const h = cur(); if (h?.mac) { try { await getApp()?.WakeOnLAN(h.mac, '255.255.255.255', 9); toast(`WoL sent to ${h.mac}`); } catch (e) { toast(`${e}`, 3000); } } });
  el('actPing').addEventListener('click', () => { const h = cur(); if (h) openDiagWindow(h.ip, true, (h.openPorts || []).includes(80) ? '80' : ''); });

  // Events tab
  el('evSearchInput').addEventListener('input', renderEvents);
  el('evTypeFilter').addEventListener('change', renderEvents);
  el('evUnreadOnly')?.addEventListener('change', renderEvents);
  el('eventsTableBody')?.addEventListener('click', (e) => {
    const btn = e.target.closest('button[data-ev-toggle]');
    if (!btn) return;
    toggleEventRead(Number(btn.dataset.evToggle));
  });
  el('eventsTableBody')?.addEventListener('dblclick', (e) => {
    const tr = e.target.closest('tr[data-ev-id]');
    if (!tr || e.target.closest('button[data-ev-toggle]')) return;
    toggleEventRead(Number(tr.dataset.evId));
  });
  el('evAckBtn').addEventListener('click', async () => {
    await getApp()?.AcknowledgeEvents();
    await refreshEvents();
    toast('All events marked read');
  });
  el('evClearBtn').addEventListener('click', async () => { await getApp()?.ClearEvents(); await refreshEvents(); toast('Events cleared'); });
  el('evExportCsvBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportEventsCSV(); if (p) toast(`Saved: ${p}`); } catch (e) { toast(`${e}`, 3000); } });
  el('evExportJsonBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportEventsJSON(); if (p) toast(`Saved: ${p}`); } catch (e) { toast(`${e}`, 3000); } });

  // Export & menus
  el('exportBtn').addEventListener('click', (e) => { e.stopPropagation(); el('exportDropdown').classList.toggle('hidden'); });
  el('typePicker')?.addEventListener('click', (e) => e.stopPropagation());
  el('colorPicker')?.addEventListener('click', (e) => e.stopPropagation());
  document.addEventListener('click', () => {
    el('exportDropdown').classList.add('hidden');
    el('topoExportDropdown')?.classList.add('hidden');
    el('ctxMenu').classList.add('hidden');
    el('subnetsPanel')?.classList.add('hidden');
    el('colorPicker').classList.add('hidden');
    el('typePicker').classList.add('hidden');
    el('filtersPanel').classList.add('hidden');
    el('columnsPanel')?.classList.add('hidden');
    closeHelpPopover();
  });
  el('exportCsvBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportCSV(); if (p) toast(`Saved CSV: ${p}`); } catch (e) { toast(`${e}`, 3500); } });
  el('exportJsonBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportJSON(); if (p) toast(`Saved JSON: ${p}`); } catch (e) { toast(`${e}`, 3500); } });
  const exportHtmlReport = async () => {
    try {
      const withSec = el('toolSecUpnpChk') ? !!el('toolSecUpnpChk').checked : true;
      const p = await getApp()?.ExportHTMLReport(withSec);
      if (p) toast(`Saved HTML report: ${p}`, 3500);
    } catch (e) { toast(`${e}`, 3500); }
  };
  el('exportHtmlBtn')?.addEventListener('click', exportHtmlReport);
  el('toolReportHtmlBtn')?.addEventListener('click', exportHtmlReport);

  el('toolSecBtn')?.addEventListener('click', async () => {
    const out = el('toolSecOut');
    const scoreEl = el('toolSecScore');
    const btn = el('toolSecBtn');
    const includeUPnP = !!el('toolSecUpnpChk')?.checked;
    if (btn) { btn.disabled = true; btn.textContent = 'Auditing…'; }
    if (out) out.textContent = includeUPnP ? 'Checking loaded hosts and router UPnP IGD port forwards…' : 'Auditing loaded hosts…';
    try {
      const rep = await getApp()?.RunSecurityAudit(includeUPnP);
      if (!rep) return;
      if (scoreEl) scoreEl.textContent = `Score: ${rep.score}/100  (H:${rep.highCount} M:${rep.mediumCount} L:${rep.lowCount})`;
      const lines = [
        `Security Score: ${rep.score}/100   Hosts: ${rep.hostCount}   High: ${rep.highCount}   Medium: ${rep.mediumCount}   Low: ${rep.lowCount}`,
        rep.upnp?.found
          ? `UPnP IGD: ${rep.upnp.routerName || 'Router'}  External IP: ${rep.upnp.externalIp || '—'}  Active forwards: ${(rep.upnp.mappings || []).length}`
          : `UPnP IGD: ${rep.upnp?.note || 'Not found'}`,
        ''
      ];
      if ((rep.findings || []).length === 0) {
        lines.push('No security findings detected.');
      } else {
        for (const f of rep.findings) {
          const loc = f.ip ? (f.port ? `${f.ip}:${f.port}` : f.ip) : 'Router';
          lines.push(`[${String(f.severity || '').toUpperCase().padEnd(6)}] ${loc.padEnd(20)} ${f.title}`);
          if (f.recommendation) lines.push(`         → ${f.recommendation}`);
        }
      }
      if (out) out.textContent = lines.join('\n');
    } catch (e) {
      if (out) out.textContent = `Audit error: ${e}`;
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = 'Run Security Audit'; }
    }
  });

  el('toolTraceBtn')?.addEventListener('click', async () => {
    const target = (el('toolTraceTarget')?.value || '').trim();
    if (!target) return toast('Enter a host or IPv4 address', 2400);
    const maxHops = Math.max(1, Math.min(40, Number(el('toolTraceHops')?.value) || 20));
    const btn = el('toolTraceBtn');
    const out = el('toolTraceOut');
    if (btn) { btn.disabled = true; btn.textContent = 'Tracing…'; }
    if (out) out.textContent = `Tracing route to ${target} (max ${maxHops} hops)…`;
    try {
      const r = await getApp()?.RunTraceroute(target, maxHops);
      if (!r) return;
      const lines = [`Traceroute to ${r.target} (${r.targetIp || '?'}) — ${(r.durationMs / 1000).toFixed(2)}s${r.completed ? ' [reached]' : ' [incomplete]'}`, ''];
      for (const h of (r.hops || [])) {
        if (h.timedOut) {
          lines.push(`  ${String(h.hop).padStart(2)}   *          timeout`);
        } else {
          const sc = h.isPrivate ? 'LAN ' : 'WAN ';
          lines.push(`  ${String(h.hop).padStart(2)}   ${(h.ip || '').padEnd(15)}  ${String(h.rttMs.toFixed(1) + ' ms').padStart(8)}  ${sc} ${h.hostname || ''}`);
        }
      }
      if (out) out.textContent = lines.join('\n');
    } catch (e) {
      if (out) out.textContent = `Traceroute error: ${e}`;
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = 'Run Traceroute'; }
    }
  });

  el('toolDnsBtn')?.addEventListener('click', async () => {
    const domain = (el('toolDnsDomain')?.value || 'example.com').trim();
    const custom = (el('toolDnsCustom')?.value || '').trim();
    const btn = el('toolDnsBtn');
    const out = el('toolDnsOut');
    if (btn) { btn.disabled = true; btn.textContent = 'Testing…'; }
    if (out) out.textContent = `Benchmarking DNS resolvers for ${domain}…`;
    try {
      const rep = await getApp()?.RunDNSBenchmark(domain, custom);
      if (!rep) return;
      const lines = [`DNS Benchmark for ${rep.domain}`, ''];
      for (const r of (rep.results || [])) {
        if (!r.ok) {
          lines.push(`  ${r.label.padEnd(12)} ${(r.server || '').padEnd(18)} ERR   ${r.error || ''}`);
        } else {
          lines.push(`  ${r.label.padEnd(12)} ${(r.server || '').padEnd(18)} ${String(r.rttMs.toFixed(1) + ' ms').padStart(8)}  ${(r.answers || []).join(', ')}`);
        }
      }
      lines.push('');
      if (rep.fastest) lines.push(`Fastest: ${rep.fastest}`);
      if (rep.note) lines.push(`Note:    ${rep.note}`);
      if (out) out.textContent = lines.join('\n');
    } catch (e) {
      if (out) out.textContent = `DNS error: ${e}`;
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = 'Run DNS Benchmark'; }
    }
  });

  el('ctxMenu').querySelectorAll('[data-ctx]').forEach((btn) => btn.addEventListener('click', async () => {
    const h = state.ctxIP ? state.hosts.get(state.ctxIP) : null;
    if (!h) return;
    switch (btn.dataset.ctx) {
      case 'web': getApp()?.OpenURL(webUrlForHost(h)); break;
      case 'rdp': getApp()?.OpenRDP(h.ip); break;
      case 'smb': getApp()?.OpenSMB(h.ip); break;
      case 'ssh': getApp()?.OpenSSH(h.ip); break;
      case 'wol': if (h.mac) { await getApp()?.WakeOnLAN(h.mac, '255.255.255.255', 9); toast(`WoL sent to ${h.mac}`); } break;
      case 'refresh-host': await refreshSingleHost(h.ip); break;
      case 'diag': openDiagWindow(h.ip, true, (h.openPorts || []).includes(80) ? '80' : ''); break;
      case 'conflict': runConflictCheck(h.ip); break;
      case 'snmp': switchTab('tools'); await runSNMPQuery(h.ip); break;
      case 'set-type': openTypePicker(h.ip, null); break;
      case 'check-vendor': openMacVendorModal(h.ip); break;
      case 'edit-notes': openHostNoteModal(h.ip); break;
      case 'details': await setInspectorEnabled(true, true); break;
      case 'toggle-mute': await toggleMuteHostActions(h.ip); break;
      case 'host-rule': openHostRuleModal(h.ip); break;
      case 'toggle-baseline':
        await toggleHostBaseline(h.ip);
        break;
      case 'toggle-hopping':
        await toggleHostHopping(h.ip);
        break;
      case 'reset-rel':
        await resetHostRel(h.ip);
        break;
      case 'toggle-rel':
        await toggleHostIgnoreRel(h.ip);
        break;
      case 'toggle-park':
        if (h.parked) {
          await getApp()?.SetHostParked(h.mac || '', h.ip, false, '', false);
          toast(`${h.ip} restored from TEMP`, 2200);
        } else {
          openParkModal(h.ip);
        }
        break;
      case 'toggle-shared-ip':
        await getApp()?.SetIPShared(h.ip, !h.sharedIp, '');
        toast(!h.sharedIp ? `${h.ip} marked as Shared / Test IP (MAC swap alerts silenced)` : `${h.ip} unmarked as Shared / Test IP`, 2600);
        break;
      case 'copy-ip': copyText(h.ip, 'IP copied'); break;
      case 'copy-mac': h.mac && copyText(h.mac, 'MAC copied'); break;
      case 'copy-json': copyText(JSON.stringify(h, null, 2), 'JSON copied'); break;
    }
  }));

  // Clickable empty-state action advice links (Scan, Watch, Scan Wi-Fi, Monitor, Diag, Tools)
  document.addEventListener('click', (e) => {
    const link = e.target.closest('[data-ui-action]');
    if (!link) return;
    switch (link.dataset.uiAction) {
      case 'scan': el('scanBtn')?.click(); break;
      case 'watch': el('watchBtn')?.click(); break;
      case 'wifi-scan': runWiFiScan(true); break;
      case 'tab-monitor': switchTab('monitor'); break;
      case 'tab-tools': switchTab('tools'); break;
      case 'open-diag': el('openDiagBtn')?.click(); break;
      case 'open-actions': openOptionsWindow('actions'); break;
    }
  });

  // Snapshot Diff Compare controls
  let lastDiffReport = null;
  const renderDiffTable = () => {
    const tbody = el('diffTableBody');
    if (!tbody || !lastDiffReport) return;
    const mode = el('diffFilterSel')?.value || 'changes';
    const items = (lastDiffReport.items || []).filter((it) => {
      if (mode === 'all') return true;
      if (mode === 'changes') return it.status !== 'unchanged';
      return it.status === mode;
    });
    if (!items.length) {
      tbody.innerHTML = '<tr><td colspan="6" class="tag-muted" style="padding:10px;text-align:center">No matching differences.</td></tr>';
      return;
    }
    tbody.innerHTML = items.map((it) => {
      const cls = `diff-row-${it.status}`;
      const badgeCls = it.status === 'added' ? 'state-online' : (it.status === 'removed' ? 'state-offline' : (it.status === 'changed' ? 'state-changed' : 'state-baseline'));
      return `<tr class="${cls}">
        <td><span class="state-pill ${badgeCls}">${esc(it.status.toUpperCase())}</span></td>
        <td class="mono">${esc(it.ip || '—')}</td>
        <td class="mono">${esc(it.mac || '—')}</td>
        <td>${esc(it.name || '—')}</td>
        <td>${esc(it.vendor || '—')}</td>
        <td class="mono">${esc(it.details || '')}</td>
      </tr>`;
    }).join('');
  };

  el('toolSnmpBtn')?.addEventListener('click', () => runSNMPQuery());
  el('diffPickBaseBtn')?.addEventListener('click', async () => {
    try {
      const p = await getApp()?.PickSnapshotFile('Select Baseline (Old) Snapshot JSON');
      if (p) el('diffBasePath').value = p;
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('diffPickTargetBtn')?.addEventListener('click', async () => {
    try {
      const p = await getApp()?.PickSnapshotFile('Select Target (New) Snapshot JSON');
      if (p) el('diffTargetPath').value = p;
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('diffUseCurBtn')?.addEventListener('click', () => {
    el('diffTargetPath').value = '@current';
    toast('Target set to live Current Scan', 1800);
  });
  el('diffFilterSel')?.addEventListener('change', renderDiffTable);
  el('diffRunBtn')?.addEventListener('click', async () => {
    const base = (el('diffBasePath').value || '').trim();
    const target = (el('diffTargetPath').value || '').trim();
    if (!base) return toast('Pick a Baseline (Old) JSON snapshot first', 2500);
    try {
      const rep = (!target || target === '@current')
        ? await getApp()?.CompareCurrentWithFile(base)
        : await getApp()?.CompareSnapshotFiles(base, target);
      lastDiffReport = rep;
      el('diffSummaryText').textContent = `+${rep.addedCount} added · -${rep.removedCount} removed · ~${rep.changedCount} changed · =${rep.unchangedCount} unchanged`;
      el('diffExportCsvBtn').disabled = false;
      el('diffExportJsonBtn').disabled = false;
      renderDiffTable();
    } catch (e) {
      toast(`Diff failed: ${e}`, 4000);
    }
  });
  el('diffExportCsvBtn')?.addEventListener('click', async () => {
    if (!lastDiffReport) return;
    try {
      const p = await getApp()?.ExportDiffCSV(lastDiffReport, el('diffFilterSel')?.value === 'all');
      if (p) toast(`Saved Diff CSV: ${p}`);
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('diffExportJsonBtn')?.addEventListener('click', async () => {
    if (!lastDiffReport) return;
    try {
      const p = await getApp()?.ExportDiffJSON(lastDiffReport);
      if (p) toast(`Saved Diff JSON: ${p}`);
    } catch (e) { toast(`${e}`, 3500); }
  });

  // Event Actions controls
  el('setWatchOnStartup')?.addEventListener('change', syncAutoScanSubOption);
  el('setScanOnStartup')?.addEventListener('change', syncAutoScanSubOption);
  el('ctxPrefAllBtn')?.addEventListener('click', () => applyCtxPrefsToUI([]));
  el('ctxPrefMinimalBtn')?.addEventListener('click', () => {
    const keep = new Set(['refresh-host', 'diag', 'edit-notes', 'copy-ip']);
    document.querySelectorAll('[data-ctx-pref]').forEach((cb) => { cb.checked = keep.has(cb.dataset.ctxPref); });
  });
  el('setAutoStart')?.addEventListener('change', async () => {
    try {
      const on = !!el('setAutoStart').checked;
      await getApp()?.SetAutoStart(on);
      toast(on ? 'Start with Windows enabled (--tray)' : 'Start with Windows disabled', 2400);
    } catch (e) {
      el('setAutoStart').checked = !el('setAutoStart').checked;
      toast(`Autostart error: ${e}`, 3500);
    }
  });
  el('monGuardPill')?.addEventListener('click', () => openOptionsWindow('actions'));
  el('monActionsPill')?.addEventListener('click', () => openOptionsWindow('actions'));
  const runActionTest = async (kind, label) => {
    try {
      const msg = await getApp()?.TestAction(kind, readActionConfig());
      toast(`${label} OK: ${msg}`, 3000);
    } catch (e) {
      toast(`${label} failed: ${e}`, 4500);
    }
    refreshActionLog();
  };
  el('actTestPopupBtn')?.addEventListener('click', () => runActionTest('popup', 'Popup'));
  el('actTestSoundBtn')?.addEventListener('click', () => runActionTest('sound', 'Sound'));
  el('actTestWebhookBtn')?.addEventListener('click', () => runActionTest('webhook', 'Webhook'));
  el('actTestScriptBtn')?.addEventListener('click', () => runActionTest('script', 'Script'));
  el('actRefreshLogBtn')?.addEventListener('click', refreshActionLog);
  el('actClearLogBtn')?.addEventListener('click', async () => { await getApp()?.ClearActionLog(); refreshActionLog(); toast('Action log cleared', 1800); });

  // Quick Edit Host Notes modal
  el('nmCloseBtn')?.addEventListener('click', closeHostNoteModal);
  el('nmCancelBtn')?.addEventListener('click', closeHostNoteModal);
  el('nmSaveBtn')?.addEventListener('click', saveHostNoteModal);
  el('nmRuleBtn')?.addEventListener('click', () => { const ip = noteModalIP; closeHostNoteModal(); if (ip) openHostRuleModal(ip); });

  // Quick Mobile/HOP declutter filter toggle
  el('hideTransientBtn')?.addEventListener('click', async () => {
    state.settings.hideMobileAndHopping = !state.settings.hideMobileAndHopping;
    renderTable();
    toast(state.settings.hideMobileAndHopping
      ? 'Hiding non-baseline mobile phones & HOP devices'
      : 'Showing all mobile phones & HOP devices', 2200);
    try { await getApp()?.SaveSettings(state.settings); } catch {}
  });

  // On-demand MAC Vendor Cross-Reference modal
  el('mvCloseBtn')?.addEventListener('click', closeMacVendorModal);
  el('mvCancelBtn')?.addEventListener('click', closeMacVendorModal);
  el('mvRevertBtn')?.addEventListener('click', async () => {
    if (!mvTarget) return;
    const t = mvTarget;
    try {
      const updated = await getApp()?.SetHostVendorOverride(t.mac || '', t.ip, '');
      if (updated?.ip) {
        state.hosts.set(updated.ip, updated);
        renderTable();
        if (state.selectedIP === updated.ip) renderInspector();
      }
      closeMacVendorModal();
      toast(`Reverted ${t.ip} vendor to embedded IEEE OUI (${updated?.vendor || 'Auto'})`, 2400);
    } catch (e) { toast(`Revert failed: ${e}`, 3000); }
  });
  el('mvSaveBtn')?.addEventListener('click', async () => {
    if (!mvTarget) return;
    const t = mvTarget;
    const customVal = (el('mvCustomInput')?.value || '').trim();
    const picked = document.querySelector('input[name="mvChoice"]:checked')?.value || '__local__';
    if (!customVal && picked === '__local__') {
      closeMacVendorModal();
      toast(`Kept local vendor (${t.vendor || 'Unknown'})`, 2000);
      return;
    }
    const finalVendor = customVal || picked;
    try {
      const updated = await getApp()?.SetHostVendorOverride(t.mac || '', t.ip, finalVendor);
      if (updated?.ip) {
        state.hosts.set(updated.ip, updated);
        renderTable();
        if (state.selectedIP === updated.ip) renderInspector();
      }
      closeMacVendorModal();
      toast(`Saved vendor for ${t.ip}: ${finalVendor}`, 2400);
    } catch (e) { toast(`Save vendor failed: ${e}`, 3000); }
  });

  // TEMP (Parked) device controls
  el('showParkedBtn')?.addEventListener('click', async () => {
    const mc = state.settings.monitor || (state.settings.monitor = {});
    mc.showParkedRows = !mc.showParkedRows;
    if (el('monShowParked')) el('monShowParked').checked = !!mc.showParkedRows;
    renderTable();
    try { await getApp()?.SaveSettings(state.settings); } catch {}
  });
  el('parkCloseBtn')?.addEventListener('click', closeParkModal);
  el('parkCancelBtn')?.addEventListener('click', closeParkModal);
  el('parkSaveBtn')?.addEventListener('click', async () => {
    if (!parkModalTarget) return;
    const t = parkModalTarget;
    const note = el('parkNoteInput').value.trim();
    const notify = !!el('parkNotifyChk').checked;
    closeParkModal();
    await getApp()?.SetHostParked(t.mac || '', t.ip, true, note, notify);
    toast(`${t.ip} marked TEMP (hidden by default)${notify ? ' — will notify when back' : ''}`, 3000);
  });

  // Column chooser & reorder controls
  el('columnsBtn')?.addEventListener('click', (e) => { e.stopPropagation(); openColumnsPanel(el('columnsBtn')); });
  el('columnsPanel')?.addEventListener('click', (e) => e.stopPropagation());
  el('colCloseBtn')?.addEventListener('click', () => el('columnsPanel')?.classList.add('hidden'));
  el('colResetBtn')?.addEventListener('click', () => { state.settings.columnWidths = {}; saveColumnPrefs([], []); });

  // Close-to-tray confirmation modal
  const closeCC = () => el('closeConfirmModal')?.classList.add('hidden');
  el('ccCloseBtn')?.addEventListener('click', closeCC);
  el('ccCancelBtn')?.addEventListener('click', closeCC);
  el('closeConfirmModal')?.addEventListener('click', (e) => { if (e.target.id === 'closeConfirmModal') closeCC(); });
  el('ccTrayBtn')?.addEventListener('click', async () => {
    const remember = !!el('ccRememberChk')?.checked;
    closeCC();
    if (remember) {
      state.settings.closeAction = 'tray';
      state.settings.minimizeToTray = true;
      if (el('setCloseAction')) el('setCloseAction').value = 'tray';
      await getApp()?.SaveSettings(state.settings);
    }
    await getApp()?.HideToTray();
  });
  el('ccExitBtn')?.addEventListener('click', async () => {
    const remember = !!el('ccRememberChk')?.checked;
    closeCC();
    if (remember) {
      state.settings.closeAction = 'exit';
      state.settings.minimizeToTray = false;
      if (el('setCloseAction')) el('setCloseAction').value = 'exit';
      await getApp()?.SaveSettings(state.settings);
    }
    await getApp()?.QuitApp();
  });

  // Per-Host Event Action Rule modal
  el('hrCloseBtn')?.addEventListener('click', closeHostRuleModal);
  el('hrCancelBtn')?.addEventListener('click', closeHostRuleModal);
  el('hrSaveBtn')?.addEventListener('click', saveHostRuleModal);
  el('hostRuleModal')?.addEventListener('click', (e) => { if (e.target.id === 'hostRuleModal') closeHostRuleModal(); });
  document.querySelectorAll('input[name="hrMode"]').forEach((r) => r.addEventListener('change', syncHostRuleVisibility));
  el('hrOverrideCh')?.addEventListener('change', syncHostRuleVisibility);
  el('hostNoteModal')?.addEventListener('click', (e) => { if (e.target.id === 'hostNoteModal') closeHostNoteModal(); });
  el('nmAlias')?.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); saveHostNoteModal(); } });
  el('nmNotes')?.addEventListener('keydown', (e) => { if (e.ctrlKey && e.key === 'Enter') { e.preventDefault(); saveHostNoteModal(); } });

  // Context-sensitive ? help buttons
  el('helpPopover')?.addEventListener('click', (e) => e.stopPropagation());
  el('hpCloseBtn')?.addEventListener('click', closeHelpPopover);
  document.querySelectorAll('.help-q[data-help]').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      openHelpPopover(btn.dataset.help, btn);
    });
  });

  // Tools
  document.querySelectorAll('[data-ui-action]').forEach(() => {});
  // Topology controls (v0.9.0)
  el('topoColorMode')?.addEventListener('change', () => renderTopologySVG());
  el('topoOnlineOnly')?.addEventListener('change', () => renderTopologySVG());
  el('topoSearchInput')?.addEventListener('input', () => renderTopologySVG());
  el('topoZoomInBtn')?.addEventListener('click', () => zoomTopologyBy(1.2));
  el('topoZoomOutBtn')?.addEventListener('click', () => zoomTopologyBy(1 / 1.2));
  el('topoFitBtn')?.addEventListener('click', () => fitTopologyView());
  el('topoRefreshBtn')?.addEventListener('click', () => refreshTopology(false, true));
  el('topoDiscoverBtn')?.addEventListener('click', async () => {
    const btn = el('topoDiscoverBtn');
    if (btn) { btn.disabled = true; btn.textContent = 'Scanning Switches…'; }
    try {
      const count = await getApp()?.DiscoverSwitchTopology?.('', 'public');
      await refreshTopology(false, false);
      toast(
        count > 0
          ? `Discovered ${count} verified switch/LLDP link(s)`
          : 'No SNMP Bridge-MIB / LLDP links found (managed switches require read-only SNMP enabled)',
        3600
      );
    } catch (e) {
      toast(`Switch discovery error: ${e}`, 3500);
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = 'Switch Ports'; }
    }
  });
  el('topoExportBtn')?.addEventListener('click', (e) => { e.stopPropagation(); el('topoExportDropdown')?.classList.toggle('hidden'); });
  el('topoExpSvgBtn')?.addEventListener('click', async () => {
    try {
      const svgEl = el('topoSvg');
      if (!svgEl || !state.topoGraph?.nodes?.length) { toast('Nothing to export'); return; }
      const xml = new XMLSerializer().serializeToString(svgEl);
      const p = await getApp()?.ExportTopologySVG(xml);
      if (p) toast(`Saved Topology SVG: ${p}`);
    } catch (e) { toast(`${e}`, 3500); }
  });
  el('topoExpDotBtn')?.addEventListener('click', async () => {
    try { const p = await getApp()?.ExportTopologyDOT(); if (p) toast(`Saved Topology DOT: ${p}`); }
    catch (e) { toast(`${e}`, 3500); }
  });
  el('topoExpJsonBtn')?.addEventListener('click', async () => {
    try { const p = await getApp()?.ExportTopologyJSON(); if (p) toast(`Saved Topology JSON: ${p}`); }
    catch (e) { toast(`${e}`, 3500); }
  });
  el('topoDetCloseBtn')?.addEventListener('click', () => { state.topoSelectedId = null; el('topoDetailPane')?.classList.add('hidden'); renderTopologySVG(); });
  el('topoActWeb')?.addEventListener('click', () => { const h = selectedTopoHost(); if (h) getApp()?.OpenURL(webUrlForHost(h)); });
  el('topoActDiag')?.addEventListener('click', () => { const h = selectedTopoHost(); if (h) openDiagWindow(h.ip, true, (h.openPorts || []).includes(80) ? '80' : ''); });
  el('topoActEdit')?.addEventListener('click', () => { const h = selectedTopoHost(); if (h) openHostNoteModal(h.ip); });
  el('topoActConflict')?.addEventListener('click', () => { const h = selectedTopoHost(); if (h) { switchTab('tools'); if (el('toolConflictIP')) el('toolConflictIP').value = h.ip; el('toolConflictBtn')?.click(); } });
  el('topoActMonitor')?.addEventListener('click', () => {
    const h = selectedTopoHost();
    if (!h) return;
    switchTab('monitor');
    selectRowInPlace(h.ip);
    const tr = document.querySelector(`#hostTableBody tr[data-ip="${h.ip}"]`);
    if (tr) tr.scrollIntoView({ behavior: 'smooth', block: 'center' });
  });
  bindTopologyPanZoom();

  // Wi-Fi Analyzer controls
  el('wifiScanBtn')?.addEventListener('click', () => runWiFiScan(true));
  el('wifiRetryBtn')?.addEventListener('click', () => runWiFiScan(true));
  el('wifiOpenLocBtn')?.addEventListener('click', () => getApp()?.OpenLocationSettings());
  el('wifiBackLanBtn')?.addEventListener('click', () => switchTab('monitor'));
  el('wifiAutoSelect')?.addEventListener('change', () => setWiFiAutoRefresh(Number(el('wifiAutoSelect').value) || 0));
  el('wifiBandSelect')?.addEventListener('change', renderWiFiTable);
  el('wifiSearchInput')?.addEventListener('input', renderWiFiTable);
  el('wifiExportBtn')?.addEventListener('click', async () => {
    try { const p = await getApp()?.ExportWiFiCSV(); if (p) toast(`Saved Wi-Fi CSV: ${p}`); }
    catch (e) { toast(`${e}`, 3500); }
  });
  document.querySelectorAll('#view-wifi .data-grid thead th.wsortable').forEach((th) => {
    th.addEventListener('click', () => {
      const k = th.dataset.wsort;
      if (state.wifiSortKey === k) state.wifiSortAsc = !state.wifiSortAsc;
      else { state.wifiSortKey = k; state.wifiSortAsc = k !== 'rssiDbm' && k !== 'signalPct'; }
      renderWiFiTable();
    });
  });

  el('toolConflictBtn')?.addEventListener('click', () => runConflictCheck());
  el('toolConflictWinBtn')?.addEventListener('click', async () => {
    el('toolConflictOut').textContent = 'Querying Windows System Event Log (Event ID 4199)…';
    try { el('toolConflictOut').textContent = await getApp()?.CheckWindowsConflictEvents(); }
    catch (e) { el('toolConflictOut').textContent = `Error: ${e}`; }
  });
  el('toolConflictRenewBtn')?.addEventListener('click', async () => {
    const adapter = el('toolConflictAdapter').value.trim() || el('adapterSelect').value;
    if (!confirm(`Run ipconfig /renew "${adapter || 'all'}" to request a fresh DHCP lease?`)) return;
    el('toolConflictOut').textContent = `Renewing DHCP lease on ${adapter || 'all adapters'}…`;
    try {
      el('toolConflictOut').textContent = await getApp()?.RenewDHCP(adapter);
      toast('DHCP lease renewed');
    } catch (e) {
      el('toolConflictOut').textContent = `Error: ${e}`;
    }
  });
  el('toolConflictGwBtn')?.addEventListener('click', () => {
    const a = activeAdapterObj();
    const url = el('toolConflictGwBtn').dataset.gw || (a?.gateway ? `http://${a.gateway}` : '');
    if (url) getApp()?.OpenURL(url);
    else toast('No gateway IP detected for active adapter', 2500);
  });

  el('toolPingBtn').addEventListener('click', async () => {
    const ip = el('toolPingIP').value.trim(); el('toolPingOut').textContent = `Pinging ${ip}…`;
    try {
      const res = await getApp()?.PingHost(ip, Number(el('toolPingCount').value) || 4, Number(el('toolPingTimeout').value) || 800);
      el('toolPingOut').textContent = (res.samples || []).map((s) => s.ok ? `Reply #${s.seq} from ${res.ip}: time=${s.rttMs.toFixed(1)}ms TTL=${s.ttl}` : `Request #${s.seq} timed out.`).join('\n') + `\n\nSent=${res.sent} Received=${res.received} Loss=${res.lossPct.toFixed(0)}% Min/Avg/Max=${res.minMs}/${res.avgMs}/${res.maxMs} ms`;
    } catch (e) { el('toolPingOut').textContent = `Error: ${e}`; }
  });
  el('toolWolBtn').addEventListener('click', async () => {
    try { await getApp()?.WakeOnLAN(el('toolWolMac').value.trim(), el('toolWolBcast').value.trim(), Number(el('toolWolPort').value) || 9); el('toolWolOut').textContent = 'Magic packet sent.'; }
    catch (e) { el('toolWolOut').textContent = `Error: ${e}`; }
  });
  el('toolOuiBtn').addEventListener('click', async () => {
    const r = await getApp()?.LookupMAC(el('toolOuiMac').value.trim());
    el('toolOuiOut').textContent = r ? `MAC: ${r.mac}\nVendor: ${r.vendor}\nRandomized: ${r.randomized}` : 'No result';
  });
  el('toolSubnetBtn').addEventListener('click', async () => {
    try { const s = await getApp()?.CalcSubnet(el('toolSubnetCidr').value.trim()); el('toolSubnetOut').textContent = `CIDR: ${s.cidr}\nNetwork: ${s.network}\nBroadcast: ${s.broadcast}\nMask: ${s.mask} (wildcard ${s.wildcard})\nUsable: ${s.firstUsable} – ${s.lastUsable}\nHost count: ${s.usableHosts} (total ${s.totalIps})\nRFC1918: ${s.isPrivate}`; }
    catch (e) { el('toolSubnetOut').textContent = `Error: ${e}`; }
  });

  // About links
  const openGh = () => getApp()?.OpenURL(state.appInfo?.githubUrl || 'https://github.com/limbo666/ProbeWire');
  const openLic = () => getApp()?.OpenURL('https://www.apache.org/licenses/LICENSE-2.0');
  el('aboutGithubLink').addEventListener('click', openGh);
  el('aboutOpenGithubBtn').addEventListener('click', openGh);
  el('aboutLicenseLink').addEventListener('click', openLic);
  el('aboutOpenLicenseBtn').addEventListener('click', openLic);

  // Mark custom when scan options edited
  ['optIcmp','optArp','optAliveOnlyArp','optMdns','optSsdp','optDns','optNetbios','optTcp','optBanners','optPortPreset','optCustomPorts','optTimeout','optRetries','optConcurrency']
    .forEach((id) => el(id).addEventListener('change', () => { el('profileSelect').value = 'custom'; }));

  // Wails runtime events
  const rt = getRuntime();
  if (rt?.EventsOn) {
    rt.EventsOn('scan:progress', (p) => {
      if (!state.scanning) startBanner('Sweeping subnet…');
      const isP2 = (p.phase || '').includes('2/2');
      el('scanPhaseTag').textContent = isP2 ? 'PHASE 2/2' : 'PHASE 1/2';
      el('scanPhaseLabel').textContent = isP2 ? 'Fingerprinting discovered hosts…' : 'Sweeping subnet targets…';
      el('mProbed').textContent = `${p.scanned}/${p.total}`; el('mPct').textContent = `${p.percent || 0}%`;
      el('mAlive').textContent = `${p.found}`; el('mEnriched').textContent = `${p.enriched || 0}/${p.found || 0}`;
      el('mCurrent').textContent = p.currentIp || '—'; el('scanTrackFill').style.width = `${p.percent || 0}%`;
      setStatus(`${p.phase} — ${p.scanned}/${p.total} (${p.percent}%) · Alive: ${p.found}`, 'busy', p.percent || 0);
    });
    rt.EventsOn('scan:host', (h) => {
      if (!h?.ip) return;
      const prev = state.hosts.get(h.ip);
      if (prev) {
        // Merge live discovery updates while preserving user annotations, monitor state & reliability during the sweep.
        state.hosts.set(h.ip, {
          ...prev,
          ...h,
          alias: h.alias || prev.alias,
          notes: h.notes || prev.notes,
          group: h.group || prev.group,
          color: h.color || prev.color,
          typeOverride: h.typeOverride || prev.typeOverride,
          observedName: h.observedName || prev.observedName,
          uplinkParent: h.uplinkParent || prev.uplinkParent,
          uplinkPort: h.uplinkPort || prev.uplinkPort,
          parked: h.parked ?? prev.parked,
          parkedNote: h.parkedNote || prev.parkedNote,
          notifyOnReturn: h.notifyOnReturn ?? prev.notifyOnReturn,
          hopping: h.hopping ?? prev.hopping,
          inBaseline: h.inBaseline ?? prev.inBaseline,
          ignoreReliability: h.ignoreReliability ?? prev.ignoreReliability,
          sharedIp: h.sharedIp ?? prev.sharedIp,
          ipHistoryCount: h.ipHistoryCount || prev.ipHistoryCount,
          monitorState: h.monitorState || prev.monitorState,
          watchSeen: h.watchSeen || prev.watchSeen,
          watchTotal: h.watchTotal || prev.watchTotal,
          reliabilityPct: h.reliabilityPct || prev.reliabilityPct,
          reliabilityLabel: h.reliabilityLabel || prev.reliabilityLabel,
          lastChange: h.lastChange || prev.lastChange,
          hostname: h.hostname || prev.hostname,
          vendor: (h.vendor && h.vendor !== 'Unknown') ? h.vendor : (prev.vendor || h.vendor)
        });
      } else {
        state.hosts.set(h.ip, h);
      }
      scheduleRender();
    });
    rt.EventsOn('snmp:updated', (info) => {
      if (!info?.ip) return;
      state.snmpCache.set(info.ip, info);
      if (state.selectedIP === info.ip) renderInspectorSNMP(info.ip);
    });
    rt.EventsOn('host:updated', (h) => {
      if (!h || !h.ip) return;
      state.hosts.set(h.ip, h);
      scheduleRender();
      if (state.selectedIP === h.ip) renderInspector();
      if (el('view-topology')?.classList.contains('active')) refreshTopology(false);
    });
    rt.EventsOn('scan:done', (summary) => {
      if (summary?.cancelled) {
        stopBanner(`Scan cancelled — previous host states preserved`, 'idle');
        return;
      }
      state.lastSummary = summary; state.hosts.clear();
      state.reportSource = 'live';
      state.reportAt = parseSummaryTimestamp(summary) || Date.now();
      for (const h of summary.hosts || []) state.hosts.set(h.ip, h);
      stopBanner(`Done (${summary.profile}) — ${summary.foundHosts} host(s) in ${(summary.durationMs / 1000).toFixed(2)}s`, 'ok');
      renderTable(); renderInspector(); applyReportModeUI();
      if (el('tabTopoCount')) el('tabTopoCount').textContent = String(state.hosts.size);
      if (el('view-topology')?.classList.contains('active')) refreshTopology(false);
    });
    rt.EventsOn('scan:cancelled', () => {
      // Restore previously completed host list if preliminary streaming occurred before baseline.
      if (state.lastSummary?.hosts?.length) {
        state.hosts.clear();
        for (const h of state.lastSummary.hosts) state.hosts.set(h.ip, h);
        renderTable(); renderInspector();
      }
      stopBanner('Scan stopped — previous host states preserved', 'idle');
      toast('Scan stopped — no false MISS/OFFLINE marks added', 3000);
    });
    rt.EventsOn('monitor:status', renderMonitorBar);
    rt.EventsOn('action:log', () => {
      if (!el('optionsWindow').classList.contains('hidden') && el('pcat-actions').classList.contains('active')) refreshActionLog();
    });
    rt.EventsOn('ui:navigate', (tab) => { if (tab) switchTab(tab); });
    rt.EventsOn('ui:open-diag', () => { el('openDiagBtn')?.click(); });
    rt.EventsOn('ui:open-options', (cat) => { openOptionsWindow(cat || 'general'); });
    rt.EventsOn('ui:run-scan', () => { if (!state.scanning) el('scanBtn')?.click(); });
    rt.EventsOn('ui:toggle-watch', () => { el('watchBtn')?.click(); });
    rt.EventsOn('ui:confirm-close', () => { el('closeConfirmModal')?.classList.remove('hidden'); });
    rt.EventsOn('autostart:updated', (on) => { if (el('setAutoStart')) el('setAutoStart').checked = !!on; });
    rt.EventsOn('settings:updated', (s) => {
      if (!s) return;
      state.settings = s;
      applyMonitorConfigToUI(s.monitor);
      applyCtxPrefsToUI(s.hiddenCtxItems);
      applyCtxMenuVisibility(s.hiddenCtxItems);
      if (el('setInspectorAuto')) el('setInspectorAuto').checked = !s.inspectorDisabled;
      syncInspectorToggleBtn();
      if (el('setCloseAction')) el('setCloseAction').value = s.closeAction || (s.minimizeToTray ? 'tray' : '');
    });
    rt.EventsOn('netfp:switched', async (info) => {
      if (!info) return;
      // Clear stale hosts/baseline/topology immediately so the previous network is never poisoned.
      state.hosts.clear();
      state.lastSummary = null;
      state.reportSource = 'none';
      state.reportAt = 0;
      state.selectedIP = null;
      state.topoGraph = null;
      state.topoSelectedId = null;
      state.topoFirstFitDone = false;
      state.snmpCache.clear();
      renderTable();
      renderInspector();
      applyReportModeUI();
      if (el('view-topology')?.classList.contains('active')) renderTopologySVG();

      if (info.profileChanged) {
        await loadProfilesAndSession();
      }
      await loadAdapters();
      if (info.newCidr && !state.settings?.adapterTargets?.[el('adapterSelect')?.value || '']) {
        el('targetsInput').value = info.newCidr;
        el('optTargets').value = info.newCidr;
      }
      const fromLbl = info.prevName || 'previous network';
      const toLbl = info.newName || info.newCidr || 'new network';
      const profNote = info.profileChanged ? ` (profile → ${info.profileName})` : '';
      toast(`Network switched: ${fromLbl} → ${toLbl}${profNote} — workspace isolated`, 4500);
      if (info.reason !== 'scan') maybeAutoScan(state.activeFP, 'Network switched');
    });
    rt.EventsOn('netfp:active', (det) => {
      state.activeFP = det;
      updateStatusFP(det);
    });
    rt.EventsOn('monitor:event', (ev) => {
      state.events.unshift(ev); if (state.events.length > 1000) state.events.pop();
      if (document.getElementById('view-events').classList.contains('active')) renderEvents();
      if (['NEW_HOST','HOST_OFFLINE','MAC_CHANGED'].includes(ev.type)) toast(`[${ev.type}] ${ev.ip || ''} ${ev.name || ev.details}`, 3500);
    });
    rt.EventsOn('scan:error', (msg) => { stopBanner(`Error: ${msg}`, 'err'); toast(`Scan error: ${msg}`, 4500); });
    rt.EventsOn('diag:sample', (payload) => updateDiagUI(payload.sample, payload.stats));
    rt.EventsOn('diag:done', (st) => { state.diagRunning = false; el('diagStartBtn').classList.remove('hidden'); el('diagStopBtn').classList.add('hidden'); updateDiagUI(null, st); });
    rt.EventsOn('diag:error', (msg) => { state.diagRunning = false; el('diagStartBtn').classList.remove('hidden'); el('diagStopBtn').classList.add('hidden'); el('diagStatusDot').className = 'status-dot err'; toast(`Diagnostic error: ${msg}`, 4000); });
  }
}

document.addEventListener('DOMContentLoaded', () => {
  bindEvents();
  init();
  setInterval(() => { if (state.reportSource !== 'none') applyReportModeUI(); }, 30000);
});

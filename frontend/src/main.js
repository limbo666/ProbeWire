const getApp = () => window.go?.main?.App;
const getRuntime = () => window.runtime;
const el = (id) => document.getElementById(id);

const DEVICE_TYPES = ['router', 'ap', 'switch', 'pc', 'server', 'mobile', 'camera', 'iot', 'printer', 'nas', 'media', 'vm', 'unknown'];

const COLOR_ORDER = ['red', 'amber', 'green', 'blue', 'purple', 'cyan', 'gray', ''];
const COLOR_LABELS = {
  '': 'None', red: 'Red', amber: 'Amber', green: 'Green',
  blue: 'Blue', purple: 'Purple', cyan: 'Cyan', gray: 'Gray'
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
  scanStartedAt: 0,
  elapsedTimer: null,
  renderQueued: false,
  lastSummary: null,
  sortKey: 'ip',
  sortAsc: true,
  filters: {
    states: new Set(),   // empty = all
    types: new Set(),
    vendors: new Set(),
    names: new Set(),
    colors: new Set()
  },
  diagRunning: false,
  diagSamples: [],
  diagStats: null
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
  document.querySelectorAll('.tab-strip .tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === name));
  document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === `view-${name}`));
  if (name === 'events') refreshEvents();
}

function switchPrefsCat(name) {
  document.querySelectorAll('.prefs-cat').forEach((b) => b.classList.toggle('active', b.dataset.pcat === name));
  document.querySelectorAll('.prefs-page').forEach((p) => p.classList.toggle('active', p.id === `pcat-${name}`));
}

function switchInspTab(name) {
  state.inspTab = name;
  document.querySelectorAll('.insp-tab').forEach((b) => b.classList.toggle('active', b.dataset.insp === name));
  document.querySelectorAll('.insp-pane').forEach((p) => p.classList.toggle('active', p.id === `insp-${name}`));
}

function displayName(h) {
  return h.alias || h.hostname || h.upnpName || h.httpTitle || h.netbiosName || '';
}

function webUrlForHost(h) {
  const p = (h.openPorts || []).find((x) => webPorts.has(x));
  if (!p) return `http://${h.ip}`;
  const proto = webPorts.get(p);
  return (p === 80 || p === 443) ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${p}`;
}

function readMonitorConfig() {
  const interval = Math.max(5, Number(el('monIntervalInput').value) || Number(el('watchIntervalSelect').value) || 30);
  const grace = Math.max(1, Math.min(10, Number(el('monGraceInput').value) || 2));
  const minRel = Math.max(3, Math.min(50, Number(el('monMinRelInput')?.value) || 5));
  el('monIntervalInput').value = String(interval);
  if (el('monMinRelInput')) el('monMinRelInput').value = String(minRel);
  if ([15, 30, 60, 120, 300, 600].includes(interval)) el('watchIntervalSelect').value = String(interval);
  return {
    enabled: true,
    intervalSec: interval,
    graceCycles: grace,
    minReliableRuns: minRel,
    trackPorts: el('monTrackPorts').checked,
    trackIpMac: el('monTrackIpMac').checked,
    trackMissing: el('monTrackMissing').checked,
    emitDupMac: el('monEmitDupMac').checked,
    keepOfflineRows: el('monKeepOffline').checked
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
}

function readSettingsFromOptionsUI() {
  return {
    ...state.settings,
    theme: el('setTheme').value,
    density: el('setDensity').value,
    defaultProfile: el('setDefaultProfile').value,
    groupByColor: el('setGroupByColor').checked,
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
  el('groupByColorChk').checked = !!s.groupByColor;
  el('setPersistResults').checked = !!s.persistResults;
  el('setPersistEvents').checked = !!s.persistEvents;
  el('setPersistAnnotations').checked = s.persistAnnotations !== false;
  el('setPersistOptions').checked = s.persistOptions !== false;
  el('ouiCountText').textContent = `${Number(s.ouiCount || 0).toLocaleString()} entries`;
  el('statusOui').textContent = `OUI: ${Number(s.ouiCount || 0).toLocaleString()}`;
  el('ouiUpdatedText').textContent = s.ouiUpdatedAt || 'Embedded';
  applyMonitorConfigToUI(s.monitor);
}

function activeProfileObj() {
  return state.profiles.find((p) => p.id === state.settings.activeProfileId) || state.profiles[0] || { id: 'default', name: 'Default (Ad-hoc)' };
}

function renderProfilesUI() {
  const sel = el('netProfileSelect');
  sel.innerHTML = '';
  for (const p of state.profiles) {
    const o = document.createElement('option');
    o.value = p.id;
    o.textContent = p.name;
    sel.appendChild(o);
  }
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
          <div class="profile-name">${esc(p.name)} ${isAct ? '<span class="tag tag-ok">ACTIVE</span>' : ''}</div>
          <div class="profile-sub mono">${esc(meta)}${p.description ? ` — ${esc(p.description)}` : ''}</div>
        </div>
        <div class="profile-btns">
          ${isAct ? '' : `<button class="btn btn-sm" data-pswitch="${esc(p.id)}">Switch</button>`}
          ${p.id === 'default' ? '' : `<button class="btn btn-sm" data-pdel="${esc(p.id)}">Delete</button>`}
        </div>
      </div>
    `;
  }).join('');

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

  const session = await app.GetInitialSession();
  state.hosts.clear();
  if (session && (session.hosts || []).length > 0) {
    state.lastSummary = session;
    for (const h of session.hosts) state.hosts.set(h.ip, h);
  } else {
    state.lastSummary = null;
  }
  state.selectedIP = null;
  renderTable();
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
      const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
      if (a) { el('targetsInput').value = a.cidr; el('optTargets').value = a.cidr; }
    }
    toast(`Switched to profile: ${activeProfileObj().name}`);
  } catch (e) { toast(`Switch failed: ${e}`, 3500); }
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
  } catch (err) {
    toast(`Init error: ${err}`, 4000);
  }
}

async function loadAdapters() {
  const app = getApp();
  if (!app) return;
  state.adapters = (await app.ListAdapters()) || [];
  const sel = el('adapterSelect');
  sel.innerHTML = '';
  if (!state.adapters.length) { sel.innerHTML = '<option value="">No active adapters</option>'; return; }
  for (const a of state.adapters) {
    const opt = document.createElement('option');
    opt.value = a.name;
    const tag = a.isWireless ? 'Wi-Fi' : a.type === 'ethernet' ? 'LAN' : a.type.toUpperCase();
    opt.textContent = `[${tag}] ${a.name} (${a.ip})`;
    sel.appendChild(opt);
  }
  const pref = state.adapters.find((a) => a.type === 'ethernet' && a.gateway)
    || state.adapters.find((a) => a.isWireless && a.gateway)
    || state.adapters[0];
  sel.value = pref.name;
  if (!el('targetsInput').value.trim()) {
    el('targetsInput').value = pref.cidr;
    el('optTargets').value = pref.cidr;
  }
  el('newProfTargets').value = el('targetsInput').value || pref.cidr;
  el('toolSubnetCidr').value = pref.cidr;
  if (pref.gateway) el('toolPingIP').value = pref.gateway;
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

function renderMonitorBar(st) {
  if (!st) return;
  state.monStatus = st;
  const tag = el('monStateTag');
  if (st.active) {
    tag.textContent = st.sweeping ? 'WATCH • SWEEPING' : 'WATCHING';
    tag.className = 'mon-tag active';
    el('monInfoText').textContent = `${activeProfileObj().name} • Cycle #${st.cycle} • Every ${st.intervalSec}s • Grace ${st.graceCycles}`;
  } else if (st.baselineSet) {
    tag.textContent = 'BASELINE';
    tag.className = 'mon-tag';
    el('monInfoText').textContent = `${activeProfileObj().name} • Cycle #${st.cycle} • Grace ${st.graceCycles}`;
  } else {
    tag.textContent = 'READY';
    tag.className = 'mon-tag';
    el('monInfoText').textContent = `${activeProfileObj().name} — click Scan or Watch`;
  }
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
  picker.style.left = `${Math.min(rect.left, window.innerWidth - 210)}px`;
  picker.style.top = `${Math.min(rect.bottom + 4, window.innerHeight - 40)}px`;
  picker.classList.remove('hidden');
  picker.querySelectorAll('button').forEach((b) => {
    b.addEventListener('click', (e) => {
      e.stopPropagation();
      picker.classList.add('hidden');
      setHostColor(state.pickerIP, b.dataset.c);
    });
  });
}

function countActiveFilters() {
  const f = state.filters;
  let n = 0;
  if (f.states.size) n += f.states.size;
  if (f.types.size) n += f.types.size;
  if (f.vendors.size) n += f.vendors.size;
  if (f.names.size) n += f.names.size;
  if (f.colors.size) n += f.colors.size;
  if (el('filterPrivateChk')?.checked) n++;
  if (el('filterDupChk')?.checked) n++;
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
  state.filters.states.clear();
  state.filters.types.clear();
  state.filters.vendors.clear();
  state.filters.names.clear();
  state.filters.colors.clear();
  el('filterPrivateChk').checked = false;
  el('filterDupChk').checked = false;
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

  const stateLabels = { baseline: 'BASE', online: 'ONLINE', new: 'NEW', changed: 'CHANGED', missing: 'MISS', offline: 'OFFLINE' };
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

  let arr = Array.from(state.hosts.values());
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

  if (q) {
    arr = arr.filter((h) => [
      h.ip, h.mac, h.vendor, h.alias, h.hostname, h.netbiosName, h.mdnsHostname,
      h.upnpName, h.upnpModel, h.httpTitle, h.sshBanner, h.deviceType, h.group,
      h.color, h.notes, h.monitorState, h.lastChange, (h.openPorts || []).join(' ')
    ].join(' ').toLowerCase().includes(q));
  }

  const groupByColor = el('groupByColorChk').checked;
  const stateRank = { new: 1, changed: 2, offline: 3, missing: 4, online: 5, baseline: 6 };
  const dir = state.sortAsc ? 1 : -1;
  arr.sort((a, b) => {
    if (groupByColor) {
      const cr = colorRank(a.color) - colorRank(b.color);
      if (cr !== 0) return cr;
    }
    switch (state.sortKey) {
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

function updateSummary() {
  const arr = Array.from(state.hosts.values());
  const online = arr.filter((h) => h.online !== false && h.monitorState !== 'offline' && h.monitorState !== 'missing').length;
  el('tabHostCount').textContent = String(online);
  const ports = arr.reduce((s, h) => s + (h.openPorts?.length || 0), 0);
  const dur = state.lastSummary ? (state.lastSummary.durationMs >= 1000 ? `${(state.lastSummary.durationMs / 1000).toFixed(2)}s` : `${state.lastSummary.durationMs}ms`) : '—';
  el('summaryInline').textContent = `${online} online / ${arr.length} total · ${ports} ports · ${dur}`;
  el('exportBtn').disabled = arr.length === 0 || state.scanning;
}

function renderTable() {
  const rows = filteredHosts();
  const tbody = el('hostTableBody');
  const empty = el('emptyState');

  document.querySelectorAll('#view-monitor .data-grid thead th.sortable').forEach((th) => {
    th.classList.remove('sort-asc', 'sort-desc');
    if (th.dataset.sort === state.sortKey) th.classList.add(state.sortAsc ? 'sort-asc' : 'sort-desc');
  });

  if (state.hosts.size === 0) {
    tbody.innerHTML = '';
    empty.classList.remove('hidden');
    empty.innerHTML = state.scanning
      ? 'Probing network targets — alive hosts will appear here as they respond…'
      : 'No hosts loaded. Select an adapter or target range and click <strong>Scan</strong> or <strong>Watch</strong>.';
    updateSummary();
    return;
  }
  empty.classList.add('hidden');

  // Auto-show Reliability column ONLY once Watch has gathered enough sweeps for meaningful stats.
  const showRel = Array.from(state.hosts.values()).some((h) => !!h.reliabilityLabel);
  const thRel = el('thReliability');
  if (thRel) thRel.classList.toggle('hidden', !showRel);

  tbody.innerHTML = rows.map((h) => {
    const sel = state.selectedIP === h.ip ? 'selected' : '';
    const mState = h.monitorState || '';
    const rowCls = h.probing ? 'row-probing' : (mState === 'new' ? 'row-new' : mState === 'changed' ? 'row-changed' : mState === 'missing' ? 'row-missing' : mState === 'offline' ? 'row-offline' : '');
    const swCls = h.color ? `c-tag-${h.color}` : 'c-tag-none';
    const ipTags = [];
    if (h.isSelf) ipTags.push('<span class="tag">SELF</span>');
    if (h.isGateway) ipTags.push('<span class="tag tag-ok">GW</span>');
    const macTags = [];
    if (h.randomizedMac) macTags.push('<span class="tag tag-muted">PRIV</span>');
    if (h.duplicateMac) macTags.push('<span class="tag tag-warn">DUP</span>');
    const grpTag = h.group ? `<span class="tag">${esc(h.group.toUpperCase())}</span>` : '';
    const rawName = displayName(h);
    const nameCell = rawName ? `${esc(rawName)}${grpTag}` : (h.probing ? '<span class="probing-tag">probing…</span>' : '—');
    const ports = (h.openPorts || []).join(', ') || (h.probing ? '…' : '—');
    const rtt = h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—';
    let relCell = '';
    if (showRel) {
      if (h.reliabilityLabel) {
        const cls = h.reliabilityLabel === 'stable' ? 'c-ok' : (h.reliabilityLabel === 'fair' ? 'c-warn' : 'c-err');
        relCell = `<td class="col-num mono ${cls}" title="Seen ${h.watchSeen}/${h.watchTotal} sweeps (${h.reliabilityPct.toFixed(1)}%) — ${h.reliabilityLabel}">${h.reliabilityPct.toFixed(0)}%</td>`;
      } else {
        relCell = `<td class="col-num mono tag-muted" title="Collecting samples (${h.watchSeen || 0}/${h.watchTotal || 0})">${h.watchTotal ? `${h.watchSeen}/${h.watchTotal}` : '—'}</td>`;
      }
    }
    const viaOrChange = h.lastChange ? `<span class="${mState === 'offline' ? 'c-err' : 'c-warn'}">${esc(h.lastChange)}</span>` : esc((h.discoveryModes || []).join('+'));

    return `
      <tr data-ip="${esc(h.ip)}" class="${sel} ${rowCls}">
        <td>${stateBadge(h)}</td>
        <td class="color-cell"><button class="color-swatch-btn ${swCls}" data-color-ip="${esc(h.ip)}" title="Color: ${COLOR_LABELS[h.color || '']} (click to change)"></button></td>
        <td class="mono">${esc(h.ip)}${ipTags.join('')}</td>
        <td title="${esc(rawName)}">${nameCell}</td>
        <td class="mono">${esc(h.mac || '—')}${macTags.join('')}</td>
        <td title="${esc(h.vendor)}">${esc(h.vendor || '—')}</td>
        <td><button class="type-cell-btn" data-type-ip="${esc(h.ip)}" title="${h.typeOverride ? 'Manual override — click to edit type or revert to Auto-detect' : 'Click to manually assign device type'}">${esc(h.deviceType || 'unknown')}${h.typeOverride ? '<span class="type-manual-mark">*</span>' : ''}</button></td>
        <td class="col-num ${rttCls(h.rttMs)}">${rtt}</td>
        ${relCell}
        <td class="mono" title="${esc(ports)}">${esc(ports)}</td>
        <td class="mono tag-muted">${viaOrChange}</td>
      </tr>
    `;
  }).join('');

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

  tbody.querySelectorAll('tr').forEach((tr) => {
    const ip = tr.dataset.ip;
    tr.addEventListener('click', () => { state.selectedIP = ip; renderTable(); renderInspector(); });
    tr.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      state.selectedIP = ip;
      state.ctxIP = ip;
      renderTable(); renderInspector();
      const menu = el('ctxMenu');
      el('ctxColorRow').innerHTML = COLOR_ORDER.map((c) => `<button class="color-swatch-btn ${c ? `c-tag-${c}` : 'c-tag-none'}" data-ctx-color="${c}" title="${COLOR_LABELS[c]}"></button>`).join('');
      el('ctxColorRow').querySelectorAll('button').forEach((cb) => cb.addEventListener('click', (ev) => {
        ev.stopPropagation();
        menu.classList.add('hidden');
        setHostColor(ip, cb.dataset.ctxColor);
      }));
      menu.style.left = `${Math.min(e.clientX, window.innerWidth - 205)}px`;
      menu.style.top = `${Math.min(e.clientY, window.innerHeight - 280)}px`;
      menu.classList.remove('hidden');
    });
  });
  updateSummary();
}

function kvRow(label, val, mono = false) { return `<tr><th>${esc(label)}</th><td class="${mono ? 'mono' : ''}">${val}</td></tr>`; }

function renderInspector() {
  const pane = el('inspector');
  const h = state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  if (!h) { pane.classList.add('hidden'); return; }
  pane.classList.remove('hidden');
  el('inspIP').textContent = h.ip;
  el('inspSub').textContent = displayName(h) || h.vendor || 'Discovered host';

  const conf = h.typeConfidence ? `${h.deviceType} (${h.typeConfidence}%)` : h.deviceType;
  el('insp-overview').innerHTML = `<table class="kv-table">
    ${kvRow('Monitor State', `${stateBadge(h)}${h.lastChange ? ` <span class="tag-muted">${esc(h.lastChange)}</span>` : ''}`)}
    ${kvRow('Color Group', `<span class="color-swatch-btn ${h.color ? `c-tag-${h.color}` : 'c-tag-none'}" style="cursor:default"></span> ${esc(COLOR_LABELS[h.color || ''])}`)}
    ${kvRow('Alias', esc(h.alias || '—'))}
    ${kvRow('Group', esc(h.group || '—'))}
    ${kvRow('Vendor', esc(h.vendor || 'Unknown'))}
    ${kvRow('MAC', esc(h.mac || '—') + (h.randomizedMac ? ' <span class="tag tag-muted">PRIV</span>' : '') + (h.duplicateMac ? ' <span class="tag tag-warn">DUP</span>' : ''), true)}
    ${kvRow('Device Type', `${esc(conf)}${h.typeReason ? `<br><span class="tag-muted">${esc(h.typeReason)}</span>` : ''}`)}
    ${kvRow('OS Hint / TTL', esc(h.osHint ? `${h.osHint} (TTL ${h.ttl})` : (h.ttl ? `TTL ${h.ttl}` : '—')))}
    ${kvRow('Latency', h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—', true)}
    ${kvRow('Reliability', h.reliabilityLabel
      ? `<span class="${h.reliabilityLabel === 'stable' ? 'c-ok' : (h.reliabilityLabel === 'fair' ? 'c-warn' : 'c-err')}">${h.reliabilityPct.toFixed(1)}% (${esc(h.reliabilityLabel)})</span> — ${h.watchSeen}/${h.watchTotal} sweeps`
      : (h.watchTotal > 0 ? `<span class="tag-muted">Collecting (${h.watchSeen}/${h.watchTotal} sweeps)</span>` : '—'))}
    ${kvRow('Discovery', esc((h.discoveryModes || []).join(', ')), true)}
    ${kvRow('First / Last', `${esc(h.firstSeen ? new Date(h.firstSeen).toLocaleTimeString() : '—')} / ${esc(h.lastSeen ? new Date(h.lastSeen).toLocaleTimeString() : '—')}`, true)}
  </table>`;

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
}

async function refreshEvents() {
  state.events = (await getApp()?.GetEvents()) || [];
  renderEvents();
}

function renderEvents() {
  const q = el('evSearchInput').value.trim().toLowerCase();
  const tf = el('evTypeFilter').value;
  let rows = state.events.slice();
  if (tf) rows = rows.filter((e) => e.type === tf);
  if (q) rows = rows.filter((e) => [e.ip, e.mac, e.name, e.vendor, e.details, e.type].join(' ').toLowerCase().includes(q));
  el('evSummaryInline').textContent = `${rows.length} event(s)`;
  const tbody = el('eventsTableBody');
  const empty = el('evEmptyState');
  if (!rows.length) { tbody.innerHTML = ''; empty.classList.remove('hidden'); return; }
  empty.classList.add('hidden');
  tbody.innerHTML = rows.map((e) => `<tr>
    <td class="mono">${esc(e.timestamp ? new Date(e.timestamp).toLocaleTimeString() : '—')}</td>
    <td class="col-num mono">#${e.cycle}</td>
    <td><span class="sev-pill sev-${esc(e.severity)}">${esc(e.severity)}</span></td>
    <td class="mono">${esc(e.type)}</td>
    <td class="mono">${esc(e.ip || '—')}</td>
    <td class="mono">${esc(e.mac || '—')}</td>
    <td>${esc(e.name || e.vendor || '—')}</td>
    <td>${esc(e.details)}</td>
  </tr>`).join('');
}

function startBanner(label) {
  state.scanning = true;
  state.scanStartedAt = performance.now();
  clearInterval(state.elapsedTimer);
  state.elapsedTimer = setInterval(() => { el('mElapsed').textContent = `${((performance.now() - state.scanStartedAt) / 1000).toFixed(1)}s`; }, 100);
  el('opsIdleView').classList.add('hidden');
  el('opsScanView').classList.remove('hidden');
  el('scanPhaseTag').textContent = 'PHASE 1/2';
  el('scanPhaseLabel').textContent = label;
  el('mProbed').textContent = '0/0'; el('mPct').textContent = '0%'; el('mAlive').textContent = '0'; el('mEnriched').textContent = '0'; el('mElapsed').textContent = '0.0s'; el('mCurrent').textContent = '—';
  el('scanTrackFill').style.width = '0%';
}

function stopBanner(msg, kind = 'ok') {
  state.scanning = false;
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
  if (!state.monStatus.baselineSet) state.hosts.clear();
  state.lastSummary = null;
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
function openDiagWindow(targetIP = '', autoStart = false, tcpPort = '') {
  el('diagWindow').classList.remove('hidden');
  if (targetIP) el('diagTarget').value = targetIP;
  if (tcpPort !== '') el('diagPort').value = tcpPort;
  if (!el('diagTarget').value.trim()) {
    const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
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
  window.addEventListener('mouseup', () => { dragging = false; });
}

function bindEvents() {
  document.querySelectorAll('.tab-strip .tab').forEach((b) => b.addEventListener('click', () => switchTab(b.dataset.tab)));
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
    }
  });

  el('netProfileSelect').addEventListener('change', () => handleSwitchProfile(el('netProfileSelect').value));
  el('adapterSelect').addEventListener('change', () => {
    const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
    if (a) { el('targetsInput').value = a.cidr; el('optTargets').value = a.cidr; }
  });
  el('targetsInput').addEventListener('input', () => { el('optTargets').value = el('targetsInput').value; });
  el('optTargets').addEventListener('input', () => { el('targetsInput').value = el('optTargets').value; });
  el('watchIntervalSelect').addEventListener('change', () => { el('monIntervalInput').value = el('watchIntervalSelect').value; });

  el('refreshAdaptersBtn').addEventListener('click', loadAdapters);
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
  el('fpClearAllBtn')?.addEventListener('click', async () => {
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
        timeoutMs: sc.timeoutMs, retries: sc.retries, concurrency: sc.concurrency, monitor: mc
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
    state.hosts.clear(); state.lastSummary = null; state.selectedIP = null;
    renderTable(); renderInspector(); await refreshEvents();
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

  el('baselineBtn').addEventListener('click', async () => { await getApp()?.ResetBaseline(); toast('Current online hosts locked as baseline'); });
  el('stateHelpBtn').addEventListener('click', () => el('stateLegend').classList.toggle('hidden'));
  el('themeToggleBtn').addEventListener('click', async () => {
    applyTheme(state.settings.theme === 'dark' ? 'light' : 'dark', state.settings.density);
    await getApp()?.SaveSettings(state.settings);
  });

  ['searchInput','groupByColorChk','filterPrivateChk','filterDupChk']
    .forEach((id) => { el(id).addEventListener('input', () => { updateFilterBadge(); renderTable(); }); el(id).addEventListener('change', () => { updateFilterBadge(); renderTable(); }); });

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
    if (k === 'state') state.filters.states = new Set(hosts.map((h) => h.monitorState || (h.online ? 'online' : 'offline')));
    if (k === 'type') state.filters.types = new Set(hosts.map((h) => h.deviceType || 'unknown'));
    if (k === 'vendor') state.filters.vendors = new Set(hosts.map((h) => h.vendor || 'Unknown'));
    if (k === 'name') state.filters.names = new Set(hosts.map((h) => displayName(h) || '(unnamed)'));
    renderFilterPanel(); renderTable();
  }));
  document.querySelectorAll('[data-fp-none]').forEach((b) => b.addEventListener('click', () => {
    const k = b.dataset.fpNone;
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

  el('closeInspectorBtn').addEventListener('click', () => { state.selectedIP = null; renderTable(); renderInspector(); });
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
  el('evAckBtn').addEventListener('click', async () => { await getApp()?.AcknowledgeEvents(); toast('Events marked read'); });
  el('evClearBtn').addEventListener('click', async () => { await getApp()?.ClearEvents(); await refreshEvents(); toast('Events cleared'); });
  el('evExportCsvBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportEventsCSV(); if (p) toast(`Saved: ${p}`); } catch (e) { toast(`${e}`, 3000); } });
  el('evExportJsonBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportEventsJSON(); if (p) toast(`Saved: ${p}`); } catch (e) { toast(`${e}`, 3000); } });

  // Export & menus
  el('exportBtn').addEventListener('click', (e) => { e.stopPropagation(); el('exportDropdown').classList.toggle('hidden'); });
  el('typePicker')?.addEventListener('click', (e) => e.stopPropagation());
  el('colorPicker')?.addEventListener('click', (e) => e.stopPropagation());
  document.addEventListener('click', () => {
    el('exportDropdown').classList.add('hidden');
    el('ctxMenu').classList.add('hidden');
    el('colorPicker').classList.add('hidden');
    el('typePicker').classList.add('hidden');
    el('filtersPanel').classList.add('hidden');
  });
  el('exportCsvBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportCSV(); if (p) toast(`Saved CSV: ${p}`); } catch (e) { toast(`${e}`, 3500); } });
  el('exportJsonBtn').addEventListener('click', async () => { try { const p = await getApp()?.ExportJSON(); if (p) toast(`Saved JSON: ${p}`); } catch (e) { toast(`${e}`, 3500); } });

  el('ctxMenu').querySelectorAll('[data-ctx]').forEach((btn) => btn.addEventListener('click', async () => {
    const h = state.ctxIP ? state.hosts.get(state.ctxIP) : null;
    if (!h) return;
    switch (btn.dataset.ctx) {
      case 'web': getApp()?.OpenURL(webUrlForHost(h)); break;
      case 'rdp': getApp()?.OpenRDP(h.ip); break;
      case 'smb': getApp()?.OpenSMB(h.ip); break;
      case 'ssh': getApp()?.OpenSSH(h.ip); break;
      case 'wol': if (h.mac) { await getApp()?.WakeOnLAN(h.mac, '255.255.255.255', 9); toast(`WoL sent to ${h.mac}`); } break;
      case 'diag': openDiagWindow(h.ip, true, (h.openPorts || []).includes(80) ? '80' : ''); break;
      case 'conflict': runConflictCheck(h.ip); break;
      case 'set-type': openTypePicker(h.ip, null); break;
      case 'copy-ip': copyText(h.ip, 'IP copied'); break;
      case 'copy-mac': h.mac && copyText(h.mac, 'MAC copied'); break;
      case 'copy-json': copyText(JSON.stringify(h, null, 2), 'JSON copied'); break;
    }
  }));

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

  // Tools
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
    const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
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
    rt.EventsOn('scan:host', (h) => { state.hosts.set(h.ip, h); scheduleRender(); });
    rt.EventsOn('scan:done', (summary) => {
      state.lastSummary = summary; state.hosts.clear();
      for (const h of summary.hosts || []) state.hosts.set(h.ip, h);
      stopBanner(summary.cancelled ? `Cancelled — ${summary.foundHosts} host(s)` : `Done (${summary.profile}) — ${summary.foundHosts} host(s) in ${(summary.durationMs / 1000).toFixed(2)}s`, summary.cancelled ? 'idle' : 'ok');
      renderTable(); renderInspector();
    });
    rt.EventsOn('monitor:status', renderMonitorBar);
    rt.EventsOn('netfp:active', (det) => { state.activeFP = det; updateStatusFP(det); });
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

document.addEventListener('DOMContentLoaded', () => { bindEvents(); init(); });

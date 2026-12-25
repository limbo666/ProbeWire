const getApp = () => window.go?.main?.App;
const getRuntime = () => window.runtime;
const el = (id) => document.getElementById(id);

const state = {
  adapters: [],
  settings: { theme: 'dark', density: 'compact', defaultProfile: 'standard' },
  hosts: new Map(),
  selectedIP: null,
  ctxIP: null,
  inspTab: 'overview',
  scanning: false,
  scanStartedAt: 0,
  elapsedTimer: null,
  renderQueued: false,
  lastSummary: null,
  sortKey: 'ip',
  sortAsc: true,
  lastPing: null
};

function scheduleRender() {
  if (state.renderQueued) return;
  state.renderQueued = true;
  requestAnimationFrame(() => {
    state.renderQueued = false;
    renderTable();
    if (state.selectedIP && state.hosts.has(state.selectedIP)) {
      renderInspector();
    }
  });
}

const webPorts = new Map([
  [80, 'http'], [81, 'http'], [443, 'https'], [3000, 'http'],
  [5000, 'http'], [5001, 'https'], [8000, 'http'], [8006, 'https'],
  [8080, 'http'], [8081, 'http'], [8123, 'http'], [8443, 'https'], [9443, 'https']
]);

function esc(s) {
  return String(s ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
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
  try {
    await navigator.clipboard.writeText(val);
    toast(`${label}: ${val}`);
  } catch {
    toast('Clipboard copy failed', 2000);
  }
}

function setStatus(text, kind = 'idle', pct = null) {
  el('statusText').textContent = text;
  el('statusDot').className = `status-dot ${kind}`;
  const wrap = el('progressBarWrap');
  if (pct === null) {
    wrap.classList.add('hidden');
  } else {
    wrap.classList.remove('hidden');
    el('progressFill').style.width = `${Math.max(0, Math.min(100, pct))}%`;
  }
}

function applyTheme(theme, density) {
  const th = theme === 'light' ? 'light' : 'dark';
  const dn = density === 'normal' ? 'normal' : 'compact';
  document.documentElement.setAttribute('data-theme', th);
  document.documentElement.setAttribute('data-density', dn);
  el('themeToggleBtn').textContent = th === 'dark' ? 'Light' : 'Dark';
  el('setTheme').value = th;
  el('setDensity').value = dn;
  state.settings.theme = th;
  state.settings.density = dn;
}

function switchTab(name) {
  document.querySelectorAll('.tab-strip .tab').forEach((b) => {
    b.classList.toggle('active', b.dataset.tab === name);
  });
  document.querySelectorAll('.view').forEach((v) => {
    v.classList.toggle('active', v.id === `view-${name}`);
  });
}

function switchInspTab(name) {
  state.inspTab = name;
  document.querySelectorAll('.insp-tab').forEach((b) => b.classList.toggle('active', b.dataset.insp === name));
  document.querySelectorAll('.insp-pane').forEach((p) => p.classList.toggle('active', p.id === `insp-${name}`));
}

function displayName(h) {
  if (h.alias) return h.alias;
  if (h.hostname) return h.hostname;
  if (h.upnpName) return h.upnpName;
  if (h.httpTitle) return h.httpTitle;
  if (h.netbiosName) return h.netbiosName;
  return '';
}

function webUrlForHost(h) {
  const ports = h.openPorts || [];
  const p = ports.find((x) => webPorts.has(x));
  if (!p) return `http://${h.ip}`;
  const proto = webPorts.get(p);
  return (p === 80 || p === 443) ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${p}`;
}

async function init() {
  const app = getApp();
  if (!app) {
    setStatus('Preview mode (no Wails backend)');
    return;
  }
  try {
    const ver = await app.GetVersion();
    el('versionLabel').textContent = ver;
    el('statusVer').textContent = `v${ver}`;

    if (app.GetAppInfo) {
      const info = await app.GetAppInfo();
      state.appInfo = info;
      el('aboutCreator').textContent = info.creator || 'Nikos Georgousis';
      el('aboutStudio').textContent = info.studio || 'Hand Water Pump';
      const commitTxt = info.commit && info.commit !== 'dev' ? ` (${info.commit})` : '';
      el('aboutVersion').textContent = `${info.version}${commitTxt}`;
      el('aboutVersionPill').textContent = `v${info.version}`;
      el('aboutGithubLink').textContent = info.githubUrl;
      el('aboutLicenseLink').textContent = info.license;
      el('aboutOui').textContent = `${Number(info.ouiCount || 0).toLocaleString()} IEEE prefixes`;
    }

    const settings = await app.GetSettings();
    state.settings = settings || state.settings;
    applyTheme(state.settings.theme, state.settings.density);
    el('setDefaultProfile').value = state.settings.defaultProfile || 'standard';
    el('profileSelect').value = state.settings.defaultProfile || 'standard';
    el('ouiCountText').textContent = Number(settings.ouiCount || 0).toLocaleString();
    el('statusOui').textContent = `OUI: ${Number(settings.ouiCount || 0).toLocaleString()}`;
    el('ouiUpdatedText').textContent = settings.ouiUpdatedAt || 'Embedded';
    if (settings.lastExclude) el('optExclude').value = settings.lastExclude;

    await applyProfile(state.settings.defaultProfile || 'standard');
    await loadAdapters();
  } catch (err) {
    toast(`Init error: ${err}`, 4000);
  }
}

async function loadAdapters() {
  const app = getApp();
  if (!app) return;
  try {
    state.adapters = (await app.ListAdapters()) || [];
    const sel = el('adapterSelect');
    sel.innerHTML = '';
    if (!state.adapters.length) {
      sel.innerHTML = '<option value="">No active adapters</option>';
      return;
    }
    for (const a of state.adapters) {
      const opt = document.createElement('option');
      opt.value = a.name;
      const tag = a.isWireless ? 'Wi-Fi' : a.type === 'ethernet' ? 'LAN' : a.type.toUpperCase();
      opt.textContent = `[${tag}] ${a.name} (${a.ip})`;
      sel.appendChild(opt);
    }
    const preferred = state.adapters.find((a) => a.type === 'ethernet' && a.gateway)
      || state.adapters.find((a) => a.isWireless && a.gateway)
      || state.adapters.find((a) => a.type === 'ethernet')
      || state.adapters.find((a) => a.isWireless)
      || state.adapters[0];
    sel.value = preferred.name;
    el('targetsInput').value = preferred.cidr;
    el('optTargets').value = preferred.cidr;
    el('toolSubnetCidr').value = preferred.cidr;
    if (preferred.gateway) el('toolPingIP').value = preferred.gateway;
  } catch (err) {
    toast(`Adapter error: ${err}`, 3500);
  }
}

async function applyProfile(profile) {
  if (profile === 'custom') return;
  const app = getApp();
  if (!app) return;
  const cfg = await app.GetProfileConfig(profile);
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
  el('optTimeout').value = cfg.timeoutMs || 400;
  el('optRetries').value = cfg.retries || 0;
  el('optConcurrency').value = cfg.concurrency || 128;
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

function filteredHosts() {
  const q = el('searchInput').value.trim().toLowerCase();
  const typeF = el('filterTypeSelect').value;
  const grpF = el('filterGroupSelect').value;
  const privOnly = el('filterPrivateChk').checked;
  const dupOnly = el('filterDupChk').checked;

  let arr = Array.from(state.hosts.values());
  if (typeF) arr = arr.filter((h) => h.deviceType === typeF);
  if (grpF) arr = arr.filter((h) => h.group === grpF);
  if (privOnly) arr = arr.filter((h) => h.randomizedMac);
  if (dupOnly) arr = arr.filter((h) => h.duplicateMac);

  if (q) {
    arr = arr.filter((h) => {
      const hay = [
        h.ip, h.mac, h.vendor, h.alias, h.hostname, h.netbiosName,
        h.mdnsHostname, h.upnpName, h.upnpModel, h.httpTitle, h.sshBanner,
        h.deviceType, h.group, h.notes, (h.openPorts || []).join(' ')
      ].join(' ').toLowerCase();
      return hay.includes(q);
    });
  }

  const dir = state.sortAsc ? 1 : -1;
  arr.sort((a, b) => {
    switch (state.sortKey) {
      case 'ip': return (ipNum(a.ip) - ipNum(b.ip)) * dir;
      case 'rttMs': return ((a.rttMs || 0) - (b.rttMs || 0)) * dir;
      case 'ports': return ((a.openPorts?.length || 0) - (b.openPorts?.length || 0)) * dir;
      case 'name': return displayName(a).localeCompare(displayName(b)) * dir;
      default: return String(a[state.sortKey] || '').localeCompare(String(b[state.sortKey] || '')) * dir;
    }
  });
  return arr;
}

function rttCls(ms) {
  if (!ms || ms <= 0) return 'tag-muted';
  if (ms < 15) return 'rtt-ok';
  if (ms < 60) return 'rtt-warn';
  return 'rtt-high';
}

function updateSummary() {
  const arr = Array.from(state.hosts.values());
  el('tabHostCount').textContent = String(arr.length);
  const ports = arr.reduce((s, h) => s + (h.openPorts?.length || 0), 0);
  const priv = arr.filter((h) => h.randomizedMac).length;
  const dup = arr.filter((h) => h.duplicateMac).length;
  const dur = state.lastSummary
    ? (state.lastSummary.durationMs >= 1000
      ? `${(state.lastSummary.durationMs / 1000).toFixed(2)}s`
      : `${state.lastSummary.durationMs}ms`)
    : '—';
  const dupTxt = dup > 0 ? ` · ${dup} dup` : '';
  el('summaryInline').textContent = `${arr.length} online · ${priv} priv${dupTxt} · ${ports} ports · ${dur}`;
  el('exportBtn').disabled = arr.length === 0 || state.scanning;
}

function renderTable() {
  const rows = filteredHosts();
  const tbody = el('hostTableBody');
  const empty = el('emptyState');

  document.querySelectorAll('.data-grid thead th.sortable').forEach((th) => {
    th.classList.remove('sort-asc', 'sort-desc');
    if (th.dataset.sort === state.sortKey) {
      th.classList.add(state.sortAsc ? 'sort-asc' : 'sort-desc');
    }
  });

  if (state.hosts.size === 0) {
    tbody.innerHTML = '';
    empty.classList.remove('hidden');
    empty.innerHTML = state.scanning
      ? 'Probing network targets — alive hosts will appear here as they respond…'
      : 'No hosts loaded. Select an adapter or target range and click <strong>Scan</strong>.';
    updateSummary();
    return;
  }
  empty.classList.add('hidden');

  tbody.innerHTML = rows.map((h) => {
    const sel = state.selectedIP === h.ip ? 'selected' : '';
    const probCls = h.probing ? 'row-probing' : '';
    const ipTags = [];
    if (h.isSelf) ipTags.push('<span class="tag">SELF</span>');
    if (h.isGateway) ipTags.push('<span class="tag tag-ok">GW</span>');

    const macTags = [];
    if (h.randomizedMac) macTags.push('<span class="tag tag-muted" title="Locally administered / randomized MAC">PRIV</span>');
    if (h.duplicateMac) macTags.push('<span class="tag tag-warn" title="Same MAC observed on multiple IPs">DUP</span>');

    const grpTag = h.group ? `<span class="tag">${esc(h.group.toUpperCase())}</span>` : '';
    const rawName = displayName(h);
    const nameCell = rawName
      ? `${esc(rawName)}${grpTag}`
      : (h.probing ? '<span class="probing-tag">probing…</span>' : '—');
    const ports = (h.openPorts || []).join(', ') || (h.probing ? '…' : '—');
    const rtt = h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—';

    return `
      <tr data-ip="${esc(h.ip)}" class="${sel} ${probCls}">
        <td class="mono">${esc(h.ip)}${ipTags.join('')}</td>
        <td title="${esc(rawName)}">${nameCell}</td>
        <td class="mono">${esc(h.mac || '—')}${macTags.join('')}</td>
        <td title="${esc(h.vendor)}">${esc(h.vendor || '—')}</td>
        <td>${esc(h.deviceType || 'unknown')}</td>
        <td class="col-num ${rttCls(h.rttMs)}">${rtt}</td>
        <td class="mono" title="${esc(ports)}">${esc(ports)}</td>
        <td class="mono tag-muted">${esc((h.discoveryModes || []).join('+'))}</td>
      </tr>
    `;
  }).join('');

  tbody.querySelectorAll('tr').forEach((tr) => {
    const ip = tr.dataset.ip;
    tr.addEventListener('click', () => {
      state.selectedIP = ip;
      state.lastPing = null;
      renderTable();
      renderInspector();
    });
    tr.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      state.selectedIP = ip;
      state.ctxIP = ip;
      renderTable();
      renderInspector();
      const menu = el('ctxMenu');
      menu.style.left = `${Math.min(e.clientX, window.innerWidth - 195)}px`;
      menu.style.top = `${Math.min(e.clientY, window.innerHeight - 230)}px`;
      menu.classList.remove('hidden');
    });
  });

  updateSummary();
}

function kvRow(label, val, mono = false) {
  return `<tr><th>${esc(label)}</th><td class="${mono ? 'mono' : ''}">${val}</td></tr>`;
}

function renderInspector() {
  const pane = el('inspector');
  const h = state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  if (!h) {
    pane.classList.add('hidden');
    return;
  }
  pane.classList.remove('hidden');
  el('inspIP').textContent = h.ip;
  el('inspSub').textContent = displayName(h) || h.vendor || 'Discovered host';

  // Overview tab
  const conf = h.typeConfidence ? `${h.deviceType} (${h.typeConfidence}%)` : h.deviceType;
  const pingBox = state.lastPing && state.lastPing.ip === h.ip
    ? `<div class="inline-ping-box mono">${esc(state.lastPing.text)}</div>`
    : '';
  el('insp-overview').innerHTML = `
    <table class="kv-table">
      ${kvRow('Alias', esc(h.alias || '—'))}
      ${kvRow('Group', esc(h.group || '—'))}
      ${kvRow('Vendor', esc(h.vendor || 'Unknown'))}
      ${kvRow('MAC', esc(h.mac || '—') + (h.randomizedMac ? ' <span class="tag tag-muted">PRIV</span>' : '') + (h.duplicateMac ? ' <span class="tag tag-warn">DUP</span>' : ''), true)}
      ${kvRow('Device Type', `${esc(conf)}${h.typeReason ? `<br><span class="tag-muted">${esc(h.typeReason)}</span>` : ''}`)}
      ${kvRow('OS Hint / TTL', esc(h.osHint ? `${h.osHint} (TTL ${h.ttl})` : (h.ttl ? `TTL ${h.ttl}` : '—')))}
      ${kvRow('Latency', h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—', true)}
      ${kvRow('Discovery', esc((h.discoveryModes || []).join(', ')), true)}
      ${kvRow('Seen', esc(h.lastSeen ? new Date(h.lastSeen).toLocaleTimeString() : '—'), true)}
    </table>
    ${pingBox}
  `;

  // Services tab
  const svcRows = [
    kvRow('DNS PTR', esc(h.hostname || '—'), true),
    kvRow('NetBIOS', esc(h.netbiosName ? `${h.netbiosName}${h.workgroup ? ` (${h.workgroup})` : ''}` : '—'), true),
    kvRow('mDNS Host', esc(h.mdnsHostname || '—'), true),
    kvRow('mDNS Svcs', esc((h.mdnsServices || []).join(', ') || '—'), true),
    kvRow('UPnP Name', esc(h.upnpName || '—')),
    kvRow('UPnP Mfg/Model', esc([h.upnpManufacturer, h.upnpModel].filter(Boolean).join(' / ') || '—')),
    kvRow('UPnP Server', esc(h.upnpServer || '—'), true),
    kvRow('HTTP Title', esc(h.httpTitle || '—')),
    kvRow('HTTP Server', esc(h.httpServer || '—'), true),
    kvRow('TLS Subject', esc(h.tlsSubject || '—'), true),
    kvRow('TLS Issuer', esc(h.tlsIssuer || '—'), true),
    kvRow('SSH Banner', esc(h.sshBanner || '—'), true),
    kvRow('RTSP Server', esc(h.rtspServer || '—'), true)
  ];
  el('insp-services').innerHTML = `<table class="kv-table">${svcRows.join('')}</table>`;

  // Ports tab
  const svcs = h.services || [];
  if (!svcs.length) {
    el('insp-ports').innerHTML = '<div class="tag-muted" style="padding:8px 0">No open TCP ports detected.</div>';
  } else {
    el('insp-ports').innerHTML = `
      <table class="port-mini-table">
        <thead><tr><th>Port</th><th>Service</th><th>Banner</th></tr></thead>
        <tbody>
          ${svcs.map((s) => {
            const proto = webPorts.get(s.port);
            const url = proto ? ((s.port === 80 || s.port === 443) ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${s.port}`) : '';
            const portCell = proto
              ? `<button class="port-link mono" data-url="${esc(url)}">${s.port}</button>`
              : `<span class="mono">${s.port}</span>`;
            return `<tr><td>${portCell}</td><td>${esc(s.name)}</td><td class="mono tag-muted">${esc(s.banner || '')}</td></tr>`;
          }).join('')}
        </tbody>
      </table>
    `;
    el('insp-ports').querySelectorAll('.port-link').forEach((btn) => {
      btn.addEventListener('click', () => getApp()?.OpenURL(btn.dataset.url));
    });
  }

  // Notes tab (persisted locally by MAC)
  el('insp-notes').innerHTML = `
    <div class="form-row">
      <label for="noteAlias">Custom Alias</label>
      <input id="noteAlias" type="text" value="${esc(h.alias || '')}" placeholder="e.g. Living Room Camera" />
    </div>
    <div class="form-row">
      <label for="noteGroup">Group</label>
      <select id="noteGroup">
        <option value="" ${!h.group ? 'selected' : ''}>None</option>
        <option value="trusted" ${h.group === 'trusted' ? 'selected' : ''}>Trusted</option>
        <option value="guest" ${h.group === 'guest' ? 'selected' : ''}>Guest</option>
        <option value="iot" ${h.group === 'iot' ? 'selected' : ''}>IoT</option>
        <option value="watchlist" ${h.group === 'watchlist' ? 'selected' : ''}>Watchlist</option>
      </select>
    </div>
    <div class="form-row">
      <label for="noteType">Device Type Override</label>
      <select id="noteType">
        <option value="">Auto-detect</option>
        ${['router','ap','switch','pc','server','mobile','camera','iot','printer','nas','media','vm','unknown']
          .map((t) => `<option value="${t}" ${h.typeOverride === t ? 'selected' : ''}>${t}</option>`).join('')}
      </select>
    </div>
    <div class="form-row">
      <label for="noteText">Notes</label>
      <textarea id="noteText" rows="5" placeholder="Location, owner, notes…">${esc(h.notes || '')}</textarea>
    </div>
    <div class="form-actions">
      <button id="saveNoteBtn" class="btn btn-primary">Save</button>
    </div>
  `;
  el('saveNoteBtn').addEventListener('click', async () => {
    const alias = el('noteAlias').value.trim();
    const group = el('noteGroup').value;
    const typeOverride = el('noteType').value;
    const notes = el('noteText').value.trim();
    try {
      await getApp()?.SaveAnnotation(h.mac, h.ip, alias, notes, group, typeOverride);
      h.alias = alias;
      h.group = group;
      h.typeOverride = typeOverride;
      h.notes = notes;
      if (typeOverride) {
        h.deviceType = typeOverride;
        h.typeConfidence = 100;
        h.typeReason = 'Manual override';
      }
      renderTable();
      renderInspector();
      toast('Device notes saved');
    } catch (err) {
      toast(`Save failed: ${err}`, 3500);
    }
  });

  el('actWoL').disabled = !h.mac;
}

async function startScan() {
  const app = getApp();
  if (!app || state.scanning) return;
  const cfg = readScanConfig();
  if (!cfg.targets) {
    toast('Enter a target CIDR or range first', 2500);
    return;
  }
  switchTab('devices');
  state.hosts.clear();
  state.selectedIP = null;
  state.lastSummary = null;
  state.scanning = true;
  state.scanStartedAt = performance.now();
  clearInterval(state.elapsedTimer);
  state.elapsedTimer = setInterval(() => {
    const secs = (performance.now() - state.scanStartedAt) / 1000;
    el('mElapsed').textContent = `${secs.toFixed(1)}s`;
  }, 100);

  el('scanBtn').classList.add('hidden');
  el('stopBtn').classList.remove('hidden');
  el('exportBtn').disabled = true;
  el('scanBanner').classList.remove('hidden');
  el('scanPhaseTag').textContent = 'PHASE 1/2';
  el('scanPhaseLabel').textContent = `Sweeping ${cfg.targets}…`;
  el('mProbed').textContent = '0/0';
  el('mPct').textContent = '0%';
  el('mAlive').textContent = '0';
  el('mEnriched').textContent = '0';
  el('mElapsed').textContent = '0.0s';
  el('mCurrent').textContent = '—';
  el('scanTrackFill').style.width = '0%';
  renderTable();
  renderInspector();
  setStatus(`Starting ${cfg.profile} scan on ${cfg.targets}…`, 'busy', 0);

  try {
    await app.StartScan(cfg);
  } catch (err) {
    finishScan(`Error: ${err}`, 'err');
    toast(`Scan failed: ${err}`, 4000);
  }
}

function finishScan(msg, kind = 'ok') {
  state.scanning = false;
  clearInterval(state.elapsedTimer);
  state.elapsedTimer = null;
  el('scanBanner').classList.add('hidden');
  el('scanBtn').classList.remove('hidden');
  el('stopBtn').classList.add('hidden');
  setStatus(msg, kind, null);
  updateSummary();
}

async function quickPingHost(ip) {
  const app = getApp();
  if (!app || !ip) return;
  switchInspTab('overview');
  state.lastPing = { ip, text: `Pinging ${ip} (4 probes)…` };
  renderInspector();
  try {
    const res = await app.PingHost(ip, 4, 800);
    const lines = (res.samples || []).map((s) =>
      s.ok ? `#${s.seq}: ${s.rttMs.toFixed(1)} ms (TTL ${s.ttl})` : `#${s.seq}: timeout`
    );
    lines.push(`Loss: ${res.lossPct.toFixed(0)}% | Min/Avg/Max: ${res.minMs}/${res.avgMs}/${res.maxMs} ms`);
    state.lastPing = { ip, text: lines.join('\n') };
    renderInspector();
  } catch (err) {
    state.lastPing = { ip, text: `Ping error: ${err}` };
    renderInspector();
  }
}

async function sendWoL(mac) {
  if (!mac) return toast('No MAC address available', 2500);
  try {
    await getApp()?.WakeOnLAN(mac, '255.255.255.255', 9);
    toast(`WoL magic packet sent to ${mac}`);
  } catch (err) {
    toast(`WoL failed: ${err}`, 3500);
  }
}

function bindEvents() {
  // Navigation tabs
  document.querySelectorAll('.tab-strip .tab').forEach((btn) => {
    btn.addEventListener('click', () => switchTab(btn.dataset.tab));
  });
  document.querySelectorAll('.insp-tab').forEach((btn) => {
    btn.addEventListener('click', () => switchInspTab(btn.dataset.insp));
  });

  // Adapter sync
  el('adapterSelect').addEventListener('change', () => {
    const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
    if (a) {
      el('targetsInput').value = a.cidr;
      el('optTargets').value = a.cidr;
    }
  });
  el('targetsInput').addEventListener('input', () => { el('optTargets').value = el('targetsInput').value; });
  el('optTargets').addEventListener('input', () => { el('targetsInput').value = el('optTargets').value; });

  el('refreshAdaptersBtn').addEventListener('click', loadAdapters);
  el('profileSelect').addEventListener('change', () => applyProfile(el('profileSelect').value));
  el('scanBtn').addEventListener('click', startScan);
  el('applyOptionsAndScanBtn').addEventListener('click', startScan);
  el('stopBtn').addEventListener('click', () => {
    getApp()?.StopScan();
    setStatus('Cancelling scan…', 'busy');
  });

  // Mark profile custom if user manually flips option controls
  ['optIcmp','optArp','optAliveOnlyArp','optMdns','optSsdp','optDns','optNetbios','optTcp','optBanners','optPortPreset','optCustomPorts','optTimeout','optRetries','optConcurrency']
    .forEach((id) => el(id).addEventListener('change', () => { el('profileSelect').value = 'custom'; }));

  // Theme toggle
  el('themeToggleBtn').addEventListener('click', async () => {
    const next = state.settings.theme === 'dark' ? 'light' : 'dark';
    applyTheme(next, state.settings.density);
    await getApp()?.SaveSettings(state.settings);
  });

  // Filters & sorting
  ['searchInput','filterTypeSelect','filterGroupSelect','filterPrivateChk','filterDupChk']
    .forEach((id) => {
      el(id).addEventListener('input', renderTable);
      el(id).addEventListener('change', renderTable);
    });

  document.querySelectorAll('.data-grid thead th.sortable').forEach((th) => {
    th.addEventListener('click', () => {
      const k = th.dataset.sort;
      if (state.sortKey === k) state.sortAsc = !state.sortAsc;
      else { state.sortKey = k; state.sortAsc = true; }
      renderTable();
    });
  });

  // Close inspector
  el('closeInspectorBtn').addEventListener('click', () => {
    state.selectedIP = null;
    renderTable();
    renderInspector();
  });

  // Inspector actions
  const currentHost = () => state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  el('actWeb').addEventListener('click', () => { const h = currentHost(); if (h) getApp()?.OpenURL(webUrlForHost(h)); });
  el('actRDP').addEventListener('click', () => { const h = currentHost(); if (h) getApp()?.OpenRDP(h.ip); });
  el('actSMB').addEventListener('click', () => { const h = currentHost(); if (h) getApp()?.OpenSMB(h.ip); });
  el('actSSH').addEventListener('click', () => { const h = currentHost(); if (h) getApp()?.OpenSSH(h.ip); });
  el('actWoL').addEventListener('click', () => { const h = currentHost(); if (h) sendWoL(h.mac); });
  el('actPing').addEventListener('click', () => { const h = currentHost(); if (h) quickPingHost(h.ip); });

  // Export menu
  el('exportBtn').addEventListener('click', (e) => {
    e.stopPropagation();
    el('exportDropdown').classList.toggle('hidden');
  });
  document.addEventListener('click', () => {
    el('exportDropdown').classList.add('hidden');
    el('ctxMenu').classList.add('hidden');
  });
  el('exportCsvBtn').addEventListener('click', async () => {
    try { const p = await getApp()?.ExportCSV(); if (p) toast(`Saved CSV: ${p}`); }
    catch (err) { toast(`Export failed: ${err}`, 3500); }
  });
  el('exportJsonBtn').addEventListener('click', async () => {
    try { const p = await getApp()?.ExportJSON(); if (p) toast(`Saved JSON: ${p}`); }
    catch (err) { toast(`Export failed: ${err}`, 3500); }
  });

  // Context menu actions
  el('ctxMenu').querySelectorAll('button').forEach((btn) => {
    btn.addEventListener('click', () => {
      const h = state.ctxIP ? state.hosts.get(state.ctxIP) : null;
      if (!h) return;
      switch (btn.dataset.ctx) {
        case 'web': getApp()?.OpenURL(webUrlForHost(h)); break;
        case 'rdp': getApp()?.OpenRDP(h.ip); break;
        case 'smb': getApp()?.OpenSMB(h.ip); break;
        case 'ssh': getApp()?.OpenSSH(h.ip); break;
        case 'wol': sendWoL(h.mac); break;
        case 'ping': quickPingHost(h.ip); break;
        case 'copy-ip': copyText(h.ip, 'IP copied'); break;
        case 'copy-mac': h.mac && copyText(h.mac, 'MAC copied'); break;
        case 'copy-json': copyText(JSON.stringify(h, null, 2), 'JSON copied'); break;
      }
    });
  });

  // Tools
  el('toolPingBtn').addEventListener('click', async () => {
    const ip = el('toolPingIP').value.trim();
    const count = Number(el('toolPingCount').value) || 4;
    const timeout = Number(el('toolPingTimeout').value) || 800;
    el('toolPingOut').textContent = `Pinging ${ip}…`;
    try {
      const res = await getApp()?.PingHost(ip, count, timeout);
      const lines = (res.samples || []).map((s) =>
        s.ok ? `Reply #${s.seq} from ${res.ip}: time=${s.rttMs.toFixed(1)}ms TTL=${s.ttl}` : `Request #${s.seq} timed out.`
      );
      lines.push(`\nSent=${res.sent}, Received=${res.received}, Loss=${res.lossPct.toFixed(0)}%, Min/Avg/Max=${res.minMs}/${res.avgMs}/${res.maxMs} ms`);
      el('toolPingOut').textContent = lines.join('\n');
    } catch (err) {
      el('toolPingOut').textContent = `Error: ${err}`;
    }
  });

  el('toolWolBtn').addEventListener('click', async () => {
    const mac = el('toolWolMac').value.trim();
    const bcast = el('toolWolBcast').value.trim();
    const port = Number(el('toolWolPort').value) || 9;
    try {
      await getApp()?.WakeOnLAN(mac, bcast, port);
      el('toolWolOut').textContent = `Sent magic packet to ${mac} via ${bcast}:${port}`;
    } catch (err) {
      el('toolWolOut').textContent = `Error: ${err}`;
    }
  });

  el('toolOuiBtn').addEventListener('click', async () => {
    const mac = el('toolOuiMac').value.trim();
    const res = await getApp()?.LookupMAC(mac);
    el('toolOuiOut').textContent = res
      ? `MAC:        ${res.mac}\nVendor:     ${res.vendor}\nRandomized: ${res.randomized}`
      : 'No result';
  });

  el('toolSubnetBtn').addEventListener('click', async () => {
    const cidr = el('toolSubnetCidr').value.trim();
    try {
      const s = await getApp()?.CalcSubnet(cidr);
      el('toolSubnetOut').textContent =
        `CIDR:       ${s.cidr}\nNetwork:    ${s.network}\nBroadcast:  ${s.broadcast}\nMask:       ${s.mask} (wildcard ${s.wildcard})\nUsable:     ${s.firstUsable} – ${s.lastUsable}\nHost count: ${s.usableHosts} (total ${s.totalIps})\nRFC1918:    ${s.isPrivate}`;
    } catch (err) {
      el('toolSubnetOut').textContent = `Error: ${err}`;
    }
  });

  // About screen external links
  const openGithub = () => getApp()?.OpenURL(state.appInfo?.githubUrl || 'https://github.com/limbo666/ProbeWire');
  const openLicense = () => getApp()?.OpenURL('https://www.apache.org/licenses/LICENSE-2.0');
  el('aboutGithubLink')?.addEventListener('click', openGithub);
  el('aboutOpenGithubBtn')?.addEventListener('click', openGithub);
  el('aboutLicenseLink')?.addEventListener('click', openLicense);
  el('aboutOpenLicenseBtn')?.addEventListener('click', openLicense);

  // Settings
  el('saveSettingsBtn').addEventListener('click', async () => {
    const theme = el('setTheme').value;
    const density = el('setDensity').value;
    const defaultProfile = el('setDefaultProfile').value;
    applyTheme(theme, density);
    state.settings.defaultProfile = defaultProfile;
    try {
      await getApp()?.SaveSettings(state.settings);
      toast('Settings saved');
    } catch (err) {
      toast(`Error: ${err}`, 3500);
    }
  });

  el('updateOuiBtn').addEventListener('click', async () => {
    const btn = el('updateOuiBtn');
    btn.disabled = true;
    btn.textContent = 'Updating…';
    try {
      await getApp()?.UpdateOUIDB();
      const s = await getApp()?.GetSettings();
      el('ouiCountText').textContent = Number(s.ouiCount || 0).toLocaleString();
      el('statusOui').textContent = `OUI: ${Number(s.ouiCount || 0).toLocaleString()}`;
      el('ouiUpdatedText').textContent = s.ouiUpdatedAt || 'Just now';
      toast('OUI database updated');
    } catch (err) {
      toast(`OUI update failed: ${err}`, 4000);
    } finally {
      btn.disabled = false;
      btn.textContent = 'Update OUI Database Online';
    }
  });

  // Wails events
  const rt = getRuntime();
  if (rt?.EventsOn) {
    rt.EventsOn('scan:progress', (p) => {
      const isPhase2 = (p.phase || '').includes('2/2');
      el('scanPhaseTag').textContent = isPhase2 ? 'PHASE 2/2' : 'PHASE 1/2';
      el('scanPhaseLabel').textContent = isPhase2
        ? 'Fingerprinting discovered hosts…'
        : 'Sweeping subnet targets…';
      el('mProbed').textContent = `${p.scanned}/${p.total}`;
      el('mPct').textContent = `${p.percent || 0}%`;
      el('mAlive').textContent = `${p.found}`;
      el('mEnriched').textContent = `${p.enriched || 0}/${p.found || 0}`;
      el('mCurrent').textContent = p.currentIp || '—';
      el('scanTrackFill').style.width = `${p.percent || 0}%`;
      setStatus(`${p.phase} — ${p.scanned}/${p.total} (${p.percent}%) · Alive: ${p.found}`, 'busy', p.percent || 0);
    });
    rt.EventsOn('scan:host', (h) => {
      state.hosts.set(h.ip, h);
      scheduleRender();
    });
    rt.EventsOn('scan:done', (summary) => {
      state.lastSummary = summary;
      state.hosts.clear();
      for (const h of summary.hosts || []) state.hosts.set(h.ip, h);
      finishScan(
        summary.cancelled
          ? `Cancelled — ${summary.foundHosts} host(s)`
          : `Done (${summary.profile}) — ${summary.foundHosts} host(s) in ${(summary.durationMs / 1000).toFixed(2)}s` +
            (summary.duplicateMacs ? ` · ${summary.duplicateMacs} dup-MAC` : ''),
        summary.cancelled ? 'idle' : 'ok'
      );
      renderTable();
      renderInspector();
    });
    rt.EventsOn('scan:error', (msg) => {
      finishScan(`Error: ${msg}`, 'err');
      toast(`Scan error: ${msg}`, 4500);
    });
  }
}

document.addEventListener('DOMContentLoaded', () => {
  bindEvents();
  init();
});

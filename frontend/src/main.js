// Access Wails Go bindings and runtime events directly (available inside probewire.exe).
const getApp = () => window.go?.main?.App;
const getRuntime = () => window.runtime;

const state = {
  adapters: [],
  hosts: new Map(), // ip -> Host
  selectedIP: null,
  scanning: false,
  lastSummary: null,
  filter: 'all',
  search: '',
  sortKey: 'ip',
  sortAsc: true
};

const el = (id) => document.getElementById(id);

const webPorts = new Map([
  [80, 'http'],
  [443, 'https'],
  [8080, 'http'],
  [8443, 'https']
]);

const portNames = {
  22: 'SSH',
  53: 'DNS',
  80: 'HTTP',
  135: 'RPC',
  139: 'NetBIOS',
  443: 'HTTPS',
  445: 'SMB',
  554: 'RTSP',
  1883: 'MQTT',
  3389: 'RDP',
  8080: 'HTTP-Alt',
  8443: 'HTTPS-Alt',
  9100: 'JetDirect'
};

function ipToNum(ip) {
  const parts = (ip || '').split('.').map(Number);
  if (parts.length !== 4 || parts.some(Number.isNaN)) return 0;
  return (((parts[0] << 24) >>> 0) + ((parts[1] << 16) >>> 0) + ((parts[2] << 8) >>> 0) + parts[3]) >>> 0;
}

function escapeHtml(str) {
  return String(str ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function showToast(msg, duration = 2600) {
  const t = el('toast');
  t.textContent = msg;
  t.classList.remove('hidden');
  clearTimeout(showToast._timer);
  showToast._timer = setTimeout(() => t.classList.add('hidden'), duration);
}

async function copyText(text, label = 'Copied') {
  try {
    await navigator.clipboard.writeText(text);
    showToast(`${label}: ${text}`);
  } catch {
    showToast('Copy failed', 2000);
  }
}

function setStatus(text, scanning = false) {
  el('statusText').textContent = text;
  const dot = el('statusDot');
  dot.className = 'dot ' + (scanning ? 'dot-scanning' : 'dot-idle');
}

async function loadAdapters() {
  const app = getApp();
  if (!app) {
    setStatus('Running outside Wails host (preview mode)');
    return;
  }
  try {
    const ver = await app.GetVersion();
    el('versionBadge').textContent = `v${ver}`;
    const list = await app.ListAdapters();
    state.adapters = list || [];

    const sel = el('adapterSelect');
    sel.innerHTML = '';
    if (!state.adapters.length) {
      const opt = document.createElement('option');
      opt.textContent = 'No active IPv4 adapters';
      opt.value = '';
      sel.appendChild(opt);
      return;
    }

    for (const a of state.adapters) {
      const opt = document.createElement('option');
      opt.value = a.name;
      const icon = a.isWireless ? 'Wi-Fi' : a.type === 'ethernet' ? 'LAN' : a.type.toUpperCase();
      opt.textContent = `[${icon}] ${a.name} — ${a.ip}`;
      sel.appendChild(opt);
    }

    // Prefer a physical Ethernet or Wi-Fi adapter with a gateway over virtual adapters.
    const preferred = state.adapters.find((a) => a.type === 'ethernet' && a.gateway)
      || state.adapters.find((a) => a.isWireless && a.gateway)
      || state.adapters.find((a) => a.type === 'ethernet')
      || state.adapters.find((a) => a.isWireless)
      || state.adapters[0];
    sel.value = preferred.name;
    el('cidrInput').value = preferred.cidr;
    el('kpiGateway').textContent = preferred.gateway || '—';
  } catch (err) {
    showToast(`Adapter error: ${err}`, 4000);
  }
}

function onAdapterChange() {
  const name = el('adapterSelect').value;
  const a = state.adapters.find((x) => x.name === name);
  if (a) {
    el('cidrInput').value = a.cidr;
    el('kpiGateway').textContent = a.gateway || '—';
  }
}

function updateKPIs() {
  const arr = Array.from(state.hosts.values());
  el('kpiHosts').textContent = String(arr.length);
  const privCount = arr.filter((h) => h.randomizedMac).length;
  el('kpiPrivate').textContent = String(privCount);
  const portTotal = arr.reduce((sum, h) => sum + (h.openPorts ? h.openPorts.length : 0), 0);
  el('kpiPorts').textContent = String(portTotal);

  const gwHost = arr.find((h) => h.isGateway);
  if (gwHost) {
    const rtt = gwHost.rttMs > 0 ? ` (${gwHost.rttMs.toFixed(1)}ms)` : '';
    el('kpiGateway').textContent = `${gwHost.ip}${rtt}`;
  } else {
    const a = state.adapters.find((x) => x.name === el('adapterSelect').value);
    el('kpiGateway').textContent = a?.gateway || '—';
  }

  if (state.lastSummary) {
    const s = state.lastSummary.durationMs;
    el('kpiDuration').textContent = s >= 1000 ? `${(s / 1000).toFixed(2)}s` : `${s}ms`;
  }
  el('exportBtn').disabled = arr.length === 0 || state.scanning;
}

function getFilteredHosts() {
  const q = state.search.trim().toLowerCase();
  let arr = Array.from(state.hosts.values());

  if (state.filter === 'private') {
    arr = arr.filter((h) => h.randomizedMac);
  } else if (state.filter !== 'all') {
    arr = arr.filter((h) => h.deviceType === state.filter);
  }

  if (q) {
    arr = arr.filter((h) => {
      const ports = (h.openPorts || []).join(' ');
      return (
        h.ip.toLowerCase().includes(q) ||
        (h.hostname || '').toLowerCase().includes(q) ||
        (h.mac || '').toLowerCase().includes(q) ||
        (h.vendor || '').toLowerCase().includes(q) ||
        (h.deviceType || '').toLowerCase().includes(q) ||
        ports.includes(q)
      );
    });
  }

  const dir = state.sortAsc ? 1 : -1;
  arr.sort((a, b) => {
    switch (state.sortKey) {
      case 'ip': return (ipToNum(a.ip) - ipToNum(b.ip)) * dir;
      case 'rttMs': return ((a.rttMs || 0) - (b.rttMs || 0)) * dir;
      case 'ports': return ((a.openPorts?.length || 0) - (b.openPorts?.length || 0)) * dir;
      case 'online': return ((a.online === b.online ? 0 : a.online ? -1 : 1)) * dir;
      default:
        return String(a[state.sortKey] || '').localeCompare(String(b[state.sortKey] || '')) * dir;
    }
  });
  return arr;
}

function rttClass(ms) {
  if (!ms || ms <= 0) return '';
  if (ms < 15) return 'rtt-fast';
  if (ms < 60) return 'rtt-mid';
  return 'rtt-slow';
}

function renderTable() {
  const rows = getFilteredHosts();
  const tbody = el('hostTableBody');
  const empty = el('emptyState');

  if (state.hosts.size === 0) {
    tbody.innerHTML = '';
    empty.classList.remove('hidden');
    return;
  }
  empty.classList.add('hidden');

  tbody.innerHTML = rows.map((h) => {
    const selected = state.selectedIP === h.ip ? 'selected' : '';
    const badges = [];
    if (h.isSelf) badges.push('<span class="pill pill-self">SELF</span>');
    if (h.isGateway) badges.push('<span class="pill pill-gw">GW</span>');

    const macPriv = h.randomizedMac ? '<span class="pill pill-priv" title="Locally administered / randomized MAC">PRIV</span>' : '';
    const portsHtml = (h.openPorts || []).map((p) => {
      const isWeb = webPorts.has(p);
      return `<span class="port-pill ${isWeb ? 'web' : ''}" title="${portNames[p] || 'TCP'}">${p}</span>`;
    }).join('') || '<span style="color:var(--text-2)">—</span>';

    const rttText = h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—';
    const typeClass = `type-${escapeHtml(h.deviceType || 'unknown')}`;

    return `
      <tr data-ip="${escapeHtml(h.ip)}" class="${selected}">
        <td class="col-status"><span class="dot dot-online" title="Online"></span></td>
        <td class="mono">${escapeHtml(h.ip)}${badges.join('')}</td>
        <td>${escapeHtml(h.hostname || '—')}</td>
        <td class="mono">${escapeHtml(h.mac || '—')}${macPriv}</td>
        <td>${escapeHtml(h.vendor || '—')}</td>
        <td><span class="type-badge ${typeClass}">${escapeHtml(h.deviceType || 'unknown')}</span></td>
        <td class="col-num ${rttClass(h.rttMs)}">${rttText}</td>
        <td><div class="port-list">${portsHtml}</div></td>
        <td class="via-text">${escapeHtml((h.discoveryModes || []).join('+'))}</td>
      </tr>
    `;
  }).join('');

  tbody.querySelectorAll('tr').forEach((tr) => {
    tr.addEventListener('click', () => {
      const ip = tr.getAttribute('data-ip');
      state.selectedIP = ip;
      renderTable();
      renderInspector();
    });
  });
}

function renderInspector() {
  const panel = el('inspector');
  const h = state.selectedIP ? state.hosts.get(state.selectedIP) : null;
  if (!h) {
    panel.classList.add('hidden');
    return;
  }
  panel.classList.remove('hidden');

  el('inspTitle').textContent = h.ip;
  el('inspSubtitle').textContent = h.hostname || h.vendor || 'Discovered Device';

  const ports = (h.openPorts || []);
  const portButtons = ports.length
    ? ports.map((p) => {
        const proto = webPorts.get(p);
        const label = portNames[p] ? `${p} (${portNames[p]})` : `${p}`;
        return `<button class="insp-port-btn ${proto ? 'clickable' : ''}" data-port="${p}" data-proto="${proto || ''}">${label}</button>`;
      }).join('')
    : '<span style="color:var(--text-2)">No quick ports open</span>';

  const firstSeen = h.firstSeen ? new Date(h.firstSeen).toLocaleTimeString() : '—';
  const lastSeen = h.lastSeen ? new Date(h.lastSeen).toLocaleTimeString() : '—';

  el('inspBody').innerHTML = `
    <div class="insp-row"><span class="insp-label">Device Type</span><span class="insp-val" style="text-transform:capitalize">${escapeHtml(h.deviceType)} ${h.isGateway ? '(Gateway)' : ''} ${h.isSelf ? '(This PC)' : ''}</span></div>
    <div class="insp-row"><span class="insp-label">Vendor</span><span class="insp-val">${escapeHtml(h.vendor || 'Unknown')}</span></div>
    <div class="insp-row"><span class="insp-label">MAC Address</span><span class="insp-val mono">${escapeHtml(h.mac || '—')} ${h.randomizedMac ? '<span class="pill pill-priv">Randomized</span>' : ''}</span></div>
    <div class="insp-row"><span class="insp-label">Hostname (PTR)</span><span class="insp-val">${escapeHtml(h.hostname || '—')}</span></div>
    <div class="insp-row"><span class="insp-label">Latency (RTT)</span><span class="insp-val mono">${h.rttMs > 0 ? `${h.rttMs.toFixed(1)} ms` : '—'}</span></div>
    <div class="insp-row"><span class="insp-label">Discovered Via</span><span class="insp-val mono">${escapeHtml((h.discoveryModes || []).join(', '))}</span></div>
    <div class="insp-row"><span class="insp-label">First / Last Seen</span><span class="insp-val mono">${firstSeen} / ${lastSeen}</span></div>
    <div class="insp-row"><span class="insp-label">Quick Ports (click web ports to open)</span><div class="insp-ports">${portButtons}</div></div>
  `;

  el('inspBody').querySelectorAll('.insp-port-btn.clickable').forEach((btn) => {
    btn.addEventListener('click', () => {
      const proto = btn.getAttribute('data-proto');
      const port = btn.getAttribute('data-port');
      const url = (port === '80' || port === '443') ? `${proto}://${h.ip}` : `${proto}://${h.ip}:${port}`;
      getApp()?.OpenURL(url);
    });
  });

  const webPort = ports.find((p) => webPorts.has(p));
  const webUrl = webPort
    ? ((webPort === 80 || webPort === 443) ? `${webPorts.get(webPort)}://${h.ip}` : `${webPorts.get(webPort)}://${h.ip}:${webPort}`)
    : `http://${h.ip}`;

  el('inspActions').innerHTML = `
    <button id="actOpenWeb" class="btn btn-primary">Open Web</button>
    <button id="actCopyIp" class="btn btn-ghost">Copy IP</button>
    <button id="actCopyMac" class="btn btn-ghost" ${h.mac ? '' : 'disabled'}>Copy MAC</button>
    <button id="actCopyJson" class="btn btn-ghost">Copy JSON</button>
  `;

  el('actOpenWeb').addEventListener('click', () => getApp()?.OpenURL(webUrl));
  el('actCopyIp').addEventListener('click', () => copyText(h.ip, 'IP copied'));
  el('actCopyMac').addEventListener('click', () => h.mac && copyText(h.mac, 'MAC copied'));
  el('actCopyJson').addEventListener('click', () => copyText(JSON.stringify(h, null, 2), 'Host JSON copied'));
}

async function startScan() {
  const app = getApp();
  if (!app || state.scanning) return;

  const cfg = {
    adapterName: el('adapterSelect').value,
    cidr: el('cidrInput').value.trim(),
    timeoutMs: Number(el('optTimeout').value) || 450,
    concurrency: Number(el('optConcurrency').value) || 64,
    useArp: el('optArp').checked,
    useIcmp: el('optIcmp').checked,
    useTcp: el('optTcp').checked,
    resolveDns: el('optDns').checked,
    ports: [22, 53, 80, 135, 139, 443, 445, 554, 1883, 3389, 8080, 8443, 9100]
  };

  state.hosts.clear();
  state.selectedIP = null;
  state.lastSummary = null;
  state.scanning = true;
  el('kpiDuration').textContent = '…';
  el('scanBtn').classList.add('hidden');
  el('stopBtn').classList.remove('hidden');
  el('exportBtn').disabled = true;
  el('progressWrap').classList.remove('hidden');
  el('progressBar').style.width = '0%';
  el('progressPhase').textContent = `Scanning ${cfg.cidr || 'subnet'}...`;
  renderTable();
  renderInspector();
  updateKPIs();
  setStatus(`Scanning ${cfg.cidr || 'local subnet'}...`, true);

  try {
    await app.StartScan(cfg);
  } catch (err) {
    finishScanUI(`Error: ${err}`);
    showToast(`Scan failed: ${err}`, 4000);
  }
}

function stopScan() {
  getApp()?.StopScan();
  setStatus('Cancelling scan...', true);
}

function finishScanUI(statusMsg) {
  state.scanning = false;
  el('scanBtn').classList.remove('hidden');
  el('stopBtn').classList.add('hidden');
  el('progressWrap').classList.add('hidden');
  updateKPIs();
  setStatus(statusMsg, false);
}

function bindEvents() {
  el('adapterSelect').addEventListener('change', onAdapterChange);
  el('refreshAdaptersBtn').addEventListener('click', loadAdapters);
  el('optionsBtn').addEventListener('click', () => el('optionsPanel').classList.toggle('hidden'));
  el('scanBtn').addEventListener('click', startScan);
  el('stopBtn').addEventListener('click', stopScan);
  el('closeInspectorBtn').addEventListener('click', () => {
    state.selectedIP = null;
    renderTable();
    renderInspector();
  });

  // Search
  const searchInput = el('searchInput');
  searchInput.addEventListener('input', () => {
    state.search = searchInput.value;
    el('clearSearchBtn').classList.toggle('hidden', !state.search);
    renderTable();
  });
  el('clearSearchBtn').addEventListener('click', () => {
    searchInput.value = '';
    state.search = '';
    el('clearSearchBtn').classList.add('hidden');
    renderTable();
  });

  // Filter chips
  el('filterChips').querySelectorAll('.chip').forEach((chip) => {
    chip.addEventListener('click', () => {
      el('filterChips').querySelectorAll('.chip').forEach((c) => c.classList.remove('active'));
      chip.classList.add('active');
      state.filter = chip.getAttribute('data-filter');
      renderTable();
    });
  });

  // Sort headers
  document.querySelectorAll('.host-table thead th[data-sort]').forEach((th) => {
    th.addEventListener('click', () => {
      const key = th.getAttribute('data-sort');
      if (state.sortKey === key) {
        state.sortAsc = !state.sortAsc;
      } else {
        state.sortKey = key;
        state.sortAsc = true;
      }
      renderTable();
    });
  });

  // Export dropdown
  el('exportBtn').addEventListener('click', (e) => {
    e.stopPropagation();
    el('exportDropdown').classList.toggle('hidden');
  });
  document.addEventListener('click', () => el('exportDropdown').classList.add('hidden'));

  el('exportCsvBtn').addEventListener('click', async () => {
    try {
      const saved = await getApp()?.ExportCSV();
      if (saved) showToast(`Saved CSV: ${saved}`);
    } catch (err) {
      showToast(`Export failed: ${err}`, 3500);
    }
  });
  el('exportJsonBtn').addEventListener('click', async () => {
    try {
      const saved = await getApp()?.ExportJSON();
      if (saved) showToast(`Saved JSON: ${saved}`);
    } catch (err) {
      showToast(`Export failed: ${err}`, 3500);
    }
  });

  // Wails live scan events
  const rt = getRuntime();
  if (rt?.EventsOn) {
    rt.EventsOn('scan:progress', (p) => {
      el('progressBar').style.width = `${p.percent || 0}%`;
      el('progressPhase').textContent = p.currentIp ? `${p.phase}: ${p.currentIp}` : p.phase;
      el('progressStats').textContent = `${p.percent || 0}% • ${p.scanned}/${p.total} • Found: ${p.found}`;
    });

    rt.EventsOn('scan:host', (h) => {
      state.hosts.set(h.ip, h);
      renderTable();
      updateKPIs();
    });

    rt.EventsOn('scan:done', (summary) => {
      state.lastSummary = summary;
      state.hosts.clear();
      for (const h of summary.hosts || []) {
        state.hosts.set(h.ip, h);
      }
      renderTable();
      renderInspector();
      const label = summary.cancelled
        ? `Cancelled — ${summary.foundHosts} host(s) found`
        : `Complete — ${summary.foundHosts} host(s) online in ${(summary.durationMs / 1000).toFixed(2)}s`;
      finishScanUI(label);
      showToast(label);
    });

    rt.EventsOn('scan:error', (msg) => {
      finishScanUI(`Error: ${msg}`);
      showToast(`Scan error: ${msg}`, 4500);
    });
  }
}

document.addEventListener('DOMContentLoaded', () => {
  bindEvents();
  loadAdapters();
});

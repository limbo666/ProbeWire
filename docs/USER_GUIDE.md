# ProbeWire User Guide

Welcome to **ProbeWire** — a fast, zero-driver LAN discovery, continuous monitoring, and host diagnostic utility for Windows.

---

## Table of Contents
1. [Interface Overview](#interface-overview)
2. [Scanning Your Network](#scanning-your-network)
3. [Wi-Fi Analyzer (`wlanapi.dll`)](#wi-fi-analyzer-wlanapidll)
4. [Continuous Watch Mode & Change Events](#continuous-watch-mode--change-events)
5. [Host Diagnostic Window (GUI Ping / ARP / TCP)](#host-diagnostic-window-gui-ping--arp--tcp)
6. [Organizing Devices: Colors, Aliases & Manual Types](#organizing-devices-colors-aliases--manual-types)
7. [Network Profiles & Cross-Run Persistence](#network-profiles--cross-run-persistence)
8. [Snapshot Diff Compare (`Tools` & CLI `diff`)](#snapshot-diff-compare-tools--cli-diff)
9. [Program Options (`Ctrl+,`)](#program-options-ctrl)
10. [Keyboard Shortcuts & Tips](#keyboard-shortcuts--tips)
11. [Troubleshooting](#troubleshooting)

---

## Interface Overview

ProbeWire uses a top-down **Global → Context → Content** layout so every control sits directly inside the view it belongs to:

- **Top Header Bar (always visible):**
  - **Brand** (`PW ProbeWire`)
  - **Primary Views:** **Monitor** *(shows a live pulsing green dot when Watch Mode runs in the background)* · **Topology** *(interactive logical network map)* · **Wi-Fi** · **Events** · **Tools**
  - **Global Actions (right):** **Diag** (host reliability window), **Options…** (`Ctrl+,`), **Light / Dark**, and **About**
- **Contextual Toolbars (inside each view):**
  - **Monitor** holds LAN-specific controls (`Network` profile, `Adapter`, `Targets`, `Profile`, **Scan**, **Watch**, **Export ▾**), filters, and the fixed-height Operations Strip.
  - **Wi-Fi** holds Wi-Fi-specific controls (**Scan Wi-Fi**, `Auto`, `Band`, search, **Export CSV**).
  - **Events** holds event filters, Mark Read, Clear, and CSV/JSON export.

At full HD (`≥ 1080 px`), the Host Inspector docks on the right. On half-screen windows (`< 1080 px`), it docks at the bottom and the header and toolbars wrap cleanly so no controls are cut off.

---

## Scanning Your Network

1. **Select a Network Profile** (leave on **Default (Ad-hoc)** for a clean one-off scan).
2. **Choose an Adapter / IP** — ProbeWire lists each active IPv4 address individually (`[LAN] Ethernet — 192.168.0.1 (192.168.0.0/23 · GW 192.168.1.1)`), properly handles supernets like `/23` (`255.255.254.0` → `192.168.0.1–192.168.1.254`), automatically switches **Targets** and **Network Fingerprint** when you pick another IP on the same adapter, and remembers your choice across restarts. Click **Subnets** beside **Targets** to inspect the exact range or include additional subnets on the same adapter (e.g., **All on Adapter** or extra CIDRs).
3. **Target Syntax** — accepts:
   - Single CIDR: `192.168.1.0/24` (up to `/16`)
   - Short IP range: `192.168.1.1-50`
   - Full IP range: `192.168.1.10-192.168.1.40`
   - Comma-separated mix: `192.168.1.1-100, 192.168.1.200`
4. **Pick a Profile:**
   - **Quick** — fast ICMP + ARP sweep (~4s on a `/24`), minimal traffic.
   - **Standard** *(default)* — deterministic two-phase scan (~15s) with retries, double-burst mDNS/SSDP, NetBIOS, quick ports, and HTTP/TLS/SSH/RTSP banner probing.
   - **Deep** — full active `SendARP` on every IP + Top 50 TCP ports + 2 ICMP retries.
   - **Custom** — enabled automatically when you tweak individual settings in **Options → Scanning**.
5. Click **Scan**. Hosts appear live during Phase 1 (`probing…`) and enrich cleanly in place during Phase 2.

> **Tip:** The fixed-height Operations Strip never shifts the table vertically when a scan starts or stops.

---

## Wi-Fi Analyzer (`wlanapi.dll`)

Open **Wi-Fi** under **OPERATE** to survey nearby wireless access points using the native Windows WLAN API (no extra drivers required):

1. Click **Scan** (or toggle **Auto** refresh) to trigger an active radio scan and read the BSS list.
2. Review the fixed **Active Link Health** strip at the top: current SSID/BSSID, band & channel width, RSSI (dBm & %), Rx/Tx link rate, Wi-Fi generation (`4 / 5 / 6 / 6E / 7`), security, and live **RSSI sparkline**.
3. Filter the sortable AP table by **Band** (`All`, `2.4 GHz`, `5 GHz`, `6 GHz`) or text search. Each BSSID resolves against the embedded IEEE OUI vendor database.
4. Check the **Channel Congestion** panel on the right for per-channel AP count, 2.4 GHz overlap weighting, BSS Load utilization %, and the highlighted **`BEST: CH X`** recommendation.
5. Watch the **Roaming Log** for timestamped BSSID switches when moving between access points.
6. Click **Export CSV** to save the current Wi-Fi survey.

> **Why Windows 11 asks for Location (Privacy Note):** Nearby router MAC addresses (**BSSIDs**) + signal strength can be used to estimate physical location via public lookup databases. Because of that, **Windows 11 (24H2+)** gates `wlanapi.dll` (and even `netsh wlan`) behind **Location services → Let desktop apps access your location** — even when running as Administrator.
>
> **ProbeWire stays 100% local:** it never queries GPS, never calculates your location, and never sends scan data off your PC. You can enable Location only while surveying Wi-Fi (`start ms-settings:privacy-location`) and turn it back off afterward. All **LAN Monitor, Watch, Events, Host Diagnostic, IP Conflict, and Tools** features work with Location completely off.

CLI equivalent:

```powershell
.\dist\probewire-cli.exe wifi scan
.\dist\probewire-cli.exe wifi status
.\dist\probewire-cli.exe wifi channels --band 2.4
```

---

## Continuous Watch Mode & Change Events

Watch Mode runs repeated non-overlapping scans so you can spot devices arriving, disappearing, or changing:

1. Choose a sweep interval next to **Watch** (`15s`, `30s`, `60s`, `2m`, `5m`, `10m`, or any value ≥ `5s` in **Options → Monitoring**).
2. Click **Watch**.
   - **Cycle #1** sets your baseline (`BASE`).
   - Subsequent cycles highlight **entire rows** for attention:
     - **`NEW`** *(amber)* — host appeared after baseline
     - **`CHANGED`** *(blue)* — IP or duplicate-MAC conflict changed *(port opens/closes still log in **Events** without flagging the host `CHANGED`)*
     - **`MISS 1/N`** *(orange)* — missed a sweep, still within grace cycles (prevents Wi-Fi sleep flapping!)
     - **`OFFLINE`** *(red)* — missed `≥ Grace Cycles` consecutive sweeps
3. Click **Set Baseline** anytime to lock the currently online non-`TEMP`, non-`HOP` devices as the new reference state. Or click the **`✓`** column on any single row (or right-click → **Add/Remove from Baseline**) to build/adjust your Baseline **one device at a time** without overwriting the whole list.
   - Mark visitor phones or colleagues' laptops that come and go on DHCP via **Right-click → Mark as Hopping (Transient)** (`HOP`). `HOP` devices stay quiet (no `NEW_HOST`/`HOST_MISSING`/`HOST_OFFLINE` alerts) and are skipped by **Set Baseline**.
   - Click **`Hide Mobile/HOP`** in the Monitor filter bar to hide non-baseline `mobile` devices and `HOP` transient devices in one click (verified Baseline phones remain visible).
   - Right-click any host (or use inline **`Reset` / `Stop` / `Resume`** links inside **Inspector → Reliability**) to clear Watch reliability counters (`0/0`) or persistently stop reliability tracking (`OFF` in the `Rel.` column).
4. Click **Events** to view, filter, mark read, clear, or export change history (`CSV` / `JSON`). Outstanding (unread) events are highlighted with an amber dot, left stripe, and `UNREAD` tag — use **Unread only** to focus on them, click any dot (or double-click a row) to toggle a single event read/unread, or click **Mark All Read**.
5. *(Optional)* Press **`Ctrl+,` → Event Actions** to enable **Background Guard** *(lightweight sensors that run **without** full subnet Watch sweeps: **Passive Multicast `mDNS/SSDP`**, **Known-Host Heartbeat**, and **OS Network-Change Hook**)* and/or trigger a **Desktop Corner Popup** (native themed, non-focus-stealing, selectable corner — works even when minimized), **Sound Alert**, **HTTP Webhook** (*Generic JSON*, *Discord*, *Slack*, or *ntfy.sh*), or **silent Custom Script** whenever selected events fire (`BASELINE` startup events are always skipped). Test any action directly with **Test Popup / Sound / Webhook / Script** or from the CLI:

```powershell
.\dist\probewire-cli.exe guard --passive --heartbeat --hb-sec 10 --net-watch --popup --sound --ignore-private
.\dist\probewire-cli.exe action-test --popup --popup-corner bottom-right --popup-sec 5
.\dist\probewire-cli.exe watch --profile standard --interval 30 --popup --sound --ignore-private --ignore-types "mobile,media" --host-rule "6C:3B:6B:E1:08:18=HOST_OFFLINE,MAC_CHANGED:popup,sound" --webhook "https://ntfy.sh/my-lan" --webhook-format ntfy
```

> **Silencing Sleeping Phones & Setting Per-Host Rules:** In **Options → Event Actions → Ignore Rules**, tick **Ignore randomized / private MACs** and/or **`mobile`**, or add exact MAC/IP/range/CIDR/`name:`/`vendor:`/`group:` rules (one per line). For known hosts, **right-click any row → Action Rule for Host…** (or click **Action Rule…** inside Edit Device) to choose **Inherit**, **Mute**, or **Custom** — custom rules override global ignore toggles so you can mute all `mobile` devices while still alerting on a specific phone or router.

> **Duplicate-MAC Safety:** Devices sharing one MAC across multiple IPs (such as Wi-Fi repeaters, bridges, or proxy-ARP devices) are flagged `DUP` and tracked by IP so they never emit false `IP_CHANGED` ping-pong events.

---

## Host Diagnostic Window (GUI Ping / ARP / TCP)

Use **Host Diagnostic** to reliability-test any specific device — **including offline or non-existing IPs you are waiting to plug in**:

1. Open via:
   - **Diag** button in the top command bar
   - **Diagnose** button in the Host Inspector
   - Right-click any host → **Host Diagnostic (Ping / ARP / TCP)…**
   - **Tools** → **Open Live Diagnostic…**
2. Configure:
   - **Target:** IPv4 address or hostname
   - **Count:** `Continuous` or `10 / 25 / 50 / 100`
   - **Interval:** `250ms` to `5s`
   - **Timeout:** `500ms`, `1s`, or `2s`
   - **ARP:** also sends Layer-2 `SendARP` (catches hosts blocking ICMP and shows MAC/vendor immediately upon connection)
   - **TCP Port:** optional (e.g. `80`, `443`, `22`, `554`)
3. Read live metrics:
   - **Verdict:** `Stable`, `Good`, `Fair / Lossy`, `Unstable`, or `Unreachable / Waiting`
   - **Reliability %, Loss %, Min/Avg/Max RTT, Jitter, Max Outage, State Flaps**
   - **Sparkline:** green/amber bars for reachable RTT, red full-height bars for drops/timeouts
   - **Transition Alerts:** toast & highlighted row when a host emits `CAME ONLINE` or `WENT OFFLINE`
4. Click **Copy Report** to paste a clean diagnostic summary into a ticket or chat.

---

## Organizing Devices: Colors, Aliases & Manual Types

- **Colors:** click any row's color swatch (or right-click → color row) to pick from **15 color tags + None** (`Red`, `Orange`, `Amber`, `Yellow`, `Lime`, `Green`, `Teal`, `Cyan`, `Sky`, `Blue`, `Indigo`, `Purple`, `Pink`, `Brown`, `Gray`).
- **Temporarily Removed (`TEMP`) Devices:** right-click any known device → **`Mark Temp Removed…`** (optional note + **`Notify me when this device comes back online`**, default ON). `TEMP` rows are **hidden by default** (a **`TEMP: N (hidden)`** pill appears in the filter bar whenever parked hosts exist), excluded from `Offline`/`Missing` counts, alerts, and reliability drops, preserve all custom values, and automatically restore + emit **`HOST_RETURNED`** when back online.
- **Shared / Test / Bench IPs:** ProbeWire tracks up to **12** rotating devices per IP (isolated per profile). Right-click an IP → **`Mark as Shared / Test IP`** to suppress `MAC_CHANGED` alert spam (logs calm `IP_DEVICE_SWAP` info events instead). Normal single-device IPs stay uncluttered; multi-device/test IPs show a clickable **`HIST N`** / **`TEST N`** pill that opens the compact **IP Device History** table in **Inspector → Overview**.

- **Color Grouping:** Click the swatch in the **Color** column (right after **State**) or right-click a row to pick `Red`, `Amber`, `Green`, `Blue`, `Purple`, `Cyan`, `Gray`, or `None`. Check **Group by Color** in the filter bar to cluster rows by color.
- **Manual Type Override:** Click any cell in the **Type** column (or right-click → **Set Device Type…**) to:
  - Pick a built-in type (`router`, `ap`, `switch`, `pc`, `server`, `mobile`, `camera`, `iot`, `printer`, `nas`, `media`, `vm`, `unknown`)
  - Enter a **custom type** (e.g. `ups`, `voip`, `plc`, `pos`)
  - Click **Auto-detect** to clear the override and restore automatic classification
  - Manually overridden types show a small blue `*` indicator.
- **Sticky Observed Names:** ProbeWire automatically remembers device names discovered via DNS, direct **Gateway DNS `PTR`** (`gw-dns`), expanded **mDNS** (Apple/Android/TV/IoT/UPS), **NetBIOS**, **SSDP/UPnP**, **WS-Discovery** (`ONVIF`), and **LLMNR** — keeping sleeping phones labeled even when silent without overwriting your manual Alias. Check **Name / Source** in the Host Inspector **Overview** tab.
- **Aliases, Groups & Notes:** Select a device → Inspector → **Notes** tab → **Save**. Saved by MAC address inside the active Network Profile so DHCP lease changes keep your label intact.

---

## Network Profiles & Cross-Run Persistence

- **Per-site startup toggles** inside **Options → Network Profiles**:
  - **`Load previous list on startup`:** saves & displays that site's previous list immediately on launch/switch (even when global *Save Scan Results* is off), clearly flagged with the amber **`PREVIOUS RESULTS`** banner and **`Refresh Scan Now`** button.
  - **`Auto-scan on startup`:** immediately launches a fresh scan on startup/switch for that site.
- **Authoritative Baseline & Named Snapshots (`Set Baseline` / `Save Snapshot` / `Snapshots…`):**
  - Only the **Baseline** is restored automatically on the next run; on-demand named snapshots never overwrite it unless you explicitly click **`Overwrite Baseline…`** in **`Snapshots vs. Baseline`**.
- **Convert Temp to a New Site (`SITE` dropdown):** choose **`+ Save Current as New Site…`** directly from the top dropdown to copy labels, IP history, Baseline, and startup rules into a named profile.
- **Resizable Columns:** drag any Monitor column header's right edge to resize (persisted across restarts); double-click an edge to reset that column's width.
- **Auto-start Watch Mode on launch** (**Options → General → Startup**): resumes continuous Watch Mode with your saved interval, depth, targets, and Event Actions (pairs cleanly with **Start with Windows `--tray`**).

ProbeWire separates **one-off ad-hoc scans** from **saved site profiles** and **portable network fingerprints**:

- **Default (Ad-hoc):** clean default profile for quickly scanning any network you connect to.
- **Custom Profiles (e.g. Home LAN, Office, Client Site):** press **`Ctrl+,`** → **Network Profiles** → enter Name, Target CIDR, Description → **Create & Switch**.
- **Portable Network Fingerprints (`Ctrl+,` → Network Fingerprints):** ProbeWire computes a deterministic ID (`fp-xxxxxxxx`) from **Gateway IP + Gateway MAC + CIDR (+ Wi-Fi SSID)** and stores named networks directly beside the executable (`probewire-fingerprints.json`).
  - Name and **Keep** networks you want to remember (aliases, remarks, colors, types travel on a USB drive with ProbeWire).
  - Use **Clear Unkept** or **Discard** to clean up temporary networks anytime.
  - Toggle **Auto-match** to recall remarks automatically whenever you reconnect.
- **IP Conflict Detection (`Tools` / right-click → `Check IP Conflict…`):** runs multi-sample `SendARP` + ICMP TTL flip checks, queries **Windows Event ID `4199`**, and provides safe remediation (**Renew DHCP Lease**, **Open Gateway Admin**, live **Host Diagnostic**).
- **Watch Reliability (`Rel.` column):** stays hidden during single scans and early Watch cycles, then appears automatically once hosts reach **Reliability Min Runs** (default `5`, configurable in **Options → Monitoring**).
- **Opt-In Persistence (`Ctrl+,` → Persistence & Data):**
  - **OFF by default:** *Save last scan results & baseline across restarts* and *Save change-event history across restarts*. Turn them ON anytime if you want yesterday's snapshot ready on next launch. When a saved snapshot is restored, ProbeWire highlights it with an amber **`SAVED`** badge, tinted banner, and inset table border so it is never mistaken for a live scan; the status bar always displays the exact **Report Age** (`Report: just now`, `Report: 12m ago`, `Saved: 6h ago`).
  - **ON by default:** *Save device aliases, notes, groups & color tags* and *Remember theme, density & scan options*.
  - Use **Export Backup JSON…** / **Import Backup JSON…** to back up or move your setup to another PC.

---

## Network Topology View (`OPERATE → Topology` & CLI `topology`)

Switch to **Topology** to inspect discovered devices as an interactive pure-SVG hierarchy (**WAN → Gateway → Core Infra → Servers & NAS → Endpoints & IoT**):

- **Color Mode:** switch between **Watch State**, your **Color Tags**, or **Device Type**.
- **Navigate:** drag empty canvas space to pan, scroll the mouse wheel to zoom, click **Fit** to re-center, or filter with **Online only** / search highlight.
- **Inspect & Act:** click any node to open the detail drawer (**Web**, **Diag**, **Edit**, **Conflict**, **Monitor**); double-click any host node to open its web admin interface directly.
- **Export:** save the map as **SVG**, **Graphviz DOT (`.dot`)**, or **JSON**.

- **Honest Link Semantics:**
  - **Solid green line + pill (`Verified`):** confirmed by **SNMP Bridge-MIB** (`MAC → Port`), **LLDP-MIB** neighbor uplinks, or live **Wi-Fi `SELF → AP BSSID`** association.
  - **Solid blue line + pill (`Pinned`):** manually documented cabling via **Connected To / Port Label** in the Node Detail Drawer (saved permanently per Network Profile).
  - **Dashed muted line (`Logical`):** physical switch port is unknown — connected cleanly to the **`LAN Segment (CIDR)`** bus instead of guessing.
- **Discover Switch Ports:** click **Switch Ports** in the Topology toolbar to walk managed switches/routers/APs using read-only SNMP `Bridge-MIB` + `LLDP-MIB` automatically.

CLI equivalent:

```powershell
.\dist\probewire-cli.exe topology --from scan.json --snmp-switch 192.168.10.2 --community public
.\dist\probewire-cli.exe snmp 192.168.10.2 --community public --interfaces --fdb --lldp
.\dist\probewire-cli.exe topology --from scan.json --format dot --out lan.dot
.\dist\probewire-cli.exe topology --profile quick --format json --out lan-map.json
```

---

## SNMP v1/v2c Inventory (`Tools` & CLI `snmp` — Shown Only When Applicable)

Query managed switches, business routers, network printers, NAS, and UPS units using pure-Go, read-only SNMP v2c (with v1 fallback):

- Open **Tools → SNMP v1/v2c Inventory Query (Read-Only)**, enter an IP and read-only community string (default `public`), and click **Query SNMP** — or right-click any router/switch/AP/printer/NAS/server → **Query SNMP Info…**.
- For remote routed subnets where local `SendARP` cannot resolve Layer-2 MACs, check **Enrich remote MACs via router ARP** to walk the router's read-only `ipNetToMediaPhysAddress` table and populate missing MAC addresses, IEEE vendors, and device classifications.
- The **SNMP** tab inside the Host Inspector stays **hidden** on non-SNMP devices so home networks stay completely clean.

### Multi-Subnet Combined View (Automatic When 2+ Subnets Exist)
Enter comma-separated CIDRs/ranges in **Targets** (e.g. `192.168.0.0/24, 192.168.126.0/24, 10.10.10.0/24`). When hosts span 2 or more subnets, ProbeWire automatically displays:
- **Per-subnet summary pills** below the operations strip (`All (x/y)`, plus one clickable pill per subnet with green/amber health dots).
- **`Subnet` column** (toggleable in `Columns ▾`), **`Filters ▾ → Subnet`** multi-select list, and **`Group by Subnet`** header rows.
- **Multi-segment Topology** with one labeled `LAN <subnet>` bus per distinct subnet.

Single-subnet scans automatically keep these extra controls hidden.

CLI equivalent:

```powershell
.\dist\probewire-cli.exe snmp 192.168.1.1 --community public --interfaces --arp
.\dist\probewire-cli.exe snmp 192.168.1.50 --format json
```

---

## Security Audit, Traceroute, DNS Benchmark & HTML Report (`v1.3.0`)

All three utilities run **100% locally with zero drivers and zero administrator rights**:

- **LAN Security & UPnP Port-Forward Audit (`Tools`):** flags risky open ports (Telnet `23`, FTP `21`, VNC `5900`/`5901`, RDP `3389`, exposed camera/DVR streams `554`/`34567`/`37777`, HTTP-only admin UIs, duplicate MACs, active IP conflicts) and checks router **UPnP IGD** port forwards via SSDP + SOAP (skips `TEMP` parked hosts).
- **Traceroute (Zero-Admin, `Tools`):** increments IPv4 TTL (`1–40`) using Windows `iphlpapi.dll` `IcmpSendEcho` with reverse DNS and LAN/WAN hop scope tags.
- **DNS Benchmark & Resolver Check (`Tools`):** compares A-record latency and answer consistency across your router/gateway, optional custom DNS, Cloudflare (`1.1.1.1`), Google (`8.8.8.8`), and Quad9 (`9.9.9.9`).
- **Printable HTML Audit Report (`Export ▾` & `Tools`):** exports a single-file, XSS-escaped, `@media print` HTML report with KPI summary cards, multi-subnet totals, security & UPnP findings, hosts table, and recent events.

CLI equivalents:

```powershell
.\dist\probewire-cli.exe security --from scan.json
.\dist\probewire-cli.exe trace 1.1.1.1 --hops 20
.\dist\probewire-cli.exe dns --domain example.com
.\dist\probewire-cli.exe report --from scan.json --security=true --out report.html
```

---

## Snapshot Diff Compare (`Tools` & CLI `diff`)

Compare any two saved ProbeWire JSON scan exports — or compare your live **Current Scan** directly against an older baseline JSON — to see what changed on a network over time:

1. Open **Tools → Snapshot Diff Compare**.
2. Click **Browse…** for **Baseline (Old) JSON**.
3. For **Target (New) JSON**, either click **Browse…** for another saved file or click **Current Scan** to compare against the hosts currently loaded in **Monitor**.
4. Click **Compare Snapshots** to view **ADDED**, **REMOVED**, **CHANGED** (IP/MAC shifts, opened/closed TCP ports, name/type changes), and **UNCHANGED** hosts.
5. Filter using the dropdown (`Changes only`, `Added`, `Removed`, `Changed`, `Include unchanged`) and click **Export CSV** or **Export JSON** to save the report.

> **Duplicate-MAC Safety:** Shared MACs (repeaters, bridges, proxy-ARP) are keyed by IP so comparisons never produce false IP-shift noise.

CLI equivalent:

```powershell
.\dist\probewire-cli.exe diff old-scan.json new-scan.json
.\dist\probewire-cli.exe diff old-scan.json new-scan.json --all --format json --out diff.json
.\dist\probewire-cli.exe diff old-scan.json new-scan.json --format csv --out diff.csv
```

---

## Program Options (`Ctrl+,`)

- **General:** Neutral Dark / Neutral Light theme, Compact / Standard row density, default scan profile, default Group by Color, **Open Details pane automatically when clicking a host row** *(also controlled live by the **`Details: On / Off`** button beside **`Columns ▾`** — clicking **`×`** keeps it closed permanently until re-enabled)*, **When Closing Window (`×`)** (*Ask every time*, *Minimize to System Tray*, or *Exit ProbeWire*), **Start with Windows silently in System Tray (`--tray`)**, and **Automatic Scanning**:
  - **Scan automatically when ProbeWire starts or switches networks** — triggers a fresh scan on launch and whenever **Background Guard** detects a switch to another network fingerprint.
  - **Only scan saved or named networks** *(indented sub-option, checked by default)* — skips unknown Wi-Fi such as cafes or hotels; disabled when the main toggle is off.
  *(The tray menu also includes quick toggles for **Actions Enabled**, **Corner Popups**, **Alert Sound**, **Snooze Alerts (1 hour)**, and **Exit ProbeWire**; double-click any Corner Popup to focus ProbeWire.)*
- **Scanning:** targets, excludes, vendor/type pre-filters, Phase 1 & Phase 2 protocol toggles, port presets, custom port list, timeout, retries, worker count
- **Monitoring:** sweep interval, offline grace cycles, port/IP/MAC/missing/dup-MAC tracking rules
- **Network Profiles:** create, switch, update, and delete site profiles
- **Persistence & Data:** cross-run persistence toggles, data file path, Open Data Folder, Backup/Import JSON, Clear Saved Results
- **OUI Database:** loaded IEEE prefix count, last updated date, **Update OUI Database Online**

---

## Keyboard Shortcuts & Tips

| Shortcut / Action | Description |
| :--- | :--- |
| `Ctrl + ,` | Open **Options** window |
| `Esc` | Close active dialog, picker, help popover, or context menu |
| Double-click IP cell | Open most probable web interface (`8006`, `8123`, `5001`, `5000`, `8443`, `8080`, `80`, `443`) in default browser |
| Double-click Name / Title cell | Open themed **Edit Device** dialog (alias, group, color, type, notes) |
| Right-click row | Quick actions (`Web`, `RDP`, `SMB`, `SSH`, `WoL`, **`Refresh Host Status Now`**, `Diag`, `Check IP Conflict`, `Set Type`, Color swatches, Copy) — customize visible items in **Options… → General → Right-Click Menu Items** |
| Click column header | Sort ascending / descending (numeric IPv4, RTT, Port count, Color, State) |
| Click `?` beside Set Baseline | Toggle Monitor state legend |

---

## Troubleshooting

- **Windows Defender / SmartScreen notice:** Unsigned community binaries compiled with Go may trigger a one-time prompt. You can always build directly from source using `.\scripts\build-release.ps1`.
- **Portable mode:** Create an empty file named `probewire-data.json` containing `{}` beside `probewire.exe` to store all profiles, settings, and annotations in the same folder instead of `%AppData%\probewire\`.
- **Single-instance GUI:** Running `probewire.exe` while ProbeWire is already open (or minimized to the System Tray) brings the existing window straight to the front instead of launching a duplicate. `probewire-cli.exe` can still run in parallel anytime.
- **Devices showing `MISS` briefly on Wi-Fi:** Increase **Offline Grace Cycles** (`2` or `3`) and **ICMP Retries** (`1` or `2`) in **Options**.
- **Unknown vendor on a brand-new device:** Open **Options → OUI Database → Update OUI Database Online**.

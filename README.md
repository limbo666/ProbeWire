<p align="center">
  <img src="assets/logo.png" alt="ProbeWire Logo" width="128" height="128" />
</p>

<h1 align="center">ProbeWire</h1>

<p align="center">
  <strong>Fast, portable, zero-driver LAN discovery, monitoring &amp; host diagnostic utility for Windows.</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/version-1.3.4-0e639c" alt="Version 1.3.4" />
  <img src="https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-1f6feb" alt="Windows x64" />
  <img src="https://img.shields.io/badge/license-Apache%202.0-2ea043" alt="Apache License 2.0" />
  <img src="https://img.shields.io/badge/built%20with-Go%20%2B%20Wails-555555" alt="Go + Wails" />
</p>

<p align="center">
  Created by <strong>Nikos Georgousis</strong> — <em>Hand Water Pump</em>
</p>

---

## Overview

**ProbeWire** is a lightweight, standalone desktop GUI (`probewire.exe`) and matching CLI (`probewire-cli.exe`) built on one shared Go engine. It requires **no Npcap, no drivers, and no administrator privileges** to discover, fingerprint, monitor, and diagnose devices on your local network.

![ProbeWire Monitor — Continuous Watch Mode](assets/screenshots/watch-monitor.png)

> *ProbeWire v1.0.0 in continuous Watch Mode — showing live `ONLINE`, `CHANGED`, `NEW`, `MISS 1`, and `OFFLINE` highlights, Color tags, `GW`/`SELF`/`DUP`/`PRIV` badges, `Rel.` reliability percentages, `Columns ▾`, live `Report: just now` status-bar age, and the `TARGET` / `SCAN` / `SITE` toolbar.*

### Screenshots

| Interactive Network Topology View (Pure SVG) | Wi-Fi Analyzer (`wlanapi.dll`) |
| :---: | :---: |
| ![ProbeWire Network Topology](assets/screenshots/topology.png) | ![ProbeWire Wi-Fi Analyzer](assets/screenshots/wifi-analyzer.png) |

| Tools — Snapshot Diff Compare & IP Conflict | Program Options (`Ctrl+,`) — General & Right-Click Menu |
| :---: | :---: |
| ![ProbeWire Snapshot Diff Compare](assets/screenshots/tools-diff.png) | ![ProbeWire Options — General & Right-Click Menu](assets/screenshots/options-general.png) |

---

## Key Features (v1.3.4)

- **On-Demand Online MAC Vendor Cross-Reference (`Check MAC Vendor Online…`):** strictly manual right-click command (and Inspector **`Check Online`** link) comparing your embedded IEEE OUI vendor against **`maclookup.app`** and **`macvendors.com`**, prompting you which name to keep when different (persisted as `VendorOverride`, with **`Revert to Auto`**). CLI: `probewire-cli oui <MAC> --online`.
- **Instant Optimistic `✓` Baseline Feedback:** clicking **`✓`** (or right-click / Inspector baseline, `HOP`, and reliability toggles) updates the checkmark and badge immediately — even mid-scan.
- **Calmer `CHANGED` State:** TCP port opens/closes still log in **Events**, but **`CHANGED`** is now reserved strictly for **`IP_CHANGED`** and **`DUP_MAC`** (eliminating single-sweep port-timeout noise).

### Previously in v1.3.3

- **Incremental Baseline (`✓` Column) & Hopping / Transient Devices (`HOP`):**
  - Click any row's **`✓`** cell (or **Right-click → Add/Remove from Baseline**) to add or remove *just that device* in the active profile's Baseline without overwriting the rest. Sortable, toggleable in **`Columns ▾`**, and filterable in **`Filters ▾`** (*Baseline only* / *Not in baseline*).
  - Tag visitor phones or roaming laptops as **`HOP`** to keep Watch quiet (zero `NEW_HOST`/`HOST_MISSING`/`HOST_OFFLINE` alerts, no reliability drops) and exclude them from **Set Baseline**.
- **Quick `Hide Mobile/HOP` Declutter Filter:** persistent one-click toggle in the Monitor filter bar to hide `HOP` devices and non-baseline `mobile` devices (shows hidden count; verified Baseline phones remain visible).
- **Stable Columns While Scanning & Watching:** permanent `table-layout: fixed` with balanced default column widths so columns stop shifting as names/vendors stream in; **`Subnet`** locks during active sweeps while **`Rel.`** stays dynamic after Watch gathers enough sweeps.
- **Per-Device Reliability Reset & Stop Tracking:** right-click any host (or use Inspector **`Reset` / `Stop` / `Resume`** links) to clear Watch reliability counters (`0/0`) or persistently stop reliability tracking (`OFF` in `Rel.`).

### Previously in v1.3.2

- **Watch Mode Stability Hardening & Panic Logging:** fixed SSDP/UPnP keep-alive socket leaks, capped concurrent corner-popup OS threads, switched `state.json` writes to atomic temp+rename, added nil-context guards, and added crash-safe Go stack logging to **`probewire-crash.log`**.
- **Convert `Default (Temp)` to New Site (`+ Save Current as New Site…`):** create a named site directly from the top **`SITE`** dropdown while copying device labels, colors, types, IP history, Baseline & startup rules.
- **Drag-Resizable Columns (Persistent Widths):** drag any Monitor column edge to resize (`44–640px`, saved across restarts; double-click edge to reset).
- **Reorganized Options Pages:** clearly separated **Network Profiles** (`Workspaces`), **Network Fingerprints** (`Auto-Detect`), and **Persistence & Data** (`Storage & Backup`) with zero overlapping wording.

- **Authoritative Baseline, On-Demand Snapshots & Startup Controls:**
  - **`Set Baseline`** persists per-profile Baselines separately so only the Baseline restores automatically on launch (with a clear **`PREVIOUS RESULTS`** amber banner + **`Refresh Scan Now`**).
  - **`Save Snapshot`** & **`Snapshots…`** open the dedicated **`Snapshots vs. Baseline`** compare window (filter, rename, delete, export CSV/JSON, or explicitly **`Overwrite Baseline…`**).
  - Per-site **`Load previous list on startup`** & **`Auto-scan on startup`** toggles in **Options → Network Profiles**, plus global **`Auto-start Watch Mode on launch`** (pairs seamlessly with `Start with Windows --tray`).

- **LAN Security & UPnP Port-Forward Audit:** checks discovered hosts for risky open ports (Telnet, FTP, VNC, RDP, cameras/RTSP, HTTP-only admin, conflicts) and queries router **UPnP IGD port forwards** locally (GUI `Tools` + CLI `security`).
- **Zero-Admin Traceroute & DNS Benchmark:** native Windows `iphlpapi.dll` TTL traceroute (no admin/raw sockets) + side-by-side DNS latency & consistency check across router, custom DNS, `1.1.1.1`, `8.8.8.8`, and `9.9.9.9` (GUI `Tools` + CLI `trace` / `dns`).
- **Standalone Printable HTML Audit Report:** one-click single-file report (`Export ▾ → Export Printable HTML Report…`, `Tools`, CLI `report`) with KPI cards, multi-subnet summary, security findings, hosts, and events.

- **Multi-Subnet Management Pack** *(auto-hidden on single-subnet LANs)*:
  - Combined monitoring across multiple routed subnets or VLANs (e.g. `192.168.0.0/24, 192.168.126.0/24, 10.10.10.0/24`) with clickable **per-subnet summary pills** (`All`, `192.168.0.0/24 (42/45)`, …), auto-shown **`Subnet`** column, multi-select **`Filters ▾ → Subnet`**, persistent **`Group by Subnet`** headers, and multi-segment **Topology** buses (`LAN <subnet>`).
  - Pure-Go read-only **SNMP Router ARP (`ipNetToMediaPhysAddress`)** enrichment (`Tools → SNMP Query` & CLI `snmp <router-ip> --arp`) to fill real MAC addresses and IEEE vendors on remote routed subnets.
- **Temporarily Removed (`TEMP`) Known Devices & Shared / Test IP History:**
  - Mark known unplugged devices as **`TEMP`** (hidden by default behind a `TEMP: N (hidden)` pill) with zero offline spam and an automatic **`HOST_RETURNED`** alert when they come back.
  - Track up to **12** rotating devices per IP (**`HIST N`** / **`TEST N`** pill + **Inspector → Overview** table) and silence `MAC_CHANGED` alert spam on workbench/test IPs.
- **15 Color Tags + Gradual Live Streaming + Clean Cancel & Profile Isolation:**
  - Expanded 15-color palette, gradual live discovery streaming on every scan/Watch cycle, zero false `MISS`/`OFFLINE` when stopping a scan mid-run, and hardened annotation persistence across restarts, DHCP IP changes, and profile switches.

- **Automatic Network Switch & Profile Isolation:** switching from a saved network (e.g., `Starlink`) to a different fingerprint immediately clears stale state, steps mismatched saved profiles back to `Default (Ad-hoc)` (or the matching profile), and isolates annotations to prevent cross-network poisoning.
- **Persistent Details Pane Toggle (`Details: On / Off`):** closing the Host Inspector (`×`) keeps it closed across row clicks and restarts until re-enabled from the toolbar, **Options… → General**, or right-click menu.
- **Unique Semantic Badge Colors:** **`DUP MAC`** = **Purple**, **`DUP IP`** = **Red**, **`GW`** = **Emerald**, **`SELF`** = **Sky Blue**, **`PRIV`** = **Slate**, **`RULE`** = **Cyan**, **`MUTE`** = **Bronze**, **`GROUP`** = **Indigo**, **`MISS`** = **Deep Orange**.

- **Real Connection Discovery & Honest Topology** (`internal/topology`, `internal/snmp`):
  - Separates **verified** solid green links (**SNMP Bridge-MIB** `MAC → Port`, **LLDP-MIB** uplinks, live **Wi-Fi `SELF → BSSID`**), **pinned** solid blue links (user-documented `Connected To / Port` saved per profile), and **logical** dashed lines to a **`LAN Segment (CIDR)`** bus.

- **Adaptive Multi-IP Adapter & Supernet Selection** (`internal/netinfo`, **`Subnets`** popover, CLI `adapters`):
  - Unique `Name|IP` selector entries with accurate CIDR/range calculation for supernets (e.g. `/23` → `192.168.0.1–192.168.1.254`), metric-sorted subnet gateway matching, automatic target/fingerprint switching, and per-IP memory across restarts.

- **Universal Read-Only SNMP v1/v2c Inventory** (`internal/snmp`, **Tools → SNMP Query**, CLI `snmp`) — *shown only when applicable*:
  - Pure-Go ASN.1 BER reader for managed switches, business routers, network printers, NAS, and UPS units (`sysName`, `sysDescr`, `sysUpTime`, `sysLocation`, `sysContact`, Printer-MIB `Page Count`, and `ifTable` interfaces).
  - Keeps home/non-SNMP views completely clean: the Inspector **`SNMP`** tab stays hidden unless a device actually responds, and the right-click action appears only for infra/printer/NAS/server devices (and is toggleable in **Options… → General**).

- **Zero-Driver Device Name Discovery Pack** (`internal/discovery/probe`):
  - **Direct Gateway DNS `PTR` Fallback** (`gw-dns`): queries your router on UDP/53 directly when the PC uses public DNS (`1.1.1.1`/`8.8.8.8`/DoH).
  - **Expanded mDNS Queries**: `_apple-mobdev2._tcp`, `_companion-link._tcp`, `_device-info._tcp`, `_androidtvremote2._tcp`, `_adb-tls-connect._tcp`, `_homekit._tcp`, `_mqtt._tcp`, `_nut._tcp`, `_sftp-ssh._tcp`.
  - **WS-Discovery (`UDP 3702`)** for ONVIF cameras/NVRs/printers & **LLMNR (`UDP 5355`)** fallback for Windows/Linux hosts.
  - **Sticky Observed-Name Memory**: remembers discovered device names per MAC/IP (separate from manual Aliases) so sleeping phones & IoT devices stay labeled even when silent.

- **Interactive Network Topology View** (**OPERATE → Topology**, CLI `topology`):
  - Pure-SVG logical hierarchy (**WAN → Gateway → Core Infra → Servers & NAS → Endpoints & IoT**) with pan, mouse-wheel zoom, **Fit**, color modes (*Watch State*, *Color Tag*, *Device Type*), **Online only**, search highlight, duplicate-MAC dotted links, and **`SAVED`** snapshot frame awareness.
  - Click any node to open the detail drawer with one-click **Web**, **Diag**, **Edit**, **Conflict**, and **Monitor** actions; double-click to launch its web UI; export as **SVG**, **Graphviz DOT**, or **JSON**.

- **Snapshot Diff Compare** (**Tools → Snapshot Diff Compare**, CLI `diff`):
  - Compare any two saved JSON exports (or live **Current Scan** vs. a baseline file) to inspect **Added**, **Removed**, **IP/MAC Changed**, and **Port Diffs**, with duplicate-MAC safety and CSV/JSON export.
- **Automatic Scanning (Startup & Network Switch)** (**Options… → General**):
  - **Scan automatically when ProbeWire starts or switches networks**, with an indented **Only scan saved or named networks** sub-option so trusted sites auto-scan while unfamiliar cafe/hotel Wi-Fi stays quiet.

- **Native Windows System Tray** (`internal/tray`, zero extra dependencies):
  - Live Watch tooltip, left/double-click restore, right-click menu (**Start/Stop Watch**, **Run Scan Now**, **Host Diagnostic…**, **Wi-Fi Analyzer**, **Actions Enabled**, **Corner Popups**, **Alert Sound**, **Snooze Alerts (1h)**, **Events**, **Options…**, **Exit ProbeWire**), and optional **Minimize to System Tray on close (`×`)**.
  - **Double-click any Desktop Corner Popup** to restore & focus the main window immediately.
- **Background Guard (Zero-Driver Sensors Independent of Watch)** (`internal/bgwatch`, CLI `guard`):
  - **Passive Multicast (`mDNS / SSDP`)**, **Known-Host Heartbeat** (`SendARP` + ICMP on important/tagged hosts only), and **OS Network-Change Hook** (`NotifyIpInterfaceChange`) trigger **Event Actions** directly without running full `/24` Watch sweeps.

- **Automated Event Actions** (**Options → Event Actions**, CLI `watch` & `action-test`):
  - **Desktop Corner Popup (Tray-Ready)**: native topmost, non-focus-stealing Win32 popup styled with ProbeWire's **Dark / Light** theme at any selectable screen corner (`Bottom-Right`, `Bottom-Left`, `Top-Right`, `Top-Left`), auto-dismiss & click-to-dismiss, vertical stacking — works even when minimized/in tray
  - **Ignore Rules & Per-Host Rules (Known Hosts)**: silence randomized/private MACs, noisy device types (`mobile`, `media`, `iot`), or MAC/IP/range/CIDR/`name:`/`vendor:`/`group:` rules; plus simple **Inherit / Mute / Custom** per-host overrides (`MUTE` / `RULE` row badges) that override global ignores
  - Native Windows **Sound Alert** chimes (`MessageBeep`), **HTTP Webhooks** (*Generic JSON*, *Discord*, *Slack*, *ntfy.sh* + optional auth token), and **silent Custom Scripts** (`CREATE_NO_WINDOW`) triggered on Watch Mode events (`NEW_HOST`, `HOST_OFFLINE`, `MAC_CHANGED`, `DUP_MAC`, etc.) with live Test buttons and delivery log.

- **Native Windows WLAN Analyzer (`wlanapi.dll`)**:
  - Zero-driver Wi-Fi survey: SSID (including hidden), BSSID + vendor (59k OUI DB), RSSI dBm & %, **2.4 / 5 / 6 GHz**, channel & width (`20–320 MHz`), **Wi-Fi 4 / 5 / 6 / 6E / 7**, WPA2/WPA3/Enterprise, BSS Load utilization %
  - **Channel Congestion & Best-Channel Advisor** (with 2.4 GHz overlap weighting), live **RSSI sparkline**, **Roaming Log** (BSSID switches), **CSV export**, and a transparent **Windows 11 Location privacy notice** explaining *why* Windows gates BSSID scans (100% local, zero GPS, LAN tools unaffected)

- **Zero-driver Windows LAN engine** (`iphlpapi.dll`):
  - Native `IcmpSendEcho` ping sweep (RTT + TTL OS hinting + retry backoff)
  - Native `SendARP` + `GetIpNetTable` Layer-2 resolution
  - **Two-phase scalable scanning** up to `/16` — CIDRs, IP ranges (`192.168.1.1-50`), multi-target lists & exclude lists
  - **Deterministic reliability**: timeout-only TCP port retries and double-burst multicast
- **Multi-protocol discovery & fingerprinting**:
  - **mDNS / DNS-SD** (`224.0.0.251:5353`), **SSDP / UPnP** (`239.255.255.250:1900` + XML metadata), **NetBIOS** (`UDP 137`), Reverse DNS (**PTR**)
  - **Banner & cert probes**: HTTP/HTTPS `<title>` & `Server`, TLS certificate Subject/Issuer, SSH banner, RTSP server
  - Embedded **59,220-entry IEEE OUI database** (`MA-L /24`, `MA-M /28`, `MA-S /36`, updatable online from Settings)
  - **Randomized/Private MAC** detection, **Duplicate-MAC** conflict detection, confidence-scored device classification
- **Continuous Watch Mode & Change Events**:
  - Non-overlapping timed sweeps (`15s` – `10m` or custom seconds) with live countdown
  - **Hysteresis / grace cycles** (`MISS 1/N` before `OFFLINE`) to avoid Wi-Fi sleep flapping
  - **Wireshark-style full-row semantic highlighting** for `NEW`, `CHANGED`, `MISS`, and `OFFLINE`
  - Duplicate-MAC safe tracking (no false `IP_CHANGED` ping-pong)
  - Dedicated **Events** log with unread badge, filters, Mark Read, Clear & CSV/JSON export
- **Host Diagnostic Window (`Diag`)**:
  - Floating draggable GUI ping + **Layer-2 ARP** + **TCP port** reliability monitor
  - Works on **any IP or hostname — including offline / non-existing IPs** while waiting for a device to connect
  - Live Verdict, Reliability %, Loss %, Min/Avg/Max RTT, **Jitter**, Max Outage / Flaps, SVG latency sparkline, and `came_online` / `went_offline` alerts
- **Classic Resolution-Aware Desktop UI**:
  - Neutral **Dark** and **Light** themes (signature blue `P` + white/dark `W` logos)
  - Scales smoothly from full HD down to half-screen (`min 620×480`)
  - **Fixed-height Operations Strip** (zero layout jump during scans)
  - Inline **Color grouping** column (8 swatches + **Group by Color** toggle) and inline **manual Type editor** (`Auto-detect` + presets + custom types)
- **Complete Desktop Options (`Ctrl+,`), Network Profiles & Portable Fingerprints**:
  - Dedicated two-pane **Options…** window (`General`, `Scanning`, `Monitoring`, `Network Profiles`, `Network Fingerprints`, `Persistence & Data`, `OUI Database`)
  - **Portable Network Fingerprints** (`probewire-fingerprints.json` beside the `.exe`): identifies networks by Gateway IP + MAC + CIDR (+ SSID), remembers device remarks, colors, types & site notes, and lets you name, **Keep**, or **Discard** networks
  - **Auto-appearing Watch Reliability** (`Rel.` column) revealed automatically after enough Watch sweeps (default `5` runs)
  - **IP Conflict Detector & Safe Remediation**: active multi-sample `SendARP` + ICMP TTL check, **Windows Event ID `4199`** lookup, live conflict detection in `Diag`, **Renew DHCP Lease**, and **Open Gateway Admin**
  - **Multi-select `Filters ▾` popover** for `State`, `Type`, `Vendor`, `Name`, and `Color`
  - **Clean default start** (`PersistResults` & `PersistEvents` **off by default**), or opt in to cross-run persistence **isolated per Network Profile**, plus **Backup Export / Import JSON**
- **Built-in Utilities**: Ping, Wake-on-LAN (magic packet), offline IEEE OUI lookup, IPv4 subnet calculator, plus one-click `Web`, `RDP`, `SMB`, and `SSH` launchers

---

## Quick Start

### Option 1: Download Prebuilt Windows Portable ZIP
Grab **`probewire-v1.1.1-windows-amd64.zip`** (and optional `SHA256SUMS.txt`) from the [GitHub Releases](https://github.com/limbo666/ProbeWire/releases) page, extract to any folder, and run `probewire.exe` directly — no installer required. Keeping `probewire.exe` and `probewire-cli.exe` in the same folder lets both share your portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

> *Verify checksum:* `Get-FileHash .\probewire-v1.1.1-windows-amd64.zip -Algorithm SHA256`  
> *Note:* Unsigned open-source builds may show a one-time Windows SmartScreen prompt on first launch (click **More info → Run anyway**), or build directly from source below.

### Option 2: Build from Source (Windows)
Requirements: **Go 1.26+**, **Node.js LTS**, and **Wails CLI v2**.

```powershell
git clone https://github.com/limbo666/ProbeWire.git
cd ProbeWire

# Build CLI only (dist\probewire-cli.exe)
.\scripts\build-cli.ps1

# Build GUI only (dist\probewire.exe)
.\scripts\build-gui.ps1

# Build both release binaries
.\scripts\build-release.ps1
```

---

## How-To Guide (Quick Walkthrough)

For the full walkthrough, see [**docs/USER_GUIDE.md**](docs/USER_GUIDE.md).

### 1. Run a Single LAN Scan
1. Launch `probewire.exe` — your active physical adapter (Ethernet or Wi-Fi) and subnet CIDR are auto-selected.
2. Choose a scan **Profile**: `Quick` (~4s ICMP+ARP), `Standard` (~15s balanced + retries + mDNS/SSDP/NetBIOS/banners), or `Deep` (full `SendARP` + Top 50 ports + 2 retries).
3. Click **Scan** — hosts stream live into the table during Phase 1 and enrich in place during Phase 2.

### 2. Monitor Changes Continuously (`Watch`)
1. Pick an interval next to **Watch** (`15s`, `30s`, `60s`, `2m`, `5m`, `10m`).
2. Click **Watch**. Cycle #1 locks the initial baseline; subsequent cycles highlight entire rows when devices are **`NEW`**, **`CHANGED`**, **`MISS 1/N`**, or **`OFFLINE`**.
3. Open **Events** to review the timestamped diff log, filter by event type, or export CSV/JSON.
4. Click **Set Baseline** anytime to accept the current state as known.

### 3. Test a Specific or Offline Host (`Diag`)
1. Click **Diag** in the command bar (or right-click any host → **Host Diagnostic…**).
2. Enter **any** IPv4 or hostname — even an IP that is currently offline and waiting to be plugged in.
3. Optionally enable **ARP** (detects devices blocking ICMP) and enter a **TCP Port** (e.g. `80`), then click **Start**.
4. Watch live Reliability %, Jitter, RTT sparkline, and get notified the instant the host transitions `came_online` or `went_offline`.

### 4. Organize with Colors, Types & Network Profiles
- **Color Tag:** Click the swatch in the **Color** column (or right-click a row) to assign one of 8 colors; check **Group by Color** to cluster rows by color.
- **Manual Type Edit:** Click any cell in the **Type** column to override it with a built-in or custom label (e.g. `ups`, `voip`, `plc`) or revert to **Auto-detect**.
- **Multi-Site Profiles:** Press **`Ctrl+,`** (or click **Options…**) → **Network Profiles** to save separate profiles (e.g. `Home LAN`, `Office`) so targets, aliases, color tags, and optional saved baselines never collide.

---

## CLI Reference (`probewire-cli.exe`)

```powershell
# Version & loaded IEEE OUI count
.\probewire-cli.exe version

# Native Windows Wi-Fi Analyzer
.\probewire-cli.exe wifi scan
.\probewire-cli.exe wifi status
.\probewire-cli.exe wifi channels --band 2.4

# List active local network adapters & current network fingerprint
.\probewire-cli.exe adapters
.\probewire-cli.exe fingerprint

# Query read-only SNMP v1/v2c inventory (switches, routers, printers, NAS, UPS)
.\dist\probewire-cli.exe snmp 192.168.1.1 --community public --interfaces
.\dist\probewire-cli.exe snmp 192.168.1.50 --format json

# Build logical network topology (ASCII tree, Graphviz DOT, or JSON)
.\dist\probewire-cli.exe topology --from scan.json
.\dist\probewire-cli.exe topology --profile quick --format dot --out lan.dot
.\dist\probewire-cli.exe topology --from scan.json --format json --out lan-map.json

# Compare two saved JSON scan exports
.\dist\probewire-cli.exe diff old-scan.json new-scan.json
.\dist\probewire-cli.exe diff old-scan.json new-scan.json --format csv --out diff.csv

# Active IP conflict check (+ Windows Event Log ID 4199)
.\probewire-cli.exe conflict 192.168.1.1 --samples 5 --win-events

# Scan subnet (table / json / csv)
.\probewire-cli.exe scan --profile standard
.\probewire-cli.exe scan --targets "192.168.1.1-50, 192.168.1.100" --exclude "192.168.1.10"
.\probewire-cli.exe scan --profile deep --port-preset iot --type camera
.\probewire-cli.exe scan --profile standard --format json --out scan.json

# Continuous watch mode (prints change events live & optional automated actions)
.\dist\probewire-cli.exe watch --profile standard --interval 30 --grace 2
.\dist\probewire-cli.exe watch --profile standard --interval 30 --popup --sound --ignore-private --ignore-types "mobile,media" --host-rule "6C:3B:6B:E1:08:18=HOST_OFFLINE,MAC_CHANGED:popup,sound"
.\dist\probewire-cli.exe watch --profile standard --interval 30 --webhook "https://ntfy.sh/my-lan" --webhook-format ntfy
.\dist\probewire-cli.exe action-test --popup --sound --webhook "https://ntfy.sh/my-lan" --webhook-format ntfy

# Targeted host diagnostic (works on offline/non-existing IPs)
.\probewire-cli.exe diag 192.168.1.1 --count 10 --interval 500 --arp=true --port 80
.\probewire-cli.exe diag 192.168.1.249 --count 0 --interval 1000 --arp=true

# Quick utilities
.\probewire-cli.exe ping 192.168.1.1 --count 4
.\probewire-cli.exe wol AA:BB:CC:DD:EE:FF --broadcast 255.255.255.255 --port 9
.\probewire-cli.exe oui 6C:3B:6B:E1:08:18
.\probewire-cli.exe subnet 192.168.1.0/24
```

---

## Project Structure

```text
ProbeWire/
├── main.go                  # Wails desktop entry point
├── app.go                   # Backend bindings exposed to the GUI
├── wails.json               # Wails packaging & app metadata
├── cmd/cli/main.go          # Headless CLI (shares core engine)
├── internal/
│   ├── core/                # Shared Engine facade
│   ├── models/              # Host, Profile, Monitor, Event, Diag structs
│   ├── netinfo/             # Windows adapter & default gateway discovery
│   │   ├── discovery/
│   │   ├── lan/         # Two-phase scanner, ICMP, SendARP, TCP, target parser
│   │   ├── probe/       # mDNS, SSDP/UPnP, NetBIOS, HTTP/TLS/SSH/RTSP banners
│   │   └── wlan/        # Native Windows wlanapi.dll survey, IE parser & channel advisor
│   ├── fingerprint/     # Embedded 59k IEEE OUI DB & device classifier
│   ├── monitor/         # Continuous watch tracker, hysteresis, reliability & diff events
│   ├── bgwatch/         # Background Guard (passive mDNS/SSDP, heartbeat, net-change hook)
│   ├── actions/         # Automated Event Actions (Corner Popup, Sound, Webhook, Script, Rules)
│   ├── diff/            # Snapshot Diff Compare (JSON/CSV export, duplicate-MAC safe)
│   ├── topology/        # Logical Network Topology graph builder (ASCII/DOT/JSON)
│   ├── snmp/            # Pure-Go read-only SNMP v1/v2c MIB-2 / Printer-MIB / ifTable reader
│   ├── diag/            # Host reliability diagnostic runner (+ live conflict detection)
│   ├── conflict/        # Active multi-sample IP conflict probe & Event ID 4199 reader
│   ├── netfp/           # Portable network fingerprinting & saved remarks store
│   ├── store/           # Network Profiles, annotations & opt-in persistence
│   ├── tray/            # Native Win32 Shell_NotifyIconW system tray & context menu
│   ├── autostart/       # Per-user HKCU Run (--tray) startup helper
│   ├── winbounds/       # Multi-monitor window position/size memory
│   ├── executil/        # CREATE_NO_WINDOW helper for silent subprocess execution
│   ├── utilities/       # Wake-on-LAN, multi-ping, subnet calculator
│   └── export/          # CSV & JSON exporters
├── frontend/            # Classic responsive desktop UI (Vite, Dark/Light)
├── assets/              # Logo & README screenshots
├── docs/                # USER_GUIDE.md & RELEASE_NOTES.md
├── scripts/                 # Local Windows build scripts
└── .github/workflows/       # Automated tag-based Windows release workflow
```

---

## Roadmap

- **v0.1.0** — Core LAN discovery (ARP, ICMP, TCP, rDNS, OUI), dark GUI, CLI, CSV/JSON export
- **v0.2.0** — Classic desktop UI, embedded 59k IEEE OUI DB, mDNS/SSDP/NetBIOS/banners, live row streaming
- **v0.3.0** — Continuous Watch mode, hysteresis, Events log, leveled menu, responsive layout, Host Diagnostic window
- **v0.4.0** — Color grouping, manual inline Type editor, Network Profiles, opt-in cross-run persistence, Options window (`Ctrl+,`), IP conflict detector, portable Network Fingerprints, Watch Reliability, new `PW` branding
- **v0.5.0** — Native Windows **WLAN Analyzer** (`wlanapi.dll`: 2.4 / 5 / 6 GHz channels, RSSI sparkline, congestion & overlap chart, best-channel advisor, roaming log, CSV export, CLI `wifi` subcommands)
- **v0.6.0** — **Automated Event Actions** (Popup / Sound / Webhook / silent Script on Watch events, Ignore Rules, Per-Host Rules for known hosts, `action-test`), Quick Edit Device dialog, reliable double-click IP/Name actions
- **v0.7.0** — **Native Windows System Tray** (zero-dep `Shell_NotifyIconW`, live tooltip, quick mute/snooze/toggle context menu, opt-in minimize-to-tray, double-click corner popup to focus)
- **v0.8.0** — **Snapshot Diff Compare** (`internal/diff`, **Tools** card, CLI `diff`, CSV/JSON export) & **Automatic Scanning** on startup / known network switch
- **v0.8.1** — **Single-Instance Lock & Focus Existing Window** (GUI restores & focuses from background/minimized/tray; duplicate `--tray` stays silent)
- **v0.8.2** — **Events Unread Indicators** (amber dot, stripe, `UNREAD` badge, `Unread only` filter, per-event toggle) & **Saved Snapshot Mode / Live Report Age** (clear amber `SAVED` frame & banner + status-bar report age for all reports)
- **v0.8.3** — **Background Guard Event Tracking Fix** (records passive/heartbeat/net-change events into `monitor.Tracker` for IDs, unread badges, tray dots & export; updated Events empty state)
- **v0.9.0** — **Interactive Network Topology View** (`internal/topology`, pure-SVG pan/zoom map, color modes, detail drawer, SVG/DOT/JSON export, CLI `topology`) & on-demand **Refresh Host Status Now**
- **v0.9.1** — **Zero-Driver Device Name Discovery Pack** (Direct Gateway DNS `PTR`, expanded mDNS for phones/TVs/UPS, WS-Discovery ONVIF, LLMNR fallback, sticky observed-name memory)
- **v1.0.0** — **Universal Read-Only SNMP v1/v2c Inventory** (`internal/snmp`, *show only if applicable* Inspector tab & context action, **Tools → SNMP Query**, CLI `snmp`) + customizable Right-Click Menu Items
- **v1.0.1** — **Adaptive Multi-IP Adapter & Supernet Selection** (unique `Name|IP` selector, `/23` & supernet range accuracy, metric-sorted subnet gateway matching, per-IP target memory & **`Subnets`** popover)
- **v1.1.0** — **Real Connection Discovery & Honest Topology** (honest **`LAN Segment`** bus, solid verified/pinned vs. dashed logical links, live **`SELF → Wi-Fi AP BSSID`**, pure-Go **SNMP `Bridge-MIB` + `LLDP-MIB`** port discovery, manual **`Connected To / Port`** pinning)
- **v1.1.1** — **Network Auto-Switch Isolation Fix**, **Persistent Details Pane On/Off Toggle**, & **Unique Semantic Badge Colors** (`DUP MAC` purple, `DUP IP` red, etc.)

---

## License

Licensed under the **Apache License 2.0** — see [LICENSE](LICENSE).

Copyright © 2026 **Nikos Georgousis** — *Hand Water Pump* · [github.com/limbo666/ProbeWire](https://github.com/limbo666/ProbeWire)

# Changelog

All notable changes to **probewire** will be documented in this file.

## [0.8.0] - 2026-12-25
### Added
- **Snapshot Diff Compare** (`internal/diff`, **Tools → Snapshot Diff Compare**, CLI `diff`):
  - Compare any two saved ProbeWire JSON exports (supports both full `ScanSummary` and raw `[]Host` arrays) — or compare the **Current Scan** directly against a saved baseline JSON.
  - Reports **ADDED**, **REMOVED**, **CHANGED** (IP/MAC shift, opened/closed TCP ports, name/type changes), and **UNCHANGED** hosts with duplicate-MAC-safe keying (`ip:<IP>` when shared across multiple IPs).
  - Filter by status (`Changes only`, `Added`, `Removed`, `Changed`, `Include unchanged`), inline **`?`** help popover, and **Export CSV / JSON**.
  - **CLI:** `probewire-cli diff <old.json> <new.json> [--format table|json|csv] [--all] [--out file]`.
- **Automatic Scanning on Startup & Network Switch:** grouped into a self-explanatory **Automatic Scanning** box in **Options… → General** (*Scan automatically when ProbeWire starts or switches networks*, with an indented *Only scan saved or named networks* sub-option that disables automatically when turned off). Automatically triggers when **Background Guard** detects a switch to a different known/named network fingerprint (refreshing adapters/targets first, skipping unknown Wi-Fi when restricted).
- **Portable ZIP Release Packaging & SHA-256 Checksums:** `.github/workflows/release.yml` now runs `go test ./internal/...`, bundles `probewire.exe`, `probewire-cli.exe`, `README.md`, `LICENSE`, `CHANGELOG.md`, and `docs/USER_GUIDE.md` into `probewire-v<ver>-windows-amd64.zip`, generates `SHA256SUMS.txt`, and publishes highlighted release notes from `docs/RELEASE_NOTES.md`.
- **Documentation & Screenshots:** refreshed `README.md` with four `v0.8.0` screenshots (Watch Monitor, Wi-Fi Analyzer, Tools Snapshot Diff Compare, and Options General) and updated `docs/USER_GUIDE.md`.

## [0.7.0] - 2026-12-25
### Added
- **Native Windows System Tray** (`internal/tray`, zero extra deps via `shell32.dll!Shell_NotifyIconW`):
  - Uses ProbeWire's embedded `PW` icon with a live **dynamic status dot** (**green** = Watching / Background Guard active, **red** = unread alerts, **grey** = Muted / Snoozed) and hover tooltip summarizing Watch status.
  - **`Start with Windows` (`--tray`)** opt-in toggle (`internal/autostart`, per-user `HKCU\...\Run`, no Admin required) in **Options → General**, tray menu, and CLI (`probewire-cli autostart [status|on|off]`), plus `--tray` launch flag.
  - **`Scan automatically on startup`** opt-in setting in **Options → General** with **`Known networks only`** guard (auto-scans saved/kept networks so you never open to an empty list, while staying quiet on unfamiliar Wi-Fi).
  - **Selectable & Reorderable Monitor Columns** (`Columns ▾` button, right-click any column header, or **drag-and-drop column headers** directly in the table), persisted across runs in `AppSettings`.
  - **Multi-Monitor Window Memory** (`internal/winbounds`): remembers position, size, and maximized state for the **Main Window** (verified against attached monitors via `MonitorFromRect` so disconnected displays never strand the window off-screen; supports negative coordinates) and the resizable **Host Diagnostic** window.
  - Left-click / double-click restores & focuses ProbeWire; right-click opens the compact context menu (**Open ProbeWire**, **Start/Stop Watch**, **Run Scan Now**, **Host Diagnostic…**, **Wi-Fi Analyzer**, **✓ Actions Enabled**, **✓ Corner Popups**, **✓ Alert Sound**, **Snooze Alerts (1 hour)**, **Events (N unread)**, **Options…**, **Exit ProbeWire**).
  - **Double-click Corner Popup** restores & focuses the main ProbeWire window (`CS_DBLCLKS`, `SetPopupFocusHook`); single left-click / right-click dismisses.
  - **Options → General (`When Closing Window (×)`):** choose **Ask every time** *(default — opens a themed dialog with **Minimize to Tray**, **Exit**, **Cancel**, and **Remember my choice**)*, **Minimize to System Tray**, or **Exit ProbeWire**.
- **Background Guard (Zero-Driver Sensors Independent of Full Watch)** (`internal/bgwatch`, **Options → Event Actions**, CLI `guard`):
  - **Passive Multicast Listener (`mDNS / SSDP`)** — zero scan traffic; catches announcing devices immediately with a 5-min dedup cooldown.
  - **Known-Host Heartbeat** — lightweight `SendARP` + ICMP probe (`5–120s`, default `10s`, 2-miss hysteresis) targeting only your gateway, servers, cameras, NAS, and tagged/ruled hosts.
  - **OS Network-Change Hook** (`iphlpapi.dll!NotifyIpInterfaceChange`) — instant push event (`NET_CHANGED`) when this PC switches Wi-Fi, subnet, or gateway, automatically refreshing the active Network Fingerprint.
  - Status strip shows a clickable **`Guard: Passive+HB+Net`** pill when active; full **Watch Mode** remains available for deep periodic subnet & port sweeps.

## [0.6.0] - 2026-12-25
### Added
- **Automated Event Actions** (`internal/actions`, **Options → Event Actions**, CLI `watch` flags & `action-test`):
  - React automatically when **Watch Mode** detects matching events (`NEW_HOST`, `HOST_OFFLINE`, `HOST_ONLINE`, `IP_CHANGED`, `MAC_CHANGED`, `PORT_OPENED`, `PORT_CLOSED`, `DUP_MAC`; `BASELINE` always skipped).
  - **Desktop Corner Popup (Tray-Ready)** (`popup_windows.go`): native topmost, non-activating Win32 popup styled with ProbeWire's exact **Dark / Light** theme and severity accent bar, selectable screen corner (**Bottom-Right**, **Bottom-Left**, **Top-Right**, **Top-Left**), configurable auto-dismiss (`2–60s`), click-to-dismiss, vertical stacking, and full taskbar-aware work-area positioning — works even when ProbeWire is minimized or hidden in the future system tray.
  - **Ignore Rules (Quiet Noisy / Sleeping Devices):** toggle **Ignore randomized/private MACs**, ignore by device type (`mobile`, `media`, `iot`, `unknown`, `pc`, `vm`), or add per-line host rules (exact MAC, IP, IPv4 range, CIDR, `name:`, `vendor:`, `group:`, `# comments`), plus **right-click host → Mute/Unmute Actions for Host**.
  - **Per-Host Action Rules (Known Hosts):** right-click any host (or click **Action Rule…** inside Edit Device) to pick **Inherit**, **Mute**, or **Custom** (overrides global ignore toggles — e.g. ignore all `mobile` except one VIP phone — with optional event & channel overrides), tagged `MUTE` / `RULE` in the table, managed in **Options → Event Actions**, and available on CLI via `--host-rule`.
  - **Native Sound Alert** (`user32.dll!MessageBeep` — distinct info/warn/alert chimes, zero console flash).
  - **HTTP Webhook** (`POST`, 6s timeout) supporting **Generic JSON**, **Discord**, **Slack**, and **ntfy.sh** formats plus optional Bearer / `X-ProbeWire-Token` auth secret.
  - **Silent Custom Script / Command** (`CREATE_NO_WINDOW`, 15s timeout) with newline-sanitized placeholders (`{event}`, `{severity}`, `{ip}`, `{mac}`, `{name}`, `{vendor}`, `{details}`, `{cycle}`).
  - **Test Sound / Webhook / Script** buttons, **Recent Action Log** (last 50 deliveries), and a subtle **`Actions: ...`** pill in the Monitor status strip when enabled.
  - **CLI:** `probewire-cli watch --sound --webhook <URL> --webhook-format <fmt> --webhook-token <secret> --script <cmd> --on-events "..."` and standalone `probewire-cli action-test`.
- **Quick Edit Device Dialog**: double-clicking any host's **Name / Title** cell opens a small themed dialog to edit Alias, Group, Device Type (Auto-detect/presets/custom), Color Tag, and Notes (`Enter` / `Ctrl+Enter` to save).

### Fixed
- **Reliable double-click on Monitor rows**: replaced full `tbody.innerHTML` rebuild on row click with in-place `.selected` toggling so native `dblclick` always fires on both **IP Address** (opens most probable web port) and **Name / Title** (opens Edit Device dialog).
- **`About` header button**: updated tab selectors in `main.js` to `.app-header .tab[data-tab]` so `About` opens and highlights properly after the top-down header refactor.

## [0.5.0] - 2026-12-25
### Added
- **Native Windows WLAN Analyzer** (`internal/discovery/wlan`, **OPERATE → Wi-Fi**, CLI `wifi`):
  - Direct `wlanapi.dll` integration (zero drivers): enumerates Wi-Fi adapters, active connection health (SSID, BSSID, vendor, band, channel, width, RSSI dBm, signal %, Rx/Tx Mbps, security), and full nearby BSS list.
  - Raw **802.11 Information Element parser** (`ie_parse.go`): extracts channel width (`20/40/80/160/320 MHz`), Wi-Fi generation (`Wi-Fi 4 / 5 / 6 / 6E / 7`), WPA2/WPA3/Enterprise security, and BSS Load (`stationCount` & `channelUtilPct`).
  - **Channel Congestion & Best-Channel Advisor** across **2.4 / 5 / 6 GHz** (accounts for 2.4 GHz channel overlap & signal weighting).
  - **Auto-Refresh**, live **RSSI sparkline**, **Roaming Log** (BSSID switches), **CSV export**, and a calm, transparent **Windows 11 Location privacy notice** explaining *why* Windows gates BSSID scans (100% local, zero GPS, LAN tools unaffected) with one-click **`Open Location Settings`** (`ms-settings:privacy-location`).
  - **CLI commands:** `probewire-cli wifi [scan|status|channels] [--active=true] [--band 2.4|5|6] [--format table|json]`.
- **Top-Down Navigation & Shaded Control Groups**:
  - Restructured header into **Global → Context → Content** (`PW ProbeWire` + `Monitor` / `Wi-Fi` / `Events` / `Tools` + global `Diag` / `Options…` / `Light` / `About`).
  - Moved LAN controls directly inside **Monitor**, grouped into subtle shaded **`TARGET`**, **`SCAN`** (`Depth` + `Scan` + `Watch` + `Export`), and **`SITE`** (`Default (Temp)`) islands; added a pulsing live Watch dot on the `Monitor` tab when running in the background.
- **Inline `?` Help Popovers**: reusable click-to-open `?` explanation popovers beside `TARGET`, `Depth` (Quick/Standard/Deep/Custom table), `Scan / Watch`, `SITE`, `Group by Color`, Wi-Fi `Auto`, `Channel Congestion`, and `IP Conflict Detector`.
- **Double-Click IP → Default Browser**: opens the host's most probable web admin port (`8006`, `8123`, `5001`, `5000`, `8443`, `9443`, `8080`, `8081`, `8000`, `3000`, `81`, `80`, `443`).

### Fixed
- **Full Wi-Fi radio sweep completion** (`wlan_windows.go`): listens for Windows' `wlan_notification_acm_scan_complete` notification (up to 4.5s) instead of a fixed 1.1s sleep, fixing partial mid-sweep BSS lists on Realtek/Intel adapters.
- **Accurate 2.4 GHz channel width** (`ie_parse.go`): reads operating width from Operation IEs (`61`, `192`, `255/106`) rather than capability flags, clamps `2.4 GHz` max width to `40 MHz`, and keeps an isolated connected AP recommended on standard channels.
- **Eliminated flashing console windows** (`internal/executil`): added `HideWindow: true` + `CREATE_NO_WINDOW` to background `netsh`, `wevtutil`, `ipconfig`, and `cmd /c start` calls.
- **OUI double-count fix** (`internal/fingerprint/oui.go`): `OUICount()` counts unique keys across embedded + custom overlays (`59,220` instead of `118,440`).
- **Build scripts & single `dist\` output**: added `$LASTEXITCODE` checks in `scripts/build-cli.ps1` and `scripts/build-gui.ps1`, removed stale `build\bin\probewire.exe` staging output, updated CLI usage header to `v0.5.0`, and fixed `.ch-bar-row` label wrapping (`Ch 11 ★`).

## [0.4.0] - 2026-12-25
### Added
- **New spotless blue/white `PW` logo** across the entire app (dedicated dark-mode and light-mode transparent marks preserving the blue `P`, plus `assets/logo.png`, `build/appicon.png`, and multi-res `build/windows/icon.ico`).
- **Portable Network Fingerprints** (`internal/netfp`, **Options → Network Fingerprints**):
  - Deterministic ID (`fp-xxxxxxxx`) computed from Gateway IP + Gateway MAC + CIDR + optional Wi-Fi SSID.
  - Stored directly beside the executable (`probewire-fingerprints.json`, portable across PCs/USB).
  - Auto-match on scan to recall saved aliases, remarks, groups, colors, and type overrides; supports naming, site remarks, `Keep`/`Unkeep`, `Discard`, `Clear Unkept`, `Discard All`, status-bar badge, and CLI `fingerprint`.
- **IP Conflict Detection & Safe Remediation** (`internal/conflict`, **Tools**, right-click menu, **Host Diagnostic**, CLI `conflict`):
  - Multi-sample active `SendARP` + ICMP TTL stack flip detection (zero packet spoofing).
  - Windows System Event Log check (**Event ID `4199`** duplicate IPv4 records).
  - Live `IP CONFLICT` detection inside **Host Diagnostic** + safe one-click **Renew DHCP Lease** (`ipconfig /renew`) and **Open Gateway Admin**.
- **Auto-Appearing Watch Reliability Indicator**: tracks per-host seen/total Watch sweeps and automatically reveals the sortable, color-coded **`Rel.`** column once `Reliability Min Runs` (default `5`, configurable `3–50`) is reached; also shown in Inspector and CSV export.
- **Color Grouping Column** immediately after `State` (8 swatches, inline picker, right-click row, Inspector selector, **Group by Color** toggle) and **inline manual `Type` editing** (`Auto-detect` + 13 presets + custom types).
- **Multi-select `Filters ▾` popover** with live counts and mini search for `State`, `Type`, `Vendor`, `Name`, and `Color`.
- **Dedicated Two-Pane `Options…` Window (`Ctrl+,`)** (`General`, `Scanning`, `Monitoring`, `Network Profiles`, `Network Fingerprints`, `Persistence & Data`, `OUI Database`) with **opt-in cross-run persistence** and **Backup Export/Import JSON**.
- **Host Diagnostic Window** (floating, draggable, continuous/counted ICMP + Layer-2 ARP + TCP check with reliability %, jitter, sparkline, and `came_online` / `went_offline` alerts for any IP — including offline/non-existing hosts).
- **Zero-jump Operations Strip**, **full-row Watch highlights**, **resolution-aware responsive layout** (`min 620×480`), updated [README.md](README.md) with screenshot, and full [docs/USER_GUIDE.md](docs/USER_GUIDE.md).

## [0.3.0] - 2026-12-25
### Added
- **Continuous Network Monitoring & Change Detection** (`internal/monitor`, GUI **Watch** mode, CLI `watch`):
  - Non-overlapping timed sweep loop with live countdown (`15s` / `30s` / `60s` / `2m` / `5m` / `10m` or custom seconds).
  - **Hysteresis / offline grace cycles** (`MISSING 1/N` before `OFFLINE`) to avoid Wi-Fi sleep flapping.
  - Detects `NEW_HOST`, `HOST_ONLINE`, `HOST_MISSING`, `HOST_OFFLINE`, `IP_CHANGED`, `MAC_CHANGED`, `PORT_OPENED`, `PORT_CLOSED`, and `DUP_MAC`.
  - **Lock / Reset Baseline** control to mark the current network as known state.
  - Dedicated **Events** view with filters, unread badge, Mark Read, Clear, and CSV/JSON export, plus extensible `ActionHook` for future automated actions on new/lost devices.
- **Leveled Navigation Hierarchy:** clear visual grouping into **OPERATE** (`Monitor`, `Events`), **UTILITIES** (`Tools`), **SETUP** (`Configure` → `Scan Profile`, `Monitor Rules`, `Application`), and **About**.

## [0.2.0] - 2026-12-25
### Added
- Embedded **59,220-entry IEEE OUI database** (MA-L / MA-M / MA-S longest-prefix match, ~612 KB gzipped) plus online `Update OUI Database` action.
- **Two-phase scalable engine** supporting CIDRs up to `/16`, IP ranges (`192.168.1.1-50`), multi-target lists, exclusions, retries, and `Alive-only SendARP` mode.
- **Targeted multi-protocol discovery & fingerprinting** (zero extra drivers):
  - mDNS / DNS-SD (`224.0.0.251:5353`) and SSDP / UPnP (`239.255.255.250:1900` + XML metadata) running in parallel with Phase 1.
  - NetBIOS Node Status (`UDP 137`) hostname/workgroup resolution.
  - HTTP/HTTPS `<title>` & `Server`, TLS cert CN/Issuer, SSH banner, and RTSP server banner probing.
  - ICMP TTL capture & OS hint, **duplicate-MAC conflict detection**, and confidence-scored device classification with human-readable reasons.
- **Scan Profiles** (`Quick`, `Standard`, `Deep`, `Custom`), **Port Presets** (`None`, `Quick`, `Web`, `Remote`, `IoT`, `Top 50`, `Custom`), and scan-time vendor/type filters.
- **Persistent local annotations** (alias, group, device-type override, notes) saved by MAC in `%AppData%\probewire\state.json` (or portable `probewire-data.json` beside the executable).
- **Built-in utilities** in both GUI and CLI: Ping latency test, Wake-on-LAN magic packet, offline IEEE MAC/OUI lookup, IPv4 subnet calculator, plus RDP/SMB/SSH quick launchers.
- **Classic desktop GUI redesign**: flat standardized Neutral Dark & Neutral Light themes, compact toolbar, tabbed workspace (`Devices`, `Scan Options`, `Tools`, `Settings`), high-density sortable zebra grid, right-click context menu, and tabbed host inspector (`Overview`, `Services`, `Ports`, `Notes`).

## [0.1.0] - 2026-12-25
### Added
- Initial project architecture: shared core engine powering both desktop GUI (`probewire.exe`) and headless CLI (`probewire-cli.exe`).
- Native Windows network adapter discovery (IP, subnet CIDR, gateway, MAC, interface type).
- Multi-method LAN discovery without extra drivers or admin rights:
  - Native Windows `IcmpSendEcho` ping sweep with exact RTT measurement.
  - Native Windows `SendARP` + ARP cache reader (`GetIpNetTable`) for accurate MAC discovery.
  - Fast optional TCP quick-port probe fallback (`22, 53, 80, 135, 139, 445, 443, 554, 1883, 3389, 8080, 8443, 9100`).
  - Reverse DNS (PTR) hostname resolution.
- Offline IEEE OUI vendor lookup with randomized/locally-administered MAC detection and initial device type heuristics.
- Dark-mode desktop GUI (Wails v2) with live scan progress, streaming host rows, search/filter, sorting, host inspector drawer, copy actions, and CSV/JSON export.
- Headless CLI (`adapters`, `scan`, `version`) with `table`, `json`, and `csv` output formats.

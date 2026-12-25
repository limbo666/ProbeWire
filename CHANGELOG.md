# Changelog

All notable changes to **probewire** will be documented in this file.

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

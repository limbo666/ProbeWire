# Changelog

All notable changes to **probewire** will be documented in this file.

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

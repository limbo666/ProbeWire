# Changelog

All notable changes to **probewire** will be documented in this file.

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

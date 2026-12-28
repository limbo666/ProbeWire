# ProbeWire v1.3.0 — Security Audit, Traceroute / DNS Benchmark & Printable HTML Report

Extract `probewire-v1.3.0-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.0

### 1. LAN Security & UPnP Port-Forward Audit (`Tools` & CLI `security`)
- **UPnP IGD Port-Forward Discovery:** pure-Go SSDP `M-SEARCH` + SOAP query enumerates active router port forwards (`GetExternalIPAddress`, `GetGenericPortMappingEntry`) with zero admin privileges.
- **Local Hygiene Score (`0–100`):** flags Telnet (`23`), FTP (`21`), VNC (`5900`/`5901`), RDP (`3389`), exposed camera/DVR streams (`554`, `34567`, `37777`), HTTP-only admin UIs, duplicate MACs, and active IP conflicts (skips `TEMP` parked hosts).

### 2. Zero-Admin Traceroute & DNS Benchmark (`Tools` & CLI `trace` / `dns`)
- **Traceroute:** native Windows `iphlpapi.dll` `IcmpSendEcho` with incrementing TTL (`1–40`), reverse DNS, and LAN/WAN hop tagging — zero raw sockets, zero admin, zero console popups.
- **DNS Benchmark:** compares A-record latency and answer consistency across your router/gateway, optional custom DNS, Cloudflare (`1.1.1.1`), Google (`8.8.8.8`), and Quad9 (`9.9.9.9`).

### 3. Standalone Printable HTML Audit Report (`Export ▾`, `Tools` & CLI `report`)
- Generates a single-file, XSS-escaped, print-ready (`@media print`) HTML report with KPI summary cards, multi-subnet breakdown, LAN Security & UPnP findings, full Hosts table, and recent Events.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.0-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

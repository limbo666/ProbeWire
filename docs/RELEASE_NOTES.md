# ProbeWire v1.0.0 — Portable Windows Release

Extract `probewire-v1.0.0-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required. Keeping both executables in the same folder lets them share portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

---

## Highlights in v1.0.0

- **Universal Read-Only SNMP v1/v2c Inventory** *(clean "show only if applicable" UI)*:
  - Pure-Go, zero-dependency client for managed switches, business routers, network printers, NAS, and UPS units (`sysName`, `sysDescr`, `sysUpTime`, `sysLocation`, `sysContact`, Printer-MIB **Page Count**, and **`ifTable` interfaces**).
  - Zero clutter on home networks: the Inspector **`SNMP`** tab stays hidden unless a device responds, and the right-click **`Query SNMP Info…`** item only shows for infra/printer/NAS/server devices (toggleable in Options).
  - On-demand **`Tools → SNMP Query`** panel + CLI `probewire-cli snmp <IP> [--community public] [--interfaces] [--format table|json]`.
- **Interactive Network Topology View** (`v0.9.0`–`v0.9.1`):
  - Pure-SVG logical hierarchy (**WAN → Gateway → Infra → Servers & NAS → Endpoints & IoT**) with pan, zoom, **Fit**, color modes, search highlight, detail drawer, responsive `Refreshing…` feedback, and **SVG / DOT / JSON** export (plus CLI `topology`).
- **Zero-Driver Device Name Discovery Pack** (`v0.9.1`):
  - Direct **Gateway DNS `PTR`** fallback (`gw-dns`), expanded **mDNS** (Apple/Android/TV/HomeKit/MQTT/NUT/UPS), **WS-Discovery** (`ONVIF`), **LLMNR** fallback, and **Sticky Observed-Name Memory** so sleeping phones stay labeled.
- **Customizable Right-Click Menu & On-Demand Host Testing**:
  - Pick which right-click items appear in **Options… → General** (**Show All** / **Minimal Preset**, auto-collapsing dividers).
  - Right-click → **`Refresh Host Status Now`**, plus live Monitor row updates during **`Diag`** and **`Check IP Conflict`**.
- **Core Platform Highlights:**
  - Zero-driver LAN scan (ICMP + `SendARP` + 59k IEEE OUI DB), Watch Mode + Events (with **unread dot/stripe/filter**), **Background Guard**, **Automated Event Actions** (Corner Popups, Sound, Webhooks, Scripts, Ignore & Per-Host Rules), **Native Windows System Tray**, **WLAN Analyzer (`wlanapi.dll`)**, **Snapshot Diff Compare**, **Single-Instance Lock**, **Saved Snapshot Banner & Report Age**, **Selectable/Reorderable Columns**, and **Multi-Monitor Window Memory**.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.0.0-windows-amd64.zip -Algorithm SHA256
  ```
- **Windows SmartScreen notice:** ProbeWire binaries are currently unsigned open-source builds; click **More info → Run anyway** on first launch, or build directly from source using `.\scripts\build-release.ps1`.

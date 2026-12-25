# ProbeWire v0.8.0 — Portable Windows Release

Extract `probewire-v0.8.0-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required. Keeping both executables in the same folder lets them share portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

---

## What's New in v0.8.0

- **Snapshot Diff Compare** (**Tools → Snapshot Diff Compare**, CLI `diff`):
  - Compare any two saved JSON scan exports (supports both full `ScanSummary` and raw `[]Host` arrays) — or compare the **Current Scan** live against a saved baseline file.
  - Highlights **Added**, **Removed**, **Changed** (IP/MAC shift, opened/closed TCP ports, name/type changes), and **Unchanged** hosts with duplicate-MAC-safe keying.
  - Filter results (`Changes only`, `Added`, `Removed`, `Changed`, `Include unchanged`) and **Export CSV / JSON**.
- **Automatic Scanning (Startup & Network Switch)**:
  - New self-explanatory **Automatic Scanning** group in **Options… (`Ctrl+,`) → General**:
    - *Scan automatically when ProbeWire starts or switches networks*
    - *Only scan saved or named networks* *(indented sub-option — skips unknown Wi-Fi like cafes or hotels; disabled when main toggle is off)*
  - Automatically refreshes adapters/targets and scans when **Background Guard** detects a switch to a different known/named network fingerprint.
- **Portable ZIP Packaging & SHA-256 Verification**:
  - Release assets are now bundled into a single unencrypted portable archive (`probewire-v0.8.0-windows-amd64.zip`) with `SHA256SUMS.txt`, documentation, and Apache 2.0 `LICENSE`.

---

## Key Program Highlights

- **Zero-Driver LAN Discovery & Fingerprinting** — Native Windows `IcmpSendEcho` + `SendARP` + `GetIpNetTable` + mDNS/SSDP/UPnP/NetBIOS/HTTP/TLS/SSH/RTSP probing up to `/16`, backed by an embedded **59,220-entry IEEE OUI database**.
- **Continuous Watch Mode & Change Events** — Non-overlapping sweeps with grace-cycle hysteresis (`MISS 1/N`), Wireshark-style full-row highlights, duplicate-MAC conflict tracking, auto-appearing **Watch Reliability (`Rel.`)** column, and CSV/JSON event history.
- **Native Windows System Tray & Background Guard** — Zero-dep `Shell_NotifyIconW` tray with live status dot, snooze/mute/toggle menu, optional **Minimize to Tray on close (`×`)**, opt-in **Start with Windows (`--tray`)**, plus passive `mDNS/SSDP`, known-host heartbeat, and instant `NotifyIpInterfaceChange` sensors.
- **Automated Event Actions & Rules** — Native themed **Desktop Corner Popups** (4 corners, double-click to focus), Sound chimes, Webhooks (*Generic*, *Discord*, *Slack*, *ntfy*), silent scripts, global Ignore Rules, and **Per-Host Action Rules** (`Inherit` / `Mute` / `Custom`).
- **Native Windows WLAN Analyzer (`wlanapi.dll`)** — 2.4 / 5 / 6 GHz survey, accurate channel width (`20–320 MHz`), Wi-Fi generation (`4–7`), BSS Load, Channel Congestion & Best-Channel Advisor, RSSI sparkline, Roaming Log, and transparent Windows 11 Location privacy notice.
- **Host Diagnostic Window (`Diag`)** — Floating GUI Ping + Layer-2 ARP + TCP monitor for **any** IP (including offline/non-existing hosts), showing Reliability %, Jitter, sparkline, state transitions, and live IP conflict alerts.
- **Organization & Desktop Polish** — Portable **Network Fingerprints**, multi-site **Network Profiles**, **Color Grouping**, inline **Type** editor, **Quick Edit Device** (double-click Name), smart **Web UI launcher** (double-click IP), **selectable & drag-reorderable columns**, **multi-monitor window memory**, and Neutral **Dark / Light** themes.
- **Matching Headless CLI (`probewire-cli.exe`)** — `scan`, `watch`, `guard`, `diff`, `wifi`, `diag`, `conflict`, `fingerprint`, `autostart`, `action-test`, `ping`, `wol`, `oui`, `subnet`.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v0.8.0-windows-amd64.zip -Algorithm SHA256
  ```
- **Windows SmartScreen notice:** ProbeWire binaries are currently unsigned open-source builds, so Windows may show *"Windows protected your PC"* on first launch (click **More info → Run anyway**), or build directly from source using `.\scripts\build-release.ps1`.
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

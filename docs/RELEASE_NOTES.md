# ProbeWire v1.3.2 — Stability Hardening, Temp-to-Site & Resizable Columns

Extract `probewire-v1.3.2-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.2

### 1. Watch Mode Stability Hardening & Built-In Crash Log
- **Fixed SSDP / UPnP keep-alive socket leaks** (`DisableKeepAlives: true` + `defer tr.CloseIdleConnections()`) to stop socket/goroutine buildup during long continuous Watch runs.
- **Capped corner-popup OS threads** at `5` concurrent popups so alert bursts can never exhaust threads/HWNDs.
- **Atomic `state.json` writes** (`.tmp` + `os.Rename`) to prevent corruption on unexpected crashes.
- **Crash-safe Go panic logger (`probewire-crash.log`):** GUI builds now capture full Go stack traces right beside `state.json` (`main`, `StartScan`, `StartMonitor`) plus a nil-context guard in `emitMonitorStatus()`.

### 2. `+ Save Current as New Site…` (from the `SITE` Dropdown)
- Convert **`Default (Temp)`** (or any active workspace) directly into a named site profile in one click — optionally copying device names, colors, types, notes, and IP history, locking current online hosts as its authoritative Baseline, and setting per-site startup restore & auto-scan.

### 3. Drag-Resizable Monitor Columns (Persistent Widths)
- Drag any Monitor column header's right edge to resize (`44px–640px`), persisted automatically across restarts in `columnWidths`.
- Double-click a column edge to reset that column, or click **Reset** inside **`Columns ▾`** to reset order, visibility, and all widths.

### 4. Reorganized Options Pages (Zero Overlap)
- **Network Profiles** (`Workspaces`), **Network Fingerprints** (`Auto-Detect`), and **Persistence & Data** (`Storage & Backup`) now have distinct responsibilities, clear backing-file labels (`state.json` vs `probewire-fingerprints.json`), separated **`Update Active Profile`**, and safer **`Clear Last Scans & Events`** wording.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.2-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

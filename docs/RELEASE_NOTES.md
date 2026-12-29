# ProbeWire v1.3.5 — Baseline Host Retention Guarantee

Extract `probewire-v1.3.5-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.5

### Baseline Host Retention Guarantee
- Devices enrolled in the active profile's Baseline (`InBaseline = true`, green **`✓`**) are now **never dropped from the Monitor list** after missed Scan or Watch cycles — even if **`Keep offline rows`** is turned off (`monitor.go`).
- Fixed a frontend edge case where clicking **Scan** could clear visible Baseline hosts if `monStatus.baselineSet` had not refreshed yet (`main.js`).
- Added regression test `TestBaselineHostNeverDroppedWhenOffline`.

### Includes Everything from v1.3.4 & v1.3.3
- **On-Demand Online MAC Vendor Cross-Reference** (`Check MAC Vendor Online…` right-click menu + `probewire-cli oui <MAC> --online`)
- **Instant Optimistic `✓` Baseline Feedback** (and `HOP` / `Reliability` controls)
- **Calmer `CHANGED` State** (reserved strictly for `IP_CHANGED` and `DUP_MAC`)
- **Incremental Baseline (`✓` Column), `HOP` Transient Devices, `Hide Mobile/HOP` Filter, Stable Fixed Columns & Per-Device Reliability Reset/Stop**

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.5-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

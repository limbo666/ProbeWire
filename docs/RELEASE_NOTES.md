# ProbeWire v1.2.0 — Multi-Subnet Management, TEMP Devices & Reliability Pack

Extract `probewire-v1.2.0-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required. Keeping both executables in the same folder lets them share portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

---

## What's New in v1.2.0

### Multi-Subnet Management Pack *(auto-hidden on single-subnet LANs)*
Designed for admins monitoring multiple routed subnets or VLANs from one PC (e.g., `192.168.0.0/24, 192.168.126.0/24, 10.10.10.0/24`):
- **Per-Subnet Summary Pills:** clickable pills (`All (69/74)`, `192.168.0.0/24 (42/45)`, …) appear beneath the operations strip whenever 2+ subnets are loaded, with green/amber status dots.
- **`Subnet` Column, Filter & `Group by Subnet`:** auto-shown `Subnet` column (toggleable in `Columns ▾`), `Subnet` multi-select inside **`Filters ▾`**, and persistent **`Group by Subnet`** toggle with flat header rows.
- **Multi-Segment Topology:** automatically creates one labeled `LAN <subnet>` segment bus per distinct subnet with `online/total` counts.
- **Router ARP Table via SNMP (`ipNetToMediaPhysAddress`):** pure-Go read-only walk populates missing MAC addresses & IEEE vendors on remote routed subnets (`Tools → SNMP Query → Enrich remote MACs via router ARP`, CLI `probewire-cli snmp <router-ip> --arp`).
- **CSV Export & CLI Sync:** CSV export includes `Subnet`; `probewire-cli scan` prints a per-subnet summary line for 2+ subnets.

### Temporarily Removed (`TEMP`) Known Devices & Shared / Test IP History
- **`TEMP` Parked Devices (hidden by default):** right-click any known host → **`Mark Temp Removed…`** (optional note + **`Notify me when back online`**, default ON). Hidden by default (`TEMP: N (hidden)` pill button appears when parked hosts exist), excluded from `Offline`/`Missing` counts, alerts, and reliability drops, preserves all custom values, and automatically clears + emits **`HOST_RETURNED`** when the device comes back online.
- **Shared / Test / Bench IPs (`HIST N` / `TEST N`):** per-IP device history (capped at **12** MACs per IP, isolated per profile). Marking an IP as **`Shared / Test IP`** suppresses red `MAC_CHANGED` alert spam and logs a calm `IP_DEVICE_SWAP` info event instead. Click the compact pill beside the IP to inspect/clear history inside **Inspector → Overview**.
- **CLI Sync:** `scan` appends `[TEMP]`, `[TEST:N]`, or `[HIST:N]`; `watch` prints `temp=N`.

### Expanded Color Palette & Quality Fixes
- **15 Host Tag Colors + None:** added `Orange`, `Yellow`, `Lime`, `Teal`, `Sky`, `Indigo`, `Pink`, and `Brown` alongside `Red`, `Amber`, `Green`, `Cyan`, `Blue`, `Purple`, and `Gray` across Monitor swatches, context menu, filters, Quick-Edit, Inspector, and Topology (wrapping cleanly in compact 2-row grids).
- **Gradual Live Discovery Restored:** every `Scan` and `Watch` cycle now streams live host updates as they respond while preserving custom annotations, monitor states, and reliability stats during the sweep.
- **Fixed False `MISS` / `OFFLINE` on Sudden Scan Stop:** cancelling a scan or Watch sweep mid-run no longer commits partial results into Monitor state, preventing false missing/offline counts and alerts.
- **Persistence & Profile-Switching Hardening:**
  - Fixed `EnrichMeta` ordering so `Store` (`ObservedName`/uplink stubs) runs before `NetFP`, preventing accidental overwrites of saved aliases/colors/types.
  - Fixed millisecond profile-ID collision in `SaveProfile`, prevented cross-profile `NetFP` mirroring on save, deep-copied restored snapshots, and normalized dash/lowercase MAC keys.
  - Added regression tests covering restart/rediscovery on new DHCP IPs, `A → B → restart → A → B` profile round-trips, cancelled scans, `TEMP` parked return, and capped IP history.
- **Fixed `Columns ▾` Button & Duplicate ID:** moved 374 lines of top-level helpers (`HELP_CONTENT`, `closeHelpPopover`, Wi-Fi/Diag helpers) out of `bindEvents()` to module scope and renamed duplicate `fpClearAllBtn` to `fpDiscardAllBtn`.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.2.0-windows-amd64.zip -Algorithm SHA256
  ```
- **Windows SmartScreen notice:** ProbeWire binaries are currently unsigned open-source builds; click **More info → Run anyway** on first launch, or build directly from source using `.\scripts\build-release.ps1`.
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

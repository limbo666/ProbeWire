# ProbeWire v1.3.3 — Incremental Baseline, Hopping Devices, Stable Columns & Reliability Controls

Extract `probewire-v1.3.3-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.3

### 1. Incremental Baseline (`✓` Column) & Hopping / Transient Devices (`HOP`)
- Added a compact centered **`✓`** column right beside `State` in Monitor showing which devices belong to the active profile's authoritative Baseline.
- Click any row's checkmark — or use **Right-click → Add/Remove from Baseline** / **Inspector** — to add or remove *just that device* without replacing the whole Baseline. Sortable, toggleable in **`Columns ▾`**, and filterable in **`Filters ▾`** (*Baseline only* / *Not in baseline*).
- Added **`HOP` (Hopping / Transient)** tagging (**Right-click → Mark as Hopping (Transient)** or **Inspector**). `HOP` devices stay quiet in Watch Mode (zero `NEW_HOST`, `HOST_MISSING`, or `HOST_OFFLINE` alerts, no reliability drop), are automatically removed from Baseline membership, and are skipped by **Set Baseline**.
- **Set Baseline** skips both `TEMP` and `HOP` devices.
- CLI (`probewire-cli scan`) prints `[BASE]` and `[HOP]` tags alongside `[TEMP]`, `[TEST:N]`, and `[HIST:N]`.

### 2. Quick `Hide Mobile/HOP` Declutter Filter
- Added a persistent one-click **`Hide Mobile/HOP`** toggle button in the Monitor filter bar beside `TEMP` to hide `HOP` devices and `mobile` devices (**unless verified in Baseline**), displaying the hidden count.

### 3. Stable Columns While Scanning & Watching
- Kept the Monitor table on fixed layout (`table-layout: fixed`) with balanced default column widths so columns no longer jump or shift as hostnames, vendors, and banners stream in (user drag-resized widths in `columnWidths` still override defaults).
- Locked **`Subnet`** column visibility during active sweeps so it never pops in mid-scan, while keeping **`Rel.`** dynamic after Watch collects enough sweeps.

### 4. Per-Device Reliability Reset & Stop Tracking
- Right-click any host (or use inline **`Reset` / `Stop` / `Resume`** links inside **Inspector → Reliability**) to clear accumulated Watch reliability counters (`0/0`) or persistently disable reliability tracking (`OFF` in the `Rel.` column).
- Added matching checkboxes in **Options → General → Right-Click Menu Items** for all new context-menu entries (`toggle-baseline`, `toggle-hopping`, `reset-rel`, `toggle-rel`).

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.3-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

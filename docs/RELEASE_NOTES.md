# ProbeWire v1.3.1 — Baselines, Named Snapshots & Startup Automation

Extract `probewire-v1.3.1-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.1

### 1. Authoritative Baseline vs. On-Demand Named Snapshots
- **`Set Baseline`** persists the active profile's Baseline separately (`baselines`), and **only the Baseline is restored automatically on next launch** (falling back to last snapshot only if no explicit Baseline exists yet).
- **`Save Snapshot`** (right beside `Set Baseline`) saves up to 30 named on-demand snapshots per profile without touching your Baseline.
- **`Snapshots…`** opens the dedicated **`Snapshots vs. Baseline`** comparison window: compare any saved snapshot (or *Current Live Scan*) against the active Baseline, filter diffs, rename/delete snapshots, export CSV/JSON, or explicitly **`Overwrite Baseline…`**.

### 2. Per-Site Startup Restore, Auto-Scan & Previous Results Banner
- Every Network Profile now has independent **`Load previous list on startup`** and **`Auto-scan on startup`** toggles inside **Options → Network Profiles** (and when creating a profile), working even when global *Save Scan Results* is off.
- When showing restored data, a clear amber **`PREVIOUS RESULTS`** banner appears below the operations strip showing the profile name, saved timestamp, age, and a **`Refresh Scan Now`** button.

### 3. Auto-Start Watch Mode on Launch
- New **`Auto-start Watch Mode on launch`** checkbox in **Options → General → Startup** uses your previously saved interval, scan depth, targets, grace cycles, and Event Actions — pairs seamlessly with **Start with Windows (`--tray`)** and honors *Only auto-scan / auto-watch saved or named networks*.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.1-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

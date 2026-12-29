# ProbeWire v1.3.4 — On-Demand MAC Vendor Cross-Reference, Instant Baseline Feedback & Calmer `CHANGED` State

Extract `probewire-v1.3.4-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required.

---

## What's New in v1.3.4

### 1. On-Demand Online MAC Vendor Cross-Reference (`Check MAC Vendor Online…`)
- **Strictly manual** per-host right-click command (also available via Inspector → **Vendor → `Check Online`** and toggleable in **Options → General → Right-Click Menu Items**). ProbeWire never sends MAC addresses online during scans or Watch Mode.
- Concurrently queries **`api.maclookup.app`** (company, block type `MA-L`/`MA-M`/`MA-S`, country, updated date) and **`api.macvendors.com`** with 5s timeouts.
- If an online registry returns a **different** (or missing) vendor name, ProbeWire prompts you to **Keep Local**, choose an **Online** vendor, or enter a custom name. Saved as persistent **`VendorOverride`** (`*` marker in grid, `CUSTOM` badge in Inspector, **`Revert to Auto`** to return to embedded IEEE OUI), and re-runs device type classification automatically.
- CLI equivalent:
  ```powershell
  .\probewire-cli.exe oui AA:BB:CC:DD:EE:FF --online
  ```

### 2. Instant Baseline Checkmark Feedback
- Clicking the **`✓`** Baseline column (or using Right-click / Inspector for **Add/Remove Baseline**, **HOP**, **Reset Reliability**, or **Stop/Resume Reliability**) updates the UI immediately on click — including during active scans — with clean rollback on error.
- Normalized MAC/IP matching inside `SetHostInBaseline` ensures backend sync always fires reliably.

### 3. Less Noisy `CHANGED` Indicator
- TCP port opens/closes (`PORT_OPENED` / `PORT_CLOSED`) continue to log in **Events** when Track Port Changes is enabled, but **no longer mark hosts as `CHANGED`** in the Monitor grid.
- **`CHANGED`** is now reserved strictly for **`IP_CHANGED`** and **`DUP_MAC`**.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.3.4-windows-amd64.zip -Algorithm SHA256
  ```
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

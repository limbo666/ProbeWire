# ProbeWire v1.1.1 — Honest Topology, Network Isolation & UI Polish

Extract `probewire-v1.1.1-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required. Keeping both executables in the same folder lets them share portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

---

## What's New in v1.1.1 (includes v1.1.0)

### Real Connection Discovery & Honest Topology (`v1.1.0`)
- **Honest `LAN Segment (CIDR)` bus & link confidence:** unverified hosts connect via **dashed muted lines** (`Logical`) instead of falsely pretending to be plugged into a switch.
- **Solid labeled verified & pinned links:**
  - **Green solid (`Verified`):** automatic **SNMP `Bridge-MIB`** (`MAC → Port`), **`LLDP-MIB`** neighbor uplinks (**`Switch Ports`** button), and live passive **`SELF → Wi-Fi AP BSSID`** association (`5 GHz · Ch 36`).
  - **Blue solid (`Pinned`):** manual **`Connected To / Port Label`** links set inside the Topology Node Detail Drawer and saved permanently per Network Profile.
- **CLI sync:** `probewire-cli snmp <IP> --interfaces --fdb --lldp` and `probewire-cli topology --from scan.json --snmp-switch <IP>`.

### Network Auto-Switch Isolation Fix (`v1.1.1`)
- Moving from a saved network (e.g., `Starlink 192.168.1.0/24`) to a different fingerprint (e.g., `192.168.0.0/23` or another named site) now automatically clears stale hosts/baseline/SNMP/topology state, switches mismatched saved profiles safely back to **`Default (Ad-hoc)`** (or the matching saved profile), and isolates saved remarks/colors so existing networks are **never poisoned**.

### Persistent Details Pane & Unique Badge Colors (`v1.1.1`)
- **Details Pane On/Off Toggle:** clicking **`×`** keeps the Details pane closed permanently across row clicks and restarts. Re-enable anytime via **`Details: Off / On`** beside **`Columns ▾`**, **Options… → General**, or right-click → **`Show Details Pane`**.
- **Unique Semantic Badge Colors** *(Dark & Light themes)*: **`DUP MAC`** = **Purple**, **`DUP IP`** = **Red**, **`GW`** = **Emerald**, **`SELF`** = **Sky Blue**, **`PRIV`** = **Slate Gray**, **`RULE`** = **Cyan**, **`MUTE`** = **Bronze**, **`GROUP`** = **Indigo**, **`NEW`** = **Amber**, **`CHANGED`** = **Cobalt Blue**, **`MISS`** = **Deep Orange**, **`OFFLINE`** = **Crimson**.

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.1.1-windows-amd64.zip -Algorithm SHA256
  ```
- **Windows SmartScreen notice:** ProbeWire binaries are currently unsigned open-source builds; click **More info → Run anyway** on first launch, or build directly from source using `.\scripts\build-release.ps1`.
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

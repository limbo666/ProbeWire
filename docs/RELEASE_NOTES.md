# ProbeWire v1.0.1 — Adaptive Multi-IP & Supernet Release

Extract `probewire-v1.0.1-windows-amd64.zip` to any folder and run **`probewire.exe`** (GUI) or **`probewire-cli.exe`** (CLI). No installer, no Npcap, and no administrator privileges are required. Keeping both executables in the same folder lets them share portable settings and network fingerprints (`probewire-fingerprints.json`, `probewire-data.json`).

---

## What's New in v1.0.1

- **Fixed Multi-IP Adapter Selection (`Name|IP` keys)**:
  - Each IPv4 address on a multi-IP adapter now has its own unique selector entry showing exact IP, CIDR, and subnet-matched gateway (e.g. `[LAN] Ethernet — 192.168.0.1 (192.168.0.0/23 · GW 192.168.1.1)`).
  - Picking another IP on the same adapter now properly switches **`Targets`** and re-detects the **Network Fingerprint** instead of staying stuck on the first IP.
- **Accurate Supernet & Gateway Calculation (`internal/netinfo`)**:
  - Correctly calculates CIDR, first/last usable IPv4 range, and host count for supernets & custom masks (e.g., `192.168.0.1` / `255.255.254.0` → **`192.168.0.0/23`**, range `192.168.0.1–192.168.1.254`, `510` hosts).
  - Sorts Windows default gateways per interface by lowest route metric and attaches only the gateway belonging to each IP's exact subnet.
- **Per-IP Target Memory & `Subnets` Popover**:
  - Automatically remembers your last selected adapter/IP (`LastAdapterID`) and per-IP target list (`AdapterTargets`) across refreshes and restarts.
  - New **`Subnets`** button beside **`Targets`** shows the active IP's mask, CIDR, usable range, host count, and gateway; lets you check/uncheck sibling IPs on the same adapter, add extra CIDRs/ranges, click **`All on Adapter`**, or reset to **`Selected Only`**.
- **Backend & CLI Sync**:
  - `pickAdapter()` and `netfp.Detect()` honor `Name|IP` (and `RenewDHCP` strips `|IP` cleanly before invoking `ipconfig /renew`).
  - `probewire-cli.exe adapters` now displays `ID`, `TYPE`, `IP`, `MASK`, `CIDR`, `RANGE`, `GATEWAY`, and `HOSTS`.

*Includes everything from **v1.0.0**: **Universal Read-Only SNMP v1/v2c**, **Interactive Network Topology View**, **Zero-Driver Device Name Discovery Pack**, **Customizable Right-Click Menu**, **On-Demand Single-Host Refresh**, **Single-Instance Lock**, **Saved Snapshot Mode & Report Age**, **Unread Event Indicators**, **WLAN Analyzer**, **Background Guard**, **Event Actions**, and **Native System Tray**.*

---

## Quick Verification & Notes

- **Verify archive checksum (PowerShell):**
  ```powershell
  Get-FileHash .\probewire-v1.0.1-windows-amd64.zip -Algorithm SHA256
  ```
- **Windows SmartScreen notice:** ProbeWire binaries are currently unsigned open-source builds; click **More info → Run anyway** on first launch, or build directly from source using `.\scripts\build-release.ps1`.
- **Full Guide:** see `docs/USER_GUIDE.md` inside the ZIP or in the repository.

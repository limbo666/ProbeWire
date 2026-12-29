# Changelog

All notable changes to **probewire** will be documented in this file.

## [1.3.5] - 2026-12-29
### Fixed
- **Baseline Host Retention Guarantee:** devices enrolled in the active profile's Baseline (`InBaseline = true`) are now never dropped from the Monitor list after missed Scan or Watch cycles — even if **`Keep offline rows`** is turned off (`monitor.go`) or `monStatus.baselineSet` hasn't refreshed before clicking **Scan** (`main.js`). Covered by `TestBaselineHostNeverDroppedWhenOffline`.

## [1.3.4] - 2026-12-29
### Added & Improved
- **On-Demand Online MAC Vendor Cross-Reference (`Check MAC Vendor Online…`):**
  - Strictly manual per-host right-click command (and Inspector **`Check Online`** link) — never sends MAC addresses online automatically during scans or Watch Mode.
  - Queries **`api.maclookup.app`** (company, block type `MA-L`/`MA-M`/`MA-S`, country & updated date) and **`api.macvendors.com`** concurrently with 5s timeouts and zero keep-alive socket leaks.
  - Opens a compact comparison modal when online registries differ from local IEEE OUI, letting you keep Local, select an Online vendor, or enter a custom name. Saved as persistent **`VendorOverride`** (`*` marker + **`CUSTOM`** badge + **`Revert to Auto`**), re-classifying device type automatically.
  - Added `--online` flag to CLI: **`probewire-cli oui <MAC> --online`**.
  - Toggleable in **Options → General → Right-Click Menu Items** (`check-vendor`).
- **Instant Baseline Checkmark Feedback:**
  - Extracted optimistic UI helpers for toggling **`✓` Baseline**, **`HOP`**, **`Reset Reliability`**, and **`Stop/Resume Reliability`** so checkmarks and badges flip immediately on click (including during active scans), rolling back cleanly on error.
  - Fixed `app.SetHostInBaseline` to match via normalized `storeKey` / IP fallback so `host:updated` always fires regardless of MAC formatting.
### Fixed
- **Less Noisy `CHANGED` Indicator:** TCP port opens/closes (`PORT_OPENED` / `PORT_CLOSED`) still record inside **Events** when Track Port Changes is on, but no longer mark hosts **`CHANGED`** in the Monitor grid. **`CHANGED`** is now reserved strictly for **`IP_CHANGED`** and **`DUP_MAC`**.

## [1.3.3] - 2026-12-29
### Added & Improved
- **Incremental Baseline (`✓` Column) & Hopping / Transient Devices (`HOP`):**
  - Added a compact centered **`✓`** column right beside `State` in Monitor showing which devices belong to the active profile's authoritative Baseline. Click any cell (or use **Right-Click → Add/Remove from Baseline** / **Inspector**) to add or remove *just that device* without replacing the whole Baseline. Sortable, toggleable in **`Columns ▾`**, and filterable in **`Filters ▾`** (*Baseline only* / *Not in baseline*).
  - Added **`HOP` (Hopping / Transient)** device tagging (**Right-Click → Mark as Hopping (Transient)** or **Inspector**). `HOP` devices (e.g. visitor phones, colleagues' laptops moving in/out on DHCP) stay quiet during Watch Mode (zero `NEW_HOST`, `HOST_MISSING`, or `HOST_OFFLINE` spam, no reliability drop) and are skipped by **Set Baseline**.
  - CLI (`probewire-cli scan`) now prints `[BASE]` and `[HOP]` tags alongside `[TEMP]`, `[TEST:N]`, and `[HIST:N]`.
- **Quick `Hide Mobile/HOP` Declutter Filter:**
  - Added a persistent one-click **`Hide Mobile/HOP`** toggle button in the Monitor filter bar to hide `mobile` devices (unless explicitly verified in Baseline) and `HOP` transient devices, showing the hidden count.
- **Stable Columns While Scanning & Watching:**
  - Kept the Monitor table on fixed layout (`table-layout: fixed`) with sensible default column widths (`DEFAULT_COL_WIDTHS`) from the first host onward so columns no longer jump or shift as hostnames, vendors, and banners stream in (still drag-resizable and persisted in `columnWidths`).
  - Locked **`Subnet`** column visibility during active sweeps (based on multi-target spec or pre-scan state) so it never pops in mid-scan, while keeping **`Rel.`** dynamic after Watch collects enough sweeps.
- **Per-Device Reliability Reset & Stop Tracking:**
  - Right-click any host (or use **`Reset` / `Stop` / `Resume`** links inside the Inspector's **Reliability** row) to clear a device's accumulated Watch reliability counters (`0/0`) or persistently disable its reliability tracking (`OFF` in the `Rel.` column). Both context-menu actions are toggleable in **Options → General → Right-Click Menu Items**.

## [1.3.2] - 2026-12-28
### Stability & Options Cleanup
- Fixed keep-alive HTTP socket leak inside SSDP/UPnP discovery (`ssdp.go`, `upnp.go`) by setting `DisableKeepAlives: true` and `defer tr.CloseIdleConnections()`.
- Capped concurrent native corner-popup OS threads at `maxPopupSlots` (`5`) in `popup_windows.go` to prevent thread/HWND exhaustion during alert bursts.
- Made `store.saveLocked()` atomic (write `.tmp` + `os.Rename`) so `state.json` cannot be truncated on crash.
- Added nil-context guard in `emitMonitorStatus()` and crash-safe panic logging (`probewire-crash.log` via `internal/diag/crashlog.go`) on `main`, `StartScan`, and `StartMonitor`.
- Reorganized **Network Profiles** (`Workspaces`), **Network Fingerprints** (`Auto-Detect`), and **Persistence & Data** (`Storage & Backup`) to eliminate overlapping descriptions, misleading `setPersistResults` copy, duplicate tip box, and ambiguous button placement.
- **Create New Site from `SITE` Dropdown (`+ Save Current as New Site…`):** convert `Default (Temp)` (or any active workspace) directly into a named site profile in one click — optionally copying device names/colors/types/notes/IP history, locking current online hosts as Baseline, and setting per-site startup restore & auto-scan.
- **Drag-Resizable Monitor Columns (Persistent Widths):** drag any column header's right edge (`col-resize`) to resize (`44–640px`, saved across restarts in `columnWidths`); double-click an edge to reset that column's width, or click **Reset** in **`Columns ▾`** to reset order, visibility & widths.

## [1.3.1] - 2026-12-28
### Added & Fixed
- **Per-Site Startup Restore & Auto-Scan + Clear Previous Results Banner:**
  - Each Network Profile now has independent **`Load previous list on startup`** (`loadLastOnStartup`) and **`Auto-scan on startup`** (`autoScanOnStartup`) toggles right inside **Options → Network Profiles** (and when creating a profile), working even when global *Save Scan Results* is off.
  - When showing a restored snapshot, a prominent amber **`PREVIOUS RESULTS`** banner appears right below the operations strip showing the profile name, saved timestamp, age, and a one-click **`Refresh Scan Now`** button (disappears automatically during scans and live results).
- **On-Demand Named Snapshots & Snapshot vs. Baseline Compare Window:**
  - Added **`Save Snapshot`** and **`Snapshots…`** right next to **`Set Baseline`** in the Monitor toolbar.
  - **Authoritative Baseline persistence:** `Set Baseline` persists the profile's Baseline separately (`baselines`), and **only the Baseline is restored automatically on the next run** (falling back to last snapshot only if no explicit Baseline exists yet). On-demand snapshots never overwrite the Baseline until the user clicks **`Overwrite Baseline…`**.
  - Dedicated **`Snapshots vs. Baseline`** window compares any saved snapshot (or *Current Live Scan*) against the active Baseline with filterable diffs, Rename/Delete, CSV/JSON export, and **`Overwrite Baseline…`** promotion.
- **Auto-Start Watch Mode on Launch (`Options → General → Startup`):**
  - Added **`Auto-start Watch Mode on launch`** (`watchOnStartup`) using the user's saved interval, scan depth, targets, and Event Actions — pairs seamlessly with **Start with Windows (`--tray`)** and honors *Only saved or named networks*. Also fixed cold-launch triggering for per-site `autoScanOnStartup`.

## [1.3.0] - 2026-12-28
### Added
- **LAN Security & UPnP Port-Forward Audit (`internal/security`, `Tools`, CLI `security`):**
  - Pure-Go SSDP `M-SEARCH` + SOAP IGD query discovers active **UPnP router port forwards** (`GetExternalIPAddress`, `GetGenericPortMappingEntry`) with zero admin privileges.
  - Audits loaded hosts (skipping `TEMP` parked hosts) for Telnet (`23`), FTP (`21`), VNC (`5900`/`5901`), RDP (`3389`), exposed camera/DVR ports (`554`, `34567`, `37777`), HTTP-only admin interfaces, duplicate MACs, and active IP conflicts with a `0–100` score and actionable advice.
- **Zero-Admin Traceroute & DNS Benchmark (`internal/netdiag`, `Tools`, CLI `trace` & `dns`):**
  - **Traceroute** uses native Windows `iphlpapi.dll` `IcmpSendEcho` with incrementing TTL (`1–40`), reverse DNS, LAN/WAN scope tagging, and zero raw sockets or console windows.
  - **DNS Benchmark** compares A-record latency & answer consistency across your router/gateway, optional custom DNS, Cloudflare (`1.1.1.1`), Google (`8.8.8.8`), and Quad9 (`9.9.9.9`) to spot slow or mismatched resolvers.
- **Standalone Printable HTML Audit Report (`internal/report`, `Export ▾`, `Tools`, CLI `report`):**
  - Generates a single-file, XSS-escaped, print-ready (`@media print`) HTML report with KPI summary cards, multi-subnet totals, LAN Security & UPnP findings, full Hosts table, and recent Events.
### Fixed
- **Context Menu Color Swatches:** scoped `.ctx-menu > button` and switched `.ctx-color-row` to an **8 × 2 grid of 14px circular dots** so swatches no longer stretch into full-width bars.

## [1.2.0] - 2026-12-28
### Added
- **Multi-Subnet Management Pack (Combined View Across Routed Networks & VLANs):**
  - **Auto-Shown `Subnet` Column, Multi-Select Filter & `Group by Subnet`:** when hosts span 2+ subnets (e.g. `192.168.0.0/24, 192.168.126.0/24, 10.10.10.0/24`), ProbeWire automatically reveals the **`Subnet`** column (configurable in `Columns ▾`), a **`Subnet`** multi-select column inside **`Filters ▾`**, and a persistent **`Group by Subnet`** toggle with flat group header rows (`192.168.126.0/24 — 18 / 20 online`). Single-subnet scans stay completely uncluttered.
  - **Per-Subnet Summary Pill Strip:** clickable pills (`All (69/74)`, `192.168.0.0/24 (42/45)`, etc.) appear below the operations strip whenever 2+ subnets are loaded, with green/amber status dots for instant filtering.
  - **Multi-Segment Topology View:** `internal/topology` now creates one labeled `LAN <subnet>` segment bus per distinct subnet (with `online/total` link labels) when hosts span 2+ subnets, keeping single-subnet layouts unchanged.
  - **Router ARP Table via SNMP (`ipNetToMediaPhysAddress`):** pure-Go read-only `snmp.WalkRouterARP` populates missing MAC addresses, IEEE vendors, and device types on remote routed subnets (`Tools → SNMP Query → Enrich remote MACs via router ARP`, and CLI `probewire-cli snmp <router-ip> --arp`).
  - **CSV Export & CLI Sync:** `export.ToCSV` now includes the **`Subnet`** column; `probewire-cli scan` prints a compact per-subnet summary when 2+ subnets are discovered; `probewire-cli snmp` adds **`--arp`**.
- **Expanded Host Color Palette (15 Colors + None):** added `Orange`, `Yellow`, `Lime`, `Teal`, `Sky`, `Indigo`, `Pink`, and `Brown` alongside `Red`, `Amber`, `Green`, `Cyan`, `Blue`, `Purple`, and `Gray` across Monitor swatches, floating picker, right-click menu, `Filters ▾`, Quick-Edit modal, Inspector, and Topology color mode (wrapping cleanly in compact 2-row grids).
### Fixed
- **False `MISS` / `OFFLINE` on Sudden Scan Stop:** cancelling a scan or Watch sweep mid-run no longer feeds partial results into `monitor.Tracker.Apply` (guarded in `Tracker.Apply`, `app.runSingleSweep`, CLI `watch`, and frontend `scan:cancelled`), preserving prior host states, `MissedCount`, and reliability percentages with zero false offline alerts.
- **Annotation Persistence & Rediscovery Hardening:**
  - Fixed `app.runSingleSweep` `EnrichMeta` ordering so `Store` runs before `NetFP` — previously, a `RememberObservedNames` or `SetHostUplink` stub in `Store` could overwrite and wipe user-saved `Alias`, `Color`, `TypeOverride`, `Group`, or `Notes` from `probewire-fingerprints.json`.
  - Normalized dash/lowercase MACs in `store.HostKey` and `netfp.hostKey`, and preserved `ObservedName`/`UplinkParent`/`UplinkPort` inside `netfp.SaveDeviceAnnotation`.
  - Added regression tests `TestCancelledScanDoesNotMarkMissingOrOffline` and `TestAnnotationSurvivesRestartAndRediscoveryOnNewIP`.
- **Temporarily Removed (`TEMP`) Known Devices & Shared / Test IP History:**
  - Right-click any known host → **`Mark Temp Removed…`** (optional note + **`Notify when back online`**, default ON). Marked devices are **hidden from the Monitor grid by default** (`TEMP: N (hidden)` pill button appears when parked devices exist), excluded from `Offline`/`Missing` counts, alerts, and reliability drops, preserve all custom tags, and automatically restore + emit **`HOST_RETURNED`** when back online.
  - Per-IP device history (capped at **12** MACs per IP, isolated per profile) with **`Mark as Shared / Test IP`** toggle to suppress `MAC_CHANGED` alert spam on workbench/testing IPs (logs calm `IP_DEVICE_SWAP` info event instead). Shows a compact clickable **`HIST N`** / **`TEST N`** pill beside the IP and a mini-table in **Inspector → Overview** with **`Clear`** and toggle controls.
  - Fixed `Columns ▾` button (`ReferenceError: closeHelpPopover is not defined` caused by 374 lines of helpers accidentally nested inside `bindEvents()`) and duplicate `id="fpClearAllBtn"` in `frontend/index.html`.
  - Fixed millisecond profile-ID collision in `store.SaveProfile`, cross-profile `NetFP` mirroring in `app.SaveAnnotation`, missing `NetFP`/re-classify on `restoreActiveProfileSession`, and snapshot slice mutation in `store.LoadSnapshot`.
  - Restored gradual live `scan:host` streaming on every `Scan` and `Watch` cycle (merging live fields over existing rows without wiping annotations or monitor states).

## [1.1.1] - 2026-12-28
### Added & Fixed
- **Automatic Network Switch & Profile Isolation (Prevents Cross-Network Poisoning):** added `reconcileActiveNetwork()` across startup detection, adapter switching, OS network-change hooks, and pre-scan checks. Moving from a saved network (e.g., `Starlink 192.168.1.0/24`) to a different fingerprint (e.g., `192.168.0.0/23` or another named `192.168.1.0/24` site) now immediately clears stale hosts/baseline/SNMP/topology state, switches mismatched saved profiles back to **`Default (Ad-hoc)`** (or the matching saved profile), isolates annotations so saved remarks/colors never leak or overwrite another network, and emits `netfp:switched` with a clear toast.
- **Persistent Details Pane On/Off Toggle (`InspectorDisabled`):** closing the Host Inspector (`×`) now keeps it closed permanently across row clicks and restarts instead of popping back up on every click. Toggle back anytime via **`Details: Off / On`** beside **`Columns ▾`**, **Options… → General**, or right-click → **`Show Details Pane`**.
- **Unique semantic badge colors:** **`DUP MAC`** = **Purple**, **`DUP IP`** = **Red**, **`GW`** = **Emerald**, **`SELF`** = **Sky Blue**, **`PRIV`** = **Slate Gray**, **`RULE`** = **Cyan**, **`MUTE`** = **Bronze**, **`GROUP`** = **Indigo**, **`MISS`** = **Deep Orange** (Dark & Light theme tuned across Monitor, Inspector & Topology).

## [1.1.0] - 2026-12-28
### Added & Improved
- **Real Connection Discovery & Honest Topology View (`internal/topology`, `internal/snmp`, `internal/store`, GUI & CLI):**
  - **Honest `LAN Segment (CIDR)` bus & link confidence:** stops falsely hanging devices under an arbitrary switch when physical cabling is unknown — unverified links render as **dashed `logical` lines**, while confirmed links render as **solid labeled lines** (`verified` green = SNMP/LLDP/Wi-Fi BSSID; `pinned` blue = user-documented cabling).
  - **Live `SELF → Wi-Fi AP BSSID` association:** when connected over Wi-Fi, automatically reads the passive OS Wi-Fi connection (no active scan delay) and links `SELF` to its real AP node labeled with band & channel (e.g. `5 GHz · Ch 36`).
  - **Pure-Go SNMP `Bridge-MIB` (`dot1dTpFdbPort`) + `LLDP-MIB` (`lldpRemTable`) discovery:** new **`Switch Ports`** button in Topology walks managed switches/routers/APs to map real **MAC → Switch Port** (`ether4`) and **LLDP neighbor uplinks** automatically.
  - **Manual `Connected To / Port` pinning:** right inside the Topology Node Detail Drawer, pick any parent device (or `LAN Segment (Auto)`) and optional port label (e.g. `Port 7`, `ether3`) — persisted permanently per Network Profile via `SetHostUplink` without overwriting aliases/colors/notes.
  - **CLI sync:** added `--fdb` & `--lldp` to `probewire-cli snmp`, and `--snmp-switch <IP> [--community public]` to `probewire-cli topology`.

## [1.0.1] - 2026-12-28
### Fixed & Improved
- **Adaptive Multi-IP Adapter Selection & Supernet Calculation (`internal/netinfo`, `internal/netfp`, `internal/discovery/lan`, GUI & CLI):**
  - **Fixed multi-IP dropdown collision:** each IPv4 address on an adapter now uses a unique selector key (`Name|IP`) instead of only the adapter name, displaying exact IP, CIDR, usable range, and subnet-matched gateway (e.g. `192.168.0.1/255.255.254.0` → **`192.168.0.0/23`**, covering `192.168.0.1 – 192.168.1.254`, `510` hosts, GW `192.168.1.1`).
  - **Metric-sorted gateway matching:** `lookupDefaultGateways()` now collects all default gateways per interface sorted by lowest route metric and attaches only the gateway belonging to each IP's exact subnet.
  - **Automatic target switching & memory:** switching to a different IP on the same adapter immediately updates `Targets`, re-detects that IP's **Network Fingerprint**, updates tool defaults, and remembers both the selected `LastAdapterID` (`Name|IP`) and per-adapter target lists (`AdapterTargets`) across refreshes and restarts.
  - **New `Subnets` Popover beside `Targets`:** shows the active IP's mask, CIDR, usable IP range, host count, and gateway; lets you check/uncheck sibling IPs on the same adapter, append extra CIDRs/ranges, click **`All on Adapter`**, or reset to **`Selected Only`**.
  - **Multi-IP safe backend & CLI:** `pickAdapter()` and `netfp.Detect()` honor `Name|IP` (and `RenewDHCP` strips `|IP` cleanly before invoking `ipconfig /renew`). `probewire-cli adapters` now displays `ID`, `TYPE`, `IP`, `MASK`, `CIDR`, `RANGE`, `GATEWAY`, and `HOSTS`.

## [1.0.0] - 2026-12-26
### Added
- **Universal Read-Only SNMP v1/v2c Inventory (`internal/snmp`, show-only-if-applicable UI, CLI `snmp`):**
  - Pure-Go, zero-dependency ASN.1 BER SNMP v2c (with v1 fallback) client querying standard **MIB-2 system** (`sysName`, `sysDescr`, `sysUpTime`, `sysLocation`, `sysContact`), **Printer-MIB total page count**, and **`ifTable` interfaces** (index, name, up/down state, speed Mbps, MAC).
  - **Clean conditional UI ("show if applicable, hide if not"):** the Host Inspector **`SNMP`** tab stays hidden unless a device actually responds to SNMP; right-click **`Query SNMP Info…`** only appears on applicable devices (`router`, `switch`, `ap`, `printer`, `nas`, `server`, `vm`, or already-cached SNMP hosts) and can be toggled in **Options… → General → Right-Click Menu Items**.
  - On-demand **`Tools → SNMP v1/v2c Inventory Query (Read-Only)`** panel for querying any managed switch, business router, printer, NAS, or UPS.
  - **CLI:** `probewire-cli snmp <IP> [--community public] [--timeout 1200] [--interfaces] [--format table|json]`.

## [0.9.1] - 2026-12-26
### Added
- **Zero-Driver Device Name Discovery Pack** (`internal/discovery/probe`, shared by both GUI & CLI):
  - **Direct Gateway DNS `PTR` Fallback (`gwptr.go`):** if the OS resolver fails or returns empty (e.g. PC uses `1.1.1.1`, `8.8.8.8`, or DoH), ProbeWire queries the local gateway/router directly on `UDP/53` to recover DHCP hostnames (tagged `gw-dns`).
  - **Expanded mDNS Queries (`mdns.go`):** added `_apple-mobdev2._tcp`, `_companion-link._tcp`, `_device-info._tcp`, `_androidtvremote2._tcp`, `_adb-tls-connect._tcp`, `_homekit._tcp`, `_mqtt._tcp`, `_nut._tcp`, and `_sftp-ssh._tcp` + matching classifier rules for phones, media, and IoT/UPS devices.
  - **WS-Discovery (`UDP 3702`, `wsd.go`):** multicast probe running in parallel with mDNS/SSDP to capture ONVIF IP camera/NVR names and hardware tags (`wsd`).
  - **LLMNR (`UDP 5355`, `llmnr.go`):** targeted unicast fallback solely for hosts still missing a name after DNS/mDNS/NetBIOS/SSDP/WSD (`llmnr`).
  - **Sticky Observed-Name Memory (`store.RememberObservedNames`):** persists newly discovered hostnames separately from manual `Alias` entries so sleeping mobile phones and IoT devices stay labeled when silent (marked `nameSource: "remembered"`).
  - **Topology Refresh UX:** clicking **Refresh** on Topology now shows **`Refreshing…`**, updates the summary timestamp (`Updated HH:MM:SS`) with a green fade flash, shows a confirmation toast, and clarifies the tooltip.
  - **Customizable Right-Click Menu (`Options… → General`):** choose which host right-click menu items appear (Web, RDP, SMB, SSH, Wake-on-LAN, Refresh, Diag, IP Conflict, Set Type, Edit Notes, Mute/Rule, Color Swatches, Copy IP/MAC/JSON) with **Show All** and **Minimal Preset** buttons; redundant dividers collapse automatically (`HiddenCtxItems`).

## [0.9.0] - 2026-12-26
### Added
- **Interactive Network Topology View** (`internal/topology`, **OPERATE → Topology**, CLI `topology`):
  - Shared pure-Go logical topology builder organizing discovered hosts into **WAN → Gateway → Core Infra (Routers / Switches / APs) → Servers & NAS → Endpoints & IoT** (synthesizes a gateway anchor when absent, highlights shared/duplicate MACs with dotted amber links, and deterministically sorts by IPv4).
  - Pure-SVG interactive canvas (zero external JS dependencies, classic flat Neutral Dark / Light theme): drag to pan, mouse-wheel zoom, **Fit**, **Color Mode** (`Watch State` / `Color Tag` / `Device Type`), **Online only** filter, search highlight/dimming, live Watch updates, inline **`?`** help popover, and **`SAVED`** snapshot frame awareness.
  - Docked **Node Detail Drawer** on click with one-click **Web**, **Diag**, **Edit**, **Conflict**, and **Monitor** actions; double-click any node to launch its web UI.
  - **Export** as **SVG**, **Graphviz DOT** (`.dot`), or **JSON** from both GUI and CLI.
  - **CLI:** `probewire-cli topology [--from scan.json] [--profile standard] [--targets "192.168.1.0/24"] [--format tree|json|dot] [--out file]`.
- **On-Demand Single-Host Refresh & Live Test Row Sync:**
  - Right-click any host → **`Refresh Host Status Now`** (`RefreshHost`) re-probes just that IP (ICMP + ARP + TCP/banners) and updates its row, Inspector, and Topology node in place without re-scanning the entire subnet.
  - Running **`Host Diagnostic`** (`Diag`) or **`Check IP Conflict`** on a listed host now automatically updates that host's row in Monitor (online/offline state, RTT, newly resolved ARP MAC/vendor, `DUP`/conflict status, and `Discovery / Change` note) in real time via `host:updated`.

## [0.8.3] - 2026-12-26
### Fixed
- **Background Guard Events Persistence & Empty-State Text:** Background Guard events (`passive mDNS/SSDP`, `heartbeat`, `OS network changes`) are now recorded into `monitor.Tracker` (`RecordExternalEvent`) so they receive IDs, count toward unread badges & tray status dots, survive tab switches, support Mark Read/Unread, and appear in CSV/JSON exports. Updated the **Events** empty-state message to reflect Background Guard (clickable link to **Options → Event Actions**) alongside Watch and Scan.

## [0.8.2] - 2026-12-26
### Added
- **Saved Snapshot Mode & Live Report Age Indicator:**
  - Restored saved scan reports (`PersistResults`) now visually stand apart from live scans with an amber **`SAVED`** badge & tinted Operations Strip showing exact timestamp + age, plus an amber inset border around the Monitor table (`Saved snapshot from ... — NOT live. Click Scan or Watch to refresh.`). Cleared automatically the moment a new Scan or Watch sweep starts.
  - Added a live **Report Age** indicator in the status bar for **all** loaded reports (`Report: just now` / `4m ago` / `Saved: 6h ago`), auto-refreshing every 30 seconds with full timestamp tooltip and subtle green (`< 2m`) / amber (`≥ 10m` or saved) color cues.
- **Events List Unread / Outstanding Indicators:** unread events (`!acknowledged && type != BASELINE`) now stand out in the **Events** table with an amber dot column, left accent stripe, tinted row, semi-bold text, and `UNREAD` badge. Added an **Unread only** filter checkbox, live `N unread` counter, click-dot / double-click-row toggle to mark individual events read or unread (`SetEventAcknowledged`), and fixed **Mark All Read** to refresh the table immediately.

## [0.8.1] - 2026-12-25
### Added
- **Single-Instance Lock & Focus Existing Window:** launching `probewire.exe` when an instance is already running (visible, minimized, or hidden in the System Tray) now restores, raises, and focuses the existing window via Wails `SingleInstanceLock` + native Win32 focus helper (`internal/winbounds/focus_windows.go`), preventing duplicate tray icons, scanners, or settings conflicts. Duplicate `--tray` / `--minimized` launches stay silent. (`probewire-cli.exe` remains free to run alongside the GUI.)

## [0.8.0] - 2026-12-25
### Added
- **Snapshot Diff Compare** (`internal/diff`, **Tools → Snapshot Diff Compare**, CLI `diff`):
  - Compare any two saved ProbeWire JSON exports (supports both full `ScanSummary` and raw `[]Host` arrays) — or compare the **Current Scan** directly against a saved baseline JSON.
  - Reports **ADDED**, **REMOVED**, **CHANGED** (IP/MAC shift, opened/closed TCP ports, name/type changes), and **UNCHANGED** hosts with duplicate-MAC-safe keying (`ip:<IP>` when shared across multiple IPs).
  - Filter by status (`Changes only`, `Added`, `Removed`, `Changed`, `Include unchanged`), inline **`?`** help popover, and **Export CSV / JSON**.
  - **CLI:** `probewire-cli diff <old.json> <new.json> [--format table|json|csv] [--all] [--out file]`.
- **Automatic Scanning on Startup & Network Switch:** grouped into a self-explanatory **Automatic Scanning** box in **Options… → General** (*Scan automatically when ProbeWire starts or switches networks*, with an indented *Only scan saved or named networks* sub-option that disables automatically when turned off). Automatically triggers when **Background Guard** detects a switch to a different known/named network fingerprint (refreshing adapters/targets first, skipping unknown Wi-Fi when restricted).
- **Portable ZIP Release Packaging & SHA-256 Checksums:** `.github/workflows/release.yml` now runs `go test ./internal/...`, bundles `probewire.exe`, `probewire-cli.exe`, `README.md`, `LICENSE`, `CHANGELOG.md`, and `docs/USER_GUIDE.md` into `probewire-v<ver>-windows-amd64.zip`, generates `SHA256SUMS.txt`, and publishes highlighted release notes from `docs/RELEASE_NOTES.md`.
- **Documentation & Screenshots:** refreshed `README.md` with four `v0.8.0` screenshots (Watch Monitor, Wi-Fi Analyzer, Tools Snapshot Diff Compare, and Options General) and updated `docs/USER_GUIDE.md`.

## [0.7.0] - 2026-12-25
### Added
- **Native Windows System Tray** (`internal/tray`, zero extra deps via `shell32.dll!Shell_NotifyIconW`):
  - Uses ProbeWire's embedded `PW` icon with a live **dynamic status dot** (**green** = Watching / Background Guard active, **red** = unread alerts, **grey** = Muted / Snoozed) and hover tooltip summarizing Watch status.
  - **`Start with Windows` (`--tray`)** opt-in toggle (`internal/autostart`, per-user `HKCU\...\Run`, no Admin required) in **Options → General**, tray menu, and CLI (`probewire-cli autostart [status|on|off]`), plus `--tray` launch flag.
  - **`Scan automatically on startup`** opt-in setting in **Options → General** with **`Known networks only`** guard (auto-scans saved/kept networks so you never open to an empty list, while staying quiet on unfamiliar Wi-Fi).
  - **Selectable & Reorderable Monitor Columns** (`Columns ▾` button, right-click any column header, or **drag-and-drop column headers** directly in the table), persisted across runs in `AppSettings`.
  - **Multi-Monitor Window Memory** (`internal/winbounds`): remembers position, size, and maximized state for the **Main Window** (verified against attached monitors via `MonitorFromRect` so disconnected displays never strand the window off-screen; supports negative coordinates) and the resizable **Host Diagnostic** window.
  - Left-click / double-click restores & focuses ProbeWire; right-click opens the compact context menu (**Open ProbeWire**, **Start/Stop Watch**, **Run Scan Now**, **Host Diagnostic…**, **Wi-Fi Analyzer**, **✓ Actions Enabled**, **✓ Corner Popups**, **✓ Alert Sound**, **Snooze Alerts (1 hour)**, **Events (N unread)**, **Options…**, **Exit ProbeWire**).
  - **Double-click Corner Popup** restores & focuses the main ProbeWire window (`CS_DBLCLKS`, `SetPopupFocusHook`); single left-click / right-click dismisses.
  - **Options → General (`When Closing Window (×)`):** choose **Ask every time** *(default — opens a themed dialog with **Minimize to Tray**, **Exit**, **Cancel**, and **Remember my choice**)*, **Minimize to System Tray**, or **Exit ProbeWire**.
- **Background Guard (Zero-Driver Sensors Independent of Full Watch)** (`internal/bgwatch`, **Options → Event Actions**, CLI `guard`):
  - **Passive Multicast Listener (`mDNS / SSDP`)** — zero scan traffic; catches announcing devices immediately with a 5-min dedup cooldown.
  - **Known-Host Heartbeat** — lightweight `SendARP` + ICMP probe (`5–120s`, default `10s`, 2-miss hysteresis) targeting only your gateway, servers, cameras, NAS, and tagged/ruled hosts.
  - **OS Network-Change Hook** (`iphlpapi.dll!NotifyIpInterfaceChange`) — instant push event (`NET_CHANGED`) when this PC switches Wi-Fi, subnet, or gateway, automatically refreshing the active Network Fingerprint.
  - Status strip shows a clickable **`Guard: Passive+HB+Net`** pill when active; full **Watch Mode** remains available for deep periodic subnet & port sweeps.

## [0.6.0] - 2026-12-25
### Added
- **Automated Event Actions** (`internal/actions`, **Options → Event Actions**, CLI `watch` flags & `action-test`):
  - React automatically when **Watch Mode** detects matching events (`NEW_HOST`, `HOST_OFFLINE`, `HOST_ONLINE`, `IP_CHANGED`, `MAC_CHANGED`, `PORT_OPENED`, `PORT_CLOSED`, `DUP_MAC`; `BASELINE` always skipped).
  - **Desktop Corner Popup (Tray-Ready)** (`popup_windows.go`): native topmost, non-activating Win32 popup styled with ProbeWire's exact **Dark / Light** theme and severity accent bar, selectable screen corner (**Bottom-Right**, **Bottom-Left**, **Top-Right**, **Top-Left**), configurable auto-dismiss (`2–60s`), click-to-dismiss, vertical stacking, and full taskbar-aware work-area positioning — works even when ProbeWire is minimized or hidden in the future system tray.
  - **Ignore Rules (Quiet Noisy / Sleeping Devices):** toggle **Ignore randomized/private MACs**, ignore by device type (`mobile`, `media`, `iot`, `unknown`, `pc`, `vm`), or add per-line host rules (exact MAC, IP, IPv4 range, CIDR, `name:`, `vendor:`, `group:`, `# comments`), plus **right-click host → Mute/Unmute Actions for Host**.
  - **Per-Host Action Rules (Known Hosts):** right-click any host (or click **Action Rule…** inside Edit Device) to pick **Inherit**, **Mute**, or **Custom** (overrides global ignore toggles — e.g. ignore all `mobile` except one VIP phone — with optional event & channel overrides), tagged `MUTE` / `RULE` in the table, managed in **Options → Event Actions**, and available on CLI via `--host-rule`.
  - **Native Sound Alert** (`user32.dll!MessageBeep` — distinct info/warn/alert chimes, zero console flash).
  - **HTTP Webhook** (`POST`, 6s timeout) supporting **Generic JSON**, **Discord**, **Slack**, and **ntfy.sh** formats plus optional Bearer / `X-ProbeWire-Token` auth secret.
  - **Silent Custom Script / Command** (`CREATE_NO_WINDOW`, 15s timeout) with newline-sanitized placeholders (`{event}`, `{severity}`, `{ip}`, `{mac}`, `{name}`, `{vendor}`, `{details}`, `{cycle}`).
  - **Test Sound / Webhook / Script** buttons, **Recent Action Log** (last 50 deliveries), and a subtle **`Actions: ...`** pill in the Monitor status strip when enabled.
  - **CLI:** `probewire-cli watch --sound --webhook <URL> --webhook-format <fmt> --webhook-token <secret> --script <cmd> --on-events "..."` and standalone `probewire-cli action-test`.
- **Quick Edit Device Dialog**: double-clicking any host's **Name / Title** cell opens a small themed dialog to edit Alias, Group, Device Type (Auto-detect/presets/custom), Color Tag, and Notes (`Enter` / `Ctrl+Enter` to save).

### Fixed
- **Reliable double-click on Monitor rows**: replaced full `tbody.innerHTML` rebuild on row click with in-place `.selected` toggling so native `dblclick` always fires on both **IP Address** (opens most probable web port) and **Name / Title** (opens Edit Device dialog).
- **`About` header button**: updated tab selectors in `main.js` to `.app-header .tab[data-tab]` so `About` opens and highlights properly after the top-down header refactor.

## [0.5.0] - 2026-12-25
### Added
- **Native Windows WLAN Analyzer** (`internal/discovery/wlan`, **OPERATE → Wi-Fi**, CLI `wifi`):
  - Direct `wlanapi.dll` integration (zero drivers): enumerates Wi-Fi adapters, active connection health (SSID, BSSID, vendor, band, channel, width, RSSI dBm, signal %, Rx/Tx Mbps, security), and full nearby BSS list.
  - Raw **802.11 Information Element parser** (`ie_parse.go`): extracts channel width (`20/40/80/160/320 MHz`), Wi-Fi generation (`Wi-Fi 4 / 5 / 6 / 6E / 7`), WPA2/WPA3/Enterprise security, and BSS Load (`stationCount` & `channelUtilPct`).
  - **Channel Congestion & Best-Channel Advisor** across **2.4 / 5 / 6 GHz** (accounts for 2.4 GHz channel overlap & signal weighting).
  - **Auto-Refresh**, live **RSSI sparkline**, **Roaming Log** (BSSID switches), **CSV export**, and a calm, transparent **Windows 11 Location privacy notice** explaining *why* Windows gates BSSID scans (100% local, zero GPS, LAN tools unaffected) with one-click **`Open Location Settings`** (`ms-settings:privacy-location`).
  - **CLI commands:** `probewire-cli wifi [scan|status|channels] [--active=true] [--band 2.4|5|6] [--format table|json]`.
- **Top-Down Navigation & Shaded Control Groups**:
  - Restructured header into **Global → Context → Content** (`PW ProbeWire` + `Monitor` / `Wi-Fi` / `Events` / `Tools` + global `Diag` / `Options…` / `Light` / `About`).
  - Moved LAN controls directly inside **Monitor**, grouped into subtle shaded **`TARGET`**, **`SCAN`** (`Depth` + `Scan` + `Watch` + `Export`), and **`SITE`** (`Default (Temp)`) islands; added a pulsing live Watch dot on the `Monitor` tab when running in the background.
- **Inline `?` Help Popovers**: reusable click-to-open `?` explanation popovers beside `TARGET`, `Depth` (Quick/Standard/Deep/Custom table), `Scan / Watch`, `SITE`, `Group by Color`, Wi-Fi `Auto`, `Channel Congestion`, and `IP Conflict Detector`.
- **Double-Click IP → Default Browser**: opens the host's most probable web admin port (`8006`, `8123`, `5001`, `5000`, `8443`, `9443`, `8080`, `8081`, `8000`, `3000`, `81`, `80`, `443`).

### Fixed
- **Full Wi-Fi radio sweep completion** (`wlan_windows.go`): listens for Windows' `wlan_notification_acm_scan_complete` notification (up to 4.5s) instead of a fixed 1.1s sleep, fixing partial mid-sweep BSS lists on Realtek/Intel adapters.
- **Accurate 2.4 GHz channel width** (`ie_parse.go`): reads operating width from Operation IEs (`61`, `192`, `255/106`) rather than capability flags, clamps `2.4 GHz` max width to `40 MHz`, and keeps an isolated connected AP recommended on standard channels.
- **Eliminated flashing console windows** (`internal/executil`): added `HideWindow: true` + `CREATE_NO_WINDOW` to background `netsh`, `wevtutil`, `ipconfig`, and `cmd /c start` calls.
- **OUI double-count fix** (`internal/fingerprint/oui.go`): `OUICount()` counts unique keys across embedded + custom overlays (`59,220` instead of `118,440`).
- **Build scripts & single `dist\` output**: added `$LASTEXITCODE` checks in `scripts/build-cli.ps1` and `scripts/build-gui.ps1`, removed stale `build\bin\probewire.exe` staging output, updated CLI usage header to `v0.5.0`, and fixed `.ch-bar-row` label wrapping (`Ch 11 ★`).

## [0.4.0] - 2026-12-25
### Added
- **New spotless blue/white `PW` logo** across the entire app (dedicated dark-mode and light-mode transparent marks preserving the blue `P`, plus `assets/logo.png`, `build/appicon.png`, and multi-res `build/windows/icon.ico`).
- **Portable Network Fingerprints** (`internal/netfp`, **Options → Network Fingerprints**):
  - Deterministic ID (`fp-xxxxxxxx`) computed from Gateway IP + Gateway MAC + CIDR + optional Wi-Fi SSID.
  - Stored directly beside the executable (`probewire-fingerprints.json`, portable across PCs/USB).
  - Auto-match on scan to recall saved aliases, remarks, groups, colors, and type overrides; supports naming, site remarks, `Keep`/`Unkeep`, `Discard`, `Clear Unkept`, `Discard All`, status-bar badge, and CLI `fingerprint`.
- **IP Conflict Detection & Safe Remediation** (`internal/conflict`, **Tools**, right-click menu, **Host Diagnostic**, CLI `conflict`):
  - Multi-sample active `SendARP` + ICMP TTL stack flip detection (zero packet spoofing).
  - Windows System Event Log check (**Event ID `4199`** duplicate IPv4 records).
  - Live `IP CONFLICT` detection inside **Host Diagnostic** + safe one-click **Renew DHCP Lease** (`ipconfig /renew`) and **Open Gateway Admin**.
- **Auto-Appearing Watch Reliability Indicator**: tracks per-host seen/total Watch sweeps and automatically reveals the sortable, color-coded **`Rel.`** column once `Reliability Min Runs` (default `5`, configurable `3–50`) is reached; also shown in Inspector and CSV export.
- **Color Grouping Column** immediately after `State` (8 swatches, inline picker, right-click row, Inspector selector, **Group by Color** toggle) and **inline manual `Type` editing** (`Auto-detect` + 13 presets + custom types).
- **Multi-select `Filters ▾` popover** with live counts and mini search for `State`, `Type`, `Vendor`, `Name`, and `Color`.
- **Dedicated Two-Pane `Options…` Window (`Ctrl+,`)** (`General`, `Scanning`, `Monitoring`, `Network Profiles`, `Network Fingerprints`, `Persistence & Data`, `OUI Database`) with **opt-in cross-run persistence** and **Backup Export/Import JSON**.
- **Host Diagnostic Window** (floating, draggable, continuous/counted ICMP + Layer-2 ARP + TCP check with reliability %, jitter, sparkline, and `came_online` / `went_offline` alerts for any IP — including offline/non-existing hosts).
- **Zero-jump Operations Strip**, **full-row Watch highlights**, **resolution-aware responsive layout** (`min 620×480`), updated [README.md](README.md) with screenshot, and full [docs/USER_GUIDE.md](docs/USER_GUIDE.md).

## [0.3.0] - 2026-12-25
### Added
- **Continuous Network Monitoring & Change Detection** (`internal/monitor`, GUI **Watch** mode, CLI `watch`):
  - Non-overlapping timed sweep loop with live countdown (`15s` / `30s` / `60s` / `2m` / `5m` / `10m` or custom seconds).
  - **Hysteresis / offline grace cycles** (`MISSING 1/N` before `OFFLINE`) to avoid Wi-Fi sleep flapping.
  - Detects `NEW_HOST`, `HOST_ONLINE`, `HOST_MISSING`, `HOST_OFFLINE`, `IP_CHANGED`, `MAC_CHANGED`, `PORT_OPENED`, `PORT_CLOSED`, and `DUP_MAC`.
  - **Lock / Reset Baseline** control to mark the current network as known state.
  - Dedicated **Events** view with filters, unread badge, Mark Read, Clear, and CSV/JSON export, plus extensible `ActionHook` for future automated actions on new/lost devices.
- **Leveled Navigation Hierarchy:** clear visual grouping into **OPERATE** (`Monitor`, `Events`), **UTILITIES** (`Tools`), **SETUP** (`Configure` → `Scan Profile`, `Monitor Rules`, `Application`), and **About**.

## [0.2.0] - 2026-12-25
### Added
- Embedded **59,220-entry IEEE OUI database** (MA-L / MA-M / MA-S longest-prefix match, ~612 KB gzipped) plus online `Update OUI Database` action.
- **Two-phase scalable engine** supporting CIDRs up to `/16`, IP ranges (`192.168.1.1-50`), multi-target lists, exclusions, retries, and `Alive-only SendARP` mode.
- **Targeted multi-protocol discovery & fingerprinting** (zero extra drivers):
  - mDNS / DNS-SD (`224.0.0.251:5353`) and SSDP / UPnP (`239.255.255.250:1900` + XML metadata) running in parallel with Phase 1.
  - NetBIOS Node Status (`UDP 137`) hostname/workgroup resolution.
  - HTTP/HTTPS `<title>` & `Server`, TLS cert CN/Issuer, SSH banner, and RTSP server banner probing.
  - ICMP TTL capture & OS hint, **duplicate-MAC conflict detection**, and confidence-scored device classification with human-readable reasons.
- **Scan Profiles** (`Quick`, `Standard`, `Deep`, `Custom`), **Port Presets** (`None`, `Quick`, `Web`, `Remote`, `IoT`, `Top 50`, `Custom`), and scan-time vendor/type filters.
- **Persistent local annotations** (alias, group, device-type override, notes) saved by MAC in `%AppData%\probewire\state.json` (or portable `probewire-data.json` beside the executable).
- **Built-in utilities** in both GUI and CLI: Ping latency test, Wake-on-LAN magic packet, offline IEEE MAC/OUI lookup, IPv4 subnet calculator, plus RDP/SMB/SSH quick launchers.
- **Classic desktop GUI redesign**: flat standardized Neutral Dark & Neutral Light themes, compact toolbar, tabbed workspace (`Devices`, `Scan Options`, `Tools`, `Settings`), high-density sortable zebra grid, right-click context menu, and tabbed host inspector (`Overview`, `Services`, `Ports`, `Notes`).

## [0.1.0] - 2026-12-25
### Added
- Initial project architecture: shared core engine powering both desktop GUI (`probewire.exe`) and headless CLI (`probewire-cli.exe`).
- Native Windows network adapter discovery (IP, subnet CIDR, gateway, MAC, interface type).
- Multi-method LAN discovery without extra drivers or admin rights:
  - Native Windows `IcmpSendEcho` ping sweep with exact RTT measurement.
  - Native Windows `SendARP` + ARP cache reader (`GetIpNetTable`) for accurate MAC discovery.
  - Fast optional TCP quick-port probe fallback (`22, 53, 80, 135, 139, 445, 443, 554, 1883, 3389, 8080, 8443, 9100`).
  - Reverse DNS (PTR) hostname resolution.
- Offline IEEE OUI vendor lookup with randomized/locally-administered MAC detection and initial device type heuristics.
- Dark-mode desktop GUI (Wails v2) with live scan progress, streaming host rows, search/filter, sorting, host inspector drawer, copy actions, and CSV/JSON export.
- Headless CLI (`adapters`, `scan`, `version`) with `table`, `json`, and `csv` output formats.

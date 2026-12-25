# probewire

Fast, portable LAN & WLAN discovery utility for Windows — built with **Go + Wails**, zero extra drivers required.

> Status: **v0.1.0** (MVP — LAN Discovery + Dark GUI + CLI)

## Features (v0.1.0)
- **Zero-driver Windows scanning** (no Npcap or admin required):
  - Native `IcmpSendEcho` ping sweep with accurate RTT (ms)
  - Native `SendARP` + `GetIpNetTable` ARP table resolution
  - Fast TCP quick-port probe fallback to catch ICMP-stealth devices & surface key open ports
  - Reverse DNS (PTR) hostname resolution
- **Offline OUI Vendor Lookup** + **Randomized MAC** detection + device category heuristics
- **Modern Dark-Mode GUI** (`probewire.exe`) with live streaming results, instant search/filter, sortable columns, host inspector drawer, quick copy/open actions, and CSV/JSON export
- **Headless CLI** (`probewire-cli.exe`) sharing the exact same discovery engine

## CLI Usage
```powershell
.\probewire-cli.exe version
.\probewire-cli.exe adapters
.\probewire-cli.exe scan
.\probewire-cli.exe scan --cidr 192.168.1.0/24 --ports --format json --out scan.json
.\probewire-cli.exe scan --cidr 192.168.1.0/24 --format csv --out scan.csv
```

## Build from Source (Windows)
```powershell
# CLI
.\scripts\build-cli.ps1

# GUI (requires Wails CLI + Node.js)
.\scripts\build-gui.ps1

# Release bundle (CLI + GUI)
.\scripts\build-release.ps1
```

## Roadmap
- **v0.1.0** — Core LAN discovery (ARP, ICMP, TCP quick ports, rDNS, OUI), dark GUI, CLI, CSV/JSON export
- **v0.2.0** — mDNS/DNS-SD, SSDP/UPnP, NetBIOS, WS-Discovery, SQLite history, custom aliases & device groups
- **v0.3.0** — Native Windows WLAN Analyzer (`wlanapi.dll`): 2.4/5/6 GHz channels, RSSI sparklines, overlap chart, best channel advisor
- **v0.4.0** — User utilities (Wake-on-LAN, live ping monitor, traceroute, full port scanner, SSH/RDP/SMB/HTTP launchers) + watch mode & toast alerts
- **v0.5.0** — Topology map, diff events timeline, portable mode, automated GitHub Releases workflow
- **v1.0.0** — Optional Npcap passive sniffing, SNMP enrichment, installer & auto-update check

## License
Licensed under the **Apache License 2.0** — see [LICENSE](LICENSE).

Created by **Nikos Georgousis** — *Hand Water Pump* · https://github.com/limbo666/ProbeWire

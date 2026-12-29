package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/probewire/probewire/internal/actions"
	"github.com/probewire/probewire/internal/autostart"
	"github.com/probewire/probewire/internal/bgwatch"
	"github.com/probewire/probewire/internal/conflict"
	"github.com/probewire/probewire/internal/core"
	"github.com/probewire/probewire/internal/diag"
	"github.com/probewire/probewire/internal/diff"
	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/monitor"
	"github.com/probewire/probewire/internal/netdiag"
	"github.com/probewire/probewire/internal/report"
	"github.com/probewire/probewire/internal/security"
	"github.com/probewire/probewire/internal/snmp"
	"github.com/probewire/probewire/internal/topology"
	"github.com/probewire/probewire/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	eng := core.NewEngine()
	cmd := strings.ToLower(os.Args[1])

	switch cmd {
	case "version", "-v", "--version":
		fmt.Printf("probewire v%s (%s) — OUI entries: %d\n", version.Version, version.Commit, eng.OUICount())

	case "wifi":
		sub := "scan"
		rest := os.Args[2:]
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			sub = strings.ToLower(rest[0])
			rest = rest[1:]
		}
		fs := flag.NewFlagSet("wifi", flag.ExitOnError)
		active := fs.Bool("active", true, "Trigger active Wi-Fi radio scan before reading BSS list")
		bandFilter := fs.String("band", "", "Filter band: 2.4 | 5 | 6")
		format := fs.String("format", "table", "Output format: table | json")
		_ = fs.Parse(rest)

		rep := eng.ScanWiFi(*active)
		if rep.PermissionDenied {
			fmt.Fprintln(os.Stderr, "Wi-Fi scan paused — Windows Location access is off (OS error 5).")
			fmt.Fprintln(os.Stderr, "Why: Windows 11 treats nearby Wi-Fi BSSIDs (router MACs) as location-sensitive")
			fmt.Fprintln(os.Stderr, "     and blocks wlanapi.dll & netsh wlan unless desktop Location access is enabled.")
			fmt.Fprintln(os.Stderr, "Privacy: ProbeWire never reads GPS, calculates location, or sends data off your PC.")
			fmt.Fprintln(os.Stderr, "Note: All LAN commands (scan, watch, diag, conflict, ping, wol, oui) work without it.")
			fmt.Fprintln(os.Stderr, "Enable temporarily: start ms-settings:privacy-location")
			os.Exit(2)
		}
		if rep.ErrorMessage != "" {
			fatal(fmt.Errorf("%s", rep.ErrorMessage))
		}
		if strings.ToLower(*format) == "json" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Println(string(data))
			return
		}
		switch sub {
		case "status":
			if rep.Connection == nil {
				fmt.Println("No active Wi-Fi connection.")
				return
			}
			c := rep.Connection
			fmt.Printf("Interface: %s\nSSID:      %s\nBSSID:     %s (%s)\nBand/Ch:   %s  Ch %d (%d MHz)\nSignal:    %d dBm (%d%%)\nLink Rate: Rx %.0f Mbps / Tx %.0f Mbps\nGen/PHY:   %s (%s)\nSecurity:  %s\n",
				c.InterfaceDesc, c.SSID, c.BSSID, c.Vendor, c.Band, c.Channel, c.WidthMHz,
				c.RSSIdBm, c.SignalPct, c.RxRateMbps, c.TxRateMbps, c.WiFiGen, c.PHYType, c.Security)
		case "channels":
			for _, b := range rep.Bands {
				if *bandFilter != "" && !strings.HasPrefix(b.Band, *bandFilter) {
					continue
				}
				fmt.Printf("\n=== %s (%d APs) — Recommended channel: %d ===\n", b.Band, b.APCount, b.RecommendedChannel)
				w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
				fmt.Fprintln(w, "CH\tFREQ\tAPs\tOVERLAP\tSTRONGEST\tUTIL%\tSCORE\tNOTE")
				for _, ch := range b.Channels {
					note := ""
					if ch.Recommended {
						note = "BEST"
					}
					sig := "-"
					if ch.StrongestRSSI != 0 {
						sig = fmt.Sprintf("%d dBm", ch.StrongestRSSI)
					}
					fmt.Fprintf(w, "%d\t%d\t%d\t%d\t%s\t%d%%\t%.1f\t%s\n",
						ch.Channel, ch.CenterFreqMHz, ch.APCount, ch.OverlapCount, sig, ch.AvgUtilPct, ch.CongestionScore, note)
				}
				_ = w.Flush()
			}
		default:
			if rep.Connection != nil {
				c := rep.Connection
				fmt.Printf("Connected: %s (%s) — %s Ch %d (%dMHz) %d dBm (%d%%) %s\n\n",
					c.SSID, c.BSSID, c.Band, c.Channel, c.WidthMHz, c.RSSIdBm, c.SignalPct, c.Security)
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "SSID\tBSSID\tVENDOR\tBAND\tCH\tWIDTH\tRSSI\tQUAL\tGEN\tSECURITY")
			for _, ap := range rep.AccessPoints {
				if *bandFilter != "" && !strings.HasPrefix(ap.Band, *bandFilter) {
					continue
				}
				ssid := ap.SSID
				if ap.IsConnected {
					ssid += " *"
				}
				vendor := ap.Vendor
				if len(vendor) > 22 {
					vendor = vendor[:21] + "…"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%dMHz\t%d dBm\t%d%%\t%s\t%s\n",
					ssid, ap.BSSID, vendor, ap.Band, ap.Channel, ap.WidthMHz, ap.RSSIdBm, ap.SignalPct, ap.WiFiGen, ap.Security)
			}
			_ = w.Flush()
			fmt.Printf("\nScanned %s in %dms — %d AP(s) visible.\n", rep.ActiveInterface, rep.DurationMs, len(rep.AccessPoints))
		}

	case "fingerprint":
		det, err := eng.NetFP.Detect("")
		if err != nil {
			fatal(err)
		}
		fmt.Printf("ID:          %s\nAdapter:     %s\nCIDR:        %s\nGateway IP:  %s\nGateway MAC: %s\nWi-Fi SSID:  %s\nKnown:       %v\nName:        %s\nKept:        %v\nStore File:  %s\n",
			det.ID, det.Adapter, det.CIDR, emptyDash(det.GatewayIP), emptyDash(det.GatewayMAC),
			emptyDash(det.SSID), det.Known, emptyDash(det.Name), det.Keep, eng.NetFP.Path())

	case "adapters":
		adapters, err := eng.ListAdapters()
		if err != nil {
			fatal(err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tTYPE\tIP\tMASK\tCIDR\tRANGE\tGATEWAY\tHOSTS")
		for _, a := range adapters {
			rng := "—"
			if a.FirstIP != "" && a.LastIP != "" {
				rng = a.FirstIP + "-" + a.LastIP
			}
			id := a.ID
			if id == "" {
				id = a.Name
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\n",
				id, a.Type, a.IP, a.Mask, a.CIDR, rng, emptyDash(a.Gateway), a.HostCount)
		}
		_ = w.Flush()

	case "oui":
		fs := flag.NewFlagSet("oui", flag.ExitOnError)
		online := fs.Bool("online", false, "Cross-reference against online registries (maclookup.app & macvendors.com)")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli oui <MAC> [--online]"))
		}
		macArg := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		vendor, isRand := eng.LookupMAC(macArg)
		fmt.Printf("MAC:        %s\nVendor:     %s\nRandomized: %v\nOUI DB:     %d entries\n",
			macArg, vendor, isRand, eng.OUICount())
		if *online {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			xc := fingerprint.CheckVendorOnline(ctx, macArg, vendor)
			fmt.Println("\nOnline Cross-Reference:")
			for _, m := range xc.Matches {
				if m.Found {
					extra := strings.TrimSpace(strings.Join([]string{m.BlockType, m.Country, m.Updated}, " · "))
					if extra != "" {
						extra = " (" + extra + ")"
					}
					fmt.Printf("  %-15s %s%s\n", m.Source+":", m.Vendor, extra)
				} else if m.Error != "" {
					fmt.Printf("  %-15s ERROR (%s)\n", m.Source+":", m.Error)
				} else {
					fmt.Printf("  %-15s not found\n", m.Source+":")
				}
			}
			if xc.Different {
				fmt.Printf("Result:     DIFFERENT (best online: %s)\n", xc.BestOnline)
			} else if xc.BestOnline != "" {
				fmt.Println("Result:     MATCHES local IEEE OUI")
			}
		}

	case "subnet":
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli subnet <CIDR>"))
		}
		info, err := eng.CalcSubnet(os.Args[2])
		if err != nil {
			fatal(err)
		}
		fmt.Printf("CIDR:     %s\nNetwork:  %s\nMask:     %s (wildcard %s)\nRange:    %s - %s\nBroadcast:%s\nUsable:   %d (total %d)\nPrivate:  %v\n",
			info.CIDR, info.Network, info.Mask, info.Wildcard,
			info.FirstUsable, info.LastUsable, info.Broadcast,
			info.UsableHosts, info.TotalIPs, info.IsPrivate)

	case "trace":
		fs := flag.NewFlagSet("trace", flag.ExitOnError)
		maxHops := fs.Int("hops", 20, "Maximum TTL hops (1-40)")
		timeoutMs := fs.Int("timeout", 800, "Per-hop timeout (ms)")
		format := fs.String("format", "table", "Output format: table | json")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli trace <host|IP> [--hops 20] [--timeout 800] [--format table|json]"))
		}
		target := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		res, err := netdiag.Traceroute(ctx, target, *maxHops, time.Duration(*timeoutMs)*time.Millisecond, nil)
		if err != nil {
			fatal(err)
		}
		if strings.ToLower(*format) == "json" {
			data, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(data))
		} else {
			fmt.Printf("Traceroute to %s (%s), max %d hops:\n", res.Target, res.TargetIP, res.MaxHops)
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "HOP\tIP\tRTT\tSCOPE\tHOST")
			for _, h := range res.Hops {
				if h.TimedOut {
					fmt.Fprintf(w, "%d\t*\t—\t—\t(timeout)\n", h.Hop)
					continue
				}
				scope := "public"
				if h.IsPrivate {
					scope = "private"
				}
				fmt.Fprintf(w, "%d\t%s\t%.1f ms\t%s\t%s\n", h.Hop, h.IP, h.RTTMs, scope, emptyDash(h.Hostname))
			}
			_ = w.Flush()
		}

	case "dns":
		fs := flag.NewFlagSet("dns", flag.ExitOnError)
		domain := fs.String("domain", "example.com", "Domain name to query")
		server := fs.String("server", "", "Optional custom DNS server IP")
		gw := fs.String("gateway", "", "Optional router/gateway DNS IP")
		format := fs.String("format", "table", "Output format: table | json")
		_ = fs.Parse(os.Args[2:])
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		rep := netdiag.BenchmarkDNS(ctx, *domain, *gw, *server, 1200*time.Millisecond)
		if strings.ToLower(*format) == "json" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Println(string(data))
		} else {
			fmt.Printf("DNS Benchmark for %s\n", rep.Domain)
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "LABEL\tSERVER\tRTT\tSTATUS\tANSWERS")
			for _, r := range rep.Results {
				if !r.OK {
					fmt.Fprintf(w, "%s\t%s\t—\tERR\t%s\n", r.Label, r.Server, r.Error)
					continue
				}
				fmt.Fprintf(w, "%s\t%s\t%.1f ms\tOK\t%s\n", r.Label, r.Server, r.RTTMs, strings.Join(r.Answers, ", "))
			}
			_ = w.Flush()
			if rep.Fastest != "" {
				fmt.Printf("Fastest: %s\n", rep.Fastest)
			}
			if rep.Note != "" {
				fmt.Printf("Note: %s\n", rep.Note)
			}
		}

	case "security":
		fs := flag.NewFlagSet("security", flag.ExitOnError)
		fromFile := fs.String("from", "", "Saved ProbeWire JSON scan file (runs live quick scan if omitted)")
		noUPnP := fs.Bool("no-upnp", false, "Skip router UPnP port-forward check")
		format := fs.String("format", "table", "Output format: table | json")
		_ = fs.Parse(os.Args[2:])
		var hosts []models.Host
		if *fromFile != "" {
			raw, err := os.ReadFile(*fromFile)
			if err != nil {
				fatal(err)
			}
			var sum models.ScanSummary
			if err := json.Unmarshal(raw, &sum); err == nil && len(sum.Hosts) > 0 {
				hosts = sum.Hosts
			} else if err := json.Unmarshal(raw, &hosts); err != nil {
				fatal(fmt.Errorf("could not parse %s as scan JSON", *fromFile))
			}
		} else {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			sum, err := eng.Scan(ctx, eng.ProfileConfig("standard"), lan.Callbacks{})
			if err != nil {
				fatal(err)
			}
			hosts = sum.Hosts
		}
		upnpRep := security.UPnPReport{Mappings: []security.PortMapping{}, Note: "Skipped."}
		if !*noUPnP {
			uCtx, uCancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer uCancel()
			upnpRep = security.DiscoverUPnP(uCtx, 2000*time.Millisecond)
		}
		rep := security.AuditHosts(hosts, upnpRep)
		if strings.ToLower(*format) == "json" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Println(string(data))
		} else {
			fmt.Printf("Security Score: %d/100  (high=%d medium=%d low=%d, hosts=%d)\n", rep.Score, rep.HighCount, rep.MediumCount, rep.LowCount, rep.HostCount)
			if upnpRep.Found {
				fmt.Printf("UPnP IGD: %s  External IP: %s  Active forwards: %d\n", upnpRep.RouterName, emptyDash(upnpRep.ExternalIP), len(upnpRep.Mappings))
			} else {
				fmt.Printf("UPnP IGD: %s\n", upnpRep.Note)
			}
			if len(rep.Findings) > 0 {
				w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
				fmt.Fprintln(w, "\nSEV\tIP\tPORT\tFINDING")
				for _, f := range rep.Findings {
					p := "—"
					if f.Port > 0 {
						p = strconv.Itoa(f.Port)
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", strings.ToUpper(f.Severity), emptyDash(f.IP), p, f.Title)
				}
				_ = w.Flush()
			}
		}

	case "report":
		fs := flag.NewFlagSet("report", flag.ExitOnError)
		fromFile := fs.String("from", "", "Saved ProbeWire JSON scan file")
		title := fs.String("title", "Network Audit Report", "Report title")
		withSec := fs.Bool("security", true, "Include LAN Security & UPnP section")
		outFile := fs.String("out", "probewire-report.html", "Output HTML report path")
		_ = fs.Parse(os.Args[2:])
		var sum models.ScanSummary
		if *fromFile != "" {
			raw, err := os.ReadFile(*fromFile)
			if err != nil {
				fatal(err)
			}
			if err := json.Unmarshal(raw, &sum); err != nil || len(sum.Hosts) == 0 {
				var hs []models.Host
				if err2 := json.Unmarshal(raw, &hs); err2 != nil {
					fatal(fmt.Errorf("could not parse %s as scan JSON", *fromFile))
				}
				sum.Hosts = hs
			}
		} else {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			var err error
			sum, err = eng.Scan(ctx, eng.ProfileConfig("standard"), lan.Callbacks{})
			if err != nil {
				fatal(err)
			}
		}
		var secPtr *security.AuditReport
		if *withSec {
			uCtx, uCancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer uCancel()
			sec := security.AuditHosts(sum.Hosts, security.DiscoverUPnP(uCtx, 1800*time.Millisecond))
			secPtr = &sec
		}
		htmlBytes, err := report.BuildHTML(report.Data{
			Title:    *title,
			Version:  version.Version,
			CIDR:     sum.Targets,
			Summary:  sum,
			Hosts:    sum.Hosts,
			Security: secPtr,
		})
		if err != nil {
			fatal(err)
		}
		if err := export.WriteFile(*outFile, htmlBytes); err != nil {
			fatal(err)
		}
		fmt.Printf("Saved printable HTML report (%d bytes) to %s\n", len(htmlBytes), *outFile)

	case "wol":
		fs := flag.NewFlagSet("wol", flag.ExitOnError)
		bcast := fs.String("broadcast", "255.255.255.255", "Broadcast address")
		port := fs.Int("port", 9, "UDP port")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli wol <MAC> [--broadcast 255.255.255.255] [--port 9]"))
		}
		mac := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		if err := eng.WakeOnLAN(mac, *bcast, *port); err != nil {
			fatal(err)
		}
		fmt.Printf("Sent Wake-on-LAN magic packet to %s (%s:%d)\n", mac, *bcast, *port)

	case "snmp":
		fs := flag.NewFlagSet("snmp", flag.ExitOnError)
		community := fs.String("community", "public", "Read-only SNMP v1/v2c community string")
		timeoutMs := fs.Int("timeout", 1200, "Per-request timeout (ms)")
		showIf := fs.Bool("interfaces", false, "Walk MIB-2 interface table (ifTable)")
		showFDB := fs.Bool("fdb", false, "Walk Bridge-MIB MAC-to-port forwarding table")
		showLLDP := fs.Bool("lldp", false, "Walk LLDP-MIB neighbor uplink table")
		showARP := fs.Bool("arp", false, "Walk MIB-2 router ARP table (ipNetToMediaPhysAddress)")
		format := fs.String("format", "table", "Output format: table | json")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli snmp <IP> [--community public] [--timeout 1200] [--interfaces] [--fdb] [--lldp] [--arp] [--format table|json]"))
		}
		ip := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, ok, err := snmp.Query(ctx, ip, *community, time.Duration(*timeoutMs)*time.Millisecond, *showIf)
		if err != nil {
			fatal(err)
		}
		if !ok {
			fmt.Printf("No SNMP v1/v2c response from %s\n", ip)
			os.Exit(1)
		}
		if strings.ToLower(*format) == "json" {
			data, _ := json.MarshalIndent(info, "", "  ")
			fmt.Println(string(data))
		} else {
			fmt.Printf("IP:          %s (SNMP %s)\n", info.IP, info.Version)
			if info.SysName != "" {
				fmt.Printf("sysName:     %s\n", info.SysName)
			}
			if info.SysDescr != "" {
				fmt.Printf("sysDescr:    %s\n", info.SysDescr)
			}
			if info.SysUpTime != "" {
				fmt.Printf("sysUpTime:   %s\n", info.SysUpTime)
			}
			if info.SysLocation != "" {
				fmt.Printf("sysLocation: %s\n", info.SysLocation)
			}
			if info.SysContact != "" {
				fmt.Printf("sysContact:  %s\n", info.SysContact)
			}
			if info.PageCount > 0 {
				fmt.Printf("Page Count:  %d\n", info.PageCount)
			}
			if len(info.Interfaces) > 0 {
				fmt.Printf("\nInterfaces (%d):\n", len(info.Interfaces))
				w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
				fmt.Fprintln(w, "IDX\tNAME\tSTATE\tSPEED\tMAC")
				for _, it := range info.Interfaces {
					st := "down"
					if it.OperUp {
						st = "up"
					}
					spd := "—"
					if it.SpeedBps > 0 {
						spd = fmt.Sprintf("%d Mbps", it.SpeedBps/1_000_000)
					}
					fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", it.Index, it.Name, st, spd, it.MAC)
				}
				_ = w.Flush()
			}
		}
		if *showFDB || *showLLDP {
			sCtx, sCancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer sCancel()
			links, lok, _ := snmp.DiscoverSwitchLinks(sCtx, ip, *community, time.Duration(*timeoutMs)*time.Millisecond)
			if lok {
				if *showLLDP && len(links.LLDP) > 0 {
					fmt.Printf("\nLLDP Neighbors (%d):\n", len(links.LLDP))
					for _, n := range links.LLDP {
						fmt.Printf("  %s -> %s (%s) [%s]\n", n.LocalPort, n.SysName, n.PortID, n.ChassisID)
					}
				}
				if *showFDB && len(links.FDB) > 0 {
					fmt.Printf("\nBridge-MIB MAC Table (%d):\n", len(links.FDB))
					for _, f := range links.FDB {
						fmt.Printf("  %s -> %s\n", f.MAC, f.PortName)
					}
				}
			} else {
				fmt.Println("\nNo Bridge-MIB / LLDP-MIB data returned.")
			}
		}
		if *showARP {
			aCtx, aCancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer aCancel()
			entries, aok, _ := snmp.WalkRouterARP(aCtx, ip, *community, time.Duration(*timeoutMs)*time.Millisecond)
			if aok && len(entries) > 0 {
				fmt.Printf("\nRouter ARP Table (%d entries):\n", len(entries))
				w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
				fmt.Fprintln(w, "IP\tMAC")
				for _, e := range entries {
					fmt.Fprintf(w, "%s\t%s\n", e.IP, e.MAC)
				}
				_ = w.Flush()
			} else {
				fmt.Println("\nNo router ARP table (ipNetToMediaPhysAddress) entries returned.")
			}
		}

	case "topology":
		fs := flag.NewFlagSet("topology", flag.ExitOnError)
		fromFile := fs.String("from", "", "Build topology from a saved ProbeWire JSON scan file instead of scanning live")
		profile := fs.String("profile", "standard", "Scan profile when running live: quick | standard | deep")
		targets := fs.String("targets", "", "Optional target CIDR/range when running live")
		snmpSwitch := fs.String("snmp-switch", "", "Optional managed switch IP to walk Bridge-MIB/LLDP-MIB for real port links")
		community := fs.String("community", "public", "Read-only SNMP community string for --snmp-switch")
		format := fs.String("format", "tree", "Output format: tree | json | dot")
		outFile := fs.String("out", "", "Optional output file path")
		_ = fs.Parse(os.Args[2:])

		var hosts []models.Host
		var gw, cidr, label string
		if *fromFile != "" {
			loaded, lbl, err := diff.LoadHosts(*fromFile)
			if err != nil {
				fatal(err)
			}
			hosts = loaded
			label = lbl
			for _, h := range hosts {
				if h.IsGateway {
					gw = h.IP
					break
				}
			}
		} else {
			cfg := eng.ProfileConfig(*profile)
			if *targets != "" {
				cfg.Targets = *targets
			} else if ads, err := eng.ListAdapters(); err == nil && len(ads) > 0 {
				cfg.Targets = ads[0].CIDR
				cfg.AdapterName = ads[0].Name
				gw = ads[0].Gateway
				cidr = ads[0].CIDR
			}
			if cfg.Targets == "" {
				fatal(fmt.Errorf("no target subnet detected; pass --targets or --from <scan.json>"))
			}
			if cidr == "" {
				cidr = cfg.Targets
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			summary, err := eng.Scan(ctx, cfg, lan.Callbacks{})
			if err != nil {
				fatal(err)
			}
			hosts = summary.Hosts
			label = fmt.Sprintf("Live %s scan", *profile)
		}

		var vLinks []topology.VerifiedLink
		if *snmpSwitch != "" {
			sCtx, sCancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer sCancel()
			if sl, ok, _ := snmp.DiscoverSwitchLinks(sCtx, *snmpSwitch, *community, 1200*time.Millisecond); ok {
				for _, l := range sl.LLDP {
					vLinks = append(vLinks, topology.VerifiedLink{ParentIP: *snmpSwitch, ChildMAC: l.ChassisID, ChildName: l.SysName, PortLabel: l.LocalPort, Source: "lldp"})
				}
				for _, f := range sl.FDB {
					vLinks = append(vLinks, topology.VerifiedLink{ParentIP: *snmpSwitch, ChildMAC: f.MAC, PortLabel: f.PortName, Source: "snmp-fdb"})
				}
			}
		}
		g := topology.BuildWithOptions(hosts, topology.BuildOptions{GatewayIP: gw, CIDR: cidr, Label: label, VerifiedLinks: vLinks})
		switch strings.ToLower(*format) {
		case "json":
			data, err := g.ToJSON()
			if err != nil {
				fatal(err)
			}
			outputBytes(*outFile, data)
		case "dot":
			outputBytes(*outFile, []byte(g.ToDOT()))
		default:
			outputBytes(*outFile, []byte(g.ToASCII()))
		}

	case "diff":
		fs := flag.NewFlagSet("diff", flag.ExitOnError)
		format := fs.String("format", "table", "Output format: table | json | csv")
		showAll := fs.Bool("all", false, "Include unchanged hosts in table/csv output")
		outFile := fs.String("out", "", "Optional output file path")
		if len(os.Args) < 4 {
			fatal(fmt.Errorf("usage: probewire-cli diff <old.json> <new.json> [--format table|json|csv] [--all] [--out file]"))
		}
		oldPath, newPath := os.Args[2], os.Args[3]
		_ = fs.Parse(os.Args[4:])
		oldHosts, oldLabel, err := diff.LoadHosts(oldPath)
		if err != nil {
			fatal(err)
		}
		newHosts, newLabel, err := diff.LoadHosts(newPath)
		if err != nil {
			fatal(err)
		}
		rep := diff.Compare(oldHosts, newHosts, oldLabel, newLabel)
		switch strings.ToLower(*format) {
		case "json":
			data, err := diff.ToJSON(rep)
			if err != nil {
				fatal(err)
			}
			outputBytes(*outFile, data)
		case "csv":
			data, err := diff.ToCSV(rep, *showAll)
			if err != nil {
				fatal(err)
			}
			outputBytes(*outFile, data)
		default:
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "STATUS\tIP\tMAC\tNAME\tVENDOR\tDETAILS")
			for _, it := range rep.Items {
				if it.Status == "unchanged" && !*showAll {
					continue
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
					strings.ToUpper(it.Status), emptyDash(it.IP), emptyDash(it.MAC), emptyDash(it.Name), emptyDash(it.Vendor), it.Details)
			}
			_ = w.Flush()
			fmt.Printf("\nDiff summary: +%d added, -%d removed, ~%d changed, =%d unchanged (old=%d, new=%d)\n",
				rep.AddedCount, rep.RemovedCount, rep.ChangedCount, rep.UnchangedCount, rep.BaseCount, rep.TargetCount)
		}

	case "conflict":
		fs := flag.NewFlagSet("conflict", flag.ExitOnError)
		samples := fs.Int("samples", 5, "Number of ARP+ICMP samples (3-15)")
		winEvents := fs.Bool("win-events", false, "Also check Windows Event Log (Event ID 4199)")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli conflict <IP> [--samples 5] [--win-events]"))
		}
		target := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		rep, err := conflict.CheckIP(ctx, target, *samples)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("IP Conflict Check: %s (%d samples)\n", rep.IP, rep.Samples)
		fmt.Printf("Conflict: %v (%s)\n", rep.ConflictDetected, rep.Confidence)
		if len(rep.MACs) > 0 {
			fmt.Println("Observed MACs:")
			for _, m := range rep.MACs {
				fmt.Printf("  - %s (%s) seen %dx\n", m.MAC, m.Vendor, m.Count)
			}
		}
		if len(rep.TTLs) > 0 {
			fmt.Printf("Observed TTLs: %v\n", rep.TTLs)
		}
		for _, r := range rep.Reasons {
			fmt.Printf("Reason: %s\n", r)
		}
		fmt.Printf("Advice: %s\n", rep.Recommendation)
		if *winEvents {
			ev, _ := conflict.CheckWindowsEvent4199(ctx)
			fmt.Printf("\nWindows Event ID 4199:\n%s\n", ev)
		}

	case "diag":
		fs := flag.NewFlagSet("diag", flag.ExitOnError)
		count := fs.Int("count", 0, "Number of probes (0 = continuous)")
		intervalMs := fs.Int("interval", 1000, "Interval between probes (ms)")
		timeoutMs := fs.Int("timeout", 1000, "Per-probe timeout (ms)")
		checkARP := fs.Bool("arp", true, "Also check Layer-2 SendARP")
		tcpPort := fs.Int("port", 0, "Optional TCP port to check")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli diag <IP|host> [--count 0] [--interval 1000] [--timeout 1000] [--arp=true] [--port 80]"))
		}
		target := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		cfg := diag.Config{
			Target:     target,
			Count:      *count,
			IntervalMs: *intervalMs,
			TimeoutMs:  *timeoutMs,
			CheckARP:   *checkARP,
			TCPPort:    *tcpPort,
		}
		fmt.Printf("ProbeWire diagnostic on %s (count=%d interval=%dms arp=%v port=%d). Ctrl+C to stop.\n",
			target, cfg.Count, cfg.IntervalMs, cfg.CheckARP, cfg.TCPPort)
		st, err := diag.Run(ctx, cfg, func(s diag.Sample, st diag.Stats) {
			icmp := "timeout"
			if s.ICMPOK {
				icmp = fmt.Sprintf("%.1fms TTL=%d", s.RTTMs, s.TTL)
			}
			extra := ""
			if cfg.CheckARP {
				if s.ARPOK {
					extra += fmt.Sprintf(" ARP=%s", s.MAC)
				} else {
					extra += " ARP=-"
				}
			}
			if cfg.TCPPort > 0 {
				extra += fmt.Sprintf(" TCP:%d=%s", cfg.TCPPort, s.TCPState)
			}
			tag := "LOST"
			if s.Reachable {
				tag = "OK  "
			}
			if s.Event != "" {
				extra += " [" + strings.ToUpper(s.Event) + "]"
			}
			fmt.Printf("[%s] #%-3d %s ICMP=%-16s%s | rel=%.0f%% avg=%.1fms jitter=%.1fms\n",
				s.Timestamp.Format("15:04:05"), s.Seq, tag, icmp, extra, st.ReliabilityPct, st.AvgMs, st.JitterMs)
		})
		if err != nil {
			fatal(err)
		}
		fmt.Printf("\nVerdict: %s | Sent=%d OK=%d Lost=%d (%.1f%% loss) Min/Avg/Max=%.1f/%.1f/%.1fms Jitter=%.1fms\n",
			st.Verdict, st.Sent, st.Received, st.Lost, st.LossPct, st.MinMs, st.AvgMs, st.MaxMs, st.JitterMs)

	case "ping":
		fs := flag.NewFlagSet("ping", flag.ExitOnError)
		count := fs.Int("count", 4, "Number of echo requests")
		timeoutMs := fs.Int("timeout", 800, "Timeout per probe (ms)")
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli ping <IP> [--count 4] [--timeout 800]"))
		}
		ip := os.Args[2]
		_ = fs.Parse(os.Args[3:])
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		res, err := eng.PingHost(ctx, ip, *count, *timeoutMs)
		if err != nil {
			fatal(err)
		}
		for _, s := range res.Samples {
			if s.OK {
				fmt.Printf("Reply #%d from %s: time=%.1fms TTL=%d\n", s.Seq, res.IP, s.RTTMs, s.TTL)
			} else {
				fmt.Printf("Request #%d timed out.\n", s.Seq)
			}
		}
		fmt.Printf("Stats: sent=%d received=%d loss=%.0f%% min=%.1fms avg=%.1fms max=%.1fms\n",
			res.Sent, res.Received, res.LossPct, res.MinMs, res.AvgMs, res.MaxMs)

	case "autostart":
		sub := "status"
		if len(os.Args) >= 3 {
			sub = strings.ToLower(os.Args[2])
		}
		switch sub {
		case "on", "enable", "true":
			if err := autostart.Set(true); err != nil {
				fatal(err)
			}
			fmt.Println("Start with Windows (--tray): ENABLED")
		case "off", "disable", "false":
			if err := autostart.Set(false); err != nil {
				fatal(err)
			}
			fmt.Println("Start with Windows (--tray): DISABLED")
		default:
			if autostart.IsEnabled() {
				fmt.Println("Start with Windows (--tray): ENABLED")
			} else {
				fmt.Println("Start with Windows (--tray): DISABLED")
			}
		}

	case "guard":
		fs := flag.NewFlagSet("guard", flag.ExitOnError)
		passive := fs.Bool("passive", true, "Listen passively for mDNS/SSDP announcements (0 scan traffic)")
		hb := fs.Bool("heartbeat", true, "Run fast ARP+ICMP heartbeat on --hosts targets")
		hbSec := fs.Int("hb-sec", 10, "Seconds between heartbeats (5-120)")
		netWatch := fs.Bool("net-watch", true, "Watch OS network/interface changes")
		hostsSpec := fs.String("hosts", "", "Comma-separated known host IPs for heartbeat (default: gateway)")
		popup := fs.Bool("popup", false, "Show themed corner popup window on matching events")
		popupCorner := fs.String("popup-corner", "bottom-right", "Popup corner: bottom-right | bottom-left | top-right | top-left")
		popupSec := fs.Int("popup-sec", 6, "Popup auto-dismiss seconds")
		sound := fs.Bool("sound", false, "Play system alert chime on matching events")
		webhookURL := fs.String("webhook", "", "POST matching events to webhook URL")
		webhookFormat := fs.String("webhook-format", "generic", "Webhook format: generic | slack | discord | ntfy")
		webhookToken := fs.String("webhook-token", "", "Optional webhook bearer/token secret")
		scriptCmd := fs.String("script", "", "Run shell command template on matching events")
		onEvents := fs.String("on-events", "NEW_HOST,HOST_OFFLINE,HOST_ONLINE,MAC_CHANGED,DUP_MAC,NET_CHANGED", "Comma-separated event types that trigger actions")
		ignorePrivate := fs.Bool("ignore-private", false, "Ignore randomized/private MACs")
		ignoreTypes := fs.String("ignore-types", "", "Comma-separated device types to ignore")
		ignoreHosts := fs.String("ignore-hosts", "", "Comma-separated ignore rules")
		_ = fs.Parse(os.Args[2:])

		var targets []bgwatch.Target
		for _, ip := range splitTrim(*hostsSpec, false) {
			targets = append(targets, bgwatch.Target{IP: ip})
		}
		if len(targets) == 0 && *hb {
			if ads, err := eng.ListAdapters(); err == nil {
				for _, a := range ads {
					if a.Gateway != "" {
						targets = append(targets, bgwatch.Target{IP: a.Gateway, Name: "Gateway", DeviceType: "router"})
						break
					}
				}
			}
		}

		evList := []string{}
		for _, ev := range splitTrim(*onEvents, false) {
			evList = append(evList, strings.ToUpper(ev))
		}
		actCfg := models.ActionConfig{
			PopupEnabled:        *popup,
			PopupCorner:         *popupCorner,
			PopupDurationSec:    *popupSec,
			SoundEnabled:        *sound,
			WebhookEnabled:      *webhookURL != "",
			WebhookURL:          *webhookURL,
			WebhookFormat:       *webhookFormat,
			WebhookToken:        *webhookToken,
			ScriptEnabled:       *scriptCmd != "",
			ScriptCommand:       *scriptCmd,
			Events:              evList,
			IgnoreRandomizedMAC: *ignorePrivate,
			IgnoreTypes:         splitTrim(*ignoreTypes, true),
			IgnoreHosts:         splitTrim(*ignoreHosts, false),
		}
		disp := actions.NewDispatcher()
		g := bgwatch.NewGuard(bgwatch.Callbacks{
			GetTargets: func() []bgwatch.Target { return targets },
			OnEvent: func(ev models.ChangeEvent) {
				fmt.Printf("[%s] [%-5s] %-12s %-15s %s\n",
					ev.Timestamp.Format("15:04:05"), strings.ToUpper(ev.Severity), ev.Type, emptyDash(ev.IP), ev.Details)
				disp.Dispatch(actCfg, ev)
			},
		})
		fmt.Printf("ProbeWire Background Guard started (passive=%v heartbeat=%v/%ds (%d host) net-watch=%v). Ctrl+C to stop.\n",
			*passive, *hb, *hbSec, len(targets), *netWatch)
		g.Apply(models.BackgroundConfig{
			PassiveEnabled:   *passive,
			HeartbeatEnabled: *hb,
			HeartbeatSec:     *hbSec,
			NetChangeEnabled: *netWatch,
		})
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		<-ctx.Done()
		g.Stop()

	case "action-test":
		fs := flag.NewFlagSet("action-test", flag.ExitOnError)
		doPopup := fs.Bool("popup", false, "Test native themed corner popup window")
		popupCorner := fs.String("popup-corner", "bottom-right", "Popup corner: bottom-right | bottom-left | top-right | top-left")
		popupSec := fs.Int("popup-sec", 6, "Popup auto-dismiss seconds")
		popupTheme := fs.String("popup-theme", "dark", "Popup theme: dark | light")
		doSound := fs.Bool("sound", false, "Test native system alert chime")
		webhookURL := fs.String("webhook", "", "Test HTTP webhook URL")
		webhookFormat := fs.String("webhook-format", "generic", "Webhook format: generic | slack | discord | ntfy")
		webhookToken := fs.String("webhook-token", "", "Optional Bearer / X-ProbeWire-Token secret")
		scriptCmd := fs.String("script", "", "Test shell command template ({ip}, {mac}, {name}, {event}, {details})")
		_ = fs.Parse(os.Args[2:])

		if !*doPopup && !*doSound && *webhookURL == "" && *scriptCmd == "" {
			fatal(fmt.Errorf("specify at least one of --popup, --sound, --webhook <URL>, or --script <cmd>"))
		}
		disp := actions.NewDispatcher()
		disp.SetTheme(*popupTheme)
		cfg := models.ActionConfig{
			PopupEnabled:     *doPopup,
			PopupCorner:      *popupCorner,
			PopupDurationSec: *popupSec,
			SoundEnabled:     *doSound,
			WebhookEnabled:   *webhookURL != "",
			WebhookURL:       *webhookURL,
			WebhookFormat:    *webhookFormat,
			WebhookToken:     *webhookToken,
			ScriptEnabled:    *scriptCmd != "",
			ScriptCommand:    *scriptCmd,
		}
		if *doPopup {
			msg, err := disp.Test(context.Background(), "popup", cfg)
			if err != nil {
				fatal(err)
			}
			fmt.Printf("Popup OK: %s\n", msg)
			time.Sleep(time.Duration(*popupSec+1) * time.Second)
		}
		if *doSound {
			msg, err := disp.Test(context.Background(), "sound", cfg)
			if err != nil {
				fatal(err)
			}
			fmt.Printf("Sound OK: %s\n", msg)
		}
		if *webhookURL != "" {
			msg, err := disp.Test(context.Background(), "webhook", cfg)
			if err != nil {
				fatal(err)
			}
			fmt.Printf("Webhook OK: %s\n", msg)
		}
		if *scriptCmd != "" {
			msg, err := disp.Test(context.Background(), "script", cfg)
			if err != nil {
				fatal(err)
			}
			fmt.Printf("Script OK: %s\n", msg)
		}

	case "watch":
		fs := flag.NewFlagSet("watch", flag.ExitOnError)
		profile := fs.String("profile", "standard", "Scan profile: quick | standard | deep")
		targets := fs.String("targets", "", "Target spec (default: auto-detect)")
		interval := fs.Int("interval", 30, "Seconds between sweep completions")
		grace := fs.Int("grace", 2, "Missed sweeps before declaring OFFLINE")
		cycles := fs.Int("cycles", 0, "Stop after N cycles (0 = run continuously)")
		popup := fs.Bool("popup", false, "Show themed corner popup window on matching events")
		popupCorner := fs.String("popup-corner", "bottom-right", "Popup corner: bottom-right | bottom-left | top-right | top-left")
		popupSec := fs.Int("popup-sec", 6, "Popup auto-dismiss seconds")
		sound := fs.Bool("sound", false, "Play system alert chime on matching events")
		webhookURL := fs.String("webhook", "", "POST matching events to webhook URL")
		webhookFormat := fs.String("webhook-format", "generic", "Webhook format: generic | slack | discord | ntfy")
		webhookToken := fs.String("webhook-token", "", "Optional webhook bearer/token secret")
		scriptCmd := fs.String("script", "", "Run shell command template on matching events")
		onEvents := fs.String("on-events", "NEW_HOST,HOST_OFFLINE,MAC_CHANGED,DUP_MAC", "Comma-separated event types that trigger actions")
		ignorePrivate := fs.Bool("ignore-private", false, "Ignore randomized/private MACs (sleeping phones/laptops) for actions")
		ignoreTypes := fs.String("ignore-types", "", "Comma-separated device types to ignore for actions (e.g. mobile,media)")
		ignoreHosts := fs.String("ignore-hosts", "", "Comma-separated ignore rules (MAC, IP, range, CIDR, name:/vendor:/group:)")
		hostRuleSpec := fs.String("host-rule", "", "Semicolon-separated per-host rules for known devices, e.g. 'MAC=mute;MAC2=HOST_OFFLINE,MAC_CHANGED:popup,sound'")
		_ = fs.Parse(os.Args[2:])

		evList := []string{}
		for _, p := range strings.Split(*onEvents, ",") {
			if s := strings.TrimSpace(p); s != "" {
				evList = append(evList, strings.ToUpper(s))
			}
		}
		actCfg := models.ActionConfig{
			PopupEnabled:     *popup,
			PopupCorner:      *popupCorner,
			PopupDurationSec: *popupSec,
			SoundEnabled:     *sound,
			WebhookEnabled: *webhookURL != "",
			WebhookURL:     *webhookURL,
			WebhookFormat:  *webhookFormat,
			WebhookToken:   *webhookToken,
			ScriptEnabled:  *scriptCmd != "",
			ScriptCommand:  *scriptCmd,
			Events:         evList,
			IgnoreRandomizedMAC: *ignorePrivate,
			IgnoreTypes:         splitTrim(*ignoreTypes, true),
			IgnoreHosts:         splitTrim(*ignoreHosts, false),
			HostRules:           parseHostRulesCLI(*hostRuleSpec),
		}
		disp := actions.NewDispatcher()
		disp.SetLogHook(func(e actions.LogEntry) {
			status := "OK"
			if !e.OK {
				status = "ERR"
			}
			fmt.Fprintf(os.Stderr, "  [ACTION:%s:%s] %s (%s)\n", strings.ToUpper(e.Kind), status, e.Event, e.Message)
		})

		cfg := eng.ProfileConfig(*profile)
		cfg.Targets = *targets
		mCfg := models.DefaultMonitorConfig()
		mCfg.IntervalSec = *interval
		mCfg.GraceCycles = *grace
		mCfg.Actions = actCfg
		tr := monitor.NewTracker(mCfg)
		tr.SetActionHook(func(ev models.ChangeEvent) {
			disp.Dispatch(actCfg, ev)
		})

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		fmt.Printf("ProbeWire watch started (profile=%s interval=%ds grace=%d). Ctrl+C to stop.\n", *profile, mCfg.IntervalSec, mCfg.GraceCycles)
		for cycle := 1; *cycles == 0 || cycle <= *cycles; cycle++ {
			if ctx.Err() != nil {
				break
			}
			summary, err := eng.Scan(ctx, cfg, lan.Callbacks{})
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				fmt.Fprintf(os.Stderr, "[%s] ERROR: %v\n", time.Now().Format("15:04:05"), err)
			} else if summary.Cancelled {
				fmt.Fprintf(os.Stderr, "[%s] Watch sweep cancelled — previous host states preserved.\n", time.Now().Format("15:04:05"))
				break
			} else {
				_, evs := tr.Apply(summary)
				st := tr.Status(true, false, 0)
				fmt.Printf("[%s] Cycle #%d (%dms): online=%d new=%d missing=%d offline=%d temp=%d changed=%d\n",
					time.Now().Format("15:04:05"), cycle, summary.DurationMs,
					st.OnlineCount, st.NewCount, st.MissingCount, st.OfflineCount, st.ParkedCount, st.ChangedCount)
				for _, ev := range evs {
					fmt.Printf("  [%s] %-12s %-15s %-17s %s\n",
						strings.ToUpper(ev.Severity), ev.Type, emptyDash(ev.IP), emptyDash(ev.MAC), ev.Details)
				}
			}
			if *cycles > 0 && cycle >= *cycles {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(mCfg.IntervalSec) * time.Second):
			}
		}

	case "scan":
		fs := flag.NewFlagSet("scan", flag.ExitOnError)
		profile := fs.String("profile", "standard", "Scan profile: quick | standard | deep")
		targets := fs.String("targets", "", "Target spec: CIDR, range (192.168.1.1-50), or comma-separated")
		cidr := fs.String("cidr", "", "Alias for --targets")
		exclude := fs.String("exclude", "", "IPs/ranges/CIDRs to exclude")
		adapter := fs.String("adapter", "", "Adapter name to scan")
		timeoutMs := fs.Int("timeout", 0, "Per-probe timeout (ms, 0=profile default)")
		retries := fs.Int("retries", -1, "ICMP retries (0-3, -1=profile default)")
		concurrency := fs.Int("concurrency", 0, "Max concurrent workers (0=profile default)")
		portPreset := fs.String("port-preset", "", "Port preset: none | quick | web | remote | iot | top50 | custom")
		customPorts := fs.String("ports", "", "Custom TCP ports, e.g. 22,80,443,8000-8010")
		aliveOnlyARP := fs.Bool("alive-only-arp", false, "Skip active SendARP on non-responding hosts (fast for large subnets)")
		filterVendor := fs.String("vendor", "", "Filter results by vendor substring")
		filterType := fs.String("type", "", "Filter results by device type (router,camera,pc,mobile,iot,printer,nas,server,media,vm)")
		format := fs.String("format", "table", "Output format: table | json | csv")
		outFile := fs.String("out", "", "Optional output file path")
		_ = fs.Parse(os.Args[2:])

		cfg := eng.ProfileConfig(*profile)
		if *targets != "" {
			cfg.Targets = *targets
		} else if *cidr != "" {
			cfg.Targets = *cidr
		}
		cfg.Exclude = *exclude
		cfg.AdapterName = *adapter
		if *timeoutMs > 0 {
			cfg.TimeoutMs = *timeoutMs
		}
		if *retries >= 0 {
			cfg.Retries = *retries
		}
		if *concurrency > 0 {
			cfg.Concurrency = *concurrency
		}
		if *customPorts != "" {
			cfg.UseTCP = true
			cfg.PortPreset = "custom"
			cfg.CustomPorts = *customPorts
		} else if *portPreset != "" {
			cfg.PortPreset = *portPreset
			cfg.UseTCP = *portPreset != "none"
			cfg.Ports = nil
		}
		if *aliveOnlyARP {
			cfg.AliveOnlyARP = true
		}
		cfg.FilterVendor = *filterVendor
		cfg.FilterType = *filterType

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		summary, err := eng.Scan(ctx, cfg, lan.Callbacks{
			OnProgress: func(p models.ScanProgress) {
				if *format == "table" && *outFile == "" {
					fmt.Fprintf(os.Stderr, "\r[%s] %d%% (%d/%d) found: %d   ", p.Phase, p.Percent, p.Scanned, p.Total, p.Found)
				}
			},
		})
		if err != nil {
			fatal(err)
		}
		if *format == "table" && *outFile == "" {
			fmt.Fprintln(os.Stderr)
		}

		switch strings.ToLower(*format) {
		case "json":
			data, err := eng.ExportJSON(summary)
			if err != nil {
				fatal(err)
			}
			outputBytes(*outFile, data)
		case "csv":
			data, err := eng.ExportCSV(summary.Hosts)
			if err != nil {
				fatal(err)
			}
			outputBytes(*outFile, data)
		default:
			if *outFile != "" {
				data, err := eng.ExportCSV(summary.Hosts)
				if err != nil {
					fatal(err)
				}
				if err := export.WriteFile(*outFile, data); err != nil {
					fatal(err)
				}
				fmt.Printf("Saved %d hosts to %s\n", len(summary.Hosts), *outFile)
			}
			printTable(summary)
		}

	default:
		printUsage()
		os.Exit(1)
	}
}

func printTable(summary models.ScanSummary) {
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "IP\tMAC\tVENDOR\tNAME/TITLE\tTYPE\tRTT(ms)\tPORTS\tVIA")
	for _, h := range summary.Hosts {
		ports := make([]string, len(h.OpenPorts))
		for i, p := range h.OpenPorts {
			ports[i] = strconv.Itoa(p)
		}
		mac := emptyDash(h.MAC)
		if h.DuplicateMAC {
			mac += " [DUP]"
		}
		label := h.Alias
		if label == "" {
			label = h.Hostname
		}
		if label == "" {
			label = h.HTTPTitle
		}
		if label == "" {
			label = h.SSHBanner
		}
		if len(label) > 30 {
			label = label[:29] + "…"
		}
		tag := h.DeviceType
		if h.IsSelf {
			tag += " (self)"
		} else if h.IsGateway {
			tag += " (gw)"
		}
		if h.Parked {
			tag += " [TEMP]"
		}
		if h.Hopping {
			tag += " [HOP]"
		}
		if h.InBaseline {
			tag += " [BASE]"
		}
		if h.SharedIP {
			tag += fmt.Sprintf(" [TEST:%d]", h.IPHistoryCount)
		} else if h.IPHistoryCount >= 2 {
			tag += fmt.Sprintf(" [HIST:%d]", h.IPHistoryCount)
		}
		vendor := h.Vendor
		if len(vendor) > 26 {
			vendor = vendor[:25] + "…"
		}
		rtt := "-"
		if h.RTTMs > 0 {
			rtt = fmt.Sprintf("%.1f", h.RTTMs)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			h.IP, mac, emptyDash(vendor), emptyDash(label),
			tag, rtt, emptyDash(strings.Join(ports, ",")), strings.Join(h.DiscoveryModes, "+"))
	}
	_ = w.Flush()
	fmt.Printf("\n[%s] Scanned %s (%d IPs) in %dms — %d host(s) online, %d dup-MAC.\n",
		summary.Profile, summary.Targets, summary.TotalIPs, summary.DurationMs, summary.FoundHosts, summary.DuplicateMACs)
	subCounts := map[string]int{}
	var subOrder []string
	for _, h := range summary.Hosts {
		if h.Subnet == "" {
			continue
		}
		if _, exists := subCounts[h.Subnet]; !exists {
			subOrder = append(subOrder, h.Subnet)
		}
		subCounts[h.Subnet]++
	}
	if len(subOrder) >= 2 {
		parts := make([]string, 0, len(subOrder))
		for _, s := range subOrder {
			parts = append(parts, fmt.Sprintf("%s (%d)", s, subCounts[s]))
		}
		fmt.Printf("Subnets: %s\n", strings.Join(parts, " · "))
	}
}

func outputBytes(path string, data []byte) {
	if path != "" {
		if err := export.WriteFile(path, data); err != nil {
			fatal(err)
		}
		fmt.Fprintf(os.Stderr, "Wrote %s (%d bytes)\n", path, len(data))
		return
	}
	_, _ = os.Stdout.Write(data)
	fmt.Println()
}

func parseHostRulesCLI(spec string) []models.HostActionRule {
	var out []models.HostActionRule
	for _, entry := range strings.Split(spec, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(entry[:eq])
		val := strings.TrimSpace(entry[eq+1:])
		if strings.EqualFold(val, "mute") {
			out = append(out, models.HostActionRule{Key: key, Mode: "mute"})
			continue
		}
		rule := models.HostActionRule{Key: key, Mode: "custom"}
		evPart := val
		if colon := strings.IndexByte(val, ':'); colon >= 0 {
			evPart = val[:colon]
			chPart := val[colon+1:]
			rule.OverrideChannels = true
			for _, ch := range splitTrim(chPart, true) {
				switch ch {
				case "popup":
					rule.PopupEnabled = true
				case "sound":
					rule.SoundEnabled = true
				case "webhook":
					rule.WebhookEnabled = true
				case "script":
					rule.ScriptEnabled = true
				}
			}
		}
		for _, ev := range splitTrim(evPart, false) {
			rule.Events = append(rule.Events, strings.ToUpper(ev))
		}
		out = append(out, rule)
	}
	return out
}

func splitTrim(s string, lower bool) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		v := strings.TrimSpace(p)
		if v == "" {
			continue
		}
		if lower {
			v = strings.ToLower(v)
		}
		out = append(out, v)
	}
	return out
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printUsage() {
	fmt.Printf(`probewire CLI v%s — Fast LAN/WLAN discovery & fingerprinting utility

Usage:
  probewire-cli wifi [scan|status|channels] [--active=true] [--band 2.4|5|6] [--format table|json]
  probewire-cli adapters
  probewire-cli fingerprint
  probewire-cli scan [--profile quick|standard|deep] [--targets "192.168.1.0/24"] [--exclude "..."]
                     [--port-preset quick|web|remote|iot|top50|none] [--ports "22,80,443"]
                     [--vendor name] [--type router|camera|pc|...] [--alive-only-arp]
                     [--timeout ms] [--retries n] [--concurrency n]
                     [--format table|json|csv] [--out file]
  probewire-cli watch [--profile standard] [--targets "192.168.1.0/24"] [--interval 30] [--grace 2] [--cycles 0]
                      [--popup] [--popup-corner bottom-right|bottom-left|top-right|top-left] [--popup-sec 6]
                      [--sound] [--webhook URL] [--webhook-format generic|slack|discord|ntfy] [--webhook-token secret]
                      [--script cmd] [--on-events "NEW_HOST,HOST_OFFLINE,MAC_CHANGED,DUP_MAC"]
                      [--ignore-private] [--ignore-types "mobile,media"] [--ignore-hosts "AA:BB:...,192.168.1.100-120"]
                      [--host-rule "MAC=mute;MAC2=HOST_OFFLINE,MAC_CHANGED:popup,sound"]
  probewire-cli autostart [status|on|off]
  probewire-cli guard [--passive=true] [--heartbeat=true] [--hb-sec 10] [--hosts "192.168.1.1,192.168.1.57"] [--net-watch=true]
                      [--popup] [--sound] [--webhook URL] [--script cmd] [--ignore-private]
  probewire-cli action-test [--popup] [--popup-corner ...] [--popup-sec 6] [--popup-theme dark|light]
                            [--sound] [--webhook URL] [--webhook-format generic|slack|discord|ntfy] [--script cmd]
  probewire-cli diff <old.json> <new.json> [--format table|json|csv] [--all] [--out file]
  probewire-cli topology [--from scan.json] [--profile standard] [--targets "192.168.1.0/24"] [--snmp-switch IP] [--community public] [--format tree|json|dot] [--out file]
  probewire-cli snmp <IP> [--community public] [--timeout 1200] [--interfaces] [--fdb] [--lldp] [--arp] [--format table|json]
  probewire-cli security [--from scan.json] [--no-upnp] [--format table|json]
  probewire-cli trace <host|IP> [--hops 20] [--timeout 800] [--format table|json]
  probewire-cli dns [--domain example.com] [--gateway IP] [--server IP] [--format table|json]
  probewire-cli report [--from scan.json] [--title "Audit"] [--security=true] [--out report.html]
  probewire-cli conflict <IP> [--samples 5] [--win-events]
  probewire-cli diag <IP|host> [--count 0] [--interval 1000] [--timeout 1000] [--arp=true] [--port 80]
  probewire-cli ping <IP> [--count 4] [--timeout 800]
  probewire-cli wol <MAC> [--broadcast 255.255.255.255] [--port 9]
  probewire-cli oui <MAC> [--online]
  probewire-cli subnet <CIDR>
  probewire-cli version`+"\n", version.Version)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}

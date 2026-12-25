package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/probewire/probewire/internal/core"
	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/export"
	"github.com/probewire/probewire/internal/models"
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

	case "adapters":
		adapters, err := eng.ListAdapters()
		if err != nil {
			fatal(err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tTYPE\tIP\tCIDR\tGATEWAY\tMAC\tHOSTS")
		for _, a := range adapters {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%d\n",
				a.Name, a.Type, a.IP, a.CIDR, emptyDash(a.Gateway), emptyDash(a.MAC), a.HostCount)
		}
		_ = w.Flush()

	case "oui":
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: probewire-cli oui <MAC>"))
		}
		vendor, isRand := eng.LookupMAC(os.Args[2])
		fmt.Printf("MAC:        %s\nVendor:     %s\nRandomized: %v\nOUI DB:     %d entries\n",
			os.Args[2], vendor, isRand, eng.OUICount())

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

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printUsage() {
	fmt.Println(`probewire CLI v0.2.0 — Fast LAN discovery & fingerprinting utility

Usage:
  probewire-cli adapters
  probewire-cli scan [--profile quick|standard|deep] [--targets "192.168.1.0/24"] [--exclude "..."]
                     [--port-preset quick|web|remote|iot|top50|none] [--ports "22,80,443"]
                     [--vendor name] [--type router|camera|pc|...] [--alive-only-arp]
                     [--timeout ms] [--retries n] [--concurrency n]
                     [--format table|json|csv] [--out file]
  probewire-cli ping <IP> [--count 4] [--timeout 800]
  probewire-cli wol <MAC> [--broadcast 255.255.255.255] [--port 9]
  probewire-cli oui <MAC>
  probewire-cli subnet <CIDR>
  probewire-cli version`)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}

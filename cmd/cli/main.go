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
		fmt.Printf("probewire v%s (%s)\n", version.Version, version.Commit)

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

	case "scan":
		fs := flag.NewFlagSet("scan", flag.ExitOnError)
		cidr := fs.String("cidr", "", "Target IPv4 CIDR (default: auto-detect active adapter)")
		adapter := fs.String("adapter", "", "Adapter name to scan")
		timeoutMs := fs.Int("timeout", 450, "Per-probe timeout in milliseconds")
		concurrency := fs.Int("concurrency", 64, "Max concurrent workers")
		noARP := fs.Bool("no-arp", false, "Disable Layer-2 ARP discovery")
		noICMP := fs.Bool("no-icmp", false, "Disable ICMP Echo discovery")
		noDNS := fs.Bool("no-dns", false, "Disable reverse DNS PTR lookup")
		ports := fs.Bool("ports", true, "Probe common quick TCP ports")
		format := fs.String("format", "table", "Output format: table | json | csv")
		outFile := fs.String("out", "", "Optional output file path")
		_ = fs.Parse(os.Args[2:])

		cfg := eng.DefaultConfig()
		cfg.CIDR = *cidr
		cfg.AdapterName = *adapter
		cfg.TimeoutMs = *timeoutMs
		cfg.Concurrency = *concurrency
		cfg.UseARP = !*noARP
		cfg.UseICMP = !*noICMP
		cfg.UseTCP = *ports
		cfg.ResolveDNS = !*noDNS

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		summary, err := eng.Scan(ctx, cfg, lan.Callbacks{
			OnProgress: func(p models.ScanProgress) {
				if *format == "table" && *outFile == "" {
					label := cfg.CIDR
					if label == "" {
						label = "LAN"
					}
					fmt.Fprintf(os.Stderr, "\rScanning %s... %d%% (%d/%d) found: %d   ", label, p.Percent, p.Scanned, p.Total, p.Found)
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
	fmt.Fprintln(w, "IP\tMAC\tVENDOR\tHOSTNAME\tTYPE\tRTT(ms)\tPORTS\tVIA")
	for _, h := range summary.Hosts {
		ports := make([]string, len(h.OpenPorts))
		for i, p := range h.OpenPorts {
			ports[i] = strconv.Itoa(p)
		}
		vendor := h.Vendor
		if h.RandomizedMAC && vendor != "Randomized / Private MAC" {
			vendor += " [priv]"
		}
		tag := h.DeviceType
		if h.IsSelf {
			tag += " (self)"
		} else if h.IsGateway {
			tag += " (gw)"
		}
		rtt := "-"
		if h.RTTMs > 0 {
			rtt = fmt.Sprintf("%.1f", h.RTTMs)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			h.IP, emptyDash(h.MAC), emptyDash(vendor), emptyDash(h.Hostname),
			tag, rtt, emptyDash(strings.Join(ports, ",")), strings.Join(h.DiscoveryModes, "+"))
	}
	_ = w.Flush()
	fmt.Printf("\nScanned %s (%d IPs) in %dms — %d host(s) online.\n",
		summary.CIDR, summary.TotalIPs, summary.DurationMs, summary.FoundHosts)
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
	fmt.Println(`probewire CLI — Fast LAN & WLAN discovery utility

Usage:
  probewire-cli adapters
  probewire-cli scan [--cidr 192.168.1.0/24] [--adapter name] [--timeout 450] [--concurrency 64] [--ports=true] [--format table|json|csv] [--out file]
  probewire-cli version`)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}

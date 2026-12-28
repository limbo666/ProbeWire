package report

import (
	"bytes"
	"html/template"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/security"
)

// SubnetStat aggregates host counts for one subnet in the printable report.
type SubnetStat struct {
	Subnet  string
	Online  int
	Offline int
	Parked  int
	Total   int
}

// Data bundles everything rendered into the standalone printable HTML audit report.
type Data struct {
	Title       string
	Version     string
	GeneratedAt time.Time
	CIDR        string
	Summary     models.ScanSummary
	Hosts       []models.Host
	Events      []models.ChangeEvent
	Security    *security.AuditReport
	Subnets     []SubnetStat
	OnlineCount int
	OfflineCount int
	ParkedCount int
	DupMACCount int
}

const reportTpl = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>{{.Title}} — ProbeWire Report</title>
<style>
  :root { color-scheme: light; }
  body { font-family: "Segoe UI", system-ui, -apple-system, sans-serif; color: #18181b; background: #f8fafc; margin: 0; padding: 24px; line-height: 1.4; }
  .wrap { max-width: 1120px; margin: 0 auto; background: #fff; border: 1px solid #e2e8f0; border-radius: 6px; padding: 24px 28px; }
  header { display: flex; justify-content: space-between; align-items: flex-start; border-bottom: 2px solid #0e639c; padding-bottom: 12px; margin-bottom: 18px; }
  h1 { margin: 0; font-size: 20px; color: #0f172a; }
  .meta { font-size: 12px; color: #64748b; text-align: right; font-family: Consolas, monospace; }
  .kpis { display: grid; grid-template-columns: repeat(auto-fit,minmax(130px,1fr)); gap: 10px; margin-bottom: 18px; }
  .kpi { border: 1px solid #e2e8f0; border-radius: 4px; padding: 10px 12px; background: #f8fafc; }
  .kpi span { display: block; font-size: 11px; color: #64748b; text-transform: uppercase; letter-spacing: .04em; }
  .kpi strong { font-size: 20px; color: #0f172a; }
  h2 { font-size: 14px; margin: 20px 0 8px; color: #0f172a; border-bottom: 1px solid #e2e8f0; padding-bottom: 4px; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; margin-bottom: 14px; }
  th, td { border-bottom: 1px solid #e2e8f0; padding: 5px 7px; text-align: left; vertical-align: top; }
  th { background: #f1f5f9; font-weight: 600; color: #334155; }
  .mono { font-family: Consolas, "Cascadia Mono", monospace; }
  .pill { display: inline-block; font-size: 10px; font-weight: 600; padding: 1px 6px; border-radius: 3px; text-transform: uppercase; }
  .p-ok { background: #dcfce7; color: #166534; }
  .p-warn { background: #fef3c7; color: #92400e; }
  .p-high { background: #fee2e2; color: #991b1b; }
  .p-muted { background: #e2e8f0; color: #475569; }
  footer { margin-top: 18px; font-size: 11px; color: #64748b; border-top: 1px solid #e2e8f0; padding-top: 10px; display: flex; justify-content: space-between; }
  @media print { body { background: #fff; padding: 0; } .wrap { border: none; padding: 0; } }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1>{{.Title}}</h1>
      <div style="font-size:12px;color:#475569">Targets: <span class="mono">{{.CIDR}}</span></div>
    </div>
    <div class="meta">ProbeWire v{{.Version}}<br>{{.GeneratedAt.Format "2006-01-02 15:04:05"}}</div>
  </header>

  <section class="kpis">
    <div class="kpi"><span>Total Hosts</span><strong>{{len .Hosts}}</strong></div>
    <div class="kpi"><span>Online</span><strong style="color:#15803d">{{.OnlineCount}}</strong></div>
    <div class="kpi"><span>Offline</span><strong style="color:#b91c1c">{{.OfflineCount}}</strong></div>
    <div class="kpi"><span>TEMP / Parked</span><strong>{{.ParkedCount}}</strong></div>
    <div class="kpi"><span>Dup MAC</span><strong>{{.DupMACCount}}</strong></div>
    {{if .Security}}<div class="kpi"><span>Security Score</span><strong>{{.Security.Score}}/100</strong></div>{{end}}
  </section>

  {{if gt (len .Subnets) 1}}
  <h2>Subnets Summary ({{len .Subnets}})</h2>
  <table>
    <thead><tr><th>Subnet</th><th>Online</th><th>Offline</th><th>TEMP</th><th>Total</th></tr></thead>
    <tbody>
    {{range .Subnets}}
      <tr><td class="mono">{{.Subnet}}</td><td>{{.Online}}</td><td>{{.Offline}}</td><td>{{.Parked}}</td><td>{{.Total}}</td></tr>
    {{end}}
    </tbody>
  </table>
  {{end}}

  {{if .Security}}
  <h2>LAN Security &amp; UPnP Exposure ({{len .Security.Findings}} finding(s))</h2>
  {{if .Security.UPnP.Found}}
    <p style="font-size:12px;margin:4px 0 8px">UPnP IGD: <strong>{{.Security.UPnP.RouterName}}</strong>{{if .Security.UPnP.ExternalIP}} · External IP <span class="mono">{{.Security.UPnP.ExternalIP}}</span>{{end}} · {{len .Security.UPnP.Mappings}} active forward(s)</p>
  {{else}}
    <p style="font-size:12px;color:#64748b;margin:4px 0 8px">{{.Security.UPnP.Note}}</p>
  {{end}}
  {{if .Security.Findings}}
  <table>
    <thead><tr><th>Severity</th><th>IP</th><th>Port</th><th>Finding</th><th>Recommendation</th></tr></thead>
    <tbody>
    {{range .Security.Findings}}
      <tr>
        <td><span class="pill {{if eq .Severity "high"}}p-high{{else if eq .Severity "medium"}}p-warn{{else}}p-muted{{end}}">{{.Severity}}</span></td>
        <td class="mono">{{.IP}}</td>
        <td class="mono">{{if .Port}}{{.Port}}{{else}}—{{end}}</td>
        <td>{{.Title}}</td>
        <td>{{.Recommendation}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>
  {{end}}
  {{end}}

  <h2>Discovered Hosts ({{len .Hosts}})</h2>
  <table>
    <thead><tr><th>State</th><th>IP</th><th>Subnet</th><th>MAC</th><th>Vendor</th><th>Name / Alias</th><th>Type</th><th>Ports</th><th>RTT</th></tr></thead>
    <tbody>
    {{range .Hosts}}
      <tr>
        <td><span class="pill {{if .Parked}}p-muted{{else if .Online}}p-ok{{else}}p-high{{end}}">{{if .Parked}}TEMP{{else if .Online}}ONLINE{{else}}OFFLINE{{end}}</span></td>
        <td class="mono">{{.IP}}{{if .IsGateway}} [GW]{{end}}{{if .IsSelf}} [SELF]{{end}}{{if .SharedIP}} [TEST]{{end}}</td>
        <td class="mono">{{hostSub .}}</td>
        <td class="mono">{{.MAC}}{{if .DuplicateMAC}} [DUP]{{end}}</td>
        <td>{{.Vendor}}</td>
        <td>{{hostName .}}</td>
        <td>{{.DeviceType}}</td>
        <td class="mono">{{joinPorts .OpenPorts}}</td>
        <td class="mono">{{if gt .RTTMs 0.0}}{{printf "%.1f" .RTTMs}} ms{{else}}—{{end}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>

  {{if .Events}}
  <h2>Recent Events ({{len .Events}})</h2>
  <table>
    <thead><tr><th>Time</th><th>Severity</th><th>Type</th><th>IP</th><th>Details</th></tr></thead>
    <tbody>
    {{range .Events}}
      <tr>
        <td class="mono">{{.Timestamp.Format "15:04:05"}}</td>
        <td><span class="pill {{if eq .Severity "alert"}}p-high{{else if eq .Severity "warn"}}p-warn{{else}}p-muted{{end}}">{{.Severity}}</span></td>
        <td class="mono">{{.Type}}</td>
        <td class="mono">{{.IP}}</td>
        <td>{{.Details}}</td>
      </tr>
    {{end}}
    </tbody>
  </table>
  {{end}}

  <footer>
    <span>Generated locally by ProbeWire (100% offline, zero telemetry)</span>
    <span>https://github.com/limbo666/ProbeWire</span>
  </footer>
</div>
</body>
</html>
`

// BuildHTML renders a self-contained, XSS-escaped, print-ready HTML report.
func BuildHTML(d Data) ([]byte, error) {
	if d.Title == "" {
		d.Title = "Network Audit Report"
	}
	if d.GeneratedAt.IsZero() {
		d.GeneratedAt = time.Now()
	}
	if d.CIDR == "" {
		d.CIDR = d.Summary.Targets
	}
	subMap := map[string]*SubnetStat{}
	for _, h := range d.Hosts {
		sub := hostSubnet(h)
		if _, ok := subMap[sub]; !ok {
			subMap[sub] = &SubnetStat{Subnet: sub}
		}
		st := subMap[sub]
		st.Total++
		if h.Parked {
			st.Parked++
			d.ParkedCount++
		} else if h.Online {
			st.Online++
			d.OnlineCount++
		} else {
			st.Offline++
			d.OfflineCount++
		}
		if h.DuplicateMAC {
			d.DupMACCount++
		}
	}
	d.Subnets = make([]SubnetStat, 0, len(subMap))
	for _, st := range subMap {
		d.Subnets = append(d.Subnets, *st)
	}
	sort.Slice(d.Subnets, func(i, j int) bool { return d.Subnets[i].Subnet < d.Subnets[j].Subnet })

	funcs := template.FuncMap{
		"hostSub": hostSubnet,
		"hostName": func(h models.Host) string {
			for _, s := range []string{h.Alias, h.Hostname, h.NetBIOSName, h.MDNSHostname, h.HTTPTitle} {
				if strings.TrimSpace(s) != "" {
					return s
				}
			}
			return "—"
		},
		"joinPorts": func(ports []int) string {
			if len(ports) == 0 {
				return "—"
			}
			out := make([]string, len(ports))
			for i, p := range ports {
				out[i] = strconv.Itoa(p)
			}
			return strings.Join(out, ", ")
		},
	}
	tpl, err := template.New("report").Funcs(funcs).Parse(reportTpl)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func hostSubnet(h models.Host) string {
	if s := strings.TrimSpace(h.Subnet); s != "" {
		return s
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(h.IP)); err == nil && a.Is4() {
		return netip.PrefixFrom(a, 24).Masked().String()
	}
	return "—"
}

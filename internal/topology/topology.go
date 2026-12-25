package topology

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/probewire/probewire/internal/models"
)

// Node represents one vertex in ProbeWire's logical network topology graph.
type Node struct {
	ID             string  `json:"id"`
	IP             string  `json:"ip,omitempty"`
	MAC            string  `json:"mac,omitempty"`
	Label          string  `json:"label"`
	Hostname       string  `json:"hostname,omitempty"`
	Vendor         string  `json:"vendor,omitempty"`
	DeviceType     string  `json:"deviceType"` // wan | router | switch | ap | server | nas | vm | printer | pc | camera | iot | media | mobile | unknown
	Tier           int     `json:"tier"`       // 0=WAN, 1=Gateway, 2=Core Infra, 3=Servers/NAS/Printers, 4=Endpoints/IoT
	MonitorState   string  `json:"monitorState,omitempty"`
	Color          string  `json:"color,omitempty"`
	Online         bool    `json:"online"`
	IsGateway      bool    `json:"isGateway,omitempty"`
	IsSelf         bool    `json:"isSelf,omitempty"`
	DuplicateMAC   bool    `json:"duplicateMac,omitempty"`
	RandomizedMAC  bool    `json:"randomizedMac,omitempty"`
	Synthetic      bool    `json:"synthetic,omitempty"`
	OpenPorts      []int   `json:"openPorts,omitempty"`
	RTTMs          float64 `json:"rttMs,omitempty"`
	ReliabilityPct float64 `json:"reliabilityPct,omitempty"`
	WatchTotal     int     `json:"watchTotal,omitempty"`
}

// Edge represents a logical parent-to-child or shared-MAC relationship.
type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"` // uplink | infra | lan | dup-mac
	Label string `json:"label,omitempty"`
}

// Graph is the full logical topology snapshot returned to GUI & CLI.
type Graph struct {
	Label         string `json:"label,omitempty"`
	CIDR          string `json:"cidr,omitempty"`
	GatewayIP     string `json:"gatewayIp,omitempty"`
	TotalHosts    int    `json:"totalHosts"`
	OnlineHosts   int    `json:"onlineHosts"`
	InfraCount    int    `json:"infraCount"`
	DupMACCount   int    `json:"dupMacCount"`
	Nodes         []Node `json:"nodes"`
	Edges         []Edge `json:"edges"`
}

// Build constructs a deterministic, logical Gateway -> Infra -> Servers -> Endpoints topology.
// Unmanaged L2 switches do not expose LLDP/SNMP cabling, so child placement is strictly logical.
func Build(hosts []models.Host, gatewayIP, cidr, label string) Graph {
	g := Graph{
		Label:     strings.TrimSpace(label),
		CIDR:      strings.TrimSpace(cidr),
		GatewayIP: strings.TrimSpace(gatewayIP),
		Nodes:     []Node{},
		Edges:     []Edge{},
	}

	sorted := append([]models.Host(nil), hosts...)
	sort.Slice(sorted, func(i, j int) bool {
		return compareIP(sorted[i].IP, sorted[j].IP) < 0
	})

	// Count MAC occurrences so duplicate-MAC hints are accurate even for raw JSON snapshots.
	macCounts := map[string]int{}
	for _, h := range sorted {
		m := strings.ToUpper(strings.TrimSpace(h.MAC))
		if m != "" {
			macCounts[m]++
		}
	}

	var gwNode *Node
	tier2 := []Node{}
	tier3 := []Node{}
	tier4 := []Node{}

	for _, h := range sorted {
		g.TotalHosts++
		if h.Online {
			g.OnlineHosts++
		}
		dup := h.DuplicateMAC
		if m := strings.ToUpper(strings.TrimSpace(h.MAC)); m != "" && macCounts[m] > 1 {
			dup = true
		}
		if dup {
			g.DupMACCount++
		}
		dt := effectiveType(h)
		n := Node{
			ID:             nodeIDForHost(h),
			IP:             h.IP,
			MAC:            h.MAC,
			Label:          displayLabel(h),
			Hostname:       bestHostname(h),
			Vendor:         h.Vendor,
			DeviceType:     dt,
			MonitorState:   effectiveState(h),
			Color:          h.Color,
			Online:         h.Online,
			IsGateway:      h.IsGateway || (g.GatewayIP != "" && h.IP == g.GatewayIP),
			IsSelf:         h.IsSelf,
			DuplicateMAC:   dup,
			RandomizedMAC:  h.RandomizedMAC,
			OpenPorts:      append([]int(nil), h.OpenPorts...),
			RTTMs:          h.RTTMs,
			ReliabilityPct: h.ReliabilityPct,
			WatchTotal:     h.WatchTotal,
		}
		if n.IsGateway && gwNode == nil {
			n.Tier = 1
			n.IsGateway = true
			cp := n
			gwNode = &cp
			g.GatewayIP = h.IP
			continue
		}
		switch tierForType(dt) {
		case 2:
			n.Tier = 2
			tier2 = append(tier2, n)
			g.InfraCount++
		case 3:
			n.Tier = 3
			tier3 = append(tier3, n)
		default:
			n.Tier = 4
			tier4 = append(tier4, n)
		}
	}

	if gwNode == nil && (len(sorted) > 0 || g.GatewayIP != "") {
		gwLabel := "Gateway"
		if g.GatewayIP != "" {
			gwLabel = g.GatewayIP
		}
		gwNode = &Node{
			ID:         "gw-synthetic",
			IP:         g.GatewayIP,
			Label:      gwLabel,
			DeviceType: "router",
			Tier:       1,
			Online:     false,
			IsGateway:  true,
			Synthetic:  true,
		}
	}

	// Tier 0: WAN / Internet anchor
	if gwNode != nil {
		wan := Node{
			ID:         "wan",
			Label:      "Internet / WAN",
			DeviceType: "wan",
			Tier:       0,
			Online:     gwNode.Online || g.OnlineHosts > 0,
			Synthetic:  true,
		}
		g.Nodes = append(g.Nodes, wan)
		g.Nodes = append(g.Nodes, *gwNode)
		g.Edges = append(g.Edges, Edge{From: wan.ID, To: gwNode.ID, Kind: "uplink", Label: "WAN"})
	}

	parentID := ""
	if gwNode != nil {
		parentID = gwNode.ID
	}

	// Tier 2: Core infra (routers, switches, APs) connect directly to Gateway.
	for _, n := range tier2 {
		g.Nodes = append(g.Nodes, n)
		if parentID != "" {
			g.Edges = append(g.Edges, Edge{From: parentID, To: n.ID, Kind: "infra"})
		}
	}

	// Choose logical anchor for Tier 3/4 when there is a single switch/router/AP infra node;
	// otherwise attach directly to Gateway so we never invent false physical switch links.
	lanParentID := parentID
	if len(tier2) == 1 && (tier2[0].DeviceType == "switch" || tier2[0].DeviceType == "router" || tier2[0].DeviceType == "ap") {
		lanParentID = tier2[0].ID
	}

	for _, n := range tier3 {
		g.Nodes = append(g.Nodes, n)
		if lanParentID != "" {
			g.Edges = append(g.Edges, Edge{From: lanParentID, To: n.ID, Kind: "lan"})
		}
	}
	for _, n := range tier4 {
		g.Nodes = append(g.Nodes, n)
		if lanParentID != "" {
			g.Edges = append(g.Edges, Edge{From: lanParentID, To: n.ID, Kind: "lan"})
		}
	}

	// Add subtle duplicate-MAC association edges between first and subsequent hosts sharing a MAC.
	seenByMAC := map[string]string{}
	for _, n := range g.Nodes {
		if n.Synthetic {
			continue
		}
		m := strings.ToUpper(strings.TrimSpace(n.MAC))
		if m == "" || macCounts[m] <= 1 {
			continue
		}
		if firstID, ok := seenByMAC[m]; ok {
			g.Edges = append(g.Edges, Edge{From: firstID, To: n.ID, Kind: "dup-mac", Label: "DUP MAC"})
		} else {
			seenByMAC[m] = n.ID
		}
	}

	return g
}

func effectiveType(h models.Host) string {
	dt := strings.ToLower(strings.TrimSpace(h.TypeOverride))
	if dt == "" {
		dt = strings.ToLower(strings.TrimSpace(h.DeviceType))
	}
	if dt == "" {
		return "unknown"
	}
	return dt
}

func effectiveState(h models.Host) string {
	if s := strings.ToLower(strings.TrimSpace(h.MonitorState)); s != "" {
		return s
	}
	if h.Online {
		return "online"
	}
	return "offline"
}

func tierForType(dt string) int {
	switch dt {
	case "router", "switch", "ap":
		return 2
	case "server", "nas", "vm", "printer":
		return 3
	default:
		return 4
	}
}

func bestHostname(h models.Host) string {
	for _, v := range []string{h.Hostname, h.NetBIOSName, h.MDNSHostname, h.HTTPTitle, h.UPNPName} {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func displayLabel(h models.Host) string {
	if s := strings.TrimSpace(h.Alias); s != "" {
		return s
	}
	if s := bestHostname(h); s != "" {
		return s
	}
	if s := strings.TrimSpace(h.IP); s != "" {
		return s
	}
	return "Host"
}

func nodeIDForHost(h models.Host) string {
	if s := strings.TrimSpace(h.IP); s != "" {
		return "ip:" + s
	}
	if s := strings.ToUpper(strings.TrimSpace(h.MAC)); s != "" {
		return "mac:" + s
	}
	return "host:" + displayLabel(h)
}

func compareIP(a, b string) int {
	pa, ea := netip.ParseAddr(strings.TrimSpace(a))
	pb, eb := netip.ParseAddr(strings.TrimSpace(b))
	if ea == nil && eb == nil {
		return pa.Compare(pb)
	}
	return strings.Compare(a, b)
}

// ToJSON renders the topology graph as pretty-printed JSON.
func (g Graph) ToJSON() ([]byte, error) {
	return json.MarshalIndent(g, "", "  ")
}

// ToDOT renders the topology graph as Graphviz DOT markup.
func (g Graph) ToDOT() string {
	var b strings.Builder
	b.WriteString("digraph ProbeWire {\n")
	b.WriteString("  rankdir=TB;\n")
	b.WriteString("  graph [fontname=\"Segoe UI\", bgcolor=\"#1e1e1e\", pad=\"0.4\"];\n")
	b.WriteString("  node  [shape=box, style=\"rounded,filled\", fontname=\"Segoe UI\", fontsize=10, color=\"#3f3f46\", fillcolor=\"#252526\", fontcolor=\"#e4e4e7\"];\n")
	b.WriteString("  edge  [color=\"#52525b\", arrowsize=0.6];\n")
	if g.Label != "" {
		fmt.Fprintf(&b, "  label=%q;\n  labelloc=t;\n  fontcolor=\"#e4e4e7\";\n", g.Label)
	}
	b.WriteString("\n")
	for _, n := range g.Nodes {
		lbl := n.Label
		if n.IP != "" && n.IP != n.Label {
			lbl = fmt.Sprintf("%s\\n%s", n.Label, n.IP)
		}
		if n.DeviceType != "" && n.DeviceType != "wan" {
			lbl = fmt.Sprintf("%s\\n[%s]", lbl, n.DeviceType)
		}
		color := "#3f3f46"
		switch n.MonitorState {
		case "new":
			color = "#d29922"
		case "changed":
			color = "#3b82f6"
		case "missing":
			color = "#ea580c"
		case "offline":
			color = "#d13438"
		case "online":
			if n.IsGateway {
				color = "#107c10"
			}
		}
		fmt.Fprintf(&b, "  %q [label=%q, color=%q];\n", n.ID, lbl, color)
	}
	b.WriteString("\n")
	for _, e := range g.Edges {
		style := "solid"
		color := "#52525b"
		switch e.Kind {
		case "uplink":
			style = "dashed"
			color = "#3b82f6"
		case "dup-mac":
			style = "dotted"
			color = "#d29922"
		}
		if e.Label != "" {
			fmt.Fprintf(&b, "  %q -> %q [style=%s, color=%q, label=%q, fontcolor=%q, fontsize=8];\n", e.From, e.To, style, color, e.Label, color)
		} else {
			fmt.Fprintf(&b, "  %q -> %q [style=%s, color=%q];\n", e.From, e.To, style, color)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// ToASCII renders a compact human-readable tree for the CLI.
func (g Graph) ToASCII() string {
	var buf bytes.Buffer
	title := g.Label
	if title == "" {
		title = "ProbeWire Logical Topology"
	}
	fmt.Fprintf(&buf, "%s", title)
	if g.CIDR != "" {
		fmt.Fprintf(&buf, " (%s)", g.CIDR)
	}
	fmt.Fprintf(&buf, " — %d hosts (%d online, %d infra", g.TotalHosts, g.OnlineHosts, g.InfraCount)
	if g.DupMACCount > 0 {
		fmt.Fprintf(&buf, ", %d dup-MAC", g.DupMACCount)
	}
	buf.WriteString(")\n")

	nodeByID := map[string]Node{}
	for _, n := range g.Nodes {
		nodeByID[n.ID] = n
	}
	children := map[string][]string{}
	hasParent := map[string]bool{}
	for _, e := range g.Edges {
		if e.Kind == "dup-mac" {
			continue
		}
		children[e.From] = append(children[e.From], e.To)
		hasParent[e.To] = true
	}

	var walk func(id, prefix string, isLast, isRoot bool)
	walk = func(id, prefix string, isLast, isRoot bool) {
		n, ok := nodeByID[id]
		if !ok {
			return
		}
		connector := ""
		nextPrefix := prefix
		if !isRoot {
			if isLast {
				connector = "└─ "
				nextPrefix += "   "
			} else {
				connector = "├─ "
				nextPrefix += "│  "
			}
		}
		tags := []string{}
		if n.IsGateway {
			tags = append(tags, "GW")
		}
		if n.IsSelf {
			tags = append(tags, "SELF")
		}
		if n.DuplicateMAC {
			tags = append(tags, "DUP")
		}
		if !n.Synthetic && !n.Online {
			tags = append(tags, strings.ToUpper(n.MonitorState))
		} else if n.MonitorState == "new" || n.MonitorState == "changed" {
			tags = append(tags, strings.ToUpper(n.MonitorState))
		}
		line := n.Label
		if n.IP != "" && n.IP != n.Label {
			line = fmt.Sprintf("%s (%s)", n.Label, n.IP)
		}
		if n.DeviceType != "" && n.DeviceType != "wan" {
			line = fmt.Sprintf("%s [%s]", line, n.DeviceType)
		}
		if len(tags) > 0 {
			line = fmt.Sprintf("%s {%s}", line, strings.Join(tags, ","))
		}
		fmt.Fprintf(&buf, "%s%s%s\n", prefix, connector, line)
		kids := children[id]
		for i, cid := range kids {
			walk(cid, nextPrefix, i == len(kids)-1, false)
		}
	}

	roots := 0
	for _, n := range g.Nodes {
		if !hasParent[n.ID] {
			walk(n.ID, "", true, true)
			roots++
		}
	}
	if roots == 0 && len(g.Nodes) == 0 {
		buf.WriteString("(no hosts in snapshot)\n")
	}
	return buf.String()
}

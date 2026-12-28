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

// Node represents one vertex in ProbeWire's honest network topology graph.
type Node struct {
	ID             string  `json:"id"`
	IP             string  `json:"ip,omitempty"`
	Subnet         string  `json:"subnet,omitempty"`
	MAC            string  `json:"mac,omitempty"`
	Label          string  `json:"label"`
	Hostname       string  `json:"hostname,omitempty"`
	Vendor         string  `json:"vendor,omitempty"`
	DeviceType     string  `json:"deviceType"` // wan | router | switch | ap | segment | server | nas | vm | printer | pc | camera | iot | media | mobile | unknown
	Tier           int     `json:"tier"`       // 0=WAN, 1=Gateway, 2=LAN Segment / Verified Infra, 3=Servers/NAS/Printers, 4=Endpoints/IoT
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
	UplinkParent   string  `json:"uplinkParent,omitempty"`
	UplinkPort     string  `json:"uplinkPort,omitempty"`
}

// Edge represents a relationship between two nodes with explicit confidence.
// Confidence:
//   - "verified": confirmed by SNMP Bridge-MIB, LLDP-MIB, or live Wi-Fi AP BSSID association
//   - "pinned":   manually documented by the user (saved per network profile)
//   - "logical":  inferred subnet membership (unknown physical switch port)
type Edge struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Kind       string `json:"kind"`                 // uplink | infra | lan | wifi | dup-mac
	Confidence string `json:"confidence,omitempty"` // verified | pinned | logical
	Label      string `json:"label,omitempty"`
	Source     string `json:"source,omitempty"` // snmp-fdb | lldp | wifi-bssid | user | subnet
}

// WiFiLink carries live OS-reported Wi-Fi association metadata for SELF.
type WiFiLink struct {
	SSID    string `json:"ssid,omitempty"`
	BSSID   string `json:"bssid,omitempty"`
	Band    string `json:"band,omitempty"`
	Channel int    `json:"channel,omitempty"`
	Vendor  string `json:"vendor,omitempty"`
}

// VerifiedLink describes one confirmed parent->child link from SNMP Bridge-MIB or LLDP-MIB.
type VerifiedLink struct {
	ParentIP  string `json:"parentIp"`
	ChildMAC  string `json:"childMac,omitempty"`
	ChildIP   string `json:"childIp,omitempty"`
	ChildName string `json:"childName,omitempty"`
	PortLabel string `json:"portLabel,omitempty"`
	Source    string `json:"source"` // snmp-fdb | lldp
}

// BuildOptions provides optional real Layer-2/Wi-Fi evidence for realistic topology mapping.
type BuildOptions struct {
	GatewayIP     string
	CIDR          string
	Label         string
	WiFi          *WiFiLink
	VerifiedLinks []VerifiedLink
}

// Graph is the full topology snapshot returned to GUI & CLI.
type Graph struct {
	Label         string   `json:"label,omitempty"`
	CIDR          string   `json:"cidr,omitempty"`
	Subnets       []string `json:"subnets,omitempty"`
	GatewayIP     string   `json:"gatewayIp,omitempty"`
	TotalHosts    int    `json:"totalHosts"`
	OnlineHosts   int    `json:"onlineHosts"`
	InfraCount    int    `json:"infraCount"`
	DupMACCount   int    `json:"dupMacCount"`
	VerifiedLinks int    `json:"verifiedLinks"`
	PinnedLinks   int    `json:"pinnedLinks"`
	LogicalLinks  int    `json:"logicalLinks"`
	Nodes         []Node `json:"nodes"`
	Edges         []Edge `json:"edges"`
}

// Build constructs an honest topology without extra L2 evidence.
func Build(hosts []models.Host, gatewayIP, cidr, label string) Graph {
	return BuildWithOptions(hosts, BuildOptions{GatewayIP: gatewayIP, CIDR: cidr, Label: label})
}

// BuildWithOptions constructs an honest, deterministic topology:
//   - User-pinned uplinks ("pinned") take highest priority
//   - SNMP Bridge-MIB / LLDP / live Wi-Fi BSSID links ("verified") connect directly to real parents with port labels
//   - Unknown physical attachments connect via dashed "logical" lines to a LAN Segment (CIDR) bus
func BuildWithOptions(hosts []models.Host, opts BuildOptions) Graph {
	g := Graph{
		Label:     strings.TrimSpace(opts.Label),
		CIDR:      strings.TrimSpace(opts.CIDR),
		GatewayIP: strings.TrimSpace(opts.GatewayIP),
		Nodes:     []Node{},
		Edges:     []Edge{},
	}

	sorted := append([]models.Host(nil), hosts...)
	sort.Slice(sorted, func(i, j int) bool {
		return compareIP(sorted[i].IP, sorted[j].IP) < 0
	})

	macCounts := map[string]int{}
	for _, h := range sorted {
		if m := normMAC(h.MAC); m != "" {
			macCounts[m]++
		}
	}

	var gwNode *Node
	byID := map[string]Node{}
	idByIP := map[string]string{}
	idByMAC := map[string]string{}
	idByName := map[string]string{}
	var allHosts []Node
	subnetSet := map[string]bool{}
	subnetTotal := map[string]int{}
	subnetOnline := map[string]int{}

	for _, h := range sorted {
		g.TotalHosts++
		if h.Online {
			g.OnlineHosts++
		}
		sub := hostSubnet(h)
		if sub != "" {
			subnetSet[sub] = true
			subnetTotal[sub]++
			if h.Online {
				subnetOnline[sub]++
			}
		}
		m := normMAC(h.MAC)
		dup := h.DuplicateMAC || (m != "" && macCounts[m] > 1)
		if dup {
			g.DupMACCount++
		}
		dt := effectiveType(h)
		n := Node{
			ID:             nodeIDForHost(h),
			IP:             h.IP,
			Subnet:         sub,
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
			UplinkParent:   strings.TrimSpace(h.UplinkParent),
			UplinkPort:     strings.TrimSpace(h.UplinkPort),
		}
		if n.IsGateway && gwNode == nil {
			n.Tier = 1
			cp := n
			gwNode = &cp
			g.GatewayIP = h.IP
		} else {
			switch tierForType(dt) {
			case 2:
				n.Tier = 2
				g.InfraCount++
			case 3:
				n.Tier = 3
			default:
				n.Tier = 4
			}
			allHosts = append(allHosts, n)
		}
		byID[n.ID] = n
		if n.IP != "" {
			idByIP[n.IP] = n.ID
		}
		if m != "" && macCounts[m] == 1 {
			idByMAC[m] = n.ID
		}
		if n.Label != "" {
			idByName[strings.ToLower(n.Label)] = n.ID
		}
		if n.Hostname != "" {
			idByName[strings.ToLower(n.Hostname)] = n.ID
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
		byID[gwNode.ID] = *gwNode
		if gwNode.IP != "" {
			idByIP[gwNode.IP] = gwNode.ID
		}
	}

	// Build verified-link lookup table keyed by child node ID.
	verifiedByChild := map[string]VerifiedLink{}
	for _, vl := range opts.VerifiedLinks {
		parentID := idByIP[strings.TrimSpace(vl.ParentIP)]
		if parentID == "" {
			continue
		}
		childID := ""
		if vl.ChildIP != "" {
			childID = idByIP[strings.TrimSpace(vl.ChildIP)]
		}
		if childID == "" && vl.ChildMAC != "" {
			childID = idByMAC[normMAC(vl.ChildMAC)]
		}
		if childID == "" && vl.ChildName != "" {
			childID = idByName[strings.ToLower(strings.TrimSpace(vl.ChildName))]
		}
		if childID == "" || childID == parentID {
			continue
		}
		// Prefer LLDP over generic FDB if both exist for an infra device.
		if prev, exists := verifiedByChild[childID]; !exists || (vl.Source == "lldp" && prev.Source != "lldp") {
			verifiedByChild[childID] = vl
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
		g.Edges = append(g.Edges, Edge{
			From:       wan.ID,
			To:         gwNode.ID,
			Kind:       "uplink",
			Confidence: "logical",
			Label:      "WAN",
			Source:     "subnet",
		})
	}

	// Optional honest Wi-Fi AP node for SELF when connected wirelessly and BSSID isn't already a scanned node.
	var wifiAPID string
	var wifiLinkLabel string
	if opts.WiFi != nil && (opts.WiFi.BSSID != "" || opts.WiFi.SSID != "") {
		bssidNorm := normMAC(opts.WiFi.BSSID)
		wifiLinkLabel = strings.TrimSpace(opts.WiFi.Band)
		if opts.WiFi.Channel > 0 {
			if wifiLinkLabel != "" {
				wifiLinkLabel = fmt.Sprintf("%s · Ch %d", wifiLinkLabel, opts.WiFi.Channel)
			} else {
				wifiLinkLabel = fmt.Sprintf("Ch %d", opts.WiFi.Channel)
			}
		}
		if wifiLinkLabel == "" {
			wifiLinkLabel = "Wi-Fi"
		}
		if id, ok := idByMAC[bssidNorm]; ok {
			wifiAPID = id
		} else {
			apLabel := "Wi-Fi AP"
			if opts.WiFi.SSID != "" {
				apLabel = opts.WiFi.SSID
			}
			apNode := Node{
				ID:         "wifi-ap:" + bssidNorm,
				MAC:        opts.WiFi.BSSID,
				Label:      apLabel,
				Vendor:     opts.WiFi.Vendor,
				DeviceType: "ap",
				Tier:       2,
				Online:     true,
				Synthetic:  true,
			}
			if apNode.ID == "wifi-ap:" {
				apNode.ID = "wifi-ap:active"
			}
			g.Nodes = append(g.Nodes, apNode)
			wifiAPID = apNode.ID
			byID[apNode.ID] = apNode
			if gwNode != nil {
				g.Edges = append(g.Edges, Edge{
					From:       gwNode.ID,
					To:         apNode.ID,
					Kind:       "infra",
					Confidence: "logical",
					Source:     "subnet",
				})
				g.LogicalLinks++
			}
		}
	}

	// Collect distinct sorted subnets (multi-subnet mode triggers at >= 2).
	distinctSubnets := make([]string, 0, len(subnetSet))
	for s := range subnetSet {
		distinctSubnets = append(distinctSubnets, s)
	}
	sort.Slice(distinctSubnets, func(i, j int) bool {
		return compareIP(strings.Split(distinctSubnets[i], "/")[0], strings.Split(distinctSubnets[j], "/")[0]) < 0
	})
	g.Subnets = distinctSubnets
	multiSubnet := len(distinctSubnets) >= 2

	// Create honest LAN Segment bus(es) only for hosts lacking a verified/pinned parent.
	segID := ""
	segBySubnet := map[string]string{}
	needSubnets := map[string]bool{}
	needSegment := false
	for _, n := range allHosts {
		if n.UplinkParent != "" {
			continue
		}
		if _, ok := verifiedByChild[n.ID]; ok {
			continue
		}
		if n.IsSelf && wifiAPID != "" {
			continue
		}
		needSegment = true
		if multiSubnet {
			key := n.Subnet
			if key == "" {
				key = "other"
			}
			needSubnets[key] = true
		}
	}
	if multiSubnet {
		for _, sub := range distinctSubnets {
			if !needSubnets[sub] {
				continue
			}
			segNode := Node{
				ID:         "seg:" + sub,
				Subnet:     sub,
				Label:      "LAN " + sub,
				DeviceType: "segment",
				Tier:       2,
				Online:     subnetOnline[sub] > 0,
				Synthetic:  true,
			}
			segBySubnet[sub] = segNode.ID
			g.Nodes = append(g.Nodes, segNode)
			if gwNode != nil {
				g.Edges = append(g.Edges, Edge{
					From:       gwNode.ID,
					To:         segNode.ID,
					Kind:       "infra",
					Confidence: "logical",
					Label:      fmt.Sprintf("%d/%d", subnetOnline[sub], subnetTotal[sub]),
					Source:     "subnet",
				})
			}
		}
		if needSubnets["other"] {
			segNode := Node{
				ID:         "seg:other",
				Label:      "LAN Segment",
				DeviceType: "segment",
				Tier:       2,
				Online:     g.OnlineHosts > 0,
				Synthetic:  true,
			}
			segBySubnet["other"] = segNode.ID
			g.Nodes = append(g.Nodes, segNode)
			if gwNode != nil {
				g.Edges = append(g.Edges, Edge{
					From:       gwNode.ID,
					To:         segNode.ID,
					Kind:       "infra",
					Confidence: "logical",
					Label:      "L2",
					Source:     "subnet",
				})
			}
		}
	} else if needSegment && gwNode != nil {
		segLabel := "LAN Segment"
		if g.CIDR != "" {
			segLabel = "LAN " + g.CIDR
		}
		segNode := Node{
			ID:         "lan-segment",
			Label:      segLabel,
			DeviceType: "segment",
			Tier:       2,
			Online:     g.OnlineHosts > 0,
			Synthetic:  true,
		}
		segID = segNode.ID
		g.Nodes = append(g.Nodes, segNode)
		g.Edges = append(g.Edges, Edge{
			From:       gwNode.ID,
			To:         segID,
			Kind:       "infra",
			Confidence: "logical",
			Label:      "L2",
			Source:     "subnet",
		})
	}

	// Append all non-gateway hosts & resolve honest parent edges.
	resolveParentRef := func(ref string) string {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			return ""
		}
		if _, ok := byID[ref]; ok {
			return ref
		}
		if id := idByIP[ref]; id != "" {
			return id
		}
		if id := idByMAC[normMAC(ref)]; id != "" {
			return id
		}
		if id := idByName[strings.ToLower(ref)]; id != "" {
			return id
		}
		return ""
	}

	for _, n := range allHosts {
		g.Nodes = append(g.Nodes, n)

		// 1. User-pinned parent/port (highest priority, explicitly documented by user)
		if n.UplinkParent != "" {
			if pid := resolveParentRef(n.UplinkParent); pid != "" && pid != n.ID {
				g.Edges = append(g.Edges, Edge{
					From:       pid,
					To:         n.ID,
					Kind:       "infra",
					Confidence: "pinned",
					Label:      firstNonEmpty(n.UplinkPort, "Pinned"),
					Source:     "user",
				})
				g.PinnedLinks++
				continue
			}
		}

		// 2. Verified SNMP Bridge-MIB / LLDP link
		if vl, ok := verifiedByChild[n.ID]; ok {
			if pid := idByIP[strings.TrimSpace(vl.ParentIP)]; pid != "" && pid != n.ID {
				g.Edges = append(g.Edges, Edge{
					From:       pid,
					To:         n.ID,
					Kind:       "infra",
					Confidence: "verified",
					Label:      firstNonEmpty(vl.PortLabel, strings.ToUpper(vl.Source)),
					Source:     vl.Source,
				})
				g.VerifiedLinks++
				continue
			}
		}

		// 3. Verified live Wi-Fi AP BSSID link for this PC (SELF)
		if n.IsSelf && wifiAPID != "" && wifiAPID != n.ID {
			g.Edges = append(g.Edges, Edge{
				From:       wifiAPID,
				To:         n.ID,
				Kind:       "wifi",
				Confidence: "verified",
				Label:      wifiLinkLabel,
				Source:     "wifi-bssid",
			})
			g.VerifiedLinks++
			continue
		}

		// 4. Honest fallback: logical LAN segment (unknown physical switch port)
		parentID := segID
		if multiSubnet {
			key := n.Subnet
			if key == "" {
				key = "other"
			}
			parentID = segBySubnet[key]
		}
		if parentID == "" && gwNode != nil {
			parentID = gwNode.ID
		}
		if parentID != "" {
			g.Edges = append(g.Edges, Edge{
				From:       parentID,
				To:         n.ID,
				Kind:       "lan",
				Confidence: "logical",
				Source:     "subnet",
			})
			g.LogicalLinks++
		}
	}

	// Duplicate-MAC dotted cross-links
	seenByMAC := map[string]string{}
	for _, n := range g.Nodes {
		if n.Synthetic {
			continue
		}
		m := normMAC(n.MAC)
		if m == "" || macCounts[m] <= 1 {
			continue
		}
		if firstID, ok := seenByMAC[m]; ok {
			g.Edges = append(g.Edges, Edge{
				From:       firstID,
				To:         n.ID,
				Kind:       "dup-mac",
				Confidence: "verified",
				Label:      "DUP MAC",
			})
		} else {
			seenByMAC[m] = n.ID
		}
	}

	return g
}

func normMAC(m string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(m), "-", ":"))
}

func hostSubnet(h models.Host) string {
	if s := strings.TrimSpace(h.Subnet); s != "" {
		return s
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(h.IP))
	if err == nil && addr.Is4() {
		return netip.PrefixFrom(addr, 24).Masked().String()
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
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
	if s := normMAC(h.MAC); s != "" {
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

// ToDOT renders the topology graph as Graphviz DOT markup with solid vs. dashed confidence styling.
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
		if n.DeviceType != "" && n.DeviceType != "wan" && n.DeviceType != "segment" {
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
		style := "dashed"
		color := "#52525b"
		switch {
		case e.Kind == "dup-mac":
			style, color = "dotted", "#d29922"
		case e.Confidence == "verified":
			style, color = "solid", "#2ea043"
		case e.Confidence == "pinned":
			style, color = "solid", "#3b82f6"
		case e.Kind == "uplink":
			style, color = "dashed", "#3b82f6"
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

// ToASCII renders a compact human-readable tree distinguishing verified/pinned vs. logical links.
func (g Graph) ToASCII() string {
	var buf bytes.Buffer
	title := g.Label
	if title == "" {
		title = "ProbeWire Topology"
	}
	fmt.Fprintf(&buf, "%s", title)
	if g.CIDR != "" {
		fmt.Fprintf(&buf, " (%s)", g.CIDR)
	}
	fmt.Fprintf(&buf, " — %d hosts (%d online, %d verified, %d pinned, %d logical", g.TotalHosts, g.OnlineHosts, g.VerifiedLinks, g.PinnedLinks, g.LogicalLinks)
	if g.DupMACCount > 0 {
		fmt.Fprintf(&buf, ", %d dup-MAC", g.DupMACCount)
	}
	buf.WriteString(")\n")

	nodeByID := map[string]Node{}
	for _, n := range g.Nodes {
		nodeByID[n.ID] = n
	}
	children := map[string][]Edge{}
	hasParent := map[string]bool{}
	for _, e := range g.Edges {
		if e.Kind == "dup-mac" {
			continue
		}
		children[e.From] = append(children[e.From], e)
		hasParent[e.To] = true
	}

	var walk func(id, prefix string, isLast, isRoot bool, via *Edge)
	walk = func(id, prefix string, isLast, isRoot bool, via *Edge) {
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
		if n.DeviceType != "" && n.DeviceType != "wan" && n.DeviceType != "segment" {
			line = fmt.Sprintf("%s [%s]", line, n.DeviceType)
		}
		if via != nil && via.Label != "" && (via.Confidence == "verified" || via.Confidence == "pinned") {
			line = fmt.Sprintf("[%s:%s] %s", via.Confidence, via.Label, line)
		}
		if len(tags) > 0 {
			line = fmt.Sprintf("%s {%s}", line, strings.Join(tags, ","))
		}
		fmt.Fprintf(&buf, "%s%s%s\n", prefix, connector, line)
		kids := children[id]
		for i, edge := range kids {
			walk(edge.To, nextPrefix, i == len(kids)-1, false, &edge)
		}
	}

	for _, n := range g.Nodes {
		if !hasParent[n.ID] {
			walk(n.ID, "", true, true, nil)
		}
	}
	if len(g.Nodes) == 0 {
		buf.WriteString("(no hosts in snapshot)\n")
	}
	return buf.String()
}

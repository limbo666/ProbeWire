package snmp

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Standard read-only Bridge-MIB & LLDP-MIB OIDs for real switch-port & uplink discovery.
const (
	oidDot1dBasePortIfIndex = "1.3.6.1.2.1.17.1.4.1.2"
	oidDot1dTpFdbPort       = "1.3.6.1.2.1.17.4.3.1.2"
	oidLLDPRemPortID        = "1.0.8802.1.1.2.1.4.1.1.7"
	oidLLDPRemSysName       = "1.0.8802.1.1.2.1.4.1.1.9"
	oidLLDPRemChassisID     = "1.0.8802.1.1.2.1.4.1.1.5"
)

// FDBEntry maps one learned MAC address to a physical switch port.
type FDBEntry struct {
	MAC        string `json:"mac"`
	BridgePort int    `json:"bridgePort"`
	IfIndex    int    `json:"ifIndex,omitempty"`
	PortName   string `json:"portName,omitempty"`
}

// LLDPNeighbor describes a directly attached switch/router/AP discovered via LLDP-MIB.
type LLDPNeighbor struct {
	LocalPortNum int    `json:"localPortNum"`
	LocalPort    string `json:"localPort,omitempty"`
	SysName      string `json:"sysName,omitempty"`
	PortID       string `json:"portId,omitempty"`
	ChassisID    string `json:"chassisId,omitempty"`
}

// SwitchLinks holds real MAC-to-port and LLDP neighbor mappings from one managed switch.
type SwitchLinks struct {
	SwitchIP  string         `json:"switchIp"`
	Version   string         `json:"version"`
	FDB       []FDBEntry     `json:"fdb,omitempty"`
	LLDP      []LLDPNeighbor `json:"lldp,omitempty"`
	CheckedAt time.Time      `json:"checkedAt"`
}

// DiscoverSwitchLinks walks Bridge-MIB (MAC->Port) and LLDP-MIB (neighbor uplinks) on ip:161.
func DiscoverSwitchLinks(ctx context.Context, ip, community string, timeout time.Duration) (SwitchLinks, bool, error) {
	return DiscoverSwitchLinksAddr(ctx, net.JoinHostPort(strings.TrimSpace(ip), "161"), ip, community, timeout)
}

// DiscoverSwitchLinksAddr walks Bridge-MIB and LLDP-MIB against a specific host:port UDP address.
func DiscoverSwitchLinksAddr(ctx context.Context, addr, ip, community string, timeout time.Duration) (SwitchLinks, bool, error) {
	comm := strings.TrimSpace(community)
	if comm == "" {
		comm = "public"
	}
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}

	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp4", addr)
	if err != nil {
		return SwitchLinks{}, false, nil
	}
	defer conn.Close()

	// Probe sysUpTime first to detect v2c vs v1 cleanly.
	ver := byte(1)
	verStr := "v2c"
	if vbs, err := sendGet(conn, 1, comm, []string{oidSysUpTime}, timeout); err != nil || len(vbs) == 0 {
		if vbs1, err1 := sendGet(conn, 0, comm, []string{oidSysUpTime}, timeout); err1 != nil || len(vbs1) == 0 {
			return SwitchLinks{}, false, nil
		}
		ver = 0
		verStr = "v1"
	}

	res := SwitchLinks{
		SwitchIP:  ip,
		Version:   verStr,
		CheckedAt: time.Now(),
	}

	stepTimeout := timeout / 2
	if stepTimeout < 200*time.Millisecond {
		stepTimeout = 200 * time.Millisecond
	}

	walkTable := func(base string, maxRows int, apply func(suffix string, vb varbind)) {
		cur := base
		for i := 0; i < maxRows && ctx.Err() == nil; i++ {
			vbs, err := sendGetNext(conn, ver, comm, cur, stepTimeout)
			if err != nil || len(vbs) == 0 || vbs[0].isError {
				break
			}
			vb := vbs[0]
			if !strings.HasPrefix(vb.oid, base+".") {
				break
			}
			apply(strings.TrimPrefix(vb.oid, base+"."), vb)
			cur = vb.oid
		}
	}

	// ifIndex -> name
	ifNames := map[int]string{}
	walkTable(oidIfDescrBase, 64, func(suffix string, vb varbind) {
		if idx, err := strconv.Atoi(suffix); err == nil {
			ifNames[idx] = cleanStr(vb.strVal)
		}
	})

	// bridgePort -> ifIndex
	bridgeToIf := map[int]int{}
	walkTable(oidDot1dBasePortIfIndex, 64, func(suffix string, vb varbind) {
		if bp, err := strconv.Atoi(suffix); err == nil {
			bridgeToIf[bp] = int(vb.uintVal)
		}
	})

	// MAC -> bridgePort (OID suffix: a.b.c.d.e.f)
	walkTable(oidDot1dTpFdbPort, 256, func(suffix string, vb varbind) {
		mac := oidSuffixToMAC(suffix)
		if mac == "" {
			return
		}
		bp := int(vb.uintVal)
		if bp <= 0 {
			return
		}
		ifIdx := bridgeToIf[bp]
		pName := ifNames[ifIdx]
		if pName == "" {
			pName = fmt.Sprintf("Port %d", bp)
		}
		res.FDB = append(res.FDB, FDBEntry{
			MAC:        mac,
			BridgePort: bp,
			IfIndex:    ifIdx,
			PortName:   pName,
		})
	})

	// LLDP remote neighbors (suffix: timeMark.localPortNum.remIndex)
	lldpMap := map[string]*LLDPNeighbor{}
	var lldpOrder []string
	getLLDP := func(suffix string) *LLDPNeighbor {
		if n, ok := lldpMap[suffix]; ok {
			return n
		}
		parts := strings.Split(suffix, ".")
		lp := 0
		if len(parts) >= 2 {
			lp, _ = strconv.Atoi(parts[1])
		}
		pn := ifNames[bridgeToIf[lp]]
		if pn == "" && lp > 0 {
			pn = fmt.Sprintf("Port %d", lp)
		}
		n := &LLDPNeighbor{LocalPortNum: lp, LocalPort: pn}
		lldpMap[suffix] = n
		lldpOrder = append(lldpOrder, suffix)
		return n
	}

	walkTable(oidLLDPRemSysName, 64, func(suffix string, vb varbind) {
		getLLDP(suffix).SysName = cleanStr(vb.strVal)
	})
	walkTable(oidLLDPRemPortID, 64, func(suffix string, vb varbind) {
		getLLDP(suffix).PortID = cleanStr(vb.strVal)
	})
	walkTable(oidLLDPRemChassisID, 64, func(suffix string, vb varbind) {
		n := getLLDP(suffix)
		if len(vb.rawVal) == 6 {
			b := vb.rawVal
			n.ChassisID = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
		} else {
			n.ChassisID = cleanStr(vb.strVal)
		}
	})
	for _, k := range lldpOrder {
		n := *lldpMap[k]
		if n.SysName != "" || n.ChassisID != "" || n.PortID != "" {
			res.LLDP = append(res.LLDP, n)
		}
	}

	if len(res.FDB) == 0 && len(res.LLDP) == 0 {
		return SwitchLinks{}, false, nil
	}
	return res, true, nil
}

func oidSuffixToMAC(suffix string) string {
	parts := strings.Split(suffix, ".")
	if len(parts) != 6 {
		return ""
	}
	var b [6]byte
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || v > 255 {
			return ""
		}
		b[i] = byte(v)
	}
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
}

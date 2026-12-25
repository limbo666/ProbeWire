package snmp

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Standard read-only MIB-2 & Printer-MIB OIDs.
const (
	oidSysDescr     = "1.3.6.1.2.1.1.1.0"
	oidSysObjectID  = "1.3.6.1.2.1.1.2.0"
	oidSysUpTime    = "1.3.6.1.2.1.1.3.0"
	oidSysContact   = "1.3.6.1.2.1.1.4.0"
	oidSysName      = "1.3.6.1.2.1.1.5.0"
	oidSysLocation  = "1.3.6.1.2.1.1.6.0"
	oidIfDescrBase  = "1.3.6.1.2.1.2.2.1.2"
	oidIfSpeedBase  = "1.3.6.1.2.1.2.2.1.5"
	oidIfOperBase   = "1.3.6.1.2.1.2.2.1.8"
	oidIfMACBase    = "1.3.6.1.2.1.2.2.1.6"
	oidPrtPageCount = "1.3.6.1.2.1.43.10.2.1.4.1.1"
)

// Interface summarizes one SNMP MIB-2 ifTable entry.
type Interface struct {
	Index    int    `json:"index"`
	Name     string `json:"name"`
	SpeedBps uint64 `json:"speedBps,omitempty"`
	OperUp   bool   `json:"operUp"`
	MAC      string `json:"mac,omitempty"`
}

// Info holds read-only SNMP v2c/v1 inventory for a single host.
type Info struct {
	IP          string      `json:"ip"`
	Version     string      `json:"version"` // "v2c" | "v1"
	SysName     string      `json:"sysName,omitempty"`
	SysDescr    string      `json:"sysDescr,omitempty"`
	SysObjectID string      `json:"sysObjectId,omitempty"`
	SysUpTime   string      `json:"sysUpTime,omitempty"`
	UpTimeTicks uint64      `json:"upTimeTicks,omitempty"`
	SysContact  string      `json:"sysContact,omitempty"`
	SysLocation string      `json:"sysLocation,omitempty"`
	PageCount   int64       `json:"pageCount,omitempty"` // Printers only, if applicable
	Interfaces  []Interface `json:"interfaces,omitempty"`
	CheckedAt   time.Time   `json:"checkedAt"`
}

// Query attempts a read-only SNMP v2c (with v1 fallback) query against ip:161.
// Returns (info, true, nil) when the device responds, or (Info{}, false, nil) when no SNMP agent replies.
func Query(ctx context.Context, ip, community string, timeout time.Duration, includeInterfaces bool) (Info, bool, error) {
	return QueryAddr(ctx, net.JoinHostPort(strings.TrimSpace(ip), "161"), ip, community, timeout, includeInterfaces)
}

// QueryAddr queries a specific host:port UDP endpoint (used by tests and custom SNMP ports).
func QueryAddr(ctx context.Context, addr, ip, community string, timeout time.Duration, includeInterfaces bool) (Info, bool, error) {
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
		return Info{}, false, nil
	}
	defer conn.Close()

	sysOIDs := []string{oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysContact, oidSysName, oidSysLocation}
	var (
		vbs []varbind
		ver = "v2c"
	)
	vbs, err = sendGet(conn, 1, comm, sysOIDs, timeout) // v2c = 1
	if err != nil || len(vbs) == 0 {
		vbs, err = sendGet(conn, 0, comm, sysOIDs, timeout) // fallback v1 = 0
		if err != nil || len(vbs) == 0 {
			return Info{}, false, nil
		}
		ver = "v1"
	}

	info := Info{
		IP:        ip,
		Version:   ver,
		CheckedAt: time.Now(),
	}
	verNum := byte(1)
	if ver == "v1" {
		verNum = 0
	}
	gotAny := false
	for _, vb := range vbs {
		if vb.isError {
			continue
		}
		switch vb.oid {
		case oidSysDescr:
			if s := cleanStr(vb.strVal); s != "" {
				info.SysDescr = s
				gotAny = true
			}
		case oidSysObjectID:
			if s := cleanStr(vb.strVal); s != "" {
				info.SysObjectID = s
				gotAny = true
			}
		case oidSysUpTime:
			info.UpTimeTicks = vb.uintVal
			info.SysUpTime = formatTicks(vb.uintVal)
			gotAny = true
		case oidSysContact:
			info.SysContact = cleanStr(vb.strVal)
		case oidSysName:
			if s := cleanStr(vb.strVal); s != "" {
				info.SysName = s
				gotAny = true
			}
		case oidSysLocation:
			info.SysLocation = cleanStr(vb.strVal)
		}
	}
	if !gotAny {
		return Info{}, false, nil
	}

	// Best-effort Printer-MIB total page counter (only populated when applicable).
	if pvbs, perr := sendGet(conn, verNum, comm, []string{oidPrtPageCount}, timeout/2); perr == nil {
		for _, vb := range pvbs {
			if !vb.isError && vb.uintVal > 0 {
				info.PageCount = int64(vb.uintVal)
			}
		}
	}

	if includeInterfaces && ctx.Err() == nil {
		info.Interfaces = walkInterfaces(ctx, conn, verNum, comm, timeout/2)
	}
	return info, true, nil
}

func walkInterfaces(ctx context.Context, conn net.Conn, ver byte, comm string, stepTimeout time.Duration) []Interface {
	const maxIf = 32
	ifMap := map[int]*Interface{}
	var order []int

	walk := func(base string, apply func(idx int, vb varbind)) {
		cur := base
		for i := 0; i < maxIf && ctx.Err() == nil; i++ {
			vbs, err := sendGetNext(conn, ver, comm, cur, stepTimeout)
			if err != nil || len(vbs) == 0 || vbs[0].isError {
				break
			}
			vb := vbs[0]
			if !strings.HasPrefix(vb.oid, base+".") {
				break
			}
			suffix := strings.TrimPrefix(vb.oid, base+".")
			idx, err := strconv.Atoi(suffix)
			if err != nil {
				break
			}
			apply(idx, vb)
			cur = vb.oid
		}
	}

	get := func(idx int) *Interface {
		if it, ok := ifMap[idx]; ok {
			return it
		}
		it := &Interface{Index: idx}
		ifMap[idx] = it
		order = append(order, idx)
		return it
	}

	walk(oidIfDescrBase, func(idx int, vb varbind) { get(idx).Name = cleanStr(vb.strVal) })
	if len(order) == 0 {
		return nil
	}
	walk(oidIfOperBase, func(idx int, vb varbind) { get(idx).OperUp = vb.uintVal == 1 })
	walk(oidIfSpeedBase, func(idx int, vb varbind) { get(idx).SpeedBps = vb.uintVal })
	walk(oidIfMACBase, func(idx int, vb varbind) {
		if len(vb.rawVal) == 6 {
			b := vb.rawVal
			get(idx).MAC = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
		}
	})

	out := make([]Interface, 0, len(order))
	for _, idx := range order {
		out = append(out, *ifMap[idx])
	}
	return out
}

type varbind struct {
	oid     string
	strVal  string
	rawVal  []byte
	uintVal uint64
	isError bool
}

var reqSeq uint32 = 100

func nextReqID() int32 {
	reqSeq++
	return int32(reqSeq)
}

func sendGet(conn net.Conn, ver byte, comm string, oids []string, timeout time.Duration) ([]varbind, error) {
	return sendPDU(conn, 0xA0, ver, comm, oids, timeout)
}

func sendGetNext(conn net.Conn, ver byte, comm string, oid string, timeout time.Duration) ([]varbind, error) {
	return sendPDU(conn, 0xA1, ver, comm, []string{oid}, timeout)
}

func sendPDU(conn net.Conn, pduTag, ver byte, comm string, oids []string, timeout time.Duration) ([]varbind, error) {
	if timeout < 150*time.Millisecond {
		timeout = 150 * time.Millisecond
	}
	reqID := nextReqID()
	pkt := encodeMessage(ver, comm, pduTag, reqID, oids)
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(pkt); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return decodeResponse(buf[:n], reqID)
}

func encodeMessage(ver byte, comm string, pduTag byte, reqID int32, oids []string) []byte {
	var vbList []byte
	for _, oid := range oids {
		encOID := encodeOID(oid)
		vb := append(tlv(0x06, encOID), 0x05, 0x00) // OID + NULL
		vbList = append(vbList, tlv(0x30, vb)...)
	}
	var pdu []byte
	pdu = append(pdu, tlv(0x02, encodeInt(int64(reqID)))...)
	pdu = append(pdu, tlv(0x02, []byte{0x00})...) // error-status
	pdu = append(pdu, tlv(0x02, []byte{0x00})...) // error-index
	pdu = append(pdu, tlv(0x30, vbList)...)

	var msg []byte
	msg = append(msg, tlv(0x02, []byte{ver})...)
	msg = append(msg, tlv(0x04, []byte(comm))...)
	msg = append(msg, tlv(pduTag, pdu)...)
	return tlv(0x30, msg)
}

func tlv(tag byte, val []byte) []byte {
	out := []byte{tag}
	out = append(out, encodeLen(len(val))...)
	return append(out, val...)
}

func encodeLen(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var tmp [4]byte
	i := 4
	for n > 0 {
		i--
		tmp[i] = byte(n & 0xFF)
		n >>= 8
	}
	cnt := 4 - i
	return append([]byte{byte(0x80 | cnt)}, tmp[i:]...)
}

func encodeInt(v int64) []byte {
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], uint64(v))
	i := 0
	for i < 7 && tmp[i] == 0 && tmp[i+1]&0x80 == 0 {
		i++
	}
	return tmp[i:]
}

func encodeOID(oid string) []byte {
	parts := strings.Split(strings.TrimSpace(oid), ".")
	if len(parts) < 2 {
		return nil
	}
	nums := make([]uint64, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return nil
		}
		nums = append(nums, v)
	}
	out := []byte{byte(nums[0]*40 + nums[1])}
	for _, v := range nums[2:] {
		out = append(out, encodeBase128(v)...)
	}
	return out
}

func encodeBase128(v uint64) []byte {
	if v == 0 {
		return []byte{0}
	}
	var tmp [10]byte
	i := 10
	for v > 0 {
		i--
		tmp[i] = byte(v & 0x7F)
		if i < 9 {
			tmp[i] |= 0x80
		}
		v >>= 7
	}
	return tmp[i:]
}

func readTLV(data []byte, pos int) (tag byte, val []byte, next int, ok bool) {
	if pos+2 > len(data) {
		return 0, nil, pos, false
	}
	tag = data[pos]
	pos++
	lb := int(data[pos])
	pos++
	var l int
	if lb < 0x80 {
		l = lb
	} else {
		cnt := lb & 0x7F
		if cnt == 0 || cnt > 4 || pos+cnt > len(data) {
			return 0, nil, pos, false
		}
		for i := 0; i < cnt; i++ {
			l = (l << 8) | int(data[pos])
			pos++
		}
	}
	if pos+l > len(data) {
		return 0, nil, pos, false
	}
	return tag, data[pos : pos+l], pos + l, true
}

func decodeResponse(data []byte, wantReqID int32) ([]varbind, error) {
	tag, msg, _, ok := readTLV(data, 0)
	if !ok || tag != 0x30 {
		return nil, fmt.Errorf("invalid SNMP sequence")
	}
	p := 0
	// version
	_, _, p, ok = readTLV(msg, p)
	if !ok {
		return nil, fmt.Errorf("missing version")
	}
	// community
	_, _, p, ok = readTLV(msg, p)
	if !ok {
		return nil, fmt.Errorf("missing community")
	}
	// GetResponse PDU (0xA2)
	ptag, pdu, _, ok := readTLV(msg, p)
	if !ok || ptag != 0xA2 {
		return nil, fmt.Errorf("unexpected PDU tag 0x%x", ptag)
	}
	q := 0
	_, ridBytes, q, ok := readTLV(pdu, q)
	if !ok {
		return nil, fmt.Errorf("missing request-id")
	}
	if int32(decodeUint(ridBytes)) != wantReqID && wantReqID != 0 {
		return nil, fmt.Errorf("mismatched request-id")
	}
	// error-status
	_, errBytes, q, ok := readTLV(pdu, q)
	if !ok {
		return nil, fmt.Errorf("missing error-status")
	}
	if decodeUint(errBytes) != 0 {
		return nil, fmt.Errorf("snmp error status %d", decodeUint(errBytes))
	}
	// error-index
	_, _, q, ok = readTLV(pdu, q)
	if !ok {
		return nil, fmt.Errorf("missing error-index")
	}
	// varbind list
	vtag, vbList, _, ok := readTLV(pdu, q)
	if !ok || vtag != 0x30 {
		return nil, fmt.Errorf("missing varbind list")
	}
	var out []varbind
	r := 0
	for r < len(vbList) {
		itTag, it, nextR, ok := readTLV(vbList, r)
		if !ok || itTag != 0x30 {
			break
		}
		r = nextR
		otag, oBytes, vp, ok := readTLV(it, 0)
		if !ok || otag != 0x06 {
			continue
		}
		valTag, valBytes, _, ok := readTLV(it, vp)
		if !ok {
			continue
		}
		vb := varbind{oid: decodeOID(oBytes), rawVal: append([]byte(nil), valBytes...)}
		switch valTag {
		case 0x04: // OCTET STRING
			vb.strVal = string(valBytes)
		case 0x06: // OBJECT IDENTIFIER
			vb.strVal = decodeOID(valBytes)
		case 0x02, 0x41, 0x42, 0x43, 0x46: // INTEGER, Counter32, Gauge32, TimeTicks, Counter64
			vb.uintVal = decodeUint(valBytes)
			vb.strVal = strconv.FormatUint(vb.uintVal, 10)
		case 0x05, 0x80, 0x81, 0x82: // NULL, noSuchObject, noSuchInstance, endOfMibView
			vb.isError = true
		default:
			vb.strVal = string(valBytes)
		}
		out = append(out, vb)
	}
	return out, nil
}

func decodeUint(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = (v << 8) | uint64(x)
	}
	return v
}

func decodeOID(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	first := int(b[0])
	parts := []string{strconv.Itoa(first / 40), strconv.Itoa(first % 40)}
	var cur uint64
	for _, x := range b[1:] {
		cur = (cur << 7) | uint64(x&0x7F)
		if x&0x80 == 0 {
			parts = append(parts, strconv.FormatUint(cur, 10))
			cur = 0
		}
	}
	return strings.Join(parts, ".")
}

func formatTicks(ticks uint64) string {
	sec := ticks / 100
	days := sec / 86400
	rem := sec % 86400
	h := rem / 3600
	m := (rem % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm %ds", m, rem%60)
}

func cleanStr(s string) string {
	s = strings.TrimSpace(s)
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F {
			return ' '
		}
		return r
	}, s)
}

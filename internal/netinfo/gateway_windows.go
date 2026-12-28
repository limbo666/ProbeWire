//go:build windows

package netinfo

import (
	"encoding/binary"
	"net"
	"sort"
	"syscall"
	"unsafe"
)

var (
	modIphlpapi           = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIpForwardTable = modIphlpapi.NewProc("GetIpForwardTable")
)

type mibIPForwardRow struct {
	ForwardDest      uint32
	ForwardMask      uint32
	ForwardPolicy    uint32
	ForwardNextHop   uint32
	ForwardIfIndex   uint32
	ForwardType      uint32
	ForwardProto     uint32
	ForwardAge       uint32
	ForwardNextHopAS uint32
	ForwardMetric1   uint32
	ForwardMetric2   uint32
	ForwardMetric3   uint32
	ForwardMetric4   uint32
	ForwardMetric5   uint32
}

type gwEntry struct {
	ip     string
	metric uint32
}

// lookupDefaultGateways reads Windows' IPv4 routing table directly via GetIpForwardTable.
// Key is interface index; value is default gateways sorted by lowest route metric.
func lookupDefaultGateways() map[int][]string {
	entries := make(map[int][]gwEntry)

	var size uint32
	r, _, _ := procGetIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r != 122 && r != 0 { // ERROR_INSUFFICIENT_BUFFER = 122
		return map[int][]string{}
	}
	if size == 0 {
		return map[int][]string{}
	}

	buf := make([]byte, size)
	r, _, _ = procGetIpForwardTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1)
	if r != 0 {
		return map[int][]string{}
	}

	numEntries := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibIPForwardRow{})
	offset := unsafe.Sizeof(uint32(0))

	for i := uint32(0); i < numEntries; i++ {
		if uintptr(offset)+(uintptr(i+1)*rowSize) > uintptr(len(buf)) {
			break
		}
		row := (*mibIPForwardRow)(unsafe.Pointer(&buf[uintptr(offset)+uintptr(i)*rowSize]))
		if row.ForwardDest == 0 && row.ForwardMask == 0 && row.ForwardNextHop != 0 {
			var ipBytes [4]byte
			binary.LittleEndian.PutUint32(ipBytes[:], row.ForwardNextHop)
			gw := net.IPv4(ipBytes[0], ipBytes[1], ipBytes[2], ipBytes[3]).String()
			idx := int(row.ForwardIfIndex)
			entries[idx] = append(entries[idx], gwEntry{ip: gw, metric: row.ForwardMetric1})
		}
	}

	out := make(map[int][]string, len(entries))
	for idx, list := range entries {
		sort.SliceStable(list, func(i, j int) bool { return list[i].metric < list[j].metric })
		seen := make(map[string]bool, len(list))
		for _, item := range list {
			if !seen[item.ip] {
				seen[item.ip] = true
				out[idx] = append(out[idx], item.ip)
			}
		}
	}
	return out
}

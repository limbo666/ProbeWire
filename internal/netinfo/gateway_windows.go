//go:build windows

package netinfo

import (
	"encoding/binary"
	"net"
	"syscall"
	"unsafe"
)

var (
	modIphlpapi          = syscall.NewLazyDLL("iphlpapi.dll")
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

// lookupDefaultGateways reads Windows' IPv4 routing table directly via GetIpForwardTable.
// Key is interface index; value is default gateway IPv4 string.
func lookupDefaultGateways() map[int]string {
	out := make(map[int]string)

	var size uint32
	r, _, _ := procGetIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r != 122 && r != 0 { // ERROR_INSUFFICIENT_BUFFER = 122
		return out
	}
	if size == 0 {
		return out
	}

	buf := make([]byte, size)
	r, _, _ = procGetIpForwardTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1)
	if r != 0 {
		return out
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
			if _, exists := out[int(row.ForwardIfIndex)]; !exists {
				out[int(row.ForwardIfIndex)] = gw
			}
		}
	}
	return out
}

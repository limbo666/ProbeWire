//go:build windows

package lan

import (
	"encoding/binary"
	"fmt"
	"net"
	"syscall"
	"unsafe"

	"github.com/probewire/probewire/internal/fingerprint"
)

var (
	modIphlpapi      = syscall.NewLazyDLL("iphlpapi.dll")
	procSendARP      = modIphlpapi.NewProc("SendARP")
	procGetIpNetTbl  = modIphlpapi.NewProc("GetIpNetTable")
)

type mibIPNetRow struct {
	Index       uint32
	PhysAddrLen uint32
	PhysAddr    [8]byte
	Addr        uint32
	Type        uint32
}

// ipToUint32LE encodes an IPv4 address in the network-order uint32 expected by iphlpapi.
func ipToUint32LE(ip net.IP) (uint32, bool) {
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}
	return binary.LittleEndian.Uint32(v4), true
}

// ProbeARP exposes SendARP for targeted host diagnostics.
// ReadARPTable returns the current Windows IPv4 ARP cache (IP -> uppercase MAC).
func ReadARPTable() map[string]string {
	return readARPTable()
}

func ProbeARP(destIP net.IP) (string, bool) {
	return sendARP(destIP)
}

// sendARP performs a native Windows Layer-2 ARP lookup without raw sockets or admin rights.
func sendARP(destIP net.IP) (string, bool) {
	dst, ok := ipToUint32LE(destIP)
	if !ok {
		return "", false
	}
	var mac [8]byte
	macLen := uint32(6)
	ret, _, _ := procSendARP.Call(
		uintptr(dst),
		0,
		uintptr(unsafe.Pointer(&mac[0])),
		uintptr(unsafe.Pointer(&macLen)),
	)
	if ret != 0 || macLen != 6 {
		return "", false
	}
	raw := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", mac[0], mac[1], mac[2], mac[3], mac[4], mac[5])
	if raw == "00:00:00:00:00:00" || raw == "FF:FF:FF:FF:FF:FF" {
		return "", false
	}
	return fingerprint.NormalizeMAC(raw), true
}

// readARPTable reads Windows' cached IPv4-to-MAC neighbor entries.
func readARPTable() map[string]string {
	out := make(map[string]string)

	var size uint32
	ret, _, _ := procGetIpNetTbl.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if ret != 122 && ret != 0 {
		return out
	}
	if size == 0 {
		return out
	}

	buf := make([]byte, size)
	ret, _, _ = procGetIpNetTbl.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if ret != 0 {
		return out
	}

	count := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibIPNetRow{})
	offset := unsafe.Sizeof(uint32(0))

	for i := uint32(0); i < count; i++ {
		if uintptr(offset)+uintptr(i+1)*rowSize > uintptr(len(buf)) {
			break
		}
		row := (*mibIPNetRow)(unsafe.Pointer(&buf[uintptr(offset)+uintptr(i)*rowSize]))
		// Type 2 = invalid, Type 3 = dynamic, Type 4 = static
		if row.PhysAddrLen != 6 || row.Type == 2 {
			continue
		}
		var ipb [4]byte
		binary.LittleEndian.PutUint32(ipb[:], row.Addr)
		ipStr := net.IPv4(ipb[0], ipb[1], ipb[2], ipb[3]).String()
		macStr := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
			row.PhysAddr[0], row.PhysAddr[1], row.PhysAddr[2],
			row.PhysAddr[3], row.PhysAddr[4], row.PhysAddr[5])
		if macStr == "00:00:00:00:00:00" || macStr == "FF:FF:FF:FF:FF:FF" {
			continue
		}
		out[ipStr] = macStr
	}
	return out
}

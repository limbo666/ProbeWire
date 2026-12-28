//go:build windows

package lan

import (
	"net"
	"time"
	"unsafe"
)

var (
	procIcmpCreateFile  = modIphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = modIphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho    = modIphlpapi.NewProc("IcmpSendEcho")
)

const invalidHandleValue = ^uintptr(0)

// icmpEchoReply mirrors ICMP_ECHO_REPLY on Windows.
type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInfo
}

type ipOptionInfo struct {
	TTL         byte
	TOS         byte
	Flags       byte
	OptionsSize byte
	OptionsData uintptr
}

// PingOnce sends a single ICMP Echo Request via Windows iphlpapi.dll (no admin needed).
func PingOnce(destIP net.IP, timeout time.Duration) (ok bool, rttMs float64, ttl int) {
	return icmpPing(destIP, timeout)
}

// PingWithTTL sends one ICMP Echo Request with a specific IP TTL (used for zero-admin Traceroute).
// status == 0 means destination reached (IP_SUCCESS); 11013 means IP_TTL_EXPIRED_TRANSIT.
func PingWithTTL(destIP net.IP, ttl byte, timeout time.Duration) (responderIP string, reached bool, expired bool, rttMs float64) {
	dst, valid := ipToUint32LE(destIP)
	if !valid {
		return "", false, false, 0
	}
	timeoutMs := uint32(timeout.Milliseconds())
	if timeoutMs < 150 {
		timeoutMs = 150
	}
	h, _, _ := procIcmpCreateFile.Call()
	if h == 0 || h == invalidHandleValue {
		return "", false, false, 0
	}
	defer procIcmpCloseHandle.Call(h)

	payload := []byte("probewire")
	replySize := uint32(unsafe.Sizeof(icmpEchoReply{})) + uint32(len(payload)) + 64
	replyBuf := make([]byte, replySize)
	opts := ipOptionInfo{TTL: ttl}

	start := time.Now()
	ret, _, _ := procIcmpSendEcho.Call(
		h,
		uintptr(dst),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Pointer(&replyBuf[0])),
		uintptr(replySize),
		uintptr(timeoutMs),
	)
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	if ret == 0 {
		return "", false, false, 0
	}
	reply := (*icmpEchoReply)(unsafe.Pointer(&replyBuf[0]))
	addr := reply.Address
	ipStr := net.IPv4(byte(addr), byte(addr>>8), byte(addr>>16), byte(addr>>24)).String()
	if reply.RoundTripTime > 0 && elapsed < float64(reply.RoundTripTime) {
		elapsed = float64(reply.RoundTripTime)
	}
	switch reply.Status {
	case 0: // IP_SUCCESS
		return ipStr, true, false, elapsed
	case 11013: // IP_TTL_EXPIRED_TRANSIT
		return ipStr, false, true, elapsed
	default:
		return "", false, false, 0
	}
}

func icmpPing(destIP net.IP, timeout time.Duration) (ok bool, rttMs float64, ttl int) {
	dst, valid := ipToUint32LE(destIP)
	if !valid {
		return false, 0, 0
	}
	timeoutMs := uint32(timeout.Milliseconds())
	if timeoutMs < 100 {
		timeoutMs = 100
	}

	h, _, _ := procIcmpCreateFile.Call()
	if h == 0 || h == invalidHandleValue {
		return false, 0, 0
	}
	defer procIcmpCloseHandle.Call(h)

	payload := []byte("probewire")
	replySize := uint32(unsafe.Sizeof(icmpEchoReply{})) + uint32(len(payload)) + 64
	replyBuf := make([]byte, replySize)

	start := time.Now()
	ret, _, _ := procIcmpSendEcho.Call(
		h,
		uintptr(dst),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		0,
		uintptr(unsafe.Pointer(&replyBuf[0])),
		uintptr(replySize),
		uintptr(timeoutMs),
	)
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	if ret == 0 {
		return false, 0, 0
	}

	reply := (*icmpEchoReply)(unsafe.Pointer(&replyBuf[0]))
	if reply.Status != 0 { // IP_SUCCESS = 0
		return false, 0, 0
	}
	if reply.RoundTripTime > 0 && elapsed < float64(reply.RoundTripTime) {
		elapsed = float64(reply.RoundTripTime)
	}
	return true, elapsed, int(reply.Options.TTL)
}

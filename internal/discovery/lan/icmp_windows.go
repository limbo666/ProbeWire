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

package utilities

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/probewire/probewire/internal/discovery/lan"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
)

// WakeOnLAN sends a standard magic packet (6x 0xFF + 16x MAC) to broadcast:port.
func WakeOnLAN(mac, broadcast string, port int) error {
	norm := fingerprint.NormalizeMAC(mac)
	rawHex := strings.ReplaceAll(norm, ":", "")
	if len(rawHex) != 12 {
		return fmt.Errorf("invalid MAC address %q", mac)
	}
	macBytes, err := hex.DecodeString(rawHex)
	if err != nil {
		return fmt.Errorf("invalid MAC hex %q: %w", mac, err)
	}

	var packet [102]byte
	for i := 0; i < 6; i++ {
		packet[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(packet[6+i*6:], macBytes)
	}

	if strings.TrimSpace(broadcast) == "" {
		broadcast = "255.255.255.255"
	}
	if port <= 0 || port > 65535 {
		port = 9
	}

	addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", broadcast, port))
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = conn.Write(packet[:])
	return err
}

// PingHost runs a bounded ICMP ping series against one IP and returns latency statistics.
func PingHost(ctx context.Context, ip string, count, timeoutMs int) (models.PingResult, error) {
	parsed := net.ParseIP(strings.TrimSpace(ip)).To4()
	if parsed == nil {
		return models.PingResult{}, fmt.Errorf("invalid IPv4 address %q", ip)
	}
	if count <= 0 {
		count = 4
	}
	if count > 20 {
		count = 20
	}
	if timeoutMs <= 0 {
		timeoutMs = 800
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond

	res := models.PingResult{
		IP:   parsed.String(),
		Sent: count,
	}
	var sum float64
	for i := 1; i <= count; i++ {
		if ctx.Err() != nil {
			res.Sent = i - 1
			break
		}
		ok, rtt, ttl := lan.PingOnce(parsed, timeout)
		res.Samples = append(res.Samples, models.PingSample{
			Seq:   i,
			OK:    ok,
			RTTMs: float64(int(rtt*10+0.5)) / 10,
			TTL:   ttl,
		})
		if ok {
			res.Received++
			sum += rtt
			if res.Received == 1 || rtt < res.MinMs {
				res.MinMs = rtt
			}
			if rtt > res.MaxMs {
				res.MaxMs = rtt
			}
			if ttl > 0 {
				res.TTL = ttl
			}
		}
		if i < count {
			select {
			case <-ctx.Done():
			case <-time.After(180 * time.Millisecond):
			}
		}
	}

	if res.Sent > 0 {
		res.LossPct = float64(res.Sent-res.Received) * 100.0 / float64(res.Sent)
	}
	if res.Received > 0 {
		res.AvgMs = float64(int((sum/float64(res.Received))*10+0.5)) / 10
		res.MinMs = float64(int(res.MinMs*10+0.5)) / 10
		res.MaxMs = float64(int(res.MaxMs*10+0.5)) / 10
	}
	return res, nil
}

// CalcSubnet computes IPv4 network details for a given CIDR.
func CalcSubnet(cidr string) (models.SubnetInfo, error) {
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return models.SubnetInfo{}, fmt.Errorf("invalid CIDR %q: %w", cidr, err)
	}
	v4 := ipNet.IP.To4()
	if v4 == nil {
		return models.SubnetInfo{}, errors.New("only IPv4 CIDRs are supported")
	}
	ones, bits := ipNet.Mask.Size()
	if bits != 32 {
		return models.SubnetInfo{}, errors.New("invalid IPv4 mask")
	}

	netNum := binary.BigEndian.Uint32(v4)
	maskNum := binary.BigEndian.Uint32(ipNet.Mask)
	wildNum := ^maskNum
	bcastNum := netNum | wildNum
	total := int(uint64(1) << (32 - ones))
	usable := total - 2
	first := netNum + 1
	last := bcastNum - 1
	if ones >= 31 {
		usable = total
		first = netNum
		last = bcastNum
	}

	u32ip := func(n uint32) string {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], n)
		return net.IPv4(b[0], b[1], b[2], b[3]).String()
	}

	return models.SubnetInfo{
		CIDR:        fmt.Sprintf("%s/%d", u32ip(netNum), ones),
		Network:     u32ip(netNum),
		Broadcast:   u32ip(bcastNum),
		Mask:        u32ip(maskNum),
		Wildcard:    u32ip(wildNum),
		FirstUsable: u32ip(first),
		LastUsable:  u32ip(last),
		TotalIPs:    total,
		UsableHosts: usable,
		PrefixLen:   ones,
		IsPrivate:   v4.IsPrivate(),
	}, nil
}

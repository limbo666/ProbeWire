package netdiag

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestDNSBenchmarkMock(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		n, addr, err := pc.ReadFrom(buf)
		if err != nil || n < 12 {
			return
		}
		resp := append([]byte(nil), buf[:n]...)
		resp[2] = 0x81 // response
		resp[3] = 0x80
		binary.BigEndian.PutUint16(resp[6:8], 1) // ANCOUNT=1
		// Answer: pointer to name (0xc00c), A, IN, TTL=60, len=4, IP 93.184.216.34
		resp = append(resp, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 93, 184, 216, 34)
		_, _ = pc.WriteTo(resp, addr)
	}()

	r := queryARecord(context.Background(), "Mock", pc.LocalAddr().String(), "example.com", time.Second)
	if !r.OK || len(r.Answers) != 1 || r.Answers[0] != "93.184.216.34" {
		t.Fatalf("unexpected DNS mock result: %+v", r)
	}
}

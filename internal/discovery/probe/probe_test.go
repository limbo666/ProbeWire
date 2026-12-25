package probe

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

func TestQueryPTRServer(t *testing.T) {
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
		// Echo query header with QR=1, ANCOUNT=1 and a PTR answer pointing to "iphone-nikos.lan".
		resp := make([]byte, 0, n+40)
		resp = append(resp, buf[:n]...)
		resp[2] = 0x81 // QR=1, RD=1
		resp[3] = 0x80 // RA=1, NOERROR
		binary.BigEndian.PutUint16(resp[6:8], 1)
		// Compression pointer to question name at offset 12
		resp = append(resp, 0xC0, 0x0C)
		// TYPE=PTR(12), CLASS=IN(1), TTL=60
		resp = append(resp, 0x00, 0x0C, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C)
		// RDATA: iphone-nikos.lan
		rdata := []byte{12}
		rdata = append(rdata, "iphone-nikos"...)
		rdata = append(rdata, 3)
		rdata = append(rdata, "lan"...)
		rdata = append(rdata, 0)
		lenBuf := make([]byte, 2)
		binary.BigEndian.PutUint16(lenBuf, uint16(len(rdata)))
		resp = append(resp, lenBuf...)
		resp = append(resp, rdata...)
		_, _ = pc.WriteTo(resp, addr)
	}()

	got := QueryPTRServer(context.Background(), "192.168.1.74", pc.LocalAddr().String(), time.Second)
	if got != "iphone-nikos.lan" {
		t.Fatalf("expected iphone-nikos.lan, got %q", got)
	}
}

func TestParseWSDResponseONVIF(t *testing.T) {
	xml := `<s:Envelope><s:Body><d:ProbeMatches><d:ProbeMatch>` +
		`<d:Types>dn:NetworkVideoTransmitter</d:Types>` +
		`<d:Scopes>onvif://www.onvif.org/name/Front_Door_Cam onvif://www.onvif.org/hardware/IPC-T240</d:Scopes>` +
		`</d:ProbeMatch></d:ProbeMatches></s:Body></s:Envelope>`
	res := parseWSDResponse(xml)
	if res.Name != "Front Door Cam" {
		t.Fatalf("expected Front Door Cam, got %q", res.Name)
	}
	if !strings.Contains(res.Types, "NetworkVideoTransmitter") {
		t.Fatalf("expected NetworkVideoTransmitter in types, got %q", res.Types)
	}
}

func TestReverseIPv4(t *testing.T) {
	if got := reverseIPv4("192.168.1.74"); got != "74.1.168.192.in-addr.arpa" {
		t.Fatalf("unexpected reverse IPv4: %q", got)
	}
	if got := reverseIPv4("not-an-ip"); got != "" {
		t.Fatalf("expected empty for invalid IP, got %q", got)
	}
}

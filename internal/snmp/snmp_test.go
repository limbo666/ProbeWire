package snmp

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestEncodeDecodeOIDAndQueryMockAgent(t *testing.T) {
	if got := decodeOID(encodeOID(oidSysName)); got != oidSysName {
		t.Fatalf("OID roundtrip mismatch: got %q, want %q", got, oidSysName)
	}

	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, msg, _, ok := readTLV(buf[:n], 0)
			if !ok {
				continue
			}
			p := 0
			_, verBytes, p, _ := readTLV(msg, p)
			_, commBytes, p, _ := readTLV(msg, p)
			_, pdu, _, _ := readTLV(msg, p)
			_, ridBytes, q, _ := readTLV(pdu, 0)
			_, _, q, _ = readTLV(pdu, q)
			_, _, q, _ = readTLV(pdu, q)
			_, vbList, _, _ := readTLV(pdu, q)

			var outVBs []byte
			r := 0
			for r < len(vbList) {
				_, it, nr, ok := readTLV(vbList, r)
				if !ok {
					break
				}
				r = nr
				_, oBytes, _, _ := readTLV(it, 0)
				oid := decodeOID(oBytes)
				var val []byte
				switch oid {
				case oidSysDescr:
					val = tlv(0x04, []byte("HP LaserJet Pro M404dn"))
				case oidSysName:
					val = tlv(0x04, []byte("office-printer-01"))
				case oidSysUpTime:
					val = tlv(0x43, encodeInt(1234500))
				case oidPrtPageCount:
					val = tlv(0x41, encodeInt(4218))
				default:
					val = []byte{0x81, 0x00} // noSuchInstance
				}
				outVBs = append(outVBs, tlv(0x30, append(tlv(0x06, oBytes), val...))...)
			}
			var rpdu []byte
			rpdu = append(rpdu, tlv(0x02, ridBytes)...)
			rpdu = append(rpdu, tlv(0x02, []byte{0})...)
			rpdu = append(rpdu, tlv(0x02, []byte{0})...)
			rpdu = append(rpdu, tlv(0x30, outVBs)...)
			var rmsg []byte
			rmsg = append(rmsg, tlv(0x02, verBytes)...)
			rmsg = append(rmsg, tlv(0x04, commBytes)...)
			rmsg = append(rmsg, tlv(0xA2, rpdu)...)
			_, _ = pc.WriteTo(tlv(0x30, rmsg), addr)
		}
	}()

	info, ok, err := QueryAddr(context.Background(), pc.LocalAddr().String(), "192.168.1.50", "public", time.Second, false)
	if err != nil || !ok {
		t.Fatalf("expected SNMP response, ok=%v err=%v", ok, err)
	}
	if info.SysName != "office-printer-01" || info.SysDescr != "HP LaserJet Pro M404dn" {
		t.Fatalf("unexpected sys info: %+v", info)
	}
	if info.PageCount != 4218 {
		t.Fatalf("expected printer pageCount 4218, got %d", info.PageCount)
	}
}

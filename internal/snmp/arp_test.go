package snmp

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestWalkRouterARPMock(t *testing.T) {
	rows := []struct {
		oid string
		val []byte
	}{
		{oidIPNetToMediaPhysAddr + ".2.192.168.126.10", tlv(0x04, []byte{0x6C, 0x3B, 0x6B, 0x11, 0x22, 0x33})},
		{oidIPNetToMediaPhysAddr + ".3.10.10.10.5", tlv(0x04, []byte{0x00, 0x11, 0x32, 0xAA, 0xBB, 0xCC})},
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
			pduTag, pdu, _, _ := readTLV(msg, p)
			_, ridBytes, q, _ := readTLV(pdu, 0)
			_, _, q, _ = readTLV(pdu, q)
			_, _, q, _ = readTLV(pdu, q)
			_, vbList, _, _ := readTLV(pdu, q)
			_, it, _, _ := readTLV(vbList, 0)
			_, oBytes, _, _ := readTLV(it, 0)
			reqOID := decodeOID(oBytes)

			var respOID string
			var respVal []byte
			if pduTag == 0xA0 && reqOID == oidSysUpTime {
				respOID = oidSysUpTime
				respVal = tlv(0x43, encodeInt(1000))
			} else if pduTag == 0xA1 {
				for _, r := range rows {
					if r.oid > reqOID {
						respOID = r.oid
						respVal = r.val
						break
					}
				}
			}
			if respOID == "" {
				respOID = reqOID
				respVal = []byte{0x82, 0x00}
			}
			vb := tlv(0x30, append(tlv(0x06, encodeOID(respOID)), respVal...))
			var rpdu []byte
			rpdu = append(rpdu, tlv(0x02, ridBytes)...)
			rpdu = append(rpdu, tlv(0x02, []byte{0})...)
			rpdu = append(rpdu, tlv(0x02, []byte{0})...)
			rpdu = append(rpdu, tlv(0x30, vb)...)
			var rmsg []byte
			rmsg = append(rmsg, tlv(0x02, verBytes)...)
			rmsg = append(rmsg, tlv(0x04, commBytes)...)
			rmsg = append(rmsg, tlv(0xA2, rpdu)...)
			_, _ = pc.WriteTo(tlv(0x30, rmsg), addr)
		}
	}()

	entries, ok, err := WalkRouterARPAddr(context.Background(), pc.LocalAddr().String(), "public", time.Second)
	if err != nil || !ok || len(entries) != 2 {
		t.Fatalf("expected 2 ARP entries, ok=%v err=%v entries=%+v", ok, err, entries)
	}
	if entries[0].IP != "192.168.126.10" || entries[0].MAC != "6C:3B:6B:11:22:33" {
		t.Fatalf("unexpected entry 0: %+v", entries[0])
	}
	if entries[1].IP != "10.10.10.5" || entries[1].MAC != "00:11:32:AA:BB:CC" {
		t.Fatalf("unexpected entry 1: %+v", entries[1])
	}
}

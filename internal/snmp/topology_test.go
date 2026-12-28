package snmp

import (
	"context"
	"net"
	"sort"
	"testing"
	"time"
)

func TestDiscoverSwitchLinksMockBridgeAndLLDP(t *testing.T) {
	type mockRow struct {
		oid string
		val []byte
	}
	rows := []mockRow{
		{oidIfDescrBase + ".101", tlv(0x04, []byte("ether1"))},
		{oidIfDescrBase + ".102", tlv(0x04, []byte("ether2"))},
		{oidDot1dBasePortIfIndex + ".1", tlv(0x02, encodeInt(101))},
		{oidDot1dBasePortIfIndex + ".2", tlv(0x02, encodeInt(102))},
		{oidDot1dTpFdbPort + ".60.106.210.65.32.9", tlv(0x02, encodeInt(2))},
		{oidLLDPRemSysName + ".0.1.1", tlv(0x04, []byte("Lobby-AP"))},
		{oidLLDPRemPortID + ".0.1.1", tlv(0x04, []byte("eth0"))},
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].oid < rows[j].oid })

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
				respVal = tlv(0x43, encodeInt(50000))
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
				respVal = []byte{0x82, 0x00} // endOfMibView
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

	links, ok, err := DiscoverSwitchLinksAddr(context.Background(), pc.LocalAddr().String(), "192.168.10.2", "public", time.Second)
	if err != nil || !ok {
		t.Fatalf("expected switch links, ok=%v err=%v", ok, err)
	}
	if len(links.FDB) != 1 || links.FDB[0].MAC != "3C:6A:D2:41:20:09" || links.FDB[0].PortName != "ether2" {
		t.Fatalf("unexpected FDB: %+v", links.FDB)
	}
	if len(links.LLDP) != 1 || links.LLDP[0].SysName != "Lobby-AP" || links.LLDP[0].LocalPort != "ether1" {
		t.Fatalf("unexpected LLDP: %+v", links.LLDP)
	}
}

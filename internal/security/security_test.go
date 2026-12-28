package security

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/probewire/probewire/internal/models"
)

func TestAuditUPnPAndHosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/desc.xml" {
			w.Header().Set("Content-Type", "text/xml")
			_, _ = w.Write([]byte(`<root><device><friendlyName>Test Router</friendlyName><deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></root>`))
			return
		}
		action := r.Header.Get("SOAPAction")
		if strings.Contains(action, "GetExternalIPAddress") {
			_, _ = w.Write([]byte(`<s:Envelope><s:Body><u:GetExternalIPAddressResponse><NewExternalIPAddress>203.0.113.42</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`))
			return
		}
		if strings.Contains(action, "GetGenericPortMappingEntry") {
			buf := make([]byte, 512)
			n, _ := r.Body.Read(buf)
			if strings.Contains(string(buf[:n]), ">0<") {
				_, _ = w.Write([]byte(`<s:Envelope><s:Body><u:GetGenericPortMappingEntryResponse><NewExternalPort>3389</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalClient>192.168.1.50</NewInternalClient><NewInternalPort>3389</NewInternalPort><NewEnabled>1</NewEnabled><NewPortMappingDescription>Office RDP</NewPortMappingDescription><NewLeaseDuration>0</NewLeaseDuration></u:GetGenericPortMappingEntryResponse></s:Body></s:Envelope>`))
				return
			}
			w.WriteHeader(500)
			return
		}
	}))
	defer srv.Close()

	upnp := QueryUPnPLocation(context.Background(), srv.URL+"/desc.xml", 2*time.Second)
	if !upnp.Found || upnp.ExternalIP != "203.0.113.42" || len(upnp.Mappings) != 1 || upnp.Mappings[0].Risk != "high" {
		t.Fatalf("unexpected UPnP report: %+v", upnp)
	}

	rep := AuditHosts([]models.Host{
		{IP: "192.168.1.10", Hostname: "old-sw", DeviceType: "switch", OpenPorts: []int{23, 80}},
		{IP: "192.168.1.20", Hostname: "cam-1", DeviceType: "camera", OpenPorts: []int{554}},
		{IP: "192.168.1.99", Parked: true, OpenPorts: []int{23}}, // parked hosts skipped
	}, upnp)
	if rep.HighCount != 2 || rep.MediumCount != 1 || rep.Score >= 100 {
		t.Fatalf("expected 2 high (UPnP RDP + Telnet) and 1 medium (RTSP), got %+v", rep)
	}
}

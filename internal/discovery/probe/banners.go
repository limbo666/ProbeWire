package probe

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
var spaceRe = regexp.MustCompile(`\s+`)

// ServiceNames maps well-known TCP ports to friendly names.
var ServiceNames = map[int]string{
	21:    "FTP",
	22:    "SSH",
	23:    "Telnet",
	25:    "SMTP",
	53:    "DNS",
	67:    "DHCP",
	69:    "TFTP",
	80:    "HTTP",
	81:    "HTTP-Alt",
	110:   "POP3",
	123:   "NTP",
	135:   "MSRPC",
	137:   "NetBIOS-NS",
	139:   "NetBIOS-SSN",
	143:   "IMAP",
	161:   "SNMP",
	443:   "HTTPS",
	445:   "SMB",
	465:   "SMTPS",
	515:   "LPD",
	548:   "AFP",
	554:   "RTSP",
	587:   "Submission",
	631:   "IPP",
	853:   "DoT",
	993:   "IMAPS",
	995:   "POP3S",
	1433:  "MSSQL",
	1883:  "MQTT",
	1900:  "UPnP",
	2049:  "NFS",
	2222:  "SSH-Alt",
	3000:  "WebApp",
	3306:  "MySQL",
	3389:  "RDP",
	5000:  "DSM/HTTP",
	5001:  "DSM/HTTPS",
	5353:  "mDNS",
	5357:  "WSD",
	5432:  "PostgreSQL",
	5900:  "VNC",
	5901:  "VNC-1",
	5985:  "WinRM",
	5986:  "WinRM-S",
	6379:  "Redis",
	8000:  "HTTP-Alt",
	8006:  "Proxmox",
	8080:  "HTTP-Proxy",
	8081:  "HTTP-Alt",
	8123:  "HomeAssist",
	8291:  "WinBox",
	8443:  "HTTPS-Alt",
	8728:  "RouterOS-API",
	8883:  "MQTTS",
	8888:  "HTTP-Alt",
	9000:  "WebApp",
	9100:  "JetDirect",
	9443:  "HTTPS-Alt",
	34567: "DVR/XMEye",
	37777: "Dahua-DVR",
}

// ServiceName returns a friendly name for a TCP port.
func ServiceName(port int) string {
	if name, ok := ServiceNames[port]; ok {
		return name
	}
	return "TCP"
}

// GrabHTTP fetches the page <title> and Server header from an HTTP or HTTPS port.
func GrabHTTP(ctx context.Context, ip string, port int, useTLS bool, timeout time.Duration) (title, server string) {
	if timeout < 350*time.Millisecond {
		timeout = 350 * time.Millisecond
	}
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://%s:%d/", scheme, ip, port)

	tr := &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DisableKeepAlives: true,
		DialContext: (&net.Dialer{
			Timeout: timeout,
		}).DialContext,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		Timeout:   timeout + 300*time.Millisecond,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 2 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("User-Agent", "probewire/0.2")

	resp, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()

	server = strings.TrimSpace(resp.Header.Get("Server"))
	if server == "" {
		if auth := resp.Header.Get("WWW-Authenticate"); auth != "" {
			server = strings.TrimSpace(auth)
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024))
	if err == nil {
		if m := titleRe.FindSubmatch(body); len(m) == 2 {
			t := strings.TrimSpace(spaceRe.ReplaceAllString(string(m[1]), " "))
			t = strings.ReplaceAll(t, "&amp;", "&")
			t = strings.ReplaceAll(t, "&lt;", "<")
			t = strings.ReplaceAll(t, "&gt;", ">")
			if len(t) > 90 {
				t = t[:89] + "…"
			}
			title = t
		}
	}
	return title, server
}

// GrabTLSCert inspects the leaf TLS certificate subject/issuer (great for routers, NAS, cameras).
func GrabTLSCert(ctx context.Context, ip string, port int, timeout time.Duration) (subject, issuer string) {
	if timeout < 350*time.Millisecond {
		timeout = 350 * time.Millisecond
	}
	d := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		Config:    &tls.Config{InsecureSkipVerify: true},
	}
	conn, err := d.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ip, port))
	if err != nil {
		return "", ""
	}
	defer conn.Close()

	tc, ok := conn.(*tls.Conn)
	if !ok {
		return "", ""
	}
	certs := tc.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", ""
	}
	leaf := certs[0]
	subjParts := []string{}
	if leaf.Subject.CommonName != "" {
		subjParts = append(subjParts, leaf.Subject.CommonName)
	}
	if len(leaf.Subject.Organization) > 0 && leaf.Subject.Organization[0] != "" {
		subjParts = append(subjParts, leaf.Subject.Organization[0])
	}
	issParts := []string{}
	if leaf.Issuer.CommonName != "" {
		issParts = append(issParts, leaf.Issuer.CommonName)
	} else if len(leaf.Issuer.Organization) > 0 {
		issParts = append(issParts, leaf.Issuer.Organization[0])
	}
	return strings.Join(subjParts, " / "), strings.Join(issParts, " / ")
}

// GrabSSH reads the initial SSH identification banner (e.g. SSH-2.0-ROSSSH, OpenSSH_9.x).
func GrabSSH(ctx context.Context, ip string, port int, timeout time.Duration) string {
	if timeout < 300*time.Millisecond {
		timeout = 300 * time.Millisecond
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ip, port))
	if err != nil {
		return ""
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return cleanBanner(line)
}

// GrabRTSP sends an RTSP OPTIONS probe to identify IP cameras and NVRs.
func GrabRTSP(ctx context.Context, ip string, port int, timeout time.Duration) string {
	if timeout < 350*time.Millisecond {
		timeout = 350 * time.Millisecond
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ip, port))
	if err != nil {
		return ""
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))
	req := fmt.Sprintf("OPTIONS rtsp://%s:%d/ RTSP/1.0\r\nCSeq: 1\r\nUser-Agent: probewire/0.2\r\n\r\n", ip, port)
	if _, err := conn.Write([]byte(req)); err != nil {
		return ""
	}

	sc := bufio.NewScanner(io.LimitReader(conn, 2048))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "server:") {
			return cleanBanner(line[7:])
		}
	}
	return ""
}

func cleanBanner(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		}
	}
	res := strings.TrimSpace(b.String())
	if len(res) > 90 {
		res = res[:89] + "…"
	}
	return res
}

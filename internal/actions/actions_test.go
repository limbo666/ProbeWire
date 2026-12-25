package actions

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/probewire/probewire/internal/models"
)

func TestShouldTrigger(t *testing.T) {
	cfg := models.ActionConfig{
		WebhookEnabled: true,
		WebhookURL:     "http://example.local/hook",
		Events:         []string{"NEW_HOST", "HOST_OFFLINE"},
	}
	if ShouldTrigger(cfg, models.ChangeEvent{Type: "BASELINE"}) {
		t.Fatal("BASELINE must never trigger actions")
	}
	if !ShouldTrigger(cfg, models.ChangeEvent{Type: "NEW_HOST"}) {
		t.Fatal("NEW_HOST should trigger")
	}
	if ShouldTrigger(cfg, models.ChangeEvent{Type: "PORT_OPENED"}) {
		t.Fatal("unselected event should not trigger")
	}
	cfg.WebhookEnabled = false
	if ShouldTrigger(cfg, models.ChangeEvent{Type: "NEW_HOST"}) {
		t.Fatal("disabled actions should not trigger")
	}
	cfg.PopupEnabled = true
	if !ShouldTrigger(cfg, models.ChangeEvent{Type: "NEW_HOST"}) {
		t.Fatal("popup-only action should trigger")
	}
	if got := NormalizePopupCorner("TOP-LEFT"); got != "top-left" {
		t.Fatalf("expected top-left, got %q", got)
	}
	if got := NormalizePopupCorner("invalid"); got != "bottom-right" {
		t.Fatalf("expected bottom-right fallback, got %q", got)
	}
}

func TestIsIgnoredRules(t *testing.T) {
	cfg := models.ActionConfig{
		PopupEnabled:        true,
		Events:              []string{"NEW_HOST", "HOST_OFFLINE"},
		IgnoreRandomizedMAC: true,
		IgnoreTypes:         []string{"mobile", "media"},
		IgnoreHosts: []string{
			"# sleeping devices and guest pool",
			"AA-BB-CC-11-22-33",
			"192.168.1.50",
			"192.168.1.100-120",
			"192.168.1.200/29",
			"name:nikos-phone",
			"vendor:sonos",
			"group:guests",
		},
	}

	cases := []struct {
		name string
		ev   models.ChangeEvent
		want bool
	}{
		{"randomized MAC bit", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.71", MAC: "B2:2F:90:8F:C6:9D"}, true},
		{"mobile type", models.ChangeEvent{Type: "HOST_OFFLINE", IP: "192.168.1.20", DeviceType: "mobile"}, true},
		{"exact MAC dash form", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.21", MAC: "aa:bb:cc:11:22:33"}, true},
		{"exact IP", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.50"}, true},
		{"IP short range", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.115"}, true},
		{"CIDR match", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.205"}, true},
		{"name rule", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.22", Name: "Nikos-Phone.lan"}, true},
		{"vendor rule", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.23", Vendor: "Sonos, Inc."}, true},
		{"group rule", models.ChangeEvent{Type: "NEW_HOST", IP: "192.168.1.24", Group: "Guests"}, true},
		{"important server alerts", models.ChangeEvent{Type: "HOST_OFFLINE", IP: "192.168.1.10", MAC: "6C:3B:6B:E1:08:18", DeviceType: "server", Vendor: "Routerboard.com"}, false},
	}

	for _, tc := range cases {
		if got := IsIgnored(cfg, tc.ev); got != tc.want {
			t.Errorf("%s: IsIgnored() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPerHostRulesForKnownDevices(t *testing.T) {
	cfg := models.ActionConfig{
		PopupEnabled: true,
		SoundEnabled: false,
		Events:       []string{"NEW_HOST", "HOST_OFFLINE"},
		IgnoreTypes:  []string{"mobile"},
		HostRules: []models.HostActionRule{
			{
				Key:  "6C:3B:6B:E1:08:18",
				Mode: "mute",
			},
			{
				Key:              "AA-BB-CC-DD-EE-01",
				Mode:             "custom",
				Events:           []string{"HOST_OFFLINE", "MAC_CHANGED"},
				OverrideChannels: true,
				PopupEnabled:     false,
				SoundEnabled:     true,
			},
		},
	}

	// Muted known host ignores even HOST_OFFLINE.
	if ShouldTrigger(cfg, models.ChangeEvent{Type: "HOST_OFFLINE", IP: "192.168.1.57", MAC: "6C:3B:6B:E1:08:18"}) {
		t.Fatal("muted known host must not trigger")
	}
	// Custom rule overrides global IgnoreTypes: ["mobile"] and changes channels to Sound-only.
	eff, ok := ResolveForEvent(cfg, models.ChangeEvent{
		Type: "HOST_OFFLINE", IP: "192.168.1.99", MAC: "AA:BB:CC:DD:EE:01", DeviceType: "mobile",
	})
	if !ok {
		t.Fatal("custom per-host rule should override global mobile ignore")
	}
	if eff.PopupEnabled || !eff.SoundEnabled {
		t.Fatalf("expected sound-only override, got popup=%v sound=%v", eff.PopupEnabled, eff.SoundEnabled)
	}
	// Custom rule restricts events: NEW_HOST should not trigger for that device.
	if ShouldTrigger(cfg, models.ChangeEvent{
		Type: "NEW_HOST", IP: "192.168.1.99", MAC: "AA:BB:CC:DD:EE:01", DeviceType: "mobile",
	}) {
		t.Fatal("custom rule should block events not listed in rule.Events")
	}
}

func TestExpandTemplateStripsNewlines(t *testing.T) {
	ev := models.ChangeEvent{
		Type:    "NEW_HOST",
		IP:      "192.168.1.42",
		MAC:     "AA:BB:CC:DD:EE:FF",
		Name:    "Lab\nRouter\r",
		Details: "joined",
		Cycle:   3,
	}
	got := ExpandTemplate("echo {event} {ip} {name} #{cycle}", ev)
	want := "echo NEW_HOST 192.168.1.42 Lab Router #3"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSendWebhookFormats(t *testing.T) {
	var gotBody []byte
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDispatcher()
	ev := models.ChangeEvent{
		Timestamp: time.Now(),
		Type:      "NEW_HOST",
		Severity:  "warn",
		IP:        "10.0.0.5",
		MAC:       "11:22:33:44:55:66",
		Name:      "Printer",
	}

	// Generic JSON with bearer token
	msg, err := d.SendWebhook(context.Background(), models.ActionConfig{
		WebhookURL:    srv.URL,
		WebhookFormat: "generic",
		WebhookToken:  "secret123",
	}, ev)
	if err != nil || !strings.Contains(msg, "200") {
		t.Fatalf("unexpected webhook result: %q %v", msg, err)
	}
	if gotAuth != "Bearer secret123" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(gotBody, &m); err != nil {
		t.Fatalf("invalid generic JSON: %v", err)
	}
	if m["ip"] != "10.0.0.5" || m["event"] != "NEW_HOST" {
		t.Fatalf("unexpected JSON payload: %+v", m)
	}

	// Discord format
	_, err = d.SendWebhook(context.Background(), models.ActionConfig{
		WebhookURL:    srv.URL,
		WebhookFormat: "discord",
	}, ev)
	if err != nil {
		t.Fatalf("discord webhook failed: %v", err)
	}
	if !strings.Contains(string(gotBody), `"content":`) {
		t.Fatalf("expected discord content field, got %s", gotBody)
	}
}

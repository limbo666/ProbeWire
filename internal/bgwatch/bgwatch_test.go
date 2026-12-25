package bgwatch

import (
	"context"
	"sync"
	"testing"

	"github.com/probewire/probewire/internal/models"
)

func TestHeartbeatHysteresis(t *testing.T) {
	var mu sync.Mutex
	var events []models.ChangeEvent
	alive := false

	g := NewGuard(Callbacks{
		GetTargets: func() []Target {
			return []Target{{IP: "192.168.1.1", MAC: "6C:3B:6B:E1:08:18", Name: "Router", DeviceType: "router"}}
		},
		OnEvent: func(ev models.ChangeEvent) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})
	g.probeFn = func(_ context.Context, _ string) (bool, string) { return alive, "6C:3B:6B:E1:08:18" }

	// First miss should NOT alert yet (grace = 2).
	g.runHeartbeatOnce(context.Background())
	if len(events) != 0 {
		t.Fatalf("expected 0 events after 1 miss, got %d", len(events))
	}
	// Second miss should emit HOST_OFFLINE.
	g.runHeartbeatOnce(context.Background())
	if len(events) != 1 || events[0].Type != "HOST_OFFLINE" {
		t.Fatalf("expected HOST_OFFLINE after 2 misses, got %+v", events)
	}
	// Recovery emits HOST_ONLINE immediately.
	alive = true
	g.runHeartbeatOnce(context.Background())
	if len(events) != 2 || events[1].Type != "HOST_ONLINE" {
		t.Fatalf("expected HOST_ONLINE on recovery, got %+v", events)
	}
}

func TestPassiveAnnouncementDedup(t *testing.T) {
	var events []models.ChangeEvent
	g := NewGuard(Callbacks{
		IsKnownOnline: func(ip string) bool { return ip == "192.168.1.10" },
		OnEvent:       func(ev models.ChangeEvent) { events = append(events, ev) },
	})
	// Known online host is skipped.
	g.handleAnnouncement("192.168.1.10", "mDNS")
	if len(events) != 0 {
		t.Fatalf("expected known host to be skipped, got %+v", events)
	}
	// Unknown host emits once within cooldown window.
	g.handleAnnouncement("192.168.1.77", "mDNS")
	g.handleAnnouncement("192.168.1.77", "SSDP")
	if len(events) != 1 || events[0].Type != "NEW_HOST" || events[0].IP != "192.168.1.77" {
		t.Fatalf("expected 1 NEW_HOST event, got %+v", events)
	}
}

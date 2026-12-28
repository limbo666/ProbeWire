package main

import (
	"testing"

	"github.com/probewire/probewire/internal/models"
	"github.com/probewire/probewire/internal/netfp"
)

func TestProfileMatchesFingerprintPreventsPoisoning(t *testing.T) {
	starlink := models.NetworkProfile{
		ID:      "prof-starlink",
		Name:    "Starlink",
		Targets: "192.168.1.0/24",
	}

	// Same Starlink network -> matches
	if !profileMatchesFingerprint(starlink, netfp.Detected{ID: "fp-sl", CIDR: "192.168.1.0/24", Known: true, Name: "Starlink"}) {
		t.Fatalf("expected Starlink profile to match Starlink fingerprint")
	}

	// Work /23 network (GW 192.168.1.1) -> MUST NOT match Starlink!
	if profileMatchesFingerprint(starlink, netfp.Detected{ID: "fp-work", CIDR: "192.168.0.0/23", GatewayIP: "192.168.1.1", Known: false}) {
		t.Fatalf("expected Work /23 network NOT to match Starlink profile")
	}

	// Different named network that also uses 192.168.1.0/24 -> MUST NOT match Starlink!
	if profileMatchesFingerprint(starlink, netfp.Detected{ID: "fp-office", CIDR: "192.168.1.0/24", Known: true, Name: "Athens Office"}) {
		t.Fatalf("expected Athens Office fingerprint NOT to match Starlink profile")
	}

	// Default (Ad-hoc) profile is always safe
	def := models.NetworkProfile{ID: "default", Name: "Default (Ad-hoc)"}
	if !profileMatchesFingerprint(def, netfp.Detected{ID: "fp-anything", CIDR: "10.0.0.0/24", Known: false}) {
		t.Fatalf("expected default profile to always match safely")
	}
}

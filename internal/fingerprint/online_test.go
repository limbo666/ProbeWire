package fingerprint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckVendorOnlineDetectsDifferenceAndMatch(t *testing.T) {
	srvLookup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"found":true,"isRand":false,"company":"Acme Networking Corp","country":"US","type":"MA-L","updated":"2025-10-01"}`))
	}))
	defer srvLookup.Close()

	srvVendors := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("Acme Networking Corp"))
	}))
	defer srvVendors.Close()

	oldL, oldV := macLookupBaseURL, macVendorsBaseURL
	macLookupBaseURL = srvLookup.URL + "/"
	macVendorsBaseURL = srvVendors.URL + "/"
	defer func() {
		macLookupBaseURL = oldL
		macVendorsBaseURL = oldV
	}()

	// Local differs ("Unknown") -> Different must be true and BestOnline populated.
	xc := CheckVendorOnline(context.Background(), "00:11:22:33:44:55", "Unknown")
	if !xc.Different || xc.BestOnline != "Acme Networking Corp" || len(xc.Matches) != 2 {
		t.Fatalf("expected different=true with Acme Networking Corp, got %+v", xc)
	}
	if xc.Matches[0].BlockType != "MA-L" || xc.Matches[0].Country != "US" || xc.Matches[0].Updated != "2025-10-01" {
		t.Fatalf("expected metadata from maclookup.app, got %+v", xc.Matches[0])
	}

	// Local matches ignoring punctuation/case -> Different must be false.
	xcMatch := CheckVendorOnline(context.Background(), "00:11:22:33:44:55", "acme networking, corp.")
	if xcMatch.Different {
		t.Fatalf("expected different=false when normalized names match, got %+v", xcMatch)
	}
}

func TestCheckVendorOnlineHandlesNotFoundGracefully(t *testing.T) {
	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv404.Close()

	oldL, oldV := macLookupBaseURL, macVendorsBaseURL
	macLookupBaseURL = srv404.URL + "/"
	macVendorsBaseURL = srv404.URL + "/"
	defer func() {
		macLookupBaseURL = oldL
		macVendorsBaseURL = oldV
	}()

	xc := CheckVendorOnline(context.Background(), "02:AA:BB:CC:DD:EE", "Randomized / Private MAC")
	if xc.Different || xc.BestOnline != "" || !xc.Randomized {
		t.Fatalf("expected no difference and randomized=true for 404, got %+v", xc)
	}
}

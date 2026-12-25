package wlan

import "testing"

func TestFreqToBandAndChannel(t *testing.T) {
	b, ch, mhz := FreqToBandAndChannel(2412000)
	if b != "2.4 GHz" || ch != 1 || mhz != 2412 {
		t.Fatalf("2412000 -> (%s, %d, %d)", b, ch, mhz)
	}
	b, ch, mhz = FreqToBandAndChannel(2437000)
	if b != "2.4 GHz" || ch != 6 || mhz != 2437 {
		t.Fatalf("2437000 -> (%s, %d, %d)", b, ch, mhz)
	}
	b, ch, mhz = FreqToBandAndChannel(5180000)
	if b != "5 GHz" || ch != 36 || mhz != 5180 {
		t.Fatalf("5180000 -> (%s, %d, %d)", b, ch, mhz)
	}
	b, ch, mhz = FreqToBandAndChannel(5975000)
	if b != "6 GHz" || ch != 5 || mhz != 5975 {
		t.Fatalf("5975000 -> (%s, %d, %d)", b, ch, mhz)
	}
}

func TestParseIEsBSSLoadAndHE(t *testing.T) {
	// Tag 11 (BSS Load): 7 stations, utilization 128/255 (~50%)
	// Tag 255 (Extension): extTag 35 (HE Capabilities -> Wi-Fi 6)
	ie := []byte{
		11, 5, 7, 0, 128, 0, 0,
		255, 2, 35, 0,
	}
	res := ParseIEs(ie)
	if !res.HasBSSLoad || res.StationCount != 7 || res.ChannelUtilPct != 50 {
		t.Fatalf("unexpected BSS Load: %+v", res)
	}
	if !res.HasHE {
		t.Fatal("expected HasHE true")
	}
	if gen := DeriveWiFiGen(res, "6 GHz", "802.11ax"); gen != "Wi-Fi 6E" {
		t.Fatalf("expected Wi-Fi 6E, got %s", gen)
	}
}

func TestAnalyzeChannelsRecommendsCleanest(t *testing.T) {
	aps := []AccessPoint{
		{Band: "2.4 GHz", Channel: 1, RSSIdBm: -45},
		{Band: "2.4 GHz", Channel: 1, RSSIdBm: -52},
		{Band: "2.4 GHz", Channel: 6, RSSIdBm: -50},
	}
	bands := AnalyzeChannels(aps)
	if len(bands) != 1 || bands[0].Band != "2.4 GHz" {
		t.Fatalf("expected 2.4 GHz band summary, got %+v", bands)
	}
	if bands[0].RecommendedChannel != 11 {
		t.Fatalf("expected cleanest channel 11, got %d", bands[0].RecommendedChannel)
	}
}

func TestClampWidth24GHzAndVHTCap(t *testing.T) {
	// Tag 191 (VHT Capabilities) should not force 80 MHz width, and 2.4 GHz clamps > 40 MHz.
	ie := []byte{191, 12, 0x04, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	res := ParseIEs(ie)
	if !res.HasVHT {
		t.Fatal("expected HasVHT true")
	}
	if res.WidthMHz != 20 {
		t.Fatalf("expected capability-only IE to stay 20 MHz, got %d", res.WidthMHz)
	}
	if got := ClampWidthForBand("2.4 GHz", 80); got != 40 {
		t.Fatalf("expected 2.4 GHz clamp to 40 MHz, got %d", got)
	}
}

func TestSingleConnectedAPStaysRecommended(t *testing.T) {
	aps := []AccessPoint{
		{Band: "2.4 GHz", Channel: 6, RSSIdBm: -73, IsConnected: true},
	}
	bands := AnalyzeChannels(aps)
	if len(bands) != 1 || bands[0].RecommendedChannel != 6 {
		t.Fatalf("expected isolated connected AP on Ch 6 to remain recommended, got %+v", bands)
	}
}

package wlan

import (
	"math"
	"sort"
)

// FreqToBandAndChannel converts a Wi-Fi center frequency in MHz (or kHz when >100000) to band & channel.
func FreqToBandAndChannel(freq uint32) (band string, channel int, freqMHz int) {
	if freq > 100000 {
		freqMHz = int(freq / 1000)
	} else {
		freqMHz = int(freq)
	}
	switch {
	case freqMHz >= 2412 && freqMHz <= 2472:
		return "2.4 GHz", (freqMHz - 2407) / 5, freqMHz
	case freqMHz == 2484:
		return "2.4 GHz", 14, freqMHz
	case freqMHz >= 5000 && freqMHz < 5925:
		return "5 GHz", (freqMHz - 5000) / 5, freqMHz
	case freqMHz >= 5925 && freqMHz <= 7125:
		return "6 GHz", (freqMHz - 5950) / 5, freqMHz
	default:
		return "Unknown", 0, freqMHz
	}
}

// RSSIToQualityPct maps dBm roughly to Windows-style 0–100% signal quality.
func RSSIToQualityPct(rssi int) int {
	if rssi <= -100 {
		return 0
	}
	if rssi >= -50 {
		return 100
	}
	return 2 * (rssi + 100)
}

// ParsedIEs holds useful metadata decoded from raw 802.11 Information Elements.
type ParsedIEs struct {
	WidthMHz       int
	HasHT          bool // 802.11n (Wi-Fi 4)
	HasVHT         bool // 802.11ac (Wi-Fi 5)
	HasHE          bool // 802.11ax (Wi-Fi 6 / 6E)
	HasEHT         bool // 802.11be (Wi-Fi 7)
	HasRSN         bool
	HasWPA         bool
	HasSAE         bool
	HasEnterprise  bool
	HasBSSLoad     bool
	StationCount   int
	ChannelUtilPct int
}

// ParseIEs decodes raw 802.11 Information Elements (tag, len, value...) safely.
func ParseIEs(ie []byte) ParsedIEs {
	res := ParsedIEs{WidthMHz: 20}
	for i := 0; i+2 <= len(ie); {
		tag := ie[i]
		l := int(ie[i+1])
		valStart := i + 2
		valEnd := valStart + l
		if valEnd > len(ie) {
			break
		}
		val := ie[valStart:valEnd]

		switch tag {
		case 11: // BSS Load IE (stationCount u16 LE, channelUtil u8 0..255)
			if len(val) >= 3 {
				res.HasBSSLoad = true
				res.StationCount = int(val[0]) | (int(val[1]) << 8)
				res.ChannelUtilPct = int(math.Round(float64(val[2]) * 100.0 / 255.0))
			}
		case 45: // HT Capabilities (802.11n) — marks capability only; width from HT Operation when present
			res.HasHT = true
		case 61: // HT Operation
			res.HasHT = true
			if len(val) >= 2 && (val[1]&0x04) != 0 && (val[1]&0x03) != 0 && res.WidthMHz < 40 {
				res.WidthMHz = 40
			}
		case 48: // RSN IE (WPA2 / WPA3)
			res.HasRSN = true
			parseRSNAKM(val, &res)
		case 191: // VHT Capabilities (802.11ac) — capability flag only (some APs advertise on 2.4 GHz)
			res.HasVHT = true
		case 192: // VHT Operation (actual operating width)
			res.HasVHT = true
			if len(val) >= 3 {
				switch val[0] {
				case 1:
					if res.WidthMHz < 80 {
						res.WidthMHz = 80
					}
				case 2, 3:
					if res.WidthMHz < 160 {
						res.WidthMHz = 160
					}
				}
			}
		case 221: // Vendor Specific (WPA1 Microsoft OUI 00:50:F2:01)
			if len(val) >= 4 && val[0] == 0x00 && val[1] == 0x50 && val[2] == 0xF2 && val[3] == 0x01 {
				res.HasWPA = true
			}
		case 255: // Extension tag (HE / EHT)
			if len(val) >= 1 {
				extTag := val[0]
				switch extTag {
				case 35, 36: // HE Capabilities / HE Operation (Wi-Fi 6 / 6E)
					res.HasHE = true
				case 106, 108: // EHT Operation / Capabilities (Wi-Fi 7)
					res.HasEHT = true
					if extTag == 106 && len(val) >= 3 {
						switch val[2] & 0x07 {
						case 4:
							res.WidthMHz = 320
						case 3:
							if res.WidthMHz < 160 {
								res.WidthMHz = 160
							}
						case 2:
							if res.WidthMHz < 80 {
								res.WidthMHz = 80
							}
						}
					}
				}
			}
		}
		i = valEnd
	}
	return res
}

func parseRSNAKM(val []byte, res *ParsedIEs) {
	// Skip version (2) + group cipher (4)
	if len(val) < 10 {
		return
	}
	p := 6
	pairwiseCount := int(val[p]) | (int(val[p+1]) << 8)
	p += 2 + pairwiseCount*4
	if p+2 > len(val) {
		return
	}
	akmCount := int(val[p]) | (int(val[p+1]) << 8)
	p += 2
	for k := 0; k < akmCount && p+4 <= len(val); k++ {
		if val[p] == 0x00 && val[p+1] == 0x0F && val[p+2] == 0xAC {
			switch val[p+3] {
			case 1, 3, 5, 11, 12, 13, 14, 15, 16, 17, 23:
				res.HasEnterprise = true
			case 8, 9, 24:
				res.HasSAE = true
			}
		}
		p += 4
	}
}

// ClampWidthForBand prevents impossible channel widths caused by vendor IEs (e.g. VHT on 2.4 GHz).
func ClampWidthForBand(band string, widthMHz int) int {
	if widthMHz <= 0 {
		widthMHz = 20
	}
	if band == "2.4 GHz" && widthMHz > 40 {
		return 40
	}
	return widthMHz
}

// DeriveWiFiGen returns a friendly Wi-Fi generation string.
func DeriveWiFiGen(ies ParsedIEs, band string, fallbackPHY string) string {
	switch {
	case ies.HasEHT:
		return "Wi-Fi 7"
	case ies.HasHE && band == "6 GHz":
		return "Wi-Fi 6E"
	case ies.HasHE:
		return "Wi-Fi 6"
	case ies.HasVHT:
		return "Wi-Fi 5"
	case ies.HasHT:
		return "Wi-Fi 4"
	default:
		return fallbackPHY
	}
}

// DeriveSecurity summarizes authentication/security from RSN/WPA IEs and fallback string.
func DeriveSecurity(ies ParsedIEs, fallback string) string {
	if ies.HasRSN {
		if ies.HasSAE && ies.HasEnterprise {
			return "WPA3-Enterprise"
		}
		if ies.HasSAE {
			return "WPA3-Personal"
		}
		if ies.HasEnterprise {
			return "WPA2-Enterprise"
		}
		return "WPA2-Personal"
	}
	if ies.HasWPA {
		return "WPA-Personal"
	}
	if fallback != "" {
		return fallback
	}
	return "Open"
}

// AnalyzeChannels computes congestion scores & best-channel recommendations per band.
func AnalyzeChannels(aps []AccessPoint) []BandSummary {
	var summaries []BandSummary

	// 2.4 GHz (standard channels 1..13, recommend among non-overlapping 1, 6, 11)
	s24 := buildBandSummary("2.4 GHz", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}, []int{1, 6, 11}, aps, true)
	if s24.APCount > 0 {
		summaries = append(summaries, s24)
	}

	// 5 GHz (UNII-1 + common UNII-3 + DFS channels present)
	ch5Set := map[int]bool{36: true, 40: true, 44: true, 48: true, 149: true, 153: true, 157: true, 161: true}
	for _, ap := range aps {
		if ap.Band == "5 GHz" && ap.Channel > 0 {
			ch5Set[ap.Channel] = true
		}
	}
	ch5 := make([]int, 0, len(ch5Set))
	for ch := range ch5Set {
		ch5 = append(ch5, ch)
	}
	sort.Ints(ch5)
	s5 := buildBandSummary("5 GHz", ch5, []int{36, 40, 44, 48, 149, 153, 157, 161}, aps, false)
	if s5.APCount > 0 {
		summaries = append(summaries, s5)
	}

	// 6 GHz (only include if 6 GHz APs detected)
	ch6Set := map[int]bool{}
	for _, ap := range aps {
		if ap.Band == "6 GHz" && ap.Channel > 0 {
			ch6Set[ap.Channel] = true
		}
	}
	if len(ch6Set) > 0 {
		ch6 := make([]int, 0, len(ch6Set))
		for ch := range ch6Set {
			ch6 = append(ch6, ch)
		}
		sort.Ints(ch6)
		summaries = append(summaries, buildBandSummary("6 GHz", ch6, ch6, aps, false))
	}

	return summaries
}

func buildBandSummary(band string, channels []int, prefer []int, aps []AccessPoint, checkOverlap bool) BandSummary {
	bandAPs := []AccessPoint{}
	for _, ap := range aps {
		if ap.Band == band {
			bandAPs = append(bandAPs, ap)
		}
	}

	preferSet := map[int]bool{}
	for _, c := range prefer {
		preferSet[c] = true
	}

	stats := make([]ChannelStat, 0, len(channels))
	bestCh := 0
	bestScore := 1e9

	for _, ch := range channels {
		st := ChannelStat{
			Band:          band,
			Channel:       ch,
			CenterFreqMHz: channelToFreq(band, ch),
		}
		utilSum, utilCnt := 0, 0
		score := 0.0

		for _, ap := range bandAPs {
			dist := ap.Channel - ch
			if dist < 0 {
				dist = -dist
			}
			// Weight AP interference by signal strength (stronger neighbor = more airtime contention).
			weight := math.Max(0.15, float64(RSSIToQualityPct(ap.RSSIdBm))/100.0)

			if ap.Channel == ch {
				st.APCount++
				if st.StrongestRSSI == 0 || ap.RSSIdBm > st.StrongestRSSI {
					st.StrongestRSSI = ap.RSSIdBm
				}
				if ap.HasBSSLoad {
					utilSum += ap.ChannelUtilPct
					utilCnt++
				}
				score += 20.0 * weight
			} else if checkOverlap && dist <= 4 {
				st.OverlapCount++
				overlapFactor := float64(5-dist) / 5.0
				score += 12.0 * weight * overlapFactor
			}
		}

		if utilCnt > 0 {
			st.AvgUtilPct = utilSum / utilCnt
			score = score*0.7 + float64(st.AvgUtilPct)*0.3
		}
		if score > 100 {
			score = 100
		}
		st.CongestionScore = math.Round(score*10) / 10
		stats = append(stats, st)

		if (len(preferSet) == 0 || preferSet[ch]) && st.CongestionScore < bestScore {
			bestScore = st.CongestionScore
			bestCh = ch
		}
	}

	if (len(bandAPs) == 1 && bandAPs[0].IsConnected) && (len(preferSet) == 0 || preferSet[bandAPs[0].Channel]) {
		// Only our own AP is visible on a standard non-overlapping channel — no neighbor interference!
		bestCh = bandAPs[0].Channel
	}

	for i := range stats {
		if stats[i].Channel == bestCh {
			stats[i].Recommended = true
		}
	}

	return BandSummary{
		Band:               band,
		APCount:            len(bandAPs),
		RecommendedChannel: bestCh,
		Channels:           stats,
	}
}

func channelToFreq(band string, ch int) int {
	switch band {
	case "2.4 GHz":
		if ch == 14 {
			return 2484
		}
		return 2407 + ch*5
	case "5 GHz":
		return 5000 + ch*5
	case "6 GHz":
		return 5950 + ch*5
	default:
		return 0
	}
}

package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/probewire/probewire/internal/executil"
	"github.com/probewire/probewire/internal/fingerprint"
	"github.com/probewire/probewire/internal/models"
)

const maxLogEntries = 50

// LogEntry records one automated action execution outcome for auditing in Options / CLI.
type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Kind      string    `json:"kind"`  // sound | webhook | script
	Event     string    `json:"event"` // NEW_HOST, HOST_OFFLINE, TEST, ...
	Target    string    `json:"target"`
	OK        bool      `json:"ok"`
	Message   string    `json:"message"`
}

// Dispatcher evaluates Watch ChangeEvents and fires configured automated actions asynchronously.
type Dispatcher struct {
	mu          sync.Mutex
	log         []LogEntry
	client      *http.Client
	theme       string
	snoozeUntil time.Time
	onLog       func(LogEntry)
}

// SetSnooze pauses all automated event actions for d (0 clears snooze).
func (d *Dispatcher) SetSnooze(dura time.Duration) {
	d.mu.Lock()
	if dura <= 0 {
		d.snoozeUntil = time.Time{}
	} else {
		d.snoozeUntil = time.Now().Add(dura)
	}
	d.mu.Unlock()
}

// SnoozeRemaining returns remaining snooze duration (0 if not snoozed).
func (d *Dispatcher) SnoozeRemaining() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.snoozeUntil.IsZero() {
		return 0
	}
	rem := time.Until(d.snoozeUntil)
	if rem <= 0 {
		d.snoozeUntil = time.Time{}
		return 0
	}
	return rem
}

// NewDispatcher creates a ready-to-use Dispatcher with safe HTTP timeouts.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		client: &http.Client{Timeout: 6 * time.Second},
		theme:  "dark",
	}
}

// SetTheme updates the active UI theme ("dark" or "light") used by native corner popup windows.
func (d *Dispatcher) SetTheme(theme string) {
	d.mu.Lock()
	if strings.EqualFold(theme, "light") {
		d.theme = "light"
	} else {
		d.theme = "dark"
	}
	d.mu.Unlock()
}

func (d *Dispatcher) getTheme() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.theme == "" {
		return "dark"
	}
	return d.theme
}

// SetLogHook installs an optional callback notified after each action execution.
func (d *Dispatcher) SetLogHook(fn func(LogEntry)) {
	d.mu.Lock()
	d.onLog = fn
	d.mu.Unlock()
}

// Log returns newest-first delivery records (up to 50).
func (d *Dispatcher) Log() []LogEntry {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]LogEntry, len(d.log))
	copy(out, d.log)
	return out
}

// ClearLog wipes recorded delivery log entries.
func (d *Dispatcher) ClearLog() {
	d.mu.Lock()
	d.log = nil
	d.mu.Unlock()
}

func (d *Dispatcher) record(entry LogEntry) {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}
	d.mu.Lock()
	d.log = append([]LogEntry{entry}, d.log...)
	if len(d.log) > maxLogEntries {
		d.log = d.log[:maxLogEntries]
	}
	cb := d.onLog
	d.mu.Unlock()
	if cb != nil {
		cb(entry)
	}
}

// FindHostRule returns the first matching per-host rule for ev (MAC preferred over IP).
func FindHostRule(cfg models.ActionConfig, ev models.ChangeEvent) *models.HostActionRule {
	if len(cfg.HostRules) == 0 {
		return nil
	}
	evMAC := fingerprint.NormalizeMAC(ev.MAC)
	evIP := strings.TrimSpace(ev.IP)
	if evMAC != "" && evMAC != "00:00:00:00:00:00" {
		for i := range cfg.HostRules {
			r := &cfg.HostRules[i]
			if strings.Contains(r.Key, ":") || (strings.Contains(r.Key, "-") && len(r.Key) >= 12) {
				if fingerprint.NormalizeMAC(r.Key) == evMAC {
					return r
				}
			}
		}
	}
	if evIP != "" {
		for i := range cfg.HostRules {
			r := &cfg.HostRules[i]
			if strings.TrimSpace(r.Key) == evIP {
				return r
			}
		}
	}
	return nil
}

// ResolveForEvent applies any matching per-host rule for known devices before falling back
// to global event filters and ignore rules. Per-host "custom" rules take precedence over
// global ignore toggles (so you can mute all mobile devices except one VIP phone).
func ResolveForEvent(cfg models.ActionConfig, ev models.ChangeEvent) (models.ActionConfig, bool) {
	if cfg.ActionsMuted || ev.Type == "" || ev.Type == "BASELINE" {
		return cfg, false
	}
	if rule := FindHostRule(cfg, ev); rule != nil {
		switch strings.ToLower(strings.TrimSpace(rule.Mode)) {
		case "mute":
			return cfg, false
		case "custom":
			eff := cfg
			if rule.OverrideChannels {
				eff.PopupEnabled = rule.PopupEnabled
				eff.SoundEnabled = rule.SoundEnabled
				eff.WebhookEnabled = rule.WebhookEnabled
				eff.ScriptEnabled = rule.ScriptEnabled
			}
			if !eff.SoundEnabled && !eff.PopupEnabled && !eff.WebhookEnabled && !eff.ScriptEnabled {
				return eff, false
			}
			if len(rule.Events) == 0 {
				return eff, true
			}
			for _, t := range rule.Events {
				if strings.EqualFold(strings.TrimSpace(t), ev.Type) {
					return eff, true
				}
			}
			return eff, false
		}
	}
	if !cfg.SoundEnabled && !cfg.PopupEnabled && !cfg.WebhookEnabled && !cfg.ScriptEnabled {
		return cfg, false
	}
	if len(cfg.Events) == 0 {
		return cfg, false
	}
	matched := false
	for _, t := range cfg.Events {
		if strings.EqualFold(strings.TrimSpace(t), ev.Type) {
			matched = true
			break
		}
	}
	if !matched || IsIgnored(cfg, ev) {
		return cfg, false
	}
	return cfg, true
}

// ShouldTrigger reports whether ev should fire actions under cfg (including per-host rules).
func ShouldTrigger(cfg models.ActionConfig, ev models.ChangeEvent) bool {
	_, ok := ResolveForEvent(cfg, ev)
	return ok
}

// IsIgnored reports whether ev should be silenced by IgnoreRandomizedMAC, IgnoreTypes, or IgnoreHosts.
// Supported IgnoreHosts rules (case-insensitive, lines starting with # are comments):
//   - Exact MAC (AA:BB:CC:DD:EE:FF or AA-BB-CC-DD-EE-FF)
//   - Exact IPv4 (192.168.1.71)
//   - IPv4 range (192.168.1.100-120 or 192.168.1.100-192.168.1.120)
//   - CIDR (192.168.1.200/29)
//   - Field match: name:<substr>, vendor:<substr>, group:<substr>
func IsIgnored(cfg models.ActionConfig, ev models.ChangeEvent) bool {
	if cfg.IgnoreRandomizedMAC {
		if ev.RandomizedMAC || (ev.MAC != "" && fingerprint.IsRandomizedMAC(ev.MAC)) {
			return true
		}
	}
	if len(cfg.IgnoreTypes) > 0 && ev.DeviceType != "" {
		evType := strings.ToLower(strings.TrimSpace(ev.DeviceType))
		for _, dt := range cfg.IgnoreTypes {
			if strings.ToLower(strings.TrimSpace(dt)) == evType {
				return true
			}
		}
	}
	evMAC := fingerprint.NormalizeMAC(ev.MAC)
	evIP := net.ParseIP(strings.TrimSpace(ev.IP)).To4()
	evName := strings.ToLower(ev.Name)
	evVendor := strings.ToLower(ev.Vendor)
	evGroup := strings.ToLower(ev.Group)

	for _, raw := range cfg.IgnoreHosts {
		rule := strings.TrimSpace(raw)
		if rule == "" || strings.HasPrefix(rule, "#") {
			continue
		}
		lower := strings.ToLower(rule)
		switch {
		case strings.HasPrefix(lower, "name:"):
			sub := strings.TrimSpace(lower[5:])
			if sub != "" && strings.Contains(evName, sub) {
				return true
			}
		case strings.HasPrefix(lower, "vendor:"):
			sub := strings.TrimSpace(lower[7:])
			if sub != "" && strings.Contains(evVendor, sub) {
				return true
			}
		case strings.HasPrefix(lower, "group:"):
			sub := strings.TrimSpace(lower[6:])
			if sub != "" && strings.Contains(evGroup, sub) {
				return true
			}
		case strings.Contains(rule, "/"):
			if evIP != nil {
				if _, ipNet, err := net.ParseCIDR(rule); err == nil && ipNet.Contains(evIP) {
					return true
				}
			}
		case strings.Contains(rule, "-") && strings.Contains(rule, "."):
			if evIP != nil && ipInRange(evIP, rule) {
				return true
			}
		case strings.Contains(rule, ":") || (strings.Contains(rule, "-") && len(rule) >= 12):
			if evMAC != "" && fingerprint.NormalizeMAC(rule) == evMAC {
				return true
			}
		default:
			if target := net.ParseIP(rule).To4(); target != nil {
				if evIP != nil && evIP.Equal(target) {
					return true
				}
			} else if evName != "" && strings.Contains(evName, lower) {
				return true
			}
		}
	}
	return false
}

func ipInRange(ip net.IP, spec string) bool {
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return false
	}
	startStr := strings.TrimSpace(parts[0])
	endStr := strings.TrimSpace(parts[1])
	startIP := net.ParseIP(startStr).To4()
	if startIP == nil {
		return false
	}
	var endIP net.IP
	if strings.Contains(endStr, ".") {
		endIP = net.ParseIP(endStr).To4()
	} else if last, err := strconv.Atoi(endStr); err == nil && last >= 0 && last <= 255 {
		endIP = net.IPv4(startIP[0], startIP[1], startIP[2], byte(last)).To4()
	}
	if endIP == nil {
		return false
	}
	val := ipv4ToUint32(ip)
	lo, hi := ipv4ToUint32(startIP), ipv4ToUint32(endIP)
	if lo > hi {
		lo, hi = hi, lo
	}
	return val >= lo && val <= hi
}

func ipv4ToUint32(ip net.IP) uint32 {
	v := ip.To4()
	return uint32(v[0])<<24 | uint32(v[1])<<16 | uint32(v[2])<<8 | uint32(v[3])
}

// Dispatch evaluates cfg against ev (applying per-host rules for known hosts) and fires enabled actions.
func (d *Dispatcher) Dispatch(cfg models.ActionConfig, ev models.ChangeEvent) {
	if d.SnoozeRemaining() > 0 {
		return
	}
	eff, ok := ResolveForEvent(cfg, ev)
	if !ok {
		return
	}
	cfg = eff
	if cfg.PopupEnabled {
		go func() {
			corner := NormalizePopupCorner(cfg.PopupCorner)
			dur := cfg.PopupDurationSec
			if dur < 2 {
				dur = 6
			}
			err := ShowPopup(ev, corner, dur, d.getTheme())
			d.record(LogEntry{
				Kind:    "popup",
				Event:   ev.Type,
				Target:  corner,
				OK:      err == nil,
				Message: errOrText(err, fmt.Sprintf("Shown at %s (%ds)", corner, dur)),
			})
		}()
	}
	if cfg.SoundEnabled {
		go func() {
			err := PlaySound(ev.Severity)
			d.record(LogEntry{
				Kind:    "sound",
				Event:   ev.Type,
				Target:  ev.IP,
				OK:      err == nil,
				Message: errOrText(err, "System alert chime played"),
			})
		}()
	}
	if cfg.WebhookEnabled && strings.TrimSpace(cfg.WebhookURL) != "" {
		go func() {
			msg, err := d.SendWebhook(context.Background(), cfg, ev)
			d.record(LogEntry{
				Kind:    "webhook",
				Event:   ev.Type,
				Target:  cfg.WebhookURL,
				OK:      err == nil,
				Message: errOrText(err, msg),
			})
		}()
	}
	if cfg.ScriptEnabled && strings.TrimSpace(cfg.ScriptCommand) != "" {
		go func() {
			msg, err := d.RunScript(context.Background(), cfg.ScriptCommand, ev)
			d.record(LogEntry{
				Kind:    "script",
				Event:   ev.Type,
				Target:  ev.IP,
				OK:      err == nil,
				Message: errOrText(err, msg),
			})
		}()
	}
}

// Test executes a single action synchronously using a synthetic sample event.
func (d *Dispatcher) Test(ctx context.Context, kind string, cfg models.ActionConfig) (string, error) {
	sample := models.ChangeEvent{
		Timestamp: time.Now(),
		Cycle:     1,
		Type:      "NEW_HOST",
		Severity:  "warn",
		IP:        "192.168.1.250",
		MAC:       "AA:BB:CC:DD:EE:FF",
		Name:      "ProbeWire Test Device",
		Vendor:    "ProbeWire Test",
		Details:   "Synthetic test notification from ProbeWire",
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "popup":
		corner := NormalizePopupCorner(cfg.PopupCorner)
		dur := cfg.PopupDurationSec
		if dur < 2 {
			dur = 6
		}
		err := ShowPopup(sample, corner, dur, d.getTheme())
		msg := errOrText(err, fmt.Sprintf("Displayed %s popup at %s (%ds)", d.getTheme(), corner, dur))
		d.record(LogEntry{Kind: "popup", Event: "TEST", Target: corner, OK: err == nil, Message: msg})
		return msg, err
	case "sound":
		err := PlaySound(sample.Severity)
		msg := errOrText(err, "Played native alert chime")
		d.record(LogEntry{Kind: "sound", Event: "TEST", Target: "speaker", OK: err == nil, Message: msg})
		return msg, err
	case "webhook":
		msg, err := d.SendWebhook(ctx, cfg, sample)
		d.record(LogEntry{Kind: "webhook", Event: "TEST", Target: cfg.WebhookURL, OK: err == nil, Message: errOrText(err, msg)})
		return msg, err
	case "script":
		msg, err := d.RunScript(ctx, cfg.ScriptCommand, sample)
		d.record(LogEntry{Kind: "script", Event: "TEST", Target: sample.IP, OK: err == nil, Message: errOrText(err, msg)})
		return msg, err
	default:
		return "", fmt.Errorf("unknown action kind %q (expected popup, sound, webhook, or script)", kind)
	}
}

// FormatWebhookBody encodes ev for generic JSON, Slack, Discord, or ntfy.sh endpoints.
func FormatWebhookBody(format string, ev models.ChangeEvent) ([]byte, string, error) {
	summary := fmt.Sprintf("[ProbeWire %s] %s", ev.Type, strings.TrimSpace(ev.IP+" "+ev.Name))
	if ev.Details != "" {
		summary += " — " + ev.Details
	}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "slack":
		b, err := json.Marshal(map[string]string{"text": summary})
		return b, "application/json", err
	case "discord":
		b, err := json.Marshal(map[string]string{"content": summary})
		return b, "application/json", err
	case "ntfy":
		return []byte(summary), "text/plain; charset=utf-8", nil
	default: // generic JSON
		payload := map[string]interface{}{
			"source":    "probewire",
			"event":     ev.Type,
			"severity":  ev.Severity,
			"cycle":     ev.Cycle,
			"timestamp": ev.Timestamp.UTC().Format(time.RFC3339),
			"ip":        ev.IP,
			"mac":       ev.MAC,
			"name":      ev.Name,
			"vendor":    ev.Vendor,
			"details":   ev.Details,
			"oldValue":  ev.OldValue,
			"newValue":  ev.NewValue,
			"text":      summary,
		}
		b, err := json.Marshal(payload)
		return b, "application/json", err
	}
}

// SendWebhook posts ev to cfg.WebhookURL and verifies a 2xx response.
func (d *Dispatcher) SendWebhook(ctx context.Context, cfg models.ActionConfig, ev models.ChangeEvent) (string, error) {
	rawURL := strings.TrimSpace(cfg.WebhookURL)
	if rawURL == "" {
		return "", fmt.Errorf("webhook URL is empty")
	}
	if !strings.HasPrefix(strings.ToLower(rawURL), "http://") && !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
		return "", fmt.Errorf("webhook URL must start with http:// or https://")
	}
	body, ctype, err := FormatWebhookBody(cfg.WebhookFormat, ev)
	if err != nil {
		return "", err
	}
	cCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(cCtx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("User-Agent", "ProbeWire")
	if strings.EqualFold(cfg.WebhookFormat, "ntfy") {
		req.Header.Set("Title", "ProbeWire: "+ev.Type)
	}
	if tok := strings.TrimSpace(cfg.WebhookToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-ProbeWire-Token", tok)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("HTTP %d OK", resp.StatusCode), nil
}

// ExpandTemplate replaces event placeholders while stripping control characters that could break commands.
func ExpandTemplate(tmpl string, ev models.ChangeEvent) string {
	clean := func(s string) string {
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.TrimSpace(s)
	}
	r := strings.NewReplacer(
		"{ip}", clean(ev.IP),
		"{mac}", clean(ev.MAC),
		"{name}", clean(ev.Name),
		"{vendor}", clean(ev.Vendor),
		"{event}", clean(ev.Type),
		"{severity}", clean(ev.Severity),
		"{details}", clean(ev.Details),
		"{cycle}", strconv.Itoa(ev.Cycle),
	)
	return r.Replace(tmpl)
}

// RunScript executes cmdTemplate silently (CREATE_NO_WINDOW on Windows) with a 15s timeout.
func (d *Dispatcher) RunScript(ctx context.Context, cmdTemplate string, ev models.ChangeEvent) (string, error) {
	tmpl := strings.TrimSpace(cmdTemplate)
	if tmpl == "" {
		return "", fmt.Errorf("script command is empty")
	}
	expanded := ExpandTemplate(tmpl, ev)
	cCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = executil.HideWindow(exec.CommandContext(cCtx, "cmd", "/c", expanded))
	} else {
		cmd = exec.CommandContext(cCtx, "sh", "-c", expanded)
	}
	out, err := cmd.CombinedOutput()
	snippet := strings.TrimSpace(string(out))
	if len(snippet) > 160 {
		snippet = snippet[:157] + "…"
	}
	if err != nil {
		if snippet != "" {
			return "", fmt.Errorf("%w (%s)", err, snippet)
		}
		return "", err
	}
	if snippet != "" {
		return "OK: " + snippet, nil
	}
	return "Executed (exit 0)", nil
}

func errOrText(err error, ok string) string {
	if err != nil {
		return err.Error()
	}
	return ok
}

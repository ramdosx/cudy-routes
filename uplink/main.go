// Watch the kernel uplink on Supa Cudy. Never alter network or firewall state.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

type route struct{ dev, src, gateway string }

func parse(s string) (r route) {
	f := strings.Fields(strings.SplitN(s, "\n", 2)[0])
	for i := 1; i+1 < len(f); i++ {
		switch f[i] {
		case "dev":
			r.dev = f[i+1]
		case "src":
			r.src = f[i+1]
		case "via":
			r.gateway = f[i+1]
		}
	}
	if r.dev == "" || r.src == "" || r.dev == "lo" || r.dev == "br-lan" {
		return route{}
	}
	return
}
func read(cmd string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, cmd, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func active() route           { return parse(read("/sbin/ip", "-4", "route", "get", "1.1.1.1")) }
func uci(key string) string   { return read("/sbin/uci", "-q", "get", "nikki."+key) }
func exists(file string) bool { _, err := os.Stat(file); return err == nil }

type monitor struct {
	last, candidate  route
	samples, missing int
	lost             bool
}

// Two stable samples. One missed route lookup need not mean a disconnect.
func (m *monitor) changed(r route) bool {
	if r.dev == "" {
		m.samples = 0
		m.missing++
		if m.missing >= 2 {
			m.lost = true
		}
		return false
	}
	m.missing = 0
	if m.last.dev == "" && !m.lost {
		m.last = r
	}
	if r == m.last && !m.lost {
		m.samples = 0
		return false
	}
	if r != m.candidate {
		m.candidate = r
		m.samples = 0
	}
	m.samples++
	return m.samples >= 2
}
func (m *monitor) done(r route) { *m = monitor{last: r} }

var client = &http.Client{
	Timeout:       3 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type controller struct{ base, secret string }

func (c controller) call(method, path string, body any, out any) bool {
	var buf bytes.Buffer
	if body != nil && json.NewEncoder(&buf).Encode(body) != nil {
		return false
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return false
	}
	if out == nil {
		return true
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 6<<20)).Decode(out) == nil
}

type group struct {
	Type, Now string
	All       []string
}
type choices map[string]group

func (c controller) snapshot() (choices, int) {
	var p struct{ Proxies choices }
	var rules struct{ Rules []json.RawMessage }
	if !c.call("GET", "/proxies", nil, &p) || !c.call("GET", "/rules", nil, &rules) {
		return nil, 0
	}
	groups := choices{}
	for k, g := range p.Proxies {
		if g.Type == "Selector" && (k == "Travel" || k == "OwnerVPN" || k == "Owner" || strings.HasPrefix(k, "Client_")) {
			if g.Now == "" {
				return nil, 0
			}
			groups[k] = g
		}
	}
	if _, ok := groups["Travel"]; !ok {
		return nil, 0
	}
	return groups, len(rules.Rules)
}

// Repair only selectors whose prior value is still present. Read back to confirm.
func (c controller) confirmed(before choices, count int) bool {
	after, n := c.snapshot()
	if n != count || len(before) != len(after) {
		return false
	}
	same := true
	for name, g := range before {
		a, ok := after[name]
		if !ok {
			return false
		}
		if a.Now == g.Now {
			continue
		}
		if !slices.Contains(a.All, g.Now) {
			return false
		}
		same = false
		if !c.call("PUT", "/proxies/"+url.PathEscape(name), map[string]string{"name": g.Now}, nil) {
			return false
		}
	}
	return same
}

func report(r route, state string) {
	line := fmt.Sprintf("%d %s %s\n", time.Now().Unix(), r.dev, state)
	const path = "/tmp/travel-uplink.status"
	if os.WriteFile(path+".new", []byte(line), 0600) == nil {
		_ = os.Rename(path+".new", path)
	}
	fmt.Print(line)
}

// Never race the panel or the hourly subscription refresh. Busy => defer.
// A successful POST replaces the running process image, not Nikki's firewall.
func reconnect(r route) string {
	lock, err := os.OpenFile("/var/lock/travel-feed", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return "busy"
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return "busy"
	}
	if uci("config.enabled") != "1" || uci("config.profile") != "file:Travel.yaml" {
		return "inactive"
	}
	if !exists("/var/run/nikki/hijacked.flag") || !exists("/var/run/nikki/started.flag") {
		return "waiting"
	}
	c := controller{"http://127.0.0.1:9090", uci("mixin.api_secret")}
	if len(c.secret) < 12 {
		return "waiting"
	}
	before, n := c.snapshot()
	if n < 1 {
		return "waiting"
	}
	if active() != r {
		return "changed"
	}
	report(r, "restarting")
	if !c.call("POST", "/restart", struct{}{}, nil) {
		return "request-failed"
	}
	time.Sleep(900 * time.Millisecond)
	deadline := time.Now().Add(14 * time.Second)
	for time.Now().Before(deadline) {
		if c.confirmed(before, n) {
			return "ready"
		}
		time.Sleep(450 * time.Millisecond)
	}
	return "verify-failed"
}
func main() {
	var m monitor
	var prev string
	var nextCheck, nextTry time.Time
	var pending route
	attempts := 0
	for ; ; time.Sleep(time.Second) {
		// Read procfs while idle. Also re-check the source address on DHCP changes
		// that do not affect the main route table. ip route get sends no packet.
		b, _ := os.ReadFile("/proc/net/route")
		if string(b) == prev && m.samples == 0 && m.missing == 0 && time.Now().Before(nextCheck) {
			continue
		}
		prev = string(b)
		nextCheck = time.Now().Add(6 * time.Second)
		r := active()
		first := m.last.dev == ""
		if !m.changed(r) {
			if first && m.last.dev != "" {
				report(r, "baseline")
			}
			if m.samples == 0 {
				attempts = 0
			}
			continue
		}
		if time.Now().Before(nextTry) {
			continue
		}
		if pending != r {
			attempts = 0
			pending = r
		}
		state := reconnect(r)
		if state == "busy" || state == "changed" {
			continue
		}
		attempts++
		report(r, state)
		nextTry = time.Now().Add(4 * time.Second)
		if (state == "waiting" || state == "request-failed") && attempts < 3 {
			continue
		}
		m.done(r)
		attempts = 0
	}
}

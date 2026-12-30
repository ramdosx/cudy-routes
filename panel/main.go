package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const root = "/etc/routes/"
const profile = "/etc/nikki/profiles/Travel.yaml"
const runtimeFile = "/etc/nikki/run/config.yaml"
const secretPath = "/etc/config/nikki"
const firewall = "/etc/nftables.d/86-routes.nft"
const config = root + "devices.json"
const host = "192.168.200.1"

var secret string
var client = &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func must(ok bool, s string) {
	if !ok {
		panic(s)
	}
}
func read(path string) []byte { b, e := os.ReadFile(path); must(e == nil, "storage"); return b }
func cmd(limit int, name string, args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limit)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "GOMEMLIMIT=95MiB", "GOMAXPROCS=2"}
	b, e := c.Output()
	return b, e == nil
}
func get(name string, args ...string) []byte {
	b, ok := cmd(6, name, args...)
	must(ok, "system")
	return b
}
func uci(k string) string { return strings.TrimSpace(string(get("/sbin/uci", "-q", "get", k))) }
func ubus(method string, args M, obj any) {
	decode(get("/bin/ubus", "call", "supacudy", method, string(encode(args))), obj)
}
func localIP(ip string) bool {
	a, e := netip.ParseAddr(ip)
	return e == nil && a.Is4() && strings.HasPrefix(ip, "192.168.200.") && a.As4()[3] > 1 && a.As4()[3] < 255
}
func authorized(token string) bool {
	if !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(token) || token == strings.Repeat("0", 32) {
		return false
	}
	b, ok := cmd(4, "/bin/ubus", "call", "session", "get", string(encode(M{"ubus_rpc_session": token, "keys": []string{"username"}})))
	var v struct{ Values struct{ Username string } }
	return ok && json.Unmarshal(b, &v) == nil && v.Values.Username == "root"
}
func request(method, path string, data any) ([]byte, bool) {
	var b []byte
	if data != nil {
		b = encode(data)
	}
	q, e := http.NewRequest(method, "http://127.0.0.1:9090"+path, bytes.NewReader(b))
	if e != nil {
		return nil, false
	}
	q.Header.Set("Authorization", "Bearer "+secret)
	q.Header.Set("Content-Type", "application/json")
	r, err := client.Do(q)
	if err != nil {
		return nil, false
	}
	defer r.Body.Close()
	out, e := io.ReadAll(io.LimitReader(r.Body, 3<<20))
	return out, e == nil && r.StatusCode >= 200 && r.StatusCode < 300
}
func api(path string, dst any) { b, ok := request("GET", path, nil); must(ok, "core"); decode(b, dst) }
func proxyList() map[string]Proxy {
	var a struct{ Proxies map[string]Proxy }
	api("/proxies", &a)
	return a.Proxies
}
func stateData() Prefs {
	var p Prefs
	raw := read(config)
	decode(raw, &p)
	// v2 has client-specific edits. Never silently merge or discard a nonempty list.
	if p.Shared.Overrides == nil && p.Shared.Sites == nil {
		var old struct{ Devices map[string]RuleSet }
		decode(raw, &old)
		for _, plan := range old.Devices {
			must(len(plan.Overrides) == 0 && len(plan.Sites) == 0, "conflict")
		}
		p.Shared = RuleSet{Overrides: map[string]string{}, Sites: []Rule{}}
	}
	must(p.Shared.Overrides != nil && p.Shared.Sites != nil, "config")
	for mac, d := range p.Devices {
		if d.Personal.Overrides == nil {
			d.Personal.Overrides = map[string]string{}
		}
		if d.Personal.Sites == nil {
			d.Personal.Sites = []Rule{}
		}
		p.Devices[mac] = d
	}
	must(macRE.MatchString(p.Primary) && localIP(p.Devices[p.Primary].IP), "config")
	return p
}
func normal(d *Device) {
	d.Mac = strings.ToLower(d.Mac)
	d.Name = strings.TrimSpace(d.Name)
}
func getClients() []Client {
	var data struct{ Clients []Client }
	ubus("clients_list", M{}, &data)
	seen := map[string]bool{}
	out := []Client{}
	for _, v := range data.Clients {
		v.Mac = strings.ToLower(v.Mac)
		if macRE.MatchString(v.Mac) && !seen[v.Mac] && localIP(v.IP) {
			out = append(out, v)
			seen[v.Mac] = true
		}
	}
	return out
}
func snapshot(p Prefs, base M) Snapshot {
	var s Snapshot
	if stamp, e := os.ReadFile("/tmp/travel-feed.status"); e == nil {
		s.Status = strings.TrimSpace(string(stamp))
	}
	if stamp, e := os.ReadFile("/tmp/travel-rules.status"); e == nil {
		s.RuleStatus = strings.TrimSpace(string(stamp))
	}
	leases := dhcp()
	for _, c := range getClients() {
		if c.Reserved == c.IP || leases[c.Mac] == c.IP {
			s.Clients = append(s.Clients, c)
		}
	}
	s.Primary = p.Primary
	s.Names = knownNames()
	s.Providers = catalog()
	for m := range p.Devices {
		delete(s.Names, m)
	}
	s.Devices = map[string]Device{}
	s.Active = map[string]string{}
	var view M
	decode(encode(base), &view)
	s.Categories = categories(view)
	s.Shared = p.Shared
	s.DefaultRules = p.DefaultRules
	s.Me = os.Getenv("REMOTE_ADDR")
	live := proxyList()
	selected := map[string]string{}
	for m, v := range p.Devices {
		normal(&v)
		g := id(m, p.Primary)
		if x := live[g].Now; x != "" {
			v.Choice = x
		}
		selected[m] = v.Choice
		s.Devices[m] = v
	}
	for _, k := range live["Travel"].All {
		if k == "SelectedVPN" || k == "AUTO" || ccRE.MatchString(k) || nodeRE.MatchString(k) {
			s.Choices = append(s.Choices, k)
		}
	}
	var provider struct{ Proxies []Proxy }
	api("/providers/proxies/HomeServers", &provider)
	for _, n := range provider.Proxies {
		live[n.Name] = n
	}
	labels, order := readLabels()
	for name, o := range live {
		if nodeRE.MatchString(name) {
			delay := 0
			measured := ""
			if n := len(o.History); n > 0 {
				delay = o.History[n-1].Delay
				measured = o.History[n-1].Time
			}
			s.Nodes = append(s.Nodes, Node{ID: name, Type: o.Type, Delay: delay, Measured: measured, Label: labels[name[3:]], Rank: order[name[3:]]})
		}
		if ccRE.MatchString(name) || name == "SelectedVPN" || name == "AUTO" || name == "Travel" {
			s.Active[name] = o.Now
		}
	}
	sort.Slice(s.Nodes, func(i, j int) bool { return s.Nodes[i].ID < s.Nodes[j].ID })
	var rules struct{ Rules []json.RawMessage }
	api("/rules", &rules)
	s.Rules = len(rules.Rules)
	s.Quality = qualityView()
	s.Version = sum(encode([]any{1, p, s.Providers, s.Names, selected, live["Travel"].Now, s.Choices}))
	s.Busy = sum(read(profile)) != p.Hash || uci("nikki.config.profile") != "file:Travel.yaml" || uci("nikki.mixin.rule") == "1"
	return s
}
func handle() any {
	must(os.Getenv("REQUEST_METHOD") == "POST" && os.Getenv("CONTENT_TYPE") == "application/json", "request")
	must(localIP(os.Getenv("REMOTE_ADDR")) && os.Getenv("SERVER_PORT") == "443" && os.Getenv("HTTPS") == "on", "lan")
	h := os.Getenv("HTTP_HOST")
	must((h == host || h == host+":443") && os.Getenv("HTTP_ORIGIN") == "https://"+host, "origin")
	var req Request
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 48001))
	must(e == nil && len(b) < 48001 && json.Unmarshal(b, &req) == nil, "request")
	must(authorized(req.Session), "auth")
	if _, e := os.Stat(root + "pending"); e == nil {
		return firstRun(req)
	}
	secret = uci("nikki.mixin.api_secret")
	must(len(secret) > 12, "core")
	if req.Action == "quality" {
		return qualityView()
	}
	if req.Action == "measure" {
		return queueQuality(req.Batch)
	}
	if req.Action == "ping" {
		return pingBatch(req.Batch)
	}
	if req.Action == "probe" {
		must(nodeRE.MatchString(req.Node) || ccRE.MatchString(req.Node) || req.Node == "AUTO" || req.Node == "SelectedVPN", "choice")
		var t struct{ Delay int }
		path := "/proxies/" + url.PathEscape(req.Node) + "/delay"
		if nodeRE.MatchString(req.Node) {
			path = "/providers/proxies/HomeServers/" + url.PathEscape(req.Node) + "/healthcheck"
		}
		b, ok := request("GET", path+"?timeout=4700&url=https%3A%2F%2Fwww.gstatic.com%2Fgenerate_204", nil)
		must(ok && json.Unmarshal(b, &t) == nil && t.Delay > 0, "probe")
		return M{"Delay": t.Delay}
	}
	lock, e := os.OpenFile("/var/lock/travel-feed", os.O_CREATE|os.O_RDWR, 0600)
	must(e == nil, "lock")
	defer lock.Close()
	mode := syscall.LOCK_SH
	if req.Action != "list" {
		mode = syscall.LOCK_EX
	}
	must(syscall.Flock(int(lock.Fd()), mode|syscall.LOCK_NB) == nil, "lock")
	p := stateData()
	var base M
	decode(read(root+"base.json"), &base)
	s := snapshot(p, base)
	if req.Action == "list" {
		return s
	}
	if req.Action == "rename" {
		must(s.Version == req.Version, "stale")
		renameDevice(p, s, req.Device)
		return M{"Version": snapshot(stateData(), base).Version}
	}
	switch req.Action {
	case "preview", "remember", "activate", "forget", "discard":
		must(s.Version == req.Version, "stale")
		must(!s.Busy || req.Action == "discard", "conflict")
		return manageProfiles(req, s, p, base)
	}
	must(req.Action != "save", "stale")
	must(req.Action == "apply" && !s.Busy, "conflict")
	must(s.Version == req.Version, "stale")
	normal(&req.Device)
	if d, ok := p.Devices[req.Device.Mac]; ok {
		req.Device.Name = d.Name
	} else if a, ok := s.Names[req.Device.Mac]; ok {
		req.Device.Name = a.Name
	}
	validate(req.Device, req.Shared, s)
	// Complete the bounded transaction even if the browser leaves during a reload.
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE, syscall.SIGTERM)
	save(p, base, s, req)
	return snapshot(stateData(), base)
}
func main() {
	syscall.Umask(0077)
	if os.Getenv("REQUEST_METHOD") == "" && len(os.Args) == 2 && os.Args[1] == "--refresh-provider" {
		refreshProvider()
		return
	}
	if os.Getenv("REQUEST_METHOD") == "" && os.Geteuid() == 0 && len(os.Args) == 2 && os.Args[1] == "--quality" {
		runQuality()
		return
	}
	fmt.Print("Content-Type: application/json; charset=UTF-8\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\n\r\n")
	defer func() {
		if v := recover(); v != nil {
			err, ok := v.(string)
			if !ok || !regexp.MustCompile("^[a-z]{2,20}$").MatchString(err) {
				err = "internal"
			}
			fmt.Print(string(encode(M{"Error": err})))
		}
	}()
	fmt.Print(string(encode(handle())))
}

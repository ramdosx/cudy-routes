package main

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"
)

func dhcp() map[string]string {
	v := map[string]string{}
	b, e := os.ReadFile("/tmp/dhcp.leases")
	if e != nil {
		return v
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) >= 4 {
			v[strings.ToLower(f[1])] = f[2]
		}
	}
	return v
}
func reservations() map[string]string {
	var lan struct {
		Reservations []Address
		IPAddr       string
	}
	ubus("lan_get", M{}, &lan)
	must(lan.IPAddr == host, "network")
	out := map[string]string{}
	for _, r := range lan.Reservations {
		out[strings.ToLower(r.Mac)] = r.IP
	}
	return out
}
func write(path string, b []byte) bool {
	tmp := path + ".routes-tmp"
	f, e := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return false
	}
	defer os.Remove(tmp)
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	e2 := f.Close()
	return e == nil && e2 == nil && os.Rename(tmp, path) == nil
}
func refreshEngine() bool { _, ok := request("PUT", "/configs", M{"path": runtimeFile}); return ok }
func set(key, value string) bool {
	if _, ok := request("PUT", "/proxies/"+key, M{"name": value}); !ok {
		return false
	}
	var v Proxy
	b, ok := request("GET", "/proxies/"+key, nil)
	return ok && json.Unmarshal(b, &v) == nil && v.Now == value
}
func refreshFW() bool {
	_, ok := cmd(5, "/sbin/fw4", "check")
	if !ok {
		return false
	}
	_, ok = cmd(8, "/etc/init.d/firewall", "reload")
	return ok
}
func guard(p Prefs) []byte {
	a := []string{"chain route_clients {", " type filter hook prerouting priority -153; policy accept;"}
	var keys []string
	for key := range p.Devices {
		if key != p.Primary {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		d := p.Devices[k]
		must(macRE.MatchString(k) && localIP(d.IP), "device")
		a = append(a, " iifname \"br-lan\" ip saddr "+d.IP+" ether saddr != "+k+" counter drop")
	}
	return []byte(strings.Join(a, "\n") + "\n}\n")
}
func verifyProfiles(doc M) {
	b, ok := request("GET", "/rules", nil)
	var rr struct{ Rules []struct{ Proxy string } }
	must(ok && json.Unmarshal(b, &rr) == nil && len(rr.Rules) == len(doc["rules"].([]any)), "verify")
	for i, r := range rr.Rules {
		must(r.Proxy == action(doc["rules"].([]any)[i].(string)), "verify")
	}
	_, ok = cmd(2, "/usr/sbin/nft", "list", "chain", "inet", "fw4", "travel_forward")
	must(ok, "guard")
	_, ok = cmd(2, "/usr/sbin/nft", "list", "chain", "inet", "nikki", "lan_redirect")
	must(ok, "guard")
}
func validateProfile(doc M) {
	f, e := os.CreateTemp("/tmp", "routes-check-*.yaml")
	must(e == nil, "storage")
	defer os.Remove(f.Name())
	_, e = f.Write(encode(doc))
	err := f.Close()
	must(e == nil && err == nil, "storage")
	_, ok := cmd(10, "/usr/bin/mihomo", "-d", "/etc/nikki/run", "-f", f.Name(), "-t")
	must(ok, "profile")
}
func save(p Prefs, base M, s Snapshot, req Request) {
	n := req.Device
	sharedChanged := req.Shared != nil && !reflect.DeepEqual(*req.Shared, p.Shared)
	if sharedChanged {
		must(req.Confirm, "confirm")
		p.Shared = *req.Shared
	}
	// A shared-only edit must not reserve an address for the selected visitor.
	if n.Mac == "" {
		must(req.Shared != nil || req.refresh, "invalid")
		n = s.Devices[p.Primary]
		must(n.Mac == p.Primary, "config")
	}
	m := n.Mac
	old, known := s.Devices[m]
	if !known {
		old.Categories = p.DefaultRules
		old.Personal = RuleSet{Overrides: map[string]string{}, Sites: []Rule{}}
	}
	must(known || len(p.Devices) < 32, "capacity")
	leases := dhcp()
	res := reservations()
	for mac, ip := range res {
		must(mac == m || ip != n.IP, "address")
	}
	for mac, ip := range leases {
		must(mac == m || ip != n.IP, "address")
	}
	for k, v := range p.Devices {
		must(v.Mac == k && res[k] == v.IP && (m == k || n.IP != v.IP), "reservation")
	}
	if known {
		must(old.IP == n.IP, "address")
	} else {
		ok := false
		for _, c := range s.Clients {
			if c.Mac == m && c.IP == n.IP && c.Online && !c.Blocked {
				ok = true
			}
		}
		must(ok && (leases[m] == n.IP || res[m] == n.IP) && (res[m] == "" || res[m] == n.IP), "offline")
	}
	must(!changeNeedsConfirm(old, n) || req.Confirm, "confirm")
	if !req.refresh && !sharedChanged && known && reflect.DeepEqual(old, n) {
		return
	}
	oldSettings := read(config)
	prev := read(profile)
	must(sum(prev) == p.Hash, "conflict")
	var existing M
	decode(prev, &existing)
	verifyProfiles(existing)
	full := req.refresh || (sharedChanged && p.DefaultRules) || !known || !samePlan(old, n)
	if req.Device.Mac != "" {
		p.Devices[m] = n
	}
	if sharedChanged {
		for _, d := range p.Devices {
			if usesRules(d) {
				full = true
				break
			}
		}
	}
	var next, rt M
	var curRuntime []byte
	if full {
		next = compile(base, p)
		curRuntime = read(runtimeFile)
		decode(get("/usr/bin/yq", "-o=json", ".", runtimeFile), &rt)
		for _, k := range []string{"rules", "proxy-groups", "rule-providers"} {
			must(reflect.DeepEqual(existing[k], rt[k]), "conflict")
			rt[k] = next[k]
		}
		validateProfile(rt)
	}
	oldGuard, err := os.ReadFile(firewall)
	must(err == nil || os.IsNotExist(err), "guard")
	if !known && err == nil {
		var prior Prefs
		decode(oldSettings, &prior)
		must(string(guard(prior)) == string(oldGuard), "guard")
	}
	var restoreDirect func() bool
	created, guardTouched, files, changed, done := false, false, false, false, false
	defer func() {
		if done {
			return
		}
		good := true
		if restoreDirect != nil && !restoreDirect() {
			good = false
		}
		if files {
			if !write(profile, prev) || !write(runtimeFile, curRuntime) || !refreshEngine() {
				good = false
			}
		}
		if changed && known {
			for _, key := range choices(old, p.Primary) {
				if !set(key, old.Choice) {
					good = false
				}
			}
		}
		if good && guardTouched {
			if oldGuard == nil {
				if os.Remove(firewall) != nil {
					good = false
				}
			} else if !write(firewall, oldGuard) {
				good = false
			}
			if !refreshFW() {
				good = false
			}
		}
		if good && created {
			_, ok := cmd(4, "/bin/ubus", "call", "supacudy", "reservation_delete", string(encode(M{"mac": m})))
			if !ok {
				good = false
			}
		}
		if !good {
			panic("rollback")
		}
	}()
	if !known {
		if res[m] == "" {
			var a Address
			ubus("reservation_set", M{"mac": m, "ip": n.IP}, &a)
			must(a.IP == n.IP && strings.EqualFold(a.Mac, m), "reservation")
			created = true
			must(reservations()[m] == n.IP, "reservation")
		}
		must(write(firewall, guard(p)), "storage")
		guardTouched = true
		must(refreshFW(), "guard")
		_, ok := cmd(3, "/usr/sbin/nft", "list", "chain", "inet", "fw4", "route_clients")
		must(ok, "guard")
	}
	if full {
		must(sum(read(profile)) == p.Hash && sum(read(runtimeFile)) == sum(curRuntime), "conflict")
		files = true
		must(write(profile, encode(next)) && write(runtimeFile, encode(rt)), "storage")
		p.Hash = sum(encode(next))
		must(refreshEngine(), "reload")
		time.Sleep(180 * time.Millisecond)
		verifyProfiles(next)

	}
	if full || old.Choice != n.Choice {
		changed = true
		for _, key := range choices(n, p.Primary) {
			must(set(key, n.Choice), "switch")
		}
		live := proxyList()
		for k, v := range s.Devices {
			if k == m {
				continue
			}
			for _, sel := range choices(v, p.Primary) {
				if live[sel].Now != v.Choice {
					must(set(sel, v.Choice), "switch")
				}
			}
		}
		if full && s.Active["Travel"] != "" && live["Travel"].Now != s.Active["Travel"] {
			must(set("Travel", s.Active["Travel"]), "switch")
		}
	}
	if n.Direct != old.Direct {
		restoreDirect = toggleDirect(p, n.Direct)
	}
	must(write(config, encode(p)), "storage")
	done = true
}

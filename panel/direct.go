package main

import (
	"bytes"
	"os"
	"regexp"
	"sort"
	"strings"
)

const tripGuard = "/etc/nftables.d/85-travel.nft"

var accessBlock = regexp.MustCompile("(?m)^config[ \\t]+lan_access_control[ \\t]+'?routes_direct'?[ \\t]*\\n(?:[ \\t]+[^\\n]*\\n|\\n)*")
var accessFirst = regexp.MustCompile("(?m)^config[ \\t]+lan_access_control([ \\t]+[^\\n]+)?$")
var marked = regexp.MustCompile("(?m)^ [^\\n]* comment \"routes-direct\"\\n")

// Preserve the independent forwarding guard for every device except explicitly
// selected IP/MAC pairs. Never forward stale fake DNS addresses to the WAN.
func directFiles(p Prefs, conf, fw []byte) ([]byte, []byte) {
	var keys []string
	for k, v := range p.Devices {
		if v.Direct {
			must(localIP(v.IP) && macRE.MatchString(k) && v.Mac == k, "device")
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	c := accessBlock.ReplaceAll(conf, nil)
	g := marked.ReplaceAll(fw, nil)
	must(!bytes.Contains(c, []byte("routes_direct")), "conflict")
	at := accessFirst.FindIndex(c)
	must(at != nil, "conflict")
	if len(keys) == 0 {
		return c, g
	}
	block := "config lan_access_control 'routes_direct'\n\toption enabled '1'\n\toption dns '0'\n\toption proxy '0'\n"
	var pass, dns string
	for _, m := range keys {
		addr := p.Devices[m].IP
		block += "\tlist mac '" + m + "'\n"
		pair := " iifname \"br-lan\" ether saddr " + m + " ip saddr " + addr
		pass += pair + " ip daddr != 198.18.0.0/16 counter return comment \"routes-direct\"\n"
		dns += pair + " meta l4proto { tcp, udp } th dport 53 counter return comment \"routes-direct\"\n"
		dns += " iifname \"br-lan\" ether saddr " + m + " meta nfproto ipv6 meta l4proto { tcp, udp } th dport 53 counter return comment \"routes-direct\"\n"
	}
	a := " iifname \"br-lan\" oifname != \"br-lan\" counter drop"
	b := " iifname \"br-lan\" meta l4proto { tcp, udp } th dport { 53, 5353 } fib daddr type local counter drop"
	text := string(g)
	must(strings.Count(text, a) == 1 && strings.Count(text, b) == 1, "guard")
	text = strings.Replace(text, a, pass+a, 1)
	text = strings.Replace(text, b, dns+b, 1)
	return []byte(string(c[:at[0]]) + block + "\n" + string(c[at[0]:])), []byte(text)
}
func installTable() bool {
	raw, ok := cmd(5, "/usr/bin/utpl", "-S", "/etc/nikki/ucode/hijack.ut")
	if !ok || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("table inet nikki {")) || !bytes.Contains(raw, []byte("chain lan_redirect")) || !bytes.Contains(raw, []byte("chain lan_dns_hijack")) || !bytes.Contains(raw, []byte("chain lan_tproxy")) {
		return false
	}
	f, e := os.CreateTemp("/tmp", "routes-table-*")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, e = f.Write(append([]byte("delete table inet nikki\n"), raw...))
	if f.Close() != nil || e != nil {
		return false
	}
	if _, ok = cmd(4, "/usr/sbin/nft", "-c", "-f", f.Name()); !ok {
		return false
	}
	_, ok = cmd(4, "/usr/sbin/nft", "-f", f.Name())
	return ok
}
func applied(p Prefs) bool {
	for _, pair := range [][2]string{{"nikki", "lan_redirect"}, {"nikki", "lan_tproxy"}, {"nikki", "lan_dns_hijack"}, {"fw4", "travel_forward"}, {"fw4", "travel_input"}} {
		out, ok := cmd(2, "/usr/sbin/nft", "list", "chain", "inet", pair[0], pair[1])
		if !ok {
			return false
		}
		for m, d := range p.Devices {
			if bytes.Contains(out, []byte(m)) != d.Direct {
				return false
			}
		}
	}
	return true
}
func toggleDirect(p Prefs, on bool) func() bool {
	must(len(bytes.TrimSpace(get("/sbin/uci", "changes", "nikki"))) == 0, "conflict")
	c, g := read(secretPath), read(tripGuard)
	next, guard := directFiles(p, c, g)
	restore := func() bool {
		if !write(tripGuard, g) || !refreshFW() {
			return false
		}
		return write(secretPath, c) && installTable()
	}
	done := false
	defer func() {
		if !done && !restore() {
			panic("rollback")
		}
	}()
	if !on {
		must(write(tripGuard, guard) && refreshFW(), "guard")
	}
	must(write(secretPath, next) && installTable(), "guard")
	if on {
		must(write(tripGuard, guard) && refreshFW(), "guard")
	}
	must(applied(p), "guard")
	done = true
	return restore
}

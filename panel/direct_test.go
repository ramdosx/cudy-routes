package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDirect(t *testing.T) {
	_, p := fixture()
	m := p.Primary
	d := p.Devices[m]
	before := d
	d.Direct = true
	p.Devices[m] = d
	if !changeNeedsConfirm(before, d) || samePlan(before, d) || d.Choice != before.Choice {
		t.Fatal("direct confirmation or VPN route changed")
	}
	c := []byte("config proxy\n\toption enabled '1'\n\nconfig lan_access_control\n\toption proxy '1'\n\nconfig routing\n")
	g := []byte("chain travel_forward {\n iifname \"br-lan\" oifname != \"br-lan\" counter drop\n}\nchain travel_input {\n iifname \"br-lan\" meta l4proto { tcp, udp } th dport { 53, 5353 } fib daddr type local counter drop\n}\n")
	n, b := directFiles(p, c, g)
	if !strings.Contains(string(b), m+" ip saddr "+d.IP) || strings.Count(string(n), m) != 1 || bytes.Count(b, []byte("counter drop")) != 2 {
		t.Fatal("active")
	}
	p.Devices["02:00:00:00:00:02"] = Device{Mac: "02:00:00:00:00:02", IP: "192.168.200.25", Direct: true}
	x, y := directFiles(p, n, b)
	if !bytes.Contains(x, []byte(m)) || !bytes.Contains(y, []byte("02:00:00:00:00:02")) {
		t.Fatal("multi")
	}
	delete(p.Devices, "02:00:00:00:00:02")
	u, v := directFiles(p, x, y)
	if !bytes.Equal(n, u) || !bytes.Equal(b, v) {
		t.Fatal("idempotent")
	}
	p.Devices[m] = before
	u, v = directFiles(p, n, b)
	if !bytes.Equal(c, u) || !bytes.Equal(g, v) {
		t.Fatal("did not return exactly to original configuration")
	}
}

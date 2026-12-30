package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSwitch(t *testing.T) {
	a := parse("1.1.1.1 via 192.0.2.1 dev eth0 src 192.0.2.2 uid 0\n    cache")
	b := parse("1.1.1.1 via 192.0.2.1 dev phy0-sta0 src 198.51.100.23 uid 0")
	c := parse("1.1.1.1 via 203.0.113.1 dev phy0-sta0 src 203.0.113.3 uid 0")
	d := parse("1.1.1.1 via 203.0.113.1 dev phy0-sta0 src 203.0.113.4 uid 0")
	e := parse("1.1.1.1 via 203.0.113.2 dev phy0-sta0 src 203.0.113.4 uid 0")
	z := route{}
	var m monitor
	// startup, transient flap, Wi-Fi, unchanged, reverse, single lost packet,
	// significant outage, network change, DHCP address and gateway changes
	for i, r := range []route{a, a, b, a, b, b, b, b, a, a, z, a, z, z, z, a, a, c, c, d, d, e, e, e} {
		got := m.changed(r)
		want := i == 5 || i == 9 || i == 16 || i == 18 || i == 20 || i == 22
		if got != want {
			t.Fatalf("index %d got %t", i, got)
		}
		if got {
			m.done(r)
		}
	}
	if parse("unreachable 1.1.1.1") != z || parse("1.1.1.1 via 1.2.3.4 dev br-lan src 1.2.3.1") != z {
		t.Fatal("unexpected route")
	}
}
func TestBusy(t *testing.T) {
	a, b := route{dev: "eth0"}, route{dev: "wlan0"}
	m := monitor{last: a}
	if m.changed(b) || !m.changed(b) || !m.changed(b) || m.changed(a) || m.changed(b) || !m.changed(b) {
		t.Fatal("debounce or retry")
	}
}
func TestController(t *testing.T) {
	now := "chosen"
	changes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer localtest" {
			http.Error(w, "auth", 401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /proxies":
			json.NewEncoder(w).Encode(map[string]any{"proxies": choices{"Travel": {"Selector", now, []string{"chosen", "default"}}, "Client_42": {"Selector", "DIRECT", []string{"DIRECT"}}, "GLOBAL": {"Selector", "other", nil}}})
		case "GET /rules":
			w.Write([]byte(`{"rules":[{},{}]}`))
		case "POST /restart":
			now = "default"
			w.WriteHeader(204)
		case "PUT /proxies/Travel":
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			now = req["name"]
			changes++
		default:
			http.Error(w, "endpoint", 404)
		}
	}))
	defer srv.Close()
	c := controller{srv.URL, "localtest"}
	before, n := c.snapshot()
	if len(before) != 2 || n != 2 || !c.confirmed(before, n) || changes != 0 {
		t.Fatal("snapshot")
	}
	if !c.call("POST", "/restart", struct{}{}, nil) || c.confirmed(before, n) || !c.confirmed(before, n) || changes != 1 || now != "chosen" {
		t.Fatal("restore")
	}
	before["Travel"] = group{Now: "removed"}
	if c.confirmed(before, n) || changes != 1 {
		t.Fatal("removed node")
	}
}

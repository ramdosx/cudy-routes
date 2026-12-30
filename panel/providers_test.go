package main

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func raised(f func()) (v any) { defer func() { v = recover() }(); f(); return }
func TestSubscription(t *testing.T) {
	for _, u := range []string{"http://example.org", "https://192.168.200.1/", "https://u:p@vpn.org/", "https://[::1]/", "file:///etc/config", "https://localhost", "https://169.254.169.254", "https://10.0.0.1", "https://node.lan/", "https://198.18.0.1", "https://127.1"} {
		if subscriptionURL(u) {
			t.Error(u)
		}
	}
	v := "vless://12345678-1234-5678-1234-123456789abc@edge.example.org:443?security=reality&type=grpc&pbk=" + strings.Repeat("a", 43) + "&sid=1122&sni=server.example.org&serviceName=test#US%2001"
	line := v + "\ntrojan://abc123@edge.example.org:443?type=ws&path=%2Ft#Germany\nss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:secret")) + "@ss.example.org:443#NL1\nunsupported://bad"
	a := parseSubscription([]byte(line))
	b := parseSubscription([]byte(base64.StdEncoding.EncodeToString([]byte(line))))
	if !reflect.DeepEqual(a.Data, b.Data) || a.Skipped != 1 || len(a.Labels) != 3 {
		t.Fatal("URI parsing")
	}
	for i, cc := range []string{"US", "DE", "NL"} {
		if !strings.HasPrefix(strField(a.Data.Proxies[i], "name"), cc+"_N_") {
			t.Fatal("region", i)
		}
	}
	yaml := "proxies:\n  - {type: trojan, name: DE, server: edge.example.org, port: 443, password: 'pwd'}\n  - {type: direct, name: ignored}\nrules: ['MATCH,DIRECT']\ndns: {enable: true}"
	d := parseSubscription([]byte(yaml))
	if len(d.Data.Proxies) != 1 || d.Skipped != 1 || strings.Contains(string(encode(d.Data)), "DIRECT") {
		t.Error("YAML whitelist")
	}
	for _, bad := range []string{"<html>bad</html>", strings.Replace(v, "edge.example.org", "192.168.200.1", 1), strings.Replace(yaml, "password:", "skip-cert-verify: true, password:", 1), strings.Replace(yaml, "password:", "dialer-proxy: DIRECT, password:", 1)} {
		if raised(func() { parseSubscription([]byte(bad)) }) == nil {
			t.Fatal("unsafe feed accepted")
		}
	}
}
func TestProfileIsolation(t *testing.T) {
	b, p := fixture()
	d := p.Devices[p.Primary]
	d.Choice = "US_N_1111111111111111"
	d.Auto = &AutoPlan{Mode: "smart", Countries: []string{"US"}}
	d.Personal.Sites = []Rule{{"example.com", "LOC_US"}}
	p.Devices[p.Primary] = d
	p.Shared.Overrides["K14"] = "DIRECT"
	v := providerState{Base: b, Plan: p, Travel: "SelectedVPN", Link: "https://vpn.example.org/private-token", Content: parseSubscription([]byte("trojan://secret@edge.example.org:443#DE"))}
	old := sum(encode(v))
	clean, pr := remapProvider(v, "clean", "", nil, false)
	if len(pr.Missing) > 0 || pr.Auto != 0 || len(clean.Plan.Shared.Overrides) > 0 || len(clean.Plan.Devices[p.Primary].Personal.Sites) != 0 {
		t.Fatal("clean settings")
	}
	if strings.Contains(string(encode(pr)), "secret") || strings.Contains(string(encode(pr)), "private-token") {
		t.Fatal("credentials in preview")
	}
	target := pr.Main
	cp, summary := remapProvider(v, "copy", "", map[string]string{"US": target}, false)
	if len(summary.Missing["US"]) == 0 || cp.Plan.Shared.Overrides["K14"] != "DIRECT" || cp.Plan.Devices[p.Primary].Personal.Sites[0].Via != "LOC_DE" || cp.Plan.Devices[p.Primary].Choice != target {
		t.Fatal("replacement")
	}
	if !validAuto(cp.Plan.Devices[p.Primary], map[string]bool{target: true}) {
		t.Fatal("automation")
	}
	if sum(encode(v)) != old {
		t.Fatal("overwrote original profile")
	}
	if raised(func() { remapProvider(v, "update", target, nil, true) }) != "missingnode" {
		t.Fatal("missing target")
	}
	back, _ := remapProvider(cp, "restore", "", nil, true)
	if !reflect.DeepEqual(back.Plan, cp.Plan) || sum(encode(back.Base)) != sum(encode(cp.Base)) {
		t.Fatal("roundtrip")
	}
	current := d
	current.Name = "TV 2"
	current.Direct = true
	back.mergeClients(Snapshot{Primary: p.Primary, Devices: map[string]Device{p.Primary: current}})
	after := back.Plan.Devices[p.Primary]
	if after.Name != "TV 2" || after.Direct || after.Auto == nil {
		t.Fatal("device merge")
	}
}

func fixture() (M, Prefs) { return template("02:00:00:00:00:01", "192.168.200.24") }

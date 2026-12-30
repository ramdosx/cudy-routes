package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFirstProfile(t *testing.T) {
	b, p := fixture()
	in := ProviderInput{Mode: "clean"}
	pf := parseSubscription([]byte("proxies:\n - {name: DE, type: trojan, server: first.example.org, port: 443, password: dummy}\n - {name: FR, type: trojan, server: second.example.org, port: 443, password: dummy}"))
	tmp := pendingProvider{Candidate: providerState{Entry: ProviderEntry{nonce(), "Example"}, Content: pf, Base: b, Plan: p, Travel: "SelectedVPN"}}
	v, summary := previewPlan(in, Catalog{}, tmp)
	if len(summary.Missing) != 0 || summary.Main != v.mainNode() || len(categories(v.Base)) != 20 {
		t.Fatal("unexpected first profile")
	}
	doc := compile(v.Base, v.Plan)
	for _, g := range categories(doc) {
		if g.Via != "DEVICE" || g.Count < 1 {
			t.Fatal("unsafe default", g.ID)
		}
	}
	if len(doc["rules"].([]any)) < 2*len(services)+2 {
		t.Fatal("missing default rules")
	}
	bin := os.Getenv("MIHOMO_BIN")
	if bin == "" {
		t.Log("Set MIHOMO_BIN to run core validation")
		return
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "providers", "proxy")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if !write(filepath.Join(folder, "nodes.yaml"), encode(pf.Data)) || !write(filepath.Join(dir, "config.yaml"), encode(doc)) {
		t.Fatal("write")
	}
	if raw, err := exec.Command(bin, "-t", "-d", dir).CombinedOutput(); err != nil {
		t.Fatalf("validation failed %v %s", err, raw)
	}
}

package main

import (
	"strings"
	"testing"
)

func init() { useLAN("192.168.200.1", 24) }
func TestCustomLAN(t *testing.T) {
	defer useLAN("192.168.200.1", 24)
	useLAN("10.42.9.254", 23)
	for _, s := range []string{"10.42.8.1", "10.42.8.255", "10.42.9.0", "10.42.9.1"} {
		if !localIP(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"10.42.8.0", "10.42.9.254", "10.42.9.255", "10.42.10.2", "192.168.200.4", "::1", "bad"} {
		if localIP(s) {
			t.Fatal(s)
		}
	}
	if !validOrigin("10.42.9.254:443", "https://10.42.9.254") || validOrigin("10.42.9.254", "https://10.42.8.1") || validOrigin("evil.example.org", "https://evil.example.org") {
		t.Fatal("origin")
	}
	b, p := template("02:00:00:00:00:01", "10.42.8.1")
	doc := string(encode(compile(b, p)))
	if !strings.Contains(doc, "10.42.8.0/23") || !strings.Contains(doc, "10.42.9.254/32") || strings.Contains(doc, "192.168.200.") {
		t.Fatal("rules on wrong subnet")
	}
	for _, s := range []string{"192.168.1.0", "192.168.1.255", "8.8.8.8", "127.0.0.1", "169.254.1.1"} {
		if raised(func() { useLAN(s, 24) }) != "lan" {
			t.Fatal("bad LAN", s)
		}
	}
}

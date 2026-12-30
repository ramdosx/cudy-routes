package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testWatcher() *watcher {
	w := &watcher{allowed: map[string]bool{germany: true, german2: true}}
	w.resetSamples()
	return w
}
func tcp(id string, up, down int64) traffic {
	c := traffic{ID: id, Upload: up, Download: down, Chains: []string{"Route", germany}}
	c.Metadata.SourceIP = "192.168.200.24"
	c.Metadata.Network = "tcp"
	return c
}
func (w *watcher) record(at int64, rate int) {
	w.hist.put(germany, Reading{At: at, Rate: rate, TLS: 110, First: 240, OK: rate > 0})
	w.seen[germany] = at
}
func TestHealthyIdleAndActive(t *testing.T) {
	const t0 = 12000
	for _, mobile := range []bool{false, true} {
		w := testWatcher()
		w.view.Metered = mobile
		batch := []traffic{tcp("111", 200, 300), tcp("112", 10, 400)}
		w.observe(t0, batch)
		for i := int64(15); i < 900; i += 15 {
			w.observe(t0+i, batch)
			if _, ok := w.nextJob(t0 + i); ok {
				t.Fatal("idle socket")
			}
		}
		checks := 0
		for i := int64(900); i < 4500; i += 15 {
			batch[0].Download += 50000
			w.observe(t0+i, batch)
			if j, ok := w.nextJob(t0 + i); ok {
				if j.deep || j.node != germany {
					t.Fatal("unexpected probe", j)
				}
				w.record(t0+i, 3200)
				checks++
			}
		}
		if (!mobile && checks != 6) || (mobile && checks != 5) {
			t.Fatal("per hour", checks, mobile)
		}
		if _, ok := w.nextJob(t0 + 5500); ok {
			t.Fatal("idle node")
		}
	}
}
func TestOnlySuspiciousTrafficTriggersDeep(t *testing.T) {
	const t0 = 12000
	w := testWatcher()
	w.active[germany] = t0
	w.record(t0, 280)
	if j, ok := w.nextJob(t0 + 46); !ok || j.deep || j.node != germany {
		t.Fatal("single bad measurement should retry short")
	}
	w.record(t0+46, 3000)
	if _, ok := w.nextJob(t0 + 95); ok {
		t.Fatal("transient")
	}
	w.record(t0+100, 320)
	w.record(t0+150, 270)
	w.active[germany] = t0 + 151
	if j, ok := w.nextJob(t0 + 194); !ok || j.node != "" || j.deep {
		t.Fatal("missing direct check")
	}
	w.direct = Reading{At: t0 + 194, OK: true, Rate: 120, First: 300}
	if j, ok := w.nextJob(t0 + 198); ok && j.deep {
		t.Fatal("slow uplink")
	}
	w.direct.Rate = 3500
	if j, ok := w.nextJob(t0 + 198); !ok || !j.deep || j.node != germany {
		t.Fatal("expected deep probe")
	}
	w.usage.reserve(t0+198, false, germany, true)
	w.hist.put(germany, Reading{At: t0 + 199, Deep: true, Rate: 14200, OK: true, First: 200, TLS: 150})
	g := w.hist.grade(germany, t0+201)
	if g.Deep == nil || g.Deep.Rate != 14200 || g.Rate != 300 {
		t.Fatal("deep and quick metrics mixed", g)
	}
	if w.hist.needsChange(germany, t0+201) {
		t.Fatal("recovery should cancel server change")
	}
	w.resetSamples()
	if _, ok := w.nextJob(t0 + 202); ok {
		t.Fatal("stale trigger after network change")
	}
}
func TestPassiveStallsAndDecline(t *testing.T) {
	const t0 = 12000
	w := testWatcher()
	w.observe(t0-15, nil)
	a := []traffic{tcp("a", 600, 0), tcp("b", 700, 0), tcp("c", 90, 0)}
	w.observe(t0, a)
	w.observe(t0+15, a)
	if !w.stalled(germany, t0+15) {
		t.Fatal("unanswered")
	}
	w.record(t0+16, 3600)
	w.observe(t0+45, a)
	if _, ok := w.nextJob(t0 + 57); ok {
		t.Fatal("healthy validation should stop")
	}
	w.record(t0+61, 280)
	w.direct = Reading{At: t0 + 97, OK: true, Rate: 2800}
	if j, ok := w.nextJob(t0 + 104); !ok || !j.deep {
		t.Fatal("stalls and a failed short confirmation", j)
	}
	w.resetSamples()
	for i := 0; i < 3; i++ {
		speed := []int64{10, 512 << 10, (512 << 10) + 2500}[i]
		w.observe(t0+int64(15*i), []traffic{tcp("x", int64(i+2), speed), tcp("y", int64(i+3), speed)})
	}
	if !w.stalled(germany, t0+31) {
		t.Fatal("parallel transfer slowdown")
	}
	w.resetSamples()
	w.active[germany] = t0
	w.record(t0-600, 4500)
	w.record(t0, 1100)
	w.record(t0+50, 1200)
	if !w.needsDeep(germany, t0+93) {
		t.Fatal("relative degradation")
	}
	w.record(t0+105, 0)
	if w.needsDeep(germany, t0+151) {
		t.Fatal("unreachable node")
	}
}
func TestQuotaAndCooldown(t *testing.T) {
	var u usage
	start := int64(12340)
	for i := 0; i < 4; i++ {
		t0 := start + int64(i*1800)
		if u.reserve(t0, true, germany, true) != deepSize {
			t.Fatal("allowance")
		}
		if u.allowance(t0+899, true, german2, true) != 0 || u.allowance(t0+1799, true, germany, true) != 0 {
			t.Fatal("too early")
		}
	}
	var saved usage
	if json.Unmarshal(encode(u), &saved) != nil || saved.allowance(start+8000, true, germany, true) != 0 {
		t.Fatal("restart/cap")
	}
	if saved.Bytes != mobileDeepLimit {
		t.Fatal("accounting")
	}
	for saved.reserve(start+8000, true, "", false) != 0 {
	}
	if saved.Bytes > mobileLimit || saved.Bytes+mobileSize <= mobileLimit {
		t.Fatal("limit")
	}
	if saved.allowance(86401, true, german2, true) != deepSize || saved.Bytes != 0 {
		t.Fatal("new day")
	}
	var wired usage
	wired.reserve(start, false, germany, true)
	if wired.allowance(start+299, false, german2, true) != 0 || wired.allowance(start+899, false, germany, true) != 0 || wired.allowance(start+300, false, german2, true) != deepSize {
		t.Fatal("wired cooldown")
	}
}
func TestBoundedDownload(t *testing.T) {
	var size int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != fmt.Sprintf("bytes=0-%d", size-1) {
			t.Error("range")
		}
		w.Header().Set("Content-Type", "image/png")
		if size == 1 {
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(size))
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/1802689", size-1))
		w.WriteHeader(206)
		w.Write(bytes.Repeat([]byte("x"), int(size)))
	}))
	defer server.Close()
	server.Client().Transport.(*http.Transport).DisableKeepAlives = true
	for _, n := range []int64{normalSize, mobileSize, deepSize} {
		size = n
		r := fetchSample(server.Client().Transport, server.URL, n)
		if !r.OK || r.Deep != (n == deepSize) || r.Rate <= 0 {
			t.Fatal(r)
		}
	}
	if fetchSample(server.Client().Transport, server.URL, deepSize+1).OK {
		t.Fatal("over budget")
	}
}

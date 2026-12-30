package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const testGroup = "RouteQualityProbe"
const metricsFile = "/tmp/routes-quality.json"
const orders = "/tmp/routes-quality.request"
const qualityPort = "http://127.0.0.1:17891"

func now() int64 { return time.Now().Unix() }
func qualityView() (v QualityView) {
	b, err := os.ReadFile(metricsFile)
	if err != nil || json.Unmarshal(b, &v) != nil || now()-v.Updated > 80 || v.Updated > now()+5 {
		return QualityView{State: "offline"}
	}
	return
}
func queueQuality(batch []string) any {
	must(len(batch) > 0 && len(batch) <= 128, "choice")
	v := qualityView()
	must(v.State == "ready" && !v.Limited, "qualitybusy")
	ps := proxyList()[testGroup]
	for _, n := range batch {
		must(nodeRE.MatchString(n) && slices.Contains(ps.All, n), "choice")
	}
	must(len(v.Pending) == 0, "qualitybusy")
	tmp, e := os.CreateTemp("/tmp", "quality-req-")
	must(e == nil, "storage")
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(encode(batch))
	tmp.Close()
	must(e == nil && os.Link(tmp.Name(), orders) == nil, "qualitybusy")
	return M{"OK": true}
}
func sample(proxy bool, size int64) (r Reading) {
	defer func() { r.At = now() }()
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: 5 * time.Second}
	if proxy {
		u, _ := url.Parse(qualityPort)
		tr.Proxy = http.ProxyURL(u)
	}
	defer tr.CloseIdleConnections()
	return fetchSample(tr, "https://www.gstatic.com", size)
}
func fetchSample(tr http.RoundTripper, base string, size int64) (r Reading) {
	if size != deepSize && size != mobileSize && size != normalSize {
		return
	}
	r.Deep = size == deepSize
	h := &http.Client{Timeout: 8 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", base+"/webp/gallery/4.png", nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", size-1))
	started := time.Now()
	var tlsms, first atomic.Int64
	trace := &httptrace.ClientTrace{
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				tlsms.Store(max(1, time.Since(started).Milliseconds()))
			}
		},
		GotFirstResponseByte: func() { first.Store(max(1, time.Since(started).Milliseconds())) },
	}
	resp, err := h.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 || resp.ContentLength != size || !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes 0-%d/", size-1)) || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") {
		return
	}
	n, err := io.CopyN(io.Discard, resp.Body, size)
	r.First = int(first.Load())
	r.TLS = int(tlsms.Load())
	if err != nil || n != size || r.First <= 0 || r.TLS <= 0 {
		return
	}
	// Includes startup costs. This is not a peak bandwidth estimate.
	r.Rate = int(n * 8 / max(1, time.Since(started).Milliseconds()))
	r.OK = true
	return
}
func tryLock(how int) *os.File {
	f, e := os.OpenFile("/var/lock/travel-feed", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	return f
}

// Keep the lock only around the selection. Discard results on a feed,
// profile or uplink change. A probe never selects a client's proxy.
func selectProbe(n string) bool {
	f := tryLock(syscall.LOCK_SH)
	if f == nil {
		return false
	}
	defer f.Close()
	if !nodeRE.MatchString(n) {
		return false
	}
	var p Proxy
	api("/proxies/"+testGroup, &p)
	return p.Type == "Selector" && slices.Contains(p.All, n) && (p.Now == n || set(testGroup, n))
}
func profileOK(p Prefs) bool {
	return sum(read(profile)) == p.Hash && uci("nikki.config.enabled") == "1" && uci("nikki.config.profile") == "file:Travel.yaml" && uci("nikki.mixin.rule") != "1"
}
func linkInfo() (string, bool) {
	b, ok := cmd(2, "/sbin/ip", "-4", "route", "get", "1.1.1.1")
	if !ok {
		return "", true
	}
	f := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
	for i, s := range f {
		if s == "dev" && i+1 < len(f) {
			dev := f[i+1]
			if dev == "br-lan" || dev == "lo" {
				return "", true
			}
			return sum(encode(f)), dev != "eth0" && dev != "pppoe-wan"
		}
	}
	return "", true
}

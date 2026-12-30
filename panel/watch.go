package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"syscall"
	"time"
)

type traffic struct {
	Chains           []string
	ID               string
	Download, Upload int64
	Metadata         struct{ SourceIP, Network string }
}
type watcher struct {
	hist                           history
	view                           QualityView
	seen                           map[string]int64
	stalls                         map[string]int64
	active                         map[string]int64
	previous                       map[string]flow
	link, feed                     string
	nextPassive, nextRefresh, warm int64
	live                           map[string]Proxy
	prefs                          Prefs
	allowed                        map[string]bool
	direct                         Reading
	usage                          usage
}

func (w *watcher) poll(t int64) {
	var batch struct{ Connections []traffic }
	api("/connections", &batch)
	w.observe(t, batch.Connections)
}
func (w *watcher) refresh(t int64) bool {
	lock := tryLock(syscall.LOCK_SH)
	if lock == nil {
		return false
	}
	defer lock.Close()
	w.prefs = stateData()
	if !profileOK(w.prefs) {
		return false
	}
	w.live = proxyList()
	ps := w.live[testGroup]
	if ps.Type != "Selector" {
		return false
	}
	w.allowed = map[string]bool{}
	for _, n := range ps.All {
		if nodeRE.MatchString(n) {
			w.allowed[n] = true
		}
	}
	if len(w.allowed) == 0 {
		return false
	}
	digest := sum(read("/etc/nikki/run/providers/proxy/nodes.yaml"))
	if digest != w.feed {
		w.resetSamples()
		w.feed = digest
	}
	w.nextRefresh = t + 14
	return true
}
func (w *watcher) saveView(state string) {
	t := now()
	w.view.State = state
	w.view.Updated = t
	w.view.MobileBytes, w.view.MobileDeepBytes = w.usage.Bytes, w.usage.DeepBytes
	w.view.Grades = map[string]Grade{}
	for n := range w.hist {
		g := w.hist.grade(n, t)
		if g.Count > 0 && w.allowed[n] {
			w.view.Grades[n] = g
		}
	}
	if !write(metricsFile, encode(w.view)) {
		fmt.Println("status write failed")
	}
}
func (w *watcher) pending(t int64) string {
	if b, e := os.ReadFile(orders); e == nil {
		os.Remove(orders)
		var req []string
		if json.Unmarshal(b, &req) == nil && len(req) <= 128 {
			for _, n := range req {
				if w.allowed[n] && !slices.Contains(w.view.Pending, n) {
					w.view.Pending = append(w.view.Pending, n)
				}
			}
		}
	}
	for len(w.view.Pending) > 0 {
		n := w.view.Pending[0]
		if w.allowed[n] && t-w.seen[n] >= 20 {
			return n
		}
		w.view.Pending = w.view.Pending[1:]
	}
	return ""
}
func (w *watcher) probe(n string) bool { return w.runJob(job{node: n}) }
func (w *watcher) runJob(j job) bool {
	n := j.node
	if j.deep && (!w.needsDeep(n, now()) || poor(w.direct) || now()-w.direct.At > 90) {
		return false
	}
	if n != "" && !selectProbe(n) {
		return false
	}
	if l, m := linkInfo(); l != w.link || m != w.view.Metered {
		return false
	}
	size := w.usage.reserve(now(), w.view.Metered, n, j.deep)
	if size == 0 {
		return false
	}
	if w.view.Metered || j.deep {
		if !write(ledgerFile, encode(w.usage)) {
			return false
		}
	}
	if j.deep {
		w.view.DeepNode = n
		defer func() { w.view.DeepNode = "" }()
		w.saveView("ready")
	}
	before := w.link
	r := sample(n != "", size)
	if link, _ := linkInfo(); before != link || sum(read("/etc/nikki/run/providers/proxy/nodes.yaml")) != w.feed {
		return false
	}
	if n == "" {
		w.direct = r
		return true
	}
	var p Proxy
	api("/proxies/"+testGroup, &p)
	if p.Now != n {
		return false
	}
	w.hist.put(n, r)
	w.seen[n] = r.At
	return true
}

// Write only the opted-in device under the same lock used by manual edits.
// A stale snapshot, disabled policy or manual selection always wins.
func (w *watcher) change(m, n string) bool {
	f := tryLock(syscall.LOCK_EX)
	if f == nil {
		return false
	}
	defer f.Close()
	p := stateData()
	d, exists := p.Devices[m]
	if !exists || d.Auto == nil || d.Direct || !reflect.DeepEqual(d, w.prefs.Devices[m]) || !profileOK(p) {
		return false
	}
	if l, _ := linkInfo(); l != w.link || sum(read("/etc/nikki/run/providers/proxy/nodes.yaml")) != w.feed {
		return false
	}
	live := proxyList()
	for _, key := range choices(d, p.Primary) {
		if live[key].Now != d.Choice || !slices.Contains(live[key].All, n) {
			return false
		}
	}
	if w.hist.best(d, w.allowed, now(), w.view.Moves[m].At, w.direct) != n {
		return false
	}
	prior := d.Choice
	keys := choices(d, p.Primary)
	if !selectDevice(keys, prior, n, set, func() bool {
		d.Choice = n
		p.Devices[m] = d
		return write(config, encode(p))
	}) {
		return false
	}
	w.view.Moves[m] = Switch{now(), prior, n}
	w.nextRefresh = 0
	fmt.Println("device switched", prior[:2], n[:2])
	return true
}
func selectDevice(keys []string, old, next string, apply func(string, string) bool, persist func() bool) (ok bool) {
	var touched []string
	defer func() {
		if !ok {
			for _, k := range touched {
				if !apply(k, old) {
					fmt.Println("selector rollback failed")
				}
			}
		}
	}()
	for _, k := range keys {
		touched = append(touched, k)
		if !apply(k, next) {
			return false
		}
	}
	return persist()
}

// One request per turn. A server needs three independent poor probes.
// First rule out an uplink issue. Then test eligible alternatives twice.
func (w *watcher) recoverSlow(t int64) bool {
	for m, d := range w.prefs.Devices {
		if !w.inUse(d.Choice, t) || d.Auto == nil || !validAuto(d, w.allowed) || t-w.view.Moves[m].At < 1200 || !w.hist.needsChange(d.Choice, t) {
			continue
		}
		if w.live[id(m, w.prefs.Primary)].Now != d.Choice {
			continue
		}
		candidates := w.hist.candidates(d, w.allowed, t)
		if len(candidates) == 0 {
			continue
		}
		if t-w.direct.At > 100 {
			return w.probe("")
		}
		if poor(w.direct) {
			continue
		}
		if n := w.hist.best(d, w.allowed, t, w.view.Moves[m].At, w.direct); n != "" {
			return w.change(m, n)
		}
		for _, n := range candidates {
			a := w.hist.recent(n, t)
			if len(a) > 0 {
				last := a[len(a)-1]
				if t-last.At < 8 {
					return false
				}
				if t-last.At < 150 && (poor(last) || len(a) >= 2 && t-a[len(a)-2].At <= 300) {
					continue
				}
			}
			return w.probe(n)
		}
	}
	return false
}
func (w *watcher) step() {
	t := now()
	link, metered := linkInfo()
	w.view.Metered = metered
	if link != w.link {
		w.link = link
		w.nextRefresh = 0
		w.resetSamples()
		w.warm = t + 9
		w.view.Pending = nil
		os.Remove(orders)
	}
	if link == "" || t < w.warm {
		w.saveView("warming")
		return
	}
	if t >= w.nextRefresh && !w.refresh(t) {
		w.saveView("waiting")
		return
	}
	if t >= w.nextPassive {
		w.poll(t)
		w.nextPassive = t + 15
	}
	w.view.Limited = w.usage.allowance(t, metered, "", false) == 0
	if w.view.Limited {
		w.view.Pending = nil
		os.Remove(orders)
		w.saveView("ready")
		return
	}
	manual := w.pending(t)
	if manual != "" {
		w.saveView("ready")
		if w.probe(manual) {
			w.view.Pending = w.view.Pending[1:]
		}
		w.saveView("ready")
		return
	}
	if w.recoverSlow(t) {
		w.saveView("ready")
		return
	}
	if j, ok := w.nextJob(t); ok {
		w.runJob(j)
	}
	w.saveView("ready")
}
func runQuality() {
	lock, e := os.OpenFile("/var/lock/route-quality", os.O_CREATE|os.O_RDWR, 0600)
	must(e == nil && syscall.Flock(int(lock.Fd()), syscall.LOCK_NB|syscall.LOCK_EX) == nil, "locked")
	defer lock.Close()
	os.Remove(ledgerFile + ".routes-tmp")
	w := watcher{hist: history{}, usage: loadUsage()}
	w.view.Moves = qualityView().Moves
	if w.view.Moves == nil {
		w.view.Moves = map[string]Switch{}
	}
	os.Remove(metricsFile + ".routes-tmp")
	for ; ; time.Sleep(3 * time.Second) {
		func() {
			defer func() {
				if recover() != nil {
					w.nextRefresh = 0
					w.saveView("waiting")
				}
			}()
			if now() >= w.nextRefresh {
				secret = uci("nikki.mixin.api_secret")
				must(len(secret) > 12, "core")
			}
			w.step()
		}()
	}
}

package main

import (
	"encoding/json"
	"os"
	"slices"
	"sort"
)

// Size limits refer to payload. All transfers, including control requests,
// share one serial worker. A restart of that worker preserves the RAM ledger.
const (
	normalSize      int64 = 128 << 10
	mobileSize      int64 = 48 << 10
	deepSize        int64 = 1 << 20
	mobileLimit     int64 = 16 << 20
	mobileDeepLimit int64 = 4 << 20
	ledgerFile            = "/tmp/routes-quality-usage.json"
)

type usage struct {
	Day, Bytes, DeepBytes int64
	Last                  int64
	Nodes                 map[string]int64
}

func (u *usage) resetDay(t int64) {
	if u.Day != t/86400 {
		u.Day = t / 86400
		u.Bytes = 0
		u.DeepBytes = 0
	}
	if u.Nodes == nil {
		u.Nodes = map[string]int64{}
	}
	for n, at := range u.Nodes {
		if t-at > 1800 || at > t {
			delete(u.Nodes, n)
		}
	}
	if t < u.Last {
		u.Last = 0
	}
}
func loadUsage() (u usage) {
	b, err := os.ReadFile(ledgerFile)
	if err == nil {
		must(json.Unmarshal(b, &u) == nil, "usage")
	}
	u.resetDay(now())
	return
}
func (u *usage) allowance(t int64, metered bool, n string, deep bool) int64 {
	u.resetDay(t)
	size := normalSize
	if metered {
		size = mobileSize
	}
	if deep {
		if n == "" {
			return 0
		}
		global, each := int64(300), int64(900)
		if metered {
			global, each = 900, 1800
			if u.DeepBytes+deepSize > mobileDeepLimit {
				return 0
			}
		}
		if (u.Last > 0 && t-u.Last < global) || (u.Nodes[n] > 0 && t-u.Nodes[n] < each) {
			return 0
		}
		size = deepSize
	}
	if metered && u.Bytes+size > mobileLimit {
		return 0
	}
	return size
}
func (u *usage) reserve(t int64, metered bool, n string, deep bool) int64 {
	size := u.allowance(t, metered, n, deep)
	if size == 0 {
		return 0
	}
	if metered {
		u.Bytes += size
		if deep {
			u.DeepBytes += size
		}
	}
	if deep {
		u.Last = t
		u.Nodes[n] = t
	}
	return size
}

// Only traffic counters and opaque connection IDs survive to the next poll.
// Never treat a quiet socket (keep-alive, paused stream) as slow by itself.
type flow struct {
	down, up, at, waiting, delta int64
}

func (w *watcher) observe(t int64, batch []traffic) {
	next := map[string]flow{}
	unanswered, slowed := map[string]int{}, map[string]int{}
	for _, c := range batch {
		if !localIP(c.Metadata.SourceIP) || c.Metadata.Network != "tcp" {
			continue
		}
		for _, n := range c.Chains {
			if !w.allowed[n] {
				continue
			}
			old, known := w.previous[c.ID]
			cur := flow{down: c.Download, up: c.Upload, at: t}
			if w.previous != nil && (c.Download > old.down || c.Upload > old.up) {
				w.active[n] = t
			}
			if w.previous != nil && c.Upload > 0 && c.Download == 0 && (old.waiting != 0 || c.Upload > old.up) {
				cur.waiting = old.waiting
				if cur.waiting == 0 {
					cur.waiting = t
				}
				if t-cur.waiting >= 12 && t-cur.waiting < 60 {
					unanswered[n]++
				}
			}
			if known && t-old.at >= 10 && t-old.at <= 35 {
				cur.delta = c.Download - old.down
				// Two transfers with new outbound bytes slowed sharply together.
				if old.delta >= 256<<10 && cur.delta >= 0 && cur.delta < old.delta/8 && c.Upload > old.up {
					slowed[n]++
				}
			}
			next[c.ID] = cur
			if unanswered[n] >= 3 || slowed[n] >= 2 {
				w.stalls[n] = t
			}
			break
		}
	}
	w.previous = next
}
func (w *watcher) resetSamples() {
	w.hist = history{}
	w.active = map[string]int64{}
	w.seen = map[string]int64{}
	w.stalls = map[string]int64{}
	w.previous = nil
	w.direct = Reading{}
	w.nextPassive = 0
}
func (w *watcher) inUse(n string, t int64) bool {
	at, ok := w.active[n]
	return ok && at <= t && t-at <= 180 && w.allowed[n]
}
func (w *watcher) stalled(n string, t int64) bool {
	at, ok := w.stalls[n]
	return ok && at <= t && t-at <= 75
}

// A strong slowdown relative to a recent healthy short sample is enough to
// investigate, but only the usual three bad readings can change a route.
func suspect(a []Reading, i int) bool {
	r := a[i]
	if poor(r) {
		return true
	}
	if r.Deep {
		return false
	}
	for _, prior := range a[:i] {
		if !prior.Deep && prior.OK && !poor(prior) && prior.Rate >= 1400 && r.Rate < prior.Rate/3 {
			return true
		}
	}
	return false
}
func (w *watcher) needsDeep(n string, t int64) bool {
	if !w.inUse(n, t) || w.usage.allowance(t, w.view.Metered, n, true) == 0 {
		return false
	}
	a := w.hist.recent(n, t)
	i := len(a) - 1
	if i < 0 || a[i].Deep || t-a[i].At < 40 || t-a[i].At > 120 || !suspect(a, i) {
		return false
	}
	// A fully unreachable node cannot benefit from a large speed test.
	if !a[i].OK {
		return false
	}
	if w.stalled(n, t) {
		return true
	}
	return i > 0 && !a[i-1].Deep && a[i].At-a[i-1].At >= 25 && a[i].At-a[i-1].At <= 120 && suspect(a, i-1)
}

type job struct {
	node string
	deep bool
}

func (w *watcher) nextJob(t int64) (job, bool) {
	ns := make([]string, 0, len(w.active))
	for n := range w.active {
		if w.inUse(n, t) {
			ns = append(ns, n)
		}
	}
	slices.Sort(ns)
	sort.SliceStable(ns, func(i, j int) bool { return w.seen[ns[i]] < w.seen[ns[j]] })
	for _, n := range ns {
		if !w.needsDeep(n, t) {
			continue
		}
		if t-w.direct.At > 90 || w.direct.At == 0 {
			return job{}, true
		}
		if !poor(w.direct) {
			return job{node: n, deep: true}, true
		}
	}
	var regular job
	for _, n := range ns {
		elapsed := t - w.seen[n]
		interval := int64(600)
		if w.view.Metered {
			interval = 720
		}
		a := w.hist.recent(n, t)
		if elapsed >= 45 {
			if w.stalled(n, t) && w.stalls[n] > w.seen[n] && elapsed >= 90 {
				return job{node: n}, true
			}
			if i := len(a) - 1; i >= 0 && suspect(a, i) && !w.hist.needsChange(n, t) {
				// Stop rapid retries even when short samples are only relatively slow.
				if elapsed <= 150 && (i < 2 || a[i].At-a[i-2].At > 180 || !suspect(a, i-1) || !suspect(a, i-2)) {
					return job{node: n}, true
				}
			}
		}
		if regular.node == "" && (w.seen[n] == 0 || elapsed >= interval) {
			regular.node = n
		}
	}
	return regular, regular.node != ""
}

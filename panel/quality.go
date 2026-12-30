package main

import (
	"slices"
	"sort"
)

// A nil plan is the default. Automatic devices always point to a concrete
// node. No shared fallback group is ever modified by the quality monitor.
type AutoPlan struct {
	Mode      string
	Countries []string
}

func validAuto(d Device, allow map[string]bool) bool {
	a := d.Auto
	if a == nil {
		return true
	}
	if d.Direct || !nodeRE.MatchString(d.Choice) || !allow[d.Choice] {
		return false
	}
	if a.Mode == "country" {
		return len(a.Countries) == 1 && a.Countries[0] == d.Choice[:2]
	}
	if a.Mode != "smart" || len(a.Countries) == 0 || len(a.Countries) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, cc := range a.Countries {
		if !ccRE.MatchString("LOC_"+cc) || seen[cc] {
			return false
		}
		seen[cc] = true
		// A region may temporarily disappear from the subscription. Ignore it
		// when selecting, without silently changing the user's allowed list.
	}
	return seen[d.Choice[:2]]
}

type Reading struct {
	At               int64
	TLS, First, Rate int // milliseconds and effective kbit/s for a bounded download
	OK, Deep         bool
}
type Grade struct {
	Deep                                     *Reading `json:",omitempty"`
	At                                       int64
	TLS, First, Rate, Count, Failures, Score int
	State                                    string
}
type Switch struct {
	At       int64
	From, To string
}
type QualityView struct {
	DeepNode                     string `json:",omitempty"`
	MobileBytes, MobileDeepBytes int64
	Updated                      int64
	Metered, Limited             bool
	State                        string
	Grades                       map[string]Grade
	Moves                        map[string]Switch
	Pending                      []string
}
type history map[string][]Reading

const window = 900

func (h history) recent(n string, t int64) []Reading {
	values := []Reading{}
	for _, r := range h[n] {
		if t >= r.At && t-r.At < window {
			values = append(values, r)
		}
	}
	return values
}
func (h history) put(n string, r Reading) {
	a := h.recent(n, r.At)
	h[n] = append(a[max(len(a)-15, 0):], r)
}
func medium(a []int) int {
	if len(a) == 0 {
		return 0
	}
	sort.Ints(a)
	return (a[(len(a)-1)/2] + a[len(a)/2]) / 2
}
func poor(r Reading) bool { return !r.OK || r.First >= 2400 || r.Rate < 450 }
func (h history) grade(n string, t int64) (g Grade) {
	a := h.recent(n, t)
	if len(a) == 0 {
		return
	}
	var tls, first, rate []int
	for _, r := range a {
		if r.Deep {
			v := r
			g.Deep = &v
		}
		if !r.OK {
			g.Failures++
			continue
		}
		tls = append(tls, r.TLS)
		first = append(first, r.First)
		if !r.Deep {
			rate = append(rate, r.Rate)
		}
	}
	g.At = a[len(a)-1].At
	g.Count = len(a)
	g.TLS = medium(tls)
	g.First = medium(first)
	if len(rate) == 0 && g.Deep != nil && g.Deep.OK {
		rate = append(rate, g.Deep.Rate)
	}
	g.Rate = medium(rate)
	g.Score = (min(45, g.Rate*45/2600) + max(0, 35-g.First/55) + max(0, 20-g.TLS/50)) * (g.Count - g.Failures) / g.Count
	switch {
	case len(rate) == 0 || g.Failures*2 >= g.Count || g.First >= 2400 || g.Rate < 450:
		g.State = "bad"
	case g.Failures > 0 || g.Score < 50:
		g.State = "fair"
	case g.Score < 80:
		g.State = "good"
	default:
		g.State = "great"
	}
	if poor(a[len(a)-1]) && g.State != "bad" {
		g.State = "fair"
	}
	if g.State == "bad" {
		g.Score = min(24, g.Score)
	} else if g.State == "fair" {
		g.Score = min(49, g.Score)
	}
	return
}
func (h history) needsChange(n string, t int64) bool {
	a := h.recent(n, t)
	if len(a) < 3 {
		return false
	}
	r := a[len(a)-3:]
	return t-r[2].At <= 240 && r[2].At-r[1].At >= 25 && r[1].At-r[0].At >= 25 && poor(r[0]) && poor(r[1]) && poor(r[2])
}
func (h history) candidates(d Device, allowed map[string]bool, at int64) []string {
	var ns []string
	if d.Auto == nil || !validAuto(d, allowed) {
		return ns
	}
	for k, ok := range allowed {
		if !ok || k == d.Choice || !nodeRE.MatchString(k) || !slices.Contains(d.Auto.Countries, k[:2]) {
			continue
		}
		ns = append(ns, k)
	}
	// Recent good results first, then unmeasured nodes, then weak ones.
	rank := func(k string) int {
		g := h.grade(k, at)
		if g.Count == 0 {
			return 30
		}
		return g.Score
	}
	sort.Slice(ns, func(i, j int) bool {
		a, b := rank(ns[i]), rank(ns[j])
		if a != b {
			return a > b
		}
		return ns[i] < ns[j]
	})
	return ns
}
func (h history) best(d Device, allowed map[string]bool, at, lastSwitch int64, direct Reading) string {
	if d.Auto == nil || !validAuto(d, allowed) || lastSwitch != 0 && at-lastSwitch < 1200 || !h.needsChange(d.Choice, at) {
		return ""
	}
	if poor(direct) || direct.At > at || at-direct.At > 120 {
		return ""
	}
	current := h.grade(d.Choice, at)
	for _, n := range h.candidates(d, allowed, at) {
		a := h.recent(n, at)
		if len(a) < 2 {
			continue
		}
		x, y := a[len(a)-2], a[len(a)-1]
		if at-x.At > 300 || at-y.At > 120 || y.At-x.At < 5 || poor(x) || poor(y) {
			continue
		}
		g := h.grade(n, at)
		if g.Score >= 50 && g.Score >= min(current.Score, 35)+15 && g.Failures == 0 && g.First < 1400 && g.Rate >= 850 {
			return n
		}
	}
	return ""
}

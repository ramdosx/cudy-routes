package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	catalogPath = root + "providers.json"
	feedPath    = "/etc/nikki/run/providers/proxy/nodes.yaml"
	labelPath   = root + "labels.json"
	previewPath = "/tmp/routes-provider-preview"
	feedStatus  = "/tmp/travel-feed.status"
	rulesStatus = "/tmp/travel-rules.status"
)

// Only the catalog is returned to a browser. A saved profile contains
// credentials and is private to root. Active settings always come from disk.
type ProviderEntry struct{ ID, Title string }
type Catalog struct {
	Active  string
	Entries []ProviderEntry
}
type providerState struct {
	Entry   ProviderEntry
	Link    string
	Content parsedFeed
	Base    M
	Plan    Prefs
	Travel  string
}
type pendingProvider struct {
	Candidate                   providerState
	SessionHash, Token, Version string
	Until                       int64
}
type ProviderInput struct {
	ID, Title, Link, Token, Mode, Main string
	Replace                            map[string]string
}
type nodeOption struct{ ID, Label string }
type providerPreview struct {
	Entry                     ProviderEntry
	Token, Mode, Format, Main string
	Skipped                   int
	Nodes                     []nodeOption
	Missing                   map[string][]string
	Direct                    []string
	Auto                      int
}

var providerID = regexp.MustCompile("^([a-f0-9]{24})$")

func providerFile(id string) string {
	must(providerID.MatchString(id), "provider")
	return root + "vpn-" + id + ".json"
}
func nonce() string {
	var buf [12]byte
	_, e := rand.Read(buf[:])
	must(e == nil, "storage")
	return hex.EncodeToString(buf[:])
}
func catalog() Catalog {
	var c Catalog
	b, e := os.ReadFile(catalogPath)
	must(e == nil, "storage")
	decode(b, &c)
	c.entry(c.Active)
	return c
}
func (c Catalog) entry(id string) ProviderEntry {
	for _, e := range c.Entries {
		if e.ID == id && providerID.MatchString(id) {
			return e
		}
	}
	panic("provider")
}
func getSaved(c Catalog, id string) providerState {
	var v providerState
	e := c.entry(id)
	decode(read(providerFile(id)), &v)
	must(v.Entry == e && v.Base != nil && len(v.Content.Data.Proxies) > 0, "provider")
	return v
}
func capture(p Prefs, b M, s Snapshot, c Catalog) providerState {
	v := getSaved(c, c.Active)
	v.Base = b
	v.Plan = p
	v.Plan.Devices = s.Devices
	v.Travel = s.Active["Travel"]
	v.Content.Data = feed{}
	decode(read(feedPath), &v.Content.Data)
	decode(read(labelPath), &v.Content.Labels)
	return v
}
func (v providerState) mainNode() string {
	return strings.Trim(strField(groupMap(v.Base)["SelectedVPN"], "filter"), "^$")
}
func (v providerState) options() []nodeOption {
	labels := map[string]string{}
	for _, l := range v.Content.Labels {
		if safeText(l.Label, 90) {
			labels[l.Name] = l.Label
		}
	}
	var out []nodeOption
	for _, n := range v.Content.Data.Proxies {
		id := strField(n, "name")
		must(nodeRE.MatchString(id), "provider")
		out = append(out, nodeOption{id, labels[id[3:]]})
	}
	must(len(out) > 0, "unsupported")
	return out
}
func emptyRules() RuleSet { return RuleSet{map[string]string{}, []Rule{}} }
func (v *providerState) mergeClients(s Snapshot) {
	must(v.Plan.Primary == s.Primary, "provider")
	next := map[string]Device{}
	for mac, current := range s.Devices {
		d, ok := v.Plan.Devices[mac]
		if !ok {
			d = Device{Categories: v.Plan.DefaultRules, Personal: emptyRules(), Choice: v.Travel}
		}
		d.Mac = mac
		d.Name = current.Name
		d.IP = current.IP
		next[mac] = d
	}
	v.Plan.Devices = next
}
func (v *providerState) fresh() {
	v.Plan.Shared = emptyRules()
	v.Plan.DefaultRules = true
	v.Travel = "SelectedVPN"
	for mac, d := range v.Plan.Devices {
		d.Choice = "SelectedVPN"
		d.Categories = true
		d.Direct = false
		d.Auto = nil
		d.Personal = emptyRules()
		v.Plan.Devices[mac] = d
	}
}

// Rebuild a trusted local template. No provider-supplied routing directives
// are ever executed. An absent country needs an explicit substitution.
func remapProvider(v providerState, mode, main string, replace map[string]string, strict bool) (providerState, providerPreview) {
	var next providerState
	decode(encode(v), &next)
	preview := providerPreview{Entry: v.Entry, Mode: mode, Format: v.Content.Format, Skipped: v.Content.Skipped, Missing: map[string][]string{}, Nodes: v.options()}
	if mode == "clean" {
		next.fresh()
	}
	byCC := map[string]string{}
	present := map[string]bool{}
	for _, o := range preview.Nodes {
		present[o.ID] = true
		if byCC[o.ID[:2]] == "" {
			byCC[o.ID[:2]] = o.ID
		}
	}
	if mode == "restore" {
		main = v.mainNode()
		must(present[main], "missingnode")
	}
	if main == "" {
		main = v.mainNode()
		if !present[main] {
			if len(main) > 2 {
				main = byCC[main[:2]]
			}
			if main == "" {
				main = preview.Nodes[0].ID
			}
		}
	}
	must(present[main], "choice")
	preview.Main = main
	resolve := func(k, where string) string {
		if present[k] {
			return k
		}
		isCountry := ccRE.MatchString(k)
		if !isCountry && !nodeRE.MatchString(k) {
			must(k == "DEVICE" || k == "DIRECT" || k == "REJECT" || k == "SelectedVPN" || k == "AUTO", "choice")
			return k
		}
		cc := k[:2]
		if isCountry {
			cc = k[4:]
		}
		if strict && !isCountry {
			panic("missingnode")
		}
		n := byCC[cc]
		if n == "" {
			if strict {
				panic("missingnode")
			}
			preview.Missing[cc] = append(preview.Missing[cc], where)
			n = replace[cc]
			if n == "" {
				n = main
			}
			must(present[n], "choice")
		}
		if isCountry {
			return "LOC_" + n[:2]
		}
		return n
	}
	plan := &next.Plan
	next.Travel = resolve(next.Travel, "")
	translate := func(r RuleSet, where string) {
		for k, x := range r.Overrides {
			r.Overrides[k] = resolve(x, where+" · "+titles[k])
		}
		for i, x := range r.Sites {
			r.Sites[i].Via = resolve(x.Via, where+" · "+x.Match)
		}
	}
	translate(plan.Shared, "")
	for mac, d := range plan.Devices {
		label := d.Name
		if label == "" {
			label = d.IP
		}
		if d.Direct {
			preview.Direct = append(preview.Direct, label)
		}
		d.Choice = resolve(d.Choice, label)
		translate(d.Personal, label)
		if d.Auto != nil {
			preview.Auto++
			if d.Auto.Mode == "country" {
				d.Auto.Countries = []string{d.Choice[:2]}
			} else {
				// A user-confirmed substitute becomes permitted only for this profile.
				allowed := false
				for _, cc := range d.Auto.Countries {
					if cc == d.Choice[:2] {
						allowed = true
					}
				}
				if !allowed {
					d.Auto.Countries = append(d.Auto.Countries, d.Choice[:2])
				}
			}
		}
		plan.Devices[mac] = d
	}
	sort.Strings(preview.Direct)
	if mode == "restore" {
		must(len(preview.Missing) == 0, "missingnode")
		return next, preview
	}
	if mode == "clean" {
		must(!strict, "provider")
	}
	gs := groupMap(next.Base)
	var groups []any
	var regions []string
	for cc := range byCC {
		regions = append(regions, cc)
	}
	sort.Strings(regions)
	options := []any{"SelectedVPN", "AUTO"}
	for _, cc := range regions {
		name := "LOC_" + cc
		options = append(options, name)
		groups = append(groups, M{"name": name, "filter": "^" + cc + "_N_", "type": "fallback", "use": []any{"HomeServers"}, "lazy": true, "url": "https://www.gstatic.com/generate_204", "interval": 1800})
	}
	fixed := map[string]bool{}
	for _, entry := range next.Base["proxy-groups"].([]any) {
		g := entry.(M)
		name := strField(g, "name")
		if ccRE.MatchString(name) || nodeKey.MatchString(name) || name == "KRU" {
			continue
		}
		switch name {
		case "Owner", "OwnerVPN", "Travel":
			g["proxies"] = options
		case "SelectedVPN":
			g["filter"] = "^" + main + "$"
		default:
			if titles[name] != "" {
				original := via(gs, name)
				if nodeRE.MatchString(original) {
					if mode == "clean" {
						g["proxies"] = []any{"Owner"}
					} else {
						target := resolve(original, titles[name])
						alias := target[3:]
						g["proxies"] = []any{alias}
						if !fixed[alias] {
							fixed[alias] = true
							groups = append(groups, M{"name": alias, "type": "select", "use": []any{"HomeServers"}, "filter": "^" + target + "$"})
						}
					}
				}
			}
		}
		groups = append(groups, g)
	}
	next.Base["proxy-groups"] = groups
	return next, preview
}
func loadPreview(req Request) pendingProvider {
	var tmp pendingProvider
	raw, e := os.ReadFile(previewPath)
	must(e == nil, "expired")
	decode(raw, &tmp)
	must(tmp.Token == req.Provider.Token && tmp.SessionHash == sum([]byte(req.Session)) && tmp.Until > time.Now().Unix(), "expired")
	must(tmp.Version == req.Version, "stale")
	return tmp
}
func startPreview(req Request, c Catalog, current providerState, s Snapshot) pendingProvider {
	in := req.Provider
	var v providerState
	switch {
	case in.ID == "":
		title := strings.TrimSpace(in.Title)
		must(title != "" && safeText(title, 36) && len(c.Entries) < 8, "title")
		for _, entry := range c.Entries {
			must(!strings.EqualFold(entry.Title, title), "title")
		}
		v = current
		v.Entry = ProviderEntry{nonce(), title}
		v.Link = strings.TrimSpace(in.Link)
		v.Content = parseSubscription(fetchSubscription(v.Link))
	case in.ID != c.Active:
		must(in.Link == "", "provider")
		v = getSaved(c, in.ID)
		v.mergeClients(s)
	default:

		v = current
		if in.Link != "" {
			v.Link = strings.TrimSpace(in.Link)
		}
		v.Content = parseSubscription(fetchSubscription(v.Link))
	}
	validateFeed(v.Content.Data)
	tmp := pendingProvider{v, sum([]byte(req.Session)), nonce(), req.Version, time.Now().Unix() + 600}
	must(write(previewPath, encode(tmp)), "storage")
	return tmp
}
func previewPlan(in ProviderInput, c Catalog, tmp pendingProvider) (providerState, providerPreview) {
	v := tmp.Candidate
	mode := in.Mode
	for _, e := range c.Entries {
		if e.ID == v.Entry.ID {
			if c.Active == e.ID {
				mode = "update"
			} else {
				mode = "restore"
			}
		}
	}
	must(mode == "clean" || mode == "copy" || mode == "update" && v.Entry.ID == c.Active || mode == "restore" && c.entry(v.Entry.ID) == v.Entry && c.Active != v.Entry.ID, "provider")
	next, pr := remapProvider(v, mode, in.Main, in.Replace, false)
	pr.Token = tmp.Token
	return next, pr
}
func manageProfiles(req Request, s Snapshot, p Prefs, b M) any {
	c := s.Providers
	in := req.Provider
	if req.Action == "forget" {
		must(req.Confirm && in.ID != c.Active, "provider")
		c.entry(in.ID)
		for i, e := range c.Entries {
			if e.ID == in.ID {
				c.Entries = append(c.Entries[:i], c.Entries[i+1:]...)
				break
			}
		}
		must(write(catalogPath, encode(c)), "storage")
		must(os.Remove(providerFile(in.ID)) == nil, "storage")
		return snapshot(p, b)
	}
	if req.Action == "discard" {
		loadPreview(req)
		os.Remove(previewPath)
		return M{"OK": true}
	}
	cur := capture(p, b, s, c)
	var tmp pendingProvider
	if req.Action == "preview" && in.Token == "" {
		tmp = startPreview(req, c, cur, s)
	} else {
		tmp = loadPreview(req)
	}
	next, pr := previewPlan(in, c, tmp)
	if req.Action == "preview" {
		return pr
	}
	must(req.Confirm && pr.Main == in.Main, "confirm")
	for cc := range pr.Missing {
		must(in.Replace[cc] != "", "missingnode")
	}
	fresh := pr.Mode == "clean" || pr.Mode == "copy"
	if fresh {
		must(len(c.Entries) < 8, "capacity")
		c.Entries = append(c.Entries, next.Entry)
	}
	if req.Action == "remember" {
		must(fresh, "provider")
		validateProvider(next)
		file := providerFile(next.Entry.ID)
		must(write(file, encode(next)), "storage")
		if !write(catalogPath, encode(c)) {
			os.Remove(file)
			panic("storage")
		}
	} else {
		must(req.Action == "activate", "provider")
		activateProvider(cur, next, c)
	}
	os.Remove(previewPath)
	var base M
	decode(read(root+"base.json"), &base)
	return snapshot(stateData(), base)
}

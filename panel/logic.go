package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

type M = map[string]any
type Rule struct{ Match, Via string }
type Device struct {
	Personal              RuleSet
	Mac, IP, Name, Choice string
	Categories            bool
	Direct                bool
	Auto                  *AutoPlan `json:",omitempty"`
}
type RuleSet struct {
	Overrides map[string]string
	Sites     []Rule
}
type Prefs struct {
	DefaultRules bool
	Shared       RuleSet
	Hash         string
	Primary      string
	Devices      map[string]Device
}
type Category struct {
	ID, Title, Via string
	Count          int
}
type Request struct {
	Provider                       ProviderInput
	refresh                        bool
	Shared                         *RuleSet
	Session, Action, Version, Node string
	Batch                          []string
	Device                         Device
	Confirm                        bool
}
type Client struct {
	Mac, IP, Name, Hostname, Type, Band, Connection string
	Online, Blocked                                 bool
	Reserved                                        string `json:"reserved_ip"`
}
type Address struct{ Mac, IP, Name string }
type Proxy struct {
	Name, Type, Now string
	All             []string
	Alive           bool
	History         []struct {
		Delay int
		Time  string
	}
}
type Node struct {
	ID, Type, Label string
	Rank            int
	Measured        string
	Delay           int
}
type Snapshot struct {
	Providers                    Catalog
	Names                        map[string]Address
	Quality                      QualityView
	DefaultRules                 bool
	RuleStatus                   string
	Shared                       RuleSet
	Version, Me, Primary, Status string
	Clients                      []Client
	Devices                      map[string]Device
	Categories                   []Category
	Nodes                        []Node
	Active                       map[string]string
	Choices                      []string
	Rules                        int
	Busy                         bool
}

//go:embed titles.json
var titlesFile []byte
var titles map[string]string

func init()                  { decode(titlesFile, &titles) }
func encode(x any) []byte    { b, e := json.Marshal(x); must(e == nil, "format"); return b }
func decode(b []byte, x any) { must(json.Unmarshal(b, x) == nil, "format") }
func sum(b []byte) string    { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func id(mac, primary string) string {
	if mac == primary {
		return "Owner"
	}
	return "Client_" + sum([]byte(mac))[:12]
}
func choices(dev Device, main string) []string {
	if dev.Mac == main {
		return []string{"Owner", "OwnerVPN"}
	}
	return []string{id(dev.Mac, main)}
}
func groupMap(c M) map[string]M {
	r := map[string]M{}
	for _, v := range c["proxy-groups"].([]any) {
		g := v.(M)
		r[g["name"].(string)] = g
	}
	return r
}
func action(r string) string { return r[strings.LastIndexByte(r, ',')+1:] }
func via(gs map[string]M, k string) string {
	v := gs[k]["proxies"].([]any)[0].(string)
	if v == "Owner" || v == "OwnerVPN" {
		return "DEVICE"
	}
	if nodeKey.MatchString(v) {
		return strings.Trim(gs[v]["filter"].(string), "^$")
	}
	return v
}
func categories(base M) []Category {
	groups := groupMap(base)
	out := []Category{}
	seen := map[string]bool{}
	for _, r := range base["rules"].([]any) {
		k := action(r.(string))
		if titles[k] == "" || seen[k] {
			continue
		}
		seen[k] = true
		count := len(services[k])
		for key := range base["rule-providers"].(M) {
			if strings.HasPrefix(key, k) {
				count++
			}
		}
		out = append(out, Category{k, titles[k], via(groups, k), count})
	}
	return out
}

var macRE = regexp.MustCompile(`^([a-f0-9]{2}:){5}[a-f0-9]{2}$`)
var ccRE = regexp.MustCompile(`^LOC_[A-Z]{2}$`)
var nodeRE = regexp.MustCompile(`^[A-Z]{2}_N_[a-f0-9]{16}$`)

func validate(dev Device, shared *RuleSet, ss Snapshot) {
	must((dev.Mac != "") != (shared != nil), "invalid")
	if dev.Mac != "" {
		must(!(dev.Direct && dev.Categories), "invalid")
		must(macRE.MatchString(dev.Mac) && localIP(dev.IP), "device")
		must(len([]rune(dev.Name)) <= 44 && !strings.ContainsAny(dev.Name, "\r\n\t\x00"), "invalid")
	}
	allow := map[string]bool{}
	for _, c := range ss.Choices {
		allow[c] = true
	}
	if dev.Mac != "" {
		must(allow[dev.Choice], "choice")
		must(validAuto(dev, allow), "automation")
		// An old tab must never clear existing overrides.
		must(dev.Personal.Sites != nil && dev.Personal.Overrides != nil, "stale")
		shared = &dev.Personal
	}
	must(shared.Sites != nil && shared.Overrides != nil && len(shared.Sites) <= 80, "invalid")
	allow["DEVICE"] = true
	allow["REJECT"] = true
	allow["DIRECT"] = true
	keys := map[string]bool{}
	for _, c := range ss.Categories {
		keys[c.ID] = true
	}
	for k, v := range shared.Overrides {
		must(keys[k] && allow[v], "choice")
	}
	unique := map[string]bool{}
	for _, r := range shared.Sites {
		q := term(r.Match)
		must(len(q) > 0 && !unique[q], "term")
		unique[q] = true
		must(allow[r.Via], "choice")
	}
}
func changeNeedsConfirm(old, now Device) bool {
	return (now.Direct && !old.Direct) || (usesRules(now) && (!usesRules(old) || !reflect.DeepEqual(old.Personal, now.Personal)))
}
func usesRules(d Device) bool { return d.Categories && !d.Direct }
func samePlan(a, b Device) bool {
	return a.IP == b.IP && usesRules(a) == usesRules(b) && (!usesRules(a) || reflect.DeepEqual(a.Personal, b.Personal))
}

// A client-specific category must also win over a conflicting shared domain.
func compile(base M, p Prefs) M {
	var doc M
	decode(encode(base), &doc)
	groups := groupMap(doc)
	template := groups["Travel"]
	orig := doc["rules"].([]any)
	must(len(orig) > 2 && orig[len(orig)-1] == "MATCH,Travel", "template")
	var order []string
	for m := range p.Devices {
		if m != p.Primary {
			order = append(order, m)
		}
	}
	sort.Strings(order)
	order = append([]string{p.Primary}, order...)
	// Each saved client has a terminal /32 before the shared LAN fallback.
	if p.DefaultRules {
		order = append(order, "")
	}
	var all []any
	for _, m := range order {
		dev := p.Devices[m]
		group := id(m, p.Primary)
		source := "(SRC-IP-CIDR," + dev.IP + "/32)"
		if m == "" {
			dev = Device{Categories: true}
			group = "Travel"
			source = "(SRC-IP-CIDR," + lanPrefix.String() + "),(NOT,((SRC-IP-CIDR," + host + "/32)))"
		} else if m != p.Primary {
			var obj M
			decode(encode(template), &obj)
			obj["name"] = group
			doc["proxy-groups"] = append(doc["proxy-groups"].([]any), obj)
		}
		dest := func(value string) string {
			if value == "DEVICE" {
				return group
			}
			if nodeRE.MatchString(value) {
				alias := "Route_" + value
				if groups[alias] == nil {
					fixed := M{"name": alias, "type": "select", "use": []any{"HomeServers"}, "filter": "^" + value + "$"}
					groups[alias] = fixed
					doc["proxy-groups"] = append(doc["proxy-groups"].([]any), fixed)
				}
				return alias
			}
			return value
		}
		if usesRules(dev) {
			// First match wins, retaining the template's conditions and protected exclusions.
			for _, local := range []bool{true, false} {
				plan := p.Shared
				if local {
					plan = dev.Personal
				}
				for _, r := range plan.Sites {
					all = append(all, "AND,("+source+",("+term(r.Match)+")),"+dest(r.Via))
				}
				for _, entry := range orig[:len(orig)-2] {
					rule := entry.(string)
					k := action(rule)
					if (dev.Personal.Overrides[k] != "") != local {
						continue
					}
					must(titles[k] != "" && strings.Count(rule, p.Devices[p.Primary].IP+"/32") == 1, "template")
					target := k
					if v := plan.Overrides[k]; v != "" {
						target = dest(v)
					} else if m != p.Primary && via(groups, k) == "DEVICE" {
						target = group
					}
					all = append(all, strings.Replace(rule[:len(rule)-len(k)], "(SRC-IP-CIDR,"+p.Devices[p.Primary].IP+"/32)", source, 1)+target)
				}
			}
		}
		if m != "" {
			all = append(all, "SRC-IP-CIDR,"+dev.IP+"/32,"+group)
		}
	}
	doc["rules"] = append(all, "MATCH,Travel")
	return doc
}

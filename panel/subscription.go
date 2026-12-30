package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const maxFeed = 1024 * 1024

var excludedRanges = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("192.88.99.0/24"),
}

func publicV4(a netip.Addr) bool {
	a = a.Unmap()
	if !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range excludedRanges {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

var domainPart = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func validServer(h string) bool {
	if a, e := netip.ParseAddr(h); e == nil {
		return publicV4(a)
	}
	if len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	labels := strings.Split(strings.ToLower(h), ".")
	for _, l := range labels {
		if !domainPart.MatchString(l) {
			return false
		}
	}
	t := labels[len(labels)-1]
	switch t {
	case "local", "localhost", "lan", "home", "arpa", "internal", "test", "invalid", "onion":
		return false
	}
	return len(t) >= 2 && t[0] >= 'a' && t[0] <= 'z'
}
func subscriptionURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && len(s) <= 4096 && u.Scheme == "https" && u.User == nil && u.Fragment == "" && validServer(u.Hostname()) && !strings.ContainsAny(s, "\t\r\n ")
}
func externalDial(ctx context.Context, network, addr string) (net.Conn, error) {
	h, p, err := net.SplitHostPort(addr)
	if err == nil && validServer(h) {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", h)
		if err == nil {
			for _, ip := range ips {
				if !publicV4(ip) {
					return nil, errors.New("address")
				}
			}
			for _, ip := range ips {
				c, e := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), p))
				if e == nil {
					return c, nil
				}
			}
		}
	}
	return nil, errors.New("unavailable")
}
func fetchSubscription(link string) []byte {
	must(subscriptionURL(link), "link")
	tr := &http.Transport{DialContext: externalDial, DisableKeepAlives: true, MaxResponseHeaderBytes: 32768, TLSHandshakeTimeout: 5 * time.Second}
	c := http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, prior []*http.Request) error {
		if len(prior) > 3 || !subscriptionURL(r.URL.String()) || !strings.EqualFold(r.URL.Host, prior[0].URL.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, e := http.NewRequest("GET", link, nil)
	must(e == nil, "link")
	req.Header.Set("User-Agent", "mihomo/1.19")
	req.Header.Set("Accept", "application/yaml, text/yaml, text/plain, application/json, */*")
	res, e := c.Do(req)
	must(e == nil, "download")
	defer res.Body.Close()
	must(res.StatusCode == 200, "download")
	b, e := io.ReadAll(io.LimitReader(res.Body, maxFeed+1))
	must(e == nil && len(b) > 0 && len(b) <= maxFeed, "feedsize")
	return b
}

type sourceLabel struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}
type feed struct {
	Proxies []M `json:"proxies"`
}
type parsedFeed struct {
	Data    feed
	Labels  []sourceLabel
	Skipped int
	Format  string
}

var locationCode = regexp.MustCompile("^(?:\\[|\\()?([A-Z]{2})(?:[0-9]|[^A-Za-z]|$)")
var countryNames = map[string]string{"united states": "US", "сша": "US", "usa": "US", "германия": "DE", "germany": "DE", "france": "FR", "франция": "FR", "netherlands": "NL", "нидерланды": "NL", "россия": "RU", "russia": "RU", "финляндия": "FI", "finland": "FI", "польша": "PL", "poland": "PL", "great britain": "GB", "united kingdom": "GB", "великобритания": "GB", "казахстан": "KZ", "kazakhstan": "KZ", "turkey": "TR", "турция": "TR", "швеция": "SE", "sweden": "SE", "латвия": "LV", "latvia": "LV", "литва": "LT", "lithuania": "LT", "чехия": "CZ", "czechia": "CZ", "singapore": "SG", "сингапур": "SG", "япония": "JP", "japan": "JP"}

func serverLocation(label string) string {
	rr := []rune(label)
	for i, c := range rr {
		if i+1 < len(rr) && c >= 0x1f1e6 && c <= 0x1f1ff && rr[i+1] >= 0x1f1e6 && rr[i+1] <= 0x1f1ff {
			return string([]rune{'A' + c - 0x1f1e6, 'A' + rr[i+1] - 0x1f1e6})
		}
	}
	if m := locationCode.FindStringSubmatch(label); m != nil {
		if m[1] == "UK" {
			return "GB"
		}
		return m[1]
	}
	text := " " + strings.Join(strings.FieldsFunc(strings.ToLower(label), func(r rune) bool { return !unicode.IsLetter(r) }), " ") + " "
	found := "XX"
	for word, cc := range countryNames {
		if strings.Contains(text, " "+word+" ") {
			if found != "XX" && found != cc {
				return "XX"
			}
			found = cc
		}
	}
	return found
}

var unsafeText = regexp.MustCompile("(?i)([a-z0-9_-]{20,}|://|[@?=<>]|[a-f0-9]{8}-[a-f0-9]{4}-)")

func safeText(s string, n int) bool {
	return utf8.ValidString(s) && len([]rune(s)) <= n && !unsafeText.MatchString(s) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) < 0
}
func baseDecode(text string) string {
	text = strings.TrimRight(strings.TrimSpace(text), "=")
	text = strings.NewReplacer("-", "+", "_", "/").Replace(text)
	b, e := base64.RawStdEncoding.DecodeString(text)
	if e != nil || !utf8.Valid(b) {
		return ""
	}
	return string(b)
}
func strField(m M, k string) string { s, _ := m[k].(string); return s }
func uriNode(line string) M {
	if len(line) > 8192 {
		return nil
	}
	u, e := url.Parse(line)
	if e != nil || u.User == nil || u.Port() == "" || u.Path != "" && u.Path != "/" {
		return nil
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return nil
	}
	pwd := u.User.Username()
	m := M{"type": u.Scheme, "name": u.Fragment, "port": u.Port(), "server": u.Hostname(), "network": q.Get("type"), "servername": q.Get("sni"), "client-fingerprint": q.Get("fp")}
	if q.Get("allowInsecure") == "1" || q.Get("insecure") == "1" || q.Get("allowInsecure") == "true" {
		return nil
	}
	switch u.Scheme {
	case "vless", "trojan":
		if u.Scheme == "vless" {
			m["uuid"] = pwd
			m["flow"] = q.Get("flow")
		} else {
			m["password"] = pwd
		}
		switch q.Get("security") {
		case "reality":
			m["reality-opts"] = M{"public-key": q.Get("pbk"), "short-id": q.Get("sid")}
		case "tls":
		case "":
			if u.Scheme != "trojan" {
				return nil
			}
		default:
			return nil
		}
		if q.Get("encryption") != "" && q.Get("encryption") != "none" {
			return nil
		}
		m["tls"] = true
		if q.Get("type") == "grpc" {
			m["grpc-opts"] = M{"grpc-service-name": q.Get("serviceName")}
		}
		if q.Get("type") == "ws" {
			m["ws-opts"] = M{"path": q.Get("path"), "headers": M{"Host": q.Get("host")}}
		}
	case "ss":
		if q.Get("plugin") != "" {
			return nil
		}
		method, pass, ok := strings.Cut(baseDecode(pwd), ":")
		if !ok {
			method = pwd
			pass, ok = u.User.Password()
		}
		if !ok {
			return nil
		}
		m["cipher"] = method
		m["password"] = pass
	default:
		return nil
	}
	return m
}

// Treat the entire document as untrusted data. Never pass network settings,
// rules, scripts, provider URLs, file options or arbitrary headers to Mihomo.
func sanitizeNode(m M) M {
	typ := strField(m, "type")
	server := strField(m, "server")
	port, _ := m["port"].(int)
	if s := strField(m, "port"); s != "" {
		port, _ = strconv.Atoi(s)
	}
	if !validServer(server) || port <= 0 || port > 65535 {
		return nil
	}
	for _, k := range []string{"plugin", "dialer-proxy", "interface-name", "routing-mark", "private-key", "certificate", "proxy-providers", "smux", "ech-opts", "ip-version-override"} {
		if _, ok := m[k]; ok {
			return nil
		}
	}
	if x, ok := m["skip-cert-verify"]; ok && x != false {
		return nil
	}
	out := M{"type": typ, "server": server, "port": port, "udp": true}
	if m["udp"] == false {
		out["udp"] = false
	}
	switch typ {
	case "vless":
		if !uuidSyntax.MatchString(strField(m, "uuid")) || m["tls"] != true {
			return nil
		}
		out["uuid"] = m["uuid"]
		out["packet-encoding"] = "xudp"
		if flow := strField(m, "flow"); flow != "" {
			if flow != "xtls-rprx-vision" {
				return nil
			}
			out["flow"] = flow
		}
	case "ss", "trojan":
		pass := strField(m, "password")
		if pass == "" || len(pass) > 512 {
			return nil
		}
		out["password"] = pass
		if typ == "ss" {
			switch strField(m, "cipher") {
			case "aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
				out["cipher"] = m["cipher"]
				return out
			}
			return nil
		}
	default:
		return nil
	}
	if typ == "vless" {
		out["tls"] = true
	}
	sni := strField(m, "servername")
	if sni == "" {
		sni = strField(m, "sni")
	}
	if sni != "" {
		if !validServer(sni) {
			return nil
		}
		if typ == "trojan" {
			out["sni"] = sni
		} else {
			out["servername"] = sni
		}
	}
	if fp := strField(m, "client-fingerprint"); fp != "" {
		out["client-fingerprint"] = fp
	}
	if r, ok := m["reality-opts"].(M); ok {
		key := strField(r, "public-key")
		sid := strField(r, "short-id")
		if sni == "" || !keySyntax.MatchString(key) || !shortSyntax.MatchString(sid) || len(sid)%2 != 0 {
			return nil
		}
		if _, ok := out["client-fingerprint"]; !ok {
			out["client-fingerprint"] = "chrome"
		}
		out["reality-opts"] = M{"public-key": key, "short-id": sid}
	}
	netw := strField(m, "network")
	switch netw {
	case "", "tcp":
		netw = "tcp"
	case "grpc":
		o, _ := m["grpc-opts"].(M)
		out["grpc-opts"] = M{"grpc-service-name": strField(o, "grpc-service-name")}
	case "ws":
		o, _ := m["ws-opts"].(M)
		h, _ := o["headers"].(M)
		host := strField(h, "Host")
		opt := M{"path": strField(o, "path")}
		if host != "" {
			if !validServer(host) {
				return nil
			}
			opt["headers"] = M{"Host": host}
		}
		out["ws-opts"] = opt
	default:
		return nil
	}
	out["network"] = netw
	if len(encode(out)) > 4096 || strings.Contains(string(encode(out)), "\\r") || strings.Contains(string(encode(out)), "\\n") {
		return nil
	}
	return out
}

var uuidSyntax = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")
var shortSyntax = regexp.MustCompile("(?i)^[a-f0-9]{0,16}$")
var keySyntax = regexp.MustCompile("^[A-Za-z0-9_-]{43}=?$")

func parseSubscription(b []byte) parsedFeed {
	text := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	pf := parsedFeed{Format: "URI"}
	if v := baseDecode(text); v != "" {
		text = strings.TrimSpace(v)
		pf.Format = "Base64"
	}
	var items []M
	if strings.Contains(strings.SplitN(text, "\n", 2)[0], "://") && !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "proxies:") && !strings.HasPrefix(text, "#") {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				items = append(items, uriNode(line))
			}
		}
	} else {
		var y struct {
			Proxies []M `yaml:"proxies"`
		}
		must(!strings.HasPrefix(text, "<") && yaml.Unmarshal([]byte(text), &y) == nil, "unsupported")
		items = y.Proxies
		pf.Format = "Clash / Mihomo"
	}
	must(len(items) <= 512, "feedsize")
	seen := map[string]bool{}
	for _, m := range items {
		n := sanitizeNode(m)
		if n == nil {
			pf.Skipped++
			continue
		}
		label := strings.TrimSpace(strField(m, "name"))
		if !safeText(label, 80) {
			label = ""
		}
		cc := serverLocation(label)
		id := "N_" + sum(encode([]any{label, n["type"], n["server"], n["port"], n["network"], n["servername"], n["sni"], n["grpc-opts"], n["ws-opts"]}))[:16]
		if seen[id] {
			pf.Skipped++
			continue
		}
		seen[id] = true
		n["name"] = cc + "_" + id
		pf.Data.Proxies = append(pf.Data.Proxies, n)
		if label == "" {
			label = "VPN " + strconv.Itoa(len(pf.Data.Proxies))
		}
		pf.Labels = append(pf.Labels, sourceLabel{id, label})
	}
	must(len(pf.Data.Proxies) > 0, "unsupported")
	must(len(pf.Data.Proxies) <= 250, "feedsize")
	return pf
}

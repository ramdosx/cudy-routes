package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

// The public template is generated locally. All groups follow the device
// by default. Only an explicit choice bypasses VPN.
var services = map[string][]string{
	"K01": {"zoom.us", "zoom.com"}, "K02": {"spotify.com", "scdn.co"},
	"K03": {"slack.com", "slack-edge.com"}, "K04": {"dropbox.com", "dropboxapi.com"},
	"K05": {"wikipedia.org", "wikimedia.org"}, "K06": {"primevideo.com"}, "K07": {"signal.org"},
	"K08": {"apple.com", "icloud.com", "mzstatic.com"}, "K09": {"discord.com", "discord.gg", "discordapp.com"},
	"K10": {"telegram.org", "t.me", "telegram.me"}, "K11": {"whatsapp.com", "whatsapp.net"},
	"K12": {"google.com", "googleapis.com", "gstatic.com"}, "K13": {"microsoft.com", "live.com", "office.com"},
	"K14": {"youtube.com", "youtu.be", "googlevideo.com", "ytimg.com", "youtubei.googleapis.com"},
	"K15": {"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com"},
	"K16": {"claude.ai", "anthropic.com"}, "K17": {"github.com", "githubusercontent.com"},
	"K18": {"netflix.com", "nflxvideo.net"}, "K19": {"instagram.com", "cdninstagram.com"},
	"K20": {"tiktok.com", "tiktokcdn.com"},
}

func template(mac, ip string) (M, Prefs) {
	must(macRE.MatchString(mac) && localIP(ip), "device")
	groups := []any{
		M{"name": "AUTO", "type": "fallback", "use": []any{"HomeServers"}, "lazy": true, "interval": 1800, "url": "https://www.gstatic.com/generate_204"},
		M{"name": "SelectedVPN", "type": "select", "use": []any{"HomeServers"}, "filter": ""},
		M{"name": "RouteQualityProbe", "type": "select", "use": []any{"HomeServers"}, "hidden": true},
	}
	for _, name := range []string{"Travel", "Owner", "OwnerVPN"} {
		groups = append(groups, M{"name": name, "type": "select", "proxies": []any{"SelectedVPN", "AUTO"}, "use": []any{"HomeServers"}})
	}
	var rules []any
	// Specific services precede broad suffixes.
	for _, id := range []string{"K02", "K03", "K04", "K05", "K06", "K07", "K08", "K09", "K10", "K11", "K13", "K14", "K15", "K16", "K17", "K18", "K19", "K20", "K12", "K01"} {
		groups = append(groups, M{"name": id, "type": "select", "proxies": []any{"Owner"}})
		for _, host := range services[id] {
			rules = append(rules, "AND,((SRC-IP-CIDR,"+ip+"/32),(DOMAIN-SUFFIX,"+host+")),"+id)
		}
	}
	rules = append(rules, "SRC-IP-CIDR,"+ip+"/32,Owner", "MATCH,Travel")
	b := M{
		"profile": M{"store-selected": true, "store-fake-ip": true},
		"mode":    "rule", "log-level": "warning", "ipv6": false, "allow-lan": false, "bind-address": "127.0.0.1",
		"dns":             M{"enable": true, "enhanced-mode": "fake-ip", "ipv6": false, "listen": "127.0.0.1:1053", "fake-ip-range": "198.18.0.1/16", "nameserver": []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"}, "default-nameserver": []string{"1.1.1.1", "8.8.8.8"}, "fake-ip-filter": []string{"*.lan", "*.local", "localhost"}},
		"listeners":       []any{M{"name": "LocalCheck", "type": "mixed", "port": 17890, "listen": "127.0.0.1", "udp": false}, M{"name": "LocalQuality", "type": "http", "port": 17891, "listen": "127.0.0.1", "proxy": "RouteQualityProbe"}},
		"proxy-providers": M{"HomeServers": M{"type": "file", "path": "./providers/proxy/nodes.yaml", "interval": 0, "health-check": M{"enable": false}}},
		"proxy-groups":    groups, "rule-providers": M{}, "rules": rules,
	}
	d := Device{Mac: mac, IP: ip, Categories: true, Choice: "SelectedVPN", Personal: emptyRules()}
	return b, Prefs{DefaultRules: true, Shared: emptyRules(), Primary: mac, Devices: map[string]Device{mac: d}}
}
func firstRun(req Request) any {
	lock, e := os.OpenFile("/var/lock/travel-feed", os.O_CREATE|os.O_RDWR, 0600)
	must(e == nil, "lock")
	defer lock.Close()
	must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "lock")
	version := sum(append(read(root+"pending"), []byte(host+" "+lanPrefix.String())...))
	if req.Action == "list" {
		return M{"Setup": true, "Version": version}
	}
	must(req.Version == version, "stale")
	if req.Action == "discard" {
		loadPreview(req)
		os.Remove(previewPath)
		return M{"OK": true}
	}
	ip := os.Getenv("REMOTE_ADDR")
	var mac string
	for m, v := range dhcp() {
		if v == ip {
			must(mac == "", "address")
			mac = m
		}
	}
	must(macRE.MatchString(mac) && localIP(ip), "offline")
	in := req.Provider
	var tmp pendingProvider
	switch req.Action {
	case "preview":
		must(in.ID == "" && in.Mode == "clean", "provider")
		b, p := template(mac, ip)
		tmp = startPreview(req, Catalog{}, providerState{Base: b, Plan: p, Travel: "SelectedVPN"}, Snapshot{})
		_, summary := previewPlan(in, Catalog{}, tmp)
		return summary
	case "activate":
		must(req.Confirm && in.Mode == "clean", "confirm")
		tmp = loadPreview(req)
	default:
		panic("setup")
	}
	next, pr := previewPlan(in, Catalog{}, tmp)
	must(next.Plan.Primary == mac && next.Plan.Devices[mac].IP == ip && pr.Main == in.Main, "stale")
	doc := validateProvider(next)
	checkOutbound(next)
	next.Plan.Hash = sum(encode(doc))
	res := reservations()
	must(res[mac] == "" || res[mac] == ip, "reservation")
	for m, v := range res {
		must(m == mac || v != ip, "reservation")
	}
	must(strings.TrimSpace(string(get("/sbin/uci", "changes"))) == "" && uci("nikki.config.enabled") == "0", "conflict")
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE, syscall.SIGTERM)
	reserved, started, finished := false, false, false
	var generated []string
	defer func() {
		if finished {
			return
		}
		restored := true
		if started {
			_, restored = cmd(22, "/usr/libexec/cudy-routes/disable")
		}
		if reserved {
			_, ok := cmd(5, "/bin/ubus", "call", "supacudy", "reservation_delete", string(encode(M{"mac": mac})))
			restored = restored && ok
		}
		if !restored {
			panic("rollback")
		}
		for _, f := range generated {
			os.Remove(f)
		}
	}()
	source := next.Entry
	files := map[string][]byte{
		root + "lan":       []byte(host + " " + lanPrefix.String() + "\n"),
		root + "base.json": encode(next.Base), config: encode(next.Plan), profile: encode(doc), labelPath: encode(next.Content.Labels), feedPath: encode(next.Content.Data), providerFile(source.ID): encode(next),
		catalogPath: encode(Catalog{source.ID, []ProviderEntry{source}}), firewall: guard(next.Plan),
		tripGuard: append(read("/usr/libexec/cudy-routes/guard.nft"), []byte(fmt.Sprintf("\nchain travel_reservation {\n type filter hook prerouting priority -152; policy accept;\n iifname \"br-lan\" ip saddr %s ether saddr != %s counter drop\n}\n", ip, mac))...),
	}
	for path, raw := range files {
		_, e := os.Stat(path)
		must(os.IsNotExist(e), "conflict")
		must(write(path, raw), "storage")
		generated = append(generated, path)
	}
	if res[mac] == "" {
		var addr Address
		ubus("reservation_set", M{"mac": mac, "ip": ip}, &addr)
		reserved = true
		must(reservations()[mac] == ip, "reservation")
	}
	started = true
	_, ok := cmd(32, "/usr/libexec/cudy-routes/enable")
	must(ok, "setup")
	secret = uci("nikki.mixin.api_secret")
	must(profileOK(next.Plan), "setup")
	verifyProfiles(doc)
	ensureNodes(next)
	must(chooseAll(next) && applied(next.Plan), "verify")
	must(os.Remove(root+"pending") == nil, "storage")
	finished = true
	os.Remove(previewPath)
	markStatus(feedStatus, "refreshed")
	return M{"Installed": true}
}

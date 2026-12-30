package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"syscall"
	"time"
)

func validateFeed(data feed) {
	dir, e := os.MkdirTemp("/tmp", "routes-feed-*")
	must(e == nil, "storage")
	defer os.RemoveAll(dir)
	// Explicit proxies require Mihomo to parse every node in the candidate.
	test := M{"proxies": data.Proxies, "rules": []string{"MATCH,REJECT"}, "mode": "rule"}
	must(write(dir+"/config.yaml", encode(test)), "storage")
	_, ok := cmd(7, "/usr/bin/mihomo", "-t", "-d", dir)
	must(ok, "badfeed")
}
func validateProvider(v providerState) M {
	nodes := v.options()
	choices := []string{"SelectedVPN", "AUTO"}
	allowed := map[string]bool{"SelectedVPN": true, "AUTO": true}
	for _, n := range nodes {
		allowed[n.ID] = true
		allowed["LOC_"+n.ID[:2]] = true
		choices = append(choices, n.ID, "LOC_"+n.ID[:2])
	}
	must(allowed[v.mainNode()] && nodeRE.MatchString(v.mainNode()) && allowed[v.Travel], "missingnode")
	ss := Snapshot{Choices: choices, Categories: categories(v.Base)}
	validate(Device{}, &v.Plan.Shared, ss)
	for _, d := range v.Plan.Devices {
		validate(d, nil, ss)
	}
	for _, g := range ss.Categories {
		must(g.Via == "DEVICE" || g.Via == "DIRECT" || g.Via == "REJECT" || allowed[g.Via], "missingnode")
	}
	doc := compile(v.Base, v.Plan)
	validateStaged(doc, v.Content.Data)
	return doc
}
func validateStaged(doc M, data feed) {
	var copy M
	decode(encode(doc), &copy)
	f, e := os.CreateTemp(filepath.Dir(feedPath), ".stage-*.yaml")
	must(e == nil, "storage")
	defer os.Remove(f.Name())
	_, e = f.Write(encode(data))
	must(f.Close() == nil && e == nil, "storage")
	copy["proxy-providers"].(M)["HomeServers"].(M)["path"] = "./providers/proxy/" + filepath.Base(f.Name())
	validateProfile(copy)
}

// Test the chosen outbound in isolation. No LAN listener, user-supplied
// configuration, DNS overrides or API. Stop this process before applying.
func checkOutbound(v providerState) {
	primary := v.mainNode()
	var server M
	for _, n := range v.Content.Data.Proxies {
		if strField(n, "name") == primary {
			server = n
			break
		}
	}
	must(server != nil, "missingnode")
	dir, e := os.MkdirTemp("/tmp", "routes-test-*")
	must(e == nil, "storage")
	defer os.RemoveAll(dir)
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	must(e == nil, "probe")
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	conf := M{"port": port, "bind-address": "127.0.0.1", "allow-lan": false, "ipv6": false, "mode": "rule", "log-level": "silent", "proxies": []M{server}, "rules": []string{"MATCH," + primary}}
	must(write(dir+"/config.yaml", encode(conf)), "storage")
	proc := exec.Command("/usr/bin/mihomo", "-d", dir)
	proc.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=" + dir, "GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
	protectChild(proc)
	must(proc.Start() == nil, "probe")
	defer func() { proc.Process.Kill(); proc.Wait() }()
	addr := "127.0.0.1:" + strconv.Itoa(port)
	for i := 0; i < 35; i++ {
		conn, e := net.DialTimeout("tcp4", addr, 80*time.Millisecond)
		if e == nil {
			conn.Close()
			break
		}
		time.Sleep(60 * time.Millisecond)
	}
	tr := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: addr}), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	cl := http.Client{Transport: tr, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := cl.Get("https://www.gstatic.com/generate_204")
	must(e == nil, "checkvpn")
	defer res.Body.Close()
	must(res.StatusCode == 204, "checkvpn")
}
func chooseAll(v providerState) bool {
	live := proxyList()
	for _, d := range v.Plan.Devices {
		for _, key := range choices(d, v.Plan.Primary) {
			if live[key].Now != d.Choice && !set(key, d.Choice) {
				return false
			}
		}
	}
	return live["Travel"].Now == v.Travel || set("Travel", v.Travel)
}
func ensureNodes(v providerState) {
	var state struct{ Proxies []Proxy }
	api("/providers/proxies/HomeServers", &state)
	got := map[string]bool{}
	for _, n := range state.Proxies {
		got[n.Name] = true
	}
	must(len(got) == len(v.Content.Data.Proxies), "badfeed")
	for _, n := range v.options() {
		must(got[n.ID], "badfeed")
	}
}
func markStatus(path, status string) {
	stamp := time.Now().UTC().Format("2006-01-02 15:04:05")
	write(path, []byte(stamp+" "+status+"\n"))
}
func restoreSelections(old providerState) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return refreshEngine() && chooseAll(old)
}
func activateProvider(old, next providerState, c Catalog) {
	must(profileOK(old.Plan), "conflict")
	before := read(profile)
	raw := read(runtimeFile)
	previous := read(config)
	var current, rt M
	decode(before, &current)
	verifyProfiles(current)
	decode(get("/usr/bin/yq", "-o=json", ".", runtimeFile), &rt)
	for _, k := range []string{"rules", "proxy-groups", "rule-providers", "proxy-providers"} {
		must(reflect.DeepEqual(current[k], rt[k]), "conflict")
	}
	directChanged := false
	res := reservations()
	for m, d := range next.Plan.Devices {
		must(res[m] == d.IP && old.Plan.Devices[m].IP == d.IP, "reservation")
		if d.Direct != old.Plan.Devices[m].Direct {
			directChanged = true
		}
	}
	doc := validateProvider(next)
	for _, k := range []string{"rules", "proxy-groups", "rule-providers"} {
		rt[k] = doc[k]
	}
	validateStaged(rt, next.Content.Data)
	checkOutbound(next)
	must(bytes.Equal(raw, read(runtimeFile)) && bytes.Equal(previous, read(config)) && profileOK(old.Plan), "conflict")
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE, syscall.SIGTERM)
	c.Active = next.Entry.ID
	next.Plan.Hash = sum(encode(doc))
	type change struct {
		path string
		raw  []byte
	}
	var commits []change
	if next.Entry.ID != old.Entry.ID {
		commits = append(commits, change{providerFile(old.Entry.ID), encode(old)})
	}
	commits = append(commits, change{providerFile(next.Entry.ID), encode(next)}, change{root + "base.json", encode(next.Base)}, change{labelPath, encode(next.Content.Labels)}, change{feedPath, encode(next.Content.Data)}, change{profile, encode(doc)}, change{runtimeFile, encode(rt)}, change{config, encode(next.Plan)})
	var undo []change
	var undoAccess func() bool
	done, reloaded := false, false
	defer func() {
		if done {
			return
		}
		good := true
		if undoAccess != nil && !undoAccess() {
			good = false
		}
		for i := len(undo) - 1; i >= 0; i-- {
			ch := undo[i]
			if ch.raw == nil {
				if os.Remove(ch.path) != nil {
					good = false
				}
			} else if !write(ch.path, ch.raw) {
				good = false
			}
		}
		if reloaded && !restoreSelections(old) {
			good = false
		}
		if !good {
			panic("rollback")
		}
	}()
	for _, op := range commits {
		saved, e := os.ReadFile(op.path)
		must(e == nil || os.IsNotExist(e), "storage")
		if bytes.Equal(saved, op.raw) {
			continue
		}
		must(write(op.path, op.raw), "storage")
		undo = append(undo, change{op.path, saved})
	}
	reloaded = true
	must(refreshEngine(), "reload")
	time.Sleep(180 * time.Millisecond)
	verifyProfiles(doc)
	ensureNodes(next)
	must(chooseAll(next), "switch")
	if directChanged {
		undoAccess = toggleDirect(next.Plan, false)
	}
	must(applied(next.Plan), "guard")
	must(write(catalogPath, encode(c)), "storage")
	done = true
	markStatus(feedStatus, "refreshed")
	if next.Entry.ID != old.Entry.ID {
		markStatus(rulesStatus, "cached")
	}
}
func refreshProvider() {
	defer func() {
		if v := recover(); v != nil {
			status := "rejected-kept-current"
			if v == "missingnode" {
				status = "review"
			} else if v == "rollback" {
				status = "restore-needs-attention"
			}
			markStatus(feedStatus, status)
			fmt.Println(status)
			os.Exit(1)
		}
	}()
	must(os.Geteuid() == 0, "cli")
	st, e := os.Stat("/var/lock/travel-feed")
	must(e == nil, "lock")
	fd, e := os.Stat("/proc/self/fd/9")
	must(e == nil && os.SameFile(st, fd) && syscall.Flock(9, syscall.LOCK_EX|syscall.LOCK_NB) == nil, "lock")
	c := catalog()
	if info, e := os.Stat(previewPath); e == nil && time.Since(info.ModTime()) >= 10*time.Minute {
		os.Remove(previewPath)
	}

	secret = uci("nikki.mixin.api_secret")
	p := stateData()
	must(profileOK(p), "conflict")
	var base M
	decode(read(root+"base.json"), &base)
	s := snapshot(p, base)
	old := capture(p, base, s, c)
	candidate := old
	candidate.Content = parseSubscription(fetchSubscription(old.Link))
	must(candidate.Content.Skipped == 0 || candidate.Content.Skipped <= old.Content.Skipped, "missingnode")
	if bytes.Equal(encode(candidate.Content), encode(old.Content)) {
		markStatus(feedStatus, "unchanged")
		return
	}
	// Never change a user's explicit endpoint, allowed region or mode in cron.
	must(len(candidate.Content.Data.Proxies)*2 >= len(old.Content.Data.Proxies), "missingnode")
	validateFeed(candidate.Content.Data)
	next, _ := remapProvider(candidate, "update", old.mainNode(), nil, true)
	activateProvider(old, next, c)
}

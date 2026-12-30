package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
)

func readLabels() (map[string]string, map[string]int) {
	titles := map[string]string{}
	order := map[string]int{}
	for _, name := range []string{"labels.json"} {
		file, err := os.ReadFile(root + name)
		if err != nil {
			continue
		}
		var items []struct{ Name, Label string }
		if json.Unmarshal(file, &items) != nil {
			continue
		}
		for idx, el := range items {
			if !nodeKey.MatchString(el.Name) || !utf8.ValidString(el.Label) || utf8.RuneCountInString(el.Label) > 90 || strings.ContainsAny(el.Label, "<>@?=\n\r") || strings.Contains(el.Label, "://") {
				continue
			}
			titles[el.Name] = el.Label
			order[el.Name] = idx + 1
		}
	}
	return titles, order
}
func pingBatch(names []string) any {
	must(len(names) > 0 && len(names) <= 5, "choice")
	seen := map[string]bool{}
	for _, name := range names {
		must(nodeRE.MatchString(name) && !seen[name], "choice")
		seen[name] = true
	}
	f, err := os.OpenFile("/var/lock/routes-ping", os.O_CREATE|os.O_RDWR, 0600)
	must(err == nil, "lock")
	defer f.Close()
	must(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil, "lock")
	// One batch at a time, limited concurrency. All targets come from the installed provider.
	delays := make([]int, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			var item struct{ Delay int }
			r, ok := request("GET", "/providers/proxies/HomeServers/"+name+"/healthcheck?timeout=4800&url=https%3A%2F%2Fwww.gstatic.com%2Fgenerate_204", nil)
			if ok && json.Unmarshal(r, &item) == nil && item.Delay > 0 {
				delays[i] = item.Delay
			}
		}(i, name)
	}
	wg.Wait()
	return M{"Delays": delays}
}

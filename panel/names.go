package main

import (
	"os"
	"strings"
	"unicode"
)

// Only clients without an individual route need an extra record.
// Their last known IP is for display only, never for routing or reservations.
const namesPath = root + "names.json"

func knownNames() map[string]Address {
	names := map[string]Address{}
	raw, e := os.ReadFile(namesPath)
	if os.IsNotExist(e) {
		return names
	}
	must(e == nil, "storage")
	decode(raw, &names)
	must(names != nil, "storage")
	return names
}
func renameDevice(p Prefs, s Snapshot, d Device) {
	normal(&d)
	must(macRE.MatchString(d.Mac) && localIP(d.IP), "device")
	must(d.Name != "" && len([]rune(d.Name)) <= 44 && strings.IndexFunc(d.Name, unicode.IsControl) < 0, "invalid")
	if prev, exists := p.Devices[d.Mac]; exists {
		must(prev.IP == d.IP, "address")
		if prev.Name == d.Name {
			return
		}
		prev.Name = d.Name
		p.Devices[d.Mac] = prev
		must(write(config, encode(p)), "storage")
		return
	}
	old, was := s.Names[d.Mac]
	ok := was && old.IP == d.IP
	for _, c := range s.Clients {
		if c.Mac == d.Mac {
			ok = c.IP == d.IP && !c.Blocked
			break
		}
	}
	must(ok, "offline")
	must(was || len(s.Names) < 512, "capacity")
	next := Address{Mac: d.Mac, Name: d.Name, IP: d.IP}
	if next == old {
		return
	}
	s.Names[d.Mac] = next
	must(write(namesPath, encode(s.Names)), "storage")
}

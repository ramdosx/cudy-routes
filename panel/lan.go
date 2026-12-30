package main

import (
	"encoding/binary"
	"net/netip"
	"os"
	"strings"
)

var host string
var lanPrefix netip.Prefix
var broadcast netip.Addr

func useLAN(address string, bits int) {
	ip, err := netip.ParseAddr(address)
	must(err == nil && ip.Is4() && ip.IsPrivate() && bits >= 8 && bits <= 30, "lan")
	network := netip.PrefixFrom(ip, bits).Masked()
	raw := network.Addr().As4()
	last := binary.BigEndian.Uint32(raw[:]) | (^uint32(0) >> bits)
	binary.BigEndian.PutUint32(raw[:], last)
	bcast := netip.AddrFrom4(raw)
	must(network.Addr().IsPrivate() && bcast.IsPrivate() && ip != network.Addr() && ip != bcast, "lan")
	host, lanPrefix, broadcast = ip.String(), network, bcast
}
func readLAN() {
	var info struct {
		Up        bool
		Device    string `json:"l3_device"`
		Addresses []struct {
			Address string
			Mask    int
		} `json:"ipv4-address"`
	}
	decode(get("/bin/ubus", "call", "network.interface.lan", "status"), &info)
	must(info.Up && info.Device == "br-lan" && len(info.Addresses) == 1, "lan")
	useLAN(info.Addresses[0].Address, info.Addresses[0].Mask)
	// Never silently reuse a rule set compiled for a different LAN.
	prior, e := os.ReadFile(root + "lan")
	if os.IsNotExist(e) {
		_, e = os.Stat(root + "pending")
		must(e == nil, "lan")
		return
	}
	must(e == nil && strings.TrimSpace(string(prior)) == host+" "+lanPrefix.String(), "lanchange")
}
func localIP(ip string) bool {
	a, e := netip.ParseAddr(ip)
	return e == nil && a.Is4() && lanPrefix.Contains(a) && a != lanPrefix.Addr() && a != broadcast && a.String() != host
}
func validOrigin(h, origin string) bool {
	return (h == host || h == host+":443") && origin == "https://"+host
}

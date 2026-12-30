package main

// Only individual destinations are accepted.
import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var keywordOK = regexp.MustCompile("^[a-z0-9_.-]+$")
var suffixOK = regexp.MustCompile(`^[a-z0-9_][a-z0-9_-]{0,62}$`)
var nodeKey = regexp.MustCompile(`^N_[0-9a-f]{16}$`)

func term(s string) string {
	if len(s) == 0 || len(s) > 255 || strings.ToLower(s) != s {
		return ""
	}
	if strings.HasPrefix(s, ":") {
		num, err := strconv.ParseUint(s[1:], 10, 16)
		if err == nil && num > 0 && strconv.Itoa(int(num)) == s[1:] {
			return "DST-PORT," + s[1:]
		}
		return ""
	}
	if a, err := netip.ParseAddr(s); err == nil && a.Is4() {
		return "IP-CIDR," + a.String() + "/32"
	}
	if netw, err := netip.ParsePrefix(s); err == nil && netw.Addr().Is4() && netw.Bits() != 0 && netw == netw.Masked() {
		return "IP-CIDR," + netw.String()
	}
	k := "DOMAIN,"
	switch {
	case strings.HasPrefix(s, "+."):
		k = "DOMAIN-SUFFIX,"
		s = s[2:]
	case strings.HasPrefix(s, "."):
		k = "DOMAIN-SUFFIX,."
		s = s[1:]
	case strings.HasPrefix(s, "~"):
		k = "DOMAIN-KEYWORD,"
		s = s[1:]
		if len(s) >= 2 && len(s) <= 128 && keywordOK.MatchString(s) {
			return k + s
		}
		return ""
	}
	if len(s) > 253 || len(s) < 2 || strings.Trim(s, "0123456789.") == "" {
		return ""
	}
	for _, p := range strings.Split(s, ".") {
		if !suffixOK.MatchString(p) || strings.HasSuffix(p, "-") {
			return ""
		}
	}
	if k == "DOMAIN-SUFFIX,." {
		return "AND,((DOMAIN-SUFFIX," + s + "),(NOT,((DOMAIN," + s + "))))"
	}
	return k + s
}

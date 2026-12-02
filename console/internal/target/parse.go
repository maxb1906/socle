package target

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// MaxRange borne une plage d'adresses (une plage /24 au plus).
const MaxRange = 256

var reHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,62})(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}))*$`)

// ParseList lit des cibles : « local », noms (NetBIOS ou DNS), adresses IP,
// plages « 10.0.0.10-20 » ou « 10.0.0.10-10.0.0.20 », préfixes /24 à /32.
// Les doublons sont retirés.
func ParseList(items []string, source string) ([]Target, error) {
	var out []Target
	seen := map[string]bool{}
	add := func(t Target) {
		k := strings.ToLower(t.Host)
		if t.Local {
			k = "\x00local"
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	for _, raw := range items {
		for _, it := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' }) {
			ts, err := Parse(it, source)
			if err != nil {
				return nil, err
			}
			for _, t := range ts {
				add(t)
			}
		}
	}
	return out, nil
}

// Parse lit une cible (ou une plage).
func Parse(s, source string) ([]Target, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if IsLocal(s) {
		return []Target{Local()}, nil
	}
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil || !p.Addr().Is4() || p.Bits() < 24 {
			return nil, fmt.Errorf("%q: prefix /24 to /32 expected", s)
		}
		var out []Target
		for a := p.Masked().Addr(); p.Contains(a); a = a.Next() {
			if p.Bits() < 31 && (a == p.Masked().Addr() || !p.Contains(a.Next())) {
				continue // adresses de réseau et de diffusion
			}
			out = append(out, ip(a, source))
		}
		return out, nil
	}
	if i := strings.IndexByte(s, '-'); i > 0 {
		if start, err := netip.ParseAddr(s[:i]); err == nil && start.Is4() {
			endS := s[i+1:]
			var end netip.Addr
			if n, err := strconv.Atoi(endS); err == nil && n >= 0 && n <= 255 {
				b := start.As4()
				b[3] = byte(n)
				end = netip.AddrFrom4(b)
			} else if end, err = netip.ParseAddr(endS); err != nil || !end.Is4() {
				return nil, fmt.Errorf("%q: invalid range", s)
			}
			if end.Less(start) {
				return nil, fmt.Errorf("%q: invalid range", s)
			}
			var out []Target
			for a := start; ; a = a.Next() {
				out = append(out, ip(a, source))
				if len(out) > MaxRange {
					return nil, fmt.Errorf("%q: more than %d addresses", s, MaxRange)
				}
				if a == end {
					break
				}
			}
			return out, nil
		}
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return []Target{ip(a, source)}, nil
	}
	if !reHost.MatchString(s) || len(s) > 253 {
		return nil, fmt.Errorf("%q: invalid host name", s)
	}
	name := s
	if i := strings.IndexByte(s, '.'); i > 0 {
		name = s[:i]
	}
	return []Target{{Name: strings.ToUpper(name), Host: s, Source: source}}, nil
}

func ip(a netip.Addr, source string) Target {
	return Target{Name: a.String(), Host: a.String(), Source: source}
}

// Package discovery regroupe la découverte réseau partagée (Presse, Arpent) :
// plages explicites, sonde TCP à débit limité, ARP, mDNS/DNS-SD,
// WS-Discovery, SNMP v1/v2c/v3 et base OUI.
//
// Garde-fous (cadrage §7) : plage toujours explicite, plafond d'adresses,
// débit limité, aucune tentative d'identifiants autres que ceux configurés.
package discovery

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// MaxTargets plafonne le nombre d'adresses d'un balayage (≈ un /20).
const MaxTargets = 4096

// ParseTargets interprète une liste séparée par virgules/espaces :
// "10.0.0.5", "10.0.0.0/24", "10.0.0.10-40", "10.0.0.10-10.0.1.20", "nom-hôte".
// Pour un CIDR, les adresses réseau et diffusion sont exclues (sauf /31, /32).
func ParseTargets(spec string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	add := func(s string) error {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
			if len(out) > MaxTargets {
				return fmt.Errorf("plage trop large (> %d adresses) : restreindre la plage", MaxTargets)
			}
		}
		return nil
	}
	for _, tok := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' || r == '\t' }) {
		switch {
		case strings.Contains(tok, "/"):
			_, n, err := net.ParseCIDR(tok)
			if err != nil {
				return nil, fmt.Errorf("plage invalide %q", tok)
			}
			if n.IP.To4() == nil {
				return nil, fmt.Errorf("IPv6 non pris en charge pour le balayage : %q", tok)
			}
			ones, bits := n.Mask.Size()
			if bits-ones > 12 {
				return nil, fmt.Errorf("plage trop large %q (/%d minimum : /20)", tok, ones)
			}
			start := binary.BigEndian.Uint32(n.IP.To4())
			size := uint32(1) << uint(bits-ones)
			first, last := start, start+size-1
			if size > 2 {
				first, last = start+1, start+size-2
			}
			for v := first; v <= last; v++ {
				if err := add(u32ToIP(v)); err != nil {
					return nil, err
				}
			}
		case strings.Contains(tok, "-") && net.ParseIP(strings.SplitN(tok, "-", 2)[0]) != nil:
			a, b, _ := strings.Cut(tok, "-")
			ip := net.ParseIP(a).To4()
			if ip == nil {
				return nil, fmt.Errorf("début de plage invalide %q", tok)
			}
			s := binary.BigEndian.Uint32(ip)
			var e uint32
			if n, err := strconv.Atoi(b); err == nil && n >= 0 && n <= 255 {
				e = s&^0xff | uint32(n)
			} else if ip2 := net.ParseIP(b).To4(); ip2 != nil {
				e = binary.BigEndian.Uint32(ip2)
			} else {
				return nil, fmt.Errorf("fin de plage invalide %q", tok)
			}
			if e < s {
				return nil, fmt.Errorf("plage inversée %q", tok)
			}
			if e-s >= MaxTargets {
				return nil, fmt.Errorf("plage trop large %q", tok)
			}
			for v := s; v <= e; v++ {
				if err := add(u32ToIP(v)); err != nil {
					return nil, err
				}
			}
		default:
			if err := add(tok); err != nil {
				return nil, err
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("aucune cible")
	}
	return out, nil
}

func u32ToIP(v uint32) string {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return net.IP(b[:]).String()
}

// LocalSubnet est un réseau IPv4 local proposé (jamais balayé sans accord).
type LocalSubnet struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
	CIDR      string `json:"cidr"`
}

// LocalSubnets liste les réseaux IPv4 des interfaces actives (hors boucle locale),
// ramenés à /24 au plus large pour une proposition raisonnable.
func LocalSubnets() []LocalSubnet {
	var out []LocalSubnet
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			ones, _ := ipn.Mask.Size()
			if ones < 24 {
				ones = 24
			}
			m := net.CIDRMask(ones, 32)
			n := &net.IPNet{IP: ipn.IP.Mask(m), Mask: m}
			out = append(out, LocalSubnet{Interface: i.Name, Address: ipn.IP.String(), CIDR: n.String()})
		}
	}
	return out
}

// Limiter est un limiteur de débit simple (jetons à intervalle fixe).
type Limiter struct {
	t *time.Ticker
}

// NewLimiter crée un limiteur à perSecond opérations par seconde (0 = illimité).
func NewLimiter(perSecond int) *Limiter {
	if perSecond <= 0 {
		return &Limiter{}
	}
	return &Limiter{t: time.NewTicker(time.Second / time.Duration(perSecond))}
}

// Wait attend le prochain jeton.
func (l *Limiter) Wait(ctx context.Context) error {
	if l.t == nil {
		return ctx.Err()
	}
	select {
	case <-l.t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stop libère le limiteur.
func (l *Limiter) Stop() {
	if l.t != nil {
		l.t.Stop()
	}
}

// Profile règle l'intensité d'un balayage.
type Profile struct {
	Rate        int           `json:"rate"`        // sondes par seconde
	Concurrency int           `json:"concurrency"` // sondes simultanées
	Timeout     time.Duration `json:"timeout"`
}

// Profils prédéfinis : « discret » pour les réseaux surveillés par un EDR/IDS.
var (
	ProfileNormal   = Profile{Rate: 200, Concurrency: 64, Timeout: 800 * time.Millisecond}
	ProfileDiscreet = Profile{Rate: 10, Concurrency: 4, Timeout: 1500 * time.Millisecond}
)

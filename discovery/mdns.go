package discovery

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Services DNS-SD des imprimantes.
var PrinterServices = []string{"_ipp._tcp.local.", "_ipps._tcp.local.", "_pdl-datastream._tcp.local.", "_printer._tcp.local.", "_uscan._tcp.local."}

// MDNSService est une instance de service découverte.
type MDNSService struct {
	Instance string            `json:"instance"`
	Service  string            `json:"service"`
	Host     string            `json:"host"`
	Port     int               `json:"port"`
	IPs      []string          `json:"ips"`
	TXT      map[string]string `json:"txt,omitempty"`
}

type mdnsAcc struct {
	ptr  map[string]string // instance → service
	srv  map[string][2]any // instance → host, port
	txt  map[string]map[string]string
	addr map[string][]string // host → IPs
}

func newAcc() *mdnsAcc {
	return &mdnsAcc{ptr: map[string]string{}, srv: map[string][2]any{}, txt: map[string]map[string]string{}, addr: map[string][]string{}}
}

// BuildMDNSQuery construit une requête PTR pour les services (réponse unicast
// « legacy » : le paquet part d'un port éphémère, pas besoin du port 5353).
func BuildMDNSQuery(services []string) ([]byte, error) {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	for _, s := range services {
		n, err := dnsmessage.NewName(s)
		if err != nil {
			return nil, err
		}
		if err := b.Question(dnsmessage.Question{Name: n, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}); err != nil {
			return nil, err
		}
	}
	return b.Finish()
}

func (a *mdnsAcc) parse(msg []byte, src string) {
	var p dnsmessage.Parser
	if _, err := p.Start(msg); err != nil {
		return
	}
	_ = p.SkipAllQuestions()
	for {
		h, err := p.AnswerHeader()
		if err != nil {
			// passer aux sections suivantes
			if errors.Is(err, dnsmessage.ErrSectionDone) {
				break
			}
			return
		}
		a.record(&p, h)
	}
	_ = p.SkipAllAuthorities()
	for {
		h, err := p.AdditionalHeader()
		if err != nil {
			break
		}
		a.record2(&p, h)
	}
	_ = src
}

func (a *mdnsAcc) record(p *dnsmessage.Parser, h dnsmessage.ResourceHeader) {
	name := strings.ToLower(h.Name.String())
	switch h.Type {
	case dnsmessage.TypePTR:
		r, err := p.PTRResource()
		if err == nil {
			a.ptr[r.PTR.String()] = name
		}
	case dnsmessage.TypeSRV:
		r, err := p.SRVResource()
		if err == nil {
			a.srv[h.Name.String()] = [2]any{r.Target.String(), int(r.Port)}
		}
	case dnsmessage.TypeTXT:
		r, err := p.TXTResource()
		if err == nil {
			m := map[string]string{}
			for _, kv := range r.TXT {
				k, v, _ := strings.Cut(kv, "=")
				if k != "" {
					m[strings.ToLower(k)] = v
				}
			}
			a.txt[h.Name.String()] = m
		}
	case dnsmessage.TypeA:
		r, err := p.AResource()
		if err == nil {
			ip := net.IP(r.A[:]).String()
			a.addr[name] = appendUniq(a.addr[name], ip)
		}
	default:
		_ = p.SkipAnswer()
	}
}

func (a *mdnsAcc) record2(p *dnsmessage.Parser, h dnsmessage.ResourceHeader) {
	name := strings.ToLower(h.Name.String())
	switch h.Type {
	case dnsmessage.TypeSRV:
		if r, err := p.SRVResource(); err == nil {
			a.srv[h.Name.String()] = [2]any{r.Target.String(), int(r.Port)}
		}
	case dnsmessage.TypeTXT:
		if r, err := p.TXTResource(); err == nil {
			m := map[string]string{}
			for _, kv := range r.TXT {
				k, v, _ := strings.Cut(kv, "=")
				if k != "" {
					m[strings.ToLower(k)] = v
				}
			}
			a.txt[h.Name.String()] = m
		}
	case dnsmessage.TypeA:
		if r, err := p.AResource(); err == nil {
			a.addr[name] = appendUniq(a.addr[name], net.IP(r.A[:]).String())
		}
	case dnsmessage.TypePTR:
		if r, err := p.PTRResource(); err == nil {
			a.ptr[r.PTR.String()] = name
		}
	default:
		_ = p.SkipAdditional()
	}
}

func appendUniq(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func (a *mdnsAcc) results() []MDNSService {
	var out []MDNSService
	for inst, svc := range a.ptr {
		s := MDNSService{Instance: strings.TrimSuffix(strings.TrimSuffix(inst, svc), "."), Service: svc, TXT: a.txt[inst]}
		if s.Instance == "" {
			s.Instance = inst
		}
		if hp, ok := a.srv[inst]; ok {
			s.Host, s.Port = hp[0].(string), hp[1].(int)
			s.IPs = a.addr[strings.ToLower(s.Host)]
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Instance+out[i].Service < out[j].Instance+out[j].Service })
	return out
}

// BrowseMDNS interroge le réseau local pendant wait et renvoie les services.
func BrowseMDNS(ctx context.Context, services []string, wait time.Duration) ([]MDNSService, error) {
	q, err := BuildMDNSQuery(services)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	dst := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	acc := newAcc()
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	for i := 0; i < 2; i++ { // deux envois espacés (pertes UDP)
		if _, err := conn.WriteToUDP(q, dst); err != nil {
			return nil, err
		}
		end := time.Now().Add(wait / 2)
		if end.After(deadline) {
			end = deadline
		}
		_ = conn.SetReadDeadline(end)
		buf := make([]byte, 9000)
		for {
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				break
			}
			acc.parse(buf[:n], src.IP.String())
		}
		if ctx.Err() != nil {
			break
		}
	}
	return acc.results(), nil
}

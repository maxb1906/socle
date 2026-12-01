// Package testbench fournit des bancs de test en Go natif, utilisables par
// `go test` sans dépendance système : agent SNMP rejouant des
// enregistrements au format .snmprec de snmpsim, écouteur TCP 9100 (flux
// bruts PCL/PS/PJL) et serveur LPD (RFC 1179). Le serveur IPP du banc est
// dans presse/internal/ipp (il réutilise le codec IPP de Presse).
package testbench

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gosnmp/gosnmp"
)

// SNMPRecord est une variable d'un enregistrement .snmprec.
type SNMPRecord struct {
	OID   string
	Type  gosnmp.Asn1BER
	Value any
	key   []int
}

// LoadSNMPRec lit un fichier .snmprec (« OID|TYPE|VALEUR », TYPE suivi de
// « x » si la valeur est en hexadécimal).
func LoadSNMPRec(path string) ([]SNMPRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ParseSNMPRec(f)
}

// ParseSNMPRec décode un flux .snmprec.
func ParseSNMPRec(r io.Reader) ([]SNMPRecord, error) {
	var out []SNMPRecord
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	ln := 0
	for sc.Scan() {
		ln++
		l := strings.TrimRight(sc.Text(), "\r")
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		parts := strings.SplitN(l, "|", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("ligne %d : format invalide", ln)
		}
		oid, typ, val := strings.TrimPrefix(parts[0], "."), parts[1], parts[2]
		isHex := strings.HasSuffix(typ, "x")
		tag, err := strconv.Atoi(strings.TrimSuffix(typ, "x"))
		if err != nil {
			return nil, fmt.Errorf("ligne %d : type %q", ln, typ)
		}
		raw := []byte(val)
		if isHex {
			if raw, err = hex.DecodeString(val); err != nil {
				return nil, fmt.Errorf("ligne %d : hex : %w", ln, err)
			}
		}
		rec := SNMPRecord{OID: oid, Type: gosnmp.Asn1BER(tag)}
		num := func() (uint64, error) { return strconv.ParseUint(string(raw), 10, 64) }
		switch rec.Type {
		case gosnmp.Integer:
			n, err := strconv.Atoi(string(raw))
			if err != nil {
				return nil, fmt.Errorf("ligne %d : entier %q", ln, val)
			}
			rec.Value = n
		case gosnmp.OctetString, gosnmp.Opaque:
			rec.Value = raw
		case gosnmp.ObjectIdentifier:
			rec.Value = "." + strings.TrimPrefix(string(raw), ".")
		case gosnmp.IPAddress:
			if len(raw) == 4 && isHex {
				rec.Value = net.IP(raw).String()
			} else {
				rec.Value = string(raw)
			}
		case gosnmp.Counter32, gosnmp.Gauge32, gosnmp.TimeTicks:
			n, err := num()
			if err != nil {
				return nil, fmt.Errorf("ligne %d : %w", ln, err)
			}
			rec.Value = uint32(n)
		case gosnmp.Counter64:
			n, err := num()
			if err != nil {
				return nil, fmt.Errorf("ligne %d : %w", ln, err)
			}
			rec.Value = n
		case gosnmp.Null:
			rec.Value = nil
		default:
			return nil, fmt.Errorf("ligne %d : type %d non géré", ln, tag)
		}
		rec.key = oidKey(oid)
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return cmpOID(out[i].key, out[j].key) < 0 })
	return out, sc.Err()
}

func oidKey(oid string) []int {
	parts := strings.Split(strings.TrimPrefix(oid, "."), ".")
	k := make([]int, 0, len(parts))
	for _, p := range parts {
		n, _ := strconv.Atoi(p)
		k = append(k, n)
	}
	return k
}

func cmpOID(a, b []int) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return len(a) - len(b)
}

// SNMPAgent est un agent SNMP v1/v2c en lecture seule.
type SNMPAgent struct {
	Addr        string   // adresse d'écoute effective (127.0.0.1:port)
	Communities []string // communautés acceptées
	recs        []SNMPRecord
	conn        *net.UDPConn
	wg          sync.WaitGroup
	mu          sync.Mutex
	Requests    int
}

// StartSNMPAgent démarre un agent sur addr ("127.0.0.1:0" pour un port libre).
func StartSNMPAgent(addr string, recs []SNMPRecord, communities ...string) (*SNMPAgent, error) {
	if len(communities) == 0 {
		communities = []string{"public"}
	}
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, err
	}
	a := &SNMPAgent{Addr: c.LocalAddr().String(), Communities: communities, recs: recs, conn: c}
	a.wg.Add(1)
	go a.serve()
	return a, nil
}

// Port renvoie le port UDP d'écoute.
func (a *SNMPAgent) Port() int { return a.conn.LocalAddr().(*net.UDPAddr).Port }

// Close arrête l'agent.
func (a *SNMPAgent) Close() error { err := a.conn.Close(); a.wg.Wait(); return err }

func (a *SNMPAgent) serve() {
	defer a.wg.Done()
	dec := &gosnmp.GoSNMP{Logger: gosnmp.NewLogger(nil)}
	buf := make([]byte, 65535)
	for {
		n, src, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		req, err := dec.SnmpDecodePacket(append([]byte(nil), buf[:n]...))
		if err != nil || req.Version == gosnmp.Version3 {
			continue
		}
		ok := false
		for _, c := range a.Communities {
			if c == req.Community {
				ok = true
			}
		}
		if !ok {
			continue // comme un vrai agent : silence sur communauté inconnue
		}
		a.mu.Lock()
		a.Requests++
		a.mu.Unlock()
		resp := a.handle(req)
		b, err := resp.MarshalMsg()
		if err != nil {
			continue
		}
		_, _ = a.conn.WriteToUDP(b, src)
	}
}

func (a *SNMPAgent) find(oid string) (int, bool) {
	k := oidKey(oid)
	i := sort.Search(len(a.recs), func(i int) bool { return cmpOID(a.recs[i].key, k) >= 0 })
	return i, i < len(a.recs) && cmpOID(a.recs[i].key, k) == 0
}

func (a *SNMPAgent) next(oid string) (SNMPRecord, bool) {
	k := oidKey(oid)
	i := sort.Search(len(a.recs), func(i int) bool { return cmpOID(a.recs[i].key, k) > 0 })
	if i >= len(a.recs) {
		return SNMPRecord{}, false
	}
	return a.recs[i], true
}

func pdu(r SNMPRecord) gosnmp.SnmpPDU {
	return gosnmp.SnmpPDU{Name: "." + r.OID, Type: r.Type, Value: r.Value}
}

func (a *SNMPAgent) handle(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
	resp := &gosnmp.SnmpPacket{Version: req.Version, Community: req.Community, PDUType: gosnmp.GetResponse,
		RequestID: req.RequestID, Logger: gosnmp.NewLogger(nil)}
	v1 := req.Version == gosnmp.Version1
	fail := func(i int) *gosnmp.SnmpPacket {
		resp.Error, resp.ErrorIndex, resp.Variables = gosnmp.NoSuchName, uint8(i+1), req.Variables
		for j := range resp.Variables {
			resp.Variables[j].Type, resp.Variables[j].Value = gosnmp.Null, nil
		}
		return resp
	}
	switch req.PDUType {
	case gosnmp.GetRequest:
		for i, v := range req.Variables {
			if idx, ok := a.find(v.Name); ok {
				resp.Variables = append(resp.Variables, pdu(a.recs[idx]))
			} else if v1 {
				return fail(i)
			} else {
				resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.NoSuchObject})
			}
		}
	case gosnmp.GetNextRequest:
		for i, v := range req.Variables {
			if r, ok := a.next(v.Name); ok {
				resp.Variables = append(resp.Variables, pdu(r))
			} else if v1 {
				return fail(i)
			} else {
				resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.EndOfMibView})
			}
		}
	case gosnmp.GetBulkRequest:
		nr := int(req.NonRepeaters)
		for i, v := range req.Variables {
			if i < nr {
				if r, ok := a.next(v.Name); ok {
					resp.Variables = append(resp.Variables, pdu(r))
				} else {
					resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.EndOfMibView})
				}
				continue
			}
			cur := v.Name
			for rep := 0; rep < int(req.MaxRepetitions) && rep < 64; rep++ {
				r, ok := a.next(cur)
				if !ok {
					resp.Variables = append(resp.Variables, gosnmp.SnmpPDU{Name: cur, Type: gosnmp.EndOfMibView})
					break
				}
				resp.Variables = append(resp.Variables, pdu(r))
				cur = r.OID
			}
		}
	default:
		resp.Error = gosnmp.GenErr
	}
	return resp
}

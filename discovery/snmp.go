package discovery

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

// SNMPConfig décrit les identifiants SNMP. Seules les communautés ou
// comptes configurés explicitement sont utilisés (aucune devinette).
type SNMPConfig struct {
	Version   string        `json:"version"` // "1", "2c", "3"
	Community string        `json:"community,omitempty"`
	Port      int           `json:"port,omitempty"`
	Timeout   time.Duration `json:"timeout,omitempty"`
	Retries   int           `json:"retries,omitempty"`
	// SNMPv3 (USM)
	User      string `json:"user,omitempty"`
	AuthProto string `json:"auth_proto,omitempty"` // MD5, SHA, SHA224, SHA256, SHA384, SHA512
	AuthPass  string `json:"auth_pass,omitempty"`
	PrivProto string `json:"priv_proto,omitempty"` // DES, AES, AES192, AES256
	PrivPass  string `json:"priv_pass,omitempty"`
	Context   string `json:"context,omitempty"`
}

// DefaultSNMP est la configuration par défaut : v2c, communauté « public ».
var DefaultSNMP = SNMPConfig{Version: "2c", Community: "public", Port: 161, Timeout: 1500 * time.Millisecond, Retries: 1}

// Var est une variable SNMP normalisée.
type Var struct {
	OID     string `json:"oid"`
	Type    string `json:"type"`
	Int     int64  `json:"int,omitempty"`
	Str     string `json:"str,omitempty"`
	Bytes   []byte `json:"-"`
	Missing bool   `json:"missing,omitempty"`
}

// Hex renvoie la valeur brute en hexadécimal.
func (v Var) Hex() string { return hex.EncodeToString(v.Bytes) }

// String renvoie une représentation lisible.
func (v Var) String() string {
	switch {
	case v.Missing:
		return "∅"
	case v.Type == "OctetString" || v.Type == "ObjectIdentifier" || v.Type == "IPAddress":
		return v.Str
	}
	return fmt.Sprint(v.Int)
}

// SNMPClient est une session SNMP.
type SNMPClient struct {
	g   *gosnmp.GoSNMP
	cfg SNMPConfig
}

// DialSNMP ouvre une session (UDP : aucune vérification de joignabilité ici).
func DialSNMP(ctx context.Context, host string, cfg SNMPConfig) (*SNMPClient, error) {
	if cfg.Port == 0 {
		cfg.Port = 161
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultSNMP.Timeout
	}
	g := &gosnmp.GoSNMP{Target: host, Port: uint16(cfg.Port), Timeout: cfg.Timeout, Retries: cfg.Retries,
		MaxOids: 30, MaxRepetitions: 20, Context: ctx}
	switch cfg.Version {
	case "1":
		g.Version, g.Community = gosnmp.Version1, cfg.Community
	case "", "2c", "2":
		g.Version, g.Community = gosnmp.Version2c, cfg.Community
	case "3":
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		g.ContextName = cfg.Context
		usm := &gosnmp.UsmSecurityParameters{UserName: cfg.User}
		flags := gosnmp.NoAuthNoPriv
		if cfg.AuthProto != "" && !strings.EqualFold(cfg.AuthProto, "none") {
			p, ok := map[string]gosnmp.SnmpV3AuthProtocol{"MD5": gosnmp.MD5, "SHA": gosnmp.SHA, "SHA1": gosnmp.SHA,
				"SHA224": gosnmp.SHA224, "SHA256": gosnmp.SHA256, "SHA384": gosnmp.SHA384, "SHA512": gosnmp.SHA512}[strings.ToUpper(cfg.AuthProto)]
			if !ok {
				return nil, fmt.Errorf("protocole d'authentification SNMPv3 inconnu : %s", cfg.AuthProto)
			}
			usm.AuthenticationProtocol, usm.AuthenticationPassphrase = p, cfg.AuthPass
			flags = gosnmp.AuthNoPriv
			if cfg.PrivProto != "" && !strings.EqualFold(cfg.PrivProto, "none") {
				pp, ok := map[string]gosnmp.SnmpV3PrivProtocol{"DES": gosnmp.DES, "AES": gosnmp.AES, "AES128": gosnmp.AES,
					"AES192": gosnmp.AES192, "AES256": gosnmp.AES256}[strings.ToUpper(cfg.PrivProto)]
				if !ok {
					return nil, fmt.Errorf("protocole de chiffrement SNMPv3 inconnu : %s", cfg.PrivProto)
				}
				usm.PrivacyProtocol, usm.PrivacyPassphrase = pp, cfg.PrivPass
				flags = gosnmp.AuthPriv
			}
		}
		g.MsgFlags = flags
		g.SecurityParameters = usm
	default:
		return nil, fmt.Errorf("version SNMP inconnue : %s", cfg.Version)
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return &SNMPClient{g: g, cfg: cfg}, nil
}

// Close ferme la session.
func (c *SNMPClient) Close() error {
	if c.g.Conn != nil {
		return c.g.Conn.Close()
	}
	return nil
}

// Version renvoie la version utilisée.
func (c *SNMPClient) Version() string { return c.cfg.Version }

func norm(oid string) string { return strings.TrimPrefix(oid, ".") }

func convert(p gosnmp.SnmpPDU) Var {
	v := Var{OID: norm(p.Name), Type: p.Type.String()}
	switch p.Type {
	case gosnmp.NoSuchObject, gosnmp.NoSuchInstance, gosnmp.EndOfMibView, gosnmp.Null:
		v.Missing = true
	case gosnmp.OctetString:
		b, _ := p.Value.([]byte)
		v.Bytes = b
		v.Str = strings.TrimRight(string(b), "\x00")
	case gosnmp.ObjectIdentifier:
		s, _ := p.Value.(string)
		v.Str = norm(s)
	case gosnmp.IPAddress:
		v.Str, _ = p.Value.(string)
	default:
		v.Int = gosnmp.ToBigInt(p.Value).Int64()
	}
	return v
}

// Get lit des OID (par lots de 30). Les OID absents sont marqués Missing.
func (c *SNMPClient) Get(oids ...string) (map[string]Var, error) {
	out := map[string]Var{}
	for i := 0; i < len(oids); i += 30 {
		end := min(i+30, len(oids))
		r, err := c.g.Get(oids[i:end])
		if err != nil {
			return out, err
		}
		if r.Error != gosnmp.NoError {
			// v1 : une seule OID absente fait échouer le lot → repli unitaire.
			for _, o := range oids[i:end] {
				r1, err := c.g.Get([]string{o})
				if err != nil {
					return out, err
				}
				if r1.Error != gosnmp.NoError || len(r1.Variables) == 0 {
					out[norm(o)] = Var{OID: norm(o), Missing: true}
					continue
				}
				out[norm(o)] = convert(r1.Variables[0])
			}
			continue
		}
		for _, p := range r.Variables {
			v := convert(p)
			out[v.OID] = v
		}
	}
	return out, nil
}

// Walk parcourt une sous-arborescence (GETBULK en v2c/v3).
func (c *SNMPClient) Walk(root string) ([]Var, error) {
	var out []Var
	fn := func(p gosnmp.SnmpPDU) error { out = append(out, convert(p)); return nil }
	var err error
	if c.g.Version == gosnmp.Version1 {
		err = c.g.Walk(root, fn)
	} else {
		err = c.g.BulkWalk(root, fn)
	}
	return out, err
}

// ErrNoSNMP signale l'absence de réponse SNMP.
var ErrNoSNMP = errors.New("aucune réponse SNMP")

// SysInfo regroupe le groupe system (RFC 1213).
type SysInfo struct {
	Descr    string `json:"descr"`
	ObjectID string `json:"object_id"`
	UpTime   int64  `json:"uptime_ticks"`
	Contact  string `json:"contact"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// System lit le groupe system ; ErrNoSNMP si l'agent ne répond pas.
func (c *SNMPClient) System() (SysInfo, error) {
	m, err := c.Get("1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.2.0", "1.3.6.1.2.1.1.3.0", "1.3.6.1.2.1.1.4.0", "1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.1.6.0")
	if err != nil {
		return SysInfo{}, fmt.Errorf("%w : %w", ErrNoSNMP, err)
	}
	return SysInfo{Descr: m["1.3.6.1.2.1.1.1.0"].Str, ObjectID: m["1.3.6.1.2.1.1.2.0"].Str, UpTime: m["1.3.6.1.2.1.1.3.0"].Int,
		Contact: m["1.3.6.1.2.1.1.4.0"].Str, Name: m["1.3.6.1.2.1.1.5.0"].Str, Location: m["1.3.6.1.2.1.1.6.0"].Str}, nil
}

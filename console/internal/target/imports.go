package target

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// arpentReport est la partie utile d'un export JSON d'Arpent (rapport d'audit).
type arpentReport struct {
	Generator string `json:"generator"`
	Site      struct {
		Name string `json:"name"`
	} `json:"site"`
	Devices []struct {
		IP       string   `json:"ip"`
		Names    []string `json:"names"`
		Label    string   `json:"label"`
		Type     string   `json:"type"`
		Vendor   string   `json:"vendor"`
		Services []struct {
			Port  int    `json:"port"`
			Proto string `json:"proto"`
		} `json:"services"`
	} `json:"devices"`
}

// windowsPorts sont les ports qui signalent une machine Windows administrable.
var windowsPorts = map[int]bool{135: true, 445: true, 3389: true, 5985: true, 5986: true}

// ImportArpent lit un export JSON d'Arpent (rapport « json » d'un site) et
// renvoie ses appareils Windows : postes et serveurs exposant SMB, RPC, RDP
// ou WinRM. Le nom DNS ou NetBIOS est préféré à l'adresse IP (Kerberos).
func ImportArpent(path string) ([]Target, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var r arpentReport
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, "", fmt.Errorf("arpent: %w", err)
	}
	if !strings.HasPrefix(strings.ToLower(r.Generator), "arpent") && len(r.Devices) == 0 {
		return nil, "", fmt.Errorf("arpent: not an Arpent export")
	}
	var out []Target
	for _, d := range r.Devices {
		win := false
		for _, s := range d.Services {
			if s.Proto == "tcp" && windowsPorts[s.Port] {
				win = true
			}
		}
		if !win || (d.Type != "" && d.Type != "pc" && d.Type != "server" && d.Type != "hypervisor") {
			continue
		}
		host := d.IP
		for _, n := range d.Names {
			n = strings.TrimSuffix(strings.TrimSpace(n), ".")
			if n != "" && reHost.MatchString(n) {
				host = n
				break
			}
		}
		ts, err := Parse(host, SourceArpent)
		if err != nil || len(ts) != 1 {
			continue
		}
		t := ts[0]
		note := strings.TrimSpace(strings.Join([]string{d.Label, d.Type, d.IP}, " · "))
		t.Note = strings.Trim(note, " ·")
		out = append(out, t)
	}
	return dedupe(out), r.Site.Name, nil
}

// trousseauSnapshot est la partie utile d'un export de Trousseau.
type trousseauSnapshot struct {
	Tool   string `json:"tool"`
	Domain struct {
		DNSName string `json:"dns_name"`
		Name    string `json:"name"`
	} `json:"domain"`
	Computers []struct {
		DN          string `json:"dn"`
		SAM         string `json:"sam"`
		UAC         int    `json:"uac"`
		DNSHostName string `json:"dns_host_name"`
		OS          string `json:"os"`
	} `json:"computers"`
}

// uacDisabled est le drapeau ACCOUNTDISABLE de userAccountControl.
const uacDisabled = 0x2

// ImportTrousseau lit un export de Trousseau (« trousseau export ») et
// renvoie les ordinateurs Windows actifs du domaine, filtrés par OU (le
// filtre est cherché dans le nom distinctif, ex. « OU=Postes »).
func ImportTrousseau(path, ou string) ([]Target, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s trousseauSnapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("trousseau: %w", err)
	}
	if s.Tool != "" && !strings.EqualFold(s.Tool, "trousseau") {
		return nil, fmt.Errorf("trousseau: not a Trousseau export (%s)", s.Tool)
	}
	ou = strings.ToLower(strings.TrimSpace(ou))
	var out []Target
	for _, c := range s.Computers {
		// Sans operatingSystem : objet qui n'est pas une machine jointe
		// (compte AZUREADSSOACC de Seamless SSO, compte pré-créé).
		if c.UAC&uacDisabled != 0 || !strings.Contains(strings.ToLower(c.OS), "windows") {
			continue
		}
		if ou != "" && !strings.Contains(strings.ToLower(c.DN), ou) {
			continue
		}
		host := c.DNSHostName
		if host == "" {
			host = strings.TrimSuffix(c.SAM, "$")
		}
		ts, err := Parse(host, SourceTrousseau)
		if err != nil || len(ts) != 1 {
			continue
		}
		t := ts[0]
		t.Note = strings.Trim(strings.Join([]string{c.OS, ouOf(c.DN)}, " · "), " ·")
		out = append(out, t)
	}
	return dedupe(out), nil
}

// ouOf renvoie l'OU d'un nom distinctif (« OU=Postes,OU=Siège »).
func ouOf(dn string) string {
	var parts []string
	for _, p := range strings.Split(dn, ",") {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(p)), "OU=") {
			parts = append(parts, strings.TrimSpace(p))
		}
	}
	return strings.Join(parts, ",")
}

func dedupe(ts []Target) []Target {
	seen := map[string]bool{}
	var out []Target
	for _, t := range ts {
		k := strings.ToLower(t.Host)
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

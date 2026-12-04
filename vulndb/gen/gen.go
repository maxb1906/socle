// Package gen produit une base vulndb depuis la NVD (API 2.0, plages de
// versions et scores CVSS v3) et le catalogue KEV de la CISA. À n'exécuter
// qu'AU BUILD (go generate, tools/vulngen) : c'est le seul code de la suite
// qui interroge ces services, jamais un outil livré.
package gen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/vulndb"
)

// Adresses publiques par défaut.
const (
	NVDURL = "https://services.nvd.nist.gov/rest/json/cves/2.0"
	KEVURL = "https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json"
)

// Options paramètrent la génération.
type Options struct {
	// CPEs : produits suivis, « vendeur:produit » (applications) ou
	// « o:vendeur:produit » / « h:vendeur:produit ».
	CPEs []string
	// KEVOnly : ne garder que les vulnérabilités activement exploitées.
	KEVOnly bool
	// MinCVSS : sinon, garder aussi celles dont le score atteint ce seuil
	// (0 : toutes ; les KEV sont toujours gardées).
	MinCVSS float64
	// APIKey NVD facultative (limite de débit plus haute).
	APIKey string
	// Services (tests) ; vides : adresses publiques.
	NVDURL, KEVURL string
	Client         *http.Client
	// Pause entre deux requêtes NVD (défaut : 6,5 s sans clé, 0,7 s avec) ;
	// RetryWait : attente de base entre deux essais (défaut 10 s).
	Pause, RetryWait time.Duration
	Log              io.Writer
	Now              func() time.Time
}

type kevFeed struct {
	Vulnerabilities []struct {
		CVE       string `json:"cveID"`
		Name      string `json:"vulnerabilityName"`
		DateAdded string `json:"dateAdded"`
	} `json:"vulnerabilities"`
}

type nvdPage struct {
	Total int `json:"totalResults"`
	Vulns []struct {
		CVE struct {
			ID      string `json:"id"`
			Metrics struct {
				V31 []cvss `json:"cvssMetricV31"`
				V30 []cvss `json:"cvssMetricV30"`
			} `json:"metrics"`
			Configurations []struct {
				Nodes []struct {
					Match []struct {
						Vulnerable     bool   `json:"vulnerable"`
						Criteria       string `json:"criteria"`
						StartIncluding string `json:"versionStartIncluding"`
						StartExcluding string `json:"versionStartExcluding"`
						EndIncluding   string `json:"versionEndIncluding"`
						EndExcluding   string `json:"versionEndExcluding"`
					} `json:"cpeMatch"`
				} `json:"nodes"`
			} `json:"configurations"`
		} `json:"cve"`
	} `json:"vulnerabilities"`
}

type cvss struct {
	Type string `json:"type"`
	Data struct {
		Score float64 `json:"baseScore"`
	} `json:"cvssData"`
}

func score(m []cvss) float64 {
	for _, x := range m {
		if x.Type == "Primary" {
			return x.Data.Score
		}
	}
	if len(m) > 0 {
		return m[0].Data.Score
	}
	return 0
}

// split : « vendeur:produit » → part « a » ; « o:vendeur:produit » → « o ».
func split(c string) (part, key string, err error) {
	f := strings.Split(strings.ToLower(strings.TrimSpace(c)), ":")
	switch {
	case len(f) == 2 && f[0] != "" && f[1] != "":
		return "a", f[0] + ":" + f[1], nil
	case len(f) == 3 && (f[0] == "a" || f[0] == "o" || f[0] == "h") && f[1] != "" && f[2] != "":
		return f[0], f[1] + ":" + f[2], nil
	}
	return "", "", fmt.Errorf("CPE %q : attendu vendeur:produit", c)
}

func (o *Options) get(ctx context.Context, u string, v any) error {
	var last error
	for try := 0; try < 6; try++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		if o.APIKey != "" && strings.HasPrefix(u, o.NVDURL) {
			req.Header.Set("apiKey", o.APIKey)
		}
		resp, err := o.Client.Do(req)
		if err == nil {
			if resp.StatusCode == http.StatusOK {
				err = json.NewDecoder(io.LimitReader(resp.Body, 512<<20)).Decode(v)
				_ = resp.Body.Close()
				return err
			}
			_ = resp.Body.Close()
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
				return fmt.Errorf("%s : %w", u, err)
			}
		}
		last = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(try+1) * o.RetryWait):
		}
	}
	return fmt.Errorf("%s : %w", u, last)
}

func (o *Options) logf(format string, a ...any) {
	if o.Log != nil {
		fmt.Fprintf(o.Log, format+"\n", a...)
	}
}

// Generate interroge le catalogue KEV puis la NVD produit par produit.
func Generate(ctx context.Context, o Options) (*vulndb.DB, error) {
	if len(o.CPEs) == 0 {
		return nil, errors.New("aucun produit (CPE) à suivre")
	}
	if o.NVDURL == "" {
		o.NVDURL = NVDURL
	}
	if o.KEVURL == "" {
		o.KEVURL = KEVURL
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 90 * time.Second}
	}
	if o.Pause == 0 {
		o.Pause = 6500 * time.Millisecond
		if o.APIKey != "" {
			o.Pause = 700 * time.Millisecond
		}
	}
	if o.Pause < 0 {
		o.Pause = 0
	}
	if o.RetryWait == 0 {
		o.RetryWait = 10 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	type target struct{ part, key string }
	var targets []target
	seen := map[string]bool{}
	for _, c := range o.CPEs {
		p, k, err := split(c)
		if err != nil {
			return nil, err
		}
		if !seen[p+":"+k] {
			seen[p+":"+k] = true
			targets = append(targets, target{p, k})
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].part+targets[i].key < targets[j].part+targets[j].key })

	var kev kevFeed
	if err := o.get(ctx, o.KEVURL, &kev); err != nil {
		return nil, fmt.Errorf("catalogue KEV : %w", err)
	}
	inKEV := map[string]int{}
	for i, v := range kev.Vulnerabilities {
		inKEV[v.CVE] = i + 1
	}
	o.logf("KEV : %d vulnérabilités", len(kev.Vulnerabilities))

	byID := map[string]*vulndb.Entry{}
	first := true
	for _, t := range targets {
		for start := 0; ; {
			if !first {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(o.Pause):
				}
			}
			first = false
			q := url.Values{"virtualMatchString": {"cpe:2.3:" + t.part + ":" + t.key}, "startIndex": {fmt.Sprint(start)}, "resultsPerPage": {"2000"}}
			var page nvdPage
			if err := o.get(ctx, o.NVDURL+"?"+q.Encode(), &page); err != nil {
				return nil, fmt.Errorf("NVD %s : %w", t.key, err)
			}
			for _, v := range page.Vulns {
				id := v.CVE.ID
				s := score(v.CVE.Metrics.V31)
				if s == 0 {
					s = score(v.CVE.Metrics.V30)
				}
				k := inKEV[id]
				if k == 0 && (o.KEVOnly || s < o.MinCVSS) {
					continue
				}
				e := byID[id]
				if e == nil {
					e = &vulndb.Entry{CVE: id, CVSS: s}
					if k > 0 {
						kv := kev.Vulnerabilities[k-1]
						e.KEV, e.Name, e.KEVAdded = true, kv.Name, kv.DateAdded
					}
				}
				for _, cfg := range v.CVE.Configurations {
					for _, n := range cfg.Nodes {
						for _, m := range n.Match {
							f := strings.Split(strings.ToLower(m.Criteria), ":")
							if !m.Vulnerable || len(f) < 6 || f[2] != t.part || f[3]+":"+f[4] != t.key {
								continue
							}
							r := vulndb.Range{CPE: t.key, StartIncluding: m.StartIncluding, StartExcluding: m.StartExcluding,
								EndIncluding: m.EndIncluding, EndExcluding: m.EndExcluding}
							if f[5] != "*" && f[5] != "-" {
								r.Version = f[5]
								if len(f) > 6 && f[6] != "*" && f[6] != "-" {
									r.Version += f[6] // OpenSSH : 8.9 + p1
								}
							}
							if !hasRange(e.Ranges, r) {
								e.Ranges = append(e.Ranges, r)
							}
						}
					}
				}
				if len(e.Ranges) > 0 {
					byID[id] = e
				}
			}
			start += len(page.Vulns)
			o.logf("%s : %d/%d", t.key, start, page.Total)
			if len(page.Vulns) == 0 || start >= page.Total {
				break
			}
		}
	}
	d := &vulndb.DB{GeneratedAt: o.Now().UTC().Format("2006-01-02"), Source: "NVD API 2.0 + CISA KEV", Filter: filter(o), Entries: []vulndb.Entry{}}
	for _, e := range byID {
		d.Entries = append(d.Entries, *e)
	}
	sort.Slice(d.Entries, func(i, j int) bool { return d.Entries[i].CVE < d.Entries[j].CVE })
	return d, nil
}

func hasRange(rs []vulndb.Range, r vulndb.Range) bool {
	for _, x := range rs {
		if x == r {
			return true
		}
	}
	return false
}

func filter(o Options) string {
	switch {
	case o.KEVOnly:
		return "KEV"
	case o.MinCVSS > 0:
		return fmt.Sprintf("KEV ou CVSS >= %g", o.MinCVSS)
	}
	return "toutes"
}

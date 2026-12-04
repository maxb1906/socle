package gen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const nvdJSON = `{"totalResults":3,"vulnerabilities":[
 {"cve":{"id":"CVE-2024-6387","metrics":{"cvssMetricV31":[{"type":"Primary","cvssData":{"baseScore":8.1}}]},
  "configurations":[{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"cpe:2.3:a:openbsd:openssh:*:*:*:*:*:*:*:*","versionStartIncluding":"8.5","versionEndExcluding":"9.8"},
   {"vulnerable":false,"criteria":"cpe:2.3:o:linux:linux_kernel:-:*:*:*:*:*:*:*"}]}]}]}},
 {"cve":{"id":"CVE-2023-38408","metrics":{"cvssMetricV31":[{"type":"Primary","cvssData":{"baseScore":9.8}}]},
  "configurations":[{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"cpe:2.3:a:openbsd:openssh:9.3:p1:*:*:*:*:*:*"}]}]}]}},
 {"cve":{"id":"CVE-2020-1","metrics":{"cvssMetricV30":[{"type":"Primary","cvssData":{"baseScore":5.3}}]},
  "configurations":[{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"cpe:2.3:a:openbsd:openssh:*:*:*:*:*:*:*:*","versionEndExcluding":"8.0"}]}]}]}}]}`

func server(t *testing.T) (*httptest.Server, *int) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/kev":
			calls++
			if calls == 1 { // premier essai en échec : réessai
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"vulnerabilities":[{"cveID":"CVE-2024-6387","vulnerabilityName":"OpenSSH regreSSHion","dateAdded":"2024-07-10"}]}`))
		case "/nvd":
			if r.URL.Query().Get("virtualMatchString") != "cpe:2.3:a:openbsd:openssh" || r.Header.Get("apiKey") != "k" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(nvdJSON))
		}
	}))
	t.Cleanup(s.Close)
	return s, &calls
}

func opts(s *httptest.Server) Options {
	return Options{CPEs: []string{"OpenBSD:OpenSSH"}, APIKey: "k", NVDURL: s.URL + "/nvd", KEVURL: s.URL + "/kev",
		Pause: -1, RetryWait: time.Millisecond, Now: func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }}
}

func TestGenerate(t *testing.T) {
	s, calls := server(t)
	o := opts(s)
	o.MinCVSS = 9
	d, err := Generate(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if *calls != 2 || d.GeneratedAt != "2026-12-04" || d.Size() != 2 || d.Filter != "KEV ou CVSS >= 9" {
		t.Fatalf("%d %+v", *calls, d)
	}
	m := d.Match([]string{"openbsd:openssh"}, "9.3p1")
	if len(m) != 2 || m[0].CVE != "CVE-2024-6387" || m[0].Name != "OpenSSH regreSSHion" || m[1].CVE != "CVE-2023-38408" {
		b, _ := json.Marshal(m)
		t.Fatal(string(b))
	}
	if len(d.Entries[1].Ranges) != 1 || d.Entries[1].Ranges[0].CPE != "openbsd:openssh" {
		t.Fatalf("%+v", d.Entries[1])
	}

	s2, _ := server(t)
	o = opts(s2)
	o.KEVOnly = true
	if d, err := Generate(context.Background(), o); err != nil || d.Size() != 1 || d.Filter != "KEV" {
		t.Fatal(err, d)
	}
	s3, _ := server(t)
	o = opts(s3)
	if d, err := Generate(context.Background(), o); err != nil || d.Size() != 3 {
		t.Fatal(err, d)
	}
}

func TestGenerateErrors(t *testing.T) {
	if _, err := Generate(context.Background(), Options{}); err == nil {
		t.Error("sans CPE")
	}
	if _, err := Generate(context.Background(), Options{CPEs: []string{"openssh"}}); err == nil || !strings.Contains(err.Error(), "vendeur:produit") {
		t.Error(err)
	}
	s, _ := server(t)
	o := opts(s)
	o.APIKey = "" // la NVD de test refuse : erreur nette, sans réessai
	if _, err := Generate(context.Background(), o); err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Error(err)
	}
}

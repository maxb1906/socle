package vulndb

import "testing"

func TestCompareAndRange(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"8.9p1", "8.9p1", 0}, {"8.9p1", "9.0", -1}, {"2.4", "2.4.0", 0}, {"17.0.9+9", "17.0.9", 0}, {"1.8.0_392", "1.8.0_381", 1}, {"23.01", "9.20", 1}} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s,%s)=%d", c.a, c.b, got)
		}
	}
	r := Range{CPE: "x:y", StartIncluding: "2.0", EndExcluding: "2.4.58"}
	for v, want := range map[string]bool{"1.9": false, "2.0": true, "2.4.57": true, "2.4.58": false, "": false, "inconnue": false} {
		if r.In(v) != want {
			t.Errorf("In(%q) != %v", v, want)
		}
	}
	if (Range{CPE: "x:y"}).In("1.0") {
		t.Error("plage sans borne : ne doit pas conclure")
	}
	if !(Range{Version: "8.9p1"}).In("8.9p1") || (Range{StartExcluding: "1.0"}).In("1.0") || !(Range{EndIncluding: "1.0"}).In("1.0") {
		t.Error("bornes")
	}
}

func TestLoadMatch(t *testing.T) {
	d, err := Load([]byte(`{"generated_at":"2026-12-04","source":"test","entries":[
 {"cve":"CVE-2024-1","cvss":9.8,"ranges":[{"cpe":"apache:http_server","end_excluding":"2.4.60"}]},
 {"cve":"CVE-2023-2","cvss":7.5,"kev_added":"2023-05-01","ranges":[{"cpe":"apache:http_server","end_excluding":"2.4.60"}]},
 {"cve":"CVE-2024-3","cvss":10,"ranges":[{"cpe":"openbsd:openssh","end_excluding":"9.8"}]}]}`))
	if err != nil || d.Size() != 3 || d.GeneratedAt != "2026-12-04" {
		t.Fatal(err)
	}
	m := d.Match([]string{"Apache:HTTP_Server"}, "2.4.57")
	if len(m) != 2 || m[0].CVE != "CVE-2023-2" || !m[0].KEV {
		t.Fatalf("%+v", m)
	}
	if len(d.Match([]string{"apache:http_server"}, "2.4.62")) != 0 || d.Match(nil, "1") != nil || d.Match([]string{"apache:http_server"}, "") != nil {
		t.Error("faux positif")
	}
	if _, err := Load([]byte("{")); err == nil {
		t.Error("JSON invalide accepté")
	}
	b, err := d.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if d2 := MustLoad(b); d2.Size() != 3 || d2.Entries[0].CVE != "CVE-2023-2" {
		t.Fatal("aller-retour")
	}
}

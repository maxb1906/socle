package winutil

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMemRegistry(t *testing.T) {
	r := NewMemRegistry()
	r.Set(HKLM, `SOFTWARE\Acme\Sub`, SZ("Name", "x"))
	r.Set(HKLM, `SOFTWARE\Acme`, DWORD("N", 5))
	subs, err := r.Subkeys(HKLM, `software\ACME`)
	if err != nil || len(subs) != 1 || subs[0] != "Sub" {
		t.Fatal(subs, err)
	}
	if s, ok := GetString(r, HKLM, `SOFTWARE\Acme\Sub`, "name"); !ok || s != "x" {
		t.Fatal(s)
	}
	if n, ok := GetInt(r, HKLM, `SOFTWARE\Acme`, "N"); !ok || n != 5 {
		t.Fatal(n)
	}
	if err := r.DeleteTree(HKLM, `SOFTWARE\Acme`); err != nil {
		t.Fatal(err)
	}
	if r.Exists(HKLM, `SOFTWARE\Acme\Sub`) || !r.Exists(HKLM, `SOFTWARE`) {
		t.Fatal("DeleteTree")
	}
	if _, err := r.Get(HKLM, `X`, "y"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestSplitKey(t *testing.T) {
	root, p, err := SplitKey(`HKEY_CURRENT_USER\Software\X\`)
	if err != nil || root != HKCU || p != `Software\X` {
		t.Fatal(root, p, err)
	}
	if _, _, err := SplitKey(`HKZZ\a`); err == nil {
		t.Fatal("ruche inconnue acceptée")
	}
}

const sampleXML = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Diagnostics-Performance' Guid='{x}'/><EventID>100</EventID><Level>2</Level><TimeCreated SystemTime='2026-11-29T08:01:02.1234567Z'/><Channel>Microsoft-Windows-Diagnostics-Performance/Operational</Channel><Computer>PC-01</Computer></System><EventData><Data Name='BootTime'>65000</Data><Data Name='MainPathBootTime'>30000</Data><Data>sans nom</Data></EventData></Event>`

func TestParseEventXML(t *testing.T) {
	e, err := ParseEventXML([]byte(sampleXML))
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != 100 || e.Level != 2 || e.Int("BootTime") != 65000 || e.Data["param1"] != "sans nom" || e.Time.Year() != 2026 || e.Computer != "PC-01" {
		t.Fatalf("%+v", e)
	}
	u, err := ParseEventXML([]byte(`<Event><System><EventID>1530</EventID></System><UserData><EventXML xmlns="x"><Detail>Registry handles</Detail><Nested><A>1</A></Nested></EventXML></UserData></Event>`))
	if err != nil || u.Data["Detail"] != "Registry handles" || u.Data["A"] != "1" {
		t.Fatalf("%+v %v", u, err)
	}
	if (Event{Data: map[string]string{"c": "0x0000009f"}}).Int("c") != 0x9f {
		t.Fatal("hex")
	}
}

func TestXPath(t *testing.T) {
	now := time.Now()
	q := EventQuery{Providers: []string{"A"}, IDs: []int{41, 6008}, Since: now.Add(-time.Hour)}
	x := q.XPath(now)
	if x != "*[System[Provider[@Name='A'] and (EventID=41 or EventID=6008) and TimeCreated[timediff(@SystemTime) <= 3600000]]]" {
		t.Fatal(x)
	}
	if (EventQuery{}).XPath(now) != "*" {
		t.Fatal("*")
	}
}

func TestFakeEvents(t *testing.T) {
	now := time.Now()
	f := &FakeEvents{Events: []Event{
		{Channel: "System", ID: 41, Time: now.Add(-2 * time.Hour)},
		{Channel: "System", ID: 41, Time: now.Add(-time.Hour)},
		{Channel: "System", ID: 7000, Time: now},
		{Channel: "Application", ID: 41, Time: now},
	}}
	got, _ := f.Query(EventQuery{Channel: "System", IDs: []int{41}})
	if len(got) != 2 || got[0].Time.Before(got[1].Time) {
		t.Fatal(got)
	}
}

func TestQuoteArgs(t *testing.T) {
	cases := map[string]string{
		"simple":            "simple",
		"avec espace":       `"avec espace"`,
		`C:\Program Files\`: `"C:\Program Files\\"`,
		`a"b`:               `"a\"b"`,
		"":                  `""`,
	}
	for in, want := range cases {
		if got := QuoteArg(in); got != want {
			t.Errorf("QuoteArg(%q)=%s, attendu %s", in, got, want)
		}
	}
	if JoinArgs([]string{"apply", "--plan", `C:\x y\plan.json`}) != `apply --plan "C:\x y\plan.json"` {
		t.Fatal("JoinArgs")
	}
}

func TestOSName(t *testing.T) {
	if got := OSName("Windows 10 Pro", "24H2", 26100, 2605); got != "Windows 11 Pro 24H2 (26100.2605)" {
		t.Fatal(got)
	}
	if got := OSName("Windows 10 Enterprise", "22H2", 19045, 0); got != "Windows 10 Enterprise 22H2 (19045)" {
		t.Fatal(got)
	}
}

func TestFakeRunner(t *testing.T) {
	f := &FakeRunner{Outputs: map[string]CmdOutput{"dsregcmd /status": {Stdout: []byte("AzureAdJoined : YES")}}}
	o, err := f.Run(context.Background(), 0, "dsregcmd", "/status")
	if err != nil || !strings.Contains(string(o.Stdout), "YES") {
		t.Fatal(err)
	}
	if _, err := f.Run(context.Background(), 0, "x"); err == nil {
		t.Fatal("attendu erreur")
	}
}

func TestSuiteDirLayout(t *testing.T) {
	// Le binaire de test n'est pas dans outils\ : la racine est son dossier.
	if SuiteDir() != ExeDir() {
		t.Fatal(SuiteDir(), ExeDir())
	}
}

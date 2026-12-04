package planifie

import (
	"encoding/xml"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func task(now time.Time) *Task {
	return &Task{Name: "suivi-hebdo", Suite: "Geometre", Profile: "bilan-poste", Targets: "local", Client: "Commune de X",
		Frequency: Weekly, Day: "mardi", At: "03:00", Until: now.AddDate(0, 0, 30), Exe: `C:\Suites\Geometre\geometre.exe`}
}

func TestValidate(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	if err := task(now).Validate(now, false, false); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Task){
		"planifie.err.name":         func(x *Task) { x.Name = "a b" },
		"planifie.err.at":           func(x *Task) { x.At = "25:00" },
		"planifie.err.until_far":    func(x *Task) { x.Until = now.AddDate(0, 0, 120) },
		"planifie.err.until_past":   func(x *Task) { x.Until = now.AddDate(0, 0, -1) },
		"planifie.err.frequency":    func(x *Task) { x.Frequency = "horaire" },
		"planifie.err.day":          func(x *Task) { x.Day = "jourdi" },
		"planifie.err.system_admin": func(x *Task) { x.Account = AccountSystem },
	}
	for key, mod := range cases {
		x := task(now)
		mod(x)
		var e *Error
		if err := x.Validate(now, false, false); !errors.As(err, &e) || e.Key != key {
			t.Errorf("%s : %v", key, err)
		}
	}
	var e *Error
	if err := task(now).Validate(now, true, false); !errors.As(err, &e) || e.Key != "planifie.err.removable" {
		t.Errorf("support amovible : %v", err)
	}
}

func decode16(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

func TestXML(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	x := task(now)
	_ = x.Validate(now, false, false)
	s := x.XML(now)
	var v struct {
		Triggers struct {
			Cal struct {
				Start string `xml:"StartBoundary"`
				EndB  string `xml:"EndBoundary"`
			} `xml:"CalendarTrigger"`
		}
		Actions struct {
			Exec struct{ Command, Arguments string }
		}
	}
	if err := xml.Unmarshal([]byte(strings.Replace(s, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)), &v); err != nil {
		t.Fatal(err)
	}
	if v.Triggers.Cal.Start != "2026-12-04T03:00:00" || v.Triggers.Cal.EndB != "2027-01-02T23:59:59" {
		t.Errorf("bornes : %+v", v.Triggers.Cal)
	}
	if v.Actions.Exec.Command != x.Exe || !strings.Contains(v.Actions.Exec.Arguments, `--client "Commune de X"`) ||
		!strings.Contains(v.Actions.Exec.Arguments, "--planifie suivi-hebdo") {
		t.Errorf("action : %+v", v.Actions.Exec)
	}
	for _, want := range []string{"<Tuesday />", "DeleteExpiredTaskAfter", "S4U", "IgnoreNew", `<URI>\Geometre\suivi-hebdo</URI>`} {
		if !strings.Contains(s, want) {
			t.Errorf("%q absent", want)
		}
	}
	if got := decode16(UTF16(s)); got != s {
		t.Error("UTF-16 incorrect")
	}
}

func TestStore(t *testing.T) {
	now := time.Now()
	var calls []string
	st := &Store{Dir: t.TempDir(), Run: func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		return "", nil
	}}
	x := task(now)
	_ = x.Validate(now, false, false)
	if err := st.Create(x, now); err != nil {
		t.Fatal(err)
	}
	if err := st.Create(x, now); err == nil {
		t.Error("doublon accepté")
	}
	if l := st.List(); len(l) != 1 || l[0].Name != "suivi-hebdo" {
		t.Fatalf("liste : %+v", l)
	}
	if err := st.RunNow("suivi-hebdo"); err != nil {
		t.Fatal(err)
	}
	if err := st.Delete("suivi-hebdo", now); err != nil {
		t.Fatal(err)
	}
	if len(st.List()) != 0 || len(calls) != 3 || !strings.HasPrefix(calls[0], `/Create /TN \Geometre\suivi-hebdo /XML `) || calls[2] != `/Delete /TN \Geometre\suivi-hebdo /F` {
		t.Fatalf("appels : %q", calls)
	}
	// Échec de schtasks : aucune définition laissée.
	st.Run = func(...string) (string, error) { return "Accès refusé.", errors.New("exit status 1") }
	if err := st.Create(x, now); err == nil || !strings.Contains(err.Error(), "Accès refusé") {
		t.Fatalf("échec : %v", err)
	}
	if len(st.List()) != 0 {
		t.Error("définition laissée après échec")
	}
}

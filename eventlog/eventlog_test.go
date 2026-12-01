package eventlog

import (
	"os"
	"strings"
	"testing"
	"time"
)

func load(t *testing.T, name string) Event {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	e, err := ParseXML(b)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestPrintService307(t *testing.T) {
	e := load(t, "printservice-307.xml")
	if e.EventID != 307 || e.Provider != "Microsoft-Windows-PrintService" || e.LevelName() != "information" {
		t.Fatalf("%+v", e)
	}
	if e.Data["Param5"] != "HP LaserJet M404 Accueil" || e.Data["Param6"] != "IP_10.1.2.30" || len(e.Values) != 8 {
		t.Fatalf("UserData: %+v", e.Data)
	}
	if e.Time.Year() != 2026 || e.RecordID != 1842 || e.ProcessID != 2716 {
		t.Fatal("système")
	}
}

func TestDisplay4101(t *testing.T) {
	e := load(t, "display-4101.xml")
	if e.EventID != 4101 || e.Values[0] != "igfx" || !strings.Contains(e.Message, "cessé de répondre") || e.LevelName() != "warning" {
		t.Fatalf("%+v", e)
	}
}

func TestKernelPnP(t *testing.T) {
	e := load(t, "kernelpnp-219.xml")
	if e.Data["DriverName"] != `USB\VID_067B&PID_2303\5&1a2b3c&0&2` || e.Data["Status"] != "3221226341" {
		t.Fatalf("%+v", e.Data)
	}
}

func TestBuildXPath(t *testing.T) {
	got := BuildXPath("Display", []int{4101, 4102}, 24*time.Hour)
	want := "*[System[Provider[@Name='Display'] and (EventID=4101 or EventID=4102) and TimeCreated[timediff(@SystemTime) <= 86400000]]]"
	if got != want {
		t.Fatal(got)
	}
	if BuildXPath("", nil, 0) != "*" {
		t.Fatal("vide")
	}
}

func TestFakeAndFilter(t *testing.T) {
	now := time.Now()
	f := &Fake{Events: map[string][]Event{"S": {{EventID: 1, Time: now}, {EventID: 2, Time: now.Add(-48 * time.Hour)}}}}
	got, _ := f.Read(Query{Channel: "S", Since: now.Add(-time.Hour)})
	if len(got) != 1 || got[0].EventID != 1 {
		t.Fatal(got)
	}
	_ = f.SetChannelEnabled("X", true)
	if ok, _ := f.ChannelEnabled("X"); !ok {
		t.Fatal("canal")
	}
}

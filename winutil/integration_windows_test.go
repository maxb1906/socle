//go:build windows && integration

package winutil

import (
	"testing"
	"time"
)

func TestIntegrationRegistry(t *testing.T) {
	r := SystemRegistry()
	if s, ok := GetString(r, HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuild"); !ok || s == "" {
		t.Fatal("CurrentBuild illisible")
	}
	key := `Software\EtabliIntegrationTest`
	if err := r.Set(HKCU, key+`\Sub`, SZ("v", "x")); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteTree(HKCU, key); err != nil {
		t.Fatal(err)
	}
	if r.Exists(HKCU, key) {
		t.Fatal("clé non supprimée")
	}
}

func TestIntegrationEvents(t *testing.T) {
	evs, err := SystemEvents().Query(EventQuery{Channel: "System", Since: time.Now().AddDate(0, 0, -30), Max: 20})
	if err != nil || len(evs) == 0 {
		t.Fatal(len(evs), err)
	}
	if evs[0].Time.IsZero() || evs[0].ID == 0 {
		t.Fatalf("%+v", evs[0])
	}
	if _, err := SystemEvents().Query(EventQuery{Channel: "Journal-Inexistant/Test"}); err == nil {
		t.Fatal("journal inexistant accepté")
	}
}

func TestIntegrationHostWMI(t *testing.T) {
	h := Host()
	if h.Name == "" || h.Build == 0 || h.User == "" {
		t.Fatalf("%+v", h)
	}
	var rows []struct{ Caption string }
	if err := WMIQuery("", "SELECT Caption FROM Win32_OperatingSystem", &rows); err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	if Uptime() <= 0 {
		t.Fatal("uptime")
	}
	if _, err := GlobalMemory(); err != nil {
		t.Fatal(err)
	}
	fv, err := GetFileVersion(`C:\Windows\System32\kernel32.dll`)
	if err != nil || fv.Company == "" {
		t.Fatal(fv, err)
	}
}

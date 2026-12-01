package cleanup

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSelection(t *testing.T) {
	s := &Selection{Format: Format, Tool: "cadastre", Created: time.Now(), Items: []Item{
		{Path: `C:\Users\a\AppData\Local\Temp\x.tmp`, Risk: RiskGreen, Size: 10, Alloc: 4096},
		{Path: `C:\Users\a\Downloads\setup.exe`, Risk: RiskOrange, Size: 20, Alloc: 8192},
	}}
	if err := s.Validate(); err == nil {
		t.Fatal("orange non confirmé accepté")
	}
	s.Orange = true
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "sel.json")
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	back, err := Load(p)
	if err != nil || len(back.Items) != 2 || back.Alloc() != 12288 {
		t.Fatal(err, back)
	}
	for _, bad := range []string{`C:\`, `C:\Windows\System32\drivers\x.sys`, `C:\pagefile.sys`, `relatif\x`, `D:\$Recycle.Bin\S-1\x`, `C:\Users`} {
		s2 := &Selection{Format: Format, Items: []Item{{Path: bad, Risk: RiskGreen}}}
		if s2.Validate() == nil {
			t.Errorf("%s accepté", bad)
		}
	}
	if (&Selection{Format: Format, Items: []Item{{Path: `C:\x`, Risk: RiskRed}}}).Validate() == nil {
		t.Error("risque rouge accepté")
	}
	off := &Selection{Format: Format, Official: []Official{{Rule: "component-store", Risk: RiskRed}}}
	if off.Validate() == nil {
		t.Error("action officielle rouge sans confirmation acceptée")
	}
	off.Orange = true
	if err := off.Validate(); err != nil {
		t.Error(err)
	}
}

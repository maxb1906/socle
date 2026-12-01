package filet

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/winutil"
)

func sampleReg() *winutil.MemRegistry {
	r := winutil.NewMemRegistry()
	k := `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\S-1-5-21-1`
	r.Set(winutil.HKLM, k, winutil.Value{Name: "ProfileImagePath", Type: winutil.RegExpandSZ, Str: `C:\Users\jdupont`})
	r.Set(winutil.HKLM, k, winutil.DWORD("State", 0))
	r.Set(winutil.HKLM, k, winutil.Value{Name: "Sid", Type: winutil.RegBinary, Bin: []byte{1, 5, 0, 0}})
	r.Set(winutil.HKLM, k, winutil.Value{Name: "Q", Type: winutil.RegQWORD, Int: 1 << 40})
	r.Set(winutil.HKLM, k, winutil.Value{Name: "Multi", Type: winutil.RegMultiSZ, Strs: []string{"a", "b c"}})
	r.Set(winutil.HKLM, k, winutil.SZ("", `défaut "cité" \ ok`))
	r.Set(winutil.HKLM, k+`\Sub`, winutil.SZ("x", "y"))
	return r
}

func TestRegRoundTrip(t *testing.T) {
	r := sampleReg()
	k := `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\S-1-5-21-1`
	data, err := ExportReg(r, winutil.HKLM, k)
	if err != nil {
		t.Fatal(err)
	}
	if data[0] != 0xff || data[1] != 0xfe {
		t.Fatal("BOM")
	}
	text, _ := ExportRegText(r, winutil.HKLM, k)
	for _, want := range []string{`"State"=dword:00000000`, `"Sid"=hex:01,05,00,00`, `@="défaut \"cité\" \\ ok"`, `[HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\S-1-5-21-1\Sub]`} {
		if !strings.Contains(text, want) {
			t.Errorf("export sans %q\n%s", want, text)
		}
	}
	r.DeleteTree(winutil.HKLM, k)
	if err := ImportReg(r, data); err != nil {
		t.Fatal(err)
	}
	v, err := r.Get(winutil.HKLM, k, "ProfileImagePath")
	if err != nil || v.Type != winutil.RegExpandSZ || v.Str != `C:\Users\jdupont` {
		t.Fatal(v, err)
	}
	m, _ := r.Get(winutil.HKLM, k, "Multi")
	q, _ := r.Get(winutil.HKLM, k, "Q")
	d, _ := r.Get(winutil.HKLM, k, "")
	if len(m.Strs) != 2 || m.Strs[1] != "b c" || q.Int != 1<<40 || d.Str != `défaut "cité" \ ok` {
		t.Fatalf("%+v %+v %+v", m, q, d)
	}
	if s, _ := winutil.GetString(r, winutil.HKLM, k+`\Sub`, "x"); s != "y" {
		t.Fatal("sous-clé")
	}
}

func TestParseRegContinuationAndDeletes(t *testing.T) {
	src := "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_CURRENT_USER\\Software\\A]\r\n\"Bin\"=hex:01,02,\\\r\n  03,04\r\n\"Gone\"=-\r\n\r\n[-HKEY_CURRENT_USER\\Software\\B]\r\n"
	ops, err := ParseReg([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 2 || len(ops[0].Values[0].Bin) != 4 || ops[0].Deletes[0] != "Gone" || !ops[1].DeleteKey {
		t.Fatalf("%+v", ops)
	}
	r := winutil.NewMemRegistry()
	r.Set(winutil.HKCU, `Software\A`, winutil.SZ("Gone", "x"))
	r.Set(winutil.HKCU, `Software\B\C`, winutil.SZ("x", "x"))
	if err := ImportReg(r, []byte(src)); err != nil {
		t.Fatal(err)
	}
	if r.Exists(winutil.HKCU, `Software\B`) {
		t.Fatal("B non supprimée")
	}
	if _, err := r.Get(winutil.HKCU, `Software\A`, "Gone"); err == nil {
		t.Fatal("valeur non supprimée")
	}
	if _, err := ParseReg([]byte("pas un reg")); err == nil {
		t.Fatal("en-tête invalide accepté")
	}
}

func TestTrash(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "Users", "ancien")
	os.MkdirAll(filepath.Join(src, "Documents"), 0o755)
	os.WriteFile(filepath.Join(src, "Documents", "a.txt"), []byte("12345"), 0o644)
	tr := &Trash{Root: filepath.Join(base, "Corbeille"), Retention: time.Hour}
	it, err := tr.Put(src, "profil ancien")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) || it.Size != 5 {
		t.Fatal("non déplacé", it.Size)
	}
	items, _ := tr.List()
	if len(items) != 1 || items[0].Label != "profil ancien" {
		t.Fatal(items)
	}
	if exp, _ := tr.Expired(time.Now().Add(2 * time.Hour)); len(exp) != 1 {
		t.Fatal("expiration")
	}
	os.MkdirAll(src, 0o755)
	if _, err := tr.Restore(it.ID); err == nil {
		t.Fatal("conflit non détecté")
	}
	os.Remove(src)
	if _, err := tr.Restore(it.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(src, "Documents", "a.txt")); string(b) != "12345" {
		t.Fatal("contenu")
	}
	if items, _ := tr.List(); len(items) != 0 {
		t.Fatal("corbeille non vidée")
	}
	it2, _ := tr.Put(src, "x")
	if err := tr.Delete(it2.ID); err != nil {
		t.Fatal(err)
	}
	if items, _ := tr.List(); len(items) != 0 {
		t.Fatal("suppression définitive")
	}
}

func TestJournalHistoryUndo(t *testing.T) {
	base := t.TempDir()
	hist := filepath.Join(base, "history.jsonl")
	j, err := NewJournal("purge", filepath.Join(base, "out", "journal.jsonl"), hist)
	if err != nil {
		t.Fatal(err)
	}
	reg := sampleReg()
	key := `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\S-1-5-21-1`
	root, path, _ := winutil.SplitKey(key)
	data, _ := ExportReg(reg, root, path)
	regFile := filepath.Join(base, "k.reg")
	os.WriteFile(regFile, data, 0o600)
	reg.DeleteTree(root, path)
	e, err := j.Record(Entry{Action: "profiles.delete", Target: key, Status: EntryDone, Reversible: true, Undo: &UndoInfo{Kind: "reg", Data: map[string]string{"file": regFile}}})
	if err != nil {
		t.Fatal(err)
	}
	j.Record(Entry{Action: "cache.temp", Status: EntryDone})
	items, _ := History(hist)
	if len(items) != 2 || items[1].ID != e.ID {
		t.Fatal(items)
	}
	it, err := FindHistory(hist, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := UndoCommon(it.Entry, reg, nil); err != nil {
		t.Fatal(err)
	}
	if !reg.Exists(root, path) {
		t.Fatal("clé non restaurée")
	}
	j.Record(Entry{Action: "undo", Status: EntryUndone, Ref: e.ID})
	it, _ = FindHistory(hist, e.ID)
	if !it.Undone {
		t.Fatal("annulation non marquée")
	}
	if err := UndoCommon(Entry{}, reg, nil); !errors.Is(err, ErrIrreversible) {
		t.Fatal(err)
	}
	// renommage
	from, to := filepath.Join(base, "SoftwareDistribution"), filepath.Join(base, "SoftwareDistribution.purge")
	os.Mkdir(to, 0o755)
	if err := UndoCommon(Entry{Reversible: true, Undo: &UndoInfo{Kind: "rename", Data: map[string]string{"from": from, "to": to}}}, reg, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(from); err != nil {
		t.Fatal(err)
	}
	if lines, _ := ReadEntries(filepath.Join(base, "out", "journal.jsonl")); len(lines) != 3 {
		t.Fatal(len(lines))
	}
}

func TestPlanTotals(t *testing.T) {
	p := &Plan{Actions: []Action{
		{ID: "a", Risk: RiskLow, Size: 100, Reversible: false},
		{ID: "b", Risk: RiskMedium, Size: 50, Reversible: true, Reboot: true},
		{ID: "c", Risk: RiskHigh, Size: 1},
	}}
	p.Select([]string{"a", "b"})
	tt := p.Totals()
	if tt.Count != 2 || tt.Size != 150 || tt.MaxRisk != RiskMedium || !tt.Reboot || tt.Irreversible != 1 || !tt.RestorePoint {
		t.Fatalf("%+v", tt)
	}
	f := filepath.Join(t.TempDir(), "plan.json")
	if err := p.Save(f); err != nil {
		t.Fatal(err)
	}
	q, err := LoadPlan(f)
	if err != nil || len(q.SelectedActions()) != 2 {
		t.Fatal(err)
	}
	if HumanSize(1536) != "2 Ko" || HumanSize(3*1024*1024*1024) != "3.0 Go" {
		t.Fatal(HumanSize(1536))
	}
}

package detect

import "testing"

func TestValidRRN(t *testing.T) {
	cases := map[string]bool{
		"85.07.30-033.28": true, // 850730033 → 97 − (850730033 mod 97) = 28
		"85073003328":     true,
		"85.07.30-033.29": false,
		"17.07.30-033.84": true, // naissance après 2000 : 2 + 170730033
		"12.34.56-789.01": false,
		"1234":            false,
	}
	for s, want := range cases {
		if got := ValidRRN(s); got != want {
			t.Errorf("ValidRRN(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestValidIBAN(t *testing.T) {
	cases := map[string]bool{
		"BE68 5390 0754 7034":               true,
		"BE68539007547034":                  true,
		"BE69 5390 0754 7034":               false,
		"NL91 ABNA 0417 1643 00":            true,
		"FR14 2004 1010 0505 0001 3M02 606": true,
		"BE68 5390 0754 703":                false,
	}
	for s, want := range cases {
		if got := ValidIBAN(s); got != want {
			t.Errorf("ValidIBAN(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	text := "Patient 85.07.30-033.28, compte BE68 5390 0754 7034, faux 12.34.56-789.01, jean@exemple.be, tél. 0470 12 34 56."
	ms := Find(text, Options{})
	got := map[Kind]int{}
	for _, m := range ms {
		got[m.Kind]++
		if text[m.Start:m.End] != m.Text {
			t.Errorf("décalage faux pour %+v", m)
		}
	}
	if got[RRN] != 1 || got[IBAN] != 1 || got[Email] != 1 || got[Phone] != 1 {
		t.Fatalf("occurrences = %v (%+v)", got, ms)
	}
	all := Find(text, Options{Kinds: []Kind{RRN}, NoValidate: true})
	if len(all) != 2 {
		t.Fatalf("sans validation : %d RRN, want 2", len(all))
	}
}

func TestMask(t *testing.T) {
	if got := Mask("85.07.30-033.28"); got != "85.**.**-***.28" {
		t.Fatalf("Mask = %q", got)
	}
}

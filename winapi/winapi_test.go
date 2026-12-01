package winapi

import "testing"

func TestParseMultiSZ(t *testing.T) {
	enc := func(s string) []byte {
		var b []byte
		for _, r := range s {
			b = append(b, byte(r), byte(r>>8))
		}
		return b
	}
	got := ParseMultiSZ(enc("USB\\VID_0403\x00COM3\x00\x00"))
	if len(got) != 2 || got[0] != `USB\VID_0403` || got[1] != "COM3" {
		t.Fatalf("%q", got)
	}
	if ParseMultiSZ(nil) != nil {
		t.Fatal("nil")
	}
	if UTF16BytesToString(enc("Abé\x00zz")) != "Abé" {
		t.Fatal("utf16")
	}
}

func TestProductName(t *testing.T) {
	if ProductName(10, 0, 22631, false) != "Windows 11" || ProductName(10, 0, 19045, false) != "Windows 10" ||
		ProductName(10, 0, 20348, true) != "Windows Server 2022" || ProductName(10, 0, 14393, true) != "Windows Server 2016" {
		t.Fatal("libellés")
	}
}

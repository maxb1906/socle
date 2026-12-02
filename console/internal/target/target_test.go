package target

import "testing"

func TestParseList(t *testing.T) {
	ts, err := ParseList([]string{"local, PC-01", "srv.client.local;10.0.0.5", "10.0.0.10-12", "192.168.1.0/30", "pc-01"}, SourceManual)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range ts {
		names = append(names, x.Name)
	}
	want := []string{Local().Name, "PC-01", "SRV", "10.0.0.5", "10.0.0.10", "10.0.0.11", "10.0.0.12", "192.168.1.1", "192.168.1.2"}
	if len(names) != len(want) {
		t.Fatalf("%v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("%d : %s ≠ %s", i, names[i], want[i])
		}
	}
	if !ts[0].Local || ts[2].Host != "srv.client.local" {
		t.Error(ts[0], ts[2])
	}
	for _, bad := range []string{"10.0.0.0/16", "10.0.0.20-10", "bad_name!", "10.0.0.1-10.0.3.1"} {
		if _, err := ParseList([]string{bad}, SourceManual); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

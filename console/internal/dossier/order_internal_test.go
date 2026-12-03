package dossier

import (
	"strings"
	"testing"
)

func TestOrderDomainsKeepsUnknown(t *testing.T) {
	got := orderDomains(map[string]bool{"impression": true, "reseau": true, "securite-windows": true, "audio-visio": true, "": true})
	want := []string{"securite-windows", "reseau", "audio-visio", "impression"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("orderDomains = %v, want %v", got, want)
	}
}

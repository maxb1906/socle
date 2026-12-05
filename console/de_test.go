package console

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestGerman : l'aide de la console existe en allemand.
func TestGerman(t *testing.T) {
	var out, errb bytes.Buffer
	if c := run(context.Background(), []string{"--lang", "de", "help"}, nil, &out, &errb); c != 0 {
		t.Fatalf("code %d %s", c, errb.String())
	}
	if !strings.Contains(out.String(), "Verwendung") {
		t.Fatal(out.String())
	}
}

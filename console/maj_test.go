package console

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestMajUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if c := run(context.Background(), []string{"--lang", "fr", "--data", t.TempDir(), "maj"}, strings.NewReader(""), &out, &errb); c != 7 {
		t.Fatalf("maj sans argument : %d", c)
	}
	out.Reset()
	if c := run(context.Background(), []string{"--lang", "fr", "--data", t.TempDir(), "maj", "verifier", t.TempDir()}, strings.NewReader(""), &out, &errb); c != 3 {
		t.Fatalf("dossier qui n'est pas un bundle : %d", c)
	}
	if c := run(context.Background(), []string{"--lang", "nl", "--data", t.TempDir(), "maj", "etat"}, strings.NewReader(""), &out, &errb); c != 0 || !strings.Contains(out.String(), "Geïnstalleerde versie") {
		t.Fatalf("etat : %d %s", c, out.String())
	}
}

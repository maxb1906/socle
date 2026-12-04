package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type catTool struct {
	ToolFunc
	entries []CatalogEntry
}

func (c catTool) Catalog() []CatalogEntry { return c.entries }

func TestCatalogCommand(t *testing.T) {
	base := ToolFunc{M: Manifest{Tool: "essai", Version: "1.0.0"}, F: func(context.Context, *Request, *Emitter) (*Result, error) { return nil, nil }}
	var out, errb bytes.Buffer
	if c := Main([]string{"catalog", "--json"}, base, &out, &errb); c != ExitUsage {
		t.Fatalf("sans catalogue : %d", c)
	}
	ok := catTool{base, []CatalogEntry{{ID: "ESS-001", Severity: SevHigh, Title: T("Titre", "Title"), Fix: T("Corriger", "Fix")}}}
	out.Reset()
	if c := Main([]string{"catalog", "--json"}, ok, &out, &errb); c != ExitOK {
		t.Fatalf("catalogue : %d %s", c, errb.String())
	}
	var cat Catalog
	if err := json.Unmarshal(out.Bytes(), &cat); err != nil || cat.Tool != "essai" || len(cat.Entries) != 1 || cat.Contract != ContractVersion {
		t.Fatalf("%+v %v", cat, err)
	}
	bad := catTool{base, []CatalogEntry{{ID: "A", Severity: "grave", Title: T("x", "x")}, {ID: "A", Severity: SevLow}}}
	errb.Reset()
	if c := Main([]string{"catalog"}, bad, &out, &errb); c != ExitError || !strings.Contains(errb.String(), "duplicate") || !strings.Contains(errb.String(), "severity") {
		t.Fatalf("invalide : %d %s", c, errb.String())
	}
	if p := CatalogPage("aplomb", "APL/SYS 011"); p != "aplomb/APL_SYS_011.html" {
		t.Error(p)
	}
}

package suite

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// CatalogEntry décrit un constat que l'outil peut produire (page de
// référence par code de constat). Ajout compatible du contrat v2 :
// « <outil> suite catalog --json » est facultatif.
type CatalogEntry struct {
	ID          string   `json:"id" yaml:"id"`
	Severity    Severity `json:"severity" yaml:"severite"` // sévérité par défaut
	Domain      string   `json:"domain,omitempty" yaml:"domaine,omitempty"`
	Title       Text     `json:"title" yaml:"titre"`
	Description Text     `json:"description,omitzero" yaml:"description,omitempty"` // ce qui est vérifié et pourquoi c'est un risque
	Fix         Text     `json:"fix,omitzero" yaml:"correction,omitempty"`          // comment corriger
	Refs        []string `json:"refs,omitempty" yaml:"references,omitempty"`        // liens publics (CIS, Microsoft…)
}

// Catalog est la sortie de « suite catalog --json ».
type Catalog struct {
	Contract string         `json:"contract" yaml:"contrat,omitempty"`
	Tool     string         `json:"tool" yaml:"outil"`
	Version  string         `json:"version,omitempty" yaml:"version,omitempty"`
	Entries  []CatalogEntry `json:"entries" yaml:"constats"`
}

// Cataloger est implémenté par un outil qui publie son catalogue de constats.
type Cataloger interface {
	Catalog() []CatalogEntry
}

// ValidateCatalog vérifie un catalogue : identifiants uniques et valides,
// sévérités connues, titres FR et EN.
func ValidateCatalog(c *Catalog) error {
	if c.Tool == "" {
		return errors.New("catalog: tool missing")
	}
	var errs []error
	seen := map[string]bool{}
	for i, e := range c.Entries {
		switch {
		case e.ID == "" || strings.ContainsAny(e.ID, " /\\"):
			errs = append(errs, fmt.Errorf("catalog: entries[%d]: invalid id %q", i, e.ID))
		case seen[e.ID]:
			errs = append(errs, fmt.Errorf("catalog: duplicate id %q", e.ID))
		}
		seen[e.ID] = true
		if !e.Severity.Valid() {
			errs = append(errs, fmt.Errorf("catalog: %s: invalid severity %q", e.ID, e.Severity))
		}
		if e.Title.FR == "" || e.Title.EN == "" {
			errs = append(errs, fmt.Errorf("catalog: %s: title FR and EN required", e.ID))
		}
	}
	return errors.Join(errs...)
}

// CatalogPage renvoie le chemin relatif de la page de référence d'un
// constat : « <outil>/<id>.html » (caractères hors [A-Za-z0-9._-] remplacés).
func CatalogPage(tool, id string) string {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
				return r
			}
			return '_'
		}, s)
	}
	return clean(tool) + "/" + clean(id) + ".html"
}

func cmdCatalog(args []string, t Tool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("suite catalog", flag.ContinueOnError)
	fs.SetOutput(stderr)
	_ = fs.Bool("json", true, "JSON output (always)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	c, ok := t.(Cataloger)
	var entries []CatalogEntry
	if ok {
		entries = c.Catalog()
	}
	if len(entries) == 0 {
		fmt.Fprintln(stderr, "suite: catalog not provided by this tool")
		return ExitUsage
	}
	m := t.Manifest()
	cat := &Catalog{Contract: ContractVersion, Tool: m.Tool, Version: m.Version, Entries: entries}
	if err := ValidateCatalog(cat); err != nil {
		fmt.Fprintln(stderr, "suite: invalid catalog:", err)
		return ExitError
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cat); err != nil {
		return ExitError
	}
	return ExitOK
}

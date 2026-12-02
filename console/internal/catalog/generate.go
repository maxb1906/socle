package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

// Meta complète une entrée générée (version et contrat d'un exe qui ne peut
// pas être exécuté sur la machine qui construit le bundle).
type Meta struct {
	Version  string
	Contract string
	Source   string
}

// Generate construit le manifeste des exe présents dans dir/<arch>/ ; meta
// donne, par outil, la version, le contrat et l'origine épinglés.
func Generate(dir, suiteVersion, goos string, meta map[string]Meta) (*Manifest, error) {
	m := &Manifest{Suite: suiteVersion, Generated: time.Now().UTC().Truncate(time.Second)}
	for _, arch := range Arches {
		for _, k := range Known() {
			rel := arch + "/" + ExeName(k.ID, goos)
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if _, err := os.Stat(p); err != nil {
				continue
			}
			sum, size, err := suite.FileSHA256(p)
			if err != nil {
				return nil, err
			}
			md := meta[k.ID]
			if md.Contract == "" {
				md.Contract = suite.ContractVersion
			}
			if md.Version == "" {
				return nil, fmt.Errorf("%s: version unknown", k.ID)
			}
			m.Tools = append(m.Tools, Entry{Tool: k.ID, Version: md.Version, Arch: arch, OS: goos, File: rel, SHA256: sum, Size: size,
				Contract: md.Contract, Source: md.Source})
		}
	}
	return m, nil
}

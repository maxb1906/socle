package testbench

import (
	"bytes"
	"embed"
	"io/fs"
	"path"
)

// Records embarque les enregistrements .snmprec du banc (synthétiques,
// structure MIB fidèle) : les tests et le banc des outils les chargent par
// leur nom, sans dépendre de l'emplacement du socle sur le disque.
//
//go:embed testdata/*.snmprec
var Records embed.FS

// LoadRecord charge un enregistrement embarqué par son nom (ex.
// « hp-m404.snmprec »).
func LoadRecord(name string) ([]SNMPRecord, error) {
	b, err := fs.ReadFile(Records, path.Join("testdata", name))
	if err != nil {
		return nil, err
	}
	return ParseSNMPRec(bytes.NewReader(b))
}

// RecordNames liste les enregistrements embarqués.
func RecordNames() []string {
	ents, _ := fs.ReadDir(Records, "testdata")
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

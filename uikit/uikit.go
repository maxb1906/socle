// Package uikit embarque le kit d'interface commun (CSS, JS) et compose le
// système de fichiers servi à la WebView : les assets de l'outil à la racine
// et le kit sous /uikit/.
package uikit

import (
	"embed"
	"errors"
	"io/fs"
	"strings"
)

//go:embed assets
var assets embed.FS

// Assets renvoie le kit (casse.css, casse.js) à la racine.
func Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

// Merge renvoie un FS où "uikit/…" désigne le kit et le reste l'outil.
func Merge(tool fs.FS) fs.FS { return mergedFS{tool: tool, kit: Assets()} }

type mergedFS struct{ tool, kit fs.FS }

func (m mergedFS) Open(name string) (fs.File, error) {
	if name == "uikit" {
		return m.kit.Open(".")
	}
	if rest, ok := strings.CutPrefix(name, "uikit/"); ok {
		return m.kit.Open(rest)
	}
	if m.tool == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("aucun asset")}
	}
	return m.tool.Open(name)
}

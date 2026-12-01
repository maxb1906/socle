package filet

import (
	"errors"
	"fmt"
	"os"

	"github.com/maxb1906/socle/v2/winutil"
)

// ErrIrreversible signale une action qui ne peut pas être annulée.
var ErrIrreversible = errors.New("action irréversible")

// ErrUnknownUndo signale un type d'annulation propre à un outil.
var ErrUnknownUndo = errors.New("type d'annulation non géré par le socle")

// UndoCommon annule les actions des types communs (trash, reg, rename).
// Pour un autre type, renvoie ErrUnknownUndo : l'outil prend le relais.
func UndoCommon(e Entry, reg winutil.Registry, trash *Trash) error {
	if !e.Reversible || e.Undo == nil {
		return ErrIrreversible
	}
	d := e.Undo.Data
	switch e.Undo.Kind {
	case "trash":
		if trash == nil {
			return fmt.Errorf("corbeille non configurée")
		}
		_, err := trash.Restore(d["item"])
		if err != nil {
			return err
		}
		if f := d["reg"]; f != "" {
			return importFile(reg, f)
		}
		return nil
	case "reg":
		if k := d["delete"]; k != "" {
			root, path, err := winutil.SplitKey(k)
			if err != nil {
				return err
			}
			if err := reg.DeleteTree(root, path); err != nil && !errors.Is(err, winutil.ErrNotFound) {
				return err
			}
		}
		return importFile(reg, d["file"])
	case "rename":
		if _, err := os.Lstat(d["from"]); err == nil {
			return fmt.Errorf("%w : %s", ErrConflict, d["from"])
		}
		return os.Rename(d["to"], d["from"])
	}
	return ErrUnknownUndo
}

func importFile(reg winutil.Registry, path string) error {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return ImportReg(reg, b)
}

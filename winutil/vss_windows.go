//go:build windows

package winutil

import (
	"fmt"
	"strings"
)

// Shadow est un cliché instantané VSS.
type Shadow struct {
	ID     string
	Device string // \\?\GLOBALROOT\Device\HarddiskVolumeShadowCopyN
	Volume string // C:\
}

// Path convertit un chemin du volume d'origine en chemin dans le cliché.
func (s Shadow) Path(p string) string {
	if len(p) >= 3 && strings.EqualFold(p[:3], s.Volume) {
		return s.Device + `\` + p[3:]
	}
	return p
}

// CreateShadow crée un cliché accessible au client (administrateur requis),
// par la méthode WMI Win32_ShadowCopy.Create.
func CreateShadow(volume string) (Shadow, error) {
	out, err := WMIExecMethod("", "Win32_ShadowCopy", "Create", map[string]any{"Volume": volume, "Context": "ClientAccessible"}, "ShadowID")
	if err != nil {
		return Shadow{}, err
	}
	if rc := ReturnCode(out); rc != 0 {
		return Shadow{}, fmt.Errorf("Win32_ShadowCopy.Create : code %d", rc)
	}
	id, _ := out["ShadowID"].(string)
	var rows []struct {
		ID           string
		DeviceObject string
	}
	if err := WMIQuery("", fmt.Sprintf("SELECT ID, DeviceObject FROM Win32_ShadowCopy WHERE ID='%s'", id), &rows); err != nil || len(rows) == 0 {
		return Shadow{}, fmt.Errorf("cliché %s introuvable : %w", id, err)
	}
	return Shadow{ID: id, Device: rows[0].DeviceObject, Volume: volume}, nil
}

// Delete supprime le cliché.
func (s Shadow) Delete() error {
	return WMIDeleteInstance("", fmt.Sprintf("Win32_ShadowCopy.ID='%s'", s.ID))
}

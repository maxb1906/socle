//go:build windows

package filet

import (
	"fmt"
	"time"

	"github.com/maxb1906/socle/v2/winutil"
)

const (
	rpModifySettings   = 12
	rpBeginChange      = 100
	errServiceDisabled = 1058
)

// LastRestorePoint renvoie la date du point de restauration le plus récent.
func LastRestorePoint() (time.Time, error) {
	var rows []struct {
		CreationTime string
	}
	if err := winutil.WMIQuery(`root\default`, "SELECT CreationTime FROM SystemRestore", &rows); err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, r := range rows {
		if t, err := parseWMITime(r.CreationTime); err == nil && t.After(last) {
			last = t
		}
	}
	return last, nil
}

// parseWMITime lit une date CIM_DATETIME (20261130153012.123456+060).
func parseWMITime(s string) (time.Time, error) {
	if len(s) < 14 {
		return time.Time{}, fmt.Errorf("date WMI invalide")
	}
	return time.ParseInLocation("20060102150405", s[:14], time.Local)
}

// CreateRestorePoint crée un point de restauration système (méthode WMI
// SystemRestore.CreateRestorePoint, qui appelle SRSetRestorePoint). Windows
// n'en crée qu'un par 24 h : un point récent est alors réutilisé et signalé.
func CreateRestorePoint(desc string) RestorePoint {
	var res RestorePoint
	last, _ := LastRestorePoint()
	if !last.IsZero() && time.Since(last) < 24*time.Hour {
		res.Existing = last
		return res
	}
	out, err := winutil.WMIExecMethod(`root\default`, "SystemRestore", "CreateRestorePoint",
		map[string]any{"Description": desc, "RestorePointType": int32(rpModifySettings), "EventType": int32(rpBeginChange)})
	if err != nil {
		res.Error = err.Error()
		return res
	}
	switch rc := winutil.ReturnCode(out); rc {
	case 0:
		res.Created = true
	case errServiceDisabled:
		res.Disabled = true
	default:
		res.Error = fmt.Sprintf("code %d", rc)
	}
	if res.Created {
		if l, err := LastRestorePoint(); err == nil && !l.After(last) {
			res.Created = false
			res.Error = "aucun nouveau point créé (protection système désactivée ?)"
		}
	}
	return res
}

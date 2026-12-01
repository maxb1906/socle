package discovery

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed data/oui.txt.gz
var ouiGz []byte

var (
	ouiOnce sync.Once
	ouiMap  map[string]string
	ouiDate string
)

func loadOUI() {
	ouiMap = map[string]string{}
	zr, err := gzip.NewReader(bytes.NewReader(ouiGz))
	if err != nil {
		return
	}
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "# date: ") {
			ouiDate = strings.Fields(l)[2]
			continue
		}
		if k, v, ok := strings.Cut(l, "\t"); ok {
			ouiMap[k] = v
		}
	}
}

// Vendor renvoie le constructeur d'une adresse MAC (formats 00:11:22…,
// 00-11-22…, 001122…), ou "" si inconnu.
func Vendor(mac string) string {
	ouiOnce.Do(loadOUI)
	h := strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(mac))
	if len(h) < 6 {
		return ""
	}
	return ouiMap[h[:6]]
}

// OUIDate renvoie la date de la base OUI embarquée.
func OUIDate() string { ouiOnce.Do(loadOUI); return ouiDate }

// OUICount renvoie le nombre de préfixes de la base OUI embarquée.
func OUICount() int { ouiOnce.Do(loadOUI); return len(ouiMap) }

// IsRefused indique une connexion TCP refusée (RST) : l'hôte existe mais
// aucun service n'écoute sur ce port.
func IsRefused(err error) bool { return isRefused(err) }

package bilan

import (
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"
	"github.com/maxb1906/socle/v2/console/edition"
)

// KeyFile est l'identité age de l'intervention, rangée dans annexes/.
const KeyFile = "scelle-identite.agekey"

// InterventionKey crée une identité age propre à l'intervention (quand aucun
// destinataire Scellé n'est configuré) : la clé publique chiffre l'archive
// Scellé, la clé privée reste dans le dossier d'intervention (à protéger, ou
// à retirer avant de transmettre le dossier ; l'export chiffré la protège).
func InterventionKey(dir string) (string, error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return "", err
	}
	body := "# " + edition.Current().Name + " — identité age de l'intervention (archives Scellé)\n# created: " +
		time.Now().UTC().Format(time.RFC3339) + "\n# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"
	if err := os.WriteFile(filepath.Join(dir, KeyFile), []byte(body), 0o600); err != nil {
		return "", err
	}
	return id.Recipient().String(), nil
}

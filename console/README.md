# socle/console — moteur de console commun des suites

Géomètre (audit), Casse (dépannage) et Établi (intervention) sont trois **éditions** de ce moteur
(réorganisation des suites, § 5) : même code, catalogue d'outils, profils, nom, couleur et politique
d'exécution à distance propres.

```go
import "github.com/maxb1906/socle/v2/console"

func main() { console.Main(monEdition(version)) } // console/edition.Edition
```

| Élément | Où |
|---|---|
| Édition (catalogue, profils `fs.FS`, marque, distant par défaut, entrées hors bilan, commandes propres) | `edition/` |
| Registre de tous les outils des suites (une console accepte ceux d'une autre suite présents dans `outils/`) | `edition.Registry` |
| CLI (`run`, `preflight`, `tools`, `profiles`, `targets`, `dossiers`, `config`, `launch`, `gui`) | ce paquet |
| Catalogue et intégrité (`outils/manifest.json`, `outils/<arch>/*.exe`) | `internal/catalog` |
| Profils YAML (`remote`, `local_only`, `confirm`, `forensic`, `post`, enchaînement `{{sortie:<étape>}}`) | `internal/profile`, `internal/orchestrator` |
| Exécution locale et distante (WinRM, `session.ps1`) | `internal/runner` |
| Dossier d'intervention (synthèse HTML/PDF/MD/JSON, ticket, journal chaîné, export) | `internal/dossier`, `internal/audit` |
| Fenêtre (Wails, Svelte 5 ; `frontend/dist` construit et **versionné** pour les consommateurs du module) | `internal/gui`, `frontend/` |
| Construction du bundle d'une suite | `cmd/bundle` |

Codes de sortie de la console : contrat v2 (`CONTRACT.md`) — 0 OK, 1 avertissements, 2 problèmes,
3 erreur d'exécution (dont bilan bloqué), 4 interrompu, 6 refusé (confirmation), 7 mauvaise utilisation.

Après une modification du frontend : `cd console/frontend && npm ci && npm run check && npm run build`,
puis commit de `dist/` (contrôlé en CI). Profils de référence des tests du moteur : `assets/profils/`.

# Contrat « suite » v1 et conventions communes

Ce document est la référence du contrat entre la console **Géomètre** et les outils de la suite (Arpent, Aplomb, Jalon, Relevé, Cadastre, Rodage, Tamis, Scellé, Trousseau). Le paquet Go [`suite`](suite) l'implémente ; [`suite/conformance`](suite/conformance) le vérifie.

## 1. Commandes

### `<outil> suite info --json`

Manifeste de capacités, **sans effet de bord** (aucune écriture, aucun accès réseau) :

```json
{
  "contract": "1",
  "tool": "aplomb", "version": "1.2.0", "arch": "amd64", "os": "windows",
  "domain": "securite-windows",
  "scope": "machine",
  "profiles": [
    {"id": "rapide", "label": {"fr": "Audit complet", "en": "Full audit"},
     "admin": "recommended", "remote": true, "duration_s": 60, "params": {},
     "footprint": {"fr": "Lecture seule…", "en": "Read-only…"}}
  ],
  "outputs": ["html", "md", "json"]
}
```

- `scope` : `machine` | `reseau` | `domaine` | `connectivite`.
- `domain` : `securite-windows`, `reseau`, `connectivite`, `applicatif`, `stockage`, `materiel`, `trafic`, `forensic`, `active-directory`.
- `admin` : `no` | `recommended` | `required`.
- `params` : paramètres acceptés **avec leur valeur par défaut** ; la console les surcharge par `--params`.
- `footprint` : ce que l'exécution laisse ou génère (trafic, charge), affiché à l'écran de confirmation.

Schéma : [`suite/schema/manifest.schema.json`](suite/schema/manifest.schema.json).

### `<outil> suite run`

```
<outil> suite run --profile <id> --out <dossier> --data <dossier>
                  --lang fr|en --report-lang fr|en
                  [--params params.json] [--deadline 600s] --events ndjson [--run-id <id>]
```

Règles impératives :

1. **Jamais d'interface** : ni fenêtre Wails, ni TUI, ni navigateur, ni question interactive.
2. **Événements NDJSON** sur la sortie standard, une ligne par événement : `start` (toujours en premier), `phase`, `progress` (0-100, jamais en recul), `log`, `finding`, `end` (toujours en dernier, avec `status` et `exit`). Schéma : [`suite/schema/event.schema.json`](suite/schema/event.schema.json). Les messages destinés à un humain vont sur la sortie d'erreur.
3. **Tout ce qui est produit va dans `--out`** ; seul ce que l'outil documente va dans `--data` (historique, bases). Les fichiers temporaires vont dans `--data/tmp/<run-id>` (le harnais y redirige `TMP`, `TEMP`, `TMPDIR` et le supprime à la fin) ; le dossier courant est `--out`.
4. **Délai** : `--deadline` est respecté. Le contexte passé à l'outil expire un peu avant (10 % du délai, au plus 15 s) pour lui laisser écrire un résultat partiel ; si l'outil ne rend pas la main au délai, le harnais écrit lui-même un résultat `partial`.
5. **Codes de sortie** : `0` OK, `1` avertissements, `2` problèmes critiques, `3` erreur d'utilisation ou d'exécution, `4` interrompu (délai ou annulation). Le code est celui du statut de `result.json` (`ok`→0, `warn`→1, `fail`→2, `error`→3, `partial`→4).
6. `--run-id` (extension de la v1) : identifiant d'exécution fourni par la console, repris dans les événements et `result.json`.

### `result.json`

Enveloppe commune écrite dans `--out` ; schéma : [`suite/schema/result.schema.json`](suite/schema/result.schema.json).

```json
{
  "contract": "1", "tool": "aplomb", "version": "1.2.0", "profile": "rapide", "run_id": "…",
  "host": {"name": "PC-ACCUEIL", "os": "Windows 11 Pro 24H2 (26100)", "arch": "amd64", "domain": "…"},
  "started": "2026-11-30T10:00:00Z", "ended": "2026-11-30T10:00:52Z",
  "status": "warn",
  "score": 72,
  "summary": {"fr": "…", "en": "…"},
  "counts": {"critical": 1, "high": 3, "medium": 7, "low": 4, "info": 12},
  "findings": [
    {"id": "APL-SMB-001", "severity": "critical",
     "title_key": "smb.v1", "params": {"share": "C$"},
     "title": {"fr": "…", "en": "…"}, "hint": {"fr": "…", "en": "…"},
     "ref": "rapport.html#SMB-001"}
  ],
  "gaps": [{"reason": "not_admin", "impact": {"fr": "…", "en": "…"}}],
  "artifacts": [{"path": "rapport.html", "kind": "report", "sha256": "…", "size": 12345}],
  "extra": {}
}
```

- `findings` : **20 au plus**, triés par sévérité ; `counts` compte **tous** les points d'attention.
- Les points d'attention sont transmis en identifiant + paramètres **et** en texte FR/EN pré-rendu : la console peut produire la synthèse dans l'une ou l'autre langue sans connaître les catalogues des outils.
- `summary` : 3 à 5 lignes, style « résumé ticket ».
- `gaps.reason` : `not_admin`, `not_windows`, `timeout`, `unavailable`, `skipped` ou une raison propre à l'outil.
- `artifacts` : chemins relatifs à `--out` (séparateur `/`), SHA-256 et taille vérifiés par la console au rapatriement ; `kind` : `report`, `data`, `log`, `archive`, `attachment`.
- `extra` : données propres à l'outil, ignorées par la console.

## 2. Implémenter le contrat

```go
import "github.com/maxb1906/socle/suite"

func main() {
	if suite.IsSuiteCommand(os.Args[1:]) { // avant toute interface
		os.Exit(suite.Main(os.Args[2:], monOutil{}, os.Stdout, os.Stderr))
	}
	…
}

type monOutil struct{}

func (monOutil) Manifest() suite.Manifest { … }
func (monOutil) Run(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
	em.Phase("collecte", suite.T("Collecte", "Collection"))
	…
	return &suite.Result{Status: suite.StatusWarn, Summary: …, Findings: …}, nil
}
```

`suite.Main` analyse les options, valide le profil, crée `--out` et `--data`, redirige le dossier temporaire, émet `start` et `end`, applique le délai, récupère une panique (statut `error`), complète l'enveloppe (contrat, outil, version, hôte, horodatages), trie et borne les points d'attention, calcule les compteurs s'ils manquent, hache les artefacts (tous les fichiers de `--out` si la liste est vide), valide et écrit `result.json`.

Un exe **graphique** (`-H windowsgui`) lancé en mode suite écrit ses événements dans les poignées héritées (tube) : aucun appel à `AttachConsole` n'est nécessaire, et il ne faut surtout pas en ouvrir une.

## 3. Conformité

Dans les tests de chaque outil :

```go
func TestSuiteConformance(t *testing.T) {
	exe := conformance.Build(t, ".", "")
	conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "aplomb"})
}
```

En CI Windows, sur l'exe réellement publié :

```
go run github.com/maxb1906/socle/cmd/suitecheck@v0.1.0 -tool aplomb -- dist/aplomb-windows-amd64.exe
```

Le kit vérifie : manifeste valide et sans effet de bord ; codes 3 sur erreur d'utilisation ; NDJSON valide, `start` en premier et `end` en dernier avec le code de sortie réel ; `result.json` valide, cohérent avec le code de sortie, artefacts présents avec la bonne empreinte ; **aucune écriture hors `--out`/`--data`** (HOME, USERPROFILE, APPDATA, LOCALAPPDATA, ProgramData, TEMP, XDG_* et le dossier courant redirigés vers un bac à sable qui doit rester vide ; dossier de l'exe inchangé) ; **pas de fenêtre** (aucune donnée WebView2 créée, exécution terminée seule) ; en option, interruption par délai court (code 4, statut `partial`). Un outil non conforme est grisé dans la console avec la raison.

## 4. Conventions communes de la suite

| Sujet | Convention |
|---|---|
| Version | injectée au build par `-ldflags "-X main.version=<v>"` (sans « v ») ; exception documentée quand le paquet `main` importe déjà un paquet `version` |
| Build Windows | `go build` (pas le CLI Wails) avec `-tags desktop,production`, `CGO_ENABLED=0`, `-trimpath` ; `-H windowsgui` pour les outils dont l'exe est graphique ; icône, manifeste et version par `tools/winres` (`.syso`) |
| Architectures | `windows/amd64` et `windows/arm64` |
| Archives de release | GoReleaser : `<outil>_<version>_windows_<arch>.zip` contenant l'exe, `LICENSE` et les README, plus `SHA256SUMS` |
| Données | `<outil>-data/` à côté de l'exe (`--data`, variable `<OUTIL>_DATA`), repli sur le dossier temporaire si non inscriptible ; cache WebView2 dans `<outil>-data/webview2` ; **rien ailleurs** (ni `%APPDATA%`, ni `%LOCALAPPDATA%`, ni `%ProgramData%`) |
| Configuration | `<outil>-data/config.yaml`, clés communes `technician`, `lang`, `report_lang`, `issuer` (paquet [`config`](config)) |
| Traductions | `assets/i18n/<langue>.json`, FR + EN, mêmes clés et variables (paquet [`i18n`](i18n), `CheckComplete` dans un test) |
| Journal d'actions | JSON Lines chaîné par SHA-256 (paquet [`journal`](journal), même principe que Scellé) |
| Codes de sortie | 0 OK, 1 avertissements, 2 critique, 3 erreur d'utilisation/exécution, 4 interrompu |
| Dépendances | Go pur, versions publiées depuis au moins deux semaines |

## 5. Versions du contrat

`contract` vaut `"1"`. Toute modification incompatible incrémente ce numéro ; la console accepte une plage de versions et grise les outils hors plage. Les ajouts compatibles (champ facultatif, nouvelle raison de lacune) ne changent pas le numéro.

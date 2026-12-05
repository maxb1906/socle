# Contrat « suite » v2 et conventions communes

Ce document est la référence du contrat entre les consoles **Géomètre** (audit), **Casse** (dépannage) et **Établi** (intervention) et **tous** leurs outils : Arpent, Aplomb, Relevé, Cadastre, Trousseau (audit) ; Presse, Trame, Mire, Jalon, Tamis, Rodage, Loupe (dépannage) ; Baluchon, Équerre, Purge, Scellé (intervention) ; Feuillet (produit autonome, lançable depuis Casse et Établi).

Le paquet Go [`suite`](suite) l'implémente ; [`suite/conformance`](suite/conformance) le vérifie. Les consoles lisent encore le contrat **1** le temps de la migration (`suite.AcceptedContracts`).

## 1. Codes de sortie (uniques pour les trois suites)

| Code | Sens | Statut de `result.json` |
|---|---|---|
| 0 | OK | `ok` |
| 1 | Avertissements | `warn` |
| 2 | Problèmes / non conforme | `fail` |
| 3 | Erreur d'exécution | `error` |
| 4 | Interrompu (délai, annulation pendant l'exécution) | `partial` |
| 5 | Droits insuffisants | `denied` |
| 6 | Action refusée (confirmation non donnée) | `refused` |
| 7 | Mauvaise utilisation (arguments) | — (pas de résultat) |
| 8 | Redémarrage requis | `ok`/`warn` + `reboot_required: true` |

- Un échec reste prioritaire sur le redémarrage : `fail` + `reboot_required` → **2**.
- **Changement incompatible** pour Casse : la mauvaise utilisation passe de **4** à **7**. Les outils de Casse acceptent `--legacy-exit-codes` pendant une version (7 → 4, 8 → 0).
- Pour Géomètre (contrat 1), seule la mauvaise utilisation change (3 → 7) ; pour Établi, « annulé » devient 4 (interrompu) et « redémarrage requis » passe de 5 à 8.

## 2. Interface machine (obligatoire pour tous les outils)

### `<outil> suite info --json`

Manifeste de capacités, **sans effet de bord** (aucune écriture, aucun accès réseau) :

```json
{
  "contract": "2",
  "tool": "presse", "version": "2.0.0", "arch": "amd64", "os": "windows",
  "domain": "impression", "scope": "machine",
  "profiles": [
    {"id": "local", "label": {"fr": "Impression du poste", "nl": "Afdrukken op deze pc", "en": "Local printing"},
     "admin": "recommended", "remote": false, "duration_s": 30, "params": {},
     "footprint": {"fr": "Lecture seule…", "en": "Read-only…"}}
  ],
  "outputs": ["html", "json", "txt"]
}
```

- `scope` : `machine` | `reseau` | `domaine` | `connectivite`.
- `domain` : libre, par exemple `securite-windows`, `reseau`, `connectivite`, `applicatif`, `stockage`, `materiel`, `trafic`, `forensic`, `active-directory`, `impression`, `peripheriques`, `ecrans`, `poste`, `migration`, `conformite`, `nettoyage`, `bureautique`.
- `admin` : `no` | `recommended` | `required`.
- `params` : paramètres acceptés **avec leur valeur par défaut** ; la console les surcharge par `--params`.
- `footprint` : ce que l'exécution laisse ou génère, affiché à l'écran de confirmation.

Schéma : [`suite/schema/manifest.schema.json`](suite/schema/manifest.schema.json).

### `<outil> suite run`

```
<outil> suite run --profile <id> --out <dossier> --data <dossier>
                  --lang fr|nl|en|de --report-lang fr|nl|en|de
                  [--params params.json] [--deadline 600s] [--events ndjson|none] [--run-id <id>]
```

Règles impératives :

1. **Jamais d'interface** : ni fenêtre, ni TUI, ni navigateur, ni question. Une action en écriture n'est exécutée que si le profil le prévoit **et** que la console a obtenu la confirmation (paramètre `apply: true`) ; sinon l'outil simule, ou refuse (`refused`, code 6).
2. **Événements NDJSON** sur la sortie standard : `start` (toujours en premier), `phase`, `progress` (0-100, jamais en recul), `log`, `finding`, `end` (toujours en dernier, avec `status` et `exit` de 0 à 8). Schéma : [`suite/schema/event.schema.json`](suite/schema/event.schema.json). Les messages humains vont sur la sortie d'erreur.
3. **Tout ce qui est produit va dans `--out`** ; seul ce que l'outil documente va dans `--data`. Temporaires dans `--data/tmp/<run-id>` (supprimé à la fin) ; le dossier courant est `--out`.
4. **Délai** : `--deadline` respecté ; le contexte de l'outil expire un peu avant (10 %, au plus 15 s) pour écrire un résultat partiel.
5. **Codes de sortie** du § 1 ; le code est celui de `result.json` (`Result.ExitCode()`).

### `<outil> suite catalog --json` (facultatif, ajout compatible de décembre 2026)

Catalogue des constats que l'outil peut produire, **sans effet de bord**, pour les pages de référence par code de
constat ([`tools/refconstats`](tools/refconstats)). Un outil qui ne le fournit pas répond code 7.

```json
{"contract": "2", "tool": "aplomb", "version": "2.1.0",
 "entries": [{"id": "APL-SYS-012", "severity": "medium", "domain": "systeme",
   "title": {"fr": "Mises à jour Windows en retard", "nl": "…", "en": "…"},
   "description": {"fr": "…"}, "fix": {"fr": "…"}, "refs": ["https://…"]}]}
```

Identifiants identiques à ceux des constats de `result.json` ; titres FR et EN obligatoires ; sévérité par défaut.
Avec `socle/cli` : champ `Tool.Catalog` ; avec `suite.Main` : implémenter `suite.Cataloger`. Tant qu'un outil ne le
fournit pas, son catalogue peut être déposé au format YAML dans [`referentiel/constats/`](referentiel/constats).

## 3. Interface humaine (options communes)

Toutes les commandes CLI des outils acceptent : `--json`, `--html`, `--ticket`, `--lang fr|nl|en`, `--yes`, `--dry-run`, `--quiet`, `--version`, `--help` (forme reprise de Casse ; paquet [`app`](app)), plus `--data` (dossier de données). Les outils à commandes d'Établi ([`cli`](cli)) ont la forme `--json`, `--out`, `--profile`, `--dry-run|--apply`, `--lang`, `--quiet`, `--contract`.

## 4. Rapport unique : `result.json` v2

Enveloppe commune écrite dans `--out` ([`suite/schema/result.schema.json`](suite/schema/result.schema.json)) : l'enveloppe du contrat 1, plus le **journal** des actions et le **ticket**.

```json
{
  "contract": "2", "tool": "purge", "version": "2.0.0", "profile": "simulation", "run_id": "…",
  "host": {"name": "PC-ACCUEIL", "os": "Windows 11 Pro 24H2 (26100)", "arch": "amd64", "domain": "…"},
  "started": "2026-12-01T10:00:00Z", "ended": "2026-12-01T10:00:52Z",
  "status": "warn", "reboot_required": false,
  "summary": {"fr": "…", "nl": "…", "en": "…"},
  "counts": {"critical": 0, "high": 1, "medium": 3, "low": 2, "info": 4},
  "findings": [
    {"id": "cache.wu", "severity": "medium", "title": {"fr": "…", "nl": "…", "en": "…"},
     "hint": {"fr": "…", "en": "…"}, "ref": "report.html#cache-wu", "link": "purge:cache.wu"}
  ],
  "gaps": [{"reason": "not_admin", "impact": {"fr": "…", "en": "…"}}],
  "artifacts": [{"path": "report.html", "kind": "report", "sha256": "…", "size": 12345}],
  "journal": [
    {"time": "…", "tool": "purge", "plan": "cache", "action": "cache.wu", "phase": "done", "target": "C:\\Windows\\SoftwareDistribution", "backups": ["…"]}
  ],
  "ticket": ["purge 2.0.0 — PC-ACCUEIL — 2026-12-01 10:00", "Statut : avertissements", "…", "…", "…"],
  "extra": {}
}
```

- `findings` : 20 au plus, triés par sévérité ; `counts` compte **tous** les points.
- Textes pré-rendus (`summary`, `title`, `hint`, `impact`, `label`) : `fr` et `en` obligatoires, `nl` attendu (repli `nl → en → fr` à la lecture tant qu'un catalogue n'est pas traduit) ; le **résumé** doit exister en néerlandais (vérifié par le kit).
- `journal` : actions effectuées (`phase` : `simulated`, `refused`, `confirmed`, `backup`, `done`, `failed`) — `[]` pour un outil en lecture seule. C'est le journal de [`safety`](safety) ; il remplace le `journal.jsonl` et le `manifest.json` d'Établi.
- `ticket` : **5 à 10 lignes**, dans la langue du rapport, à coller dans un ticket ; construit par `suite.Main` si l'outil n'en fournit pas.
- `link` (facultatif) : renvoi vers l'action d'un autre outil (`purge:cache.wu`).
- `checks` (facultatif, ajout compatible de décembre 2026) : **tous** les contrôles exécutés, sans limite de nombre, avec leur verdict `pass`, `fail` ou `na` (`[{"id": "APL-SMB-003", "status": "pass"}]`), identifiants identiques à ceux des constats. La console s'en sert pour la correspondance CyFun/NIS2 ([`referentiel`](referentiel)) : sans `checks`, un contrôle absent des 20 constats listés reste « indéterminé » quand `counts` dépasse 20.
- `artifacts` : chemins relatifs à `--out`, SHA-256 et taille vérifiés par la console.
- `extra` : données propres à l'outil (pour les outils à commandes : `schema`, `command`, `mode`, `user`, `admin`, `data`).
- Le rapport natif détaillé (`report.json`/`report.html` de forme Casse, `report.html` d'Établi, rapports de Géomètre) est un **rendu** du même modèle (`report.Report.ToResult`).

## 5. Garde-fou d'écriture unique

Lecture seule par défaut. Toute écriture passe par [`safety`](safety) : **simulation → récapitulatif → confirmation → journal**, sauvegarde préalable déclarable (l'action n'est pas exécutée si la sauvegarde échoue). Pour les opérations lourdes sur le poste, [`safety/filet`](safety/filet) ajoute le **point de restauration**, l'**export `.reg`** des clés modifiées, la **corbeille** (7 jours) et l'**annulation**.

## 6. Langues

FR / NL / EN partout : catalogues `fr.json`, `nl.json`, `en.json` ([`i18n`](i18n) : variables `fmt`, détection de la langue de Windows ; [`i18n/named`](i18n/named) : variables `{nom}`), tests de complétude (`Missing`, `FormatMismatch`, `CheckComplete`).

**Allemand (DE), facultatif** : un outil qui fournit `de.json` l'annonce dans son manifeste (`"langs": ["de"]`, rempli par `cli` et `app` d'après les catalogues chargés) et accepte `--lang de` / `--report-lang de` ; ses `Text` portent `de` (`suite.T4`). Repli : `de → en → fr` (`Text.In`, `i18n`, `i18n/named`). `suite.ValidLang` accepte `de` ; la console ne transmet `de` qu'à un outil qui l'annonce (`suite.RunLang`), sinon `en`. Un catalogue `de.json` présent doit être complet (même contrôle que NL) ; absent, il n'est pas exigé.

## 7. Données

Tout dans `<outil>-data/` à côté de l'exe, ou dans `--data` fourni par la console ([`datadir`](datadir) : option `--data`, variable `<OUTIL>_DATA`). Repli sur `%LOCALAPPDATA%\<outil>-data` **seulement** si le support est en lecture seule, puis sur le dossier temporaire. Journal dans `<outil>-data/journal`, cache WebView2 dans `<outil>-data/webview2`, configuration dans `<outil>-data/config.yaml` (clés communes `technician`, `lang`, `report_lang`, `issuer` : paquet [`config`](config)). Rien d'autre dans `%APPDATA%`, `%LOCALAPPDATA%` ou `%ProgramData%`, sauf exception documentée par l'outil (corbeille de Purge sur le volume système, voir son README).

## 8. Disposition livrée

Celle de Géomètre, pour les trois suites et le bundle complet :

```
<Suite>/
  <console>.exe              geometre.exe | casse.exe | etabli.exe
  outils/
    manifest.json            outil, version, architecture, SHA-256, taille, contrat
    amd64/<outil>.exe …
    arm64/<outil>.exe …
  <console>-data/            config.yaml, profils/, outils/<outil>/ (--data), dossiers/, journal/, webview2/
```

Une console accepte les outils d'une autre suite s'ils sont présents dans `outils/` (bundle `suite-complete`).

## 9. Conformité

Dans les tests de chaque outil :

```go
func TestSuiteConformance(t *testing.T) {
	exe := conformance.Build(t, ".", "")
	conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "presse"})
}
```

En CI Windows, sur l'exe publié :

```
go run github.com/maxb1906/socle/v2/cmd/suitecheck@v2.0.0 -tool presse -- dist/presse.exe
```

Le kit vérifie : manifeste valide, contrat 2, sans effet de bord ; **code 7** sur erreur d'utilisation ; NDJSON valide (`start` en premier, `end` en dernier avec le code réel, 0 à 8) ; exécution en **néerlandais** (`--lang nl --report-lang nl`) ; `result.json` v2 valide (journal, ticket de 5 à 10 lignes, résumé NL), cohérent avec le code de sortie, artefacts présents avec la bonne empreinte ; **aucune écriture hors `--out`/`--data`** (HOME, USERPROFILE, APPDATA, LOCALAPPDATA, ProgramData, TEMP, XDG_* et dossier courant redirigés vers un bac à sable qui doit rester vide ; dossier de l'exe inchangé ; seuls sont tolérés les fichiers que Windows écrit lui-même dans `%ProgramData%\Microsoft\Windows\UUS` quand un outil interroge Windows Update) ; **pas de fenêtre** ; en option, interruption par délai court (code 4, statut `partial`) ; si `suite catalog` est fourni, catalogue valide, outil identique au manifeste, sans effet de bord. Un outil non conforme est grisé dans la console avec la raison.

## 10. Conventions de build

| Sujet | Convention |
|---|---|
| Version | injectée au build (`-X main.version=…` ou `-X …/buildinfo.Version=…`) |
| Build Windows | `go build -trimpath`, `CGO_ENABLED=0`, balises `desktop,production` pour Wails ; ressources (icône, manifeste, version) par `.syso` |
| Architectures | `windows/amd64` et `windows/arm64` (Arpent : amd64 seulement, gopacket) |
| Archives | `<outil>_<version>_windows_<arch>.zip` (exe, `LICENSE`, README) + `SHA256SUMS` |
| Licence | GPL-3.0 ; dépendances MIT/BSD/Apache/ISC/MPL uniquement |
| Zéro réseau | Feuillet et les paquets du socle qu'il importe (`make zeronet`) |

## 11. Versions du contrat

`contract` vaut `"2"`. Toute modification incompatible incrémente ce numéro ; la console accepte une plage (`AcceptedContracts`) et grise les outils hors plage. Les ajouts compatibles (champ facultatif, nouvelle raison de lacune) ne changent pas le numéro.

| Version | Changements |
|---|---|
| 1 | Géomètre : manifeste, `suite run`, NDJSON, `result.json`, codes 0–4 |
| 2 | Trois suites : codes 0–8 (usage 3 → 7), FR/NL/EN, `journal`, `ticket`, `reboot_required`, statuts `denied`/`refused`, `link` ; `manifest.json` d'Établi et `report-v1` de Casse absorbés |
| 2 (ajouts compatibles) | `checks` facultatif dans `result.json` ; lacune `crash` et artefact `plantage.txt` quand l'outil panique ([`crash`](crash)) ; `suite catalog --json` facultatif ; option commune `--data` des outils à commandes (décembre 2026) ; langue facultative `de` (`Text.de`, `Manifest.langs`) |

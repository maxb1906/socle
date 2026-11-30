# Socle

Module Go partagé par les outils de la suite **Géomètre** (Arpent, Aplomb, Jalon, Relevé, Cadastre, Rodage, Tamis, Scellé, Trousseau) et par la console [Géomètre](https://github.com/maxb1906/geometre).

[English version](README.en.md)

| Paquet | Rôle |
|---|---|
| [`suite`](suite) | Contrat « suite » v1 : manifeste (`suite info --json`), exécution (`suite run`), événements NDJSON, enveloppe `result.json`, schémas JSON, codes de sortie. `suite.Main` fait tout le travail commun ; l'outil fournit son manifeste et sa fonction `Run`. |
| [`suite/conformance`](suite/conformance) | Kit de conformité exécuté en CI par chaque outil (et par Géomètre) ; aussi en ligne de commande : [`cmd/suitecheck`](cmd/suitecheck). |
| [`i18n`](i18n) | Catalogues de traduction JSON FR/EN (jusqu'ici copiés entre dépôts). |
| [`config`](config) | Forme commune de `config.yaml` (technicien, langues, émetteur) et sa répercussion dans la configuration de chaque outil. |
| [`journal`](journal) | Journal d'actions chaîné par SHA-256 (même principe que Scellé). |

**Le contrat et les conventions de la suite sont décrits dans [CONTRACT.md](CONTRACT.md).**

## Utilisation

```sh
go get github.com/maxb1906/socle@latest
```

```go
if suite.IsSuiteCommand(os.Args[1:]) {
	os.Exit(suite.Main(os.Args[2:], monOutil{}, os.Stdout, os.Stderr))
}
```

Vérifier un exe :

```sh
go run github.com/maxb1906/socle/cmd/suitecheck@latest -tool aplomb -- ./aplomb.exe
```

## Développement

```sh
make all     # gofmt, vet (Linux et Windows), tests avec détecteur de courses
```

Go pur, sans CGO ; dépendances : `golang.org/x/sys` (Windows) et `gopkg.in/yaml.v3`.

## Licence

[GPL-3.0](LICENSE).

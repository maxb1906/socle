# Socle

**Module Go commun aux trois suites — [Géomètre](https://github.com/maxb1906/geometre) (audit), [Casse](https://github.com/maxb1906/casse) (dépannage), [Établi](https://github.com/maxb1906/etabli) (intervention) — et à [Feuillet](https://github.com/maxb1906/feuillet).**

**Français** · [English](README.en.md)

Module `github.com/maxb1906/socle/v2` (v2 : réorganisation des suites, décembre 2026). **Le contrat commun des outils est décrit dans [CONTRACT.md](CONTRACT.md)** (codes de sortie 0 à 8, `suite info/run`, `result.json` v2, FR/NL/EN, données `<outil>-data/`) ; le cahier des charges de la réorganisation est dans [docs/REORGANISATION.md](docs/REORGANISATION.md).

| Paquet | Rôle |
|---|---|
| [`suite`](suite), [`suite/conformance`](suite/conformance), [`cmd/suitecheck`](cmd/suitecheck) | Contrat suite v2 : manifeste, exécution, événements NDJSON, `result.json` v2 (journal, ticket, redémarrage), schémas ; kit de conformité (CI de chaque outil). |
| [`console`](console) | **Moteur de console commun** : Géomètre, Casse et Établi en sont trois éditions ([`console/edition`](console/edition)) ; bilans, cibles, local et distant (WinRM), dossier d'intervention, fenêtre, outil `bundle`. |
| [`app`](app), [`cli`](cli) | Squelettes d'outil (GUI Wails ou WebView2 sans réseau, CLI headless, `suite info/run` automatiques). |
| [`report`](report), [`safety`](safety), [`cleanup`](cleanup) | Rapports (JSON, HTML, ticket) ; écritures sous garde-fou (simulation → récapitulatif → confirmation → journal, filet) ; format d'échange Cadastre → Purge. |
| [`i18n`](i18n), [`config`](config), [`journal`](journal), [`datadir`](datadir) | Traductions FR/NL/EN, configuration commune, journal chaîné, dossier de données à côté de l'exe. |
| [`winutil`](winutil), [`winapi`](winapi), [`winlite`](winlite), [`eventlog`](eventlog), [`discovery`](discovery), [`smbprobe`](smbprobe), [`buildinfo`](buildinfo), [`testbench`](testbench), [`uikit`](uikit) | Windows, journaux d'événements, découverte réseau, négociation SMB, banc de test, interface. |
| [`crash`](crash) | Rapport local de plantage des outils (panique et erreur fatale), sans télémétrie, joint au dossier d'intervention. |
| [`vulndb`](vulndb) | Base réduite de vulnérabilités (KEV CISA, plages NVD) embarquée, comparaison de versions, `Match` ; générée au build par `vulndb/gen` / `tools/vulngen` (seul code réseau, jamais dans un outil livré). |
| [`drawio`](drawio) | Écriture de schémas diagrams.net (`.drawio`, XML non compressé) : `Graph`, `Node`, `Edge`, `Group`, `Write` ; disposition en grille. Partagé par Arpent (`topo --drawio`) et Épure. |
| [`detect`](detect) | Détecteurs de données personnelles (registre national et IBAN avec contrôle modulo 97, courriel, téléphone) partagés par Feuillet et les audits. |

**Feuillet reste zéro réseau** : `make zeronet` contrôle les paquets du socle qu'il importe.

## Utilisation

```sh
go get github.com/maxb1906/socle/v2@latest
go run github.com/maxb1906/socle/v2/cmd/suitecheck@latest -tool aplomb -- ./aplomb.exe
```

## Développement

```sh
make all     # gofmt, vet (Linux et Windows), tests, lint, zéro réseau, compilation Windows
```

Go pur, sans CGO. La fenêtre de la console (Svelte 5) est construite dans `console/frontend/dist` et versionnée (voir [console/README.md](console/README.md)).

## Licence

[GPL-3.0](LICENSE).

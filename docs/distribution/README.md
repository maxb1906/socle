# Distribution winget et Scoop

`tools/distrib` génère **hors ligne** les manifestes d'une release à partir de [`distrib.yaml`](distrib.yaml) et
du `SHA256SUMS` de la release : rien n'est téléchargé ni soumis.

```
go run ./tools/distrib -paquet feuillet -version 2.1.0 -sums ../feuillet/dist/SHA256SUMS -out dist/distrib
```

Sortie :

- `dist/distrib/winget/manifests/m/Maxb1906/Feuillet/2.1.0/` : manifeste winget 1.6 en plusieurs fichiers
  (version, installer, locale par défaut fr-FR, locales en-US et nl-NL). Installeur `zip` contenant un exe
  `portable` (alias de commande), x64 et arm64. À soumettre par une pull request à `microsoft/winget-pkgs`
  (après `winget validate --manifest <dossier>` et `winget install --manifest <dossier>` sur une VM).
- `dist/distrib/scoop/bucket/feuillet.json` : manifeste Scoop (64bit et arm64, `bin`, raccourci, `persist` du
  dossier `<outil>-data`, `checkver` et `autoupdate` sur les releases GitHub). À déposer dans un dépôt « bucket »
  (par exemple `maxb1906/scoop-suites`).

## Prérequis de la release

Chaque paquet doit publier `<paquet>-<version>-windows-amd64.zip` et `…-arm64.zip`, exe principal **à la racine**
de l'archive, et leurs empreintes dans le `SHA256SUMS` de la release (comme `casse/tools/pack`). Un autre nom
d'archive se déclare par `archive:` dans `distrib.yaml` (`{paquet}`, `{version}`, `{arch}`).

## Limites connues

- Exes non signés tant que la signature (SignPath) n'est pas en place : SmartScreen avertit, et les
  validateurs de `winget-pkgs` peuvent demander des explications.
- winget installe les paquets portables dans `%LOCALAPPDATA%\Microsoft\WinGet\Packages\…` : le dossier
  `<outil>-data` y est créé à côté de l'exe (inscriptible par l'utilisateur) ; il est supprimé par
  `winget uninstall`, contrairement à Scoop (`persist`).

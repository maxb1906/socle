# Catalogues de constats (provisoires)

Un fichier YAML par outil, au format `suite.Catalog` (clés françaises) :

```yaml
outil: aplomb
constats:
  - id: APL-SYS-012          # identifiant exact du constat dans result.json
    severite: medium         # critical | high | medium | low | info
    domaine: systeme
    titre: {fr: "…", nl: "…", en: "…"}
    description: {fr: "…", nl: "…", en: "…"}   # facultatif
    correction: {fr: "…", nl: "…", en: "…"}    # facultatif
    references: ["https://…"]
```

Ils servent à `make constats` (générateur `tools/refconstats`) tant que l'outil ne publie pas son catalogue par
`<outil> suite catalog --json`. Dès qu'il le fait, exporter ce JSON et le passer au générateur
(`make constats CATALOGUES="catalog-aplomb.json"`) : il remplace le YAML du même outil.

Le site généré (`dist/constats/`) peut être livré à côté de la console dans `constats/` (lecture hors ligne : la
synthèse lie chaque constat à sa page) ou publié par Maxime (`constats_url` dans `config.yaml` de la console).

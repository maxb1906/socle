# CLAUDE.md — Socle

Module partagé de la suite Géomètre. **Référence : [CONTRACT.md](CONTRACT.md)** (contrat suite v1 et conventions communes) et le cadrage de la console : https://github.com/maxb1906/geometre/blob/main/docs/STRUCTURE.md.

- Module `github.com/maxb1906/socle`, Go pur, `CGO_ENABLED=0`, `go 1.26.0` dans go.mod (compatible avec tous les outils).
- Toute modification incompatible du contrat incrémente `suite.ContractVersion` et se décide dans le journal du cadrage de Géomètre.
- Dépendances : bibliothèque standard d'abord ; versions publiées depuis au moins deux semaines.
- Avant de pousser : `make all`. Versions publiées par tag `vX.Y.Z` (les outils épinglent une version).

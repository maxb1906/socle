---
projet: Réorganisation des suites Géomètre / Casse / Établi
type: cadrage de migration
statut: à réaliser
date: 2026-12-01
suites: ["[[Géomètre]]", "[[Casse]]", "[[Établi]]"]
depots: [geometre, casse, etabli, socle, arpent, aplomb, jalon, releve, cadastre, rodage, tamis, scelle]
---

# Réorganisation des suites : Audit, Dépannage, Intervention

> Objectif : rendre les trois suites cohérentes. Chaque outil est rangé selon **la question à laquelle il répond**, et toutes les suites partagent **un seul contrat** et **un seul moteur de console**.
> Ce fichier sert de cahier des charges à Claude Code sur la devbox ; les cases sont à cocher au fil de l'eau.

## 0. Constat de départ (01/12/2026)

| Suite | Dépôt | Outils actuels | Thème annoncé |
|---|---|---|---|
| Géomètre | `geometre` (+ un dépôt par outil, module partagé `socle`) | Arpent, Aplomb, Jalon, Rodage, Cadastre, Relevé, Scellé, Tamis, Trousseau (sans dépôt) | Audit infra / sécurité |
| Établi | `etabli` (monorepo) | Baluchon, Loupe, Équerre, Purge | Poste utilisateur, dépannage, migration |
| Casse | `casse` (monorepo) | Presse, Trame, Mire, Feuillet | Impression, périphériques, bureautique |

Problèmes :
- Géomètre mélange audit (Arpent, Aplomb), dépannage (Jalon, Tamis, Rodage) et forensic (Scellé).
- Établi mélange dépannage (Loupe) et opérations sur le poste (Baluchon, Purge).
- Casse est rangée par **type de matériel** et non par **usage**.
- Les trois suites ont des contrats différents (voir § 4).

## 1. Principe de classement

| Suite | Question | Caractéristiques |
|---|---|---|
| **Audit** | « Dans quel état est ce parc ? » | pas de symptôme, intervention planifiée, **lecture seule**, distant possible, rapport remis au client |
| **Dépannage** | « Pourquoi ça ne marche pas ? » | un symptôme, devant l'utilisateur, local, **résumé ticket**, petites réparations sous garde-fou |
| **Intervention** | « Je fais une opération encadrée sur ce poste » | migration, remise, nettoyage, incident ; **modifie le poste ou conserve des preuves** ; livrable formel (PV de remise, fiche de scellé, journal d'actions) |

## 2. Nouvelle répartition

| Suite | Nom | Outils | Mouvements |
|---|---|---|---|
| **Audit** | **Géomètre** (inchangé) | Arpent, Aplomb, Trousseau, Relevé, Cadastre | sortent : Jalon, Tamis, Rodage, Scellé |
| **Dépannage** | **Casse** (inchangé ; « la casse » = ce qui est cassé) | Presse, Trame, Mire, **Jalon, Tamis, Rodage, Loupe** | entrent : Jalon, Tamis, Rodage (de Géomètre), Loupe (d'Établi) ; sort : Feuillet |
| **Intervention** | **Établi** (inchangé) | Baluchon, Équerre, Purge, **Scellé** | entre : Scellé (de Géomètre) ; sort : Loupe |
| **Produit autonome** | **Feuillet** | Feuillet | sort de Casse, sa propre page et ses propres releases |

Aucune suite n'est renommée : seuls cinq outils changent de suite, plus Feuillet qui devient autonome.

### Cas limites (choix retenus, réversibles)
- **Équerre** reste dans Intervention : il fait partie du scénario « remplacement de poste » (Baluchon → Équerre → PV de remise). Ses profils de conformité restent utilisables depuis un bilan d'audit (voir § 5).
- **Cadastre** reste dans Audit, mais devient **strictement en lecture seule** (voir § 3).

### Sous-titres des suites (README, pages GitHub, descriptions de dépôt)
- **Géomètre** : suite d'audit — réseau, sécurité Windows, Active Directory, applicatif, stockage.
- **Casse** : suite de dépannage — impression, périphériques, écrans, connectivité, trafic, matériel, lenteurs.
- **Établi** : suite d'intervention — migration de poste, remise, nettoyage, collecte forensic.

## 3. Recouvrements à supprimer

| Recouvrement | Décision |
|---|---|
| **Cadastre ↔ Purge** (les deux nettoient) | Cadastre ne fait plus que l'**analyse** ; tout le nettoyage passe dans **Purge**, qui sait importer une sélection exportée par Cadastre |
| **Arpent ↔ Presse** (découverte réseau) | un seul module de découverte dans `socle` (repris de `casse/pkg/discovery`) |
| **Loupe ↔ Mire** (journaux d'événements, TDR) | un seul module `eventlog` dans `socle` (repris de `casse/pkg/eventlog`) |
| **Relevé ↔ Équerre** (logiciels installés) | Équerre utilise la collecte de Relevé au lieu de la refaire |
| **Relevé ↔ Presse** (pilotes d'impression) | Presse utilise la collecte de pilotes de Relevé |

## 4. Contrat commun : `socle` v2

### Écarts constatés
| Sujet | Géomètre (`socle` v1) | Casse | Établi (cadrage) |
|---|---|---|---|
| Code 4 | interrompu | mauvaise utilisation | annulé |
| Codes 5 et + | — | 5 droits insuffisants, 6 action refusée | 5 redémarrage requis |
| Rapport | `result.json` + événements NDJSON (`suite run`) | `report-v1` (`pkg/report`) | `manifest.json` + `result.json` + `journal.jsonl` |
| Langues | FR / EN | FR / NL / EN | FR / EN |
| Code commun | dépôt `socle` | `casse/pkg` | `etabli/pkg` |
| Fichiers écrits | rien hors du dossier de l'exe | journal et sauvegardes dans `%LOCALAPPDATA%\Casse\` | à définir |
| Disposition livrée | `outils/amd64/`, `outils/arm64/` + `manifest.json` | `outils\` à plat | `outils\` |
| Distant | WinRM dès la v1 | non | non |

### Contrat v2 (à écrire dans `socle/CONTRACT.md`)
- **Codes de sortie uniques** :

| Code | Sens |
|---|---|
| 0 | OK |
| 1 | Avertissements |
| 2 | Problèmes / non conforme |
| 3 | Erreur d'exécution |
| 4 | Interrompu (délai, annulation pendant l'exécution) |
| 5 | Droits insuffisants |
| 6 | Action refusée (confirmation non donnée) |
| 7 | Mauvaise utilisation (arguments) |
| 8 | Redémarrage requis |

  Le passage du code 4 « usage » (Casse) au code 7 est un **changement incompatible** : le noter dans les notes de version de Casse.
- **Interface machine** : `<outil> suite info --json` et `<outil> suite run` (NDJSON, `--out`, `--data`, `--deadline`) obligatoires pour tous les outils, y compris ceux de Casse et d'Établi.
- **Interface humaine** : options communes `--json`, `--html`, `--ticket`, `--lang`, `--yes`, `--dry-run`, `--quiet`, `--version`, `--help` (reprises de Casse).
- **Rapport unique** : `result.json` v2 = enveloppe `socle` v1 + `journal` (actions effectuées, venu de `pkg/safety` de Casse) + `ticket` (5 à 10 lignes) ; `report-v1` de Casse devient un rendu de ce même modèle.
- **Garde-fou d'écriture unique** : `socle/safety` (repris de `casse/pkg/safety`) : simulation → récapitulatif → confirmation → journal, plus point de restauration, export `.reg` et corbeille (repris du cadrage d'Établi).
- **Langues** : FR / NL / EN partout (`socle/i18n`, test de complétude repris de Casse).
- **Données** : tout dans `<outil>-data/` à côté de l'exe, ou dans `--data` fourni par la console ; repli sur `%LOCALAPPDATA%` seulement si le support est en lecture seule.
- **Disposition livrée** : celle de Géomètre (`outils/<arch>/` + `manifest.json` avec SHA-256 et version de contrat).
- Kit de conformité `socle/suite/conformance` exécuté en CI par **tous** les outils.

### Modules à regrouper dans `socle`
`report`, `safety`, `i18n`, `uikit`, `winapi`, `winlite`, `eventlog`, `discovery`, `buildinfo`, `testbench`, `app` (squelette CLI/GUI), journal chaîné, config commune (`issuer`, technicien, langues). Origine principale : `casse/pkg` (le plus complet), fusionné avec le `socle` v1 existant. **Feuillet garde sa contrainte zéro réseau** : les paquets qu'il importe (`winlite`, `report` sans `html/template`, `i18n`, `app/edgegui`) restent dans le contrôle `zeronet`.

## 5. Un seul moteur de console

- Le moteur de **Géomètre** (profils YAML, orchestrateur, exécution locale et distante WinRM, dossier d'intervention, journal, intégrité) est extrait dans `socle/console` ; `geometre.exe`, `casse.exe` et `etabli.exe` en sont trois éditions : même code, **catalogue d'outils et profils différents**, nom, icône et couleur propres.
- Une console accepte les outils d'une autre suite s'ils sont présents dans `outils/` : un **bundle complet** (les trois suites) est publié en plus des trois bundles séparés.
- Le distant reste **désactivé par défaut** dans Casse et Établi (diagnostic local) ; activable par profil.

### Profils par suite

| Suite | Profils |
|---|---|
| Géomètre (Audit) | Bilan poste (Aplomb → Relevé → Cadastre), Bilan réseau (Arpent), Bilan domaine (Trousseau → Aplomb DC → Arpent), Comparaison (Relevé A/B), Conformité de parc (Équerre en lecture seule, si présent) |
| Casse (Dépannage) | Bilan poste de travail (Presse + Trame + Mire, l'actuel), Poste lent / instable (Loupe → Rodage `info`), Réseau / « Internet ne marche pas » (Jalon → Tamis 5 min), Impression (Presse complet), Matériel / stabilité (Rodage stress, local uniquement) |
| Établi (Intervention) | Remplacement de poste, Réinstallation, Remise d'un poste recyclé (Purge → Équerre → PV), Nettoyage (Cadastre analyse → Purge), **Incident** (Scellé en premier → Tamis → Aplomb → Relevé) |

Le profil **Incident** quitte Géomètre pour Établi : il utilise des outils des trois suites, ce que le moteur commun permet.

## 6. Dépôts et code

### Choix
- On **garde les dépôts existants** : `geometre`, `casse`, `etabli`, `socle`, et un dépôt par outil côté Géomètre. Pas de fusion en un seul monorepo (trop de travail pour peu de gain maintenant).
- Outils qui changent de suite :
  - Jalon, Tamis, Rodage, Scellé ont **déjà leur propre dépôt** : rien ne bouge dans Git, seuls changent le bundle, le catalogue et le README.
  - **Loupe** est dans le monorepo `etabli` : le déplacer dans `casse/loupe/` (avec `git filter-repo` pour garder l'historique), ou en faire un dépôt autonome `loupe` comme les outils de Géomètre. **Choix : dépôt autonome `loupe`** (même modèle qu'Arpent, Jalon…), importé par les bundles.
  - **Feuillet** sort de `casse/feuillet/` vers un dépôt autonome `feuillet` (historique conservé), avec sa propre page de releases.
- Trousseau : créer le dépôt `trousseau` quand le développement démarre (déjà prévu dans Géomètre).

### Arborescence cible
```text
socle/        contrat v2, kit de conformité, modules communs, moteur de console
geometre/     édition Audit : catalogue, profils, README, bundle
casse/        édition Dépannage + Presse, Trame, Mire
etabli/       édition Intervention + Baluchon, Équerre, Purge
arpent/ aplomb/ releve/ cadastre/ trousseau/     outils d'audit
jalon/ tamis/ rodage/ loupe/                     outils de dépannage autonomes
scelle/                                          outil d'intervention autonome
feuillet/                                        produit autonome
```

## 7. Plan de réalisation

### Phase 0 — Préparation
- [x] Geler les versions actuelles : tag `pre-reorg` sur `geometre`, `casse`, `etabli`, `socle` et chaque outil.
- [x] Faire les remises à niveau déjà prévues (Jalon 0 de Géomètre) : PR #1 de Jalon, journal de Cadastre à côté de l'exe, CI et release pour Rodage, Relevé, Tamis, nettoyage du binaire versionné de Relevé, PR #1 d'Arpent et d'Aplomb.
- [x] Copier ce fichier dans `socle/docs/REORGANISATION.md`.

### Phase 1 — `socle` v2
- [x] Écrire `CONTRACT.md` v2 (§ 4) et le schéma `result.json` v2.
- [x] Importer dans `socle` les modules de `casse/pkg` et les fusionner avec `socle` v1.
- [x] Mettre à jour le kit de conformité (nouveaux codes, `journal`, `ticket`, langues FR/NL/EN, aucune écriture hors `--out`/`--data`).
- [x] Garder la compatibilité contrat v1 dans le moteur de console le temps de la migration (plage de versions acceptée).
- [x] Release `socle` v2.0.0. *(tag local `v2.0.0` ; publication par Maxime : `docs/A_POUSSER.md` § 4)*

### Phase 2 — Migration des outils au contrat v2
Ordre : outils déjà conformes v1 d'abord, puis ceux de Casse et d'Établi.
- [x] Géomètre : Aplomb, Jalon, Relevé, Cadastre, Arpent, Rodage, Tamis, Scellé (codes 5–8, `journal`, `ticket`, NL).
- [x] Casse : Presse, Trame, Mire (`suite info` / `suite run`, code 4 → 7, données à côté de l'exe au lieu de `%LOCALAPPDATA%\Casse\`, `pkg/` remplacé par `socle`).
- [x] Établi : Baluchon, Loupe, Équerre, Purge (alignement des codes, `manifest` absorbé par `result.json` v2).
- [x] Traduction NL de Géomètre et d'Établi.
- [x] Conformité verte en CI pour chaque outil.

### Phase 3 — Recouvrements (§ 3)
- [x] Retirer le nettoyage de Cadastre ; ajouter l'import de sélection Cadastre dans Purge.
- [x] Brancher Presse et Arpent sur `socle/discovery`, Loupe et Mire sur `socle/eventlog`.
- [x] Brancher Équerre et Presse sur la collecte de Relevé.

### Phase 4 — Déplacements de code
- [x] Extraire **Loupe** d'`etabli` vers le dépôt `loupe` (`git filter-repo`), CI + release.
- [x] Extraire **Feuillet** de `casse` vers le dépôt `feuillet`, CI + `zeronet` + release ; page README orientée utilisateur final (RGPD, eID).
- [x] Retirer Loupe d'`etabli` et Feuillet de `casse` (le code restant dépend du dépôt extrait).

### Phase 5 — Moteur de console commun
- [x] Extraire le moteur de Géomètre dans `socle/console`.
- [x] Reconstruire `geometre.exe`, `casse.exe`, `etabli.exe` comme éditions (catalogue, profils, marque).
- [x] Profils du § 5 ; profil Incident déplacé vers Établi.
- [x] Sections hors bilan : Feuillet reste lançable depuis Casse et Établi s'il est présent.

### Phase 6 — Bundles, documentation, publication
- [x] Bundles : `geometre-suite`, `casse-suite`, `etabli-suite`, **`suite-complete`** (amd64 / arm64, `manifest.json`, `SHA256SUMS`).
- [x] README FR/EN (et NL) des trois suites et de chaque outil : nouvelle suite d'appartenance, sous-titres du § 2.
- [x] Descriptions des dépôts GitHub (ajouter la description manquante de `geometre`).
- [x] Notes de version : changement des codes de sortie de Casse (4 → 7).
- [x] Recette sur VM Windows : un bilan par suite + le bilan Incident inter-suites. *(checklists prêtes : `geometre/docs/RECETTE.md` G3, `casse/docs/RECETTE.md` C3, `etabli/docs/RECETTE.md` § 6 ; **exécution par Maxime sur VM**)*

### Phase 7 — Second brain Obsidian
- [ ] Déplacer les dossiers : `Suite\Géomètre\{Jalon,Tamis,Rodage}` → `Suite\Casse\`, `Suite\Géomètre\Scellé` → `Suite\Etabli\`, `Suite\Etabli\Loupe` → `Suite\Casse\`, Feuillet dans son propre dossier `Suite\Feuillet\`.
- [ ] Corriger les liens `[[…]]` et les chemins « Structure projet » dans les fiches déplacées.
- [ ] Mettre à jour les fiches de suite : [[Casse]], Géomètre, Établi (cadrages marqués « historique »).
- [ ] Mettre à jour `Casse\CLAUDE.md` (phrase sur la GPL antérieure à D14).

## 8. Risques

- **Changement de codes de sortie** de Casse : scripts RMM existants cassés → le signaler dans les notes de version, garder l'ancienne correspondance derrière une option `--legacy-exit-codes` pendant une version.
- **Fusion de `socle` v1 et `casse/pkg`** : deux styles de code ; risque de régression sur la contrainte zéro réseau de Feuillet → `make zeronet` exécuté sur `socle` aussi.
- **Volume** : 17 outils à migrer ; faire la phase 2 outil par outil, avec conformité bloquante, plutôt qu'en une fois.
- **Tests Windows** toujours manquants pour la plupart des outils : la réorganisation ne doit pas retarder la recette de Casse et d'Établi déjà développés.

## 9. Décisions

- **2026-12-01** — Classement Audit / Dépannage / Intervention ; noms Géomètre, Casse, Établi conservés ; Jalon, Tamis, Rodage, Loupe → Casse ; Scellé → Établi ; Feuillet produit autonome ; Équerre dans Établi, Cadastre dans Géomètre en lecture seule ; un contrat `socle` v2 et un moteur de console commun en trois éditions ; dépôts existants conservés, Loupe et Feuillet extraits dans leurs propres dépôts.

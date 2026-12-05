# Recette du socle (pistes de décembre 2026)

À dérouler par Maxime (VM Windows sur snapshot, ou relecture documentaire). ✅ conforme · ⚠️ réserve · ❌ anomalie.

## CyberFundamentals / NIS2 (`referentiel`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| CY1 | Relire `referentiel/data/cyfun-2023.yaml` contre les documents officiels CyFun 2023 BASIC / IMPORTANT / ESSENTIAL (atwork.safeonweb.be ; site inaccessible depuis la devbox) | Niveau d'apparition, mesures clés (`cle`) et rattachement NIS2 corrigés ; puis `verifie: true` par exigence et en tête de fichier → la mention « correspondance à valider » disparaît des synthèses | ☐ |
| CY2 | Relire les correspondances `referentiel/data/correspondances/*.yaml` avec chaque outil | Chaque constat vise les bonnes exigences ; contrôles manquants ajoutés | ☐ |
| CY3 | Bilan poste Géomètre réel (Aplomb + Relevé + Cadastre) | Section « CyberFundamentals (CCB) et NIS2 » dans `synthese.html`, `annexes/cyfun.json`, ligne CyFun dans `ticket.txt` ; `geometre referentiel` affiche la même couverture | ☐ |
| CY4 | `config.yaml` : `cyfun_niveau: essential` puis nouveau bilan | Trois niveaux dans le tableau | ☐ |

## Plantages des outils (`crash`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| PL1 | Outil de test qui panique en `suite run` depuis la console (local) | Étape en erreur, `plantage.txt` dans le dossier de l'outil, lacune « crash » dans la synthèse ; rien n'est envoyé (Process Monitor : aucune activité réseau) | ☐ |
| PL2 | Outil tué par une erreur fatale du runtime (outil de test) puis relancé | Le rapport `plantage-*.txt` (type « erreur fatale ») apparaît dans `<console>-data/outils/<outil>/plantages` et dans `annexes/plantages/` du dossier suivant | ☐ |
| PL3 | Outil Casse/Feuillet en ligne de commande qui panique | Message « rapport : … » sur la console, fichier dans `<outil>-data\plantages\`, aucune valeur d'argument (mot de passe, chemin) dans le rapport | ☐ |

## Mise à jour hors ligne (`maj`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| MA1 | Clé USB avec Casse 2.0.0 ; `casse maj appliquer E:\casse_2.1.0_windows_amd64.zip` (SHA256SUMS à côté) **pendant que casse.exe tourne** | Vérifications ✓, confirmation, `casse.exe` renommé `casse.exe.old`, nouveau `outils\`, `casse-data\` intact ; au lancement suivant `.old` supprimé | ☐ |
| MA2 | Antivirus qui verrouille un exe pendant la bascule | Erreur claire, installation précédente restaurée | ☐ |
| MA3 | `casse maj annuler` | Version précédente restaurée, console relançable | ☐ |
| MA4 | Archive dont un exe a été modifié, ou `--sha256` faux | Refus, code 2, rien de modifié | ☐ |

## Mode planifié (`planifier`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| PF1 | Suite copiée sur `C:\Suites\Geometre` ; `geometre planifier creer --profil bilan-poste --frequence quotidienne --heure <dans 5 min> --jusqu-au <J+2> suivi` | Tâche `\Geometre\suivi` visible dans le Planificateur (compte courant, « exécuter même si l'utilisateur n'est pas connecté », sans mot de passe stocké) ; exécution à l'heure ; dossier marqué « planifié » dans `geometre registre` | ☐ |
| PF2 | Même chose avec `--compte systeme` depuis une console administrateur | Tâche sous SYSTEM ; bilan complet (droits admin) | ☐ |
| PF3 | Console lancée depuis une clé USB | Refus « support amovible » | ☐ |
| PF4 | Lendemain de la date de fin | Tâche effacée par Windows (DeleteExpiredTaskAfter) ; `planifier lister` l'indique « échue » ; `planifier supprimer` nettoie la définition | ☐ |
| PF5 | Profil distant planifié (cibles WinRM) avec le compte courant (S4U) | Comportement à constater : S4U n'a pas d'accès réseau authentifié → préférer SYSTEM ou des cibles locales ; noter le résultat | ☐ |

## Envoi vers le ticketing (`ticket`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| TK1 | GLPI 10 et 11 de test : `ticket config --psa glpi --secret app_token` puis `user_token` ; `ticket tester` | Connexion réussie ; `psa-secrets.dat` illisible depuis un autre compte Windows | ☐ |
| TK2 | `ticket envoyer --psa glpi --joindre-pdf` puis `--ticket <n°>` | Ticket créé avec le PDF en document lié ; suivi ajouté ; lien affiché correct | ☐ |
| TK3 | Zammad (instance d'essai) : création et article interne avec pièce jointe | Ticket dans le groupe configuré, article interne | ☐ |
| TK4 | HaloPSA (tenant d'essai) : création, action « Note », pièce jointe | Conforme ; vérifier le champ `team` et l'endpoint `/api/Attachment` | ☐ |
| TK5 | Autotask (sandbox) : ticket, note, pièce jointe (`Tickets/{id}/Attachments`) | Conforme ; vérifier l'URL de zone (`webservicesN`) | ☐ |
| TK6 | Mauvais jeton, URL HTTP, certificat interne (avec et sans `ca_file`) | Messages traduits ; HTTP refusé ; TLS vérifié | ☐ |

## Distribution winget et Scoop (`tools/distrib`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| DI1 | Release réelle (Casse) : `go run ./tools/distrib -paquet casse -version <v> -sums <SHA256SUMS>` puis `winget validate --manifest …` | Manifeste valide | ☐ |
| DI2 | `winget install --manifest …` sur VM x64 et ARM64 ; `casse --version` depuis un nouveau terminal | Alias fonctionnel ; `outils\` présent ; `casse-data` créé à côté de l'exe | ☐ |
| DI3 | `scoop install .\casse.json` ; mise à jour avec une version suivante | `casse-data` conservé (persist) | ☐ |

## Allemand (langue facultative `de`)

| # | Vérification | Attendu | État |
|---|---|---|---|
| DE1 | Windows avec langue d'affichage allemande : lancer la console (fenêtre et `geometre help`) | Interface en allemand sans action ; sélecteur de langue proposant Deutsch | ☐ |
| DE2 | Profil exécuté en allemand sur un outil **sans** `de.json` (v2.0) et sur Feuillet 2.1 | L'outil sans allemand reçoit `--lang en` (pas de code 7) ; Feuillet reçoit `de` ; synthèse en allemand, parties d'outils en anglais | ☐ |
| DE3 | Relecture des libellés allemands (console, synthèse PDF, ticket) par un germanophone | Pas de contresens ; libellés non tronqués dans la fenêtre | ☐ |
| DE4 | Windows en allemand : lancer Rodage, Cadastre, Relevé, Scellé, Jalon, Trousseau (interfaces graphiques) | Interface en allemand d'office (Rodage, Cadastre : détection LANG_GERMAN) ou via le bouton DE ; aucune clé brute affichée | ☐ |
| DE5 | Profil de console en allemand sur un outil à `replace ../socle` (p. ex. Casse « Impression », Établi « Standardrechner ») | Libellés de profils en allemand ; l'outil reçoit `--lang de` et rend un rapport allemand | ☐ |

# Envoi vers l'outil de ticketing (`ticket`)

La console peut déposer le résumé d'un dossier d'intervention (`ticket.txt`, et au choix `synthese.pdf`) dans
GLPI, Zammad, HaloPSA ou Autotask : création d'un ticket ou suivi d'un ticket existant. Rien n'est jamais envoyé
automatiquement : chaque envoi affiche son contenu et demande confirmation, puis est consigné dans
`<console>-data/psa/journal.jsonl` (instance, n° de ticket, empreinte SHA-256 du contenu envoyé).

## Configuration : `<console>-data/psa.yaml`

```yaml
instances:
  glpi-commune:
    type: glpi
    url: https://glpi.commune.be/apirest.php
    categorie: "12"        # itilcategories_id (facultatif)
    client: "3"            # entities_id (facultatif)
  zammad-presta:
    type: zammad
    url: https://support.exemple.be
    file: Support          # groupe (obligatoire pour créer)
    client: it@client.be   # client (obligatoire pour créer)
  halo:
    type: halopsa
    url: https://exemple.halopsa.com
    client: "5"            # client_id
    categorie: "1"         # tickettype_id
  autotask:
    type: autotask
    url: https://webservices16.autotask.net
    client: "0"            # companyID (obligatoire pour créer)
    file: "29683"          # queueID (obligatoire pour créer)
    statut: "1"
    priorite: "2"
```

Options communes : `ca_file` (certificat d'autorité supplémentaire, PEM) ; `insecure_http: true` autorise HTTP
pour un laboratoire uniquement (signalé à chaque envoi et dans le journal).

## Secrets

Jamais dans le YAML. `ticket config --psa <nom> --secret <clé>` les demande sans écho et les chiffre par DPAPI pour
l'utilisateur Windows courant (`<console>-data/psa-secrets.dat`, illisible sur un autre compte ou une autre machine).
Variables d'environnement prioritaires : `<CONSOLE>_PSA_<INSTANCE>_<CLÉ>` (ex. `CASSE_PSA_GLPI_COMMUNE_USER_TOKEN`).

| Type | Clés |
|---|---|
| glpi | `app_token`, `user_token` |
| zammad | `token` |
| halopsa | `client_id`, `client_secret` (application « client credentials ») |
| autotask | `integration_code`, `username`, `secret` (utilisateur API) |

## Commandes

```
casse ticket config                                   # instances et secrets manquants
casse ticket tester  --psa glpi-commune               # authentification seule, aucune écriture
casse ticket envoyer --psa glpi-commune               # nouveau ticket, dossier le plus récent
casse ticket envoyer --psa glpi-commune --ticket 12345 --joindre-pdf --dossier ACME/2026-12-04_1030
```

Le journal reste hors du dossier d'intervention : le dossier est scellé par ses empreintes (SHA256SUMS) et n'est pas
modifié après coup.

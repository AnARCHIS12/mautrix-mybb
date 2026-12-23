# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Passerelle entre un forum MyBB et un serveur Matrix, dans les deux sens.
Rien à installer sur le forum.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [English](README.en.md) | [Español](README.es.md)

**Documentation :** <https://anarchis12.github.io/mautrix-mybb/fr/>

Image prête pour `amd64` et `arm64` : `ghcr.io/anarchis12/mautrix-mybb:latest`.

```mermaid
flowchart LR
    subgraph MyBB
        f["Forum"]
        t["Sujet"]
        p["Message"]
    end
    subgraph Matrix
        r["Salon"]
        th["Fil"]
        m["Message"]
    end
    f <--> r
    t <--> th
    p <--> m
```

## Démarrage rapide

Avant : `mkdir data` ; créez `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` d'au moins 32 caractères). Donnez `data/registration.yaml` à votre serveur Matrix (Tuwunel : dossier `TUWUNEL_APPSERVICE_DIR` ; Synapse : `app_service_config_files`) puis redémarrez-le.

```bash
cp config.example.yaml data/config.yaml
```

```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Mode personnel

Avec `mode: personal`, aucun accès à la base n'est nécessaire. Chaque personne se connecte avec `!mybb login` et reçoit un Space privé avec le logo du forum, contenant les forums que son compte voit. Seuls `mybb.url`, `matrix`, `database_url` et `secret_key` sont requis.

Limites de ce mode : MyBB n'a pas de réactions ; la suppression d'un sujet entier n'est pas détectée ; le forum peut marquer les sujets comme lus ; la lecture dépend des pages du thème. Les messages privés ou réservés aux membres sont copiés sur votre serveur Matrix : demandez l'accord de l'administration du forum.

## Fonctions

| Fonction | État |
|---|---|
| Catégories en Spaces, forums en salons, sujets en fils | oui |
| Comptes fantômes avec pseudo et avatar | oui |
| Nouveaux messages, dans les deux sens | oui |
| Modifications et suppressions, dans les deux sens | oui, avec les limites ci-dessous |
| Liaison de son propre compte du forum | oui |
| Pièces jointes et fichiers | en mode personnel |
| Messages privés, sondages, recherche | en mode personnel |
| Chiffrement des salons (E2EE) | non |

## Prérequis

- MyBB 1.8 et un compte de base de données limité à `SELECT`.
- Un compte du forum pour le robot. Placez-le dans un groupe sans délai entre messages et sans fusion automatique des messages consécutifs.
- PostgreSQL et un serveur Matrix acceptant les application services.
- Seuls les forums lisibles par les invités sont copiés.

## Utilisation dans Matrix

Invitez `@_mybb_bot:votre.serveur` dans une conversation privée, puis `!mybb login <pseudo> <mot de passe>`. Le mot de passe n'est pas conservé ; la session l'est, chiffrée. Le Space principal est `#_mybb_forum:votre.serveur`. Répondez dans le fil d'un sujet ; pour un nouveau sujet, écrivez `!topic <titre>` et le texte à la ligne. En mode personnel, un simple message ouvre un sujet (première ligne : titre). Si votre application cache les fils, activez `matrix.flat_replies: true` pour voir les réponses dans le salon, et utilisez « répondre » pour écrire dans un sujet.

## Configuration

Chaque réglage est expliqué dans [config.example.yaml](../../config.example.yaml).

## Limites

- Le compte du robot DOIT appartenir à un groupe inscrit dans le réglage `postmergeuignore` ; sinon la passerelle ne démarre pas.
- Une modification faite sur le forum arrive comme une édition : l'ancien texte reste dans l'historique Matrix. Une modification faite sur le forum à un message écrit dans Matrix n'arrive qu'en mode personnel avec la double publication.
- Sans compte relié, le message paraît sous le nom du robot.
- Le premier message d'un sujet qui a des réponses n'est pas supprimé depuis Matrix.
- En mode miroir, la lecture exige un accès à la base de données du forum.

## Architecture

```text
cmd/mautrix-mybb/   main
site/               documentation
internal/bridge/    Matrix <-> MyBB
internal/forum/     MyBB (SQL SELECT + HTTP forms)
internal/store/     PostgreSQL
internal/format/    MyCode <-> Matrix
internal/i18n/      eo fr en es
internal/config/    YAML
docker/             Dockerfile, compose.yaml
test/e2e/           MyBB + Tuwunel
```

## Essais

`go test ./...` ; l'essai complet, avec un vrai MyBB et Tuwunel : `test/e2e/run.py`.

## Contribuer

Changements accompagnés de tests, `gofmt`, `go vet`, et traductions dans les quatre langues.

## Licence

[AGPL-3.0](../../LICENSE)

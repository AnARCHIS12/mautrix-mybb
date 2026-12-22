# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Passerelle entre un forum MyBB et un serveur Matrix, dans les deux sens.
Rien à installer sur le forum.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [English](README.en.md) | [Español](README.es.md)

## Démarrage rapide

Avant : `mkdir data` ; créez `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` d'au moins 32 caractères). Donnez `data/registration.yaml` à votre serveur Matrix (Tuwunel : dossier `TUWUNEL_APPSERVICE_DIR` ; Synapse : `app_service_config_files`) puis redémarrez-le.

```bash
cp config.example.yaml data/config.yaml
```

```bash
docker build -f docker/Dockerfile -t mautrix-mybb .
```

```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" mautrix-mybb -config /data/config.yaml -generate-registration
```

```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Fonctions

| Fonction | État |
|---|---|
| Catégories en Spaces, forums en salons, sujets en fils | oui |
| Comptes fantômes avec pseudo et avatar | oui |
| Nouveaux messages, dans les deux sens | oui |
| Modifications et suppressions, dans les deux sens | oui, avec les limites ci-dessous |
| Liaison de son propre compte du forum | oui |
| Pièces jointes et fichiers | non |
| Chiffrement des salons (E2EE) | non |

## Prérequis

- MyBB 1.8 et un compte de base de données limité à `SELECT`.
- Un compte du forum pour le robot. Placez-le dans un groupe sans délai entre messages et sans fusion automatique des messages consécutifs.
- PostgreSQL et un serveur Matrix acceptant les application services.
- Seuls les forums lisibles par les invités sont copiés.

## Utilisation dans Matrix

Invitez `@_mybb_bot:votre.serveur` dans une conversation privée, puis `!mybb login <pseudo> <mot de passe>`. Le mot de passe n'est pas conservé ; la session l'est, chiffrée. Le Space principal est `#_mybb_forum:votre.serveur`. Répondez dans le fil d'un sujet ; pour un nouveau sujet, écrivez `!topic <titre>` et le texte à la ligne.

## Configuration

Chaque réglage est expliqué dans [config.example.yaml](../../config.example.yaml).

## Limites

- Le compte du robot DOIT appartenir à un groupe inscrit dans le réglage `postmergeuignore` ; sinon la passerelle ne démarre pas.
- Une modification faite sur le forum arrive comme une édition : l'ancien texte reste dans l'historique Matrix. Si le forum modifie un message écrit dans Matrix, Matrix n'est pas mis à jour.
- Sans compte relié, le message paraît sous le nom du robot.
- Le premier message d'un sujet qui a des réponses n'est pas supprimé depuis Matrix.
- La lecture exige un accès à la base de données du forum.

## Architecture

```text
cmd/mautrix-mybb/   main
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

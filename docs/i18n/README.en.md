# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Two-way bridge between a MyBB forum and a Matrix homeserver.
Nothing to install on the forum.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [Français](README.fr.md) | [Español](README.es.md)

## Quickstart

First: `mkdir data`; create `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` of at least 32 characters). Give `data/registration.yaml` to your homeserver (Tuwunel: `TUWUNEL_APPSERVICE_DIR` folder; Synapse: `app_service_config_files`) and restart it.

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

## Features

| Feature | State |
|---|---|
| Categories as Spaces, forums as rooms, topics as threads | yes |
| Ghost accounts with name and avatar | yes |
| New messages, both ways | yes |
| Edits and deletions, both ways | yes, with the limits below |
| Linking your own forum account | yes |
| Attachments and files | no |
| Room encryption (E2EE) | no |

## Requirements

- MyBB 1.8 and a database account limited to `SELECT`.
- A forum account for the relay robot. Put it in a group without posting delay and without automatic merging of consecutive posts.
- PostgreSQL and a homeserver that accepts application services.
- Only forums readable by guests are copied.

## Using it from Matrix

Invite `@_mybb_bot:your.server` to a private chat, then `!mybb login <username> <password>`. The password is not kept; the session is, encrypted. The root Space is `#_mybb_forum:your.server`. Reply in a topic's thread; for a new topic write `!topic <title>` and the text on the next line.

## Configuration

Every setting is explained in [config.example.yaml](../../config.example.yaml).

## Limitations

- The robot account MUST belong to a group listed in the `postmergeuignore` setting; otherwise the bridge does not start.
- A forum edit arrives as a Matrix edit: the previous text stays in Matrix history. If the forum changes a message written in Matrix, Matrix is not updated.
- Without a linked account, the message appears under the robot's name.
- The first message of a topic with replies is not deleted from Matrix.
- Reading requires access to the forum database.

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

## Tests

`go test ./...`; the full run, with a real MyBB and Tuwunel: `test/e2e/run.py`.

## Contributing

Changes come with tests, `gofmt`, `go vet`, and translations in all four languages.

## License

[AGPL-3.0](../../LICENSE)

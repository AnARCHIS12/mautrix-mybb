# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Matrix ↔ MyBB bridge: two-way, between a MyBB forum and a Matrix homeserver.
Nothing to install on the forum.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [Français](README.fr.md) | [Español](README.es.md)

**Documentation:** <https://anarchis12.github.io/mautrix-mybb/en/>

Ready image for `amd64` and `arm64`: `ghcr.io/anarchis12/mautrix-mybb:latest`.

```mermaid
flowchart LR
    subgraph MyBB
        f["Forum"]
        t["Topic"]
        p["Post"]
    end
    subgraph Matrix
        r["Room"]
        th["Thread"]
        m["Message"]
    end
    f <--> r
    t <--> th
    p <--> m
```

## Quickstart

First: `mkdir data`; create `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` of at least 32 characters). Give `data/registration.yaml` to your homeserver (Tuwunel: `TUWUNEL_APPSERVICE_DIR` folder; Synapse: `app_service_config_files`) and restart it.

```bash
cp config.example.yaml data/config.yaml
```

```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Personal mode

With `mode: personal`, no database access is needed. Each person logs in with `!mybb login` and gets a private Space with the forum's logo, holding the forums their account can see. Only `mybb.url`, `matrix`, `database_url` and `secret_key` are required.

Limits of this mode: MyBB has no reactions; the removal of a whole topic is not noticed; the forum may mark topics as read; reading depends on the theme's pages. Private and members-only messages are copied to your homeserver: ask the forum administrators for their agreement.

## Features

| Feature | State |
|---|---|
| Categories as Spaces, forums as rooms, topics as threads | yes |
| Ghost accounts with name and avatar | yes |
| New messages, both ways | yes |
| Edits and deletions, both ways | yes, with the limits below |
| Linking your own forum account | yes |
| Attachments and files | in personal mode |
| Private messages, polls, search | in personal mode |
| Room encryption (E2EE) | no |

## Requirements

- MyBB 1.8 and a database account limited to `SELECT`.
- A forum account for the relay robot. Put it in a group without posting delay and without automatic merging of consecutive posts.
- PostgreSQL and a homeserver that accepts application services.
- Only forums readable by guests are copied.

## Using it from Matrix

Invite `@_mybb_bot:your.server` to a private chat, then `!mybb login <username> <password>`. The password is not kept; the session is, encrypted. The root Space is `#_mybb_forum:your.server`. Reply in a topic's thread; for a new topic write `!topic <title>` and the text on the next line. In personal mode, a plain message opens a topic (first line: title). If your client hides threads, set `matrix.flat_replies: true` to see replies in the room, and use "reply" to answer in a topic.

## Configuration

Every setting is explained in [config.example.yaml](../../config.example.yaml).

## Limitations

- The robot account MUST belong to a group listed in the `postmergeuignore` setting; otherwise the bridge does not start.
- A forum edit arrives as a Matrix edit: the previous text stays in Matrix history. A forum change to a message written in Matrix only arrives in personal mode with double puppeting.
- Without a linked account, the message appears under the robot's name.
- The first message of a topic with replies is not deleted from Matrix.
- In mirror mode, reading requires access to the forum database.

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

## Tests

`go test ./...`; the full run, with a real MyBB and Tuwunel: `test/e2e/run.py`.

## Contributing

Changes come with tests, `gofmt`, `go vet`, and translations in all four languages.

## License

[AGPL-3.0](../../LICENSE)

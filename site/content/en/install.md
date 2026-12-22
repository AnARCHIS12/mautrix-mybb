# Installation
You need Docker, a Matrix homeserver that accepts application services (Tuwunel, Synapse) and the forum's address (MyBB 1.8).

## 1. Get the files
```bash
git clone https://github.com/AnARCHIS12/mautrix-mybb.git && cd mautrix-mybb
```

```bash
mkdir data && cp config.example.yaml data/config.yaml
```

## 2. Choose the mode
In `data/config.yaml`, set `mode` to [`personal`](personal.html) (your account, no database access) or [`mirror`](mirror.html) (you run the forum), then `mybb.url` and the `matrix` section.

## 3. Write the secrets
Create a `.env` file:

```text
BRIDGE_DB_PASSWORD=a-random-password
BRIDGE_SECRET_KEY=at-least-32-random-characters
```

In mirror mode, add `MYBB_DB_PASSWORD` and `MYBB_BOT_PASSWORD`. Keep this file to yourself.

## 4. Register the bridge with the homeserver
```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

Give `data/registration.yaml` to your server (Tuwunel: the `TUWUNEL_APPSERVICE_DIR` folder; Synapse: `app_service_config_files`) and restart it.

## 5. Start
```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Settings
Each setting is explained in `config.example.yaml`.

| Setting | Values |
|---|---|
| `mode` | `mirror`, `personal` |
| `language` | `eo`, `fr`, `en`, `es` |
| `mybb.url` | https://forum.example.org |
| `matrix.homeserver`, `matrix.domain` | https://matrix.example.org |
| `database_url` | PostgreSQL |
| `secret_key` | 32+ |
| `sync.interval`, `sync.full_interval` | `10s`, `5m` (`personal`: `1m`, `6h`) |
| `sync.history_pages`, `sync.forum_pages` | `5`, `0` |
| `sync.private_messages` | `true` |

## Update
```bash
docker compose -f docker/compose.yaml --env-file .env pull && BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

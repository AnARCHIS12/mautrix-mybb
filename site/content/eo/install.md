# Instalado
Necesas Docker, Matrix-servilo kiu akceptas application services (Tuwunel, Synapse) kaj la adreso de la forumo (MyBB 1.8).

## 1. Preni la dosierojn
```bash
git clone https://github.com/AnARCHIS12/mautrix-mybb.git && cd mautrix-mybb
```

```bash
mkdir data && cp config.example.yaml data/config.yaml
```

## 2. Elekti la reĝimon
En `data/config.yaml`, agordu `mode` al [`personal`](personal.html) (via konto, sen aliro al la datumbazo) aŭ [`mirror`](mirror.html) (vi administras la forumon), poste `mybb.url` kaj la parton `matrix`.

## 3. Skribi la sekretojn
Kreu dosieron `.env`:

```text
BRIDGE_DB_PASSWORD=hazarda-pasvorto
BRIDGE_SECRET_KEY=almenau-32-hazardaj-signoj
```

En spegula reĝimo, aldonu `MYBB_DB_PASSWORD` kaj `MYBB_BOT_PASSWORD`. Ne dividu ĉi tiun dosieron.

## 4. Registri la ponton ĉe la Matrix-servilo
```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

Donu `data/registration.yaml` al via servilo (Tuwunel: dosierujo `TUWUNEL_APPSERVICE_DIR`; Synapse: `app_service_config_files`) kaj restartigu ĝin.

## 5. Lanĉi
```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Agordoj
Ĉiu agordo estas klarigita en `config.example.yaml`.

| Agordo | Valoroj |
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

## Ĝisdatigi
```bash
docker compose -f docker/compose.yaml --env-file .env pull && BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

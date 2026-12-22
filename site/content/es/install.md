# Instalación
Hacen falta Docker, un servidor Matrix que acepte application services (Tuwunel, Synapse) y la dirección del foro (MyBB 1.8).

## 1. Obtener los archivos
```bash
git clone https://github.com/AnARCHIS12/mautrix-mybb.git && cd mautrix-mybb
```

```bash
mkdir data && cp config.example.yaml data/config.yaml
```

## 2. Elegir el modo
En `data/config.yaml`, ponga `mode` en [`personal`](personal.html) (su cuenta, sin acceso a la base) o [`mirror`](mirror.html) (usted administra el foro), después `mybb.url` y la parte `matrix`.

## 3. Escribir los secretos
Cree un archivo `.env`:

```text
BRIDGE_DB_PASSWORD=una-contrasena-al-azar
BRIDGE_SECRET_KEY=al-menos-32-caracteres-al-azar
```

En modo espejo, añada `MYBB_DB_PASSWORD` y `MYBB_BOT_PASSWORD`. No comparta este archivo.

## 4. Declarar la pasarela al servidor Matrix
```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

Entregue `data/registration.yaml` a su servidor (Tuwunel: carpeta `TUWUNEL_APPSERVICE_DIR`; Synapse: `app_service_config_files`) y reinícielo.

## 5. Arrancar
```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Ajustes
Cada ajuste se explica en `config.example.yaml`.

| Ajuste | Valores |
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

## Actualizar
```bash
docker compose -f docker/compose.yaml --env-file .env pull && BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

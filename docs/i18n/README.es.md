# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Pasarela entre un foro MyBB y un servidor Matrix, en ambos sentidos.
Nada que instalar en el foro.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [Français](README.fr.md) | [English](README.en.md)

## Inicio rápido

Antes: `mkdir data`; cree `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` de al menos 32 caracteres). Entregue `data/registration.yaml` a su servidor Matrix (Tuwunel: carpeta `TUWUNEL_APPSERVICE_DIR`; Synapse: `app_service_config_files`) y reinícielo.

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

## Funciones

| Función | Estado |
|---|---|
| Categorías como Spaces, foros como salas, temas como hilos | sí |
| Cuentas fantasma con nombre y avatar | sí |
| Mensajes nuevos, en ambos sentidos | sí |
| Cambios y borrados, en ambos sentidos | sí, con los límites de abajo |
| Vinculación de su propia cuenta del foro | sí |
| Adjuntos y archivos | no |
| Cifrado de las salas (E2EE) | no |

## Requisitos

- MyBB 1.8 y una cuenta de base de datos limitada a `SELECT`.
- Una cuenta del foro para el robot. Póngala en un grupo sin espera entre mensajes y sin fusión automática de mensajes consecutivos.
- PostgreSQL y un servidor Matrix que acepte application services.
- Solo se copian los foros que los invitados pueden leer.

## Uso desde Matrix

Invite a `@_mybb_bot:su.servidor` a una conversación privada y escriba `!mybb login <usuario> <contraseña>`. La contraseña no se guarda; la sesión sí, cifrada. El Space principal es `#_mybb_forum:su.servidor`. Responda en el hilo de un tema; para un tema nuevo escriba `!topic <título>` y el texto en la línea siguiente.

## Configuración

Cada ajuste está explicado en [config.example.yaml](../../config.example.yaml).

## Límites

- La cuenta del robot DEBE pertenecer a un grupo incluido en el ajuste `postmergeuignore`; si no, la pasarela no arranca.
- Un cambio en el foro llega como edición: el texto anterior queda en el historial de Matrix. Si el foro cambia un mensaje escrito en Matrix, Matrix no se actualiza.
- Sin cuenta vinculada, el mensaje aparece con el nombre del robot.
- El primer mensaje de un tema con respuestas no se borra desde Matrix.
- La lectura exige acceso a la base de datos del foro.

## Arquitectura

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

## Pruebas

`go test ./...`; la prueba completa, con un MyBB real y Tuwunel: `test/e2e/run.py`.

## Contribuir

Cambios con pruebas, `gofmt`, `go vet` y traducciones en los cuatro idiomas.

## Licencia

[AGPL-3.0](../../LICENSE)

# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Pasarela entre un foro MyBB y un servidor Matrix, en ambos sentidos.
Nada que instalar en el foro.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[Esperanto](../../README.md) | [Français](README.fr.md) | [English](README.en.md)

**Documentación:** <https://anarchis12.github.io/mautrix-mybb/es/>

Imagen lista para `amd64` y `arm64`: `ghcr.io/anarchis12/mautrix-mybb:latest`.

```mermaid
flowchart LR
    subgraph MyBB
        f["Foro"]
        t["Tema"]
        p["Mensaje"]
    end
    subgraph Matrix
        r["Sala"]
        th["Hilo"]
        m["Mensaje"]
    end
    f <--> r
    t <--> th
    p <--> m
```

## Inicio rápido

Antes: `mkdir data`; cree `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` de al menos 32 caracteres). Entregue `data/registration.yaml` a su servidor Matrix (Tuwunel: carpeta `TUWUNEL_APPSERVICE_DIR`; Synapse: `app_service_config_files`) y reinícielo.

```bash
cp config.example.yaml data/config.yaml
```

```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Modo personal

Con `mode: personal` no hace falta acceso a la base de datos. Cada persona se conecta con `!mybb login` y recibe un Space privado con el logotipo del foro, con los foros que ve su cuenta. Solo se necesitan `mybb.url`, `matrix`, `database_url` y `secret_key`.

Límites de este modo: MyBB no tiene reacciones; no se detecta el borrado de un tema entero; el foro puede marcar temas como leídos; la lectura depende de las páginas del tema visual. Los mensajes privados o reservados a miembros se copian en su servidor: pida el acuerdo de la administración del foro.

## Funciones

| Función | Estado |
|---|---|
| Categorías como Spaces, foros como salas, temas como hilos | sí |
| Cuentas fantasma con nombre y avatar | sí |
| Mensajes nuevos, en ambos sentidos | sí |
| Cambios y borrados, en ambos sentidos | sí, con los límites de abajo |
| Vinculación de su propia cuenta del foro | sí |
| Adjuntos y archivos | en modo personal |
| Mensajes privados, encuestas, búsqueda | en modo personal |
| Cifrado de las salas (E2EE) | no |

## Requisitos

- MyBB 1.8 y una cuenta de base de datos limitada a `SELECT`.
- Una cuenta del foro para el robot. Póngala en un grupo sin espera entre mensajes y sin fusión automática de mensajes consecutivos.
- PostgreSQL y un servidor Matrix que acepte application services.
- Solo se copian los foros que los invitados pueden leer.

## Uso desde Matrix

Invite a `@_mybb_bot:su.servidor` a una conversación privada y escriba `!mybb login <usuario> <contraseña>`. La contraseña no se guarda; la sesión sí, cifrada. El Space principal es `#_mybb_forum:su.servidor`. Responda en el hilo de un tema; para un tema nuevo escriba `!topic <título>` y el texto en la línea siguiente. En modo personal, un mensaje simple abre un tema (primera línea: título). Si su aplicación oculta los hilos, active `matrix.flat_replies: true` para ver las respuestas en la sala, y use « responder » para escribir en un tema.

## Configuración

Cada ajuste está explicado en [config.example.yaml](../../config.example.yaml).

## Límites

- La cuenta del robot DEBE pertenecer a un grupo incluido en el ajuste `postmergeuignore`; si no, la pasarela no arranca.
- Un cambio en el foro llega como edición: el texto anterior queda en el historial de Matrix. Un cambio en el foro de un mensaje escrito en Matrix solo llega en modo personal con la doble publicación.
- Sin cuenta vinculada, el mensaje aparece con el nombre del robot.
- El primer mensaje de un tema con respuestas no se borra desde Matrix.
- En modo espejo, la lectura exige acceso a la base de datos del foro.

## Arquitectura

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

## Pruebas

`go test ./...`; la prueba completa, con un MyBB real y Tuwunel: `test/e2e/run.py`.

## Contribuir

Cambios con pruebas, `gofmt`, `go vet` y traducciones en los cuatro idiomas.

## Licencia

[AGPL-3.0](../../LICENSE)

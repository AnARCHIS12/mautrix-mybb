# mautrix-mybb

<p align="center"><img src="../../docs/assets/logo.svg" width="96" alt="mautrix-mybb"></p>

Ponto inter MyBB-forumo kaj Matrix-servilo, ambaŭdirekte.
Nenio estas instalota en la forumo.

![status](../../docs/assets/status.svg) ![version](../../docs/assets/version.svg) ![license](../../docs/assets/license.svg) ![MyBB](../../docs/assets/compat.svg)

[English](../../README.md) | [Français](README.fr.md) | [Español](README.es.md)

**Dokumentaro:** <https://anarchis12.github.io/mautrix-mybb/>

Bildo preta por `amd64` kaj `arm64`: `ghcr.io/anarchis12/mautrix-mybb:latest`.

```mermaid
flowchart LR
    subgraph MyBB
        f["Forumo"]
        t["Temo"]
        p["Afiŝo"]
    end
    subgraph Matrix
        r["Salono"]
        th["Fadeno"]
        m["Mesaĝo"]
    end
    f <--> r
    t <--> th
    p <--> m
```

## Rapida komenco

Antaŭe: `mkdir data` ; kreu `.env` (`MYBB_DB_PASSWORD`, `MYBB_BOT_PASSWORD`, `BRIDGE_DB_PASSWORD`, `BRIDGE_SECRET_KEY` de almenaŭ 32 signoj). Donu `data/registration.yaml` al via Matrix-servilo (Tuwunel: dosierujo `TUWUNEL_APPSERVICE_DIR` ; Synapse: `app_service_config_files`) kaj restartigu ĝin.

```bash
cp config.example.yaml data/config.yaml
```

```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Persona reĝimo

Kun `mode: personal`, neniu aliro al la datumbazo necesas. Ĉiu persono ensalutas per `!mybb login` kaj ricevas privatan Space kun la emblemo de la forumo, enhavantan la forumojn videblajn al sia konto. Nur `mybb.url`, `matrix`, `database_url` kaj `secret_key` estas bezonataj.

Limoj de ĉi tiu reĝimo: reagoj ne ekzistas en MyBB; la forigo de tuta temo ne estas rimarkata; la forumo povas marki temojn kiel legitajn; la legado dependas de la paĝoj de la etoso. Mesaĝoj privataj aŭ rezervitaj al membroj estas kopiataj sur vian servilon: petu la konsenton de la administrantoj de la forumo.

## Funkcioj

| Funkcio | Stato |
|---|---|
| Kategorioj kiel Spaces, forumoj kiel salonoj, temoj kiel fadenoj | jes |
| Fantomaj kontoj kun nomo kaj avataro | jes |
| Novaj mesaĝoj, ambaŭdirekte | jes |
| Ŝanĝoj kaj forigoj, ambaŭdirekte | jes, kun la limoj sube |
| Ligo de propra foruma konto | jes |
| Kunsendaĵoj kaj dosieroj | en persona reĝimo |
| Privataj mesaĝoj, enketoj, serĉo | en persona reĝimo |
| Ĉifrado de la salonoj (E2EE) | ne |

## Antaŭkondiĉoj

- MyBB 1.8 kaj konto de la datumbazo nur kun `SELECT`.
- Foruma konto por la roboto. Metu ĝin en grupon sen prokrasto inter mesaĝoj kaj sen aŭtomata kunfando de sinsekvaj mesaĝoj.
- PostgreSQL kaj Matrix-servilo kiu akceptas application services.
- Nur forumoj legeblaj de gastoj estas kopiataj.

## Uzado en Matrix

Invitu `@_mybb_bot:via.servilo` en privatan konversacion, poste `!mybb login <uzantnomo> <pasvorto>`. La pasvorto ne estas konservata; la seanco estas konservata ĉifrita. La ĉefa Space estas `#_mybb_forum:via.servilo`. Respondu en la fadeno de temo; por nova temo, skribu `!topic <titolo>` kaj la tekston sur la sekva linio. En persona reĝimo, simpla mesaĝo malfermas temon (unua linio: titolo). Se via aplikaĵo kaŝas la fadenojn, agordu `matrix.flat_replies: true` por vidi la respondojn en la ĉambro, kaj uzu « respondi » por skribi en temo.

## Agordo

Ĉiuj ŝlosiloj estas klarigitaj en [config.example.yaml](../../config.example.yaml).

## Limoj

- La konto de la roboto DEVAS esti en grupo listigita en la agordo `postmergeuignore` ; alie la ponto ne startas.
- Ŝanĝo farita sur la forumo aperas kiel redakto: la antaŭa teksto restas en la historio de Matrix. Ŝanĝo farita sur la forumo al mesaĝo skribita en Matrix alvenas nur en persona reĝimo kun duobla publikigo.
- Sen ligita konto, la mesaĝo aperas sub la nomo de la roboto.
- La unua mesaĝo de temo kun respondoj ne estas forigata el Matrix.
- En spegula reĝimo, la legado postulas aliron al la datumbazo de la forumo.

## Arkitekturo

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

## Testoj

`go test ./...` ; la kompleta provo, kun vera MyBB kaj Tuwunel: `test/e2e/run.py`.

## Kontribui

Ŝanĝoj kun testoj, `gofmt`, `go vet`, kaj tradukoj en la kvar lingvoj.

## Permesilo

[AGPL-3.0](../../LICENSE)

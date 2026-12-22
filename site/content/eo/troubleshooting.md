# Problemsolvado
## La roboto ne respondas
Kontrolu, ke la konversacio ne estas ĉifrita, ke en ĝi estas nur vi kaj la roboto, kaj ke la servilo ŝargas `data/registration.yaml`.

## «Via foruma seanco finiĝis»
La forumo ne plu akceptas la seancon: sendu denove `!mybb login`.

## «Nekonata rezulto»
La respondo de la forumo perdiĝis. Rigardu la forumon antaŭ ol resendi la mesaĝon.

## Mankas temoj
En persona reĝimo, nur la unua paĝo de ĉiu forumo estas legata. Mankanta forumo ne estas videbla al via konto, aŭ al gastoj.

## Legi la protokolojn
```bash
docker compose -f docker/compose.yaml --env-file .env logs -f mautrix-mybb
```

# Sekureco
## Pasvorto kaj seanco
La pasvorto servas unufoje. La foruma seanco estas ĉifrita (AES-GCM) per `secret_key` kaj ligita al via Matrix-konto. `!mybb logout` forgesas ĝin.

## Kiu povas legi
En spegula reĝimo, nur publikaj forumoj eliras el la forumo. En persona reĝimo, la ĉambroj invitas nur vin, sed la administrantoj de via Matrix-servilo povas legi ilin: la ĉambroj ne estas tutvoje ĉifritaj.

## Kiu povas skribi
Nur kontoj de la serviloj en `matrix.allowed_servers`. La federado de la ĉambroj estas malŝaltita defaŭlte.

## Kion la ponto evitas
- Mesaĝo neniam estas sendata dufoje al la forumo: en dubo, ĝi petas vin kontroli.
- La HTML de la forumo estas rekonstruita el permesitaj etikedoj, sen kopiado.
- Bildoj estas prenataj nur el la forumo mem.

## Raporti difekton
Malfermu bileton en la GitHub-deponejo, kiu petas nur privatan kontakton, sen detaloj pri la difekto.

# Persona reĝimo
Vi havas konton en forumo, kiun vi ne administras. La ponto ensalutas per tiu konto kaj legas la paĝojn, kiel retumilo.

## Kion vi ricevas
Privatan Space kun la emblemo de la forumo, kun unu ĉambro por ĉiu forumo videbla al via konto, inkluzive de tiuj rezervitaj al membroj. Nur vi estas invitita.

## Ensaluti
Invitu `@_mybb_bot:via.servilo` al privata konversacio kaj sendu `!mybb login <uzantnomo> <pasvorto>`. La mesaĝo estas forigata kaj la pasvorto ne estas konservata; la seanco jes, ĉifrita.

## Kio estas legata
La indekso ĉiuminute; forumo nur kiam ĝia linio ŝanĝiĝas. Unufoje ĉiuj paĝoj de temoj de ĉiu forumo (`sync.forum_pages` limigas ilin), poste nur la unua; por nova temo, ĝis kvin paĝoj (`sync.history_pages`). Kunsendaĵoj, enketoj kaj privataj mesaĝoj estas kopiataj (`sync.private_messages: false` malŝaltas ĉi lastajn). La petoj estas apartigitaj je duona sekundo; redaktoj kaj forigoj estas relegataj ĉiun `sync.full_interval` (6 horoj).

## Limoj
- La forigo de tuta temo ne estas rimarkata.
- La forumo povas marki temojn kiel legitajn.
- La legado dependas de la paĝoj de la etoso: tre modifita etoso eble ne estas komprenata.
- Kiam MyBB kunigas plurajn viajn mesaĝojn, ŝanĝu aŭ forigu ilin en la forumo.
- Ensaluti per alia foruma konto kreas novajn ĉambrojn; la malnovaj restas en Matrix, sen ĝisdatigo.

## Antaŭ ol uzi ĝin
> Privataj mesaĝoj kaj mesaĝoj rezervitaj al membroj estas kopiataj neĉifritaj sur vian Matrix-servilon, kie ĝia administranto povas legi ilin. La forumo markas la legitajn privatajn mesaĝojn kiel legitaj. Mesaĝoj rezervitaj al membroj estas kopiataj sur vian Matrix-servilon, kie ĝiaj administrantoj povas legi ilin. Petu la konsenton de la forumaj administrantoj; ili rajtas rifuzi tian aliron.

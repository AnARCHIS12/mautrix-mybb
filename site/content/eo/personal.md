# Persona reĝimo
Vi havas konton en forumo, kiun vi ne administras. La ponto ensalutas per tiu konto kaj legas la paĝojn, kiel retumilo.

## Kion vi ricevas
Privatan Space kun la emblemo de la forumo, kun unu ĉambro por ĉiu forumo videbla al via konto, inkluzive de tiuj rezervitaj al membroj. Nur vi estas invitita.

## Ensaluti
Invitu `@_mybb_bot:via.servilo` al privata konversacio kaj sendu `!mybb login <uzantnomo> <pasvorto>`. La mesaĝo estas forigata kaj la pasvorto ne estas konservata; la seanco jes, ĉifrita.

## Ŝanĝi kaj forigi per la butonoj de via programo

Tion, kion vi sendas el Matrix, vi povas ŝanĝi kaj forigi kiel kutime, eĉ se la forumo kunigis ĝin kun alia mesaĝo: nur via parto ŝanĝiĝas.

Por ke same okazu pri tio, kion vi skribas en la forumo, la ponto devas publikigi ĝin per via propra Matrix-konto (duobla publikigo). La administrantoj de la servilo ŝaltas tion konton post konto:

1. `mautrix-mybb -config /data/config.yaml -generate-double-puppet @vi:via.domajno` skribas `double-puppet.yaml` apud la unua registro.
2. Deklaru tiun dosieron al la Matrix-servilo, poste restartigu ĝin.
3. Kopiu ĝian `as_token` en `matrix.double_puppet_token`, poste restartigu la ponton.

La ponto tiam povas agi kiel tiu konto, kaj nur tiu; nenio, kion ĝi faras aliloke, estas sendata al la ponto. Viaj pli fruaj mesaĝoj estas republikigitaj sub via nomo, kune kun tiuj, kiuj sekvis ilin en la fadeno. Mesaĝon kun aranĝo en la forumo oni ne ŝanĝas el Matrix, por ne perdi ĝin: respondu al ĝi per `!edit`, aŭ ŝanĝu ĝin en la forumo.

## Kio estas legata
La indekso ĉiuminute; forumo nur kiam ĝia linio ŝanĝiĝas. Unufoje ĉiuj paĝoj de temoj de ĉiu forumo (`sync.forum_pages` limigas ilin), poste nur la unua; por nova temo, ĝis kvin paĝoj (`sync.history_pages`). Kunsendaĵoj, enketoj kaj privataj mesaĝoj estas kopiataj (`sync.private_messages: false` malŝaltas ĉi lastajn). La petoj estas apartigitaj je duona sekundo; la cetero estas relegata ĉiun `sync.full_interval` (6 horoj).

La 20 plej lastatempe aktivaj temoj estas relegataj ĉiujn 5 minutojn (`sync.recent_threads`, `sync.recent_interval`): tiom daŭras, ĝis ŝanĝo aŭ forigo farita en la forumo alvenas en Matrix. Pli malnovaj temoj atendas la kompletan relegon.

## Limoj
- La forigo de tuta temo ne estas rimarkata.
- La forumo povas marki temojn kiel legitajn.
- La legado dependas de la paĝoj de la etoso: tre modifita etoso eble ne estas komprenata.
- Korekto farita en la forumo al mesaĝo sendita el Matrix alvenas nur kun duobla publikigo, kaj ne se ĝi estis kunigita kun alia.
- Ensaluti per alia foruma konto kreas novajn ĉambrojn; la malnovaj restas en Matrix, sen ĝisdatigo.

## Antaŭ ol uzi ĝin
> Privataj mesaĝoj kaj mesaĝoj rezervitaj al membroj estas kopiataj neĉifritaj sur vian Matrix-servilon, kie ĝia administranto povas legi ilin. La forumo markas la legitajn privatajn mesaĝojn kiel legitaj. Mesaĝoj rezervitaj al membroj estas kopiataj sur vian Matrix-servilon, kie ĝiaj administrantoj povas legi ilin. Petu la konsenton de la forumaj administrantoj; ili rajtas rifuzi tian aliron.

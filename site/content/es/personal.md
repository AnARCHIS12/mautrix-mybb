# Modo personal
Tiene una cuenta en un foro que no administra. La pasarela se conecta con esa cuenta y lee las páginas, como un navegador.

## Lo que recibe
Un Space privado con el logotipo del foro, con una sala por cada foro visible para su cuenta, incluidos los reservados a miembros. Solo usted está invitado.

## Conectarse
Invite a `@_mybb_bot:su.servidor` a una conversación privada y envíe `!mybb login <usuario> <contraseña>`. El mensaje se borra y la contraseña no se guarda; la sesión sí, cifrada.

## Lo que se lee
La primera página de temas de cada foro y la última página de cada tema. Las peticiones se espacian medio segundo. Los cambios y borrados se releen cada `sync.full_interval`.

## Límites
- No se detecta el borrado de un tema entero.
- El foro puede marcar los temas como leídos.
- La lectura depende de las páginas del tema visual: uno muy modificado puede no entenderse.
- Cuando MyBB fusiona varios de sus mensajes, modifíquelos o bórrelos en el foro.
- Conectarse con otra cuenta del foro crea salas nuevas; las antiguas quedan en Matrix, sin actualizarse.

## Antes de usarlo
> Los mensajes reservados a miembros se copian en su servidor Matrix, donde quien lo administra puede leerlos. Pida el acuerdo de la administración del foro, que puede rechazar este tipo de acceso.

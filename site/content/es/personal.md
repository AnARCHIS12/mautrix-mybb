# Modo personal
Tiene una cuenta en un foro que no administra. La pasarela se conecta con esa cuenta y lee las páginas, como un navegador.

## Lo que recibe
Un Space privado con el logotipo del foro, con una sala por cada foro visible para su cuenta, incluidos los reservados a miembros. Solo usted está invitado.

## Conectarse
Invite a `@_mybb_bot:su.servidor` a una conversación privada y envíe `!mybb login <usuario> <contraseña>`. El mensaje se borra y la contraseña no se guarda; la sesión sí, cifrada.

## Qué se lee
El índice cada minuto; un foro solo cuando cambia su línea. Una vez, todas las páginas de temas de cada foro (`sync.forum_pages` las limita), después solo la primera; para un tema nuevo, hasta cinco páginas (`sync.history_pages`). Se copian adjuntos, encuestas y mensajes privados (`sync.private_messages: false` excluye estos últimos). Las peticiones se espacian medio segundo; las modificaciones y borrados se releen cada `sync.full_interval` (6 horas).

## Límites
- No se detecta el borrado de un tema entero.
- El foro puede marcar los temas como leídos.
- La lectura depende de las páginas del tema visual: uno muy modificado puede no entenderse.
- Cuando MyBB fusiona varios de sus mensajes, modifíquelos o bórrelos en el foro.
- Conectarse con otra cuenta del foro crea salas nuevas; las antiguas quedan en Matrix, sin actualizarse.

## Antes de usarlo
> Los mensajes privados y los reservados a miembros se copian sin cifrar en su servidor Matrix, donde su administración puede leerlos. El foro marca como leídos los mensajes privados copiados. Los mensajes reservados a miembros se copian en su servidor Matrix, donde quien lo administra puede leerlos. Pida el acuerdo de la administración del foro, que puede rechazar este tipo de acceso.

# Modo personal
Tiene una cuenta en un foro que no administra. La pasarela se conecta con esa cuenta y lee las páginas, como un navegador.

## Lo que recibe
Un Space privado con el logotipo del foro, con una sala por cada foro visible para su cuenta, incluidos los reservados a miembros. Solo usted está invitado.

## Conectarse
Invite a `@_mybb_bot:su.servidor` a una conversación privada y envíe `!mybb login <usuario> <contraseña>`. El mensaje se borra y la contraseña no se guarda; la sesión sí, cifrada.

## Modificar y borrar con los botones de su aplicación

Lo que envía desde Matrix se modifica y se borra de forma normal, aunque el foro lo haya unido a otro mensaje: solo cambia su parte.

Para que lo que escribe en el foro funcione igual, la pasarela debe publicarlo con su propia cuenta Matrix (doble publicación). La administración del servidor lo activa cuenta por cuenta:

1. `mautrix-mybb -config /data/config.yaml -generate-double-puppet @usted:su.dominio` escribe `double-puppet.yaml` junto al primer registro.
2. Declare ese fichero en el servidor Matrix y reinícielo.
3. Copie su `as_token` en `matrix.double_puppet_token` y reinicie la pasarela.

La pasarela puede entonces actuar como esa cuenta, y solo como ella; nada de lo que haga en otros lugares se le envía. Sus mensajes anteriores se publican de nuevo con su nombre, junto con los que les seguían en el hilo. Un mensaje con formato en el foro no se modifica desde Matrix, para no perderlo: respóndale con `!edit` o modifíquelo en el foro.

## Qué se lee
El índice cada minuto; un foro solo cuando cambia su línea. Una vez, todas las páginas de temas de cada foro (`sync.forum_pages` las limita), después solo la primera; para un tema nuevo, hasta cinco páginas (`sync.history_pages`). Se copian adjuntos, encuestas y mensajes privados (`sync.private_messages: false` excluye estos últimos). Las peticiones se espacian medio segundo; lo demás se relee cada `sync.full_interval` (6 horas).

Los 20 temas con actividad más reciente se releen cada 5 minutos (`sync.recent_threads`, `sync.recent_interval`): es lo que tarda en llegar a Matrix un cambio o un borrado hecho en el foro. Los temas más antiguos esperan a la relectura completa.

## Límites
- No se detecta el borrado de un tema entero.
- El foro puede marcar los temas como leídos.
- La lectura depende de las páginas del tema visual: uno muy modificado puede no entenderse.
- Una corrección hecha en el foro a un mensaje enviado desde Matrix solo llega con la doble publicación, y no si se unió con otro.
- Conectarse con otra cuenta del foro crea salas nuevas; las antiguas quedan en Matrix, sin actualizarse.

## Antes de usarlo
> Los mensajes privados y los reservados a miembros se copian sin cifrar en su servidor Matrix, donde su administración puede leerlos. El foro marca como leídos los mensajes privados copiados. Los mensajes reservados a miembros se copian en su servidor Matrix, donde quien lo administra puede leerlos. Pida el acuerdo de la administración del foro, que puede rechazar este tipo de acceso.

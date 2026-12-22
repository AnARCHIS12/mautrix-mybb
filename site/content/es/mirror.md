# Modo espejo
Usted administra el foro y quiere salas comunes para todo un colectivo.

## Lo que hace falta
- Una cuenta de base de datos limitada a `SELECT`.
- Una cuenta del foro para el robot, en un grupo inscrito en `postmergeuignore` (si no, la pasarela no arranca) y sin espera entre mensajes.

## Lo que se copia
Solo los foros que los invitados pueden leer. Un foro que pasa a privado se retira del espacio. El Space principal es `#_mybb_forum:su.servidor`.

## Escribir con su nombre
Sin cuenta vinculada, el mensaje aparece con la cuenta del robot y su nombre Matrix. Tras `!mybb login`, aparece con su cuenta del foro.

## Límites
- Un cambio hecho en el foro llega como edición: el texto antiguo queda en el historial de Matrix.
- El primer mensaje de un tema con respuestas no se borra desde Matrix.
- Nada se escribe en la base: todo pasa por los formularios del foro.

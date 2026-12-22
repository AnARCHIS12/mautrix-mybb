# Resolución de problemas
## El robot no responde
Compruebe que la conversación no esté cifrada, que solo estén usted y el robot, y que el servidor cargue `data/registration.yaml`.

## «Su sesión en el foro ha caducado»
El foro ya no acepta la sesión: envíe de nuevo `!mybb login`.

## «Resultado desconocido»
Se perdió la respuesta del foro. Mire el foro antes de reenviar el mensaje.

## Faltan temas
En modo personal solo se lee la primera página de cada foro. Un foro ausente no es visible para su cuenta, o para los invitados.

## Leer los registros
```bash
docker compose -f docker/compose.yaml --env-file .env logs -f mautrix-mybb
```

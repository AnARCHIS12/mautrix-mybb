# Uso
## Órdenes
Envíelas al robot en una conversación privada sin cifrar.

| Orden | Efecto |
|---|---|
| `!mybb login <usuario> <contraseña>` | vincula su cuenta del foro |
| `!mybb logout` | olvida la sesión |
| `!mybb help` | recuerda las órdenes |

## Responder
Escriba en el hilo del tema. Modificar o borrar su mensaje en Matrix lo modifica o borra en el foro.

## Abrir un tema
En modo personal, un mensaje simple fuera de un hilo abre un tema: la primera línea es el título y el resto el texto. Atención: se publica en el foro. En modo espejo:

```text
!topic Título del tema
El texto en la línea siguiente.
```

## En modo personal
| Orden | Efecto |
|---|---|
| enviar una imagen o un archivo | adjunto del mensaje (20 MiB como máximo, según las reglas del foro) |
| `!search <palabras>` | busca en el foro |
| `!vote <número>` (en el hilo) | vota en la encuesta |
| respondiendo a su mensaje: `!edit <texto>`, `!delete` | también para mensajes escritos en el foro |
| `!pm <usuario> \| <asunto>` en «Mensajes privados» | nuevo mensaje privado; para responder, responda a un mensaje |

## Lo que no pasa
Las reacciones (MyBB no tiene), las salas cifradas y, en modo espejo, los archivos.

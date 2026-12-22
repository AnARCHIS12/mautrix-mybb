# Seguridad
## Contraseña y sesión
La contraseña se usa una vez. La sesión del foro se cifra (AES-GCM) con `secret_key` y se une a su cuenta Matrix. `!mybb logout` la olvida.

## Quién puede leer
En modo espejo, solo salen del foro los foros públicos. En modo personal, las salas solo le invitan a usted, pero quien administra su servidor Matrix puede leerlas: no hay cifrado de extremo a extremo.

## Quién puede escribir
Solo las cuentas de los servidores de `matrix.allowed_servers`. La federación de las salas está desactivada por defecto.

## Lo que la pasarela evita
- Un mensaje nunca se envía dos veces al foro: en caso de duda, le pide que lo compruebe.
- El HTML del foro se reconstruye con etiquetas permitidas, sin copiarse.
- Las imágenes solo se toman del propio foro.

## Comunicar un fallo
Abra un tique en el repositorio de GitHub que solo pida un contacto privado, sin detalles del fallo.

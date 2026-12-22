# Dépannage
## Le robot ne répond pas
Vérifiez que la conversation n'est pas chiffrée, qu'elle ne contient que vous et le robot, et que `data/registration.yaml` est chargé par le serveur Matrix.

## « Votre session sur le forum a expiré »
Le forum n'accepte plus la session : envoyez de nouveau `!mybb login`.

## « Résultat inconnu »
La réponse du forum s'est perdue. Regardez le forum avant de renvoyer le message.

## Des sujets manquent
En mode personnel, seule la première page de chaque forum est lue. Un forum absent n'est pas visible pour votre compte ou pour les invités.

## Lire les journaux
```bash
docker compose -f docker/compose.yaml --env-file .env logs -f mautrix-mybb
```

# Sécurité
## Mot de passe et session
Le mot de passe sert une fois. La session du forum est chiffrée (AES-GCM) avec `secret_key` et liée à votre compte Matrix. `!mybb logout` l'oublie.

## Qui peut lire
En mode miroir, seuls les forums publics sortent du forum. En mode personnel, les salons n'invitent que vous, mais l'administration de votre serveur Matrix peut les lire : les salons ne sont pas chiffrés de bout en bout.

## Qui peut écrire
Seuls les comptes des serveurs listés dans `matrix.allowed_servers`. La fédération des salons est désactivée par défaut.

## Ce que la passerelle évite
- Un message n'est jamais envoyé deux fois au forum : en cas de doute, elle vous demande de vérifier.
- Le HTML du forum est reconstruit à partir de balises autorisées, sans être recopié.
- Les images ne sont prises que sur le forum lui-même.

## Signaler une faille
Ouvrez un ticket sur le dépôt GitHub qui demande seulement un contact privé, sans détails de la faille.

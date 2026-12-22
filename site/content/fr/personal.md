# Mode personnel
Vous avez un compte sur un forum que vous n'administrez pas. La passerelle s'y connecte avec ce compte et lit les pages, comme un navigateur.

## Ce que vous obtenez
Un Space privé portant le logo du forum, avec un salon par forum visible par votre compte, y compris les forums réservés aux membres. Vous seul y êtes invité.

## Se connecter
Invitez `@_mybb_bot:votre.serveur` dans une conversation privée, puis envoyez `!mybb login <pseudo> <mot de passe>`. Le message est effacé, le mot de passe n'est pas conservé ; la session l'est, chiffrée.

## Modifier et supprimer avec les boutons de votre application

Ce que vous envoyez depuis Matrix se modifie et se supprime normalement, même si le forum l'a réuni avec un autre message : seule votre partie change.

Pour que ce soit aussi le cas de ce que vous écrivez sur le forum, la passerelle doit le publier sous votre propre compte Matrix (« double publication »). L'administration du serveur l'active compte par compte :

1. `mautrix-mybb -config /data/config.yaml -generate-double-puppet @vous:votre.domaine` écrit `double-puppet.yaml` à côté du premier enregistrement.
2. Déclarez ce fichier au serveur Matrix, puis redémarrez-le.
3. Copiez son `as_token` dans `matrix.double_puppet_token`, puis redémarrez la passerelle.

La passerelle peut alors agir en tant que ce compte, et lui seul ; rien de ce qu'il fait ailleurs ne lui est envoyé. Vos anciens messages sont republiés sous votre nom, avec ceux qui les suivaient dans le fil. Un message qui a une mise en forme sur le forum ne se modifie pas depuis Matrix, pour ne pas la perdre : répondez-lui avec `!edit`, ou modifiez-le sur le forum.

## Ce qui est lu
L'index chaque minute ; un forum seulement quand sa ligne change. Une fois toutes les pages de sujets de chaque forum (`sync.forum_pages` les limite), ensuite la première seulement ; pour un sujet nouveau, jusqu'à cinq pages (`sync.history_pages`). Les pièces jointes, les sondages et les messages privés sont copiés (`sync.private_messages: false` écarte ces derniers). Les requêtes sont espacées d'une demi-seconde ; le reste est relu toutes les `sync.full_interval` (6 heures).

Les 20 sujets les plus récemment actifs sont relus toutes les 5 minutes (`sync.recent_threads`, `sync.recent_interval`) : c'est le délai pour qu'une modification ou une suppression faite sur le forum arrive dans Matrix. Pour les sujets plus anciens, elle attend la relecture complète.

## Limites
- La suppression d'un sujet entier n'est pas détectée.
- Le forum peut marquer les sujets comme lus.
- La lecture dépend des pages du thème : un thème très modifié peut ne pas être compris.
- Une correction faite sur le forum à un message envoyé depuis Matrix n'arrive qu'avec la double publication, et pas s'il a été réuni avec un autre.
- Se connecter avec un autre compte du forum crée de nouveaux salons ; les anciens restent dans Matrix, sans mise à jour.

## Avant de l'utiliser
> Les messages privés et les messages réservés aux membres sont copiés sans chiffrement sur votre serveur Matrix, où son administration peut les lire. Le forum marque comme lus les messages privés copiés. Des messages réservés aux membres sont copiés sur votre serveur Matrix, lisibles par qui l'administre. Demandez l'accord de l'administration du forum, qui peut refuser ce type d'accès.

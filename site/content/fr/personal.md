# Mode personnel
Vous avez un compte sur un forum que vous n'administrez pas. La passerelle s'y connecte avec ce compte et lit les pages, comme un navigateur.

## Ce que vous obtenez
Un Space privé portant le logo du forum, avec un salon par forum visible par votre compte, y compris les forums réservés aux membres. Vous seul y êtes invité.

## Se connecter
Invitez `@_mybb_bot:votre.serveur` dans une conversation privée, puis envoyez `!mybb login <pseudo> <mot de passe>`. Le message est effacé, le mot de passe n'est pas conservé ; la session l'est, chiffrée.

## Ce qui est lu
L'index chaque minute ; un forum seulement quand sa ligne change. Une fois toutes les pages de sujets de chaque forum (`sync.forum_pages` les limite), ensuite la première seulement ; pour un sujet nouveau, jusqu'à cinq pages (`sync.history_pages`). Les pièces jointes, les sondages et les messages privés sont copiés (`sync.private_messages: false` écarte ces derniers). Les requêtes sont espacées d'une demi-seconde ; les modifications et suppressions sont relues toutes les `sync.full_interval` (6 heures).

## Limites
- La suppression d'un sujet entier n'est pas détectée.
- Le forum peut marquer les sujets comme lus.
- La lecture dépend des pages du thème : un thème très modifié peut ne pas être compris.
- Quand MyBB fusionne plusieurs de vos messages, modifiez-les ou supprimez-les sur le forum.
- Se connecter avec un autre compte du forum crée de nouveaux salons ; les anciens restent dans Matrix, sans mise à jour.

## Avant de l'utiliser
> Les messages privés et les messages réservés aux membres sont copiés sans chiffrement sur votre serveur Matrix, où son administration peut les lire. Le forum marque comme lus les messages privés copiés. Des messages réservés aux membres sont copiés sur votre serveur Matrix, lisibles par qui l'administre. Demandez l'accord de l'administration du forum, qui peut refuser ce type d'accès.

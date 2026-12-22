# Mode personnel
Vous avez un compte sur un forum que vous n'administrez pas. La passerelle s'y connecte avec ce compte et lit les pages, comme un navigateur.

## Ce que vous obtenez
Un Space privé portant le logo du forum, avec un salon par forum visible par votre compte, y compris les forums réservés aux membres. Vous seul y êtes invité.

## Se connecter
Invitez `@_mybb_bot:votre.serveur` dans une conversation privée, puis envoyez `!mybb login <pseudo> <mot de passe>`. Le message est effacé, le mot de passe n'est pas conservé ; la session l'est, chiffrée.

## Ce qui est lu
La première page des sujets de chaque forum et la dernière page de chaque sujet. Les requêtes sont espacées d'une demi-seconde. Les modifications et suppressions sont relues toutes les `sync.full_interval`.

## Limites
- La suppression d'un sujet entier n'est pas détectée.
- Le forum peut marquer les sujets comme lus.
- La lecture dépend des pages du thème : un thème très modifié peut ne pas être compris.
- Quand MyBB fusionne plusieurs de vos messages, modifiez-les ou supprimez-les sur le forum.
- Se connecter avec un autre compte du forum crée de nouveaux salons ; les anciens restent dans Matrix, sans mise à jour.

## Avant de l'utiliser
> Des messages réservés aux membres sont copiés sur votre serveur Matrix, lisibles par qui l'administre. Demandez l'accord de l'administration du forum, qui peut refuser ce type d'accès.

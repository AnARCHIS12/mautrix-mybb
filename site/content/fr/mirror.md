# Mode miroir
Vous administrez le forum et voulez des salons communs pour tout un collectif.

## Ce qu'il faut
- Un compte de base de données limité à `SELECT`.
- Un compte du forum pour le robot, placé dans un groupe inscrit dans `postmergeuignore` (sinon la passerelle ne démarre pas) et sans délai entre messages.

## Ce qui est copié
Seuls les forums lisibles par les invités. Un forum devenu privé est retiré de l'espace. Le Space principal est `#_mybb_forum:votre.serveur`.

## Écrire sous son nom
Sans compte relié, un message paraît sous le compte du robot, avec votre nom Matrix. Après `!mybb login`, il paraît sous votre compte du forum.

## Limites
- Une modification faite sur le forum arrive comme une édition : l'ancien texte reste dans l'historique Matrix.
- Le premier message d'un sujet qui a des réponses n'est pas supprimé depuis Matrix.
- Rien n'est écrit dans la base : tout passe par les formulaires du forum.

# Utilisation
## Commandes
À envoyer au robot en conversation privée, sans chiffrement.

| Commande | Effet |
|---|---|
| `!mybb login <pseudo> <mot de passe>` | relie votre compte du forum |
| `!mybb logout` | oublie la session |
| `!mybb help` | rappelle les commandes |

## Répondre
Écrivez dans le fil du sujet. Modifier ou supprimer votre message dans Matrix le modifie ou le supprime sur le forum.

## Ouvrir un sujet
En mode personnel, un simple message hors d'un fil ouvre un sujet : la première ligne est le titre, le reste le texte. Attention, il paraît sur le forum. En mode miroir :

```text
!topic Titre du sujet
Le texte à la ligne.
```

## En mode personnel
| Commande | Effet |
|---|---|
| envoyer une image ou un fichier | pièce jointe du message (20 Mio au plus, selon les règles du forum) |
| `!search <mots>` | cherche sur le forum |
| `!vote <numéro>` (dans le fil) | vote au sondage |
| en réponse à votre message : `!edit <texte>`, `!delete` | aussi pour les messages écrits sur le forum |
| `!pm <pseudo> \| <sujet>` dans « Messages privés » | nouveau message privé ; pour répondre, répondez au message |

## Ce qui ne passe pas
Les réactions (MyBB n'en a pas), les salons chiffrés et, en mode miroir, les fichiers.

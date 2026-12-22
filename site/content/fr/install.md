# Installation
Il faut Docker, un serveur Matrix qui accepte les application services (Tuwunel, Synapse) et l'adresse du forum (MyBB 1.8).

## 1. Récupérer les fichiers
```bash
git clone https://github.com/AnARCHIS12/mautrix-mybb.git && cd mautrix-mybb
```

```bash
mkdir data && cp config.example.yaml data/config.yaml
```

## 2. Choisir le mode
Dans `data/config.yaml`, réglez `mode` sur [`personal`](personal.html) (votre compte, sans accès à la base) ou [`mirror`](mirror.html) (vous administrez le forum), puis `mybb.url` et la partie `matrix`.

## 3. Écrire les secrets
Créez un fichier `.env` :

```text
BRIDGE_DB_PASSWORD=un-mot-de-passe-au-hasard
BRIDGE_SECRET_KEY=au-moins-32-caracteres-au-hasard
```

En mode miroir, ajoutez `MYBB_DB_PASSWORD` et `MYBB_BOT_PASSWORD`. Gardez ce fichier pour vous.

## 4. Déclarer la passerelle au serveur Matrix
```bash
docker run --rm --user "$(id -u):$(id -g)" --env-file .env -v "$PWD/data:/data" ghcr.io/anarchis12/mautrix-mybb:latest -config /data/config.yaml -generate-registration
```

Donnez `data/registration.yaml` à votre serveur (Tuwunel : dossier `TUWUNEL_APPSERVICE_DIR` ; Synapse : `app_service_config_files`) puis redémarrez-le.

## 5. Lancer
```bash
BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

## Réglages
Chaque réglage est expliqué dans `config.example.yaml`.

| Réglage | Valeurs |
|---|---|
| `mode` | `mirror`, `personal` |
| `language` | `eo`, `fr`, `en`, `es` |
| `mybb.url` | https://forum.example.org |
| `matrix.homeserver`, `matrix.domain` | https://matrix.example.org |
| `database_url` | PostgreSQL |
| `secret_key` | 32+ |
| `sync.interval`, `sync.full_interval` | `10s`, `5m` (`personal`: `1m`, `6h`) |
| `sync.history_pages`, `sync.forum_pages` | `5`, `1` |
| `sync.private_messages` | `true` |

## Mettre à jour
```bash
docker compose -f docker/compose.yaml --env-file .env pull && BRIDGE_UID="$(id -u)" docker compose -f docker/compose.yaml --env-file .env up -d
```

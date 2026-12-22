# Troubleshooting
## The robot does not answer
Check that the chat is not encrypted, holds only you and the robot, and that the homeserver loads `data/registration.yaml`.

## "Your forum session has expired"
The forum no longer accepts the session: send `!mybb login` again.

## "Unknown outcome"
The forum's answer was lost. Look at the forum before sending the message again.

## Topics are missing
In personal mode, only the first page of each forum is read. A missing forum is not visible to your account, or to guests.

## Read the logs
```bash
docker compose -f docker/compose.yaml --env-file .env logs -f mautrix-mybb
```

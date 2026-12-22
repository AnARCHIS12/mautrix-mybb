# Security
## Password and session
The password is used once. The forum session is encrypted (AES-GCM) with `secret_key` and bound to your Matrix account. `!mybb logout` forgets it.

## Who can read
In mirror mode, only public forums leave the forum. In personal mode, rooms invite only you, but the administrators of your homeserver can read them: rooms are not end-to-end encrypted.

## Who can write
Only accounts of the servers listed in `matrix.allowed_servers`. Room federation is off by default.

## What the bridge avoids
- A message is never sent to the forum twice: when in doubt, it asks you to check.
- The forum's HTML is rebuilt from allowed tags, never copied.
- Pictures are only taken from the forum itself.

## Report a flaw
Open an issue on the GitHub repository that only asks for a private contact, without details of the flaw.

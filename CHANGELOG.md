# Changelog

## 0.5.1

- Personal mode: log in with a forum account and get a private Space, without database access.
- Personal mode: MyBB merges, lost answers and account changes never cause a double post or a wrong removal.
- Image published on ghcr.io and documentation site.
- Login commands are recognised whatever spaces or invisible characters they contain.
- An unreadable Matrix event no longer blocks the queue.

## 0.5.0

- Categories, forums and topics of MyBB mirrored as Matrix Spaces, rooms and threads, with ghost accounts.
- Messages, edits and deletions carried both ways, without installing anything on the forum.
- Members can link their forum account through the bot; others are relayed by a robot account.
- Only forums readable by guests are bridged.

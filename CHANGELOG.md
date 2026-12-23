# Changelog

## 0.5.8

- Personal mode: `!vote` written on its own, without replying to a topic, is now refused instead of looking for a topic to vote in.

## 0.5.7

- New setting `matrix.flat_replies`: replies of a topic are shown in the room itself, as replies to its first message, instead of being hidden in a thread. Off by default; messages already copied stay where they are. With it, a new topic must be asked with `!topic`, so that a forgotten "reply" publishes nothing.

## 0.5.6

- Personal mode: optional double puppeting, so that what you wrote on the forum appears under your Matrix account and can be edited or deleted with your client's buttons.
- Personal mode: messages the forum joined in one post can be edited or deleted one by one.
- Personal mode: edits and removals made on the forum reach Matrix within minutes for recently active topics.
- Personal mode: an edit with the client's button no longer overwrites text added on the forum since.
- Personal mode: line breaks of forum posts are no longer doubled.
- Personal mode: removing the only post of a topic's last page now reaches Matrix.

## 0.5.5

- Personal mode: a post is no longer shown twice when earlier pages repeat it; copies already published are removed.

## 0.5.4

- Personal mode: after a restart, posts of an author already in a room are no longer lost on Tuwunel.

## 0.5.3

- Personal mode: existing topics beyond the first page of a forum are imported.

## 0.5.2

- Personal mode: pictures and files go to the forum as attachments, and attachments come back to Matrix.
- Personal mode: private messages in a room of their own, with replies and new messages.
- Personal mode: polls are shown and can be voted on; `!search` searches the forum.
- Personal mode: `!edit` and `!delete` also act on your own posts written on the forum.
- Personal mode: a plain message opens a topic, no `!topic` needed.
- Personal mode: earlier pages of a topic are imported when it is first met.
- Personal mode: far fewer requests, a forum is only read when its line on the index changes.
- Pictures hosted elsewhere appear as links.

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

# Personal mode
You have an account on a forum you do not run. The bridge logs in with that account and reads the pages, as a browser does.

## What you get
A private Space with the forum's logo, with one room per forum your account can see, members-only forums included. Only you are invited.

## Log in
Invite `@_mybb_bot:your.server` to a private chat, then send `!mybb login <username> <password>`. The message is removed and the password is not kept; the session is, encrypted.

## Editing and deleting with your client's buttons

What you send from Matrix can be edited and deleted as usual, even when the forum joined it with another message: only your part changes.

For what you write on the forum to work the same way, the bridge must publish it under your own Matrix account (double puppeting). The server administrator turns it on account by account:

1. `mautrix-mybb -config /data/config.yaml -generate-double-puppet @you:your.domain` writes `double-puppet.yaml` next to the first registration.
2. Declare that file on the Matrix server, then restart it.
3. Copy its `as_token` into `matrix.double_puppet_token`, then restart the bridge.

The bridge can then act as that account, and that one only; nothing it does elsewhere is sent to the bridge. Your earlier messages are published again under your name, with those that followed them in the thread. A message with formatting on the forum cannot be edited from Matrix, so that it is not lost: reply to it with `!edit`, or edit it on the forum.

## What is read
The index every minute; a forum only when its line changes. Once, every page of each forum's topic list (`sync.forum_pages` limits them), then only the first one; for a new topic, up to five pages (`sync.history_pages`). Attachments, polls and private messages are copied (`sync.private_messages: false` leaves the latter out). Requests are half a second apart; the rest is reread every `sync.full_interval` (6 hours).

The 20 most recently active topics are read again every 5 minutes (`sync.recent_threads`, `sync.recent_interval`): that is how long an edit or removal made on the forum takes to reach Matrix. Older topics wait for the full pass.

## Limits
- The removal of a whole topic is not noticed.
- The forum may mark topics as read.
- Reading depends on the theme's pages: a heavily modified theme may not be understood.
- A correction made on the forum to a message sent from Matrix only arrives with double puppeting, and not if it was joined with another.
- Logging in with another forum account creates new rooms; the old ones stay in Matrix, no longer updated.

## Before you use it
> Private and members-only messages are copied unencrypted to your homeserver, where its administrator can read them. The forum marks the copied private messages as read. Members-only messages are copied to your homeserver, where its administrators can read them. Ask the forum's administrators for their agreement; they may refuse this kind of access.

# Personal mode
You have an account on a forum you do not run. The bridge logs in with that account and reads the pages, as a browser does.

## What you get
A private Space with the forum's logo, with one room per forum your account can see, members-only forums included. Only you are invited.

## Log in
Invite `@_mybb_bot:your.server` to a private chat, then send `!mybb login <username> <password>`. The message is removed and the password is not kept; the session is, encrypted.

## What is read
The index every minute; a forum only when its line changes. Once, every page of each forum's topic list (`sync.forum_pages` limits them), then only the first one; for a new topic, up to five pages (`sync.history_pages`). Attachments, polls and private messages are copied (`sync.private_messages: false` leaves the latter out). Requests are half a second apart; edits and removals are reread every `sync.full_interval` (6 hours).

## Limits
- The removal of a whole topic is not noticed.
- The forum may mark topics as read.
- Reading depends on the theme's pages: a heavily modified theme may not be understood.
- When MyBB merges several of your messages, edit or delete them on the forum.
- Logging in with another forum account creates new rooms; the old ones stay in Matrix, no longer updated.

## Before you use it
> Private and members-only messages are copied unencrypted to your homeserver, where its administrator can read them. The forum marks the copied private messages as read. Members-only messages are copied to your homeserver, where its administrators can read them. Ask the forum's administrators for their agreement; they may refuse this kind of access.

# Usage
## Commands
Send them to the robot in an unencrypted private chat.

| Command | Effect |
|---|---|
| `!mybb login <username> <password>` | links your forum account |
| `!mybb logout` | forgets the session |
| `!mybb help` | lists the commands |

## Replying
Write in the topic's thread. Editing or deleting your message in Matrix edits or deletes it on the forum.

## Opening a topic
In personal mode, a plain message outside a thread opens a topic: the first line is the title, the rest the text. Note that it is published on the forum. In mirror mode:

```text
!topic Topic title
The text on the next line.
```

## In personal mode
| Command | Effect |
|---|---|
| send a picture or a file | attachment of the post (20 MiB at most, under the forum's rules) |
| `!search <words>` | searches the forum |
| `!vote <number>` (in the thread) | votes in the poll |
| replying to your message: `!edit <text>`, `!delete` | also for posts written on the forum |
| `!pm <username> \| <subject>` in "Private messages" | new private message; to answer, reply to a message |

## What does not go through
Reactions (MyBB has none), encrypted rooms and, in mirror mode, files.

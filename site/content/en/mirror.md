# Mirror mode
You run the forum and want shared rooms for a whole collective.

## What you need
- A database account limited to `SELECT`.
- A forum account for the robot, in a group listed in `postmergeuignore` (otherwise the bridge does not start) and without a delay between posts.

## What is copied
Only forums guests can read. A forum made private is removed from the space. The main Space is `#_mybb_forum:your.server`.

## Write under your name
Without a linked account, a message appears under the robot's account, with your Matrix name. After `!mybb login`, it appears under your forum account.

## Limits
- An edit made on the forum arrives as an edit: the old text stays in the Matrix history.
- The first message of a topic that has replies is not deleted from Matrix.
- Nothing is written to the database: everything goes through the forum's forms.

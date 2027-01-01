# Tectonic

The shared domain of the Tectonic clan's apps: members, their points and PB records, events, and the history of every change made to them. The API owns this data; the bot, website, sync and Tectonic Bingo use these terms.

## History

**Action**:
One change made by someone, or by an automated job, through one app, such as "gave points" or "removed all records of a member". It records who, which app, when, why, and every Change it made. Actions are never edited or deleted, apart from Forgetting a member.
_Avoid_: Event (that's a clan event), log entry, audit line (the bot's rendering of an Action)

**Change**:
One piece of data an Action created, altered or removed, with its state before and after.
_Avoid_: Diff, detail

**Change feed**:
The stream of notifications the API sends to connected apps after each committed Action, such as "records changed for these bosses" or "points changed for these members", so the bot can redraw boards and sync roles whichever app made the change. Best-effort: no backlog, and an app resyncs whenever it (re)connects.
_Avoid_: Event stream (an Event is a clan event), webhook

**Undo**:
An Action that reverses another Action, in full or for chosen kinds of its Changes. Undoing an Undo is a redo.
_Avoid_: Revert, rollback (rollback is the general ability, Undo is the act)

**Restore**:
The Undo offered when a member who left rejoins: putting back some or all of what their leaving removed.

**Forget**:
Removing a member's identity from history at their request: what is only theirs is deleted, and what they share with others keeps a placeholder instead of them.
_Avoid_: Delete (deleting a member is leaving, and stays in history)

## Points

**Point source**:
A kind of thing that earns points in a guild, and how many it's worth, such as event participation or a clan PB.
_Avoid_: Point event

**Point award**:
One time a member received (or lost) points: the amount, the Point source if any, the event if any, and the Action it came from. A member's points are the sum of their Point awards.
_Avoid_: Points transaction, grant

## Requests

**Member request**:
A member's submission waiting for a moderator to approve or deny: a PB, a split, a CA or an achievement, with a screenshot. Its points are fixed when it is made, and approving gives exactly that. It can be approved or denied from any app, once. It is cancelled if its submitter, or a member of its PB or CA team, leaves while it is pending.
_Avoid_: Submission, pending (as a noun), ticket

## Records

**Ranking**:
A boss's records in a guild, best first. A solo boss counts only each member's best record; a team boss counts every record. On equal values the older record ranks higher. The board shows the top positions (the guild's position count).
_Avoid_: Leaderboard (that's points)

**Clan PB**:
A record that takes #1 in its Ranking. It can give each team member the guild's `clan_pb` points: an approved member request does, and a moderator entering a record chooses.

**Team record**:
A PB record set by several members together. It exists only while all of its original members are in the guild; if any one leaves or is removed, the whole record is deleted.

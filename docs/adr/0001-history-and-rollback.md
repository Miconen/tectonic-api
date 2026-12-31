---
status: accepted
---

# History and rollback: current-state tables plus a complete history of Actions

Decided 2026-12-31 while grilling #98. Applies to every repo that writes data.

No change should permanently lose data, and a moderator's mistake must be undoable with a trail. So the tables stay the current state, as today, and every write also records one **Action** with its **Changes** (each affected row before and after), in the same transaction. We rejected event sourcing (the log is the truth, tables are rebuilt from it): it would make every feature an event plus replay code that has to stay correct forever, and fully derived state has caused performance trouble before. A complete before/after history still lets us rebuild the state at any past moment by walking it backwards. We don't build that view now, and backups stay the disaster path.

## Decisions

- **Action and Changes.** An Action records who (Discord ID, plus their display name at the time), which app (bot, website, sync, bingo), an optional reason the client can prefill, when, and its kind (for example "event payout" or "remove all records"). Its Changes are every row it created, altered or deleted. Database triggers write the Changes, so a new endpoint can't forget them. The API writes the Action line at the start of the transaction.
- **Scope.** Every per-guild table. Shared catalog data (bosses, categories, the achievement list) is left out: it only changes through migrations, which git already tracks.
- **The API is the only writer.** Nothing writes to the database directly. `tectonic-sync` gets reworked to call the API, or absorbed into it (decided later). Writes must carry `X-Actor-ID`, `X-Actor-Name` and `X-Client`. They're trusted, like `X-Actor-ID` today, until per-app keys (#96).
- **Starting point.** The migration that adds history records one starting-state Action holding every existing row. History begins there and is kept forever.
- **No soft deletes.** History is the recovery path, so tables don't get `deleted_at` columns (supersedes the per-table plan in #47). The domain rules don't change: a team record keeps all its original members or is deleted, and a member who leaves loses their records.
- **Undo and redo** work on a whole Action, or on chosen kinds of its Changes. They're Actions themselves, so they can be undone too. Any moderator can undo any Action, of any age.
  - An undo is refused if a later Action changed the same rows, and it names that Action.
  - Points are the exception: an award is undone by reversing its amount, which never conflicts.
  - A team record is restored only if all its members are still in the guild.
- **Restoring a rejoining member.** When a member who left rejoins, the website offers moderators a full or partial restore of what their leave removed (points, records, CAs, achievements, RSNs). It is never automatic.
- **Point awards.** Each time a member gets points, one Point award is written (member, amount, Point source, event if any, and the Action it came from). `users.points` stays as the total and must always equal the sum of the member's Point awards. A one-time payout, such as an event's, is unique, so it can't happen twice (#94).
- **Forgetting a member** is the only exception to never changing history. It's an admin-only Action, for privacy requests. It deletes history that is only about that member, and replaces their identity with a placeholder in history they share with others (team records, Actions that affected several members), so totals and other members' restores keep working. A member gets a copy of their data only if they ask.
- **The bot's change feed (#97) is the list of Actions.** The bot reads Actions in order, resumes from the last one it handled, and does every Discord side effect from them: board redraws, audit lines rendered from Actions, rank roles. Its own commands go through the same path. History replaces the log channel's JSON dumps as the place deleted data is kept (#114).
- **Permissions.** One moderator level for now. Every Action already records its actor, so finer permissions (#115) need no change to this model.

## Not decided here

Idempotency keys for retried requests (#94, apart from unique one-time payouts), a screen for viewing or rewinding the whole guild at a past moment, and per-app keys (#96).

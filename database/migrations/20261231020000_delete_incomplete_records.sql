-- One-time cleanup of records whose team is incomplete.
--
-- Since #82, removing a user deletes every record they were on, so a record
-- always keeps its full team. Records left behind by users removed before that
-- (and by the old remove-teammate behaviour) still have members missing: some
-- have nobody at all, and some team records are short-handed, e.g. a ToB 4-man
-- with three people. This deletes them so the next record moves up.
--
-- Team size comes from the boss name: solo bosses need one member, and names
-- ending in _N (tob_4, cox_2...) need at least N. ToA (raid level) and
-- Sepulchre (floor) also end in a number that isn't a team size, so they are
-- only checked for having nobody.

-- +goose Up
-- +goose StatementBegin
DELETE FROM "records"
WHERE "record_id" IN (
    SELECT r.record_id
    FROM "records" r
    JOIN "bosses" b ON b.name = r.boss_name
    LEFT JOIN "teams" t ON t.record_id = r.record_id
    GROUP BY r.record_id, b.name, b.solo
    HAVING COUNT(t.user_id) = 0
        OR (b.solo AND COUNT(t.user_id) <> 1)
        OR (b.name ~ '_[0-9]+$'
            AND b.name !~ '^(toa|sep)_'
            AND COUNT(t.user_id) < substring(b.name FROM '_([0-9]+)$')::int)
);
-- +goose StatementEnd

-- +goose Down
-- Deleted records can't be recreated here: restore them from a backup.
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd

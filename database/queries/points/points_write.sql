-- name: InsertPointAwards :many
-- One award per listed user who is a member of the guild; others are skipped.
-- The point_award triggers add each amount to users.points and attach the
-- award to the transaction's action.
INSERT INTO point_award (guild_id, user_id, amount, point_source, event_id, wom_competition_id)
SELECT u.guild_id, u.user_id, a.amount,
       sqlc.narg('point_source')::varchar, sqlc.narg('event_id')::varchar, sqlc.narg('wom_competition_id')::int
FROM (SELECT unnest(@user_ids::text[]) AS user_id, unnest(@amounts::int[]) AS amount) a
JOIN users u ON u.user_id = a.user_id AND u.guild_id = @guild_id
RETURNING user_id, amount;

-- name: UpdateGuildPointSource :execrows
UPDATE point_sources ps
SET points = @points
WHERE ps.guild_id = @guild_id
AND ps.source = @point_source;

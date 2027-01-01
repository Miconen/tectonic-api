-- name: GetGuildPointSources :many
SELECT "source", "points", "name" FROM point_sources WHERE guild_id = @guild_id;

-- name: GetPointsValue :one
SELECT points
FROM point_sources
WHERE source = @event
AND guild_id = @guild_id;


-- name: GetUsersPoints :many
SELECT user_id, guild_id, points
FROM users
WHERE guild_id = @guild_id
AND user_id = ANY(@user_ids::text[]);

-- name: GetPointAwardMismatches :many
-- Members whose points aren't the sum of their point awards. Always empty
-- unless something bypassed the point_award triggers.
SELECT u.guild_id, u.user_id, u.points, coalesce(sum(pa.amount), 0)::int AS awarded
FROM users u
LEFT JOIN point_award pa ON pa.guild_id = u.guild_id AND pa.user_id = u.user_id
WHERE sqlc.narg('guild_id')::text IS NULL OR u.guild_id = sqlc.narg('guild_id')::text
GROUP BY u.guild_id, u.user_id, u.points
HAVING u.points <> coalesce(sum(pa.amount), 0);

-- name: GetCompetitionAwards :many
-- The members already paid for a Wise Old Man competition, and how much.
SELECT user_id, amount, action_id
FROM point_award
WHERE guild_id = @guild_id
AND wom_competition_id = @wom_competition_id;

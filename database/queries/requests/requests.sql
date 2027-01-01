-- name: CreateMemberRequest :one
INSERT INTO member_request (
    guild_id, kind, submitter_id, user_ids, points, point_source,
    boss_name, value, ca_name, achievement_name,
    channel_id, message_id, screenshot_url, mod_channel_id, mod_message_id
) VALUES (
    @guild_id, @kind, @submitter_id, @user_ids::varchar[], @points, sqlc.narg('point_source'),
    sqlc.narg('boss_name'), sqlc.narg('value'), sqlc.narg('ca_name'), sqlc.narg('achievement_name'),
    sqlc.narg('channel_id'), sqlc.narg('message_id'), sqlc.narg('screenshot_url'), sqlc.narg('mod_channel_id'), sqlc.narg('mod_message_id')
)
RETURNING *;

-- name: GetMemberRequest :one
SELECT * FROM member_request
WHERE guild_id = @guild_id AND request_id = @request_id;

-- name: ListMemberRequests :many
-- Pending requests oldest first (the queue); resolved ones newest first.
SELECT * FROM member_request
WHERE guild_id = @guild_id
AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY
    CASE WHEN status = 'pending' THEN request_id END ASC,
    request_id DESC
LIMIT @max_rows;

-- name: SetMemberRequestMessage :one
-- Only the refs given change; the others keep their value.
UPDATE member_request SET
    channel_id     = coalesce(sqlc.narg('channel_id'), channel_id),
    message_id     = coalesce(sqlc.narg('message_id'), message_id),
    screenshot_url = coalesce(sqlc.narg('screenshot_url'), screenshot_url),
    mod_channel_id = coalesce(sqlc.narg('mod_channel_id'), mod_channel_id),
    mod_message_id = coalesce(sqlc.narg('mod_message_id'), mod_message_id)
WHERE guild_id = @guild_id AND request_id = @request_id
RETURNING *;

-- name: ResolveMemberRequest :one
-- Claims a pending request. The row lock makes a second, concurrent resolve
-- wait and then find it no longer pending (no row).
UPDATE member_request SET
    status           = @status,
    resolved_at      = now(),
    resolved_by_id   = @resolved_by_id,
    resolved_by_name = @resolved_by_name,
    resolved_action  = current_setting('tectonic.action_id')::bigint,
    deny_reason      = sqlc.narg('deny_reason')
WHERE guild_id = @guild_id AND request_id = @request_id AND status = 'pending'
RETURNING *;

-- name: SetMemberRequestOutcome :exec
UPDATE member_request SET outcome = @outcome
WHERE request_id = @request_id;

-- name: GetCombatAchievementCompleters :many
SELECT user_id FROM user_combat_achievement
WHERE guild_id = @guild_id
AND combat_achievement_name = @combat_achievement_name
AND user_id = ANY(@user_ids::text[]);

-- name: UserHasAchievement :one
SELECT EXISTS (
    SELECT 1 FROM user_achievement
    WHERE guild_id = @guild_id AND user_id = @user_id AND achievement_name = @achievement_name
);

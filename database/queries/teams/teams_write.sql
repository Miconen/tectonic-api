-- name: AddToTeamByBoss :exec
INSERT INTO teams (record_id, user_id, guild_id)
VALUES (
    (SELECT r.record_id
     FROM records r
     JOIN bosses b ON r.boss_name = b.name
     JOIN value_types vt ON b.value_type = vt.name
     WHERE r.guild_id = @guild_id
       AND r.boss_name = @boss_name
     ORDER BY CASE WHEN vt.higher_is_better THEN -r.value ELSE r.value END ASC
     LIMIT 1),
    @user_id,
    @guild_id
);

-- name: AddToTeamById :exec
INSERT INTO teams (record_id, user_id, guild_id)
VALUES (
    @record_id,
    @user_id,
    @guild_id
);

-- A record needs its full team, so removing a teammate deletes the record
-- (and with it the rest of the team), like removing a user does.

-- name: RemoveFromTeamByBoss :execrows
DELETE FROM records rec
WHERE rec.record_id = (
    SELECT r.record_id
    FROM records r
    JOIN bosses b ON r.boss_name = b.name
    JOIN value_types vt ON b.value_type = vt.name
    WHERE r.guild_id = @guild_id
      AND r.boss_name = @boss_name
    ORDER BY CASE WHEN vt.higher_is_better THEN -r.value ELSE r.value END ASC
    LIMIT 1
)
AND rec.guild_id = @guild_id
AND EXISTS (
    SELECT 1 FROM teams t
    WHERE t.record_id = rec.record_id
      AND t.user_id = @user_id
      AND t.guild_id = @guild_id
);

-- name: RemoveFromTeamById :execrows
DELETE FROM records rec
WHERE rec.record_id = @record_id
AND rec.guild_id = @guild_id
AND EXISTS (
    SELECT 1 FROM teams t
    WHERE t.record_id = rec.record_id
      AND t.user_id = @user_id
      AND t.guild_id = @guild_id
);

-- name: CreateTeam :exec
INSERT INTO teams (record_id, user_id, guild_id)
SELECT @record_id, unnest(@user_ids::text[]), @guild_id;


-- name: DeleteTeam :exec
DELETE FROM teams WHERE record_id = @record_id AND guild_id = @guild_id;

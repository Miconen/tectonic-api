-- Member requests: PB, split, CA and achievement submissions waiting for a
-- moderator (#114). They lived in the bot's memory and were lost on every
-- restart; here they survive, and the website can review them too.
--
-- The points are fixed when the request is made: the API works them out from
-- the guild's point sources, and approving gives exactly that amount. For a PB
-- the request also holds the record it would create.
--
-- The screenshot stays on Discord: the request keeps the member's message (its
-- channel, ID and attachment URL), which the bot never deletes. Signed CDN
-- links expire, so whoever shows the image refreshes the URL through Discord.
--
-- A member who leaves has their pending requests cancelled, in the action that
-- removed them: every request they submitted, and every PB or CA they are on
-- (both write to every member). A split partner leaving cancels nothing.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE "member_request" (
    "request_id"       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "guild_id"         character varying(32) NOT NULL REFERENCES "guilds" ("guild_id") ON DELETE CASCADE,
    "kind"             text NOT NULL CHECK ("kind" IN ('pb', 'split', 'ca', 'achievement')),
    "status"           text NOT NULL DEFAULT 'pending' CHECK ("status" IN ('pending', 'approved', 'denied', 'cancelled')),
    -- Everyone on the request, the submitter first. Not foreign keys: requests
    -- stay in the table after a member leaves (pending ones are cancelled).
    "submitter_id"     character varying(32) NOT NULL,
    "user_ids"         character varying(32)[] NOT NULL CHECK ("user_ids"[1] = "submitter_id"),
    -- Points each awarded member gets on approval, fixed when the request is made.
    "points"           integer NOT NULL DEFAULT 0,
    "point_source"     character varying(32),
    -- pb
    "boss_name"        character varying(50),
    "value"            integer,
    -- ca
    "ca_name"          character varying(64),
    -- achievement
    "achievement_name" character varying(64),
    -- The member's Discord message, which holds the screenshot, and the mod
    -- channel copy that carries the buttons, if there is one.
    "channel_id"       character varying(32),
    "message_id"       character varying(32),
    "screenshot_url"   text,
    "mod_channel_id"   character varying(32),
    "mod_message_id"   character varying(32),
    "created_at"       timestamptz NOT NULL DEFAULT now(),
    "resolved_at"      timestamptz,
    "resolved_by_id"   text,
    "resolved_by_name" text,
    "resolved_action"  bigint REFERENCES "action" ("action_id"),
    "deny_reason"      text,
    -- What approving did: the record and the points given, as the approve
    -- response returned them.
    "outcome"          jsonb,

    CONSTRAINT "member_request_payload" CHECK (CASE "kind"
        WHEN 'pb'          THEN "boss_name" IS NOT NULL AND "value" IS NOT NULL
        WHEN 'split'       THEN "point_source" IS NOT NULL
        WHEN 'ca'          THEN "ca_name" IS NOT NULL
        WHEN 'achievement' THEN "achievement_name" IS NOT NULL
    END),
    CONSTRAINT "member_request_resolved" CHECK (("status" = 'pending') = ("resolved_at" IS NULL))
);

CREATE INDEX "member_request_pending_idx" ON "member_request" ("guild_id", "request_id") WHERE "status" = 'pending';
CREATE INDEX "member_request_guild_idx" ON "member_request" ("guild_id", "request_id");

CREATE TRIGGER record_change AFTER INSERT OR UPDATE OR DELETE ON "member_request"
    FOR EACH ROW EXECUTE FUNCTION record_change('request_id');

-- Cancels a leaving member's pending requests, whichever way they are removed.
-- The cancellation belongs to the removing action, and its actor resolved it.
CREATE FUNCTION cancel_member_requests() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    aid bigint := nullif(current_setting('tectonic.action_id', true), '')::bigint;
    who text := 'unknown';
    who_name text := '';
BEGIN
    SELECT "actor_id", "actor_name" INTO who, who_name FROM "action" WHERE "action_id" = aid;
    UPDATE "member_request" SET
        "status"           = 'cancelled',
        "resolved_at"      = now(),
        "resolved_by_id"   = coalesce(who, 'unknown'),
        "resolved_by_name" = coalesce(who_name, ''),
        "resolved_action"  = aid
    WHERE "guild_id" = OLD.guild_id
      AND "status" = 'pending'
      AND ("submitter_id" = OLD.user_id
           OR ("kind" IN ('pb', 'ca') AND OLD.user_id = ANY ("user_ids")));
    RETURN NULL;
END;
$$;

CREATE TRIGGER cancel_member_requests AFTER DELETE ON "users"
    FOR EACH ROW EXECUTE FUNCTION cancel_member_requests();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER cancel_member_requests ON "users";
DROP FUNCTION cancel_member_requests();
DROP TABLE "member_request";
DELETE FROM "change" WHERE "table_name" = 'member_request';
-- +goose StatementEnd

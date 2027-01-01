-- Point awards: every time a member gets (or loses) points (ADR 0001, #121).
--
-- A member's points are the sum of their point awards. users.points stays as
-- the total, and only triggers on point_award change it: inserting an award
-- adds its amount in the same statement, so the two can't drift apart, and a
-- direct write to users.points is refused.
--
-- An award can come from a point source (source points, CA points, a clan PB)
-- and be tied to an event or a Wise Old Man competition. A one-time payout is
-- unique: a member gets at most one award per competition and one per event.
--
-- Existing points become one opening_balance award per member with points.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE "point_award" (
    "award_id"           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "guild_id"           character varying(32) NOT NULL,
    "user_id"            character varying(32) NOT NULL,
    "amount"             integer NOT NULL,
    "point_source"       character varying(32),
    "event_id"           character varying(32),
    "wom_competition_id" integer,
    "action_id"          bigint NOT NULL REFERENCES "action" ("action_id"),

    FOREIGN KEY ("user_id", "guild_id") REFERENCES "users" ("user_id", "guild_id")
        ON UPDATE CASCADE ON DELETE CASCADE,
    -- A deleted source or event leaves the award, unlinked.
    FOREIGN KEY ("guild_id", "point_source") REFERENCES "point_sources" ("guild_id", "source")
        ON UPDATE CASCADE ON DELETE SET NULL ("point_source"),
    FOREIGN KEY ("event_id", "guild_id") REFERENCES "event" ("wom_id", "guild_id")
        ON UPDATE CASCADE ON DELETE SET NULL ("event_id"),

    CONSTRAINT "point_award_competition_once" UNIQUE ("guild_id", "wom_competition_id", "user_id"),
    CONSTRAINT "point_award_event_once" UNIQUE ("guild_id", "event_id", "user_id")
);

CREATE INDEX "point_award_user_idx" ON "point_award" ("guild_id", "user_id");
CREATE INDEX "point_award_action_idx" ON "point_award" ("action_id");

-- An award belongs to the transaction's action. One written outside the API
-- gets an unattributed action, like record_change gives any other write.
CREATE FUNCTION point_award_action() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.action_id IS NULL THEN
        NEW.action_id := nullif(current_setting('tectonic.action_id', true), '')::bigint;
    END IF;
    IF NEW.action_id IS NULL THEN
        INSERT INTO "action" ("kind", "guild_id", "actor_id", "client", "reason")
        VALUES (
            'unattributed',
            NEW.guild_id,
            'unknown',
            coalesce(nullif(current_setting('application_name', true), ''), 'unknown'),
            'Written outside the API'
        )
        RETURNING "action_id" INTO NEW.action_id;
        PERFORM set_config('tectonic.action_id', NEW.action_id::text, true);
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER point_award_action BEFORE INSERT ON "point_award"
    FOR EACH ROW EXECUTE FUNCTION point_award_action();

CREATE TRIGGER record_change AFTER INSERT OR UPDATE OR DELETE ON "point_award"
    FOR EACH ROW EXECUTE FUNCTION record_change('award_id');

-- Opening balances, before the total is kept by trigger (they are already in
-- users.points).
DO $$
DECLARE
    aid bigint;
BEGIN
    INSERT INTO "action" ("kind", "actor_id", "actor_name", "client", "reason")
    VALUES ('opening_balance', 'system', 'System', 'migration', 'Each member''s points from before point awards')
    RETURNING "action_id" INTO aid;
    PERFORM set_config('tectonic.action_id', aid::text, true);

    INSERT INTO "point_award" ("guild_id", "user_id", "amount", "action_id")
    SELECT "guild_id", "user_id", "points", aid
    FROM "users"
    WHERE "points" <> 0;

    PERFORM set_config('tectonic.action_id', '', true);
END;
$$;

-- Keeps users.points equal to the sum of the member's awards.
CREATE FUNCTION point_award_total() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        UPDATE "users" SET "points" = "points" - OLD.amount
        WHERE "user_id" = OLD.user_id AND "guild_id" = OLD.guild_id;
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        UPDATE "users" SET "points" = "points" + NEW.amount
        WHERE "user_id" = NEW.user_id AND "guild_id" = NEW.guild_id;
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER point_award_total AFTER INSERT OR UPDATE OR DELETE ON "point_award"
    FOR EACH ROW EXECUTE FUNCTION point_award_total();

-- users.points changes only through point_award_total (which runs one trigger
-- level down). A new member starts at 0.
CREATE FUNCTION users_points_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF pg_trigger_depth() < 2 AND (
        (TG_OP = 'INSERT' AND NEW.points <> 0) OR
        (TG_OP = 'UPDATE' AND NEW.points IS DISTINCT FROM OLD.points)
    ) THEN
        RAISE EXCEPTION 'users.points changes only through point_award'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER users_points_guard BEFORE INSERT OR UPDATE OF "points" ON "users"
    FOR EACH ROW EXECUTE FUNCTION users_points_guard();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER users_points_guard ON "users";
DROP FUNCTION users_points_guard();
DROP TABLE "point_award";
DROP FUNCTION point_award_total();
DROP FUNCTION point_award_action();
DELETE FROM "change" WHERE "table_name" = 'point_award';
-- The opening_balance action stays: actions are never deleted, and it has no
-- changes left.
-- +goose StatementEnd

-- History: every change to per-guild data is recorded (ADR 0001, #120).
--
-- An action is one change someone (or an automated job) made through one app.
-- Each row an action inserted, updated or deleted is a change, with the row as
-- it was before and after. Triggers write the changes, so no write path can
-- skip them. The API opens an action at the start of every write transaction
-- (begin_action); a write made any other way (tectonic-sync, a manual psql
-- session) gets an "unattributed" action of its own, so it is still recorded.
--
-- History starts with one starting_state action holding every existing row.
-- Shared catalog tables (bosses, categories, value_types, achievement) are left
-- out: they only change through migrations.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE "action" (
    "action_id"  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "guild_id"   character varying(32),
    "kind"       text NOT NULL,
    "actor_id"   text NOT NULL,
    "actor_name" text NOT NULL DEFAULT '',
    "client"     text NOT NULL,
    "reason"     text,
    "request_id" text,
    "created_at" timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX "action_guild_idx" ON "action" ("guild_id", "action_id");
CREATE INDEX "action_actor_idx" ON "action" ("actor_id", "action_id");

CREATE TABLE "change" (
    "change_id"  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "action_id"  bigint NOT NULL REFERENCES "action" ("action_id"),
    "table_name" text NOT NULL,
    "op"         char(1) NOT NULL CHECK ("op" IN ('I', 'U', 'D')),
    "row_key"    jsonb NOT NULL,
    "before"     jsonb,
    "after"      jsonb
);

CREATE INDEX "change_action_idx" ON "change" ("action_id");
-- Finding later changes to the same row (an undo's conflict check).
CREATE INDEX "change_row_idx" ON "change" ("table_name", "row_key", "change_id");

-- Opens an action for the current transaction; every change until commit is
-- attached to it. Returns the action id.
CREATE FUNCTION begin_action(
    p_kind text,
    p_guild_id text,
    p_actor_id text,
    p_actor_name text,
    p_client text,
    p_reason text,
    p_request_id text
) RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
    aid bigint;
BEGIN
    INSERT INTO "action" ("kind", "guild_id", "actor_id", "actor_name", "client", "reason", "request_id")
    VALUES (p_kind, p_guild_id, p_actor_id, coalesce(p_actor_name, ''), p_client, p_reason, p_request_id)
    RETURNING "action_id" INTO aid;
    PERFORM set_config('tectonic.action_id', aid::text, true);
    RETURN aid;
END;
$$;

-- Row trigger: records one change. Its arguments are the table's primary key
-- columns, which make up row_key.
CREATE FUNCTION record_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    aid bigint := nullif(current_setting('tectonic.action_id', true), '')::bigint;
    keyrow jsonb;
    rowkey jsonb := '{}';
    col text;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD IS NOT DISTINCT FROM NEW THEN
        RETURN NULL;
    END IF;

    keyrow := CASE WHEN TG_OP = 'INSERT' THEN to_jsonb(NEW) ELSE to_jsonb(OLD) END;
    FOREACH col IN ARRAY TG_ARGV LOOP
        rowkey := rowkey || jsonb_build_object(col, keyrow -> col);
    END LOOP;

    IF aid IS NULL THEN
        INSERT INTO "action" ("kind", "guild_id", "actor_id", "client", "reason")
        VALUES (
            'unattributed',
            keyrow ->> 'guild_id',
            'unknown',
            coalesce(nullif(current_setting('application_name', true), ''), 'unknown'),
            'Written outside the API'
        )
        RETURNING "action_id" INTO aid;
        PERFORM set_config('tectonic.action_id', aid::text, true);
    END IF;

    INSERT INTO "change" ("action_id", "table_name", "op", "row_key", "before", "after")
    VALUES (
        aid,
        TG_TABLE_NAME,
        left(TG_OP, 1),
        rowkey,
        CASE WHEN TG_OP <> 'INSERT' THEN to_jsonb(OLD) END,
        CASE WHEN TG_OP <> 'DELETE' THEN to_jsonb(NEW) END
    );
    RETURN NULL;
END;
$$;

-- The starting state, then a trigger on every per-guild table.
DO $$
DECLARE
    aid bigint;
    t record;
BEGIN
    INSERT INTO "action" ("kind", "actor_id", "actor_name", "client", "reason")
    VALUES ('starting_state', 'system', 'System', 'migration', 'History starts here: every row that existed before history')
    RETURNING "action_id" INTO aid;

    FOR t IN
        SELECT * FROM (VALUES
            ('guilds',                  ARRAY['guild_id']),
            ('users',                   ARRAY['user_id', 'guild_id']),
            ('rsn',                     ARRAY['wom_id', 'guild_id']),
            ('point_sources',           ARRAY['guild_id', 'source']),
            ('guild_bosses',            ARRAY['boss', 'guild_id']),
            ('guild_categories',        ARRAY['guild_id', 'category']),
            ('records',                 ARRAY['record_id']),
            ('teams',                   ARRAY['record_id', 'user_id', 'guild_id']),
            ('event',                   ARRAY['wom_id', 'guild_id']),
            ('event_participant',       ARRAY['event_id', 'user_id', 'guild_id']),
            ('combat_achievement',      ARRAY['name', 'guild_id']),
            ('user_combat_achievement', ARRAY['user_id', 'guild_id', 'combat_achievement_name']),
            ('user_achievement',        ARRAY['user_id', 'achievement_name', 'guild_id']),
            ('guild_ranks',             ARRAY['guild_id', 'name'])
        ) AS v(tbl, keys)
    LOOP
        EXECUTE format(
            'INSERT INTO "change" ("action_id", "table_name", "op", "row_key", "after")
             SELECT $1, %L, ''I'', (SELECT jsonb_object_agg(k, to_jsonb(x) -> k) FROM unnest($2::text[]) AS k), to_jsonb(x)
             FROM %I AS x',
            t.tbl, t.tbl
        ) USING aid, t.keys;

        EXECUTE format(
            'CREATE TRIGGER record_change AFTER INSERT OR UPDATE OR DELETE ON %I
             FOR EACH ROW EXECUTE FUNCTION record_change(%s)',
            t.tbl,
            (SELECT string_agg(quote_literal(k), ', ') FROM unnest(t.keys) AS k)
        );
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['guilds', 'users', 'rsn', 'point_sources', 'guild_bosses', 'guild_categories', 'records',
        'teams', 'event', 'event_participant', 'combat_achievement', 'user_combat_achievement', 'user_achievement', 'guild_ranks']
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS record_change ON %I', tbl);
    END LOOP;
END;
$$;
DROP FUNCTION record_change();
DROP FUNCTION begin_action(text, text, text, text, text, text, text);
DROP TABLE "change";
DROP TABLE "action";
-- +goose StatementEnd

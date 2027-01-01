-- A boss named for its team size (tob_4, cox_2, yama_1...) takes exactly that
-- many members, and a solo boss takes one. ToA (raid level) and Sepulchre
-- (floor) end in a number that isn't a team size, so any size goes there.
--
-- The API checks the exact size when a record is created. This trigger backs
-- it up for every other path: a team can never grow past its size.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION boss_team_size(boss_name text, solo boolean) RETURNS integer
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN solo THEN 1
        WHEN boss_name ~ '^(toa|sep)_' THEN NULL
        ELSE substring(boss_name FROM '_([0-9]+)$')::int
    END;
$$;

CREATE FUNCTION teams_team_size() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    size integer;
    members integer;
BEGIN
    SELECT boss_team_size(b.name, b.solo) INTO size
    FROM records r JOIN bosses b ON b.name = r.boss_name
    WHERE r.record_id = NEW.record_id;
    IF size IS NULL THEN
        RETURN NULL;
    END IF;
    SELECT count(*) INTO members FROM teams WHERE record_id = NEW.record_id;
    IF members > size THEN
        RAISE EXCEPTION 'this boss takes a team of %', size
            USING ERRCODE = 'check_violation', CONSTRAINT = 'team_size';
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER teams_team_size AFTER INSERT ON "teams"
    FOR EACH ROW EXECUTE FUNCTION teams_team_size();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER teams_team_size ON "teams";
DROP FUNCTION teams_team_size();
DROP FUNCTION boss_team_size(text, boolean);
-- +goose StatementEnd

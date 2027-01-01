-- The channel the website posts to when a moderator gives points from it
-- and asks for the members to be told.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE "guilds"
ADD "points_channel_id" character varying(32);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "guilds"
DROP COLUMN "points_channel_id";
-- +goose StatementEnd

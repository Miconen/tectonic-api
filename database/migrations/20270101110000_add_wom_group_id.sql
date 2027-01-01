-- The guild's Wise Old Man group, for listing its competitions. Before this
-- only tectonic-sync knew it (from its environment).

-- +goose Up
-- +goose StatementBegin
ALTER TABLE "guilds"
ADD "wom_group_id" integer CHECK ("wom_group_id" > 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "guilds"
DROP COLUMN "wom_group_id";
-- +goose StatementEnd

-- The guild point multiplier was stored but never read by any points query,
-- and has never been above 1. Removed instead of fixed (#118).

-- +goose Up
ALTER TABLE "guilds" DROP COLUMN "multiplier";

-- +goose Down
ALTER TABLE "guilds" ADD COLUMN "multiplier" integer DEFAULT '1' NOT NULL;

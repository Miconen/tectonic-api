-- +goose Up
-- +goose StatementBegin
INSERT INTO "categories" ("thumbnail", "order", "name")
VALUES ('https://oldschool.runescape.wiki/images/The_Fractured_Archive_logo.png', 14, 'The Fractured Archive');

INSERT INTO "bosses" ("name", "display_name", "category", "solo")
VALUES
    ('tfa_1', 'Solo', 'The Fractured Archive', true),
    ('tfa_2', 'Duo', 'The Fractured Archive', false),
    ('tfa_3', 'Trio', 'The Fractured Archive', false),
    ('tfa_4', '4-man', 'The Fractured Archive', false),
    ('tfa_5', '5-man', 'The Fractured Archive', false);

INSERT INTO "guild_categories" ("guild_id", "category", "message_id")
SELECT g.guild_id, 'The Fractured Archive', NULL
FROM "guilds" g;

INSERT INTO "guild_bosses" ("boss", "guild_id", "category")
SELECT boss_list.boss, g.guild_id, 'The Fractured Archive'
FROM "guilds" g
CROSS JOIN (VALUES ('tfa_1'), ('tfa_2'), ('tfa_3'), ('tfa_4'), ('tfa_5')) AS boss_list(boss);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM "bosses" WHERE "name" IN ('tfa_1', 'tfa_2', 'tfa_3', 'tfa_4', 'tfa_5');

DELETE FROM "categories" WHERE "name" = 'The Fractured Archive';
-- +goose StatementEnd

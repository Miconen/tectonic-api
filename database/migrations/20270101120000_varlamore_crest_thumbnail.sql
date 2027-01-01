-- Varlamore's category picture: the Varlamore crest instead of Dizana's quiver.

-- +goose Up
-- +goose StatementBegin
UPDATE "categories"
SET "thumbnail" = 'https://oldschool.runescape.wiki/images/Varlamore_crest_detail.png'
WHERE "name" = 'Varlamore';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE "categories"
SET "thumbnail" = 'https://oldschool.runescape.wiki/images/Blessed_dizana''s_quiver_detail.png'
WHERE "name" = 'Varlamore';
-- +goose StatementEnd

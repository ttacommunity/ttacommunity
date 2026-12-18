-- Store 44x44 PNG thumbnails alongside learned card sprite signatures for visual admin management.
-- +goose Up
ALTER TABLE public.card_sprites
    ADD COLUMN thumbnail text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE public.card_sprites
    DROP COLUMN thumbnail;

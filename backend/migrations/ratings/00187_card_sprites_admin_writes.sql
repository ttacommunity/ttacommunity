-- 44x44 PNG thumbnails beside learned card sprites, and add_card_sprite, through which only an admin adds one from the site.
-- +goose Up
ALTER TABLE public.card_sprites
    ADD COLUMN thumbnail text NOT NULL DEFAULT '';

-- +goose StatementBegin
CREATE FUNCTION add_card_sprite(session bytea, at timestamptz, card text, card_kind text, sig real[], thumb text, keep int)
    RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    actor bigint := card_admin(session, at);
BEGIN
    IF actor IS NULL THEN
        RAISE EXCEPTION 'only an admin adds card sprites' USING ERRCODE = 'insufficient_privilege';
    END IF;
    INSERT INTO card_sprites (card_id, kind, signature, thumbnail, created_by, created_at)
    VALUES (card, card_kind, sig, thumb, actor, at);
    DELETE FROM card_sprites c
    WHERE c.card_id = card AND c.kind = card_kind
      AND c.sprite_id NOT IN (SELECT k.sprite_id FROM card_sprites k WHERE k.card_id = card AND k.kind = card_kind
                              ORDER BY k.sprite_id DESC LIMIT keep);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION add_card_sprite(bytea, timestamptz, text, text, real[], text, int) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION add_card_sprite(bytea, timestamptz, text, text, real[], text, int) TO ratings_player;

-- +goose Down
DROP FUNCTION add_card_sprite(bytea, timestamptz, text, text, real[], text, int);
ALTER TABLE public.card_sprites
    DROP COLUMN thumbnail;

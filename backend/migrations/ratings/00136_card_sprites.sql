-- Learned leader portrait and wonder miniature signatures for screenshot parsing.
-- +goose Up
CREATE TABLE public.card_sprites (
    sprite_id  bigserial PRIMARY KEY,
    card_id    text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('leader', 'wonder')),
    signature  real[] NOT NULL CHECK (cardinality(signature) BETWEEN 16 AND 2048),
    created_by bigint REFERENCES public.accounts(account_id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX card_sprites_kind_card_idx ON public.card_sprites (kind, card_id);

GRANT SELECT ON TABLE public.card_sprites TO ratings_read, ratings_backup, ratings_player;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.card_sprites TO ratings_admin, ratings_player;
GRANT USAGE, SELECT ON SEQUENCE public.card_sprites_sprite_id_seq TO ratings_admin, ratings_player;

-- +goose Down
DROP TABLE public.card_sprites;

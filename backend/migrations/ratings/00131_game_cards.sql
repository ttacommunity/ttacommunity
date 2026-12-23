-- Shared per-seat leader and wonder logs for played games.
-- +goose Up
CREATE TABLE public.game_seat_cards (
    game_id    bigint NOT NULL REFERENCES public.games(game_id) ON DELETE CASCADE,
    seat       smallint NOT NULL CHECK (seat >= 1 AND seat <= 4),
    leaders    text[] NOT NULL DEFAULT '{}',
    wonders    text[] NOT NULL DEFAULT '{}',
    updated_by bigint REFERENCES public.accounts(account_id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (game_id, seat)
);

CREATE INDEX game_seat_cards_leaders_gin ON public.game_seat_cards USING gin (leaders);
CREATE INDEX game_seat_cards_wonders_gin ON public.game_seat_cards USING gin (wonders);

GRANT SELECT ON TABLE public.game_seat_cards TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.game_seat_cards TO ratings_admin;

-- +goose Down
DROP TABLE public.game_seat_cards;

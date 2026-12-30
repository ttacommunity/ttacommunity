-- Shared per-seat leader and wonder logs for finished TTA Pulse matches.
-- +goose Up
CREATE TABLE public.pulse_match_seat_cards (
    match_id   bigint NOT NULL REFERENCES public.pulse_matches(match_id) ON DELETE CASCADE,
    seat       smallint NOT NULL CHECK (seat >= 1 AND seat <= 4),
    leaders    text[] NOT NULL DEFAULT '{}',
    wonders    text[] NOT NULL DEFAULT '{}',
    updated_by bigint REFERENCES public.accounts(account_id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (match_id, seat)
);

CREATE INDEX pulse_match_seat_cards_leaders_gin ON public.pulse_match_seat_cards USING gin (leaders);
CREATE INDEX pulse_match_seat_cards_wonders_gin ON public.pulse_match_seat_cards USING gin (wonders);

GRANT SELECT ON TABLE public.pulse_match_seat_cards TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.pulse_match_seat_cards TO ratings_admin, ratings_player;

-- +goose Down
DROP TABLE public.pulse_match_seat_cards;

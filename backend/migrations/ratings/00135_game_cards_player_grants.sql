-- Allow ratings_player to check game participation and save per-seat leader and wonder logs.
-- +goose Up
GRANT SELECT (game_id, state) ON TABLE public.games TO ratings_player;
GRANT SELECT (game_id, seat, player_id) ON TABLE public.seats TO ratings_player;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.game_seat_cards TO ratings_player;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLE public.game_seat_cards FROM ratings_player;
REVOKE SELECT (game_id, seat, player_id) ON TABLE public.seats FROM ratings_player;
REVOKE SELECT (game_id, state) ON TABLE public.games FROM ratings_player;

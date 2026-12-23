-- +goose Up
-- Track ready members left unmatched when a Pulse slot launches games, so they get
-- priority the next time an odd-numbered queue strands someone.
CREATE TABLE public.pulse_sitout_priority (
    member_id bigint PRIMARY KEY REFERENCES public.members(member_id) ON DELETE CASCADE,
    missed_count smallint NOT NULL DEFAULT 0 CHECK (missed_count >= 0),
    last_missed_at timestamp with time zone NOT NULL
);

REVOKE ALL ON public.pulse_sitout_priority FROM ratings_read, ratings_admin, ratings_player, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.pulse_sitout_priority TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_sitout_priority TO ratings_backup;

-- +goose Down
DROP TABLE IF EXISTS public.pulse_sitout_priority;

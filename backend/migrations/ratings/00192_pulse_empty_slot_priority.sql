-- +goose Up
-- Track consecutive ready slots where no games launched so players waiting through quiet
-- hours build gradual priority across consecutive slots without banking full 48h sit-out priority.
ALTER TABLE public.pulse_sitout_priority
    ALTER COLUMN last_missed_at DROP NOT NULL,
    ADD COLUMN empty_count smallint NOT NULL DEFAULT 0 CHECK (empty_count >= 0),
    ADD COLUMN last_empty_at timestamp with time zone;

-- +goose Down
DELETE FROM public.pulse_sitout_priority WHERE last_missed_at IS NULL;
ALTER TABLE public.pulse_sitout_priority
    DROP COLUMN IF EXISTS last_empty_at,
    DROP COLUMN IF EXISTS empty_count,
    ALTER COLUMN last_missed_at SET NOT NULL;

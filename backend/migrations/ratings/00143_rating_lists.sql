-- +goose Up
-- When each month's rating list was first published and last corrected. A list is a run's board at the close of
-- the month before it started; a later run of the same month whose list differs corrects it.
CREATE TABLE rating_lists (
    ranking_id bigint NOT NULL REFERENCES rankings ON DELETE CASCADE,
    month date NOT NULL CHECK (month = date_trunc('month', month)),
    published_at timestamptz NOT NULL,
    corrected_at timestamptz,
    checksum text NOT NULL,
    PRIMARY KEY (ranking_id, month)
);
GRANT SELECT ON rating_lists TO ratings_read, ratings_admin, ratings_backup;

-- +goose StatementBegin
-- note_rating_list records a run's list as published at a time: the month's first, or a correction when its
-- figures differ from the one recorded. It returns whether it is the month's first; a run with no list is not.
CREATE FUNCTION note_rating_list(run bigint, at timestamptz) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    of_ranking bigint;
    of_month date;
    figures text;
    first boolean;
BEGIN
    SELECT ranking_id, date_trunc('month', started_at AT TIME ZONE 'UTC')::date INTO of_ranking, of_month
    FROM rating_runs WHERE run_id = run;
    SELECT md5(string_agg(concat_ws(':', model_type, player_count, player_id, rating, rd), ','
               ORDER BY model_type, player_count, player_id)) INTO figures
    FROM rating_windows WHERE run_id = run AND delta_window = 'list';
    IF figures IS NULL THEN
        RETURN false;
    END IF;
    INSERT INTO rating_lists (ranking_id, month, published_at, checksum) VALUES (of_ranking, of_month, at, figures)
    ON CONFLICT (ranking_id, month) DO UPDATE SET corrected_at = excluded.published_at, checksum = excluded.checksum
        WHERE rating_lists.checksum <> excluded.checksum
    RETURNING (xmax = 0) INTO first;
    RETURN coalesce(first, false);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION note_rating_list(bigint, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION note_rating_list(bigint, timestamptz) TO ratings_admin;

-- +goose Down
DROP FUNCTION note_rating_list(bigint, timestamptz);
DROP TABLE rating_lists;

-- +goose Up
-- A run also keeps its list: the whole board at the close of the last whole month before the run started.
ALTER TABLE rating_windows DROP CONSTRAINT rating_windows_delta_window_check;
ALTER TABLE rating_windows ADD CONSTRAINT rating_windows_delta_window_check
    CHECK (delta_window IN ('list', 'month', 'quarter', 'year'));

-- +goose Down
DELETE FROM rating_windows WHERE delta_window = 'list';
ALTER TABLE rating_windows DROP CONSTRAINT rating_windows_delta_window_check;
ALTER TABLE rating_windows ADD CONSTRAINT rating_windows_delta_window_check
    CHECK (delta_window IN ('month', 'quarter', 'year'));

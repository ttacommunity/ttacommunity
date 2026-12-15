-- +goose Up
-- A run also keeps its list, the whole board at the close of the last whole month before the run started, and the
-- boards 2 and 11 months before it, which Live figures' changes compare with.
ALTER TABLE rating_windows DROP CONSTRAINT rating_windows_delta_window_check;
ALTER TABLE rating_windows ADD CONSTRAINT rating_windows_delta_window_check
    CHECK (delta_window IN ('list', 'month', 'back2', 'quarter', 'back11', 'year'));

-- +goose Down
DELETE FROM rating_windows WHERE delta_window IN ('list', 'back2', 'back11');
ALTER TABLE rating_windows DROP CONSTRAINT rating_windows_delta_window_check;
ALTER TABLE rating_windows ADD CONSTRAINT rating_windows_delta_window_check
    CHECK (delta_window IN ('month', 'quarter', 'year'));

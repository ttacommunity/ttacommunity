-- How many players of a pool's first part skip the second short of its points line (stage_pools.skip_points), the next
-- in the first part's order: the World Championship sends one more through when an odd number is left for the second.
-- +goose Up
ALTER TABLE stage_pools ADD COLUMN skip_more integer NOT NULL DEFAULT 0 CHECK (skip_more >= 0);

-- +goose Down
ALTER TABLE stage_pools DROP COLUMN skip_more;

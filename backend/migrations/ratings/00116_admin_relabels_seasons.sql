-- Admin renames and moves seasons, so it relabels the rows kept by a season's label: its cup podium and the
-- community leaderboard's quarter for it.
-- +goose Up
GRANT UPDATE (cup, season) ON tournament_cup_podiums TO ratings_admin;
GRANT UPDATE (tournament, season) ON community_quarters TO ratings_admin;

-- +goose Down
REVOKE UPDATE (cup, season) ON tournament_cup_podiums FROM ratings_admin;
REVOKE UPDATE (tournament, season) ON community_quarters FROM ratings_admin;

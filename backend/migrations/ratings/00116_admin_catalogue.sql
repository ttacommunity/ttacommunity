-- Admin organises the catalogue: it relabels the rows kept by a season's label when it renames or moves one (its cup
-- podium and the community leaderboard's quarter for it), and removes a tournament left empty.
-- +goose Up
GRANT UPDATE (cup, season) ON tournament_cup_podiums TO ratings_admin;
GRANT UPDATE (tournament, season) ON community_quarters TO ratings_admin;
GRANT DELETE ON series TO ratings_admin;

-- +goose Down
REVOKE DELETE ON series FROM ratings_admin;
REVOKE UPDATE (cup, season) ON tournament_cup_podiums FROM ratings_admin;
REVOKE UPDATE (tournament, season) ON community_quarters FROM ratings_admin;

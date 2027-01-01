//go:build integration

package store

// Test data builders: each sets up one fact, so a schema change is fixed here and not in every test.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ensurePlayers adds each named player that is not one yet.
func ensurePlayers(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	exec(t, pool, "adding players", "INSERT INTO players (name) SELECT unnest($1::text[]) ON CONFLICT (name) DO NOTHING", names)
}

// cgeTournament is one tournament in CGE's catalogue, with the series and season it is ours as, if any.
type cgeTournament struct {
	ID                                 int
	Name, Status, Organiser            string
	Created, Started, Finished         *time.Time
	Description, MentionsGlicko, Links string
	Tournament, Season                 string
}

// addCGETournaments adds CGE tournaments, and the sample series and seasons they name.
func addCGETournaments(t *testing.T, pool *pgxpool.Pool, rows ...cgeTournament) {
	t.Helper()
	var ids []int
	var names, statuses, organisers, descriptions, glicko, links, slugs, seasons, series, others, otherNames []string
	var created, started, finished []*time.Time
	for _, c := range rows {
		ids, names, statuses, organisers = append(ids, c.ID), append(names, c.Name), append(statuses, c.Status), append(organisers, c.Organiser)
		created, started, finished = append(created, c.Created), append(started, c.Started), append(finished, c.Finished)
		descriptions, glicko, links = append(descriptions, c.Description), append(glicko, c.MentionsGlicko), append(links, c.Links)
		slugs, seasons = append(slugs, c.Tournament), append(seasons, c.Season)
		if _, ok := samples[c.Tournament]; ok {
			series = append(series, c.Tournament)
		} else if c.Tournament != "" {
			others, otherNames = append(others, c.Tournament), append(otherNames, c.Name)
		}
	}
	addSeries(t, pool, series...)
	exec(t, pool, "adding series in no ranking", `
		INSERT INTO series (slug, name, original_name) SELECT slug, name, name FROM unnest($1::text[], $2::text[]) AS x(slug, name)
		ON CONFLICT (slug) DO NOTHING`, others, otherNames)
	exec(t, pool, "adding seasons", `
		INSERT INTO tournaments (series_id, label)
		SELECT DISTINCT se.series_id, x.season FROM unnest($1::text[], $2::text[]) AS x(slug, season)
		JOIN series se USING (slug) WHERE x.season <> ''
		ON CONFLICT (series_id, label) DO NOTHING`, slugs, seasons)
	exec(t, pool, "adding CGE tournaments", `
		INSERT INTO cge_tournaments (cge_tournament, name, status, organiser, created, started, finished,
		                             description, mentions_glicko, links, series_id, tournament_id)
		SELECT x.id, x.name, x.status, x.organiser, x.created::timestamp AT TIME ZONE 'UTC',
		       x.started::timestamp AT TIME ZONE 'UTC', x.finished::timestamp AT TIME ZONE 'UTC',
		       x.description, x.glicko, x.links, se.series_id, t.tournament_id
		FROM unnest($1::int[], $2::text[], $3::text[], $4::text[], $5::date[], $6::date[], $7::date[],
		            $8::text[], $9::text[], $10::text[], $11::text[], $12::text[])
		     AS x(id, name, status, organiser, created, started, finished, description, glicko, links, slug, season)
		LEFT JOIN series se ON se.slug = x.slug
		LEFT JOIN tournaments t ON t.series_id = se.series_id AND t.label = x.season AND x.season <> ''`,
		ids, names, statuses, organisers, created, started, finished, descriptions, glicko, links, slugs, seasons)
}

// podium is one place on a cup year's recorded podium.
type podium struct {
	Cup, Season, Final string
	Place              int
	Player, Source     string
	Finished           time.Time
}

// addPodiums records cup podiums.
func addPodiums(t *testing.T, pool *pgxpool.Pool, podiums ...podium) {
	t.Helper()
	var cups, seasons, finals, players, sources []string
	var places []int
	var finished []time.Time
	for _, p := range podiums {
		cups, seasons, finals, places = append(cups, p.Cup), append(seasons, p.Season), append(finals, p.Final), append(places, p.Place)
		players, sources, finished = append(players, p.Player), append(sources, p.Source), append(finished, p.Finished)
	}
	exec(t, pool, "adding podiums", `
		INSERT INTO tournament_cup_podiums (cup, season, final, place, player_id, source, finished)
		SELECT x.cup, x.season, x.final, x.place, p.player_id, x.source, x.finished
		FROM unnest($1::text[], $2::text[], $3::text[], $4::int[], $5::text[], $6::text[], $7::date[])
		     AS x(cup, season, final, place, player, source, finished)
		JOIN players p ON p.name = x.player`,
		cups, seasons, finals, places, players, sources, finished)
}

// ladderWin is a player's count of top-tier wins in a ladder.
type ladderWin struct {
	Ladder, Player string
	Wins           float64
	Source         string
}

// addLadderWins records ladders' top-tier wins.
func addLadderWins(t *testing.T, pool *pgxpool.Pool, wins ...ladderWin) {
	t.Helper()
	var ladders, players, sources []string
	var counts []float64
	for _, w := range wins {
		ladders, players, counts, sources = append(ladders, w.Ladder), append(players, w.Player), append(counts, w.Wins), append(sources, w.Source)
	}
	exec(t, pool, "adding ladder wins", `
		INSERT INTO tournament_ladder_wins (ladder, player_id, wins, source)
		SELECT x.ladder, p.player_id, x.wins, x.source
		FROM unnest($1::text[], $2::text[], $3::numeric[], $4::text[]) AS x(ladder, player, wins, source)
		JOIN players p ON p.name = x.player`,
		ladders, players, counts, sources)
}

// communityStanding is a player's row in a community leaderboard edition.
type communityStanding struct {
	Edition  string
	SheetRow int
	Rank     int
	Player   string
	Points   float64
	Events   int
	Source   string
}

// addCommunityStandings records community leaderboard standings; each player is the one whose name it is, in any case.
func addCommunityStandings(t *testing.T, pool *pgxpool.Pool, rows ...communityStanding) {
	t.Helper()
	var editions, players, sources []string
	var sheetRows, ranks, events []int
	var points []float64
	for _, r := range rows {
		editions, sheetRows, ranks = append(editions, r.Edition), append(sheetRows, r.SheetRow), append(ranks, r.Rank)
		players, points, events, sources = append(players, r.Player), append(points, r.Points), append(events, r.Events), append(sources, r.Source)
	}
	exec(t, pool, "adding community standings", `
		INSERT INTO community_standings (edition, sheet_row, rank, player_id, points, events, source)
		SELECT x.edition, x.sheet_row, x.rank, p.player_id, x.points, x.events, x.source
		FROM unnest($1::text[], $2::int[], $3::int[], $4::text[], $5::float8[], $6::int[], $7::text[])
		     AS x(edition, sheet_row, rank, player, points, events, source)
		JOIN players p ON lower(p.name) = lower(x.player)`,
		editions, sheetRows, ranks, players, points, events, sources)
}

// member is a member to add. Only Name is needed: the rest is empty, and the zone Unknown, when left out.
type member struct {
	Name, DiscordName, Email, Country, Zone string
	// CGEUser links the member to that CGE account and its player; 0 for none.
	CGEUser int64
}

// insertMember adds a member, as addMembers does, for a test that checks the insert itself.
func insertMember(ctx context.Context, pool *pgxpool.Pool, m member) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO members (tta_name, discord_name, email, country_code, zone, cge_user, player_id)
		SELECT $1::text, $2::text, $3::text, nullif($4::text, ''), coalesce(nullif($5::text, ''), 'Unknown'), a.cge_user, a.player_id
		FROM (SELECT 1) one LEFT JOIN player_accounts a ON a.cge_user = nullif($6::int, 0)`,
		m.Name, m.DiscordName, m.Email, m.Country, m.Zone, m.CGEUser)
	return err
}

// approved links l's account to the member name names, as an admin linked accounts, adding the member in the
// ratings' spelling (with its player and CGE account) when there is none, and filling its Discord name and email from
// the account's logins.
func approved(t *testing.T, a *AdminStore, _ *PlayerStore, l Account, name string) {
	t.Helper()
	_, err := a.pool.Exec(context.Background(), `
		WITH found AS (SELECT named_member($2) AS id),
		ways AS (
			SELECT coalesce((SELECT username FROM logins WHERE account_id = $1 AND provider = 'discord'), '') AS discord,
			       coalesce((SELECT subject FROM logins WHERE account_id = $1 AND provider = 'email'), '') AS email),
		added AS (
			INSERT INTO members (tta_name, zone, player_id, cge_user, discord_name, email)
			SELECT coalesce(p.name, $2), 'Unknown', p.player_id,
			       (SELECT cge_user FROM player_accounts WHERE lower(name) = lower($2) AND NOT deleted ORDER BY cge_user LIMIT 1),
			       w.discord, w.email
			FROM ways w LEFT JOIN LATERAL (SELECT player_id, name FROM players WHERE lower(name) = lower($2) ORDER BY player_id LIMIT 1) p ON true
			WHERE (SELECT id FROM found) IS NULL
			RETURNING member_id),
		filled AS (
			UPDATE members m SET discord_name = coalesce(nullif(m.discord_name, ''), w.discord), email = coalesce(nullif(m.email, ''), w.email)
			FROM ways w WHERE m.member_id = (SELECT id FROM found))
		UPDATE accounts SET member_id = coalesce((SELECT id FROM found), (SELECT member_id FROM added)), linked_how = 'approved', linked_at = $3
		WHERE account_id = $1`, l.ID, name, signInAt)
	if err != nil {
		t.Fatalf("linking account %d to %s: %v", l.ID, name, err)
	}
}

// addMembers adds members.
func addMembers(t *testing.T, pool *pgxpool.Pool, members ...member) {
	t.Helper()
	for _, m := range members {
		if err := insertMember(context.Background(), pool, m); err != nil {
			t.Fatalf("adding member %s: %v", m.Name, err)
		}
	}
}

// cgeAccount is a CGE account to add for the player named Player. Name is CGE's spelling of them, the player's
// own name when left out.
type cgeAccount struct {
	CGEUser         int64
	Player, Name    string
	Deleted, Banned bool
}

// addAccounts adds CGE accounts, each for a player already added.
func addAccounts(t *testing.T, pool *pgxpool.Pool, accounts ...cgeAccount) {
	t.Helper()
	for _, a := range accounts {
		tag, err := pool.Exec(context.Background(), `
			INSERT INTO player_accounts (cge_user, player_id, name, deleted, banned)
			SELECT $1::int, player_id, coalesce(nullif($3::text, ''), name), $4::bool, $5::bool FROM players WHERE name = $2`,
			a.CGEUser, a.Player, a.Name, a.Deleted, a.Banned)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("adding CGE account %d for %s: %v (%d rows)", a.CGEUser, a.Player, err, tag.RowsAffected())
		}
	}
}

// challengeRow is a challenge to add: a two-player one of the original set's classic group, first in its list.
type challengeRow struct {
	ID, Name           string
	Description, Rules []string
	// Opponents is JSON; none when left out.
	Opponents string
}

// addChallenges adds challenges.
func addChallenges(t *testing.T, pool *pgxpool.Pool, challenges ...challengeRow) {
	t.Helper()
	for _, c := range challenges {
		exec(t, pool, "adding challenge "+c.ID, `
			INSERT INTO challenges (challenge_id, position, challenge_set, challenge_group, slot, difficulty, players, name,
			                        description, rules, opponents)
			VALUES ($1, 0, 'original', 'classic', 0, 1, 2, $2, coalesce($3::text[], '{}'), coalesce($4::text[], '{}'), coalesce(nullif($5, ''), '[]')::jsonb)`,
			c.ID, c.Name, c.Description, c.Rules, c.Opponents)
	}
}

// challengeEntryRow is an entry to add to a challenge. Member is the TTA name of the member it is linked to, and
// ProofURL its proof: neither when left out.
type challengeEntryRow struct {
	Challenge, Member, Name string
	Domination              int
	ProofURL                string
	At                      time.Time
	Source                  string
	Hidden                  bool
	HiddenReason            string
	Checked                 bool
}

// addChallengeEntries adds entries to challenges already added.
func addChallengeEntries(t *testing.T, pool *pgxpool.Pool, entries ...challengeEntryRow) {
	t.Helper()
	for _, e := range entries {
		exec(t, pool, "adding "+e.Name+"'s entry to challenge "+e.Challenge, `
			INSERT INTO challenge_entries (challenge_id, member_id, name, domination, proof_url, created_at, source, hidden,
			                               hidden_reason, checked)
			VALUES ($1, (SELECT member_id FROM members WHERE tta_name = nullif($2, '')), $3, $4, nullif($5, ''), $6, $7, $8, $9, $10)`,
			e.Challenge, e.Member, e.Name, e.Domination, e.ProofURL, e.At, e.Source, e.Hidden, e.HiddenReason, e.Checked)
	}
}

// exec runs one statement of a builder, failing the test with what it was doing.
func exec(t *testing.T, pool *pgxpool.Pool, doing, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("%s: %v\n%s", doing, err, strings.TrimSpace(q))
	}
}

// showCGETournament lists a CGE tournament that is in no series.
func showCGETournament(t *testing.T, pool *pgxpool.Pool, id int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE cge_tournaments SET visible = true WHERE cge_tournament = $1", id); err != nil {
		t.Fatalf("showing CGE tournament %d: %v", id, err)
	}
}

// setGameState sets the state of every game named like pattern (SQL LIKE).
func setGameState(t *testing.T, pool *pgxpool.Pool, pattern, state string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE games SET state = $2 WHERE name LIKE $1", pattern, state); err != nil {
		t.Fatalf("setting %s %s: %v", pattern, state, err)
	}
}

// setOutcome records how a player's game ended (finished, resigned or timed_out) in every game named like pattern;
// a timed-out player has no culture.
func setOutcome(t *testing.T, pool *pgxpool.Pool, pattern, player, outcome string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		UPDATE seats s SET outcome = $3, culture = CASE WHEN $3 = 'timed_out' THEN 0 ELSE s.culture END
		FROM games g, players p WHERE g.game_id = s.game_id AND g.name LIKE $1 AND p.player_id = s.player_id AND p.name = $2`, pattern, player, outcome); err != nil {
		t.Fatalf("setting %s's outcome in %s: %v", player, pattern, err)
	}
}

// setShareCode gives the game named name CGE's share code.
func setShareCode(t *testing.T, pool *pgxpool.Pool, name, code string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE games SET share_code = $2 WHERE name = $1", name, code); err != nil {
		t.Fatalf("coding %s: %v", name, err)
	}
}

// addPeakTitle records the engine's peak title for a player in a run.
func addPeakTitle(t *testing.T, pool *pgxpool.Pool, run int64, name, title string, year int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		"INSERT INTO player_peak_titles (run_id, player_id, peak_title, peak_year) VALUES ($1, $2, $3, $4)",
		run, playerID(t, pool, name), title, year); err != nil {
		t.Fatalf("adding %s's peak title: %v", name, err)
	}
}

// date returns a pointer to the day s, for optional dates in test data.
func date(s string) *time.Time { return ptr(day(s)) }

// setShown shows or hides a tournament on the site: visible and in the community ranking, or neither.
func setShown(t *testing.T, pool *pgxpool.Pool, slug string, shown bool) {
	t.Helper()
	exec(t, pool, "setting visible", "UPDATE series SET visible = $2 WHERE slug = $1", slug, shown)
	if !shown {
		exec(t, pool, "taking it out of its rankings", `DELETE FROM ranking_series WHERE series_id = (SELECT series_id FROM series WHERE slug = $1)`, slug)
	}
}

// enterBlitz enters each named member in slug's edition, making the member when there is none (in the ratings'
// spelling, with its player, in zone UTC) and the edition's row when it has none, and returns the entries' ids in
// order.
func enterBlitz(t *testing.T, db conn, slug, edition string, names ...string) []int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := db.Exec(ctx, `
		INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size)
		SELECT t.tournament_id, $3, $4 FROM tournaments t JOIN series s USING (series_id) WHERE s.slug = $1 AND t.label = $2
		ON CONFLICT DO NOTHING`, slug, edition, DefaultBlitzFormat.SwissRounds, DefaultBlitzFormat.KnockoutSize); err != nil {
		t.Fatalf("setting up %s %s: %v", slug, edition, err)
	}
	ids := make([]int64, len(names))
	for i, name := range names {
		if err := db.QueryRow(ctx, `
			WITH found AS (SELECT member_id FROM members WHERE lower(tta_name) = lower($3)),
			added AS (
				INSERT INTO members (tta_name, player_id, zone)
				SELECT coalesce(p.name, $3), p.player_id, 'UTC'
				FROM (SELECT 1) one LEFT JOIN players p ON lower(p.name) = lower($3)
				WHERE NOT EXISTS (SELECT 1 FROM found)
				RETURNING member_id)
			INSERT INTO blitz_entries (tournament_id, member_id)
			SELECT t.tournament_id, coalesce((SELECT member_id FROM found), (SELECT member_id FROM added))
			FROM tournaments t JOIN series s USING (series_id) WHERE s.slug = $1 AND t.label = $2
			RETURNING entry_id`, slug, edition, name).Scan(&ids[i]); err != nil {
			t.Fatalf("entering %s in %s %s: %v", name, slug, edition, err)
		}
	}
	return ids
}

// addSignedIn adds id's account, its login and a session whose token is token, as a first sign-in at signInAt leaves
// them, and returns the account with its ids only. The account is linked to no member, and id gets an invented
// id when it has no subject. The player login's pool can.
func addSignedIn(t *testing.T, pool *pgxpool.Pool, id Identity, token string) Account {
	t.Helper()
	if id.Subject == "" {
		id.Subject = snowflake()
	}
	var l Account
	if err := pool.QueryRow(context.Background(), `
		WITH account AS (INSERT INTO accounts (created_at) VALUES ($6) RETURNING account_id),
		login AS (
			INSERT INTO logins (account_id, provider, subject, username, display_name, created_at, signed_in_at)
			SELECT account_id, $1, $2, $3, $4, $6, $6 FROM account RETURNING account_id, login_id)
		INSERT INTO player_sessions (token_hash, login_id, created_at, expires_at)
		SELECT $5, login_id, $6::timestamptz, $6::timestamptz + $7::interval FROM login
		RETURNING (SELECT account_id FROM login), login_id`,
		id.Provider, id.Subject, id.Username, id.DisplayName, tokenHash(token), signInAt, SessionLife).Scan(&l.ID, &l.LoginID); err != nil {
		t.Fatalf("adding %s signed in: %v", id.Username, err)
	}
	return l
}

// signsInWithCGE gives each named member a CGE sign-in, on their account, or on a new one linked to them when they
// have none. Only pool's owner can.
func signsInWithCGE(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	for _, name := range names {
		exec(t, pool, "giving "+name+" a CGE sign-in", `
			WITH m AS (SELECT member_id FROM members WHERE lower(tta_name) = lower($1)),
			made AS (
				INSERT INTO accounts (created_at, member_id, linked_how, linked_at)
				SELECT now(), member_id, 'cge', now() FROM m WHERE NOT EXISTS (SELECT 1 FROM accounts x WHERE x.member_id = m.member_id)
				RETURNING account_id),
			account AS (SELECT account_id FROM made UNION ALL SELECT x.account_id FROM accounts x JOIN m USING (member_id))
			INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
			SELECT 'cge', md5($1), $1, now(), now(), account_id FROM account`, name)
	}
}

// accountSignsInWithCGE gives the account a CGE sign-in as login, linked to a member or not. Only pool's owner can.
func accountSignsInWithCGE(t *testing.T, pool *pgxpool.Pool, account int64, login string) {
	t.Helper()
	exec(t, pool, "giving account a CGE sign-in", `
		INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id) VALUES ('cge', md5($2), $2, now(), now(), $1)`,
		account, login)
}

// proposeTime writes a time proposed for blitz match match by entrant entry, waiting for the opponent.
func proposeTime(t *testing.T, match, entry int64) {
	t.Helper()
	if _, err := db(t).Exec(context.Background(), `
		INSERT INTO blitz_match_times (match_id, proposed_by, starts_at, message, proposed_at) VALUES ($1, $2, $3, 'evening?', $3)`,
		match, entry, signInAt); err != nil {
		t.Fatalf("proposing a time for match %d: %v", match, err)
	}
}

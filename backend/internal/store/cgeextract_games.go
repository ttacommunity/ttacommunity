// CGE's extract, its games only CGE has: each placed in our group, stage and tournament for it, made when needed,
// then named and written with its seats.
package store

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/cgeextract"
)

var trailingGame = regexp.MustCompile(`\s+game\s*\d+\s*$`)

// added is one game only CGE has, placed: its group, name and number.
type added struct {
	session, gameNumber int
	group               int64
	name, state         string
	date                time.Time
}

// addGames places each game only CGE has (not held back) in our group for its CGE group, making the group,
// stage, tournament or hidden series it needs, then writes the games and their seats.
func addGames(ctx context.Context, tx pgx.Tx, plan CGEPlan, in CGEInput, got *CGEApplied) error {
	bySession := map[int]cgeextract.Game{}
	for _, g := range plan.Games {
		bySession[g.SessionID] = g
	}
	latest := latestFinish(plan.Games)
	groups := map[int]int64{}
	numbers := map[int64]int{}
	prefixes := map[int64]string{}
	stageOf := map[[2]int]int64{}
	stages := map[int64]*string{}
	var rows []added
	for _, session := range plan.Matching.Added {
		g := bySession[session]
		group, ok := groups[g.GroupID]
		if !ok {
			var err error
			if group, err = placeGroup(ctx, tx, plan, in, g, got, stageOf); err != nil {
				return err
			}
			groups[g.GroupID] = group
		}
		if group == 0 {
			got.Unplaced++
			continue
		}
		if _, ok := numbers[group]; !ok {
			var highest int
			if err := tx.QueryRow(ctx, "SELECT coalesce(max(game_number), 0) FROM games WHERE group_id = $1", group).Scan(&highest); err != nil {
				return err
			}
			numbers[group] = highest
		}
		numbers[group]++
		prefix, ok := prefixes[group]
		if !ok {
			var err error
			if prefix, err = groupPrefix(ctx, tx, group, g, stages); err != nil {
				return err
			}
			prefixes[group] = prefix
		}
		name := fmt.Sprintf("%s game %d", prefix, numbers[group])
		rows = append(rows, added{session: session, gameNumber: numbers[group], group: group, name: name,
			state: gameState(g), date: gameDate(g, in.Extract, latest)})
	}
	got.Added = len(rows)
	if _, err := tx.Exec(ctx, `CREATE TEMPORARY TABLE x_added (session int PRIMARY KEY, group_id bigint, name text,
		game_number int, state text, date date) ON COMMIT DROP`); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"x_added"}, []string{"session", "group_id", "name", "game_number", "state", "date"},
		pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
			r := rows[i]
			return []any{r.session, r.group, r.name, r.gameNumber, r.state, r.date}, nil
		})); err != nil {
		return err
	}
	for _, q := range []string{
		`INSERT INTO games (batch_id, source_file, source_line, name, date, state, group_id, game_number, share_code,
		                    cge_session, started_at, finished_at, speed, timer, cge_players_in_game, cge_finished)
		 SELECT $1, '` + extractFile + `', a.session, a.name, a.date, a.state, a.group_id, a.game_number, x.share_code,
		        x.session, x.started_at, x.finished_at, x.speed, x.timer, x.players_in_game,
		        (x.finished_at AT TIME ZONE 'UTC')::date
		 FROM x_added a JOIN x_seats x ON x.session = a.session AND x.idx = 0`,
		`INSERT INTO seats (game_id, seat, player_id, cge_user, outcome, culture, place, starting_position,
		                    cge_score, cge_standing)
		 SELECT g.game_id, row_number() OVER (PARTITION BY g.game_id ORDER BY x.idx), a.player_id, x.player_id,
		        x.outcome, ` + cgeCulture + `, x.place, x.starting_position, x.score, x.standing
		 FROM x_added ad JOIN games g ON g.cge_session = ad.session JOIN x_seats x ON x.session = ad.session
		 JOIN player_accounts a ON a.cge_user = x.player_id`,
		`INSERT INTO group_members (group_id, player_id)
		 SELECT DISTINCT g.group_id, s.player_id FROM games g JOIN seats s USING (game_id)
		 WHERE g.cge_session IS NOT NULL AND g.group_id IS NOT NULL
		 ON CONFLICT DO NOTHING`,
	} {
		args := []any{}
		if strings.Contains(q, "$1") {
			args = append(args, got.BatchID)
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return err
		}
	}
	for session, s := range in.Special {
		if _, err := tx.Exec(ctx, "UPDATE games SET rules = $2, card_set = $3 WHERE cge_session = $1", session, s.Rules, s.CardSet); err != nil {
			return err
		}
	}
	// A game's special rules the file no longer lists are kept, and counted by CGE tournament; with no file, none.
	if in.Special == nil {
		return nil
	}
	unlisted, err := tx.Query(ctx, `
		SELECT x.tournament, count(*) FROM x_seats x JOIN games g ON g.cge_session = x.session
		WHERE x.idx = 0 AND (g.rules IS NOT NULL OR g.card_set IS NOT NULL) AND NOT x.session = ANY($1)
		GROUP BY x.tournament`, append([]int{}, slices.Collect(maps.Keys(in.Special))...))
	if err != nil {
		return err
	}
	var tournament, kept int
	_, err = pgx.ForEachRow(unlisted, []any{&tournament, &kept}, func() error {
		if got.RulesKept == nil {
			got.RulesKept = map[int]int{}
		}
		got.RulesKept[tournament] = kept
		return nil
	})
	return err
}

// mergeHiddenSeries moves the stages of each hidden series' other tournaments under its tournament "1", naming
// those left unnamed by their CGE stage, and deletes the tournaments it empties.
func mergeHiddenSeries(ctx context.Context, tx pgx.Tx, _ CGEPlan, _ CGEInput, got *CGEApplied) error {
	for _, q := range []string{
		`INSERT INTO tournaments (series_id, label, original_name)
		 SELECT DISTINCT se.series_id, '1', '1' FROM series se JOIN tournaments t USING (series_id)
		 WHERE se.slug ~ '^cge_[0-9]+$' AND NOT se.visible AND t.label <> '1'
		 ON CONFLICT (series_id, label) DO NOTHING`,
		`UPDATE stages st SET tournament_id = one.tournament_id,
		     label = CASE st.label WHEN '' THEN 'Stage ' || st.cge_stage_number ELSE st.label END,
		     original_name = CASE st.original_name WHEN '' THEN 'Stage ' || st.cge_stage_number ELSE st.original_name END
		 FROM tournaments t JOIN series se USING (series_id) JOIN tournaments one ON one.series_id = se.series_id AND one.label = '1'
		 WHERE st.tournament_id = t.tournament_id AND se.slug ~ '^cge_[0-9]+$' AND NOT se.visible AND t.label <> '1'`,
	} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM tournaments t USING series se
		WHERE se.series_id = t.series_id AND se.slug ~ '^cge_[0-9]+$' AND NOT se.visible AND t.label <> '1'
		  AND NOT EXISTS (SELECT FROM stages st WHERE st.tournament_id = t.tournament_id)`)
	got.TournamentsMerged = int(tag.RowsAffected())
	return err
}

// placeGroup returns our group for a CGE game's group (stageOf caches our stage per CGE stage): the one that took its id, else a new group in our stage
// for its CGE stage, making that stage (and a league's season, or an unlinked tournament's hidden series) when
// there is none. It returns 0 when a league's season cannot be told from its other stages.
func placeGroup(ctx context.Context, tx pgx.Tx, plan CGEPlan, in CGEInput, g cgeextract.Game, got *CGEApplied, stageOf map[[2]int]int64) (int64, error) {
	var group int64
	err := tx.QueryRow(ctx, "SELECT group_id FROM groups WHERE cge_group = $1", g.GroupID).Scan(&group)
	if err == nil {
		return group, nil
	}
	if err != pgx.ErrNoRows {
		return 0, err
	}
	key := [2]int{g.TournamentID, g.StageNumber}
	stage, ok := stageOf[key]
	if !ok {
		if stage, err = stageFor(ctx, tx, plan, in, g, got); err != nil {
			return 0, err
		}
		stageOf[key] = stage
	}
	if stage == 0 {
		return 0, nil
	}
	var unlinked int64
	err = tx.QueryRow(ctx, `SELECT group_id FROM groups WHERE stage_id = $1 AND name = $2 AND cge_tournament = $3
		AND cge_stage_number = $4 AND cge_group IS NULL LIMIT 1`, stage, g.GroupName, g.TournamentID, g.StageNumber).Scan(&unlinked)
	if err == nil {
		return 0, fmt.Errorf("group %d is CGE tournament %d stage %d's %q but has no CGE group: link it in the data first",
			unlinked, g.TournamentID, g.StageNumber, g.GroupName)
	}
	if err != pgx.ErrNoRows {
		return 0, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number, cge_group) VALUES ($1, $2, $2, $3, $4, $5)
		RETURNING group_id`, stage, g.GroupName, g.TournamentID, g.StageNumber, g.GroupID).Scan(&group)
	return group, err
}

// stageFor returns our stage for a CGE game's stage, making it when needed, or 0 when it cannot be placed.
func stageFor(ctx context.Context, tx pgx.Tx, plan CGEPlan, in CGEInput, g cgeextract.Game, got *CGEApplied) (int64, error) {
	var stage int64
	err := tx.QueryRow(ctx, `
		SELECT stage_id FROM (
			SELECT st.stage_id, count(*) AS n FROM x_match m JOIN games ga USING (game_id) JOIN groups gr USING (group_id)
			JOIN stages st USING (stage_id) JOIN x_seats x ON x.session = m.session AND x.idx = 0
			WHERE x.tournament = $1 AND x.stage_number = $2 GROUP BY st.stage_id
			UNION ALL SELECT stage_id, 0 FROM stages WHERE cge_tournament = $1 AND cge_stage_number = $2
			UNION ALL SELECT stage_id, 0 FROM groups WHERE cge_tournament = $1 AND cge_stage_number = $2) s
		ORDER BY n DESC LIMIT 1`, g.TournamentID, g.StageNumber).Scan(&stage)
	if err == nil {
		return stage, nil
	}
	if err != pgx.ErrNoRows {
		return 0, err
	}
	name := in.Extract.Tournaments[g.TournamentID].Name
	if name == "" {
		name = g.Seats[0].TournamentName
	}
	return makeStage(ctx, tx, plan.Series, g.TournamentID, g.StageNumber, name, &got.SeriesAdded)
}

// makeStage makes our stage for CGE tournament cge's stage number, which we hold none for, and returns it, or 0
// when a league's season cannot be told from its other stages: "Stage N" of the tournament the catalogue links,
// else a season of the linked series, its stage named as those of its other seasons, else of a hidden series of its own, made when needed (named name, added to
// series and counted in seriesAdded).
func makeStage(ctx context.Context, tx pgx.Tx, linked map[int]int64, cge, number int, name string, seriesAdded *int) (int64, error) {
	var stage int64
	var err error
	slug := fmt.Sprintf("cge_%d", cge)
	series := linked[cge]
	var own int64
	if err := tx.QueryRow(ctx, "SELECT series_id FROM series WHERE slug = $1", slug).Scan(&own); err != nil && err != pgx.ErrNoRows {
		return 0, err
	}
	hidden := series == 0 || series == own
	var tournament *int64
	if !hidden {
		if err := tx.QueryRow(ctx, "SELECT tournament_id FROM cge_tournaments WHERE cge_tournament = $1", cge).Scan(&tournament); err != nil && err != pgx.ErrNoRows {
			return 0, err
		}
	} else {
		tag, err := tx.Exec(ctx, `INSERT INTO series (slug, name, original_name, visible) VALUES ($1, $2, $2, false)
			ON CONFLICT (slug) DO NOTHING`, slug, name)
		if err != nil {
			return 0, err
		}
		*seriesAdded += int(tag.RowsAffected())
		if err := tx.QueryRow(ctx, "SELECT series_id FROM series WHERE slug = $1", slug).Scan(&series); err != nil {
			return 0, err
		}
		linked[cge] = series
	}
	var offsets []int
	if tournament == nil && !hidden {
		if offsets, err = seasonOffsets(ctx, tx, cge); err != nil {
			return 0, err
		}
	}
	label, stageLabel, ok := stageLabels(tournament != nil, hidden, offsets, number)
	if !ok {
		return 0, nil
	}
	if tournament != nil {
		if stageLabel, err = linkedStageLabel(ctx, tx, *tournament, cge, name, number); err != nil {
			return 0, err
		}
	}
	if tournament == nil && !hidden {
		if stageLabel, err = seasonStageLabel(ctx, tx, cge); err != nil {
			return 0, err
		}
	}
	if tournament == nil {
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO tournaments (series_id, label, original_name) VALUES ($1, $2, $2)
			ON CONFLICT (series_id, label) DO UPDATE SET label = excluded.label RETURNING tournament_id`, series, label).Scan(&id); err != nil {
			return 0, err
		}
		tournament = &id
	}
	err = tx.QueryRow(ctx, `INSERT INTO stages (tournament_id, label, original_name, cge_tournament, cge_stage_number)
		VALUES ($1, $2, $2, $3, $4)
		ON CONFLICT (tournament_id, label) DO UPDATE SET label = excluded.label RETURNING stage_id`,
		*tournament, stageLabel, cge, number).Scan(&stage)
	return stage, err
}

// groupPrefix returns how a group's games are named before " game N": as its games are ("Intermezzo S24 - Bronze 1"),
// else as its stage's games with its group's name, else its CGE tournament, stage and group. stages caches each
// stage's first game name (nil for none).
func groupPrefix(ctx context.Context, tx pgx.Tx, group int64, g cgeextract.Game, stages map[int64]*string) (string, error) {
	prefix, ok, err := heldPrefix(ctx, tx, group, g.GroupName, stages)
	if err != nil || ok {
		return prefix, err
	}
	return fallbackPrefix(g), nil
}

// heldPrefix returns how a group's games are named before " game N" from the games we hold: as its games are,
// else as its stage's games with the group's name (groupName). ok is false when its stage has no games.
func heldPrefix(ctx context.Context, tx pgx.Tx, group int64, groupName string, stages map[int64]*string) (string, bool, error) {
	var sibling string
	err := tx.QueryRow(ctx, `SELECT name FROM games WHERE group_id = $1 ORDER BY game_id LIMIT 1`, group).Scan(&sibling)
	if err == nil {
		return withoutGameNumber(sibling), true, nil
	}
	if err != pgx.ErrNoRows {
		return "", false, err
	}
	var stage int64
	if err := tx.QueryRow(ctx, "SELECT stage_id FROM groups WHERE group_id = $1", group).Scan(&stage); err != nil {
		return "", false, err
	}
	first, ok := stages[stage]
	if !ok {
		var name string
		err := tx.QueryRow(ctx, `SELECT g.name FROM games g JOIN groups gr USING (group_id)
			WHERE gr.stage_id = $1 ORDER BY g.game_id LIMIT 1`, stage).Scan(&name)
		if err != nil && err != pgx.ErrNoRows {
			return "", false, err
		}
		if err == nil {
			first = &name
		}
		stages[stage] = first
	}
	if first != nil {
		if prefix, ok := siblingPrefix(*first, groupName); ok {
			return prefix, true, nil
		}
	}
	return "", false, nil
}

// gameState is a CGE game's state as ours: never played when cancelled or no one finished or resigned.
func gameState(g cgeextract.Game) string {
	switch g.State {
	case "cancelled":
		return "never_played"
	case "running", "prepared":
		return g.State
	}
	if !slices.ContainsFunc(g.Seats, func(s cgeextract.Seat) bool {
		return s.FinishStatus == cgeextract.Finished || s.FinishStatus == cgeextract.Resigned
	}) {
		return "never_played"
	}
	return "played"
}

// gameDate is the UTC day a CGE game finished, else started, else its stage or tournament began, else latest.
func gameDate(g cgeextract.Game, x cgeextract.Extract, latest time.Time) time.Time {
	for _, at := range []*time.Time{g.FinishedAt, g.StartedAt, x.Stages[g.StageID].Started, x.Tournaments[g.TournamentID].Started,
		x.Tournaments[g.TournamentID].Created} {
		if at != nil {
			return at.UTC().Truncate(24 * time.Hour)
		}
	}
	return latest.UTC().Truncate(24 * time.Hour)
}

// latestFinish is the latest finish of games, zero for none.
func latestFinish(games []cgeextract.Game) time.Time {
	latest := time.Time{}
	for _, g := range games {
		if g.FinishedAt != nil && g.FinishedAt.After(latest) {
			latest = *g.FinishedAt
		}
	}
	return latest
}

// withoutGameNumber is a game's name without its trailing "game N".
func withoutGameNumber(name string) string {
	return trailingGame.ReplaceAllString(name, "")
}

// siblingPrefix is the prefix games of groupName take from another group's game of the same stage, first: its name
// up to " - ", then the group; ok is false when first has no " - ".
func siblingPrefix(first, groupName string) (string, bool) {
	prefix, _, ok := strings.Cut(first, " - ")
	if !ok {
		return "", false
	}
	return prefix + " - " + groupName, true
}

// fallbackPrefix names a group's games when no game of its stage is held: the CGE tournament, the stage and the
// group.
func fallbackPrefix(g cgeextract.Game) string {
	name := fmt.Sprintf("%s Stage %d", g.Seats[0].TournamentName, g.StageNumber)
	if g.GroupName != "" {
		name += " - " + g.GroupName
	}
	return name
}

// stageLabels labels a new stage of CGE stage number and its season: a linked tournament's stage is "Stage N" of
// it; a hidden series' "Stage N" of season "1"; a league's is a season of its own, number plus the offset its
// other stages share, ok false unless exactly one offset is known.
func stageLabels(linked, hidden bool, offsets []int, number int) (season, stage string, ok bool) {
	switch {
	case linked:
		return "", fmt.Sprintf("Stage %d", number), true
	case hidden:
		return "1", fmt.Sprintf("Stage %d", number), true
	case len(offsets) != 1:
		return "", "", false
	}
	return strconv.Itoa(number + offsets[0]), "", true
}

// seasonOffsets returns what is added to a league's CGE stage number to give its season's number, read from the
// seasons its stages already sit in ("4 (2026)" at CGE stage 4 gives 0); one offset places a new season.
func seasonOffsets(ctx context.Context, tx pgx.Tx, cge int) ([]int, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT t.label, c.n FROM (
			SELECT stage_id, cge_stage_number AS n FROM stages WHERE cge_tournament = $1
			UNION SELECT stage_id, cge_stage_number FROM groups WHERE cge_tournament = $1) c
		JOIN stages st USING (stage_id) JOIN tournaments t USING (tournament_id)`, cge)
	if err != nil {
		return nil, err
	}
	held, err := pgx.CollectRows(rows, pgx.RowToStructByPos[numberedSeason])
	if err != nil {
		return nil, err
	}
	var offsets []int
	for _, h := range held {
		if n, ok := labelNumber(h.Label); ok && !slices.Contains(offsets, n-h.Number) {
			offsets = append(offsets, n-h.Number)
		}
	}
	return offsets, nil
}

// seasonStageLabel names a new season's stage of CGE tournament cge as its stages in the league's other seasons are
// all named ("2-way tiebreak"); empty when they differ, or there are none.
func seasonStageLabel(ctx context.Context, tx pgx.Tx, cge int) (string, error) {
	var label string
	err := tx.QueryRow(ctx, `SELECT CASE WHEN count(DISTINCT label) = 1 THEN min(label) ELSE '' END FROM stages WHERE cge_tournament = $1`, cge).Scan(&label)
	return label, err
}

// numberedSeason is a season's label and a CGE stage number it holds.
type numberedSeason struct {
	Label  string
	Number int
}

// linkedStageLabel names CGE tournament cge's stage number in season as the season's stages linked to it are
// named (nextStageLabel), kept apart from another CGE tournament's stage of that name (distinctStageLabel).
func linkedStageLabel(ctx context.Context, tx pgx.Tx, season int64, cge int, cgeName string, number int) (string, error) {
	rows, err := tx.Query(ctx, `
		SELECT st.label, coalesce(st.cge_tournament, gr.cge_tournament, 0), coalesce(st.cge_stage_number, gr.cge_stage_number, 0)
		FROM stages st LEFT JOIN LATERAL (SELECT cge_tournament, cge_stage_number FROM groups g
			WHERE g.stage_id = st.stage_id AND g.cge_tournament IS NOT NULL ORDER BY g.group_id LIMIT 1) gr ON true
		WHERE st.tournament_id = $1`, season)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	taken := map[string]int{}
	var earlier []numberedStage
	for rows.Next() {
		var label string
		var owner, n int
		if err := rows.Scan(&label, &owner, &n); err != nil {
			return "", err
		}
		taken[label] = owner
		if owner == cge && n > 0 {
			earlier = append(earlier, numberedStage{n, label})
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	slices.SortFunc(earlier, func(a, b numberedStage) int { return a.number - b.number })
	return distinctStageLabel(nextStageLabel(earlier, number), taken, cge, cgeName), nil
}

// numberedStage is a stage of a season: its CGE stage number and its label.
type numberedStage struct {
	number int
	label  string
}

// wordAndNumber reads a stage label that is a word and a number: "Round 5".
var wordAndNumber = regexp.MustCompile(`^(.*\S)\s+(\d+)$`)

// nextStageLabel names a CGE tournament's stage number as its earlier stages in the season (earlier) are named:
// the same word, numbered on the line their numbers lie on (Round 1, Round 3 at CGE stages 1 and 2 give Round 5 at
// 3), counting on from a single one. Stages named otherwise ("Qualification") are passed over; "Stage N" when none
// is numbered, they use different words, or their numbers lie on no rising line.
func nextStageLabel(earlier []numberedStage, number int) string {
	fallback := "Stage " + strconv.Itoa(number)
	var word string
	var points [][2]int
	for _, e := range earlier {
		m := wordAndNumber.FindStringSubmatch(e.label)
		if m == nil {
			continue
		}
		if word != "" && m[1] != word {
			return fallback
		}
		k, _ := strconv.Atoi(m[2])
		word, points = m[1], append(points, [2]int{e.number, k})
	}
	if len(points) == 0 {
		return fallback
	}
	slope, first := 1, points[0]
	for _, p := range points[1:] {
		if p[0] != first[0] {
			if (p[1]-first[1])%(p[0]-first[0]) != 0 {
				return fallback
			}
			slope = (p[1] - first[1]) / (p[0] - first[0])
			break
		}
	}
	for _, p := range points {
		if slope < 1 || p[1]-first[1] != slope*(p[0]-first[0]) {
			return fallback
		}
	}
	k := first[1] + slope*(number-first[0])
	if k < 1 {
		return fallback
	}
	return word + " " + strconv.Itoa(k)
}

// labelNumber is the number a season label starts with: 24 for "24" and for "4 (2026)"; false for none.
func labelNumber(label string) (int, bool) {
	n, err := strconv.Atoi(leadingNumber.FindString(label))
	return n, err == nil
}

// distinctStageLabel is label, or, when a stage of the season (taken: each label's CGE tournament, 0 for none)
// already has it for another CGE tournament, label with this one's name (cgeName), so two CGE tournaments in one
// season keep their stages apart.
func distinctStageLabel(label string, taken map[string]int, cge int, cgeName string) string {
	if owner, ok := taken[label]; ok && owner != 0 && owner != cge {
		return label + " (" + cgeName + ")"
	}
	return label
}

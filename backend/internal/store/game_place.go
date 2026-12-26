// A game's place in the catalogue (tournament, season, stage, group, number) and the name built from it.
package store

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// GamePlace is where a game sits: its tournament's slug, name and season word ("" for the default), its season and
// whether that is the tournament's only one, its stage ("" for a season's main stage), group and number
// (0 for none), and CGE's name for it where the group's numbers are not CGE's (see cgeNames).
type GamePlace struct {
	Tournament, TournamentName, SeasonWord string
	Season                                 string
	OnlySeason                             bool
	Stage, Group                           string
	Number                                 int
	CGEName                                string
}

// yearFirst matches a season label that starts with a year, which reads without the season word.
var yearFirst = regexp.MustCompile(`^\d{4}\b`)

// Name names the game as "Tournament Season · Stage · Group · game N", leaving out what is empty, a group named as
// its stage, and a tournament's only season when it is "1"; or as CGE does where the numbers here are not CGE's.
func (p GamePlace) Name() string {
	if p.CGEName != "" {
		return p.CGEName
	}
	head := p.TournamentName
	if season := seasonTitle(p.SeasonWord, p.Season); season != "" && (!p.OnlySeason || p.Season != "1") {
		head += " " + season
	}
	parts := []string{head}
	if p.Stage != "" {
		parts = append(parts, p.Stage)
	}
	if p.Group != "" && p.Group != p.Stage {
		parts = append(parts, p.Group)
	}
	if p.Number > 0 {
		parts = append(parts, "game "+strconv.Itoa(p.Number))
	}
	return strings.Join(parts, " · ")
}

// gamePlaces returns where each of the games ids sits, by id.
func (r *RatingsReader) gamePlaces(ctx context.Context, ids []int64) (map[int64]GamePlace, error) {
	names, err := cgeNames(ctx, r.pool, ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT g.game_id, se.slug, se.name, coalesce(se.tournament_noun, ''), t.label,
		       NOT EXISTS (SELECT 1 FROM tournaments o WHERE o.series_id = t.series_id AND o.tournament_id <> t.tournament_id),
		       st.label, gr.name, coalesce(g.game_number, 0)
		FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
		JOIN tournaments t USING (tournament_id) JOIN series se ON se.series_id = t.series_id
		WHERE g.game_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("reading games' places: %w", err)
	}
	got := make(map[int64]GamePlace, len(ids))
	var id int64
	var p GamePlace
	_, err = pgx.ForEachRow(rows, []any{&id, &p.Tournament, &p.TournamentName, &p.SeasonWord, &p.Season, &p.OnlySeason,
		&p.Stage, &p.Group, &p.Number}, func() error {
		p.CGEName = names[id]
		got[id] = p
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading games' places: %w", err)
	}
	return got, nil
}

// seasonTitle names a season as headings do: a number takes the season word ("Season" by default), a year or words
// read alone.
func seasonTitle(word, label string) string {
	if label == "" || yearFirst.MatchString(label) || label[0] < '0' || label[0] > '9' {
		return label
	}
	return cmp.Or(word, "Season") + " " + label
}

// placeGameRecords sets each record's place.
func (r *RatingsReader) placeGameRecords(ctx context.Context, records []GameRecord) error {
	ids := make([]int64, len(records))
	for i, g := range records {
		ids[i] = g.GameID
	}
	places, err := r.gamePlaces(ctx, ids)
	if err != nil {
		return err
	}
	for i := range records {
		records[i].Place = places[records[i].GameID]
	}
	return nil
}

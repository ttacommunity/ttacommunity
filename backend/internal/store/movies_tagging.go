// Movies videos' tags and games: the tagger's and admins' writes, and the games a set of players played.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// VideoTagGroups lists every tag a Movies video can carry, by kind: what the video is, the game's kind, its
// player count, and extras. A filter keeps a video with any chosen tag of each kind it names.
var VideoTagGroups = [][]string{
	{"own game", "cast", "review", "guide", "tier list", "history", "news"},
	{"tournament game", "casual game"},
	{"2p", "3p", "4p"},
	{"live", "series"},
}

// ErrAdminTagged is returned when the tagger would change tags an admin set.
var ErrAdminTagged = errors.New("an admin set this video's tags and game; only an admin changes them")

// VideoTagging is a video's tags and the game it shows (nil for none), set by "tagger" or "admin", with a note
// on how the game was found.
type VideoTagging struct {
	Tags   []string
	GameID *int64
	By     string
	Note   string
}

// SetVideoTagging replaces a video's tags and game. The tagger never overwrites an admin's: that is
// ErrAdminTagged. ErrNoVideo or ErrNoGame when either is unknown.
func (a *AdminStore) SetVideoTagging(ctx context.Context, videoID string, vt VideoTagging, now time.Time) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var video, game bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM videos WHERE video_id = $1),
		                                $2::bigint IS NULL OR EXISTS (SELECT 1 FROM games WHERE game_id = $2)`,
			videoID, vt.GameID).Scan(&video, &game)
		if err != nil {
			return fmt.Errorf("checking video %s and its game: %w", videoID, err)
		}
		if !video {
			return ErrNoVideo
		}
		if !game {
			return ErrNoGame
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO video_tagging (video_id, game_id, set_by, note, set_at) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (video_id) DO UPDATE
			   SET game_id = EXCLUDED.game_id, set_by = EXCLUDED.set_by, note = EXCLUDED.note, set_at = EXCLUDED.set_at
			 WHERE video_tagging.set_by = 'tagger' OR EXCLUDED.set_by = 'admin'`,
			videoID, vt.GameID, vt.By, vt.Note, now)
		if err != nil {
			return fmt.Errorf("saving video %s's game: %w", videoID, err)
		}
		if tag.RowsAffected() == 0 {
			return ErrAdminTagged
		}
		if _, err := tx.Exec(ctx, "DELETE FROM video_tags WHERE video_id = $1", videoID); err != nil {
			return fmt.Errorf("clearing video %s's tags: %w", videoID, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO video_tags (video_id, tag) SELECT DISTINCT $1, unnest($2::text[])", videoID, vt.Tags); err != nil {
			return fmt.Errorf("saving video %s's tags: %w", videoID, err)
		}
		return nil
	})
}

// GameCandidatesQuery names the players of a game, in starting order where known, and optionally a day near
// which it was played (up to 400 days before, or the day after) and a tournament's slug.
type GameCandidatesQuery struct {
	Players    []string
	Near       *time.Time
	Tournament string
}

// CandidateSeat is one seat of a candidate game: the player, their starting position from 1 (0 when unknown),
// place and score.
type CandidateSeat struct {
	Name         string
	Start, Place int
	Score        float64
}

// GameCandidate is a played game of exactly the asked players: where it sits, its seats in starting order, and
// whether that order is the one asked.
type GameCandidate struct {
	GameID                                                 int64
	Date                                                   time.Time
	Code, Tournament, TournamentName, Season, Stage, Group string
	Number                                                 int
	OrderMatches                                           bool
	Seats                                                  []CandidateSeat
}

// gameCandidatesLimit is how many candidates GameCandidates returns at most.
const gameCandidatesLimit = 20

// GameCandidates returns up to 20 played games whose players are exactly q's, in any case, nearest q.Near
// first (newest first without it).
func (r *RatingsReader) GameCandidates(ctx context.Context, q GameCandidatesQuery) ([]GameCandidate, error) {
	if len(q.Players) == 0 {
		return nil, nil
	}
	asked := make([]string, len(q.Players))
	for i, n := range q.Players {
		asked[i] = strings.ToLower(strings.TrimSpace(n))
	}
	sorted := slices.Sorted(slices.Values(asked))
	var near *time.Time
	if q.Near != nil {
		d := q.Near.UTC().Truncate(24 * time.Hour)
		near = &d
	}
	rows, err := r.pool.Query(ctx, `
		SELECT g.game_id, g.date, coalesce(g.share_code, ''), coalesce(se.slug, ''), coalesce(se.name, ''),
		       coalesce(s.label, ''), coalesce(st.label, ''), coalesce(gr.name, ''), coalesce(g.game_number, 0)
		FROM games g
		LEFT JOIN groups gr USING (group_id)
		LEFT JOIN stages st USING (stage_id)
		LEFT JOIN tournaments s USING (tournament_id)
		LEFT JOIN series se USING (series_id)
		WHERE g.state = 'played'
		  AND g.game_id IN (SELECT x.game_id FROM seats x JOIN players p USING (player_id) WHERE lower(p.name) = ($1::text[])[1])
		  AND (SELECT array_agg(lower(p.name) ORDER BY lower(p.name)) FROM seats x JOIN players p USING (player_id)
		        WHERE x.game_id = g.game_id) = $2::text[]
		  AND ($3::date IS NULL OR g.date BETWEEN $3::date - 400 AND $3::date + 1)
		  AND ($4 = '' OR se.slug = $4)
		ORDER BY CASE WHEN $3::date IS NULL THEN 0 ELSE abs(g.date - $3::date) END, g.date DESC, g.game_id
		LIMIT $5`, sorted, sorted, near, q.Tournament, gameCandidatesLimit)
	if err != nil {
		return nil, fmt.Errorf("finding games of %d players: %w", len(asked), err)
	}
	games, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GameCandidate, error) {
		var g GameCandidate
		err := row.Scan(&g.GameID, &g.Date, &g.Code, &g.Tournament, &g.TournamentName, &g.Season, &g.Stage, &g.Group, &g.Number)
		return g, err
	})
	if err != nil {
		return nil, fmt.Errorf("finding games of %d players: %w", len(asked), err)
	}
	if len(games) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(games))
	at := map[int64]int{}
	for i, g := range games {
		ids[i], at[g.GameID] = g.GameID, i
	}
	seatRows, err := r.pool.Query(ctx, `
		SELECT x.game_id, p.name, coalesce(x.starting_position + 1, 0), x.place, x.culture
		FROM seats x JOIN players p USING (player_id)
		WHERE x.game_id = ANY($1)
		ORDER BY x.game_id, x.starting_position NULLS LAST, x.seat`, ids)
	if err != nil {
		return nil, fmt.Errorf("reading candidate games' seats: %w", err)
	}
	defer seatRows.Close()
	for seatRows.Next() {
		var id int64
		var s CandidateSeat
		if err := seatRows.Scan(&id, &s.Name, &s.Start, &s.Place, &s.Score); err != nil {
			return nil, fmt.Errorf("reading candidate games' seats: %w", err)
		}
		games[at[id]].Seats = append(games[at[id]].Seats, s)
	}
	if err := seatRows.Err(); err != nil {
		return nil, fmt.Errorf("reading candidate games' seats: %w", err)
	}
	for i := range games {
		games[i].OrderMatches = len(games[i].Seats) == len(asked) && slices.EqualFunc(games[i].Seats, asked, func(s CandidateSeat, n string) bool {
			return s.Start > 0 && strings.ToLower(s.Name) == n
		})
	}
	return games, nil
}

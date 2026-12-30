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
	"github.com/jackc/pgx/v5/pgconn"
)

// VideoTagGroups lists every tag a Movies video can carry, by kind: what the video is, the game's kind, its
// player count, and extras. A filter keeps a video with any chosen tag of each kind it names.
var VideoTagGroups = [][]string{
	{"commentary", "review", "guide", "tier list", "history", "news"},
	{"tournament game", "casual game", "pulse"},
	{"2p", "3p", "4p"},
	{"live", "series"},
}

// ErrAdminTagged is returned when the tagger would change tags an admin set.
var ErrAdminTagged = errors.New("an admin set this video's tags and game; only an admin changes them")

// ErrBadCode is returned for a share code that is not 8 to 10 letters.
var ErrBadCode = errors.New("a share code is 8 to 10 letters")

// VideoTagging is a video's tags and the game it shows (nil for none), set by "tagger" or "admin", with a note
// on how the game was found. Players (in starting order) and Code are what the video shows of its game, kept so
// that a game not yet in our data, or never to be, is still known. PulseMatchID is the Pulse match linkWaiting
// found for it, read back only: a save ignores it.
type VideoTagging struct {
	Tags         []string
	GameID       *int64
	Players      []string
	Code         string
	PulseMatchID *int64
	By           string
	Note         string
}

// SetVideoTagging replaces a video's tags, game, players and code. With no game, the game linkWaiting finds is
// linked at once. The tagger never overwrites an admin's: that is ErrAdminTagged. ErrNoVideo or ErrNoGame when either is unknown, ErrBadCode for a
// code that is not one.
func (a *AdminStore) SetVideoTagging(ctx context.Context, videoID string, vt VideoTagging, now time.Time) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var video, game bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM videos WHERE video_id = $1),
		                                $2::bigint IS NULL OR EXISTS (SELECT 1 FROM games WHERE game_id = $2)`,
			videoID, vt.GameID).Scan(&video, &game)
		if err != nil {
			return fmt.Errorf("checking video %s and its game: %w", videoID, err)
		}
		if err := taggingRefusal(video, game); err != nil {
			return err
		}
		players := vt.Players
		if players == nil {
			players = []string{}
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO video_tagging (video_id, game_id, players, share_code, set_by, note, set_at)
			VALUES ($1, $2, $3, nullif(upper(btrim($4)), ''), $5, $6, $7)
			ON CONFLICT (video_id) DO UPDATE
			   SET game_id = EXCLUDED.game_id, pulse_match_id = NULL, players = EXCLUDED.players, share_code = EXCLUDED.share_code,
			       set_by = EXCLUDED.set_by, note = EXCLUDED.note, set_at = EXCLUDED.set_at
			 WHERE video_tagging.set_by = 'tagger' OR EXCLUDED.set_by = 'admin'`,
			videoID, vt.GameID, players, vt.Code, vt.By, vt.Note, now)
		if refused := codeRefusal(err); refused != err {
			return refused
		}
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
		if vt.GameID == nil {
			if _, err := tx.Exec(ctx, linkWaiting, videoID, linkDays); err != nil {
				return fmt.Errorf("linking video %s to its game: %w", videoID, err)
			}
		}
		return nil
	})
}

// linkDays is how long before a video its game may have been played to be linked by its players.
const linkDays = 90

// linkWaiting links each video waiting for its game ($1 names one, or "" for all) to the game whose share code is
// the video's. Else a video tagged a tournament game is linked to the one played game whose players are the
// video's, in their starting order, from linkDays ($2) before the video to the day after; a game loaded from
// CGE's extract only once the extract's newest game is after the video's day, so an older game is not taken
// for one not loaded yet. A video showing no game of ours is linked to the finished Pulse match with its code,
// else, when tagged pulse, to the latest Pulse match of its players (in any order) finished in the linkDays
// before it. It returns the ids of the videos it linked.
const linkWaiting = `
	WITH waiting AS (
		SELECT vt.video_id, vt.share_code, vt.players, v.published_at::date AS day, v.published_at
		FROM video_tagging vt JOIN videos v ON v.video_id = vt.video_id
		WHERE vt.game_id IS NULL AND vt.pulse_match_id IS NULL AND ($1 = '' OR vt.video_id = $1)
		  AND (vt.share_code IS NOT NULL OR cardinality(vt.players) > 0)
	), by_code AS (
		SELECT w.video_id, g.game_id FROM waiting w JOIN games g ON g.share_code = w.share_code
	), extract AS (
		SELECT max(g.date) AS newest FROM games g JOIN import_batches b ON b.batch_id = g.batch_id
		WHERE b.source = 'load' AND g.state = 'played'
	), by_players AS (
		SELECT w.video_id, min(g.game_id) AS game_id
		FROM waiting w
		CROSS JOIN LATERAL (SELECT DISTINCT x.game_id FROM players p JOIN seats x ON x.player_id = p.player_id
		                    WHERE lower(p.name) = lower(w.players[1])) first_player
		JOIN games g ON g.game_id = first_player.game_id AND g.state = 'played' AND g.date BETWEEN w.day - $2::int AND w.day + 1
		LEFT JOIN import_batches b ON b.batch_id = g.batch_id
		WHERE w.video_id NOT IN (SELECT video_id FROM by_code)
		  AND EXISTS (SELECT 1 FROM video_tags t WHERE t.video_id = w.video_id AND t.tag = 'tournament game')
		  AND (SELECT array_agg(lower(p.name) ORDER BY x.starting_position) FILTER (WHERE x.starting_position IS NOT NULL)
		       FROM seats x JOIN players p ON p.player_id = x.player_id WHERE x.game_id = g.game_id)
		    = (SELECT array_agg(lower(n) ORDER BY i) FROM unnest(w.players) WITH ORDINALITY AS u(n, i))
		  AND (SELECT count(*) FROM seats x WHERE x.game_id = g.game_id) = cardinality(w.players)
		GROUP BY w.video_id
		HAVING count(*) = 1
		   AND bool_and(b.source IS DISTINCT FROM 'load' OR (SELECT newest FROM extract) > w.day)
	), games_found AS (
		SELECT * FROM by_code UNION ALL SELECT * FROM by_players
	), pulse_by_code AS (
		SELECT w.video_id, m.match_id FROM waiting w JOIN pulse_matches m ON m.cge_game_code = w.share_code
		WHERE m.state = 'finished' AND w.video_id NOT IN (SELECT video_id FROM games_found)
	), pulse_by_players AS (
		SELECT DISTINCT ON (w.video_id) w.video_id, m.match_id
		FROM waiting w JOIN pulse_matches m ON m.state = 'finished'
		 AND m.finished_at BETWEEN w.published_at - make_interval(days => $2::int) AND w.published_at
		WHERE w.video_id NOT IN (SELECT video_id FROM games_found) AND w.share_code IS NULL
		  AND EXISTS (SELECT 1 FROM video_tags t WHERE t.video_id = w.video_id AND t.tag = 'pulse')
		  AND (SELECT array_agg(lower(p.name) ORDER BY lower(p.name))
		       FROM pulse_match_players mp JOIN players p ON p.player_id = mp.player_id WHERE mp.match_id = m.match_id)
		    = (SELECT array_agg(lower(n) ORDER BY lower(n)) FROM unnest(w.players) AS u(n))
		ORDER BY w.video_id, m.finished_at DESC, m.match_id DESC
	)
	UPDATE video_tagging vt SET game_id = found.game_id, pulse_match_id = found.match_id
	FROM (SELECT video_id, game_id, NULL::bigint AS match_id FROM games_found
	      UNION ALL SELECT video_id, NULL, match_id FROM pulse_by_code
	      UNION ALL SELECT video_id, NULL, match_id FROM pulse_by_players) found
	WHERE vt.video_id = found.video_id
	RETURNING vt.video_id`

// LinkWaitingVideos links every video waiting for its game to it, as linkWaiting does, and returns how many
// videos were waiting and how many it linked.
func (a *AdminStore) LinkWaitingVideos(ctx context.Context) (checked, linked int, err error) {
	if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM video_tagging
		WHERE game_id IS NULL AND pulse_match_id IS NULL AND (share_code IS NOT NULL OR cardinality(players) > 0)`).Scan(&checked); err != nil {
		return 0, 0, fmt.Errorf("counting videos waiting for their games: %w", err)
	}
	tag, err := a.pool.Exec(ctx, linkWaiting, "", linkDays)
	if err != nil {
		return 0, 0, fmt.Errorf("linking videos to their games: %w", err)
	}
	return checked, int(tag.RowsAffected()), nil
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
	asked, sorted := askedPlayers(q.Players)
	near := nearDay(q.Near)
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
		games[i].OrderMatches = orderMatches(games[i].Seats, asked)
	}
	return games, nil
}

// addVideoTagging fills in each tagged video's tags, in VideoTagGroups' order, game, players, code, who set them
// and their note.
func (a *AdminStore) addVideoTagging(ctx context.Context, videos []AdminVideo) error {
	at := map[string]int{}
	for i, v := range videos {
		at[v.VideoID] = i
	}
	rows, err := a.pool.Query(ctx, `
		SELECT vt.video_id, ARRAY(SELECT t.tag FROM video_tags t WHERE t.video_id = vt.video_id), vt.game_id, vt.players,
		       coalesce(vt.share_code, ''), vt.pulse_match_id, vt.set_by, vt.note
		FROM video_tagging vt`)
	if err != nil {
		return fmt.Errorf("reading admin video tagging: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var vt VideoTagging
		if err := rows.Scan(&id, &vt.Tags, &vt.GameID, &vt.Players, &vt.Code, &vt.PulseMatchID, &vt.By, &vt.Note); err != nil {
			return fmt.Errorf("reading admin video tagging: %w", err)
		}
		sortVideoTags(vt.Tags)
		if i, ok := at[id]; ok {
			videos[i].Tagging = &vt
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading admin video tagging: %w", err)
	}
	return nil
}

// taggingRefusal refuses tagging a video that is not held (ErrNoVideo) or naming a game that is not (ErrNoGame).
func taggingRefusal(video, game bool) error {
	if !video {
		return ErrNoVideo
	}
	if !game {
		return ErrNoGame
	}
	return nil
}

// codeRefusal turns the database's refusal of a share code into ErrBadCode; any other error is returned as it is.
func codeRefusal(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "video_tagging_share_code_check" {
		return ErrBadCode
	}
	return err
}

// askedPlayers is the players asked for, trimmed and in lower case: in the order given, and sorted.
func askedPlayers(players []string) (asked, sorted []string) {
	asked = make([]string, len(players))
	for i, n := range players {
		asked[i] = strings.ToLower(strings.TrimSpace(n))
	}
	return asked, slices.Sorted(slices.Values(asked))
}

// nearDay is the UTC day of near, or nil for none.
func nearDay(near *time.Time) *time.Time {
	if near == nil {
		return nil
	}
	d := near.UTC().Truncate(24 * time.Hour)
	return &d
}

// orderMatches reports whether a game's seats, in starting order, are the players asked, in the order asked.
func orderMatches(seats []CandidateSeat, asked []string) bool {
	return len(seats) == len(asked) && slices.EqualFunc(seats, asked, func(s CandidateSeat, n string) bool {
		return s.Start > 0 && strings.ToLower(s.Name) == n
	})
}

// MovieVideoUntagged reports whether videoID is a video the Movies page shows that has no tags yet.
func (a *AdminStore) MovieVideoUntagged(ctx context.Context, videoID string) (bool, error) {
	var untagged bool
	err := a.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM videos v WHERE v.video_id = $1 AND coalesce(v.tta_override, v.is_tta)
		               AND NOT EXISTS (SELECT 1 FROM video_tagging vt WHERE vt.video_id = v.video_id))`, videoID).Scan(&untagged)
	if err != nil {
		return false, fmt.Errorf("checking whether video %s has tags: %w", videoID, err)
	}
	return untagged, nil
}

// UntaggedMovieVideos returns the ids of up to limit videos the Movies page shows that have no tags yet, newest
// first.
func (a *AdminStore) UntaggedMovieVideos(ctx context.Context, limit int) ([]string, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT v.video_id FROM videos v
		WHERE coalesce(v.tta_override, v.is_tta)
		  AND NOT EXISTS (SELECT 1 FROM video_tagging vt WHERE vt.video_id = v.video_id)
		ORDER BY v.published_at DESC, v.video_id
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("listing videos without tags: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("listing videos without tags: %w", err)
	}
	return ids, nil
}

// frameTries is how many times a video's frames are tried for its players before it is given up.
const frameTries = 3

// VideosNeedingFrames returns the ids of up to limit shown videos (only videoID when it is not "") whose players
// are still to be read from their frames, newest first: tagged by the tagger, with no replay code or game, at
// most one player's name (a title often names only the opponent), and tries left.
func (a *AdminStore) VideosNeedingFrames(ctx context.Context, videoID string, limit int) ([]string, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT v.video_id
		FROM video_tagging vt JOIN videos v ON v.video_id = vt.video_id
		WHERE coalesce(v.tta_override, v.is_tta) AND ($1 = '' OR v.video_id = $1)
		  AND vt.set_by = 'tagger' AND vt.share_code IS NULL AND vt.game_id IS NULL AND vt.pulse_match_id IS NULL
		  AND cardinality(vt.players) < 2 AND vt.frame_tries < $2
		ORDER BY v.published_at DESC, v.video_id
		LIMIT $3`, videoID, frameTries, limit)
	if err != nil {
		return nil, fmt.Errorf("listing videos whose frames are to be read: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("listing videos whose frames are to be read: %w", err)
	}
	return ids, nil
}

// NoteFrameTry counts one try at videoID's frames; with final, no more are made (its frames were read and show
// no players).
func (a *AdminStore) NoteFrameTry(ctx context.Context, videoID string, final bool) error {
	_, err := a.pool.Exec(ctx, `
		UPDATE video_tagging SET frame_tries = CASE WHEN $2 THEN greatest(frame_tries + 1, $3) ELSE frame_tries + 1 END
		WHERE video_id = $1`, videoID, final, frameTries)
	if err != nil {
		return fmt.Errorf("counting a try at video %s's frames: %w", videoID, err)
	}
	return nil
}

// SetVideoFramePlayers saves the players read from videoID's frames, in their starting order, with the tag for
// how many they are, counts the try, and links the game linkWaiting finds. It reports whether it saved: not when
// the video is no longer the tagger's to fill in (an admin tagged it, or it has a code, a game or two players).
func (a *AdminStore) SetVideoFramePlayers(ctx context.Context, videoID string, players []string, now time.Time) (bool, error) {
	if len(players) < 2 || len(players) > 4 {
		return false, fmt.Errorf("saving video %s's players: a game has 2 to 4 players, not %d", videoID, len(players))
	}
	var saved bool
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE video_tagging
			   SET players = $2, set_at = $3, frame_tries = frame_tries + 1,
			       note = left(btrim(note || ' Gemini read the players, in starting order, from the video''s frames.'), 500)
			 WHERE video_id = $1 AND set_by = 'tagger' AND share_code IS NULL AND game_id IS NULL AND pulse_match_id IS NULL
			   AND cardinality(players) < 2`,
			videoID, players, now)
		if err != nil {
			return fmt.Errorf("saving video %s's players: %w", videoID, err)
		}
		if saved = tag.RowsAffected() == 1; !saved {
			return nil
		}
		if _, err := tx.Exec(ctx, "DELETE FROM video_tags WHERE video_id = $1 AND tag IN ('2p', '3p', '4p')", videoID); err != nil {
			return fmt.Errorf("clearing video %s's player count: %w", videoID, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO video_tags (video_id, tag) VALUES ($1, $2)", videoID, fmt.Sprintf("%dp", len(players))); err != nil {
			return fmt.Errorf("saving video %s's player count: %w", videoID, err)
		}
		if _, err := tx.Exec(ctx, linkWaiting, videoID, linkDays); err != nil {
			return fmt.Errorf("linking video %s to its game: %w", videoID, err)
		}
		return nil
	})
	return saved, err
}

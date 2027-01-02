package cge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const (
	// requestGap keeps the application at half of the 120 requests a minute CGE allows it.
	requestGap = time.Second
	// maxRefusals is how many "too many requests" answers one request takes before it gives up.
	maxRefusals = 4
	// maxAnswer is the longest answer read: a stage of thousands of games is a few megabytes.
	maxAnswer = 64 << 20
)

// App reads the tournaments shared with the application and the players who deleted their account, with the
// application's own token, one request at a time and a second apart. It is not safe for use by several goroutines.
type App struct {
	api      string
	http     *http.Client
	pause    func(context.Context, time.Duration) error
	requests int
}

// TournamentRef is a tournament as the list names it.
type TournamentRef struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	State     string    `json:"state"`
	ChangedAt time.Time `json:"changed_at"`
}

// Player is a player as CGE names them everywhere: its id for them with this application, which never changes, and
// their login, empty for a deleted account.
type Player struct {
	ID    string `json:"id"`
	Login string `json:"login"`
}

// Tournament is a tournament's detail. Winner is nil until it finishes.
type Tournament struct {
	TournamentRef
	Format       string     `json:"format"`
	StagesTotal  *int       `json:"stages_total"`
	CurrentStage *int       `json:"current_stage"`
	Organiser    *Player    `json:"organiser"`
	Moderators   []Player   `json:"moderators"`
	CreatedAt    *time.Time `json:"created_at"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Winner       *Player    `json:"winner"`
}

// StageRef is a stage, or a league's season, as a tournament's list of stages names it.
type StageRef struct {
	Number     int        `json:"number"`
	State      string     `json:"state"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Stage is a stage with its settings, its groups and their standings.
type Stage struct {
	StageRef
	Settings *StageSettings `json:"settings"`
	Groups   []Group        `json:"groups"`
}

// StageSettings is how CGE scores a stage's groups: the games each player plays and the points for each place, by
// players in a game; the points for a game timed out; whether players replaced by AI are skipped in placing; the
// rules for equal points; and the lowest relative score counted for winnerScore (nil for none).
type StageSettings struct {
	PlayersInGroup     int               `json:"players_in_group"`
	Groups             *int              `json:"groups"`
	GamesPerPlayer     map[int]int       `json:"games_per_player"`
	Scoring            map[int][]float64 `json:"scoring"`
	TimeoutPenalty     float64           `json:"timeout_penalty"`
	IgnoreAI           bool              `json:"ignore_ai_in_scoring"`
	Tiebreakers        Tiebreakers       `json:"tiebreakers"`
	WinnerScoreMinimum *float64          `json:"winner_score_minimum"`
}

// Tiebreakers are the rules for equal points, in order, for two tied players and for three or more.
type Tiebreakers struct {
	TwoPlayers       []string `json:"two_players"`
	ThreePlusPlayers []string `json:"three_plus_players"`
}

// Group is a group of a stage: a regular one has Standings; a bye or dropped one only Players. ID is CGE's for it,
// which its games carry too and a new name does not change.
type Group struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	State         string     `json:"state"`
	GamesFinished int        `json:"games_finished"`
	GamesTotal    int        `json:"games_total"`
	Standings     []Standing `json:"standings"`
	Players       []Player   `json:"players"`
}

// Standing is a player's place in a group.
type Standing struct {
	Position      int     `json:"position"`
	Player        Player  `json:"player"`
	Points        float64 `json:"points"`
	GamesPlayed   int     `json:"games_played"`
	GamesTimedOut int     `json:"games_timed_out"`
}

// GameGroup is a group's games, with the id the group has in its stage.
type GameGroup struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Games []Game `json:"games"`
}

// Game is a tournament game, named as CGE's site and the game show it. ShareCode is empty unless anyone may
// spectate it.
type Game struct {
	Name       string     `json:"name"`
	State      string     `json:"state"`
	FinishedAt *time.Time `json:"finished_at"`
	ShareCode  string     `json:"share_code"`
	Players    []Seat     `json:"players"`
}

// Seat is a player's seat in a game. Player is nil for a seat without any account, Result is empty until the game
// finishes, and Standing and Score are nil until then and for a player who timed out.
type Seat struct {
	Seat     int     `json:"seat"`
	Player   *Player `json:"player"`
	Result   string  `json:"result"`
	Standing *int    `json:"standing"`
	Score    *int    `json:"score"`
}

// NewApp returns the application's client for cfg, calling CGE through hc and waiting between requests with
// pause. It refuses a config without a client id or secret, or a URL that is neither CGE's nor on this machine;
// cfg's redirect URL is not used.
func NewApp(cfg Config, hc *http.Client, pause func(context.Context, time.Duration) error) (*App, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("cge: the client id and secret are both needed")
	}
	base, err := cfg.base()
	if err != nil {
		return nil, err
	}
	tokens := clientcredentials.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		TokenURL:     base + "/oauth/token",
		Scopes:       []string{"tournaments:read", "deleted-players:read"},
		AuthStyle:    oauth2.AuthStyleInHeader,
	}
	return &App{
		api:   base + "/api/v1",
		http:  tokens.Client(context.WithValue(context.Background(), oauth2.HTTPClient, hc)),
		pause: pause,
	}, nil
}

// Requests is how many requests the client has made of CGE's API, refused ones included.
func (a *App) Requests() int { return a.requests }

// Tournaments lists the tournaments shared with the application that changed at or after since, newest first;
// every one of them when since is the zero time.
func (a *App) Tournaments(ctx context.Context, since time.Time) ([]TournamentRef, error) {
	q := url.Values{"limit": {"500"}}
	if !since.IsZero() {
		q.Set("changed_since", since.UTC().Format(time.RFC3339))
	}
	var all []TournamentRef
	for {
		var page struct {
			Data      []TournamentRef `json:"data"`
			NextAfter *json.Number    `json:"next_after"`
		}
		if err := a.get(ctx, "/tournaments?"+q.Encode(), &page); err != nil {
			return nil, err
		}
		all = append(all, page.Data...)
		if page.NextAfter == nil {
			return all, nil
		}
		q.Set("after", page.NextAfter.String())
	}
}

// Tournament reads the detail of the tournament id.
func (a *App) Tournament(ctx context.Context, id int) (Tournament, error) {
	var t Tournament
	return t, a.get(ctx, fmt.Sprintf("/tournaments/%d", id), &t)
}

// Stages lists the stages of the tournament id.
func (a *App) Stages(ctx context.Context, id int) ([]StageRef, error) {
	var list struct {
		Data []StageRef `json:"data"`
	}
	return list.Data, a.get(ctx, fmt.Sprintf("/tournaments/%d/stages", id), &list)
}

// Stage reads the groups and standings of stage number of the tournament id. A group's name loses the white space
// CGE sends around it. A group without an id is an error.
func (a *App) Stage(ctx context.Context, id, number int) (Stage, error) {
	var s Stage
	err := a.get(ctx, fmt.Sprintf("/tournaments/%d/stages/%d", id, number), &s)
	for i := range s.Groups {
		s.Groups[i].Name = strings.TrimSpace(s.Groups[i].Name)
		if s.Groups[i].ID < 1 {
			return Stage{}, fmt.Errorf("cge: tournament %d's stage %d has a group without an id", id, number)
		}
	}
	return s, err
}

// StageGames reads the games of stage number of the tournament id, by group. The names of a group and of a game
// lose the white space CGE sends around them (a line break after some). A group without an id is an error.
func (a *App) StageGames(ctx context.Context, id, number int) ([]GameGroup, error) {
	var list struct {
		Groups []GameGroup `json:"groups"`
	}
	err := a.get(ctx, fmt.Sprintf("/tournaments/%d/stages/%d/games", id, number), &list)
	for i, g := range list.Groups {
		list.Groups[i].Name = strings.TrimSpace(g.Name)
		if g.ID < 1 {
			return nil, fmt.Errorf("cge: the games of tournament %d's stage %d have a group without an id", id, number)
		}
		for j := range g.Games {
			g.Games[j].Name = strings.TrimSpace(g.Games[j].Name)
		}
	}
	return list.Groups, err
}

// StagePlayer is a player of a stage with where they stand: Status is one of SignUpStatuses, ChangedAt when it
// last changed.
type StagePlayer struct {
	Player    Player    `json:"player"`
	Status    string    `json:"status"`
	ChangedAt time.Time `json:"changed_at"`
}

// SignUpStatuses are the statuses a stage's player has, in the order CGE lists the players by.
var SignUpStatuses = []string{"invited", "requested", "joined", "waiting", "declined", "blocked", "not_participating"}

// StagePlayers reads every player of stage number of the tournament id, in CGE's order: by status, then by when
// it last changed, which is the order waiting players get a free slot in. A status CGE's description lacks, a
// player without an id and a player listed twice are errors.
func (a *App) StagePlayers(ctx context.Context, id, number int) ([]StagePlayer, error) {
	var list struct {
		Data []StagePlayer `json:"data"`
	}
	if err := a.get(ctx, fmt.Sprintf("/tournaments/%d/stages/%d/players", id, number), &list); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, p := range list.Data {
		switch {
		case !slices.Contains(SignUpStatuses, p.Status):
			return nil, fmt.Errorf("cge: the players of tournament %d's stage %d have a status %q", id, number, p.Status)
		case p.Player.ID == "":
			return nil, fmt.Errorf("cge: the players of tournament %d's stage %d have one without an id", id, number)
		case seen[p.Player.ID]:
			return nil, fmt.Errorf("cge: the players of tournament %d's stage %d list one twice", id, number)
		}
		seen[p.Player.ID] = true
	}
	return list.Data, nil
}

// Deleted is a player who approved the application and has deleted their CGE account, with when.
type Deleted struct {
	ID        string    `json:"id"`
	DeletedAt time.Time `json:"deleted_at"`
}

// DeletedPlayers lists the players who deleted their account at or after since, oldest first, each once. It
// reads on from the last deletion while CGE says there are more, and is an error when that moves no further.
func (a *App) DeletedPlayers(ctx context.Context, since time.Time) ([]Deleted, error) {
	var all []Deleted
	seen := map[string]bool{}
	for {
		var page struct {
			Data    []Deleted `json:"data"`
			HasMore bool      `json:"has_more"`
		}
		q := url.Values{"limit": {"1000"}, "since": {since.UTC().Format(time.RFC3339)}}
		if err := a.get(ctx, "/deleted-players?"+q.Encode(), &page); err != nil {
			return nil, err
		}
		for _, d := range page.Data {
			if !seen[d.ID] {
				seen[d.ID] = true
				all = append(all, d)
			}
		}
		if !page.HasMore {
			return all, nil
		}
		if len(page.Data) == 0 || !page.Data[len(page.Data)-1].DeletedAt.After(since) {
			return nil, errors.New("cge: asking for /deleted-players: more than a page of players deleted at one time")
		}
		since = page.Data[len(page.Data)-1].DeletedAt
	}
}

// get reads path's JSON into into, a second after the request before it. An answer of "too many requests" is
// asked again after the wait CGE names, maxRefusals times at most; any other refusal is an error at once.
func (a *App) get(ctx context.Context, path string, into any) error {
	for refused := 0; ; {
		if a.requests > 0 && refused == 0 {
			if err := a.pause(ctx, requestGap); err != nil {
				return err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.api+path, nil)
		if err != nil {
			return fmt.Errorf("cge: asking for %s: %w", path, err)
		}
		a.requests++
		resp, err := a.http.Do(req)
		if err != nil {
			return fmt.Errorf("cge: asking for %s: %w", path, err)
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			if refused++; refused == maxRefusals {
				return fmt.Errorf("cge: asking for %s: too many requests, %d times over", path, refused)
			}
			if err := a.pause(ctx, retryAfter(resp.Header.Get("Retry-After"))); err != nil {
				return err
			}
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("cge: asking for %s: status %d", path, resp.StatusCode)
		}
		dec := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer))
		dec.UseNumber()
		if err := dec.Decode(into); err != nil {
			return fmt.Errorf("cge: reading %s: %w", path, err)
		}
		return nil
	}
}

// retryAfter is how long to wait on a Retry-After header of seconds: a minute when it names none, and five
// minutes at most.
func retryAfter(header string) time.Duration {
	seconds, err := strconv.Atoi(header)
	if err != nil || seconds < 1 {
		return time.Minute
	}
	return min(time.Duration(seconds)*time.Second, 5*time.Minute)
}

// Places is how many players the stage takes, or nil when its groups follow the number of players.
func (s *StageSettings) Places() *int {
	if s == nil || s.Groups == nil || *s.Groups < 1 || s.PlayersInGroup < 1 {
		return nil
	}
	n := *s.Groups * s.PlayersInGroup
	return &n
}

// TournamentURL is the address of the page of CGE's tournament id on CGE's site.
func TournamentURL(id int) string {
	return fmt.Sprintf("%s/tournaments/detail/%d", DefaultBaseURL, id)
}

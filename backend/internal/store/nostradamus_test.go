//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// gameSlug is the test's own form of a game's slug, which takes no underscore.
func gameSlug(b built, slug string) string {
	return strings.ReplaceAll(b.n(slug), "_", "-")
}

// nostradamusFixture builds a World Championship's 2031 tournament and its game wc-2031, with no rounds yet, named by
// the built it returns.
func nostradamusFixture(t *testing.T) (*pgxpool.Pool, built) {
	t.Helper()
	pool := db(t)
	b := build(pool, "worlds")
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		WITH s AS (INSERT INTO series (slug, name) VALUES ($1, 'World Championship') RETURNING series_id),
		     t AS (INSERT INTO tournaments (series_id, label) SELECT series_id, '2031' FROM s RETURNING tournament_id)
		INSERT INTO nostradamus_editions (slug, name, tournament_id) SELECT $2, 'Nostradamus #9', tournament_id FROM t`,
		b.slug, gameSlug(b, "wc-2031")); err != nil {
		t.Fatalf("building game wc-2031: %v", err)
	}
	return pool, b
}

// standingLines writes standings as boardLines does.
func standingLines(standings []NostradamusStanding) []string {
	var out []string
	for _, s := range standings {
		line := fmt.Sprintf("%s %q %d", s.Name, s.Member, s.Total)
		for _, r := range s.Rounds {
			line += fmt.Sprintf(" %s=%d", r.Label, r.Points)
			if r.Missed {
				line += "(missed)"
			}
		}
		out = append(out, line)
	}
	return out
}

func TestNostradamusTheSiteShowsAGameOnceARoundIsPublished(t *testing.T) {
	t.Parallel()
	t.Run("nostradamus the site shows a game once a round is published", func(t *testing.T) {
		g := newGame(t)
		ctx := context.Background()
		reader := NewRatingsReader(asReader(t, g.pool))
		if got, err := reader.NostradamusEditions(ctx, g.now); err != nil || len(gamesNamed(got, g.slug)) != 0 {
			t.Errorf("the site's games before a round is published = %+v, %v; want none", got, err)
		}
		if _, err := reader.NostradamusGame(ctx, g.slug, g.now); !errors.Is(err, ErrNoNostradamus) {
			t.Errorf("the site's game before a round is published = %v, want ErrNoNostradamus", err)
		}
		if got, err := g.admin.NostradamusEditions(ctx, g.now); err != nil || len(gamesNamed(got, g.slug)) != 1 {
			t.Errorf("admin's games before a round is published = %+v, %v; want wc-2031", got, err)
		}
		g.publish(t)
		all, err := reader.NostradamusEditions(ctx, g.now)
		if err != nil {
			t.Fatalf("NostradamusEditions: %v", err)
		}
		got := gamesNamed(all, g.slug)
		if len(got) != 1 || got[0].Slug != g.slug || got[0].Name != "Nostradamus #9" || got[0].Series != g.b.slug || got[0].Tournament != "2031" {
			t.Errorf("the site's games once a round is published = %+v, want wc-2031 over worlds 2031", got)
		}
		if _, err := reader.NostradamusGame(ctx, g.slug, g.now); err != nil {
			t.Errorf("the site's game once a round is published = %v, want it", err)
		}
	})

	t.Run("nostradamus a draft is shown only in admin until published", func(t *testing.T) {
		g := newGame(t)
		admin, err := g.admin.NostradamusGame(context.Background(), g.slug, time.Now())
		if err != nil {
			t.Fatalf("admin's NostradamusGame: %v", err)
		}
		if got := admin.Rounds[0].Questions[0].Choices[0]; got != (NostradamusChoice{Label: "Ann", Seed: 2}) {
			t.Errorf("admin's first choice = %+v, want Ann with seed 2", got)
		}
		g.publish(t)
		site := g.siteGame(t)
		if got := site.Rounds[0].Questions[0].Choices[0]; got != (NostradamusChoice{Label: "Ann"}) {
			t.Errorf("the site's first choice = %+v, want Ann without her seed", got)
		}
		if site.Rounds[0].ClosesAt == nil || site.Rounds[0].Zone != "Europe/Berlin" {
			t.Errorf("the site's round closes at %v in %q, want a deadline in Europe/Berlin", site.Rounds[0].ClosesAt, site.Rounds[0].Zone)
		}
	})

	t.Run("nostradamus a game not shown on the site is none to a player", func(t *testing.T) {
		g, p := nostradamusPlayers(t)
		ctx := context.Background()
		l := addSignedIn(t, p.pool, discordID(g.b.id("100000000000000001"), g.b.n("bea_d"), g.b.n("Bea")), g.b.n("token-1"))
		approved(t, g.admin, p, l, g.b.n("Bea"))
		hash := tokenHash(g.b.n("token-1"))
		if err := g.admin.UnpublishNostradamusRound(ctx, g.slug, g.round); err != nil {
			t.Fatalf("UnpublishNostradamusRound: %v", err)
		}
		for _, slug := range []string{g.slug, "no-such-game"} {
			if got, err := p.RequestNostradamusEntry(ctx, hash, slug, g.now); !errors.Is(err, ErrNoNostradamus) {
				t.Errorf("RequestNostradamusEntry(%s) with no round published = %q, %v; want ErrNoNostradamus", slug, got, err)
			}
			if got, err := p.MyNostradamus(ctx, hash, slug, g.now); !errors.Is(err, ErrNoNostradamus) {
				t.Errorf("MyNostradamus(%s) with no round published = %+v, %v; want ErrNoNostradamus", slug, got, err)
			}
		}
		g.publish(t)
		if got, err := p.MyNostradamus(ctx, hash, g.slug, g.now); err != nil || got.Status != "none" {
			t.Errorf("MyNostradamus once a round is published = %+v, %v; want none", got, err)
		}
		if got, err := p.RequestNostradamusEntry(ctx, hash, g.slug, g.now); err != nil || got != "requested" {
			t.Errorf("RequestNostradamusEntry once a round is published = %q, %v; want requested", got, err)
		}
	})

	t.Run("nostradamus editions say when a round is open", func(t *testing.T) {
		g := newGame(t)
		g.publish(t)
		all, err := NewRatingsReader(asReader(t, g.pool)).NostradamusEditions(context.Background(), g.now)
		if err != nil {
			t.Fatal(err)
		}
		got := gamesNamed(all, g.slug)
		if want := g.now.Add(24 * time.Hour); len(got) != 1 || got[0].OpenUntil == nil || !got[0].OpenUntil.Equal(want) {
			t.Errorf("the game's open round closes at %v, want %v", got[0].OpenUntil, want)
		}
	})
}

// gamesNamed returns the games among games with slug.
func gamesNamed(games []NostradamusEdition, slug string) []NostradamusEdition {
	var out []NostradamusEdition
	for _, e := range games {
		if e.Slug == slug {
			out = append(out, e)
		}
	}
	return out
}

// predictionGame is game wc-2031 with an organiser's store, a draft round and its question, and the time it is now.
type predictionGame struct {
	pool  *pgxpool.Pool
	admin *AdminStore
	round int64
	q     int64
	now   time.Time
	slug  string // the game's own slug
	b     built
}

// newGame is a fresh game wc-2031 with a draft round R1 (one 10-point token) asking who wins from Ann (seed 2), Cy
// (seed 1) and Dee (no seed), worth 4.
func newGame(t *testing.T) predictionGame {
	t.Helper()
	pool, b := nostradamusFixture(t)
	a := NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	slug := gameSlug(b, "wc-2031")
	round, err := a.AddNostradamusRound(ctx, slug, NostradamusRoundDraft{Label: "R1", Name: "Round 1", TokensMax: ptr(1), TokenPoints: 10})
	if err != nil {
		t.Fatalf("AddNostradamusRound: %v", err)
	}
	q, err := a.AddNostradamusQuestion(ctx, slug, round, NostradamusQuestion{Label: "Win", Prompt: "Who wins?", Kind: "pick", Points: 4,
		Choices: []NostradamusChoice{{Label: "Ann", Seed: 2}, {Label: "Cy", Seed: 1}, {Label: "Dee"}}})
	if err != nil {
		t.Fatalf("AddNostradamusQuestion: %v", err)
	}
	return predictionGame{pool: pool, admin: a, round: round, q: q, now: time.Date(2031, 5, 1, 12, 0, 0, 0, time.UTC), slug: slug, b: b}
}

// publish publishes the game's round, closing a day after its now.
func (g predictionGame) publish(t *testing.T) {
	t.Helper()
	if err := g.admin.PublishNostradamusRound(context.Background(), g.slug, g.round, g.now.Add(24*time.Hour), "Europe/Berlin", g.now); err != nil {
		t.Fatalf("PublishNostradamusRound: %v", err)
	}
}

// siteGame reads wc-2031 as the site.
func (g predictionGame) siteGame(t *testing.T) NostradamusGame {
	t.Helper()
	got, err := NewRatingsReader(asReader(t, g.pool)).NostradamusGame(context.Background(), g.slug, time.Now())
	if err != nil {
		t.Fatalf("NostradamusGame: %v", err)
	}
	return got
}

// nostradamusPlayers is playersFixture's database with game wc-2031 over worlds 2031 and a round R1 (one 10-point
// token) asking who wins from Ann and Cy, published until a day after now.
func nostradamusPlayers(t *testing.T) (predictionGame, *PlayerStore) {
	t.Helper()
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	slug := gameSlug(b, "wc-2031")
	if _, err := pool.Exec(ctx, `
		WITH t AS (INSERT INTO tournaments (series_id, label) SELECT series_id, '2031' FROM series WHERE slug = $1 RETURNING tournament_id)
		INSERT INTO nostradamus_editions (slug, name, tournament_id) SELECT $2, 'Nostradamus #9', tournament_id FROM t`, b.n("worlds"), slug); err != nil {
		t.Fatalf("building game wc-2031: %v", err)
	}
	g := predictionGame{pool: pool, admin: a, now: signInAt, slug: slug, b: b}
	var err error
	if g.round, err = a.AddNostradamusRound(ctx, slug, NostradamusRoundDraft{Label: "R1", Name: "Round 1", TokensMax: ptr(1), TokenPoints: 10}); err != nil {
		t.Fatalf("AddNostradamusRound: %v", err)
	}
	if g.q, err = a.AddNostradamusQuestion(ctx, slug, g.round, NostradamusQuestion{Label: "Win", Kind: "pick", Points: 4,
		Choices: []NostradamusChoice{{Label: "Ann"}, {Label: "Cy"}}}); err != nil {
		t.Fatalf("AddNostradamusQuestion: %v", err)
	}
	g.publish(t)
	return g, p
}

func TestNostradamusAPlayerAsksToJoinAndAnswersOnceAccepted(t *testing.T) {
	g, p := nostradamusPlayers(t)
	ctx := context.Background()
	l := addSignedIn(t, p.pool, discordID(g.b.id("100000000000000001"), g.b.n("bea_d"), g.b.n("Bea")), g.b.n("token-1"))
	approved(t, g.admin, p, l, g.b.n("Bea"))
	hash := tokenHash(g.b.n("token-1"))
	answer := []NostradamusGiven{{Question: g.q, Answer: []string{"Cy"}, Tokens: 1}}
	if _, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, answer, g.now); !errors.Is(err, ErrNotEntered) {
		t.Errorf("answering before joining = %v, want ErrNotEntered", err)
	}
	if got, err := p.RequestNostradamusEntry(ctx, hash, g.slug, g.now); err != nil || got != "requested" {
		t.Fatalf("RequestNostradamusEntry = %q, %v; want requested", got, err)
	}
	if _, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, answer, g.now); !errors.Is(err, ErrNotEntered) {
		t.Errorf("answering while requested = %v, want ErrNotEntered", err)
	}
	admin, err := g.admin.NostradamusGame(ctx, g.slug, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := admin.Participants[0]; got.Name != g.b.n("Bea") || got.Status != "requested" {
		t.Fatalf("admin's first participant = %+v, want Bea's request", got)
	}
	if err := g.admin.SetNostradamusStatus(ctx, g.slug, admin.Participants[0].ID, "accepted"); err != nil {
		t.Fatalf("SetNostradamusStatus: %v", err)
	}
	if n, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, answer, g.now); err != nil || n != 1 {
		t.Fatalf("SubmitNostradamusAnswers = %d, %v; want 1 saved", n, err)
	}
	mine, err := p.MyNostradamus(ctx, hash, g.slug, g.now)
	if err != nil {
		t.Fatalf("MyNostradamus: %v", err)
	}
	if got := mine.Answers[g.q]; mine.Status != "accepted" || !slices.Equal(got.Answer, []string{"Cy"}) || got.Tokens != 1 {
		t.Errorf("MyNostradamus = %+v, want accepted with Cy and a token", mine)
	}
	if err := g.admin.SetNostradamusOutcome(ctx, g.slug, g.q, []string{"Cy"}); err != nil {
		t.Fatal(err)
	}
	if err := g.admin.CloseNostradamusRound(ctx, g.slug, g.round, g.now.Add(25*time.Hour)); err != nil {
		t.Fatalf("CloseNostradamusRound: %v", err)
	}
	site := g.siteGame(t)
	if got, want := g.b.plain(strings.Join(standingLines(site.Standings), "\n")), `Bea "Bea" 14 R1=14`; got != want {
		t.Errorf("standings after closing = %q, want %q", got, want)
	}
	if got := site.Rounds[0].Questions[0]; !slices.Equal(got.Outcome, []string{"Cy"}) || len(got.Counts) != 1 || got.Counts[0] != (NostradamusCount{Value: "Cy", Answers: 1}) {
		t.Errorf("the closed question on the site = %+v, want its outcome and a poll of Cy 1", got)
	}
}

func TestNostradamusAnswersAreRefusedWhenTheyShouldBe(t *testing.T) {
	t.Parallel()
	t.Run("nostradamus answers are refused when they should be", func(t *testing.T) {
		g, p := nostradamusPlayers(t)
		ctx := context.Background()
		l := addSignedIn(t, p.pool, discordID(g.b.id("100000000000000001"), g.b.n("bea_d"), g.b.n("Bea")), g.b.n("token-1"))
		approved(t, g.admin, p, l, g.b.n("Bea"))
		hash := tokenHash(g.b.n("token-1"))
		if _, err := g.admin.AddNostradamusParticipant(ctx, g.slug, NostradamusEntrant{Entrant: BlitzEntrant{Name: g.b.n("Bea"), Zone: "UTC"}}); err != nil {
			t.Fatalf("adding Bea: %v", err)
		}
		draft, err := g.admin.AddNostradamusRound(ctx, g.slug, NostradamusRoundDraft{Label: "R2", Name: "Round 2", TokensMax: ptr(1), TokenPoints: 10})
		if err != nil {
			t.Fatal(err)
		}
		one := func(answer string, tokens int) []NostradamusGiven {
			return []NostradamusGiven{{Question: g.q, Answer: []string{answer}, Tokens: tokens}}
		}
		tests := []struct {
			name    string
			hash    []byte
			round   int64
			answers []NostradamusGiven
			at      time.Time
			want    error
		}{
			{"signed out", tokenHash(g.b.n("no-such-token")), g.round, one("Cy", 0), g.now, ErrNoSession},
			{"a draft round", hash, draft, one("Cy", 0), g.now, ErrRoundNotOpen},
			{"after the deadline", hash, g.round, one("Cy", 0), g.now.Add(24 * time.Hour), ErrPastDeadline},
			{"a name not among the choices", hash, g.round, one("Zed", 0), g.now, ErrBadNostradamus},
			{"a question of another round", hash, g.round, []NostradamusGiven{{Question: g.q + 100, Answer: []string{"Cy"}}}, g.now, ErrBadNostradamus},
			{"more tokens than the round's most", hash, g.round, one("Cy", 2), g.now, ErrBadNostradamus},
			{"one question answered twice", hash, g.round, []NostradamusGiven{{Question: g.q, Answer: []string{"Cy"}},
				{Question: g.q, Answer: []string{"Ann"}}}, g.now, ErrBadNostradamus},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, err := p.SubmitNostradamusAnswers(ctx, tt.hash, tt.round, tt.answers, tt.at); !errors.Is(err, tt.want) {
					t.Errorf("SubmitNostradamusAnswers = %v, want %v", err, tt.want)
				}
			})
		}
		mine, err := p.MyNostradamus(ctx, hash, g.slug, g.now)
		if err != nil {
			t.Fatal(err)
		}
		if len(mine.Answers) != 0 {
			t.Errorf("after only refused answers, MyNostradamus = %+v, want no answers", mine.Answers)
		}
	})

	t.Run("nostradamus a player stakes at least the rounds least", func(t *testing.T) {
		g, p := nostradamusPlayers(t)
		ctx := context.Background()
		hash := answerAs(t, g, p, "Cy")
		if _, err := g.pool.Exec(ctx, "UPDATE nostradamus_rounds SET tokens_min = 1 WHERE round_id = $1", g.round); err != nil {
			t.Fatal(err)
		}
		if _, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, []NostradamusGiven{{Question: g.q, Answer: []string{"Ann"}}}, g.now); !errors.Is(err, ErrFewTokens) {
			t.Errorf("answers staking no token where one is the least = %v, want ErrFewTokens", err)
		}
		mine, err := p.MyNostradamus(ctx, hash, g.slug, g.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := mine.Answers[g.q].Answer; !slices.Equal(got, []string{"Cy"}) {
			t.Errorf("after the refused answers, the answer kept = %q, want the one saved before (Cy)", got)
		}
		if _, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, []NostradamusGiven{{Question: g.q, Answer: []string{"Ann"}, Tokens: 1}}, g.now); err != nil {
			t.Errorf("answers staking the least = %v, want saved", err)
		}
	})
}

// answerAs signs player Bea in on a game with round R1 open, accepted, and saves her answer; it returns her session.
func answerAs(t *testing.T, g predictionGame, p *PlayerStore, answer string) []byte {
	t.Helper()
	ctx := context.Background()
	l := addSignedIn(t, p.pool, discordID(g.b.id("100000000000000001"), g.b.n("bea_d"), g.b.n("Bea")), g.b.n("token-1"))
	approved(t, g.admin, p, l, g.b.n("Bea"))
	hash := tokenHash(g.b.n("token-1"))
	if _, err := p.RequestNostradamusEntry(ctx, hash, g.slug, g.now); err != nil {
		t.Fatal(err)
	}
	admin, err := g.admin.NostradamusGame(ctx, g.slug, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.admin.SetNostradamusStatus(ctx, g.slug, admin.Participants[0].ID, "accepted"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SubmitNostradamusAnswers(ctx, hash, g.round, []NostradamusGiven{{Question: g.q, Answer: []string{answer}}}, g.now); err != nil {
		t.Fatalf("answering: %v", err)
	}
	return hash
}

func TestNostradamusUnpublishingKeepsTheAnswersThatStillFit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change NostradamusQuestion
		kept   bool
	}{
		{"a question reworded", NostradamusQuestion{Label: "Win", Prompt: "Who will win it all?", Kind: "pick", Points: 5,
			Choices: []NostradamusChoice{{Label: "Ann"}, {Label: "Cy"}}}, true},
		{"its choices changed", NostradamusQuestion{Label: "Win", Kind: "pick", Points: 4,
			Choices: []NostradamusChoice{{Label: "Ann"}, {Label: "Cy"}, {Label: "Dee"}}}, false},
		{"its kind changed", NostradamusQuestion{Label: "Win", Kind: "set", Picks: 2, Points: 4,
			Choices: []NostradamusChoice{{Label: "Ann"}, {Label: "Cy"}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, p := nostradamusPlayers(t)
			ctx := context.Background()
			hash := answerAs(t, g, p, "Cy")
			if err := g.admin.UnpublishNostradamusRound(ctx, g.slug, g.round); err != nil {
				t.Fatalf("UnpublishNostradamusRound: %v", err)
			}
			if _, err := NewRatingsReader(asReader(t, g.pool)).NostradamusGame(ctx, g.slug, g.now); !errors.Is(err, ErrNoNostradamus) {
				t.Errorf("the site's game after unpublishing its only round = %v, want ErrNoNostradamus", err)
			}
			if err := g.admin.SetNostradamusQuestion(ctx, g.slug, g.q, tt.change); err != nil {
				t.Fatalf("SetNostradamusQuestion: %v", err)
			}
			g.publish(t)
			mine, err := p.MyNostradamus(ctx, hash, g.slug, g.now)
			if err != nil {
				t.Fatal(err)
			}
			if _, kept := mine.Answers[g.q]; kept != tt.kept {
				t.Errorf("after %s, the answer kept = %t, want %t", tt.name, kept, tt.kept)
			}
		})
	}
}

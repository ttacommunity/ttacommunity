//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// reportsAt is when the tests' players report, inside the sessions signedIn starts.
var reportsAt = signInAt.Add(time.Hour)

// reportsFixture is round one of blitzRoundOne (Ann v Bob, Cy v Dee, published), with Ann and Bob signed in as
// "ann" and "bob" and linked to their members, and a player store on the player login.
func reportsFixture(t *testing.T) (*AdminStore, *PlayerStore, *RatingsReader, []int64, []int64, built) {
	t.Helper()
	a, reader, ids, matches, b := blitzRoundOne(t)
	p := NewPlayerStore(asPlayerLogin(t, a.pool.(*pgxpool.Pool)))
	for _, s := range []struct{ subject, name string }{{b.id("100000000000000001"), b.n("Ann")}, {b.id("100000000000000002"), b.n("Bob")}} {
		token := strings.ToLower(s.name)
		approved(t, a, p, signedIn(t, p, discordID(s.subject, token, s.name), token), s.name)
	}
	return a, p, reader, ids, matches, b
}

// reported is a game a player reports: a share code, a 50–40 finish.
func reported(code string) BlitzGame {
	return BlitzGame{ShareCode: code, A: finished(50, 1), B: finished(40, 2), Finished: finishedAt}
}

// matchNow reads match id of the edition as the site sees it.
func matchNow(t *testing.T, b built, reader *RatingsReader, id int64) BlitzMatch {
	t.Helper()
	ed, err := reader.BlitzEdition(context.Background(), b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	return matchOf(t, ed, id)
}

// reportLine writes where a match's report stands as "<report> by=<entrant> flag=<reason>", "-" for none, naming
// the entrants of ids as blitzWithEntrants does.
func reportLine(m BlitzMatch, ids []int64) string {
	by := "-"
	for i, id := range ids {
		if m.ReportedBy != nil && *m.ReportedBy == id {
			by = []string{"Ann", "Bob", "Cy", "Dee"}[i]
		}
	}
	report := m.Report
	if report == "" {
		report = "-"
	}
	return report + " by=" + by + " flag=" + m.FlagReason
}

func TestAPlayersReportCountsAtOnceAndTheyMayCorrectIt(t *testing.T) {
	a, p, reader, ids, matches, b := reportsFixture(t)
	ctx := context.Background()
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame: %v", err)
	}
	m := matchNow(t, b, reader, matches[0])
	if got, want := resultLine(m), "a game="+b.code("REP-1")+" 50/finished 40/finished on 2026-10-15T03:30:00Z"; got != want {
		t.Errorf("the reported result = %q, want %q", got, want)
	}
	if m.Report != "reported" || m.ReportedBy == nil || *m.ReportedBy != ids[0] {
		t.Errorf("the report = %q by %v, want reported by Ann's entry %d", m.Report, m.ReportedBy, ids[0])
	}
	first := *m.GameID

	corrected := BlitzGame{ShareCode: b.code("REP-2"), A: finished(40, 1), B: finished(55, 2), Finished: finishedAt}
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, corrected, reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame(a correction): %v", err)
	}
	m = matchNow(t, b, reader, matches[0])
	if got, want := resultLine(m), "b game="+b.code("REP-2")+" 40/finished 55/finished on 2026-10-15T03:30:00Z"; got != want {
		t.Errorf("the corrected result = %q, want %q", got, want)
	}
	if *m.GameID != first {
		t.Errorf("the correction's game = %d, want the same game %d", *m.GameID, first)
	}
	var source string
	if err := a.pool.QueryRow(ctx, "SELECT b.source FROM games g JOIN import_batches b USING (batch_id) WHERE g.game_id = $1", first).Scan(&source); err != nil || source != "player" {
		t.Errorf("the reported game's source = %q, %v; want player", source, err)
	}
}

func TestTheOpponentConfirmsOrFlagsAReport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		answer func(p *PlayerStore, match int64, b built) error
		want   string
	}{
		{"confirmed", func(p *PlayerStore, match int64, b built) error {
			return p.ConfirmBlitzResult(context.Background(), tokenHash(b.n("bob")), b.slug, "2026", match, 1, reportsAt)
		}, "confirmed by=Ann flag="},
		{"flagged", func(p *PlayerStore, match int64, b built) error {
			return p.FlagBlitzResult(context.Background(), tokenHash(b.n("bob")), b.slug, "2026", match, 1, "  I won on culture  ", reportsAt)
		}, "flagged by=Ann flag=I won on culture"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, p, reader, ids, matches, b := reportsFixture(t)
			if err := p.ReportBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
				t.Fatalf("ReportBlitzGame: %v", err)
			}
			if err := tt.answer(p, matches[0], b); err != nil {
				t.Fatalf("answering: %v", err)
			}
			if got := reportLine(matchNow(t, b, reader, matches[0]), ids); got != tt.want {
				t.Errorf("the report = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportsAreRefused(t *testing.T) {
	t.Parallel()
	t.Run("reports are refused", func(t *testing.T) {
		annReports := func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built) {
			if err := p.ReportBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
				t.Fatalf("ReportBlitzGame(Ann): %v", err)
			}
		}
		tests := []struct {
			name    string
			token   string
			edition string
			match   int // index into the round's matches; -1 for one that does not exist
			game    BlitzGame
			before  func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built)
			want    error
		}{
			{name: "signed out", token: "nobody", want: ErrNoSession},
			{name: "not linked", token: "cy", before: func(t *testing.T, a *AdminStore, p *PlayerStore, _ []int64, b built) {
				signedIn(t, p, discordID(b.id("100000000000000009"), b.n("cy"), b.n("Cy")), b.n("cy"))
			}, want: ErrNotLinked},
			{name: "banned", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, _ []int64, b built) {
				if _, err := a.pool.Exec(context.Background(), "UPDATE members SET banned = true, banned_at = now(), ban_reason = 'cheating' WHERE tta_name = $1", b.n("Ann")); err != nil {
					t.Fatalf("banning Ann: %v", err)
				}
			}, want: ErrMemberBanned},
			{name: "another edition", edition: "2025", want: ErrNoBlitzEdition},
			{name: "no such match", match: -1, want: ErrNoBlitzMatch},
			{name: "someone else's match", match: 1, want: ErrNotYourMatch},
			{name: "finished after now", game: BlitzGame{ShareCode: "X", A: finished(50, 1), B: finished(40, 2), Finished: reportsAt.Add(time.Minute)}, want: ErrBlitzFinishedAhead},
			{name: "the next round is paired", before: func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built) {
				for _, m := range matches {
					if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", m, "a", "ruled"); err != nil {
						t.Fatalf("RecordBlitzRuling: %v", err)
					}
				}
				if _, err := a.AddBlitzRound(context.Background(), b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 8}); err != nil {
					t.Fatalf("AddBlitzRound(2): %v", err)
				}
			}, want: ErrBlitzRoundClosed},
			{name: "the opponent's report", token: "bob", before: annReports, want: ErrBlitzResultLocked},
			{name: "an organiser's game", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, matches []int64, b built) {
				if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, reported(b.code("ORG"))); err != nil {
					t.Fatalf("RecordBlitzGame: %v", err)
				}
			}, want: ErrBlitzResultLocked},
			{name: "an organiser's ruling", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, matches []int64, b built) {
				if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", matches[0], "b", "ruled"); err != nil {
					t.Fatalf("RecordBlitzRuling: %v", err)
				}
			}, want: ErrBlitzResultLocked},
			{name: "confirmed", before: func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built) {
				annReports(t, a, p, matches, b)
				if err := p.ConfirmBlitzResult(context.Background(), tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, reportsAt); err != nil {
					t.Fatalf("ConfirmBlitzResult: %v", err)
				}
			}, want: ErrBlitzResultLocked},
			{name: "flagged", before: func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built) {
				annReports(t, a, p, matches, b)
				if err := p.FlagBlitzResult(context.Background(), tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, "wrong", reportsAt); err != nil {
					t.Fatalf("FlagBlitzResult: %v", err)
				}
			}, want: ErrBlitzResultLocked},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, p, reader, _, matches, b := reportsFixture(t)
				if tt.before != nil {
					tt.before(t, a, p, matches, b)
				}
				token, edition, match, game := b.n("ann"), "2026", int64(-1), reported(b.code("REP-9"))
				if b.n(tt.token) != "" {
					token = b.n(tt.token)
				}
				if tt.edition != "" {
					edition = tt.edition
				}
				if tt.match >= 0 {
					match = matches[tt.match]
				}
				if !tt.game.Finished.IsZero() {
					game = tt.game
				}
				before := ""
				if tt.match >= 0 {
					before = resultLine(matchNow(t, b, reader, match))
				}
				if err := p.ReportBlitzGame(context.Background(), tokenHash(token), b.slug, edition, match, 1, game, reportsAt); !errors.Is(err, tt.want) {
					t.Errorf("ReportBlitzGame = %v, want %v", err, tt.want)
				}
				if tt.match >= 0 {
					if after := resultLine(matchNow(t, b, reader, match)); after != before {
						t.Errorf("the match after a refused report = %q, want it unchanged as %q", after, before)
					}
				}
			})
		}
		t.Run("a share code on another game", func(t *testing.T) {
			a, p, _, _, matches, b := reportsFixture(t)
			if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[1], 1, reported(b.code("TAKEN"))); err != nil {
				t.Fatalf("RecordBlitzGame(Cy v Dee): %v", err)
			}
			for _, code := range []string{"TAKEN", "taken"} {
				var taken *BlitzShareCodeError
				if err := p.ReportBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code(code)), reportsAt); !errors.As(err, &taken) {
					t.Errorf("ReportBlitzGame(%q) = %v, want a *BlitzShareCodeError", code, err)
				}
			}
		})
	})

	t.Run("a player may report a game finished this minute", func(t *testing.T) {
		_, p, _, _, matches, b := reportsFixture(t)
		game := BlitzGame{ShareCode: b.code("NOW"), A: finished(50, 1), B: finished(40, 2), Finished: reportsAt.Truncate(time.Minute)}
		if err := p.ReportBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, game, reportsAt.Add(59*time.Second)); err != nil {
			t.Errorf("ReportBlitzGame finished this minute = %v, want nil", err)
		}
	})
}

func TestAnswersAreRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		token  string
		reason string // "" confirms; anything else flags
		report bool   // Ann reports first
		want   error
	}{
		{name: "nothing reported", token: "bob", want: ErrBlitzResultLocked},
		{name: "the reporter confirms their own", token: "ann", report: true, want: ErrBlitzResultLocked},
		{name: "the reporter flags their own", token: "ann", reason: "wrong", report: true, want: ErrBlitzResultLocked},
		{name: "a flag over 500 characters", token: "bob", reason: strings.Repeat("x", 501), report: true, want: ErrBadBlitzFlag},
		{name: "signed out", token: "nobody", report: true, want: ErrNoSession},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, p, reader, _, matches, b := reportsFixture(t)
			ctx := context.Background()
			if tt.report {
				if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
					t.Fatalf("ReportBlitzGame: %v", err)
				}
			}
			var err error
			if tt.reason == "" {
				err = p.ConfirmBlitzResult(ctx, tokenHash(b.n(tt.token)), b.slug, "2026", matches[0], 1, reportsAt)
			} else {
				err = p.FlagBlitzResult(ctx, tokenHash(b.n(tt.token)), b.slug, "2026", matches[0], 1, tt.reason, reportsAt)
			}
			if !errors.Is(err, tt.want) {
				t.Errorf("answering = %v, want %v", err, tt.want)
			}
			if got := matchNow(t, b, reader, matches[0]).Report; got != map[bool]string{true: "reported", false: ""}[tt.report] {
				t.Errorf("the report after a refused answer = %q, want it unchanged", got)
			}
		})
	}
}

func TestAnOrganiserResolvesAFlagAndItStaysLocked(t *testing.T) {
	t.Parallel()
	t.Run("an organiser resolves a flag and it stays locked", func(t *testing.T) {
		tests := []struct {
			name    string
			resolve func(a *AdminStore, match int64, b built) error
			result  string
		}{
			{"corrected", func(a *AdminStore, match int64, b built) error {
				return a.RecordBlitzGame(context.Background(), b.slug, "2026", match, 1, BlitzGame{ShareCode: b.code("REP-1"), A: finished(30, 1), B: finished(60, 2), Finished: finishedAt})
			}, "b"},
			{"ruled", func(a *AdminStore, match int64, b built) error {
				return a.RecordBlitzRuling(context.Background(), b.slug, "2026", match, "draw", "both right")
			}, "draw"},
			{"kept as reported", func(a *AdminStore, match int64, b built) error {
				return a.KeepBlitzReport(context.Background(), b.slug, "2026", match, 1)
			}, "a"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, p, reader, _, matches, b := reportsFixture(t)
				ctx := context.Background()
				if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
					t.Fatalf("ReportBlitzGame: %v", err)
				}
				if err := p.FlagBlitzResult(ctx, tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, "wrong", reportsAt); err != nil {
					t.Fatalf("FlagBlitzResult: %v", err)
				}
				if err := tt.resolve(a, matches[0], b); err != nil {
					t.Fatalf("resolving: %v", err)
				}
				m := matchNow(t, b, reader, matches[0])
				if m.Result != tt.result || m.Report != "resolved" || m.FlagReason != "wrong" {
					t.Errorf("after resolving = %s %q flag=%q, want %s resolved flag=wrong", m.Result, m.Report, m.FlagReason, tt.result)
				}
				if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); !errors.Is(err, ErrBlitzResultLocked) {
					t.Errorf("reporting a resolved result = %v, want ErrBlitzResultLocked", err)
				}
			})
		}
	})

	t.Run("an organisers game over a report resolves it", func(t *testing.T) {
		a, p, reader, _, matches, b := reportsFixture(t)
		ctx := context.Background()
		if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
			t.Fatalf("ReportBlitzGame: %v", err)
		}
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, reported(b.code("REP-1"))); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		if m := matchNow(t, b, reader, matches[0]); m.Report != "resolved" || m.FlagReason != "" {
			t.Errorf("an organiser's game over a report = %q flag=%q, want resolved with no flag", m.Report, m.FlagReason)
		}
	})

	t.Run("only a flagged report is kept", func(t *testing.T) {
		a, p, _, _, matches, b := reportsFixture(t)
		ctx := context.Background()
		if err := a.KeepBlitzReport(ctx, b.slug, "2026", matches[0], 1); !errors.Is(err, ErrBlitzNotFlagged) {
			t.Errorf("keeping an unreported match = %v, want ErrBlitzNotFlagged", err)
		}
		if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
			t.Fatalf("ReportBlitzGame: %v", err)
		}
		if err := a.KeepBlitzReport(ctx, b.slug, "2026", matches[0], 1); !errors.Is(err, ErrBlitzNotFlagged) {
			t.Errorf("keeping an unflagged report = %v, want ErrBlitzNotFlagged", err)
		}
	})
}

func TestADrawnKnockoutReportSendsTheHigherSeedThrough(t *testing.T) {
	a, p, reader, ids, matches, b := reportsFixture(t)
	ctx := context.Background()
	if err := a.SetBlitzFormat(ctx, b.slug, "2026", BlitzFormat{SwissRounds: 1, KnockoutSize: 2}); err != nil {
		t.Fatalf("SetBlitzFormat: %v", err)
	}
	for _, m := range matches {
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m, "a", "ruled"); err != nil {
			t.Fatalf("RecordBlitzRuling(swiss): %v", err)
		}
	}
	final, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 2,
		Matches: []BlitzMatch{{A: ids[1], B: &ids[0], Slot: new(0), SeedA: new(2), SeedB: new(1)}}})
	if err != nil {
		t.Fatalf("AddBlitzRound(final): %v", err)
	}
	if err := a.PublishBlitzRound(ctx, b.slug, "2026", final.ID); err != nil {
		t.Fatalf("PublishBlitzRound(final): %v", err)
	}
	drawn := BlitzGame{ShareCode: b.code("KO-1"), A: finished(90, 1), B: finished(90, 2), Finished: finishedAt}
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("bob")), b.slug, "2026", final.Matches[0].ID, 1, drawn, reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame(final): %v", err)
	}
	if got := matchNow(t, b, reader, final.Matches[0].ID).Result; got != "b" {
		t.Errorf("a drawn final's result = %q, want b (Ann, seeded 1st)", got)
	}
}

func TestPlayersReportsAreAudited(t *testing.T) {
	a, p, _, _, matches, b := reportsFixture(t)
	ctx := context.Background()
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame: %v", err)
	}
	if err := p.FlagBlitzResult(ctx, tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, "wrong", reportsAt); err != nil {
		t.Fatalf("FlagBlitzResult: %v", err)
	}
	rows, err := a.pool.Query(ctx, "SELECT action || ' ' || target || ' ' || (detail ? 'account')::text FROM admin_audit WHERE action LIKE 'blitz.match.%' AND target = $1 ORDER BY audit_id", strconv.FormatInt(matches[0], 10))
	if err != nil {
		t.Fatalf("reading the audit: %v", err)
	}
	var got []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("reading the audit: %v", err)
		}
		got = append(got, strings.Replace(line, " "+strconv.FormatInt(matches[0], 10)+" ", " M ", 1))
	}
	if want := "blitz.match.report M true,blitz.match.flag M true"; strings.Join(got, ",") != want {
		t.Errorf("the audit = %q, want %q", strings.Join(got, ","), want)
	}
}

// linkedToCGE links the member named name to a new CGE account cgeUser, with the player of that name, as the
// extract load and an admin's link would; the admin login cannot add accounts.
func linkedToCGE(t *testing.T, a *AdminStore, name string, cgeUser int64) {
	t.Helper()
	ctx := context.Background()
	cfg := a.pool.(*pgxpool.Pool).Config().Copy()
	cfg.AfterConnect = nil
	owner, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the owner's pool: %v", err)
	}
	defer owner.Close()
	if _, err := owner.Exec(ctx, "INSERT INTO players (name) SELECT $1 WHERE NOT EXISTS (SELECT FROM players WHERE name = $1)", name); err != nil {
		t.Fatalf("adding player %s: %v", name, err)
	}
	if _, err := owner.Exec(ctx, `
		WITH acc AS (INSERT INTO player_accounts (cge_user, player_id, name) SELECT $2, player_id, $1 FROM players WHERE name = $1 RETURNING cge_user, player_id)
		UPDATE members m SET cge_user = acc.cge_user, player_id = acc.player_id FROM acc WHERE m.tta_name = $1`, name, cgeUser); err != nil {
		t.Fatalf("linking %s to CGE account %d: %v", name, cgeUser, err)
	}
}

// blitzRecordings are the two ways a blitz game reaches the ratings: an organiser records it, or Ann reports it.
var blitzRecordings = []struct {
	name   string
	record func(a *AdminStore, p *PlayerStore, b built, match int64, g BlitzGame) error
}{
	{"recorded by an organiser", func(a *AdminStore, _ *PlayerStore, b built, match int64, g BlitzGame) error {
		return a.RecordBlitzGame(context.Background(), b.slug, "2026", match, 1, g)
	}},
	{"reported by a player", func(_ *AdminStore, p *PlayerStore, b built, match int64, g BlitzGame) error {
		return p.ReportBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", match, 1, g, reportsAt)
	}},
}

// linkedToPlayer links the member named member to a new player named player, as a member who renamed on CGE is.
func linkedToPlayer(t *testing.T, a *AdminStore, member, player string) {
	t.Helper()
	ctx := context.Background()
	cfg := a.pool.(*pgxpool.Pool).Config().Copy()
	cfg.AfterConnect = nil
	owner, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the owner's pool: %v", err)
	}
	defer owner.Close()
	if _, err := owner.Exec(ctx, `
		WITH p AS (INSERT INTO players (name) VALUES ($2) RETURNING player_id)
		UPDATE members m SET player_id = p.player_id FROM p WHERE m.tta_name = $1`, member, player); err != nil {
		t.Fatalf("linking %s to player %s: %v", member, player, err)
	}
}

func TestABlitzGameSeatsEachSidesMembersPlayer(t *testing.T) {
	t.Parallel()
	t.Run("a blitz game seats each sides members player", func(t *testing.T) {
		for _, tt := range blitzRecordings {
			t.Run(tt.name, func(t *testing.T) {
				a, p, reader, _, matches, b := reportsFixture(t)
				linkedToPlayer(t, a, b.n("Ann"), b.n("Annabel"))
				if err := tt.record(a, p, b, matches[0], reported(b.code("CGE-1"))); err != nil {
					t.Fatalf("recording the game: %v", err)
				}
				var got []string
				if err := a.pool.QueryRow(context.Background(), `SELECT array_agg(p.name ORDER BY s.seat) FROM seats s JOIN players p USING (player_id)
					WHERE s.game_id = $1`, matchNow(t, b, reader, matches[0]).GameID).Scan(&got); err != nil {
					t.Fatalf("reading the seats: %v", err)
				}
				if want := []string{b.n("Annabel"), b.n("Bob")}; !slices.Equal(got, want) {
					t.Errorf("the seats' players = %q, want %q: Ann's member plays as Annabel", got, want)
				}
			})
		}
	})

	t.Run("a blitz games seats carry their players CGE account", func(t *testing.T) {
		for _, tt := range blitzRecordings {
			t.Run(tt.name, func(t *testing.T) {
				a, p, reader, _, matches, b := reportsFixture(t)
				seats := func() string {
					t.Helper()
					var got []string
					m := matchNow(t, b, reader, matches[0])
					if err := a.pool.QueryRow(context.Background(), `SELECT array_agg(p.name || '=' || coalesce(s.cge_user::text, '-') ORDER BY s.seat)
						FROM seats s JOIN players p USING (player_id) WHERE s.game_id = $1`, m.GameID).Scan(&got); err != nil {
						t.Fatalf("reading the seats: %v", err)
					}
					return strings.Join(got, " ")
				}
				ann, bob := cgeUser(), cgeUser()
				linkedToCGE(t, a, b.n("Ann"), ann)
				if err := tt.record(a, p, b, matches[0], reported(b.code("CGE-1"))); err != nil {
					t.Fatalf("recording the game: %v", err)
				}
				if got, want := seats(), fmt.Sprintf("%s=%d %s=-", b.n("Ann"), ann, b.n("Bob")); got != want {
					t.Errorf("the new game's seats = %q, want %q", got, want)
				}
				linkedToCGE(t, a, b.n("Bob"), bob)
				if err := tt.record(a, p, b, matches[0], reported(b.code("CGE-2"))); err != nil {
					t.Fatalf("correcting the game: %v", err)
				}
				if got, want := seats(), fmt.Sprintf("%s=%d %s=%d", b.n("Ann"), ann, b.n("Bob"), bob); got != want {
					t.Errorf("the corrected game's seats = %q, want %q", got, want)
				}
			})
		}
	})
}

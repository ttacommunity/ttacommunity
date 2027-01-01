//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// signUpAt is when the tests' players sign up, inside the sessions signedIn starts.
var signUpAt = signInAt.Add(time.Hour)

// signUpsFixture is blitzWithEntrants (Ann, Bob, Cy and Dee in us_open 2026, shown) with Eve signed in as "eve"
// and linked to her member, Uma signed in by Discord as "uma" and not linked, both accounts also signing in with CGE,
// and a player store on the player login.
func signUpsFixture(t *testing.T) (*AdminStore, *PlayerStore, *RatingsReader, []int64, built) {
	t.Helper()
	a, reader, ids, b := blitzWithEntrants(t)
	p := NewPlayerStore(asPlayerLogin(t, a.pool.(*pgxpool.Pool)))
	approved(t, a, p, addSignedIn(t, p.pool, discordID(b.id("100000000000000005"), b.n("eve"), b.n("Eve")), b.n("eve")), b.n("Eve"))
	uma := addSignedIn(t, p.pool, discordID(b.id("100000000000000006"), b.n("uma"), b.n("Uma")), b.n("uma"))
	signsInWithCGE(t, db(t), b.n("Eve"))
	accountSignsInWithCGE(t, db(t), uma.ID, b.n("Uma"))
	return a, p, reader, ids, b
}

// openSignUps opens us_open 2026's sign-ups at signInAt, closing at closes (nil for no closing time).
func openSignUps(t *testing.T, b built, a *AdminStore, closes *time.Time) {
	t.Helper()
	if err := a.SetSignUps(context.Background(), b.slug, "2026", SignUps{Open: true, ClosesAt: closes}, signInAt); err != nil {
		t.Fatalf("SetSignUps(open): %v", err)
	}
}

// pairRoundOne pairs us_open 2026's round 1: Ann v Bob, Cy v Dee.
func pairRoundOne(t *testing.T, b built, a *AdminStore, ids []int64) {
	t.Helper()
	if _, err := a.AddBlitzRound(context.Background(), b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 7,
		Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}}}); err != nil {
		t.Fatalf("AddBlitzRound: %v", err)
	}
}

// entered says whether name is an entrant of us_open 2026 as the site reads it.
func entered(t *testing.T, b built, reader *RatingsReader, name string) bool {
	t.Helper()
	ed, err := reader.BlitzEdition(context.Background(), b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	for _, e := range ed.Entrants {
		if e.Name == name {
			return true
		}
	}
	return false
}

func TestAPlayerCannotSignUpOrWithdrawWhenTheyShouldNot(t *testing.T) {
	t.Parallel()
	closes := signInAt.Add(30 * time.Minute)
	tests := []struct {
		name  string
		token string
		setUp func(t *testing.T, a *AdminStore, ids []int64, b built)
		want  error
	}{
		{"sign-ups never opened", "eve", func(*testing.T, *AdminStore, []int64, built) {}, ErrSignUpsClosed},
		{"sign-ups closed by admin", "eve", func(t *testing.T, a *AdminStore, _ []int64, b built) {
			openSignUps(t, b, a, nil)
			if err := a.SetSignUps(context.Background(), b.slug, "2026", SignUps{}, signInAt); err != nil {
				t.Fatalf("SetSignUps(closed): %v", err)
			}
		}, ErrSignUpsClosed},
		{"past the closing time", "eve", func(t *testing.T, a *AdminStore, _ []int64, b built) { openSignUps(t, b, a, &closes) }, ErrSignUpsClosed},
		{"round 1 paired", "eve", func(t *testing.T, a *AdminStore, ids []int64, b built) {
			openSignUps(t, b, a, nil)
			pairRoundOne(t, b, a, ids)
		}, ErrSignUpsClosed},
		{"the edition hidden", "eve", func(t *testing.T, a *AdminStore, _ []int64, b built) {
			openSignUps(t, b, a, nil)
			hidden := false
			if err := a.SetTournament(context.Background(), b.slug, TournamentSettings{Visible: &hidden}); err != nil {
				t.Fatalf("SetTournament(hidden): %v", err)
			}
		}, ErrNoBlitzEdition},
		{"not signed in", "nobody", func(t *testing.T, a *AdminStore, _ []int64, b built) { openSignUps(t, b, a, nil) }, ErrNoSession},
		{"banned", "eve", func(t *testing.T, a *AdminStore, _ []int64, b built) {
			openSignUps(t, b, a, nil)
			if _, err := a.pool.Exec(context.Background(), "UPDATE members SET banned = true, banned_at = $1 WHERE tta_name = $2", signInAt, b.n("Eve")); err != nil {
				t.Fatalf("banning Eve: %v", err)
			}
		}, ErrMemberBanned},
	}
	for _, tt := range tests {
		for _, action := range []string{"sign up", "withdraw"} {
			t.Run(tt.name+", "+action, func(t *testing.T) {
				a, p, reader, ids, b := signUpsFixture(t)
				ctx := context.Background()
				if action == "withdraw" {
					enterBlitz(t, a.pool, b.slug, "2026", b.n("Eve"))
				}
				tt.setUp(t, a, ids, b)
				var err error
				if action == "withdraw" {
					err = p.WithdrawSignUp(ctx, tokenHash(b.n(tt.token)), b.slug, "2026", signUpAt)
				} else {
					_, err = p.SignUp(ctx, tokenHash(b.n(tt.token)), b.slug, "2026", "", signUpAt)
				}
				if !errors.Is(err, tt.want) {
					t.Errorf("%s = %v, want %v", action, err, tt.want)
				}
				if errors.Is(tt.want, ErrNoBlitzEdition) {
					return
				}
				if got, want := entered(t, b, reader, b.n("Eve")), action == "withdraw"; got != want {
					t.Errorf("Eve entered = %v, want %v as before", got, want)
				}
			})
		}
	}
}

// usOpen2026 is us_open 2026's tournament id.
func usOpen2026(t *testing.T, b built, a *AdminStore) int64 {
	t.Helper()
	var id int64
	if err := a.pool.QueryRow(context.Background(), `
		SELECT t.tournament_id FROM tournaments t JOIN series s USING (series_id) WHERE s.slug = $1 AND t.label = '2026'`, b.slug).Scan(&id); err != nil {
		t.Fatalf("finding us_open 2026: %v", err)
	}
	return id
}

// holdTournament begins a transaction holding us_open 2026's row lock, as pairing a round and signing up take it.
func holdTournament(t *testing.T, b built, a *AdminStore) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("beginning: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT 1 FROM tournaments WHERE tournament_id = $1 FOR UPDATE", usOpen2026(t, b, a)); err != nil {
		t.Fatalf("locking us_open 2026: %v", err)
	}
	return tx
}

// waitsForALock says whether a session of this test's database comes to wait on a lock within five seconds.
func waitsForALock(t *testing.T, a *AdminStore) bool {
	t.Helper()
	for range 100 {
		var waiting bool
		if err := a.pool.QueryRow(context.Background(), `
			SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity s USING (pid)
			               WHERE NOT l.granted AND s.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatalf("reading the locks: %v", err)
		}
		if waiting {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func TestASignUpWaitsWhileRoundOneIsPairedAndIsThenRefused(t *testing.T) {
	t.Parallel()
	t.Run("a sign up waits while round one is paired and is then refused", func(t *testing.T) {
		a, p, reader, _, b := signUpsFixture(t)
		ctx := context.Background()
		openSignUps(t, b, a, nil)
		tx := holdTournament(t, b, a)
		if _, err := tx.Exec(ctx, "INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) VALUES ($1, 1, 'dutch', 'rating', 7)", usOpen2026(t, b, a)); err != nil {
			t.Fatalf("adding round 1: %v", err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt)
			done <- err
		}()
		if !waitsForALock(t, a) {
			t.Fatalf("signing up did not wait for round 1 being paired")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("committing round 1: %v", err)
		}
		if err := <-done; !errors.Is(err, ErrSignUpsClosed) {
			t.Errorf("SignUp once round 1 is paired = %v, want %v", err, ErrSignUpsClosed)
		}
		if entered(t, b, reader, b.n("Eve")) {
			t.Errorf("Eve is entered after round 1 was paired, want not")
		}
	})

	t.Run("pairing round one waits for a sign up", func(t *testing.T) {
		a, _, _, ids, b := signUpsFixture(t)
		ctx := context.Background()
		openSignUps(t, b, a, nil)
		tx := holdTournament(t, b, a)
		done := make(chan error, 1)
		go func() {
			_, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 7,
				Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}}})
			done <- err
		}()
		if !waitsForALock(t, a) {
			t.Fatalf("pairing round 1 did not wait for the sign-up holding the tournament")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("ending the sign-up: %v", err)
		}
		if err := <-done; err != nil {
			t.Errorf("AddBlitzRound after the sign-up = %v, want nil", err)
		}
	})
}

func TestAcceptingASignUpEntersItOnlyOnceItsAccountIsLinked(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		link bool
		want error
	}{
		{"an account not linked yet: refused, still waiting", false, ErrSignUpUnlinked},
		{"an account linked since it signed up: entered", true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, reader, _, b := signUpsFixture(t)
			ctx := context.Background()
			openSignUps(t, b, a, nil)
			if got, err := p.SignUp(ctx, tokenHash(b.n("uma")), b.slug, "2026", b.n("Uma"), signUpAt); err != nil || got != "pending" {
				t.Fatalf("SignUp(Uma, unlinked) = %q, %v; want pending", got, err)
			}
			pending, err := a.PendingSignUps(ctx, b.slug, "2026")
			if err != nil || len(pending) != 1 {
				t.Fatalf("PendingSignUps = %+v, %v; want Uma's", pending, err)
			}
			if tt.link {
				uma, err := p.Session(ctx, tokenHash(b.n("uma")), signUpAt)
				if err != nil {
					t.Fatalf("Session(uma): %v", err)
				}
				approved(t, a, p, uma, b.n("Uma"))
			}
			if err := a.AcceptSignUp(ctx, b.slug, "2026", pending[0].ID, signUpAt); !errors.Is(err, tt.want) {
				t.Errorf("AcceptSignUp = %v, want %v", err, tt.want)
			}
			if got := entered(t, b, reader, b.n("Uma")); got != tt.link {
				t.Errorf("Uma entered = %v, want %v", got, tt.link)
			}
		})
	}
}

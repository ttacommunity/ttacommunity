// Tournament sign-ups: admin opens and closes a tournament's, with a closing time and a player limit, and a player
// with a CGE sign-in signs up or withdraws. A linked player is entered at once, or joins the waiting list once the
// limit is reached; an unlinked one's sign-up waits until the account is linked or admin accepts it. Only blitz
// editions offer sign-ups so far.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SignUps is a tournament's sign-ups: Open is admin's switch, ClosesAt the closing time and Limit the most players
// entered (nil for none). Read only: State, where they stand now (sign_ups_state: "entering", "waiting" while the
// waiting list takes players, or "closed"); Taking, whether that is entering; Waiting, how many wait for an account
// to be linked; WaitingList, how many are on the waiting list; and CGE, whether the edition is linked to a CGE
// tournament, whose first stage's players are its players.
type SignUps struct {
	Open        bool
	ClosesAt    *time.Time
	Limit       *int
	State       string
	Taking      bool
	Waiting     int
	WaitingList int
	CGE         bool
}

// WaitingPlayer is a member on an edition's waiting list, in the order they joined it: whether they sign in with CGE
// still, as entering needs.
type WaitingPlayer struct {
	MemberID int64
	Name     string
	JoinedAt time.Time
	CGE      bool
}

// PendingSignUp is a sign-up waiting for its account to be linked: the account, the TTA username it gave, when, and
// the member the account is linked to by now ("" while it is not).
type PendingSignUp struct {
	ID, Account int64
	Name        string
	SignedUpAt  time.Time
	Linked      string
}

// ErrSignUpsClosed means the tournament does not take entries now.
var ErrSignUpsClosed = errors.New("sign-ups are closed")

// ErrWithdrawPaired refuses an entrant withdrawing once round 1 is paired: an organiser takes them out.
var ErrWithdrawPaired = errors.New("round 1 is paired: ask the organisers to take you out")

// ErrSignUpsNotOffered means sign-ups for a tournament that does not offer them: only blitz editions do.
var ErrSignUpsNotOffered = errors.New("only blitz editions take sign-ups")

// ErrSignUpsHidden means opening the sign-ups of a tournament the site does not show.
var ErrSignUpsHidden = errors.New("show the tournament on the site before opening its sign-ups")

// ErrSignUpsStarted means opening the sign-ups of an edition with a round paired.
var ErrSignUpsStarted = errors.New("sign-ups cannot open once round 1 is paired")

// ErrBadSignUps means a closing time that is not after now.
var ErrBadSignUps = errors.New("the closing time must be in the future")

// ErrSignUpNameNeeded means an unlinked player signing up without their TTA username, or with one over 100
// characters.
var ErrSignUpNameNeeded = errors.New("give your TTA username, of at most 100 characters")

// ErrBadSignUpsLimit means a limit outside 2 to 1000 players.
var ErrBadSignUpsLimit = errors.New("a player limit is 2 to 1000 players")

// ErrSignUpsLimitBelow means a limit below the players already entered.
var ErrSignUpsLimitBelow = errors.New("the limit cannot be below the players already entered")

// ErrNoCGESignIn means entering a player whose account does not sign in with CGE: their games are made on CGE.
var ErrNoCGESignIn = errors.New("connect your CGE account on your account page first: games are made on CGE for your CGE login")

// ErrNotWaiting means a member who is not on the edition's waiting list.
var ErrNotWaiting = errors.New("that player is not on the waiting list")

// ErrSwapsClosed means swapping a waiting player in outside the time for it: once round 1 is paired, before round 2
// is, and until three days before round 1's deadline.
var ErrSwapsClosed = errors.New("waiting players are swapped in once round 1 is paired, until three days before its deadline or until round 2 is paired")

// ErrNoSignUp means no pending sign-up of the tournament has that id.
var ErrNoSignUp = errors.New("no such sign-up")

// ErrSignUpUnlinked means a sign-up's account is not linked to a member yet: it signs in with CGE, or an admin links it.
var ErrSignUpUnlinked = errors.New("the account is not linked to a member yet")

// signUpError maps a sign-up function's answer to its error: nil for a success, an error for one it does not know.
func signUpError(refusal string) error {
	switch refusal {
	case "signed-out":
		return ErrNoSession
	case "banned":
		return ErrMemberBanned
	case "no-edition":
		return ErrNoBlitzEdition
	case "closed":
		return ErrSignUpsClosed
	case "name-needed":
		return ErrSignUpNameNeeded
	case "no-cge":
		return ErrNoCGESignIn
	case "paired":
		return ErrWithdrawPaired
	case "entered", "waiting", "pending", "withdrawn", "cge-requested", "cge-invited", "cge-none", "cge-unread":
		return nil
	}
	return fmt.Errorf("signing up: an answer this code does not know: %q", refusal)
}

// SetSignUps opens or closes an edition's sign-ups at now, with s's closing time and player limit; room the limit
// gives goes to the waiting list, first come first, until round 1 is paired. Opening closed sign-ups queues their
// news (blitz_sign_ups); a new closing time for open ones does not. Opening returns ErrSignUpsHidden, ErrSignUpsStarted or ErrBadSignUps; either
// returns ErrNoBlitzEdition, ErrSignUpsNotOffered, ErrBadSignUpsLimit or ErrSignUpsLimitBelow.
func (a *AdminStore) SetSignUps(ctx context.Context, slug, edition string, s SignUps, now time.Time) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id int64
		var blitz, shown, wasOpen, started bool
		var entered int
		err := tx.QueryRow(ctx, `
			SELECT t.tournament_id, s.blitz, s.visible, t.sign_ups_open,
			       EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t.tournament_id),
			       (SELECT count(*) FROM blitz_entries e WHERE e.tournament_id = t.tournament_id)
			FROM tournaments t JOIN series s USING (series_id)
			WHERE s.slug = $1 AND t.label = $2
			FOR UPDATE OF t`, slug, edition).Scan(&id, &blitz, &shown, &wasOpen, &started, &entered)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNoBlitzEdition
		case err != nil:
			return fmt.Errorf("reading %s %s's sign-ups: %w", slug, edition, err)
		}
		if err := signUpsRefusal(blitz, shown, started, s, now); err != nil {
			return err
		}
		if err := limitRefusal(s.Limit, entered); err != nil {
			return err
		}
		if _, err := blitzEditionID(ctx, tx, slug, edition); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE tournaments SET sign_ups_open = $2, sign_ups_close_at = $3, sign_ups_limit = $4 WHERE tournament_id = $1",
			id, s.Open, s.ClosesAt, s.Limit); err != nil {
			return fmt.Errorf("setting %s %s's sign-ups: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "SELECT blitz_fill($1, $2)", id, now); err != nil {
			return fmt.Errorf("filling %s %s's places: %w", slug, edition, err)
		}
		if !s.Open || wasOpen {
			return nil
		}
		if _, err := tx.Exec(ctx, "INSERT INTO notification_outbox (kind, edition_id, created_at, next_at) VALUES ('blitz_sign_ups', $1, $2, $2)",
			id, now); err != nil {
			return fmt.Errorf("queueing %s %s's sign-ups: %w", slug, edition, err)
		}
		return nil
	})
}

// SignUpsOf reads a tournament's sign-ups, or returns ErrNoBlitzEdition.
func (a *AdminStore) SignUpsOf(ctx context.Context, slug, edition string) (SignUps, error) {
	var s SignUps
	err := a.pool.QueryRow(ctx, `
		SELECT `+signUpsColumns+`
		FROM tournaments t JOIN series s USING (series_id) WHERE s.slug = $1 AND t.label = $2`, slug, edition).Scan(s.into()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignUps{}, ErrNoBlitzEdition
	}
	if err != nil {
		return SignUps{}, fmt.Errorf("reading %s %s's sign-ups: %w", slug, edition, err)
	}
	return s, nil
}

// SignUp signs the player whose session hashes to tokenHash up for the shown edition at now, and returns "entered"
// for a linked player, now an entrant, "waiting" for one put on the waiting list, or "pending" for an unlinked one:
// their sign-up waits under name until their account is linked. In an edition linked to a CGE tournament, where CGE
// has them decides, as last read: a linked player without a place there gets "cge-requested", "cge-invited",
// "cge-none" or, before the stage was read, "cge-unread". Signing up again is the same. It returns
// ErrNoSession, ErrMemberBanned, ErrNoBlitzEdition, ErrSignUpsClosed, ErrNoCGESignIn, ErrSignUpNameNeeded,
// ErrBadLinkName or ErrNameLinked.
func (s *PlayerStore) SignUp(ctx context.Context, tokenHash []byte, slug, edition, name string, now time.Time) (string, error) {
	var got string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var account *int64
		if err := tx.QueryRow(ctx, "SELECT status, account FROM sign_up($1, $2, $3, $4, $5)", tokenHash, now, slug, edition, name).Scan(&got, &account); err != nil {
			return fmt.Errorf("signing up: %w", err)
		}
		if err := signUpError(got); err != nil {
			return err
		}
		if got != "pending" {
			return nil
		}
		return checkSignUpName(ctx, tx, *account, name)
	})
	if err != nil {
		return "", err
	}
	return got, nil
}

// WithdrawSignUp takes the player whose session hashes to tokenHash out of the shown edition at now: off its waiting
// list at any time; their entry, whose place goes to the first waiting player, and their pending sign-up while sign-ups
// are not closed and round 1 is not paired. It returns ErrNoSession, ErrMemberBanned, ErrNoBlitzEdition,
// ErrSignUpsClosed or, for an entrant once round 1 is paired, ErrWithdrawPaired.
func (s *PlayerStore) WithdrawSignUp(ctx context.Context, tokenHash []byte, slug, edition string, now time.Time) error {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT withdraw_sign_up($1, $2, $3, $4)", tokenHash, now, slug, edition).Scan(&got); err != nil {
		return fmt.Errorf("withdrawing: %w", err)
	}
	return signUpError(got)
}

// MySignUp returns the pending sign-up for the edition of the player whose session hashes to tokenHash at now, and
// whether they have one; none for a player signed out.
func (s *PlayerStore) MySignUp(ctx context.Context, tokenHash []byte, slug, edition string, now time.Time) (PendingSignUp, bool, error) {
	var p PendingSignUp
	err := s.pool.QueryRow(ctx, "SELECT sign_up_id, account_id, tta_name, signed_up_at FROM my_sign_ups($1, $2) WHERE slug = $3 AND label = $4",
		tokenHash, now, slug, edition).Scan(&p.ID, &p.Account, &p.Name, &p.SignedUpAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PendingSignUp{}, false, nil
	}
	if err != nil {
		return PendingSignUp{}, false, fmt.Errorf("reading your sign-up: %w", err)
	}
	return p, true, nil
}

// MyWaitingPlace returns the place, from 1, on the edition's waiting list of the player whose session hashes to
// tokenHash at now, and whether they are on it.
func (s *PlayerStore) MyWaitingPlace(ctx context.Context, tokenHash []byte, slug, edition string, now time.Time) (int, bool, error) {
	var place *int
	if err := s.pool.QueryRow(ctx, "SELECT my_blitz_waiting_place($1, $2, $3, $4)", tokenHash, now, slug, edition).Scan(&place); err != nil {
		return 0, false, fmt.Errorf("reading your waiting place: %w", err)
	}
	if place == nil {
		return 0, false, nil
	}
	return *place, true, nil
}

// WaitingList lists the edition's waiting list in the order players joined it, or returns ErrNoBlitzEdition.
func (a *AdminStore) WaitingList(ctx context.Context, slug, edition string) ([]WaitingPlayer, error) {
	var out []WaitingPlayer
	err := a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		rows, err := tx.Query(ctx, `
			SELECT w.member_id, m.tta_name, w.joined_at, member_signs_in_with_cge(w.member_id)
			FROM blitz_waiting_list w JOIN members m USING (member_id)
			WHERE w.tournament_id = $1 ORDER BY w.joined_at, w.member_id`, edID)
		if err != nil {
			return fmt.Errorf("listing %s %s's waiting list: %w", slug, edition, err)
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (WaitingPlayer, error) {
			var w WaitingPlayer
			return w, row.Scan(&w.MemberID, &w.Name, &w.JoinedAt, &w.CGE)
		})
		if err != nil {
			return fmt.Errorf("listing %s %s's waiting list: %w", slug, edition, err)
		}
		return nil
	})
	return out, err
}

// RemoveFromWaitingList takes member off the edition's waiting list, or returns ErrNoBlitzEdition or ErrNotWaiting.
func (a *AdminStore) RemoveFromWaitingList(ctx context.Context, slug, edition string, member int64) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		tag, err := tx.Exec(ctx, "DELETE FROM blitz_waiting_list WHERE tournament_id = $1 AND member_id = $2", edID, member)
		if err != nil {
			return fmt.Errorf("taking a player off %s %s's waiting list: %w", slug, edition, err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotWaiting
		}
		return nil
	})
}

// SwapInWaiting puts member in, off the edition's waiting list, in the place of out, an entrant who has played
// nothing: in takes over out's round 1 match and starting rank, and out is removed. It is open at now once round 1 is
// paired, before round 2 is, and until three days before round 1's deadline. It returns ErrNoBlitzEdition,
// ErrSwapsClosed, ErrNoBlitzEntrant, ErrBlitzEntrantPlayed, ErrNotWaiting, ErrNoCGESignIn or ErrMemberBanned.
func (a *AdminStore) SwapInWaiting(ctx context.Context, slug, edition string, out, member int64, now time.Time) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		var open bool
		if err := tx.QueryRow(ctx, "SELECT blitz_swaps_open(tournament_id, $2) FROM tournaments WHERE tournament_id = $1 FOR UPDATE",
			edID, now).Scan(&open); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if !open {
			return ErrSwapsClosed
		}
		var known bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_entries WHERE entry_id = $1 AND tournament_id = $2)", out, edID).Scan(&known); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if !known {
			return ErrNoBlitzEntrant
		}
		played, err := blitzEntrantPlayed(ctx, tx, edID, out)
		if err != nil {
			return err
		}
		if played {
			return ErrBlitzEntrantPlayed
		}
		var waiting, cge, banned bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM blitz_waiting_list WHERE tournament_id = $1 AND member_id = $2),
			       member_signs_in_with_cge($2), coalesce((SELECT banned FROM members WHERE member_id = $2), false)`, edID, member).Scan(&waiting, &cge, &banned); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if err := swapRefusal(waiting, cge, banned); err != nil {
			return err
		}
		var in int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO blitz_entries (tournament_id, member_id, joined_at, starting_rank)
			SELECT $1, $2, $3, starting_rank FROM blitz_entries WHERE entry_id = $4 RETURNING entry_id`, edID, member, now, out).Scan(&in); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM blitz_match_times mt USING blitz_matches m
			WHERE m.match_id = mt.match_id AND $1 IN (m.entry_a, m.entry_b)`, out); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE blitz_matches SET entry_a = CASE WHEN entry_a = $1 THEN $2 ELSE entry_a END,
			                         entry_b = CASE WHEN entry_b = $1 THEN $2 ELSE entry_b END, proposed_by = NULL
			WHERE entry_a = $1 OR entry_b = $1`, out, in); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_entries WHERE entry_id = $1", out); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_waiting_list WHERE tournament_id = $1 AND member_id = $2", edID, member); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		var round int64
		if err := tx.QueryRow(ctx, "SELECT round_id FROM blitz_rounds WHERE tournament_id = $1 AND number = 1", edID).Scan(&round); err != nil {
			return fmt.Errorf("swapping into %s %s: %w", slug, edition, err)
		}
		if err := queueRoundThreads(ctx, tx, round); err != nil {
			return err
		}
		return queueEditionReplacedThreads(ctx, tx, edID)
	})
}

// PendingSignUps lists the edition's pending sign-ups, oldest first.
func (a *AdminStore) PendingSignUps(ctx context.Context, slug, edition string) ([]PendingSignUp, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT u.sign_up_id, u.account_id, u.tta_name, u.signed_up_at, coalesce(m.tta_name, '')
		FROM tournament_sign_ups u JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id)
		JOIN accounts a ON a.account_id = u.account_id LEFT JOIN members m ON m.member_id = a.member_id
		WHERE s.slug = $1 AND t.label = $2
		ORDER BY u.signed_up_at, u.sign_up_id`, slug, edition)
	if err != nil {
		return nil, fmt.Errorf("listing %s %s's sign-ups: %w", slug, edition, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (PendingSignUp, error) {
		var p PendingSignUp
		return p, row.Scan(&p.ID, &p.Account, &p.Name, &p.SignedUpAt, &p.Linked)
	})
	if err != nil {
		return nil, fmt.Errorf("listing %s %s's sign-ups: %w", slug, edition, err)
	}
	return out, nil
}

// AcceptSignUp enters a pending sign-up at now, whether or not sign-ups take entries, once its account is linked and
// signs in with CGE. It returns ErrNoBlitzEdition, ErrNoSignUp, ErrSignUpUnlinked, ErrNoCGESignIn or ErrMemberBanned.
func (a *AdminStore) AcceptSignUp(ctx context.Context, slug, edition string, id int64, now time.Time) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		var member *int64
		var banned bool
		err := tx.QueryRow(ctx, `
			SELECT a.member_id, coalesce(m.banned, false)
			FROM tournament_sign_ups u JOIN accounts a USING (account_id) LEFT JOIN members m ON m.member_id = a.member_id
			WHERE u.sign_up_id = $1 AND u.tournament_id = $2`, id, edID).Scan(&member, &banned)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSignUp
		}
		if err != nil {
			return fmt.Errorf("reading a sign-up of %s %s: %w", slug, edition, err)
		}
		if member == nil {
			return ErrSignUpUnlinked
		}
		if banned {
			return ErrMemberBanned
		}
		var cge bool
		if err := tx.QueryRow(ctx, "SELECT member_signs_in_with_cge($1)", *member).Scan(&cge); err != nil {
			return fmt.Errorf("reading a sign-up of %s %s: %w", slug, edition, err)
		}
		if !cge {
			return ErrNoCGESignIn
		}
		if _, err := tx.Exec(ctx, "INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING",
			edID, *member, now); err != nil {
			return fmt.Errorf("entering a sign-up of %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM tournament_sign_ups WHERE sign_up_id = $1", id); err != nil {
			return fmt.Errorf("entering a sign-up of %s %s: %w", slug, edition, err)
		}
		return nil
	})
}

// RemoveSignUp deletes a pending sign-up. It returns ErrNoSignUp.
func (a *AdminStore) RemoveSignUp(ctx context.Context, slug, edition string, id int64) error {
	tag, err := a.pool.Exec(ctx, `
		DELETE FROM tournament_sign_ups u USING tournaments t, series s
		WHERE u.sign_up_id = $1 AND t.tournament_id = u.tournament_id AND s.series_id = t.series_id AND s.slug = $2 AND t.label = $3`,
		id, slug, edition)
	if err != nil {
		return fmt.Errorf("removing a sign-up of %s %s: %w", slug, edition, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoSignUp
	}
	return nil
}

// signUpsRefusal refuses setting sign-ups s on an edition that is not Blitz, or opening them on one hidden from the
// site, with round 1 paired, or with a closing time not after now. Closing them is never refused.
func signUpsRefusal(blitz, shown, started bool, s SignUps, now time.Time) error {
	switch {
	case !blitz:
		return ErrSignUpsNotOffered
	case s.Open && !shown:
		return ErrSignUpsHidden
	case s.Open && started:
		return ErrSignUpsStarted
	case s.Open && s.ClosesAt != nil && !s.ClosesAt.After(now):
		return ErrBadSignUps
	}
	return nil
}

// limitRefusal refuses a player limit outside 2 to 1000, or below the entered players; none (nil) is never refused.
func limitRefusal(limit *int, entered int) error {
	switch {
	case limit == nil:
		return nil
	case *limit < 2 || *limit > 1000:
		return ErrBadSignUpsLimit
	case *limit < entered:
		return ErrSignUpsLimitBelow
	}
	return nil
}

// swapRefusal refuses swapping in a member not on the waiting list, without a CGE sign-in, or banned.
func swapRefusal(waiting, cge, banned bool) error {
	switch {
	case !waiting:
		return ErrNotWaiting
	case banned:
		return ErrMemberBanned
	case !cge:
		return ErrNoCGESignIn
	}
	return nil
}

// signUpsColumns reads a tournament t's sign-ups into SignUps.into, now.
const signUpsColumns = `t.sign_ups_open, t.sign_ups_close_at, t.sign_ups_limit, coalesce(sign_ups_state(t.tournament_id, now()), 'closed'),
	coalesce(sign_ups_taking(t.tournament_id, now()), false), sign_ups_waiting(t.tournament_id), blitz_waiting_count(t.tournament_id),
	blitz_cge_tournament(t.tournament_id) IS NOT NULL`

// into is where a scan of signUpsColumns goes.
func (s *SignUps) into() []any {
	return []any{&s.Open, &s.ClosesAt, &s.Limit, &s.State, &s.Taking, &s.Waiting, &s.WaitingList, &s.CGE}
}

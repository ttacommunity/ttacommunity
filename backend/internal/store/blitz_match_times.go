// The time the players of a blitz match agree for it: a player proposes one with a message, the opponent accepts it
// or proposes another. Only the latest proposal is kept. The player login writes and reads it only through the
// database's functions, which check the session and the match.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlitzMatchTime is a match's latest proposed time: the entrant proposing it, the time, their message, when it was
// proposed, and when the opponent accepted it (nil while it waits).
type BlitzMatchTime struct {
	ProposedBy int64
	StartsAt   time.Time
	Message    string
	ProposedAt time.Time
	AgreedAt   *time.Time
}

// ErrBlitzTimeDecided means a time for a match that already has its result.
var ErrBlitzTimeDecided = errors.New("the match has its result: there is no time left to agree")

// ErrBlitzTimePast means proposing or accepting a time that has passed.
var ErrBlitzTimePast = errors.New("that time has passed: propose a later one")

// ErrBlitzTimeChanged means accepting a time the opponent has since changed.
var ErrBlitzTimeChanged = errors.New("your opponent has proposed another time since: see it and answer again")

// ErrBadBlitzTime means an answer about the time that does not fit: a message over 280 characters, or accepting
// a proposal that is the player's own, already agreed, or not there.
var ErrBadBlitzTime = errors.New("propose a time with a message of at most 280 characters, or accept your opponent's proposal")

// MaxBlitzTimeMessage is the longest message a proposal carries, in characters.
const MaxBlitzTimeMessage = 280

// SetBlitzMatchTime answers about the time of match matchID, as the player whose session hashes to tokenHash, at now:
// answer "propose" proposes starts with message (reopening an agreed time), "accept" accepts the opponent's proposal
// of starts. It returns ErrBadBlitzTime, ErrBlitzTimeDecided, ErrBlitzTimePast, ErrBlitzTimeChanged, or the
// session's and match's errors as AnswerBlitzBestOf does.
func (s *PlayerStore) SetBlitzMatchTime(ctx context.Context, tokenHash []byte, slug, edition string, matchID int64, answer string, starts time.Time, message string, now time.Time) error {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT set_blitz_match_time($1, $2, $3, $4, $5, $6, $7, $8)",
		tokenHash, now, slug, edition, matchID, answer, starts, message).Scan(&got); err != nil {
		return fmt.Errorf("answering a match's time: %w", err)
	}
	if got == "proposed" || got == "agreed" {
		return nil
	}
	return answerError(got, "")
}

// BlitzMatchTime reads match matchID's latest proposed time as a player of it, signed in with the session hashing
// to tokenHash, sees it at now; nil for none, or for anyone who does not play it.
func (s *PlayerStore) BlitzMatchTime(ctx context.Context, tokenHash []byte, matchID int64, now time.Time) (*BlitzMatchTime, error) {
	var t BlitzMatchTime
	err := s.pool.QueryRow(ctx, "SELECT proposed_by, starts_at, message, agreed_at FROM blitz_match_time($1, $2, $3)", tokenHash, now, matchID).
		Scan(&t.ProposedBy, &t.StartsAt, &t.Message, &t.AgreedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading a match's time: %w", err)
	}
	return &t, nil
}

// blitzMatchTimes reads the latest proposed time of each of the rounds' matches that has one, by match id.
func blitzMatchTimes(ctx context.Context, db conn, rounds []int64) (map[int64]BlitzMatchTime, error) {
	rows, err := db.Query(ctx, `
		SELECT mt.match_id, mt.proposed_by, mt.starts_at, mt.message, mt.proposed_at, mt.agreed_at
		FROM blitz_match_times mt JOIN blitz_matches m USING (match_id) WHERE m.round_id = ANY($1)`, rounds)
	if err != nil {
		return nil, err
	}
	out := map[int64]BlitzMatchTime{}
	var match int64
	var t BlitzMatchTime
	if _, err := pgx.ForEachRow(rows, []any{&match, &t.ProposedBy, &t.StartsAt, &t.Message, &t.ProposedAt, &t.AgreedAt}, func() error {
		out[match] = t
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// BlitzTimeNotice is one player to tell of their opponent's latest answer about their match's time: the opponent
// proposed a time (with a message, "" for none) or, when Agreed, accepted theirs. It carries the edition (its
// series' slug and name, and label) and round, the opponent's name, and how to write to the player: their
// language ("" for none chosen) and zone, and where to reach them by the blitz alerts they chose (an email address
// with the token its unsubscribe link carries, a Discord id and devices; each empty for none).
type BlitzTimeNotice struct {
	MatchID, MemberID   int64
	Slug, Name, Edition string
	Round               int
	From                string
	StartsAt            time.Time
	Message             string
	Agreed              bool
	Language, Zone      string
	Email, Unsubscribe  string
	DiscordUserID       string
	PushTargets         []PulsePushTarget
}

// ClaimBlitzTimeNotices marks at now each match's time its other player was not told of as told, once, and returns
// a notice for each still to be played at a time ahead of now whose player left a way to reach them on.
func (a *AdminStore) ClaimBlitzTimeNotices(ctx context.Context, now time.Time) ([]BlitzTimeNotice, error) {
	var notices []BlitzTimeNotice
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH marked AS (
				UPDATE blitz_match_times mt SET told_at = $1 FROM blitz_matches m
				WHERE m.match_id = mt.match_id AND mt.told_at IS NULL
				RETURNING mt.match_id, mt.starts_at, mt.message, mt.agreed_at IS NOT NULL AS agreed, m.result, m.round_id, m.entry_b,
				          mt.proposed_by, CASE WHEN mt.proposed_by = m.entry_a THEN m.entry_b ELSE m.entry_a END AS other)
			SELECT k.match_id, x.member_id, s.slug, s.name, t.label, r.number, mf.tta_name, k.starts_at, k.message, k.agreed,
			       coalesce(ac.language, ''), mx.zone,
			       CASE WHEN ac.blitz_email THEN coalesce((
			           SELECT l.subject FROM logins l WHERE l.account_id = ac.account_id AND l.provider = 'email'
			           ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC LIMIT 1), '') ELSE '' END,
			       coalesce(ac.unsubscribe_token::text, ''),
			       CASE WHEN ac.blitz_discord THEN coalesce((
			           SELECT l.subject FROM logins l WHERE l.account_id = ac.account_id AND l.provider = 'discord'
			           ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC LIMIT 1), '') ELSE '' END,
			       coalesce(ac.blitz_push, false)
			FROM marked k
			JOIN blitz_entries x ON x.entry_id = CASE WHEN k.agreed THEN k.proposed_by ELSE k.other END
			JOIN blitz_entries xf ON xf.entry_id = CASE WHEN k.agreed THEN k.other ELSE k.proposed_by END
			JOIN members mx ON mx.member_id = x.member_id JOIN members mf ON mf.member_id = xf.member_id
			JOIN blitz_rounds r ON r.round_id = k.round_id
			JOIN tournaments t ON t.tournament_id = r.tournament_id JOIN series s ON s.series_id = t.series_id
			LEFT JOIN accounts ac ON ac.member_id = x.member_id
			WHERE k.result IS NULL AND k.entry_b IS NOT NULL AND k.starts_at > $1
			ORDER BY k.match_id`, now)
		if err != nil {
			return fmt.Errorf("claiming blitz time notices: %w", err)
		}
		var push []int64
		byMember := map[int64][]int{}
		var n BlitzTimeNotice
		var wantsPush bool
		if _, err := pgx.ForEachRow(rows, []any{&n.MatchID, &n.MemberID, &n.Slug, &n.Name, &n.Edition, &n.Round, &n.From, &n.StartsAt,
			&n.Message, &n.Agreed, &n.Language, &n.Zone, &n.Email, &n.Unsubscribe, &n.DiscordUserID, &wantsPush}, func() error {
			if wantsPush {
				push = append(push, n.MemberID)
				byMember[n.MemberID] = append(byMember[n.MemberID], len(notices))
			}
			notices = append(notices, n)
			return nil
		}); err != nil {
			return fmt.Errorf("claiming blitz time notices: %w", err)
		}
		devices, err := pushTargetsOf(ctx, tx, push)
		if err != nil {
			return fmt.Errorf("reading blitz time notices' devices: %w", err)
		}
		for member, tgts := range devices {
			for _, i := range byMember[member] {
				notices[i].PushTargets = tgts
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(notices, func(n BlitzTimeNotice) bool { return n.Email == "" && n.DiscordUserID == "" && len(n.PushTargets) == 0 }), nil
}

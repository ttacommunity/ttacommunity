// Telling a blitz stepladder's choosing seed that it is their turn to choose their opponent, once the round they sit
// out has both its winners, by the ways they left on for blitz.
package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlitzChoiceNotice is a stepladder's seed to tell it is their turn to choose their opponent: MatchID is the bye
// they choose with, Round the round they play next, and Options the two winners' names, the one they meet if they
// do not choose first. It carries the edition (its series' slug and name, and label) and how to write to the
// player: their language ("" for none chosen) and zone, and where to reach them by the blitz alerts they chose (an
// email address with the token its unsubscribe link carries, a Discord id and devices; each empty for none).
type BlitzChoiceNotice struct {
	MatchID, MemberID   int64
	Slug, Name, Edition string
	Round               int
	Options             []string
	Language, Zone      string
	Email, Unsubscribe  string
	DiscordUserID       string
	PushTargets         []PulsePushTarget
}

// ClaimBlitzChoiceNotices marks at now, once, the bye of each stepladder seed whose choice opened (the latest round
// has both its winners, and its choosing seed has not chosen) as told, and returns a notice for each whose player
// left a way to reach them on. The choosing seed is the higher of the two lowest seeds sitting out, as
// choose_blitz_opponent has it; a reset round is told again.
func (a *AdminStore) ClaimBlitzChoiceNotices(ctx context.Context, now time.Time) ([]BlitzChoiceNotice, error) {
	var notices []BlitzChoiceNotice
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH open AS (
				SELECT r.round_id, r.number, r.tournament_id,
				       (SELECT m.match_id FROM blitz_matches m WHERE m.round_id = r.round_id AND m.entry_b IS NULL
				        ORDER BY m.seed_a DESC OFFSET 1 LIMIT 1) AS bye
				FROM blitz_rounds r JOIN blitz_editions e USING (tournament_id)
				WHERE e.stepladder AND r.kind = 'knockout' AND r.published_at IS NOT NULL
				  AND NOT EXISTS (SELECT 1 FROM blitz_rounds n WHERE n.tournament_id = r.tournament_id AND n.number > r.number)
				  AND NOT EXISTS (SELECT 1 FROM blitz_matches m WHERE m.round_id = r.round_id AND m.entry_b IS NOT NULL
				                  AND (m.result IS NULL OR m.result NOT IN ('a', 'b')))
			), marked AS (
				UPDATE blitz_matches m SET choice_told_at = $1 FROM open o
				WHERE m.match_id = o.bye AND m.choice_told_at IS NULL AND m.chosen IS NULL
				RETURNING m.match_id, m.entry_a, o.round_id, o.number, o.tournament_id)
			SELECT k.match_id, x.member_id, s.slug, s.name, t.label, k.number + 1,
			       ARRAY(SELECT mw.tta_name FROM blitz_matches w
			             JOIN blitz_entries xw ON xw.entry_id = CASE w.result WHEN 'a' THEN w.entry_a ELSE w.entry_b END
			             JOIN members mw ON mw.member_id = xw.member_id
			             WHERE w.round_id = k.round_id AND w.entry_b IS NOT NULL AND NOT w.third_place
			             ORDER BY CASE w.result WHEN 'a' THEN w.seed_a ELSE w.seed_b END DESC),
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
			JOIN blitz_entries x ON x.entry_id = k.entry_a JOIN members mx ON mx.member_id = x.member_id
			JOIN tournaments t ON t.tournament_id = k.tournament_id JOIN series s ON s.series_id = t.series_id
			LEFT JOIN accounts ac ON ac.member_id = x.member_id
			ORDER BY k.match_id`, now)
		if err != nil {
			return fmt.Errorf("claiming blitz choice notices: %w", err)
		}
		var push []int64
		byMember := map[int64][]int{}
		var n BlitzChoiceNotice
		var wantsPush bool
		if _, err := pgx.ForEachRow(rows, []any{&n.MatchID, &n.MemberID, &n.Slug, &n.Name, &n.Edition, &n.Round, &n.Options,
			&n.Language, &n.Zone, &n.Email, &n.Unsubscribe, &n.DiscordUserID, &wantsPush}, func() error {
			if wantsPush {
				push = append(push, n.MemberID)
				byMember[n.MemberID] = append(byMember[n.MemberID], len(notices))
			}
			notices = append(notices, n)
			return nil
		}); err != nil {
			return fmt.Errorf("claiming blitz choice notices: %w", err)
		}
		devices, err := pushTargetsOf(ctx, tx, push)
		if err != nil {
			return fmt.Errorf("reading blitz choice notices' devices: %w", err)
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
	return slices.DeleteFunc(notices, func(n BlitzChoiceNotice) bool {
		return n.Email == "" && n.DiscordUserID == "" && len(n.PushTargets) == 0
	}), nil
}

// Players who deleted their CGE account: what we keep about each is deleted or made anonymous.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CGEAnonymised counts what anonymising wrote: the CGE ids we held anything for, the players and members made
// anonymous, the site accounts deleted (no other way in) and unlinked from their member, and the CGE sign-ins
// deleted.
type CGEAnonymised struct {
	Known, Players, Members           int
	AccountsDeleted, AccountsUnlinked int
	SignIns                           int
}

// AnonymiseCGEPlayers makes anonymous what we keep about each player whose CGE id is in ids, in one transaction:
// the CGE sign-in is deleted, with its site account when that has no other way in; the member is unlinked from
// every account, renamed and cleared; the player and their CGE accounts are renamed and marked deleted, which
// hides them on the site; their earlier names are deleted; each copy of their names is replaced; and Pulse
// forgets what it holds of them that is personal (pulse_forget_player). Games,
// results, the extract's account number and CGE's id stay. An id we hold nothing for, or one already done, is
// passed over.
func AnonymiseCGEPlayers(ctx context.Context, pool *pgxpool.Pool, ids []string, now time.Time) (CGEAnonymised, error) {
	return anonymiseCGEPlayers(ctx, pool, ids, now, true)
}

// DryRunAnonymiseCGEPlayers is AnonymiseCGEPlayers rolled back: what it would write, counted.
func DryRunAnonymiseCGEPlayers(ctx context.Context, pool *pgxpool.Pool, ids []string, now time.Time) (CGEAnonymised, error) {
	return anonymiseCGEPlayers(ctx, pool, ids, now, false)
}

// anonymiseCGEPlayers is AnonymiseCGEPlayers, committing only with commit.
func anonymiseCGEPlayers(ctx context.Context, pool *pgxpool.Pool, ids []string, now time.Time, commit bool) (CGEAnonymised, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return CGEAnonymised{}, fmt.Errorf("starting to anonymise deleted CGE players: %w", err)
	}
	defer tx.Rollback(ctx)
	var got CGEAnonymised
	for _, id := range ids {
		if err := anonymiseCGEPlayer(ctx, tx, id, now, &got); err != nil {
			return CGEAnonymised{}, fmt.Errorf("anonymising a deleted CGE player: %w", err)
		}
	}
	if !commit {
		return got, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return CGEAnonymised{}, fmt.Errorf("committing the anonymised CGE players: %w", err)
	}
	return got, nil
}

// anonymiseCGEPlayer anonymises the player of one CGE id, counting in got. The player is ours by CGE's id, else
// the one of the member CGE's sign-in proved, else the only one named as the sign-in.
func anonymiseCGEPlayer(ctx context.Context, tx pgx.Tx, id string, now time.Time, got *CGEAnonymised) error {
	var login, account, proven, player *int64
	var username string
	var others int
	err := tx.QueryRow(ctx, `
		SELECT l.login_id, l.account_id, l.username, (SELECT count(*) FROM logins o WHERE o.account_id = l.account_id) - 1,
		       (SELECT member_id FROM accounts a WHERE a.account_id = l.account_id AND a.linked_how = 'cge')
		FROM logins l WHERE l.provider = 'cge' AND l.subject = $1 FOR UPDATE`, id).Scan(&login, &account, &username, &others, &proven)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(
		    (SELECT player_id FROM cge_ids WHERE cge_id = $1 AND (deleted_at IS NULL OR $2::bigint IS NOT NULL)),
		    (SELECT coalesce(m.player_id, pa.player_id) FROM members m LEFT JOIN player_accounts pa USING (cge_user) WHERE m.member_id = $3),
		    (SELECT min(player_id) FROM (SELECT player_id FROM player_accounts WHERE lower(name) = lower($4) AND NOT deleted
		                                 UNION SELECT player_id FROM players WHERE lower(name) = lower($4)) p HAVING count(*) = 1))`,
		id, login, proven, username).Scan(&player); err != nil {
		return err
	}
	if login == nil && player == nil {
		return nil
	}
	got.Known++
	var label string
	if player != nil {
		label = fmt.Sprintf("deleted_player_%d", *player)
	}
	var members []int64
	var names []string
	if err := tx.QueryRow(ctx, `
		WITH m AS (
		    SELECT member_id, tta_name FROM members
		    WHERE member_id = $1 OR player_id = $2 OR cge_user IN (SELECT cge_user FROM player_accounts WHERE player_id = $2)
		       OR ($3 <> '' AND lower(tta_name) = lower($3))
		    FOR UPDATE)
		SELECT coalesce((SELECT array_agg(member_id ORDER BY member_id) FROM m), '{}'),
		       ARRAY(SELECT DISTINCT lower(n) FROM (
		           SELECT $3 UNION ALL SELECT tta_name FROM m UNION ALL SELECT name FROM players WHERE player_id = $2
		           UNION ALL SELECT name FROM player_names WHERE player_id = $2
		           UNION ALL SELECT name FROM player_accounts WHERE player_id = $2) x(n) WHERE n <> '')`,
		proven, player, username).Scan(&members, &names); err != nil {
		return err
	}
	if label == "" && len(members) > 0 {
		label = fmt.Sprintf("deleted_member_%d", members[0])
	}
	if label != "" {
		for _, q := range []string{
			"UPDATE link_requests SET tta_name = $1 WHERE lower(tta_name) = ANY($2)",
			"UPDATE tournament_sign_ups SET tta_name = $1 WHERE lower(tta_name) = ANY($2)",
			"UPDATE challenge_entries SET name = $1 WHERE lower(name) = ANY($2) OR member_id = ANY($3)",
			"UPDATE challenge_week_places SET name = $1 WHERE lower(name) = ANY($2) OR member_id = ANY($3)",
			"UPDATE nostradamus_participants SET name = $1 WHERE NOT bot AND (lower(name) = ANY($2) OR member_id = ANY($3))",
			"UPDATE cge_tournaments SET organiser = '' WHERE $1 <> '' AND lower(organiser) = ANY($2)",
			"UPDATE tournaments SET organiser = '' WHERE $1 <> '' AND lower(organiser) = ANY($2)",
			"UPDATE pulse_match_players SET cge_login = $1 WHERE lower(cge_login) = ANY($2)",
			"UPDATE pulse_queue_entries SET cge_login = $1 WHERE lower(cge_login) = ANY($2)",
		} {
			args := []any{label, names}
			if strings.Contains(q, "$3") {
				args = append(args, members)
			}
			if _, err := tx.Exec(ctx, q, args...); err != nil {
				return err
			}
		}
	}
	if player != nil {
		if _, err := tx.Exec(ctx, "SELECT pulse_forget_player($1)", *player); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, "UPDATE accounts SET member_id = NULL, linked_how = NULL, linked_at = NULL WHERE member_id = ANY($1)", members)
	if err != nil {
		return err
	}
	got.AccountsUnlinked += int(tag.RowsAffected())
	switch {
	case login == nil:
	case others == 0:
		if _, err := tx.Exec(ctx, "DELETE FROM email_links WHERE account_id = $1", account); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM accounts WHERE account_id = $1", account); err != nil {
			return err
		}
		got.AccountsDeleted++
		got.AccountsUnlinked -= int(tag.RowsAffected())
		got.SignIns++
	default:
		if _, err := tx.Exec(ctx, "DELETE FROM logins WHERE login_id = $1", login); err != nil {
			return err
		}
		got.SignIns++
	}
	tag, err = tx.Exec(ctx, `UPDATE members SET tta_name = 'deleted_member_' || member_id, discord_name = '', email = '',
		country_code = NULL, zone = 'Unknown' WHERE member_id = ANY($1)`, members)
	if err != nil {
		return err
	}
	got.Members += int(tag.RowsAffected())
	if player != nil {
		for _, q := range []string{
			"UPDATE players SET name = $2 WHERE player_id = $1",
			"DELETE FROM player_names WHERE player_id = $1 AND $2 <> ''",
			"UPDATE player_accounts SET name = $2, deleted = true WHERE player_id = $1",
		} {
			if _, err := tx.Exec(ctx, q, player, label); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE cge_ids SET deleted_at = $2 WHERE cge_id = $1 AND deleted_at IS NULL", id, now); err != nil {
			return err
		}
		got.Players++
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit (at, discord_id, action, target, detail)
		VALUES ($1, '', 'player.anonymise.cge', coalesce($2::bigint::text, ''), jsonb_build_object('members', $3::bigint[]))`, now, player, members)
	return err
}

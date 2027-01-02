// What a signed-in player's menu shows of their blitz games: the notices told them since they last saw their game.
package store

import (
	"context"
	"fmt"
	"time"
)

// UnseenBlitz is how many blitz notices a player has not seen, and the edition of the newest (empty for none).
type UnseenBlitz struct {
	Count         int
	Slug, Edition string
}

// UnseenBlitz counts what the player signed in by tokenHash was told of their open blitz games since they last saw
// one: a time proposed by their opponent, their own time accepted, and their turn to choose an opponent, while
// theirs. Nobody signed in, or with no member, has none.
func (p *PlayerStore) UnseenBlitz(ctx context.Context, tokenHash []byte, now time.Time) (UnseenBlitz, error) {
	var u UnseenBlitz
	var slug, edition *string
	if err := p.pool.QueryRow(ctx, "SELECT unseen, slug, edition FROM my_blitz_unseen($1, $2)", tokenHash, now).Scan(&u.Count, &slug, &edition); err != nil {
		return UnseenBlitz{}, fmt.Errorf("counting unseen blitz notices: %w", err)
	}
	if slug != nil && edition != nil {
		u.Slug, u.Edition = *slug, *edition
	}
	return u, nil
}

// MarkBlitzSeen records now as when the player signed in by tokenHash last saw their blitz game.
func (p *PlayerStore) MarkBlitzSeen(ctx context.Context, tokenHash []byte, now time.Time) error {
	if _, err := p.pool.Exec(ctx, `
		UPDATE accounts SET blitz_seen_at = $2
		WHERE account_id = (SELECT l.account_id FROM player_sessions ps JOIN logins l USING (login_id)
		                    WHERE ps.token_hash = $1 AND ps.expires_at > $2)`, tokenHash, now); err != nil {
		return fmt.Errorf("marking blitz notices seen: %w", err)
	}
	return nil
}

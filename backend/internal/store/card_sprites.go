// Learned visual sprite signatures and thumbnails for Through the Ages leaders and wonders.
package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/ttacards"
)

const (
	maxSpritesPerCard = 6
	maxThumbnailBytes = 32 * 1024
)

// ErrSpriteNotFound is returned when a sprite_id does not exist.
var ErrSpriteNotFound = errors.New("no such card sprite")

// CardSprite is a confirmed visual signature and optional thumbnail stored for one leader or wonder.
type CardSprite struct {
	SpriteID  int64
	CardID    string
	Kind      ttacards.Kind
	Signature []float32
	Thumbnail string
	CreatedAt time.Time
}

// CardSpriteInput is a confirmed sprite signature submitted by an admin.
type CardSpriteInput struct {
	CardID    string
	Kind      ttacards.Kind
	Signature []float32
	Thumbnail string
}

// CardSprites returns all learned sprite signatures, newest first.
func (r *RatingsReader) CardSprites(ctx context.Context) ([]CardSprite, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT sprite_id, card_id, kind, signature, thumbnail, created_at
		FROM card_sprites
		ORDER BY sprite_id DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading card sprites: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CardSprite, error) {
		var s CardSprite
		var kind string
		err := row.Scan(&s.SpriteID, &s.CardID, &kind, &s.Signature, &s.Thumbnail, &s.CreatedAt)
		s.Kind = ttacards.Kind(kind)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("scanning card sprites: %w", err)
	}
	return out, nil
}

// SaveCardSprites validates and stores confirmed sprite signatures for the admin signed in with session, keeping at
// most maxSpritesPerCard per card. The database's add_card_sprite refuses anyone but an admin (ErrNotAdmin).
func (s *PlayerStore) SaveCardSprites(ctx context.Context, session []byte, at time.Time, items []CardSpriteInput) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	if len(items) > 40 {
		return 0, fmt.Errorf("%w: too many sprites in one request", ErrBadGameCards)
	}
	for _, item := range items {
		c, ok := ttacards.Lookup(item.CardID)
		if !ok || c.Kind != item.Kind {
			return 0, fmt.Errorf("%w: unknown %s %q", ErrBadGameCards, item.Kind, item.CardID)
		}
		if len(item.Signature) < 16 || len(item.Signature) > 2048 {
			return 0, fmt.Errorf("%w: invalid signature length %d", ErrBadGameCards, len(item.Signature))
		}
		for _, v := range item.Signature {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return 0, fmt.Errorf("%w: non-finite signature value", ErrBadGameCards)
			}
		}
		if item.Thumbnail != "" {
			if !strings.HasPrefix(item.Thumbnail, "data:image/png;base64,") || len(item.Thumbnail) > maxThumbnailBytes {
				return 0, fmt.Errorf("%w: invalid sprite thumbnail", ErrBadGameCards)
			}
		}
	}

	saved := 0
	for _, item := range items {
		if _, err := s.pool.Exec(ctx, `SELECT add_card_sprite($1, $2, $3, $4, $5, $6, $7)`,
			session, at, item.CardID, string(item.Kind), item.Signature, item.Thumbnail, maxSpritesPerCard); err != nil {
			return saved, cardWriteError("saving a sprite for "+item.CardID, ErrNotAdmin, err)
		}
		saved++
	}
	return saved, nil
}

// UpdateCardSprite reassigns a learned sprite to another card from admin; an unknown sprite is ErrSpriteNotFound.
func (a *AdminStore) UpdateCardSprite(ctx context.Context, spriteID int64, cardID string) (CardSprite, error) {
	c, ok := ttacards.Lookup(cardID)
	if !ok {
		return CardSprite{}, fmt.Errorf("%w: unknown card %q", ErrBadGameCards, cardID)
	}
	out, err := scanSprite(a.pool.QueryRow(ctx, `
		UPDATE card_sprites SET card_id = $2, kind = $3 WHERE sprite_id = $1
		RETURNING sprite_id, card_id, kind, signature, thumbnail, created_at`, spriteID, c.ID, string(c.Kind)))
	if errors.Is(err, pgx.ErrNoRows) {
		return CardSprite{}, ErrSpriteNotFound
	}
	if err != nil {
		return CardSprite{}, fmt.Errorf("moving sprite %d: %w", spriteID, err)
	}
	return out, nil
}

// DeleteCardSprite removes a learned sprite from admin; an unknown sprite is ErrSpriteNotFound.
func (a *AdminStore) DeleteCardSprite(ctx context.Context, spriteID int64) error {
	tag, err := a.pool.Exec(ctx, `DELETE FROM card_sprites WHERE sprite_id = $1`, spriteID)
	if err != nil {
		return fmt.Errorf("deleting sprite %d: %w", spriteID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSpriteNotFound
	}
	return nil
}

// scanSprite reads one sprite row: sprite_id, card_id, kind, signature, thumbnail, created_at.
func scanSprite(row pgx.Row) (CardSprite, error) {
	var out CardSprite
	var kind string
	err := row.Scan(&out.SpriteID, &out.CardID, &kind, &out.Signature, &out.Thumbnail, &out.CreatedAt)
	out.Kind = ttacards.Kind(kind)
	return out, err
}

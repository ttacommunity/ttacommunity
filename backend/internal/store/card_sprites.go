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

// SaveCardSprites validates and stores confirmed sprite signatures, keeping at most maxSpritesPerCard per card.
func (s *PlayerStore) SaveCardSprites(ctx context.Context, accountID int64, items []CardSpriteInput) (int, error) {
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

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("starting card sprites tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	var actor *int64
	if accountID > 0 {
		actor = &accountID
	}
	saved := 0
	for _, item := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO card_sprites (card_id, kind, signature, thumbnail, created_by)
			VALUES ($1, $2, $3, $4, $5)`,
			item.CardID, string(item.Kind), item.Signature, item.Thumbnail, actor); err != nil {
			return 0, fmt.Errorf("inserting sprite for %s: %w", item.CardID, err)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM card_sprites
			WHERE card_id = $1 AND kind = $2
			  AND sprite_id NOT IN (
			      SELECT sprite_id FROM card_sprites
			      WHERE card_id = $1 AND kind = $2
			      ORDER BY sprite_id DESC
			      LIMIT $3
			  )`, item.CardID, string(item.Kind), maxSpritesPerCard); err != nil {
			return 0, fmt.Errorf("pruning sprites for %s: %w", item.CardID, err)
		}
		saved++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("committing card sprites: %w", err)
	}
	return saved, nil
}

// UpdateCardSprite reassigns a learned sprite to another canonical card ID.
func (s *PlayerStore) UpdateCardSprite(ctx context.Context, spriteID int64, cardID string) (CardSprite, error) {
	c, ok := ttacards.Lookup(cardID)
	if !ok {
		return CardSprite{}, fmt.Errorf("%w: unknown card %q", ErrBadGameCards, cardID)
	}
	var out CardSprite
	var kind string
	err := s.pool.QueryRow(ctx, `
		UPDATE card_sprites
		SET card_id = $2, kind = $3
		WHERE sprite_id = $1
		RETURNING sprite_id, card_id, kind, signature, thumbnail, created_at`,
		spriteID, c.ID, string(c.Kind)).
		Scan(&out.SpriteID, &out.CardID, &kind, &out.Signature, &out.Thumbnail, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CardSprite{}, ErrSpriteNotFound
	}
	if err != nil {
		return CardSprite{}, fmt.Errorf("updating sprite %d: %w", spriteID, err)
	}
	out.Kind = ttacards.Kind(kind)
	return out, nil
}

// DeleteCardSprite removes a learned sprite by ID.
func (s *PlayerStore) DeleteCardSprite(ctx context.Context, spriteID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM card_sprites WHERE sprite_id = $1`, spriteID)
	if err != nil {
		return fmt.Errorf("deleting sprite %d: %w", spriteID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSpriteNotFound
	}
	return nil
}

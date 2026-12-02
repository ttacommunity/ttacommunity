// Admin management of YouTube creator channels, their videos and admins' overrides of the videos' verdicts.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AdminVideoChannel is one YouTube creator channel in admin.
type AdminVideoChannel struct {
	ChannelID    string
	Name         string
	Player       *string
	IncludeAll   bool
	CreatedAt    time.Time
	SubscribedAt *time.Time
	LeaseEndsAt  *time.Time
	LastPushAt   *time.Time
	LastError    *string
	LastErrorAt  *time.Time
	// VideoCount is how many of its videos the Movies page shows, of the VideosFound stored.
	VideoCount  int
	VideosFound int
}

// AdminVideo is one stored video in admin, with its verdict, any admin override, and whether the Movies page
// shows it.
type AdminVideo struct {
	VideoID      string
	ChannelID    string
	CreatorName  string
	Title        string
	PublishedAt  time.Time
	ThumbnailURL string
	IsTTA        bool
	TTAReason    string
	TTAOverride  *bool
	Shown        bool
	Tagging      *VideoTagging
}

// AdminMoviesState is the admin Movies tab payload.
type AdminMoviesState struct {
	Channels []AdminVideoChannel
	Videos   []AdminVideo
}

var (
	// ErrChannelExists means that YouTube channel is already registered.
	ErrChannelExists = errors.New("that YouTube channel is already added")
	// ErrNoChannel means no channel has that id.
	ErrNoChannel = errors.New("no such YouTube channel")
	// ErrNoVideo means no video has that id.
	ErrNoVideo = errors.New("no such video")
	// ErrNoPlayerName means no player has that name.
	ErrNoPlayerName = errors.New("no player with that name")
)

// AdminMovies lists every configured YouTube channel and every stored video, newest first.
func (a *AdminStore) AdminMovies(ctx context.Context) (AdminMoviesState, error) {
	cRows, err := a.pool.Query(ctx, `
		SELECT vc.channel_id, vc.name, p.name, vc.include_all, vc.created_at, vc.subscribed_at, vc.lease_ends_at,
		       vc.last_push_at, vc.last_error, vc.last_error_at,
		       (count(v.video_id) FILTER (WHERE coalesce(v.tta_override, v.is_tta)))::int, count(v.video_id)::int
		FROM video_channels vc
		LEFT JOIN players p ON p.player_id = vc.player_id
		LEFT JOIN videos v ON v.channel_id = vc.channel_id
		GROUP BY vc.channel_id, p.name
		ORDER BY lower(vc.name), vc.channel_id`)
	if err != nil {
		return AdminMoviesState{}, fmt.Errorf("reading video channels: %w", err)
	}
	channels, err := pgx.CollectRows(cRows, pgx.RowToStructByPos[AdminVideoChannel])
	if err != nil {
		return AdminMoviesState{}, fmt.Errorf("reading video channels: %w", err)
	}

	vRows, err := a.pool.Query(ctx, `
		SELECT v.video_id, v.channel_id, vc.name, v.title, v.published_at, v.thumbnail_url, v.is_tta, v.tta_reason,
		       v.tta_override, coalesce(v.tta_override, v.is_tta)
		FROM videos v
		JOIN video_channels vc USING (channel_id)
		ORDER BY v.published_at DESC, v.video_id`)
	if err != nil {
		return AdminMoviesState{}, fmt.Errorf("reading admin videos: %w", err)
	}
	videos, err := pgx.CollectRows(vRows, func(row pgx.CollectableRow) (AdminVideo, error) {
		var v AdminVideo
		err := row.Scan(&v.VideoID, &v.ChannelID, &v.CreatorName, &v.Title, &v.PublishedAt, &v.ThumbnailURL, &v.IsTTA, &v.TTAReason,
			&v.TTAOverride, &v.Shown)
		return v, err
	})
	if err != nil {
		return AdminMoviesState{}, fmt.Errorf("reading admin videos: %w", err)
	}
	if err := a.addVideoTagging(ctx, videos); err != nil {
		return AdminMoviesState{}, err
	}
	return AdminMoviesState{Channels: channels, Videos: videos}, nil
}

// AddMovieChannel stores a new YouTube creator channel, optionally linked to a player by name.
func (a *AdminStore) AddMovieChannel(ctx context.Context, channelID, name string, player *string, includeAll bool, now time.Time) (AdminVideoChannel, error) {
	name, err := cleanChannelName(name)
	if err != nil {
		return AdminVideoChannel{}, err
	}
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return AdminVideoChannel{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	playerID, resolvedName, err := resolveOptionalPlayer(ctx, tx, player)
	if err != nil {
		return AdminVideoChannel{}, err
	}
	var ch AdminVideoChannel
	err = tx.QueryRow(ctx, `
		INSERT INTO video_channels (channel_id, name, player_id, include_all, created_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING channel_id, name, include_all, created_at`,
		channelID, name, playerID, includeAll, now).Scan(&ch.ChannelID, &ch.Name, &ch.IncludeAll, &ch.CreatedAt)
	if refused := channelRefusal(err); refused != err {
		return AdminVideoChannel{}, refused
	}
	if err != nil {
		return AdminVideoChannel{}, fmt.Errorf("adding video channel: %w", err)
	}
	ch.Player = resolvedName
	return ch, tx.Commit(ctx)
}

// UpdateMovieChannel updates a channel's display name, optional linked player, or include_all flag.
func (a *AdminStore) UpdateMovieChannel(ctx context.Context, channelID string, name *string, player *string, clearPlayer bool, includeAll *bool) error {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var playerID *int64
	updatePlayer := clearPlayer || player != nil
	if _, ok := askedPlayer(player); ok {
		playerID, _, err = resolveOptionalPlayer(ctx, tx, player)
		if err != nil {
			return err
		}
	}
	trimmedName, err := channelNameChange(name)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE video_channels
		SET name = coalesce($2, name),
		    player_id = CASE WHEN $3 THEN $4 ELSE player_id END,
		    include_all = coalesce($5, include_all)
		WHERE channel_id = $1`,
		channelID, trimmedName, updatePlayer, playerID, includeAll)
	if err != nil {
		return fmt.Errorf("updating video channel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoChannel
	}
	return tx.Commit(ctx)
}

// DeleteMovieChannel removes a channel and its videos.
func (a *AdminStore) DeleteMovieChannel(ctx context.Context, channelID string) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM video_channels WHERE channel_id = $1", channelID)
	if err != nil {
		return fmt.Errorf("deleting video channel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoChannel
	}
	return nil
}

// SetMovieVideoOverride shows a video on the Movies page (true) or keeps it off (false) whatever its verdict,
// or with nil leaves it to the verdict. ErrNoVideo when no video has that id.
func (a *AdminStore) SetMovieVideoOverride(ctx context.Context, videoID string, override *bool) error {
	tag, err := a.pool.Exec(ctx, "UPDATE videos SET tta_override = $2 WHERE video_id = $1", videoID, override)
	if err != nil {
		return fmt.Errorf("updating video: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoVideo
	}
	return nil
}

func resolveOptionalPlayer(ctx context.Context, tx pgx.Tx, player *string) (*int64, *string, error) {
	asked, ok := askedPlayer(player)
	if !ok {
		return nil, nil, nil
	}
	var id int64
	var name string
	err := tx.QueryRow(ctx, "SELECT player_id, name FROM players WHERE lower(name) = lower($1)", asked).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNoPlayerName
	}
	if err != nil {
		return nil, nil, fmt.Errorf("looking up player: %w", err)
	}
	return &id, &name, nil
}

// cleanChannelName returns a new channel's creator name trimmed, refusing an empty one.
func cleanChannelName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("creator name is required")
	}
	return name, nil
}

// channelNameChange returns a channel's new creator name trimmed, nil when name is nil (no change), refusing an
// empty one.
func channelNameChange(name *string) (*string, error) {
	if name == nil {
		return nil, nil
	}
	t := strings.TrimSpace(*name)
	if t == "" {
		return nil, errors.New("creator name cannot be empty")
	}
	return &t, nil
}

// askedPlayer is the player a channel is given, trimmed, and whether one is: nil or blank gives none.
func askedPlayer(player *string) (string, bool) {
	if player == nil || strings.TrimSpace(*player) == "" {
		return "", false
	}
	return strings.TrimSpace(*player), true
}

// channelRefusal turns the database's refusal of a channel already added into ErrChannelExists; any other error is
// returned as it is.
func channelRefusal(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrChannelExists
	}
	return err
}

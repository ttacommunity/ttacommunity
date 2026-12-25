// News that admins post: read by the site (the news page, the banner), by a signed-in player (seen, dismissed) and
// managed in admin.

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

// NewsItem is one item of news: where it shows (news_page, players or site), when it appears and, for a whole-site
// item, when its banner ends.
type NewsItem struct {
	ID          int64
	Title       string
	Body        string
	Link        *string
	LinkText    *string
	Audience    string
	PublishedAt time.Time
	BannerUntil *time.Time
}

// AdminNewsItem is an item as admin lists it, with how many players have seen it.
type AdminNewsItem struct {
	NewsItem
	Seen int
}

// ErrNoNews means no news item has that id.
var ErrNoNews = errors.New("no such news item")

// BadNewsError is an item breaking one of the news table's rules, as an admin is told of it.
type BadNewsError struct{ Rule string }

func (e BadNewsError) Error() string { return e.Rule }

// newsRules are the news table's checks, by constraint name, as an admin is told of them.
var newsRules = map[string]string{
	"news_title_check":        "a news item's title is 1 to 100 characters",
	"news_body_check":         "a news item's text is at most 2,000 characters",
	"news_link_check":         "a news item's link is an https address or a path on the site starting with /, at most 500 characters",
	"news_link_text_check":    "a news item's link text is 1 to 100 characters, and only for an item with a link",
	"news_audience_check":     "a news item shows on the news page, to signed-in players or across the whole site",
	"news_banner_until_check": "only a whole-site item has a banner end, and it ends after it is published",
}

// newsRule turns a check violation into a BadNewsError naming the rule broken.
func newsRule(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" {
		if msg, ok := newsRules[pg.ConstraintName]; ok {
			return BadNewsError{Rule: msg}
		}
	}
	return err
}

const newsColumns = "news_id, title, body, link, link_text, audience, published_at, banner_until"

// News returns the items published by now, newest first: with signedIn, signed-in players' items too.
func (s *RatingsReader) News(ctx context.Context, now time.Time, signedIn bool) ([]NewsItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+newsColumns+` FROM news
		WHERE published_at <= $1 AND ($2 OR audience <> 'players')
		ORDER BY published_at DESC, news_id DESC`, now, signedIn)
	if err != nil {
		return nil, fmt.Errorf("reading the news: %w", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NewsItem])
	if err != nil {
		return nil, fmt.Errorf("reading the news: %w", err)
	}
	return got, nil
}

// NewsBanner returns the newest whole-site item published by now while its banner has not ended, or ok false.
func (s *RatingsReader) NewsBanner(ctx context.Context, now time.Time) (NewsItem, bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+newsColumns+` FROM (
		SELECT * FROM news WHERE audience = 'site' AND published_at <= $1 ORDER BY published_at DESC, news_id DESC LIMIT 1) n
		WHERE banner_until IS NULL OR banner_until > $1`, now)
	if err != nil {
		return NewsItem{}, false, fmt.Errorf("reading the banner: %w", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NewsItem])
	if err != nil {
		return NewsItem{}, false, fmt.Errorf("reading the banner: %w", err)
	}
	if len(got) == 0 {
		return NewsItem{}, false, nil
	}
	return got[0], true, nil
}

// MarkNewsSeen records now as the last time account opened the news page.
func (s *PlayerStore) MarkNewsSeen(ctx context.Context, account int64, now time.Time) error {
	if _, err := s.pool.Exec(ctx, "UPDATE accounts SET news_seen_at = $2 WHERE account_id = $1", account, now); err != nil {
		return fmt.Errorf("marking news seen: %w", err)
	}
	return nil
}

// DismissBanner records news as the banner account last dismissed, or returns ErrNoNews.
func (s *PlayerStore) DismissBanner(ctx context.Context, account, news int64) error {
	_, err := s.pool.Exec(ctx, "UPDATE accounts SET banner_dismissed = $2 WHERE account_id = $1", account, news)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return ErrNoNews
	}
	if err != nil {
		return fmt.Errorf("dismissing a banner: %w", err)
	}
	return nil
}

// DismissNews records that account dismissed news from its account page; dismissing it again changes nothing. An
// unknown item returns ErrNoNews.
func (s *PlayerStore) DismissNews(ctx context.Context, account, news int64) error {
	_, err := s.pool.Exec(ctx, "INSERT INTO news_dismissals (account_id, news_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", account, news)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return ErrNoNews
	}
	if err != nil {
		return fmt.Errorf("dismissing news: %w", err)
	}
	return nil
}

// DismissedNews returns the items account has dismissed from its account page.
func (s *PlayerStore) DismissedNews(ctx context.Context, account int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, "SELECT news_id FROM news_dismissals WHERE account_id = $1 ORDER BY news_id", account)
	if err != nil {
		return nil, fmt.Errorf("reading dismissed news: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("reading dismissed news: %w", err)
	}
	return ids, nil
}

// AdminNews returns every item, newest first, each with the accounts that opened the news page since it was
// published, closed it as a banner or dismissed it from their account page.
func (a *AdminStore) AdminNews(ctx context.Context) ([]AdminNewsItem, error) {
	rows, err := a.pool.Query(ctx, `SELECT n.news_id, n.title, n.body, n.link, n.link_text, n.audience, n.published_at, n.banner_until,
		(SELECT count(*)::int FROM accounts ac WHERE ac.news_seen_at >= n.published_at OR ac.banner_dismissed = n.news_id
			OR EXISTS (SELECT 1 FROM news_dismissals d WHERE d.account_id = ac.account_id AND d.news_id = n.news_id))
		FROM news n ORDER BY n.published_at DESC, n.news_id DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading the news: %w", err)
	}
	defer rows.Close()
	var out []AdminNewsItem
	for rows.Next() {
		var n AdminNewsItem
		if err := rows.Scan(&n.ID, &n.Title, &n.Body, &n.Link, &n.LinkText, &n.Audience, &n.PublishedAt, &n.BannerUntil, &n.Seen); err != nil {
			return nil, fmt.Errorf("reading the news: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the news: %w", err)
	}
	return out, nil
}

// cleanNews trims an item's title, text, link and link text, an empty link or link text being none.
func cleanNews(n NewsItem) NewsItem {
	n.Title, n.Body = strings.TrimSpace(n.Title), strings.TrimSpace(n.Body)
	n.Link, n.LinkText = trimmedOrNone(n.Link), trimmedOrNone(n.LinkText)
	return n
}

// trimmedOrNone is s trimmed, or nil when that leaves nothing.
func trimmedOrNone(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

// AddNews posts an item and returns its id, or a BadNewsError.
func (a *AdminStore) AddNews(ctx context.Context, n NewsItem) (int64, error) {
	n = cleanNews(n)
	var id int64
	err := a.pool.QueryRow(ctx, `INSERT INTO news (title, body, link, link_text, audience, published_at, banner_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING news_id`, n.Title, n.Body, n.Link, n.LinkText, n.Audience, n.PublishedAt, n.BannerUntil).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("posting news: %w", newsRule(err))
	}
	return id, nil
}

// SetNews changes an item, or returns ErrNoNews or a BadNewsError.
func (a *AdminStore) SetNews(ctx context.Context, n NewsItem) error {
	n = cleanNews(n)
	tag, err := a.pool.Exec(ctx, `UPDATE news SET title = $2, body = $3, link = $4, link_text = $5, audience = $6, published_at = $7,
		banner_until = $8 WHERE news_id = $1`, n.ID, n.Title, n.Body, n.Link, n.LinkText, n.Audience, n.PublishedAt, n.BannerUntil)
	if err != nil {
		return fmt.Errorf("changing news: %w", newsRule(err))
	}
	if tag.RowsAffected() == 0 {
		return ErrNoNews
	}
	return nil
}

// RemoveNews removes an item, or returns ErrNoNews.
func (a *AdminStore) RemoveNews(ctx context.Context, id int64) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM news WHERE news_id = $1", id)
	if err != nil {
		return fmt.Errorf("removing news: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoNews
	}
	return nil
}

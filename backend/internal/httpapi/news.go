// News for players: the news page and the banner for everyone, a signed-in player's own view (unread, seen,
// banner closed, dismissed), and admin's list, posting, changing and removing.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"ttacommunity/backend/internal/store"
)

// NewsReads are news.go's reads: the items published by now, and the banner.
type NewsReads interface {
	News(ctx context.Context, now time.Time, signedIn bool) ([]store.NewsItem, error)
	NewsBanner(ctx context.Context, now time.Time) (store.NewsItem, bool, error)
}

// NewsAdmin is admin's news: listed with how many have seen each item, posted, changed and removed.
type NewsAdmin interface {
	AdminNews(ctx context.Context) ([]store.AdminNewsItem, error)
	AddNews(ctx context.Context, n store.NewsItem) (int64, error)
	SetNews(ctx context.Context, n store.NewsItem) error
	RemoveNews(ctx context.Context, id int64) error
}

const onlyAdminsNews = "only admins manage news"

// newsItem is the API's form of an item.
func newsItem(n store.NewsItem) NewsItem {
	return NewsItem{Id: n.ID, Title: n.Title, Body: n.Body, Link: n.Link, LinkText: n.LinkText, Audience: NewsAudience(n.Audience),
		PublishedAt: n.PublishedAt, BannerUntil: n.BannerUntil}
}

func (s *server) GetNews(ctx context.Context, _ GetNewsRequestObject) (GetNewsResponseObject, error) {
	list, err := s.ratings.News(ctx, s.now(), false)
	if err != nil {
		return nil, err
	}
	out := make([]NewsItem, len(list))
	for i, n := range list {
		out[i] = newsItem(n)
	}
	return GetNews200JSONResponse{Body: out, Headers: GetNews200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

func (s *server) GetNewsBanner(ctx context.Context, _ GetNewsBannerRequestObject) (GetNewsBannerResponseObject, error) {
	n, ok, err := s.ratings.NewsBanner(ctx, s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetNewsBanner204Response{Headers: GetNewsBanner204ResponseHeaders{CacheControl: cacheCurrent}}, nil
	}
	return GetNewsBanner200JSONResponse{Body: newsItem(n), Headers: GetNewsBanner200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

func (s *server) GetMyNews(ctx context.Context, _ GetMyNewsRequestObject) (GetMyNewsResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.ratings.News(ctx, s.now(), true)
	if err != nil {
		return nil, err
	}
	dismissed, err := s.signIns.DismissedNews(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	out := make([]MyNewsItem, len(list))
	for i, n := range list {
		gone := slices.Contains(dismissed, n.ID)
		closed := l.DismissedBanner != nil && *l.DismissedBanner == n.ID
		out[i] = MyNewsItem{Id: n.ID, Title: n.Title, Body: n.Body, Link: n.Link, LinkText: n.LinkText, Audience: NewsAudience(n.Audience),
			PublishedAt: n.PublishedAt, BannerUntil: n.BannerUntil, Unread: n.PublishedAt.After(l.NewsSeenAt) && !gone && !closed,
			Dismissed: gone}
	}
	return GetMyNews200JSONResponse{Body: out, Headers: GetMyNews200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PostMyNewsSeen(ctx context.Context, _ PostMyNewsSeenRequestObject) (PostMyNewsSeenResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.signIns.MarkNewsSeen(ctx, l.ID, s.now().UTC().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return PostMyNewsSeen204Response{}, nil
}

func (s *server) PostMyNewsCloseBanner(ctx context.Context, req PostMyNewsCloseBannerRequestObject) (PostMyNewsCloseBannerResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	switch err := s.signIns.DismissBanner(ctx, l.ID, req.News); {
	case errors.Is(err, store.ErrNoNews):
		return PostMyNewsCloseBanner404JSONResponse{notFound404("no such news item")}, nil
	case err != nil:
		return nil, err
	}
	return PostMyNewsCloseBanner204Response{}, nil
}

func (s *server) PostMyNewsDismiss(ctx context.Context, req PostMyNewsDismissRequestObject) (PostMyNewsDismissResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	switch err := s.signIns.DismissNews(ctx, l.ID, req.News); {
	case errors.Is(err, store.ErrNoNews):
		return PostMyNewsDismiss404JSONResponse{notFound404("no such news item")}, nil
	case err != nil:
		return nil, err
	}
	return PostMyNewsDismiss204Response{}, nil
}

func (s *server) GetAdminNews(ctx context.Context, _ GetAdminNewsRequestObject) (GetAdminNewsResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetAdminNews403JSONResponse{forbidden(onlyAdminsNews)}, nil
	}
	list, err := s.admins.AdminNews(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminNewsItem, len(list))
	for i, n := range list {
		out[i] = adminNewsItem(n)
	}
	return GetAdminNews200JSONResponse{Body: out, Headers: GetAdminNews200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// adminNewsItem is the API's form of an item in admin.
func adminNewsItem(n store.AdminNewsItem) AdminNewsItem {
	return AdminNewsItem{Id: n.ID, Title: n.Title, Body: n.Body, Link: n.Link, LinkText: n.LinkText, Audience: NewsAudience(n.Audience),
		PublishedAt: n.PublishedAt, BannerUntil: n.BannerUntil, Seen: n.Seen}
}

// newsSetting is an item as admin sent it; the database checks its rules.
func newsSetting(b *NewsSetting) store.NewsItem {
	return store.NewsItem{Title: b.Title, Body: b.Body, Link: b.Link, LinkText: b.LinkText, Audience: string(b.Audience), PublishedAt: b.PublishedAt,
		BannerUntil: b.BannerUntil}
}

func (s *server) PostAdminNews(ctx context.Context, req PostAdminNewsRequestObject) (PostAdminNewsResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminNews403JSONResponse{forbidden(onlyAdminsNews)}, nil
	}
	if req.Body == nil {
		return PostAdminNews400JSONResponse{badRequest400("a news item needs a title")}, nil
	}
	n := newsSetting(req.Body)
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if n.ID, err = tx.AddNews(ctx, n); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "news.add", fmt.Sprint(n.ID), req.Body)
	})
	var bad store.BadNewsError
	switch {
	case errors.As(err, &bad):
		return PostAdminNews400JSONResponse{badRequest400(bad.Rule)}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminNews201JSONResponse{Body: adminNewsItem(store.AdminNewsItem{NewsItem: n}),
		Headers: PostAdminNews201ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PutAdminNews(ctx context.Context, req PutAdminNewsRequestObject) (PutAdminNewsResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminNews403JSONResponse{forbidden(onlyAdminsNews)}, nil
	}
	if req.Body == nil {
		return PutAdminNews400JSONResponse{badRequest400("a news item needs a title")}, nil
	}
	n := newsSetting(req.Body)
	n.ID = req.News
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetNews(ctx, n); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "news.set", fmt.Sprint(req.News), req.Body)
	})
	var bad store.BadNewsError
	switch {
	case errors.Is(err, store.ErrNoNews):
		return PutAdminNews404JSONResponse{notFound404("no such news item")}, nil
	case errors.As(err, &bad):
		return PutAdminNews400JSONResponse{badRequest400(bad.Rule)}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminNews204Response{}, nil
}

func (s *server) DeleteAdminNews(ctx context.Context, req DeleteAdminNewsRequestObject) (DeleteAdminNewsResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminNews403JSONResponse{forbidden(onlyAdminsNews)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveNews(ctx, req.News); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "news.remove", fmt.Sprint(req.News), map[string]any{})
	})
	switch {
	case errors.Is(err, store.ErrNoNews):
		return DeleteAdminNews404JSONResponse{notFound404("no such news item")}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminNews204Response{}, nil
}

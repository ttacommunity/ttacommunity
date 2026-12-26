// Admin's inbox: what waits for an admin or organiser, by kind, for the count on admin's menu.
package httpapi

import (
	"context"

	"ttacommunity/backend/internal/store"
)

// InboxAdmin counts what waits in admin, by kind.
type InboxAdmin interface {
	Inbox(ctx context.Context) ([]store.InboxItem, error)
}

func (s *server) GetAdminInbox(ctx context.Context, _ GetAdminInboxRequestObject) (GetAdminInboxResponseObject, error) {
	rows, err := s.admins.Inbox(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]AdminInboxItem, len(rows))
	for i, r := range rows {
		items[i] = AdminInboxItem{Kind: AdminInboxItemKind(r.Kind), Count: r.Count}
	}
	return GetAdminInbox200JSONResponse{
		Body:    AdminInbox{Items: items},
		Headers: GetAdminInbox200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

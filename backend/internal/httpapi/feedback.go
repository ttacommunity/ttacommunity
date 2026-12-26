// Feedback from players: a signed-in player sends it from the site and reads how it stands; admins and organisers rule on
// it, and an admin may delete it.
package httpapi

import (
	"context"
	"errors"
	"strconv"
	"time"

	"ttacommunity/backend/internal/store"
)

// FeedbackAdmin lists players' feedback, rules on it and deletes it.
type FeedbackAdmin interface {
	Feedback(ctx context.Context) ([]store.Feedback, error)
	ResolveFeedback(ctx context.Context, id int64, state, note string, at time.Time) error
	DeleteFeedback(ctx context.Context, id int64) error
}

func (s *server) GetMyFeedback(ctx context.Context, _ GetMyFeedbackRequestObject) (GetMyFeedbackResponseObject, error) {
	if _, err := accountFrom(ctx); err != nil {
		return GetMyFeedback401JSONResponse{signedOut401("not signed in")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	items, err := s.signIns.OwnFeedback(ctx, hash, s.now())
	if err != nil {
		return nil, err
	}
	return GetMyFeedback200JSONResponse{Body: MyFeedbackList{Items: myFeedback(items)}, Headers: GetMyFeedback200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// myFeedback is the player's feedback as the api sends it.
func myFeedback(items []store.KeptFeedback) []MyDataFeedback {
	out := make([]MyDataFeedback, len(items))
	for i, f := range items {
		out[i] = MyDataFeedback{Id: f.ID, Kind: MyDataFeedbackKind(f.Kind), Message: f.Message, Page: f.Page, State: MyDataFeedbackState(f.State),
			Note: f.Note, SentAt: f.CreatedAt, ResolvedAt: f.ResolvedAt}
	}
	return out
}

func (s *server) DeleteAdminFeedback(ctx context.Context, req DeleteAdminFeedbackRequestObject) (DeleteAdminFeedbackResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminFeedback403JSONResponse{forbidden("only an admin deletes feedback")}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.DeleteFeedback(ctx, req.FeedbackId); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "feedback.delete", strconv.FormatInt(req.FeedbackId, 10), map[string]any{})
	})
	switch {
	case err == nil:
		return DeleteAdminFeedback204Response{}, nil
	case errors.Is(err, store.ErrNoFeedback):
		return DeleteAdminFeedback404JSONResponse{notFound404(err.Error())}, nil
	}
	return nil, err
}

func (s *server) PostMyFeedback(ctx context.Context, req PostMyFeedbackRequestObject) (PostMyFeedbackResponseObject, error) {
	if req.Body == nil {
		return PostMyFeedback400JSONResponse{badRequest400("a kind, a message and a page")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SendFeedback(ctx, hash, string(req.Body.Kind), req.Body.Message, req.Body.Page, s.now())
	switch {
	case err == nil:
		return PostMyFeedback204Response{Headers: PostMyFeedback204ResponseHeaders{CacheControl: cacheNone}}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyFeedback401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrFeedbackEmpty), errors.Is(err, store.ErrFeedbackTooLong), errors.Is(err, store.ErrBadFeedback):
		return PostMyFeedback400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrFeedbackTooMany):
		return PostMyFeedback409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) GetAdminFeedback(ctx context.Context, _ GetAdminFeedbackRequestObject) (GetAdminFeedbackResponseObject, error) {
	items, err := s.admins.Feedback(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminFeedback, len(items))
	for i, f := range items {
		out[i] = AdminFeedback{Id: f.ID, Player: f.Name, Kind: AdminFeedbackKind(f.Kind), Message: f.Message, Page: f.Page,
			State: AdminFeedbackState(f.State), Note: f.Note, CreatedAt: f.CreatedAt, ResolvedAt: f.ResolvedAt}
	}
	return GetAdminFeedback200JSONResponse{Body: AdminFeedbackList{Items: out}, Headers: GetAdminFeedback200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PostAdminFeedbackResolve(ctx context.Context, req PostAdminFeedbackResolveRequestObject) (PostAdminFeedbackResolveResponseObject, error) {
	if req.Body == nil {
		return PostAdminFeedbackResolve400JSONResponse{badRequest400("a state: backlogged, actioned or denied")}, nil
	}
	note := ""
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	me, _ := adminFrom(ctx)
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.ResolveFeedback(ctx, req.FeedbackId, string(req.Body.State), note, s.now()); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "feedback.rule", strconv.FormatInt(req.FeedbackId, 10), req.Body)
	})
	switch {
	case err == nil:
		return PostAdminFeedbackResolve204Response{}, nil
	case errors.Is(err, store.ErrBadFeedback):
		return PostAdminFeedbackResolve400JSONResponse{badRequest400("a state (backlogged, actioned or denied) and a note of at most 1,000 characters")}, nil
	case errors.Is(err, store.ErrNoFeedback):
		return PostAdminFeedbackResolve404JSONResponse{notFound404(err.Error())}, nil
	}
	return nil, err
}

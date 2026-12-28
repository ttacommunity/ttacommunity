// The tournaments FAQ: the site's read of its sections and the cards' tournaments, and admin's sections, added,
// changed, removed and ordered.
package httpapi

import (
	"context"
	"errors"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// FAQReads is the site's read of the tournaments FAQ.
type FAQReads interface {
	TournamentFAQ(ctx context.Context) (store.TournamentFAQ, error)
}

// FAQAdmin is admin's FAQ sections: listed, added, changed, removed and ordered.
type FAQAdmin interface {
	AdminFAQSections(ctx context.Context) ([]store.FAQSection, error)
	AddFAQSection(ctx context.Context, f store.FAQSection) error
	SetFAQSection(ctx context.Context, f store.FAQSection) error
	RemoveFAQSection(ctx context.Context, slug string) error
	SetFAQOrder(ctx context.Context, slugs []string) error
}

const onlyAdminsFAQ = "only admins write the tournaments FAQ"

// faqSections is the API's form of the sections.
func faqSections(list []store.FAQSection) []FaqSection {
	out := make([]FaqSection, len(list))
	for i, f := range list {
		out[i] = FaqSection{Slug: f.Slug, Title: f.Title, Body: f.Body}
	}
	return out
}

func (s *server) GetTournamentFaq(ctx context.Context, _ GetTournamentFaqRequestObject) (GetTournamentFaqResponseObject, error) {
	faq, err := s.ratings.TournamentFAQ(ctx)
	if err != nil {
		return nil, err
	}
	tournaments := make([]FaqTournament, len(faq.Tournaments))
	for i, t := range faq.Tournaments {
		tournaments[i] = FaqTournament{Slug: t.Slug, Name: t.Name, Group: t.Group, Regulations: t.Regulations}
		if t.LastGame != nil {
			tournaments[i].LastGame = &openapi_types.Date{Time: *t.LastGame}
		}
		if t.CGE != nil {
			tournaments[i].CgeRules = &EditionRules{CgeTournament: t.CGE.CGETournament, Name: t.CGE.Name, Description: t.CGE.Description,
				Url: fmt.Sprintf("%s/tournaments/detail/%d", cgeSite, t.CGE.CGETournament)}
		}
	}
	return GetTournamentFaq200JSONResponse{Body: TournamentFaq{Sections: faqSections(faq.Sections), Tournaments: tournaments},
		Headers: GetTournamentFaq200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

func (s *server) GetAdminTournamentFaq(ctx context.Context, _ GetAdminTournamentFaqRequestObject) (GetAdminTournamentFaqResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetAdminTournamentFaq403JSONResponse{forbidden(onlyAdminsFAQ)}, nil
	}
	list, err := s.admins.AdminFAQSections(ctx)
	if err != nil {
		return nil, err
	}
	return GetAdminTournamentFaq200JSONResponse{Body: faqSections(list), Headers: GetAdminTournamentFaq200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// faqRefusal is the rule a section broke, and whether err is such a refusal.
func faqRefusal(err error) (bad string, ok bool) {
	var rule store.BadFAQError
	if errors.As(err, &rule) {
		return rule.Rule, true
	}
	return "", false
}

func (s *server) PostAdminTournamentFaq(ctx context.Context, req PostAdminTournamentFaqRequestObject) (PostAdminTournamentFaqResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminTournamentFaq403JSONResponse{forbidden(onlyAdminsFAQ)}, nil
	}
	if req.Body == nil {
		return PostAdminTournamentFaq400JSONResponse{badRequest400("a section needs an address, a title and a text")}, nil
	}
	f := store.FAQSection{Slug: req.Body.Slug, Title: req.Body.Title, Body: req.Body.Body}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.AddFAQSection(ctx, f); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "tournament_faq.add", f.Slug, req.Body)
	})
	if bad, ok := faqRefusal(err); ok {
		return PostAdminTournamentFaq400JSONResponse{badRequest400(bad)}, nil
	}
	switch {
	case errors.Is(err, store.ErrFAQSlugTaken):
		return PostAdminTournamentFaq409JSONResponse{conflict409(store.ErrFAQSlugTaken.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminTournamentFaq201Response{}, nil
}

func (s *server) PutAdminTournamentFaqSection(ctx context.Context, req PutAdminTournamentFaqSectionRequestObject) (PutAdminTournamentFaqSectionResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminTournamentFaqSection403JSONResponse{forbidden(onlyAdminsFAQ)}, nil
	}
	if req.Body == nil {
		return PutAdminTournamentFaqSection400JSONResponse{badRequest400("a section needs a title and a text")}, nil
	}
	f := store.FAQSection{Slug: req.Section, Title: req.Body.Title, Body: req.Body.Body}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetFAQSection(ctx, f); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "tournament_faq.change", f.Slug, req.Body)
	})
	if bad, ok := faqRefusal(err); ok {
		return PutAdminTournamentFaqSection400JSONResponse{badRequest400(bad)}, nil
	}
	switch {
	case errors.Is(err, store.ErrNoFAQSection):
		return PutAdminTournamentFaqSection404JSONResponse{notFound404(store.ErrNoFAQSection.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminTournamentFaqSection204Response{}, nil
}

func (s *server) DeleteAdminTournamentFaqSection(ctx context.Context, req DeleteAdminTournamentFaqSectionRequestObject) (DeleteAdminTournamentFaqSectionResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminTournamentFaqSection403JSONResponse{forbidden(onlyAdminsFAQ)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveFAQSection(ctx, req.Section); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "tournament_faq.remove", req.Section, nil)
	})
	switch {
	case errors.Is(err, store.ErrNoFAQSection):
		return DeleteAdminTournamentFaqSection404JSONResponse{notFound404(store.ErrNoFAQSection.Error())}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminTournamentFaqSection204Response{}, nil
}

func (s *server) PutAdminTournamentFaqOrder(ctx context.Context, req PutAdminTournamentFaqOrderRequestObject) (PutAdminTournamentFaqOrderResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminTournamentFaqOrder403JSONResponse{forbidden(onlyAdminsFAQ)}, nil
	}
	if req.Body == nil {
		return PutAdminTournamentFaqOrder400JSONResponse{badRequest400(store.ErrNotEverySection.Error())}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetFAQOrder(ctx, req.Body.Sections); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "tournament_faq.order", "", req.Body)
	})
	switch {
	case errors.Is(err, store.ErrNotEverySection):
		return PutAdminTournamentFaqOrder400JSONResponse{badRequest400(store.ErrNotEverySection.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminTournamentFaqOrder204Response{}, nil
}

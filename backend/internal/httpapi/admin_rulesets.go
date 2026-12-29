// Admin's rulesets: the list, which organisers read to pick one, and making, changing and removing one.
package httpapi

import (
	"context"
	"errors"
	"fmt"

	"ttacommunity/backend/internal/store"
)

const onlyAdminsRuleset = "only admins change rulesets"

func rulesetSetting(b *RulesetSetting) store.Ruleset {
	return store.Ruleset{Name: b.Name, Description: b.Description, Podium: string(b.Podium), RankBy: string(b.RankBy),
		Tiebreak2p: b.Tiebreak2p, Tiebreak3pPlus: b.Tiebreak3pPlus, TeamTiebreaks: b.TeamTiebreaks, LevelPlaces: string(b.LevelPlaces)}
}

func adminRuleset(r store.Ruleset) AdminRuleset {
	return AdminRuleset{Id: r.ID, Name: r.Name, Description: r.Description, Podium: PodiumSource(r.Podium), RankBy: RankBy(r.RankBy),
		Tiebreak2p: r.Tiebreak2p, Tiebreak3pPlus: r.Tiebreak3pPlus, TeamTiebreaks: r.TeamTiebreaks, LevelPlaces: LevelPlaces(r.LevelPlaces), UsedBy: append([]string{}, r.UsedBy...)}
}

func (s *server) GetAdminRulesets(ctx context.Context, _ GetAdminRulesetsRequestObject) (GetAdminRulesetsResponseObject, error) {
	list, err := s.admins.Rulesets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminRuleset, len(list))
	for i, r := range list {
		out[i] = adminRuleset(r)
	}
	return GetAdminRulesets200JSONResponse{Body: out, Headers: GetAdminRulesets200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PostAdminRuleset(ctx context.Context, req PostAdminRulesetRequestObject) (PostAdminRulesetResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminRuleset403JSONResponse{forbidden(onlyAdminsRuleset)}, nil
	}
	if req.Body == nil {
		return PostAdminRuleset400JSONResponse{badRequest400("a ruleset needs a name")}, nil
	}
	r := rulesetSetting(req.Body)
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if r.ID, err = tx.AddRuleset(ctx, r); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "ruleset.add", r.Name, req.Body)
	})
	switch {
	case errors.Is(err, store.ErrRulesetExists):
		return PostAdminRuleset409JSONResponse{conflict409(store.ErrRulesetExists.Error())}, nil
	case errors.Is(err, store.ErrBadRuleset):
		return PostAdminRuleset400JSONResponse{badRequest400(store.ErrBadRuleset.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminRuleset201JSONResponse{Body: adminRuleset(r), Headers: PostAdminRuleset201ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PutAdminRuleset(ctx context.Context, req PutAdminRulesetRequestObject) (PutAdminRulesetResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminRuleset403JSONResponse{forbidden(onlyAdminsRuleset)}, nil
	}
	if req.Body == nil {
		return PutAdminRuleset400JSONResponse{badRequest400("nothing to change")}, nil
	}
	r := rulesetSetting(req.Body)
	r.ID = req.Ruleset
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetRuleset(ctx, r); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "ruleset.set", fmt.Sprint(r.ID), req.Body)
	})
	switch {
	case errors.Is(err, store.ErrNoRuleset):
		return PutAdminRuleset404JSONResponse{notFound404(store.ErrNoRuleset.Error())}, nil
	case errors.Is(err, store.ErrRulesetExists):
		return PutAdminRuleset409JSONResponse{conflict409(store.ErrRulesetExists.Error())}, nil
	case errors.Is(err, store.ErrBadRuleset):
		return PutAdminRuleset400JSONResponse{badRequest400(store.ErrBadRuleset.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminRuleset204Response{}, nil
}

func (s *server) DeleteAdminRuleset(ctx context.Context, req DeleteAdminRulesetRequestObject) (DeleteAdminRulesetResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminRuleset403JSONResponse{forbidden(onlyAdminsRuleset)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveRuleset(ctx, req.Ruleset); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "ruleset.remove", fmt.Sprint(req.Ruleset), map[string]any{})
	})
	switch {
	case errors.Is(err, store.ErrNoRuleset):
		return DeleteAdminRuleset404JSONResponse{notFound404(store.ErrNoRuleset.Error())}, nil
	case errors.Is(err, store.ErrRulesetUsed):
		return DeleteAdminRuleset409JSONResponse{conflict409(store.ErrRulesetUsed.Error())}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminRuleset204Response{}, nil
}

// Admin's view of players' accounts: listed with their ways in, and an account unlinked from its member by admins and
// organisers; removed by admins only.
package httpapi

import (
	"context"
	"errors"
	"fmt"

	"ttacommunity/backend/internal/store"
)

func (s *server) GetAdminAccounts(ctx context.Context, _ GetAdminAccountsRequestObject) (GetAdminAccountsResponseObject, error) {
	rows, err := s.admins.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminAccount, len(rows))
	for i, a := range rows {
		logins := make([]AdminAccountLogin, len(a.Logins))
		for j, l := range a.Logins {
			logins[j] = AdminAccountLogin{Provider: LoginProvider(l.Provider), Username: l.Username, DisplayName: l.DisplayName, Email: l.Email, SignedInAt: l.SignedInAt}
		}
		out[i] = AdminAccount{Id: a.ID, Logins: logins, MemberId: a.MemberID, Member: a.Member, SignedInAt: a.SignedInAt, AutoLink: a.AutoLink}
		if a.LinkedHow != "" {
			how := LinkedHow(a.LinkedHow)
			out[i].LinkedHow = &how
		}
	}
	return GetAdminAccounts200JSONResponse{Body: out, Headers: GetAdminAccounts200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) DeleteAdminAccountMember(ctx context.Context, req DeleteAdminAccountMemberRequestObject) (DeleteAdminAccountMemberResponseObject, error) {
	me, _ := adminFrom(ctx)
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.UnlinkAccount(ctx, req.Account); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "account.unlink", fmt.Sprint(req.Account), nil)
	})
	if errors.Is(err, store.ErrNoAccount) {
		return DeleteAdminAccountMember404JSONResponse{notFound404("no such account")}, nil
	} else if err != nil {
		return nil, err
	}
	return DeleteAdminAccountMember204Response{}, nil
}

func (s *server) DeleteAdminAccount(ctx context.Context, req DeleteAdminAccountRequestObject) (DeleteAdminAccountResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminAccount403JSONResponse{forbidden("only an admin removes an account")}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveAccount(ctx, req.Account); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "account.remove", fmt.Sprint(req.Account), nil)
	})
	if errors.Is(err, store.ErrNoAccount) {
		return DeleteAdminAccount404JSONResponse{notFound404("no such account")}, nil
	} else if err != nil {
		return nil, err
	}
	return DeleteAdminAccount204Response{}, nil
}

// The signed-in player's own routes: reading themselves and the data we keep, deleting themselves, asking to be
// linked to a member, and setting their own country and zone.
package httpapi

import (
	"context"
	"errors"
	"strings"

	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/store"
)

func (s *server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	ratingDelta := RatingDeltaPreference(l.RatingDelta)
	if ratingDelta == "" {
		ratingDelta = RatingDeltaPreference("none")
	}
	unseenPulse := 0
	if l.Member != nil && l.Member.Player != "" {
		unseenPulse, err = s.ratings.UnseenPulseAchievements(ctx, l.Member.Player, l.PulseAchievementsSeenAt, s.now())
		if err != nil {
			return nil, err
		}
	}
	var unseenBlitz *UnseenBlitz
	if l.Member != nil {
		hash, _ := ctx.Value(sessionKey{}).([]byte)
		u, err := s.signIns.UnseenBlitz(ctx, hash, s.now())
		if err != nil {
			return nil, err
		}
		unseenBlitz = &UnseenBlitz{Count: u.Count, Tournament: nullableText(u.Slug), Edition: nullableText(u.Edition)}
	}
	me := Me{Provider: LoginProvider(l.Provider), Username: l.Username, DisplayName: l.DisplayName, Country: nullableText(l.Country), Zone: l.Zone,
		UnseenMovies: &l.UnseenMovies, UnseenPulseAchievements: &unseenPulse, PulseAchievementsSeenAt: l.PulseAchievementsSeenAt,
		UnseenNews: &l.UnseenNews, UnseenBlitz: unseenBlitz, DismissedBanner: l.DismissedBanner, Logins: make([]MyLogin, len(l.Logins)), CgeReady: s.signIns.CGEReady(),
		RatingDecimals: RatingDecimals(l.RatingDecimals), RatingDelta: ratingDelta, Language: languageOrNull(l.Language), Features: []string{}}
	for i, w := range l.Logins {
		me.Logins[i] = MyLogin{Provider: LoginProvider(w.Provider), Username: w.Username, DisplayName: w.DisplayName, Email: w.Email, OwnsExpansion: w.OwnsExpansion}
	}
	if l.Member != nil {
		me.Member = &MyMember{Name: l.Member.Name, Player: l.Member.Player, Banned: l.Banned, BanReason: l.BanReason}
	}
	if l.AdminRole != "" {
		role := Role(l.AdminRole)
		me.AdminRole = &role
		if keys, err := s.featuresSet(ctx, features.Admins); err != nil {
			s.log.Error("reading the feature settings failed", "request_id", requestID(ctx), "err", err)
		} else {
			me.Features = keys
		}
	}
	return GetMe200JSONResponse{Body: me, Headers: GetMe200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) GetMyData(ctx context.Context, _ GetMyDataRequestObject) (GetMyDataResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	k, err := s.signIns.KeptData(ctx, hash, s.now())
	if errors.Is(err, store.ErrNoSession) {
		return GetMyData401JSONResponse{SignedOutJSONResponse{Body: Error{Error: "not signed in"}, Headers: SignedOutResponseHeaders{CacheControl: cacheNone}}}, nil
	}
	if err != nil {
		return nil, err
	}
	a := k.Account
	keptDelta := RatingDeltaPreference(a.RatingDelta)
	if keptDelta == "" {
		keptDelta = RatingDeltaPreference("none")
	}
	d := MyData{
		Account: MyDataAccount{CreatedAt: a.CreatedAt, Country: nullableText(a.Country), Zone: nullableText(a.Zone), LinkedAt: a.LinkedAt, AutoLink: a.AutoLink,
			RatingDecimals: RatingDecimals(a.RatingDecimals), RatingDelta: keptDelta, Language: languageOrNull(a.Language),
			BlitzEmail: a.Blitz.Email, BlitzDiscord: a.Blitz.Discord, BlitzPush: a.Blitz.Push},
		Logins: make([]MyDataLogin, len(k.Logins)), SignUps: make([]MyDataSignUp, len(k.SignUps)),
		Sessions: make([]MyDataSession, len(k.Sessions)), EmailLinks: make([]MyDataEmailLink, len(k.EmailLinks)),
		Feedback: myFeedback(k.Feedback),
	}
	if a.LinkedHow != "" {
		how := LinkedHow(a.LinkedHow)
		d.Account.LinkedHow = &how
	}
	for i, l := range k.Logins {
		d.Logins[i] = MyDataLogin{Provider: LoginProvider(l.Provider), Id: l.Subject, Username: l.Username, DisplayName: l.DisplayName,
			Email: l.Email, CreatedAt: l.CreatedAt, SignedInAt: l.SignedInAt, OwnsExpansion: l.OwnsExpansion}
	}
	if m := k.Member; m != nil {
		d.Member = &MyDataMember{Name: m.Name, CgeUser: m.CGEUser, Player: m.Player, DiscordName: m.DiscordName, Email: m.Email,
			Country: nullableText(m.Country), Zone: m.Zone, Banned: m.Banned, BanReason: m.BanReason, BannedAt: m.BannedAt, CreatedAt: m.CreatedAt}
	}
	if p := k.Pulse; p != nil {
		d.Pulse = &MyDataPulse{Modes: orNone(p.Modes), FallbackModes: orNone(p.FallbackModes), Partners: orNone(p.Partners), StayQueued: p.StayQueued,
			DiscordAlerts: p.DiscordAlerts, PushAlerts: p.PushAlerts, PushDevices: orNone(p.PushDevices), QueuedFor: orNone(p.QueuedFor), Teams: orNone(p.Teams)}
	}
	for i, u := range k.SignUps {
		d.SignUps[i] = MyDataSignUp{Tournament: u.Tournament, Name: u.Name, SignedUpAt: u.SignedUpAt}
	}
	for i, x := range k.Sessions {
		d.Sessions[i] = MyDataSession{Provider: LoginProvider(x.Provider), CreatedAt: x.CreatedAt, EndsAt: x.Ends, ThisBrowser: x.ThisBrowser}
	}
	for i, l := range k.EmailLinks {
		d.EmailLinks[i] = MyDataEmailLink{Address: l.Address, ReturnPath: l.ReturnPath, CreatedAt: l.CreatedAt, ExpiresAt: l.ExpiresAt,
			UsedAt: l.UsedAt, KeptUntil: l.KeptUntil}
	}
	return GetMyData200JSONResponse{Body: d, Headers: GetMyData200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) DeleteMe(ctx context.Context, _ DeleteMeRequestObject) (DeleteMeResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.DeleteAccount(ctx, hash, s.now())
	if errors.Is(err, store.ErrNoSession) {
		return DeleteMe401JSONResponse{SignedOutJSONResponse{Body: Error{Error: "not signed in"}, Headers: SignedOutResponseHeaders{CacheControl: cacheNone}}}, nil
	}
	if err != nil {
		return nil, err
	}
	return signedOut{}, nil
}

func (s *server) PatchMyDetails(ctx context.Context, req PatchMyDetailsRequestObject) (PatchMyDetailsResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return PatchMyDetails400JSONResponse{badRequest400("a country, a zone, or both")}, nil
	}
	if z := req.Body.Zone; z != nil {
		if msg := zoneProblem(strings.TrimSpace(*z)); msg != "" {
			return PatchMyDetails400JSONResponse{badRequest400(msg)}, nil
		}
	}
	err = s.signIns.SetOwnDetails(ctx, l.ID, req.Body.Country, req.Body.Zone)
	switch {
	case errors.Is(err, store.ErrBadMember):
		return PatchMyDetails400JSONResponse{badRequest400("a country as its two-letter ISO code (NZ), and a time zone")}, nil
	case err != nil:
		return nil, err
	}
	return PatchMyDetails204Response{}, nil
}

func (s *server) PatchMyPreferences(ctx context.Context, req PatchMyPreferencesRequestObject) (PatchMyPreferencesResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil || (req.Body.RatingDecimals == nil && req.Body.RatingDelta == nil && req.Body.Language == nil) {
		return PatchMyPreferences400JSONResponse{badRequest400("rating_decimals, rating_delta, language, or several")}, nil
	}
	var p store.DisplayPreferences
	if req.Body.RatingDecimals != nil {
		v := int(*req.Body.RatingDecimals)
		p.Decimals = &v
	}
	if req.Body.RatingDelta != nil {
		v := string(*req.Body.RatingDelta)
		p.Delta = &v
	}
	if req.Body.Language != nil {
		v := string(*req.Body.Language)
		p.Language = &v
	}
	err = s.signIns.SetDisplayPreferences(ctx, l.ID, p)
	switch {
	case errors.Is(err, store.ErrBadPreference):
		return PatchMyPreferences400JSONResponse{badRequest400(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PatchMyPreferences204Response{}, nil
}

func (s *server) GetCountries(context.Context, GetCountriesRequestObject) (GetCountriesResponseObject, error) {
	return GetCountries200JSONResponse{Body: store.CountryCodes(), Headers: GetCountries200ResponseHeaders{CacheControl: cacheDay}}, nil
}

// languageOrNull is a saved language, or null when none was chosen.
func languageOrNull(code string) *Language {
	if code == "" {
		return nil
	}
	l := Language(code)
	return &l
}

// orNone is list, or an empty one for nil, so JSON holds [] and never null.
func orNone[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

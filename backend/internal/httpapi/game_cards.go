// Shared leader and wonder logs per game and aggregated card statistics.
package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/cardvision"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/ttacards"
)

// CardParser extracts leaders and wonders per seat from an end-screen screenshot.
type CardParser interface {
	Configured() bool
	ParseScreenshotWithSprites(ctx context.Context, apiKeyOverride, mimeType string, imageBytes []byte, seats []cardvision.SeatPlayer, sprites []store.CardSprite) (cardvision.ParseResult, error)
}

func (s *server) GetGameCards(ctx context.Context, req GetGameCardsRequestObject) (GetGameCardsResponseObject, error) {
	if req.GameId < 1 {
		return GetGameCards400JSONResponse{badRequestBody("bad parameter: game_id")}, nil
	}
	gc, err := s.ratings.GameCards(ctx, req.GameId)
	if errors.Is(err, store.ErrGameNotFound) {
		return GetGameCards404JSONResponse{notFound404("no such played game")}, nil
	}
	if err != nil {
		return nil, err
	}
	seats := make([]GameSeatCards, len(gc.Seats))
	for i, seat := range gc.Seats {
		leaders := seat.Leaders
		if leaders == nil {
			leaders = []string{}
		}
		wonders := seat.Wonders
		if wonders == nil {
			wonders = []string{}
		}
		seats[i] = GameSeatCards{
			Seat:      seat.Seat,
			Player:    seat.Player,
			Placement: seat.Placement,
			Culture:   float32(seat.Culture),
			Leaders:   leaders,
			Wonders:   wonders,
		}
	}
	return GetGameCards200JSONResponse{
		Body: GameCards{
			GameId:      gc.GameID,
			Name:        gc.Name,
			Date:        openapi_types.Date{Time: gc.Date},
			PlayerCount: gc.PlayerCount,
			Rated:       gc.Rated,
			Seats:       seats,
		},
		Headers: GetGameCards200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetCardStats(ctx context.Context, req GetCardStatsRequestObject) (GetCardStatsResponseObject, error) {
	var f store.CardStatsFilter
	if req.Params.Player != nil {
		if len(*req.Params.Player) > 200 {
			return GetCardStats400JSONResponse{badRequestBody("bad parameter: player")}, nil
		}
		f.Player = *req.Params.Player
	}
	if req.Params.Players != nil {
		f.Players = int(*req.Params.Players)
	}
	if req.Params.Seat != nil {
		f.Seat = *req.Params.Seat
	}
	if req.Params.Rated != nil {
		f.Rated = string(*req.Params.Rated)
	}
	if req.Params.Kind != nil {
		f.Kind = string(*req.Params.Kind)
	}
	if req.Params.Age != nil {
		f.Age = string(*req.Params.Age)
	}
	if req.Params.Format != nil {
		f.Format = string(*req.Params.Format)
	}
	if req.Params.Series != nil {
		if len(*req.Params.Series) > 100 {
			return GetCardStats400JSONResponse{badRequestBody("bad parameter: series")}, nil
		}
		f.Series = *req.Params.Series
	}
	if req.Params.Year != nil {
		if *req.Params.Year < 2015 || *req.Params.Year > 2099 {
			return GetCardStats400JSONResponse{badRequestBody("bad parameter: year")}, nil
		}
		f.Year = *req.Params.Year
	}
	if req.Params.Tier != nil {
		f.Tier = string(*req.Params.Tier)
	}
	if req.Params.Matchup != nil {
		f.Matchup = string(*req.Params.Matchup)
	}
	if req.Params.Time != nil {
		f.Time = string(*req.Params.Time)
	}
	res, err := s.ratings.CardStats(ctx, f)
	if err != nil {
		return nil, err
	}
	optFloat32 := func(v *float64) *float32 {
		if v == nil {
			return nil
		}
		f32 := float32(*v)
		return &f32
	}
	cards := make([]CardStat, len(res.Cards))
	for i, c := range res.Cards {
		gApps := c.GlickoAppearances
		cards[i] = CardStat{
			Id:                c.ID,
			Name:              c.Name,
			Age:               CardStatAge(c.Age),
			Kind:              CardStatKind(c.Kind),
			Appearances:       c.Appearances,
			Wins:              c.Wins,
			AvgScore:          float32(c.AvgScore),
			WinRateDelta:      optFloat32(c.WinRateDelta),
			AvgScoreDelta:     optFloat32(c.AvgScoreDelta),
			GlickoDelta:       optFloat32(c.GlickoDelta),
			GlickoAppearances: &gApps,
			CardElo:           optFloat32(c.CardElo),
			CardEloSe:         optFloat32(c.CardEloSE),
		}
	}
	availSeries := make([]CardStatsSeriesOption, len(res.AvailableSeries))
	for i, o := range res.AvailableSeries {
		availSeries[i] = CardStatsSeriesOption{Slug: o.Slug, Name: o.Name, Games: o.Games}
	}
	availYears := res.AvailableYears
	if availYears == nil {
		availYears = []int{}
	}
	availTiers := make([]CardStatsTierOption, len(res.AvailableTiers))
	for i, o := range res.AvailableTiers {
		availTiers[i] = CardStatsTierOption{
			Id:        o.ID,
			Label:     o.Label,
			MinRating: optFloat32(o.MinRating),
			MaxRating: optFloat32(o.MaxRating),
		}
	}
	baseline := CardStatsBaseline{
		LoggedSeats: res.Baseline.LoggedSeats,
		WinRate:     float32(res.Baseline.WinRate),
		AvgScore:    float32(res.Baseline.AvgScore),
		GlickoDelta: optFloat32(res.Baseline.GlickoDelta),
		GlickoSeats: res.Baseline.GlickoSeats,
	}
	return GetCardStats200JSONResponse{
		Body: CardStats{
			LoggedGames:     res.LoggedGames,
			Baseline:        &baseline,
			Cards:           cards,
			AvailableSeries: &availSeries,
			AvailableYears:  &availYears,
			AvailableTiers:  &availTiers,
		},
		Headers: GetCardStats200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetCardDetail(ctx context.Context, req GetCardDetailRequestObject) (GetCardDetailResponseObject, error) {
	if _, ok := ttacards.LookupStatCard(req.CardId); !ok {
		return GetCardDetail404JSONResponse{notFound404("unknown card")}, nil
	}
	var withIDs []string
	if req.Params.With != nil && strings.TrimSpace(*req.Params.With) != "" {
		seen := map[string]bool{req.CardId: true}
		for _, part := range strings.Split(*req.Params.With, ",") {
			id := strings.TrimSpace(part)
			if id == "" || seen[id] {
				continue
			}
			if _, ok := ttacards.LookupStatCard(id); !ok {
				return GetCardDetail400JSONResponse{badRequestBody("unknown card in with: " + id)}, nil
			}
			seen[id] = true
			withIDs = append(withIDs, id)
			if len(withIDs) > 12 {
				return GetCardDetail400JSONResponse{badRequestBody("too many cards in with (max 12)")}, nil
			}
		}
	}
	var f store.CardStatsFilter
	if req.Params.Player != nil {
		if len(*req.Params.Player) > 200 {
			return GetCardDetail400JSONResponse{badRequestBody("bad parameter: player")}, nil
		}
		f.Player = *req.Params.Player
	}
	if req.Params.Seat != nil {
		f.Seat = *req.Params.Seat
	}
	if req.Params.Rated != nil {
		f.Rated = string(*req.Params.Rated)
	}
	if req.Params.Format != nil {
		f.Format = string(*req.Params.Format)
	}
	if req.Params.Series != nil {
		if len(*req.Params.Series) > 100 {
			return GetCardDetail400JSONResponse{badRequestBody("bad parameter: series")}, nil
		}
		f.Series = *req.Params.Series
	}
	if req.Params.Year != nil {
		if *req.Params.Year < 2015 || *req.Params.Year > 2099 {
			return GetCardDetail400JSONResponse{badRequestBody("bad parameter: year")}, nil
		}
		f.Year = *req.Params.Year
	}
	if req.Params.Tier != nil {
		f.Tier = string(*req.Params.Tier)
	}
	if req.Params.Matchup != nil {
		f.Matchup = string(*req.Params.Matchup)
	}
	if req.Params.Time != nil {
		f.Time = string(*req.Params.Time)
	}
	page := 1
	if req.Params.Page != nil {
		if *req.Params.Page < 1 {
			return GetCardDetail400JSONResponse{badRequestBody("bad parameter: page")}, nil
		}
		page = *req.Params.Page
	}
	res, err := s.ratings.CardDetail(ctx, req.CardId, withIDs, f, page)
	if errors.Is(err, store.ErrBadGameCards) {
		return GetCardDetail400JSONResponse{badRequestBody(err.Error())}, nil
	}
	if err != nil {
		return nil, err
	}

	var names []string
	for _, item := range res.Games.Items {
		names = append(names, item.Holder.Player)
		for _, seat := range item.Seats {
			names = append(names, seat.Player)
		}
	}
	hidden, err := s.ratings.HiddenNames(ctx, names)
	if err != nil {
		return nil, err
	}
	mask := func(n string) string {
		if hidden[n] {
			return store.DeletedPlayer
		}
		return n
	}
	optFloat32 := func(v *float64) *float32 {
		if v == nil {
			return nil
		}
		f32 := float32(*v)
		return &f32
	}

	withRefs := make([]CardRef, len(res.WithCards))
	for i, c := range res.WithCards {
		withRefs[i] = CardRef{Id: c.ID, Name: c.Name, Age: CardRefAge(c.Age), Kind: CardRefKind(c.Kind)}
	}
	byFmt := make([]CardFormatStat, len(res.ByFormat))
	for i, bf := range res.ByFormat {
		gApps := bf.GlickoAppearances
		byFmt[i] = CardFormatStat{
			Format:            CardFormatStatFormat(bf.Format),
			Appearances:       bf.Appearances,
			Wins:              bf.Wins,
			AvgScore:          float32(bf.AvgScore),
			WinRateDelta:      optFloat32(bf.WinRateDelta),
			AvgScoreDelta:     optFloat32(bf.AvgScoreDelta),
			GlickoDelta:       optFloat32(bf.GlickoDelta),
			GlickoAppearances: &gApps,
		}
	}
	items := make([]CardGameRow, len(res.Games.Items))
	for i, g := range res.Games.Items {
		seats := make([]CardGameSeat, len(g.Seats))
		for j, st := range g.Seats {
			seats[j] = CardGameSeat{Seat: st.Seat, Player: mask(st.Player), Place: st.Place, Culture: float32(st.Culture)}
		}
		items[i] = CardGameRow{
			GameId:      g.GameID,
			Date:        openapi_types.Date{Time: g.Date},
			Tournament:  g.Tournament,
			PlayerCount: g.PlayerCount,
			Rated:       g.Rated,
			Superblitz:  g.SuperBlitz,
			ReplayCode:  g.ReplayCode,
			Holder: CardGameHolder{
				Seat:        g.Holder.Seat,
				Player:      mask(g.Holder.Player),
				Place:       g.Holder.Place,
				Culture:     float32(g.Holder.Culture),
				NormScore:   float32(g.Holder.NormScore),
				GlickoDelta: optFloat32(g.Holder.GlickoDelta),
			},
			Seats: seats,
		}
	}
	availSeries := make([]CardStatsSeriesOption, len(res.AvailableSeries))
	for i, o := range res.AvailableSeries {
		availSeries[i] = CardStatsSeriesOption{Slug: o.Slug, Name: o.Name, Games: o.Games}
	}
	availYears := res.AvailableYears
	if availYears == nil {
		availYears = []int{}
	}
	availTiers := make([]CardStatsTierOption, len(res.AvailableTiers))
	for i, o := range res.AvailableTiers {
		availTiers[i] = CardStatsTierOption{
			Id:        o.ID,
			Label:     o.Label,
			MinRating: optFloat32(o.MinRating),
			MaxRating: optFloat32(o.MaxRating),
		}
	}
	gApps := res.Stats.GlickoAppearances
	return GetCardDetail200JSONResponse{
		Body: CardDetail{
			Card:        CardRef{Id: res.Card.ID, Name: res.Card.Name, Age: CardRefAge(res.Card.Age), Kind: CardRefKind(res.Card.Kind)},
			WithCards:   withRefs,
			LoggedGames: res.LoggedGames,
			Baseline: CardStatsBaseline{
				LoggedSeats: res.Baseline.LoggedSeats,
				WinRate:     float32(res.Baseline.WinRate),
				AvgScore:    float32(res.Baseline.AvgScore),
				GlickoDelta: optFloat32(res.Baseline.GlickoDelta),
				GlickoSeats: res.Baseline.GlickoSeats,
			},
			Stats: CardStat{
				Id:                res.Stats.ID,
				Name:              res.Stats.Name,
				Age:               CardStatAge(res.Stats.Age),
				Kind:              CardStatKind(res.Stats.Kind),
				Appearances:       res.Stats.Appearances,
				Wins:              res.Stats.Wins,
				AvgScore:          float32(res.Stats.AvgScore),
				WinRateDelta:      optFloat32(res.Stats.WinRateDelta),
				AvgScoreDelta:     optFloat32(res.Stats.AvgScoreDelta),
				GlickoDelta:       optFloat32(res.Stats.GlickoDelta),
				GlickoAppearances: &gApps,
				CardElo:           optFloat32(res.Stats.CardElo),
				CardEloSe:         optFloat32(res.Stats.CardEloSE),
			},
			ByFormat: byFmt,
			Games: CardGamesPage{
				Page:  res.Games.Page,
				Pages: res.Games.Pages,
				Total: res.Games.Total,
				Items: items,
			},
			AvailableSeries: &availSeries,
			AvailableYears:  &availYears,
			AvailableTiers:  &availTiers,
		},
		Headers: GetCardDetail200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PutMyGameCards(ctx context.Context, req PutMyGameCardsRequestObject) (PutMyGameCardsResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return PutMyGameCards403JSONResponse{forbidden("logging game cards is currently limited to admins")}, nil
	}
	if req.GameId < 1 {
		return PutMyGameCards400JSONResponse{badRequestBody("bad parameter: game_id")}, nil
	}
	if req.Body == nil {
		return PutMyGameCards400JSONResponse{badRequestBody("missing request body")}, nil
	}
	var playerID int64
	if l.Member != nil {
		playerID = l.Member.PlayerID
	}
	isAdmin := l.AdminRole == store.RoleAdmin
	seats := make([]store.SeatCardsInput, len(req.Body.Seats))
	for i, sc := range req.Body.Seats {
		seats[i] = store.SeatCardsInput{Seat: sc.Seat, Leaders: sc.Leaders, Wonders: sc.Wonders}
	}
	err = s.signIns.SaveGameCards(ctx, l.ID, playerID, isAdmin, req.GameId, seats)
	switch {
	case errors.Is(err, store.ErrGameNotFound):
		return PutMyGameCards404JSONResponse{notFound404("no such played game")}, nil
	case errors.Is(err, store.ErrNotParticipant):
		return PutMyGameCards403JSONResponse{forbidden("only game participants or admins can log cards for this game")}, nil
	case errors.Is(err, store.ErrBadGameCards):
		return PutMyGameCards400JSONResponse{badRequestBody(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutMyGameCards204Response{}, nil
}

func (s *server) PostMyGameCardsParse(ctx context.Context, req PostMyGameCardsParseRequestObject) (PostMyGameCardsParseResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return PostMyGameCardsParse403JSONResponse{forbidden("screenshot parsing is currently limited to admins")}, nil
	}
	if req.GameId < 1 {
		return PostMyGameCardsParse400JSONResponse{badRequestBody("bad parameter: game_id")}, nil
	}
	if req.Body == nil || req.Body.Data == "" {
		return PostMyGameCardsParse400JSONResponse{badRequestBody("missing screenshot data")}, nil
	}
	var apiKeyOverride string
	if req.Body.ApiKey != nil && l.AdminRole == store.RoleAdmin {
		apiKeyOverride = *req.Body.ApiKey
	}
	if s.cardParser == nil {
		return PostMyGameCardsParse503JSONResponse{unavailable503("screenshot parsing is not configured")}, nil
	}
	imageBytes, err := base64.StdEncoding.DecodeString(req.Body.Data)
	if err != nil {
		return PostMyGameCardsParse400JSONResponse{badRequestBody("bad base64 screenshot data")}, nil
	}
	gc, err := s.ratings.GameCards(ctx, req.GameId)
	if errors.Is(err, store.ErrGameNotFound) {
		return PostMyGameCardsParse404JSONResponse{notFound404("no such played game")}, nil
	}
	if err != nil {
		return nil, err
	}
	seatPlayers := make([]cardvision.SeatPlayer, len(gc.Seats))
	for i, seat := range gc.Seats {
		seatPlayers[i] = cardvision.SeatPlayer{
			Seat:      seat.Seat,
			Player:    seat.Player,
			Placement: seat.Placement,
			Culture:   seat.Culture,
		}
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	parsed, err := s.cardParser.ParseScreenshotWithSprites(ctx, apiKeyOverride, string(req.Body.MimeType), imageBytes, seatPlayers, sprites)
	var upErr *cardvision.UpstreamError
	switch {
	case errors.Is(err, cardvision.ErrNotConfigured):
		return PostMyGameCardsParse503JSONResponse{unavailable503("screenshot parsing is not configured — enter your Gemini API key in Account settings or set CARDS_GEMINI_API_KEY on the server")}, nil
	case errors.Is(err, cardvision.ErrBadImage):
		return PostMyGameCardsParse400JSONResponse{badRequestBody(err.Error())}, nil
	case errors.As(err, &upErr):
		if upErr.Status >= 400 && upErr.Status < 500 && upErr.Status != 429 {
			return PostMyGameCardsParse400JSONResponse{badRequestBody(upErr.Error())}, nil
		}
		return PostMyGameCardsParse503JSONResponse{unavailable503(upErr.Error())}, nil
	case err != nil:
		return nil, err
	}
	out := make([]SeatCardsInput, len(parsed.Seats))
	for i, sc := range parsed.Seats {
		out[i] = SeatCardsInput{Seat: sc.Seat, Leaders: sc.Leaders, Wonders: sc.Wonders}
	}
	icons := make([]DetectedIcon, len(parsed.DetectedIcons))
	for i, ic := range parsed.DetectedIcons {
		icons[i] = DetectedIcon{
			Seat:       ic.Seat,
			Kind:       DetectedIconKind(ic.Kind),
			Index:      ic.Index,
			CardId:     ic.CardID,
			Confidence: float32(ic.Confidence),
			Source:     DetectedIconSource(ic.Source),
			Thumbnail:  ic.Thumbnail,
			Signature:  ic.Signature,
		}
	}
	return PostMyGameCardsParse200JSONResponse{
		Body: ParseGameCardsResponse{
			Seats:          out,
			DetectedIcons:  icons,
			LearnedLeaders: parsed.LearnedLeaders,
			LearnedWonders: parsed.LearnedWonders,
			UsedAi:         parsed.UsedAI,
		},
		Headers: PostMyGameCardsParse200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetMyCardSprites(ctx context.Context, _ GetMyCardSpritesRequestObject) (GetMyCardSpritesResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return GetMyCardSprites403JSONResponse{forbidden("viewing card sprites is limited to admins")}, nil
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]CardSpriteItem, len(sprites))
	for i, sp := range sprites {
		items[i] = CardSpriteItem{
			SpriteId:  sp.SpriteID,
			CardId:    sp.CardID,
			Kind:      CardSpriteItemKind(sp.Kind),
			Thumbnail: sp.Thumbnail,
			CreatedAt: sp.CreatedAt,
		}
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return GetMyCardSprites200JSONResponse{
		Body: CardSpritesListResponse{
			Sprites:        items,
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: GetMyCardSprites200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostMyCardSprites(ctx context.Context, req PostMyCardSpritesRequestObject) (PostMyCardSpritesResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return PostMyCardSprites403JSONResponse{forbidden("learning card sprites is limited to admins")}, nil
	}
	if req.Body == nil {
		return PostMyCardSprites400JSONResponse{badRequestBody("missing request body")}, nil
	}
	items := make([]store.CardSpriteInput, len(req.Body.Sprites))
	for i, sp := range req.Body.Sprites {
		thumb := ""
		if sp.Thumbnail != nil {
			thumb = *sp.Thumbnail
		}
		items[i] = store.CardSpriteInput{
			CardID:    sp.CardId,
			Kind:      ttacards.Kind(sp.Kind),
			Signature: sp.Signature,
			Thumbnail: thumb,
		}
	}
	saved, err := s.signIns.SaveCardSprites(ctx, l.ID, items)
	if errors.Is(err, store.ErrBadGameCards) {
		return PostMyCardSprites400JSONResponse{badRequestBody(err.Error())}, nil
	}
	if err != nil {
		return nil, err
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return PostMyCardSprites200JSONResponse{
		Body: SaveCardSpritesResponse{
			Saved:          saved,
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: PostMyCardSprites200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PatchMyCardSprite(ctx context.Context, req PatchMyCardSpriteRequestObject) (PatchMyCardSpriteResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return PatchMyCardSprite403JSONResponse{forbidden("editing card sprites is limited to admins")}, nil
	}
	if req.SpriteId < 1 {
		return PatchMyCardSprite400JSONResponse{badRequestBody("bad parameter: sprite_id")}, nil
	}
	if req.Body == nil || req.Body.CardId == "" {
		return PatchMyCardSprite400JSONResponse{badRequestBody("missing card_id")}, nil
	}
	updated, err := s.signIns.UpdateCardSprite(ctx, req.SpriteId, req.Body.CardId)
	switch {
	case errors.Is(err, store.ErrSpriteNotFound):
		return PatchMyCardSprite404JSONResponse{notFound404("no such card sprite")}, nil
	case errors.Is(err, store.ErrBadGameCards):
		return PatchMyCardSprite400JSONResponse{badRequestBody(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return PatchMyCardSprite200JSONResponse{
		Body: UpdateCardSpriteResponse{
			Sprite: CardSpriteItem{
				SpriteId:  updated.SpriteID,
				CardId:    updated.CardID,
				Kind:      CardSpriteItemKind(updated.Kind),
				Thumbnail: updated.Thumbnail,
				CreatedAt: updated.CreatedAt,
			},
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: PatchMyCardSprite200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) DeleteMyCardSprite(ctx context.Context, req DeleteMyCardSpriteRequestObject) (DeleteMyCardSpriteResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.AdminRole != store.RoleAdmin {
		return DeleteMyCardSprite403JSONResponse{forbidden("deleting card sprites is limited to admins")}, nil
	}
	if req.SpriteId < 1 {
		return DeleteMyCardSprite400JSONResponse{badRequestBody("bad parameter: sprite_id")}, nil
	}
	err = s.signIns.DeleteCardSprite(ctx, req.SpriteId)
	if errors.Is(err, store.ErrSpriteNotFound) {
		return DeleteMyCardSprite404JSONResponse{notFound404("no such card sprite")}, nil
	}
	if err != nil {
		return nil, err
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return DeleteMyCardSprite200JSONResponse{
		Body: DeleteCardSpriteResponse{
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: DeleteMyCardSprite200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetAdminCardSprites(ctx context.Context, _ GetAdminCardSpritesRequestObject) (GetAdminCardSpritesResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminCardSprites403JSONResponse{forbidden("viewing card sprites is limited to admins")}, nil
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]CardSpriteItem, len(sprites))
	for i, sp := range sprites {
		items[i] = CardSpriteItem{
			SpriteId:  sp.SpriteID,
			CardId:    sp.CardID,
			Kind:      CardSpriteItemKind(sp.Kind),
			Thumbnail: sp.Thumbnail,
			CreatedAt: sp.CreatedAt,
		}
	}
	rawBaked := cardvision.BakedSprites()
	baked := make([]BakedCardSpriteItem, len(rawBaked))
	for i, b := range rawBaked {
		baked[i] = BakedCardSpriteItem{
			CardId:    b.CardID,
			Kind:      BakedCardSpriteItemKind(b.Kind),
			Thumbnail: b.Thumbnail,
		}
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return GetAdminCardSprites200JSONResponse{
		Body: AdminCardSpritesResponse{
			Baked:          baked,
			Sprites:        items,
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: GetAdminCardSprites200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PatchAdminCardSprite(ctx context.Context, req PatchAdminCardSpriteRequestObject) (PatchAdminCardSpriteResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return PatchAdminCardSprite403JSONResponse{forbidden("editing card sprites is limited to admins")}, nil
	}
	if req.SpriteId < 1 {
		return PatchAdminCardSprite400JSONResponse{badRequestBody("bad parameter: sprite_id")}, nil
	}
	if req.Body == nil || req.Body.CardId == "" {
		return PatchAdminCardSprite400JSONResponse{badRequestBody("missing card_id")}, nil
	}
	updated, err := s.signIns.UpdateCardSprite(ctx, req.SpriteId, req.Body.CardId)
	switch {
	case errors.Is(err, store.ErrSpriteNotFound):
		return PatchAdminCardSprite404JSONResponse{notFound404("no such card sprite")}, nil
	case errors.Is(err, store.ErrBadGameCards):
		return PatchAdminCardSprite400JSONResponse{badRequestBody(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return PatchAdminCardSprite200JSONResponse{
		Body: UpdateCardSpriteResponse{
			Sprite: CardSpriteItem{
				SpriteId:  updated.SpriteID,
				CardId:    updated.CardID,
				Kind:      CardSpriteItemKind(updated.Kind),
				Thumbnail: updated.Thumbnail,
				CreatedAt: updated.CreatedAt,
			},
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: PatchAdminCardSprite200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) DeleteAdminCardSprite(ctx context.Context, req DeleteAdminCardSpriteRequestObject) (DeleteAdminCardSpriteResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return DeleteAdminCardSprite403JSONResponse{forbidden("deleting card sprites is limited to admins")}, nil
	}
	if req.SpriteId < 1 {
		return DeleteAdminCardSprite400JSONResponse{badRequestBody("bad parameter: sprite_id")}, nil
	}
	err := s.signIns.DeleteCardSprite(ctx, req.SpriteId)
	if errors.Is(err, store.ErrSpriteNotFound) {
		return DeleteAdminCardSprite404JSONResponse{notFound404("no such card sprite")}, nil
	}
	if err != nil {
		return nil, err
	}
	sprites, err := s.ratings.CardSprites(ctx)
	if err != nil {
		return nil, err
	}
	learnedL, learnedW := cardvision.CountLearnedSprites(sprites)
	return DeleteAdminCardSprite200JSONResponse{
		Body: DeleteCardSpriteResponse{
			LearnedLeaders: learnedL,
			LearnedWonders: learnedW,
		},
		Headers: DeleteAdminCardSprite200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostAdminGameCardsImport(ctx context.Context, req PostAdminGameCardsImportRequestObject) (PostAdminGameCardsImportResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	} else if !ok {
		return PostAdminGameCardsImport403JSONResponse{forbidden("importing game cards is limited to admins")}, nil
	}
	if req.Body == nil {
		return PostAdminGameCardsImport400JSONResponse{badRequestBody("missing request body")}, nil
	}
	dryRun := req.Body.DryRun != nil && *req.Body.DryRun
	overwrite := req.Body.Overwrite != nil && *req.Body.Overwrite
	items := make([]store.ImportGameCardsInput, len(req.Body.Games))
	for i, g := range req.Body.Games {
		ps := make([]store.ImportPlacementInput, len(g.Placements))
		for j, p := range g.Placements {
			var pname, oname string
			if p.PlayerName != nil {
				pname = *p.PlayerName
			}
			if p.OcrName != nil {
				oname = *p.OcrName
			}
			ps[j] = store.ImportPlacementInput{
				Placement:  p.Placement,
				Seat:       p.Seat,
				PlayerName: pname,
				OcrName:    oname,
				Leaders:    p.Leaders,
				Wonders:    p.Wonders,
			}
		}
		items[i] = store.ImportGameCardsInput{
			ShareCode:  g.ShareCode,
			SeatCount:  g.SeatCount,
			Placements: ps,
		}
	}

	var res store.GameCardsImportResult
	if dryRun {
		res, err = s.admins.ImportGameCards(ctx, items, true, overwrite)
	} else {
		err = s.admins.Change(ctx, func(tx Admins) error {
			var txErr error
			res, txErr = tx.ImportGameCards(ctx, items, false, overwrite)
			if txErr != nil {
				return txErr
			}
			return tx.Audit(ctx, me.DiscordID, "game_cards.import", fmt.Sprintf("%d games", res.ImportedGames), map[string]any{
				"total_games":           res.TotalGames,
				"matched_games":         res.MatchedGames,
				"imported_games":        res.ImportedGames,
				"skipped_existing":      res.SkippedExisting,
				"unmatched_games":       res.UnmatchedGames,
				"mismatched_seat_count": res.MismatchedSeatCount,
				"seats_imported":        res.SeatsImported,
				"overwrite":             overwrite,
			})
		})
	}
	if errors.Is(err, store.ErrBadGameCards) {
		return PostAdminGameCardsImport400JSONResponse{badRequestBody(err.Error())}, nil
	}
	if err != nil {
		return nil, err
	}

	mappings := make([]AdminImportGamePreview, len(res.Mappings))
	for i, m := range res.Mappings {
		seats := make([]AdminImportSeatPreview, len(m.Seats))
		for j, sp := range m.Seats {
			seats[j] = AdminImportSeatPreview{
				Placement:    sp.Placement,
				Seat:         sp.Seat,
				Player:       sp.Player,
				OcrName:      sp.OcrName,
				Method:       AdminImportSeatPreviewMethod(sp.Method),
				LeadersCount: sp.LeadersCount,
				WondersCount: sp.WondersCount,
			}
		}
		mappings[i] = AdminImportGamePreview{
			ShareCode:     m.ShareCode,
			GameId:        m.GameID,
			GameName:      m.GameName,
			Date:          openapi_types.Date{Time: m.Date},
			Rated:         m.Rated,
			AlreadyLogged: m.AlreadyLogged,
			Action:        AdminImportGamePreviewAction(m.Action),
			Seats:         seats,
		}
	}
	unmatched := res.UnmatchedCodes
	if unmatched == nil {
		unmatched = []string{}
	}
	mismatched := res.MismatchedCodes
	if mismatched == nil {
		mismatched = []string{}
	}
	return PostAdminGameCardsImport200JSONResponse{
		Body: AdminGameCardsImportResponse{
			DryRun:              res.DryRun,
			TotalGames:          res.TotalGames,
			MatchedGames:        res.MatchedGames,
			ImportedGames:       res.ImportedGames,
			SkippedExisting:     res.SkippedExisting,
			UnmatchedGames:      res.UnmatchedGames,
			MismatchedSeatCount: res.MismatchedSeatCount,
			SeatsImported:       res.SeatsImported,
			BySeat:              res.BySeat,
			ByName:              res.ByName,
			ByRank:              res.ByRank,
			UnmatchedCodes:      unmatched,
			MismatchedCodes:     mismatched,
			Mappings:            mappings,
		},
		Headers: PostAdminGameCardsImport200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

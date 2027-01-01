// Admin preview and plain-text download of filtered replay share codes.
package httpapi

import (
	"context"
	"fmt"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

type rawReplayCodesParams struct {
	cardsLogged *string
	format      *string
	time        *string
	series      *string
	year        *int
	from        *openapi_types.Date
	to          *openapi_types.Date
	rated       *string
	tier        *string
	player      *string
	order       *string
	limit       *int
}

func optStr[T ~string](p *T) *string {
	if p == nil {
		return nil
	}
	s := string(*p)
	return &s
}

func parseReplayCodesFilter(p rawReplayCodesParams) (store.ReplayCodesFilter, string) {
	var f store.ReplayCodesFilter
	if p.cardsLogged != nil {
		switch *p.cardsLogged {
		case "unlogged", "all", "logged":
			f.CardsLogged = *p.cardsLogged
		default:
			return f, "bad parameter: cards_logged"
		}
	}
	if p.format != nil {
		switch *p.format {
		case "2p", "3p", "4p", "4p_ffa", "2v2":
			f.Format = *p.format
		default:
			return f, "bad parameter: format"
		}
	}
	if p.time != nil {
		switch *p.time {
		case "all", "superblitz", "rest":
			f.Time = *p.time
		default:
			return f, "bad parameter: time"
		}
	}
	if p.series != nil {
		if len(*p.series) > 100 {
			return f, "bad parameter: series"
		}
		f.Series = strings.TrimSpace(*p.series)
	}
	if p.year != nil {
		if *p.year < 2015 || *p.year > 2099 {
			return f, "bad parameter: year"
		}
		f.Year = *p.year
	}
	if p.from != nil {
		t := p.from.Time.UTC()
		f.From = &t
	}
	if p.to != nil {
		t := p.to.Time.UTC()
		f.To = &t
	}
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		return f, "bad parameter: from must be on or before to"
	}
	if p.rated != nil {
		switch *p.rated {
		case "all", "rated", "unrated":
			f.Rated = *p.rated
		default:
			return f, "bad parameter: rated"
		}
	}
	if p.tier != nil {
		switch *p.tier {
		case "top_15", "top_45", "top_100", "top_250", "top_500", "top_1000", "below_1000":
			f.Tier = *p.tier
		default:
			return f, "bad parameter: tier"
		}
	}
	if p.player != nil {
		if len(*p.player) > 200 {
			return f, "bad parameter: player"
		}
		f.Player = strings.TrimSpace(*p.player)
	}
	if p.order != nil {
		switch *p.order {
		case "newest", "oldest":
			f.Order = *p.order
		default:
			return f, "bad parameter: order"
		}
	}
	if p.limit != nil {
		if *p.limit < 1 || *p.limit > 50000 {
			return f, "bad parameter: limit"
		}
		f.Limit = *p.limit
	}
	return f, ""
}

func formatReplayCodesFilterSummary(f store.ReplayCodesFilter) string {
	var parts []string
	cards := f.CardsLogged
	if cards == "" {
		cards = "unlogged"
	}
	parts = append(parts, "cards="+cards)
	if f.Format != "" {
		parts = append(parts, "format="+f.Format)
	}
	if f.Time != "" && f.Time != "all" {
		parts = append(parts, "time="+f.Time)
	}
	if f.Series != "" {
		parts = append(parts, "series="+f.Series)
	}
	if f.Year > 0 {
		parts = append(parts, fmt.Sprintf("year=%d", f.Year))
	}
	if f.From != nil {
		parts = append(parts, "from="+f.From.Format(time.DateOnly))
	}
	if f.To != nil {
		parts = append(parts, "to="+f.To.Format(time.DateOnly))
	}
	if f.Rated != "" && f.Rated != "all" {
		parts = append(parts, "rated="+f.Rated)
	}
	if f.Tier != "" {
		parts = append(parts, "tier="+f.Tier)
	}
	if f.Player != "" {
		parts = append(parts, "player="+f.Player)
	}
	order := f.Order
	if order == "" {
		order = "newest"
	}
	parts = append(parts, "order="+order)
	if f.Limit > 0 {
		parts = append(parts, fmt.Sprintf("limit=%d", f.Limit))
	}
	return strings.Join(parts, ", ")
}

func (s *server) GetAdminReplayCodes(ctx context.Context, req GetAdminReplayCodesRequestObject) (GetAdminReplayCodesResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminReplayCodes403JSONResponse{forbidden("exporting replay codes is limited to admins")}, nil
	}
	f, bad := parseReplayCodesFilter(rawReplayCodesParams{
		cardsLogged: optStr(req.Params.CardsLogged),
		format:      optStr(req.Params.Format),
		time:        optStr(req.Params.Time),
		series:      req.Params.Series,
		year:        req.Params.Year,
		from:        req.Params.From,
		to:          req.Params.To,
		rated:       optStr(req.Params.Rated),
		tier:        optStr(req.Params.Tier),
		player:      req.Params.Player,
		order:       optStr(req.Params.Order),
		limit:       req.Params.Limit,
	})
	if bad != "" {
		return GetAdminReplayCodes400JSONResponse{badRequestBody(bad)}, nil
	}
	res, err := s.ratings.AdminReplayCodesPreview(ctx, f)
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
	sample := make([]AdminReplayCodeSample, len(res.Sample))
	for i, item := range res.Sample {
		sample[i] = AdminReplayCodeSample{
			ShareCode:   item.ShareCode,
			Date:        openapi_types.Date{Time: item.Date},
			GameName:    item.GameName,
			PlayerCount: item.PlayerCount,
			Rated:       item.Rated,
			CardsLogged: item.CardsLogged,
			SeriesName:  item.SeriesName,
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
	return GetAdminReplayCodes200JSONResponse{
		Body: AdminReplayCodesResponse{
			TotalMatching:   res.TotalMatching,
			ReturnedCount:   res.ReturnedCount,
			Sample:          sample,
			AvailableSeries: availSeries,
			AvailableYears:  availYears,
			AvailableTiers:  availTiers,
		},
		Headers: GetAdminReplayCodes200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetAdminReplayCodesText(ctx context.Context, req GetAdminReplayCodesTextRequestObject) (GetAdminReplayCodesTextResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminReplayCodesText403JSONResponse{forbidden("exporting replay codes is limited to admins")}, nil
	}
	f, bad := parseReplayCodesFilter(rawReplayCodesParams{
		cardsLogged: optStr(req.Params.CardsLogged),
		format:      optStr(req.Params.Format),
		time:        optStr(req.Params.Time),
		series:      req.Params.Series,
		year:        req.Params.Year,
		from:        req.Params.From,
		to:          req.Params.To,
		rated:       optStr(req.Params.Rated),
		tier:        optStr(req.Params.Tier),
		player:      req.Params.Player,
		order:       optStr(req.Params.Order),
		limit:       req.Params.Limit,
	})
	if bad != "" {
		return GetAdminReplayCodesText400JSONResponse{badRequestBody(bad)}, nil
	}
	codes, err := s.ratings.AdminReplayCodesList(ctx, f)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Through the Ages replay codes exported from ttacommunity (%d codes)\n", len(codes))
	fmt.Fprintf(&b, "# Filters: %s\n", formatReplayCodesFilterSummary(f))
	for _, c := range codes {
		b.WriteString(c)
		b.WriteByte('\n')
	}
	return GetAdminReplayCodesText200TextResponse{
		Body: b.String(),
		Headers: GetAdminReplayCodesText200ResponseHeaders{
			CacheControl:       cacheNone,
			ContentDisposition: `attachment; filename="replay_codes.txt"`,
		},
	}, nil
}

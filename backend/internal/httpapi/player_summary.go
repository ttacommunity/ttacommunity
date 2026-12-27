// A player's summary for widgets: the monthly Rating with Live beside it, its last twelve months, and Pulse.
package httpapi

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/discordbot"
	"ttacommunity/backend/internal/leaderboardview"
	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/store"
)

// summaryModel is the model the summary's ratings are in: the site's default.
const summaryModel = "glicko2_daneo"

// summaryPulseModes are the Pulse leaderboard's modes, in the order of the Pulse page's tabs.
var summaryPulseModes = []PulseLeaderboardMode{PulseLeaderboardModeOverall, PulseLeaderboardModeN1v1, PulseLeaderboardModeN3p, PulseLeaderboardModeN4p, PulseLeaderboardModeN2v2}

// GetPlayerSummary returns a player's ratings, recent months and Pulse standing in the current published run.
func (s *server) GetPlayerSummary(ctx context.Context, req GetPlayerSummaryRequestObject) (GetPlayerSummaryResponseObject, error) {
	if len(req.Name) > maxNameLength {
		return GetPlayerSummary400JSONResponse{badRequestBody("bad parameter: name")}, nil
	}
	if s.signIns == nil {
		return GetPlayerSummary503JSONResponse{UnavailableJSONResponse{Body: Error{Error: "the site's address is not set up here"}, Headers: UnavailableResponseHeaders{CacheControl: cacheNone}}}, nil
	}
	run, err := s.ratings.CurrentRun(ctx)
	if errors.Is(err, store.ErrNoPublishedRun) {
		return GetPlayerSummary404JSONResponse{notFound404(err.Error())}, nil
	}
	if err != nil {
		return nil, err
	}
	p, err := s.ratings.PlayerIn(ctx, run.ID, req.Name, []string{summaryModel})
	if nf, ok := notFound(err); ok {
		return GetPlayerSummary404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}

	body := PlayerSummary{
		RunId: run.ID, PublishedAt: run.PublishedAt, Name: p.Name, Country: p.Country,
		ProfileUrl: discordbot.PlayerURL(s.signIns.SiteOrigin(), p.Name), Ratings: summaryRatings(p),
	}
	if p.Title != nil {
		body.Title = &Title{Code: TitleCode(p.Title.Code), Count: p.Title.Count, Reason: p.Title.Reason}
	}
	if p.LastPlayed != nil {
		body.LastPlayed = &openapi_types.Date{Time: *p.LastPlayed}
	}
	if p.ListDay != nil {
		published, corrected, err := s.ratings.ListDates(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		body.List = &RatingList{Month: leaderboardview.ListMonth(*p.ListDay), Through: openapi_types.Date{Time: *p.ListDay},
			PublishedAt: published, CorrectedAt: corrected}
		for i := range body.Ratings {
			months, err := s.ratings.MonthEnds(ctx, run.ID, p.ID, summaryModel, int(body.Ratings[i].Format), *p.ListDay)
			if err != nil {
				return nil, err
			}
			for _, m := range months {
				body.Ratings[i].History = append(body.Ratings[i].History, SummaryMonth{Month: m.Month, Rating: m.Rating})
			}
		}
	}
	if body.Pulse, err = s.summaryPulse(ctx, p.ID); err != nil {
		return nil, err
	}
	return GetPlayerSummary200JSONResponse{Body: body, Headers: GetPlayerSummary200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// summaryRatings returns the player's ratings, by format as the store orders them, each with no months yet.
func summaryRatings(p store.Player) []SummaryRating {
	out := []SummaryRating{}
	for _, r := range p.Ratings {
		rating := SummaryRating{
			Format: Format(r.Format), Games: p.Games[r.Format], WinRate: r.WinRate,
			Live: SummaryFigures{Rating: r.Rating, Rd: r.RD, Rank: r.Rank}, History: []SummaryMonth{},
		}
		if r.List != nil {
			rating.Rating = &SummaryMonthly{Rating: r.List.Rating, Rd: r.List.RD, Rank: r.List.Rank}
		}
		out = append(out, rating)
	}
	return out
}

// summaryPulse returns the player's standing in each mode of the current Pulse season, nil when there is none.
func (s *server) summaryPulse(ctx context.Context, player int64) (*SummaryPulse, error) {
	var out *SummaryPulse
	for _, mode := range summaryPulseModes {
		board, err := s.ratings.PulseLeaderboard(ctx, "", string(mode), s.now().UTC())
		if errors.Is(err, store.ErrPulseSeasonNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = &SummaryPulse{Season: board.SeasonSlug, SeasonName: board.SeasonName, Modes: []SummaryPulseMode{}}
		}
		out.Modes = append(out.Modes, SummaryPulseMode{Mode: mode, Standing: standingOf(board.Individual, player)})
	}
	return out, nil
}

// standingOf returns the player's row of a Pulse board as the summary gives it, nil when they are not on it.
func standingOf(rows []pulse.StandingRow, player int64) *SummaryPulseStanding {
	for _, r := range rows {
		if r.PlayerID == player {
			return &SummaryPulseStanding{Rating: r.ConservativeRating, Rank: r.Rank, Provisional: r.Provisional,
				Wins: r.Wins, Losses: r.Losses, Draws: r.Draws}
		}
	}
	return nil
}

// Win-chance route: predicts 2- to 4-player finishing-place probabilities and RD-driven uncertainty
// from a published run's Glicko-D (or Season Reset) ratings and empirical seat win rates.
package httpapi

import (
	"context"
	"math"
	"strings"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/winchance"
)

const winChanceFewGamesThreshold = 10

// GetWinChance computes finishing-place probabilities for 2 to 4 players in a published run.
func (s *server) GetWinChance(ctx context.Context, req GetWinChanceRequestObject) (GetWinChanceResponseObject, error) {
	if req.Run < 1 {
		return GetWinChance400JSONResponse{badRequestBody("bad parameter: run")}, nil
	}
	rawNames := req.Params.Player
	if len(rawNames) < 2 || len(rawNames) > 4 {
		return GetWinChance400JSONResponse{badRequestBody("choose between 2 and 4 players")}, nil
	}
	model := Glicko2Daneo
	if req.Params.Model != nil {
		switch *req.Params.Model {
		case Glicko2Daneo, Glicko2DaneoSofter:
			model = *req.Params.Model
		default:
			return GetWinChance400JSONResponse{badRequestBody("bad parameter: model")}, nil
		}
	}

	format := len(rawNames)
	players := make([]store.Player, 0, format)
	seen := make(map[string]bool, format)
	for _, raw := range rawNames {
		name := strings.TrimSpace(raw)
		if name == "" {
			return GetWinChance400JSONResponse{badRequestBody("player name cannot be empty")}, nil
		}
		p, err := s.ratings.Player(ctx, req.Run, name)
		if nf, ok := notFound(err); ok {
			return GetWinChance404JSONResponse{nf}, nil
		}
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(p.Name)
		if seen[key] {
			return GetWinChance400JSONResponse{badRequestBody("players must be distinct")}, nil
		}
		seen[key] = true
		players = append(players, p)
	}

	seatOffsets := make([]float64, format)
	groups, err := s.ratings.SeatAnalysis(ctx, req.Run, format, "all")
	if nf, ok := notFound(err); ok {
		return GetWinChance404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		if g.PlayerCount == format && len(g.Seats) == format {
			rates := make([]float64, format)
			for _, row := range g.Seats {
				if row.Seat >= 1 && row.Seat <= format {
					rates[row.Seat-1] = row.WinRate
				}
			}
			seatOffsets = winchance.SeatOffsetsFromWinRates(rates)
			break
		}
	}

	inputs := make([]winchance.Player, format)
	sources := make([]WinChanceRatingSource, format)
	games := make([]int, format)
	for i, p := range players {
		rating, rd, src := pickWinChanceRating(p, string(model), format)
		inputs[i] = winchance.Player{Rating: rating, RD: rd}
		sources[i] = src
		games[i] = p.Games[format]
	}

	table, err := winchance.Compute(inputs, seatOffsets)
	if err != nil {
		return GetWinChance400JSONResponse{badRequestBody(err.Error())}, nil
	}

	offsetPoints := make([]float64, format)
	for i, o := range seatOffsets {
		offsetPoints[i] = round1(o * winchance.GlickoScale)
	}

	outPlayers := make([]WinChancePlayer, format)
	for i, p := range players {
		outPlayers[i] = WinChancePlayer{
			Name:         p.Name,
			Country:      p.Country,
			Rating:       round1(inputs[i].Rating),
			Rd:           round1(inputs[i].RD),
			Source:       sources[i],
			Games:        games[i],
			FewGames:     games[i] < winChanceFewGamesThreshold || sources[i] != WinChanceRatingSourceFormat,
			SeatsUnknown: toWinChancePlaces(table.SeatsUnknown[i].Places),
			SeatsOrdered: toWinChancePlaces(table.SeatsOrdered[i].Places),
		}
	}

	return GetWinChance200JSONResponse{
		Body: WinChance{
			RunId:       req.Run,
			Format:      format,
			Model:       model,
			SeatOffsets: offsetPoints,
			Players:     outPlayers,
		},
		Headers: GetWinChance200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

func pickWinChanceRating(p store.Player, model string, format int) (rating, rd float64, src WinChanceRatingSource) {
	var allFmt *store.PlayerRating
	for i := range p.Ratings {
		r := &p.Ratings[i]
		if r.Model != model {
			continue
		}
		if r.Format == format {
			return r.Rating, r.RD, WinChanceRatingSourceFormat
		}
		if r.Format == 0 {
			allFmt = r
		}
	}
	if allFmt != nil {
		return allFmt.Rating, allFmt.RD, WinChanceRatingSourceAllFormats
	}
	return winchance.DefaultRating, winchance.DefaultRD, WinChanceRatingSourceDefault
}

func toWinChancePlaces(in []winchance.PlaceProb) []WinChancePlace {
	out := make([]WinChancePlace, len(in))
	for i, p := range in {
		out[i] = WinChancePlace{
			Place:  p.Place,
			Chance: round4(p.Chance),
			Sd:     round4(p.SD),
		}
	}
	return out
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

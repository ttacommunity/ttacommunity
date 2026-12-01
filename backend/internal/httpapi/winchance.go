// Win-chance route: predicts 2- to 4-player finishing-place probabilities and RD-driven uncertainty
// from a published run's Glicko-D (or Season Reset) ratings and the seat offsets and exponents it fitted.
package httpapi

import (
	"context"
	"errors"
	"fmt"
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
	model := Glicko2Daneo
	if req.Params.Model != nil {
		switch *req.Params.Model {
		case Glicko2Daneo, Glicko2DaneoSofter:
			model = *req.Params.Model
		default:
			return GetWinChance400JSONResponse{badRequestBody("bad parameter: model")}, nil
		}
	}
	h2h := req.Params.H2h != nil && *req.Params.H2h
	form := req.Params.Form == nil || *req.Params.Form
	table, err := s.winChance(ctx, req.Run, req.Params.Player, model, h2h, form)
	var refused winChanceRefusal
	if errors.As(err, &refused) {
		return GetWinChance400JSONResponse{badRequestBody(string(refused))}, nil
	}
	if nf, ok := notFound(err); ok {
		return GetWinChance404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	return GetWinChance200JSONResponse{Body: table, Headers: GetWinChance200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// winChanceRefusal is a table winChance will not compute, with the reason to show the asker.
type winChanceRefusal string

func (r winChanceRefusal) Error() string { return string(r) }

// unknownPlayer is a name no player in the run has: store.ErrPlayerNotFound, naming it for the bot's reply.
type unknownPlayer string

func (unknownPlayer) Error() string { return store.ErrPlayerNotFound.Error() }
func (unknownPlayer) Unwrap() error { return store.ErrPlayerNotFound }

// winChance computes the chances of the players named, in turn order, in published run by model's ratings, the
// route's and the Discord bot's alike. It returns a winChanceRefusal for a bad table, store.ErrRunNotFound, an
// unknownPlayer (store.ErrPlayerNotFound) or ErrNoWinChance, or a read error.
func (s *server) winChance(ctx context.Context, run int64, names []string, model Model, h2h, form bool) (WinChance, error) {
	if len(names) < 2 || len(names) > 4 {
		return WinChance{}, winChanceRefusal("choose between 2 and 4 players")
	}
	format := len(names)
	players := make([]store.Player, 0, format)
	seen := make(map[string]bool, format)
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			return WinChance{}, winChanceRefusal("player name cannot be empty")
		}
		p, err := s.ratings.Player(ctx, run, name)
		if errors.Is(err, store.ErrPlayerNotFound) {
			return WinChance{}, unknownPlayer(name)
		}
		if err != nil {
			return WinChance{}, err
		}
		key := strings.ToLower(p.Name)
		if seen[key] {
			return WinChance{}, winChanceRefusal("players must be distinct")
		}
		seen[key] = true
		players = append(players, p)
	}
	fitted, err := s.ratings.WinChanceInputs(ctx, run, string(model), format)
	if err != nil {
		return WinChance{}, err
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
	resolvedNames := make([]string, format)
	for i, p := range players {
		resolvedNames[i] = p.Name
	}
	formOffsets := make([]float64, format)
	if form && fitted.FormBeta > 0 {
		forms, err := s.ratings.PlayerForms(ctx, run, string(model), format, resolvedNames)
		if err != nil {
			return WinChance{}, err
		}
		for i := range inputs {
			if i < len(forms) && fitted.FormK+forms[i].Weight > 0 {
				pts := (fitted.FormBeta * forms[i].Sum / (fitted.FormK + forms[i].Weight)) * winchance.GlickoScale
				formOffsets[i] = pts
				inputs[i].Rating += pts
			}
		}
	}
	h2hOffsets := make([]float64, format)
	if h2h {
		recs, err := s.ratings.PairwiseRecords(ctx, run, resolvedNames)
		if err != nil {
			return WinChance{}, err
		}
		pairInputs := make([]winchance.PairwiseRecord, len(recs))
		for i, r := range recs {
			pairInputs[i] = winchance.PairwiseRecord{A: r.A, B: r.B, Games: r.Games, ScoreA: r.ScoreA}
		}
		inputs, h2hOffsets = winchance.ApplyPairwiseOffsets(inputs, pairInputs)
	}
	table, err := winchance.Compute(inputs, fitted.SeatOffsets, fitted.Exponents)
	if err != nil {
		return WinChance{}, fmt.Errorf("computing run %d's win chances: %w", run, err)
	}

	offsetPoints := make([]float64, format)
	for i, o := range fitted.SeatOffsets {
		offsetPoints[i] = round1(o * winchance.GlickoScale)
	}
	h2hPoints := make([]float64, format)
	formPoints := make([]float64, format)
	for i := range format {
		h2hPoints[i] = round1(h2hOffsets[i])
		formPoints[i] = round1(formOffsets[i])
	}
	history, err := s.ratings.SharedGames(ctx, run, resolvedNames)
	if err != nil {
		return WinChance{}, err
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
	return WinChance{RunId: run, Format: format, Model: model, H2h: h2h, H2hOffsets: h2hPoints, Form: form, FormOffsets: formPoints, SeatOffsets: offsetPoints, Players: outPlayers,
		MostLikelyOrder: WinChanceOrders{SeatsUnknown: toWinChanceOrder(table.LikelyUnknown), SeatsOrdered: toWinChanceOrder(table.LikelyOrdered)},
		History:         toWinChanceHistory(history, resolvedNames)}, nil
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

func toWinChanceOrder(o winchance.Order) WinChanceOrder {
	return WinChanceOrder{Players: o.Players, Chance: round4(o.Chance)}
}

func toWinChanceHistory(h store.SharedGames, names []string) WinChanceHistory {
	players := make([]WinChanceHistoryPlayer, len(names))
	for i, name := range names {
		if i < len(h.Players) {
			places := h.Players[i].Places
			if len(places) != len(names) {
				places = make([]int, len(names))
			}
			players[i] = WinChanceHistoryPlayer{Name: name, Games: h.Players[i].Games, Places: places}
		} else {
			players[i] = WinChanceHistoryPlayer{Name: name, Places: make([]int, len(names))}
		}
	}
	return WinChanceHistory{FormatGames: h.FormatGames, TotalGames: h.TotalGames, Players: players}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

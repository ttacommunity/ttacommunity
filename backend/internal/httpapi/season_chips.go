// The chips of a season played for them: a feature admin can hide.
package httpapi

import (
	"context"
)

// GetCatalogueSeasonChips returns every player's chips in a season.
func (s *server) GetCatalogueSeasonChips(ctx context.Context, req GetCatalogueSeasonChipsRequestObject) (GetCatalogueSeasonChipsResponseObject, error) {
	switch {
	case req.Run < 1:
		return GetCatalogueSeasonChips400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case !tournamentSlug.MatchString(req.Tournament):
		return GetCatalogueSeasonChips400JSONResponse{badRequestBody("bad parameter: tournament")}, nil
	case req.Params.Season == "" || len(req.Params.Season) > 64:
		return GetCatalogueSeasonChips400JSONResponse{badRequestBody("bad parameter: season")}, nil
	}
	got, err := s.ratings.SeasonChips(ctx, req.Run, req.Tournament, req.Params.Season)
	if nf, ok := notFound(err); ok {
		return GetCatalogueSeasonChips404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := SeasonChips{Stages: make([]ChipStage, len(got.Stages)), Players: make([]ChipPlayer, len(got.Players))}
	for i, st := range got.Stages {
		body.Stages[i] = ChipStage{Number: st.Number, Label: st.Label, Finished: st.Finished}
	}
	for i, p := range got.Players {
		body.Players[i] = ChipPlayer{Name: p.Name, Stage: p.Stage, Place: p.Place, Chips: p.Chips, InPlay: p.InPlay, Pot: p.Pot,
			Cashback: p.Cashback, Out: (*ChipPlayerOut)(p.Out), ChipsAfter: p.After}
		if p.List != nil {
			body.Players[i].List = &ListFigures{Rating: p.List.Rating, Rd: p.List.RD, CRating: p.List.CRating, Rank: p.List.Rank}
		}
	}
	return GetCatalogueSeasonChips200JSONResponse{Body: body, Headers: GetCatalogueSeasonChips200ResponseHeaders{CacheControl: cacheRun}}, nil
}

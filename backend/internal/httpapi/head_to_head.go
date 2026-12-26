package httpapi

import (
	"context"
	"strings"
)

// The most players GetHeadToHead compares: a whole league group.
const maxCompared = 8

// GetHeadToHead returns the record between each two of the players named.
func (s *server) GetHeadToHead(ctx context.Context, req GetHeadToHeadRequestObject) (GetHeadToHeadResponseObject, error) {
	format := formatOr(req.Params.Format)
	names, msg := comparedNames(req.Run, req.Params.Player, format)
	if msg != "" {
		return GetHeadToHead400JSONResponse{badRequestBody(msg)}, nil
	}
	stored, got, err := s.ratings.HeadToHead(ctx, req.Run, names, int(format))
	if nf, ok := notFound(err); ok {
		return GetHeadToHead404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	pairs := make([]HeadToHeadPair, 0, len(got))
	for _, p := range got {
		pairs = append(pairs, HeadToHeadPair{Name: p.Name, Other: p.Other, Games: p.Games, Wins: p.Wins, Losses: p.Losses, Draws: p.Draws})
	}
	return GetHeadToHead200JSONResponse{
		Body:    HeadToHead{RunId: req.Run, Format: format, Players: stored, Pairs: pairs},
		Headers: GetHeadToHead200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// comparedNames trims the names asked for, or says why they are refused.
func comparedNames(run int64, asked []string, format Format) ([]string, string) {
	if len(asked) < 2 || len(asked) > maxCompared {
		return nil, "choose between 2 and 8 players"
	}
	names := make([]string, 0, len(asked))
	seen := make(map[string]bool, len(asked))
	for _, raw := range asked {
		name := strings.TrimSpace(raw)
		if msg := playerRefusal(run, name, format); msg != "" {
			return nil, msg
		}
		if name == "" {
			return nil, "player name cannot be empty"
		}
		if key := strings.ToLower(name); seen[key] {
			return nil, "players must be distinct"
		} else {
			seen[key] = true
		}
		names = append(names, name)
	}
	return names, ""
}

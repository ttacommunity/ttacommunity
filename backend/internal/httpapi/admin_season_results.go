// Admin's download of a season's played games as a CSV file.
package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"mime"
	"regexp"
	"strconv"

	"ttacommunity/backend/internal/store"
)

// mostPlayers is how many players the file has columns for.
const mostPlayers = 4

// fileNameUnfit are the characters a file name cannot hold on some system, each run of them made one dash.
var fileNameUnfit = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]+`)

// csvFile writes rows as a CSV file for a spreadsheet: a byte-order mark, so it reads UTF-8 names correctly, and CRLF lines.
func csvFile(rows [][]string) (*bytes.Buffer, error) {
	body := bytes.NewBufferString("\ufeff")
	w := csv.NewWriter(body)
	w.UseCRLF = true
	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	return body, nil
}

// GetAdminSeasonResultsCsv returns a season's played games as a CSV file named after the season.
func (s *server) GetAdminSeasonResultsCsv(ctx context.Context, req GetAdminSeasonResultsCsvRequestObject) (GetAdminSeasonResultsCsvResponseObject, error) {
	results, err := s.admins.SeasonResults(ctx, req.Tournament, req.Season)
	if errors.Is(err, store.ErrNoTournament) {
		return GetAdminSeasonResultsCsv404JSONResponse{notFound404("no such season, or it has no played game")}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := [][]string{seasonResultsHeader()}
	for _, g := range results.Games {
		rows = append(rows, seasonResultsRow(results.Tournament, req.Season, g))
	}
	body, err := csvFile(rows)
	if err != nil {
		return nil, err
	}
	word := results.SeasonWord
	if word == "" {
		word = "Season"
	}
	name := fileNameUnfit.ReplaceAllString(fmt.Sprintf("%s - %s %s - Results.csv", results.Tournament, word, req.Season), "-")
	return GetAdminSeasonResultsCsv200TextcsvResponse{
		Body:          body,
		ContentLength: int64(body.Len()),
		Headers: GetAdminSeasonResultsCsv200ResponseHeaders{
			CacheControl:       cacheNone,
			ContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": name}),
		},
	}, nil
}

func seasonResultsHeader() []string {
	header := []string{"Tournament", "Season", "Stage", "Group", "Game", "Players"}
	for i := 1; i <= mostPlayers; i++ {
		header = append(header, fmt.Sprintf("Player %d", i), fmt.Sprintf("Starting position %d", i), fmt.Sprintf("Score %d", i))
	}
	return header
}

// seasonResultsRow writes one game's row, as wide as the header: the game by its number, or by CGE's name where the
// numbers here are not CGE's.
func seasonResultsRow(tournament, season string, g store.SeasonGame) []string {
	number := known(g.Number)
	if g.CGEName != "" {
		number = text(g.CGEName)
	}
	row := []string{text(tournament), text(season), text(g.Stage), text(g.Group), number, strconv.Itoa(len(g.Seats))}
	for i := range mostPlayers {
		if i >= len(g.Seats) {
			row = append(row, "", "", "")
			continue
		}
		seat := g.Seats[i]
		row = append(row, text(seat.Player), known(seat.Position), seasonScore(seat))
	}
	return row
}

// known writes a number counted from 1, or nothing for 0, which stands for not known.
func known(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// seasonScore writes a player's culture, how they left the game, or nothing when only their place is known.
func seasonScore(seat store.SeasonSeat) string {
	switch seat.Outcome {
	case "resigned":
		return "resigned"
	case "timed_out":
		return "timed out"
	case "placing_only":
		return ""
	}
	return strconv.FormatFloat(seat.Culture, 'f', -1, 64)
}

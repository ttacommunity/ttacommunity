// How a month's board moved from the month before, for the monthly ratings news posted to Discord.
package leaderboardview

import (
	"slices"
	"time"

	"ttacommunity/backend/internal/store"
)

// boardOf is a board as the site first shows it: its active players with DefaultMinOpps opponents, best first.
func boardOf(rows []store.LeaderboardRow, inactiveOnOrBefore time.Time) []Row {
	return Select(rows, Query{Status: "active", MinOpps: DefaultMinOpps, Sort: "rank", Order: "asc", InactiveOnOrBefore: inactiveOnOrBefore})
}

// MovesOf says how the board of rows, a run's list closed on closed, moved from before, the board that closed on
// day beforeClosed. The month before counts the opponents and last games of rows, as the past board keeps
// neither. Without a month before (before empty) nobody moved.
func MovesOf(rows []store.LeaderboardRow, closed time.Time, before []store.HistoryRow, beforeClosed time.Time) store.ListMoves {
	now := boardOf(rows, InactiveCutoff(&closed))
	past := map[string]store.HistoryRow{}
	for _, h := range before {
		past[h.Name] = h
	}
	var then []store.LeaderboardRow
	for _, r := range rows {
		if h, ok := past[r.Name]; ok {
			r.List = &store.ListFigures{Rating: h.Rating, RD: h.RD, CRating: h.CRating, Rank: h.Rank}
			then = append(then, r)
		}
	}
	was, place := map[string]int{}, map[string]int{}
	board := boardOf(then, InactiveCutoff(&beforeClosed))
	for _, r := range board {
		was[r.Name] = r.DisplayRank
	}
	for _, r := range now {
		place[r.Name] = r.DisplayRank
	}
	at := func(r Row) store.ListPlace {
		p := store.ListPlace{Name: r.Name, Country: r.Country, Place: place[r.Name], Was: was[r.Name], CRating: r.CRating}
		if len(before) == 0 {
			p.Was = p.Place
		} else if h, ok := past[r.Name]; ok {
			p.Changed = r.CRating - h.CRating
		}
		return p
	}

	var m store.ListMoves
	for _, r := range now[:min(100, len(now))] {
		p := at(r)
		if p.Place <= 10 {
			m.Top = append(m.Top, p)
		}
		if p.Was == 0 || p.Was > 100 {
			m.New = append(m.New, p)
		}
		if p.Was > 0 && p.Changed > 0 && (m.Climber == nil || p.Changed > m.Climber.Changed) {
			m.Climber = &p
		}
	}
	for _, r := range board[:min(10, len(board))] {
		if !slices.ContainsFunc(m.Top, func(p store.ListPlace) bool { return p.Name == r.Name }) {
			m.Out = append(m.Out, at(r))
		}
	}
	return m
}

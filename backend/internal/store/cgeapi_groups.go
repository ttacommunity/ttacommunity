// Telling which of our groups each of CGE's groups is: by CGE's id for it, and, for one of ours that holds no id
// yet, by the games linked or by its name.
package store

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CGEAPIGroup is a group of CGE's as a load meets it: its id, its tournament, stage number and name, and our group
// for it (0 for none). Untold says a group of ours that holds no CGE id may be it, and nothing tells which.
type CGEAPIGroup struct {
	ID, Tournament, Stage int
	Name                  string
	Ours                  int64
	Untold                bool
}

// place names g by its tournament, stage number and name.
func (g CGEAPIGroup) place() string { return fmt.Sprintf("%d/%d/%s", g.Tournament, g.Stage, g.Name) }

// noIDGroup is a group of ours that holds no CGE id, with the CGE tournament, stage number and name it holds.
type noIDGroup struct {
	id                int64
	tournament, stage int
	name              string
}

// planGroups returns, by CGE's id, every regular group of tournaments but those of runHere, with ours for each.
// coded is our games by share code.
func planGroups(ctx context.Context, pool *pgxpool.Pool, tournaments []CGEAPITournament, runHere []int, coded map[string]codedGame) (map[int]CGEAPIGroup, error) {
	theirs, linked := map[int]CGEAPIGroup{}, map[int][]int64{}
	var stageOf, stages []int
	var linkedOurs []int64
	for _, t := range tournaments {
		if slices.Contains(runHere, t.ID) {
			continue
		}
		for _, st := range t.Stages {
			stageOf, stages = append(stageOf, t.ID), append(stages, st.Number)
			for _, gr := range st.Standings {
				if gr.Type == "regular" {
					theirs[gr.ID] = CGEAPIGroup{ID: gr.ID, Tournament: t.ID, Stage: st.Number, Name: gr.Name}
				}
			}
			for _, gr := range st.Groups {
				theirs[gr.ID] = CGEAPIGroup{ID: gr.ID, Tournament: t.ID, Stage: st.Number, Name: gr.Name}
				for _, g := range gr.Games {
					if o := coded[g.ShareCode].group; o != 0 && !slices.Contains(linked[gr.ID], o) {
						linked[gr.ID], linkedOurs = append(linked[gr.ID], o), append(linkedOurs, o)
					}
				}
			}
		}
	}
	held, err := pairs[int](ctx, pool, "SELECT cge_group, group_id FROM groups WHERE cge_group = ANY($1::int[])", slices.Collect(maps.Keys(theirs)))
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT group_id, coalesce(cge_tournament, 0), coalesce(cge_stage_number, 0), coalesce(cge_name, '') FROM groups
		WHERE cge_group IS NULL AND (group_id = ANY($1::bigint[])
		      OR (cge_name IS NOT NULL AND (cge_tournament, cge_stage_number) IN (SELECT * FROM unnest($2::int[], $3::int[]))))`,
		linkedOurs, stageOf, stages)
	if err != nil {
		return nil, err
	}
	noID, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (noIDGroup, error) {
		var o noIDGroup
		return o, row.Scan(&o.id, &o.tournament, &o.stage, &o.name)
	})
	if err != nil {
		return nil, err
	}
	return tellGroups(theirs, held, linked, noID), nil
}

// tellGroups returns theirs, CGE's groups by id, with ours for each. It is the group that holds the id (held).
// Else it is one of noID: the one all of its linked games sit in (linked, our groups by CGE's id), when no other
// CGE group's do; else the only one of its stage with its name, when no other CGE group there has it. A group none
// of that tells is Untold while one of noID holds its name or a linked game of it, else it is new to us.
func tellGroups(theirs map[int]CGEAPIGroup, held map[int]int64, linked map[int][]int64, noID []noIDGroup) map[int]CGEAPIGroup {
	told := maps.Clone(theirs)
	open := map[int64]noIDGroup{}
	for _, o := range noID {
		open[o.id] = o
	}
	sharing, named := map[int64]int{}, map[string]int{}
	for id, g := range theirs {
		named[g.place()]++
		for _, o := range linked[id] {
			sharing[o]++
		}
	}
	take := func(g CGEAPIGroup, ours int64) {
		g.Ours = ours
		told[g.ID] = g
		delete(open, ours)
	}
	ofName := func(g CGEAPIGroup) []int64 {
		var ours []int64
		for id, o := range open {
			if o.tournament == g.Tournament && o.stage == g.Stage && o.name == g.Name {
				ours = append(ours, id)
			}
		}
		return ours
	}
	for id, g := range theirs {
		if held[id] != 0 {
			take(g, held[id])
		} else if o := linked[id]; len(o) == 1 && sharing[o[0]] == 1 && open[o[0]].id != 0 {
			take(g, o[0])
		}
	}
	for id, g := range theirs {
		if o := ofName(g); told[id].Ours == 0 && len(o) == 1 && named[g.place()] == 1 {
			take(g, o[0])
		}
	}
	for id, g := range told {
		if g.Ours == 0 {
			g.Untold = len(ofName(g)) > 0 || slices.ContainsFunc(linked[id], func(o int64) bool { return open[o].id != 0 })
			told[id] = g
		}
	}
	return told
}

// linkGroups writes on each group of ours that plan tells CGE's id, tournament, stage number and name for it.
func (l *apiLoad) linkGroups(ctx context.Context) error {
	for _, id := range slices.Sorted(maps.Keys(l.told)) {
		g := l.told[id]
		if g.Ours == 0 {
			continue
		}
		var linked, named bool
		err := l.tx.QueryRow(ctx, `
			WITH old AS (SELECT group_id, cge_group, cge_name FROM groups WHERE group_id = $1 FOR UPDATE)
			UPDATE groups gr SET cge_group = $2, cge_tournament = $3, cge_stage_number = $4, cge_name = $5 FROM old
			WHERE gr.group_id = old.group_id
			  AND (gr.cge_group, gr.cge_tournament, gr.cge_stage_number, gr.cge_name) IS DISTINCT FROM ($2::int, $3::int, $4::int, $5::text)
			RETURNING old.cge_group IS NULL, old.cge_name IS DISTINCT FROM $5::text`, g.Ours, id, g.Tournament, g.Stage, g.Name).Scan(&linked, &named)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if linked {
			l.got.GroupsLinked++
		}
		if named {
			l.got.GroupsNamed++
		}
	}
	return nil
}

// dropUnlisted deletes our groups of t's stage st whose CGE id CGE lists there no more (it removes groups while it
// prepares a stage) and that hold no game; one that holds a game is kept, and named in GroupsUnlisted.
func (l *apiLoad) dropUnlisted(ctx context.Context, tournament int, st CGEAPIStage) error {
	if len(st.Standings) == 0 {
		return nil
	}
	var listed []int
	for _, gr := range st.Standings {
		listed = append(listed, gr.ID)
	}
	for _, gr := range st.Groups {
		listed = append(listed, gr.ID)
	}
	const gone = "gr.cge_tournament = $1 AND gr.cge_stage_number = $2 AND gr.cge_group <> ALL($3::int[])"
	tag, err := l.tx.Exec(ctx, "DELETE FROM groups gr WHERE "+gone+" AND NOT EXISTS (SELECT FROM games g WHERE g.group_id = gr.group_id)",
		tournament, st.Number, listed)
	if err != nil {
		return err
	}
	l.got.GroupsDropped += int(tag.RowsAffected())
	rows, err := l.tx.Query(ctx, "SELECT coalesce(gr.cge_name, gr.name) FROM groups gr WHERE "+gone+" ORDER BY gr.cge_group", tournament, st.Number, listed)
	if err != nil {
		return err
	}
	kept, err := pgx.CollectRows(rows, pgx.RowTo[string])
	for _, name := range kept {
		l.got.GroupsUnlisted = append(l.got.GroupsUnlisted, CGEAPIGroup{Tournament: tournament, Stage: st.Number, Name: name}.place())
	}
	return err
}

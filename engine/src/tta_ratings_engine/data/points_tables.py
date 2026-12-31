"""The points tables of tournaments that add points up over several games: every player of a group in order by its
ruleset, or of a pool whose first part sends some straight through and puts others out."""

from collections import Counter, defaultdict
from collections.abc import Callable, Sequence
from typing import NamedTuple

from tta_ratings_engine.data.champions import match_points
from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import (
    _RULESET,
    _RULESET_COLUMNS,
    Ruleset,
    Tiebreaks,
    _ruleset_of,
    _tiebreak,
    _tiebreaks_of,
    stage_totals,
)
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of

type Games = Sequence[list[Seat]]

# The games of game_lines m a table counts, as CGE's do: those played, and those every player timed out of.
_COUNTED = "(m.state = 'played' OR (m.state = 'never_played' AND 'timed_out' = ALL(m.outcomes)))"


class Pool(NamedTuple):
    """How a pool in two parts qualifies: the first part's points that skip the second, how many go on from the first
    (everyone level with the last too), how many get through in all, the time-outs that put a player out, the
    most points a game of each size gives, and how many skip the second part short of its points."""

    skip_points: float
    first_places: int
    places: int
    timeouts: int
    best: dict[int, float]
    skip_more: int = 0


class Line(NamedTuple):
    """A player's line in a table: their place, shared when level, what they are ranked by (points, or matches won),
    games, the games finished first, second, third and last, and the most players a game of theirs had. In a pool,
    standing is through, contending or out, None until its second part starts; in a climb with a final, final or rounds."""

    place: int
    player: Player
    points: float
    games: int
    placings: tuple[int, int, int, int]
    table_size: int
    standing: str | None = None


def group_table(games: Games, tiebreaks: Tiebreaks, ruleset: Ruleset) -> list[Line]:
    """Returns every player of a group in order: by points or matches won, then the tiebreakers up to one we cannot
    apply, then fewer games where CGE's rules split ties. Players still level share the place."""
    ranked_by = match_points(games) if ruleset.by_matches else _points(games)
    played = Counter(s.player for seats in games for s in seats)
    levels: defaultdict[float, list[Player]] = defaultdict(list)
    for player, total in ranked_by.items():
        levels[round(total, 6)].append(player)
    keys: dict[Player, tuple[float, ...]] = {}
    for total, level in levels.items():
        splits: list[dict[Player, float]] = []
        if len(level) > 1:
            for rule in tiebreaks.two if len(level) == 2 else tiebreaks.more:
                split = _tiebreak(rule, level, games, tiebreaks.minimum)
                if split is None:
                    break
                splits.append(split)
        for q in level:
            fewer = played[q] if ruleset.cge_ties else 0
            keys[q] = (-total, *(s[q] for s in splits), fewer)
    return _lines(games, keys, ranked_by)


def _whole_batch_timeouts(batches: Sequence[Games]) -> set[Player]:
    """Returns who ran out of time in every game of one of batches, given in the order played, and has no game of a
    later one: the organisers may keep a player in. A batch has as many games each as anyone has finished of it."""
    out: dict[Player, int] = {}
    last: dict[Player, int] = {}
    for n, games in enumerate(batches):
        seats = [s for seats in games for s in seats]
        played = Counter(s.player for s in seats)
        timed_out = Counter(s.player for s in seats if s.outcome == "timed_out")
        size = max(played.values(), default=0)
        last.update(dict.fromkeys(played, n))
        out.update({q: n for q, count in timed_out.items() if count == size})
    return {q for q, n in out.items() if last[q] == n}


def pool_table(first: Games, second: Games, pool: Pool, batches: Sequence[Games] = ()) -> list[Line]:  # fmt: skip
    """Returns every player of a pool in order: those the first part sent through, those playing the second, then
    those out, each by points over both parts, fewer time-outs, and the share of the points they could have that
    their opponents scored. Before the second part starts, everyone is together. batches are both parts' games as they
    were dealt, for who ran out of time in a whole one."""
    games = [*first, *second]
    points = _points(games)
    timeouts = Counter(
        s.player for seats in games for s in seats if s.outcome == "timed_out"
    )
    success = _opponents_success(games, points, pool.best)
    standing: dict[Player, str] = {}
    if second:
        before = _points(first)
        gone = _whole_batch_timeouts(batches)
        ordered = sorted(before.values(), reverse=True)
        cut = ordered[min(pool.first_places, len(ordered)) - 1] if ordered else 0.0
        for q in points:
            had = before.get(q, 0.0)
            if timeouts[q] >= pool.timeouts or had < cut or q in gone:
                standing[q] = "out"
            else:
                standing[q] = "through" if had >= pool.skip_points else "contending"
        next_up = [x.player for x in pool_table(first, [], pool) if standing[x.player] == "contending"]  # fmt: skip
        standing.update(dict.fromkeys(next_up[: pool.skip_more], "through"))
    order = {"through": 0, "contending": 1, "out": 2}
    keys: dict[Player, tuple[float, ...]] = {
        q: (
            order.get(standing.get(q, ""), 0),
            -round(total, 6),
            timeouts[q],
            -round(success[q], 9),
        )
        for q, total in points.items()
    }
    return _lines(games, keys, points, standing.get)


def season_table(stages: Sequence[Games], missed: float) -> list[Line]:
    """Returns every player of a season played over stages, in order: by points over them all, then up to the stage
    before the last, and so on; a player who joined late has missed for each stage before their first game."""
    totals = stage_totals(stages, missed)
    keys = {q: tuple(-p for p in upto) for q, upto in totals.items()}
    games = [seats for stage in stages for seats in stage]
    return _lines(games, keys, {q: upto[0] for q, upto in totals.items()})


def climb_table(
    rounds: Sequence[Sequence[tuple[int, Games]]],
    final: Games = (),
    finalists: Sequence[Line] = (),
) -> list[Line]:
    """Returns every player of a season climbed over rounds of levelled groups, in order: the final's players as
    finalists places them, then the others by points. Winning a group outright (most games won, a draw being no win)
    scores the level the player had earned: their last group's, one more if they won it, one less if they came last,
    the same if its first place was shared; in their first round, the group's own. Below zero scores nothing."""
    points: defaultdict[Player, float] = defaultdict(float)
    earned: dict[Player, int] = {}
    for groups in rounds:
        for level, games in groups:
            won = Counter({s.player: 0 for seats in games for s in seats})
            for seats in games:
                first = [s.player for s in seats if s.place == 1]
                if len(first) == 1:
                    won[first[0]] += 1
            firsts = [q for q in won if won[q] == max(won.values())]
            lasts = [q for q in won if won[q] == min(won.values())]
            for q in won:
                winner = firsts == [q]
                points[q] += max(earned.get(q, level), 0) if winner else 0
                down = len(firsts) == 1 and lasts == [q]
                earned[q] = level + winner - down
    placed = {x.player: x.place for x in finalists}
    for q in placed:
        points[q] += 0.0
    keys: dict[Player, tuple[float, ...]] = {
        q: (0, placed[q]) if q in placed else (1, -total) for q, total in points.items()
    }
    games = [*(seats for groups in rounds for _, played in groups for seats in played), *final]  # fmt: skip
    return _lines(
        games,
        keys,
        points,
        lambda q: ("final" if q in placed else "rounds") if placed else None,
    )


def _points(games: Games) -> dict[Player, float]:
    """Returns each player's points over games."""
    got: defaultdict[Player, float] = defaultdict(float)
    for seats in games:
        for s in seats:
            got[s.player] += s.points or 0.0
    return got


def _opponents_success(
    games: Games, points: dict[Player, float], best: dict[int, float]
) -> dict[Player, float]:
    """Returns, for each player, the points all their opponents scored out of the most they could have."""
    could: defaultdict[Player, float] = defaultdict(float)
    for seats in games:
        for s in seats:
            could[s.player] += best[len(seats)]
    scored: defaultdict[Player, float] = defaultdict(float)
    most: defaultdict[Player, float] = defaultdict(float)
    for seats in games:
        for s in seats:
            for o in seats:
                if o is not s:
                    scored[s.player] += points[o.player]
                    most[s.player] += could[o.player]
    return {q: scored[q] / most[q] if most[q] else 0.0 for q in points}


def _lines(
    games: Games,
    keys: dict[Player, tuple[float, ...]],
    points: dict[Player, float],
    standing: Callable[[Player], str | None] = lambda _: None,
) -> list[Line]:
    """Returns a line for each player of keys, the lowest key first and equal keys sharing a place, by name."""
    placings: defaultdict[Player, list[int]] = defaultdict(lambda: [0, 0, 0, 0])
    size: Counter[Player] = Counter()
    played: Counter[Player] = Counter()
    for seats in games:
        last = max(s.place for s in seats)
        nobody = all(s.outcome == "timed_out" for s in seats)
        for s in seats:
            played[s.player] += 1
            size[s.player] = max(size[s.player], len(seats))
            at = 3 if nobody else 0 if s.place == 1 else 3 if s.place == last else min(s.place, 3) - 1  # fmt: skip
            placings[s.player][at] += 1
    lines: list[Line] = []
    for n, q in enumerate(sorted(keys, key=lambda q: (keys[q], q)), 1):
        level = bool(lines) and keys[lines[-1].player] == keys[q]
        place = lines[-1].place if level else n
        a, b, c, d = placings[q]
        lines.append(Line(place, q, points[q], played[q], (a, b, c, d), size[q], standing(q)))  # fmt: skip
    return lines


def _group_rows(conn: DictConnection) -> list[dict]:
    """Returns the played games of each group with a table: one of three players or more in a tournament with a table
    a group, where somebody plays several games. A nameless group CGE does not know, beside named ones, is no group of
    the format."""
    return conn.execute(
        f"""
        WITH tabled AS (
            SELECT gr.group_id, coalesce(gr.cge_state, '') <> 'running' AS over FROM series se
            JOIN tournaments t USING (series_id) JOIN stages x USING (tournament_id) JOIN groups gr USING (stage_id)
            WHERE se.points_tables = 'groups' AND (gr.name <> '' OR gr.cge_group IS NOT NULL OR NOT EXISTS (
                SELECT FROM groups o WHERE o.stage_id = gr.stage_id AND o.name <> ''))),
        played AS (
            SELECT g.group_id, s.player_id, count(*) AS games FROM tabled JOIN games g USING (group_id) JOIN seats s USING (game_id)
            WHERE g.state = 'played' GROUP BY g.group_id, s.player_id),
        several AS (SELECT group_id FROM played GROUP BY group_id HAVING count(*) > 2 AND max(games) > 1),
        waiting AS (SELECT DISTINCT group_id FROM tabled JOIN games g USING (group_id) WHERE g.state IN ('prepared', 'running'))
        SELECT m.tournament_id, m.stage_id, m.group_id, tabled.over AND w.group_id IS NULL AS finished,
               pool.skip_points, pool.skip_more, pool.first_places, pool.places AS pool_places, pool.timeouts, pool.first_part, pool.second_part,
               pool.second_part IS NOT NULL AND strpos(g.cge_name, pool.second_part) > 0 AS second,
               g.batch, min(m.date) FILTER (WHERE m.state = 'played') OVER (PARTITION BY m.group_id, g.batch) AS batch_started,
               ss.points_2p, ss.points_3p, ss.points_4p, {_RULESET_COLUMNS}, {SEAT_COLUMNS}
        FROM several JOIN tabled USING (group_id) LEFT JOIN waiting w USING (group_id) JOIN game_lines m USING (group_id)
        JOIN (SELECT game_id, cge_name, regexp_replace(cge_name, '[0-9]+$', '') AS batch FROM games) g USING (game_id)
        JOIN stage_settings ss ON ss.stage_id = m.stage_id
        JOIN tournaments t ON t.tournament_id = m.tournament_id JOIN series se ON se.series_id = t.series_id {_RULESET}
        LEFT JOIN stage_pools pool ON pool.stage_id = m.stage_id
        WHERE {_COUNTED} ORDER BY m.group_id, m.date, m.game_id
        """
    ).fetchall()


_SEASON_OVER = """NOT EXISTS (SELECT FROM stages y JOIN groups gr USING (stage_id) LEFT JOIN games w USING (group_id)
                           WHERE y.tournament_id = t.tournament_id
                             AND (w.state IN ('prepared', 'running') OR gr.cge_state = 'running'))"""


def _climb_rows(conn: DictConnection) -> list[dict]:
    """Returns the played games of each season whose rounds have levelled groups, its stages in the order played; a
    stage with no levels is its final, and a group without one beside levelled groups is left out."""
    return conn.execute(
        f"""
        WITH levelled AS (
            SELECT gr.group_id, gr.level, max(gr.level) OVER (PARTITION BY x.stage_id) AS round,
                   max(gr.level) OVER (PARTITION BY x.tournament_id) AS climb
            FROM series se JOIN tournaments t USING (series_id) JOIN stages x USING (tournament_id) JOIN groups gr USING (stage_id)
            WHERE se.points_tables = 'groups')
        SELECT m.tournament_id, m.stage_id, m.group_id, l.level, {_SEASON_OVER} AS finished,
               min(m.date) OVER (PARTITION BY m.stage_id) AS started, {_RULESET_COLUMNS}, {SEAT_COLUMNS}
        FROM levelled l JOIN game_lines m USING (group_id) JOIN stage_settings ss ON ss.stage_id = m.stage_id
        JOIN tournaments t ON t.tournament_id = m.tournament_id JOIN series se ON se.series_id = t.series_id {_RULESET}
        WHERE {_COUNTED} AND l.climb IS NOT NULL AND (l.level IS NOT NULL OR l.round IS NULL)
        ORDER BY m.tournament_id, started, m.stage_id, m.group_id, m.date, m.game_id
        """
    ).fetchall()


def _climb_of(rows: Sequence[dict]) -> list[Line]:
    """Returns a season's climb from its rows (_climb_rows')."""
    rounds: list[list[tuple[int, Games]]] = []
    for _, stage in _by([r for r in rows if r["level"] is not None], "stage_id"):
        rounds.append([(g[0]["level"], [seats_of(r) for r in g]) for _, g in _by(stage, "group_id")])  # fmt: skip
    last = [r for r in rows if r["level"] is None]
    if not last:
        return climb_table(rounds)
    final = [seats_of(r) for r in last]
    return climb_table(rounds, final, group_table(final, _tiebreaks_of(last[0]), _ruleset_of(last[0])))  # fmt: skip


def _season_rows(conn: DictConnection) -> list[dict]:
    """Returns the played games of each season with one table, its stages in the order played."""
    return conn.execute(
        f"""
        SELECT m.tournament_id, m.stage_id, coalesce(ts.missed_round_points, 0) AS missed,
               {_SEASON_OVER} AS finished, {SEAT_COLUMNS}
        FROM series se JOIN tournaments t USING (series_id) JOIN stages x USING (tournament_id)
        JOIN game_lines m ON m.stage_id = x.stage_id LEFT JOIN settings ts ON ts.tournament_id = t.tournament_id
        WHERE se.points_tables = 'season' AND {_COUNTED}
        ORDER BY m.tournament_id, x.cge_stage_number, x.cge_tournament, m.date, m.game_id
        """
    ).fetchall()


def _tables_of(rows: Sequence[dict]) -> list[tuple[str | None, bool, list[Line]]]:
    """Returns a group's tables from its rows (_group_rows'), each with the part it is of and whether that is over: one
    of all its games, with part None, and one of each part of a pool whose second part has started."""
    over = rows[0]["finished"]
    if rows[0]["skip_points"] is None:
        games = [seats_of(r) for r in rows]
        return [(None, over, group_table(games, _tiebreaks_of(rows[0]), _ruleset_of(rows[0])))]  # fmt: skip
    r = rows[0]
    best = {n: r[f"points_{n}p"][0] for n in (2, 3, 4) if r[f"points_{n}p"]}
    pool = Pool(r["skip_points"], r["first_places"], r["pool_places"], r["timeouts"], best, r["skip_more"])  # fmt: skip
    first = [seats_of(r) for r in rows if not r["second"]]
    second = [seats_of(r) for r in rows if r["second"]]
    tables: list[tuple[str | None, bool, list[Line]]] = []
    dealt = sorted((r for r in rows if r["batch_started"]), key=lambda r: r["batch_started"])  # fmt: skip
    batches = [[seats_of(r) for r in batch] for _, batch in _by(dealt, "batch")]
    tables.append((None, over, pool_table(first, second, pool, batches)))
    if first and second:
        tables.append((r["first_part"], True, pool_table(first, [], pool)))
        tables.append((r["second_part"], over, pool_table(second, [], pool)))
    return tables


def derive_points_tables(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's points tables, in one committed transaction. Raises RunNotRunning unless the run is
    running."""
    with conn.transaction():
        require_running(conn, run_id)
        tables: list[tuple[int, int | None, int | None, str | None, bool, list[Line]]] = []  # fmt: skip
        for group, rows in _by(_group_rows(conn), "group_id"):
            r = rows[0]
            for part, over, lines in _tables_of(rows):
                tables.append((r["tournament_id"], r["stage_id"], group, part, over, lines))  # fmt: skip
        for tournament, rows in _by(_season_rows(conn), "tournament_id"):
            stages = [[seats_of(r) for r in played] for _, played in _by(rows, "stage_id")]  # fmt: skip
            lines = season_table(stages, rows[0]["missed"])
            tables.append((tournament, None, None, None, rows[0]["finished"], lines))
        for tournament, rows in _by(_climb_rows(conn), "tournament_id"):
            tables.append((tournament, None, None, None, rows[0]["finished"], _climb_of(rows)))  # fmt: skip
        conn.execute("DELETE FROM points_tables WHERE run_id = %s", (run_id,))
        with (
            conn.cursor() as cur,
            cur.copy(
                "COPY points_tables (run_id, tournament_id, stage_id, group_id, part, finished, player_id, place, points, games, "
                "placings, table_size, standing) FROM STDIN"
            ) as copy,
        ):
            for tournament, st, gr, part, finished, lines in tables:
                for x in lines:
                    copy.write_row((run_id, tournament, st, gr, part, finished, x.player.id, x.place, x.points, x.games,
                                    list(x.placings), x.table_size, x.standing))  # fmt: skip
        conn.execute("ANALYZE points_tables")


def _by(rows: Sequence[dict], key: str) -> list[tuple[int, list[dict]]]:
    """Returns rows by their value of key, in the order each value first comes."""
    got: dict[int, list[dict]] = {}
    for r in rows:
        got.setdefault(r[key], []).append(r)
    return list(got.items())

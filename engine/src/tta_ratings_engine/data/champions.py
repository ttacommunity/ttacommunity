"""Each season's champion in the series that name one from their top group (series.season_champions): the
lowest CGE group of each stage, once every game in it is played, or whoever the stage records."""

from collections import defaultdict
from collections.abc import Sequence
from datetime import date
from itertools import combinations
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of


class Champion(NamedTuple):
    """A season's champion: their match points and game points in the top group, and whether they share it."""

    player: Player
    match_points: float
    points: float
    shared: bool


def match_points(games: Sequence[list[Seat]]) -> dict[Player, float]:
    """Returns each player's match points in a group, from its games' seats. A match is every game two players
    played against each other there: the one placed above the other more often wins it, a point; level, they take
    half each. A game's places already hold its points and CGE's tiebreaks, so a shared place is a draw."""
    above: defaultdict[tuple[Player, Player], int] = defaultdict(int)
    met: set[tuple[Player, Player]] = set()
    got = {s.player: 0.0 for seats in games for s in seats}
    for seats in games:
        for a, b in combinations(seats, 2):
            met.add((min(a.player, b.player), max(a.player, b.player)))
            if a.place < b.place:
                above[(a.player, b.player)] += 1
            elif b.place < a.place:
                above[(b.player, a.player)] += 1
    for x, y in met:
        if above[(x, y)] > above[(y, x)]:
            got[x] += 1
        elif above[(y, x)] > above[(x, y)]:
            got[y] += 1
        else:
            got[x] += 0.5
            got[y] += 0.5
    return got


def top_group_champions(games: Sequence[list[Seat]]) -> list[Champion]:
    """Returns the champions of a top group from its games' seats, in name order: the players with most match
    points, level ones sharing the title. No games, none."""
    points: defaultdict[Player, float] = defaultdict(float)
    for seats in games:
        for s in seats:
            points[s.player] += s.culture
    matches = match_points(games)
    if not matches:
        return []
    best = max(matches.values())
    top = sorted(p for p, m in matches.items() if m == best)
    return [Champion(p, best, points[p], len(top) > 1) for p in top]


def recorded_champions(conn: DictConnection) -> dict[int, tuple[str, int, date]]:
    """Returns {stage: (series, player id, day)} of the champions stages record, the day their last played game's
    or the one recorded; a stage with neither day is left out."""
    rows = conn.execute(
        "SELECT st.stage_id, s.slug, st.champion_id, coalesce(max(g.date), st.champion_date) AS day FROM stages st "
        "JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id) LEFT JOIN groups gr USING (stage_id) "
        "LEFT JOIN games g ON g.group_id = gr.group_id AND g.state = 'played' "
        "WHERE s.season_champions AND st.champion_id IS NOT NULL GROUP BY st.stage_id, s.slug"
    ).fetchall()
    return {r["stage_id"]: (r["slug"], r["champion_id"], r["day"]) for r in rows if r["day"]}  # fmt: skip


def derive_season_champions(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's season champions: one row a champion of each finished top group, or a stage's recorded
    champion, without points. Raises RunNotRunning."""
    require_running(conn, run_id)
    rows = conn.execute(
        "WITH top AS (SELECT DISTINCT ON (gr.stage_id) gr.stage_id, gr.group_id, s.slug FROM groups gr "
        "JOIN stages st USING (stage_id) JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id) "
        "WHERE s.season_champions AND gr.cge_group IS NOT NULL ORDER BY gr.stage_id, gr.cge_group) "
        f"SELECT top.stage_id, top.slug AS series, m.state, m.date, {SEAT_COLUMNS} "
        "FROM top JOIN game_lines m USING (group_id) WHERE m.state IN ('played', 'prepared', 'running')"
    ).fetchall()
    stages: dict[int, tuple[str, list[list[Seat]], list[date]]] = {}
    unfinished = set()
    for r in rows:
        if r["state"] != "played":
            unfinished.add(r["stage_id"])
            continue
        _, games, days = stages.setdefault(r["stage_id"], (r["series"], [], []))
        games.append(seats_of(r))
        days.append(r["date"])
    recorded = recorded_champions(conn)
    out: list[tuple[int, int, int, str, bool, float, float, date]] = [
        (run_id, stage, player, series, False, 0.0, 0.0, day)
        for stage, (series, player, day) in recorded.items()
    ]
    out += [
        (
            run_id,
            stage,
            c.player.id,
            series,
            c.shared,
            c.match_points,
            c.points,
            max(days),
        )
        for stage, (series, games, days) in stages.items()
        if stage not in unfinished and stage not in recorded
        for c in top_group_champions(games)
    ]
    with conn.transaction():
        conn.execute(
            "DELETE FROM tournament_season_champions WHERE run_id = %s", (run_id,)
        )
        with conn.cursor() as cur:
            cur.executemany(
                "INSERT INTO tournament_season_champions (run_id, stage_id, player_id, series, shared, "
                "match_points, points, decided) VALUES (%s, %s, %s, %s, %s, %s, %s, %s)",
                out,
            )
        conn.execute("ANALYZE tournament_season_champions")

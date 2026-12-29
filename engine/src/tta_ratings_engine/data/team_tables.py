"""The team tables of seasons played by named teams (teams, team_players): each team's points are its players' added
up over the groups they play in, one table for each set of groups the same teams are spread over."""

import re
from collections import defaultdict
from collections.abc import Mapping, Sequence
from os.path import commonprefix
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of

type Games = Sequence[list[Seat]]


class Team(NamedTuple):
    """A season's team, by its id and name."""

    id: int
    name: str


class Line(NamedTuple):
    """A team's line in a table: its place, shared when level, its points, and its players who played with theirs, most
    first."""

    place: int
    team: Team
    points: float
    players: list[tuple[Player, float]]


class Table(NamedTuple):
    """A stage's team table: the season it is in, the first of the groups it is over, the name they share, whether
    they have no game to play, and its lines."""

    tournament: int
    stage: int
    group: int
    name: str
    finished: bool
    lines: list[Line]


def team_groups(
    groups: Mapping[int, Games], team_of: Mapping[Player, Team]
) -> list[list[int]]:
    """Returns the groups that make each table, in the order given: those with a team in common go together, and one
    without a team's player is left out."""
    got: list[tuple[set[Team], list[int]]] = []
    for group, games in groups.items():
        teams = {team_of[s.player] for seats in games for s in seats if s.player in team_of}  # fmt: skip
        if not teams:
            continue
        joined = [t for t in got if t[0] & teams]
        merged = (teams.union(*(t[0] for t in joined)), sorted([group, *(g for t in joined for g in t[1])], key=list(groups).index))  # fmt: skip
        at = got.index(joined[0]) if joined else len(got)
        got = [t for t in got if t not in joined]
        got.insert(at, merged)
    return [ids for _, ids in got]


def shared_name(names: Sequence[str]) -> str:
    """Returns the name of a table over groups named names: what they start with alike, less the board's letter."""
    return names[0] if len(names) == 1 else commonprefix(list(names)).strip()


def team_table(
    boards: Sequence[Games],
    team_of: Mapping[Player, Team],
    scorers: int,
    tiebreaks: Sequence[str],
    rulings: Mapping[Team, int] | None = None,
) -> list[Line]:
    """Returns every team in the games of boards, in order: by the points of its best scorers players, then the order
    rulings give level teams, then the tiebreaks (rulesets.team_tiebreaks). Teams still level share the place."""
    points: defaultdict[Player, float] = defaultdict(float)
    for games in boards:
        for seats in games:
            for s in seats:
                if s.player in team_of:
                    points[s.player] += s.points or 0.0
    players: defaultdict[Team, list[tuple[Player, float]]] = defaultdict(list)
    for p, n in sorted(points.items(), key=lambda x: (-x[1], x[0])):
        players[team_of[p]].append((p, n))
    counted = {t: [n for _, n in theirs[:scorers]] for t, theirs in players.items()}
    total = {t: round(sum(ns), 6) for t, ns in counted.items()}
    ruled = rulings or {}
    keys: dict[Team, tuple[float, ...]] = {}
    for t, n in total.items():
        level = {o for o, m in total.items() if m == n}
        order = ruled.get(t, len(total) + 1)
        keys[t] = (-n, order, *(_tiebreak(rule, t, level, boards, team_of, counted) for rule in tiebreaks))  # fmt: skip
    lines: list[Line] = []
    for n, t in enumerate(sorted(keys, key=lambda t: (keys[t], t.name)), 1):
        same = bool(lines) and keys[lines[-1].team] == keys[t]
        lines.append(Line(lines[-1].place if same else n, t, total[t], players[t]))
    return lines


def _tiebreak(
    rule: str,
    team: Team,
    level: set[Team],
    boards: Sequence[Games],
    team_of: Mapping[Player, Team],
    counted: Mapping[Team, list[float]],
) -> float:
    """Returns a team's figure under a tiebreak against the teams level with it, the lower ahead."""
    if rule == "weakerPlayer":
        return -min(counted[team])
    if rule == "lastBoard":
        places = [s.place for seats in boards[-1] if len(seats) == 4
                  for s in seats if team_of.get(s.player) == team]  # fmt: skip
        return min(places, default=5)
    games = [seats for board in boards for seats in board]
    if rule == "headToHead":
        return -sum(
            (s.place < o.place) - (s.place > o.place)
            for seats in games
            for s in seats
            for o in seats
            if team_of.get(s.player) == team and team_of.get(o.player) in level - {team}
        )
    if rule == "cultureShare":
        theirs = everyone = 0.0
        for seats in games:
            best = max(s.culture for s in seats)
            for s in seats:
                if team_of.get(s.player) == team:
                    theirs += {"resigned": best / 2, "timed_out": 0.0}.get(s.outcome or "", s.culture)  # fmt: skip
                    everyone += sum(o.culture for o in seats)
        return -round(theirs / everyone, 9) if everyone else 0.0
    raise ValueError(f"unknown team tiebreak {rule!r}")


def team_tables(conn: DictConnection) -> list[Table]:
    """Returns every team table, a season's stages in order and a stage's tables by their first group: of the stages
    with team_scorers, from the games played and those every player timed out of."""
    team_of: defaultdict[int, dict[Player, Team]] = defaultdict(dict)
    for r in conn.execute(
        "SELECT x.tournament_id, x.team_id, t.name AS team, p.player_id, p.name FROM team_players x "
        "JOIN teams t USING (team_id) JOIN players p USING (player_id)"
    ):
        team_of[r["tournament_id"]][Player(r["name"], r["player_id"])] = Team(r["team_id"], r["team"])  # fmt: skip
    rulings: defaultdict[int, dict[Team, int]] = defaultdict(dict)
    for r in conn.execute(
        "SELECT r.stage_id, r.team_id, t.name, r.place FROM team_rulings r JOIN teams t USING (team_id)"
    ):
        rulings[r["stage_id"]][Team(r["team_id"], r["name"])] = r["place"]
    stages: defaultdict[int, list[dict]] = defaultdict(list)
    for r in conn.execute(
        f"""
        SELECT m.tournament_id, m.stage_id, m.group_id, m.group_name, x.team_scorers, r.team_tiebreaks,
               gr.cge_state IS DISTINCT FROM 'running' AND NOT EXISTS (SELECT FROM games w
                   WHERE w.group_id = m.group_id AND w.state IN ('prepared', 'running')) AS finished, {SEAT_COLUMNS}
        FROM stages x JOIN tournaments t USING (tournament_id) JOIN series se USING (series_id)
        LEFT JOIN rulesets r ON r.ruleset_id = coalesce(t.ruleset_id, se.ruleset_id)
        JOIN game_lines m USING (stage_id) JOIN groups gr ON gr.group_id = m.group_id
        WHERE x.team_scorers IS NOT NULL
          AND (m.state = 'played' OR (m.state = 'never_played' AND 'timed_out' = ALL(m.outcomes)))
        ORDER BY m.tournament_id, x.cge_stage_number, m.stage_id, gr.cge_group NULLS LAST, m.group_id, m.date, m.game_id
        """
    ):
        stages[r["stage_id"]].append(r)
    got: list[Table] = []
    for stage, rows in stages.items():
        first = rows[0]
        teams = team_of[first["tournament_id"]]
        groups: defaultdict[int, list[list[Seat]]] = defaultdict(list)
        facts = {r["group_id"]: r for r in rows}
        for r in rows:
            groups[r["group_id"]].append(seats_of(r))
        tiebreaks = re.findall(r"\w+", first["team_tiebreaks"] or "")
        for ids in team_groups(groups, teams):
            boards = sorted(ids, key=lambda g: facts[g]["group_name"])
            got.append(
                Table(
                    first["tournament_id"], stage, ids[0], shared_name([facts[g]["group_name"] for g in boards]),
                    all(facts[g]["finished"] for g in ids),
                    team_table([groups[g] for g in boards], teams, first["team_scorers"], tiebreaks, rulings[stage]),
                )
            )  # fmt: skip
    return got


def derive_team_tables(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's team tables, in one committed transaction. Raises RunNotRunning unless the run is
    running."""
    with conn.transaction():
        require_running(conn, run_id)
        tables = team_tables(conn)
        conn.execute("DELETE FROM team_tables WHERE run_id = %s", (run_id,))
        with (
            conn.cursor() as cur,
            cur.copy(
                "COPY team_tables (run_id, tournament_id, stage_id, group_id, name, finished, team_id, place, points, "
                "player_ids, player_points) FROM STDIN"
            ) as copy,
        ):
            for t in tables:
                for x in t.lines:
                    copy.write_row((run_id, t.tournament, t.stage, t.group, t.name, t.finished, x.team.id, x.place, x.points,
                                    [p.id for p, _ in x.players], [n for _, n in x.players]))  # fmt: skip
        conn.execute("ANALYZE team_tables")

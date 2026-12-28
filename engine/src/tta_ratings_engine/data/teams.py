"""The teams of two in the tournaments played by teams (series.teams): found from who shares their games, with each
team's record and, once an edition finishes, its podium from the final and the third-place game."""

from collections import Counter, defaultdict
from collections.abc import Sequence
from datetime import date
from itertools import combinations
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of

Team = tuple[Player, Player]


class TeamGame(NamedTuple):
    """A played game of an edition: its stage, its day and its seats in starting order."""

    stage: int
    day: date
    seats: list[Seat]


class Record(NamedTuple):
    """A team's games in an edition: played, won, drawn and lost."""

    played: int
    won: int
    drawn: int
    lost: int


def _team(a: Player, b: Player) -> Team:
    """Returns the team of two players, in alphabetical order."""
    x, y = sorted((a, b), key=lambda p: (p.name.casefold(), p.id))
    return (x, y)


def team_name(team: Team) -> str:
    """Returns a team's name: "Team" and its players in alphabetical order."""
    a, b = _team(*team)
    return f"Team {a.name} {b.name}"


def sides(games: Sequence[TeamGame]) -> list[tuple[Team, Team] | None]:
    """Returns each game's two teams, None for a game not of four players. Partners are the players who share most
    of the edition's games: of a game's three ways to pair its players, the one whose pairs played together most.
    Where no way leads (a first round), teams sit A B B A: the first and last to start against the two between."""
    together: Counter[frozenset[Player]] = Counter()
    for g in games:
        if len(g.seats) == 4:
            together.update(
                frozenset(pair) for pair in combinations((s.player for s in g.seats), 2)
            )
    got: list[tuple[Team, Team] | None] = []
    for g in games:
        if len(g.seats) != 4:
            got.append(None)
            continue
        a, b, c, d = (s.player for s in g.seats)
        ways = [((a, d), (b, c)), ((a, b), (c, d)), ((a, c), (b, d))]
        score = [together[frozenset(x)] + together[frozenset(y)] for x, y in ways]
        best = [w for w, n in zip(ways, score, strict=True) if n == max(score)]
        x, y = best[0] if len(best) == 1 else ways[0]
        got.append((_team(*x), _team(*y)))
    return got


def winner(game: TeamGame, a: Team, b: Team) -> Team | None:
    """Returns the team that won a game: the team with more culture together; or, when a player timed out, the
    other team; or, when players resigned, the team that did not resign first. A game's places hold that order:
    the first to resign is placed last of them. None for a draw, or when both teams timed out."""
    timed_out = {s.player in a for s in game.seats if s.outcome == "timed_out"}
    if timed_out:
        return None if len(timed_out) == 2 else (b if True in timed_out else a)
    resigned = [s for s in game.seats if s.outcome == "resigned"]
    if resigned:
        first = max(resigned, key=lambda s: s.place)
        return b if first.player in a else a
    culture = {s.player: s.culture for s in game.seats}
    total_a, total_b = sum(culture[p] for p in a), sum(culture[p] for p in b)
    if total_a == total_b:
        return None
    return a if total_a > total_b else b


def team_records(games: Sequence[TeamGame]) -> dict[Team, Record]:
    """Returns each team's record over an edition's games."""
    tally: defaultdict[Team, list[int]] = defaultdict(lambda: [0, 0, 0, 0])
    for g, pair in zip(games, sides(games), strict=True):
        if pair is None:
            continue
        won = winner(g, *pair)
        for team in pair:
            tally[team][0] += 1
            tally[team][1 if won == team else 2 if won is None else 3] += 1
    return {team: Record(*t) for team, t in tally.items()}


def team_podium(games: Sequence[TeamGame]) -> list[tuple[int, Team]]:
    """Returns an edition's podium from its games in the order played: the last stage's final (the game between
    two teams that won their game before it), its winner then its loser, then the winner of the third-place game
    (between two teams that lost theirs). None unless the last stage is one final, with or without a third-place
    game, and the final was won."""
    if not games:
        return []
    last = games[-1].stage
    before: dict[Team, bool] = {}
    finals: list[tuple[tuple[Team, Team], Team | None]] = []
    thirds: list[Team | None] = []
    in_last = 0
    for g, pair in zip(games, sides(games), strict=True):
        if pair is None:
            continue
        won = winner(g, *pair)
        if g.stage != last:
            for team in pair:
                before[team] = won == team
            continue
        in_last += 1
        came = [before.get(team) for team in pair]
        if came == [True, True]:
            finals.append((pair, won))
        elif came == [False, False]:
            thirds.append(won)
    if len(finals) != 1 or in_last != 1 + len(thirds) or len(thirds) > 1:
        return []
    pair, first = finals[0]
    if first is None:
        return []
    places = [(1, first), (2, pair[1] if pair[0] == first else pair[0])]
    return places + [(3, t) for t in thirds if t is not None]


def team_games(conn: DictConnection) -> list[dict]:
    """Returns the played games of every edition played by teams, in the order played: an edition is a tournament
    or group directly under a series marked teams, with all the games beneath it. Each row gives its tournament,
    season and where their ruleset takes a podium from, and says whether its edition is finished: CGE has
    finished every tournament of it, and it has no game to play."""
    return conn.execute(
        f"""
        WITH RECURSIVE part AS (
            SELECT c.series_id, c.slug AS edition FROM series p JOIN series c ON c.parent_id = p.series_id
            WHERE p.teams
            UNION ALL
            SELECT c.series_id, part.edition FROM part JOIN series c ON c.parent_id = part.series_id),
        open AS (
            SELECT part.edition FROM part JOIN cge_tournaments c USING (series_id)
            WHERE c.cge_state IS DISTINCT FROM 'finished'
            UNION
            SELECT part.edition FROM part JOIN game_lines m USING (series_id)
            WHERE m.state IN ('prepared', 'running'))
        SELECT part.edition, se.slug AS series, t.label AS season, r.podium, m.stage_id, m.date, {SEAT_COLUMNS},
               NOT EXISTS (SELECT FROM open WHERE open.edition = part.edition) AS finished
        FROM part JOIN game_lines m USING (series_id) JOIN series se USING (series_id)
        JOIN tournaments t ON t.tournament_id = m.tournament_id
        LEFT JOIN rulesets r ON r.ruleset_id = coalesce(t.ruleset_id, se.ruleset_id) WHERE m.state = 'played'
        ORDER BY part.edition, m.date, m.finished_at NULLS LAST, m.game_id
        """
    ).fetchall()


def derive_teams(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's teams (tournament_teams): every team of each edition played by teams with its record,
    and its podium place once the edition is finished. Raises RunNotRunning unless the run is running."""
    require_running(conn, run_id)
    editions: dict[str, tuple[bool, list[TeamGame]]] = {}
    for r in team_games(conn):
        _, games = editions.setdefault(r["edition"], (r["finished"], []))
        games.append(TeamGame(r["stage_id"], r["date"], seats_of(r)))
    out: list[tuple] = []
    for edition, (finished, games) in editions.items():
        places = {t: p for p, t in team_podium(games)} if finished else {}
        day = games[-1].day
        out.extend(
            (run_id, edition, a.id, b.id, *record, places.get((a, b)), day if (a, b) in places else None)
            for (a, b), record in team_records(games).items()
        )  # fmt: skip
    with conn.transaction():
        conn.execute("DELETE FROM tournament_teams WHERE run_id = %s", (run_id,))
        with conn.cursor() as cur:
            cur.executemany(
                "INSERT INTO tournament_teams (run_id, series, player_a, player_b, played, won, drawn, lost, "
                "place, finished) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
                out,
            )
        conn.execute("ANALYZE tournament_teams")

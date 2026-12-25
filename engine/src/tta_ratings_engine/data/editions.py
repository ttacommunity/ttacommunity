"""The editions of the tournaments whose stages run in editions (series.stage_editions, and every tournament under
one): a CGE tournament's rounds, a new edition starting where a round has more players than the one before. Each
finished edition's podium comes from its last round."""

from collections import defaultdict
from collections.abc import Sequence
from datetime import date
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import (
    _TIEBREAK_COLUMNS,
    Podium,
    Tiebreaks,
    _tiebreaks_of,
    group_podium,
)
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, by_place, seats_of


class Round(NamedTuple):
    """One CGE stage of a tournament run in editions: its number, how many players it holds, whether it is still
    open (CGE has not finished it, or it has a game to play), its tiebreaks, its played games by group and the day
    of its last game."""

    number: int
    players: int
    open: bool
    tiebreaks: Tiebreaks
    groups: dict[int, list[list[Seat]]]
    day: date | None


def editions(rounds: Sequence[Round]) -> list[list[Round]]:
    """Returns a tournament's rounds, in order, as its editions: a round of more players than the one before
    starts the next edition."""
    got: list[list[Round]] = []
    for r in rounds:
        if not got or r.players > got[-1][-1].players:
            got.append([])
        got[-1].append(r)
    return got


def finished_editions(
    rounds: Sequence[Round], tournament_finished: bool
) -> list[tuple[int, list[Round]]]:
    """Returns the finished editions of a tournament's rounds, each with its number from 1: every edition before
    the latest, and the latest once it has as many rounds as the one before it or CGE has finished the tournament.
    """
    all_of = editions(rounds)
    got = list(enumerate(all_of, 1))
    waiting = len(all_of) < 2 or len(all_of[-1]) < len(all_of[-2])
    if all_of and not tournament_finished and waiting:
        got.pop()
    return got


def _places(games: list[list[Seat]], tiebreaks: Tiebreaks) -> list[tuple[int, Player]]:
    """Returns a group's first three places: one game's by its places, up to a place players share; several games'
    as CGE ranks a group."""
    if len(games) != 1:
        return group_podium(games, tiebreaks)
    seats = by_place(games[0])
    got: list[tuple[int, Player]] = []
    for s in seats[:3]:
        if sum(o.place == s.place for o in seats) > 1:
            break
        got.append((len(got) + 1, s.player))
    return got


def edition_podium(rounds: Sequence[Round]) -> list[tuple[int, Player]]:
    """Returns an edition's podium from its last round, none while that round is open. One group: its first three.
    Two groups of two players: the final is the one whose players placed higher in the round before, its winner
    and loser first and second, and the other group's winner third. Any other last round is no final."""
    if not rounds or rounds[-1].open:
        return []
    last = rounds[-1]
    groups = list(last.groups.values())
    if len(groups) == 1:
        return _places(groups[0], last.tiebreaks)
    duels = [{s.player for g in games for s in g} for games in groups]
    if len(groups) != 2 or any(len(d) != 2 for d in duels) or len(rounds) < 2:
        return []
    before = {s.player: s.place for games in rounds[-2].groups.values() for g in games for s in g}  # fmt: skip
    if any(p not in before for d in duels for p in d):
        return []
    a, b = (sum(before[p] for p in d) for d in duels)
    if a == b:
        return []
    final, third = (groups[0], groups[1]) if a < b else (groups[1], groups[0])
    top = _places(final, last.tiebreaks)
    if len(top) < 2:
        return []
    return top[:2] + [(3, p) for _, p in _places(third, last.tiebreaks)[:1]]


def derive_edition_podiums(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's edition podiums (tournament_derived_podiums, source edition), in one committed
    transaction. Raises RunNotRunning unless the run is running."""
    with conn.transaction():
        require_running(conn, run_id)
        got = edition_podiums(conn)
        conn.execute(
            "DELETE FROM tournament_derived_podiums WHERE run_id = %s AND source = 'edition'", (run_id,)
        )  # fmt: skip
        with conn.cursor() as cur:
            cur.executemany(
                "INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source) "
                "VALUES (%s, %s, %s, %s, %s, %s, %s)",
                [(run_id, p.series, p.season, p.place, p.player.id, p.finished, p.source) for p in got],
            )  # fmt: skip
        conn.execute("ANALYZE tournament_derived_podiums")


def edition_podiums(conn: DictConnection) -> list[Podium]:
    """Returns the podium places of every finished edition of the tournaments run in editions, each tournament's
    editions numbered from 1 as its season."""
    part = (
        "WITH RECURSIVE part AS (SELECT series_id, slug FROM series WHERE stage_editions "
        "UNION ALL SELECT c.series_id, c.slug FROM part JOIN series c ON c.parent_id = part.series_id) "
    )
    stages = conn.execute(
        part
        + f"""
        SELECT part.slug, st.stage_id, st.cge_tournament, st.cge_stage_number AS number, {_TIEBREAK_COLUMNS},
               c.cge_state IS NOT DISTINCT FROM 'finished' AS tournament_finished,
               (SELECT count(DISTINCT m.player_id) FROM groups g JOIN group_members m USING (group_id)
                WHERE g.stage_id = st.stage_id) AS players,
               (st.cge_state IS NOT NULL AND st.cge_state <> 'finished') OR EXISTS (
                   SELECT FROM groups g JOIN games x USING (group_id)
                   WHERE g.stage_id = st.stage_id AND x.state IN ('prepared', 'running')) AS open
        FROM part JOIN tournaments t USING (series_id) JOIN stages st USING (tournament_id)
        JOIN cge_tournaments c ON c.cge_tournament = st.cge_tournament
        LEFT JOIN stage_settings ss ON ss.stage_id = st.stage_id
        ORDER BY part.slug, st.cge_tournament, st.cge_stage_number
        """
    ).fetchall()
    games: defaultdict[int, defaultdict[int, list[tuple[date, list[Seat]]]]] = (
        defaultdict(lambda: defaultdict(list))
    )
    for r in conn.execute(
        part
        + f"SELECT m.stage_id, m.group_id, m.date, {SEAT_COLUMNS} FROM part JOIN game_lines m USING (series_id) "
        "WHERE m.state = 'played' ORDER BY m.date, m.game_id"
    ):
        games[r["stage_id"]][r["group_id"]].append((r["date"], seats_of(r)))
    tournaments: defaultdict[tuple[str, int], list[dict]] = defaultdict(list)
    for s in stages:
        tournaments[(s["slug"], s["cge_tournament"])].append(s)
    got: list[Podium] = []
    for (slug, _), rows in tournaments.items():
        rounds = []
        for s in rows:
            held = games[s["stage_id"]]
            days = [day for group in held.values() for day, _ in group]
            seen = {x.player for group in held.values() for _, g in group for x in g}
            rounds.append(
                Round(
                    s["number"],
                    s["players"] or len(seen),
                    s["open"],
                    _tiebreaks_of(s),
                    {k: [g for _, g in group] for k, group in held.items()},
                    max(days) if days else None,
                )
            )
        for number, edition in finished_editions(rounds, rows[0]["tournament_finished"]):  # fmt: skip
            day = edition[-1].day
            if day is not None:
                got.extend(
                    Podium(slug, str(number), place, player, day, "edition")
                    for place, player in edition_podium(edition)
                )
    return got

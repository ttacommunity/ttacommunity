"""The podiums a run works out once a tournament finishes, by its ruleset: from its final's games, its top group's or
its points over every stage, its teams' final or the points of its teams; a blitz cup's from its knockout's final and third-place match."""

from collections import Counter, defaultdict
from collections.abc import Sequence
from datetime import date
from typing import NamedTuple

from tta_ratings_engine.data.champions import match_points
from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of
from tta_ratings_engine.data.team_tables import Table, team_tables
from tta_ratings_engine.data.teams import TeamGame, team_games, team_podium

_HEAD_TO_HEAD = "duelPositionsComparison"
_WINNER_SCORE = "winnerScore"
# Our own names, for the tiebreakers a ruleset has and CGE does not: games won, games won against the others level,
# fewer time-outs, and the culture by which a player beat the others level.
_WINS = "wins"
_WINS_AMONG_LEVEL = "winsAmongLevel"
_FEWER_TIMEOUTS = "fewerTimeouts"
_CULTURE_AMONG_LEVEL = "cultureAmongLevel"

# The stage_settings columns _tiebreaks_of reads, for a view aliased ss.
_TIEBREAK_COLUMNS = "ss.tiebreak_2p, ss.tiebreak_3p_plus, ss.winner_score_minimum"

# The rulesets join of a season aliased t of a series aliased se, as r, and the columns _tiebreaks_of and _ruleset_of
# read for it and the stage's settings, ss.
_RULESET = "JOIN rulesets r ON r.ruleset_id = coalesce(t.ruleset_id, se.ruleset_id)"
_RULESET_COLUMNS = (
    "coalesce(r.tiebreak_2p, ss.tiebreak_2p) AS tiebreak_2p, "
    "coalesce(r.tiebreak_3p_plus, ss.tiebreak_3p_plus) AS tiebreak_3p_plus, ss.winner_score_minimum, "
    "r.rank_by, r.level_places, r.tiebreak_2p IS NULL AS cge_ties"
)


class Tiebreaks(NamedTuple):
    """A stage's tiebreakers by CGE's names, in order: for two players level on points, and for more; and the least
    winner score in percent a game gives."""

    two: tuple[str, ...]
    more: tuple[str, ...]
    minimum: float


class Ruleset(NamedTuple):
    """How a ruleset ranks players: by the matches they won rather than their points, whether players still level
    share a place rather than wait for a ruling, and whether CGE's rules split ties, so fewer games does too."""

    by_matches: bool = False
    shared: bool = False
    cge_ties: bool = True


# How CGE ranks a group: by points and its own tiebreakers, a level place left for a ruling.
CGE_RANKING = Ruleset()


class Podium(NamedTuple):
    """One worked-out podium place of a series' season: its player, the day it finished and what it came from
    (final, knockout, top_group, all_stages, teams, team_points or edition)."""

    series: str
    season: str
    place: int
    player: Player
    finished: date
    source: str


class Match(NamedTuple):
    """A decided knockout match: its winner and loser (None for a member with no CGE player), and whether it is the
    third-place match."""

    winner: Player | None
    loser: Player | None
    third_place: bool


def group_podium(
    games: Sequence[list[Seat]], tiebreaks: Tiebreaks, ruleset: Ruleset = CGE_RANKING
) -> list[tuple[int, Player]]:
    """Returns a group's podium places, best first: by points or matches won, then the tiebreakers in order, then,
    where CGE's rules split ties, fewer games. Players still level share a place, or that place and those below it
    are left out for a ruling, as ruleset says; a tiebreaker we cannot apply always leaves them out."""
    points: defaultdict[Player, float] = defaultdict(float)
    played: Counter[Player] = Counter()
    for seats in games:
        for s in seats:
            points[s.player] += s.points or 0.0
            played[s.player] += 1
    ranked_by = match_points(games) if ruleset.by_matches else points
    levels: defaultdict[float, list[Player]] = defaultdict(list)
    for player, total in ranked_by.items():
        levels[round(total, 6)].append(player)
    places: list[tuple[int, Player]] = []
    for total in sorted(levels, reverse=True):
        level = levels[total]
        rules = tiebreaks.two if len(level) == 2 else tiebreaks.more
        keys = [_tiebreak(rule, level, games, tiebreaks.minimum) for rule in rules]
        if len(level) > 1 and None in keys:
            return places
        fewer = played if ruleset.cge_ties else dict.fromkeys(level, 0)
        rank = {q: (*(k[q] for k in keys if k), fewer[q]) for q in level}
        for r in sorted(set(rank.values())):
            if not _place(places, [q for q in level if rank[q] == r], ruleset.shared):
                return places
    return places


def _place(places: list[tuple[int, Player]], level: list[Player], shared: bool) -> bool:
    """Adds the next place to a podium, for the players level on it, by name; none when they are several and do not
    share. Returns whether there is a place after it."""
    if len(level) > 1 and not shared:
        return False
    place = len(places) + 1
    places.extend((place, q) for q in sorted(level))
    return len(places) < 3


def stages_podium(
    stages: Sequence[Sequence[list[Seat]]],
    missed: float = 0.0,
    ruleset: Ruleset = CGE_RANKING,
) -> list[tuple[int, Player]]:
    """Returns a season's podium places, best first, from the games of its stages in order: by points over every
    stage, a player who joined late given missed for each stage before their first game; players level split by
    their points up to the stage before the last, then up to the one before that. Players still level share a place,
    or that place and those below it are left out for a ruling, as ruleset says."""
    rank = stage_totals(stages, missed)
    places: list[tuple[int, Player]] = []
    for r in sorted(set(rank.values()), reverse=True):
        if not _place(places, [q for q in rank if rank[q] == r], ruleset.shared):
            break
    return places


def stage_totals(
    stages: Sequence[Sequence[list[Seat]]], missed: float = 0.0
) -> dict[Player, tuple[float, ...]]:
    """Returns each player's points up to each stage, the last stage first, from the games of the stages in order; a
    player who joined late has missed for each stage before their first game."""
    first: dict[Player, int] = {}
    for n, games in enumerate(stages):
        for seats in games:
            for s in seats:
                first.setdefault(s.player, n)
    totals: defaultdict[Player, float] = defaultdict(float)
    upto: dict[Player, list[float]] = {q: [] for q in first}
    for n, games in enumerate(stages):
        for seats in games:
            for s in seats:
                totals[s.player] += s.points or 0.0
        for q, joined in first.items():
            totals[q] += missed if n < joined else 0.0
            upto[q].append(round(totals[q], 6))
    return {q: tuple(reversed(v)) for q, v in upto.items()}


def _tiebreaks_of(row: dict) -> Tiebreaks:
    """Returns the tiebreaks of a loader's row; CGE writes each list with commas."""

    def names(text: str | None) -> tuple[str, ...]:
        return tuple(n.strip() for n in (text or "").split(",") if n.strip())

    return Tiebreaks(
        names(row["tiebreak_2p"]),
        names(row["tiebreak_3p_plus"]),
        row["winner_score_minimum"] or 0.0,
    )


def _ruleset_of(row: dict) -> Ruleset:
    """Returns the ruleset of a loader's row."""
    return Ruleset(
        row["rank_by"] == "matches", row["level_places"] == "shared", row["cge_ties"]
    )


def _tiebreak(
    rule: str, level: list[Player], games: Sequence[list[Seat]], minimum: float
) -> dict[Player, float] | None:
    """Returns each level player's figure under a tiebreaker, the lower ahead; None where we cannot say how CGE
    splits them: head-to-head with a time-out in a game they shared, or a tiebreaker no final has used."""
    got = dict.fromkeys(level, 0.0)
    for seats in games:
        theirs = [s for s in seats if s.player in got]
        if rule == _HEAD_TO_HEAD and len(level) == 2:
            if len(theirs) == 2:
                if any(s.outcome == "timed_out" for s in theirs):
                    return None
                a, b = theirs
                got[a.player] -= a.place < b.place
                got[b.player] -= b.place < a.place
        elif rule == _WINNER_SCORE:
            best = max(s.culture for s in seats)
            for s in theirs:
                if s.outcome != "timed_out" and best > 0:
                    got[s.player] -= max(100 * s.culture / best, minimum)
        elif rule == _WINS:
            for s in theirs:
                got[s.player] -= all(s.place < o.place for o in seats if o is not s)
        elif rule == _WINS_AMONG_LEVEL:
            for s in theirs:
                got[s.player] -= sum(s.place < o.place for o in theirs)
        elif rule == _FEWER_TIMEOUTS:
            for s in theirs:
                got[s.player] += s.outcome == "timed_out"
        elif rule == _CULTURE_AMONG_LEVEL:
            for s in theirs:
                got[s.player] -= sum(s.culture - o.culture for o in theirs)
        else:
            return None
    return {q: round(v, 6) for q, v in got.items()}


def knockout_podium(matches: Sequence[Match]) -> list[tuple[int, Player | None]]:
    """Returns a knockout's podium from its last round's decided matches: the final's winner and loser, then the
    third-place match's winner; none when the round holds more than one other match, so it is not the final."""
    finals = [m for m in matches if not m.third_place]
    if len(finals) != 1:
        return []
    places = [(1, finals[0].winner), (2, finals[0].loser)]
    return places + [(3, m.winner) for m in matches if m.third_place]


# Whether CGE has finished the tournament aliased t, as _finished_cups says.
_FINISHED = """EXISTS (SELECT FROM stages x WHERE x.tournament_id = t.tournament_id AND x.cge_tournament IS NOT NULL)
              AND NOT EXISTS (SELECT FROM stages x JOIN cge_tournaments c ON c.cge_tournament = x.cge_tournament
                              WHERE x.tournament_id = t.tournament_id AND c.cge_state IS DISTINCT FROM 'finished'
                                AND (x.cge_state IS DISTINCT FROM 'finished' OR c.cge_state IS NOT NULL AND NOT EXISTS (
                                    SELECT FROM stages y WHERE y.cge_tournament = x.cge_tournament
                                      AND y.tournament_id <> t.tournament_id AND y.cge_stage_number > x.cge_stage_number)
                                  AND NOT EXISTS (
                                    SELECT FROM tournaments o JOIN stages y USING (tournament_id) JOIN groups USING (stage_id)
                                      JOIN games later USING (group_id)
                                    WHERE o.series_id = t.series_id AND o.tournament_id <> t.tournament_id AND later.state = 'played'
                                      AND later.date > (SELECT max(g.date) FROM stages z JOIN groups USING (stage_id)
                                        JOIN games g USING (group_id) WHERE z.tournament_id = t.tournament_id AND g.state = 'played'))))
              AND NOT EXISTS (SELECT FROM stages x JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
                              WHERE x.tournament_id = t.tournament_id AND g.state IN ('prepared', 'running'))"""


def _finished_cups(conn: DictConnection) -> list[dict]:
    """Returns the played games of each finished final_stage cup's final (the stage of its last played game), with
    the group each is in. A cup is finished once CGE has finished its tournament, or has finished its stages and
    either gone on to a later season's or keeps no state of the tournament (an old one), or a later season has a game
    played after its last, and it has no game to play. A blitz cup with a knockout is left to its knockout, and a tournament run in editions to
    them."""
    return conn.execute(
        f"""
        WITH RECURSIVE in_editions AS (
            SELECT series_id FROM series WHERE stage_editions
            UNION ALL SELECT c.series_id FROM in_editions e JOIN series c ON c.parent_id = e.series_id),
        cup AS (
            SELECT se.slug, t.tournament_id, t.label FROM series se JOIN tournaments t USING (series_id)
            {_RULESET}
            WHERE r.podium = 'final_stage' AND se.results_rules IS NULL
              AND se.series_id NOT IN (SELECT series_id FROM in_editions)
              AND NOT EXISTS (SELECT FROM blitz_rounds r WHERE r.tournament_id = t.tournament_id AND r.kind = 'knockout')
              AND {_FINISHED}),
        final AS (
            SELECT DISTINCT ON (cup.tournament_id) cup.slug, cup.label, gr.stage_id
            FROM cup JOIN stages x USING (tournament_id) JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
            WHERE g.state = 'played' ORDER BY cup.tournament_id, g.date DESC, gr.stage_id DESC)
        SELECT final.slug AS series, final.label AS season, m.group_id, m.date, {_RULESET_COLUMNS}, {SEAT_COLUMNS}
        FROM final JOIN game_lines m USING (stage_id) JOIN stage_settings ss USING (stage_id)
        JOIN tournaments t ON t.tournament_id = m.tournament_id JOIN series se ON se.series_id = t.series_id {_RULESET}
        WHERE m.state = 'played' ORDER BY m.date, m.game_id
        """
    ).fetchall()


def _finished_top_groups(conn: DictConnection) -> list[dict]:
    """Returns the played games of each finished top_group season's top group: the lowest CGE group of the stage of
    its last played game. A season is finished once it has no game to play."""
    return conn.execute(
        f"""
        WITH season AS (
            SELECT se.slug, t.tournament_id, t.label FROM series se JOIN tournaments t USING (series_id)
            {_RULESET}
            WHERE r.podium = 'top_group'
              AND NOT EXISTS (SELECT FROM stages x JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
                              WHERE x.tournament_id = t.tournament_id AND g.state IN ('prepared', 'running'))),
        last AS (
            SELECT DISTINCT ON (season.tournament_id) season.slug, season.label, gr.stage_id
            FROM season JOIN stages x USING (tournament_id) JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
            WHERE g.state = 'played' ORDER BY season.tournament_id, g.date DESC, gr.stage_id DESC),
        top AS (
            SELECT DISTINCT ON (last.stage_id) last.slug, last.label, gr.group_id
            FROM last JOIN groups gr USING (stage_id) WHERE gr.cge_group IS NOT NULL
            ORDER BY last.stage_id, gr.cge_group)
        SELECT top.slug AS series, top.label AS season, m.date, {_RULESET_COLUMNS}, {SEAT_COLUMNS}
        FROM top JOIN game_lines m USING (group_id) JOIN stage_settings ss USING (stage_id)
        JOIN tournaments t ON t.tournament_id = m.tournament_id JOIN series se ON se.series_id = t.series_id {_RULESET}
        WHERE m.state = 'played' ORDER BY m.date, m.game_id
        """
    ).fetchall()


def _finished_all_stages(conn: DictConnection) -> list[dict]:
    """Returns the played games of each finished all_stages season (finished as a cup is), with the stage each is
    in and the season's points for each stage a player missed before joining, the stages in the order played: by
    CGE's stage number, then by CGE tournament where a season runs over several, turn about."""
    return conn.execute(
        f"""
        WITH season AS MATERIALIZED (
            SELECT se.slug, t.tournament_id, t.label, r.rank_by, r.level_places, r.tiebreak_2p IS NULL AS cge_ties
            FROM series se JOIN tournaments t USING (series_id) {_RULESET}
            WHERE r.podium = 'all_stages' AND {_FINISHED})
        SELECT season.slug AS series, season.label AS season, x.stage_id, m.date,
               coalesce(ts.missed_round_points, 0) AS missed_round_points,
               season.rank_by, season.level_places, season.cge_ties, {SEAT_COLUMNS}
        FROM season JOIN stages x USING (tournament_id) JOIN game_lines m USING (stage_id)
        LEFT JOIN settings ts ON ts.tournament_id = season.tournament_id
        WHERE m.state = 'played'
        ORDER BY x.cge_stage_number, x.cge_tournament, m.date, m.game_id
        """
    ).fetchall()


def _knockout_rounds(conn: DictConnection) -> list[dict]:
    """Returns the matches of each blitz cup's last knockout round, once every one of them is decided by a win: its
    winner and loser (their player ids None for a member with no CGE player), whether it is the third-place match,
    and the day it was decided (its last game's, else its decision's)."""
    return conn.execute(
        """
        WITH last AS (
            SELECT DISTINCT ON (r.tournament_id) r.tournament_id, r.round_id FROM blitz_rounds r
            WHERE r.kind = 'knockout' ORDER BY r.tournament_id, r.number DESC),
        decided AS (
            SELECT last.* FROM last WHERE NOT EXISTS (
                SELECT FROM blitz_matches m WHERE m.round_id = last.round_id
                  AND (m.entry_b IS NULL OR m.result IS DISTINCT FROM 'a' AND m.result IS DISTINCT FROM 'b')))
        SELECT se.slug AS series, t.label AS season, m.third_place,
               w.player_id AS winner_id, pw.name AS winner, l.player_id AS loser_id, pl.name AS loser,
               coalesce((SELECT max(g.date) FROM blitz_match_games bg JOIN games g USING (game_id)
                         WHERE bg.match_id = m.match_id), (m.decided_at AT TIME ZONE 'UTC')::date) AS day
        FROM decided JOIN blitz_matches m USING (round_id)
        JOIN tournaments t ON t.tournament_id = decided.tournament_id JOIN series se USING (series_id)
        JOIN blitz_entries ew ON ew.entry_id = CASE m.result WHEN 'a' THEN m.entry_a ELSE m.entry_b END
        JOIN blitz_entries el ON el.entry_id = CASE m.result WHEN 'a' THEN m.entry_b ELSE m.entry_a END
        JOIN members w ON w.member_id = ew.member_id JOIN members l ON l.member_id = el.member_id
        LEFT JOIN players pw ON pw.player_id = w.player_id LEFT JOIN players pl ON pl.player_id = l.player_id
        ORDER BY se.slug, t.label, m.slot
        """
    ).fetchall()


def worked_out_podiums(
    cup_rows, top_group_rows, knockout_rows, stage_rows
) -> list[Podium]:
    """Returns every podium place the rows give (each as its loader returns them): a cup's final when it is one
    group, a top group, a knockout, and a season's stages in the order given. Each finished on its last day; a place whose player is unknown is left out."""
    got: list[Podium] = []

    def add(key, places, day, source):
        got.extend(
            Podium(key[0], key[1], place, p, day, source)
            for place, p in places
            if p is not None
        )

    games: defaultdict[tuple[str, str], list[dict]] = defaultdict(list)
    for r in cup_rows:
        games[(r["series"], r["season"])].append(r)
    for key, rows in games.items():
        if len({r["group_id"] for r in rows}) == 1:
            add(
                key,
                group_podium(
                    [seats_of(r) for r in rows],
                    _tiebreaks_of(rows[0]),
                    _ruleset_of(rows[0]),
                ),
                max(r["date"] for r in rows),
                "final",
            )
    tops: defaultdict[tuple[str, str], list[dict]] = defaultdict(list)
    for r in top_group_rows:
        tops[(r["series"], r["season"])].append(r)
    for key, rows in tops.items():
        add(
            key,
            group_podium(
                [seats_of(r) for r in rows],
                _tiebreaks_of(rows[0]),
                _ruleset_of(rows[0]),
            ),
            max(r["date"] for r in rows),
            "top_group",
        )
    seasons: defaultdict[tuple[str, str], list[dict]] = defaultdict(list)
    for r in stage_rows:
        seasons[(r["series"], r["season"])].append(r)
    for key, rows in seasons.items():
        stages: dict[int, list[list[Seat]]] = {}
        for r in rows:
            stages.setdefault(r["stage_id"], []).append(seats_of(r))
        add(
            key,
            stages_podium(
                list(stages.values()),
                rows[0]["missed_round_points"],
                _ruleset_of(rows[0]),
            ),
            max(r["date"] for r in rows),
            "all_stages",
        )
    rounds: defaultdict[tuple[str, str], list[dict]] = defaultdict(list)
    for r in knockout_rows:
        rounds[(r["series"], r["season"])].append(r)
    for key, rows in rounds.items():
        matches = [
            Match(_player(r["winner"], r["winner_id"]), _player(r["loser"], r["loser_id"]), r["third_place"])
            for r in rows
        ]  # fmt: skip
        add(key, knockout_podium(matches), max(r["day"] for r in rows), "knockout")
    return got


def team_podiums(rows: Sequence[dict]) -> list[Podium]:
    """Returns the podium places of each finished edition the rows (team_games') hold, where the ruleset of the
    season its final is in places teams: that season's, both partners at their team's place."""
    editions: defaultdict[str, list[dict]] = defaultdict(list)
    for r in rows:
        if r["finished"]:
            editions[r["edition"]].append(r)
    return [
        Podium(last["series"], last["season"], place, player, last["date"], "teams")
        for played in editions.values()
        if (last := played[-1])["podium"] == "teams"
        for place, team in team_podium([TeamGame(r["stage_id"], r["date"], seats_of(r)) for r in played])
        for player in team
    ]  # fmt: skip


def team_points_podiums(conn: DictConnection) -> list[Podium]:
    """Returns the podium places of each finished season whose ruleset places teams by their points: the players of
    the first teams of its last stage's first table, each at their team's place."""
    seasons = {
        r["tournament_id"]: r
        for r in conn.execute(
            f"""
            SELECT t.tournament_id, se.slug, t.label, (SELECT max(g.date) FROM stages x JOIN groups USING (stage_id)
                JOIN games g USING (group_id) WHERE x.tournament_id = t.tournament_id AND g.state = 'played') AS day
            FROM series se JOIN tournaments t USING (series_id) {_RULESET}
            WHERE r.podium = 'team_points' AND {_FINISHED}
            """
        )
    }
    last: dict[int, Table] = {}
    for table in team_tables(conn):
        held = last.get(table.tournament)
        if table.tournament in seasons and (held is None or held.stage != table.stage):
            last[table.tournament] = table
    return [
        Podium(seasons[t]["slug"], seasons[t]["label"], line.place, player, seasons[t]["day"], "team_points")
        for t, table in last.items()
        for line in table.lines
        if line.place <= 3
        for player, _ in line.players
    ]  # fmt: skip


def _player(name, player_id) -> Player | None:
    """Returns the player, or None for a member without one."""
    return None if player_id is None else Player(name, player_id)


def derive_podiums(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's worked-out podiums but its editions' (tournament_derived_podiums), in one committed transaction. Raises
    RunNotRunning unless the run is running."""
    with conn.transaction():
        require_running(conn, run_id)
        got = (
            worked_out_podiums(
                _finished_cups(conn),
                _finished_top_groups(conn),
                _knockout_rounds(conn),
                _finished_all_stages(conn),
            )
            + team_podiums(team_games(conn))
            + team_points_podiums(conn)
        )
        conn.execute(
            "DELETE FROM tournament_derived_podiums WHERE run_id = %s AND source <> 'edition'", (run_id,)
        )  # fmt: skip
        with conn.cursor() as cur:
            cur.executemany(
                "INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source) "
                "VALUES (%s, %s, %s, %s, %s, %s, %s)",
                [(run_id, p.series, p.season, p.place, p.player.id, p.finished, p.source) for p in got],
            )  # fmt: skip
        conn.execute("ANALYZE tournament_derived_podiums")

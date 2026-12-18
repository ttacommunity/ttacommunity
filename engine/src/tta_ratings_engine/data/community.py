"""The community leaderboard's points for each player in each event, as the organisers score them.

A season's places come from CGE's standings tables (recorded facts), or, for
a league season CGE's tables lack, from the run's own standings. Each place is
worth what the organisers' points table for the season's edition gives
(recorded facts, versioned by edition). How a place maps to a table cell
depends on the tournament: a league's division, a World Championship's last
stage, a cup's round, the Eiffel Tower's floor.
"""

import re
from collections import Counter, defaultdict
from collections.abc import Iterable, Mapping, Sequence
from dataclasses import dataclass, field
from datetime import date
from typing import Any, TypedDict

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import players_of


class CommunitySeasonUndated(Exception):
    """Raised when a season scores in the community leaderboard with neither a quarter nor a game to date it."""


class CommunityCodeMissing(Exception):
    """Raised when a series scores in the community leaderboard without its code in the organisers' sheet."""


ROUNDS = {256: "R256", 128: "R128", 64: "R64", 32: "R32", 16: "QF", 8: "SF", 4: "Final"}
FLOORS = {"The Top", "The Elevator", "2nd Floor", "The Stairs"}

# What each (group, place) of a tournament earns, and every tournament's tables by (tournament, from_edition).
PointsTable = dict[tuple[str, int], int]
PointsTables = Mapping[tuple[str, int], PointsTable]
# A (year, quarter), and an event: a player's points under an event code.
Quarter = tuple[int, int]
Event = tuple[Player, str]
# A season's event points row: run_id, tournament, season, player, points.
EventRow = tuple[int, str, str, Player, int]


class LadderRule(TypedDict):
    """How a ladder's rounds score from an edition on (community_ladders)."""

    ratio: float
    half_steps_from: int | None
    shares: list[float]


# A ladder game: its group and each (player, place). A round: its label, the day it finished, its games (None
# when it cannot be scored) and its year. A ladder: its rules by from_edition, its rounds a year, its rounds.
LadderGame = tuple[str, list[tuple[Player, int]]]
LadderRound = tuple[str, date, list[LadderGame] | None, int]
Ladder = tuple[dict[int, LadderRule], int, list[LadderRound]]


def table_for(points: PointsTables, tournament: str, edition: int) -> PointsTable:
    """Returns a tournament's points table for an edition: the latest from or before it, else the earliest.

    points maps (tournament, from_edition) to {(group, place): points}.
    """
    editions = sorted(e for t, e in points if t == tournament)
    if not editions:
        return {}
    before = [e for e in editions if e <= edition]
    return points[(tournament, before[-1] if before else editions[0])]


def place_points(
    table: PointsTable, group: str | None, place: int, upper: bool = False
) -> int:
    """Returns what a place in a group earns; nothing in a group with no name (an odd cup stage).

    A player leaving from an Upper group takes the group's "0" row where it
    has one; a place the table does not list takes the next place it does.
    """
    if group is None:
        return 0
    listed = sorted(p for g, p in table if g == group)
    if upper and 0 in listed:
        return table[(group, 0)]
    nxt = next((p for p in listed if p >= place and p > 0), None)
    return 0 if nxt is None else table[(group, nxt)]


def division(group: str) -> str:
    """Returns a league group's division: its name without a group number ("Bronze 12" is Bronze)."""
    return re.sub(r"\s+\d+$", "", group)


def round_name(players: int) -> str | None:
    """Returns a cup round's name by how many players its stage holds, or None for an odd stage."""
    return ROUNDS.get(players)


def wimbledon_round(stage: int, stages: Iterable[int]) -> str:
    """Returns a Wimbledon stage's round: the last is the Final, the one before the SF, the rest R and their number."""
    last = sorted(stages)
    if stage == last[-1]:
        return "Final"
    if stage == last[-2]:
        return "SF"
    return f"R{stage}"


def eiffel_floor(group: str) -> str:
    """Returns an Eiffel Tower group's floor in the points table: its own name, or Other for the lower floors."""
    return group if group in FLOORS else "Other"


# The organisers' sheet editions, as ours: its "2026" is the rolling year to 2026 Q2, Race 26 is 2026.
SHEET_EDITIONS = {
    "2024": "2024",
    "2025": "2025",
    "2026": "rolling 2026 Q2",
    "race26": "2026",
}


def event_code(code: str, season: str) -> str:
    """Returns the organisers' code for a season from its series' code: ic_{} gives ic_30, wrld stays wrld."""
    return code.format(int(season)) if "{" in code else code


def code_of(codes: Mapping[str, str], slug: str) -> str:
    """Returns slug's code from series_codes, or raises CommunityCodeMissing naming it."""
    if slug not in codes:
        raise CommunityCodeMissing(
            f"{slug} scores in the community leaderboard but has no community code"
        )
    return codes[slug]


def series_codes(conn: DictConnection) -> dict[str, str]:
    """Returns each series' code in the organisers' sheet, by slug, for those that have one."""
    return {
        r["slug"]: r["community_code"]
        for r in conn.execute(
            "SELECT slug, community_code FROM series WHERE community_code IS NOT NULL"
        )
    }


def editions(first: Quarter, latest: date) -> dict[str, set[Quarter]]:
    """Returns {edition: set of (year, quarter)}: every calendar year from the first event's to the latest
    game's, and the four quarters to each quarter that is over, from the first event's quarter on."""
    got = {
        str(y): {(y, q) for q in (1, 2, 3, 4)} for y in range(first[0], latest.year + 1)
    }
    quarter = (first[0], first[1])
    current = (latest.year, (latest.month - 1) // 3 + 1)
    while quarter < current:
        y, q = quarter
        got[f"rolling {y} Q{q}"] = {
            (y - (q - i <= 0), (q - i - 1) % 4 + 1) for i in range(4)
        }
        quarter = (y + q // 4, q % 4 + 1)
    return got


def best_eight(events: Mapping[str, float]) -> tuple[float, int]:
    """Returns a player's total, their eight best events' points, and how many events scored."""
    scores = sorted(events.values(), reverse=True)
    return sum(scores[:8]), sum(1 for x in scores if x > 0)


# The organisers' sheet columns, left to right: of equal points, the event
# further left counts (its highlight rule, RANK plus COUNTIF to the left).
COLUMNS = [
    "wrld",
    "ic",
    "im",
    "rl",
    "wmbl",
    "aus",
    "surv",
    "snail",
    "sl",
    "ml",
    "eif",
    "qd",
    "ldrb",
]


def sheet_column(code: str) -> tuple[int, int, str]:
    """Returns where an event's column sits in the organisers' sheet: kind, then season."""
    kind, _, season = code.partition("_")
    place = COLUMNS.index(kind) if kind in COLUMNS else len(COLUMNS)
    return (place, int(season) if season.isdigit() else 0, code)


def counted(events: Mapping[str, float]) -> set[str]:
    """Returns the codes of a player's eight best events, ties going to the sheet's earlier column."""
    return set(sorted(events, key=lambda c: (-events[c], sheet_column(c)))[:8])


def ranked(totals: Mapping[Player, float]) -> list[tuple[int, Player]]:
    """Returns [(rank, player)] by total, highest first; equal totals share a rank."""
    order = sorted(totals, key=lambda p: (-totals[p], p.name.lower()))
    got: list[tuple[int, Player]] = []
    for i, p in enumerate(order, start=1):
        got.append((got[-1][0] if got and totals[p] == totals[got[-1][1]] else i, p))
    return got


def rungs(groups: Sequence[str]) -> dict[str, int]:
    """Returns {group: rung}: the top tier (a group without a number) first, then element numbers from the highest.

    Every group of one element shares its rung.
    """
    numbers = {g: re.match(r"-?\d+", g) for g in groups}
    numbered = {g: int(m.group(0)) for g, m in numbers.items() if m}
    top = [g for g in groups if g not in numbered]
    order = sorted(set(numbered.values()), reverse=True)
    got = {g: 1 for g in top}
    for g, n in numbered.items():
        got[g] = (1 if top else 0) + order.index(n) + 1
    return got


def rung_value(rung: int, rule: LadderRule) -> float:
    """Returns what a rung's winner earns before rounding: 1000 × ratio^steps, half a step a rung after half_steps_from."""
    half = rule["half_steps_from"]
    steps = rung - 1 if not half or rung <= half else half - 1 + (rung - half) / 2
    return 1000 * rule["ratio"] ** steps


def round_points(games: Sequence[LadderGame], rule: LadderRule) -> dict[Player, int]:
    """Returns {player: points} for one ladder round: games are (group, [(player, place)]).

    Each place earns its share of the rung's value, rounded; tied players average their places' unrounded shares.
    """
    rung = rungs([g for g, _ in games])
    shares = rule["shares"]
    got: dict[Player, int] = {}
    for group, seats in games:
        value = rung_value(rung[group], rule)
        for player, place in seats:
            better = sum(1 for _, o in seats if o < place)
            tied = sum(1 for _, o in seats if o == place)
            share = (
                sum(
                    shares[p] if p < len(shares) else 0
                    for p in range(better, better + tied)
                )
                / tied
            )
            got[player] = got.get(player, 0) + round(value * share)
    return got


def scored(
    kind: str, lines: Sequence[dict[str, Any]], table: PointsTable
) -> dict[Player, int]:
    """Returns {player: points} for one season's lines (stage, group, place, player, and points for floors), by its
    kind, from table's points by (group, place)."""
    if kind == "league":
        return {
            ln["player"]: place_points(table, division(ln["group"]), ln["place"])
            for ln in lines
        }
    last: dict[Player, dict[str, Any]] = {}
    for ln in sorted(lines, key=lambda ln: ln["stage"]):
        last[ln["player"]] = ln
    if kind == "worlds":
        return {
            n: place_points(
                table, f"Stage {ln['stage']}", ln["place"], upper="Upper" in ln["group"]
            )
            for n, ln in last.items()
        }
    if kind == "rounds":
        players: Counter[int] = Counter()
        for ln in lines:
            players[ln["stage"]] += 1
        return {
            n: place_points(table, round_name(players[ln["stage"]]), ln["place"])
            for n, ln in last.items()
        }
    if kind == "knockout":
        stages = {ln["stage"] for ln in lines}
        return {
            n: place_points(table, wimbledon_round(ln["stage"], stages), ln["place"])
            for n, ln in last.items()
        }
    if kind == "floors":
        # Timeouts cost Eiffel Tower points; a player not above 0 takes the table's "<0" row: nothing.
        return {
            n: place_points(table, eiffel_floor(ln["group"]), ln["place"])
            if ln["points"] > 0
            else 0
            for n, ln in last.items()
        }
    raise ValueError(f"unknown kind {kind!r}")


@dataclass
class Facts:
    """Everything derive_community reads: the organisers' points tables by (tournament, edition); each season that
    counts, with its lines (CGE's standings, else the run's own); each series' sheet code; the latest played game's
    date; each season's recorded quarter and its last game's date; the ladders' rules and rounds (_ladder_rounds);
    and the organisers' sheet points by edition."""

    points: PointsTables = field(default_factory=dict)
    seasons: list[dict[str, Any]] = field(default_factory=list)
    codes: dict[str, str] = field(default_factory=dict)
    latest: date | None = None
    quarters: dict[tuple[str, str], Quarter] = field(default_factory=dict)
    finished: dict[tuple[str, str], date] = field(default_factory=dict)
    ladders: dict[str, Ladder] = field(default_factory=dict)
    sheet: dict[str, dict[Event, float]] = field(default_factory=dict)


def _load_facts(conn: DictConnection, run_id: int) -> Facts:
    """Reads everything derive_community reads (Facts); run_id's own standings stand in for a league season CGE's
    tables lack."""
    points: defaultdict[tuple[str, int], PointsTable] = defaultdict(dict)
    for r in conn.execute(
        "SELECT tournament, from_edition, group_name, place, points FROM community_points"
    ):
        points[(r["tournament"], r["from_edition"])][(r["group_name"], r["place"])] = r[
            "points"
        ]
    # A CGE account's player is the one most of its seats are, else the one it is linked to.
    player_of = {
        r["cge_user"]: Player(r["name"], r["player_id"])
        for r in conn.execute(
            "SELECT DISTINCT ON (s.cge_user) s.cge_user, s.player_id, p.name FROM seats s "
            "JOIN players p USING (player_id) WHERE s.cge_user IS NOT NULL "
            "GROUP BY s.cge_user, s.player_id, p.name ORDER BY s.cge_user, count(*) DESC, p.name"
        )
    }
    seasons = conn.execute(
        # A series' community_scoring says how its places score; a cup is one CGE tournament a season, the
        # others hold every season in one.
        """SELECT t.slug, t.community_scoring AS scoring, t.kind = 'cup' AS cup, s.label, s.tournament_id AS season_id, q.year,
                  (SELECT extract(year FROM max(m.date))::int FROM game_lines m
                   WHERE m.tournament_id = s.tournament_id) AS finished
           FROM tournaments s JOIN series t USING (series_id)
           LEFT JOIN community_quarters q ON q.tournament = t.slug AND q.season = s.label
           WHERE t.in_community_leaderboard AND s.in_community AND t.community_scoring IS NOT NULL"""
    ).fetchall()
    for s in seasons:
        s["lines"] = [
            {"stage": r["cge_season"], "group": r["group_name"], "place": r["place"] or r["row_number"],
             "player": player_of.get(r["cge_user"], Player(r["name"], r["player_id"])), "points": r["points"]}
            for r in conn.execute(
                # A cup's season is every stage of its CGE tournament; the others', their linked stages. A stage with
                # standings from CGE's API takes those; one without, the scraped table's.
                """WITH ours AS (
                     SELECT y.stage_id, y.cge_tournament, y.cge_stage_number FROM stages y WHERE EXISTS (
                       SELECT 1 FROM stages x WHERE x.tournament_id = %(season)s
                       AND x.cge_tournament = y.cge_tournament AND (%(cup)s OR x.stage_id = y.stage_id)))
                   SELECT o.cge_stage_number AS cge_season, a.group_name, a.position AS place, a.position AS row_number,
                          NULL::int AS cge_user, a.player_id, p.name, a.points
                   FROM stage_standings a JOIN ours o USING (stage_id) JOIN players p USING (player_id)
                   WHERE a.games > 0
                   UNION ALL
                   SELECT c.cge_season, c.group_name, c.place, c.row_number, c.cge_user, a.player_id, p.name, c.points
                   FROM cge_standings c JOIN player_accounts a USING (cge_user) JOIN players p ON p.player_id = a.player_id
                   WHERE c.games > 0 AND EXISTS (
                     SELECT 1 FROM stages x WHERE x.tournament_id = %(season)s
                     AND x.cge_tournament = c.cge_tournament AND (%(cup)s OR x.cge_stage_number = c.cge_season))
                   AND NOT EXISTS (
                     SELECT 1 FROM stage_standings a JOIN ours o USING (stage_id)
                     WHERE o.cge_tournament = c.cge_tournament AND o.cge_stage_number = c.cge_season)""",
                {"season": s["season_id"], "cup": s["cup"]},
            )
        ]  # fmt: skip
        if not s["lines"] and s["scoring"] == "league" and s["label"].isdigit():
            s["lines"] = [
                {"stage": 0, "group": r["division"], "place": r["place"], "player": Player(r["name"], r["player_id"])}
                for r in conn.execute(
                    "SELECT t.division, t.place, t.player_id, p.name FROM tournament_standings t "
                    "JOIN players p USING (player_id) WHERE t.run_id = %s AND t.series = %s AND t.season = %s",
                    (run_id, s["slug"], int(s["label"])),
                )
            ]  # fmt: skip
    played = conn.execute(
        "SELECT max(date) AS d FROM games WHERE state = 'played'"
    ).fetchall()
    latest = played[0]["d"]
    quarters = {
        (r["tournament"], r["season"]): (r["year"], r["quarter"])
        for r in conn.execute(
            "SELECT tournament, season, year, quarter FROM community_quarters"
        )
    }
    finished = {
        (r["slug"], r["label"]): r["last"]
        for r in conn.execute(
            "SELECT t.slug, s.label, max(m.date) AS last FROM game_lines m "
            "JOIN tournaments s ON s.tournament_id = m.tournament_id JOIN series t ON t.series_id = m.series_id GROUP BY 1, 2"
        )
    }
    return Facts(
        points, seasons, series_codes(conn), latest, quarters, finished,
        _ladder_rounds(conn), _sheet_scores(conn),
    )  # fmt: skip


def community_points(
    facts: Facts, run_id: int
) -> tuple[list[EventRow], list[tuple], list[tuple]]:
    """Returns the rows the facts give run_id: each season's event points, then each edition's points (each
    player's events in it, their best eight counted) and its ranking. Reads nothing else.

    An event the engine does not compute takes the organisers' sheet points, in the editions the sheet has. Raises
    CommunitySeasonUndated for a season with nothing to date it by, and CommunityCodeMissing for a series without
    its sheet code.
    """
    rows: list[EventRow] = []
    for s in facts.seasons:
        if not s["lines"]:
            continue
        edition = s["year"] or s["finished"]
        if edition is None:
            raise CommunitySeasonUndated(
                f"{s['slug']} season {s['label']} has CGE standings but no quarter and no games"
            )
        table = table_for(facts.points, s["slug"], edition)
        for player, pts in scored(s["scoring"], s["lines"], table).items():
            rows.append((run_id, s["slug"], s["label"], player, pts))
    events = _quarter_events(rows, facts.codes, facts.quarters, facts.finished)
    firsts = list(events) + [
        (d.year, (d.month - 1) // 3 + 1)
        for _, _, rounds in facts.ladders.values()
        for _, d, _, _ in rounds
    ]
    point_rows: list[tuple] = []
    rank_rows: list[tuple] = []
    if not firsts or facts.latest is None:
        return rows, point_rows, rank_rows
    for edition, in_it in editions(min(firsts), facts.latest).items():
        p_rows, r_rows = _edition_rows(
            run_id, edition, in_it, events, facts.ladders, facts.points, facts.codes, facts.sheet
        )  # fmt: skip
        point_rows += p_rows
        rank_rows += r_rows
    return rows, point_rows, rank_rows


def derive_community(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's community event points, for every season of a tournament in the leaderboard, and its
    editions' points and rankings.

    In one committed transaction. Raises RunNotRunning unless the run is running, CommunitySeasonUndated for a
    season with nothing to date it by, and CommunityCodeMissing for a series without its sheet code.
    """
    with conn.transaction():
        require_running(conn, run_id)
        rows, point_rows, rank_rows = community_points(
            _load_facts(conn, run_id), run_id
        )
        conn.execute(
            "DELETE FROM community_edition_points WHERE run_id = %s", (run_id,)
        )
        conn.execute("DELETE FROM community_rankings WHERE run_id = %s", (run_id,))
        conn.execute("DELETE FROM community_event_points WHERE run_id = %s", (run_id,))
        with conn.cursor() as cur:
            cur.executemany(
                "INSERT INTO community_edition_points (run_id, edition, player_id, event, points, source, counted) "
                "VALUES (%s, %s, %s, %s, %s, %s, %s)",
                [(*r[:2], r[2].id, *r[3:]) for r in point_rows],
            )
            cur.executemany(
                "INSERT INTO community_rankings (run_id, edition, rank, player_id, points, events) "
                "VALUES (%s, %s, %s, %s, %s, %s)",
                [(*r[:3], r[3].id, *r[4:]) for r in rank_rows],
            )
            cur.executemany(
                "INSERT INTO community_event_points (run_id, tournament, season, player_id, points) "
                "VALUES (%s, %s, %s, %s, %s)",
                [(*r[:3], r[3].id, r[4]) for r in rows],
            )


def _quarter_events(
    rows: Iterable[EventRow],
    codes: Mapping[str, str],
    quarters: Mapping[tuple[str, str], Quarter],
    finished: Mapping[tuple[str, str], date],
) -> dict[Quarter, dict[Event, int]]:
    """Returns each quarter's event points, {(year, quarter): {(player, event code): points}}, from the seasons'
    event point rows, their recorded quarters and their last games' dates.

    A season counts in its recorded quarter, else the one it finished in.
    """
    events: defaultdict[Quarter, dict[Event, int]] = defaultdict(dict)
    # Each event's season: its finish and label.
    chosen: defaultdict[Quarter, dict[Event, tuple[date, str]]] = defaultdict(dict)
    for _, slug, season, player, pts in rows:
        q = quarters.get((slug, season))
        if q is None and finished.get((slug, season)):
            d = finished[(slug, season)]
            q = (d.year, (d.month - 1) // 3 + 1)
        if q is None:
            continue
        # Two counting seasons giving one event in a quarter: the later finished, then the later label, counts;
        # never whichever row came last. A season that should not count is switched off in admin.
        key = (player, event_code(code_of(codes, slug), season))
        rank = (finished.get((slug, season)) or date.min, season)
        if key not in chosen[q] or rank > chosen[q][key]:
            chosen[q][key], events[q][key] = rank, pts
    return events


def _sheet_scores(conn: DictConnection) -> dict[str, dict[Event, float]]:
    """Returns the organisers' sheet points by edition, {edition: {(player, event code): score}}."""
    sheet: defaultdict[str, dict[Event, float]] = defaultdict(dict)
    for r in conn.execute(
        "SELECT c.edition, c.player_id, p.name, c.event, c.score FROM community_scores c JOIN players p USING (player_id)"
    ):
        if r["edition"] in SHEET_EDITIONS:
            player = Player(r["name"], r["player_id"])
            sheet[SHEET_EDITIONS[r["edition"]]][(player, r["event"])] = r["score"]
    return sheet


def _edition_rows(
    run_id: int,
    edition: str,
    in_it: set[Quarter],
    events: Mapping[Quarter, dict[Event, int]],
    ladders: Mapping[str, Ladder],
    points: PointsTables,
    codes: Mapping[str, str],
    sheet: Mapping[str, dict[Event, float]],
) -> tuple[list[tuple], list[tuple]]:
    """Returns one edition's event point rows and ranking rows; in_it are its quarters."""
    point_rows: list[tuple] = []
    scored: defaultdict[Player, dict[str, float]] = defaultdict(dict)
    sources: dict[Event, str] = {}
    pts: float
    for q in in_it:
        for (player, code), pts in events.get(q, {}).items():
            scored[player][code] = pts
            sources[(player, code)] = "computed"
    for (player, code), pts in _ladder_points(
        ladders, edition, in_it, points, codes
    ).items():
        scored[player][code] = pts
        sources[(player, code)] = "computed"
    computed = {code for _, code in sources}
    for (player, code), pts in sheet.get(edition, {}).items():
        if code not in computed:
            scored[player][code] = pts
            sources[(player, code)] = "sheet"
    totals: dict[Player, float] = {}
    counts: dict[Player, int] = {}
    for player, evs in scored.items():
        totals[player], counts[player] = best_eight(evs)
        best = counted(evs)
        for code, pts in evs.items():
            point_rows.append(
                (
                    run_id,
                    edition,
                    player,
                    code,
                    pts,
                    sources[(player, code)],
                    code in best,
                )
            )
    rank_rows = [
        (run_id, edition, rank, p, totals[p], counts[p]) for rank, p in ranked(totals)
    ]
    return point_rows, rank_rows


def _ladder_rounds(conn: DictConnection) -> dict[str, Ladder]:
    """Returns each ladder's rules, rounds a year and rounds (Ladder), by slug.

    A round's year is the one the organisers recorded for it (community_quarters), else the year it finished.

    A round finished on its last game's CGE finish date, else its match file date.
    games are (group, [(player, score)]) of the round's played games, or None
    when any lacks a group name, so the round cannot be scored.
    """
    rules: defaultdict[str, dict[int, LadderRule]] = defaultdict(dict)
    for r in conn.execute(
        "SELECT tournament, from_edition, ratio, half_steps_from, shares FROM community_ladders"
    ):
        rules[r["tournament"]][r["from_edition"]] = {
            "ratio": r["ratio"],
            "half_steps_from": r["half_steps_from"],
            "shares": r["shares"],
        }
    sizes = {
        r["tournament"]: r["rounds"]
        for r in conn.execute(
            "SELECT DISTINCT ON (tournament) tournament, rounds FROM community_ladders ORDER BY tournament, from_edition DESC"
        )
    }
    got: dict[str, Ladder] = {}
    for slug in rules:
        years = {
            r["season"]: r["year"]
            for r in conn.execute(
                "SELECT season, year FROM community_quarters WHERE tournament = %s",
                (slug,),
            )
        }
        rounds: defaultdict[str, list[LadderGame]] = defaultdict(list)
        finished: dict[str, date] = {}
        for r in conn.execute(
            """SELECT s.label, coalesce(m.cge_finished, m.date) AS date, m.group_name AS group_label, m.players,
                      m.player_ids, m.places
               FROM game_lines m JOIN tournaments s ON s.tournament_id = m.tournament_id
               JOIN series t ON t.series_id = m.series_id
               WHERE t.slug = %s AND t.in_community_leaderboard AND s.in_community AND m.state = 'played'""",
            (slug,),
        ):
            seats = list(zip(players_of(r), r["places"], strict=True))
            rounds[r["label"]].append((r["group_label"], seats))
            finished[r["label"]] = max(finished.get(r["label"], r["date"]), r["date"])
        got[slug] = (
            rules[slug],
            sizes[slug],
            [
                (
                    label,
                    finished[label],
                    None if any(g == "" for g, _ in games) else games,
                    years.get(label, finished[label].year),
                )
                for label, games in sorted(
                    rounds.items(), key=lambda kv: finished[kv[0]]
                )
            ],
        )
    return got


def _ladder_points(
    ladders: Mapping[str, Ladder],
    edition: str,
    quarters: set[Quarter],
    points: PointsTables,
    codes: Mapping[str, str],
) -> dict[Event, int]:
    """Returns {(player, code): points} for each ladder an edition can score, code being its series' (codes).

    A calendar year sums its rounds (by their year); a rolling year the latest
    rounds finished by its end. The totals are ranked (equal totals share a
    rank) into the ladder's leaderboard table. A ladder with a round in the
    window that cannot be scored, or an edition before its first rule, is left
    out, for the sheet's points to stand.
    """
    last = max(quarters)
    end = date(
        last[0] + last[1] // 4, last[1] % 4 * 3 + 1, 1
    )  # the day after the edition
    got: dict[Event, int] = {}
    for slug, (rules, size, rounds) in ladders.items():
        done = [r for r in rounds if r[1] < end]
        window = (
            [r for r in done if r[3] == last[0]] if edition.isdigit() else done[-size:]
        )
        scorable = [games for _, _, games, _ in window if games is not None]
        if not window or len(scorable) < len(window):
            continue
        year = last[0]
        known = [e for e in rules if e <= year]
        if not known:
            continue  # scored by a rule not recorded: the sheet's points stand
        rule = rules[max(known)]
        totals: Counter[Player] = Counter()
        for games in scorable:
            totals.update(round_points(games, rule))
        table = table_for(points, slug, year)
        for rank, player in ranked({n: t for n, t in totals.items() if t > 0}):
            got[(player, code_of(codes, slug))] = table.get(("leaderboard", rank), 0)
    return got

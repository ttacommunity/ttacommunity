"""Tournament results for a run: each game's series, season and division, group
standings, each series' top-division trophyboard and its seasonal records.

Ported from upstream's hall_of_fame.py and parse_tournaments.py, reading the
database instead of spreadsheets and code: what a match name does not say
comes from recorded facts (divisions, official placements, season corrections).
"""

import itertools
import re
from collections import defaultdict
from collections.abc import Callable, Sequence
from dataclasses import dataclass, field, replace
from typing import Any, NamedTuple

from tta_ratings_engine.data.achievements import player_achievements, player_records
from tta_ratings_engine.data.db import DictConnection, one_row, require_running
from tta_ratings_engine.data.match_order import match_order
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import (
    SEAT_COLUMNS,
    Seat,
    by_place,
    players_of,
    seats_of,
)
from tta_ratings_engine.data.series_pages import (
    circuit_figures,
    cup_podiums,
    grand_slams_board,
    ladders_board,
    legends,
    tournaments_in,
    worlds_board,
)

# A share of the winner's score counts at least this much (the rulebooks'
# relative performance score).
PERFORMANCE_FLOOR = 0.5

# Upstream's Royal League trophyboard points for a gold, silver and bronze.
MEDAL_POINTS = (10.0, 5.0, 2.0)

RL_DIVISIONS = (
    "Emperor", "King", "Prince", "Duke", "Marquess", "Count", "Viscount", "Baron", "Knight",
)  # fmt: skip


class Parsed(NamedTuple):
    """What a match name says: its season, division and group, and if it is a tiebreak game."""

    season: int
    division: str | None
    group: str | None
    tiebreak: bool = False


def _strip_game(name: str) -> str:
    """Returns a match name without its trailing game number, as upstream's normalize_campaign."""
    s = re.sub(r"[\s\-_]+game\s*\d+.*$", "", name.strip(), flags=re.IGNORECASE)
    s = re.sub(r"[\s\-_]+g\d+.*$", "", s, flags=re.IGNORECASE)
    return s.strip(" -_")


def _league(prefix: str) -> Callable[[str], Parsed | None]:
    """Returns a parser for "<prefix> S<season> - <Division> <n>" names."""

    def parse(name: str) -> Parsed | None:
        m = re.match(
            prefix + r"\s+S(\d+)(?:\s*-\s*(.*))?", _strip_game(name), re.IGNORECASE
        )
        if not m:
            return None
        group = (m.group(2) or "").strip() or None
        division = re.sub(r"\s+\d+$", "", group) if group else None
        return Parsed(int(m.group(1)), division, group)

    return parse


parse_international = _league("International")
parse_international.__doc__ = (
    "Returns what an International game's name says, or None for another series."
)
parse_intermezzo = _league("Intermezzo")
parse_intermezzo.__doc__ = (
    "Returns what an Intermezzo game's name says, or None for another series."
)


def parse_royal_league(name: str) -> Parsed | None:
    """Returns what a Royal League game's name says, or None for another series.

    Regular games are "RL_s09 - Marquess 3"; tiebreak games are "RL_tb_03",
    "RL_tb_s06", "RL_2w_tb_s02" or "RL_3w_tb_s02", their division the first
    Royal League division their name mentions.
    """
    s = _strip_game(name)
    m = re.match(r"RL_(?:\dw_)?tb_s?0*(\d+)(?:\s*-?\s*(.*))?$", s)
    if m:
        rest = (m.group(2) or "").strip() or None
        division = next((d for d in RL_DIVISIONS if rest and d in rest.split()), None)
        return Parsed(int(m.group(1)), division, rest if division else None, True)
    m = re.match(r"RL_s0*(\d+)(?:\s*-\s*(.*))?$", s)
    if not m:
        return None
    group = (m.group(2) or "").strip() or None
    division = next(
        (d for d in RL_DIVISIONS if group and re.search(rf"\b{d}\b", group)),
        re.sub(r"\s+\d+$", "", group) if group else None,
    )
    return Parsed(int(m.group(1)), division, group)


def _like(name: str, *words: str) -> bool:
    """Reports whether name contains any of words, ignoring case, as SQLite's LIKE."""
    return any(w.lower() in name.lower() for w in words)


def parse_worlds(name: str) -> Parsed | None:
    """Returns a World Championship game's edition number ("Worlds 2025", "Worlds 2", "World Championship 2026"),
    or None.

    Its stages are not divisions, so division and group are None.
    """
    if not _like(name, "World"):
        return None
    m = re.search(r"World(?:s|\s+Championship)?\s*(\d+)", name, re.IGNORECASE)
    return Parsed(int(m.group(1)) if m else 0, None, None)


class SeriesRulesMissing(Exception):
    """Raised when a series the engine derives has no tournament settings, scoring or top divisions."""


@dataclass(frozen=True)
class Series:
    """How one series is named, scored, ranked and shown, as upstream does it.

    points (by player count), top_divisions, podium (where its podium comes from: podium_sources gives the
    choices), division_tiers (each division's title tier, 1 the highest), super_gm (whether a top-division win makes
    a Super GM) and record_min_games (the fewest games for a season record) come from the tournament settings,
    through series_rules.
    """

    parse: Callable[[str], Parsed | None]
    duel: bool
    in_records: Callable[[str], bool] | None = None
    season_records: bool = True
    points: dict[int, list[float]] = field(default_factory=dict)
    top_divisions: frozenset[str] = frozenset()
    podium: str = ""
    division_tiers: dict[str, int] = field(default_factory=dict)
    super_gm: bool = False
    record_min_games: int = 0
    # Where a podium can come from: its top divisions' standings, its final stage's games, recorded placements.
    podium_sources: frozenset[str] = frozenset({"top_divisions", "recorded", "none"})


SERIES = {
    "international": Series(
        parse=parse_international,
        duel=False,
    ),
    "intermezzo": Series(
        parse=parse_intermezzo,
        duel=False,
    ),
    "royal_league": Series(
        parse=parse_royal_league,
        duel=True,
    ),
    # Its board comes from recorded placements (series_pages.worlds_board);
    # only its best games are listed.
    "worlds": Series(
        parse=parse_worlds,
        duel=False,
        in_records=lambda n: _like(n, "Stage 4", "Final", "Upper", "Lower"),
        season_records=False,
        podium_sources=frozenset({"final_stage", "recorded", "none"}),
    ),
}


def series_rules(conn) -> tuple[dict[str, Series], Series]:
    """Returns each series holding one of SERIES' rule sets (its results_rules), by slug, with its points, top
    divisions, podium source and league rules from its tournament settings, and the World Championship final's rules.

    The World Championship's points score only its final: its other stages have no standings. Raises
    SeriesRulesMissing when a rule set has no series, a league no points, top divisions or division tiers, the final
    no points, or a series no podium source its rules can give.
    """
    return rules_from(
        conn.execute(
            "SELECT se.slug, se.results_rules, se.top_divisions, r.podium, se.divisions, se.division_tiers, "
            "se.super_gm, se.record_min_games, "
            "coalesce(s.points_2p, '{}') AS points_2p, coalesce(s.points_3p, '{}') AS points_3p, "
            "coalesce(s.points_4p, '{}') AS points_4p "
            "FROM series se LEFT JOIN settings s ON s.series_id = se.series_id "
            "LEFT JOIN rulesets r USING (ruleset_id) WHERE se.results_rules IS NOT NULL"
        ).fetchall()
    )


def rules_from(settings: list[dict]) -> tuple[dict[str, Series], Series]:
    """Returns series_rules' answer from the series' settings, a row each as series_rules reads them. Raises
    SeriesRulesMissing as it does."""
    rows = {r["results_rules"]: r for r in settings}
    rules: dict[str, Series] = {}
    final = None
    for name, base in SERIES.items():
        r = rows.get(name)
        if r is None:
            raise SeriesRulesMissing(f"no series holds the {name} rules")
        slug = r["slug"]
        points = {n: list(r[f"points_{n}p"]) for n in (2, 3, 4) if r[f"points_{n}p"]}
        top = frozenset(r["top_divisions"])
        if not points:
            raise SeriesRulesMissing(f"{slug} has no points per place")
        podium = r["podium"]
        if podium not in base.podium_sources:
            raise SeriesRulesMissing(
                f"{slug}'s ruleset takes its podium from {podium!r}, not one of {sorted(base.podium_sources)}"
            )
        if name == "worlds":
            rules[slug], final = (
                replace(base, top_divisions=top, podium=podium),
                replace(base, points=points, podium=podium),
            )
            continue
        if not top:
            raise SeriesRulesMissing(f"{slug} has no top divisions")
        if not r["divisions"]:
            raise SeriesRulesMissing(f"{slug} has no division tiers")
        rules[slug] = replace(base, points=points, top_divisions=top, podium=podium,
                              division_tiers=dict(zip(r["divisions"], r["division_tiers"], strict=True)),
                              super_gm=r["super_gm"], record_min_games=r["record_min_games"])  # fmt: skip
    if final is None:
        raise SeriesRulesMissing("no series holds the worlds rules")
    return rules, final


def holder(conn: DictConnection, name: str) -> str:
    """Returns the slug of the series holding the rule set name. Raises LookupError if none does."""
    slug: str = one_row(
        conn, "SELECT slug FROM series WHERE results_rules = %s", (name,)
    )["slug"]
    return slug


def _final_rows(conn) -> dict[int, list[dict]]:
    """Returns the played games of each World Championship's finished final, by season, in the order played.

    The final is a season's last stage, when its games are one group. It is finished when CGE has finished the
    tournament, or, where CGE's number of stages says the stage is the last, the stage or every group of it.
    """
    rows = conn.execute(
        f"""
        SELECT se.label::int AS season, m.group_name AS group_label, m.date, {SEAT_COLUMNS}
        FROM series t
        JOIN tournaments se ON se.series_id = t.series_id
        JOIN stages st ON st.tournament_id = se.tournament_id
        JOIN cge_tournaments c ON c.cge_tournament = st.cge_tournament
        JOIN game_lines m ON m.stage_id = st.stage_id
        WHERE t.results_rules = 'worlds' AND se.label ~ '^[0-9]+$'
          AND (c.status = 'finished' OR c.finished IS NOT NULL
               OR (st.cge_stage_number = c.stages_total
                   AND (st.cge_finished_at IS NOT NULL OR NOT EXISTS (
                        SELECT FROM groups g WHERE g.stage_id = st.stage_id AND g.cge_state IS DISTINCT FROM 'finished'))))
          AND coalesce(m.state, 'played') = 'played'
          AND st.cge_stage_number = (SELECT max(s2.cge_stage_number) FROM stages s2 WHERE s2.tournament_id = se.tournament_id)
        ORDER BY m.date, m.game_id
        """
    ).fetchall()
    games, groups = defaultdict(list), defaultdict(set)
    for r in rows:
        games[r["season"]].append(r)
        groups[r["season"]].add(r["group_label"] or "")
    return {season: g for season, g in games.items() if len(groups[season]) == 1}


def worlds_finals(conn) -> dict[int, list[list[Seat]]]:
    """Returns each World Championship's finished final (see _final_rows), as its games' seats, by season."""
    return {season: [seats_of(r) for r in rows] for season, rows in _final_rows(conn).items()}  # fmt: skip


def worlds_final_days(conn) -> dict[int, str]:
    """Returns the day each World Championship's finished final (see _final_rows) ended, by season."""
    return {season: max(r["date"] for r in rows).isoformat() for season, rows in _final_rows(conn).items()}  # fmt: skip


def final_podium(games, final: Series):
    """Returns a final's standings under final's rules, or None when they cannot split a tie for a podium place."""
    start = 1
    for place in _league_order(_tally(games)):
        if len(place) > 1 and start <= 3:
            return None
        start += len(place)
    return rank_group(games, final)


def _tally(games):
    """Returns each player's points, games, placings, places above each other player and performance.

    games are each game's seats; points are the seats' game points (a timed-out seat's are its penalty).
    """
    t: dict[str, Any] = {
        "points": defaultdict(float),
        "games": defaultdict(int),
        "placings": defaultdict(lambda: [0, 0, 0, 0]),
        "above": defaultdict(lambda: defaultdict(int)),
        "performance": defaultdict(float),
    }
    for seats in games:
        best = max(s.culture for s in seats)
        for s in seats:
            p = s.player
            t["points"][p] += s.points or 0.0
            t["games"][p] += 1
            t["placings"][p][s.place - 1] += 1
            share = s.culture / best if best > 0 else 0.0
            t["performance"][p] += (
                1.0 if s.place == 1 else max(PERFORMANCE_FLOOR, share)
            )
            for o in seats:
                if s.place < o.place:
                    t["above"][p][o.player] += 1
    return t


def _league_order(t):
    """Returns a league group's places, each its players: by points, then a two-way tie by head-to-head, then
    performance. Players level on all of them share a place, in name order.

    The rulebooks' extra games and previous-season rule are not applied.
    """
    points, above, performance = t["points"], t["above"], t["performance"]
    places = []
    for pts in sorted(set(points.values()), reverse=True):
        tied = sorted(
            (p for p in points if points[p] == pts), key=lambda p: (-performance[p], p)
        )
        if len(tied) == 2 and above[tied[0]][tied[1]] != above[tied[1]][tied[0]]:
            a, b = tied
            places += [[a], [b]] if above[a][b] > above[b][a] else [[b], [a]]
            continue
        for _, level in itertools.groupby(tied, key=lambda p: performance[p]):
            places.append(list(level))
    return places


def _by_points(players, points) -> list[list[Player]]:
    """Returns players grouped into places by points, best first, each place in name order."""
    ordered = sorted(sorted(players), key=lambda p: -points[p])
    return [
        list(level) for _, level in itertools.groupby(ordered, key=lambda p: points[p])
    ]


def _points_among(games, among) -> dict[Player, float]:
    """Returns each of among's game points from the games played only among them."""
    points = dict.fromkeys(among, 0.0)
    for seats in games:
        if all(s.player in among for s in seats):
            for s in seats:
                points[s.player] += s.points or 0.0
    return points


def _duel_order(t, games, playoffs, consulted=None):
    """Returns a Royal League group's places, each its players, by the league's rule: points, then the points from
    the games among the tied players, again for each smaller set still tied, then their playoff games. Players still
    level share a place, in name order. A playoff splits a tie only when every tied player played in it. The indices
    of the playoffs a tie went to are added to consulted, when given."""

    def split(tied):
        if len(tied) == 1:
            return [tied]
        among = set(tied)
        parts = _by_points(tied, _points_among(games, among))
        if len(parts) > 1:
            return [place for part in parts for place in split(part)]
        within = [
            i
            for i, seats in enumerate(playoffs)
            if all(s.player in among for s in seats)
        ]
        if {s.player for i in within for s in playoffs[i]} != among:
            return [tied]
        if consulted is not None:
            consulted.update(within)
        parts = _by_points(tied, _points_among([playoffs[i] for i in within], among))
        if len(parts) > 1:
            return [place for part in parts for place in split(part)]
        return [tied]

    return [
        place
        for level in _by_points(t["points"], t["points"])
        for place in split(level)
    ]


def stray_playoffs(
    games: list[list[Seat]], playoffs: Sequence[list[Seat]]
) -> list[tuple[int, str]]:
    """Returns the Royal League playoffs, as (index in playoffs, reason), whose players all played in this group
    but which split no tie in it. The reason is not_level (not level on points), not_all_tied (some of the tied
    players did not play it) or already_split (the games among them split them first)."""
    t = _tally(games)
    consulted: set[int] = set()
    place_of = {
        p: at
        for at, place in enumerate(_duel_order(t, games, playoffs, consulted))
        for p in place
    }
    stray = []
    for i, seats in enumerate(playoffs):
        players = {s.player for s in seats}
        if i in consulted or not players <= place_of.keys():
            continue
        if len({t["points"][p] for p in players}) > 1:
            stray.append((i, "not_level"))
        elif len({place_of[p] for p in players}) == 1:
            stray.append((i, "not_all_tied"))
        else:
            stray.append((i, "already_split"))
    return stray


def rank_group(
    games: list[list[Seat]], rules: Series, playoffs: Sequence[list[Seat]] = ()
):
    """Returns a group's standings as dicts in place order, by its seats' game points and the series' tiebreaks.

    playoffs are the season's playoff games, which only a Royal League tie uses. Players the tiebreaks cannot split
    share their place (shared is true), and the next place counts them all.
    """
    t = _tally(games)
    out: list[dict[str, Any]] = []
    for place in _duel_order(t, games, playoffs) if rules.duel else _league_order(t):
        at = len(out) + 1
        out += [
            {
                "player": p,
                "place": at,
                "points": t["points"][p],
                "games": t["games"][p],
                "placings": t["placings"][p],
                "shared": len(place) > 1,
            }
            for p in place
        ]
    return out


def _components(games):
    """Returns the groups of players who played each other, each as a set, oldest game first."""
    parent: dict[Player, Player] = {}

    def find(p):
        while parent.setdefault(p, p) != p:
            parent[p] = parent[parent[p]]
            p = parent[p]
        return p

    for players in games:
        for p in players[1:]:
            parent[find(p)] = find(players[0])
        find(players[0])
    groups: dict[Player, set[Player]] = {}
    for players in games:
        groups.setdefault(find(players[0]), set()).update(players)
    return list(groups.values())


def _placed(row, series_rules) -> tuple[str | None, Parsed | None]:
    """Returns the series a game's name places it in and what the name says; else, for a name no series
    reads, the series and season the catalogue places it in; else (None, None)."""
    for series, rules in series_rules.items():
        parsed = rules.parse(row["tournament"])
        if parsed is not None:
            return series, parsed
    season = row.get("catalogue_season") or ""
    if row.get("catalogue_slug") in series_rules and season.isdigit():
        return row["catalogue_slug"], Parsed(int(season), None, None)
    return None, None


def _named_division(group: str, rules: Series) -> str | None:
    """Returns the series' division a group's name mentions ("Emperor, pl.5-7", "Best Duke"), or None."""
    return next(
        (d for d in rules.division_tiers if re.search(rf"\b{re.escape(d)}\b", group)),
        None,
    )


def classify(rows, recorded, corrections, series_rules):
    """Returns a dict per tournament game: match_id, series, season, name_season, division,
    group, source, tiebreak and in_records.

    rows are matches in match_id order; series_rules map each series to its Series; recorded maps (series, season,
    player) to a recorded division; corrections map (series, name season) to
    the real season, or None to leave the games out. A game without a named
    division takes the group CGE recorded for it (a tiebreak, the division its group's name mentions),
    else a recorded one only when
    every player in it has the same one; recorded games of one division that
    never meet form numbered groups. A game is a tiebreak when its name or its
    catalogue stage says so.
    """
    out = []
    pending = defaultdict(list)
    for r in rows:
        series, parsed = _placed(r, series_rules)
        if series is None or parsed is None:
            continue
        rules = series_rules[series]
        season = corrections.get((series, parsed.season), parsed.season)
        tiebreak = (
            parsed.tiebreak or "tiebreak" in (r.get("catalogue_stage") or "").lower()
        )
        g = {
            "match_id": r["match_id"], "series": series, "season": season,
            "name_season": parsed.season, "division": None, "group": None,
            "source": None, "tiebreak": tiebreak,
            "in_records": rules.in_records(r["tournament"]) if rules.in_records else False,
        }  # fmt: skip
        out.append(g)
        if season is None:
            continue
        if parsed.division:
            g.update(division=parsed.division, group=parsed.group, source="name")
            continue
        # A league game named without its division: the group CGE recorded for it, when it has one.
        cge_group = (r.get("group_label") or "").strip()
        if cge_group and not tiebreak and rules.points:
            division = re.sub(r"\s+\d+$", "", cge_group)
            g.update(division=division, group=cge_group, source="cge")
            continue
        named = _named_division(cge_group, rules) if tiebreak else None
        if named:
            g.update(division=named, group=cge_group, source="cge")
            continue
        players = players_of(r)
        divs = {recorded.get((series, season, p)) for p in players}
        if len(divs) == 1 and None not in divs and not tiebreak:
            pending[(series, season, divs.pop())].append((g, players))
    for (_series, _season, division), games in pending.items():
        groups = _components([players for _, players in games])
        for g, players in games:
            k = next(i for i, grp in enumerate(groups) if players[0] in grp)
            label = division if len(groups) == 1 else f"{division} {k + 1}"
            g.update(division=division, group=label, source="recorded")
    for g in out:
        rules = series_rules.get(g["series"])
        if rules and rules.top_divisions and g["division"] is not None:
            g["in_records"] = g["division"] in rules.top_divisions
    return out


def seasons_in_progress(unplayed, series_rules, dates) -> set[tuple[str, int]]:
    """Returns the league (series, season)s with a game still to play, in any division or playoff, and no finish date.

    unplayed are the classified games CGE has prepared or is running, and the groups it has not finished; dates
    map (series, season) to a recorded finish date. A game never played, or not yet created, is not waited for.
    """
    return {
        (g["series"], g["season"])
        for g in unplayed
        if g["season"] is not None
        and series_rules[g["series"]].top_divisions
        and (g["series"], g["season"]) not in dates
    }


def podiums_pending(unplayed, series_rules, dates) -> set[tuple[str, int]]:
    """Returns the seasons_in_progress whose podium can still change: a game left in a top division, or in a
    playoff naming no division."""
    deciding = [
        g
        for g in unplayed
        if g["division"] in series_rules[g["series"]].top_divisions
        or (g["tiebreak"] and g["division"] is None)
    ]
    return seasons_in_progress(deciding, series_rules, dates)


def season_records(rows, rules: Series):
    """Returns the premier seasonal records: one per player and season.

    From upstream's get_premier_seasonal_records: its records games only, and
    seasons of at least record_min_games games; but by the corrected season
    (a season left out has none); points are the seats' game points, tied players sharing their places'.
    placings are the 1st, 2nd, 3rd and
    4th places; in Royal League, wins, draws and losses; division the top division its games were in. rows are
    in match_id order.
    """
    got: dict[tuple[Any, Player], dict[str, Any]] = {}
    for r in rows:
        order = by_place(seats_of(r))
        for i, seat in enumerate(order):
            p = seat.player
            rec = got.setdefault(
                (r["season"], p),
                {"division": r["division"], "points": 0.0, "games": 0,
                 "placings": [0, 0, 0] if len(rules.points) == 1 else [0, 0, 0, 0],
                 "first_match_id": r["match_id"]},
            )  # fmt: skip
            rec["games"] += 1
            rec["last_date"] = r["date"]
            if rules.duel:
                other = order[1 if i == 0 else 0].place
                result = 0 if seat.place < other else (1 if seat.place == other else 2)
                rec["points"] += (2.0, 1.0, 0.0)[result]
                rec["placings"][result] += 1
            else:
                rec["points"] += seat.points or 0.0
                rec["placings"][seat.place - 1] += 1
    return {k: v for k, v in got.items() if v["games"] >= rules.record_min_games}


def top_division_seasons(standings, official, series_rules):
    """Returns each league season's top-division rows: its official placements where it has any, else its standings.

    standings and official map (series, season, division) to rows; so does the result, one podium per season.
    """
    top = {
        k: rows
        for k, rows in {**standings, **official}.items()
        if series_rules[k[0]].points and k[2] in series_rules[k[0]].top_divisions
    }
    ruled = {k[:2] for k in official if k in top}
    return {k: rows for k, rows in top.items() if k in official or k[:2] not in ruled}


def _league_boards(standings, official, series_rules):
    """Returns each league's trophyboard in upstream's order: medals in the top
    division, official placements over derived ones.

    series_rules map each series to its Series; a series without points has no standings, so no board here.
    standings and official map (series, season, division) to rows of
    player, place and points. Ordered by golds, silvers, bronzes, career
    points (league points, or in Royal League upstream's medal points), then
    the season of the first medal and name.
    """
    medals: defaultdict[tuple[str, Player], dict[str, Any]] = defaultdict(
        lambda: {"gold": 0, "silver": 0, "bronze": 0, "points": 0.0, "first": None}
    )
    seasons = top_division_seasons(standings, official, series_rules)
    for (series, season, division), rows in sorted(seasons.items()):
        rules = series_rules[series]
        if not rules.points or division not in rules.top_divisions:
            continue
        for s in rows:
            m = medals[(series, s["player"])]
            if not rules.duel:
                m["points"] += s["points"] or 0.0
            # A shared place waits for a playoff or a ruling, recorded as an official placement.
            if s["place"] <= 3 and not s.get("shared"):
                m[("gold", "silver", "bronze")[s["place"] - 1]] += 1
                m["first"] = season if m["first"] is None else m["first"]
                if rules.duel:
                    m["points"] += MEDAL_POINTS[s["place"] - 1]
    boards = defaultdict(list)
    for (series, p), m in medals.items():
        if m["first"] is not None:
            title = "GM" if m["gold"] else "M"
            boards[series].append(
                {"player": p, **m, "first_season": m["first"], "title": title}
            )
    for board in boards.values():
        board.sort(
            key=lambda b: (-b["gold"], -b["silver"], -b["bronze"], -b["points"], b["first_season"], b["player"])
        )  # fmt: skip
    return boards


def worlds_podium(*sources: dict[int, list[dict]]) -> list[dict]:
    """Returns a World Championship season's podium in place order, each place from the first of sources that has it.

    sources map a place to its rows, highest precedence first: admin's, recorded, derived.
    """
    places = sorted({place for source in sources for place in source})
    return [
        row for place in places for row in next(s[place] for s in sources if place in s)
    ]


def _worlds_podiums(
    run_id, official, standing_rows, final, worlds, finals, set_in_admin
):
    """Puts each World Championship season's podium into official, place by place: admin's, recorded, derived.

    worlds is the slug of the series holding the World Championship rules, finals its seasons' finals
    (worlds_finals) and set_in_admin the places admin set. A final is derived only when final's
    podium source is the final stage; scored by final's rules, it adds its standings to standing_rows. Each row
    gives its final's field, the players in the final's games, where they are known.
    """
    recorded: dict[int, dict[int, list[dict]]] = defaultdict(lambda: defaultdict(list))
    for key in [k for k in official if k[0] == worlds]:
        for p in official.pop(key):
            recorded[key[1]][p["place"]].append(p)
    derived: dict[int, dict[int, list[dict]]] = defaultdict(lambda: defaultdict(list))
    fields = {
        season: len({s.player for seats in games for s in seats})
        for season, games in finals.items()
    }
    for season, games in sorted(
        finals.items() if final.podium == "final_stage" else ()
    ):
        standings = final_podium(games, final)
        if standings is None:
            continue
        for s in standings:
            standing_rows.append(
                (run_id, worlds, season, "Final", "Final", s["player"],
                 s["place"], s["points"], s["games"], s["placings"], True)
            )  # fmt: skip
        for s in standings[:3]:
            derived[season][s["place"]].append(
                {"series": worlds, "season": season, "division": "Final", **s}
            )
    admin: dict[int, dict[int, list[dict]]] = defaultdict(lambda: defaultdict(list))
    for r in set_in_admin:
        admin[r["season"]][r["place"]].append(
            {"series": worlds, "division": "Final", "points": None, "season": r["season"], "place": r["place"],
             "player": Player(r["name"], r["player_id"])}
        )  # fmt: skip
    for season in sorted(set(recorded) | set(derived) | set(admin)):
        podium = worlds_podium(
            admin.get(season, {}), recorded.get(season, {}), derived.get(season, {})
        )
        official[(worlds, season, "Final")] = [
            {**p, "field": fields.get(season)} for p in podium
        ]


def _admin_league_podiums(league_podiums, official, derived, rules):
    """Puts each league season's podium set in admin (league_podiums, in place then name order) into official, over
    its recorded placements: in the season's top division, each player with their points in its standings. Players
    set in admin on one place share it."""
    set_in_admin = defaultdict(list)
    for r in league_podiums:
        set_in_admin[(r["series"], r["season"])].append(r)
    for (series, season), placed in set_in_admin.items():
        top = rules[series].top_divisions
        held = [
            k
            for k in {**derived, **official}
            if k[:2] == (series, season) and k[2] in top
        ]
        division = min(k[2] for k in held) if held else min(top)
        for k in held:
            official.pop(k, None)
        points = {
            s["player"]: s["points"]
            for s in derived.get((series, season, division), [])
        }
        official[(series, season, division)] = [
            {"series": series, "season": season, "division": division, "place": r["place"],
             "player": (p := Player(r["name"], r["player_id"])), "points": points.get(p)}
            for r in placed
        ]  # fmt: skip


def _board_rows(run_id, boards):
    """Returns board rows to insert, each board numbered in its given order."""
    return [
        (run_id, series, b["player"].id, b.get("gold"), b.get("silver"), b.get("bronze"),
         b.get("points", 0.0), b.get("title"), b.get("first_season"), position,
         b.get("details"), b.get("games"), b.get("wins"), b.get("win_rate"))
        for series, board in boards.items()
        for position, b in enumerate(board, start=1)
    ]  # fmt: skip


@dataclass
class Facts:
    """Everything derive_tournaments reads: the series' rules and the World Championship final's (series_rules),
    the played and unplayed games, the recorded divisions, season corrections, official placements, finish dates
    and career honours, the slug of the series holding the worlds rules and its seasons' finals (worlds_finals),
    the podiums set in admin for the leagues and for the World Championship, the cups' podiums (admin's, else
    recorded, else the run's worked-out ones: cup_podiums), each series' name, and the catalogue's tournaments and groups (slug, kind, is_group, parent) and seasons (series, season)."""

    rules: dict[str, Series]
    final: Series
    rows: list[dict] = field(default_factory=list)
    unplayed: list[dict] = field(default_factory=list)
    recorded: dict[tuple, str] = field(default_factory=dict)
    corrections: dict[tuple, Any] = field(default_factory=dict)
    official: dict[tuple, list] = field(default_factory=dict)
    dates: dict[tuple, str] = field(default_factory=dict)
    honours: list[dict] = field(default_factory=list)
    worlds: str = "worlds"
    finals: dict[int, list[list[Seat]]] = field(default_factory=dict)
    league_podiums: list[dict] = field(default_factory=list)
    worlds_podiums: list[dict] = field(default_factory=list)
    cup_podiums: list[dict] = field(default_factory=list)
    series_names: dict[str, str] = field(default_factory=dict)
    catalogue: list[dict] = field(default_factory=list)
    seasons: list[dict] = field(default_factory=list)
    # The day each World Championship season's final ended (worlds_final_days).
    final_days: dict[int, str] = field(default_factory=dict)


def load_facts(conn: DictConnection, run_id: int) -> Facts:
    """Reads everything derive_tournaments reads (Facts), with run_id's worked-out podiums. Raises
    SeriesRulesMissing as series_rules does."""
    rules, final = series_rules(conn)
    worlds = holder(conn, "worlds")
    rows = conn.execute(
        f"SELECT m.game_id AS match_id, m.name AS tournament, m.date, m.finished_at, m.player_count, {SEAT_COLUMNS}, "
        "m.group_name AS group_label, t.slug AS catalogue_slug, t.name AS catalogue_name, "
        "se.label AS catalogue_season, st.label AS catalogue_stage, st.cge_stage_number AS catalogue_stage_number "
        "FROM game_lines m LEFT JOIN stages st ON st.stage_id = m.stage_id "
        "LEFT JOIN tournaments se ON se.tournament_id = m.tournament_id "
        "LEFT JOIN series t ON t.series_id = m.series_id WHERE m.state = 'played' ORDER BY m.game_id"
    ).fetchall()
    recorded = {
        (r["series"], r["season"], Player(r["name"], r["player_id"])): r["division"]
        for r in conn.execute(
            "SELECT d.series, d.season, d.division, d.player_id, p.name FROM tournament_group_divisions d "
            "JOIN players p USING (player_id)"
        ).fetchall()
    }
    corrections = {
        (r["series"], r["name_season"]): r["season"]
        for r in conn.execute(
            "SELECT series, name_season, season FROM tournament_season_corrections"
        ).fetchall()
    }
    official = defaultdict(list)
    for r in conn.execute(
        "SELECT o.series, o.season, o.division, o.player_id, p.name, o.place, o.points "
        "FROM tournament_official_placements o JOIN players p USING (player_id) WHERE o.series = ANY(%s) "
        "ORDER BY o.place, p.name",
        (list(rules),),
    ).fetchall():
        r["player"] = Player(r.pop("name"), r.pop("player_id"))
        official[(r["series"], r["season"], r["division"])].append(r)
    dates = {
        (r["series"], r["season"]): r["finish_date"].isoformat()
        for r in conn.execute(
            "SELECT series, season, finish_date FROM tournament_finish_dates"
        ).fetchall()
    }
    honours = conn.execute(
        "SELECT h.series, h.player_id, p.name, h.gold, h.silver, h.bronze, h.points "
        "FROM tournament_career_honours h JOIN players p USING (player_id) ORDER BY h.series, p.name"
    ).fetchall()
    for r in honours:
        r["player"] = Player(r.pop("name"), r.pop("player_id"))
    unplayed = conn.execute(
        "SELECT m.game_id AS match_id, m.name AS tournament, m.group_name AS group_label, "
        "coalesce(m.players, '{}') AS players, coalesce(m.player_ids, '{}') AS player_ids, "
        "t.slug AS catalogue_slug, se.label AS catalogue_season "
        "FROM game_lines m LEFT JOIN tournaments se ON se.tournament_id = m.tournament_id "
        "LEFT JOIN series t ON t.series_id = m.series_id "
        "WHERE m.state IN ('prepared', 'running') ORDER BY m.game_id"
    ).fetchall()
    # A group CGE has not finished waits as a game does, though no game of it is held.
    unplayed += conn.execute(
        "SELECT NULL::bigint AS match_id, '' AS tournament, g.name AS group_label, '{}'::text[] AS players, "
        "'{}'::bigint[] AS player_ids, t.slug AS catalogue_slug, se.label AS catalogue_season, "
        "st.label AS catalogue_stage FROM groups g JOIN stages st USING (stage_id) "
        "JOIN tournaments se USING (tournament_id) JOIN series t USING (series_id) "
        "WHERE g.cge_state <> 'finished' AND st.cge_finished_at IS NULL ORDER BY g.group_id"
    ).fetchall()
    league_podiums = conn.execute(
        "SELECT o.tournament AS series, o.season::int AS season, o.place, o.player_id, p.name "
        "FROM tournament_podium_overrides o JOIN players p USING (player_id) "
        "WHERE o.tournament = ANY(%s) AND o.season ~ '^[0-9]+$' ORDER BY o.place, p.name",
        ([s for s, r in rules.items() if r.podium == "top_divisions"],),
    ).fetchall()
    worlds_podiums = conn.execute(
        "SELECT o.season::int AS season, o.place, o.player_id, p.name FROM tournament_podium_overrides o "
        "JOIN players p USING (player_id) WHERE o.tournament = %s AND o.season ~ '^[0-9]+$' ORDER BY o.place",
        (worlds,),
    ).fetchall()
    recorded_cups = conn.execute(
        "SELECT c.cup, c.season, c.final, c.finished, c.place, c.player_id, p.name FROM tournament_cup_podiums c "
        "JOIN players p USING (player_id)"
    ).fetchall()
    worked_cups = conn.execute(
        "SELECT d.series AS cup, d.season, '' AS final, d.finished, d.place, d.player_id, p.name "
        "FROM tournament_derived_podiums d JOIN players p USING (player_id) WHERE d.run_id = %s",
        (run_id,),
    ).fetchall()
    # A cup's podium set in admin finished on its season's last game.
    admin_cups = conn.execute(
        "SELECT o.tournament AS cup, o.season, '' AS final, f.finished, o.place, o.player_id, p.name "
        "FROM tournament_podium_overrides o JOIN players p USING (player_id) "
        "JOIN series se ON se.slug = o.tournament AND se.results_rules IS NULL "
        "JOIN LATERAL (SELECT max(g.date) AS finished FROM tournaments t JOIN stages x USING (tournament_id) "
        "JOIN groups gr USING (stage_id) JOIN games g USING (group_id) "
        "WHERE t.series_id = se.series_id AND t.label = o.season AND g.state = 'played') f ON f.finished IS NOT NULL"
    ).fetchall()
    for r in [*recorded_cups, *worked_cups, *admin_cups]:
        r["player"] = Player(r.pop("name"), r.pop("player_id"))
    cup_podiums_held = cup_podiums(recorded_cups, worked_cups, admin_cups)
    series_names = {
        r["slug"]: r["name"]
        for r in conn.execute("SELECT slug, name FROM series").fetchall()
    }
    catalogue = conn.execute(
        "SELECT s.slug, s.kind, s.is_group, g.slug AS parent FROM series s "
        "LEFT JOIN series g ON g.series_id = s.parent_id"
    ).fetchall()
    seasons = conn.execute(
        "SELECT s.slug AS series, t.label AS season FROM tournaments t JOIN series s USING (series_id)"
    ).fetchall()
    return Facts(
        rules, final, rows, unplayed, recorded, corrections, official, dates, honours,
        worlds, worlds_finals(conn), league_podiums, worlds_podiums, cup_podiums_held, series_names,
        catalogue, seasons, worlds_final_days(conn),
    )  # fmt: skip


def _finish_dates(classified, by_id, in_progress, recorded_dates):
    """Returns each season's finish date: the recorded one, else a finished season's last game."""
    dates = dict(recorded_dates)
    for g in classified:
        of = (g["series"], g["season"])
        if g["season"] is not None and of not in in_progress:
            day = by_id[g["match_id"]]["date"].isoformat()
            if of not in recorded_dates and day > dates.get(of, ""):
                dates[of] = day
    return dates


def _groups_and_records(classified, by_id, rules, pending):
    """Returns each group's games' seats, by (series, season, division, group), each series' games
    that count for its seasonal records (seasons whose podium is decided, no tiebreaks), and each season's playoff games' seats
    and their match ids, by (series, season)."""
    groups = defaultdict(list)
    records = defaultdict(list)
    playoffs = defaultdict(list)
    playoff_ids = defaultdict(list)
    for g in classified:
        r = by_id[g["match_id"]]
        if (
            g["in_records"]
            and g["season"] is not None
            and not g["tiebreak"]
            and rules[g["series"]].season_records
            and (g["series"], g["season"]) not in pending
        ):
            records[g["series"]].append({**r, **g})
        if g["division"] is not None and not g["tiebreak"]:
            key = (g["series"], g["season"], g["division"], g["group"])
            groups[key].append(seats_of(r))
        if g["tiebreak"] and g["season"] is not None:
            playoffs[(g["series"], g["season"])].append(seats_of(r))
            playoff_ids[(g["series"], g["season"])].append(g["match_id"])
    return groups, records, playoffs, playoff_ids


def _standings(run_id, groups, playoffs, rules, pending):
    """Returns each group's standing rows to insert, its ties split by its season's playoffs, each saying if its
    season's podium is decided (not in pending), and the standings by (series, season, division)."""
    standing_rows = []
    derived = defaultdict(list)
    for (series, season, division, group), games in groups.items():
        for s in rank_group(games, rules[series], playoffs[(series, season)]):
            standing_rows.append(
                (run_id, series, season, division, group, s["player"],
                 s["place"], s["points"], s["games"], s["placings"], (series, season) not in pending)
            )  # fmt: skip
            derived[(series, season, division)].append(s)
    return standing_rows, derived


def _boards(
    rows, finished, official, rules, worlds, cup_podiums, series_names, catalogue
):
    """Returns every board by series: the leagues', worlds, grand slams (from the podiums of the cups the catalogue
    places in its group, and each series' name) and ladders (from the games of its group's tournaments)."""
    boards = _league_boards(finished, official, rules)
    boards["worlds"] = worlds_board(
        [{**p, "season": season} for (series, season, _), placed in official.items()
         if series == worlds for p in placed]
    )  # fmt: skip
    boards["grand_slams"] = grand_slams_board(
        cup_podiums, series_names, tournaments_in(catalogue, "grand_slams")
    )
    boards["ladders"] = ladders_board(rows, tournaments_in(catalogue, "ladders"))
    return boards


STRAY_REASONS = {
    "not_level": "its players are not level on points",
    "not_all_tied": "some of the tied players did not play it",
    "already_split": "the games among its players already split them",
}


def _log_stray_playoffs(groups, playoffs, playoff_ids, rules, log):
    """Logs, by match id and never by player, each Royal League playoff of one group that splits no tie in it."""
    for (series, season, _, group), games in sorted(
        groups.items(), key=lambda kv: tuple(str(k) for k in kv[0])
    ):
        if not rules[series].duel:
            continue
        for i, reason in stray_playoffs(games, playoffs[(series, season)]):
            log(
                f"{series} season {season}, {group}: playoff game {playoff_ids[(series, season)][i]} "
                f"splits no tie: {STRAY_REASONS[reason]}"
            )


class Results(NamedTuple):
    """What tournament_results works out: each game's place (classify's dicts), the standing rows, every board by
    series, the players' record rows, each catalogue tournament's and group's (games, editions), the all-time
    table, the players' achievements and each series' season records by (season, player)."""

    games: list[dict]
    standings: list[tuple]
    boards: dict[str, list[dict]]
    records: list[dict]
    series: dict[str, tuple[int, int]]
    legends: list[dict]
    achievements: list[dict]
    season_records: dict[str, dict]


def tournament_results(
    facts: Facts, run_id: int, log: Callable[[str], None] = print
) -> Results:
    """Returns the tournament results the facts give, their standing rows written for run_id. Reads nothing else.

    log takes each line reporting a playoff that splits no tie.
    """
    rules, rows = facts.rules, facts.rows
    official = defaultdict(list, facts.official)
    classified = classify(rows, facts.recorded, facts.corrections, rules)
    by_id = {r["match_id"]: r for r in rows}
    unplayed = classify(facts.unplayed, facts.recorded, facts.corrections, rules)
    in_progress = seasons_in_progress(unplayed, rules, facts.dates)
    pending = podiums_pending(unplayed, rules, facts.dates)
    dates = _finish_dates(classified, by_id, in_progress, facts.dates)
    for season, day in facts.final_days.items():
        dates[(facts.worlds, season)] = facts.dates.get((facts.worlds, season), day)
    groups, records, playoffs, playoff_ids = _groups_and_records(
        classified, by_id, rules, pending
    )
    _log_stray_playoffs(groups, playoffs, playoff_ids, rules, log)
    standing_rows, derived = _standings(run_id, groups, playoffs, rules, pending)
    # A season whose podium can still change shows its standings, but no podium yet.
    finished = {
        k: v
        for k, v in derived.items()
        if k[:2] not in pending and rules[k[0]].podium == "top_divisions"
    }
    _admin_league_podiums(facts.league_podiums, official, derived, rules)
    worlds = facts.worlds
    _worlds_podiums(
        run_id, official, standing_rows, facts.final, worlds, facts.finals, facts.worlds_podiums
    )  # fmt: skip
    for k in [k for k in official if rules[k[0]].podium == "none"]:
        del official[k]
    boards = _boards(
        rows, finished, official, rules, worlds, facts.cup_podiums, facts.series_names, facts.catalogue
    )  # fmt: skip

    world_places = {
        (season, p["player"]): p["place"]
        for (series, season, _), placed in official.items()
        if series == worlds
        for p in placed
    }
    group_standings = defaultdict(list)
    for row in standing_rows:
        group_standings[row[1:5]].append(
            {"player": row[5], "place": row[6], "points": row[7]}
        )
    player_record_rows = player_records(
        rows=match_order(rows),
        group_of={
            g["match_id"]: (g["series"], g["season"], g["division"], g["group"])
            for g in classified
            if g["division"] is not None and not g["tiebreak"]
        },
        group_standings=group_standings,
        division_of={
            g["match_id"]: (g["series"], g["division"])
            for g in classified
            if g["division"] is not None
        },
        top_divisions={s: r.top_divisions for s, r in rules.items() if r.top_divisions},
        standings=top_division_seasons(finished, official, rules),
        official=official,
        boards=boards,
        honours=facts.honours,
        dates=dates,
    )
    return Results(
        classified,
        standing_rows,
        boards,
        player_record_rows,
        circuit_figures(facts.catalogue, facts.seasons, rows, facts.dates),
        legends(boards),
        player_achievements(boards, world_places),
        {
            series: season_records(top_rows, rules[series])
            for series, top_rows in records.items()
        },
    )


def derive_tournaments(
    *, conn: DictConnection, run_id: int, log: Callable[[str], None] = print
) -> None:
    """Replaces the run's tournament games, standings, boards, seasonal records
    and each player's achievements and records.

    In one committed transaction. Raises RunNotRunning unless the run is running, and SeriesRulesMissing
    when a series has no settings to score it with. log takes each line reporting a playoff that splits no tie.
    """
    with conn.transaction():
        require_running(conn, run_id)
        r = tournament_results(load_facts(conn, run_id), run_id, log)
        _write(
            conn,
            run_id,
            classified=r.games,
            player_record_rows=r.records,
            standing_rows=r.standings,
            board_rows=_board_rows(run_id, r.boards),
            series_rows=[
                (run_id, series, games, editions)
                for series, (games, editions) in r.series.items()
            ],
            legend_rows=[
                (run_id, position, x["player"].id, x["world_titles"], x["international_titles"],
                 x["intermezzo_titles"], x["royal_league_titles"], x["gold"], x["silver"], x["bronze"])
                for position, x in enumerate(r.legends, start=1)
            ],
            achievement_rows=[
                (run_id, a["player"].id, a["world_titles"], a["international_titles"],
                 a["intermezzo_titles"], a["royal_league_titles"], a["gold"], a["silver"],
                 a["bronze"], a["accolades"])
                for a in r.achievements
            ],
            record_rows=[
                (run_id, series, season, rec["division"], p.id, rec["points"], rec["games"],
                 rec["placings"], rec["last_date"], rec["first_match_id"])
                for series, by_player in r.season_records.items()
                for (season, p), rec in by_player.items()
            ],
        )  # fmt: skip


def _write(
    conn, run_id, *, classified, player_record_rows, standing_rows, board_rows,
    series_rows, legend_rows, achievement_rows, record_rows,
):  # fmt: skip
    """Replaces the run's rows in every table derive_tournaments writes, then analyzes them."""
    written = (
        "tournament_records",
        "tournament_achievements",
        "tournament_series",
        "tournament_legends",
        "tournament_season_records",
        "tournament_boards",
        "tournament_standings",
        "tournament_games",
    )
    for table in written:
        conn.execute(f"DELETE FROM {table} WHERE run_id = %s", (run_id,))
    with conn.cursor().copy(
        "COPY tournament_games (run_id, match_id, series, season, name_season, division, "
        "group_label, division_source, tiebreak, in_records) FROM STDIN"
    ) as copy:
        for g in classified:
            copy.write_row(
                (run_id, g["match_id"], g["series"], g["season"], g["name_season"],
                 g["division"], g["group"], g["source"], g["tiebreak"], g["in_records"])
            )  # fmt: skip
    with conn.cursor().copy(
        "COPY tournament_records (run_id, player_id, position, tournament, season, "
        "division, placement, points, medal, details, finish_date, career, series, series_division) FROM STDIN"
    ) as copy:
        # A player's records written together, so their page reads a few blocks rather than one per record.
        for r in sorted(
            player_record_rows,
            key=lambda r: (r["player"].name.lower(), r["position"]),
        ):
            copy.write_row(
                (run_id, r["player"].id, r["position"], r["tournament"], r["season"],
                 r["division"], r["placement"], r["points"], r["medal"], r["details"],
                 r["finish_date"], r["career"], r["series"], r["series_division"])
            )  # fmt: skip
    with conn.cursor() as cur:
        cur.executemany(
            "INSERT INTO tournament_standings (run_id, series, season, division, group_label, player_id, place, "
            "points, games, placings, finished) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
            [(*row[:5], row[5].id, *row[6:]) for row in standing_rows],
        )
        cur.executemany(
            "INSERT INTO tournament_boards (run_id, series, player_id, gold, silver, "
            "bronze, points, title, first_season, position, details, games, wins, "
            "win_rate) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
            board_rows,
        )
        cur.executemany(
            "INSERT INTO tournament_series VALUES (%s, %s, %s, %s)", series_rows
        )
        cur.executemany(
            "INSERT INTO tournament_legends (run_id, position, player_id, world_titles, international_titles, "
            "intermezzo_titles, royal_league_titles, gold, silver, bronze) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
            legend_rows,
        )
        cur.executemany(
            "INSERT INTO tournament_achievements (run_id, player_id, world_titles, international_titles, "
            "intermezzo_titles, royal_league_titles, gold, silver, bronze, accolades) "
            "VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
            achievement_rows,
        )
        cur.executemany(
            "INSERT INTO tournament_season_records (run_id, series, season, division, player_id, points, games, "
            "placings, last_date, first_match_id) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
            record_rows,
        )
    # Without fresh statistics, the titles' query on tournament_games gets a plan for the run's rows missing.
    for table in written:
        conn.execute(f"ANALYZE {table}")

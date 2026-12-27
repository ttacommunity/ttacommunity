import itertools
from collections import defaultdict
from datetime import UTC, date, datetime

import pytest
from builders import new_run, results_series

from tta_ratings_engine.data.badges import derive_tournament_badges
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import Seat, seats_of
from tta_ratings_engine.data.tournaments import (
    SERIES,
    Facts,
    SeriesRulesMissing,
    classify,
    derive_tournaments,
    final_podium,
    load_facts,
    parse_intermezzo,
    parse_international,
    parse_royal_league,
    rank_group,
    rules_from,
    series_rules,
    stray_playoffs,
    tournament_results,
    worlds_final_days,
    worlds_finals,
)


@pytest.mark.parametrize(
    ("name", "want"),
    [
        ("International S30 - Silver 5 game 12", (30, "Silver", "Silver 5", False)),
        (
            "International S28 - Grandmaster game 1",
            (28, "Grandmaster", "Grandmaster", False),
        ),
        ("International S33 - Master 1 game 3", (33, "Master", "Master 1", False)),
        ("International S20", (20, None, None, False)),
        ("International S9 game 4", (9, None, None, False)),
        ("Intermezzo S30 - Grandmaster game 1", None),
        ("Internationals S3", None),
    ],
)
def test_parse_international(name, want):
    assert parse_international(name) == want


@pytest.mark.parametrize(
    ("name", "want"),
    [
        ("Intermezzo S24 - Wood 12 game 2", (24, "Wood", "Wood 12", False)),
        (
            "Intermezzo S12 - Grandmaster 1 game 3",
            (12, "Grandmaster", "Grandmaster 1", False),
        ),
        ("Intermezzo S3", (3, None, None, False)),
        ("International S3", None),
    ],
)
def test_parse_intermezzo(name, want):
    assert parse_intermezzo(name) == want


@pytest.mark.parametrize(
    ("name", "want"),
    [
        ("RL_s09 - Marquess 3 game 24", (9, "Marquess", "Marquess 3", False)),
        ("RL_s03 - Emperor game 5", (3, "Emperor", "Emperor", False)),
        ("RL_s01", (1, None, None, False)),
        (
            "RL_tb_03 - Emperor pl.4-6 game 1",
            (3, "Emperor", "Emperor pl.4-6", True),
        ),
        ("RL_tb_s06 - Best Baron 1 game 2", (6, "Baron", "Best Baron 1", True)),
        ("RL_2w_tb_s02 - Knight 3 game 1", (2, "Knight", "Knight 3", True)),
        ("RL_3w_tb_s02 Duke game 1", (2, "Duke", "Duke", True)),
        ("RL_tb_s01 game 1", (1, None, None, True)),
        ("RL_s09 - Emperor", (9, "Emperor", "Emperor", False)),
        (
            "RL_s04 - Emperor, pl.4-6 game 1",
            (4, "Emperor", "Emperor, pl.4-6", False),
        ),
        ("International S3", None),
    ],
)
def test_parse_royal_league(name, want):
    assert parse_royal_league(name) == want


# The series a test game's name places it in, as the load job's classifier does.
SERIES_OF = (
    ("International", "international"),
    ("Intermezzo", "intermezzo"),
    ("RL_", "royal_league"),
    ("Worlds", "worlds"),
)


def seats(*rows):
    """Returns a game's seats from (player, place, points, culture) rows, each finished."""
    return [
        Seat(p, place, float(c), "finished", float(pts)) for p, place, pts, c in rows
    ]


@pytest.mark.parametrize(
    ("series", "games", "want"),
    [
        pytest.param(
            "international",
            [
                seats(("ann", 1, 5, 100), ("cat", 2, 2, 90), ("bob", 3, 0, 80)),
                seats(("bob", 1, 5, 100), ("ann", 2, 2, 90), ("cat", 3, 0, 80)),
                seats(("cat", 1, 5, 100), ("dan", 2, 2, 90), ("ann", 3, 0, 10)),
            ],
            [("ann", 1, 7.0), ("cat", 2, 7.0), ("bob", 3, 5.0), ("dan", 4, 2.0)],
            id="a league's two-way tie goes to head-to-head: ann above cat in two of three",
        ),
        pytest.param(
            "international",
            [
                seats(("ann", 1, 5, 100), ("bob", 2, 2, 50), ("cat", 3, 0, 10)),
                seats(("bob", 1, 5, 100), ("cat", 2, 2, 60), ("ann", 3, 0, 20)),
                seats(("cat", 1, 5, 100), ("ann", 2, 2, 90), ("bob", 3, 0, 80)),
            ],
            [("ann", 1, 7.0), ("bob", 2, 7.0), ("cat", 3, 7.0)],
            id="a league's three-way tie goes to shares of the winner's score: 2.4, 2.3, 2.1",
        ),
        pytest.param(
            "royal_league",
            [
                seats(("bob", 1, 2, 100), ("ann", 2, 0, 90)),
                seats(("ann", 1, 2, 100), ("cat", 2, 0, 90)),
                seats(("cat", 1, 2, 90), ("bob", 2, 0, 50)),
                seats(("ann", 1, 2, 100), ("cat", 2, 0, 90)),
            ],
            [("ann", 1, 4.0), ("cat", 2, 2.0), ("bob", 3, 2.0)],
            id="Royal League: bob and cat on 2 points, cat beat bob",
        ),
        pytest.param(
            "royal_league",
            [
                seats(("ann", 1, 1, 100), ("bob", 1, 1, 100)),
                seats(("ann", 1, 1, 100), ("cat", 1, 1, 100)),
                seats(("ann", 1, 1, 100), ("dan", 1, 1, 100)),
                seats(("bob", 1, 2, 100), ("cat", 2, 0, 90)),
                seats(("dan", 1, 2, 100), ("bob", 2, 0, 90)),
                seats(("dan", 1, 2, 100), ("cat", 2, 0, 90)),
            ],
            [("dan", 1, 5.0), ("ann", 2, 3.0), ("bob", 2, 3.0), ("cat", 4, 1.0)],
            id="Royal League: ann and bob drew, on 3 points; bob's win and ann's draws do not split them",
        ),
        pytest.param(
            "royal_league",
            [
                seats(("ann", 1, 1, 100), ("bob", 1, 1, 100)),
                seats(("ann", 1, 2, 100), ("cat", 2, 0, 90)),
                seats(("bob", 1, 2, 300), ("dan", 2, 0, 10)),
                seats(("cat", 1, 2, 50), ("dan", 2, 0, 40)),
            ],
            [("ann", 1, 3.0), ("bob", 1, 3.0), ("cat", 3, 2.0), ("dan", 4, 0.0)],
            id="Royal League: ann and bob drew and won once each; bob's higher score does not split them",
        ),
        pytest.param(
            "international",
            [
                seats(("ann", 1, 5, 100), ("bob", 2, 2, 90), ("cat", 3, 0, 80)),
                seats(("bob", 1, 5, 100), ("ann", 2, 2, 90), ("cat", 3, 0, 80)),
            ],
            [("ann", 1, 7.0), ("bob", 1, 7.0), ("cat", 3, 0.0)],
            id="a league's tie level on head-to-head and shares is a shared place",
        ),
        pytest.param(
            "royal_league",
            [
                seats(("ann", 1, 1, 100), ("bob", 1, 1, 100)),
                seats(("ann", 1, 2, 100), ("cat", 2, 0, 90)),
                seats(("bob", 1, 2, 100), ("cat", 2, 0, 90)),
            ],
            [("ann", 1, 3.0), ("bob", 1, 3.0), ("cat", 3, 0.0)],
            id="Royal League: level on every tiebreak is a shared place",
        ),
    ],
)
def test_rank_group_breaks_ties_by_the_series_rules(series, games, want):
    got = rank_group(games, SERIES[series])

    assert [(r["player"], r["place"], r["points"]) for r in got] == want


def beat(winner, loser):
    return seats((winner, 1, 2, 100), (loser, 2, 0, 90))


def drew(a, b):
    return seats((a, 1, 1, 100), (b, 1, 1, 100))


@pytest.mark.parametrize(
    ("games", "playoffs", "want"),
    [
        pytest.param(
            [
                beat("ann", "bob"),
                beat("bob", "cat"),
                beat("cat", "ann"),
                beat("ann", "dan"),
                beat("bob", "dan"),
                beat("cat", "dan"),
            ],
            [],
            [("ann", 1), ("bob", 1), ("cat", 1), ("dan", 4)],
            id="three tied who each beat one of the others share the place",
        ),
        pytest.param(
            [
                beat("ann", "bob"),
                beat("ann", "cat"),
                beat("bob", "cat"),
                beat("cat", "dan"),
                beat("cat", "eve"),
                beat("bob", "eve"),
                beat("dan", "ann"),
            ],
            [],
            [("ann", 1), ("bob", 2), ("cat", 3), ("dan", 4), ("eve", 5)],
            id="three tied on 4 points go by the games among them: ann 4, bob 2, cat 0",
        ),
        pytest.param(
            [
                beat("ann", "bob"),
                beat("bob", "cat"),
                beat("cat", "ann"),
                beat("dan", "ann"),
                beat("dan", "bob"),
                beat("cat", "dan"),
                beat("ann", "eve"),
                beat("bob", "eve"),
            ],
            [],
            [("cat", 1), ("dan", 2), ("ann", 3), ("bob", 4), ("eve", 5)],
            id="four tied split 4, 4, 2, 2 among them, then each pair by its own game",
        ),
        pytest.param(
            [drew("ann", "bob"), beat("ann", "cat"), beat("bob", "cat")],
            [beat("bob", "ann")],
            [("bob", 1), ("ann", 2), ("cat", 3)],
            id="a tie head-to-head leaves goes to the playoff between them",
        ),
        pytest.param(
            [
                beat("ann", "bob"),
                beat("ann", "cat"),
                drew("bob", "cat"),
                beat("bob", "dan"),
                beat("cat", "dan"),
                drew("bob", "eve"),
                drew("cat", "fay"),
            ],
            [beat("cat", "bob")],
            [("ann", 1), ("cat", 2), ("bob", 3), ("eve", 4), ("fay", 4), ("dan", 6)],
            id="three tied on 4 points: ann goes first on the games among them, the playoff splits bob and cat",
        ),
        pytest.param(
            [drew("ann", "bob"), beat("ann", "cat"), beat("bob", "cat")],
            [beat("ann", "zed")],
            [("ann", 1), ("bob", 1), ("cat", 3)],
            id="a playoff with a player from another group splits no one",
        ),
        pytest.param(
            [drew("ann", "bob"), drew("ann", "cat"), drew("bob", "cat")],
            [beat("bob", "cat")],
            [("ann", 1), ("bob", 1), ("cat", 1)],
            id="a playoff some of the tied players did not play splits no one",
        ),
    ],
)
def test_royal_league_ties_go_to_the_games_among_the_tied_then_their_playoffs(
    games, playoffs, want
):
    got = rank_group(games, SERIES["royal_league"], playoffs)

    assert [(r["player"], r["place"]) for r in got] == want


@pytest.mark.parametrize(
    ("games", "playoffs", "want"),
    [
        pytest.param(
            [beat("ann", "bob"), beat("ann", "cat"), beat("bob", "cat")],
            [beat("cat", "bob")],
            [(0, "not_level")],
            id="a playoff among players not level on points",
        ),
        pytest.param(
            [drew("ann", "bob"), drew("ann", "cat"), drew("bob", "cat")],
            [beat("bob", "cat")],
            [(0, "not_all_tied")],
            id="a playoff some of the tied players did not play",
        ),
        pytest.param(
            [beat("ann", "bob"), beat("bob", "cat")],
            [beat("bob", "ann")],
            [(0, "already_split")],
            id="a playoff between players the games among them already split",
        ),
        pytest.param(
            [drew("ann", "bob"), beat("ann", "cat"), beat("bob", "cat")],
            [beat("bob", "ann")],
            [],
            id="a playoff that splits a tie",
        ),
        pytest.param(
            [drew("ann", "bob"), drew("ann", "cat"), drew("bob", "cat")],
            [drew("ann", "bob"), drew("ann", "cat"), drew("bob", "cat")],
            [],
            id="a playoff every tied player played, though it leaves them level",
        ),
        pytest.param(
            [drew("ann", "bob"), beat("ann", "cat"), beat("bob", "cat")],
            [beat("ann", "zed")],
            [],
            id="a playoff across groups",
        ),
    ],
)
def test_stray_playoffs_are_those_of_the_group_that_split_no_tie(games, playoffs, want):
    assert stray_playoffs(games, playoffs) == want


def test_a_final_tie_the_rules_cannot_split_gives_no_podium():
    # ann and bob share both games' points and winning shares; head-to-head is level.
    games = [
        seats(("ann", 1, 2, 90), ("bob", 1, 2, 90)),
        seats(("bob", 1, 2, 80), ("ann", 1, 2, 80)),
    ]

    assert final_podium(games, SERIES["worlds"]) is None


IDS: dict[str, int] = {}
GAME_IDS = itertools.count(1)
LEAGUE = ["Grandmaster", "Diamond", "Master", "Platinum", "Gold", "Silver", "Bronze", "Wood"]  # fmt: skip
ROYAL = ["Emperor", "King", "Prince", "Duke", "Marquess", "Count", "Viscount", "Baron", "Knight"]  # fmt: skip
NAMES = {
    "international": "International",
    "intermezzo": "Intermezzo",
    "royal_league": "Royal League",
    "worlds": "World Championship",
}


def player(name):
    """An invented player with this name."""
    return Player(name, IDS.setdefault(name, len(IDS) + 1))


def settings(**changes):
    """Returns the four series' settings as series_rules reads them, each series' changes laid over its row; a
    series given None has no row."""
    league = {"top_divisions": ["Grandmaster", "Diamond"], "podium_source": "top_divisions", "divisions": LEAGUE,
              "division_tiers": [1, 1, 2, 3, 4, 5, 6, 7], "super_gm": True, "record_min_games": 6,
              "points_2p": [], "points_3p": [5, 2, 0], "points_4p": []}  # fmt: skip
    rows = {
        "international": {**league, "points_4p": [6, 3, 1, 0]},
        "intermezzo": league,
        "royal_league": {**league, "top_divisions": ["Emperor"], "divisions": ROYAL,
                         "division_tiers": [1, 2, 3, 4, 5, 6, 7, 7, 7], "record_min_games": 5,
                         "points_2p": [2, 0], "points_3p": []},
        "worlds": {**league, "top_divisions": ["Final"], "podium_source": "recorded", "divisions": [],
                   "division_tiers": [], "super_gm": False, "points_2p": [4, 0], "points_4p": [6, 3, 1, 0]},
    }  # fmt: skip
    return [
        {"slug": slug, "results_rules": slug, **row, **(changes.get(slug) or {})}
        for slug, row in rows.items()
        if changes.get(slug, {}) is not None
    ]


def points_table(slug, players):
    """Returns the points per place a game of that many players takes in a series, as the game_lines view picks
    them: its own table, else the series' first, cut to the players; None for a series without settings."""
    row = next((r for r in settings() if r["slug"] == slug), None)
    if row is None:
        return None
    tables = [row["points_2p"], row["points_3p"], row["points_4p"]]
    return tables[players - 2] or next(t for t in tables if t)[:players]


def game(name, *scores, day=date(2024, 1, 1), group="", catalogue=None, season="1", stage="", finished_at=None):  # fmt: skip
    """Returns a played game as derive_tournaments reads it, its (player, score) seats in seat order, placed and
    scored as the load job and the game_lines view do: a score of -1 or -5 timed out, another negative resigned.

    catalogue is the series the catalogue places it in (by default the one its name says), in that series'
    season and stage, with group the group CGE recorded for it.
    """
    slug = catalogue or next((s for prefix, s in SERIES_OF if name.startswith(prefix)), "rated")  # fmt: skip
    outcomes = ["finished" if s >= 0 else "timed_out" if s in (-1, -5) else "resigned" for _, s in scores]  # fmt: skip
    ranked = [({"finished": 0, "resigned": 1}.get(o, 2), -s) for (_, s), o in zip(scores, outcomes, strict=True)]  # fmt: skip
    playing = sum(o != "timed_out" for o in outcomes)
    places = [playing + 1 if o == "timed_out" else 1 + sum(k < mine for k in ranked)
              for mine, o in zip(ranked, outcomes, strict=True)]  # fmt: skip
    table = points_table(slug, len(scores))

    def points(seat):
        if table is None:
            return None
        if outcomes[seat] == "timed_out":
            return 0.0
        shared = range(places[seat] - 1, places[seat] - 1 + places.count(places[seat]))
        return sum(table[k] if k < len(table) else 0 for k in shared) / len(shared)

    return {
        "match_id": next(GAME_IDS), "tournament": name, "date": day, "finished_at": finished_at,
        "player_count": len(scores), "players": [n for n, _ in scores],
        "player_ids": [player(n).id for n, _ in scores], "places": places,
        "cultures": [max(s, 0) for _, s in scores], "outcomes": outcomes,
        "game_points": [points(i) for i in range(len(scores))], "group_label": group,
        "catalogue_slug": slug, "catalogue_name": NAMES.get(slug, slug),
        "catalogue_season": season, "catalogue_stage": stage,
    }  # fmt: skip


def unplayed(name, *players, group="", catalogue=None, season="1"):
    """Returns a game CGE has prepared or is running, as derive_tournaments reads it."""
    slug = catalogue or next((s for prefix, s in SERIES_OF if name.startswith(prefix)), "rated")  # fmt: skip
    return {"match_id": next(GAME_IDS), "tournament": name, "group_label": group, "players": list(players),
            "player_ids": [player(n).id for n in players], "catalogue_slug": slug, "catalogue_season": season}  # fmt: skip


def divisions(season, division, *players, series="international"):
    """Returns players' recorded division for a season."""
    return {(series, season, player(p)): division for p in players}


def placements(series, season, division, *players, points=None):
    """Returns a season's official placements in a division, the players in place order."""
    return [
        {"series": series, "season": season, "division": division, "place": place,
         "points": points[place - 1] if points else None, "player": player(p)}
        for place, p in enumerate(players, start=1)
    ]  # fmt: skip


def results(*games, waiting=(), recorded=None, corrections=None, official=(), dates=None, finals=None,
            final_days=None, league_podiums=(), worlds_podiums=(), log=lambda _: None, **changes):  # fmt: skip
    """Returns the tournament results of played games, with the games waiting to be played, the recorded facts,
    the worlds finals and admin's podiums given, under the series' settings with changes laid over them."""
    rules, final = rules_from(settings(**changes))
    placed = defaultdict(list)
    for p in official:
        placed[(p["series"], p["season"], p["division"])].append(p)
    return tournament_results(
        Facts(rules, final, rows=list(games), unplayed=list(waiting), recorded=recorded or {},
              corrections=corrections or {}, official=placed, dates=dates or {}, finals=finals or {},
              league_podiums=list(league_podiums), worlds_podiums=list(worlds_podiums), series_names=NAMES,
              final_days=final_days or {}),
        run_id=1,
        log=log,
    )  # fmt: skip


def at(r, g):
    """Returns where the results place game g."""
    return next(x for x in r.games if x["match_id"] == g["match_id"])


def standings(r, season):
    rows = sorted((x for x in r.standings if x[2] == season), key=lambda x: (x[4], x[6]))  # fmt: skip
    return [(x[5].name, x[6], x[7]) for x in rows]


def board(r, series, *more):
    """Returns a series' board by player: gold, silver, bronze, points, then the fields named."""
    return {
        b["player"].name: (b["gold"], b["silver"], b["bronze"], b["points"], *(b[m] for m in more))
        for b in r.boards.get(series, [])
    }  # fmt: skip


def medals(r, series):
    return {name: b[:3] for name, b in board(r, series).items()}


def season_records(r):
    return sorted(
        (p.name, season, rec["points"], rec["games"], rec["placings"], rec["last_date"])
        for by_player in r.season_records.values()
        for (season, p), rec in by_player.items()
    )  # fmt: skip


def medals_and_records(r):
    """The international board's medals, its top-division season records' medals, and how many season records."""
    record_medals = {
        x["player"].name: x["medal"]
        for x in r.records
        if not x["career"] and x["tournament"] == "International Championship" and x["medal"] is not None
    }  # fmt: skip
    return medals(r, "international"), record_medals, len(season_records(r))


def world_titles(r):
    return {a["player"].name: a["world_titles"] for a in r.achievements if a["world_titles"] > 0}  # fmt: skip


def gm(n, season=30):
    return f"International S{season} - Grandmaster game {n}"


def im(n, season=8, group="Grandmaster"):
    return f"Intermezzo S{season} - {group} game {n}"


def rl(n, season=9, group="Emperor"):
    return f"RL_s{season:02d} - {group} game {n}"


TRIO = ("ann", 90), ("bob", 80), ("cat", 70)


def test_a_playoff_that_splits_no_tie_is_logged_without_naming_its_players():
    group = "Marquess 5"
    league = [
        game(rl(1, 1, group), ("ann", 90), ("bob", 90)),
        game(rl(2, 1, group), ("ann", 90), ("cat", 90)),
        game(rl(3, 1, group), ("bob", 90), ("cat", 90)),
    ]
    stray = game(f"RL_tb_s01 - {group} pl.1-3 game 1", ("bob", 300), ("cat", 80))
    logged: list[str] = []

    results(*league, stray, log=logged.append)

    assert len(logged) == 1, logged
    assert f"playoff game {stray['match_id']} " in logged[0], logged
    assert not any(name in logged[0] for name in ("ann", "bob", "cat")), logged


@pytest.mark.parametrize(
    ("change", "match"),
    [
        pytest.param({"intermezzo": {"points_3p": []}}, "no points", id="a league without points"),
        pytest.param({"royal_league": {"top_divisions": []}}, "no top divisions", id="a league without top divisions"),
        pytest.param({"intermezzo": {"divisions": [], "division_tiers": []}}, "no division tiers",
                     id="a league without division tiers"),
        pytest.param({"worlds": {"points_2p": [], "points_3p": [], "points_4p": []}}, "no points",
                     id="the final without points"),
        pytest.param({"international": None}, "no series holds the international rules", id="a rule set no series holds"),
        pytest.param({"international": {"podium_source": None}}, "podium source", id="no podium source"),
        pytest.param({"intermezzo": {"podium_source": "final_stage"}}, "podium source", id="a league podium from a final"),
        pytest.param({"worlds": {"podium_source": "top_divisions"}}, "podium source", id="a worlds podium from divisions"),
    ],
)  # fmt: skip
def test_a_series_without_its_rules_is_refused(change, match):
    with pytest.raises(SeriesRulesMissing, match=match):
        rules_from(settings(**change))


@pytest.mark.parametrize(
    ("games", "recorded", "corrections", "want"),
    [
        pytest.param(
            [game(gm(1), *TRIO)],
            divisions(30, "Silver", "ann", "bob", "cat"),
            {},
            [{"division": "Grandmaster", "source": "name"}],
            id="a named division is never replaced by a record",
        ),
        pytest.param(
            [game("International S16", *TRIO, group="Gold 2")],
            divisions(16, "Grandmaster", "ann", "bob", "cat"),
            {},
            [{"division": "Gold", "group": "Gold 2", "source": "cge"}],
            id="a game named without a division takes CGE's group",
        ),
        pytest.param(
            [game("Royal League Stage 10 - Duke 2 game 14", ("ann", 90), ("bob", 80), catalogue="royal_league",
                  season="10", group="Duke 2")],
            {},
            {},
            [{"series": "royal_league", "season": 10, "division": "Duke", "group": "Duke 2", "source": "cge"}],
            id="a Royal League game its name does not place takes the catalogue's season and group",
        ),
        pytest.param(
            [game(f"Royal League Stage 10 - {group} game 1", ("ann", 90), ("bob", 80), catalogue="royal_league",
                  season="10", group=group, stage="3-way tiebreak") for group in ("Emperor, pl.5-7", "Best Duke", "Decider")],
            {},
            {},
            [{"division": "Emperor", "group": "Emperor, pl.5-7", "tiebreak": True, "in_records": True},
             {"division": "Duke", "group": "Best Duke", "tiebreak": True, "in_records": False},
             {"division": None, "group": None, "tiebreak": True}],
            id="a tiebreak its name does not place takes the division its CGE group names",
        ),
        pytest.param(
            [game("International Championship Stage 1 - Wood 7 game 3", ("ann", 90), ("bob", 80),
                  catalogue="international", season="10", group="Wood 7")],
            {},
            {},
            [{"series": "international", "season": 10, "division": "Wood", "group": "Wood 7", "source": "cge"}],
            id="an International game its name does not place takes the catalogue's season and group",
        ),
        pytest.param(
            [game(name, *TRIO) for name in ("World Championship 2027 Stage 1 - Group 12 game 3", "World Championship 2026 Stage 8 game 1")],
            {},
            {},
            [{"series": "worlds", "season": 2027}, {"series": "worlds", "season": 2026}],
            id="a World Championship game named as CGE names its tournament is of that edition",
        ),
        pytest.param(
            [game("Worlds 2025 Stage 2 - Upper 107", *TRIO, group="Upper 107")],
            {},
            {},
            [{"division": None, "source": None}],
            id="a World Championship group is not a division",
        ),
        pytest.param(
            [game(im(1), *TRIO), game(im(1, 7), *TRIO)],
            {},
            {("intermezzo", 8): 7, ("intermezzo", 7): None},
            [{"season": 7, "name_season": 8}, {"season": None, "name_season": 7, "division": None}],
            id="a corrected season moves the results, not the name",
        ),
        pytest.param(
            [game(im(1), *TRIO), game(im(1, 12, "Grandmaster 1"), *TRIO),
             game(im(1, 12, "Master 1 - Grandmaster"), *TRIO)],
            {},
            {},
            [{"in_records": True}, {"in_records": True}, {"in_records": False}],
            id="records keep Grandmaster 1 and leave out Master 1",
        ),
        pytest.param(
            # Upstream's records take names with Stage 4, Final, Upper or Lower.
            [game(name, ("ann", 300), ("bob", 80))
             for name in ("Worlds 2024 Stage 4", "Worlds 2025 Stage 6 - Lower 1 game 3", "Worlds 2 - finals game 1",
                          "Worlds 2025 Stage 1 - game 1", "Worlds 2025 Stage 8 - game 1")],
            {},
            {},
            [{"in_records": True}, {"in_records": True}, {"in_records": True}, {"in_records": False},
             {"in_records": False}],
            id="only a World Championship's late stages are records",
        ),
        pytest.param(
            [game("International S20", *TRIO), game("International S20", ("dan", 90), ("eve", 80), ("fay", 70))],
            {**divisions(20, "Grandmaster", "ann", "bob", "cat"), **divisions(20, "Platinum", "dan", "eve", "fay")},
            {},
            [{"in_records": True}, {"in_records": False}],
            id="a recorded top division game is a single game record",
        ),
        pytest.param(
            [game("International S20", *TRIO, group="Grandmaster"),
             game("International S20", ("dan", 90), ("eve", 80), ("fay", 70), group="Platinum 1")],
            {},
            {},
            [{"in_records": True}, {"in_records": False}],
            id="a CGE top division game is a single game record",
        ),
    ],
)  # fmt: skip
def test_a_game_is_placed_by_its_name_then_cge_then_the_record(
    games, recorded, corrections, want
):
    rules, _ = rules_from(settings())

    placed = classify(games, recorded, corrections, rules)

    assert [{k: g[k] for k in w} for g, w in zip(placed, want, strict=True)] == want


def test_a_season_without_divisions_uses_the_recorded_ones():
    top = game("International S20", *TRIO)
    other = game("International S20", ("ann", 90), ("dan", 80), ("cat", 70))

    r = results(top, other, recorded=divisions(20, "Grandmaster", "ann", "bob", "cat"))

    assert (at(r, top)["division"], at(r, top)["source"]) == ("Grandmaster", "recorded")
    # dan is not recorded, so that game's division is unknown.
    assert (at(r, other)["division"], at(r, other)["season"]) == (None, 20)
    assert standings(r, 20) == [("ann", 1, 5.0), ("bob", 2, 2.0), ("cat", 3, 0.0)]


def test_the_board_counts_top_division_podiums():
    # A World Champion is WC only on the World Championship's board.
    four = ("Willow_Tree", 90), ("ann", 80), ("bob", 70), ("cat", 60)

    r = results(
        game(gm(1, 30), *four),
        game(gm(1, 31), *four),
        game(
            "International S31 - Gold 1 game 1", ("dan", 90), ("eve", 80), ("fay", 70)
        ),
        official=placements("worlds", 2023, "Final", "Willow_Tree"),
    )

    assert board(r, "international", "title") == {
        "Willow_Tree": (2, 0, 0, 12.0, "GM"),
        "ann": (0, 2, 0, 6.0, "M"),
        "bob": (0, 0, 2, 2.0, "M"),
    }


def test_season_records_split_a_tied_places_points():
    # Tied players share their places' points and the better place; only seasons of at least 6 games count.
    games = [
        game(gm(n), ("ann", 90), ("bob", 90), ("cat", 70), ("dan", 60), day=date(2025, 7, n))
        for n in range(1, 7)
    ]  # fmt: skip
    games.append(game(gm(7), ("ann", 90), ("eve", 80), ("fay", 70), day=date(2025, 7, 9)))  # fmt: skip

    r = results(*games)

    assert season_records(r) == [
        ("ann", 30, 32.0, 7, [7, 0, 0, 0], date(2025, 7, 9)),
        ("bob", 30, 27.0, 6, [6, 0, 0, 0], date(2025, 7, 6)),
        ("cat", 30, 6.0, 6, [0, 0, 6, 0], date(2025, 7, 6)),
        ("dan", 30, 0.0, 6, [0, 0, 0, 6], date(2025, 7, 6)),
    ]


def test_season_records_need_the_fewest_games_the_series_sets():
    games = [game(gm(n), *TRIO, day=date(2025, 7, n)) for n in range(1, 7)]
    games.append(game(gm(7), ("ann", 90), ("bob", 80), ("dan", 70), day=date(2025, 7, 9)))  # fmt: skip

    r = results(*games, international={"record_min_games": 7})

    assert [x[0] for x in season_records(r)] == ["ann", "bob"]


def test_season_records_take_a_recorded_top_division():
    games = []
    for n in range(1, 7):
        games.append(game("International S20", *TRIO, day=date(2021, 1, n)))
        games.append(game("International S20", ("dan", 90), ("eve", 80), ("fay", 70), day=date(2021, 1, n)))  # fmt: skip
    recorded = {**divisions(20, "Grandmaster", "ann", "bob", "cat"), **divisions(20, "Platinum", "dan", "eve", "fay")}  # fmt: skip

    r = results(*games, recorded=recorded)

    assert [x[:4] for x in season_records(r)] == [
        ("ann", 20, 30.0, 6),
        ("bob", 20, 12.0, 6),
        ("cat", 20, 0.0, 6),
    ]


def test_season_records_name_the_division_their_games_were_in():
    games = []
    for n in range(1, 7):
        games.append(game("International S5", *TRIO, day=date(2018, 1, n)))
        games.append(game(gm(n), *TRIO, day=date(2025, 7, n)))
    tops = {"top_divisions": ["Grandmaster", "Division 1"], "divisions": [*LEAGUE, "Division 1"],
            "division_tiers": [1, 1, 2, 3, 4, 5, 6, 7, 1]}  # fmt: skip

    r = results(
        *games,
        recorded=divisions(5, "Division 1", "ann", "bob", "cat"),
        international=tops,
    )

    got = {season: rec["division"] for records in r.season_records.values() for (season, _), rec in records.items()}  # fmt: skip
    assert got == {5: "Division 1", 30: "Grandmaster"}


def test_season_records_count_the_corrected_season():
    games = [game(im(n), *TRIO, day=date(2020, 8, n)) for n in range(1, 7)]

    r = results(*games, corrections={("intermezzo", 8): 7})

    assert season_records(r)[0][:5] == ("ann", 7, 30.0, 6, [6, 0, 0])


def test_season_records_leave_out_a_left_out_seasons_games():
    games = [game(im(n, 7), *TRIO, day=date(2020, 5, n)) for n in range(1, 7)]

    r = results(*games, corrections={("intermezzo", 7): None})

    assert season_records(r) == []


def test_royal_league_season_records_are_wins_draws_losses():
    games = [game(rl(n), ("ann", 90), ("bob", 80), day=date(2026, 7, n)) for n in range(1, 5)]  # fmt: skip
    games.append(game(rl(5), ("ann", 90), ("bob", 90), day=date(2026, 7, 5)))

    got = {x[0]: x for x in season_records(results(*games))}

    assert got["ann"][:5] == ("ann", 9, 9.0, 5, [4, 1, 0])
    assert got["bob"][:5] == ("bob", 9, 1.0, 5, [0, 1, 4])


def test_world_championship_games_make_no_season_records():
    games = [game(f"Worlds 2025 Stage 6 - Lower 1 game {n}", ("ann", 300), ("bob", 80)) for n in range(1, 8)]  # fmt: skip

    assert season_records(results(*games)) == []


def test_official_placements_replace_the_derived_podium_on_the_board():
    r = results(
        game(im(1, 30), *TRIO),
        official=[
            *placements("intermezzo", 30, "Grandmaster", "cat", "bob", "ann", points=[9, 4, 1]),
            *placements("intermezzo", 31, "Grandmaster", "dan", "ann", "eve", points=[21, 17, 15]),
        ],
    )  # fmt: skip

    assert board(r, "intermezzo", "first_season") == {
        "cat": (1, 0, 0, 9.0, 30),
        "bob": (0, 1, 0, 4.0, 30),
        "ann": (0, 1, 1, 18.0, 30),
        "dan": (1, 0, 0, 21.0, 31),
        "eve": (0, 0, 1, 15.0, 31),
    }
    # The derived standings stay as the matches give them.
    assert standings(r, 30) == [("ann", 1, 5.0), ("bob", 2, 2.0), ("cat", 3, 0.0)]


def test_official_placements_without_points_count_their_medals_and_no_points():
    r = results(
        official=placements("intermezzo", 30, "Grandmaster", "ann", "bob", "cat")
    )

    assert board(r, "intermezzo") == {
        "ann": (1, 0, 0, 0.0),
        "bob": (0, 1, 0, 0.0),
        "cat": (0, 0, 1, 0.0),
    }


def test_royal_league_boards_score_medals_and_order_by_first_medal():
    r = results(
        official=[
            *placements("royal_league", 1, "Emperor", "ann", "bob", "cat"),
            *placements("royal_league", 2, "Emperor", "ann", "dan", "bob"),
        ]
    )

    assert board(r, "royal_league", "first_season") == {
        "ann": (2, 0, 0, 20.0, 1),
        "bob": (0, 1, 1, 7.0, 1),
        "cat": (0, 0, 1, 2.0, 1),
        "dan": (0, 1, 0, 5.0, 2),
    }


def set_in_admin(series, season, *placed):
    """Returns a league season's podium as admin sets it, from (place, player name) pairs."""
    return [
        {"series": series, "season": season, "place": place, "player_id": player(name).id, "name": name}
        for place, name in sorted(placed)
    ]  # fmt: skip


@pytest.mark.parametrize(
    ("recorded", "admin", "want"),
    [
        pytest.param(
            [],
            [(1, "ann"), (2, "bob"), (2, "cat"), (2, "dan")],
            {"ann": (1, 0, 0), "bob": (0, 1, 0), "cat": (0, 1, 0), "dan": (0, 1, 0)},
            id="a shared second place gives each player a silver",
        ),
        pytest.param(
            ["bob", "cat", "dan"],
            [(1, "dan"), (2, "ann")],
            {"dan": (1, 0, 0), "ann": (0, 1, 0)},
            id="admin's podium replaces a recorded one",
        ),
    ],
)
def test_a_podium_set_in_admin_makes_a_league_seasons_podium(recorded, admin, want):
    r = results(
        game(rl(1), ("ann", 90), ("bob", 90)),
        game(rl(2), ("cat", 90), ("dan", 90)),
        official=placements("royal_league", 9, "Emperor", *recorded),
        league_podiums=set_in_admin("royal_league", 9, *admin),
    )

    assert medals(r, "royal_league") == want


def test_tiebreak_games_stay_out_of_standings_but_in_records():
    regular = game(rl(1), ("ann", 90), ("bob", 80))
    tiebreak = game("RL_tb_09 - Emperor pl.1-2 game 1", ("bob", 300), ("ann", 80))

    r = results(regular, tiebreak)

    assert (at(r, tiebreak)["tiebreak"], at(r, tiebreak)["in_records"]) == (True, True)
    assert (at(r, regular)["tiebreak"], at(r, regular)["in_records"]) == (False, True)
    assert standings(r, 9) == [("ann", 1, 2.0), ("bob", 2, 0.0)]


def test_a_game_in_a_tiebreak_stage_is_a_playoff_whatever_its_name():
    level = game(rl(1), ("ann", 90), ("bob", 90))
    playoff = game(rl(1, group="Emperor, pl.1-2"), ("bob", 300), ("ann", 80), stage="Tiebreak")  # fmt: skip

    r = results(level, playoff)

    assert at(r, playoff)["tiebreak"] is True
    assert standings(r, 9) == [("bob", 1, 1.0), ("ann", 2, 1.0)]


def positions(r, series):
    return [(b["player"].name, n, b["title"]) for n, b in enumerate(r.boards[series], start=1)]  # fmt: skip


def test_boards_are_numbered_in_upstream_order():
    r = results(
        game(gm(1), ("bob", 90), ("ann", 80), ("cat", 70)),
        official=[
            *placements("worlds", 2024, "Final", "Marten_Fisher", "flicker"),
            *placements("worlds", 2025, "Final", "alder440", "Grebe"),
        ],
    )

    assert positions(r, "international") == [("bob", 1, "GM"), ("ann", 2, "M"), ("cat", 3, "M")]  # fmt: skip
    assert positions(r, "worlds") == [
        ("alder440", 1, "WC"),
        ("Marten_Fisher", 2, "WC"),
        ("Grebe", 3, "GM"),
        ("flicker", 4, "GM"),
    ]


LOWER = "International S30 - Master 1 game 1"
FOUR = ("ann", 90), ("bob", 80), ("cat", 70), ("dan", 60)


def record_dates(r):
    """The finish dates on the Grandmaster season records."""
    return {
        x["finish_date"]
        for x in r.records
        if not x["career"] and x["tournament"] == "International Championship" and x["division"] == "Grandmaster"
    }  # fmt: skip


@pytest.mark.parametrize(
    ("left", "state", "dated", "podium", "finish"),
    [
        pytest.param(gm(7), "running", False, False, "2024-01-01", id="top division still to play"),
        pytest.param(gm(7), "running", True, True, "2024-02-01", id="top division still to play, recorded finish date"),
        pytest.param(LOWER, "running", False, True, "2024-01-01", id="lower division still to play"),
        pytest.param(LOWER, "running", True, True, "2024-02-01", id="lower division still to play, recorded finish date"),
        pytest.param(LOWER, "played", False, True, "2024-01-20", id="nothing left"),
    ],
)  # fmt: skip
def test_a_seasons_podium_waits_for_its_top_division_and_its_finish_date_for_every_game(
    left, state, dated, podium, finish
):
    lower = ("eve", 0), ("fay", 0), ("gus", 0), ("hal", 0)
    games = [game(gm(n), *FOUR) for n in range(1, 7)]
    games.append(game("International S30 - Master 1 game 2", *lower, day=date(2024, 1, 20)))  # fmt: skip
    if state == "played":
        games.append(game(left, *lower))

    r = results(
        *games,
        waiting=[]
        if state == "played"
        else [unplayed(left, "eve", "fay", "gus", "hal")],
        dates={("international", 30): "2024-02-01"} if dated else {},
    )

    want = (
        ({"ann": (1, 0, 0), "bob": (0, 1, 0), "cat": (0, 0, 1)}, {"ann": "gold", "bob": "silver", "cat": "bronze"}, 4)
        if podium
        else ({}, {}, 0)
    )  # fmt: skip
    assert medals_and_records(r) == want
    assert [p for p, _, _ in standings(r, 30)][:4] == ["ann", "bob", "cat", "dan"]
    assert {x[10] for x in r.standings} == {podium}
    assert record_dates(r) == {finish}


def open_group(group, catalogue="international", season="30", stage=""):
    """Returns a group CGE has not finished, as derive_tournaments reads it: it names no game and no player."""
    return {"match_id": None, "tournament": "", "group_label": group, "players": [], "player_ids": [],
            "catalogue_slug": catalogue, "catalogue_season": season, "catalogue_stage": stage}  # fmt: skip


@pytest.mark.parametrize(
    ("group", "podium"),
    [
        pytest.param("Grandmaster", False, id="the top division's"),
        pytest.param("Master 2", True, id="a lower division's"),
    ],
)
def test_a_seasons_podium_waits_for_a_top_division_group_cge_has_not_finished(
    group, podium
):
    games = [game(gm(n), *FOUR) for n in range(1, 7)]

    r = results(*games, waiting=[open_group(group)])

    assert bool(medals_and_records(r)[0]) == podium
    assert {x[10] for x in r.standings} == {podium}


@pytest.mark.parametrize(
    ("playoff", "podium"),
    [
        pytest.param(unplayed("RL_tb_s09 - Emperor pl.1-2 game 1", "cat", "dan"), False, id="the top division's"),
        pytest.param(unplayed("RL_tb_s09 game 1", "cat", "dan"), False, id="one naming no division"),
        pytest.param(unplayed("RL_tb_s09 - Knight 1 game 1", "cat", "dan"), True, id="a lower division's"),
        pytest.param(open_group("Emperor, pl.1-2", "royal_league", "9", "2-way tiebreak"), False,
                     id="the top division's, as CGE names its group"),
        pytest.param(open_group("Marquess 1, pl.1-3", "royal_league", "9", "3-way tiebreak"), True,
                     id="a lower division's, as CGE names its group"),
    ],
)  # fmt: skip
def test_a_royal_league_podium_waits_for_a_playoff_that_could_decide_it(
    playoff, podium
):
    games = [game(rl(n), ("ann", 90), ("bob", 80)) for n in range(1, 4)]

    r = results(*games, waiting=[playoff])

    assert {x[10] for x in r.standings if x[1] == "royal_league"} == {podium}


def test_a_season_waits_for_a_game_only_the_catalogue_places():
    games = [game(gm(n), *FOUR, group="Grandmaster", season="30") for n in range(1, 7)]
    left = unplayed("International Championship Stage 9 - Grandmaster game 7", "ann", "bob", "cat", "dan",
                    catalogue="international", season="30", group="Grandmaster")  # fmt: skip

    assert medals_and_records(results(*games, waiting=[left])) == ({}, {}, 0)


def test_a_finished_season_without_a_date_is_dated_by_its_last_game():
    games = [game(gm(n), *FOUR, day=date(2024, 1, n)) for n in range(1, 7)]
    games.append(game("International S30 - Gold game 1", ("eve", 90), ("fay", 80), ("gil", 70), day=date(2024, 2, 9)))  # fmt: skip

    assert record_dates(results(*games)) == {"2024-02-09"}


@pytest.mark.parametrize(
    ("source", "recorded", "want"),
    [
        ("top_divisions", False, {"ann", "bob", "cat"}),
        ("recorded", False, set()),
        ("recorded", True, {"dan", "eve", "fay"}),
        ("none", True, set()),
    ],
)
def test_a_leagues_podium_source_decides_its_podium(source, recorded, want):
    r = results(
        game(gm(1), *TRIO),
        official=placements("international", 30, "Grandmaster", "dan", "eve", "fay") if recorded else (),
        international={"podium_source": source},
    )  # fmt: skip

    assert set(board(r, "international")) == want


def a_final(season=2025):
    """Returns a World Championship season's last two stages as played games, and its final: the last stage's
    games' seats, scored 4p 6/3/1/0, 3p 5/2/0, 2p 4/0."""

    def stage(n, *scores):
        return game(f"Worlds {season} Stage {n} - Final", *scores, catalogue="worlds", season=str(season),
                    stage=f"Stage {n}")  # fmt: skip

    earlier = stage(7, *FOUR)
    final = [
        stage(8, ("bob", 90), ("ann", 80), ("cat", 70), ("dan", 60)),
        stage(8, ("cat", 90), ("bob", 80), ("ann", 70)),
        stage(8, ("bob", 90), ("dan", 80)),
    ]
    return [earlier, *final], {season: [seats_of(g) for g in final]}


def set_for_worlds(season, *placed):
    """Returns a World Championship season's places as admin sets them, from (place, player name) pairs."""
    return [{"season": season, "place": place, "player_id": player(name).id, "name": name}
            for place, name in sorted(placed)]  # fmt: skip


def test_a_world_championships_final_gives_its_standings_and_title():
    games, finals = a_final()

    r = results(*games, finals=finals, worlds={"podium_source": "final_stage"})

    final = [(x[5].name, x[6], x[7]) for x in r.standings if x[1] == "worlds" and x[3] == "Final"]  # fmt: skip
    assert final == [
        ("bob", 1, 12.0),
        ("cat", 2, 6.0),
        ("ann", 3, 3.0),
        ("dan", 4, 0.0),
    ]
    assert world_titles(r) == {"bob": 1}


@pytest.mark.parametrize(
    ("recorded", "want"),
    [
        pytest.param({}, "2025-11-12", id="the day of the final's last game"),
        pytest.param(
            {("worlds", 2025): "2025-12-15"},
            "2025-12-15",
            id="a recorded date comes first",
        ),
    ],
)
def test_a_world_championships_podium_is_dated_by_its_final(recorded, want):
    games, finals = a_final()

    r = results(*games, finals=finals, final_days={2025: "2025-11-12"}, dates=recorded,
                worlds={"podium_source": "final_stage"})  # fmt: skip

    assert {
        x["finish_date"] for x in r.records if x["division"] == "Championship Final"
    } == {want}


@pytest.mark.parametrize(
    ("source", "recorded", "want"),
    [
        ("final_stage", False, {"bob": 1}),
        ("final_stage", True, {"dan": 1}),
        ("recorded", False, {}),
        ("recorded", True, {"dan": 1}),
        ("none", True, {}),
    ],
)
def test_the_world_championships_podium_source_decides_its_podium(
    source, recorded, want
):
    games, finals = a_final()

    r = results(
        *games,
        finals=finals,
        official=placements("worlds", 2025, "Final", "dan", "ann", "cat")
        if recorded
        else (),
        worlds={"podium_source": source},
    )

    assert world_titles(r) == want


@pytest.mark.parametrize(
    ("source", "recorded", "admin", "want"),
    [
        pytest.param("final_stage", (), [(1, "dan")], {"dan": "WC", "cat": "WCS", "ann": "WCB"},
                     id="admin's champion over the final's"),
        pytest.param("recorded", ("dan", "ann", "cat"), [(2, "bob")], {"dan": "WC", "bob": "WCS", "cat": "WCB"},
                     id="admin's second over the recorded one"),
        pytest.param("final_stage", ("dan",), [(3, "bob")], {"dan": "WC", "cat": "WCS", "bob": "WCB"},
                     id="each place from the first source that has it"),
        pytest.param("final_stage", ("dan", "ann", "cat"), [(1, "ann"), (2, "dan"), (3, "bob")],
                     {"ann": "WC", "dan": "WCS", "bob": "WCB"}, id="admin's podium over a recorded one"),
    ],
)  # fmt: skip
def test_each_world_championship_place_comes_from_admin_then_recorded_then_the_final(
    source, recorded, admin, want
):
    games, finals = a_final()

    r = results(
        *games,
        finals=finals,
        official=placements("worlds", 2025, "Final", *recorded),
        worlds_podiums=set_for_worlds(2025, *admin),
        worlds={"podium_source": source},
    )

    medal = {(1, 0, 0): "WC", (0, 1, 0): "WCS", (0, 0, 1): "WCB"}
    assert {p: medal[m] for p, m in medals(r, "worlds").items()} == want


def test_a_shared_place_gives_no_medal_until_a_ruling():
    games = [
        game(gm(1), ("ann", 100), ("bob", 90), ("cat", 80)),
        game(gm(2), ("bob", 100), ("ann", 90), ("cat", 80)),
    ]

    shared = medals_and_records(results(*games))[:2]
    ruling = placements("international", 30, "Grandmaster", "bob", "ann", "cat")
    ruled = medals_and_records(results(*games, official=ruling))[:2]

    assert shared == ({"cat": (0, 0, 1)}, {"cat": "bronze"})
    assert ruled == (
        {"bob": (1, 0, 0), "ann": (0, 1, 0), "cat": (0, 0, 1)},
        {"bob": "gold", "ann": "silver", "cat": "bronze"},
    )


def test_a_season_with_official_placements_counts_no_derived_top_division():
    r = results(
        game("International S30 - Diamond game 1", *TRIO),
        official=placements("international", 30, "Grandmaster", "dan", "eve", "fay"),
    )

    assert medals_and_records(r)[:2] == (
        {"dan": (1, 0, 0), "eve": (0, 1, 0), "fay": (0, 0, 1)},
        {"dan": "gold", "eve": "silver", "fay": "bronze"},
    )


# ---- What only the database shows: the queries, the view that scores a seat, and the writes.


@pytest.fixture
def add_match(add_match):
    """The shared add_match, placing a game in the series its name says, so its seats take that series' points."""

    def add(*players, tournament="T", placed="rated", **kw):
        if placed == "rated":
            placed = next(
                (slug for prefix, slug in SERIES_OF if tournament.startswith(prefix)),
                placed,
            )
        return add_match(*players, tournament=tournament, placed=placed, **kw)

    return add


def of_series(slug):
    return f"(SELECT series_id FROM series WHERE slug = '{slug}')"


def test_series_rules_reads_each_series_settings(conn):
    results_series(conn)
    conn.execute(f"UPDATE settings SET points_3p = '{{9,1,0}}' WHERE series_id = {of_series('international')}")  # fmt: skip
    conn.execute("UPDATE series SET top_divisions = '{Gold}', record_min_games = 7 WHERE slug = 'international'")  # fmt: skip
    conn.execute(f"UPDATE settings SET points_2p = '{{1,0}}' WHERE series_id = {of_series('worlds')}")  # fmt: skip
    conn.execute("UPDATE series SET slug = 'kings_league' WHERE slug = 'royal_league'")

    rules, final = series_rules(conn)

    international = rules["international"]
    assert (international.points[3], international.top_divisions, international.record_min_games) == (
        [9, 1, 0],
        {"Gold"},
        7,
    )  # fmt: skip
    assert final.points[2] == [1, 0]
    # A rule set belongs to the series that holds it, whatever its slug.
    assert set(rules) == {"international", "intermezzo", "kings_league", "worlds"}


def test_a_series_without_a_settings_row_has_no_points(conn):
    results_series(conn)
    conn.execute(f"DELETE FROM settings WHERE series_id = {of_series('intermezzo')}")

    with pytest.raises(SeriesRulesMissing, match="intermezzo has no points"):
        series_rules(conn)


@pytest.fixture
def worlds_game(conn, add_match, move_last_game):
    """Returns a function that adds a game to a World Championship season's stage, its CGE tournament in status."""
    results_series(conn)

    def add(
        season,
        stage,
        cge_season,
        status,
        *players,
        total=None,
        ended=None,
        stage_ended=None,
        group=None,
    ):
        cge = 9000 + season
        conn.execute(
            "INSERT INTO cge_tournaments (cge_tournament, name, status, stages_total, finished) "
            "VALUES (%s, %s, %s, %s, %s) ON CONFLICT (cge_tournament) DO UPDATE SET status = excluded.status",
            (cge, f"World Championship {season}", status, total, ended),
        )
        t = conn.execute(
            "INSERT INTO series (slug, name) VALUES ('worlds', 'World Championship') "
            "ON CONFLICT (slug) DO UPDATE SET slug = excluded.slug RETURNING series_id"
        ).fetchone()["series_id"]
        se = conn.execute(
            "INSERT INTO tournaments (series_id, label) VALUES (%s, %s) "
            "ON CONFLICT (series_id, label) DO UPDATE SET label = excluded.label RETURNING tournament_id",
            (t, str(season)),
        ).fetchone()["tournament_id"]
        conn.execute(
            "INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) VALUES (%s, %s, %s, %s) "
            "ON CONFLICT (tournament_id, label) DO NOTHING",
            (se, stage, cge, cge_season),
        )
        add_match(*players, tournament=f"Worlds {season} {stage} - Final", placed=None)
        move_last_game("worlds", label=str(season), stage=stage)
        conn.execute(
            "WITH g AS (UPDATE groups SET cge_state = %s WHERE group_id = (SELECT group_id FROM games "
            "WHERE game_id = (SELECT max(game_id) FROM games)) RETURNING stage_id) "
            "UPDATE stages SET cge_finished_at = %s WHERE stage_id = (SELECT stage_id FROM g)",
            (group, stage_ended),
        )
        conn.commit()

    return add


def test_worlds_finals_gives_only_a_finished_championships_last_stage(
    conn, worlds_game
):
    worlds_game(2025, "Stage 7", 7, "finished", *FOUR)
    worlds_game(2025, "Stage 8", 8, "finished", ("bob", 90), ("dan", 80))
    worlds_game(2024, "Stage 8", 8, "running", ("ann", 90), ("cat", 80))

    finals = worlds_finals(conn)

    assert {
        season: [[(s.player.name, s.points) for s in seats] for seats in games]
        for season, games in finals.items()
    } == {2025: [[("bob", 4.0), ("dan", 0.0)]]}


def test_worlds_finals_gives_a_final_cge_has_finished_before_it_finishes_the_championship(
    conn, worlds_game
):
    done = datetime(2031, 12, 10, 21, 0, tzinfo=UTC)
    final = ("ann", 90), ("cat", 80)
    worlds_game(2031, "Stage 8", 8, "running", *final, ended=done)
    worlds_game(2032, "Stage 8", 8, "running", *final, total=8, stage_ended=done)
    worlds_game(2033, "Stage 8", 8, "running", *final, total=8, group="finished")
    worlds_game(2034, "Stage 8", 8, "running", *final, total=8, group="running")
    worlds_game(
        2035,
        "Stage 7",
        7,
        "running",
        *final,
        total=8,
        stage_ended=done,
        group="finished",
    )
    worlds_game(
        2036, "Stage 8", 8, "running", *final, stage_ended=done, group="finished"
    )

    finals = worlds_finals(conn)

    # 2031: CGE's finish time for the tournament; 2032: for its last stage; 2033: the last stage's group finished.
    # Not 2034 (the group is being played), 2035 (not the last stage) or 2036 (the number of stages is not known).
    assert sorted(finals) == [2031, 2032, 2033]
    assert sorted(worlds_final_days(conn)) == [2031, 2032, 2033]


def test_the_facts_count_as_unplayed_a_group_cge_has_not_finished_in_a_stage_it_has_not_finished(
    conn,
):
    results_series(conn)

    def stage(season, ended, *groups):
        st = conn.execute(
            "WITH t AS (INSERT INTO tournaments (series_id, label) SELECT series_id, %s FROM series "
            "WHERE slug = 'international' RETURNING tournament_id) "
            "INSERT INTO stages (tournament_id, label, cge_finished_at) SELECT tournament_id, '', %s FROM t "
            "RETURNING stage_id",
            (season, ended),
        ).fetchone()["stage_id"]
        for name, state in groups:
            conn.execute(
                "INSERT INTO groups (stage_id, name, cge_state) VALUES (%s, %s, %s)", (st, name, state)
            )  # fmt: skip

    stage(
        "30",
        None,
        ("Grandmaster", "running"),
        ("Master 1", "finished"),
        ("Master 2", None),
    )
    stage("29", datetime(2031, 3, 9, 20, 0, tzinfo=UTC), ("Grandmaster", "running"))

    waiting = [
        (u["catalogue_slug"], u["catalogue_season"], u["group_label"])
        for u in load_facts(conn, run_id=0).unplayed
    ]

    assert waiting == [("international", "30", "Grandmaster")]


def test_game_lines_gives_each_seat_its_game_points(conn, add_match):
    results_series(conn)
    conn.execute(f"UPDATE settings SET points_3p = '{{9,1,0}}' WHERE series_id = {of_series('international')}")  # fmt: skip
    add_match(("ann", 90), ("bob", 80), ("cat", -5), tournament=gm(1))
    add_match(("ann", 90), ("bob", 80), tournament=im(1, 23, "Platinum 1"))
    add_match(("ann", 90), ("bob", 90), ("cat", -5), tournament=im(2))
    conn.execute(
        "INSERT INTO settings (tournament_id, timeout_penalty) SELECT tournament_id, -1 FROM tournaments "
        "JOIN series USING (series_id) WHERE slug = 'intermezzo'"
    )

    points = {r["name"]: r["game_points"] for r in conn.execute("SELECT name, game_points FROM game_lines")}  # fmt: skip

    assert points == {
        gm(1): [
            9,
            1,
            0,
        ],  # the series' points per place; a timeout costs nothing without a rule
        im(1, 23, "Platinum 1"): [
            5,
            2,
        ],  # short of players: the top of the 3-player table
        im(2): [
            3.5,
            3.5,
            -1,
        ],  # a shared place shares its places' points; the season's timeout penalty
    }


def test_a_group_counts_the_tournaments_the_catalogue_places_in_it_at_each_run(
    conn, add_match
):
    results_series(conn)
    add_match(
        ("ann", 90),
        ("bob", 80),
        tournament="Wimbledon 2025 - game 1",
        placed="spring_open",
    )
    add_match(
        ("ann", 90),
        ("bob", 80),
        tournament="Wimbledon 2025 - game 2",
        placed="spring_open",
    )
    conn.execute(
        "INSERT INTO series (slug, name, kind, is_group) VALUES ('slams', 'Slams', 'cup', true)"
    )

    def figures_after(sql):
        conn.execute(sql)
        run = new_run(conn)
        derive_tournaments(conn=conn, run_id=run)
        return conn.execute(
            "SELECT games, editions FROM tournament_series WHERE run_id = %s AND series = 'slams'",
            (run,),
        ).fetchall()

    moved_in = "UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = 'slams') WHERE slug = 'spring_open'"  # fmt: skip
    assert figures_after(moved_in) == [{"games": 2, "editions": 1}]
    assert (
        figures_after("UPDATE series SET parent_id = NULL WHERE slug = 'spring_open'")
        == []
    )


WRITTEN = (
    "tournament_games", "tournament_standings", "tournament_boards", "tournament_season_records",
    "tournament_series", "tournament_legends", "tournament_achievements", "tournament_records",
    "player_titles", "player_peak_titles", "player_yearly_titles",
)  # fmt: skip


def test_a_run_derives_its_tournament_results_and_titles_from_the_database(
    conn, add_match, run_id, place
):
    results_series(conn)
    for n in range(1, 7):
        add_match(("cat", 90), ("Ann", 80), ("bob", 70), tournament=gm(n), day=date(2025, 6, n))  # fmt: skip
    add_match(("cat", -5), ("Ann", -5), ("bob", -5), tournament=gm(7), state="never_played")  # fmt: skip
    add_match(("cat", 90), ("Ann", 80), ("bob", 70), tournament=gm(1, 29), day=date(2024, 6, 1))  # fmt: skip
    place("worlds", 2024, "Final", "zed", "Ann")
    place("worlds", 2025, "Final", "Ann", "zed", "cat")
    place("nations_league", 10, "Apple", "Dahlia")

    derive_tournaments(conn=conn, run_id=run_id)
    derive_tournament_badges(conn=conn, run_id=run_id)

    def rows(sql):
        return [tuple(r.values()) for r in conn.execute(sql, (run_id,)).fetchall()]

    empty = [t for t in WRITTEN if not rows(f"SELECT 1 FROM {t} WHERE run_id = %s")]
    assert empty == []
    # A game never played gives no points, place or game.
    assert rows(
        "SELECT name, place, points, games FROM tournament_standings JOIN players USING (player_id) "
        "WHERE run_id = %s AND season = 30 ORDER BY place"
    ) == [("cat", 1, 30.0, 6), ("Ann", 2, 12.0, 6), ("bob", 3, 0.0, 6)]
    # The placements of a series the engine does not derive are left alone.
    on_a_board = rows("SELECT DISTINCT name FROM tournament_boards JOIN players USING (player_id) WHERE run_id = %s")  # fmt: skip
    assert sorted(on_a_board) == [("Ann",), ("bob",), ("cat",), ("zed",)]
    assert rows("SELECT title FROM player_titles JOIN players USING (player_id) WHERE run_id = %s AND name = 'Ann'") == [("WC",)]  # fmt: skip
    # A World Championship podium holds its title in its year, over the division played that year.
    assert rows(
        "SELECT year, title FROM player_yearly_titles JOIN players USING (player_id) "
        "WHERE run_id = %s AND name = 'Ann' ORDER BY year"
    ) == [(2024, "WCS"), (2025, "WC")]
    # A year keeps its best title by the ranking: a top-division win (SGM) over a World Championship bronze.
    assert rows(
        "SELECT year, title FROM player_yearly_titles JOIN players USING (player_id) "
        "WHERE run_id = %s AND name = 'cat' ORDER BY year"
    ) == [(2024, "SGM"), (2025, "SGM")]
    # A player's records are stored together, so their page reads few blocks.
    stored = rows("SELECT lower(p.name) FROM tournament_records r JOIN players p USING (player_id) WHERE r.run_id = %s ORDER BY r.ctid")  # fmt: skip
    assert len(stored) > 3
    assert stored == sorted(stored)
    # The tables are analysed, or the titles' query plans for an empty run.
    assert conn.execute("SELECT reltuples FROM pg_class WHERE relname = 'tournament_games'").fetchone()["reltuples"] >= 1  # fmt: skip


def test_the_grand_slams_board_counts_this_runs_worked_out_podiums_and_admins(
    conn, add_match
):
    results_series(conn)
    conn.execute(
        "INSERT INTO series (slug, name, kind, is_group) VALUES ('grand_slams', 'Slams', 'series', true)"
    )
    for slug in ("worked_cup", "admin_cup"):
        add_match(("Ann", 90), ("Bob", 80), day=date(2024, 1, 1), placed=slug)
        conn.execute(
            "UPDATE series SET kind = 'cup', parent_id = (SELECT series_id FROM series WHERE slug = 'grand_slams') "
            "WHERE slug = %s",
            (slug,),
        )
    run_id, other = new_run(conn), new_run(conn)
    for run, name in ((run_id, "Ann"), (other, "Bob")):
        conn.execute(
            "INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source) "
            "SELECT %s, 'worked_cup', '1', 1, player_id, '2024-01-01', 'final' FROM players WHERE name = %s",
            (run, name),
        )
    conn.execute(
        "INSERT INTO tournament_podium_overrides (tournament, season, place, player_id) "
        "SELECT 'admin_cup', '1', 1, player_id FROM players WHERE name = 'Bob'"
    )
    conn.commit()

    derive_tournaments(conn=conn, run_id=run_id)

    golds = conn.execute(
        "SELECT p.name, b.gold FROM tournament_boards b JOIN players p USING (player_id) "
        "WHERE b.run_id = %s AND b.series = 'grand_slams' ORDER BY p.name",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in golds] == [("Ann", 1), ("Bob", 1)]

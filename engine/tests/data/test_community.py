from collections import defaultdict
from datetime import date

import pytest

from tta_ratings_engine.data.community import (
    CommunityCodeMissing,
    CommunitySeasonUndated,
    Facts,
    best_eight,
    code_of,
    community_points,
    counted,
    derive_community,
    division,
    editions,
    eiffel_floor,
    event_code,
    place_points,
    ranked,
    round_name,
    round_points,
    rung_value,
    rungs,
    scored,
    table_for,
    wimbledon_round,
)
from tta_ratings_engine.data.players import Player

POINTS = {
    ("international", 2024): {("Wood", 2): 15},
    ("international", 2025): {("Wood", 2): 20, ("Grandmaster", 1): 1000},
}


def test_a_table_is_the_latest_from_or_before_the_edition():
    assert table_for(POINTS, "international", 2024) == {("Wood", 2): 15}
    assert table_for(POINTS, "international", 2026)[("Wood", 2)] == 20


def test_an_edition_before_every_table_takes_the_earliest():
    assert table_for(POINTS, "international", 2020) == {("Wood", 2): 15}


def test_a_tournament_without_a_table_has_none():
    assert table_for(POINTS, "wimbledon", 2025) == {}


WORLDS = {
    ("Stage 1", 4): 20,
    ("Stage 3", 0): 130,
    ("Stage 3", 2): 115,
    ("Stage 3", 4): 80,
    ("Stage 8", 1): 2500,
}


@pytest.mark.parametrize(
    ("group", "place", "upper", "want"),
    [
        ("Stage 3", 2, False, 115),  # listed
        ("Stage 1", 1, False, 20),  # not listed: the next place listed
        ("Stage 3", 3, False, 80),
        ("Stage 3", 4, True, 130),  # leaving from an Upper group: the "0" row
        ("Stage 3", 2, True, 130),
        ("Stage 8", 2, False, 0),  # nothing listed from here on
        ("Stage 5", 1, False, 0),  # no such group
    ],
)
def test_place_points(group, place, upper, want):
    assert place_points(WORLDS, group, place, upper=upper) == want


def test_an_upper_group_without_a_zero_row_scores_by_place():
    assert place_points(WORLDS, "Stage 1", 4, upper=True) == 20


@pytest.mark.parametrize(
    ("group", "want"),
    [("Bronze 12", "Bronze"), ("Grandmaster", "Grandmaster"), ("Silver 3", "Silver")],
)
def test_division(group, want):
    assert division(group) == want


@pytest.mark.parametrize(
    ("players", "want"),
    [
        (256, "R256"),
        (128, "R128"),
        (32, "R32"),
        (16, "QF"),
        (8, "SF"),
        (4, "Final"),
        (5, None),
    ],
)
def test_round_name_by_players_in_the_stage(players, want):
    assert round_name(players) == want


def test_wimbledon_rounds_count_back_from_the_final():
    stages = [1, 2, 3, 4, 5, 6, 7]
    assert [wimbledon_round(s, stages) for s in stages] == [
        "R1",
        "R2",
        "R3",
        "R4",
        "R5",
        "SF",
        "Final",
    ]


@pytest.mark.parametrize(
    ("group", "want"),
    [
        ("The Top", "The Top"),
        ("The Stairs", "The Stairs"),
        ("The Gardens", "Other"),
        ("1st Floor", "Other"),
    ],
)
def test_eiffel_floor(group, want):
    assert eiffel_floor(group) == want


def line(stage, group, place, player, points=10):
    return {
        "stage": stage,
        "group": group,
        "place": place,
        "player": player,
        "points": points,
    }


@pytest.mark.parametrize(
    ("kind", "lines", "table", "want"),
    [
        pytest.param(
            "league",
            [
                line(21, "Grandmaster", 1, "ann"),
                line(21, "Wood 7", 2, "bob"),
                line(21, "Wood 7", 3, "cy"),
            ],
            {("Grandmaster", 1): 1000, ("Wood", 2): 20},
            {"ann": 1000, "bob": 20, "cy": 0},
            id="a league scores each place by its division",
        ),
        pytest.param(
            "worlds",
            [
                line(1, "2025 Group 1", 1, "ann"),
                line(3, "2025 Lower 1", 2, "ann"),
                line(1, "2025 Group 1", 3, "bob"),
                line(3, "2025 Upper 4", 4, "cy"),
            ],
            {("Stage 1", 4): 20, ("Stage 3", 0): 130, ("Stage 3", 2): 115},
            {"ann": 115, "bob": 20, "cy": 130},
            id="a World Championship scores the last stage reached, the upper bracket as its own row",
        ),
        pytest.param(
            "rounds",
            [
                line(1, "group 1" if i <= 4 else "group 2", (i - 1) % 4 + 1, n)
                for i, n in enumerate("abcdefgh", start=1)
            ]
            + [line(2, "Final", i, n) for i, n in enumerate("abef", start=1)],
            {("SF", 3): 500, ("SF", 4): 500, ("Final", 1): 1000},
            {"a": 1000, "c": 500, "h": 500},
            id="a cup scores the round a player goes out in",
        ),
        pytest.param(
            "floors",
            [
                line(3, "The Legs", 24, "ann", points=3),
                line(3, "The Legs", 25, "bob", points=0),
            ],
            {("Other", 24): 5, ("Other", 25): 4},
            {"ann": 5, "bob": 0},
            id="the Eiffel Tower scores nothing for a player not above 0 points",
        ),
    ],
)
def test_a_season_scores_by_its_kind(kind, lines, table, want):
    got = scored(kind, lines, table)

    assert {p: got[p] for p in want} == want


# Editions, best 8 and ranks.


def test_editions_are_calendar_years_and_rolling_years_to_each_complete_quarter():
    got = editions(first=(2024, 3), latest=date(2025, 2, 10))
    assert got["2024"] == {(2024, 1), (2024, 2), (2024, 3), (2024, 4)}
    assert got["2025"] == {(2025, 1), (2025, 2), (2025, 3), (2025, 4)}
    assert got["rolling 2024 Q4"] == {(2024, 1), (2024, 2), (2024, 3), (2024, 4)}
    assert got["rolling 2024 Q3"] == {(2023, 4), (2024, 1), (2024, 2), (2024, 3)}
    assert "rolling 2025 Q1" not in got  # the quarter is not over
    assert "rolling 2024 Q2" not in got  # before the first event


def test_best_eight_sums_the_eight_best_and_counts_the_events_that_scored():
    assert best_eight({"a": 100, "b": 0, **{f"e{i}": i for i in range(1, 10)}}) == (
        100 + 9 + 8 + 7 + 6 + 5 + 4 + 3,
        10,
    )


def test_counted_are_the_eight_best_events():
    events = {"wrld": 100, **{f"ic_{i}": i for i in range(1, 10)}}
    assert counted(events) == {"wrld", *(f"ic_{i}" for i in range(3, 10))}


def test_of_equal_points_the_event_in_the_sheets_earlier_column_counts():
    filler = {f"rl_{i:02d}": 500 for i in range(1, 8)}
    assert "ic_16" in counted({**filler, "im_13": 92, "ic_16": 92})
    assert "wrld" in counted({**filler, "ic_1": 92, "wrld": 92})
    assert "aus" in counted({**filler, "sl": 92, "aus": 92})
    assert "sl" in counted({**filler, "ml": 92, "sl": 92})


def test_seasons_compare_as_numbers_not_text():
    filler = {f"rl_{i:02d}": 500 for i in range(1, 8)}
    assert "im_9" in counted({**filler, "im_10": 92, "im_9": 92})


def test_an_event_the_sheet_has_no_column_for_comes_last():
    filler = {f"rl_{i:02d}": 500 for i in range(1, 8)}
    assert "ldrb" in counted({**filler, "zzz": 92, "ldrb": 92})


def test_equal_points_share_a_rank_in_name_order():
    ann, bob, cy, dee = (
        Player(n, i) for i, n in enumerate(("ann", "Bob", "cy", "dee"), start=1)
    )
    assert ranked({cy: 50, bob: 70, ann: 50, dee: 10}) == [
        (1, bob),
        (2, ann),
        (2, cy),
        (4, dee),
    ]


@pytest.mark.parametrize(
    ("code", "season", "want"),
    [("ic_{}", "30", "ic_30"), ("im_{}", "27", "im_27"), ("rl_{:02d}", "5", "rl_05"),
     ("wrld", "2025", "wrld"), ("eif", "3", "eif")],
)  # fmt: skip
def test_event_code_is_the_series_code_with_its_season(code, season, want):
    assert event_code(code, season) == want


# Ladders: round points by rung and place, summed over an edition's rounds, ranked into the grid.

MERCURIAL = {"ratio": 0.8, "half_steps_from": None, "shares": [1, 0.4, 0]}
SODIUM = {"ratio": 0.8, "half_steps_from": 4, "shares": [1, 0.5, 0.166, 0]}


def test_rungs_count_down_from_the_top_tier_by_element_number():
    groups = [
        "Mercurial Tier",
        "25-Manganese",
        "23-Vanadium 1",
        "23-Vanadium 2",
        "1-Hydrogen 4",
    ]
    assert rungs(groups) == {
        "Mercurial Tier": 1,
        "25-Manganese": 2,
        "23-Vanadium 1": 3,
        "23-Vanadium 2": 3,
        "1-Hydrogen 4": 4,
    }


@pytest.mark.parametrize(
    ("rule", "rung", "want"),
    [
        (MERCURIAL, 1, 1000),
        (MERCURIAL, 5, 409.6),
        (SODIUM, 4, 512),
        (SODIUM, 5, 457.95),
        (SODIUM, 6, 409.6),
    ],
)
def test_rung_value(rule, rung, want):
    assert rung_value(rung, rule) == pytest.approx(want, abs=0.01)


def test_round_points_round_each_share_and_average_a_tie_unrounded():
    games = [("19-Potassium 2", [("jay_t", 1), ("Bramble", 1), ("Bright", 3)])]
    # Rung 1 here: 1000 and 400 averaged is 700; with 19 a lower rung the same rule holds.
    assert round_points(games, MERCURIAL) == {
        "jay_t": 700,
        "Bramble": 700,
        "Bright": 0,
    }
    games = [
        ("Mercurial Tier", [("a", 1)]),
        ("5-Boron", [("b", 1), ("c", 2), ("d", 3)]),
    ]
    assert round_points(games, MERCURIAL) == {"a": 1000, "b": 800, "c": 320, "d": 0}


IDS: dict[str, int] = {}


# The whole calculation on facts passed in: editions, the sheet's events and ladders.


def P(name):
    """An invented player with this name."""
    return Player(name, IDS.setdefault(name, len(IDS) + 1))


def a_season(slug, label, quarter, *lines, scoring="league"):
    """Returns a season that counts, in a quarter (year, quarter), with its lines of (group, place, player)."""
    return {
        "slug": slug, "label": label, "scoring": scoring, "year": quarter and quarter[0], "finished": None,
        "quarter": quarter,
        "lines": [{"stage": 0, "group": g, "place": place, "player": P(p), "points": 10} for g, place, p in lines],
    }  # fmt: skip


def edition_points(point_rows, edition, event):
    return {(p.name, pts, source) for _, e, p, code, pts, source, _ in point_rows if (e, code) == (edition, event)}  # fmt: skip


def rankings(rank_rows, edition):
    return [(rank, p.name, pts, events) for _, e, rank, p, pts, events in rank_rows if e == edition]  # fmt: skip


def test_an_edition_ranks_its_seasons_and_the_sheets_other_events():
    seasons = [
        a_season("international", "30", (2025, 3), ("Wood 1", 1, "ann")),
        a_season(
            "international", "31", (2025, 4), ("Wood 1", 2, "ann"), ("Wood 1", 1, "Bob")
        ),
        a_season("international", "29", (2025, 2), ("Wood 1", 1, "cy")),
    ]
    facts = Facts(
        points={("international", 2025): {("Wood", 1): 27, ("Wood", 2): 20}},
        seasons=seasons,
        codes={"international": "ic_{}"},
        latest=date(2026, 1, 5),
        quarters={(s["slug"], s["label"]): s["quarter"] for s in seasons},
        # Royal League is not computed, so the sheet's points stand; ic_30 is computed, so ours win.
        sheet={"2025": {(P("Bob"), "rl_05"): 30, (P("Bob"), "ic_30"): 999}},
    )

    _, _, rank_rows = community_points(facts, run_id=1)

    assert rankings(rank_rows, "2025") == [(1, "Bob", 57, 2), (2, "ann", 47, 2), (3, "cy", 27, 1)]  # fmt: skip
    # The sheet has no such edition, so only computed events count.
    assert rankings(rank_rows, "rolling 2025 Q4") == [(1, "ann", 47, 2), (2, "Bob", 27, 1), (2, "cy", 27, 1)]  # fmt: skip


def a_round(label, finished, *placed, tier="Mercurial Tier"):
    """Returns a ladder round finished on a day: one game of its players in place order."""
    game = (tier, [(P(p), place) for place, p in enumerate(placed, start=1)])
    return (label, finished, [game], finished.year)


def test_a_ladder_edition_ranks_its_rounds_totals_into_the_grid():
    rounds = [a_round("1", date(2025, 3, 1), "ann", "bob", "cy"), a_round("2", date(2025, 6, 1), "ann", "bob", "cy")]  # fmt: skip
    facts = Facts(
        points={("mercurial_ladder", 2024): {("leaderboard", 1): 1000, ("leaderboard", 2): 750, ("leaderboard", 3): 640}},
        codes={"mercurial_ladder": "ml"},
        latest=date(2025, 6, 1),
        ladders={"mercurial_ladder": ({2024: MERCURIAL}, 10, rounds)},
    )  # fmt: skip

    _, point_rows, _ = community_points(facts, run_id=1)

    # cy scored nothing, so is not ranked.
    assert edition_points(point_rows, "2025", "ml") == {("ann", 1000, "computed"), ("bob", 750, "computed")}  # fmt: skip


def test_a_ladder_edition_before_its_first_rule_keeps_the_sheets_points():
    facts = Facts(
        points={("mercurial_ladder", 2025): {("leaderboard", 1): 1000}},
        codes={"mercurial_ladder": "ml"},
        latest=date(2024, 6, 1),
        ladders={"mercurial_ladder": ({2025: MERCURIAL}, 10, [a_round("1", date(2024, 6, 1), "ann", "bob")])},
        sheet={"2024": {(P("ann"), "ml"): 640}},
    )  # fmt: skip

    _, point_rows, _ = community_points(facts, run_id=1)

    assert edition_points(point_rows, "2024", "ml") == {("ann", 640, "sheet")}


def test_a_season_with_nothing_to_date_it_by_is_refused_by_name():
    undated = a_season("international", "30", None, ("Grandmaster", 1, "ann"))

    with pytest.raises(CommunitySeasonUndated, match="international season 30"):
        community_points(Facts(seasons=[undated]), run_id=1)


def test_a_series_without_its_sheet_code_is_refused_by_name():
    with pytest.raises(CommunityCodeMissing, match="grass_league"):
        code_of({"international": "ic_{}"}, "grass_league")


# Each test series' community scoring, kind and sheet code, as the load job gives them; any other scores nothing.
SCORING = {
    "international": ("league", "league", "ic_{}"),
    "intermezzo": ("league", "league", "im_{}"),
    "worlds": ("worlds", "cup", "wrld"),
    "australian_open": ("rounds", "cup", "aus"),
    "wimbledon": ("knockout", "cup", "wmbl"),
    "eiffel_tower": ("floors", "league", "eif"),
    "mercurial_ladder": (None, "ladder", "ml"),
    "sodium_ladder": (None, "ladder", "sl"),
}


# What only the database shows: which seasons, stages and players derive_community's queries take.


@pytest.fixture
def catalogue(conn):
    """Returns a function that adds a season of a tournament in the community leaderboard, its stages linked to CGE."""

    def add(slug, season, stages=(), quarter=None, scoring=None, kind=None, code=None):
        known = SCORING.get(slug, (None, "cup", None))
        scoring, kind, code = scoring or known[0], kind or known[1], code or known[2]
        t = conn.execute(
            "INSERT INTO series (slug, name, in_community_leaderboard, community_scoring, kind, community_code) "
            "VALUES (%s, %s, true, %s, %s, %s) ON CONFLICT (slug) DO UPDATE SET in_community_leaderboard = true, "
            "community_scoring = excluded.community_scoring, kind = excluded.kind, "
            "community_code = excluded.community_code RETURNING series_id",
            (slug, slug, scoring, kind, code),
        ).fetchone()["series_id"]
        s = conn.execute(
            "INSERT INTO tournaments (series_id, label) VALUES (%s, %s) RETURNING tournament_id",
            (t, season),
        ).fetchone()["tournament_id"]
        for label, cge_t, cge_s in stages:
            conn.execute(
                "INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) VALUES (%s, %s, %s, %s)",
                (s, label, cge_t, cge_s),
            )
        if quarter:
            conn.execute(
                "INSERT INTO community_quarters VALUES (%s, %s, %s, %s, 'tab')",
                (slug, season, quarter[0], quarter[1]),
            )

    return add


def points_table(conn, slug, edition, cells):
    for (group, place), pts in cells.items():
        conn.execute(
            "INSERT INTO community_points VALUES (%s, %s, %s, %s, %s, 'sheet')",
            (slug, edition, group, place, pts),
        )


def cge_line(conn, t, s, group, place, player, games=6):
    """Adds a row of CGE's standings for player, making their CGE account when it is new."""
    conn.execute("INSERT INTO players (name) VALUES (%s) ON CONFLICT DO NOTHING", (player,))  # fmt: skip
    user = conn.execute(
        "INSERT INTO player_accounts (cge_user, player_id, name) "
        "SELECT (SELECT coalesce(max(cge_user), 0) + 1 FROM player_accounts), player_id, name FROM players "
        "WHERE name = %(p)s AND NOT EXISTS (SELECT FROM player_accounts WHERE name = %(p)s) RETURNING cge_user",
        {"p": player},
    ).fetchone()
    conn.execute(
        "INSERT INTO cge_standings (cge_tournament, cge_season, group_name, row_number, place, cge_user, "
        "banned, games, points, source) SELECT %s, %s, %s, %s, %s, cge_user, false, %s, 10, 'CGE' "
        "FROM player_accounts WHERE name = %s",
        (t, s, group, place, place, games, player),
    )
    return user and user["cge_user"]


def event_points(conn, run_id):
    """The run's event points, by tournament and season: each player's."""
    got = defaultdict(dict)
    for r in conn.execute(
        "SELECT tournament, season, name, points FROM community_event_points JOIN players USING (player_id) "
        "WHERE run_id = %s",
        (run_id,),
    ):
        got[(r["tournament"], r["season"])][r["name"]] = r["points"]
    return dict(got)


def test_derive_community_reads_only_what_counts(conn, run_id, catalogue, add_match):
    # A league season scores CGE's places; a player CGE lists with no game scores nothing.
    catalogue("international", "30", [("", 21, 21)], quarter=(2025, 3))
    points_table(conn, "international", 2025, {("Grandmaster", 1): 1000, ("Wood", 2): 20, ("Master", 2): 410})  # fmt: skip
    cge_line(conn, 21, 21, "Grandmaster", 1, "ann")
    cge_line(conn, 21, 21, "Wood 7", 2, "bob")
    cge_line(conn, 21, 21, "Wood 7", 1, "quit", games=0)
    # A league season CGE's tables lack takes the run's own standings.
    catalogue("international", "33", [("", 21, 24)], quarter=(2026, 2))
    conn.execute("INSERT INTO players (name) VALUES ('dee')")
    conn.execute(
        "INSERT INTO tournament_standings (run_id, series, season, division, group_label, player_id, place, points, "
        "games, placings) SELECT %s, 'international', 33, 'Master', 'Master 1', player_id, 2, 9, 6, '{0,0,0,0}' "
        "FROM players WHERE name = 'dee'",
        (run_id,),
    )
    # A stage with standings from CGE's API takes them over the scraped table's.
    catalogue("international", "31", [("", 21, 22)], quarter=(2025, 4))
    points_table(conn, "international", 2025, {("Silver", 1): 102, ("Silver", 2): 76})  # fmt: skip
    cge_line(conn, 21, 22, "Silver 8", 1, "nan")
    cge_line(conn, 21, 22, "Silver 8", 2, "mo")
    batch = conn.execute(
        "INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id"
    ).fetchone()
    for position, player in ((1, "mo"), (2, "nan")):
        conn.execute(
            "INSERT INTO stage_standings (stage_id, group_name, position, player_id, points, games, timed_out, batch_id) "
            "SELECT x.stage_id, 'Silver 8', %s, p.player_id, 19, 7, 0, %s FROM stages x, players p "
            "WHERE x.cge_tournament = 21 AND x.cge_stage_number = 22 AND p.name = %s",
            (position, batch["batch_id"], player),
        )
    # A deleted CGE account keeps the name our games have for it.
    catalogue("intermezzo", "25", [("", 19, 20)], quarter=(2025, 1))
    points_table(conn, "intermezzo", 2025, {("Gold", 1): 185})
    game = add_match(("Mallard", 200), ("ann", 100), day=date(2026, 6, 1), placed=None)
    gone = cge_line(conn, 19, 20, "Gold 3", 1, "deleted_user_1000001")
    conn.execute("UPDATE seats SET cge_user = %s WHERE seat = 1 AND game_id = %s", (gone, game))  # fmt: skip
    # A cup takes every stage of its CGE tournament, the ones the catalogue does not link too.
    catalogue("wimbledon", "2025", [("Stage 3", 5495, 3)], quarter=(2026, 1))
    points_table(conn, "wimbledon", 2026, {("R1", 2): 5, ("SF", 2): 480, ("Final", 1): 1000, ("Final", 2): 770})  # fmt: skip
    for stage, group, place, player in (
        (1, "group 1", 1, "eve"), (1, "group 1", 2, "fay"), (2, "SF 1", 1, "eve"), (2, "SF 1", 2, "gus"),
        (3, "Final", 1, "eve"), (3, "Final", 2, "hal"),
    ):  # fmt: skip
        cge_line(conn, 5495, stage, group, place, player)
    # Another kind takes only its own season's stage.
    catalogue("eiffel_tower", "3", [("", 3947, 3)], quarter=(2025, 4))
    points_table(conn, "eiffel_tower", 2025, {("The Top", 1): 1000})
    cge_line(conn, 3947, 2, "The Top", 1, "ivy")
    cge_line(conn, 3947, 3, "The Top", 1, "jon")
    # A season left out of the leaderboard scores nothing, and neither does a series taken out of it.
    catalogue("worlds", "2023", [("Stage 3", 4149, 3)], quarter=(2023, 4))
    catalogue("worlds", "2023 Play Off", [("Stage 3", 4150, 3)], quarter=(2023, 4))
    conn.execute("UPDATE tournaments SET in_community = false WHERE label = '2023 Play Off'")  # fmt: skip
    points_table(conn, "worlds", 2023, {("Stage 3", 2): 115})
    cge_line(conn, 4149, 3, "2023 Lower 1", 2, "kim")
    cge_line(conn, 4150, 3, "2023 Lower 1", 2, "kim")
    catalogue("australian_open", "2025", [("", 300, 1)], quarter=(2025, 1))
    points_table(conn, "australian_open", 2025, {("R1", 1): 99})
    cge_line(conn, 300, 1, "group 1", 1, "lee")
    conn.execute("UPDATE series SET in_community_leaderboard = false WHERE slug = 'australian_open'")  # fmt: skip

    derive_community(conn=conn, run_id=run_id)
    derive_community(
        conn=conn, run_id=run_id
    )  # taken again, it replaces the run's rows

    assert event_points(conn, run_id) == {
        ("international", "30"): {"ann": 1000, "bob": 20},
        ("international", "31"): {"mo": 102, "nan": 76},
        ("international", "33"): {"dee": 410},
        ("intermezzo", "25"): {"Mallard": 185},
        ("wimbledon", "2025"): {"eve": 1000, "fay": 5, "gus": 480, "hal": 770},
        ("eiffel_tower", "3"): {"jon": 1000},
        ("worlds", "2023"): {"kim": 115},
    }


def test_a_ladder_round_counts_in_the_year_cge_or_the_organisers_give_it(
    conn, run_id, catalogue, add_match, move_last_game
):
    def ladder(slug, tier, day, **moved):
        conn.execute(
            "INSERT INTO community_ladders VALUES (%s, 2025, 0.8, 4, '{1,0.5,0.166,0}', 8, 'tab')", (slug,)
        )  # fmt: skip
        points_table(conn, slug, 2025, {("leaderboard", 1): 1000})
        add_match(("ann", 300), ("bob", 200), day=day, placed=None, group=tier)
        move_last_game(slug, tier, **moved)

    # The match file dates Sodium's round in 2024; CGE finished it in 2025.
    catalogue("sodium_ladder", "1", [("", None, None)])
    ladder("sodium_ladder", "Sodium Tier", date(2024, 10, 13), cge_finished=date(2025, 1, 20))  # fmt: skip
    # Mercurial's finished in 2024; the organisers count it in 2025.
    catalogue("mercurial_ladder", "1", [("", None, None)], quarter=(2025, 1))
    ladder("mercurial_ladder", "Mercurial Tier", date(2024, 11, 21))
    # A round left out of the leaderboard scores nothing.
    catalogue("grass_ladder", "1", [("", None, None)], kind="ladder", code="gl")
    conn.execute(
        "UPDATE tournaments t SET in_community = false FROM series s "
        "WHERE s.series_id = t.series_id AND s.slug = 'grass_ladder'"
    )
    ladder("grass_ladder", "Grass Tier", date(2025, 1, 20))
    add_match(("x", 1), ("y", 0), day=date(2025, 3, 1), placed=None)

    derive_community(conn=conn, run_id=run_id)

    counted_in = defaultdict(set)
    for r in conn.execute(
        "SELECT event, edition FROM community_edition_points JOIN players USING (player_id) "
        "WHERE run_id = %s AND name = 'ann'",
        (run_id,),
    ):
        counted_in[r["event"]].add(r["edition"])
    assert {event: "2025" in editions for event, editions in counted_in.items()} == {"sl": True, "ml": True}  # fmt: skip
    assert not any("2024" in editions for editions in counted_in.values())

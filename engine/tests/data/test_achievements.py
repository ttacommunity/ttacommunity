from datetime import date

import pytest

from tta_ratings_engine.data.achievements import (
    campaign,
    finish_date,
    player_achievements,
    player_records,
)
from tta_ratings_engine.data.players import Player

IDS: dict[str, int] = {}


def player(name):
    """An invented player with this name."""
    return Player(name, IDS.setdefault(name, len(IDS) + 1))


def match(tournament, *players, day, match_id):
    """A game row as derive_tournaments reads it."""
    return {
        "match_id": match_id,
        "tournament": tournament,
        "date": day,
        "player_count": len(players),
        "players": [p for p, _ in players],
        "player_ids": [player(p).id for p, _ in players],
        "places": [1 + sum(1 for _, o in players if o > s) for _, s in players],
        "cultures": [max(s, 0) for _, s in players],
        "outcomes": ["finished" if s >= 0 else "timed_out" for _, s in players],
        "game_points": [None for _ in players],
    }


TOP = {
    "international": {"Grandmaster"},
    "intermezzo": {"Grandmaster"},
    "royal_league": {"Emperor"},
}


def placed(name, place, points=None):
    return {"player": player(name), "place": place, "points": points}


def medals(name, gold=0, silver=0, bronze=0):
    return {"player": player(name), "gold": gold, "silver": silver, "bronze": bronze}


@pytest.mark.parametrize(
    ("name", "want"),
    [
        (
            "International S30 - Grandmaster - game 3",
            ("International Championship", "Season 30", "Grandmaster"),
        ),
        (
            "International S20 g4",
            ("International Championship", "Season 20", "Division"),
        ),
        (
            "Intermezzo S3 - game 2",
            ("Intermezzo Championship", "Season 3", "Division"),
        ),
        (
            "Intermezzo S24 - Platinum 1 game 2",
            ("Intermezzo Championship", "Season 24", "Platinum 1"),
        ),
        ("RL_s01 - game 2", ("Royal League", "Season 1", "Division")),
        ("RL_s09 - Emperor game 1", ("Royal League", "Season 9", "Emperor")),
        (
            "Worlds 2025 - Final game 3",
            ("World Championship 2025", "Championship", "Championship"),
        ),
        (
            "Worlds 2026 - Stage 2 - Group A",
            ("World Championship 2026", "Championship", "Championship"),
        ),
        (
            "Worlds 2 - stage 4",
            ("World Championship 2", "Championship", "Championship"),
        ),
        (
            "World Championship 2026 Stage 8 game 1",
            ("World Championship 2026", "Championship", "Championship"),
        ),
        ("Sodium Season 16 - Xenon 2", ("Sodium Ladder", "Season 16", "Xenon 2")),
        ("ML_s01", ("Mercurial Ladder", "Season 1", "Ladder Division")),
        ("ML_r11", ("Mercurial Ladder", "Season 11", "Ladder Division")),
        (
            "Mercurial Season 22 - 6-Carbon 1",
            ("Mercurial Ladder", "Season 22", "6-Carbon 1"),
        ),
        ("Sodium Ladder Season 16 - Tier 1", ("Sodium Ladder", "Season 16", "Tier 1")),
        ("Premier League 2 game 5", ("Premier League", "Season 2", "Division")),
        ("Slow Burn S10 - group 1", ("Slow Burn", "Season 10", "group 1")),
        ("Eiffel Tower S03 - The Top", ("Eiffel Tower Cup", "Season 3", "The Top")),
        (
            "Survivors Cup 2026 Stage 4 - group 2 game 1",
            ("Survivors Cup", "2026", "Stage 4 - group 2"),
        ),
        ("Leaderboard Trophy 2025 Stage 3", ("Leaderboard Trophy", "2025", "Stage 3")),
        # upstream files NL_s under Sodium Ladder and calls DC_s "Diamond Cup"
        ("NL_s07", ("Nations League", "Season 7", "Division")),
        ("DC_s02", ("Duel Curve", "Season 2", "Division")),
        ("TCL Round 31", ("TCL Round 31", "Tournament", "Main")),
        ("French Open 2026 - Final", ("French Open 2026", "Final", "Main")),
        ("", ("Unknown Tournament", "Season", "Main")),
    ],
)
def test_campaign_reads_a_match_name_as_upstream(name, want):
    assert campaign(name) == want


def test_finish_date_takes_a_recorded_date_or_the_fallback_else_none():
    dates = {("international", 30): "2025-08-14", ("royal_league", 8): "2026-05-27"}
    assert (
        finish_date("International Championship", "Season 30", "2025-08-01", dates)
        == "2025-08-14"
    )
    assert finish_date("Royal League", "Season 8", "2026-05-01", dates) == "2026-05-27"
    assert (
        finish_date("International Championship", "Season 31", "2025-11-01", dates)
        == "2025-11-01"
    )
    assert (
        finish_date("TCL Round 31", "Tournament", "2024-01-02", dates) == "2024-01-02"
    )
    assert finish_date("TCL Round 31", "Tournament", None, dates) == ""


def test_player_achievements_sum_the_four_circuits_boards():
    boards = {
        "worlds": [medals("ann", gold=1), medals("bob", silver=1)],
        "international": [medals("bob", gold=2, bronze=1), medals("cat", silver=1)],
        "intermezzo": [medals("ann", gold=1, silver=1)],
        "royal_league": [medals("ann", gold=1)],
        "grand_slams": [medals("dan", gold=3)],
    }
    worlds = {(2024, player("ann")): 1, (2025, player("bob")): 2}

    got = player_achievements(boards, worlds)

    assert got == [
        {"player": player("ann"), "world_titles": 1, "international_titles": 0, "intermezzo_titles": 1,
         "royal_league_titles": 1, "gold": 3, "silver": 1, "bronze": 0,
         "accolades": ["2024 World Champion", "1x Intermezzo Champion", "1x Royal League Emperor Champion"]},
        {"player": player("bob"), "world_titles": 0, "international_titles": 2, "intermezzo_titles": 0,
         "royal_league_titles": 0, "gold": 2, "silver": 1, "bronze": 1,
         "accolades": ["2025 Vice-Champion", "2x International Champion"]},
        {"player": player("cat"), "world_titles": 0, "international_titles": 0, "intermezzo_titles": 0,
         "royal_league_titles": 0, "gold": 0, "silver": 1, "bronze": 0, "accolades": []},
    ]  # fmt: skip


def test_player_achievements_feature_six_accolades_at_most():
    boards = {"international": [medals("ann", gold=1)], "intermezzo": [medals("ann", gold=1)],
              "royal_league": [medals("ann", gold=1)]}  # fmt: skip
    worlds = {(y, player("ann")): 1 for y in (2021, 2022, 2023, 2024)}
    got = player_achievements({**boards, "worlds": [medals("ann", gold=4)]}, worlds)
    assert got[0]["accolades"] == [
        "2024 World Champion", "2023 World Champion", "2022 World Champion", "2021 World Champion",
        "1x International Champion", "1x Intermezzo Champion",
    ]  # fmt: skip


def record(
    position,
    tournament,
    season,
    division,
    placement,
    points,
    medal,
    details,
    finish,
    career=False,
):
    return {"position": position, "tournament": tournament, "season": season, "division": division,
            "placement": placement, "points": points, "medal": medal, "details": details,
            "finish_date": finish, "career": career}  # fmt: skip


@pytest.fixture
def records():
    rows = [
        match("TCL Round 31", ("ann", 80), ("dan", 60), day=date(2024, 1, 2), match_id=1),
        match("International S30 - Grandmaster game 1", ("ann", 60), ("bob", 50), ("cat", 40),
              day=date(2025, 8, 1), match_id=2),
        match("International S30 - Grandmaster game 2", ("bob", 70), ("ann", 30), ("cat", 20),
              day=date(2025, 8, 10), match_id=3),
        match("International S30 - Master 1 game 1", ("dan", 50), ("eve", 40), ("fay", 30), ("gil", 20),
              day=date(2025, 8, 2), match_id=4),
        match("International S30 - Master 1 game 2", ("dan", 45), ("fay", 44), ("eve", 10), ("gil", 5),
              day=date(2025, 8, 9), match_id=5),
    ]  # fmt: skip
    standings = {
        ("international", 29, "Grandmaster"): [placed("ann", 1, 25.0), placed("bob", 2, 10.0), placed("cat", 3, 5.0)],
        # bob won the tie on 20 points by the tiebreak; upstream's rows rank by the sheet's order instead
        ("international", 30, "Grandmaster"): [placed("bob", 1, 20.0), placed("ann", 2, 20.0), placed("cat", 3, 10.0)],
        ("international", 30, "Master"): [placed("dan", 1, 12.0)],
    }  # fmt: skip
    official = {
        ("worlds", 2024, "Final"): [placed("ann", 1)],
        ("worlds", 2025, "Final"): [placed("bob", 2)],
        ("royal_league", 1, "Emperor"): [placed("cat", 1), placed("dan", 2)],
    }
    boards = {"international": [medals("ann", gold=1, silver=1), medals("bob", gold=1, silver=1),
                                medals("cat", bronze=2)]}  # fmt: skip
    honours = [
        {
            "series": "q_and_d",
            "player": player("ann"),
            "gold": 2,
            "silver": 0,
            "bronze": 1,
            "points": None,
        }
    ]
    dates = {
        ("international", 30): "2025-08-14",
        ("royal_league", 1): "2024-08-11",
        ("worlds", 2024): "2024-12-15",
    }
    got = player_records(group_of={}, group_standings={}, division_of={}, rows=rows, top_divisions=TOP, standings=standings, official=official, boards=boards,
                         honours=honours, dates=dates)  # fmt: skip
    by_player = {}
    for r in got:
        del r["series"], r["series_division"]
        by_player.setdefault(r.pop("player").name, []).append(r)
    return by_player


def test_player_records_list_a_champions_seasons_as_upstream(records):
    assert records["ann"] == [
        record(1, "World Championship", "2024", "Championship Final", "1", "Gold Medal & World Title", "gold",
               "Through the Ages World Championship 2024 Winner & Reigning World Champion", "2024-12-15"),
        record(3, "International Championship", "Career (2 seasons)", "Grandmaster / Hall of Fame",
               "1x 1st, 1x 2nd, 0x 3rd", "45 pts", "gold", "Participated in 2 seasons, total score: 45 pts",
               "Career / All-Time", career=True),
        record(4, "International Championship", "Season 29", "Grandmaster", "1 / 3", "25 pts", "gold",
               "Season 29 International Championship Standing (1 of 3)", ""),
        record(5, "International Championship", "Season 30", "Grandmaster", "2 / 3", "20 pts", "silver",
               "Season 30 International Championship Standing (2 of 3) • Record: 1W - 1L (50.0% win rate)",
               "2025-08-14"),
        record(14, "Quick and Dirty (Q&D)", "Career Trophy Hall of Fame", "Championship",
               "2 Gold, 0 Silver, 1 Bronze", "3 Medals", "gold",
               "Q&D Hall of Fame Medalist: 2x Gold, 0x Silver, 1x Bronze", "Career / All-Time", career=True),
        record(15, "TCL Round 31", "Tournament", "Main", "1 / 2", "80 pts", None,
               "Competed in Main: 1 match played, 1 victory (100.0% win rate)", "2024-01-02"),
    ]  # fmt: skip


def test_player_records_break_a_season_tie_by_standings_place(records):
    s30_bob = [r for r in records["bob"] if r["season"] == "Season 30"]
    assert s30_bob == [
        record(8, "International Championship", "Season 30", "Grandmaster", "1 / 3", "20 pts", "gold",
               "Season 30 International Championship Standing (1 of 3) • Record: 1W - 1L (50.0% win rate)",
               "2025-08-14"),
    ]  # fmt: skip
    s30_ann = [r for r in records["ann"] if r["season"] == "Season 30"]
    assert s30_ann == [
        record(5, "International Championship", "Season 30", "Grandmaster", "2 / 3", "20 pts", "silver",
               "Season 30 International Championship Standing (2 of 3) • Record: 1W - 1L (50.0% win rate)",
               "2025-08-14"),
    ]  # fmt: skip


def test_player_records_worlds_podium_silver_and_bronze(records):
    worlds_bob = [r for r in records["bob"] if r["tournament"] == "World Championship"]
    assert worlds_bob == [
        record(2, "World Championship", "2025", "Championship Final", "2", "Silver Medal & Vice-Champion", "silver",
               "Through the Ages World Championship 2025 Runner-up & Vice-Champion", ""),
    ]  # fmt: skip


def test_player_records_rank_other_groups_by_wins_as_upstream(records):
    assert records["dan"] == [
        record(13, "Royal League", "Season 1", "Emperor", "2 / 8", "Silver Medal", "silver",
               "Royal League Emperor Division Runner-up (Season 1)", "2024-08-11"),
        record(16, "TCL Round 31", "Tournament", "Main", "2 / 2", "60 pts", None,
               "Competed in Main: 1 match played, 0 victories (0.0% win rate)", "2024-01-02"),
        record(17, "International Championship", "Season 30", "Master 1", "1 / 4", "2W - 0L (100.0%)", None,
               "Competed in Master 1: 2 matches played, 2 victories (100.0% win rate)", "2025-08-14"),
    ]  # fmt: skip
    assert [(r["position"], r["placement"], r["medal"]) for r in records["fay"]] == [
        (19, "2 / 4", None)
    ]
    cat = records["cat"][-1]
    assert (cat["tournament"], cat["season"], cat["medal"]) == (
        "Royal League",
        "Season 1",
        "gold",
    )


@pytest.mark.parametrize(
    ("name", "want"),
    [("ann", (2, 1, 0)), ("bob", (1, 2, 0)), ("cat", (1, 0, 2)), ("dan", (0, 1, 0))],
)
def test_achievement_season_rows_agree_with_tournament_boards(records, name, want):
    seasons = [r for r in records[name] if not r["career"]]

    got = tuple(
        sum(1 for r in seasons if r["medal"] == m) for m in ("gold", "silver", "bronze")
    )

    assert got == want


def test_player_records_write_each_honour_series_in_upstreams_order():
    honours = [
        {
            "series": "mercurial_ladder",
            "player": player("ann"),
            "gold": 0,
            "silver": 0,
            "bronze": 0,
            "points": None,
        },
        {
            "series": "sodium_ladder",
            "player": player("ann"),
            "gold": 5,
            "silver": 2,
            "bronze": 0,
            "points": "8,5",
        },
        {
            "series": "sodium_ladder",
            "player": player("bob"),
            "gold": 0,
            "silver": 1,
            "bronze": 0,
            "points": None,
        },
    ]
    got = player_records(
        group_of={},
        group_standings={},
        division_of={},
        rows=[],
        top_divisions=TOP,
        standings={},
        official={},
        boards={},
        honours=honours,
        dates={},
    )
    assert [(r["player"].name, r["tournament"], r["division"], r["placement"], r["points"], r["medal"])
            for r in got] == [
        ("ann", "Sodium Ladder", "Tier 1", "5 Titles, 2 Runner-ups", "8,5 income tax pts", "gold"),
        ("bob", "Sodium Ladder", "Tier 1", "0 Titles, 1 Runner-ups", "", "silver"),
        ("ann", "Mercurial Ladder", "Premium Tier 1", "0 Championships", "0 Titles", None),
    ]  # fmt: skip
    assert {(r["season"], r["finish_date"], r["career"]) for r in got} == {
        ("Career Hall of Fame", "Career / All-Time", True)
    }


def cup_records():
    """The records of a Survivors Cup of three stages: bob wins stages 2 and 3, ann leaves at 2, dan joins at 3."""
    rows = [
        match("Survivors Cup 2026 Stage 1 - group 1 game 1", ("ann", 50), ("bob", 40), ("cat", 30),
              day=date(2026, 3, 1), match_id=1),
        match("Survivors Cup 2026 Stage 2 - group 1 game 1", ("bob", 60), ("ann", 20),
              day=date(2026, 4, 1), match_id=2),
        match("Survivors Cup 2026 Stage 3 - group 1 game 1", ("bob", 70), ("dan", 10),
              day=date(2026, 5, 1), match_id=3),
    ]  # fmt: skip
    return player_records(
        group_of={},
        group_standings={},
        division_of={},
        rows=rows,
        top_divisions=TOP,
        standings={},
        official={},
        boards={},
        honours=[],
        dates={},
    )


def test_player_records_give_a_cup_one_row_each_ranked_by_the_furthest_stage():
    got = cup_records()

    assert [(r["player"].name, r["season"], r["division"], r["placement"], r["points"], r["medal"]) for r in got] == [
        ("bob", "2026", "Championship", "1 / 4", "170 pts", "gold"),
        ("dan", "2026", "Championship", "2 / 4", "10 pts", "silver"),
        ("ann", "2026", "Championship", "3 / 4", "70 pts", "bronze"),
        ("cat", "2026", "Championship", "4 / 4", "30 pts", None),
    ]  # fmt: skip
    assert got[0]["finish_date"] == "2026-05-01"


def test_a_cup_rows_details_give_its_stage_matches_wins_and_score():
    bob = cup_records()[0]

    assert bob["details"] == (
        "Advanced to Stage 3 • 3 matches played, 2 victories (66.7% win rate) • Cumulative Score: 170 pts"
    )


def slow_burn(edition, stage, group, *players, match_id):
    """A Slow Burn matches row, with where the catalogue places it."""
    row = match(
        f"Slow Burn game {match_id}",
        *players,
        day=date(2025, 1, match_id),
        match_id=match_id,
    )
    return {**row, "group_label": group, "catalogue_slug": "slow_burn", "catalogue_name": "Slow Burn",
            "catalogue_season": edition, "catalogue_stage": stage}  # fmt: skip


def test_slow_burn_records_take_its_edition_and_stage_from_the_catalogue():
    rows = [
        slow_burn(
            "1 (2024)",
            "Season 10",
            "group 1",
            ("ann", 90),
            ("bob", 80),
            ("cat", 70),
            match_id=1,
        ),
        slow_burn(
            "1 (2024)",
            "Season 10",
            "group 1",
            ("bob", 90),
            ("ann", 80),
            ("cat", 70),
            match_id=2,
        ),
        slow_burn(
            "2 (2026)",
            "Season 1",
            "group 4",
            ("dan", 90),
            ("eve", 80),
            ("fay", 70),
            match_id=3,
        ),
        slow_burn(
            "2 (2026)",
            "Season 1",
            "group 4",
            ("eve", 90),
            ("dan", 80),
            ("fay", 70),
            match_id=4,
        ),
    ]
    got = player_records(
        group_of={},
        group_standings={},
        division_of={},
        rows=rows,
        top_divisions=TOP,
        standings={},
        official={},
        boards={},
        honours=[],
        dates={},
    )

    assert {(r["tournament"], r["season"], r["division"]) for r in got} == {
        ("Slow Burn 1 (2024)", "Season 10", "group 1"),
        ("Slow Burn 2 (2026)", "Season 1", "group 4"),
    }
    assert {r["medal"] for r in got} == {None}


@pytest.mark.parametrize(
    ("series", "game", "tournament"),
    [
        (
            "intermezzo",
            "Intermezzo S11 - Grandmaster 1 game 1",
            "Intermezzo Championship",
        ),
        (
            "international",
            "International S11 - Grandmaster 1 game 1",
            "International Championship",
        ),
    ],
)
def test_a_standings_record_keeps_its_division_whatever_its_games_are_named(
    series, game, tournament
):
    rows = [
        match(
            game,
            ("ann", 90),
            ("bob", 80),
            ("cat", 70),
            day=date(2021, 9, 1),
            match_id=1,
        )
    ]
    standings = {
        (series, 11, "Grandmaster"): [
            placed("ann", 1, 4.0),
            placed("bob", 2, 2.0),
            placed("cat", 3, 0.0),
        ]
    }

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=rows, top_divisions=TOP, standings=standings, official={}, boards={}, honours=[],
                         dates={})  # fmt: skip

    ann = next(
        r
        for r in got
        if r["player"].name == "ann"
        and r["tournament"] == tournament
        and not r["career"]
    )
    assert (ann["division"], ann["medal"]) == ("Grandmaster", "gold")


def test_player_records_unnamed_international_season_does_not_award_gold_or_grandmaster():
    rows = [
        match("International S14", ("ann", 90), ("bob", 80), ("cat", 70), ("dan", 60),
              day=date(2021, 5, 1), match_id=1),
        match("International S14", ("ann", 85), ("bob", 80), ("cat", 70), ("dan", 60),
              day=date(2021, 5, 2), match_id=2),
        match("International S14", ("ann", 95), ("bob", 80), ("cat", 70), ("dan", 60),
              day=date(2021, 5, 3), match_id=3),
        match("International S14", ("ann", 90), ("bob", 80), ("cat", 70), ("dan", 60),
              day=date(2021, 5, 4), match_id=4),
        match("International S14", ("ann", 92), ("bob", 80), ("cat", 70), ("dan", 60),
              day=date(2021, 5, 5), match_id=5),
    ]  # fmt: skip
    got = player_records(
        group_of={},
        group_standings={},
        division_of={},
        rows=rows,
        top_divisions=TOP,
        standings={},
        official={},
        boards={},
        honours=[],
        dates={},
    )
    ann_rec = next(r for r in got if r["player"].name == "ann")
    assert ann_rec["tournament"] == "International Championship"
    assert ann_rec["season"] == "Season 14"
    assert ann_rec["division"] == "Division"
    assert ann_rec["medal"] is None


def test_a_royal_league_season_without_official_placements_takes_its_podium_from_the_standings():
    standings = {
        ("royal_league", 1, "Emperor"): [placed("bob", 1, 12.0), placed("ann", 2, 10.0)],
        ("royal_league", 9, "Emperor"): [placed("ann", 1, 12.0), placed("bob", 2, 10.0), placed("cat", 3, 8.0),
                                         placed("dan", 4, 6.0)],
        ("royal_league", 9, "King"): [placed("eve", 1, 12.0)],
    }  # fmt: skip
    official = {("royal_league", 1, "Emperor"): [placed("ann", 1), placed("bob", 2)]}

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=[], top_divisions=TOP, standings=standings, official=official, boards={},
                         honours=[], dates={})  # fmt: skip

    assert sorted((r["season"], r["player"].name, r["medal"]) for r in got if r["tournament"] == "Royal League") == [
        ("Season 1", "ann", "gold"), ("Season 1", "bob", "silver"),
        ("Season 9", "ann", "gold"), ("Season 9", "bob", "silver"), ("Season 9", "cat", "bronze"),
    ]  # fmt: skip


def test_career_points_add_the_seasons_points_not_their_rounded_text():
    third = 1 / 3
    standings = {
        ("intermezzo", season, "Grandmaster"): [placed("ann", 1, third)]
        for season in (1, 2)
    }

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=[], top_divisions=TOP, standings=standings, official={}, boards={}, honours=[],
                         dates={})  # fmt: skip

    career = next(r for r in got if r["career"])
    assert career["points"] == f"{third + third:g} pts"


def test_a_world_championship_row_gives_its_finals_field_when_known():
    official = {
        ("worlds", 2024, "Final"): [
            {**placed("ann", 1), "field": 7},
            {**placed("eve", 5), "field": 7},
        ],
        ("worlds", 2022, "Final"): [placed("bob", 1)],
    }

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=[], top_divisions=TOP, standings={}, official=official, boards={}, honours=[],
                         dates={})  # fmt: skip

    assert {r["player"].name: r["placement"] for r in got} == {
        "ann": "1 / 7",
        "bob": "1",
        "eve": "5 / 7",
    }
    assert next(r["medal"] for r in got if r["player"].name == "eve") is None


MASTER_1 = ("international", 30, "Master", "Master 1")


@pytest.mark.parametrize(
    ("group_of", "standings", "want"),
    [
        pytest.param({1: MASTER_1, 2: MASTER_1}, [placed("eve", 1, 7.0), placed("dan", 2, 5.0), placed("fay", 3, 1.0)],
                     ("2 / 3", "5 pts"), id="its group's standings"),
        pytest.param({1: MASTER_1}, [placed("eve", 1, 7.0), placed("dan", 2, 5.0), placed("fay", 3, 1.0)],
                     ("1 / 3", "2W - 0L (100.0%)"), id="a game outside the group keeps the wins order"),
        pytest.param({1: MASTER_1, 2: MASTER_1}, [placed("eve", 1, 7.0), placed("fay", 2, 1.0)],
                     ("1 / 3", "2W - 0L (100.0%)"), id="a player missing from the standings keeps the wins order"),
    ],
)  # fmt: skip
def test_a_lower_division_row_takes_its_groups_standings_place_and_points(
    group_of, standings, want
):
    rows = [
        match("International S30 - Master 1 game 1", ("dan", 90), ("eve", 80), ("fay", 70),
              day=date(2025, 8, 1), match_id=1),
        match("International S30 - Master 1 game 2", ("dan", 90), ("fay", 80), ("eve", 70),
              day=date(2025, 8, 2), match_id=2),
    ]  # fmt: skip

    got = player_records(group_of=group_of, group_standings={MASTER_1: standings}, division_of={}, rows=rows, top_divisions=TOP,
                         standings={}, official={}, boards={}, honours=[], dates={})  # fmt: skip

    dan = next(r for r in got if r["player"].name == "dan")
    assert (dan["placement"], dan["points"]) == want


def test_a_cup_ranks_by_the_scores_it_was_given_not_their_text():
    rows = [
        match("Survivors Cup 2026 Stage 1 - group 1 game 1", ("ann", 213.5), ("cat", 10),
              day=date(2026, 3, 1), match_id=1),
        match("Survivors Cup 2026 Stage 1 - group 2 game 1", ("bob", 100), ("dan", 10),
              day=date(2026, 3, 1), match_id=2),
    ]  # fmt: skip

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=rows, top_divisions=TOP, standings={}, official={},
                         boards={}, honours=[], dates={})  # fmt: skip

    assert [(r["player"].name, r["points"]) for r in got][:2] == [
        ("ann", "213.5 pts"),
        ("bob", "100 pts"),
    ]


def test_a_top_division_row_without_official_placements_keeps_the_wins_order():
    grandmaster = ("international", 30, "Grandmaster", "Grandmaster")
    rows = [
        match("International S30 - Grandmaster game 1", ("dan", 90), ("eve", 80), day=date(2025, 8, 1), match_id=1),
        match("International S30 - Grandmaster game 2", ("dan", 90), ("eve", 80), day=date(2025, 8, 2), match_id=2),
    ]  # fmt: skip

    got = player_records(group_of={1: grandmaster, 2: grandmaster},
                         group_standings={grandmaster: [placed("eve", 1, 4.0), placed("dan", 2, 2.0)]}, division_of={},
                         rows=rows, top_divisions=TOP, standings={}, official={}, boards={}, honours=[],
                         dates={})  # fmt: skip

    dan = next(r for r in got if r["player"].name == "dan")
    assert (dan["placement"], dan["points"]) == ("1 / 2", "2W - 0L (100.0%)")


def test_a_season_row_says_which_series_and_division_its_games_were_in():
    rows = [
        match("RL_s05 - Duke 2 game 1", ("ann", 90), ("bob", 80), day=date(2023, 3, 1), match_id=1),
        match("RL_s05 - Duke 2 game 2", ("bob", 90), ("ann", 80), day=date(2023, 3, 2), match_id=2),
        match("Friendly S1 - Main game 1", ("ann", 90), ("bob", 80), day=date(2023, 3, 3), match_id=3),
        match("Friendly S1 - Main game 2", ("bob", 90), ("ann", 80), day=date(2023, 3, 4), match_id=4),
    ]  # fmt: skip
    standings = {("international", 30, "Grandmaster"): [placed("cat", 1, 9.0)]}

    got = player_records(group_of={}, group_standings={}, division_of={1: ("royal_league", "Duke"), 2: ("royal_league", "Duke"),
                         3: ("royal_league", "Duke")}, rows=rows, top_divisions=TOP, standings=standings, official={},
                         boards={}, honours=[], dates={})  # fmt: skip

    assert {(r["player"].name, r["tournament"], r["series"], r["series_division"]) for r in got if not r["career"]} == {
        ("ann", "Royal League", "royal_league", "Duke"),
        ("bob", "Royal League", "royal_league", "Duke"),
        ("ann", "Friendly S1", None, None),
        ("bob", "Friendly S1", None, None),
        ("cat", "International Championship", "international", "Grandmaster"),
    }  # fmt: skip


def test_player_records_name_a_season_by_its_own_top_division():
    standings = {("international", 5, "Division 1"): [placed("ann", 1, 25.0)],
                 ("international", 30, "Grandmaster"): [placed("ann", 2, 20.0)]}  # fmt: skip
    got = player_records(group_of={}, group_standings={}, division_of={}, rows=[],
                         top_divisions={**TOP, "international": {"Grandmaster", "Division 1"}}, standings=standings,
                         official={}, boards={}, honours=[], dates={})  # fmt: skip
    assert {r["season"]: r["division"] for r in got if not r["career"]} == {
        "Season 5": "Division 1",
        "Season 30": "Grandmaster",
    }


def test_world_championship_records_show_the_furthest_stage_reached():
    rows = [
        {**match("Worlds 2026 Stage 1 - Group 1 game 1", ("ann", 100), ("bob", 80), day=date(2026, 2, 1), match_id=1),
         "catalogue_stage": "Stage 1", "catalogue_stage_number": 1},
        {**match("Worlds 2026 Stage 5 - Lower 1 game 1", ("ann", 100), ("cat", 80), day=date(2026, 6, 1), match_id=2),
         "catalogue_stage": "Stage 5", "catalogue_stage_number": 5},
        {**match("Worlds 2 - stage 1 game 1", ("ann", 100), ("bob", 80), day=date(2023, 2, 1), match_id=3),
         "catalogue_stage": "Stage 1", "catalogue_stage_number": 1},
        {**match("Worlds 2 - stage 6 game 1", ("bob", 100), ("cat", 80), day=date(2023, 3, 1), match_id=4),
         "catalogue_stage": "Stage 6", "catalogue_stage_number": 6},
        {**match("Worlds 2 - finals game 1", ("ann", 100), ("cat", 80), day=date(2023, 12, 1), match_id=5),
         "catalogue_stage": "Finals", "catalogue_stage_number": None},
        match("Worlds 2022 - game 1", ("ann", 100), ("bob", 80), day=date(2022, 4, 1), match_id=6),
    ]  # fmt: skip

    got = player_records(group_of={}, group_standings={}, division_of={}, rows=rows, top_divisions=TOP, standings={},
                         official={}, boards={}, honours=[], dates={})  # fmt: skip

    by_player_tourney = {
        (r["player"].name, r["tournament"]): (r["division"], r["details"])
        for r in got
        if not r["career"]
    }
    assert by_player_tourney[("ann", "World Championship 2026")] == (
        "Stage 5",
        "Reached Stage 5: 2 matches played, 2 victories (100.0% win rate)",
    )
    assert by_player_tourney[("bob", "World Championship 2026")] == (
        "Stage 1",
        "Reached Stage 1: 1 match played, 0 victories (0.0% win rate)",
    )
    assert by_player_tourney[("ann", "World Championship 2")] == (
        "Finals",
        "Reached Finals: 2 matches played, 2 victories (100.0% win rate)",
    )
    assert by_player_tourney[("bob", "World Championship 2")] == (
        "Stage 6",
        "Reached Stage 6: 2 matches played, 1 victory (50.0% win rate)",
    )
    assert by_player_tourney[("ann", "World Championship 2022")] == (
        "Championship",
        "Competed in Championship: 1 match played, 1 victory (100.0% win rate)",
    )

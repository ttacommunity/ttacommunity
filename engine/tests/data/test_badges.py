from datetime import UTC, date, datetime

import pytest

from tta_ratings_engine.data.badges import (
    Leagues,
    Titles,
    a_year_before,
    badge_titles,
)
from tta_ratings_engine.data.players import Player

# The rules, on the games, records and overrides the run reads.

CUTOFF = "2023-06-01"  # a year before the newest game, 2024-06-01

IDS: dict[str, int] = {}


def player(name):
    """An invented player with this name."""
    return Player(name, IDS.setdefault(name, len(IDS) + 1))


@pytest.mark.parametrize(
    ("day", "want"),
    [
        pytest.param(date(2024, 6, 1), date(2023, 6, 1), id="the same day"),
        pytest.param(date(2024, 2, 29), date(2023, 2, 28), id="29 February gives the 28th"),
        pytest.param(date(2025, 2, 28), date(2024, 2, 28), id="28 February after a leap year"),
    ],
)  # fmt: skip
def test_a_year_before_is_the_same_day_of_the_year_before(day, want):
    assert a_year_before(day) == want


def rl(season, division):
    return ("royal_league", season, division)


def intl(season, division):
    return ("international", season, division)


def game(day, league, *players, finished_at=None, game_id=0):
    """Returns a played game as badge_titles reads it; league is the (series, season, division) the run recorded,
    None for a game in no league."""
    series, season, division = league or (None, None, None)
    return {
        "date": day,
        "players": list(players),
        "player_ids": [player(p).id for p in players],
        "series": series,
        "season": season,
        "division": division,
        "finished_at": finished_at,
        "game_id": game_id,
    }


def newest_first(*games):
    return sorted(games, key=lambda g: g["date"], reverse=True)


def season_record(
    player, tournament, season, division, placement, medal, finish, league=(None, None)
):
    """Returns a season record; league is the series and division its games were in."""
    return {
        "player": player,
        "tournament": tournament,
        "season": season,
        "division": division,
        "placement": placement,
        "medal": medal,
        "finish_date": finish,
        "series": league[0],
        "series_division": league[1],
    }


def override(player, title, reason="r"):
    return {"player": player, "title": title, "reason": reason}


CHAMPIONSHIP = (
    "Grandmaster",
    "Diamond",
    "Master",
    "Platinum",
    "Gold",
    "Silver",
    "Bronze",
    "Wood",
)
LEAGUES = Leagues(
    tiers={
        **{(s, d): t for s in ("international", "intermezzo") for d, t in zip(CHAMPIONSHIP, (1, 1, 2, 3, 4, 5, 6, 7), strict=True)},
        **{("royal_league", d): t for d, t in zip(("Emperor", "King", "Prince", "Duke", "Marquess", "Count", "Viscount",
                                                   "Baron", "Knight"), (1, 2, 3, 4, 5, 6, 7, 7, 7), strict=True)},
    },
    super_gm={"international": frozenset({"Grandmaster", "Diamond"}), "intermezzo": frozenset({"Grandmaster", "Diamond"}),
              "royal_league": frozenset({"Emperor"})},
)  # fmt: skip


def rule_titles(games, records=(), overrides=(), champions=(), leagues=LEAGUES):
    """Returns badge_titles' titles for players named in games, records, overrides and champions, by name."""
    t = badge_titles(
        newest_first(*games),
        CUTOFF,
        [(player(p), year, place) for p, year, place in champions],
        [{**r, "player": player(r["player"])} for r in records],
        [{**o, "player": player(o["player"])} for o in overrides],
        leagues,
    )
    return Titles(
        {p.name: d for p, d in t.active.items()},
        {p.name: peak for p, peak in t.peaks.items()},
        {(p.name, year): title for (p, year), title in t.yearly.items()},
    )


def active(t):
    return {
        p: (d["title"], d["title_count"], d["badge_reason"])
        for p, d in t.active.items()
    }


def test_a_player_gets_the_title_of_their_best_recent_division():
    t = rule_titles(
        [
            game("2024-05-01", rl(8, "Emperor"), "Ann", "Bob"),
            game("2024-06-01", rl(9, "King"), "Ann", "Cat"),
        ]
    )

    assert active(t)["Ann"] == ("GM", 1, "Played in Royal League Emperor Season 8")
    assert active(t)["Cat"] == ("M", 0, "Played in Royal League King Season 9")


def test_only_the_last_year_counts():
    t = rule_titles(
        [
            game("2023-05-31", rl(1, "Emperor"), "Old", "Bob"),
            game(CUTOFF, rl(2, "Duke"), "Edge", "Eve"),
            game("2023-07-01", rl(2, "Duke"), "Recent", "Dan"),
            game("2024-06-01", rl(9, "Duke"), "Ann", "Cat"),
        ]
    )

    assert set(t.active) == {"Ann", "Cat", "Recent", "Dan", "Edge", "Eve"}


@pytest.mark.parametrize(
    ("league", "want"),
    [
        (intl(27, "Grandmaster"), ("GM", 1, "Played in International Championship Grandmaster Season 27")),
        (("intermezzo", 30, "Platinum"), ("P", 0, "Played in Intermezzo Championship Platinum Season 30")),
        (rl(9, "Baron"), ("W", 0, "Played in Royal League Baron Season 9")),
        (rl(9, "Viscount"), ("W", 0, "Played in Royal League Viscount Season 9")),
        (rl(None, "Duke"), ("G", 0, "Played in Royal League Duke")),
        (intl(27, "Promotion"), None),
        (("nations_league", 3, "Apple"), None),
    ],
)  # fmt: skip
def test_a_games_title_comes_from_the_division_the_run_recorded(league, want):
    t = rule_titles([game("2024-06-01", league, "Ann", "Bob")])

    assert active(t).get("Ann") == want


def test_a_divisions_tier_is_its_setting():
    t = rule_titles([game("2024-06-01", intl(27, "Gold"), "Ann", "Bob")],
                    leagues=Leagues(tiers={("international", "Gold"): 2}, super_gm={}))  # fmt: skip

    assert active(t)["Ann"][0] == "M"


def test_games_outside_the_championships_earn_no_title():
    t = rule_titles([game("2024-06-01", None, "Ann", "Bob")])

    assert t.active == {}


def test_a_player_keeps_their_career_peak_title():
    t = rule_titles(
        [
            game("2021-03-01", rl(3, "Emperor"), "Ann", "Bob"),
            game("2022-03-01", rl(4, "Emperor"), "Ann", "Bob"),
            game("2024-06-01", rl(9, "King"), "Ann", "Cat"),
        ]
    )

    assert t.active["Ann"]["title"] == "M"
    assert "Bob" not in t.active
    assert t.peaks == {"Ann": ("GM", 2022), "Bob": ("GM", 2022), "Cat": ("M", 2024)}


def test_each_year_keeps_the_best_division_played():
    t = rule_titles(
        [
            game("2021-03-01", rl(3, "Duke"), "Ann", "Bob"),
            game("2021-09-01", rl(4, "Emperor"), "Ann", "Cat"),
            game("2022-03-01", rl(5, "King"), "Ann", "Bob"),
            game("2023-03-01", None, "Ann", "Dan"),
        ]
    )

    assert {k: v for k, v in t.yearly.items() if k[0] == "Ann"} == {
        ("Ann", 2021): "GM",
        ("Ann", 2022): "M",
    }
    assert t.yearly[("Bob", 2021)] == "G"
    assert ("Dan", 2023) not in t.yearly


def test_a_recent_top_division_win_is_super_gm():
    t = rule_titles(
        [game("2024-06-01", rl(9, "Emperor"), "Ann", "Bob")],
        records=[
            season_record(
                "Ann",
                "Royal League",
                "Season 9",
                "Emperor",
                "1 / 8",
                "gold",
                "2024-05-27",
                league=("royal_league", "Emperor"),
            ),
            season_record(
                "Bob",
                "Royal League",
                "Season 9",
                "Emperor",
                "2 / 8",
                "silver",
                "2024-05-27",
                league=("royal_league", "Emperor"),
            ),
        ],
    )

    assert active(t)["Ann"] == ("SGM", 1, "Champion of Royal League Emperor (Season 9)")
    assert active(t)["Bob"] == ("GM", 1, "Played in Royal League Emperor Season 9")
    assert t.peaks == {"Ann": ("SGM", 2024), "Bob": ("GM", 2024)}


def test_an_older_top_division_win_is_a_super_gm_peak():
    ic = "International Championship"
    t = rule_titles(
        [game("2024-06-01", None, p, "Bob") for p in ("Cat", "Dan", "Eve", "Fay")],
        records=[
            season_record(
                "Cat",
                ic,
                "Season 20",
                "Grandmaster",
                "1 / 7",
                "gold",
                "2022-12-04",
                league=("international", "Grandmaster"),
            ),
            season_record(
                "Eve",
                ic,
                "Season 20",
                "Grandmaster",
                "3 / 7",
                "bronze",
                "2022-12-04",
                league=("international", "Grandmaster"),
            ),
            season_record(
                "Fay",
                ic,
                "Season 30",
                "Master 1",
                "1 / 4",
                "gold",
                "2025-08-14",
                league=("international", "Master"),
            ),
        ],
    )

    assert t.active == {}
    assert t.peaks == {"Cat": ("SGM", 2022)}


@pytest.mark.parametrize(
    ("placement", "medal", "want"),
    [
        ("1 / 7", "gold", "SGM"),
        ("1 / 40", "gold", "SGM"),
        ("1 / 8", None, "GM"),
        ("", None, "GM"),
    ],
)
def test_only_a_gold_medal_makes_a_top_division_win(placement, medal, want):
    t = rule_titles(
        [game("2024-06-01", rl(9, "Emperor"), "Ann", "Bob")],
        records=[
            season_record(
                "Ann",
                "Royal League",
                "Season 9",
                "Emperor",
                placement,
                medal,
                "2024-05-27",
                league=("royal_league", "Emperor"),
            )
        ],
    )

    assert (active(t)["Ann"][0], t.yearly[("Ann", 2024)]) == (want, want)


def test_records_add_super_gm_years_and_untitled_seasons():
    t = rule_titles(
        [
            game("2024-06-01", rl(9, "King"), "Ann", "Cat"),
            game("2021-03-01", rl(3, "Duke"), "Bob", "Cat"),
        ],
        records=[
            # a season named without its division: the record gives the year's title
            season_record(
                "Ann",
                "International Championship",
                "Season 20",
                "Grandmaster",
                "5 / 7",
                None,
                "2020-12-06",
                league=("international", "Grandmaster"),
            ),
            season_record(
                "Ann",
                "Royal League",
                "Season 9",
                "Emperor",
                "2 / 8",
                "silver",
                "2024-05-27",
                league=("royal_league", "Emperor"),
            ),
            season_record(
                "Bob",
                "Intermezzo Championship",
                "Season 13",
                "Grandmaster",
                "1 / 5",
                "gold",
                "2021-11-30",
                league=("intermezzo", "Grandmaster"),
            ),
        ],
    )

    assert {k: v for k, v in t.yearly.items() if k[0] in ("Ann", "Bob")} == {
        ("Ann", 2020): "GM",
        ("Ann", 2024): "M",
        ("Bob", 2021): "SGM",
    }


@pytest.mark.parametrize(
    ("overrides", "player", "want"),
    [
        pytest.param(
            [override("Ann", "SGM")],
            "Ann",
            ("SGM", 1, "Set in admin: r"),
            id="replaces the derived title",
        ),
        pytest.param(
            [override("Bob", "")], "Bob", None, id="an empty title takes it away"
        ),
        pytest.param(
            [override("Ann", "GM", "won the 2019 final, recorded nowhere")],
            "Ann",
            ("GM", 1, "Set in admin: won the 2019 final, recorded nowhere"),
            id="gives its reason",
        ),
        pytest.param(
            [override("Cat", "GM")], "Cat", None, id="still needs a recent game"
        ),
    ],
)
def test_a_title_set_in_admin(overrides, player, want):
    t = rule_titles(
        [game("2024-06-01", rl(9, "Duke"), "Ann", "Bob")], overrides=overrides
    )

    assert active(t).get(player) == want


# End to end, on Postgres: titles derived from matches and written per run.


def test_the_reigning_champion_is_the_latest_seasons_winner():
    t = rule_titles(
        [
            game("2024-06-01", rl(9, "Duke"), "Ann", "Bob"),
            game("2024-06-02", None, "alder440", "Marten_Fisher", "kittiwake"),
        ],
        champions=[("Marten_Fisher", 2024, 1), ("pipit4", 2024, 2), ("alder440", 2025, 1), ("kittiwake", 2025, 2)],
    )  # fmt: skip

    # Not last season's winner, and not this season's runner-up.
    assert {p for p, d in t.active.items() if d["title"] == "WC"} == {"alder440"}


def test_a_world_championship_podium_is_a_peak_in_its_year():
    t = rule_titles(
        [
            game("2024-06-01", rl(9, "King"), "Willow_Tree", "Bob"),
            game("2024-06-02", None, "alder440", "Ember_Wolf", "Linnet"),
        ],
        champions=[("Willow_Tree", 2022, 1), ("Ember_Wolf", 2022, 2), ("Linnet", 2022, 3), ("Willow_Tree", 2023, 1),
                   ("alder440", 2025, 1)],
    )  # fmt: skip

    assert {
        p: t.peaks[p] for p in ("Willow_Tree", "alder440", "Ember_Wolf", "Linnet")
    } == {
        "Willow_Tree": ("WC", 2023),
        "alder440": ("WC", 2025),
        "Ember_Wolf": ("WCS", 2022),
        "Linnet": ("WCB", 2022),
    }
    # A past champion's active title is the division they play in now.
    assert active(t)["Willow_Tree"][0] == "M"


@pytest.mark.parametrize(
    ("won_the_league", "worlds_place", "want"),
    [
        (True, 3, "SGM"),
        (True, 2, "SGM"),
        (True, 1, "WC"),
        (False, 3, "WCB"),
        (False, 2, "WCS"),
        (False, None, "GM"),
    ],
)
def test_a_years_title_is_its_best_by_the_ranking(won_the_league, worlds_place, want):
    # Ann's peak is her 2023 world title, so 2022's title comes from 2022 alone.
    t = rule_titles(
        [
            game("2022-06-01", rl(5, "Emperor"), "Ann", "Bob"),
            game("2024-06-01", rl(9, "Duke"), "Ann", "Bob"),
        ],
        records=[
            season_record("Ann", "Royal League", "Season 5", "Emperor", "1 / 8" if won_the_league else "2 / 8",
                          "gold" if won_the_league else "silver", "2022-05-27", league=("royal_league", "Emperor")),
        ],
        champions=[("Ann", 2023, 1)] + ([("Ann", 2022, worlds_place)] if worlds_place else []),
    )  # fmt: skip

    assert t.yearly[("Ann", 2022)] == want


def test_a_world_championship_podium_is_its_years_title_with_no_league_played():
    t = rule_titles(
        [game("2024-06-01", rl(9, "Duke"), "Ann", "Bob")],
        champions=[("Ann", 2021, 3), ("Ann", 2022, 2)],
    )

    assert (t.yearly.get(("Ann", 2021)), t.yearly.get(("Ann", 2022))) == ("WCB", "WCS")


def test_an_undated_top_division_win_is_a_peak_but_no_recent_or_year_title():
    t = rule_titles(
        [game("2024-06-01", rl(9, "King"), "Ann", "Bob")],
        records=[
            season_record("Ann", "Royal League", "Season 1", "Emperor", "1 / 2", "gold", "",
                          league=("royal_league", "Emperor"))
        ],
    )  # fmt: skip

    assert (active(t)["Ann"][0], t.peaks["Ann"], t.yearly[("Ann", 2024)]) == (
        "M",
        ("SGM", None),
        "M",
    )


def test_same_day_games_pick_later_reason_by_finish_time():
    g1 = game(
        "2024-06-01",
        intl(35, "Bronze"),
        "Ann",
        "Bob",
        finished_at=datetime(2024, 6, 1, 10, 0, tzinfo=UTC),
        game_id=1,
    )
    g2 = game(
        "2024-06-01",
        rl(9, "Count"),
        "Ann",
        "Cat",
        finished_at=datetime(2024, 6, 1, 15, 0, tzinfo=UTC),
        game_id=2,
    )
    t1 = badge_titles([g1, g2], CUTOFF, [], [], [], LEAGUES)
    assert (
        t1.active[player("Ann")]["badge_reason"]
        == "Played in Royal League Count Season 9"
    )

    t2 = badge_titles([g2, g1], CUTOFF, [], [], [], LEAGUES)
    assert (
        t2.active[player("Ann")]["badge_reason"]
        == "Played in Royal League Count Season 9"
    )


def test_same_day_games_tiebreak_by_game_id_when_finish_time_equal_or_missing():
    g1 = game(
        "2024-06-01",
        intl(35, "Bronze"),
        "Ann",
        "Bob",
        game_id=10,
    )
    g2 = game(
        "2024-06-01",
        rl(9, "Count"),
        "Ann",
        "Cat",
        game_id=20,
    )
    t1 = badge_titles([g1, g2], CUTOFF, [], [], [], LEAGUES)
    assert (
        t1.active[player("Ann")]["badge_reason"]
        == "Played in Royal League Count Season 9"
    )

    t2 = badge_titles([g2, g1], CUTOFF, [], [], [], LEAGUES)
    assert (
        t2.active[player("Ann")]["badge_reason"]
        == "Played in Royal League Count Season 9"
    )

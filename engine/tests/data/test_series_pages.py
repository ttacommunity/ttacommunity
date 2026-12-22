from datetime import date

import pytest

from tta_ratings_engine.data.series_pages import (
    circuit_figures,
    cup_podiums,
    grand_slams_board,
    ladders_board,
    legends,
    tournaments_in,
    worlds_board,
)

IDS: dict[str, int] = {}


def match(
    tournament, *players, day=date(2025, 1, 1), match_id=0, slug=None, season=None
):
    """A game row as derive_tournaments reads it, placed in season of catalogue tournament slug, each player with an
    invented id."""
    return {
        "match_id": match_id,
        "tournament": tournament,
        "catalogue_slug": slug,
        "catalogue_season": season,
        "date": day,
        "player_count": len(players),
        "players": [p for p, _ in players],
        "player_ids": [IDS.setdefault(p, len(IDS) + 1) for p, _ in players],
        "places": [1 + sum(1 for _, o in players if o > s) for _, s in players],
        "cultures": [max(s, 0) for _, s in players],
        "outcomes": ["finished" if s >= 0 else "timed_out" for _, s in players],
        "game_points": [None for _ in players],
    }


def numbered(*rows):
    return [{**r, "match_id": i} for i, r in enumerate(rows, start=1)]


def node(slug, kind="cup", parent=None, group=False):
    """A catalogue tournament, or a group where group is set, placed in the group parent."""
    return {"slug": slug, "kind": kind, "is_group": group, "parent": parent}


def played(slug, season, n=1):
    """Returns n games played in season of tournament slug."""
    return [
        match(f"{slug} {season}", ("a", 1), ("b", 2), slug=slug, season=season)
        for _ in range(n)
    ]


CATALOGUE = [
    node("league", "league"),
    node("cups", "cup", group=True),
    node("open", parent="cups"),
    node("burn", parent="cups"),
    node("champs", "series", group=True),
    node("champs_2023", parent="champs"),
    node("champs_2024", parent="champs"),
    node("champs_2025", parent="champs"),
    node("circuit", "group", group=True),
    node("finals", "series", parent="circuit", group=True),
    node("finals_1", parent="finals"),
    node("finals_2", parent="finals"),
    node("special", parent="circuit"),
]
SEASONS = [
    {"series": s, "season": n}
    for s, n in (("league", "1"), ("league", "2"), ("league", "3"), ("open", "2023"), ("open", "2024"),
                 ("burn", "1"), ("champs_2023", ""), ("champs_2024", ""), ("champs_2025", ""), ("finals_1", "A"),
                 ("finals_1", "B"), ("finals_2", "A"), ("special", "2023"))
]  # fmt: skip
GAMES = [
    *played("league", "2", 3),
    *played("open", "2023", 2),
    *played("open", "2024"),
    *played("burn", "1"),
    *played("champs_2023", "", 2),
    *played("champs_2024", ""),
    *played("finals_1", "A"),
    *played("finals_1", "B"),
    *played("finals_2", "A"),
    *played("special", "2023"),
]


@pytest.mark.parametrize(
    ("slug", "want"),
    [
        ("open", (3, 2)),  # a tournament: each season with games
        ("league", (3, 2)),  # season 1 has only a finish date; season 3 nothing
        ("cups", (4, 3)),  # a cup group adds up its tournaments' editions
        ("champs", (3, 2)),  # a series group: each tournament with an edition is one
        ("finals", (3, 2)),
        (
            "circuit",
            (4, 3),
        ),  # a group of a series and a tournament adds up their editions
    ],
)
def test_circuit_figures_count_games_and_editions_by_the_catalogue(slug, want):
    got = circuit_figures(CATALOGUE, SEASONS, GAMES, {("league", 1): "2017-06-15"})

    assert got[slug] == want, f"{slug}: got {got[slug]}, want {want}"


def test_circuit_figures_leave_out_a_tournament_with_nothing_played_or_finished():
    got = circuit_figures(CATALOGUE, SEASONS, GAMES, {})

    assert "champs_2025" not in got
    assert got["champs_2024"] == (1, 1)


def test_a_game_counts_where_the_catalogue_places_it_not_by_its_name():
    rows = [
        *GAMES,
        match("open 2025 Slam", ("a", 1), ("b", 2), slug="elsewhere", season="2025"),
    ]

    got = circuit_figures([*CATALOGUE, node("elsewhere")], SEASONS, rows, {})

    assert got["cups"] == (4, 3)
    assert got["elsewhere"] == (1, 1)


@pytest.mark.parametrize(
    ("move", "want"),
    [
        ("into", {"cups": (5, 4), "circuit": (3, 2)}),
        ("out of", {"cups": (3, 2), "circuit": (4, 3)}),
    ],
)
def test_moving_a_tournament_changes_its_groups_figures(move, want):
    if move == "into":
        catalogue = [
            {**n, "parent": "cups"} if n["slug"] == "special" else n for n in CATALOGUE
        ]
    else:
        catalogue = [
            {**n, "parent": None} if n["slug"] == "burn" else n for n in CATALOGUE
        ]

    got = circuit_figures(catalogue, SEASONS, GAMES, {})

    assert {g: got[g] for g in want} == want


@pytest.mark.parametrize(
    ("group", "want"),
    [
        ("cups", {"open", "burn"}),
        (
            "circuit",
            {"finals_1", "finals_2", "special"},
        ),  # through the series group inside it
        ("open", set()),  # a tournament holds none
        ("unknown", set()),
    ],
)
def test_tournaments_in_a_group_at_any_depth(group, want):
    assert tournaments_in(CATALOGUE, group) == want


def test_the_world_championship_board_lists_recent_champions_first():
    placements = [
        {"season": 2023, "player": "Willow_Tree", "place": 1},
        {"season": 2025, "player": "alder440", "place": 1},
        {"season": 2025, "player": "Grebe", "place": 2},
        {"season": 2024, "player": "Marten_Fisher", "place": 1},
        {"season": 2024, "player": "flicker", "place": 2},
        {"season": 2025, "player": "stilt_x111", "place": 3},
        {"season": 2022, "player": "Ember_Wolf", "place": 1},
    ]
    got = worlds_board(placements)
    assert [
        (b["player"], b["title"], b["gold"], b["silver"], b["bronze"]) for b in got
    ] == [
        ("alder440", "WC", 1, 0, 0),
        ("Marten_Fisher", "WC", 1, 0, 0),
        ("Willow_Tree", "WC", 1, 0, 0),
        ("Ember_Wolf", "WC", 1, 0, 0),
        ("Grebe", "GM", 0, 1, 0),
        ("flicker", "GM", 0, 1, 0),
        ("stilt_x111", "GM", 0, 0, 1),
    ]


def podium(cup, season, finished, *players, final=""):
    return [
        {
            "cup": cup,
            "season": season,
            "final": final,
            "finished": finished,
            "place": place,
            "player": p,
        }
        for place, p in enumerate(players, start=1)
    ]


def test_grand_slams_board_counts_every_recorded_cup_year():
    podiums = [
        *podium("wimbledon", "2023", date(2024, 4, 6), "fay", "gus"),
        *podium("wimbledon", "2024", date(2025, 2, 24), "fay", "ann"),
        # Slow Burn "2024" started that year and finished in 2026.
        *podium("slow_burn", "2024", date(2026, 8, 31), "bob", "ann", "cat"),
        *podium(
            "french_open",
            "2025",
            date(2026, 5, 19),
            "ann",
            "bob",
            "cat",
            final="odd games",
        ),
        *podium("eiffel_tower", "3", date(2025, 11, 30), "cat", "dan", "bob"),
    ]
    names = {
        "wimbledon": "Wimbledon",
        "slow_burn": "Slow Burn",
        "french_open": "French Open",
        "eiffel_tower": "Eiffel Tower",
    }

    got = grand_slams_board(
        podiums, names, {"wimbledon", "slow_burn", "french_open", "eiffel_tower"}
    )

    assert [
        (b["player"], b["gold"], b["silver"], b["bronze"], b["details"]) for b in got
    ] == [
        ("fay", 2, 0, 0, "Wimbledon 2023 Champion, Wimbledon 2024 Champion"),
        (
            "ann",
            1,
            2,
            0,
            "Wimbledon 2024 Runner-Up, French Open 2025 (odd games) Champion",
        ),
        (
            "bob",
            1,
            1,
            1,
            "Eiffel Tower S3 3rd Place, French Open 2025 (odd games) Runner-Up",
        ),
        (
            "cat",
            1,
            0,
            2,
            "Eiffel Tower S3 Champion, French Open 2025 (odd games) 3rd Place",
        ),
        ("dan", 0, 1, 0, "Eiffel Tower S3 Runner-Up"),
        ("gus", 0, 1, 0, "Wimbledon 2023 Runner-Up"),
    ]


@pytest.mark.parametrize(
    ("name", "recorded", "worked", "admin", "want"),
    [
        ("worked out alone", [], ["ann"], [], ["ann"]),
        ("the recorded one over the worked-out one", ["bob"], ["ann"], [], ["bob"]),
        ("admin's over both", ["bob"], ["ann"], ["cat"], ["cat"]),
    ],
)
def test_a_cups_podium_is_admins_then_recorded_then_worked_out(
    name, recorded, worked, admin, want
):
    def of(*players):
        return podium("wimbledon", "2024", date(2025, 2, 24), *players)

    got = cup_podiums(of(*recorded), of(*worked), of(*admin))

    assert [p["player"] for p in got] == want, name


def test_another_seasons_worked_out_podium_stays():
    got = cup_podiums(
        podium("wimbledon", "2024", date(2025, 2, 24), "bob"),
        podium("wimbledon", "2025", date(2025, 12, 14), "ann"),
        podium("wimbledon", "2023", date(2024, 4, 6), "cat"),
    )

    assert sorted(p["player"] for p in got) == ["ann", "bob", "cat"]


def test_grand_slams_board_counts_only_the_cups_in_its_group():
    podiums = [
        *podium("wimbledon", "2024", date(2025, 2, 24), "fay"),
        *podium("leaderboard_trophy", "2025", date(2025, 12, 31), "ann", "bob", "cat"),
    ]

    got = grand_slams_board(podiums, {}, {"wimbledon", "leaderboard_trophy"})

    assert [b["player"] for b in got] == ["ann", "fay", "bob", "cat"]


def test_grand_slams_board_names_a_cup_by_its_slug_when_the_catalogue_has_no_name():
    got = grand_slams_board(
        podium("wimbledon", "2024", date(2025, 2, 24), "fay"), {}, {"wimbledon"}
    )

    assert got[0]["details"] == "wimbledon 2024 Champion"


def test_ladders_board_counts_ladder_wins_for_players_of_30_games():
    rows = []
    for n in range(30):
        # ann wins 20 of 30, bob 10; cat plays 29 games and is left out.
        winner = ("ann", 90) if n < 20 else ("bob", 90)
        loser = ("bob", 80) if n < 20 else ("ann", 80)
        third = [("cat", 70)] if n < 29 else [("dan", 70)]
        rows.append(
            match(f"Round {n}", winner, loser, *third, slug="ladder", season="30")
        )
    got = ladders_board(numbered(*rows), {"ladder"})
    assert [(b["player"].name, b["games"], b["wins"], b["win_rate"]) for b in got] == [
        ("ann", 30, 20, 66.7),
        ("bob", 30, 10, 33.3),
    ]


def test_ladders_board_counts_the_games_of_the_tournaments_in_its_group_whatever_their_names():
    rows = [
        match(f"ML_r{n}", ("ann", 90), ("bob", 80), slug="ladder", season="1")
        for n in range(30)
    ]
    rows.append(
        match(
            "Mercurial Season 2 - game 1",
            ("bob", 90),
            ("ann", 80),
            slug="elsewhere",
            season="2",
        )
    )

    got = ladders_board(numbered(*rows), {"ladder"})

    assert [(b["player"].name, b["games"], b["wins"]) for b in got] == [
        ("ann", 30, 30),
        ("bob", 30, 0),
    ]


def medal(player, gold=0, silver=0, bronze=0):
    return {"player": player, "gold": gold, "silver": silver, "bronze": bronze}


def test_legends_sum_the_four_major_circuits_as_upstream():
    boards = {
        "worlds": [medal("wc", gold=1), medal("vice", silver=1)],
        "international": [
            medal("ann", gold=2),
            medal("wc", gold=1, bronze=1),
            medal("one", bronze=1),
        ],
        "intermezzo": [medal("bob", gold=2), medal("ann", silver=1)],
        "royal_league": [medal("cat", silver=1, bronze=1)],
        "grand_slams": [medal("cup", gold=9)],
    }
    got = legends(boards)
    # Titles first (golds), World titles break ties, then medals; a player
    # with no title needs two medals; ties keep the order first seen.
    assert [
        (
            r["player"],
            r["world_titles"],
            r["international_titles"],
            r["intermezzo_titles"],
            r["royal_league_titles"],
            r["gold"],
            r["silver"],
            r["bronze"],
        )
        for r in got
    ] == [
        ("wc", 1, 1, 0, 0, 2, 0, 1),
        ("ann", 0, 2, 0, 0, 2, 1, 0),
        ("bob", 0, 0, 2, 0, 2, 0, 0),
        ("cat", 0, 0, 0, 0, 0, 1, 1),
    ]

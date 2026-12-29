from datetime import date

import pytest
from builders import add_ruleset, add_teams

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import derive_podiums
from tta_ratings_engine.data.seats import Seat
from tta_ratings_engine.data.team_tables import (
    Team,
    derive_team_tables,
    shared_name,
    team_groups,
    team_table,
)

RED, BLUE, GREEN = Team(1, "Red"), Team(2, "Blue"), Team(3, "Green")
TEAMS = {"Ann": RED, "Bob": RED, "Al": RED, "Cat": BLUE, "Dan": BLUE, "Cy": BLUE, "Eve": GREEN, "Flo": GREEN}  # fmt: skip
P = {name: Player(name, n) for n, name in enumerate([*TEAMS, "Gus"], 1)}
TEAM_OF = {P[name]: team for name, team in TEAMS.items()}
WRITTEN = ("weakerPlayer", "headToHead", "cultureShare")


def game(*seats):
    """A game from (name, points) or (name, points, culture, outcome) in order of place."""
    return [
        Seat(P[s[0]], place, *(s[2:] or (100.0 - place, "finished")), s[1])
        for place, s in enumerate(seats, 1)
    ]


def shown(lines):
    return ", ".join(f"{x.place} {x.team.name} {x.points:g}" for x in lines)


LEVEL_BOARDS = [
    [game(("Ann", 6), ("Cat", 3), ("Gus", 1), ("Eve", 0))],
    [game(("Dan", 6), ("Bob", 3), ("Gus", 1), ("Flo", 0))],
]


@pytest.mark.parametrize(
    ("name", "boards", "scorers", "tiebreaks", "rulings", "want"),
    [
        ("a team's points are its players' together",
         [[game(("Ann", 5), ("Cat", 2), ("Eve", 0))], [game(("Dan", 5), ("Bob", 2), ("Flo", 0))], [game(("Al", 3), ("Cy", 0))]],
         3, (), {}, "1 Red 10, 2 Blue 7, 3 Green 0"),
        ("only a team's best players count",
         [[game(("Ann", 5), ("Cat", 4), ("Eve", 0))], [game(("Bob", 1), ("Dan", 4))], [game(("Al", 1), ("Cy", 4))]],
         2, (), {}, "1 Blue 8, 2 Red 6, 3 Green 0"),
        ("level teams share a place with no tiebreak", LEVEL_BOARDS, 2, (), {}, "1 Blue 9, 1 Red 9, 3 Green 0"),
        ("the weaker player's points split them",
         [[game(("Ann", 5), ("Cat", 3))], [game(("Dan", 3), ("Bob", 1))]], 2, WRITTEN, {}, "1 Blue 6, 2 Red 6"),
        ("then the place in the last board's four-player game", LEVEL_BOARDS, 2, ("weakerPlayer", "lastBoard"), {},
         "1 Blue 9, 2 Red 9, 3 Green 0"),
        ("then the games finished ahead of each other",
         [[game(("Ann", 3, 100, "finished"), ("Cat", 3, 200, "finished")), game(("Bob", 3), ("Gus", 0)), game(("Dan", 3), ("Gus", 0))]],
         2, WRITTEN, {}, "1 Red 6, 2 Blue 6"),
        ("then the share of culture, half the winner's for a player who resigned",
         [[game(("Gus", 0, 200, "finished"), ("Ann", 3, 0, "resigned")), game(("Gus", 0, 200, "finished"), ("Cat", 3, 90, "finished")),
           game(("Bob", 3), ("Gus", 0)), game(("Dan", 3), ("Gus", 0))]], 2, WRITTEN, {}, "1 Red 6, 2 Blue 6"),
        ("a ruling puts level teams in order before any tiebreak", LEVEL_BOARDS, 2, ("weakerPlayer", "lastBoard"),
         {RED: 1, BLUE: 2}, "1 Red 9, 2 Blue 9, 3 Green 0"),
        ("a ruling moves no team past one with more points", LEVEL_BOARDS, 2, (), {GREEN: 1}, "1 Blue 9, 1 Red 9, 3 Green 0"),
    ],
)  # fmt: skip
def test_a_table_ranks_teams(name, boards, scorers, tiebreaks, rulings, want):
    got = shown(team_table(boards, TEAM_OF, scorers, tiebreaks, rulings))

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_line_gives_each_player_their_points_most_first():
    lines = team_table([[game(("Cat", 5), ("Bob", 2), ("Ann", 0))]], TEAM_OF, 2, ())

    red = next(x for x in lines if x.team == RED)
    assert [(p.name, n) for p, n in red.players] == [("Bob", 2), ("Ann", 0)]


def test_groups_with_a_team_in_common_are_one_table():
    groups = {
        10: [game(("Ann", 3), ("Cat", 0))],
        11: [game(("Eve", 3), ("Gus", 0))],
        12: [game(("Dan", 3), ("Bob", 0))],
        13: [game(("Gus", 3), ("Gus", 0))],
    }

    assert team_groups(groups, TEAM_OF) == [[10, 12], [11]]


@pytest.mark.parametrize(
    ("names", "want"),
    [
        (["Apple A", "Apple B"], "Apple"),
        (["Banana 1A", "Banana 1B"], "Banana 1"),
        (["Quad 10A", "Quad 10B", "Quad 10C"], "Quad 10"),
        (["Duels 1"], "Duels 1"),
    ],
)
def test_a_table_is_named_by_what_its_groups_names_share(names, want):
    assert shared_name(names) == want


@pytest.fixture
def nations(conn, add_match):
    """A season of two teams of two, played over boards A and B, that CGE has finished, and a single-player group."""
    for group, day, names in (("Top A", 1, "Ann Cat"), ("Top B", 2, "Bob Dan"), ("Solo", 3, "Eve Gus")):  # fmt: skip
        add_match(*zip(names.split(), (90, 80), strict=True), day=date(2024, 1, day), placed="nations", stage="", group=group)  # fmt: skip
    conn.execute(
        "UPDATE series SET ruleset_id = %s WHERE slug = 'nations'",
        (add_ruleset(conn, "by team", "team_points", team_tiebreaks=""),),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_2p) SELECT series_id, '{3,0}' FROM series"
    )
    conn.execute(
        "INSERT INTO cge_tournaments (cge_tournament, name, status, cge_state) VALUES (77, 'Nations', 'finished', 'finished')"
    )
    conn.execute(
        "UPDATE stages SET team_scorers = 2, cge_tournament = 77, cge_stage_number = 1"
    )
    conn.execute(
        "UPDATE groups SET cge_group = CASE name WHEN 'Top A' THEN 1 WHEN 'Top B' THEN 2 ELSE 3 END"
    )
    add_teams(conn, "nations", Red=("Ann", "Bob"), Blue=("Cat", "Dan"))


def test_a_run_tables_the_teams_and_not_the_single_players(conn, run_id, nations):
    derive_team_tables(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT x.name, string_agg(x.place || ' ' || t.name || ' ' || x.points, ', ' ORDER BY x.place) AS line, "
        "bool_and(finished) AS finished FROM team_tables x JOIN teams t USING (team_id) GROUP BY 1"
    ).fetchall()
    assert rows == [{"name": "Top", "line": "1 Red 6, 2 Blue 0", "finished": True}]


def test_each_player_takes_their_team_s_place_on_the_podium(conn, run_id, nations):
    derive_podiums(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT place, string_agg(p.name, ' ' ORDER BY p.name) AS players FROM tournament_derived_podiums "
        "JOIN players p USING (player_id) GROUP BY 1 ORDER BY 1"
    ).fetchall()
    assert [(r["place"], r["players"]) for r in rows] == [(1, "Ann Bob"), (2, "Cat Dan")]  # fmt: skip


def test_a_stage_without_team_scorers_has_no_team_table(conn, run_id, nations):
    conn.execute("UPDATE stages SET team_scorers = NULL")

    derive_team_tables(conn=conn, run_id=run_id)

    assert conn.execute("SELECT count(*) AS n FROM team_tables").fetchone()["n"] == 0

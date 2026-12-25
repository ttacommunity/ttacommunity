from datetime import date

import pytest
from builders import new_run

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import Seat
from tta_ratings_engine.data.teams import (
    TeamGame,
    derive_teams,
    sides,
    team_name,
    team_podium,
    team_records,
    winner,
)

NAMES = ["Ann", "Bob", "Cat", "Dan", "Eve", "Fay", "Gus", "Hal", "Ida", "Jon"]
IDS = {n: i for i, n in enumerate(NAMES, 1)}


def game(*seats, stage=1, day=date(2024, 1, 1)):
    """A game from its seats in starting order, each (name, culture), then its outcome and place where given."""
    return TeamGame(
        stage,
        day,
        [
            Seat(Player(name, IDS[name]), place, culture, outcome, None)
            for name, culture, outcome, place in (
                (*s, "finished", 0)[:4] for s in seats
            )
        ],
    )


def match(a, b, c, d, *, stage=1, day=date(2024, 1, 1)):
    """A game team a+b wins against c+d, seated A B B A."""
    return game((a, 200), (c, 100), (d, 100), (b, 200), stage=stage, day=day)


def named(pair):
    return None if pair is None else team_name(pair)


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        (
            "partners are the players who share their games, wherever they sit",
            [
                game(("Ann", 1), ("Bob", 1), ("Cat", 1), ("Dan", 1)),
                game(("Bob", 1), ("Eve", 1), ("Ann", 1), ("Fay", 1)),
                game(("Dan", 1), ("Eve", 1), ("Fay", 1), ("Cat", 1)),
            ],
            [
                ("Team Ann Bob", "Team Cat Dan"),
                ("Team Ann Bob", "Team Eve Fay"),
                ("Team Cat Dan", "Team Eve Fay"),
            ],
        ),
        (
            "a single game pairs the first with the last to start, and the two between",
            [game(("Dan", 1), ("Bob", 1), ("Cat", 1), ("Ann", 1))],
            [("Team Ann Dan", "Team Bob Cat")],
        ),
        (
            "a team met once is the two left beside a known team",
            [
                game(("Ann", 1), ("Bob", 1), ("Cat", 1), ("Dan", 1)),
                game(("Ann", 1), ("Bob", 1), ("Eve", 1), ("Fay", 1)),
            ],
            [("Team Ann Bob", "Team Cat Dan"), ("Team Ann Bob", "Team Eve Fay")],
        ),
        (
            "a game of three has no teams",
            [game(("Ann", 1), ("Bob", 1), ("Cat", 1))],
            [None],
        ),
    ],
)
def test_a_games_four_players_are_two_teams(name, games, want):
    got = [
        None if s is None else tuple(sorted(named(t) for t in s)) for s in sides(games)
    ]

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_team_is_named_by_its_players_in_alphabetical_order():
    got = team_name((Player("bob", 2), Player("Ann", 1)))

    assert got == "Team Ann bob"


@pytest.mark.parametrize(
    ("name", "seats", "want"),
    [
        (
            "the higher cultures together win",
            [("Ann", 200), ("Cat", 190), ("Dan", 50), ("Bob", 20)],
            "Team Cat Dan",
        ),
        (
            "a resignation loses for the team",
            [("Ann", 300), ("Cat", 10), ("Dan", 10), ("Bob", 0, "resigned")],
            "Team Cat Dan",
        ),
        (
            "a time-out loses for the team",
            [("Ann", 0, "timed_out"), ("Cat", 10), ("Dan", 10), ("Bob", 300)],
            "Team Cat Dan",
        ),
        (
            "level cultures are a draw",
            [("Ann", 100), ("Cat", 120), ("Dan", 80), ("Bob", 100)],
            None,
        ),
        (
            "the team of the first to give up loses, though the others resign after",
            [("Ann", 0, "resigned", 2), ("Cat", 47), ("Dan", 0, "resigned", 4), ("Bob", 0, "resigned", 3)],
            "Team Ann Bob",
        ),
        (
            "a time-out loses for the team, whoever resigns",
            [("Ann", 0, "resigned", 3), ("Cat", 0, "timed_out", 4), ("Dan", 9), ("Bob", 0, "resigned", 2)],
            "Team Ann Bob",
        ),
        (
            "both teams timing out is no result",
            [("Ann", 0, "timed_out", 4), ("Cat", 0, "timed_out", 4), ("Dan", 5), ("Bob", 9)],
            None,
        ),
    ],
)  # fmt: skip
def test_a_team_game_is_won_on_the_teams_cultures(name, seats, want):
    g = game(*seats)
    (a, b) = sides([g])[0]

    got = named(winner(g, a, b))

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_team_s_record_counts_its_games():
    games = [
        match("Ann", "Bob", "Cat", "Dan"),
        match("Ann", "Bob", "Eve", "Fay"),
        match("Eve", "Fay", "Cat", "Dan"),
        game(("Cat", 100), ("Ann", 100), ("Bob", 100), ("Dan", 100)),
    ]

    got = {team_name(t): tuple(r) for t, r in team_records(games).items()}

    assert got == {
        "Team Ann Bob": (3, 2, 1, 0),
        "Team Cat Dan": (3, 0, 1, 2),
        "Team Eve Fay": (2, 1, 0, 1),
    }


def semis(stage=1):
    return [
        match("Ann", "Bob", "Cat", "Dan", stage=stage),
        match("Eve", "Fay", "Gus", "Hal", stage=stage),
    ]


LATER = date(2024, 2, 1)


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        (
            "the final's winner and loser, then the third-place game's winner",
            [
                *semis(),
                match("Gus", "Hal", "Cat", "Dan", stage=2, day=LATER),
                match("Eve", "Fay", "Ann", "Bob", stage=2, day=LATER),
            ],
            ["Team Eve Fay", "Team Ann Bob", "Team Gus Hal"],
        ),
        (
            "no third-place game, no third place",
            [*semis(), match("Ann", "Bob", "Eve", "Fay", stage=2, day=LATER)],
            ["Team Ann Bob", "Team Eve Fay"],
        ),
        (
            "a drawn final gives no podium",
            [
                *semis(),
                game(("Ann", 9), ("Eve", 9), ("Fay", 9), ("Bob", 9), stage=2, day=LATER),
            ],
            [],
        ),
        (
            "a last stage of more than a final and a third-place game is not a final",
            [
                *semis(),
                match("Ida", "Jon", "Cat", "Dan"),
                match("Ann", "Bob", "Eve", "Fay", stage=2, day=LATER),
                match("Gus", "Hal", "Cat", "Dan", stage=2, day=LATER),
                match("Ida", "Jon", "Cat", "Dan", stage=2, day=LATER),
            ],
            [],
        ),
        (
            "a last game between teams that did not both win before it is no final",
            [*semis(), match("Ann", "Bob", "Gus", "Hal", stage=2, day=LATER)],
            [],
        ),
        ("no games, no podium", [], []),
    ],
)  # fmt: skip
def test_a_team_podium_comes_from_the_final_and_the_third_place_game(name, games, want):
    got = [team_name(t) for _, t in team_podium(games)]

    assert got == want, f"{name}: got = {got}, want {want}"


def under(conn, parent, *slugs, teams=False, cge_state=None):
    """Puts test series slugs under group parent, made if missing (played by teams where said), and gives each a
    CGE tournament in cge_state where given."""
    conn.execute(
        "INSERT INTO series (slug, name, is_group, teams) VALUES (%s, %s, true, %s) ON CONFLICT (slug) DO NOTHING",
        (parent, parent, teams),
    )
    conn.execute(
        "UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = %s) WHERE slug = ANY(%s)",
        (parent, list(slugs)),
    )
    if cge_state:
        conn.execute(
            "INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, cge_state) "
            "SELECT 9500 + s.series_id, s.slug, '', s.series_id, %s FROM series s WHERE s.slug = ANY(%s)",
            (cge_state, list(slugs)),
        )
    conn.commit()


def test_a_run_keeps_each_edition_s_teams_and_a_finished_one_s_podium(conn, add_match):
    def won(a, b, c, d, *, series, stage, day=date(2024, 1, 1)):
        add_match((a, 200), (c, 100), (d, 100), (b, 200), placed=series, stage=stage, day=day)  # fmt: skip

    for series in ("done", "open"):
        won("Ann", "Bob", "Cat", "Dan", series=series, stage="Semi-finals")
        won("Eve", "Fay", "Gus", "Hal", series=series, stage="Semi-finals")
        won("Eve", "Fay", "Ann", "Bob", series=series, stage="Final", day=LATER)
        won("Cat", "Dan", "Gus", "Hal", series=series, stage="Final", day=LATER)
    won("Ann", "Bob", "Cat", "Dan", series="groups", stage="Groups")
    won("Ann", "Bob", "Cat", "Dan", series="last_eight", stage="Final", day=LATER)
    won("Ann", "Bob", "Cat", "Dan", series="singles", stage="Final")
    under(conn, "two_parts", "groups", "last_eight", cge_state="finished")
    under(conn, "duos", "done", "two_parts", teams=True, cge_state="finished")
    under(conn, "duos", "open", cge_state="running")
    under(conn, "others", "singles", cge_state="finished")
    run_id = new_run(conn)

    derive_teams(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT t.series, a.name || ' ' || b.name AS team, t.played, t.won, t.place, t.finished "
        "FROM tournament_teams t JOIN players a ON a.player_id = t.player_a JOIN players b ON b.player_id = t.player_b "
        "WHERE t.run_id = %s ORDER BY t.series, t.place, team",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("done", "Eve Fay", 2, 2, 1, LATER),
        ("done", "Ann Bob", 2, 1, 2, LATER),
        ("done", "Cat Dan", 2, 1, 3, LATER),
        ("done", "Gus Hal", 2, 0, None, None),
        ("open", "Ann Bob", 2, 1, None, None),
        ("open", "Cat Dan", 2, 1, None, None),
        ("open", "Eve Fay", 2, 2, None, None),
        ("open", "Gus Hal", 2, 0, None, None),
        ("two_parts", "Ann Bob", 2, 2, None, None),
        ("two_parts", "Cat Dan", 2, 0, None, None),
    ]

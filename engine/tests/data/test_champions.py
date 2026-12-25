from datetime import date
from itertools import count

import pytest
from builders import new_run

from tta_ratings_engine.data.champions import (
    derive_season_champions,
    top_group_champions,
)
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import Seat

IDS = {"Ann": 1, "Bob": 2, "Cat": 3}


def game(*places):
    """A game's seats from (name, place, culture)."""
    return [Seat(Player(n, IDS[n]), place, culture, "finished", None) for n, place, culture in places]  # fmt: skip


def beats(winner, loser):
    return game((winner, 1, 100), (loser, 2, 90))


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        ("one game's winner", [game(("Ann", 1, 150), ("Bob", 2, 140), ("Cat", 3, 130))], [("Ann", 2.0, False)]),
        ("a shared first place is shared", [game(("Ann", 1, 146), ("Bob", 1, 146), ("Cat", 3, 120))],
         [("Ann", 1.5, True), ("Bob", 1.5, True)]),
        ("a best-of-3 match counts once, not its games",
         [beats("Ann", "Bob"), beats("Ann", "Bob"), beats("Bob", "Ann"),
          beats("Bob", "Cat"), beats("Bob", "Cat"), beats("Bob", "Cat"),
          beats("Ann", "Cat"), beats("Ann", "Cat"), beats("Cat", "Ann")], [("Ann", 2.0, False)]),
        ("a drawn match is half each", [game(("Ann", 1, 173), ("Bob", 1, 173)), beats("Ann", "Cat"), beats("Cat", "Bob")],
         [("Ann", 1.5, False)]),
        ("a circle is shared by all", [beats("Ann", "Bob"), beats("Bob", "Cat"), beats("Cat", "Ann")],
         [("Ann", 1.0, True), ("Bob", 1.0, True), ("Cat", 1.0, True)]),
        ("no games, no champion", [], []),
    ],
)  # fmt: skip
def test_a_top_group_is_won_on_match_points(name, games, want):
    got = [
        (c.player.name, c.match_points, c.shared) for c in top_group_champions(games)
    ]

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_champion_holds_their_points_in_the_group():
    champions = top_group_champions([beats("Ann", "Bob"), beats("Ann", "Cat")])

    assert [c.points for c in champions] == [200.0]


CGE_GROUP = count(900_001)


def in_group(
    conn,
    add_match,
    players,
    *,
    series,
    stage,
    group,
    cge_group,
    day=date(2024, 1, 1),
    state="played",
):
    """Adds a game in group of stage in series' tournament 1, the group CGE's cge_group where given."""
    game_id = add_match(
        *players, day=day, placed=series, stage=stage, group=group, state=state
    )
    if cge_group is None:
        return
    conn.execute(
        "INSERT INTO groups (stage_id, name, cge_group) SELECT stage_id, name, %(cge)s FROM groups "
        "WHERE group_id = (SELECT group_id FROM games WHERE game_id = %(game)s) ON CONFLICT (cge_group) DO NOTHING",
        {"cge": cge_group, "game": game_id},
    )
    conn.execute(
        "UPDATE games SET group_id = (SELECT group_id FROM groups WHERE cge_group = %s) WHERE game_id = %s",
        (cge_group, game_id),
    )
    conn.commit()


def test_a_run_names_each_finished_top_group_s_champions(conn, add_match):
    def add(*players, series="ladder", stage, group, cge, **kw):
        in_group(
            conn,
            add_match,
            players,
            series=series,
            stage=stage,
            group=group,
            cge_group=cge,
            **kw,
        )

    top, lower = next(CGE_GROUP), next(CGE_GROUP)
    add(("Bob", 100), ("Ann", 90), stage="Round 1", group="Rung 2", cge=lower)
    add(
        ("Ann", 120),
        ("Cat", 110),
        stage="Round 1",
        group="Rung 1",
        cge=top,
        day=date(2024, 1, 5),
    )
    running, abandoned = next(CGE_GROUP), next(CGE_GROUP)
    add(("Ann", 100), ("Bob", 90), stage="Round 2", group="Rung 1", cge=running)
    add(
        ("Bob", 100),
        ("Ann", 90),
        stage="Round 2",
        group="Rung 1",
        cge=running,
        state="running",
    )
    add(("Cat", 100), ("Bob", 90), stage="Round 3", group="Rung 1", cge=abandoned)
    add(
        ("Ann", 100),
        ("Bob", 90),
        stage="Round 3",
        group="Rung 1",
        cge=abandoned,
        state="never_played",
    )
    add(("Ann", 100), ("Bob", 90), stage="Round 4", group="", cge=None)
    add(
        ("Cat", 100),
        ("Ann", 90),
        series="unflagged",
        stage="Round 1",
        group="Rung 1",
        cge=next(CGE_GROUP),
    )
    conn.execute("UPDATE series SET season_champions = slug = 'ladder'")
    run_id = new_run(conn)

    derive_season_champions(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT st.label AS stage, p.name, c.series, c.decided FROM tournament_season_champions c "
        "JOIN stages st USING (stage_id) JOIN players p USING (player_id) WHERE c.run_id = %s ORDER BY st.label",
        (run_id,),
    ).fetchall()
    assert [(r["stage"], r["name"], r["series"], r["decided"]) for r in rows] == [
        ("Round 1", "Ann", "ladder", date(2024, 1, 5)),
        ("Round 3", "Cat", "ladder", date(2024, 1, 1)),
    ]

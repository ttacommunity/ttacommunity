from datetime import date

import pytest
from builders import add_ruleset, new_run

from tta_ratings_engine.data.editions import (
    Round,
    derive_edition_podiums,
    edition_podium,
    editions,
    finished_editions,
)
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import Tiebreaks, derive_podiums
from tta_ratings_engine.data.seats import Seat

IDS = {n: i for i, n in enumerate(["Ann", "Bob", "Cat", "Dan", "Eve", "Fay"], 1)}
NONE = Tiebreaks((), (), 0.0)
DAY = date(2024, 1, 1)
LATER = date(2024, 2, 1)


def game(*names):
    """A game's seats from its players, best placed first; "=" before a name shares the place above."""
    seats: list[Seat] = []
    for place, name in enumerate(names, 1):
        shared = name.startswith("=")
        name = name.lstrip("=")
        seats.append(Seat(Player(name, IDS[name]), seats[-1].place if shared else place, 100, "finished", None))  # fmt: skip
    return seats


def rnd(number, *games, players=None, open=False):
    """A round of one game a group, of the players in its games unless said."""
    held = players or len({s.player for g in games for s in g})
    return Round(number, held, open, NONE, {i: [g] for i, g in enumerate(games)}, DAY)


def shape(*players):
    return [rnd(n, players=p) for n, p in enumerate(players, 1)]


@pytest.mark.parametrize(
    ("name", "players", "want"),
    [
        ("a round of more players than the one before starts the next", (36, 24, 12, 6, 4, 4, 36, 24), [6, 2]),
        ("an edition of fewer rounds is its own", (32, 16, 8, 32, 16, 8, 4), [3, 4]),
        ("one edition", (8, 4, 2), [3]),
        ("no rounds, no editions", (), []),
    ],
)  # fmt: skip
def test_rounds_run_in_editions(name, players, want):
    got = [len(e) for e in editions(shape(*players))]

    assert got == want, f"{name}: got = {got}, want {want}"


SEMI = rnd(1, game("Ann", "Bob", "Cat", "Dan"))


@pytest.mark.parametrize(
    ("name", "rounds", "want"),
    [
        ("a last round of one game: its first three", [rnd(1, game("Bob", "Ann", "Dan", "Cat"))], ["Bob", "Ann", "Dan"]),
        ("a shared place and those below it are left out", [rnd(1, game("Bob", "Ann", "=Dan", "Cat"))], ["Bob"]),
        ("two duels: the final is between those placed higher in the round before",
         [SEMI, rnd(2, game("Dan", "Cat"), game("Bob", "Ann"))], ["Bob", "Ann", "Dan"]),
        ("two semi-finals of three: their winners play the final",
         [rnd(1, game("Ann", "Bob", "Cat"), game("Dan", "Eve", "Fay")), rnd(2, game("Eve", "Bob"), game("Dan", "Ann"))],
         ["Dan", "Ann", "Eve"]),
        ("two duels with no round before give none", [rnd(2, game("Dan", "Cat"), game("Bob", "Ann"))], []),
        ("two duels of players placed alike before give none",
         [rnd(1, game("Ann", "Cat"), game("Bob", "Dan")), rnd(2, game("Ann", "Dan"), game("Bob", "Cat"))], []),
        ("a last round of several larger games is no final",
         [rnd(1, game("Ann", "Bob", "Cat"), game("Dan", "Eve", "Fay"))], []),
        ("a last round still being played gives none", [rnd(1, game("Bob", "Ann"), open=True)], []),
        ("no rounds, no podium", [], []),
    ],
)  # fmt: skip
def test_an_edition_s_podium_comes_from_its_last_round(name, rounds, want):
    got = [p.name for _, p in edition_podium(rounds)]

    assert got == want, f"{name}: got = {got}, want {want}"


FINAL = game("Ann", "Bob")


@pytest.mark.parametrize(
    ("name", "rounds", "whole", "want"),
    [
        ("an edition followed by another is finished", [rnd(1, players=4), rnd(2, FINAL), rnd(3, players=4)], False, [1]),
        ("the latest is finished once it has the rounds of the one before",
         [rnd(1, players=4), rnd(2, FINAL), rnd(3, players=4), rnd(4, FINAL)], False, [1, 2]),
        ("the latest of fewer rounds than the one before is not",
         [rnd(1, players=8), rnd(2, players=4), rnd(3, FINAL), rnd(4, players=8), rnd(5, FINAL)], False, [1]),
        ("a first edition waits for the tournament to finish", [rnd(1, players=4), rnd(2, FINAL)], False, []),
        ("a finished tournament's last edition is finished", [rnd(1, players=4), rnd(2, FINAL)], True, [1]),
    ],
)  # fmt: skip
def test_an_edition_is_finished_once_its_rounds_are_all_played(
    name, rounds, whole, want
):
    got = [number for number, _ in finished_editions(rounds, whole)]

    assert got == want, f"{name}: got = {got}, want {want}"


def on_cge(conn, slug, number, state):
    """Links slug's stages to CGE tournament number in state, numbered in the order added and finished, with each
    group's members from its games."""
    conn.execute(
        "INSERT INTO cge_tournaments (cge_tournament, name, status, cge_state) VALUES (%s, %s, '', %s)",
        (number, slug, state),
    )
    conn.execute(
        "WITH x AS (SELECT stage_id, row_number() OVER (ORDER BY stage_id) AS n FROM stages JOIN tournaments "
        "USING (tournament_id) JOIN series USING (series_id) WHERE slug = %s) "
        "UPDATE stages s SET cge_tournament = %s, cge_stage_number = x.n, cge_state = 'finished' FROM x "
        "WHERE x.stage_id = s.stage_id",
        (slug, number),
    )
    conn.execute(
        "INSERT INTO group_members (group_id, player_id) SELECT DISTINCT g.group_id, s.player_id FROM games g "
        "JOIN seats s USING (game_id) JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) "
        "WHERE st.cge_tournament = %s",
        (number,),
    )
    conn.commit()


def test_a_run_keeps_the_podium_of_each_finished_edition(conn, add_match):
    def play(slug, stage, *games):
        for n, players in enumerate(games):
            add_match(*players, placed=slug, stage=stage, group=f"Group {n}", day=LATER)

    for slug in ("quick", "plain"):
        play(slug, "Round 1", (("Ann", 90), ("Bob", 80)), (("Cat", 90), ("Dan", 80)))
        play(slug, "Round 2", (("Cat", 90), ("Ann", 80)), (("Dan", 90), ("Bob", 80)))
        play(slug, "Round 3", (("Ann", 90), ("Bob", 80)), (("Cat", 90), ("Dan", 80)), (("Eve", 90), ("Fay", 80)))  # fmt: skip
    conn.execute(
        "INSERT INTO series (slug, name, is_group, stage_editions) VALUES ('quicks', 'quicks', true, true)"
    )
    conn.execute(
        "UPDATE series SET ruleset_id = %s, parent_id = CASE slug WHEN 'quick' THEN "
        "(SELECT series_id FROM series WHERE slug = 'quicks') END WHERE slug IN ('quick', 'plain')",
        (add_ruleset(conn, "final", "final_stage"),),
    )
    on_cge(conn, "quick", 9601, "between_stages")
    on_cge(conn, "plain", 9602, "between_stages")
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)
    derive_edition_podiums(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT d.series, d.season, d.place, p.name, d.finished, d.source FROM tournament_derived_podiums d "
        "JOIN players p USING (player_id) WHERE d.run_id = %s ORDER BY d.series, d.season, d.place",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("quick", "1", 1, "Cat", LATER, "edition"),
        ("quick", "1", 2, "Ann", LATER, "edition"),
        ("quick", "1", 3, "Dan", LATER, "edition"),
    ]

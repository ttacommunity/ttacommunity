from datetime import UTC, date, datetime

import pytest
from builders import new_run

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import (
    Match,
    cup_final_podium,
    derive_podiums,
    knockout_podium,
    top_group_podium,
    worked_out_podiums,
)
from tta_ratings_engine.data.seats import Seat

IDS = {"Ann": 1, "Bob": 2, "Cat": 3, "Dan": 4, "Eve": 5}


def p(name):
    return Player(name, IDS[name])


def game(*seats):
    """A game's seats from (name, place, culture, points)."""
    return [Seat(p(n), place, culture, "finished", points) for n, place, culture, points in seats]  # fmt: skip


def beats(winner, loser, culture=100):
    return game((winner, 1, culture, 1.0), (loser, 2, 90, 0.0))


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        ("one game, by its places", [game(("Bob", 2, 200, 3.0), ("Ann", 1, 250, 6.0), ("Cat", 3, 150, 1.0),
                                          ("Dan", 4, 100, 0.0))], [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("a best-of-5 between two gives two places",
         [beats("Ann", "Bob"), beats("Bob", "Ann"), beats("Ann", "Bob"), beats("Bob", "Ann"), beats("Ann", "Bob")],
         [(1, "Ann"), (2, "Bob")]),
        ("two level on points, split by their game",
         [beats("Ann", "Cat"), beats("Ann", "Dan"), beats("Bob", "Ann"), beats("Cat", "Bob"), beats("Bob", "Dan"),
          beats("Dan", "Cat")], [(1, "Bob"), (2, "Ann"), (3, "Dan")]),
        ("three level the tiebreaks cannot split, none",
         [beats("Ann", "Bob"), beats("Bob", "Cat"), beats("Cat", "Ann")], []),
    ],
)  # fmt: skip
def test_a_cup_final_is_ranked_as_the_world_championships(name, games, want):
    got = [(place, x.name) for place, x in cup_final_podium(games)]

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        ("by points alone", [beats("Cat", "Ann", 10), beats("Cat", "Bob", 10), beats("Cat", "Dan", 10),
                             beats("Ann", "Bob", 300), beats("Ann", "Dan"), beats("Dan", "Bob")],
         [(1, "Cat"), (2, "Ann"), (3, "Dan")]),
        ("level on a podium place, none", [beats("Ann", "Bob"), beats("Cat", "Dan"), beats("Ann", "Dan")], []),
        ("level below the podium", [beats("Ann", "Bob"), beats("Ann", "Cat"), beats("Ann", "Dan"), beats("Bob", "Cat"),
                                    beats("Bob", "Dan"), beats("Cat", "Eve")], [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
    ],
)  # fmt: skip
def test_a_top_group_is_ranked_on_points(name, games, want):
    got = [(place, x.name) for place, x in top_group_podium(games)]

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "matches", "want"),
    [
        ("the final, then the third-place match", [Match(p("Ann"), p("Bob"), False), Match(p("Cat"), p("Dan"), True)],
         [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("no third-place match", [Match(p("Bob"), p("Ann"), False)], [(1, "Bob"), (2, "Ann")]),
        ("a round of two matches is not the final",
         [Match(p("Ann"), p("Bob"), False), Match(p("Cat"), p("Dan"), False)], []),
    ],
)  # fmt: skip
def test_a_knockout_s_podium_is_its_final_and_third_place_match(name, matches, want):
    got = [(place, x.name) for place, x in knockout_podium(matches)]

    assert got == want, f"{name}: got = {got}, want {want}"


def row(series, *seats, group=1, day=date(2024, 1, 1)):
    """A final's or top group's game as the loaders return it, from (name, place, points)."""
    return {"series": series, "season": "1", "group_id": group, "date": day,
            "players": [n for n, _, _ in seats], "player_ids": [IDS[n] for n, _, _ in seats],
            "places": [x for _, x, _ in seats], "cultures": [100] * len(seats),
            "outcomes": ["finished"] * len(seats), "game_points": [x for _, _, x in seats]}  # fmt: skip


def test_a_final_in_several_groups_gives_no_podium():
    got = worked_out_podiums(
        [row("cup", ("Ann", 1, 1), ("Bob", 2, 0), group=1), row("cup", ("Cat", 1, 1), ("Dan", 2, 0), group=2)], [], []
    )  # fmt: skip

    assert got == []


def test_a_podium_finishes_on_its_last_day_and_leaves_out_an_unknown_player():
    knockout = [
        {"series": "blitz", "season": "1", "third_place": False, "winner": "Ann", "winner_id": 1,
         "loser": None, "loser_id": None, "day": date(2024, 3, 2)},
        {"series": "blitz", "season": "1", "third_place": True, "winner": "Cat", "winner_id": 3,
         "loser": "Dan", "loser_id": 4, "day": date(2024, 3, 5)},
    ]  # fmt: skip

    got = worked_out_podiums([], [], knockout)

    assert [(x.place, x.player.name, x.finished) for x in got] == [
        (1, "Ann", date(2024, 3, 5)),
        (3, "Cat", date(2024, 3, 5)),
    ]


def series(conn, slug, source, *, cge_status=None, results_rules=None):
    """Adds series slug with its podium source, points per place, and its stages' CGE tournament where a status is
    given."""
    conn.execute(
        "INSERT INTO series (slug, name, podium_source, results_rules) VALUES (%s, %s, %s, %s)",
        (slug, slug, source, results_rules),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_2p, points_3p, points_4p) SELECT series_id, '{1,0}', '{2,1,0}', "
        "'{3,2,1,0}' FROM series WHERE slug = %s",
        (slug,),
    )
    if cge_status is not None:
        conn.execute(
            "INSERT INTO cge_tournaments (cge_tournament, name, status) "
            "SELECT 9000 + count(*), %s, %s FROM cge_tournaments",
            (slug, cge_status),
        )


def link_stages(conn, slug):
    """Links every stage of slug's tournaments to the CGE tournament named slug, numbered in the order they were
    added."""
    conn.execute(
        "WITH x AS (SELECT stage_id, row_number() OVER (ORDER BY stage_id) AS n FROM stages JOIN tournaments "
        "USING (tournament_id) JOIN series USING (series_id) WHERE slug = %(slug)s) "
        "UPDATE stages s SET cge_tournament = (SELECT cge_tournament FROM cge_tournaments WHERE name = %(slug)s), "
        "cge_stage_number = x.n FROM x WHERE x.stage_id = s.stage_id",
        {"slug": slug},
    )


def cge_group(conn, game_id, number):
    """Moves a game into a group of its stage that CGE numbers number."""
    conn.execute(
        "INSERT INTO groups (stage_id, name, cge_group) SELECT stage_id, %(n)s::text, %(n)s FROM groups "
        "WHERE group_id = (SELECT group_id FROM games WHERE game_id = %(game)s) ON CONFLICT (cge_group) DO NOTHING",
        {"n": number, "game": game_id},
    )
    conn.execute(
        "UPDATE games SET group_id = (SELECT group_id FROM groups WHERE cge_group = %s) WHERE game_id = %s",
        (number, game_id),
    )


def knockout_round(conn, slug, number, *matches):
    """Adds knockout round number of slug's blitz edition, with matches of (winner, loser, third place, decided on);
    a winner None leaves the match undecided."""
    conn.execute(
        "INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) SELECT tournament_id, 1, 4 "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = %s ON CONFLICT DO NOTHING",
        (slug,),
    )
    round_id = conn.execute(
        "INSERT INTO blitz_rounds (tournament_id, number, kind, seed) SELECT tournament_id, %s, 'knockout', 1 "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = %s RETURNING round_id",
        (number, slug),
    ).fetchone()["round_id"]
    for slot, (a, b, third, day) in enumerate(matches):
        entries = []
        for name in (a, b):
            conn.execute(
                "INSERT INTO members (player_id, tta_name) SELECT player_id, name FROM players WHERE name = %s "
                "ON CONFLICT DO NOTHING",
                (name,),
            )
            entries.append(conn.execute(
                "INSERT INTO blitz_entries (tournament_id, member_id) SELECT r.tournament_id, m.member_id "
                "FROM blitz_rounds r, members m JOIN players USING (player_id) WHERE r.round_id = %s AND name = %s "
                "ON CONFLICT (tournament_id, member_id) DO UPDATE SET status = excluded.status RETURNING entry_id",
                (round_id, name),
            ).fetchone()["entry_id"])  # fmt: skip
        conn.execute(
            "INSERT INTO blitz_matches (round_id, entry_a, entry_b, slot, seed_a, seed_b, third_place, result, "
            "decided_at) VALUES (%s, %s, %s, %s, 1, 2, %s, %s, %s)",
            (
                round_id,
                *entries,
                slot,
                third,
                None if day is None else "a",
                None
                if day is None
                else datetime(day.year, day.month, day.day, 12, tzinfo=UTC),
            ),
        )


def test_a_run_works_out_the_podium_of_each_finished_tournament(conn, add_match):
    def add(slug, *players, stage="Final", day=date(2024, 1, 1), state="played"):
        return add_match(*players, placed=slug, stage=stage, day=day, state=state)

    for slug, status in (("done", "finished"), ("running", "running"), ("waiting", "finished"),
                         ("split", "finished"), ("past_season", "after season 2")):  # fmt: skip
        series(conn, slug, "final_stage", cge_status=status)
        add(slug, ("Ann", 90), ("Bob", 80), ("Cat", 70), stage="Round 1")
        add(slug, ("Cat", 90), ("Ann", 80), ("Bob", 70), day=date(2024, 2, 1))
    add("waiting", ("Ann", 90), ("Bob", 80), state="prepared")
    cge_group(
        conn, add("split", ("Dan", 90), ("Bob", 80), day=date(2024, 2, 1)), 8_000_001
    )
    series(conn, "unlinked", "final_stage")
    add("unlinked", ("Ann", 90), ("Bob", 80))
    series(conn, "worlds", "final_stage", cge_status="finished", results_rules="worlds")
    add("worlds", ("Ann", 90), ("Bob", 80))
    for slug in ("done", "running", "waiting", "split", "past_season", "worlds"):
        link_stages(conn, slug)

    for slug in ("blitz", "undecided"):
        series(conn, slug, "final_stage")
        add(slug, ("Dan", 90), ("Ann", 80))
    knockout_round(
        conn,
        "blitz",
        1,
        ("Ann", "Cat", False, date(2024, 3, 1)),
        ("Bob", "Dan", False, date(2024, 3, 1)),
    )
    knockout_round(
        conn,
        "blitz",
        2,
        ("Ann", "Bob", False, date(2024, 3, 8)),
        ("Cat", "Dan", True, date(2024, 3, 9)),
    )
    knockout_round(conn, "undecided", 1, ("Ann", "Bob", False, None))

    for slug in ("tower", "tower_waiting"):
        series(conn, slug, "top_group")
        cge_group(
            conn,
            add(
                slug,
                ("Dan", 90),
                ("Cat", 80),
                ("Bob", 70),
                stage="",
                day=date(2024, 4, 1),
            ),
            7_000_002,
        )
        cge_group(
            conn,
            add(slug, ("Ann", 90), ("Bob", 80), stage="", day=date(2024, 4, 2)),
            7_000_001,
        )
        cge_group(
            conn,
            add(
                slug,
                ("Ann", 90),
                ("Cat", 80),
                ("Bob", 70),
                stage="",
                day=date(2024, 4, 3),
            ),
            7_000_001,
        )
    add("tower_waiting", ("Ann", 90), ("Dan", 80), stage="", state="running")
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT d.series, d.place, p.name, d.finished, d.source FROM tournament_derived_podiums d "
        "JOIN players p USING (player_id) WHERE d.run_id = %s ORDER BY d.series, d.place",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("blitz", 1, "Ann", date(2024, 3, 9), "knockout"),
        ("blitz", 2, "Bob", date(2024, 3, 9), "knockout"),
        ("blitz", 3, "Cat", date(2024, 3, 9), "knockout"),
        ("done", 1, "Cat", date(2024, 2, 1), "final"),
        ("done", 2, "Ann", date(2024, 2, 1), "final"),
        ("done", 3, "Bob", date(2024, 2, 1), "final"),
        ("past_season", 1, "Cat", date(2024, 2, 1), "final"),
        ("past_season", 2, "Ann", date(2024, 2, 1), "final"),
        ("past_season", 3, "Bob", date(2024, 2, 1), "final"),
        ("tower", 1, "Ann", date(2024, 4, 3), "top_group"),
        ("tower", 2, "Cat", date(2024, 4, 3), "top_group"),
        ("tower", 3, "Bob", date(2024, 4, 3), "top_group"),
    ]

from datetime import date

import pytest
from builders import add_ruleset

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import Ruleset, Tiebreaks
from tta_ratings_engine.data.points_tables import (
    Pool,
    climb_table,
    derive_points_tables,
    group_table,
    pool_table,
)
from tta_ratings_engine.data.seats import Seat

IDS = {"Ann": 1, "Bob": 2, "Cat": 3, "Dan": 4, "Eve": 5}
NONE = Tiebreaks((), (), 0.0)
H2H = Tiebreaks(("duelPositionsComparison",), (), 0.0)


def seat(name, place, points, outcome="finished"):
    return Seat(Player(name, IDS[name]), place, 100.0 - place, outcome, points)


def beats(winner, loser, points=4.0):
    return [seat(winner, 1, points), seat(loser, 2, 0.0)]


def times_out(loser, winner):
    return [seat(winner, 1, 4.0), seat(loser, 2, 0.0, "timed_out")]


def shown(lines):
    """A table as "1 Ann 8, 2 Bob 4"."""
    return ", ".join(f"{x.place} {x.player.name} {x.points:g}" for x in lines)


ANN_BOB_LEVEL = [beats("Dan", "Cat"), beats("Dan", "Cat"), beats("Ann", "Bob"), beats("Bob", "Cat")]  # fmt: skip


@pytest.mark.parametrize(
    ("name", "tiebreaks", "ruleset", "games", "want"),
    [
        ("every player is placed", NONE, Ruleset(),
         [[seat("Ann", 1, 6), seat("Bob", 2, 3), seat("Cat", 3, 1), seat("Dan", 4, 0)]],
         "1 Ann 6, 2 Bob 3, 3 Cat 1, 4 Dan 0"),
        ("level players share a place, even where a podium waits for a ruling", NONE, Ruleset(cge_ties=False),
         ANN_BOB_LEVEL, "1 Dan 8, 2 Ann 4, 2 Bob 4, 4 Cat 0"),
        ("a tiebreaker splits them", H2H, Ruleset(), [*ANN_BOB_LEVEL, beats("Ann", "Cat", 0.0)],
         "1 Dan 8, 2 Ann 4, 3 Bob 4, 4 Cat 0"),
        ("a tiebreaker we cannot apply leaves them level", H2H, Ruleset(cge_ties=False),
         [times_out("Bob", "Ann"), beats("Bob", "Cat")], "1 Ann 4, 1 Bob 4, 3 Cat 0"),
        ("by matches won, not points", NONE, Ruleset(by_matches=True, cge_ties=False),
         [beats("Ann", "Bob", 1), beats("Bob", "Cat", 9), beats("Ann", "Cat", 1)], "1 Ann 2, 2 Bob 1, 3 Cat 0"),
    ],
)  # fmt: skip
def test_a_group_ranks_all_its_players(name, tiebreaks, ruleset, games, want):
    got = shown(group_table(games, tiebreaks, ruleset))

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_line_counts_the_places_a_player_finished_in():
    games = [
        [seat("Ann", 1, 6), seat("Bob", 2, 3), seat("Cat", 3, 1), seat("Dan", 4, 0)],
        beats("Bob", "Ann"),
    ]

    lines = {x.player.name: x for x in group_table(games, NONE, Ruleset())}

    assert lines["Ann"].placings == (1, 0, 0, 1)
    assert lines["Bob"].placings == (1, 1, 0, 0)
    assert lines["Cat"].placings == (0, 0, 1, 0)
    assert (lines["Ann"].games, lines["Ann"].table_size) == (2, 4)


POOL = Pool(skip_points=12, first_places=3, places=2, timeouts=3, best={2: 4.0})
# Ann wins three, Bob two, Cat one, Dan and Eve none.
FIRST = [beats("Ann", "Dan"), beats("Ann", "Eve"), beats("Ann", "Dan"), beats("Bob", "Dan"), beats("Bob", "Eve"),
         beats("Cat", "Eve")]  # fmt: skip


def standings(lines):
    return ", ".join(f"{x.place} {x.player.name} {x.standing}" for x in lines)


@pytest.mark.parametrize(
    ("name", "first", "second", "want"),
    [
        ("no second part yet: by points alone", FIRST, [],
         "1 Ann None, 2 Bob None, 3 Cat None, 4 Dan None, 4 Eve None"),
        ("who skips the second part stays ahead of more points, who missed the cut stays behind",
         FIRST, [beats("Cat", "Bob"), beats("Cat", "Bob"), beats("Cat", "Bob")],
         "1 Ann through, 2 Cat contending, 3 Bob contending, 4 Eve out, 5 Dan out"),
        ("everyone level at the cut goes on",
         [beats("Ann", "Dan"), beats("Bob", "Dan"), beats("Cat", "Eve"), beats("Eve", "Dan")],
         [beats("Eve", "Ann")], "1 Eve contending, 2 Cat contending, 3 Ann contending, 4 Bob contending, 5 Dan out"),
        ("three time-outs put a player out",
         [*FIRST, times_out("Bob", "Cat"), times_out("Bob", "Cat"), times_out("Bob", "Cat")],
         [beats("Dan", "Eve")], "1 Cat through, 2 Ann through, 3 Bob out, 4 Dan out, 5 Eve out"),
    ],
)  # fmt: skip
def test_a_pool_ranks_its_two_parts_together(name, first, second, want):
    got = standings(pool_table(first, second, POOL))

    assert got == want, f"{name}: got = {got}, want {want}"


EVEN = [beats("Ann", "Dan"), beats("Ann", "Eve"), beats("Ann", "Dan"), beats("Bob", "Dan"), beats("Bob", "Eve"),
        beats("Cat", "Eve"), beats("Cat", "Dan")]  # fmt: skip


@pytest.mark.parametrize(
    ("name", "more", "first", "second", "want"),
    [
        ("nobody more", 0, FIRST, [beats("Cat", "Dan")],
         ["Ann"]),
        ("the next in the first part's order, whatever the second gives the others", 1, FIRST,
         [beats("Cat", "Dan"), beats("Cat", "Eve")],
         ["Ann", "Bob"]),
        ("fewer time-outs first among those level", 1, [*EVEN, times_out("Bob", "Eve")], [beats("Bob", "Dan")],
         ["Ann", "Cat"]),
        ("not a player out on time-outs", 1,
         [*FIRST, times_out("Bob", "Cat"), times_out("Bob", "Dan"), times_out("Bob", "Eve")],
         [beats("Ann", "Dan")], ["Ann", "Cat"]),
    ],
)  # fmt: skip
def test_a_pool_sends_more_through_than_its_points_line(
    name, more, first, second, want
):
    table = pool_table(first, second, POOL._replace(skip_more=more))
    got = [x.player.name for x in table if x.standing == "through"]

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        ("fewer time-outs first", [beats("Ann", "Cat"), beats("Bob", "Cat"), times_out("Ann", "Dan"), beats("Dan", "Bob")],
         ["Dan", "Bob", "Ann", "Cat"]),
        ("then the one whose opponents scored more of what they could: Bob met Dan, a winner, Ann met Cat, who lost",
         [beats("Ann", "Cat"), beats("Bob", "Dan"), beats("Dan", "Eve"), beats("Dan", "Eve")],
         ["Dan", "Bob", "Ann", "Cat", "Eve"]),
    ],
)  # fmt: skip
def test_a_pool_splits_level_players(name, games, want):
    got = [x.player.name for x in pool_table(games, [], POOL)]

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "batches", "want"),
    [
        ("every game of the last batch", [[beats("Ann", "Bob")], [times_out("Ann", "Bob"), times_out("Ann", "Cat")]], ["Ann"]),
        ("one of the batch's two games", [[times_out("Ann", "Bob"), beats("Ann", "Cat")]], []),
        ("one so far of a batch others have played two of",
         [[times_out("Ann", "Bob"), beats("Bob", "Cat")]], []),
        ("kept in by the organisers: they played on",
         [[times_out("Ann", "Bob"), times_out("Ann", "Cat")], [beats("Ann", "Bob")]], []),
        ("one of each of two batches",
         [[times_out("Ann", "Bob"), beats("Ann", "Cat")], [times_out("Ann", "Cat"), beats("Ann", "Bob")]], []),
    ],
)  # fmt: skip
def test_a_pool_puts_out_who_ran_out_of_time_in_a_whole_batch(name, batches, want):
    pool = POOL._replace(first_places=9)
    games = [g for batch in batches for g in batch]
    table = pool_table(games, [beats("Bob", "Cat")], pool, batches)
    got = [x.player.name for x in table if x.standing == "out"]

    assert got == want, f"{name}: got = {got}, want {want}"


def draw(one, two):
    return [seat(one, 1, 2.0), seat(two, 1, 2.0)]


@pytest.mark.parametrize(
    ("name", "rounds", "want"),
    [
        ("a first win starts at the group's level", [[(1, [beats("Ann", "Bob")])]], "1 Ann 1, 2 Bob 0"),
        ("a winner moves up, a last player down",
         [[(1, [beats("Ann", "Bob")])], [(5, [beats("Ann", "Cat")]), (5, [beats("Bob", "Dan")])]],
         "1 Ann 3, 2 Bob 0, 2 Cat 0, 2 Dan 0"),
        ("a tie for first scores nothing and moves nobody",
         [[(2, [beats("Ann", "Cat"), beats("Bob", "Cat")])], [(9, [beats("Cat", "Dan")])]], "1 Cat 2, 2 Ann 0, 2 Bob 0, 2 Dan 0"),
        ("a drawn game is no win", [[(2, [draw("Ann", "Bob"), beats("Bob", "Cat")])]], "1 Bob 2, 2 Ann 0, 2 Cat 0"),
        ("a level below zero gives nothing", [[(-1, [beats("Ann", "Bob")])]], "1 Ann 0, 1 Bob 0"),
    ],
)  # fmt: skip
def test_a_climb_scores_the_level_a_group_winner_has_earned(name, rounds, want):
    got = shown(climb_table(rounds))

    assert got == want, f"{name}: got = {got}, want {want}"


def test_a_climbs_finalists_lead_in_the_finals_order():
    final = [beats("Cat", "Bob")]

    lines = climb_table(
        [[(3, [beats("Ann", "Bob"), beats("Ann", "Cat")])]],
        final,
        group_table(final, NONE, Ruleset()),
    )

    assert shown(lines) == "1 Cat 0, 2 Bob 0, 3 Ann 3"
    assert [x.standing for x in lines] == ["final", "final", "rounds"]
    assert [x.games for x in lines] == [2, 2, 2]


def test_a_game_everybody_timed_out_of_is_a_last_place_for_each():
    game = [seat("Ann", 1, -2.0, "timed_out"), seat("Bob", 1, -2.0, "timed_out")]

    lines = group_table([game], NONE, Ruleset())

    assert shown(lines) == "1 Ann -2, 1 Bob -2"
    assert [x.placings for x in lines] == [(0, 0, 0, 1)] * 2


def test_a_run_tables_the_groups_and_the_climb_of_a_season(conn, add_match, run_id):
    def play(day, stage, group, *players):
        add_match(*zip(players, (90, 80, 70), strict=False), day=date(2024, 1, day), placed="climb",
                  stage=stage, group=group)  # fmt: skip

    for day in (1, 2):
        play(day, "Opening", "Level 1", "Ann", "Bob", "Cat")
    add_match(("Cat", -1), ("Bob", -1), day=date(2024, 1, 2), placed="climb", stage="Opening", group="Level 1",
              state="never_played")  # fmt: skip
    play(3, "Opening", "Pair", "Dan", "Eve")
    play(4, "Opening", "", "Eve", "Ann")
    play(5, "Last", "", "Bob", "Ann")
    ruleset = add_ruleset(conn, "climb", "final_stage")
    conn.execute(
        "UPDATE series SET points_tables = 'groups', ruleset_id = %s WHERE slug = 'climb'",
        (ruleset,),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_2p, points_3p, timeout_penalty) SELECT series_id, '{4,0}', '{5,2,0}', -1 FROM series"
    )
    conn.execute(
        "UPDATE groups SET level = CASE name WHEN 'Level 1' THEN 1 ELSE 0 END WHERE name <> ''"
    )

    derive_points_tables(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT coalesce(g.name, 'season') AS name, string_agg(x.place || ' ' || p.name || ' ' || x.points, ', ' "
        "ORDER BY x.place, p.name) AS line FROM points_tables x JOIN players p USING (player_id) "
        "LEFT JOIN groups g USING (group_id) GROUP BY 1"
    ).fetchall()
    assert {r["name"]: r["line"] for r in rows} == {
        "Level 1": "1 Ann 10, 2 Bob 3, 3 Cat -1",
        "season": "1 Bob 0, 2 Ann 1, 3 Cat 0, 3 Dan 0, 3 Eve 0",
    }


def test_a_run_tables_each_part_of_a_pool_once_the_second_starts(
    conn, add_match, run_id
):
    def play(day, part, *players):
        add_match(*zip(players, (90, 80, 70), strict=False), day=date(2024, 1, day), placed="pool",
                  stage="Opening", group="Pool")  # fmt: skip
        conn.execute(
            "UPDATE games SET cge_name = %s WHERE game_id = (SELECT max(game_id) FROM games)",
            (f"Cup {part} game {day}",),
        )

    def tables():
        derive_points_tables(conn=conn, run_id=run_id)
        rows = conn.execute(
            "SELECT coalesce(part, 'all') AS part, string_agg(place || ' ' || p.name || ' ' || points, ', ' "
            "ORDER BY place, p.name) AS line FROM points_tables JOIN players p USING (player_id) GROUP BY 1"
        ).fetchall()
        return {r["part"]: r["line"] for r in rows}

    play(1, "Part A", "Ann", "Bob", "Cat")
    play(2, "Part A", "Ann", "Cat", "Bob")
    conn.execute(
        "UPDATE series SET points_tables = 'groups', ruleset_id = %s WHERE slug = 'pool'",
        (add_ruleset(conn, "pool", "final_stage"),),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_3p) SELECT series_id, '{5,2,0}' FROM series"
    )
    conn.execute(
        "INSERT INTO stage_pools (stage_id, first_part, second_part, skip_points, skip_more, first_places, places, timeouts) "
        "SELECT stage_id, 'Part A', 'Part B', 11, 1, 3, 2, 3 FROM stages"
    )

    before = tables()
    play(3, "Part B", "Cat", "Bob", "Dan")
    play(4, "Part B", "Cat", "Bob", "Dan")

    assert before == {"all": "1 Ann 10, 2 Bob 2, 2 Cat 2"}
    assert tables() == {
        "all": "1 Ann 10, 2 Cat 12, 3 Bob 6, 4 Dan 0",
        "Part A": "1 Ann 10, 2 Bob 2, 2 Cat 2",
        "Part B": "1 Cat 10, 2 Bob 4, 3 Dan 0",
    }


def test_a_run_reads_a_pools_batches_from_its_games_names(conn, add_match, run_id):
    def play(day, batch, *scores):
        add_match(*scores, day=date(2024, 1, day), placed="pool", stage="Opening", group="Pool")  # fmt: skip
        conn.execute(
            "UPDATE games SET cge_name = %s WHERE game_id = (SELECT max(game_id) FROM games)",
            (f"Cup {batch} Game {day}",),
        )

    play(1, "Part A 2p", ("Ann", 90), ("Bob", 80), ("Cat", 70))
    play(2, "Part A 2p", ("Ann", 90), ("Bob", 80), ("Cat", 70))
    play(3, "Part A 3p", ("Cat", 90), ("Bob", 80), ("Ann", -1))
    play(4, "Part A 3p", ("Cat", 90), ("Bob", 80), ("Ann", -1))
    play(5, "Part B 2p", ("Bob", 90), ("Cat", 80), ("Dan", 70))
    conn.execute(
        "UPDATE series SET points_tables = 'groups', ruleset_id = %s WHERE slug = 'pool'",
        (add_ruleset(conn, "pool", "final_stage"),),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_3p) SELECT series_id, '{5,2,0}' FROM series"
    )
    conn.execute(
        "INSERT INTO stage_pools (stage_id, first_part, second_part, skip_points, first_places, places, timeouts) "
        "SELECT stage_id, 'Part A', 'Part B', 99, 3, 2, 3 FROM stages"
    )

    derive_points_tables(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT p.name, x.standing FROM points_tables x JOIN players p USING (player_id) WHERE part IS NULL"
    ).fetchall()
    assert {r["name"]: r["standing"] for r in rows} == {
        "Ann": "out",
        "Bob": "contending",
        "Cat": "contending",
        "Dan": "out",
    }

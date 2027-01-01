from datetime import date

import pytest
from builders import seat_at

from tta_ratings_engine.data.chip_counts import (
    POKER_CUP,
    Table,
    chip_counts,
    derive_chip_counts,
)
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import Seat

IDS = {"Ann": 1, "Bob": 2, "Cat": 3, "Dan": 4, "Eve": 5, "Fay": 6}


def table(stage, name, *seats):
    """A table of a stage whose game is over, its seats best place first as (name, place, culture, outcome)."""
    game = [Seat(Player(n, IDS[n]), place, culture, outcome, None) for n, place, culture, outcome in seats]  # fmt: skip
    return Table(stage, name, [s.player for s in game], [game])


def going(stage, name, *names):
    """A table of a stage whose game is not over."""
    return Table(stage, name, [Player(n, IDS[n]) for n in names], [])


def done(name, place, culture=100):
    return (name, place, culture, "finished")


def resigned(name, place):
    return (name, place, 0, "resigned")


def timed_out(name, place):
    return (name, place, 0, "timed_out")


# Ann 3,900, Bob 2,700, Cat 1,900 and Dan 1,500 chips.
FIRST = table(1, "Low 1", done("Ann", 1, 200), done("Bob", 2, 150), done("Cat", 3, 100), done("Dan", 4, 50))  # fmt: skip


def shown(lines, stage, value):
    """A stage's players with a value of their line, as "Ann 3900, Bob 2700", in the order given."""
    return ", ".join(f"{x.player.name} {value(x)}" for x in lines if x.stage == stage)


def chips(x):
    return "?" if x.chips is None else f"{x.chips:g}"


@pytest.mark.parametrize(
    ("name", "game", "want"),
    [
        ("the pool is paid by place", FIRST, "Ann 3900, Bob 2700, Cat 1900, Dan 1500"),
        ("level players share the prizes of their places",
         table(1, "Low 1", done("Ann", 1), done("Bob", 2, 90), done("Cat", 2, 90), done("Dan", 4, 50)),
         "Ann 3900, Bob 2300, Cat 2300, Dan 1500"),
        ("who resigned wins nothing, whatever their place",
         table(1, "Low 1", done("Ann", 1), done("Bob", 2), resigned("Cat", 3), timed_out("Dan", 4)),
         "Ann 3900, Bob 2700, Cat 1500, Dan 1500"),
        ("who resigned first wins nothing either",
         table(1, "Low 1", resigned("Ann", 1), resigned("Bob", 2), timed_out("Cat", 3), timed_out("Dan", 3)),
         "Ann 1500, Bob 1500, Cat 1500, Dan 1500"),
    ],
)  # fmt: skip
def test_a_game_pays_its_pool(name, game, want):
    assert shown(chip_counts(POKER_CUP, [game]), 1, chips) == want


@pytest.mark.parametrize(
    ("name", "game", "want"),
    [
        ("by culture against the winner's, a twentieth at least", FIRST, "Ann 100, Bob 75, Cat 50, Dan 50"),
        ("the least for who resigned, nothing for who timed out",
         table(1, "Low 1", done("Ann", 1), done("Bob", 2), resigned("Cat", 3), timed_out("Dan", 4)),
         "Ann 100, Bob 100, Cat 50, Dan 0"),
    ],
)  # fmt: skip
def test_a_game_earns_cashback(name, game, want):
    got = shown(chip_counts(POKER_CUP, [game]), 1, lambda x: f"{x.cashback:g}")

    assert got == want


def test_cashback_is_rounded_to_the_cent_game_by_game():
    first = table(1, "Low 1", done("Ann", 1, 300), done("Bob", 2, 200), done("Cat", 3, 100), done("Dan", 4, 50))  # fmt: skip
    second = table(2, "Low 1", done("Ann", 1, 300), done("Bob", 2, 200), done("Cat", 3, 199))  # fmt: skip

    lines = chip_counts(POKER_CUP, [first, second])

    # Bob: two thirds of 100 is 66.67 and of 130 is 86.67, where their sum unrounded would be 153.33.
    assert shown(lines, 2, lambda x: x.cashback) == "Ann 230.0, Bob 153.34, Cat 136.23"


def test_nobody_plays_for_chips_without_a_table():
    assert chip_counts(POKER_CUP, []) == []


def test_cashback_is_paid_once_the_third_stage_is_over():
    second = table(2, "Nano 1", done("Cat", 1), done("Dan", 2), done("Bob", 3))
    third = table(3, "Nano 1", done("Cat", 1, 200), done("Dan", 2, 50))

    before = chip_counts(POKER_CUP, [FIRST, second, third, going(3, "Low 1", "Ann", "Bob")])  # fmt: skip
    after = chip_counts(POKER_CUP, [FIRST, second, third])

    # Cat: 1,900, then 3,110 and 4,310, with 50, 110 and 120 cashback. Dan: 1,500, then 1,390 and 190, with 50, 110 and 60.
    assert shown(before, 3, chips) == "Cat 4310, Ann 3900, Bob 1600, Dan 190"  # fmt: skip
    assert shown(after, 3, lambda x: f"{x.chips:g} {x.cashback:g}") == "Cat 4590 0, Dan 410 0"  # fmt: skip


def test_a_player_in_a_game_has_their_buy_in_and_the_pot_in_play():
    lines = chip_counts(POKER_CUP, [FIRST, going(2, "Nano 7", "Bob", "Cat", "Dan")])

    assert shown(lines, 2, lambda x: f"{x.chips:g} {x.in_play} {x.pot}") == "Bob 2700 1100 3300, Cat 1900 1100 3300, Dan 1500 1100 3300"  # fmt: skip
    assert [(x.in_play, x.pot) for x in lines if x.stage == 1] == [(None, None)] * 4
    assert [x.finished for x in lines] == [True] * 4 + [False] * 3


def test_a_newcomer_starts_with_the_same_chips_as_everyone():
    lines = chip_counts(POKER_CUP, [FIRST, going(2, "Low 1", "Ann", "Bob", "Eve")])

    assert shown(lines, 2, chips) == "Ann 3900, Bob 2700, Eve 2500"


def test_a_player_brought_back_is_topped_up_to_the_cheapest_table():
    second = table(2, "Nano 1", done("Bob", 1), done("Cat", 2), done("Dan", 3))

    lines = chip_counts(POKER_CUP, [FIRST, second, going(3, "Nano 1", "Cat", "Dan")])

    assert shown(lines, 2, lambda x: f"{chips(x)} {x.out}") == "Bob 3910 not_seated, Cat 1790 None, Dan 400 None"  # fmt: skip
    assert shown(lines, 3, chips) == "Cat 1790, Dan 1200"


def test_who_is_out_and_why():
    first = table(1, "Low 1", done("Ann", 1), done("Bob", 2), done("Cat", 3), timed_out("Dan", 4))  # fmt: skip
    second = table(2, "Nano 1", done("Ann", 1), done("Bob", 2), done("Cat", 3))

    now = chip_counts(POKER_CUP, [first, second])
    later = chip_counts(POKER_CUP, [first, second, going(3, "Low 1", "Ann", "Eve")])

    assert shown(now, 1, lambda x: x.out) == "Ann None, Bob None, Cat None, Dan timed_out"  # fmt: skip
    assert shown(now, 2, lambda x: x.out) == "Ann None, Bob None, Cat None"
    assert shown(later, 2, lambda x: x.out) == "Ann None, Bob not_seated, Cat too_few_chips"  # fmt: skip


def test_level_players_share_a_place_and_who_timed_out_comes_last():
    lines = chip_counts(POKER_CUP, [
        table(1, "Low 1", done("Ann", 1), timed_out("Bob", 2), done("Cat", 3), done("Dan", 3)),
    ])  # fmt: skip

    assert shown(lines, 1, lambda x: x.place) == "Ann 1, Cat 2, Dan 2, Bob 4"


def test_a_table_whose_stake_cannot_be_read_gives_its_players_no_chips():
    second = table(2, "Table 1", done("Bob", 1), done("Cat", 2), done("Dan", 3))

    lines = chip_counts(POKER_CUP, [FIRST, second, going(2, "Group B", "Ann"), going(3, "Nano 1", "Bob", "Cat")])  # fmt: skip

    assert shown(lines, 2, lambda x: f"{chips(x)} {x.place} {x.in_play}") == "Ann ? None None, Bob ? None None, Cat ? None None, Dan ? None None"  # fmt: skip
    assert shown(lines, 3, chips) == "Bob ?, Cat ?"


def test_the_finals_buy_in_is_the_same_at_every_table_and_puts_nobody_out():
    opening = [
        table(10, "Table A", done("Ann", 1), done("Bob", 2), done("Cat", 3), done("Dan", 4)),
        table(10, "Table B", done("Ann", 1), done("Bob", 2), done("Cat", 3)),
    ]  # fmt: skip

    lines = chip_counts(POKER_CUP, [*opening, going(11, "Cup", "Ann", "Bob")])

    # Each comes with the 24,000 the finals ask for, and pays 12,000 a game.
    assert shown(lines, 10, lambda x: f"{chips(x)} {x.out}") == "Ann 54000 None, Bob 25200 None, Dan 12000 None, Cat 4800 None"  # fmt: skip
    assert [x.cashback for x in lines] == [0.0] * 6


def test_a_run_counts_the_chips_of_the_cups_players(conn, add_match, run_id):
    first = add_match(("Ann", 200), ("Bob", 150), ("Cat", 100), ("Dan", -1), day=date(2026, 11, 1), placed=None)  # fmt: skip
    add_match(("Ann", 90), ("Bob", 80), placed="other")
    replaced = add_match(("Cat", 90), ("Bob", 80), ("Ann", 70), placed=None, state="replaced")  # fmt: skip
    seat_at(conn, 1, "Low 1", "Ann", "Bob", "Cat", "Dan", game=first)
    seat_at(conn, 2, "Nano 1", "Ann", "Bob", "Cat", game=replaced)
    conn.commit()

    derive_chip_counts(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT x.label, p.name, place, chips, cashback, in_play, pot, out, finished FROM chip_counts c "
        "JOIN stages x USING (stage_id) JOIN players p USING (player_id) WHERE run_id = %s ORDER BY 1, 3, 2",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("Stage 1", "Ann", 1, 3900, 100, None, None, None, True),
        ("Stage 1", "Bob", 2, 2700, 75, None, None, None, True),
        ("Stage 1", "Cat", 3, 1900, 50, None, None, None, True),
        ("Stage 1", "Dan", 4, 1500, 0, None, None, "timed_out", True),
        ("Stage 2", "Ann", 1, 3900, 100, 1100, 3300, None, False),
        ("Stage 2", "Bob", 2, 2700, 75, 1100, 3300, None, False),
        ("Stage 2", "Cat", 3, 1900, 50, 1100, 3300, None, False),
    ]

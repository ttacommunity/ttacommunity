import pytest
from builders import match_adder, new_run

from tta_ratings_engine.data.year_ranks import (
    YearEnd,
    derive_year_ranks,
    year_ranks,
)

ANN, BOB, CAT, DAN = 1, 2, 3, 4
NAMES = {ANN: "Ann", BOB: "Bob", CAT: "Cat", DAN: "Dan"}


def board(year, **ratings):
    """The year's last ratings, by player name."""
    ids = {name: player for player, name in NAMES.items()}
    return [YearEnd(ids[name], name, year, c) for name, c in ratings.items()]


def ranks_in(year, ends):
    """The year's ranks by player: the rank, and those before and after among the players of both years."""
    return {
        NAMES[r.player]: (r.rank, r.both_years_rank_before, r.both_years_rank)
        for r in year_ranks(ends)
        if r.year == year
    }


@pytest.mark.parametrize(
    ("ends", "want"),
    [
        pytest.param(
            board(2024, Ann=1500, Bob=1400),
            {"Ann": (1, None, None), "Bob": (2, None, None)},
            id="a first board is ranked by rating, with no year to compare",
        ),
        pytest.param(
            board(2023, Ann=1500, Bob=1400) + board(2024, Ann=1500, Bob=1400, Cat=1700, Dan=1450),
            {"Cat": (1, None, None), "Ann": (2, 1, 1), "Dan": (3, None, None), "Bob": (4, 2, 2)},
            id="players who join move the rank, not the change",
        ),
        pytest.param(
            board(2023, Cat=1700, Ann=1500, Bob=1400) + board(2024, Ann=1500, Bob=1600),
            {"Bob": (1, 2, 1), "Ann": (2, 1, 2)},
            id="players who leave do not lift those who stay",
        ),
        pytest.param(
            board(2022, Ann=1500, Bob=1400) + board(2023, Bob=1400) + board(2024, Ann=1500, Bob=1400),
            {"Ann": (1, None, None), "Bob": (2, 1, 1)},
            id="a player back after a year away is not compared",
        ),
        pytest.param(
            board(2022, Ann=1500, Bob=1400) + board(2024, Ann=1500, Bob=1400),
            {"Ann": (1, None, None), "Bob": (2, None, None)},
            id="after a year nobody played, no one is compared",
        ),
        pytest.param(
            board(2023, Bob=1400, Ann=1400) + board(2024, Bob=1500, Ann=1500),
            {"Ann": (1, 1, 1), "Bob": (2, 2, 2)},
            id="level ratings are ranked by name",
        ),
    ],
)  # fmt: skip
def test_a_years_ranks_and_their_change_among_players_of_both_years(ends, want):
    assert ranks_in(2024, ends) == want


def test_no_ratings_give_no_ranks():
    assert year_ranks([]) == []


def add_history(conn, run_id, player, day, c_rating, model="glicko2_daneo", fmt=0):
    conn.execute(
        "INSERT INTO rating_history (run_id, model_type, player_count, player_id, period_date, rating, rd, c_rating) "
        "VALUES (%s, %s, %s, %s, %s, %s, 50, %s)",
        (run_id, model, fmt, player, day, c_rating + 150, c_rating),
    )


def test_a_run_ranks_each_model_and_formats_last_ratings_without_hidden_players(conn):
    match_adder(conn)(("Ann", 3), ("Bob", 2), ("Cat", 1), ("Dan", 0))
    ids = {
        r["name"]: r["player_id"]
        for r in conn.execute("SELECT name, player_id FROM players").fetchall()
    }
    conn.execute(
        "INSERT INTO player_accounts (cge_user, player_id, name, banned) VALUES (900001, %s, 'Cat', true)",
        (ids["Cat"],),
    )
    conn.execute(
        "INSERT INTO cge_ids (cge_id, player_id, batch_id, deleted_at) "
        "SELECT repeat('d', 32), %s, max(batch_id), now() FROM import_batches",
        (ids["Dan"],),
    )
    run_id = new_run(conn)
    add_history(conn, run_id, ids["Ann"], "2024-02-01", 1700)
    add_history(conn, run_id, ids["Ann"], "2024-11-01", 1400)
    add_history(conn, run_id, ids["Bob"], "2024-06-01", 1500)
    add_history(conn, run_id, ids["Cat"], "2024-06-01", 1900)
    add_history(conn, run_id, ids["Dan"], "2024-06-01", 1800)
    add_history(conn, run_id, ids["Ann"], "2024-06-01", 1500, fmt=2)
    add_history(conn, run_id, ids["Ann"], "2024-06-01", 1500, model="glicko2_std")

    derive_year_ranks(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT model_type, player_count, name, year, rank FROM player_year_ranks JOIN players USING (player_id) "
        "WHERE run_id = %s",
        (run_id,),
    ).fetchall()
    assert {tuple(r.values()) for r in rows} == {
        ("glicko2_daneo", 0, "Bob", 2024, 1),
        ("glicko2_daneo", 0, "Ann", 2024, 2),
        ("glicko2_daneo", 2, "Ann", 2024, 1),
        ("glicko2_std", 0, "Ann", 2024, 1),
    }


def test_the_current_years_ranks_stop_at_the_months_ratings(conn):
    match_adder(conn)(("Ann", 3), ("Bob", 2), ("Cat", 1))
    ids = {
        r["name"]: r["player_id"]
        for r in conn.execute("SELECT name, player_id FROM players").fetchall()
    }
    run_id = new_run(conn)
    conn.execute(
        "UPDATE rating_runs SET started_at = '2026-12-01 00:30+00' WHERE run_id = %s",
        (run_id,),
    )
    for name, day, c_rating in [
        ("Ann", "2025-06-01", 1500),
        ("Bob", "2025-06-01", 1400),
        ("Ann", "2026-11-30", 1500),
        ("Bob", "2026-11-30", 1600),
        ("Ann", "2026-12-01", 1700),
        ("Cat", "2026-12-01", 1800),
    ]:
        add_history(conn, run_id, ids[name], day, c_rating)

    derive_year_ranks(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT name, rank, both_years_rank_before, both_years_rank FROM player_year_ranks "
        "JOIN players USING (player_id) WHERE run_id = %s AND year = 2026 ORDER BY rank",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [("Bob", 1, 2, 1), ("Ann", 2, 1, 2)]

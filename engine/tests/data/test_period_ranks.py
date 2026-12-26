import pytest
from builders import match_adder, new_run

from tta_ratings_engine.data.period_ranks import (
    PeriodRating,
    derive_period_ranks,
    period_ranks,
)

ANN, BOB, CAT = 1, 2, 3
NAMES = {ANN: "Ann", BOB: "Bob", CAT: "Cat"}


def rated(day, **ratings):
    """The ratings made on a day, by player name."""
    ids = {name: player for player, name in NAMES.items()}
    return [PeriodRating(ids[name], name, day, c) for name, c in ratings.items()]


@pytest.mark.parametrize(
    ("ratings", "want"),
    [
        pytest.param(
            rated("2024-01-31", Ann=1500, Bob=1600),
            {("2024-01-31", "Bob"): 1, ("2024-01-31", "Ann"): 2},
            id="best rating first",
        ),
        pytest.param(
            rated("2024-01-31", Ann=1500, Bob=1600) + rated("2024-02-29", Ann=1550),
            {("2024-01-31", "Bob"): 1, ("2024-01-31", "Ann"): 2, ("2024-02-29", "Bob"): 1, ("2024-02-29", "Ann"): 2},
            id="a player who did not play keeps their rating and is still ranked",
        ),
        pytest.param(
            rated("2024-02-29", Cat=1700) + rated("2024-01-31", Ann=1500),
            {("2024-01-31", "Ann"): 1, ("2024-02-29", "Cat"): 1, ("2024-02-29", "Ann"): 2},
            id="a player is ranked from their first rating on, whatever the order of the rows",
        ),
        pytest.param(
            rated("2024-01-31", Bob=1500, Ann=1500),
            {("2024-01-31", "Ann"): 1, ("2024-01-31", "Bob"): 2},
            id="level ratings are ranked by name",
        ),
        pytest.param([], {}, id="no ratings give no ranks"),
    ],
)  # fmt: skip
def test_every_player_rated_so_far_is_ranked_at_each_rating_date(ratings, want):
    assert {(r.day, NAMES[r.player]): r.rank for r in period_ranks(ratings)} == want


def test_a_run_ranks_glickod_over_all_formats_up_to_the_month_without_hidden_players(
    conn,
):
    match_adder(conn)(("Ann", 3), ("Bob", 2), ("Cat", 1))
    ids = {
        r["name"]: r["player_id"]
        for r in conn.execute("SELECT name, player_id FROM players").fetchall()
    }
    conn.execute(
        "INSERT INTO player_accounts (cge_user, player_id, name, banned) VALUES (900001, %s, 'Cat', true)",
        (ids["Cat"],),
    )
    run_id = new_run(conn)
    conn.execute(
        "UPDATE rating_runs SET started_at = '2026-12-01 00:30+00' WHERE run_id = %s",
        (run_id,),
    )
    for name, day, c_rating, model, player_count in [
        ("Ann", "2026-11-30", 1500, "glicko2_daneo", 0),
        ("Bob", "2026-11-30", 1400, "glicko2_daneo", 0),
        ("Cat", "2026-11-30", 1900, "glicko2_daneo", 0),
        ("Bob", "2026-11-30", 1800, "glicko2_std", 0),
        ("Bob", "2026-11-30", 1800, "glicko2_daneo", 2),
        ("Bob", "2026-12-01", 1800, "glicko2_daneo", 0),
    ]:
        conn.execute(
            "INSERT INTO rating_history (run_id, model_type, player_count, player_id, period_date, rating, rd, c_rating) "
            "VALUES (%s, %s, %s, %s, %s, %s, 50, %s)",
            (run_id, model, player_count, ids[name], day, c_rating + 150, c_rating),
        )

    derive_period_ranks(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT period_date::text, name, rank FROM player_period_ranks JOIN players USING (player_id) "
        "WHERE run_id = %s ORDER BY rank",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("2026-11-30", "Ann", 1),
        ("2026-11-30", "Bob", 2),
    ]

def formats(conn, run_id):
    rows = conn.execute(
        "SELECT player_count, games, pairs FROM run_format_counts WHERE run_id = %s",
        (run_id,),
    ).fetchall()
    return {r["player_count"]: (r["games"], r["pairs"]) for r in rows}


def seats_by_tier(conn, run_id):
    rows = conn.execute(
        "SELECT tier, sum(seats)::int AS n FROM seat_tier_stats WHERE run_id = %s GROUP BY tier",
        (run_id,),
    ).fetchall()
    return {r["tier"]: r["n"] for r in rows}


def test_a_run_counts_its_games_per_format_and_seats_per_tier(counted):
    # Two two-player games and one of three, as (games, pairs); the game never played is not counted.
    assert formats(counted.conn, counted.run_id) == {2: (2, 2), 3: (1, 3)}
    assert seats_by_tier(counted.conn, counted.run_id) == {"advanced": 7}

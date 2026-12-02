def stats(conn, run_id):
    """The run's seat statistics by player, format and seat: games, wins, draws, culture and each place's count."""
    rows = conn.execute(
        "SELECT name AS player, player_count, seat, games, wins, draws, avg_culture, p1, p2, p3, p4 "
        "FROM player_seat_stats JOIN players USING (player_id) WHERE run_id = %s",
        (run_id,),
    ).fetchall()
    return {
        (r["player"], r["player_count"], r["seat"]): (
            r["games"], r["wins"], r["draws"], float(r["avg_culture"]), r["p1"], r["p2"], r["p3"], r["p4"],
        )
        for r in rows
    }  # fmt: skip


def test_a_run_counts_each_players_seats_in_the_games_it_rated(counted):
    # By (player, players in the game, seat): games, wins, draws, average culture, then firsts to fourths.
    assert stats(counted.conn, counted.run_id) == {
        ("Ann", 2, 1): (2, 1, 1, 8.5, 2, 0, 0, 0),
        ("Bob", 2, 2): (2, 0, 1, 6.0, 1, 1, 0, 0),
        ("Bob", 3, 1): (1, 1, 0, 12.0, 1, 0, 0, 0),
        ("Ann", 3, 2): (1, 0, 0, 4.0, 0, 1, 0, 0),
        ("Cat", 3, 3): (1, 0, 0, 1.0, 0, 0, 1, 0),
    }

from datetime import date


def records(conn, run_id):
    """The run's records by format, year and player: opponents, wins, losses, draws and last game."""
    rows = conn.execute(
        "SELECT player_count, year, name AS player, opponents, wins, losses, draws, last_played "
        "FROM player_year_records JOIN players USING (player_id) WHERE run_id = %s",
        (run_id,),
    ).fetchall()
    return {
        (r["player_count"], r["year"], r["player"]): (
            r["opponents"],
            r["wins"],
            r["losses"],
            r["draws"],
            r["last_played"],
        )
        for r in rows
    }


def test_a_run_records_each_players_year_in_each_format(counted):
    # By (players in the game, year, player): opponents, wins, losses, draws, last game.
    assert records(counted.conn, counted.run_id) == {
        (2, 2023, "Ann"): (1, 1, 0, 0, date(2023, 5, 1)),
        (2, 2023, "Bob"): (1, 0, 1, 0, date(2023, 5, 1)),
        (2, 2024, "Ann"): (1, 0, 0, 1, date(2024, 2, 1)),
        (2, 2024, "Bob"): (1, 0, 0, 1, date(2024, 2, 1)),
        (3, 2024, "Bob"): (2, 2, 0, 0, date(2024, 3, 1)),
        (3, 2024, "Ann"): (2, 1, 1, 0, date(2024, 3, 1)),
        (3, 2024, "Cat"): (2, 0, 2, 0, date(2024, 3, 1)),
    }

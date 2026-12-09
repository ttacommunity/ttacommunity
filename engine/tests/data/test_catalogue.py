from datetime import date


def spans(conn, run_id):
    """The run's spans by level: series slug, then season and stage labels where the row has them."""
    rows = conn.execute(
        "SELECT t.slug, se.label AS season, st.label AS stage, c.games, c.players, c.first_game, c.last_game "
        "FROM catalogue_spans c JOIN series t USING (series_id) "
        "LEFT JOIN tournaments se USING (tournament_id) LEFT JOIN stages st USING (stage_id) "
        "WHERE c.run_id = %s",
        (run_id,),
    ).fetchall()
    return {
        (r["slug"], r["season"], r["stage"]): (
            r["games"],
            r["players"],
            r["first_game"],
            r["last_game"],
        )
        for r in rows
    }


def test_a_run_records_each_series_season_and_stage_span(counted):
    # As (games, players, first game, last game): the played games placed in a series.
    rated = (3, 3, date(2023, 5, 1), date(2024, 3, 1))
    other = (1, 2, date(2024, 3, 1), date(2024, 3, 1))

    assert spans(counted.conn, counted.run_id) == {
        ("rated", None, None): rated,
        ("rated", "1", None): rated,
        ("rated", "1", ""): rated,
        ("other", None, None): other,
        ("other", "1", None): other,
        ("other", "1", ""): other,
    }


def test_a_run_records_who_played_in_each_series_once(counted):
    rows = counted.conn.execute(
        "SELECT t.slug, p.name FROM catalogue_players c JOIN series t USING (series_id) JOIN players p USING (player_id) "
        "WHERE c.run_id = %s",
        (counted.run_id,),
    ).fetchall()

    assert sorted((r["slug"], r["name"]) for r in rows) == [
        ("other", "Eve"),
        ("other", "Fay"),
        ("rated", "Ann"),
        ("rated", "Bob"),
        ("rated", "Cat"),
    ]

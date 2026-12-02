from datetime import date

import psycopg
import pytest
from builders import new_run

from tta_ratings_engine.data.db import (
    RunNotRunning,
    connect,
    load_pairs,
    require_running,
)
from tta_ratings_engine.data.pairwise import expand_pairwise


def test_refuses_to_connect_without_a_database_url(monkeypatch):
    monkeypatch.delenv("RATINGS_DATABASE_URL", raising=False)

    with pytest.raises(RuntimeError, match="RATINGS_DATABASE_URL"):
        connect()


def test_connects_to_the_url_in_the_environment(monkeypatch, db_url):
    monkeypatch.setenv("RATINGS_DATABASE_URL", db_url)

    with connect() as c:
        assert c.execute("SELECT current_database() AS db").fetchone()["db"] in db_url


def test_an_unreachable_database_is_an_error_not_a_default(monkeypatch):
    monkeypatch.setenv(
        "RATINGS_DATABASE_URL", "postgres://nobody@127.0.0.1:1/none?connect_timeout=2"
    )

    with pytest.raises(psycopg.OperationalError):
        connect()


def test_require_running_accepts_only_a_running_run(conn, run_id):
    require_running(conn, run_id)

    with pytest.raises(RunNotRunning, match="does not exist"):
        require_running(conn, run_id + 1)
    for status in ("complete", "failed"):
        conn.execute("UPDATE rating_runs SET status = %s WHERE run_id = %s", (status, run_id))  # fmt: skip
        with pytest.raises(RunNotRunning, match=f"run {run_id} is {status}"):
            require_running(conn, run_id)


def test_load_pairs_gives_a_formats_eligible_pairs_of_one_run_in_order(conn, add_match, run_id, name_of):  # fmt: skip
    add_match(("A", 1), ("B", 2), day=date(2024, 2, 1))
    add_match(("C", 1), ("D", 2), day=date(2024, 1, 1))
    add_match(("E", 1), ("F", 2), ("G", 3), day=date(2024, 1, 1))
    add_match(("X", 1), ("Y", 2), eligible=False)
    expand_pairwise(conn, run_id)
    # Another run's pairs, of a game this run never saw.
    add_match(("H", 1), ("I", 2), day=date(2024, 3, 1))
    expand_pairwise(conn, new_run(conn))

    rows = load_pairs(conn, run_id, 0)

    # In date then game order, the dates as text.
    assert [(r["date"], name_of(r["player_a"])) for r in rows] == [
        ("2024-01-01", "C"),
        ("2024-01-01", "E"),
        ("2024-01-01", "E"),
        ("2024-01-01", "F"),
        ("2024-02-01", "A"),
    ]
    assert set(rows[0]) == {
        "match_id", "date", "tournament", "player_a", "player_b", "outcome_a", "weight", "player_count",
    }  # fmt: skip
    assert [len(load_pairs(conn, run_id, n)) for n in (2, 3)] == [2, 3]


def test_load_pairs_puts_an_earlier_date_before_a_lower_pair_number(conn, add_match, run_id, name_of):  # fmt: skip
    add_match(("A", 1), ("B", 2), day=date(2024, 1, 1))
    add_match(("C", 1), ("D", 2), day=date(2024, 2, 1))
    expand_pairwise(conn, run_id)
    # Pairs are numbered in date order as they are written, so the later pair is given the earlier date here.
    conn.execute(
        "UPDATE pairwise_matches SET date = '2023-12-01' WHERE run_id = %s AND date = '2024-02-01'", (run_id,)
    )  # fmt: skip

    rows = load_pairs(conn, run_id, 0)

    assert [(r["date"], name_of(r["player_a"])) for r in rows] == [
        ("2023-12-01", "C"),
        ("2024-01-01", "A"),
    ]

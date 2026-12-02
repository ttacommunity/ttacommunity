"""The ratings database: connections, run checks, and the reads and writes the models share.

The database address comes from RATINGS_DATABASE_URL. Its schema is the
goose migrations in backend/migrations/ratings.
"""

import os
from collections.abc import Iterable

import psycopg
from psycopg.abc import Params, QueryNoTemplate
from psycopg.rows import DictRow, dict_row

# DictConnection is a connection whose rows are dicts, as connect opens them.
DictConnection = psycopg.Connection[DictRow]


def connect(url: str | None = None) -> DictConnection:
    """Opens the ratings database at url, or at RATINGS_DATABASE_URL, with rows as dicts.

    The connection autocommits, so each `with conn.transaction()` block is a
    real transaction, committed when it ends. Raises RuntimeError if neither
    is set, and psycopg.OperationalError if the database cannot be reached.
    """
    url = url or os.environ.get("RATINGS_DATABASE_URL")
    if not url:
        raise RuntimeError("No database: pass a URL or set RATINGS_DATABASE_URL")
    return psycopg.connect(url, row_factory=dict_row, autocommit=True)


def one_row(
    conn: DictConnection, query: QueryNoTemplate, params: Params | None = None
) -> DictRow:
    """Returns the row of a query that always gives one, such as an aggregate or a RETURNING.

    Raises LookupError if it gives none.
    """
    row = conn.execute(query, params).fetchone()
    if row is None:
        raise LookupError("a query that always gives a row gave none")
    return row


class RunNotRunning(Exception):
    """Raised on a write into a rating run that is missing or no longer running."""


def require_running(conn: DictConnection, run_id: int) -> None:
    """Raises RunNotRunning unless the run exists and is running.

    Holds a share lock on the run until the transaction ends, so it cannot
    be finished or published mid-write.
    """
    row = conn.execute(
        "SELECT status FROM rating_runs WHERE run_id = %s FOR SHARE", (run_id,)
    ).fetchone()
    if row is None:
        raise RunNotRunning(f"run {run_id} does not exist")
    if row["status"] != "running":
        raise RunNotRunning(f"run {run_id} is {row['status']}, not running")


def load_pairs(
    conn: DictConnection, run_id: int, player_count: int | None
) -> list[DictRow]:
    """Returns the run's eligible pairs for a format (0 for all), in date then pair order.

    Dates come back as 'YYYY-MM-DD' strings, the form the models parse.
    """
    fmt = "AND player_count = %(fmt)s" if player_count and player_count > 0 else ""
    return conn.execute(
        f"""
        SELECT match_id, to_char(date, 'YYYY-MM-DD') AS date, tournament,
               player_a, player_b, outcome_a, weight, player_count
        FROM pairwise_matches
        WHERE run_id = %(run)s AND glicko_eligible {fmt}
        ORDER BY pairwise_matches.date, pairwise_id
        """,
        {"run": run_id, "fmt": player_count},
    ).fetchall()


RATING_COLUMNS = (
    "model_type, player_count, player_id, rating, rd, sigma, c_rating, rank, rank_delta, "
    "games_played, opponents_count, wins, losses, draws, win_rate, last_played"
)
HISTORY_COLUMNS = (
    "model_type, player_count, player_id, period_date, rating, rd, c_rating"
)
WINDOW_COLUMNS = "model_type, player_count, delta_window, period_date, player_id, rating, rd, c_rating, rank"


def run_last_game(conn: DictConnection, run_id: int) -> str | None:
    """Returns the date of the run's last pair as 'YYYY-MM-DD', the date its delta windows reach back from, or None."""
    last: str | None = one_row(
        conn,
        "SELECT to_char(max(date), 'YYYY-MM-DD') AS last FROM pairwise_matches WHERE run_id = %s",
        (run_id,),
    )["last"]
    return last


def save_model_results(
    conn: DictConnection,
    run_id: int,
    model_type: str,
    player_count: int,
    rating_rows: Iterable[tuple],
    history_rows: Iterable[tuple],
    window_rows: Iterable[tuple],
) -> None:
    """Replaces one model and format's ratings, history and delta window boards in a run.

    Rows are tuples in RATING_COLUMNS, HISTORY_COLUMNS and WINDOW_COLUMNS order,
    without the run_id. Written with COPY; the caller commits. Raises RunNotRunning.
    """
    require_running(conn, run_id)
    for table in ("player_ratings", "rating_history", "rating_windows"):
        conn.execute(
            f"DELETE FROM {table} WHERE run_id = %s AND model_type = %s AND player_count = %s",
            (run_id, model_type, player_count),
        )
    for table, columns, rows in (
        ("player_ratings", RATING_COLUMNS, rating_rows),
        ("rating_history", HISTORY_COLUMNS, history_rows),
        ("rating_windows", WINDOW_COLUMNS, window_rows),
    ):
        with conn.cursor().copy(f"COPY {table} (run_id, {columns}) FROM STDIN") as copy:
            for row in rows:
                copy.write_row((run_id, *row))

"""One database and run the counting tests share: every count is taken once, and each test reads its own table."""

from datetime import date
from types import SimpleNamespace

import pytest
from builders import match_adder, new_run

from tta_ratings_engine.data.analysis_counts import derive_analysis_counts
from tta_ratings_engine.data.catalogue import derive_catalogue
from tta_ratings_engine.data.db import connect
from tta_ratings_engine.data.pairwise import expand_pairwise
from tta_ratings_engine.data.seat_stats import derive_seat_stats
from tta_ratings_engine.data.winchance import derive_winchance_seats
from tta_ratings_engine.data.year_records import derive_year_records


@pytest.fixture(scope="session")
def counted(shared_database):
    """A run with its counts taken, of these games in the rated series: on 1 May 2023 Ann (10) beats Bob (5); on
    1 February 2024 they draw, 7 all; on 1 March 2024 Bob (12) beats Ann (4) and Cat (1); and a game on 1 April
    2024 that was never played. Outside it, Eve beats Fay on 1 March 2024 in another series, and one game is
    placed nowhere."""
    conn = connect(shared_database())
    add = match_adder(conn)
    add(("Ann", 10), ("Bob", 5), day=date(2023, 5, 1))
    add(("Ann", 7), ("Bob", 7), day=date(2024, 2, 1))
    add(("Bob", 12), ("Ann", 4), ("Cat", 1), day=date(2024, 3, 1))
    add(("Ann", 20), ("Bob", 1), day=date(2024, 4, 1), state="never_played")
    add(("Eve", 10), ("Fay", 5), day=date(2024, 3, 1), placed="other")
    add(("Ann", 10), ("Bob", 5), day=date(2024, 5, 1), placed=None)
    run_id = new_run(conn)
    expand_pairwise(conn, run_id)
    for count in (derive_seat_stats, derive_year_records, derive_catalogue, derive_analysis_counts,
                  derive_winchance_seats):  # fmt: skip
        count(conn=conn, run_id=run_id)
    yield SimpleNamespace(conn=conn, run_id=run_id)
    conn.close()

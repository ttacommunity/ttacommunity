"""One database and run the model tests share: each test takes its own step on it and reads that step's tables."""

from datetime import date
from types import SimpleNamespace

import pytest
from builders import match_adder, new_run

from tta_ratings_engine.data.db import connect
from tta_ratings_engine.data.pairwise import expand_pairwise


@pytest.fixture(scope="session")
def rated(shared_database):
    """A run with its pairs, of three months of 2024: each month Alice beats Bob on the 5th and Carol on the 12th,
    and Bob draws Carol on the 19th; then on 25 March Dave beats Bob, who beats Alice, in one game."""
    conn = connect(shared_database())
    add = match_adder(conn)
    for month in (1, 2, 3):
        add(("Alice", 100), ("Bob", 50), day=date(2024, month, 5))
        add(("Alice", 100), ("Carol", 50), day=date(2024, month, 12))
        add(("Bob", 70), ("Carol", 70), day=date(2024, month, 19))
    add(("Alice", 10), ("Bob", 20), ("Dave", 30), day=date(2024, 3, 25))
    run_id = new_run(conn)
    expand_pairwise(conn, run_id)
    yield SimpleNamespace(conn=conn, run_id=run_id)
    conn.close()

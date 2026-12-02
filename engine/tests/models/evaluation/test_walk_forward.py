"""Tests for walk-forward out-of-sample calibration engine and web integration."""

import math

import pytest

from tta_ratings_engine.models.evaluation.walk_forward import (
    compute_metrics_from_preds,
    favourite,
    run_walk_forward_evaluation,
    walk_forward,
)
from tta_ratings_engine.models.glicko2.engine import Rating


@pytest.mark.parametrize(
    ("name", "a", "b", "score_a", "want_score"),
    [
        ("a is the favourite", 1700, 1500, 0.0, 0.0),
        ("b is the favourite", 1500, 1700, 0.0, 1.0),
        ("even", 1500, 1500, 1.0, 1.0),
    ],
)
def test_a_game_is_predicted_for_its_favourite(name, a, b, score_a, want_score):
    p, score = favourite(Rating(a, 80, 0.06), Rating(b, 80, 0.06), score_a)

    assert p >= 0.5, name
    assert (p > 0.5) == (a != b), name
    assert score == want_score, name


def test_compute_metrics_from_preds():
    """Verify Brier score, ECE, accuracy, and log loss calculation on known values."""
    preds = [0.8, 0.6, 0.7, 0.9]
    actuals = [1.0, 0.0, 1.0, 1.0]

    res = compute_metrics_from_preds(preds, actuals)
    assert res["matches"] == 4
    # Brier: ((0.8-1)^2 + (0.6-0)^2 + (0.7-1)^2 + (0.9-1)^2) / 4
    # = (0.04 + 0.36 + 0.09 + 0.01) / 4 = 0.50 / 4 = 0.125
    assert math.isclose(res["brier"], 0.125, rel_tol=1e-3)
    assert res["accuracy"] == 75.0  # 3 out of 4 correct (pred > 0.5 and actual == 1.0)
    assert res["ece"] >= 0.0
    assert "bin_data" in res


def won(winner, loser, day, match_id):
    """Returns the pair of a two-player game the winner won."""
    return {"player_a": winner, "player_b": loser, "outcome_a": 1.0, "player_count": 2, "match_id": match_id,
            "date": day}  # fmt: skip


def test_a_month_is_evaluated_from_the_months_before_it():
    """January is burn-in; February's one game is predicted for each model."""
    pairs = [won("Alice", "Bob", f"2022-01-{day}", day) for day in (10, 11, 12)]
    pairs.append(won("Alice", "Charlie", "2022-02-15", 20))

    _, months, aggregated, _ = walk_forward(pairs, 2, "2022-02", verbose=False)

    assert months == ["2022-02"]
    assert {m: aggregated[m]["matches"] for m in ("glicko2_std", "glicko2_daneo")} == {
        "glicko2_std": 1,
        "glicko2_daneo": 1,
    }


@pytest.mark.parametrize(
    ("games", "months_after"),
    [
        pytest.param(15, 0, id="fifteen games reach the prior"),
        pytest.param(5, 14, id="five games then a year away lower the threshold"),
    ],
)
def test_a_players_first_month_is_predicted_without_their_later_games(
    games, months_after
):
    """Alice is strong from burn-in; Newbie, unknown until 2022-02, then beats her every game."""
    pairs = [won("Alice", "Bob", f"2022-01-0{day}", day) for day in range(1, 6)]
    pairs += [won("Newbie", "Alice", f"2022-02-{day:02d}", 100 + day) for day in range(1, games + 1)]  # fmt: skip
    for i in range(months_after):
        year, month = divmod(2022 * 12 + 2 + i, 12)
        pairs.append(won("Alice", "Bob", f"{year}-{month + 1:02d}-01", 200 + i))

    _, _, _, monthly = walk_forward(pairs, 2, "2022-02", verbose=False)

    first_month = monthly["2022-02"]
    assert {m: first_month[m]["accuracy"] for m in first_month} == {
        "glicko2_daneo": 0.0,
        "glicko2_daneo_softer": 0.0,
        "glicko2_std": 0.0,
    }


def test_each_evaluated_month_is_reported_in_order():
    pairs = [won("Alice", "Bob", "2022-01-10", 1), won("Alice", "Charlie", "2022-02-15", 2),
             won("Bob", "Charlie", "2022-03-01", 3)]  # fmt: skip
    months = []

    walk_forward(pairs, 2, "2022-02", verbose=False, on_month=months.append)

    assert months == ["2022-02", "2022-03"]


def test_results_are_stored_in_the_run_per_model_and_month(rated):
    conn, run_id = rated.conn, rated.run_id

    run_walk_forward_evaluation(
        player_count=2, start_eval_month="2024-02", verbose=False, models_filter=["glicko2_std"], conn=conn,
        run_id=run_id,
    )  # fmt: skip

    rows = conn.execute(
        "SELECT model_type, period_month, matches_evaluated, bin_data FROM walk_forward_calibration "
        "WHERE run_id = %s AND player_count = 2 ORDER BY model_type, period_month",
        (run_id,),
    ).fetchall()
    # Three two-player games a month, January being burn-in.
    assert [
        (r["model_type"], r["period_month"], r["matches_evaluated"]) for r in rows
    ] == [
        ("glicko2_std", "2024-02", 3),
        ("glicko2_std", "2024-03", 3),
        ("glicko2_std", "AGGREGATED", 6),
    ]
    assert len(rows[0]["bin_data"]["labels"]) == 10

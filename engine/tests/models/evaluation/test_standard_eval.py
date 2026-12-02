from pathlib import Path

import tta_ratings_engine
from tta_ratings_engine.models.evaluation.standard_eval import (
    run_standard_calibration_all,
)

ENGINE_DIR = Path(tta_ratings_engine.__file__).resolve().parents[2]


def test_calibration_is_stored_in_the_run_and_nowhere_else(rated):
    conn, run_id = rated.conn, rated.run_id
    before = set(ENGINE_DIR.rglob("*.json"))

    run_standard_calibration_all(
        verbose=False, model_filter=["glicko2_std", "glicko2_daneo"], formats=[2], conn=conn, run_id=run_id
    )  # fmt: skip

    rows = conn.execute(
        "SELECT model_type, player_count, period_month, matches_evaluated, bin_data "
        "FROM standard_calibration WHERE run_id = %s ORDER BY model_type",
        (run_id,),
    ).fetchall()
    # Nine two-player games.
    assert [
        (r["model_type"], r["player_count"], r["period_month"], r["matches_evaluated"])
        for r in rows
    ] == [("glicko2_daneo", 2, "AGGREGATED", 9), ("glicko2_std", 2, "AGGREGATED", 9)]
    assert len(rows[0]["bin_data"]["labels"]) == 10
    # Upstream wrote its results to JSON files beside the code.
    assert set(ENGINE_DIR.rglob("*.json")) == before
    assert not (ENGINE_DIR / "data").exists()

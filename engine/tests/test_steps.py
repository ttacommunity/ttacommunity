"""Rules every step of a run keeps: it writes only to a running run, and replaces only its own run's rows."""

import pytest
from builders import (
    golden_facts,
    golden_season,
    match_adder,
    new_run,
    results_series,
)

from tta_ratings_engine.data.analysis_counts import derive_analysis_counts
from tta_ratings_engine.data.badges import derive_tournament_badges
from tta_ratings_engine.data.catalogue import derive_catalogue
from tta_ratings_engine.data.champions import derive_season_champions
from tta_ratings_engine.data.chip_counts import derive_chip_counts
from tta_ratings_engine.data.community import derive_community
from tta_ratings_engine.data.db import RunNotRunning
from tta_ratings_engine.data.editions import derive_edition_podiums
from tta_ratings_engine.data.pairwise import expand_pairwise
from tta_ratings_engine.data.period_ranks import derive_period_ranks
from tta_ratings_engine.data.podiums import derive_podiums
from tta_ratings_engine.data.points_tables import derive_points_tables
from tta_ratings_engine.data.seat_stats import derive_seat_stats
from tta_ratings_engine.data.team_tables import derive_team_tables
from tta_ratings_engine.data.teams import derive_teams
from tta_ratings_engine.data.tournaments import derive_tournaments
from tta_ratings_engine.data.winchance import (
    derive_winchance_form,
    derive_winchance_seats,
    fit_winchance_exponents,
)
from tta_ratings_engine.data.year_ranks import derive_year_ranks
from tta_ratings_engine.data.year_records import derive_year_records
from tta_ratings_engine.models.evaluation.standard_eval import (
    run_standard_calibration_all,
)
from tta_ratings_engine.models.evaluation.walk_forward import (
    run_walk_forward_evaluation,
)
from tta_ratings_engine.models.glicko2.calculator import compute_glicko2_ratings


def ratings(conn, run_id):
    for player_count in (0, 2):
        compute_glicko2_ratings(engine="glicko2_daneo", player_count=player_count, conn=conn, run_id=run_id)  # fmt: skip


def calibration(conn, run_id):
    run_standard_calibration_all(
        verbose=False, model_filter=["glicko2_daneo"], formats=[2], conn=conn, run_id=run_id
    )  # fmt: skip


def walk_forward(conn, run_id):
    run_walk_forward_evaluation(
        player_count=2, start_eval_month="2022-01", verbose=False, conn=conn, run_id=run_id
    )  # fmt: skip


def on_run(step):
    return lambda conn, run_id: step(conn=conn, run_id=run_id)


# Each step, in the order a run takes them, with the tables it writes.
STEPS = {
    "pairs": (expand_pairwise, ["pairwise_matches"]),
    "seat stats": (on_run(derive_seat_stats), ["player_seat_stats"]),
    "ratings": (ratings, ["player_ratings", "rating_history", "rating_windows"]),
    "year ranks": (on_run(derive_year_ranks), ["player_year_ranks"]),
    "period ranks": (on_run(derive_period_ranks), ["player_period_ranks"]),
    "calibration": (calibration, ["standard_calibration"]),
    "walk-forward": (walk_forward, ["walk_forward_calibration"]),
    "podiums": (on_run(derive_podiums), ["tournament_derived_podiums"]),
    "edition podiums": (on_run(derive_edition_podiums), ["tournament_derived_podiums"]),
    "tournaments": (on_run(derive_tournaments), ["tournament_games", "tournament_standings", "tournament_records"]),
    "community": (on_run(derive_community), ["community_event_points", "community_edition_points", "community_rankings"]),
    "catalogue": (on_run(derive_catalogue), ["catalogue_spans", "catalogue_players"]),
    "year records": (on_run(derive_year_records), ["player_year_records"]),
    "season champions": (on_run(derive_season_champions), ["tournament_season_champions"]),
    "teams": (on_run(derive_teams), ["tournament_teams"]),
    "points tables": (on_run(derive_points_tables), ["points_tables"]),
    "team tables": (on_run(derive_team_tables), ["team_tables"]),
    "chip counts": (on_run(derive_chip_counts), ["chip_counts"]),
    "titles": (on_run(derive_tournament_badges), ["player_titles", "player_peak_titles", "player_yearly_titles"]),
    "analysis counts": (on_run(derive_analysis_counts), ["seat_tier_stats", "run_format_counts"]),
    "win chance seats": (on_run(derive_winchance_seats), ["winchance_seats"]),
    "win chance exponents": (on_run(fit_winchance_exponents), ["winchance_exponents"]),
    "win chance form": (on_run(derive_winchance_form), ["winchance_form_params", "player_winchance_form"]),
}  # fmt: skip


def rows_of(conn, run_id):
    """Every row of a run, by table, without its run and the ids the database numbers it by, in a stable order."""
    tables = conn.execute(
        "SELECT conrelid::regclass::text AS t FROM pg_constraint "
        "WHERE confrelid = 'rating_runs'::regclass AND contype = 'f' AND confdeltype = 'c' AND conparentid = 0"
    ).fetchall()
    out = {}
    for t in sorted(r["t"] for r in tables):
        rows = conn.execute(f"SELECT * FROM {t} WHERE run_id = %s", (run_id,)).fetchall()  # fmt: skip
        out[t] = sorted(str({k: v for k, v in r.items() if k not in ("run_id", "pairwise_id")}) for r in rows)  # fmt: skip
    return out


@pytest.fixture(scope="module")
def runs(module_conn):
    """Three runs of one season: two running, every step taken once on each, and one with its pairs, finished."""
    conn = module_conn
    results_series(conn)
    add = match_adder(conn)
    golden_season(add)
    golden_facts(conn, add)
    run, other, finished = new_run(conn), new_run(conn), new_run(conn)
    for step, _ in STEPS.values():
        step(conn, other)
    alone = rows_of(conn, other)
    for step, _ in STEPS.values():
        step(conn, run)
    expand_pairwise(conn, finished)
    conn.execute("UPDATE rating_runs SET status = 'complete' WHERE run_id = %s", (finished,))  # fmt: skip
    conn.commit()
    return {"run": run, "other": other, "finished": finished, "once": rows_of(conn, run), "alone": alone}  # fmt: skip


@pytest.mark.parametrize("name", STEPS)
def test_a_step_refuses_a_run_that_is_not_running(module_conn, runs, name):
    step, _ = STEPS[name]
    before = rows_of(module_conn, runs["finished"])

    with pytest.raises(RunNotRunning):
        step(module_conn, runs["finished"])

    assert rows_of(module_conn, runs["finished"]) == before


@pytest.mark.parametrize("name", STEPS)
def test_a_step_writes_its_tables(module_conn, runs, name):
    _, tables = STEPS[name]

    assert [t for t in tables if not runs["once"][t]] == []


@pytest.mark.parametrize("name", STEPS)
def test_a_step_taken_again_replaces_its_runs_rows(module_conn, runs, name):
    step, _ = STEPS[name]

    step(module_conn, runs["run"])

    assert rows_of(module_conn, runs["run"]) == runs["once"]


def test_the_steps_of_one_run_leave_another_runs_rows_alone(module_conn, runs):
    assert rows_of(module_conn, runs["other"]) == runs["alone"]

import math
from datetime import date

import numpy as np
import pytest

from tta_ratings_engine.data.analysis_counts import derive_analysis_counts
from tta_ratings_engine.data.db import RunNotRunning
from tta_ratings_engine.data.pairwise import expand_pairwise
from tta_ratings_engine.data.winchance import (
    MODELS,
    choose_exponents,
    derive_winchance_seats,
    fit_winchance_exponents,
    seat_offsets,
)

LN2 = math.log(2)


@pytest.mark.parametrize(
    ("name", "rates", "want"),
    [
        ("equal seats", [0.5, 0.5], [0.0, 0.0]),
        ("seat 1 wins twice as often", [2 / 3, 1 / 3], [LN2 / 2, -LN2 / 2]),
        ("three seats", [0.5, 0.25, 0.25], [2 * LN2 / 3, -LN2 / 3, -LN2 / 3]),
        ("a seat that never won", [1.0, 0.0], [0.0, 0.0]),
        ("a seat with no games", [0.5, None, 0.5], [0.0, 0.0, 0.0]),
    ],
)
def test_seat_offsets_are_zero_mean_log_win_rates(name, rates, want):
    assert seat_offsets(rates) == pytest.approx(want), name


def simulated_games(seed, games, players, exponents):
    """Invented games: strengths spread like ratings, finishing orders drawn place by place, each place's choice
    sharpened by its exponent."""
    rng = np.random.default_rng(seed)
    mu = rng.normal(0, 1, (games, players))
    order = np.zeros((games, players), dtype=int)
    for g in range(games):
        left = list(range(players))
        for k in range(players - 1):
            w = np.exp(exponents[k] * mu[g, left])
            pick = left[rng.choice(len(left), p=w / w.sum())]
            order[g, k] = pick
            left.remove(pick)
        order[g, players - 1] = left[0]
    return mu, np.zeros_like(mu), order


@pytest.mark.parametrize(
    ("name", "players", "exponents"),
    [
        ("plain 3-player", 3, [1.0, 1.0]),
        ("later place blunted, 3-player", 3, [1.0, 0.6]),
        ("later places blunted, 4-player", 4, [1.0, 0.8, 0.5]),
    ],
)
def test_the_fit_recovers_the_exponents_games_were_made_with(name, players, exponents):
    mu, phi, order = simulated_games(7, 4000, players, exponents)

    fit = choose_exponents(mu, phi, order, [0.0] * players)

    assert fit.exponents == pytest.approx(exponents, abs=0.12), name
    assert fit.fit_games == 4000
    assert fit.held_out_games == 1200


def test_the_held_out_games_pick_the_form():
    mu, phi, order = simulated_games(11, 4000, 3, [1.6, 0.6])

    fit = choose_exponents(mu, phi, order, [0.0, 0.0, 0.0])

    assert fit.form == "free"
    assert fit.loss_free < fit.loss_winner_fixed < fit.loss_plain


def test_four_players_fit_the_winners_exponent_freely():
    mu, phi, order = simulated_games(13, 4000, 4, [1.6, 0.8, 0.5])

    fit = choose_exponents(mu, phi, order, [0.0] * 4)

    assert fit.form == "free"
    assert fit.exponents[0] > 1.2
    assert fit.loss_free is not None
    assert fit.loss_free < fit.loss_winner_fixed


def test_too_few_games_keep_the_plain_model():
    mu, phi, order = simulated_games(3, 50, 4, [1.0, 0.5, 0.5])

    fit = choose_exponents(mu, phi, order, [0.0] * 4)

    assert (fit.form, fit.exponents, fit.fit_games, fit.held_out_games) == (
        "plain",
        [1.0, 1.0, 1.0],
        50,
        0,
    )
    assert (fit.loss_plain, fit.loss_free, fit.loss_winner_fixed) == (None, None, None)


def offsets_of(conn, run_id):
    rows = conn.execute(
        "SELECT player_count, seat_offsets FROM winchance_seats WHERE run_id = %s",
        (run_id,),
    ).fetchall()
    return {r["player_count"]: r["seat_offsets"] for r in rows}


def test_a_run_records_each_formats_seat_offsets(conn, add_match, run_id):
    add_match(("Ann", 10), ("Bob", 5), day=date(2024, 1, 1))
    add_match(("Cat", 10), ("Ann", 5), day=date(2024, 2, 1))
    add_match(("Bob", 3), ("Cat", 8), day=date(2024, 3, 1))
    expand_pairwise(conn, run_id)
    derive_analysis_counts(conn=conn, run_id=run_id)

    derive_winchance_seats(conn=conn, run_id=run_id)

    got = offsets_of(conn, run_id)
    assert got[2] == pytest.approx([LN2 / 2, -LN2 / 2])
    assert (got[3], got[4]) == ([0.0] * 3, [0.0] * 4)


def rate_before(conn, run_id, name, day):
    """Gives name a 3-player rating, in every fitted model, from before day."""
    for model in MODELS:
        conn.execute(
            "INSERT INTO rating_history (run_id, model_type, player_count, period_date, rating, rd, c_rating, "
            "player_id) SELECT %s, %s, 3, %s, 1500, 80, 1340, player_id FROM players WHERE name = %s",
            (run_id, model, day, name),
        )


def exponent_rows(conn, run_id):
    return conn.execute(
        "SELECT model_type, player_count, form, exponents, fit_games FROM winchance_exponents WHERE run_id = %s "
        "ORDER BY 1, 2",
        (run_id,),
    ).fetchall()


def test_the_fit_reads_only_the_last_two_years_of_fully_rated_untied_games(
    conn, add_match, run_id
):
    add_match(("Ann", 1), ("Bob", 2), ("Cat", 3), day=date(2023, 1, 1))
    add_match(("Ann", 1), ("Bob", 2), ("Cat", 3), day=date(2024, 1, 1))
    add_match(("Ann", 9), ("Bob", 2), ("Cat", 3), day=date(2025, 6, 1))
    add_match(("Ann", 9), ("Bob", 9), ("Cat", 3), day=date(2025, 7, 1))
    add_match(("Ann", 9), ("Bob", 2), ("Dan", 3), day=date(2025, 8, 1))
    for name in ("Ann", "Bob", "Cat"):
        rate_before(conn, run_id, name, date(2022, 12, 1))
    expand_pairwise(conn, run_id)
    derive_analysis_counts(conn=conn, run_id=run_id)
    derive_winchance_seats(conn=conn, run_id=run_id)

    fit_winchance_exponents(conn=conn, run_id=run_id)

    rows = exponent_rows(conn, run_id)
    assert [(r["model_type"], r["player_count"]) for r in rows] == [
        (m, n) for m in sorted(MODELS) for n in (3, 4)
    ]
    assert {(r["player_count"], r["fit_games"]) for r in rows} == {(3, 2), (4, 0)}
    assert {
        (r["form"], tuple(r["exponents"])) for r in rows if r["player_count"] == 3
    } == {("plain", (1.0, 1.0))}


@pytest.mark.parametrize("step", [derive_winchance_seats, fit_winchance_exponents])
def test_a_finished_run_gets_no_win_chance_inputs(conn, add_match, run_id, step):
    add_match(("Ann", 10), ("Bob", 5))
    expand_pairwise(conn, run_id)
    conn.execute(
        "UPDATE rating_runs SET status = 'complete' WHERE run_id = %s", (run_id,)
    )

    with pytest.raises(RunNotRunning):
        step(conn=conn, run_id=run_id)


def test_compute_player_forms_decays_with_60_day_half_life():
    from tta_ratings_engine.data.winchance import compute_player_forms

    d0 = date(2026, 1, 1)
    d60 = date(2026, 3, 2)  # 60 days later
    # Equal-rated players (mu=0, phi=0.3): expected=0.5, player 1 wins (+0.5 residual).
    pairs = [
        (d0, 100, 1, 2, 1.0, 0.0, 0.3, 0.0, 0.3),
    ]
    final, before = compute_player_forms(pairs, d60)
    assert before[(100, 1)] == (0.0, 0.0)
    assert final[1][0] == pytest.approx(0.25, rel=1e-6)
    assert final[1][1] == pytest.approx(0.5, rel=1e-6)
    assert final[2][0] == pytest.approx(-0.25, rel=1e-6)

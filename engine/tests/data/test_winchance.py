import math
from datetime import date

import numpy as np
import pytest

from tta_ratings_engine.data.analysis_counts import derive_analysis_counts
from tta_ratings_engine.data.pairwise import expand_pairwise
from tta_ratings_engine.data.winchance import (
    MODELS,
    FormFacts,
    choose_exponents,
    compute_player_forms,
    derive_winchance_form,
    derive_winchance_seats,
    fit_winchance_exponents,
    seat_offsets,
    winchance_form,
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
    ("name", "exponents"),
    [
        ("plain", [1.0, 1.0]),
        ("later place blunted", [1.0, 0.6]),
    ],
)
def test_the_fit_recovers_the_exponents_games_were_made_with(name, exponents):
    mu, phi, order = simulated_games(7, 1500, 3, exponents)

    fit = choose_exponents(mu, phi, order, [0.0] * 3)

    assert fit.exponents == pytest.approx(exponents, abs=0.12), name
    assert (fit.fit_games, fit.held_out_games) == (1500, 450)


def test_the_held_out_games_pick_the_form():
    mu, phi, order = simulated_games(11, 1000, 3, [1.6, 0.6])

    fit = choose_exponents(mu, phi, order, [0.0, 0.0, 0.0])

    assert fit.form == "free"
    assert fit.loss_free < fit.loss_winner_fixed < fit.loss_plain


def test_four_players_fit_every_exponent_freely():
    exponents = [1.6, 0.8, 0.5]
    mu, phi, order = simulated_games(13, 2000, 4, exponents)

    fit = choose_exponents(mu, phi, order, [0.0] * 4)

    assert fit.form == "free"
    assert fit.exponents == pytest.approx(exponents, abs=0.12)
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


def test_a_run_records_each_formats_seat_offsets(counted):
    rows = counted.conn.execute(
        "SELECT player_count, seat_offsets FROM winchance_seats WHERE run_id = %s", (counted.run_id,)
    ).fetchall()  # fmt: skip

    got = {r["player_count"]: r["seat_offsets"] for r in rows}
    # Of two two-player games the first seat won one and drew one: it wins three times as often as the second.
    assert got[2] == pytest.approx([math.log(3) / 2, -math.log(3) / 2])
    # A format where a seat never won, or with no game, has no offsets.
    assert (got[3], got[4]) == ([0.0] * 3, [0.0] * 4)


def rate_before(conn, run_id, name, day, players=3, rating=1500):
    """Gives name a rating in the players-player format, in every fitted model, from before day."""
    for model in MODELS:
        conn.execute(
            "INSERT INTO rating_history (run_id, model_type, player_count, period_date, rating, rd, c_rating, "
            "player_id) SELECT %s, %s, %s, %s, %s, 80, 1340, player_id FROM players WHERE name = %s",
            (run_id, model, players, day, rating, name),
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


def test_compute_player_forms_decays_with_60_day_half_life():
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


def pair_row(game_id, player_a, player_b, ra=1500, rb=1500):
    """A pair player_a won on 1 January 2026, as the form step reads it, with each player's rating before it."""
    return {"date": date(2026, 1, 1), "game_id": game_id, "player_a": player_a, "player_b": player_b,
            "outcome_a": 1.0, "ra": ra, "rda": 80, "rb": rb, "rdb": 80}  # fmt: skip


def test_form_leaves_out_a_pair_with_a_player_not_yet_rated():
    facts = FormFacts(
        pair_rows=[pair_row(1, 1, 2), pair_row(2, 1, 3, rb=None)],
        seat_rows=[],
        offsets=[0.0, 0.0],
        exponents=[1.0],
    )

    forms, params = winchance_form(facts, 2, date(2026, 1, 1))

    # Equally rated, player 1 was expected half a win of the one pair that counts.
    assert {p: s for p, (s, _) in forms.items()} == pytest.approx({1: 0.5, 2: -0.5})
    assert {p: w for p, (_, w) in forms.items()} == {1: 1.0, 2: 1.0}
    # Too few games to fit: form changes no chance.
    assert params == (0.0, 10.0)


def form_sums(conn, run_id):
    rows = conn.execute(
        "SELECT f.model_type, f.player_count, p.name, f.form_sum FROM player_winchance_form f "
        "JOIN players p USING (player_id) WHERE f.run_id = %s",
        (run_id,),
    ).fetchall()
    return {(r["model_type"], r["player_count"], r["name"]): r["form_sum"] for r in rows}  # fmt: skip


def test_the_form_reads_a_formats_eligible_pairs_with_the_ratings_from_before_each_game(
    conn, add_match, run_id
):
    day = date(2025, 6, 1)
    add_match(("Ann", 9), ("Bob", 2), day=day)
    add_match(("Cat", 9), ("Dan", 2), day=day, eligible=False)
    add_match(("Ann", 9), ("Bob", 2), ("Eve", 1), day=day)
    for name in ("Ann", "Bob", "Cat", "Dan", "Eve"):
        rate_before(conn, run_id, name, date(2025, 5, 1), players=2)
    # Neither is Ann's two-player rating before the game: one is from the game's own day, one another format's.
    rate_before(conn, run_id, "Ann", day, players=2, rating=1900)
    rate_before(conn, run_id, "Ann", date(2025, 5, 15), players=3, rating=1900)
    expand_pairwise(conn, run_id)

    derive_winchance_form(conn=conn, run_id=run_id)

    # Rated equal before their game, Ann was expected half a win and took one. Cat and Dan's game is not
    # eligible, and the three-player game is another format's, where only Ann is rated. Form is Glicko-D's alone.
    want = {("glicko2_daneo", 2, name): s for name, s in (("Ann", 0.5), ("Bob", -0.5))}  # fmt: skip
    assert form_sums(conn, run_id) == pytest.approx(want)

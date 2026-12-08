"""What a run's win chances are computed from: each format's seat offsets, from its seat win rates, and for 3 and 4
players each model's per-place exponents (Lo and Bacon-Shone's fix for Plackett-Luce), fitted on the run's last two
years of rated games. The API turns these and the players' ratings into each player's chance of each place."""

from collections.abc import Callable, Sequence
from dataclasses import dataclass
from itertools import product
from typing import Any

import numpy as np
import numpy.typing as npt

from tta_ratings_engine.data.db import DictConnection, require_running

Floats = npt.NDArray[np.float64]

# The models the API predicts with: Glicko-D and its Season Reset variant. Recent form is Glicko-D's alone.
MODELS = ("glicko2_daneo", "glicko2_daneo_softer")
FORM_MODELS = ("glicko2_daneo",)
GLICKO_SCALE = 173.7178
FIT_YEARS = 2
HELD_OUT = 0.3
MIN_GAMES = 200
LOW, HIGH = 0.3, 2.5
TOLERANCE = 0.001
NEAR = 0.1
FORMS = ("plain", "winner_fixed", "free")
# 4 players fit all three exponents freely (Issue #492: fixes under-predicting the favourite).
FORMS_BY_PLAYERS = {3: FORMS, 4: FORMS}
FORM_HALF_LIFE_DAYS = 60.0
FORM_K_GRID = (2.0, 5.0, 10.0, 20.0, 40.0)
FORM_BETA_MAX = 1.5

# Probabilists' Gauss-Hermite: a rating's N(mean, RD²) averaged at three points. The API uses five; three fit the
# same exponents to within the tolerance and keep a run's fit to seconds.
_NODES, _WEIGHTS = np.polynomial.hermite_e.hermegauss(3)
_WEIGHTS = _WEIGHTS / _WEIGHTS.sum()


@dataclass
class Fit:
    """A format's chosen exponents, one per place but the last, and how the held-out games chose them."""

    form: str
    exponents: list[float]
    fit_games: int
    held_out_games: int
    loss_plain: float | None = None
    loss_free: float | None = None
    loss_winner_fixed: float | None = None


def seat_offsets(rates: Sequence[float | None]) -> list[float]:
    """Returns each seat's offset in Glicko-2 units: its log win rate less the seats' mean. All zero when a seat has
    no games or never won, so a format without data has no seat effect."""
    if any(r is None or r <= 0 for r in rates):
        return [0.0] * len(rates)
    logs = np.log(np.array(rates, dtype=float))
    return [float(x) for x in logs - logs.mean()]


def derive_winchance_seats(*, conn: DictConnection, run_id: int) -> None:
    """Records each format's seat offsets from the run's seat win rates in seat_tier_stats, so it runs after
    derive_analysis_counts. Raises RunNotRunning."""
    require_running(conn, run_id)
    rows = conn.execute(
        "SELECT player_count, seat, sum(win_shares) / sum(seats) AS rate FROM seat_tier_stats "
        "WHERE run_id = %s GROUP BY 1, 2",
        (run_id,),
    ).fetchall()
    rates = {(r["player_count"], r["seat"]): r["rate"] for r in rows}
    with conn.transaction():
        conn.execute("DELETE FROM winchance_seats WHERE run_id = %s", (run_id,))
        for n in (2, 3, 4):
            offsets = seat_offsets([rates.get((n, s)) for s in range(1, n + 1)])
            conn.execute(
                "INSERT INTO winchance_seats (run_id, player_count, seat_offsets) VALUES (%s, %s, %s)",
                (run_id, n, offsets),
            )


def fit_winchance_exponents(*, conn: DictConnection, run_id: int) -> None:
    """Fits and records each model's 3- and 4-player exponents from the run's ratings and seat offsets, so it runs
    after the models and derive_winchance_seats. Raises RunNotRunning."""
    require_running(conn, run_id)
    fits = []
    for model in MODELS:
        for n in (3, 4):
            row = conn.execute(
                "SELECT seat_offsets FROM winchance_seats WHERE run_id = %s AND player_count = %s",
                (run_id, n),
            ).fetchone()
            offsets = row["seat_offsets"] if row else [0.0] * n
            mu, phi, order = _rated_games(conn, run_id, model, n)
            fits.append((model, n, choose_exponents(mu, phi, order, offsets)))
    with conn.transaction():
        conn.execute("DELETE FROM winchance_exponents WHERE run_id = %s", (run_id,))
        for model, n, f in fits:
            conn.execute(
                "INSERT INTO winchance_exponents (run_id, model_type, player_count, form, exponents, fit_games, "
                "held_out_games, loss_plain, loss_free, loss_winner_fixed) "
                "VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
                (run_id, model, n, f.form, f.exponents, f.fit_games, f.held_out_games,
                 f.loss_plain, f.loss_free, f.loss_winner_fixed),
            )  # fmt: skip


def _rated_games(
    conn: DictConnection, run_id: int, model: str, n: int
) -> tuple[Floats, Floats, npt.NDArray[np.int_]]:
    """Returns the run's n-player rated games of the last FIT_YEARS, oldest first, as each seat's rating and RD
    before the game in Glicko-2 units and the seats in finishing order. A game with a tie, a seat missing or a
    player not yet rated in the format is left out."""
    rows = conn.execute(
        """
        WITH g AS (
            SELECT DISTINCT ON (match_id) match_id AS game_id, date FROM pairwise_matches
            WHERE run_id = %(run)s AND player_count = %(n)s AND glicko_eligible
              AND date > (SELECT max(date) FROM pairwise_matches WHERE run_id = %(run)s AND glicko_eligible)
                         - make_interval(years => %(years)s)
        )
        SELECT g.game_id, coalesce(s.starting_position + 1, s.seat) AS seat, s.place, rh.rating, rh.rd
        FROM g JOIN seats s USING (game_id)
        LEFT JOIN LATERAL (
            SELECT rating, rd FROM rating_history h
            WHERE h.run_id = %(run)s AND h.model_type = %(model)s AND h.player_count = %(n)s
              AND h.player_id = s.player_id AND h.period_date < g.date
            ORDER BY h.period_date DESC LIMIT 1
        ) rh ON true
        ORDER BY g.date, g.game_id
        """,
        {"run": run_id, "n": n, "model": model, "years": FIT_YEARS},
    ).fetchall()
    games: dict[int, list] = {}
    for r in rows:
        games.setdefault(r["game_id"], []).append(r)
    mu, phi, order = [], [], []
    everyone = list(range(1, n + 1))
    for seats in games.values():
        if (
            sorted(s["seat"] for s in seats) != everyone
            or sorted(s["place"] for s in seats) != everyone
        ):
            continue
        if any(s["rating"] is None for s in seats):
            continue
        by_seat = sorted(seats, key=lambda s: s["seat"])
        mu.append([(s["rating"] - 1500) / GLICKO_SCALE for s in by_seat])
        phi.append([s["rd"] / GLICKO_SCALE for s in by_seat])
        order.append([s["seat"] - 1 for s in sorted(seats, key=lambda s: s["place"])])
    return (
        np.array(mu, dtype=float).reshape(-1, n),
        np.array(phi, dtype=float).reshape(-1, n),
        np.array(order, dtype=int).reshape(-1, n),
    )


def choose_exponents(
    mu: Floats, phi: Floats, order: npt.NDArray[np.int_], offsets: Sequence[float]
) -> Fit:
    """Returns the exponents for games given as each seat's strength and RD in Glicko-2 units (games × seats, oldest
    first) and the seats in finishing order. Each of the format's forms (FORMS_BY_PLAYERS) is fitted on the oldest 70%
    and scored on the newest 30%; the best scoring, the simpler on a tie, is refitted on every game. Fewer than
    MIN_GAMES games keep the plain model."""
    games, n = mu.shape
    ones = [1.0] * (n - 1)
    if games < MIN_GAMES:
        return Fit("plain", ones, games, 0)
    ordered = _ordered_strengths(mu, phi, order, offsets)
    split = games - round(games * HELD_OUT)
    train, test = ordered[:, :split], ordered[:, split:]
    free_stages = {
        "plain": [],
        "winner_fixed": list(range(1, n - 1)),
        "free": list(range(n - 1)),
    }
    forms = FORMS_BY_PLAYERS[n]
    trained = {form: _fit(train, ones, free_stages[form], HIGH - LOW) for form in forms}
    losses = {form: _loss(test, trained[form]) for form in forms}
    best = min(forms, key=lambda form: losses[form])
    return Fit(
        best,
        [round(x, 3) for x in _fit(ordered, trained[best], free_stages[best], NEAR)],
        games,
        games - split,
        loss_plain=losses["plain"],
        loss_free=losses.get("free"),
        loss_winner_fixed=losses["winner_fixed"],
    )


def _ordered_strengths(
    mu: Floats, phi: Floats, order: npt.NDArray[np.int_], offsets: Sequence[float]
) -> Floats:
    """Returns each game's log strengths at every quadrature point, as places × games × points: place k holds the
    strength of the player who finished k-th."""
    n = mu.shape[1]
    z = np.array(list(product(_NODES, repeat=n)))
    strengths = (
        mu[:, None, :]
        + phi[:, None, :] * z[None, :, :]
        + np.asarray(offsets)[None, None, :]
    )
    ordered = np.take_along_axis(strengths, order[:, None, :], axis=2)
    return np.ascontiguousarray(ordered.transpose(2, 0, 1))


def _point_weights(n: int) -> Floats:
    """Returns the weight of each quadrature point for n players, in _ordered_strengths' order."""
    return np.array([np.prod(w) for w in product(_WEIGHTS, repeat=n)])


def _stage(ordered: Floats, k: int, lam: float) -> Floats:
    """Returns the log chance, at each game and point, that place k went to its player among those left, with the
    choice sharpened by lam."""
    x = [lam * ordered[j] for j in range(k, len(ordered))]
    top = np.maximum.reduce(x)
    stage: Floats = x[0] - top - np.log(sum(np.exp(xj - top) for xj in x))
    return stage


def _mean_loss(log_p: Floats, weights: Floats) -> float:
    """Returns the mean log loss per game of the finishing orders' log chances, averaged over the points."""
    return float(-np.log(np.exp(log_p) @ weights).mean())


def _loss(ordered: Floats, exponents: Sequence[float]) -> float:
    """Returns the mean log loss per game of the finishing orders, each place chosen among those left with its
    exponent."""
    log_p = np.sum([_stage(ordered, k, lam) for k, lam in enumerate(exponents)], axis=0)
    return _mean_loss(log_p, _point_weights(len(ordered)))


def _fit(
    ordered: Floats, start: Sequence[float], stages: Sequence[int], span: float
) -> list[float]:
    """Returns the exponents with the lowest loss, searching the given stages one at a time until none moves: each
    within span of where it starts, then within NEAR of where the last round left it."""
    lam = list(start)
    weights = _point_weights(len(ordered))
    terms = [_stage(ordered, k, v) for k, v in enumerate(lam)]
    for _ in range(10):
        before = list(lam)
        for k in stages:
            others = np.sum([t for j, t in enumerate(terms) if j != k], axis=0)

            def at(v: float, k: int = k, others: Floats = others) -> float:
                return _mean_loss(others + _stage(ordered, k, v), weights)

            lam[k] = _golden_section(
                at, max(LOW, lam[k] - span), min(HIGH, lam[k] + span)
            )
            terms[k] = _stage(ordered, k, lam[k])
        span = NEAR
        if (
            max((abs(a - b) for a, b in zip(lam, before, strict=True)), default=0)
            < TOLERANCE
        ):
            break
    return lam


def _golden_section(f: Callable[[float], float], lo: float, hi: float) -> float:
    """Returns where f, falling then rising on [lo, hi], is lowest, to within TOLERANCE."""
    ratio = (5**0.5 - 1) / 2
    a, b = hi - ratio * (hi - lo), lo + ratio * (hi - lo)
    fa, fb = f(a), f(b)
    while hi - lo > TOLERANCE:
        if fa < fb:
            hi, b, fb = b, a, fa
            a = hi - ratio * (hi - lo)
            fa = f(a)
        else:
            lo, a, fa = a, b, fb
            b = lo + ratio * (hi - lo)
            fb = f(b)
    return (lo + hi) / 2


def _glicko_expected(mu_a: float, phi_a: float, mu_b: float, phi_b: float) -> float:
    """Returns Glicko-2's expected score for player A against player B."""
    phi = float(np.hypot(max(phi_a, 0.0), max(phi_b, 0.0)))
    g = 1.0 / float(np.sqrt(1.0 + 3.0 * phi * phi / (np.pi**2)))
    return 1.0 / (1.0 + float(np.exp(-g * (mu_a - mu_b))))


def compute_player_forms(
    pairs: Sequence[tuple[object, int, int, int, float, float, float, float, float]],
    last_date: object,
    half_life_days: float = FORM_HALF_LIFE_DAYS,
) -> tuple[dict[int, tuple[float, float]], dict[tuple[int, int], tuple[float, float]]]:
    """Computes each player's 60-day exponentially decayed residual sum and weight at last_date,
    plus each participant's (form_sum, form_weight) right before each game_id.

    pairs rows: (date, game_id, player_a, player_b, outcome_a, mu_a, phi_a, mu_b, phi_b), ordered by (date, game_id).
    """
    state: dict[int, tuple[object, float, float]] = {}
    before_game: dict[tuple[int, int], tuple[float, float]] = {}

    def decayed(pid: int, at_date: object) -> tuple[float, float]:
        if pid not in state:
            return 0.0, 0.0
        prev_date, fsum, fw = state[pid]
        days = float((at_date - prev_date).days)  # type: ignore[operator]
        if days <= 0:
            return fsum, fw
        factor = 0.5 ** (days / half_life_days)
        return fsum * factor, fw * factor

    # Group pairs by game_id (preserving chronological order) so all pairs in a game see pre-game form.
    idx = 0
    total = len(pairs)
    while idx < total:
        gdate, gid = pairs[idx][0], pairs[idx][1]
        end = idx
        while end < total and pairs[end][1] == gid:
            end += 1
        deltas: dict[int, tuple[float, float]] = {}
        for row in pairs[idx:end]:
            _, _, pa, pb, out_a, mu_a, phi_a, mu_b, phi_b = row
            for pid in (pa, pb):
                if (gid, pid) not in before_game:
                    before_game[(gid, pid)] = decayed(pid, gdate)
            exp_a = _glicko_expected(mu_a, phi_a, mu_b, phi_b)
            res = out_a - exp_a
            da_s, da_w = deltas.get(pa, (0.0, 0.0))
            deltas[pa] = (da_s + res, da_w + 1.0)
            db_s, db_w = deltas.get(pb, (0.0, 0.0))
            deltas[pb] = (db_s - res, db_w + 1.0)
        for pid, (ds, dw) in deltas.items():
            cur_s, cur_w = before_game[(gid, pid)]
            state[pid] = (gdate, cur_s + ds, cur_w + dw)
        idx = end

    final: dict[int, tuple[float, float]] = {}
    for pid in state:
        fsum, fw = decayed(pid, last_date)
        if fw > 0:
            final[pid] = (fsum, fw)
    return final, before_game


def fit_form_params(
    mu: Floats,
    phi: Floats,
    order: npt.NDArray[np.int_],
    form_sums: Floats,
    form_weights: Floats,
    offsets: Sequence[float],
    exponents: Sequence[float],
) -> tuple[float, float]:
    """Fits (beta, k) on the oldest 70% of games and validates on the newest 30%; returns (0.0, 10.0) if
    form does not improve held-out log loss."""
    games, n = mu.shape
    if games < MIN_GAMES or not np.any(form_weights > 0):
        return 0.0, 10.0
    split = games - round(games * HELD_OUT)
    base_ordered = _ordered_strengths(mu, phi, order, offsets)
    form_ordered_sums = np.take_along_axis(form_sums, order, axis=1).T[:, :, None]
    form_ordered_weights = np.take_along_axis(form_weights, order, axis=1).T[:, :, None]
    weights = _point_weights(n)

    def eval_slice(sl: slice, beta: float, k: float) -> float:
        if beta == 0.0:
            return float(
                _mean_loss(
                    np.sum(
                        [
                            _stage(base_ordered[:, sl], j, lam)
                            for j, lam in enumerate(exponents)
                        ],
                        axis=0,
                    ),
                    weights,
                )
            )
        adj = beta * form_ordered_sums[:, sl] / (k + form_ordered_weights[:, sl])
        shifted = base_ordered[:, sl] + adj
        log_p = np.sum(
            [_stage(shifted, j, lam) for j, lam in enumerate(exponents)], axis=0
        )
        return float(_mean_loss(log_p, weights))

    base_test_loss = eval_slice(slice(split, games), 0.0, 10.0)
    best_test_loss = base_test_loss
    best_params = (0.0, 10.0)

    for k in FORM_K_GRID:

        def at_b(b: float, k_val: float = k) -> float:
            return eval_slice(slice(0, split), b, k_val)

        beta = _golden_section(at_b, 0.0, FORM_BETA_MAX)
        test_loss = eval_slice(slice(split, games), beta, k)
        if test_loss < best_test_loss:
            best_test_loss = test_loss
            best_params = (round(beta, 4), k)
    return best_params


@dataclass
class FormFacts:
    """What the form step reads for one model and format: its eligible pairs in date then game order, each with
    both players' last rating before the game's date (pair_rows); the seats of its games of the last FIT_YEARS,
    with the same ratings (seat_rows); the format's seat offsets and the model's place exponents."""

    pair_rows: list[dict[str, Any]]
    seat_rows: list[dict[str, Any]]
    offsets: list[float]
    exponents: list[float]


def _load_form_facts(
    conn: DictConnection, run_id: int, model: str, n: int
) -> FormFacts:
    """Reads what the form step reads for one model and n-player format (FormFacts)."""
    pair_rows = conn.execute(
        """
        SELECT pm.date, pm.match_id AS game_id, pm.player_a, pm.player_b, pm.outcome_a,
               ha.rating AS ra, ha.rd AS rda, hb.rating AS rb, hb.rd AS rdb
        FROM pairwise_matches pm
        LEFT JOIN LATERAL (
            SELECT rating, rd FROM rating_history h
            WHERE h.run_id = %(run)s AND h.model_type = %(model)s AND h.player_count = %(n)s
              AND h.player_id = pm.player_a AND h.period_date < pm.date
            ORDER BY h.period_date DESC LIMIT 1
        ) ha ON true
        LEFT JOIN LATERAL (
            SELECT rating, rd FROM rating_history h
            WHERE h.run_id = %(run)s AND h.model_type = %(model)s AND h.player_count = %(n)s
              AND h.player_id = pm.player_b AND h.period_date < pm.date
            ORDER BY h.period_date DESC LIMIT 1
        ) hb ON true
        WHERE pm.run_id = %(run)s AND pm.player_count = %(n)s AND pm.glicko_eligible
        ORDER BY pm.date, pm.match_id
        """,
        {"run": run_id, "n": n, "model": model},
    ).fetchall()
    seat_rows = conn.execute(
        """
        WITH g AS (
            SELECT DISTINCT ON (match_id) match_id AS game_id, date FROM pairwise_matches
            WHERE run_id = %(run)s AND player_count = %(n)s AND glicko_eligible
              AND date > (SELECT max(date) FROM pairwise_matches WHERE run_id = %(run)s AND glicko_eligible)
                         - make_interval(years => %(years)s)
        )
        SELECT g.game_id, s.player_id, coalesce(s.starting_position + 1, s.seat) AS seat, s.place, rh.rating, rh.rd
        FROM g JOIN seats s USING (game_id)
        LEFT JOIN LATERAL (
            SELECT rating, rd FROM rating_history h
            WHERE h.run_id = %(run)s AND h.model_type = %(model)s AND h.player_count = %(n)s
              AND h.player_id = s.player_id AND h.period_date < g.date
            ORDER BY h.period_date DESC LIMIT 1
        ) rh ON true
        ORDER BY g.date, g.game_id
        """,
        {"run": run_id, "n": n, "model": model, "years": FIT_YEARS},
    ).fetchall()
    seat_row = conn.execute(
        "SELECT seat_offsets FROM winchance_seats WHERE run_id = %s AND player_count = %s",
        (run_id, n),
    ).fetchone()
    exp_row = conn.execute(
        "SELECT exponents FROM winchance_exponents WHERE run_id = %s AND model_type = %s AND player_count = %s",
        (run_id, model, n),
    ).fetchone()
    return FormFacts(
        pair_rows,
        seat_rows,
        seat_row["seat_offsets"] if seat_row else [0.0] * n,
        exp_row["exponents"] if exp_row else [1.0] * (n - 1),
    )


def winchance_form(
    facts: FormFacts, n: int, last_date: object
) -> tuple[dict[int, tuple[float, float]], tuple[float, float]]:
    """Returns each player's (form_sum, form_weight) at last_date and the fitted (beta, k), for one model and
    n-player format, from the facts. Reads nothing else. A pair with a player not yet rated is left out."""
    pairs = [
        (
            r["date"],
            r["game_id"],
            r["player_a"],
            r["player_b"],
            float(r["outcome_a"]),
            (float(r["ra"]) - 1500.0) / GLICKO_SCALE,
            float(r["rda"]) / GLICKO_SCALE,
            (float(r["rb"]) - 1500.0) / GLICKO_SCALE,
            float(r["rdb"]) / GLICKO_SCALE,
        )
        for r in facts.pair_rows
        if r["ra"] is not None and r["rb"] is not None
    ]
    forms, before_game = compute_player_forms(pairs, last_date)
    mu, phi, order, fsums, fweights = _games_with_form(facts.seat_rows, n, before_game)
    params = fit_form_params(
        mu, phi, order, fsums, fweights, facts.offsets, facts.exponents
    )
    return forms, params


def derive_winchance_form(*, conn: DictConnection, run_id: int) -> None:
    """Computes and stores each player's 60-day recent form and fitted (beta, k) per format, for Glicko-D.
    Runs after fit_winchance_exponents. Raises RunNotRunning."""
    require_running(conn, run_id)
    last_row = conn.execute(
        "SELECT max(date) AS last_date FROM pairwise_matches WHERE run_id = %s AND glicko_eligible",
        (run_id,),
    ).fetchone()
    last_date = last_row["last_date"] if last_row else None
    if last_date is None:
        return

    param_rows: list[tuple[str, int, float, float]] = []
    player_rows: list[tuple[str, int, int, float, float]] = []

    for model in FORM_MODELS:
        for n in (2, 3, 4):
            forms, (beta, k) = winchance_form(
                _load_form_facts(conn, run_id, model, n), n, last_date
            )
            for pid, (fsum, fw) in forms.items():
                player_rows.append((model, n, pid, fsum, fw))
            param_rows.append((model, n, beta, k))

    with conn.transaction():
        conn.execute("DELETE FROM winchance_form_params WHERE run_id = %s", (run_id,))
        conn.execute("DELETE FROM player_winchance_form WHERE run_id = %s", (run_id,))
        for model, n, beta, k in param_rows:
            conn.execute(
                "INSERT INTO winchance_form_params (run_id, model_type, player_count, beta, k) VALUES (%s, %s, %s, %s, %s)",
                (run_id, model, n, beta, k),
            )
        if player_rows:
            with conn.cursor().copy(
                "COPY player_winchance_form (run_id, model_type, player_count, player_id, form_sum, form_weight) FROM STDIN"
            ) as copy:
                for model, n, pid, fsum, fw in player_rows:
                    copy.write_row((run_id, model, n, pid, fsum, fw))


def _games_with_form(
    rows: Sequence[dict[str, Any]],
    n: int,
    before_game: dict[tuple[int, int], tuple[float, float]],
) -> tuple[Floats, Floats, npt.NDArray[np.int_], Floats, Floats]:
    """Returns the n-player games in rows (a game's seats, each with its rating before the game), as _rated_games
    gives them, plus each seat's (form_sum, form_weight) before the game. A game with a tie, a seat missing or
    a seat unrated is left out."""
    games: dict[int, list] = {}
    for r in rows:
        games.setdefault(r["game_id"], []).append(r)
    mu, phi, order, fsums, fweights = [], [], [], [], []
    everyone = list(range(1, n + 1))
    for gid, seats in games.items():
        if (
            sorted(s["seat"] for s in seats) != everyone
            or sorted(s["place"] for s in seats) != everyone
            or any(s["rating"] is None for s in seats)
        ):
            continue
        by_seat = sorted(seats, key=lambda s: s["seat"])
        mu.append([(s["rating"] - 1500) / GLICKO_SCALE for s in by_seat])
        phi.append([s["rd"] / GLICKO_SCALE for s in by_seat])
        order.append([s["seat"] - 1 for s in sorted(seats, key=lambda s: s["place"])])
        fg = [before_game.get((gid, s["player_id"]), (0.0, 0.0)) for s in by_seat]
        fsums.append([x[0] for x in fg])
        fweights.append([x[1] for x in fg])
    return (
        np.array(mu, dtype=float).reshape(-1, n),
        np.array(phi, dtype=float).reshape(-1, n),
        np.array(order, dtype=int).reshape(-1, n),
        np.array(fsums, dtype=float).reshape(-1, n),
        np.array(fweights, dtype=float).reshape(-1, n),
    )

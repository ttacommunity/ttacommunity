"""What a run's win chances are computed from: each format's seat offsets, from its seat win rates, and for 3 and 4
players each model's per-place exponents (Lo and Bacon-Shone's fix for Plackett-Luce), fitted on the run's last two
years of rated games. The API turns these and the players' ratings into each player's chance of each place."""

from collections.abc import Callable, Sequence
from dataclasses import dataclass
from itertools import product

import numpy as np
import numpy.typing as npt

from tta_ratings_engine.data.db import DictConnection, require_running

Floats = npt.NDArray[np.float64]

# The models the API predicts with: Glicko-D, and its Season Reset variant for "weight recent form".
MODELS = ("glicko2_daneo", "glicko2_daneo_softer")
GLICKO_SCALE = 173.7178
FIT_YEARS = 2
HELD_OUT = 0.3
MIN_GAMES = 200
LOW, HIGH = 0.3, 2.5
TOLERANCE = 0.001
NEAR = 0.1
FORMS = ("plain", "winner_fixed", "free")
# 4 players keep the winner's exponent at 1: fitted freely, it made the favourite too sure on held-out games.
FORMS_BY_PLAYERS = {3: FORMS, 4: ("plain", "winner_fixed")}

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
    return x[0] - top - np.log(sum(np.exp(xj - top) for xj in x))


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
        if max((abs(a - b) for a, b in zip(lam, before)), default=0) < TOLERANCE:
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

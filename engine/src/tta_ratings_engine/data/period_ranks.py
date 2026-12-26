"""Each player's rank at every rating date of a run, among all players rated by then, whether or not they still play:
the rank a tournament's result is shown with."""

from collections import defaultdict
from collections.abc import Iterable
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running

# The rating the ranks go by: the site's own model, over all formats.
MODEL, ALL_FORMATS = "glicko2_daneo", 0


class PeriodRating(NamedTuple):
    """A player's conservative rating on a rating date they were rated on."""

    player: int
    name: str
    day: str
    c_rating: float


class PeriodRank(NamedTuple):
    """A player's rank on a rating date."""

    player: int
    day: str
    rank: int


def period_ranks(ratings: Iterable[PeriodRating]) -> list[PeriodRank]:
    """Returns every player's rank on each date (ISO, so in order as text) from their first rating on, by the rating
    they last had: best first, level ones by name."""
    by_day: defaultdict[str, list[PeriodRating]] = defaultdict(list)
    for r in ratings:
        by_day[r.day].append(r)
    latest: dict[int, PeriodRating] = {}
    out = []
    for day in sorted(by_day):
        latest.update((r.player, r) for r in by_day[day])
        board = sorted(latest.values(), key=lambda r: (-r.c_rating, r.name))
        out += [PeriodRank(r.player, day, place) for place, r in enumerate(board, 1)]
    return out


def derive_period_ranks(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's ranks by rating date, from its rating history, leaving out hidden players and the games of
    the month the run started in, as its monthly ratings do. Raises RunNotRunning."""
    with conn.transaction():
        require_running(conn, run_id)
        rows = conn.execute(
            "SELECT h.player_id, p.name, h.period_date::text AS day, h.c_rating "
            "FROM rating_history h JOIN players p USING (player_id) JOIN rating_runs r USING (run_id) "
            "WHERE h.run_id = %s AND h.model_type = %s AND h.player_count = %s "
            "AND h.period_date < date_trunc('month', r.started_at AT TIME ZONE 'UTC') "
            "AND h.player_id NOT IN (SELECT player_id FROM hidden_players)",
            (run_id, MODEL, ALL_FORMATS),
        ).fetchall()
        ratings = [
            PeriodRating(r["player_id"], r["name"], r["day"], r["c_rating"])
            for r in rows
        ]
        conn.execute("DELETE FROM player_period_ranks WHERE run_id = %s", (run_id,))
        with conn.cursor().copy(
            "COPY player_period_ranks (run_id, player_id, period_date, rank) FROM STDIN"
        ) as copy:
            for rank in period_ranks(ratings):
                copy.write_row((run_id, *rank))

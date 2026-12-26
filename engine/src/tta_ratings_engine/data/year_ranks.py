"""Each player's rank at the end of each year they were rated in, as the year's archive ranks them (the current year's
by the month's ratings), and their ranks that year and the year before among the players on both years' boards, so
players joining or leaving move nobody."""

from collections import defaultdict
from collections.abc import Iterable
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running


class YearEnd(NamedTuple):
    """A player's last conservative rating of a year."""

    player: int
    name: str
    year: int
    c_rating: float


class YearRank(NamedTuple):
    """A player's rank at a year's end, and, when they were on the year before's board too, their rank among the
    players on both boards: by the year before's ratings, then by this year's."""

    player: int
    year: int
    rank: int
    both_years_rank_before: int | None
    both_years_rank: int | None


def _ranked(board: Iterable[YearEnd]) -> dict[int, int]:
    """Returns each player's place on a board, best conservative rating first, level ones by name."""
    ordered = sorted(board, key=lambda e: (-e.c_rating, e.name))
    return {e.player: place for place, e in enumerate(ordered, 1)}


def year_ranks(ends: Iterable[YearEnd]) -> list[YearRank]:
    """Returns the ranks of one model and format's year ends, one a player each year."""
    boards: defaultdict[int, dict[int, YearEnd]] = defaultdict(dict)
    for e in ends:
        boards[e.year][e.player] = e
    out = []
    for year in sorted(boards):
        board, before = boards[year], boards.get(year - 1, {})
        both = board.keys() & before.keys()
        ranks = _ranked(board.values())
        ranks_before = _ranked(before[p] for p in both)
        ranks_now = _ranked(board[p] for p in both)
        out += [
            YearRank(p, year, rank, ranks_before.get(p), ranks_now.get(p))
            for p, rank in ranks.items()
        ]
    return out


def derive_year_ranks(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's year ranks in every model and format it rated, from its rating history, leaving out
    hidden players as the archive does. The year the run started in is ranked by the month's ratings, without the
    games played since. Raises RunNotRunning."""
    boards: defaultdict[tuple[str, int], list[YearEnd]] = defaultdict(list)
    with conn.transaction():
        require_running(conn, run_id)
        rows = conn.execute(
            "SELECT DISTINCT ON (h.model_type, h.player_count, h.player_id, year) h.model_type, h.player_count, "
            "h.player_id, p.name, extract(year FROM h.period_date)::int AS year, h.c_rating "
            "FROM rating_history h JOIN players p USING (player_id) JOIN rating_runs r USING (run_id) "
            "WHERE h.run_id = %s AND h.period_date < date_trunc('month', r.started_at AT TIME ZONE 'UTC') "
            "AND h.player_id NOT IN (SELECT player_id FROM hidden_players) "
            "ORDER BY h.model_type, h.player_count, h.player_id, year, h.period_date DESC",
            (run_id,),
        ).fetchall()
        for r in rows:
            boards[r["model_type"], r["player_count"]].append(
                YearEnd(r["player_id"], r["name"], r["year"], r["c_rating"])
            )
        conn.execute("DELETE FROM player_year_ranks WHERE run_id = %s", (run_id,))
        with conn.cursor().copy(
            "COPY player_year_ranks (run_id, model_type, player_count, player_id, year, rank, "
            "both_years_rank_before, both_years_rank) FROM STDIN"
        ) as copy:
            for (model, player_count), ends in boards.items():
                for rank in year_ranks(ends):
                    copy.write_row((run_id, model, player_count, *rank))

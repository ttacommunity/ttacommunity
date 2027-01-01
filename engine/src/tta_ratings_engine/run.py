"""Computes one whole rating run from the loaded matches: python -m tta_ratings_engine.run.

A run is created as 'running', filled step by step, then marked 'complete', or
'failed' if any step raises or the engine is stopped (SIGTERM). It is published
only with --make-current.
"""

import argparse
import functools
import logging
import multiprocessing
import os
import signal
import time
import tomllib
from collections.abc import Callable, Sequence
from concurrent.futures import FIRST_COMPLETED, ProcessPoolExecutor, wait
from datetime import UTC, datetime
from pathlib import Path
from types import FrameType

import psycopg
from psycopg import sql
from psycopg.types.json import Jsonb

from tta_ratings_engine.data.analysis_counts import derive_analysis_counts
from tta_ratings_engine.data.badges import derive_tournament_badges
from tta_ratings_engine.data.catalogue import derive_catalogue
from tta_ratings_engine.data.champions import derive_season_champions
from tta_ratings_engine.data.chip_counts import derive_chip_counts
from tta_ratings_engine.data.community import derive_community
from tta_ratings_engine.data.db import DictConnection, connect, one_row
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
from tta_ratings_engine.models.glicko2.calculator import MODELS, compute_glicko2_ratings
from tta_ratings_engine.progress import Heartbeat, Progress

FORMATS = [0, 2, 3, 4]
WALK_FORWARD_START = "2022-01"

# Seconds per step, by phase and format, from a full run on 2026-09 data. Only
# the ratios matter: the ETA scales them to this machine as the run goes.
# Retune from the phase summary a run logs at the end.
STEP_COST: dict[tuple[str, int | None], float] = {
    ("pairs", None): 18.2,
    ("tournaments", None): 2.5,
    ("titles", None): 0.1,
    ("models", 0): 9.3, ("models", 2): 2.0, ("models", 3): 5.6, ("models", 4): 4.0,
    ("calibration", 0): 8.1, ("calibration", 2): 1.2, ("calibration", 3): 3.9, ("calibration", 4): 2.9,
    ("walk-forward", 0): 5.9, ("walk-forward", 2): 0.8, ("walk-forward", 3): 3.4, ("walk-forward", 4): 2.2,
}  # fmt: skip

MODEL_TYPES = list(MODELS)

# Log takes one line of a run's log.
Log = Callable[[str], object]
# Task is a step after the pairs: its kind, its format and its model, None where it has none.
Task = tuple[str, int | None, str | None]


# A run's partition of each run table (the trigger on rating_runs adds them), as t, and the table, as parent.
RUN_PARTITIONS = (
    "SELECT c.relname AS t, i.inhparent::regclass::text AS parent "
    "FROM pg_class c JOIN pg_inherits i ON i.inhrelid = c.oid "
    "WHERE c.relispartition AND pg_get_expr(c.relpartbound, c.oid) = format('FOR VALUES IN (%%L)', %s::bigint)"
)

# What a completed run records about its input, for the site's header and footer.
RUN_STATS = ["games", "players", "pairs", "first_game", "last_game", "result_rows"]

# A tournaments-only run copies these from the current run, and recomputes the rest.
COPIED_TABLES = [
    "player_ratings",
    "rating_history",
    "rating_windows",
    "standard_calibration",
    "walk_forward_calibration",
    "winchance_exponents",
    "winchance_form_params",
    "player_winchance_form",
]
RECOMPUTED_TABLES = [
    "pairwise_matches", "player_titles", "player_peak_titles", "player_yearly_titles",
    "tournament_games", "tournament_standings", "tournament_boards", "tournament_season_records",
    "tournament_series", "tournament_legends", "tournament_achievements", "tournament_records",
    "community_event_points", "community_edition_points", "community_rankings", "catalogue_spans",
    "catalogue_players", "player_year_records", "player_year_ranks", "player_period_ranks", "tournament_season_champions", "tournament_derived_podiums", "tournament_teams", "points_tables", "team_tables", "chip_counts", "player_seat_stats", "seat_tier_stats", "run_format_counts", "winchance_seats",
]  # fmt: skip
# The tables a run reads, besides the games, and rating_runs.
INPUT_TABLES = [
    "rating_runs", "tournament_group_divisions", "tournament_official_placements",
    "tournament_season_corrections", "tournament_finish_dates", "tournament_career_honours",
    "settings", "seats", "tournament_cup_podiums", "tournament_podium_overrides",
    "player_title_overrides", "tournaments", "rulesets", "teams", "team_players", "team_rulings", "hidden_players", "group_members",
]  # fmt: skip


class NoMatches(Exception):
    """Raised when there are no matches to rate."""


class NoCurrentRun(Exception):
    """Raised when a tournaments-only run has no current run to copy."""


class MatchesChanged(Exception):
    """Raised when the matches changed since the run a tournaments-only run would copy."""


class UnknownRanking(Exception):
    """Raised when a run names a ranking that does not exist."""


class GamesUnplaced(Exception):
    """Raised when games are placed in no tournament, so no ranking would rate them."""


class SchemaOutOfDate(Exception):
    """Raised when a table the run writes is missing: the migrations are behind."""


def check_schema(conn: DictConnection) -> None:
    """Raises SchemaOutOfDate naming every input and run table, every RUN_STATS column, run_progress, the
    seasons' rated column and the games' player ids, that does not exist."""
    missing = [
        t
        for t in INPUT_TABLES + COPIED_TABLES + RECOMPUTED_TABLES
        if one_row(conn, "SELECT to_regclass(%s) AS t", (t,))["t"] is None
    ]
    if not missing:
        have = set(_columns(conn, "rating_runs"))
        missing = [f"rating_runs.{c}" for c in RUN_STATS if c not in have]
        if one_row(conn, "SELECT to_regclass('run_progress') AS t")["t"] is None:
            missing.append("run_progress")
        if "rated" not in _columns(conn, "tournaments", leave_out=()):
            missing.append("tournaments.rated")
        if "player_ids" not in _columns(conn, "game_lines", leave_out=()):
            missing.append("game_lines.player_ids")
    if missing:
        raise SchemaOutOfDate(
            f"missing {', '.join(missing)}: apply the ratings migrations first"
        )


def input_fingerprint(conn: DictConnection, ranking_id: int) -> str | None:
    """Returns an md5 of a run's input, or None with no matches.

    That is every match's content and placement in load order, the ranking's
    tournaments with their rated player counts and unrated seasons, the catalogue (tournaments, groups,
    seasons and stages), any recorded tournament facts, admin's podiums and titles, and whether
    CGE has finished each tournament (a finished World Championship's final is
    derived).
    """
    fingerprint: str | None = one_row(
        conn,
        """
        WITH m AS (
            SELECT md5(string_agg(
                (name, date, player_ids, scores, places, cultures, outcomes, game_points, glicko_eligible, group_id, state)::text,
                E'\\n' ORDER BY game_id)) AS md5
            FROM game_lines
        ), f AS (
            SELECT string_agg(r, E'\\n' ORDER BY r) AS facts FROM (
                SELECT 'd' || t::text AS r FROM tournament_group_divisions t
                UNION ALL SELECT 'p' || t::text FROM tournament_official_placements t
                UNION ALL SELECT 'c' || t::text FROM tournament_season_corrections t
                UNION ALL SELECT 'f' || t::text FROM tournament_finish_dates t
                UNION ALL SELECT 'h' || t::text FROM tournament_career_honours t
                UNION ALL SELECT 'r' || t::text FROM settings t
                UNION ALL SELECT 'u' || t::text FROM tournament_cup_podiums t
                UNION ALL SELECT 'o' || t::text FROM tournament_podium_overrides t
                UNION ALL SELECT 't' || t::text FROM player_title_overrides t
                UNION ALL SELECT 's' || cge_tournament || status FROM cge_tournaments
                UNION ALL SELECT 'k' || t.slug || t.rated_player_counts::text FROM ranking_series rt
                    JOIN series t USING (series_id) WHERE rt.ranking_id = %s
                UNION ALL SELECT 'n' || tournament_id FROM tournaments WHERE NOT rated
                UNION ALL SELECT 'g' || t::text FROM series t
                UNION ALL SELECT 'l' || (t.ruleset_id, t.podium, t.rank_by, t.tiebreak_2p, t.tiebreak_3p_plus,
                                         t.level_places)::text FROM rulesets t
                UNION ALL SELECT 'e' || t::text FROM tournaments t
                UNION ALL SELECT 'a' || t::text FROM stages t
                UNION ALL SELECT 'P' || t::text FROM stage_pools t
                UNION ALL SELECT 'G' || (t.group_id, t.stage_id, t.cge_group, t.cge_state)::text FROM groups t
                UNION ALL SELECT 'S' || (t.cge_tournament, t.series_id, t.cge_state)::text FROM cge_tournaments t
                UNION ALL SELECT 'b' || (m.match_id, r.tournament_id, r.number, r.kind, m.slot, m.result,
                                         m.third_place, a.player_id, b.player_id)::text
                    FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
                    JOIN blitz_entries ea ON ea.entry_id = m.entry_a JOIN members a ON a.member_id = ea.member_id
                    LEFT JOIN blitz_entries eb ON eb.entry_id = m.entry_b LEFT JOIN members b ON b.member_id = eb.member_id
                    WHERE r.kind = 'knockout'
            ) x
        )
        SELECT CASE WHEN f.facts IS NULL THEN m.md5 ELSE md5(m.md5 || md5(f.facts)) END
               AS fingerprint
        FROM m, f
        """,
        (ranking_id,),
    )["fingerprint"]
    return fingerprint


def eval_months(conn: DictConnection, run_id: int, player_count: int) -> int:
    """Returns how many months walk-forward will evaluate for a format."""
    fmt = "AND player_count = %(fmt)s" if player_count else ""
    months: int = one_row(
        conn,
        f"""
        SELECT count(DISTINCT to_char(date, 'YYYY-MM')) AS n FROM pairwise_matches
        WHERE run_id = %(run)s AND glicko_eligible
          AND to_char(date, 'YYYY-MM') >= %(start)s {fmt}
        """,
        {"run": run_id, "fmt": player_count, "start": WALK_FORWARD_START},
    )["n"]
    return months


def _label(fmt: int | None) -> str:
    return f"{fmt}p" if fmt else "all"


class Stopped(Exception):
    """Raised in a run when the engine is asked to stop, as Kubernetes does when its Job is deleted."""


def stop_on_sigterm() -> None:
    """Makes SIGTERM raise Stopped, so a stopped run is marked failed before the process ends. A second
    SIGTERM ends it at once."""

    def stop(signum: int, frame: FrameType | None) -> None:
        signal.signal(signal.SIGTERM, signal.SIG_DFL)
        raise Stopped("the engine was asked to stop")

    signal.signal(signal.SIGTERM, stop)


def run(
    conn: DictConnection,
    engine_version: str,
    *,
    formats: Sequence[int] = FORMATS,
    log: Log = print,
    make_current: bool = False,
    tournaments_only: bool = False,
    workers: int = 1,
    url: str | None = None,
    ranking: str = "community",
    clock: Callable[[], datetime] = lambda: datetime.now(UTC),
) -> int:
    """Computes a run of a ranking (its tournaments' games) and returns its run_id.

    The run records when it started, finished and was published from clock.

    With tournaments_only, it copies the current run's ratings and
    calibration and recomputes only tournament results and titles, for
    trying a change to those quickly. With workers > 1, the steps after the
    pairs run in that many processes, each connecting to url; the results
    are the same. Raises ValueError for workers without a url, and
    SchemaOutOfDate, UnknownRanking, GamesUnplaced (no game may go unrated
    unnoticed), NoMatches or NoCurrentRun before creating a run, or
    whatever failed the run (MatchesChanged if the matches differ from the
    copied run's).
    """
    if workers < 1 or (workers > 1 and not url):
        raise ValueError(
            "a parallel run needs one or more workers and the database url"
        )
    with conn.transaction():
        check_schema(conn)
        row = conn.execute(
            "SELECT ranking_id FROM rankings WHERE slug = %s", (ranking,)
        ).fetchone()
        if row is None:
            raise UnknownRanking(f"no ranking is called {ranking!r}")
        ranking_id = row["ranking_id"]
        unplaced = one_row(
            conn, "SELECT count(*) AS n FROM games WHERE group_id IS NULL"
        )["n"]
        if unplaced:
            raise GamesUnplaced(
                f"{unplaced} game{'s' if unplaced != 1 else ''} placed in no tournament: run the load job's classify"
            )
        fingerprint = input_fingerprint(conn, ranking_id)
        if fingerprint is None:
            raise NoMatches("no matches are loaded: nothing to rate")
        source: int | None = None
        if tournaments_only:
            row = conn.execute(
                "SELECT run_id FROM current_run WHERE ranking_id = %s", (ranking_id,)
            ).fetchone()
            if row is None:
                raise NoCurrentRun(
                    f"{ranking} has no current run to copy the ratings from"
                )
            source = row["run_id"]
        run_id: int = one_row(
            conn,
            "INSERT INTO rating_runs (engine_version, input_fingerprint, copied_from, ranking_id, started_at) "
            "VALUES (%s, %s, %s, %s, %s) RETURNING run_id",
            (engine_version, fingerprint, source, ranking_id, clock()),
        )["run_id"]
    if source is None:
        log(
            f"run {run_id}: {ranking}, engine {engine_version}, input {fingerprint}, formats {formats}"
            + (f", {workers} workers" if workers > 1 else "")
        )
    else:
        log(
            f"run {run_id}: engine {engine_version}, input {fingerprint}, tournaments only, ratings copied from run {source}"
        )

    log, close_progress = _progress_to_run(log, run_id, url)
    try:
        if source is None:
            _compute(conn, run_id, formats, log, workers, url)
        else:
            _recompute_tournaments(conn, run_id, source, log)
    except BaseException as e:
        close_progress(
            "stopped" if isinstance(e, Stopped) else f"failed: {type(e).__name__}"
        )
        conn.rollback()
        with conn.transaction():
            _record_rows(conn, run_id)
            _finish(conn, run_id, "failed", clock())
        log(f"run {run_id}: failed")
        raise

    _vacuum_run(conn, run_id)
    with conn.transaction():
        _record_stats(conn, run_id)
        _record_rows(conn, run_id)
        _finish(conn, run_id, "complete", clock())
        if make_current:
            _publish(conn, run_id, clock())
    close_progress(None)
    log(f"run {run_id}: complete" + (", and now current" if make_current else ""))
    _prewarm_current(conn, ranking, log)
    return run_id


def _progress_to_run(
    log: Log, run_id: int, url: str | None
) -> tuple[Log, Callable[[str | None], None]]:
    """Returns a log that also writes each progress line ("[done/total] ...") to run_progress, for admin to
    show, on its own connection, and a function that closes it, writing a last line first when given one.
    Without a url it is log unchanged. A failed write (a lock held over 2s, say) is logged once and the run
    goes on: the log still has every line.
    """
    if not url:
        return log, lambda last: None
    progress_conn = connect(url)
    progress_conn.execute("SET lock_timeout = '2s'")
    failed: list[psycopg.Error] = []

    def record(line: str) -> None:
        log(line)
        if line.startswith("["):
            write(line)

    def write(line: str) -> None:
        if failed:
            return
        try:
            progress_conn.execute(
                "INSERT INTO run_progress (run_id, line) VALUES (%s, %s) "
                "ON CONFLICT (run_id) DO UPDATE SET line = excluded.line, updated_at = now()",
                (run_id, line),
            )
        except psycopg.Error as e:
            failed.append(e)
            log(
                f"run {run_id}: progress is no longer recorded for admin ({type(e).__name__})"
            )

    def close(last: str | None) -> None:
        if last is not None:
            write(last)
        progress_conn.close()

    return record, close


def _compute(
    conn: DictConnection,
    run_id: int,
    formats: Sequence[int],
    log: Log,
    workers: int,
    url: str | None,
) -> None:
    """Expands the run's pairs, then runs the steps after them (_tasks).

    With one worker the steps run here, one after another; with more, in
    that many processes, each connecting to url.
    """
    progress = Progress(1, log=log)
    progress.working_on("pairs")
    with Heartbeat(progress):
        expand_pairwise(conn, run_id)
        derive_seat_stats(conn=conn, run_id=run_id)
        months = {fmt: eval_months(conn, run_id, fmt) for fmt in formats}
        tasks = _tasks(formats)
        progress.total = 1 + len(tasks) + 1  # tournaments and titles are reported apart
        progress.total_cost = (
            STEP_COST["pairs", None]
            + STEP_COST["tournaments", None]
            + STEP_COST["titles", None]
            + sum(
                len(MODELS) * (STEP_COST["models", f] + STEP_COST["calibration", f])
                + months[f] * STEP_COST["walk-forward", f]
                for f in formats
            )
        )
        progress.advance("pairs", STEP_COST["pairs", None], "pairs")
        if workers == 1:
            for task in tasks:
                progress.working_on(_step_label(*task))
                seconds = _timed_task(conn, run_id, *task)
                _report(progress, months, *task, seconds)
        else:
            _run_in_workers(progress, months, run_id, tasks, workers, url)
        # After the other steps: these read their ratings.
        derive_year_ranks(conn=conn, run_id=run_id)
        derive_period_ranks(conn=conn, run_id=run_id)
        derive_analysis_counts(conn=conn, run_id=run_id)
        derive_winchance_seats(conn=conn, run_id=run_id)
        fit_winchance_exponents(conn=conn, run_id=run_id)
        derive_winchance_form(conn=conn, run_id=run_id)
    progress.summary()


def _tasks(formats: Sequence[int]) -> list[Task]:
    """Returns the steps after the pairs as (kind, format, model), longest first.

    Each reads only the run's pairs and the loaded data, never another
    step's results, so they can run in any order.
    """
    tasks: list[Task] = [("walk-forward", fmt, None) for fmt in formats]
    tasks += [("calibration", fmt, name) for fmt in formats for name in MODEL_TYPES]
    tasks += [("models", fmt, name) for fmt in formats for name in MODEL_TYPES]
    return tasks + [("tournaments", None, None)]


def _timed_task(
    conn: DictConnection, run_id: int, kind: str, fmt: int | None, name: str | None
) -> float:
    """Runs one task from _tasks on conn and returns the seconds it took."""
    start = time.monotonic()
    if kind == "models" and fmt is not None and name is not None:
        engine, reset_mode = MODELS[name]
        compute_glicko2_ratings(
            engine=engine, reset_mode=reset_mode, player_count=fmt, run_id=run_id,
            conn=conn,
        )  # fmt: skip
    elif kind == "calibration" and fmt is not None and name is not None:
        run_standard_calibration_all(
            verbose=False, model_filter=[name], formats=[fmt], run_id=run_id,
            conn=conn,
        )  # fmt: skip
    elif kind == "walk-forward" and fmt is not None:
        run_walk_forward_evaluation(
            player_count=fmt, start_eval_month=WALK_FORWARD_START, verbose=False, run_id=run_id,
            conn=conn,
        )  # fmt: skip
    elif kind == "tournaments":
        derive_podiums(conn=conn, run_id=run_id)
        derive_edition_podiums(conn=conn, run_id=run_id)
        derive_tournaments(conn=conn, run_id=run_id)
        derive_community(conn=conn, run_id=run_id)
        derive_catalogue(conn=conn, run_id=run_id)
        derive_year_records(conn=conn, run_id=run_id)
        derive_season_champions(conn=conn, run_id=run_id)
        derive_teams(conn=conn, run_id=run_id)
        derive_points_tables(conn=conn, run_id=run_id)
        derive_team_tables(conn=conn, run_id=run_id)
        derive_chip_counts(conn=conn, run_id=run_id)
        derive_tournament_badges(conn=conn, run_id=run_id)
    else:
        raise ValueError(f"unknown engine task: {kind}")
    return time.monotonic() - start


def _run_task(
    url: str | None, run_id: int, kind: str, fmt: int | None, name: str | None
) -> float:
    """Runs one task from _tasks in a worker process, on its own connection to url.

    Returns the seconds it took.
    """
    with connect(url) as conn:
        return _timed_task(conn, run_id, kind, fmt, name)


def _run_in_workers(
    progress: Progress,
    months: dict[int, int],
    run_id: int,
    tasks: list[Task],
    workers: int,
    url: str | None,
) -> None:
    """Runs tasks in that many worker processes, reporting each as it finishes."""
    progress.working_on(f"{len(tasks)} steps in {workers} workers")
    # spawn, not fork: a forked child would share the parent's database socket.
    pool = ProcessPoolExecutor(workers, mp_context=multiprocessing.get_context("spawn"))
    try:
        pending = {pool.submit(_run_task, url, run_id, *t): t for t in tasks}
        while pending:
            done, _ = wait(pending, return_when=FIRST_COMPLETED)
            for future in done:
                kind, fmt, name = pending.pop(future)
                _report(progress, months, kind, fmt, name, future.result())
    except BaseException:
        _terminate_workers(pool)
        raise
    finally:
        pool.shutdown(cancel_futures=True)


def _terminate_workers(pool: ProcessPoolExecutor) -> None:
    """Ends the pool's worker processes now, so their database locks on the run go with them."""
    if hasattr(pool, "terminate_workers"):  # Python 3.14+
        pool.terminate_workers()
        return
    for process in list((pool._processes or {}).values()):
        process.terminate()
    for process in list((pool._processes or {}).values()):
        process.join(5)


def _step_label(kind: str, fmt: int | None, name: str | None) -> str:
    """Returns how progress names a task from _tasks."""
    if kind == "tournaments":
        return "tournaments"
    if kind == "walk-forward":
        return f"walk-forward {_label(fmt)}"
    label = name if kind == "models" else f"calibration {name}"
    return f"{label} {_label(fmt)}"


def _report(
    progress: Progress,
    months: dict[int, int],
    kind: str,
    fmt: int | None,
    name: str | None,
    seconds: float,
) -> None:
    """Advances progress for one finished task from _tasks that took seconds."""
    if kind == "tournaments":
        cost = STEP_COST["tournaments", None]
        progress.advance("tournaments", cost, "tournaments", seconds=seconds)
        progress.advance("titles", STEP_COST["titles", None], "titles", seconds=0.0)
    elif kind == "walk-forward" and fmt is not None:
        label = _step_label(kind, fmt, name)
        cost = months[fmt] * STEP_COST["walk-forward", fmt]
        progress.advance(label, cost, label, seconds=seconds)
    else:
        progress.advance(
            _step_label(kind, fmt, name),
            STEP_COST[kind, fmt],
            f"{kind} {_label(fmt)}",
            seconds=seconds,
        )


def _columns(
    conn: DictConnection, table: str, leave_out: Sequence[str] = ("run_id",)
) -> list[str]:
    return [
        r["column_name"]
        for r in conn.execute(
            "SELECT column_name FROM information_schema.columns "
            "WHERE table_schema = 'public' AND table_name = %s ORDER BY ordinal_position",
            (table,),
        ).fetchall()
        if r["column_name"] not in leave_out
    ]


def _pairs_md5(conn: DictConnection, run_id: int, columns: Sequence[str]) -> str | None:
    cols = ", ".join(columns)
    md5: str | None = one_row(
        conn,
        f"SELECT md5(string_agg(row({cols})::text, E'\\n' ORDER BY pairwise_id)) AS md5 "
        "FROM pairwise_matches WHERE run_id = %s",
        (run_id,),
    )["md5"]
    return md5


def _recompute_tournaments(
    conn: DictConnection, run_id: int, source: int, log: Log
) -> None:
    """Copies the source run's ratings and calibration into the run, then
    derives its tournament results and titles. The run's pairs must equal the
    source's, or the copied ratings would not be the matches' ratings.
    """
    progress = Progress(4, log=log)
    progress.working_on("pairs")
    expand_pairwise(conn, run_id)
    pair_columns = _columns(conn, "pairwise_matches", ("run_id", "pairwise_id"))
    if _pairs_md5(conn, run_id, pair_columns) != _pairs_md5(conn, source, pair_columns):
        raise MatchesChanged(f"the matches changed since run {source}: make a full run")
    derive_seat_stats(conn=conn, run_id=run_id)
    progress.advance("pairs", 1, "pairs")

    progress.working_on("copy")
    with conn.transaction():
        for table in COPIED_TABLES:
            cols = ", ".join(_columns(conn, table))
            conn.execute(
                f"INSERT INTO {table} (run_id, {cols}) SELECT %s, {cols} FROM {table} WHERE run_id = %s",
                (run_id, source),
            )
    derive_year_ranks(conn=conn, run_id=run_id)
    derive_period_ranks(conn=conn, run_id=run_id)
    progress.advance("copy", 1, "copy")

    progress.working_on("tournaments")
    derive_podiums(conn=conn, run_id=run_id)
    derive_edition_podiums(conn=conn, run_id=run_id)
    derive_tournaments(conn=conn, run_id=run_id)
    derive_community(conn=conn, run_id=run_id)
    derive_catalogue(conn=conn, run_id=run_id)
    derive_year_records(conn=conn, run_id=run_id)
    derive_season_champions(conn=conn, run_id=run_id)
    derive_teams(conn=conn, run_id=run_id)
    derive_points_tables(conn=conn, run_id=run_id)
    derive_team_tables(conn=conn, run_id=run_id)
    derive_chip_counts(conn=conn, run_id=run_id)
    derive_analysis_counts(conn=conn, run_id=run_id)
    derive_winchance_seats(conn=conn, run_id=run_id)
    progress.advance("tournaments", 1, "tournaments")
    progress.working_on("titles")
    derive_tournament_badges(conn=conn, run_id=run_id)
    progress.advance("titles", 1, "titles")
    progress.summary()


def _vacuum_run(conn: DictConnection, run_id: int) -> None:
    """Vacuums and analyses the run's partition of each run table, so player pages read its rows from their
    indexes alone, planned with fresh statistics, before the run can be published. Runs outside a transaction."""
    for r in conn.execute(RUN_PARTITIONS, (run_id,)).fetchall():
        conn.execute(sql.SQL("VACUUM (ANALYZE) {}").format(sql.Identifier(r["t"])))


def _prewarm_current(conn: DictConnection, ranking: str, log: Log) -> None:
    """Loads the ranking's current run's player pages into the database's memory, which a run's writes evict."""
    row = conn.execute(
        "SELECT run_id, prewarm_player_pages(run_id) AS blocks "
        "FROM current_run JOIN rankings USING (ranking_id) WHERE slug = %s",
        (ranking,),
    ).fetchone()
    if row:
        log(f"run {row['run_id']}'s player pages prewarmed: {row['blocks']} blocks")


def _record_stats(conn: DictConnection, run_id: int) -> None:
    """Records the run's games, players and pairs, and its first and last games' dates, from its pairs."""
    conn.execute(
        """
        UPDATE rating_runs SET (games, players, pairs, first_game, last_game) = (
            SELECT count(DISTINCT match_id), (
                SELECT count(*) FROM (
                    SELECT player_a FROM pairwise_matches WHERE run_id = %(run)s
                    UNION SELECT player_b FROM pairwise_matches WHERE run_id = %(run)s) n),
                count(*), min(date), max(date)
            FROM pairwise_matches WHERE run_id = %(run)s)
        WHERE run_id = %(run)s
        """,
        {"run": run_id},
    )


def _record_rows(conn: DictConnection, run_id: int) -> None:
    """Records the run's rows in each run table, their bytes, and what its partitions take on disk with their
    indexes, for admin's sizes."""
    sizes = {
        p["parent"]: one_row(
            conn,
            sql.SQL(
                "SELECT count(*) AS n, coalesce(sum(pg_column_size(t.*)), 0) AS b, "
                "pg_total_relation_size(%s::regclass) AS disk FROM {} t"
            ).format(sql.Identifier(p["t"])),
            (p["t"],),
        )
        for p in conn.execute(RUN_PARTITIONS, (run_id,)).fetchall()
    }
    conn.execute(
        "UPDATE rating_runs SET result_rows = %s, result_bytes = %s, disk_bytes = %s "
        "WHERE run_id = %s",
        (
            Jsonb({t: s["n"] for t, s in sizes.items()}),
            sum(s["b"] for s in sizes.values()),
            sum(s["disk"] for s in sizes.values()),
            run_id,
        ),
    )


def _finish(conn: DictConnection, run_id: int, status: str, at: datetime) -> None:
    conn.execute(
        "UPDATE rating_runs SET status = %s, finished_at = %s WHERE run_id = %s",
        (status, at, run_id),
    )


def _publish(conn: DictConnection, run_id: int, at: datetime) -> None:
    conn.execute(
        "INSERT INTO current_run (ranking_id, run_id) "
        "SELECT ranking_id, run_id FROM rating_runs WHERE run_id = %s "
        "ON CONFLICT (ranking_id) DO UPDATE SET run_id = excluded.run_id",
        (run_id,),
    )
    conn.execute(
        "UPDATE rating_runs SET published_at = %s WHERE run_id = %s", (at, run_id)
    )
    conn.execute("SELECT note_rating_list(%s, %s)", (run_id, at))


def engine_version() -> str:
    """Returns the engine's version from engine/pyproject.toml; a new version is a change that moves ratings."""
    with open(Path(__file__).parents[2] / "pyproject.toml", "rb") as f:
        version: str = tomllib.load(f)["project"]["version"]
    return version


def main(argv: Sequence[str] | None = None) -> None:
    """Runs the engine from the command line. Needs RATINGS_DATABASE_URL."""
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument(
        "--formats", nargs="+", type=int, choices=FORMATS, default=FORMATS,
        help="player counts to rate, 0 for all formats together (default: all)",
    )  # fmt: skip
    parser.add_argument(
        "--make-current", action="store_true",
        help="publish the run when it completes",
    )  # fmt: skip
    parser.add_argument(
        "--workers", type=int, default=1,
        help="processes for the steps after the pairs (default: 1, one after another)",
    )  # fmt: skip
    parser.add_argument(
        "--ranking", nargs="+", default=["community"],
        help="the rankings to rate, each its tournaments' games in a run of its own, in order (default: community)",
    )  # fmt: skip
    parser.add_argument(
        "--tournaments-only", action="store_true",
        help="copy the current run's ratings and recompute only tournament results and titles",
    )  # fmt: skip
    args = parser.parse_args(argv)
    stop_on_sigterm()
    log = functools.partial(print, flush=True)
    failed: list[str] = []
    for ranking in args.ranking:
        try:
            with connect() as conn:
                run(
                    conn,
                    engine_version(),
                    formats=args.formats,
                    log=log,
                    make_current=args.make_current,
                    tournaments_only=args.tournaments_only,
                    workers=args.workers,
                    url=os.environ.get("RATINGS_DATABASE_URL"),
                    ranking=ranking,
                )
        except Stopped:
            raise
        except Exception:
            logging.getLogger(__name__).exception("rating %s failed", ranking)
            failed.append(ranking)
    if len(args.ranking) > 1:
        # The later runs evicted the first ranking's pages, the most read.
        with connect() as conn:
            _prewarm_current(conn, args.ranking[0], log)
    if failed:
        raise SystemExit(f"not rated: {', '.join(failed)}")


if __name__ == "__main__":
    main()

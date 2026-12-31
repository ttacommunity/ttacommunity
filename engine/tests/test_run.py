import hashlib
import json
import multiprocessing
import os
import random
import signal
import sys
from datetime import UTC, date, datetime, timedelta
from decimal import Decimal
from importlib import metadata
from pathlib import Path
from types import SimpleNamespace

import psycopg
import pytest
from builders import golden_facts, golden_season, match_adder, results_series

from tta_ratings_engine import run as runner
from tta_ratings_engine.data.db import connect
from tta_ratings_engine.run import FORMATS, MODEL_TYPES, STEP_COST, main, run

KEPT = {"glicko2_daneo", "glicko2_daneo_softer", "glicko2_std"}
GOLDEN = Path(__file__).with_name("golden.json")
# The ratings: what the models compute from the rated pairs. The rest of a run is derived from the games.
RATINGS_TABLES = runner.COPIED_TABLES + ["pairwise_matches"]
DERIVED_TABLES = [t for t in runner.RECOMPUTED_TABLES if t not in RATINGS_TABLES]
STARTED = datetime(2026, 1, 1, 12, 0, tzinfo=UTC)
TOOK = timedelta(minutes=7, seconds=30)


def boom(**_):
    raise RuntimeError("boom")


def season(conn, add_match):
    """Loads the series a run scores and a short season of games in the rated series."""
    results_series(conn)
    for month in (11, 12):
        add_match(
            ("Ann", 10),
            ("Bob", 5),
            day=date(2021, month, 3),
            tournament="RL_s01 - Emperor",
        )
    for month in (1, 2):
        add_match(
            ("Ann", 10),
            ("Bob", 5),
            ("Cat", 1),
            day=date(2022, month, 3),
            tournament="Cup",
        )
        add_match(("Bob", 10), ("Cat", 5), day=date(2022, month, 9), tournament="Cup")


def count(conn, table, run_id):
    return conn.execute(
        f"SELECT count(*) AS n FROM {table} WHERE run_id = %s", (run_id,)
    ).fetchone()["n"]


def the_run(conn, run_id):
    return conn.execute(
        "SELECT * FROM rating_runs WHERE run_id = %s", (run_id,)
    ).fetchone()


def current(conn):
    row = conn.execute("SELECT run_id FROM current_run").fetchone()
    return row and row["run_id"]


def runs_made(conn):
    return conn.execute("SELECT count(*) AS n FROM rating_runs").fetchone()["n"]


def rows_of(conn, table, run_id):
    """Every row of a run in a table, without its run and pair ids, in a stable order."""
    rows = conn.execute(
        f"SELECT * FROM {table} WHERE run_id = %s", (run_id,)
    ).fetchall()
    ids = ("run_id", "pairwise_id")
    return sorted(str({k: v for k, v in r.items() if k not in ids}) for r in rows)


def run_tables(conn):
    return [
        r["t"]
        for r in conn.execute(
            "SELECT conrelid::regclass::text AS t FROM pg_constraint "
            "WHERE confrelid = 'rating_runs'::regclass AND contype = 'f' AND confdeltype = 'c' AND conparentid = 0"
        ).fetchall()
    ]


def progress_line(conn, run_id):
    row = conn.execute(
        "SELECT line FROM run_progress WHERE run_id = %s", (run_id,)
    ).fetchone()
    return row and row["line"]


def test_the_model_list_is_glicko_d_both_ways_and_standard_glicko2():
    assert set(MODEL_TYPES) == KEPT


def test_the_engine_version_is_the_one_in_pyproject():
    assert runner.engine_version() == metadata.version("tta-ratings-engine")


def test_every_step_has_a_cost_for_the_eta():
    for fmt in FORMATS:
        for phase in ("models", "calibration", "walk-forward"):
            assert STEP_COST[phase, fmt] > 0
    for phase in ("pairs", "tournaments", "titles"):
        assert STEP_COST[phase, None] > 0


def test_every_run_table_is_hashed_once():
    assert sorted(RATINGS_TABLES + DERIVED_TABLES) == sorted(
        runner.COPIED_TABLES + runner.RECOMPUTED_TABLES
    )


# ---- The runs most tests read, made once.


@pytest.fixture(scope="module")
def made(module_conn, module_db_url):
    """Four runs of the golden season on one database: a full run, published; the same in two worker processes;
    a tournaments-only run of the full one; and another, published, after a ruling is recorded. With each full
    run's log lines."""
    conn = module_conn
    results_series(conn)
    add = match_adder(conn)
    golden_season(add)
    golden_facts(conn, add)
    add(("Ann", -5), ("Zed", -5), day=date(2022, 5, 1), state="never_played")
    lines: dict[str, list[str]] = {"full": [], "parallel": []}
    # The first time asked is the start; every later one is TOOK after it.
    start = iter([STARTED])
    full = run(conn, "golden", log=lines["full"].append, make_current=True,
               clock=lambda: next(start, STARTED + TOOK))  # fmt: skip
    parallel = run(conn, "golden", log=lines["parallel"].append, workers=2, url=module_db_url)  # fmt: skip
    fast = run(conn, "v2", tournaments_only=True, log=lambda _: None)
    conn.execute(
        "INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, reason, "
        "source) SELECT 'royal_league', 1, 'Emperor', player_id, 1, NULL, 'r', 's' FROM players WHERE name = 'Bob'"
    )
    conn.commit()
    ruled = run(conn, "v3", tournaments_only=True, log=lambda _: None, make_current=True)  # fmt: skip
    return SimpleNamespace(full=full, parallel=parallel, fast=fast, ruled=ruled, lines=lines)  # fmt: skip


def test_a_run_writes_every_result_and_completes(module_conn, made):
    conn = module_conn

    done = the_run(conn, made.full)

    assert (done["status"], done["finished_at"] is not None) == ("complete", True)
    rated = conn.execute(
        "SELECT DISTINCT model_type, player_count FROM player_ratings WHERE run_id = %s",
        (made.full,),
    ).fetchall()
    assert {(r["model_type"], r["player_count"]) for r in rated} == {
        (m, f) for m in MODEL_TYPES for f in FORMATS
    }
    assert count(conn, "standard_calibration", made.full) == 3 * len(FORMATS)
    tables = runner.COPIED_TABLES + runner.RECOMPUTED_TABLES
    assert {t for t in tables if count(conn, t, made.full) == 0} == set()


def stable(value):
    """A value as text, floats to 9 significant digits so the machine's rounding cannot change it."""
    if isinstance(value, float | Decimal):
        return f"{float(value):.9g}"
    return str(value)


def results_hash(conn, run_id, tables):
    """A hash of every row a run computed in tables, table by table, in a stable order."""
    digest = hashlib.sha256()
    for table in sorted(tables):
        rows = conn.execute(
            f"SELECT * FROM {table} WHERE run_id = %s", (run_id,)
        ).fetchall()
        lines = sorted(
            "|".join(
                f"{k}={stable(v)}"
                for k, v in sorted(r.items())
                if k not in ("run_id", "pairwise_id")
            )
            for r in rows
        )
        digest.update(f"{table} {len(lines)}\n".encode())
        for line in lines:
            digest.update(f"{line}\n".encode())
    return digest.hexdigest()


def test_the_results_match_the_engine_versions_golden_hash(module_conn, made):
    version = runner.engine_version()
    got = {
        "ratings": results_hash(module_conn, made.full, RATINGS_TABLES),
        "derived": results_hash(module_conn, made.full, DERIVED_TABLES),
    }
    recorded = json.loads(GOLDEN.read_text()).get(version) or {}
    want = {part: recorded.get(part) for part in got}
    assert got == want, (
        f"engine {version}'s results hash to {json.dumps(got)}, not {json.dumps(want)}. If this change is meant "
        "to move results, bump the version in engine/pyproject.toml and add "
        f'"<new version>": {json.dumps(got)} to tests/golden.json. A version\'s hashes never change.'
    )


def test_a_run_records_the_version_it_was_given(module_conn, made):
    versions = [the_run(module_conn, r)["engine_version"] for r in (made.full, made.fast)]  # fmt: skip

    assert versions == ["golden", "v2"]


def test_a_run_records_how_long_it_took_by_its_clock(module_conn, made):
    done = the_run(module_conn, made.full)

    assert (done["started_at"], done["finished_at"] - done["started_at"]) == (STARTED, TOOK)  # fmt: skip


@pytest.mark.parametrize("kind", ["full", "parallel"])
def test_progress_counts_every_step_up_front(made, kind):
    progress = [line for line in made.lines[kind] if line.startswith("[")]

    # pairs, tournaments and titles, then for each format three models, three calibrations and a walk-forward
    assert progress[-1].startswith(f"[{3 + 7 * len(FORMATS)}/{3 + 7 * len(FORMATS)}] ")


def test_a_run_ends_with_the_time_each_phase_took(made):
    phases = [
        line.split(":")[0]
        for line in made.lines["full"]
        if " steps in " in line or " step in " in line
    ]

    formats = ("all", "2p", "3p", "4p")
    assert sorted(phases) == sorted(
        ["pairs", "tournaments", "titles"]
        + [f"{step} {f}" for step in ("models", "calibration", "walk-forward") for f in formats]
    )  # fmt: skip


def run_stats(conn, run_id):
    return conn.execute(
        "SELECT games, players, pairs, first_game::text, last_game::text FROM rating_runs WHERE run_id = %s",
        (run_id,),
    ).fetchone()


def test_a_run_records_the_games_players_and_dates_it_rated(module_conn, made):
    # 7 months of 5 rated games and one not eligible for ratings, whose pair is kept; the result series' own
    # games and the game never played are not rated.
    assert run_stats(module_conn, made.full) == {
        "games": 36,
        "players": 6,
        "pairs": 85,
        "first_game": "2021-10-02",
        "last_game": "2022-04-20",
    }


def test_a_tournaments_only_run_records_its_stats_too(module_conn, made):
    assert run_stats(module_conn, made.fast) == run_stats(module_conn, made.full)


def result_rows(conn, run_id):
    return conn.execute(
        "SELECT result_rows FROM rating_runs WHERE run_id = %s", (run_id,)
    ).fetchone()["result_rows"]


@pytest.mark.parametrize("kind", ["full", "fast"])
def test_a_run_records_the_rows_it_wrote_to_each_table(module_conn, made, kind):
    conn, run_id = module_conn, getattr(made, kind)

    got = result_rows(conn, run_id)

    assert got["pairwise_matches"] > 0
    assert {t: got.get(t, 0) for t in run_tables(conn)} == {
        t: count(conn, t, run_id) for t in run_tables(conn)
    }


def table_bytes(conn, table, run_id):
    """Returns the bytes of the run's rows in table, and what the run's partition of it takes on disk."""
    r = conn.execute(
        f"SELECT coalesce(sum(pg_column_size(t.*)), 0) AS b, pg_total_relation_size(%s::regclass) AS disk "
        f"FROM {table}_run{run_id} t",
        (f"{table}_run{run_id}",),
    ).fetchone()
    return r["b"], r["disk"]


@pytest.mark.parametrize("kind", ["full", "fast"])
def test_a_run_records_the_bytes_of_its_rows_and_what_it_takes_on_disk(module_conn, made, kind):  # fmt: skip
    conn, run_id = module_conn, getattr(made, kind)

    got = conn.execute(
        "SELECT result_bytes, disk_bytes FROM rating_runs WHERE run_id = %s", (run_id,)
    ).fetchone()

    sizes = [table_bytes(conn, t, run_id) for t in run_tables(conn)]
    assert got["result_bytes"] > 0
    assert got["result_bytes"] == sum(rows for rows, _ in sizes)
    assert got["disk_bytes"] == sum(disk for _, disk in sizes) > got["result_bytes"]


def manual_vacuums(conn, table):
    conn.execute("SELECT pg_stat_clear_snapshot()")
    row = conn.execute(
        "SELECT vacuum_count FROM pg_stat_user_tables WHERE relname = %s", (table,)
    ).fetchone()
    return row and row["vacuum_count"]


@pytest.mark.parametrize("kind", ["full", "fast"])
def test_a_run_vacuums_its_partition_of_every_run_table(module_conn, made, kind):
    conn, run_id = module_conn, getattr(made, kind)

    assert {t: manual_vacuums(conn, f"{t}_run{run_id}") for t in run_tables(conn)} == {
        t: 1 for t in run_tables(conn)
    }


def test_every_run_table_is_copied_or_recomputed(seeded):
    tables = {
        r["table_name"]
        for r in seeded.execute(
            "SELECT table_name FROM information_schema.columns "
            "WHERE table_schema = 'public' AND column_name = 'run_id'"
        ).fetchall()
    }
    assert tables == set(runner.COPIED_TABLES) | set(runner.RECOMPUTED_TABLES) | {
        "rating_runs",
        "current_run",
        "run_progress",
    }


def test_a_parallel_run_writes_what_a_sequential_run_writes(module_conn, made):
    conn = module_conn

    assert the_run(conn, made.parallel)["status"] == "complete"
    for table in runner.COPIED_TABLES + runner.RECOMPUTED_TABLES:
        assert rows_of(conn, table, made.parallel) == rows_of(conn, table, made.full), table  # fmt: skip
    assert count(conn, "walk_forward_calibration", made.parallel) > 0


def test_a_run_records_its_latest_progress_line_for_admin(module_conn, made):
    progress = [line for line in made.lines["parallel"] if line.startswith("[")]

    assert progress_line(module_conn, made.parallel) == progress[-1]


def test_a_tournaments_only_run_recomputes_every_table_as_a_full_run_does(module_conn, made):  # fmt: skip
    conn = module_conn

    differ = [
        t
        for t in runner.RECOMPUTED_TABLES
        if rows_of(conn, t, made.fast) != rows_of(conn, t, made.full)
    ]
    filled = [t for t in runner.RECOMPUTED_TABLES if count(conn, t, made.full) > 0]
    assert differ == []
    assert len(filled) > len(runner.RECOMPUTED_TABLES) // 2


def test_a_tournaments_only_run_copies_the_ratings_and_recomputes_tournaments(module_conn, made):  # fmt: skip
    conn = module_conn

    ruled = the_run(conn, made.ruled)

    assert (ruled["status"], ruled["copied_from"]) == ("complete", made.full)
    assert current(conn) == made.ruled
    for table in runner.COPIED_TABLES + ["pairwise_matches"]:
        assert rows_of(conn, table, made.ruled) == rows_of(conn, table, made.full), table  # fmt: skip
    champions = conn.execute(
        "SELECT name FROM tournament_boards JOIN players USING (player_id) "
        "WHERE run_id = %s AND series = 'royal_league' AND gold > 0",
        (made.ruled,),
    ).fetchall()
    assert [r["name"] for r in champions] == [
        "Bob"
    ]  # the recorded place replaces the derived one


def seat_tiers(conn, run_id):
    return conn.execute(
        "SELECT tier, player_count, seat, place, seats, outright_wins, draws, win_shares "
        "FROM seat_tier_stats WHERE run_id = %s ORDER BY 1, 2, 3, 4",
        (run_id,),
    ).fetchall()


# Not the runs the bytes and vacuum tests read: counting again leaves dead rows in the run's partition.
@pytest.mark.parametrize("kind", ["parallel", "ruled"])
def test_a_run_tiers_its_seats_by_its_finished_ratings(module_conn, made, kind):
    conn, run_id = module_conn, getattr(made, kind)
    got = seat_tiers(conn, run_id)

    conn.execute("DELETE FROM seat_tier_stats WHERE run_id = %s", (run_id,))
    conn.execute("SELECT derive_seat_tier_stats(%s)", (run_id,))
    counted_again = seat_tiers(conn, run_id)

    assert {r["tier"] for r in got} - {"advanced"}, "every game in the default tier"
    assert got == counted_again


# ---- A run that fails part-way, made once.


@pytest.fixture(scope="module")
def failed(module_database):
    """A run whose titles step failed, on its own database, with the error it raised."""
    url = module_database()
    conn = connect(url)
    season(conn, match_adder(conn))
    with pytest.MonkeyPatch.context() as patch:
        patch.setattr(runner, "derive_tournament_badges", boom)
        with pytest.raises(RuntimeError) as raised:
            run(conn, "v-test", formats=[2], log=lambda _: None, make_current=True, url=url)  # fmt: skip
    run_id = conn.execute("SELECT run_id FROM rating_runs").fetchone()["run_id"]
    yield SimpleNamespace(conn=conn, url=url, run_id=run_id, error=raised.value)
    conn.close()


def test_a_failure_marks_the_run_failed_and_is_raised(failed):
    marked = the_run(failed.conn, failed.run_id)

    assert str(failed.error) == "boom"
    assert (marked["status"], marked["finished_at"] is not None) == ("failed", True)
    assert current(failed.conn) is None


def test_a_failed_run_keeps_the_steps_it_finished(failed):
    with connect(failed.url) as other:
        assert count(other, "pairwise_matches", failed.run_id) == 10
        assert count(other, "player_ratings", failed.run_id) > 0


def test_a_failed_run_tells_admin_what_failed(failed):
    assert progress_line(failed.conn, failed.run_id) == "failed: RuntimeError"


def test_a_failed_run_records_the_rows_it_left(failed):
    conn = failed.conn

    got = result_rows(conn, failed.run_id)

    assert {t: got.get(t, 0) for t in run_tables(conn)} == {
        t: count(conn, t, failed.run_id) for t in run_tables(conn)
    }


# ---- What is refused before a run starts, on one database with a season loaded and no run.


@pytest.fixture(scope="module")
def seeded(module_database):
    conn = connect(module_database())
    season(conn, match_adder(conn))
    yield conn
    conn.close()


@pytest.mark.parametrize(
    ("change", "asked", "error", "match"),
    [
        pytest.param("DELETE FROM games", {}, runner.NoMatches, "no matches", id="no games"),
        pytest.param("DROP TABLE player_titles CASCADE", {}, runner.SchemaOutOfDate, "player_titles",
                     id="missing player_titles"),
        pytest.param("DROP TABLE tournament_group_divisions CASCADE", {}, runner.SchemaOutOfDate,
                     "tournament_group_divisions", id="missing tournament_group_divisions"),
        pytest.param("DROP TABLE tournament_series CASCADE", {}, runner.SchemaOutOfDate, "tournament_series",
                     id="missing tournament_series"),
        pytest.param("ALTER TABLE rating_runs DROP COLUMN games", {}, runner.SchemaOutOfDate, "rating_runs.games",
                     id="missing run stats"),
        pytest.param("UPDATE games SET group_id = NULL WHERE game_id = (SELECT max(game_id) FROM games)", {},
                     runner.GamesUnplaced, "1 game", id="a game placed nowhere"),
        pytest.param(None, {"ranking": "snail"}, runner.UnknownRanking, "snail", id="unknown ranking"),
        pytest.param(None, {"tournaments_only": True}, runner.NoCurrentRun, "no current run",
                     id="tournaments only, with no current run"),
        pytest.param(None, {"workers": 2}, ValueError, "url", id="workers without the database url"),
    ],
)  # fmt: skip
def test_a_run_is_refused_before_it_starts(seeded, change, asked, error, match):
    # A refused run writes nothing, so the case's change is undone with the transaction around it.
    with seeded.transaction():
        if change:
            seeded.execute(change)

        with pytest.raises(error, match=match):
            run(seeded, "v-test", formats=[2], log=lambda _: None, **asked)

        made = runs_made(seeded)
        raise psycopg.Rollback
    assert made == 0


# ---- The input fingerprint, which needs no run.


FACTS = [
    (
        "INSERT INTO tournament_group_divisions (series, season, division, player_id, source) "
        "SELECT 'international', 3, 'Grandmaster', player_id, 'sheet' FROM players WHERE name = 'Ann'"
    ),
    (
        "INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, "
        "reason, source) SELECT 'royal_league', 1, 'Emperor', player_id, 1, NULL, 'r', 's' FROM players "
        "WHERE name = 'Ann'"
    ),
    ("INSERT INTO tournament_season_corrections VALUES ('intermezzo', 8, 7, 'r', 's')"),
    "INSERT INTO tournament_finish_dates VALUES ('intermezzo', 8, '2020-08-31', 's')",
    (
        "INSERT INTO tournament_career_honours (series, player_id, gold, silver, bronze, points, source) "
        "SELECT 'q_and_d', player_id, 1, 0, 0, NULL, 's' FROM players WHERE name = 'Ann'"
    ),
    "INSERT INTO settings (series_id, timeout_penalty) SELECT series_id, -1 FROM series WHERE slug = 'rated'",
    (
        "INSERT INTO tournament_cup_podiums (cup, season, final, place, player_id, source, finished) "
        "SELECT 'wimbledon', '2024', '', 1, player_id, 's', '2025-02-24' FROM players WHERE name = 'Ann'"
    ),
    (
        "INSERT INTO tournament_podium_overrides (tournament, season, place, player_id) "
        "SELECT 'worlds', '2025', 1, player_id FROM players WHERE name = 'Ann'"
    ),
    "INSERT INTO cge_tournaments (cge_tournament, name, status) VALUES (5204, 'World Championship 2025', 'finished')",
    "INSERT INTO player_title_overrides (player_id, title, reason) SELECT player_id, 'GM', 'r' FROM players WHERE name = 'Ann'",
    "UPDATE tournaments SET rated = false",
    "UPDATE series SET rated_player_counts = '{2,3}'",
]

INPUTS = [
    *FACTS,
    (
        "INSERT INTO ranking_series (ranking_id, series_id) "
        "SELECT community_ranking(), series_id FROM series WHERE slug = 'other'"
    ),
    "UPDATE games SET state = 'never_played' WHERE game_id = (SELECT max(game_id) FROM games)",
    "UPDATE seats SET culture = culture + 1 WHERE game_id = (SELECT min(game_id) FROM games)",
    "UPDATE series SET ruleset_id = (SELECT min(ruleset_id) FROM rulesets) WHERE slug = 'other'",
    "UPDATE tournaments SET ruleset_id = (SELECT min(ruleset_id) FROM rulesets)",
    "UPDATE rulesets SET level_places = 'shared'",
    "INSERT INTO series (slug, name, kind, is_group) VALUES ('slams', 'Slams', 'series', true)",
    "UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = 'slams') WHERE slug = 'other'",
    "INSERT INTO tournaments (series_id, label) SELECT series_id, 'moved' FROM series WHERE slug = 'other'",
    (
        "UPDATE stages SET tournament_id = (SELECT max(tournament_id) FROM tournaments) "
        "WHERE stage_id = (SELECT min(stage_id) FROM stages)"
    ),
    "UPDATE tournaments SET label = 'relabelled' WHERE label = 'moved'",
    (
        "INSERT INTO stage_pools (stage_id, first_part, second_part, skip_points, first_places, places, timeouts) "
        "SELECT min(stage_id), 'A', 'B', 39, 720, 294, 3 FROM stages"
    ),
    "UPDATE stage_pools SET skip_more = 1",
    "UPDATE groups SET cge_group = 9_000_001 WHERE group_id = (SELECT min(group_id) FROM groups)",
    (
        "WITH e AS (INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) "
        "SELECT max(tournament_id), 1, 2 FROM tournaments RETURNING tournament_id), "
        "mm AS (INSERT INTO members (player_id, tta_name) SELECT player_id, name FROM players "
        "WHERE name IN ('Eve', 'Fay') RETURNING member_id), "
        "en AS (INSERT INTO blitz_entries (tournament_id, member_id) SELECT e.tournament_id, mm.member_id FROM e, mm "
        "RETURNING entry_id, tournament_id), "
        "r AS (INSERT INTO blitz_rounds (tournament_id, number, kind, seed) "
        "SELECT DISTINCT tournament_id, 1, 'knockout', 1 FROM en RETURNING round_id) "
        "INSERT INTO blitz_matches (round_id, entry_a, entry_b, slot, seed_a, seed_b, result, decided_at) "
        "SELECT r.round_id, min(en.entry_id), max(en.entry_id), 0, 1, 2, 'a', now() FROM r, en GROUP BY r.round_id"
    ),
    "UPDATE blitz_matches SET result = 'b'",
    "UPDATE members SET player_id = NULL WHERE tta_name = 'Eve'",
]


def test_every_kind_of_input_changes_the_fingerprint(conn, add_match):
    season(conn, add_match)
    add_match(("Eve", 10), ("Fay", 5), placed="other")
    ranking = conn.execute("SELECT community_ranking() AS id").fetchone()["id"]
    before = runner.input_fingerprint(conn, ranking)
    assert runner.input_fingerprint(conn, ranking) == before, "the same input"

    unnoticed = []
    for change in INPUTS:
        conn.execute(change)
        after = runner.input_fingerprint(conn, ranking)
        if after == before:
            unnoticed.append(change)
        before = after

    assert unnoticed == []


# ---- Tests that change the data or end a run, each on its own database.


def prewarmed(lines):
    return [line for line in lines if "player pages prewarmed" in line]


def test_a_run_is_current_only_when_asked_and_then_prewarms_its_pages(conn, add_match):
    season(conn, add_match)
    first, second = [], []

    run(conn, "v1", formats=[2], log=first.append)
    unpublished = current(conn)
    published = run(conn, "v1", formats=[2], log=second.append, make_current=True)

    assert (unpublished, prewarmed(first)) == (None, [])  # nothing is current yet
    assert current(conn) == published
    assert the_run(conn, published)["published_at"] is not None
    [line] = prewarmed(second)
    assert line.startswith(f"run {published}'s player pages prewarmed: ")
    assert int(line.split(": ")[1].split()[0]) > 0


def test_the_command_runs_what_it_is_asked_at_the_version_in_pyproject(monkeypatch, db_url, conn, add_match):  # fmt: skip
    season(conn, add_match)
    monkeypatch.setenv("RATINGS_DATABASE_URL", db_url)
    monkeypatch.setenv("ENGINE_VERSION", "set-by-hand")
    lines = []
    monkeypatch.setattr(
        "builtins.print", lambda *a, **_: lines.append(" ".join(map(str, a)))
    )

    main(["--formats", "2", "--workers", "2", "--make-current"])

    done = the_run(conn, current(conn))
    assert (done["status"], done["engine_version"]) == ("complete", metadata.version("tta-ratings-engine"))  # fmt: skip
    formats = conn.execute(
        "SELECT DISTINCT player_count FROM player_ratings WHERE run_id = %s", (done["run_id"],)
    ).fetchall()  # fmt: skip
    assert [r["player_count"] for r in formats] == [2]
    assert any("2 workers" in line for line in lines)


def rated_by(conn):
    """Returns each run's ranking and status, in the order the runs were made."""
    return [
        (r["slug"], r["status"])
        for r in conn.execute(
            "SELECT k.slug, r.status FROM rating_runs r JOIN rankings k USING (ranking_id) ORDER BY r.run_id"
        )
    ]


def test_the_command_rates_several_rankings_in_order(monkeypatch, db_url, conn, add_match):  # fmt: skip
    season(conn, add_match)
    run(conn, "v1", formats=[2], log=lambda _: None, make_current=True)
    monkeypatch.setenv("RATINGS_DATABASE_URL", db_url)
    lines = []
    monkeypatch.setattr("builtins.print", lambda *a, **_: lines.append(str(a[0])))

    main(["--formats", "2", "--ranking", "community", "superblitz"])

    assert rated_by(conn)[1:] == [("community", "complete"), ("superblitz", "complete")]
    # The first ranking's current run, the one most read, is what the database holds in memory at the end.
    assert lines[-1].startswith(f"run {current(conn)}'s player pages prewarmed: ")


def test_the_command_rates_the_next_ranking_when_one_fails(monkeypatch, db_url, conn, add_match):  # fmt: skip
    season(conn, add_match)
    monkeypatch.setenv("RATINGS_DATABASE_URL", db_url)

    with pytest.raises(SystemExit, match="snails"):
        main(["--formats", "2", "--ranking", "snails", "community"])

    assert rated_by(conn) == [("community", "complete")]


def test_a_stopped_command_starts_no_other_ranking(monkeypatch, db_url, conn, add_match):  # fmt: skip
    season(conn, add_match)
    monkeypatch.setenv("RATINGS_DATABASE_URL", db_url)

    def stopped(*_, **__):
        raise runner.Stopped

    monkeypatch.setattr(runner, "_compute", stopped)

    with pytest.raises(runner.Stopped):
        main(["--formats", "2", "--ranking", "community", "superblitz"])

    assert rated_by(conn) == [("community", "failed")]


def test_a_tournaments_only_run_refuses_changed_matches(conn, add_match):
    season(conn, add_match)
    full = run(conn, "v1", formats=[2], log=lambda _: None, make_current=True)
    add_match(("Ann", 10), ("Cat", 5), day=date(2022, 3, 1), tournament="Cup")

    with pytest.raises(runner.MatchesChanged):
        run(conn, "v2", tournaments_only=True, log=lambda _: None, make_current=True)

    failed = conn.execute(
        "SELECT run_id, status FROM rating_runs WHERE run_id > %s", (full,)
    ).fetchall()
    assert [r["status"] for r in failed] == ["failed"]
    assert count(conn, "player_ratings", failed[0]["run_id"]) == 0
    assert current(conn) == full


def test_a_failed_task_fails_a_parallel_run(conn, db_url, add_match, monkeypatch):
    season(conn, add_match)
    real = runner._tasks
    monkeypatch.setattr(
        runner, "_tasks", lambda formats: real(formats) + [("no-such-task", 2, None)]
    )

    with pytest.raises(ValueError, match="no-such-task"):
        run(conn, "v-test", formats=[2], log=lambda _: None, workers=2, url=db_url)

    assert (
        conn.execute("SELECT status FROM rating_runs").fetchone()["status"] == "failed"
    )


@pytest.mark.skipif(
    sys.platform == "win32",
    reason="Windows ends a process on SIGTERM; the engine runs on Linux",
)
def test_a_stopped_run_is_marked_failed_and_says_so(conn, db_url, add_match):
    season(conn, add_match)
    previous = signal.getsignal(signal.SIGTERM)
    runner.stop_on_sigterm()

    def stop_after_a_task(line):
        if (
            line.startswith("[")
            and not line.startswith("[0/")
            and not line.startswith("[1/")
        ):
            os.kill(os.getpid(), signal.SIGTERM)

    try:
        with pytest.raises(runner.Stopped):
            run(
                conn,
                "v-test",
                formats=[2],
                log=stop_after_a_task,
                workers=2,
                url=db_url,
            )
    finally:
        signal.signal(signal.SIGTERM, previous)

    run_id = conn.execute("SELECT run_id FROM rating_runs").fetchone()["run_id"]
    assert the_run(conn, run_id)["status"] == "failed"
    assert progress_line(conn, run_id) == "stopped"
    assert multiprocessing.active_children() == []


def add_ranking(conn, slug, *tournaments):
    """Adds ranking slug holding test tournaments already made by add_match."""
    rid = conn.execute(
        "INSERT INTO rankings (slug, name) VALUES (%s, %s) RETURNING ranking_id",
        (slug, slug),
    ).fetchone()["ranking_id"]
    for t in tournaments:
        conn.execute(
            "INSERT INTO ranking_series (ranking_id, series_id) "
            "SELECT %s, series_id FROM series WHERE slug = %s",
            (rid, t),
        )
    conn.commit()


def test_a_run_rates_the_ranking_it_names_and_publishes_it_alone(conn, add_match):
    season(conn, add_match)
    community = run(conn, "v1", formats=[2], log=lambda _: None, make_current=True)
    for month in (3, 4):
        add_match(("Eve", 10), ("Fay", 5), day=date(2022, month, 1), placed="blitz_cup")
    add_ranking(conn, "blitz", "blitz_cup")

    blitz = run(
        conn, "v1", formats=[2], log=lambda _: None, make_current=True, ranking="blitz"
    )

    players = conn.execute(
        "SELECT DISTINCT name AS player FROM player_ratings JOIN players USING (player_id) WHERE run_id = %s ORDER BY 1",
        (blitz,),
    ).fetchall()
    assert [p["player"] for p in players] == ["Eve", "Fay"]
    currents = conn.execute(
        "SELECT k.slug, c.run_id FROM current_run c JOIN rankings k USING (ranking_id) ORDER BY 1"
    ).fetchall()
    assert [(c["slug"], c["run_id"]) for c in currents] == [
        ("blitz", blitz),
        ("community", community),
    ]


def league(add_match, seed, players, months, games):
    """Loads a synthetic two-player league and returns each player's true strength.

    Strengths are spread evenly from 1200 to 1900; each month every player plays `games` games
    against random opponents, won with the Elo probability of the strength gap.
    """
    rng = random.Random(seed)
    names = [f"Sweep{i:02d}" for i in range(players)]
    strength = {n: 1200 + 700 * i / (players - 1) for i, n in enumerate(names)}
    for month in range(months):
        day = date(2022 + month // 12, month % 12 + 1, 10)
        for _ in range(players * games // 2):
            a, b = rng.sample(names, 2)
            a_wins = rng.random() < 1 / (1 + 10 ** ((strength[b] - strength[a]) / 400))
            winner, loser = (a, b) if a_wins else (b, a)
            add_match((winner, 10), (loser, 5), day=day)
    return strength


def rank_correlation(xs, ys):
    """Returns Spearman's rank correlation of two equal-length lists without ties."""
    rx = {v: r for r, v in enumerate(sorted(xs))}
    ry = {v: r for r, v in enumerate(sorted(ys))}
    a = [rx[x] for x in xs]
    b = [ry[y] for y in ys]
    n = len(a)
    return 1 - 6 * sum((p - q) ** 2 for p, q in zip(a, b, strict=True)) / (
        n * (n * n - 1)
    )


@pytest.mark.slow
@pytest.mark.parametrize("seed", [1, 2, 3])
@pytest.mark.parametrize(
    ("months", "games", "min_correlation", "max_rd"),
    [
        pytest.param(6, 4, 0.8, 160, id="6-months-4-games"),
        pytest.param(18, 8, 0.95, 80, id="18-months-8-games"),
    ],
)
def test_ratings_converge_on_true_strength(
    conn, add_match, seed, months, games, min_correlation, max_rd
):
    results_series(conn)
    strength = league(add_match, seed, players=24, months=months, games=games)

    run_id = run(conn, "v-sweep", formats=[2], log=lambda _: None)

    wrong = []
    for model in sorted(KEPT):
        rows = conn.execute(
            "SELECT name AS player, rating, rd FROM player_ratings JOIN players USING (player_id) "
            "WHERE run_id = %s AND model_type = %s AND player_count = 2",
            (run_id, model),
        ).fetchall()
        got = rank_correlation(
            [strength[r["player"]] for r in rows], [r["rating"] for r in rows]
        )
        widest = max(r["rd"] for r in rows)
        if len(rows) != len(strength) or got < min_correlation or widest > max_rd:
            wrong.append(
                f"{model}: {len(rows)} players, rank correlation {got:.3f}, widest RD {widest:.0f}"
            )
    assert not wrong, (
        f"seed {seed}, {months} months of {games} games: want correlation >= {min_correlation} "
        f"and RD <= {max_rd} for all {len(strength)} players; got " + "; ".join(wrong)
    )

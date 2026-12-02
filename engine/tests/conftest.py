"""Test databases: one migrated template per session, and a fresh copy for each test or module that asks."""

import os
import secrets
from collections import deque
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import psycopg
import pytest
from builders import match_adder, new_run
from psycopg import conninfo, sql

from tta_ratings_engine.data.db import connect

MIGRATIONS = Path(__file__).resolve().parents[2] / "backend" / "migrations" / "ratings"


def up_sql(path):
    """Returns the goose Up section of a migration file."""
    text = path.read_text(encoding="utf-8")
    return text.split("-- +goose Up", 1)[1].split("-- +goose Down", 1)[0]


def server_url():
    url = os.environ.get("TEST_DATABASE_URL")
    if not url:
        pytest.fail("TEST_DATABASE_URL is not set: the engine tests need a database")
    return url


def url_for(name):
    return conninfo.make_conninfo(server_url(), dbname=name)


def create_database(name, template=None):
    with psycopg.connect(server_url(), autocommit=True) as admin:
        stmt = sql.SQL("CREATE DATABASE {}").format(sql.Identifier(name))
        if template:
            stmt += sql.SQL(" TEMPLATE {}").format(sql.Identifier(template))
        admin.execute(stmt)


def drop_database(name):
    with psycopg.connect(server_url(), autocommit=True) as admin:
        admin.execute(
            sql.SQL("DROP DATABASE {} WITH (FORCE)").format(sql.Identifier(name))
        )


def skip_flushes():
    """Turns off the server's flushes to disk, which make each test's CREATE and DROP DATABASE slow.

    Only for a server thrown away after the run, as CI's is: a crash can corrupt it
    (https://www.postgresql.org/docs/current/non-durability.html).
    """
    with psycopg.connect(server_url(), autocommit=True) as admin:
        admin.execute("ALTER SYSTEM SET fsync = off")
        admin.execute("ALTER SYSTEM SET full_page_writes = off")
        admin.execute("ALTER SYSTEM SET synchronous_commit = off")
        admin.execute("SELECT pg_reload_conf()")


@pytest.fixture(scope="session")
def template_db():
    if os.environ.get("TEST_DATABASE_THROWAWAY") == "1":
        skip_flushes()
    name = "engine_template_" + secrets.token_hex(6)
    create_database(name)
    try:
        files = sorted(MIGRATIONS.glob("*.sql"))
        assert files, f"no migrations in {MIGRATIONS}"
        with psycopg.connect(url_for(name)) as c:
            for f in files:
                c.execute(up_sql(f))
            # The series the engine derives, with the settings the load job gives them when first seen.
            c.execute(
                "INSERT INTO series (slug, name, top_divisions, results_rules, podium_source) VALUES "
                "('international', 'International', '{Grandmaster,Diamond}', 'international', 'top_divisions'), "
                "('intermezzo', 'Intermezzo', '{Grandmaster,Diamond}', 'intermezzo', 'top_divisions'), "
                "('royal_league', 'Royal League', '{Emperor}', 'royal_league', 'top_divisions'), "
                "('worlds', 'World Championship', '{Final}', 'worlds', 'recorded')"
            )
            c.execute(
                "UPDATE series SET divisions = '{Grandmaster,Diamond,Master,Platinum,Gold,Silver,Bronze,Wood}', "
                "division_tiers = '{1,1,2,3,4,5,6,7}', super_gm = true, record_min_games = 6 "
                "WHERE slug IN ('international', 'intermezzo')"
            )
            c.execute(
                "UPDATE series SET divisions = '{Emperor,King,Prince,Duke,Marquess,Count,Viscount,Baron,Knight}', "
                "division_tiers = '{1,2,3,4,5,6,7,7,7}', super_gm = true, record_min_games = 5 "
                "WHERE slug = 'royal_league'"
            )
            c.execute(
                "INSERT INTO settings (series_id, points_2p, points_3p, points_4p) "
                "SELECT series_id, p2, p3, p4 FROM series JOIN (VALUES "
                "('international', NULL, '{5,2,0}'::float8[], '{6,3,1,0}'::float8[]), "
                "('intermezzo', NULL, '{5,2,0}', NULL), "
                "('royal_league', '{2,0}'::float8[], NULL, NULL), "
                "('worlds', '{4,0}', '{5,2,0}', '{6,3,1,0}')) AS v(slug, p2, p3, p4) USING (slug)"
            )
        yield name
    finally:
        drop_database(name)


class Copies:
    """Fresh copies of the template, made two ahead and dropped after use by two background threads.

    Tests run one at a time, so the copies a test needs are made while the tests before it run.
    """

    def __init__(self, template):
        self.template = template
        self.worker = ThreadPoolExecutor(max_workers=2)
        self.drops = []
        self.ready = deque(self.worker.submit(self.copy) for _ in range(2))

    def copy(self):
        name = "engine_test_" + secrets.token_hex(6)
        create_database(name, template=self.template)
        return name

    def take(self):
        """Returns a fresh copy's name, and starts making the next."""
        name = self.ready.popleft().result()
        self.ready.append(self.worker.submit(self.copy))
        return name

    def drop_later(self, name):
        self.drops.append(self.worker.submit(drop_database, name))

    def close(self):
        """Drops the spare copy and waits for every drop, raising the first that failed."""
        for spare in self.ready:
            self.drop_later(spare.result())
        self.worker.shutdown(wait=True)
        for done in self.drops:
            done.result()


@pytest.fixture(scope="session")
def copies(template_db):
    c = Copies(template_db)
    yield c
    c.close()


@pytest.fixture
def db_url(copies):
    name = copies.take()
    yield url_for(name)
    copies.drop_later(name)


@pytest.fixture
def conn(db_url):
    c = connect(db_url)
    yield c
    c.close()


def _databases(copies):
    """Yields a function that gives another fresh database's url each time, and drops them all afterwards."""
    names = []

    def take():
        names.append(copies.take())
        return url_for(names[-1])

    yield take
    for name in names:
        copies.drop_later(name)


@pytest.fixture(scope="module")
def module_database(copies):
    """Returns a function that gives a module another database of its own, for the tests that only read what the
    module's fixtures made in it. Each is dropped when the module ends."""
    yield from _databases(copies)


@pytest.fixture(scope="session")
def shared_database(copies):
    """Returns a function that gives a database several test files share, each test taking its own step on it.
    Each is dropped when the tests end."""
    yield from _databases(copies)


@pytest.fixture(scope="module")
def module_db_url(module_database):
    """The module's database, for most modules the only one."""
    return module_database()


@pytest.fixture(scope="module")
def module_conn(module_db_url):
    c = connect(module_db_url)
    yield c
    c.close()


@pytest.fixture
def add_match(conn):
    """match_adder on the test's own database."""
    return match_adder(conn)


@pytest.fixture
def name_of(conn):
    """Returns a function that gives a player's name by their id."""
    return lambda player_id: conn.execute(
        "SELECT name FROM players WHERE player_id = %s", (player_id,)
    ).fetchone()["name"]


@pytest.fixture
def run_id(conn):
    """A running rating run to write results into."""
    return new_run(conn)


@pytest.fixture
def place(conn):
    """Returns a function that records official placements for a season's division."""

    def add(series, season, division, *players, points=None):
        for i, p in enumerate(players, start=1):
            conn.execute(
                "INSERT INTO players (name) VALUES (%s) ON CONFLICT DO NOTHING", (p,)
            )
            conn.execute(
                "INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, "
                "reason, source) SELECT %s, %s, %s, player_id, %s, %s, 'test', 'sheet' FROM players WHERE name = %s",
                (series, season, division, i, points[i - 1] if points else None, p),
            )
        conn.commit()

    return add


@pytest.fixture
def move_last_game(conn):
    """Returns a function that moves the newest game into a group of series slug's stage (that stage of that
    tournament label, where named, else its only one), creating the group, and optionally sets CGE's finish date."""

    def move(slug, group="", label=None, stage=None, cge_finished=None):
        conn.execute(
            "WITH st AS (SELECT x.stage_id FROM stages x JOIN tournaments s USING (tournament_id) "
            "JOIN series t USING (series_id) WHERE t.slug = %(slug)s AND (%(label)s::text IS NULL OR s.label = %(label)s) "
            "AND (%(stage)s::text IS NULL OR x.label = %(stage)s)), "
            "gr AS (INSERT INTO groups (stage_id, name) SELECT stage_id, %(group)s FROM st "
            "ON CONFLICT (stage_id, name, cge_tournament, cge_stage_number, cge_group) DO UPDATE SET name = excluded.name "
            "RETURNING group_id) "
            "UPDATE games SET group_id = (SELECT group_id FROM gr), cge_finished = coalesce(%(finished)s, cge_finished) "
            "WHERE game_id = (SELECT max(game_id) FROM games)",
            {
                "slug": slug,
                "group": group,
                "label": label,
                "stage": stage,
                "finished": cge_finished,
            },
        )

    return move

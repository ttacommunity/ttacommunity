"""Builders the tests share: each writes rows on the connection it is given, as the load job or a run would."""

from datetime import date


def group_in(conn, slug, group="", stage=""):
    """Returns group of stage of test series slug's tournament 1, creating them; "rated" is in the community ranking."""
    se = conn.execute(
        "INSERT INTO series (slug, name) VALUES (%s, %s) ON CONFLICT (slug) DO UPDATE SET slug = excluded.slug "
        "RETURNING series_id",
        (slug, slug),
    ).fetchone()["series_id"]
    if slug == "rated":
        conn.execute(
            "INSERT INTO ranking_series (ranking_id, series_id) VALUES (community_ranking(), %s) "
            "ON CONFLICT DO NOTHING",
            (se,),
        )
    t = conn.execute(
        "INSERT INTO tournaments (series_id, label) VALUES (%s, '1') "
        "ON CONFLICT (series_id, label) DO UPDATE SET label = excluded.label RETURNING tournament_id",
        (se,),
    ).fetchone()["tournament_id"]
    st = conn.execute(
        "INSERT INTO stages (tournament_id, label) VALUES (%s, %s) "
        "ON CONFLICT (tournament_id, label) DO UPDATE SET label = excluded.label RETURNING stage_id",
        (t, stage),
    ).fetchone()["stage_id"]
    return conn.execute(
        "INSERT INTO groups (stage_id, name) VALUES (%s, %s) "
        "ON CONFLICT (stage_id, name, cge_tournament, cge_stage_number, cge_group) DO UPDATE SET name = excluded.name "
        "RETURNING group_id",
        (st, group),
    ).fetchone()["group_id"]


def results_series(conn):
    """Adds the four series a run derives results for, with the divisions, points and rules it scores them by."""
    conn.execute(
        "INSERT INTO series (slug, name, top_divisions, results_rules, podium_source) VALUES "
        "('international', 'International', '{Grandmaster,Diamond}', 'international', 'top_divisions'), "
        "('intermezzo', 'Intermezzo', '{Grandmaster,Diamond}', 'intermezzo', 'top_divisions'), "
        "('royal_league', 'Royal League', '{Emperor}', 'royal_league', 'top_divisions'), "
        "('worlds', 'World Championship', '{Final}', 'worlds', 'recorded')"
    )
    conn.execute(
        "UPDATE series SET divisions = '{Grandmaster,Diamond,Master,Platinum,Gold,Silver,Bronze,Wood}', "
        "division_tiers = '{1,1,2,3,4,5,6,7}', super_gm = true, record_min_games = 6 "
        "WHERE slug IN ('international', 'intermezzo')"
    )
    conn.execute(
        "UPDATE series SET divisions = '{Emperor,King,Prince,Duke,Marquess,Count,Viscount,Baron,Knight}', "
        "division_tiers = '{1,2,3,4,5,6,7,7,7}', super_gm = true, record_min_games = 5 "
        "WHERE slug = 'royal_league'"
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_2p, points_3p, points_4p) "
        "SELECT series_id, p2, p3, p4 FROM series JOIN (VALUES "
        "('international', NULL, '{5,2,0}'::float8[], '{6,3,1,0}'::float8[]), "
        "('intermezzo', NULL, '{5,2,0}', NULL), "
        "('royal_league', '{2,0}'::float8[], NULL, NULL), "
        "('worlds', '{4,0}', '{5,2,0}', '{6,3,1,0}')) AS v(slug, p2, p3, p4) USING (slug)"
    )
    conn.commit()


def match_adder(conn):
    """Returns a function that loads one match on conn, as the load job would, placed
    in test tournament `placed` ("rated" by default; None for no tournament)."""
    batch = conn.execute(
        "INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id"
    ).fetchone()["batch_id"]
    line = iter(range(2, 1_000_000))

    def add(
        *players,
        day=date(2024, 1, 1),
        finished_at=None,
        tournament="T",
        eligible=True,
        placed="rated",
        state="played",
        group="",
        stage="",
    ):
        match_id = conn.execute(
            "INSERT INTO games (batch_id, source_file, source_line, name, date, finished_at, glicko_eligible, group_id, state) "
            "VALUES (%s, 'test.csv', %s, %s, %s, %s, %s, %s, %s) RETURNING game_id",
            (
                batch,
                next(line),
                tournament,
                day,
                finished_at,
                eligible,
                group_in(conn, placed, group, stage) if placed else None,
                state,
            ),
        ).fetchone()["game_id"]
        for name, _ in players:
            conn.execute(
                "INSERT INTO players (name) VALUES (%s) ON CONFLICT DO NOTHING", (name,)
            )
        # Outcomes and places as the load job reads a file's scores: -1 and -5 timed out, other negatives resigned.
        conn.execute(
            "WITH s AS (SELECT s.*, CASE WHEN s.score >= 0 THEN 'finished' WHEN s.score IN (-1, -5) THEN 'timed_out' "
            "ELSE 'resigned' END AS outcome FROM unnest(%s::text[], %s::float8[]) WITH ORDINALITY AS s(name, score, seat)) "
            "INSERT INTO seats (game_id, seat, player_id, culture, recorded_score, outcome, place) "
            "SELECT %s, s.seat, p.player_id, greatest(s.score, 0), s.score, s.outcome, "
            "CASE WHEN s.outcome = 'timed_out' THEN 1 + count(*) FILTER (WHERE s.outcome <> 'timed_out') OVER () "
            "ELSE rank() OVER (ORDER BY CASE s.outcome WHEN 'finished' THEN 0 WHEN 'resigned' THEN 1 ELSE 2 END, s.score DESC) END "
            "FROM s JOIN players p USING (name)",
            ([n for n, _ in players], [sc for _, sc in players], match_id),
        )
        conn.commit()
        return match_id

    return add


def new_run(conn):
    """Returns a new running rating run on conn, to write results into."""
    rid = conn.execute(
        "INSERT INTO rating_runs (engine_version, input_fingerprint) "
        "VALUES ('test', 'test') RETURNING run_id"
    ).fetchone()["run_id"]
    conn.commit()
    return rid


def golden_season(add_match):
    """Seven months of invented games in every format, with a timeout and a resignation."""
    months = [
        (2021, 10),
        (2021, 11),
        (2021, 12),
        (2022, 1),
        (2022, 2),
        (2022, 3),
        (2022, 4),
    ]
    for i, (year, month) in enumerate(months):
        swing = (i * 17) % 40
        add_match(
            ("Ann", 120 - swing),
            ("Bob", 95 + swing),
            day=date(year, month, 2),
            tournament="RL_s01 - Emperor",
        )
        add_match(
            ("Cat", 88 + swing),
            ("Dan", 101),
            day=date(year, month, 5),
            tournament="RL_s01 - Emperor",
        )
        add_match(
            ("Eve", 110),
            ("Fay", 70 + swing),
            ("Ann", 99),
            day=date(year, month, 9),
            tournament="Cup",
        )
        add_match(("Bob", 130 - swing), ("Cat", 125), ("Dan", -1), ("Eve", 80 + swing),
                  day=date(year, month, 14), tournament="Cup")  # fmt: skip
        add_match(("Fay", 90), ("Dan", -2), day=date(year, month, 20), tournament="Cup")
    add_match(("Ann", 105), ("Cat", 97), day=date(2022, 4, 25), tournament="Royal League Stage 1 - Emperor",
              placed="royal_league", group="Emperor")  # fmt: skip
    for day, players in (
        (26, (("Eve", 90), ("Fay", 80))),
        (27, (("Fay", 90), ("Eve", 70))),
    ):
        add_match(*players, day=date(2022, 4, day), tournament="RL_s01 - Duke 1", placed="royal_league",
                  group="Duke 1")  # fmt: skip

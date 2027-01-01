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


def add_ruleset(conn, name, podium, *, level_places="open", **columns):
    """Adds the ruleset name, which takes a podium from podium, with any other columns given, and returns its id."""
    columns = {"name": name, "podium": podium, "level_places": level_places, **columns}
    return conn.execute(
        f"INSERT INTO rulesets ({', '.join(columns)}) VALUES ({', '.join(['%s'] * len(columns))}) RETURNING ruleset_id",
        list(columns.values()),
    ).fetchone()["ruleset_id"]


def add_teams(conn, slug, **teams):
    """Adds the teams of the only tournament of series slug, each a name with its players' names."""
    for name, players in teams.items():
        conn.execute(
            "WITH t AS (INSERT INTO teams (tournament_id, name) SELECT tournament_id, %s FROM tournaments "
            "JOIN series USING (series_id) WHERE slug = %s RETURNING team_id, tournament_id) "
            "INSERT INTO team_players (team_id, tournament_id, player_id) SELECT team_id, tournament_id, player_id "
            "FROM t JOIN players ON players.name = ANY(%s)",
            (name, slug, list(players)),
        )


def results_series(conn):
    """Adds the four series a run derives results for, with the divisions, points and rules it scores them by."""
    league = add_ruleset(conn, "league", "top_divisions")
    recorded = add_ruleset(conn, "recorded", "recorded")
    conn.execute(
        "INSERT INTO series (slug, name, top_divisions, results_rules, ruleset_id) VALUES "
        "('international', 'International', '{Grandmaster,Diamond}', 'international', %(league)s), "
        "('intermezzo', 'Intermezzo', '{Grandmaster,Diamond}', 'intermezzo', %(league)s), "
        "('royal_league', 'Royal League', '{Emperor}', 'royal_league', %(league)s), "
        "('worlds', 'World Championship', '{Final}', 'worlds', %(recorded)s)",
        {"league": league, "recorded": recorded},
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


def move_last_game(conn, slug, group="", label=None, stage=None, cge_finished=None):
    """Moves the newest game into a group of series slug's stage (that stage of that tournament label, where
    named, else its only one), creating the group, and optionally sets CGE's finish date."""
    conn.execute(
        "WITH st AS (SELECT x.stage_id FROM stages x JOIN tournaments s USING (tournament_id) "
        "JOIN series t USING (series_id) WHERE t.slug = %(slug)s AND (%(label)s::text IS NULL OR s.label = %(label)s) "
        "AND (%(stage)s::text IS NULL OR x.label = %(stage)s)), "
        "gr AS (INSERT INTO groups (stage_id, name) SELECT stage_id, %(group)s FROM st "
        "ON CONFLICT (stage_id, name, cge_tournament, cge_stage_number, cge_group) DO UPDATE SET name = excluded.name "
        "RETURNING group_id) "
        "UPDATE games SET group_id = (SELECT group_id FROM gr), cge_finished = coalesce(%(finished)s, cge_finished) "
        "WHERE game_id = (SELECT max(game_id) FROM games)",
        {"slug": slug, "group": group, "label": label, "stage": stage, "finished": cge_finished},
    )  # fmt: skip


def _season(conn, slug, label, stage="", cge=None, cge_stage=None):
    """Adds season label of series slug with one stage, linked to a CGE tournament's stage where given."""
    t = conn.execute(
        "INSERT INTO tournaments (series_id, label) SELECT series_id, %s FROM series WHERE slug = %s "
        "RETURNING tournament_id",
        (label, slug),
    ).fetchone()["tournament_id"]
    conn.execute(
        "INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) VALUES (%s, %s, %s, %s)",
        (t, stage, cge, cge_stage),
    )


def _placed(conn, series, season, division, *players):
    """Records a season's official placements in a division: (name, points) in place order."""
    for place, (name, points) in enumerate(players, start=1):
        conn.execute(
            "INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, "
            "reason, source) SELECT %s, %s, %s, player_id, %s, %s, 'test', 'sheet' FROM players WHERE name = %s",
            (series, season, division, place, points, name),
        )


def seat_at(conn, cge_stage, name, *players, game=None):
    """Seats players at table name of a stage of the cup played for chips (CGE's 6051), its game being game when it has one."""
    conn.execute("INSERT INTO series (slug, name) VALUES ('chip_cup', 'Chip Cup') ON CONFLICT DO NOTHING")  # fmt: skip
    conn.execute(
        "INSERT INTO tournaments (series_id, label) SELECT series_id, '1' FROM series WHERE slug = 'chip_cup' ON CONFLICT DO NOTHING"
    )
    conn.execute(
        "INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, %(l)s, 6051, %(n)s "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = 'chip_cup' ON CONFLICT DO NOTHING",
        {"l": f"Stage {cge_stage}", "n": cge_stage},
    )
    group = conn.execute(
        "INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number) SELECT stage_id, %s, %s, 6051, %s "
        "FROM stages WHERE cge_tournament = 6051 AND cge_stage_number = %s RETURNING group_id",
        (name, name, cge_stage, cge_stage),
    ).fetchone()["group_id"]
    conn.execute(
        "INSERT INTO group_members (group_id, player_id) SELECT %s, player_id FROM players WHERE name = ANY(%s)",
        (group, list(players)),
    )
    if game:
        conn.execute("UPDATE games SET group_id = %s WHERE game_id = %s", (group, game))


def golden_facts(conn, add_match):
    """What a run reads besides its rated games, for the golden season's players and the result series: a World
    Championship CGE finished, its podium recorded and its final played by four; an Intermezzo season the
    organisers placed, won by the World Championship's bronze in its year; an International season with its number corrected, its divisions and finish date
    recorded, in the community leaderboard by CGE's standings; a career honour; a rated game that is not
    eligible for ratings; a ladder round whose top group (CGE's lowest group) Cat won; and a cup CGE finished whose
    final Dan won, its games not eligible for ratings; a cup's group with a points table; and a table of the cup
    played for chips."""
    add_match(("Dan", 111), ("Ann", 100), day=date(2022, 2, 22), tournament="Cup", eligible=False)  # fmt: skip
    _placed(conn, "worlds", 2021, "Final", ("Cat", None), ("Ann", None), ("Bob", None))
    conn.execute(
        "INSERT INTO cge_tournaments (cge_tournament, name, status) VALUES (9021, 'World Championship 2021', 'finished')"
    )
    _season(conn, "worlds", "2021", "Stage 2", cge=9021, cge_stage=2)
    add_match(("Cat", 150), ("Ann", 140), ("Bob", 130), ("Dan", 120), day=date(2021, 12, 20),
              tournament="Worlds 2021 Stage 2 - Final", placed=None)  # fmt: skip
    move_last_game(conn, "worlds", label="2021", stage="Stage 2")

    _placed(conn, "intermezzo", 5, "Grandmaster", ("Bob", 21), ("Fay", 17), ("Dan", 15))
    conn.execute(
        "INSERT INTO tournament_finish_dates (series, season, finish_date, source) "
        "VALUES ('intermezzo', 5, '2021-12-30', 'sheet')"
    )

    for n, scores in enumerate(((90, 80, 70), (60, 85, 75)), start=1):
        add_match(*zip(("Ann", "Bob", "Cat"), scores, strict=True), day=date(2022, 3, 20 + n),
                  tournament=f"International S19 g{n}", placed="international")  # fmt: skip
    conn.execute(
        "INSERT INTO tournament_season_corrections (series, name_season, season, reason, source) "
        "VALUES ('international', 19, 20, 'test', 'sheet')"
    )
    conn.execute(
        "INSERT INTO tournament_group_divisions (series, season, division, source, player_id) "
        "SELECT 'international', 20, 'Grandmaster', 'sheet', player_id FROM players WHERE name IN ('Ann', 'Bob', 'Cat')"
    )
    conn.execute(
        "INSERT INTO tournament_finish_dates (series, season, finish_date, source) "
        "VALUES ('international', 20, '2022-03-30', 'sheet')"
    )
    conn.execute(
        "INSERT INTO tournament_career_honours (series, gold, silver, bronze, points, source, player_id) "
        "SELECT 'q_and_d', 2, 0, 1, NULL, 'sheet', player_id FROM players WHERE name = 'Fay'"
    )

    conn.execute(
        "UPDATE series SET in_community_leaderboard = true, community_scoring = 'league', kind = 'league', "
        "community_code = 'ic_{}' WHERE slug = 'international'"
    )
    _season(conn, "international", "20", cge=9120, cge_stage=20)
    conn.execute("INSERT INTO community_quarters VALUES ('international', '20', 2022, 1, 'tab')")  # fmt: skip
    conn.execute(
        "INSERT INTO community_points VALUES ('international', 2022, 'Grandmaster', 1, 1000, 'sheet'), "
        "('international', 2022, 'Grandmaster', 2, 700, 'sheet')"
    )
    for place, name in enumerate(("Bob", "Ann"), start=1):
        conn.execute(
            "INSERT INTO player_accounts (cge_user, player_id, name) SELECT %s, player_id, name FROM players "
            "WHERE name = %s",
            (100 + place, name),
        )
        conn.execute(
            "INSERT INTO cge_standings (cge_tournament, cge_season, group_name, row_number, place, cge_user, "
            "banned, games, points, source) VALUES (9120, 20, 'Grandmaster', %s, %s, %s, false, 6, 10, 'CGE')",
            (place, place, 100 + place),
        )

    for cge_group, players in (
        (9_000_002, (("Ann", 120), ("Bob", 110))),
        (9_000_001, (("Cat", 150), ("Dan", 140))),
    ):
        add_match(
            *players,
            day=date(2022, 4, 2),
            tournament="Ladder R1",
            placed="ladder",
            group=f"Rung {cge_group}",
        )
        conn.execute(
            "UPDATE groups SET cge_group = %s WHERE group_id = (SELECT group_id FROM games WHERE game_id = "
            "(SELECT max(game_id) FROM games))",
            (cge_group,),
        )
    conn.execute("UPDATE series SET season_champions = true WHERE slug = 'ladder'")

    conn.execute(
        "INSERT INTO series (slug, name, ruleset_id) VALUES ('open_cup', 'Open Cup', %s)",
        (add_ruleset(conn, "final", "final_stage"),),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_3p) SELECT series_id, '{2,1,0}' FROM series WHERE slug = 'open_cup'"
    )
    conn.execute(
        "INSERT INTO cge_tournaments (cge_tournament, name, status, cge_state) VALUES (9300, 'Open Cup', 'finished', 'finished')"
    )
    _season(conn, "open_cup", "2022", "Final", cge=9300, cge_stage=1)
    add_match(("Dan", 130), ("Bob", 120), ("Ann", 110), day=date(2022, 5, 1), tournament="Open Cup Final",
              eligible=False, placed=None)  # fmt: skip
    move_last_game(conn, "open_cup", label="2022", stage="Final")

    conn.execute(
        "INSERT INTO series (slug, name, points_tables, ruleset_id) SELECT 'points_cup', 'Points Cup', 'groups', "
        "ruleset_id FROM rulesets WHERE name = 'final'"
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_3p) SELECT series_id, '{5,2,0}' FROM series WHERE slug = 'points_cup'"
    )
    for day, scores in enumerate(((90, 80, 70), (60, 85, 75)), start=1):
        add_match(*zip(("Ann", "Bob", "Cat"), scores, strict=True), day=date(2022, 5, 10 + day),
                  tournament="Points Cup", eligible=False, placed="points_cup", group="A")  # fmt: skip

    for day, group, scores in ((1, "Top A", (90, 80)), (2, "Top B", (70, 75))):
        names = ("Ann", "Cat") if group == "Top A" else ("Bob", "Dan")
        add_match(*zip(names, scores, strict=True), day=date(2022, 5, 20 + day), tournament="Nations",
                  eligible=False, placed="nations", group=group)  # fmt: skip
    conn.execute(
        "INSERT INTO settings (series_id, points_2p) SELECT series_id, '{3,0}' FROM series WHERE slug = 'nations'"
    )
    conn.execute(
        "UPDATE stages SET team_scorers = 2 WHERE tournament_id = (SELECT tournament_id FROM tournaments "
        "JOIN series USING (series_id) WHERE slug = 'nations')"
    )
    add_teams(conn, "nations", Red=("Ann", "Bob"), Blue=("Cat", "Dan"))

    add_match(("Ann", 150), ("Bob", 140), ("Cat", 130), ("Dan", 120), day=date(2022, 6, 1),
              tournament="Team Cup Round 1", eligible=False, placed="team_cup_1")  # fmt: skip
    chips = add_match(("Ann", 150), ("Bob", 140), ("Cat", 130), ("Dan", -1), day=date(2022, 6, 2),
                      tournament="Chip Cup", eligible=False, placed=None)  # fmt: skip
    seat_at(conn, 1, "Low 1", "Ann", "Bob", "Cat", "Dan", game=chips)

    conn.execute(
        "INSERT INTO series (slug, name, is_group, teams) VALUES ('team_cup', 'Team Cup', true, true)"
    )
    conn.execute(
        "UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = 'team_cup') WHERE slug = 'team_cup_1'"
    )
    conn.commit()

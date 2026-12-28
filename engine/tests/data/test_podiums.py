from datetime import UTC, date, datetime

import pytest
from builders import _season, add_ruleset, move_last_game, new_run

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.podiums import (
    Match,
    Ruleset,
    Tiebreaks,
    derive_podiums,
    group_podium,
    knockout_podium,
    stages_podium,
    worked_out_podiums,
)
from tta_ratings_engine.data.seats import Seat

IDS = {"Ann": 1, "Bob": 2, "Cat": 3, "Dan": 4, "Eve": 5}


def p(name):
    return Player(name, IDS[name])


def game(*seats):
    """A game's seats from (name, place, culture, points)."""
    return [Seat(p(n), place, culture, "finished", points) for n, place, culture, points in seats]  # fmt: skip


def beats(winner, loser, culture=100):
    return game((winner, 1, culture, 1.0), (loser, 2, 90, 0.0))


H2H = "duelPositionsComparison"
NONE = Tiebreaks((), (), 0.0)
CGE = Tiebreaks((H2H, "winnerScore"), ("winnerScore",), 0.0)
WINS = ("wins", "winsAmongLevel", "fewerTimeouts", "cultureAmongLevel")
BY_WINS = Tiebreaks(WINS, WINS, 0.0)


def timed_out(winner, loser):
    """A game loser timed out of, for no points."""
    return [Seat(p(winner), 1, 100, "finished", 1.0), Seat(p(loser), 2, 0, "timed_out", 0.0)]  # fmt: skip


# Dan wins twice; Ann and Bob are level behind, over two games each, and Ann won theirs, though
# Bob has the higher winner score.
ANN_BOB_LEVEL = [beats("Dan", "Ann", 900), beats("Dan", "Cat"), beats("Ann", "Bob"), beats("Bob", "Cat")]  # fmt: skip


@pytest.mark.parametrize(
    ("name", "tiebreaks", "games", "want"),
    [
        ("by points", NONE, [game(("Bob", 2, 200, 3.0), ("Ann", 1, 250, 6.0), ("Cat", 3, 150, 1.0),
                                  ("Dan", 4, 100, 0.0))], [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("two players, two places", NONE, [beats("Ann", "Bob"), beats("Bob", "Ann"), beats("Ann", "Bob")],
         [(1, "Ann"), (2, "Bob")]),
        ("level on second, no tiebreaker: only first is sure", NONE, ANN_BOB_LEVEL, [(1, "Dan")]),
        ("level on second, split by head-to-head", CGE, ANN_BOB_LEVEL, [(1, "Dan"), (2, "Ann"), (3, "Bob")]),
        ("level on first: none", NONE, [beats("Ann", "Bob"), beats("Bob", "Ann")], []),
        ("level, fewer games ahead", NONE, [beats("Ann", "Cat"), beats("Ann", "Cat"), beats("Bob", "Cat"),
                                            beats("Cat", "Dan")],
         [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("level on head-to-head too, split by winner score: 90 + 100 against 100 + 45", CGE,
         [beats("Ann", "Bob", 100), beats("Bob", "Ann", 200)], [(1, "Bob"), (2, "Ann")]),
        ("two level, one timed out of their game: none", CGE, [timed_out("Ann", "Bob"), beats("Bob", "Cat")], []),
        ("three level, split by winner score: Bob 190, Ann 145, Cat 130", CGE,
         [beats("Ann", "Bob", 100), beats("Bob", "Cat", 300), beats("Cat", "Ann", 200)],
         [(1, "Bob"), (2, "Ann"), (3, "Cat")]),
        ("a tiebreaker we do not apply: none", Tiebreaks(("positions",), (), 0.0),
         [beats("Ann", "Bob", 100), beats("Bob", "Ann", 200)], []),
    ],
)  # fmt: skip
def test_a_group_is_ranked_as_cge_ranks_it_up_to_a_place_left_shared(
    name, tiebreaks, games, want
):
    got = [(place, x.name) for place, x in group_podium(games, tiebreaks)]

    assert got == want, f"{name}: got = {got}, want {want}"


SHARED = Ruleset(shared=True)
MATCHES = Ruleset(by_matches=True, shared=True, cge_ties=False)


def duel(winner, loser, culture=100, lost=90, outcome="finished", points=0.0):
    """A two-player game worth 2 to its winner."""
    return [Seat(p(winner), 1, culture, "finished", 2.0), Seat(p(loser), 2, lost, outcome, points)]  # fmt: skip


def places(got):
    """Podium places as "1 Ann, 2 Bob"."""
    return ", ".join(f"{place} {x.name}" for place, x in got)


@pytest.mark.parametrize(
    ("name", "ruleset", "tiebreaks", "games", "want"),
    [
        ("level on second: both second, nobody third", SHARED, NONE,
         [game(("Ann", 1, 90, 6.0), ("Bob", 2, 80, 2.0), ("Cat", 2, 80, 2.0), ("Dan", 4, 70, 0.0))],
         "1 Ann, 2 Bob, 2 Cat"),
        ("level on first: the next is third", SHARED, NONE,
         [game(("Ann", 1, 90, 4.5), ("Bob", 1, 90, 4.5), ("Cat", 3, 80, 1.0))], "1 Ann, 1 Bob, 3 Cat"),
        ("level on third: both third", SHARED, NONE,
         [game(("Dan", 1, 99, 6.0), ("Ann", 2, 90, 3.0), ("Bob", 3, 80, 0.5), ("Cat", 3, 80, 0.5))],
         "1 Dan, 2 Ann, 3 Bob, 3 Cat"),
        ("a tiebreaker still splits them", SHARED, CGE, ANN_BOB_LEVEL, "1 Dan, 2 Ann, 3 Bob"),
        ("a time-out in the game that would split them: left for a ruling", SHARED, CGE,
         [timed_out("Ann", "Bob"), beats("Bob", "Cat")], ""),
        ("by matches: Ann won both hers 2-1, Bob won one 3-0 and has as many games", MATCHES, NONE,
         [beats("Ann", "Bob"), beats("Ann", "Bob"), beats("Bob", "Ann"),
          beats("Ann", "Cat"), beats("Ann", "Cat"), beats("Cat", "Ann"),
          beats("Bob", "Cat"), beats("Bob", "Cat"), beats("Bob", "Cat")], "1 Ann, 2 Bob, 3 Cat"),
        ("by matches: a drawn match is half each", MATCHES, NONE,
         [beats("Dan", "Ann"), beats("Dan", "Bob"), game(("Ann", 1, 90, 0.5), ("Bob", 1, 90, 0.5))],
         "1 Dan, 2 Ann, 2 Bob"),
        ("by matches: a circle is shared by all", MATCHES, NONE,
         [beats("Ann", "Bob"), beats("Bob", "Cat"), beats("Cat", "Ann")], "1 Ann, 1 Bob, 1 Cat"),
        ("the ruleset's own tiebreakers are all there are: fewer games splits nobody",
         Ruleset(shared=True, cge_ties=False), NONE,
         [beats("Ann", "Cat"), beats("Ann", "Cat"), beats("Bob", "Cat"), beats("Cat", "Dan")],
         "1 Ann, 2 Bob, 2 Cat"),
    ],
)  # fmt: skip
def test_a_ruleset_says_what_players_rank_by_and_whether_level_ones_share(
    name, ruleset, tiebreaks, games, want
):
    got = places(group_podium(games, tiebreaks, ruleset))

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "games", "want"),
    [
        ("more wins, a time-out's penalty having made the points level",
         [duel("Ann", "Dan"), duel("Ann", "Cat"), duel("Eve", "Ann", outcome="timed_out", points=-2.0),
          duel("Bob", "Cat")], "1 Ann, 2 Eve, 3 Bob"),
        ("wins against the others level: Ann 2, Bob 1, Cat 0, against their cultures",
         [duel("Ann", "Bob", 91), duel("Ann", "Cat", 91), duel("Bob", "Cat", 300), duel("Bob", "Dan"),
          duel("Cat", "Dan"), duel("Cat", "Eve")], "1 Ann, 2 Bob, 3 Cat"),
        ("fewer time-outs: neither played the other",
         [duel("Ann", "Cat"), duel("Dan", "Ann", outcome="timed_out"), duel("Bob", "Cat"), duel("Dan", "Bob")],
         "1 Dan, 2 Bob, 3 Ann"),
        ("the culture between them: each beat the next, Bob by most",
         [duel("Ann", "Bob", 100), duel("Bob", "Cat", 200), duel("Cat", "Ann", 120)], "1 Bob, 2 Ann, 3 Cat"),
    ],
)  # fmt: skip
def test_a_ruleset_can_split_level_players_by_their_wins(name, games, want):
    got = places(group_podium(games, BY_WINS, Ruleset(shared=True, cge_ties=False)))

    assert got == want, f"{name}: got = {got}, want {want}"


@pytest.mark.parametrize(
    ("name", "minimum", "want"),
    [
        ("none set: Bob 100 + 36, Ann 0 + 100", 0.0, [(1, "Bob"), (2, "Ann")]),
        ("50: both have 150, so level", 50.0, []),
    ],
)
def test_a_resignation_scores_the_stages_least_winner_score(name, minimum, want):
    resigned = [
        Seat(p("Bob"), 1, 100, "finished", 1.0),
        Seat(p("Ann"), 2, 0, "resigned", 0.0),
    ]
    games = [resigned, beats("Ann", "Bob", 250)]

    got = group_podium(games, Tiebreaks(("winnerScore",), (), minimum))

    assert [(place, x.name) for place, x in got] == want, name


@pytest.mark.parametrize(
    ("name", "matches", "want"),
    [
        ("the final, then the third-place match", [Match(p("Ann"), p("Bob"), False), Match(p("Cat"), p("Dan"), True)],
         [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("no third-place match", [Match(p("Bob"), p("Ann"), False)], [(1, "Bob"), (2, "Ann")]),
        ("a round of two matches is not the final",
         [Match(p("Ann"), p("Bob"), False), Match(p("Cat"), p("Dan"), False)], []),
    ],
)  # fmt: skip
def test_a_knockout_s_podium_is_its_final_and_third_place_match(name, matches, want):
    got = [(place, x.name) for place, x in knockout_podium(matches)]

    assert got == want, f"{name}: got = {got}, want {want}"


def four(*places):
    """A four-player game for 3, 2, 1 and 0 points, best first; names joined by "=" share a place and its points."""
    seats, points = [], [3.0, 2.0, 1.0, 0.0]
    for names in places:
        level = names.split("=")
        share = sum(points[len(seats) : len(seats) + len(level)]) / len(level)
        seats += [(n, len(seats) + 1, 100, share) for n in level]
    return game(*seats)


@pytest.mark.parametrize(
    ("name", "stages", "want"),
    [
        ("by points over every stage", [[four("Ann", "Bob", "Cat", "Dan")], [four("Bob", "Ann", "Dan", "Cat")],
                                        [four("Ann", "Cat", "Bob", "Dan")]],
         [(1, "Ann"), (2, "Bob"), (3, "Cat")]),
        ("level at the end: ahead after the stage before, Bob 5 to Ann 4, though Ann led after the first",
         [[four("Ann", "Bob", "Cat", "Dan")], [four("Bob", "Cat", "Ann", "Dan")], [four("Ann", "Bob", "Cat", "Dan")]],
         [(1, "Bob"), (2, "Ann"), (3, "Cat")]),
        ("level after the stage before too: ahead after the one before that",
         [[four("Bob", "Ann", "Cat", "Dan")], [four("Ann", "Bob", "Cat", "Dan")], [four("Ann=Bob", "Cat", "Dan")]],
         [(1, "Bob"), (2, "Ann"), (3, "Cat")]),
        ("level after every stage: only the places above are sure",
         [[four("Dan", "Ann=Bob", "Cat")], [four("Dan", "Ann=Bob", "Cat")]], [(1, "Dan")]),
        ("a stage missed counts nothing: Cat, who joined late, is level with Ann after each",
         [[beats("Dan", "Ann")], [beats("Ann", "Eve"), beats("Cat", "Bob")]], [(1, "Dan")]),
        ("no games: none", [], []),
    ],
)  # fmt: skip
def test_stages_are_ranked_on_all_their_points_then_on_the_points_before_each_last_stage(
    name, stages, want
):
    got = [(place, x.name) for place, x in stages_podium(stages)]

    assert got == want, f"{name}: got = {got}, want {want}"


def test_players_level_over_every_stage_share_where_the_ruleset_says_so():
    stages = [[four("Dan", "Ann=Bob", "Cat")], [four("Dan", "Ann=Bob", "Cat")]]

    got = places(stages_podium(stages, ruleset=SHARED))

    assert got == "1 Dan, 2 Ann, 2 Bob"


@pytest.mark.parametrize(
    ("name", "missed", "want"),
    [
        ("none given: Eve, who joined for the third stage, has 3; Ann and Bob, level on 7, split by the stage before",
         0.0, [(1, "Bob"), (2, "Ann"), (3, "Cat")]),
        ("2 a stage: Eve has 7 too, and after the stage before 7 to Bob's 5 and Ann's 4", 2.0,
         [(1, "Eve"), (2, "Bob"), (3, "Ann")]),
    ],
)  # fmt: skip
def test_a_player_who_joins_late_is_given_points_for_each_stage_missed(
    name, missed, want
):
    stages = [[four("Bob", "Ann", "Cat", "Dan")], [four("Cat", "Dan", "Ann", "Bob")],
              [four("Eve", "Bob", "Ann", "Cat")], [four("Ann", "Bob", "Cat", "Eve")]]  # fmt: skip

    got = [(place, x.name) for place, x in stages_podium(stages, missed)]

    assert got == want, f"{name}: got = {got}, want {want}"


def row(series, *seats, group=1, day=date(2024, 1, 1)):
    """A final's or top group's game as the loaders return it, from (name, place, points)."""
    return {"series": series, "season": "1", "group_id": group, "date": day,
            "players": [n for n, _, _ in seats], "player_ids": [IDS[n] for n, _, _ in seats],
            "places": [x for _, x, _ in seats], "cultures": [100] * len(seats),
            "outcomes": ["finished"] * len(seats), "game_points": [x for _, _, x in seats],
            "tiebreak_2p": None, "tiebreak_3p_plus": None, "winner_score_minimum": None,
            "rank_by": "points", "level_places": "open", "cge_ties": True}  # fmt: skip


def test_a_final_in_several_groups_gives_no_podium():
    got = worked_out_podiums(
        [row("cup", ("Ann", 1, 1), ("Bob", 2, 0), group=1), row("cup", ("Cat", 1, 1), ("Dan", 2, 0), group=2)], [], [], []
    )  # fmt: skip

    assert got == []


def test_a_podium_finishes_on_its_last_day_and_leaves_out_an_unknown_player():
    knockout = [
        {"series": "blitz", "season": "1", "third_place": False, "winner": "Ann", "winner_id": 1,
         "loser": None, "loser_id": None, "day": date(2024, 3, 2)},
        {"series": "blitz", "season": "1", "third_place": True, "winner": "Cat", "winner_id": 3,
         "loser": "Dan", "loser_id": 4, "day": date(2024, 3, 5)},
    ]  # fmt: skip

    got = worked_out_podiums([], [], knockout, [])

    assert [(x.place, x.player.name, x.finished) for x in got] == [
        (1, "Ann", date(2024, 3, 5)),
        (3, "Cat", date(2024, 3, 5)),
    ]


def series(conn, slug, podium, *, cge_state=None, results_rules=None, **ruleset):
    """Adds series slug with a ruleset of its own that takes its podium from podium and leaves level places open
    unless ruleset's columns say otherwise, points per place, and its stages' CGE tournament where a state is given
    ("old" for one CGE keeps no state of)."""
    conn.execute(
        "INSERT INTO series (slug, name, ruleset_id, results_rules) VALUES (%s, %s, %s, %s)",
        (slug, slug, add_ruleset(conn, slug, podium, **ruleset), results_rules),
    )
    conn.execute(
        "INSERT INTO settings (series_id, points_2p, points_3p, points_4p) SELECT series_id, '{1,0}', '{2,1,0}', "
        "'{3,2,1,0}' FROM series WHERE slug = %s",
        (slug,),
    )
    if cge_state is not None:
        conn.execute(
            "INSERT INTO cge_tournaments (cge_tournament, name, status, cge_state) "
            "SELECT 9000 + count(*), %s, '', %s FROM cge_tournaments",
            (slug, None if cge_state == "old" else cge_state),
        )


def link_stages(conn, slug):
    """Links every stage of slug's tournaments to the CGE tournament named slug, numbered in the order they were
    added."""
    conn.execute(
        "WITH x AS (SELECT stage_id, row_number() OVER (ORDER BY stage_id) AS n FROM stages JOIN tournaments "
        "USING (tournament_id) JOIN series USING (series_id) WHERE slug = %(slug)s) "
        "UPDATE stages s SET cge_tournament = (SELECT cge_tournament FROM cge_tournaments WHERE name = %(slug)s), "
        "cge_stage_number = x.n FROM x WHERE x.stage_id = s.stage_id",
        {"slug": slug},
    )


def split_level_players(conn, slug, minimum=None):
    """Gives slug CGE's usual tiebreakers for two players level: head-to-head, then winner score."""
    conn.execute(
        "UPDATE settings SET tiebreak_2p = 'duelPositionsComparison, winnerScore', winner_score_minimum = %s "
        "WHERE series_id = (SELECT series_id FROM series WHERE slug = %s)",
        (minimum, slug),
    )


def cge_group(conn, game_id, number):
    """Moves a game into a group of its stage that CGE numbers number."""
    conn.execute(
        "INSERT INTO groups (stage_id, name, cge_group) SELECT stage_id, %(n)s::text, %(n)s FROM groups "
        "WHERE group_id = (SELECT group_id FROM games WHERE game_id = %(game)s) ON CONFLICT (cge_group) DO NOTHING",
        {"n": number, "game": game_id},
    )
    conn.execute(
        "UPDATE games SET group_id = (SELECT group_id FROM groups WHERE cge_group = %s) WHERE game_id = %s",
        (number, game_id),
    )


def knockout_round(conn, slug, number, *matches):
    """Adds knockout round number of slug's blitz edition, with matches of (winner, loser, third place, decided on);
    a winner None leaves the match undecided."""
    conn.execute(
        "INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) SELECT tournament_id, 1, 4 "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = %s ON CONFLICT DO NOTHING",
        (slug,),
    )
    round_id = conn.execute(
        "INSERT INTO blitz_rounds (tournament_id, number, kind, seed) SELECT tournament_id, %s, 'knockout', 1 "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = %s RETURNING round_id",
        (number, slug),
    ).fetchone()["round_id"]
    for slot, (a, b, third, day) in enumerate(matches):
        entries = []
        for name in (a, b):
            conn.execute(
                "INSERT INTO members (player_id, tta_name) SELECT player_id, name FROM players WHERE name = %s "
                "ON CONFLICT DO NOTHING",
                (name,),
            )
            entries.append(conn.execute(
                "INSERT INTO blitz_entries (tournament_id, member_id) SELECT r.tournament_id, m.member_id "
                "FROM blitz_rounds r, members m JOIN players USING (player_id) WHERE r.round_id = %s AND name = %s "
                "ON CONFLICT (tournament_id, member_id) DO UPDATE SET status = excluded.status RETURNING entry_id",
                (round_id, name),
            ).fetchone()["entry_id"])  # fmt: skip
        conn.execute(
            "INSERT INTO blitz_matches (round_id, entry_a, entry_b, slot, seed_a, seed_b, third_place, result, "
            "decided_at) VALUES (%s, %s, %s, %s, 1, 2, %s, %s, %s)",
            (
                round_id,
                *entries,
                slot,
                third,
                None if day is None else "a",
                None
                if day is None
                else datetime(day.year, day.month, day.day, 12, tzinfo=UTC),
            ),
        )


def test_a_run_works_out_the_podium_of_each_finished_tournament(conn, add_match):
    def add(slug, *players, stage="Final", day=date(2024, 1, 1), state="played"):
        return add_match(*players, placed=slug, stage=stage, day=day, state=state)

    for slug, state in (("done", "finished"), ("running", "running"), ("waiting", "finished"),
                         ("split", "finished"), ("past_season", "between_stages"),
                         ("between_seasons", "between_stages"), ("old", "old")):  # fmt: skip
        series(conn, slug, "final_stage", cge_state=state)
        add(slug, ("Ann", 90), ("Bob", 80), ("Cat", 70), stage="Round 1")
        add(slug, ("Cat", 90), ("Ann", 80), ("Bob", 70), day=date(2024, 2, 1))
    add("waiting", ("Ann", 90), ("Bob", 80), state="prepared")
    cge_group(
        conn, add("split", ("Dan", 90), ("Bob", 80), day=date(2024, 2, 1)), 8_000_001
    )
    series(conn, "unlinked", "final_stage")
    add("unlinked", ("Ann", 90), ("Bob", 80))
    series(conn, "worlds", "final_stage", cge_state="finished", results_rules="worlds")
    add("worlds", ("Ann", 90), ("Bob", 80))
    for slug in ("done", "running", "waiting", "split", "past_season", "between_seasons", "old", "worlds"):  # fmt: skip
        link_stages(conn, slug)
    conn.execute(
        "UPDATE stages s SET cge_state = 'finished' FROM cge_tournaments c "
        "WHERE c.cge_tournament = s.cge_tournament AND c.name IN ('past_season', 'between_seasons', 'old')"
    )
    conn.execute(
        "INSERT INTO tournaments (series_id, label) SELECT series_id, '2' FROM series WHERE slug = 'past_season'"
    )
    conn.execute(
        "INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT t.tournament_id, 'Round 1', "
        "c.cge_tournament, 3 FROM tournaments t, cge_tournaments c WHERE t.label = '2' AND c.name = 'past_season'"
    )

    for slug in ("blitz", "undecided"):
        series(conn, slug, "final_stage")
        add(slug, ("Dan", 90), ("Ann", 80))
    knockout_round(
        conn,
        "blitz",
        1,
        ("Ann", "Cat", False, date(2024, 3, 1)),
        ("Bob", "Dan", False, date(2024, 3, 1)),
    )
    knockout_round(
        conn,
        "blitz",
        2,
        ("Ann", "Bob", False, date(2024, 3, 8)),
        ("Cat", "Dan", True, date(2024, 3, 9)),
    )
    knockout_round(conn, "undecided", 1, ("Ann", "Bob", False, None))

    for slug in ("tower", "tower_waiting"):
        series(conn, slug, "top_group")
        cge_group(
            conn,
            add(
                slug,
                ("Dan", 90),
                ("Cat", 80),
                ("Bob", 70),
                stage="",
                day=date(2024, 4, 1),
            ),
            7_000_002,
        )
        cge_group(
            conn,
            add(slug, ("Ann", 90), ("Bob", 80), stage="", day=date(2024, 4, 2)),
            7_000_001,
        )
        cge_group(
            conn,
            add(
                slug,
                ("Ann", 90),
                ("Cat", 80),
                ("Bob", 70),
                stage="",
                day=date(2024, 4, 3),
            ),
            7_000_001,
        )
    add("tower_waiting", ("Ann", 90), ("Dan", 80), stage="", state="running")
    # Level on points and head-to-head, Bob ahead on winner score, unless both score a minimum of 90 at least.
    for slug, source, minimum, group in (("level", "final_stage", None, None), ("level_minimum", "final_stage", 90, None),
                                         ("level_tower", "top_group", None, 7_000_003)):  # fmt: skip
        series(conn, slug, source, cge_state="finished" if group is None else None)
        split_level_players(conn, slug, minimum)
        games = [add(slug, ("Ann", 90), ("Bob", 80), day=date(2024, 5, 1)),
                 add(slug, ("Bob", 90), ("Ann", 45), day=date(2024, 5, 2))]  # fmt: skip
        if group is None:
            link_stages(conn, slug)
        else:
            for g in games:
                cge_group(conn, g, group)
    # Ann and Bob end level on 3; after the round before Ann has 3 and Bob 1. By date, or one part first, Bob 3 to 2.
    for slug, state in (("swiss", "finished"), ("swiss_running", "running")):
        series(conn, slug, "all_stages", cge_state=state)
        add(
            slug,
            ("Bob", 90),
            ("Cat", 80),
            ("Ann", 70),
            stage="Round 3",
            day=date(2024, 6, 1),
        )
        add(
            slug,
            ("Ann", 90),
            ("Bob", 80),
            ("Cat", 70),
            stage="Round 1",
            day=date(2024, 6, 2),
        )
        add(slug, ("Ann", 90), ("Bob", 80), stage="Round 2", day=date(2024, 6, 3))
        conn.execute(
            "WITH even AS (INSERT INTO cge_tournaments (cge_tournament, name, status, cge_state) "
            "SELECT 9000 + count(*), %(slug)s || ' even', '', %(state)s FROM cge_tournaments RETURNING cge_tournament) "
            "UPDATE stages x SET cge_stage_number = CASE x.label WHEN 'Round 3' THEN 2 ELSE 1 END, "
            "cge_tournament = CASE x.label WHEN 'Round 2' THEN even.cge_tournament ELSE odd.cge_tournament END "
            "FROM even, cge_tournaments odd, tournaments t JOIN series se USING (series_id) "
            "WHERE t.tournament_id = x.tournament_id AND se.slug = %(slug)s AND odd.name = se.slug",
            {"slug": slug, "state": state},
        )
    # Cat joins for the second stage, given 2 points for the first by the season's setting: 4 to Ann's 2.
    series(conn, "swiss_late", "all_stages", cge_state="finished")
    add("swiss_late", ("Ann", 90), ("Bob", 80), stage="Round 1", day=date(2024, 7, 1))
    add(
        "swiss_late",
        ("Cat", 90),
        ("Ann", 80),
        ("Bob", 70),
        stage="Round 2",
        day=date(2024, 7, 2),
    )
    link_stages(conn, "swiss_late")
    conn.execute(
        "INSERT INTO settings (tournament_id, missed_round_points, source) SELECT tournament_id, 2, 'admin' "
        "FROM tournaments JOIN series USING (series_id) WHERE slug = 'swiss_late'"
    )
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    rows = conn.execute(
        "SELECT d.series, d.place, p.name, d.finished, d.source FROM tournament_derived_podiums d "
        "JOIN players p USING (player_id) WHERE d.run_id = %s ORDER BY d.series, d.place",
        (run_id,),
    ).fetchall()
    assert [tuple(r.values()) for r in rows] == [
        ("blitz", 1, "Ann", date(2024, 3, 9), "knockout"),
        ("blitz", 2, "Bob", date(2024, 3, 9), "knockout"),
        ("blitz", 3, "Cat", date(2024, 3, 9), "knockout"),
        ("done", 1, "Cat", date(2024, 2, 1), "final"),
        ("done", 2, "Ann", date(2024, 2, 1), "final"),
        ("done", 3, "Bob", date(2024, 2, 1), "final"),
        ("level", 1, "Bob", date(2024, 5, 2), "final"),
        ("level", 2, "Ann", date(2024, 5, 2), "final"),
        ("level_tower", 1, "Bob", date(2024, 5, 2), "top_group"),
        ("level_tower", 2, "Ann", date(2024, 5, 2), "top_group"),
        ("old", 1, "Cat", date(2024, 2, 1), "final"),
        ("old", 2, "Ann", date(2024, 2, 1), "final"),
        ("old", 3, "Bob", date(2024, 2, 1), "final"),
        ("past_season", 1, "Cat", date(2024, 2, 1), "final"),
        ("past_season", 2, "Ann", date(2024, 2, 1), "final"),
        ("past_season", 3, "Bob", date(2024, 2, 1), "final"),
        ("swiss", 1, "Ann", date(2024, 6, 3), "all_stages"),
        ("swiss", 2, "Bob", date(2024, 6, 3), "all_stages"),
        ("swiss", 3, "Cat", date(2024, 6, 3), "all_stages"),
        ("swiss_late", 1, "Cat", date(2024, 7, 2), "all_stages"),
        ("swiss_late", 2, "Ann", date(2024, 7, 2), "all_stages"),
        ("swiss_late", 3, "Bob", date(2024, 7, 2), "all_stages"),
        ("tower", 1, "Ann", date(2024, 4, 3), "top_group"),
        ("tower", 2, "Cat", date(2024, 4, 3), "top_group"),
        ("tower", 3, "Bob", date(2024, 4, 3), "top_group"),
    ]


def podiums(conn, run_id):
    """The run's worked-out podiums, by series and season, as places writes them."""
    rows = conn.execute(
        "SELECT d.series || ' ' || d.season AS season, string_agg(d.place || ' ' || p.name, ', ' ORDER BY d.place, "
        "p.name) AS podium FROM tournament_derived_podiums d JOIN players p USING (player_id) WHERE d.run_id = %s "
        "GROUP BY 1",
        (run_id,),
    ).fetchall()
    return {r["season"]: r["podium"] for r in rows}


def test_each_season_is_worked_out_by_its_own_ruleset_or_else_its_tournaments(
    conn, add_match
):
    def drawn_second(slug, season):
        """Dan beats Ann and Bob, who draw: level on points and on matches."""
        if season != "1":
            _season(conn, slug, season, "Final")
        for a, b in ((("Dan", 90), ("Ann", 80)), (("Dan", 90), ("Bob", 80)), (("Ann", 70), ("Bob", 70))):  # fmt: skip
            game_id = add_match(a, b, placed=slug, stage="Final")
            if season != "1":
                move_last_game(conn, slug, label=season, stage="Final")
            cge_group(conn, game_id, 6_000_000 + 10 * len(slug) + int(season))

    series(conn, "open", "top_group")
    series(conn, "shared", "top_group", level_places="shared")
    # The stage's tiebreaker finds nobody ahead, so only the ruleset's own can: it has none, and they share.
    series(conn, "matches", "top_group", level_places="shared", rank_by="matches", tiebreak_2p="", tiebreak_3p_plus="")  # fmt: skip
    for slug in ("open", "shared", "matches"):
        drawn_second(slug, "1")
    drawn_second("open", "2")
    conn.execute(
        "UPDATE tournaments SET ruleset_id = (SELECT ruleset_id FROM rulesets WHERE name = 'shared') "
        "WHERE label = '2' AND series_id = (SELECT series_id FROM series WHERE slug = 'open')"
    )
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    assert podiums(conn, run_id) == {
        "open 1": "1 Dan",
        "open 2": "1 Dan, 2 Ann, 2 Bob",
        "shared 1": "1 Dan, 2 Ann, 2 Bob",
        "matches 1": "1 Dan, 2 Ann, 2 Bob",
    }


def test_a_rulesets_tiebreakers_replace_the_stages(conn, add_match):
    # Ann and Bob won a game each off the other. By CGE's tiebreakers Bob's winner score puts Bob first.
    for slug, ruleset in (
        ("cges", {}),
        ("none", {"tiebreak_2p": "", "tiebreak_3p_plus": ""}),
    ):
        series(conn, slug, "top_group", level_places="shared", **ruleset)
        split_level_players(conn, slug)
        for a, b in ((("Ann", 90), ("Bob", 80)), (("Bob", 90), ("Ann", 45))):
            game_id = add_match(a, b, placed=slug, stage="Final")
            cge_group(conn, game_id, 6_500_000 + ord(slug[0]))
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    assert podiums(conn, run_id) == {
        "cges 1": "1 Bob, 2 Ann",
        "none 1": "1 Ann, 1 Bob",
    }


def test_a_cup_whose_later_season_has_played_past_it_is_finished(conn, add_match):
    # CGE keeps both cups' tournaments between stages, with the final itself finished.
    for slug, later in (("slow", date(2024, 3, 1)), ("overlapping", date(2024, 1, 1))):
        series(conn, slug, "final_stage", cge_state="between_stages")
        add_match(("Ann", 90), ("Bob", 80), placed=slug, stage="Final", day=date(2024, 2, 1))  # fmt: skip
        link_stages(conn, slug)
        conn.execute(
            "UPDATE stages SET cge_state = 'finished' WHERE cge_tournament = "
            "(SELECT cge_tournament FROM cge_tournaments WHERE name = %s)",
            (slug,),
        )
        _season(conn, slug, "2", "Round 1")
        add_match(("Cat", 90), ("Dan", 80), placed=slug, stage="Round 1", day=later)
        move_last_game(conn, slug, label="2", stage="Round 1")
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    assert podiums(conn, run_id) == {"slow 1": "1 Ann, 2 Bob"}


def test_partners_share_their_places_where_the_ruleset_places_teams(conn, add_match):
    for slug, podium in (("pairs", "teams"), ("alone", "none")):
        series(conn, slug, podium, cge_state="finished")
        for stage, day, (a, b, c, d) in (("Semi-finals", 1, ("Ann", "Bob", "Cat", "Dan")),
                                         ("Semi-finals", 1, ("Eve", "Fay", "Gus", "Hal")),
                                         ("Final", 2, ("Eve", "Fay", "Ann", "Bob"))):  # fmt: skip
            add_match((a, 200), (c, 100), (d, 100), (b, 200), placed=slug, stage=stage, day=date(2024, 1, day))  # fmt: skip
        link_stages(conn, slug)
    conn.execute(
        "WITH g AS (INSERT INTO series (slug, name, is_group, teams) VALUES ('duos', 'Duos', true, true) "
        "RETURNING series_id) UPDATE series SET parent_id = g.series_id FROM g WHERE slug IN ('pairs', 'alone')"
    )
    conn.commit()
    run_id = new_run(conn)

    derive_podiums(conn=conn, run_id=run_id)

    assert podiums(conn, run_id) == {"pairs 1": "1 Eve, 1 Fay, 2 Ann, 2 Bob"}

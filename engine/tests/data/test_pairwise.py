from datetime import date

import pytest

from tta_ratings_engine.data.pairwise import expand_pairwise, pairs_of


@pytest.mark.parametrize(
    ("players", "places", "cultures", "outcomes", "want"),
    [
        pytest.param(
            ["Alice", "Bob"],
            [1, 2],
            [120, 90],
            None,
            [("Alice", "Bob", 120, 90, 1.0, 1.0)],
            id="two players",
        ),
        pytest.param(
            ["A", "B", "C"],
            [3, 2, 1],
            [10, 20, 30],
            None,
            [
                ("A", "B", 10, 20, 0.0, 0.5),
                ("A", "C", 10, 30, 0.0, 0.5),
                ("B", "C", 20, 30, 0.0, 0.5),
            ],
            id="three players",
        ),
        pytest.param(
            ["A", "B", "C", "D"],
            [2, 3, 3, 1],
            [40, 30, 30, 50],
            None,
            [
                ("A", "B", 40, 30, 1.0, 0.333333333),
                ("A", "C", 40, 30, 1.0, 0.333333333),
                ("A", "D", 40, 50, 0.0, 0.333333333),
                ("B", "C", 30, 30, 0.5, 0.333333333),
                ("B", "D", 30, 50, 0.0, 0.333333333),
                ("C", "D", 30, 50, 0.0, 0.333333333),
            ],
            id="four players, a shared place draws",
        ),
        pytest.param(["A"], [1], [10], None, [], id="one player, no pairs"),
        pytest.param(
            ["A", "Unknown player", "B"],
            [1, 3, 2],
            [50, 0, 40],
            None,
            [
                ("A", "Unknown player", 50, 0, 1.0, 0.5),
                ("A", "B", 50, 40, 1.0, 0.5),
                ("Unknown player", "B", 0, 40, 0.0, 0.5),
            ],
            id="no name is reserved: Unknown player is a player like any other",
        ),
        pytest.param(
            ["A", "B", "C", "D"],
            [1, 2, 3, 3],
            [50, 40, 0, 0],
            ["finished", "finished", "timed_out", "timed_out"],
            [
                ("A", "B", 50, 40, 1.0, 0.333333333),
                ("A", "C", 50, 0, 1.0, 0.333333333),
                ("A", "D", 50, 0, 1.0, 0.333333333),
                ("B", "C", 40, 0, 1.0, 0.333333333),
                ("B", "D", 40, 0, 1.0, 0.333333333),
            ],
            id="two players who both timed out make no pair",
        ),
    ],
)
def test_a_game_is_a_pair_for_each_two_seats_weighted_by_its_size(
    players, places, cultures, outcomes, want
):
    got = [
        (a, b, sa, sb, out, round(w, 9))
        for a, b, sa, sb, out, w in pairs_of(players, places, cultures, outcomes)
    ]

    assert got == want


def in_ranking(conn, slug):
    """Puts test series slug in the community ranking."""
    conn.execute(
        "INSERT INTO ranking_series (ranking_id, series_id) "
        "SELECT community_ranking(), series_id FROM series WHERE slug = %s",
        (slug,),
    )


def test_expand_pairwise_writes_the_pairs_of_the_games_its_ranking_rates(
    conn, add_match, run_id
):
    three = add_match(("A", 10), ("B", 20), ("C", 30))
    unranked = add_match(("A", 10), ("B", 20), day=date(2023, 5, 17), tournament="Cup", eligible=False)  # fmt: skip
    # Left out: a game never played, one in no tournament, one in a series outside the ranking, one in a
    # tournament that is not rated, and one of a player count its series does not rate.
    add_match(("A", 10), ("B", 5), state="never_played")
    add_match(("A", 10), ("B", 5), placed=None)
    add_match(("A", 10), ("B", 5), placed="elsewhere")
    add_match(("A", 10), ("B", 5), placed="friendlies")
    in_ranking(conn, "friendlies")
    conn.execute(
        "UPDATE tournaments t SET rated = false FROM series s WHERE s.series_id = t.series_id AND s.slug = 'friendlies'"
    )
    add_match(("A", 10), ("B", 5), placed="trios")
    in_ranking(conn, "trios")
    conn.execute("UPDATE series SET rated_player_counts = '{3,4}' WHERE slug = 'trios'")

    written = expand_pairwise(conn, run_id)

    pairs = conn.execute(
        "SELECT match_id, date, tournament, player_count, glicko_eligible FROM pairwise_matches "
        "WHERE run_id = %s ORDER BY pairwise_id",
        (run_id,),
    ).fetchall()
    assert written == 4
    # An ineligible game stays ineligible in its pairs, which keep its date and tournament.
    assert [tuple(p.values()) for p in pairs] == [
        (unranked, date(2023, 5, 17), "Cup", 2, False),
        *[(three, date(2024, 1, 1), "T", 3, True)] * 3,
    ]
    # The table is analysed, or the models' first queries are planned for an empty one.
    assert conn.execute("SELECT reltuples FROM pg_class WHERE relname = 'pairwise_matches'").fetchone()["reltuples"] == 4  # fmt: skip

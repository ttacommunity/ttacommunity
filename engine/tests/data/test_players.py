from tta_ratings_engine.data.players import Player


def test_players_sort_by_name_whatever_their_ids():
    assert sorted([Player("cat", 1), Player("Ann", 3), Player("bob", 2)]) == [
        Player("Ann", 3),
        Player("bob", 2),
        Player("cat", 1),
    ]

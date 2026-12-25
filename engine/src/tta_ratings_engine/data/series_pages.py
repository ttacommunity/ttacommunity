"""The series-page figures that are not league standings: each catalogue tournament's and group's game and
edition counts, and the World Championship, Grand Slams and Ladders boards.

Ported from upstream's hall_of_fame.py (derive_world_championship_trophyboard, derive_grand_slams_trophyboard,
derive_ladders_trophyboard), reading matches placed by the catalogue, recorded placements and cup podiums.
"""

from collections import defaultdict
from typing import Any

from tta_ratings_engine.data.seats import by_place, seats_of

PLACES = ("gold", "silver", "bronze")
LABELS = ("Champion", "Runner-Up", "3rd Place")


def _children(catalogue) -> dict[str | None, list[dict]]:
    """Returns the catalogue's tournaments and groups by the slug of the group holding them (None: no group)."""
    kids: dict[str | None, list[dict]] = defaultdict(list)
    for n in catalogue:
        kids[n["parent"]].append(n)
    return kids


def tournaments_in(catalogue, group: str) -> set[str]:
    """Returns the slugs of the tournaments the catalogue places in group, at any depth; none for a tournament.

    catalogue holds each tournament and group: its slug, kind, is_group and its group's slug (parent).
    """
    kids = _children(catalogue)
    got: set[str] = set()
    todo = [group]
    while todo:
        for n in kids.get(todo.pop(), []):
            if n["is_group"]:
                todo.append(n["slug"])
            else:
                got.add(n["slug"])
    return got


def circuit_figures(catalogue, seasons, rows, dates) -> dict[str, tuple[int, int]]:
    """Returns each catalogue tournament's and group's (games, editions), leaving out those with neither.

    catalogue is as tournaments_in reads it; seasons are each catalogue season's series slug and label; rows are
    the played games, placed by catalogue_slug and catalogue_season; dates map (series, season number) to a
    recorded finish date. A tournament's games are its played games, a group's those of every tournament in it.
    A tournament's editions are its seasons with a played game or a finish date; a series group's, its
    tournaments and groups that have an edition; any other group's, the sum of its tournaments' and groups'.
    """
    games: dict[str, int] = defaultdict(int)
    held: dict[str, set[str]] = defaultdict(set)
    for r in rows:
        if r.get("catalogue_slug") is not None:
            games[r["catalogue_slug"]] += 1
            held[r["catalogue_slug"]].add(r["catalogue_season"])
    for s in seasons:
        if s["season"].isdigit() and (s["series"], int(s["season"])) in dates:
            held[s["series"]].add(s["season"])
    kids = _children(catalogue)
    got: dict[str, tuple[int, int]] = {}

    def figure(n) -> tuple[int, int]:
        if not n["is_group"]:
            mine = (games[n["slug"]], len(held[n["slug"]]))
        else:
            inner = [figure(k) for k in kids.get(n["slug"], [])]
            played = sum(g for g, _ in inner)
            if n["kind"] == "series":
                mine = (played, sum(1 for _, e in inner if e > 0))
            else:
                mine = (played, sum(e for _, e in inner))
        if mine != (0, 0):
            got[n["slug"]] = mine
        return mine

    for n in kids.get(None, []):
        figure(n)
    return got


def _board_row(player, medals, **extra):
    return {"player": player, **medals, **extra}


def worlds_board(placements) -> list[dict]:
    """Returns the World Championship board from its recorded placements.

    Most golds, silvers and bronzes first, the latest champion first among
    equals, as upstream lists it. A World Champion's title is WC, any other
    medallist's GM.
    """
    medals: defaultdict[str, dict[str, int]] = defaultdict(
        lambda: {"gold": 0, "silver": 0, "bronze": 0, "latest": 0}
    )
    for p in placements:
        if p["place"] <= 3:
            m = medals[p["player"]]
            m[PLACES[p["place"] - 1]] += 1
            m["latest"] = max(m["latest"], p["season"])
    order = sorted(
        medals.items(),
        key=lambda kv: (-kv[1]["gold"], -kv[1]["silver"], -kv[1]["bronze"], -kv[1]["latest"], kv[0]),
    )  # fmt: skip
    return [
        _board_row(
            p,
            {k: m[k] for k in PLACES},
            title="WC" if m["gold"] else "GM",
            points=100.0 * m["gold"] + 50.0 * m["silver"] + 25.0 * m["bronze"],
        )
        for p, m in order
    ]


def _players(r):
    """Returns a game's players and cultures, best place first."""
    return [(s.player, s.culture) for s in by_place(seats_of(r)) if s.player]


def cup_podiums(recorded, worked, admin) -> list[dict]:
    """Returns each cup season's podium rows: admin's where it set one, else the recorded one, else the one the run
    worked out. Each row holds its cup, season, final, finished, place and player, as grand_slams_board reads."""
    set_in_admin = {(r["cup"], r["season"]) for r in admin}
    held = set_in_admin | {(r["cup"], r["season"]) for r in recorded}
    return [
        *admin,
        *(r for r in recorded if (r["cup"], r["season"]) not in set_in_admin),
        *(r for r in worked if (r["cup"], r["season"]) not in held),
    ]


def grand_slams_board(podiums, names, cups) -> list[dict]:
    """Returns the Grand Slams & Cups board from every year's podium (cup_podiums) of the cups whose slugs are cups.

    podiums are rows of cup, season, final, finished, place and player; names map a
    cup's slug to its name. Ordered by golds, silvers, bronzes, then name. Each
    player's details are their first two honours, by the day each final finished.
    """
    trophies: dict[str, dict[str, Any]] = {}
    for p in sorted(
        podiums, key=lambda p: (p["finished"], p["cup"], p["final"], p["place"])
    ):
        if p["cup"] not in cups:
            continue
        season = (
            f"S{p['season']}"
            if p["season"].isdigit() and len(p["season"]) < 4
            else p["season"]
        )
        final = f" ({p['final']})" if p["final"] else ""
        t = trophies.setdefault(
            p["player"], {"gold": 0, "silver": 0, "bronze": 0, "cups": []}
        )
        t[PLACES[p["place"] - 1]] += 1
        t["cups"].append(
            f"{names.get(p['cup'], p['cup'])} {season}{final} {LABELS[p['place'] - 1]}"
        )
    board = [
        _board_row(p, {k: t[k] for k in PLACES}, details=", ".join(t["cups"][:2]))
        for p, t in trophies.items()
    ]
    return sorted(
        board, key=lambda b: (-b["gold"], -b["silver"], -b["bronze"], b["player"])
    )


def ladders_board(rows, ladders) -> list[dict]:
    """Returns the ladders board: the 15 players with most wins in the games of the tournaments whose slugs are ladders.

    Players of 30 games or more; most wins first, then win rate. rows are in match_id order.
    """
    stats: dict[str, dict[str, int]] = {}
    for r in rows:
        if r.get("catalogue_slug") not in ladders:
            continue
        players = _players(r)
        if not players:
            continue
        for p, _ in players:
            stats.setdefault(p, {"games": 0, "wins": 0})["games"] += 1
        stats[players[0][0]]["wins"] += 1
    board = [
        _board_row(p, {}, games=s["games"], wins=s["wins"],
                   win_rate=round(100.0 * s["wins"] / s["games"], 1))
        for p, s in stats.items()
        if s["games"] >= 30
    ]  # fmt: skip
    return sorted(board, key=lambda b: (b["wins"], b["win_rate"]), reverse=True)[:15]


# The circuits whose titles make the Hall of Fame's all-time table, in the
# order upstream reads their boards.
MAJOR_CIRCUITS = {
    "worlds": "world_titles",
    "international": "international_titles",
    "intermezzo": "intermezzo_titles",
    "royal_league": "royal_league_titles",
}


def legends(boards: dict[str, list[dict]], shown: int = 25) -> list[dict]:
    """Returns upstream's all-time major circuits table from the four circuits' boards.

    Each player's titles are their golds in each circuit; medals are summed
    across them. A player needs a title or two medals. Ordered by titles,
    World titles, golds, silvers, bronzes and medals, ties first seen first.
    """
    got: dict[str, dict[str, Any]] = {}
    for series, title_key in MAJOR_CIRCUITS.items():
        for b in boards.get(series, []):
            row = got.setdefault(
                b["player"],
                {"player": b["player"], **dict.fromkeys(MAJOR_CIRCUITS.values(), 0),
                 "gold": 0, "silver": 0, "bronze": 0},
            )  # fmt: skip
            row[title_key] += b["gold"]
            for m in PLACES:
                row[m] += b[m]

    def titles(r):
        return sum(r[t] for t in MAJOR_CIRCUITS.values())

    def medals(r):
        return r["gold"] + r["silver"] + r["bronze"]

    kept = [r for r in got.values() if titles(r) > 0 or medals(r) >= 2]
    kept.sort(
        key=lambda r: (titles(r), r["world_titles"], r["gold"], r["silver"], r["bronze"], medals(r)),
        reverse=True,
    )  # fmt: skip
    return kept[:shown]

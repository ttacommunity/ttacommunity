"""The chips of a tournament played for them: each player's total after every stage, what they have in play and who is
out, worked out from its games by the tournament's own rules."""

import re
from collections import defaultdict
from collections.abc import Sequence
from typing import NamedTuple

from tta_ratings_engine.data.db import DictConnection, require_running
from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.points_tables import _COUNTED
from tta_ratings_engine.data.seats import SEAT_COLUMNS, Seat, seats_of


class Stake(NamedTuple):
    """A table's buy-in, and the chips a player needs to sit at it."""

    buy_in: int
    needs: int


class Cup(NamedTuple):
    """A tournament's chip rules: the chips everyone starts with, each stage's stakes by the word its tables' names
    start with ('' for any name), the stages after which cashback is paid, the stage whose players all play for
    places rather than to go on, and the share of the pool each place wins, by players at the table."""

    start: int
    stakes: dict[int, dict[str, Stake]]
    cashback_after: frozenset[int]
    finals: int
    pays: dict[int, tuple[float, ...]]


POKER_CUP = Cup(
    start=2500,
    stakes={
        1: {"low": Stake(1000, 1000)},
        2: {"nano": Stake(1100, 1100), "low": Stake(1300, 2500), "mid": Stake(1600, 3400)},
        3: {"nano": Stake(1200, 1200), "low": Stake(1400, 2700), "mid": Stake(1700, 3700), "high": Stake(2100, 5200)},
        4: {"nano": Stake(1300, 1300), "low": Stake(1600, 3100), "mid": Stake(1900, 4350), "high": Stake(2300, 6050)},
        5: {"nano": Stake(1500, 1500), "low": Stake(2000, 3750), "mid": Stake(2900, 5200), "high": Stake(3800, 7400)},
        6: {"nano": Stake(1750, 1750), "low": Stake(2400, 3600), "mid": Stake(3300, 6500), "high": Stake(4300, 9400)},
        7: {"low": Stake(3200, 3200), "mid": Stake(4400, 6250), "high": Stake(5800, 12300)},
        8: {"mid": Stake(6500, 6500), "high": Stake(8400, 14500)},
        9: {"high": Stake(10000, 13650)},
        10: {"": Stake(12000, 24000)},
        11: {"": Stake(12000, 0)},
    },
    cashback_after=frozenset({3, 6, 9}),
    finals=10,
    pays={4: (0.6, 0.3, 0.1, 0.0), 3: (0.7, 0.3, 0.0), 2: (1.0, 0.0)},
)  # fmt: skip

# The tournaments played for chips, by CGE's id.
CUPS = {6051: POKER_CUP}


class Table(NamedTuple):
    """A table of a stage: its name, who sits at it, and its games that are over (none while it is being played)."""

    stage: int
    name: str
    players: Sequence[Player]
    games: Sequence[list[Seat]]


class Line(NamedTuple):
    """A player in a stage, as chip_counts of the migrations describes one: chips and place are None where a stake
    could not be read."""

    stage: int
    player: Player
    place: int | None
    chips: float | None
    cashback: float
    in_play: int | None
    pot: int | None
    out: str | None
    finished: bool


def chip_counts(cup: Cup, tables: Sequence[Table]) -> list[Line]:
    """Returns every player of every stage, a stage at a time and by place in it. A stage is over when all its tables
    are, or when a later one has started."""
    bank: dict[Player, float | None] = {}
    cash: defaultdict[Player, float] = defaultdict(float)
    stages = sorted({t.stage for t in tables})
    lines: list[Line] = []
    for n, stage in enumerate(stages):
        later = stages[n + 1] if n + 1 < len(stages) else None
        here = [t for t in tables if t.stage == stage]
        seated = _seated(here)
        for q in seated:
            had = bank.get(q, cup.start)
            bank[q] = None if had is None else max(had, _cheapest(cup, stage))
        staked: defaultdict[Player, int] = defaultdict(int)
        pots: defaultdict[Player, int] = defaultdict(int)
        timed_out: set[Player] = set()
        for t in here:
            stake = _stake(cup, t)
            if stake is None:
                bank.update(dict.fromkeys(_seated([t]), None))
            elif not t.games:
                for q in t.players:
                    staked[q] += stake.buy_in
                    pots[q] += stake.buy_in * len(t.players)
            for seats in t.games:
                timed_out.update(s.player for s in seats if s.outcome == "timed_out")
                if stake is not None:
                    _settle(cup, stage, stake.buy_in, seats, bank, cash)
        over = later is not None or all(t.games for t in here)
        if over and stage in cup.cashback_after:
            for q in seated - timed_out:
                had = bank[q]
                bank[q] = None if had is None else had + _whole(cash[q])
            cash.clear()
        next_up = _seated([t for t in tables if t.stage == later])
        places = _places({q: bank[q] for q in seated}, timed_out)
        for q in sorted(seated, key=lambda q: (places[q] or len(seated) + 1, q)):
            had = bank[q]
            if q in timed_out:
                out = "timed_out"
            elif later is None or stage >= cup.finals or q in next_up:
                out = None
            else:
                out = "too_few_chips" if had is not None and had < _cheapest(cup, later) else "not_seated"  # fmt: skip
            lines.append(Line(stage, q, places[q], had, round(cash[q], 2), staked.get(q), pots.get(q), out, over))  # fmt: skip
    return lines


def _seated(tables: Sequence[Table]) -> set[Player]:
    """Returns everyone at the tables: who was seated there, and who played."""
    return {q for t in tables for q in t.players} | {
        s.player for t in tables for seats in t.games for s in seats
    }


def _stake(cup: Cup, t: Table) -> Stake | None:
    """Returns the stake a table's name says it has, None where it says none we know."""
    stakes = cup.stakes.get(t.stage, {})
    word = re.match(r"[a-z]*", t.name.strip().lower())
    return stakes.get(word[0] if word else "", stakes.get(""))


def _cheapest(cup: Cup, stage: int) -> int:
    """Returns the chips a stage's cheapest table needs."""
    return min((s.needs for s in cup.stakes.get(stage, {}).values()), default=0)


def _settle(
    cup: Cup,
    stage: int,
    buy_in: int,
    seats: list[Seat],
    bank: dict[Player, float | None],
    cash: defaultdict[Player, float],
) -> None:
    """Takes a game's buy-ins from bank and pays out its pool, players level sharing the prizes of their places. Who
    resigned or timed out wins nothing, whatever their place. Until the finals it adds to cash: a tenth of the buy-in
    for the winner, for the others as much less as their culture is, a twentieth at least, to the cent; nothing for a time-out."""
    pays = cup.pays.get(len(seats))
    best = max((s.culture for s in seats if s.outcome == "finished"), default=0.0)
    for s in seats:
        had = bank[s.player]
        if had is None or pays is None:
            bank[s.player] = None
            continue
        level = sum(o.place == s.place for o in seats)
        prize = sum(pays[s.place - 1 : s.place - 1 + level]) / level
        won = _whole(buy_in * len(seats) * prize) if s.outcome == "finished" else 0
        bank[s.player] = had - buy_in + won
        if stage < cup.finals and s.outcome != "timed_out":
            share = s.culture / best if s.outcome == "finished" and best else 0.0
            cash[s.player] += round(buy_in * max(0.05, 0.1 * share), 2)


def _whole(chips: float) -> int:
    """Returns chips to the nearest whole chip, a half up."""
    return int(round(chips, 6) + 0.5)


def _places(
    chips: dict[Player, float | None], timed_out: set[Player]
) -> dict[Player, int | None]:
    """Returns each player's place by chips, shared when level, those who timed out after the others; None without
    chips."""
    keys = {q: (q in timed_out, -had) for q, had in chips.items() if had is not None}
    order = sorted(keys.values())
    return {q: order.index(keys[q]) + 1 if q in keys else None for q in chips}


def _table_rows(conn: DictConnection) -> list[dict]:
    """Returns the tables of every tournament played for chips, one row a game that is over and one for a table with
    none."""
    return conn.execute(
        f"""
        SELECT gr.cge_tournament, gr.cge_stage_number AS stage, gr.group_id, gr.stage_id, st.tournament_id,
               coalesce(gr.cge_name, gr.name) AS name, at.names, at.ids, m.game_id, {SEAT_COLUMNS}
        FROM groups gr JOIN stages st USING (stage_id)
        CROSS JOIN LATERAL (
            SELECT coalesce(array_agg(p.name ORDER BY p.player_id), '{{}}') AS names, coalesce(array_agg(p.player_id ORDER BY p.player_id), '{{}}') AS ids
            FROM group_members g JOIN players p USING (player_id) WHERE g.group_id = gr.group_id) at
        LEFT JOIN game_lines m ON m.group_id = gr.group_id AND {_COUNTED}
        WHERE gr.cge_tournament = ANY(%s)
        ORDER BY gr.cge_tournament, stage, gr.group_id, m.game_id
        """,
        (list(CUPS),),
    ).fetchall()


def _tables_of(rows: Sequence[dict]) -> list[Table]:
    """Returns the tables of one tournament from its rows (_table_rows'), leaving out one with nobody at it."""
    tables: dict[int, Table] = {}
    for r in rows:
        games = [] if r["game_id"] is None else [seats_of(r)]
        if r["group_id"] in tables:
            t = tables[r["group_id"]]
            tables[r["group_id"]] = t._replace(games=[*t.games, *games])
        elif r["ids"] or games:
            players = [Player(n, i) for n, i in zip(r["names"], r["ids"], strict=True)]
            tables[r["group_id"]] = Table(r["stage"], r["name"], players, games)
    return list(tables.values())


def derive_chip_counts(*, conn: DictConnection, run_id: int) -> None:
    """Replaces the run's chip counts, in one committed transaction. Raises RunNotRunning unless the run is
    running."""
    with conn.transaction():
        require_running(conn, run_id)
        rows = _table_rows(conn)
        conn.execute("DELETE FROM chip_counts WHERE run_id = %s", (run_id,))
        with (
            conn.cursor() as cur,
            cur.copy(
                "COPY chip_counts (run_id, tournament_id, stage_id, player_id, place, chips, cashback, in_play, pot, out, finished) "
                "FROM STDIN"
            ) as copy,
        ):
            for cge_tournament, cup in CUPS.items():
                own = [r for r in rows if r["cge_tournament"] == cge_tournament]
                at = {r["stage"]: (r["tournament_id"], r["stage_id"]) for r in own}
                for x in chip_counts(cup, _tables_of(own)):
                    copy.write_row((run_id, *at[x.stage], x.player.id, x.place, x.chips, x.cashback, x.in_play, x.pot, x.out,
                                    x.finished))  # fmt: skip
        conn.execute("ANALYZE chip_counts")

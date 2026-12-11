"""Each player's tournament achievements for a run: the medal summary from the
four major circuits' boards, and the records their achievements page lists.

Ported from upstream's hall_of_fame.py (sync_tournament_achievements) and
parse_tournaments.py (parse_all_tournaments), reading the run's standings and
the recorded facts instead of spreadsheets. The records keep upstream's rules.
"""

import re
from collections import defaultdict
from typing import Any

from tta_ratings_engine.data.players import Player
from tta_ratings_engine.data.seats import by_place, seats_of

PLACES = ("gold", "silver", "bronze")
CAREER = "Career / All-Time"
# Each league's name, and its career division and season details, on the sheet rows.
SHEETS = {
    "international": ("International Championship", "Grandmaster / Hall of Fame", "International Championship Standing"),
    "intermezzo": ("Intermezzo Championship", "Hall of Fame", "Intermezzo Standing"),
}  # fmt: skip
RL_PLACES = (
    ("Gold Medal", "Royal League Emperor Division Winner"),
    ("Silver Medal", "Royal League Emperor Division Runner-up"),
    ("Bronze Medal", "Royal League Emperor Division 3rd Place"),
)
LADDER_WORDS = ("ladder", "tcl", "mercurial", "sodium")


def player_achievements(
    boards: dict[str, list[dict]], worlds: dict[tuple[int, Player], int]
) -> list[dict]:
    """Returns each player's titles, medals and featured accolades.

    boards maps a series to its board rows (player, gold, silver,
    bronze); worlds maps (year, player) to a World Championship place. A
    player with no title and no medal is left out.
    """
    got: dict[Player, dict[str, Any]] = {}

    def row(p):
        return got.setdefault(p, {
            "player": p, "world_titles": 0, "international_titles": 0, "intermezzo_titles": 0,
            "royal_league_titles": 0, "gold": 0, "silver": 0, "bronze": 0, "accolades": [],
        })  # fmt: skip

    for b in boards.get("worlds", []):
        r = row(b["player"])
        years = {place: sorted((y for (y, p), pl in worlds.items() if p == b["player"] and pl == place),
                               reverse=True) for place in (1, 2)}  # fmt: skip
        r["world_titles"] += b["gold"]
        for m in PLACES:
            r[m] += b[m]
        r["accolades"] += [f"{y} World Champion" for y in years[1]] if b["gold"] else []
        r["accolades"] += (
            [f"{y} Vice-Champion" for y in years[2]] if b["silver"] else []
        )
    for series, titles, champion in (
        ("international", "international_titles", "International Champion"),
        ("intermezzo", "intermezzo_titles", "Intermezzo Champion"),
        ("royal_league", "royal_league_titles", "Royal League Emperor Champion"),
    ):
        for b in boards.get(series, []):
            r = row(b["player"])
            r[titles] += b["gold"]
            for m in PLACES:
                r[m] += b[m]
            if b["gold"]:
                r["accolades"].append(f"{b['gold']}x {champion}")
    kept = [r for r in got.values() if r["gold"] + r["silver"] + r["bronze"] > 0]
    for r in kept:
        r["accolades"] = r["accolades"][:6]
    return kept


# Tournaments recorded from the catalogue rather than from match names, as editions of stages.
CATALOGUE_RECORDS = frozenset({"slow_burn"})


def record_key(row) -> tuple[str, str, str]:
    """Returns a match's record tournament, season and division: from the catalogue for CATALOGUE_RECORDS
    ("Slow Burn 1 (2024)", its stage, its group), else read from its name as upstream does."""
    if row.get("catalogue_slug") in CATALOGUE_RECORDS:
        stage = row["catalogue_stage"] or row["catalogue_season"]
        return (
            f"{row['catalogue_name']} {row['catalogue_season']}",
            stage,
            row.get("group_label") or stage,
        )
    tourney, season, division = campaign(row["tournament"])
    if division == "Division" and row.get("group_label"):
        division = row["group_label"]
    return tourney, season, division


def campaign(name: str) -> tuple[str, str, str]:
    """Returns the tournament, season and division upstream reads from a match name."""
    if not name:
        return ("Unknown Tournament", "Season", "Main")
    s = name.strip()
    s = re.sub(r"[\s\-_]+game\s*\d+.*$", "", s, flags=re.IGNORECASE)
    s = re.sub(r"[\s\-_]+g\d+.*$", "", s, flags=re.IGNORECASE)
    s = s.strip(" -_")
    for pattern, tournament, default in (
        (
            r"International\s+S(\d+)(?:\s*-\s*(.*))?",
            "International Championship",
            "Division",
        ),
        (
            r"Intermezzo\s+S(\d+)(?:\s*-\s*(.*))?",
            "Intermezzo Championship",
            "Division",
        ),
        (r"RL_s0?(\d+)(?:\s*-\s*(.*))?", "Royal League", "Division"),
    ):
        m = re.match(pattern, s, re.IGNORECASE)
        if m:
            return (tournament, f"Season {m.group(1)}", m.group(2) or default)
    m = re.match(
        r"Worlds\s+(\d+)(?:\s*[-–]\s*)?(stage\s*\d+)?(?:\s*[-–]\s*(.*))?",
        s,
        re.IGNORECASE,
    )
    if m:
        stage = m.group(2) or "Championship"
        return (f"World Championship {m.group(1)}", stage.title(), m.group(3) or stage)
    # Upstream files NL_s under Sodium Ladder and calls DC_s "Diamond Cup"; here they are their own tournaments.
    for pattern, tournament, default in (
        (
            r"(?:Mercurial\s+Season|ML_[sr])\s*0?(\d+)(?:\s*-\s*(.*))?",
            "Mercurial Ladder",
            "Ladder Division",
        ),
        (
            r"(?:Sodium\s+Season|Sodium\s+Ladder\s+Season)\s*0?(\d+)(?:\s*-\s*(.*))?",
            "Sodium Ladder",
            "Ladder Division",
        ),
        (r"NL_s0?(\d+)(?:\s*-\s*(.*))?", "Nations League", "Division"),
        (
            r"(?:PL_s|Premier\s+League\s+)0?(\d+)(?:\s*-\s*(.*))?",
            "Premier League",
            "Division",
        ),
        (r"DC_s0?(\d+)(?:\s*-\s*(.*))?", "Duel Curve", "Division"),
        (r"Slow\s+Burn\s*S?0?(\d+)(?:\s*-\s*(.*))?", "Slow Burn", "Division"),
        (r"Eiffel\s+Tower\s+S(\d+)(?:\s*-\s*(.*))?", "Eiffel Tower Cup", "Division"),
    ):
        m = re.match(pattern, s, re.IGNORECASE)
        if m:
            return (tournament, f"Season {int(m.group(1))}", m.group(2) or default)
    for pattern, tournament in (
        (
            r"Survivors\s+Cup\s+(\d+)(?:\s+Stage\s+(\d+))?(?:\s*-\s*(.*))?",
            "Survivors Cup",
        ),
        (
            r"Leaderboard\s+Trophy\s+(\d+)(?:\s+Stage\s+(\d+))?(?:\s*-\s*(.*))?",
            "Leaderboard Trophy",
        ),
    ):
        m = re.match(pattern, s, re.IGNORECASE)
        if m:
            year, stage, sub = m.groups()
            stage_part = f"Stage {stage}" if stage else None
            division = " - ".join(p for p in (stage_part, sub) if p) or "Championship"
            return (tournament, year, division)
    parts = [p.strip() for p in s.split(" - ") if p.strip()]
    if len(parts) >= 2:
        return (parts[0], parts[1], parts[2] if len(parts) > 2 else "Main")
    return (s, "Tournament", "Main")


def finish_date(
    tournament: str,
    season: str,
    fallback: str | None,
    dates: dict[tuple[str, int], str],
) -> str:
    """Returns a league season's finish date, else fallback, else "" (undated)."""
    for word, series in (("International", "international"), ("Intermezzo", "intermezzo"),
                         ("Royal League", "royal_league")):  # fmt: skip
        if word in tournament:
            m = re.search(r"Season\s+(\d+)", season)
            if m and (series, int(m.group(1))) in dates:
                return dates[(series, int(m.group(1)))]
            break
    return fallback or ""


def _medal(place: int) -> str | None:
    return PLACES[place - 1] if place <= 3 else None


def _counted(n: int, one: str, many: str) -> str:
    """Return n with its noun, singular for one: "1 match", "2 matches"."""
    return f"{n} {one if n == 1 else many}"


def _pct(wins: int, games: int) -> float:
    return round(wins / max(1, games) * 100.0, 1)


def _ordinal(n: int) -> str:
    """Returns n as an English ordinal: 1st, 2nd, 3rd, 4th, 11th, 21st."""
    end = "th" if 10 <= n % 100 <= 20 else {1: "st", 2: "nd", 3: "rd"}.get(n % 10, "th")
    return f"{n}{end}"


def _worlds_rows(official, dates):
    """Returns the World Championship podium rows; a place is out of its final's field where a row gives one."""
    champions = {
        season: p["player"]
        for (series, season, _), placed in official.items()
        if series == "worlds"
        for p in placed
        if p["place"] == 1
    }
    reigning = max(champions.keys(), default=None)
    rows, keys = [], {}
    finals = sorted(
        (
            (season, division, placed)
            for (series, season, division), placed in official.items()
            if series == "worlds"
        ),
        key=lambda sp: sp[0],
    )
    for year, division, placed in finals:
        for p in sorted(placed, key=lambda x: x["place"]):
            place = p["place"]
            name = p["player"]
            if place == 1:
                title = (
                    "Reigning World Champion" if year == reigning else "World Champion"
                )
                points = "Gold Medal & World Title"
                medal = "gold"
                details = f"Through the Ages World Championship {year} Winner & {title}"
            elif place == 2:
                points = "Silver Medal & Vice-Champion"
                medal = "silver"
                details = f"Through the Ages World Championship {year} Runner-up & Vice-Champion"
            elif place == 3:
                points = "Bronze Medal"
                medal = "bronze"
                details = f"Through the Ages World Championship {year} 3rd Place"
            else:
                points = ""
                medal = None
                details = f"Through the Ages World Championship {year} {_ordinal(place)} Place"
            rec = {
                "player": name,
                "tournament": "World Championship",
                "season": str(year),
                "division": "Championship Final",
                "placement": f"{place} / {p['field']}"
                if p.get("field")
                else str(place),
                "points": points,
                "medal": medal,
                "details": details,
                "finish_date": dates.get(("worlds", year), ""),
                "career": False,
                "series": "worlds",
                "series_division": division,
            }
            rows.append(rec)
            for key in (
                (name, "World Championship", str(year)),
                (name, f"World Championship {year}", "Championship"),
                (name, f"World Championship {year}", str(year)),
            ):
                keys[key] = rec
    return rows, keys


def _sheet_rows(series, top, standings, official, boards, dates):
    """Returns a league's rows: a career row and one row per top-division season for each player.

    A season ranks its players by their verified division standings place, so rows agree with medal boards.
    """
    tournament, career_division, standing = SHEETS[series]
    season_recs, season_points = {}, {}
    seasons = defaultdict(list)
    combined = {**standings, **official}
    for (s, season, division), placed in sorted(combined.items()):
        if s == series and division in top:
            total = len(placed)
            for p in placed:
                name = p["player"]
                seasons[season].append(name)
                rank = p["place"]
                points = p["points"] or 0.0
                details = f"Season {season} {standing} ({rank} of {total})"
                if p.get("games") and p.get("placings"):
                    wins = p["placings"][0]
                    n = p["games"]
                    pct = _pct(wins, n)
                    details += f" • Record: {wins}W - {n - wins}L ({pct}% win rate)"
                rec = {
                    "player": name,
                    "tournament": tournament,
                    "season": f"Season {season}",
                    "division": division,
                    "placement": f"{rank} / {total}",
                    "points": f"{points:g} pts",
                    "medal": None if p.get("shared") else _medal(rank),
                    "details": details,
                    "finish_date": dates.get((series, season), ""),
                    "career": False,
                    "series": series,
                    "series_division": division,
                }
                season_recs[(name, season)] = rec
                season_points[(name, season)] = points

    career: defaultdict[Player, dict[str, float]] = defaultdict(
        lambda: {"gold": 0, "silver": 0, "bronze": 0, "points": 0.0, "seasons": 0}
    )
    for name, season in season_recs:
        career[name]["points"] += season_points[(name, season)]
        career[name]["seasons"] += 1
    for b in boards.get(series, []):
        career[b["player"]].update({m: b[m] for m in PLACES})
    order = sorted(career, key=lambda p: (-career[p]["gold"], -career[p]["silver"], -career[p]["bronze"],
                                          -career[p]["points"], p))  # fmt: skip

    rows, keys = [], {}
    for p in order:
        c = career[p]
        first = next((m for m in PLACES if c[m] > 0), None)
        rows.append({"player": p, "tournament": tournament, "season": f"Career ({c['seasons']} seasons)",
                     "division": career_division,
                     "placement": f"{c['gold']}x 1st, {c['silver']}x 2nd, {c['bronze']}x 3rd",
                     "points": f"{c['points']:g} pts", "medal": first,
                     "details": f"Participated in {c['seasons']} seasons, total score: {c['points']:g} pts",
                     "finish_date": CAREER, "career": True, "series": None, "series_division": None})  # fmt: skip
        for season in sorted(s for s in seasons if p in seasons[s]):
            rec = season_recs[(p, season)]
            rows.append(rec)
            keys[(p, tournament, f"Season {season}")] = rec
    return rows, keys


def _royal_league_rows(top, standings, official, dates):
    """Returns the Royal League podium rows, latest season first as the organiser's page lists them.

    A top-division season's official placements make its podium, else its standings, as its board counts it.
    """
    rows, keys = [], {}
    combined = {**standings, **official}
    podiums = sorted(((season, division, placed) for (series, season, division), placed in combined.items()
                      if series == "royal_league" and division in top), reverse=True)  # fmt: skip
    for season, division, placed in podiums:
        for place in (1, 2, 3):
            points, details = RL_PLACES[place - 1]
            for p in (
                x["player"]
                for x in placed
                if x["place"] == place and not x.get("shared")
            ):
                rec = {"player": p, "tournament": "Royal League", "season": f"Season {season}",
                       "division": "Emperor", "placement": f"{place} / 8", "points": points,
                       "medal": PLACES[place - 1], "details": f"{details} (Season {season})",
                       "finish_date": dates.get(("royal_league", season), ""), "career": False,
                       "series": "royal_league", "series_division": division}  # fmt: skip
                rows.append(rec)
                keys[(p, "Royal League", f"Season {season}")] = rec
    return rows, keys


def _honour_rows(honours):
    """Returns the organisers' career Hall of Fame rows: Sodium, then Mercurial, then Q&D."""
    by_series = defaultdict(list)
    for h in honours:
        by_series[h["series"]].append(h)
    rows = []

    def add(h, tournament, season, division, placement, points, medal, details):
        rows.append({"player": h["player"], "tournament": tournament, "season": season,
                     "division": division, "placement": placement, "points": points, "medal": medal,
                     "details": details, "finish_date": CAREER, "career": True, "series": None,
                     "series_division": None})  # fmt: skip

    for h in by_series["sodium_ladder"]:
        g, s = h["gold"], h["silver"]
        add(h, "Sodium Ladder", "Career Hall of Fame", "Tier 1", f"{g} Titles, {s} Runner-ups",
            f"{h['points']} income tax pts" if h["points"] else "", "gold" if g else ("silver" if s else None),
            f"Sodium Ladder Career Standings: {g} T1 wins, {s} 2nd places")  # fmt: skip
    for h in by_series["mercurial_ladder"]:
        g = h["gold"]
        add(h, "Mercurial Ladder", "Career Hall of Fame", "Premium Tier 1", f"{g} Championships", f"{g} Titles",
            "gold" if g else None, f"Mercurial Ladder Career: {g} Premium Tier 1 wins")  # fmt: skip
    for h in by_series["q_and_d"]:
        g, s, b = h["gold"], h["silver"], h["bronze"]
        add(h, "Quick and Dirty (Q&D)", "Career Trophy Hall of Fame", "Championship",
            f"{g} Gold, {s} Silver, {b} Bronze", f"{g + s + b} Medals",
            "gold" if g else ("silver" if s else ("bronze" if b else None)),
            f"Q&D Hall of Fame Medalist: {g}x Gold, {s}x Silver, {b}x Bronze")  # fmt: skip
    return rows


def _stage_rank(label: str, number: int | None) -> tuple[int, int, str]:
    """Ranks a stage label for furthest-stage comparison: Finals above numbered stages."""
    clean = label.strip()
    is_finals = 1 if clean.lower() == "finals" else 0
    if number is None:
        m = re.search(r"stage\s*(\d+)", clean, re.IGNORECASE)
        number = int(m.group(1)) if m else 0
    return (is_finals, number, clean)


def _campaign_rows(rows, keys, dates, group_of, group_standings, division_of):
    """Returns upstream's campaign rows, one for every match-name group a player played in, and what each
    official row (by its key in keys) takes from the games instead: its record, and a finish date.

    A group whose games are all one standings group (group_of maps a match id to its key in group_standings)
    gives its players their standings place and points; any other ranks by wins, as upstream. A cup round's
    row also carries its stage, place, games, wins and score as numbers. A row whose games were all in one series'
    division (division_of maps a match id to its series and division) says which. An official row keeps its own
    division, which its standings gave it, whatever the games' names say.
    """
    groups: dict[tuple[str, str, str], dict[str, Any]] = {}
    for r in rows:
        key = record_key(r)
        g = groups.setdefault(key, {"matches": [], "players": set()})
        players = [(s.player, s.culture, s.place) for s in by_place(seats_of(r))]
        g["players"].update(p for p, _, _ in players)
        g["matches"].append(
            {
                "id": r["match_id"],
                "date": str(r["date"]),
                "count": r["player_count"],
                "players": players,
                "stage": r.get("catalogue_stage"),
                "stage_number": r.get("catalogue_stage_number"),
            }
        )  # fmt: skip

    out: list[dict[str, Any]] = []
    added: dict[tuple[Player, str, str], tuple[str, str]] = {}
    for (tournament, season, division), g in groups.items():
        size = len(g["players"])
        ladder = any(
            w in tournament.lower() or w in division.lower() for w in LADDER_WORDS
        )
        worlds_season = (
            tournament.startswith("World Championship ")
            and season == "Championship"
            and division == "Championship"
        )
        played: dict[Player, dict[str, Any]] = {}
        for m in g["matches"]:
            stage = m.get("stage")
            stage_rank = (
                _stage_rank(stage, m.get("stage_number"))
                if worlds_season and stage
                else None
            )
            for rank, (p, score, place) in enumerate(m["players"], start=1):
                pc = played.setdefault(
                    p,
                    {
                        "games": 0,
                        "wins": 0,
                        "total": 0,
                        "finish": m["date"],
                        "stage_rank": None,
                    },
                )
                pc["games"] += 1
                pc["wins"] += 1 if place == 1 else 0
                pc["total"] += score
                pc["last"], pc["rank"], pc["count"] = score, rank, m["count"]
                pc["finish"] = max(pc["finish"], m["date"])
                if stage_rank is not None and (
                    pc["stage_rank"] is None or stage_rank > pc["stage_rank"]
                ):
                    pc["stage_rank"] = stage_rank
        single = len(g["matches"]) == 1
        ranks = {}
        if not ladder and size > 1 and not single:
            ranked = sorted(
                played,
                key=lambda p: (played[p]["wins"], played[p]["total"]),
                reverse=True,
            )
            ranks = {p: i for i, p in enumerate(ranked, start=1)}
        in_groups = {group_of.get(m["id"]) for m in g["matches"]}
        group = in_groups.pop() if len(in_groups) == 1 else None
        in_divisions = {division_of.get(m["id"], (None, None)) for m in g["matches"]}
        league, league_division = (
            in_divisions.pop() if len(in_divisions) == 1 else (None, None)
        )
        table = {s["player"]: s for s in group_standings.get(group, [])}
        for p, pc in played.items():
            n, w = pc["games"], pc["wins"]
            pct = _pct(w, n)
            finish = finish_date(tournament, season, pc["finish"], dates)
            score = 0.0
            if p in table:
                place, of = table[p]["place"], len(table)
                points = f"{table[p]['points']:g} pts"
            elif ladder or n == 1 or single:
                place, of = pc["rank"], pc["count"]
                score = pc["last"] if pc["last"] > 0 else 0.0
                points = f"{score:g} pts" if score else f"{w}W - {n - w}L"
            else:
                place, of = ranks.get(p, 1), size
                points = f"{w}W - {n - w}L ({pct}%)"
            if (p, tournament, season) in keys:
                added.setdefault(
                    (p, tournament, season),
                    (f" • Record: {w}W - {n - w}L ({pct}% win rate)", finish),
                )
                continue
            furthest = pc["stage_rank"][2] if pc["stage_rank"] is not None else None
            row_division = furthest or division
            details_prefix = (
                f"Reached {furthest}" if furthest else f"Competed in {division}"
            )
            row = {"player": p, "tournament": tournament, "season": season, "division": row_division,
                   "placement": f"{place} / {of}", "points": points, "medal": None,
                   "details": f"{details_prefix}: {_counted(n, 'match', 'matches')} played, {_counted(w, 'victory', 'victories')} ({pct}% win rate)",
                   "finish_date": finish, "career": False, "series": league,
                   "series_division": league_division}  # fmt: skip
            if _cup_round(row):
                row["cup"] = {
                    "stage": _stage(division),
                    "place": place,
                    "games": n,
                    "wins": w,
                    "score": score,
                }
            out.append(row)
    return out, added


def player_records(
    *,
    rows,
    group_of,
    group_standings,
    division_of,
    top_divisions,
    standings,
    official,
    boards,
    honours,
    dates,
) -> list[dict]:
    """Returns every player's records in the order upstream makes them, each numbered by position.

    rows are the matches in the order upstream's table holds them; group_of maps a match id to its standings
    group's key, and group_standings that key to the group's rows of player, place and points: a lower
    division's rows take their place from them. division_of maps a match id to the series and division it was
    played in, tiebreaks included, which a season row records. standings and official map (series, season,
    division) to rows of player, place and points; boards map a series to its board rows; top_divisions map
    a league to its top divisions' names; honours are the recorded career honours; dates map (series, season) to
    a finish date.
    """
    worlds, keys = _worlds_rows(official, dates)
    made = list(worlds)
    for series in SHEETS:
        sheet, sheet_keys = _sheet_rows(
            series, top_divisions[series], standings, official, boards, dates
        )
        made += sheet
        keys |= sheet_keys
    rl, rl_keys = _royal_league_rows(
        top_divisions.get("royal_league", frozenset()), standings, official, dates
    )
    keys |= rl_keys
    made += rl + _honour_rows(honours)
    # A top division's ties are settled by its official placements, which its standings do not know.
    lower = {
        m: k for m, k in group_of.items() if k[2] not in top_divisions.get(k[0], ())
    }
    campaign, added = _campaign_rows(
        rows, keys, dates, lower, group_standings, division_of
    )
    # One official row can sit under several keys: the first games to reach it give it their record.
    changed: dict[int, dict] = {}
    for key, (record, finish) in added.items():
        rec = keys[key]
        if id(rec) not in changed:
            details = (
                rec["details"]
                if "Record:" in rec["details"]
                else rec["details"] + record
            )
            changed[id(rec)] = {
                **rec,
                "details": details,
                "finish_date": rec["finish_date"] or finish,
            }
    made = [changed.get(id(r), r) for r in made] + campaign
    made = _one_row_per_cup(made)
    return [{**r, "position": i} for i, r in enumerate(made, start=1)]


_CUPS = ("Survivors Cup", "Leaderboard Trophy")


def _stage(division: str) -> int:
    """Returns the stage a cup division names ("Stage 4 - group 2" is 4), or 1."""
    m = re.search(r"Stage\s*(\d+)", division, re.IGNORECASE)
    return int(m.group(1)) if m else 1


def _cup_round(r) -> bool:
    """Reports whether a record is one round of a Survivors Cup or Leaderboard Trophy year."""
    return (
        r["tournament"] in _CUPS and not r["career"] and r["division"] != "Championship"
    )


def _one_row_per_cup(records):
    """Returns the records with each Survivors Cup and Leaderboard Trophy year as one row per player, last.

    As upstream: ranked by the furthest stage, then the place there, then (Survivors Cup) total points;
    the top three take the medals, out of everyone who played.
    """
    cups: dict[tuple[str, str], dict[Player, list[dict[str, Any]]]] = {}
    out: list[dict[str, Any]] = []
    for r in records:
        if _cup_round(r):
            cups.setdefault((r["tournament"], r["season"]), {}).setdefault(
                r["player"], []
            ).append(r)
        else:
            out.append(r)
    for (tournament, year), players in cups.items():
        ranks = []
        for p, rows in players.items():
            furthest = max(r["cup"]["stage"] for r in rows)
            last = [r for r in rows if r["cup"]["stage"] == furthest]
            place = min(r["cup"]["place"] for r in last)
            games = sum(r["cup"]["games"] for r in rows)
            wins = sum(r["cup"]["wins"] for r in rows)
            points = sum(r["cup"]["score"] for r in rows)
            finish = max(r["finish_date"] for r in last)
            ranks.append((p, furthest, place, points, games, wins, finish))
        survivors = tournament == "Survivors Cup"
        ranks.sort(key=lambda x: (-x[1], x[2], -x[3] if survivors else 0))
        for i, (p, furthest, _, points, games, wins, finish) in enumerate(
            ranks, start=1
        ):
            details = f"Advanced to Stage {furthest} • {_counted(games, 'match', 'matches')} played, {_counted(wins, 'victory', 'victories')} ({_pct(wins, games)}% win rate)"
            if survivors:
                details += f" • Cumulative Score: {points:,g} pts"
            out.append({"player": p, "tournament": tournament, "season": year, "division": "Championship",
                        "placement": f"{i} / {len(ranks)}", "points": f"{points:g} pts" if survivors else "",
                        "medal": _medal(i), "details": details, "finish_date": finish, "career": False,
                        "series": None, "series_division": None})  # fmt: skip
    return out

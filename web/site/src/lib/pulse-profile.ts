/** Pure builders adapting live TTA Pulse standings and matches into the normal player profile data shapes. */
import type {
  Format,
  Player,
  PlayerHistory,
  PlayerRating,
  PlayerRivals,
  PlayerSeatGroup,
  PlayerSeatRow,
  PlayerSeatStats,
  PlayerVersus,
  Rival,
  VersusMatch,
} from '@ttac/shared/ratings';
import { fetchPulseMatchesPage, type PulseLeaderboard, type PulseLeaderboardMode, type PulseMatch } from './pulse';

const FORMAT_TO_PULSE_MODE: Record<Format, PulseLeaderboardMode> = {
  0: 'overall',
  2: '1v1',
  3: '3p',
  4: '4p',
};

const PULSE_MODE_PLAYER_COUNT: Record<string, number> = {
  '1v1': 2,
  '3p': 3,
  '4p': 4,
  '2v2': 4,
};

/** pulseModeForFormat maps a profile format (0/2/3/4) to the corresponding Pulse FFA leaderboard mode. */
export function pulseModeForFormat(format: Format): PulseLeaderboardMode {
  return FORMAT_TO_PULSE_MODE[format];
}

/** fetchAllPulsePlayerMatches loads all matches for playerName (optionally scoped to seasonSlug), newest first. */
export async function fetchAllPulsePlayerMatches(
  apiUrl: string,
  playerName: string,
  seasonSlug?: string,
  maxPages = 10,
): Promise<PulseMatch[]> {
  const first = await fetchPulseMatchesPage(apiUrl, {
    season: seasonSlug || undefined,
    players: [playerName],
    page: 1,
    limit: 100,
  });
  const out = [...first.matches];
  const pages = Math.min(first.pages, maxPages);
  for (let p = 2; p <= pages; p++) {
    const next = await fetchPulseMatchesPage(apiUrl, {
      season: seasonSlug || undefined,
      players: [playerName],
      page: p,
      limit: 100,
    });
    out.push(...next.matches);
  }
  return out;
}

function findStanding(board: PulseLeaderboard | null | undefined, lowerName: string) {
  return board?.entries.find((e) => e.player.toLowerCase() === lowerName) ?? null;
}

function matchesFormat(m: PulseMatch, format: Format): boolean {
  if (m.mode === '2v2') return false;
  if (format === 0) return true;
  if (format === 2) return m.mode === '1v1';
  if (format === 3) return m.mode === '3p';
  if (format === 4) return m.mode === '4p';
  return false;
}

function playerSeatOf(m: PulseMatch, lowerName: string) {
  return m.players.find((p) => p.player.toLowerCase() === lowerName) ?? null;
}

function matchDate(m: PulseMatch): string {
  return (m.finished_at ?? m.created_at).slice(0, 10);
}

function validScore(score: number | null | undefined): number | null {
  return typeof score === 'number' && score >= 0 ? score : null;
}

function round1(n: number): number {
  return Math.round(n * 10) / 10;
}

function matchesMode(m: PulseMatch, mode: PulseLeaderboardMode): boolean {
  if (mode === 'overall') return m.mode !== '2v2';
  return m.mode === mode;
}

/** latestPulseSeasonForMode returns the season slug of the most recently finished match in mode, or fallback. */
export function latestPulseSeasonForMode(
  matches: readonly PulseMatch[],
  mode: PulseLeaderboardMode,
  fallback?: string,
): string | undefined {
  let latest: PulseMatch | null = null;
  let latestTime = -Infinity;
  for (const m of matches) {
    if (m.state !== 'finished' || !matchesMode(m, mode)) continue;
    const t = Date.parse(m.finished_at ?? m.created_at);
    const ts = Number.isNaN(t) ? -Infinity : t;
    if (latest === null || ts > latestTime || (ts === latestTime && m.match_id > latest.match_id)) {
      latest = m;
      latestTime = ts;
    }
  }
  return latest?.season_slug || fallback;
}

export interface PulseModeRecord {
  games: number;
  wins: number;
  draws: number;
  losses: number;
  placements: number[];
}

/** pulseModeRecord aggregates finished Pulse match counts, W-L-D record and placements for name in mode. */
export function pulseModeRecord(
  matches: readonly PulseMatch[],
  name: string,
  mode: PulseLeaderboardMode,
): PulseModeRecord {
  const lower = name.toLowerCase();
  const seatCount = mode === '3p' ? 3 : mode === '4p' ? 4 : 0;
  const placements = seatCount > 0 ? Array<number>(seatCount).fill(0) : [];
  let games = 0;
  let wins = 0;
  let draws = 0;
  let losses = 0;

  for (const m of matches) {
    if (m.state !== 'finished' || !matchesMode(m, mode)) continue;
    const me = playerSeatOf(m, lower);
    if (!me || me.place == null) continue;
    games += 1;
    if (seatCount > 0 && me.place >= 1 && me.place <= seatCount) {
      placements[me.place - 1] += 1;
    }
    const firstCount = m.players.filter((p) => p.place === 1).length;
    const teamWinMax = m.mode === '2v2' ? 2 : 1;
    if (me.place === 1 && firstCount <= teamWinMax) wins += 1;
    else if (me.place === 1 && firstCount > teamWinMax) draws += 1;
    else losses += 1;
  }

  return { games, wins, draws, losses, placements };
}

/** buildPulsePlayer constructs a Player profile populated with live Pulse standings while preserving base metadata. */
export function buildPulsePlayer(
  name: string,
  boards: Partial<Record<PulseLeaderboardMode, PulseLeaderboard | null>>,
  matches: readonly PulseMatch[],
  base: Player | null = null,
  options?: { allSeasons?: boolean },
): Player {
  const lower = name.toLowerCase();
  const canonicalName =
    findStanding(boards.overall, lower)?.player ??
    findStanding(boards['1v1'], lower)?.player ??
    findStanding(boards['3p'], lower)?.player ??
    findStanding(boards['4p'], lower)?.player ??
    findStanding(boards['2v2'], lower)?.player ??
    base?.name ??
    name;

  const country =
    base?.country ??
    findStanding(boards.overall, lower)?.country ??
    findStanding(boards['1v1'], lower)?.country ??
    findStanding(boards['3p'], lower)?.country ??
    findStanding(boards['4p'], lower)?.country ??
    null;

  const ratings: PlayerRating[] = [];
  const games: { format: Format; games: number }[] = [];
  const formats: Format[] = [0, 2, 3, 4];
  const allSeasons = Boolean(options?.allSeasons);

  for (const format of formats) {
    const mode = FORMAT_TO_PULSE_MODE[format];
    const row = findStanding(boards[mode], lower);
    if (allSeasons) {
      const rec = pulseModeRecord(matches, name, mode);
      if (row) {
        const winRate = rec.games > 0 ? round1(((rec.wins + 0.5 * rec.draws) / rec.games) * 100) : 0;
        ratings.push({
          list: null,
          model: 'glicko2_daneo',
          format,
          rank: row.provisional || row.rank <= 0 ? null : row.rank,
          rating: row.rating,
          rd: row.rd ?? 0,
          c_rating: row.conservative_rating,
          opponents: rec.games,
          win_rate: winRate,
        });
      }
      games.push({ format, games: rec.games });
    } else if (row) {
      const winRate = row.games > 0 ? round1(((row.wins + 0.5 * row.draws) / row.games) * 100) : 0;
      ratings.push({
        list: null,
        model: 'glicko2_daneo',
        format,
        rank: row.provisional || row.rank <= 0 ? null : row.rank,
        rating: row.rating,
        rd: row.rd ?? 0,
        c_rating: row.conservative_rating,
        opponents: row.games,
        win_rate: winRate,
      });
      games.push({ format, games: row.games });
    } else {
      const count = matches.filter((m) => m.state === 'finished' && matchesFormat(m, format)).length;
      games.push({ format, games: count });
    }
  }

  const finishedDates = matches
    .filter((m) => m.state === 'finished')
    .map(matchDate)
    .sort();
  const lastPlayed = finishedDates.length > 0 ? finishedDates[finishedDates.length - 1] : null;

  return {
    run_id: 0,
    list: null,
    name: canonicalName,
    country,
    title: base?.title ?? null,
    badges: base?.badges ?? [],
    has_videos: base?.has_videos ?? false,
    peak: base?.peak ?? null,
    last_played: lastPlayed,
    newest_game: lastPlayed,
    ratings,
    games,
  };
}

/** buildPulseHistory reconstructs a chronological rating trajectory ending at the player's current live rating. */
export function buildPulseHistory(
  name: string,
  format: Format,
  boards: Partial<Record<PulseLeaderboardMode, PulseLeaderboard | null>>,
  matches: readonly PulseMatch[],
): PlayerHistory {
  const lower = name.toLowerCase();
  const mode = FORMAT_TO_PULSE_MODE[format];
  const standing = findStanding(boards[mode], lower);

  const relevant = matches
    .filter((m) => m.state === 'finished' && matchesFormat(m, format))
    .map((m) => ({ m, seat: playerSeatOf(m, lower) }))
    .filter((x): x is { m: PulseMatch; seat: NonNullable<typeof x.seat> } => x.seat !== null)
    .sort((a, b) => {
      const ta = Date.parse(a.m.finished_at ?? a.m.created_at);
      const tb = Date.parse(b.m.finished_at ?? b.m.created_at);
      if (ta !== tb) return ta - tb;
      return a.m.match_id - b.m.match_id;
    });

  if (relevant.length === 0) {
    return { run_id: 0, name, format, series: [] };
  }

  const endRating = standing?.rating ?? 1500;
  const endCRating = standing?.conservative_rating ?? endRating;
  const deltaDiff = endRating - endCRating;

  // Walk backwards from the current live rating so the trajectory ends exactly at the leaderboard figure.
  const pointsReversed: PlayerHistory['series'][number]['points'] = [];
  let running = endRating;
  for (let i = relevant.length - 1; i >= 0; i--) {
    const { m, seat } = relevant[i];
    pointsReversed.push({
      date: matchDate(m),
      rating: round1(running),
      c_rating: round1(running - deltaDiff),
    });
    const d = typeof seat.rating_delta === 'number' && Number.isFinite(seat.rating_delta) ? seat.rating_delta : 0;
    running -= d;
  }

  const points = pointsReversed.reverse();
  return {
    run_id: 0,
    name,
    format,
    series: [{ model: 'glicko2_daneo', points }],
  };
}

/** buildPulseRivals aggregates head-to-head records against every opponent faced in finished Pulse matches. */
export function buildPulseRivals(name: string, format: Format, matches: readonly PulseMatch[]): PlayerRivals {
  const lower = name.toLowerCase();
  const byOpp = new Map<string, { name: string; games: number; wins: number; losses: number; draws: number }>();

  for (const m of matches) {
    if (m.state !== 'finished' || !matchesFormat(m, format)) continue;
    const me = playerSeatOf(m, lower);
    if (!me || me.place == null) continue;
    for (const opp of m.players) {
      if (opp.player.toLowerCase() === lower || opp.place == null) continue;
      if (opp.player === 'Deleted player') continue;
      const key = opp.player.toLowerCase();
      const rec = byOpp.get(key) ?? { name: opp.player, games: 0, wins: 0, losses: 0, draws: 0 };
      rec.games += 1;
      if (me.place < opp.place) rec.wins += 1;
      else if (me.place > opp.place) rec.losses += 1;
      else rec.draws += 1;
      byOpp.set(key, rec);
    }
  }

  const rivals: Rival[] = [...byOpp.values()]
    .map((r) => ({
      name: r.name,
      games: r.games,
      wins: r.wins,
      losses: r.losses,
      draws: r.draws,
      win_rate: r.games > 0 ? round1(((r.wins + 0.5 * r.draws) / r.games) * 100) : 0,
    }))
    .sort((a, b) => b.games - a.games || b.win_rate - a.win_rate || a.name.localeCompare(b.name));

  return { run_id: 0, name, format, rivals };
}

/** buildPulseVersus builds the shared-match history between name and other across Pulse matches. */
export function buildPulseVersus(name: string, other: string, matches: readonly PulseMatch[]): PlayerVersus {
  const lowerA = name.toLowerCase();
  const lowerB = other.toLowerCase();
  const out: VersusMatch[] = [];

  for (const m of matches) {
    if (m.state !== 'finished' || m.mode === '2v2') continue;
    const seatA = playerSeatOf(m, lowerA);
    const seatB = playerSeatOf(m, lowerB);
    if (!seatA || !seatB || seatA.place == null || seatB.place == null) continue;
    out.push({
      match_id: m.match_id,
      tournament: m.game_name,
      place: {
        tournament: 'pulse',
        tournament_name: 'TTA Pulse',
        season: m.season_slug,
        stage: m.mode,
        group: '',
        game: null,
        name: `Pulse ${m.mode}`,
      },
      date: matchDate(m),
      player_count: PULSE_MODE_PLAYER_COUNT[m.mode] ?? m.players.length,
      name_place: seatA.place,
      other_place: seatB.place,
      replay_code: m.game_code ?? null,
      rated: true,
      seats: [...m.players]
        .sort((x, y) => (x.place ?? 99) - (y.place ?? 99) || (y.score ?? -999) - (x.score ?? -999))
        .map((s) => ({
          name: s.player,
          score: validScore(s.score) ?? 0,
          placement: s.place ?? 0,
        })),
    });
  }

  out.sort((a, b) => b.date.localeCompare(a.date) || b.match_id - a.match_id);
  return { run_id: 0, name, other, matches: out };
}

/** buildPulseSeats computes position and turn order performance statistics across finished FFA Pulse matches. */
export function buildPulseSeats(name: string, matches: readonly PulseMatch[]): PlayerSeatStats {
  const lower = name.toLowerCase();
  const counts = [2, 3, 4] as const;
  const groups: PlayerSeatGroup[] = [];

  let overallGames = 0;
  let overallWins = 0;
  let overallDraws = 0;
  let overallCultureSum = 0;
  let overallCultureCount = 0;

  let strongest: { player_count: number; seat: number; win_rate: number; delta_win_rate: number; games: number } | null = null;
  let weakest: { player_count: number; seat: number; win_rate: number; delta_win_rate: number; games: number } | null = null;

  for (const pc of counts) {
    const modeMatches = matches.filter(
      (m) => m.state === 'finished' && m.mode !== '2v2' && (PULSE_MODE_PLAYER_COUNT[m.mode] ?? m.players.length) === pc,
    );
    if (modeMatches.length === 0) continue;

    let groupGames = 0;
    let groupWins = 0;
    let groupDraws = 0;
    let groupCultureSum = 0;
    let groupCultureCount = 0;

    const bySeat = new Map<
      number,
      { games: number; wins: number; draws: number; cultureSum: number; cultureCount: number; places: Map<number, number> }
    >();

    for (const m of modeMatches) {
      const me = playerSeatOf(m, lower);
      if (!me || me.place == null) continue;
      const firstCount = m.players.filter((p) => p.place === 1).length;
      const isWin = me.place === 1 && firstCount === 1;
      const isDraw = me.place === 1 && firstCount > 1;
      const sc = validScore(me.score);

      groupGames += 1;
      overallGames += 1;
      if (isWin) {
        groupWins += 1;
        overallWins += 1;
      } else if (isDraw) {
        groupDraws += 1;
        overallDraws += 1;
      }
      if (sc !== null) {
        groupCultureSum += sc;
        groupCultureCount += 1;
        overallCultureSum += sc;
        overallCultureCount += 1;
      }

      const s = bySeat.get(me.seat) ?? { games: 0, wins: 0, draws: 0, cultureSum: 0, cultureCount: 0, places: new Map<number, number>() };
      s.games += 1;
      if (isWin) s.wins += 1;
      else if (isDraw) s.draws += 1;
      if (sc !== null) {
        s.cultureSum += sc;
        s.cultureCount += 1;
      }
      s.places.set(me.place, (s.places.get(me.place) ?? 0) + 1);
      bySeat.set(me.seat, s);
    }

    if (groupGames === 0) continue;
    const groupWinRate = round1(((groupWins + 0.5 * groupDraws) / groupGames) * 100);
    const seats: PlayerSeatRow[] = [];

    for (let seatNum = 1; seatNum <= pc; seatNum++) {
      const s = bySeat.get(seatNum);
      if (!s) continue;
      const winRate = round1(((s.wins + 0.5 * s.draws) / s.games) * 100);
      const delta = round1(winRate - groupWinRate);
      const places = [];
      for (let place = 1; place <= pc; place++) {
        const count = s.places.get(place) ?? 0;
        places.push({ place, count, rate: round1((count / s.games) * 100) });
      }
      seats.push({
        seat: seatNum,
        games: s.games,
        wins: s.wins,
        draws: s.draws,
        win_rate: winRate,
        delta_win_rate: delta,
        avg_culture: s.cultureCount > 0 ? round1(s.cultureSum / s.cultureCount) : null,
        places,
      });

      const candidate = { player_count: pc, seat: seatNum, win_rate: winRate, delta_win_rate: delta, games: s.games };
      if (!strongest || candidate.delta_win_rate > strongest.delta_win_rate) strongest = candidate;
      if (!weakest || candidate.delta_win_rate < weakest.delta_win_rate) weakest = candidate;
    }

    groups.push({
      player_count: pc,
      total_games: groupGames,
      total_wins: groupWins,
      total_draws: groupDraws,
      win_rate: groupWinRate,
      avg_culture: groupCultureCount > 0 ? round1(groupCultureSum / groupCultureCount) : null,
      seats,
    });
  }

  return {
    run_id: 0,
    name,
    rated: true,
    unrated: false,
    groups,
    overall: {
      total_games: overallGames,
      total_wins: overallWins,
      total_draws: overallDraws,
      win_rate: overallGames > 0 ? round1(((overallWins + 0.5 * overallDraws) / overallGames) * 100) : 0,
      avg_culture: overallCultureCount > 0 ? round1(overallCultureSum / overallCultureCount) : null,
      strongest_seat: strongest,
      weakest_seat: weakest,
    },
  };
}

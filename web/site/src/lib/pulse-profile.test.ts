import { describe, expect, it } from 'vitest';
import type { PulseLeaderboard, PulseMatch } from './pulse';
import {
  buildPulseHistory,
  buildPulsePlayer,
  buildPulseRivals,
  buildPulseSeats,
  buildPulseVersus,
  latestPulseSeasonForMode,
  pulseModeRecord,
} from './pulse-profile';

function mkMatch(overrides: Partial<PulseMatch> & { match_id: number }): PulseMatch {
  return {
    season_slug: 's1-2026',
    mode: '1v1',
    game_code: 'ABC123',
    game_name: 'Pulse 1v1',
    state: 'finished',
    created_at: '2026-12-20T12:00:00Z',
    finished_at: '2026-12-20T13:00:00Z',
    ruling_note: '',
    videos: 0,
    players: [],
    ...overrides,
  };
}

const sampleBoard: PulseLeaderboard = {
  season_slug: 's1-2026',
  season_name: 'Season 1',
  mode: 'overall',
  calibrated_count: 10,
  calibration_target: 5,
  calibration_max_per_opponent: 2,
  conservative_factor: 3,
  max_inactivity_tier: 4,
  max_upset_shield: 10,
  entries: [
    {
      rank: 2,
      player: 'Alice',
      country: 'DE',
      rating: 1620,
      rd: 80,
      conservative_rating: 1380,
      inactivity_tier: 0,
      inactivity_penalty: 0,
      mode_bonus: 0,
      provisional: false,
      calibration_games: 5,
      calibration_target: 5,
      calibration_opponents: 3,
      games: 3,
      wins: 2,
      draws: 0,
      losses: 1,
    },
  ],
  pairs: [],
};

const sampleMatches: PulseMatch[] = [
  mkMatch({
    match_id: 1,
    mode: '1v1',
    finished_at: '2026-12-20T13:00:00Z',
    players: [
      { seat: 1, player: 'Alice', is_fixed_pair: false, score: 180, place: 1, rating_delta: 20 },
      { seat: 2, player: 'Bob', is_fixed_pair: false, score: 140, place: 2, rating_delta: -20 },
    ],
  }),
  mkMatch({
    match_id: 2,
    mode: '1v1',
    finished_at: '2026-12-21T13:00:00Z',
    players: [
      { seat: 1, player: 'Bob', is_fixed_pair: false, score: 170, place: 1, rating_delta: 15 },
      { seat: 2, player: 'Alice', is_fixed_pair: false, score: 150, place: 2, rating_delta: -15 },
    ],
  }),
  mkMatch({
    match_id: 3,
    mode: '3p',
    finished_at: '2026-12-22T13:00:00Z',
    players: [
      { seat: 1, player: 'Alice', is_fixed_pair: false, score: 200, place: 1, rating_delta: 25 },
      { seat: 2, player: 'Bob', is_fixed_pair: false, score: 150, place: 2, rating_delta: -5 },
      { seat: 3, player: 'Carol', is_fixed_pair: false, score: 120, place: 3, rating_delta: -20 },
    ],
  }),
];

describe('pulse-profile builders', () => {
  it('builds a Player object from Pulse standings and preserves base metadata', () => {
    const p = buildPulsePlayer('alice', { overall: sampleBoard }, sampleMatches);
    expect(p.name).toBe('Alice');
    expect(p.country).toBe('DE');
    const overall = p.ratings.find((r) => r.format === 0);
    expect(overall?.rank).toBe(2);
    expect(overall?.rating).toBe(1620);
    expect(overall?.c_rating).toBe(1380);
    expect(p.games.find((g) => g.format === 0)?.games).toBe(3);
    expect(p.games.find((g) => g.format === 2)?.games).toBe(2);
    expect(p.games.find((g) => g.format === 3)?.games).toBe(1);
  });

  it('reconstructs chronological rating history ending at the live rating', () => {
    const h = buildPulseHistory('Alice', 0, { overall: sampleBoard }, sampleMatches);
    expect(h.series).toHaveLength(1);
    const pts = h.series[0].points;
    expect(pts).toHaveLength(3);
    expect(pts[2].rating).toBe(1620);
    expect(pts[1].rating).toBe(1595);
    expect(pts[0].rating).toBe(1610);
  });

  it('aggregates head-to-head rivals and shared versus matches', () => {
    const r = buildPulseRivals('Alice', 0, sampleMatches);
    expect(r.rivals[0]).toMatchObject({ name: 'Bob', games: 3, wins: 2, losses: 1, draws: 0 });
    expect(r.rivals[1]).toMatchObject({ name: 'Carol', games: 1, wins: 1, losses: 0, draws: 0 });

    const r1v1 = buildPulseRivals('Alice', 2, sampleMatches);
    expect(r1v1.rivals).toHaveLength(1);
    expect(r1v1.rivals[0]).toMatchObject({ name: 'Bob', games: 2, wins: 1, losses: 1 });

    const vs = buildPulseVersus('Alice', 'Bob', sampleMatches);
    expect(vs.matches).toHaveLength(3);
    expect(vs.matches[0].match_id).toBe(3);
  });

  it('computes seat performance stats across formats', () => {
    const seats = buildPulseSeats('Alice', sampleMatches);
    expect(seats.overall.total_games).toBe(3);
    expect(seats.overall.total_wins).toBe(2);
    expect(seats.groups.map((g) => g.player_count)).toEqual([2, 3]);
    expect(seats.groups[0].seats.find((s) => s.seat === 1)?.wins).toBe(1);
    expect(seats.groups[0].seats.find((s) => s.seat === 2)?.wins).toBe(0);
  });

  it('finds latest finished season per mode across multiple seasons', () => {
    const multi: PulseMatch[] = [
      ...sampleMatches,
      mkMatch({
        match_id: 10,
        season_slug: 's2-2027',
        mode: '1v1',
        finished_at: '2027-01-05T10:00:00Z',
        players: [
          { seat: 1, player: 'Alice', is_fixed_pair: false, score: 190, place: 1, rating_delta: 18 },
          { seat: 2, player: 'Bob', is_fixed_pair: false, score: 130, place: 2, rating_delta: -18 },
        ],
      }),
    ];
    expect(latestPulseSeasonForMode(multi, '1v1', 'fallback')).toBe('s2-2027');
    expect(latestPulseSeasonForMode(multi, 'overall', 'fallback')).toBe('s2-2027');
    expect(latestPulseSeasonForMode(multi, '3p', 'fallback')).toBe('s1-2026');
    expect(latestPulseSeasonForMode(multi, '4p', 'fallback')).toBe('fallback');
  });

  it('aggregates all-time records and placements including 2v2 team wins', () => {
    const matches: PulseMatch[] = [
      ...sampleMatches,
      mkMatch({
        match_id: 4,
        season_slug: 's2-2027',
        mode: '2v2',
        finished_at: '2027-01-02T12:00:00Z',
        players: [
          { seat: 1, player: 'Alice', is_fixed_pair: true, score: 180, place: 1, rating_delta: 15 },
          { seat: 2, player: 'Bob', is_fixed_pair: false, score: 140, place: 3, rating_delta: -15 },
          { seat: 3, player: 'Carol', is_fixed_pair: true, score: 170, place: 1, rating_delta: 15 },
          { seat: 4, player: 'Dave', is_fixed_pair: false, score: 120, place: 4, rating_delta: -15 },
        ],
      }),
      mkMatch({
        match_id: 5,
        season_slug: 's2-2027',
        mode: '2v2',
        finished_at: '2027-01-03T12:00:00Z',
        players: [
          { seat: 1, player: 'Alice', is_fixed_pair: false, score: 160, place: 1, rating_delta: 0 },
          { seat: 2, player: 'Bob', is_fixed_pair: false, score: 160, place: 1, rating_delta: 0 },
          { seat: 3, player: 'Carol', is_fixed_pair: false, score: 160, place: 1, rating_delta: 0 },
          { seat: 4, player: 'Dave', is_fixed_pair: false, score: 160, place: 1, rating_delta: 0 },
        ],
      }),
    ];
    expect(pulseModeRecord(matches, 'alice', 'overall')).toEqual({ games: 3, wins: 2, draws: 0, losses: 1, placements: [] });
    expect(pulseModeRecord(matches, 'alice', '3p')).toEqual({ games: 1, wins: 1, draws: 0, losses: 0, placements: [1, 0, 0] });
    expect(pulseModeRecord(matches, 'alice', '2v2')).toEqual({ games: 2, wins: 1, draws: 1, losses: 0, placements: [] });
  });

  it('aggregates game counts and win rates across seasons when allSeasons is true', () => {
    const emptyBoard: PulseLeaderboard = {
      ...sampleBoard,
      season_slug: 's2-2027',
      entries: [{ ...sampleBoard.entries[0], games: 0, wins: 0, draws: 0, losses: 0, rating: 1580, conservative_rating: 1340 }],
    };
    const multi: PulseMatch[] = [
      ...sampleMatches,
      mkMatch({
        match_id: 4,
        season_slug: 's2-2027',
        mode: '1v1',
        finished_at: '2027-01-04T12:00:00Z',
        players: [
          { seat: 1, player: 'Alice', is_fixed_pair: false, score: 185, place: 1, rating_delta: 12 },
          { seat: 2, player: 'Bob', is_fixed_pair: false, score: 135, place: 2, rating_delta: -12 },
        ],
      }),
    ];
    const p = buildPulsePlayer('alice', { overall: emptyBoard }, multi, null, { allSeasons: true });
    const overall = p.ratings.find((r) => r.format === 0);
    expect(overall?.rating).toBe(1580);
    expect(overall?.opponents).toBe(4);
    expect(overall?.win_rate).toBe(75);
    expect(p.games.find((g) => g.format === 0)?.games).toBe(4);
    expect(p.games.find((g) => g.format === 2)?.games).toBe(3);
  });
});

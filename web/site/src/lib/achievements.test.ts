import { describe, expect, it } from 'vitest';
import type { AchievementSummary, TournamentRecord } from '@ttac/shared/ratings';
import {
  achievementsHref,
  careerCells,
  careerResult,
  cgeTournamentUrl,
  formatTournamentDisplay,
  honorRoll,
  isQnD,
  matchesFilter,
  recordCategory,
  sortCareer,
  totalTitles,
  tournamentCategory,
} from './achievements';

const summary = (s: Partial<AchievementSummary>): AchievementSummary => ({
  world_titles: 0,
  international_titles: 0,
  intermezzo_titles: 0,
  royal_league_titles: 0,
  gold: 0,
  silver: 0,
  bronze: 0,
  accolades: [],
  ...s,
});

const rec = (r: Partial<TournamentRecord>): TournamentRecord => ({
  tournament: 'TCL Round 31',
  season: 'Tournament',
  division: 'Main',
  placement: '1 / 2',
  points: '80 pts',
  medal: null,
  details: 'Competed in Main',
  finish_date: '2024-01-02',
  career: false,
  ...r,
});

describe('honorRoll', () => {
  it('names each circuit title and the career medals, as upstream', () => {
    expect(
      honorRoll('Willow_Tree', summary({ world_titles: 1, international_titles: 6, intermezzo_titles: 8, gold: 15, silver: 6, bronze: 6 })),
    ).toBe(
      'Willow_Tree is a decorated competitor with 1x World Champion, 6x International Champion, 8x Intermezzo Champion (Total Career Medals: 15G / 6S / 6B).',
    );
    expect(honorRoll('sora', summary({ royal_league_titles: 2, gold: 2, silver: 2, bronze: 1 }))).toBe(
      'sora is a decorated competitor with 2x Royal League Champion (Total Career Medals: 2G / 2S / 1B).',
    );
  });

  it('counts medals alone for a player without a title', () => {
    expect(honorRoll('Vireo', summary({ silver: 1, bronze: 2 }))).toBe('Vireo has achieved 0G / 1S / 2B podium medals.');
  });
});

describe('totalTitles', () => {
  it('adds the four circuits', () => {
    expect(totalTitles(summary({ world_titles: 1, international_titles: 6, intermezzo_titles: 8, royal_league_titles: 2 }))).toBe(17);
    expect(totalTitles(null)).toBe(0);
  });
});

describe('careerResult', () => {
  it.each([
    ['1x 1st, 0x 2nd, 0x 3rd', '🥇 1'],
    ['0x 1st, 1x 2nd, 2x 3rd', '🥈 1   🥉 2'],
    ['2 Titles, 1 Runner-ups', '🥇 2   🥈 1'],
    ['3 Championships', '🥇 3'],
    ['4 / 8', '4 / 8'],
  ])('formats %s as %s', (placement, want) => {
    expect(careerResult(rec({ placement, medal: null }))).toBe(want);
  });
});

describe('matchesFilter', () => {
  const r = careerCells(rec({ medal: 'silver' }));

  it.each([
    ['text in another case', 'COMPETED IN', true],
    ['part of a cell', 'round 31', true],
    ['text across two cells', '31 tournament', false],
    ['no filter', '', true],
  ])("matches a row's text ignoring case, but not across two cells: %s", (_name, filter, want) => {
    expect(matchesFilter(r, filter)).toBe(want);
  });
});

describe('sortCareer', () => {
  it('orders text and results cleanly', () => {
    const rows = [
      rec({ career: true, tournament: 'International', placement: '1x 1st, 0x 2nd, 0x 3rd', medal: 'gold' }),
      rec({ career: true, tournament: 'Intermezzo', placement: '0x 1st, 1x 2nd, 0x 3rd', medal: 'silver' }),
      rec({ career: true, tournament: 'Royal League', placement: '2x 1st, 0x 2nd, 0x 3rd', medal: 'gold' }),
    ];
    expect(sortCareer(rows, 0, 'asc').map((r) => r.tournament)).toEqual(['Intermezzo', 'International', 'Royal League']);
    expect(sortCareer(rows, 3, 'desc').map((r) => r.tournament)).toEqual(['Royal League', 'International', 'Intermezzo']);
  });
});

describe('achievementsHref', () => {
  it("links to a player's achievements page", () => {
    expect(achievementsHref('a b/c')).toBe('/ratings/player/achievements/?name=a+b%2Fc');
  });
});

describe('recordCategory', () => {
  it.each([
    ['World Championship 2025', 'wcs'],
    ['Intermezzo Championship', 'major'],
    ['Royal League', 'major'],
    ['Sodium Ladder', 'ladder'],
    ['TCL Round 31', 'ladder'],
    ['French Open 2026 (Odd Games) Stage 1', 'slam'],
    ['Wimbledon 2025', 'slam'],
    ['Survivors Cup', 'other'],
  ])("files %s under upstream's medal style %s", (tournament, want) => {
    expect(recordCategory(tournament)).toBe(want);
  });
});

describe('cgeTournamentUrl', () => {
  const page = (id: number) => `https://account.czechgames.com/tournaments/detail/${id}`;

  // A league links to its CGE tournament, a yearly event to that year's; none where CGE has no page.
  it.each([
    ['International Championship', 'Season 30', page(21)],
    ['World Championship', '2024', page(4760)],
    ['World Championship 2025', 'Championship', page(5204)],
    ['Wimbledon 2023', 'Stage 2', page(4369)],
    ['Leaderboard Trophy', '2025', page(5695)],
    ['Nations League', 'Season 7', page(4127)],
    ['Slow Burn 1 (2024)', 'Season 10', page(4807)],
    ['Slow Burn 2 (2026)', 'Season 1', page(5979)],
    ['World Championship', '2021', null],
    ['Quick and Dirty (Q&D)', 'Career Trophy Hall of Fame', null],
  ])('links %s, %s to %s', (tournament, season, want) => {
    expect(cgeTournamentUrl(tournament, season)).toBe(want);
  });
});

describe('formatTournamentDisplay', () => {
  it.each([
    ['RL_tb_s09', 'Royal League Season 9 Tiebreaks'],
    ['RL_tb_s01', 'Royal League Season 1 Tiebreaks'],
    ['RL_tb_03', 'Royal League Season 3 Tiebreaks'],
    ['RL_2w_tb_s02', 'Royal League Season 2 2-Way Tiebreak'],
    ['RL_3w_tb_s02 Duke', 'Royal League Season 2 3-Way Tiebreak (Duke)'],
    ['RL_s07 - Emperor game 12', 'Royal League Season 7 - Emperor Game 12'],
    ['RL_s06 - King game 1', 'Royal League Season 6 - King Game 1'],
    ['RL_s02', 'Royal League Season 2'],
    ['Worlds 2 - stage 4', 'World Championship 2 - Stage 4'],
    ['Worlds 2024 stage 3', 'World Championship 2024 - Stage 3'],
    ['NL_s07', 'Nations League Season 7'],
    ['IC_s05', 'International Championship Season 5'],
    ['IM_s04', 'Intermezzo Season 4'],
    ['TCL Round 85', 'Transcontinental Ladder Round 85'],
  ])('formats %s -> %s', (raw, want) => {
    expect(formatTournamentDisplay(raw)).toBe(want);
  });
});

describe('isQnD', () => {
  it('detects all Q&D variants', () => {
    expect(isQnD('Quick and Dirty Stage 91')).toBe(true);
    expect(isQnD('Q&D 2p')).toBe(true);
    expect(isQnD('Royal League')).toBe(false);
  });
});

describe('tournamentCategory', () => {
  it.each([
    ['World Championship 2025', 'major'],
    ['Royal League', 'major'],
    ['RL_s07', 'major'],
    ['International Championship', 'major'],
    ['Intermezzo', 'major'],
    ['Wimbledon 2025', 'slam'],
    ['French Open 2025', 'slam'],
    ['Australian Open 2026', 'slam'],
    ['Survivors Cup', 'slam'],
    ['Leaderboard Trophy', 'slam'],
    ['Nations Cup', 'slam'],
    ['Transcontinental Ladder', 'ladder'],
    ['TCL Round 85', 'ladder'],
    ['Sodium Ladder', 'ladder'],
    ['Eiffel Tower', 'ladder'],
    ['Nations League', 'ladder'],
    ['Premier League', 'ladder'],
    ['Random Community Tournament', 'community'],
  ])('categorizes %s as %s', (tournament, want) => {
    expect(tournamentCategory(tournament)).toBe(want);
  });
});

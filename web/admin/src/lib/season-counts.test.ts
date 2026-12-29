import { describe, expect, it } from 'vitest';
import { seasonSummary, stageRows } from './season-counts';

const stage = (label: string, number: number, games: number, finished: number, players = 2, note = '', champion = '') => ({
  label,
  original_name: label,
  note,
  champion,
  number,
  games,
  finished,
  players,
});

// Stage 3 has games but none finished; Stage 4 none at all.
const STAGES = [stage('Stage 1', 1, 4, 4, 5), stage('Stage 2', 2, 2, 2, 2, 'Best of three'), stage('Stage 10', 10, 1, 1), stage('Stage 3', 3, 2, 0), stage('Stage 4', 4, 0, 0, 0)];

describe('season counts', () => {
  it('lists only stages with finished games, the highest number first', () => {
    expect(stageRows(STAGES).map((s) => s.label)).toEqual(['Stage 10', 'Stage 2', 'Stage 1']);
  });

  it('lists a stage without games once its champion is recorded', () => {
    expect(stageRows([stage('Round 1', 1, 0, 0, 0), stage('Round 2', 2, 0, 0, 0, '', 'alder440')]).map((s) => s.label)).toEqual(['Round 2']);
  });

  it("orders by the number in a stage's name over CGE's, which starts again in a later CGE tournament", () => {
    const rounds = [stage('Round 54', 54, 1, 1), stage('Round 55', 1, 1, 1), stage('Round 60', 6, 1, 1)];
    expect(stageRows(rounds).map((s) => s.label)).toEqual(['Round 60', 'Round 55', 'Round 54']);
  });

  it('orders stages of one number by name, the highest first', () => {
    expect(stageRows([stage('Final A', 0, 1, 1), stage('Final B', 0, 1, 1)]).map((s) => s.label)).toEqual(['Final B', 'Final A']);
  });

  it.each([
    ['a season with stages', { players: 5, finished: 7, stages: STAGES }, { stages: 3, games: 7, players: 5 }],
    ['a season with no games yet', { players: 0, finished: 0, stages: [] }, { stages: 0, games: 0, players: 0 }],
    ['a league season, its games in no named stage', { players: 546, finished: 560, stages: [] }, { stages: 0, games: 560, players: 546 }],
  ])('sums up %s: its stages with finished games, its finished games, its players', (_, season, want) => {
    expect(seasonSummary(season)).toEqual(want);
  });
});

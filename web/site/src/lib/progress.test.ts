import { describe, expect, it } from 'vitest';
import { hasGroups, seasonStatus, stageDetail, stateLabel, stateTone, statusLine } from './progress';

const progress = (state: string, prepared: number, running: number, cancelled: number, finished: number) => ({ state, prepared, running, cancelled, finished });

describe('how far CGE says a season, a stage or a group has got', () => {
  it.each([
    ['finished', 'Finished', 'muted'],
    ['running', 'Running', 'good'],
    ['a_new_state', 'A new state', 'muted'],
  ] as const)('shows CGE’s state %s as %s, drawn %s', (state, label, tone) => {
    expect(stateLabel(state)).toBe(label);
    expect(stateTone(state)).toBe(tone);
  });

  it.each([
    ['games all in one state are only counted', 'Prepared', progress('prepared', 72, 0, 0, 0), 'Prepared: 72 games.'],
    ['one game', 'Prepared', progress('prepared', 1, 0, 0, 0), 'Prepared: 1 game.'],
    ['games in several states are told apart, in CGE’s words', 'Running · stage 1 of 8', progress('running', 72, 892, 0, 5008), 'Running · stage 1 of 8: 5,972 games: 5,008 finished · 892 running · 72 prepared.'],
    ['cancelled games are named too', 'Finished', progress('finished', 0, 0, 2, 10), 'Finished: 12 games: 10 finished · 2 cancelled.'],
    ['none made yet', 'Prepared', progress('prepared', 0, 0, 0, 0), 'Prepared: no games yet.'],
  ])('says a state with its games: %s', (_, label, p, want) => {
    expect(statusLine(label, p)).toBe(want);
  });

  it.each([
    [
      'a stage being played: how far CGE has got, then what we hold of it',
      { progress: progress('running', 0, 892, 0, 5008), first_game: '2026-10-05', last_game: '2026-12-23', games: 4383, players: 1180, note: null },
      ['Running: 5,900 games: 5,008 finished · 892 running.', 'Played 2026-10-05 – 2026-12-23 · 4,383 games · 1,180 players.'],
    ],
    ['a stage not started says only that', { progress: progress('prepared', 72, 0, 0, 0), first_game: null, last_game: null, games: 0, players: 0, note: null }, ['Prepared: 72 games.']],
    [
      'a stage no sync has read says what we hold, then its note',
      { progress: null, first_game: '2025-11-09', last_game: '2025-12-26', games: 2511, players: 1152, note: 'Played in pools.' },
      ['Played 2025-11-09 – 2025-12-26 · 2,511 games · 1,152 players.', 'Played in pools.'],
    ],
  ])('details %s', (_, stage, want) => {
    expect(stageDetail(stage)).toEqual(want);
  });

  it.each([
    ['a season not finished says the stage it is at', { progress: progress('running', 0, 1, 0, 3), current_stage: 3, stages_total: 8 }, 'Stage', 'Running · stage 3 of 8'],
    ['in the tournament’s word for a stage', { progress: progress('running', 0, 1, 0, 3), current_stage: 2, stages_total: 4 }, 'Round', 'Running · round 2 of 4'],
    ['a finished season says only that', { progress: progress('finished', 0, 0, 0, 3), current_stage: 8, stages_total: 8 }, 'Stage', 'Finished'],
    ['one whose stages CGE does not number says only its state', { progress: progress('running', 0, 1, 0, 3), current_stage: null, stages_total: null }, 'Stage', 'Running'],
    ['one no sync has read says nothing', { progress: null, current_stage: null, stages_total: null }, 'Stage', ''],
  ] as const)('%s', (_, season, word, want) => {
    expect(seasonStatus(season, word)).toBe(want);
  });
});

describe('hasGroups', () => {
  it.each([
    { name: 'a stage with games played', stage: { players: 8, progress: null }, want: true },
    { name: 'one with its first games going', stage: { players: 0, progress: progress('running', 0, 9, 0, 0) }, want: true },
    { name: 'one whose games are ready to start', stage: { players: 0, progress: progress('prepared', 9, 0, 0, 0) }, want: true },
    { name: 'one with no games made yet', stage: { players: 0, progress: progress('prepared', 0, 0, 0, 0) }, want: false },
    { name: 'one nobody has read', stage: { players: 0, progress: null }, want: false },
  ])('$name: $want', ({ stage, want }) => {
    expect(hasGroups(stage)).toBe(want);
  });
});

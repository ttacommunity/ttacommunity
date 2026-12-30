import { describe, expect, it } from 'vitest';
import type { PulseMatch, PulseMatchPlayer } from './pulse';
import { linkedPulseGame, pulseGameHref, pulseGameRow } from './pulse-games';

const seat = (n: number, player: string, over: Partial<PulseMatchPlayer> = {}): PulseMatchPlayer =>
  ({ seat: n, player, result: 'finished', score: 100 + n, ...over }) as PulseMatchPlayer;

const game = (over: Partial<PulseMatch> = {}): PulseMatch =>
  ({
    match_id: 7,
    season_slug: 's1',
    mode: '1v1',
    game_code: 'KALOBE',
    game_name: 'Pulse game',
    state: 'finished',
    created_at: '2026-12-29T22:30:00Z',
    finished_at: '2026-12-29T23:10:00Z',
    ruling_note: '',
    videos: 0,
    players: [seat(1, 'Alpha'), seat(2, 'Beta')],
    ...over,
  }) as PulseMatch;

const SEASONS = [{ slug: 's1', name: 'Season One' }];
const row = (m: PulseMatch, shown = true) => pulseGameRow(m, SEASONS, 'UTC', shown);

describe('pulseGameRow', () => {
  it('names the season and mode, and gives the replay code', () => {
    expect(row(game())).toMatchObject({ context: 'Season One', where: '1v1', code: 'KALOBE' });
  });

  it.each([
    ['UTC', '2026-12-29'],
    ['Australia/Sydney', '2026-12-30'],
  ])('dates a game by the day it finished in %s', (zone, want) => {
    expect(pulseGameRow(game(), SEASONS, zone, true).date).toBe(want);
  });

  it("links each player to their Pulse page", () => {
    expect(row(game()).seats.map((s) => [s.link, s.ranking])).toEqual([['Alpha', 'pulse'], ['Beta', 'pulse']]);
  });

  it.each([
    ['a finished seat', { score: 210 }, 210, ''],
    ['a resigned seat', { result: 'resigned', score: 80 }, null, 'resigned'],
    ['a timed-out seat', { result: 'timed_out', score: 80 }, null, 'timed out'],
    ["CGE's resigned score", { result: undefined, score: -9 }, null, 'resigned'],
    ["CGE's timed-out score", { result: undefined, score: -10 }, null, 'timed out'],
    ['a seat with no score', { score: null }, null, ''],
  ] as const)('shows %s', (_name, over, score, note) => {
    const [first] = row(game({ players: [seat(1, 'Alpha', over as Partial<PulseMatchPlayer>)] })).seats;
    expect([first?.score, first?.note]).toEqual([score, note]);
  });

  it('names each seat’s team in 2v2 only', () => {
    const pair = [seat(1, 'Alpha', { team: 1 }), seat(2, 'Beta', { team: 2 })];
    expect(row(game({ mode: '2v2', players: pair })).seats.map((s) => s.detail)).toEqual(['Team 1', 'Team 2']);
    expect(row(game()).seats.map((s) => s.detail)).toEqual(['', '']);
  });

  it.each([
    ['a player', { ruling_forfeit_player: 'Beta' }, ['', 'forfeited']],
    ['a team', { mode: '2v2', ruling_forfeit_team: 1, players: [seat(1, 'Alpha', { team: 1 }), seat(2, 'Beta', { team: 2 })] }, ['forfeited', '']],
  ] as const)('marks %s ruled to have forfeited', (_name, over, want) => {
    expect(row(game(over as unknown as Partial<PulseMatch>)).seats.map((s) => s.note)).toEqual(want);
  });

  it('gives the reason of a ruling, and none without one', () => {
    expect(row(game({ ruled_at: '2026-12-30T00:00:00Z', ruling_note: 'Accepted a pact' })).ruling).toBe('Accepted a pact');
    expect(row(game()).ruling).toBeUndefined();
  });

  it('gives no result away while spoilers are hidden', () => {
    const m = game({ players: [seat(1, 'Alpha'), seat(2, 'Beta', { result: 'resigned' })], ruling_forfeit_player: 'Beta', ruled_at: '2026-12-30T00:00:00Z', ruling_note: 'Accepted a pact' });
    const hidden = row(m, false);
    expect(hidden.seats.map((s) => [s.score, s.note])).toEqual([[null, ''], [null, '']]);
    expect(hidden.ruling).toBeUndefined();
  });
});

describe('a Pulse game’s videos', () => {
  it.each([[0, undefined], [2, { pulseMatch: 7, count: 2 }]])('with %i of them', (videos, want) => {
    expect(row(game({ videos })).video).toEqual(want);
  });
});

describe('a link to one Pulse game', () => {
  it('opens the page at that game', () => {
    const href = pulseGameHref(7);
    expect(href).toBe('/pulse/games/?game=7');
    expect(linkedPulseGame(href.slice(href.indexOf('?')))).toBe(7);
  });

  it.each(['', '?game=x', '?game=0', '?game=1.5'])('names no game in %j', (search) => {
    expect(linkedPulseGame(search)).toBeNull();
  });

  it('singles out that game only', () => {
    expect(pulseGameRow(game(), SEASONS, 'UTC', true, 7).chosen).toBe(true);
    expect(pulseGameRow(game(), SEASONS, 'UTC', true, 8).chosen).toBeUndefined();
  });
});

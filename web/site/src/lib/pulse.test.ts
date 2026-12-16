import { describe, expect, it } from 'vitest';
import {
  canJoinPulse,
  connectCGEHref,
  defaultStandingsScope,
  findMyCurrentMatch,
  formatCountdown,
  formatMatchResult,
  formatRatingDelta,
  formatSeatScore,
  isMatchParticipant,
  modeTierOf,
  pulseJoinBlockReason,
  pulseOnboardingState,
  seatOutcomeTone,
  setModeTier,
  slotCountdown,
  summarizePulseOptions,
  type PulseMatch,
  type PulseMatchPlayer,
  type PulsePreferenceMode,
  type PulseSlotSummary,
  matchesAreStale,
  pactSuspects,
  gameAge,
  myFailedMatch,
  seatPlace,
  slotClock,
} from './pulse';
import type { PulseState } from './pulse';

describe('pulse tiered preferences (Off / Preferred / Fallback)', () => {
  it('moves modes cleanly between off, preferred and fallback without duplicates', () => {
    let pref: PulsePreferenceMode[] = ['1v1'];
    let fb: PulsePreferenceMode[] = [];

    ({ preferred: pref, fallback: fb } = setModeTier(pref, fb, '3p', 'preferred'));
    ({ preferred: pref, fallback: fb } = setModeTier(pref, fb, '4p', 'fallback'));
    expect(pref).toEqual(['1v1', '3p']);
    expect(fb).toEqual(['4p']);
    expect(modeTierOf(pref, fb, '3p')).toBe('preferred');
    expect(modeTierOf(pref, fb, '4p')).toBe('fallback');
    expect(modeTierOf(pref, fb, '2v2_fixed')).toBe('off');

    // Moving 3p from preferred to fallback removes it from preferred.
    ({ preferred: pref, fallback: fb } = setModeTier(pref, fb, '3p', 'fallback'));
    expect(pref).toEqual(['1v1']);
    expect(fb).toEqual(['4p', '3p']);
  });

  it.each([
    { pref: [] as PulsePreferenceMode[], fb: [] as PulsePreferenceMode[], partner: '', want: false },
    { pref: ['1v1'] as PulsePreferenceMode[], fb: [] as PulsePreferenceMode[], partner: '', want: true },
    { pref: [] as PulsePreferenceMode[], fb: ['4p'] as PulsePreferenceMode[], partner: '', want: true },
    { pref: ['2v2_fixed'] as PulsePreferenceMode[], fb: [] as PulsePreferenceMode[], partner: '', want: false },
    { pref: [] as PulsePreferenceMode[], fb: ['2v2_fixed'] as PulsePreferenceMode[], partner: '  ', want: false },
    { pref: ['2v2_fixed', '1v1'] as PulsePreferenceMode[], fb: ['4p'] as PulsePreferenceMode[], partner: 'PulseBeta', want: true },
  ])('canJoinPulse($pref, $fb, $partner) = $want', ({ pref, fb, partner, want }) => {
    expect(canJoinPulse(pref, fb, partner)).toBe(want);
  });

  it('explains why saving or joining is blocked', () => {
    expect(pulseJoinBlockReason([], [], '')).toContain('at least one mode');
    expect(pulseJoinBlockReason(['2v2_fixed'], [], '')).toContain('Fixed 2v2 partner');
    expect(pulseJoinBlockReason(['1v1'], [], '')).toBeNull();
  });

  it.each([
    [
      'preferred only with sound on',
      ['1v1'] as PulsePreferenceMode[],
      [] as PulsePreferenceMode[],
      '',
      true,
      'Preferred: 1v1 Duel · Sound: On',
    ],
    [
      'preferred, fallback, fixed partner and sound off',
      ['1v1', '2v2_fixed'] as PulsePreferenceMode[],
      ['4p'] as PulsePreferenceMode[],
      'PulseBeta',
      false,
      'Preferred: 1v1 Duel, 2v2 (Fixed Partner) · Fallback: 4-Player · Partner: PulseBeta · Sound: Off',
    ],
    [
      'fallback only',
      [] as PulsePreferenceMode[],
      ['3p'] as PulsePreferenceMode[],
      '',
      true,
      'Fallback: 3-Player · Sound: On',
    ],
  ])('summarizePulseOptions: %s', (_name, pref, fb, partner, sound, want) => {
    expect(summarizePulseOptions(pref, fb, partner, sound)).toBe(want);
  });
});

describe('pulse countdown and slot phases', () => {
  it.each([
    [0, '00:00'],
    [-5000, '00:00'],
    [1500, '00:02'],
    [125000, '02:05'],
  ])('formatCountdown(%i) = %s', (ms, want) => {
    expect(formatCountdown(ms)).toBe(want);
  });

  it('tracks open, ready_check and launching phases', () => {
    const slot: PulseSlotSummary = {
      starts_at: '2026-12-10T12:30:00Z',
      ready_check_at: '2026-12-10T12:27:30Z',
      lock_at: '2026-12-10T12:29:30Z',
      phase: 'open',
      queued_total: 4,
      ready_total: 0,
      mode_counts: { '1v1': 4, '3p': 0, '4p': 0, '2v2_fixed': 0, '2v2_random': 0 },
    };

    const open = slotCountdown(slot, Date.parse('2026-12-10T12:20:00Z'));
    expect(open.phase).toBe('open');
    expect(open.remainingMs).toBe(450_000);

    const ready = slotCountdown(slot, Date.parse('2026-12-10T12:28:00Z'));
    expect(ready.phase).toBe('ready_check');
    expect(ready.remainingMs).toBe(90_000);

    const launching = slotCountdown(slot, Date.parse('2026-12-10T12:29:45Z'));
    expect(launching.phase).toBe('launching');
    expect(launching.remainingMs).toBe(15_000);
  });
});

describe('pulse match results and spoiler-free mode', () => {
  const base2v2: PulseMatch = {
    match_id: 1,
    season_slug: 's1-2026',
    mode: '2v2',
    game_code: 'KALOBE',
    game_name: 'Pulse 2v2 - NO PACTS',
    state: 'finished',
    created_at: '2026-12-10T12:30:00Z',
    team1_score: 340,
    team2_score: 340,
    team_outcome: 'draw',
    ruling_note: '',
    players: [
      { seat: 1, player: 'Alpha', team: 1, is_fixed_pair: true, result: 'finished', standing: 1, score: 200 },
      { seat: 2, player: 'Beta', team: 1, is_fixed_pair: true, result: 'finished', standing: 3, score: 140 },
      { seat: 3, player: 'Gamma', team: 2, is_fixed_pair: false, result: 'finished', standing: 2, score: 175 },
      { seat: 4, player: 'Delta', team: 2, is_fixed_pair: false, result: 'finished', standing: 4, score: 165 },
    ],
  };

  it('hides results in spoiler-free mode and shows 2v2 draw otherwise', () => {
    expect(formatMatchResult(base2v2, true)).toBe('Finished (results hidden)');
    expect(formatMatchResult(base2v2, false)).toBe('Draw (340 – 340)');
  });

  it('shows pact ruling when upheld', () => {
    const ruled: PulseMatch = { ...base2v2, ruling_forfeit_team: 2 };
    expect(formatMatchResult(ruled, false)).toBe('Pact ruling: Team 2 forfeited');
  });

  it.each([
    { name: 'everyone but the one reporting', me: 'alpha', want: ['Beta', 'Gamma', 'Delta'] },
    { name: 'everyone for a login not seated', me: 'Outsider', want: ['Alpha', 'Beta', 'Gamma', 'Delta'] },
  ])('pactSuspects lists $name', ({ me, want }) => {
    expect(pactSuspects(base2v2, me)).toEqual(want);
  });

  it.each([
    { name: 'a finished free-for-all seat', mode: '3p', state: 'finished', hidden: false, standing: 2, want: 2 },
    { name: 'a seat while results are hidden', mode: '3p', state: 'finished', hidden: true, standing: 2, want: null },
    { name: 'a game still running', mode: '4p', state: 'running', hidden: false, standing: null, want: null },
    { name: 'a 2v2 seat, whose result is its team', mode: '2v2', state: 'finished', hidden: false, standing: 1, want: null },
  ])('seatPlace gives $name: $want', ({ mode, state, hidden, standing, want }) => {
    const match = { ...base2v2, mode, state } as PulseMatch;
    const seat: PulseMatchPlayer = { seat: 1, player: 'Alpha', team: null, is_fixed_pair: false, result: 'finished', standing, score: 150 };
    expect(seatPlace(match, seat, hidden)).toBe(want);
  });

  it.each([
    { name: 'a running game in its Age', state: 'running', age: 'II', want: 'Age II' },
    { name: 'a running game before CGE reports an Age', state: 'running', age: null, want: null },
    { name: 'a finished game, whose Age no longer matters', state: 'finished', age: 'IV', want: null },
  ])('gameAge gives $name: $want', ({ state, age, want }) => {
    expect(gameAge({ ...base2v2, state, age } as PulseMatch)).toBe(want);
  });

  it.each([
    { name: 'my newest game failed to start', states: ['failed', 'finished'], want: 1 },
    { name: 'an older game of mine failed, a newer one did not', states: ['finished', 'failed'], want: null },
    { name: 'no game of mine', states: [], want: null },
  ])('myFailedMatch: $name', ({ states, want }) => {
    const mine = states.map((state, i) => ({ ...base2v2, match_id: i + 1, state }) as PulseMatch);
    const others = { ...base2v2, match_id: 99, state: 'failed', players: [] } as PulseMatch;
    expect(myFailedMatch([others, ...mine], 'alpha')?.match_id ?? null).toBe(want);
  });

  it('detects match participants case-insensitively', () => {
    expect(isMatchParticipant(base2v2, 'alpha')).toBe(true);
    expect(isMatchParticipant(base2v2, 'Outsider')).toBe(false);
    expect(isMatchParticipant(base2v2, null)).toBe(false);
  });

  it('finds the player active match (prepared or running) and ignores finished matches', () => {
    const running: PulseMatch = { ...base2v2, match_id: 2, state: 'running' };
    const prepared: PulseMatch = { ...base2v2, match_id: 3, state: 'prepared' };
    expect(findMyCurrentMatch([base2v2], 'Alpha')).toBeNull();
    expect(findMyCurrentMatch([running, base2v2], 'alpha')?.match_id).toBe(2);
    expect(findMyCurrentMatch([prepared, running], 'Beta')?.match_id).toBe(3);
    expect(findMyCurrentMatch([running], 'Outsider')).toBeNull();
    expect(findMyCurrentMatch([running], null)).toBeNull();
  });

  it('switches default standings scope to ranked once 10+ players calibrate', () => {
    expect(defaultStandingsScope(0)).toBe('all');
    expect(defaultStandingsScope(9)).toBe('all');
    expect(defaultStandingsScope(10)).toBe('ranked');
  });

  it('formats signed rating deltas and classifies win/loss/draw seat tones', () => {
    expect(formatRatingDelta(18.44)).toBe('+18.4');
    expect(formatRatingDelta(-12)).toBe('-12.0');
    expect(formatRatingDelta(0)).toBe('0.0');
    expect(formatRatingDelta(null)).toBeNull();

    expect(seatOutcomeTone(base2v2, base2v2.players[0], true)).toBe('neutral');
    expect(seatOutcomeTone(base2v2, base2v2.players[0], false)).toBe('draw');
    const t1Win: PulseMatch = { ...base2v2, team_outcome: 'team1_win' };
    expect(seatOutcomeTone(t1Win, t1Win.players[0], false)).toBe('win');
    expect(seatOutcomeTone(t1Win, t1Win.players[2], false)).toBe('loss');
  });

  it.each([
    [
      'signed out -> sign-in step',
      { signedIn: false, cgeReady: true, hasCGELogin: false, memberLinked: false, hasSavedPrefs: false, queued: false },
      { needsOnboarding: true, step: 'sign-in' },
    ],
    [
      'signed in via Discord without CGE when CGE is ready -> connect-cge step',
      { signedIn: true, cgeReady: true, hasCGELogin: false, memberLinked: true, hasSavedPrefs: true, queued: false },
      { needsOnboarding: true, step: 'connect-cge' },
    ],
    [
      'signed in with CGE not ready and no linked member -> link-member step',
      { signedIn: true, cgeReady: false, hasCGELogin: false, memberLinked: false, hasSavedPrefs: false, queued: false },
      { needsOnboarding: true, step: 'link-member' },
    ],
    [
      'signed in with CGE login and linked member -> ready',
      { signedIn: true, cgeReady: true, hasCGELogin: true, memberLinked: true, hasSavedPrefs: false, queued: false },
      { needsOnboarding: false, step: 'ready' },
    ],
  ])('pulseOnboardingState: %s', (_name, input, want) => {
    const got = pulseOnboardingState(input);
    expect(got.needsOnboarding).toBe(want.needsOnboarding);
    expect(got.step).toBe(want.step);
  });

  it('connectCGEHref builds the add=true CGE connect URL with return path', () => {
    expect(connectCGEHref('https://api.example/', '/pulse/')).toBe('https://api.example/v1/auth/cge?add=true&return=%2Fpulse%2F');
  });

  it.each([
    ['normal culture score', { result: 'finished', score: 187 }, ' (187)'],
    ['resigned with -9 sentinel', { result: 'resigned', score: -9 }, ' (resigned)'],
    ['resigned with -10 sentinel (first of two)', { result: 'resigned', score: -10 }, ' (resigned)'],
    ['timed_out with null score', { result: 'timed_out', score: null }, ' (timed out)'],
    ['negative -9 fallback without resigned result', { result: 'finished', score: -9 }, ' (resigned)'],
    ['other negative timeout sentinel', { result: 'finished', score: -10 }, ' (timed out)'],
    ['missing score', { result: 'finished', score: null }, ''],
  ])('formatSeatScore: %s', (_name, seat, want) => {
    expect(formatSeatScore(seat)).toBe(want);
  });
});

describe('matchesAreStale', () => {
  const at = (starts_at: string, phase: string) =>
    ({ active: true, server_time: '2031-01-01T12:00:00Z', slot: { starts_at, phase } }) as unknown as PulseState;
  const open = at('2031-01-01T12:30:00Z', 'open');
  it.each([
    { name: 'the first refresh', before: null, now: open, since: 0, want: true },
    { name: 'nothing changed', before: open, now: open, since: 1, want: false },
    { name: "the slot's phase changed", before: open, now: at('2031-01-01T12:30:00Z', 'locked'), since: 1, want: true },
    { name: 'the next slot came', before: open, now: at('2031-01-01T13:00:00Z', 'open'), since: 1, want: true },
    { name: 'the slot went away', before: open, now: { active: false, server_time: '2031-01-01T12:00:00Z' }, since: 1, want: true },
    { name: 'a minute of refreshes passed, since a game ends without the slot changing', before: open, now: open, since: 4, want: true },
  ])('$name: $want', ({ before, now, since, want }) => {
    expect(matchesAreStale(before, now, since)).toBe(want);
  });
});

describe('slotClock', () => {
  it.each([
    { name: 'a slot on the viewer clocks', at: '2031-01-01T04:30:00Z', zone: 'Australia/Sydney', want: '15:30' },
    { name: 'the same slot in another zone', at: '2031-01-01T04:30:00Z', zone: 'Europe/Berlin', want: '05:30' },
    { name: 'a time the API sent in another form', at: 'soon', zone: 'Europe/Berlin', want: '' },
  ])('$name: $want', ({ at, zone, want }) => {
    expect(slotClock(at, zone)).toBe(want);
  });
});

describe('slotCountdown with a time it cannot read', () => {
  it('counts nothing down and stays open, never NaN', () => {
    const slot = { starts_at: 'soon', ready_check_at: 'soon', lock_at: 'soon', phase: 'open' } as unknown as PulseSlotSummary;
    expect(slotCountdown(slot, Date.parse('2031-01-01T00:00:00Z'))).toEqual({ label: 'Ready-check opens in', remainingMs: 0, phase: 'open' });
  });
});

import { describe, expect, it } from 'vitest';
import {
  alertsKept,
  readyCheckTag,
  connectCGEHref,
  defaultStandingsScope,
  formatCountdown,
  formatMatchResult,
  formatRatingDelta,
  formatSeatScore,
  isOneAccountRequiredError,
  isTimeoutWarningRequiredError,
  needsTimeoutWarningConfirmation,
  shouldShowSitoutNotice,
  modeTierOf,
  pulseJoinBlockReason,
  pulseOnboardingState,
  PulseQueueError,
  pulseQueueStatus,
  seatOutcomeTone,
  setModeTier,
  sitoutInlineNotice,
  slotCountdown,
  summarizePulseOptions,
  type PulseMatch,
  type PulseMatchPlayer,
  type PulsePreferenceMode,
  type PulseSlotSummary,
  matchesAreStale,
  pactSuspects,
  gameAge,
  myCurrentMatch,
  mySeatIn,
  dismissLaunchFailureModal,
  myFailedMatch,
  pulseBlockAction,
  pulseCGEBlockMessage,
  pulseFailureNotice,
  pulseLaunchModal,
  LAUNCH_FAILURE_SEEN_KEY,
  seatPlace,
  bandPlace,
  calibrationBadge,
  calibrationTooltip,
  formatModeBonus,
  formatStandingRecord,
  formatWinRate,
  decayTooltip,
  shieldDeltaBadge,
  shieldDeltaTooltip,
  shieldNote,
  shieldTooltip,
  defaultPulseSeasonSlug,
  effectiveSealLeadDays,
  formatPulseSeasonWindow,
  pulseSeasonOptionLabel,
  pulseSeasonStatus,
  pulseSeasonStatusBadge,
  pulseSeasonStatusIcon,
  inactivityNote,
  matchesPlayerFilter,
  needsOneAccountConfirmation,
  overallModesTooltip,
  PULSE_PAIR_SORT,
  PULSE_STANDING_SORT,
  ratingBandNote,
  ratingBandTooltip,
  recordColumnHeading,
  seasonSealNotice,
  seasonTerms,
  standingRecord,
  standingWinRateValue,
  slotIsOver,
  discordChoice,
  type PulseDiscordStatus,
  shouldPopUpReadyCheck,
  shouldRefreshLobby,
  slotClock,
  groupMatchesByDay,
  parsePlayerFilter,
  splitPulseFilterTrailing,
  resolvePulsePlayerFilter,
  pulseMatchesQueryParams,
  nextLoadOnError,
} from './pulse';
import type { PulsePairStandingRow, PulseStandingRow, PulseState } from './pulse';
import { sortRows } from '@ttac/shared/sort';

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

  it('explains why saving or joining is blocked', () => {
    expect(pulseJoinBlockReason([], [], '')).toContain('at least one mode');
    expect(pulseJoinBlockReason(['2v2_fixed'], [], '')).toContain('Fixed 2v2 partner');
    expect(pulseJoinBlockReason(['1v1'], [], '')).toBeNull();
  });

  it.each([
    [
      'preferred only',
      ['1v1'] as PulsePreferenceMode[],
      [] as PulsePreferenceMode[],
      '',
      'Preferred: 1v1 Duel',
    ],
    [
      'preferred, fallback and a fixed partner',
      ['1v1', '2v2_fixed'] as PulsePreferenceMode[],
      ['4p'] as PulsePreferenceMode[],
      'PulseBeta',
      'Preferred: 1v1 Duel, 2v2 (Fixed Partner) · Fallback: 4-Player · Partner: PulseBeta',
    ],
    [
      'fallback only',
      [] as PulsePreferenceMode[],
      ['3p'] as PulsePreferenceMode[],
      '',
      'Fallback: 3-Player',
    ],
  ])('summarizePulseOptions: %s', (_name, pref, fb, partner, want) => {
    expect(summarizePulseOptions(pref, fb, partner)).toBe(want);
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
    videos: 0,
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
    { name: 'everyone but the one reporting', seat: 1, want: ['Beta', 'Gamma', 'Delta'] },
    { name: 'everyone when the reporter is not seated', seat: null, want: ['Alpha', 'Beta', 'Gamma', 'Delta'] },
  ])('pactSuspects lists $name', ({ seat, want }) => {
    expect(pactSuspects(base2v2, seat)).toEqual(want);
  });

  it.each([
    { name: 'a game I played', match: 41, want: 3 },
    { name: 'a game I did not play', match: 7, want: null },
  ])('mySeatIn gives my seat in $name', ({ match, want }) => {
    const mine = { my_seats: [{ match_id: 41, seat: 3 }, { match_id: 40, seat: 1 }] };
    expect(mySeatIn(mine, match)).toBe(want);
    expect(mySeatIn(null, match)).toBeNull();
  });

  it.each([
    { name: 'a finished free-for-all seat', mode: '3p', state: 'finished', hidden: false, place: 2, want: 2 },
    { name: 'a seat while results are hidden', mode: '3p', state: 'finished', hidden: true, place: 2, want: null },
    { name: 'a game still running', mode: '4p', state: 'running', hidden: false, place: null, want: null },
    { name: 'a 2v2 seat, whose result is its team', mode: '2v2', state: 'finished', hidden: false, place: null, want: null },
  ])('seatPlace gives $name: $want', ({ mode, state, hidden, place, want }) => {
    const match = { ...base2v2, mode, state } as PulseMatch;
    const seat: PulseMatchPlayer = { seat: 1, player: 'Alpha', team: null, is_fixed_pair: false, result: 'finished', standing: 1, score: 150, place };
    expect(seatPlace(match, seat, hidden)).toBe(want);
  });

  describe('a 1v1 whose last player resigned after the other timed out', () => {
    const match = {
      ...base2v2,
      mode: '1v1',
      players: [
        { seat: 1, player: 'Alpha', team: null, is_fixed_pair: false, result: 'resigned', standing: 2, score: -9, place: 1 },
        { seat: 2, player: 'Beta', team: null, is_fixed_pair: false, result: 'timed_out', standing: null, score: null, place: 2 },
      ],
    } as PulseMatch;

    it.each([
      { seat: 0, place: 1, tone: 'win' },
      { seat: 1, place: 2, tone: 'loss' },
    ])('places seat $seat at $place, a $tone', ({ seat, place, tone }) => {
      expect(seatPlace(match, match.players[seat], false)).toBe(place);
      expect(seatOutcomeTone(match, match.players[seat], false)).toBe(tone);
    });

    it('names the resigner the winner', () => {
      expect(formatMatchResult(match, false)).toBe('Alpha won');
    });
  });

  it.each([
    { name: '409 one-account required', err: new PulseQueueError('confirm the one-account rule before joining TTA Pulse', 409), want: true },
    { name: '409 other conflict', err: new PulseQueueError('this slot is already launching', 409), want: false },
    { name: '400 with same text', err: new PulseQueueError('confirm the one-account rule before joining TTA Pulse', 400), want: false },
    { name: 'plain Error with same text', err: new Error('confirm the one-account rule before joining TTA Pulse'), want: false },
  ])('isOneAccountRequiredError: $name', ({ err, want }) => {
    expect(isOneAccountRequiredError(err)).toBe(want);
  });

  it.each([
    { name: '409 timeout warning required', err: new PulseQueueError('acknowledge the timeout warning before joining TTA Pulse', 409), want: true },
    { name: '409 other conflict', err: new PulseQueueError('this slot is already launching', 409), want: false },
    { name: '400 with same text', err: new PulseQueueError('acknowledge the timeout warning before joining TTA Pulse', 400), want: false },
    { name: 'plain Error with same text', err: new Error('acknowledge the timeout warning before joining TTA Pulse'), want: false },
  ])('isTimeoutWarningRequiredError: $name', ({ err, want }) => {
    expect(isTimeoutWarningRequiredError(err)).toBe(want);
  });

  it('pulseLaunchModal prioritizes paused accounts, shows failed matches once, and persists dismissal', () => {
    const store = new Map<string, string>();
    const storage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => {
        store.set(k, v);
      },
    };
    const blockedMine = {
      cge_block_reason: 'expansion_missing',
      latest_match: { ...base2v2, match_id: 146, state: 'failed' as const, failure_code: 'expansion_missing' },
    };
    const first = pulseLaunchModal(blockedMine, storage);
    expect(first).toEqual({ kind: 'blocked', key: 'blocked:expansion_missing:146', reason: 'expansion_missing' });
    dismissLaunchFailureModal(first?.key ?? '', storage);
    expect(store.get(LAUNCH_FAILURE_SEEN_KEY)).toBe('blocked:expansion_missing:146');
    expect(pulseLaunchModal(blockedMine, storage)).toBeNull();

    expect(pulseLaunchModal({ cge_block_reason: 'expansion_missing', latest_match: { ...base2v2, state: 'finished' } }, null)).toBeNull();
    expect(pulseLaunchModal({ cge_block_reason: 'expansion_unchecked' }, null)).toBeNull();
    expect(pulseLaunchModal({ cge_block_reason: 'a_reason_added_later' }, null)).toBeNull();

    const failedMine = {
      cge_block_reason: null,
      latest_match: { ...base2v2, match_id: 147, mode: '1v1' as const, state: 'failed' as const, failure_code: 'expansion_missing' },
    };
    const second = pulseLaunchModal(failedMine, storage);
    expect(second).toEqual({ kind: 'failed', key: 'failed:147', reason: 'expansion_missing', mode: '1v1' });
    dismissLaunchFailureModal(second?.key ?? '', storage);
    expect(pulseLaunchModal(failedMine, storage)).toBeNull();

    expect(pulseLaunchModal({ cge_block_reason: null, latest_match: { ...base2v2, state: 'finished' } }, storage)).toBeNull();
  });

  it.each([
    { name: 'missing expansion', code: 'expansion_missing', want: 'Launch failed — missing expansion' },
    { name: 'player not linked', code: 'player_not_linked', want: 'Launch failed — CGE account not linked' },
    { name: 'timeout', code: 'timeout', want: 'Launch failed — timed out' },
    { name: 'unknown failure', code: null, want: 'Launch failed' },
  ])('formatMatchResult for failed match: $name', ({ code, want }) => {
    const match: PulseMatch = { ...base2v2, state: 'failed', failure_code: code };
    expect(formatMatchResult(match, false)).toBe(want);
  });

  it.each([
    { code: 'expansion_missing', contains: 'New Leaders & Wonders' },
    { code: 'player_not_linked', contains: 'not approved for managed games' },
    { code: 'timeout', contains: 'within 5 minutes' },
    { code: null, contains: 'CGE could not start your 1v1 game' },
  ])('pulseFailureNotice explains failure_code=$code', ({ code, contains }) => {
    expect(pulseFailureNotice({ mode: '1v1', failure_code: code })).toContain(contains);
  });

  it.each([
    { reason: null, want: null },
    { reason: 'cge_not_connected', want: null },
    { reason: 'player_not_linked', want: null },
    { reason: 'expansion_unchecked', want: 'check' },
    { reason: 'expansion_missing', want: 'check-again' },
    { reason: 'a_reason_added_later', want: 'reload' },
  ])('pulseBlockAction for $reason is $want', ({ reason, want }) => {
    expect(pulseBlockAction(reason)).toBe(want);
  });

  it.each([
    { reason: null, want: null },
    { reason: undefined, want: null },
    { reason: 'expansion_missing', contains: 'New Leaders & Wonders' },
    { reason: 'cge_not_connected', contains: 'Connect your CGE account' },
    { reason: 'expansion_unchecked', contains: 'New Leaders & Wonders' },
    { reason: 'player_not_linked', contains: 'Account Settings' },
    { reason: 'other_code', contains: 'other_code' },
  ])('pulseCGEBlockMessage for $reason', ({ reason, want, contains }) => {
    const got = pulseCGEBlockMessage(reason);
    if (want !== undefined) expect(got).toBe(want);
    if (contains !== undefined) expect(got).toContain(contains);
  });

  it.each([
    { name: 'a running game in its Age', state: 'running', age: 'II', want: 'Age II' },
    { name: 'a running game before CGE reports an Age', state: 'running', age: null, want: null },
    { name: 'a finished game, whose Age no longer matters', state: 'finished', age: 'IV', want: null },
  ])('gameAge gives $name: $want', ({ state, age, want }) => {
    expect(gameAge({ ...base2v2, state, age } as PulseMatch)).toBe(want);
  });

  it.each([
    { name: 'my newest game is running', state: 'running', current: 1, failed: null },
    { name: 'my newest game is being launched', state: 'prepared', current: 1, failed: null },
    { name: 'my newest game failed to start', state: 'failed', current: null, failed: 1 },
    { name: 'my newest game is over', state: 'finished', current: null, failed: null },
    { name: 'I have played no game', state: null, current: null, failed: null },
  ])('my matches when $name', ({ state, current, failed }) => {
    const mine = { latest_match: state === null ? undefined : ({ ...base2v2, match_id: 1, state } as PulseMatch) };
    expect(myCurrentMatch(mine)?.match_id ?? null).toBe(current);
    expect(myFailedMatch(mine)?.match_id ?? null).toBe(failed);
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
    {
      name: '1v1 win and loss',
      mode: '1v1' as const,
      state: 'finished' as const,
      spoilerFree: false,
      places: [1, 2],
      want: ['win', 'loss'],
    },
    {
      name: '1v1 tie',
      mode: '1v1' as const,
      state: 'finished' as const,
      spoilerFree: false,
      places: [1, 1],
      want: ['draw', 'draw'],
    },
    {
      name: '3p tie for first',
      mode: '3p' as const,
      state: 'finished' as const,
      spoilerFree: false,
      places: [1, 1, 3],
      want: ['draw', 'draw', 'loss'],
    },
    {
      name: 'spoiler-free hides finished outcome',
      mode: '1v1' as const,
      state: 'finished' as const,
      spoilerFree: true,
      places: [1, 2],
      want: ['neutral', 'neutral'],
    },
    {
      name: 'running match stays neutral',
      mode: '1v1' as const,
      state: 'running' as const,
      spoilerFree: false,
      places: [1, 2],
      want: ['neutral', 'neutral'],
    },
  ])('seatOutcomeTone handles $name', ({ mode, state, spoilerFree, places, want }) => {
    const players: PulseMatchPlayer[] = places.map((place, i) => ({
      seat: i + 1,
      player: `Player${i + 1}`,
      team: null,
      is_fixed_pair: false,
      result: state === 'finished' ? 'finished' : 'pending',
      standing: place,
      score: state === 'finished' ? 200 - place * 10 : null,
      place,
    }));
    const match: PulseMatch = { ...base2v2, mode, state, team_outcome: undefined, players };
    expect(players.map((p) => seatOutcomeTone(match, p, spoilerFree))).toEqual(want);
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

describe('shouldRefreshLobby', () => {
  it.each([
    { name: 'while the lobby is shown', c: { hidden: false, queued: false, ready: false }, want: true },
    { name: 'while hidden, for a queued player not yet ready', c: { hidden: true, queued: true, ready: false }, want: true },
    { name: 'while hidden, for a player not queued', c: { hidden: true, queued: false, ready: false }, want: false },
    { name: 'while hidden, for a player already ready', c: { hidden: true, queued: true, ready: true }, want: false },
  ])('$name: $want', ({ c, want }) => {
    expect(shouldRefreshLobby(c)).toBe(want);
  });
});

describe('readyCheckTag', () => {
  it.each([
    { name: 'names the slot by its start', starts: '2027-01-02T10:00:00Z', want: 'pulse-ready-check-1798884000' },
    { name: 'is the same for the same start written another way', starts: '2027-01-02T11:00:00.000+01:00', want: 'pulse-ready-check-1798884000' },
    { name: 'differs for the next slot', starts: '2027-01-02T10:05:00Z', want: 'pulse-ready-check-1798884300' },
  ])('$name', ({ starts, want }) => {
    expect(readyCheckTag(starts)).toBe(want);
  });
});

describe('shouldPopUpReadyCheck', () => {
  const ready = { potential: true, wanted: true, tabOn: true, phase: 'ready_check', queued: true, ready: false, slot: 'a', shown: null };
  it.each([
    { name: 'a ready check I am in and asked for', over: {}, want: true },
    { name: 'when I have not asked for ready checks on my devices', over: { wanted: false }, want: false },
    { name: 'when this device has notifications off', over: { tabOn: false }, want: false },
    { name: 'when nobody could be matched with me', over: { potential: false }, want: false },
    { name: 'before the ready check opens', over: { phase: 'open' }, want: false },
    { name: 'when I am not queued', over: { queued: false }, want: false },
    { name: 'when I have already said I am ready', over: { ready: true }, want: false },
    { name: 'a second time for the same slot', over: { shown: 'a' }, want: false },
    { name: 'for the next slot after the last one', over: { shown: 'b' }, want: true },
  ])('$name: $want', ({ over, want }) => {
    expect(shouldPopUpReadyCheck({ ...ready, ...over } as Parameters<typeof shouldPopUpReadyCheck>[0])).toBe(want);
  });
});

describe('discordChoice', () => {
  it.each([
    { name: 'a member may turn it on', state: 'member', canTick: true, note: 'You are a member of Invented Server.', link: null },
    { name: 'someone not in the server is pointed to it', state: 'not-member', canTick: false, note: 'Join Invented Server on Discord to get ready checks there.', link: 'discord' },
    { name: 'someone without Discord is pointed to Ways in', state: 'no-login', canTick: false, note: 'Add Discord under Ways in to get ready checks there.', link: 'sign-in' },
    { name: 'a site whose ready checks do not go to Discord says so', state: 'off', canTick: false, note: 'Ready checks are not sent on Discord from this site.', link: null },
    { name: 'when Discord does not answer, nothing is guessed', state: 'unavailable', canTick: false, note: 'Discord is not answering just now, so we cannot check. Try again later.', link: null },
  ])('$name', ({ state, canTick, note, link }) => {
    const got = discordChoice({ state, server: state === 'unavailable' ? undefined : 'Invented Server' } as PulseDiscordStatus);
    expect(got).toEqual({ canTick, note, link });
  });
});

describe('slotIsOver', () => {
  const slot = { starts_at: '2031-01-01T12:30:00Z' } as PulseSlotSummary;
  it.each([
    { name: 'before the slot starts', now: '2031-01-01T12:29:59Z', want: false },
    { name: 'as it starts', now: '2031-01-01T12:30:00Z', want: true },
  ])('$name: $want', ({ now, want }) => {
    expect(slotIsOver(slot, Date.parse(now))).toBe(want);
  });
  it('a slot whose start cannot be read is not over, so nothing is asked for again and again', () => {
    expect(slotIsOver({ starts_at: 'soon' } as PulseSlotSummary, Date.parse('2031-01-01T12:45:00Z'))).toBe(false);
  });
});

describe('seasonTerms', () => {
  it.each([
    { name: 'the usual season', season: { speed: 'superBlitz', card_set: 'mix', rules: 'digital' }, want: 'Superblitz · Random Mix · Digital rules' },
    { name: 'a value with no name yet, shown as it is', season: { speed: 'asyncLong', card_set: 'expansion', rules: 'digital' }, want: 'asyncLong · Expansion · Digital rules' },
  ])('$name', ({ season, want }) => {
    expect(seasonTerms(season)).toBe(want);
  });
});

describe('bandPlace', () => {
  it.each([
    { name: 'a score a quarter of the way along', score: 1100, lo: 1000, hi: 1400, want: { at: 25, outside: null } },
    { name: 'a score at the top', score: 1400, lo: 1000, hi: 1400, want: { at: 100, outside: null } },
    { name: 'a score below the band, drawn at its start', score: 552.5, lo: 607.6, hi: 635.4, want: { at: 0, outside: 'below' } },
    { name: 'a score above the band, drawn at its end', score: 1500, lo: 1000, hi: 1400, want: { at: 100, outside: 'above' } },
    { name: 'a band with no width, drawn in the middle', score: 900, lo: 900, hi: 900, want: { at: 50, outside: null } },
  ])('$name', ({ score, lo, hi, want }) => {
    expect(bandPlace(score, lo, hi)).toEqual(want);
  });
});

describe('pulseQueueStatus', () => {
  it.each([
    {
      name: 'not queued during open phase',
      input: { queued: false, ready: false, phase: 'open' as const, partnerWaiting: false, slotTime: '12:30' },
      want: { state: 'idle', title: 'Not in the queue', detail: 'Join below to play in the 12:30 slot', active: false },
    },
    {
      name: 'not queued with no slot time',
      input: { queued: false, ready: false, phase: 'open' as const, partnerWaiting: false, slotTime: '' },
      want: { state: 'idle', title: 'Not in the queue', detail: 'Join below to play in the next slot', active: false },
    },
    {
      name: 'queued and searching during open phase',
      input: { queued: true, ready: false, phase: 'open' as const, partnerWaiting: false, slotTime: '12:30' },
      want: { state: 'queued', title: "You're in the queue", detail: 'Searching for players for the 12:30 slot', active: true },
    },
    {
      name: 'queued and waiting for a mutual 2v2 partner',
      input: { queued: true, ready: false, phase: 'open' as const, partnerWaiting: true, slotTime: '12:30' },
      want: { state: 'queued', title: "You're in the queue", detail: 'Waiting for a mutual 2v2 partner for the 12:30 slot', active: true },
    },
    {
      name: 'queued during ready check, not yet ready',
      input: { queued: true, ready: false, phase: 'ready_check' as const, partnerWaiting: false, slotTime: '12:30' },
      want: { state: 'ready_check', title: 'Ready check open', detail: 'Confirm below before the window closes', active: true },
    },
    {
      name: 'queued and locked in ready',
      input: { queued: true, ready: true, phase: 'ready_check' as const, partnerWaiting: false, slotTime: '12:30' },
      want: { state: 'ready', title: 'Locked in & ready', detail: 'Your game will launch automatically in the TTA app', active: true },
    },
    {
      name: 'queued and ready while launching',
      input: { queued: true, ready: true, phase: 'launching' as const, partnerWaiting: false, slotTime: '12:30' },
      want: { state: 'launching', title: 'Launching games', detail: 'Watch for your table in the TTA app', active: true },
    },
  ])('$name', ({ input, want }) => {
    expect(pulseQueueStatus(input)).toEqual(want);
  });
});

describe('sit-out condolence notice', () => {
  const makeStorage = () => {
    const map = new Map<string, string>();
    return {
      getItem: (k: string) => map.get(k) ?? null,
      setItem: (k: string, v: string) => {
        map.set(k, v);
      },
    };
  };

  it('shows when sitout_priority > 0 and not yet seen or muted', async () => {
    const { shouldShowSitoutNotice, dismissSitoutNotice, SITOUT_NOTICE_MUTED_KEY, SITOUT_NOTICE_SEEN_KEY } = await import('./pulse');
    const storage = makeStorage();
    const mine = { sitout_priority: 1, last_sitout_at: '2026-12-23T18:00:00Z' };
    expect(shouldShowSitoutNotice(mine, storage)).toBe(true);
    expect(shouldShowSitoutNotice({ sitout_priority: 0, last_sitout_at: null }, storage)).toBe(false);

    dismissSitoutNotice('2026-12-23T18:00:00Z', false, storage);
    expect(storage.getItem(SITOUT_NOTICE_SEEN_KEY)).toBe('2026-12-23T18:00:00Z');
    expect(storage.getItem(SITOUT_NOTICE_MUTED_KEY)).toBeNull();
    expect(shouldShowSitoutNotice(mine, storage)).toBe(false);
    // A newer sit-out shows again when only dismissed, not muted.
    expect(shouldShowSitoutNotice({ sitout_priority: 2, last_sitout_at: '2026-12-23T18:30:00Z' }, storage)).toBe(true);

    dismissSitoutNotice('2026-12-23T18:30:00Z', true, storage);
    expect(storage.getItem(SITOUT_NOTICE_MUTED_KEY)).toBe('1');
    expect(shouldShowSitoutNotice({ sitout_priority: 3, last_sitout_at: '2026-12-23T19:00:00Z' }, storage)).toBe(false);
  });
});

describe('sitoutInlineNotice', () => {
  const body = "We couldn't fit everyone into a game last slot, so you automatically have priority for your next slot once you confirm ready.";
  it.each([
    { name: 'no queue data', mine: null, want: null },
    { name: 'no active sit-out priority', mine: { sitout_priority: 0, last_sitout_at: null }, want: null },
    { name: 'priority without timestamp', mine: { sitout_priority: 1, last_sitout_at: null }, want: null },
    {
      name: 'single missed slot',
      mine: { sitout_priority: 1, last_sitout_at: '2026-12-23T18:00:00Z' },
      want: { title: 'Missed the last slot — priority active', body },
    },
    {
      name: 'multiple missed slots in a row',
      mine: { sitout_priority: 3, last_sitout_at: '2026-12-23T19:00:00Z' },
      want: { title: 'Missed 3 slots in a row — priority active', body },
    },
  ])('$name', ({ mine, want }) => {
    expect(sitoutInlineNotice(mine)).toEqual(want);
  });
});

describe('alertsKept', () => {
  const saved = { modes: ['3p' as const], fallback_modes: ['1v1' as const], partners: [], auto_requeue: true, notify_discord: true, notify_push: false };
  it.each([
    ['devices turned on, the rest kept', saved, { notifyPush: true }, { modes: ['3p'], fallbackModes: ['1v1'], autoRequeue: true, notifyDiscord: true, notifyPush: true }],
    ['Discord turned off, the rest kept', saved, { notifyDiscord: false }, { modes: ['3p'], fallbackModes: ['1v1'], autoRequeue: true, notifyDiscord: false, notifyPush: false }],
    ['nothing saved yet: the queue defaults', null, { notifyPush: true }, { modes: ['1v1'], fallbackModes: [], autoRequeue: false, notifyDiscord: false, notifyPush: true }],
    ['no modes saved: the queue defaults', { ...saved, modes: [] as '3p'[], fallback_modes: [] as '1v1'[] }, { notifyPush: true }, { modes: ['1v1'], fallbackModes: [], autoRequeue: true, notifyDiscord: true, notifyPush: true }],
  ])('%s', (_name, prefs, change, want) => {
    const got = alertsKept(prefs, change);
    expect({ modes: got.modes, fallbackModes: got.fallbackModes, ...got.choices }).toEqual(want);
  });
});

describe('parsePlayerFilter', () => {
  it('parses comma-separated names as ANY and + / and as ALL', () => {
    expect(parsePlayerFilter('')).toEqual({ players: [], matchAll: false });
    expect(parsePlayerFilter('  Alice  ')).toEqual({ players: ['Alice'], matchAll: false });
    expect(parsePlayerFilter('Alice, Bob, alice')).toEqual({ players: ['Alice', 'Bob'], matchAll: false });
    expect(parsePlayerFilter('Alice and Bob')).toEqual({ players: ['Alice', 'Bob'], matchAll: true });
    expect(parsePlayerFilter('Alice + Bob + Carol')).toEqual({ players: ['Alice', 'Bob', 'Carol'], matchAll: true });
  });
});

describe('splitPulseFilterTrailing', () => {
  it.each([
    ['single token', 'dan', { prefix: '', query: 'dan' }],
    ['after comma', 'Alice, da', { prefix: 'Alice, ', query: 'da' }],
    ['after plus', 'Alice + da', { prefix: 'Alice + ', query: 'da' }],
    ['after and', 'Alice and da', { prefix: 'Alice and ', query: 'da' }],
    ['trailing separator', 'Alice, ', { prefix: 'Alice, ', query: '' }],
    ['name containing and', 'Alexander', { prefix: '', query: 'Alexander' }],
  ])('%s', (_name, input, want) => {
    expect(splitPulseFilterTrailing(input)).toEqual(want);
  });
});

describe('resolvePulsePlayerFilter', () => {
  const known = ['Alice', 'AlphaBot', 'DANeo', 'DanTest', 'Pigeonpostman'];
  it.each([
    ['empty input', '', { players: [], matchAll: false }],
    ['exact match stays single', 'daneo', { players: ['DANeo'], matchAll: false }],
    ['partial expands to matching players for ANY', 'dan', { players: ['DANeo', 'DanTest'], matchAll: false }],
    ['partial comma list expands', 'Alice, pi', { players: ['Alice', 'Pigeonpostman'], matchAll: false }],
    ['partial ALL resolves unique match', 'Alice + pi', { players: ['Alice', 'Pigeonpostman'], matchAll: true }],
    ['partial ALL leaves ambiguous token as typed', 'Alice and dan', { players: ['Alice', 'dan'], matchAll: true }],
    ['unknown name passes through', 'Nobody', { players: ['Nobody'], matchAll: false }],
  ])('%s', (_name, input, want) => {
    expect(resolvePulsePlayerFilter(input, known)).toEqual(want);
  });
});

describe('pulseMatchesQueryParams', () => {
  it.each([
    ['empty query', {}, ''],
    ['omits mode all and page 1', { season: 's1', mode: 'all' as const, page: 1, limit: 20 }, 'season=s1&limit=20'],
    [
      'includes mode, trimmed players, match_all, page, and limit',
      { season: 's1', mode: '2v2' as const, players: [' Alice ', '', 'Bob'], matchAll: true, page: 2, limit: 20 },
      'season=s1&mode=2v2&player=Alice&player=Bob&match_all=true&page=2&limit=20',
    ],
    ['only finished matches with a video, at one game', { state: 'finished' as const, withVideo: true, game: 7 }, 'state=finished&with_video=true&game=7'],
    ['omits match_all without players', { matchAll: true, players: [] }, ''],
  ])('%s', (_name, query, want) => {
    expect(pulseMatchesQueryParams(query)).toBe(want);
  });
});

describe('nextLoadOnError', () => {
  it.each([
    ['initial loading fails', { kind: 'loading' }, 'boom', undefined, { kind: 'error', message: 'boom' }],
    ['ready state with current data stays ready', { kind: 'ready' }, 'boom', true, { kind: 'ready' }],
    ['ready state for a different query shows error', { kind: 'ready' }, 'boom', false, { kind: 'error', message: 'boom' }],
  ])('%s', (_name, current, message, hasCurrentData, want) => {
    expect(nextLoadOnError(current, message, hasCurrentData)).toEqual(want);
  });
});

describe('groupMatchesByDay', () => {
  const mkMatch = (id: number, finishedAt: string): PulseMatch => ({
    match_id: id,
    season_slug: 's1',
    mode: '1v1',
    game_code: null,
    game_name: 'Pulse 1v1',
    state: 'finished',
    created_at: finishedAt,
    finished_at: finishedAt,
    ruling_note: '',
    videos: 0,
    players: [],
  });

  it('groups matches by calendar day in the viewer timezone with Today/Yesterday labels', () => {
    const nowMs = Date.parse('2026-12-26T20:00:00Z');
    const groups = groupMatchesByDay(
      [
        mkMatch(1, '2026-12-26T18:00:00Z'),
        mkMatch(2, '2026-12-26T09:00:00Z'),
        mkMatch(3, '2026-12-25T23:30:00Z'),
        mkMatch(4, '2026-12-20T12:00:00Z'),
      ],
      'UTC',
      nowMs,
    );
    expect(groups.map((g) => ({ key: g.key, label: g.label, ids: g.matches.map((m) => m.match_id) }))).toEqual([
      { key: '2026-12-26', label: 'Today', ids: [1, 2] },
      { key: '2026-12-25', label: 'Yesterday', ids: [3] },
      { key: '2026-12-20', label: expect.stringContaining('2026'), ids: [4] },
    ]);
  });
});

describe('calibrationBadge', () => {
  it.each([
    { name: 'capped mode appends asterisk', credits: 2, target: 5, maxPerOpp: 2, want: '2/5*' },
    { name: 'uncapped 3p mode omits asterisk', credits: 2, target: 4, maxPerOpp: 0, want: '2/4' },
  ])('$name', ({ credits, target, maxPerOpp, want }) => {
    expect(calibrationBadge(credits, target, maxPerOpp)).toBe(want);
  });
});

describe('calibrationTooltip', () => {
  it.each([
    {
      name: 'capped individual with singular opponent',
      credits: 2,
      target: 5,
      opponents: 1,
      maxPerOpp: 2,
      isPair: false,
      want: 'Uncalibrated — 2/5 calibration credits across 1 opponent. At most 2 games per opponent count (at least 3 opponents needed).',
    },
    {
      name: 'capped individual with multiple opponents',
      credits: 4,
      target: 5,
      opponents: 2,
      maxPerOpp: 2,
      isPair: false,
      want: 'Uncalibrated — 4/5 calibration credits across 2 opponents. At most 2 games per opponent count (at least 3 opponents needed).',
    },
    {
      name: 'capped pair with singular opposing pair',
      credits: 1,
      target: 5,
      opponents: 1,
      maxPerOpp: 2,
      isPair: true,
      want: 'Uncalibrated — 1/5 calibration credits across 1 opposing pair. At most 2 games per opposing pair count (at least 3 opposing pairs needed).',
    },
    {
      name: 'capped pair with multiple opposing pairs',
      credits: 3,
      target: 5,
      opponents: 2,
      maxPerOpp: 2,
      isPair: true,
      want: 'Uncalibrated — 3/5 calibration credits across 2 opposing pairs. At most 2 games per opposing pair count (at least 3 opposing pairs needed).',
    },
    {
      name: 'uncapped mode shows game count',
      credits: 2,
      target: 4,
      opponents: 2,
      maxPerOpp: 0,
      isPair: false,
      want: 'Uncalibrated — 2/4 calibration games played.',
    },
  ])('$name', ({ credits, target, opponents, maxPerOpp, isPair, want }) => {
    expect(calibrationTooltip(credits, target, opponents, maxPerOpp, isPair)).toBe(want);
  });
});

describe('formatModeBonus and overallModesTooltip', () => {
  it.each([
    {
      name: 'single mode played shows dash',
      row: { mode_bonus: 0, mode_primary: '1v1' as const, mode_1v1_score: 1300 },
      wantBadge: '—',
      wantTip:
        'Overall mode adjustment: 0 (1v1: 1300 (base) · 3p: — · 4p: —). Strongest format sets your base; other formats add 7% above 900 (ramped to calibration).',
    },
    {
      name: 'all three modes positive',
      row: {
        mode_bonus: 56,
        mode_primary: '1v1' as const,
        mode_1v1_score: 1300,
        mode_3p_score: 1300,
        mode_4p_score: 1300,
        mode_3p_uplift: 28,
        mode_4p_uplift: 28,
      },
      wantBadge: '+56',
      wantTip:
        'Overall mode adjustment: +56 (1v1: 1300 (base) · 3p: 1300 [+28] · 4p: 1300 [+28]). Strongest format sets your base; other formats add 7% above 900 (ramped to calibration).',
    },
    {
      name: 'negative adjustment formatted with minus',
      row: {
        mode_bonus: -5,
        mode_primary: '1v1' as const,
        mode_1v1_score: 1300,
        mode_3p_score: 612.8,
        mode_3p_uplift: -5,
      },
      wantBadge: '−5',
      wantTip:
        'Overall mode adjustment: −5 (1v1: 1300 (base) · 3p: 613 [−5] · 4p: —). Strongest format sets your base; other formats add 7% above 900 (ramped to calibration).',
    },
    {
      name: 'small negative adjustment rounding to zero omits minus sign',
      row: {
        mode_bonus: -0.2,
        mode_primary: '1v1' as const,
        mode_1v1_score: 1300,
        mode_3p_score: 899.6,
        mode_3p_uplift: -0.2,
      },
      wantBadge: '0',
      wantTip:
        'Overall mode adjustment: 0 (1v1: 1300 (base) · 3p: 900 [0] · 4p: —). Strongest format sets your base; other formats add 7% above 900 (ramped to calibration).',
    },
  ])('$name', ({ row, wantBadge, wantTip }) => {
    expect(formatModeBonus(row)).toBe(wantBadge);
    expect(overallModesTooltip(row)).toBe(wantTip);
  });
});

describe('recordColumnHeading, standingRecord, and formatStandingRecord', () => {
  it.each([
    { mode: 'overall' as const, want: { main: 'W–L', sub: 'd' } },
    { mode: '3p' as const, want: { main: '1st–2nd–3rd' } },
    { mode: '4p' as const, want: { main: '1st–2nd–3rd–4th' } },
  ])('heading for $mode', ({ mode, want }) => {
    expect(recordColumnHeading(mode)).toEqual(want);
  });

  it.each([
    {
      name: '3p with placements',
      mode: '3p' as const,
      row: { wins: 2, draws: 0, losses: 1, placements: [2, 1, 0] },
      want: { kind: 'placements' as const, counts: [2, 1, 0] },
      wantText: '2–1–0',
    },
    {
      name: '4p with placements',
      mode: '4p' as const,
      row: { wins: 1, draws: 0, losses: 3, placements: [1, 1, 1, 1] },
      want: { kind: 'placements' as const, counts: [1, 1, 1, 1] },
      wantText: '1–1–1–1',
    },
    {
      name: '3p missing placements falls back to wld',
      mode: '3p' as const,
      row: { wins: 1, draws: 0, losses: 2 },
      want: { kind: 'wld' as const, wins: 1, losses: 2, draws: 0 },
      wantText: '1–2',
    },
    {
      name: '1v1 with draw',
      mode: '1v1' as const,
      row: { wins: 5, draws: 1, losses: 2 },
      want: { kind: 'wld' as const, wins: 5, losses: 2, draws: 1 },
      wantText: '5–2 (1d)',
    },
    {
      name: 'overall without draws',
      mode: 'overall' as const,
      row: { wins: 5, draws: 0, losses: 2 },
      want: { kind: 'wld' as const, wins: 5, losses: 2, draws: 0 },
      wantText: '5–2',
    },
  ])('$name', ({ mode, row, want, wantText }) => {
    expect(standingRecord(mode, row)).toEqual(want);
    expect(formatStandingRecord(mode, row)).toBe(wantText);
  });
});

describe('formatWinRate', () => {
  it.each([
    { name: 'zero games', row: { wins: 0, draws: 0, games: 0 }, want: '—' },
    { name: '13-0-6', row: { wins: 13, draws: 0, games: 19 }, want: '68.4%' },
    { name: '12-1-11 counts draw as half win', row: { wins: 12, draws: 1, games: 24 }, want: '52.1%' },
    { name: '0%', row: { wins: 0, draws: 0, games: 5 }, want: '0.0%' },
    { name: '100%', row: { wins: 5, draws: 0, games: 5 }, want: '100.0%' },
  ])('$name', ({ row, want }) => {
    expect(formatWinRate(row)).toBe(want);
  });
});

describe('inactivityNote', () => {
  it.each([
    {
      name: 'tier 5 max',
      maxTier: 5,
      want: 'Inactivity tier (0–5): +1 per idle week, −1 per game. Penalty: 0 / −15 / −55 / −120 / −215 / −350.',
    },
    {
      name: 'tier 3 max',
      maxTier: 3,
      want: 'Inactivity tier (0–3): +1 per idle week, −1 per game. Penalty: 0 / −15 / −55 / −120.',
    },
    {
      name: 'clamps above 5 to 5',
      maxTier: 99,
      want: 'Inactivity tier (0–5): +1 per idle week, −1 per game. Penalty: 0 / −15 / −55 / −120 / −215 / −350.',
    },
  ])('$name', ({ maxTier, want }) => {
    expect(inactivityNote(maxTier)).toBe(want);
  });
});

describe('decayTooltip', () => {
  it.each([
    { name: 'active tier 0', tier: 0, penalty: 0, want: undefined },
    { name: 'zero penalty', tier: 1, penalty: 0, want: undefined },
    { name: 'tier 1 decay', tier: 1, penalty: 15, want: 'Includes −15 inactivity decay (Tier 1).' },
  ])('$name', ({ tier, penalty, want }) => {
    expect(decayTooltip(tier, penalty)).toBe(want);
  });
});

describe('ratingBandTooltip', () => {
  it.each([
    {
      name: 'no dependencies',
      score: 1464.2,
      lo: 1301,
      hi: 1591,
      deps: undefined,
      sealedNow: undefined,
      want: 'Now 1464 (−163 / +127)',
    },
    {
      name: 'empty dependencies list',
      score: 1464.2,
      lo: 1301,
      hi: 1591,
      deps: [],
      sealedNow: null,
      want: 'Now 1464 (−163 / +127)',
    },
    {
      name: 'sealed now negative delta without dependencies',
      score: 1090.9,
      lo: 978,
      hi: 1182,
      deps: [],
      sealedNow: 1072.2,
      want: 'Now 1091 (−113 / +91) · If sealed now: 1072 (−19)',
    },
    {
      name: 'sealed now positive delta without dependencies',
      score: 843.0,
      lo: 734,
      hi: 1036,
      deps: undefined,
      sealedNow: 871.5,
      want: 'Now 843 (−109 / +193) · If sealed now: 872 (+29)',
    },
    {
      name: 'sealed now zero delta',
      score: 1200.1,
      lo: 1100,
      hi: 1300,
      deps: undefined,
      sealedNow: 1200.4,
      want: 'Now 1200 (−100 / +100) · If sealed now: 1200 (0)',
    },
    {
      name: 'lists capped and uncapped dependencies',
      score: 1464.2,
      lo: 1301,
      hi: 1591,
      deps: [
        { player: 'CobaltFox', calibration_games: 3, calibration_target: 5, capped: true },
        { player: 'PineOwl', calibration_games: 2, calibration_target: 4, capped: false },
      ],
      sealedNow: 1434.1,
      want: 'Now 1464 (−163 / +127) · If sealed now: 1434 (−30) · Depends on: CobaltFox (3/5*), PineOwl (2/4)',
    },
  ])('$name', ({ score, lo, hi, deps, sealedNow, want }) => {
    expect(ratingBandTooltip(score, lo, hi, deps, sealedNow)).toBe(want);
  });
});

describe('matchesPlayerFilter', () => {
  it.each([
    { name: 'empty term matches', names: ['DANeo'], term: '', want: true },
    { name: 'whitespace term matches', names: ['DANeo'], term: '   ', want: true },
    { name: 'partial case-insensitive match', names: ['DANeo'], term: 'dan', want: true },
    { name: 'comma-separated positive terms', names: ['Sugoi'], term: 'dan, sug', want: true },
    { name: 'comma-separated non-match', names: ['YLLE'], term: 'dan, sug', want: false },
    { name: 'minus exclusion hides match', names: ['DANeo'], term: '-dan', want: false },
    { name: 'bang exclusion keeps non-match', names: ['Sugoi'], term: '!dan', want: true },
  ])('$name', ({ names, term, want }) => {
    expect(matchesPlayerFilter(names, term)).toBe(want);
  });
});

describe('standingWinRateValue and standings sorting', () => {
  it('returns null for zero games and numeric percent otherwise', () => {
    expect(standingWinRateValue({ wins: 0, draws: 0, games: 0 })).toBeNull();
    expect(standingWinRateValue({ wins: 13, draws: 0, games: 19 })).toBeCloseTo(68.421, 2);
    expect(standingWinRateValue({ wins: 12, draws: 1, games: 24 })).toBeCloseTo(52.083, 2);
  });

  const makeRow = (overrides: Partial<PulseStandingRow> & { player: string }): PulseStandingRow => ({
    rank: 0,
    rating: 1500,
    conservative_rating: 1200,
    inactivity_tier: 0,
    inactivity_penalty: 0,
    mode_bonus: 0,
    provisional: false,
    calibration_games: 5,
    calibration_target: 5,
    calibration_opponents: 3,
    games: 5,
    wins: 3,
    draws: 0,
    losses: 2,
    ...overrides,
  });

  it('sorts individual rows cleanly with unranked last on rank and zero-game last on winRate', () => {
    const rows: PulseStandingRow[] = [
      makeRow({ player: 'Unranked', rank: 0, provisional: true, games: 0, wins: 0, losses: 0 }),
      makeRow({ player: 'Second', rank: 2, games: 10, wins: 5, losses: 5 }),
      makeRow({ player: 'First', rank: 1, games: 10, wins: 5, losses: 2 }),
    ];
    expect(sortRows(rows, PULSE_STANDING_SORT, { col: 'rank', desc: false }).map((r) => r.player)).toEqual([
      'First',
      'Second',
      'Unranked',
    ]);
    expect(sortRows(rows, PULSE_STANDING_SORT, { col: 'winRate', desc: true }).map((r) => r.player)).toEqual([
      'Second',
      'First',
      'Unranked',
    ]);
    expect(sortRows(rows, PULSE_STANDING_SORT, { col: 'record', desc: true }).map((r) => r.player)).toEqual([
      'First',
      'Second',
      'Unranked',
    ]);
    const shieldedRows: PulseStandingRow[] = [
      makeRow({ player: 'Prov', provisional: true, upset_shield: 0 }),
      makeRow({ player: 'Low', upset_shield: 2 }),
      makeRow({ player: 'High', upset_shield: 7 }),
    ];
    expect(sortRows(shieldedRows, PULSE_STANDING_SORT, { col: 'shield', desc: true }).map((r) => r.player)).toEqual([
      'High',
      'Low',
      'Prov',
    ]);
  });

  it('sorts fixed pairs by team name or players and unranked last on rank', () => {
    const mkPair = (overrides: Partial<PulsePairStandingRow> & { player_a: string; player_b: string }): PulsePairStandingRow => ({
      rank: 0,
      rating: 1500,
      conservative_rating: 1200,
      inactivity_tier: 0,
      inactivity_penalty: 0,
      upset_shield: 0,
      provisional: false,
      calibration_games: 5,
      calibration_target: 5,
      calibration_opponents: 3,
      games: 5,
      wins: 3,
      draws: 0,
      losses: 2,
      ...overrides,
    });
    const pairs: PulsePairStandingRow[] = [
      mkPair({ player_a: 'Zed', player_b: 'Yak', rank: 0, provisional: true, games: 0, wins: 0, losses: 0 }),
      mkPair({ player_a: 'Bob', player_b: 'Dan', team_name: 'Alpha Pair', rank: 2 }),
      mkPair({ player_a: 'Eve', player_b: 'Fay', rank: 1 }),
    ];
    expect(sortRows(pairs, PULSE_PAIR_SORT, { col: 'rank', desc: false }).map((p) => p.player_a)).toEqual([
      'Eve',
      'Bob',
      'Zed',
    ]);
    expect(sortRows(pairs, PULSE_PAIR_SORT, { col: 'player', desc: false }).map((p) => p.player_a)).toEqual([
      'Bob',
      'Eve',
      'Zed',
    ]);
    const shieldedPairs: PulsePairStandingRow[] = [
      mkPair({ player_a: 'Zed', player_b: 'Yak', provisional: true, upset_shield: 0 }),
      mkPair({ player_a: 'Bob', player_b: 'Dan', upset_shield: 1 }),
      mkPair({ player_a: 'Eve', player_b: 'Fay', upset_shield: 5 }),
    ];
    expect(sortRows(shieldedPairs, PULSE_PAIR_SORT, { col: 'shield', desc: true }).map((p) => p.player_a)).toEqual([
      'Eve',
      'Bob',
      'Zed',
    ]);
  });
});

describe('effectiveSealLeadDays, ratingBandNote, and seasonSealNotice', () => {
  const short8d = (seal_lead_days: number) => ({
    starts_at: '2026-12-24T00:00:00Z',
    ends_at: '2027-01-01T00:00:00Z',
    seal_lead_days,
  });
  const long90d = (seal_lead_days: number) => ({
    starts_at: '2027-01-01T00:00:00Z',
    ends_at: '2027-04-01T00:00:00Z',
    seal_lead_days,
  });

  it.each([
    { name: 'missing season', season: undefined, want: null },
    { name: '8-day season with 2-day cutoff', season: short8d(2), want: 2 },
    { name: '8-day season with default 14-day cutoff', season: short8d(14), want: 0 },
    { name: '90-day season with default 14-day cutoff', season: long90d(14), want: 14 },
    { name: '90-day season with cutoff disabled', season: long90d(0), want: 0 },
  ])('effectiveSealLeadDays: $name', ({ season, want }) => {
    expect(effectiveSealLeadDays(season)).toBe(want);
  });

  it.each([
    {
      name: 'default 14 days',
      season: long90d(14),
      want: 'Projected score range once uncalibrated opponents finish 5 games (seals 2 weeks before season end). Dot = current score, tick = if sealed now.',
    },
    {
      name: 'disabled (0 days)',
      season: long90d(0),
      want: 'Projected score range once uncalibrated opponents finish 5 games (seals at season end). Dot = current score, tick = if sealed now.',
    },
    {
      name: 'short season with 14-day default',
      season: short8d(14),
      want: 'Projected score range once uncalibrated opponents finish 5 games (seals at season end). Dot = current score, tick = if sealed now.',
    },
    {
      name: '1 day',
      season: long90d(1),
      want: 'Projected score range once uncalibrated opponents finish 5 games (seals 1 day before season end). Dot = current score, tick = if sealed now.',
    },
    {
      name: '2 days',
      season: short8d(2),
      want: 'Projected score range once uncalibrated opponents finish 5 games (seals 2 days before season end). Dot = current score, tick = if sealed now.',
    },
  ])('ratingBandNote: $name', ({ season, want }) => {
    expect(ratingBandNote(5, season)).toBe(want);
  });

  it.each([
    { name: 'default 14 days omits notice', season: long90d(14), want: null },
    { name: 'disabled (0 days)', season: long90d(0), want: 'For this season, calibration seals when the season ends.' },
    { name: '1 day', season: long90d(1), want: 'For this season, calibration seals 1 day before the end (everyone can still play).' },
    { name: '2 days', season: short8d(2), want: 'For this season, calibration seals 2 days before the end (everyone can still play).' },
  ])('seasonSealNotice: $name', ({ season, want }) => {
    expect(seasonSealNotice(season)).toBe(want);
  });
});

describe('needsOneAccountConfirmation', () => {
  it.each([
    { name: 'signed out / unloaded queue', mine: null, want: false },
    { name: 'not yet confirmed', mine: { one_account_confirmed: false }, want: true },
    { name: 'missing field defaults to needing confirmation', mine: {}, want: true },
    { name: 'already confirmed', mine: { one_account_confirmed: true }, want: false },
  ])('$name', ({ mine, want }) => {
    expect(needsOneAccountConfirmation(mine)).toBe(want);
  });
});

describe('needsTimeoutWarningConfirmation and sit-out suppression', () => {
  it.each([
    { name: 'signed out / unloaded queue', mine: null, want: false },
    { name: 'not flagged', mine: { queued: false, timeout_low_priority: false }, want: false },
    { name: 'flagged and entering queue', mine: { queued: false, timeout_low_priority: true }, want: true },
    { name: 'flagged and already queued in current slot', mine: { queued: true, timeout_low_priority: true }, want: false },
  ])('needsTimeoutWarningConfirmation: $name', ({ mine, want }) => {
    expect(needsTimeoutWarningConfirmation(mine)).toBe(want);
  });

  it('suppresses sit-out modal and inline notice when timeout_low_priority is true', () => {
    const mine = { sitout_priority: 2, last_sitout_at: '2027-01-02T12:00:00Z', timeout_low_priority: true };
    expect(shouldShowSitoutNotice(mine, null)).toBe(false);
    expect(sitoutInlineNotice(mine)).toBeNull();
  });
});

describe('Upset Shield helpers', () => {
  it.each([
    { delta: null, want: null },
    { delta: undefined, want: null },
    { delta: 0, want: null },
    { delta: 1, want: '+1🛡' },
    { delta: -1, want: '−1🛡' },
    { delta: -5, want: '−5🛡' },
  ])('shieldDeltaBadge($delta) = $want', ({ delta, want }) => {
    expect(shieldDeltaBadge(delta)).toBe(want);
  });

  it.each([
    { delta: 0, after: 4, want: undefined },
    { delta: 1, after: 4, want: 'Heavy-favorite win: +1 Upset Shield (4/10).' },
    { delta: -1, after: 0, want: 'Upset Shield absorbed 10% of this upset loss; 1 charge spent (0/10 left).' },
    { delta: -5, after: 3, want: 'Upset Shield absorbed 50% of this upset loss; 5 charges spent (3/10 left).' },
  ])('shieldDeltaTooltip($delta, $after)', ({ delta, after, want }) => {
    expect(shieldDeltaTooltip(delta, after, 10)).toBe(want);
  });

  it('shieldTooltip summarizes capacity and rules', () => {
    expect(shieldTooltip(4, 10)).toContain('4/10');
    expect(shieldTooltip(4, 10)).toContain('Charges add no bonus rating points.');
  });

  it('shieldNote explains the column rule', () => {
    expect(shieldNote(10)).toContain('0–10');
    expect(shieldNote(10)).toContain('E ≥ 90%');
  });
});

describe('defaultPulseSeasonSlug', () => {
  const s = (slug: string, starts_at: string, ends_at: string) => ({ slug, starts_at, ends_at });
  const active = s('christmas', '2026-12-23T08:06:00Z', '2027-01-01T12:00:00Z');
  const next = s('january', '2027-01-01T12:00:00Z', '2027-04-01T12:00:00Z');
  const ended = s('autumn', '2026-09-01T00:00:00Z', '2026-12-01T00:00:00Z');

  it.each([
    { name: 'active + future scheduled picks active', list: [next, active], now: '2026-12-31T12:00:00Z', want: 'christmas' },
    { name: 'ended + future scheduled picks most recently started', list: [next, ended], now: '2026-12-15T00:00:00Z', want: 'autumn' },
    { name: 'exact rollover picks next season', list: [next, active], now: '2027-01-01T12:00:00Z', want: 'january' },
    { name: 'only future scheduled falls back to first', list: [next], now: '2026-12-31T12:00:00Z', want: 'january' },
    { name: 'empty list returns empty string', list: [], now: '2026-12-31T12:00:00Z', want: '' },
  ])('$name', ({ list, now, want }) => {
    expect(defaultPulseSeasonSlug(list, Date.parse(now))).toBe(want);
  });
});

describe('formatPulseSeasonWindow', () => {
  const season = { starts_at: '2026-12-01T12:00:00Z', ends_at: '2027-01-15T12:00:00Z', seal_lead_days: 14 };

  it.each([
    { name: 'upcoming days', now: '2026-11-28T12:00:00Z', wantDeadline: 'Starts in 3d' },
    { name: 'upcoming hours', now: '2026-12-01T06:00:00Z', wantDeadline: 'Starts in 6h' },
    { name: 'upcoming minutes', now: '2026-12-01T11:40:00Z', wantDeadline: 'Starts in 20m' },
    { name: 'days left', now: '2027-01-01T12:00:00Z', wantDeadline: '14d left' },
    { name: 'hours left', now: '2027-01-15T06:00:00Z', wantDeadline: 'Ends in 6h' },
    { name: 'minutes left', now: '2027-01-15T11:40:00Z', wantDeadline: 'Ends in 20m' },
    { name: 'ended', now: '2027-01-16T00:00:00Z', wantDeadline: 'Season ended' },
  ])('$name', ({ now, wantDeadline }) => {
    const got = formatPulseSeasonWindow(season, Date.parse(now), 'UTC');
    expect(got.deadline).toBe(wantDeadline);
    expect(got.range).toMatch(/Dec|12/);
    expect(got.tooltip).toContain('Calibration seals:');
  });
});

describe('pulseSeasonStatus', () => {
  const season = { name: 'Christmas Season', starts_at: '2026-12-23T08:06:00Z', ends_at: '2027-01-01T12:00:00Z' };

  it.each([
    { name: 'before start is upcoming', now: '2026-12-20T00:00:00Z', status: 'upcoming' as const, icon: '⏳', label: '⏳ Christmas Season', tone: 'warn' },
    { name: 'at start is ongoing', now: '2026-12-23T08:06:00Z', status: 'ongoing' as const, icon: '🟢', label: '🟢 Christmas Season', tone: 'good' },
    { name: 'during season is ongoing', now: '2026-12-30T00:00:00Z', status: 'ongoing' as const, icon: '🟢', label: '🟢 Christmas Season', tone: 'good' },
    { name: 'at end is finished', now: '2027-01-01T12:00:00Z', status: 'finished' as const, icon: '🏁', label: '🏁 Christmas Season', tone: 'muted' },
  ])('$name', ({ now, status, icon, label, tone }) => {
    expect(pulseSeasonStatus(season, Date.parse(now))).toBe(status);
    expect(pulseSeasonStatusIcon(status)).toBe(icon);
    expect(pulseSeasonOptionLabel(season, Date.parse(now))).toBe(label);
    expect(pulseSeasonStatusBadge(status).tone).toBe(tone);
  });
});

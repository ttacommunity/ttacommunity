import { describe, expect, it } from 'vitest';
import {
  canJoinPulse,
  formatCountdown,
  formatMatchResult,
  isAssignedCreator,
  isMatchParticipant,
  moveMode,
  slotCountdown,
  toggleMode,
  type PulseMatch,
  type PulsePreferenceMode,
  type PulseSlotSummary,
} from './pulse';

describe('pulse preference ordering', () => {
  it('toggles modes on and off while preserving order', () => {
    let modes: PulsePreferenceMode[] = [];
    modes = toggleMode(modes, '2v2_fixed');
    modes = toggleMode(modes, '1v1');
    expect(modes).toEqual(['2v2_fixed', '1v1']);
    modes = toggleMode(modes, '2v2_fixed');
    expect(modes).toEqual(['1v1']);
  });

  it('moves modes up and down and ignores out-of-bounds steps', () => {
    const start: PulsePreferenceMode[] = ['1v1', '3p', '4p'];
    expect(moveMode(start, 1, -1)).toEqual(['3p', '1v1', '4p']);
    expect(moveMode(start, 1, 1)).toEqual(['1v1', '4p', '3p']);
    expect(moveMode(start, 0, -1)).toEqual(['1v1', '3p', '4p']);
    expect(moveMode(start, 2, 1)).toEqual(['1v1', '3p', '4p']);
  });

  it.each([
    { modes: [] as PulsePreferenceMode[], partner: '', want: false },
    { modes: ['1v1'] as PulsePreferenceMode[], partner: '', want: true },
    { modes: ['2v2_fixed'] as PulsePreferenceMode[], partner: '', want: false },
    { modes: ['2v2_fixed'] as PulsePreferenceMode[], partner: '  ', want: false },
    { modes: ['2v2_fixed', '1v1'] as PulsePreferenceMode[], partner: 'PulseBeta', want: true },
  ])('canJoinPulse($modes, $partner) = $want', ({ modes, partner, want }) => {
    expect(canJoinPulse(modes, partner)).toBe(want);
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
    manual: false,
    players: [
      { seat: 1, player: 'Alpha', cge_login: 'Alpha', team: 1, is_fixed_pair: true, result: 'finished', standing: 1, score: 200 },
      { seat: 2, player: 'Beta', cge_login: 'Beta', team: 1, is_fixed_pair: true, result: 'finished', standing: 3, score: 140 },
      { seat: 3, player: 'Gamma', cge_login: 'Gamma', team: 2, is_fixed_pair: false, result: 'finished', standing: 2, score: 175 },
      { seat: 4, player: 'Delta', cge_login: 'Delta', team: 2, is_fixed_pair: false, result: 'finished', standing: 4, score: 165 },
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

  it('detects match participants case-insensitively', () => {
    expect(isMatchParticipant(base2v2, 'alpha')).toBe(true);
    expect(isMatchParticipant(base2v2, 'Outsider')).toBe(false);
    expect(isMatchParticipant(base2v2, null)).toBe(false);
  });

  it('identifies the assigned creator only on manual matches', () => {
    const manual: PulseMatch = { ...base2v2, manual: true, creator: 'Alpha' };
    expect(isAssignedCreator(manual, 'alpha')).toBe(true);
    expect(isAssignedCreator(manual, 'Beta')).toBe(false);
    expect(isAssignedCreator({ ...base2v2, creator: 'Alpha' }, 'Alpha')).toBe(false);
  });
});

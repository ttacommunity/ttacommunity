import { describe, expect, it } from 'vitest';
import { DEFAULT_REPLAY_CODES_FILTER, hasActiveReplayFilters, replayCodesQuery } from './replay-codes';

describe('replayCodesQuery', () => {
  it('omits defaults', () => {
    expect(replayCodesQuery(DEFAULT_REPLAY_CODES_FILTER)).toBe('');
    expect(hasActiveReplayFilters(DEFAULT_REPLAY_CODES_FILTER)).toBe(false);
  });

  it('serializes active filters and trims player name', () => {
    const f = {
      ...DEFAULT_REPLAY_CODES_FILTER,
      cardsLogged: 'all' as const,
      format: '2v2' as const,
      time: 'superblitz' as const,
      series: 'team_cup',
      year: '2026',
      from: '2026-01-01',
      to: '2026-12-31',
      rated: 'rated' as const,
      tier: 'top_100' as const,
      player: '  Ann  ',
      order: 'oldest' as const,
      limit: '500',
    };
    expect(replayCodesQuery(f)).toBe(
      '?cards_logged=all&format=2v2&time=superblitz&series=team_cup&year=2026&from=2026-01-01&to=2026-12-31&rated=rated&tier=top_100&player=Ann&order=oldest&limit=500',
    );
    expect(hasActiveReplayFilters(f)).toBe(true);
  });
});

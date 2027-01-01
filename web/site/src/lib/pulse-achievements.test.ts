import { describe, expect, it } from 'vitest';
import {
  achievementTone,
  achievementTooltip,
  isAchievementNew,
  matchesSelectedSeason,
  summarizePulseAchievements,
  type PulseAchievement,
} from './pulse-achievements';

const base = (over: Partial<PulseAchievement>): PulseAchievement => ({
  code: 'season_gold',
  category: 'season_result',
  season_slug: 'christmas-2026',
  season_name: 'Christmas Season',
  mode: '1v1',
  rank: 1,
  field_size: 8,
  earned_at: '2027-01-01T12:00:00Z',
  ...over,
});

describe('pulse-achievements helpers', () => {
  it('summarizes podium counts and total', () => {
    const sum = summarizePulseAchievements([
      base({ code: 'season_gold' }),
      base({ code: 'season_silver', rank: 2 }),
      base({ code: 'season_bronze', rank: 3 }),
      base({ code: 'most_games', category: 'season_award', value: 24 }),
    ]);
    expect(sum).toEqual({ total: 4, gold: 1, silver: 1, bronze: 1 });
  });

  it('explains the dynamic top-30% floor in the highest_win_rate tooltip', () => {
    const tip = achievementTooltip(
      base({ code: 'highest_win_rate', category: 'season_award', value: 78.5, threshold: 14 }),
    );
    expect(tip).toContain('top 30%');
    expect(tip).toContain('minimum 14 games');
  });

  it('checks unseen timestamps and season matching', () => {
    const a = base({ earned_at: '2027-01-01T12:00:00Z', season_slug: 's1' });
    expect(isAchievementNew(a, null)).toBe(true);
    expect(isAchievementNew(a, '2026-12-31T00:00:00Z')).toBe(true);
    expect(isAchievementNew(a, '2027-01-01T12:00:00Z')).toBe(false);
    expect(matchesSelectedSeason(a, 's1')).toBe(true);
    expect(matchesSelectedSeason(a, 's2')).toBe(false);
    expect(matchesSelectedSeason(a, 'all')).toBe(true);
  });

  it('assigns semantic tones', () => {
    expect(achievementTone(base({ code: 'season_gold' }))).toBe('gold');
    expect(achievementTone(base({ code: 'season_silver' }))).toBe('silver');
    expect(achievementTone(base({ code: 'season_bronze' }))).toBe('bronze');
    expect(achievementTone(base({ code: 'full_shield' }))).toBe('calibration');
    expect(achievementTone(base({ code: 'ironman' }))).toBe('win');
  });
});

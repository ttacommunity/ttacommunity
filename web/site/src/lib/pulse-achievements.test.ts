import { describe, expect, it } from 'vitest';
import {
  achievementTone,
  achievementTooltip,
  groupSeasonPodiums,
  groupSeasonSpecialAwards,
  isAchievementNew,
  matchesSelectedSeason,
  summarizePulseAchievements,
  type PulseAchievement,
  type PulseSeasonAward,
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

  it('groups podiums by mode, deduplicates 2v2 fixed pairs, and merges tied special awards', () => {
    const mk = (player: string, over: Partial<PulseSeasonAward>): PulseSeasonAward => ({
      player,
      ...base(over),
    });
    const list: PulseSeasonAward[] = [
      mk('Alice', { code: 'season_gold', mode: '1v1', rank: 1 }),
      mk('Bob', { code: 'season_silver', mode: '1v1', rank: 2 }),
      mk('Carol', { code: 'season_top10', mode: '1v1', rank: 4, field_size: 12 }),
      mk('Dan', { code: 'season_gold', mode: '2v2_pairs', rank: 1, partner: 'Eve', team_name: 'Duo' }),
      mk('Eve', { code: 'season_gold', mode: '2v2_pairs', rank: 1, partner: 'Dan', team_name: 'Duo' }),
      mk('hq2021', { code: 'biggest_winstreak', category: 'season_award', mode: undefined, value: 7 }),
      mk('ben0728', { code: 'biggest_winstreak', category: 'season_award', mode: undefined, value: 7 }),
    ];
    const podiums = groupSeasonPodiums(list);
    expect(podiums.map((g) => g.mode)).toEqual(['1v1', '2v2_pairs']);
    expect(podiums[0].podium.map((p) => p.player)).toEqual(['Alice', 'Bob']);
    expect(podiums[0].top10.map((p) => p.player)).toEqual(['Carol']);
    expect(podiums[1].podium).toHaveLength(1);

    const awards = groupSeasonSpecialAwards(list);
    expect(awards).toHaveLength(1);
    expect(awards[0].winners).toEqual(['ben0728', 'hq2021']);
  });
});

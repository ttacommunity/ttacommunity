/** API helpers and display logic for TTA Pulse seasonal awards and live milestones. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';

export type PulseAchievement = components['schemas']['PulseAchievement'];
export type PulseAchievementCode = components['schemas']['PulseAchievementCode'];
export type PulseAchievementCategory = components['schemas']['PulseAchievementCategory'];
export type PulsePlayerAchievements = components['schemas']['PulsePlayerAchievements'];
export type PulseSeasonAward = components['schemas']['PulseSeasonAward'];
export type PulseSeasonAchievements = components['schemas']['PulseSeasonAchievements'];

export interface SeasonPodiumGroup {
  mode: string;
  podium: PulseSeasonAward[];
  top10: PulseSeasonAward[];
}

export interface SeasonAwardGroup {
  sample: PulseSeasonAward;
  winners: string[];
}

export type AchievementTone = 'gold' | 'silver' | 'bronze' | 'accent' | 'tier' | 'win' | 'calibration';

export interface AchievementSummary {
  total: number;
  gold: number;
  silver: number;
  bronze: number;
}

/** fetchPulsePlayerAchievements fetches all earned Pulse badges for player name. */
export async function fetchPulsePlayerAchievements(apiUrl: string, name: string): Promise<PulsePlayerAchievements> {
  const res = await fetch(`${apiUrl}/v1/pulse/players/${encodeURIComponent(name)}/achievements`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as PulsePlayerAchievements;
}

/** fetchPulseSeasonAchievements fetches all seasonal badges awarded for season slug. */
export async function fetchPulseSeasonAchievements(apiUrl: string, slug: string): Promise<PulseSeasonAchievements> {
  const res = await fetch(`${apiUrl}/v1/pulse/seasons/${encodeURIComponent(slug)}/achievements`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as PulseSeasonAchievements;
}

const MODE_ORDER = ['overall', '1v1', '3p', '4p', '2v2', '2v2_pairs'];

function modeRank(mode?: string): number {
  const idx = MODE_ORDER.indexOf(mode ?? '');
  return idx === -1 ? MODE_ORDER.length : idx;
}

/** groupSeasonPodiums groups season_result badges by mode into podium (1-3) and top10 (4-10), deduplicating fixed 2v2 pairs. */
export function groupSeasonPodiums(awards: readonly PulseSeasonAward[]): SeasonPodiumGroup[] {
  const byMode = new Map<string, SeasonPodiumGroup>();
  const seenPairs = new Set<string>();
  for (const a of awards) {
    if (a.category !== 'season_result') continue;
    const mode = a.mode ?? '';
    if (mode === '2v2_pairs' && a.partner) {
      const pair = [a.player, a.partner].sort((x, y) => x.toLowerCase().localeCompare(y.toLowerCase())).join('\0');
      const key = `${a.rank ?? 0}\0${pair}`;
      if (seenPairs.has(key)) continue;
      seenPairs.add(key);
    }
    let group = byMode.get(mode);
    if (!group) {
      group = { mode, podium: [], top10: [] };
      byMode.set(mode, group);
    }
    if ((a.rank ?? 0) <= 3) group.podium.push(a);
    else group.top10.push(a);
  }
  const out = Array.from(byMode.values()).sort((a, b) => modeRank(a.mode) - modeRank(b.mode));
  for (const g of out) {
    g.podium.sort((a, b) => (a.rank ?? 0) - (b.rank ?? 0));
    g.top10.sort((a, b) => (a.rank ?? 0) - (b.rank ?? 0));
  }
  return out;
}

/** groupSeasonSpecialAwards merges tied or multi-winner season_award entries sharing (code, mode) into one card. */
export function groupSeasonSpecialAwards(awards: readonly PulseSeasonAward[]): SeasonAwardGroup[] {
  const byKey = new Map<string, SeasonAwardGroup>();
  for (const a of awards) {
    if (a.category !== 'season_award') continue;
    const key = `${a.code}\0${a.mode ?? ''}`;
    let group = byKey.get(key);
    if (!group) {
      group = { sample: a, winners: [] };
      byKey.set(key, group);
    }
    if (!group.winners.includes(a.player)) {
      group.winners.push(a.player);
    }
  }
  const out = Array.from(byKey.values());
  for (const g of out) {
    g.winners.sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()));
  }
  return out;
}

/** markPulseAchievementsSeen records that the signed-in player viewed their Pulse achievements. */
export async function markPulseAchievementsSeen(apiUrl: string): Promise<boolean> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/achievements-seen`, {
    method: 'POST',
    credentials: 'include',
  });
  return res.ok;
}

/** modeLabel returns a short display label for a Pulse mode code. */
export function modeLabel(mode?: string): string {
  switch (mode) {
    case 'overall':
      return tr('Overall');
    case '2v2_pairs':
      return tr('2v2 Pairs');
    default:
      return mode ?? '';
  }
}

/** achievementTitle returns the short heading for a badge. */
export function achievementTitle(a: PulseAchievement): string {
  switch (a.code) {
    case 'season_gold':
      return tr('Season Champion');
    case 'season_silver':
      return tr('Season Runner-Up');
    case 'season_bronze':
      return tr('Season 3rd Place');
    case 'season_top10':
      return tr('Top 10 Finish');
    case 'culture_king':
      return tr('Culture King');
    case 'invincible':
      return tr('Invincible');
    case 'most_games':
      return tr('Most Games Played');
    case 'biggest_winstreak':
      return tr('Biggest Win Streak');
    case 'most_consecutive_days':
      return tr('Consecutive Days');
    case 'best_newcomer':
      return tr('Best Newcomer');
    case 'most_improved':
      return tr('Most Improved');
    case 'giant_slayer':
      return tr('Giant Slayer');
    case 'highest_win_rate':
      return tr('Highest Win Rate');
    case 'best_random_partner':
      return tr('Best Random Partner');
    case 'most_unique_opponents':
      return tr('Broadest Field');
    case 'marathoner':
      return tr('Marathoner');
    case 'all_rounder':
      return tr('All-Rounder');
    case 'ironman':
      return tr('Ironman');
    case 'bulwark':
      return tr('Bulwark');
    case 'founding_season':
      return tr('Founding Season');
    case 'full_shield':
      return tr('Full Shield');
    case 'season_veteran':
      return tr('Season Veteran');
    case 'games_milestone':
      return tr('{count} Games Played', { count: a.tier ?? Math.round(a.value ?? 0) });
  }
}

/** achievementMeta returns the concise tag beneath a badge title. */
export function achievementMeta(a: PulseAchievement): string {
  const mode = modeLabel(a.mode);
  if (a.category === 'milestone') {
    if (a.code === 'founding_season' && a.season_name) return a.season_name;
    if (a.code === 'season_veteran') return tr('{count} Seasons', { count: a.tier ?? Math.round(a.value ?? 0) });
    if (a.code === 'full_shield') return '10/10';
    return tr('Milestone');
  }
  const bits: string[] = [];
  if (a.season_name) bits.push(a.season_name);
  if (mode) bits.push(mode);
  return bits.join(' · ');
}

/** achievementStat returns the headline figure shown on a badge (when helpful). */
export function achievementStat(a: PulseAchievement): string {
  switch (a.code) {
    case 'season_gold':
      return '#1';
    case 'season_silver':
      return '#2';
    case 'season_bronze':
      return '#3';
    case 'season_top10':
      return a.rank ? `#${a.rank}` : 'Top 10';
    case 'culture_king':
      return `${Math.round(a.value ?? 0)} CP`;
    case 'invincible':
      return `${Math.round(a.value ?? 0)}-0`;
    case 'most_games':
      return `${Math.round(a.value ?? 0)}`;
    case 'biggest_winstreak':
      return `${Math.round(a.value ?? 0)}W`;
    case 'most_consecutive_days':
      return `${Math.round(a.value ?? 0)}d`;
    case 'best_newcomer':
      return a.rank ? `#${a.rank}` : '';
    case 'most_improved':
      return `+${Math.round(a.value ?? 0)}`;
    case 'giant_slayer':
      return `${(a.value ?? 0).toFixed(1)}%`;
    case 'highest_win_rate':
    case 'best_random_partner':
      return `${(a.value ?? 0).toFixed(1)}%`;
    case 'most_unique_opponents':
      return `${Math.round(a.value ?? 0)}`;
    case 'marathoner':
      return `${Math.round(a.value ?? 0)}/d`;
    case 'all_rounder':
      return `${Math.round(a.value ?? 0)}`;
    case 'ironman':
      return `${Math.round(a.value ?? 0)}w`;
    case 'bulwark':
      return `+${Math.round(a.value ?? 0)}`;
    case 'season_veteran':
      return `${a.tier ?? Math.round(a.value ?? 0)}S`;
    case 'games_milestone':
      return `${a.tier ?? Math.round(a.value ?? 0)}`;
    default:
      return '';
  }
}

/** achievementTooltip explains how and when a badge was earned. */
export function achievementTooltip(a: PulseAchievement): string {
  const season = a.season_name ?? tr('All-time');
  const mode = modeLabel(a.mode);
  const val = a.value ?? 0;
  switch (a.code) {
    case 'season_gold':
    case 'season_silver':
    case 'season_bronze':
    case 'season_top10': {
      const base = tr('Finished #{rank} of {field} calibrated entries in {mode} ({season}).', {
        rank: a.rank ?? 0,
        field: a.field_size ?? 0,
        mode,
        season,
      });
      if (a.partner) {
        const team = a.team_name ? `${a.team_name} (${a.partner})` : a.partner;
        return `${base} ${tr('Partner: {partner}.', { partner: team })}`;
      }
      return base;
    }
    case 'culture_king':
      return tr('Highest single-game culture score ({score}) in {mode} ({season}).', { score: Math.round(val), mode, season });
    case 'invincible':
      return tr('Calibrated and finished undefeated ({wins}-0) in {mode} ({season}).', { wins: Math.round(val), mode, season });
    case 'most_games':
      return tr('Played the most Pulse games ({games}) in {season}. Ties share the award.', { games: Math.round(val), season });
    case 'biggest_winstreak':
      return tr('Longest consecutive win streak ({wins} wins) in {season}. Draws and losses reset the streak.', {
        wins: Math.round(val),
        season,
      });
    case 'most_consecutive_days':
      return tr('Most consecutive UTC days with at least one finished Pulse game ({days} days) in {season}.', {
        days: Math.round(val),
        season,
      });
    case 'best_newcomer':
      return tr('Top-ranked player in {season} who had never calibrated in a prior Pulse season ({mode} #{rank}).', {
        season,
        mode,
        rank: a.rank ?? 0,
      });
    case 'most_improved':
      return tr('Largest conservative rating jump (+{jump}) compared to your previous calibrated season ({mode}, {season}).', {
        jump: Math.round(val),
        mode,
        season,
      });
    case 'giant_slayer':
      return tr('Biggest upset win of {season}: won a {mode} match with only {percent}% expected win chance.', {
        season,
        mode,
        percent: val.toFixed(1),
      });
    case 'highest_win_rate':
      return tr(
        'Highest effective win rate ({percent}%) in {season}. To reward consistent play, only calibrated players in the top 30% by game volume qualified (minimum {min} games this season).',
        { percent: val.toFixed(1), season, min: a.threshold ?? 5 },
      );
    case 'best_random_partner':
      return tr(
        'Highest win rate with random 2v2 partners ({percent}%) in {season}. Eligible: top 30% by random-partner games (minimum {min} games).',
        { percent: val.toFixed(1), season, min: a.threshold ?? 3 },
      );
    case 'most_unique_opponents':
      return tr('Faced the most distinct opponents ({count}) across all Pulse games in {season}.', {
        count: Math.round(val),
        season,
      });
    case 'marathoner':
      return tr('Most finished Pulse games in a single UTC day ({count}) in {season}.', {
        count: Math.round(val),
        season,
      });
    case 'all_rounder':
      return tr('Calibrated in the most distinct Pulse modes ({count}) in {season}.', {
        count: Math.round(val),
        season,
      });
    case 'ironman':
      return tr('Calibrated across {weeks} active weeks in {season} with zero inactivity decay.', {
        weeks: Math.round(val),
        season,
      });
    case 'bulwark':
      return tr('Earned the most Upset Shield charges ({count}) in {season}.', {
        count: Math.round(val),
        season,
      });
    case 'founding_season':
      return tr('Calibrated in the very first TTA Pulse season ({season}).', { season });
    case 'full_shield':
      return tr('Reached maximum 10/10 Upset Shield charges in a Pulse mode.');
    case 'season_veteran':
      return tr('Calibrated in {count} distinct TTA Pulse seasons.', { count: a.tier ?? Math.round(val) });
    case 'games_milestone':
      return tr('Finished {count} all-time TTA Pulse games.', { count: a.tier ?? Math.round(val) });
  }
}

/** achievementTone picks the semantic accent role for a badge card. */
export function achievementTone(a: PulseAchievement): AchievementTone {
  switch (a.code) {
    case 'season_gold':
      return 'gold';
    case 'season_silver':
      return 'silver';
    case 'season_bronze':
      return 'bronze';
    case 'season_top10':
    case 'founding_season':
    case 'season_veteran':
    case 'best_newcomer':
      return 'tier';
    case 'invincible':
    case 'ironman':
    case 'most_improved':
    case 'highest_win_rate':
    case 'best_random_partner':
      return 'win';
    case 'full_shield':
    case 'bulwark':
    case 'giant_slayer':
      return 'calibration';
    default:
      return 'accent';
  }
}

/** summarizePulseAchievements tallies total and podium medals. */
export function summarizePulseAchievements(list: readonly PulseAchievement[]): AchievementSummary {
  const sum: AchievementSummary = { total: list.length, gold: 0, silver: 0, bronze: 0 };
  for (const a of list) {
    if (a.code === 'season_gold') sum.gold++;
    else if (a.code === 'season_silver') sum.silver++;
    else if (a.code === 'season_bronze') sum.bronze++;
  }
  return sum;
}

/** isAchievementNew reports whether a badge was earned strictly after seenAt. */
export function isAchievementNew(a: PulseAchievement, seenAt: string | null | undefined): boolean {
  if (!seenAt) return true;
  return Date.parse(a.earned_at) > Date.parse(seenAt);
}

/** matchesSelectedSeason returns true when selectedSeason is empty/all or equals the badge's season. */
export function matchesSelectedSeason(a: PulseAchievement, selectedSeason: string): boolean {
  if (!selectedSeason || selectedSeason === 'all') return true;
  if (!a.season_slug) return false;
  return a.season_slug === selectedSeason;
}

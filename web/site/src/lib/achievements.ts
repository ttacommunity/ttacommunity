/** The achievements page's logic, as upstream's template and script: the honour roll, tournament names and career totals. */
import { tr } from '@ttac/shared/i18n';
import type { AchievementSummary, TournamentRecord } from '@ttac/shared/ratings';

export type Direction = 'asc' | 'desc';

/** achievementsHref returns the address of a player's achievements page. */
export function achievementsHref(name: string): string {
  return `/ratings/player/achievements/?${new URLSearchParams({ name })}`;
}

/** totalTitles returns a player's titles across the four major circuits. */
export function totalTitles(s: AchievementSummary | null): number {
  return s ? s.world_titles + s.international_titles + s.intermezzo_titles + s.royal_league_titles : 0;
}

/** honorRoll returns upstream's one-line career summary. */
export function honorRoll(name: string, s: AchievementSummary): string {
  const parts = [
    [s.world_titles, tr('World Champion')],
    [s.international_titles, tr('International Champion')],
    [s.intermezzo_titles, tr('Intermezzo Champion')],
    [s.royal_league_titles, tr('Royal League Champion')],
  ]
    .filter(([n]) => n)
    .map(([n, title]) => `${n}x ${title}`);
  const medals = `${s.gold}G / ${s.silver}S / ${s.bronze}B`;
  return parts.length
    ? tr('{name} is a decorated competitor with {titles} (Total Career Medals: {medals}).', { name, titles: parts.join(', '), medals })
    : tr('{name} has achieved {medals} podium medals.', { name, medals });
}

/** RecordCategory is upstream's medal style for a tournament: World Championship, major league, ladder, slam or other. */
export type RecordCategory = 'wcs' | 'major' | 'ladder' | 'slam' | 'other';

/** recordCategory files a tournament under upstream's medal styles, by its name. */
export function recordCategory(tournament: string): RecordCategory {
  const t = tournament.toLowerCase();
  if (t.includes('world championship') || t.includes('worlds')) return 'wcs';
  if (t.includes('international') || t.includes('intermezzo') || t.includes('royal league') || t.startsWith('rl_')) return 'major';
  if (t.includes('ladder') || t.startsWith('tcl ')) return 'ladder';
  if (t.includes('open') || t.includes('wimbledon') || t.includes('slam')) return 'slam';
  return 'other';
}

export const CATEGORY_ICON: Record<RecordCategory, string> = { wcs: '👑', major: '🏆', ladder: '⚡', slam: '🎾', other: '🔥' };

/** CGE is where CGE's tournaments website keeps a tournament's page, by its id. */
export const CGE = 'https://account.czechgames.com/tournaments/detail/';

// CGE's tournament for each of ours, from our CGE catalogue map: one page, or one page per year.
const CGE_LEAGUES: [RegExp, number][] = [
  [/^international/i, 21],
  [/^intermezzo/i, 19],
  [/^royal league|^rl_/i, 5000],
  [/^mercurial/i, 4193],
  [/^sodium/i, 5169],
  [/^tcl|^transcontinental/i, 53],
  [/^eiffel/i, 3947],
  [/^nations league/i, 4127],
  [/^premier league/i, 4566],
];
const CGE_YEARLY: [RegExp, Record<string, number>][] = [
  [/^world championship/i, { '2022': 3391, '2023': 4149, '2024': 4760, '2025': 5204, '2026': 5633, '2027': 5982 }],
  [/^wimbledon/i, { '2023': 4369, '2024': 4991, '2025': 5495, '2026': 5913 }],
  [/^australian open/i, { '2020': 1982, '2021': 2323, '2022': 3292, '2023': 4097, '2024': 4670, '2025': 5233, '2026': 5703 }],
  [/^french open/i, { '2025': 5459, '2026': 5860 }],
  [/^survivors cup/i, { '2026': 5731 }],
  [/^leaderboard trophy/i, { '2025': 5695 }],
  [/^nations cup/i, { '2025': 5373 }],
  [/^slow burn/i, { '2024': 4807, '2026': 5979 }],
];

/** cgeTournamentUrl returns the CGE page of a record's tournament (that year's, for a yearly event), or null if it has none. */
export function cgeTournamentUrl(tournament: string, season: string): string | null {
  for (const [name, id] of CGE_LEAGUES) if (name.test(tournament)) return CGE + id;
  const year = /\b(20\d\d)\b/.exec(`${tournament} ${season}`)?.[1];
  for (const [name, years] of CGE_YEARLY) {
    if (name.test(tournament)) return year !== undefined && years[year] !== undefined ? CGE + years[year] : null;
  }
  return null;
}

/** matchesFilter reports whether a row's text holds the filter, ignoring case; cells are separate lines, as in the page's text. */
export function matchesFilter(cells: string[], filter: string): boolean {
  return cells.join('\n').toLowerCase().includes(filter.toLowerCase());
}

function number(cell: string): number {
  return parseFloat(cell.replace(/[^0-9.-]/g, ''));
}

function compare(a: string, b: string, dir: Direction, numeric: boolean): number {
  const [x, y] = dir === 'asc' ? [a, b] : [b, a];
  if (numeric) return number(x) - number(y);
  return x.localeCompare(y, undefined, { numeric: true, sensitivity: 'base' });
}

function bothNumbers(a: string, b: string, va: string, vb: string): boolean {
  return !isNaN(number(va)) && !isNaN(number(vb)) && /^[0-9]/.test(a) && /^[0-9]/.test(b);
}

/** formatTournamentDisplay cleans and standardizes raw tournament and stage strings. */
export function formatTournamentDisplay(raw: string): string {
  let s = (raw || '').trim();
  if (!s) return '';

  const rl3w = /^RL_3w_tb_s0*(\d+)(?:\s+(.*))?$/i.exec(s);
  if (rl3w) {
    const num = Number(rl3w[1]);
    const extra = rl3w[2]?.trim();
    return `Royal League Season ${num} 3-Way Tiebreak${extra ? ` (${extra})` : ''}`;
  }

  const rl2w = /^RL_2w_tb_s0*(\d+)$/i.exec(s);
  if (rl2w) return `Royal League Season ${Number(rl2w[1])} 2-Way Tiebreak`;

  const rltb = /^RL_tb_(?:s0*)?(\d+)$/i.exec(s);
  if (rltb) return `Royal League Season ${Number(rltb[1])} Tiebreaks`;

  const rlsGame = /^RL_s0*(\d+)\s*-\s*(.*)$/i.exec(s);
  if (rlsGame) {
    const num = Number(rlsGame[1]);
    let rest = rlsGame[2].trim();
    rest = rest.replace(/\bgame\s+(\d+)\b/i, 'Game $1');
    return `Royal League Season ${num} - ${rest}`;
  }

  const rls = /^RL_s0*(\d+)$/i.exec(s);
  if (rls) return `Royal League Season ${Number(rls[1])}`;

  const nls = /^NL_s0*(\d+)$/i.exec(s);
  if (nls) return `Nations League Season ${Number(nls[1])}`;

  const ics = /^IC_s0*(\d+)$/i.exec(s);
  if (ics) return `International Championship Season ${Number(ics[1])}`;

  const ims = /^IM_s0*(\d+)$/i.exec(s);
  if (ims) return `Intermezzo Season ${Number(ims[1])}`;

  const worldsStage = /^Worlds\s+(\d+)(?:\s*-\s*|\s+)stage\s+(\d+)$/i.exec(s);
  if (worldsStage) return `World Championship ${worldsStage[1]} - Stage ${worldsStage[2]}`;

  const worlds = /^Worlds\s+(\d+)$/i.exec(s);
  if (worlds) return `World Championship ${worlds[1]}`;

  const tcl = /^TCL\s+(Round|Stage)\s+(\d+)$/i.exec(s);
  if (tcl) return `Transcontinental Ladder ${tcl[1]} ${tcl[2]}`;

  const wtc = /^WTC2P\s+(\d+)\s+SEASON\s+(.*?)\s+Stage\s+(\d+)$/i.exec(s);
  if (wtc) return `WTC 2P ${wtc[1]} Season ${wtc[2]} - Stage ${wtc[3]}`;

  s = s.replace(/\bstage\s+(\d+)\b/gi, 'Stage $1');
  s = s.replace(/\bgame\s+(\d+)\b/gi, 'Game $1');

  return s;
}

/** isQnD reports whether a tournament is Quick and Dirty. */
export function isQnD(tournament: string): boolean {
  return /quick and dirty|q&d|q and d/i.test(tournament);
}

export type TournamentCategoryFilter = 'all' | 'major' | 'slam' | 'ladder' | 'community';

export function tournamentCategory(tournament: string): 'major' | 'slam' | 'ladder' | 'community' {
  const t = tournament.toLowerCase();
  if (
    t.includes('world championship') ||
    t.includes('worlds') ||
    (t.includes('international') && !t.includes('team')) ||
    t.includes('intermezzo') ||
    t.includes('royal league') ||
    t.startsWith('rl_') ||
    t.startsWith('rl ')
  ) {
    return 'major';
  }
  if (
    t.includes('wimbledon') ||
    t.includes('open') ||
    t.includes('slam') ||
    t.includes('cup') ||
    t.includes('trophy') ||
    t.includes('slow burn') ||
    t.includes('chakras') ||
    t.includes('bounty hunter') ||
    t.includes('autumn league')
  ) {
    return 'slam';
  }
  if (
    t.includes('ladder') ||
    t.includes('tcl') ||
    t.includes('transcontinental') ||
    t.includes('sodium') ||
    t.includes('mercurial') ||
    t.includes('eiffel') ||
    t.includes('nations league') ||
    t.includes('premier league') ||
    t.includes('duel curve') ||
    t.includes('orchestra') ||
    t.includes('two player') ||
    t.startsWith('nl_')
  ) {
    return 'ladder';
  }
  return 'community';
}

function parsePlacementNumber(p: string): number {
  const m = /^\s*(\d+)/.exec(p);
  return m ? Number(m[1]) : 999999;
}

/** careerResult formats a career row's result: medal counts with symbols or best placement. */
export function careerResult(r: TournamentRecord): string {
  const gMatch = /(\d+)\s*(?:x\s*1st|x\s*Gold|\bGold\b|Titles?|Championships?)/i.exec(r.placement);
  const sMatch = /(\d+)\s*(?:x\s*2nd|x\s*Silver|\bSilver\b|Runner-?ups?)/i.exec(r.placement);
  const bMatch = /(\d+)\s*(?:x\s*3rd|x\s*Bronze|\bBronze\b)/i.exec(r.placement);

  const g = gMatch ? Number(gMatch[1]) : 0;
  const s = sMatch ? Number(sMatch[1]) : 0;
  const b = bMatch ? Number(bMatch[1]) : 0;

  if (g > 0 || s > 0 || b > 0) {
    const parts: string[] = [];
    if (g > 0) parts.push(`🥇 ${g}`);
    if (s > 0) parts.push(`🥈 ${s}`);
    if (b > 0) parts.push(`🥉 ${b}`);
    return parts.join('   ');
  }

  if (r.medal) {
    const icon = { gold: '🥇', silver: '🥈', bronze: '🥉' }[r.medal];
    return `${icon} ${r.placement || tr('Medalist')}`;
  }

  return r.placement || '-';
}

/** careerCells returns a career row's cells as the career table shows them. */
export function careerCells(r: TournamentRecord): string[] {
  return [r.tournament, r.season, r.division, careerResult(r), r.details];
}

function compareCareerResults(a: TournamentRecord, b: TournamentRecord): number {
  const parseMedals = (r: TournamentRecord) => {
    const gMatch = /(\d+)\s*(?:x\s*1st|x\s*Gold|\bGold\b|Titles?|Championships?)/i.exec(r.placement);
    const sMatch = /(\d+)\s*(?:x\s*2nd|x\s*Silver|\bSilver\b|Runner-?ups?)/i.exec(r.placement);
    const bMatch = /(\d+)\s*(?:x\s*3rd|x\s*Bronze|\bBronze\b)/i.exec(r.placement);
    return [
      gMatch ? Number(gMatch[1]) : r.medal === 'gold' ? 1 : 0,
      sMatch ? Number(sMatch[1]) : r.medal === 'silver' ? 1 : 0,
      bMatch ? Number(bMatch[1]) : r.medal === 'bronze' ? 1 : 0,
    ];
  };
  const [ga, sa, ba] = parseMedals(a);
  const [gb, sb, bb] = parseMedals(b);
  if (ga !== gb) return ga - gb;
  if (sa !== sb) return sa - sb;
  if (ba !== bb) return ba - bb;
  return parsePlacementNumber(b.placement) - parsePlacementNumber(a.placement);
}

/** sortCareer sorts career rows by one column. */
export function sortCareer(rows: TournamentRecord[], col: number, dir: Direction): TournamentRecord[] {
  return [...rows].sort((ra, rb) => {
    if (col === 3) {
      const diff = compareCareerResults(ra, rb);
      return dir === 'asc' ? diff : -diff;
    }
    const a = careerCells(ra)[col] ?? '';
    const b = careerCells(rb)[col] ?? '';
    return compare(a, b, dir, bothNumbers(a, b, a, b));
  });
}

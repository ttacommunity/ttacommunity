/** A season shown as a bracket: its rounds named, the rounds still to come, the tree, and a player's road. */
import { tr } from '@ttac/shared/i18n';
import { isSlug, type BlitzEditionRow, type BracketGroup, type BracketSeat, type SeasonBracket } from '@ttac/shared/ratings';
import { editionHref } from '@ttac/shared/blitz';
import { ordinal } from '@ttac/shared/numbers';

/**
 * ViewRound is one round as the bracket shows it: named, whether it is finished, being played or still to come, and
 * what its groups are called (a blitz knockout's qualifiers by Seed, its matches Match, else Group).
 */
export type ViewRound = { name: string; short: string; state: 'finished' | 'in_play' | 'to_come'; unit: 'Seed' | 'Match' | 'Group'; groups: BracketGroup[] };

/** TREE_MOST is the most groups the first round of the tree a bracket opens on may have, so it fits a wide screen. */
const TREE_MOST = 8;

const LATE = [
  { groups: 4, name: tr('Quarter-finals'), short: 'QF' },
  { groups: 2, name: tr('Semi-finals'), short: 'SF' },
  { groups: 1, name: tr('Final'), short: 'F' },
];

/** STEPLADDER_COLUMNS is a stepladder's columns: its qualifiers and four rounds. */
const STEPLADDER_COLUMNS = 5;

/** sitsOut says whether a round's group is a stepladder's seed sitting the round out, to join in a later one. */
export function sitsOut(round: ViewRound, group: BracketGroup): boolean {
  return round.unit === 'Match' && group.seats.length === 1;
}

/**
 * bracketRounds names a bracket's rounds and adds those still to come: where the last round has an even number of groups,
 * empty rounds of half as many, down to one. A CGE cup's rounds go by their stages, and those to come count on from the
 * last. A blitz knockout, whose first round is its Qualifiers, numbers its rounds, and names the last three by their
 * size (Quarter-finals, Semi-finals, Final) when it ends in one group. A stepladder's come in fours: two matches a round,
 * then the final.
 */
export function bracketRounds(bracket: SeasonBracket): ViewRound[] {
  const sizes = bracket.rounds.map((r) => r.groups.length);
  let last = sizes[sizes.length - 1] ?? 0;
  const rounds = bracket.rounds.map((r) => r.groups);
  const toCome = (length: number) => rounds.push(Array.from({ length }, (_, i) => ({ name: `group ${i + 1}`, number: i + 1, state: 'never_played' as const, seats: [] })));
  if (bracket.stepladder === true) {
    while (rounds.length > 0 && rounds.length < STEPLADDER_COLUMNS) toCome(rounds.length === STEPLADDER_COLUMNS - 1 ? 1 : 2);
    last = 1;
  }
  while (last > 1 && last % 2 === 0) {
    last /= 2;
    toCome(last);
  }
  if (bracket.rounds[0]?.qualifiers !== true) {
    return rounds.map((groups, i) => ({ ...cupRound(bracket.rounds, groups, i), state: stateOf(groups), unit: 'Group', groups }));
  }
  const toFinal = rounds[rounds.length - 1]?.length === 1;
  return rounds.map((groups, i) => {
    const shape = { state: stateOf(groups), groups };
    if (i === 0) return { ...shape, name: tr('Qualifiers'), short: 'Q', unit: 'Seed' };
    const fromEnd = rounds.length - 1 - i;
    const late = toFinal && fromEnd < (bracket.stepladder === true ? 2 : LATE.length) ? LATE[LATE.length - 1 - fromEnd] : undefined;
    const { name, short } = late?.groups === groups.length ? late : { name: tr('Round {round}', { round: i }), short: `R${i}` };
    return { ...shape, name, short, unit: 'Match' };
  });
}

/** stateOf is how far a round's groups have got. */
function stateOf(groups: BracketGroup[]): ViewRound['state'] {
  if (groups.every((g) => g.seats.length === 0)) return 'to_come';
  return groups.every((g) => g.state === 'played') ? 'finished' : 'in_play';
}

/** cupRound names round i (from 0) of a CGE cup: by its stage, or, still to come, the final or the next number after the last stage's. */
function cupRound(stages: SeasonBracket['rounds'], groups: BracketGroup[], i: number): { name: string; short: string } {
  const ahead = i - (stages.length - 1);
  const last = /^(.*?)(\d+)$/.exec(stages[stages.length - 1]?.stage ?? '');
  const counted = last === null ? tr('Round {round}', { round: i + 1 }) : `${last[1]}${Number(last[2]) + ahead}`;
  const name = ahead <= 0 ? (stages[i]?.stage ?? '') : groups.length === 1 ? tr('Final') : counted;
  return { name, short: name.replace(/^(R)ound (\d+)$|^(S)tage (\d+)$/, '$1$2$3$4') };
}

/** groupName is a group's name as CGE gives it, "group 20" with a capital; one without a name goes by its number. */
export function groupName(name: string, number: number): string {
  const n = name === '' ? String(number) : /^group (\d+)$/i.exec(name)?.[1];
  return n === undefined ? name : tr('Group {group}', { group: n });
}

/** groupLabel names a group of round r: a qualifier by their seed, a round's only group by the round, else by its name, a blitz match by its number (after the round's short name in the tree). */
export function groupLabel(rounds: ViewRound[], r: number, group: BracketGroup, titled: boolean): string {
  const x = rounds[r];
  if (x === undefined) return '';
  if (x.unit === 'Seed') return tr('Seed {seed}', { seed: group.seats[0]?.seed ?? group.number });
  if (sitsOut(x, group)) return titled ? `${x.short} · ${tr('Bye')}` : tr('Bye');
  if (x.groups.length === 1) return x.name;
  const label = x.unit === 'Match' ? tr('Match {number}', { number: group.number }) : groupName(group.name, group.number);
  return titled ? `${x.short} · ${label}` : label;
}

/** seedLabel writes a seat's seed as (3), or nothing for a seat without one. */
export function seedLabel(seat: BracketSeat): string {
  return seat.seed === undefined ? '' : `(${seat.seed})`;
}

/**
 * treeReach returns the first round the bracket can draw as a tree to its end: from it each round has half the groups of
 * the one before, and everyone who goes on goes to the group their line leads to (group n's to group ⌈n/2⌉), and nobody sits it out. It returns
 * rounds.length when fewer than two rounds can.
 */
export function treeReach(rounds: ViewRound[]): number {
  let reach = rounds.length - 1;
  for (let i = rounds.length - 2; i >= 0; i--) {
    const r = rounds[i];
    const next = rounds[i + 1];
    if (r === undefined || next === undefined || next.groups.length * 2 !== r.groups.length) break;
    if (r.groups.some((g) => sitsOut(r, g))) break;
    if (r.groups.some((g) => g.seats.some((s) => s.next > 0 && s.next !== Math.ceil(g.number / 2)))) break;
    reach = i;
  }
  return reach >= rounds.length - 1 ? rounds.length : reach;
}

/** BracketView is the rounds shown, first to last, and a round tapped alone, which a second tap makes one end of a range. */
export type BracketView = { first: number; last: number; anchor: number | null };

/** defaultView is what a bracket opens on: its tree from the first round it can draw with at most TREE_MOST groups, to its end; without a tree, its latest round with players; a stepladder, on every round but its qualifiers, which its tree leaves out. */
export function defaultView(rounds: ViewRound[]): BracketView {
  const reach = treeReach(rounds);
  const last = rounds.length - 1;
  if (rounds.some((r) => r.groups.some((g) => sitsOut(r, g)))) return { first: 1, last, anchor: null };
  if (reach >= rounds.length) {
    const r = defaultRound(rounds);
    return { first: r, last: r, anchor: null };
  }
  let first = reach;
  while (first < last - 1 && (rounds[first]?.groups.length ?? 0) > TREE_MOST) first++;
  return { first, last, anchor: null };
}

/** tapRound is the view after tapping round i: that round alone, or, tapped after another round alone, the two and those between. */
export function tapRound(view: BracketView, i: number): BracketView {
  if (view.anchor !== null && view.anchor !== i) return { first: Math.min(view.anchor, i), last: Math.max(view.anchor, i), anchor: null };
  return { first: i, last: i, anchor: i };
}

/**
 * shownRounds is the rounds drawn side by side, start to end, and for each whether lines join its groups to the next
 * round's (from reach, where the tree holds, to the last shown): a range as chosen, or one round shown as a tree beside
 * the next once that has players. Null for a round shown alone, as a grid.
 */
export function shownRounds(rounds: ViewRound[], view: BracketView, reach: number, single: 'tree' | 'grid'): { start: number; end: number; joined: boolean[] } | null {
  let end = view.last;
  if (view.first === end) {
    if (single === 'grid') return null;
    const next = rounds[end + 1];
    if (next === undefined || next.state === 'to_come') return null;
    end++;
  }
  const joined = rounds.slice(view.first, end + 1).map((r, k) => view.first + k >= reach && view.first + k < end && r.groups.length > 1);
  return { start: view.first, end, joined };
}

/**
 * bracketGrid lays rounds side by side on shared rows as a tree, whether or not they halve or lines join them: the kth
 * round's groups span 2^k rows each, so each sits between two of the round before. A joined round's groups go in pairs,
 * each spanning the rows of the group it feeds. Returns each column's rows per item and items, and the rows in all.
 */
export function bracketGrid(rounds: BracketGroup[][], joined: boolean[]): { rows: number; columns: { span: number; items: BracketGroup[][] }[] } {
  const columns = rounds.map((groups, k) => {
    const pairs = joined[k] === true;
    const items = pairs ? groups.flatMap((_, j) => (j % 2 === 0 ? [groups.slice(j, j + 2)] : [])) : groups.map((g) => [g]);
    return { span: 2 ** (pairs ? k + 1 : k), items };
  });
  return { rows: Math.max(0, ...columns.map((c) => c.span * c.items.length)), columns };
}

/** SeatView is how a seat shows: through to the next round (or champion), knocked out, where they play next, and their points. */
export type SeatView = { through: boolean; out: boolean; to: string; points: string };

/** seatView says how a seat of a round's group shows: through when found in the next round, or, while that round is to
 * come, in a finished group's top half; the champion is a played final's first. A played group's players come best first,
 * so their order is their place, also where a group of several games gives two players a best place of 1. */
export function seatView(rounds: ViewRound[], r: number, group: BracketGroup, seat: BracketSeat): SeatView {
  const bye = rounds[r] !== undefined && sitsOut(rounds[r], group);
  const played = group.state === 'played';
  const final = r === rounds.length - 1;
  const rank = group.seats.findIndex((x) => x.entrant === seat.entrant) + 1;
  const champion = final && played && rank === 1 && rounds[r]?.groups.length === 1;
  const next = rounds[r + 1];
  const waiting = next === undefined || next.state === 'to_come';
  const through = bye || seat.next > 0 || champion || (played && !final && waiting && rank >= 1 && rank <= group.seats.length / 2);
  return {
    through,
    out: played && !final && !through,
    to: seat.next > 0 && next !== undefined ? `→ ${nextGroup(next, seat.next)}` : champion ? tr('Champion') : '',
    points: played && seat.points !== undefined ? pointsText(seat.points) : '',
  };
}

/** nextGroup names group number of a round where a player goes to it: "R5 20" for a numbered one, a CGE group's own name, or a round's only group by the round. */
function nextGroup(round: ViewRound, number: number): string {
  if (round.groups.length === 1 && round.unit === 'Group') return round.name;
  const name = round.groups.find((g) => g.number === number)?.name ?? '';
  return round.unit !== 'Group' || name === '' || /^group \d+$/i.test(name) ? `${round.short} ${number}` : name;
}

/** thirdPlaceSeat says how a seat of a blitz knockout's third-place match shows: once played, its winner through to third place and its loser out. */
export function thirdPlaceSeat(group: BracketGroup, seat: BracketSeat): SeatView {
  const won = group.state === 'played' && group.seats[0]?.entrant === seat.entrant;
  return { through: won, out: group.state === 'played' && !won, to: won ? tr('3rd place') : '', points: '' };
}

/** thirdInTree says whether a tree draws a blitz knockout's third-place match under its final, fed by lines from the
 * semi-finals' losers: when it runs from the semi-finals, joined, to the final, and no search squashes it. */
export function thirdInTree(rounds: ViewRound[], tree: { start: number; end: number; joined: boolean[] } | null, kept: Set<string> | null): boolean {
  const last = rounds.length - 1;
  if (tree === null || kept !== null || tree.end !== last || tree.start >= last) return false;
  return tree.joined[last - 1 - tree.start] === true;
}

/** pointsText writes points as a whole number or to one place, with a true minus sign. */
function pointsText(points: number): string {
  const text = Number.isInteger(points) ? String(Math.abs(points)) : Math.abs(points).toFixed(1);
  return points < 0 ? `−${text}` : text;
}

/** RoadStep is one group of a player's road: the round (final when it has one group), the group and its label, the player's seat and how it went. */
export type RoadStep = { round: string; final: boolean; group: BracketGroup; label: string; seat: BracketSeat; result: string };

/** road follows a player (by entrant) through the rounds they played, with each result, and then any third-place match they play. */
export function road(rounds: ViewRound[], entrant: number, thirdPlace: BracketGroup | null = null): RoadStep[] {
  const steps: RoadStep[] = [];
  rounds.forEach((r, i) => {
    for (const g of r.groups) {
      const s = g.seats.find((x) => x.entrant === entrant);
      if (s === undefined) continue;
      const view = seatView(rounds, i, g, s);
      const final = r.groups.length === 1;
      let result = g.state === 'running' ? tr('Being played') : tr('To play');
      if (r.unit === 'Seed') {
        result = tr('Seed {seed}', { seed: s.seed ?? g.number });
      } else if (sitsOut(r, g)) {
        result = tr('Qualified');
      } else if (g.state === 'played') {
        const rank = g.seats.indexOf(s) + 1;
        const place = final && view.through ? tr('Champion') : ordinal(rank);
        result = view.points === '' ? place : tr('{place} · {points} pts', { place, points: view.points });
      }
      const label = final ? (r.unit === 'Group' ? tr('The final group') : tr('The final')) : groupLabel(rounds, i, g, false);
      steps.push({ round: r.name, final, group: g, label, seat: s, result });
    }
  });
  const s = thirdPlace?.seats.find((x) => x.entrant === entrant);
  if (thirdPlace != null && s !== undefined) {
    const played = thirdPlace.state === 'played';
    const result = played ? (thirdPlaceSeat(thirdPlace, s).through ? tr('Third place') : tr('Fourth place')) : thirdPlace.state === 'running' ? tr('Being played') : tr('To play');
    steps.push({ round: rounds.at(-1)?.name ?? '', final: false, group: thirdPlace, label: tr('Third-place match'), seat: s, result });
  }
  return steps;
}

/** defaultRound is the round a bracket opens on: its latest with players. */
export function defaultRound(rounds: ViewRound[]): number {
  for (let i = rounds.length - 1; i > 0; i--) {
    if (rounds[i]?.state !== 'to_come') return i;
  }
  return 0;
}

/** roadsKept is the groups to keep when q names a player in full: theirs and every opponent's, as round/group keys; null otherwise. */
export function roadsKept(rounds: ViewRound[], q: string): Set<string> | null {
  const want = q.trim().toLowerCase();
  const seats = rounds.flatMap((r, i) => r.groups.flatMap((g) => g.seats.map((s) => ({ key: `${i}/${g.number}`, group: g, s }))));
  const player = seats.find((x) => x.s.name.toLowerCase() === want)?.s.entrant;
  if (want === '' || player === undefined) return null;
  const met = new Set(seats.filter((x) => x.s.entrant === player).flatMap((x) => x.group.seats.map((s) => s.entrant)));
  return new Set(seats.filter((x) => met.has(x.s.entrant)).map((x) => x.key));
}

/** CompactItem is a group kept in a squashed tree: its rows (start to end), the rows its line in reaches (from the first group feeding it to the last), and whether a line goes out to the group it feeds. */
export type CompactItem = { group: BracketGroup; start: number; end: number; bar: [number, number] | null; out: boolean };

/**
 * compactTree squashes the rounds start to end to the groups kept, two rows each, stacked from the top; where joined
 * says lines join a round to the next, each group of the next spans the groups that fed it (by where their players
 * went next) and its line in reaches from the first to the last.
 */
export function compactTree(rounds: ViewRound[], start: number, end: number, kept: Set<string>, joined: boolean[]): { rows: number; columns: { items: CompactItem[] }[] } {
  const centre = (x: CompactItem) => (x.start + x.end) / 2;
  const feeds = (from: CompactItem, to: BracketGroup) => from.group.seats.some((s) => s.next === to.number);
  const columns: { items: CompactItem[] }[] = [];
  rounds.slice(start, end + 1).forEach((r, k) => {
    const prev = columns[k - 1]?.items ?? [];
    const lines = joined[k - 1] === true;
    let bottom = 0;
    const items = r.groups
      .filter((g) => kept.has(`${start + k}/${g.number}`))
      .map((group): CompactItem => {
        const fed = lines ? prev.filter((p) => feeds(p, group)) : [];
        let from = fed.length > 0 ? Math.min(...fed.map((p) => p.start)) : bottom;
        let to = fed.length > 0 ? Math.max(...fed.map((p) => p.end)) : bottom + 2;
        if (from < bottom) [from, to] = [bottom, to + bottom - from];
        bottom = to;
        const bar: [number, number] | null = fed.length > 0 ? [Math.min(...fed.map(centre)), Math.max(...fed.map(centre))] : null;
        return { group, start: from, end: to, bar, out: false };
      });
    if (lines) prev.forEach((p) => (p.out = items.some((x) => feeds(p, x.group))));
    columns.push({ items });
  });
  return { rows: Math.max(0, ...columns.flatMap((c) => c.items.map((x) => x.end))), columns };
}

/** bracketPlayers is each player of the bracket once, by name, for the search box to suggest. */
export function bracketPlayers(rounds: ViewRound[]): { name: string }[] {
  const names = new Set(rounds.flatMap((r) => r.groups.flatMap((g) => g.seats.map((s) => s.name))));
  return [...names].sort((a, b) => a.localeCompare(b)).map((name) => ({ name }));
}

/** entrantNamed is the entrant with a name, in any case; null for one not in the bracket. */
export function entrantNamed(rounds: ViewRound[], name: string): number | null {
  const want = name.toLowerCase();
  const seats = rounds.flatMap((r) => r.groups.flatMap((g) => g.seats));
  return seats.find((s) => s.name.toLowerCase() === want)?.entrant ?? null;
}

/** allView shows every round. */
export function allView(rounds: ViewRound[]): BracketView {
  return { first: 0, last: Math.max(rounds.length - 1, 0), anchor: null };
}

/** groupsMatching keeps the groups with a player whose name holds q, in any case; all of them for nothing typed. */
export function groupsMatching(groups: BracketGroup[], q: string): BracketGroup[] {
  const want = q.trim().toLowerCase();
  if (want === '') return groups;
  return groups.filter((g) => g.seats.some((s) => s.name.toLowerCase().includes(want)));
}

/** bracketCard is where a tournament's card on the Brackets list leads: a blitz tournament whose latest edition is in
 * its Swiss rounds to that edition's standings, every other to its bracket. */
export function bracketCard(slug: string, editions: readonly BlitzEditionRow[]): { href: string; cta: string } {
  const latest = editions.find((e) => e.tournament === slug);
  if (latest !== undefined && !latest.knockout) return { href: editionHref(slug, latest.edition), cta: tr('Swiss rounds: see the standings') };
  return { href: bracketHref(slug), cta: tr('View the bracket') };
}

/** bracketHref is the address of every bracket, of a tournament's (its latest season), or of one season's, with a player's road open when one is named. */
export function bracketHref(slug?: string, season?: string, player = ''): string {
  if (slug === undefined) return '/tournaments/brackets/';
  const q = new URLSearchParams({ t: slug });
  if (season !== undefined) q.set('s', season);
  if (player !== '') q.set('player', player);
  return `/tournaments/brackets/?${q}`;
}

/** bracketParams reads the tournament (?t=) and season (?s=) an address names, null for none or one the API would refuse, and the player (?player=) whose road to open, '' for none. */
export function bracketParams(search: URLSearchParams): { slug: string | null; season: string | null; player: string } {
  const t = search.get('t');
  const s = search.get('s');
  return { slug: t !== null && isSlug(t) ? t : null, season: s !== null && s !== '' && s.length <= 64 ? s : null, player: search.get('player') ?? '' };
}

/** openingSeason is the season a bracket opens on: the one asked for when it has a bracket to draw, else the latest that has. */
export function openingSeason(seasons: readonly { label: string; bracket: boolean }[], asked: string | null): string | null {
  const played = seasons.filter((s) => s.bracket);
  if (asked !== null && played.some((s) => s.label === asked)) return asked;
  return played[played.length - 1]?.label ?? null;
}

/** ZOOMS are the sizes something drawn wide can be shown at, from the smallest. */
const ZOOMS = [0.05, 0.1, 0.15, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1, 1.25, 1.5];

/** fitZoom is the size that fits a tree of treeWidth into a box of boxWidth: never larger than full size or smaller than the least; full size before the box is measured. */
export function fitZoom(boxWidth: number, treeWidth: number, least: number): number {
  if (boxWidth <= 0 || treeWidth <= 0) return 1;
  return Math.min(1, Math.max(least, boxWidth / treeWidth));
}

/** stepZoom is the next size in (dir 1) or out (dir −1) from zoom, staying at the largest or smallest. */
export function stepZoom(zoom: number, dir: 1 | -1, least: number): number {
  const next = dir === 1 ? ZOOMS.find((z) => z > zoom + 0.001) : [...ZOOMS].reverse().find((z) => z < zoom - 0.001 && z >= least);
  return next ?? zoom;
}

/** pinchZoom is the size for a pinch that began at size from with the fingers start apart and is now at now apart, kept between the smallest and largest sizes. */
export function pinchZoom(from: number, start: number, now: number, least: number): number {
  if (start <= 0) return from;
  return Math.min(ZOOMS[ZOOMS.length - 1] ?? 1.5, Math.max(least, (from * now) / start));
}

/** anchoredScroll is the scroll that keeps a point offset px into the tree where it was when its size goes from from to to. */
export function anchoredScroll(scroll: number, offset: number, from: number, to: number): number {
  return scroll + offset * (to / from - 1);
}

import { describe, expect, it } from 'vitest';
import type { PlayerResult } from '@ttac/shared/ratings';
import { sortRows } from '@ttac/shared/sort';
import {
  beatenText,
  bestText,
  compareEditions,
  editionName,
  isOf,
  isPromotion,
  matchesResult,
  medalsText,
  parseResultsView,
  peak,
  placingsShown,
  reached,
  RESULT_COLUMNS,
  resultsHref,
  resultsParams,
  reachedHref,
  resultText,
  resultTotals,
  timesAhead,
  tournamentsPlayed,
  tournamentSummaries,
} from './results';

const result = (r: Partial<PlayerResult>): PlayerResult => ({
  slug: 'cup',
  tournament: 'Cup',
  kind: 'cup',
  shown: true,
  edition: '2024',
  season: '2024',
  season_name: 'Year',
  stage_name: 'Stage',
  stage: '',
  stage_number: 0,
  group: '',
  division: '',
  level: null,
  top_division: false,
  place: null,
  field: null,
  medal: null,
  games: 1,
  placings: [0, 0, 0, 1],
  table_size: 2,
  opponents: 1,
  beaten: 0,
  finished: '2024-02-05',
  last_played: '2024-02-01',
  rank: null,
  bracket: false,
  ...r,
});
const league = (r: Partial<PlayerResult>) => result({ slug: 'league', tournament: 'League', kind: 'league', season_name: 'Season', edition: '9', division: 'Gold', level: 5, group: 'Gold 3', place: 1, field: 7, ...r });

describe('editionName', () => {
  it.each([
    ['a numbered season in the tournament’s word', { edition: '36', season_name: 'Season' }, 'Season 36'],
    ['a year as it is', { edition: '2025', season_name: 'Year' }, '2025'],
    ['a round of a ladder as it is', { edition: 'Round 143', season_name: 'Season' }, 'Round 143'],
    ['a season where the tournament has no word for it', { edition: '3', season_name: '' }, 'Season 3'],
  ])('names %s', (_, r, want) => {
    expect(editionName(result(r))).toBe(want);
  });
});

describe('reached', () => {
  it.each([
    ['a league’s group', league({ stage: 'Stage 2' }), 'Gold 3'],
    ['a cup’s last stage and group', result({ stage: 'Round 5', group: 'group 20' }), 'Round 5 · Group 20'],
    ['a cup’s only group, which CGE names after the stage', result({ stage: 'Final 5', group: 'Stage 10' }), 'Final 5'],
    ['a stage of one group', result({ stage: 'Final' }), 'Final'],
    ['nothing where the edition is one group', result({}), '—'],
  ])('gives %s', (_, r, want) => {
    expect(reached(r)).toBe(want);
  });
});

describe('resultText', () => {
  it.each([
    ['a medal by its name', league({ medal: 'silver', place: 2 }), '🥈 Runner-Up'],
    ['a place among the group’s players', league({ place: 4 }), '4 / 7'],
    ['a dash without either', result({}), '—'],
  ])('gives %s', (_, r, want) => {
    expect(resultText(r)).toBe(want);
  });
});

describe('isPromotion', () => {
  it.each([
    ['first in a lower division', league({}), true],
    ['first in the top division', league({ top_division: true }), false],
    ['second in a lower division', league({ place: 2 }), false],
    ['first while the season runs', league({ finished: null }), false],
    ['a cup’s group', result({ place: 1, field: 4 }), false],
  ])('says of %s: %s', (_, r, want) => {
    expect(isPromotion(r)).toBe(want);
  });
});

describe('peak', () => {
  const best = (...rows: PlayerResult[]) => peak(rows)?.edition ?? null;
  it.each([
    ['a medal before a higher stage', [result({ edition: 'a', stage_number: 9 }), result({ edition: 'b', medal: 'bronze' })], 'b'],
    ['the better medal', [result({ edition: 'a', medal: 'silver' }), result({ edition: 'b', medal: 'gold' })], 'b'],
    ['the higher division before the better place', [league({ edition: 'a', place: 1 }), league({ edition: 'b', level: 2, place: 6 })], 'b'],
    ['the better place in one division', [league({ edition: 'a', place: 3 }), league({ edition: 'b', place: 2 })], 'b'],
    ['the later stage of a cup', [result({ edition: 'a', stage_number: 2 }), result({ edition: 'b', stage_number: 5 })], 'b'],
    ['the latest of level ones', [result({ edition: 'a', finished: '2023-01-01' }), result({ edition: 'b' })], 'b'],
    ['a finished edition before a better one still running', [league({ edition: 'a' }), league({ edition: 'b', level: 1, finished: null })], 'a'],
    ['nothing of running editions alone', [result({ finished: null })], null],
  ])('takes %s', (_, rows, want) => {
    expect(best(...rows)).toBe(want);
  });
});

describe('tournamentSummaries', () => {
  const summaries = (...rows: PlayerResult[]) => tournamentSummaries(rows);
  it('folds a tournament’s editions into one, whatever its name’s case', () => {
    const [cup, ...rest] = summaries(
      result({ edition: '2024', medal: 'gold', games: 6, placings: [5, 0, 0, 1], last_played: '2024-02-01' }),
      result({ edition: '2023', medal: 'bronze', games: 4, placings: [1, 0, 0, 3], last_played: '2023-02-01' }),
      result({ slug: 'cup_2', tournament: 'CUP', games: 1, last_played: '2020-02-01' }),
    );
    expect(rest).toEqual([]);
    expect(cup).toMatchObject({ name: 'Cup', editions: 3, medals: { gold: 1, silver: 0, bronze: 1 }, lastPlayed: '2024-02-01' });
    expect(cup?.totals).toMatchObject({ games: 11, placings: [6, 0, 0, 5] });
    expect(cup?.best?.edition).toBe('2024');
  });
  it('puts the major circuits first, then the most editions', () => {
    const names = summaries(result({ tournament: 'Some Ladder' }), result({ tournament: 'B Event' }), result({ tournament: 'A Event' }), result({ tournament: 'A Event' }), result({ tournament: 'World Championship' })).map((s) => s.name);
    expect(names).toEqual(['World Championship', 'Some Ladder', 'A Event', 'B Event']);
  });
});

describe('bestText', () => {
  it.each([
    ['how far and the place', league({ place: 4 }), 'Gold 3 (4 / 7)'],
    ['how far and the medal', league({ medal: 'silver' }), 'Gold 3 (🥈 Runner-Up)'],
    ['the medal alone when no stage is on record', result({ stage: '', group: '', medal: 'bronze' }), '🥉 3rd Place'],
    ['how far alone without a place', result({ stage: 'Round 5' }), 'Round 5'],
    ['a ladder’s rung', result({ kind: 'ladder', stage: '', group: 'Rung 7' }), 'Rung 7'],
    ['a dash while nothing has finished', null, '—'],
  ])('gives %s', (_, best, want) => {
    expect(bestText(best)).toBe(want);
  });
});

describe('medalsText', () => {
  it('counts the medals won, and a dash without any', () => {
    expect(medalsText({ gold: 2, silver: 0, bronze: 1 })).toBe('🥇 2   🥉 1');
    expect(medalsText({ gold: 0, silver: 0, bronze: 0 })).toBe('—');
  });
});

describe('the results page’s address', () => {
  it('links to a player’s results in the tournaments chosen', () => {
    expect(resultsHref('a b', ['Wimbledon', 'Cup & Co'])).toBe('/tournaments/results/?player=a+b&tournament=Wimbledon&tournament=Cup+%26+Co');
  });
  it.each([
    ['a player and tournaments', 'player=Ann&tournament=Cup&tournament=League', { player: 'Ann', tournaments: ['Cup', 'League'] }],
    ['a tournament given twice, once', 'player=Ann&tournament=Cup&tournament=cup', { player: 'Ann', tournaments: ['Cup'] }],
    ['the first of several players', 'player=Ann&player=Bob', { player: 'Ann', tournaments: [] }],
    ['nothing', '', { player: '', tournaments: [] }],
  ])('reads %s', (_, query, want) => {
    expect(parseResultsView(new URLSearchParams(query))).toEqual(want);
  });
  it('writes back what it reads', () => {
    const query = 'player=Ann&tournament=Cup&tournament=League';
    expect(resultsParams(parseResultsView(new URLSearchParams(query))).toString()).toBe(query);
  });
});

describe('compareEditions', () => {
  const ann = [result({ edition: '2025', group: 'ann 25' }), result({ edition: '2023', group: 'ann 23', finished: '2023-02-01' })];
  const bob = [result({ edition: '2025', group: 'bob 25' }), result({ slug: 'other', tournament: 'Other', edition: '2024', group: 'bob other', finished: '2024-02-01' })];
  const table = (everyEdition: boolean) => compareEditions([ann, bob], everyEdition).map((e) => [e.edition.edition, ...e.results.map((r) => r?.group ?? null)]);
  it('puts players’ results in an edition side by side, those all played in', () => {
    expect(table(false)).toEqual([['2025', 'ann 25', 'bob 25']]);
  });
  it('gives every edition when asked, with a gap where a player was not in it, the latest first', () => {
    expect(table(true)).toEqual([['2025', 'ann 25', 'bob 25'], ['2024', null, 'bob other'], ['2023', 'ann 23', null]]);
  });
  it('puts running editions first', () => {
    const rows = compareEditions([[result({ edition: 'done' }), result({ edition: 'on', finished: null })]], true);
    expect(rows.map((r) => r.edition.edition)).toEqual(['on', 'done']);
  });
});

describe('resultTotals', () => {
  it('adds up the games, how they were placed and the opponents beaten', () => {
    const duels = result({ games: 4, placings: [3, 0, 0, 1], table_size: 2, opponents: 4, beaten: 3 });
    const fours = result({ games: 3, placings: [0, 1, 1, 1], table_size: 4, opponents: 9, beaten: 3 });
    expect(resultTotals([duels, fours])).toEqual({ games: 7, placings: [3, 1, 1, 2], tableSize: 4, opponents: 13, beaten: 6 });
  });
});

describe('beatenText', () => {
  it.each([
    ['a share of the opponents', { opponents: 9, beaten: 6 }, '66.7%'],
    ['a dash without games', { opponents: 0, beaten: 0 }, '—'],
  ])('gives %s', (_, totals, want) => {
    expect(beatenText({ ...resultTotals([]), ...totals })).toBe(want);
  });
});

describe('placingsShown', () => {
  it.each([
    ['first and last of duels', 2, ['first', 'last']],
    ['three places at three-player tables', 3, ['first', 'second', 'last']],
    ['four at four-player tables', 4, ['first', 'second', 'third', 'last']],
  ])('gives %s', (_, tableSize, want) => {
    expect(placingsShown({ placings: [5, 6, 7, 8], tableSize }).map((p) => p.place)).toEqual(want);
  });
  it('keeps each place its count', () => {
    expect(placingsShown({ placings: [5, 0, 0, 8], tableSize: 2 }).map((p) => p.games)).toEqual([5, 8]);
  });
});

describe('timesAhead', () => {
  const ahead = (...rows: (PlayerResult | null)[][]) => timesAhead(rows.map((results) => ({ edition: results.find((r) => r !== null) ?? result({}), results })), rows[0].length);
  it.each([
    ['a medal', [result({ medal: 'silver' }), result({ stage_number: 9 })], [1, 0]],
    ['a higher group', [league({ level: 4, place: 1 }), league({ level: 2, place: 6 })], [0, 1]],
    ['a later stage', [result({ stage_number: 3 }), result({ stage_number: 5 })], [0, 1]],
    ['the better place in groups of one level', [league({ place: 2 }), league({ place: 3 })], [1, 0]],
    ['nobody when the best are level', [result({ stage_number: 3 }), result({ stage_number: 3 }), result({ stage_number: 1 })], [0, 0, 0]],
    ['nobody while it runs', [result({ stage_number: 3, finished: null }), result({ stage_number: 5, finished: null })], [0, 0]],
    ['nobody in an edition only one played', [result({ medal: 'gold' }), null], [0, 0]],
  ])('counts %s', (_, row, want) => {
    expect(ahead(row)).toEqual(want);
  });
  it('adds up the editions', () => {
    expect(ahead([result({ stage_number: 2 }), result({ stage_number: 1 })], [result({ stage_number: 1 }), result({ stage_number: 2 })], [result({ stage_number: 5 }), result({ stage_number: 2 })])).toEqual([2, 1]);
  });
});

describe('tournamentsPlayed', () => {
  it('lists each name once, whatever its case, in order', () => {
    expect(tournamentsPlayed([league({}), result({}), result({ edition: '2023' }), result({ slug: 'cup_2', tournament: 'CUP' })])).toEqual(['Cup', 'League']);
  });
});

describe('isOf', () => {
  it('finds the results of every tournament of a name, ignoring case', () => {
    expect([result({}), result({ slug: 'cup_2', tournament: 'CUP' }), league({})].filter((r) => isOf(r, 'Cup')).map((r) => r.slug)).toEqual(['cup', 'cup_2']);
  });
});

describe('matchesResult', () => {
  it.each([
    ['its tournament, in any case', 'leag', true],
    ['its edition', 'season 9', true],
    ['its group', 'gold 3', true],
    ['nothing of it', 'silver', false],
    ['an empty filter', '', true],
  ])('finds a result by %s', (_, filter, want) => {
    expect(matchesResult(league({}), filter)).toBe(want);
  });
});

describe('RESULT_COLUMNS', () => {
  const order = (col: keyof typeof RESULT_COLUMNS, desc: boolean, rows: PlayerResult[]) => sortRows(rows, RESULT_COLUMNS, { col, desc }).map((r) => r.edition);
  it('sorts results best first: medals, then places, then those with neither', () => {
    const rows = [result({ edition: 'none' }), league({ edition: '2nd', place: 2 }), result({ edition: 'bronze', medal: 'bronze' }), result({ edition: 'gold', medal: 'gold' })];
    expect(order('result', false, rows)).toEqual(['gold', 'bronze', '2nd', 'none']);
  });
  it('sorts how far they got from the highest group, by its level that season and not its name', () => {
    const rows = [league({ edition: 'Gold', group: 'Gold 1', level: 5 }), league({ edition: 'early', group: 'Division 2 1', level: 2 }), league({ edition: 'top', group: 'Grandmaster', level: 1 })];
    expect(order('reached', false, rows)).toEqual(['top', 'early', 'Gold']);
  });
  it('sorts one level by the place there', () => {
    expect(order('reached', false, [league({ edition: '4th', group: 'Gold 1', place: 4 }), league({ edition: '1st', group: 'Gold 3', place: 1 })])).toEqual(['1st', '4th']);
  });
  it('sorts a cup from the latest stage', () => {
    const rows = [2, 10, 1].map((n) => result({ edition: `${n}`, stage: `Stage ${n}`, stage_number: n }));
    expect(order('reached', false, rows)).toEqual(['10', '2', '1']);
  });
  it('sorts by rank with the unranked last', () => {
    expect(order('rank', false, [result({ edition: 'none' }), result({ edition: '11', rank: 11 }), result({ edition: '2', rank: 2 })])).toEqual(['2', '11', 'none']);
  });
});

describe('reachedHref', () => {
  it.each([
    ["a league group's table", league({ slug: 'international', season: '35' }), '/tournaments/?t=international&tables=35&group=Gold+3&player=Ann'],
    ["the player's road through a bracket", result({ slug: 'wimbledon', season: '2025', bracket: true }), '/tournaments/brackets/?t=wimbledon&s=2025&player=Ann'],
    ['nothing for a cup without a bracket', result({ slug: 'us_open' }), null],
    ['nothing for a league without tables', league({ slug: 'duel_curve' }), null],
  ])('leads to %s', (_name, r, want) => {
    expect(reachedHref(r, 'Ann')).toBe(want);
  });
});

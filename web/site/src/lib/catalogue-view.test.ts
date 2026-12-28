import { describe, expect, it } from 'vitest';
import { sortRows } from '@ttac/shared/sort';
import { count } from '@ttac/shared/numbers';
import type { CatalogueGame, CatalogueSeason } from '@ttac/shared/ratings';
import { catalogueGameRow, catalogueHref, linkedGames, tournamentGameHref, cardName, CGE_COLUMNS, cgeRows, cgeYears, entryRows, hasPodiums, latestPodium, gameStateLabel, gameWhere, outcomeNote, placeLabel, placeNames, placeShared, podiumCard, seasonName, shownName, spanYears, stageName, seasonDates, activeYears, regulationsBox } from './catalogue-view';

describe('catalogueHref', () => {
  it('links the list, or one tournament', () => {
    expect(catalogueHref()).toBe('/ratings/tournaments/');
    expect(catalogueHref('french_open')).toBe('/ratings/tournaments/?t=french_open');
  });
});

describe('tournamentGameHref and linkedGames', () => {
  it.each([
    ['a game in a stage and group', { tournament: 'worlds', season: '2022 (Age A)', stage: 'Stage 4', group: 'Lower 12', match_id: 9 }, { season: '2022 (Age A)', stage: 'Stage 4', group: 'Lower 12', page: 1, game: 9 }],
    ['a season with one stage and no group', { tournament: 'intermezzo', season: '24', stage: '', group: '', match_id: 3 }, { season: '24', stage: '', group: '', page: 1, game: 3 }],
  ])('open the tournament on %s, its games narrowed to where it sits', (_, game, wantFilter) => {
    const href = tournamentGameHref(game);
    const url = new URL(href, 'https://site.example');
    expect(url.pathname).toBe('/ratings/tournaments/');
    expect(url.searchParams.get('t')).toBe(game.tournament);
    expect(linkedGames(url.searchParams)).toEqual({ filter: wantFilter, game: game.match_id });
  });
  it.each([
    ['no game', '?t=worlds'],
    ['a game that is not a number', '?t=worlds&game=abc&season=2024'],
    ['a game below 1', '?t=worlds&game=0'],
  ])('give every game, first page, for %s', (_, search) => {
    expect(linkedGames(new URLSearchParams(search))).toEqual({ filter: { page: 1 }, game: null });
  });
});

describe('spanYears', () => {
  it('gives one year, or the first and last', () => {
    expect(spanYears('2024-07-01', '2024-12-20')).toBe('2024');
    expect(spanYears('2019-03-10', '2026-05-31')).toBe('2019 – 2026');
  });
});

describe('stageName', () => {
  it('names a season\'s only stage', () => {
    expect(stageName('')).toBe('Main stage');
    expect(stageName('Stage 4')).toBe('Stage 4');
  });
});

describe('seasonName', () => {
  it.each([
    ['a numbered season', '24', undefined, 'Season 24'],
    ['a year, alone', '2026', undefined, '2026'],
    ['a label starting with a year, alone', '2022 (Age A)', undefined, '2022 (Age A)'],
    ['a year of a tournament with rounds, alone', '2023 Play Off', 'Round', '2023 Play Off'],
    ['a numbered season with its year', '1 (2024)', undefined, 'Season 1 (2024)'],
    ['a named season, as it is', 'First Edition (2023)', undefined, 'First Edition (2023)'],
    ['another named season, as it is', 'Grand Prix 2023', undefined, 'Grand Prix 2023'],
    ['a season the tournament calls an edition', '1 (2024)', 'Edition', 'Edition 1 (2024)'],
    ['a season the tournament calls a round', '31', 'Round', 'Round 31'],
    ['a named season of a tournament with editions', 'Grand Prix 2023', 'Edition', 'Grand Prix 2023'],
  ])('names %s', (_name, label, noun, want) => {
    expect(seasonName(label, noun)).toBe(want);
  });
});

describe('placeLabel', () => {
  it('names the podium places as the Hall of Fame does', () => {
    expect([1, 2, 3].map(placeLabel)).toEqual(['🥇 Champion', '🥈 Runner-Up', '🥉 3rd Place']);
  });
});

describe('cgeYears', () => {
  it.each([
    ['started and finished', '2024-06-01', '2025-02-24', '2024 – 2025'],
    ['finished, no start recorded', null, '2023-05-23', '2023'],
    ['started, not finished', '2026-09-29', null, '2026 –'],
    ['neither', null, null, ''],
  ])('gives the years a CGE tournament ran: %s', (_name, started, finished, want) => {
    expect(cgeYears(started, finished)).toBe(want);
  });
});

describe('shownName', () => {
  it.each([
    ['not rated, marked', 'Nations Cup', false, 'Nations Cup (Not Rated)'],
    ['rated, as it is', 'Wimbledon 2024', true, 'Wimbledon 2024'],
  ])('names a tournament %s', (_name, name, rated, want) => {
    expect(shownName(name, rated)).toBe(want);
  });
});

describe('gameWhere', () => {
  it.each([
    ['all three', { stage: 'Stage 2', group: 'Lower 17', game: 5, cge_name: null }, 'Stage 2 · Lower 17 · game 5'],
    ['no stage', { stage: '', group: 'Bronze 3', game: 7, cge_name: null }, 'Bronze 3 · game 7'],
    ['a stage only', { stage: 'Stage 1', group: '', game: null, cge_name: null }, 'Stage 1'],
    ['none of them', { stage: '', group: '', game: null, cge_name: null }, ''],
    ["CGE's name", { stage: 'Stage 1', group: 'Pool', game: 1181, cge_name: 'WC 2027 Stage 1A 2p Game 1' }, 'WC 2027 Stage 1A 2p Game 1'],
  ])('names the stage, group and game a game sits in: %s', (_name, where, want) => {
    expect(gameWhere(where)).toBe(want);
  });
});

describe('outcomeNote', () => {
  it.each([
    ['resigned', 'resigned'],
    ['timed_out', 'timed out'],
    ['placing_only', 'placing only'],
    ['finished', ''],
    [null, ''],
  ])('notes an outcome of %s as "%s", marking only a seat that did not finish', (outcome, want) => {
    expect(outcomeNote(outcome)).toBe(want);
  });
});

describe('placeNames', () => {
  const at = (place: number, name: string, final = '') => ({ place, name, final, finished: '2025-01-01', source: '' });
  it('gives who took a place, naming the final when a season has several', () => {
    const podium = [at(1, 'ann', 'Odd Games'), at(2, 'bob', 'Odd Games'), at(1, 'cat', 'Even Games')];
    expect(placeNames(podium, 1)).toEqual([
      { name: 'ann', final: 'Odd Games' },
      { name: 'cat', final: 'Even Games' },
    ]);
    expect(placeNames(podium, 3)).toEqual([]);
  });
  it('leaves the final out when there is only one', () => {
    expect(placeNames([at(1, 'ann', 'Final')], 1)).toEqual([{ name: 'ann', final: '' }]);
  });
});

describe('podiumCard', () => {
  const at = (place: number, name: string, final = '') => ({ place, name, final, finished: '2025-01-01', source: '' });
  it("gives a recent podium's card: its season and the first name at each place", () => {
    const podium = [at(1, 'ann', 'Odd Games'), at(1, 'cat', 'Even Games'), at(2, 'bob', 'Odd Games')];
    expect(podiumCard({ slug: 'wimbledon', name: 'Wimbledon', season: '2024', season_name: 'Year', finished: '2025-02-24', podium })).toEqual({
      slug: 'wimbledon',
      name: 'Wimbledon',
      seasonLabel: '2024',
      seasonWord: 'Year',
      finished: '2025-02-24',
      champion: 'ann',
      runnerUp: 'bob',
      third: null,
    });
  });
});

describe('entryRows', () => {
  it.each([
    ['a tournament with games', { first_game: '2019-03-10', last_game: '2026-09-16', seasons: 31, games: 26352, players: 1900 }, '2019 – 2026'],
    ['a tournament with no games yet', { first_game: null, last_game: null, seasons: 0, games: 0, players: 0 }, '—'],
  ])("gives %s's card its years, seasons, games and players", (_, t, years) => {
    expect(entryRows(t)).toEqual([
      ['Active History', years],
      ['Seasons', count(t.seasons)],
      ['Recorded Database Matches', count(t.games)],
      ['Players', count(t.players)],
    ]);
  });
});

describe('cgeRows', () => {
  const cge = (id: number, tournament: string, started: string, finished: string | null, status = 'finished', stage: [number, number] | null = null, state: string | null = null) => ({
    cge_tournament: id, name: `CGE ${id}`, status, organiser: `org ${id}`, started, finished,
    url: `https://cge.example/${id}`, tournament, rated: tournament !== '',
    state, current_stage: stage?.[0] ?? null, stages_total: stage?.[1] ?? null,
  });
  const listed = [
    { slug: 'worlds', name: 'World Championship', rankings: ['community'] },
    { slug: 'duel_curve', name: 'Duel Curve', rankings: ['community'] },
    { slug: 'poker_cup', name: 'Poker Cup', rankings: [] },
  ];
  const rows = cgeRows(listed, [
    cge(5982, 'worlds', '2026-11-01', null, 'Stage 1 of 6', [1, 6], 'running'),
    cge(9, 'cge_9', '2026-10-01', null, 'running'),
    cge(5204, 'worlds', '2025-03-01', '2025-12-01', 'finished', [8, 8], 'finished'),
    cge(4753, 'duel_curve', '2023-12-24', '2024-01-27', 'finished', null, 'finished'),
    cge(3391, 'worlds', '2022-02-01', '2022-11-01'),
    cge(6051, 'poker_cup', '2026-09-01', null, 'running'),
  ]);

  it('lists each tournament of ours once, where its newest CGE tournament stands, and the rest each as CGE has it', () => {
    expect(rows.map((r) => r.key)).toEqual(['worlds', 'cge 9', 'duel_curve', 'poker_cup']);
  });

  it.each(listed)('names and links $slug as its card does', (t) => {
    const row = rows.find((r) => r.key === t.slug);
    expect([row?.name, row?.href]).toEqual([cardName(t), catalogueHref(t.slug)]);
  });

  it('names and links a CGE tournament we do not list as CGE has it', () => {
    const row = rows.find((r) => r.key === 'cge 9');
    expect([row?.name, row?.href]).toEqual(['CGE 9', 'https://cge.example/9']);
  });

  it.each([
    ['of ours has its newest CGE tournament’s state', 'worlds', 'running'],
    ['of one CGE tournament has that one’s', 'duel_curve', 'finished'],
    ['no sync has read has none', 'cge 9', null],
  ])('a row %s', (_, key, state) => {
    expect(rows.find((r) => r.key === key)?.state).toBe(state);
  });

  it('keeps each CGE tournament of a row, newest first, with its years, CGE’s state for it, and the stage one not finished is at', () => {
    expect(rows.find((r) => r.key === 'worlds')?.parts).toEqual([
      { name: 'CGE 5982', url: 'https://cge.example/5982', years: 'since 2026', state: 'running', stage: 'stage 1 of 6' },
      { name: 'CGE 5204', url: 'https://cge.example/5204', years: '2025', state: 'finished', stage: '' },
      { name: 'CGE 3391', url: 'https://cge.example/3391', years: '2022', state: null, stage: '' },
    ]);
  });

  it.each([
    ['several CGE tournaments, one running: from the first start, still open, by the newest one\'s organiser', 'worlds', '2022 –', 'org 5982'],
    ['one CGE tournament, finished', 'duel_curve', '2023 – 2024', 'org 4753'],
    ['one we do not list, running', 'cge 9', '2026 –', 'org 9'],
  ])('dates and credits %s', (_, key, years, organiser) => {
    const row = rows.find((r) => r.key === key);
    expect([row?.years, row?.organiser]).toEqual([years, organiser]);
  });

  it.each([
    ['by name, the table\'s first order', { col: 'name', desc: false }, ['CGE 9', 'Duel Curve', 'Poker Cup (Not Rated)', 'Through the Ages World Championship']],
    ['by years, the latest start first', { col: 'years', desc: true }, ['CGE 9', 'Poker Cup (Not Rated)', 'Duel Curve', 'Through the Ages World Championship']],
    ['by organiser', { col: 'organiser', desc: false }, ['CGE 9', 'Duel Curve', 'Through the Ages World Championship', 'Poker Cup (Not Rated)']],
  ] as const)('sorts %s', (_, sort, want) => {
    expect(sortRows(rows, CGE_COLUMNS, sort).map((r) => r.name)).toEqual(want);
  });
});

describe('cardName', () => {
  it.each([
    ['a major, by the Hall of Fame\'s name', { slug: 'worlds', name: 'World Championship', rankings: ['community'] }, 'Through the Ages World Championship'],
    ['a rated tournament', { slug: 'duel_curve', name: 'Duel Curve', rankings: ['community'] }, 'Duel Curve'],
    ['one shown without being rated', { slug: 'poker_cup', name: 'Poker Cup', rankings: [] }, 'Poker Cup (Not Rated)'],
  ])('names %s', (_, t, want) => {
    expect(cardName(t)).toBe(want);
  });
});

describe('gameStateLabel', () => {
  it.each([
    ['a rated game, unmarked', 'played', true, ''],
    ['a game never played', 'never_played', false, 'Never played'],
    ['an unconfirmed result', 'unconfirmed', false, 'Unconfirmed result, not rated'],
    ['a game replaced by another', 'replaced', false, 'Replaced, not rated'],
    ['a game removed in admin', 'removed', false, 'Removed, not rated'],
    ['a played game its tournament, season or player count leaves unrated', 'played', false, 'Not rated'],
  ])('labels %s', (_name, state, rated, want) => {
    expect(gameStateLabel(state, rated)).toBe(want);
  });
});

describe('hasPodiums', () => {
  it('shows the podium columns when any season has a podium, a Grand Prix final among league seasons included', () => {
    expect(hasPodiums([{ podium: [] }, { podium: [{ place: 1 }] }])).toBe(true);
  });
  it("leaves them out when no season has one, as a ladder's seasons", () => {
    expect(hasPodiums([{ podium: [] }, { podium: [] }])).toBe(false);
    expect(hasPodiums([])).toBe(false);
  });
});

describe('seasonDates and activeYears', () => {
  const season = (first_game: string | null, last_game: string | null) => ({ first_game, last_game });

  it('show a season with no games as having none, and leave it out of the years', () => {
    expect(seasonDates(season('2024-07-01', '2025-02-24'))).toBe('2024-07-01 – 2025-02-24');
    expect(seasonDates(season(null, null))).toBe('No games recorded');
    expect(activeYears([season(null, null), season('2017-10-06', '2017-12-01'), season('2018-01-06', '2019-02-01')])).toBe('2017 – 2019');
    expect(activeYears([season(null, null)])).toBe('—');
  });
});

describe('regulationsBox', () => {
  const editions = [
    { cge_tournament: 4991, name: 'Wimbledon 2024', description: 'Best of three.\n\n  Finals live.  ', url: 'https://cge/4991' },
    { cge_tournament: 4369, name: 'Wimbledon 2023', description: 'CGE 2023.', url: 'https://cge/4369' },
  ];
  it("shows admin's text as bullets, one a line, with no CGE link, as DANeo's box", () => {
    expect(regulationsBox({ rules: editions, regulations: 'Groups of four.\nThe best 16 go on.\n' })).toEqual({
      lines: ['Groups of four.', 'The best 16 go on.'],
      source: null,
    });
  });
  it("shows the latest edition's CGE text as bullets when admin has written none, naming where it is from", () => {
    expect(regulationsBox({ rules: editions, regulations: null })).toEqual({
      lines: ['Best of three.', 'Finals live.'],
      source: { name: 'Wimbledon 2024', url: 'https://cge/4991' },
    });
  });
  it('shows nothing when neither has any', () => {
    expect(regulationsBox({ rules: [] })).toBeNull();
    expect(regulationsBox({ rules: [], regulations: ' \n ' })).toBeNull();
  });
});


describe('catalogueGameRow', () => {
  const game: CatalogueGame = {
    match_id: 7,
    date: '2026-05-31',
    season: '2026',
    stage: 'Stage 5',
    group: 'group 1',
    game: 1,
    cge_name: null,
    state: 'played',
    rated: true,
    replay_code: 'COJOSAPOMA',
    seats: [
      { name: 'Ann', score: 235, outcome: 'finished' },
      { name: 'Cy', score: 0, outcome: 'resigned' },
    ],
    videos: 0,
    ruling: null,
  };
  it("shows a ruling's reason, and its points beside how each player ended", () => {
    const row = catalogueGameRow({ ...game, ruling: { reason: 'The last move did not count', points: [2, 5] } }, 'Season');
    expect(row.ruling).toBe('The last move did not count');
    expect(row.seats.map((s) => s.note)).toEqual(['2 pts', 'resigned, 5 pts']);
  });
  it('turns a played game into a row: its season, where it was, each seat linked with its score and how it ended, the code', () => {
    expect(catalogueGameRow(game, 'Season')).toEqual({
      key: '7',
      date: '2026-05-31',
      context: '2026',
      where: 'Stage 5 · group 1 · game 1',
      tag: '',
      unplayed: false,
      seats: [
        { label: 'Ann', link: 'Ann', detail: '', score: 235, note: '' },
        { label: 'Cy', link: 'Cy', detail: '', score: 0, note: 'resigned' },
      ],
      code: 'COJOSAPOMA',
    });
  });
  it.each([
    ['no video', 0, undefined],
    ['one video', 1, { game: 7, count: 1 }],
    ['several videos', 3, { game: 7, count: 3 }],
  ])('gives a game with %s its videos', (_, videos, want) => {
    expect(catalogueGameRow({ ...game, videos }, 'Season').video).toEqual(want);
  });
  it.each([
    ['the linked game', 7, true],
    ['another game', 8, undefined],
    ['no linked game', null, undefined],
  ])('singles out %s', (_, chosen, want) => {
    expect(catalogueGameRow(game, 'Season', chosen).chosen).toBe(want);
  });
  it('marks a game never played, with its label', () => {
    const row = catalogueGameRow({ ...game, state: 'never_played', rated: false, replay_code: null }, 'Season');
    expect([row.unplayed, row.tag, row.code]).toEqual([true, 'Never played', null]);
  });
});

describe('latestPodium', () => {
  const podium = [{ place: 1, name: 'Ann', final: '', finished: null, source: 'run' }] as unknown as CatalogueSeason['podium'];
  it.each([
    ['the last finished season, not the one being played', [{ label: '34', podium }, { label: '35', podium }, { label: '36', podium: [] }], '35'],
    ['none where no season has one', [{ label: '1', podium: [] }], null],
  ])('is %s', (_name, seasons, want) => {
    expect(latestPodium(seasons)).toBe(want);
  });
});

describe('placeShared', () => {
  it.each([
    ['two second: nobody is third', [1, 2, 2], 3, true],
    ['two first: nobody is second', [1, 1, 3], 2, true],
    ['two first: the next is third', [1, 1, 3], 3, false],
    ['three first: nobody is third', [1, 1, 1], 3, true],
    ['third not recorded', [1, 2], 3, false],
    ['nothing recorded', [], 1, false],
  ])('tells a place taken up by a tie above from one not recorded: %s', (_name, places, place, want) => {
    expect(placeShared(places.map((p) => ({ place: p, final: '' })), place)).toBe(want);
  });
  it('does not take the winners of two finals for a tie', () => {
    expect(placeShared([{ place: 1, final: 'Odd Games' }, { place: 1, final: 'Even Games' }], 2)).toBe(false);
  });
});

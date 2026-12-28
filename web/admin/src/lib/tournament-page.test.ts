import type { PodiumFrom } from './rulesets';
import { describe, expect, it } from 'vitest';
import {
  divisionList,
  divisionsChanged,
  divisionText,
  fieldId,
  levelNamesPatch,
  noteAction,
  patchReady,
  pointsSavable,
  pointsList,
  pointsText,
  renamedFrom,
  renameCheck,
  scoringPatch,
  seasonBox,
  seasonPointsShown,
  seasonPointsValue,
  settingBox,
  settingPatch,
  opensSettings,
  settingsHref,
  toggledCounts,
  tournamentLoad,
  seasonResultsFileName,
} from './tournament-page';
import type { AdminResult } from './admin-api';

describe('pointsList and pointsText', () => {
  it.each([
    ['dashes', '6-3-1-0', 4, [6, 3, 1, 0]],
    ['commas and spaces around', ' 5, 2, 0 ', 3, [5, 2, 0]],
    ['spaces', '2 0', 2, [2, 0]],
    ['a decimal', '2.5-1-0', 3, [2.5, 1, 0]],
  ])('read points per place from a box with %s', (_name, box, players, want) => {
    expect(pointsList(box, players)).toEqual(want);
  });

  it('read an empty box as no scoring for that player count', () => {
    expect(pointsList('  ', 3)).toEqual([]);
  });

  it('refuse points the API would refuse', () => {
    for (const [text, players] of [
      ['5-2', 3],
      ['2-5-0', 3],
      ['2-x', 2],
      ['3--1', 2],
      ['6-3-1-0', 3],
    ] as const) {
      expect(pointsList(text, players)).toBeNull();
    }
  });

  it('write points for the box pointsList reads', () => {
    expect(pointsText([6, 3, 1, 0])).toBe('6-3-1-0');
    expect(pointsText([])).toBe('');
  });
});

describe('levelNamesPatch', () => {
  const saved = { season_name: '', stage_name: 'Season' };

  it('sends only the names that changed, trimmed', () => {
    expect(levelNamesPatch({ season_name: ' Edition ', stage_name: 'Season' }, saved)).toEqual({ season_name: 'Edition' });
    expect(levelNamesPatch({ season_name: '', stage_name: '' }, saved)).toEqual({ stage_name: '' });
  });

  it('sends nothing when nothing changed, and refuses a name the API would refuse', () => {
    expect(levelNamesPatch({ season_name: ' ', stage_name: 'Season' }, saved)).toEqual({});
    expect(levelNamesPatch({ season_name: 'x'.repeat(33), stage_name: 'Season' }, saved)).toBeNull();
  });
});

describe('scoringPatch', () => {
  const saved = { points_2p: [], points_3p: [5, 2, 0], points_4p: [6, 3, 1, 0] };

  it('sends only the player counts whose points changed', () => {
    expect(scoringPatch({ 2: '', 3: '5-2-0', 4: '6-4-1-0' }, saved)).toEqual({ points_4p: [6, 4, 1, 0] });
    expect(scoringPatch({ 2: '4-0', 3: '', 4: '6-3-1-0' }, saved)).toEqual({ points_2p: [4, 0], points_3p: [] });
  });

  it('sends nothing when nothing changed, and refuses points the API would refuse', () => {
    expect(scoringPatch({ 2: '', 3: '5, 2, 0', 4: '6-3-1-0' }, saved)).toEqual({});
    expect(scoringPatch({ 2: '', 3: '5-2', 4: '6-3-1-0' }, saved)).toBeNull();
  });
});

describe('seasonPointsShown', () => {
  it.each<[string, string, PodiumFrom | undefined, string, string[]]>([
    ['a numbered league season', 'league', 'top_divisions', '6', ['timeout_penalty']],
    ['a named league season', 'league', undefined, '2023 Play Off', []],
    ['a cup season', 'cup', 'final_stage', '2024', []],
    ['a season whose podium adds up every stage', 'cup', 'all_stages', '2026', ['missed_round_points']],
  ])('offers a time-out penalty for a numbered league season, and points for a missed round where every stage counts: %s', (_name, kind, podium, season, want) => {
    expect(seasonPointsShown(kind, podium, season)).toEqual(want);
  });
});

describe('seasonPointsValue', () => {
  it.each([
    ['timeout_penalty', '-1', -1],
    ['timeout_penalty', ' 0 ', 0],
    ['timeout_penalty', '-0.5', -0.5],
    ['missed_round_points', '4', 4],
    ['missed_round_points', '2.5', 2.5],
  ] as const)('reads %s "%s" as %d', (setting, box, want) => {
    expect(seasonPointsValue(setting, box)).toBe(want);
  });

  it('refuses a positive penalty, and anything that is not a number', () => {
    for (const text of ['1', '', 'minus one', '-']) {
      expect(seasonPointsValue('timeout_penalty', text)).toBeNull();
    }
    for (const text of ['', 'four', '-']) {
      expect(seasonPointsValue('missed_round_points', text)).toBeNull();
    }
  });
});

describe('settingsHref and opensSettings', () => {
  it('link to a tournament settings page', () => {
    expect(settingsHref('royal_league')).toBe('/tournament/?t=royal_league');
  });

  it('link to a group with its settings open, and read that back', () => {
    expect(settingsHref('quick_and_dirty', true)).toBe('/tournament/?t=quick_and_dirty&open=settings');
    expect(opensSettings(new URLSearchParams('t=quick_and_dirty&open=settings'))).toBe(true);
    expect(opensSettings(new URLSearchParams('t=quick_and_dirty'))).toBe(false);
  });
});

describe('toggledCounts', () => {
  it('adds or removes a player count, kept in order', () => {
    expect(toggledCounts([2, 4], 3, true)).toEqual([2, 3, 4]);
    expect(toggledCounts([2, 3, 4], 2, false)).toEqual([3, 4]);
  });

  it('refuses to leave no player count rated (turn the tournament off instead)', () => {
    expect(toggledCounts([3], 3, false)).toBeNull();
  });
});

describe('seasonBox', () => {
  it.each([
    ['the tournament and season on', true, true, { checked: true, locked: false }],
    ['the season off', true, false, { checked: false, locked: false }],
    ['the tournament off', false, true, { checked: false, locked: true }],
    ['both off', false, false, { checked: false, locked: true }],
  ])('shows a season box with %s as it takes effect', (_name, tournamentOn, seasonOn, want) => {
    expect(seasonBox(tournamentOn, seasonOn)).toEqual(want);
  });
});

describe('settingBox', () => {
  it.each([
    ['shown', { visible: true, rated: false, superblitz_rated: false, bracket: true }, { checked: true, locked: false }],
    ['rated', { visible: false, rated: true, superblitz_rated: false, bracket: false }, { checked: false, locked: false }],
    ['superblitz rated', { visible: false, rated: false, superblitz_rated: true, bracket: false }, { checked: false, locked: false }],
    ['neither shown nor rated', { visible: false, rated: false, superblitz_rated: false, bracket: true }, { checked: false, locked: true }],
  ])('locks the bracket box of a tournament %s until it is shown or rated', (_name, t, want) => {
    expect(settingBox('bracket', { ...t, community: false, blitz: false })).toMatchObject(want);
  });

  it('never locks another setting', () => {
    const t = { visible: false, rated: false, superblitz_rated: false, community: true, blitz: false, bracket: false };
    expect(settingBox('community', t)).toMatchObject({ checked: true, locked: false });
  });
});

describe('settingPatch', () => {
  it.each([
    ['turning on Standard clears SuperBlitz', 'rated', true, { rated: true, superblitz_rated: false }],
    ['turning off Standard only clears Standard', 'rated', false, { rated: false }],
    ['turning on SuperBlitz clears Standard', 'superblitz_rated', true, { superblitz_rated: true, rated: false }],
    ['turning off SuperBlitz only clears SuperBlitz', 'superblitz_rated', false, { superblitz_rated: false }],
    ['other settings pass through', 'visible', true, { visible: true }],
  ])('%s', (_name, key, checked, want) => {
    expect(settingPatch(key as 'rated' | 'superblitz_rated' | 'visible', checked)).toEqual(want);
  });
});

describe('divisionList and divisionText', () => {
  it('read top divisions from a comma-separated box, dropping blanks', () => {
    expect(divisionList(' Grandmaster, Diamond ,,')).toEqual(['Grandmaster', 'Diamond']);
    expect(divisionList('  ')).toEqual([]);
  });

  it('write them back for the box', () => {
    expect(divisionText(['Grandmaster', 'Diamond'])).toBe('Grandmaster, Diamond');
  });
});

describe('renameCheck', () => {
  const stages = ['', 'Stage 1', 'Stage 2'];
  it.each([
    ['a new name', ' Qualification ', { ok: true, reason: '' }],
    ['unchanged', 'Stage 1', { ok: false, reason: '' }],
    ['unchanged but for spaces', ' Stage 1 ', { ok: false, reason: '' }],
    ['empty', '  ', { ok: false, reason: '' }],
    ['another stage\'s name', 'Stage 2', { ok: false, reason: 'Another stage is named Stage 2.' }],
    ['over 64 characters', 'x'.repeat(65), { ok: false, reason: 'A name is at most 64 characters.' }],
  ])('says whether Stage 1 can take a typed name, and why not when there is a reason: %s', (_name, typed, want) => {
    expect(renameCheck(typed, 'Stage 1', stages, 'stage')).toEqual(want);
  });

  it('names what the name is taken by', () => {
    expect(renameCheck('2022', '1', ['1', '2022'], 'season').reason).toBe('Another season is named 2022.');
  });
});

describe('renamedFrom', () => {
  it.each([
    ['renamed', 'Season 2024', '2024', '2024'],
    ['kept', '2024', '2024', null],
    ['with no original', '2024', '', null],
  ])('gives the original name only when it was renamed: %s', (_name, name, original, want) => {
    expect(renamedFrom(name, original)).toBe(want);
  });
});

describe('divisionsChanged', () => {
  it.each([
    ['the same but for spaces and blanks', ' Grandmaster ,Diamond,', false],
    ['one more', 'Grandmaster, Diamond, Gold', true],
    ['emptied', ' ', true],
  ])('sees top divisions as changed when %s', (_name, text, want) => {
    expect(divisionsChanged(text, ['Grandmaster', 'Diamond'])).toBe(want);
  });
});

describe('patchReady', () => {
  it.each([
    ['a change', { season_name: 'Edition' }, true],
    ['nothing changed', {}, false],
    ['a refused box', null, false],
  ])('lets a patch be saved with %s', (_name, patch, want) => {
    expect(patchReady(patch)).toBe(want);
  });
});

describe('pointsSavable', () => {
  it.each([
    ['a new penalty', -2, -1, true],
    ['the saved one', -1, -1, false],
    ['an unreadable box', null, -1, false],
  ])('lets a penalty be saved with %s', (_name, value, saved, want) => {
    expect(pointsSavable(value, saved)).toBe(want);
  });
});

describe('fieldId', () => {
  it.each([
    ['plain parts', ['note', 'royal_league', '6', ''], 'note-royal_league-6-'],
    ['a season label with spaces and a slash', ['season-rated', '2023 Play Off/A'], 'season-rated-2023_Play_Off_A'],
  ])('builds an element id from %s', (_name, parts, want) => {
    expect(fieldId(...parts)).toBe(want);
  });
});

describe('noteAction', () => {
  it.each([
    ['an open note closes', true, 'Best of three', 'close'],
    ['a closed empty note is added', false, '', 'add'],
    ['a closed note is edited', false, 'Best of three', 'edit'],
  ] as const)('%s', (_name, open, note, want) => {
    expect(noteAction(open, note)).toBe(want);
  });
});

describe('tournamentLoad', () => {
  const T = { slug: 'royal_league' } as never;
  const ok = <D>(data: D): AdminResult<D> => ({ ok: true, data });
  const refused = (status: number, message: string): AdminResult<never> => ({ ok: false, status, message });

  it.each([
    ['the tournament refused', refused(500, 'The API is down.'), ok([]), 'The API is down.'],
    ['the list refused', ok(T), refused(500, 'The list is down.'), 'The list is down.'],
  ])('passes the API\'s reason on when %s', (_name, one, rows, want) => {
    expect(tournamentLoad('royal_league', one, rows)).toEqual({ kind: 'error', message: want });
  });

  it('names the tournament the API does not know', () => {
    const got = tournamentLoad('royal_league', refused(404, 'Not found.'), ok([]));
    expect(got.kind === 'error' && got.message.includes('royal_league')).toBe(true);
  });

  it('is ready when both answers are', () => {
    expect(tournamentLoad('royal_league', ok(T), ok([]))).toEqual({ kind: 'ready', data: T });
  });
});

describe('seasonResultsFileName', () => {
  it.each([
    ['a plain label', 'World Championship', '', '2025', 'World Championship - Season 2025 - Results.csv'],
    ['what it calls a season', 'Team Championship', 'Edition', '3', 'Team Championship - Edition 3 - Results.csv'],
    ['characters a file name cannot hold as one dash', 'A/B: Cup', '', '2023 "B"', 'A-B- Cup - Season 2023 -B- - Results.csv'],
  ])('names %s', (_, tournament, word, season, want) => {
    expect(seasonResultsFileName(tournament, word, season)).toBe(want);
  });
});

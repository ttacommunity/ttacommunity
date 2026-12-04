import { describe, expect, it } from 'vitest';
import { awaitStartedRun, canDelete, changesSummary, changesTabs, keepPolling, parseProgress, publishVerb, runGoing, runLabel, runSize, runTone, sectionView, shownRuns, summaryLines } from './runs-view';

describe('parseProgress', () => {
  it('reads the step, label, time taken and time left from an engine line', () => {
    expect(parseProgress('[1/135] still on 133 steps in 4 workers | elapsed 2m00s | eta 2h23m18s')).toEqual({
      done: 1,
      total: 135,
      label: 'still on 133 steps in 4 workers',
      elapsed: '2m00s',
      eta: '2h23m18s',
    });
  });

  it('leaves the time left empty when the engine does not know it yet', () => {
    expect(parseProgress('[0/1] still on pairs | elapsed 0m30s | eta ?')).toMatchObject({ done: 0, total: 1, eta: '' });
  });

  it.each([
    ['an empty line', ''],
    ['a run header', 'run 33: community, engine 218f9a35'],
    ['a step out of none', '[3/0] nothing | elapsed 1s | eta 1s'],
  ])('gives null for %s, so the page shows it as it is', (_name, line) => {
    expect(parseProgress(line)).toBeNull();
  });
});

describe('canDelete', () => {
  const run = { status: 'complete', current: false, protected: false, deleting: false } as const;

  it('lets an unprotected run that is neither shown nor going be deleted', () => {
    expect(canDelete(run)).toBe(true);
    expect(canDelete({ ...run, status: 'failed' })).toBe(true);
  });

  it.each([
    ['protected', { protected: true }],
    ['shown', { current: true }],
    ['going', { status: 'running' }],
    ['already deleting', { deleting: true }],
  ] as const)('hides delete on a %s run', (_name, change) => {
    expect(canDelete({ ...run, ...change })).toBe(false);
  });
});

describe('keepPolling', () => {
  const now = 1_000_000;

  it.each([
    ['a run going', 'running', false, 0, true],
    ['a run being deleted', 'complete', true, 0, true],
    ['only finished runs', 'complete', false, 0, false],
    ['finished runs while a started run is awaited', 'complete', false, now + 1, true],
    ['finished runs once the wait is over', 'complete', false, now - 1, false],
  ])('polls while a run is going, being deleted or awaited: %s', (_name, status, deleting, waitingUntil, want) => {
    expect(keepPolling([{ status, deleting }], waitingUntil, now)).toBe(want);
  });
});

describe('awaitStartedRun', () => {
  it('waits three minutes for a started run to appear', () => {
    expect(awaitStartedRun(1_000_000)).toBe(1_000_000 + 3 * 60 * 1000);
  });
});

const RUN = (id: number, over: Partial<{ ranking: string; status: 'running' | 'complete' | 'failed'; current: boolean; deleting: boolean }> = {}) => ({
  id,
  ranking: 'community',
  status: 'complete' as const,
  current: false,
  deleting: false,
  ...over,
});

describe('runs panel', () => {
  it.each([
    ['the one on the site', RUN(5, { current: true }), 'On the site'],
    ['one being deleted', RUN(4, { deleting: true }), 'Deleting…'],
    ['a failed one', RUN(3, { status: 'failed' }), 'Failed'],
    ['a complete one', RUN(2), 'Complete'],
    ['a running one', RUN(6, { status: 'running' }), 'Running'],
  ])('labels %s', (_, run, want) => {
    expect(runLabel(run)).toBe(want);
  });

  it.each([
    ['the one on the site in gold', RUN(5, { current: true }), 'gold'],
    ['a running one in the warning tone', RUN(6, { status: 'running' }), 'warn'],
    ['a complete one in the good tone', RUN(2), 'good'],
    ['a failed one in the bad tone', RUN(3, { status: 'failed' }), 'bad'],
    ['one being deleted muted', RUN(4, { deleting: true }), 'muted'],
  ])('tones %s', (_, run, want) => {
    expect(runTone(run)).toBe(want);
  });

  it.each([
    ['a later run publishes', RUN(7), 'Publish'],
    ['an earlier run rolls back', RUN(3), 'Roll back to'],
    ['a first run in another track publishes', RUN(3, { ranking: 'superblitz' }), 'Publish'],
  ])('%s', (_, run, want) => {
    expect(publishVerb([RUN(5, { current: true }), RUN(7), RUN(3)], run)).toBe(want);
  });

  it.each([
    ['the latest few', false, [9, 8]],
    ['all when asked', true, [9, 8, 7]],
  ])('shows %s', (_, all, want) => {
    expect(shownRuns([RUN(9), RUN(8), RUN(7)], all, 2).map((r) => r.id)).toEqual(want);
  });

  it.each([
    ['one running', [RUN(2), RUN(3, { status: 'running' })], true],
    ['none running', [RUN(2)], false],
  ])('knows a run is going with %s', (_, runs, want) => {
    expect(runGoing(runs)).toBe(want);
  });
});

describe('runSize', () => {
  it.each([
    ['a finished run', 'complete', 4_000_000_000, '4.0 GB'],
    ['a failed run with nothing left', 'failed', 0, '0 B'],
    ['a run still going, its rows not yet recorded', 'running', 0, ''],
  ] as const)('writes %s', (_, status, bytes, want) => {
    expect(runSize(status, bytes)).toBe(want);
  });
});

describe('changesSummary', () => {
  const still = { run: 45, against: 44, new: 0, gone: 0, moved_1: 0, moved_10: 0, moved_50: 0, moved_100: 0, biggest: [] };

  it('says in one line that nothing changed when no rating or player did', () => {
    expect(changesSummary(still)).toEqual({ same: true, line: 'Run 45 rates everyone as run 44 did' });
  });

  it.each([
    ['a player gone', { ...still, gone: 1 }, []],
    ['a new player', { ...still, new: 1 }, []],
    ['a move under a point', { ...still, biggest: [{ change: 0.4 }] }, []],
    [
      'moves past some thresholds',
      { ...still, moved_1: 3, moved_10: 3, moved_50: 2, biggest: [{ change: -120 }] },
      [
        { points: 1, count: 3 },
        { points: 10, count: 3 },
        { points: 50, count: 2 },
      ],
    ],
  ])('lists only the thresholds someone crossed after %s', (_name, c, thresholds) => {
    expect(changesSummary(c)).toEqual({ same: false, thresholds });
  });
});

describe('the changes sheet', () => {
  const still = { run: 45, against: 44, new: 0, gone: 0, moved_1: 0, moved_10: 0, moved_50: 0, moved_100: 0, biggest: [] };
  const none = { section: 'counts' as const, total: 0, rows: [] };
  const games = { where: '3-Player', what: 'games', before: '20', after: '21' };
  const counted = { section: 'counts' as const, total: 25, rows: Array.from({ length: 20 }, () => games) };

  it.each([
    ['nothing changed', { ...still, sections: [none] }, ['Summary', 'Ratings', 'Counts']],
    ['a section changed', { ...still, sections: [counted] }, ['Summary', 'Ratings', 'Counts (25)']],
    ['tournament results changed', { ...still, sections: [none, { section: 'results' as const, total: 3, rows: [] }] }, ['Summary', 'Ratings', 'Counts', 'Tournament results (3)']],
    ['titles changed', { ...still, sections: [none, { section: 'titles' as const, total: 2, rows: [] }] }, ['Summary', 'Ratings', 'Counts', 'Titles (2)']],
    ['the community leaderboard changed', { ...still, sections: [none, { section: 'community_leaderboard' as const, total: 4, rows: [] }] }, ['Summary', 'Ratings', 'Counts', 'Community leaderboard (4)']],
    ['records changed', { ...still, sections: [none, { section: 'records' as const, total: 69203, rows: [] }] }, ['Summary', 'Ratings', 'Counts', 'Records (69,203)']],
  ])('names a tab for the summary, ratings and each section, with its count when %s', (_name, c, labels) => {
    expect(changesTabs(c).map((t) => t.label)).toEqual(labels);
  });

  it.each([
    ['nothing changed', { ...still, sections: [none] }, [false, 'No changes'], [false, 'No changes']],
    ['ratings moved', { ...still, moved_1: 3, new: 1, biggest: [{ change: 5 }], sections: [none] }, [true, '3 moved more than 1 point, 1 new'], [false, 'No changes']],
    ['a rating moved under a point', { ...still, biggest: [{ change: 0.4 }], sections: [none] }, [true, 'Moved less than 1 point'], [false, 'No changes']],
    ['a player gone', { ...still, gone: 2, sections: [none] }, [true, '2 gone'], [false, 'No changes']],
    ['a section changed', { ...still, sections: [counted] }, [false, 'No changes'], [true, '25 changes']],
  ])('sums up each tab in one line when %s', (_name, c, ratings, counts) => {
    expect(summaryLines(c).map((l) => [l.name, l.changed, l.line])).toEqual([
      ['Ratings', ...ratings],
      ['Counts', ...counts],
    ]);
  });

  it('says in one line that a section has no changes', () => {
    expect(sectionView(none)).toEqual({ none: true, line: 'No changes.' });
  });

  it.each([
    ['a value of no player', { section: 'counts' as const, total: 1, rows: [games] }, { caption: 'Counts: 1 change', more: 0, players: false }],
    ['more than it shows', counted, { caption: 'Counts: 25 changes', more: 5, players: false }],
    ['a player\'s value', { section: 'counts' as const, total: 1, rows: [{ ...games, player: 'Ann' }] }, { caption: 'Counts: 1 change', more: 0, players: true }],
  ])('lists a section\'s changes, with how many more there are, for %s', (_name, s, want) => {
    expect(sectionView(s)).toMatchObject({ none: false, rows: s.rows, ...want });
  });
});

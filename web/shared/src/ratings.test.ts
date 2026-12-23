import { describe, expect, it } from 'vitest';
import {
  catalogueGames,
  revalidating,
  challengeBoard,
  challengeEntries,
  challengeHighscores,
  challengePlayer,
  challengePlayers,
  challengeWeeks,
  nostradamusEditions,
  nostradamusGame,
  isSlug,
  tournamentParam,
  RatingsApiError,
  seasonBracket,
  siteVisits,
  assets,
  activity,
  tournamentSeries,
  hallOfFame,
  catalogue,
  catalogueTournament,
  stageGroups,
  recentPodiums,
  agreement,
  seatAnalysis,
  winChance,
  ratingPercentiles,
  calibration,
  currentRun,
  distribution,
  history,
  leaderboard,
  player,
  playerHistory,
  playerMatches,
  communityLeaderboard,
  errorFields,
  titleName,
  playerAchievements,
  playerCareer,
  playerMatrix,
  playerSeats,
  playerRivals,
  playerVersus,
  yearLeaderboard,
  years,
} from './ratings';

interface Call {
  url: string;
  init?: RequestInit;
}

function fakeFetch(status: number, body: string): { fetch: typeof fetch; calls: Call[] } {
  const calls: Call[] = [];
  const fn = async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ url: String(input), init });
    return new Response(body, { status, headers: { 'Content-Type': 'application/json' } });
  };
  return { fetch: fn as typeof fetch, calls };
}

describe('isSlug', () => {
  it.each([
    ['a slug', 'us_open', true],
    ['one letter', 'w', true],
    ['64 characters', `a${'b'.repeat(63)}`, true],
    ['65 characters', `a${'b'.repeat(64)}`, false],
    ['a leading digit', '1st', false],
    ['capitals', 'US_Open', false],
    ['punctuation', 'Bad!', false],
    ['nothing', '', false],
  ])('says whether %s is one', (_name, s, want) => {
    expect(isSlug(s)).toBe(want);
  });
});

describe('tournamentParam', () => {
  it.each([
    ['a tournament', 't=slow_burn', 'slow_burn'],
    ['a tournament beside other settings', 't=quick_and_dirty&open=settings', 'quick_and_dirty'],
    ['no address', '', null],
    ['an empty tournament', 't=', null],
    ['capitals', 't=Wimbledon', null],
    ['a leading digit', 't=9cup', null],
    ['a slash', 't=a%2Fb', null],
    ['a path', 't=../me', null],
    ['65 characters', `t=${'a'.repeat(65)}`, null],
  ])('reads %s', (_name, search, want) => {
    expect(tournamentParam(new URLSearchParams(search))).toBe(want);
  });
});

describe('currentRun', () => {
  it('reads the current run without credentials', async () => {
    const f = fakeFetch(200, '{"run_id":5,"published_at":"2026-09-27T04:52:18Z"}');
    const run = await currentRun('https://api.example', f.fetch);

    expect(run).toEqual({ run_id: 5, published_at: '2026-09-27T04:52:18Z' });
    expect(f.calls).toHaveLength(1);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/runs/current');
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });

  it('accepts a base URL with a trailing slash', async () => {
    const f = fakeFetch(200, '{"run_id":5,"published_at":"2026-09-27T04:52:18Z"}');
    await currentRun('https://api.example/', f.fetch);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/runs/current');
  });

  it("raises the API's message when nothing is published", async () => {
    const f = fakeFetch(503, '{"error":"no rating run has been published yet"}');
    const err = await currentRun('https://api.example', f.fetch).catch((e: unknown) => e);

    expect(err).toBeInstanceOf(RatingsApiError);
    expect(err).toMatchObject({ status: 503, message: 'no rating run has been published yet' });
  });

  it("quotes a server error's request id in its message, to report it by", async () => {
    const f = fakeFetch(500, '{"error":"internal error","request_id":"0123456789abcdef"}');
    const err = await currentRun('https://api.example', f.fetch).catch((e: unknown) => e);

    expect(err).toMatchObject({ status: 500, message: expect.stringContaining('0123456789abcdef') });
  });

  it('asks once for every caller on the page', async () => {
    const f = fakeFetch(200, '{"run_id":5,"published_at":"2026-09-27T04:52:18Z"}');
    const [a, b] = await Promise.all([currentRun('https://api.example', f.fetch), currentRun('https://api.example', f.fetch)]);
    await currentRun('https://api.example', f.fetch);

    expect(a).toEqual(b);
    expect(f.calls).toHaveLength(1);
  });

  it('asks again after a failure', async () => {
    let status = 500;
    const calls: string[] = [];
    const fetchFn = (async (input: RequestInfo | URL) => {
      calls.push(String(input));
      return new Response(status === 200 ? '{"run_id":5,"published_at":"2026-09-27T04:52:18Z"}' : '{"error":"down"}', { status });
    }) as typeof fetch;

    await expect(currentRun('https://api.example', fetchFn)).rejects.toBeInstanceOf(RatingsApiError);
    status = 200;
    await expect(currentRun('https://api.example', fetchFn)).resolves.toMatchObject({ run_id: 5 });
    expect(calls).toHaveLength(2);
  });

  it('raises a plain message when the error body is not JSON', async () => {
    const f = fakeFetch(502, '<html>Bad gateway</html>');
    const err = await currentRun('https://api.example', f.fetch).catch((e: unknown) => e);

    expect(err).toMatchObject({ status: 502, message: 'request failed (502)' });
  });

  it('passes ranking query param and caches separately per ranking', async () => {
    const f = fakeFetch(200, '{"run_id":9,"published_at":"2026-11-13T00:00:00Z"}');
    await currentRun('https://api.example', 'superblitz', f.fetch);
    await currentRun('https://api.example', 'superblitz', f.fetch);
    await currentRun('https://api.example', 'community', f.fetch);

    expect(f.calls).toHaveLength(2);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/runs/current?ranking=superblitz');
    expect(f.calls[1]?.url).toBe('https://api.example/v1/runs/current');
  });
});

describe('leaderboard', () => {
  it('asks for one run, model and format without credentials', async () => {
    const f = fakeFetch(200, '{"run_id":5,"model":"glicko2_std","format":2,"players":[]}');
    const board = await leaderboard('https://api.example', 5, 'glicko2_std', 2, f.fetch);

    expect(board.run_id).toBe(5);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/runs/5/leaderboard?model=glicko2_std&format=2');
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });

  it("raises the API's message for a run that is not published", async () => {
    const f = fakeFetch(404, '{"error":"no published rating run has this id"}');
    const err = await leaderboard('https://api.example', 9, 'glicko2_std', 0, f.fetch).catch((e: unknown) => e);

    expect(err).toMatchObject({ status: 404, message: 'no published rating run has this id' });
  });
});

describe('history for Live figures', () => {
  it('asks for the board a month on from the list\u2019s', async () => {
    const f = fakeFetch(200, '{"run_id":5,"model":"glicko2_std","format":2,"window":"month","at":"2026-09-30","players":[]}');
    await history('https://api.example', 5, 'glicko2_std', 2, 'month', f.fetch, true);

    expect(f.calls.map((c) => c.url)).toEqual(['https://api.example/v1/runs/5/history?model=glicko2_std&format=2&window=month&live=true']);
  });
});

describe('history', () => {
  it('asks for the board a delta window compares with', async () => {
    const f = fakeFetch(200, '{"run_id":5,"model":"glicko2_std","format":2,"window":"month","at":"2026-09-30","players":[]}');
    const got = await history('https://api.example', 5, 'glicko2_std', 2, 'month', f.fetch);
    await history('https://api.example', 5, 'glicko2_daneo', 0, 'last_update', f.fetch);

    expect(got.at).toBe('2026-09-30');
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/history?model=glicko2_std&format=2&window=month',
      'https://api.example/v1/runs/5/history?model=glicko2_daneo&format=0&window=last_update',
    ]);
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });
});

describe('player routes', () => {
  it('encode the name as one path segment and send no credentials', async () => {
    const f = fakeFetch(200, '{}');
    await player('https://api.example', 5, 'a/b c?', f.fetch);
    await playerHistory('https://api.example', 5, 'Ann', 3, f.fetch);
    await playerMatches('https://api.example', 5, 'Ann', 0, 'glicko2_daneo_softer', 2, false, true, f.fetch);
    await playerMatches('https://api.example', 5, 'Ann', 0, 'glicko2_daneo_softer', 2, true, true, f.fetch);
    await playerMatches('https://api.example', 5, 'Ann', 0, 'glicko2_daneo_softer', 2, true, false, f.fetch);
    await playerRivals('https://api.example', 5, 'Ann', 4, false, true, f.fetch);
    await playerRivals('https://api.example', 5, 'Ann', 4, true, false, f.fetch);
    await playerCareer('https://api.example', 5, 'Ann', 2, 'glicko2_daneo_softer', f.fetch);
    await playerVersus('https://api.example', 5, 'Ann', 'b/c', false, true, f.fetch);
    await playerVersus('https://api.example', 5, 'Ann', 'b/c', true, true, f.fetch);
    await playerVersus('https://api.example', 5, 'Ann', 'b/c', true, false, f.fetch);
    await playerMatrix('https://api.example', 5, 'Ann', 3, null, f.fetch);
    await playerMatrix('https://api.example', 5, 'Ann', 0, 2024, f.fetch);
    await playerSeats('https://api.example', 5, 'Ann', false, true, f.fetch);
    await playerSeats('https://api.example', 5, 'Ann', true, true, f.fetch);
    await playerSeats('https://api.example', 5, 'Ann', true, false, f.fetch);

    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/players/a%2Fb%20c%3F',
      'https://api.example/v1/runs/5/players/Ann/history?format=3',
      'https://api.example/v1/runs/5/players/Ann/matches?format=0&model=glicko2_daneo_softer&page=2',
      'https://api.example/v1/runs/5/players/Ann/matches?format=0&model=glicko2_daneo_softer&page=2&unrated=true',
      'https://api.example/v1/runs/5/players/Ann/matches?format=0&model=glicko2_daneo_softer&page=2&unrated=true&rated=false',
      'https://api.example/v1/runs/5/players/Ann/rivals?format=4',
      'https://api.example/v1/runs/5/players/Ann/rivals?format=4&unrated=true&rated=false',
      'https://api.example/v1/runs/5/players/Ann/career?format=2&model=glicko2_daneo_softer',
      'https://api.example/v1/runs/5/players/Ann/versus/b%2Fc',
      'https://api.example/v1/runs/5/players/Ann/versus/b%2Fc?unrated=true',
      'https://api.example/v1/runs/5/players/Ann/versus/b%2Fc?unrated=true&rated=false',
      'https://api.example/v1/runs/5/players/Ann/matrix?format=3',
      'https://api.example/v1/runs/5/players/Ann/matrix?format=0&year=2024',
      'https://api.example/v1/runs/5/players/Ann/seats',
      'https://api.example/v1/runs/5/players/Ann/seats?unrated=true',
      'https://api.example/v1/runs/5/players/Ann/seats?unrated=true&rated=false',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });

  it("raise the API's message for an unknown player", async () => {
    const f = fakeFetch(404, '{"error":"no player has this name"}');
    const err = await player('https://api.example', 5, 'zed', f.fetch).catch((e: unknown) => e);
    expect(err).toMatchObject({ status: 404, message: 'no player has this name' });
  });
});

describe('year routes', () => {
  it('ask for the years and one year\'s board without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await years('https://api.example', 5, f.fetch);
    await yearLeaderboard('https://api.example', 5, 2024, 'glicko2_daneo_softer', 3, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/years',
      'https://api.example/v1/runs/5/years/2024/leaderboard?model=glicko2_daneo_softer&format=3',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });
});

describe('analysis routes', () => {
  it('ask for the calibration, distribution and agreement without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await calibration('https://api.example', 5, f.fetch);
    await distribution('https://api.example', 5, 3, f.fetch);
    await agreement('https://api.example', 5, 0, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/analysis/calibration',
      'https://api.example/v1/runs/5/analysis/distribution?format=3',
      'https://api.example/v1/runs/5/analysis/agreement?format=0',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });
});

describe('analysis pages', () => {
  it('ask for the activity and the seat analysis without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await activity('https://api.example', 5, f.fetch);
    await seatAnalysis('https://api.example', 5, 'grandmaster', 2, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/analysis/activity',
      'https://api.example/v1/runs/5/analysis/seats?tier=grandmaster&format=2',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });
});

describe('win chance page', () => {
  it('asks for the players in turn order and the model, without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await winChance('https://api.example', 5, ['Ann B', 'Bob'], 'glicko2_daneo', f.fetch);
    await winChance('https://api.example', 5, ['Cat', 'Ann B', 'Bob'], 'glicko2_daneo_softer', f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/winchance?player=Ann+B&player=Bob&model=glicko2_daneo',
      'https://api.example/v1/runs/5/winchance?player=Cat&player=Ann+B&player=Bob&model=glicko2_daneo_softer',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });

  it("raises the API's message for a run without win chances", async () => {
    const f = fakeFetch(404, '{"error":"this run has no win chances"}');
    await expect(winChance('https://api.example', 5, ['Ann', 'Bob'], 'glicko2_daneo', f.fetch)).rejects.toThrow('this run has no win chances');
  });
});

describe('percentiles page', () => {
  it('asks for the spread with the chosen filters, and the player only when one is named', async () => {
    const f = fakeFetch(200, '{}');
    const q = { model: 'glicko2_std', format: 3, status: 'all', minOpps: 0, title: 'GM', rating: 'rating', binWidth: 25, player: 'ann b' } as const;
    await ratingPercentiles('https://api.example', 5, q, f.fetch);
    await ratingPercentiles('https://api.example', 5, { ...q, model: 'glicko2_daneo', format: 0, status: 'active', minOpps: 30, title: null, rating: 'c_rating', binWidth: 50, player: '' }, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/analysis/percentiles?model=glicko2_std&format=3&status=all&min_opps=0&rating=rating&bin_width=25&title=GM&player=ann+b',
      'https://api.example/v1/runs/5/analysis/percentiles?model=glicko2_daneo&format=0&status=active&min_opps=30&rating=c_rating&bin_width=50',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });
});

describe('tournament pages', () => {
  it('ask for a series without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await tournamentSeries('https://api.example', 5, 'international', f.fetch);
    await hallOfFame('https://api.example', 5, f.fetch);
    await playerAchievements('https://api.example', 5, 'a/b c', f.fetch);
    await communityLeaderboard('https://api.example', 5, 'race26', f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/tournaments/international',
      'https://api.example/v1/runs/5/tournaments',
      'https://api.example/v1/runs/5/players/a%2Fb%20c/achievements',
      'https://api.example/v1/runs/5/community/race26',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });

  it('ask for the catalogue and one tournament without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await catalogue('https://api.example', 5, f.fetch);
    await catalogueTournament('https://api.example', 5, 'slow_burn', f.fetch);
    await catalogueTournament('https://api.example', 5, 'a/b', f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/catalogue',
      'https://api.example/v1/runs/5/catalogue/slow_burn',
      'https://api.example/v1/runs/5/catalogue/a%2Fb',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });

  it('ask for the recent podiums without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await recentPodiums('https://api.example', 5, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual(['https://api.example/v1/runs/5/podiums']);
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });

  it('ask for a page of games with only the filters chosen', async () => {
    const f = fakeFetch(200, '{}');
    await catalogueGames('https://api.example', 5, 'worlds', { page: 1 }, f.fetch);
    await catalogueGames('https://api.example', 5, 'worlds', { season: '2022 (Age A)', stage: 'Stage 1', group: 'Group 3', player: 'Ember_Wolf', coded: true, page: 2, game: 9 }, f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual([
      'https://api.example/v1/runs/5/catalogue/worlds/games?page=1',
      'https://api.example/v1/runs/5/catalogue/worlds/games?page=2&season=2022+%28Age+A%29&stage=Stage+1&group=Group+3&player=Ember_Wolf&coded=true&game=9',
    ]);
    expect(f.calls.every((c) => c.init?.credentials === 'omit')).toBe(true);
  });

  it('ask for a stage’s groups by season and stage without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await stageGroups('https://api.example', 5, 'worlds', '2027', 'Stage 2', f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual(['https://api.example/v1/runs/5/catalogue/worlds/groups?season=2027&stage=Stage+2']);
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });

  it('ask for a season shown as a bracket without credentials', async () => {
    const f = fakeFetch(200, '{}');
    await seasonBracket('https://api.example', 5, 'australian_open', '2022 (Age A)', f.fetch);
    expect(f.calls.map((c) => c.url)).toEqual(['https://api.example/v1/runs/5/catalogue/australian_open/bracket?season=2022+%28Age+A%29']);
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });
});

describe('errorFields', () => {
  it.each([
    ['an error with its request id', { error: 'internal error', request_id: '0123456789abcdef' }, 'internal error', '0123456789abcdef'],
    ['an error alone', { error: 'unknown model' }, 'unknown model', undefined],
    ['not an object', 'Bad Gateway', undefined, undefined],
    ['no body', null, undefined, undefined],
    ['fields that are not strings', { error: 404, request_id: ['x'] }, undefined, undefined],
  ])('%s', (_, body, error, requestId) => {
    expect(errorFields(body)).toEqual({ error, requestId });
  });
});

describe('siteVisits', () => {
  it('reads the visit count without credentials', async () => {
    const f = fakeFetch(200, '{"visits":190,"days":28,"as_of":"2026-10-27T05:00:00Z"}');
    const visits = await siteVisits('https://api.example', f.fetch);

    expect(visits.visits).toBe(190);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/site/visits');
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });
});

describe('assets', () => {
  it('lists the assets bucket without credentials', async () => {
    const stored = 'bolts-0123456789ab.png';
    const f = fakeFetch(200, JSON.stringify([{ key: stored, url: `https://assets.example.test/${stored}`, size: 69, uploaded: '2026-11-21T10:31:58Z' }]));
    const list = await assets('https://api.example', f.fetch);

    expect(list.map((a) => a.key)).toEqual([stored]);
    expect(f.calls[0]?.url).toBe('https://api.example/v1/assets');
    expect(f.calls[0]?.init?.credentials).toBe('omit');
  });
});

describe('titleName', () => {
  it.each([
    ['WC', 'World Champion'],
    ['GM', 'Grandmaster'],
    ['M', 'Master'],
    ['P', 'Platinum'],
    ['G', 'Gold'],
    ['S', 'Silver'],
    ['B', 'Bronze'],
    ['W', 'Wood'],
  ] as const)('names %s as upstream does', (code, name) => {
    expect(titleName(code)).toBe(name);
  });
});

describe('the challenge routes', () => {
  it.each([
    ['highscores, verified only', (f: typeof fetch) => challengeHighscores('https://api.example', true, f), '/v1/challenges'],
    ['highscores, all entries', (f: typeof fetch) => challengeHighscores('https://api.example', false, f), '/v1/challenges?verified=false'],
    ['a board', (f: typeof fetch) => challengeBoard('https://api.example', 'epic1_exp', true, f), '/v1/challenges/epic1_exp'],
    ['the players', (f: typeof fetch) => challengePlayers('https://api.example', false, f), '/v1/challenges/players?verified=false'],
    ['a player, as if verified', (f: typeof fetch) => challengePlayer('https://api.example', 'Ann B', true, true, f), '/v1/challenges/players/Ann%20B?as_if_verified=true'],
    ['every entry', (f: typeof fetch) => challengeEntries('https://api.example', f), '/v1/challenges/entries'],
    ['the weekly winners', (f: typeof fetch) => challengeWeeks('https://api.example', f), '/v1/challenges/weekly'],
    ['a player, all entries', (f: typeof fetch) => challengePlayer('https://api.example', 'Ann', false, false, f), '/v1/challenges/players/Ann?verified=false'],
    ['the Nostradamus editions', (f: typeof fetch) => nostradamusEditions('https://api.example', f), '/v1/nostradamus'],
    ['a Nostradamus game', (f: typeof fetch) => nostradamusGame('https://api.example', 'wc-2031', f), '/v1/nostradamus/wc-2031'],
  ])('asks for %s', async (_name, call, path) => {
    const f = fakeFetch(200, '{}');
    await call(f.fetch);
    expect(f.calls[0]?.url).toBe(`https://api.example${path}`);
  });
});

describe('revalidating', () => {
  it('asks the server again rather than the browser cache, keeping the other options', async () => {
    const calls: RequestInit[] = [];
    const base = (async (_input: RequestInfo | URL, init?: RequestInit) => {
      calls.push(init ?? {});
      return new Response('{}');
    }) as typeof fetch;
    await revalidating(base)('https://api.example/v1/blitz/us_open/2027', { credentials: 'omit' });
    expect(calls).toEqual([{ credentials: 'omit', cache: 'no-cache' }]);
  });
});

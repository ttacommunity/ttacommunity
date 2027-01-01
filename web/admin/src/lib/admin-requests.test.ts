import { describe, expect, it } from 'vitest';
import * as req from './admin-requests';

const RULESET = { name: 'Duels', description: '', podium: 'top_group' as const, rank_by: 'matches' as const, tiebreak_2p: '', tiebreak_3p_plus: '', level_places: 'shared' as const };
const BADGE = { id: 7, label: 'TD', description: 'Runs it', players: ['ann', 'bob'] };
const ENDPOINT = { name: 'Admins', url: 'https://discord.com/api/webhooks/100000000000000001/token', events: ['sign_up' as const], prefix: '[dev]' };

describe('admin requests', () => {
  it.each([
    // Tournaments and groups
    ['a setting', req.setTournament('worlds', { visible: true }), '/api/tournaments/worlds', 'PATCH', { visible: true }],
    ['a new group', req.newGroup({ name: 'Swiss Open', kind: 'series' }), '/api/tournaments', 'POST', { name: 'Swiss Open', kind: 'series' }],
    ['removing a tournament', req.removeTournament('grand_prix'), '/api/tournaments/grand_prix', 'DELETE', undefined],
    ['a season note, trimmed', req.setNote('worlds', '2024', '', ' Replayed '), '/api/tournaments/worlds/seasons/2024', 'PATCH', { note: 'Replayed' }],
    ['a stage note, trimmed, to a season to escape', req.setNote('worlds', '2023 Play/Off', 'Stage 1', ' Best of three '), '/api/tournaments/worlds/seasons/2023%20Play%2FOff', 'PATCH', { stage_notes: { 'Stage 1': 'Best of three' } }],
    ['a season sort date', req.setSortDate('worlds', '2024', '2024-06-01'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { sort_date: '2024-06-01' }],
    ['a season sort date removed', req.setSortDate('worlds', '2023 Play Off', ''), '/api/tournaments/worlds/seasons/2023%20Play%20Off', 'PATCH', { clear_sort_date: true }],
    ['a new season, trimmed', req.addSeason('worlds', ' 2028 '), '/api/tournaments/worlds/seasons', 'POST', { label: '2028' }],
    ['moving a season', req.moveSeason('worlds', '2024', 'worlds_group'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { move_to_tournament: 'worlds_group' }],
    ['moving and renaming a season', req.moveSeason('worlds', '2024', 'worlds_group', '2024 Final'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { move_to_tournament: 'worlds_group', new_season: '2024 Final' }],
    ['a season among the champions', req.setSeasonFlag('worlds', '2024', 'champions', true), '/api/tournaments/worlds/seasons/2024', 'PATCH', { in_champions: true }],
    // Game changes
    ['a game by its code, trimmed and escaped', req.gameByCode(' AB/CD '), '/api/games/AB%2FCD', 'GET', undefined],
    // Blitz tournaments
    ['entrants to add, to an edition to escape', req.addBlitzEntrants('us_open', 'Season 1', [{ name: 'a', discord_name: 'b', zone: 'UTC' }]), '/api/blitz/us_open/Season%201/entrants', 'POST', { entrants: [{ name: 'a', discord_name: 'b', zone: 'UTC' }] }],
    // Admins, badges, titles
    ['an admin', req.setAdmin('100000000000000001', 'Ann', 'organiser'), '/api/admins/100000000000000001', 'PUT', { name: 'Ann', role: 'organiser' }],
    ['a new ruleset, trimmed', req.addRuleset({ ...RULESET, name: ' Duels ' }), '/api/rulesets', 'POST', RULESET],
    ['giving a badge, trimmed, keeping its label and holders', req.giveBadge(BADGE, ' cy '), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['ann', 'bob', 'cy'] }],
    ['giving a badge to someone who holds it', req.giveBadge(BADGE, 'bob'), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['ann', 'bob'] }],
    ['taking a badge', req.takeBadge(BADGE, 'ann'), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['bob'] }],
    ['a title, the name escaped', req.setTitle(' ann b ', 'GM', ' Earned '), '/api/titles/ann%20b', 'PUT', { title: 'GM', reason: 'Earned' }],
    // Rating runs
    ['starting a run', req.startRun(), '/api/runs', 'POST', undefined],
    // Notifications
    ['a new notification endpoint', req.addEndpoint(ENDPOINT), '/api/notification-endpoints', 'POST', { ...ENDPOINT, format: 'discord' }],
    // Movies
    ['the Movies job for every creator', req.startMoviesRun(null), '/api/movies/run', 'POST', {}],
    ['the Movies job for one creator', req.startMoviesRun('UC100000000000000001'), '/api/movies/run', 'POST', { channel: 'UC100000000000000001' }],
    ['removing a creator, to a channel to escape', req.removeMovieChannel('UC1/2'), '/api/movies/channels/UC1%2F2', 'DELETE', undefined],
  ])('sends %s', (_, got, path, method, json) => {
    expect(got).toEqual({ path, init: { method, json } });
  });
});

describe('admin reads', () => {
  it.each([
    ['a tournament', req.adminTournament('worlds'), '/api/tournaments/worlds'],
    ["a season's sign-ups, to a season to escape", req.signUps('us_open', '2027 B'), '/api/tournaments/us_open/seasons/2027%20B/sign-ups'],
    ['a Nostradamus game, to a game to escape', req.nostradamusGame('wc 2031'), '/api/nostradamus/wc%202031'],
    ['every challenge entry', req.challengeEntries('all'), '/api/challenges/entries'],
    ['a view of the challenge entries', req.challengeEntries('flagged'), '/api/challenges/entries?view=flagged'],
    ['everyone, searched, the text escaped', req.searchPeople(req.everyone, 'Ann B&c'), '/api/people?q=Ann%20B%26c'],
    ['an audit page', req.auditPage({ action: '', text: '', from: '', to: '', page: 2 }, 'UTC'), '/api/audit?page=2'],
  ])('asks for %s', (_, got, path) => {
    expect(got).toEqual({ path, init: { method: 'GET' } });
  });

  it('asks for no audit page when its days are the wrong way round', () => {
    expect(req.auditPage({ action: '', text: '', from: '2026-11-20', to: '2026-11-19', page: 1 }, 'UTC')).toBeNull();
  });
});

describe('blitzThreadsPath', () => {
  it("is a round's threads, under an edition to escape", () => {
    expect(req.blitzThreadsPath('us_open', 'Season 1', 101)).toBe('/api/blitz/us_open/Season%201/rounds/101/threads');
  });
});

describe('seasonResultsPath', () => {
  it("is a season's results, under a label to escape", () => {
    expect(req.seasonResultsPath('worlds', '2023 Play/Off')).toBe('/api/tournaments/worlds/seasons/2023%20Play%2FOff/results.csv');
  });
});

describe('uploadImage', () => {
  const file = new File(['x'], '26669.png', { type: 'image/png' });
  it.each([
    ['the name typed, escaped', 'Blitz Bolts #2.png', '/api/images/assets?name=Blitz%20Bolts%20%232.png'],
    ["the file's own name when none is typed", '   ', '/api/images/assets?name=26669.png'],
  ])('sends the file itself to the bucket, named by %s', (_name, typed, path) => {
    expect(req.uploadImage('assets', file, typed)).toEqual({ path, init: { method: 'POST', file } });
  });
});

describe('replayCodes paths', () => {
  it('builds preview and download paths with the query string', () => {
    expect(req.replayCodes('?cards_logged=unlogged&limit=500')).toEqual({
      path: '/api/replay-codes?cards_logged=unlogged&limit=500',
      init: { method: 'GET' },
    });
    expect(req.replayCodesTextPath('?format=2p')).toBe('/api/replay-codes.txt?format=2p');
  });
});

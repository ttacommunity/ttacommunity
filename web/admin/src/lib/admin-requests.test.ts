import { describe, expect, it } from 'vitest';
import * as req from './admin-requests';

const RULESET = { name: 'Duels', description: '', podium: 'top_group' as const, rank_by: 'matches' as const, tiebreak_2p: '', tiebreak_3p_plus: '', level_places: 'shared' as const };
const BADGE = { id: 7, label: 'TD', description: 'Runs it', players: ['ann', 'bob'] };
const NEWS = { title: 'Ratings out', body: '', link: null, audience: 'site' as const, published_at: '2026-12-01T09:00:00.000Z', banner_until: null };
const ENDPOINT = { name: 'Admins', url: 'https://discord.com/api/webhooks/100000000000000001/token', events: ['sign_up' as const], prefix: '[dev]' };

describe('admin requests', () => {
  it.each([
    // Tournaments and groups
    ['a setting', req.setTournament('worlds', { visible: true }), '/api/tournaments/worlds', 'PATCH', { visible: true }],
    ['a move', req.moveInto('cge_42', 'mixed_duel'), '/api/tournaments/cge_42', 'PATCH', { parent: 'mixed_duel' }],
    ['a move out of every group', req.moveInto('cge_42', ''), '/api/tournaments/cge_42', 'PATCH', { parent: '' }],
    ['a new group', req.newGroup({ name: 'Swiss Open', kind: 'series' }), '/api/tournaments', 'POST', { name: 'Swiss Open', kind: 'series' }],
    ['removing a tournament', req.removeTournament('grand_prix'), '/api/tournaments/grand_prix', 'DELETE', undefined],
    ['a group\'s members', req.setMembers('swiss_open', ['cge_1817']), '/api/tournaments/swiss_open', 'PATCH', { members: ['cge_1817'] }],
    ['a season note, trimmed', req.setNote('worlds', '2024', '', ' Replayed '), '/api/tournaments/worlds/seasons/2024', 'PATCH', { note: 'Replayed' }],
    ['a stage note, trimmed, to a season to escape', req.setNote('worlds', '2023 Play/Off', 'Stage 1', ' Best of three '), '/api/tournaments/worlds/seasons/2023%20Play%2FOff', 'PATCH', { stage_notes: { 'Stage 1': 'Best of three' } }],
    ['a season organiser, trimmed', req.setOrganiser('worlds', '2024', ' Ember_Wolf '), '/api/tournaments/worlds/seasons/2024', 'PATCH', { organiser: 'Ember_Wolf' }],
    ['a season sort date', req.setSortDate('worlds', '2024', '2024-06-01'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { sort_date: '2024-06-01' }],
    ['a season ruleset', req.setSeasonRuleset('worlds', '2023 Play Off', 4), '/api/tournaments/worlds/seasons/2023%20Play%20Off', 'PATCH', { ruleset_id: 4 }],
    ['a season sort date removed', req.setSortDate('worlds', '2023 Play Off', ''), '/api/tournaments/worlds/seasons/2023%20Play%20Off', 'PATCH', { clear_sort_date: true }],
    ['a time-out penalty', req.setSeasonPoints('international', '30', 'timeout_penalty', -1), '/api/tournaments/international/seasons/30', 'PATCH', { timeout_penalty: -1 }],
    ['points for a missed round', req.setSeasonPoints('french_open', '2026', 'missed_round_points', 4), '/api/tournaments/french_open/seasons/2026', 'PATCH', { missed_round_points: 4 }],
    ['a podium', req.setPodium('worlds', '2024', { podium: [{ place: 1, name: 'ann' }], note: '' }), '/api/tournaments/worlds/seasons/2024', 'PATCH', { podium: { podium: [{ place: 1, name: 'ann' }], note: '' } }],
    ['clearing a podium', req.clearPodium('worlds', '2023 Play Off'), '/api/tournaments/worlds/seasons/2023%20Play%20Off', 'PATCH', { clear_podium: true }],
    ['a card', req.setCard('worlds', { icon: '🏆', tagline: '', summary: '', subtitle: '', cadence: '' }), '/api/tournaments/worlds', 'PATCH', { card: { icon: '🏆', tagline: '', summary: '', subtitle: '', cadence: '' } }],
    ['regulations', req.setRegulations('worlds', 'Best of three.'), '/api/tournaments/worlds', 'PATCH', { regulations: 'Best of three.' }],
    ['stories', req.setStories('worlds', []), '/api/tournaments/worlds', 'PATCH', { stories: [] }],
    ['a new season, trimmed', req.addSeason('worlds', ' 2028 '), '/api/tournaments/worlds/seasons', 'POST', { label: '2028' }],
    ['removing a season', req.removeSeason('worlds', '2028 B'), '/api/tournaments/worlds/seasons/2028%20B', 'DELETE', undefined],
    ['opening sign-ups with a closing time', req.setSignUps('us_open', '2027', true, { day: '2026-12-01', time: '18:00', zone: 'Australia/Sydney' }, 32), '/api/tournaments/us_open/seasons/2027/sign-ups', 'PUT', { open: true, closes: { day: '2026-12-01', time: '18:00', zone: 'Australia/Sydney' }, limit: 32 }],
    ['closing sign-ups', req.setSignUps('us_open', '2027 B', false, null, null), '/api/tournaments/us_open/seasons/2027%20B/sign-ups', 'PUT', { open: false, closes: null, limit: null }],
    ['taking one off the waiting list', req.removeWaiting('us_open', '2027', 1060), '/api/tournaments/us_open/seasons/2027/waiting-list/1060', 'DELETE', undefined],
    ['swapping one in', req.swapWaiting('us_open', '2027', 1060, 7), '/api/tournaments/us_open/seasons/2027/waiting-list/1060/swap', 'POST', { out: 7 }],
    ['accepting a sign-up', req.acceptSignUp('us_open', '2027', 3), '/api/tournaments/us_open/seasons/2027/sign-ups/3/accept', 'POST', undefined],
    ['removing a sign-up', req.removeSignUp('us_open', '2027', 3), '/api/tournaments/us_open/seasons/2027/sign-ups/3', 'DELETE', undefined],
    ['moving a season', req.moveSeason('worlds', '2024', 'worlds_group'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { move_to_tournament: 'worlds_group' }],
    ['renaming a season in place, trimmed', req.renameSeason('worlds', '1', ' 2022 '), '/api/tournaments/worlds/seasons/1', 'PATCH', { new_season: '2022' }],
    ["a stage's champion, trimmed", req.setStageChampion('ladder', '1', 'Round 1', ' alder440 '), '/api/tournaments/ladder/seasons/1', 'PATCH', { stage_champions: { 'Round 1': 'alder440' } }],
    ['renaming a stage, trimmed', req.renameStage('wimbledon', '2026', 'Stage 1', ' Qualification '), '/api/tournaments/wimbledon/seasons/2026', 'PATCH', { stage_labels: { 'Stage 1': 'Qualification' } }],
    ['naming a season\'s main stage', req.renameStage('wimbledon', '2025', '', 'Round 1'), '/api/tournaments/wimbledon/seasons/2025', 'PATCH', { stage_labels: { '': 'Round 1' } }],
    ['moving and renaming a season', req.moveSeason('worlds', '2024', 'worlds_group', '2024 Final'), '/api/tournaments/worlds/seasons/2024', 'PATCH', { move_to_tournament: 'worlds_group', new_season: '2024 Final' }],
    ['a season\'s rating', req.setSeasonFlag('worlds', '2024', 'rated', false), '/api/tournaments/worlds/seasons/2024', 'PATCH', { rated: false }],
    ['a season among the champions', req.setSeasonFlag('worlds', '2024', 'champions', true), '/api/tournaments/worlds/seasons/2024', 'PATCH', { in_champions: true }],
    ['a season in the community leaderboard', req.setSeasonFlag('worlds', '2024', 'community', false), '/api/tournaments/worlds/seasons/2024', 'PATCH', { in_community: false }],
    ['a season run on this site', req.setSeasonFlag('us_open', '2026', 'here', true), '/api/tournaments/us_open/seasons/2026', 'PATCH', { run_here: true }],
    // Game changes
    ['a game change', req.makeGameChange({ action: 'remove', game: 3, reason: 'Not a tournament game' }), '/api/game-changes', 'POST', { action: 'remove', game: 3, reason: 'Not a tournament game' }],
    ['undoing a game change', req.undoGameChange(7), '/api/game-changes/7', 'DELETE', undefined],
    ['editing a game change', req.editGameChange(7, { action: 'remove', game: 3, reason: 'Played twice' }), '/api/game-changes/7', 'PUT', { action: 'remove', game: 3, reason: 'Played twice' }],
    ['a game by its code, trimmed and escaped', req.gameByCode(' AB/CD '), '/api/games/AB%2FCD', 'GET', undefined],
    ["a season's groups, to escape", req.seasonGroups('intermezzo', '24 B'), '/api/tournaments/intermezzo/seasons/24%20B/groups', 'GET', undefined],
    // Blitz tournaments
    ['entrants to add, to an edition to escape', req.addBlitzEntrants('us_open', 'Season 1', [{ name: 'a', discord_name: 'b', zone: 'UTC' }]), '/api/blitz/us_open/Season%201/entrants', 'POST', { entrants: [{ name: 'a', discord_name: 'b', zone: 'UTC' }] }],
    ['an entrant dropped', req.setBlitzEntrant('us_open', '2026', 7, { status: 'dropped' }), '/api/blitz/us_open/2026/entrants/7', 'PATCH', { status: 'dropped' }],
    ['removing an entrant', req.removeBlitzEntrant('us_open', '2026', 7), '/api/blitz/us_open/2026/entrants/7', 'DELETE', undefined],
    // Images
    ['deleting an image', req.deleteImage('assets', 'bolts-0123456789ab.png'), '/api/images/assets/bolts-0123456789ab.png', 'DELETE', undefined],
    ['an entrant skipping the next round', req.skipBlitzRound('us_open', '2026', 7), '/api/blitz/us_open/2026/entrants/7/skip', 'POST', undefined],
    ['undoing a skip', req.unskipBlitzRound('us_open', '2026', 7), '/api/blitz/us_open/2026/entrants/7/skip', 'DELETE', undefined],
    ['a game of a match', req.recordBlitzGame('us_open', '2026', 101, 1010, 2, { share_code: 'G-2', a: { culture: 50, outcome: 'finished', turn: 1 }, b: { culture: 40, outcome: 'finished', turn: 2 }, finished_on: '2026-10-14', finished_time: '21:30', zone: 'UTC' }), '/api/blitz/us_open/2026/rounds/101/matches/1010/games/2', 'PUT', { share_code: 'G-2', a: { culture: 50, outcome: 'finished', turn: 1 }, b: { culture: 40, outcome: 'finished', turn: 2 }, finished_on: '2026-10-14', finished_time: '21:30', zone: 'UTC' }],
    ['a knockout round offering best of 3', req.setBlitzRoundBestOf('us_open', '2026', 102, 3), '/api/blitz/us_open/2026/rounds/102/best-of', 'PUT', { best_of: 3 }],
    ['a match set to one game', req.setBlitzMatchBestOf('us_open', '2026', 102, 1020, 1), '/api/blitz/us_open/2026/rounds/102/matches/1020/best-of', 'PUT', { best_of: 1 }],
    ["resetting a match's result", req.resetBlitzResult('us_open', '2026', 101, 1010), '/api/blitz/us_open/2026/rounds/101/matches/1010/result', 'DELETE', undefined],
    ["resetting a round's results", req.resetBlitzRound('us_open', '2026', 101), '/api/blitz/us_open/2026/rounds/101/results', 'DELETE', undefined],
    ['resetting an edition', req.resetBlitzEdition('us_open', '2026'), '/api/blitz/us_open/2026/reset', 'POST', undefined],
    ['replacing a knockout player', req.replaceBlitzPlayer('us_open', '2026', 102, 1020, { out: 7, in: 11 }), '/api/blitz/us_open/2026/rounds/102/matches/1020/replacement', 'PUT', { out: 7, in: 11 }],
    ['a blitz format', req.setBlitzFormat('us_open', '2026', { swiss_rounds: 6, knockout_size: 4, third_place: true }), '/api/blitz/us_open/2026', 'PATCH', { swiss_rounds: 6, knockout_size: 4, third_place: true }],
    ["an edition's points", req.setBlitzPoints('us_open', '2026', { win: 3, draw: 1, loss: 0, forfeit_win: 3, forfeit_loss: 0, bye: 3, skip: 0 }), '/api/blitz/us_open/2026/points', 'PUT', { win: 3, draw: 1, loss: 0, forfeit_win: 3, forfeit_loss: 0, bye: 3, skip: 0 }],
    ["FIDE's points again", req.resetBlitzPoints('us_open', '2026'), '/api/blitz/us_open/2026/points', 'DELETE', undefined],
    ["an edition's pairing", req.setBlitzPairing('us_open', '2026', { first: 'dutch', later: 'dutch-timezone', first_order: 'lot', later_order: 'lot' }), '/api/blitz/us_open/2026/pairing', 'PUT', { first: 'dutch', later: 'dutch-timezone', first_order: 'lot', later_order: 'lot' }],
    ['pairing a round', req.pairBlitzRound('us_open', '2026'), '/api/blitz/us_open/2026/rounds', 'POST', undefined],
    ["a round's unpaired players", req.proposeBlitzPairing('us_open', '2026', 101, { keep: [{ a: 7, b: 8 }] }), '/api/blitz/us_open/2026/rounds/101/pairing', 'POST', { keep: [{ a: 7, b: 8 }] }],
    ["a round's matches by hand", req.setBlitzRoundMatches('us_open', '2026', 101, [{ a: 7, b: 8 }, { a: 9 }]), '/api/blitz/us_open/2026/rounds/101/matches', 'PUT', { matches: [{ a: 7, b: 8 }, { a: 9 }] }],
    ['publishing a round', req.publishBlitzRound('us_open', '2026', 101), '/api/blitz/us_open/2026/rounds/101/publish', 'POST', undefined],
    ['deleting a draft round', req.deleteBlitzRound('us_open', '2026', 101), '/api/blitz/us_open/2026/rounds/101', 'DELETE', undefined],
    ["a round's deadline", req.setBlitzRoundDeadline('us_open', '2026', 101, { day: '2026-10-19', time: '12:00', zone: 'UTC' }), '/api/blitz/us_open/2026/rounds/101/deadline', 'PUT', { day: '2026-10-19', time: '12:00', zone: 'UTC' }],
    ['an organiser added', req.addBlitzOrganiser('us_open', '2026', 21), '/api/blitz/us_open/2026/organisers', 'POST', { member: 21 }],
    ['an organiser removed', req.removeBlitzOrganiser('us_open', '2026', 21), '/api/blitz/us_open/2026/organisers/21', 'DELETE', undefined],
    ['a thread text, trimmed', req.setBlitzThreadText('us_open', '2026', { message: ' Hi {players}.\n', no_discord: ' {name}. ' }), '/api/blitz/us_open/2026/thread-text', 'PUT', { message: 'Hi {players}.', no_discord: '{name}.' }],
    ['the default thread text again', req.resetBlitzThreadText('us_open', '2026'), '/api/blitz/us_open/2026/thread-text', 'DELETE', undefined],
    // Admins, badges, titles
    ['an admin', req.setAdmin('100000000000000001', 'Ann', 'organiser'), '/api/admins/100000000000000001', 'PUT', { name: 'Ann', role: 'organiser' }],
    ['removing an admin', req.removeAdmin('100000000000000001'), '/api/admins/100000000000000001', 'DELETE', undefined],
    // Players' sign-ins
    ['unlinking an account', req.unlinkAccount(3), '/api/accounts/3/member', 'DELETE', undefined],
    ['removing an account', req.removeAccount(3), '/api/accounts/3', 'DELETE', undefined],
    ['a new ruleset, trimmed', req.addRuleset({ ...RULESET, name: ' Duels ' }), '/api/rulesets', 'POST', RULESET],
    ['a ruleset, trimmed', req.setRuleset(7, { ...RULESET, description: ' ' }), '/api/rulesets/7', 'PUT', RULESET],
    ['removing a ruleset', req.removeRuleset(7), '/api/rulesets/7', 'DELETE', undefined],
    ['a new badge, trimmed', req.addBadge(' Founder ', ' Was there '), '/api/badges', 'POST', { label: 'Founder', description: 'Was there' }],
    ['a badge, trimmed', req.setBadge(7, ' Founder ', ''), '/api/badges/7', 'PUT', { label: 'Founder', description: '' }],
    ['removing a badge', req.removeBadge(7), '/api/badges/7', 'DELETE', undefined],
    ['giving a badge, trimmed, keeping its label and holders', req.giveBadge(BADGE, ' cy '), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['ann', 'bob', 'cy'] }],
    ['giving a badge to someone who holds it', req.giveBadge(BADGE, 'bob'), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['ann', 'bob'] }],
    ['taking a badge', req.takeBadge(BADGE, 'ann'), '/api/badges/7', 'PUT', { label: 'TD', description: 'Runs it', players: ['bob'] }],
    ['a title, the name escaped', req.setTitle(' ann b ', 'GM', ' Earned '), '/api/titles/ann%20b', 'PUT', { title: 'GM', reason: 'Earned' }],
    ['clearing a title', req.clearTitle('ann'), '/api/titles/ann', 'DELETE', undefined],
    // Rating runs
    ['starting a run', req.startRun(), '/api/runs', 'POST', undefined],
    ['stopping a run', req.stopRun(45), '/api/runs/45/stop', 'POST', undefined],
    ['publishing a run', req.publishRun(12), '/api/runs/12/publish', 'POST', undefined],
    ['protecting a run', req.protectRun(12, true), '/api/runs/12', 'PATCH', { protected: true }],
    ['deleting a run', req.deleteRun(12), '/api/runs/12', 'DELETE', undefined],
    // News
    ['a news item posted', req.addNews(NEWS), '/api/news', 'POST', NEWS],
    ['a news item changed', req.setNews(3, NEWS), '/api/news/3', 'PUT', NEWS],
    ['a news item removed', req.removeNews(3), '/api/news/3', 'DELETE', undefined],
    // Notifications
    ['a new notification endpoint', req.addEndpoint(ENDPOINT), '/api/notification-endpoints', 'POST', { ...ENDPOINT, format: 'discord' }],
    ['a notification endpoint', req.setEndpoint(3, ENDPOINT), '/api/notification-endpoints/3', 'PUT', { ...ENDPOINT, format: 'discord' }],
    ['removing a notification endpoint', req.removeEndpoint(3), '/api/notification-endpoints/3', 'DELETE', undefined],
    ['testing a notification endpoint', req.testEndpoint(3), '/api/notification-endpoints/3/test', 'POST', undefined],
    ['a new Twitch streamer', req.addTwitchFeed('some_streamer'), '/api/twitch-feeds', 'POST', { login: 'some_streamer' }],
    ['pausing a Twitch streamer', req.setTwitchFeed(3, true), '/api/twitch-feeds/3', 'PUT', { paused: true }],
    ['removing a Twitch streamer', req.removeTwitchFeed(3), '/api/twitch-feeds/3', 'DELETE', undefined],
    ['a new RSS feed, trimmed', req.addRSSFeed(' https://news.example.com/feed.xml '), '/api/rss-feeds', 'POST', { url: 'https://news.example.com/feed.xml' }],
    ['pausing an RSS feed', req.setRSSFeed(5, true), '/api/rss-feeds/5', 'PUT', { paused: true }],
    ['removing an RSS feed', req.removeRSSFeed(5), '/api/rss-feeds/5', 'DELETE', undefined],
    ['adding the YouTube Live feed', req.addYouTubeFeed(), '/api/youtube-feeds', 'POST', undefined],
    ['pausing the YouTube Live feed', req.setYouTubeFeed(8, true), '/api/youtube-feeds/8', 'PUT', { paused: true }],
    ['removing the YouTube Live feed', req.removeYouTubeFeed(8), '/api/youtube-feeds/8', 'DELETE', undefined],
    // Nostradamus
    ['a new game', req.addNostradamusGame({ slug: 'wc-2031', name: 'Nostradamus #9', series: 'worlds', tournament: '2031' }), '/api/nostradamus', 'POST', { slug: 'wc-2031', name: 'Nostradamus #9', series: 'worlds', tournament: '2031' }],
    ['a game finished', req.setNostradamusFinished('wc-2031', true), '/api/nostradamus/wc-2031/finished', 'PUT', { finished: true }],
    ['a new round', req.addNostradamusRound('wc-2031', { label: 'S1', name: 'Stage 1', tokens_min: 1, tokens_max: 3, token_points: 10 }), '/api/nostradamus/wc-2031/rounds', 'POST', { label: 'S1', name: 'Stage 1', tokens_min: 1, tokens_max: 3, token_points: 10 }],
    ['a round changed', req.setNostradamusRound('wc-2031', 4, { label: 'S1', name: 'Stage 1', tokens_min: null, tokens_max: null, token_points: 10 }), '/api/nostradamus/wc-2031/rounds/4', 'PUT', { label: 'S1', name: 'Stage 1', tokens_min: null, tokens_max: null, token_points: 10 }],
    ['a round removed', req.removeNostradamusRound('wc-2031', 4), '/api/nostradamus/wc-2031/rounds/4', 'DELETE', undefined],
    ['a new question', req.addNostradamusQuestion('wc-2031', 4, { label: 'Win', prompt: '', kind: 'pick' as const, points: 4, near_points: 0, picks: 1, asks_last: false, choices: [] }), '/api/nostradamus/wc-2031/rounds/4/questions', 'POST', { label: 'Win', prompt: '', kind: 'pick' as const, points: 4, near_points: 0, picks: 1, asks_last: false, choices: [] }],
    ['a question changed', req.setNostradamusQuestion('wc-2031', 7, { label: 'Win', prompt: '', kind: 'pick' as const, points: 4, near_points: 0, picks: 1, asks_last: false, choices: [] }), '/api/nostradamus/wc-2031/questions/7', 'PUT', { label: 'Win', prompt: '', kind: 'pick' as const, points: 4, near_points: 0, picks: 1, asks_last: false, choices: [] }],
    ['a question removed', req.removeNostradamusQuestion('wc-2031', 7), '/api/nostradamus/wc-2031/questions/7', 'DELETE', undefined],
    ['a round published', req.publishNostradamusRound('wc-2031', 4, { day: '2031-06-01', time: '18:00', zone: 'Europe/Berlin' }), '/api/nostradamus/wc-2031/rounds/4/publish', 'POST', { day: '2031-06-01', time: '18:00', zone: 'Europe/Berlin' }],
    ['a round closed', req.closeNostradamusRound('wc-2031', 4), '/api/nostradamus/wc-2031/rounds/4/close', 'POST', undefined],
    ['a round unpublished', req.unpublishNostradamusRound('wc-2031', 4), '/api/nostradamus/wc-2031/rounds/4/unpublish', 'POST', undefined],
    ['a deadline moved', req.setNostradamusDeadline('wc-2031', 4, { day: '2031-06-02', time: '09:30', zone: 'UTC' }), '/api/nostradamus/wc-2031/rounds/4/deadline', 'PUT', { day: '2031-06-02', time: '09:30', zone: 'UTC' }],
    ['an outcome', req.setNostradamusOutcome('wc-2031', 7, ['Ann']), '/api/nostradamus/wc-2031/questions/7/outcome', 'PUT', { outcome: ['Ann'] }],
    ["a bot's answers", req.setNostradamusBotAnswers('wc-2031', 4, 9, [{ question: 7, answer: ['Ann'], tokens: 2 }]), '/api/nostradamus/wc-2031/rounds/4/bots/9/answers', 'PUT', { answers: [{ question: 7, answer: ['Ann'], tokens: 2 }] }],
    ['a new participant, as an entrant', req.addNostradamusParticipant('wc-2031', { member: 12, zone: 'UTC' }), '/api/nostradamus/wc-2031/participants', 'POST', { member: 12, zone: 'UTC' }],
    ['a new bot', req.addNostradamusParticipant('wc-2031', { name: 'Seed', bot_rule: 'seed' }), '/api/nostradamus/wc-2031/participants', 'POST', { name: 'Seed', bot_rule: 'seed' }],
    ['a participant accepted', req.setNostradamusStatus('wc-2031', 8, 'accepted'), '/api/nostradamus/wc-2031/participants/8/status', 'PUT', { status: 'accepted' }],
    ['a participant linked, trimmed', req.linkNostradamusParticipant('wc-2031', 8, ' Ann '), '/api/nostradamus/wc-2031/participants/8/member', 'PUT', { member: 'Ann' }],
    // Challenges
    ['a change to an entry', req.setChallengeEntry(7, { hidden: true }), '/api/challenges/entries/7', 'PATCH', { hidden: true }],
    ["a name's entries moved", req.mergeChallengeNames('Ann B', 'ann_b'), '/api/challenges/names', 'POST', { from: 'Ann B', to: 'ann_b' }],
    ["a sync with CGE's API", req.startSync, '/api/sync', 'POST', undefined],
    // Movies
    ['the Movies job for every creator', req.startMoviesRun(null), '/api/movies/run', 'POST', {}],
    ['the Movies job for one creator', req.startMoviesRun('UC100000000000000001'), '/api/movies/run', 'POST', { channel: 'UC100000000000000001' }],
    ['a new creator', req.addMovieChannel({ channel: '@someone', name: 'Someone', include_all: false }), '/api/movies/channels', 'POST', { channel: '@someone', name: 'Someone', include_all: false }],
    ["a creator's uploads all counted, to a channel to escape", req.setMovieChannelIncludeAll('UC1/2', true), '/api/movies/channels/UC1%2F2', 'PATCH', { include_all: true }],
    ['removing a creator, to a channel to escape', req.removeMovieChannel('UC1/2'), '/api/movies/channels/UC1%2F2', 'DELETE', undefined],
    ['a video shown, to a video to escape', req.setVideoOverride('a b', true), '/api/movies/videos/a%20b', 'PATCH', { override: true }],
    ['a video left to its verdict', req.setVideoOverride('abc', null), '/api/movies/videos/abc', 'PATCH', { override: null }],
  ])('sends %s', (_, got, path, method, json) => {
    expect(got).toEqual({ path, init: { method, json } });
  });
});

describe('admin reads', () => {
  it.each([
    ['a tournament', req.adminTournament('worlds'), '/api/tournaments/worlds'],
    ["a season's sign-ups, to a season to escape", req.signUps('us_open', '2027 B'), '/api/tournaments/us_open/seasons/2027%20B/sign-ups'],
    ['a blitz edition, to an edition to escape', req.blitzEdition('us_open', 'Season 1'), '/api/blitz/us_open/Season%201'],
    ['a Nostradamus game, to a game to escape', req.nostradamusGame('wc 2031'), '/api/nostradamus/wc%202031'],
    ["a round's answers", req.nostradamusAnswers('wc-2031', 4), '/api/nostradamus/wc-2031/rounds/4/answers'],
    ["a run's changes", req.runChanges(12), '/api/runs/12/changes'],
    ["a bucket's images", req.images('assets'), '/api/images/assets'],
    ['every challenge entry', req.challengeEntries('all'), '/api/challenges/entries'],
    ['a view of the challenge entries', req.challengeEntries('flagged'), '/api/challenges/entries?view=flagged'],
    ['everyone, searched, the text escaped', req.searchPeople(req.everyone, 'Ann B&c'), '/api/people?q=Ann%20B%26c'],
    ['an audit page', req.auditPage({ action: '', text: '', from: '', to: '', page: 2 }, 'UTC'), '/api/audit?page=2'],
    ["an edition's candidates, searched", req.searchPeople(req.blitzCandidates('us_open', 'Season 1'), 'an'), '/api/blitz/us_open/Season%201/candidates?q=an'],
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
    ['the name typed, trimmed', '  robot-logo.png ', '/api/images/assets?name=robot-logo.png'],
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

import { describe, expect, it } from 'vitest';
import {
  addPage,
  chosenCreators,
  chosenFilters,
  everyVideo,
  formatMovieDate,
  moviesHref,
  moviesParams,
  moviesView,
  nothingFound,
  filtersChosen,
  waitingLine,
  pulseMatchLine,
  moviesGameHref,
  gameVideosLabel,
  placeChoices,
  videoTagGroups,
  withCreators,
  withKindTags,
  withPlace,
  withPlayer,
  withoutFilters,
  withoutGame,
  withoutPlayer,
  withSearch,
  youtubeEmbedUrl,
  youtubeWatchUrl,
  type MovieCreator,
  type MovieGame,
  type MovieTournament,
  type MoviesView,
  type MovieVideo,
} from './movies';

describe('youtube URLs', () => {
  it('builds watch and nocookie embed URLs', () => {
    expect(youtubeWatchUrl('vid00000001')).toBe('https://www.youtube.com/watch?v=vid00000001');
    expect(youtubeEmbedUrl('vid00000001')).toBe('https://www.youtube-nocookie.com/embed/vid00000001?autoplay=1&rel=0');
  });
});

describe('formatMovieDate', () => {
  it('falls back to the raw string on invalid dates', () => {
    expect(formatMovieDate('not-a-date')).toBe('not-a-date');
  });
});

describe('moviesHref', () => {
  it.each([
    ['Ann', '/movies/?player=Ann'],
    ['Invented Caster', '/movies/?player=Invented+Caster'],
    ['a&b=c', '/movies/?player=a%26b%3Dc'],
  ])('links %s to the Movies page filtered to them', (name, want) => {
    expect(moviesHref(name)).toBe(want);
  });
});

const creators: MovieCreator[] = [
  { channel_id: 'UC1', name: 'Ann Casts', player: 'Ann', videos: 3 },
  { channel_id: 'UC2', name: 'Ann Again', player: 'Ann', videos: 4 },
  { channel_id: 'UC3', name: 'Bob Plays', player: 'Bob', videos: 5 },
  { channel_id: 'UC4', name: 'No Player', player: null, videos: 0 },
];

const start: MoviesView = { creators: [], player: '', search: '', sort: 'newest', page: 1, tags: [], tournament: '', season: '', stage: '', players: [], game: null, pulseMatch: null };

describe('moviesView', () => {
  it.each<[string, string, MoviesView]>([
    ['nothing chosen', '', start],
    ['a player', '?player=Ann', { ...start, player: 'Ann' }],
    ['several creators', '?creator=UC1&creator=UC3', { ...start, creators: ['UC1', 'UC3'] }],
    ['a sort and a page', '?sort=title&page=3', { ...start, sort: 'title', page: 3 }],
    ['a search', '?q=us+open', { ...start, search: 'us open' }],
    ['an unknown sort', '?sort=views', start],
    ['a page that is not a number', '?page=two', start],
    ['page zero', '?page=0', start],
    ['a fractional page', '?page=1.5', start],
    ['tags, each once', '?tag=commentary&tag=3p&tag=commentary', { ...start, tags: ['commentary', '3p'] }],
    ['a tag not on the list', '?tag=invented', start],
    ['a tournament, season and stage', '?tournament=worlds&season=2024&stage=Stage+4', { ...start, tournament: 'worlds', season: '2024', stage: 'Stage 4' }],
    ['a season without a tournament', '?season=2024', start],
    ['a stage without a season', '?tournament=worlds&stage=Stage+4', { ...start, tournament: 'worlds' }],
    ['players, trimmed and each once', '?players=+Ann+&players=ann&players=Bob', { ...start, players: ['Ann', 'Bob'] }],
    ['at most four players', '?players=a&players=b&players=c&players=d&players=e', { ...start, players: ['a', 'b', 'c', 'd'] }],
    ['a game', '?game=41', { ...start, game: 41 }],
    ['a game that is not a number', '?game=x', start],
    ['a Pulse match', '?pulse_match=7', { ...start, pulseMatch: 7 }],
    ['a game before a Pulse match', '?game=41&pulse_match=7', { ...start, game: 41 }],
  ])('reads %s', (_name, search, want) => {
    expect(moviesView(search)).toEqual(want);
  });
});

describe('moviesParams', () => {
  it.each<[string, MoviesView, string]>([
    ['nothing for the first view', start, ''],
    ['a player', { ...start, player: 'Ann' }, 'player=Ann'],
    ['each creator', { ...start, creators: ['UC1', 'UC3'] }, 'creator=UC1&creator=UC3'],
    ['a sort and a page', { ...start, sort: 'oldest', page: 2 }, 'sort=oldest&page=2'],
    ['a search', { ...start, search: 'us open' }, 'q=us+open'],
    ['tags, a place, players and a game', { ...start, tags: ['commentary'], tournament: 'worlds', season: '2024', players: ['Ann'], game: 41 },
      'tag=commentary&tournament=worlds&season=2024&players=Ann&game=41'],
  ])('writes %s', (_name, view, want) => {
    expect(moviesParams(view).toString()).toBe(want);
  });

  it('reads back what it writes', () => {
    const view: MoviesView = { ...start, creators: ['UC2'], search: 'final', sort: 'creator', page: 4, tags: ['commentary', '3p'], tournament: 'worlds', season: '2024', stage: 'Stage 4', players: ['Ann', 'Bob'], game: 41 };
    expect(moviesView(`?${moviesParams(view)}`)).toEqual(view);
  });
});

describe('chosenCreators', () => {
  it.each<[string, MoviesView, string[]]>([
    ['none for every creator', start, []],
    ['the creators named', { ...start, creators: ['UC3'] }, ['UC3']],
    ["a player's channels", { ...start, player: 'Ann' }, ['UC1', 'UC2']],
    ['a player in any case', { ...start, player: 'bOB' }, ['UC3']],
  ])('chooses %s', (_name, view, want) => {
    expect([...chosenCreators(view, creators)]).toEqual(want);
  });
});

describe('withCreators', () => {
  it.each<[string, MoviesView, string[], MoviesView]>([
    ['chooses the creators given', start, ['UC3'], { ...start, creators: ['UC3'] }],
    ['none for every creator', { ...start, creators: ['UC1'] }, [], start],
    ["replaces a player's choice", { ...start, player: 'Ann' }, ['UC1', 'UC3'], { ...start, creators: ['UC1', 'UC3'] }],
    ['goes back to the first page, keeping the search and sort', { ...start, search: 'final', sort: 'title', page: 5 }, ['UC1'], { ...start, search: 'final', sort: 'title', creators: ['UC1'] }],
  ])('%s', (_name, view, chosen, want) => {
    expect(withCreators(view, new Set(chosen))).toEqual(want);
  });
});

describe('withSearch', () => {
  it.each<[string, MoviesView, string, MoviesView]>([
    ['searches the words typed, trimmed', start, '  us open ', { ...start, search: 'us open' }],
    ['goes back to the first page', { ...start, page: 3 }, 'final', { ...start, search: 'final' }],
    ['keeps the creators and sort', { ...start, creators: ['UC1'], sort: 'title' }, 'final', { ...start, creators: ['UC1'], sort: 'title', search: 'final' }],
    ['clears the search when nothing is typed', { ...start, search: 'final' }, ' ', start],
  ])('%s', (_name, view, typed, want) => {
    expect(withSearch(view, typed)).toEqual(want);
  });
});

describe('nothingFound', () => {
  it.each<[string, MoviesView, string]>([
    ['every creator', start, 'No videos yet.'],
    ['chosen creators', { ...start, creators: ['UC1'] }, 'No videos from the chosen creators yet.'],
    ['a search', { ...start, search: 'final' }, 'No video titles hold “final”.'],
    ['a search among chosen creators', { ...start, search: 'final', creators: ['UC1'] }, 'No video titles from the chosen creators hold “final”.'],
    ['filters', { ...start, tags: ['commentary'] }, 'No videos match the chosen filters.'],
    ['a search with filters', { ...start, search: 'final', players: ['Ann'] }, 'No video titles that match the chosen filters hold “final”.'],
  ])('says so for %s', (_name, view, want) => {
    expect(nothingFound(view)).toBe(want);
  });
});

describe('everyVideo', () => {
  it('adds up every creator', () => {
    expect(everyVideo(creators)).toBe(12);
  });
});

describe('addPage', () => {
  const v = (id: string) => ({ video_id: id }) as MovieVideo;
  it.each<[string, string[], string[], string[]]>([
    ['appends the next page', ['a', 'b'], ['c', 'd'], ['a', 'b', 'c', 'd']],
    ['leaves out a video already shown, as when a new one moves the pages along', ['a', 'b'], ['b', 'c'], ['a', 'b', 'c']],
  ])('%s', (_name, shown, next, want) => {
    expect(addPage(shown.map(v), next.map(v)).map((x) => x.video_id)).toEqual(want);
  });
});

describe('withKindTags', () => {
  it.each<[string, MoviesView, number, string[], string[]]>([
    ['chooses tags of one kind', start, 0, ['commentary'], ['commentary']],
    ['keeps the other kinds', { ...start, tags: ['commentary', '3p'] }, 2, ['4p'], ['commentary', '4p']],
    ['none of a kind for all of it', { ...start, tags: ['commentary', '3p'] }, 0, [], ['3p']],
  ])('%s', (_name, view, kind, chosen, want) => {
    const next = withKindTags({ ...view, page: 3 }, videoTagGroups[kind].tags, new Set(chosen));
    expect(next.tags).toEqual(want);
    expect(next.page).toBe(1);
  });
});

describe('withPlace', () => {
  const placed: MoviesView = { ...start, tournament: 'worlds', season: '2024', stage: 'Stage 4', page: 3 };
  it.each<[string, Partial<Pick<MoviesView, 'tournament' | 'season' | 'stage'>>, [string, string, string]]>([
    ['a new tournament clears its season and stage', { tournament: 'intermezzo' }, ['intermezzo', '', '']],
    ['a new season clears its stage', { season: '2023' }, ['worlds', '2023', '']],
    ['a stage keeps the season', { stage: 'Stage 5' }, ['worlds', '2024', 'Stage 5']],
    ['every tournament clears all', { tournament: '' }, ['', '', '']],
  ])('%s', (_name, change, want) => {
    const next = withPlace(placed, change);
    expect([next.tournament, next.season, next.stage]).toEqual(want);
    expect(next.page).toBe(1);
  });
});

describe('withPlayer and withoutPlayer', () => {
  it.each<[string, string[], string, string[]]>([
    ['adds a player, trimmed', ['Ann'], ' Bob ', ['Ann', 'Bob']],
    ['a player already chosen, in any case, once', ['Ann'], 'ANN', ['Ann']],
    ['nothing typed, nothing added', ['Ann'], ' ', ['Ann']],
    ['no fifth player', ['a', 'b', 'c', 'd'], 'e', ['a', 'b', 'c', 'd']],
  ])('%s', (_name, players, name, want) => {
    expect(withPlayer({ ...start, players }, name).players).toEqual(want);
  });

  it('removes a player', () => {
    expect(withoutPlayer({ ...start, players: ['Ann', 'Bob'], page: 2 }, 'Ann')).toEqual({ ...start, players: ['Bob'] });
  });
});

describe('withoutGame', () => {
  it('shows every Pulse match again, from the first page', () => {
    expect(withoutGame({ ...start, pulseMatch: 7, page: 2 })).toEqual(start);
  });

  it('shows every game again, from the first page', () => {
    expect(withoutGame({ ...start, game: 41, page: 2 })).toEqual(start);
  });
});

describe('filtersChosen', () => {
  it.each<[string, MoviesView, number]>([
    ['none', { ...start, search: 'final', sort: 'title' }, 0],
    ['creators', { ...start, creators: ['UC1'] }, 1],
    ['each kind of filter once', { ...start, player: 'Ann', tags: ['commentary', '3p'], tournament: 'worlds', season: '2024', players: ['a', 'b'], game: 41 }, 5],
  ])('counts %s', (_name, view, want) => {
    expect(filtersChosen(view)).toBe(want);
  });
});

const tournaments: MovieTournament[] = [
  { tournament: 'intermezzo', name: 'Intermezzo', season: '24', stage: '', videos: 2 },
  { tournament: 'worlds', name: 'World Championship', season: '2023', stage: 'Stage 5', videos: 1 },
  { tournament: 'worlds', name: 'World Championship', season: '2024', stage: 'Stage 4', videos: 3 },
  { tournament: 'worlds', name: 'World Championship', season: '2024', stage: 'Stage 5', videos: 4 },
];

describe('placeChoices', () => {
  it('offers each tournament once, with all its videos', () => {
    expect(placeChoices(tournaments, start).tournaments).toEqual([
      { value: 'intermezzo', label: 'Intermezzo', videos: 2 },
      { value: 'worlds', label: 'World Championship', videos: 8 },
    ]);
  });

  it("offers the chosen tournament's seasons, newest first, and the chosen season's stages", () => {
    const got = placeChoices(tournaments, { ...start, tournament: 'worlds', season: '2024' });
    expect(got.seasons).toEqual([
      { value: '2024', label: '2024', videos: 7 },
      { value: '2023', label: '2023', videos: 1 },
    ]);
    expect(got.stages).toEqual([
      { value: 'Stage 4', label: 'Stage 4', videos: 3 },
      { value: 'Stage 5', label: 'Stage 5', videos: 4 },
    ]);
  });

  it('offers no seasons or stages before a choice, and no stage for a season without any', () => {
    expect(placeChoices(tournaments, start).seasons).toEqual([]);
    expect(placeChoices(tournaments, { ...start, tournament: 'intermezzo', season: '24' }).stages).toEqual([]);
  });
});

describe('gameVideosLabel', () => {
  it.each([
    [1, 'Video'],
    [3, '3 videos'],
    [1200, '1,200 videos'],
  ])('names %i videos of a game', (n, want) => {
    expect(gameVideosLabel(n)).toBe(want);
  });
});

describe('moviesGameHref', () => {
  it("links to the Movies page showing one game's videos", () => {
    expect(moviesGameHref({ game: 41 })).toBe('/movies/?game=41');
  });

  it("links to the Movies page showing one Pulse match's videos", () => {
    expect(moviesGameHref({ pulseMatch: 7 })).toBe('/movies/?pulse_match=7');
  });
});

describe('withoutFilters', () => {
  it('clears every filter, keeping the search and sort, from the first page', () => {
    const view: MoviesView = { ...start, creators: ['UC1'], player: 'Ann', search: 'final', sort: 'title', page: 3, tags: ['commentary'], tournament: 'worlds', season: '2024', stage: 'Stage 4', players: ['Bob'], game: 41 };
    expect(withoutFilters(view)).toEqual({ ...start, search: 'final', sort: 'title' });
  });
});

describe('waitingLine', () => {
  it.each<[string, string[], string]>([
    ['its players', ['Ann', 'Bob'], 'Players: Ann, Bob'],
    ['nothing known', [], ''],
  ])("names the players of a game we don't hold yet: %s", (_name, players, want) => {
    expect(waitingLine(players)).toBe(want);
  });
});

describe('chosenFilters', () => {
  const game: MovieGame = { match_id: 41, tournament: 'worlds', tournament_name: 'World Championship', season: '2024', stage: 'Stage 4', group: 'Lower 12', game: 3, name: 'World Championship 2024 · Stage 4 · Lower 12 · game 3', players: ['Ann', 'Bob'] };
  const all: MoviesView = { ...start, search: 'final', creators: ['UC3'], tags: ['commentary', '3p'], tournament: 'worlds', season: '2024', stage: 'Stage 4', players: ['Ann'], game: 41 };

  it("names each choice, in the drawer's order", () => {
    expect(chosenFilters(all, creators, tournaments, game).map((c) => c.label)).toEqual([
      '🏷️ commentary',
      '🏷️ 3p',
      '🏆 World Championship',
      '📅 2024',
      '🎯 Stage 4',
      '👤 Ann',
      '🎬 Bob Plays',
      '🎲 World Championship 2024 · Stage 4 · Lower 12 · game 3',
    ]);
  });

  it.each<[string, Partial<MoviesView>]>([
    ['🏷️ commentary', { tags: ['3p'] }],
    ['🏆 World Championship', { tournament: '', season: '', stage: '' }],
    ['📅 2024', { season: '', stage: '' }],
    ['🎯 Stage 4', { stage: '' }],
    ['👤 Ann', { players: [] }],
    ['🎬 Bob Plays', { creators: [], player: '' }],
    ['🎲 World Championship 2024 · Stage 4 · Lower 12 · game 3', { game: null }],
  ])('removing %s drops only it, back on the first page', (label, change) => {
    const chip = chosenFilters({ ...all, page: 3 }, creators, tournaments, game).find((c) => c.label === label);
    expect(chip?.next).toEqual({ ...all, ...change, page: 1 });
  });

  it("names a player's channels, and a tournament or game not among those shown by its id", () => {
    const got = chosenFilters({ ...start, player: 'Ann', tournament: 'gone', game: 7 }, creators, tournaments, null).map((c) => c.label);
    expect(got).toEqual(['🏆 gone', '🎬 Ann Casts', '🎬 Ann Again', '🎲 game 7']);
  });

  it('has no chip when nothing is chosen, the search and sort included', () => {
    expect(chosenFilters({ ...start, search: 'final', sort: 'title' }, creators, tournaments, null)).toEqual([]);
  });
});

describe('a Pulse match filter', () => {
  const view: MoviesView = { ...start, pulseMatch: 7 };
  it.each([
    ['named by its season and players', { season_name: 'Winter Season', players: ['Eve', 'Dan'] }, '🎲 TTA Pulse · Winter Season · Eve, Dan'],
    ['not among those shown', null, '🎲 game 7'],
  ])('is a chip, %s, that removes it', (_name, match, want) => {
    const [chip] = chosenFilters(view, [], [], null, match);
    expect([chip?.label, chip?.next]).toEqual([want, start]);
  });

  it('counts as a filter, in what an empty page says too', () => {
    expect(filtersChosen(view)).toBe(1);
    expect(nothingFound(view)).toBe(nothingFound({ ...start, game: 41 }));
  });
});

describe('pulseMatchLine', () => {
  it('names the Pulse season and the players in their seats', () => {
    expect(pulseMatchLine({ season_name: 'Winter Season', players: ['Eve', 'Dan'] })).toBe('TTA Pulse · Winter Season · Eve, Dan');
  });
});

/** The public Movies page: YouTube thumbnail cards a page at a time, loading the next as you reach the bottom; a title search, a sort, filters in an options drawer, each video's game and tags, and a nocookie player in a sheet. */
import { useCallback, useEffect, useRef, useState } from 'react';
import { browserStorage } from '@ttac/shared/storage';
import { count } from '@ttac/shared/numbers';
import { seemsSignedIn } from '../lib/account';
import {
  addPage,
  filtersChosen,
  formatMovieDate,
  gameLine,
  movieSorts,
  moviesParams,
  moviesView,
  nothingFound,
  withoutFilters,
  chosenFilters,
  withSearch,
  youtubeEmbedUrl,
  youtubeWatchUrl,
  type MovieCreator,
  type MovieTournament,
  type MoviesFeed,
  type MoviesView,
  type MovieVideo,
  waitingLine,
} from '../lib/movies';
import { tournamentGameHref } from '../lib/catalogue-view';
import './MoviesPage.css';
import PageHeader from '@ttac/shared/PageHeader';
import Segmented from '@ttac/shared/Segmented';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import CopyCode from '@ttac/shared/CopyCode';
import Chip from '@ttac/shared/Chip';
import Message from './Message';
import MoviesOptionsDrawer from './MoviesOptionsDrawer';
import { OptionsToggle } from './SideDrawer';
import Tile, { TileLink } from './Tile';
import TitleSearch from './TitleSearch';
import ViewBar from './ViewBar';

type ListState =
  | { kind: 'loading' }
  | { kind: 'error'; message: string }
  | { kind: 'ready'; creators: MovieCreator[]; tournaments: MovieTournament[]; pages: number; total: number; videos: MovieVideo[]; first: number; last: number; more: 'idle' | 'loading' | 'error' };

function MoviesHero() {
  return <PageHeader title="Movies" subtitle="Through the Ages videos from community creators." />;
}

/** address is the page's own address for a view. */
function address(view: MoviesView): string {
  const q = moviesParams(view).toString();
  return q === '' ? window.location.pathname : `?${q}`;
}

/** getMovies fetches one page of the feed for a view. */
async function getMovies(apiUrl: string, view: MoviesView): Promise<MoviesFeed> {
  const q = moviesParams(view).toString();
  const r = await fetch(`${apiUrl}/v1/movies${q === '' ? '' : `?${q}`}`);
  if (r.status === 404) throw new Error('Nothing to show: no such creator, tournament, game or player.');
  if (!r.ok) throw new Error(`Failed to load videos (${r.status})`);
  return (await r.json()) as MoviesFeed;
}

export default function MoviesPage({ apiUrl }: { apiUrl: string }) {
  const [view, setView] = useState<MoviesView>(() => moviesView(window.location.search));
  const [list, setList] = useState<ListState>({ kind: 'loading' });
  const [active, setActive] = useState<{ video: MovieVideo; opener: HTMLElement } | null>(null);
  const [optionsOpen, setOptionsOpen] = useState(false);
  const request = useRef(0);
  const bottom = useRef<HTMLAnchorElement>(null);

  useEffect(() => {
    const id = ++request.current;
    setList({ kind: 'loading' });
    getMovies(apiUrl, view)
      .then((feed) => {
        if (id !== request.current) return;
        setList({ kind: 'ready', creators: feed.creators, tournaments: feed.tournaments, pages: feed.pages, total: feed.total, videos: feed.videos, first: feed.page, last: feed.page, more: 'idle' });
      })
      .catch((err: unknown) => {
        if (id === request.current) setList({ kind: 'error', message: err instanceof Error ? err.message : 'Could not load videos' });
      });
  }, [apiUrl, view]);

  useEffect(() => {
    if (!seemsSignedIn(browserStorage())) return;
    fetch(`${apiUrl}/v1/me/movies/seen`, { method: 'POST', credentials: 'include' })
      .then((r) => {
        if (r.ok) window.dispatchEvent(new Event('ttac:movies-seen'));
      })
      .catch(() => undefined);
  }, [apiUrl]);

  const show = (next: MoviesView) => {
    window.history.replaceState(null, '', address(next));
    setView(next);
  };

  const loadMore = useCallback(() => {
    if (list.kind !== 'ready' || list.more === 'loading' || list.last >= list.pages) return;
    const id = request.current;
    const next = { ...view, page: list.last + 1 };
    setList({ ...list, more: 'loading' });
    getMovies(apiUrl, next)
      .then((feed) => {
        if (id !== request.current) return;
        setList((l) => (l.kind === 'ready' ? { ...l, creators: feed.creators, pages: feed.pages, total: feed.total, videos: addPage(l.videos, feed.videos), last: feed.page, more: 'idle' } : l));
        window.history.replaceState(null, '', address({ ...view, page: feed.page }));
      })
      .catch(() => {
        if (id === request.current) setList((l) => (l.kind === 'ready' ? { ...l, more: 'error' } : l));
      });
  }, [apiUrl, view, list]);

  useEffect(() => {
    const el = bottom.current;
    if (el === null || list.kind !== 'ready' || list.more !== 'idle') return;
    const seen = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) loadMore();
    }, { rootMargin: '600px 0px' });
    seen.observe(el);
    return () => seen.disconnect();
  }, [loadMore, list]);

  if (list.kind === 'loading') {
    return (
      <div className="movies-page">
        <MoviesHero />
        <Message role="status">Loading videos…</Message>
      </div>
    );
  }
  if (list.kind === 'error') {
    return (
      <div className="movies-page">
        <MoviesHero />
        <Message role="alert">{list.message}</Message>
      </div>
    );
  }

  const { creators, videos } = list;
  const shownGame = view.game === null ? null : (videos.find((v) => v.game?.match_id === view.game)?.game ?? null);
  const chosen = chosenFilters(view, creators, list.tournaments, shownGame);

  return (
    <div className="movies-page">
      <MoviesHero />

      <ViewBar
        actions={
          <OptionsToggle title="Filter the videos" active={filtersChosen(view) > 0} open={optionsOpen} onClick={() => setOptionsOpen(!optionsOpen)} />
        }
        chosen={
          chosen.length === 0 ? undefined : (
            <>
              {chosen.map((c) => (
                <Chip key={c.key} removeLabel={c.removeLabel} onRemove={() => show(c.next)}>
                  {c.label}
                </Chip>
              ))}
              <button type="button" className="btn-quiet btn-compact" onClick={() => show(withoutFilters(view))}>
                Clear filters
              </button>
            </>
          )
        }
      >
        <TitleSearch label="Search video titles and game codes" value={view.search} onSearch={(text) => show(withSearch(view, text))} help={<MoviesSearchHelp />} />
        <Segmented label="Sort videos" prefix={<span className="view-bar-label">Sort:</span>} options={[...movieSorts]} value={view.sort} onChange={(sort) => show({ ...view, sort, page: 1 })} />
      </ViewBar>
      {optionsOpen && (
        <MoviesOptionsDrawer
          apiUrl={apiUrl}
          view={view}
          creators={creators}
          tournaments={list.tournaments}
          total={list.total}
          show={show}
          onReset={() => show(withoutFilters(view))}
          onClose={() => setOptionsOpen(false)}
        />
      )}


      {list.first > 1 && (
        <p className="movies-earlier">
          <a href={address({ ...view, page: list.first - 1 })}>‹ Page {count(list.first - 1)}</a>
        </p>
      )}

      {videos.length === 0 ? (
        <Message>{nothingFound(view)}</Message>
      ) : (
        <div className="movies-grid">
          {videos.map((v) => (
            <Tile
              key={v.video_id}
              playable
              picture={
                <div className="movie-thumb">
                  <img src={v.thumbnail_url} alt="" loading="lazy" width="480" height="360" className="movie-thumb-img" />
                </div>
              }
            >
              <div className="movie-card-body">
                <h2 className="movie-title">
                  <TileLink onClick={(opener) => setActive({ video: v, opener })} label={`Play ${v.title} by ${v.creator_name}`}>
                    {v.title}
                  </TileLink>
                </h2>
                <div className="movie-meta">
                  <span className="movie-creator">
                    {v.creator_player ? (
                      <a href={`/ratings/player/?name=${encodeURIComponent(v.creator_player)}`}>
                        {v.creator_name}
                      </a>
                    ) : (
                      v.creator_name
                    )}
                  </span>
                  <time dateTime={v.published_at} className="movie-date">
                    {formatMovieDate(v.published_at)}
                  </time>
                </div>
                {v.game !== null ? (
                  <p className="movie-game">
                    <a href={tournamentGameHref(v.game)}>{gameLine(v.game)}</a>
                  </p>
                ) : v.players.length > 0 && <p className="movie-game">{waitingLine(v.players)}</p>}
                {v.share_code !== null && <CopyCode code={v.share_code} what="share code" />}
                {v.tags.length > 0 && (
                  <p className="movie-tags">
                    {v.tags.map((t) => (
                      <span key={t} className="tag">
                        {t}
                      </span>
                    ))}
                  </p>
                )}
              </div>
            </Tile>
          ))}
        </div>
      )}

      <p className="movies-more" role="status">
        {list.total > 0 && `Showing ${count(videos.length)} of ${count(list.total)} videos`}
        {list.more === 'loading' && ' · Loading more…'}
      </p>
      {list.last < list.pages && (
        <p className="movies-more">
          <a
            ref={bottom}
            className="btn-quiet"
            href={address({ ...view, page: list.last + 1 })}
            onClick={(e) => {
              e.preventDefault();
              loadMore();
            }}
          >
            {list.more === 'error' ? 'Could not load more videos: try again' : 'More videos'}
          </a>
        </p>
      )}

      {active !== null && <MoviePlayer video={active.video} opener={active.opener} onClose={() => setActive(null)} />}
    </div>
  );
}

/** MoviePlayer plays one video in a wide sheet: its creator and date, the video, and a link to watch it on YouTube. */
function MoviePlayer({ video, opener, onClose }: { video: MovieVideo; opener: HTMLElement; onClose: () => void }) {
  const box = useRef<HTMLDialogElement>(null);
  return (
    <Sheet dialog={box} id="movie-player" title={video.title} opener={opener} onClose={onClose} holds="video">
      <div className="sheet-body">
        <p className="movie-player-meta">
          {video.creator_name} · {formatMovieDate(video.published_at)}
        </p>
        <div className="movie-player-frame">
          <iframe
            src={youtubeEmbedUrl(video.video_id)}
            title={video.title}
            allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
            allowFullScreen
          />
        </div>
        <p className="movie-player-link">
          <a href={youtubeWatchUrl(video.video_id)} target="_blank" rel="noopener noreferrer">
            Watch on YouTube
          </a>
        </p>
      </div>
    </Sheet>
  );
}

/** MoviesSearchHelp says what the Movies search finds, with examples. */
function MoviesSearchHelp() {
  return (
    <>
      <p className="sheet-intro">
        The search finds videos whose title holds every word you type, in any order and any case. A word can also be a game&apos;s share code, which
        finds the video of that game. Options narrow it further, by tag, tournament, player or creator.
      </p>
      <SheetSection title="Examples">
        <p>
          <code>us open round 6</code>: titles holding all four words
        </p>
        <p>
          <code>BAKODEMIRA</code>: the video of the game with that code
        </p>
        <p>
          <code>final cast</code>: titles holding both words
        </p>
      </SheetSection>
    </>
  );
}

/** The leaderboard for the current run, with upstream's options, filters, search, sort and paging. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import Chip from '@ttac/shared/Chip';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  currentRun,
  history,
  leaderboard,
  yearLeaderboard,
  years as fetchYears,
  type Leaderboard as Board,
  type YearEntry,
  type YearLeaderboard,
} from '@ttac/shared/ratings';
import PageHeader from '@ttac/shared/PageHeader';
import { count } from '@ttac/shared/numbers';
import FindMe, { useMyPlayer, useOwnRow, type RowRef } from './FindMe';
import PlayerSearch from './PlayerSearch';
import Panel from './Panel';
import Panels from './Panels';
import Tex from './Tex';
import OptionsDrawer, { type LinkTo } from './OptionsDrawer';
import { OptionsToggle, narrow } from './SideDrawer';
import ViewBar, { FormatPick } from './ViewBar';
import YearBanner from './YearBanner';
import { ExtraBadges, Flag, TitleBadge, VideosLink } from './PlayerMarks';
import * as show from '../lib/leaderboard-display';
import {
  inactiveCutoff,
  csvUrl,
  rankChange,
  rankNow,
  chosenFilters,
  hasFilters,
  hasOptions,
  modelOf,
  nextSort,
  sortWay,
  page,
  boardOfYear,
  excludePlayer,
  findPlayer,
  parseView,
  rankPool,
  search,
  hiddenMatches,
  hiddenNote,
  viewAtPage,
  sortRows,
  titleOptions,
  viewParams,
  withoutFilters,
  shownChanges,
  yearRows,
  type Delta,
  type DeltaWindow,
  type RankedRow,
  type RatingDecimals,
  type SortKey,
  type View,
  boardRows,
  listLine,
  ratingNote,
} from '../lib/leaderboard-view';
import { SortLink } from '@ttac/shared/SortHeader';
import { ColumnNote, useTip } from '@ttac/shared/Tip';
import { viewerZone } from '@ttac/shared/time';
import { remember } from '../lib/remembered';
import { saveDisplayPreferences, seemsSignedIn, sharedMe } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import './Leaderboard.css';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import Waiting from './Waiting';
import Pager from './Pager';
import { useLoad } from './useLoad';
import { followsLink, type Link } from '../lib/navigate';
import { readAddress, useAddressView, type Address } from './useAddressView';

type Shown = { board: Board; year: YearLeaderboard | null; lastGame: string | null };

const OPTIONS_OPEN = 'ttac.leaderboard.options';

const ADDRESS: Address<View> = { parse: parseView, params: (v) => viewParams(v, true), remembers: (v) => v };

/** Shows the chosen leaderboard. Every choice is part of the address, so a view can be shared. */
export default function Leaderboard({ apiUrl }: { apiUrl: string }) {
  const { view, go, replace, linkTo } = useAddressView(ADDRESS);
  const [optionsOpen, setOptionsOpen] = useState(false);
  const model = modelOf(view);

  useEffect(() => {
    const initial = readAddress(ADDRESS);
    remember(browserStorage(), initial);
    if (!narrow()) setOptionsOpen(browserStorage()?.getItem(OPTIONS_OPEN) === 'true');
    if (!seemsSignedIn(browserStorage())) return;
    let alive = true;
    const params = new URLSearchParams(window.location.search);
    sharedMe(apiUrl)
      .then((me) => {
        if (!alive || me === null) return;
        const savedDelta = me.rating_delta === 'last_update' && !initial.live ? 'none' : me.rating_delta;
        const savedDecimals: RatingDecimals = me.rating_decimals === 1 ? 1 : 0;
        const nextDelta = params.has('delta') ? initial.delta : savedDelta;
        const nextDecimals = params.has('decimals') ? initial.decimals : savedDecimals;
        if (nextDelta !== initial.delta || nextDecimals !== initial.decimals) {
          const next = { ...initial, delta: nextDelta, decimals: nextDecimals };
          remember(browserStorage(), next);
          replace(next);
        }
      })
      .catch(() => {
        // Leave local/URL choices untouched when account lookup fails.
      });
    return () => {
      alive = false;
    };
  }, [apiUrl, replace]);

  const handleDeltaChange = useCallback(
    (delta: DeltaWindow) => {
      const next = { ...view, delta, page: 1 };
      go(next);
      if (seemsSignedIn(browserStorage())) void saveDisplayPreferences(apiUrl, { rating_delta: delta });
    },
    [apiUrl, go, view],
  );

  const handleDecimalsChange = useCallback(
    (decimals: RatingDecimals) => {
      const next = { ...view, decimals, page: 1 };
      go(next);
      if (seemsSignedIn(browserStorage())) void saveDisplayPreferences(apiUrl, { rating_decimals: decimals });
    },
    [apiUrl, go, view],
  );

  const loaded = useLoad(JSON.stringify([view.ranking, model, view.format, view.year]), async (): Promise<Shown> => {
    const run = await currentRun(apiUrl, view.ranking);
    if (view.year === null) return { board: await leaderboard(apiUrl, run.run_id, model, view.format), year: null, lastGame: run.last_game };
    const year = await yearLeaderboard(apiUrl, run.run_id, view.year, model, view.format);
    return { board: boardOfYear(year, model, view.format), year, lastGame: run.last_game };
  });
  const state = loaded.kind === 'ready' ? { kind: 'ready' as const, ...loaded.data } : loaded;

  // Without the archive the years menu is empty rather than broken.
  const years = useLoad(view.ranking, () => currentRun(apiUrl, view.ranking).then((run) => fetchYears(apiUrl, run.run_id)));
  const archive: YearEntry[] | null = years.kind === 'ready' ? years.data.years : years.kind === 'error' ? [] : null;

  const toggleOptions = (open: boolean) => {
    setOptionsOpen(open);
    try {
      browserStorage()?.setItem(OPTIONS_OPEN, String(open));
    } catch {
      // The drawer simply starts closed next time.
    }
  };

  const yearBoard = state.kind === 'ready' ? state.year : null;
  const fromYear = useMemo(() => (yearBoard === null ? null : yearRows(yearBoard, view.stats)), [yearBoard, view.stats]);
  const list = state.kind === 'ready' && state.year === null ? state.board.list : null;
  const players = useMemo(
    () => fromYear?.rows ?? (state.kind === 'ready' ? boardRows(state.board.players, state.board.list, view.live) : []),
    [fromYear, state, view.live],
  );
  const pastWindow = view.delta === 'none' ? null : view.delta;
  const pastBoard = state.kind === 'ready' && state.year === null ? state.board : null;
  const past = useLoad(
    JSON.stringify([pastBoard?.run_id, pastBoard?.model, pastBoard?.format, pastWindow, view.live]),
    pastBoard === null || pastWindow === null
      ? null
      : () => history(apiUrl, pastBoard.run_id, pastBoard.model, pastBoard.format, pastWindow, fetch, view.live),
  );
  const changes = useMemo(
    () => shownChanges(state.kind === 'ready' ? { board: { players }, year: state.year } : null, view.delta, past),
    [state, players, view.delta, past],
  );
  const cutoff = inactiveCutoff(list !== null && !view.live ? list.through : state.kind === 'ready' ? state.lastGame : null);
  const pool = useMemo(() => rankPool(players, view, fromYear?.played, cutoff), [players, view, fromYear, cutoff]);
  const found = useMemo(() => search(pool, view.search), [pool, view.search]);
  const hidden = useMemo(() => hiddenMatches(players, view, view.search, fromYear?.played, cutoff), [players, view, fromYear, cutoff]);
  const shown = useMemo(
    () => page(sortRows(found.rows, view.sort, view.order), view.page, found.jumpTo),
    [found, view.sort, view.order, view.page],
  );
  const me = useMyPlayer(apiUrl);
  const own = useOwnRow();
  const [soughtIn, setSoughtIn] = useState<View | null>(null);
  const mine = me === null || soughtIn !== view || state.kind !== 'ready' ? null : findPlayer(players, view, me, fromYear?.played, cutoff);
  const findMe = () => {
    if (me === null || state.kind !== 'ready') return;
    setSoughtIn(view);
    if (findPlayer(players, view, me, fromYear?.played, cutoff).kind !== 'shown') return;
    if (view.search !== me) go({ ...view, search: me, page: 1 });
    own.find();
  };
  const showMe = (next: View): Link => {
    const link = linkTo(next);
    return {
      ...link,
      onClick: (e) => {
        link.onClick(e);
        if (!followsLink(e)) own.find();
      },
    };
  };
  const chosen = chosenFilters(view);
  const onExclude = useCallback(
    (name: string) => go({ ...view, search: excludePlayer(view.search, name), page: 1 }),
    [go, view],
  );

  return (
    <div className={optionsOpen ? 'leaderboard-layout options-open' : 'leaderboard-layout'}>
      <PageHeader
        title={tr('Competitive Leaderboard')}
        subtitle={
          <span className="leaderboard-engine">
            <Tr text="Engine: <1>{engine}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ engine: show.engineName(model) }} />
            <span className="badge badge-format">{show.formatName(view.format)}</span>
            <span className="badge badge-mode">{show.resetModeName(model)}</span>
            {show.engineNote(model) !== '' && <span className="leaderboard-engine-note">({show.engineNote(model)})</span>}
          </span>
        }
      />
      <Panels>
        <Panel label={tr('Leaderboard')}>
          <ViewBar
            actions={
              <>
                <PlayerSearch players={players} value={view.search} onSearch={(term) => go({ ...view, search: term, page: 1 })} />
                <FindMe
                  player={me}
                  onFind={findMe}
                  note={
                    mine?.kind === 'absent' ? (
                      tr('You are not in these ratings.')
                    ) : mine?.kind === 'hidden' ? (
                      <>
                        {mine.note} <a {...showMe(mine.show)}>{tr('Show anyway')}</a>
                      </>
                    ) : undefined
                  }
                />
                <OptionsToggle
                  title={tr('Toggle advanced rating options, season archive, and filters')}
                  active={hasOptions(view)}
                  open={optionsOpen}
                  onClick={() => toggleOptions(!optionsOpen)}
                />
              </>
            }
            chosen={
              chosen.length === 0 && !hasFilters(view) ? undefined : (
                <>
                  {chosen.map((c) => (
                    <Chip key={c.key} out={c.out} removeLabel={c.removeLabel} link={linkTo(c.next)}>
                      {c.label}
                    </Chip>
                  ))}
                  {hasFilters(view) && (
                    <a {...linkTo(withoutFilters(view))} className="btn-quiet btn-compact">
                      {tr('Clear filters')}
                    </a>
                  )}
                </>
              )
            }
          >
            <FormatPick value={view.format} onChange={(format) => go({ ...view, format, page: 1 })} what="the leaderboard" />
          </ViewBar>

          {yearBoard !== null && (
            <YearBanner board={yearBoard} latest={archive?.[0]?.year === yearBoard.year} ranked={found.rows.length} view={view} linkTo={linkTo} />
          )}

          {state.kind === 'ready' && (
            <p className="leaderboard-count">
              {listLine(list, view.live) !== '' && <span className="leaderboard-list">{listLine(list, view.live, viewerZone())}</span>}
              <Tr text="Players: <1>{count}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ count: count(found.rows.length) }} />{' '}
              <span className={`leaderboard-status status-${view.status}`}>
                {tr(view.status === 'active' ? '(Active Only)' : view.status === 'inactive' ? '(Inactive Only)' : '(All Recorded)')}
              </span>
              {view.minOpps > 0 && (
                <>
                  {' '}
                  <span className="leaderboard-status status-min">{tr('(≥ {count} opponents)', { count: view.minOpps })}</span>
                </>
              )}
            </p>
          )}

          <Waiting load={state} what="the leaderboard" form="inline" />
          {state.kind === 'ready' && (
            <>
              <Table
                view={view}
                rows={shown.rows}
                jumpTo={found.jumpTo}
                me={me}
                ownRow={own.row}
                changes={changes}
                list={list}
                linkTo={linkTo}
                caption={tr('{model}, {format}, run {run}', { model: show.modelLabel(model), format: show.formatName(view.format), run: state.board.run_id })}
                hidden={hidden === null ? null : { note: hiddenNote(hidden, view, view.search), show: hidden.show }}
                onExclude={onExclude}
              />
              <Pager
                page={shown.page}
                pages={shown.pages}
                total={{ count: shown.total, noun: 'players' }}
                link={(page) => linkTo(viewAtPage(view, page, found.jumpTo))}
                go={(page) => go(viewAtPage(view, page, found.jumpTo))}
              />
            </>
          )}

        </Panel>
        <Panel id="leaderboard-guide" title={tr('Leaderboard Mechanics & Rating Principles')} stripe="gold">
          <p>
            <Tr
              text="Rankings are calculated dynamically across all recorded competitive Through the Ages tournaments. The primary sorting metric is the <1>Conservative Rating {formula}</1>, guaranteeing that a player's standing represents an outcome that they can outperform 99.7% of the time."
              parts={[(c) => <strong>{c}</strong>]}
              values={{ formula: <Tex tex="C = \mu - 3\sigma" /> }}
            />
          </p>
        </Panel>
      </Panels>

      {optionsOpen && (
          <OptionsDrawer
            view={view}
            titles={titleOptions(players)}
            years={archive}
            downloads={
              state.kind === 'ready'
                ? {
                    shown: csvUrl(apiUrl, state.board.run_id, view, false),
                    everyone: csvUrl(apiUrl, state.board.run_id, view, true),
                    count: found.rows.length,
                  }
                : null
            }
            linkTo={linkTo}
            go={go}
            onDeltaChange={handleDeltaChange}
            onDecimalsChange={handleDecimalsChange}
            onClose={() => toggleOptions(false)}
          />
      )}
    </div>
  );
}



const headers: [SortKey | null, string, string | undefined][] = [
  ['rank', 'Rank', 'Current competitive ranking based on Conservative Rating (C = μ - 3σ).'],
  [null, 'Flag', undefined],
  ['name', 'Player', undefined],
  [null, 'Title', 'Official TTA Titles: WC (World Champion), GM (Grandmaster), M (Master), P (Platinum), G (Gold), S (Silver), B (Bronze), W (Wood).'],
  ['c_rating', 'C-Rating', 'Conservative Rating: C = Rating - 3 × RD (99.7% confidence lower bound). Prevents unearned top spots with high uncertainty.'],
  ['rating', 'Rating ± RD', 'Glicko-2 Skill Rating (mean μ) and Rating Deviation (RD / σ). Default starting rating is 1500 ± 350.'],
  ['opps', 'Opps', 'Total competitive opponents faced across all recorded tournament games in this format. A 4-player game counts as 3 opponents, and someone met again counts again.'],
  [null, 'W-L-D', undefined],
  ['win_rate', 'Win %', 'Effective win percentage: (Wins + 0.5 × Draws) / Opponents × 100.'],
  ['last_played', 'Last Played', "Date of player's most recent competitive match. Players without games in > 12 months are retired."],
];

/** unbroken is a column's name with hyphens a line cannot break at, so C-Rating and W-L-D stay whole. */
function unbroken(name: string): string {
  return name.replaceAll('-', '\u2011');
}

/** wldName is the W-L-D heading: in a year's archive it names the year, or the career. */
function wldName(view: View): string {
  if (view.year === null) return 'W-L-D';
  return view.stats === 'career' ? tr('W-L-D (Career)') : `W-L-D (${view.year})`;
}

/** wldTip is the W-L-D column's note in a year's archive, saying whose record it shows; the plain board needs none. */
function wldTip(view: View): string | undefined {
  if (view.year === null) return undefined;
  const year = view.year;
  return view.stats === 'career'
    ? tr('Cumulative career match record through Season {year}. Ratings are calculated based on the chosen reset mode.', { year })
    : tr('Match record for Season {year} only. Ratings are calculated based on the chosen reset mode.', { year });
}

interface TableProps {
  view: View;
  rows: RankedRow[];
  jumpTo: string | null;
  /** The reader's player, and the ref for their row. */
  me: string | null;
  ownRow: RowRef;
  changes: Map<string, Delta> | null;
  /** The run's monthly list, which the rating columns' notes explain; null for a board without one. */
  list: Board['list'];
  linkTo: LinkTo;
  caption: string;
  /** Who the search found behind the filters, and the view that shows them; null when nobody is hidden. */
  hidden: { note: string; show: View } | null;
  onExclude?: (name: string) => void;
}

/** Change shows one rating change beside its value, as upstream's delta badge. */
function Change({ value, what }: { value: number | undefined; what: string }) {
  const tip = useTip(tr(`${what} change in selected timeframe`));
  if (value === undefined) return null;
  const d = show.delta(value);
  return (
    <span className={`delta-badge ${d.kind}`} {...tip.props}>
      {d.text}
      {tip.note}
    </span>
  );
}

/** RankChange shows how many places a player moved over the chosen window beside their rank, as upstream's badge. */
function RankChange({ delta, rank }: { delta: Delta | undefined; rank: number | null }) {
  const tip = useTip(tr('Rank change over selected timeframe'));
  const n = rankChange(delta, rank);
  if (n === 0) return null;
  return (
    <span className={`delta-badge ${n > 0 ? 'delta-pos' : 'delta-neg'}`} {...tip.props}>
      {n > 0 ? `↑+${n}` : `↓${n}`}
      {tip.note}
    </span>
  );
}

/** LiveFigure shows a player's Live figure in brackets beside the list's. */
function LiveFigure({ value }: { value: string }) {
  const tip = useTip(tr('Live: with this month’s games so far'));
  return (
    <>
      {' '}
      <span className="rating-rd" {...tip.props}>
        ({value}){tip.note}
      </span>
    </>
  );
}

/** Calibrating marks a player still calibrating, with how many games they have played. */
function Calibrating({ games }: { games: number }) {
  const tip = useTip(tr('Provisional / Prior Calibration ({count}/15 games played)', { count: games }));
  return (
    <span className="calibrating-badge" {...tip.props}>
      ⏳{tip.note}
    </span>
  );
}

/** Retired marks a player with no competitive match in over 12 months. */
function Retired() {
  const tip = useTip(tr('Inactive / Retired (no competitive match in > 12 months)'));
  return (
    <span className="status" {...tip.props}>
      {tr('Retired')}
      {tip.note}
    </span>
  );
}

/** The table of one page of players, with sortable headers and the searched player highlighted. */
function Table({ view, rows, jumpTo, me, ownRow, changes, list, linkTo, caption, hidden, onExclude }: TableProps) {
  const jumped = useRef<HTMLTableRowElement>(null);
  useEffect(() => {
    const t = setTimeout(() => jumped.current?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 150);
    return () => clearTimeout(t);
  }, [jumpTo]);

  return (
    <ScrollTable label={tr('Leaderboard')}>
      <table className="leaderboard-table">
        <caption className="visually-hidden">{caption}</caption>
        <thead>
          <tr>
            {headers.map(([key, name, tip], i) => (
              <th key={name} scope="col" className={i === 0 ? 'col-pinned' : undefined} aria-sort={key === null ? undefined : sortWay(view, key)}>
                {key === null ? (
                  <>
                    {unbroken(name === 'W-L-D' ? wldName(view) : tr(name))}
                    <ColumnNote note={name === 'W-L-D' ? wldTip(view) : tip && tr(tip)} />
                  </>
                ) : (
                  <SortLink link={linkTo({ ...view, ...nextSort(view, key), page: 1 })} way={sortWay(view, key)} hint={key === 'c_rating' || key === 'rating' ? ratingNote(tr(tip ?? ''), list, view.live) : tip && tr(tip)}>
                    {unbroken(tr(name))}
                  </SortLink>
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr
              key={p.name}
              ref={(el) => {
                if (p.name === jumpTo) jumped.current = el;
                if (p.name.toLowerCase() === me?.toLowerCase()) ownRow(el);
              }}
              className={p.name === jumpTo ? 'row-chosen jump-highlight' : undefined}
            >
              <td className={show.isTopThree(p.displayRank) ? 'col-pinned rank-col top-3-rank' : 'col-pinned rank-col'}>
                {show.rank(p.displayRank)}
                {changes !== null && <RankChange delta={changes.get(p.name)} rank={rankNow(p, view)} />}
              </td>
              <td>
                <Flag country={p.country} />
              </td>
              <th scope="row">
                <div className="player-row-content">
                  <span className="player-name-wrapper">
                    <PlayerLink name={p.name} ranking={view.ranking} />
                    <VideosLink name={p.name} hasVideos={p.has_videos} />
                    {p.provisional && (
                      <Calibrating games={p.games} />
                    )}
                    {!p.active && view.status === 'all' && (
                      <Retired />
                    )}
                  </span>
                  {view.search !== '' && onExclude && (
                    <button
                      type="button"
                      className="btn-icon btn-compact row-exclude"
                      title={tr('Exclude "{name}" from search', { name: p.name })}
                      aria-label={tr('Exclude "{name}" from search', { name: p.name })}
                      onClick={() => onExclude(p.name)}
                    >
                      ✕
                    </button>
                  )}
                </div>
              </th>
              <td>
                <TitleBadge title={p.title} />
                <ExtraBadges badges={p.badges} />
              </td>
              <td>
                <span className="c-rating-val">{show.cRating(p.c_rating, view.decimals)}</span>
                {p.liveNow && <LiveFigure value={show.cRating(p.liveNow.c_rating, view.decimals)} />}
                <Change value={changes?.get(p.name)?.c_rating} what="C-Rating" />
              </td>
              <td>
                <span className="rating-primary">{show.rating(p.rating, view.decimals)}</span>
                {'\u00A0'}
                <span className="rating-rd">{show.rd(p.rd, view.decimals)}</span>
                {p.liveNow && <LiveFigure value={show.rating(p.liveNow.rating, view.decimals)} />}
                <Change value={changes?.get(p.name)?.rating} what="Rating" />
              </td>
              <td>{p.opponents}</td>
              <td>
                <span className="wld-win">{p.wins}</span> - <span className="wld-loss">{p.losses}</span> -{' '}
                <span className="wld-draw">{p.draws}</span>
              </td>
              <td>
                <strong>{show.winRate(p.win_rate)}</strong>
              </td>
              <td className="last-played">{p.last_played ?? '-'}</td>
            </tr>
          ))}
          {rows.length === 0 && (
            <tr>
              <td colSpan={headers.length} className="empty">
                {hidden === null ? (
                  tr('No players found matching your criteria.')
                ) : (
                  <>
                    {hidden.note} <a {...linkTo(hidden.show)}>{tr('Show anyway')}</a>
                  </>
                )}
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </ScrollTable>
  );
}


/** A player's page for the current run, as upstream's: ratings by model, history chart, games and rivals. */
import { tr } from '@ttac/shared/i18n';
import { Fragment, useEffect, useRef, useState } from 'react';
import Count from '@ttac/shared/Count';
import {
  currentRun,
  player as fetchPlayer,
  playerAchievements,
  playerCareer,
  playerHistory,
  playerMatches,
  playerResults,
  playerRivals,
  playerSeats,
  type Format,
  type Player,
  type PlayerAchievements,
  type PlayerCareer,
  type PlayerHistory,
  type PlayerMatches,
  type PlayerResult,
  type PlayerRivals,
  type PlayerSeatStats,
} from '@ttac/shared/ratings';
import CareerBox from './CareerBox';
import GameCardsSheet from './GameCardsSheet';
import { useFeature } from './useFeature';
import { AGES, cardsFor } from '../lib/tta-cards';
import RatingChart from './RatingChart';
import VersusDialog from './VersusDialog';
import WinLossDraw from './WinLossDraw';
import PlayerOptionsDrawer from './PlayerOptionsDrawer';
import { compareHref } from '../lib/compare';
import * as show from '../lib/leaderboard-display';
import { DEFAULT_VIEW, listLine } from '../lib/leaderboard-view';
import { recall } from '../lib/remembered';
import { seemsSignedIn, sharedMe, type Me } from '../lib/account';
import { logsCardsOf } from '../lib/card-stats';
import { browserStorage } from '@ttac/shared/storage';
import {
  RIVAL_COLUMNS,
  hasProfileOptions,
  isProvisional,
  matrixHref,
  pageModel,
  parsePlayerView,
  playerHref,
  playerParams,
  renamedView,
  formatCards,
  unrankedReason,
  signedDelta,
  seatName,
  seatDeltaClass,
  visibleRivals,
  type ChartCurve,
  type FormatCard,
  type ChartMedals,
  type ChartMode,
  type ChartScale,
  type ChartTiers,
  type PlayerView,
  type RivalKey,
  type RivalsView,
  averageCulture,
} from '../lib/player-view';
import { seatGroupsFor } from '../lib/seat-tables';
import { achievementsHref } from '../lib/achievements';
import { roadHref } from '../lib/player-road';
import './PlayerPage.css';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import Panel from './Panel';
import Panels from './Panels';
import Tile from './Tile';
import Waiting from './Waiting';
import RatedFilter from './RatedFilter';
import type { GameRatingFilter } from '../lib/career';
import Pager from './Pager';
import CopyCode from '@ttac/shared/CopyCode';
import { useLoad } from './useLoad';
import { type Link } from '../lib/navigate';
import { type Load } from '@ttac/shared/load';
import { counted, ordinal, score } from '@ttac/shared/numbers';
import Message from './Message';
import PlayerHeader from './PlayerHeader';
import { SortButton } from '@ttac/shared/SortHeader';
import { ColumnNote, useTip } from '@ttac/shared/Tip';
import { nextSort } from '@ttac/shared/sort';
import { useAddressView, type Address } from './useAddressView';
import { OptionsToggle } from './SideDrawer';
import ViewBar, { FormatPick } from './ViewBar';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import type { Track } from '../lib/leaderboard-view';
import PlayerPulsePanel from './PlayerPulsePanel';
import PulseAchievementsBox from './PulseAchievementsBox';
import {
  fetchPulsePlayerAchievements,
  markPulseAchievementsSeen,
  type PulsePlayerAchievements,
} from '../lib/pulse-achievements';
import {
  defaultPulseSeasonSlug,
  fetchPulseLeaderboard,
  fetchPulseSeasons,
  type PulseLeaderboard,
  type PulseLeaderboardMode,
  type PulseMatch,
  type PulseSeasonInfo,
} from '../lib/pulse';
import {
  buildPulseHistory,
  buildPulsePlayer,
  buildPulseRivals,
  buildPulseSeats,
  fetchAllPulsePlayerMatches,
} from '../lib/pulse-profile';
import './PulsePage.css';
import Inset from '@ttac/shared/Inset';
import GameType from './GameType';
import Place from './Place';
import PlayerSearch from './PlayerSearch';
import ShowAll from './ShowAll';

const TRACK_TABS: Option<Track>[] = [
  { value: 'community', label: 'Standard' },
  { value: 'superblitz', label: 'SuperBlitz' },
  { value: 'community_superblitz', label: 'Std + SB' },
  { value: 'pulse', label: 'Pulse' },
];

const ADDRESS: Address<PlayerView> = {
  parse: parsePlayerView,
  params: playerParams,
  remembers: (v) => ({ ...DEFAULT_VIEW, ...recall(browserStorage()), engine: v.engine, reset: v.reset, format: v.format }),
};

const NO_RESULTS: readonly PlayerResult[] = [];
const PULSE_MODES: readonly PulseLeaderboardMode[] = ['overall', '1v1', '3p', '4p', '2v2'];

interface PulseProfileData {
  seasons: PulseSeasonInfo[];
  boards: Partial<Record<PulseLeaderboardMode, PulseLeaderboard | null>>;
  matches: PulseMatch[];
}

/** Shows the player named in the address. Every choice is part of the address, so a view can be shared. */
export default function PlayerPage({ apiUrl }: { apiUrl: string }) {
  const { view, go, replace, linkTo } = useAddressView(ADDRESS);
  const isPulse = view.ranking === 'pulse';
  const [pulseSeason, setPulseSeason] = useState('');
  const run = useLoad(
    isPulse ? 'community' : String(view.ranking),
    () => currentRun(apiUrl, isPulse ? 'community' : view.ranking).then((r) => r.run_id),
  );
  const [optionsOpen, setOptionsOpen] = useState(false);
  const [scale, setScale] = useState<ChartScale>('perspective');
  const [tiers, setTiers] = useState<ChartTiers>('on');
  const [medals, setMedals] = useState<ChartMedals>('on');
  const [mode, setMode] = useState<ChartMode>('continuous');
  const [curve, setCurve] = useState<ChartCurve>('expected');
  const [engines, setEngines] = useState<Set<string>>(() => new Set(['glicko2_daneo']));
  const [decimals, setDecimals] = useState<show.RatingDecimals>(0);
  const [myPlayerName, setMyPlayerName] = useState<string | null>(null);
  const [unseenPulse, setUnseenPulse] = useState(0);
  const [pulseSeenAt, setPulseSeenAt] = useState<string | null>(null);
  const [highlightNewPulse, setHighlightNewPulse] = useState(false);
  const markedPulseRef = useRef(false);

  useEffect(() => {
    const remembered = recall(browserStorage()).decimals;
    if (remembered !== undefined) setDecimals(remembered);
    const onPulseAchSeen = () => setUnseenPulse(0);
    window.addEventListener('ttac:pulse-achievements-seen', onPulseAchSeen);
    if (!seemsSignedIn(browserStorage())) {
      return () => window.removeEventListener('ttac:pulse-achievements-seen', onPulseAchSeen);
    }
    let alive = true;
    sharedMe(apiUrl)
      .then((me) => {
        if (alive && me !== null) {
          setDecimals(me.rating_decimals === 1 ? 1 : 0);
          setMyPlayerName(me.member?.player || null);
          setUnseenPulse(me.unseen_pulse_achievements ?? 0);
          setPulseSeenAt(me.pulse_achievements_seen_at ?? null);
        }
      })
      .catch(() => {
        // Keep the remembered/default precision if account lookup fails.
      });
    return () => {
      alive = false;
      window.removeEventListener('ttac:pulse-achievements-seen', onPulseAchSeen);
    };
  }, [apiUrl]);

  const chooseEngines = (next: Set<string>) => {
    if (next.size > 0) setEngines(next);
  };



  const runId = run.kind === 'ready' && view.name !== '' ? run.data : null;
  const model = pageModel(view.engine, view.reset);
  const { name, format, matchPage } = view;
  // The game cards' filter and marks come only to whoever sees them, an admin's with the session cookie.
  const cards = useFeature(apiUrl, 'game-cards');
  const card = cards === null ? undefined : view.card;
  const pulseData = useLoad<PulseProfileData>(
    isPulse && name !== '' ? `pulse|${name}|${pulseSeason}` : '',
    isPulse && name !== ''
      ? async () => {
          const seasons = await fetchPulseSeasons(apiUrl).catch(() => []);
          const targetSeason = pulseSeason === 'all' ? undefined : pulseSeason || defaultPulseSeasonSlug(seasons) || undefined;
          const [boardPairs, matches] = await Promise.all([
            Promise.all(
              PULSE_MODES.map((m) =>
                fetchPulseLeaderboard(apiUrl, m, targetSeason)
                  .then((b) => [m, b] as const)
                  .catch(() => [m, null] as const),
              ),
            ),
            fetchAllPulsePlayerMatches(apiUrl, name, targetSeason),
          ]);
          const boards: Partial<Record<PulseLeaderboardMode, PulseLeaderboard | null>> = {};
          for (const [m, b] of boardPairs) boards[m] = b;
          return { seasons, boards, matches };
        }
      : null,
  );
  const pulseAchievements = useLoad<PulsePlayerAchievements>(
    isPulse && name !== '' ? `pulse-ach|${name}` : '',
    isPulse && name !== '' ? () => fetchPulsePlayerAchievements(apiUrl, name) : null,
  );
  const isOwnProfile = myPlayerName !== null && name !== '' && myPlayerName.toLowerCase() === name.toLowerCase();

  useEffect(() => {
    if (!isPulse || !isOwnProfile || unseenPulse <= 0 || pulseAchievements.kind !== 'ready' || markedPulseRef.current) return;
    markedPulseRef.current = true;
    setHighlightNewPulse(true);
    void markPulseAchievementsSeen(apiUrl)
      .then((ok) => {
        if (ok) window.dispatchEvent(new Event('ttac:pulse-achievements-seen'));
      })
      .catch(() => {
        markedPulseRef.current = false;
      });
  }, [isPulse, isOwnProfile, unseenPulse, pulseAchievements.kind, apiUrl]);
  const profile = useLoad<Player>(`${runId}|${name}`, runId === null ? null : () => fetchPlayer(apiUrl, runId, name));
  const history = useLoad<PlayerHistory>(
    `${runId}|${name}|${format}`,
    isPulse || runId === null ? null : () => playerHistory(apiUrl, runId, name, format),
  );
  const [gamesFilter, setGamesFilter] = useState<GameRatingFilter>({ rated: true, unrated: false });
  const games = useLoad<PlayerMatches>(
    `${runId}|${name}|${format}|${model}|${matchPage}|${gamesFilter.rated}|${gamesFilter.unrated}|${card ?? ''}|${cards?.audience === 'admins'}`,
    isPulse || runId === null
      ? null
      : () =>
          !gamesFilter.rated && !gamesFilter.unrated
            ? Promise.resolve({ run_id: runId, name, format, model, page: 1, pages: 1, total: 0, matches: [] })
            : playerMatches(apiUrl, runId, name, format, model, matchPage, gamesFilter.unrated, gamesFilter.rated, cards?.fetchFn, card),
  );
  const [rivalsFilter, setRivalsFilter] = useState<GameRatingFilter>({ rated: true, unrated: false });
  const rivals = useLoad<PlayerRivals>(
    `${runId}|${name}|${format}|${rivalsFilter.rated}|${rivalsFilter.unrated}`,
    isPulse || runId === null
      ? null
      : () =>
          !rivalsFilter.rated && !rivalsFilter.unrated
            ? Promise.resolve({ run_id: runId, name, format, rivals: [] })
            : playerRivals(apiUrl, runId, name, format, rivalsFilter.unrated, rivalsFilter.rated),
  );
  const career = useLoad<PlayerCareer>(
    `${runId}|${name}|${format}|${model}`,
    isPulse || runId === null ? null : () => playerCareer(apiUrl, runId, name, format, model),
  );
  const achievements = useLoad<PlayerAchievements>(
    `${runId}|${name}`,
    isPulse || runId === null ? null : () => playerAchievements(apiUrl, runId, name),
  );
  const results = useLoad<readonly PlayerResult[]>(
    `${runId}|${name}`,
    isPulse || runId === null ? null : () => playerResults(apiUrl, runId, name),
  );
  const [seatsFilter, setSeatsFilter] = useState<GameRatingFilter>({ rated: true, unrated: false });
  const seats = useLoad<PlayerSeatStats>(
    `${runId}|${name}|${seatsFilter.rated}|${seatsFilter.unrated}`,
    isPulse || runId === null ? null : () => playerSeats(apiUrl, runId, name, seatsFilter.unrated, seatsFilter.rated),
  );

  useEffect(() => {
    document.title = tr('{name} - Player Profile | Through the Ages', { name: view.name || tr('Player') });
  }, [view.name]);

  // Reached by an old name, the address takes the name the player has now.
  useEffect(() => {
    if (profile.kind !== 'ready') return;
    const renamed = renamedView(view, profile.data.name);
    if (renamed === null) return;
    replace(renamed);
  }, [profile, view, replace]);

  if (view.name === '') return <Message>{tr('No player was named. Choose one from the leaderboard.')}</Message>;
  if (!isPulse && run.kind === 'error') return <Waiting load={run} what="the ratings" />;
  if (isPulse) {
    if (pulseData.kind !== 'ready') return <Waiting load={pulseData} what="this player" />;
  } else if (profile.kind !== 'ready') {
    return <Waiting load={profile} what="this player" />;
  }

  const baseProfile = profile.kind === 'ready' ? profile.data : null;
  const p: Player = isPulse && pulseData.kind === 'ready'
    ? buildPulsePlayer(view.name, pulseData.data.boards, pulseData.data.matches, baseProfile)
    : (baseProfile as Player);
  const shownHistory: Load<PlayerHistory> = isPulse && pulseData.kind === 'ready'
    ? { kind: 'ready', data: buildPulseHistory(p.name, view.format, pulseData.data.boards, pulseData.data.matches) }
    : history;
  const shownRivals: Load<PlayerRivals> = isPulse && pulseData.kind === 'ready'
    ? { kind: 'ready', data: buildPulseRivals(p.name, view.format, pulseData.data.matches) }
    : rivals;
  const shownSeats: Load<PlayerSeatStats> = isPulse && pulseData.kind === 'ready'
    ? { kind: 'ready', data: buildPulseSeats(p.name, pulseData.data.matches) }
    : seats;
  const pulseSeasons = pulseData.kind === 'ready' ? pulseData.data.seasons : [];
  const provisional = isPulse
    ? (p.ratings.find((r) => r.format === view.format)?.rank ?? null) === null
    : isProvisional(p, view.format);
  const gamesInFormat = p.games.find((g) => g.format === view.format)?.games ?? 0;
  const chartOptions = { scale, tiers, medals, mode, curve, engines };
  const activeOptions = hasProfileOptions(view, chartOptions);
  const resetOptions = () => {
    setScale('perspective');
    setTiers('on');
    setMedals('on');
    setMode('continuous');
    setCurve('expected');
    setEngines(new Set(['glicko2_daneo']));
    go({ ...view, ranking: 'community', reset: 'continuous', engine: 'glicko2_daneo', matchPage: 1 });
  };

  return (
    <div className={optionsOpen ? 'player-layout options-open' : 'player-layout'}>
      <Header player={p} view={view} provisional={provisional} gamesInFormat={gamesInFormat} />

      <Panels>
        <ViewBar
          actions={
            <>
              {isPulse && pulseSeasons.length > 0 && (
                <label className="pulse-season-pick">
                  <span className="visually-hidden">Pulse season</span>
                  <select
                    className="input-antique"
                    value={pulseSeason || pulseSeasons[0]?.slug || ''}
                    onChange={(e) => setPulseSeason(e.target.value)}
                  >
                    {pulseSeasons.map((s) => (
                      <option key={s.slug} value={s.slug}>
                        {s.name}
                      </option>
                    ))}
                    <option value="all">All seasons</option>
                  </select>
                </label>
              )}
              <OptionsToggle title={tr('Profile options, track, reset mode, and chart controls')} active={activeOptions} open={optionsOpen} onClick={() => setOptionsOpen(!optionsOpen)} />
            </>
          }
        >
          <Segmented
            label="Track"
            options={TRACK_TABS.map((t) =>
              t.value === 'pulse' && isOwnProfile && unseenPulse > 0
                ? {
                    ...t,
                    label: (
                      <>
                        {t.label} <Count n={unseenPulse} what={tr('new achievements')} />
                      </>
                    ),
                  }
                : t,
            )}
            value={view.ranking ?? 'community'}
            link={(ranking) => linkTo({ ...view, ranking, matchPage: 1 })}
          />
          <FormatPick value={view.format} link={(format) => linkTo({ ...view, format, matchPage: 1 })} what="rating and history" />
        </ViewBar>

        {isPulse ? (
          <PulseAchievementsBox
            playerName={p.name}
            achievements={pulseAchievements.kind === 'ready' ? pulseAchievements.data.achievements : []}
            selectedSeason={pulseSeason || pulseSeasons[0]?.slug || 'all'}
            highlightAfter={pulseSeenAt}
            highlightNew={highlightNewPulse}
            loading={pulseAchievements.kind === 'loading'}
          />
        ) : (
          <CareerBox
            player={p}
            career={career.kind === 'ready' ? career.data : null}
            summary={achievements.kind === 'ready' ? achievements.data.summary : null}
            view={view}
          />
        )}

        {listLine(p.list, false) !== '' && (
          <div className="profile-list-line">
            <Inset form="line">{listLine(p.list, false)}</Inset>
          </div>
        )}
        <FormatCards player={p} view={view} decimals={decimals} linkTo={linkTo} />

        <RatingChart
          history={shownHistory.kind === 'ready' ? shownHistory.data : null}
          options={chartOptions}
          setEngines={setEngines}
          setMedals={setMedals}
          results={!isPulse && results.kind === 'ready' ? results.data : NO_RESULTS}
          liveAfter={p.list?.through ?? null}
        />

        {isPulse ? (
          <PlayerPulsePanel apiUrl={apiUrl} playerName={p.name} />
        ) : (
          <Games
            apiUrl={apiUrl}
            cards={cards?.fetchFn ?? null}
            state={games}
            view={view}
            provisional={provisional}
            gamesInFormat={gamesInFormat}
            linkTo={linkTo}
            go={go}
            ratingFilter={gamesFilter}
            onRatingFilter={(next) => {
              setGamesFilter(next);
              if (view.matchPage !== 1) go({ ...view, matchPage: 1 });
            }}
          />
        )}
          <Rivals
            state={shownRivals}
            compare={
              isPulse || runId !== null
                ? { apiUrl, runId: runId ?? 0, format: view.format, ranking: view.ranking }
                : null
            }
            ratingFilter={rivalsFilter}
            onRatingFilter={setRivalsFilter}
          />

        <PositionSeatStats
          state={shownSeats}
          format={view.format}
          ratingFilter={seatsFilter}
          onRatingFilter={setSeatsFilter}
        />
      </Panels>

      {optionsOpen && (
        <PlayerOptionsDrawer
          view={view}
          linkTo={linkTo}
          chart={chartOptions}
          setScale={setScale}
          setTiers={setTiers}
          setMedals={setMedals}
          setMode={setMode}
          setCurve={setCurve}
          setEngines={chooseEngines}
          onReset={resetOptions}
          onClose={() => setOptionsOpen(false)}
        />
      )}
    </div>
  );
}


function Header({
  player,
  view,
  provisional,
  gamesInFormat,
}: {
  player: Player;
  view: PlayerView;
  provisional: boolean;
  gamesInFormat: number;
}) {
  const board = new URLSearchParams({ model: view.engine, format: String(view.format) });
  const tip = useTip(provisional ? tr('Provisional / Calibrating Prior: {count}/15 games played', { count: gamesInFormat }) : undefined);
  return (
    <PlayerHeader
      player={player}
      back={
        view.ranking === 'pulse'
          ? { href: '/pulse/', label: 'TTA Pulse' }
          : { href: `/ratings/?${board}`, label: tr('Competitive Leaderboard') }
      }
      nameExtra={
        provisional && (
          <>
            {' '}
            <span className="profile-calibrating" {...tip.props}>
              ⏳{tip.note}
            </span>
          </>
        )
      }
      page="profile"
      hrefs={{ profile: playerHref(player.name), achievements: achievementsHref(player.name), road: roadHref(player.name), years: matrixHref(player.name, view) }}
    />
  );
}

/** LiveNow shows a Live figure in brackets beside the list's. */
function LiveNow({ value }: { value: string }) {
  const tip = useTip(tr('Live: with this month’s games so far'));
  return (
    <>
      {' '}
      <span className="rd-tag" {...tip.props}>
        ({value}){tip.note}
      </span>
    </>
  );
}

/** RankBadge shows a format card's rank on the monthly list, or Unranked with why. */
function RankBadge({ rating }: { rating: FormatCard['rating'] }) {
  const reason = rating === undefined ? null : unrankedReason(rating);
  const why = rating?.unlisted ? tr('First rated this month: ranked from next month’s ratings') : reason === null ? undefined : tr('Unranked: {reason}', { reason });
  const tip = useTip(why);
  return (
    <span className="badge badge-rank" {...tip.props}>
      {rating && rating.rank !== null ? `#${rating.rank}` : tr('Unranked')}
      {tip.note}
    </span>
  );
}

/** FormatCards shows upstream's four GlickoD cards, one per format, each a link to that format; the chosen one is the current tile. */
function FormatCards({ player, view, decimals, linkTo }: { player: Player; view: PlayerView; decimals: show.RatingDecimals; linkTo: LinkTo }) {
  return (
    <div className="cards-grid">
      {formatCards(player, view.reset).map((c) => {
        const active = c.format === view.format;
        const r = c.rating;
        return (
          <Tile key={c.format} link={linkTo({ ...view, engine: 'glicko2_daneo', format: c.format, matchPage: 1 })} current={active}>
            <h3 className="format-card-title">
              <span>
                {c.icon} {c.label}
              </span>
              <RankBadge rating={r} />
            </h3>
            <div className="rating-number">
              {r ? (
                <>
                  {show.rating(r.rating, decimals)} <span className="rd-tag">{show.rd(r.rd, decimals)}</span>
                  {r.liveNow && <LiveNow value={show.rating(r.liveNow.rating, decimals)} />}
                </>
              ) : (
                <span className="format-card-none">{tr('No matches')}</span>
              )}
            </div>
            <div className="c-rating-box">
              <span>{tr('Conservative (C = μ - 3σ):')}</span>
              <strong>
                {r ? show.cRating(r.c_rating, decimals) : '—'}
                {r?.liveNow && <LiveNow value={show.cRating(r.liveNow.c_rating, decimals)} />}
              </strong>
            </div>
            <div className="model-card-caption">
              {r && r.opponents > 0 ? tr('Opponents: {opponents} | Win%: {percent}%', { opponents: r.opponents, percent: r.win_rate.toFixed(1) }) : c.description}
            </div>
          </Tile>
        );
      })}
    </div>
  );
}

type LinkTo = (next: PlayerView) => Link;

function Games({
  apiUrl,
  cards,
  state,
  view,
  provisional,
  gamesInFormat,
  linkTo,
  go,
  ratingFilter,
  onRatingFilter,
}: {
  apiUrl: string;
  /** The fetch the game cards are asked for with, when this visitor sees them. */
  cards: typeof fetch | null;
  state: Load<PlayerMatches>;
  view: PlayerView;
  provisional: boolean;
  gamesInFormat: number;
  linkTo: LinkTo;
  go: (next: PlayerView) => void;
  ratingFilter: GameRatingFilter;
  onRatingFilter: (next: GameRatingFilter) => void;
}) {
  const [cardsForGame, setCardsForGame] = useState<{ gameId: number; opener: HTMLElement } | null>(null);
  const [loggedOverrides, setLoggedOverrides] = useState<Record<number, boolean>>({});
  const [me, setMe] = useState<Me | null>(null);
  useEffect(() => {
    let cancelled = false;
    sharedMe(apiUrl)
      .then((m) => {
        if (!cancelled) setMe(m);
      })
      .catch(() => {
        if (!cancelled) setMe(null);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl]);
  const logs = cards !== null && logsCardsOf(me, view.name);
  const colSpan = logs ? 8 : 7;
  const data = state.kind === 'ready' ? state.data : null;
  const total = data?.total ?? gamesInFormat;
  const deltaNote =
    tr('Estimated Game Rating Delta: An approximate standalone Glicko update against pre-month baseline ratings. Does not represent the actual monthly batch rating change (see FAQ).');
  return (
    <Panel
      id="game-history"
      title={tr('Game History')}
      aside={
        <>
          <span className="tag">{tr('Recent Matches: {total}', { total })}</span>
          {provisional && (
            <span
              className="status status-warn"
              title={tr('Provisional Phase: Player ratings undergo prior calibration during their first 15 matches. Match deltas are displayed normally while the rating converges.')}
            >
              ⏳ {tr('Prior Calibration ({count}/15)', { count: gamesInFormat })}
            </span>
          )}
          {cards !== null && (
          <>
          <a
            href={`/ratings/cards/?player=${encodeURIComponent(view.name)}`}
            className="btn-antique btn-compact"
            title={`View ${view.name}'s personal Leaders & Wonders statistics`}
          >
            <span aria-hidden="true">🃏</span> Leaders &amp; Wonders
          </a>
          <select
            className="input-antique"
            aria-label="Filter games by leader or wonder"
            value={view.card ?? ''}
            onChange={(e) => {
              const next = e.target.value;
              go({ ...view, card: next || undefined, matchPage: 1 });
            }}
          >
            <option value="">All cards</option>
            {AGES.map((a) => (
              <optgroup key={`L-${a}`} label={`Age ${a} Leaders`}>
                {cardsFor('leader', a).map((c) => (
                  <option key={c.id} value={c.id}>{c.name}</option>
                ))}
              </optgroup>
            ))}
            {AGES.map((a) => (
              <optgroup key={`W-${a}`} label={`Age ${a} Wonders`}>
                {cardsFor('wonder', a).map((c) => (
                  <option key={c.id} value={c.id}>{c.name}</option>
                ))}
              </optgroup>
            ))}
          </select>
          </>
          )}
          <RatedFilter value={ratingFilter} onChange={onRatingFilter} />
        </>
      }
    >
      <ScrollTable label={tr('Match history')}>
        <table className="leaderboard-table data-table">
          <caption className="visually-hidden">{tr('Games of {name}, {format}, page {page}', { name: view.name, format: show.formatName(view.format), page: data?.page ?? view.matchPage })}</caption>
          <thead>
            <tr>
              <th>{tr('Date')}</th>
              <th>{tr('Tournament')}</th>
              <th>{tr('Type')}</th>
              <th>{tr('Place')}</th>
              <th scope="col">
                <a href="/ratings/faq/#game-deltas" className="th-link">
                  ΔR
                </a>
                <ColumnNote note={deltaNote} />
              </th>
              <th>{tr('Replay')}</th>
              {logs && <th title="Log leaders &amp; wonders">Cards</th>}
              <th>{tr('Participants & Scores')}</th>
            </tr>
          </thead>
          <tbody>
            <Waiting load={state} what="the games" form="row" colSpan={colSpan} />
            {data !== null && data.matches.length === 0 && (
              <tr>
                <td colSpan={colSpan} className="cell-empty">
                  {!ratingFilter.rated && !ratingFilter.unrated ? tr('Select Rated or Unrated above to see matches.') : tr('No recent match history found.')}
                </td>
              </tr>
            )}
            {data?.matches.map((m) => {
              const cardsLogged = loggedOverrides[m.match_id] ?? Boolean(m.cards_logged);
              return (
              <tr key={m.match_id}>
                <td className="cell-date">{m.date}</td>
                <td className="cell-tournament">{m.place.name}</td>
                <td>
                  <GameType players={m.player_count} rated={m.rated} />
                </td>
                <td>
                  <Place n={m.placement} />
                </td>
                <td>
                  <GameDelta value={m.rating_delta} />
                </td>
                <td>
                  <CopyCode code={m.replay_code} />
                </td>
                {logs && (
                  <td>
                    <button
                      type="button"
                      className={cardsLogged ? 'btn-antique btn-compact cards-logged' : 'btn-antique btn-compact'}
                      title={
                        cardsLogged
                          ? 'Leaders & wonders tracked — click to view or edit'
                          : 'Log leaders & wonders for this game'
                      }
                      onClick={(e) => setCardsForGame({ gameId: m.match_id, opener: e.currentTarget })}
                    >
                      {cardsLogged ? '✓ 🃏' : '🃏'}
                    </button>
                  </td>
                )}
                <td>
                  <div className="seats">
                    {m.seats.map((s, i) => (
                      <span key={`${s.name}-${i}`} className={s.name === data.name ? 'seat seat-self' : 'seat'}>
                        {s.name === data.name ? (
                          s.name
                        ) : (
                          <PlayerLink name={s.name} />
                        )}{' '}
                        <span className="seat-score">({score(s.score)})</span>
                        {i < m.seats.length - 1 ? <span className="seat-score">,</span> : ''}
                      </span>
                    ))}
                  </div>
                </td>
              </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollTable>
      {data !== null && data.pages > 1 && (
        <Pager
          page={data.page}
          pages={data.pages}
          link={(matchPage) => linkTo({ ...view, matchPage })}
          go={(matchPage) => go({ ...view, matchPage })}
        />
      )}
      {cardsForGame && cards !== null && (
        <GameCardsSheet
          apiUrl={apiUrl}
          fetchFn={cards}
          gameId={cardsForGame.gameId}
          opener={cardsForGame.opener}
          onClose={() => setCardsForGame(null)}
          onSaved={(hasCards) =>
            setLoggedOverrides((prev) => ({ ...prev, [cardsForGame.gameId]: hasCards }))
          }
        />
      )}
    </Panel>
  );
}

function GameDelta({ value }: { value: number | null }) {
  const kind = value === null || value === 0 ? '' : value > 0 ? ' up' : ' down';
  const tip =
    value === null
      ? tr('Unrated match or insufficient opponent rating data')
      : tr("Estimated standalone impact: {change} against opponents' current ratings today (see FAQ for why this differs from monthly batch ratings)", { change: signedDelta(value) });
  const note = useTip(tip);
  return (
    <span className={`game-delta${kind}`} {...note.props}>
      {signedDelta(value)}
      {note.note}
    </span>
  );
}

const MIN_GAMES = [1, 2, 3, 5, 10, 20];

/** A finishing place's pill tone: the medals' gold, silver and bronze for the first three. */
const PLACE_TONES: Record<number, string> = { 1: 'pill-gold', 2: 'pill-silver', 3: 'pill-bronze' };

type Compare = { apiUrl: string; runId: number; format: Format; ranking?: Track };

function Rivals({
  state,
  compare,
  ratingFilter,
  onRatingFilter,
}: {
  state: Load<PlayerRivals>;
  compare: Compare | null;
  ratingFilter: GameRatingFilter;
  onRatingFilter: (next: GameRatingFilter) => void;
}) {
  const [rv, setRv] = useState<RivalsView>({ filter: '', minGames: 1, expanded: false, sort: null });
  const [versus, setVersus] = useState<{ other: string; opener: HTMLElement } | null>(null);
  const all = state.kind === 'ready' ? state.data.rivals : [];
  const rows = visibleRivals(all, rv);
  const filtering = rv.filter.trim() !== '' || rv.minGames > 1;
  const sortBy = (col: RivalKey) => setRv({ ...rv, sort: nextSort(rv.sort, col, RIVAL_COLUMNS) });
  const head = (col: RivalKey, label: string, tone?: 'win' | 'loss' | 'draw') => (
    <SortButton col={col} sort={rv.sort} onSort={sortBy} tone={tone}>
      {label}
    </SortButton>
  );
  const way = (col: RivalKey) => (rv.sort?.col === col ? (rv.sort.desc ? 'descending' : 'ascending') : undefined);

  return (
    <Panel
      id="rivals"
      title={tr('Head-to-Head vs Rivals ({format})', { format: filtering ? rows.length : all.length })}
      aside={
        <>
          <RatedFilter value={ratingFilter} onChange={onRatingFilter} />
          <select
            className="input-antique"
            aria-label={tr('Minimum matches')}
            value={rv.minGames}
            onChange={(e) => setRv({ ...rv, minGames: Number(e.target.value) })}
          >
            {MIN_GAMES.map((n) => (
              <option key={n} value={n}>
                {n === 1 ? tr('Matches: All (1+)') : tr('Matches: {count}+', { count: n })}
              </option>
            ))}
          </select>
          <PlayerSearch players={all} value={rv.filter} onChange={(filter) => setRv({ ...rv, filter })} />
        </>
      }
    >
      <ScrollTable label={tr('Rivals')}>
        <table className="leaderboard-table data-table">
          <caption className="visually-hidden">{tr('Record against each opponent')}</caption>
          <thead>
            <tr>
              <th scope="col" aria-sort={way('name')}>
                {head('name', tr('Opponent'))}
              </th>
              <th scope="col" aria-sort={way('games')}>
                {head('games', tr('Games'))}
              </th>
              <th scope="col">
                {head('wins', 'W', 'win')} - {head('losses', 'L', 'loss')} - {head('draws', 'D', 'draw')}
              </th>
              <th scope="col" aria-sort={way('win_rate')}>
                {head('win_rate', tr('Win %'))}
              </th>
              <th scope="col">{tr('Head-to-Head')}</th>
            </tr>
          </thead>
          <tbody>
            <Waiting load={state} what="the rivals" form="row" colSpan={5} />
            {state.kind === 'ready' && all.length === 0 && (
              <tr>
                <td colSpan={5} className="cell-empty">
{!ratingFilter.rated && !ratingFilter.unrated ? tr('Select Rated or Unrated above to see rivals.') : tr('No head-to-head records found.')}
                </td>
              </tr>
            )}
            {rows.map((r) => (
              <tr key={r.name}>
                <td>
                  <PlayerLink name={r.name} />
                </td>
                <td>
                  <strong>{r.games}</strong>
                </td>
                <td>
                  <WinLossDraw wins={r.wins} losses={r.losses} draws={r.draws} />
                </td>
                <td>
                  <strong className={r.win_rate >= 50 ? 'rival-rate good' : 'rival-rate bad'}>{r.win_rate.toFixed(1)}%</strong>
                </td>
                <td className="rival-actions">
                  <button type="button" className="btn-antique btn-compact" onClick={(e) => setVersus({ other: r.name, opener: e.currentTarget })}>
                    <span aria-hidden="true">⚔️</span> {tr('Head to head')}
                  </button>
                  {state.kind === 'ready' && (
                    <a
                      href={
                        compareHref({ players: [state.data.name, r.name], tab: 'win-chance' }) +
                        (compare?.ranking && compare.ranking !== 'community'
                          ? `&ranking=${encodeURIComponent(compare.ranking)}`
                          : '')
                      }
                      className="btn-antique btn-compact"
                    >
                      <span aria-hidden="true">🎲</span> {tr('Odds')}
                    </a>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      {versus !== null && compare !== null && state.kind === 'ready' && (
        <VersusDialog
          apiUrl={compare.apiUrl}
          runId={compare.runId}
          name={state.data.name}
          other={versus.other}
          format={compare.format}
          initialTrack={compare.ranking ?? 'community'}
          initialFilter={ratingFilter}
          opener={versus.opener}
          onClose={() => setVersus(null)}
        />
      )}
      {!filtering && <ShowAll total={all.length} expanded={rv.expanded} onToggle={() => setRv({ ...rv, expanded: !rv.expanded })} />}
    </Panel>
  );
}

function PositionSeatStats({
  state,
  format,
  ratingFilter,
  onRatingFilter,
}: {
  state: Load<PlayerSeatStats>;
  format: Format;
  ratingFilter: GameRatingFilter;
  onRatingFilter: (next: GameRatingFilter) => void;
}) {
  const data = state.kind === 'ready' ? state.data : null;
  const groups = data ? seatGroupsFor(data.groups, format) : [];
  const overall = data?.overall;

  return (
    <Panel
      id="position-seat"
      icon="🎲"
      title={tr('Position & Turn Order Performance')}
      subtitle={tr('Win rates, average culture scores, and finishing placement distributions by starting seat.')}
      aside={<RatedFilter value={ratingFilter} onChange={onRatingFilter} />}
    >

      {overall && overall.total_games > 0 && (
        <div className="position-delta-banner">
          <Inset form="figures">
            <div className="position-banner-metric">
              <span className="banner-metric-label">{tr('Analyzed Games:')}</span>
              <strong>{overall.total_games}</strong>
              <span className="banner-metric-sub">
                ({counted(overall.total_wins, 'win')}
                {overall.total_draws > 0 ? ` · ${counted(overall.total_draws, 'draw')}` : ''}
                {' '}· {overall.win_rate.toFixed(1)}%)
              </span>
            </div>
            <div className="position-banner-metric">
              <span className="banner-metric-label">{tr('Avg Culture:')}</span>
              <strong>{averageCulture(overall.avg_culture)}</strong>
            </div>
            {overall.strongest_seat && (
              <div className="position-banner-metric strongest-metric">
                <span className="banner-metric-label">{tr('Strongest Position:')}</span>
                <strong className="delta-pos">
                  {overall.strongest_seat.player_count}P {seatName(overall.strongest_seat.seat)}
                </strong>
                <span className="pill pill-win">{tr('{percent}% vs Format', { percent: signedDelta(overall.strongest_seat.delta_win_rate) })}</span>
              </div>
            )}
            {overall.weakest_seat && (
              <div className="position-banner-metric weakest-metric">
                <span className="banner-metric-label">{tr('Toughest Position:')}</span>
                <strong className="delta-neg">
                  {overall.weakest_seat.player_count}P {seatName(overall.weakest_seat.seat)}
                </strong>
                <span className="pill pill-loss">{tr('{percent}% vs Format', { percent: signedDelta(overall.weakest_seat.delta_win_rate) })}</span>
              </div>
            )}
          </Inset>
        </div>
      )}

      <ScrollTable label={tr('Seats')}>
        <table className="leaderboard-table data-table position-seat-table">
          <caption className="visually-hidden">{tr('Position and turn order win rates and placement breakdown for {format}', { format: data?.name ?? tr('Player') })}</caption>
          <thead>
            <tr>
              <th scope="col">{tr('Turn Order')}</th>
              <th scope="col">{tr('Games')}</th>
              <th scope="col">{tr('Wins')}</th>
              <th scope="col">{tr('Draws')}</th>
              <th scope="col">{tr('Win %')}</th>
              <th scope="col">{tr('Δ vs Format')}</th>
              <th scope="col">{tr('Avg Culture')}</th>
              <th scope="col">{tr('Finishing Distribution (1st / 2nd / 3rd / 4th)')}</th>
            </tr>
          </thead>
          <tbody>
            <Waiting load={state} what="the position statistics" form="row" colSpan={8} />
            {data !== null && groups.length === 0 && (
              <tr>
                <td colSpan={8} className="cell-empty">
                  {tr('No recorded games in this format.')}
                </td>
              </tr>
            )}
            {groups.map((group) => (
              <Fragment key={group.player_count}>
                <tr className="format-group-row">
                  <td colSpan={8} className="format-group-cell">
                    <strong>{tr('{count}-Player Tables', { count: group.player_count })}</strong>
                    <span className="group-meta">
                      {' '}— {counted(group.total_games, 'game')} · {counted(group.total_wins, 'win')}
                      {group.total_draws > 0 ? ` · ${counted(group.total_draws, 'draw')}` : ''}
                      {' '}{tr('({percent}% win rate) · Avg Culture: {culture}', { percent: group.win_rate.toFixed(1), culture: averageCulture(group.avg_culture) })}
                    </span>
                  </td>
                </tr>
                {group.seats.map((row) => {
                  const deltaClass = seatDeltaClass(row.delta_win_rate);
                  return (
                    <tr key={`${group.player_count}-${row.seat}`}>
                      <td className="seat-cell">
                        <strong>{seatName(row.seat)}</strong>
                      </td>
                      <td>{row.games}</td>
                      <td>{row.wins}</td>
                      <td>{row.draws}</td>
                      <td>
                        <strong>{row.games > 0 ? `${row.win_rate.toFixed(1)}%` : '—'}</strong>
                      </td>
                      <td>
                        {row.games > 0 ? (
                          <span className={`seat-delta-badge ${deltaClass}`}>
                            {signedDelta(row.delta_win_rate)}%
                          </span>
                        ) : (
                          '—'
                        )}
                      </td>
                      <td className="cell-culture">
                        {row.games > 0 ? averageCulture(row.avg_culture) : '—'}
                      </td>
                      <td className="places-cell">
                        <div className="places-bars">
                          {row.places.map((p) => (
                            <span
                              key={p.place}
                              className={`pill ${PLACE_TONES[p.place] ?? ''}`}
                              title={tr('{place} place: {count} times ({percent}%)', { place: ordinal(p.place), count: p.count, percent: p.rate.toFixed(1) })}
                            >
                              <span className="pill-place">{p.place}:</span> {p.count}{' '}
                              <span className="pill-pct">({p.rate.toFixed(0)}%)</span>
                            </span>
                          ))}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </Fragment>
            ))}
          </tbody>
        </table>
      </ScrollTable>
    </Panel>
  );
}


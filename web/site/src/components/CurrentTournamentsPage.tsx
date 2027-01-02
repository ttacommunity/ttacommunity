/** Current tournaments: those taking players and those under way, or the players of the one the address names (?t=). */
import { tr } from '@ttac/shared/i18n';
import PageHeader from '@ttac/shared/PageHeader';
import { currentTournament, currentTournaments, myCurrentTournaments, type CurrentTournament, type CurrentTournamentPlayer, type MyCurrentTournaments } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import SortHeader, { alignClass, useSort } from '@ttac/shared/SortHeader';
import { statusClass } from '@ttac/shared/status';
import { browserStorage } from '@ttac/shared/storage';
import { formatDate, formatInstant, viewerZone } from '@ttac/shared/time';
import { count } from '@ttac/shared/numbers';
import { useEffect, useRef, useState } from 'react';
import { seemsSignedIn } from '../lib/account';
import { ACTIVE_DAYS, cgeHref, cgeTournamentParam, currentHref, currentParts, FEATURE, myGroupHref, myPlace, placesShown, playersNamed, playersText, seasonText, statusText } from '../lib/current-tournaments';
import { COUNTED_COLUMNS, loadChips, outText, withChips, type CountedPlayer } from '../lib/chips';
import { withSession } from '../lib/features';
import { monthName } from '../lib/leaderboard-view';
import { stateTone } from '../lib/progress';
import { CashbackCell, ChipsCell, InPlayCell } from './ChipCells';
import CatalogueButton from './CatalogueButton';
import FeaturePage from './FeaturePage';
import FindMe, { useMyPlayer, useOwnRow, type RowRef } from './FindMe';
import Message from './Message';
import MetricCard, { MetricGrid } from './MetricCard';
import Panel from './Panel';
import Panels from './Panels';
import PlayerLink from './PlayerLink';
import PlayerSearch from './PlayerSearch';
import ScrollTable from './ScrollTable';
import SignInNote from './SignInNote';
import { useFound, useLoad } from './useLoad';
import { usePaged } from './usePaged';
import ViewBar from './ViewBar';
import Waiting from './Waiting';
import './TournamentGames.css';
import './TournamentSeries.css';

/** CurrentTournamentsPage shows either page to whoever sees the feature. */
export default function CurrentTournamentsPage({ apiUrl }: { apiUrl: string }) {
  const [id] = useState(() => cgeTournamentParam(new URLSearchParams(window.location.search)));
  return (
    <FeaturePage apiUrl={apiUrl} feature={FEATURE}>
      {(fetchFn) => (id === null ? <CurrentList apiUrl={apiUrl} fetchFn={fetchFn} /> : <CurrentDetail apiUrl={apiUrl} fetchFn={fetchFn} id={id} />)}
    </FeaturePage>
  );
}

/** useMine is which of the tournaments the signed-in player is in, null until known and for anyone not signed in; the pages work without it. */
function useMine(apiUrl: string): MyCurrentTournaments | null {
  const [mine, setMine] = useState<MyCurrentTournaments | null>(null);
  useEffect(() => {
    if (!seemsSignedIn(browserStorage())) return;
    let alive = true;
    myCurrentTournaments(apiUrl, withSession)
      .then((m) => alive && setMine(m))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [apiUrl]);
  return mine;
}

/** CurrentList is every tournament not over, in its two parts, asking a reader whose tournaments are not known to sign in or connect CGE. */
function CurrentList({ apiUrl, fetchFn }: { apiUrl: string; fetchFn: typeof fetch }) {
  const load = useLoad('current', () => currentTournaments(apiUrl, fetchFn));
  const mine = useMine(apiUrl);
  const [all, setAll] = useState(false);
  if (load.kind !== 'ready') return <Waiting load={load} what="the tournaments" />;
  const { taking, underWay, quiet } = currentParts(load.data, all, new Date());
  return (
    <>
      <PageHeader
        title={tr('Current tournaments')}
        subtitle={
          <>
            {tr("The tournaments on CGE's tournaments website taking players now, and those under way. Choose one to see who plays in it.")}
            {!seemsSignedIn(browserStorage()) && <SignInNote inHeader text="<1>Sign in</1> to see your tournaments." />}
            {mine?.linked === false && <SignInNote inHeader text="To see which of these you are in, <1>connect your CGE account</1>." />}
          </>
        }
      />
      <Panels>
        <Panel title={tr('Taking players')}>
          <CurrentTable list={taking} mine={mine} label={tr('Taking players')} empty={tr('No tournament is taking players now.')} />
        </Panel>
        <Panel
          title={tr('Under way')}
          aside={
            quiet > 0 && (
              <Segmented
                label={tr('Tournaments between stages')}
                options={[
                  { value: 'active', label: tr('Active'), tooltip: tr('Between stages only with a game in the last {days} days', { days: ACTIVE_DAYS }) },
                  { value: 'all', label: tr('All') },
                ]}
                value={all ? 'all' : 'active'}
                onChange={(v) => setAll(v === 'all')}
              />
            )
          }
        >
          <CurrentTable list={underWay} mine={mine} label={tr('Under way')} empty={tr('No tournament is under way now.')} states />
        </Panel>
      </Panels>
    </>
  );
}

/** CurrentTable lists tournaments, each leading to its players, with how many wait for a place or, with states, where each stands; for a reader with a CGE account, a column says how they are in each. */
function CurrentTable({ list, mine, label, empty, states = false }: { list: CurrentTournament[]; mine: MyCurrentTournaments | null; label: string; empty: string; states?: boolean }) {
  if (list.length === 0) return <Message form="inline">{empty}</Message>;
  const linked = mine?.linked === true;
  return (
    <ScrollTable label={label}>
      <table className="leaderboard-table">
        <caption className="visually-hidden">{label}</caption>
        <thead>
          <tr>
            <th scope="col">{tr('Tournament')}</th>
            {linked && <th scope="col">{tr('Your status')}</th>}
            <th scope="col" className={alignClass('end')}>{tr('Players')}</th>
            {!states && <th scope="col" className={alignClass('end')}>{tr('Waiting')}</th>}
            {states && <th scope="col">{tr('Status')}</th>}
            <th scope="col">CGE</th>
          </tr>
        </thead>
        <tbody>
          {list.map((t) => {
            const place = myPlace(t, mine);
            return (
              <tr key={t.cge_tournament} className={place === null ? undefined : 'row-chosen'}>
                <td>
                  <a href={currentHref(t)}>{t.name}</a>
                  <div className="cell-muted">{seasonText(t)}</div>
                </td>
                {linked && (
                  <td className="cell-nowrap">
                    {place === null ? '—' : <span className={statusClass(place.tone)}>{place.text}</span>}
                  </td>
                )}
                <td className={`${alignClass('end')} cell-nowrap`}>{playersText(t)}</td>
                {!states && <td className={alignClass('end')}>{t.waiting === null ? '—' : count(t.waiting)}</td>}
                {states && (
                  <td className="cell-nowrap">
                    <span className={statusClass(stateTone(t.state))}>{statusText(t)}</span>
                  </td>
                )}
                <td className="cell-nowrap">
                  <a href={cgeHref(t.cge_tournament)} target="_blank" rel="noopener noreferrer" className="cge-link">
                    CGE ↗
                  </a>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </ScrollTable>
  );
}

/** MyPlace says how the reader is in a tournament, with a link to their group once they have one. */
function MyPlace({ text, group }: { text: string; group: string | null }) {
  return (
    <>
      {text}
      {group !== null && (
        <>
          {' · '}
          <a href={group}>{tr('Your group')}</a>
        </>
      )}
    </>
  );
}

/** CurrentDetail is one tournament with the players of its latest stage, narrowed by one search. */
function CurrentDetail({ apiUrl, fetchFn, id }: { apiUrl: string; fetchFn: typeof fetch; id: number }) {
  const mine = useMine(apiUrl);
  const me = useMyPlayer(apiUrl);
  const { row, find } = useOwnRow();
  const [asks, setAsks] = useState(0);
  const [search, setSearch] = useState('');
  const load = useFound(String(id), async () => {
    const got = await currentTournament(apiUrl, id, fetchFn);
    const { slug, season } = got.tournament;
    return { ...got, chips: slug !== null && season?.chips === true ? await loadChips(apiUrl, slug, season.label) : null };
  });
  const name = load.kind === 'ready' ? load.data.tournament.name : null;
  useEffect(() => {
    if (name !== null) document.title = tr('{name} - Current tournaments | Through the Ages', { name });
  }, [name]);
  if (load.kind === 'missing') {
    return (
      <Message>
        {tr('This tournament is over, or CGE does not list it.')} <a href={currentHref()}>{tr('Current tournaments')}</a>
      </Message>
    );
  }
  if (load.kind !== 'ready') return <Waiting load={load} what="this tournament" />;
  const { tournament: t, ratings_month: month, players, chips } = load.data;
  const zone = viewerZone();
  const uncounted = (list: CurrentTournamentPlayer[]): CountedPlayer[] => list.map((p) => ({ ...p, counted: null }));
  const waiting = uncounted(players.filter((p) => p.waiting));
  const { playing, out: eliminated } =
    chips === null
      ? { playing: uncounted(players.filter((p) => !p.waiting && p.eliminated_in === null)), out: uncounted(players.filter((p) => p.eliminated_in !== null)) }
      : withChips(players, chips, t.stage);
  const wentOut = eliminated.find((p) => p.counted !== null && p.name === me)?.eliminated_in ?? null;
  const place = wentOut === null ? (myPlace(t, mine)?.text ?? null) : tr('Eliminated in {stage}', { stage: wentOut });
  const listed = [...players, ...eliminated].some((p) => p.known && p.name === me);
  const names = [...new Set([...playing, ...waiting, ...eliminated].map((p) => p.name))].map((name) => ({ name }));
  const own: Own = { name: me, row, asks };
  const findMe = () => {
    setAsks(asks + 1);
    if (!listed) return;
    setSearch('');
    find();
  };
  return (
    <>
      <PageHeader
        back={{ href: currentHref(), label: tr('Current tournaments') }}
        title={t.name}
        outside={[{ href: cgeHref(t.cge_tournament), label: 'CGE' }]}
        subtitle={place === null ? undefined : <MyPlace text={place} group={myGroupHref(t, mine, me)} />}
      >
        {t.slug !== null && <CatalogueButton slug={t.slug} />}
        <div className="detail-meta-grid">
          <MetricGrid compact>
            <MetricCard label={tr('Status')} value={statusText(t)} tone="gold" words />
            {t.stage !== null && <MetricCard label={tr('Season')} value={seasonText(t)} tone="gold" words />}
            {t.joined !== null && <MetricCard label={placesShown(t) === null ? tr('Joined') : tr('Joined / places')} value={playersText(t)} tone="gold" />}
            {t.waiting !== null && t.waiting > 0 && <MetricCard label={tr('Waiting')} value={count(t.waiting)} tone="gold" />}
            {t.started_at !== null && <MetricCard label={tr('Started')} value={formatDate(t.started_at, zone)} tone="gold" words />}
          </MetricGrid>
        </div>
      </PageHeader>
      <Panels>
        {names.length > 0 && (
          <ViewBar
            actions={
              <>
                <PlayerSearch players={names} value={search} onChange={setSearch} />
                <FindMe player={me} onFind={findMe} note={asks > 0 && !listed ? tr('You are not in this tournament.') : undefined} />
              </>
            }
          />
        )}
        <Panel
          title={tr('Players')}
          subtitle={
            <>
              {chips !== null && `${tr('Chips are worked out every night from the games finished by then.')} `}
              {month !== null && `${tr('Ranks and ratings are the {month} ratings.', { month: monthName(month.slice(0, 7)) })} `}
              {tr("As CGE's tournaments website had it on {time}.", { time: formatInstant(t.asked_at, zone) })}
            </>
          }
        >
          {t.joined === null ? (
            <Message form="inline">{tr("This stage's players have not been read from CGE.")}</Message>
          ) : (
            <PlayersTable players={playing} search={search} own={own} chips={chips !== null} />
          )}
        </Panel>
        {waiting.length > 0 && (
          <Panel title={tr('Waiting for a place')} subtitle={tr('In the order they get a free place.')}>
            <PlayersTable players={waiting} search={search} own={own} of="waiting" />
          </Panel>
        )}
        {eliminated.length > 0 && (
          <Panel
            title={tr('Eliminated')}
            subtitle={t.state === 'between_stages' && t.started_at === null ? tr('Players who went out in the last stage are added once the next one starts.') : undefined}
          >
            <PlayersTable players={eliminated} search={search} own={own} of="eliminated" chips={chips !== null} />
          </Panel>
        )}
      </Panels>
    </>
  );
}

/** Own is the reader's own player (null for none), the ref for their row, and how many times they asked to be taken to it. */
interface Own {
  name: string | null;
  row: RowRef;
  asks: number;
}

/** PlayersTable lists the players the search finds with their monthly rank and ratings, and with chips theirs, those playing with the most first, in the order given until a column is chosen; the reader's own row is marked, and its page shown when they ask for it. */
function PlayersTable({ players, search, own, of = 'playing', chips = false }: { players: CountedPlayer[]; search: string; own: Own; of?: 'playing' | 'waiting' | 'eliminated'; chips?: boolean }) {
  const [rows, sort, onSort] = useSort(players, COUNTED_COLUMNS, of !== 'playing' ? null : chips ? { col: 'chips', desc: true } : { col: 'rank', desc: false });
  const found = playersNamed(rows, search);
  const [page, pager, goTo] = usePaged(found, `${sort?.col}-${sort?.desc}-${search}`, 'players');
  const isOwn = (p: CountedPlayer) => p.known && p.name === own.name;
  const ownAt = found.findIndex(isOwn);
  const answered = useRef(own.asks);
  useEffect(() => {
    if (answered.current === own.asks) return;
    answered.current = own.asks;
    if (ownAt >= 0) goTo(ownAt);
  }, [own.asks, ownAt, goTo]);
  const label = { playing: tr('Players'), waiting: tr('Waiting for a place'), eliminated: tr('Eliminated') }[of];
  if (players.length === 0) return <Message form="inline">{tr('Nobody has joined yet.')}</Message>;
  if (found.length === 0) return <Message form="inline">{tr('No player here matches “{search}”.', { search: search.trim() })}</Message>;
  const rankHeader = <SortHeader col="rank" sort={sort} onSort={onSort} align="end">{tr('Rank')}</SortHeader>;
  const rankCell = (p: CountedPlayer) => <td className={alignClass('end')}>{p.list === null ? '—' : count(p.list.rank)}</td>;
  return (
    <>
      <ScrollTable label={label}>
        <table className={chips ? 'leaderboard-table many-columns' : 'leaderboard-table'}>
          <caption className="visually-hidden">{label}</caption>
          <thead>
            <tr>
              {chips && <SortHeader col="chips" sort={sort} onSort={onSort} align="end">{tr('Chips')}</SortHeader>}
              {!chips && rankHeader}
              <SortHeader col="player" sort={sort} onSort={onSort}>{tr('Player')}</SortHeader>
              {chips && of === 'playing' && <SortHeader col="in_play" sort={sort} onSort={onSort} align="end" hint={tr('What a player whose game is still going paid to play it, and the prize pool the table plays for.')}>{tr('In play')}</SortHeader>}
              {chips && of === 'playing' && <SortHeader col="cashback" sort={sort} onSort={onSort} align="end" hint={tr('Earned in the games so far and not paid out yet. It joins the chips when the tournament pays it.')}>{tr('Cashback')}</SortHeader>}
              {chips && of === 'eliminated' && <th scope="col">{tr('Eliminated in')}</th>}
              {chips && rankHeader}
              <SortHeader col="c_rating" sort={sort} onSort={onSort} align="end">{tr('C-Rating')}</SortHeader>
              <SortHeader col="rating" sort={sort} onSort={onSort} align="end">{tr('Rating')}</SortHeader>
              {!chips && of === 'eliminated' && <th scope="col">{tr('Eliminated in')}</th>}
            </tr>
          </thead>
          <tbody>
            {page.map((p) => (
              <tr key={p.name} ref={isOwn(p) ? own.row : undefined} className={isOwn(p) ? 'row-chosen' : undefined}>
                {chips ? <ChipsCell p={p.counted} /> : rankCell(p)}
                <td>{p.known ? <PlayerLink name={p.name} /> : p.name}</td>
                {chips && of === 'playing' && <InPlayCell p={p.counted} />}
                {chips && of === 'playing' && <CashbackCell p={p.counted} />}
                {chips && of === 'eliminated' && (
                  <td className="cell-nowrap">
                    {p.eliminated_in}
                    {p.counted !== null && p.counted.out !== null && <div className="muted">{outText(p.counted.out)}</div>}
                  </td>
                )}
                {chips && rankCell(p)}
                <td className={alignClass('end')}>{p.list === null ? '—' : Math.round(p.list.c_rating)}</td>
                <td className={alignClass('end')}>{p.list === null ? '—' : Math.round(p.list.rating)}</td>
                {!chips && of === 'eliminated' && <td className="cell-nowrap">{p.eliminated_in}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      {pager}
    </>
  );
}

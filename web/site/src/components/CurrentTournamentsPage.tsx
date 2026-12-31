/** Current tournaments: those taking players and those under way, or the players of the one the address names (?t=). */
import { tr } from '@ttac/shared/i18n';
import PageHeader from '@ttac/shared/PageHeader';
import { currentTournament, currentTournaments, type CurrentTournament, type CurrentTournamentPlayer } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import SortHeader, { alignClass, useSort } from '@ttac/shared/SortHeader';
import { statusClass } from '@ttac/shared/status';
import { formatDate, formatInstant, viewerZone } from '@ttac/shared/time';
import { count } from '@ttac/shared/numbers';
import { useState } from 'react';
import { catalogueHref } from '../lib/catalogue-view';
import { ACTIVE_DAYS, cgeHref, cgeTournamentParam, currentHref, currentParts, FEATURE, PLAYER_COLUMNS, playersText } from '../lib/current-tournaments';
import { monthName } from '../lib/leaderboard-view';
import { stateLabel, stateTone } from '../lib/progress';
import FeaturePage from './FeaturePage';
import Message from './Message';
import MetricCard, { MetricGrid } from './MetricCard';
import Panel from './Panel';
import Panels from './Panels';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import { useFound, useLoad } from './useLoad';
import { usePaged } from './usePaged';
import Waiting from './Waiting';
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

/** CurrentList is every tournament not over, in its two parts. */
function CurrentList({ apiUrl, fetchFn }: { apiUrl: string; fetchFn: typeof fetch }) {
  const load = useLoad('current', () => currentTournaments(apiUrl, fetchFn));
  const [all, setAll] = useState(false);
  if (load.kind !== 'ready') return <Waiting load={load} what="the tournaments" />;
  const { taking, underWay, quiet } = currentParts(load.data, all, new Date());
  return (
    <>
      <PageHeader title={tr('Current tournaments')} subtitle={tr("The tournaments on CGE's tournaments website taking players now, and those under way. Choose one to see who plays in it.")} />
      <Panels>
        <Panel title={tr('Taking players')}>
          <CurrentTable list={taking} label={tr('Taking players')} empty={tr('No tournament is taking players now.')} />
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
          <CurrentTable list={underWay} label={tr('Under way')} empty={tr('No tournament is under way now.')} states />
        </Panel>
      </Panels>
    </>
  );
}

/** CurrentTable lists tournaments, each leading to its players, with how many wait for a place or, with states, where CGE says each stands. */
function CurrentTable({ list, label, empty, states = false }: { list: CurrentTournament[]; label: string; empty: string; states?: boolean }) {
  if (list.length === 0) return <Message form="inline">{empty}</Message>;
  return (
    <ScrollTable label={label}>
      <table className="leaderboard-table">
        <caption className="visually-hidden">{label}</caption>
        <thead>
          <tr>
            <th scope="col">{tr('Tournament')}</th>
            <th scope="col" className={alignClass('end')}>{tr('Players')}</th>
            {!states && <th scope="col" className={alignClass('end')}>{tr('Waiting')}</th>}
            <th scope="col" className={alignClass('end')}>{tr('Stage')}</th>
            {states && <th scope="col">{tr('Status')}</th>}
          </tr>
        </thead>
        <tbody>
          {list.map((t) => (
            <tr key={t.cge_tournament}>
              <td>
                <a href={currentHref(t.cge_tournament)}>{t.name}</a>
              </td>
              <td className={`${alignClass('end')} cell-nowrap`}>{playersText(t)}</td>
              {!states && <td className={alignClass('end')}>{t.waiting === null ? '—' : count(t.waiting)}</td>}
              <td className={alignClass('end')}>{t.stage ?? '—'}</td>
              {states && (
                <td className="cell-nowrap">
                  <span className={statusClass(stateTone(t.state))}>{stateLabel(t.state)}</span>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </ScrollTable>
  );
}

/** CurrentDetail is one tournament with the players of its latest stage. */
function CurrentDetail({ apiUrl, fetchFn, id }: { apiUrl: string; fetchFn: typeof fetch; id: number }) {
  const load = useFound(String(id), () => currentTournament(apiUrl, id, fetchFn));
  if (load.kind === 'missing') {
    return (
      <Message>
        {tr('This tournament is over, or CGE does not list it.')} <a href={currentHref()}>{tr('Current tournaments')}</a>
      </Message>
    );
  }
  if (load.kind !== 'ready') return <Waiting load={load} what="this tournament" />;
  const { tournament: t, ratings_month: month, players } = load.data;
  const zone = viewerZone();
  const waiting = players.filter((p) => p.waiting);
  return (
    <>
      <PageHeader
        back={{ href: currentHref(), label: tr('Current tournaments') }}
        title={t.name}
        subtitle={
          <>
            {t.slug !== null && (
              <>
                <a href={catalogueHref(t.slug)}>{tr('Champions, seasons and games')}</a> ·{' '}
              </>
            )}
            <a href={cgeHref(t.cge_tournament)}>{tr("On CGE's tournaments website")}</a>
          </>
        }
      >
        <div className="detail-meta-grid">
          <MetricGrid compact>
            <MetricCard label={tr('Status')} value={t.state === 'preparing' ? tr('Taking players') : stateLabel(t.state)} tone="gold" words />
            {t.stage !== null && <MetricCard label={tr('Stage')} value={count(t.stage)} tone="gold" />}
            {t.joined !== null && <MetricCard label={t.places === null ? tr('Joined') : tr('Joined / places')} value={playersText(t)} tone="gold" />}
            {t.waiting !== null && t.waiting > 0 && <MetricCard label={tr('Waiting')} value={count(t.waiting)} tone="gold" />}
            {t.started_at !== null && <MetricCard label={tr('Started')} value={formatDate(t.started_at, zone)} tone="gold" words />}
          </MetricGrid>
        </div>
      </PageHeader>
      <Panels>
        <Panel
          title={tr('Players')}
          subtitle={
            <>
              {month !== null && `${tr('Ranks and ratings are the {month} ratings.', { month: monthName(month.slice(0, 7)) })} `}
              {tr("As CGE's tournaments website had it on {time}.", { time: formatInstant(t.asked_at, zone) })}
            </>
          }
        >
          {t.joined === null ? (
            <Message form="inline">{tr("This stage's players have not been read from CGE.")}</Message>
          ) : (
            <PlayersTable players={players.filter((p) => !p.waiting)} />
          )}
        </Panel>
        {waiting.length > 0 && (
          <Panel title={tr('Waiting for a place')} subtitle={tr('In the order they get a free place.')}>
            <PlayersTable players={waiting} waiting />
          </Panel>
        )}
      </Panels>
    </>
  );
}

/** PlayersTable lists players with their monthly rank and ratings, in the order given until a column is chosen. */
function PlayersTable({ players, waiting = false }: { players: CurrentTournamentPlayer[]; waiting?: boolean }) {
  const [rows, sort, onSort] = useSort(players, PLAYER_COLUMNS, waiting ? null : { col: 'rank', desc: false });
  const [page, pager] = usePaged(rows, `${sort?.col}-${sort?.desc}`, 'players');
  const label = waiting ? tr('Waiting for a place') : tr('Players');
  if (players.length === 0) return <Message form="inline">{tr('Nobody has joined yet.')}</Message>;
  return (
    <>
      <ScrollTable label={label}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{label}</caption>
          <thead>
            <tr>
              <SortHeader col="rank" sort={sort} onSort={onSort} align="end">{tr('Rank')}</SortHeader>
              <SortHeader col="player" sort={sort} onSort={onSort}>{tr('Player')}</SortHeader>
              <SortHeader col="c_rating" sort={sort} onSort={onSort} align="end">{tr('C-Rating')}</SortHeader>
              <SortHeader col="rating" sort={sort} onSort={onSort} align="end">{tr('Rating')}</SortHeader>
            </tr>
          </thead>
          <tbody>
            {page.map((p) => (
              <tr key={p.name}>
                <td className={alignClass('end')}>{p.list === null ? '—' : count(p.list.rank)}</td>
                <td>{p.known ? <PlayerLink name={p.name} /> : p.name}</td>
                <td className={alignClass('end')}>{p.list === null ? '—' : Math.round(p.list.c_rating)}</td>
                <td className={alignClass('end')}>{p.list === null ? '—' : Math.round(p.list.rating)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      {pager}
    </>
  );
}

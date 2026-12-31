/** The page of a stage of one of CGE's tournaments: its players in tabs by where they stand, each with their timeouts, and a button that reads them again. */
import { Fragment, useEffect, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { ColumnNote } from '@ttac/shared/Tip';
import type { Load } from '@ttac/shared/load';
import type { Sort } from '@ttac/shared/sort';
import { statusClass } from '@ttac/shared/status';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { firstError, loadOf, type AdminMe } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { PLAYER_COLUMNS, STAGE_STATES, STATUS_LABELS, fetchLine, fetchOfStage, playerTabs, stageParam, timeoutShare, tournamentHref, tournamentParam, unknownPlayers, unknownRecord, type PlayerRow, type PlayerTab, type StagePlayers } from '../lib/cge-sign-ups';
import { playerTags, timeoutsNote } from '../lib/seeding';
import AdminCard from './AdminCard';
import AdminPage from './AdminPage';
import AdminTable from './AdminTable';
import SaveBar from './SaveBar';
import { useCgeFetch } from './useCgeFetch';
import './AdminApp.css';

/** CgeStagePage loads who is signed in and the stage the address names (?t= and stage=), again while a read is going. */
export default function CgeStagePage() {
  const [me, setMe] = useState<Load<AdminMe>>({ kind: 'loading' });
  const [data, setData] = useState<Load<StagePlayers>>({ kind: 'loading' });
  // The address is read once mounted: the page is prerendered, where there is no window.
  const load = async () => {
    const search = new URLSearchParams(window.location.search);
    const [tournament, stage] = [tournamentParam(search), stageParam(search)];
    if (tournament === null || stage === null) {
      setData({ kind: 'error', message: "This address names no stage of CGE's tournaments. Go back to the Sign-ups tab." });
      return;
    }
    setData(loadOf(await req.send<StagePlayers>(req.cgeSignUpPlayers(tournament, stage))));
  };
  useEffect(() => {
    void req.send<AdminMe>(req.me).then((r) => setMe(loadOf(r)));
    void load();
  }, []);
  const running = data.kind === 'ready' && data.data.running;
  const { saving, fetch } = useCgeFetch(load, running);
  const zone = viewerZone();

  return (
    <AdminPage me={me} current="signups" loading={data.kind === 'loading'} error={firstError(me, data)}>
      {data.kind === 'ready' && (
        <>
          <PageHeader
            id="page-title"
            back={{ href: tournamentHref(data.data.tournament.cge_tournament), label: data.data.tournament.name }}
            title={`${data.data.tournament.name}, stage ${data.data.stage.stage}`}
            subtitle={`CGE has the stage as ${STAGE_STATES[data.data.stage.state].label.toLowerCase()}.`}
          />
          <AdminCard label="When the sign-ups were read">
            <p className="muted">
              Nothing here changes anything on CGE's tournaments website: invite, accept and remove players there, then
              press Fetch now.
            </p>
            <div className="format-bar">
              <span>
                {data.data.stage.players_read_at !== undefined && `Players read ${formatInstant(data.data.stage.players_read_at, zone)}. `}
                {fetchLine(running, [data.data.tournament.asked_at], zone)}
              </span>
              <div className="format-bar-actions">
                <SaveBar save={saving}>
                  <button type="button" className="btn-antique" disabled={running} onClick={() => void fetch(fetchOfStage(data.data.tournament.cge_tournament, data.data.stage))}>
                    Fetch now
                  </button>
                </SaveBar>
              </div>
            </div>
          </AdminCard>
          <Players data={data.data} zone={zone} />
        </>
      )}
    </AdminPage>
  );
}

/** Players is the stage's players in their tabs; the address's hash opens one. */
function Players({ data, zone }: { data: StagePlayers; zone: string }) {
  const [hash, choose] = useHash();
  const tabs = playerTabs(data.players);
  const chosen = tabs.find((t) => `#${t.value}` === hash)?.value ?? null;
  return (
    <SubTabs
      name="The stage's players"
      label="Players who"
      chosen={chosen}
      onChoose={choose}
      tabs={tabs.map((t) => ({ value: t.value, label: `${t.label} (${t.rows.length})`, panel: <PlayersTable tab={t.value} rows={t.rows} series={data.series} zone={zone} /> }))}
    />
  );
}

/** What each tab says above its table: who it lists and in what order. */
const ABOUT: Record<PlayerTab, string> = {
  joined: 'Those who time out of the largest share of their games come first.',
  waiting: 'In the order CGE gives them a free slot.',
  unanswered: 'Invited with no answer yet, and those who asked to join and wait for the organiser.',
  out: 'Declined, blocked or not taking part. Only admins and organisers see them.',
};

/** PlayersTable lists a tab's players with their timeouts in 12 months and, for one of our tournaments (series), in its every season: the joined worst first, the others in CGE's order until a column is chosen. */
function PlayersTable({ tab, rows, series, zone }: { tab: PlayerTab; rows: PlayerRow[]; series: string | undefined; zone: string }) {
  const first: Sort<keyof typeof PLAYER_COLUMNS> = tab === 'joined' ? { col: 'timeouts', desc: true } : null;
  const [shown, sort, sortBy] = useSort(rows, PLAYER_COLUMNS, first);
  const unknown = unknownPlayers(rows);
  const stands = tab === 'unanswered' || tab === 'out';
  if (rows.length === 0) {
    return (
      <AdminCard label="Players">
        <p className="muted">CGE lists nobody here.</p>
      </AdminCard>
    );
  }
  return (
    <AdminCard label="Players">
      {unknown.length > 0 && (
        <p>
          Unknown, with no games here in 12 months ({unknown.length}): {unknown.join(', ')}
        </p>
      )}
      <p className="muted">{ABOUT[tab]}</p>
      {series === undefined && <p className="muted">CGE's tournament is not tied to one of ours yet, so only the last 12 months are counted, not its earlier seasons.</p>}
      <AdminTable caption="The players, with their timeouts">
        <thead>
          <tr>
            {tab === 'waiting' && (
              <SortHeader col="place" sort={sort} onSort={sortBy}>
                Slot
              </SortHeader>
            )}
            <SortHeader col="player" sort={sort} onSort={sortBy}>
              Player
            </SortHeader>
            {stands && (
              <SortHeader col="stands" sort={sort} onSort={sortBy}>
                Stands
              </SortHeader>
            )}
            <SortHeader col="timeouts" sort={sort} onSort={sortBy} hint="Games timed out of, out of those played">
              Timeouts, 12 months
            </SortHeader>
            {series !== undefined && (
              <SortHeader col="tournament" sort={sort} onSort={sortBy} hint={`Out of their games in every season of ${series}`}>
                Timeouts, tournament
              </SortHeader>
            )}
            <SortHeader col="since" sort={sort} onSort={sortBy}>
              Since
            </SortHeader>
          </tr>
        </thead>
        <tbody>
          {shown.map((p) => (
            <tr key={p.place}>
              {tab === 'waiting' && <td>{p.place}</td>}
              <th scope="row">
                {p.name}
                {unknownRecord(p) && (
                  <>
                    {' '}
                    <span className={statusClass('muted')}>Unknown</span>
                  </>
                )}
                {playerTags(p).map((t) => (
                  <Fragment key={t.label}>
                    {' '}
                    <span className={statusClass(t.tone)}>{t.label}</span>
                  </Fragment>
                ))}
                <ColumnNote note={timeoutsNote(p.timeouts)} label={`Where ${p.name} timed out`} />
                {p.notes.map((n) => (
                  <span key={n} className="row-detail muted">
                    {n}
                  </span>
                ))}
              </th>
              {stands && <td>{STATUS_LABELS[p.status]}</td>}
              <td>{timeoutShare(p.timed_out, p.games)}</td>
              {series !== undefined && <td>{timeoutShare(p.tournament_timed_out, p.tournament_games)}</td>}
              <td>{formatInstant(p.changed_at, zone)}</td>
            </tr>
          ))}
        </tbody>
      </AdminTable>
    </AdminCard>
  );
}

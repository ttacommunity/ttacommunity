/** The page of one of CGE's tournaments: its stages, the latest first, each with its players by where they stand, a button that reads the tournament again, one that reads a past stage's players and a link that seeds the stage taking players. */
import { useEffect, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import type { Load } from '@ttac/shared/load';
import { statusClass } from '@ttac/shared/status';
import { formatDate, formatInstant, viewerZone } from '@ttac/shared/time';
import { firstError, loadOf, type AdminMe } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { STAGE_STATES, fetchLine, fetchesPast, seedingHref, seedsFrom, stagesShown, tournamentParam, tournamentStateLabel, type SignUpStages } from '../lib/cge-sign-ups';
import AdminCard from './AdminCard';
import AdminPage from './AdminPage';
import AdminTable from './AdminTable';
import { CountCells, CountHeaders } from './CgeSignUpCounts';
import CgeSignUpPlayersSheet from './CgeSignUpPlayersSheet';
import SaveBar from './SaveBar';
import { useCgeFetch } from './useCgeFetch';
import './AdminApp.css';

/** CgeSignUpsPage loads who is signed in and the tournament the address names (?t=), again while a read is going. */
export default function CgeSignUpsPage() {
  const [me, setMe] = useState<Load<AdminMe>>({ kind: 'loading' });
  const [data, setData] = useState<Load<SignUpStages>>({ kind: 'loading' });
  const [open, setOpen] = useState<{ stage: number; opener: HTMLElement } | null>(null);
  // The address is read once mounted: the page is prerendered, where there is no window.
  const load = async () => {
    const named = tournamentParam(new URLSearchParams(window.location.search));
    if (named === null) {
      setData({ kind: 'error', message: "This address names none of CGE's tournaments. Go back to the Sign-ups tab." });
      return;
    }
    setData(loadOf(await req.send<SignUpStages>(req.cgeSignUpStages(named))));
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
        <Stages data={data.data} zone={zone} running={running} saving={saving} fetch={fetch} onOpen={(stage, opener) => setOpen({ stage, opener })} />
      )}
      {data.kind === 'ready' && open !== null && (
        <CgeSignUpPlayersSheet tournament={data.data.tournament} stage={open.stage} opener={open.opener} onClose={() => setOpen(null)} />
      )}
    </AdminPage>
  );
}

interface StagesProps {
  data: SignUpStages;
  zone: string;
  running: boolean;
  saving: ReturnType<typeof useCgeFetch>['saving'];
  fetch: ReturnType<typeof useCgeFetch>['fetch'];
  onOpen: (stage: number, opener: HTMLElement) => void;
}

/** Stages is the tournament's header, its Fetch now and the table of its stages past planning. */
function Stages({ data, zone, running, saving, fetch, onOpen }: StagesProps) {
  const t = data.tournament;
  const { shown, planned } = stagesShown(data.stages);
  return (
    <>
      <PageHeader id="page-title" back={{ href: '/#signups', label: 'Sign-ups' }} title={t.name} subtitle={`CGE has it as ${tournamentStateLabel(t.state).toLowerCase()}.`} />
      <AdminCard id="cge-stages-heading" title="Stages">
        <p className="muted">
          A stage's number opens its players. Fetch now reads this tournament's stages from CGE again, and the players
          of those taking players. A past stage's players are read only when asked for: Fetch past. Seed opens the
          Seeding tab with the players who joined the stage taking players.
        </p>
        <div className="format-bar">
          <span>{fetchLine(running, [t.asked_at], zone)}</span>
          <div className="format-bar-actions">
            <SaveBar save={saving}>
              <button type="button" className="btn-antique" disabled={running} onClick={() => void fetch({ cge_tournament: t.cge_tournament })}>
                Fetch now
              </button>
            </SaveBar>
          </div>
        </div>
        {shown.length === 0 ? (
          <p className="muted">CGE lists no stage of this tournament past planning.</p>
        ) : (
          <AdminTable caption="The tournament's stages, the latest first, with their players by where each stands">
            <thead>
              <tr>
                <th scope="col">Stage</th>
                <th scope="col">State</th>
                <th scope="col">Started</th>
                <th scope="col">Finished</th>
                <CountHeaders counts="all" />
                <th scope="col">Players read</th>
                <th scope="col">
                  <span className="visually-hidden">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map((s) => (
                <tr key={s.stage}>
                  <th scope="row">
                    {s.players_read_at === undefined ? (
                      `Stage ${s.stage}`
                    ) : (
                      <button type="button" className="btn-text" onClick={(e) => onOpen(s.stage, e.currentTarget)}>
                        Stage {s.stage}
                      </button>
                    )}
                  </th>
                  <td>
                    <span className={statusClass(STAGE_STATES[s.state].tone)}>{STAGE_STATES[s.state].label}</span>
                  </td>
                  <td>{s.started_at === undefined ? '' : formatDate(s.started_at, zone)}</td>
                  <td>{s.finished_at === undefined ? '' : formatDate(s.finished_at, zone)}</td>
                  <CountCells stage={s} counts="all" />
                  <td>
                    {fetchesPast(s) ? (
                      <button
                        type="button"
                        className="btn-antique btn-compact"
                        disabled={running}
                        aria-label={`Fetch the players of stage ${s.stage}`}
                        onClick={() => void fetch({ cge_tournament: t.cge_tournament, stage: s.stage })}
                      >
                        Fetch past
                      </button>
                    ) : (
                      s.players_read_at !== undefined && formatInstant(s.players_read_at, zone)
                    )}
                  </td>
                  <td>
                    {seedsFrom(s) && (
                      <a className="btn-antique btn-compact" href={seedingHref(t.cge_tournament)} aria-label={`Seed the players who joined stage ${s.stage}`}>
                        Seed
                      </a>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </AdminTable>
        )}
        {planned > 0 && <p className="muted">CGE plans {planned} more {planned === 1 ? 'stage' : 'stages'}.</p>}
      </AdminCard>
    </>
  );
}

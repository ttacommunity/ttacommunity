/** The loaded data at a glance: games, players, and when they were last loaded; and the sync with CGE's API. */
import { useEffect, useState } from 'react';
import type { components } from '@ttac/shared/api';
import { count, counted } from '@ttac/shared/numbers';
import { formatDay, formatInstant, viewerZone } from '@ttac/shared/time';
import { adminDownload, exportFileName } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { sizeText } from '@ttac/shared/numbers';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import { useSave } from './useSave';
import AdminCard from './AdminCard';

type DataSummary = components['schemas']['DataSummary'];

/** POLL_MS is how often the card asks again while a sync is running. */
const POLL_MS = 10_000;

/** DataCard loads the summary and shows it, again every POLL_MS while a sync runs, warning when games sit in no tournament. */
export default function DataCard() {
  const [d, setD] = useState<DataSummary | null>(null);
  const [message, setMessage] = useState('');
  const saving = useSave();
  const takeExport = async () => {
    const done = 'Downloaded. The load job restores it: load restore <folder> (unzipped).';
    const r = await saving.run(() => adminDownload(req.exportPath), { done, working: 'Preparing the download…' });
    if (!r?.ok) return;
    const url = URL.createObjectURL(r.data);
    const a = document.createElement('a');
    a.href = url;
    a.download = exportFileName(new Date());
    a.click();
    URL.revokeObjectURL(url);
  };
  const load = () => req.send<DataSummary>(req.dataSummary).then((r) => (r.ok ? setD(r.data) : setMessage(r.message)));
  const startSync = async () => {
    const done = 'The sync started: it fetches from CGE, and rates and publishes if anything changed.';
    await saving.run(() => req.send<unknown>(req.startSync), { done, working: 'Starting the sync…' });
    await load();
  };
  useEffect(() => {
    void load();
  }, []);
  const syncing = d !== null && d.sync_running;
  useEffect(() => {
    if (!syncing) return;
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [syncing]);

  return (
    <AdminCard id="data-heading" title="Data">
      {message !== '' && <LoadNotice message={message} />}
      {d === null && message === '' && <p className="muted">Loading…</p>}
      {d !== null && (
        <>
          <dl className="data-facts">
            <div>
              <dt>Games played</dt>
              <dd>{count(d.games)}</dd>
            </div>
            <div>
              <dt>Never played</dt>
              <dd>{count(d.never_played)}</dd>
            </div>
            <div>
              <dt>Players</dt>
              <dd>{count(d.players)}</dd>
            </div>
            <div>
              <dt>Latest game</dt>
              <dd>{d.latest_game === null ? 'None' : formatDay(d.latest_game)}</dd>
            </div>
            <div>
              <dt>Last loaded</dt>
              <dd>
                {d.last_load === null
                  ? 'Never'
                  : formatInstant(d.last_load, viewerZone())}
                {d.last_load_refused > 0 && <span className="muted"> · {count(d.last_load_refused)} rows refused</span>}
              </dd>
            </div>
            <div>
              <dt>Database</dt>
              <dd>
                {sizeText(d.database_bytes)}
                <span className="muted"> · rating runs {sizeText(d.runs_disk_bytes)}</span>
              </dd>
            </div>
          </dl>
          <SaveBar save={saving}>
            <button type="button" className="btn-antique" onClick={() => void takeExport()}>
              Download all data (.zip)
            </button>
            <button type="button" className="btn-antique" disabled={syncing} onClick={() => void startSync()}>
              {syncing ? 'A sync with CGE is running…' : 'Sync with CGE now'}
            </button>
          </SaveBar>
          {d.unplaced > 0 && (
            <p className="row-error" role="alert">
              {counted(d.unplaced, 'game is', 'games are')} in no tournament. A rating run will not start
              until every game is placed.
            </p>
          )}
        </>
      )}
    </AdminCard>
  );
}

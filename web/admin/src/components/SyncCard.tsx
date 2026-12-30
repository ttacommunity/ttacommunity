/** The sync with CGE's API, for admins: start one, and see the step the running or last one is on and what it has written. */
import { useEffect, useState } from 'react';
import { viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import { stepLine, syncStatus, type SyncState } from '../lib/sync-view';
import AdminCard from './AdminCard';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import { useSave } from './useSave';

/** POLL_MS is how often the card asks again while a sync is running. */
const POLL_MS = 5_000;

/** SyncCard loads the newest sync and shows it, again every POLL_MS while one runs. */
export default function SyncCard() {
  const [state, setState] = useState<SyncState | null>(null);
  const [message, setMessage] = useState('');
  const saving = useSave();
  const load = () => req.send<SyncState>(req.syncState).then((r) => (r.ok ? setState(r.data) : setMessage(r.message)));
  const start = async () => {
    const done = 'The sync started: it fetches from CGE, and rates and publishes if anything changed.';
    await saving.run(() => req.send<unknown>(req.startSync), { done, working: 'Starting the sync…' });
    await load();
  };
  useEffect(() => {
    void load();
  }, []);
  const running = state !== null && state.running;
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [running]);

  const step = state?.last?.step ?? null;
  return (
    <AdminCard id="sync-heading" title="Sync with CGE">
      <p className="muted">
        A sync fetches the tournaments shared with us from CGE, loads what changed, and then rates and publishes all
        three types if anything did. One runs by itself every night.
      </p>
      {message !== '' && <LoadNotice message={message} />}
      {state !== null && (
        <>
          <p>{syncStatus(state, viewerZone())}</p>
          {running && step !== null && (
            <div className="run-progress">
              {step.total > 0 && <progress max={step.total} value={step.done} aria-label={stepLine(step)} />}
              <span>{stepLine(step)}</span>
            </div>
          )}
          {state.last !== null && state.last.log !== '' && (
            <details open={running}>
              <summary>{running ? 'What the sync has written so far' : 'What the last sync wrote'}</summary>
              <pre className="sync-log">{state.last.log}</pre>
            </details>
          )}
          <SaveBar save={saving}>
            <button type="button" className="btn-antique" disabled={running} onClick={() => void start()}>
              {running ? 'A sync with CGE is running…' : 'Sync with CGE now'}
            </button>
          </SaveBar>
        </>
      )}
    </AdminCard>
  );
}

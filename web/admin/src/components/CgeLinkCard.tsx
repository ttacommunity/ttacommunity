/** A blitz edition's CGE tournament in admin: which one its players confirm their place from, chosen from those it can take, with a fetch from CGE for one made since the last read. */
import { useEffect, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { cgeChange, cgeNote, cgeOptions, type BlitzCge } from '../lib/blitz-cge';
import AdminCard from './AdminCard';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import { useCgeFetch } from './useCgeFetch';
import { useSave } from './useSave';

type Props = {
  slug: string;
  edition: string;
  /** How many rounds the edition has: its CGE tournament is fixed once it has one. */
  rounds: number;
  /** Called after a change, so the page's sign-ups show how players now get their place. */
  onChanged: () => Promise<void>;
};

/** CgeLinkCard loads the edition's CGE tournament and its choices, and saves the one chosen. */
export default function CgeLinkCard({ slug, edition, rounds, onChanged }: Props) {
  const [cge, setCge] = useState<Load<BlitzCge>>({ kind: 'loading' });
  const [chosen, setChosen] = useState('');
  const save = useSave();
  const load = async () => {
    const got = loadOf(await req.send<BlitzCge>(req.blitzCge(slug, edition)));
    setCge(got);
    if (got.kind === 'ready') setChosen(got.data.cge_tournament === null ? '' : String(got.data.cge_tournament));
  };
  useEffect(() => {
    void load();
  }, [slug, edition]);
  const running = cge.kind === 'ready' && cge.data.running;
  const { saving, fetch } = useCgeFetch(load, running);
  const change = cge.kind === 'ready' ? cgeChange(chosen, cge.data.cge_tournament) : null;
  const submit = async () => {
    if (change === null) return;
    const send = change.kind === 'link' ? req.linkBlitzCge(slug, edition, change.cge_tournament) : req.unlinkBlitzCge(slug, edition);
    const sent = await save.run(() => req.send<unknown>(send), { done: change.kind === 'link' ? 'Linked to CGE.' : 'Unlinked from CGE.' });
    await load();
    if (sent?.ok) await onChanged();
  };
  return (
    <AdminCard id="cge-tournament" title="CGE tournament">
      {cge.kind === 'error' && <LoadNotice message={cge.message} />}
      {cge.kind === 'ready' && (
        <>
          <p className="muted">{cgeNote(cge.data, rounds)}</p>
          <div className="admin-add">
            <label>
              Players from
              <select className="input-antique" value={chosen} disabled={rounds > 0} onChange={(e) => setChosen(e.target.value)}>
                <option value="">None: players sign up on the site</option>
                {cgeOptions(cge.data).map((c) => (
                  <option key={c.cge_tournament} value={c.cge_tournament}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
            <SaveBar save={save}>
              <button type="button" className="btn-antique" disabled={rounds > 0 || change === null} onClick={() => void submit()}>
                Save
              </button>
            </SaveBar>
            <SaveBar save={saving}>
              <button type="button" className="btn-quiet" disabled={running || rounds > 0} onClick={() => void fetch()}>
                {running ? 'Reading from CGE…' : 'Fetch from CGE'}
              </button>
            </SaveBar>
          </div>
          <p className="muted">A tournament made on CGE since the last read appears in the list once fetched.</p>
        </>
      )}
    </AdminCard>
  );
}

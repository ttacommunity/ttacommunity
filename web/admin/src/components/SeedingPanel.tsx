/** The Seeding tab: an organiser's names and settings, and below them the seeding and groups to copy or download. Nothing is stored. */
import { useEffect, useState, type SubmitEvent } from 'react';
import type { Load } from '@ttac/shared/load';
import Segmented from '@ttac/shared/Segmented';
import { loadOf, type AdminTournamentRow } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { saveFile } from '../lib/save-file';
import { BLANK, DEALS, MAX_PLAYERS, ORDERINGS, seedingBody, sizeText, type Seeding, type SeedingForm } from '../lib/seeding';
import AdminCard from './AdminCard';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import SeedingResult from './SeedingResult';
import { useSave } from './useSave';

/** SeedingPanel seeds the names typed, and says when the seeding shown is of other names or settings. */
export default function SeedingPanel() {
  const [form, setForm] = useState(BLANK);
  const [made, setMade] = useState<{ from: SeedingForm; seeding: Seeding } | null>(null);
  const saving = useSave();
  const body = seedingBody(form);
  const set = (patch: Partial<SeedingForm>) => setForm((f) => ({ ...f, ...patch }));
  const seed = async (e: SubmitEvent) => {
    e.preventDefault();
    if (body === null) return;
    const r = await saving.run(() => req.send<Seeding>(req.seed(body)), { done: 'Seeded.', working: 'Seeding…' });
    if (r?.ok) setMade({ from: form, seeding: r.data });
  };
  const reset = () => {
    setForm(BLANK);
    setMade(null);
    saving.reset();
  };
  const asked = made === null ? null : seedingBody(made.from);
  return (
    <>
      <AdminCard id="seeding-heading" title="Seeding">
        <p className="muted">Seed a list of players or teams and deal them into groups, to set up on CGE or send as a CSV file. Nothing is saved: download the CSV before you leave the page.</p>
        <form onSubmit={(e) => void seed(e)}>
          <div className="note-box">
            <label htmlFor="seeding-names">Names on CGE, separated by commas or new lines</label>
            <textarea id="seeding-names" className="input-antique regulations-text" rows={8} value={form.names} onChange={(e) => set({ names: e.target.value })} />
          </div>
          <div className="admin-add">
            <label>
              Number of groups
              <input type="number" min={1} max={MAX_PLAYERS / 2} className="input-antique" value={form.groups} onChange={(e) => set({ groups: e.target.value })} />
            </label>
            <label>
              Players in a group
              <input type="number" min={2} max={64} className="input-antique" value={form.size} onChange={(e) => set({ size: e.target.value })} />
            </label>
            <TimeoutsPick tournament={form.tournament} onChange={(tournament) => set({ tournament })} />
          </div>
          <p className="muted">{sizeText(form)}</p>
          <div className="run-block">
            <Segmented label="Order" prefix="Order:" options={ORDERINGS.map(({ value, label }) => ({ value, label }))} value={form.ordering} onChange={(ordering) => set({ ordering })} />
            <p className="muted">{ORDERINGS.find((o) => o.value === form.ordering)?.note}</p>
          </div>
          <div className="run-block">
            <Segmented label="Deal" prefix="Deal:" options={DEALS.map(({ value, label }) => ({ value, label }))} value={form.deal} onChange={(deal) => set({ deal })} />
            <p className="muted">{DEALS.find((d) => d.value === form.deal)?.note}</p>
          </div>
          <SaveBar save={saving}>
            <button type="submit" className="btn-antique" disabled={body === null}>
              Seed
            </button>
            <button type="button" className="btn-quiet" onClick={reset}>
              Reset
            </button>
          </SaveBar>
        </form>
      </AdminCard>
      {made !== null && asked !== null && (
        <SeedingResult seeding={made.seeding} asked={asked} stale={made.from !== form} onDownload={() => saveFile(new Blob([made.seeding.csv], { type: 'text/csv;charset=utf-8' }), 'Seeding.csv')} />
      )}
    </>
  );
}

/** TimeoutsPick chooses the tournament that is looked through for timeouts, or none. */
function TimeoutsPick({ tournament, onChange }: { tournament: string; onChange: (slug: string) => void }) {
  const [tournaments, setTournaments] = useState<Load<AdminTournamentRow[]>>({ kind: 'loading' });
  useEffect(() => {
    void req.send<AdminTournamentRow[]>(req.tournaments).then((r) => setTournaments(loadOf(r)));
  }, []);
  return (
    <>
      <label>
        Check timeouts in (optional)
        <select className="input-antique" value={tournament} onChange={(e) => onChange(e.target.value)}>
          <option value="">No tournament</option>
          {tournaments.kind === 'ready' &&
            tournaments.data
              .filter((t) => !t.is_group)
              .map((t) => (
                <option key={t.slug} value={t.slug}>
                  {t.name}
                </option>
              ))}
        </select>
      </label>
      {tournaments.kind === 'error' && <LoadNotice message={tournaments.message} />}
    </>
  );
}

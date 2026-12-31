/** The Seeding tab: an organiser's names, or a stage taking players on CGE, and settings, and below them the seeding and groups to copy or download. Nothing is stored. */
import { useEffect, useState, type SubmitEvent } from 'react';
import type { Load } from '@ttac/shared/load';
import { count } from '@ttac/shared/numbers';
import Segmented from '@ttac/shared/Segmented';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { loadOf, type AdminTournamentRow } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { saveFile } from '../lib/save-file';
import { tournamentParam, type SignUps } from '../lib/cge-sign-ups';
import { BLANK, DEALS, MAX_PLAYERS, orderings, seedingBody, sizeText, stageOf, stagesTakingPlayers, type Seeding, type SeedingForm, type SignUpStage } from '../lib/seeding';
import AdminCard from './AdminCard';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import SeedingResult from './SeedingResult';
import { useCgeFetch } from './useCgeFetch';
import { useSave } from './useSave';

/** SeedingPanel seeds the names typed or the sign-ups of the stage chosen, and says when the seeding shown is of other players or settings. */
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
  const orders = orderings(form.stage !== null);
  return (
    <>
      <AdminCard id="seeding-heading" title="Seeding">
        <p className="muted">
          Seed the players who joined a tournament on CGE's tournaments website, or a list of players or teams you paste, and deal them into groups, to set up on CGE or send
          as a CSV file. Nothing is saved: download the CSV before you leave the page.
        </p>
        <form onSubmit={(e) => void seed(e)}>
          <SignUpsPick stage={form.stage} onChange={(stage) => set({ stage })} />
          {form.stage === null && (
            <div className="note-box">
              <label htmlFor="seeding-names">Names on CGE, separated by commas or new lines</label>
              <textarea id="seeding-names" className="input-antique regulations-text" rows={8} value={form.names} onChange={(e) => set({ names: e.target.value })} />
            </div>
          )}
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
            <Segmented label="Order" prefix="Order:" options={orders.map(({ value, label }) => ({ value, label }))} value={form.ordering} onChange={(ordering) => set({ ordering })} />
            <p className="muted">{orders.find((o) => o.value === form.ordering)?.note}</p>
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

/** SignUpsPick chooses whose players are seeded: the names pasted, or those who joined a stage taking players on CGE, of which it says when they were read and offers to read them again. It opens on the stage of the tournament the address names (?t=), when there is one. */
function SignUpsPick({ stage, onChange }: { stage: SignUpStage | null; onChange: (stage: SignUpStage | null) => void }) {
  const [signUps, setSignUps] = useState<Load<SignUps>>({ kind: 'loading' });
  const read = async () => {
    const got = loadOf(await req.send<SignUps>(req.cgeSignUps));
    setSignUps(got);
    return got;
  };
  const load = async () => void (await read());
  useEffect(() => {
    // The address is read once mounted: the page is prerendered, where there is no window.
    void read().then((got) => {
      const named = got.kind === 'ready' ? stageOf(stagesTakingPlayers(got.data.tournaments), tournamentParam(new URLSearchParams(window.location.search))) : null;
      if (named !== null) onChange(named);
    });
  }, []);
  const running = signUps.kind === 'ready' && signUps.data.running;
  const { saving, fetch } = useCgeFetch(load, running);
  const stages = signUps.kind === 'ready' ? stagesTakingPlayers(signUps.data.tournaments) : [];
  const chosen = stage === null ? undefined : stages.find((s) => s.cge_tournament === stage.cge_tournament && s.stage === stage.stage);
  return (
    <>
      <div className="admin-add">
        <label>
          Players
          <select
            className="input-antique"
            value={chosen === undefined ? '' : String(chosen.cge_tournament)}
            onChange={(e) => {
              const picked = stages.find((s) => String(s.cge_tournament) === e.target.value);
              onChange(picked === undefined ? null : { cge_tournament: picked.cge_tournament, stage: picked.stage });
            }}
          >
            <option value="">Names I paste</option>
            {stages.map((s) => (
              <option key={s.cge_tournament} value={s.cge_tournament}>
                {s.name}, stage {s.stage}: {count(s.joined)} joined
              </option>
            ))}
          </select>
        </label>
      </div>
      {signUps.kind === 'error' && <LoadNotice message={signUps.message} />}
      {chosen !== undefined && (
        <div className="format-bar">
          <span>{running ? 'Reading from CGE…' : `${count(chosen.joined)} joined on CGE, read ${formatInstant(chosen.read_at, viewerZone())}. Those invited, waiting or declined are left out.`}</span>
          <div className="format-bar-actions">
            <SaveBar save={saving}>
              <button type="button" className="btn-antique" disabled={running} onClick={() => void fetch({ cge_tournament: chosen.cge_tournament })}>
                Fetch now
              </button>
            </SaveBar>
          </div>
        </div>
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

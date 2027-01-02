/** A season's sign-ups in admin: open or close them, with a closing time and a player limit or none, enter or remove the sign-ups waiting for an account to be linked, see who joined on CGE without confirming, and take players off the waiting list or swap one in for an entrant. Any tournament that takes sign-ups places it. */
import { useCallback, useEffect, useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import { statusClass } from '@ttac/shared/status';
import { viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import type { DeadlineForm } from '../lib/blitz-deadlines';
import { outcomeOf, refused, shownAt, type Outcome } from '../lib/outcome';
import { canAccept, limitOf, openBlocker, pendingNote, signUpsSummary, unconfirmedStatus, unconfirmedSummary, waitingNote, type AdminSignUps, type WaitingPlayer } from '../lib/sign-ups';
import type { Region } from '../lib/zones';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import RowSelect from './RowSelect';
import Count from '@ttac/shared/Count';
import Notice from './Notice';
import ZonePick from './ZonePick';

type Props = {
  /** The tournament and season whose sign-ups these are. */
  slug: string;
  season: string;
  /** Whether the site shows the tournament, and how many rounds are paired: opening needs it shown and none paired. */
  shown: boolean;
  rounds: number;
  /** The entrants a waiting player may be swapped in for, once round 1 is paired. */
  entrants: readonly { id: number; name: string }[];
  regions: readonly Region[];
  /** Called after a sign-up is entered, so the page shows the new entrant. */
  onEntered: () => Promise<void>;
};

/** SignUpsPanel loads the season's sign-ups and changes them, saying how each change went. */
export default function SignUpsPanel({ slug, season, shown, rounds, entrants, regions, onEntered }: Props) {
  const dialog = useDialog();
  const [data, setData] = useState<AdminSignUps | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [closes, setCloses] = useState<DeadlineForm | null>(null);
  const [limit, setLimit] = useState('');
  const zone = viewerZone();
  const load = useCallback(async () => {
    const r = await req.send<AdminSignUps>(req.signUps(slug, season));
    if (r.ok) setData(r.data);
    else setOutcome(refused(r.message, 'sign-ups'));
  }, [slug, season]);
  useEffect(() => {
    void load();
  }, [load]);
  const run = async (r: req.Request, done: string, entered = false) => {
    const sent = await req.send(r);
    setOutcome(outcomeOf(sent, done, 'sign-ups'));
    if (sent.ok) setCloses(null);
    await load();
    if (sent.ok && entered) await onEntered();
  };
  const open = (e: SubmitEvent) => {
    e.preventDefault();
    const at = closes !== null && closes.day !== '' ? closes : null;
    void run(req.setSignUps(slug, season, true, at, limitOf(limit)), at === null ? 'Sign-ups open, with no closing time.' : 'Sign-ups open.');
  };
  const toggleForm = () => {
    setCloses(closes === null ? { day: '', time: '', zone } : null);
    setLimit(data?.sign_ups.limit == null ? '' : String(data.sign_ups.limit));
  };
  const close = async (opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: 'Close sign-ups?', text: 'Players can no longer sign up or withdraw on the site. You can open them again; that posts to Discord again.', action: 'Close sign-ups' },
      opener,
    );
    if (sure) await run(req.setSignUps(slug, season, false, null, data?.sign_ups.limit ?? null), 'Sign-ups closed.');
  };
  const takeOff = async (w: WaitingPlayer, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Take ${w.name} off the waiting list?`, text: 'They may join it again while it takes players.', action: 'Take off' }, opener);
    if (sure) await run(req.removeWaiting(slug, season, w.member), `${w.name} is off the waiting list.`);
  };
  const swap = async (w: WaitingPlayer, out: string, opener: HTMLElement) => {
    const entrant = entrants.find((e) => String(e.id) === out);
    if (entrant === undefined) return;
    const sure = await dialog.confirm(
      { heading: `Swap ${w.name} in for ${entrant.name}?`, text: `${w.name} takes over ${entrant.name}'s round 1 match, and ${entrant.name} is removed from the edition.`, action: 'Swap in' },
      opener,
    );
    if (sure) await run(req.swapWaiting(slug, season, w.member, entrant.id), `${w.name} is in, for ${entrant.name}.`, true);
  };
  const remove = async (id: number, name: string, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Remove ${name}'s sign-up?`, text: 'They may sign up again while sign-ups are open.', action: 'Remove' }, opener);
    if (sure) await run(req.removeSignUp(slug, season, id), `${name}'s sign-up removed.`);
  };
  const blocker = openBlocker(shown, rounds);
  return (
    <AdminCard
      id="sign-ups-title"
      title={
        <>
          Sign-ups <Count n={(data?.pending.length ?? 0) + (data?.waiting_list.length ?? 0)} what="waiting" />
        </>
      }
    >
      {dialog.element}
      <Notice outcome={shownAt(outcome, 'sign-ups')} onClose={() => setOutcome(null)} />
      {data !== null && (
        <>
          <p className="season-summary">
            <span className="muted">{signUpsSummary(data.sign_ups, zone)}</span>{' '}
            {!data.sign_ups.open && (
              <button type="button" className="btn-antique" disabled={blocker !== ''} aria-expanded={closes !== null} onClick={toggleForm}>
                Open sign-ups
              </button>
            )}
            {data.sign_ups.open && (
              <>
                <button type="button" className="btn-antique" aria-expanded={closes !== null} onClick={toggleForm}>
                  Change closing time or limit
                </button>{' '}
                <button type="button" className="btn-antique" onClick={(e) => void close(e.currentTarget)}>
                  Close sign-ups
                </button>
              </>
            )}
            {!data.sign_ups.open && blocker !== '' && <span className="row-detail muted">{blocker}</span>}
          </p>
          {closes !== null && (
            <form className="result-row" onSubmit={open}>
              <label>
                Closes on
                <input className="input-antique" type="date" value={closes.day} onChange={(e) => setCloses({ ...closes, day: e.target.value })} />
              </label>
              <label>
                Time
                <input className="input-antique" type="time" required={closes.day !== ''} value={closes.time} onChange={(e) => setCloses({ ...closes, time: e.target.value })} />
              </label>
              <ZonePick label="Time zone" regions={regions} value={closes.zone} onChange={(z) => setCloses({ ...closes, zone: z })} />
              <label>
                Player limit
                <input className="input-antique" type="number" min={2} max={1000} value={limit} onChange={(e) => setLimit(e.target.value)} />
              </label>
              <button type="submit" className="btn-antique">
                {data.sign_ups.open ? 'Save' : 'Open'}
              </button>
              <button type="button" className="btn-antique" onClick={() => setCloses(null)}>
                Cancel
              </button>
              <span className="row-detail muted">
                Leave the day empty for no closing time: sign-ups then close at round 1, or when you close them. Leave the limit empty for none; with one, players past it join a
                waiting list, and take a place in turn when one comes free.{data.sign_ups.open ? '' : ' Opening them posts to the Discord channels taking Blitz sign-ups.'}
              </span>
            </form>
          )}
          {data.pending.length > 0 && (
            <AdminTable caption="Sign-ups waiting for their account to be linked, oldest first">
              <thead>
                <tr>
                  <th scope="col">TTA username given</th>
                  <th scope="col">Where it stands</th>
                  <th scope="col">
                    <span className="visually-hidden">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.pending.map((p) => (
                  <tr key={p.id}>
                    <th scope="row">{p.name}</th>
                    <td className="muted">{pendingNote(p, zone)}</td>
                    <td className="run-buttons">
                      <button type="button" className="btn-antique" disabled={!canAccept(p)} onClick={() => void run(req.acceptSignUp(slug, season, p.id), `${p.name} entered.`, true)}>
                        Accept
                      </button>
                      <button type="button" className="btn-antique" onClick={(e) => void remove(p.id, p.name, e.currentTarget)}>
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </AdminTable>
          )}
          {data.unconfirmed.length > 0 && (
            <>
              <p className="muted">{unconfirmedSummary(data.unconfirmed)}</p>
              <AdminTable caption="Joined on CGE, not confirmed on the site, in CGE's order">
                <thead>
                  <tr>
                    <th scope="col">TTA username on CGE</th>
                    <th scope="col">On the site</th>
                  </tr>
                </thead>
                <tbody>
                  {data.unconfirmed.map((u) => {
                    const s = unconfirmedStatus(u);
                    return (
                      <tr key={u.login}>
                        <th scope="row">{u.login}</th>
                        <td>
                          <span className={statusClass(s.tone)}>{s.label}</span>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </AdminTable>
            </>
          )}
          {data.waiting_list.length > 0 && (
            <AdminTable caption="The waiting list, in the order they joined">
              <thead>
                <tr>
                  <th scope="col">Player</th>
                  <th scope="col">Joined</th>
                  <th scope="col">
                    <span className="visually-hidden">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.waiting_list.map((w) => (
                  <tr key={w.member}>
                    <th scope="row">{w.name}</th>
                    <td className="muted">{waitingNote(w, zone)}</td>
                    <td className="run-buttons">
                      {rounds > 0 && (
                        <RowSelect
                          label={`Swap ${w.name} in for an entrant`}
                          value=""
                          options={[{ value: '', label: 'Swap in for…' }, ...entrants.map((e) => ({ value: String(e.id), label: e.name }))]}
                          onChange={(out) => void swap(w, out, document.activeElement instanceof HTMLElement ? document.activeElement : document.body)}
                        />
                      )}
                      <button type="button" className="btn-antique" onClick={(e) => void takeOff(w, e.currentTarget)}>
                        Take off
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </AdminTable>
          )}
        </>
      )}
    </AdminCard>
  );
}

/** The entrants card of a blitz edition's page, and the card that adds one. */
import { Fragment, useState, type MouseEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { offsetLabel, startLabel } from '@ttac/shared/blitz';
import { type BlitzEntrantIds } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { ADMIN_ENTRANT_COLUMNS, type AdminBlitzEntrant } from '../lib/blitz-page';
import { entrantToAdd, type PersonDetails } from '../lib/person-form';
import { outcomeOf, shownAt } from '../lib/outcome';
import { entrantActions, entrantState, leftUnpaired } from '../lib/blitz-rounds';
import CountryPick from './CountryPick';
import Notice, { NoticeRow } from './Notice';
import PersonForm from './PersonForm';
import ZonePick from './ZonePick';
import { plural } from '@ttac/shared/numbers';
import AdminTable from './AdminTable';
import { type Props } from './BlitzEditionProps';

/** EntrantsPanel lists every entrant with what admin knows of them and where they stand in the newest round, and edits one, or removes, drops, reinstates one or has them skip the next round. */
export function EntrantsPanel({ at, ed, regions, countries, onReload, outcome, say }: Props) {
  const actions = (e: AdminBlitzEntrant) => entrantActions(e, ed);
  const [entrants, sort, sortBy] = useSort(ed.entrants, ADMIN_ENTRANT_COLUMNS);
  const nameOf = (id: number) => ed.entrants.find((x) => x.id === id)?.name ?? `entrant ${id}`;
  const dialog = useDialog();
  const [editing, setEditing] = useState<{ id: number; discord_name: string; email: string; country: string; zone: string } | null>(null);
  const change = async (e: AdminBlitzEntrant, status: AdminBlitzEntrant['status']) => {
    const r = await req.send(req.setBlitzEntrant(at.slug, at.edition, e.id, { status }));
    say(outcomeOf(r, `${e.name} is ${status === 'active' ? 'in again' : 'dropped'}.`, `entrant ${e.id}`));
    await onReload();
  };
  const reinstate = async (e: AdminBlitzEntrant) => {
    if (e.status === 'dropped') {
      await change(e, 'active');
      return;
    }
    const r = await req.send(req.unskipBlitzRound(at.slug, at.edition, e.id));
    say(outcomeOf(r, `${e.name} plays the next round after all.`, `entrant ${e.id}`));
    await onReload();
  };
  const skip = async (e: AdminBlitzEntrant, round: number, opener: HTMLElement) => {
    const left = leftUnpaired(e.id, ed.rounds.filter((r) => r.number === round)).map(nameOf);
    const unpaired = left.length === 0 ? '' : ` ${left.join(' and ')} will be unpaired.`;
    if (!(await dialog.confirm({ heading: `${e.name} skips round ${round}?`, text: `They score the edition's skip points for it.${unpaired}`, action: 'Skip' }, opener))) return;
    const r = await req.send(req.skipBlitzRound(at.slug, at.edition, e.id));
    say(outcomeOf(r, `${e.name} skips round ${round}.${left.length === 0 ? '' : ` ${left.join(' and ')} ${plural(left.length, 'is', 'are')} unpaired now: Pair fills them in.`}`, `entrant ${e.id}`));
    await onReload();
  };
  const save = async (e: MouseEvent) => {
    e.preventDefault();
    if (editing === null) return;
    const r = await req.send(
      req.setBlitzEntrant(at.slug, at.edition, editing.id, { discord_name: editing.discord_name, email: editing.email, country: editing.country, zone: editing.zone }),
    );
    say(outcomeOf(r, 'Saved.', `entrant ${editing.id}`));
    if (r.ok) setEditing(null);
    await onReload();
  };
  const remove = async (e: AdminBlitzEntrant, opener: HTMLElement) => {
    const left = leftUnpaired(e.id, ed.rounds).map((id) => ed.entrants.find((x) => x.id === id)?.name ?? `entrant ${id}`);
    const unpaired = left.length === 0 ? '' : ` ${left.join(' and ')} will be unpaired.`;
    const sure = await dialog.confirm({ heading: `Remove ${e.name} from the edition?`, text: unpaired === '' ? undefined : unpaired.trim(), action: 'Remove', final: true }, opener);
    if (!sure) return;
    const r = await req.send(req.removeBlitzEntrant(at.slug, at.edition, e.id));
    say(outcomeOf(r, `Removed ${e.name}.${left.length === 0 ? '' : ` ${left.join(' and ')} ${plural(left.length, 'is', 'are')} unpaired now: Pair fills them in.`}`, `entrant ${e.id}`, 'entrants'));
    await onReload();
  };
  return (
    <div className="admin-subsection">
      {dialog.element}
      <h3>Entrants</h3>
      <p className="muted">
        A name the ratings know is shown in their spelling, with the 2-player rating of the current run. Everyone
        entered is on the site at once. Drop someone who withdrew once they have played: their results stand and they
        are not paired again. Remove someone who has not played, such as a sign-up who did not confirm: they come out
        of the round they are paired in. Skip leaves someone out of the next Swiss round only, scoring the
        edition&apos;s skip points for it (out of a draft too, leaving their opponent unpaired); Reinstate undoes it until
        that round is published. Skips counts the rounds skipped, the next one included.
      </p>
      <Notice outcome={shownAt(outcome, 'entrants')} onClose={() => say(null)} />
      {ed.entrants.length === 0 && <p className="muted">No entrants yet.</p>}
      {ed.entrants.length > 0 && (
        <AdminTable caption="Every entrant, in sign-up order">
          <thead>
            <tr>
              <SortHeader col="player" sort={sort} onSort={sortBy}>
                Username
              </SortHeader>
              <SortHeader col="discord" sort={sort} onSort={sortBy}>
                Discord
              </SortHeader>
              <SortHeader col="email" sort={sort} onSort={sortBy}>
                Email
              </SortHeader>
              <SortHeader col="country" sort={sort} onSort={sortBy}>
                Country
              </SortHeader>
              <SortHeader col="zone" sort={sort} onSort={sortBy}>
                Time zone
              </SortHeader>
              <SortHeader col="rating" sort={sort} onSort={sortBy}>
                Rating
              </SortHeader>
              <SortHeader col="rank" sort={sort} onSort={sortBy} hint="Starting rank">
                {startLabel(ed.ranks_fixed_by) ?? 'Rank'}
              </SortHeader>
              <SortHeader col="status" sort={sort} onSort={sortBy}>
                Status
              </SortHeader>
              <SortHeader col="skips" sort={sort} onSort={sortBy}>
                Skips
              </SortHeader>
              <th scope="col">
                <span className="visually-hidden">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {entrants.map((e) => (
              <Fragment key={e.id}>
                {editing?.id === e.id ? (
                  <tr>
                    <th scope="row">{e.name}</th>
                    <td>
                      <input
                        className="input-antique"
                        aria-label={`Discord username of ${e.name}`}
                        value={editing.discord_name}
                        maxLength={100}
                        onChange={(ev) => setEditing({ ...editing, discord_name: ev.target.value })}
                      />
                    </td>
                    <td>
                      <input className="input-antique" aria-label={`Email of ${e.name}`} type="email" value={editing.email} maxLength={254} onChange={(ev) => setEditing({ ...editing, email: ev.target.value })} />
                    </td>
                    <td>
                      <CountryPick label={`Country of ${e.name}`} hideLabel countries={countries} value={editing.country} onChange={(country) => setEditing({ ...editing, country })} />
                    </td>
                    <td>
                      <ZonePick label={`Time zone of ${e.name}`} hideLabel regions={regions} value={editing.zone} onChange={(zone) => setEditing({ ...editing, zone })} />
                    </td>
                    <td>{e.rating === null ? '–' : Math.round(e.rating)}</td>
                    <td>{e.starting_rank ?? '–'}</td>
                    <td>{entrantState(e, ed.rounds, nameOf)}</td>
                    <td>{e.skips.length}</td>
                    <td className="run-buttons">
                      <button type="button" className="btn-antique" onClick={(ev) => void save(ev)}>
                        Save
                      </button>
                      <button type="button" className="btn-antique" onClick={() => setEditing(null)}>
                        Cancel
                      </button>
                    </td>
                  </tr>
                ) : (
                  <tr>
                    <th scope="row">
                      {e.name}
                      {e.player === '' && <span className="row-detail muted">not in the ratings</span>}
                    </th>
                    <td>{e.discord_name}</td>
                    <td>{e.email}</td>
                    <td>{e.country ?? ''}</td>
                    <td>
                      {e.zone} <span className="muted">{offsetLabel(e.utc_offset)}</span>
                    </td>
                    <td>{e.rating === null ? '–' : Math.round(e.rating)}</td>
                    <td>{e.starting_rank ?? '–'}</td>
                    <td>{entrantState(e, ed.rounds, nameOf)}</td>
                    <td>{e.skips.length}</td>
                    <td className="run-buttons">
                      <button type="button" className="btn-antique" onClick={() => setEditing({ id: e.id, discord_name: e.discord_name, email: e.email, country: e.country ?? '', zone: e.zone })}>
                        Edit
                      </button>
                      {actions(e).action === 'reinstate' && (
                        <button type="button" className="btn-antique" onClick={() => void reinstate(e)}>
                          Reinstate
                        </button>
                      )}
                      {actions(e).action === 'drop' && (
                        <button type="button" className="btn-antique" onClick={() => void change(e, 'dropped')}>
                          Drop
                        </button>
                      )}
                      {actions(e).action === 'remove' && (
                        <button type="button" className="btn-antique" onClick={(ev) => void remove(e, ev.currentTarget)}>
                          Remove
                        </button>
                      )}
                      {actions(e).skip !== null && (
                        <button type="button" className="btn-antique" onClick={(ev) => void skip(e, actions(e).skip as number, ev.currentTarget)}>
                          Skip R{actions(e).skip}
                        </button>
                      )}
                    </td>
                  </tr>
                )}
                <NoticeRow outcome={shownAt(outcome, `entrant ${e.id}`)} columns={9} onClose={() => say(null)} />
              </Fragment>
            ))}
          </tbody>
        </AdminTable>
      )}
    </div>
  );
}

/** AddEntrantPanel enters someone found by searching the members not yet entered and the players the ratings know, or someone new by the name typed. Their details fill in where known; what the form then holds is saved on them. */
export function AddEntrantPanel({ at, ed, regions, countries, onReload, outcome, say }: Props) {
  const enter = async (details: PersonDetails) => {
    const r = await req.send<BlitzEntrantIds>(req.addBlitzEntrants(at.slug, at.edition, [entrantToAdd(details)]));
    say(outcomeOf(r, `Entered ${details.name.trim()}.`, 'add entrant'));
    if (r.ok) await onReload();
    return r.ok;
  };
  return (
    <div className="admin-subsection">
      <h3>Add an entrant</h3>
      <p className="muted">
        Search the members and the players the ratings know, or add someone new by their username as on CGE. What we
        know of them fills in; anything you add or change is saved on them.
      </p>
      <PersonForm
        searchBase={req.blitzCandidates(at.slug, at.edition)}
        taken={{ entered: ed.entrants.flatMap((e) => [e.name, e.player]).filter((n) => n !== ''), membersTaken: false, needsCGE: true }}
        regions={regions}
        countries={countries}
        submitLabel="Add"
        onSubmit={enter}
        refresh={ed}
      />
      <Notice outcome={shownAt(outcome, 'add entrant')} onClose={() => say(null)} />
    </div>
  );
}

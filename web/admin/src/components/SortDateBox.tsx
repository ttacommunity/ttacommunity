/** A season's sort date, edited in place: the date it is placed by among its tournament's seasons instead of its first game's. */
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import { fieldId } from '../lib/tournament-page';
import Notice from './Notice';
import { SaveStatus } from './SaveBar';
import { useSave } from './useSave';

/** SortDateBox edits a season's sort date; firstGame is its first game's date, which places it while none is set. */
export default function SortDateBox({ slug, season, initial, firstGame }: { slug: string; season: string; initial: string; firstGame: string | null }) {
  const [day, setDay] = useState(initial);
  const [saved, setSaved] = useState(initial);
  const saving = useSave();
  const id = fieldId('sort-date', slug, season);
  const first = firstGame === null ? 'its first game, once it has one' : `its first game, ${firstGame}`;
  const hint = saved === '' ? `placed among the seasons by ${first}, until a date is set` : `placed by this date instead of ${first}; empty it to go back`;
  const save = async () => {
    const r = await saving.run(() => req.send(req.setSortDate(slug, season, day)), { done: day === '' ? 'Removed' : 'Saved' });
    if (r?.ok) setSaved(day);
  };
  return (
    <div className="setting">
      <label htmlFor={id}>
        Sort date <span className="muted">({hint})</span>
      </label>{' '}
      <input className="input-antique" id={id} type="date" value={day} onChange={(e) => setDay(e.target.value)} />{' '}
      <button type="button" className="btn-antique" onClick={save} disabled={day === saved}>
        Save
      </button>{' '}
      <SaveStatus save={saving} />
      <Notice outcome={saving.refusal} onClose={saving.close} />
    </div>
  );
}

/** A round's own settings on a blitz edition's page: best of 3 and its deadline. */
import { useState, type SubmitEvent } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { roundTitle } from '@ttac/shared/blitz';
import { viewerZone } from '@ttac/shared/time';
import { adminDownload } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { deadlineForm, deadlineLabel, deadlineLocked, threadsBlocker, threadsFileName, type DeadlineForm } from '../lib/blitz-deadlines';
import { outcomeOf, refused, succeeded } from '../lib/outcome';
import { type AdminBlitzRound } from '../lib/blitz-rounds';
import ZonePick from './ZonePick';
import { type Props } from './BlitzEditionProps';

/** RoundBestOf sets whether a knockout round's matches are one game, or may be best of 3 as their players agree. */
export function RoundBestOf({ at, ed, round, onReload, say }: Pick<Props, 'at' | 'ed' | 'onReload' | 'say'> & { round: AdminBlitzRound }) {
  const set = async (bestOf: 1 | 3) => {
    const r = await req.send(req.setBlitzRoundBestOf(at.slug, at.edition, round.id, bestOf));
    say(outcomeOf(r, `${roundTitle(round.number, ed.format)}: ${bestOf === 3 ? 'best of 3 by agreement' : 'one game a match'}.`, `round ${round.id}`));
    await onReload();
  };
  return (
    <div className="format-bar round-view">
      <Segmented<1 | 3>
        label="Games"
        prefix="Games:"
        options={[
          { value: 1, label: 'One game' },
          { value: 3, label: 'Best of 3 by agreement' },
        ]}
        value={round.best_of === 3 ? 3 : 1}
        onChange={(v) => void set(v)}
      />
    </div>
  );
}

type RoundDeadlineProps = Pick<Props, 'at' | 'ed' | 'regions' | 'onReload' | 'say'> & { round: AdminBlitzRound; unsaved: boolean };

/** RoundDeadline shows a round's deadline and sets it (a day and a time on a zone's clocks) until the round is finished, and downloads the round's Discord threads once they can be made. */
export function RoundDeadline({ at, ed, round, regions, unsaved, onReload, say }: RoundDeadlineProps) {
  const [form, setForm] = useState<DeadlineForm | null>(null);
  const blocker = threadsBlocker(round, ed.organisers.length, unsaved);
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    if (form === null) return;
    const r = await req.send(req.setBlitzRoundDeadline(at.slug, at.edition, round.id, form));
    say(outcomeOf(r, `${roundTitle(round.number, ed.format)}: deadline saved.`, `round ${round.id}`));
    if (r.ok) setForm(null);
    await onReload();
  };
  const download = async () => {
    const r = await adminDownload(req.blitzThreadsPath(at.slug, at.edition, round.id));
    if (!r.ok) {
      say(refused(r.message, `round ${round.id}`));
      return;
    }
    const url = URL.createObjectURL(r.data);
    const a = document.createElement('a');
    a.href = url;
    a.download = threadsFileName(at.slug, at.edition, round.number);
    a.click();
    URL.revokeObjectURL(url);
    say(succeeded(`${roundTitle(round.number, ed.format)}: Discord threads downloaded.`, `round ${round.id}`));
  };
  return (
    <>
      <p className="season-summary">
        <span className="muted">{deadlineLabel(regions, round.deadline)}</span>{' '}
        {!deadlineLocked(round) && (
          <button type="button" className="btn-antique" aria-expanded={form !== null} onClick={() => setForm(form === null ? deadlineForm(regions, round.deadline, viewerZone()) : null)}>
            {round.deadline === null ? 'Set deadline' : 'Change deadline'}
          </button>
        )}{' '}
        <button type="button" className="btn-antique" disabled={blocker !== ''} onClick={() => void download()}>
          Discord threads
        </button>
        {blocker !== '' && <span className="row-detail muted">{blocker}</span>}
      </p>
      {form !== null && !deadlineLocked(round) && (
        <form className="result-row" onSubmit={(e) => void save(e)}>
          <label>
            Deadline
            <input className="input-antique" type="date" required value={form.day} onChange={(e) => setForm({ ...form, day: e.target.value })} />
          </label>
          <label>
            Time
            <input className="input-antique" type="time" required value={form.time} onChange={(e) => setForm({ ...form, time: e.target.value })} />
          </label>
          <ZonePick label="Time zone" regions={regions} value={form.zone} onChange={(zone) => setForm({ ...form, zone })} />
          <button type="submit" className="btn-antique">
            Save
          </button>
          <button type="button" className="btn-antique" onClick={() => setForm(null)}>
            Cancel
          </button>
        </form>
      )}
    </>
  );
}

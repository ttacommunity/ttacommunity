/** A season's or stage's new name, typed in place and saved. */
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import { fieldId, renameCheck } from '../lib/tournament-page';
import SaveBar from './SaveBar';
import { useSave } from './useSave';

/** RenameForm renames current, one of taken (the names of its kind), with the request rename makes; onDone runs once
 * it is saved, or on Cancel. */
export default function RenameForm({
  kind,
  current,
  taken,
  rename,
  onDone,
}: {
  kind: 'season' | 'stage';
  current: string;
  taken: readonly string[];
  rename: (name: string) => req.Request;
  onDone: () => void;
}) {
  const [name, setName] = useState(current);
  const saving = useSave();
  const check = renameCheck(name, current, taken, kind);
  const id = fieldId('rename', kind, current);
  const save = async () => {
    const r = await saving.run(() => req.send(rename(name)), { done: 'Renamed', working: 'Renaming…' });
    if (r?.ok) onDone();
  };
  return (
    <div className="note-box">
      <label htmlFor={id}>{`New name for ${current === '' ? `the main ${kind}` : current}`}</label>
      <input className="input-antique" id={id} value={name} maxLength={64} onChange={(e) => setName(e.target.value)} />
      {check.reason !== '' && <p className="muted">{check.reason}</p>}
      <SaveBar save={saving}>
        <button type="button" className="btn-antique" onClick={() => void save()} disabled={!check.ok}>
          Rename
        </button>
        <button type="button" className="btn-quiet" onClick={onDone}>
          Cancel
        </button>
      </SaveBar>
    </div>
  );
}

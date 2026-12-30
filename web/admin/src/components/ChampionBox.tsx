/** A stage's recorded champion, edited in place. */
import { isRemoval, textChanged } from '../lib/admin-edits';
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import { playerChoices } from '../lib/person-form';
import PeoplePick from './PeoplePick';
import SaveBar from './SaveBar';
import { useSave } from './useSave';

/** ChampionBox records who won a stage, over the winner its games give, or removes the record. */
export default function ChampionBox({ slug, season, stage, initial, onSaved }: { slug: string; season: string; stage: string; initial: string; onSaved: () => void }) {
  const [name, setName] = useState(initial);
  const [saved, setSaved] = useState(initial);
  const saving = useSave();
  const save = async () => {
    const done = isRemoval(name) ? 'Removed from the next engine run' : 'Saved. The site shows it from the next engine run.';
    const r = await saving.run(() => req.send(req.setStageChampion(slug, season, stage, name)), { done });
    if (r?.ok) {
      setSaved(name.trim());
      onSaved();
    }
  };
  return (
    <div className="note-box">
      <PeoplePick label={`${stage} champion`} value={name} choices={playerChoices} onChange={setName} />
      <span className="muted">
        {saved === '' ? "Its top group's games name the champion, where they can. Record one to name them yourself." : 'Recorded here, over what the games give. Empty it to go by the games again.'}
      </span>
      <SaveBar save={saving}>
        <button type="button" className="btn-antique" onClick={() => void save()} disabled={!textChanged(saved, name)}>
          Save champion
        </button>
      </SaveBar>
    </div>
  );
}

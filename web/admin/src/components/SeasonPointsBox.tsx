/** A season's setting in points, edited in place: its time-out penalty, or its points for each round a late entrant missed. */
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import { fieldId, pointsSavable, seasonPointsValue, type SeasonPoints } from '../lib/tournament-page';
import Notice from './Notice';
import { SaveStatus } from './SaveBar';
import { useSave } from './useSave';

const WORDS: Record<SeasonPoints, { label: string; hint: string; refused: string }> = {
  timeout_penalty: {
    label: 'Time-out penalty',
    hint: 'points per game timed out of, 0 or below, from the next engine run',
    refused: 'A number, 0 or below',
  },
  missed_round_points: {
    label: 'Points for a missed round',
    hint: 'given to a player who joins late for each round before their first game, from the next engine run',
    refused: 'A number',
  },
};

/** SeasonPointsBox edits one of a season's settings in points. */
export default function SeasonPointsBox({ slug, season, setting, initial }: { slug: string; season: string; setting: SeasonPoints; initial: number }) {
  const [text, setText] = useState(String(initial));
  const [saved, setSaved] = useState(initial);
  const saving = useSave();
  const id = fieldId(setting, slug, season);
  const value = seasonPointsValue(setting, text);
  const words = WORDS[setting];
  const save = async () => {
    if (value === null) return;
    const r = await saving.run(() => req.send(req.setSeasonPoints(slug, season, setting, value)), { done: 'Saved' });
    if (r?.ok) setSaved(value);
  };
  return (
    <div className="setting">
      <label htmlFor={id}>
        {words.label} <span className="muted">({words.hint})</span>
      </label>{' '}
      <input className="input-antique" id={id} value={text} maxLength={8} inputMode="decimal" onChange={(e) => setText(e.target.value)} />{' '}
      <button type="button" className="btn-antique" onClick={save} disabled={!pointsSavable(value, saved)}>
        Save
      </button>{' '}
      {value === null ? (
        <span className="note-status" role="status">
          {words.refused}
        </span>
      ) : (
        <SaveStatus save={saving} />
      )}
      <Notice outcome={saving.refusal} onClose={saving.close} />
    </div>
  );
}

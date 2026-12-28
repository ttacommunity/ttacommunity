/** A tournament's format and regulations, as the site shows them. */
import { isRemoval, regulationsSavable, shownSource, regulationsStart } from '../lib/admin-edits';
import { useState } from 'react';
import Markdown from '@ttac/shared/Markdown';
import * as req from '../lib/admin-requests';
import type { AdminTournament } from '../lib/admin-api';
import SaveBar from './SaveBar';
import { useSave } from './useSave';
import AdminCard from './AdminCard';
import FieldGroup from './FieldGroup';

// What the card says of the regulations the site shows now.
const REGULATIONS_SHOWN = {
  ours: "Written here, and shown instead of CGE's description.",
  cge: "The site shows the latest edition's description on CGE, below. Edit it and save to show your own.",
  none: 'Neither written here nor on CGE: its page shows no rules, and the FAQ says they are not written yet. Write them below.',
};

/** RegulationsCard edits the format and regulations the site shows, starting from CGE's text when none is written. */
export default function RegulationsCard({ t, onReload }: { t: AdminTournament; onReload: () => Promise<void> }) {
  const [text, setText] = useState(regulationsStart(t.regulations, t.cge_regulations));
  const saving = useSave();
  const source = shownSource(t.regulations, t.cge_regulations);
  const save = async (value: string) => {
    const done = isRemoval(value) ? "Removed. The site shows CGE's text again." : 'Saved. The site shows it at once.';
    const r = await saving.run(() => req.send(req.setRegulations(t.slug, value)), { done });
    if (!r?.ok) return;
    if (isRemoval(value)) setText(t.cge_regulations);
    await onReload();
  };
  return (
    <AdminCard id="regulations-heading" title="Format & Regulations">
      <p className="muted">
        {REGULATIONS_SHOWN[source]} Its page and the tournaments FAQ both show them. Write in markdown: # for a heading, - for a bullet, **bold**, [words](/a/page/).
      </p>
      <textarea
        id="regulations-text"
        className="input-antique regulations-text"
        aria-labelledby="regulations-heading"
        value={text}
        maxLength={10000}
        rows={12}
        onChange={(e) => setText(e.target.value)}
      />
      {text.trim() !== '' && (source === 'ours' || text !== t.cge_regulations) && (
        <FieldGroup title="As the site shows it">
          <div className="panel-text">
            <Markdown text={text} />
          </div>
        </FieldGroup>
      )}
      <SaveBar save={saving}>
        <button
          type="button"
          className="btn-antique"
          onClick={() => void save(text)}
          disabled={!regulationsSavable(text, t.regulations, t.cge_regulations)}
        >
          Save
        </button>
        {source === 'ours' && (
          <button type="button" className="btn-antique" onClick={() => void save('')}>
            {t.cge_regulations !== '' ? "Use CGE's text again" : 'Remove'}
          </button>
        )}
      </SaveBar>
    </AdminCard>
  );
}

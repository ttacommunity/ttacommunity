/** A group's page: its name, type and description, then what it holds, chosen with Modify. */
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import type { AdminTournament, AdminTournamentRow, TournamentBrief } from '../lib/admin-api';
import { toggled } from '@ttac/shared/toggle';
import { candidatesFor, groupChange, membersOf } from '../lib/tournament-groups';
import { opensSettings, settingsHref } from '../lib/tournament-page';
import MoveButton from './MoveButton';
import Notice from './Notice';
import GroupFields from './GroupFields';
import TournamentTable from './TournamentTable';
import SaveBar, { SaveStatus } from './SaveBar';
import { useSave, type Save } from './useSave';
import AdminCard from './AdminCard';

type Kind = AdminTournamentRow['kind'];

/** GroupSettings edits a group's name, type, description and Hall of Fame panel and moves it, open when the address asks for it. */
function GroupSettings({ g, all, saving, onReload }: { g: AdminTournament; all: readonly AdminTournamentRow[]; saving: Save; onReload: () => Promise<void> }) {
  const [shown, setShown] = useState(() => opensSettings(new URLSearchParams(window.location.search)));
  const [name, setName] = useState(g.name);
  const [kind, setKind] = useState<Kind>(g.kind);
  const [description, setDescription] = useState(g.description);
  const [hallPanel, setHallPanel] = useState(g.hall_panel);
  const change = groupChange(g, { name, kind, description, hall_panel: hallPanel });
  const save = async () => {
    const r = await saving.run(change === null ? null : () => req.send(req.setTournament(g.slug, change)), { done: 'Saved' });
    if (r?.ok) await onReload();
  };
  return (
    <AdminCard
      id="group-settings-heading"
      title={
        <button type="button" className="btn-antique" onClick={() => setShown(!shown)} aria-expanded={shown}>
          Settings
        </button>
      }
    >
      {shown && (
        <>
          <GroupFields name={name} kind={kind} onName={setName} onKind={setKind} />
          <div className="note-box">
            <label htmlFor="group-description">Description</label>
            <textarea className="input-antique" id="group-description" value={description} maxLength={2000} rows={2} onChange={(e) => setDescription(e.target.value)} />
          </div>
          <div className="setting">
            <input id="group-hall-panel" type="checkbox" checked={hallPanel} onChange={(e) => setHallPanel(e.target.checked)} />
            <label htmlFor="group-hall-panel">
              <strong>Show as one panel in the Hall of Fame</strong>
              <span className="muted"> · Its tournaments share one panel, with their podiums and wins counted together; a gold counts as a win beside season champions</span>
            </label>
          </div>
          <SaveBar save={saving}>
            <button type="button" className="btn-antique" onClick={save} disabled={change === null}>
              Save
            </button>
          </SaveBar>
          <p>
            <MoveButton t={g} all={all} onReload={onReload} />
          </p>
        </>
      )}
    </AdminCard>
  );
}

/** Members lists what the group holds, each with its settings; Modify picks them from what matches its type. */
function Members({ g, all, onReload }: { g: TournamentBrief; all: readonly AdminTournamentRow[]; onReload: () => Promise<void> }) {
  const members = membersOf(all, g.slug);
  const [modifying, setModifying] = useState(false);
  const [chosen, setChosen] = useState<string[]>([]);
  const [everyType, setEveryType] = useState(false);
  const saving = useSave();
  const start = () => {
    setChosen(members.map((m) => m.slug));
    saving.reset();
    setModifying(true);
  };
  const done = async () => {
    const r = await saving.run(() => req.send(req.setMembers(g.slug, chosen)), { done: 'Saved' });
    if (!r?.ok) return;
    await onReload();
    setModifying(false);
  };
  const toggle = (slug: string) => setChosen((c) => toggled(c, slug));
  return (
    <AdminCard id="members-heading" title="In this group">
      {!modifying && (
        <>
          <p>
            <button type="button" className="btn-antique" onClick={start}>
              Modify
            </button> <SaveStatus save={saving} />
          </p>
          {members.length === 0 ? (
            <p className="muted">Nothing yet. Modify adds tournaments and groups.</p>
          ) : (
            <TournamentTable
              rows={members}
              all={all}
              caption={`What ${g.name} holds`}
              action={(t) => (
                <a className="btn-antique btn-compact" href={settingsHref(t.slug, t.is_group)} aria-label={`Settings for ${t.name}`}>
                  Settings
                </a>
              )}
            />
          )}
        </>
      )}
      {modifying && (
        <>
          <p>
            <button type="button" className="btn-antique" onClick={done}>
              Done
            </button>{' '}
            <button type="button" className="btn-antique" onClick={() => setModifying(false)}>
              Cancel
            </button>{' '}
            <label className="group-member">
              <input type="checkbox" checked={everyType} onChange={(e) => setEveryType(e.target.checked)} /> Show every type
            </label>{' '}
            <SaveStatus save={saving} prefix={`${chosen.length} chosen`} />
          </p>
          <Notice outcome={saving.refusal} onClose={saving.close} />
          <TournamentTable
            rows={candidatesFor(all, g.slug, everyType)}
            all={all}
            details
            caption={`What ${g.name} can hold`}
            action={(t) => (
              <button
                type="button"
                className="btn-antique"
                aria-pressed={chosen.includes(t.slug)}
                aria-label={`${chosen.includes(t.slug) ? 'Remove' : 'Add'} ${t.name}`}
                onClick={() => toggle(t.slug)}
              >
                {chosen.includes(t.slug) ? 'Remove' : 'Add'}
              </button>
            )}
          />
        </>
      )}
    </AdminCard>
  );
}

/** GroupPage shows a group's settings at the top, then what it holds. */
export default function GroupPage({ g, all, onReload }: { g: AdminTournament; all: readonly AdminTournamentRow[]; onReload: () => Promise<void> }) {
  // Held here, so the settings' Saved outlives the remount their new values cause.
  const saving = useSave();
  return (
    <>
      <GroupSettings key={`${g.name}-${g.kind}-${g.description}-${g.parent}-${g.hall_panel}`} g={g} all={all} saving={saving} onReload={onReload} />
      <Members g={g} all={all} onReload={onReload} />
    </>
  );
}

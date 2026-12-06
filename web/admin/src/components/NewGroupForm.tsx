/** A form that makes a group of related tournaments, or a tournament, from its name and type, then opens its page. */
import { useState, type SubmitEvent } from 'react';
import * as req from '../lib/admin-requests';
import type { AdminTournamentRow } from '../lib/admin-api';
import { newGroupBody } from '../lib/tournament-groups';
import { settingsHref } from '../lib/tournament-page';
import GroupFields from './GroupFields';
import SaveBar from './SaveBar';
import { useSave } from './useSave';

type Kind = AdminTournamentRow['kind'];

/** NewGroupForm makes an empty group, or with tournament a hidden tournament in no ranking, and goes to its page, where
 * its members, or its settings and seasons, are chosen. */
export default function NewGroupForm({ tournament = false }: { tournament?: boolean }) {
  const [name, setName] = useState('');
  const [kind, setKind] = useState<Kind>(tournament ? 'cup' : 'series');
  const what = tournament ? 'tournament' : 'group';
  const saving = useSave();
  const make = async (e: SubmitEvent) => {
    e.preventDefault();
    const body = newGroupBody(name, kind, tournament);
    if (body === null) return;
    const r = await saving.run(() => req.send<{ slug: string }>(req.newGroup(body)), { done: 'Made', working: 'Making…' });
    if (r?.ok) window.location.href = settingsHref(r.data.slug);
  };
  return (
    <form className="new-group" onSubmit={make} aria-labelledby={`new-${what}-heading`}>
      <h3 id={`new-${what}-heading`}>New {what}</h3>
      {tournament && <p className="muted">It starts hidden and in no ranking: set both in its settings before moving a rated season into it.</p>}
      <GroupFields name={name} kind={kind} tournament={tournament} onName={setName} onKind={setKind} />
      <SaveBar save={saving}>
        <button type="submit" className="btn-antique" disabled={newGroupBody(name, kind) === null}>
          Make the {what}
        </button>
      </SaveBar>
    </form>
  );
}

/** Rulesets, for admins: how the engine works out a podium, each with the tournaments that use it, to make, edit or remove. */
import { useEffect, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { useDialog } from '@ttac/shared/Dialog';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { outcomeOf, succeeded, type Outcome } from '../lib/outcome';
import { manyUse, rulesetSummary, usersOf, type Ruleset } from '../lib/rulesets';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import Notice, { Loading } from './Notice';
import RulesetSheet from './RulesetSheet';

export default function RulesetsPanel() {
  const [list, setList] = useState<Load<Ruleset[]>>({ kind: 'loading' });
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [editing, setEditing] = useState<{ ruleset: Ruleset | null; opener: HTMLElement } | null>(null);
  const dialog = useDialog();
  const load = async () => setList(loadOf(await req.send<Ruleset[]>(req.rulesets)));
  useEffect(() => {
    void load();
  }, []);
  const remove = async (r: Ruleset, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Remove the ${r.name} ruleset?`, text: 'No tournament uses it.', action: 'Remove ruleset', final: true }, opener);
    if (!sure) return;
    setOutcome(outcomeOf(await req.send(req.removeRuleset(r.id)), `Removed ${r.name}.`, 'rulesets'));
    await load();
  };
  return (
    <AdminCard id="rulesets-heading" title="Rulesets">
      {dialog.element}
      <p className="muted">
        How the engine works out a podium from the games. A tournament goes by the ruleset chosen in its settings, and a season whose rules differ by its
        own. A tie decided by lot or a player punished is a ruling, not a ruleset: set that season&apos;s podium by hand.
      </p>
      <p>
        <button type="button" className="btn-antique" onClick={(e) => setEditing({ ruleset: null, opener: e.currentTarget })}>
          Add a ruleset
        </button>
      </p>
      <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      <Loading load={list} what="the rulesets" />
      {list.kind === 'ready' && (
        <AdminTable caption="The rulesets, each with how it ranks and what uses it">
          <thead>
            <tr>
              <th>Ruleset</th>
              <th>How it ranks</th>
              <th>Used by</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            {list.data.map((r) => (
              <tr key={r.id}>
                <td>{r.name}</td>
                <td>{rulesetSummary(r)}</td>
                <td>
                  {r.used_by.length === 0 && <span className="muted">Nothing</span>}
                  {manyUse(r.used_by) ? (
                    <details>
                      <summary>{usersOf(r.used_by)}</summary>
                      {r.used_by.join(', ')}
                    </details>
                  ) : (
                    r.used_by.join(', ')
                  )}
                </td>
                <td>
                  <button type="button" className="btn-antique btn-compact" onClick={(e) => setEditing({ ruleset: r, opener: e.currentTarget })}>
                    Edit
                  </button>{' '}
                  {r.used_by.length === 0 && (
                    <button type="button" className="btn-antique btn-compact" onClick={(e) => void remove(r, e.currentTarget)}>
                      Remove
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </AdminTable>
      )}
      {editing !== null && (
        <RulesetSheet
          ruleset={editing.ruleset}
          opener={editing.opener}
          onSaved={(message) => {
            setOutcome(succeeded(message, 'rulesets'));
            void load();
          }}
          onClose={() => setEditing(null)}
        />
      )}
    </AdminCard>
  );
}

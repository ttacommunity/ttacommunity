/** The sheet that makes or edits a ruleset: its name, where a podium comes from, what players rank by, how ties are split, and who shares a place. */
import { useRef, useState, type SubmitEvent } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import * as req from '../lib/admin-requests';
import { refused, type Outcome } from '../lib/outcome';
import {
  BLANK, LEVELS, MORE_LEVEL, PODIUMS, RANKS, ranksPlayers, rulesetChanged, savedRuleset, settingOf, sharesPlaces, TEAMS_LEVEL, TIES, tiesOf, TWO_LEVEL, usersOf, withPodium, withTies, type Ruleset,
} from '../lib/rulesets';
import Notice from './Notice';

interface Props {
  /** The ruleset to edit, or null to make one. */
  ruleset: Ruleset | null;
  opener: HTMLElement;
  /** Runs once it is saved, with what to say about it. */
  onSaved: (message: string) => void;
  onClose: () => void;
}

/** Pick is a labelled select of a rule's choices. */
function Pick<T extends string>({ label, value, choices, onChange }: { label: string; value: T; choices: readonly { value: T; label: string }[]; onChange: (v: T) => void }) {
  return (
    <label>
      {label}
      <select className="input-antique" value={value} onChange={(e) => onChange(e.target.value as T)}>
        {choices.map((c) => (
          <option key={c.value} value={c.value}>
            {c.label}
          </option>
        ))}
      </select>
    </label>
  );
}

export default function RulesetSheet({ ruleset, opener, onSaved, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const saved = ruleset === null ? BLANK : settingOf(ruleset);
  const [draft, setDraft] = useState(saved);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const id = `ruleset-${ruleset?.id ?? 'new'}`;
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await req.send(ruleset === null ? req.addRuleset(draft) : req.setRuleset(ruleset.id, draft));
    if (!r.ok) return setOutcome(refused(r.message, id));
    onSaved(savedRuleset(draft.name.trim(), ruleset?.used_by ?? []));
    dialog.current?.close();
  };
  return (
    <Sheet
      dialog={dialog}
      id={id}
      title={ruleset === null ? 'New ruleset' : ruleset.name}
      opener={opener}
      onClose={onClose}
      actions={
        <>
          <button type="button" className="btn-quiet" onClick={() => dialog.current?.close()}>
            Cancel
          </button>
          <button type="submit" form={`${id}-form`} className="btn-antique" disabled={!rulesetChanged(saved, draft)}>
            {ruleset === null ? 'Add' : 'Save'}
          </button>
        </>
      }
    >
      <form id={`${id}-form`} className="sheet-body" onSubmit={(e) => void save(e)}>
        {ruleset !== null && ruleset.used_by.length > 0 && <p className="muted">A change applies to {usersOf(ruleset.used_by)} from the next engine run.</p>}
        <div className="admin-add">
          <label>
            Name
            <input className="input-antique" value={draft.name} maxLength={60} onChange={(e) => setDraft({ ...draft, name: e.target.value })} required />
          </label>
          <label className="title-reason">
            Description
            <input className="input-antique" value={draft.description} maxLength={600} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
          </label>
        </div>
        <SheetSection title="Podium">
          <div className="admin-add">
            <Pick label="Comes from" value={draft.podium} choices={PODIUMS} onChange={(podium) => setDraft(withPodium(draft, podium))} />
            {ranksPlayers(draft.podium) && <Pick label="Players rank by" value={draft.rank_by} choices={RANKS} onChange={(rank_by) => setDraft({ ...draft, rank_by })} />}
          </div>
        </SheetSection>
        {sharesPlaces(draft.podium) && (
          <SheetSection title="Players level">
            <div className="admin-add">
              {ranksPlayers(draft.podium) && (
                <>
                  <Pick label="Split by" value={tiesOf(draft)} choices={TIES} onChange={(ties) => setDraft(withTies(draft, ties))} />
                  {tiesOf(draft) === 'own' && (
                    <>
                      <Pick label="Two level" value={draft.tiebreak_2p ?? ''} choices={TWO_LEVEL} onChange={(tiebreak_2p) => setDraft({ ...draft, tiebreak_2p })} />
                      <Pick label="Three or more level" value={draft.tiebreak_3p_plus ?? ''} choices={MORE_LEVEL} onChange={(tiebreak_3p_plus) => setDraft({ ...draft, tiebreak_3p_plus })} />
                    </>
                  )}
                </>
              )}
              <Pick label="Still level" value={draft.level_places} choices={LEVELS} onChange={(level_places) => setDraft({ ...draft, level_places })} />
            </div>
          </SheetSection>
        )}
        {draft.team_tiebreaks !== null && (
          <SheetSection title="Teams level">
            <div className="admin-add">
              <Pick label="Split by" value={draft.team_tiebreaks} choices={TEAMS_LEVEL} onChange={(team_tiebreaks) => setDraft({ ...draft, team_tiebreaks })} />
            </div>
          </SheetSection>
        )}
        <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      </form>
    </Sheet>
  );
}

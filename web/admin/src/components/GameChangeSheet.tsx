/** The sheet that changes a game: add one to a group, remove one, replace one with a new game, or record the organisers' ruling on one, each with its reason; or edits a change, making it again as the form then says. */
import { useRef, useState, type SubmitEvent } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import Segmented from '@ttac/shared/Segmented';
import * as req from '../lib/admin-requests';
import { ACTIONS, changeBody, emptyEntry, entryFrom, pointsFrom, type Action, type ChangeableGame, type ChangeForm, type EntryForm, type PickedGroup, type PointsForm } from '../lib/game-changes';
import { refused, type Outcome } from '../lib/outcome';
import GameEntryFields from './GameEntryFields';
import GameFind from './GameFind';
import GroupPick from './GroupPick';
import RulingFields from './RulingFields';
import Notice from './Notice';

interface Props {
  opener: HTMLElement;
  /** The change to edit, with its id and the form it starts from; a new change when left out. */
  editing?: { id: number; form: ChangeForm };
  /** Runs once the change is made or saved, with what to say about it. */
  onSaved: (message: string) => void;
  onClose: () => void;
}

const DONE: Record<Action, string> = {
  add: 'Added the game. It is rated from the next run.',
  remove: 'Removed the game. It is kept here, and left out from the next run.',
  replace: 'Replaced the game. The new game is rated from the next run.',
  ruling: 'Recorded the ruling. Its points count from the next run; ratings stay as they are.',
};

const FIND: Record<Exclude<Action, 'add'>, string> = {
  remove: 'The game to remove',
  replace: 'The game to replace',
  ruling: 'The game ruled on',
};

export default function GameChangeSheet({ opener, editing, onSaved, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const start = editing?.form;
  const [action, setAction] = useState<Action>(start?.action ?? 'add');
  const [found, setFound] = useState<ChangeableGame | null>(start?.found ?? null);
  const [group, setGroup] = useState<PickedGroup | null>(start?.group ?? null);
  const [entry, setEntry] = useState<EntryForm>(start?.entry ?? emptyEntry());
  const [points, setPoints] = useState<PointsForm[]>(start?.points ?? []);
  const [reason, setReason] = useState(start?.reason ?? '');
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const id = editing === undefined ? 'game-change' : `game-change-${editing.id}`;
  const failed = (message: string) => setOutcome(refused(message, id));
  const find = (g: ChangeableGame | null) => {
    setFound(g);
    setOutcome(null);
    if (g !== null) setEntry(entryFrom(g));
    setPoints(g === null ? [] : pointsFrom(g));
  };
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const b = changeBody(action, { game: found?.id, group: group?.id, entry, points, reason });
    if (!b.ok) return failed(b.message);
    const r = await req.send(editing === undefined ? req.makeGameChange(b.body) : req.editGameChange(editing.id, b.body));
    if (!r.ok) return failed(r.message);
    onSaved(editing === undefined ? DONE[action] : 'Saved the change. It counts from the next run.');
    dialog.current?.close();
  };

  return (
    <Sheet
      dialog={dialog}
      id={id}
      title={editing === undefined ? 'Change a game' : 'Edit a game change'}
      opener={opener}
      onClose={onClose}
      actions={
        <>
          <button type="button" className="btn-quiet" onClick={() => dialog.current?.close()}>
            Cancel
          </button>
          <button type="submit" form={`${id}-form`} className="btn-antique">
            {editing === undefined && action !== 'ruling' ? ACTIONS.find((a) => a.value === action)?.label : 'Save'}
          </button>
        </>
      }
    >
      <form id={`${id}-form`} className="sheet-body" onSubmit={(e) => void save(e)}>
        <Segmented<Action> label="Change" options={ACTIONS} value={action} onChange={setAction} />
        {action === 'add' ? (
          <SheetSection title="Where">
            <GroupPick current={group?.label} onPick={setGroup} onFailed={failed} />
          </SheetSection>
        ) : (
          <SheetSection title={FIND[action]}>
            <GameFind found={found} onFound={find} onFailed={failed} />
          </SheetSection>
        )}
        {action === 'ruling' && found !== null && (
          <SheetSection title="Points under the ruling">
            <RulingFields points={points} onChange={setPoints} />
          </SheetSection>
        )}
        {(action === 'add' || action === 'replace') && (
          <SheetSection title="The new game">
            <GameEntryFields entry={entry} onChange={setEntry} next={action === 'add' ? (group?.next ?? null) : null} />
          </SheetSection>
        )}
        <SheetSection title="Why">
          <div className="field-row">
            <label>
              {action === 'ruling' ? 'Reason (players see it beside the game)' : 'Reason (shown in admin only)'}
              <textarea className="input-antique" value={reason} maxLength={1000} rows={2} required onChange={(e) => setReason(e.target.value)} />
            </label>
          </div>
        </SheetSection>
        <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      </form>
    </Sheet>
  );
}

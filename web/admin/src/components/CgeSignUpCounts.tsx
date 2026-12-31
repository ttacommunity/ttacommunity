/** The cells of a table row that count a stage's players by where each stands, and the column headers above them. */
import { count } from '@ttac/shared/numbers';
import { STATUS_LABELS, type SignUpStage } from '../lib/cge-sign-ups';

const ORDER = ['joined', 'waiting', 'invited', 'requested', 'declined', 'blocked', 'not_participating'] as const;
/** The statuses a list of tournaments counts: those that say how a stage is filling. */
const FILLING = ['joined', 'waiting', 'invited', 'declined'] as const;

/** Which statuses a table counts: every one, or only those that say how a stage is filling. */
type Counts = 'all' | 'filling';

/** CountHeaders are the column headers, one a status, in the order CountCells counts them. */
export function CountHeaders({ counts }: { counts: Counts }) {
  return (
    <>
      {(counts === 'all' ? ORDER : FILLING).map((status) => (
        <th key={status} scope="col">
          {STATUS_LABELS[status]}
        </th>
      ))}
    </>
  );
}

/** CountCells are a stage's players by status; empty cells for a stage whose players were never read, or for no stage. */
export function CountCells({ stage, counts }: { stage: SignUpStage | undefined; counts: Counts }) {
  const read = stage !== undefined && stage.players_read_at !== undefined;
  return (
    <>
      {(counts === 'all' ? ORDER : FILLING).map((status) => (
        <td key={status}>{read ? count(stage.players[status]) : ''}</td>
      ))}
    </>
  );
}

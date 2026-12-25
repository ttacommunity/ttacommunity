/** A table's players in turn order, one row a seat: its number, the player, arrows moving them a seat up or down, and a button removing them. */
import { tr } from '@ttac/shared/i18n';
import Inset from '@ttac/shared/Inset';
import MoveButtons from '@ttac/shared/MoveButtons';
import './SeatOrder.css';

interface Props {
  players: readonly string[];
  /** Moves the player at from to seat index to. */
  onMove: (from: number, to: number) => void;
  onRemove: (index: number) => void;
}

/** SeatOrder lists players from seat 1 down; nothing while there are none. */
export default function SeatOrder({ players, onMove, onRemove }: Props) {
  if (players.length === 0) return null;
  return (
    <ol className="seat-order" aria-label={tr('Seats in turn order')}>
      {players.map((name, i) => (
        <li key={name}>
          <Inset form="row">
            <span>
              <span className="tag">{tr('Seat {seat}', { seat: i + 1 })}</span> {name}
            </span>
            <span className="seat-order-actions">
              <MoveButtons index={i} count={players.length} what={name} onMove={(step) => onMove(i, i + step)} />
              <button type="button" className="btn-icon btn-compact" onClick={() => onRemove(i)} aria-label={tr('Remove {name}', { name })} title={tr('Remove')}>
                ✕
              </button>
            </span>
          </Inset>
        </li>
      ))}
    </ol>
  );
}

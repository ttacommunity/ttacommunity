/** MoveButtons move an item of a list a place up or down: an arrow each way it can go, none at the ends, each keeping its place. */
import { tr } from './i18n';
import { moveArrows } from './move';

interface Props {
  index: number;
  count: number;
  /** What moves, as the buttons name it for screen readers: "Move {what} up". */
  what: string;
  /** Called with -1 to move up, 1 to move down. */
  onMove: (step: -1 | 1) => void;
}

export default function MoveButtons({ index, count, what, onMove }: Props) {
  const { up, down } = moveArrows(index, count);
  return (
    <span className="move-buttons">
      {up && (
        <button type="button" className="btn-icon btn-compact move-up" onClick={() => onMove(-1)} aria-label={tr('Move {name} up', { name: what })} title={tr('Move up')}>
          ↑
        </button>
      )}
      {down && (
        <button type="button" className="btn-icon btn-compact move-down" onClick={() => onMove(1)} aria-label={tr('Move {name} down', { name: what })} title={tr('Move down')}>
          ↓
        </button>
      )}
    </span>
  );
}

/** A list put in order by hand, one row an item: its number, its name, arrows moving it a place up or down, and, where items can be removed, a button removing it. */
import { tr } from './i18n';
import Inset from './Inset';
import MoveButtons from './MoveButtons';
import { placeTyped } from './move';

/** One item of the list: key tells it from the others; tag, when given, is a label beside its name. */
export interface OrderItem {
  key: string;
  name: string;
  tag?: string;
}

interface Props {
  items: readonly OrderItem[];
  /** What the list holds, as screen readers name it. */
  label: string;
  /** seats numbers each row "Seat 1", "Seat 2"…; places numbers it in a field, and typing another place there moves it. */
  counts: 'seats' | 'places';
  /** Moves the item at from to index to. */
  onMove: (from: number, to: number) => void;
  /** Removes the item at index; without it, no row has a remove button. */
  onRemove?: (index: number) => void;
}

/** OrderList lists items from the first down; nothing while there are none. */
export default function OrderList({ items, label, counts, onMove, onRemove }: Props) {
  if (items.length === 0) return null;
  return (
    <ol className="order-list" aria-label={label}>
      {items.map((item, i) => (
        <li key={item.key}>
          <Inset form="row">
            <span>
              {counts === 'seats' ? (
                <span className="tag">{tr('Seat {seat}', { seat: i + 1 })}</span>
              ) : (
                <PlaceField key={`${item.key}@${i}`} index={i} count={items.length} name={item.name} onMove={onMove} />
              )}{' '}
              {item.name}
              {item.tag !== undefined && <> <span className="tag">{item.tag}</span></>}
            </span>
            <span className="order-list-actions">
              <MoveButtons index={i} count={items.length} what={item.name} onMove={(step) => onMove(i, i + step)} />
              {onRemove !== undefined && (
                <button type="button" className="btn-icon btn-compact" onClick={() => onRemove(i)} aria-label={tr('Remove {name}', { name: item.name })} title={tr('Remove')}>
                  ✕
                </button>
              )}
            </span>
          </Inset>
        </li>
      ))}
    </ol>
  );
}

/** PlaceField shows a row's place; a place typed there (Enter, or leaving the field) moves the row to it, and anything else puts the place back. */
function PlaceField({ index, count, name, onMove }: { index: number; count: number; name: string; onMove: (from: number, to: number) => void }) {
  const go = (field: HTMLInputElement) => {
    const to = placeTyped(field.value, count);
    if (to === null || to === index) field.value = String(index + 1);
    else onMove(index, to);
  };
  return (
    <input
      className="input-antique order-list-place"
      type="text"
      inputMode="numeric"
      defaultValue={index + 1}
      aria-label={tr('Place of {name}', { name })}
      onBlur={(e) => go(e.currentTarget)}
      onKeyDown={(e) => {
        if (e.key === 'Enter') go(e.currentTarget);
      }}
    />
  );
}

/** Chip is one chosen filter, with a button that removes it. */
import type { ReactNode } from 'react';

interface Props {
  children: ReactNode;
  /** What removing does, for screen readers and the hover: "Remove Ann". */
  removeLabel: string;
  onRemove: () => void;
}

export default function Chip({ children, removeLabel, onRemove }: Props) {
  return (
    <span className="chip">
      {children}
      <button type="button" className="chip-remove" onClick={onRemove} title={removeLabel} aria-label={removeLabel}>
        ✕
      </button>
    </span>
  );
}

/** Chip is a chosen filter, or a name in a list, with a button or link that removes it (or puts back one taken out). */
import type { MouseEvent, ReactNode } from 'react';

/** What the chip's button does: runs onRemove, or follows link, an address without it. */
type Removes = { onRemove: () => void; link?: never } | { link: { href: string; onClick?: (e: MouseEvent<HTMLAnchorElement>) => void }; onRemove?: never };

type Props = Removes & {
  children: ReactNode;
  /** What the button does, for screen readers and the hover: "Remove Ann". */
  removeLabel: string;
  /** It excludes what it names. */
  out?: boolean;
  /** Its button puts back what was taken out, rather than removing it. */
  restores?: boolean;
};

export default function Chip({ children, removeLabel, out = false, restores = false, onRemove, link }: Props) {
  const mark = restores ? '+' : '✕';
  return (
    <span className={out ? 'chip chip-out' : 'chip'}>
      {children}
      {link === undefined ? (
        <button type="button" className="chip-remove" onClick={onRemove} title={removeLabel} aria-label={removeLabel}>
          {mark}
        </button>
      ) : (
        <a className="chip-remove" href={link.href} onClick={link.onClick} title={removeLabel} aria-label={removeLabel}>
          {mark}
        </a>
      )}
    </span>
  );
}

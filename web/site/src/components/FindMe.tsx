/** The Find me button beside a long table's search: it takes a signed-in player to their own row, and says when there is none. */
import { tr } from '@ttac/shared/i18n';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { browserStorage } from '@ttac/shared/storage';
import { myPlayer, seemsSignedIn, sharedMe } from '../lib/account';
import './FindMe.css';

/** useMyPlayer is the player the reader is signed in as, null while unknown and for anyone linked to none. */
export function useMyPlayer(apiUrl: string): string | null {
  const [player, setPlayer] = useState<string | null>(null);
  useEffect(() => {
    if (!seemsSignedIn(browserStorage())) return;
    let alive = true;
    sharedMe(apiUrl)
      .then((me) => alive && setPlayer(myPlayer(me)))
      .catch(() => {
        // The table works without the button.
      });
    return () => {
      alive = false;
    };
  }, [apiUrl]);
  return player;
}

/** bring opens the fold a row is in, scrolls to it and gives it the keyboard's focus. */
function bring(row: HTMLTableRowElement) {
  const fold = row.closest('details');
  if (fold !== null) fold.open = true;
  row.tabIndex = -1;
  row.focus({ preventScroll: true });
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  row.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'center' });
}

/** RowRef goes on the reader's own row. */
export type RowRef = (row: HTMLTableRowElement | null) => void;

/** useOwnRow gives the ref for the reader's own row, and find, which goes to it: at once, or when the table next draws it. */
export function useOwnRow(): { row: RowRef; find: () => void } {
  const drawn = useRef<HTMLTableRowElement | null>(null);
  const wanted = useRef(false);
  const [asks, setAsks] = useState(0);
  const go = useCallback(() => {
    if (!wanted.current || drawn.current === null) return;
    wanted.current = false;
    bring(drawn.current);
  }, []);
  const row = useCallback<RowRef>(
    (el) => {
      drawn.current = el;
      go();
    },
    [go],
  );
  useEffect(go, [asks, go]);
  const find = useCallback(() => {
    wanted.current = true;
    setAsks((n) => n + 1);
  }, []);
  return { row, find };
}

interface Props {
  /** The reader's player, from useMyPlayer; the button shows only for one. */
  player: string | null;
  onFind: () => void;
  /** Why the reader's row was not found, once asked. */
  note?: ReactNode;
}

/** FindMe draws the button, with the note beside it. */
export default function FindMe({ player, onFind, note }: Props) {
  if (player === null) return null;
  return (
    <div className="find-me">
      <button type="button" className="btn-antique" onClick={onFind} title={tr('Go to your own row')}>
        {tr('Find me')}
      </button>
      <span role="status">{note}</span>
    </div>
  );
}

/** A line saying where a ready check stands, with the "I'm Ready" button while the player may say they are. */
import { tr } from '@ttac/shared/i18n';
import type { ReactNode } from 'react';
import './ReadyBar.css';

type Props = { children: ReactNode; /** Says the player is ready; no button when left out. */ onReady?: () => void; busy?: boolean };

/** ReadyBar shows children and, given onReady, the button that calls it. */
export default function ReadyBar({ children, onReady, busy = false }: Props) {
  return (
    <div className="ready-bar">
      <span>{children}</span>
      {onReady !== undefined && (
        <button type="button" className="btn-antique" disabled={busy} onClick={onReady}>
          {tr("I'm Ready")}
        </button>
      )}
    </div>
  );
}

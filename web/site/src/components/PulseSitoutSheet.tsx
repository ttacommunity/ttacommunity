/** Modal condolence notice shown when a player was left unmatched and holds priority for their next queue. */
import { useRef, useState } from 'react';
import Sheet from '@ttac/shared/Sheet';
import CheckOption from './CheckOption';

interface Props {
  missedCount: number;
  opener: HTMLElement;
  onClose: (dontShowAgain: boolean) => void;
}

/** PulseSitoutSheet tells the player they missed out on the last slot and have priority next time. */
export default function PulseSitoutSheet({ missedCount, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [dontShowAgain, setDontShowAgain] = useState(false);
  const closedByButton = useRef(false);

  const finish = (muted: boolean) => {
    closedByButton.current = true;
    dialog.current?.close();
    onClose(muted);
  };

  return (
    <Sheet
      dialog={dialog}
      id="pulse-sitout-notice"
      title="Sorry you missed out on the last slot"
      opener={opener}
      onClose={() => {
        if (!closedByButton.current) onClose(dontShowAgain);
      }}
      actions={
        <button type="button" className="btn-antique" onClick={() => finish(dontShowAgain)}>
          Got it
        </button>
      }
    >
      <div className="sheet-body">
        <p>
          We couldn&apos;t fit everyone into a game this time{missedCount > 1 ? ` (${missedCount} slots in a row)` : ''} due to
          the queue numbers and mode preferences.
        </p>
        <p>
          <strong>Good news:</strong> you automatically have <strong>priority</strong> the next time you queue and confirm
          ready, so you&apos;ll be seated ahead of others if a slot needs to leave someone out again.
        </p>
        <CheckOption
          label="Don't show this message again"
          help="You will still keep your queue priority automatically."
          checked={dontShowAgain}
          onChange={setDontShowAgain}
        />
      </div>
    </Sheet>
  );
}

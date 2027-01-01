/** Modal condolence notice shown when a player was left unmatched and holds priority for their next queue. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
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
      title={tr('Sorry you missed out on the last slot')}
      opener={opener}
      onClose={() => {
        if (!closedByButton.current) onClose(dontShowAgain);
      }}
      actions={
        <button type="button" className="btn-antique" onClick={() => finish(dontShowAgain)}>
          {tr('Got it')}
        </button>
      }
    >
      <div className="sheet-body">
        <p>
          {missedCount > 1
            ? tr("We couldn't fit everyone into a game this time ({count} slots in a row) due to the queue numbers and mode preferences.", { count: missedCount })
            : tr("We couldn't fit everyone into a game this time due to the queue numbers and mode preferences.")}
        </p>
        <p>
          <Tr
            text="<1>Good news:</1> you automatically have <2>priority</2> the next time you queue and confirm ready, so you'll be seated ahead of others if a slot needs to leave someone out again."
            parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]}
          />
        </p>
        <p>
          <Tr
            text="Curious how slot matchmaking and priority work? <1>Read the FAQ</1>."
            parts={[(words) => <a href="/pulse/faq/#queue-priority">{words}</a>]}
          />
        </p>
        <CheckOption
          label={tr("Don't show this message again")}
          help={tr('You will still keep your queue priority automatically.')}
          checked={dontShowAgain}
          onChange={setDontShowAgain}
        />
      </div>
    </Sheet>
  );
}

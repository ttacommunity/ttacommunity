/** Non-dismissable warning modal shown each time a player with frequent recent timeouts enters a TTA Pulse slot. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef } from 'react';
import Sheet from '@ttac/shared/Sheet';

interface Props {
  opener: HTMLElement;
  timeouts: number;
  games: number;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** PulseTimeoutWarningSheet requires players flagged for frequent timeouts to acknowledge lower priority each time they join a slot. */
export default function PulseTimeoutWarningSheet({ opener, timeouts, games, busy = false, onConfirm, onCancel }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const confirmed = useRef(false);
  const pct = games > 0 ? Math.round((timeouts / games) * 100) : 0;

  const confirm = () => {
    confirmed.current = true;
    dialog.current?.close();
    onConfirm();
  };

  const cancel = () => {
    dialog.current?.close();
  };

  return (
    <Sheet
      dialog={dialog}
      id="pulse-timeout-warning"
      title={tr('Frequent Timeouts — Lower Queue Priority')}
      opener={opener}
      onClose={() => {
        if (!confirmed.current) onCancel();
      }}
      actions={
        <>
          <button type="button" className="btn-quiet" disabled={busy} onClick={cancel}>
            {tr('Cancel')}
          </button>
          <button type="button" className="btn-antique" disabled={busy} onClick={confirm}>
            {tr('I understand — join the queue')}
          </button>
        </>
      }
    >
      <div className="sheet-body">
        {games > 0 && (
          <p>
            <Tr
              text="You have timed out in <1>{timeouts} of your last {games} Pulse games ({pct}%)</1>."
              values={{ timeouts, games, pct }}
              parts={[(words) => <strong>{words}</strong>]}
            />
          </p>
        )}
        <p>
          <Tr
            text="Timeouts can happen for many reasons. However, players who time out regularly are placed at the <1>lowest queue priority</1> whenever an odd number of players requires someone to sit out — regardless of rating, wait time, or prior sit-outs."
            parts={[(words) => <strong>{words}</strong>]}
          />
        </p>
        <p>{tr('If you are experiencing technical issues that cause timeouts, please contact an admin so we can help.')}</p>
        <p>
          <Tr
            text="<1>Do not bad-manner time out:</1> if you no longer want to continue a game, please <2>resign</2> instead of letting your clock run out. Repeated violations may result in a ban."
            parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]}
          />
        </p>
      </div>
    </Sheet>
  );
}

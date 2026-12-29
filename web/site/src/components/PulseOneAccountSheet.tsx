/** One-time confirmation modal shown before a player joins their first TTA Pulse slot. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef } from 'react';
import Sheet from '@ttac/shared/Sheet';

interface Props {
  opener: HTMLElement;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** PulseOneAccountSheet requires first-time Pulse entrants to confirm the one-account-per-player rule before queuing. */
export default function PulseOneAccountSheet({ opener, busy = false, onConfirm, onCancel }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const confirmed = useRef(false);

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
      id="pulse-one-account-confirm"
      title={tr('One Account Per Player (No Smurfs)')}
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
            {tr('I understand and confirm that this is my first and only account in the competition')}
          </button>
        </>
      }
    >
      <div className="sheet-body">
        <p>
          <Tr
            text="Pulse recalibration relies on every entrant playing under <1>one account only</1>. Smurf or alternate accounts artificially inject uncalibrated outliers into the rating graph, distort early calibration priors for everyone they meet, and fundamentally undermine the fairness of the system — smurfing is strictly forbidden and may lead to season disqualification or a Pulse ban."
            parts={[(words) => <strong>{words}</strong>]}
          />
        </p>
      </div>
    </Sheet>
  );
}

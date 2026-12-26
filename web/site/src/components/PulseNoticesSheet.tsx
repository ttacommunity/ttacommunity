/** The sheet a player sees after their first join: how to be told their ready check is open, each way with its switch. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import CheckOption from './CheckOption';
import PulseSoundOption from './PulseSoundOption';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import useDeviceNotices from './useDeviceNotices';
import InstallSite from './InstallSite';

interface Props {
  apiUrl: string;
  /** The button that opened the sheet, given back the focus when it closes. */
  opener: HTMLElement;
  onClose: () => void;
  sound: boolean;
  onSound: (on: boolean) => void;
  /** Whether ready checks go to the player's devices, and saving a change to it. */
  devicesWanted: boolean;
  onDevicesWanted: (on: boolean) => void;
}

/** PulseNoticesSheet asks about the chime, this device's notifications and Discord, changed at once and kept in settings. */
export default function PulseNoticesSheet({ apiUrl, opener, onClose, sound, onSound, devicesWanted, onDevicesWanted }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <Sheet
      dialog={dialog}
      id="pulse-notices"
      title={tr('Hear when your game is ready')}
      opener={opener}
      onClose={onClose}
      actions={
        <button type="button" className="btn-antique" onClick={() => dialog.current?.close()}>
          {tr('Done')}
        </button>
      }
    >
      <div className="sheet-body">
        <p>
          {tr('Your ready check opens two minutes before the slot, and you confirm you are there. Choose how you hear about it. You can change these any time in your Pulse settings.')}
        </p>
        <SheetSection title={tr('In this tab')}>
          <PulseSoundOption enabled={sound} onChange={onSound} />
        </SheetSection>
        <SheetSection title={tr('On this device')}>
          <ReadyChecksHere apiUrl={apiUrl} wanted={devicesWanted} onWanted={onDevicesWanted} />
        </SheetSection>
        <SheetSection title={tr('On Discord')}>
          <p><Tr text="A message from our bot needs a Discord sign-in and a place in the TTA Discord. Set it up in your <1>notification settings</1>." parts={[(words) => <a href="/account/?back=/pulse/#notifications">{words}</a>]} /></p>
        </SheetSection>
      </div>
    </Sheet>
  );
}

/**
 * ReadyChecksHere is one switch for ready checks on this device: on, it turns this device's notifications on and asks
 * for ready checks on devices; off, it stops ready checks and leaves the device's notifications as they are.
 */
function ReadyChecksHere({ apiUrl, wanted, onWanted }: { apiUrl: string; wanted: boolean; onWanted: (on: boolean) => void }) {
  const d = useDeviceNotices(apiUrl);
  if (d.kind === null) return null;
  if (d.kind === 'none') {
    return (
      <>
        <p>{tr('This browser cannot show notifications.')}</p>
        <InstallSite />
      </>
    );
  }
  const on = d.on && wanted;
  return (
    <>
      <CheckOption
        label={tr('Tell this device when my ready check opens')}
        help={
          d.kind === 'push'
            ? tr('Even when the site is closed.')
            : tr('While the site is open in a tab.')
        }
        checked={on}
        disabled={d.busy}
        onChange={(next) => {
          if (!next) {
            onWanted(false);
            return;
          }
          void (d.on ? Promise.resolve(true) : d.change(true)).then((ok) => ok && onWanted(true));
        }}
      />
      {on && (
        <button type="button" className="btn-quiet" disabled={d.busy} onClick={d.test}>
          {tr('Test notification')}
        </button>
      )}
      <InstallSite />
      <span role="status">{d.outcome !== null && <OutcomeNotice kind={d.outcome.kind} text={d.outcome.text} onClose={d.clearOutcome} />}</span>
    </>
  );
}

/** The sheet a player sees after their first join: how to be told their ready check is open, each way with its switch. */
import { useRef } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import CheckOption from './CheckOption';
import PulseSoundOption from './PulseSoundOption';
import PushDevice from './PushDevice';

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
      title="Hear when your game is ready"
      opener={opener}
      onClose={onClose}
      actions={
        <button type="button" className="btn-antique" onClick={() => dialog.current?.close()}>
          Done
        </button>
      }
    >
      <div className="sheet-body">
        <p>
          Your ready check opens two minutes before the slot, and you confirm you are there. Choose how you hear about it. You can
          change these any time in your Pulse settings.
        </p>
        <SheetSection title="In this tab">
          <PulseSoundOption enabled={sound} onChange={onSound} />
        </SheetSection>
        <SheetSection title="On this device">
          <PushDevice apiUrl={apiUrl} />
          <CheckOption label="Ready checks to my devices" checked={devicesWanted} onChange={onDevicesWanted} />
        </SheetSection>
        <SheetSection title="On Discord">
          <p>
            A message from our bot needs a Discord sign-in and a place in the TTA Discord. Set it up in your{' '}
            <a href="/account/?back=/pulse/#pulse">Pulse settings</a>.
          </p>
        </SheetSection>
      </div>
    </Sheet>
  );
}

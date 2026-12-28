/** Friendly modal notice explaining why a player's Pulse queue is paused or why their last game could not start. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef } from 'react';
import Sheet from '@ttac/shared/Sheet';
import { TTA_DISCORD } from '../lib/links';
import type { PulseLaunchModal } from '../lib/pulse';

interface Props {
  modal: PulseLaunchModal;
  opener: HTMLElement;
  onClose: () => void;
}

function modalTitle(modal: PulseLaunchModal): string {
  if (modal.kind === 'blocked') {
    if (modal.reason === 'expansion_missing') return tr('New Leaders & Wonders expansion required');
    if (modal.reason === 'player_not_linked') return tr('Your CGE account needs to be reconnected');
    return tr("Your TTA Pulse game couldn't be launched");
  }
  return tr("Your last game couldn't start");
}

/** PulseLaunchFailureSheet explains a CGE refusal pause or failed launch in a friendly modal sheet. */
export default function PulseLaunchFailureSheet({ modal, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const closedByButton = useRef(false);

  const finish = () => {
    closedByButton.current = true;
    dialog.current?.close();
    onClose();
  };

  return (
    <Sheet
      dialog={dialog}
      id="pulse-launch-failure"
      title={modalTitle(modal)}
      opener={opener}
      onClose={() => {
        if (!closedByButton.current) onClose();
      }}
      actions={
        <>
          {modal.kind === 'blocked' && modal.reason === 'player_not_linked' && (
            <a className="btn-quiet" href="/account/?back=/pulse/">
              {tr('Account Settings')}
            </a>
          )}
          {modal.kind === 'blocked' && modal.reason !== 'player_not_linked' && (
            <a className="btn-quiet" href={TTA_DISCORD} target="_blank" rel="noopener noreferrer">
              {tr('Join Discord')}
            </a>
          )}
          <button type="button" className="btn-antique" onClick={finish}>
            {tr('Got it')}
          </button>
        </>
      }
    >
      <div className="sheet-body">
        {modal.kind === 'blocked' && modal.reason === 'expansion_missing' && (
          <>
            <p>
              <Tr
                text="We tried to launch your Through the Ages game, but CGE let us know your account doesn't currently own the <1>New Leaders & Wonders</1> expansion."
                parts={[(words) => <strong>{words}</strong>]}
              />
            </p>
            <p>
              {tr("Because this TTA Pulse season uses expansion cards, every player in a match needs the expansion on CGE to start a game. Your match didn't count for anyone, and we've temporarily paused your queue for expansion seasons so future slots aren't interrupted.")}
            </p>
            <p>
              <Tr
                text="Once you've unlocked <1>New Leaders & Wonders</1> on your CGE account, just reach out to an admin on Discord (or via the Feedback button) and we'll happily re-enable your account right away."
                parts={[(words) => <strong>{words}</strong>]}
              />
            </p>
          </>
        )}
        {modal.kind === 'blocked' && modal.reason === 'player_not_linked' && (
          <>
            <p>
              {tr("We tried to launch your Through the Ages game, but CGE couldn't seat your account because managed-game permission wasn't active.")}
            </p>
            <p>
              {tr("Your match didn't count for anyone, and we've temporarily paused your Pulse queue so future slots aren't interrupted.")}
            </p>
            <p>
              <Tr
                text="Reconnect your CGE account in <1>Account Settings</1>, then let an admin know on Discord (or via Feedback) so we can re-enable Pulse for you."
                parts={[(words) => <strong>{words}</strong>]}
              />
            </p>
          </>
        )}
        {modal.kind === 'blocked' && modal.reason !== 'expansion_missing' && modal.reason !== 'player_not_linked' && (
          <>
            <p>
              {tr('We tried to launch your Through the Ages game, but CGE could not create it ({reason}).', {
                reason: modal.reason ?? 'refused',
              })}
            </p>
            <p>
              {tr("Your match didn't count for anyone, and we've temporarily paused your Pulse queue until this is sorted out. Please reach out to an admin on Discord (or via Feedback) and we'll help get you back in.")}
            </p>
          </>
        )}
        {modal.kind === 'failed' && modal.reason === 'expansion_missing' && (
          <>
            <p>
              <Tr
                text="Sorry about that! CGE couldn't start your {mode} game because another player in the match didn't own the <1>New Leaders & Wonders</1> expansion required for this season."
                values={{ mode: modal.mode ?? '1v1' }}
                parts={[(words) => <strong>{words}</strong>]}
              />
            </p>
            <p>
              {tr("The match didn't count for anyone, and we've automatically paused that account so it won't happen again. You keep queue priority if we couldn't rematch you right away, and you're free to join the next slot.")}
            </p>
          </>
        )}
        {modal.kind === 'failed' && modal.reason === 'player_not_linked' && (
          <>
            <p>
              {tr("Sorry about that! CGE couldn't start your {mode} game because another player's CGE account wasn't approved for managed games.", {
                mode: modal.mode ?? '1v1',
              })}
            </p>
            <p>
              {tr("The match didn't count for anyone, and we've automatically paused that account so it won't happen again. You're all set to join the next slot.")}
            </p>
          </>
        )}
        {modal.kind === 'failed' && modal.reason === 'timeout' && (
          <>
            <p>
              {tr("Sorry about that! CGE didn't start your {mode} game within 5 minutes, so it was cancelled.", {
                mode: modal.mode ?? '1v1',
              })}
            </p>
            <p>
              {tr("It doesn't count for anyone — feel free to jump into the next slot.")}
            </p>
          </>
        )}
        {modal.kind === 'failed' &&
          modal.reason !== 'expansion_missing' &&
          modal.reason !== 'player_not_linked' &&
          modal.reason !== 'timeout' && (
            <>
              <p>
                {tr("Sorry about that! CGE couldn't start your {mode} game, so it was cancelled and doesn't count for anyone.", {
                  mode: modal.mode ?? '1v1',
                })}
              </p>
              <p>{tr('Feel free to jump into the next slot.')}</p>
            </>
          )}
      </div>
    </Sheet>
  );
}

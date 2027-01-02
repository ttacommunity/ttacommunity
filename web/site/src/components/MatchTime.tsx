/** The time of the player's blitz match: where it stands, the proposer's message, accepting the opponent's proposal, and a form to propose a time with a message. */
import { useId, useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import Inset from '@ttac/shared/Inset';
import { instantAt, localInput } from '@ttac/shared/time';
import { timeStatus, type MyBlitzMatch } from '../lib/your-blitz';
import './MatchTime.css';

type Props = {
  match: MyBlitzMatch;
  /** The player's zone and the opponent's, the times are shown and typed in. */
  zones: { mine: string; theirs: string };
  busy: boolean;
  onAccept: (startsAt: string) => void;
  onPropose: (startsAt: string, message: string) => void;
};

/** MatchTime shows the match's time and calls onAccept or onPropose with the player's answer. */
export default function MatchTime({ match, zones, busy, onAccept, onPropose }: Props) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [when, setWhen] = useState('');
  const [message, setMessage] = useState('');
  const text = timeStatus(match, zones, Date.now());
  if (text === '') return null;
  const t = match.time;
  const opponent = match.me === 'a' ? match.b : match.a;
  const from = t === null ? '' : t.proposed_by === match.me ? tr('You wrote') : tr('{player} wrote', { player: opponent ?? '' });
  const canPropose = match.time_actions.includes('propose');
  return (
    <div className="match-time" role="group" aria-label={tr('Time of your game')}>
      <p className="blitz-intro">{text}</p>
      {t !== null && t.message !== '' && (
        <Inset>
          <p className="match-time-from">{from}</p>
          <p className="match-time-message">{t.message}</p>
        </Inset>
      )}
      {!open && (canPropose || match.time_actions.includes('accept')) && (
        <div className="your-game-row">
          {t !== null && match.time_actions.includes('accept') && (
            <button type="button" className="btn-antique" disabled={busy} onClick={() => onAccept(t.starts_at)}>
              {tr('Accept this time')}
            </button>
          )}
          {canPropose && (
            <button type="button" className={t === null ? 'btn-antique' : 'btn-quiet'} disabled={busy} onClick={() => setOpen(true)}>
              {t === null ? tr('Propose a time') : tr('Propose another time')}
            </button>
          )}
        </div>
      )}
      {open && (
        <form
          className="match-time-form"
          onSubmit={(e) => {
            e.preventDefault();
            onPropose(instantAt(when, zones.mine), message.trim());
            setOpen(false);
            setMessage('');
          }}
        >
          <label htmlFor={`${id}-when`}>{tr('Time, on your clocks ({zone})', { zone: zones.mine })}</label>
          <input
            id={`${id}-when`}
            className="input-antique"
            type="datetime-local"
            required
            min={localInput(new Date().toISOString(), zones.mine)}
            value={when}
            onChange={(e) => setWhen(e.target.value)}
          />
          <label htmlFor={`${id}-message`}>{tr('Message to {player} (optional)', { player: opponent ?? '' })}</label>
          <textarea id={`${id}-message`} className="input-antique" rows={3} maxLength={280} value={message} onChange={(e) => setMessage(e.target.value)} />
          <p className="muted">{tr('{player} sees your message, and so do the organisers. It is not shown on this page.', { player: opponent ?? '' })}</p>
          <div className="your-game-row">
            <button type="submit" className="btn-antique" disabled={busy}>
              {tr('Propose')}
            </button>
            <button type="button" className="btn-quiet" onClick={() => setOpen(false)}>
              {tr('Cancel')}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}

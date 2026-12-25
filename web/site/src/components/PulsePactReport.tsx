/** Reporting an accepted pact in a 2v2 Pulse match: the button, and the sheet a player fills in for the moderators. */
import { tr } from '@ttac/shared/i18n';
import { useRef, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import Sheet from '@ttac/shared/Sheet';
import { pactSuspects, reportPulsePact, type PulseMatch } from '../lib/pulse';

interface Props {
  apiUrl: string;
  match: PulseMatch;
  /** The seat of the player reporting, left out of who can be named. */
  mySeat: number;
}

/** PulsePactReport shows the button, the sheet while it is open, and how the report went. */
export default function PulsePactReport({ apiUrl, match, mySeat }: Props) {
  const [opener, setOpener] = useState<HTMLElement | null>(null);
  const [accused, setAccused] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: OutcomeKind; text: string } | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const id = `pulse-pact-${match.match_id}`;

  const submit = async () => {
    setBusy(true);
    try {
      await reportPulsePact(apiUrl, match.match_id, accused, note);
      dialog.current?.close();
      setOutcome({ kind: 'done', text: tr('Pact report submitted for moderator review.') });
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not submit pact report.') });
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <button
        type="button"
        className="btn-antique btn-compact"
        onClick={(e) => {
          setAccused('');
          setNote('');
          setOutcome(null);
          setOpener(e.currentTarget);
        }}
      >
        {tr('Report accepted pact')}
      </button>
      {opener !== null && (
        <Sheet
          dialog={dialog}
          id={id}
          title={tr('Report an accepted pact')}
          opener={opener}
          onClose={() => setOpener(null)}
          actions={
            <>
              <button type="button" className="btn-quiet" disabled={busy} onClick={() => dialog.current?.close()}>
                {tr('Cancel')}
              </button>
              <button type="submit" form={`${id}-form`} className="btn-antique" disabled={busy}>
                {tr('Submit report')}
              </button>
            </>
          }
        >
          <form
            id={`${id}-form`}
            className="sheet-body pulse-pact-form"
            onSubmit={(e) => {
              e.preventDefault();
              void submit();
            }}
          >
            <p>
              {match.game_code
                ? tr("Pacts are forbidden in 2v2. A moderator reads the report with the game's replay code ({code}), which is attached for you.", { code: match.game_code })
                : tr("Pacts are forbidden in 2v2. A moderator reads the report with the game's replay code, which is attached for you.")}
            </p>
            <label htmlFor={`${id}-accused`}>{tr('Player who accepted a pact (optional)')}</label>
            <select id={`${id}-accused`} className="input-antique" value={accused} onChange={(e) => setAccused(e.target.value)}>
              <option value="">{tr('Not specified')}</option>
              {pactSuspects(match, mySeat).map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
            <label htmlFor={`${id}-note`}>{tr('Turn and details (optional)')}</label>
            <textarea
              id={`${id}-note`}
              className="input-antique"
              rows={3}
              maxLength={1000}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
            {outcome?.kind === 'refused' && <OutcomeNotice kind={outcome.kind} text={outcome.text} />}
          </form>
        </Sheet>
      )}
      {opener === null && outcome !== null && (
        <span role="status">
          <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />
        </span>
      )}
    </>
  );
}

/** The Help & feedback form a signed-in player opens from their menu: a problem or feedback, sent with the page they were on, or written to support by email instead; below it, what they sent before, how each stands and the team's note. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useCallback, useEffect, useRef, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import Segmented from '@ttac/shared/Segmented';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import { statusClass } from '@ttac/shared/status';
import { formatDate } from '@ttac/shared/time';
import {
  feedbackMailto,
  fetchMyFeedback,
  followUpMailto,
  sendFeedback,
  FEEDBACK_STATES,
  FEEDBACK_TONES,
  SUPPORT,
  type FeedbackKind,
  type MyFeedback,
} from '../lib/feedback';
import { englishPath } from '../lib/languages';
import './FeedbackSheet.css';

/** FeedbackSheet shows the form from opener, sending to apiUrl, thanks the player once it is sent, and lists what they sent in zone. */
export default function FeedbackSheet({ apiUrl, zone, opener, onClose }: { apiUrl: string; zone: string; opener: HTMLElement; onClose: () => void }) {
  const [kind, setKind] = useState<FeedbackKind>('problem');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string | null>(null);
  const [sent, setSent] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const page = englishPath(window.location.pathname);
  const id = 'help-feedback';
  const [past, setPast] = useState<MyFeedback[] | null>(null);
  const loadPast = useCallback(() => {
    fetchMyFeedback(apiUrl).then(setPast, () => setPast(null));
  }, [apiUrl]);
  useEffect(loadPast, [loadPast]);

  const submit = async () => {
    setBusy(true);
    setRefused(null);
    try {
      await sendFeedback(apiUrl, kind, message, page);
      setSent(true);
      loadPast();
    } catch (err) {
      setRefused(err instanceof Error ? err.message : tr('Could not send it. Please try again.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      dialog={dialog}
      id={id}
      title={tr('Report a problem or send feedback')}
      opener={opener}
      onClose={onClose}
      actions={
        sent ? (
          <button type="button" className="btn-antique" onClick={() => dialog.current?.close()}>
            {tr('Close')}
          </button>
        ) : (
        <>
          <button type="button" className="btn-quiet" disabled={busy} onClick={() => dialog.current?.close()}>
            {tr('Cancel')}
          </button>
          <button type="submit" form={`${id}-form`} className="btn-antique" disabled={busy}>
            {tr('Send')}
          </button>
        </>
        )
      }
    >
      <div className="sheet-body">
      {sent ? (
        <OutcomeNotice kind="done" text={tr('Thank you: it is sent. Admins and organisers read every one.')} />
      ) : (
      <form
        id={`${id}-form`}
        className="feedback-form"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Segmented
          label={tr('What it is')}
          options={[
            { value: 'problem', label: tr('Report a problem') },
            { value: 'feedback', label: tr('Send feedback') },
          ]}
          value={kind}
          onChange={setKind}
        />
        <label htmlFor={`${id}-message`}>{kind === 'problem' ? tr('What went wrong?') : tr('Your feedback')}</label>
        <textarea id={`${id}-message`} className="input-antique" rows={6} maxLength={2000} required value={message} onChange={(e) => setMessage(e.target.value)} />
        <p className="muted">{tr('Sent with the page you are on: {page}', { page })}</p>
        <p>
          <Tr
            text="Admins and organisers read it. Rather write to us? <1>Email {address}</1>, which opens your email app with what you typed."
            values={{ address: SUPPORT }}
            parts={[(words) => <a href={feedbackMailto(kind, message, page)}>{words}</a>]}
          />
        </p>
        {refused !== null && <OutcomeNotice kind="refused" text={refused} />}
      </form>
      )}
      {past !== null && past.length > 0 && (
        <SheetSection title={tr('What you sent before')}>
          <ul className="feedback-past">
            {past.map((f) => (
              <li key={f.id}>
                <Inset>
                  <p className="feedback-past-head">
                    <span className={statusClass(FEEDBACK_TONES[f.state])}>{FEEDBACK_STATES[f.state]}</span>
                    <span className="muted">
                      {f.kind === 'problem'
                        ? tr('Problem, sent {day}', { day: formatDate(f.sent_at, zone) })
                        : tr('Feedback, sent {day}', { day: formatDate(f.sent_at, zone) })}
                    </span>
                  </p>
                  <p className="feedback-past-message">{f.message}</p>
                  {f.note !== '' && <p>{tr("The team's note: {note}", { note: f.note })}</p>}
                  <p>
                    <a href={followUpMailto(f)}>{tr('Email us about this')}</a>
                  </p>
                </Inset>
              </li>
            ))}
          </ul>
        </SheetSection>
      )}
      </div>
    </Sheet>
  );
}

/** The account page's Help & feedback tab: report a problem or send feedback, sent with the page the player came from, or write to support by email instead; below it, what they sent before, how each stands and the team's note. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useCallback, useEffect, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import Panel from './Panel';
import Segmented from '@ttac/shared/Segmented';
import { statusClass } from '@ttac/shared/status';
import { formatDate } from '@ttac/shared/time';
import {
  feedbackMailto,
  fetchMyFeedback,
  followUpMailto,
  pageCameFrom,
  sendFeedback,
  FEEDBACK_STATES,
  FEEDBACK_TONES,
  SUPPORT,
  type FeedbackKind,
  type MyFeedback,
} from '../lib/feedback';
import './AccountFeedback.css';

/** AccountFeedback shows the form, sending to apiUrl with the page at back, and lists what the player sent, dated in zone. */
export default function AccountFeedback({ apiUrl, back, zone }: { apiUrl: string; back: string | null; zone: string }) {
  const [kind, setKind] = useState<FeedbackKind>('problem');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [past, setPast] = useState<MyFeedback[] | null>(null);
  const page = pageCameFrom(back);
  const id = 'help-feedback';
  const loadPast = useCallback(() => {
    fetchMyFeedback(apiUrl).then(setPast, () => setPast(null));
  }, [apiUrl]);
  useEffect(loadPast, [loadPast]);

  const submit = async () => {
    setBusy(true);
    setOutcome(null);
    try {
      await sendFeedback(apiUrl, kind, message, page);
      setMessage('');
      setOutcome({ kind: 'done', text: tr('Thank you: it is sent. Admins and organisers read every one.') });
      loadPast();
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not send it. Please try again.') });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel label={tr('Help & feedback')} size="reading">
      <h3 className="account-subheading">{tr('Report a problem or send feedback')}</h3>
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
        {page !== '' && <p className="muted">{tr('Sent with the page you came from: {page}', { page })}</p>}
        <p>
          <Tr
            text="Admins and organisers read it. Adding a screenshot or a file? <1>Email {address}</1> instead: it opens your email app with what you typed."
            values={{ address: SUPPORT }}
            parts={[(words) => <a href={feedbackMailto(kind, message, page)}>{words}</a>]}
          />
        </p>
        {outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} />}
        <div className="feedback-actions">
          <button type="submit" className="btn-antique" disabled={busy}>
            {tr('Send')}
          </button>
        </div>
      </form>
      {past !== null && past.length > 0 && (
        <>
          <h3 className="account-subheading">{tr('What you sent before')}</h3>
          <ul className="feedback-past">
            {past.map((f) => (
              <li key={f.id}>
                <Inset>
                  <p className="feedback-past-head">
                    <span className={statusClass(FEEDBACK_TONES[f.state])}>{FEEDBACK_STATES[f.state]}</span>
                    <span className="muted">
                      {f.kind === 'problem' ? tr('Problem, sent {day}', { day: formatDate(f.sent_at, zone) }) : tr('Feedback, sent {day}', { day: formatDate(f.sent_at, zone) })}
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
        </>
      )}
    </Panel>
  );
}

/** Admin's Feedback tab: what players sent from the site's Help & feedback, open first, each read in a sheet and marked backlogged, actioned or denied with a note the player sees; an admin may delete one. */
import { useDialog } from '@ttac/shared/Dialog';
import { atLeast } from '@ttac/shared/roles';
import Segmented from '@ttac/shared/Segmented';
import Sheet from '@ttac/shared/Sheet';
import { statusClass } from '@ttac/shared/status';
import { formatTime, viewerZone } from '@ttac/shared/time';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { siteUrlFor } from '../lib/admin-tabs';
import type { AdminMe } from '../lib/admin-api';
import { feedbackPage, feedbackPreview, feedbackSection, FEEDBACK_KINDS, FEEDBACK_STATES, type AdminFeedback } from '../lib/feedback-admin';
import { INBOX_CHANGED } from '../lib/inbox';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';
import './FeedbackPanel.css';

type Ruling = Exclude<AdminFeedback['state'], 'open'>;

/** FeedbackPanel lists players' feedback and opens one in a sheet to read it and rule on it; role decides whether it may be deleted. */
export default function FeedbackPanel({ role }: { role: AdminMe['role'] }) {
  const zone = viewerZone();
  const site = siteUrlFor(window.location.hostname);
  const [items, setItems] = useState<Load<AdminFeedback[]>>({ kind: 'loading' });
  const [reading, setReading] = useState<{ item: AdminFeedback; opener: HTMLElement } | null>(null);
  const [note, setNote] = useState('');
  const [ruling, setRuling] = useState<Ruling>('actioned');
  const dialog = useDialog();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [refused, setRefused] = useState<string | null>(null);
  const sheet = useRef<HTMLDialogElement>(null);
  const reload = useCallback(async () => {
    const res = loadOf(await req.send<{ items: AdminFeedback[] }>(req.feedback));
    setItems(res.kind === 'ready' ? { kind: 'ready', data: res.data.items } : res);
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);

  const done = async (res: { ok: true } | { ok: false; message: string }, said: string) => {
    setBusy(false);
    if (!res.ok) {
      setRefused(res.message);
      return;
    }
    sheet.current?.close();
    setNotice(said);
    window.dispatchEvent(new Event(INBOX_CHANGED));
    await reload();
  };
  const rule = async (item: AdminFeedback) => {
    setBusy(true);
    setRefused(null);
    await done(await req.send<unknown>(req.resolveFeedback(item.id, { state: ruling, note: note.trim() })), `Marked ${FEEDBACK_STATES[ruling].label.toLowerCase()}.`);
  };
  const remove = async (item: AdminFeedback, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: 'Delete this feedback?', text: 'It goes for good, from this list and from what the player sees.', action: 'Delete', final: true },
      opener,
    );
    if (!sure) return;
    setBusy(true);
    setRefused(null);
    await done(await req.send<unknown>(req.deleteFeedback(item.id)), 'Deleted.');
  };

  return (
    <>
      {reading !== null && (
        <Sheet
          dialog={sheet}
          id="feedback-read"
          title={`${FEEDBACK_KINDS[reading.item.kind]} from ${reading.item.player || 'a player not linked yet'}`}
          opener={reading.opener}
          onClose={() => setReading(null)}
          actions={
            <>
              {atLeast(role, 'admin') && (
                <button type="button" className="btn-antique btn-danger" disabled={busy} onClick={(e) => void remove(reading.item, e.currentTarget)}>
                  Delete
                </button>
              )}
              <button type="button" className="btn-quiet" disabled={busy} onClick={() => sheet.current?.close()}>
                Cancel
              </button>
              <button type="button" className="btn-antique" disabled={busy} onClick={() => void rule(reading.item)}>
                Save
              </button>
            </>
          }
        >
          <div className="sheet-body feedback-read">
            <p className="muted">
              Sent {formatTime(reading.item.created_at, zone)}
              {reading.item.page !== '' && (
                <>
                  {' '}from <a href={feedbackPage(site, reading.item.page) ?? undefined}>{reading.item.page}</a>
                </>
              )}
              .
            </p>
            <blockquote className="feedback-message">{reading.item.message}</blockquote>
            {reading.item.resolved_at !== null && (
              <p className="muted">
                {FEEDBACK_STATES[reading.item.state].label} {formatTime(reading.item.resolved_at, zone)}.
              </p>
            )}
            <Segmented
              label="Ruling"
              options={[
                { value: 'backlogged', label: 'Backlogged' },
                { value: 'actioned', label: 'Actioned' },
                { value: 'denied', label: 'Denied' },
              ]}
              value={ruling}
              onChange={setRuling}
            />
            <label className="feedback-note">
              Note to the player (optional; they see it with their feedback)
              <textarea className="input-antique" rows={3} maxLength={1000} value={note} onChange={(e) => setNote(e.target.value)} />
            </label>
            {refused !== null && (
              <p role="alert" className="muted">
                {refused}
              </p>
            )}
          </div>
        </Sheet>
      )}

      {dialog.element}
      <AdminCard id="feedback-heading" title="Feedback from players">
        <p className="muted">
          What signed-in players send from Help &amp; feedback in the site&apos;s menu, with the page they were on. Open
          feedback comes first, then the backlogged; a player can have three open at once. A player sees how each of
          theirs stands and your note. Admins and organisers see the same list; only admins delete.
        </p>
        {notice !== null && (
          <p role="status" className="muted">
            {notice}
          </p>
        )}
        <Loading load={items} />
        {items.kind === 'ready' && items.data.length === 0 && <p className="muted">No feedback yet.</p>}
        {items.kind === 'ready' && items.data.length > 0 && (
          <AdminTable caption="Feedback from players, open first">
            <thead>
              <tr>
                <th>Sent</th>
                <th>From</th>
                <th>Kind</th>
                <th>Message</th>
                <th>Page</th>
                <th>State</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {items.data.map((f) => (
                <tr key={f.id}>
                  <th scope="row">{formatTime(f.created_at, zone)}</th>
                  <td>{f.player || '—'}</td>
                  <td>{FEEDBACK_KINDS[f.kind]}</td>
                  <td>{feedbackPreview(f.message)}</td>
                  <td>{f.page === '' ? '—' : feedbackSection(f.page)}</td>
                  <td>
                    <span className={statusClass(FEEDBACK_STATES[f.state].tone)}>{FEEDBACK_STATES[f.state].label}</span>
                  </td>
                  <td>
                    <button
                      type="button"
                      className={f.state === 'open' ? 'btn-antique btn-compact' : 'btn-quiet btn-compact'}
                      onClick={(e) => {
                        setNote(f.note);
                        setRuling(f.state === 'open' ? 'actioned' : f.state);
                        setRefused(null);
                        setReading({ item: f, opener: e.currentTarget });
                      }}
                    >
                      {f.state === 'open' ? 'Read' : 'Change'}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </AdminTable>
        )}
      </AdminCard>
    </>
  );
}

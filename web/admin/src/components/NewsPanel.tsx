/** News for players, for admins: every item with where it shows and how many have seen it, and a form to post one or change it. */
import { useEffect, useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import Segmented from '@ttac/shared/Segmented';
import { formatTime, viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import { AUDIENCES, audienceLabel, draftChanged, draftOf, emptyDraft, settingOf, type AdminNewsItem, type NewsDraft } from '../lib/news';
import { localInput } from '@ttac/shared/time';
import { loadFailure, outcomeOf, shownAt, type Outcome } from '../lib/outcome';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import FieldGroup from './FieldGroup';
import Notice from './Notice';

/** toInstant reads a datetime-local value on the browser's clocks as an instant. */
const toInstant = (local: string) => new Date(local).toISOString();

/** NewsForm is the post or change form: the item's text, link, audience, publish time and, for the whole site, the banner's end. */
function NewsForm({ draft, set, zone }: { draft: NewsDraft; set: (d: NewsDraft) => void; zone: string }) {
  const audience = AUDIENCES.find((a) => a.value === draft.audience);
  return (
    <>
      <div className="admin-add">
        <label className="title-reason">
          Title (up to 100 characters)
          <input className="input-antique" value={draft.title} maxLength={100} required onChange={(e) => set({ ...draft, title: e.target.value })} />
        </label>
        <label className="title-reason">
          Link (optional: an https address, or a page of the site such as /blitz/)
          <input className="input-antique" value={draft.link} maxLength={500} onChange={(e) => set({ ...draft, link: e.target.value })} />
        </label>
        <label className="title-reason">
          Link text (optional, up to 100 characters: empty shows the link itself)
          <input className="input-antique" value={draft.linkText} maxLength={100} onChange={(e) => set({ ...draft, linkText: e.target.value })} />
        </label>
      </div>
      <div className="admin-add">
        <label className="title-reason">
          Text (up to 2,000 characters; the banner shows its first line)
          <textarea className="input-antique" rows={4} maxLength={2000} value={draft.body} onChange={(e) => set({ ...draft, body: e.target.value })} />
        </label>
      </div>
      <div className="admin-add">
        <Segmented label="Shows" prefix="Shows:" options={AUDIENCES.map((a) => ({ value: a.value, label: a.label }))} value={draft.audience} onChange={(a) => set({ ...draft, audience: a })} />
      </div>
      {audience !== undefined && <p className="muted">{audience.detail}</p>}
      <div className="admin-add">
        <label>
          Published ({zone}; a later time holds it back until then)
          <input className="input-antique" type="datetime-local" required value={draft.published} onChange={(e) => set({ ...draft, published: e.target.value })} />
        </label>
        {draft.audience === 'site' && (
          <label>
            Banner ends ({zone}; optional: empty keeps it until a newer one)
            <input className="input-antique" type="datetime-local" value={draft.bannerUntil} onChange={(e) => set({ ...draft, bannerUntil: e.target.value })} />
          </label>
        )}
      </div>
    </>
  );
}

/** NewsPanel lists the news, posts new items and changes or removes one. */
export default function NewsPanel() {
  const zone = viewerZone();
  const fresh = () => emptyDraft(localInput(new Date().toISOString(), zone));
  const [list, setList] = useState<AdminNewsItem[] | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [editing, setEditing] = useState<AdminNewsItem | null>(null);
  const [draft, setDraft] = useState<NewsDraft>(fresh);
  const dialog = useDialog();

  const load = async () => {
    const r = await req.send<AdminNewsItem[]>(req.news);
    if (r.ok) setList(r.data);
    else setOutcome(loadFailure(r.message, 'news'));
  };
  useEffect(() => {
    void load();
  }, []);

  const edit = (n: AdminNewsItem | null) => {
    setEditing(n);
    setDraft(n === null ? fresh() : draftOf(n, zone));
    setOutcome(null);
  };
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const setting = settingOf(draft, toInstant);
    const r = await req.send(editing === null ? req.addNews(setting) : req.setNews(editing.id, setting));
    if (r.ok) edit(null);
    setOutcome(outcomeOf(r, editing === null ? `Posted ${setting.title}.` : `Saved ${setting.title}.`, 'news form'));
    await load();
  };
  const remove = async (n: AdminNewsItem, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Remove ${n.title}?`, text: 'It goes from the news page, and from the banner or account pages if it shows there.', action: 'Remove', final: true }, opener);
    if (!sure) return;
    const r = await req.send(req.removeNews(n.id));
    if (editing?.id === n.id) edit(null);
    setOutcome(outcomeOf(r, `Removed ${n.title}.`, 'news'));
    await load();
  };

  return (
    <AdminCard id="news-heading" title="News for players">
      {dialog.element}
      <p className="muted">
        Every item is on the site&apos;s news page. Choose where else it shows. Seen counts signed-in players who opened the news page after it was published, closed its
        banner or dismissed it from their account page; visitors who are not signed in are not counted.
      </p>
      <form onSubmit={(e) => void save(e)}>
        <FieldGroup title={editing === null ? 'Post news' : `Change ${editing.title}`}>
          <NewsForm draft={draft} set={setDraft} zone={zone} />
          <div className="admin-add">
            <button type="submit" className="btn-antique" disabled={editing !== null && !draftChanged(draft, editing, zone)}>
              {editing === null ? 'Post' : 'Save'}
            </button>
            {editing !== null && (
              <button type="button" className="btn-quiet" onClick={() => edit(null)}>
                Cancel
              </button>
            )}
          </div>
        </FieldGroup>
      </form>
      <Notice outcome={shownAt(outcome, 'news form')} onClose={() => setOutcome(null)} />
      <Notice outcome={shownAt(outcome, 'news')} onClose={() => setOutcome(null)} />
      {list !== null && list.length === 0 && <p className="muted">No news yet.</p>}
      {list !== null && list.length > 0 && (
        <AdminTable caption="Every news item, newest first">
          <thead>
            <tr>
              <th scope="col">Title</th>
              <th scope="col">Shows</th>
              <th scope="col">Published ({zone})</th>
              <th scope="col">Seen</th>
              <th scope="col"><span className="visually-hidden">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            {list.map((n) => (
              <tr key={n.id} className={editing?.id === n.id ? 'row-chosen' : undefined}>
                <td>{n.title}</td>
                <td>{audienceLabel(n.audience)}</td>
                <td>{formatTime(n.published_at, zone)}</td>
                <td>{n.seen}</td>
                <td>
                  <button type="button" className="btn-antique btn-compact" onClick={() => edit(n)}>
                    Edit
                  </button>{' '}
                  <button type="button" className="btn-antique btn-danger btn-compact" onClick={(e) => void remove(n, e.currentTarget)}>
                    Remove
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </AdminTable>
      )}
    </AdminCard>
  );
}

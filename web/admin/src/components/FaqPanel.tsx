/** The tournaments FAQ's own sections, for admins: each in the site's order, moved a place at a time, and a form to add one or change it, with its text as the site shows it. */
import { useEffect, useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import Markdown from '@ttac/shared/Markdown';
import MoveButtons from '@ttac/shared/MoveButtons';
import { moved } from '@ttac/shared/move';
import { slugOf } from '@ttac/shared/slug';
import * as req from '../lib/admin-requests';
import { loadFailure, outcomeOf, shownAt, type Outcome } from '../lib/outcome';
import { faqSavable, type FaqSection } from '../lib/tournament-faq';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import FieldGroup from './FieldGroup';
import Notice from './Notice';

const empty: FaqSection = { slug: '', title: '', body: '' };

/** FaqPanel lists the sections, adds, changes, removes and orders them. */
export default function FaqPanel() {
  const [list, setList] = useState<FaqSection[] | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [editing, setEditing] = useState<FaqSection | null>(null);
  const [draft, setDraft] = useState<FaqSection>(empty);
  const [slugTyped, setSlugTyped] = useState(false);
  const dialog = useDialog();

  const load = async () => {
    const r = await req.send<FaqSection[]>(req.faqSections);
    if (r.ok) setList(r.data);
    else setOutcome(loadFailure(r.message, 'faq'));
  };
  useEffect(() => {
    void load();
  }, []);

  const edit = (s: FaqSection | null) => {
    setEditing(s);
    setDraft(s ?? empty);
    setSlugTyped(false);
    setOutcome(null);
  };
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await req.send(editing === null ? req.addFaqSection(draft) : req.setFaqSection(editing.slug, { title: draft.title, body: draft.body }));
    if (r.ok) edit(null);
    setOutcome(outcomeOf(r, `Saved ${draft.title.trim()}. The site shows it within five minutes.`, 'faq form'));
    await load();
  };
  const remove = async (s: FaqSection, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Remove ${s.title}?`, text: 'It goes from the tournaments FAQ, and links to it lead to the top of the page.', action: 'Remove', final: true }, opener);
    if (!sure) return;
    const r = await req.send(req.removeFaqSection(s.slug));
    if (editing?.slug === s.slug) edit(null);
    setOutcome(outcomeOf(r, `Removed ${s.title}.`, 'faq'));
    await load();
  };
  const move = async (from: number, to: number) => {
    if (list === null) return;
    const r = await req.send(req.setFaqOrder(moved(list, from, to).map((s) => s.slug)));
    setOutcome(outcomeOf(r, `Moved ${list[from].title}.`, 'faq'));
    await load();
  };

  return (
    <AdminCard id="faq-heading" title="Tournaments FAQ">
      {dialog.element}
      <p className="muted">
        The sections at the top of the site&apos;s tournaments FAQ, in this order: the rules every tournament shares. After them the FAQ shows each tournament in the
        cards, with the Format &amp; Regulations written on its page under Tournaments. Write in markdown: # for a heading, - for a bullet, **bold**, [words](/a/page/).
      </p>
      <form onSubmit={(e) => void save(e)}>
        <FieldGroup title={editing === null ? 'Add a section' : `Change ${editing.title}`}>
          <div className="admin-add">
            <label className="title-reason">
              Title (up to 100 characters)
              <input
                className="input-antique"
                value={draft.title}
                maxLength={100}
                required
                onChange={(e) => setDraft({ ...draft, title: e.target.value, slug: editing !== null || slugTyped ? draft.slug : slugOf(e.target.value) })}
              />
            </label>
            <label className="title-reason">
              Address on the page ({editing === null ? 'lower-case words joined by -; it never changes' : 'it never changes'})
              <input
                className="input-antique"
                value={draft.slug}
                maxLength={40}
                required
                readOnly={editing !== null}
                onChange={(e) => {
                  setSlugTyped(true);
                  setDraft({ ...draft, slug: e.target.value });
                }}
              />
            </label>
          </div>
          <div className="admin-add">
            <label className="title-reason">
              Text (markdown, up to 20,000 characters)
              <textarea className="input-antique regulations-text" rows={14} maxLength={20000} value={draft.body} onChange={(e) => setDraft({ ...draft, body: e.target.value })} />
            </label>
          </div>
          {draft.body.trim() !== '' && (
            <FieldGroup title="As the site shows it">
              <div className="panel-text">
                <Markdown text={draft.body} />
              </div>
            </FieldGroup>
          )}
          <div className="admin-add">
            <button type="submit" className="btn-antique" disabled={!faqSavable(draft, editing)}>
              {editing === null ? 'Add' : 'Save'}
            </button>
            {editing !== null && (
              <button type="button" className="btn-quiet" onClick={() => edit(null)}>
                Cancel
              </button>
            )}
          </div>
        </FieldGroup>
      </form>
      <Notice outcome={shownAt(outcome, 'faq form')} onClose={() => setOutcome(null)} />
      <Notice outcome={shownAt(outcome, 'faq')} onClose={() => setOutcome(null)} />
      {list !== null && list.length === 0 && <p className="muted">No sections yet.</p>}
      {list !== null && list.length > 0 && (
        <AdminTable caption="The FAQ's own sections, in the site's order">
          <thead>
            <tr>
              <th scope="col">Place</th>
              <th scope="col">Title</th>
              <th scope="col">Address</th>
              <th scope="col"><span className="visually-hidden">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            {list.map((s, i) => (
              <tr key={s.slug} className={editing?.slug === s.slug ? 'row-chosen' : undefined}>
                <td>
                  {i + 1} <MoveButtons index={i} count={list.length} what={s.title} onMove={(step) => void move(i, i + step)} />
                </td>
                <td>{s.title}</td>
                <td>#{s.slug}</td>
                <td>
                  <button type="button" className="btn-antique btn-compact" onClick={() => edit(s)}>
                    Edit
                  </button>{' '}
                  <button type="button" className="btn-antique btn-danger btn-compact" onClick={(e) => void remove(s, e.currentTarget)}>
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

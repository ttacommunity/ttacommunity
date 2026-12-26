/** The menu under the signed-in name in either site's header: the name opens what waits for the person, when given, then a list of links (or an action opening a form), each with an icon of what it is, as the header's sections open their pages; in the phone's menu drawer, the list opens in place. */
import { useEffect, useId, useRef, useState } from 'react';
import Count from './Count';

/** MenuIcon names what an entry is, drawn beside it: a player's page, stats, news, settings (every entry of settings), data, help and feedback, admin, the Community Hub, or signing out. */
export type MenuIcon = 'player' | 'stats' | 'news' | 'settings' | 'data' | 'help' | 'admin' | 'hub' | 'sign-out';

/** MenuItem is one entry of the menu: what it is called, the icon of what it is, and where it leads, or what choosing it does, given the entry that was chosen (to return focus to). */
export type MenuItem = { label: string; icon: MenuIcon } & ({ href: string } | { onSelect: (chosen: HTMLElement) => void });

/** WaitingEntry is one kind of thing waiting for the signed-in person: what it is called, where it is dealt with, and how many wait. */
export interface WaitingEntry {
  label: string;
  href: string;
  count: number;
}

/** Waiting is what waits for the signed-in person: each kind with its count, how many in all, and what to say when nothing does. */
export interface Waiting {
  entries: WaitingEntry[];
  total: number;
  none: string;
}

// Line drawings on a 24-unit grid, stroked in the text's colour.
const ICONS: Record<MenuIcon, string[]> = {
  player: ['M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8', 'M4 21c0-4 3.6-7 8-7s8 3 8 7'],
  stats: ['M3 21h18', 'M6 21v-8', 'M12 21V5', 'M18 21v-5'],
  news: ['M5 4h11a1 1 0 0 1 1 1v14a2 2 0 0 0 2 2H6a2 2 0 0 1-2-2V5a1 1 0 0 1 1-1', 'M17 8h3v11a2 2 0 0 1-2 2', 'M8 8h5', 'M8 12h5', 'M8 16h3'],
  settings: [
    'M9.6 4.8 L10.8 4.5 L10.8 2.1 L13.2 2.1 L13.2 4.5 L14.4 4.8 L15.4 5.2 L16.5 5.9 L18.2 4.1 L19.9 5.8 L18.1 7.5 L18.8 8.6 L19.2 9.6 L19.5 10.8 L21.9 10.8 L21.9 13.2 L19.5 13.2 L19.2 14.4 L18.8 15.4 L18.1 16.5 L19.9 18.2 L18.2 19.9 L16.5 18.1 L15.4 18.8 L14.4 19.2 L13.2 19.5 L13.2 21.9 L10.8 21.9 L10.8 19.5 L9.6 19.2 L8.6 18.8 L7.5 18.1 L5.8 19.9 L4.1 18.2 L5.9 16.5 L5.2 15.4 L4.8 14.4 L4.5 13.2 L2.1 13.2 L2.1 10.8 L4.5 10.8 L4.8 9.6 L5.2 8.6 L5.9 7.5 L4.1 5.8 L5.8 4.1 L7.5 5.9 L8.6 5.2Z',
    'M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6',
  ],
  data: ['M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18', 'M12 11v6', 'M12 7.5h.01'],
  help: ['M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H10l-5 4v-4H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1', 'M8 10h8', 'M8 13h5'],
  admin: ['M12 3l8 3v6c0 5-3.5 8-8 9c-4.5-1-8-4-8-9V6z'],
  hub: ['M3 11l9-8l9 8', 'M5 10v10h14V10'],
  'sign-out': ['M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4', 'M16 17l5-5l-5-5', 'M21 12H9'],
};

/** AccountMenu shows name as a button opening items, with note (such as who is signed in as what) and then waiting above them when given, the total waiting beside the name; current marks the name while the page is one of its own. */
export default function AccountMenu({ name, items, note, waiting, current = false }: { name: string; items: MenuItem[]; note?: string; waiting?: Waiting; current?: boolean }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();

  useEffect(() => {
    if (!open) return;
    // In the phone's open drawer the list stays open, as the sections' do, and Escape is the drawer's.
    const inDrawer = () => box.current?.closest('.nav-drawer.open') != null;
    const leaves = (target: EventTarget | null) => !inDrawer() && !(target instanceof Node && box.current?.contains(target));
    const onClick = (e: MouseEvent) => leaves(e.target) && setOpen(false);
    const onFocusOut = (e: FocusEvent) => e.relatedTarget !== null && leaves(e.relatedTarget) && setOpen(false);
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || inDrawer()) return;
      setOpen(false);
      button.current?.focus();
    };
    const el = box.current;
    document.addEventListener('click', onClick);
    document.addEventListener('keydown', onKey);
    el?.addEventListener('focusout', onFocusOut);
    return () => {
      document.removeEventListener('click', onClick);
      document.removeEventListener('keydown', onKey);
      el?.removeEventListener('focusout', onFocusOut);
    };
  }, [open]);

  return (
    <div ref={box} className="account-menu">
      <button ref={button} type="button" className={current ? 'account-name active' : 'account-name'} aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
        <span className="account-name-text">{name}</span>
        {waiting !== undefined && <Count n={waiting.total} what="waiting" />}
        <svg className="caret" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" aria-hidden="true">
          <path d="M6 9l6 6 6-6"></path>
        </svg>
      </button>
      <ul id={id} className="section-pages account-pages" hidden={!open}>
        {note !== undefined && <li className="account-note">{note}</li>}
        {waiting !== undefined && waiting.entries.length === 0 && <li className="account-none">{waiting.none}</li>}
        {waiting?.entries.map((e) => (
          <li key={e.href} className="account-waiting">
            <a href={e.href} onClick={() => setOpen(false)}>
              <span className="page-label">{e.label}</span>
              <Count n={e.count} what="waiting" />
            </a>
          </li>
        ))}
        {waiting !== undefined && <li className="account-rule" role="separator"></li>}
        {items.map((i) => {
          const inner = (
            <>
              <span className="page-label">{i.label}</span>
              <svg className="account-icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                {ICONS[i.icon].map((d) => (
                  <path key={d} d={d} />
                ))}
              </svg>
            </>
          );
          return (
            <li key={i.label}>
              {'href' in i ? (
                <a href={i.href} onClick={() => setOpen(false)}>
                  {inner}
                </a>
              ) : (
                <button
                  type="button"
                  className="account-action"
                  onClick={() => {
                    setOpen(false);
                    // The form returns focus to the name, which stays on the page while the list closes.
                    if (button.current !== null) i.onSelect(button.current);
                  }}
                >
                  {inner}
                </button>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

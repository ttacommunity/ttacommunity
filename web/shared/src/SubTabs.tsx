/** A page's tabs, the same on the site and in admin: one card holding the tab bar and the part of the page it chooses. */
import { useEffect, useState, type ReactNode } from 'react';
import { InTabs } from './in-tabs';
import Segmented from './Segmented';
import { shownTab } from './tabs';

/** useHash follows the address's hash ("#pairings"), so a link can open a tab and back returns to the last one: the hash ('' until mounted) and a function that sets it. */
export function useHash(): [string, (value: string) => void] {
  const [hash, setHash] = useState('');
  useEffect(() => {
    const follow = () => setHash(window.location.hash);
    follow();
    window.addEventListener('hashchange', follow);
    return () => window.removeEventListener('hashchange', follow);
  }, []);
  const choose = (value: string) => {
    if (window.location.hash !== `#${value}`) history.pushState(null, '', `#${value}`);
    setHash(`#${value}`);
  };
  return [hash, choose];
}

export interface Tab<T> {
  value: T;
  label: ReactNode;
  panel: ReactNode;
}

/** What names the card: words for screen readers, or a heading shown above the tabs, by its id. */
type Naming = { name: string; head?: never; headingId?: never } | { name?: never; head: ReactNode; headingId: string };

type Props<T> = Naming & {
  /** The tab bar's name for screen readers. */
  label: string;
  tabs: Tab<T>[];
  /** The tab last chosen, or null for the first. */
  chosen: T | null;
  onChoose: (value: T) => void;
};

/** SubTabs draws the card, its tab bar and the shown tab's panel; a Panel or AdminCard inside is a section of the card. Every panel stays mounted, so what is half done in one is kept while another is shown. */
export default function SubTabs<T extends string>({ name, head, headingId, label, tabs, chosen, onChoose }: Props<T>) {
  const shown = shownTab(
    tabs.map((t) => t.value),
    chosen,
  );
  return (
    <section className="rating-card panel-card tabs-card" aria-label={name} aria-labelledby={headingId}>
      {head}
      <div className="sub-tabs">
        <Segmented label={label} look="tabs" options={tabs.map(({ value, label: text }) => ({ value, label: text }))} value={shown} onChange={onChoose} />
      </div>
      <InTabs value={true}>
        {tabs.map((t) => (
          <div key={t.value} hidden={t.value !== shown}>
            {t.panel}
          </div>
        ))}
      </InTabs>
    </section>
  );
}

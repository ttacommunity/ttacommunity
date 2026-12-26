/** The framed row of tabs above a page's panels: each a link, the current one marked, or plain text for a page not built yet; actions can follow. */
import type { MouseEvent, ReactNode } from 'react';

export interface SubpageTab {
  /** An emoji before the label. */
  icon?: string;
  /** In the page's language. */
  label: string;
  href?: string;
  /** For a tab that changes the page without a reload. */
  onClick?: (e: MouseEvent<HTMLAnchorElement>) => void;
  current?: boolean;
}

export default function SubpageTabs({ label, tabs, children }: { label: string; tabs: SubpageTab[]; children?: ReactNode }) {
  return (
    <nav className="subpage-nav" aria-label={label}>
      {tabs.map((t) =>
        t.href === undefined ? (
          <span key={t.label} className="subpage-btn">
            {t.icon} {t.label}
          </span>
        ) : (
          <a key={t.label} href={t.href} onClick={t.onClick} className={t.current ? 'subpage-btn active' : 'subpage-btn'} aria-current={t.current ? 'page' : undefined}>
            {t.icon} {t.label}
          </a>
        ),
      )}
      {children}
    </nav>
  );
}

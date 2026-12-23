/** Paging through a long table, as upstream's leaderboard does: where you are, First/Prev, a page box, Next/Last. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState } from 'react';
import { count } from '@ttac/shared/numbers';
import { typedPage } from '../lib/pager';
import './Pager.css';

interface Props {
  page: number;
  pages: number;
  /** The rows in all pages and what they are, such as 1,402 "players"; left out when not known. */
  total?: { count: number; noun: string };
  /** The link to a page: its address, and a handler for pages that change without reloading. */
  link: (page: number) => { href: string; onClick?: (e: React.MouseEvent<HTMLAnchorElement>) => void };
  /** Goes to a page typed in the box. */
  go: (page: number) => void;
}

/** Pager shows nothing for a single page. */
export default function Pager({ page, pages, total, link, go }: Props) {
  const [typed, setTyped] = useState(String(page));
  useEffect(() => setTyped(String(page)), [page]);
  if (pages <= 1) return null;
  return (
    <nav className="pagination" aria-label={tr('Pages')}>
      <div>
        <Tr text="Showing page <1>{page}</1> of <2>{pages}</2>" parts={[(c) => <strong>{c}</strong>, (c) => <strong>{c}</strong>]} values={{ page, pages }} />
        {total !== undefined && ` (${tr(`{count} ${total.noun}`, { count: count(total.count) })})`}
      </div>
      <div className="pagination-links">
        {page > 1 && (
          <>
            <a {...link(1)} title={tr('Jump to First Page')} className="btn-quiet">
              &laquo; {tr('First')}
            </a>
            <a {...link(page - 1)} title={tr('Previous Page')} className="btn-quiet">
              &lsaquo; {tr('Prev')}
            </a>
          </>
        )}
        <form
          className="page-jumper"
          onSubmit={(e) => {
            e.preventDefault();
            go(typedPage(typed, pages));
          }}
        >
          <span>{tr('Page')}</span>
          <input type="number" className="input-antique" min={1} max={pages} aria-label={tr('Page number')} enterKeyHint="go" value={typed} onChange={(e) => setTyped(e.target.value)} />
          <span>/ {pages}</span>
          <button type="submit" className="btn-quiet" title={tr('Go to page')}>
            {tr('Go')}
          </button>
        </form>
        {page < pages && (
          <>
            <a {...link(page + 1)} title={tr('Next Page')} className="btn-quiet">
              {tr('Next')} &rsaquo;
            </a>
            <a {...link(pages)} title={tr('Jump to Last Page')} className="btn-quiet">
              {tr('Last')} &raquo;
            </a>
          </>
        )}
      </div>
    </nav>
  );
}

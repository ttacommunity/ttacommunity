/** A table's rows in pages held by the table itself, for one whose page is not in the address. */
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { pageOf } from '../lib/games-table';
import Pager from './Pager';

/** How many results a page shows. */
const RESULTS_PER_PAGE = 25;

/** usePaged returns the page of results to show and its pager; key names the filter and sort, and another starts again at the first page. noun is what the results are. goTo shows the page holding the result at a place in them, from 0. */
export function usePaged<T>(results: readonly T[], key: string, noun = 'results'): [T[], ReactNode, goTo: (index: number) => void] {
  const [asked, setAsked] = useState(1);
  useEffect(() => setAsked(1), [key]);
  const { rows, page, pages } = pageOf(results, asked, RESULTS_PER_PAGE);
  const pager = (
    <Pager
      page={page}
      pages={pages}
      total={{ count: results.length, noun }}
      link={(p) => ({
        href: '#',
        onClick: (e) => {
          e.preventDefault();
          setAsked(p);
        },
      })}
      go={setAsked}
    />
  );
  const goTo = useCallback((index: number) => setAsked(Math.floor(index / RESULTS_PER_PAGE) + 1), []);
  return [rows, pager, goTo];
}

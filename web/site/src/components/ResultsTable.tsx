/** A player's tournament results, one row an edition, sortable and in pages. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import type { PlayerResult } from '@ttac/shared/ratings';
import SortHeader, { alignClass, useSort } from '@ttac/shared/SortHeader';
import { statusClass } from '@ttac/shared/status';
import { CATEGORY_ICON, recordCategory } from '../lib/achievements';
import { catalogueHref } from '../lib/catalogue-view';
import { beatenNote, beatenText, editionName, placingsNote, rankNote, reached, reachedHref, RESULT_COLUMNS, resultText, resultTotals } from '../lib/results';
import MedalResult from './MedalResult';
import Placings from './Placings';
import ScrollTable from './ScrollTable';
import { usePaged } from './usePaged';
import './AchievementsPage.css';

interface Props {
  /** Whose results they are, singled out in the season's tables or bracket a result links to. */
  player: string;
  results: readonly PlayerResult[];
  /** What the table lists, for screen readers. */
  caption: string;
  /** Whether to show their rank at the time. */
  ranks?: boolean;
  /** What it says when there are none. */
  empty: string;
}

/** ResultsTable lists results in the order given until a header is chosen; a tournament the site shows links to its page. */
export default function ResultsTable({ player, results, caption, ranks = false, empty }: Props) {
  const [rows, sort, onSort] = useSort(results, RESULT_COLUMNS);
  const [shown, pager] = usePaged(rows, `${results.length} ${results[0]?.slug} ${sort?.col} ${sort?.desc}`);
  const head = { sort, onSort };
  return (
    <>
      <ScrollTable label={caption}>
        <table className="leaderboard-table records-table">
          <caption className="visually-hidden">{caption}</caption>
          <thead>
            <tr>
              <SortHeader col="finished" {...head}>{tr('Finished')}</SortHeader>
              <SortHeader col="tournament" {...head}>{tr('Tournament')}</SortHeader>
              <SortHeader col="edition" {...head}>{tr('Edition')}</SortHeader>
              <SortHeader col="reached" {...head}>{tr('Reached')}</SortHeader>
              <SortHeader col="result" {...head}>{tr('Result')}</SortHeader>
              <SortHeader col="placings" {...head} hint={placingsNote()}>{tr('Placings')}</SortHeader>
              <SortHeader col="beaten" {...head} align="end" hint={beatenNote()}>{tr('Beaten')}</SortHeader>
              {ranks && <SortHeader col="rank" {...head} align="end" hint={rankNote()}>{tr('Rank then')}</SortHeader>}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && (
              <tr>
                <td colSpan={ranks ? 8 : 7} className="ach-empty">{empty}</td>
              </tr>
            )}
            {shown.map((r) => {
              const how = reachedHref(r, player);
              return (
                <tr key={`${r.slug} ${r.season} ${r.edition}`}>
                  <td className="ach-date">{r.finished ?? <span className={statusClass('good')}>{tr('Running')}</span>}</td>
                  <td className="ach-tournament">
                    <span aria-hidden="true">{CATEGORY_ICON[recordCategory(r.tournament)]}</span> {r.shown ? <a href={catalogueHref(r.slug)}>{r.tournament}</a> : r.tournament}
                    {how !== null && (
                      <a href={how} className="btn-antique btn-compact ach-how">
                        {r.bracket ? tr('Round by round') : tr('Season table')} »
                      </a>
                    )}
                  </td>
                  <td className="ach-strong">{editionName(r)}</td>
                  <td>{reached(r)}</td>
                  <td>
                    <MedalResult medal={r.medal}>{resultText(r)}</MedalResult>
                  </td>
                  <td>
                    <Placings totals={resultTotals([r])} />
                  </td>
                  <td className={alignClass('end')}>{beatenText(resultTotals([r]))}</td>
                  {ranks && <td className={alignClass('end')}>{r.rank === null ? '—' : `#${count(r.rank)}`}</td>}
                </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollTable>
      {pager}
    </>
  );
}

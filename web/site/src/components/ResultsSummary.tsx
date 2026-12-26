/** A player's tournaments in one table, a row each: how often, the best result, the medals and the games, linking to every edition. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import SortHeader, { alignClass, useSort } from '@ttac/shared/SortHeader';
import { CATEGORY_ICON, recordCategory } from '../lib/achievements';
import { beatenNote, beatenText, bestText, editionName, medalsText, placingsNote, resultsHref, SUMMARY_COLUMNS, type TournamentSummary } from '../lib/results';
import Placings from './Placings';
import ScrollTable from './ScrollTable';

/** ResultsSummary lists player's tournaments in the order given until a header is chosen. */
export default function ResultsSummary({ player, summaries }: { player: string; summaries: readonly TournamentSummary[] }) {
  const [rows, sort, onSort] = useSort(summaries, SUMMARY_COLUMNS);
  const head = { sort, onSort };
  return (
    <ScrollTable label={tr('Tournaments')}>
      <table className="leaderboard-table records-table">
        <caption className="visually-hidden">{tr("The player's tournaments, with their best result in each")}</caption>
        <thead>
          <tr>
            <SortHeader col="tournament" {...head}>{tr('Tournament')}</SortHeader>
            <SortHeader col="editions" {...head} align="end" hint={tr('How many seasons, years or rounds of it they played in. Choose the tournament to see each one.')}>{tr('Played')}</SortHeader>
            <th scope="col">{tr('Best Result')}</th>
            <SortHeader col="medals" {...head}>{tr('Medals')}</SortHeader>
            <SortHeader col="placings" {...head} hint={placingsNote()}>{tr('Placings')}</SortHeader>
            <SortHeader col="beaten" {...head} align="end" hint={beatenNote()}>{tr('Beaten')}</SortHeader>
            <SortHeader col="last" {...head}>{tr('Last played')}</SortHeader>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 && (
            <tr>
              <td colSpan={7} className="ach-empty">{tr('No tournaments match these filters.')}</td>
            </tr>
          )}
          {rows.map((s) => (
            <tr key={s.name}>
              <td className="ach-tournament">
                <span aria-hidden="true">{CATEGORY_ICON[recordCategory(s.name)]}</span> <a href={resultsHref(player, [s.name])}>{s.name}</a>
              </td>
              <td className={alignClass('end')}>{count(s.editions)}</td>
              <td>
                {bestText(s.best)}
                {s.best !== null && s.editions > 1 && <span className="ach-details"> {editionName(s.best)}</span>}
              </td>
              <td className="ach-record">{medalsText(s.medals)}</td>
              <td>
                <Placings totals={s.totals} />
              </td>
              <td className={alignClass('end')}>{beatenText(s.totals)}</td>
              <td className="ach-date">{s.lastPlayed}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </ScrollTable>
  );
}

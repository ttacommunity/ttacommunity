/** Several players' tournament results side by side: what they add up to, then an edition a row, with a column a player. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import type { PlayerResult } from '@ttac/shared/ratings';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { statusClass } from '@ttac/shared/status';
import { ColumnNote } from '@ttac/shared/Tip';
import type { ReactNode } from 'react';
import { CATEGORY_ICON, recordCategory } from '../lib/achievements';
import { catalogueHref } from '../lib/catalogue-view';
import { beatenNote, beatenText, bestText, comparedColumns, compareEditions, editionName, medalCounts, medalsText, placingsNote, resultTotals, timesAhead, type ComparedEdition, type ResultTotals } from '../lib/results';
import MedalResult from './MedalResult';
import Panel from './Panel';
import Placings from './Placings';
import PlayerLink from './PlayerLink';
import ResultsKey from './ResultsKey';
import ScrollTable from './ScrollTable';
import { usePaged } from './usePaged';
import './AchievementsPage.css';

/** Compared is a player and their results in the tournaments chosen. */
export type Compared = { name: string; results: readonly PlayerResult[] };

interface Props {
  players: readonly Compared[];
  everyEdition: boolean;
}

/** ResultsComparison compares players in the editions they all played in, or in every edition one of them did. */
export default function ResultsComparison({ players, everyEdition }: Props) {
  const editions = compareEditions(players.map((p) => p.results), everyEdition);
  const [rows, sort, onSort] = useSort(editions, comparedColumns(players.length));
  const [shown, pager] = usePaged(rows, `${players.map((p) => p.name).join()} ${editions.length} ${sort?.col} ${sort?.desc}`);
  const head = { sort, onSort };
  return (
    <>
      <Summary players={players} editions={editions} />
      <Panel id="results" title={tr('Results ({count})', { count: editions.length })}>
        <ResultsKey />
        <ScrollTable label={tr("The players' tournament results")}>
          <table className="leaderboard-table records-table">
            <caption className="visually-hidden">{tr("The players' tournament results")}</caption>
            <thead>
              <tr>
                <SortHeader col="tournament" {...head}>{tr('Tournament')}</SortHeader>
                {players.map((p, i) => (
                  <SortHeader key={p.name} col={`player${i}`} {...head}>{p.name}</SortHeader>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <tr>
                  <td colSpan={players.length + 1} className="ach-empty">{tr('They have no edition of these tournaments in common.')}</td>
                </tr>
              )}
              {shown.map(({ edition: e, results }) => (
                <tr key={`${e.slug} ${e.season} ${e.edition}`}>
                  <td className="ach-tournament ach-compared">
                    <span aria-hidden="true">{CATEGORY_ICON[recordCategory(e.tournament)]}</span> {e.shown ? <a href={catalogueHref(e.slug)}>{e.tournament}</a> : e.tournament}
                    <span className="ach-details">{editionName(e)}</span>
                    {e.finished === null ? <span className={statusClass('good')}>{tr('Running')}</span> : <span className="ach-details">{e.finished}</span>}
                  </td>
                  {results.map((r, i) => (
                    <td key={players[i].name} className="ach-compared">{r === null ? '—' : <Result result={r} />}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollTable>
        {pager}
      </Panel>
    </>
  );
}

/** Summary is what each player's results in the editions listed add up to, a column a player. */
function Summary({ players, editions }: { players: readonly Compared[]; editions: readonly ComparedEdition[] }) {
  const results = players.map((_, i) => editions.flatMap((e) => e.results[i] ?? []));
  const totals = results.map(resultTotals);
  const ahead = timesAhead(editions, players.length);
  const lines: { label: string; hint?: string; cells: ReactNode[] }[] = [
    { label: tr('Editions played'), cells: results.map((r) => count(r.length)) },
    { label: tr('Finished ahead'), hint: tr('The finished editions where they did better than every other player here who was in it: by medal, then group, place and stage.'), cells: ahead.map((n) => count(n)) },
    { label: tr('Medals'), cells: results.map((r) => medalsText(medalCounts(r))) },
    { label: tr('Placings'), hint: placingsNote(), cells: totals.map((t) => <Placings totals={t} />) },
    { label: tr('Beaten'), hint: beatenNote(), cells: totals.map(beatenText) },
  ];
  return (
    <Panel id="results-summary" title={tr('Summary')}>
      <ScrollTable label={tr('Summary')}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('What the results below add up to, by player')}</caption>
          <thead>
            <tr>
              <td />
              {players.map((p) => (
                <th key={p.name} scope="col">
                  <PlayerLink name={p.name} />
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lines.map(({ label, hint, cells }) => (
              <tr key={label}>
                <th scope="row">
                  {label}
                  <ColumnNote note={hint} />
                </th>
                {cells.map((cell, i) => (
                  <td key={players[i].name}>{cell}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
    </Panel>
  );
}

/** Games is how a player's games were placed, and the share of the opponents they beat. */
function Games({ totals }: { totals: ResultTotals }) {
  return (
    <span className="ach-details">
      <Placings totals={totals} /> · {tr('{share} beaten', { share: beatenText(totals) })}
    </span>
  );
}

/** Result is how far a player got in an edition, with their games and their rank then. */
function Result({ result }: { result: PlayerResult }) {
  return (
    <>
      <MedalResult medal={result.medal}>{bestText(result)}</MedalResult>
      <Games totals={resultTotals([result])} />
      {result.rank !== null && <span className="ach-details">{tr('Rank #{rank}', { rank: count(result.rank) })}</span>}
    </>
  );
}

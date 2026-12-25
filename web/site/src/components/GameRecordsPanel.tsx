/** DANeo's Highest Single-Match Scores panel, for any tournament: its ten highest winning scores, with the opponents. */
import { tr } from '@ttac/shared/i18n';
import type { GameRecord } from '@ttac/shared/ratings';
import { cultureScore, opponentsLine, showsWorldChampion } from '../lib/tournament-series';
import PlayerLink from './PlayerLink';
import { TitleBadge } from './PlayerMarks';
import Message from './Message';
import Panel from './Panel';
import ScrollTable from './ScrollTable';

/** GameRecordsPanel shows the games, or waiting while records is null, and nothing for a tournament with none. */
export default function GameRecordsPanel({
  records,
  waiting,
  title,
  intro,
  slug,
}: {
  records: readonly GameRecord[] | null;
  waiting: string;
  title: string;
  intro: string;
  slug: string;
}) {
  if (records !== null && records.length === 0) return null;
  return (
    <Panel id="game-records" icon="📈" title={title} aside={<span className="tag">{tr('Top Single-Game Scores')}</span>}>
      <p className="records-intro">{intro}</p>
      <ScrollTable label={tr('Game records')}>
        <table className="leaderboard-table trophy-table">
          <caption className="visually-hidden">{tr('The ten highest winning scores')}</caption>
          <thead>
            <tr>
              <th scope="col" className="col-rank">
                {tr('Rank')}
              </th>
              <th scope="col">{tr('Competitor')}</th>
              <th scope="col" className="col-right">
                {tr('Culture Score')}
              </th>
              <th scope="col">{tr('Opponents & Match Scores')}</th>
              <th scope="col">{tr('Division & Match ID')}</th>
              <th scope="col" className="col-right">
                {tr('Match Date')}
              </th>
            </tr>
          </thead>
          <tbody>
            {records === null ? (
              <Message form="row" colSpan={6}>
                {waiting}
              </Message>
            ) : (
              records.map((g, i) => (
                <tr key={`${g.tournament} ${g.date} ${g.name}`}>
                  <td className="cell-rank">#{i + 1}</td>
                  <td>
                    <PlayerLink name={g.name} />{' '}
                    {showsWorldChampion(slug, g.world_champion) && <TitleBadge title={{ code: 'WC' }} />}
                  </td>
                  <td className="cell-points">{cultureScore(g.score)}</td>
                  <td className="cell-opponents">
                    {g.opponents.length > 0 ? <span className="cell-opponents-list">{opponentsLine(g.opponents)}</span> : '-'}
                  </td>
                  <td className="cell-muted">{g.place.name}</td>
                  <td className="cell-date">{g.date}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </ScrollTable>
    </Panel>
  );
}

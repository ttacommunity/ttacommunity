/** The groups of a stage without a table, a card each: a game's places and scores, a match's games won, or who is playing. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import { statusClass } from '@ttac/shared/status';
import { stateTone } from '../lib/progress';
import { comparableIn, statusLabel, type CardRow, type GameCard } from '../lib/game-groups';
import type { RowRef } from './FindMe';
import GroupHead from './GroupHead';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';

interface Props {
  card: GameCard;
  title: string;
  /** The player singled out, '' for none. */
  player: string;
  /** The ref for the reader's own row, once they ask for it. */
  mine?: RowRef;
}

/** GameCardTable is one card's table. */
export default function GameCardTable({ card, title, player, mine }: Props) {
  const { kind } = card;
  return (
    <section className="season-tables-group">
      <GroupHead players={comparableIn(card)}>
        {title} <span className={statusClass(stateTone(card.status))}>{statusLabel(card.status)}</span>
      </GroupHead>
      <ScrollTable label={title}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{kind === 'players' ? tr('Players of {group}', { group: title }) : tr('Results of {group}', { group: title })}</caption>
          <thead>
            <tr>
              {kind === 'game' && <th scope="col">#</th>}
              <th scope="col">{tr('Player')}</th>
              {kind === 'game' && <th scope="col" className="col-num">{tr('Score')}</th>}
              {kind === 'match' && <th scope="col" className="col-num">{tr('Games won')}</th>}
            </tr>
          </thead>
          <tbody>
            {card.rows.map((r, at) => (
              <Line key={at} r={r} kind={kind} chosen={r.name.toLowerCase() === player.toLowerCase()} mine={mine} />
            ))}
          </tbody>
        </table>
      </ScrollTable>
    </section>
  );
}

/** Line is a player's row; chosen singles it out, and with mine it is the reader's own. */
function Line({ r, kind, chosen, mine }: { r: CardRow; kind: GameCard['kind']; chosen: boolean; mine?: RowRef }) {
  return (
    <tr ref={chosen ? mine : undefined} className={chosen ? (mine !== undefined ? 'row-chosen jump-highlight' : 'row-chosen') : undefined}>
      {kind === 'game' && <td>{r.place ?? '—'}</td>}
      <td>
        <PlayerLink name={r.name} />
        {r.note !== '' && <span className="game-outcome"> ({r.note})</span>}
        {r.scores.length > 0 && <div className="cell-muted">{r.scores.join(' · ')}</div>}
      </td>
      {kind === 'game' && <td className="cell-num">{r.score === null ? '—' : count(r.score)}</td>}
      {kind === 'match' && <td className="cell-num">{r.won}</td>}
    </tr>
  );
}

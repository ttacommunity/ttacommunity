/** The cells of a table of chips on /design. */
import type { ChipPlayer } from '@ttac/shared/ratings';
import { alignClass } from '@ttac/shared/SortHeader';
import { CashbackCell, ChipsCell, InPlayCell } from './ChipCells';

const sample = (name: string, p: Partial<ChipPlayer>): ChipPlayer => ({ name, stage: 1, place: 1, chips: null, in_play: null, pot: null, cashback: 0, out: null, chips_after: [], list: null, ...p });

const PLAYERS = [sample('Ann', { chips: 2500, in_play: 1000, pot: 4000, cashback: 76.42 }), sample('Bob', { chips: 800, cashback: 50, out: 'too_few_chips' }), sample('Cat', {})];

export default function ChipCellsSample() {
  return (
    <table className="leaderboard-table many-columns">
      <thead>
        <tr>
          <th scope="col" className={alignClass('end')}>Chips</th>
          <th scope="col">Player</th>
          <th scope="col" className={alignClass('end')}>In play</th>
          <th scope="col" className={alignClass('end')}>Cashback</th>
        </tr>
      </thead>
      <tbody>
        {PLAYERS.map((p) => (
          <tr key={p.name}>
            <ChipsCell p={p} />
            <td>{p.name}</td>
            <InPlayCell p={p} />
            <CashbackCell p={p} />
          </tr>
        ))}
      </tbody>
    </table>
  );
}

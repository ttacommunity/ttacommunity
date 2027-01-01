/** The cells of a table of chips on /design. */
import type { ChipPlayer } from '@ttac/shared/ratings';
import { alignClass } from '@ttac/shared/SortHeader';
import { ChipsCell, InPlayCell } from './ChipCells';

const sample = (name: string, p: Partial<ChipPlayer>): ChipPlayer => ({ name, stage: 1, place: 1, chips: null, in_play: null, pot: null, cashback: 0, out: null, chips_after: [], list: null, ...p });

const PLAYERS = [sample('Ann', { chips: 2500, in_play: 1000, pot: 4000 }), sample('Bob', { chips: 3900 }), sample('Cat', {})];

export default function ChipCellsSample() {
  return (
    <table className="leaderboard-table">
      <thead>
        <tr>
          <th scope="col" className={alignClass('end')}>Chips</th>
          <th scope="col">Player</th>
          <th scope="col" className={alignClass('end')}>In play</th>
        </tr>
      </thead>
      <tbody>
        {PLAYERS.map((p) => (
          <tr key={p.name}>
            <ChipsCell p={p} />
            <td>{p.name}</td>
            <InPlayCell p={p} />
          </tr>
        ))}
      </tbody>
    </table>
  );
}

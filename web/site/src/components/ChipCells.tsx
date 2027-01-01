/** The cells of a table of chips: a player's chips with what is in hand under them, what they have in play with its prize pool, and the cashback they are still to be paid. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import type { ChipPlayer } from '@ttac/shared/ratings';
import { alignClass } from '@ttac/shared/SortHeader';
import { cashbackDue, inHand } from '../lib/chips';
import './ChipCells.css';

/** ChipsCell is a player's chips, a dash when they are not known. */
export function ChipsCell({ p }: { p: ChipPlayer | null }) {
  const hand = p === null ? null : inHand(p);
  return (
    <td className={alignClass('end')}>
      {p === null || p.chips === null ? '—' : count(p.chips)}
      {hand !== null && <div className="muted chip-cell-sub">{tr('{chips} in hand', { chips: count(hand) })}</div>}
    </td>
  );
}

/** InPlayCell is what a player has staked on a game still going, and the chips it is played for; empty without one. */
export function InPlayCell({ p }: { p: ChipPlayer | null }) {
  return (
    <td className={alignClass('end')}>
      {p !== null && p.in_play !== null && p.pot !== null && (
        <>
          {count(p.in_play)}
          <div className="muted chip-cell-sub">{tr('Prize pool {chips}', { chips: count(p.pot) })}</div>
        </>
      )}
    </td>
  );
}

/** CashbackCell is the cashback a player is still to be paid; empty for one who is out. */
export function CashbackCell({ p }: { p: ChipPlayer | null }) {
  const due = p === null ? null : cashbackDue(p);
  return <td className={alignClass('end')}>{due !== null && due.toFixed(2)}</td>;
}

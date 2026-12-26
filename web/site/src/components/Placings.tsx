/** How games were placed: how many ended first, second, third and last at the table, each in its place's colour. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import { placingsShown, type ResultTotals, type TablePlace } from '../lib/results';
import './Placings.css';

const PLACES: Record<TablePlace, string> = { first: tr('1st'), second: tr('2nd'), third: tr('3rd'), last: tr('last') };

/** Placings writes the counts between bars, "2 | 30 | 15 | 29"; duels have two, three-player games three. A screen reader hears each one's place. */
export default function Placings({ totals }: { totals: Pick<ResultTotals, 'placings' | 'tableSize'> }) {
  return (
    <span className="placings">
      {placingsShown(totals).map(({ place, games }, i) => (
        <span key={place}>
          {i > 0 && <span className="placings-bar" aria-hidden="true">|</span>}
          <span className="visually-hidden">{PLACES[place]}: </span>
          <span className={`placings-${place}`}>{count(games)}</span>
        </span>
      ))}
    </span>
  );
}

/** PlacingsKey names the places in the order and colours Placings writes them: "1st | 2nd | 3rd | last". */
export function PlacingsKey() {
  return (
    <span className="placings">
      {(['first', 'second', 'third', 'last'] as const).map((place, i) => (
        <span key={place}>
          {i > 0 && <span className="placings-bar" aria-hidden="true">|</span>}
          <span className={`placings-${place}`}>{PLACES[place]}</span>
        </span>
      ))}
    </span>
  );
}

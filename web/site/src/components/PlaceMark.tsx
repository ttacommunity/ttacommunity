/** A place in a season's table: the medal of one on the season's podium, else the number, or a dash for none yet. */
import type { TableRow } from '@ttac/shared/ratings';
import { placeLabel } from '../lib/catalogue-view';
import MedalResult from './MedalResult';

const MEDAL = { gold: '🥇', silver: '🥈', bronze: '🥉' } as const;
const PLACE = { gold: 1, silver: 2, bronze: 3 } as const;

export default function PlaceMark({ place, medal }: Pick<TableRow, 'place' | 'medal'>) {
  if (medal === null) return place ?? '—';
  return (
    <MedalResult medal={medal}>
      <span aria-hidden="true">{MEDAL[medal]}</span>
      <span className="visually-hidden">{placeLabel(PLACE[medal])}</span>
    </MedalResult>
  );
}

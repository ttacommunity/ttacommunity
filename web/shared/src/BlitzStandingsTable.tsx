/** BlitzStandingsTable is the head and body of a blitz edition's standings, sortable by any column, for the site and admin alike; each puts its own table around it. */
import { tr } from './i18n';
import type { ReactNode } from 'react';
import SortHeader, { useSort } from './SortHeader';
import Tip from './Tip';
import { STANDING_COLUMNS, drawLabel, roundsPlayed, roundsNote, pointsNote, resultsLabel, startLabel } from './blitz';
import type { BlitzStanding } from './game-form';

interface Props {
  standings: BlitzStanding[];
  /** What fixed the starting ranks: null before round 1. */
  fixedBy: 'rating' | 'lot' | null;
  tieBreaks: boolean;
  /** What shows before a player's name, such as their flag. */
  marks?: (s: BlitzStanding) => ReactNode;
}

export default function BlitzStandingsTable({ standings, fixedBy, tieBreaks, marks }: Props) {
  const [rows, sort, sortBy] = useSort(standings, STANDING_COLUMNS);
  const start = startLabel(fixedBy);
  return (
    <>
      <thead>
        <tr>
          <SortHeader col="rank" sort={sort} onSort={sortBy} align="end">
            {tr('Rank')}
          </SortHeader>
          <SortHeader col="player" sort={sort} onSort={sortBy}>
            {tr('Player')}
          </SortHeader>
          <SortHeader col="points" sort={sort} onSort={sortBy} align="end">
            {tr('Points')}
          </SortHeader>
          <SortHeader col="played" sort={sort} onSort={sortBy} align="end" hint={tr('Rounds played, forfeits included')}>
            {tr('Rounds')}
          </SortHeader>
          <SortHeader col="results" sort={sort} onSort={sortBy} align="end">
            W-L-T
          </SortHeader>
          <SortHeader col="byes" sort={sort} onSort={sortBy} align="end">
            {tr('Byes')}
          </SortHeader>
          {tieBreaks && (
            <>
              <SortHeader col="cut1" sort={sort} onSort={sortBy} align="end" hint="Buchholz Cut 1">
                BH-C1
              </SortHeader>
              <SortHeader col="buchholz" sort={sort} onSort={sortBy} align="end" hint="Buchholz">
                BH
              </SortHeader>
              <SortHeader col="sb" sort={sort} onSort={sortBy} align="end" hint="Sonneborn-Berger">
                SB
              </SortHeader>
            </>
          )}
          {start !== null && (
            <SortHeader col="start" sort={sort} onSort={sortBy} align="end">
              {start}
            </SortHeader>
          )}
        </tr>
      </thead>
      <tbody>
        {rows.map((s) => {
          const note = pointsNote(s);
          const rNote = roundsNote(s);
          return (
            <tr key={s.name} className={s.status === 'dropped' ? 'blitz-dropped' : undefined}>
              <td className="num">
                <DrawMark s={s} fixedBy={fixedBy} />
                {s.rank}
              </td>
              <th scope="row">
                {marks?.(s)}
                {s.name}
                {s.status === 'dropped' && <span className="blitz-note">{tr('dropped')}</span>}
              </th>
              <td className="num">
                {note !== null ? (
                  <Tip note={note}>
                    {s.points}
                    <span className="blitz-draw">*</span>
                  </Tip>
                ) : (
                  s.points
                )}
              </td>
              <td className="num">
                {rNote !== null ? (
                  <Tip note={rNote}>
                    {roundsPlayed(s)}
                    <span className="blitz-draw">*</span>
                  </Tip>
                ) : (
                  roundsPlayed(s)
                )}
              </td>
              <td className="num">{resultsLabel(s)}</td>
              <td className="num">{s.byes}</td>
              {tieBreaks && (
                <>
                  <td className="num">{s.buchholz_cut1}</td>
                  <td className="num">{s.buchholz}</td>
                  <td className="num">{s.sonneborn_berger}</td>
                </>
              )}
              {start !== null && <td className="num">{s.starting_rank ?? '–'}</td>}
            </tr>
          );
        })}
      </tbody>
    </>
  );
}

/** DrawMark marks a rank the lot or the seed ordered, before the number in a slot of its own so the numbers line up, with the ranks it was ordered among as its text; the slot stays empty for a rank held alone or before round 1. */
function DrawMark({ s, fixedBy }: { s: BlitzStanding; fixedBy: 'rating' | 'lot' | null }) {
  const label = drawLabel(s, fixedBy);
  return (
    <span className="blitz-draw-slot">
      {label !== null && (
        <span className="blitz-draw" title={label}>
          *<span className="visually-hidden">{label}</span>
        </span>
      )}
    </span>
  );
}

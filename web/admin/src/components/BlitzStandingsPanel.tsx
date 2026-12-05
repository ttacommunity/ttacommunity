/** The standings tab of a blitz edition's page. */
import { useState } from 'react';
import { TIE_BREAKS, UNPLAYED_NOTE, lastTieBreak } from '@ttac/shared/blitz';
import { type BlitzStanding } from '@ttac/shared/game-form';
import BlitzStandingsTable from '@ttac/shared/BlitzStandingsTable';
import AdminTable from './AdminTable';

/** StandingsPanel shows the standings as the site does, by rank: how the edition scores and breaks ties, then rank (marked before the number where the lot or the seed ordered it; fixedBy is what fixed the starting ranks, null before round 1), the starting rank once fixed, points, rounds played, byes and, on request, the tie-breaks; dropped players last. */
export function StandingsPanel({ standings, scoring, fixedBy }: { standings: BlitzStanding[]; scoring: string; fixedBy: 'rating' | 'lot' | null }) {
  const [tieBreaks, setTieBreaks] = useState(false);
  return (
    <>
      <div className="blitz-table-bar muted">
        <span>{scoring}</span>
        <label className="setting-inline">
          <input type="checkbox" checked={tieBreaks} onChange={(e) => setTieBreaks(e.target.checked)} /> Show tie-breaks
        </label>
      </div>
      {standings.length === 0 && <p className="muted">Nobody to rank yet.</p>}
      {standings.length > 0 && (
        <AdminTable caption="The standings">
          <BlitzStandingsTable standings={standings} fixedBy={fixedBy} tieBreaks={tieBreaks} />
        </AdminTable>
      )}
      {standings.length > 0 && (
        <p className="muted blitz-footnote">
          {fixedBy !== null && standings.some((s) => s.place_from !== s.place_to) && (
            <>
              <span className="blitz-draw">*</span> Equal on every tie-break; ordered by {lastTieBreak(fixedBy)}.{' '}
            </>
          )}
          Ties: {TIE_BREAKS.map((t) => t.label).join(', ')}, in that order. {UNPLAYED_NOTE}
        </p>
      )}
    </>
  );
}

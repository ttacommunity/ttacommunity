/** A player's road through a bracket: each of their groups in order, with who was in it and how they did, then the route in a line. */
import { tr } from '@ttac/shared/i18n';
import type { BracketGroup } from '@ttac/shared/ratings';
import { road, seedLabel, type ViewRound } from '../lib/bracket';

export default function RoadSteps({ rounds, thirdPlace, entrant }: { rounds: ViewRound[]; thirdPlace: BracketGroup | null; entrant: number }) {
  const steps = road(rounds, entrant, thirdPlace);
  return (
    <>
      <ol className="bracket-road-steps">
        {steps.map((st) => (
          <li key={st.round} className="bracket-road-step">
            <span className="bracket-road-round">{st.round}</span>
            <span className="bracket-road-group">{st.label}</span>
            <ol className="bracket-seats">
              {st.group.seats.map((s) => (
                <li key={s.entrant} className={s.entrant === entrant ? 'bracket-seat bracket-seat-me' : 'bracket-seat'}>
                  <span className="bracket-name">
                    {s.name} {seedLabel(s)}
                  </span>
                </li>
              ))}
            </ol>
            <span className="bracket-road-result">{st.result}</span>
          </li>
        ))}
      </ol>
      <p className="records-intro">{tr('Route: {route}.', { route: steps.map((st) => (st.final ? st.round : `${st.round} ${st.label}`)).join(' → ') })}</p>
    </>
  );
}

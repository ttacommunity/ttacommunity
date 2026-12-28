/** A ruling's points: each player of the game with the tournament points they get. */
import type { PointsForm } from '../lib/game-changes';

export default function RulingFields({ points, onChange }: { points: PointsForm[]; onChange: (points: PointsForm[]) => void }) {
  return (
    <>
      <p className="muted">The game keeps its scores and ratings as played. Only these points change in the standings.</p>
      <div className="field-row">
        {points.map((p, i) => (
          <label key={p.player}>
            {p.player}
            <input className="input-antique" type="number" min={-100} max={100} step="any" value={p.points} required
              onChange={(e) => onChange(points.map((x, j) => (j === i ? { ...x, points: e.target.value } : x)))} />
          </label>
        ))}
      </div>
    </>
  );
}

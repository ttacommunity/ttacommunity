/** A record against somebody: games finished ahead, behind and level, "21 - 14 - 0", each in its colour. */
import './WinLossDraw.css';

export default function WinLossDraw({ wins, losses, draws }: { wins: number; losses: number; draws: number }) {
  return (
    <span className="wld">
      <span className="wld-num win">{wins}</span> - <span className="wld-num loss">{losses}</span> - <span className="wld-num draw">{draws}</span>
    </span>
  );
}

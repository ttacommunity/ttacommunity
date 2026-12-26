/** A game's seats side by side, each in its box: its number, its player, and which is the viewer's and which goes first. */
import { tr } from '@ttac/shared/i18n';
import Inset from '@ttac/shared/Inset';
import PlayerLink from './PlayerLink';
import './GameSeats.css';

export type GameSeat = { seat: number; player: string; mine: boolean; first?: boolean };

/** GameSeats shows seats in the order given. */
export default function GameSeats({ seats }: { seats: GameSeat[] }) {
  return (
    <div className="game-seats">
      {seats.map((s) => (
        <Inset key={s.seat}>
          <span className="game-seat">
            <strong>{tr('Seat {seat}', { seat: s.seat })}</strong> · <PlayerLink name={s.player} />
            {s.mine && ` ${tr('(you)')}`}
            {s.first === true && ` · ${tr('goes first')}`}
          </span>
        </Inset>
      ))}
    </div>
  );
}

/** Prominent card on the TTA Pulse lobby showing the signed-in player's active (prepared or running) match. */
import { tr } from '@ttac/shared/i18n';
import PulsePactReport from './PulsePactReport';
import Inset from '@ttac/shared/Inset';
import {
  gameAge,
  type PulseMatch,
} from '../lib/pulse';
import GameSeats from './GameSeats';
import GameStateAside from './GameStateAside';
import Panel from './Panel';
import PlayerLink from './PlayerLink';

interface Props {
  apiUrl: string;
  match: PulseMatch;
  /** The member's seat in match, marked as theirs. */
  mySeat: number;
  seasonRulesLabel?: string;
}


export default function PulseCurrentMatchCard({ apiUrl, match, mySeat, seasonRulesLabel }: Props) {
  const team1 = match.players.filter((p) => p.team === 1);
  const team2 = match.players.filter((p) => p.team === 2);

  return (
    <Panel
      id="pulse-current-game"
      icon="⚔️"
      title={tr('Your Current Game · {mode}', { mode: match.mode })}
      subtitle={`${match.game_name}${seasonRulesLabel ? ` · ${seasonRulesLabel}` : ''}`}
      aside={
        <GameStateAside state={match.state === 'prepared' ? tr('Launching') : tr('In progress')} age={gameAge(match)} code={match.game_code} />
      }
    >
      {match.mode === '2v2' ? (
        <div className="pulse-current-teams">
          {[
            { label: tr('Team 1'), members: team1 },
            { label: tr('Team 2'), members: team2 },
          ].map((team) => (
            <Inset key={team.label}>
              <div className="pulse-team-members">
                <strong>{team.label}</strong>
                {team.members.map((p) => (
                  <span key={p.seat} className="pulse-seat-chip">
                    #{p.seat} <PlayerLink name={p.player} ranking="pulse" />
                    {p.seat === mySeat && ` ${tr('(you)')}`}
                    {p.is_fixed_pair && ` · ${tr('fixed pair')}`}
                  </span>
                ))}
              </div>
            </Inset>
          ))}
        </div>
      ) : (
        <GameSeats seats={match.players.map((p) => ({ seat: p.seat, player: p.player, mine: p.seat === mySeat }))} />
      )}

      {match.mode === '2v2' && (
        <div className="pulse-actions">
          <PulsePactReport apiUrl={apiUrl} match={match} mySeat={mySeat} />
        </div>
      )}
    </Panel>
  );
}

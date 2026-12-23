/** Prominent card on the TTA Pulse lobby showing the signed-in player's active (prepared or running) match. */
import { tr } from '@ttac/shared/i18n';
import PulsePactReport from './PulsePactReport';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import {
  gameAge,
  type PulseMatch,
} from '../lib/pulse';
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
        <div className="pulse-board-aside">
          <span className="pill">{match.state === 'prepared' ? tr('Launching') : tr('In progress')}</span>
          {gameAge(match) !== null && <span className="tag">{gameAge(match)}</span>}
          {match.game_code && <CopyCode code={match.game_code} />}
        </div>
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
                    #{p.seat} <PlayerLink name={p.player} />
                    {p.seat === mySeat && ` ${tr('(you)')}`}
                    {p.is_fixed_pair && ` · ${tr('fixed pair')}`}
                  </span>
                ))}
              </div>
            </Inset>
          ))}
        </div>
      ) : (
        <div className="pulse-current-seats">
          {match.players.map((p) => (
            <Inset key={p.seat}>
              <span className="pulse-seat-chip">
                <strong>{tr('Seat {seat}', { seat: p.seat })}</strong> · <PlayerLink name={p.player} />
                {p.seat === mySeat && ` ${tr('(you)')}`}
              </span>
            </Inset>
          ))}
        </div>
      )}

      {match.mode === '2v2' && (
        <div className="pulse-actions">
          <PulsePactReport apiUrl={apiUrl} match={match} mySeat={mySeat} />
        </div>
      )}
    </Panel>
  );
}

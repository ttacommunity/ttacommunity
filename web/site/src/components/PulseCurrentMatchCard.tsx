/** Prominent card on the TTA Pulse lobby showing the signed-in player's active (prepared or running) match. */
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import { useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import {
  reportPulsePact,
  type PulseMatch,
  type PulseMatchPlayer,
} from '../lib/pulse';
import Panel from './Panel';
import PlayerLink from './PlayerLink';

interface Props {
  apiUrl: string;
  match: PulseMatch;
  myCGELogin: string;
  seasonRulesLabel?: string;
}

function isSelf(p: PulseMatchPlayer, myCGELogin: string): boolean {
  const me = myCGELogin.toLowerCase();
  return p.player.toLowerCase() === me;
}

export default function PulseCurrentMatchCard({ apiUrl, match, myCGELogin, seasonRulesLabel }: Props) {
  const [formKind, setFormKind] = useState<'none' | 'pact'>('none');
  const [accused, setAccused] = useState('');
  const [pactNote, setPactNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ kind: OutcomeKind; text: string } | null>(null);

  const openPactForm = () => {
    setAccused('');
    setPactNote('');
    setNotice(null);
    setFormKind('pact');
  };

  const submitPact = async () => {
    setBusy(true);
    setNotice(null);
    try {
      await reportPulsePact(apiUrl, match.match_id, accused, pactNote);
      setFormKind('none');
      setNotice({ kind: 'done', text: 'Pact report submitted for moderator review.' });
    } catch (err) {
      setNotice({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not submit pact report.' });
    } finally {
      setBusy(false);
    }
  };

  const team1 = match.players.filter((p) => p.team === 1);
  const team2 = match.players.filter((p) => p.team === 2);

  return (
    <Panel
      id="pulse-current-game"
      icon="⚔️"
      title={`Your Current Game · ${match.mode.toUpperCase()}`}
      subtitle={`${match.game_name}${seasonRulesLabel ? ` · ${seasonRulesLabel}` : ''}`}
      aside={
        <div className="pulse-board-aside">
          <span className="pill">{match.state === 'prepared' ? 'Launching' : 'In progress'}</span>
          {match.game_code && <CopyCode code={match.game_code} />}
        </div>
      }
      size="reading"
    >
      {match.mode === '2v2' ? (
        <div className="pulse-current-teams">
          {[
            { label: 'Team 1', members: team1 },
            { label: 'Team 2', members: team2 },
          ].map((team) => (
            <Inset key={team.label}>
              <div className="pulse-team-members">
                <strong>{team.label}</strong>
                {team.members.map((p) => (
                  <span key={p.seat} className="pulse-seat-chip">
                    #{p.seat} <PlayerLink name={p.player} />
                    {isSelf(p, myCGELogin) && ' (you)'}
                    {p.is_fixed_pair && ' · fixed pair'}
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
                <strong>Seat {p.seat}</strong> · <PlayerLink name={p.player} />
                {isSelf(p, myCGELogin) && ' (you)'}
              </span>
            </Inset>
          ))}
        </div>
      )}

      {formKind === 'none' && match.mode === '2v2' && (
        <div className="pulse-actions">
          <button type="button" className="btn-quiet" disabled={busy} onClick={openPactForm}>
            Report accepted pact
          </button>
        </div>
      )}

      {formKind === 'pact' && (
        <div className="pulse-report-form">
          <label htmlFor="pulse-current-accused">Player who accepted a pact (optional)</label>
          <select
            id="pulse-current-accused"
            className="input-antique"
            value={accused}
            onChange={(e) => setAccused(e.target.value)}
            disabled={busy}
          >
            <option value="">Not specified</option>
            {match.players.map((p) => (
              <option key={p.seat} value={p.player}>
                {p.player}
              </option>
            ))}
          </select>
          <label htmlFor="pulse-current-pact-note">Details / replay code or screenshot link</label>
          <textarea
            id="pulse-current-pact-note"
            className="input-antique"
            rows={2}
            placeholder="e.g. Accepted military pact in Age II, turn 14"
            value={pactNote}
            onChange={(e) => setPactNote(e.target.value)}
            disabled={busy}
          />
          <div className="pulse-actions">
            <button
              type="button"
              className="btn-antique"
              disabled={busy || pactNote.trim() === ''}
              onClick={() => void submitPact()}
            >
              Submit report
            </button>
            <button type="button" className="btn-quiet" disabled={busy} onClick={() => setFormKind('none')}>
              Cancel
            </button>
          </div>
        </div>
      )}

      <div role="status">
        {notice !== null && <OutcomeNotice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
      </div>
    </Panel>
  );
}

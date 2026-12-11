/** Prominent card on the TTA Pulse lobby showing the signed-in player's active (prepared or running) match. */
import { useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import Note from '@ttac/shared/Note';
import {
  isAssignedCreator,
  reportPulseManualResult,
  reportPulsePact,
  type PulseManualSeatResult,
  type PulseMatch,
  type PulseMatchPlayer,
} from '../lib/pulse';
import Panel from './Panel';
import PlayerLink from './PlayerLink';

interface SeatDraft {
  seat: number;
  player: string;
  team?: number | null;
  result: PulseManualSeatResult['result'];
  score: string;
}

interface Props {
  apiUrl: string;
  match: PulseMatch;
  myCGELogin: string;
  seasonRulesLabel?: string;
  onUpdated: () => Promise<void> | void;
}

function isSelf(p: PulseMatchPlayer, myCGELogin: string): boolean {
  const me = myCGELogin.toLowerCase();
  return p.cge_login.toLowerCase() === me || p.player.toLowerCase() === me;
}

export default function PulseCurrentMatchCard({ apiUrl, match, myCGELogin, seasonRulesLabel, onUpdated }: Props) {
  const [formKind, setFormKind] = useState<'none' | 'result' | 'pact'>('none');
  const [resultCode, setResultCode] = useState(match.game_code ?? '');
  const [seatDrafts, setSeatDrafts] = useState<SeatDraft[]>([]);
  const [accused, setAccused] = useState('');
  const [pactNote, setPactNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const creator = isAssignedCreator(match, myCGELogin);
  const others = match.players.filter((p) => !isSelf(p, myCGELogin)).map((p) => p.player);

  const openResultForm = () => {
    setResultCode(match.game_code ?? '');
    setSeatDrafts(
      match.players.map((p) => ({
        seat: p.seat,
        player: p.player,
        team: p.team,
        result: 'finished',
        score: '',
      })),
    );
    setNotice(null);
    setFormKind('result');
  };

  const openPactForm = () => {
    setAccused('');
    setPactNote('');
    setNotice(null);
    setFormKind('pact');
  };

  const submitResult = async () => {
    const parsed: PulseManualSeatResult[] = [];
    for (const d of seatDrafts) {
      if (d.result === 'timed_out') {
        parsed.push({ seat: d.seat, result: 'timed_out', score: null });
        continue;
      }
      const num = Number.parseInt(d.score.trim(), 10);
      if (!Number.isFinite(num)) {
        setNotice(`Enter a numeric culture score for ${d.player} (negative if resigned).`);
        return;
      }
      parsed.push({ seat: d.seat, result: d.result, score: num });
    }
    setBusy(true);
    setNotice(null);
    try {
      await reportPulseManualResult(apiUrl, match.match_id, resultCode, parsed);
      setFormKind('none');
      setNotice('Result recorded! Standings and recent matches have been updated.');
      await onUpdated();
    } catch (err) {
      setNotice(err instanceof Error ? err.message : 'Could not record match result.');
    } finally {
      setBusy(false);
    }
  };

  const submitPact = async () => {
    setBusy(true);
    setNotice(null);
    try {
      await reportPulsePact(apiUrl, match.match_id, accused, pactNote);
      setFormKind('none');
      setNotice('Pact report submitted for moderator review.');
    } catch (err) {
      setNotice(err instanceof Error ? err.message : 'Could not submit pact report.');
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
      {match.manual && creator && (
        <Note title="You are the assigned game creator" tone="warning">
          Create this game in the Through the Ages app and invite{' '}
          <strong>{others.length > 0 ? others.join(', ') : 'your opponent(s)'}</strong>
          {match.mode === '2v2' ? ' (pacts forbidden in 2v2)' : ''}. When finished, click <strong>Report result</strong>{' '}
          below.
        </Note>
      )}

      {match.manual && !creator && (
        <Note title="Manual launch">
          <strong>
            {match.creator ? <PlayerLink name={match.creator} /> : 'Seat 1'}
          </strong>{' '}
          is creating this game in the TTA app and will invite you. Any participant can submit the final scores once the
          game ends.
        </Note>
      )}

      {match.mode === '2v2' ? (
        <div className="pulse-current-teams">
          {[
            { label: 'Team 1', members: team1 },
            { label: 'Team 2', members: team2 },
          ].map((team) => (
            <Inset key={team.label}>
              <div className="pulse-team-card">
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

      {formKind === 'none' && (match.manual || match.mode === '2v2') && (
        <div className="pulse-actions">
          {match.manual && (
            <button type="button" className="btn-antique" disabled={busy} onClick={openResultForm}>
              Report result
            </button>
          )}
          {match.mode === '2v2' && (
            <button type="button" className="btn-quiet" disabled={busy} onClick={openPactForm}>
              Report accepted pact
            </button>
          )}
        </div>
      )}

      {formKind === 'result' && (
        <div className="pulse-report-form">
          <label htmlFor="pulse-current-code">TTA game / replay code (optional)</label>
          <input
            id="pulse-current-code"
            type="text"
            className="input-antique"
            placeholder="e.g. KALOBE"
            value={resultCode}
            onChange={(e) => setResultCode(e.target.value)}
            disabled={busy}
          />
          {seatDrafts.map((d, idx) => (
            <div key={d.seat} className="pulse-seat-result-row">
              <strong>
                #{d.seat} {d.player}
                {d.team != null ? ` (T${d.team})` : ''}
              </strong>
              <select
                className="input-antique"
                aria-label={`Result for ${d.player}`}
                value={d.result}
                disabled={busy}
                onChange={(e) => {
                  const next = e.target.value as PulseManualSeatResult['result'];
                  setSeatDrafts((cur) => cur.map((x, i) => (i === idx ? { ...x, result: next } : x)));
                }}
              >
                <option value="finished">Finished</option>
                <option value="resigned">Resigned</option>
                <option value="timed_out">Timed out</option>
              </select>
              {d.result !== 'timed_out' && (
                <input
                  type="number"
                  className="input-antique pulse-score-input"
                  aria-label={`Culture score for ${d.player}`}
                  placeholder="Culture"
                  value={d.score}
                  disabled={busy}
                  onChange={(e) => {
                    const val = e.target.value;
                    setSeatDrafts((cur) => cur.map((x, i) => (i === idx ? { ...x, score: val } : x)));
                  }}
                />
              )}
            </div>
          ))}
          <div className="pulse-actions">
            <button type="button" className="btn-antique" disabled={busy} onClick={() => void submitResult()}>
              Save result
            </button>
            <button type="button" className="btn-quiet" disabled={busy} onClick={() => setFormKind('none')}>
              Cancel
            </button>
          </div>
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

      {notice && (
        <p role="status" className="pulse-mode-detail">
          {notice}
        </p>
      )}
    </Panel>
  );
}

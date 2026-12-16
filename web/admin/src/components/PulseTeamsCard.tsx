/** Admin's 2v2 Pulse teams: resetting a team's name and locking renames. */
import { useCallback, useEffect, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import type { AdminPulseTeam } from '../lib/pulse-admin';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

/** PulseTeamsCard lists the teams and resets one's name. */
export default function PulseTeamsCard() {
  const [teams, setTeams] = useState<Load<AdminPulseTeam[]>>({ kind: 'loading' });
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const reload = useCallback(async () => {
    const res = loadOf(await req.send<{ teams: AdminPulseTeam[] }>(req.pulseTeams));
    setTeams(res.kind === 'ready' ? { kind: 'ready', data: res.data.teams } : res);
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);

  const handleResetTeam = async (t: AdminPulseTeam, lockRenames: boolean) => {
    setBusy(true);
    setNotice(null);
    const res = await req.send<AdminPulseTeam>(
      req.resetPulseTeamName({ player_a: t.player_a, player_b: t.player_b, lock_renames: lockRenames }),
    );
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setNotice(
      `Reset ${t.player_a} & ${t.player_b} to "${res.data.team_name}"${lockRenames ? ' (renames locked)' : ''}.`,
    );
    await reload();
  };

  return (
      <AdminCard id="pulse-teams-moderation" title="2v2 Teams Moderation">
        <p className="muted">
          Reset inappropriate team names back to a fresh TTA-themed name and optionally lock custom renames.
        </p>

        {notice && (
          <p role="status" className="muted">
            {notice}
          </p>
        )}
        <Loading load={teams} />
        {teams.kind === 'ready' && teams.data.length === 0 && (
          <p className="muted">No persistent 2v2 teams have been formed yet.</p>
        )}
        {teams.kind === 'ready' && teams.data.length > 0 && (
          <AdminTable caption="2v2 Pulse teams">
            <thead>
              <tr>
                <th>Team Name</th>
                <th>Players</th>
                <th>Pending Proposal</th>
                <th>Status</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {teams.data.map((t) => (
                <tr key={`${t.player_a}-${t.player_b}`}>
                  <th scope="row">{t.team_name}</th>
                  <td>
                    {t.player_a} &amp; {t.player_b}
                  </td>
                  <td>{t.proposed_name ?? '—'}</td>
                  <td>{t.rename_locked ? <span className="pill">Locked</span> : 'Open'}</td>
                  <td>
                    <div className="format-bar-actions">
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        disabled={busy}
                        onClick={() => void handleResetTeam(t, false)}
                      >
                        Reset name
                      </button>
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        disabled={busy}
                        onClick={() => void handleResetTeam(t, true)}
                      >
                        Reset &amp; lock
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </AdminTable>
        )}
      </AdminCard>
  );
}

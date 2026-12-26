/** Admin's open pact reports in 2v2 Pulse games: ruling a team or player forfeits, or dismissing a report. */
import Sheet from '@ttac/shared/Sheet';
import { useDialog } from '@ttac/shared/Dialog';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import CopyCode from '@ttac/shared/CopyCode';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { INBOX_CHANGED } from '../lib/inbox';
import type { AdminPulseReport } from '../lib/pulse-admin';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

/** PulseReportsCard lists the open reports and rules on one in a sheet. */
export default function PulseReportsCard() {
  const dialog = useDialog();
  const [reports, setReports] = useState<Load<AdminPulseReport[]>>({ kind: 'loading' });
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [ruling, setRuling] = useState<{ report: AdminPulseReport; opener: HTMLElement } | null>(null);
  const rulingSheet = useRef<HTMLDialogElement>(null);
  const [forfeitPlayer, setForfeitPlayer] = useState('');
  const [forfeitTeam, setForfeitTeam] = useState('');
  const [rulingNote, setRulingNote] = useState('');
  const reload = useCallback(async () => {
    const res = loadOf(await req.send<{ reports: AdminPulseReport[] }>(req.pulseReports('open')));
    setReports(res.kind === 'ready' ? { kind: 'ready', data: res.data.reports } : res);
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);

  const handleDismiss = async (r: AdminPulseReport, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: `Dismiss the report on match #${r.match_id}?`, text: 'No ruling is made and the result stands.', action: 'Dismiss report' },
      opener,
    );
    if (sure) await handleResolve(r.report_id, 'dismissed');
  };

  const handleResolve = async (reportId: number, decision: 'dismissed' | 'upheld') => {
    setBusy(true);
    setNotice(null);
    const teamNum = forfeitTeam === '1' ? 1 : forfeitTeam === '2' ? 2 : null;
    const res = await req.send<unknown>(
      req.resolvePulseReport(reportId, {
        decision,
        forfeit_player: decision === 'upheld' && forfeitPlayer.trim() !== '' ? forfeitPlayer.trim() : null,
        forfeit_team: decision === 'upheld' ? teamNum : null,
        note: rulingNote.trim(),
      }),
    );
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    rulingSheet.current?.close();
    setForfeitPlayer('');
    setForfeitTeam('');
    setRulingNote('');
    setNotice(decision === 'upheld' ? 'Pact ruling upheld and applied.' : 'Pact report dismissed.');
    window.dispatchEvent(new Event(INBOX_CHANGED));
    await reload();
  };

  return (
    <>
      {dialog.element}
      {ruling !== null && (
        <Sheet
          dialog={rulingSheet}
          id="pulse-ruling"
          title={`Rule on match #${ruling.report.match_id}`}
          opener={ruling.opener}
          onClose={() => setRuling(null)}
          actions={
            <>
              <button type="button" className="btn-quiet" disabled={busy} onClick={() => rulingSheet.current?.close()}>
                Cancel
              </button>
              <button type="button" className="btn-antique" disabled={busy} onClick={() => void handleResolve(ruling.report.report_id, 'upheld')}>
                Uphold forfeit
              </button>
            </>
          }
        >
          <div className="sheet-body">
            <p>
              Reported by {ruling.report.reporter}
              {ruling.report.note ? `: “${ruling.report.note}”.` : '.'} A forfeit replaces the result on the standings; CGE&apos;s scores stay shown.
            </p>
            <div className="admin-add pulse-ruling-fields">
            {ruling.report.mode === '2v2' ? (
              <label>
                Forfeiting team
                <select className="input-antique" value={forfeitTeam} onChange={(e) => setForfeitTeam(e.target.value)}>
                  <option value="">Choose a team</option>
                  <option value="1">Team 1 forfeits</option>
                  <option value="2">Team 2 forfeits</option>
                </select>
              </label>
            ) : (
              <label>
                Forfeiting player
                <input type="text" className="input-antique" value={forfeitPlayer} onChange={(e) => setForfeitPlayer(e.target.value)} />
              </label>
            )}
            <label>
              Ruling note
              <textarea className="input-antique" rows={3} maxLength={1000} value={rulingNote} onChange={(e) => setRulingNote(e.target.value)} />
            </label>
            </div>
          </div>
        </Sheet>
      )}

      <AdminCard id="pulse-reports-heading" title="Open pact violation reports (2v2)">
        <p className="muted">
          Participants can flag a 2v2 Pulse match when an opponent accepts a forbidden pact. Upholding a report applies a
          forfeit ruling while keeping the raw CGE scores visible.
        </p>

        {notice && (
          <p role="status" className="muted">
            {notice}
          </p>
        )}

        <Loading load={reports} />
        {reports.kind === 'ready' && reports.data.length === 0 && (
          <p className="muted">No open pact reports.</p>
        )}
        {reports.kind === 'ready' && reports.data.length > 0 && (
          <AdminTable caption="Open TTA Pulse pact violation reports">
            <thead>
              <tr>
                <th>Match</th>
                <th>Code</th>
                <th>Reporter</th>
                <th>Accused</th>
                <th>Note</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {reports.data.map((r) => (
                <tr key={r.report_id}>
                  <th scope="row">
                    #{r.match_id} ({r.mode})
                  </th>
                  <td>
                    <CopyCode code={r.game_code ?? null} what="game code" />
                  </td>
                  <td>{r.reporter}</td>
                  <td>{r.accused ?? '—'}</td>
                  <td>{r.note || '—'}</td>
                  <td>
                    <div className="format-bar-actions">
                      <button
                        type="button"
                        className="btn-antique btn-compact"
                        disabled={busy}
                        onClick={(e) => {
                          setForfeitPlayer(r.accused ?? '');
                          setForfeitTeam('');
                          setRulingNote('');
                          setRuling({ report: r, opener: e.currentTarget });
                        }}
                      >
                        Rule
                      </button>
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        disabled={busy}
                        onClick={(e) => void handleDismiss(r, e.currentTarget)}
                      >
                        Dismiss
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </AdminTable>
        )}
      </AdminCard>
    </>
  );
}

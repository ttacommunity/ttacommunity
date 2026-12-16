/** The Pulse admin tab: start/manage 3-month TTA Pulse seasons and review/rule on pact violation reports. */
import Sheet from '@ttac/shared/Sheet';
import { useDialog } from '@ttac/shared/Dialog';
import { formatDate, viewerZone } from '@ttac/shared/time';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import CopyCode from '@ttac/shared/CopyCode';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import {
  defaultSeasonDraft,
  seasonStatus,
  SLOT_INTERVAL_OPTIONS,
  slugifySeason,
  type AdminPulseReport,
  type AdminPulseSeasonCreate,
  type AdminPulseTeam,
  type PulseSeasonInfo,
  type SeasonDraft,
} from '../lib/pulse-admin';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

export default function PulsePanel() {
  const dialog = useDialog();
  const zone = viewerZone();
  const [seasons, setSeasons] = useState<Load<PulseSeasonInfo[]>>({ kind: 'loading' });
  const [reports, setReports] = useState<Load<AdminPulseReport[]>>({ kind: 'loading' });
  const [teams, setTeams] = useState<Load<AdminPulseTeam[]>>({ kind: 'loading' });

  const [creating, setCreating] = useState(false);
  const [draft, setDraft] = useState<SeasonDraft>(() => defaultSeasonDraft());
  const [slugEdited, setSlugEdited] = useState(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const [ruling, setRuling] = useState<{ report: AdminPulseReport; opener: HTMLElement } | null>(null);
  const rulingSheet = useRef<HTMLDialogElement>(null);
  const [forfeitPlayer, setForfeitPlayer] = useState('');
  const [forfeitTeam, setForfeitTeam] = useState('');
  const [rulingNote, setRulingNote] = useState('');

  const reload = useCallback(async () => {
    const [sRes, rRes, tRes] = await Promise.all([
      req.send<{ seasons: PulseSeasonInfo[] }>(req.pulseSeasons),
      req.send<{ reports: AdminPulseReport[] }>(req.pulseReports('open')),
      req.send<{ teams: AdminPulseTeam[] }>(req.pulseTeams),
    ]);
    const sLoad = loadOf(sRes);
    setSeasons(sLoad.kind === 'ready' ? { kind: 'ready', data: sLoad.data.seasons } : sLoad);
    const rLoad = loadOf(rRes);
    setReports(rLoad.kind === 'ready' ? { kind: 'ready', data: rLoad.data.reports } : rLoad);
    const tLoad = loadOf(tRes);
    setTeams(tLoad.kind === 'ready' ? { kind: 'ready', data: tLoad.data.teams } : tLoad);
  }, []);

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

  useEffect(() => {
    void reload();
  }, [reload]);

  const handleCreateSeason = async () => {
    const startsAt = new Date(draft.startsLocal);
    const endsAt = new Date(draft.endsLocal);
    if (Number.isNaN(startsAt.getTime()) || Number.isNaN(endsAt.getTime()) || endsAt <= startsAt) {
      setNotice('End date must be after start date.');
      return;
    }
    const reserve = draft.customReserve.trim() === '' ? null : Number.parseInt(draft.customReserve.trim(), 10);
    if (reserve !== null && (!Number.isFinite(reserve) || reserve < 60)) {
      setNotice('Custom reserve must be at least 60 seconds (or blank for default).');
      return;
    }

    setBusy(true);
    setNotice(null);
    const body: AdminPulseSeasonCreate = {
      slug: draft.slug.trim(),
      name: draft.name.trim(),
      starts_at: startsAt.toISOString(),
      ends_at: endsAt.toISOString(),
      speed: draft.speed,
      card_set: draft.cardSet,
      rules: draft.rules,
      custom_reserve_seconds: reserve,
      seating_2v2: draft.seating2v2,
      rating_model: draft.ratingModel,
      slot_interval_minutes: draft.slotIntervalMinutes,
    };
    const res = await req.send<PulseSeasonInfo>(req.createPulseSeason(body));
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setCreating(false);
    setDraft(defaultSeasonDraft());
    setSlugEdited(false);
    setNotice(`Season "${res.data.name}" started! /pulse/ is now active.`);
    await reload();
  };

  const handleEndNow = async (slug: string, name: string, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: `End "${name}" now?`, text: 'No more slots open in it, and its standings are final.', action: 'End season', final: true },
      opener,
    );
    if (!sure) return;
    setBusy(true);
    setNotice(null);
    const res = await req.send<PulseSeasonInfo>(req.updatePulseSeason(slug, { ends_at: new Date().toISOString() }));
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setNotice(`Ended season "${name}".`);
    await reload();
  };

  const handleChangeInterval = async (slug: string, name: string, slotIntervalMinutes: number, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: `Open a slot every ${slotIntervalMinutes} min in "${name}"?`, text: 'Players see the new times on the lobby at once.', action: 'Change slots' },
      opener,
    );
    if (!sure) return;
    setBusy(true);
    setNotice(null);
    const res = await req.send<PulseSeasonInfo>(
      req.updatePulseSeason(slug, { slot_interval_minutes: slotIntervalMinutes }),
    );
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setNotice(`Updated "${name}" timeslots to every ${slotIntervalMinutes} min.`);
    await reload();
  };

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
    await reload();
  };

  const nowMs = Date.now();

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
      <AdminCard id="pulse-seasons-heading" title="TTA Pulse seasons">
        <p className="muted">
          Start, schedule or end TTA Pulse seasons and adjust their timeslot cadence. When a season covers the next
          scheduled slot, /pulse/ opens automatically.
        </p>

        <div className="format-bar">
          <div className="format-bar-actions">
            <button
              type="button"
              className="btn-antique"
              onClick={() => {
                if (!creating) {
                  setDraft(defaultSeasonDraft());
                  setSlugEdited(false);
                }
                setCreating((c) => !c);
              }}
              aria-expanded={creating}
            >
              {creating ? 'Cancel' : 'New season'}
            </button>
          </div>
        </div>

        {notice && (
          <p role="status" className="muted">
            {notice}
          </p>
        )}

        {creating && (
          <div className="admin-form-grid">
            <label>
              <span>Season name</span>
              <input
                type="text"
                className="input-antique"
                value={draft.name}
                onChange={(e) => {
                  const name = e.target.value;
                  setDraft((d) => ({ ...d, name, slug: slugEdited ? d.slug : slugifySeason(name) }));
                }}
              />
            </label>
            <label>
              <span>Slug</span>
              <input
                type="text"
                className="input-antique"
                value={draft.slug}
                onChange={(e) => {
                  setSlugEdited(true);
                  setDraft((d) => ({ ...d, slug: e.target.value }));
                }}
              />
            </label>
            <label>
              <span>Starts at ({zone})</span>
              <input
                type="datetime-local"
                className="input-antique"
                value={draft.startsLocal}
                onChange={(e) => setDraft((d) => ({ ...d, startsLocal: e.target.value }))}
              />
            </label>
            <label>
              <span>Ends at ({zone})</span>
              <input
                type="datetime-local"
                className="input-antique"
                value={draft.endsLocal}
                onChange={(e) => setDraft((d) => ({ ...d, endsLocal: e.target.value }))}
              />
            </label>
            <label>
              <span>Speed</span>
              <select
                className="input-antique"
                value={draft.speed}
                onChange={(e) => setDraft((d) => ({ ...d, speed: e.target.value as SeasonDraft['speed'] }))}
              >
                <option value="superBlitz">superBlitz</option>
                <option value="liveBlitz">liveBlitz</option>
                <option value="liveStandard">liveStandard</option>
                <option value="liveRelaxed">liveRelaxed</option>
              </select>
            </label>
            <label>
              <span>Card set</span>
              <select
                className="input-antique"
                value={draft.cardSet}
                onChange={(e) => setDraft((d) => ({ ...d, cardSet: e.target.value as SeasonDraft['cardSet'] }))}
              >
                <option value="mix">mix (Random Mix)</option>
                <option value="expansion">expansion</option>
                <option value="rebalanced">rebalanced</option>
                <option value="original">original</option>
              </select>
            </label>
            <label>
              <span>2v2 seat order</span>
              <select
                className="input-antique"
                value={draft.seating2v2}
                onChange={(e) => setDraft((d) => ({ ...d, seating2v2: e.target.value as SeasonDraft['seating2v2'] }))}
              >
                <option value="random">random</option>
                <option value="abab">abab</option>
                <option value="abba">abba</option>
              </select>
            </label>
            <label>
              <span>Rating model</span>
              <select
                className="input-antique"
                value={draft.ratingModel}
                onChange={(e) => setDraft((d) => ({ ...d, ratingModel: e.target.value as SeasonDraft['ratingModel'] }))}
              >
                <option value="glicko2">glicko2</option>
                <option value="elo">elo</option>
              </select>
            </label>
            <label>
              <span>Timeslots</span>
              <select
                className="input-antique"
                value={draft.slotIntervalMinutes}
                onChange={(e) => setDraft((d) => ({ ...d, slotIntervalMinutes: Number(e.target.value) }))}
              >
                {SLOT_INTERVAL_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </label>
            <label>
              <span>Custom reserve seconds (optional)</span>
              <input
                type="number"
                min={60}
                className="input-antique"
                placeholder="Default"
                value={draft.customReserve}
                onChange={(e) => setDraft((d) => ({ ...d, customReserve: e.target.value }))}
              />
            </label>
            <div className="format-bar-actions">
              <button type="button" className="btn-antique" disabled={busy} onClick={() => void handleCreateSeason()}>
                Start season
              </button>
            </div>
          </div>
        )}

        <Loading load={seasons} />
        {seasons.kind === 'ready' && seasons.data.length === 0 && (
          <p className="muted">No Pulse seasons yet. Click &ldquo;New season&rdquo; to launch one.</p>
        )}
        {seasons.kind === 'ready' && seasons.data.length > 0 && (
          <AdminTable caption="TTA Pulse seasons">
            <thead>
              <tr>
                <th>Season</th>
                <th>Status</th>
                <th>Window</th>
                <th>Timeslots</th>
                <th>Settings</th>
                <th>2v2 / Model</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {seasons.data.map((s) => {
                const st = seasonStatus(s, nowMs);
                return (
                  <tr key={s.slug}>
                    <th scope="row">
                      {s.name} <span className="muted">({s.slug})</span>
                    </th>
                    <td>
                      <span className="pill">{st}</span>
                    </td>
                    <td>
                      {formatDate(s.starts_at, zone)} – {formatDate(s.ends_at, zone)}
                    </td>
                    <td>
                      {st === 'ended' ? (
                        `Every ${s.slot_interval_minutes} min`
                      ) : (
                        <select
                          className="input-antique"
                          aria-label={`Timeslots for ${s.name}`}
                          value={s.slot_interval_minutes}
                          disabled={busy}
                          onChange={(e) => void handleChangeInterval(s.slug, s.name, Number(e.target.value), e.currentTarget)}
                        >
                          {SLOT_INTERVAL_OPTIONS.map((opt) => (
                            <option key={opt.value} value={opt.value}>
                              {opt.label}
                            </option>
                          ))}
                        </select>
                      )}
                    </td>
                    <td>
                      {s.speed} · {s.card_set} · {s.rules}
                      {s.custom_reserve_seconds != null && ` · ${s.custom_reserve_seconds}s`}
                    </td>
                    <td>
                      {s.seating_2v2} / {s.rating_model}
                    </td>
                    <td>
                      {st === 'active' && (
                        <button
                          type="button"
                          className="btn-quiet btn-compact"
                          disabled={busy}
                          onClick={(e) => void handleEndNow(s.slug, s.name, e.currentTarget)}
                        >
                          End now
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </AdminTable>
        )}
      </AdminCard>

      <AdminCard id="pulse-reports-heading" title="Open pact violation reports (2v2)">
        <p className="muted">
          Participants can flag a 2v2 Pulse match when an opponent accepts a forbidden pact. Upholding a report applies a
          forfeit ruling while keeping the raw CGE scores visible.
        </p>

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

      <AdminCard id="pulse-teams-moderation" title="2v2 Teams Moderation">
        <p className="muted">
          Reset inappropriate team names back to a fresh TTA-themed name and optionally lock custom renames.
        </p>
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
    </>
  );
}

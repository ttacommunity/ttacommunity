/** Admin's Pulse seasons: starting one, and ending a season or changing how often its slots open. */
import { useDialog } from '@ttac/shared/Dialog';
import { formatDate, viewerZone } from '@ttac/shared/time';
import { useCallback, useEffect, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import {
  defaultSeasonDraft,
  formatSealLeadDays,
  latestFutureSeasonEnd,
  MAX_SEAL_LEAD_DAYS,
  parseSealLeadDays,
  parseSeasonEndDate,
  sealLeadOptionsFor,
  seasonStatus,
  SLOT_INTERVAL_OPTIONS,
  slugifySeason,
  toDateTimeLocal,
  type AdminPulseSeasonCreate,
  type PulseSeasonInfo,
  type SeasonDraft,
} from '../lib/pulse-admin';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

/** PulseSeasonsCard lists the seasons and starts, ends or changes one. */
export default function PulseSeasonsCard() {
  const dialog = useDialog();
  const zone = viewerZone();
  const [seasons, setSeasons] = useState<Load<PulseSeasonInfo[]>>({ kind: 'loading' });
  const [creating, setCreating] = useState(false);
  const [draft, setDraft] = useState<SeasonDraft>(() => defaultSeasonDraft());
  const [slugEdited, setSlugEdited] = useState(false);
  const [editingEndSlug, setEditingEndSlug] = useState<string | null>(null);
  const [editingEndLocal, setEditingEndLocal] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const reload = useCallback(async () => {
    const res = loadOf(await req.send<{ seasons: PulseSeasonInfo[] }>(req.pulseSeasons));
    setSeasons(res.kind === 'ready' ? { kind: 'ready', data: res.data.seasons } : res);
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);

  const nowMs = Date.now();
  const loadedSeasons = seasons.kind === 'ready' ? seasons.data : [];
  const nextAfter = latestFutureSeasonEnd(loadedSeasons, new Date(nowMs));
  const setDraftStart = (start: Date) => {
    const end = new Date(start.getTime());
    end.setMonth(end.getMonth() + 3);
    setDraft((d) => ({ ...d, startsLocal: toDateTimeLocal(start), endsLocal: toDateTimeLocal(end) }));
  };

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
    const sealLeadDays = parseSealLeadDays(draft.sealLeadDays);
    if (sealLeadDays === null) {
      setNotice(`Final seal cutoff must be a whole number of days from 0 to ${MAX_SEAL_LEAD_DAYS}.`);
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
      slot_interval_minutes: draft.slotIntervalMinutes,
      seal_lead_days: sealLeadDays,
    };
    const res = await req.send<PulseSeasonInfo>(req.createPulseSeason(body));
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setCreating(false);
    setDraft(defaultSeasonDraft(new Date(), loadedSeasons));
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

  const handleSaveEndDate = async (slug: string, name: string, startsAt: string, opener: HTMLElement) => {
    const endsAt = parseSeasonEndDate(editingEndLocal, startsAt);
    if (endsAt === null) {
      setNotice('End date must be valid and after the season start date.');
      return;
    }
    const sure = await dialog.confirm(
      {
        heading: `Change end date for "${name}"?`,
        text: `The season will end at ${formatDate(endsAt, zone)}. Calibration seals automatically according to its cutoff setting.`,
        action: 'Save end date',
      },
      opener,
    );
    if (!sure) return;
    setBusy(true);
    setNotice(null);
    const res = await req.send<PulseSeasonInfo>(req.updatePulseSeason(slug, { ends_at: endsAt }));
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setEditingEndSlug(null);
    setNotice(`Updated "${name}" end date to ${formatDate(res.data.ends_at, zone)}.`);
    await reload();
  };

  const handleChangeSealLead = async (slug: string, name: string, sealLeadDays: number, opener: HTMLElement) => {
    const label = formatSealLeadDays(sealLeadDays);
    const sure = await dialog.confirm(
      {
        heading: `Change final cutoff for "${name}" to ${label}?`,
        text:
          sealLeadDays === 0
            ? 'Calibration seals when the season ends.'
            : `Calibration seals ${label} before the season ends. Everyone can still play.`,
        action: 'Change cutoff',
      },
      opener,
    );
    if (!sure) return;
    setBusy(true);
    setNotice(null);
    const res = await req.send<PulseSeasonInfo>(
      req.updatePulseSeason(slug, { seal_lead_days: sealLeadDays }),
    );
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setNotice(`Updated "${name}" final cutoff to ${label}.`);
    await reload();
  };

  return (
    <>
      {dialog.element}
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
                  setDraft(defaultSeasonDraft(new Date(), loadedSeasons));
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
              <span>Final seal cutoff (days)</span>
              <input
                type="number"
                min={0}
                max={MAX_SEAL_LEAD_DAYS}
                className="input-antique"
                value={draft.sealLeadDays}
                onChange={(e) => setDraft((d) => ({ ...d, sealLeadDays: e.target.value }))}
              />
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
              {nextAfter && (
                <>
                  <button
                    type="button"
                    className="btn-quiet btn-compact"
                    disabled={busy}
                    onClick={() => setDraftStart(nextAfter.endsAt)}
                  >
                    Start right after {nextAfter.name}
                  </button>
                  <button
                    type="button"
                    className="btn-quiet btn-compact"
                    disabled={busy}
                    onClick={() => setDraftStart(new Date())}
                  >
                    Start now
                  </button>
                </>
              )}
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
                <th>Final cutoff</th>
                <th>Settings</th>
                <th>2v2</th>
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
                      {st !== 'ended' && editingEndSlug === s.slug ? (
                        <div className="format-bar-actions">
                          <input
                            type="datetime-local"
                            className="input-antique"
                            aria-label={`End date for ${s.name} (${zone})`}
                            value={editingEndLocal}
                            disabled={busy}
                            onChange={(e) => setEditingEndLocal(e.target.value)}
                          />
                          <button
                            type="button"
                            className="btn-antique btn-compact"
                            disabled={busy}
                            onClick={(e) => void handleSaveEndDate(s.slug, s.name, s.starts_at, e.currentTarget)}
                          >
                            Save
                          </button>
                          <button
                            type="button"
                            className="btn-quiet btn-compact"
                            disabled={busy}
                            onClick={() => setEditingEndSlug(null)}
                          >
                            Cancel
                          </button>
                        </div>
                      ) : (
                        <>
                          {formatDate(s.starts_at, zone)} – {formatDate(s.ends_at, zone)}
                          {st !== 'ended' && (
                            <>
                              {' '}
                              <button
                                type="button"
                                className="btn-quiet btn-compact"
                                disabled={busy}
                                onClick={() => {
                                  setEditingEndSlug(s.slug);
                                  setEditingEndLocal(toDateTimeLocal(new Date(s.ends_at)));
                                }}
                              >
                                Edit end
                              </button>
                            </>
                          )}
                        </>
                      )}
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
                      {st === 'ended' ? (
                        formatSealLeadDays(s.seal_lead_days)
                      ) : (
                        <select
                          className="input-antique"
                          aria-label={`Final cutoff for ${s.name}`}
                          value={s.seal_lead_days}
                          disabled={busy}
                          onChange={(e) => void handleChangeSealLead(s.slug, s.name, Number(e.target.value), e.currentTarget)}
                        >
                          {sealLeadOptionsFor(s.seal_lead_days).map((opt) => (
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
                      {s.seating_2v2}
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
    </>
  );
}

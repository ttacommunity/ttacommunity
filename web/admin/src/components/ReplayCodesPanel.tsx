/** Admin panel to filter played games with replay codes and download replay_codes.txt for tta-replay-capture. */
import { useEffect, useMemo, useState } from 'react';
import type { components } from '@ttac/shared/api';
import { count } from '@ttac/shared/numbers';
import { formatDay } from '@ttac/shared/time';
import { adminDownload } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import {
  DEFAULT_REPLAY_CODES_FILTER,
  hasActiveReplayFilters,
  replayCodesQuery,
  type ReplayCodesFilter,
} from '../lib/replay-codes';
import { playerChoices } from '../lib/person-form';
import { LoadNotice } from './Notice';
import PeoplePick from './PeoplePick';
import SaveBar from './SaveBar';
import { useSave } from './useSave';
import './ReplayCodesPanel.css';

type ReplayCodesResponse = components['schemas']['AdminReplayCodesResponse'];

const LIMIT_OPTIONS = [
  { value: '', label: 'All matching' },
  { value: '100', label: '100' },
  { value: '250', label: '250' },
  { value: '500', label: '500' },
  { value: '1000', label: '1,000' },
  { value: '2000', label: '2,000' },
];

export default function ReplayCodesPanel() {
  const [filter, setFilter] = useState<ReplayCodesFilter>(DEFAULT_REPLAY_CODES_FILTER);
  const [playerInput, setPlayerInput] = useState('');
  const [data, setData] = useState<ReplayCodesResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const saving = useSave();

  useEffect(() => {
    const timer = setTimeout(() => {
      setFilter((prev) => (prev.player === playerInput ? prev : { ...prev, player: playerInput }));
    }, 250);
    return () => clearTimeout(timer);
  }, [playerInput]);

  const query = useMemo(() => replayCodesQuery(filter), [filter]);
  const dirty = hasActiveReplayFilters(filter) || playerInput.trim() !== '';

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void req.send<ReplayCodesResponse>(req.replayCodes(query)).then((res) => {
      if (cancelled) return;
      if (!res.ok) {
        setError(res.message);
        setLoading(false);
        return;
      }
      setData(res.data);
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, [query]);

  const update = <K extends keyof ReplayCodesFilter>(key: K, value: ReplayCodesFilter[K]) => {
    setFilter((prev) => ({ ...prev, [key]: value }));
  };

  const reset = () => {
    setPlayerInput('');
    setFilter(DEFAULT_REPLAY_CODES_FILTER);
  };

  const download = async () => {
    if (!data || data.returned_count === 0) return;
    const done = `Downloaded ${count(data.returned_count)} replay codes to replay_codes.txt.`;
    const res = await saving.run(() => adminDownload(req.replayCodesTextPath(query)), {
      done,
      working: 'Preparing replay_codes.txt…',
    });
    if (!res?.ok) return;
    const url = URL.createObjectURL(res.data);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'replay_codes.txt';
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="rc-wrap">
      <div className="rc-head">
        <h3 className="rc-title">Replay codes</h3>
        <p className="muted rc-desc">
          Filter played tournament games and finished TTA Pulse matches that carry a CGE replay share code and download
          a <code>replay_codes.txt</code> file ready for <code>tta-replay-capture</code>. Import the parsed JSON under{' '}
          <a href="#card-import">Import cards</a>.
        </p>
      </div>

      <div className="rc-filters">
        <label className="rc-field">
          <span>Card logs</span>
          <select
            className="input-antique"
            value={filter.cardsLogged}
            onChange={(e) => update('cardsLogged', e.target.value as ReplayCodesFilter['cardsLogged'])}
          >
            <option value="unlogged">Unlogged only</option>
            <option value="all">All coded games</option>
            <option value="logged">Already logged</option>
          </select>
        </label>

        <label className="rc-field">
          <span>Format</span>
          <select
            className="input-antique"
            value={filter.format}
            onChange={(e) => update('format', e.target.value as ReplayCodesFilter['format'])}
          >
            <option value="">All formats</option>
            <option value="2p">2P</option>
            <option value="3p">3P</option>
            <option value="4p">4P (all)</option>
            <option value="4p_ffa">4P FFA</option>
            <option value="2v2">2v2</option>
          </select>
        </label>

        <label className="rc-field">
          <span>Time setting</span>
          <select
            className="input-antique"
            value={filter.time}
            onChange={(e) => update('time', e.target.value as ReplayCodesFilter['time'])}
          >
            <option value="all">All time settings</option>
            <option value="superblitz">Super Blitz</option>
            <option value="rest">Other (Non-Blitz)</option>
          </select>
        </label>

        <label className="rc-field">
          <span>Competition</span>
          <select
            className="input-antique"
            value={filter.series}
            onChange={(e) => update('series', e.target.value)}
          >
            <option value="">All competitions</option>
            {data?.available_series.map((s) => (
              <option key={s.slug} value={s.slug}>
                {s.name} ({count(s.games)})
              </option>
            ))}
          </select>
        </label>

        <label className="rc-field">
          <span>Year</span>
          <select
            className="input-antique"
            value={filter.year}
            onChange={(e) => update('year', e.target.value)}
          >
            <option value="">All years</option>
            {data?.available_years.map((y) => (
              <option key={y} value={String(y)}>
                {y}
              </option>
            ))}
          </select>
        </label>

        <label className="rc-field">
          <span>From date</span>
          <input
            type="date"
            className="input-antique"
            value={filter.from}
            onChange={(e) => update('from', e.target.value)}
          />
        </label>

        <label className="rc-field">
          <span>To date</span>
          <input
            type="date"
            className="input-antique"
            value={filter.to}
            onChange={(e) => update('to', e.target.value)}
          />
        </label>

        <label className="rc-field">
          <span>Rated</span>
          <select
            className="input-antique"
            value={filter.rated}
            onChange={(e) => update('rated', e.target.value as ReplayCodesFilter['rated'])}
          >
            <option value="">All</option>
            <option value="rated">Rated only</option>
            <option value="unrated">Unrated only</option>
          </select>
        </label>

        <label className="rc-field">
          <span>Skill tier</span>
          <select
            className="input-antique"
            value={filter.tier}
            onChange={(e) => update('tier', e.target.value as ReplayCodesFilter['tier'])}
          >
            <option value="">All tiers</option>
            {data?.available_tiers.map((t) => (
              <option key={t.id} value={t.id}>
                {t.label}
              </option>
            ))}
          </select>
        </label>

        <PeoplePick
          label="Player"
          value={playerInput}
          onChange={setPlayerInput}
          choices={playerChoices}
          placeholder="Search a TTA username"
        />

        <label className="rc-field">
          <span>Order</span>
          <select
            className="input-antique"
            value={filter.order}
            onChange={(e) => update('order', e.target.value as ReplayCodesFilter['order'])}
          >
            <option value="newest">Newest first</option>
            <option value="oldest">Oldest first</option>
          </select>
        </label>

        <label className="rc-field">
          <span>Max codes</span>
          <select
            className="input-antique"
            value={filter.limit}
            onChange={(e) => update('limit', e.target.value)}
          >
            {LIMIT_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      {error && <LoadNotice message={error} />}

      <div className="rc-summary">
        {loading && !data && <span className="muted">Loading…</span>}
        {data !== null && (
          <>
            <span className="tag">
              {loading ? 'Updating…' : `${count(data.returned_count)} codes ready`}
            </span>
            {data.total_matching > data.returned_count && (
              <span className="tag">of {count(data.total_matching)} matching</span>
            )}
          </>
        )}
      </div>

      <SaveBar save={saving}>
        <button
          type="button"
          className="btn-antique"
          disabled={loading || !data || data.returned_count === 0}
          onClick={() => void download()}
        >
          Download replay_codes.txt
        </button>
        <button type="button" className="btn-quiet" disabled={!dirty} onClick={reset}>
          Reset filters
        </button>
      </SaveBar>

      {data !== null && data.sample.length > 0 && (
        <div className="rc-table-wrap">
          <table className="leaderboard-table">
            <caption className="rc-caption">
              Preview of the first {count(data.sample.length)} matching games
            </caption>
            <thead>
              <tr>
                <th>Code</th>
                <th>Date</th>
                <th>Game</th>
                <th>Players</th>
                <th>Rated</th>
                <th>Cards</th>
              </tr>
            </thead>
            <tbody>
              {data.sample.map((row) => (
                <tr key={row.share_code}>
                  <td>
                    <code>{row.share_code}</code>
                  </td>
                  <td>{formatDay(row.date)}</td>
                  <td>
                    {row.game_name}
                    {row.series_name ? <span className="muted"> · {row.series_name}</span> : null}
                  </td>
                  <td>{row.player_count}P</td>
                  <td>{row.rated ? 'Yes' : 'No'}</td>
                  <td>{row.cards_logged ? 'Logged' : 'Unlogged'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {data !== null && !loading && data.sample.length === 0 && (
        <p className="muted">No played games with replay codes match these filters.</p>
      )}
    </div>
  );
}

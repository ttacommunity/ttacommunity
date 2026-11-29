/** Interactive Win Chance calculator: pick 2–4 players, toggle seat order and recent-form weighting, and view finishing-place odds with ±1 SD uncertainty bands. */
import { useEffect, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import Segmented from '@ttac/shared/Segmented';
import type { Load } from '@ttac/shared/load';
import { currentRun } from '@ttac/shared/ratings';
import {
  addPlayer,
  formatBand,
  formatChance,
  movePlayer,
  parsePlayersParam,
  parseRecentFormParam,
  placeLabel,
  playerNote,
  winChanceApiUrl,
  winChanceHref,
  type WinChanceResponse,
} from '../lib/winchance';
import Panel from './Panel';
import { Flag } from './PlayerMarks';
import PlayerSearch from './PlayerSearch';
import usePlayerSearch from './usePlayerSearch';
import './WinChancePage.css';

type SeatMode = 'unknown' | 'ordered';

const SEAT_OPTIONS: { value: SeatMode; label: string }[] = [
  { value: 'unknown', label: 'Seats unknown' },
  { value: 'ordered', label: 'Seats in order' },
];

export default function WinChancePage({ apiUrl }: { apiUrl: string }) {
  const [players, setPlayers] = useState<string[]>(() => parsePlayersParam(window.location.search));
  const [recentForm, setRecentForm] = useState<boolean>(() => parseRecentFormParam(window.location.search));
  const [seatMode, setSeatMode] = useState<SeatMode>('unknown');
  const [searchOpen, setSearchOpen] = useState(false);
  const [result, setResult] = useState<Load<WinChanceResponse> | null>(null);
  const knownPlayers = usePlayerSearch(apiUrl, searchOpen || players.length > 0);

  useEffect(() => {
    const nextUrl = winChanceHref(players, recentForm);
    if (window.location.pathname + window.location.search !== nextUrl) {
      window.history.replaceState(null, '', nextUrl);
    }
  }, [players, recentForm]);

  useEffect(() => {
    if (players.length < 2) {
      setResult(null);
      return;
    }
    let cancelled = false;
    setResult({ kind: 'loading' });
    currentRun(apiUrl)
      .then((run) => fetch(winChanceApiUrl(apiUrl, run.run_id, players, recentForm)))
      .then(async (r) => {
        if (!r.ok) {
          let msg = `Could not calculate odds (${r.status})`;
          try {
            const body = (await r.json()) as { error?: string };
            if (body.error) msg = body.error;
          } catch {
            // keep default error message
          }
          throw new Error(msg);
        }
        return (await r.json()) as WinChanceResponse;
      })
      .then((data) => {
        if (!cancelled) setResult({ kind: 'ready', data });
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setResult({ kind: 'error', message: err instanceof Error ? err.message : 'Could not calculate odds' });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, players, recentForm]);

  const handleAdd = (term: string) => {
    setPlayers((prev) => addPlayer(prev, term));
  };

  const handleRemove = (index: number) => {
    setPlayers((prev) => prev.filter((_, i) => i !== index));
  };

  const handleMove = (from: number, to: number) => {
    setPlayers((prev) => movePlayer(prev, from, to));
  };

  return (
    <div className="winchance-page">
      <PageHeader
        title="Win Chance"
        subtitle="Predicted finishing-place odds for a 2- to 4-player table, from the Glicko-D ratings."
      />

      <Panel
        title="Table setup"
        subtitle="Pick 2 to 4 players. Reorder seats below to check turn-order advantage."
        size="reading"
      >
        <div className="winchance-picker">
          <div className="winchance-search-row">
            <PlayerSearch
              players={knownPlayers}
              value=""
              clearOnSearch
              onFocus={() => setSearchOpen(true)}
              onSearch={handleAdd}
            />
            {players.length > 0 && (
              <button type="button" className="btn-antique winchance-clear" onClick={() => setPlayers([])}>
                Clear
              </button>
            )}
          </div>

          {players.length > 0 && (
            <ol className="winchance-seats" aria-label="Selected players">
              {players.map((name, i) => (
                <li key={name} className="winchance-seat-chip">
                  <span className="winchance-seat-num">Seat {i + 1}</span>
                  <span className="winchance-seat-name">{name}</span>
                  <span className="winchance-seat-actions">
                    <button
                      type="button"
                      className="winchance-chip-btn"
                      disabled={i === 0}
                      onClick={() => handleMove(i, i - 1)}
                      aria-label={`Move ${name} up`}
                      title="Move earlier in turn order"
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      className="winchance-chip-btn"
                      disabled={i === players.length - 1}
                      onClick={() => handleMove(i, i + 1)}
                      aria-label={`Move ${name} down`}
                      title="Move later in turn order"
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      className="winchance-chip-btn"
                      onClick={() => handleRemove(i)}
                      aria-label={`Remove ${name}`}
                      title="Remove player"
                    >
                      ×
                    </button>
                  </span>
                </li>
              ))}
            </ol>
          )}

          <div className="winchance-controls">
            <Segmented
              label="Seating mode"
              options={SEAT_OPTIONS}
              value={seatMode}
              onChange={setSeatMode}
            />
            <label
              className="winchance-toggle"
              title="Uses the Season Reset ratings model to put more weight on recent performance."
            >
              <input
                type="checkbox"
                checked={recentForm}
                onChange={(e) => setRecentForm(e.target.checked)}
              />
              <span>Weight recent form</span>
            </label>
          </div>
        </div>
      </Panel>

      {players.length < 2 && (
        <Panel label="Instructions" size="reading">
          <p className="winchance-empty">
            {players.length === 0
              ? 'Search and add at least 2 players above to see their predicted finishing odds.'
              : `Added ${players[0]}. Add 1 to 3 more players to calculate table odds.`}
          </p>
        </Panel>
      )}

      {result?.kind === 'loading' && (
        <Panel label="Loading odds">
          <p className="winchance-empty">Calculating odds…</p>
        </Panel>
      )}

      {result?.kind === 'error' && (
        <Panel label="Calculation error" size="reading">
          <p className="winchance-error">{result.message}</p>
        </Panel>
      )}

      {result?.kind === 'ready' && (
        <Panel
          title={`${result.data.format}-player predicted odds`}
          subtitle={
            seatMode === 'ordered'
              ? 'Includes empirical turn-order advantage for Seats 1–' + result.data.format + '.'
              : 'Averaged equally across all possible seat orders.'
          }
          aside={
            <span className="winchance-model-tag">
              {result.data.model === 'glicko2_daneo_softer' ? 'Season Reset' : 'Glicko-D'}
            </span>
          }
        >
          <div className="table-responsive">
            <table className="leaderboard-table winchance-table">
              <caption>
                Predicted finishing-place probabilities and ±1 SD uncertainty bands
              </caption>
              <thead>
                <tr>
                  {seatMode === 'ordered' && <th scope="col">Seat</th>}
                  <th scope="col">Player</th>
                  <th scope="col" className="num">Rating ± RD</th>
                  {Array.from({ length: result.data.format }, (_, idx) => (
                    <th key={idx} scope="col" className="num">
                      {placeLabel(idx + 1)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {result.data.players.map((p, i) => {
                  const places = seatMode === 'ordered' ? p.seats_ordered : p.seats_unknown;
                  const note = playerNote(p, result.data.format);
                  return (
                    <tr key={p.name}>
                      {seatMode === 'ordered' && <td className="winchance-seat-col">Seat {i + 1}</td>}
                      <td>
                        <div className="winchance-player-cell">
                          <span className="winchance-player-main">
                            <Flag country={p.country ?? null} />
                            <a href={`/ratings/player/?name=${encodeURIComponent(p.name)}`} className="player-link">
                              {p.name}
                            </a>
                          </span>
                          {note !== null && <span className="winchance-note-pill">{note}</span>}
                        </div>
                      </td>
                      <td className="num winchance-rating-col">
                        {Math.round(p.rating)} <span className="winchance-rd">± {Math.round(p.rd)}</span>
                      </td>
                      {places.map((pl) => {
                        const band = formatBand(pl.chance, pl.sd);
                        return (
                          <td key={pl.place} className="num winchance-prob-cell">
                            <span className="winchance-prob-main">{formatChance(pl.chance)}</span>
                            {band !== null && (
                              <span
                                className="winchance-prob-band"
                                title={`±1 SD uncertainty band from players' RDs (±${(pl.sd * 100).toFixed(1)}%)`}
                              >
                                {band}
                              </span>
                            )}
                          </td>
                        );
                      })}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          <p className="winchance-footnote">
            Main percentages are expected finishing probabilities with each player’s rating uncertainty (RD) folded in.
            The smaller range below each number shows the ±1 SD band from rating uncertainty.
            {seatMode === 'ordered' && result.data.seat_offsets.length === result.data.format && (
              <>
                {' '}
                Empirical seat offsets applied:{' '}
                {result.data.seat_offsets
                  .map((o, idx) => `Seat ${idx + 1} ${o >= 0 ? '+' : ''}${o.toFixed(1)}`)
                  .join(', ')}{' '}
                rating pts.
              </>
            )}
          </p>
        </Panel>
      )}
    </div>
  );
}

/** Interactive Win Chance calculator: pick 2–4 players, toggle seat order and recent-form weighting, and view finishing-place odds with ±1 SD uncertainty bands. */
import { useEffect, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import Segmented from '@ttac/shared/Segmented';
import { settled, shownLoad, type Load } from '@ttac/shared/load';
import { currentRun, winChance, type WinChance } from '@ttac/shared/ratings';
import { rating, rd } from '../lib/leaderboard-display';
import {
  addPlayer,
  formNote,
  formatBand,
  formatChance,
  movePlayer,
  parseH2HParam,
  parsePlayersParam,
  parseRecentFormParam,
  parseSeatedParam,
  placeLabel,
  playerNote,
  predictedRows,
  winChanceHref,
} from '../lib/winchance';
import HelpButton from './HelpButton';
import Message from './Message';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import { Flag } from './PlayerMarks';
import PlayerSearch from './PlayerSearch';
import ScrollTable from './ScrollTable';
import SeatOrder from './SeatOrder';
import usePlayerSearch from './usePlayerSearch';
import ViewBar from './ViewBar';
import Waiting from './Waiting';
import './WinChancePage.css';

type SeatMode = 'unknown' | 'ordered';

const SEAT_OPTIONS: { value: SeatMode; label: string }[] = [
  { value: 'unknown', label: 'Seats unknown' },
  { value: 'ordered', label: 'Seats in order' },
];

export default function WinChancePage({ apiUrl }: { apiUrl: string }) {
  const [players, setPlayers] = useState<string[]>(() => parsePlayersParam(window.location.search));
  const [recentForm, setRecentForm] = useState<boolean>(() => parseRecentFormParam(window.location.search));
  const [h2h, setH2h] = useState<boolean>(() => parseH2HParam(window.location.search));
  const [seatMode, setSeatMode] = useState<SeatMode>(() => (parseSeatedParam(window.location.search) ? 'ordered' : 'unknown'));
  const [searchOpen, setSearchOpen] = useState(false);
  const [result, setResult] = useState<Load<WinChance> | null>(null);
  const knownPlayers = usePlayerSearch(apiUrl, searchOpen || players.length > 0);

  useEffect(() => {
    const nextUrl = winChanceHref(players, recentForm, seatMode === 'ordered', h2h);
    if (window.location.pathname + window.location.search !== nextUrl) {
      window.history.replaceState(null, '', nextUrl);
    }
  }, [players, recentForm, seatMode, h2h]);

  useEffect(() => {
    if (players.length < 2) {
      setResult(null);
      return;
    }
    let cancelled = false;
    setResult((last) => shownLoad(last, { kind: 'loading' }));
    void settled(currentRun(apiUrl).then((run) => winChance(apiUrl, run.run_id, players, 'glicko2_daneo', fetch, h2h, recentForm))).then((load) => {
      if (!cancelled) setResult(load);
    });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, players, recentForm, h2h]);

  const move = (from: number, to: number) => setPlayers((prev) => movePlayer(prev, from, to));

  return (
    <div className="winchance-page">
      <PageHeader
        title="Win Chance"
        subtitle="Predicted finishing-place odds for a 2- to 4-player table, from the Glicko-D ratings."
      />

      <ViewBar
        actions={
          <>
            <button type="button" className="btn-antique" aria-pressed={recentForm} onClick={() => setRecentForm(!recentForm)}>
              Weight recent form
            </button>
            <HelpButton label="What weighting recent form does" title="Weight recent form" id="recent-form-help">
              <p>
                On by default. Adds each player&apos;s recent 60-day form — how well they have performed in recent rated
                games compared with what their monthly Glicko-D ratings expected, weighted with a 60-day half-life and
                shrunk so a handful of games does not over-swing the odds.
              </p>
              <p>
                Turn it off to predict purely from the monthly Glicko-D ratings.
              </p>
            </HelpButton>
            <button type="button" className="btn-antique" aria-pressed={h2h} onClick={() => setH2h(!h2h)}>
              Include head-to-head
            </button>
            <HelpButton label="What including head-to-head does" title="Include head-to-head" id="h2h-help">
              <p>
                Adjusts each player&apos;s strength using their past pairwise head-to-head record against the others at the
                table relative to what Glicko-D expected.
              </p>
              <p>
                Residuals are shrunk toward Glicko-D with a 20-game prior and capped at ±100 rating points per pair, so a
                handful of games will not override the ratings while long-term matchup patterns still show.
              </p>
            </HelpButton>
            {players.length > 0 && (
              <button type="button" className="btn-quiet btn-compact" onClick={() => setPlayers([])}>
                Clear
              </button>
            )}
          </>
        }
        chosen={
          players.length === 0 ? undefined : (
            <SeatOrder players={players} onMove={move} onRemove={(index) => setPlayers((prev) => prev.filter((_, i) => i !== index))} />
          )
        }
      >
        <PlayerSearch
          players={knownPlayers}
          value=""
          clearOnSearch
          onFocus={() => setSearchOpen(true)}
          onSearch={(term) => setPlayers((prev) => addPlayer(prev, term))}
        />
        <Segmented label="Seating" options={SEAT_OPTIONS} value={seatMode} onChange={setSeatMode} />
      </ViewBar>

      {players.length < 2 && (
        <Message>
          {players.length === 0
            ? 'Search and add 2 to 4 players to see their predicted finishing odds.'
            : `Added ${players[0]}. Add 1 to 3 more players to calculate table odds.`}
        </Message>
      )}

      {result !== null && <Waiting load={result} what="the odds" />}

      {result?.kind === 'ready' && (
        <Panel
          title={`${result.data.format}-player predicted odds`}
          subtitle={`${
            seatMode === 'ordered' ? "In the turn order set above, with each seat's advantage" : 'Averaged equally across all possible seat orders'
          }. Players in their most likely finishing order, which happens exactly ${formatChance(
            (seatMode === 'ordered' ? result.data.most_likely_order.seats_ordered : result.data.most_likely_order.seats_unknown).chance,
          )} of the time.`}
          aside={<span className="tag">{result.data.model === 'glicko2_daneo_softer' ? 'Season Reset' : 'Glicko-D'}</span>}
        >
          <ScrollTable label="Predicted odds">
            <table className="leaderboard-table">
              <caption>Predicted finishing-place probabilities and ±1 SD uncertainty bands</caption>
              <thead>
                <tr>
                  <th scope="col">Predicted</th>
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
                {predictedRows(result.data, seatMode).map(({ player: p, seat }, k) => {
                  const places = seatMode === 'ordered' ? p.seats_ordered : p.seats_unknown;
                  const note = playerNote(p, result.data.format);
                  const form = formNote(result.data, seat - 1);
                  return (
                    <tr key={p.name}>
                      <td>{placeLabel(k + 1)}</td>
                      {seatMode === 'ordered' && <td>{seat}</td>}
                      <td>
                        <Flag country={p.country ?? null} /> <PlayerLink name={p.name} /> {note !== null && <span className="tag">{note}</span>}
                      </td>
                      <td className="num">
                        <span className="rating-primary">{rating(p.rating)}</span> <span className="rating-rd">{rd(p.rd)}</span>
                        {form !== null && (
                          <span className="winchance-band muted" title="Recent form, in rating points">
                            {form}
                          </span>
                        )}
                      </td>
                      {places.map((pl) => {
                        const band = formatBand(pl.chance, pl.sd);
                        return (
                          <td key={pl.place} className="num">
                            {formatChance(pl.chance)}
                            {band !== null && (
                              <span className="winchance-band muted" title={`±1 SD uncertainty band from players' RDs (±${(pl.sd * 100).toFixed(1)}%)`}>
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
          </ScrollTable>

          <p className="muted">
            Main percentages are expected finishing probabilities with each player’s rating uncertainty (RD) folded in.
            The smaller range below each number shows the ±1 SD band from rating uncertainty.
            {seatMode === 'ordered' && result.data.seat_offsets.length === result.data.format && (
              <>
                {' '}
                Seat offsets applied:{' '}
                {result.data.seat_offsets.map((o, idx) => `Seat ${idx + 1} ${o >= 0 ? '+' : ''}${o.toFixed(1)}`).join(', ')} rating
                points.
              </>
            )}
            {result.data.players.some((_, idx) => formNote(result.data, idx) !== null) && (
              <> The smaller figure under a rating is the player&apos;s recent form, in rating points.</>
            )}
            {result.data.h2h && result.data.h2h_offsets.some((o) => o !== 0) && (
              <>
                {' '}
                Head-to-head adjustments:{' '}
                {result.data.players
                  .map((p, idx) => {
                    const o = result.data.h2h_offsets[idx] ?? 0;
                    return `${p.name} ${o >= 0 ? '+' : ''}${o.toFixed(1)}`;
                  })
                  .join(', ')}{' '}
                rating points.
              </>
            )}
          </p>
        </Panel>
      )}

      {result?.kind === 'ready' && (
        <Panel
          title="Actual shared games"
          subtitle={
            result.data.history.format_games === 0
              ? result.data.history.total_games > 0
                ? `No rated ${result.data.format}-player games with only these players, though all met in ${result.data.history.total_games} larger-table rated game${result.data.history.total_games === 1 ? '' : 's'}.`
                : 'No rated games on record where all selected players met together.'
              : `${result.data.history.format_games} rated ${result.data.format}-player game${result.data.history.format_games === 1 ? '' : 's'} with all selected players${
                  result.data.history.total_games > result.data.history.format_games
                    ? ` (+ ${result.data.history.total_games - result.data.history.format_games} in larger tables)`
                    : ''
                }.`
          }
          aside={<span className="tag">{result.data.history.format_games} games</span>}
        >
          {result.data.history.format_games > 0 && (
            <ScrollTable label="Actual shared games">
              <table className="leaderboard-table">
                <caption>Actual finishing places across played {result.data.format}-player games with all selected players</caption>
                <thead>
                  <tr>
                    <th scope="col">Player</th>
                    <th scope="col" className="num">Games</th>
                    {Array.from({ length: result.data.format }, (_, idx) => (
                      <th key={idx} scope="col" className="num">
                        {placeLabel(idx + 1)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {result.data.history.players.map((hp) => {
                    const meta = result.data.players.find((p) => p.name === hp.name);
                    return (
                      <tr key={hp.name}>
                        <td>
                          <Flag country={meta?.country ?? null} /> <PlayerLink name={hp.name} />
                        </td>
                        <td className="num">{hp.games}</td>
                        {hp.places.map((count, idx) => (
                          <td key={idx} className="num">
                            {count}
                            {hp.games > 0 && (
                              <span className="winchance-band muted">{formatChance(count / hp.games)}</span>
                            )}
                          </td>
                        ))}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </ScrollTable>
          )}
        </Panel>
      )}
    </div>
  );
}

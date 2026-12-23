/** Interactive Win Chance calculator: pick 2–4 players, toggle seat order and recent-form weighting, and view finishing-place odds with ±1 SD uncertainty bands. */
import { tr } from '@ttac/shared/i18n';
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
import { counted } from '@ttac/shared/numbers';
import './WinChancePage.css';

type SeatMode = 'unknown' | 'ordered';

const SEAT_OPTIONS: { value: SeatMode; label: string }[] = [
  { value: 'unknown', label: tr('Seats unknown') },
  { value: 'ordered', label: tr('Seats in order') },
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
        title={tr('Win Chance')}
        subtitle={tr('Predicted finishing-place odds for a 2- to 4-player table, from the Glicko-D ratings.')}
      />

      <ViewBar
        actions={
          <>
            <button type="button" className="btn-antique" aria-pressed={recentForm} onClick={() => setRecentForm(!recentForm)}>
              {tr('Weight recent form')}
            </button>
            <HelpButton label={tr('What weighting recent form does')} title={tr('Weight recent form')} id="recent-form-help">
              <p>
                {tr("On by default. Adds each player's recent 60-day form — how well they have performed in recent rated games compared with what their monthly Glicko-D ratings expected, weighted with a 60-day half-life and shrunk so a handful of games does not over-swing the odds.")}
              </p>
              <p>
                {tr('Turn it off to predict purely from the monthly Glicko-D ratings.')}
              </p>
            </HelpButton>
            <button type="button" className="btn-antique" aria-pressed={h2h} onClick={() => setH2h(!h2h)}>
              {tr('Include head-to-head')}
            </button>
            <HelpButton label={tr('What including head-to-head does')} title={tr('Include head-to-head')} id="h2h-help">
              <p>
                {tr("Adjusts each player's strength using their past pairwise head-to-head record against the others at the table relative to what Glicko-D expected.")}
              </p>
              <p>
                {tr('Residuals are shrunk toward Glicko-D with a 20-game prior and capped at ±100 rating points per pair, so a handful of games will not override the ratings while long-term matchup patterns still show.')}
              </p>
            </HelpButton>
            {players.length > 0 && (
              <button type="button" className="btn-quiet btn-compact" onClick={() => setPlayers([])}>
                {tr('Clear')}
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
        <Segmented label={tr('Seating')} options={SEAT_OPTIONS} value={seatMode} onChange={setSeatMode} />
      </ViewBar>

      {players.length < 2 && (
        <Message>
          {players.length === 0
            ? tr('Search and add 2 to 4 players to see their predicted finishing odds.')
            : tr('Added {players}. Add 1 to 3 more players to calculate table odds.', { players: players[0] })}
        </Message>
      )}

      {result !== null && <Waiting load={result} what="the odds" />}

      {result?.kind === 'ready' && (
        <Panel
          title={tr('{count}-player predicted odds', { count: result.data.format })}
          subtitle={tr('{players}. Players in their most likely finishing order, which happens exactly {chance} of the time.', { players: seatMode === 'ordered' ? tr("In the turn order set above, with each seat's advantage") : tr('Averaged equally across all possible seat orders'), chance: formatChance(
            (seatMode === 'ordered' ? result.data.most_likely_order.seats_ordered : result.data.most_likely_order.seats_unknown).chance,
          ) })}
          aside={<span className="tag">{result.data.model === 'glicko2_daneo_softer' ? tr('Season Reset') : 'Glicko-D'}</span>}
        >
          <ScrollTable label={tr('Predicted odds')}>
            <table className="leaderboard-table">
              <caption>{tr('Predicted finishing-place probabilities and ±1 SD uncertainty bands')}</caption>
              <thead>
                <tr>
                  <th scope="col">{tr('Predicted')}</th>
                  {seatMode === 'ordered' && <th scope="col">{tr('Seat')}</th>}
                  <th scope="col">{tr('Player')}</th>
                  <th scope="col" className="num">{tr('Rating ± RD')}</th>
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
                          <span className="winchance-band muted" title={tr('Recent form, in rating points')}>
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
                              <span className="winchance-band muted" title={tr("±1 SD uncertainty band from players' RDs (±{percent}%)", { percent: (pl.sd * 100).toFixed(1) })}>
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
            {tr('Main percentages are expected finishing probabilities with each player’s rating uncertainty (RD) folded in. The smaller range below each number shows the ±1 SD band from rating uncertainty.')}
            {seatMode === 'ordered' && result.data.seat_offsets.length === result.data.format && (
              <>{' '}{tr('Seat offsets applied: {points} rating points.', { points: result.data.seat_offsets.map((o, idx) => `${tr('Seat {seat}', { seat: idx + 1 })} ${o >= 0 ? '+' : ''}${o.toFixed(1)}`).join(', ') })}</>
            )}
            {result.data.players.some((_, idx) => formNote(result.data, idx) !== null) && (
              <> {tr("The smaller figure under a rating is the player's recent form, in rating points.")}</>
            )}
            {result.data.h2h && result.data.h2h_offsets.some((o) => o !== 0) && (
              <>{' '}{tr('Head-to-head adjustments: {points} rating points.', { points: result.data.players
                  .map((p, idx) => {
                    const o = result.data.h2h_offsets[idx] ?? 0;
                    return `${p.name} ${o >= 0 ? '+' : ''}${o.toFixed(1)}`;
                  })
                  .join(', ') })}</>
            )}
          </p>
        </Panel>
      )}

      {result?.kind === 'ready' && (
        <Panel
          title={tr('Actual shared games')}
          subtitle={
            result.data.history.format_games === 0
              ? result.data.history.total_games > 0
                ? tr('No rated {format}-player games with only these players, though all met in {games}.', { format: result.data.format, games: counted(result.data.history.total_games, 'larger-table rated game') })
                : tr('No rated games on record where all selected players met together.')
              : sharedGames(result.data)
          }
          aside={<span className="tag">{counted(result.data.history.format_games, 'game')}</span>}
        >
          {result.data.history.format_games > 0 && (
            <ScrollTable label={tr('Actual shared games')}>
              <table className="leaderboard-table">
                <caption>{tr('Actual finishing places across played {format}-player games with all selected players', { format: result.data.format })}</caption>
                <thead>
                  <tr>
                    <th scope="col">{tr('Player')}</th>
                    <th scope="col" className="num">{tr('Games')}</th>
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

/** sharedGames counts the rated games the chosen players met in: at this table size, and at larger ones. */
function sharedGames({ format, history }: Pick<WinChance, 'format' | 'history'>): string {
  const count = history.format_games;
  const more = history.total_games - count;
  if (more > 0) {
    return tr(count === 1 ? '{count} rated {format}-player game with all selected players (+ {more} in larger tables).' : '{count} rated {format}-player games with all selected players (+ {more} in larger tables).', { count, format, more });
  }
  return tr(count === 1 ? '{count} rated {format}-player game with all selected players.' : '{count} rated {format}-player games with all selected players.', { count, format });
}

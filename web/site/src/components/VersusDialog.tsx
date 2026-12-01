/** Upstream's head-to-head popup: two players' latest shared games, filtered by format. */
import { useRef, useState } from 'react';
import { currentRun, playerVersus, type Format } from '@ttac/shared/ratings';
import type { Track } from '../lib/leaderboard-view';
import { versusFilterSummary, versusTally, type GameRatingFilter } from '../lib/career';
import { formatTournamentDisplay } from '../lib/achievements';
import Segmented from '@ttac/shared/Segmented';
import PlayerLink from './PlayerLink';
import Sheet from '@ttac/shared/Sheet';
import Waiting from './Waiting';
import RatedFilter from './RatedFilter';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import GameType from './GameType';
import Place from './Place';
import { formatName } from '../lib/leaderboard-display';
import { FORMATS } from '../lib/leaderboard-view';
import { useLoad } from './useLoad';
import { TRACKS } from '@ttac/shared/tracks';
import './ViewBar.css';
import ScrollTable from './ScrollTable';
import { narrow } from './SideDrawer';

// Head-to-head offers every track but Pulse.
const TRACK_OPTIONS = TRACKS.filter((t) => t.value !== 'pulse').map((t) => ({ value: t.value, label: t.name, tooltip: t.desc }));

const FORMAT_OPTIONS: { value: Format; label: string }[] = FORMATS.map((f) => ({ value: f, label: formatName(f) }));

/** VersusDialog shows name's shared games with other, opening at format; onClose runs when it closes, focus back on opener. */
export default function VersusDialog({
  apiUrl,
  runId,
  name,
  other,
  format: initial,
  initialTrack = 'community',
  initialFilter = { rated: true, unrated: false },
  opener,
  onClose,
}: {
  apiUrl: string;
  runId: number;
  name: string;
  other: string;
  format: Format;
  initialTrack?: Track;
  initialFilter?: GameRatingFilter;
  opener: HTMLElement;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [format, setFormat] = useState<Format>(initial);
  const [track, setTrack] = useState<Track>(initialTrack);
  const [ratingFilter, setRatingFilter] = useState<GameRatingFilter>(initialFilter);
  const [filtersOpen, setFiltersOpen] = useState(() => !narrow());

  const state = useLoad(JSON.stringify([runId, initialTrack, track, name, other, ratingFilter]), async () => {
    if (!ratingFilter.rated && !ratingFilter.unrated) return { run_id: runId, name, other, matches: [] };
    const id = track === initialTrack ? runId : (await currentRun(apiUrl, track)).run_id;
    return playerVersus(apiUrl, id, name, other, ratingFilter.unrated, ratingFilter.rated);
  });

  const tally = state.kind === 'ready' ? versusTally(state.data.matches, format) : null;
  const a = state.kind === 'ready' ? state.data.name : name;
  const b = state.kind === 'ready' ? state.data.other : other;

  return (
    <Sheet dialog={dialog} id="h2h" title={`${a} vs ${b} - Exclusive History`} opener={opener} onClose={onClose} holds="table">
      <div className="sheet-body">
        <details className="h2h-filters" open={filtersOpen} onToggle={(e) => setFiltersOpen(e.currentTarget.open)}>
          <summary>Filters: {versusFilterSummary(format, track, ratingFilter).join(' · ')}</summary>
          <div className="view-bar h2h-toolbar">
            <span className="view-bar-label">Match format:</span>
            <Segmented label="Match format" options={FORMAT_OPTIONS} value={format} onChange={setFormat} />
            <span className="view-bar-label">Rating track:</span>
            <Segmented label="Rating track" options={TRACK_OPTIONS} value={track} onChange={setTrack} />
            <span className="view-bar-label">Games:</span>
            <RatedFilter value={ratingFilter} onChange={setRatingFilter} />
          </div>
        </details>
        <div className="h2h-stats">
          <Inset form="figures">
            {tally === null ? (
              <span className="h2h-muted">Fetching exclusive game records...</span>
            ) : (
              <>
                <div>
                  Total Mutual Games: <strong className="h2h-total">{tally.games}</strong>
                </div>
                <div>
                  <strong className="h2h-win">
                    {a} Wins: {tally.nameWins}
                  </strong>
                </div>
                <div>
                  <strong className="h2h-loss">
                    {b} Wins: {tally.otherWins}
                  </strong>
                </div>
                <div>
                  <strong className="h2h-draw">Draws / Splits: {tally.draws}</strong>
                </div>
              </>
            )}
          </Inset>
        </div>
        <Waiting load={state} what="the match records" form="inline" />
        {tally !== null && tally.games === 0 && (
          <div className="h2h-message">{!ratingFilter.rated && !ratingFilter.unrated ? 'Select Rated or Unrated above to see shared matches.' : 'No direct encounters found for this player format and filter.'}</div>
        )}
        {tally !== null && tally.games > 0 && (
          <ScrollTable label="Matches">
            <table className="leaderboard-table data-table">
              <caption className="visually-hidden">
                Games {a} and {b} played together
              </caption>
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Tournament</th>
                  <th>Format</th>
                  <th>{a} Finish</th>
                  <th>{b} Finish</th>
                  <th>Table Scores</th>
                  <th>Replay</th>
                </tr>
              </thead>
              <tbody>
                {tally.rows.map((m) => (
                  <tr key={m.match_id}>
                    <td>{m.date}</td>
                    <td className="h2h-tournament">{formatTournamentDisplay(m.tournament) || 'Competitive Match'}</td>
                    <td>
                      <GameType players={m.player_count} rated={m.rated} />
                    </td>
                    <td>
                      <Place n={m.name_place} />
                    </td>
                    <td>
                      <Place n={m.other_place} />
                    </td>
                    <td className="h2h-scores">
                      {m.seats.map((s, i) => (
                        <span key={`${s.name}-${i}`}>
                          <span className={s.name === a || s.name === b ? 'h2h-target' : 'h2h-other'}>
                            <PlayerLink name={s.name} quiet={s.name !== a && s.name !== b} />
                            : {s.score}
                          </span>
                          {i < m.seats.length - 1 ? ', ' : ''}
                        </span>
                      ))}
                    </td>
                    <td>
                      <CopyCode code={m.replay_code} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </ScrollTable>
        )}
      </div>
    </Sheet>
  );
}

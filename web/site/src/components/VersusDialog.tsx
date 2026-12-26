/** Upstream's head-to-head popup: two players' latest shared games, filtered by format. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef, useState } from 'react';
import { currentRun, playerVersus, type Format } from '@ttac/shared/ratings';
import type { Track } from '../lib/leaderboard-view';
import { versusFilterSummary, versusTally, type GameRatingFilter } from '../lib/career';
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
import { fetchPulseMatchesPage } from '../lib/pulse';
import { buildPulseVersus } from '../lib/pulse-profile';
import './ViewBar.css';
import ScrollTable from './ScrollTable';
import { narrow } from './SideDrawer';

const TRACK_OPTIONS = TRACKS.map((t) => ({ value: t.value, label: t.name, tooltip: t.desc }));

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
    if (track === 'pulse') {
      const res = await fetchPulseMatchesPage(apiUrl, {
        players: [name, other],
        matchAll: true,
        limit: 100,
      });
      return buildPulseVersus(name, other, res.matches);
    }
    const id = track === initialTrack ? runId : (await currentRun(apiUrl, track)).run_id;
    return playerVersus(apiUrl, id, name, other, ratingFilter.unrated, ratingFilter.rated);
  });

  const tally = state.kind === 'ready' ? versusTally(state.data.matches, format) : null;
  const a = state.kind === 'ready' ? state.data.name : name;
  const b = state.kind === 'ready' ? state.data.other : other;

  return (
    <Sheet dialog={dialog} id="h2h" title={tr('{player} vs {opponent} - Exclusive History', { player: a, opponent: b })} opener={opener} onClose={onClose} holds="table">
      <div className="sheet-body">
        <details className="h2h-filters" open={filtersOpen} onToggle={(e) => setFiltersOpen(e.currentTarget.open)}>
          <summary>{tr('Filters: {filters}', { filters: versusFilterSummary(format, track, ratingFilter).join(' · ') })}</summary>
          <div className="view-bar h2h-toolbar">
            <span className="view-bar-label">{tr('Match format:')}</span>
            <Segmented label={tr('Match format')} options={FORMAT_OPTIONS} value={format} onChange={setFormat} />
            <span className="view-bar-label">{tr('Rating track:')}</span>
            <Segmented label={tr('Rating track')} options={TRACK_OPTIONS} value={track} onChange={setTrack} />
            <span className="view-bar-label">{tr('Games:')}</span>
            <RatedFilter value={ratingFilter} onChange={setRatingFilter} />
          </div>
        </details>
        <div className="h2h-stats">
          <Inset form="figures">
            {tally === null ? (
              <span className="h2h-muted">{tr('Fetching exclusive game records...')}</span>
            ) : (
              <>
                <div><Tr text="Total Mutual Games: <1>{games}</1>" parts={[(words) => <strong className="h2h-total">{words}</strong>]} values={{ games: tally.games }} /></div>
                <div>
                  <strong className="h2h-win">{tr('{player} Wins: {count}', { player: a, count: tally.nameWins })}</strong>
                </div>
                <div>
                  <strong className="h2h-loss">{tr('{player} Wins: {count}', { player: b, count: tally.otherWins })}</strong>
                </div>
                <div>
                  <strong className="h2h-draw">{tr('Draws / Splits: {draws}', { draws: tally.draws })}</strong>
                </div>
              </>
            )}
          </Inset>
        </div>
        <Waiting load={state} what="the match records" form="inline" />
        {tally !== null && tally.games === 0 && (
          <div className="h2h-message">{!ratingFilter.rated && !ratingFilter.unrated ? tr('Select Rated or Unrated above to see shared matches.') : tr('No direct encounters found for this player format and filter.')}</div>
        )}
        {tally !== null && tally.games > 0 && (
          <ScrollTable label={tr('Matches')}>
            <table className="leaderboard-table data-table">
              <caption className="visually-hidden">{tr('Games {player} and {opponent} played together', { player: a, opponent: b })}</caption>
              <thead>
                <tr>
                  <th>{tr('Date')}</th>
                  <th>{tr('Tournament')}</th>
                  <th>{tr('Format')}</th>
                  <th>{tr('{player} Finish', { player: a })}</th>
                  <th>{tr('{player} Finish', { player: b })}</th>
                  <th>{tr('Table Scores')}</th>
                  <th>{tr('Replay')}</th>
                </tr>
              </thead>
              <tbody>
                {tally.rows.map((m) => (
                  <tr key={m.match_id}>
                    <td>{m.date}</td>
                    <td className="h2h-tournament">{m.place.name}</td>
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

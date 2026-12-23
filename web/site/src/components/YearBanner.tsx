/** Upstream's season archive banner: the year, its snapshot, game count, record view and World Champion. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { count } from '@ttac/shared/numbers';
import type { YearLeaderboard } from '@ttac/shared/ratings';
import type { View } from '../lib/leaderboard-view';
import type { LinkTo } from './OptionsDrawer';
import Segmented from '@ttac/shared/Segmented';
import PlayerLink from './PlayerLink';
import Highlight from './Highlight';
import Inset from '@ttac/shared/Inset';

interface Props {
  board: YearLeaderboard;
  latest: boolean;
  ranked: number;
  view: View;
  linkTo: LinkTo;
}

/** YearBanner heads a year's board, a box inside the leaderboard's panel; the switch shows that year's record or the career up to it. */
export default function YearBanner({ board, latest, ranked, view, linkTo }: Props) {
  const y = board.year;
  const champion = board.champions.find((c) => c.reigning) ?? board.champions[0];
  return (
    <div className="archive-banner">
      <Inset form="row">
        <div>
          <div className="archive-head">
            <span className="tag">{tr(latest ? 'Active Season {year} Standings' : 'Season {year} Final Archive', { year: y })}</span>
            <span className="archive-snapshot">
              <Tr text="Snapshot Date: <1>{date}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ date: board.snapshot }} />
            </span>
          </div>
          <p className="archive-facts">
            <Tr
              text="Recorded Matches in {year}: <1>{games}</1> • Ranked Competitors: <2>{players}</2>"
              parts={[(c) => <strong className="archive-games">{c}</strong>, (c) => <strong className="archive-ranked">{c}</strong>]}
              values={{ year: y, games: count(board.games), players: count(ranked) }}
            />
            {board.previous !== null && (
              <>
                {' '}
                • <span className="archive-deltas">{tr('Deltas vs {year} Year-End', { year: y - 1 })}</span>
              </>
            )}
          </p>
          <div className="archive-stats">
            <span className="archive-stats-label">📊 {tr('Match Stats Mode')}:</span>
            <Segmented
              label={tr('Match stats mode')}
              options={[
                {
                  value: 'season',
                  label: `📅 ${tr('Season {year} Only', { year: y })}`,
                  tooltip: tr('Display wins, losses, and draws for Season {year} only. Ratings are derived according to the selected engine and reset mode.', { year: y }),
                },
                {
                  value: 'career',
                  label: `📈 ${tr('Career to Date')}`,
                  tooltip: tr('Display cumulative career wins, losses, and draws up through Season {year}. Ratings are derived according to the selected engine and reset mode.', { year: y }),
                },
              ]}
              value={view.stats}
              link={(stats) => linkTo({ ...view, stats, page: 1 })}
            />
          </div>
        </div>
        {champion !== undefined && (
          <Highlight>
            <div className="archive-champion">
              <div className="archive-champion-title">🏆 {tr(champion.reigning ? 'Reigning World Champion' : 'World Champion')}</div>
              <div className="archive-champion-name">
                <PlayerLink name={champion.name} place={1} />
              </div>
            </div>
          </Highlight>
        )}
      </Inset>
    </div>
  );
}

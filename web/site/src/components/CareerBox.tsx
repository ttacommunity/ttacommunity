/** Upstream's career box: medal counts, the honour roll or a summary sentence, accolades and the peak career season. */
import Tr from '@ttac/shared/Tr';
import type { ReactNode } from 'react';
import { tr } from '@ttac/shared/i18n';
import type { AchievementSummary, Player, PlayerCareer } from '@ttac/shared/ratings';
import { honorRoll, totalTitles } from '../lib/achievements';
import * as show from '../lib/leaderboard-display';
import { careerPeakYear, isPeakHigher } from '../lib/career';
import { matrixHref, type PlayerView } from '../lib/player-view';
import Honours from './Honours';
import PeakSeason from './PeakSeason';
import Panel from './Panel';

const strong = (words: ReactNode) => <strong>{words}</strong>;
/** BOLD draws a phrase's marked words in bold. */
const BOLD = [strong, strong, strong, strong];

/** CareerBox shows upstream's career box: medal counts, the honour roll (or a summary sentence) and accolades first. */
export default function CareerBox({
  player,
  career,
  summary,
  view,
}: {
  player: Player;
  career: PlayerCareer | null;
  summary: AchievementSummary | null;
  view: PlayerView;
}) {
  const games = player.games.find((g) => g.format === view.format)?.games ?? 0;
  const season = career === null ? null : careerPeakYear(career.years, player.peak);
  const { title, peak } = player;

  return (
    <Panel
      id="career"
      icon="📜"
      title={tr('Career Profile & Tournament Accolades')}
      stripe="gold"
      aside={
        summary !== null && (
          <>
            {totalTitles(summary) > 0 && (
              <span className="pill pill-gold">
                🏆 <Tr text="<1>{count}</1> Titles" parts={[(words) => <strong>{words}</strong>]} values={{ count: totalTitles(summary) }} />
              </span>
            )}
            {summary.gold > 0 && (
              <span className="pill pill-gold">
                🥇 <strong>{summary.gold}</strong>
              </span>
            )}
            {summary.silver > 0 && (
              <span className="pill pill-silver">
                🥈 <strong>{summary.silver}</strong>
              </span>
            )}
            {summary.bronze > 0 && (
              <span className="pill pill-bronze">
                🥉 <strong>{summary.bronze}</strong>
              </span>
            )}
          </>
        )
      }
    >
      <div className="career-body">
        {summary !== null ? (
          <p className="career-honor-roll">🏅 {honorRoll(player.name, summary)}</p>
        ) : (
          <p className="career-summary">
            {title !== null ? (
              <>
                <Tr
                  text="<1>{name}</1> has competed in <2>{games}</2> competitive matches across TTA tournament divisions and holds the official title of <3>{title}</3>"
                  parts={BOLD}
                  values={{ name: player.name, games, title: show.titleName(title.code) }}
                />
                {peak !== null && isPeakHigher(title.code, peak) && (
                  <>
                    {' '}
                    <span className="career-peak-note">{tr('(Peak: {code} in {year})', { code: show.titleName(peak.code), year: peak.year ?? '' })}</span>
                  </>
                )}
                .
              </>
            ) : peak !== null ? (
              <Tr
                text="<1>{name}</1> has competed in <2>{games}</2> competitive matches across TTA tournament divisions and held the peak career title of <3>{title}</3> in <4>{year}</4>."
                parts={BOLD}
                values={{ name: player.name, games, title: show.titleName(peak.code), year: peak.year }}
              />
            ) : (
              <Tr text="<1>{name}</1> has competed in <2>{games}</2> competitive matches across TTA tournament divisions." parts={BOLD} values={{ name: player.name, games }} />
            )}
          </p>
        )}

        {summary !== null && summary.accolades.length > 0 && <Honours accolades={summary.accolades} />}

        {season !== null && (
          <PeakSeason
            season={season}
            icon="🌟"
            link={
              <a href={matrixHref(player.name, view)} className="career-matrix-link">
                {tr('View Year-by-Year Matrix')} »
              </a>
            }
          >
            <Tr text="{wins} Wins / {opponents} Opponents (<1>{percent}%</1> Win Rate)" parts={BOLD} values={{ wins: season.wins, opponents: season.opponents, percent: season.win_rate.toFixed(1) }} />
            {season.peak_rating ? (
              <>
                {' '}
                • <Tr text="Peak Rating: <1>{rating}</1>" parts={[(words) => <strong className="career-season-peak">{words}</strong>]} values={{ rating: season.peak_rating.toFixed(1) }} />
              </>
            ) : null}
          </PeakSeason>
        )}
      </div>
    </Panel>
  );
}

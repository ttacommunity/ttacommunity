/** Summary of every seasonal badge awarded for a completed TTA Pulse season, with links to recipients. */
import { Fragment } from 'react';
import { tr } from '@ttac/shared/i18n';
import Tip from '@ttac/shared/Tip';
import {
  achievementStat,
  achievementTitle,
  achievementTone,
  achievementTooltip,
  groupSeasonPodiums,
  groupSeasonSpecialAwards,
  modeLabel,
  type PulseSeasonAchievements,
  type PulseSeasonAward,
} from '../lib/pulse-achievements';
import PlayerLink from './PlayerLink';
import PulseAchievementIcon from './PulseAchievementIcon';
import './PulseAchievementsBox.css';
import './PulseSeasonAwards.css';

interface Props {
  data: PulseSeasonAchievements | null;
  loading: boolean;
  error?: string | null;
}

function AwardRecipient({ award }: { award: PulseSeasonAward }) {
  if (award.mode === '2v2_pairs' && award.partner) {
    return (
      <span className="pulse-season-winners">
        {award.team_name && <strong>{award.team_name}:</strong>}
        <PlayerLink name={award.player} ranking="pulse" />
        <span aria-hidden="true">&amp;</span>
        <PlayerLink name={award.partner} ranking="pulse" />
      </span>
    );
  }
  return (
    <span className="pulse-season-winners">
      <PlayerLink name={award.player} ranking="pulse" />
    </span>
  );
}

/** PulseSeasonAwards renders all podium results, Top 10 finishes, and seasonal awards inside the finished season panel. */
export default function PulseSeasonAwards({ data, loading, error }: Props) {
  if (loading) {
    return <p className="pulse-season-awards-note">{tr('Loading season awards...')}</p>;
  }
  if (error) {
    return <p className="pulse-season-awards-note">{tr('Could not load season awards: {reason}', { reason: error })}</p>;
  }
  if (!data || data.awards.length === 0) {
    return (
      <p className="pulse-season-awards-note">
        {data?.pending_matches
          ? tr('Final season awards will appear here once the last in-progress games finish.')
          : tr('No season awards were triggered for this season (requires more than 3 calibrated players).')}
      </p>
    );
  }

  const podiums = groupSeasonPodiums(data.awards);
  const specials = groupSeasonSpecialAwards(data.awards);

  return (
    <div className="pulse-season-awards">
      {podiums.length > 0 && (
        <section className="pulse-season-awards-section" aria-label={tr('Season Results')}>
          <h3 className="pulse-season-awards-heading">{tr('Season Results')}</h3>
          {podiums.map((group) => (
            <div key={group.mode} className="pulse-season-mode-group">
              {podiums.length > 1 && <h4 className="pulse-season-mode-title">{modeLabel(group.mode)}</h4>}
              {group.podium.length > 0 && (
                <div className="pulse-season-awards-grid">
                  {group.podium.map((a, idx) => (
                    <Tip key={`${a.code}-${a.mode ?? ''}-${a.player}-${idx}`} note={achievementTooltip(a)}>
                      <div className={`pulse-ach-card pulse-ach-tone-${achievementTone(a)}`}>
                        <span className="pulse-ach-icon">
                          <PulseAchievementIcon achievement={a} />
                        </span>
                        <span className="pulse-ach-body">
                          <span className="pulse-ach-top">
                            <span className="pulse-ach-title">{achievementTitle(a)}</span>
                            <span className="pulse-ach-stat">{achievementStat(a)}</span>
                          </span>
                          <AwardRecipient award={a} />
                        </span>
                      </div>
                    </Tip>
                  ))}
                </div>
              )}
              {group.top10.length > 0 && (
                <div className="pulse-season-top10" aria-label={tr('Top 10 Finish')}>
                  {group.top10.map((a, idx) => (
                    <Tip key={`${a.code}-${a.mode ?? ''}-${a.player}-${idx}`} note={achievementTooltip(a)}>
                      <span className="pulse-season-top10-item">
                        <span className="pulse-season-top10-rank">#{a.rank}</span>
                        <AwardRecipient award={a} />
                      </span>
                    </Tip>
                  ))}
                </div>
              )}
            </div>
          ))}
        </section>
      )}

      {specials.length > 0 && (
        <section className="pulse-season-awards-section" aria-label={tr('Season Awards')}>
          <h3 className="pulse-season-awards-heading">{tr('Season Awards')}</h3>
          <div className="pulse-season-awards-grid">
            {specials.map(({ sample, winners }) => {
              const stat = achievementStat(sample);
              const mode = modeLabel(sample.mode);
              return (
                <Tip key={`${sample.code}-${sample.mode ?? ''}`} note={achievementTooltip(sample)}>
                  <div className={`pulse-ach-card pulse-ach-tone-${achievementTone(sample)}`}>
                    <span className="pulse-ach-icon">
                      <PulseAchievementIcon achievement={sample} />
                    </span>
                    <span className="pulse-ach-body">
                      <span className="pulse-ach-top">
                        <span className="pulse-ach-title">
                          {achievementTitle(sample)}
                          {mode && <span className="pulse-ach-meta"> · {mode}</span>}
                        </span>
                        {stat && <span className="pulse-ach-stat">{stat}</span>}
                      </span>
                      <span className="pulse-season-winners">
                        {winners.map((name, i) => (
                          <Fragment key={name}>
                            {i > 0 && <span aria-hidden="true">·</span>}
                            <PlayerLink name={name} ranking="pulse" />
                          </Fragment>
                        ))}
                      </span>
                    </span>
                  </div>
                </Tip>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}

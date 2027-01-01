/** All-time TTA Pulse trophy cabinet shown on a player profile's Pulse tab. */
import { tr } from '@ttac/shared/i18n';
import Tip from '@ttac/shared/Tip';
import {
  achievementMeta,
  achievementStat,
  achievementTitle,
  achievementTone,
  achievementTooltip,
  isAchievementNew,
  matchesSelectedSeason,
  summarizePulseAchievements,
  type PulseAchievement,
  type PulseAchievementCategory,
} from '../lib/pulse-achievements';
import Panel from './Panel';
import PulseAchievementIcon from './PulseAchievementIcon';
import './PulseAchievementsBox.css';

interface Props {
  playerName: string;
  achievements: readonly PulseAchievement[];
  selectedSeason: string;
  /** Timestamp of the viewer's previous visit when viewing their own profile, to mark new badges. */
  highlightAfter?: string | null;
  highlightNew?: boolean;
  loading?: boolean;
}

const GROUPS: { key: PulseAchievementCategory; label: string }[] = [
  { key: 'season_result', label: tr('Season Results') },
  { key: 'season_award', label: tr('Season Awards') },
  { key: 'milestone', label: tr('Personal Milestones') },
];

/** PulseAchievementsBox displays a player's earned Pulse badges grouped by category with bespoke SVG icons. */
export default function PulseAchievementsBox({
  playerName,
  achievements,
  selectedSeason,
  highlightAfter,
  highlightNew = false,
  loading = false,
}: Props) {
  const sum = summarizePulseAchievements(achievements);
  const filteringSeason = selectedSeason !== '' && selectedSeason !== 'all';

  return (
    <Panel
      id="pulse-achievements"
      icon="⚡"
      title={tr('Pulse Achievements')}
      stripe="gold"
      aside={
        sum.total > 0 && (
          <>
            <span className="pill pill-gold">
              <strong>{sum.total}</strong> {sum.total === 1 ? tr('Badge') : tr('Badges')}
            </span>
            {sum.gold > 0 && (
              <span className="pill pill-gold">
                🥇 <strong>{sum.gold}</strong>
              </span>
            )}
            {sum.silver > 0 && (
              <span className="pill pill-silver">
                🥈 <strong>{sum.silver}</strong>
              </span>
            )}
            {sum.bronze > 0 && (
              <span className="pill pill-bronze">
                🥉 <strong>{sum.bronze}</strong>
              </span>
            )}
          </>
        )
      }
    >
      {loading ? (
        <p className="pulse-ach-empty">{tr('Loading Pulse achievements...')}</p>
      ) : achievements.length === 0 ? (
        <p className="pulse-ach-empty">
          {tr('{name} has not unlocked any Pulse achievements yet. Season awards unlock when a season with more than 3 calibrated players finishes; personal milestones unlock live.', {
            name: playerName,
          })}
        </p>
      ) : (
        GROUPS.map((g) => {
          const items = achievements.filter((a) => a.category === g.key);
          if (items.length === 0) return null;
          return (
            <section key={g.key} className="pulse-ach-section" aria-label={g.label}>
              <h3 className="pulse-ach-heading">{g.label}</h3>
              <div className="pulse-ach-grid">
                {items.map((a, idx) => {
                  const tone = achievementTone(a);
                  const stat = achievementStat(a);
                  const isCurrent = filteringSeason && matchesSelectedSeason(a, selectedSeason);
                  const isDim = filteringSeason && a.category !== 'milestone' && !isCurrent;
                  const isNew = highlightNew && isAchievementNew(a, highlightAfter);
                  return (
                    <Tip key={`${a.code}-${a.season_slug ?? 'all'}-${a.mode ?? 'any'}-${idx}`} note={achievementTooltip(a)}>
                      <div
                        className={[
                          'pulse-ach-card',
                          `pulse-ach-tone-${tone}`,
                          isCurrent ? 'pulse-ach-card-current' : '',
                          isDim ? 'pulse-ach-card-dim' : '',
                        ]
                          .filter(Boolean)
                          .join(' ')}
                      >
                        {isNew && <span className="pulse-ach-new">{tr('NEW')}</span>}
                        <span className="pulse-ach-icon">
                          <PulseAchievementIcon achievement={a} />
                        </span>
                        <span className="pulse-ach-body">
                          <span className="pulse-ach-top">
                            <span className="pulse-ach-title">{achievementTitle(a)}</span>
                            {stat && <span className="pulse-ach-stat">{stat}</span>}
                          </span>
                          <span className="pulse-ach-meta">{achievementMeta(a)}</span>
                        </span>
                      </div>
                    </Tip>
                  );
                })}
              </div>
            </section>
          );
        })
      )}
    </Panel>
  );
}

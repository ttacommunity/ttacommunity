/** A player's header, the centred page header on each of their pages: the back link, the title they hold now, their name, a gold bar with flag and peak, the page's own line, then buttons to their other pages. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import type { ReactNode } from 'react';
import { useTip } from '@ttac/shared/Tip';
import PageHeader from '@ttac/shared/PageHeader';
import type { Player } from '@ttac/shared/ratings';
import { compareHref } from '../lib/compare';
import { headerPeak, headerTitle, otherPlayerPages, type PlayerPage } from '../lib/player-header';
import { ExtraBadges, Flag, VideosButton } from './PlayerMarks';
import './PlayerHeader.css';

interface Props {
  player: Player;
  back: { href: string; label: string };
  /** The page this header heads; its buttons lead to the others. */
  page: PlayerPage;
  /** Each of the player's pages' address, in the choices the page has. */
  hrefs: Record<PlayerPage, string>;
  /** Beside the name, such as the calibrating mark. */
  nameExtra?: ReactNode;
  /** Under the gold bar, such as the format a page shows. */
  subtitle?: ReactNode;
}

const PAGE_LINKS: Record<PlayerPage, { icon: string; label: string }> = {
  profile: { icon: '👤', label: tr('Player Profile') },
  achievements: { icon: '🏆', label: tr('Tournament Achievements') },
  road: { icon: '🛣️', label: tr('View Road') },
  years: { icon: '📊', label: tr('Career Years') },
};

/** PlayerHeader shows player in the centred page header, with buttons to their other pages; the title is the one held now, a past world title shows as the peak. */
export default function PlayerHeader({ player, back, page, hrefs, nameExtra, subtitle }: Props) {
  const title = headerTitle(player.title);
  const tip = useTip(title?.hover);
  const peak = headerPeak(player.peak);
  return (
    <PageHeader
      centred
      back={back}
      above={
        <div className="player-header-badges">
          {title !== null && (
            <span className={`badge badge-${title.code.toLowerCase()}`} {...tip.props}>
              {title.text}
              {tip.note}
            </span>
          )}
          <ExtraBadges badges={player.badges} tooltip />
        </div>
      }
      title={
        <>
          {player.name}
          {nameExtra}
        </>
      }
    >
      <div className="player-header-extras">
        <div className="player-meta-pill">
          <Flag country={player.country} />
          {peak !== null && (
            <>
              <span className="meta-separator">•</span>
              <span><Tr text="Peak Rank: <1>{text}</1>" parts={[(words) => <span className={`badge badge-${peak.code.toLowerCase()}`}>{words}</span>]} values={{ text: peak.text }} /></span>
            </>
          )}
        </div>
        {subtitle !== undefined && <div className="player-header-subtitle">{subtitle}</div>}
        <div className="profile-links">
          {otherPlayerPages(page).map((p) => (
            <a key={p} href={hrefs[p]} className="btn-antique">
              <span aria-hidden="true">{PAGE_LINKS[p].icon}</span> {PAGE_LINKS[p].label} »
            </a>
          ))}
          <a href={compareHref({ players: [player.name] })} className="btn-antique">
            <span aria-hidden="true">⚖️</span> {tr('Compare')} »
          </a>
          <VideosButton name={player.name} hasVideos={player.has_videos} />
        </div>
      </div>
    </PageHeader>
  );
}

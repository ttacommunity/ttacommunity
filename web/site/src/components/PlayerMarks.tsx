/** A player's title badge, admin's badges, country flag and link to their videos, and a game's link to its videos, as every page draws them. */
import { tr } from '@ttac/shared/i18n';
import type { LeaderboardRow, TitleCode } from '@ttac/shared/ratings';
import { useTip } from '@ttac/shared/Tip';
import { badgeHover, flagSrc, titleBadge } from '../lib/leaderboard-display';
import { gameVideosLabel, moviesGameHref, moviesHref, type VideosOf } from '../lib/movies';

/** TitleBadge shows a title in its colour: its code where room is short, its name when long, or a dash for none; the reason, else the name, on hover. */
export function TitleBadge({ title, long = false }: { title: { code: TitleCode; reason?: string } | null; long?: boolean }) {
  const badge = titleBadge(title, long);
  if (badge === null) return <span className="badge-none">-</span>;
  return (
    <span className={`badge badge-${badge.code.toLowerCase()}`} title={badge.hover}>
      {badge.text}
    </span>
  );
}

/** ExtraBadge is one badge admin gave a player, its description in the page's tooltip. */
function ExtraBadge({ label, hover }: { label: string; hover: string }) {
  const tip = useTip(hover);
  return (
    <span className="badge badge-extra" {...tip.props}>
      {label}
      {tip.note}
    </span>
  );
}

/** ExtraBadges shows the badges admin gave a player, each with its description on hover (the page's tooltip when tooltip). */
export function ExtraBadges({ badges, tooltip = false }: { badges: LeaderboardRow['badges']; tooltip?: boolean }) {
  return (
    <>
      {(badges ?? []).map((b) => {
        const hover = badgeHover(b);
        return tooltip ? (
          <ExtraBadge key={b.label} label={b.label} hover={hover} />
        ) : (
          <span key={b.label} className="badge badge-extra" title={hover}>
            {b.label}
          </span>
        );
      })}
    </>
  );
}

function PlayIcon() {
  return (
    <svg className="videos-icon" viewBox="1 3 14 10" aria-hidden="true" focusable="false">
      <rect x="1" y="3" width="14" height="10" rx="2.5" fill="currentColor" />
      <path className="videos-icon-play" d="M6.5 5.75v4.5L10.5 8z" />
    </svg>
  );
}

/** VideosLink is a play icon, as tall as capitals, linking to videos on the Movies page: a player's, after their name, drawn only when they have some; or a game's or Pulse match's, with how many, drawn only when it has some. */
export function VideosLink(props: { name: string; hasVideos: boolean } | { of: VideosOf; videos: number }) {
  if ('of' in props) {
    if (props.videos < 1) return null;
    return (
      <a className="videos-link videos-link-game" href={moviesGameHref(props.of)}>
        <PlayIcon /> {gameVideosLabel(props.videos)}
      </a>
    );
  }
  if (!props.hasVideos) return null;
  return (
    <a className="videos-link" href={moviesHref(props.name)} title={tr('Videos by {name}', { name: props.name })} aria-label={tr('Videos by {name}', { name: props.name })}>
      <PlayIcon />
    </a>
  );
}

/** VideosButton is the "Movies »" link among a player page's buttons, drawn as the site's button; drawn only when they have videos. */
export function VideosButton({ name, hasVideos }: { name: string; hasVideos: boolean }) {
  if (!hasVideos) return null;
  return (
    <a className="btn-antique videos-button" href={moviesHref(name)} title={tr('Videos by {name}', { name })}>
      <PlayIcon /> {tr('Movies')} »
    </a>
  );
}

/** Flag shows the player's country flag, or a faint globe when it is not known. */
export function Flag({ country }: { country: string | null }) {
  if (country === null) {
    return (
      <span className="flag-icon flag-none" title={tr('Country: Unknown')} role="img" aria-label={tr('Country unknown')}>
        🌐
      </span>
    );
  }
  return (
    <span className="flag-icon" title={tr('Country: {country}', { country })}>
      <img className="flag-icon-img" src={flagSrc(country)} alt={country} width={22} height={15} loading="lazy" />
    </span>
  );
}

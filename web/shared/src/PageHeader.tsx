/** A page's title card, the same on both sites: an optional back link and line above, the title with its icon, a subtitle, and the page's own extras. */
import type { ReactNode } from 'react';
import BackLink from './BackLink';

interface Props {
  title: ReactNode;
  /** An emoji before the title. */
  icon?: string;
  subtitle?: ReactNode;
  back?: { href: string; label: string };
  /** A line above the title, such as where the page sits. */
  above?: ReactNode;
  /** A picture beside the text, such as a challenge's card. */
  media?: ReactNode;
  /** An emoji beside the text in a frame, as a tournament's emblem; in place of media. */
  emblem?: string;
  /** A short tag at the top right, such as a tournament's tagline; under the picture on a phone. */
  tag?: ReactNode;
  /** Buttons at the top right to the same thing on another website, such as a tournament on CGE's; above the title on a phone. */
  outside?: readonly { href: string; label: string }[];
  /** Secondary text shown directly beneath tag (e.g. a season's start/end dates). */
  tagNote?: ReactNode;
  /** Custom top-right content (replaces tag/tagNote when provided). */
  aside?: ReactNode;
  /** The title's id, for a section labelled by it. */
  id?: string;
  /** Centred, the title in the heading face, as a player's pages are. */
  centred?: boolean;
  children?: ReactNode;
}

/** PageHeader draws the title card; children follow the subtitle inside it. */
export default function PageHeader({ title, icon, subtitle, back, above, media, emblem, tag, outside = [], tagNote, aside, id, centred = false, children }: Props) {
  const text = (
    <>
      {outside.length > 0 && (
        <div className="page-header-outside">
          {outside.map((o) => (
            <a key={o.href} href={o.href} target="_blank" rel="noopener noreferrer" className="btn-antique">
              {o.label} ↗
            </a>
          ))}
        </div>
      )}
      {aside !== undefined ? (
        <div className="page-header-tag page-header-tag-wrap">{aside}</div>
      ) : (
        tag !== undefined &&
        (tagNote === undefined ? (
          <div className="tag page-header-tag">{tag}</div>
        ) : (
          <div className="page-header-tag page-header-tag-wrap">
            <div className="tag">{tag}</div>
            <div className="page-header-tag-note">{tagNote}</div>
          </div>
        ))
      )}
      {back !== undefined && (
        <div className="header-back">
          <BackLink href={back.href}>{back.label}</BackLink>
        </div>
      )}
      {above}
      <h1 id={id} className="page-header-title">
        {icon !== undefined && <span aria-hidden="true">{icon}</span>}
        {title}
      </h1>
      {subtitle !== undefined && <div className="page-header-subtitle">{subtitle}</div>}
      {children}
    </>
  );
  const picture =
    emblem === undefined ? (
      media
    ) : (
      <div className="page-header-emblem" aria-hidden="true">
        {emblem}
      </div>
    );
  return (
    <div className={`page-header${picture === undefined ? '' : ' page-header-media'}${centred ? ' page-header-centred' : ''}`}>
      {picture === undefined ? (
        text
      ) : (
        <>
          {picture}
          <div className="page-header-text">{text}</div>
        </>
      )}
    </div>
  );
}

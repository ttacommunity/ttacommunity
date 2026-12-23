/** A list of news items, newest first: each with its title, New when unread, its date in the reader's zone, its text and its link, and where the reader may, a way to dismiss it. */
import { tr } from '@ttac/shared/i18n';
import Inset from '@ttac/shared/Inset';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { externalLink, linkWords, type MyNewsItem, type NewsItem } from '../lib/news';
import './NewsList.css';

/** NewsList shows items, each with an anchor the banner's Read more points at, and with onDismiss a Dismiss button. */
export default function NewsList({ items, onDismiss }: { items: readonly (NewsItem | MyNewsItem)[]; onDismiss?: (id: number) => void }) {
  const zone = viewerZone();
  return (
    <div className="news-list">
      {items.map((n) => (
        <Inset key={n.id}>
          <article id={`news-${n.id}`} className="news-item">
            <h3 className="news-item-title">
              {n.title}
              {'unread' in n && n.unread && <span className="tag">{tr('New')}</span>}
            </h3>
            <p className="news-item-when">{formatInstant(n.published_at, zone)}</p>
            {n.body !== '' && <p className="news-item-body">{n.body}</p>}
            {n.link !== null && (
              <a href={n.link} {...(externalLink(n.link) ? { rel: 'noopener noreferrer', target: '_blank' } : {})}>
                {linkWords({ link: n.link, link_text: n.link_text })}
              </a>
            )}
            {onDismiss !== undefined && (
              <div className="news-item-actions">
                <button type="button" className="btn-quiet btn-compact" onClick={() => onDismiss(n.id)}>
                  {tr('Dismiss')}
                </button>
              </div>
            )}
          </article>
        </Inset>
      ))}
    </div>
  );
}

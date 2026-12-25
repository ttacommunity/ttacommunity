/** The banner under the header on every page: the newest whole-site news, until the reader closes it, opens the news page or, signed in, the account page, here or, signed in, on any device. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import { browserStorage } from '@ttac/shared/storage';
import { seemsSignedIn, sharedMe } from '../lib/account';
import { englishPath } from '../lib/languages';
import { bannerToShow, dismissedHere, dismissesBanner, rememberDismissed, type NewsItem } from '../lib/news';

/** NewsBanner asks for the banner, and shows it unless the reader dismissed it. */
export default function NewsBanner({ apiUrl }: { apiUrl: string }) {
  const [banner, setBanner] = useState<NewsItem | null>(null);
  useEffect(() => {
    let live = true;
    const store = browserStorage();
    fetch(`${apiUrl}/v1/news/banner`, { credentials: 'omit' })
      .then(async (r) => (r.status === 200 ? ((await r.json()) as NewsItem) : null))
      .then(async (b) => {
        if (b === null) return;
        const me = seemsSignedIn(store) ? await sharedMe(apiUrl).catch(() => null) : null;
        const shown = bannerToShow(b, me?.dismissed_banner, dismissedHere(store));
        if (shown !== null && dismissesBanner(englishPath(window.location.pathname), me !== null)) dismiss(apiUrl, shown.id);
        else if (live) setBanner(shown);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [apiUrl]);
  if (banner === null) return null;
  return (
    <NewsStrip
      item={banner}
      onDismiss={() => {
        dismiss(apiUrl, banner.id);
        setBanner(null);
      }}
    />
  );
}

/** dismiss hides banner id for good: in this browser, and for a signed-in reader on every device. */
function dismiss(apiUrl: string, id: number) {
  const store = browserStorage();
  rememberDismissed(store, id);
  if (seemsSignedIn(store)) {
    fetch(`${apiUrl}/v1/me/news/${id}/close-banner`, { method: 'POST', credentials: 'include' })
      .then(() => window.dispatchEvent(new Event('ttac:news-changed')))
      .catch(() => undefined);
  }
}

/** NewsStrip draws a banner: the item's title and first line, the way to it on the news page, and the button that closes it. */
export function NewsStrip({ item, onDismiss }: { item: NewsItem; onDismiss?: () => void }) {
  return (
    <aside className="news-banner" aria-label={tr('News')}>
      <p className="news-banner-line">
        <strong className="news-banner-title">{item.title}</strong>
        {item.body !== '' && <span className="news-banner-text">{item.body}</span>}
      </p>
      <a className="news-banner-more" href={`/news/#news-${item.id}`}>
        {tr('Read more')}
      </a>
      <button type="button" className="btn-close" aria-label={tr('Dismiss this news')} onClick={onDismiss}>
        ×
      </button>
    </aside>
  );
}

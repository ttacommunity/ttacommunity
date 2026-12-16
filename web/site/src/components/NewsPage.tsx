/** The news page: every item posted, newest first, signed-in players' items too for a signed-in reader, whose unread count it then clears. */
import { useEffect, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import { browserStorage } from '@ttac/shared/storage';
import { seemsSignedIn } from '../lib/account';
import type { MyNewsItem, NewsItem } from '../lib/news';
import Message from './Message';
import NewsList from './NewsList';

type Load = { state: 'loading' } | { state: 'failed' } | { state: 'ready'; items: (NewsItem | MyNewsItem)[] };

/** fetchNews asks for the signed-in reader's news, falling back to everyone's when the session has ended. */
async function fetchNews(apiUrl: string, signedIn: boolean): Promise<{ items: (NewsItem | MyNewsItem)[]; mine: boolean }> {
  if (signedIn) {
    const r = await fetch(`${apiUrl}/v1/me/news`, { credentials: 'include' });
    if (r.ok) return { items: (await r.json()) as MyNewsItem[], mine: true };
    if (r.status !== 401) throw new Error(`news: ${r.status}`);
  }
  const r = await fetch(`${apiUrl}/v1/news`, { credentials: 'omit' });
  if (!r.ok) throw new Error(`news: ${r.status}`);
  return { items: (await r.json()) as NewsItem[], mine: false };
}

export default function NewsPage({ apiUrl }: { apiUrl: string }) {
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  useEffect(() => {
    let live = true;
    fetchNews(apiUrl, seemsSignedIn(browserStorage()))
      .then(({ items, mine }) => {
        if (!live) return;
        setLoad({ state: 'ready', items });
        if (!mine) return;
        fetch(`${apiUrl}/v1/me/news/seen`, { method: 'POST', credentials: 'include' })
          .then((r) => {
            if (r.ok) window.dispatchEvent(new Event('ttac:news-seen'));
          })
          .catch(() => undefined);
      })
      .catch(() => live && setLoad({ state: 'failed' }));
    return () => {
      live = false;
    };
  }, [apiUrl]);
  return (
    <>
      <PageHeader title="News" subtitle="Announcements from the maintainers, newest first." />
      {load.state === 'loading' && <Message role="status">Loading the news…</Message>}
      {load.state === 'failed' && <Message role="alert">The news could not be loaded. Try again in a moment.</Message>}
      {load.state === 'ready' && (load.items.length === 0 ? <Message>No news yet.</Message> : <NewsList items={load.items} />)}
    </>
  );
}

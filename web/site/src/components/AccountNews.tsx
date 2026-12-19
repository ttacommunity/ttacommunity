/** The account page's news: this device's notifications, the News switch and the player's devices, then the items posted for signed-in players and for the whole site, unread ones marked New, each dismissed for good with a button, with the way to past news. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import { accountNews, unreadCount, type MyNewsItem } from '../lib/news';
import Inset from '@ttac/shared/Inset';
import NewsList from './NewsList';
import PushDevice from './PushDevice';
import MyPushDevices from './MyPushDevices';

/** AccountNews asks for the player's news and shows the items for signed-in players and the whole site, telling onUnread how many of them are unread. */
export default function AccountNews({ apiUrl, onUnread }: { apiUrl: string; onUnread: (n: number) => void }) {
  const [items, setItems] = useState<MyNewsItem[] | null>(null);
  const [switchRound, setSwitchRound] = useState(0);
  const [listRound, setListRound] = useState(0);
  useEffect(() => {
    if (items !== null) onUnread(unreadCount(items));
  }, [items, onUnread]);
  useEffect(() => {
    let live = true;
    fetch(`${apiUrl}/v1/me/news`, { credentials: 'include' })
      .then(async (r) => (r.ok ? accountNews((await r.json()) as MyNewsItem[]) : []))
      .then((got) => live && setItems(got))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [apiUrl]);
  if (items === null) return null;
  const dismiss = (id: number) => {
    setItems(items.filter((n) => n.id !== id));
    fetch(`${apiUrl}/v1/me/news/${id}/dismiss`, { method: 'POST', credentials: 'include' })
      .then(() => window.dispatchEvent(new Event('ttac:news-changed')))
      .catch(() => undefined);
  };
  return (
    <section id="account-news">
      <div className="account-news-device">
        <PushDevice key={switchRound} apiUrl={apiUrl} onChange={() => setListRound((r) => r + 1)} />
      </div>
      <MyPushDevices key={listRound} apiUrl={apiUrl} onRemovedHere={() => setSwitchRound((r) => r + 1)} />
      {items.length === 0 ? <Inset form="line">{tr('You are all caught up.')}</Inset> : <NewsList items={items} onDismiss={dismiss} />}
      <div className="account-row account-news-more">
        <a className="btn-antique" href="/news/">
          {tr('Past news')}
        </a>
      </div>
    </section>
  );
}

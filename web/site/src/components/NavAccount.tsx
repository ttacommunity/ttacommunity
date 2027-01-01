/** The nav's account: Sign in, leading to the account page with the way back to this one, or the signed-in name opening the menu of accountMenu. It asks the api only in a browser that has signed in. */
import { pageLanguage, tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import AccountMenu, { type Waiting } from '@ttac/shared/AccountMenu';
import { accountHref, accountMenu, fetchMe, navLabel, rememberSignedIn, seemsSignedIn, sharedMe, withoutSignInParam, type Me } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import { keepAccountLanguage } from '../lib/account-language';
import { languageOf } from '../lib/languages';
import { countText, type NavCount } from '../lib/nav';
import { playerHref } from '../lib/player-view';

/** NavAccount marks a sign-in that just finished, then names whoever is signed in, with their menu. */
export default function NavAccount({ apiUrl, adminUrl, current }: { apiUrl: string; adminUrl: string; current: boolean }) {
  const [me, setMe] = useState<Me | null>(null);
  const [unseenPulse, setUnseenPulse] = useState(0);
  const [href, setHref] = useState('/account/');
  useEffect(() => {
    const store = browserStorage();
    const signin = new URLSearchParams(window.location.search).get('signin');
    if (signin === 'ok' || signin === 'first') rememberSignedIn(store, true);
    // A first sign-in's mark is the account page's to read and clear.
    if (signin === 'ok') window.history.replaceState(null, '', withoutSignInParam(window.location.pathname, window.location.search));
    setHref(accountHref(window.location.pathname, window.location.search));
    const showCount = (kind: NavCount, n: number) => {
      for (const el of document.querySelectorAll<HTMLElement>(`[data-count="${kind}"]`)) {
        el.textContent = countText(n);
        el.hidden = n <= 0;
      }
    };
    const showWho = () =>
      sharedMe(apiUrl)
        .then((me) => {
          if (me === null) rememberSignedIn(store, false);
          else void keepAccountLanguage(apiUrl, me.language, languageOf(pageLanguage()).path, store, window.location);
          setMe(me);
          setUnseenPulse(me?.unseen_pulse_achievements ?? 0);
          showCount('movies', me?.unseen_movies ?? 0);
          showCount('news', me?.unseen_news ?? 0);
        })
        .catch(() => undefined);
    const onMoviesSeen = () => showCount('movies', 0);
    const onPulseAchSeen = () => setUnseenPulse(0);
    const onNewsSeen = () => showCount('news', 0);
    // News dismissed or a banner closed: what is missed is counted again.
    const onNewsChanged = () =>
      fetchMe(apiUrl)
        .then((me) => showCount('news', me?.unseen_news ?? 0))
        .catch(() => undefined);
    window.addEventListener('ttac:movies-seen', onMoviesSeen);
    window.addEventListener('ttac:pulse-achievements-seen', onPulseAchSeen);
    window.addEventListener('ttac:news-seen', onNewsSeen);
    window.addEventListener('ttac:news-changed', onNewsChanged);
    // The account page can read and clear a sign-in's mark before the nav sees it; it says so once signed in.
    window.addEventListener('ttac:signed-in', showWho);
    const stop = () => {
      window.removeEventListener('ttac:signed-in', showWho);
      window.removeEventListener('ttac:movies-seen', onMoviesSeen);
      window.removeEventListener('ttac:pulse-achievements-seen', onPulseAchSeen);
      window.removeEventListener('ttac:news-seen', onNewsSeen);
      window.removeEventListener('ttac:news-changed', onNewsChanged);
    };
    if (seemsSignedIn(store)) showWho();
    return stop;
  }, [apiUrl]);
  const items = accountMenu(me, href, adminUrl);
  if (items === null) {
    return (
      <a href={href} className={current ? 'active' : undefined} aria-current={current ? 'page' : undefined}>
        {tr('Sign in')}
      </a>
    );
  }
  const waiting: Waiting | undefined =
    unseenPulse > 0 && me?.member?.player
      ? {
          total: unseenPulse,
          entries: [
            {
              label: tr('New Pulse achievements'),
              href: `${playerHref(me.member.player, 'pulse')}#pulse-achievements`,
              count: unseenPulse,
            },
          ],
          none: '',
        }
      : undefined;
  return <AccountMenu name={navLabel(me)} items={items} waiting={waiting} current={current} />;
}

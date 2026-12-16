/** The nav's account link: Sign in, or who is signed in, leading to the account page with the way back to this one, and for admins and organisers a link to admin. It asks the api only in a browser that has signed in. */
import { useEffect, useState } from 'react';
import { accountHref, fetchMe, navLabel, rememberSignedIn, seemsSignedIn, sharedMe, showsAdminLink, withoutSignInParam } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import { countText, type NavCount } from '../lib/nav';

/** NavAccount marks a sign-in that just finished, then names whoever is signed in. */
export default function NavAccount({ apiUrl, adminUrl, current }: { apiUrl: string; adminUrl: string; current: boolean }) {
  const [label, setLabel] = useState('Sign in');
  const [admin, setAdmin] = useState(false);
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
    const onMoviesSeen = () => showCount('movies', 0);
    const onNewsSeen = () => showCount('news', 0);
    // News dismissed or a banner closed: what is missed is counted again.
    const onNewsChanged = () =>
      fetchMe(apiUrl)
        .then((me) => showCount('news', me?.unseen_news ?? 0))
        .catch(() => undefined);
    window.addEventListener('ttac:movies-seen', onMoviesSeen);
    window.addEventListener('ttac:news-seen', onNewsSeen);
    window.addEventListener('ttac:news-changed', onNewsChanged);
    const stop = () => {
      window.removeEventListener('ttac:movies-seen', onMoviesSeen);
      window.removeEventListener('ttac:news-seen', onNewsSeen);
      window.removeEventListener('ttac:news-changed', onNewsChanged);
    };
    if (!seemsSignedIn(store)) return stop;
    sharedMe(apiUrl)
      .then((me) => {
        if (me === null) rememberSignedIn(store, false);
        setLabel(navLabel(me));
        setAdmin(showsAdminLink(me));
        showCount('movies', me?.unseen_movies ?? 0);
        showCount('news', me?.unseen_news ?? 0);
      })
      .catch(() => undefined);
    return stop;
  }, [apiUrl]);
  return (
    <>
      <a href={href} className={current ? 'active' : undefined} aria-current={current ? 'page' : undefined}>
        {label}
      </a>
      {admin && <a href={adminUrl}>Admin</a>}
    </>
  );
}

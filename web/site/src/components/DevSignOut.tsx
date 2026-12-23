/** The dev site's sign-out from Cloudflare Access, in the header; nothing on any other host. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import { devSignOutHref } from '../lib/nav';

/** DevSignOut links to Access's sign-out once the browser shows the page is on the dev site. */
export default function DevSignOut() {
  const [href, setHref] = useState<string | null>(null);
  useEffect(() => setHref(devSignOutHref(window.location.hostname)), []);
  return href === null ? null : <a href={href}>{tr('Sign out of dev')}</a>;
}

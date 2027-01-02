/** The page a blitz email's unsubscribe link opens: the player presses to stop the emails, so a mail scanner opening the link changes nothing. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { useState, type ReactNode } from 'react';
import { unsubscribeBlitzEmails, unsubscribeToken } from '../lib/blitz-alerts';
import './Account.css';
import Panel from './Panel';

type Shown = { kind: 'ready' } | { kind: 'busy' } | { kind: 'done' } | { kind: 'refused'; text: string };

/** UnsubscribePage stops the blitz emails of the account the token in the page's fragment is for. */
export default function UnsubscribePage({ apiUrl }: { apiUrl: string }) {
  const [token] = useState(() => unsubscribeToken(window.location.hash));
  const [shown, setShown] = useState<Shown>({ kind: 'ready' });
  const stop = async () => {
    if (token === null) return;
    setShown({ kind: 'busy' });
    const done = await unsubscribeBlitzEmails(apiUrl, token);
    setShown(done.ok ? { kind: 'done' } : { kind: 'refused', text: done.message });
  };
  const settings = [(words: ReactNode) => <a href="/account/#notifications">{words}</a>];
  return (
    <Panel id="unsubscribe" title={tr('Stop blitz emails')} size="reading">
      {token === null ? (
        <p><Tr text="This page opens from the link in a blitz email. Choose how you hear of your blitz games in your <1>notification settings</1>." parts={settings} /></p>
      ) : shown.kind === 'done' ? (
        <p><Tr text="Done: we send you no more emails about your blitz games. To have them again, or to hear by Discord or on your devices, see your <1>notification settings</1>." parts={settings} /></p>
      ) : (
        <>
          <p>{tr('You opened the link from a blitz email. It stops the emails about your blitz games, and nothing else.')}</p>
          <div className="account-row">
            <button type="button" className="btn-antique" disabled={shown.kind === 'busy'} onClick={() => void stop()}>
              {tr('Stop blitz emails')}
            </button>
          </div>
        </>
      )}
      {shown.kind === 'refused' && <OutcomeNotice kind="refused" text={shown.text} onClose={() => setShown({ kind: 'ready' })} />}
    </Panel>
  );
}

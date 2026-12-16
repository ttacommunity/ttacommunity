/** The switch that turns the site's push notifications on or off for this device, and what came of the last change. */
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import { requestBrowserNotifPermission } from '../lib/pulse-sound';
import { fetchPushKey, hasPushOnThisDevice, subscribePush, supportsWebPush, unsubscribePush } from '../lib/push';
import CheckOption from './CheckOption';

/** PushDevice shows the switch when this browser can take pushes and the site sends them; otherwise nothing. */
export default function PushDevice({ apiUrl }: { apiUrl: string }) {
  const [key, setKey] = useState('');
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: OutcomeKind; text: string } | null>(null);

  useEffect(() => {
    if (!supportsWebPush()) return undefined;
    let live = true;
    void Promise.all([fetchPushKey(apiUrl), hasPushOnThisDevice()]).then(([k, subscribed]) => {
      if (!live) return;
      if (k.enabled && k.public_key) setKey(k.public_key);
      setOn(subscribed);
    });
    return () => {
      live = false;
    };
  }, [apiUrl]);

  if (key === '') return null;
  const change = (next: boolean) => {
    setBusy(true);
    setOutcome(null);
    const task = next
      ? requestBrowserNotifPermission().then((granted) => {
          if (!granted) throw new Error('This browser was told not to show notifications from this site. Allow them in its site settings.');
          return subscribePush(apiUrl, key);
        })
      : unsubscribePush(apiUrl);
    void task
      .then(() => {
        setOn(next);
        setOutcome({ kind: 'done', text: next ? 'Push notifications are on for this device.' : 'Push notifications are off for this device.' });
      })
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not change push notifications.' }))
      .finally(() => setBusy(false));
  };
  return (
    <>
      <CheckOption
        label="Push notifications on this device"
        help="Lets the site notify this device even when the site is closed, for what you choose to be told about, such as TTA Pulse ready checks. On an iPhone or iPad, add the site to your Home Screen first (Share, then Add to Home Screen)."
        checked={on}
        disabled={busy}
        onChange={change}
      />
      <span role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</span>
    </>
  );
}

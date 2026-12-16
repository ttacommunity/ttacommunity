/** This device's one notification switch: push where the browser and the site can, else a pop-up while the site is open in a tab. */
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import {
  isBrowserNotifEnabled,
  requestBrowserNotifPermission,
  sendReadyCheckBrowserNotification,
  setBrowserNotifEnabled,
  supportsBrowserNotifications,
} from '../lib/pulse-sound';
import {
  deviceNotice,
  fetchPushKey,
  hasPushOnThisDevice,
  sendTestPush,
  subscribePush,
  supportsWebPush,
  unsubscribePush,
  type DeviceNotice,
} from '../lib/push';
import CheckOption from './CheckOption';

const DENIED = 'This browser was told not to show notifications from this site. Allow them in its site settings.';

/** PushDevice shows the switch for the kind of notification this device can have; a browser that shows none gets nothing. */
export default function PushDevice({ apiUrl }: { apiUrl: string }) {
  const [kind, setKind] = useState<DeviceNotice | null>(null);
  const [key, setKey] = useState('');
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: OutcomeKind; text: string } | null>(null);

  useEffect(() => {
    let live = true;
    const push = supportsWebPush();
    void Promise.all([push ? fetchPushKey(apiUrl) : Promise.resolve({ enabled: false, public_key: '' }), push ? hasPushOnThisDevice() : Promise.resolve(false)]).then(
      ([k, subscribed]) => {
        if (!live) return;
        const got = deviceNotice({ push, served: k.enabled && k.public_key !== '', notifications: supportsBrowserNotifications() });
        setKind(got);
        setKey(k.public_key);
        setOn(got === 'push' ? subscribed : isBrowserNotifEnabled());
      },
    );
    return () => {
      live = false;
    };
  }, [apiUrl]);

  if (kind === null || kind === 'none') return null;
  const done = (next: boolean) => {
    setOn(next);
    setOutcome({ kind: 'done', text: next ? 'Notifications are on for this device.' : 'Notifications are off for this device.' });
  };
  const change = (next: boolean) => {
    setBusy(true);
    setOutcome(null);
    const allowed = next ? requestBrowserNotifPermission() : Promise.resolve(true);
    const task = allowed.then(async (granted) => {
      if (!granted) throw new Error(DENIED);
      if (kind === 'push') await (next ? subscribePush(apiUrl, key) : unsubscribePush(apiUrl));
      else setBrowserNotifEnabled(next);
    });
    void task
      .then(() => done(next))
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not change notifications.' }))
      .finally(() => setBusy(false));
  };
  const test = () => {
    setOutcome(null);
    const sent =
      kind === 'push'
        ? sendTestPush(apiUrl)
        : sendReadyCheckBrowserNotification('').then((ok) => {
            if (!ok) throw new Error(DENIED);
          });
    void sent
      .then(() => setOutcome({ kind: 'done', text: 'Test notification sent. It can take a few seconds to arrive.' }))
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not send a test.' }));
  };
  return (
    <>
      <CheckOption
        label="Notifications on this device"
        help={
          kind === 'push'
            ? 'Lets the site notify this device even when the site is closed, for what you choose to be told about, such as TTA Pulse ready checks.'
            : 'This browser can only show them while the site is open in a tab. On an iPhone or iPad, add the site to your Home Screen (Share, then Add to Home Screen) to get them when it is closed.'
        }
        checked={on}
        disabled={busy}
        onChange={change}
      />
      {on && (
        <button type="button" className="btn-quiet" disabled={busy} onClick={test}>
          Test notification
        </button>
      )}
      <span role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</span>
    </>
  );
}

/** This device's notifications: the kind it can have (push, a pop-up in the open tab, or none), whether they are on, and turning them on, off or testing them. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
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

const DENIED = tr('This browser was told not to show notifications from this site. Allow them in its site settings.');

/** DeviceNotices is what useDeviceNotices gives a page: kind is null until known. */
export interface DeviceNotices {
  kind: DeviceNotice | null;
  on: boolean;
  busy: boolean;
  outcome: { kind: OutcomeKind; text: string } | null;
  clearOutcome: () => void;
  /** change turns this device's notifications on or off, resolving to whether it worked. */
  change: (next: boolean) => Promise<boolean>;
  test: () => void;
}

/** useDeviceNotices learns what this device can have and keeps its switch, against the API at apiUrl. */
export default function useDeviceNotices(apiUrl: string): DeviceNotices {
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

  const change = async (next: boolean): Promise<boolean> => {
    setBusy(true);
    setOutcome(null);
    try {
      if (next && !(await requestBrowserNotifPermission())) throw new Error(DENIED);
      if (kind === 'push') await (next ? subscribePush(apiUrl, key) : unsubscribePush(apiUrl));
      else setBrowserNotifEnabled(next);
      setOn(next);
      setOutcome({ kind: 'done', text: next ? tr('Notifications are on for this device.') : tr('Notifications are off for this device.') });
      return true;
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not change notifications.') });
      return false;
    } finally {
      setBusy(false);
    }
  };

  const test = () => {
    setOutcome(null);
    const sent =
      kind === 'push'
        ? sendTestPush(apiUrl)
        : sendReadyCheckBrowserNotification('', 'pulse-ready-check-test').then((ok) => {
            if (!ok) throw new Error(DENIED);
          });
    void sent
      .then(() => setOutcome({ kind: 'done', text: tr('Test notification sent. It can take a few seconds to arrive.') }))
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not send a test.') }));
  };

  return { kind, on, busy, outcome, clearOutcome: () => setOutcome(null), change, test };
}

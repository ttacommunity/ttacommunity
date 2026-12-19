/** The site's push notifications on this device: whether they are set up, and subscribing or unsubscribing this browser. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { failureMessage } from './account';

export type PushKey = components['schemas']['PushKey'];
export type MyPushDevice = components['schemas']['MyPushDevice'];

/** fetchPushKey asks whether push is set up here, and the key a browser subscribes with; none when the API cannot say. */
export async function fetchPushKey(apiUrl: string): Promise<PushKey> {
  const res = await fetch(`${apiUrl}/v1/push-key`, { cache: 'no-store' });
  if (!res.ok) return { enabled: false, public_key: '' };
  return (await res.json()) as PushKey;
}

function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = window.atob(base64);
  const buf = new ArrayBuffer(raw.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

function bytesToBase64URL(buf: ArrayBuffer | null): string {
  if (buf === null) return '';
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return window.btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** supportsWebPush reports whether this browser supports Service Worker + PushManager Web Push subscriptions. */
export function supportsWebPush(): boolean {
  return typeof window !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window;
}

/** hasPushOnThisDevice returns true when this browser already holds a push subscription on /sw.js. */
export async function hasPushOnThisDevice(): Promise<boolean> {
  if (!supportsWebPush()) return false;
  try {
    const reg = await navigator.serviceWorker.getRegistration('/');
    if (!reg) return false;
    const sub = await reg.pushManager.getSubscription();
    return sub !== null;
  } catch {
    return false;
  }
}

/** subscribePush registers /sw.js, subscribes this browser with vapidPublicKey, and registers the device on the API. */
export async function subscribePush(apiUrl: string, vapidPublicKey: string): Promise<void> {
  if (!supportsWebPush()) throw new Error(tr('Web Push is not supported in this browser.'));
  const reg = await navigator.serviceWorker.register('/sw.js', { scope: '/' });
  await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (sub === null) {
    sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(vapidPublicKey),
    });
  }
  const p256dh = bytesToBase64URL(sub.getKey('p256dh'));
  const auth = bytesToBase64URL(sub.getKey('auth'));
  const res = await fetch(`${apiUrl}/v1/me/push`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ endpoint: sub.endpoint, p256dh, auth }),
  });
  if (!res.ok && res.status !== 204) throw new Error(await failureMessage(res));
}

/** unsubscribePush unsubscribes this browser and removes the device on the API; a browser with no subscription has none there. */
export async function unsubscribePush(apiUrl: string): Promise<void> {
  let endpoint = '';
  if (supportsWebPush()) {
    try {
      const reg = await navigator.serviceWorker.getRegistration('/');
      const sub = reg ? await reg.pushManager.getSubscription() : null;
      if (sub) {
        endpoint = sub.endpoint;
        await sub.unsubscribe();
      }
    } catch {
      // Still clean up server-side subscription.
    }
  }
  if (endpoint === '') return;
  const res = await fetch(`${apiUrl}/v1/me/push?${new URLSearchParams({ endpoint })}`, {
    method: 'DELETE',
    credentials: 'include',
  });
  if (!res.ok && res.status !== 204) throw new Error(await failureMessage(res));
}

/** sendTestPush asks the API to push a test notification to this device; a device with no subscription has nothing to test. */
export async function sendTestPush(apiUrl: string): Promise<void> {
  const reg = supportsWebPush() ? await navigator.serviceWorker.getRegistration('/') : undefined;
  const sub = reg ? await reg.pushManager.getSubscription() : null;
  if (sub === null) throw new Error(tr('Notifications are not on for this device.'));
  const res = await fetch(`${apiUrl}/v1/me/push/test`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ endpoint: sub.endpoint }),
  });
  if (!res.ok) throw new Error(await failureMessage(res));
}

/** DeviceNotice is how this device is told things: by push, by a pop-up while the site is open in a tab, or not at all. */
export type DeviceNotice = 'push' | 'tab' | 'none';

/** deviceNotice picks push when the browser takes it and the site sends it, else the open tab's pop-up when the browser shows them. */
export function deviceNotice(can: { push: boolean; served: boolean; notifications: boolean }): DeviceNotice {
  if (can.push && can.served) return 'push';
  return can.notifications ? 'tab' : 'none';
}

/** thisDeviceEndpoint is this browser's push address, or '' when it has none. */
export async function thisDeviceEndpoint(): Promise<string> {
  if (!supportsWebPush()) return '';
  try {
    const reg = await navigator.serviceWorker.getRegistration('/');
    const sub = reg ? await reg.pushManager.getSubscription() : null;
    return sub ? sub.endpoint : '';
  } catch {
    return '';
  }
}

/** fetchMyDevices lists the signed-in member's devices, this browser's marked; null when they cannot have any. */
export async function fetchMyDevices(apiUrl: string): Promise<MyPushDevice[] | null> {
  const endpoint = await thisDeviceEndpoint();
  const query = endpoint === '' ? '' : `?${new URLSearchParams({ endpoint })}`;
  const res = await fetch(`${apiUrl}/v1/me/push/devices${query}`, { credentials: 'include', cache: 'no-store' });
  if (!res.ok) return null;
  return ((await res.json()) as components['schemas']['MyPushDevices']).devices;
}

/** removeMyDevice removes one of the signed-in member's devices. */
export async function removeMyDevice(apiUrl: string, id: number): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/push/devices/${id}`, { method: 'DELETE', credentials: 'include' });
  if (!res.ok && res.status !== 204) throw new Error(await failureMessage(res));
}

/** fetchNewsPush says whether the signed-in member gets news on their devices; null when they cannot have any. */
export async function fetchNewsPush(apiUrl: string): Promise<boolean | null> {
  const res = await fetch(`${apiUrl}/v1/me/push/news`, { credentials: 'include', cache: 'no-store' });
  if (!res.ok) return null;
  return ((await res.json()) as components['schemas']['NewsPush']).on;
}

/** saveNewsPush turns news on the signed-in member's devices on or off. */
export async function saveNewsPush(apiUrl: string, on: boolean): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/push/news`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ on }),
  });
  if (!res.ok && res.status !== 204) throw new Error(await failureMessage(res));
}

/** deviceName is how a device's list names it: by the browsers its push service serves. */
export function deviceName(service: MyPushDevice['service']): string {
  const names: Record<MyPushDevice['service'], string> = {
    google: tr('Chrome or Android'),
    mozilla: 'Firefox',
    microsoft: 'Edge',
    apple: tr('Safari, iPhone or iPad'),
  };
  return names[service];
}

/** Browser sound alert and persisted mute preference for the TTA Pulse ready-check window. */
import { tr } from '@ttac/shared/i18n';
import type { PulseSlotSummary } from './pulse';

export const READY_SOUND_STORAGE_KEY = 'ttac:pulse:ready-sound';
export const READY_NOTIF_STORAGE_KEY = 'ttac:pulse:ready-notif';
export const ASKED_STORAGE_KEY = 'ttac:pulse:asked-notices';
export const READY_SOUND_REPEAT_MS = 4000;

interface AudioWindow extends Window {
  webkitAudioContext?: typeof AudioContext;
}

let sharedCtx: AudioContext | null = null;

function defaultStorage(): Storage | undefined {
  if (typeof window === 'undefined') return undefined;
  try {
    return window.localStorage;
  } catch {
    return undefined;
  }
}

/** isReadySoundEnabled returns true unless the player explicitly disabled ready-check sound in this browser. */
export function isReadySoundEnabled(storage: Storage | undefined = defaultStorage()): boolean {
  if (storage === undefined) return true;
  try {
    return storage.getItem(READY_SOUND_STORAGE_KEY) !== 'off';
  } catch {
    return true;
  }
}

/** setReadySoundEnabled persists the player's ready-check sound preference in localStorage. */
export function setReadySoundEnabled(enabled: boolean, storage: Storage | undefined = defaultStorage()): void {
  if (storage === undefined) return;
  try {
    storage.setItem(READY_SOUND_STORAGE_KEY, enabled ? 'on' : 'off');
  } catch {
    // Ignore storage quota or private-mode restrictions.
  }
}

export interface ReadySoundCheck {
  enabled: boolean;
  phase: PulseSlotSummary['phase'] | undefined;
  queued: boolean;
  ready: boolean;
}

/** shouldPlayReadySound reports whether the ready-check chime should keep repeating until the player readies up or leaves. */
export function shouldPlayReadySound(input: ReadySoundCheck): boolean {
  return input.enabled && input.phase === 'ready_check' && input.queued && !input.ready;
}

/** SoundButton is what the lobby's sound button shows: the chime on, off, or on but blocked until the page is touched. */
export type SoundButton = 'on' | 'off' | 'blocked';

/** soundButton says what the sound button shows for the player's choice and whether the browser lets the page play sound. */
export function soundButton(enabled: boolean, allowed: boolean): SoundButton {
  if (!enabled) return 'off';
  return allowed ? 'on' : 'blocked';
}

/** soundAllowed reports whether the browser lets this page play sound now: it has been touched, or its audio is running. */
export function soundAllowed(): boolean {
  if (typeof navigator !== 'undefined' && navigator.userActivation !== undefined) return navigator.userActivation.hasBeenActive;
  return sharedCtx !== null && sharedCtx.state === 'running';
}

function getAudioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null;
  if (sharedCtx !== null && sharedCtx.state !== 'closed') return sharedCtx;
  const Ctor = window.AudioContext ?? (window as AudioWindow).webkitAudioContext;
  if (typeof Ctor !== 'function') return null;
  try {
    sharedCtx = new Ctor();
    return sharedCtx;
  } catch {
    return null;
  }
}

/** unlockReadySound resumes the Web Audio context during a user gesture so later ready-check chimes play reliably. */
export function unlockReadySound(): void {
  const ctx = getAudioContext();
  if (ctx !== null && ctx.state === 'suspended') {
    void ctx.resume().catch(() => {});
  }
}

/** playReadyCheckSound plays a short three-note rising chime (C5-E5-G5) via the Web Audio API. */
export function playReadyCheckSound(): boolean {
  const ctx = getAudioContext();
  if (ctx === null) return false;
  if (ctx.state === 'suspended') {
    void ctx.resume().catch(() => {});
  }
  const now = ctx.currentTime;
  const notes = [523.25, 659.25, 783.99];
  notes.forEach((freq, idx) => {
    const start = now + idx * 0.12;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = 'triangle';
    osc.frequency.setValueAtTime(freq, start);
    gain.gain.setValueAtTime(0.0001, start);
    gain.gain.exponentialRampToValueAtTime(0.18, start + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.0001, start + 0.32);
    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start(start);
    osc.stop(start + 0.35);
  });
  return true;
}

/** supportsBrowserNotifications reports whether the Notification Web API is available in this browser. */
export function supportsBrowserNotifications(): boolean {
  return typeof window !== 'undefined' && typeof window.Notification === 'function';
}

/** isBrowserNotifEnabled returns true when the player enabled OS/browser notifications for ready-check in this browser. */
export function isBrowserNotifEnabled(storage: Storage | undefined = defaultStorage()): boolean {
  if (storage === undefined) return false;
  try {
    return storage.getItem(READY_NOTIF_STORAGE_KEY) === 'on';
  } catch {
    return false;
  }
}

/** setBrowserNotifEnabled persists the player's browser notification preference in localStorage. */
export function setBrowserNotifEnabled(enabled: boolean, storage: Storage | undefined = defaultStorage()): void {
  if (storage === undefined) return;
  try {
    storage.setItem(READY_NOTIF_STORAGE_KEY, enabled ? 'on' : 'off');
  } catch {
    // Ignore storage quota or private-mode restrictions.
  }
}

/** requestBrowserNotifPermission prompts the user for Notification permission if needed and returns whether granted. */
export async function requestBrowserNotifPermission(): Promise<boolean> {
  if (!supportsBrowserNotifications()) return false;
  if (window.Notification.permission === 'granted') return true;
  if (window.Notification.permission === 'denied') return false;
  try {
    const res = await window.Notification.requestPermission();
    return res === 'granted';
  } catch {
    return false;
  }
}

/** sendReadyCheckBrowserNotification fires a native OS/browser notification for an open ready-check window, tagged for its slot (readyCheckTag).
 * Prefers ServiceWorkerRegistration.showNotification (required on Android Chrome) and falls back to new Notification(). */
export async function sendReadyCheckBrowserNotification(slotTime: string, tag: string): Promise<boolean> {
  if (!supportsBrowserNotifications() || window.Notification.permission !== 'granted') return false;
  const title = '⚡ TTA Pulse Ready-Check Open';
  const body = slotTime
    ? tr("Click to confirm you're ready for the {time} TTA Pulse slot.", { time: slotTime })
    : tr("Click to confirm you're ready for the upcoming TTA Pulse slot.");
  const opts: NotificationOptions = {
    body,
    icon: '/favicon.png',
    tag,
    requireInteraction: true,
    data: { url: '/pulse/' },
  };
  // Safari keeps no data, so a click goes where navigate says.
  const shown: NotificationOptions & { navigate?: string } = { ...opts, navigate: new URL('/pulse/', window.location.origin).href };
  if ('serviceWorker' in navigator) {
    try {
      const reg = (await navigator.serviceWorker.getRegistration('/')) ?? (await navigator.serviceWorker.register('/sw.js', { scope: '/' }));
      if (reg && typeof reg.showNotification === 'function') {
        await reg.showNotification(title, shown);
        return true;
      }
    } catch {
      // Fall through to window.Notification on desktop browsers without SW.
    }
  }
  try {
    const n = new window.Notification(title, opts);
    n.onclick = () => {
      window.focus();
      n.close();
    };
    return true;
  } catch {
    return false;
  }
}

/** askAboutNotices says whether the lobby asks, after a join, how to be told of ready checks: once a browser, and never
 * where the browser keeps nothing, so a private window is not asked on every join. */
export function askAboutNotices(storage: Storage | undefined = defaultStorage()): boolean {
  if (storage === undefined) return false;
  try {
    return storage.getItem(ASKED_STORAGE_KEY) === null;
  } catch {
    return false;
  }
}

/** markAskedAboutNotices remembers in this browser that the player was asked. */
export function markAskedAboutNotices(storage: Storage | undefined = defaultStorage()): void {
  try {
    storage?.setItem(ASKED_STORAGE_KEY, 'yes');
  } catch {
    // A browser that keeps nothing is not asked again in this visit either: the sheet closes for good.
  }
}

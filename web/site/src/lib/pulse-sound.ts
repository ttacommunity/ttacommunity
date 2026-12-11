/** Browser sound alert and persisted mute preference for the TTA Pulse ready-check window. */
import type { PulseSlotSummary } from './pulse';

export const READY_SOUND_STORAGE_KEY = 'ttac:pulse:ready-sound';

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
  slotStartsAt: string;
  alreadyAlertedSlot: string | null;
}

/** shouldPlayReadySound reports whether the ready-check chime should fire once for the current slot. */
export function shouldPlayReadySound(input: ReadySoundCheck): boolean {
  return (
    input.enabled &&
    input.phase === 'ready_check' &&
    input.queued &&
    !input.ready &&
    input.slotStartsAt !== '' &&
    input.slotStartsAt !== input.alreadyAlertedSlot
  );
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

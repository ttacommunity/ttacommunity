import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  isReadySoundEnabled,
  READY_SOUND_STORAGE_KEY,
  setReadySoundEnabled,
  shouldPlayReadySound,
} from './pulse-sound';

function memoryStorage(initial: Record<string, string> = {}): Storage {
  const map = new Map(Object.entries(initial));
  return {
    get length() {
      return map.size;
    },
    clear: () => map.clear(),
    getItem: (key) => map.get(key) ?? null,
    key: (index) => Array.from(map.keys())[index] ?? null,
    removeItem: (key) => {
      map.delete(key);
    },
    setItem: (key, value) => {
      map.set(key, value);
    },
  };
}

describe('pulse ready-check sound preference', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('defaults to enabled when unset and persists toggles', () => {
    const store = memoryStorage();
    expect(isReadySoundEnabled(store)).toBe(true);

    setReadySoundEnabled(false, store);
    expect(store.getItem(READY_SOUND_STORAGE_KEY)).toBe('off');
    expect(isReadySoundEnabled(store)).toBe(false);

    setReadySoundEnabled(true, store);
    expect(store.getItem(READY_SOUND_STORAGE_KEY)).toBe('on');
    expect(isReadySoundEnabled(store)).toBe(true);
  });

  it('treats storage failures as enabled without throwing', () => {
    const broken = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
    } as unknown as Storage;
    expect(isReadySoundEnabled(broken)).toBe(true);
    expect(() => setReadySoundEnabled(false, broken)).not.toThrow();
  });
});

describe('shouldPlayReadySound', () => {
  const base = {
    enabled: true,
    phase: 'ready_check' as const,
    queued: true,
    ready: false,
    slotStartsAt: '2026-12-11T13:30:00Z',
    alreadyAlertedSlot: null as string | null,
  };

  it.each([
    ['plays when enabled, queued, not ready and not yet alerted', base, true],
    ['skips when disabled', { ...base, enabled: false }, false],
    ['skips before ready-check opens', { ...base, phase: 'open' as const }, false],
    ['skips during launching phase', { ...base, phase: 'launching' as const }, false],
    ['skips when not queued', { ...base, queued: false }, false],
    ['skips when already ready', { ...base, ready: true }, false],
    ['skips when this slot was already alerted', { ...base, alreadyAlertedSlot: base.slotStartsAt }, false],
    ['plays again for a newer slot', { ...base, alreadyAlertedSlot: '2026-12-11T13:00:00Z' }, true],
    ['skips when slot timestamp is empty', { ...base, slotStartsAt: '' }, false],
  ])('%s', (_name, input, want) => {
    expect(shouldPlayReadySound(input)).toBe(want);
  });
});

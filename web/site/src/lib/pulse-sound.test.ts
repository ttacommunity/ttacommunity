import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  askAboutNotices,
  markAskedAboutNotices,
  soundButton,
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
  };

  it.each([
    ['active while enabled, queued and not yet ready during ready-check', base, true],
    ['stops when disabled', { ...base, enabled: false }, false],
    ['stops before ready-check opens', { ...base, phase: 'open' as const }, false],
    ['stops during launching phase', { ...base, phase: 'launching' as const }, false],
    ['stops when queue is cancelled / not queued', { ...base, queued: false }, false],
    ['stops once ready is clicked', { ...base, ready: true }, false],
  ])('%s', (_name, input, want) => {
    expect(shouldPlayReadySound(input)).toBe(want);
  });
});

describe('soundButton', () => {
  it.each([
    { name: 'on, and the browser plays it', enabled: true, allowed: true, want: 'on' },
    { name: 'on, but the browser blocks it until the page is touched', enabled: true, allowed: false, want: 'blocked' },
    { name: 'off', enabled: false, allowed: true, want: 'off' },
    { name: 'off, with the browser blocking too: off is what the player chose', enabled: false, allowed: false, want: 'off' },
  ])('$name: $want', ({ enabled, allowed, want }) => {
    expect(soundButton(enabled, allowed)).toBe(want);
  });
});

describe('asking about notifications on the first join', () => {
  it('asks once a browser, then never again', () => {
    const store = memoryStorage();
    expect(askAboutNotices(store)).toBe(true);
    markAskedAboutNotices(store);
    expect(askAboutNotices(store)).toBe(false);
  });

  it('does not ask where the browser keeps nothing, rather than ask on every join', () => {
    expect(askAboutNotices(undefined)).toBe(false);
  });
});

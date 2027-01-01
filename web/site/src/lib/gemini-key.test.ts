import { describe, expect, it } from 'vitest';
import { saveGeminiKey, savedGeminiKey } from './gemini-key';

function memory(): Storage {
  const m = new Map<string, string>();
  return {
    get length() {
      return m.size;
    },
    clear: () => m.clear(),
    key: (i) => [...m.keys()][i] ?? null,
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
  };
}

describe('the Gemini key kept in the browser', () => {
  it('is read back as saved, trimmed', () => {
    const s = memory();
    saveGeminiKey('  invented-key  ', s);
    expect(savedGeminiKey(s)).toBe('invented-key');
  });
  it('is forgotten when saved blank', () => {
    const s = memory();
    saveGeminiKey('invented-key', s);
    saveGeminiKey('   ', s);
    expect(savedGeminiKey(s)).toBe('');
  });
  it('reads as none when storage is blocked', () => {
    const blocked = {
      getItem: () => {
        throw new Error('blocked');
      },
    };
    expect(savedGeminiKey(blocked)).toBe('');
  });
});

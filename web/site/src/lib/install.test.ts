import { describe, expect, it } from 'vitest';
import { installOffer, isAppleTouch } from './install';

describe('installOffer', () => {
  it.each([
    { name: 'nothing once installed', c: { installed: true, canPrompt: true, apple: false }, want: 'none' },
    { name: "the browser's prompt when it gave one", c: { installed: false, canPrompt: true, apple: false }, want: 'prompt' },
    { name: "Apple's steps on an iPhone or iPad", c: { installed: false, canPrompt: false, apple: true }, want: 'apple' },
    { name: 'nothing installed on an iPhone or iPad', c: { installed: true, canPrompt: false, apple: true }, want: 'none' },
    { name: 'nothing where the browser gave no prompt', c: { installed: false, canPrompt: false, apple: false }, want: 'none' },
  ])('$name', ({ c, want }) => {
    expect(installOffer(c)).toBe(want);
  });
});

describe('isAppleTouch', () => {
  it.each([
    { name: 'an iPhone', ua: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)', touch: 5, want: true },
    { name: 'an iPad', ua: 'Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X)', touch: 5, want: true },
    { name: 'an iPad asking for desktop sites', ua: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', touch: 5, want: true },
    { name: 'a Mac', ua: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', touch: 0, want: false },
    { name: 'an Android phone', ua: 'Mozilla/5.0 (Linux; Android 15; Pixel 9)', touch: 5, want: false },
  ])('$name: $want', ({ ua, touch, want }) => {
    expect(isAppleTouch(ua, touch)).toBe(want);
  });
});

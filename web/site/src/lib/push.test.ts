import { describe, expect, it } from 'vitest';
import { deviceNotice } from './push';

describe('deviceNotice', () => {
  it.each([
    { name: 'push where the browser takes it and the site sends it', push: true, served: true, notifications: true, want: 'push' },
    { name: 'the open tab where the browser takes no push', push: false, served: true, notifications: true, want: 'tab' },
    { name: 'the open tab where the site sends no push', push: true, served: false, notifications: true, want: 'tab' },
    { name: 'nothing where the browser shows no notifications', push: false, served: false, notifications: false, want: 'none' },
  ])('$name', ({ push, served, notifications, want }) => {
    expect(deviceNotice({ push, served, notifications })).toBe(want);
  });
});

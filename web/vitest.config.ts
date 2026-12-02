import { defineConfig } from 'vitest/config';

export default defineConfig({
  // The tests are of plain functions, so their files share one module registry: isolating each costs 4 s of 6.
  // fsModuleCache keeps transformed modules between runs, so a run transforms only what changed.
  test: { include: ['*/src/**/*.test.ts', '*/src/**/*.test.tsx'], isolate: false, fsModuleCache: true },
});

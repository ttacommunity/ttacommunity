import { afterEach, describe, expect, it, vi } from 'vitest';
import { saveFile } from './save-file';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('saveFile', () => {
  it('saves the file under its name, then lets go of it', () => {
    const steps: string[] = [];
    const link = { href: '', download: '', click: () => steps.push(`saved ${link.href} as ${link.download}`) };
    vi.stubGlobal('document', { createElement: () => link });
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:results');
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation((url) => void steps.push(`released ${url}`));

    saveFile(new Blob(['a,b']), 'worlds-2025-results.csv');

    expect(steps).toEqual(['saved blob:results as worlds-2025-results.csv', 'released blob:results']);
  });
});

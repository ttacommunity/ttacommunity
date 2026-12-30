import { describe, expect, it } from 'vitest';
import type { AdminResult } from './admin-api';
import { runSave, statusText, type SaveState } from './save';

const OK: AdminResult<{ moved: number }> = { ok: true, data: { moved: 3 } };
const NO: AdminResult<{ moved: number }> = { ok: false, status: 409, message: 'Refused: that name is taken.' };

/** states runs a save and returns every state it set, and its result. */
async function states(send: (() => Promise<AdminResult<{ moved: number }>>) | null, done: string | ((d: { moved: number }) => string), working?: string, at?: string) {
  const seen: SaveState[] = [];
  const r = await runSave(send, { done, working, at }, (s) => seen.push(s));
  return { seen, r };
}

describe('runSave', () => {
  it.each([
    ['done: its word', OK, 'Saved', [{ status: 'Saving…', refusal: null, at: '' }, { status: 'Saved', refusal: null, at: '' }]],
    ['refused: no word, and why', NO, 'Saved', [{ status: 'Saving…', refusal: null, at: '' }, { status: '', refusal: { kind: 'refused', text: 'Refused: that name is taken.', at: '' }, at: '' }]],
  ])('ends %s', async (_, result, done, want) => {
    const { seen } = await states(() => Promise.resolve(result), done);
    expect(seen).toEqual(want);
  });

  it('with nothing to save sets nothing, so no Saving… stays behind', async () => {
    const { seen, r } = await states(null, 'Saved');
    expect(seen).toEqual([]);
    expect(r).toBeNull();
  });

  it('says its own word while working', async () => {
    const { seen } = await states(() => Promise.resolve(OK), 'Moved', 'Moving…');
    expect(seen[0].status).toBe('Moving…');
  });

  it('words what was done from the answer', async () => {
    const { seen } = await states(() => Promise.resolve(OK), (d) => `Moved ${d.moved} entries.`);
    expect(seen.at(-1)?.status).toBe('Moved 3 entries.');
  });

  it.each([
    ['done', OK, null],
    ['refused', NO, 'super gm'],
  ])('keeps where it was asked for when %s, its refusal shown there', async (_, result, refusedAt) => {
    const { seen } = await states(() => Promise.resolve(result), 'Saved', undefined, 'super gm');
    expect(seen.map((s) => s.at)).toEqual(['super gm', 'super gm']);
    expect(seen.at(-1)?.refusal?.at ?? null).toBe(refusedAt);
  });

  it('returns the result, so the caller can act on it', async () => {
    const { r } = await states(() => Promise.resolve(NO), 'Saved');
    expect(r).toEqual(NO);
  });
});

describe('statusText', () => {
  it.each([
    ['the word alone', '', 'Saved', 'Saved'],
    ['nothing', '', '', ''],
    ['the prefix alone', '3 chosen', '', '3 chosen'],
    ['both', '3 chosen', 'Saving…', '3 chosen · Saving…'],
  ])('writes %s', (_, prefix, status, want) => {
    expect(statusText(prefix, status)).toBe(want);
  });
});

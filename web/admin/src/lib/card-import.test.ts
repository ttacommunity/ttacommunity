import { describe, expect, it } from 'vitest';
import { parseImportJson } from './card-import';

describe('parseImportJson', () => {
  it('parses a valid ttacommunity_cards.json payload', () => {
    const raw = JSON.stringify({
      games: [
        {
          share_code: '  ABCD1234  ',
          seat_count: 2,
          placements: [
            { placement: 1, seat: 1, player_name: 'Ann', leaders: ['homer'], wonders: ['pyramids'] },
            { placement: 2, ocr_name: 'Bob', leaders: ['moses'], wonders: [] },
          ],
        },
      ],
    });
    expect(parseImportJson(raw)).toEqual([
      {
        share_code: 'ABCD1234',
        seat_count: 2,
        placements: [
          { placement: 1, seat: 1, player_name: 'Ann', ocr_name: null, leaders: ['homer'], wonders: ['pyramids'] },
          { placement: 2, seat: null, player_name: null, ocr_name: 'Bob', leaders: ['moses'], wonders: [] },
        ],
      },
    ]);
  });

  it.each([
    ['missing games array', '{}'],
    ['invalid seat count', JSON.stringify({ games: [{ share_code: 'ABCD', seat_count: 5, placements: [] }] })],
    ['missing placements', JSON.stringify({ games: [{ share_code: 'ABCD', seat_count: 2 }] })],
    ['invalid placement number', JSON.stringify({ games: [{ share_code: 'ABCD', seat_count: 2, placements: [{ placement: 0 }] }] })],
  ])('rejects %s', (_name, raw) => {
    expect(() => parseImportJson(raw)).toThrow();
  });
});

/** Validation and parsing helpers for bulk card-stats JSON imports from tta-replay-capture. */
import type { components } from '@ttac/shared/api';

type Schemas = components['schemas'];
export type ImportGameInput = Schemas['AdminImportGameCards'];
export type ImportResponse = Schemas['AdminGameCardsImportResponse'];

/** parseImportJson validates a ttacommunity_cards.json payload and returns API-ready game entries. */
export function parseImportJson(raw: string): ImportGameInput[] {
  const parsed: unknown = JSON.parse(raw);
  if (typeof parsed !== 'object' || parsed === null || !Array.isArray((parsed as { games?: unknown }).games)) {
    throw new Error('Expected a JSON object with a "games" array (ttacommunity_cards.json).');
  }
  const games = (parsed as { games: unknown[] }).games;
  return games.map((item, idx) => {
    if (typeof item !== 'object' || item === null) {
      throw new Error(`Game entry #${idx + 1} is not an object.`);
    }
    const g = item as Record<string, unknown>;
    const shareCode = typeof g.share_code === 'string' ? g.share_code.trim() : '';
    const seatCount = typeof g.seat_count === 'number' ? g.seat_count : NaN;
    if (!shareCode || !Number.isInteger(seatCount) || seatCount < 2 || seatCount > 4) {
      throw new Error(`Game entry #${idx + 1} has invalid share_code or seat_count.`);
    }
    if (!Array.isArray(g.placements)) {
      throw new Error(`Game ${shareCode} is missing a "placements" array.`);
    }
    const placements = g.placements.map((pItem, pIdx) => {
      if (typeof pItem !== 'object' || pItem === null) {
        throw new Error(`Game ${shareCode} placement #${pIdx + 1} is not an object.`);
      }
      const p = pItem as Record<string, unknown>;
      const placement = typeof p.placement === 'number' ? p.placement : NaN;
      if (!Number.isInteger(placement) || placement < 1 || placement > 4) {
        throw new Error(`Game ${shareCode} placement #${pIdx + 1} has invalid placement number.`);
      }
      const seat = typeof p.seat === 'number' && Number.isInteger(p.seat) ? p.seat : null;
      const playerName = typeof p.player_name === 'string' ? p.player_name : null;
      const ocrName = typeof p.ocr_name === 'string' ? p.ocr_name : null;
      const leaders = Array.isArray(p.leaders) ? p.leaders.filter((x): x is string => typeof x === 'string') : [];
      const wonders = Array.isArray(p.wonders) ? p.wonders.filter((x): x is string => typeof x === 'string') : [];
      return { placement, seat, player_name: playerName, ocr_name: ocrName, leaders, wonders };
    });
    return { share_code: shareCode, seat_count: seatCount, placements };
  });
}

/** Query-string helpers and defaults for the admin Replay codes export tab. */

export type ReplayCodesFilter = {
  cardsLogged: 'unlogged' | 'all' | 'logged';
  format: '' | '2p' | '3p' | '4p' | '4p_ffa' | '2v2';
  time: 'all' | 'superblitz' | 'rest';
  series: string;
  year: string;
  from: string;
  to: string;
  rated: '' | 'all' | 'rated' | 'unrated';
  tier: '' | 'top_15' | 'top_45' | 'top_100' | 'top_250' | 'top_500' | 'top_1000' | 'below_1000';
  player: string;
  order: 'newest' | 'oldest';
  limit: string;
};

/** DEFAULT_REPLAY_CODES_FILTER starts on unlogged games, newest first, with no cap. */
export const DEFAULT_REPLAY_CODES_FILTER: ReplayCodesFilter = {
  cardsLogged: 'unlogged',
  format: '',
  time: 'all',
  series: '',
  year: '',
  from: '',
  to: '',
  rated: '',
  tier: '',
  player: '',
  order: 'newest',
  limit: '',
};

/** replayCodesQuery builds the URL query string for the preview and download endpoints, omitting empty fields. */
export function replayCodesQuery(f: ReplayCodesFilter): string {
  const params = new URLSearchParams();
  if (f.cardsLogged !== 'unlogged') params.set('cards_logged', f.cardsLogged);
  if (f.format) params.set('format', f.format);
  if (f.time !== 'all') params.set('time', f.time);
  if (f.series) params.set('series', f.series);
  if (f.year) params.set('year', f.year);
  if (f.from) params.set('from', f.from);
  if (f.to) params.set('to', f.to);
  if (f.rated && f.rated !== 'all') params.set('rated', f.rated);
  if (f.tier) params.set('tier', f.tier);
  const player = f.player.trim();
  if (player) params.set('player', player);
  if (f.order !== 'newest') params.set('order', f.order);
  if (f.limit) params.set('limit', f.limit);
  const s = params.toString();
  return s ? `?${s}` : '';
}

/** hasActiveReplayFilters reports whether any filter differs from DEFAULT_REPLAY_CODES_FILTER. */
export function hasActiveReplayFilters(f: ReplayCodesFilter): boolean {
  return replayCodesQuery(f) !== '';
}

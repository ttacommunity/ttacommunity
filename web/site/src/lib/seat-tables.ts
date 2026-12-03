/** What the seat tables show: the groups of a format, and a seat's share of a place. */
import type { Format, SeatPlaceRate } from '@ttac/shared/ratings';

/** seatGroupsFor gives the seat groups a format shows: every player count for all formats (0), else only its own. */
export function seatGroupsFor<G extends { player_count: number }>(groups: readonly G[], format: Format): G[] {
  return format === 0 ? [...groups] : groups.filter((g) => g.player_count === format);
}

/** seatPlace gives a seat's share of a place as its table shows it: the rate to two decimals and how often, both zero for a place the seat never took. */
export function seatPlace(places: readonly SeatPlaceRate[], place: number): { rate: string; count: number } {
  const taken = places.find((p) => p.place === place);
  return taken === undefined ? { rate: '0.00', count: 0 } : { rate: taken.rate.toFixed(2), count: taken.count };
}

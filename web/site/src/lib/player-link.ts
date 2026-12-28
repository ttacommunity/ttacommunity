/** A player's name's looks: the one name look, a finishing place's colour, a match outcome's colour, or set back. */

/** Where a player finished: first, second and third in the medals' colours; last set back. */
export type Place = 1 | 2 | 3 | 'last';

/** How a player finished a match: win in green, loss in red, tie in purple. */
export type Outcome = 'win' | 'loss' | 'draw';

/** playerLinkClass returns a name's classes: the name look, then its place's or outcome's colour, or quiet for a name that is not the subject (the other seats in a game between two players). */
export function playerLinkClass({ place, outcome, quiet }: { place?: Place; outcome?: Outcome; quiet?: boolean }): string {
  if (place !== undefined) return `player-link player-place-${place}`;
  if (outcome !== undefined) return `player-link player-outcome-${outcome}`;
  return quiet ? 'player-link player-quiet' : 'player-link';
}

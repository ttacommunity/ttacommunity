/** A division's level in its tournament's ladder, so a division tag takes its level's colour: level 1 the top, the same colour at the same level in every ladder. */

// The title tiers, top first: the International and Intermezzo divisions, and every tournament without a ladder of its own.
const TIERS = ['grandmaster', 'master', 'diamond', 'platinum', 'gold', 'silver', 'bronze', 'wood'];

// The first International and Intermezzo seasons' divisions, as their sheets named them, top first.
const EARLY = [
  ['division 1', 'division 2', 'division 3', 'division 4', 'division 5'],
  ['gold division', 'silver division', 'bronze division', 'wood division', 'clay division'],
];

// Tournaments with a ladder of their own, by slug.
const LADDERS: Record<string, string[]> = {
  royal_league: ['emperor', 'king', 'prince', 'duke', 'marquess', 'count', 'viscount', 'baron'],
};

/** divisionLevel returns name's level from 1 (the top) in the ladder of tournament (a slug or a name), or null for a division not in it. */
export function divisionLevel(name: string, tournament: string): number | null {
  const ladder = LADDERS[tournament.trim().toLowerCase().replace(/\s+/g, '_')];
  const full = name.trim().toLowerCase().replace(/\s+/g, ' ');
  const division = full.replace(/\s+\d+$/, '');
  for (const steps of ladder ? [ladder] : [TIERS, ...EARLY]) {
    const i = steps.includes(full) ? steps.indexOf(full) : steps.indexOf(division);
    if (i >= 0) return i + 1;
  }
  return null;
}

/** divisionTagClass returns the classes of a tag for the division name in tournament: its level's colour, or the plain tag. */
export function divisionTagClass(name: string, tournament: string): string {
  const level = divisionLevel(name, tournament);
  return level === null ? 'tag' : `tag tag-level-${level}`;
}

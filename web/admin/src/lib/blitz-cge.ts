/** A blitz edition's CGE tournament in admin: what its card says, and what a choice sends. */
import type { components } from '@ttac/shared/api';

export type BlitzCge = components['schemas']['AdminBlitzCge'];

/** cgeNote says how the edition's players get their place: from the CGE tournament linked, or by signing up; and that it is fixed once rounds > 0. */
export function cgeNote(c: BlitzCge, rounds: number): string {
  if (rounds > 0) return 'Round 1 is paired, so the CGE tournament no longer changes.';
  if (c.cge_tournament === null) return 'Not linked: players sign up on the site. Link a CGE tournament for them to confirm their place from its stage 1 instead.';
  const name = cgeOptions(c).find((t) => t.cge_tournament === c.cge_tournament)?.name;
  return `Players confirm their place on the site from stage 1 of ${name} on CGE, and CGE decides who is in.`;
}

/** cgeOptions are what the edition can be linked to: its choices, and the CGE tournament linked, by id, when its name was never read. */
export function cgeOptions(c: BlitzCge): BlitzCge['choices'] {
  const linked = c.cge_tournament;
  if (linked === null || c.choices.some((t) => t.cge_tournament === linked)) return c.choices;
  return [...c.choices, { cge_tournament: linked, name: `CGE tournament ${linked}` }];
}

/** CgeChange is what saving a choice does: link a CGE tournament, or unlink. */
export type CgeChange = { kind: 'link'; cge_tournament: number } | { kind: 'unlink' };

/** cgeChange is what choosing chosen (a CGE id, or '' for none) does while linked is linked (null for none); null when nothing changes. */
export function cgeChange(chosen: string, linked: number | null): CgeChange | null {
  if (chosen === '') return linked === null ? null : { kind: 'unlink' };
  const id = Number(chosen);
  return id === linked ? null : { kind: 'link', cge_tournament: id };
}

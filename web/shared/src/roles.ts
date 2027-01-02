/** The levels a person can hold, and whether one is at least another. */
import type { components } from '../api/schema';

export type Role = components['schemas']['Role'];

/** atLeast says whether role is level or above it, in the order owner, admin, organiser, tester; no role is below them all. */
export function atLeast(role: Role | null | undefined, level: Role): boolean {
  return role != null && LEVELS.indexOf(role) >= LEVELS.indexOf(level);
}

// LEVELS are the levels, lowest first.
const LEVELS: Role[] = ['tester', 'organiser', 'admin', 'owner'];

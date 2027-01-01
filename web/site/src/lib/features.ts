/** The features admin can hide: which of them this visitor sees, and asking the api for their data. */
import { openFeatures } from '@ttac/shared/ratings';
import { browserStorage } from '@ttac/shared/storage';
import { seemsSignedIn, sharedMe, type Me } from './account';

/** Audience is who sees a feature this visitor sees: everyone, or admins and organisers alone. */
export type Audience = 'everyone' | 'admins';

/** shownFeatures is each feature this visitor sees, by its key, with who else does: those open to everyone and, for an admin or organiser, those shown to them alone. */
export function shownFeatures(open: readonly string[], me: Me | null): Map<string, Audience> {
  return new Map<string, Audience>([...open.map((k) => [k, 'everyone'] as const), ...(me?.features ?? []).map((k) => [k, 'admins'] as const)]);
}

/** withSession is fetch sending the session cookie. */
export const withSession: typeof fetch = (input, init) => fetch(input, { ...init, credentials: 'include' });

/** fetchFor is the fetch a feature's requests go through, the same function each time: with the session cookie when only admins see the feature, which the api then asks for. */
export function fetchFor(audience: Audience): typeof fetch {
  return audience === 'everyone' ? fetch : withSession;
}

let shared: Promise<Map<string, Audience>> | undefined;

/** myFeatures is shownFeatures for this browser's visitor, asked once per page; when who is signed in cannot be read, those open to everyone. */
export function myFeatures(base: string): Promise<Map<string, Audience>> {
  shared ??= Promise.all([openFeatures(base), seemsSignedIn(browserStorage()) ? sharedMe(base).catch(() => null) : null]).then(([open, me]) => shownFeatures(open, me));
  shared.catch(() => (shared = undefined));
  return shared;
}

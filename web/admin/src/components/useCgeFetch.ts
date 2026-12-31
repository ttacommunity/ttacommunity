/** Starting a read of sign-ups from CGE's API from a page, and loading the page again every few seconds while one is going. */
import { useEffect } from 'react';
import type { components } from '@ttac/shared/api';
import * as req from '../lib/admin-requests';
import { useSave } from './useSave';

/** POLL_MS is how often a page asks again while a read is going. */
const POLL_MS = 5_000;

/** useCgeFetch returns the save state of the page's fetch buttons and fetch, which starts a read of what it is given and loads the page again; while running, load is called every POLL_MS. */
export function useCgeFetch(load: () => Promise<void>, running: boolean) {
  const saving = useSave();
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [running]);
  const fetch = async (what: components['schemas']['CgeSignUpsFetch'] = {}) => {
    const done = 'Reading from CGE: the list fills in when it is done.';
    await saving.run(() => req.send<unknown>(req.fetchCgeSignUps(what)), { done, working: 'Starting to read from CGE…' });
    await load();
  };
  return { saving, fetch };
}

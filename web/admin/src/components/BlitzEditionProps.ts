/** What every panel of a blitz edition's page is given. */
import { type AdminBlitzEdition } from '../lib/admin-api';
import { type Country } from '@ttac/shared/countries';
import { type Region } from '../lib/zones';
import { type Outcome } from '../lib/outcome';

export type Edition = { slug: string; edition: string };
/** say shows an action's outcome at its place on the page, replacing the last one; null closes it. */
export type Props = { at: Edition; ed: AdminBlitzEdition; regions: readonly Region[]; countries: readonly Country[]; onReload: () => Promise<void>; outcome: Outcome | null; say: (o: Outcome | null) => void };

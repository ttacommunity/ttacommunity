/** A group's heading, with the way to compare its players where they are few enough. */
import { tr } from '@ttac/shared/i18n';
import type { ReactNode } from 'react';
import { compareHref, MAX_COMPARED } from '../lib/compare';

export default function GroupHead({ players, children }: { players: string[]; children: ReactNode }) {
  return (
    <div className="season-tables-head">
      <h4>{children}</h4>
      {players.length > 1 && players.length <= MAX_COMPARED && (
        <a className="btn-antique btn-compact" href={compareHref({ players, tab: 'head-to-head' })} title={tr('Compare this group')}>
          {tr('Compare')}
        </a>
      )}
    </div>
  );
}

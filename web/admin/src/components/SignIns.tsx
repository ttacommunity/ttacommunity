/** Players' accounts on the Members tab: accounts linked to no one, removed by admins. */
import { Fragment } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import { atLeast } from '@ttac/shared/roles';
import { formatTime, viewerZone } from '@ttac/shared/time';
import type { AdminAccount, AdminMe } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { outcomeOf, shownAt, type Outcome } from '../lib/outcome';
import { standing, who } from '../lib/sign-ins';
import Notice, { NoticeRow } from './Notice';
import AdminTable from './AdminTable';

const ZONE = viewerZone();

/** Said is the Members tab's outcome, shared so each shows where it belongs, and after reloads what an answer changes. */
type Said = { outcome: Outcome | null; say: (o: Outcome | null) => void; after: () => Promise<void> };

/** UnlinkedSignIns lists the accounts linked to no one; an admin may remove one. */
export function UnlinkedSignIns({ unlinked, role, outcome, say, after }: { unlinked: AdminAccount[]; role: AdminMe['role'] } & Said) {
  const close = () => say(null);
  const dialog = useDialog();
  const remove = async (l: AdminAccount, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      {
        heading: `Remove ${who(l)}'s account?`,
        text: 'Every way they sign in goes; they are signed out everywhere.',
        action: 'Remove',
        final: true,
      },
      opener,
    );
    if (!sure) return;
    say(outcomeOf(await req.send(req.removeAccount(l.id)), `Removed ${who(l)}'s account.`, `account ${l.id}`, 'unlinked'));
    await after();
  };
  return (
    <div className="admin-subsection">
      {dialog.element}
      <h3>Sign-ins not linked</h3>
      <p className="muted">Signed in, but not linked to a member.</p>
      <Notice outcome={shownAt(outcome, 'unlinked')} onClose={close} />
      {unlinked.length > 0 && (
        <AdminTable caption="Accounts not linked to a member">
          <thead>
            <tr>
              <th scope="col">Signs in with</th>
              <th scope="col">Where it stands</th>
              <th scope="col">Last signed in ({ZONE})</th>
              <th scope="col">
                <span className="visually-hidden">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {unlinked.map((l) => {
              const s = standing(l);
              return (
                <Fragment key={l.id}>
                  <tr>
                    <th scope="row">{who(l)}</th>
                    <td>
                      <span className="muted">{s.text}</span>
                      {s.detail !== '' && <span className="row-detail muted">{s.detail}</span>}
                    </td>
                    <td>{formatTime(l.signed_in_at, ZONE)}</td>
                    <td className="run-buttons">
                      {atLeast(role, 'admin') && (
                        <button type="button" className="btn-antique" onClick={(e) => void remove(l, e.currentTarget)}>
                          Remove
                        </button>
                      )}
                    </td>
                  </tr>
                  <NoticeRow outcome={shownAt(outcome, `account ${l.id}`)} columns={4} onClose={close} />
                </Fragment>
              );
            })}
          </tbody>
        </AdminTable>
      )}
    </div>
  );
}

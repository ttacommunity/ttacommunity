/** The admin list, for admins: everyone with a level (testers too, who never enter admin), with adding, changing and removing. */
import { isDiscordId } from '../lib/admin-edits';
import { Fragment, useEffect, useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import * as req from '../lib/admin-requests';
import { type AdminPerson } from '../lib/admin-api';
import { loadFailure, outcomeOf, refused, shownAt, type Outcome } from '../lib/outcome';
import Notice, { NoticeRow } from './Notice';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';

type Role = AdminPerson['role'];
const ROLES: { value: Role; label: string }[] = [
  { value: 'owner', label: 'Owner' },
  { value: 'admin', label: 'Admin' },
  { value: 'organiser', label: 'Organiser' },
  { value: 'tester', label: 'Tester' },
];

/**
 * AdminList shows everyone in admin; myName is the signed-in admin. With byDiscordRole, a role in the Discord
 * server is what lets people in: the list is theirs, read from Discord, and nothing here changes it. Otherwise it
 * is admin's own list, which always keeps one admin (the API refuses otherwise).
 */
export default function AdminList({ myName, byDiscordRole }: { myName: string; byDiscordRole: boolean }) {
  const [people, setPeople] = useState<AdminPerson[] | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const close = () => setOutcome(null);
  const dialog = useDialog();
  const [form, setForm] = useState({ id: '', name: '', role: 'organiser' as Role });

  const load = async () => {
    const r = await req.send<AdminPerson[]>(req.admins);
    if (r.ok) setPeople(r.data);
    else setOutcome(loadFailure(r.message, 'admins'));
  };
  useEffect(() => {
    void load();
  }, []);

  const save = async (id: string, name: string, role: Role, at: string) => {
    setOutcome(null);
    const r = await req.send(req.setAdmin(id, name, role));
    setOutcome(outcomeOf(r, `Saved ${name} as ${role}.`, at));
    await load();
    return r.ok;
  };
  const remove = async (p: AdminPerson, opener: HTMLElement) => {
    if (!(await dialog.confirm({ heading: `Take ${p.name} out of admin?`, action: 'Take out' }, opener))) return;
    const r = await req.send(req.removeAdmin(p.discord_id));
    setOutcome(outcomeOf(r, `Removed ${p.name}. Their sign-in lasts until it ends or is revoked in Cloudflare Access.`, `admin ${p.discord_id}`, 'admins'));
    await load();
  };
  const add = async (e: SubmitEvent) => {
    e.preventDefault();
    if (!isDiscordId(form.id)) {
      setOutcome(refused('A Discord id is the number in Discord under Copy User ID (Developer Mode).', 'add admin'));
      return;
    }
    if (await save(form.id.trim(), form.name.trim(), form.role, 'add admin')) setForm({ id: '', name: '', role: 'organiser' });
  };

  return (
    <AdminCard id="admins-heading" title="Admins">
      {dialog.element}
      <p className="muted">
        Admins can do everything here; organisers can edit tournaments.{' '}
        {byDiscordRole
          ? 'A role in the Discord server is what makes someone an admin or an organiser here: give or remove the role there, and this list follows within a minute.'
          : 'Someone also needs to be allowed in the Cloudflare Access policy to sign in.'}
      </p>
      <Notice outcome={shownAt(outcome, 'admins')} onClose={close} />
      {people !== null && (
        <AdminTable caption={byDiscordRole ? 'Everyone a Discord role lets into admin' : 'Everyone in admin'}>
          <thead>
            <tr>
              <th scope="col">Name</th>
              <th scope="col">Discord id</th>
              <th scope="col">Role</th>
              {!byDiscordRole && <th scope="col">Remove</th>}
            </tr>
          </thead>
          <tbody>
            {people.map((p) => {
              const me = p.name === myName;
              return (
                <Fragment key={p.discord_id}>
                  <tr>
                    <th scope="row">
                      {p.name}
                      {me && <span className="muted"> (you)</span>}
                    </th>
                    <td className="admin-id">{p.discord_id}</td>
                    {byDiscordRole && <td>{ROLES.find((r) => r.value === p.role)?.label}</td>}
                    {!byDiscordRole && (
                    <>
                    <td>
                      <select className="input-antique"
                        aria-label={`Role: ${p.name}`}
                        value={p.role}
                        onChange={(e) => void save(p.discord_id, p.name, e.target.value as Role, `admin ${p.discord_id}`)}
                      >
                        {ROLES.map((r) => (
                          <option key={r.value} value={r.value}>
                            {r.label}
                          </option>
                        ))}
                      </select>
                    </td>
                    <td>
                      <button type="button" className="btn-antique" onClick={(e) => void remove(p, e.currentTarget)}>
                        {me ? 'Remove me' : 'Remove'}
                      </button>
                    </td>
                    </>
                    )}
                  </tr>
                  <NoticeRow outcome={shownAt(outcome, `admin ${p.discord_id}`)} columns={4} onClose={close} />
                </Fragment>
              );
            })}
          </tbody>
        </AdminTable>
      )}
      {!byDiscordRole && (
      <form className="admin-add" onSubmit={(e) => void add(e)}>
        <h3>Add someone</h3>
        <label>
          Discord id
          <input className="input-antique" inputMode="numeric" value={form.id} onChange={(e) => setForm({ ...form, id: e.target.value })} required />
        </label>
        <label>
          Name
          <input className="input-antique" value={form.name} maxLength={64} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
        </label>
        <label>
          Role
          <select className="input-antique" value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value as Role })}>
            {ROLES.map((r) => (
              <option key={r.value} value={r.value}>
                {r.label}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" className="btn-antique">
          Add
        </button>
      </form>
      )}
      <Notice outcome={shownAt(outcome, 'add admin')} onClose={close} />
    </AdminCard>
  );
}
